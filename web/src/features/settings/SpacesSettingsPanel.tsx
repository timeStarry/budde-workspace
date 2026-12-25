import { useEffect, useState } from 'react';
import { Archive, ArchiveRestore, Plus, Shield, Trash2 } from 'lucide-react';
import { spacesApi } from '../../shared/api/endpoints';
import type { SpaceSummary } from '../../shared/api/types';
import { Dialog } from '../../shared/ui/Dialog';
import { ColorDot, Switch } from '../../shared/ui/Primitives';
import { useToastStore } from '../../shared/ui/Toast';
import { formatPolicyPresetBadge } from '../egress/policyPresets';

export function SpacesSettingsPanel({
  spaces,
  initialSpaceId,
  onSelectActiveSpace,
  onSpaceUpdated,
  onSpaceDeleted,
  onRequestCreateSpace,
  onOpenPolicyModal,
  onOpenLifecycleConfig,
}: {
  spaces: SpaceSummary[];
  initialSpaceId: string | null;
  onSelectActiveSpace: (spaceId: string) => void;
  onSpaceUpdated: (updated: SpaceSummary) => void;
  onSpaceDeleted: (spaceId: string) => void;
  onRequestCreateSpace: () => void;
  onOpenPolicyModal: (space: SpaceSummary) => void;
  onOpenLifecycleConfig: (space: SpaceSummary) => void;
}) {
  const pushToast = useToastStore((s) => s.push);
  const [selectedId, setSelectedId] = useState<string | null>(initialSpaceId ?? spaces[0]?.id ?? null);
  const [spaceName, setSpaceName] = useState('');
  const [spaceDesc, setSpaceDesc] = useState('');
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
  }, [space]);

  if (!space) {
    return (
      <div className="wb-settings-sections">
        <div className="wb-empty-state">暂无可管理的空间</div>
        <button type="button" className="budde-btn is-primary" style={{ alignSelf: 'flex-start' }} onClick={onRequestCreateSpace}>
          <Plus size={14} /> 新建空间
        </button>
      </div>
    );
  }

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
        <button type="button" className="budde-btn is-compact" onClick={onRequestCreateSpace}>
          <Plus size={12} /> 新建空间
        </button>
      </div>

      <section className="wb-settings-section">
        <h3 className="wb-settings-section-title">基本信息</h3>
        <div className="wb-settings-card" style={{ gap: '10px' }}>
          <div className="wb-settings-row">
            <span style={{ fontSize: '12px', color: 'var(--text-3-aa)' }}>
              URL 标识：<code className="wb-mono-chip">{space.slug}</code>
            </span>
            <span className="wb-badge">{space.status}</span>
          </div>
          <label className="auth-field">
            <span className="auth-label">空间名称</span>
            <input className="budde-input is-compact" value={spaceName} onChange={(e) => setSpaceName(e.target.value)} />
          </label>
          <label className="auth-field">
            <span className="auth-label">简介说明</span>
            <input className="budde-input is-compact" value={spaceDesc} onChange={(e) => setSpaceDesc(e.target.value)} />
          </label>
          <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
            <button type="button" className="budde-btn is-primary is-compact" disabled={busy || !spaceName.trim()} onClick={() => void handleSaveMeta()}>
              保存信息
            </button>
          </div>
        </div>
      </section>

      <section className="wb-settings-section">
        <h3 className="wb-settings-section-title">密级与出站策略</h3>
        <div className="wb-settings-card" style={{ gap: '10px' }}>
          <div className="wb-settings-row">
            <div style={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
              <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', fontWeight: 600, fontSize: '13.5px' }}>
                <Shield size={14} aria-hidden="true" />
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
            <button
              type="button"
              className="budde-btn is-primary is-compact"
              onClick={() => onOpenPolicyModal(space)}
            >
              调整密级与权限矩阵…
            </button>
          </div>
        </div>
      </section>

      <section className="wb-settings-section">
        <h3 className="wb-settings-section-title">可选功能模块</h3>
        <div className="wb-settings-card" style={{ gap: '10px' }}>
          <div className="wb-settings-row">
            <div>
              <div className="wb-settings-row-title">正交生命周期工作流</div>
              <div className="wb-settings-row-hint">为当前空间启用想法池、阶段看板与回顾提醒</div>
            </div>
            <Switch
              label="启用生命周期模块"
              checked={Boolean(space.enabled_modules.lifecycle)}
              disabled={busy}
              onChange={async (next) => {
                setBusy(true);
                try {
                  const updated = await spacesApi.update(space.id, {
                    enabled_modules: { lifecycle: next },
                  });
                  onSpaceUpdated(updated);
                  pushToast(next ? '已启用生命周期模块' : '已隐藏生命周期模块（数据已保留）', 'ok');
                } catch (err) {
                  pushToast(err instanceof Error ? err.message : '更新模块失败', 'danger');
                } finally {
                  setBusy(false);
                }
              }}
            />
          </div>
          {space.enabled_modules.lifecycle ? (
            <div>
              <button type="button" className="budde-btn is-compact" onClick={() => onOpenLifecycleConfig(space)}>
                管理类型与阶段…
              </button>
            </div>
          ) : null}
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
              <button type="button" className="budde-btn is-compact" disabled={busy} onClick={() => void handleArchiveToggle()}>
                {space.status === 'archived' ? <ArchiveRestore size={12} /> : <Archive size={12} />}
                {space.status === 'archived' ? '取消归档' : '归档空间'}
              </button>
              <button type="button" className="budde-btn is-danger is-compact" disabled={busy} onClick={() => void openDeleteDialog()}>
                <Trash2 size={12} /> 移入回收站
              </button>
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
          <input
            className="budde-input"
            placeholder={space.name}
            value={confirmDeleteName}
            onChange={(e) => setConfirmDeleteName(e.target.value)}
          />
        </div>
        <div className="budde-dialog-footer">
          <button type="button" className="budde-btn" onClick={() => setDeleteOpen(false)}>取消</button>
          <button
            type="button"
            className="budde-btn is-danger"
            disabled={busy || confirmDeleteName !== space.name}
            onClick={() => void handleSoftDelete()}
          >
            确认移入回收站
          </button>
        </div>
      </Dialog>
    </div>
  );
}
