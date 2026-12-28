import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Bot, Check, CheckCheck, ExternalLink, RotateCcw, ShieldAlert, X } from 'lucide-react';
import { agentInboxApi, egressApi, nodesApi } from '../../shared/api/endpoints';
import type {
  AgentInboxGroup,
  AgentProposalDTO,
  PendingApprovalDTO,
  ProposalMergeStrategy,
  ProposalPreviewDTO,
} from '../../shared/api/types';
import { Dialog } from '../../shared/ui/Dialog';
import { AgentAvatar } from '../../shared/ui/AgentAvatar';
import { SegmentedTabs } from '../../shared/ui/Tabs';
import { useToastStore } from '../../shared/ui/Toast';
import { formatApprovalAction } from '../egress/egressUtils';
import {
  formatActionLabel,
  formatProposalMergeError,
  resolveAgentDisplayName,
} from './collabUtils';

function renderDiff(diff: string) {
  if (!diff.trim()) return <pre className="wb-diff-pre">无文本差异</pre>;
  return (
    <pre className="wb-diff-pre" style={{ maxHeight: '280px' }}>
      {diff.split('\n').map((line, i) => {
        if (line.startsWith('+') && !line.startsWith('+++')) {
          return <span key={i} className="wb-diff-add">{line}</span>;
        }
        if (line.startsWith('-') && !line.startsWith('---')) {
          return <span key={i} className="wb-diff-del">{line}</span>;
        }
        return <span key={i}>{line}{'\n'}</span>;
      })}
    </pre>
  );
}

