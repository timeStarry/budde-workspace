import { create } from 'zustand';

interface TreeUiState {
  expandedBySpace: Record<string, string[]>;
  focusedRootBySpace: Record<string, string | null>;
  filterQuery: string;
  activeLeftView: 'tree' | 'trash';
  toggleExpanded: (spaceId: string, nodeId: string) => void;
  setExpanded: (spaceId: string, nodeId: string, expanded: boolean) => void;
  setFocusedRoot: (spaceId: string, nodeId: string | null) => void;
  setFilterQuery: (q: string) => void;
  setActiveLeftView: (view: 'tree' | 'trash') => void;
}

export const useTreeUiStore = create<TreeUiState>((set) => ({
  expandedBySpace: {},
  focusedRootBySpace: {},
  filterQuery: '',
  activeLeftView: 'tree',

  toggleExpanded: (spaceId, nodeId) =>
    set((s) => {
      const cur = new Set(s.expandedBySpace[spaceId] ?? []);
      if (cur.has(nodeId)) cur.delete(nodeId);
      else cur.add(nodeId);
      return { expandedBySpace: { ...s.expandedBySpace, [spaceId]: Array.from(cur) } };
    }),

  setExpanded: (spaceId, nodeId, expanded) =>
    set((s) => {
      const cur = new Set(s.expandedBySpace[spaceId] ?? []);
      if (expanded) cur.add(nodeId);
      else cur.delete(nodeId);
      return { expandedBySpace: { ...s.expandedBySpace, [spaceId]: Array.from(cur) } };
    }),

  setFocusedRoot: (spaceId, nodeId) =>
    set((s) => ({ focusedRootBySpace: { ...s.focusedRootBySpace, [spaceId]: nodeId } })),

  setFilterQuery: (q) => set({ filterQuery: q }),
  setActiveLeftView: (view) => set({ activeLeftView: view }),
}));
