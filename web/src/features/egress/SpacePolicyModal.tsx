import { useEffect, useRef, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { Shield } from 'lucide-react';
import { egressApi, spacesApi } from '../../shared/api/endpoints';
import { ApiError } from '../../shared/api/client';
import type { PolicyPreset, PublishTargetDTO, SpaceEgressPolicy, SpaceSummary } from '../../shared/api/types';
import { Dialog } from '../../shared/ui/Dialog';
import { Switch } from '../../shared/ui/Primitives';
import { useToastStore } from '../../shared/ui/Toast';
import {
  buildPolicyForPreset,
  CUSTOM_EGRESS_SWITCHES,
  POLICY_MATRIX_ROWS,
  POLICY_PRESET_LIST,
} from './policyPresets';

export default function SpacePolicyModal({
  open,
  onOpenChange,
  space,
  onSpaceUpdated,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  space: SpaceSummary;
  onSpaceUpdated: (updated: SpaceSummary) => void;
}) {
  const pushToast = useToastStore((s) => s.push);
  const queryClient = useQueryClient();
  const [selectedPreset, setSelectedPreset] = useState<PolicyPreset>(space.policy_preset);
  const [draftPolicy, setDraftPolicy] = useState<SpaceEgressPolicy>(space.egress_policy);
  const [showDetails, setShowDetails] = useState(false);
  const [busy, setBusy] = useState(false);
  const [targets, setTargets] = useState<PublishTargetDTO[]>([]);
  const [cascadePending, setCascadePending] = useState<{ shareCount: number } | null>(null);
  const [detachPending, setDetachPending] = useState<{ pubCount: number } | null>(null);
  const wasOpenRef = useRef(false);
  const lastSpaceIdRef = useRef<string | null>(null);

  useEffect(() => {
    const justOpened = open && !wasOpenRef.current;
    const spaceChanged = open && lastSpaceIdRef.current !== space.id;
    wasOpenRef.current = open;
    if (!open) return;
    if (justOpened || spaceChanged) {
      lastSpaceIdRef.current = space.id;
      setSelectedPreset(space.policy_preset);
      setDraftPolicy(space.egress_policy);
      setCascadePending(null);
      setDetachPending(null);
    }
  }, [open, space.id, space.policy_preset, space.egress_policy]);

  useEffect(() => {
    if (!open) return;
    let active = true;
    egressApi
      .listPublishTargets()
      .then((res) => {
        if (active) setTargets(res.items);
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, [open]);

  const handleSelectPreset = (preset: PolicyPreset) => {
    setSelectedPreset(preset);
    if (preset !== 'custom') {
      setDraftPolicy(buildPolicyForPreset(preset, draftPolicy));
    }
  };

  const commitSave = async (extra?: {
    cascade_action?: 'suspend' | 'revoke_all';
    confirm_detach_publications?: boolean;
    allow_one_time_unpublish?: boolean;
  }) => {
    setBusy(true);
    try {
      const updated = await spacesApi.updateEgressPolicy(space.id, {
        expected_policy_version: space.policy_version,
        policy_preset: selectedPreset,
        egress_policy: draftPolicy,
        ...extra,
      });
      setCascadePending(null);
      setDetachPending(null);
      void queryClient.invalidateQueries({ queryKey: ['shares'] });
      void queryClient.invalidateQueries({ queryKey: ['node-shares'] });
      void queryClient.invalidateQueries({ queryKey: ['node-publications'] });
      onSpaceUpdated(updated);
      onOpenChange(false);
      pushToast('空间密级与出站策略已生效', 'ok');
    } catch (err) {
      if (err instanceof ApiError && err.code === 'ERR_ACTIVE_SHARES_EXIST') {
        const count = Number((err.details as { active_share_count?: number })?.active_share_count ?? 1);
        setCascadePending({ shareCount: count });
      } else if (err instanceof ApiError && err.code === 'ERR_ACTIVE_PUBLICATIONS_EXIST') {
        const count = Number((err.details as { active_publication_count?: number })?.active_publication_count ?? 1);
        setDetachPending({ pubCount: count });
      } else if (err instanceof ApiError && err.code === 'ERR_REVISION_CONFLICT') {
        pushToast('策略版本已变更，请重新打开后再试', 'warn');
      } else {
        pushToast(err instanceof Error ? err.message : '策略更新失败', 'danger');
      }
    } finally {
      setBusy(false);
    }
  };

  const activeMatrixCol: Exclude<PolicyPreset, 'custom'> | null =
    selectedPreset === 'custom' ? null : selectedPreset;

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title="空间密级与出站策略"
      className={showDetails ? 'wb-policy-dialog is-expanded' : 'wb-policy-dialog'}
    >
      <div className="budde-dialog-body wb-policy-body">
        <div className={showDetails ? 'wb-policy-grid is-expanded' : 'wb-policy-grid'}>
          <div
            className="wb-policy-list"
            role="radiogroup"
            aria-label="选择空间密级"
            onKeyDown={(e) => {
              const curIdx = POLICY_PRESET_LIST.findIndex((p) => p.preset === selectedPreset);
              let nextIdx = -1;
              if (e.key === 'ArrowDown' || e.key === 'ArrowRight') nextIdx = (curIdx + 1) % POLICY_PRESET_LIST.length;
              else if (e.key === 'ArrowUp' || e.key === 'ArrowLeft') nextIdx = (curIdx - 1 + POLICY_PRESET_LIST.length) % POLICY_PRESET_LIST.length;
              if (nextIdx >= 0) {
                e.preventDefault();
                const nextItem = POLICY_PRESET_LIST[nextIdx]!;
                handleSelectPreset(nextItem.preset);
                const el = e.currentTarget.querySelectorAll<HTMLElement>('[role="radio"]')[nextIdx];
                el?.focus();
              }
            }}
          >
            {POLICY_PRESET_LIST.map((item) => {
              const selected = selectedPreset === item.preset;
              return (
                <button
                  key={item.preset}
                  type="button"
                  role="radio"
                  aria-checked={selected}
                  tabIndex={selected ? 0 : -1}
                  className={`wb-policy-card ${selected ? 'is-selected' : ''}`}
                  onClick={() => handleSelectPreset(item.preset)}
                >
                  <span className="wb-policy-radio" aria-hidden="true">
                    {selected ? <span className="wb-policy-radio-dot" /> : null}
                  </span>
                  <span className="wb-policy-card-body">
                    <span className="wb-policy-card-head">
                      {item.preset !== 'custom' ? (
                        <span className="wb-policy-tier">
                          <Shield size={12} aria-hidden="true" />
                          {item.tier}
                        </span>
                      ) : (
                        <Shield size={12} aria-hidden="true" style={{ color: 'var(--accent-text)' }} />
                      )}
                      <strong className="wb-policy-name">{item.label}</strong>
                      {item.isDefault ? <span className="wb-badge">默认</span> : null}
                    </span>
                    <span className="wb-policy-desc">{item.description}</span>
                  </span>
                </button>
              );
            })}

            {selectedPreset === 'custom' ? (
              <div className="wb-card" style={{ marginTop: '4px', gap: '8px' }}>
                {CUSTOM_EGRESS_SWITCHES.map((sw) => (
                  <div key={sw.key} className="wb-policy-switch-row">
                    <div>
                      <div className="wb-policy-switch-label">{sw.label}</div>
                      <div className="wb-policy-switch-hint">{sw.hint}</div>
                    </div>
                    <Switch
                      label={sw.label}
                      checked={Boolean(draftPolicy[sw.key])}
                      disabled={busy}
                      onChange={(next) => setDraftPolicy((p) => ({ ...p, [sw.key]: next }))}
                    />
                  </div>
                ))}
                {targets.length > 0 ? (
                  <div className="wb-policy-targets-block">
                    <span className="wb-policy-switch-label">允许的外部发布目标</span>
                    {targets.map((t) => {
                      const allowed = draftPolicy.allowed_publish_targets.includes(t.id);
                      return (
                        <div key={t.id} className="wb-policy-switch-row">
                          <span style={{ fontSize: '12px', color: 'var(--text-2)' }}>{t.name}</span>
                          <Switch
                            label={`允许 ${t.name}`}
                            checked={allowed}
                            disabled={busy}
                            onChange={(next) =>
                              setDraftPolicy((p) => ({
                                ...p,
                                allowed_publish_targets: next
                                  ? [...new Set([...p.allowed_publish_targets, t.id])]
                                  : p.allowed_publish_targets.filter((id) => id !== t.id),
                              }))
                            }
                          />
                        </div>
                      );
                    })}
                  </div>
                ) : null}
              </div>
            ) : null}
          </div>

          {showDetails ? (
            <div tabIndex={0} role="region" aria-label="密级权限对比矩阵" className="wb-policy-matrix-wrap">
              <table className="wb-policy-table">
                <thead>
                  <tr>
                    <th scope="col">权限项</th>
                    <th scope="col" className={activeMatrixCol === 'strict_private' ? 'is-active-col' : ''}>
                      L4
                    </th>
                    <th scope="col" className={activeMatrixCol === 'standard' ? 'is-active-col' : ''}>
                      L3
                    </th>
                    <th scope="col" className={activeMatrixCol === 'publish_ready' ? 'is-active-col' : ''}>
                      L2
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {POLICY_MATRIX_ROWS.map((row) => (
                    <tr key={row.key}>
                      <th scope="row">{row.label}</th>
                      {(['strict_private', 'standard', 'publish_ready'] as const).map((col) => {
                        const cell = row.values[col];
                        const isActive = activeMatrixCol === col;
                        return (
                          <td key={col} className={isActive ? 'is-active-col' : ''}>
                            <span className={`wb-matrix-chip is-${cell.tone}`}>
                              {cell.label}
                            </span>
                          </td>
                        );
                      })}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : null}
        </div>

        {cascadePending ? (
          <div className="wb-banner is-warn" style={{ borderRadius: 'var(--r-sm)', border: '1px solid var(--border-strong)' }}>
            <span>当前有 {cascadePending.shareCount} 条活跃分享链接，请选择收紧方式：</span>
            <div style={{ display: 'flex', gap: '6px', flexWrap: 'wrap' }}>
              <button
                type="button"
                className="budde-btn is-compact"
                disabled={busy}
                onClick={() => void commitSave({ cascade_action: 'suspend' })}
              >
                暂停（可恢复）
              </button>
              <button
                type="button"
                className="budde-btn is-danger is-compact"
                disabled={busy}
                onClick={() => void commitSave({ cascade_action: 'revoke_all' })}
              >
                彻底撤销
              </button>
            </div>
          </div>
        ) : null}

        {detachPending ? (
          <div className="wb-banner is-warn" style={{ borderRadius: 'var(--r-sm)', border: '1px solid var(--border-strong)' }}>
            <span>当前有 {detachPending.pubCount} 条活跃外部发布记录，是否确认解绑并保留一次性下线能力？</span>
            <button
              type="button"
              className="budde-btn is-danger is-compact"
              disabled={busy}
              onClick={() =>
                void commitSave({
                  confirm_detach_publications: true,
                  allow_one_time_unpublish: true,
                })
              }
            >
              确认解绑
            </button>
          </div>
        ) : null}
      </div>

      <div className="budde-dialog-footer wb-policy-footer">
        <div className="wb-policy-details-toggle">
          <span>权限详情</span>
          <Switch label="显示权限详情对比矩阵" checked={showDetails} onChange={setShowDetails} />
        </div>
        <div style={{ display: 'flex', gap: '8px' }}>
          <button type="button" className="budde-btn" onClick={() => onOpenChange(false)}>
            取消
          </button>
          <button type="button" className="budde-btn is-primary" disabled={busy} onClick={() => void commitSave()}>
            确定
          </button>
        </div>
      </div>
    </Dialog>
  );
}
