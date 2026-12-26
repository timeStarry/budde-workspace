import { type FormEvent, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Copy, KeyRound, RefreshCw, ShieldAlert, Sparkles } from 'lucide-react';
import { mcpApi } from '../../shared/api/endpoints';
import type { McpCapability, RateLimitTier, SpaceScopeGrant, SpaceSummary } from '../../shared/api/types';
import { Dialog } from '../../shared/ui/Dialog';
import { ColorDot, Dropdown } from '../../shared/ui/Primitives';
import { useToastStore } from '../../shared/ui/Toast';
import { buildMcpClientSnippet, buildMcpConnectionPrompt, formatOutcomeLabel, MCP_TOOL_OPTIONS } from './collabUtils';

const ALL_CAPS: Array<{ key: McpCapability; label: string }> = [
  { key: 'read', label: '读' },
  { key: 'write', label: '写' },
  { key: 'lifecycle', label: '工作流' },
  { key: 'share', label: '分享' },
  { key: 'publish', label: '发布' },
];

export default function McpSettingsModal({
  open,
  spaces,
  onClose,
}: {
  open: boolean;
  spaces: SpaceSummary[];
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const pushToast = useToastStore((s) => s.push);

  const [tab, setTab] = useState<'tokens' | 'audit'>('tokens');
  const [name, setName] = useState('');
  const [tier, setTier] = useState<RateLimitTier>('standard');
  const [expiresDays, setExpiresDays] = useState('90');
  const [scopeMap, setScopeMap] = useState<Record<string, McpCapability[]>>({});
  const [revealedToken, setRevealedToken] = useState<string | null>(null);
  const [toolFilter, setToolFilter] = useState('');
  const [busy, setBusy] = useState(false);

  const tokensQuery = useQuery({
    queryKey: ['mcp-tokens'],
    queryFn: () => mcpApi.listTokens(),
    enabled: open && tab === 'tokens',
  });

  const auditQuery = useQuery({
    queryKey: ['mcp-audit-logs', toolFilter],
    queryFn: () => mcpApi.auditLogs({ toolName: toolFilter || undefined, limit: 100 }),
    enabled: open && tab === 'audit',
  });

  const toggleCap = (spaceId: string, cap: McpCapability) => {
    setScopeMap((prev) => {
      const cur = new Set(prev[spaceId] ?? []);
      if (cur.has(cap)) {
        cur.delete(cap);
        if (cap === 'read') cur.clear();
      } else {
        cur.add(cap);
        cur.add('read');
      }
      return { ...prev, [spaceId]: Array.from(cur) };
    });
  };

  const handleCreate = async (e: FormEvent) => {
    e.preventDefault();
    if (!name.trim() || busy) return;
    const grants: SpaceScopeGrant[] = Object.entries(scopeMap)
      .filter(([, caps]) => caps.length > 0)
      .map(([space_id, capabilities]) => ({ space_id, capabilities }));
    if (grants.length === 0) {
      pushToast('请至少为一个空间授予 read 权限', 'warn');
      return;
    }
    setBusy(true);
    try {
      const days = expiresDays.trim() ? Math.max(1, Number(expiresDays)) : null;
      const res = await mcpApi.createToken({
        name: name.trim(),
        space_scopes: grants,
        rate_limit_tier: tier,
        expires_in_days: days,
      });
      setRevealedToken(res.plaintext_token);
      setName('');
      setScopeMap({});
      await queryClient.invalidateQueries({ queryKey: ['mcp-tokens'] });
      pushToast('已生成新的 MCP 访问令牌（请立即保存）', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '创建令牌失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleRotate = async (tokenId: string, graceHours: number) => {
    setBusy(true);
    try {
      const res = await mcpApi.rotateToken(tokenId, graceHours);
      setRevealedToken(res.plaintext_token);
      await queryClient.invalidateQueries({ queryKey: ['mcp-tokens'] });
      pushToast(graceHours > 0 ? '已轮换（旧令牌 24h 后失效）' : '已轮换（旧令牌立即吊销）', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '轮换失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleRevoke = async (tokenId: string) => {
    setBusy(true);
    try {
      await mcpApi.revokeToken(tokenId);
      await queryClient.invalidateQueries({ queryKey: ['mcp-tokens'] });
      pushToast('令牌已吊销并断开实时会话', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '吊销失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const copyText = async (txt: string, msg: string) => {
    try {
      await navigator.clipboard.writeText(txt);
      pushToast(msg, 'ok');
    } catch {
      pushToast('剪贴板复制失败，请手动选取', 'warn');
    }
  };

  const tokens = tokensQuery.data?.tokens ?? [];
  const logs = auditQuery.data?.logs ?? [];
  const origin = typeof window !== 'undefined' ? window.location.origin : 'http://127.0.0.1:8080';

  return (
    <Dialog open={open} onOpenChange={(v) => !v && onClose()} title="MCP 访问令牌与审计" className="wb-wide-dialog">
      <div className="budde-dialog-body wb-lc-config-body">
        <div className="wb-mode-switch" role="tablist" aria-label="MCP 管理面板">
          <button type="button" role="tab" aria-selected={tab === 'tokens'} className={`wb-mode-btn ${tab === 'tokens' ? 'is-active' : ''}`} onClick={() => setTab('tokens')}>
            访问令牌
          </button>
          <button type="button" role="tab" aria-selected={tab === 'audit'} className={`wb-mode-btn ${tab === 'audit' ? 'is-active' : ''}`} onClick={() => setTab('audit')}>
            审计日志
          </button>
        </div>

        {revealedToken ? (
          <div className="wb-card wb-banner is-warn" style={{ flexDirection: 'column', alignItems: 'stretch' }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', fontWeight: 600 }}>
                <ShieldAlert size={14} /> 令牌仅展示一次，请立即保存
              </span>
              <button type="button" className="budde-btn is-compact" onClick={() => setRevealedToken(null)}>我已保存</button>
            </div>
            <div className="wb-mcp-secret-box">
              <code>{revealedToken}</code>
              <button type="button" className="budde-btn is-compact" onClick={() => void copyText(revealedToken, '已复制令牌')}>
                <Copy size={12} /> 复制
              </button>
            </div>
            <pre className="wb-diff-pre" style={{ maxHeight: '220px' }}>{buildMcpClientSnippet(origin, revealedToken)}</pre>
            <div style={{ display: 'flex', gap: '8px', flexWrap: 'wrap' }}>
              <button
                type="button"
                className="budde-btn is-primary is-compact"
                onClick={() =>
                  void copyText(
                    buildMcpConnectionPrompt(origin, { token: revealedToken }),
                    '已复制带令牌的 MCP 连接 Prompt'
                  )
                }
              >
                <Sparkles size={12} /> 复制 MCP 连接 Prompt
              </button>
              <button
                type="button"
                className="budde-btn is-compact"
                onClick={() => void copyText(buildMcpClientSnippet(origin, revealedToken), '已复制 MCP 客户端配置')}
              >
                <Copy size={12} /> 复制客户端 JSON
              </button>
            </div>
          </div>
        ) : null}

        {tab === 'tokens' ? (
          <>
            <form className="wb-card" onSubmit={handleCreate}>
              <strong style={{ fontSize: '12.5px' }}>签发新令牌</strong>
              <div className="wb-lc-form-row">
                <input
                  className="budde-input is-compact"
                  placeholder="令牌名称（例如：Desktop Assistant）"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  style={{ flex: 1 }}
                />
                <Dropdown
                  ariaLabel="限流档位"
                  trigger={<span className="budde-btn is-compact">档位：{tier} ▾</span>}
                  options={[
                    { value: 'restricted', label: 'restricted（低频）' },
                    { value: 'standard', label: 'standard（标准）' },
                    { value: 'elevated', label: 'elevated（高频）' },
                  ]}
                  onSelect={(v) => setTier(v as RateLimitTier)}
                />
                <input
                  className="budde-input is-compact tnum"
                  type="number"
                  min={1}
                  max={365}
                  value={expiresDays}
                  onChange={(e) => setExpiresDays(e.target.value)}
                  style={{ width: '74px' }}
                  title="有效天数"
                />
              </div>

              <div className="wb-mcp-matrix">
                {spaces.filter((s) => s.status !== 'trashed').map((sp) => (
                  <div key={sp.id} className="wb-mcp-matrix-row">
                    <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', minWidth: '120px' }}>
                      <ColorDot token={sp.icon.color_token} size={7} />
                      <span>{sp.name}</span>
                    </span>
                    <div style={{ display: 'flex', gap: '4px', flexWrap: 'wrap' }}>
                      {ALL_CAPS.map((cap) => {
                        const on = (scopeMap[sp.id] ?? []).includes(cap.key);
                        return (
                          <button
                            key={cap.key}
                            type="button"
                            className={`budde-btn is-compact ${on ? 'is-selected' : ''}`}
                            onClick={() => toggleCap(sp.id, cap.key)}
                          >
                            {cap.label}
                          </button>
                        );
                      })}
                    </div>
                  </div>
                ))}
              </div>

              <button type="submit" className="budde-btn is-primary is-compact" style={{ alignSelf: 'flex-start' }} disabled={busy || !name.trim()}>
                <KeyRound size={12} /> 签发令牌
              </button>
            </form>

            <div className="wb-lc-list">
              {tokens.map((tok) => (
                <div key={tok.id} className="wb-card" style={{ opacity: tok.revoked_at ? 0.55 : 1 }}>
                  <div className="wb-inbox-head">
                    <span className="wb-inbox-actor">
                      <KeyRound size={13} />
                      <strong>{tok.name}</strong>
                      <code className="wb-mono-chip">{tok.token_prefix}…</code>
                      <span className="wb-badge">{tok.rate_limit_tier}</span>
                      {tok.revoked_at ? <span className="wb-badge is-danger">已吊销</span> : null}
                    </span>
                    <span className="tnum" style={{ fontSize: '11px', color: 'var(--text-3-aa)' }}>
                      {tok.last_used_at ? `最近调用：${new Date(tok.last_used_at).toLocaleString()}` : '尚未使用'}
                    </span>
                  </div>
                  <div style={{ fontSize: '11.5px', color: 'var(--text-2)' }}>
                    授权空间：{tok.space_scopes.map((g) => `${spaces.find((s) => s.id === g.space_id)?.name ?? g.space_id} (${g.capabilities.join('/')})`).join(' · ')}
                  </div>
                  {!tok.revoked_at ? (
                    <div style={{ display: 'flex', gap: '6px', flexWrap: 'wrap' }}>
                      <button type="button" className="budde-btn is-compact" disabled={busy} onClick={() => void handleRotate(tok.id, 24)}>
                        <RefreshCw size={11} /> 轮换（24h 宽限）
                      </button>
                      <button type="button" className="budde-btn is-danger is-compact" disabled={busy} onClick={() => void handleRevoke(tok.id)}>
                        立即吊销
                      </button>
                    </div>
                  ) : null}
                </div>
              ))}
              {tokens.length === 0 ? <div className="wb-empty-state">尚未签发 MCP 令牌</div> : null}
            </div>
          </>
        ) : (
          <>
            <div style={{ display: 'flex', gap: '8px', alignItems: 'center' }}>
              <Dropdown
                ariaLabel="按工具筛选"
                trigger={<span className="budde-btn is-compact">{toolFilter || '全部工具'} ▾</span>}
                options={[
                  { value: '', label: '全部工具' },
                  ...MCP_TOOL_OPTIONS.map((t) => ({ value: t, label: t })),
                ]}
                onSelect={setToolFilter}
              />
            </div>

            <div className="wb-lc-list">
              {logs.map((log) => {
                const outcome = formatOutcomeLabel(log.outcome);
                const badgeClass =
                  outcome.tone === 'ok' ? 'is-ok' :
                  outcome.tone === 'warn' ? 'is-warn' :
                  outcome.tone === 'danger' ? 'is-danger' : '';
                return (
                  <div key={log.id} className="wb-card">
                    <div className="wb-inbox-head">
                      <span className="wb-inbox-actor">
                        <code className="wb-mono-chip">{log.tool_name}</code>
                        <span className={`wb-badge ${badgeClass}`}>{outcome.label}</span>
                        {log.error_code ? <code className="wb-mono-chip">{log.error_code}</code> : null}
                      </span>
                      <span className="tnum" style={{ fontSize: '11px', color: 'var(--text-3-aa)' }}>
                        {log.latency_ms}ms · {new Date(log.occurred_at).toLocaleString()}
                      </span>
                    </div>
                    <div style={{ fontSize: '11.5px', color: 'var(--text-3-aa)' }}>
                      {log.token_name || '-'} ({log.token_prefix || '-'})
                      {log.revision_before !== null && log.revision_after !== null ? ` · r${log.revision_before} → r${log.revision_after}` : ''}
                    </div>
                  </div>
                );
              })}
              {logs.length === 0 ? <div className="wb-empty-state">暂无审计记录</div> : null}
            </div>
          </>
        )}
      </div>
      <div className="budde-dialog-footer">
        <button type="button" className="budde-btn" onClick={onClose}>关闭</button>
      </div>
    </Dialog>
  );
}
