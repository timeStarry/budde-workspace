import { create } from 'zustand';

const STORAGE_KEY = 'budde:tree-ui:v1';

interface PersistedTreeUi {
  expandedBySpace: Record<string, string[]>;
  pinnedBySpace: Record<string, string[]>;
}

function loadPersisted(): PersistedTreeUi {
  if (typeof localStorage === 'undefined') {
    return { expandedBySpace: {}, pinnedBySpace: {} };
  }
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return { expandedBySpace: {}, pinnedBySpace: {} };
    const parsed = JSON.parse(raw) as Partial<PersistedTreeUi>;
    return {
      expandedBySpace:
        parsed.expandedBySpace && typeof parsed.expandedBySpace === 'object' ? parsed.expandedBySpace : {},
      pinnedBySpace:
        parsed.pinnedBySpace && typeof parsed.pinnedBySpace === 'object' ? parsed.pinnedBySpace : {},
    };
  } catch {
    return { expandedBySpace: {}, pinnedBySpace: {} };
  }
}

function savePersisted(data: PersistedTreeUi) {
  if (typeof localStorage === 'undefined') return;
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(data));
  } catch {
    // ignore storage quota errors
  }
}

interface TreeUiState extends PersistedTreeUi {
  focusedRootBySpace: Record<string, string | null>;
  filterQuery: string;
  activeLeftView: 'tree' | 'trash';
  toggleExpanded: (spaceId: string, nodeId: string) => void;
  setExpanded: (spaceId: string, nodeId: string, expanded: boolean) => void;
  expandAll: (spaceId: string, nodeIds: string[]) => void;
  collapseAll: (spaceId: string) => void;
  expandAncestors: (spaceId: string, ancestorIds: string[]) => void;
  togglePinned: (spaceId: string, nodeId: string) => void;
  unpinNode: (spaceId: string, nodeId: string) => void;
  setFocusedRoot: (spaceId: string, nodeId: string | null) => void;
  setFilterQuery: (q: string) => void;
  setActiveLeftView: (view: 'tree' | 'trash') => void;
}

const initial = loadPersisted();

export const useTreeUiStore = create<TreeUiState>((set, get) => {
  const persist = () => {
    const s = get();
    savePersisted({
      expandedBySpace: s.expandedBySpace,
      pinnedBySpace: s.pinnedBySpace,
    });
  };

  return {
    expandedBySpace: initial.expandedBySpace,
    pinnedBySpace: initial.pinnedBySpace,
    focusedRootBySpace: {},
    filterQuery: '',
    activeLeftView: 'tree',

    toggleExpanded: (spaceId, nodeId) => {
      set((s) => {
        const cur = new Set(s.expandedBySpace[spaceId] ?? []);
        if (cur.has(nodeId)) cur.delete(nodeId);
        else cur.add(nodeId);
        return { expandedBySpace: { ...s.expandedBySpace, [spaceId]: Array.from(cur) } };
      });
      persist();
    },

    setExpanded: (spaceId, nodeId, expanded) => {
      set((s) => {
        const cur = new Set(s.expandedBySpace[spaceId] ?? []);
        if (expanded) cur.add(nodeId);
        else cur.delete(nodeId);
        return { expandedBySpace: { ...s.expandedBySpace, [spaceId]: Array.from(cur) } };
      });
      persist();
    },

    expandAll: (spaceId, nodeIds) => {
      set((s) => ({
        expandedBySpace: { ...s.expandedBySpace, [spaceId]: Array.from(new Set(nodeIds)) },
      }));
      persist();
    },

    collapseAll: (spaceId) => {
      set((s) => ({
        expandedBySpace: { ...s.expandedBySpace, [spaceId]: [] },
      }));
      persist();
    },

    expandAncestors: (spaceId, ancestorIds) => {
      if (ancestorIds.length === 0) return;
      const existing = get().expandedBySpace[spaceId] ?? [];
      const cur = new Set(existing);
      let changed = false;
      for (const id of ancestorIds) {
        if (!cur.has(id)) {
          cur.add(id);
          changed = true;
        }
      }
      if (!changed) return;
      set((s) => ({
        expandedBySpace: { ...s.expandedBySpace, [spaceId]: Array.from(cur) },
      }));
      persist();
    },

    togglePinned: (spaceId, nodeId) => {
      set((s) => {
        const cur = s.pinnedBySpace[spaceId] ?? [];
        const next = cur.includes(nodeId) ? cur.filter((id) => id !== nodeId) : [...cur, nodeId];
        return { pinnedBySpace: { ...s.pinnedBySpace, [spaceId]: next } };
      });
      persist();
    },

    unpinNode: (spaceId, nodeId) => {
      set((s) => {
        const cur = s.pinnedBySpace[spaceId] ?? [];
        if (!cur.includes(nodeId)) return s;
        return { pinnedBySpace: { ...s.pinnedBySpace, [spaceId]: cur.filter((id) => id !== nodeId) } };
      });
      persist();
    },

    setFocusedRoot: (spaceId, nodeId) =>
      set((s) => ({ focusedRootBySpace: { ...s.focusedRootBySpace, [spaceId]: nodeId } })),

    setFilterQuery: (q) => set({ filterQuery: q }),
    setActiveLeftView: (view) => set({ activeLeftView: view }),
  };
});
