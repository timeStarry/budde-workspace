import { type FormEvent, useState } from 'react';
import { useNavigate } from 'react-router';
import { authApi } from '../../shared/api/endpoints';
import { ApiError } from '../../shared/api/client';
import { Button } from '../../shared/ui/Button';
import { BuddeBrandMark } from '../../shared/ui/BuddeBrandMark';
import { FormField, Input } from '../../shared/ui/Field';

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
          <BuddeBrandMark size={38} />
          <div>
            <h1 className="auth-title">初始化 Budde Workspace</h1>
            <p className="auth-sub">创建唯一所有者账号与默认私密 Personal 空间</p>
          </div>
        </div>
        {error ? <div role="alert" className="auth-error">{error}</div> : null}
        <FormField label="显示名称" htmlFor="setup-display-name">
          <Input id="setup-display-name" required value={displayName} onChange={(e) => setDisplayName(e.target.value)} />
        </FormField>
        <FormField label="邮箱" htmlFor="setup-email">
          <Input id="setup-email" type="email" required autoComplete="email" value={email} onChange={(e) => setEmail(e.target.value)} />
        </FormField>
        <FormField label="密码（至少 8 位）" htmlFor="setup-password">
          <Input id="setup-password" type="password" required minLength={8} autoComplete="new-password" value={password} onChange={(e) => setPassword(e.target.value)} />
        </FormField>
        <Button type="submit" variant="primary" size="block" disabled={busy}>
          {busy ? '创建中…' : '完成初始化'}
        </Button>
      </form>
    </main>
  );
}
