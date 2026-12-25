import { useEffect, useImperativeHandle, useRef, forwardRef } from 'react';
import { EditorState } from '@codemirror/state';
import { EditorView, keymap, lineNumbers, highlightActiveLine, drawSelection } from '@codemirror/view';
import { defaultKeymap, history, historyKeymap } from '@codemirror/commands';
import { markdown } from '@codemirror/lang-markdown';
import { html } from '@codemirror/lang-html';
import { search, searchKeymap } from '@codemirror/search';

export interface CodeMirrorHandle {
  scrollToLine: (line: number) => void;
  replaceRange: (from: number, to: number, insert: string) => void;
  insertAtCursor: (text: string) => void;
  getScrollElement: () => HTMLElement | null;
}

const buddeTheme = EditorView.theme({
  '&': {
    height: '100%',
    backgroundColor: 'var(--bg-subtle)',
    color: 'var(--text-1)',
    fontFamily: 'var(--font-mono)',
    fontSize: '13px',
  },
  '.cm-content': {
    padding: '18px 20px 64px',
    caretColor: 'var(--accent)',
    fontFamily: 'var(--font-mono)',
  },
  '.cm-gutters': {
    backgroundColor: 'var(--bg-panel)',
    color: 'var(--text-3-aa)',
    borderRight: '1px solid var(--border)',
  },
  '.cm-activeLine': {
    backgroundColor: 'var(--bg-hover)',
  },
  '.cm-selectionBackground, ::selection': {
    backgroundColor: 'var(--bg-active)',
  },
});

export const CodeMirrorCanvas = forwardRef<
  CodeMirrorHandle,
  {
    value: string;
    language?: 'markdown' | 'html';
    readOnly?: boolean;
    onChange?: (next: string) => void;
    onSave?: () => void;
    onScroll?: (scrollTop: number, scrollHeight: number, clientHeight: number) => void;
  }
>(function CodeMirrorCanvas({ value, language = 'markdown', readOnly = false, onChange, onSave, onScroll }, ref) {
  const hostRef = useRef<HTMLDivElement>(null);
  const viewRef = useRef<EditorView | null>(null);
  const onChangeRef = useRef(onChange);
  const onSaveRef = useRef(onSave);
  const onScrollRef = useRef(onScroll);
  onChangeRef.current = onChange;
  onSaveRef.current = onSave;
  onScrollRef.current = onScroll;

  useEffect(() => {
    const host = hostRef.current;
    if (!host) return;
    const langExt = language === 'html' ? html() : markdown();
    const state = EditorState.create({
      doc: value,
      extensions: [
        lineNumbers(),
        highlightActiveLine(),
        drawSelection(),
        history(),
        search(),
        langExt,
        buddeTheme,
        EditorView.lineWrapping,
        EditorState.readOnly.of(readOnly),
        keymap.of([
          {
            key: 'Mod-s',
            run: () => {
              onSaveRef.current?.();
              return true;
            },
          },
          ...searchKeymap,
          ...defaultKeymap,
          ...historyKeymap,
        ]),
        EditorView.updateListener.of((update) => {
          if (update.docChanged && !readOnly) {
            onChangeRef.current?.(update.state.doc.toString());
          }
        }),
      ],
    });
    const view = new EditorView({ state, parent: host });
    viewRef.current = view;

    const scroller = view.scrollDOM;
    const handleScroll = () => {
      onScrollRef.current?.(scroller.scrollTop, scroller.scrollHeight, scroller.clientHeight);
    };
    scroller.addEventListener('scroll', handleScroll, { passive: true });

    return () => {
      scroller.removeEventListener('scroll', handleScroll);
      view.destroy();
      viewRef.current = null;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [language, readOnly]);

  // Sync external updates (e.g. SSE silent reload, revert, task checkbox splice).
  useEffect(() => {
    const view = viewRef.current;
    if (!view) return;
    const cur = view.state.doc.toString();
    if (cur !== value) {
      view.dispatch({
        changes: { from: 0, to: cur.length, insert: value },
      });
    }
  }, [value]);

  useImperativeHandle(ref, () => ({
    scrollToLine: (line: number) => {
      const view = viewRef.current;
      if (!view) return;
      const safeLine = Math.max(1, Math.min(view.state.doc.lines, line));
      const info = view.state.doc.line(safeLine);
      view.dispatch({
        selection: { anchor: info.from },
        effects: EditorView.scrollIntoView(info.from, { y: 'center' }),
      });
      view.focus();
    },
    replaceRange: (from: number, to: number, insert: string) => {
      const view = viewRef.current;
      if (!view) return;
      view.dispatch({ changes: { from, to, insert } });
    },
    insertAtCursor: (text: string) => {
      const view = viewRef.current;
      if (!view) return;
      const sel = view.state.selection.main;
      view.dispatch({
        changes: { from: sel.from, to: sel.to, insert: text },
        selection: { anchor: sel.from + text.length },
      });
      view.focus();
    },
    getScrollElement: () => viewRef.current?.scrollDOM ?? null,
  }));

  return <div ref={hostRef} className="wb-cm-host" />;
});
