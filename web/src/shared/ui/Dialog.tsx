import { type ReactNode } from 'react';
import { Dialog as BaseDialog } from '@base-ui/react/dialog';

interface DialogBaseProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  variant?: 'command' | 'modal';
  closedBy?: 'any' | 'closerequest' | 'none';
  className?: string;
  children: ReactNode;
}

export type DialogProps =
  | (DialogBaseProps & { title: string; ariaLabel?: never })
  | (DialogBaseProps & { title?: undefined; ariaLabel: string });

/**
 * Accessible modal dialog powered by @base-ui/react/dialog.
 * Keeps focus trap, scroll lock, escape handling, portal stacking, and
 * smooth enter/exit transitions unified across desktop and mobile browsers.
 */
export function Dialog({
  open,
  onOpenChange,
  variant = 'modal',
  closedBy = 'any',
  title,
  ariaLabel,
  className,
  children,
}: DialogProps) {
  const variantClass = variant === 'command' ? 'budde-cmd-dialog' : 'budde-modal-dialog';

  return (
    <BaseDialog.Root
      open={open}
      modal={true}
      disablePointerDismissal={closedBy !== 'any'}
      onOpenChange={(next, details) => {
        if (!next && closedBy === 'none' && details?.reason === 'escape-key') {
          return;
        }
        onOpenChange(next);
      }}
    >
      <BaseDialog.Portal>
        <BaseDialog.Backdrop className="budde-dialog-backdrop" />
        <BaseDialog.Popup
          aria-label={title ? undefined : ariaLabel}
          className={[variantClass, className].filter(Boolean).join(' ')}
        >
          {title ? (
            <header className="budde-dialog-header">
              <BaseDialog.Title className="budde-dialog-title">{title}</BaseDialog.Title>
              <BaseDialog.Close className="budde-icon-btn" aria-label="关闭对话框">
                ×
              </BaseDialog.Close>
            </header>
          ) : null}
          {children}
        </BaseDialog.Popup>
      </BaseDialog.Portal>
    </BaseDialog.Root>
  );
}
