import { type FormEvent, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Lock, Plus } from 'lucide-react';
import { secretsApi } from '../../../shared/api/endpoints';
import { Button } from '../../../shared/ui/Button';
import { Dialog } from '../../../shared/ui/Dialog';
import { Input } from '../../../shared/ui/Field';
import { useToastStore } from '../../../shared/ui/Toast';

export default function InsertSecretHandleDialog({
  open,
  onOpenChange,
  spaceId,
  onInsert,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  spaceId: string;
  onInsert: (slug: string) => void;
}) {
  const queryClient = useQueryClient();
  const pushToast = useToastStore((s) => s.push);
  const [creating, setCreating] = useState(false);
  const [slug, setSlug] = useState('');
  const [label, setLabel] = useState('');
  const [value, setValue] = useState('');
  const [busy, setBusy] = useState(false);

  const secretsQuery = useQuery({
    queryKey: ['space-secrets', spaceId],
    queryFn: () => secretsApi.list(spaceId),
    enabled: open && Boolean(spaceId),
  });

  const handleQuickCreate = async (e: FormEvent) => {
    e.preventDefault();
    const cleanSlug = slug.trim().toLowerCase();
    if (!/^[a-z0-9][a-z0-9._-]{0,94}[a-z0-9]$/.test(cleanSlug)) {
      pushToast('标识须为 2–96 位小写字母、数字、点、下划线或连字符', 'warn');
      return;
    }
    if (!value) {
      pushToast('请输入密文值', 'warn');
      return;
    }
    setBusy(true);
    try {
      await secretsApi.create(spaceId, {
        slug: cleanSlug,
        label: label.trim() || cleanSlug,
        secret_kind: 'api_key',
        value,
        agent_policy: {
          allow_agent_use: false,
          allowed_hosts: [],
          allowed_slots: ['header'],
          require_approval: false,
        },
      });
      await queryClient.invalidateQueries({ queryKey: ['space-secrets', spaceId] });
      onInsert(cleanSlug);
      setSlug('');
      setLabel('');
      setValue('');
      setCreating(false);
      onOpenChange(false);
      pushToast(`已创建并插入 {{secret:${cleanSlug}}}`, 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '创建密文失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const items = secretsQuery.data?.items ?? [];

  return (
    <Dialog open={open} onOpenChange={onOpenChange} title="插入密文凭据引用">
      <div style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
        <p style={{ margin: 0, fontSize: '12px', color: 'var(--text-3-aa)' }}>
          文档正文仅保存安全引用句柄 <code className="wb-mono-chip">{'{{secret:slug}}'}</code>，不保存任何明文。
        </p>

        {!creating ? (
          <>
            {secretsQuery.isLoading ? (
              <div style={{ padding: '16px', textAlign: 'center', fontSize: '12.5px', color: 'var(--text-3-aa)' }}>
                加载空间凭据…
              </div>
            ) : items.length === 0 ? (
              <div style={{ padding: '16px', textAlign: 'center', fontSize: '12.5px', color: 'var(--text-3-aa)' }}>
                当前空间暂无密文凭据，可下方快速新建并插入。
              </div>
            ) : (
              <div style={{ display: 'flex', flexDirection: 'column', gap: '6px', maxHeight: '280px', overflowY: 'auto' }}>
                {items.map((item) => (
                  <button
                    key={item.id}
                    type="button"
                    className="wb-card"
                    style={{
                      flexDirection: 'row',
                      alignItems: 'center',
                      justifyContent: 'space-between',
                      cursor: 'pointer',
                      textAlign: 'left',
                    }}
                    onClick={() => {
                      onInsert(item.slug);
                      onOpenChange(false);
                    }}
                  >
                    <span style={{ display: 'inline-flex', alignItems: 'center', gap: '8px', minWidth: 0 }}>
                      <Lock size={13} style={{ color: 'var(--accent-text)', flexShrink: 0 }} />
                      <strong style={{ fontSize: '13px' }}>{item.label}</strong>
                      <code className="wb-mono-chip">{item.handle}</code>
                    </span>
                    <span style={{ fontSize: '11.5px', color: 'var(--text-3-aa)' }}>
                      {item.agent_policy.allow_agent_use ? 'Agent 可代调用' : '仅本人'}
                    </span>
                  </button>
                ))}
              </div>
            )}

            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <Button type="button" size="sm" onClick={() => setCreating(true)}>
                <Plus size={12} /> 快速新建密文
              </Button>
              <Button type="button" size="sm" onClick={() => onOpenChange(false)}>
                关闭
              </Button>
            </div>
          </>
        ) : (
          <form onSubmit={(e) => void handleQuickCreate(e)} style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
            <div style={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
              <label htmlFor="wb-quick-sec-slug" style={{ fontSize: '12px', color: 'var(--text-2)' }}>
                引用标识（slug） *
              </label>
              <Input
                id="wb-quick-sec-slug"
                value={slug}
                placeholder="例如 openai-api-key"
                autoCorrect="off"
                autoCapitalize="none"
                spellCheck={false}
                required
                onChange={(e) => setSlug(e.target.value)}
              />
            </div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
              <label htmlFor="wb-quick-sec-label" style={{ fontSize: '12px', color: 'var(--text-2)' }}>
                显示名称
              </label>
              <Input
                id="wb-quick-sec-label"
                value={label}
                placeholder="例如 OpenAI Key"
                onChange={(e) => setLabel(e.target.value)}
              />
            </div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
              <label htmlFor="wb-quick-sec-val" style={{ fontSize: '12px', color: 'var(--text-2)' }}>
                密文值 *
              </label>
              <Input
                id="wb-quick-sec-val"
                type="password"
                autoComplete="new-password"
                value={value}
                placeholder="粘贴凭据明文（服务端信封加密存储）"
                required
                onChange={(e) => setValue(e.target.value)}
              />
            </div>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '8px' }}>
              <Button type="button" size="sm" onClick={() => setCreating(false)}>
                返回列表
              </Button>
              <Button type="submit" variant="primary" size="sm" disabled={busy}>
                {busy ? '加密保存中…' : '创建并插入'}
              </Button>
            </div>
          </form>
        )}
      </div>
    </Dialog>
  );
}
