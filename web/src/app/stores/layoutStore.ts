import { create } from 'zustand';

export type ThemeScheme = 'system' | 'light' | 'dark';
export type RightPanelTab = 'toc' | 'history' | 'links' | 'comments' | 'egress' | 'artifact_files' | null;
export type EditorWidthMode = 'standard' | 'medium' | 'wide' | 'full' | 'custom';
export type EditorFontSize = 14 | 15 | 16 | 18;
export type EditorLineHeight = 1.6 | 1.75 | 1.95;
export type EditorFontFamily = 'sans' | 'serif' | 'mono';
export type DefaultEditorMode = 'edit' | 'split' | 'source';

const VALID_RIGHT_TABS = new Set<string>(['toc', 'history', 'links', 'comments', 'egress', 'artifact_files']);
const VALID_WIDTH_MODES = new Set<string>(['standard', 'medium', 'wide', 'full', 'custom']);
const VALID_FONT_SIZES = new Set<number>([14, 15, 16, 18]);
const VALID_LINE_HEIGHTS = new Set<number>([1.6, 1.75, 1.95]);
const VALID_FONT_FAMILIES = new Set<string>(['sans', 'serif', 'mono']);
const VALID_EDITOR_MODES = new Set<string>(['edit', 'split', 'source']);

const STORAGE_KEY = 'budde:layout:v1';
const DOCK_RAIL_W = 42;
const MIN_CENTER_W = 420;
const RIGHT_PANEL_W = 288;

export const EDITOR_CUSTOM_WIDTH_MIN = 640;
export const EDITOR_CUSTOM_WIDTH_MAX = 1440;

export function clampEditorCustomWidth(width: number): number {
  return Math.max(EDITOR_CUSTOM_WIDTH_MIN, Math.min(EDITOR_CUSTOM_WIDTH_MAX, Math.round(width)));
}

export function resolveDocStageMaxWidth(mode: EditorWidthMode, customWidth: number): string {
  switch (mode) {
    case 'medium':
      return '960px';
    case 'wide':
      return '1160px';
    case 'full':
      return '100%';
    case 'custom':
      return `${clampEditorCustomWidth(customWidth)}px`;
    case 'standard':
    default:
      return '800px';
  }
}

export function clampDockedPaneWidth(
  desiredWidth: number,
  viewportWidth: number,
  otherPanelOpen: boolean
): number {
  const otherW = otherPanelOpen ? RIGHT_PANEL_W : 0;
  const maxAllowed = Math.min(360, Math.max(200, viewportWidth - DOCK_RAIL_W * 2 - otherW - MIN_CENTER_W));
  return Math.max(200, Math.min(maxAllowed, Math.round(desiredWidth)));
}

export interface EditorPrefs {
  editorWidthMode: EditorWidthMode;
  editorCustomWidth: number;
  editorFontSize: EditorFontSize;
  editorLineHeight: EditorLineHeight;
  editorFontFamily: EditorFontFamily;
  showBlockHandle: boolean;
  defaultEditorMode: DefaultEditorMode;
}

export const DEFAULT_EDITOR_PREFS: EditorPrefs = {
  editorWidthMode: 'standard',
  editorCustomWidth: 800,
  editorFontSize: 15,
  editorLineHeight: 1.75,
  editorFontFamily: 'sans',
  showBlockHandle: true,
  defaultEditorMode: 'edit',
};

interface PersistedLayout extends EditorPrefs {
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
  ...DEFAULT_EDITOR_PREFS,
};

