import { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import type { Editor } from '@tiptap/react';
import { computePosition, flip, offset, shift } from '@floating-ui/dom';
import { Columns3, Rows3, Trash2 } from 'lucide-react';

export function TableFloatingBar({
  editor,
  readOnly,
}: {
  editor: Editor | null;
  readOnly: boolean;
}) {
  const barRef = useRef<HTMLDivElement>(null);
  const [visible, setVisible] = useState(false);

  useEffect(() => {
    if (!editor || readOnly) {
      setVisible(false);
      return;
    }

    const update = () => {
      if (!editor.isActive('table')) {
        setVisible(false);
        return;
      }
      const { from } = editor.state.selection;
      const domAtPos = editor.view.domAtPos(from);
      const baseNode = domAtPos.node instanceof Element ? domAtPos.node : domAtPos.node.parentElement;
      const tableEl = baseNode?.closest('table');
      if (!tableEl) {
        setVisible(false);
        return;
      }
      setVisible(true);
      requestAnimationFrame(() => {
        if (!barRef.current) return;
        void computePosition(tableEl, barRef.current, {
          strategy: 'fixed',
          placement: 'top-start',
          middleware: [offset(6), flip({ padding: 8 }), shift({ padding: 8 })],
        }).then(({ x, y }) => {
          if (!barRef.current) return;
          barRef.current.style.left = `${x}px`;
          barRef.current.style.top = `${y}px`;
          barRef.current.style.visibility = 'visible';
        });
      });
    };

    editor.on('selectionUpdate', update);
    editor.on('transaction', update);
    window.addEventListener('scroll', update, true);
    window.addEventListener('resize', update);
    update();
    return () => {
      editor.off('selectionUpdate', update);
      editor.off('transaction', update);
      window.removeEventListener('scroll', update, true);
      window.removeEventListener('resize', update);
    };
  }, [editor, readOnly]);

  if (!editor || readOnly || !visible || typeof document === 'undefined') return null;

  const btn = (label: string, title: string, onClick: () => void, danger = false) => (
    <button
      type="button"
      className={`wb-table-bar-btn ${danger ? 'is-danger' : ''}`}
      title={title}
      aria-label={title}
      onMouseDown={(e) => e.preventDefault()}
      onClick={onClick}
    >
      {label}
    </button>
  );

  return createPortal(
    <div
      ref={barRef}
      className="wb-table-bar"
      role="toolbar"
      aria-label="表格操作"
      style={{ position: 'fixed', left: 0, top: 0, visibility: 'hidden' }}
    >
      <Rows3 size={12} aria-hidden="true" className="wb-table-bar-icon" />
      {btn('+ 上行', '在上方插入行', () => editor.chain().focus().addRowBefore().run())}
      {btn('+ 下行', '在下方插入行', () => editor.chain().focus().addRowAfter().run())}
      {btn('删行', '删除当前行', () => editor.chain().focus().deleteRow().run())}
      <span className="wb-bubble-sep" aria-hidden="true" />
      <Columns3 size={12} aria-hidden="true" className="wb-table-bar-icon" />
      {btn('+ 左列', '在左侧插入列', () => editor.chain().focus().addColumnBefore().run())}
      {btn('+ 右列', '在右侧插入列', () => editor.chain().focus().addColumnAfter().run())}
      {btn('删列', '删除当前列', () => editor.chain().focus().deleteColumn().run())}
      <span className="wb-bubble-sep" aria-hidden="true" />
      <button
        type="button"
        className="wb-table-bar-btn is-danger"
        title="删除整个表格"
        aria-label="删除整个表格"
        onMouseDown={(e) => e.preventDefault()}
        onClick={() => editor.chain().focus().deleteTable().run()}
      >
        <Trash2 size={12} /> 删表
      </button>
    </div>,
    document.body
  );
}
