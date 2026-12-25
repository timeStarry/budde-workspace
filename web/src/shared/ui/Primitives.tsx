import { type ReactNode, useEffect, useId, useRef, useState } from 'react';
import { escapeStack } from './escapeStack';
import { normalizeColorToken } from '../utils/colorToken';

export function ColorDot({ token, size = 7 }: { token?: string | null; size?: number }) {
  const norm = normalizeColorToken(token);
  return (
    <span
      className="budde-color-dot"
      data-color={norm}
      style={{ width: `${size}px`, height: `${size}px` }}
      aria-hidden="true"
    />
  );
}

export function Switch({
  checked,
  onChange,
  label,
  disabled = false,
}: {
  checked: boolean;
  onChange: (next: boolean) => void;
  label: string;
  disabled?: boolean;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      className={`budde-switch ${checked ? 'is-on' : ''}`}
      onClick={() => onChange(!checked)}
    >
      <span className="budde-switch-thumb" aria-hidden="true" />
    </button>
  );
}

export interface DropdownOption {
  value: string;
  label: string;
  description?: string;
  colorToken?: string;
  danger?: boolean;
}

/**
 * Custom token-styled dropdown menu (zero native <select>), supporting arrow keys,
 * Enter selection, click-outside close, and EscapeStack L2 priority.
 */
export function Dropdown({
  trigger,
  options,
  onSelect,
  align = 'start',
  ariaLabel,
}: {
  trigger: ReactNode;
  options: DropdownOption[];
  onSelect: (value: string) => void;
  align?: 'start' | 'end';
  ariaLabel: string;
}) {
  const [open, setOpen] = useState(false);
  const [activeIdx, setActiveIdx] = useState(0);
  const containerRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const optionsRef = useRef(options);
  const onSelectRef = useRef(onSelect);
  const activeIdxRef = useRef(activeIdx);
  const layerId = useId();

  optionsRef.current = options;
  onSelectRef.current = onSelect;
  activeIdxRef.current = activeIdx;

  useEffect(() => {
    if (!open) return;
    setActiveIdx(0);
    const unreg = escapeStack.push(layerId, 2, () => {
      setOpen(false);
      requestAnimationFrame(() => triggerRef.current?.focus());
    });
    const onDocClick = (e: MouseEvent) => {
      if (!containerRef.current?.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    const onKey = (e: KeyboardEvent) => {
      if (!containerRef.current?.contains(document.activeElement)) return;
      const opts = optionsRef.current;
      if (e.key === 'ArrowDown') {
        e.preventDefault();
        setActiveIdx((i) => (i + 1) % Math.max(1, opts.length));
      } else if (e.key === 'ArrowUp') {
        e.preventDefault();
        setActiveIdx((i) => (i - 1 + Math.max(1, opts.length)) % Math.max(1, opts.length));
      } else if (e.key === 'Enter' && opts[activeIdxRef.current]) {
        e.preventDefault();
        onSelectRef.current(opts[activeIdxRef.current]!.value);
        setOpen(false);
        requestAnimationFrame(() => triggerRef.current?.focus());
      }
    };
    document.addEventListener('mousedown', onDocClick);
    document.addEventListener('keydown', onKey);
    return () => {
      unreg();
      document.removeEventListener('mousedown', onDocClick);
      document.removeEventListener('keydown', onKey);
    };
  }, [open, layerId]);

  return (
    <div ref={containerRef} className="budde-dropdown">
      <button
        ref={triggerRef}
        type="button"
        className="budde-dropdown-trigger"
        aria-label={ariaLabel}
        aria-expanded={open}
        aria-haspopup="menu"
        onClick={() => setOpen((v) => !v)}
      >
        {trigger}
      </button>
      {open ? (
        <div role="menu" className={`budde-dropdown-panel ${align === 'end' ? 'is-end' : ''}`}>
          {options.map((opt, idx) => (
            <button
              key={opt.value}
              type="button"
              role="menuitem"
              className={`budde-dropdown-item ${idx === activeIdx ? 'is-active' : ''} ${opt.danger ? 'is-danger' : ''}`}
              onMouseEnter={() => setActiveIdx(idx)}
              onClick={() => {
                onSelect(opt.value);
                setOpen(false);
              }}
            >
              {opt.colorToken ? <ColorDot token={opt.colorToken} size={7} /> : null}
              <span className="budde-dropdown-item-text">
                <span>{opt.label}</span>
                {opt.description ? <small>{opt.description}</small> : null}
              </span>
            </button>
          ))}
        </div>
      ) : null}
    </div>
  );
}
