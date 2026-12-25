import { type FormEvent, useState } from 'react';
import { useNavigate } from 'react-router';
import { authApi } from '../../shared/api/endpoints';
import { ApiError } from '../../shared/api/client';

export function SetupPage({ onAuthenticated }: { onAuthenticated: () => void }) {
  const navigate = useNavigate();
  const [displayName, setDisplayName] = useState('Owner');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    setBusy(true);
    try {
      await authApi.setup({ email, display_name: displayName, password });
      onAuthenticated();
      navigate('/', { replace: true });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '初始化失败，请稍后重试');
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
            <h1 className="auth-title">初始化 Budde Workspace</h1>
            <p className="auth-sub">创建唯一所有者账号与默认私密 Personal 空间</p>
          </div>
        </div>
        {error ? <div role="alert" className="auth-error">{error}</div> : null}
        <label className="auth-field">
          <span className="auth-label">显示名称</span>
          <input className="budde-input" required value={displayName} onChange={(e) => setDisplayName(e.target.value)} />
        </label>
        <label className="auth-field">
          <span className="auth-label">邮箱</span>
          <input className="budde-input" type="email" required autoComplete="email" value={email} onChange={(e) => setEmail(e.target.value)} />
        </label>
        <label className="auth-field">
          <span className="auth-label">密码（至少 8 位）</span>
          <input className="budde-input" type="password" required minLength={8} autoComplete="new-password" value={password} onChange={(e) => setPassword(e.target.value)} />
        </label>
        <button type="submit" className="budde-btn is-primary is-block" disabled={busy}>
          {busy ? '创建中…' : '完成初始化'}
        </button>
      </form>
    </main>
  );
}
