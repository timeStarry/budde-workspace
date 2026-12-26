import { describe, expect, it } from 'vitest';
import type { ItemTypeDTO, NodeLifecycleDTO } from '../../shared/api/types';
import { formatOverdueLabel, groupItemsByStage, slugifyLifecycleName } from './lifecycleUtils';

const mockType: ItemTypeDTO = {
  id: 'type1',
  space_id: 'sp1',
  slug: 'note',
  name: '笔记',
  color_token: 'accent-blue',
  icon: 'file',
  default_review_days: 7,
  sort_order: 10,
  is_default: true,
  workflow_enabled: true,
  custom_fields: [],
  stages: [
    { id: 'st-2', space_id: 'sp1', item_type_id: 'type1', slug: 'draft', name: '撰写中', color_token: 'accent-teal', sort_order: 20, is_initial: false },
    { id: 'st-1', space_id: 'sp1', item_type_id: 'type1', slug: 'todo', name: '待开始', color_token: 'accent-slate', sort_order: 10, is_initial: true },
  ],
};

function makeItem(id: string, stageId: string, status: NodeLifecycleDTO['status'] = 'active'): NodeLifecycleDTO {
  return {
    node_id: id,
    space_id: 'sp1',
    title: `Node ${id}`,
    child_count: 0,
    status,
    entry_presentation: 'expanded',
    item_type: { id: 'type1', slug: 'note', name: '笔记', color_token: 'accent-blue' },
    stage: { id: stageId, slug: 's', name: 'Stage', color_token: 'accent-teal' },
    is_pinned: false,
    pinned_at: null,
    review_mode: 'inherit',
    review_days_override: null,
    effective_review_days: 7,
    last_reviewed_at: '2026-12-25T00:00:00Z',
    next_review_due_at: null,
    needs_review: false,
    overdue_days: 0,
    entered_stage_at: null,
    completed_at: null,
    archived_at: null,
    lifecycle_version: 1,
    enrolled_at: '2026-12-25T00:00:00Z',
    updated_at: '2026-12-25T00:00:00Z',
  };
}

describe('lifecycleUtils', () => {
  it('formats overdue labels only for active items needing review', () => {
    expect(formatOverdueLabel({ status: 'active', needs_review: true, overdue_days: 3 })).toBe('逾期 3 天');
    expect(formatOverdueLabel({ status: 'active', needs_review: true, overdue_days: 0 })).toBe('待回顾');
    expect(formatOverdueLabel({ status: 'paused', needs_review: true, overdue_days: 5 })).toBe('');
    expect(formatOverdueLabel({ status: 'active', needs_review: false, overdue_days: 0 })).toBe('');
  });

  it('groups items into sorted stage columns', () => {
    const cols = groupItemsByStage(mockType, [makeItem('n1', 'st-2'), makeItem('n2', 'st-1'), makeItem('n3', 'st-2')]);
    expect(cols.map((c) => c.stageId)).toEqual(['st-1', 'st-2']);
    expect(cols[0]?.items.map((i) => i.node_id)).toEqual(['n2']);
    expect(cols[1]?.items.map((i) => i.node_id)).toEqual(['n1', 'n3']);
  });

  it('slugifies non-ASCII names into valid backend slugs', () => {
    expect(slugifyLifecycleName('Research Track')).toBe('research-track');
    expect(slugifyLifecycleName('深度研究', 'type')).toMatch(/^[a-z0-9][a-z0-9-]{0,39}$/);
  });
});
