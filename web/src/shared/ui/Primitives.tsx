import { type CSSProperties, type ReactNode } from 'react';
import { Menu } from '@base-ui/react/menu';
import { Switch as BaseSwitch } from '@base-ui/react/switch';
import { Check } from 'lucide-react';
import { CANONICAL_COLOR_TOKENS, type CanonicalColorToken, normalizeColorToken } from '../utils/colorToken';

export const SPACE_COLOR_LABELS: Record<CanonicalColorToken, string> = {
  blue: '海湾蓝',
  teal: '碧青',
  green: '森绿',
  amber: '琥珀',
  orange: '暖橙',
  rose: '玫瑰',
  purple: '星紫',
  slate: '沉灰',
};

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

export function ColorSwatchPicker({
  value,
  onChange,
  ariaLabel = '选择标识色',
}: {
  value?: string | null;
  onChange: (next: CanonicalColorToken) => void;
  ariaLabel?: string;
}) {
  const current = normalizeColorToken(value);
  return (
    <div className="budde-color-picker" role="radiogroup" aria-label={ariaLabel}>
      {CANONICAL_COLOR_TOKENS.map((tok) => {
        const selected = current === tok;
        return (
          <button
            key={tok}
            type="button"
            role="radio"
            aria-checked={selected}
            aria-label={SPACE_COLOR_LABELS[tok]}
            title={SPACE_COLOR_LABELS[tok]}
            className={`budde-color-swatch ${selected ? 'is-selected' : ''}`}
            data-color={tok}
            onClick={() => onChange(tok)}
          >
            <span className="budde-color-dot" data-color={tok} style={{ width: '12px', height: '12px' }} aria-hidden="true" />
          </button>
        );
      })}
    </div>
  );
}

/**
 * Pixel-aligned crisp geometric shield icon on a 16x16 integer viewBox.
 * Renders cleanly at 12-14px on Windows 100%/125% scaling without subpixel blur.
 */
export function ShieldIcon({
  size = 13,
  className,
  style,
}: {
  size?: number;
  className?: string;
  style?: CSSProperties;
}) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 16 16"
      fill="none"
      aria-hidden="true"
      className={className}
      style={{ flexShrink: 0, ...style }}
    >
      <path
        d="M8 1.5L2.5 3.6V7.7C2.5 11.15 4.85 13.75 8 14.7C11.15 13.75 13.5 11.15 13.5 7.7V3.6L8 1.5Z"
        fill="currentColor"
        fillOpacity="0.14"
        stroke="currentColor"
        strokeWidth="1.45"
        strokeLinejoin="round"
      />
    </svg>
  );
}

/**
 * Accessible Switch powered by @base-ui/react/switch, styled strictly via semantic tokens.
 */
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
    <BaseSwitch.Root
      checked={checked}
      disabled={disabled}
      aria-label={label}
      className={`budde-switch ${checked ? 'is-on' : ''}`}
      onCheckedChange={(next) => onChange(next)}
    >
      <BaseSwitch.Thumb className="budde-switch-thumb" />
    </BaseSwitch.Root>
  );
}

export interface DropdownOption {
  value: string;
  label: string;
  description?: string;
  colorToken?: string;
  icon?: ReactNode;
  shortcut?: string;
  dividerBefore?: boolean;
  sectionLabel?: string;
  checked?: boolean;
  danger?: boolean;
}

/**
 * Token-styled dropdown menu powered by @base-ui/react/menu:
 * full keyboard navigation, typeahead, auto-flip positioning, portal stacking above modals,
 * and reliable focus restoration on close.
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
  return (
    <Menu.Root>
      <Menu.Trigger className="budde-dropdown-trigger" aria-label={ariaLabel}>
        {trigger}
      </Menu.Trigger>
      <Menu.Portal>
        <Menu.Positioner className="budde-menu-positioner" align={align} sideOffset={4}>
          <Menu.Popup className="budde-dropdown-panel">
            {options.map((opt) => (
              <div key={opt.value} className="budde-dropdown-row">
                {opt.dividerBefore ? <Menu.Separator className="budde-dropdown-sep" /> : null}
                {opt.sectionLabel ? <div className="budde-dropdown-section-label">{opt.sectionLabel}</div> : null}
                <Menu.Item
                  className={`budde-dropdown-item ${opt.danger ? 'is-danger' : ''}`}
                  onClick={() => onSelect(opt.value)}
                >
                  {opt.colorToken ? <ColorDot token={opt.colorToken} size={7} /> : null}
                  {opt.icon ? (
                    <span className="budde-dropdown-icon" aria-hidden="true">
                      {opt.icon}
                    </span>
                  ) : null}
                  <span className="budde-dropdown-item-text">
                    <span>{opt.label}</span>
                    {opt.description ? <small>{opt.description}</small> : null}
                  </span>
                  {opt.shortcut ? <span className="budde-dropdown-shortcut">{opt.shortcut}</span> : null}
                  {opt.checked ? <Check size={13} className="budde-dropdown-check" aria-hidden="true" /> : null}
                </Menu.Item>
              </div>
            ))}
          </Menu.Popup>
        </Menu.Positioner>
      </Menu.Portal>
    </Menu.Root>
  );
}
