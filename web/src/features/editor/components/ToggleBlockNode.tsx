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
          const ownerDoc = el.ownerDocument ?? document;
          const wrap = ownerDoc.createElement('div');
          for (const child of Array.from(el.childNodes)) {
            if (child.nodeType === 1 && (child as Element).tagName.toLowerCase() === 'summary') {
              continue;
            }
            wrap.appendChild(child.cloneNode(true));
          }
          const isBlank =
            wrap.childNodes.length === 0 ||
            Array.from(wrap.childNodes).every(
              (n) => n.nodeType === 3 && !(n.textContent ?? '').trim()
            );
          if (isBlank) {
            while (wrap.firstChild) wrap.removeChild(wrap.firstChild);
            wrap.appendChild(ownerDoc.createElement('p'));
          }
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
