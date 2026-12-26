import { type ChangeEvent, type FormEvent, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { ChevronDown, ChevronRight, Copy, KeyRound, Lock, Pencil, Plus, RefreshCw, ShieldAlert, Sparkles, Trash2, Upload } from 'lucide-react';
import { mcpApi } from '../../shared/api/endpoints';
import type { AgentAvatarKind, McpCapability, McpGlobalCapability, MCPTokenSummary, RateLimitTier, SpaceScopeGrant, SpaceSummary } from '../../shared/api/types';
import { AgentAvatar } from '../../shared/ui/AgentAvatar';
import { ColorDot, Dropdown, Switch } from '../../shared/ui/Primitives';
import { Select } from '../../shared/ui/Select';
import { SegmentedTabs } from '../../shared/ui/Tabs';
import { useToastStore } from '../../shared/ui/Toast';
import { buildMcpClientSnippet, buildMcpConnectionPrompt, formatOutcomeLabel, MCP_TOOL_OPTIONS, resolveAgentDisplayName } from '../collab/collabUtils';
import {
  MCP_CAPABILITY_GROUPS,
  MCP_ROLE_PRESETS,
  summarizeCapGroups,
  toggleCapability,
  type McpPresetId,
} from './mcpPermissions';
import type { McpSubTab } from './types';

export function McpSettingsPanel({
  spaces,
  initialSubTab = 'tokens',
}: {
  spaces: SpaceSummary[];
  initialSubTab?: McpSubTab;
}) {
  const queryClient = useQueryClient();
  const pushToast = useToastStore((s) => s.push);

  const [tab, setTab] = useState<McpSubTab>(initialSubTab);
  const [creatorOpen, setCreatorOpen] = useState(false);
  const [name, setName] = useState('');
  const [tier, setTier] = useState<RateLimitTier>('standard');
  const [expiresDays, setExpiresDays] = useState('90');
  const [preset, setPreset] = useState<McpPresetId>('writer');
  const [globalSpaceAdmin, setGlobalSpaceAdmin] = useState(false);
  const [scopeMap, setScopeMap] = useState<Record<string, McpCapability[]>>({});
  const [expandedSpaceIds, setExpandedSpaceIds] = useState<Record<string, boolean>>({});
  const [revealedToken, setRevealedToken] = useState<{
    plaintext: string;
    name?: string;
    spaces?: string[];
  } | null>(null);
  const [toolFilter, setToolFilter] = useState('');
  const [busy, setBusy] = useState(false);

  // Inline Agent Profile editor state (one open at a time)
  const [editingTokenId, setEditingTokenId] = useState<string | null>(null);
  const [profName, setProfName] = useState('');
  const [profKind, setProfKind] = useState<AgentAvatarKind>('initials');
  const [profEmoji, setProfEmoji] = useState('');
  const [profColor, setProfColor] = useState('blue');
  const [profLocked, setProfLocked] = useState(false);

  const AGENT_COLORS = ['blue', 'teal', 'green', 'amber', 'orange', 'rose', 'purple', 'slate'] as const;

  const openProfileEditor = (tok: MCPTokenSummary) => {
    if (editingTokenId === tok.id) {
      setEditingTokenId(null);
      return;
    }
    const p = tok.agent_profile;
    setEditingTokenId(tok.id);
    setProfName(p?.display_name ?? '');
    setProfKind(p?.avatar_kind ?? 'initials');
    setProfEmoji(p?.avatar_emoji ?? '');
    setProfColor(p?.avatar_color_token ?? 'blue');
    setProfLocked(Boolean(p?.profile_locked));
  };

  const handleSaveProfile = async (tok: MCPTokenSummary) => {
    setBusy(true);
    try {
      const payload: {
        display_name: string;
        avatar_kind?: AgentAvatarKind;
        avatar_emoji?: string;
        avatar_color_token: string;
        profile_locked: boolean;
      } = {
        display_name: profName.trim(),
        avatar_color_token: profColor,
        profile_locked: profLocked,
      };
      if (profKind === 'emoji') {
        payload.avatar_kind = 'emoji';
        payload.avatar_emoji = profEmoji.trim();
      } else if (profKind === 'initials') {
        payload.avatar_kind = 'initials';
      } else if (tok.agent_profile?.avatar_url) {
        payload.avatar_kind = 'image';
      }
      await mcpApi.updateTokenProfile(tok.id, payload);
      await queryClient.invalidateQueries({ queryKey: ['mcp-tokens'] });
      await queryClient.invalidateQueries({ queryKey: ['agent-inbox'] });
      setEditingTokenId(null);
      pushToast('已更新 Agent 资料', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '更新资料失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleUploadAvatar = async (tok: MCPTokenSummary, e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = '';
    if (!file) return;
    if (file.size > 256 * 1024) {
      pushToast('头像文件不能超过 256 KiB', 'warn');
      return;
    }
    setBusy(true);
    try {
      await mcpApi.uploadTokenAvatar(tok.id, file);
      setProfKind('image');
      await queryClient.invalidateQueries({ queryKey: ['mcp-tokens'] });
      await queryClient.invalidateQueries({ queryKey: ['agent-inbox'] });
      pushToast('已上传 Agent 头像', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '上传头像失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleClearAvatar = async (tok: MCPTokenSummary) => {
    setBusy(true);
    try {
      await mcpApi.deleteTokenAvatar(tok.id);
      setProfKind('initials');
      setProfEmoji('');
      await queryClient.invalidateQueries({ queryKey: ['mcp-tokens'] });
      await queryClient.invalidateQueries({ queryKey: ['agent-inbox'] });
      pushToast('已恢复默认首字母头像', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '清除头像失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const tokensQuery = useQuery({
    queryKey: ['mcp-tokens'],
    queryFn: () => mcpApi.listTokens(),
    enabled: tab === 'tokens',
  });

  const auditQuery = useQuery({
    queryKey: ['mcp-audit-logs', toolFilter],
    queryFn: () => mcpApi.auditLogs({ toolName: toolFilter || undefined, limit: 100 }),
    enabled: tab === 'audit',
  });

  const activeSpaces = spaces.filter((s) => s.status !== 'trashed');
  const addedSpaceIds = Object.keys(scopeMap);
  const availableSpaces = activeSpaces.filter((s) => !addedSpaceIds.includes(s.id));

  const applyPresetToAllActive = (presetId: Exclude<McpPresetId, 'custom'>) => {
    const def = MCP_ROLE_PRESETS.find((p) => p.id === presetId);
    if (!def) return;
    setPreset(presetId);
    setGlobalSpaceAdmin(def.globalCaps.includes('space_admin'));
    const next: Record<string, McpCapability[]> = {};
    for (const sp of activeSpaces) {
      next[sp.id] = [...def.perSpace];
    }
    setScopeMap(next);
  };

  const addSpaceScope = (spaceId: string) => {
    const def = MCP_ROLE_PRESETS.find((p) => p.id === preset);
    const initialCaps: McpCapability[] = def ? [...def.perSpace] : ['read'];
    setScopeMap((prev) => ({ ...prev, [spaceId]: initialCaps }));
    setExpandedSpaceIds((prev) => ({ ...prev, [spaceId]: true }));
  };

  const removeSpaceScope = (spaceId: string) => {
    setScopeMap((prev) => {
      const next = { ...prev };
      delete next[spaceId];
      return next;
    });
  };

  const handleToggleCap = (spaceId: string, cap: McpCapability) => {
    setPreset('custom');
    setScopeMap((prev) => ({
      ...prev,
      [spaceId]: toggleCapability(prev[spaceId] ?? [], cap),
    }));
  };

  const handleCreate = async (e: FormEvent) => {
    e.preventDefault();
    if (!name.trim() || busy) return;
    const grants: SpaceScopeGrant[] = Object.entries(scopeMap)
      .filter(([, caps]) => caps.length > 0)
      .map(([space_id, capabilities]) => ({ space_id, capabilities }));
    const globalCaps: McpGlobalCapability[] = globalSpaceAdmin ? ['space_admin'] : [];
    if (grants.length === 0 && globalCaps.length === 0) {
      pushToast('请至少添加一个授权空间或开启全局空间创建权限', 'warn');
      return;
    }
    setBusy(true);
    try {
      const days = expiresDays.trim() ? Math.max(1, Number(expiresDays)) : null;
      const res = await mcpApi.createToken({
        name: name.trim(),
        space_scopes: grants,
        global_capabilities: globalCaps,
        rate_limit_tier: tier,
        expires_in_days: days,
      });
      const grantedNames = grants.map((g) => {
        const spName = spaces.find((s) => s.id === g.space_id)?.name ?? g.space_id;
        return `${spName}(${g.capabilities.join('/')})`;
      });
      setRevealedToken({ plaintext: res.plaintext_token, name: name.trim(), spaces: grantedNames });
      setName('');
      setScopeMap({});
      setExpandedSpaceIds({});
      setGlobalSpaceAdmin(false);
      setCreatorOpen(false);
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
      const matched = tokensQuery.data?.tokens.find((t) => t.id === tokenId);
      const grantedNames = matched?.space_scopes.map((g) => {
        const spName = spaces.find((s) => s.id === g.space_id)?.name ?? g.space_id;
        return `${spName}(${g.capabilities.join('/')})`;
      });
      setRevealedToken({ plaintext: res.plaintext_token, name: matched?.name, spaces: grantedNames });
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
  const showCreator = creatorOpen || (tokensQuery.isSuccess && tokens.length === 0);

  return (
    <div className="wb-settings-sections">
      <div className="wb-settings-toolbar">
        <SegmentedTabs
          ariaLabel="MCP 管理面板"
          value={tab}
          onValueChange={setTab}
          items={[
            { value: 'tokens', label: '访问令牌' },
            { value: 'audit', label: '审计日志' },
          ]}
        />
        {tab === 'tokens' && tokens.length > 0 ? (
          <button type="button" className="budde-btn is-primary is-compact" onClick={() => setCreatorOpen((v) => !v)}>
            <Plus size={12} /> {creatorOpen ? '收起表单' : '签发新令牌'}
          </button>
        ) : null}
      </div>

      {tab === 'tokens' ? (
        <div className="wb-settings-card" style={{ gap: '8px' }}>
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '10px', flexWrap: 'wrap' }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: '8px', flexWrap: 'wrap', minWidth: 0 }}>
              <span style={{ fontSize: '12.5px', fontWeight: 600, color: 'var(--text-1)' }}>MCP 接入端点</span>
              <code className="wb-mono-chip">{`${origin.replace(/\/+$/, '')}/mcp`}</code>
              <span className="wb-badge">Streamable HTTP · OAuth 2.1 / Bearer</span>
            </div>
            <div style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', flexWrap: 'wrap' }}>
              <button
                type="button"
                className="budde-btn is-compact"
                onClick={() => void copyText(`${origin.replace(/\/+$/, '')}/mcp`, '已复制 MCP 端点 URL')}
              >
                <Copy size={12} /> 复制端点
              </button>
              <button
                type="button"
                className="budde-btn is-primary is-compact"
                title="复制可直接发给 Antigravity / Claude Code / Codex / Cursor 的接入提示词"
                onClick={() => void copyText(buildMcpConnectionPrompt(origin), '已复制 MCP 连接 Prompt')}
              >
                <Sparkles size={12} /> 复制 MCP 连接 Prompt
              </button>
            </div>
          </div>
          <div style={{ fontSize: '11.5px', color: 'var(--text-3-aa)', lineHeight: 1.5 }}>
            支持 OAuth 2.1 免密授权或下方签发的空间限定 Bearer 令牌；复制连接 Prompt 直接发送给任意 AI 编程代理即可自动完成接入与连通验证。
          </div>
        </div>
      ) : null}

      {revealedToken ? (
        <div className="wb-card wb-banner is-warn" style={{ flexDirection: 'column', alignItems: 'stretch', borderRadius: 'var(--r-md)' }}>
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
            <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', fontWeight: 600 }}>
              <ShieldAlert size={14} /> 令牌仅展示一次，请立即保存
            </span>
            <button type="button" className="budde-btn is-compact" onClick={() => setRevealedToken(null)}>我已保存</button>
          </div>
          <div className="wb-mcp-secret-box">
            <code>{revealedToken.plaintext}</code>
            <button type="button" className="budde-btn is-compact" onClick={() => void copyText(revealedToken.plaintext, '已复制令牌')}>
              <Copy size={12} /> 复制
            </button>
          </div>
          <pre className="wb-diff-pre" style={{ maxHeight: '200px' }}>{buildMcpClientSnippet(origin, revealedToken.plaintext)}</pre>
          <div style={{ display: 'flex', gap: '8px', flexWrap: 'wrap' }}>
            <button
              type="button"
              className="budde-btn is-primary is-compact"
              onClick={() =>
                void copyText(
                  buildMcpConnectionPrompt(origin, {
                    token: revealedToken.plaintext,
                    tokenName: revealedToken.name,
                    authorizedSpaces: revealedToken.spaces,
                  }),
                  '已复制带令牌的 MCP 连接 Prompt'
                )
              }
            >
              <Sparkles size={12} /> 复制 MCP 连接 Prompt（含此令牌）
            </button>
            <button
              type="button"
              className="budde-btn is-compact"
              onClick={() => void copyText(buildMcpClientSnippet(origin, revealedToken.plaintext), '已复制 MCP 客户端配置')}
            >
              <Copy size={12} /> 复制客户端 JSON
            </button>
          </div>
        </div>
      ) : null}

      {tab === 'tokens' ? (
        <>
          {showCreator ? (
            <form className="wb-settings-card" style={{ gap: '14px' }} onSubmit={handleCreate}>
              <strong style={{ fontSize: '13.5px' }}>签发新 MCP 令牌</strong>
              <div className="wb-lc-form-row">
                <input
                  className="budde-input is-compact"
                  placeholder="令牌名称（例如：Desktop Assistant）"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  style={{ flex: 1, minWidth: '180px' }}
                />
                <Select
                  ariaLabel="限流档位"
                  value={tier}
                  onValueChange={(v) => setTier(v as RateLimitTier)}
                  options={[
                    { value: 'restricted', label: 'restricted（低频）' },
                    { value: 'standard', label: 'standard（标准）' },
                    { value: 'elevated', label: 'elevated（高频）' },
                  ]}
                />
                <input
                  className="budde-input is-compact tnum"
                  type="number"
                  min={1}
                  max={365}
                  value={expiresDays}
                  onChange={(e) => setExpiresDays(e.target.value)}
                  style={{ width: '78px' }}
                  title="有效天数"
                />
              </div>

              <div className="wb-mcp-subhead">
                <span>快速权限模板</span>
                <div style={{ display: 'flex', gap: '6px', flexWrap: 'wrap' }}>
                  {MCP_ROLE_PRESETS.map((p) => (
                    <button
                      key={p.id}
                      type="button"
                      className={`budde-btn is-compact ${preset === p.id ? 'is-selected' : ''}`}
                      title={p.hint}
                      onClick={() => applyPresetToAllActive(p.id)}
                    >
                      {p.label}
                    </button>
                  ))}
                </div>
              </div>

              <div className="wb-mcp-global-box">
                <div>
                  <div className="wb-settings-row-title">允许创建新空间（工作区级权限）</div>
                  <div className="wb-settings-row-hint">
                    新建空间强制默认 L4 严格私密，并自动授予本令牌管理权
                  </div>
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

              <div className="wb-mcp-scope-section">
                <div className="wb-mcp-subhead">
                  <span>授权空间（{addedSpaceIds.length} / {activeSpaces.length}）</span>
                  <div style={{ display: 'flex', gap: '6px', alignItems: 'center' }}>
                    {availableSpaces.length > 0 ? (
                      <Dropdown
                        ariaLabel="添加授权空间"
                        align="end"
                        trigger={
                          <span className="budde-btn is-compact">
                            <Plus size={12} /> 添加空间 ▾
                          </span>
                        }
                        options={availableSpaces.map((sp) => ({
                          value: sp.id,
                          label: sp.name,
                          colorToken: sp.icon.color_token,
                        }))}
                        onSelect={addSpaceScope}
                      />
                    ) : null}
                  </div>
                </div>

                {addedSpaceIds.length === 0 ? (
                  <div className="wb-mcp-empty-scopes">
                    {globalSpaceAdmin
                      ? '已开启全局创建空间权限；也可点击「添加空间」授权已有空间。'
                      : '请点击「添加空间」或上方权限模板来配置空间权限。'}
                  </div>
                ) : (
                  <div className="wb-mcp-scope-list">
                    {addedSpaceIds.map((spaceId) => {
                      const sp = spaces.find((s) => s.id === spaceId);
                      const caps = scopeMap[spaceId] ?? [];
                      const isExpanded = Boolean(expandedSpaceIds[spaceId]);
                      const summaryChips = summarizeCapGroups(caps);
                      return (
                        <div key={spaceId} className="wb-mcp-scope-item">
                          <div className="wb-mcp-scope-head">
                            <button
                              type="button"
                              className="wb-mcp-scope-toggle"
                              aria-expanded={isExpanded}
                              onClick={() => setExpandedSpaceIds((prev) => ({ ...prev, [spaceId]: !isExpanded }))}
                            >
                              {isExpanded ? <ChevronDown size={13} /> : <ChevronRight size={13} />}
                              <ColorDot token={sp?.icon.color_token ?? 'slate'} size={7} />
                              <strong>{sp?.name ?? spaceId}</strong>
                            </button>
                            <div className="wb-mcp-scope-summary">
                              {summaryChips.map((lbl) => (
                                <span key={lbl} className="wb-badge">{lbl}</span>
                              ))}
                              <button
                                type="button"
                                className="budde-icon-btn"
                                style={{ width: '24px', height: '24px' }}
                                aria-label={`移除 ${sp?.name ?? spaceId}`}
                                onClick={() => removeSpaceScope(spaceId)}
                              >
                                <Trash2 size={12} />
                              </button>
                            </div>
                          </div>

                          {isExpanded ? (
                            <div className="wb-mcp-group-grid">
                              {MCP_CAPABILITY_GROUPS.map((grp) => (
                                <div key={grp.id} className="wb-mcp-group-card">
                                  <div className="wb-mcp-group-title">{grp.label}</div>
                                  <div className="wb-mcp-group-desc">{grp.description}</div>
                                  <div className="wb-mcp-group-pills">
                                    {grp.items.map((cap) => {
                                      const on = caps.includes(cap.key);
                                      return (
                                        <button
                                          key={cap.key}
                                          type="button"
                                          title={cap.hint}
                                          className={`budde-btn is-compact ${on ? 'is-selected' : ''}`}
                                          onClick={() => handleToggleCap(spaceId, cap.key)}
                                        >
                                          {cap.label}
                                        </button>
                                      );
                                    })}
                                  </div>
                                </div>
                              ))}
                            </div>
                          ) : null}
                        </div>
                      );
                    })}
                  </div>
                )}
              </div>

              <div style={{ display: 'flex', gap: '8px', justifyContent: 'flex-end' }}>
                {tokens.length > 0 ? (
                  <button type="button" className="budde-btn is-compact" onClick={() => setCreatorOpen(false)}>取消</button>
                ) : null}
                <button type="submit" className="budde-btn is-primary is-compact" disabled={busy || !name.trim()}>
                  <KeyRound size={12} /> 签发令牌
                </button>
              </div>
            </form>
          ) : null}

          <div className="wb-lc-list">
            {tokens.map((tok) => {
              const display = resolveAgentDisplayName(tok.name, tok.agent_profile);
              const diffName = display !== tok.name;
              const isEditing = editingTokenId === tok.id;
              return (
              <div key={tok.id} className="wb-settings-card" style={{ opacity: tok.revoked_at ? 0.55 : 1, gap: '8px' }}>
                <div className="wb-inbox-head">
                  <span className="wb-inbox-actor">
                    <AgentAvatar size="md" name={tok.name} profile={tok.agent_profile} />
                    <strong>{display}</strong>
                    {diffName ? <span className="wb-agent-origin-name">（原名：{tok.name}）</span> : null}
                    <code className="wb-mono-chip">{tok.token_prefix}…</code>
                    {tok.auth_source === 'oauth' ? (
                      <span className="wb-badge is-ok">OAuth</span>
                    ) : null}
                    <span className="wb-badge">{tok.rate_limit_tier}</span>
                    {tok.agent_profile?.profile_locked ? (
                      <span className="wb-badge is-warn"><Lock size={10} /> 资料已锁定</span>
                    ) : null}
                    {tok.global_capabilities?.includes('space_admin') ? (
                      <span className="wb-badge is-ok">可创建空间</span>
                    ) : null}
                    {tok.revoked_at ? <span className="wb-badge is-danger">已吊销</span> : null}
                  </span>
                  <span className="tnum" style={{ fontSize: '11px', color: 'var(--text-3-aa)' }}>
                    {tok.last_used_at ? `最近调用：${new Date(tok.last_used_at).toLocaleString()}` : '尚未使用'}
                  </span>
                </div>
                <div style={{ display: 'flex', gap: '6px', flexWrap: 'wrap', fontSize: '11.5px', color: 'var(--text-2)' }}>
                  {tok.space_scopes.length === 0 ? (
                    <span>仅工作区级权限</span>
                  ) : (
                    tok.space_scopes.map((g) => {
                      const spName = spaces.find((s) => s.id === g.space_id)?.name ?? g.space_id;
                      return (
                        <span key={g.space_id} className="wb-badge">
                          {spName}：{summarizeCapGroups(g.capabilities).join(' / ')}
                        </span>
                      );
                    })
                  )}
                </div>
                {!tok.revoked_at ? (
                  <div style={{ display: 'flex', gap: '6px', flexWrap: 'wrap' }}>
                    <button type="button" className="budde-btn is-compact" disabled={busy} onClick={() => openProfileEditor(tok)}>
                      <Pencil size={11} /> {isEditing ? '收起资料' : '编辑资料'}
                    </button>
                    <button type="button" className="budde-btn is-compact" disabled={busy} onClick={() => void handleRotate(tok.id, 24)}>
                      <RefreshCw size={11} /> 轮换（24h 宽限）
                    </button>
                    <button type="button" className="budde-btn is-danger is-compact" disabled={busy} onClick={() => void handleRevoke(tok.id)}>
                      立即吊销
                    </button>
                  </div>
                ) : null}

                {isEditing ? (
                  <div className="wb-agent-profile-editor">
                    <div style={{ display: 'flex', alignItems: 'center', gap: '10px', flexWrap: 'wrap' }}>
                      <AgentAvatar
                        size="lg"
                        name={tok.name}
                        profile={{
                          display_name: profName.trim(),
                          avatar_kind: profKind,
                          avatar_emoji: profEmoji,
                          avatar_color_token: profColor,
                          avatar_url: tok.agent_profile?.avatar_url,
                        }}
                      />
                      <div style={{ flex: 1, minWidth: '180px', display: 'flex', flexDirection: 'column', gap: '4px' }}>
                        <label style={{ fontSize: '11.5px', color: 'var(--text-2)' }}>显示名称（1–32 字符，留空则回退令牌原名）</label>
                        <input
                          className="budde-input is-compact"
                          maxLength={32}
                          placeholder={tok.name}
                          value={profName}
                          onChange={(e) => setProfName(e.target.value)}
                        />
                      </div>
                    </div>

                    <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '8px', flexWrap: 'wrap' }}>
                      <div className="wb-mode-switch" role="group" aria-label="头像模式">
                        {([
                          ['initials', '首字母'],
                          ['emoji', 'Emoji'],
                          ['image', '图片'],
                        ] as const).map(([k, lbl]) => (
                          <button
                            key={k}
                            type="button"
                            className={`wb-mode-btn ${profKind === k ? 'is-active' : ''}`}
                            onClick={() => setProfKind(k)}
                          >
                            {lbl}
                          </button>
                        ))}
                      </div>

                      {profKind === 'emoji' ? (
                        <input
                          className="budde-input is-compact"
                          style={{ width: '96px' }}
                          maxLength={8}
                          placeholder="🤖"
                          value={profEmoji}
                          onChange={(e) => setProfEmoji(e.target.value)}
                          aria-label="Agent Emoji 头像"
                        />
                      ) : null}

                      {profKind === 'image' ? (
                        <div style={{ display: 'flex', alignItems: 'center', gap: '6px', flexWrap: 'wrap' }}>
                          <label className="budde-btn is-compact" style={{ cursor: 'pointer' }}>
                            <Upload size={11} /> 上传 PNG/JPG/WebP
                            <input
                              type="file"
                              accept="image/png,image/jpeg,image/webp"
                              style={{ display: 'none' }}
                              onChange={(e) => void handleUploadAvatar(tok, e)}
                            />
                          </label>
                          {tok.agent_profile?.avatar_url ? (
                            <button type="button" className="budde-btn is-compact" disabled={busy} onClick={() => void handleClearAvatar(tok)}>
                              移除头像
                            </button>
                          ) : null}
                          <span style={{ fontSize: '11px', color: 'var(--text-3-aa)' }}>≤ 256 KiB，禁止 SVG</span>
                        </div>
                      ) : null}
                    </div>

                    {profKind !== 'image' ? (
                      <div className="wb-agent-color-row" role="group" aria-label="头像色盘">
                        {AGENT_COLORS.map((c) => (
                          <button
                            key={c}
                            type="button"
                            aria-label={`颜色 ${c}`}
                            className={`wb-agent-color-swatch is-${c} ${profColor === c ? 'is-active' : ''}`}
                            onClick={() => setProfColor(c)}
                          >
                            <span />
                          </button>
                        ))}
                      </div>
                    ) : null}

                    <div className="wb-mcp-global-box">
                      <div>
                        <div className="wb-settings-row-title">锁定资料</div>
                        <div className="wb-settings-row-hint">开启后禁止该 Agent 通过 MCP 自改名称或头像</div>
                      </div>
                      <Switch label="锁定资料" checked={profLocked} onChange={setProfLocked} />
                    </div>

                    <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '6px' }}>
                      <button type="button" className="budde-btn is-compact" onClick={() => setEditingTokenId(null)}>取消</button>
                      <button type="button" className="budde-btn is-primary is-compact" disabled={busy} onClick={() => void handleSaveProfile(tok)}>
                        保存资料
                      </button>
                    </div>
                  </div>
                ) : null}
              </div>
              );
            })}
          </div>
        </>
      ) : (
        <>
          <div style={{ display: 'flex', gap: '8px', alignItems: 'center' }}>
            <Select
              ariaLabel="按工具筛选"
              value={toolFilter}
              placeholder="全部工具"
              onValueChange={setToolFilter}
              options={[
                { value: '', label: '全部工具' },
                ...MCP_TOOL_OPTIONS.map((t) => ({ value: t, label: t })),
              ]}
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
                <div key={log.id} className="wb-settings-card" style={{ gap: '4px' }}>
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
                  <div style={{ display: 'flex', alignItems: 'center', gap: '6px', fontSize: '11.5px', color: 'var(--text-3-aa)' }}>
                    <AgentAvatar size="xs" name={log.token_name || 'Agent'} profile={log.agent_profile} />
                    <span>
                      {resolveAgentDisplayName(log.token_name, log.agent_profile)}
                      {log.agent_profile?.display_name && log.token_name && log.agent_profile.display_name !== log.token_name
                        ? ` · 原名 ${log.token_name}`
                        : ''}
                      {' '}({log.token_prefix || '-'})
                      {log.revision_before !== null && log.revision_after !== null ? ` · r${log.revision_before} → r${log.revision_after}` : ''}
                    </span>
                  </div>
                </div>
              );
            })}
            {logs.length === 0 ? <div className="wb-empty-state">暂无审计记录</div> : null}
          </div>
        </>
      )}
    </div>
  );
}
