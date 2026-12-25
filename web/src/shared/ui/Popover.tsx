import { type ReactNode } from 'react';
import { Popover as BasePopover } from '@base-ui/react/popover';

/**
 * Floating Popover powered by @base-ui/react/popover with auto-flip positioning
 * and proper z-index layering above modals.
 */
export function Popover({
  trigger,
  open,
  onOpenChange,
  side = 'bottom',
  align = 'start',
  sideOffset = 6,
  ariaLabel,
  className,
  children,
}: {
  trigger: ReactNode;
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  side?: 'top' | 'right' | 'bottom' | 'left';
  align?: 'start' | 'center' | 'end';
  sideOffset?: number;
  ariaLabel?: string;
  className?: string;
  children: ReactNode;
}) {
  return (
    <BasePopover.Root open={open} onOpenChange={(next) => onOpenChange?.(next)}>
      <BasePopover.Trigger className="budde-dropdown-trigger" aria-label={ariaLabel}>
        {trigger}
      </BasePopover.Trigger>
      <BasePopover.Portal>
        <BasePopover.Positioner className="budde-menu-positioner" side={side} align={align} sideOffset={sideOffset}>
          <BasePopover.Popup className={['budde-popover-popup', className].filter(Boolean).join(' ')}>
            {children}
          </BasePopover.Popup>
        </BasePopover.Positioner>
      </BasePopover.Portal>
    </BasePopover.Root>
  );
}
