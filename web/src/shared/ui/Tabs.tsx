import { type ReactNode } from 'react';
import { Tabs as BaseTabs } from '@base-ui/react/tabs';

export interface SegmentedTabItem<T extends string> {
  value: T;
  label: ReactNode;
  title?: string;
  disabled?: boolean;
  className?: string;
}

/**
 * Accessible segmented tabs powered by @base-ui/react/tabs.
 * Provides ArrowLeft/ArrowRight keyboard navigation, Home/End, proper ARIA states,
 * and a subtle sliding active indicator driven by Base UI geometry CSS vars.
 */
export function SegmentedTabs<T extends string>({
  value,
  onValueChange,
  items,
  ariaLabel,
  className,
}: {
  value: T;
  onValueChange: (next: T) => void;
  items: Array<SegmentedTabItem<T>>;
  ariaLabel: string;
  className?: string;
}) {
  return (
    <BaseTabs.Root
      value={value}
      onValueChange={(next) => {
        if (next !== null && next !== undefined) {
          onValueChange(next as T);
        }
      }}
    >
      <BaseTabs.List
        aria-label={ariaLabel}
        className={['wb-mode-switch budde-tabs-list', className].filter(Boolean).join(' ')}
      >
        <BaseTabs.Indicator className="budde-tabs-indicator" />
        {items.map((item) => (
          <BaseTabs.Tab
            key={item.value}
            value={item.value}
            disabled={item.disabled}
            title={item.title}
            className={['wb-mode-btn budde-tabs-tab', value === item.value ? 'is-active' : '', item.className]
              .filter(Boolean)
              .join(' ')}
          >
            {item.label}
          </BaseTabs.Tab>
        ))}
      </BaseTabs.List>
    </BaseTabs.Root>
  );
}
