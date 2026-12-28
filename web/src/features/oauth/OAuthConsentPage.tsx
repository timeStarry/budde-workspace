import { useEffect, useMemo, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import { ShieldCheck } from 'lucide-react';
import { oauthApi, spacesApi } from '../../shared/api/endpoints';
import type { McpCapability, RateLimitTier, SpaceScopeGrant } from '../../shared/api/types';
import { Button } from '../../shared/ui/Button';
import { FormField, Input } from '../../shared/ui/Field';
import { ColorDot, Switch } from '../../shared/ui/Primitives';
import { useToastStore } from '../../shared/ui/Toast';
import {
  MCP_CAPABILITY_GROUPS,
  MCP_ROLE_PRESETS,
  toggleCapability,
  type McpPresetId,
} from '../settings/mcpPermissions';

const BLOCKED_OAUTH_SCHEMES = new Set(['javascript:', 'data:', 'vbscript:', 'file:', 'blob:', 'about:']);

function isSafeOAuthRedirectUrl(raw: string): boolean {
  try {
    const parsed = new URL(raw);
    const proto = parsed.protocol.toLowerCase();
    if (!/^[a-z][a-z0-9+.-]*:$/.test(proto) || BLOCKED_OAUTH_SCHEMES.has(proto)) {
      return false;
    }
    if (proto === 'http:') {
      const host = parsed.hostname.toLowerCase();
      return host === 'localhost' || host === '127.0.0.1' || host === '[::1]' || host === '::1';
    }
    return true;
  } catch {
    return false;
  }
}

export default function OAuthConsentPage() {
  const [params] = useSearchParams();
  const navigate = useNavigate();
  const pushToast = useToastStore((s) => s.push);

  const clientId = params.get('client_id') ?? '';
  const redirectUri = params.get('redirect_uri') ?? '';
  const state = params.get('state') ?? '';
  const codeChallenge = params.get('code_challenge') ?? '';
  const codeChallengeMethod = params.get('code_challenge_method') ?? 'S256';
  const resource = params.get('resource') ?? '';
  const scope = params.get('scope') ?? 'mcp';

  const contextQuery = useQuery({
    queryKey: ['oauth-consent', clientId, redirectUri],
    queryFn: () => oauthApi.consentContext(clientId, redirectUri),
    enabled: Boolean(clientId && redirectUri),
    retry: false,
  });

  const spacesQuery = useQuery({
    queryKey: ['spaces'],
    queryFn: () => spacesApi.list(false),
  });

  const activeSpaces = useMemo(
    () => (spacesQuery.data?.items ?? []).filter((s) => s.status !== 'trashed'),
    [spacesQuery.data?.items]
  );

  const [tokenName, setTokenName] = useState('');
  const [preset, setPreset] = useState<McpPresetId>('writer');
  const [globalSpaceAdmin, setGlobalSpaceAdmin] = useState(false);
  const [scopeMap, setScopeMap] = useState<Record<string, McpCapability[]>>({});
  const [tier] = useState<RateLimitTier>('standard');
  const [initialized, setInitialized] = useState(false);
  const [busy, setBusy] = useState(false);

  const client = contextQuery.data?.client ?? null;

  useEffect(() => {
    if (client && !tokenName) {
      setTokenName(client.client_name.slice(0, 64));
    }
  }, [client, tokenName]);

  useEffect(() => {
    if (initialized || activeSpaces.length === 0) return;
    const def = MCP_ROLE_PRESETS.find((p) => p.id === 'writer');
    if (def) {
      const next: Record<string, McpCapability[]> = {};
      for (const sp of activeSpaces) next[sp.id] = [...def.perSpace];
      setScopeMap(next);
      setGlobalSpaceAdmin(def.globalCaps.includes('space_admin'));
      setInitialized(true);
    }
  }, [activeSpaces, initialized]);

  const applyPreset = (presetId: Exclude<McpPresetId, 'custom'>) => {
    const def = MCP_ROLE_PRESETS.find((p) => p.id === presetId);
    if (!def) return;
    setPreset(presetId);
    setGlobalSpaceAdmin(def.globalCaps.includes('space_admin'));
    const next: Record<string, McpCapability[]> = {};
    for (const sp of activeSpaces) next[sp.id] = [...def.perSpace];
    setScopeMap(next);
  };

  const handleToggleSpaceCap = (spaceId: string, cap: McpCapability) => {
    setPreset('custom');
    setScopeMap((prev) => {
      const cur = prev[spaceId] ?? [];
      return { ...prev, [spaceId]: toggleCapability(cur, cap) };
    });
  };

  const handleDecision = async (approve: boolean) => {
    if (busy || !client) return;
    setBusy(true);
    try {
      const spaceScopes: SpaceScopeGrant[] = Object.entries(scopeMap)
        .filter(([, caps]) => caps.length > 0)
        .map(([space_id, capabilities]) => ({ space_id, capabilities }));
      if (approve && spaceScopes.length === 0 && !globalSpaceAdmin) {
        pushToast('请至少选择一个空间权限或开启创建空间权限', 'warn');
        setBusy(false);
        return;
      }
      const res = await oauthApi.decide({
        approve,
        client_id: clientId,
        redirect_uri: redirectUri,
        state,
        code_challenge: codeChallenge,
        code_challenge_method: codeChallengeMethod,
        resource,
        scope,
        token_name: (tokenName || client.client_name).trim().slice(0, 64),
        space_scopes: approve ? spaceScopes : [],
        global_capabilities: approve && globalSpaceAdmin ? ['space_admin'] : [],
        rate_limit_tier: tier,
      });
      if (!isSafeOAuthRedirectUrl(res.redirect_url)) {
        pushToast('回调地址协议不受支持，已中止跳转', 'danger');
        setBusy(false);
        return;
      }
      window.location.assign(res.redirect_url);
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '授权操作失败', 'danger');
      setBusy(false);
    }
  };

  if (!clientId || !redirectUri) {
    return (
      <main className="auth-shell">
        <div className="auth-card">
          <h1 className="auth-title">授权参数无效</h1>
          <p className="auth-sub">缺少 client_id 或 redirect_uri，请重新从 MCP 客户端发起连接。</p>
          <Button onClick={() => navigate('/')}>返回工作台</Button>
        </div>
      </main>
    );
  }

  if (contextQuery.isLoading) {
    return (
      <main className="auth-shell">
        <div style={{ color: 'var(--text-3-aa)', fontSize: '13px' }}>正在校验客户端请求…</div>
      </main>
    );
  }

  if (contextQuery.isError || !client) {
    return (
      <main className="auth-shell">
        <div className="auth-card">
          <h1 className="auth-title">无法完成授权</h1>
          <p className="auth-sub">客户端未注册或回调地址不匹配，请重新发起 OAuth 连接。</p>
          <Button onClick={() => navigate('/')}>返回工作台</Button>
        </div>
      </main>
    );
  }

  let redirectHost = redirectUri;
  try {
    const u = new URL(redirectUri);
    redirectHost = `${u.protocol}//${u.host}${u.pathname}`;
  } catch {
    // keep raw
  }

  return (
    <main className="auth-shell" style={{ overflowY: 'auto', alignItems: 'flex-start', paddingTop: '48px', paddingBottom: '48px' }}>
      <div className="auth-card wb-oauth-card">
        <div className="auth-brand">
          <span className="auth-brand-mark" aria-hidden="true">
            <ShieldCheck size={16} />
          </span>
          <div>
            <h1 className="auth-title">授权 MCP 客户端连接</h1>
            <p className="auth-sub">
              <strong>{client.client_name}</strong> 请求访问 Budde Workspace
            </p>
          </div>
        </div>

        <div className="wb-oauth-meta">
          <span>回调地址</span>
          <code className="wb-mono-chip">{redirectHost}</code>
        </div>

        <FormField label="在工作台显示的名称" htmlFor="oauth-token-name" hint="签发后可在「设置 → MCP 令牌与审计」中随时调整名称、头像或一键吊销">
          <Input
            id="oauth-token-name"
            value={tokenName}
            maxLength={64}
            onChange={(e) => setTokenName(e.target.value)}
          />
        </FormField>

        <div className="wb-mcp-subhead">
          <span>快速权限模板</span>
          <div style={{ display: 'flex', gap: '6px', flexWrap: 'wrap' }}>
            {MCP_ROLE_PRESETS.map((p) => (
              <Button
                key={p.id}
                size="sm"
                variant={preset === p.id ? 'selected' : 'secondary'}
                title={p.hint}
                onClick={() => applyPreset(p.id)}
              >
                {p.label}
              </Button>
            ))}
          </div>
        </div>

        <div className="wb-mcp-global-box">
          <div>
            <div className="wb-settings-row-title">允许创建新空间</div>
            <div className="wb-settings-row-hint">新建空间默认 L4 严格私密</div>
          </div>
          <Switch
            label="允许创建新空间"
            checked={globalSpaceAdmin}
            onChange={(next) => {
              setPreset('custom');
              setGlobalSpaceAdmin(next);
            }}
          />
        </div>

        <div className="wb-mcp-subhead">
          <span>
            空间权限（已授权{' '}
            {activeSpaces.filter((sp) => (scopeMap[sp.id]?.length ?? 0) > 0).length} / {activeSpaces.length} 个空间）
          </span>
        </div>

        <div className="wb-oauth-spaces">
          {activeSpaces.map((sp) => {
            const allCaps = MCP_CAPABILITY_GROUPS.flatMap((g) => g.items);
            const caps = scopeMap[sp.id] ?? [];
            const hasAll = allCaps.length > 0 && allCaps.every((c) => caps.includes(c.key));
            return (
              <div key={sp.id} className="wb-oauth-space-card">
                <div className="wb-oauth-space-head">
                  <span className="wb-oauth-space-title">
                    <ColorDot token={sp.icon.color_token} size={7} />
                    <span>{sp.name}</span>
                  </span>
                  <div className="wb-oauth-space-actions">
                    <span className="wb-badge tnum">
                      {caps.length > 0 ? `已选 ${caps.length} 项` : '未授权'}
                    </span>
                    <Button
                      size="sm"
                      variant="ghost"
                      onClick={() => {
                        setPreset('custom');
                        setScopeMap((prev) => ({
                          ...prev,
                          [sp.id]: hasAll ? [] : allCaps.map((c) => c.key),
                        }));
                      }}
                    >
                      {hasAll ? '清空' : '全选'}
                    </Button>
                  </div>
                </div>
                <div className="wb-oauth-space-pills">
                  {allCaps.map((cap) => {
                    const on = caps.includes(cap.key);
                    return (
                      <Button
                        key={cap.key}
                        size="sm"
                        variant={on ? 'selected' : 'secondary'}
                        onClick={() => handleToggleSpaceCap(sp.id, cap.key)}
                      >
                        {cap.label}
                      </Button>
                    );
                  })}
                </div>
              </div>
            );
          })}
        </div>

        <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '8px', paddingTop: '4px' }}>
          <Button disabled={busy} onClick={() => void handleDecision(false)}>
            拒绝
          </Button>
          <Button variant="primary" disabled={busy || !tokenName.trim()} onClick={() => void handleDecision(true)}>
            {busy ? '授权中…' : '同意授权并连接'}
          </Button>
        </div>
      </div>
    </main>
  );
}
