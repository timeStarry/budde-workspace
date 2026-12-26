import { useState } from 'react';
import { Node, NodeViewContent, NodeViewWrapper, ReactNodeViewRenderer, mergeAttributes, type NodeViewProps } from '@tiptap/react';
import { ChevronRight } from 'lucide-react';

function DetailsBlockView({ node, updateAttributes, editor }: NodeViewProps) {
  const [open, setOpen] = useState(true);
  const summary = String(node.attrs.summary ?? '折叠标题');
  const readOnly = !editor.isEditable;

  return (
    <NodeViewWrapper className={`wb-toggle-block ${open ? 'is-open' : ''}`} data-type="details">
      <div className="wb-toggle-head" contentEditable={false}>
        <button
          type="button"
          className="wb-toggle-chev"
          aria-label={open ? '折叠内容' : '展开内容'}
          aria-expanded={open}
          onClick={() => setOpen((v) => !v)}
        >
          <ChevronRight size={14} className={open ? 'is-rotated' : ''} />
        </button>
        <input
          type="text"
          className="wb-toggle-summary"
          value={summary}
          readOnly={readOnly}
          placeholder="折叠标题"
          aria-label="折叠块标题"
          onChange={(e) => updateAttributes({ summary: e.target.value })}
        />
      </div>
      <div className="wb-toggle-body" style={open ? undefined : { display: 'none' }}>
        <NodeViewContent />
      </div>
    </NodeViewWrapper>
  );
}

export const DetailsBlock = Node.create({
  name: 'detailsBlock',
  group: 'block',
  content: 'block+',
  defining: true,

  addAttributes() {
    return {
      summary: {
        default: '折叠标题',
        parseHTML: (el) => {
          const sumEl = el.querySelector(':scope > summary');
          return (sumEl?.textContent ?? el.getAttribute('data-summary') ?? '折叠标题').trim() || '折叠标题';
        },
        renderHTML: (attrs) => ({
          'data-summary': String(attrs.summary ?? '折叠标题'),
        }),
      },
    };
  },

  parseHTML() {
    return [
      {
        tag: 'details',
        contentElement: (el) => {
          const clone = el.cloneNode(true) as HTMLElement;
          const sum = clone.querySelector(':scope > summary');
          sum?.remove();
          const wrap = document.createElement('div');
          wrap.innerHTML = clone.innerHTML.trim() || '<p></p>';
          return wrap;
        },
      },
    ];
  },

  renderHTML({ HTMLAttributes, node }) {
    return [
      'details',
      mergeAttributes(HTMLAttributes, { 'data-summary': String(node.attrs.summary ?? '折叠标题') }),
      ['div', { class: 'wb-toggle-content' }, 0],
    ];
  },

  addNodeView() {
    return ReactNodeViewRenderer(DetailsBlockView);
  },
});
