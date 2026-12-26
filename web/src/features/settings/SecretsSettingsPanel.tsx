import { type FormEvent, useEffect, useId, useMemo, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Copy, Eye, EyeOff, KeyRound, Lock, Pencil, Plus, ShieldCheck, Trash2 } from 'lucide-react';
import { secretsApi } from '../../shared/api/endpoints';
import type { SecretKind, SecretSlot, SecretSummaryDTO, SpaceSummary } from '../../shared/api/types';
import { Button } from '../../shared/ui/Button';
import { Input } from '../../shared/ui/Field';
import { Select } from '../../shared/ui/Select';
import { Switch } from '../../shared/ui/Primitives';
import { useToastStore } from '../../shared/ui/Toast';
import { copyToClipboard } from '../../shared/utils/copyText';

const SECRET_KIND_OPTIONS: Array<{ value: SecretKind; label: string; description: string }> = [
  { value: 'api_key', label: 'API Key', description: '通用接口密钥或访问令牌' },
  { value: 'bearer_token', label: 'Bearer Token', description: 'Authorization Bearer 认证令牌' },
  { value: 'password', label: '口令 / 密码', description: '账号密码或数据库口令' },
  { value: 'ssh_key', label: 'SSH / 私钥', description: '服务器私钥或证书材料' },
  { value: 'env_pair', label: '环境变量', description: '部署配置敏感环境变量' },
  { value: 'custom', label: '自定义密文', description: '其他受控敏感信息' },
];

const KIND_LABELS: Record<SecretKind, string> = {
  api_key: 'API Key',
  bearer_token: 'Bearer Token',
  password: '密码',
  ssh_key: '私钥',
  env_pair: '环境变量',
  custom: '自定义',
};

function parseHostsInput(raw: string): string[] {
  return raw
    .split(/[\s,;]+/)
    .map((s) => s.trim().toLowerCase())
    .filter(Boolean);
}

