import type { ItemTypeDTO, LifecycleStatus, NodeLifecycleDTO, ReviewMode } from '../../shared/api/types';
import { CANONICAL_COLOR_TOKENS, normalizeColorToken } from '../../shared/utils/colorToken';

export const STATUS_LABELS: Record<LifecycleStatus, string> = {
  pool: '想法池',
  active: '进行中',
  paused: '已暂停',
  done: '已完成',
  archived: '已归档',
};

export const REVIEW_MODE_LABELS: Record<ReviewMode, string> = {
  inherit: '继承类型默认',
  custom: '自定义周期',
  disabled: '关闭回顾提醒',
};

export const COLOR_TOKEN_OPTIONS = CANONICAL_COLOR_TOKENS.map((short) => ({
  value: `accent-${short}`,
  short,
  label:
    short === 'blue' ? '蓝' :
    short === 'teal' ? '青' :
    short === 'green' ? '绿' :
    short === 'amber' ? '琥珀' :
    short === 'orange' ? '橙' :
    short === 'rose' ? '玫红' :
    short === 'purple' ? '紫' : '灰蓝',
}));

export function formatOverdueLabel(item: Pick<NodeLifecycleDTO, 'needs_review' | 'overdue_days' | 'status'>): string {
  if (item.status !== 'active' || !item.needs_review) return '';
  if (item.overdue_days > 0) return `逾期 ${item.overdue_days} 天`;
  return '待回顾';
}

export function slugifyLifecycleName(name: string, fallback = 'item'): string {
  const cleaned = name
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9-]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 36);
  if (/^[a-z0-9][a-z0-9-]{0,39}$/.test(cleaned)) return cleaned;
  return `${fallback}-${Math.abs(hashCode(name)).toString(36).slice(0, 6)}`;
}

function hashCode(str: string): number {
  let h = 0;
  for (let i = 0; i < str.length; i++) {
    h = (Math.imul(31, h) + str.charCodeAt(i)) | 0;
  }
  return h;
}

export interface StageColumn {
  stageId: string;
  name: string;
  colorToken: string;
  sortOrder: number;
  items: NodeLifecycleDTO[];
}

export function groupItemsByStage(itemType: ItemTypeDTO | null, items: NodeLifecycleDTO[]): StageColumn[] {
  if (!itemType) return [];
  const sortedStages = [...itemType.stages].sort((a, b) => a.sort_order - b.sort_order);
  const map = new Map<string, StageColumn>();
  for (const st of sortedStages) {
    map.set(st.id, {
      stageId: st.id,
      name: st.name,
      colorToken: normalizeColorToken(st.color_token),
      sortOrder: st.sort_order,
      items: [],
    });
  }
  for (const it of items) {
    if (it.item_type?.id !== itemType.id) continue;
    const sid = it.stage?.id;
    if (sid && map.has(sid)) {
      map.get(sid)!.items.push(it);
    }
  }
  return Array.from(map.values());
}
