import { useEffect, useState } from 'react';
import { Archive, ArchiveRestore, Copy, Plus, Trash2 } from 'lucide-react';
import { spacesApi } from '../../shared/api/endpoints';
import type { SpaceSummary } from '../../shared/api/types';
import { Button } from '../../shared/ui/Button';
import { Dialog } from '../../shared/ui/Dialog';
import { FormField, Input } from '../../shared/ui/Field';
import { ColorDot, ColorSwatchPicker, ShieldIcon } from '../../shared/ui/Primitives';
import { type CanonicalColorToken, normalizeColorToken } from '../../shared/utils/colorToken';
import { useToastStore } from '../../shared/ui/Toast';
import { copyToClipboard } from '../../shared/utils/copyText';
import { formatPolicyPresetBadge } from '../egress/policyPresets';

export function SpacesSettingsPanel({
  spaces,
  initialSpaceId,
  onSelectActiveSpace,
  onSpaceUpdated,
  onSpaceDeleted,
  onRequestCreateSpace,
  onOpenPolicyModal,
}: {
  spaces: SpaceSummary[];
  initialSpaceId: string | null;
  onSelectActiveSpace: (spaceId: string) => void;
  onSpaceUpdated: (updated: SpaceSummary) => void;
  onSpaceDeleted: (spaceId: string) => void;
  onRequestCreateSpace: () => void;
  onOpenPolicyModal: (space: SpaceSummary) => void;
}) {
  const pushToast = useToastStore((s) => s.push);
  const [selectedId, setSelectedId] = useState<string | null>(initialSpaceId ?? spaces[0]?.id ?? null);
  const [spaceName, setSpaceName] = useState('');
  const [spaceDesc, setSpaceDesc] = useState('');
  const [spaceColor, setSpaceColor] = useState<CanonicalColorToken>('blue');
  const [busy, setBusy] = useState(false);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [confirmDeleteName, setConfirmDeleteName] = useState('');
  const [deletePreflight, setDeletePreflight] = useState<{
    active_node_count: number;
    trashed_node_count: number;
    media_blob_count: number;
  } | null>(null);

  useEffect(() => {
    if (initialSpaceId && spaces.some((s) => s.id === initialSpaceId)) {
      setSelectedId(initialSpaceId);
    } else if (!selectedId || !spaces.some((s) => s.id === selectedId)) {
      setSelectedId(spaces[0]?.id ?? null);
    }
  }, [initialSpaceId, spaces, selectedId]);

  const space = spaces.find((s) => s.id === selectedId) ?? spaces[0] ?? null;

  useEffect(() => {
    if (!space) return;
    setSpaceName(space.name);
    setSpaceDesc(space.description);
    setSpaceColor(normalizeColorToken(space.icon.color_token));
  }, [space]);

  if (!space) {
    return (
      <div className="wb-settings-sections">
        <div className="wb-empty-state">暂无可管理的空间</div>
        <Button variant="primary" style={{ alignSelf: 'flex-start' }} onClick={onRequestCreateSpace}>
          <Plus size={14} /> 新建空间
        </Button>
      </div>
    );
  }

  const isDirty =
    spaceName.trim() !== space.name ||
    spaceDesc !== space.description ||
    spaceColor !== normalizeColorToken(space.icon.color_token);
  const badge = formatPolicyPresetBadge(space.policy_preset);
  const activePolicyChips = [
    space.egress_policy.allow_public_share ? '允许公开分享' : '禁止公开分享',
    space.egress_policy.require_share_password ? '分享强制口令' : '口令可选',
    space.egress_policy.require_approval_for_mcp_writes ? 'MCP 写入需审批' : 'MCP 写入免审批',
  ];

  const handleSaveMeta = async () => {
    if (!spaceName.trim()) return;
    setBusy(true);
    try {
      const updated = await spacesApi.update(space.id, {
        name: spaceName.trim(),
        description: spaceDesc,
        icon: {
          type: space.icon.type || 'lucide',
          value: space.icon.value || 'book-open',
          color_token: spaceColor,
        },
      });
      onSpaceUpdated(updated);
      pushToast('空间信息已更新', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '更新失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleArchiveToggle = async () => {
    setBusy(true);
    try {
      const updated =
        space.status === 'archived'
          ? await spacesApi.unarchive(space.id)
          : await spacesApi.archive(space.id);
      onSpaceUpdated(updated);
      pushToast(updated.status === 'archived' ? '空间已归档' : '空间已恢复活跃', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '操作失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const openDeleteDialog = async () => {
    setConfirmDeleteName('');
    setDeleteOpen(true);
    try {
      const pf = await spacesApi.deletePreflight(space.id);
      setDeletePreflight(pf);
    } catch {
      setDeletePreflight(null);
    }
  };

  const handleSoftDelete = async () => {
    if (confirmDeleteName !== space.name) return;
    setBusy(true);
    try {
      await spacesApi.softDelete(space.id, confirmDeleteName);
      setDeleteOpen(false);
      onSpaceDeleted(space.id);
      pushToast(`空间「${space.name}」已移入回收站`, 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '删除失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="wb-settings-sections">
      <div className="wb-space-picker-strip">
        <div className="wb-space-picker-pills" role="tablist" aria-label="选择空间">
          {spaces.map((sp) => (
            <button
              key={sp.id}
              type="button"
              role="tab"
              aria-selected={sp.id === space.id}
              className={`wb-space-picker-pill ${sp.id === space.id ? 'is-active' : ''}`}
              onClick={() => {
                setSelectedId(sp.id);
                onSelectActiveSpace(sp.id);
              }}
            >
              <ColorDot token={sp.icon.color_token} size={7} />
              <span>{sp.name}</span>
              {sp.status === 'archived' ? <span className="wb-badge">已归档</span> : null}
            </button>
          ))}
        </div>
        <Button size="sm" onClick={onRequestCreateSpace}>
          <Plus size={13} /> 新建空间
        </Button>
      </div>

      <section className="wb-settings-section">
        <h3 className="wb-settings-section-title">基本信息</h3>
        <div className="wb-settings-card">
          <div className="wb-settings-row" style={{ flexWrap: 'wrap' }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: '12px', flexWrap: 'wrap', fontSize: '12px', color: 'var(--text-3-aa)' }}>
              <span>
                URL 标识：<code className="wb-mono-chip">{space.slug}</code>
              </span>
              <span style={{ display: 'inline-flex', alignItems: 'center', gap: '4px' }}>
                空间 ID：<code className="wb-mono-chip">{space.id}</code>
                <button
                  type="button"
                  className="budde-icon-btn"
                  style={{ width: '22px', height: '22px' }}
                  aria-label="复制空间 ID"
                  title="复制空间 ID"
                  onClick={() => {
                    void copyToClipboard(space.id).then((ok) =>
                      pushToast(ok ? '已复制空间 ID' : '复制失败', ok ? 'ok' : 'danger')
                    );
                  }}
                >
                  <Copy size={11} />
                </button>
              </span>
            </div>
            <span className="wb-badge">{space.status}</span>
          </div>
          <FormField label="空间名称" htmlFor="space-settings-name">
            <Input
              id="space-settings-name"
              value={spaceName}
              onChange={(e) => setSpaceName(e.target.value)}
            />
          </FormField>
          <FormField label="简介说明" htmlFor="space-settings-desc">
            <Input
              id="space-settings-desc"
              placeholder="简短描述这个空间的用途…"
              value={spaceDesc}
              onChange={(e) => setSpaceDesc(e.target.value)}
            />
          </FormField>
          <FormField label="空间标识色" hint="用于侧栏空间切换器与空间列表的色点区分，保持界面克制整洁">
            <ColorSwatchPicker value={spaceColor} onChange={setSpaceColor} ariaLabel="选择空间标识色" />
          </FormField>
          <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
            <Button
              variant="primary"
              size="sm"
              disabled={busy || !isDirty || !spaceName.trim()}
              onClick={() => void handleSaveMeta()}
            >
              保存信息
            </Button>
          </div>
        </div>
      </section>

      <section className="wb-settings-section">
        <h3 className="wb-settings-section-title">密级与出站策略</h3>
        <div className="wb-settings-card">
          <div className="wb-settings-row" style={{ flexWrap: 'wrap' }}>
            <div style={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
              <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', fontWeight: 600, fontSize: '13.5px' }}>
                <ShieldIcon size={14} />
                {badge.shortLabel}
                <span className="wb-badge tnum">v{space.policy_version}</span>
              </span>
              <div style={{ display: 'flex', gap: '6px', flexWrap: 'wrap' }}>
                {activePolicyChips.map((chip) => (
                  <span key={chip} className="wb-badge">{chip}</span>
                ))}
                {space.egress_policy.allowed_publish_targets.length > 0 ? (
                  <span className="wb-badge is-ok tnum">
                    {space.egress_policy.allowed_publish_targets.length} 个授权发布目标
                  </span>
                ) : null}
              </div>
            </div>
            <Button
              variant="secondary"
              size="sm"
              onClick={() => onOpenPolicyModal(space)}
            >
              调整密级与权限矩阵…
            </Button>
          </div>
        </div>
      </section>

      <section className="wb-settings-section">
        <h3 className="wb-settings-section-title">空间维护</h3>
        <div className="wb-settings-card">
          <div className="wb-settings-row" style={{ flexWrap: 'wrap' }}>
            <div>
              <div className="wb-settings-row-title">归档或删除</div>
              <div className="wb-settings-row-hint">归档后空间转为只读；删除将先移入回收站并保留恢复窗口</div>
            </div>
            <div style={{ display: 'flex', gap: '8px' }}>
              <Button size="sm" disabled={busy} onClick={() => void handleArchiveToggle()}>
                {space.status === 'archived' ? <ArchiveRestore size={13} /> : <Archive size={13} />}
                {space.status === 'archived' ? '取消归档' : '归档空间'}
              </Button>
              <Button variant="danger" size="sm" disabled={busy} onClick={() => void openDeleteDialog()}>
                <Trash2 size={13} /> 移入回收站
              </Button>
            </div>
          </div>
        </div>
      </section>

      <Dialog open={deleteOpen} onOpenChange={setDeleteOpen} title="删除空间确认">
        <div className="budde-dialog-body">
          <p style={{ margin: 0, fontSize: '13px', color: 'var(--text-2)' }}>
            将空间「<strong>{space.name}</strong>」移入回收站。请输入完整空间名称以确认。
          </p>
          {deletePreflight ? (
            <div className="wb-card tnum" style={{ fontSize: '12px' }}>
              活跃文档：{deletePreflight.active_node_count} · 回收站文档：{deletePreflight.trashed_node_count} · 媒体对象：{deletePreflight.media_blob_count}
            </div>
          ) : null}
          <Input
            placeholder={space.name}
            value={confirmDeleteName}
            onChange={(e) => setConfirmDeleteName(e.target.value)}
          />
        </div>
        <div className="budde-dialog-footer">
          <Button onClick={() => setDeleteOpen(false)}>取消</Button>
          <Button
            variant="danger"
            disabled={busy || confirmDeleteName !== space.name}
            onClick={() => void handleSoftDelete()}
          >
            确认移入回收站
          </Button>
        </div>
      </Dialog>
    </div>
  );
}
