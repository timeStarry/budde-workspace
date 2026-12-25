import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { TOAST_DEFAULT_DURATIONS, useToastStore } from './Toast';

describe('useToastStore', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    useToastStore.getState().clearAll();
  });

  afterEach(() => {
    useToastStore.getState().clearAll();
    vi.useRealTimers();
  });

  it('uses per-tone default durations', () => {
    expect(TOAST_DEFAULT_DURATIONS.info).toBe(2400);
    expect(TOAST_DEFAULT_DURATIONS.ok).toBe(2400);
    expect(TOAST_DEFAULT_DURATIONS.warn).toBe(3600);
    expect(TOAST_DEFAULT_DURATIONS.danger).toBe(5000);

    useToastStore.getState().push('已保存', 'ok');
    useToastStore.getState().push('保存失败', 'danger');
    expect(useToastStore.getState().items).toHaveLength(2);

    vi.advanceTimersByTime(2500);
    expect(useToastStore.getState().items.map((t) => t.message)).toEqual(['保存失败']);

    vi.advanceTimersByTime(2600);
    expect(useToastStore.getState().items).toHaveLength(0);
  });

  it('deduplicates identical active tone+message toasts and increments count', () => {
    const store = useToastStore.getState();
    store.push('已复制', 'ok');
    vi.advanceTimersByTime(1500);
    store.push('已复制', 'ok');

    const items = useToastStore.getState().items;
    expect(items).toHaveLength(1);
    expect(items[0]?.count).toBe(2);

    // Timer refreshed from second push.
    vi.advanceTimersByTime(1500);
    expect(useToastStore.getState().items).toHaveLength(1);

    vi.advanceTimersByTime(1000);
    expect(useToastStore.getState().items).toHaveLength(0);
  });

  it('caps visible stack to at most 2 toasts', () => {
    const store = useToastStore.getState();
    store.push('消息 1', 'info');
    store.push('消息 2', 'ok');
    store.push('消息 3', 'warn');

    const msgs = useToastStore.getState().items.map((t) => t.message);
    expect(msgs).toEqual(['消息 2', '消息 3']);
  });
});
