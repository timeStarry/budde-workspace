import { type KeyboardEvent as ReactKeyboardEvent, type PointerEvent as ReactPointerEvent, useEffect, useMemo, useRef, useState } from 'react';
import { useVirtualizer } from '@tanstack/react-virtual';
import {
  ChevronDown,
  ChevronRight,
  Copy,
  Crosshair,
  FileCode2,
  FilePlus2,
  FileText,
  FolderInput,
  Link2,
  MoreHorizontal,
  Pencil,
  Pin,
  PinOff,
  Plus,
  Sparkles,
  Trash2,
  Upload,
} from 'lucide-react';
import { useTreeUiStore } from '../../app/stores/treeUiStore';
import type { TreeNodeSummary } from '../../shared/api/types';
import { ColorDot, Dropdown } from '../../shared/ui/Primitives';
import { useToastStore } from '../../shared/ui/Toast';
import { buildDocumentUrl, copyToClipboard, formatAgentNodeCitation } from '../../shared/utils/copyText';
import { computeDropPosition, flattenVisibleTree, isDescendant, type NormalizedTreeIndex } from './treeUtils';

const EMPTY_IDS: string[] = [];

export function RecursiveTree({
  index,
  spaceSlug,
  selectedNodeId,
  onSelectNode,
  onCreateChild,
  onUploadChildArtifact,
  onRenameNode,
  onDeleteNode,
  onMoveIntraSpace,
  onOpenCrossSpaceMove,
}: {
  index: NormalizedTreeIndex;
  spaceSlug?: string;
  selectedNodeId: string | null;
  onSelectNode: (node: TreeNodeSummary, preview: boolean) => void;
  onCreateChild: (parentId: string | null) => void;
  onUploadChildArtifact: (parentId: string | null) => void;
  onRenameNode: (node: TreeNodeSummary) => void;
  onDeleteNode: (node: TreeNodeSummary, mode: 'cascade_trash' | 'reparent_children') => void;
  onMoveIntraSpace: (nodeId: string, anchorId: string, position: 'before' | 'inside' | 'after') => void;
  onOpenCrossSpaceMove: (node: TreeNodeSummary) => void;
}) {
  const scrollRef = useRef<HTMLDivElement>(null);
  const pushToast = useToastStore((s) => s.push);
  const expandedList = useTreeUiStore((s) => s.expandedBySpace[index.spaceId] ?? EMPTY_IDS);
  const pinnedList = useTreeUiStore((s) => s.pinnedBySpace[index.spaceId] ?? EMPTY_IDS);
  const focusedRootId = useTreeUiStore((s) => s.focusedRootBySpace[index.spaceId] ?? null);
  const filterQuery = useTreeUiStore((s) => s.filterQuery);
  const toggleExpanded = useTreeUiStore((s) => s.toggleExpanded);
  const setExpanded = useTreeUiStore((s) => s.setExpanded);
  const togglePinned = useTreeUiStore((s) => s.togglePinned);
  const unpinNode = useTreeUiStore((s) => s.unpinNode);
  const setFocusedRoot = useTreeUiStore((s) => s.setFocusedRoot);

  const [pinnedOpen, setPinnedOpen] = useState(true);

  const expandedSet = useMemo(() => new Set(expandedList), [expandedList]);
  const pinnedSet = useMemo(() => new Set(pinnedList), [pinnedList]);
  const pinnedNodes = useMemo(
    () => pinnedList.map((id) => index.nodesById[id]).filter((n): n is TreeNodeSummary => Boolean(n)),
    [pinnedList, index.nodesById]
  );

  const rows = useMemo(
    () => flattenVisibleTree(index, expandedSet, focusedRootId, filterQuery),
    [index, expandedSet, focusedRootId, filterQuery]
  );

  const virtualizer = useVirtualizer({
    count: rows.length,
    getScrollElement: () => scrollRef.current,
    estimateSize: () => 30,
    overscan: 8,
  });

  const [draggingId, setDraggingId] = useState<string | null>(null);
  const [dropState, setDropState] = useState<{ targetId: string; pos: 'before' | 'inside' | 'after' } | null>(null);
  const dropStateRef = useRef<{ targetId: string; pos: 'before' | 'inside' | 'after' } | null>(null);
  const hoverExpandTimer = useRef<number | null>(null);
  const dragCleanupRef = useRef<(() => void) | null>(null);

  const updateDropState = (next: { targetId: string; pos: 'before' | 'inside' | 'after' } | null) => {
    dropStateRef.current = next;
    setDropState(next);
  };

  const clearTimer = () => {
    if (hoverExpandTimer.current !== null) {
      window.clearTimeout(hoverExpandTimer.current);
      hoverExpandTimer.current = null;
    }
  };

  useEffect(() => {
    return () => {
      clearTimer();
      dragCleanupRef.current?.();
    };
  }, []);

  const handleRowPointerDown = (e: ReactPointerEvent, nodeId: string) => {
    if (e.button !== 0 || (e.target as HTMLElement).closest('button')) return;
    dragCleanupRef.current?.();
    const startY = e.clientY;
    let started = false;
    const onMove = (ev: PointerEvent) => {
      if (!started && Math.abs(ev.clientY - startY) > 6) {
        started = true;
        setDraggingId(nodeId);
      }
      if (!started) return;
      const el = document.elementFromPoint(ev.clientX, ev.clientY)?.closest('[data-tree-row-id]') as HTMLElement | null;
      if (!el) {
        updateDropState(null);
        clearTimer();
        return;
      }
      const targetId = el.dataset.treeRowId!;
      if (isDescendant(index, nodeId, targetId)) {
        updateDropState(null);
        clearTimer();
        return;
      }
      const rect = el.getBoundingClientRect();
      const pos = computeDropPosition(ev.clientY, rect.top, rect.height);
      updateDropState({ targetId, pos });
      if (pos === 'inside') {
        const target = index.nodesById[targetId];
        if (target?.has_children && !expandedSet.has(targetId) && hoverExpandTimer.current === null) {
          hoverExpandTimer.current = window.setTimeout(() => {
            setExpanded(index.spaceId, targetId, true);
            hoverExpandTimer.current = null;
          }, 600);
        }
      } else {
        clearTimer();
      }
    };
    const cleanup = () => {
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerup', onUp);
      window.removeEventListener('pointercancel', onCancel);
      clearTimer();
      dragCleanupRef.current = null;
    };
    const onCancel = () => {
      cleanup();
      setDraggingId(null);
      updateDropState(null);
    };
    const onUp = () => {
      cleanup();
      const finalDrop = dropStateRef.current;
      if (started && finalDrop && finalDrop.targetId !== nodeId) {
        onMoveIntraSpace(nodeId, finalDrop.targetId, finalDrop.pos);
      }
      setDraggingId(null);
      updateDropState(null);
    };
    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', onUp);
    window.addEventListener('pointercancel', onCancel);
    dragCleanupRef.current = onCancel;
  };

  const handleTreeItemKeyDown = (e: ReactKeyboardEvent, rowIdx: number) => {
    const item = rows[rowIdx];
    if (!item) return;
    const focusRow = (idx: number) => {
      const target = rows[idx];
      if (!target) return;
      virtualizer.scrollToIndex(idx, { align: 'auto' });
      requestAnimationFrame(() => {
        const el = scrollRef.current?.querySelector<HTMLElement>(`[data-tree-row-id="${target.id}"]`);
        el?.focus();
      });
    };
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      if (rowIdx + 1 < rows.length) focusRow(rowIdx + 1);
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      if (rowIdx - 1 >= 0) focusRow(rowIdx - 1);
    } else if (e.key === 'ArrowRight') {
      e.preventDefault();
      if (item.hasChildren && !item.isExpanded) {
        setExpanded(index.spaceId, item.id, true);
      } else if (item.hasChildren && rowIdx + 1 < rows.length) {
        focusRow(rowIdx + 1);
      }
    } else if (e.key === 'ArrowLeft') {
      e.preventDefault();
      if (item.hasChildren && item.isExpanded) {
        setExpanded(index.spaceId, item.id, false);
      } else if (item.node.parent_id) {
        const parentIdx = rows.findIndex((r) => r.id === item.node.parent_id);
        if (parentIdx >= 0) focusRow(parentIdx);
      }
    } else if (e.key === 'Enter' || e.key === ' ') {
      if ((e.target as HTMLElement).closest('button')) return;
      e.preventDefault();
      onSelectNode(item.node, e.key === ' ');
    }
  };

  const focusedNode = focusedRootId ? index.nodesById[focusedRootId] : null;

  return (
    <div ref={scrollRef} className="wb-tree-scroll">
      {pinnedNodes.length > 0 && !filterQuery ? (
        <section className="wb-pinned-section" aria-label="置顶文档">
          <button
            type="button"
            className="wb-pinned-head"
            aria-expanded={pinnedOpen}
            onClick={() => setPinnedOpen((v) => !v)}
          >
            <span style={{ display: 'inline-flex', alignItems: 'center', gap: '4px' }}>
              {pinnedOpen ? <ChevronDown size={11} /> : <ChevronRight size={11} />}
              <Pin size={11} aria-hidden="true" />
              <span>置顶文档</span>
            </span>
            <span className="tnum wb-pinned-count">{pinnedNodes.length}</span>
          </button>
          {pinnedOpen ? (
            <div className="wb-pinned-list">
              {pinnedNodes.map((pn) => {
                const isSelected = selectedNodeId === pn.id;
                return (
                  <div key={pn.id} className={`wb-tree-row wb-pinned-row ${isSelected ? 'is-selected' : ''}`}>
                    <button
                      type="button"
                      style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', flex: 1, minWidth: 0, border: 'none', background: 'transparent', color: 'inherit', font: 'inherit', textAlign: 'left', padding: 0, cursor: 'pointer' }}
                      onClick={() => onSelectNode(pn, true)}
                      onDoubleClick={() => onSelectNode(pn, false)}
                    >
                      {pn.node_kind === 'html_artifact' ? (
                        <FileCode2 size={13} aria-hidden="true" style={{ flexShrink: 0, color: 'var(--accent-text)' }} />
                      ) : (
                        <FileText size={13} aria-hidden="true" style={{ flexShrink: 0 }} />
                      )}
                      <span className="wb-tree-title">{pn.title}</span>
                    </button>
                    <button
                      type="button"
                      className="wb-tree-chev wb-pinned-unpin"
                      aria-label={`取消置顶 ${pn.title}`}
                      title="取消置顶"
                      onClick={(e) => {
                        e.stopPropagation();
                        unpinNode(index.spaceId, pn.id);
                      }}
                    >
                      <PinOff size={11} />
                    </button>
                  </div>
                );
              })}
            </div>
          ) : null}
        </section>
      ) : null}

      {focusedNode ? (
        <div className="wb-card" style={{ marginBottom: '8px', flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' }}>
          <span style={{ fontSize: '11.5px', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
            聚焦：{focusedNode.title}
          </span>
          <button type="button" className="budde-btn is-compact" onClick={() => setFocusedRoot(index.spaceId, null)}>
            返回
          </button>
        </div>
      ) : null}

      {rows.length === 0 ? (
        <div style={{ padding: '16px 8px', textAlign: 'center', color: 'var(--text-3-aa)', fontSize: '12px' }}>
          {filterQuery ? '未找到匹配文档' : '暂无文档，点击上方新建'}
        </div>
      ) : (
        <div role="tree" aria-label="空间文档目录" style={{ height: `${virtualizer.getTotalSize()}px`, position: 'relative', width: '100%' }}>
          {virtualizer.getVirtualItems().map((vRow) => {
            const item = rows[vRow.index]!;
            const isSelected = selectedNodeId === item.id;
            const isPinned = pinnedSet.has(item.id);
            const dropClass =
              dropState?.targetId === item.id && draggingId !== item.id
                ? `is-drop-${dropState.pos}`
                : '';

            return (
              <div
                key={item.id}
                data-tree-row-id={item.id}
                role="treeitem"
                aria-level={item.relativeDepth + 1}
                aria-expanded={item.hasChildren ? item.isExpanded : undefined}
                aria-selected={isSelected}
                tabIndex={isSelected || (!selectedNodeId && vRow.index === 0) ? 0 : -1}
                className={`wb-tree-row ${isSelected ? 'is-selected' : ''} ${dropClass}`}
                style={{
                  position: 'absolute',
                  top: 0,
                  left: 0,
                  width: '100%',
                  transform: `translateY(${vRow.start}px)`,
                  paddingLeft: `${4 + item.visualDepth * 14}px`,
                }}
                onPointerDown={(e) => handleRowPointerDown(e, item.id)}
                onKeyDown={(e) => handleTreeItemKeyDown(e, vRow.index)}
                onClick={() => onSelectNode(item.node, true)}
                onDoubleClick={() => onSelectNode(item.node, false)}
              >
                {item.visualDepth > 0 ? (
                  <span className="wb-tree-guides" aria-hidden="true">
                    {Array.from({ length: item.visualDepth }).map((_, gIdx) => (
                      <span
                        key={gIdx}
                        className="wb-tree-guide-line"
                        style={{ left: `${12 + gIdx * 14}px` }}
                      />
                    ))}
                  </span>
                ) : null}
                <button
                  type="button"
                  className="wb-tree-chev"
                  aria-label={item.isExpanded ? '折叠子文档' : '展开子文档'}
                  style={{ visibility: item.hasChildren ? 'visible' : 'hidden' }}
                  onClick={(e) => {
                    e.stopPropagation();
                    toggleExpanded(index.spaceId, item.id);
                  }}
                >
                  {item.isExpanded ? <ChevronDown size={12} /> : <ChevronRight size={12} />}
                </button>
                {item.node.node_kind === 'html_artifact' ? (
                  <FileCode2 size={14} aria-hidden="true" style={{ flexShrink: 0, color: 'var(--accent-text)' }} />
                ) : (
                  <FileText size={14} aria-hidden="true" style={{ flexShrink: 0 }} />
                )}
                <span className="wb-tree-title">{item.node.title}</span>
                {isPinned ? (
                  <Pin size={10} className="wb-tree-pin-mark" aria-label="已置顶" />
                ) : null}
                {item.node.lifecycle_badge ? (
                  <span title={item.node.lifecycle_badge.stage_name || item.node.lifecycle_badge.status} style={{ display: 'inline-flex', flexShrink: 0 }}>
                    <ColorDot token={item.node.lifecycle_badge.color_token} size={6} />
                  </span>
                ) : null}
                {item.node.has_unread_agent_activity ? (
                  <span className="wb-unread-agent-dot" title="有未读 Agent 动态" aria-label="有未读 Agent 动态" />
                ) : null}
                {item.isCapped ? <span className="wb-tree-depth-badge">L{item.relativeDepth + 1}</span> : null}
                <div className="wb-tree-row-actions" onClick={(e) => e.stopPropagation()}>
                  <button
                    type="button"
                    className="wb-tree-chev"
                    aria-label="新建子文档"
                    onClick={() => onCreateChild(item.id)}
                  >
                    <Plus size={12} />
                  </button>
                  <Dropdown
                    ariaLabel="文档操作菜单"
                    align="end"
                    trigger={<MoreHorizontal size={13} />}
                    options={[
                      { value: 'pin', label: isPinned ? '取消置顶' : '置顶文档', icon: isPinned ? <PinOff size={14} /> : <Pin size={14} /> },
                      { value: 'new-child', label: '新建子 Markdown 文档', icon: <FilePlus2 size={14} />, dividerBefore: true },
                      { value: 'new-artifact', label: '上传子 HTML 产物', icon: <Upload size={14} /> },
                      { value: 'rename', label: '重命名', icon: <Pencil size={14} />, dividerBefore: true },
                      { value: 'focus', label: '聚焦此子树', icon: <Crosshair size={14} /> },
                      { value: 'move-space', label: '移动到其他空间…', icon: <FolderInput size={14} /> },
                      { value: 'copy-id', label: '复制文档 ID', icon: <Copy size={14} />, dividerBefore: true },
                      { value: 'copy-agent', label: '复制 Agent 引用', icon: <Sparkles size={14} /> },
                      ...(spaceSlug ? [{ value: 'copy-link', label: '复制文档链接', icon: <Link2 size={14} /> }] : []),
                      { value: 'trash-cascade', label: '移入回收站（含子文档）', icon: <Trash2 size={14} />, danger: true, dividerBefore: true },
                      { value: 'trash-reparent', label: '仅删此文档（提升子文档）', icon: <Trash2 size={14} />, danger: true },
                    ]}
                    onSelect={(val) => {
                      if (val === 'pin') togglePinned(index.spaceId, item.id);
                      else if (val === 'new-child') onCreateChild(item.id);
                      else if (val === 'new-artifact') onUploadChildArtifact(item.id);
                      else if (val === 'rename') onRenameNode(item.node);
                      else if (val === 'focus') setFocusedRoot(index.spaceId, item.id);
                      else if (val === 'move-space') onOpenCrossSpaceMove(item.node);
                      else if (val === 'copy-id') {
                        void copyToClipboard(item.node.id).then((ok) =>
                          pushToast(ok ? '已复制文档 ID' : '复制失败', ok ? 'ok' : 'danger')
                        );
                      } else if (val === 'copy-agent') {
                        void copyToClipboard(formatAgentNodeCitation(item.node.title, item.node.id, item.node.space_id)).then((ok) =>
                          pushToast(ok ? '已复制 Agent 引用' : '复制失败', ok ? 'ok' : 'danger')
                        );
                      } else if (val === 'copy-link' && spaceSlug) {
                        void copyToClipboard(buildDocumentUrl(spaceSlug, item.node.id)).then((ok) =>
                          pushToast(ok ? '已复制文档链接' : '复制失败', ok ? 'ok' : 'danger')
                        );
                      } else if (val === 'trash-cascade') onDeleteNode(item.node, 'cascade_trash');
                      else if (val === 'trash-reparent') onDeleteNode(item.node, 'reparent_children');
                    }}
                  />
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
