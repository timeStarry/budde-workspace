import { type FormEvent, useId, useState } from 'react';
import { Eye, EyeOff, Lock, ShieldAlert } from 'lucide-react';
import type { NodeDetail } from '../../../shared/api/types';
import { Button } from '../../../shared/ui/Button';
import { Input } from '../../../shared/ui/Field';
import { decryptSealedContent } from '../crypto/sealedCrypto';

export function SealedNoteGate({
  node,
  onUnlocked,
}: {
  node: NodeDetail;
  onUnlocked: (plaintext: string, passphrase: string) => void;
}) {
  const inputId = useId();
  const titleId = useId();
  const [passphrase, setPassphrase] = useState('');
  const [showPass, setShowPass] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const hint = node.encrypted_payload?.hint;

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (!node.encrypted_payload) {
      setError('密文信封数据缺失，无法解密');
      return;
    }
    if (!passphrase) {
      setError('请输入解锁口令');
      return;
    }
    setError(null);
    setBusy(true);
    try {
      const plaintext = await decryptSealedContent(node.encrypted_payload, passphrase, {
        spaceId: node.space_id,
        nodeId: node.id,
        currentRevision: node.current_revision,
      });
      const passCopy = passphrase;
      setPassphrase('');
      onUnlocked(plaintext, passCopy);
    } catch (err) {
      setError(err instanceof Error ? err.message : '解锁失败');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="wb-sealed-gate-wrap">
      <form
        className="wb-sealed-gate-card"
        aria-labelledby={titleId}
        onSubmit={(e) => void handleSubmit(e)}
      >
        <div className="wb-sealed-gate-icon" aria-hidden="true">
          <Lock size={22} />
        </div>
        <h2 id={titleId} className="wb-sealed-gate-title">
          {node.title}
        </h2>
        <p className="wb-sealed-gate-sub">
          此文档已启用端到端加密（PBKDF2-SHA256 + AES-256-GCM）。解密仅在浏览器本地内存中执行，服务端与 MCP Agent 永不可见明文。
        </p>

        {hint ? (
          <div className="wb-sealed-hint">
            <span>口令提示：</span>
            <strong>{hint}</strong>
          </div>
        ) : null}

        {error ? (
          <div className="wb-banner is-danger" role="alert" aria-live="assertive" style={{ width: '100%' }}>
            <ShieldAlert size={14} style={{ flexShrink: 0 }} />
            <span>{error}</span>
          </div>
        ) : null}

        <div style={{ width: '100%', display: 'flex', flexDirection: 'column', gap: '6px', textAlign: 'left' }}>
          <label htmlFor={inputId} style={{ fontSize: '12px', fontWeight: 500, color: 'var(--text-2)' }}>
            解锁口令
          </label>
          <div style={{ display: 'flex', alignItems: 'center', gap: '6px' }}>
            <Input
              id={inputId}
              name="sealed_passphrase"
              type={showPass ? 'text' : 'password'}
              autoComplete="current-password"
              autoFocus
              required
              placeholder="输入加密口令以在内存中解密…"
              value={passphrase}
              onChange={(e) => {
                setPassphrase(e.target.value);
                if (error) setError(null);
              }}
              style={{ flex: 1 }}
            />
            <Button
              type="button"
              size="sm"
              aria-pressed={showPass}
              aria-label={showPass ? '隐藏口令' : '显示口令'}
              onClick={() => setShowPass((v) => !v)}
            >
              {showPass ? <EyeOff size={14} /> : <Eye size={14} />}
            </Button>
          </div>
        </div>

        <Button
          type="submit"
          variant="primary"
          disabled={busy}
          style={{ width: '100%', justifyContent: 'center' }}
        >
          {busy ? '正在本地派生密钥并解密…' : '本地解密并打开'}
        </Button>

        <p style={{ margin: 0, fontSize: '11.5px', color: 'var(--text-3-aa)' }}>
          切换文档、关闭标签页或闲置 15 分钟后将自动清除内存明文并重新锁定。
        </p>
      </form>
    </div>
  );
}
