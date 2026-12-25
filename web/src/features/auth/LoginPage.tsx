import { type FormEvent, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router';
import { authApi } from '../../shared/api/endpoints';
import { ApiError } from '../../shared/api/client';
import { sanitizeReturnTo } from '../../shared/utils/returnToGuard';

export function LoginPage({ onAuthenticated }: { onAuthenticated: () => void }) {
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    setBusy(true);
    try {
      await authApi.login({ email, password });
      onAuthenticated();
      const target = sanitizeReturnTo(params.get('returnTo'));
      navigate(target, { replace: true });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '登录失败，请检查账号和密码');
    } finally {
      setBusy(false);
    }
  };

  return (
    <main className="auth-shell">
      <form className="auth-card" onSubmit={handleSubmit}>
        <div className="auth-brand">
          <span className="auth-brand-mark" aria-hidden="true">B</span>
          <div>
            <h1 className="auth-title">登录 Budde Workspace</h1>
            <p className="auth-sub">单所有者文档工作台</p>
          </div>
        </div>
        {error ? <div role="alert" className="auth-error">{error}</div> : null}
        <label className="auth-field">
          <span className="auth-label">邮箱</span>
          <input className="budde-input" type="email" required autoComplete="email" value={email} onChange={(e) => setEmail(e.target.value)} />
        </label>
        <label className="auth-field">
          <span className="auth-label">密码</span>
          <input className="budde-input" type="password" required autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} />
        </label>
        <button type="submit" className="budde-btn is-primary is-block" disabled={busy}>
          {busy ? '登录中…' : '登录'}
        </button>
      </form>
    </main>
  );
}
