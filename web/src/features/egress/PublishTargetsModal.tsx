import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Activity, Plus, Send, Trash2 } from 'lucide-react';
import { egressApi } from '../../shared/api/endpoints';
import type { PingTargetResponse } from '../../shared/api/types';
import { Dialog } from '../../shared/ui/Dialog';
import { Dropdown } from '../../shared/ui/Primitives';
import { useToastStore } from '../../shared/ui/Toast';
import { parseCustomHeadersText } from './egressUtils';

const AUTH_OPTIONS = [
  { value: 'hmac_sha256', label: 'HMAC-SHA256 签名（推荐）' },
  { value: 'bearer', label: 'Bearer Token' },
  { value: 'hmac_and_bearer', label: 'HMAC + Bearer 双重鉴权' },
];

export default function PublishTargetsModal({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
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
    enabled: open,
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
    <Dialog open={open} onOpenChange={onOpenChange} title="外部发布目标（PublishTarget SPI）" className="wb-dialog-wide">
      <div className="budde-dialog-body" style={{ maxHeight: '65vh', overflowY: 'auto' }}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
          <span style={{ fontSize: '12px', color: 'var(--text-3-aa)' }}>
            凭据采用 AAD 绑定 AES-256-GCM 信封加密，仅在空间显式授权后可用。
          </span>
          <button type="button" className="budde-btn is-primary is-compact" onClick={() => setCreating((v) => !v)}>
            <Plus size={12} /> {creating ? '收起表单' : '新增目标'}
          </button>
        </div>

        {creating ? (
          <div className="wb-card">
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
                trigger={
                  <span className="budde-btn is-compact" style={{ width: '100%', justifyContent: 'space-between' }}>
                    <span>{AUTH_OPTIONS.find((o) => o.value === authType)?.label}</span>
                    <span>▾</span>
                  </span>
                }
                options={AUTH_OPTIONS}
                onSelect={(v) => setAuthType(v as typeof authType)}
              />
            </div>
            {(authType === 'hmac_sha256' || authType === 'hmac_and_bearer') ? (
              <label className="auth-field">
                <span className="auth-label">HMAC Signing Secret</span>
                <input className="budde-input is-compact" type="password" placeholder="用于生成 X-Budde-Signature-256" value={signingSecret} onChange={(e) => setSigningSecret(e.target.value)} />
              </label>
            ) : null}
            {(authType === 'bearer' || authType === 'hmac_and_bearer') ? (
              <label className="auth-field">
                <span className="auth-label">Bearer Token</span>
                <input className="budde-input is-compact" type="password" placeholder="写入 Authorization 头" value={bearerToken} onChange={(e) => setBearerToken(e.target.value)} />
              </label>
            ) : null}
            <label className="auth-field">
              <span className="auth-label">自定义请求头（可选，每行 Key: Value）</span>
              <textarea className="budde-input budde-textarea" rows={3} placeholder="X-Source: budde" value={headersText} onChange={(e) => setHeadersText(e.target.value)} />
            </label>
            <button type="button" className="budde-btn is-primary is-compact" disabled={busy || !name.trim() || !slug.trim() || !endpointUrl.trim()} onClick={() => void handleCreate()}>
              注册发布目标
            </button>
          </div>
        ) : null}

        {items.length === 0 ? (
          <div className="wb-empty-state">尚未注册任何外部发布目标</div>
        ) : (
          <div className="wb-lc-list">
            {items.map((t) => {
              const ping = pingResults[t.id];
              return (
                <article key={t.id} className="wb-card">
                  <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '8px', flexWrap: 'wrap' }}>
                    <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', fontWeight: 600, fontSize: '13px' }}>
                      <Send size={13} /> {t.name}
                      <code className="wb-mono-chip">{t.slug}</code>
                    </span>
                    <span className={`wb-badge ${t.is_enabled ? 'is-ok' : ''}`}>{t.is_enabled ? '已启用' : '已停用'}</span>
                  </div>
                  <div style={{ fontSize: '11.5px', color: 'var(--text-3-aa)', wordBreak: 'break-all' }}>
                    {t.endpoint_url} · {t.auth_type} · <code>{t.secret_fingerprint || '无指纹'}</code>
                  </div>
                  <div style={{ display: 'flex', gap: '6px', flexWrap: 'wrap' }}>
                    <button type="button" className="budde-btn is-compact" disabled={busy} onClick={() => void handlePing(t.id)}>
                      <Activity size={12} /> Ping 测试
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
                          pushToast(err instanceof Error ? err.message : '无法移除（可能仍被活跃发布引用）', 'danger');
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
                      {ping.ok ? `连通正常 · HTTP ${ping.http_status} · ${ping.latency_ms}ms` : `失败 · ${ping.error_code ?? ''} ${ping.error_message ?? ''}`}
                    </div>
                  ) : null}
                </article>
              );
            })}
          </div>
        )}
      </div>
      <div className="budde-dialog-footer">
        <button type="button" className="budde-btn" onClick={() => onOpenChange(false)}>关闭</button>
      </div>
    </Dialog>
  );
}
