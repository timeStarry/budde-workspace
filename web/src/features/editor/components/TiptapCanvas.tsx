import { useEffect, useId, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { EditorContent, useEditor } from '@tiptap/react';
import StarterKit from '@tiptap/starter-kit';
import TaskList from '@tiptap/extension-task-list';
import TaskItem from '@tiptap/extension-task-item';
import { Table } from '@tiptap/extension-table';
import TableRow from '@tiptap/extension-table-row';
import TableCell from '@tiptap/extension-table-cell';
import TableHeader from '@tiptap/extension-table-header';
import Link from '@tiptap/extension-link';
import Image from '@tiptap/extension-image';
import Placeholder from '@tiptap/extension-placeholder';
import { computePosition, flip, offset, shift } from '@floating-ui/dom';
import { Marked } from 'marked';
import DOMPurify from 'dompurify';
import { Bold, Code, Italic, Link2, List, ListChecks, Quote, Strikethrough } from 'lucide-react';
import { escapeStack } from '../../../shared/ui/escapeStack';
import { resolveSpaceAssetUrls } from '../upload/mediaUpload';

const tiptapMarked = new Marked({ gfm: true, breaks: false });
tiptapMarked.use({
  renderer: {
    checkbox({ checked }: { checked: boolean }) {
      return `<span data-budde-cb="${checked ? '1' : '0'}"></span>`;
    },
  },
});

const CANONICAL_ASSET_REF_RE = /^assets\/[0-9a-f]{2}\/[0-9a-f]{64}\.[a-z0-9]{1,16}$/i;

export function sanitizeAssetRef(val: string | null | undefined): string | null {
  return val && CANONICAL_ASSET_REF_RE.test(val) ? val : null;
}

export const BuddeImage = Image.extend({
  addAttributes() {
    return {
      ...this.parent?.(),
      'data-budde-asset-ref': {
        default: null,
        parseHTML: (el) => sanitizeAssetRef(el.getAttribute('data-budde-asset-ref')),
        renderHTML: (attrs) => {
          const ref = sanitizeAssetRef(attrs['data-budde-asset-ref'] as string | null);
          return ref ? { 'data-budde-asset-ref': ref } : {};
        },
      },
    };
  },
});

export const BuddeLink = Link.extend({
  addAttributes() {
    return {
      ...this.parent?.(),
      'data-budde-asset-ref': {
        default: null,
        parseHTML: (el) => sanitizeAssetRef(el.getAttribute('data-budde-asset-ref')),
        renderHTML: (attrs) => {
          const ref = sanitizeAssetRef(attrs['data-budde-asset-ref'] as string | null);
          return ref ? { 'data-budde-asset-ref': ref } : {};
        },
      },
    };
  },
});

export function markdownToSafeHtml(md: string, spaceId: string): string {
  // Replace GFM task-list checkboxes with inert markers before DOMPurify strips <input>,
  // then upgrade those markers to native Tiptap taskList / taskItem nodes safely.
  const rendered = tiptapMarked.parse(md || '', { async: false }) as string;
  const resolved = resolveSpaceAssetUrls(rendered, spaceId);
  const clean = DOMPurify.sanitize(resolved, { ADD_ATTR: ['data-budde-asset-ref'] });
  const doc = new DOMParser().parseFromString(clean, 'text/html');
  for (const el of Array.from(doc.querySelectorAll('[data-budde-asset-ref]'))) {
    if (!sanitizeAssetRef(el.getAttribute('data-budde-asset-ref'))) {
      el.removeAttribute('data-budde-asset-ref');
    }
  }
  for (const ul of Array.from(doc.querySelectorAll('ul'))) {
    const lis = Array.from(ul.children).filter((c) => c.tagName.toLowerCase() === 'li');
    const isTaskList = lis.length > 0 && lis.every((li) => li.querySelector(':scope > span[data-budde-cb], :scope > p > span[data-budde-cb]') !== null);
    if (!isTaskList) continue;
    ul.setAttribute('data-type', 'taskList');
    for (const li of lis) {
      const marker = li.querySelector(':scope > span[data-budde-cb], :scope > p > span[data-budde-cb]');
      const checked = marker?.getAttribute('data-budde-cb') === '1';
      marker?.remove();
      li.setAttribute('data-type', 'taskItem');
      li.setAttribute('data-checked', checked ? 'true' : 'false');
    }
  }
  return doc.body.innerHTML;
}

/** Lightweight HTML -> Markdown serializer for edited ProseMirror output. */
export function htmlToMarkdown(html: string): string {
  const doc = new DOMParser().parseFromString(html, 'text/html');
  const walkNode = (node: Node): string => {
    if (node.nodeType === Node.TEXT_NODE) {
      return node.textContent ?? '';
    }
    if (node.nodeType !== Node.ELEMENT_NODE) return '';
    const el = node as HTMLElement;
    const tag = el.tagName.toLowerCase();
    const inner = () => Array.from(el.childNodes).map(walkNode).join('');

    switch (tag) {
      case 'h1': return `# ${inner()}\n\n`;
      case 'h2': return `## ${inner()}\n\n`;
      case 'h3': return `### ${inner()}\n\n`;
      case 'h4': return `#### ${inner()}\n\n`;
      case 'p': return `${inner()}\n\n`;
      case 'br': return '\n';
      case 'strong': case 'b': return `**${inner()}**`;
      case 'em': case 'i': return `*${inner()}*`;
      case 's': case 'del': return `~~${inner()}~~`;
      case 'code': {
        if (el.parentElement?.tagName.toLowerCase() === 'pre') return inner();
        return `\`${inner()}\``;
      }
      case 'pre': return `\`\`\`\n${el.textContent ?? ''}\n\`\`\`\n\n`;
      case 'blockquote': return inner().trim().split('\n').map((l) => `> ${l}`).join('\n') + '\n\n';
      case 'hr': return '---\n\n';
      case 'a': {
        const refAttr = sanitizeAssetRef(el.getAttribute('data-budde-asset-ref'));
        return `[${inner()}](${refAttr ?? el.getAttribute('href') ?? ''})`;
      }
      case 'img': {
        const refAttr = sanitizeAssetRef(el.getAttribute('data-budde-asset-ref'));
        if (refAttr) {
          return `![${el.getAttribute('alt') ?? ''}](${refAttr})`;
        }
        const src = el.getAttribute('src') ?? '';
        return `![${el.getAttribute('alt') ?? ''}](${src})`;
      }
      case 'ul': {
        if (el.getAttribute('data-type') === 'taskList') {
          return Array.from(el.children).map((li) => {
            const checked = li.getAttribute('data-checked') === 'true';
            return `- [${checked ? 'x' : ' '}] ${Array.from(li.childNodes).map(walkNode).join('').trim()}`;
          }).join('\n') + '\n\n';
        }
        return Array.from(el.children).map((li) => `- ${Array.from(li.childNodes).map(walkNode).join('').trim()}`).join('\n') + '\n\n';
      }
      case 'ol':
        return Array.from(el.children).map((li, idx) => `${idx + 1}. ${Array.from(li.childNodes).map(walkNode).join('').trim()}`).join('\n') + '\n\n';
      case 'li': return inner();
      case 'table': {
        const rows = Array.from(el.querySelectorAll('tr'));
        if (rows.length === 0) return '';
        const mdRows = rows.map((r) => `| ${Array.from(r.children).map((c) => c.textContent?.trim() ?? '').join(' | ')} |`);
        const cols = rows[0]!.children.length;
        mdRows.splice(1, 0, `| ${Array(cols).fill('---').join(' | ')} |`);
        return mdRows.join('\n') + '\n\n';
      }
      default: return inner();
    }
  };
  return Array.from(doc.body.childNodes).map(walkNode).join('').replace(/\n{3,}/g, '\n\n').trimEnd() + '\n';
}

const SLASH_ITEMS = [
  { id: 'h1', label: '标题 1', alias: 'h1 title' },
  { id: 'h2', label: '标题 2', alias: 'h2' },
  { id: 'h3', label: '标题 3', alias: 'h3' },
  { id: 'ul', label: '无序列表', alias: 'ul list' },
  { id: 'task', label: '任务列表', alias: 'todo task' },
  { id: 'quote', label: '引用块', alias: 'quote callout' },
  { id: 'code', label: '代码块', alias: 'code' },
  { id: 'hr', label: '分割线', alias: 'hr divider' },
  { id: 'table', label: '表格', alias: 'table' },
  { id: 'image', label: '上传图片', alias: 'image upload' },
  { id: 'artifact', label: '上传子 HTML 产物', alias: 'html artifact' },
];

export function TiptapCanvas({
  spaceId,
  value,
  readOnly = false,
  onChange,
  onCompositionChange,
  onRequestUploadImage,
  onRequestUploadArtifact,
}: {
  spaceId: string;
  value: string;
  readOnly?: boolean;
  onChange: (nextMarkdown: string) => void;
  onCompositionChange: (composing: boolean) => void;
  onRequestUploadImage: () => void;
  onRequestUploadArtifact: () => void;
}) {
  const lastEmittedRef = useRef<string>(value);
  const bubbleRef = useRef<HTMLDivElement>(null);
  const slashRef = useRef<HTMLDivElement>(null);
  const linkInputRef = useRef<HTMLInputElement>(null);
  const slashLayerId = useId();
  const [bubbleVisible, setBubbleVisible] = useState(false);
  const [linkPromptOpen, setLinkPromptOpen] = useState(false);
  const [linkUrlDraft, setLinkUrlDraft] = useState('');
  const [slashOpen, setSlashOpen] = useState(false);
  const [slashQuery, setSlashQuery] = useState('');
  const [slashIdx, setSlashIdx] = useState(0);

  const filteredSlash = SLASH_ITEMS.filter(
    (it) =>
      !slashQuery ||
      it.label.toLowerCase().includes(slashQuery.toLowerCase()) ||
      it.alias.toLowerCase().includes(slashQuery.toLowerCase())
  );

  const slashOpenRef = useRef(false);
  const slashIdxRef = useRef(0);
  const filteredSlashRef = useRef(filteredSlash);
  const runSlashRef = useRef<(id: string) => void>(() => {});
  slashOpenRef.current = slashOpen;
  slashIdxRef.current = slashIdx;
  filteredSlashRef.current = filteredSlash;

  const editor = useEditor({
    extensions: [
      StarterKit,
      TaskList,
      TaskItem.configure({ nested: true }),
      Table.configure({ resizable: false }),
      TableRow,
      TableHeader,
      TableCell,
      BuddeLink.configure({ openOnClick: false }),
      BuddeImage,
      Placeholder.configure({ placeholder: '输入 / 插入块，或直接开始写作…' }),
    ],
    editable: !readOnly,
    content: markdownToSafeHtml(value, spaceId),
    editorProps: {
      handleKeyDown: (_view, event) => {
        if (!slashOpenRef.current || filteredSlashRef.current.length === 0) return false;
        const len = filteredSlashRef.current.length;
        if (event.key === 'ArrowDown') {
          event.preventDefault();
          setSlashIdx((i) => (i + 1) % len);
          return true;
        }
        if (event.key === 'ArrowUp') {
          event.preventDefault();
          setSlashIdx((i) => (i - 1 + len) % len);
          return true;
        }
        if (event.key === 'Enter') {
          event.preventDefault();
          const chosen = filteredSlashRef.current[slashIdxRef.current];
          if (chosen) runSlashRef.current(chosen.id);
          return true;
        }
        if (event.key === 'Escape') {
          event.preventDefault();
          setSlashOpen(false);
          return true;
        }
        return false;
      },
    },
    onUpdate: ({ editor: ed }) => {
      const md = htmlToMarkdown(ed.getHTML());
      lastEmittedRef.current = md;
      onChange(md);

      // Lightweight slash trigger on empty line starting with '/'
      const { from } = ed.state.selection;
      const lineText = ed.state.doc.textBetween(Math.max(0, from - 20), from, '\n', ' ');
      const m = /(?:^|\n)\/([a-zA-Z0-9]*)$/.exec(lineText);
      if (m) {
        setSlashOpen(true);
        setSlashQuery(m[1] ?? '');
        setSlashIdx(0);
      } else {
        setSlashOpen(false);
      }
    },
    onSelectionUpdate: ({ editor: ed }) => {
      const { empty, from, to } = ed.state.selection;
      if (empty || readOnly) {
        setBubbleVisible(false);
        setLinkPromptOpen(false);
        return;
      }
      setBubbleVisible(true);
      const start = ed.view.coordsAtPos(from);
      const end = ed.view.coordsAtPos(to);
      const virtualEl = {
        getBoundingClientRect: () => ({
          width: Math.abs(end.left - start.left),
          height: Math.abs(end.bottom - start.top) || 20,
          x: Math.min(start.left, end.left),
          y: Math.min(start.top, end.top),
          top: Math.min(start.top, end.top),
          left: Math.min(start.left, end.left),
          right: Math.max(start.left, end.left),
          bottom: Math.max(start.bottom, end.bottom),
        }),
      };
      if (bubbleRef.current) {
        void computePosition(virtualEl, bubbleRef.current, {
          strategy: 'fixed',
          placement: 'top',
          middleware: [offset(8), flip({ padding: 8 }), shift({ padding: 8 })],
        }).then(({ x, y }) => {
          if (bubbleRef.current) {
            bubbleRef.current.style.left = `${x}px`;
            bubbleRef.current.style.top = `${y}px`;
          }
        });
      }
    },
  });

  useEffect(() => {
    if (!editor) return;
    editor.setEditable(!readOnly);
  }, [editor, readOnly]);

  useEffect(() => {
    if (!editor) return;
    if (value !== lastEmittedRef.current) {
      lastEmittedRef.current = value;
      editor.commands.setContent(markdownToSafeHtml(value, spaceId), { emitUpdate: false });
    }
  }, [value, spaceId, editor]);

  // Float the slash insert menu anchored to the live caret (never pushes document text).
  useEffect(() => {
    if (!slashOpen || !editor || !slashRef.current) return;
    const menuEl = slashRef.current;
    const reposition = () => {
      try {
        const { from } = editor.state.selection;
        const caret = editor.view.coordsAtPos(from);
        const virtualCaret = {
          getBoundingClientRect: () => ({
            width: 0,
            height: Math.max(18, caret.bottom - caret.top),
            x: caret.left,
            y: caret.top,
            top: caret.top,
            left: caret.left,
            right: caret.left,
            bottom: caret.bottom,
          }),
        };
        void computePosition(virtualCaret, menuEl, {
          strategy: 'fixed',
          placement: 'bottom-start',
          middleware: [offset(6), flip({ padding: 8 }), shift({ padding: 8 })],
        }).then(({ x, y }) => {
          menuEl.style.left = `${x}px`;
          menuEl.style.top = `${y}px`;
          menuEl.style.visibility = 'visible';
        });
      } catch {
        setSlashOpen(false);
      }
    };
    reposition();
    window.addEventListener('scroll', reposition, true);
    window.addEventListener('resize', reposition);
    const onOutside = (e: MouseEvent) => {
      if (!slashRef.current?.contains(e.target as Node)) {
        setSlashOpen(false);
      }
    };
    document.addEventListener('mousedown', onOutside);
    const unregEsc = escapeStack.push(slashLayerId, 2, () => setSlashOpen(false));
    return () => {
      window.removeEventListener('scroll', reposition, true);
      window.removeEventListener('resize', reposition);
      document.removeEventListener('mousedown', onOutside);
      unregEsc();
    };
  }, [slashOpen, slashQuery, editor, slashLayerId]);

  const runSlash = (id: string) => {
    if (!editor) return;
    const { from } = editor.state.selection;
    editor.chain().focus().deleteRange({ from: Math.max(0, from - slashQuery.length - 1), to: from }).run();
    setSlashOpen(false);
    switch (id) {
      case 'h1': editor.chain().focus().toggleHeading({ level: 1 }).run(); break;
      case 'h2': editor.chain().focus().toggleHeading({ level: 2 }).run(); break;
      case 'h3': editor.chain().focus().toggleHeading({ level: 3 }).run(); break;
      case 'ul': editor.chain().focus().toggleBulletList().run(); break;
      case 'task': editor.chain().focus().toggleTaskList().run(); break;
      case 'quote': editor.chain().focus().toggleBlockquote().run(); break;
      case 'code': editor.chain().focus().toggleCodeBlock().run(); break;
      case 'hr': editor.chain().focus().setHorizontalRule().run(); break;
      case 'table': editor.chain().focus().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run(); break;
      case 'image': onRequestUploadImage(); break;
      case 'artifact': onRequestUploadArtifact(); break;
    }
  };
  runSlashRef.current = runSlash;

  const applyInlineLink = () => {
    const trimmed = linkUrlDraft.trim();
    if (trimmed) {
      editor?.chain().focus().unsetLink().setLink({ href: trimmed }).run();
    }
    setLinkPromptOpen(false);
    setLinkUrlDraft('');
  };

  return (
    <div
      className="budde-prose"
      onCompositionStart={() => onCompositionChange(true)}
      onCompositionEnd={() => onCompositionChange(false)}
    >
      <div
        ref={bubbleRef}
        className="wb-bubble-bar"
        style={{
          position: 'fixed',
          display: bubbleVisible ? 'inline-flex' : 'none',
        }}
      >
        {linkPromptOpen ? (
          <div className="wb-bubble-link-form">
            <input
              ref={linkInputRef}
              type="url"
              className="budde-input is-compact"
              style={{ width: '210px', height: '24px' }}
              placeholder="https://example.com"
              value={linkUrlDraft}
              onChange={(e) => setLinkUrlDraft(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') {
                  e.preventDefault();
                  applyInlineLink();
                } else if (e.key === 'Escape') {
                  e.preventDefault();
                  setLinkPromptOpen(false);
                  setLinkUrlDraft('');
                }
              }}
            />
            <button type="button" className="budde-btn is-primary is-compact" onClick={applyInlineLink}>
              应用
            </button>
          </div>
        ) : (
          <>
            <button type="button" className="budde-icon-btn" aria-label="加粗" onClick={() => editor?.chain().focus().toggleBold().run()}><Bold size={14} /></button>
            <button type="button" className="budde-icon-btn" aria-label="斜体" onClick={() => editor?.chain().focus().toggleItalic().run()}><Italic size={14} /></button>
            <button type="button" className="budde-icon-btn" aria-label="删除线" onClick={() => editor?.chain().focus().toggleStrike().run()}><Strikethrough size={14} /></button>
            <button type="button" className="budde-icon-btn" aria-label="行内代码" onClick={() => editor?.chain().focus().toggleCode().run()}><Code size={14} /></button>
            <button type="button" className="budde-icon-btn" aria-label="引用" onClick={() => editor?.chain().focus().toggleBlockquote().run()}><Quote size={14} /></button>
            <button type="button" className="budde-icon-btn" aria-label="无序列表" onClick={() => editor?.chain().focus().toggleBulletList().run()}><List size={14} /></button>
            <button type="button" className="budde-icon-btn" aria-label="任务列表" onClick={() => editor?.chain().focus().toggleTaskList().run()}><ListChecks size={14} /></button>
            <button
              type="button"
              className="budde-icon-btn"
              aria-label="插入链接"
              onClick={() => {
                const prevHref = (editor?.getAttributes('link')?.href as string | undefined) ?? '';
                setLinkUrlDraft(prevHref);
                setLinkPromptOpen(true);
                requestAnimationFrame(() => linkInputRef.current?.focus());
              }}
            >
              <Link2 size={14} />
            </button>
          </>
        )}
      </div>

      {slashOpen && filteredSlash.length > 0 && typeof document !== 'undefined'
        ? createPortal(
            <div
              ref={slashRef}
              className="wb-slash-menu"
              style={{ position: 'fixed', left: 0, top: 0, visibility: 'hidden' }}
              role="menu"
              aria-label="斜杠插入菜单"
            >
              {filteredSlash.map((it, idx) => (
                <button
                  key={it.id}
                  type="button"
                  role="menuitem"
                  className={`budde-dropdown-item ${idx === slashIdx ? 'is-active' : ''}`}
                  onMouseEnter={() => setSlashIdx(idx)}
                  onMouseDown={(e) => {
                    e.preventDefault();
                    runSlash(it.id);
                  }}
                >
                  {it.label}
                </button>
              ))}
            </div>,
            document.body
          )
        : null}

      <EditorContent editor={editor} />
    </div>
  );
}

export default TiptapCanvas;
