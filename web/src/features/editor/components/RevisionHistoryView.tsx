import { useEffect, useMemo, useState } from 'react';
import DOMPurify from 'dompurify';
import { ArrowLeft, ChevronLeft, ChevronRight, History, RotateCcw } from 'lucide-react';
import { nodesApi } from '../../../shared/api/endpoints';
import type { NodeDetail, NodeRevisionDetail, NodeRevisionSummary } from '../../../shared/api/types';
import { AgentAvatar } from '../../../shared/ui/AgentAvatar';
import { Button } from '../../../shared/ui/Button';
import { Switch } from '../../../shared/ui/Primitives';
import { useToastStore } from '../../../shared/ui/Toast';
import { buddeMarked, decorateCalloutsInDocument, upgradeTaskListsInDocument } from './calloutUtils';

function formatDayGroup(iso: string): string {
  const d = new Date(iso);
  const now = new Date();
  const todayKey = `${now.getFullYear()}-${now.getMonth()}-${now.getDate()}`;
  const yest = new Date(now);
  yest.setDate(now.getDate() - 1);
  const yestKey = `${yest.getFullYear()}-${yest.getMonth()}-${yest.getDate()}`;
  const key = `${d.getFullYear()}-${d.getMonth()}-${d.getDate()}`;
  if (key === todayKey) return '今天';
  if (key === yestKey) return '昨天';
  const diffDays = Math.floor((now.getTime() - d.getTime()) / 86_400_000);
  if (diffDays < 7) {
    return ['星期日', '星期一', '星期二', '星期三', '星期四', '星期五', '星期六'][d.getDay()] ?? '';
  }
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

function formatTime(iso: string): string {
  const d = new Date(iso);
  return `${String(d.getMonth() + 1).padStart(2, '0')}月${String(d.getDate()).padStart(2, '0')}日 ${String(
    d.getHours()
  ).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
}

function sourceLabel(src: string): string {
  if (src === 'web_manual') return '手动保存';
  if (src === 'web_autosave') return '自动保存';
  if (src === 'mcp_patch') return 'Agent 修改';
  if (src === 'mcp_create') return 'Agent 创建';
  if (src === 'rollback') return '回滚版本';
  if (src === 'conflict_resolution') return '冲突合并';
  return src;
}

export default function RevisionHistoryView({
  node,
  onClose,
  onReverted,
}: {
  node: NodeDetail;
  onClose: () => void;
  onReverted: (updated: NodeDetail) => void;
}) {
  const pushToast = useToastStore((s) => s.push);
  const [revisions, setRevisions] = useState<NodeRevisionSummary[]>([]);
  const [selectedIdx, setSelectedIdx] = useState(0);
  const [detail, setDetail] = useState<NodeRevisionDetail | null>(null);
  const [diffText, setDiffText] = useState<string | null>(null);
  const [showChanges, setShowChanges] = useState(true);
  const [loadingList, setLoadingList] = useState(true);
  const [loadingDetail, setLoadingDetail] = useState(false);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let active = true;
    setLoadingList(true);
    nodesApi
      .revisions(node.id)
      .then((res) => {
        if (!active) return;
        setRevisions(res.items);
        setSelectedIdx(0);
      })
      .catch((err: Error) => {
        if (active) pushToast(err.message, 'danger');
      })
      .finally(() => {
        if (active) setLoadingList(false);
      });
    return () => {
      active = false;
    };
  }, [node.id, node.current_revision, pushToast]);

  const currentRev = revisions[selectedIdx] ?? null;

  useEffect(() => {
    if (!currentRev) {
      setDetail(null);
      setDiffText(null);
      return;
    }
    let active = true;
    setLoadingDetail(true);
    const fromRev = currentRev.previous_revision ?? Math.max(1, currentRev.revision_number - 1);
    const tasks: Array<Promise<void>> = [
      nodesApi
        .revisionDetail(node.id, currentRev.revision_number)
        .then((d) => {
          if (active) setDetail(d);
        })
        .catch(() => {
          if (active) setDetail(null);
        }),
    ];
    if (node.node_kind === 'markdown' && fromRev !== currentRev.revision_number) {
      tasks.push(
        nodesApi
          .revisionDiff(node.id, fromRev, currentRev.revision_number)
          .then((res) => {
            if (active) setDiffText(res.diff);
          })
          .catch(() => {
            if (active) setDiffText('');
          })
      );
    } else {
      setDiffText('');
    }
    void Promise.all(tasks).finally(() => {
      if (active) setLoadingDetail(false);
    });
    return () => {
      active = false;
    };
  }, [node.id, node.node_kind, currentRev?.revision_number, currentRev?.previous_revision]);

  const renderedHtml = useMemo(() => {
    if (!detail?.content_md_snapshot) return '';
    const raw = buddeMarked.parse(detail.content_md_snapshot, { async: false }) as string;
    if (typeof DOMParser === 'undefined') {
      return DOMPurify.sanitize(raw);
    }
    const clean = DOMPurify.sanitize(raw, { ADD_ATTR: ['data-budde-cb', 'checked', 'disabled'] });
    const doc = new DOMParser().parseFromString(clean, 'text/html');
    decorateCalloutsInDocument(doc);
    upgradeTaskListsInDocument(doc, { renderInputs: true, readOnly: true });
    return DOMPurify.sanitize(doc.body.innerHTML, {
      ADD_ATTR: ['data-callout', 'data-callout-title', 'data-type', 'data-checked', 'checked', 'disabled'],
    });
  }, [detail?.content_md_snapshot]);

  const groupedRevisions = useMemo(() => {
    const groups: Array<{ label: string; items: Array<{ rev: NodeRevisionSummary; idx: number }> }> = [];
    for (let i = 0; i < revisions.length; i++) {
      const rev = revisions[i]!;
      const label = formatDayGroup(rev.created_at);
      const last = groups[groups.length - 1];
      if (last && last.label === label) {
        last.items.push({ rev, idx: i });
      } else {
        groups.push({ label, items: [{ rev, idx: i }] });
      }
    }
    return groups;
  }, [revisions]);

  const isLatest = currentRev ? currentRev.revision_number === node.current_revision : true;

  const handleRevert = async () => {
    if (!currentRev || isLatest || busy) return;
    setBusy(true);
    try {
      const updated = await nodesApi.revert(node.id, {
        expected_revision: node.current_revision,
        target_revision: currentRev.revision_number,
      });
      onReverted(updated);
      pushToast(`已还原至版本 r${currentRev.revision_number}（新修订 r${updated.current_revision}）`, 'ok');
      onClose();
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '还原失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="wb-history-shell" role="region" aria-label="历史记录">
      <header className="wb-history-topbar">
        <div className="wb-history-topbar-left">
          <Button variant="ghost" size="sm" onClick={onClose}>
            <ArrowLeft size={14} /> 返回文档
          </Button>
        </div>

        <div className="wb-history-topbar-center">
          <Button
            variant="secondary"
            size="sm"
            disabled={!currentRev || isLatest || busy}
            onClick={() => void handleRevert()}
          >
            <RotateCcw size={13} /> 还原此历史记录
          </Button>
        </div>

        <div className="wb-history-topbar-right">
          <span className="wb-history-counter tnum">
            编辑记录 {revisions.length > 0 ? `${selectedIdx + 1}/${revisions.length}` : '0/0'}
          </span>
          <Button
            size="sm"
            disabled={selectedIdx >= revisions.length - 1}
            onClick={() => setSelectedIdx((i) => Math.min(revisions.length - 1, i + 1))}
          >
            <ChevronLeft size={13} /> 上一项
          </Button>
          <Button
            size="sm"
            disabled={selectedIdx <= 0}
            onClick={() => setSelectedIdx((i) => Math.max(0, i - 1))}
          >
            下一项 <ChevronRight size={13} />
          </Button>
        </div>
      </header>

      <div className="wb-history-body">
        <div className="wb-history-canvas">
          <div className="wb-history-paper">
            {loadingDetail && !detail ? (
              <div style={{ color: 'var(--text-3-aa)', fontSize: '13px' }}>正在加载快照…</div>
            ) : !detail ? (
              <div style={{ color: 'var(--text-3-aa)', fontSize: '13px' }}>暂无历史快照</div>
            ) : (
              <>
                <div className="wb-history-paper-meta">
                  <span className="wb-badge tnum">r{detail.revision_number}</span>
                  <span>{formatTime(detail.created_at)}</span>
                  <span>{sourceLabel(detail.change_source)}</span>
                  {detail.summary ? <span>· {detail.summary}</span> : null}
                </div>
                <h1 className="wb-history-paper-title">{detail.title_snapshot}</h1>

                {showChanges && diffText && diffText.trim() ? (
                  <div className="wb-history-diff-card">
                    <div className="wb-history-diff-head">
                      <span>相对上一版本的文本变更</span>
                      {currentRev?.author_type === 'agent' ? (
                        <span className="wb-rev-author">
                          <AgentAvatar
                            size="xs"
                            name={currentRev.author_profile?.token_name || 'Agent'}
                            profile={currentRev.author_profile ?? undefined}
                          />
                          {(currentRev.author_profile?.display_name || '').trim() ||
                            currentRev.author_profile?.token_name ||
                            'MCP Agent'}
                        </span>
                      ) : (
                        <span style={{ fontSize: '11.5px', color: 'var(--text-3-aa)' }}>Owner</span>
                      )}
                    </div>
                    <div className="wb-history-diff-lines">
                      {diffText.split('\n').map((line, i) => {
                        if (line.startsWith('+++') || line.startsWith('---')) return null;
                        if (line.startsWith('@@')) {
                          return (
                            <div key={i} className="wb-history-diff-line is-hunk">
                              {line}
                            </div>
                          );
                        }
                        if (line.startsWith('+')) {
                          return (
                            <div key={i} className="wb-history-diff-line is-add">
                              {line}
                            </div>
                          );
                        }
                        if (line.startsWith('-')) {
                          return (
                            <div key={i} className="wb-history-diff-line is-del">
                              {line}
                            </div>
                          );
                        }
                        return (
                          <div key={i} className="wb-history-diff-line">
                            {line || ' '}
                          </div>
                        );
                      })}
                    </div>
                  </div>
                ) : null}

                {node.node_kind === 'markdown' ? (
                  <article
                    className="budde-prose wb-history-prose"
                    dangerouslySetInnerHTML={{ __html: renderedHtml }}
                  />
                ) : (
                  <div className="wb-card" style={{ fontSize: '13px', color: 'var(--text-2)' }}>
                    HTML 产物快照（修订 r{detail.revision_number}，可点击顶部「还原此历史记录」恢复）。
                  </div>
                )}
              </>
            )}
          </div>
        </div>

        <aside className="wb-history-sidebar" aria-label="历史版本列表">
          <div className="wb-history-sidebar-head">
            <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px' }}>
              <History size={14} /> 历史记录
            </span>
            <span className="wb-badge tnum">{revisions.length}</span>
          </div>

          <div className="wb-history-list">
            {loadingList ? (
              <div style={{ padding: '12px', fontSize: '12px', color: 'var(--text-3-aa)' }}>加载历史…</div>
            ) : groupedRevisions.length === 0 ? (
              <div style={{ padding: '12px', fontSize: '12px', color: 'var(--text-3-aa)' }}>暂无修订记录</div>
            ) : (
              groupedRevisions.map((grp) => (
                <div key={grp.label} className="wb-history-group">
                  <div className="wb-history-group-label">{grp.label}</div>
                  {grp.items.map(({ rev, idx }) => {
                    const active = idx === selectedIdx;
                    const authorName =
                      rev.author_type === 'agent'
                        ? (rev.author_profile?.display_name || '').trim() ||
                          rev.author_profile?.token_name ||
                          'MCP Agent'
                        : 'Owner';
                    return (
                      <button
                        key={rev.id}
                        type="button"
                        className={`wb-history-item ${active ? 'is-active' : ''}`}
                        onClick={() => setSelectedIdx(idx)}
                      >
                        <div className="wb-history-item-top">
                          <span className="wb-history-item-time tnum">{formatTime(rev.created_at)}</span>
                          <span className={`wb-badge tnum ${rev.is_checkpoint ? 'is-ok' : ''}`}>
                            r{rev.revision_number}
                          </span>
                        </div>
                        {rev.revision_number === node.current_revision ? (
                          <div className="wb-history-item-sub">最近更新</div>
                        ) : rev.summary ? (
                          <div className="wb-history-item-sub">{rev.summary}</div>
                        ) : null}
                        <div className="wb-history-item-author">
                          {rev.author_type === 'agent' ? (
                            <AgentAvatar
                              size="xs"
                              name={authorName}
                              profile={rev.author_profile ?? undefined}
                            />
                          ) : (
                            <span className="wb-history-owner-dot" aria-hidden="true" />
                          )}
                          <span>{authorName}</span>
                          <span className="wb-history-item-src">· {sourceLabel(rev.change_source)}</span>
                        </div>
                      </button>
                    );
                  })}
                </div>
              ))
            )}
          </div>

          <div className="wb-history-sidebar-foot">
            <span>显示更改</span>
            <Switch label="显示更改" checked={showChanges} onChange={setShowChanges} />
          </div>
        </aside>
      </div>
    </div>
  );
}
