import { describe, expect, it } from 'vitest';
import {
  clampEditorCustomWidth,
  DEFAULT_EDITOR_PREFS,
  resolveDocStageMaxWidth,
  useLayoutStore,
} from './layoutStore';

describe('layoutStore editor prefs', () => {
  it('resolves all preset and clamped custom document widths accurately', () => {
    expect(resolveDocStageMaxWidth('standard', 800)).toBe('800px');
    expect(resolveDocStageMaxWidth('medium', 800)).toBe('960px');
    expect(resolveDocStageMaxWidth('wide', 800)).toBe('1160px');
    expect(resolveDocStageMaxWidth('full', 800)).toBe('100%');
    expect(resolveDocStageMaxWidth('custom', 1020)).toBe('1020px');
    expect(resolveDocStageMaxWidth('custom', 300)).toBe('640px');
    expect(resolveDocStageMaxWidth('custom', 2400)).toBe('1440px');
    expect(clampEditorCustomWidth(999.6)).toBe(1000);
  });

  it('keeps widePage synced with editorWidthMode and resets cleanly', () => {
    const store = useLayoutStore.getState();
    store.setEditorWidthMode('wide');
    expect(useLayoutStore.getState().widePage).toBe(true);
    expect(useLayoutStore.getState().editorWidthMode).toBe('wide');

    store.setEditorCustomWidth(1040);
    expect(useLayoutStore.getState().editorWidthMode).toBe('custom');
    expect(useLayoutStore.getState().editorCustomWidth).toBe(1040);
    expect(useLayoutStore.getState().widePage).toBe(false);

    store.setEditorFontSize(18);
    store.setEditorFontFamily('serif');
    store.setShowBlockHandle(false);
    store.resetEditorPrefs();

    const after = useLayoutStore.getState();
    expect(after.editorWidthMode).toBe(DEFAULT_EDITOR_PREFS.editorWidthMode);
    expect(after.editorCustomWidth).toBe(DEFAULT_EDITOR_PREFS.editorCustomWidth);
    expect(after.editorFontSize).toBe(DEFAULT_EDITOR_PREFS.editorFontSize);
    expect(after.editorFontFamily).toBe(DEFAULT_EDITOR_PREFS.editorFontFamily);
    expect(after.showBlockHandle).toBe(true);
    expect(after.widePage).toBe(false);
  });
});
