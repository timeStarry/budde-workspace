import { create } from 'zustand';

export type ThemeScheme = 'system' | 'light' | 'dark';
export type RightPanelTab = 'toc' | 'history' | 'links' | 'comments' | 'egress' | 'artifact_files' | null;

const VALID_RIGHT_TABS = new Set<string>(['toc', 'history', 'links', 'comments', 'egress', 'artifact_files']);

const STORAGE_KEY = 'budde:layout:v1';
const DOCK_RAIL_W = 42;
const MIN_CENTER_W = 420;
const RIGHT_PANEL_W = 288;

export function clampDockedPaneWidth(
  desiredWidth: number,
  viewportWidth: number,
  otherPanelOpen: boolean
): number {
  const otherW = otherPanelOpen ? RIGHT_PANEL_W : 0;
  const maxAllowed = Math.min(360, Math.max(200, viewportWidth - DOCK_RAIL_W * 2 - otherW - MIN_CENTER_W));
  return Math.max(200, Math.min(maxAllowed, Math.round(desiredWidth)));
}

interface PersistedLayout {
  leftPanelOpen: boolean;
  leftPanelWidth: number;
  rightPanelTab: RightPanelTab;
  outlineOpen: boolean;
  splitRatio: number;
  widePage: boolean;
  themeScheme: ThemeScheme;
  themeId: string;
  activeSpaceId: string | null;
}

const DEFAULT_OUTLINE_OPEN = typeof window !== 'undefined' ? window.innerWidth >= 1280 : true;

const DEFAULT_PERSISTED: PersistedLayout = {
  leftPanelOpen: true,
  leftPanelWidth: 248,
  rightPanelTab: null,
  outlineOpen: DEFAULT_OUTLINE_OPEN,
  splitRatio: 0.5,
  widePage: false,
  themeScheme: 'system',
  themeId: 'daylight',
  activeSpaceId: null,
};

function loadPersisted(): PersistedLayout {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return DEFAULT_PERSISTED;
    const parsed = JSON.parse(raw) as Partial<PersistedLayout>;
    return {
      leftPanelOpen: typeof parsed.leftPanelOpen === 'boolean' ? parsed.leftPanelOpen : true,
      leftPanelWidth: typeof parsed.leftPanelWidth === 'number' ? Math.max(200, Math.min(360, parsed.leftPanelWidth)) : 248,
      rightPanelTab:
        typeof parsed.rightPanelTab === 'string' && VALID_RIGHT_TABS.has(parsed.rightPanelTab)
          ? (parsed.rightPanelTab as RightPanelTab)
          : null,
      outlineOpen: typeof parsed.outlineOpen === 'boolean' ? parsed.outlineOpen : DEFAULT_OUTLINE_OPEN,
      splitRatio: typeof parsed.splitRatio === 'number' ? Math.max(0.3, Math.min(0.7, parsed.splitRatio)) : 0.5,
      widePage: Boolean(parsed.widePage),
      themeScheme: parsed.themeScheme === 'light' || parsed.themeScheme === 'dark' ? parsed.themeScheme : 'system',
      themeId: typeof parsed.themeId === 'string' && parsed.themeId ? parsed.themeId : 'daylight',
      activeSpaceId: typeof parsed.activeSpaceId === 'string' ? parsed.activeSpaceId : null,
    };
  } catch {
    return DEFAULT_PERSISTED;
  }
}

function savePersisted(state: PersistedLayout): void {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(state));
  } catch {
    // ignore storage errors
  }
}

export function applyColorSchemeToDom(scheme: ThemeScheme, themeId = 'daylight'): void {
  if (typeof document === 'undefined') return;
  const root = document.documentElement;
  root.setAttribute('data-theme-switching', '');
  root.dataset.scheme = scheme;
  root.dataset.theme = themeId;
  const meta = document.querySelector('meta[name="color-scheme"]');
  if (meta) {
    meta.setAttribute('content', scheme === 'system' ? 'light dark' : scheme);
  }
  requestAnimationFrame(() => {
    requestAnimationFrame(() => {
      root.removeAttribute('data-theme-switching');
    });
  });
}

