import { Select as BaseSelect } from '@base-ui/react/select';
import { Check, ChevronDown } from 'lucide-react';
import { ColorDot } from './Primitives';

export interface SelectOption {
  value: string;
  label: string;
  description?: string;
  colorToken?: string;
}

/**
 * Accessible single-value Select powered by @base-ui/react/select.
 * Always renders inside a portal elevated above modal dialogs.
 */
export function Select({
  value,
  onValueChange,
  options,
  placeholder = '请选择…',
  ariaLabel,
  className,
  disabled = false,
}: {
  value: string;
  onValueChange: (next: string) => void;
  options: SelectOption[];
  placeholder?: string;
  ariaLabel: string;
  className?: string;
  disabled?: boolean;
}) {
  const items = options.map((o) => ({ value: o.value, label: o.label }));
  const selected = options.find((o) => o.value === value);

  return (
    <BaseSelect.Root
      value={value}
      disabled={disabled}
      items={items}
      onValueChange={(next) => {
        if (next !== null && next !== undefined) {
          onValueChange(String(next));
        }
      }}
    >
      <BaseSelect.Trigger
        aria-label={ariaLabel}
        className={['budde-btn is-compact budde-select-trigger', className].filter(Boolean).join(' ')}
      >
        <span className="budde-select-value-wrap">
          {selected?.colorToken ? <ColorDot token={selected.colorToken} size={7} /> : null}
          <BaseSelect.Value placeholder={placeholder} />
        </span>
        <BaseSelect.Icon className="budde-select-icon">
          <ChevronDown size={13} aria-hidden="true" />
        </BaseSelect.Icon>
      </BaseSelect.Trigger>
      <BaseSelect.Portal>
        <BaseSelect.Positioner
          className="budde-menu-positioner"
          alignItemWithTrigger={false}
          sideOffset={4}
          align="start"
        >
          <BaseSelect.Popup className="budde-dropdown-panel budde-select-popup">
            {options.map((opt) => (
              <BaseSelect.Item
                key={opt.value}
                value={opt.value}
                className="budde-dropdown-item budde-select-item"
              >
                {opt.colorToken ? <ColorDot token={opt.colorToken} size={7} /> : null}
                <span className="budde-dropdown-item-text">
                  <BaseSelect.ItemText>{opt.label}</BaseSelect.ItemText>
                  {opt.description ? <small>{opt.description}</small> : null}
                </span>
                <BaseSelect.ItemIndicator className="budde-dropdown-check">
                  <Check size={13} aria-hidden="true" />
                </BaseSelect.ItemIndicator>
              </BaseSelect.Item>
            ))}
          </BaseSelect.Popup>
        </BaseSelect.Positioner>
      </BaseSelect.Portal>
    </BaseSelect.Root>
  );
}
