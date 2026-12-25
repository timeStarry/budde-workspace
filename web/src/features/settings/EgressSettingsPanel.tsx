import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Activity, Check, Copy, ExternalLink, Globe, Lock, Plus, Send, Trash2 } from 'lucide-react';
import { egressApi } from '../../shared/api/endpoints';
import type { PingTargetResponse } from '../../shared/api/types';
import { Dropdown } from '../../shared/ui/Primitives';
import { useToastStore } from '../../shared/ui/Toast';
import { formatShareStatus, parseCustomHeadersText } from '../egress/egressUtils';
import type { EgressSubTab } from './types';

const AUTH_OPTIONS = [
  { value: 'hmac_sha256', label: 'HMAC-SHA256 签名（推荐）' },
  { value: 'bearer', label: 'Bearer Token' },
  { value: 'hmac_and_bearer', label: 'HMAC + Bearer 双重鉴权' },
];

export function EgressSettingsPanel({ initialSubTab = 'shares' }: { initialSubTab?: EgressSubTab }) {
  const [subTab, setSubTab] = useState<EgressSubTab>(initialSubTab);

  return (
    <div className="wb-settings-sections">
      <div className="wb-settings-toolbar">
        <div className="wb-mode-switch" role="tablist" aria-label="外发管理选项卡">
          <button type="button" role="tab" aria-selected={subTab === 'shares'} className={`wb-mode-btn ${subTab === 'shares' ? 'is-active' : ''}`} onClick={() => setSubTab('shares')}>
            公开分享
          </button>
          <button type="button" role="tab" aria-selected={subTab === 'targets'} className={`wb-mode-btn ${subTab === 'targets' ? 'is-active' : ''}`} onClick={() => setSubTab('targets')}>
            外部发布目标
          </button>
        </div>
      </div>
      {subTab === 'shares' ? <SharesSubPanel /> : <TargetsSubPanel />}
    </div>
  );
}

function SharesSubPanel() {
  const queryClient = useQueryClient();
  const pushToast = useToastStore((s) => s.push);
  const [statusFilter, setStatusFilter] = useState('');
  const [busy, setBusy] = useState(false);
  const [copiedId, setCopiedId] = useState<string | null>(null);

  const sharesQuery = useQuery({
    queryKey: ['shares', statusFilter],
    queryFn: () => egressApi.listShares({ status: statusFilter || undefined }),
  });
  const items = sharesQuery.data?.items ?? [];

  const refresh = async () => {
    await queryClient.invalidateQueries({ queryKey: ['shares'] });
    await queryClient.invalidateQueries({ queryKey: ['node-shares'] });
  };

  const handleCopy = async (id: string, url: string) => {
    try {
      await navigator.clipboard.writeText(url);
      setCopiedId(id);
      pushToast('已复制链接', 'ok');
      setTimeout(() => setCopiedId((c) => (c === id ? null : c)), 1500);
    } catch {
      pushToast('复制失败', 'warn');
    }
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
      <div className="wb-mode-switch" role="group" aria-label="分享状态筛选" style={{ alignSelf: 'flex-start' }}>
        {([
          ['', '全部'],
          ['active', '已启用'],
          ['suspended_by_policy', '策略暂停'],
          ['revoked', '已撤销'],
        ] as const).map(([val, lbl]) => (
          <button key={val || 'all'} type="button" className={`wb-mode-btn ${statusFilter === val ? 'is-active' : ''}`} onClick={() => setStatusFilter(val)}>
            {lbl}
          </button>
        ))}
      </div>

      {sharesQuery.isLoading ? (
        <div className="wb-empty-state">加载中…</div>
      ) : items.length === 0 ? (
        <div className="wb-empty-state">暂无匹配的分享记录</div>
      ) : (
        <div className="wb-lc-list">
          {items.map((sh) => {
            const st = formatShareStatus(sh.status);
            return (
              <article key={sh.id} className="wb-settings-card" style={{ gap: '8px' }}>
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '8px', flexWrap: 'wrap' }}>
                  <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', fontWeight: 600, fontSize: '13px' }}>
                    <Globe size={13} />
                    {sh.node_title || sh.node_id}
                    {sh.space_name ? <span className="wb-mono-chip">{sh.space_name}</span> : null}
                  </span>
                  <span className={`wb-badge ${st.tone === 'ok' ? 'is-ok' : st.tone === 'warn' ? 'is-warn' : st.tone === 'danger' ? 'is-danger' : ''}`}>
                    {st.label}
                  </span>
                </div>
                <div style={{ display: 'flex', alignItems: 'center', gap: '8px', flexWrap: 'wrap', fontSize: '12px', color: 'var(--text-3-aa)' }} className="tnum">
                  <code className="wb-mono-chip">{sh.share_url}</code>
                  {sh.has_password ? <span className="wb-badge"><Lock size={10} /> 口令</span> : null}
                  <span>浏览 {sh.view_count} 次</span>
                </div>
                <div style={{ display: 'flex', gap: '6px', flexWrap: 'wrap' }}>
                  <button type="button" className="budde-btn is-compact" onClick={() => void handleCopy(sh.id, sh.share_url)}>
                    {copiedId === sh.id ? <Check size={12} /> : <Copy size={12} />} 复制
                  </button>
                  {sh.status === 'active' ? (
                    <a className="budde-btn is-compact" href={sh.share_url} target="_blank" rel="noreferrer">
                      <ExternalLink size={12} /> 打开
                    </a>
                  ) : null}
                  {sh.status === 'suspended_by_policy' ? (
                    <button
                      type="button"
                      className="budde-btn is-primary is-compact"
                      disabled={busy}
                      onClick={async () => {
                        setBusy(true);
                        try {
                          await egressApi.restoreShare(sh.id);
                          await refresh();
                          pushToast('分享已恢复', 'ok');
                        } catch (err) {
                          pushToast(err instanceof Error ? err.message : '恢复失败', 'danger');
                        } finally {
                          setBusy(false);
                        }
                      }}
                    >
                      恢复
                    </button>
                  ) : null}
                  {sh.status !== 'revoked' ? (
                    <button
                      type="button"
                      className="budde-btn is-danger is-compact"
                      disabled={busy}
                      onClick={async () => {
                        setBusy(true);
                        try {
                          await egressApi.revokeShare(sh.id);
                          await refresh();
                          pushToast('分享已撤销（即刻 410 Gone）', 'ok');
                        } catch (err) {
                          pushToast(err instanceof Error ? err.message : '撤销失败', 'danger');
                        } finally {
                          setBusy(false);
                        }
                      }}
                    >
                      <Trash2 size={12} /> 撤销
                    </button>
                  ) : null}
                </div>
              </article>
            );
          })}
        </div>
      )}
    </div>
  );
}

