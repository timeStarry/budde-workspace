import { type FormEvent, useState } from 'react';
import { Plus, Save, Trash2 } from 'lucide-react';
import { docTypesApi, lifecycleApi } from '../../shared/api/endpoints';
import type {
  CustomFieldDef,
  CustomFieldType,
  ItemTypeDTO,
  LifecycleConfigResponse,
  StageDTO,
  StageUsageResponse,
  TypeUsageResponse,
} from '../../shared/api/types';
import { Dialog } from '../../shared/ui/Dialog';
import { ColorDot, Dropdown, Switch } from '../../shared/ui/Primitives';
import { useToastStore } from '../../shared/ui/Toast';
import { COLOR_TOKEN_OPTIONS, slugifyLifecycleName } from './lifecycleUtils';

const FIELD_TYPE_LABELS: Array<{ value: CustomFieldType; label: string }> = [
  { value: 'text', label: '文本' },
  { value: 'select', label: '单选' },
  { value: 'date', label: '日期' },
  { value: 'url', label: '链接' },
  { value: 'checkbox', label: '勾选' },
];

export function LifecycleConfigModal({
  open,
  spaceId,
  config,
  onClose,
  onUpdated,
}: {
  open: boolean;
  spaceId: string;
  config: LifecycleConfigResponse | null;
  onClose: () => void;
  onUpdated: () => void;
}) {
  const pushToast = useToastStore((s) => s.push);
  const [busy, setBusy] = useState(false);

  // Create new type
  const [newTypeName, setNewTypeName] = useState('');
  const [newTypeColor, setNewTypeColor] = useState('accent-blue');
  const [newTypeDays, setNewTypeDays] = useState('14');
  const [newTypeWorkflow, setNewTypeWorkflow] = useState(false);

  // Draft custom fields per type (keyed by type.id)
  const [fieldsDraftByType, setFieldsDraftByType] = useState<Record<string, CustomFieldDef[]>>({});
  const [newFieldLabelByType, setNewFieldLabelByType] = useState<Record<string, string>>({});
  const [newFieldKeyByType, setNewFieldKeyByType] = useState<Record<string, string>>({});
  const [newFieldTypeByType, setNewFieldTypeByType] = useState<Record<string, CustomFieldType>>({});
  const [newFieldOptsByType, setNewFieldOptsByType] = useState<Record<string, string>>({});

  // Create new stage inline
  const [newStageNameByType, setNewStageNameByType] = useState<Record<string, string>>({});
  const [newStageColorByType, setNewStageColorByType] = useState<Record<string, string>>({});

  // Atomic delete stage state
  const [delStage, setDelStage] = useState<{ type: ItemTypeDTO; stage: StageDTO; usage: StageUsageResponse } | null>(null);
  const [targetStageId, setTargetStageId] = useState('');

  // Atomic delete type state
  const [delType, setDelType] = useState<{ type: ItemTypeDTO; usage: TypeUsageResponse } | null>(null);
  const [delStrategy, setDelStrategy] = useState<'migrate_to_type' | 'demote_to_pool' | 'detach_lifecycle'>('demote_to_pool');
  const [migrateTypeId, setMigrateTypeId] = useState('');
  const [fallbackStageId, setFallbackStageId] = useState('');

  const itemTypes = config?.item_types ?? [];

  const handleCreateType = async (e: FormEvent) => {
    e.preventDefault();
    if (!newTypeName.trim() || busy) return;
    setBusy(true);
    try {
      const days = newTypeDays.trim() ? Math.max(1, Math.min(365, Number(newTypeDays))) : null;
      await docTypesApi.create(spaceId, {
        name: newTypeName.trim(),
        slug: slugifyLifecycleName(newTypeName, 'type'),
        color_token: newTypeColor,
        icon: 'file-text',
        default_review_days: days,
        workflow_enabled: newTypeWorkflow,
        custom_fields: [],
      });
      setNewTypeName('');
      onUpdated();
      pushToast('已创建文档类型', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '创建类型失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const getTypeFields = (type: ItemTypeDTO): CustomFieldDef[] =>
    fieldsDraftByType[type.id] ?? type.custom_fields ?? [];

  const handleSaveFields = async (type: ItemTypeDTO, nextFields: CustomFieldDef[]) => {
    setBusy(true);
    try {
      await docTypesApi.update(spaceId, type.id, { custom_fields: nextFields });
      setFieldsDraftByType((m) => {
        const copy = { ...m };
        delete copy[type.id];
        return copy;
      });
      onUpdated();
      pushToast('已保存自定义字段', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '保存字段失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleAddField = async (type: ItemTypeDTO) => {
    const label = (newFieldLabelByType[type.id] ?? '').trim();
    if (!label) return;
    const rawKey = (newFieldKeyByType[type.id] ?? '').trim().toLowerCase();
    const key = rawKey || `f_${Date.now().toString(36).slice(-5)}`;
    const ftype: CustomFieldType = newFieldTypeByType[type.id] ?? 'text';
    const rawOpts = (newFieldOptsByType[type.id] ?? '')
      .split(/[,，]/)
      .map((s) => s.trim())
      .filter(Boolean);
    const nextField: CustomFieldDef = {
      key,
      label,
      type: ftype,
      ...(ftype === 'select' ? { options: rawOpts } : {}),
    };
    const nextFields = [...getTypeFields(type), nextField];
    await handleSaveFields(type, nextFields);
    setNewFieldLabelByType((m) => ({ ...m, [type.id]: '' }));
    setNewFieldKeyByType((m) => ({ ...m, [type.id]: '' }));
    setNewFieldOptsByType((m) => ({ ...m, [type.id]: '' }));
  };

  const handleToggleTypeWorkflow = async (type: ItemTypeDTO, nextEnabled: boolean) => {
    setBusy(true);
    try {
      await docTypesApi.update(spaceId, type.id, { workflow_enabled: nextEnabled });
      onUpdated();
      pushToast(nextEnabled ? '已启用该类型的工作流联动' : '已切换为仅属性模板', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '更新类型设置失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleCreateStage = async (type: ItemTypeDTO) => {
    const name = (newStageNameByType[type.id] ?? '').trim();
    if (!name || busy) return;
    setBusy(true);
    try {
      await lifecycleApi.createStage(spaceId, type.id, {
        name,
        slug: slugifyLifecycleName(name, 'stage'),
        color_token: newStageColorByType[type.id] ?? type.color_token,
        sort_order: (type.stages.length + 1) * 10,
      });
      setNewStageNameByType((m) => ({ ...m, [type.id]: '' }));
      onUpdated();
      pushToast(`已添加阶段「${name}」`, 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '添加阶段失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const openDeleteStage = async (type: ItemTypeDTO, stage: StageDTO) => {
    if (type.stages.length <= 1) {
      pushToast('每个条目类型至少需保留一个阶段', 'warn');
      return;
    }
    try {
      const usage = await lifecycleApi.stageUsage(spaceId, stage.id);
      const fallback = type.stages.find((s) => s.id !== stage.id);
      setTargetStageId(fallback?.id ?? '');
      setDelStage({ type, stage, usage });
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '无法读取阶段引用统计', 'danger');
    }
  };

  const confirmDeleteStage = async () => {
    if (!delStage || !targetStageId || busy) return;
    setBusy(true);
    try {
      const res = await lifecycleApi.deleteStage(spaceId, delStage.stage.id, {
        expected_config_version: delStage.usage.config_version,
        target_stage_id: targetStageId,
      });
      setDelStage(null);
      onUpdated();
      pushToast(`已删除阶段并迁移 ${res.affected_count} 条记录`, 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '删除阶段失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const openDeleteType = async (type: ItemTypeDTO) => {
    try {
      const usage = await lifecycleApi.typeUsage(spaceId, type.id);
      const other = itemTypes.find((t) => t.id !== type.id);
      setDelStrategy(other && usage.usage.total > 0 ? 'migrate_to_type' : 'demote_to_pool');
      setMigrateTypeId(other?.id ?? '');
      setFallbackStageId(other?.stages[0]?.id ?? '');
      setDelType({ type, usage });
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '无法读取类型引用统计', 'danger');
    }
  };

  const confirmDeleteType = async () => {
    if (!delType || busy) return;
    setBusy(true);
    try {
      const res = await lifecycleApi.deleteType(spaceId, delType.type.id, {
        expected_config_version: delType.usage.config_version,
        strategy: delStrategy,
        ...(delStrategy === 'migrate_to_type' ? { target_item_type_id: migrateTypeId, fallback_stage_id: fallbackStageId } : {}),
      });
      setDelType(null);
      onUpdated();
      pushToast(`已删除类型（影响 ${res.affected_count} 条记录）`, 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '删除类型失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const otherTypes = delType ? itemTypes.filter((t) => t.id !== delType.type.id) : [];
  const chosenTargetType = otherTypes.find((t) => t.id === migrateTypeId);

  return (
    <>
      <Dialog open={open} onOpenChange={(v) => !v && onClose()} title="文档类型、自定义字段与阶段配置" className="wb-wide-dialog">
        <div className="budde-dialog-body wb-lc-config-body">
          <form className="wb-card" onSubmit={handleCreateType}>
            <strong style={{ fontSize: '12.5px' }}>新建文档类型</strong>
            <div className="wb-lc-form-row">
              <input
                className="budde-input is-compact"
                placeholder="例如：技术方案 / 实验记录 / 日志"
                value={newTypeName}
                onChange={(e) => setNewTypeName(e.target.value)}
                style={{ flex: 1 }}
              />
              <Dropdown
                ariaLabel="选择类型颜色"
                trigger={
                  <span className="budde-btn is-compact">
                    <ColorDot token={newTypeColor} size={8} />
                    <span>颜色 ▾</span>
                  </span>
                }
                options={COLOR_TOKEN_OPTIONS.map((c) => ({ value: c.value, label: c.label, colorToken: c.value }))}
                onSelect={setNewTypeColor}
              />
              <input
                className="budde-input is-compact tnum"
                type="number"
                min={1}
                max={365}
                value={newTypeDays}
                onChange={(e) => setNewTypeDays(e.target.value)}
                style={{ width: '74px' }}
                title="默认回顾周期（天）"
              />
              <label style={{ display: 'inline-flex', alignItems: 'center', gap: '5px', fontSize: '11.5px', color: 'var(--text-2)', whiteSpace: 'nowrap' }}>
                <Switch label="关联工作流阶段" checked={newTypeWorkflow} onChange={setNewTypeWorkflow} />
                <span>联动工作流</span>
              </label>
              <button type="submit" className="budde-btn is-primary is-compact" disabled={busy || !newTypeName.trim()}>
                <Plus size={12} /> 新建
              </button>
            </div>
          </form>

          {itemTypes.map((type) => {
            const typeFields = getTypeFields(type);
            const pendingFieldType = newFieldTypeByType[type.id] ?? 'text';
            return (
            <div key={type.id} className="wb-card" style={{ gap: '10px' }}>
              <div className="wb-lc-type-head">
                <span style={{ display: 'inline-flex', alignItems: 'center', gap: '8px', flexWrap: 'wrap' }}>
                  <ColorDot token={type.color_token} size={9} />
                  <strong style={{ fontSize: '13px' }}>{type.name}</strong>
                  {type.is_default ? <span className="wb-badge is-ok">默认</span> : null}
                  {type.workflow_enabled && type.default_review_days ? <span className="wb-badge tnum">每 {type.default_review_days} 天回顾</span> : null}
                </span>
                <div style={{ display: 'inline-flex', alignItems: 'center', gap: '10px' }}>
                  <label style={{ display: 'inline-flex', alignItems: 'center', gap: '5px', fontSize: '11.5px', color: 'var(--text-2)' }}>
                    <Switch
                      label={`联动工作流 ${type.name}`}
                      checked={Boolean(type.workflow_enabled)}
                      disabled={busy}
                      onChange={(next) => void handleToggleTypeWorkflow(type, next)}
                    />
                    <span>联动工作流</span>
                  </label>
                  <button
                    type="button"
                    className="budde-btn is-danger is-compact"
                    disabled={busy}
                    onClick={() =>
                      config?.lifecycle_enabled
                        ? void openDeleteType(type)
                        : void docTypesApi.remove(spaceId, type.id).then(() => {
                            onUpdated();
                            pushToast('已删除文档类型', 'ok');
                          }).catch((err) => pushToast(err instanceof Error ? err.message : '删除失败', 'danger'))
                    }
                  >
                    <Trash2 size={11} /> 删除类型
                  </button>
                </div>
              </div>

              <div style={{ display: 'flex', flexDirection: 'column', gap: '6px', padding: '8px 10px', borderRadius: 'var(--r-sm)', background: 'var(--bg-subtle)', border: '1px solid var(--border)' }}>
                <div style={{ fontSize: '11.5px', fontWeight: 600, color: 'var(--text-2)' }}>自定义属性字段</div>
                {typeFields.length === 0 ? (
                  <div style={{ fontSize: '11.5px', color: 'var(--text-3-aa)' }}>暂无自定义字段，可直接在下方添加。</div>
                ) : (
                  <div style={{ display: 'flex', flexWrap: 'wrap', gap: '6px' }}>
                    {typeFields.map((cf, idx) => (
                      <span key={cf.key} className="wb-lc-stage-chip">
                        <span>{cf.label}</span>
                        <small>{cf.key} · {FIELD_TYPE_LABELS.find((x) => x.value === cf.type)?.label ?? cf.type}</small>
                        <button
                          type="button"
                          className="budde-icon-btn"
                          style={{ width: '18px', height: '18px', fontSize: '12px' }}
                          aria-label={`移除字段 ${cf.label}`}
                          disabled={busy}
                          onClick={() => void handleSaveFields(type, typeFields.filter((_, i) => i !== idx))}
                        >
                          ×
                        </button>
                      </span>
                    ))}
                  </div>
                )}
                <div className="wb-lc-form-row" style={{ flexWrap: 'wrap' }}>
                  <input
                    className="budde-input is-compact"
                    placeholder="字段名（如 负责人）"
                    value={newFieldLabelByType[type.id] ?? ''}
                    onChange={(e) => setNewFieldLabelByType((m) => ({ ...m, [type.id]: e.target.value }))}
                    style={{ width: '130px' }}
                  />
                  <input
                    className="budde-input is-compact"
                    placeholder="键名（如 owner）"
                    value={newFieldKeyByType[type.id] ?? ''}
                    onChange={(e) => setNewFieldKeyByType((m) => ({ ...m, [type.id]: e.target.value }))}
                    style={{ width: '120px' }}
                  />
                  <select
                    className="wb-code-lang-select"
                    aria-label={`字段类型 ${type.name}`}
                    value={pendingFieldType}
                    onChange={(e) => setNewFieldTypeByType((m) => ({ ...m, [type.id]: e.target.value as CustomFieldType }))}
                  >
                    {FIELD_TYPE_LABELS.map((opt) => (
                      <option key={opt.value} value={opt.value}>{opt.label}</option>
                    ))}
                  </select>
                  {pendingFieldType === 'select' ? (
                    <input
                      className="budde-input is-compact"
                      placeholder="选项，逗号分隔（如 P0,P1,P2）"
                      value={newFieldOptsByType[type.id] ?? ''}
                      onChange={(e) => setNewFieldOptsByType((m) => ({ ...m, [type.id]: e.target.value }))}
                      style={{ flex: 1, minWidth: '160px' }}
                    />
                  ) : null}
                  <button
                    type="button"
                    className="budde-btn is-compact"
                    disabled={busy || !(newFieldLabelByType[type.id] ?? '').trim()}
                    onClick={() => void handleAddField(type)}
                  >
                    <Save size={11} /> 添加字段
                  </button>
                </div>
              </div>

              {config?.lifecycle_enabled && type.workflow_enabled ? (
                <>
                  <div className="wb-lc-stage-list">
                    {[...type.stages]
                      .sort((a, b) => a.sort_order - b.sort_order)
                      .map((st) => (
                        <div key={st.id} className="wb-lc-stage-chip">
                          <ColorDot token={st.color_token} size={7} />
                          <span>{st.name}</span>
                          {st.is_initial ? <small>初始</small> : null}
                          <button
                            type="button"
                            className="budde-icon-btn"
                            style={{ width: '20px', height: '20px', fontSize: '13px' }}
                            aria-label={`删除阶段 ${st.name}`}
                            onClick={() => void openDeleteStage(type, st)}
                          >
                            ×
                          </button>
                        </div>
                      ))}
                  </div>

                  <div className="wb-lc-form-row">
                    <input
                      className="budde-input is-compact"
                      placeholder="新阶段名称…"
                      value={newStageNameByType[type.id] ?? ''}
                      onChange={(e) => setNewStageNameByType((m) => ({ ...m, [type.id]: e.target.value }))}
                      style={{ flex: 1 }}
                    />
                    <Dropdown
                      ariaLabel="新阶段颜色"
                      trigger={
                        <span className="budde-btn is-compact">
                          <ColorDot token={newStageColorByType[type.id] ?? type.color_token} size={7} />
                          <span>▾</span>
                        </span>
                      }
                      options={COLOR_TOKEN_OPTIONS.map((c) => ({ value: c.value, label: c.label, colorToken: c.value }))}
                      onSelect={(val) => setNewStageColorByType((m) => ({ ...m, [type.id]: val }))}
                    />
                    <button
                      type="button"
                      className="budde-btn is-compact"
                      disabled={busy || !(newStageNameByType[type.id] ?? '').trim()}
                      onClick={() => void handleCreateStage(type)}
                    >
                      + 添加阶段
                    </button>
                  </div>
                </>
              ) : type.workflow_enabled ? (
                <div style={{ fontSize: '11.5px', color: 'var(--text-3-aa)', padding: '2px 2px 0' }}>
                  开启当前空间的「正交生命周期工作流」后即可配置该类型的看板阶段
                </div>
              ) : null}
            </div>
            );
          })}
        </div>
        <div className="budde-dialog-footer">
          <button type="button" className="budde-btn" onClick={onClose}>完成</button>
        </div>
      </Dialog>

      {/* Atomic Stage Delete Migration Dialog */}
      <Dialog open={delStage !== null} onOpenChange={(v) => !v && setDelStage(null)} title="删除阶段与迁移确认">
        {delStage ? (
          <>
            <div className="budde-dialog-body">
              <div className="wb-card tnum" style={{ fontSize: '12px' }}>
                阶段「<strong>{delStage.stage.name}</strong>」当前引用：
                活跃 {delStage.usage.usage.active} · 暂停 {delStage.usage.usage.paused} · 完成 {delStage.usage.usage.done} · 已归档 {delStage.usage.usage.archived_previous} · 回收站 {delStage.usage.usage.trashed}
              </div>
              <div className="auth-field">
                <span className="auth-label">将所有引用原子迁移至目标阶段</span>
                <Dropdown
                  ariaLabel="选择目标阶段"
                  trigger={
                    <span className="budde-btn" style={{ width: '100%', justifyContent: 'space-between' }}>
                      <span>{delStage.type.stages.find((s) => s.id === targetStageId)?.name ?? '请选择'}</span>
                      <span>▾</span>
                    </span>
                  }
                  options={delStage.type.stages
                    .filter((s) => s.id !== delStage.stage.id)
                    .map((s) => ({ value: s.id, label: s.name, colorToken: s.color_token }))}
                  onSelect={setTargetStageId}
                />
              </div>
            </div>
            <div className="budde-dialog-footer">
              <button type="button" className="budde-btn" autoFocus onClick={() => setDelStage(null)}>取消</button>
              <button type="button" className="budde-btn is-danger" disabled={busy || !targetStageId} onClick={() => void confirmDeleteStage()}>
                确认迁移并删除
              </button>
            </div>
          </>
        ) : null}
      </Dialog>

      {/* Atomic ItemType Delete Strategy Dialog */}
      <Dialog open={delType !== null} onOpenChange={(v) => !v && setDelType(null)} title="删除条目类型策略">
        {delType ? (
          <>
            <div className="budde-dialog-body">
              <div className="wb-card tnum" style={{ fontSize: '12px' }}>
                类型「<strong>{delType.type.name}</strong>」总引用：<strong>{delType.usage.usage.total}</strong>
                （想法池 {delType.usage.usage.pool} · 活跃 {delType.usage.usage.active} · 暂停 {delType.usage.usage.paused} · 完成 {delType.usage.usage.done} · 归档 {delType.usage.usage.archived_previous + delType.usage.usage.archived_pool}）
              </div>

              <div className="wb-mode-switch" role="group" aria-label="删除迁移策略">
                {otherTypes.length > 0 ? (
                  <button
                    type="button"
                    className={`wb-mode-btn ${delStrategy === 'migrate_to_type' ? 'is-active' : ''}`}
                    onClick={() => setDelStrategy('migrate_to_type')}
                  >
                    迁至其他类型
                  </button>
                ) : null}
                <button
                  type="button"
                  className={`wb-mode-btn ${delStrategy === 'demote_to_pool' ? 'is-active' : ''}`}
                  onClick={() => setDelStrategy('demote_to_pool')}
                >
                  降级回想法池
                </button>
                <button
                  type="button"
                  className={`wb-mode-btn ${delStrategy === 'detach_lifecycle' ? 'is-active' : ''}`}
                  onClick={() => setDelStrategy('detach_lifecycle')}
                >
                  退出工作流
                </button>
              </div>

              {delStrategy === 'migrate_to_type' && otherTypes.length > 0 ? (
                <div className="wb-lc-form-row">
                  <div className="auth-field" style={{ flex: 1 }}>
                    <span className="auth-label">目标类型</span>
                    <Dropdown
                      ariaLabel="目标类型"
                      trigger={
                        <span className="budde-btn is-compact" style={{ width: '100%', justifyContent: 'space-between' }}>
                          <span>{chosenTargetType?.name ?? '选择类型'}</span>
                          <span>▾</span>
                        </span>
                      }
                      options={otherTypes.map((t) => ({ value: t.id, label: t.name, colorToken: t.color_token }))}
                      onSelect={(val) => {
                        setMigrateTypeId(val);
                        const next = otherTypes.find((t) => t.id === val);
                        setFallbackStageId(next?.stages[0]?.id ?? '');
                      }}
                    />
                  </div>
                  <div className="auth-field" style={{ flex: 1 }}>
                    <span className="auth-label">兜底阶段</span>
                    <Dropdown
                      ariaLabel="兜底阶段"
                      trigger={
                        <span className="budde-btn is-compact" style={{ width: '100%', justifyContent: 'space-between' }}>
                          <span>{chosenTargetType?.stages.find((s) => s.id === fallbackStageId)?.name ?? '选择阶段'}</span>
                          <span>▾</span>
                        </span>
                      }
                      options={(chosenTargetType?.stages ?? []).map((s) => ({ value: s.id, label: s.name, colorToken: s.color_token }))}
                      onSelect={setFallbackStageId}
                    />
                  </div>
                </div>
              ) : null}
            </div>
            <div className="budde-dialog-footer">
              <button type="button" className="budde-btn" autoFocus onClick={() => setDelType(null)}>取消</button>
              <button
                type="button"
                className="budde-btn is-danger"
                disabled={busy || (delStrategy === 'migrate_to_type' && (!migrateTypeId || !fallbackStageId))}
                onClick={() => void confirmDeleteType()}
              >
                确认执行
              </button>
            </div>
          </>
        ) : null}
      </Dialog>
    </>
  );
}
