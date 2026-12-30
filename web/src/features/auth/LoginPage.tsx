import { type FormEvent, useEffect, useState } from 'react';
import { KeyRound } from 'lucide-react';
import { useLocation, useNavigate, useSearchParams } from 'react-router';
import { authApi } from '../../shared/api/endpoints';
import { ApiError } from '../../shared/api/client';
import type { AuthStatusResponse } from '../../shared/api/types';
import { Button } from '../../shared/ui/Button';
import { BuddeBrandMark } from '../../shared/ui/BuddeBrandMark';
import { FormField, Input } from '../../shared/ui/Field';
import { sanitizeReturnTo } from '../../shared/utils/returnToGuard';

const OIDC_ERROR_MESSAGES: Record<string, string> = {
  access_denied: '单点登录已取消或未被身份提供方授权',
  provider_unavailable: '无法连接单点登录服务，请稍后重试',
  invalid_state: '登录会话状态已过期或校验失败，请重新发起登录',
  missing_code: '单点登录回调缺少授权码，请重试',
  token_exchange_failed: '单点登录令牌交换失败，请重试',
  invalid_id_token: '身份令牌校验未通过，请联系管理员检查 OIDC 配置',
  identity_not_allowed: '当前单点登录账号无权访问此工作台',
  uninitialized: '工作台尚未完成首次初始化，请先创建所有者账号',
  idp_error: '身份提供方返回认证错误，请重试',
  session_failed: '创建工作台登录会话失败，请稍后重试',
};

export function formatOIDCError(code: string | null | undefined): string {
  const normalized = code?.trim() ?? '';
  if (!normalized) return '';
  return OIDC_ERROR_MESSAGES[normalized] ?? '单点登录验证失败，请重试';
}

function extractRouterFromPath(state: unknown): string | null {
  if (!state || typeof state !== 'object') return null;
  const from = (state as { from?: unknown }).from;
  if (typeof from === 'string') return from;
  if (from && typeof from === 'object') {
    const loc = from as { pathname?: unknown; search?: unknown; hash?: unknown };
    if (typeof loc.pathname === 'string') {
      const search = typeof loc.search === 'string' ? loc.search : '';
      const hash = typeof loc.hash === 'string' ? loc.hash : '';
      return `${loc.pathname}${search}${hash}`;
    }
  }
  return null;
}

export function resolveLoginReturnTo(params: URLSearchParams, locationState?: unknown): string {
  const candidate = params.get('return_to') ?? params.get('returnTo') ?? extractRouterFromPath(locationState);
  const sanitized = sanitizeReturnTo(candidate);
  if (
    sanitized === '/login' ||
    sanitized.startsWith('/login?') ||
    sanitized.startsWith('/login#') ||
    sanitized === '/setup' ||
    sanitized.startsWith('/setup?') ||
    sanitized.startsWith('/setup#')
  ) {
    return '/';
  }
  return sanitized;
}

export function buildOIDCStartHref(returnTo: string): string {
  const safe = sanitizeReturnTo(returnTo);
  if (safe === '/') {
    return '/api/v1/auth/oidc/start';
  }
  return `/api/v1/auth/oidc/start?return_to=${encodeURIComponent(safe)}`;
}

export interface LoginPageProps {
  onAuthenticated: () => void;
  authStatus?: AuthStatusResponse | null;
}

export function LoginPage({ onAuthenticated, authStatus }: LoginPageProps) {
  const navigate = useNavigate();
  const location = useLocation();
  const [params] = useSearchParams();
  const [fetchedStatus, setFetchedStatus] = useState<AuthStatusResponse | null>(null);
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [ssoBusy, setSsoBusy] = useState(false);

  useEffect(() => {
    if (authStatus != null) return;
    let cancelled = false;
    void authApi
      .status()
      .then((res) => {
        if (!cancelled) setFetchedStatus(res);
      })
      .catch(() => {
        // Keep safe default (password form visible) if status probe fails transiently.
      });
    return () => {
      cancelled = true;
    };
  }, [authStatus]);

  const effectiveStatus = authStatus ?? fetchedStatus;
  const oidcEnabled = Boolean(effectiveStatus?.oidc_enabled);
  const oidcDisplayName = effectiveStatus?.oidc_display_name?.trim() || 'Single Sign-On';
  const passwordLoginEnabled = !(oidcEnabled && effectiveStatus?.password_login_enabled === false);

  const returnTo = resolveLoginReturnTo(params, location.state);
  const oidcStartHref = buildOIDCStartHref(returnTo);
  const oidcError = formatOIDCError(params.get('oidc_error'));
  const visibleError = error || oidcError;

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    setBusy(true);
    try {
      await authApi.login({ email, password });
      onAuthenticated();
      navigate(returnTo, { replace: true });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '登录失败，请检查账号和密码');
    } finally {
      setBusy(false);
    }
  };

  return (
    <main className="auth-shell">
      <div className="auth-card">
        <div className="auth-brand">
          <BuddeBrandMark size={38} />
          <div>
            <h1 className="auth-title">登录 Budde Workspace</h1>
            <p className="auth-sub">单所有者文档工作台</p>
          </div>
        </div>

        {visibleError ? (
          <div role="alert" className="auth-error">
            {visibleError}
          </div>
        ) : null}

        {oidcEnabled ? (
          <a
            href={oidcStartHref}
            className="budde-btn is-primary is-block"
            aria-disabled={busy || ssoBusy ? 'true' : undefined}
            onClick={(e) => {
              if (busy || ssoBusy) {
                e.preventDefault();
                return;
              }
              setSsoBusy(true);
            }}
          >
            <KeyRound size={15} strokeWidth={1.65} aria-hidden="true" />
            <span>{ssoBusy ? `正在跳转至 ${oidcDisplayName}…` : `使用 ${oidcDisplayName} 登录`}</span>
          </a>
        ) : null}

        {oidcEnabled && passwordLoginEnabled ? (
          <div className="auth-divider" role="separator">
            <span>或使用密码登录</span>
          </div>
        ) : null}

        {passwordLoginEnabled ? (
          <form className="auth-form-stack" onSubmit={handleSubmit}>
            <FormField label="邮箱" htmlFor="login-email">
              <Input
                id="login-email"
                name="email"
                type="email"
                required
                spellCheck={false}
                autoComplete="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
              />
            </FormField>
            <FormField label="密码" htmlFor="login-password">
              <Input
                id="login-password"
                name="password"
                type="password"
                required
                enterKeyHint="done"
                autoComplete="current-password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
            </FormField>
            <Button
              type="submit"
              variant={oidcEnabled ? 'secondary' : 'primary'}
              size="block"
              disabled={busy || ssoBusy}
            >
              {busy ? '登录中…' : '登录'}
            </Button>
          </form>
        ) : null}
      </div>
    </main>
  );
}
