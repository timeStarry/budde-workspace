import type { TreeNodeSummary } from '../../shared/api/types';

export const ROOT_KEY = '__ROOT__';

export interface NormalizedTreeIndex {
  spaceId: string;
  nodesById: Record<string, TreeNodeSummary>;
  childrenByParent: Record<string, string[]>;
  totalActiveCount: number;
}

export interface VisibleTreeRow {
  id: string;
  node: TreeNodeSummary;
  relativeDepth: number;
  visualDepth: number;
  isCapped: boolean;
  hasChildren: boolean;
  isExpanded: boolean;
}

/** Strict ASCII Base62 fractional-index comparator with ULID tie-breaker. */
export function compareSiblingNodes(a: TreeNodeSummary, b: TreeNodeSummary): number {
  if (a.sort_order !== b.sort_order) {
    return a.sort_order < b.sort_order ? -1 : 1;
  }
  return a.id < b.id ? -1 : a.id > b.id ? 1 : 0;
}

export function buildNormalizedTree(
  spaceId: string,
  items: TreeNodeSummary[],
  totalActiveCount: number
): NormalizedTreeIndex {
  const nodesById: Record<string, TreeNodeSummary> = {};
  const buckets: Record<string, TreeNodeSummary[]> = {};

  for (const item of items) {
    nodesById[item.id] = item;
    const key = item.parent_id ?? ROOT_KEY;
    if (!buckets[key]) buckets[key] = [];
    buckets[key]!.push(item);
  }

  const childrenByParent: Record<string, string[]> = {};
  for (const [key, list] of Object.entries(buckets)) {
    list.sort(compareSiblingNodes);
    childrenByParent[key] = list.map((n) => n.id);
  }

  return { spaceId, nodesById, childrenByParent, totalActiveCount };
}

/**
 * Flattens visible tree rows for virtualized rendering.
 * Caps visualDepth at 5 (1-based level 6) so 248px panel keeps titles legible.
 */
export function flattenVisibleTree(
  index: NormalizedTreeIndex,
  expandedIds: Set<string>,
  focusedRootId: string | null,
  filterQuery: string
): VisibleTreeRow[] {
  const q = filterQuery.trim().toLowerCase();
  const visibleMatchIds = new Set<string>();

  if (q) {
    for (const node of Object.values(index.nodesById)) {
      if (node.title.toLowerCase().includes(q) || node.slug.toLowerCase().includes(q)) {
        visibleMatchIds.add(node.id);
        let cur = node.parent_id;
        let guard = 0;
        while (cur && guard++ < 40) {
          visibleMatchIds.add(cur);
          cur = index.nodesById[cur]?.parent_id ?? null;
        }
      }
    }
  }

  const out: VisibleTreeRow[] = [];
  const startKey = focusedRootId && index.nodesById[focusedRootId] ? focusedRootId : ROOT_KEY;

  const walk = (parentKey: string, depth: number) => {
    const childIds = index.childrenByParent[parentKey] ?? [];
    for (const cid of childIds) {
      if (q && !visibleMatchIds.has(cid)) continue;
      const node = index.nodesById[cid];
      if (!node) continue;
      const hasChildren = (index.childrenByParent[cid]?.length ?? 0) > 0 || node.has_children;
      const isExpanded = q ? true : expandedIds.has(cid);
      const visualDepth = Math.min(depth, 5);
      out.push({
        id: cid,
        node,
        relativeDepth: depth,
        visualDepth,
        isCapped: depth >= 5,
        hasChildren,
        isExpanded,
      });
      if (isExpanded && hasChildren) {
        walk(cid, depth + 1);
      }
    }
  };

  walk(startKey, 0);
  return out;
}

/** 25% / 50% / 25% pointer drop zone calculation. */
export function computeDropPosition(
  clientY: number,
  rectTop: number,
  rectHeight: number
): 'before' | 'inside' | 'after' {
  if (rectHeight <= 0) return 'inside';
  const ratio = (clientY - rectTop) / rectHeight;
  if (ratio < 0.25) return 'before';
  if (ratio > 0.75) return 'after';
  return 'inside';
}

/** Returns true if candidateId is equal to ancestorId or descends from it. */
export function isDescendant(
  index: NormalizedTreeIndex,
  ancestorId: string,
  candidateId: string
): boolean {
  if (ancestorId === candidateId) return true;
  let cur: string | null = candidateId;
  let guard = 0;
  while (cur && guard++ < 40) {
    if (cur === ancestorId) return true;
    cur = index.nodesById[cur]?.parent_id ?? null;
  }
  return false;
}