export default function AgentInboxView({
  activeSpaceId,
  onOpenNode,
}: {
  activeSpaceId: string | null;
  onOpenNode: (spaceId: string, nodeId: string) => void;
}) {
  const queryClient = useQueryClient();
  const pushToast = useToastStore((s) => s.push);

  const [scopeCurrentSpace, setScopeCurrentSpace] = useState(false);
  const [statusFilter, setStatusFilter] = useState<'' | 'unread' | 'pending' | 'resolved'>('');
  const [busy, setBusy] = useState(false);
  const [proposalPreviews, setProposalPreviews] = useState<Record<string, ProposalPreviewDTO>>({});
  const [proposalDiffTab, setProposalDiffTab] = useState<Record<string, 'apply' | 'original' | 'conflicts'>>({});
  const [forceOverwriteTarget, setForceOverwriteTarget] = useState<AgentProposalDTO | null>(null);
  const [groupDiffs, setGroupDiffs] = useState<Record<string, string>>({});
  const [revertTarget, setRevertTarget] = useState<AgentInboxGroup | null>(null);

  const querySpaceId = scopeCurrentSpace && activeSpaceId ? activeSpaceId : '';

  const inboxQuery = useQuery({
    queryKey: ['agent-inbox', querySpaceId, statusFilter],
    queryFn: () => agentInboxApi.list({ spaceId: querySpaceId, status: statusFilter, limit: 120 }),
  });

  const data = inboxQuery.data;
  const approvals = data?.pending_approvals ?? [];
  const proposals = data?.pending_proposals ?? [];
  const groups = data?.groups ?? [];
  const profileMap = data?.agent_profiles ?? {};

  const handleApproveEgress = async (ap: PendingApprovalDTO) => {
    setBusy(true);
    try {
      await egressApi.approveEgress(ap.id);
      await refresh();
      await queryClient.invalidateQueries({ queryKey: ['shares'] });
      await queryClient.invalidateQueries({ queryKey: ['node-shares'] });
      await queryClient.invalidateQueries({ queryKey: ['node-publications'] });
      pushToast('已批准并执行外发请求', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '批准外发失败（可能版本已变更或策略受限）', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleRejectEgress = async (ap: PendingApprovalDTO) => {
    setBusy(true);
    try {
      await egressApi.rejectEgress(ap.id);
      await refresh();
      pushToast('已拒绝外发请求', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '拒绝外发失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const refresh = async () => {
    await queryClient.invalidateQueries({ queryKey: ['agent-inbox'] });
    await queryClient.invalidateQueries({ queryKey: ['tree'] });
    await queryClient.invalidateQueries({ queryKey: ['node'] });
  };

  const toggleProposalDiff = async (pr: AgentProposalDTO) => {
    if (proposalPreviews[pr.id]) {
      setProposalPreviews((m) => {
        const next = { ...m };
        delete next[pr.id];
        return next;
      });
      return;
    }
    try {
      const preview = await agentInboxApi.previewProposal(pr.id);
      setProposalPreviews((m) => ({ ...m, [pr.id]: preview }));
      setProposalDiffTab((m) => ({
        ...m,
        [pr.id]: preview.merge_status === 'conflict' ? 'conflicts' : 'apply',
      }));
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '加载提案差异失败', 'danger');
    }
  };

  const handleApproveProposal = async (
    pr: AgentProposalDTO,
    strategy: ProposalMergeStrategy = 'strict'
  ) => {
    setBusy(true);
    const expectedRev = pr.current_revision ?? pr.base_revision;
    try {
      const updated = await agentInboxApi.approveProposal(pr.id, expectedRev, strategy);
      setProposalPreviews({});
      setForceOverwriteTarget(null);
      await refresh();
      if (strategy === 'rebase' && pr.current_revision && pr.current_revision !== pr.base_revision) {
        pushToast(`已变基合并至文档（新修订 r${updated.current_revision}）`, 'ok');
      } else if (strategy === 'force_overwrite') {
        pushToast(`已覆盖为提案快照（新修订 r${updated.current_revision}，旧版本已保留在历史记录）`, 'ok');
      } else {
        pushToast(`提案已合并至目标文档（r${updated.current_revision}）`, 'ok');
      }
    } catch (err) {
      setProposalPreviews({});
      await refresh();
      pushToast(formatProposalMergeError(err), 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleRejectProposal = async (pr: AgentProposalDTO) => {
    setBusy(true);
    try {
      await agentInboxApi.rejectProposal(pr.id);
      setProposalPreviews((m) => {
        const next = { ...m };
        delete next[pr.id];
        return next;
      });
      await refresh();
      pushToast('已拒绝提案', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '拒绝失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const toggleGroupDiff = async (g: AgentInboxGroup) => {
    if (groupDiffs[g.group_key]) {
      setGroupDiffs((m) => {
        const next = { ...m };
        delete next[g.group_key];
        return next;
      });
      return;
    }
    if (g.revision_from === null || g.revision_to === null) {
      pushToast('此动态无修订差异可展示', 'warn');
      return;
    }
    try {
      const res = await nodesApi.revisionDiff(g.node_id, g.revision_from, g.revision_to);
      setGroupDiffs((m) => ({ ...m, [g.group_key]: res.diff }));
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '加载差异失败', 'danger');
    }
  };

  const handleMarkRead = async (g: AgentInboxGroup) => {
    setBusy(true);
    try {
      for (const it of g.items) {
        if (it.review_status === 'unread') await agentInboxApi.markRead(it.id);
      }
      await refresh();
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '标记已读失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleAcceptGroup = async (g: AgentInboxGroup) => {
    setBusy(true);
    try {
      for (const it of g.items) {
        if (it.review_status === 'unread' || it.review_status === 'read') {
          await agentInboxApi.accept(it.id);
        }
      }
      await refresh();
      pushToast('已验收并归档此组动态', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '验收失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleMarkAllRead = async () => {
    setBusy(true);
    try {
      const res = await agentInboxApi.markAllRead(querySpaceId);
      await refresh();
      pushToast(`已将 ${res.updated_count} 条动态标为已读`, 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '操作失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const confirmRevertGroup = async () => {
    if (!revertTarget || revertTarget.revision_from === null || busy) return;
    setBusy(true);
    try {
      const cur = await nodesApi.get(revertTarget.node_id);
      const updated = await nodesApi.revert(revertTarget.node_id, {
        expected_revision: cur.current_revision,
        target_revision: revertTarget.revision_from,
      });
      setRevertTarget(null);
      await refresh();
      pushToast(`已无损回滚至 r${revertTarget.revision_from}（新修订 r${updated.current_revision}）`, 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '回滚失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="wb-page-scroll">
      <div className="wb-page-inner">
        <header className="wb-page-head">
          <div>
            <h1 className="wb-page-title">
              <Bot size={20} aria-hidden="true" />
              <span>Agent 收件箱</span>
            </h1>
            <p className="wb-page-sub tnum">
              待审提案 {data?.pending_count ?? 0} · 未读动态 {data?.unread_count ?? 0}
            </p>
          </div>
          <div style={{ display: 'flex', gap: '8px', flexWrap: 'wrap' }}>
            <button type="button" className="budde-btn is-compact" disabled={busy || (data?.unread_count ?? 0) === 0} onClick={() => void handleMarkAllRead()}>
              <CheckCheck size={13} /> 全部已读
            </button>
          </div>
        </header>

        <div className="wb-lc-toolbar">
          <SegmentedTabs
            ariaLabel="空间范围"
            value={scopeCurrentSpace ? 'current' : 'all'}
            onValueChange={(v) => setScopeCurrentSpace(v === 'current')}
            items={[
              { value: 'all', label: '全部空间' },
              { value: 'current', label: '当前空间', disabled: !activeSpaceId },
            ]}
          />
          <SegmentedTabs
            ariaLabel="状态筛选"
            value={statusFilter}
            onValueChange={setStatusFilter}
            items={[
              { value: '', label: '全部' },
              { value: 'unread', label: '未读' },
              { value: 'pending', label: '待处理' },
              { value: 'resolved', label: '已处理' },
            ]}
          />
        </div>

        {/* Pinned Pending Egress Approvals */}
        {approvals.length > 0 ? (
          <section style={{ marginBottom: '20px' }}>
            <h2 className="wb-section-title">待审批外发请求（{approvals.length}）</h2>
            <div className="wb-lc-list">
              {approvals.map((ap) => {
                const prof = ap.agent_profile ?? profileMap[ap.token_id];
                const display = resolveAgentDisplayName(ap.token_name, prof);
                const diffName = Boolean(ap.token_name && display !== ap.token_name);
                return (
                <article key={ap.id} className="wb-card wb-inbox-proposal">
                  <div className="wb-inbox-head">
                    <span className="wb-inbox-actor">
                      <ShieldAlert size={14} />
                      <AgentAvatar size="sm" name={ap.token_name || 'MCP Agent'} profile={prof} title={diffName ? `${display}（令牌：${ap.token_name}）` : display} />
                      <strong title={diffName ? `令牌原名：${ap.token_name}` : undefined}>{display}</strong>
                      {ap.token_prefix ? <code className="wb-mono-chip">{ap.token_prefix}</code> : null}
                      <span className="wb-badge is-warn">{formatApprovalAction(ap.action_kind)} · r{ap.snapshot_revision}</span>
                      {ap.has_password ? <span className="wb-badge">含口令哈希</span> : null}
                    </span>
                    <span className="tnum" style={{ fontSize: '11.5px', color: 'var(--text-3-aa)' }}>
                      {new Date(ap.created_at).toLocaleString()}
                    </span>
                  </div>
                  <div style={{ fontSize: '13px', color: 'var(--text-1)' }}>
                    <button type="button" className="wb-lc-title-btn" onClick={() => onOpenNode(ap.space_id, ap.node_id)}>
                      <ExternalLink size={12} /> {ap.node_title || ap.node_id}
                    </button>
                  </div>
                  <div style={{ display: 'flex', gap: '6px', flexWrap: 'wrap' }}>
                    <button type="button" className="budde-btn is-primary is-compact" disabled={busy} onClick={() => void handleApproveEgress(ap)}>
                      <Check size={12} /> 批准并执行
                    </button>
                    <button type="button" className="budde-btn is-danger is-compact" disabled={busy} onClick={() => void handleRejectEgress(ap)}>
                      <X size={12} /> 拒绝
                    </button>
                  </div>
                </article>
                );
              })}
            </div>
          </section>
        ) : null}

        {/* Pinned Pending Proposals */}
        {proposals.length > 0 ? (
          <section style={{ marginBottom: '20px' }}>
            <h2 className="wb-section-title">待审批提案（{proposals.length}）</h2>
            <div className="wb-lc-list">
              {proposals.map((pr) => {
                const prof = pr.agent_profile ?? profileMap[pr.token_id];
                const display = resolveAgentDisplayName(pr.token_name, prof);
                const diffName = Boolean(pr.token_name && display !== pr.token_name);
                const preview = proposalPreviews[pr.id];
                const curRev = pr.current_revision ?? pr.base_revision;
                const mergeStatus = pr.merge_status ?? (curRev === pr.base_revision ? 'clean_ff' : 'conflict');
                const activeTab = proposalDiffTab[pr.id] ?? (preview?.merge_status === 'conflict' ? 'conflicts' : 'apply');
                return (
                <article key={pr.id} className="wb-card wb-inbox-proposal">
                  <div className="wb-inbox-head">
                    <span className="wb-inbox-actor">
                      <AgentAvatar size="sm" name={pr.token_name || 'MCP Agent'} profile={prof} title={diffName ? `${display}（令牌：${pr.token_name}）` : display} />
                      <strong title={diffName ? `令牌原名：${pr.token_name}` : undefined}>{display}</strong>
                      {pr.token_prefix ? <code className="wb-mono-chip">{pr.token_prefix}</code> : null}
                      {mergeStatus === 'can_rebase' ? (
                        <span className="wb-badge is-ok tnum">可变基 · r{pr.base_revision} → r{curRev}</span>
                      ) : mergeStatus === 'conflict' ? (
                        <span className="wb-badge is-danger tnum">存在冲突 · r{pr.base_revision} → r{curRev}</span>
                      ) : (
                        <span className="wb-badge is-warn tnum">提案 · r{pr.base_revision}</span>
                      )}
                    </span>
                    <span className="tnum" style={{ fontSize: '11.5px', color: 'var(--text-3-aa)' }}>
                      {new Date(pr.created_at).toLocaleString()}
                    </span>
                  </div>
                  <div style={{ fontSize: '13px', color: 'var(--text-1)' }}>
                    <button type="button" className="wb-lc-title-btn" onClick={() => onOpenNode(pr.space_id, pr.node_id)}>
                      <ExternalLink size={12} /> {pr.node_title || pr.node_id}
                    </button>
                    {pr.summary ? <div style={{ fontSize: '12.5px', color: 'var(--text-2)', marginTop: '4px' }}>{pr.summary}</div> : null}
                    {pr.merge_note ? (
                      <div
                        style={{
                          fontSize: '12px',
                          color: mergeStatus === 'conflict' ? 'var(--danger)' : 'var(--text-3-aa)',
                          marginTop: '4px',
                        }}
                      >
                        {pr.merge_note}
                      </div>
                    ) : null}
                  </div>
                  <div style={{ display: 'flex', gap: '6px', flexWrap: 'wrap' }}>
                    <button type="button" className="budde-btn is-compact" onClick={() => void toggleProposalDiff(pr)}>
                      {preview ? '收起差异' : mergeStatus === 'conflict' ? '查看冲突与差异' : '查看差异'}
                    </button>
                    {mergeStatus === 'can_rebase' ? (
                      <button
                        type="button"
                        className="budde-btn is-primary is-compact"
                        disabled={busy}
                        onClick={() => void handleApproveProposal(pr, 'rebase')}
                      >
                        <Check size={12} /> 变基合并到 r{curRev}
                      </button>
                    ) : mergeStatus === 'conflict' ? (
                      <button
                        type="button"
                        className="budde-btn is-compact"
                        disabled={busy}
                        onClick={() => setForceOverwriteTarget(pr)}
                      >
                        覆盖为提案快照…
                      </button>
                    ) : (
                      <button
                        type="button"
                        className="budde-btn is-primary is-compact"
                        disabled={busy}
                        onClick={() => void handleApproveProposal(pr, 'strict')}
                      >
                        <Check size={12} /> 批准合并
                      </button>
                    )}
                    <button type="button" className="budde-btn is-danger is-compact" disabled={busy} onClick={() => void handleRejectProposal(pr)}>
                      <X size={12} /> 拒绝
                    </button>
                  </div>
                  {preview ? (
                    <div style={{ display: 'grid', gap: '8px', marginTop: '4px' }}>
                      {preview.merge_status === 'can_rebase' ? (
                        <>
                          <SegmentedTabs
                            ariaLabel="差异视图"
                            value={activeTab === 'original' ? 'original' : 'apply'}
                            onValueChange={(v) => setProposalDiffTab((m) => ({ ...m, [pr.id]: v }))}
                            items={[
                              { value: 'apply', label: `合入当前文档 (r${preview.current_revision} → 合并)` },
                              { value: 'original', label: `Agent 原始提案 (r${preview.base_revision} → 提案)` },
                            ]}
                          />
                          {renderDiff(activeTab === 'original' ? preview.proposal_diff : preview.apply_diff)}
                        </>
                      ) : preview.merge_status === 'conflict' ? (
                        <>
                          <SegmentedTabs
                            ariaLabel="冲突与差异视图"
                            value={activeTab}
                            onValueChange={(v) => setProposalDiffTab((m) => ({ ...m, [pr.id]: v }))}
                            items={[
                              { value: 'conflicts', label: `冲突片段 (${preview.conflicts.length})` },
                              { value: 'original', label: `Agent 原始提案 (r${preview.base_revision} → 提案)` },
                              { value: 'apply', label: `若强制覆盖 (r${preview.current_revision} → 快照)` },
                            ]}
                          />
                          {activeTab === 'conflicts' ? (
                            preview.conflicts.length === 0 ? (
                              <div className="wb-empty-state">缺少基线快照或无法自动对齐，请对照原始提案与当前文档决定是否覆盖或拒绝。</div>
                            ) : (
                              <div style={{ display: 'grid', gap: '8px' }}>
                                {preview.conflicts.map((cf, idx) => (
                                  <div key={idx} className="wb-card" style={{ padding: '8px', gap: '6px', display: 'grid' }}>
                                    <div className="tnum" style={{ fontSize: '11.5px', color: 'var(--text-3-aa)' }}>
                                      冲突 #{idx + 1} · 基线 r{preview.base_revision} 第 {cf.base_start_line}
                                      {cf.base_end_line > cf.base_start_line ? `–${cf.base_end_line}` : ''} 行
                                    </div>
                                    <pre className="wb-diff-pre" style={{ maxHeight: '220px' }}>
                                      {cf.ours_lines.length > 0 ? (
                                        cf.ours_lines.map((line, li) => (
                                          <span key={`o-${li}`} className="wb-diff-del">- 当前 r{preview.current_revision}: {line}</span>
                                        ))
                                      ) : (
                                        <span className="wb-diff-del">- 当前 r{preview.current_revision}: (空)</span>
                                      )}
                                      {cf.theirs_lines.length > 0 ? (
                                        cf.theirs_lines.map((line, li) => (
                                          <span key={`t-${li}`} className="wb-diff-add">+ 提案改动: {line}</span>
                                        ))
                                      ) : (
                                        <span className="wb-diff-add">+ 提案改动: (删除)</span>
                                      )}
                                    </pre>
                                  </div>
                                ))}
                              </div>
                            )
                          ) : activeTab === 'original' ? (
                            renderDiff(preview.proposal_diff)
                          ) : (
                            renderDiff(preview.apply_diff)
                          )}
                        </>
                      ) : (
                        renderDiff(preview.apply_diff)
                      )}
                    </div>
                  ) : null}
                </article>
                );
              })}
            </div>
          </section>
        ) : null}

        {/* Contiguous Folded Activity Groups */}
        <section>
          <h2 className="wb-section-title">活动记录</h2>
          {inboxQuery.isLoading ? (
            <div className="wb-empty-state">加载中…</div>
          ) : groups.length === 0 ? (
            <div className="wb-empty-state">暂无 Agent 活动记录</div>
          ) : (
            <div className="wb-lc-list">
              {groups.map((g) => {
                const latest = g.items[0];
                const hasUnresolved = g.items.some((i) => i.review_status === 'unread' || i.review_status === 'read');
                const prof = g.token_id ? profileMap[g.token_id] : undefined;
                const display = resolveAgentDisplayName(g.token_name, prof);
                const diffName = Boolean(g.token_name && display !== g.token_name);
                return (
                  <article key={g.group_key} className={`wb-card ${g.unread_count > 0 ? 'wb-inbox-unread' : ''}`}>
                    <div className="wb-inbox-head">
                      <span className="wb-inbox-actor">
                        <AgentAvatar size="sm" name={g.token_name || 'MCP Agent'} profile={prof} title={diffName ? `${display}（令牌：${g.token_name}）` : display} />
                        <strong title={diffName ? `令牌原名：${g.token_name}` : undefined}>{display}</strong>
                        <code className="wb-mono-chip">{g.token_prefix}</code>
                        {g.is_folded ? <span className="wb-badge tnum">已折叠 {g.items.length} 次</span> : null}
                        {latest ? <span className="wb-badge">{formatActionLabel(latest.action_type)}</span> : null}
                      </span>
                      <span className="tnum" style={{ fontSize: '11.5px', color: 'var(--text-3-aa)' }}>
                        {new Date(g.latest_at).toLocaleString()}
                      </span>
                    </div>

                    <div className="wb-inbox-meta">
                      <button type="button" className="wb-lc-title-btn" onClick={() => onOpenNode(g.space_id, g.node_id)}>
                        <ExternalLink size={12} /> 跳转到文档
                      </button>
                      {g.revision_from !== null && g.revision_to !== null ? (
                        <span className="tnum wb-mono-chip">r{g.revision_from} → r{g.revision_to}</span>
                      ) : null}
                      {(g.lines_added > 0 || g.lines_removed > 0) ? (
                        <span className="tnum" style={{ fontSize: '11.5px' }}>
                          <span style={{ color: 'var(--diff-add-text)' }}>+{g.lines_added}</span>{' '}
                          <span style={{ color: 'var(--diff-del-text)' }}>-{g.lines_removed}</span>
                        </span>
                      ) : null}
                    </div>

                    {latest?.summary ? (
                      <div style={{ fontSize: '12.5px', color: 'var(--text-2)' }}>{latest.summary}</div>
                    ) : null}

                    <div style={{ display: 'flex', gap: '6px', flexWrap: 'wrap' }}>
                      {g.revision_from !== null && g.revision_to !== null ? (
                        <button type="button" className="budde-btn is-compact" onClick={() => void toggleGroupDiff(g)}>
                          {groupDiffs[g.group_key] ? '收起差异' : '差异'}
                        </button>
                      ) : null}
                      {g.unread_count > 0 ? (
                        <button type="button" className="budde-btn is-compact" disabled={busy} onClick={() => void handleMarkRead(g)}>
                          标为已读
                        </button>
                      ) : null}
                      {hasUnresolved ? (
                        <button type="button" className="budde-btn is-compact" disabled={busy} onClick={() => void handleAcceptGroup(g)}>
                          <Check size={12} /> 验收通过
                        </button>
                      ) : null}
                      {g.revision_from !== null ? (
                        <button type="button" className="budde-btn is-compact" disabled={busy} onClick={() => setRevertTarget(g)}>
                          <RotateCcw size={12} /> 回滚至 r{g.revision_from}
                        </button>
                      ) : null}
                    </div>

                    {groupDiffs[g.group_key] !== undefined ? renderDiff(groupDiffs[g.group_key]!) : null}
                  </article>
                );
              })}
            </div>
          )}
        </section>
      </div>

      <Dialog
        open={forceOverwriteTarget !== null}
        onOpenChange={(v) => !v && setForceOverwriteTarget(null)}
        title="覆盖为提案快照确认"
      >
        {forceOverwriteTarget ? (
          <>
            <div className="budde-dialog-body">
              <p style={{ margin: 0, fontSize: '13px', color: 'var(--text-2)' }}>
                此提案基于 <strong>r{forceOverwriteTarget.base_revision}</strong>，当前文档已更新至{' '}
                <strong>r{forceOverwriteTarget.current_revision ?? forceOverwriteTarget.base_revision}</strong>{' '}
                且存在内容冲突。继续操作将以 Agent 提案快照生成新修订覆盖当前正文，当前{' '}
                <strong>r{forceOverwriteTarget.current_revision ?? forceOverwriteTarget.base_revision}</strong>{' '}
                仍会保留在修订历史中，可随时无损还原。
              </p>
            </div>
            <div className="budde-dialog-footer">
              <button type="button" className="budde-btn" autoFocus onClick={() => setForceOverwriteTarget(null)}>
                取消
              </button>
              <button
                type="button"
                className="budde-btn is-danger"
                disabled={busy}
                onClick={() => void handleApproveProposal(forceOverwriteTarget, 'force_overwrite')}
              >
                确认覆盖
              </button>
            </div>
          </>
        ) : null}
      </Dialog>

      <Dialog open={revertTarget !== null} onOpenChange={(v) => !v && setRevertTarget(null)} title="无损回滚确认">
        {revertTarget ? (
          <>
            <div className="budde-dialog-body">
              <p style={{ margin: 0, fontSize: '13px', color: 'var(--text-2)' }}>
                将文档无损回滚至修订 <strong>r{revertTarget.revision_from}</strong>（系统会追加新的回滚检查点，不会抹除历史版本）。
              </p>
            </div>
            <div className="budde-dialog-footer">
              <button type="button" className="budde-btn" autoFocus onClick={() => setRevertTarget(null)}>取消</button>
              <button type="button" className="budde-btn is-danger" disabled={busy} onClick={() => void confirmRevertGroup()}>
                确认回滚
              </button>
            </div>
          </>
        ) : null}
      </Dialog>
    </div>
  );
}