function TargetsSubPanel() {
  const queryClient = useQueryClient();
  const pushToast = useToastStore((s) => s.push);

  const [creating, setCreating] = useState(false);
  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');
  const [endpointUrl, setEndpointUrl] = useState('');
  const [authType, setAuthType] = useState<'hmac_sha256' | 'bearer' | 'hmac_and_bearer'>('hmac_sha256');
  const [signingSecret, setSigningSecret] = useState('');
  const [bearerToken, setBearerToken] = useState('');
  const [headersText, setHeadersText] = useState('');
  const [busy, setBusy] = useState(false);
  const [pingResults, setPingResults] = useState<Record<string, PingTargetResponse>>({});

  const targetsQuery = useQuery({
    queryKey: ['publish-targets'],
    queryFn: () => egressApi.listPublishTargets(),
  });
  const items = targetsQuery.data?.items ?? [];

  const refresh = () => queryClient.invalidateQueries({ queryKey: ['publish-targets'] });

  const handleCreate = async () => {
    const parsed = parseCustomHeadersText(headersText);
    if (parsed.error) {
      pushToast(parsed.error, 'danger');
      return;
    }
    setBusy(true);
    try {
      await egressApi.createPublishTarget({
        name: name.trim(),
        slug: slug.trim().toLowerCase(),
        endpoint_url: endpointUrl.trim(),
        auth_type: authType,
        signing_secret: signingSecret.trim() || undefined,
        bearer_token: bearerToken.trim() || undefined,
        custom_headers: parsed.headers,
        supported_actions: ['draft', 'publish', 'unpublish'],
        supported_node_types: ['markdown'],
      });
      setCreating(false);
      setName('');
      setSlug('');
      setEndpointUrl('');
      setSigningSecret('');
      setBearerToken('');
      setHeadersText('');
      await refresh();
      pushToast('外部发布目标已注册（凭据已信封加密）', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '创建发布目标失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handlePing = async (targetId: string) => {
    setBusy(true);
    try {
      const res = await egressApi.pingPublishTarget(targetId);
      setPingResults((m) => ({ ...m, [targetId]: res }));
      pushToast(res.ok ? `Ping 成功（${res.latency_ms}ms）` : `Ping 失败：${res.error_code ?? res.http_status}`, res.ok ? 'ok' : 'danger');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : 'Ping 失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '8px', flexWrap: 'wrap' }}>
        <span style={{ fontSize: '12px', color: 'var(--text-3-aa)' }}>
          凭据采用 AAD 绑定 AES-256-GCM 信封加密，仅在空间显式授权后可用。
        </span>
        <button type="button" className="budde-btn is-primary is-compact" onClick={() => setCreating((v) => !v)}>
          <Plus size={12} /> {creating ? '收起表单' : '新增目标'}
        </button>
      </div>

      {creating ? (
        <div className="wb-settings-card" style={{ gap: '10px' }}>
          <label className="auth-field">
            <span className="auth-label">名称</span>
            <input className="budde-input is-compact" placeholder="例如 个人博客 Webhook" value={name} onChange={(e) => setName(e.target.value)} />
          </label>
          <label className="auth-field">
            <span className="auth-label">标识 Slug</span>
            <input className="budde-input is-compact" placeholder="例如 personal-blog" value={slug} onChange={(e) => setSlug(e.target.value)} />
          </label>
          <label className="auth-field">
            <span className="auth-label">Endpoint URL</span>
            <input className="budde-input is-compact" placeholder="https://example.com/webhooks/budde" value={endpointUrl} onChange={(e) => setEndpointUrl(e.target.value)} />
          </label>
          <div className="auth-field">
            <span className="auth-label">鉴权方式</span>
            <Dropdown
              ariaLabel="选择鉴权方式"
              trigger={<span className="budde-btn is-compact" style={{ width: '100%', justifyContent: 'space-between' }}><span>{AUTH_OPTIONS.find((o) => o.value === authType)?.label}</span><span>▾</span></span>}
              options={AUTH_OPTIONS}
              onSelect={(v) => setAuthType(v as typeof authType)}
            />
          </div>
          {authType !== 'bearer' ? (
            <label className="auth-field">
              <span className="auth-label">HMAC Signing Secret</span>
              <input className="budde-input is-compact" type="password" value={signingSecret} onChange={(e) => setSigningSecret(e.target.value)} />
            </label>
          ) : null}
          {authType !== 'hmac_sha256' ? (
            <label className="auth-field">
              <span className="auth-label">Bearer Token</span>
              <input className="budde-input is-compact" type="password" value={bearerToken} onChange={(e) => setBearerToken(e.target.value)} />
            </label>
          ) : null}
          <label className="auth-field">
            <span className="auth-label">自定义请求头（可选，每行 Key: Value）</span>
            <textarea className="budde-input" rows={2} value={headersText} onChange={(e) => setHeadersText(e.target.value)} />
          </label>
          <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '8px' }}>
            <button type="button" className="budde-btn is-compact" onClick={() => setCreating(false)}>取消</button>
            <button type="button" className="budde-btn is-primary is-compact" disabled={busy || !name.trim() || !slug.trim() || !endpointUrl.trim()} onClick={() => void handleCreate()}>
              注册目标
            </button>
          </div>
        </div>
      ) : null}

      {items.length === 0 ? (
        <div className="wb-empty-state">尚未注册外部发布目标</div>
      ) : (
        <div className="wb-lc-list">
          {items.map((t) => {
            const ping = pingResults[t.id];
            return (
              <article key={t.id} className="wb-settings-card" style={{ gap: '8px' }}>
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '8px', flexWrap: 'wrap' }}>
                  <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', fontWeight: 600, fontSize: '13px' }}>
                    <Send size={13} /> {t.name}
                    <code className="wb-mono-chip">{t.slug}</code>
                  </span>
                  <span className={`wb-badge ${t.is_enabled ? 'is-ok' : ''}`}>{t.is_enabled ? '已启用' : '已停用'}</span>
                </div>
                <div style={{ fontSize: '11.5px', color: 'var(--text-3-aa)', wordBreak: 'break-all' }}>
                  {t.endpoint_url} · {t.auth_type}
                </div>
                <div style={{ display: 'flex', gap: '6px', flexWrap: 'wrap' }}>
                  <button type="button" className="budde-btn is-compact" disabled={busy} onClick={() => void handlePing(t.id)}>
                    <Activity size={12} /> 连通性 Ping
                  </button>
                  <button
                    type="button"
                    className="budde-btn is-danger is-compact"
                    disabled={busy}
                    onClick={async () => {
                      setBusy(true);
                      try {
                        await egressApi.deletePublishTarget(t.id);
                        await refresh();
                        pushToast('发布目标已移除', 'ok');
                      } catch (err) {
                        pushToast(err instanceof Error ? err.message : '移除失败', 'danger');
                      } finally {
                        setBusy(false);
                      }
                    }}
                  >
                    <Trash2 size={12} /> 删除
                  </button>
                </div>
                {ping ? (
                  <div className="tnum" style={{ fontSize: '11.5px', color: ping.ok ? 'var(--ok-text)' : 'var(--danger)' }}>
                    {ping.ok ? `Ping 成功 · HTTP ${ping.http_status} · ${ping.latency_ms}ms` : `Ping 失败 · ${ping.error_code ?? ping.http_status} · ${ping.error_message ?? ''}`}
                  </div>
                ) : null}
              </article>
            );
          })}
        </div>
      )}
    </div>
  );
}