function loadPersisted(): PersistedLayout {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return DEFAULT_PERSISTED;
    const parsed = JSON.parse(raw) as Partial<PersistedLayout>;
    const legacyWide = Boolean(parsed.widePage);
    const editorWidthMode: EditorWidthMode =
      typeof parsed.editorWidthMode === 'string' && VALID_WIDTH_MODES.has(parsed.editorWidthMode)
        ? (parsed.editorWidthMode as EditorWidthMode)
        : legacyWide
        ? 'wide'
        : 'standard';
    return {
      leftPanelOpen: typeof parsed.leftPanelOpen === 'boolean' ? parsed.leftPanelOpen : true,
      leftPanelWidth: typeof parsed.leftPanelWidth === 'number' ? Math.max(200, Math.min(360, parsed.leftPanelWidth)) : 248,
      rightPanelTab:
        typeof parsed.rightPanelTab === 'string' && VALID_RIGHT_TABS.has(parsed.rightPanelTab)
          ? (parsed.rightPanelTab as RightPanelTab)
          : null,
      outlineOpen: typeof parsed.outlineOpen === 'boolean' ? parsed.outlineOpen : DEFAULT_OUTLINE_OPEN,
      splitRatio: typeof parsed.splitRatio === 'number' ? Math.max(0.3, Math.min(0.7, parsed.splitRatio)) : 0.5,
      widePage: editorWidthMode === 'wide' || editorWidthMode === 'full',
      themeScheme: parsed.themeScheme === 'light' || parsed.themeScheme === 'dark' ? parsed.themeScheme : 'system',
      themeId: typeof parsed.themeId === 'string' && parsed.themeId ? parsed.themeId : 'daylight',
      activeSpaceId: typeof parsed.activeSpaceId === 'string' ? parsed.activeSpaceId : null,
      editorWidthMode,
      editorCustomWidth:
        typeof parsed.editorCustomWidth === 'number'
          ? clampEditorCustomWidth(parsed.editorCustomWidth)
          : DEFAULT_EDITOR_PREFS.editorCustomWidth,
      editorFontSize:
        typeof parsed.editorFontSize === 'number' && VALID_FONT_SIZES.has(parsed.editorFontSize)
          ? (parsed.editorFontSize as EditorFontSize)
          : DEFAULT_EDITOR_PREFS.editorFontSize,
      editorLineHeight:
        typeof parsed.editorLineHeight === 'number' && VALID_LINE_HEIGHTS.has(parsed.editorLineHeight)
          ? (parsed.editorLineHeight as EditorLineHeight)
          : DEFAULT_EDITOR_PREFS.editorLineHeight,
      editorFontFamily:
        typeof parsed.editorFontFamily === 'string' && VALID_FONT_FAMILIES.has(parsed.editorFontFamily)
          ? (parsed.editorFontFamily as EditorFontFamily)
          : DEFAULT_EDITOR_PREFS.editorFontFamily,
      showBlockHandle:
        typeof parsed.showBlockHandle === 'boolean'
          ? parsed.showBlockHandle
          : DEFAULT_EDITOR_PREFS.showBlockHandle,
      defaultEditorMode:
        typeof parsed.defaultEditorMode === 'string' && VALID_EDITOR_MODES.has(parsed.defaultEditorMode)
          ? (parsed.defaultEditorMode as DefaultEditorMode)
          : DEFAULT_EDITOR_PREFS.defaultEditorMode,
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

export function applyEditorPrefsToDom(prefs: EditorPrefs): void {
  if (typeof document === 'undefined') return;
  const root = document.documentElement;
  root.style.setProperty('--doc-stage-max-width', resolveDocStageMaxWidth(prefs.editorWidthMode, prefs.editorCustomWidth));
  root.style.setProperty('--editor-font-size', `${prefs.editorFontSize}px`);
  root.style.setProperty('--editor-line-height', String(prefs.editorLineHeight));
  const familyToken =
    prefs.editorFontFamily === 'serif'
      ? 'var(--font-serif)'
      : prefs.editorFontFamily === 'mono'
      ? 'var(--font-mono)'
      : 'var(--font-sans)';
  root.style.setProperty('--editor-font-family', familyToken);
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
  setEditorWidthMode: (mode: EditorWidthMode) => void;
  setEditorCustomWidth: (width: number) => void;
  setEditorFontSize: (size: EditorFontSize) => void;
  setEditorLineHeight: (lh: EditorLineHeight) => void;
  setEditorFontFamily: (family: EditorFontFamily) => void;
  setShowBlockHandle: (show: boolean) => void;
  setDefaultEditorMode: (mode: DefaultEditorMode) => void;
  resetEditorPrefs: () => void;
  setThemeScheme: (scheme: ThemeScheme) => void;
  setActiveSpaceId: (spaceId: string | null) => void;
  setMobileLeftOpen: (open: boolean) => void;
  setMobileRightOpen: (open: boolean) => void;
  setCommandPaletteOpen: (open: boolean) => void;
  syncFromStorage: () => void;
}

const initial = loadPersisted();
applyEditorPrefsToDom(initial);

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
      editorWidthMode: s.editorWidthMode,
      editorCustomWidth: s.editorCustomWidth,
      editorFontSize: s.editorFontSize,
      editorLineHeight: s.editorLineHeight,
      editorFontFamily: s.editorFontFamily,
      showBlockHandle: s.showBlockHandle,
      defaultEditorMode: s.defaultEditorMode,
    });
  };

  const applyAndPersistEditor = (patch: Partial<EditorPrefs> & { widePage?: boolean }) => {
    set(patch);
    applyEditorPrefsToDom(get());
    persist();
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
      applyAndPersistEditor({
        widePage: wide,
        editorWidthMode: wide ? 'wide' : 'standard',
      });
    },
    setEditorWidthMode: (mode) => {
      applyAndPersistEditor({
        editorWidthMode: mode,
        widePage: mode === 'wide' || mode === 'full',
      });
    },
    setEditorCustomWidth: (width) => {
      const clamped = clampEditorCustomWidth(width);
      applyAndPersistEditor({
        editorCustomWidth: clamped,
        editorWidthMode: 'custom',
        widePage: clamped >= 1100,
      });
    },
    setEditorFontSize: (size) => applyAndPersistEditor({ editorFontSize: size }),
    setEditorLineHeight: (lh) => applyAndPersistEditor({ editorLineHeight: lh }),
    setEditorFontFamily: (family) => applyAndPersistEditor({ editorFontFamily: family }),
    setShowBlockHandle: (show) => applyAndPersistEditor({ showBlockHandle: show }),
    setDefaultEditorMode: (mode) => applyAndPersistEditor({ defaultEditorMode: mode }),
    resetEditorPrefs: () => {
      set({ ...DEFAULT_EDITOR_PREFS, widePage: false, outlineOpen: DEFAULT_OUTLINE_OPEN });
      applyEditorPrefsToDom(get());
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
      applyEditorPrefsToDom(next);
      set(next);
    },
  };
});
