import { lazy, Suspense, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { nodesApi } from '../../../shared/api/endpoints';
import { ApiError } from '../../../shared/api/client';
import type { DocType, DocumentCover, ItemTypeDTO, NodeDetail, PendingCommentQuote, SpaceIcon } from '../../../shared/api/types';
import { useTabsStore, type MarkdownViewMode } from '../../../app/stores/tabsStore';
import { useLayoutStore } from '../../../app/stores/layoutStore';
import { useToastStore } from '../../../shared/ui/Toast';
import { runSyntaxPreflight } from '../ast/syntaxPreflight';
import { parseTopLevelBlocks } from '../ast/canonicalBridge';
import { uploadMediaFile } from '../upload/mediaUpload';
import type { ConflictState } from './ConflictMergeDialog';
import { DocumentOutlineRail } from './DocumentOutlineRail';
import { DocumentHeader } from './DocumentHeader';
import { extractOutlineHeadings } from './outlineUtils';

const LazyTiptap = lazy(() => import('./TiptapCanvas'));
const LazyCodeMirror = lazy(() => import('./CodeMirrorCanvas').then((m) => ({ default: m.CodeMirrorCanvas })));
const LazySplit = lazy(() => import('./SplitSyncView'));
const LazyMindmap = lazy(() => import('./MindmapView'));
const LazyConflictMergeDialog = lazy(() =>
  import('./ConflictMergeDialog').then((m) => ({ default: m.ConflictMergeDialog }))
);
const LazyInsertEmbedDialog = lazy(() => import('./InsertArtifactEmbedDialog'));
const LazyInsertCanvasDialog = lazy(() => import('./InsertCanvasEmbedDialog'));
const LazyExportDialog = lazy(() => import('./ExportDocumentDialog'));

const OVERSIZED_BYTES = 200 * 1024;
const OVERSIZED_BLOCKS = 2500;

export function MarkdownEditorHost({
  node,
  tabId,
  viewMode,
  onViewModeChange,
  onSaved,
  onSavingChange,
  onRequestUploadArtifact,
  onOpenComments,
  onRequestCommentQuote,
  docTypes = [],
  onManageDocTypes,
  onAutoEnrollWorkflow,
  exportOpen = false,
  onExportOpenChange,
}: {
  node: NodeDetail;
  tabId: string;
  viewMode: MarkdownViewMode;
  onViewModeChange: (mode: MarkdownViewMode) => void;
  onSaved: (updated: NodeDetail) => void;
  onSavingChange?: (saving: boolean) => void;
  onRequestUploadArtifact: () => void;
  onOpenComments?: () => void;
  onRequestCommentQuote?: (quote: PendingCommentQuote) => void;
  docTypes?: ItemTypeDTO[];
  onManageDocTypes?: () => void;
  onAutoEnrollWorkflow?: (itemTypeId: string) => Promise<void>;
  exportOpen?: boolean;
  onExportOpenChange?: (open: boolean) => void;
}) {
  const pushToast = useToastStore((s) => s.push);
  const outlineOpen = useLayoutStore((s) => s.outlineOpen);
  const splitRatio = useLayoutStore((s) => s.splitRatio);
  const setSplitRatio = useLayoutStore((s) => s.setSplitRatio);
  const updateTabMeta = useTabsStore((s) => s.updateTabMeta);

  const [title, setTitle] = useState(node.title);
  const [content, setContent] = useState(node.content_md ?? '');
  const [revision, setRevision] = useState(node.current_revision);
  const [isDirty, setIsDirty] = useState(false);
  const [isSaving, setIsSaving] = useState(false);
  const [conflict, setConflict] = useState<ConflictState | null>(null);
  const [conflictDialogOpen, setConflictDialogOpen] = useState(false);
  const [embedDialogOpen, setEmbedDialogOpen] = useState(false);
  const [canvasDialogOpen, setCanvasDialogOpen] = useState(false);
  const [isComposing, setIsComposing] = useState(false);
  const pendingRemoteRevRef = useRef<number | null>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const scrollRootRef = useRef<HTMLDivElement>(null);
  const titleInputRef = useRef<HTMLTextAreaElement>(null);

  useEffect(() => {
    onSavingChange?.(isSaving);
  }, [isSaving, onSavingChange]);

  useEffect(() => {
    const el = titleInputRef.current;
    if (!el) return;
    if (typeof CSS !== 'undefined' && CSS.supports?.('field-sizing', 'content')) return;
    el.style.height = 'auto';
    el.style.height = `${el.scrollHeight}px`;
  }, [title, node.id]);

  const debounceRef = useRef<number | null>(null);
  const maxWaitRef = useRef<number | null>(null);
  const inFlightNodesRef = useRef<Set<string>>(new Set());
  const activeNodeIdRef = useRef<string>(node.id);
  const latestTitleRef = useRef<string>(node.title);
  const latestContentRef = useRef<string>(node.content_md ?? '');
  const latestRevisionRef = useRef<number>(node.current_revision);
  const isDirtyRef = useRef<boolean>(false);
  const hasConflictRef = useRef<boolean>(false);
  const isComposingRef = useRef<boolean>(false);
  const latestRemoteRef = useRef<{ revision: number; title: string; content: string }>({
    revision: node.current_revision,
    title: node.title,
    content: node.content_md ?? '',
  });

  latestRemoteRef.current = {
    revision: node.current_revision,
    title: node.title,
    content: node.content_md ?? '',
  };

  const clearAutosaveTimers = useCallback(() => {
    if (debounceRef.current !== null) {
      window.clearTimeout(debounceRef.current);
      debounceRef.current = null;
    }
    if (maxWaitRef.current !== null) {
      window.clearTimeout(maxWaitRef.current);
      maxWaitRef.current = null;
    }
  }, []);

  useEffect(() => () => clearAutosaveTimers(), [clearAutosaveTimers]);

  // Sync on node switch or clean remote revision bump.
  useEffect(() => {
    clearAutosaveTimers();
    activeNodeIdRef.current = node.id;
    latestTitleRef.current = node.title;
    latestContentRef.current = node.content_md ?? '';
    latestRevisionRef.current = node.current_revision;
    isDirtyRef.current = false;
    hasConflictRef.current = false;
    isComposingRef.current = false;
    pendingRemoteRevRef.current = null;

    setTitle(node.title);
    setContent(node.content_md ?? '');
    setRevision(node.current_revision);
    setIsDirty(false);
    setIsSaving(inFlightNodesRef.current.has(node.id));
    setIsComposing(false);
    setConflict(null);
    setConflictDialogOpen(false);

    // Oversized protection auto-defaults to Source mode.
    const raw = node.content_md ?? '';
    const blocks = parseTopLevelBlocks(raw).blocks.length;
    if (raw.length > OVERSIZED_BYTES || blocks > OVERSIZED_BLOCKS) {
      if (viewMode === 'edit') {
        onViewModeChange('source');
        pushToast('文档体积较大，已自动以源码模式打开以保证流畅度', 'warn');
      }
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [node.id]);

  // Handle remote revision updates while guarding IME composition.
  useEffect(() => {
    if (node.current_revision <= latestRevisionRef.current) return;
    if (isComposingRef.current) {
      pendingRemoteRevRef.current = node.current_revision;
      return;
    }
    if (isDirtyRef.current) {
      clearAutosaveTimers();
      hasConflictRef.current = true;
      setConflict({
        nodeId: node.id,
        baseRevision: latestRevisionRef.current,
        latestRevision: node.current_revision,
        latestContent: node.content_md ?? '',
        localContent: latestContentRef.current,
      });
      updateTabMeta(node.id, { hasConflict: true });
      return;
    }
    latestTitleRef.current = node.title;
    latestContentRef.current = node.content_md ?? '';
    latestRevisionRef.current = node.current_revision;
    setTitle(node.title);
    setContent(node.content_md ?? '');
    setRevision(node.current_revision);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [node.current_revision, node.content_md, node.id]);

  const handleCompositionChange = (composing: boolean) => {
    isComposingRef.current = composing;
    setIsComposing(composing);
    if (!composing && pendingRemoteRevRef.current !== null) {
      const pendingRev = pendingRemoteRevRef.current;
      pendingRemoteRevRef.current = null;
      const remote = latestRemoteRef.current;
      if (pendingRev <= latestRevisionRef.current || remote.revision <= latestRevisionRef.current) return;
      if (isDirtyRef.current) {
        clearAutosaveTimers();
        hasConflictRef.current = true;
        setConflict({
          nodeId: node.id,
          baseRevision: latestRevisionRef.current,
          latestRevision: remote.revision,
          latestContent: remote.content,
          localContent: latestContentRef.current,
        });
        updateTabMeta(node.id, { hasConflict: true });
      } else {
        latestTitleRef.current = remote.title;
        latestContentRef.current = remote.content;
        latestRevisionRef.current = remote.revision;
        setTitle(remote.title);
        setContent(remote.content);
        setRevision(remote.revision);
      }
    }
  };

  const preflight = useMemo(() => runSyntaxPreflight(content), [content]);
  const hasOutlineHeadings = useMemo(() => extractOutlineHeadings(content).length > 0, [content]);

  const performSave = useCallback(
    async (opts?: { manual?: boolean; overrideExpected?: number; overrideContent?: string; changeSource?: 'web_manual' | 'web_autosave' | 'conflict_resolution' }) => {
      const saveNodeId = activeNodeIdRef.current;
      if (inFlightNodesRef.current.has(saveNodeId)) return;
      if (hasConflictRef.current && !opts?.overrideExpected) return;
      clearAutosaveTimers();

      const sentTitle = (latestTitleRef.current || '').trim() || 'Untitled';
      const sentContent = opts?.overrideContent ?? latestContentRef.current;
      const sentExpected = opts?.overrideExpected ?? latestRevisionRef.current;

      inFlightNodesRef.current.add(saveNodeId);
      if (activeNodeIdRef.current === saveNodeId) setIsSaving(true);
      try {
        const updated = await nodesApi.updateContent(saveNodeId, {
          expected_revision: sentExpected,
          title: sentTitle,
          content_md: sentContent,
          change_source: opts?.changeSource ?? (opts?.manual ? 'web_manual' : 'web_autosave'),
          is_checkpoint: opts?.manual ?? false,
        });
        const stillSameNode = activeNodeIdRef.current === saveNodeId;
        const editedWhileSaving =
          stillSameNode &&
          (latestContentRef.current !== sentContent ||
            ((latestTitleRef.current || '').trim() || 'Untitled') !== sentTitle);

        if (stillSameNode) {
          latestRevisionRef.current = updated.current_revision;
          hasConflictRef.current = false;
          setRevision(updated.current_revision);
          setConflict(null);
          setConflictDialogOpen(false);
          if (!editedWhileSaving) {
            latestTitleRef.current = updated.title;
            latestContentRef.current = updated.content_md ?? '';
            isDirtyRef.current = false;
            setTitle(updated.title);
            setContent(updated.content_md ?? '');
            setIsDirty(false);
          }
        }
        updateTabMeta(saveNodeId, {
          titleSnapshot: updated.title,
          isDirty: editedWhileSaving,
          hasConflict: false,
        });
        onSaved(updated);
        if (opts?.manual) pushToast(`已创建检查点 r${updated.current_revision}`, 'ok');
        if (editedWhileSaving) {
          if (debounceRef.current) window.clearTimeout(debounceRef.current);
          debounceRef.current = window.setTimeout(() => void performSave({ manual: false }), 1500);
        }
      } catch (err) {
        if (activeNodeIdRef.current === saveNodeId) {
          if (err instanceof ApiError && err.code === 'ERR_REVISION_CONFLICT') {
            const d = err.details as {
              latest_revision?: number;
              latest_content_md?: string;
              latest_author_label?: string;
            };
            hasConflictRef.current = true;
            clearAutosaveTimers();
            setConflict({
              nodeId: saveNodeId,
              baseRevision: sentExpected,
              latestRevision: d.latest_revision ?? sentExpected + 1,
              latestContent: d.latest_content_md ?? '',
              localContent: latestContentRef.current,
              latestAuthor: d.latest_author_label,
            });
            updateTabMeta(saveNodeId, { hasConflict: true });
            pushToast('检测到版本冲突，已暂停自动保存', 'danger');
          } else {
            pushToast(err instanceof Error ? err.message : '保存失败', 'danger');
          }
        }
      } finally {
        inFlightNodesRef.current.delete(saveNodeId);
        if (activeNodeIdRef.current === saveNodeId) setIsSaving(false);
      }
    },
    [clearAutosaveTimers, onSaved, pushToast, updateTabMeta]
  );

  const scheduleAutosave = () => {
    if (hasConflictRef.current) return;
    if (debounceRef.current) window.clearTimeout(debounceRef.current);
    debounceRef.current = window.setTimeout(() => void performSave({ manual: false }), 1500);
    if (!maxWaitRef.current) {
      maxWaitRef.current = window.setTimeout(() => void performSave({ manual: false }), 15000);
    }
  };

  const handleEdit = (nextMD: string) => {
    latestContentRef.current = nextMD;
    isDirtyRef.current = true;
    setContent(nextMD);
    setIsDirty(true);
    updateTabMeta(node.id, { isDirty: true });
    scheduleAutosave();
  };

  const handleTitleChange = (nextTitle: string) => {
    latestTitleRef.current = nextTitle;
    isDirtyRef.current = true;
    setTitle(nextTitle);
    setIsDirty(true);
    updateTabMeta(node.id, { titleSnapshot: nextTitle, isDirty: true });
    scheduleAutosave();
  };

  // Cmd/Ctrl+S manual checkpoint (yields when CodeMirror already handled Mod-s)
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.defaultPrevented) return;
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 's') {
        e.preventDefault();
        void performSave({ manual: true });
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [performSave]);

  const handleFilePicked = async (files: FileList | null) => {
    if (!files || files.length === 0) return;
    const f = files[0]!;
    const lower = f.name.toLowerCase();
    if (lower.endsWith('.html') || lower.endsWith('.htm') || lower.endsWith('.zip')) {
      onRequestUploadArtifact();
      return;
    }
    try {
      const uploaded = await uploadMediaFile(node.space_id, f);
      handleEdit(`${content.trimEnd()}\n\n${uploaded.markdown}\n`);
      pushToast(uploaded.deduplicated ? '已命中空间去重秒传' : '媒体上传成功', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '上传失败', 'danger');
    }
  };

  const handleUpdateMeta = useCallback(
    async (patch: {
      doc_type?: DocType;
      item_type_id?: string | null;
      icon?: SpaceIcon | null;
      cover?: DocumentCover | null;
      meta?: Record<string, unknown>;
      tags?: string[];
    }) => {
      try {
        await nodesApi.updateMetadata(node.id, {
          expected_revision: latestRevisionRef.current,
          ...patch,
        });
        const fresh = await nodesApi.get(node.id);
        onSaved(fresh);
      } catch (err) {
        pushToast(err instanceof Error ? err.message : '更新文档属性失败', 'danger');
      }
    },
    [node.id, onSaved, pushToast]
  );

  const isSplit = viewMode === 'split';

  return (
    <div
      ref={scrollRootRef}
      className={`wb-workspace-main ${isSplit ? 'is-split-host' : ''}`}
      data-tab-id={tabId}
      onDragOver={(e) => e.preventDefault()}
      onDrop={(e) => {
        if (e.dataTransfer?.files?.length) {
          e.preventDefault();
          void handleFilePicked(e.dataTransfer.files);
        }
      }}
    >
      <input
        ref={fileInputRef}
        type="file"
        hidden
        onChange={(e) => {
          void handleFilePicked(e.target.files);
          e.target.value = '';
        }}
      />

      {conflict ? (
        <div className="wb-banner is-danger" role="alert">
          <span>
            版本冲突：本地基于 r{conflict.baseRevision}，远端已更新至 r{conflict.latestRevision}（已暂停自动保存）
          </span>
          <button type="button" className="budde-btn is-compact is-danger" onClick={() => setConflictDialogOpen(true)}>
            查看差异并合并
          </button>
        </div>
      ) : null}

      {viewMode === 'edit' && !preflight.ok ? (
        <div className="wb-banner is-warn" role="status">
          <span>{preflight.issues[0]?.reason ?? '检测到未闭合语法，已采用保护展示'}</span>
          <button type="button" className="budde-btn is-compact" onClick={() => onViewModeChange('source')}>
            切回源码定位第 {preflight.issues[0]?.line ?? 1} 行
          </button>
        </div>
      ) : null}

      <Suspense fallback={<div style={{ padding: '32px', color: 'var(--text-3-aa)' }}>加载编辑器…</div>}>
        {viewMode === 'split' ? (
          <LazySplit
            spaceId={node.space_id}
            value={content}
            splitRatio={splitRatio}
            readOnly={Boolean(node.deleted_at)}
            onChange={handleEdit}
            onSplitRatioChange={setSplitRatio}
            onSave={() => void performSave({ manual: true })}
          />
        ) : viewMode === 'mindmap' ? (
          <LazyMindmap
            title={title}
            markdown={content}
            readOnly={Boolean(node.deleted_at)}
            onTitleChange={handleTitleChange}
            onChange={handleEdit}
          />
        ) : viewMode === 'source' ? (
          <div style={{ height: '100%' }}>
            <LazyCodeMirror
              value={content}
              readOnly={Boolean(node.deleted_at)}
              onChange={handleEdit}
              onSave={() => void performSave({ manual: true })}
            />
          </div>
        ) : (
          <div className={`wb-doc-canvas-shell ${outlineOpen && hasOutlineHeadings ? 'has-outline-open' : ''}`}>
            <DocumentOutlineRail title={title} markdown={content} scrollRootRef={scrollRootRef} />
            <div className="wb-doc-stage">
              <DocumentHeader
                node={node}
                title={title}
                titleInputRef={titleInputRef}
                readOnly={Boolean(node.deleted_at)}
                docTypes={docTypes}
                onTitleChange={handleTitleChange}
                onTitleEnter={() => {
                  const proseEl = scrollRootRef.current?.querySelector('.tiptap') as HTMLElement | null;
                  proseEl?.focus();
                }}
                onUpdateMeta={handleUpdateMeta}
                onManageDocTypes={onManageDocTypes}
                onAutoEnrollWorkflow={onAutoEnrollWorkflow}
              />
              <LazyTiptap
                spaceId={node.space_id}
                value={content}
                readOnly={Boolean(node.deleted_at)}
                onChange={handleEdit}
                onCompositionChange={handleCompositionChange}
                onRequestUploadImage={() => fileInputRef.current?.click()}
                onRequestUploadArtifact={onRequestUploadArtifact}
                onRequestInsertEmbed={() => setEmbedDialogOpen(true)}
                onRequestInsertCanvas={() => setCanvasDialogOpen(true)}
                onOpenComments={onOpenComments}
                onRequestCommentQuote={onRequestCommentQuote}
              />
            </div>
          </div>
        )}
      </Suspense>

      {embedDialogOpen ? (
        <Suspense fallback={null}>
          <LazyInsertEmbedDialog
            open={embedDialogOpen}
            onOpenChange={setEmbedDialogOpen}
            spaceId={node.space_id}
            onInsert={(artifactId) => {
              const snippet = `![[${artifactId}|display=card,height=420]]`;
              handleEdit(`${content.trimEnd()}\n\n${snippet}\n`);
            }}
          />
        </Suspense>
      ) : null}

      {canvasDialogOpen ? (
        <Suspense fallback={null}>
          <LazyInsertCanvasDialog
            open={canvasDialogOpen}
            onOpenChange={setCanvasDialogOpen}
            spaceId={node.space_id}
            onInsert={(canvasId) => {
              const snippet = `![[${canvasId}|display=canvas,height=440]]`;
              handleEdit(`${content.trimEnd()}\n\n${snippet}\n`);
            }}
          />
        </Suspense>
      ) : null}

      {exportOpen && onExportOpenChange ? (
        <Suspense fallback={null}>
          <LazyExportDialog
            open={exportOpen}
            onOpenChange={onExportOpenChange}
            node={node}
            title={title}
            markdown={content}
          />
        </Suspense>
      ) : null}

      {conflictDialogOpen && conflict ? (
        <Suspense fallback={null}>
          <LazyConflictMergeDialog
            conflict={conflict}
            onClose={() => setConflictDialogOpen(false)}
            onKeepLocal={() => {
              void performSave({
                overrideExpected: conflict.latestRevision,
                overrideContent: content,
                changeSource: 'conflict_resolution',
                manual: true,
              });
            }}
            onLoadLatest={() => {
              clearAutosaveTimers();
              hasConflictRef.current = false;
              latestContentRef.current = conflict.latestContent;
              latestRevisionRef.current = conflict.latestRevision;
              isDirtyRef.current = false;
              setContent(conflict.latestContent);
              setRevision(conflict.latestRevision);
              setIsDirty(false);
              setConflict(null);
              setConflictDialogOpen(false);
              updateTabMeta(node.id, { isDirty: false, hasConflict: false });
            }}
            onApplyMerged={(merged) => {
              latestContentRef.current = merged;
              setContent(merged);
              void performSave({
                overrideExpected: conflict.latestRevision,
                overrideContent: merged,
                changeSource: 'conflict_resolution',
                manual: true,
              });
            }}
          />
        </Suspense>
      ) : null}
    </div>
  );
}

export default MarkdownEditorHost;
