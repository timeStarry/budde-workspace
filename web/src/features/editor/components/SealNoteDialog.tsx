import { type FormEvent, useId, useState } from 'react';
import { Eye, EyeOff, Lock, ShieldAlert } from 'lucide-react';
import { nodesApi } from '../../../shared/api/endpoints';
import type { NodeDetail } from '../../../shared/api/types';
import { Button } from '../../../shared/ui/Button';
import { Dialog } from '../../../shared/ui/Dialog';
import { Input } from '../../../shared/ui/Field';
import { encryptSealedContent } from '../crypto/sealedCrypto';

export default function SealNoteDialog({
  open,
  onOpenChange,
  node,
  title,
  content,
  currentRevision,
  onSealed,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  node: NodeDetail;
  title: string;
  content: string;
  currentRevision: number;
  onSealed: (updated: NodeDetail, passphrase: string) => void;
}) {
  const passId = useId();
  const confirmId = useId();
  const hintId = useId();

  const [passphrase, setPassphrase] = useState('');
  const [confirmPass, setConfirmPass] = useState('');
  const [hint, setHint] = useState('');
  const [showPass, setShowPass] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    if (passphrase.length < 4) {
      setError('口令至少需要 4 位字符（建议 12 位以上并存入密码管理器）');
      return;
    }
    if (passphrase !== confirmPass) {
      setError('两次输入的口令不一致');
      return;
    }
    setBusy(true);
    try {
      const payload = await encryptSealedContent(
        content,
        passphrase,
        {
          spaceId: node.space_id,
          nodeId: node.id,
          sealedRev: currentRevision + 1,
        },
        { hint }
      );
      const updated = await nodesApi.seal(node.id, {
        expected_revision: currentRevision,
        title: title.trim() || node.title,
        encrypted_payload: payload,
      });
      const passCopy = passphrase;
      setPassphrase('');
      setConfirmPass('');
      setHint('');
      onSealed(updated, passCopy);
      onOpenChange(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加密失败');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange} title="端到端加密此文档（Sealed Note）">
      <form onSubmit={(e) => void handleSubmit(e)} style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
        <div className="wb-banner is-warn" role="note">
          <ShieldAlert size={15} style={{ flexShrink: 0 }} />
          <span>
            正文将在浏览器本地以 PBKDF2-SHA256 (600,000 次) + AES-256-GCM 加密后上传。
            <strong>遗失口令将永久无法找回正文</strong>；加密后将自动清除服务端历史明文版本、撤销公开分享并禁止 MCP Agent 读取。
          </span>
        </div>

        {error ? (
          <div className="wb-banner is-danger" role="alert" aria-live="assertive">
            <span>{error}</span>
          </div>
        ) : null}

        <div style={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
          <label htmlFor={passId} style={{ fontSize: '12px', fontWeight: 500, color: 'var(--text-2)' }}>
            加密口令 *
          </label>
          <div style={{ display: 'flex', alignItems: 'center', gap: '6px' }}>
            <Input
              id={passId}
              name="new_seal_passphrase"
              type={showPass ? 'text' : 'password'}
              autoComplete="new-password"
              required
              minLength={4}
              placeholder="输入强口令（建议保存在密码管理器）"
              value={passphrase}
              onChange={(e) => setPassphrase(e.target.value)}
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

        <div style={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
          <label htmlFor={confirmId} style={{ fontSize: '12px', fontWeight: 500, color: 'var(--text-2)' }}>
            确认加密口令 *
          </label>
          <Input
            id={confirmId}
            name="confirm_seal_passphrase"
            type={showPass ? 'text' : 'password'}
            autoComplete="new-password"
            required
            minLength={4}
            placeholder="再次输入口令确认"
            value={confirmPass}
            onChange={(e) => setConfirmPass(e.target.value)}
          />
        </div>

        <div style={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
          <label htmlFor={hintId} style={{ fontSize: '12px', fontWeight: 500, color: 'var(--text-2)' }}>
            口令提示（可选，非敏感）
          </label>
          <Input
            id={hintId}
            name="seal_hint"
            maxLength={120}
            placeholder="例如：密码管理器中的条目标题（切勿包含口令本身）"
            value={hint}
            onChange={(e) => setHint(e.target.value)}
          />
        </div>

        <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '8px', marginTop: '4px' }}>
          <Button type="button" size="sm" onClick={() => onOpenChange(false)}>
            取消
          </Button>
          <Button type="submit" variant="primary" size="sm" disabled={busy}>
            <Lock size={12} /> {busy ? '本地加密并保存…' : '确认端到端加密'}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
