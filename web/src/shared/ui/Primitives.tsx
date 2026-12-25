import { type ReactNode } from 'react';
import { Menu } from '@base-ui/react/menu';
import { Switch as BaseSwitch } from '@base-ui/react/switch';
import { Check } from 'lucide-react';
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
