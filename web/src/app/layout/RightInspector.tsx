import { lazy, Suspense, useEffect, useMemo, useRef, useState } from 'react';
import { ChevronsRight, FileCode2, Globe, History, Link2, ListTree, MessageSquare, RotateCcw } from 'lucide-react';
import { artifactsApi, nodesApi } from '../../shared/api/endpoints';
import type {
  ArtifactFileContentResponse,
  ArtifactFilesResponse,
  CspProfile,
  NodeDetail,
  NodeLinksResponse,
  NodeRevisionSummary,
  PendingCommentQuote,
  SpaceSummary,
} from '../../shared/api/types';
import type { RightPanelTab } from '../stores/layoutStore';
import { extractOutlineHeadings } from '../../features/editor/components/outlineUtils';
import { AgentAvatar } from '../../shared/ui/AgentAvatar';
import { Dropdown } from '../../shared/ui/Primitives';
import { useToastStore } from '../../shared/ui/Toast';

const NodeCommentsPanel = lazy(() =>
  import('../../features/collab/NodeCommentsPanel').then((m) => ({ default: m.NodeCommentsPanel }))
);
const NodeEgressPanel = lazy(() => import('../../features/egress/NodeEgressPanel'));

const TAB_LABELS: Record<Exclude<RightPanelTab, null>, string> = {
  toc: '目录大纲',
  history: '修订历史',
  links: '双向链接',
  comments: '行内评论',
  egress: '分享与发布',
  artifact_files: '产物文件',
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
  onOpenShareCenter,
  onOpenPublishTargets,
  onJumpToHeading,
  pendingQuote = null,
  onClearPendingQuote,
}: {
  activeTab: RightPanelTab;
  node: NodeDetail | null;
  space: SpaceSummary | null;
  onClose: () => void;
  onNavigateNode: (nodeId: string) => void;
  onNodeReverted: (updated: NodeDetail) => void;
  onOpenShareCenter?: () => void;
  onOpenPublishTargets?: () => void;
  onJumpToHeading?: (index: number) => void;
  pendingQuote?: PendingCommentQuote | null;
  onClearPendingQuote?: () => void;
}) {
  const pushToast = useToastStore((s) => s.push);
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

  const headerIcon =
    activeTab === 'toc' ? <ListTree size={14} /> :
    activeTab === 'history' ? <History size={14} /> :
    activeTab === 'links' ? <Link2 size={14} /> :
    activeTab === 'comments' ? <MessageSquare size={14} /> :
    activeTab === 'egress' ? <Globe size={14} /> :
    <FileCode2 size={14} />;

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
                    {rev.author_type === 'agent' ? (
                      <div className="wb-rev-author">
                        <AgentAvatar
                          size="xs"
                          name={rev.author_profile?.token_name || rev.author_id || 'Agent'}
                          profile={rev.author_profile ?? undefined}
                        />
                        <strong>
                          {(rev.author_profile?.display_name || '').trim() || rev.author_profile?.token_name || 'MCP Agent'}
                        </strong>
                        {rev.author_profile?.token_prefix ? (
                          <code className="wb-mono-chip">{rev.author_profile.token_prefix}</code>
                        ) : null}
                      </div>
                    ) : null}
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

        {activeTab === 'comments' ? (
          <Suspense fallback={null}>
            <NodeCommentsPanel
              node={node}
              pendingQuote={pendingQuote}
              onClearPendingQuote={onClearPendingQuote}
            />
          </Suspense>
        ) : null}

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
                    className={`budde-btn is-compact ${selectedFilePath === f.relative_path ? 'is-selected' : ''}`}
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

      </div>
    </aside>
  );
}
