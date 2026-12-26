import { describe, expect, it } from 'vitest';
import {
  buildNormalizedTree,
  compareSiblingNodes,
  computeDropPosition,
  flattenVisibleTree,
  isDescendant,
} from '../../src/features/tree/treeUtils.ts';
import type { TreeNodeSummary } from '../../src/shared/api/types.ts';

function makeNode(id: string, parentId: string | null, sortOrder: string, title: string, hasChildren = false): TreeNodeSummary {
  return {
    id,
    space_id: '01JQX7000000000000000000SP',
    parent_id: parentId,
    node_kind: 'markdown',
    doc_type: 'document',
    title,
    slug: title.toLowerCase().replace(/\s+/g, '-'),
    icon: null,
    sort_order: sortOrder,
    current_revision: 1,
    has_children: hasChildren,
    lifecycle_badge: null,
    has_unread_agent_activity: false,
    updated_at: '2026-12-25T00:00:00Z',
  };
}

describe('treeUtils', () => {
  it('orders siblings by strict ASCII sort_order then ULID tie-breaker', () => {
    const a = makeNode('01JQX70000000000000000000A', null, 'a0', 'First');
    const b = makeNode('01JQX70000000000000000000B', null, 'a0', 'Second');
    const c = makeNode('01JQX70000000000000000000C', null, 'Z9', 'BeforeLowercase');
    expect([b, a, c].sort(compareSiblingNodes).map((n) => n.title)).toEqual([
      'BeforeLowercase',
      'First',
      'Second',
    ]);
  });

  it('flattens 5000 nodes cleanly and caps visualDepth at 5', () => {
    const items: TreeNodeSummary[] = [];
    // Build a 10-level deep chain to verify visualDepth cap
    let prev: string | null = null;
    const expanded = new Set<string>();
    for (let i = 0; i < 10; i++) {
      const id = `01DEEP0000000000000000000${i}`;
      items.push(makeNode(id, prev, `a${i}`, `Depth ${i}`, i < 9));
      expanded.add(id);
      prev = id;
    }
    // Add 4990 flat siblings under root
    for (let i = 0; i < 4990; i++) {
      items.push(makeNode(`01FLAT${String(i).padStart(20, '0')}`, null, `b${String(i).padStart(4, '0')}`, `Doc ${i}`));
    }
    const idx = buildNormalizedTree('01SP', items, items.length);
    const rows = flattenVisibleTree(idx, expanded, null, '');
    expect(rows.length).toBe(5000);
    const deepest = rows.find((r) => r.node.title === 'Depth 9')!;
    expect(deepest.relativeDepth).toBe(9);
    expect(deepest.visualDepth).toBe(5);
    expect(deepest.isCapped).toBe(true);
  });

  it('computes 25/50/25% drop zones accurately', () => {
    expect(computeDropPosition(105, 100, 40)).toBe('before');
    expect(computeDropPosition(120, 100, 40)).toBe('inside');
    expect(computeDropPosition(135, 100, 40)).toBe('after');
  });

  it('prevents moving a node into itself or any descendant', () => {
    const items = [
      makeNode('N1', null, 'a0', 'Root', true),
      makeNode('N2', 'N1', 'a0', 'Child', true),
      makeNode('N3', 'N2', 'a0', 'Grandchild', false),
      makeNode('N4', null, 'a1', 'Sibling', false),
    ];
    const idx = buildNormalizedTree('SP', items, items.length);
    expect(isDescendant(idx, 'N1', 'N1')).toBe(true);
    expect(isDescendant(idx, 'N1', 'N3')).toBe(true);
    expect(isDescendant(idx, 'N1', 'N4')).toBe(false);
    expect(isDescendant(idx, 'N3', 'N1')).toBe(false);
  });
});
