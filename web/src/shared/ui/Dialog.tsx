import { useEffect, useId, useRef, type ReactNode } from 'react';
import { escapeStack } from './escapeStack';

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

const supportsClosedBy =
  typeof HTMLDialogElement !== 'undefined' &&
  'closedBy' in HTMLDialogElement.prototype;

/**
 * Accessible native <dialog> wrapper following Modern Web Guidance:
 * - No redundant role="dialog" or aria-modal (native showModal() provides both).
 * - Zero dangling aria-labelledby.
 * - Resets dialog.returnValue = '' on close to avoid stale values.
 * - Safari fallback requires both pointerdown and pointerup outside rect.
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
  const ref = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  const layerId = useId();

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    if (open) {
      if (!el.open) el.showModal();
      return escapeStack.push(layerId, 4, () => {
        if (closedBy !== 'none' && el.open) el.close();
      });
    } else if (el.open) {
      el.close();
    }
  }, [open, closedBy, layerId]);

  useEffect(() => {
    const el = ref.current;
    if (!el) return;

    const outside = (e: PointerEvent) => {
      const r = el.getBoundingClientRect();
      return e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom;
    };
    let pressedOutside = false;

    const onClose = () => {
      el.returnValue = '';
      onOpenChange(false);
    };
    const onCancel = (e: Event) => {
      if (closedBy === 'none' || !escapeStack.isTop(layerId)) {
        e.preventDefault();
        if (!escapeStack.isTop(layerId)) escapeStack.dismissTop();
      }
    };
    const onPointerDown = (e: PointerEvent) => {
      if (supportsClosedBy || closedBy !== 'any' || e.button !== 0) return;
      pressedOutside = outside(e);
    };
    const onPointerUp = (e: PointerEvent) => {
      if (supportsClosedBy || closedBy !== 'any' || !pressedOutside) return;
      pressedOutside = false;
      if (escapeStack.isTop(layerId) && outside(e) && el.open) {
        el.close();
      }
    };

    el.addEventListener('close', onClose);
    el.addEventListener('cancel', onCancel);
    el.addEventListener('pointerdown', onPointerDown);
    el.addEventListener('pointerup', onPointerUp);
    return () => {
      el.removeEventListener('close', onClose);
      el.removeEventListener('cancel', onCancel);
      el.removeEventListener('pointerdown', onPointerDown);
      el.removeEventListener('pointerup', onPointerUp);
    };
  }, [closedBy, layerId, onOpenChange]);

  const variantClass = variant === 'command' ? 'budde-cmd-dialog' : 'budde-modal-dialog';

  return (
    <dialog
      ref={ref}
      aria-labelledby={title ? titleId : undefined}
      aria-label={title ? undefined : ariaLabel}
      className={[variantClass, className].filter(Boolean).join(' ')}
      {...({ closedby: closedBy } as Record<string, string>)}
    >
      {title ? (
        <header className="budde-dialog-header">
          <h2 id={titleId} className="budde-dialog-title">
            {title}
          </h2>
          <button
            type="button"
            className="budde-icon-btn"
            aria-label="关闭对话框"
            onClick={() => ref.current?.close()}
          >
            ×
          </button>
        </header>
      ) : null}
      {children}
    </dialog>
  );
}
