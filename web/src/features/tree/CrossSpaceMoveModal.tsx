import { useEffect, useState } from 'react';
import { lifecycleApi, nodesApi } from '../../shared/api/endpoints';
import type {
  ItemTypeDTO,
  LifecycleMigrationPlan,
  MoveNodePreflightResponse,
  SpaceSummary,
  TreeNodeSummary,
} from '../../shared/api/types';
import { Dialog } from '../../shared/ui/Dialog';
import { ColorDot, Dropdown } from '../../shared/ui/Primitives';

export function CrossSpaceMoveModal({
  open,
  node,
  spaces,
  onClose,
  onMoved,
}: {
  open: boolean;
  node: TreeNodeSummary | null;
  spaces: SpaceSummary[];
  onClose: () => void;
  onMoved: (targetSpaceId: string) => void;
}) {
  const candidates = spaces.filter((s) => s.status === 'active' && s.id !== node?.space_id);
  const [targetSpaceId, setTargetSpaceId] = useState(candidates[0]?.id ?? '');
  const [preflight, setPreflight] = useState<MoveNodePreflightResponse | null>(null);
  const [targetTypes, setTargetTypes] = useState<ItemTypeDTO[]>([]);
  const [lcStrategy, setLcStrategy] = useState<LifecycleMigrationPlan['strategy']>('demote_to_pool');
  const [lcTypeId, setLcTypeId] = useState('');
  const [lcStageId, setLcStageId] = useState('');
  const [confirmed, setConfirmed] = useState(false);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (open && node) {
      const nextId = candidates[0]?.id ?? '';
      setTargetSpaceId(nextId);
      setConfirmed(false);
      setError('');
      setPreflight(null);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, node?.id]);

  useEffect(() => {
    if (!open || !node || !targetSpaceId) return;
    let active = true;
    nodesApi
      .movePreflight(node.id, targetSpaceId, null)
      .then((res) => {
        if (!active) return;
        setPreflight(res);
        if (res.lifecycle_node_count > 0) {
          lifecycleApi
            .getConfig(targetSpaceId)
            .then((cfg) => {
              if (!active) return;
              setTargetTypes(cfg.lifecycle_enabled ? cfg.item_types : []);
              const def = cfg.item_types.find((t) => t.is_default) ?? cfg.item_types[0];
              setLcTypeId(def?.id ?? '');
              setLcStageId(def?.stages[0]?.id ?? '');
              setLcStrategy(cfg.lifecycle_enabled && def ? 'map_to_target' : 'demote_to_pool');
            })
            .catch(() => {
              if (active) setTargetTypes([]);
            });
        } else {
          setTargetTypes([]);
        }
      })
      .catch((err: Error) => {
        if (active) setError(err.message);
      });
    return () => {
      active = false;
    };
  }, [open, node, targetSpaceId]);

  const hasDowngrade = (preflight?.egress_downgrade_fields.length ?? 0) > 0;

  const submit = async () => {
    if (!node || !targetSpaceId) return;
    setBusy(true);
    setError('');
    try {
      await nodesApi.move(node.id, {
        target_space_id: targetSpaceId,
        target_parent_id: null,
        position: 'inside',
        confirm_egress_downgrade: confirmed,
        ...(preflight && preflight.lifecycle_node_count > 0
          ? {
              lifecycle_migration: {
                strategy: lcStrategy,
                ...(lcStrategy === 'map_to_target' && lcTypeId && lcStageId
                  ? { target_item_type_id: lcTypeId, target_stage_id: lcStageId }
                  : {}),
              },
            }
          : {}),
      });
      onMoved(targetSpaceId);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : '迁移失败');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={(v) => !v && onClose()} title="跨空间迁移文档">
      <div className="budde-dialog-body">
        {candidates.length === 0 ? (
          <p className="auth-sub">当前没有其他可用的活跃目标空间。</p>
        ) : (
          <>
            <div className="auth-field">
              <span className="auth-label">目标空间</span>
              <div style={{ display: 'flex', flexDirection: 'column', gap: '6px' }}>
                {candidates.map((sp) => (
                  <button
                    key={sp.id}
                    type="button"
                    className={`budde-btn ${sp.id === targetSpaceId ? 'is-selected' : ''}`}
                    style={{ justifyContent: 'flex-start' }}
                    onClick={() => {
                      setTargetSpaceId(sp.id);
                      setConfirmed(false);
                    }}
                  >
                    <ColorDot token={sp.icon.color_token} size={7} />
                    {sp.name}
                  </button>
                ))}
              </div>
            </div>
            {preflight ? (
              <div className="wb-card">
                <span className="tnum" style={{ fontSize: '12px' }}>
                  活跃子树节点：<strong>{preflight.active_node_count}</strong> · 媒体对象：<strong>{preflight.media_blob_count}</strong> · HTML 产物包：<strong>{preflight.artifact_bundle_count}</strong>
                  {preflight.lifecycle_node_count > 0 ? <> · 工作流条目：<strong>{preflight.lifecycle_node_count}</strong></> : null}
                </span>
                {preflight.lifecycle_node_count > 0 ? (
                  <div style={{ display: 'flex', flexDirection: 'column', gap: '8px', marginTop: '6px' }}>
                    <span className="auth-label">工作流条目迁移策略</span>
                    <div className="wb-mode-switch" role="group" aria-label="工作流迁移策略">
                      {targetTypes.length > 0 ? (
                        <button type="button" className={`wb-mode-btn ${lcStrategy === 'map_to_target' ? 'is-active' : ''}`} onClick={() => setLcStrategy('map_to_target')}>
                          映射至目标类型
                        </button>
                      ) : null}
                      <button type="button" className={`wb-mode-btn ${lcStrategy === 'demote_to_pool' ? 'is-active' : ''}`} onClick={() => setLcStrategy('demote_to_pool')}>
                        降级回想法池
                      </button>
                      <button type="button" className={`wb-mode-btn ${lcStrategy === 'detach_lifecycle' ? 'is-active' : ''}`} onClick={() => setLcStrategy('detach_lifecycle')}>
                        退出工作流
                      </button>
                    </div>
                    {lcStrategy === 'map_to_target' && targetTypes.length > 0 ? (
                      <div className="wb-lc-form-row">
                        <Dropdown
                          ariaLabel="目标条目类型"
                          trigger={<span className="budde-btn is-compact">{targetTypes.find((t) => t.id === lcTypeId)?.name ?? '类型'} ▾</span>}
                          options={targetTypes.map((t) => ({ value: t.id, label: t.name, colorToken: t.color_token }))}
                          onSelect={(val) => {
                            setLcTypeId(val);
                            const nt = targetTypes.find((t) => t.id === val);
                            setLcStageId(nt?.stages[0]?.id ?? '');
                          }}
                        />
                        <Dropdown
                          ariaLabel="目标初始阶段"
                          trigger={
                            <span className="budde-btn is-compact">
                              {targetTypes.find((t) => t.id === lcTypeId)?.stages.find((s) => s.id === lcStageId)?.name ?? '阶段'} ▾
                            </span>
                          }
                          options={(targetTypes.find((t) => t.id === lcTypeId)?.stages ?? []).map((s) => ({ value: s.id, label: s.name, colorToken: s.color_token }))}
                          onSelect={setLcStageId}
                        />
                      </div>
                    ) : null}
                  </div>
                ) : null}
                {hasDowngrade ? (
                  <div className="auth-error">
                    目标空间放宽了以下出站安全约束：{preflight.egress_downgrade_fields.join(', ')}
                    <label style={{ display: 'flex', alignItems: 'center', gap: '8px', marginTop: '8px', cursor: 'pointer' }}>
                      <input
                        type="checkbox"
                        className="budde-checkbox"
                        checked={confirmed}
                        onChange={(e) => setConfirmed(e.target.checked)}
                      />
                      我已了解风险并确认执行迁移
                    </label>
                  </div>
                ) : null}
              </div>
            ) : null}
            {error ? <div role="alert" className="auth-error">{error}</div> : null}
          </>
        )}
      </div>
      <div className="budde-dialog-footer">
        <button type="button" className="budde-btn" onClick={onClose}>取消</button>
        <button
          type="button"
          className="budde-btn is-primary"
          disabled={busy || !targetSpaceId || (hasDowngrade && !confirmed)}
          onClick={submit}
        >
          {busy ? '迁移中…' : '确认迁移'}
        </button>
      </div>
    </Dialog>
  );
}
