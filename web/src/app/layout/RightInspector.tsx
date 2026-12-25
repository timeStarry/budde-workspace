import { lazy, Suspense, useEffect, useMemo, useRef, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { Archive, ArchiveRestore, ChevronsRight, FileCode2, Globe, History, Link2, ListTree, MessageSquare, RotateCcw, Settings2, Shield, Trash2 } from 'lucide-react';
import { artifactsApi, egressApi, nodesApi, spacesApi } from '../../shared/api/endpoints';
import { ApiError } from '../../shared/api/client';
import type {
  ArtifactFileContentResponse,
  ArtifactFilesResponse,
  CspProfile,
  NodeDetail,
  NodeLinksResponse,
  NodeRevisionSummary,
  PublishTargetDTO,
  SpaceEgressPolicy,
  SpaceSummary,
} from '../../shared/api/types';
import type { RightPanelTab } from '../stores/layoutStore';
import { NodeCommentsPanel } from '../../features/collab/NodeCommentsPanel';
import { formatPolicyPresetBadge } from '../../features/egress/policyPresets';
import { extractOutlineHeadings } from '../../features/editor/components/outlineUtils';
import { Dialog } from '../../shared/ui/Dialog';
import { Dropdown, Switch } from '../../shared/ui/Primitives';
import { useToastStore } from '../../shared/ui/Toast';

const NodeEgressPanel = lazy(() => import('../../features/egress/NodeEgressPanel'));

const TAB_LABELS: Record<Exclude<RightPanelTab, null>, string> = {
  toc: '目录大纲',
  history: '修订历史',
  links: '双向链接',
  comments: '行内评论',
  egress: '分享与发布',
  artifact_files: '产物文件',
  space_settings: '空间设置',
};

interface HeadingItem {
  level: number;
  text: string;
  line: number;
}

function extractHeadings(md: string): HeadingItem[] {
  const out: HeadingItem[] = [];
  let inFence = false;
  const lines = md.split('\n');
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]!;
    if (/^```|^~~~/.test(line.trim())) {
      inFence = !inFence;
      continue;
    }
    if (inFence) continue;
    const m = /^(#{1,3})\s+(.+?)\s*$/.exec(line);
    if (m) {
      out.push({ level: m[1]!.length, text: m[2]!.replace(/\s+#+$/, ''), line: i + 1 });
    }
  }
  return out;
}

function renderUnifiedDiff(diff: string) {
  if (!diff.trim()) {
    return <pre className="wb-diff-pre">无文本差异</pre>;
  }
  const lines = diff.split('\n');
  return (
    <pre className="wb-diff-pre">
      {lines.map((line, idx) => {
        if (line.startsWith('+') && !line.startsWith('+++')) {
          return (
            <span key={idx} className="wb-diff-add">
              {line}
            </span>
          );
        }
        if (line.startsWith('-') && !line.startsWith('---')) {
          return (
            <span key={idx} className="wb-diff-del">
              {line}
            </span>
          );
        }
        return (
          <span key={idx}>
            {line}
            {'\n'}
          </span>
        );
      })}
    </pre>
  );
}

const EGRESS_LABELS: Array<{ key: keyof SpaceEgressPolicy; label: string; hint: string }> = [
  { key: 'allow_public_share', label: '允许公开分享', hint: '允许生成外部只读分享链接' },
  { key: 'require_share_password', label: '分享强制密码', hint: '所有新建分享链接必须设置访问口令' },
  { key: 'allow_raw_markdown_download', label: '允许下载原文', hint: '允许查看者下载原始 Markdown 文件' },
  { key: 'allow_artifact_external_media', label: '产物允许外链媒体', hint: '允许 HTML 产物申请加载外部 HTTPS 媒体' },
  { key: 'require_human_approval_for_mcp_egress', label: 'MCP 出站需审批', hint: '外部 Agent 分享或发布前需人工确认' },
  { key: 'mcp_draft_requires_approval', label: 'MCP 草稿需审批', hint: '外部 Agent 推送草稿前需人工确认' },
  { key: 'require_approval_for_mcp_writes', label: 'MCP 写入需审批', hint: '外部 Agent 写入前需人工确认' },
  { key: 'disable_offline_local_drafts', label: '禁用离线草稿', hint: '禁止浏览器本地持久化未保存草稿' },
];

const CSP_OPTIONS: Array<{ value: CspProfile; label: string; description: string }> = [
  { value: 'strict_offline', label: '严格离线（默认）', description: '禁外网请求，允许受限沙箱脚本' },
  { value: 'strict_offline_no_eval', label: '严格离线（禁 eval）', description: '同时禁用 unsafe-eval' },
  { value: 'allow_https_static_media', label: '允许外链 HTTPS 媒体', description: '需空间出站策略开启并确认风险' },
];

export function RightInspector({
  activeTab,
  node,
  space,
  onClose,
  onNavigateNode,
  onNodeReverted,
  onSpaceUpdated,
  onSpaceDeleted,
  onOpenLifecycleConfig,
  onOpenShareCenter,
  onOpenPublishTargets,
  onOpenPolicyModal,
  onJumpToHeading,
}: {
  activeTab: RightPanelTab;
  node: NodeDetail | null;
  space: SpaceSummary | null;
  onClose: () => void;
  onNavigateNode: (nodeId: string) => void;
  onNodeReverted: (updated: NodeDetail) => void;
  onSpaceUpdated: (updated: SpaceSummary) => void;
  onSpaceDeleted: (spaceId: string) => void;
  onOpenLifecycleConfig?: () => void;
  onOpenShareCenter?: () => void;
  onOpenPublishTargets?: () => void;
  onOpenPolicyModal?: () => void;
  onJumpToHeading?: (index: number) => void;
}) {
  const pushToast = useToastStore((s) => s.push);
  const queryClient = useQueryClient();
  const diffReqSeqRef = useRef(0);

  // History state
  const [revisions, setRevisions] = useState<NodeRevisionSummary[]>([]);
  const [selectedRev, setSelectedRev] = useState<number | null>(null);
  const [diffText, setDiffText] = useState<string | null>(null);
  const [historyBusy, setHistoryBusy] = useState(false);

  // Links state
  const [links, setLinks] = useState<NodeLinksResponse | null>(null);

  // Artifact files state
  const [artifactFiles, setArtifactFiles] = useState<ArtifactFilesResponse | null>(null);
  const [selectedFilePath, setSelectedFilePath] = useState<string | null>(null);
  const [filePreview, setFilePreview] = useState<ArtifactFileContentResponse | null>(null);
  const [cspProfile, setCspProfile] = useState<CspProfile>('strict_offline');

  // Space settings state
  const [spaceName, setSpaceName] = useState('');
  const [spaceDesc, setSpaceDesc] = useState('');
  const [policyDraft, setPolicyDraft] = useState<SpaceEgressPolicy | null>(null);
  const [policyVersion, setPolicyVersion] = useState(1);
  const [settingsBusy, setSettingsBusy] = useState(false);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [publishTargets, setPublishTargets] = useState<PublishTargetDTO[]>([]);
  const [cascadePending, setCascadePending] = useState<{ policy: SpaceEgressPolicy; shareCount: number } | null>(null);
  const [detachPending, setDetachPending] = useState<{ policy: SpaceEgressPolicy; pubCount: number } | null>(null);
  const [deletePreflight, setDeletePreflight] = useState<{
    active_node_count: number;
    trashed_node_count: number;
    media_blob_count: number;
  } | null>(null);
  const [confirmDeleteName, setConfirmDeleteName] = useState('');

  const headings = useMemo(
    () => (node?.node_kind === 'markdown' ? extractOutlineHeadings(node.content_md ?? '') : []),
    [node?.node_kind, node?.content_md]
  );

  // Load revision list when history tab opens
  useEffect(() => {
    if (activeTab !== 'history' || !node) return;
    let active = true;
    diffReqSeqRef.current += 1;
    setSelectedRev(null);
    setDiffText(null);
    nodesApi
      .revisions(node.id)
      .then((res) => {
        if (active) setRevisions(res.items);
      })
      .catch((err: Error) => {
        if (active) pushToast(err.message, 'danger');
      });
    return () => {
      active = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [activeTab, node?.id, node?.current_revision, pushToast]);

  // Load links when links tab opens
  useEffect(() => {
    if (activeTab !== 'links' || !node) return;
    let active = true;
    nodesApi
      .links(node.id)
      .then((res) => {
        if (active) setLinks(res);
      })
      .catch((err: Error) => {
        if (active) pushToast(err.message, 'danger');
      });
    return () => {
      active = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [activeTab, node?.id, node?.current_revision, pushToast]);

  // Load artifact files manifest
  useEffect(() => {
    if (activeTab !== 'artifact_files' || !node || node.node_kind !== 'html_artifact') return;
    let active = true;
    setSelectedFilePath(null);
    setFilePreview(null);
    artifactsApi
      .files(node.id)
      .then((res) => {
        if (!active) return;
        setArtifactFiles(res);
        setSelectedFilePath(res.entry_path);
      })
      .catch((err: Error) => {
        if (active) pushToast(err.message, 'danger');
      });
    artifactsApi
      .session(node.id)
      .then((s) => {
        if (active) setCspProfile(s.csp_profile);
      })
      .catch(() => {});
    return () => {
      active = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [activeTab, node?.id, node?.current_revision, pushToast]);

  // Load selected artifact file content
  useEffect(() => {
    if (activeTab !== 'artifact_files' || !node || node.node_kind !== 'html_artifact' || !selectedFilePath) {
      return;
    }
    let active = true;
    artifactsApi
      .fileContent(node.id, selectedFilePath)
      .then((res) => {
        if (active) setFilePreview(res);
      })
      .catch((err: Error) => {
        if (active) pushToast(err.message, 'danger');
      });
    return () => {
      active = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [activeTab, node?.id, node?.node_kind, selectedFilePath, pushToast]);

  // Sync space settings draft & available publish targets
  useEffect(() => {
    if (!space) return;
    setSpaceName(space.name);
    setSpaceDesc(space.description);
    setPolicyDraft(space.egress_policy);
    setPolicyVersion(space.policy_version);
  }, [space]);

  useEffect(() => {
    if (activeTab !== 'space_settings') return;
    let active = true;
    egressApi.listPublishTargets()
      .then((res) => { if (active) setPublishTargets(res.items); })
      .catch(() => {});
    return () => { active = false; };
  }, [activeTab]);

  if (!activeTab) return null;

  const inspectRevisionDiff = async (rev: NodeRevisionSummary) => {
    if (!node) return;
    const seq = ++diffReqSeqRef.current;
    setSelectedRev(rev.revision_number);
    setDiffText(null);
    setHistoryBusy(true);
    try {
      const from = rev.previous_revision ?? Math.max(1, rev.revision_number - 1);
      const res = await nodesApi.revisionDiff(node.id, from, rev.revision_number);
      if (seq === diffReqSeqRef.current) setDiffText(res.diff);
    } catch (err) {
      if (seq === diffReqSeqRef.current) {
        pushToast(err instanceof Error ? err.message : '加载差异失败', 'danger');
      }
    } finally {
      if (seq === diffReqSeqRef.current) setHistoryBusy(false);
    }
  };

  const handleRevert = async (targetRevision: number) => {
    if (!node) return;
    setHistoryBusy(true);
    try {
      const updated = await nodesApi.revert(node.id, {
        expected_revision: node.current_revision,
        target_revision: targetRevision,
      });
      onNodeReverted(updated);
      pushToast(`已无损回滚至 r${targetRevision}（新修订 r${updated.current_revision}）`, 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '回滚失败', 'danger');
    } finally {
      setHistoryBusy(false);
    }
  };

  const handleSaveSpaceMeta = async () => {
    if (!space || !spaceName.trim()) return;
    setSettingsBusy(true);
    try {
      const updated = await spacesApi.update(space.id, {
        name: spaceName.trim(),
        description: spaceDesc,
      });
      onSpaceUpdated(updated);
      pushToast('空间信息已更新', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '更新失败', 'danger');
    } finally {
      setSettingsBusy(false);
    }
  };

  const applyPolicyUpdate = async (
    nextPolicy: SpaceEgressPolicy,
    extra?: { cascade_action?: 'suspend' | 'revoke_all'; confirm_detach_publications?: boolean; allow_one_time_unpublish?: boolean }
  ) => {
    if (!space) return;
    setPolicyDraft(nextPolicy);
    setSettingsBusy(true);
    try {
      const updated = await spacesApi.updateEgressPolicy(space.id, {
        expected_policy_version: policyVersion,
        egress_policy: nextPolicy,
        ...extra,
      });
      setPolicyVersion(updated.policy_version);
      setPolicyDraft(updated.egress_policy);
      setCascadePending(null);
      setDetachPending(null);
      void queryClient.invalidateQueries({ queryKey: ['shares'] });
      void queryClient.invalidateQueries({ queryKey: ['node-shares'] });
      void queryClient.invalidateQueries({ queryKey: ['node-publications'] });
      onSpaceUpdated(updated);
      pushToast('出站策略已生效', 'ok');
    } catch (err) {
      if (err instanceof ApiError && err.code === 'ERR_ACTIVE_SHARES_EXIST') {
        const count = Number((err.details as { active_share_count?: number })?.active_share_count ?? 1);
        setCascadePending({ policy: nextPolicy, shareCount: count });
      } else if (err instanceof ApiError && err.code === 'ERR_ACTIVE_PUBLICATIONS_EXIST') {
        const count = Number((err.details as { active_publication_count?: number })?.active_publication_count ?? 1);
        setDetachPending({ policy: nextPolicy, pubCount: count });
      } else if (err instanceof ApiError && err.code === 'ERR_REVISION_CONFLICT') {
        pushToast('策略版本已变化，请刷新后重试', 'warn');
        setPolicyDraft(space.egress_policy);
      } else {
        pushToast(err instanceof Error ? err.message : '策略更新失败', 'danger');
        setPolicyDraft(space.egress_policy);
      }
    } finally {
      setSettingsBusy(false);
    }
  };

  const handleTogglePolicy = async (key: keyof SpaceEgressPolicy, nextVal: boolean) => {
    if (!policyDraft) return;
    await applyPolicyUpdate({ ...policyDraft, [key]: nextVal });
  };

  const handleArchiveToggle = async () => {
    if (!space) return;
    setSettingsBusy(true);
    try {
      const updated = space.status === 'archived'
        ? await spacesApi.unarchive(space.id)
        : await spacesApi.archive(space.id);
      onSpaceUpdated(updated);
      pushToast(updated.status === 'archived' ? '空间已归档' : '空间已恢复活跃', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '操作失败', 'danger');
    } finally {
      setSettingsBusy(false);
    }
  };

  const openDeleteDialog = async () => {
    if (!space) return;
    setConfirmDeleteName('');
    setDeleteOpen(true);
    try {
      const pf = await spacesApi.deletePreflight(space.id);
      setDeletePreflight(pf);
    } catch {
      setDeletePreflight(null);
    }
  };

  const handleSoftDelete = async () => {
    if (!space || confirmDeleteName !== space.name) return;
    setSettingsBusy(true);
    try {
      await spacesApi.softDelete(space.id, confirmDeleteName);
      setDeleteOpen(false);
      onSpaceDeleted(space.id);
      pushToast(`空间「${space.name}」已移入回收站`, 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '删除失败', 'danger');
    } finally {
      setSettingsBusy(false);
    }
  };

  const headerIcon =
    activeTab === 'toc' ? <ListTree size={14} /> :
    activeTab === 'history' ? <History size={14} /> :
    activeTab === 'links' ? <Link2 size={14} /> :
    activeTab === 'comments' ? <MessageSquare size={14} /> :
    activeTab === 'egress' ? <Globe size={14} /> :
    activeTab === 'artifact_files' ? <FileCode2 size={14} /> :
    <Settings2 size={14} />;

  return (
    <aside className="wb-right-panel" aria-label={TAB_LABELS[activeTab]}>
      <header className="wb-right-header">
        <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px' }}>
          {headerIcon}
          {TAB_LABELS[activeTab]}
        </span>
        <button type="button" className="budde-icon-btn" aria-label="收起侧栏" title="收起侧栏 (⌘.)" onClick={onClose}>
          <ChevronsRight size={15} />
        </button>
      </header>

      <div className="wb-right-body">
        {activeTab === 'toc' ? (
          !node ? (
            <div style={{ color: 'var(--text-3-aa)', fontSize: '12px' }}>未选中文档</div>
          ) : node.node_kind !== 'markdown' ? (
            <div style={{ color: 'var(--text-3-aa)', fontSize: '12px' }}>HTML 产物节点无 Markdown 标题大纲</div>
          ) : headings.length === 0 ? (
            <div style={{ color: 'var(--text-3-aa)', fontSize: '12px' }}>文档内暂无 H1-H3 标题</div>
          ) : (
            <nav aria-label="标题大纲" className="wb-toc-list">
              {headings.map((h, i) => (
                <button
                  key={`${h.line}-${i}`}
                  type="button"
                  className={`wb-toc-item is-h${h.level}`}
                  style={{ paddingLeft: `${8 + (h.level - 1) * 12}px` }}
                  onClick={() => onJumpToHeading?.(i)}
                >
                  {h.text}
                </button>
              ))}
            </nav>
          )
        ) : null}

        {activeTab === 'history' ? (
          !node ? (
            <div style={{ color: 'var(--text-3-aa)', fontSize: '12px' }}>未选中文档</div>
          ) : (
            <>
              <div style={{ fontSize: '11.5px', color: 'var(--text-3-aa)' }} className="tnum">
                当前修订：r{node.current_revision} · 共 {revisions.length} 条记录
              </div>
              {revisions.length === 0 ? (
                <div style={{ color: 'var(--text-3-aa)', fontSize: '12px' }}>暂无历史记录</div>
              ) : (
                revisions.map((rev) => (
                  <div key={rev.id} className="wb-card">
                    <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '6px' }}>
                      <span className="tnum" style={{ fontWeight: 600, fontSize: '12.5px' }}>
                        r{rev.revision_number}
                      </span>
                      <span className={`wb-badge ${rev.is_checkpoint ? 'is-ok' : ''}`}>
                        {rev.is_checkpoint ? '检查点' : rev.change_source}
                      </span>
                    </div>
                    <div style={{ fontSize: '11.5px', color: 'var(--text-3-aa)' }}>
                      {rev.summary || '常规保存'} · {new Date(rev.created_at).toLocaleString()}
                    </div>
                    <div style={{ display: 'flex', gap: '6px', marginTop: '2px' }}>
                      <button
                        type="button"
                        className="budde-btn is-compact"
                        disabled={historyBusy}
                        onClick={() => void inspectRevisionDiff(rev)}
                      >
                        差异
                      </button>
                      {rev.revision_number !== node.current_revision ? (
                        <button
                          type="button"
                          className="budde-btn is-compact"
                          disabled={historyBusy}
                          onClick={() => void handleRevert(rev.revision_number)}
                        >
                          <RotateCcw size={11} /> 回滚
                        </button>
                      ) : null}
                    </div>
                    {selectedRev === rev.revision_number ? (
                      diffText === null ? (
                        <div style={{ fontSize: '11.5px', color: 'var(--text-3-aa)' }}>加载差异中…</div>
                      ) : (
                        renderUnifiedDiff(diffText)
                      )
                    ) : null}
                  </div>
                ))
              )}
            </>
          )
        ) : null}

        {activeTab === 'links' ? (
          !node ? (
            <div style={{ color: 'var(--text-3-aa)', fontSize: '12px' }}>未选中文档</div>
          ) : (
            <>
              <div style={{ fontSize: '12px', fontWeight: 600, color: 'var(--text-2)' }}>
                反向引用（{links?.inbound.length ?? 0}）
              </div>
              {!links || links.inbound.length === 0 ? (
                <div style={{ fontSize: '12px', color: 'var(--text-3-aa)' }}>暂无其他文档引用此节点</div>
              ) : (
                links.inbound.map((item) => (
                  <button
                    key={item.source_node_id}
                    type="button"
                    className="wb-card"
                    style={{ textAlign: 'left', cursor: 'pointer' }}
                    onClick={() => onNavigateNode(item.source_node_id)}
                  >
                    <strong style={{ fontSize: '12.5px', color: 'var(--accent-text)' }}>{item.title}</strong>
                    <span style={{ fontSize: '11.5px', color: 'var(--text-3-aa)' }}>{item.context_snippet}</span>
                  </button>
                ))
              )}

              <div style={{ fontSize: '12px', fontWeight: 600, color: 'var(--text-2)', marginTop: '8px' }}>
                出站引用（{links?.outbound.length ?? 0}）
              </div>
              {!links || links.outbound.length === 0 ? (
                <div style={{ fontSize: '12px', color: 'var(--text-3-aa)' }}>暂无出站双链</div>
              ) : (
                links.outbound.map((item, idx) => (
                  <div key={`${item.target_node_id}-${idx}`} className="wb-card">
                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                      <button
                        type="button"
                        className="budde-btn is-compact"
                        disabled={item.target_state !== 'active'}
                        onClick={() => onNavigateNode(item.target_node_id)}
                      >
                        {item.display_alias || item.target_node_id.slice(-8)}
                      </button>
                      <span className={`wb-badge ${item.target_state === 'active' ? 'is-ok' : 'is-warn'}`}>
                        {item.target_state}
                      </span>
                    </div>
                  </div>
                ))
              )}
            </>
          )
        ) : null}

        {activeTab === 'comments' ? <NodeCommentsPanel node={node} /> : null}

        {activeTab === 'egress' ? (
          !node || !space ? (
            <div style={{ color: 'var(--text-3-aa)', fontSize: '12px' }}>未选中文档</div>
          ) : (
            <Suspense fallback={<div style={{ fontSize: '12px', color: 'var(--text-3-aa)' }}>加载分享面板…</div>}>
              <NodeEgressPanel
                node={node}
                space={space}
                onOpenShareCenter={() => onOpenShareCenter?.()}
                onOpenPublishTargets={() => onOpenPublishTargets?.()}
              />
            </Suspense>
          )
        ) : null}

        {activeTab === 'artifact_files' ? (
          !node || node.node_kind !== 'html_artifact' ? (
            <div style={{ color: 'var(--text-3-aa)', fontSize: '12px' }}>请选择一个 HTML 产物节点查看文件清单</div>
          ) : (
            <>
              <div className="wb-card">
                <span style={{ fontSize: '12px', fontWeight: 600, color: 'var(--text-2)' }}>CSP 安全档位</span>
                <Dropdown
                  ariaLabel="选择 CSP 安全档位"
                  trigger={
                    <span className="budde-btn is-compact" style={{ width: '100%', justifyContent: 'space-between' }}>
                      <span>{CSP_OPTIONS.find((o) => o.value === cspProfile)?.label ?? cspProfile}</span>
                      <span>▾</span>
                    </span>
                  }
                  options={CSP_OPTIONS}
                  onSelect={async (val) => {
                    const next = val as CspProfile;
                    try {
                      await artifactsApi.updateSecurity(node.id, next, next === 'allow_https_static_media');
                      setCspProfile(next);
                      pushToast('CSP 安全策略已更新', 'ok');
                    } catch (err) {
                      pushToast(err instanceof Error ? err.message : '更新失败', 'danger');
                    }
                  }}
                />
              </div>

              <div style={{ fontSize: '12px', fontWeight: 600, color: 'var(--text-2)' }}>
                文件清单（{artifactFiles?.files.length ?? 0}）
              </div>
              <div style={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
                {(artifactFiles?.files ?? []).map((f) => (
                  <button
                    key={f.relative_path}
                    type="button"
                    className={`budde-btn is-compact ${selectedFilePath === f.relative_path ? 'is-primary' : ''}`}
                    style={{ justifyContent: 'space-between' }}
                    onClick={() => setSelectedFilePath(f.relative_path)}
                  >
                    <span style={{ overflow: 'hidden', textOverflow: 'ellipsis' }}>{f.relative_path}</span>
                    <span className="tnum" style={{ opacity: 0.75 }}>{Math.ceil(f.byte_size / 1024)}K</span>
                  </button>
                ))}
              </div>

              {filePreview ? (
                <div className="wb-card">
                  <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                    <span style={{ fontSize: '11.5px', fontFamily: 'var(--font-mono)' }}>{filePreview.relative_path}</span>
                    {filePreview.truncated ? <span className="wb-badge is-warn">已截断 512 KiB</span> : null}
                  </div>
                  <pre className="wb-diff-pre" style={{ maxHeight: '280px' }}>{filePreview.content}</pre>
                </div>
              ) : null}
            </>
          )
        ) : null}

        {activeTab === 'space_settings' ? (
          !space ? (
            <div style={{ color: 'var(--text-3-aa)', fontSize: '12px' }}>未选中空间</div>
          ) : (
            <>
              <div className="wb-card">
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                  <strong style={{ fontSize: '12.5px' }}>基本信息</strong>
                  <span className="wb-badge">{space.status}</span>
                </div>
                <label className="auth-field">
                  <span className="auth-label">空间名称</span>
                  <input className="budde-input is-compact" value={spaceName} onChange={(e) => setSpaceName(e.target.value)} />
                </label>
                <label className="auth-field">
                  <span className="auth-label">描述</span>
                  <input className="budde-input is-compact" value={spaceDesc} onChange={(e) => setSpaceDesc(e.target.value)} />
                </label>
                <button type="button" className="budde-btn is-primary is-compact" disabled={settingsBusy} onClick={() => void handleSaveSpaceMeta()}>
                  保存信息
                </button>
              </div>

              {policyDraft ? (
                <div className="wb-card">
                  <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '6px' }}>
                    <strong style={{ fontSize: '12.5px', display: 'inline-flex', alignItems: 'center', gap: '5px' }}>
                      <Shield size={13} aria-hidden="true" />
                      {formatPolicyPresetBadge(space.policy_preset).shortLabel}
                    </strong>
                    <span className="tnum wb-badge">v{policyVersion}</span>
                  </div>
                  {onOpenPolicyModal ? (
                    <button
                      type="button"
                      className="budde-btn is-compact"
                      style={{ alignSelf: 'flex-start' }}
                      onClick={onOpenPolicyModal}
                    >
                      设置密级与策略…
                    </button>
                  ) : null}
                  <div style={{ display: 'flex', flexDirection: 'column', gap: '10px', marginTop: '4px' }}>
                    {EGRESS_LABELS.map((item) => (
                      <div key={item.key} style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '8px' }}>
                        <div style={{ minWidth: 0 }}>
                          <div style={{ fontSize: '12px', color: 'var(--text-1)' }}>{item.label}</div>
                          <div style={{ fontSize: '11px', color: 'var(--text-3-aa)' }}>{item.hint}</div>
                        </div>
                        <Switch
                          label={item.label}
                          checked={Boolean(policyDraft[item.key])}
                          disabled={settingsBusy}
                          onChange={(next) => void handleTogglePolicy(item.key, next)}
                        />
                      </div>
                    ))}
                  </div>
                  <div style={{ borderTop: '1px solid var(--border)', paddingTop: '10px', marginTop: '6px', display: 'flex', flexDirection: 'column', gap: '6px' }}>
                    <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
                      <span style={{ fontSize: '12px', fontWeight: 600 }}>允许的外部发布目标</span>
                      {onOpenPublishTargets ? (
                        <button type="button" className="budde-btn is-compact" onClick={onOpenPublishTargets}>管理</button>
                      ) : null}
                    </div>
                    {publishTargets.length === 0 ? (
                      <div style={{ fontSize: '11px', color: 'var(--text-3-aa)' }}>暂无已注册的 PublishTarget</div>
                    ) : (
                      publishTargets.map((t) => {
                        const allowed = policyDraft.allowed_publish_targets.includes(t.id);
                        return (
                          <div key={t.id} style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '6px' }}>
                            <span style={{ fontSize: '12px', color: 'var(--text-2)' }}>{t.name}</span>
                            <Switch
                              label={`允许 ${t.name}`}
                              checked={allowed}
                              disabled={settingsBusy}
                              onChange={(next) => {
                                const list = next
                                  ? [...new Set([...policyDraft.allowed_publish_targets, t.id])]
                                  : policyDraft.allowed_publish_targets.filter((id) => id !== t.id);
                                void applyPolicyUpdate({ ...policyDraft, allowed_publish_targets: list });
                              }}
                            />
                          </div>
                        );
                      })
                    )}
                  </div>
                </div>
              ) : null}

              <div className="wb-card">
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '8px' }}>
                  <div>
                    <div style={{ fontSize: '12.5px', fontWeight: 600, color: 'var(--text-1)' }}>可选正交生命周期</div>
                    <div style={{ fontSize: '11px', color: 'var(--text-3-aa)' }}>启用想法池、阶段看板与回顾提醒</div>
                  </div>
                  <Switch
                    label="启用生命周期模块"
                    checked={Boolean(space.enabled_modules.lifecycle)}
                    disabled={settingsBusy}
                    onChange={async (next) => {
                      setSettingsBusy(true);
                      try {
                        const updated = await spacesApi.update(space.id, {
                          enabled_modules: { lifecycle: next },
                        });
                        onSpaceUpdated(updated);
                        pushToast(next ? '已启用生命周期模块' : '已隐藏生命周期模块（数据已保留）', 'ok');
                      } catch (err) {
                        pushToast(err instanceof Error ? err.message : '更新模块失败', 'danger');
                      } finally {
                        setSettingsBusy(false);
                      }
                    }}
                  />
                </div>
                {space.enabled_modules.lifecycle && onOpenLifecycleConfig ? (
                  <button type="button" className="budde-btn is-compact" style={{ alignSelf: 'flex-start' }} onClick={onOpenLifecycleConfig}>
                    管理类型与阶段…
                  </button>
                ) : null}
              </div>

              <div className="wb-card">
                <strong style={{ fontSize: '12.5px' }}>生命周期操作</strong>
                <div style={{ display: 'flex', gap: '6px', flexWrap: 'wrap' }}>
                  <button type="button" className="budde-btn is-compact" disabled={settingsBusy} onClick={() => void handleArchiveToggle()}>
                    {space.status === 'archived' ? <ArchiveRestore size={12} /> : <Archive size={12} />}
                    {space.status === 'archived' ? '取消归档' : '归档空间'}
                  </button>
                  <button type="button" className="budde-btn is-danger is-compact" disabled={settingsBusy} onClick={() => void openDeleteDialog()}>
                    <Trash2 size={12} /> 移入回收站
                  </button>
                </div>
              </div>
            </>
          )
        ) : null}
      </div>

      <Dialog open={deleteOpen} onOpenChange={setDeleteOpen} title="删除空间确认">
        <div className="budde-dialog-body">
          <p style={{ margin: 0, fontSize: '13px', color: 'var(--text-2)' }}>
            将空间「<strong>{space?.name}</strong>」移入回收站。请输入完整空间名称以确认。
          </p>
          {deletePreflight ? (
            <div className="wb-card tnum" style={{ fontSize: '12px' }}>
              活跃文档：{deletePreflight.active_node_count} · 回收站文档：{deletePreflight.trashed_node_count} · 媒体对象：{deletePreflight.media_blob_count}
            </div>
          ) : null}
          <input
            className="budde-input"
            placeholder={space?.name ?? ''}
            value={confirmDeleteName}
            onChange={(e) => setConfirmDeleteName(e.target.value)}
          />
        </div>
        <div className="budde-dialog-footer">
          <button type="button" className="budde-btn" onClick={() => setDeleteOpen(false)}>取消</button>
          <button
            type="button"
            className="budde-btn is-danger"
            disabled={settingsBusy || !space || confirmDeleteName !== space.name}
            onClick={() => void handleSoftDelete()}
          >
            确认移入回收站
          </button>
        </div>
      </Dialog>

      <Dialog open={cascadePending !== null} onOpenChange={(v) => { if (!v) { setCascadePending(null); if (space) setPolicyDraft(space.egress_policy); } }} title="关闭公开分享级联处理">
        {cascadePending ? (
          <>
            <div className="budde-dialog-body">
              <p style={{ margin: 0, fontSize: '13px', color: 'var(--text-2)' }}>
                此空间当前存在 <strong className="tnum">{cascadePending.shareCount}</strong> 条活跃公开分享链接。请选择关闭策略时的处理方式：
              </p>
            </div>
            <div className="budde-dialog-footer">
              <button type="button" className="budde-btn" onClick={() => { setCascadePending(null); if (space) setPolicyDraft(space.egress_policy); }}>取消</button>
              <button type="button" className="budde-btn" disabled={settingsBusy} onClick={() => void applyPolicyUpdate(cascadePending.policy, { cascade_action: 'suspend' })}>
                暂停分享（可恢复）
              </button>
              <button type="button" className="budde-btn is-danger" disabled={settingsBusy} onClick={() => void applyPolicyUpdate(cascadePending.policy, { cascade_action: 'revoke_all' })}>
                彻底撤销全部
              </button>
            </div>
          </>
        ) : null}
      </Dialog>

      <Dialog open={detachPending !== null} onOpenChange={(v) => { if (!v) { setDetachPending(null); if (space) setPolicyDraft(space.egress_policy); } }} title="解绑外部发布目标确认">
        {detachPending ? (
          <>
            <div className="budde-dialog-body">
              <p style={{ margin: 0, fontSize: '13px', color: 'var(--text-2)' }}>
                移除此发布目标将影响 <strong className="tnum">{detachPending.pubCount}</strong> 条活跃或待投递的发布记录，待投递任务及签名资产链接将立即失效（410 Gone）。
              </p>
            </div>
            <div className="budde-dialog-footer">
              <button type="button" className="budde-btn" onClick={() => { setDetachPending(null); if (space) setPolicyDraft(space.egress_policy); }}>取消</button>
              <button type="button" className="budde-btn" disabled={settingsBusy} onClick={() => void applyPolicyUpdate(detachPending.policy, { confirm_detach_publications: true, allow_one_time_unpublish: true })}>
                解绑并允许一次性下线
              </button>
              <button type="button" className="budde-btn is-danger" disabled={settingsBusy} onClick={() => void applyPolicyUpdate(detachPending.policy, { confirm_detach_publications: true, allow_one_time_unpublish: false })}>
                强制解绑
              </button>
            </div>
          </>
        ) : null}
      </Dialog>
    </aside>
  );
}
