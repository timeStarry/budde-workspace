import { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { type Editor } from '@tiptap/react';
import { computePosition, flip, offset, shift } from '@floating-ui/dom';
import { CALLOUT_META, type CalloutKind } from './calloutUtils';

const CALLOUT_ORDER: CalloutKind[] = ['note', 'tip', 'important', 'warning', 'caution'];

export function CalloutFloatingBar({
  editor,
  readOnly,
}: {
  editor: Editor | null;
  readOnly: boolean;
}) {
  const barRef = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  const [kind, setKind] = useState<CalloutKind>('note');
  const [title, setTitle] = useState('');

  useEffect(() => {
    if (!editor || readOnly) {
      setOpen(false);
      return;
    }

    const sync = () => {
      if (!editor.isActive('blockquote')) {
        setOpen(false);
        return;
      }
      const attrs = editor.getAttributes('blockquote') as Record<string, unknown>;
      const rawKind = String(attrs['data-callout'] ?? '').toLowerCase();
      if (!(rawKind in CALLOUT_META)) {
        setOpen(false);
        return;
      }
      const k = rawKind as CalloutKind;
      setKind(k);
      setTitle(String(attrs['data-callout-title'] ?? CALLOUT_META[k].label));
      setOpen(true);

      requestAnimationFrame(() => {
        const barEl = barRef.current;
        if (!barEl) return;
        const { from } = editor.state.selection;
        let dom = editor.view.nodeDOM(from) as Node | null;
        if (!dom) {
          const r = editor.view.domAtPos(from);
          dom = r.node;
        }
        const el = dom instanceof HTMLElement ? dom : dom?.parentElement ?? null;
        const bq = el?.closest('blockquote[data-callout]');
        if (!bq) return;
        void computePosition(bq, barEl, {
          strategy: 'fixed',
          placement: 'top-start',
          middleware: [offset(6), flip({ padding: 8 }), shift({ padding: 8 })],
        }).then(({ x, y }) => {
          barEl.style.left = `${x}px`;
          barEl.style.top = `${y}px`;
          barEl.style.visibility = 'visible';
        });
      });
    };

    sync();
    editor.on('selectionUpdate', sync);
    editor.on('transaction', sync);
    return () => {
      editor.off('selectionUpdate', sync);
      editor.off('transaction', sync);
    };
  }, [editor, readOnly]);

  if (!open || !editor || typeof document === 'undefined') return null;

  const applyKind = (next: CalloutKind) => {
    const prevDefault = CALLOUT_META[kind].label;
    const nextTitle = !title.trim() || title === prevDefault ? CALLOUT_META[next].label : title;
    setKind(next);
    setTitle(nextTitle);
    editor
      .chain()
      .focus()
      .updateAttributes('blockquote', {
        'data-callout': next,
        'data-callout-title': nextTitle,
      })
      .run();
  };

  const applyTitle = (nextTitle: string) => {
    setTitle(nextTitle);
    editor
      .chain()
      .updateAttributes('blockquote', {
        'data-callout': kind,
        'data-callout-title': nextTitle.trim() || CALLOUT_META[kind].label,
      })
      .run();
  };

  const convertToQuote = () => {
    editor
      .chain()
      .focus()
      .updateAttributes('blockquote', {
        'data-callout': null,
        'data-callout-title': null,
      })
      .run();
  };

  return createPortal(
    <div
      ref={barRef}
      className="wb-callout-bar"
      style={{ position: 'fixed', left: 0, top: 0, visibility: 'hidden' }}
      role="toolbar"
      aria-label="提示块样式"
      onMouseDown={(e) => {
        if ((e.target as HTMLElement).tagName !== 'INPUT') e.preventDefault();
      }}
    >
      <div className="wb-callout-swatches">
        {CALLOUT_ORDER.map((k) => {
          const meta = CALLOUT_META[k];
          return (
            <button
              key={k}
              type="button"
              className={`wb-callout-swatch is-${meta.tone} ${kind === k ? 'is-selected' : ''}`}
              title={meta.label}
              aria-label={`设为${meta.label}`}
              onClick={() => applyKind(k)}
            />
          );
        })}
      </div>
      <span className="wb-callout-bar-sep" aria-hidden="true" />
      <input
        type="text"
        className="wb-callout-title-input"
        aria-label="提示块标题"
        value={title}
        placeholder={CALLOUT_META[kind].label}
        onChange={(e) => applyTitle(e.target.value)}
      />
      <span className="wb-callout-bar-sep" aria-hidden="true" />
      <button type="button" className="wb-callout-bar-btn" onClick={convertToQuote}>
        普通引用
      </button>
    </div>,
    document.body
  );
}
