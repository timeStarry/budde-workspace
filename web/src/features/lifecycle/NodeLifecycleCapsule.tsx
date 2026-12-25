import { useState } from 'react';
import { CheckCircle2, Pin, PlusCircle } from 'lucide-react';
import { lifecycleApi } from '../../shared/api/endpoints';
import type { ItemTypeDTO, LifecycleStatus, NodeDetail, NodeLifecycleDTO } from '../../shared/api/types';
import { ColorDot, Dropdown, type DropdownOption } from '../../shared/ui/Primitives';
import { useToastStore } from '../../shared/ui/Toast';
import { formatOverdueLabel, STATUS_LABELS } from './lifecycleUtils';

/**
 * Inline 38px doc-bar lifecycle capsule (PRD-03 §3.1).
 * Rendered ONLY when active space has enabled_modules.lifecycle === true.
 */
export function NodeLifecycleCapsule({
  node,
  itemTypes,
  onChanged,
}: {
  node: NodeDetail;
  itemTypes: ItemTypeDTO[];
  onChanged: (next: NodeLifecycleDTO | null) => void;
}) {
  const pushToast = useToastStore((s) => s.push);
  const [busy, setBusy] = useState(false);
  const lc = node.lifecycle;
  const defaultType = itemTypes.find((t) => t.is_default) ?? itemTypes[0] ?? null;
  const initialStage = (t: ItemTypeDTO) => t.stages.find((s) => s.is_initial) ?? t.stages[0] ?? null;

  const enroll = async (status: 'pool' | 'active') => {
    setBusy(true);
    try {
      const stage = status === 'active' && defaultType ? initialStage(defaultType) : null;
      const next = await lifecycleApi.enroll(node.id, {
        status,
        item_type_id: status === 'active' ? defaultType?.id ?? null : defaultType?.id ?? null,
        stage_id: stage?.id ?? null,
      });
      onChanged(next);
      pushToast(status === 'pool' ? '已纳入想法池' : '已激活进入工作流', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '操作失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  if (!lc) {
    return (
      <Dropdown
        ariaLabel="纳入工作流"
        align="end"
        trigger={
          <span className="wb-capsule-btn" aria-disabled={busy}>
            <PlusCircle size={12} />
            <span>纳入工作流</span>
          </span>
        }
        options={[
          { value: 'pool', label: '加入想法池', description: '先沉淀灵感，暂不分配阶段' },
          ...(defaultType && initialStage(defaultType)
            ? [{ value: 'active', label: `直接激活（${defaultType.name}）`, description: initialStage(defaultType)?.name }]
            : []),
        ]}
        onSelect={(val) => {
          if (!busy) void enroll(val as 'pool' | 'active');
        }}
      />
    );
  }

  const curType = itemTypes.find((t) => t.id === lc.item_type?.id) ?? defaultType;
  const overdue = formatOverdueLabel(lc);

  const handleAction = async (val: string) => {
    if (busy) return;
    setBusy(true);
    try {
      if (val === 'detach') {
        await lifecycleApi.detach(node.id, lc.lifecycle_version);
        onChanged(null);
        pushToast('已退出工作流（保留原文档）', 'ok');
        return;
      }
      if (val === 'restore') {
        const next = await lifecycleApi.restore(node.id, {
          expected_lifecycle_version: lc.lifecycle_version,
          mode: 'previous',
        });
        onChanged(next);
        pushToast('已恢复至归档前状态', 'ok');
        return;
      }
      if (val.startsWith('stage:')) {
        const stageId = val.slice(6);
        const next = await lifecycleApi.updateNode(node.id, {
          expected_lifecycle_version: lc.lifecycle_version,
          stage_id: stageId,
          status: lc.status === 'pool' ? 'active' : lc.status,
          item_type_id: curType?.id ?? null,
        });
        onChanged(next);
        return;
      }
      if (val.startsWith('status:')) {
        const nextStatus = val.slice(7) as LifecycleStatus;
        const stage = nextStatus === 'active' && !lc.stage && curType ? initialStage(curType) : null;
        const next = await lifecycleApi.updateNode(node.id, {
          expected_lifecycle_version: lc.lifecycle_version,
          status: nextStatus,
          ...(nextStatus === 'active' && curType && !lc.stage ? { item_type_id: curType.id, stage_id: stage?.id ?? null } : {}),
        });
        onChanged(next);
      }
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '更新状态失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const options: DropdownOption[] = [];
  if (lc.status === 'archived') {
    options.push({ value: 'restore', label: '恢复至归档前状态' });
  } else {
    if (curType && (lc.status === 'active' || lc.status === 'paused' || lc.status === 'pool')) {
      for (const st of [...curType.stages].sort((a, b) => a.sort_order - b.sort_order)) {
        options.push({
          value: `stage:${st.id}`,
          label: `阶段 · ${st.name}`,
          colorToken: st.color_token,
          description: lc.stage?.id === st.id ? '当前' : undefined,
        });
      }
    }
    if (lc.status !== 'active') options.push({ value: 'status:active', label: '转为进行中' });
    if (lc.status === 'active') options.push({ value: 'status:paused', label: '暂停推进' });
    if (lc.status === 'active' || lc.status === 'paused') options.push({ value: 'status:done', label: '标记完成' });
    options.push({ value: 'status:archived', label: '归档' });
  }
  options.push({ value: 'detach', label: '退出工作流', description: '不删除文档内容', danger: true });

  const handleCheckin = async () => {
    if (busy) return;
    setBusy(true);
    try {
      const next = await lifecycleApi.reviewCheckin(node.id, lc.lifecycle_version, '已查阅回顾');
      onChanged(next);
      pushToast('已完成回顾打卡', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '打卡失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleTogglePin = async () => {
    if (busy) return;
    setBusy(true);
    try {
      const next = await lifecycleApi.updateNode(node.id, {
        expected_lifecycle_version: lc.lifecycle_version,
        is_pinned: !lc.is_pinned,
      });
      onChanged(next);
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '置顶更新失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const label =
    lc.status === 'active' && lc.stage
      ? `${lc.item_type?.name ? `${lc.item_type.name} · ` : ''}${lc.stage.name}`
      : STATUS_LABELS[lc.status];

  return (
    <div className="wb-capsule-group">
      <Dropdown
        ariaLabel="切换工作流状态"
        align="end"
        trigger={
          <span className="wb-capsule-btn is-enrolled">
            <ColorDot token={lc.stage?.color_token ?? lc.item_type?.color_token ?? 'slate'} size={7} />
            <span>{label}</span>
          </span>
        }
        options={options}
        onSelect={(val) => void handleAction(val)}
      />
      {overdue ? (
        <button type="button" className="wb-capsule-btn is-warn" disabled={busy} onClick={() => void handleCheckin()} title="点击打卡回顾">
          <CheckCircle2 size={11} />
          <span>{overdue}</span>
        </button>
      ) : null}
      <button
        type="button"
        className={`budde-icon-btn ${lc.is_pinned ? 'is-active' : ''}`}
        style={{ width: '24px', height: '24px' }}
        aria-label={lc.is_pinned ? '取消置顶' : '置顶工作流条目'}
        title={lc.is_pinned ? '取消置顶' : '置顶'}
        disabled={busy}
        onClick={() => void handleTogglePin()}
      >
        <Pin size={12} />
      </button>
    </div>
  );
}