export function SecretsSettingsPanel({
  spaces,
  initialSpaceId,
}: {
  spaces: SpaceSummary[];
  initialSpaceId?: string | null;
}) {
  const queryClient = useQueryClient();
  const pushToast = useToastStore((s) => s.push);
  const formTitleId = useId();

  const activeSpaces = useMemo(() => spaces.filter((s) => s.status !== 'trashed'), [spaces]);
  const [spaceId, setSpaceId] = useState<string>(
    () =>
      (initialSpaceId && activeSpaces.some((s) => s.id === initialSpaceId) ? initialSpaceId : activeSpaces[0]?.id) ?? ''
  );

  useEffect(() => {
    if (!spaceId && activeSpaces[0]) {
      setSpaceId(activeSpaces[0].id);
    }
  }, [activeSpaces, spaceId]);

  const secretsQuery = useQuery({
    queryKey: ['space-secrets', spaceId],
    queryFn: () => secretsApi.list(spaceId),
    enabled: Boolean(spaceId),
  });

  const [editorOpen, setEditorOpen] = useState(false);
  const [editing, setEditing] = useState<SecretSummaryDTO | null>(null);
  const [slug, setSlug] = useState('');
  const [label, setLabel] = useState('');
  const [kind, setKind] = useState<SecretKind>('api_key');
  const [value, setValue] = useState('');
  const [showValueInput, setShowValueInput] = useState(false);
  const [allowAgentUse, setAllowAgentUse] = useState(false);
  const [hostsDraft, setHostsDraft] = useState('');
  const [slotHeader, setSlotHeader] = useState(true);
  const [slotBodyJson, setSlotBodyJson] = useState(false);
  const [requireApproval, setRequireApproval] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const [revealedMap, setRevealedMap] = useState<Record<string, string>>({});

  useEffect(() => {
    if (Object.keys(revealedMap).length === 0) return;
    const timer = window.setTimeout(() => setRevealedMap({}), 15_000);
    return () => window.clearTimeout(timer);
  }, [revealedMap]);

  const resetForm = () => {
    setEditing(null);
    setSlug('');
    setLabel('');
    setKind('api_key');
    setValue('');
    setShowValueInput(false);
    setAllowAgentUse(false);
    setHostsDraft('');
    setSlotHeader(true);
    setSlotBodyJson(false);
    setRequireApproval(false);
    setFormError(null);
  };

  const openCreate = () => {
    resetForm();
    setEditorOpen(true);
  };

  const openEdit = (item: SecretSummaryDTO) => {
    setEditing(item);
    setSlug(item.slug);
    setLabel(item.label);
    setKind(item.secret_kind);
    setValue('');
    setShowValueInput(false);
    setAllowAgentUse(item.agent_policy.allow_agent_use);
    setHostsDraft((item.agent_policy.allowed_hosts ?? []).join(', '));
    const slots = item.agent_policy.allowed_slots ?? ['header'];
    setSlotHeader(slots.includes('header'));
    setSlotBodyJson(slots.includes('body_json'));
    setRequireApproval(Boolean(item.agent_policy.require_approval));
    setFormError(null);
    setEditorOpen(true);
  };

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setFormError(null);
    if (!spaceId) return;

    const cleanSlug = slug.trim().toLowerCase();
    const cleanLabel = label.trim() || cleanSlug;
    const allowedHosts = parseHostsInput(hostsDraft);
    const allowedSlots: SecretSlot[] = [];
    if (slotHeader) allowedSlots.push('header');
    if (slotBodyJson) allowedSlots.push('body_json');

    if (!editing && !/^[a-z0-9][a-z0-9._-]{0,94}[a-z0-9]$/.test(cleanSlug)) {
      setFormError('标识（slug）须为 2–96 位小写字母、数字、点、下划线或连字符');
      return;
    }
    if (!editing && !value) {
      setFormError('请输入密文明文值');
      return;
    }
    if (allowAgentUse && allowedHosts.length === 0) {
      setFormError('开启 Agent 零明文代调用时，必须填写至少一个明确的白名单域名（禁止通配符 *）');
      return;
    }
    if (allowAgentUse && allowedSlots.length === 0) {
      setFormError('请至少选择一个允许注入位置（HTTP Header 或 JSON Body）');
      return;
    }

    setBusy(true);
    try {
      const policy = {
        allow_agent_use: allowAgentUse,
        allowed_hosts: allowedHosts,
        allowed_slots: allowedSlots.length > 0 ? allowedSlots : (['header'] as SecretSlot[]),
        require_approval: requireApproval,
      };
      if (editing) {
        await secretsApi.update(editing.id, {
          label: cleanLabel,
          secret_kind: kind,
          value: value ? value : undefined,
          agent_policy: policy,
        });
        pushToast(`已更新凭据 ${editing.slug}`, 'ok');
      } else {
        await secretsApi.create(spaceId, {
          slug: cleanSlug,
          label: cleanLabel,
          secret_kind: kind,
          value,
          agent_policy: policy,
        });
        pushToast(`已创建凭据 {{secret:${cleanSlug}}}`, 'ok');
      }
      await queryClient.invalidateQueries({ queryKey: ['space-secrets', spaceId] });
      setEditorOpen(false);
      resetForm();
    } catch (err) {
      setFormError(err instanceof Error ? err.message : '保存凭据失败');
    } finally {
      setBusy(false);
    }
  };

  const handleCopyHandle = async (handle: string) => {
    const ok = await copyToClipboard(handle);
    pushToast(ok ? `已复制引用句柄 ${handle}` : '复制失败', ok ? 'ok' : 'danger');
  };

  const handleRevealAndCopy = async (item: SecretSummaryDTO, copyOnly: boolean) => {
    try {
      const res = await secretsApi.reveal(item.id);
      if (copyOnly) {
        const ok = await copyToClipboard(res.value);
        pushToast(ok ? `已复制 ${item.slug} 明文（已写入安全审计）` : '复制失败', ok ? 'ok' : 'danger');
      } else {
        setRevealedMap((prev) => ({ ...prev, [item.id]: res.value }));
        pushToast('明文将在 15 秒后自动隐藏（已记录安全审计）', 'warn');
      }
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '解密失败', 'danger');
    }
  };

  const handleDelete = async (item: SecretSummaryDTO) => {
    if (!window.confirm(`确认永久删除凭据 "${item.label}" (${item.handle})？文档中的引用将失效。`)) return;
    try {
      await secretsApi.remove(item.id);
      await queryClient.invalidateQueries({ queryKey: ['space-secrets', spaceId] });
      pushToast(`已删除凭据 ${item.slug}`, 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '删除失败', 'danger');
    }
  };

  const items = secretsQuery.data?.items ?? [];

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: '16px' }}>
      <div className="wb-card" style={{ gap: '10px' }}>
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '12px', flexWrap: 'wrap' }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: '8px', flexWrap: 'wrap' }}>
            <span style={{ fontSize: '12.5px', fontWeight: 500, color: 'var(--text-2)' }}>所属空间</span>
            <Select
              ariaLabel="选择凭据所属空间"
              value={spaceId}
              onValueChange={(v) => {
                setSpaceId(v);
                setEditorOpen(false);
                setRevealedMap({});
              }}
              options={activeSpaces.map((sp) => ({
                value: sp.id,
                label: sp.name,
                description: sp.slug,
              }))}
            />
          </div>
          <Button variant="primary" size="sm" onClick={openCreate} disabled={!spaceId}>
            <Plus size={13} /> 新增密文凭据
          </Button>
        </div>
        <p style={{ margin: 0, fontSize: '12px', color: 'var(--text-3-aa)', lineHeight: 1.55 }}>
          凭据使用信封加密（AES-256-GCM + AAD）落盘。在文档中仅插入句柄 <code className="wb-mono-chip">{'{{secret:slug}}'}</code>，
          MCP Agent 获得空间的 <strong>密文代调用（secret_use）</strong> 权限后，可通过零明文代理在白名单域名上调用 API，且响应中的凭据特征会自动脱敏。
        </p>
      </div>

      {editorOpen ? (
        <form
          className="wb-card"
          aria-labelledby={formTitleId}
          onSubmit={(e) => void handleSubmit(e)}
          style={{ gap: '12px', borderColor: 'var(--accent-soft-border)' }}
        >
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
            <h4 id={formTitleId} style={{ margin: 0, fontSize: '13.5px', fontWeight: 600 }}>
              {editing ? `编辑凭据：${editing.slug}` : '新建空间密文凭据'}
            </h4>
            <Button type="button" variant="ghost" size="sm" onClick={() => { setEditorOpen(false); resetForm(); }}>
              取消
            </Button>
          </div>

          {formError ? (
            <div className="wb-banner is-danger" role="alert" aria-live="assertive">
              <span>{formError}</span>
            </div>
          ) : null}

          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(200px, 1fr))', gap: '10px' }}>
            <div style={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
              <label htmlFor="wb-sec-slug" style={{ fontSize: '12px', fontWeight: 500, color: 'var(--text-2)' }}>
                引用标识（slug）{editing ? '' : ' *'}
              </label>
              <Input
                id="wb-sec-slug"
                name="slug"
                value={slug}
                disabled={Boolean(editing)}
                placeholder="例如 cf-api-token"
                autoCorrect="off"
                autoCapitalize="none"
                spellCheck={false}
                required={!editing}
                onChange={(e) => setSlug(e.target.value)}
              />
            </div>

            <div style={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
              <label htmlFor="wb-sec-label" style={{ fontSize: '12px', fontWeight: 500, color: 'var(--text-2)' }}>
                显示名称
              </label>
              <Input
                id="wb-sec-label"
                name="label"
                value={label}
                placeholder="例如 Cloudflare DNS Token"
                onChange={(e) => setLabel(e.target.value)}
              />
            </div>

            <div style={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
              <span style={{ fontSize: '12px', fontWeight: 500, color: 'var(--text-2)' }}>凭据类型</span>
              <Select
                ariaLabel="凭据类型"
                value={kind}
                onValueChange={(v) => setKind(v as SecretKind)}
                options={SECRET_KIND_OPTIONS}
              />
            </div>
          </div>

          <div style={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
            <label htmlFor="wb-sec-val" style={{ fontSize: '12px', fontWeight: 500, color: 'var(--text-2)' }}>
              {editing ? '新密文值（留空则保持原加密值不变）' : '密文值 *'}
            </label>
            <div style={{ display: 'flex', alignItems: 'center', gap: '6px' }}>
              <Input
                id="wb-sec-val"
                name="secret_value"
                type={showValueInput ? 'text' : 'password'}
                autoComplete="new-password"
                autoCorrect="off"
                autoCapitalize="none"
                spellCheck={false}
                required={!editing}
                placeholder={editing ? '留空表示不修改现有密文' : '粘贴 API Token / 密钥'}
                value={value}
                onChange={(e) => setValue(e.target.value)}
                style={{ flex: 1, fontFamily: 'var(--font-mono)' }}
              />
              <Button
                type="button"
                size="sm"
                aria-pressed={showValueInput}
                aria-label={showValueInput ? '隐藏明文' : '显示明文'}
                onClick={() => setShowValueInput((v) => !v)}
              >
                {showValueInput ? <EyeOff size={13} /> : <Eye size={13} />}
              </Button>
            </div>
          </div>

          <fieldset
            style={{
              margin: 0,
              padding: '10px 12px',
              border: '1px solid var(--border)',
              borderRadius: 'var(--r-md)',
              display: 'flex',
              flexDirection: 'column',
              gap: '10px',
            }}
          >
            <legend style={{ fontSize: '12px', fontWeight: 600, color: 'var(--text-2)', padding: '0 4px' }}>
              Agent 零明文代调用策略
            </legend>
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '12px' }}>
              <div>
                <div style={{ fontSize: '12.5px', fontWeight: 500, color: 'var(--text-1)' }}>
                  允许已授权 MCP Agent 经服务端代理代调用
                </div>
                <div style={{ fontSize: '11.5px', color: 'var(--text-3-aa)' }}>
                  仅当 MCP Token 同时拥有本空间 <code>secret_use</code> 权限时才可触发
                </div>
              </div>
              <Switch label="允许 Agent 代调用" checked={allowAgentUse} onChange={setAllowAgentUse} />
            </div>

            {allowAgentUse ? (
              <>
                <div style={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
                  <label htmlFor="wb-sec-hosts" style={{ fontSize: '12px', fontWeight: 500, color: 'var(--text-2)' }}>
                    允许的目标域名白名单（逗号或空格分隔） *
                  </label>
                  <Input
                    id="wb-sec-hosts"
                    name="allowed_hosts"
                    value={hostsDraft}
                    autoCorrect="off"
                    autoCapitalize="none"
                    spellCheck={false}
                    placeholder="api.cloudflare.com, *.github.com"
                    onChange={(e) => setHostsDraft(e.target.value)}
                  />
                  <span style={{ fontSize: '11.5px', color: 'var(--text-3-aa)' }}>
                    支持精确域名或前缀通配（如 <code>*.example.com</code>），严禁裸 <code>*</code>；禁止将凭据放入 URL 查询参数。
                  </span>
                </div>

                <div style={{ display: 'flex', alignItems: 'center', gap: '16px', flexWrap: 'wrap' }}>
                  <span style={{ fontSize: '12px', fontWeight: 500, color: 'var(--text-2)' }}>允许注入位置：</span>
                  <label style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', fontSize: '12.5px', cursor: 'pointer' }}>
                    <input
                      type="checkbox"
                      checked={slotHeader}
                      onChange={(e) => setSlotHeader(e.target.checked)}
                    />
                    <span>HTTP Header（推荐）</span>
                  </label>
                  <label style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', fontSize: '12.5px', cursor: 'pointer' }}>
                    <input
                      type="checkbox"
                      checked={slotBodyJson}
                      onChange={(e) => setSlotBodyJson(e.target.checked)}
                    />
                    <span>JSON Body</span>
                  </label>
                </div>

                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '12px' }}>
                  <div>
                    <div style={{ fontSize: '12.5px', fontWeight: 500, color: 'var(--text-1)' }}>
                      高危拦截（暂停自动放行）
                    </div>
                    <div style={{ fontSize: '11.5px', color: 'var(--text-3-aa)' }}>
                      开启后 Agent 调用将返回需人工审批拦截，防止高权限密钥被自动触发
                    </div>
                  </div>
                  <Switch label="高危拦截" checked={requireApproval} onChange={setRequireApproval} />
                </div>
              </>
            ) : null}
          </fieldset>

          <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '8px' }}>
            <Button type="button" size="sm" onClick={() => { setEditorOpen(false); resetForm(); }}>
              取消
            </Button>
            <Button type="submit" variant="primary" size="sm" disabled={busy}>
              {busy ? '保存中…' : editing ? '保存修改' : '加密保存凭据'}
            </Button>
          </div>
        </form>
      ) : null}

      {secretsQuery.isLoading ? (
        <div className="wb-empty-state">加载空间凭据…</div>
      ) : items.length === 0 ? (
        <div className="wb-card wb-empty-state">
          <KeyRound size={22} aria-hidden="true" />
          <div>当前空间尚未配置密文凭据</div>
          <div style={{ fontSize: '12px', color: 'var(--text-3-aa)' }}>
            点击上方「新增密文凭据」创建受控凭据，并在文档中通过 <code>/secret</code> 插入引用胶囊
          </div>
        </div>
      ) : (
        <div style={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
          {items.map((item) => {
            const revealedVal = revealedMap[item.id];
            return (
              <div key={item.id} className="wb-card" style={{ gap: '8px' }}>
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '10px', flexWrap: 'wrap' }}>
                  <div style={{ display: 'flex', alignItems: 'center', gap: '8px', flexWrap: 'wrap', minWidth: 0 }}>
                    <Lock size={14} style={{ color: 'var(--accent-text)', flexShrink: 0 }} aria-hidden="true" />
                    <strong style={{ fontSize: '13.5px', color: 'var(--text-1)' }}>{item.label}</strong>
                    <code className="wb-mono-chip">{item.handle}</code>
                    <span className="wb-badge">{KIND_LABELS[item.secret_kind] ?? item.secret_kind}</span>
                    {item.agent_policy.allow_agent_use ? (
                      <span
                        className="wb-badge"
                        style={{
                          background: item.agent_policy.require_approval ? 'var(--warn-bg)' : 'var(--ok-bg)',
                          color: item.agent_policy.require_approval ? 'var(--warn-text)' : 'var(--ok-text)',
                          borderColor: item.agent_policy.require_approval ? 'var(--warn-border)' : 'var(--ok-border)',
                        }}
                      >
                        <ShieldCheck size={11} style={{ marginRight: '3px' }} />
                        {item.agent_policy.require_approval
                          ? '需人工放行'
                          : `Agent 代调用 (${item.agent_policy.allowed_hosts.length} 域名)`}
                      </span>
                    ) : (
                      <span className="wb-badge">仅本人可见</span>
                    )}
                  </div>

                  <div style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', flexWrap: 'wrap' }}>
                    <Button type="button" size="sm" onClick={() => void handleCopyHandle(item.handle)}>
                      <Copy size={12} /> 复制句柄
                    </Button>
                    <Button type="button" size="sm" onClick={() => void handleRevealAndCopy(item, true)}>
                      <KeyRound size={12} /> 复制明文
                    </Button>
                    <Button
                      type="button"
                      size="sm"
                      onClick={() => {
                        if (revealedVal !== undefined) {
                          setRevealedMap((prev) => {
                            const next = { ...prev };
                            delete next[item.id];
                            return next;
                          });
                        } else {
                          void handleRevealAndCopy(item, false);
                        }
                      }}
                    >
                      {revealedVal !== undefined ? <EyeOff size={12} /> : <Eye size={12} />}
                      {revealedVal !== undefined ? '隐藏' : '查看'}
                    </Button>
                    <Button type="button" size="sm" onClick={() => openEdit(item)}>
                      <Pencil size={12} /> 编辑
                    </Button>
                    <Button type="button" variant="danger" size="sm" onClick={() => void handleDelete(item)}>
                      <Trash2 size={12} />
                    </Button>
                  </div>
                </div>

                {item.agent_policy.allow_agent_use ? (
                  <div style={{ fontSize: '11.5px', color: 'var(--text-3-aa)', display: 'flex', gap: '12px', flexWrap: 'wrap' }}>
                    <span>白名单域名：{item.agent_policy.allowed_hosts.join(', ')}</span>
                    <span>注入槽位：{item.agent_policy.allowed_slots.join(', ')}</span>
                    {item.last_used_at ? (
                      <span>最近代调用：{new Date(item.last_used_at).toLocaleString()}</span>
                    ) : null}
                  </div>
                ) : null}

                {revealedVal !== undefined ? (
                  <div className="wb-mcp-secret-box">
                    <code style={{ wordBreak: 'break-all' }}>{revealedVal}</code>
                    <Button
                      type="button"
                      size="sm"
                      onClick={() => {
                        void copyToClipboard(revealedVal).then((ok) =>
                          pushToast(ok ? '已复制明文' : '复制失败', ok ? 'ok' : 'danger')
                        );
                      }}
                    >
                      <Copy size={12} /> 复制
                    </Button>
                  </div>
                ) : null}
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
