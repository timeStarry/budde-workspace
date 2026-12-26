import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Check, Copy, ExternalLink, Globe, Lock, RefreshCw, Send, ShieldAlert, Trash2, X } from 'lucide-react';
import { egressApi } from '../../shared/api/endpoints';
import type { NodeDetail, PublicationDTO, SpaceSummary } from '../../shared/api/types';
import { Switch } from '../../shared/ui/Primitives';
import { useToastStore } from '../../shared/ui/Toast';
import { formatDeliveryState, formatRemoteState, formatShareStatus } from './egressUtils';
import { isSafeHttpUrl } from '../artifacts/bridge/sandboxOriginGuard';

export function NodeEgressPanel({
  node,
  space,
  onOpenShareCenter,
  onOpenPublishTargets,
}: {
  node: NodeDetail;
  space: SpaceSummary;
  onOpenShareCenter: () => void;
  onOpenPublishTargets: () => void;
}) {
  const queryClient = useQueryClient();
  const pushToast = useToastStore((s) => s.push);

  const [customSlug, setCustomSlug] = useState('');
  const [password, setPassword] = useState('');
  const [ttlHours, setTtlHours] = useState('');
  const [allowRaw, setAllowRaw] = useState(space.egress_policy.allow_raw_markdown_download);
  const [showToc, setShowToc] = useState(true);
  const [busy, setBusy] = useState(false);
  const [copiedId, setCopiedId] = useState<string | null>(null);
  const [expandedLogs, setExpandedLogs] = useState<Record<string, boolean>>({});

  const sharesQuery = useQuery({
    queryKey: ['node-shares', node.id],
    queryFn: () => egressApi.listNodeShares(node.id),
  });
  const targetsQuery = useQuery({
    queryKey: ['publish-targets'],
    queryFn: () => egressApi.listPublishTargets(),
  });
  const pubsQuery = useQuery({
    queryKey: ['node-publications', node.id],
    queryFn: () => egressApi.listNodePublications(node.id),
    refetchInterval: (q) =>
      q.state.data?.items.some((p) => p.delivery_state === 'pending') ? 2000 : false,
  });

  const shares = sharesQuery.data?.items ?? [];
  const activeShare = shares.find((s) => s.status === 'active') ?? null;
  const suspendedShare = shares.find((s) => s.status === 'suspended_by_policy') ?? null;
  const allTargets = targetsQuery.data?.items ?? [];
  const allowedTargets = allTargets.filter(
    (t) => t.is_enabled && space.egress_policy.allowed_publish_targets.includes(t.id)
  );
  const pubs = pubsQuery.data?.items ?? [];
  const pubByTarget = new Map<string, PublicationDTO>(pubs.map((p) => [p.target_id, p]));
  const detachedPubs = pubs.filter((p) => p.policy_detached && p.remote_state !== 'none');

  const noChannelsEnabled =
    !space.egress_policy.allow_public_share &&
    allowedTargets.length === 0 &&
    !activeShare &&
    !suspendedShare &&
    pubs.length === 0;

  const refresh = async () => {
    await queryClient.invalidateQueries({ queryKey: ['node-shares', node.id] });
    await queryClient.invalidateQueries({ queryKey: ['node-publications', node.id] });
    await queryClient.invalidateQueries({ queryKey: ['shares'] });
  };

  const handleCopy = async (id: string, url: string) => {
    try {
      await navigator.clipboard.writeText(url);
      setCopiedId(id);
      pushToast('已复制分享链接', 'ok');
      setTimeout(() => setCopiedId((cur) => (cur === id ? null : cur)), 1500);
    } catch {
      pushToast('复制失败，请手动复制', 'warn');
    }
  };

  const handleCreateShare = async () => {
    setBusy(true);
    try {
      const ttlNum = ttlHours.trim() ? Number(ttlHours.trim()) : null;
      await egressApi.createShare(node.id, {
        custom_slug: customSlug.trim() || null,
        password: password || null,
        ttl_hours: ttlNum && Number.isFinite(ttlNum) ? Math.round(ttlNum) : null,
        show_toc: showToc,
        allow_raw_download: allowRaw,
      });
      setCustomSlug('');
      setPassword('');
      setTtlHours('');
      await refresh();
      pushToast('已创建受控公开分享链接', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '创建分享失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleRevoke = async (shareId: string) => {
    setBusy(true);
    try {
      await egressApi.revokeShare(shareId);
      await refresh();
      pushToast('已撤销分享（访问即刻返回 410 Gone）', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '撤销失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleRestore = async (shareId: string) => {
    setBusy(true);
    try {
      await egressApi.restoreShare(shareId);
      await refresh();
      pushToast('已恢复公开分享', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '恢复失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleTrigger = async (targetId: string, action: 'draft' | 'publish' | 'unpublish') => {
    setBusy(true);
    try {
      await egressApi.triggerPublish(node.id, { target_id: targetId, action });
      await refresh();
      await queryClient.invalidateQueries({ queryKey: ['pub-logs'] });
      pushToast(`已提交外部操作：${action}`, 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '发布提交失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleCancel = async (pubId: string) => {
    setBusy(true);
    try {
      await egressApi.cancelPublication(pubId);
      await refresh();
      pushToast('已中止待投递任务并失效签名资产链接', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '取消失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  if (noChannelsEnabled) {
    return (
      <div className="wb-card" style={{ gap: '10px' }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: '6px', color: 'var(--text-1)', fontWeight: 600, fontSize: '12.5px' }}>
          <Lock size={14} /> 当前空间为严格私密
        </div>
        <p style={{ margin: 0, fontSize: '12px', color: 'var(--text-3-aa)', lineHeight: 1.55 }}>
          「{space.name}」未启用公开分享或任何外部发布目标，此文档保持零外发噪声。如需外发，请前往「空间设置」调整出站策略。
        </p>
        <div style={{ display: 'flex', gap: '6px', flexWrap: 'wrap' }}>
          <button type="button" className="budde-btn is-compact" onClick={onOpenShareCenter}>
            分享管理中心
          </button>
          <button type="button" className="budde-btn is-compact" onClick={onOpenPublishTargets}>
            发布目标配置
          </button>
        </div>
      </div>
    );
  }

  return (
    <>
      {/* Public Share Section */}
      <div className="wb-card">
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '6px' }}>
          <strong style={{ fontSize: '12.5px', display: 'inline-flex', alignItems: 'center', gap: '6px' }}>
            <Globe size={13} /> 公开只读分享
          </strong>
          <button type="button" className="budde-btn is-compact" onClick={onOpenShareCenter}>
            管理全部
          </button>
        </div>

        {activeShare ? (
          <div style={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: '6px', flexWrap: 'wrap' }}>
              <span className="wb-badge is-ok">{formatShareStatus(activeShare.status).label}</span>
              {activeShare.has_password ? <span className="wb-badge"><Lock size={10} /> 口令保护 v{activeShare.password_version}</span> : null}
              <span className="tnum" style={{ fontSize: '11px', color: 'var(--text-3-aa)' }}>访问 {activeShare.view_count} 次</span>
            </div>
            <div className="wb-share-url-row">
              <code className="wb-mono-chip" style={{ flex: 1, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                {activeShare.share_url}
              </code>
              <button type="button" className="budde-icon-btn" aria-label="复制分享链接" onClick={() => void handleCopy(activeShare.id, activeShare.share_url)}>
                {copiedId === activeShare.id ? <Check size={13} /> : <Copy size={13} />}
              </button>
              {isSafeHttpUrl(activeShare.share_url) ? (
                <a className="budde-icon-btn" href={activeShare.share_url} target="_blank" rel="noopener noreferrer" aria-label="打开公开分享页">
                  <ExternalLink size={13} />
                </a>
              ) : null}
            </div>
            <div style={{ display: 'flex', gap: '6px', flexWrap: 'wrap' }}>
              <button type="button" className="budde-btn is-danger is-compact" disabled={busy} onClick={() => void handleRevoke(activeShare.id)}>
                <Trash2 size={12} /> 立即撤销
              </button>
            </div>
          </div>
        ) : suspendedShare ? (
          <div style={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
            <span className="wb-badge is-warn">策略暂停（可恢复）</span>
            <div style={{ display: 'flex', gap: '6px' }}>
              <button type="button" className="budde-btn is-primary is-compact" disabled={busy || !space.egress_policy.allow_public_share} onClick={() => void handleRestore(suspendedShare.id)}>
                恢复分享
              </button>
              <button type="button" className="budde-btn is-danger is-compact" disabled={busy} onClick={() => void handleRevoke(suspendedShare.id)}>
                彻底撤销
              </button>
            </div>
          </div>
        ) : space.egress_policy.allow_public_share ? (
          <div style={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
            <label className="auth-field">
              <span className="auth-label">自定义短链（可选，4-64 小写字母/数字/连字符）</span>
              <input className="budde-input is-compact" placeholder="例如 release-notes-2026" value={customSlug} onChange={(e) => setCustomSlug(e.target.value)} />
            </label>
            <label className="auth-field">
              <span className="auth-label">
                访问口令{space.egress_policy.require_share_password ? '（空间策略强制要求）' : '（可选）'}
              </span>
              <input className="budde-input is-compact" type="password" autoComplete="new-password" placeholder="留空表示免密访问" value={password} onChange={(e) => setPassword(e.target.value)} />
            </label>
            <label className="auth-field">
              <span className="auth-label">有效期（小时，可选）</span>
              <input className="budde-input is-compact tnum" type="number" min={1} max={8760} placeholder="例如 72" value={ttlHours} onChange={(e) => setTtlHours(e.target.value)} />
            </label>
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', fontSize: '12px' }}>
              <span>显示右侧目录</span>
              <Switch label="显示目录" checked={showToc} onChange={setShowToc} />
            </div>
            {space.egress_policy.allow_raw_markdown_download ? (
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', fontSize: '12px' }}>
                <span>允许下载原文 (.md)</span>
                <Switch label="允许下载原文" checked={allowRaw} onChange={setAllowRaw} />
              </div>
            ) : null}
            <button type="button" className="budde-btn is-primary is-compact" disabled={busy} onClick={() => void handleCreateShare()}>
              <Globe size={12} /> 创建公开分享链接
            </button>
          </div>
        ) : (
          <div style={{ fontSize: '12px', color: 'var(--text-3-aa)' }}>当前空间已关闭公开分享。</div>
        )}
      </div>

      {/* Publish Targets Section */}
      {(allowedTargets.length > 0 || detachedPubs.length > 0) ? (
        <div className="wb-card">
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '6px' }}>
            <strong style={{ fontSize: '12.5px', display: 'inline-flex', alignItems: 'center', gap: '6px' }}>
              <Send size={13} /> 外部发布目标
            </strong>
            <button type="button" className="budde-btn is-compact" onClick={onOpenPublishTargets}>
              配置目标
            </button>
          </div>

          {allowedTargets.map((t) => {
            const pub = pubByTarget.get(t.id);
            const rState = formatRemoteState(pub?.remote_state ?? 'none');
            const dState = formatDeliveryState(pub?.delivery_state ?? 'idle');
            const logsOpen = Boolean(pub && expandedLogs[pub.id]);
            return (
              <div key={t.id} className="wb-card" style={{ padding: '8px 10px' }}>
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '6px' }}>
                  <span style={{ fontWeight: 600, fontSize: '12px' }}>{t.name}</span>
                  <span className="wb-mono-chip">{t.slug}</span>
                </div>
                <div style={{ display: 'flex', gap: '4px', flexWrap: 'wrap' }}>
                  <span className={`wb-badge ${rState.tone === 'ok' ? 'is-ok' : rState.tone === 'warn' ? 'is-warn' : ''}`}>
                    {rState.label}
                  </span>
                  <span className={`wb-badge ${dState.tone === 'danger' ? 'is-danger' : dState.tone === 'warn' ? 'is-warn' : ''}`}>
                    {dState.label}
                  </span>
                  {pub?.is_stale ? <span className="wb-badge is-warn">有新修订</span> : null}
                </div>
                {pub?.external_url && isSafeHttpUrl(pub.external_url) ? (
                  <a href={pub.external_url} target="_blank" rel="noopener noreferrer" style={{ fontSize: '11.5px', color: 'var(--accent-text)', display: 'inline-flex', alignItems: 'center', gap: '4px' }}>
                    <ExternalLink size={11} /> 查看外部发布页
                  </a>
                ) : null}
                {pub?.last_error_message ? (
                  <div style={{ fontSize: '11px', color: 'var(--danger)' }}>
                    {pub.last_error_code}: {pub.last_error_message}
                  </div>
                ) : null}
                <div style={{ display: 'flex', gap: '4px', flexWrap: 'wrap' }}>
                  {t.supported_actions.includes('draft') ? (
                    <button type="button" className="budde-btn is-compact" disabled={busy || pub?.delivery_state === 'pending'} onClick={() => void handleTrigger(t.id, 'draft')}>
                      推送草稿
                    </button>
                  ) : null}
                  {t.supported_actions.includes('publish') ? (
                    <button type="button" className="budde-btn is-primary is-compact" disabled={busy || pub?.delivery_state === 'pending'} onClick={() => void handleTrigger(t.id, 'publish')}>
                      <Send size={11} /> {pub?.remote_state === 'published' ? '重新发布' : '发布'}
                    </button>
                  ) : null}
                  {t.supported_actions.includes('unpublish') && pub?.remote_state === 'published' ? (
                    <button type="button" className="budde-btn is-danger is-compact" disabled={busy || pub.delivery_state === 'pending'} onClick={() => void handleTrigger(t.id, 'unpublish')}>
                      下线
                    </button>
                  ) : null}
                  {pub?.delivery_state === 'pending' ? (
                    <button type="button" className="budde-btn is-compact" disabled={busy} onClick={() => void handleCancel(pub.id)}>
                      <X size={11} /> 取消
                    </button>
                  ) : null}
                  {pub ? (
                    <button type="button" className="budde-btn is-compact" onClick={() => setExpandedLogs((m) => ({ ...m, [pub.id]: !m[pub.id] }))}>
                      <RefreshCw size={11} /> 日志
                    </button>
                  ) : null}
                </div>
                {pub && logsOpen ? <DeliveryLogsMini pubId={pub.id} /> : null}
              </div>
            );
          })}

          {detachedPubs.map((pub) => (
            <div key={pub.id} className="wb-card" style={{ padding: '8px 10px' }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: '6px', fontSize: '12px', color: 'var(--warn-text)' }}>
                <ShieldAlert size={13} />
                <span>{pub.target_name || pub.target_slug}（策略已解绑）</span>
              </div>
              {pub.allow_one_time_unpublish && pub.remote_state === 'published' ? (
                <button type="button" className="budde-btn is-danger is-compact" disabled={busy} onClick={() => void handleTrigger(pub.target_id, 'unpublish')}>
                  执行一次性下线
                </button>
              ) : null}
            </div>
          ))}
        </div>
      ) : null}
    </>
  );
}

function DeliveryLogsMini({ pubId }: { pubId: string }) {
  const logsQuery = useQuery({
    queryKey: ['pub-logs', pubId],
    queryFn: () => egressApi.listPublicationLogs(pubId),
  });
  const logs = logsQuery.data?.items ?? [];
  if (logsQuery.isLoading) return <div style={{ fontSize: '11px', color: 'var(--text-3-aa)' }}>加载投递日志…</div>;
  if (logs.length === 0) return <div style={{ fontSize: '11px', color: 'var(--text-3-aa)' }}>暂无投递记录</div>;
  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: '4px', marginTop: '4px' }}>
      {logs.slice(0, 5).map((l) => (
        <div key={l.delivery_id} className="tnum" style={{ fontSize: '11px', color: 'var(--text-2)', borderTop: '1px solid var(--border)', paddingTop: '4px' }}>
          <span>{l.action} · r{l.snapshot_revision} · #{l.attempt_no}</span>{' '}
          <span className={l.http_status && l.http_status >= 200 && l.http_status < 300 ? 'wb-badge is-ok' : 'wb-badge is-danger'}>
            {l.is_aborted ? '已中止' : l.http_status ? `HTTP ${l.http_status}` : l.error_code ?? '失败'}
          </span>
        </div>
      ))}
    </div>
  );
}

export default NodeEgressPanel;
