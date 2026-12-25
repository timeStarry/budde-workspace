import { useEffect, useRef } from 'react';
import { create } from 'zustand';
import { AlertTriangle, CheckCircle2, Info, X, XCircle } from 'lucide-react';

export interface ToastItem {
  id: string;
  tone: 'info' | 'ok' | 'warn' | 'danger';
  message: string;
  durationMs: number;
  count: number;
}

export const TOAST_DEFAULT_DURATIONS: Record<ToastItem['tone'], number> = {
  info: 2400,
  ok: 2400,
  warn: 3600,
  danger: 5000,
};

const MAX_VISIBLE_TOASTS = 2;

interface TimerEntry {
  timerId: ReturnType<typeof setTimeout> | null;
  remainingMs: number;
  startedAt: number;
  hovered: boolean;
  focused: boolean;
}

interface ToastState {
  items: ToastItem[];
  push: (message: string, tone?: ToastItem['tone'], opts?: { durationMs?: number }) => void;
  setPaused: (id: string, reason: 'hover' | 'focus', active: boolean) => void;
  dismiss: (id: string) => void;
  clearAll: () => void;
}

let toastSeq = 0;
const timers = new Map<string, TimerEntry>();

function clearTimerEntry(id: string) {
  const entry = timers.get(id);
  if (entry?.timerId != null) {
    clearTimeout(entry.timerId);
  }
  timers.delete(id);
}

function scheduleDismiss(id: string, ms: number, onExpire: () => void) {
  const prev = timers.get(id);
  if (prev?.timerId != null) clearTimeout(prev.timerId);
  const timerId = setTimeout(() => {
    timers.delete(id);
    onExpire();
  }, Math.max(200, ms));
  timers.set(id, {
    timerId,
    remainingMs: ms,
    startedAt: Date.now(),
    hovered: prev?.hovered ?? false,
    focused: prev?.focused ?? false,
  });
}

export const useToastStore = create<ToastState>((set, get) => ({
  items: [],
  push: (message, tone = 'info', opts) => {
    const durationMs = opts?.durationMs ?? TOAST_DEFAULT_DURATIONS[tone];
    const current = get().items;
    const dup = current.find((t) => t.tone === tone && t.message === message);

    if (dup) {
      set({
        items: current.map((t) =>
          t.id === dup.id ? { ...t, count: t.count + 1, durationMs } : t
        ),
      });
      const existing = timers.get(dup.id);
      if (existing && (existing.hovered || existing.focused)) {
        timers.set(dup.id, { ...existing, remainingMs: durationMs, startedAt: Date.now() });
      } else {
        scheduleDismiss(dup.id, durationMs, () => get().dismiss(dup.id));
      }
      return;
    }

    const id = `toast-${++toastSeq}`;
    let next = [...current, { id, tone, message, durationMs, count: 1 }];
    if (next.length > MAX_VISIBLE_TOASTS) {
      const evicted = next.slice(0, next.length - MAX_VISIBLE_TOASTS);
      for (const item of evicted) clearTimerEntry(item.id);
      next = next.slice(-MAX_VISIBLE_TOASTS);
    }

    set({ items: next });
    scheduleDismiss(id, durationMs, () => get().dismiss(id));
  },
  setPaused: (id, reason, active) => {
    const entry = timers.get(id);
    if (!entry) return;
    const wasPaused = entry.hovered || entry.focused;
    const hovered = reason === 'hover' ? active : entry.hovered;
    const focused = reason === 'focus' ? active : entry.focused;
    const nowPaused = hovered || focused;
    if (nowPaused === wasPaused) {
      timers.set(id, { ...entry, hovered, focused });
      return;
    }
    if (nowPaused) {
      if (entry.timerId != null) clearTimeout(entry.timerId);
      const elapsed = Date.now() - entry.startedAt;
      timers.set(id, {
        timerId: null,
        remainingMs: Math.max(400, entry.remainingMs - elapsed),
        startedAt: Date.now(),
        hovered,
        focused,
      });
    } else {
      timers.set(id, { ...entry, hovered, focused });
      scheduleDismiss(id, entry.remainingMs, () => get().dismiss(id));
    }
  },
  dismiss: (id) => {
    clearTimerEntry(id);
    set((s) => ({ items: s.items.filter((t) => t.id !== id) }));
  },
  clearAll: () => {
    for (const id of Array.from(timers.keys())) clearTimerEntry(id);
    set({ items: [] });
  },
}));

const TONE_ICONS: Record<ToastItem['tone'], typeof Info> = {
  info: Info,
  ok: CheckCircle2,
  warn: AlertTriangle,
  danger: XCircle,
};

const supportsPopover =
  typeof HTMLElement !== 'undefined' &&
  Object.hasOwn(HTMLElement.prototype, 'popover');

export function ToastHost() {
  const items = useToastStore((s) => s.items);
  const setPaused = useToastStore((s) => s.setPaused);
  const dismiss = useToastStore((s) => s.dismiss);
  const hostRef = useRef<HTMLDivElement>(null);
  const lastTopIdRef = useRef<string | null>(null);

  useEffect(() => {
    const el = hostRef.current;
    if (!el || !supportsPopover) return;
    if (!el.hasAttribute('popover')) {
      el.setAttribute('popover', 'manual');
    }
    const popoverEl = el as HTMLElement & {
      showPopover?: () => void;
      hidePopover?: () => void;
    };
    const newestId = items[items.length - 1]?.id ?? null;
    try {
      if (items.length > 0) {
        // Re-promote to top layer when a new toast arrives so it stays above open <dialog> modals.
        if (el.matches(':popover-open') && newestId && newestId !== lastTopIdRef.current) {
          popoverEl.hidePopover?.();
        }
        if (!el.matches(':popover-open')) {
          popoverEl.showPopover?.();
        }
      } else if (el.matches(':popover-open')) {
        popoverEl.hidePopover?.();
      }
    } catch {
      // Ignore in non-supporting headless/test environments.
    }
    lastTopIdRef.current = newestId;
  }, [items]);

  return (
    <div
      ref={hostRef}
      role="region"
      aria-label="系统通知"
      className={`budde-toast-host ${items.length > 0 ? 'is-active' : ''}`}
    >
      {items.map((t) => {
        const Icon = TONE_ICONS[t.tone];
        return (
          <div
            key={t.id}
            role={t.tone === 'danger' ? 'alert' : 'status'}
            className={`budde-toast is-${t.tone}`}
            onMouseEnter={() => setPaused(t.id, 'hover', true)}
            onMouseLeave={() => setPaused(t.id, 'hover', false)}
            onFocus={() => setPaused(t.id, 'focus', true)}
            onBlur={() => setPaused(t.id, 'focus', false)}
          >
            <span className="budde-toast-icon" aria-hidden="true">
              <Icon size={15} />
            </span>
            <span className="budde-toast-msg">{t.message}</span>
            {t.count > 1 ? (
              <span className="budde-toast-count tnum" aria-label={`重复 ${t.count} 次`}>
                ×{t.count}
              </span>
            ) : null}
            <button
              type="button"
              className="budde-toast-close"
              aria-label="关闭通知"
              onClick={() => dismiss(t.id)}
            >
              <X size={13} />
            </button>
          </div>
        );
      })}
    </div>
  );
}
