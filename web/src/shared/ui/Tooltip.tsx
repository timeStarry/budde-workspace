import { type ReactElement, type ReactNode } from 'react';
import { Tooltip as BaseTooltip } from '@base-ui/react/tooltip';

export function TooltipProvider({ children }: { children: ReactNode }) {
  return (
    <BaseTooltip.Provider delay={350} closeDelay={80}>
      {children}
    </BaseTooltip.Provider>
  );
}

/**
 * Accessible Tooltip powered by @base-ui/react/tooltip.
 * Uses the `render` prop to attach directly to interactive buttons without nesting.
 */
export function Tooltip({
  content,
  shortcut,
  side = 'right',
  sideOffset = 8,
  children,
}: {
  content: ReactNode;
  shortcut?: string;
  side?: 'top' | 'right' | 'bottom' | 'left';
  sideOffset?: number;
  children: ReactElement;
}) {
  return (
    <BaseTooltip.Root>
      <BaseTooltip.Trigger render={children} />
      <BaseTooltip.Portal>
        <BaseTooltip.Positioner className="budde-tooltip-positioner" side={side} sideOffset={sideOffset}>
          <BaseTooltip.Popup className="budde-tooltip-popup">
            <span>{content}</span>
            {shortcut ? <kbd className="budde-tooltip-kbd">{shortcut}</kbd> : null}
          </BaseTooltip.Popup>
        </BaseTooltip.Positioner>
      </BaseTooltip.Portal>
    </BaseTooltip.Root>
  );
}