export function resolveEffectiveTheme(scheme: ThemeScheme): 'light' | 'dark' {
  if (scheme === 'light' || scheme === 'dark') return scheme;
  if (typeof window !== 'undefined' && window.matchMedia?.('(prefers-color-scheme: dark)').matches) {
    return 'dark';
  }
  return 'light';
}

interface LayoutState extends PersistedLayout {
  mobileLeftOpen: boolean;
  mobileRightOpen: boolean;
  commandPaletteOpen: boolean;
  setLeftPanelOpen: (open: boolean, opts?: { persist?: boolean }) => void;
  setLeftPanelWidth: (width: number) => void;
  setRightPanelTab: (tab: RightPanelTab, opts?: { persist?: boolean }) => void;
  toggleRightPanelTab: (tab: Exclude<RightPanelTab, null>) => void;
  setOutlineOpen: (open: boolean) => void;
  toggleOutlineOpen: () => void;
  setSplitRatio: (ratio: number) => void;
  setWidePage: (wide: boolean) => void;
  setThemeScheme: (scheme: ThemeScheme) => void;
  setActiveSpaceId: (spaceId: string | null) => void;
  setMobileLeftOpen: (open: boolean) => void;
  setMobileRightOpen: (open: boolean) => void;
  setCommandPaletteOpen: (open: boolean) => void;
  syncFromStorage: () => void;
}

const initial = loadPersisted();

export const useLayoutStore = create<LayoutState>((set, get) => {
  const persist = () => {
    const s = get();
    savePersisted({
      leftPanelOpen: s.leftPanelOpen,
      leftPanelWidth: s.leftPanelWidth,
      rightPanelTab: s.rightPanelTab,
      outlineOpen: s.outlineOpen,
      splitRatio: s.splitRatio,
      widePage: s.widePage,
      themeScheme: s.themeScheme,
      themeId: s.themeId,
      activeSpaceId: s.activeSpaceId,
    });
  };

  return {
    ...initial,
    mobileLeftOpen: false,
    mobileRightOpen: false,
    commandPaletteOpen: false,
    setLeftPanelOpen: (open, opts) => {
      set({ leftPanelOpen: open });
      if (opts?.persist !== false) persist();
    },
    setLeftPanelWidth: (width) => {
      const vp = typeof window !== 'undefined' ? window.innerWidth : 1440;
      const clamped = clampDockedPaneWidth(width, vp, get().rightPanelTab !== null && vp >= 1280);
      set({ leftPanelWidth: clamped });
      persist();
    },
    setRightPanelTab: (tab, opts) => {
      set({ rightPanelTab: tab });
      if (opts?.persist !== false) persist();
    },
    toggleRightPanelTab: (tab) => {
      const cur = get().rightPanelTab;
      const next = cur === tab ? null : tab;
      const isNarrow = typeof window !== 'undefined' && window.innerWidth <= 1023;
      set(isNarrow && next ? { rightPanelTab: next, leftPanelOpen: false, mobileRightOpen: true, mobileLeftOpen: false } : { rightPanelTab: next });
      persist();
    },
    setOutlineOpen: (open) => {
      set({ outlineOpen: open });
      persist();
    },
    toggleOutlineOpen: () => {
      set({ outlineOpen: !get().outlineOpen });
      persist();
    },
    setSplitRatio: (ratio) => {
      set({ splitRatio: Math.max(0.3, Math.min(0.7, ratio)) });
      persist();
    },
    setWidePage: (wide) => {
      set({ widePage: wide });
      persist();
    },
    setThemeScheme: (scheme) => {
      applyColorSchemeToDom(scheme, get().themeId);
      set({ themeScheme: scheme });
      persist();
    },
    setActiveSpaceId: (spaceId) => {
      set({ activeSpaceId: spaceId });
      persist();
    },
    setMobileLeftOpen: (open) => set({ mobileLeftOpen: open, ...(open ? { mobileRightOpen: false } : {}) }),
    setMobileRightOpen: (open) => set({ mobileRightOpen: open, ...(open ? { mobileLeftOpen: false } : {}) }),
    setCommandPaletteOpen: (open) => set({ commandPaletteOpen: open }),
    syncFromStorage: () => {
      const next = loadPersisted();
      applyColorSchemeToDom(next.themeScheme, next.themeId);
      set(next);
    },
  };
});
