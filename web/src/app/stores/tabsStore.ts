import { create } from 'zustand';
import type { NodeKind } from '../../shared/api/types';
import { useLayoutStore } from './layoutStore';

export type MarkdownViewMode = 'edit' | 'split' | 'source' | 'mindmap';
export type ArtifactViewMode = 'preview' | 'split' | 'source';

interface OpenTabBase {
  tabId: string;
  nodeId: string;
  spaceId: string;
  titleSnapshot: string;
  isPreview: boolean;
  isPinned: boolean;
  isDirty: boolean;
  hasConflict: boolean;
  lifecycleState: 'active' | 'trashed' | 'purged';
  lastActiveAt: number;
}

export type OpenTab =
  | (OpenTabBase & { nodeKind: 'markdown'; viewMode: MarkdownViewMode })
  | (OpenTabBase & { nodeKind: 'html_artifact'; viewMode: ArtifactViewMode });

const MAX_TABS = 24;
const MAX_CLOSED = 20;

interface TabsState {
  tabs: OpenTab[];
  activeTabId: string | null;
  closedStack: OpenTab[];
  openNode: (input: {
    nodeId: string;
    spaceId: string;
    nodeKind: NodeKind;
    title: string;
    preview?: boolean;
    viewMode?: MarkdownViewMode | ArtifactViewMode;
  }) => void;
  activateTab: (tabId: string) => void;
  pinTab: (tabId: string, pinned: boolean) => void;
  closeTab: (tabId: string) => void;
  reopenLastClosed: () => void;
  updateTabMeta: (nodeId: string, patch: Partial<Pick<OpenTabBase, 'titleSnapshot' | 'spaceId' | 'isDirty' | 'hasConflict' | 'lifecycleState'>>) => void;
  setTabViewMode: (tabId: string, mode: MarkdownViewMode | ArtifactViewMode) => void;
  clearAll: () => void;
}

export const useTabsStore = create<TabsState>((set, get) => ({
  tabs: [],
  activeTabId: null,
  closedStack: [],

  openNode: ({ nodeId, spaceId, nodeKind, title, preview = false, viewMode }) => {
    const { tabs } = get();
    const existing = tabs.find((t) => t.nodeId === nodeId);
    const now = Date.now();
    if (existing) {
      set({
        activeTabId: existing.tabId,
        tabs: tabs.map((t) =>
          t.tabId === existing.tabId
            ? {
                ...t,
                titleSnapshot: title,
                spaceId,
                isPreview: preview ? t.isPreview : false,
                lastActiveAt: now,
                ...(viewMode ? { viewMode: viewMode as never } : {}),
              }
            : t
        ),
      });
      return;
    }

    const defaultMode =
      nodeKind === 'markdown'
        ? (viewMode ?? useLayoutStore.getState().defaultEditorMode)
        : (viewMode ?? 'preview');
    const newTab: OpenTab =
      nodeKind === 'markdown'
        ? {
            tabId: `tab-${nodeId}`,
            nodeId,
            spaceId,
            nodeKind: 'markdown',
            viewMode: defaultMode as MarkdownViewMode,
            titleSnapshot: title,
            isPreview: preview,
            isPinned: false,
            isDirty: false,
            hasConflict: false,
            lifecycleState: 'active',
            lastActiveAt: now,
          }
        : {
            tabId: `tab-${nodeId}`,
            nodeId,
            spaceId,
            nodeKind: 'html_artifact',
            viewMode: defaultMode as ArtifactViewMode,
            titleSnapshot: title,
            isPreview: preview,
            isPinned: false,
            isDirty: false,
            hasConflict: false,
            lifecycleState: 'active',
            lastActiveAt: now,
          };

    let nextTabs = [...tabs];
    if (preview) {
      const previewIdx = nextTabs.findIndex((t) => t.isPreview && !t.isDirty && !t.isPinned);
      if (previewIdx >= 0) {
        nextTabs.splice(previewIdx, 1, newTab);
        set({ tabs: nextTabs, activeTabId: newTab.tabId });
        return;
      }
    }

    if (nextTabs.length >= MAX_TABS) {
      const evictCandidates = nextTabs
        .filter((t) => !t.isPinned && !t.isDirty)
        .sort((a, b) => a.lastActiveAt - b.lastActiveAt);
      const victim = evictCandidates[0];
      if (victim) {
        nextTabs = nextTabs.filter((t) => t.tabId !== victim.tabId);
      }
    }
    nextTabs.push(newTab);
    set({ tabs: nextTabs, activeTabId: newTab.tabId });
  },

  activateTab: (tabId) => {
    const now = Date.now();
    set((s) => ({
      activeTabId: tabId,
      tabs: s.tabs.map((t) => (t.tabId === tabId ? { ...t, lastActiveAt: now } : t)),
    }));
  },

  pinTab: (tabId, pinned) => {
    set((s) => ({
      tabs: s.tabs.map((t) => (t.tabId === tabId ? { ...t, isPinned: pinned, isPreview: false } : t)),
    }));
  },

  closeTab: (tabId) => {
    set((s) => {
      const idx = s.tabs.findIndex((t) => t.tabId === tabId);
      if (idx === -1) return s;
      const closing = s.tabs[idx]!;
      const nextTabs = s.tabs.filter((t) => t.tabId !== tabId);
      let nextActive = s.activeTabId;
      if (s.activeTabId === tabId) {
        const neighbor = nextTabs[Math.min(idx, nextTabs.length - 1)];
        nextActive = neighbor?.tabId ?? null;
      }
      const nextClosed = [closing, ...s.closedStack].slice(0, MAX_CLOSED);
      return { tabs: nextTabs, activeTabId: nextActive, closedStack: nextClosed };
    });
  },

  reopenLastClosed: () => {
    set((s) => {
      const [top, ...rest] = s.closedStack;
      if (!top) return s;
      const exists = s.tabs.some((t) => t.nodeId === top.nodeId);
      if (exists) {
        return { closedStack: rest, activeTabId: top.tabId };
      }
      return {
        closedStack: rest,
        tabs: [...s.tabs, { ...top, lastActiveAt: Date.now() }],
        activeTabId: top.tabId,
      };
    });
  },

  updateTabMeta: (nodeId, patch) => {
    set((s) => ({
      tabs: s.tabs.map((t) =>
        t.nodeId === nodeId
          ? {
              ...t,
              ...patch,
              ...(patch.isDirty ? { isPreview: false } : {}),
            }
          : t
      ),
    }));
  },

  setTabViewMode: (tabId, mode) => {
    set((s) => ({
      tabs: s.tabs.map((t) => (t.tabId === tabId ? ({ ...t, viewMode: mode } as OpenTab) : t)),
    }));
  },

  clearAll: () => set({ tabs: [], activeTabId: null, closedStack: [] }),
}));
