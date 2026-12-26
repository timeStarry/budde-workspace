import { useEffect, useId, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { EditorContent, Extension, useEditor } from '@tiptap/react';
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
import DOMPurify from 'dompurify';
import { escapeStack } from '../../../shared/ui/escapeStack';
import { resolveSpaceAssetUrls } from '../upload/mediaUpload';
import {
  executeBlockCommand,
  filterSlashCommands,
  normalizeTableCellMarkdown,
  SLASH_GROUPS,
  type SlashCommandId,
  type SlashCommandItem,
} from './editorCommands';
import type { PendingCommentQuote } from '../../../shared/api/types';
import { SelectionBubbleBar } from './SelectionBubbleBar';
import { BlockHandleMenu } from './BlockHandleMenu';
import { CalloutFloatingBar } from './CalloutFloatingBar';
import { TableFloatingBar } from './TableFloatingBar';
import { DetailsBlock } from './ToggleBlockNode';
import { ArtifactEmbedNode } from './ArtifactEmbedNode';
import { CanvasEmbedNode } from './CanvasEmbedNode';
import { SecretHandleNode } from './SecretHandleNode';
import { WikiLinkNode } from './WikiLinkNode';
import { BuddeCodeBlock } from './CodeBlockNode';
import { BlockTypeIcon } from './BlockTypeIcons';
import {
  buddeMarked,
  CALLOUT_META,
  decorateCalloutsInDocument,
  MARKDOWN_PURIFY_CONFIG,
  sanitizeCalloutType,
  upgradeTaskListsInDocument,
  upgradeWikiLinksInDocument,
} from './calloutUtils';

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

export const BuddeCalloutAttributes = Extension.create({
  name: 'buddeCalloutAttributes',
  addGlobalAttributes() {
    return [
      {
        types: ['blockquote'],
        attributes: {
          'data-callout': {
            default: null,
            parseHTML: (el) => sanitizeCalloutType(el.getAttribute('data-callout')),
            renderHTML: (attrs) => {
              const kind = sanitizeCalloutType(attrs['data-callout'] as string | null);
              if (!kind) return {};
              const meta = CALLOUT_META[kind];
              return {
                'data-callout': kind,
                class: `wb-callout is-${meta.tone}`,
              };
            },
          },
          'data-callout-title': {
            default: null,
            parseHTML: (el) => el.getAttribute('data-callout-title') || null,
            renderHTML: (attrs) => {
              const kind = sanitizeCalloutType(attrs['data-callout'] as string | null);
              if (!kind) return {};
              const rawTitle = (attrs['data-callout-title'] as string | null)?.trim();
              return {
                'data-callout-title': rawTitle || CALLOUT_META[kind].label,
              };
            },
          },
        },
      },
    ];
  },
});

const EMBED_LINE_RE = /^!\[\[([0-9A-HJKMNP-TV-Z]{26})(?:\|([^\]]{0,128}))?\]\]$/;

export function markdownToSafeHtml(md: string, spaceId: string): string {
  // Replace standalone ![[ULID|...]] lines with inert marker divs before Marked runs.
  const prepped = (md || '').replace(/\r\n/g, '\n').replace(
    /^!\[\[([0-9A-HJKMNP-TV-Z]{26})(?:\|([^\]]{0,128}))?\]\][ \t]*$/gm,
    (_m, id: string, opts?: string) => {
      let h = opts && /display=canvas/.test(opts) ? 440 : 420;
      if (opts) {
        const hm = /height=(\d{2,4})/.exec(opts);
        if (hm) {
          const parsed = Number(hm[1]);
          if (parsed >= 160 && parsed <= 1200) h = parsed;
        }
      }
      if (opts && /display=canvas/.test(opts)) {
        return `\n\n<div data-budde-canvas-embed="${id}" data-height="${h}"></div>\n\n`;
      }
      return `\n\n<div data-budde-artifact-embed="${id}" data-height="${h}"></div>\n\n`;
    }
  );
  // Replace GFM task-list checkboxes with inert markers before DOMPurify strips <input>,
  // then upgrade those markers to native Tiptap taskList / taskItem nodes safely.
  const rendered = buddeMarked.parse(prepped, { async: false }) as string;
  const resolved = resolveSpaceAssetUrls(rendered, spaceId);
  const clean = DOMPurify.sanitize(resolved, MARKDOWN_PURIFY_CONFIG);
  const doc = new DOMParser().parseFromString(clean, 'text/html');
  for (const el of Array.from(doc.querySelectorAll('[data-budde-asset-ref]'))) {
    if (!sanitizeAssetRef(el.getAttribute('data-budde-asset-ref'))) {
      el.removeAttribute('data-budde-asset-ref');
    }
  }
  for (const el of Array.from(doc.querySelectorAll('[data-budde-artifact-embed], [data-budde-canvas-embed]'))) {
    const id = el.getAttribute('data-budde-artifact-embed') ?? el.getAttribute('data-budde-canvas-embed') ?? '';
    if (!/^[0-9A-HJKMNP-TV-Z]{26}$/.test(id)) {
      el.remove();
    }
  }
  // Strip single trailing newline added by marked inside fenced code blocks so line gutters stay exact.
  for (const codeEl of Array.from(doc.querySelectorAll('pre > code'))) {
    const last = codeEl.lastChild;
    if (last && last.nodeType === Node.TEXT_NODE && last.textContent?.endsWith('\n')) {
      last.textContent = last.textContent.slice(0, -1);
    }
  }
  upgradeTaskListsInDocument(doc);
  decorateCalloutsInDocument(doc);
  upgradeWikiLinksInDocument(doc);
  upgradeSecretHandlesInDocument(doc);
  return doc.body.innerHTML;
}
void EMBED_LINE_RE;

const SECRET_HANDLE_INLINE_RE = /\{\{secret:([a-z0-9][a-z0-9._-]{0,95})\}\}/g;

function upgradeSecretHandlesInDocument(doc: Document): void {
  const walker = doc.createTreeWalker(doc.body, NodeFilter.SHOW_TEXT);
  const textNodes: Text[] = [];
  let cur = walker.nextNode();
  while (cur) {
    const parent = cur.parentElement;
    if (parent && !parent.closest('code, pre') && cur.textContent && cur.textContent.includes('{{secret:')) {
      textNodes.push(cur as Text);
    }
    cur = walker.nextNode();
  }
  for (const tn of textNodes) {
    const raw = tn.textContent ?? '';
    SECRET_HANDLE_INLINE_RE.lastIndex = 0;
    if (!SECRET_HANDLE_INLINE_RE.test(raw)) continue;
    SECRET_HANDLE_INLINE_RE.lastIndex = 0;
    const frag = doc.createDocumentFragment();
    let lastIdx = 0;
    let m: RegExpExecArray | null;
    while ((m = SECRET_HANDLE_INLINE_RE.exec(raw)) !== null) {
      if (m.index > lastIdx) {
        frag.appendChild(doc.createTextNode(raw.slice(lastIdx, m.index)));
      }
      const pill = doc.createElement('span');
      pill.setAttribute('data-budde-secret', m[1]!);
      frag.appendChild(pill);
      lastIdx = m.index + m[0].length;
    }
    if (lastIdx < raw.length) {
      frag.appendChild(doc.createTextNode(raw.slice(lastIdx)));
    }
    tn.parentNode?.replaceChild(frag, tn);
  }
}

/**
 * Lightweight HTML -> Markdown serializer for edited ProseMirror output.
 * Preserves inline formatting, links, lists, and multi-line content inside table cells.
 */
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
      case 'h1':
        return `# ${inner()}\n\n`;
      case 'h2':
        return `## ${inner()}\n\n`;
      case 'h3':
        return `### ${inner()}\n\n`;
      case 'h4':
        return `#### ${inner()}\n\n`;
      case 'h5':
        return `##### ${inner()}\n\n`;
      case 'h6':
        return `###### ${inner()}\n\n`;
      case 'details': {
        const sumEl = el.querySelector(':scope > summary');
        const sumText = (sumEl?.textContent ?? el.getAttribute('data-summary') ?? '折叠标题').trim() || '折叠标题';
        const bodyParts = Array.from(el.childNodes)
          .filter((c) => c !== sumEl)
          .map(walkNode)
          .join('')
          .trim();
        return `<details>\n<summary>${sumText}</summary>\n\n${bodyParts}\n\n</details>\n\n`;
      }
      case 'summary':
        return '';
      case 'div': {
        const canvasId = el.getAttribute('data-budde-canvas-embed');
        if (canvasId && /^[0-9A-HJKMNP-TV-Z]{26}$/.test(canvasId)) {
          const h = Number(el.getAttribute('data-height')) || 440;
          return `![[${canvasId}|display=canvas,height=${h}]]\n\n`;
        }
        const embedId = el.getAttribute('data-budde-artifact-embed');
        if (embedId && /^[0-9A-HJKMNP-TV-Z]{26}$/.test(embedId)) {
          const h = Number(el.getAttribute('data-height')) || 420;
          return `![[${embedId}|display=card,height=${h}]]\n\n`;
        }
        return inner();
      }
      case 'span': {
        const wikiId = el.getAttribute('data-budde-wikilink');
        if (wikiId && /^[0-9A-HJKMNP-TV-Z]{26}$/.test(wikiId)) {
          const anchor = (el.getAttribute('data-budde-anchor') ?? '').trim();
          const alias = (el.getAttribute('data-budde-alias') ?? '').trim();
          let body = wikiId;
          if (anchor) body += `#${anchor}`;
          if (alias) body += `|${alias}`;
          return `[[${body}]]`;
        }
        const secretSlug = el.getAttribute('data-budde-secret');
        if (secretSlug && /^[a-z0-9][a-z0-9._-]{0,95}$/.test(secretSlug)) {
          return `{{secret:${secretSlug}}}`;
        }
        return inner();
      }
      case 'p':
        return `${inner()}\n\n`;
      case 'br':
        return '\n';
      case 'strong':
      case 'b':
        return `**${inner()}**`;
      case 'em':
      case 'i':
        return `*${inner()}*`;
      case 's':
      case 'del':
        return `~~${inner()}~~`;
      case 'code': {
        if (el.parentElement?.tagName.toLowerCase() === 'pre') return inner();
        return `\`${inner()}\``;
      }
      case 'pre': {
        const codeEl = el.querySelector('code');
        const langMatch = codeEl ? /language-([a-zA-Z0-9_+#.-]+)/.exec(codeEl.className) : null;
        const lang = langMatch ? langMatch[1]! : '';
        return `\`\`\`${lang}\n${el.textContent ?? ''}\n\`\`\`\n\n`;
      }
      case 'blockquote': {
        const body = inner().trim();
        const kind = sanitizeCalloutType(el.getAttribute('data-callout'));
        if (kind) {
          const title = (el.getAttribute('data-callout-title') ?? '').trim();
          const defaultLabel = CALLOUT_META[kind].label;
          const header =
            title && title !== defaultLabel
              ? `> [!${kind.toUpperCase()}] ${title}`
              : `> [!${kind.toUpperCase()}]`;
          const lines = body ? body.split('\n').map((l) => `> ${l}`) : [];
          return [header, ...lines].join('\n') + '\n\n';
        }
        return (
          body
            .split('\n')
            .map((l) => `> ${l}`)
            .join('\n') + '\n\n'
        );
      }
      case 'hr':
        return '---\n\n';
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
          return (
            Array.from(el.children)
              .map((li) => {
                const checked = li.getAttribute('data-checked') === 'true';
                const body = Array.from(li.childNodes).map(walkNode).join('').trim();
                const lines = body.split('\n');
                const head = lines[0] ?? '';
                const tail = lines
                  .slice(1)
                  .filter((l) => l.length > 0)
                  .map((l) => `  ${l}`);
                return [`- [${checked ? 'x' : ' '}] ${head}`, ...tail].join('\n');
              })
              .join('\n') + '\n\n'
          );
        }
        return (
          Array.from(el.children)
            .map((li) => `- ${Array.from(li.childNodes).map(walkNode).join('').trim()}`)
            .join('\n') + '\n\n'
        );
      }
      case 'ol':
        return (
          Array.from(el.children)
            .map((li, idx) => `${idx + 1}. ${Array.from(li.childNodes).map(walkNode).join('').trim()}`)
            .join('\n') + '\n\n'
        );
      case 'li':
        return inner();
      case 'table': {
        const rows = Array.from(el.querySelectorAll('tr'));
        if (rows.length === 0) return '';
        const serializeCell = (cell: Element): string =>
          normalizeTableCellMarkdown(Array.from(cell.childNodes).map(walkNode).join(''));
        const mdRows = rows.map(
          (r) => `| ${Array.from(r.children).map(serializeCell).join(' | ')} |`
        );
        const cols = rows[0]!.children.length;
        mdRows.splice(1, 0, `| ${Array(cols).fill('---').join(' | ')} |`);
        return mdRows.join('\n') + '\n\n';
      }
      default:
        return inner();
    }
  };
  return Array.from(doc.body.childNodes).map(walkNode).join('').replace(/\n{3,}/g, '\n\n').trimEnd() + '\n';
}

export function TiptapCanvas({
  spaceId,
  value,
  readOnly = false,
  onChange,
  onCompositionChange,
  onRequestUploadImage,
  onRequestUploadArtifact,
  onRequestInsertEmbed,
  onRequestInsertCanvas,
  onRequestInsertWikiLink,
  onRequestInsertSecret,
  onOpenComments,
  onRequestCommentQuote,
}: {
  spaceId: string;
  value: string;
  readOnly?: boolean;
  onChange: (nextMarkdown: string) => void;
  onCompositionChange: (composing: boolean) => void;
  onRequestUploadImage: () => void;
  onRequestUploadArtifact: () => void;
  onRequestInsertEmbed?: () => void;
  onRequestInsertCanvas?: () => void;
  onRequestInsertWikiLink?: () => void;
  onRequestInsertSecret?: () => void;
  onOpenComments?: () => void;
  onRequestCommentQuote?: (quote: PendingCommentQuote) => void;
}) {
  const containerRef = useRef<HTMLDivElement>(null);
  const spaceIdRef = useRef<string>(spaceId);
  spaceIdRef.current = spaceId;
  const lastEmittedRef = useRef<string>(value);
  const slashRef = useRef<HTMLDivElement>(null);
  const ghostRef = useRef<HTMLDivElement>(null);
  const slashLayerId = useId();
  const [slashOpen, setSlashOpen] = useState(false);
  const [slashQuery, setSlashQuery] = useState('');
  const [slashIdx, setSlashIdx] = useState(0);

  const filteredSlash = filterSlashCommands(slashQuery);

  const slashOpenRef = useRef(false);
  const slashIdxRef = useRef(0);
  const filteredSlashRef = useRef<SlashCommandItem[]>(filteredSlash);
  const runSlashRef = useRef<(id: SlashCommandId) => void>(() => {});
  slashOpenRef.current = slashOpen;
  slashIdxRef.current = slashIdx;
  filteredSlashRef.current = filteredSlash;

  const editor = useEditor({
    extensions: [
      StarterKit.configure({ codeBlock: false }),
      BuddeCodeBlock,
      BuddeCalloutAttributes,
      DetailsBlock,
      ArtifactEmbedNode,
      CanvasEmbedNode,
      WikiLinkNode,
      SecretHandleNode.configure({ getSpaceId: () => spaceIdRef.current }),
      TaskList,
      TaskItem.configure({ nested: true }),
      Table.configure({ resizable: true, cellMinWidth: 96, lastColumnResizable: true }),
      TableRow,
      TableHeader,
      TableCell,
      BuddeLink.configure({ openOnClick: false }),
      BuddeImage,
      Placeholder.configure({
        placeholder: '输入 / 插入块，或直接开始写作…',
        showOnlyWhenEditable: true,
        showOnlyCurrent: true,
      }),
    ],
    editable: !readOnly,
    content: markdownToSafeHtml(value, spaceId),
    editorProps: {
      handleKeyDown: (_view, event) => {
        if (!slashOpenRef.current) return false;
        const len = filteredSlashRef.current.length;
        if (event.key === 'Escape') {
          event.preventDefault();
          setSlashOpen(false);
          return true;
        }
        if (len === 0) return false;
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
        return false;
      },
    },
    onUpdate: ({ editor: ed }) => {
      const md = htmlToMarkdown(ed.getHTML());
      lastEmittedRef.current = md;
      onChange(md);

      // Slash trigger supports Chinese, Pinyin, English, and syntax aliases (never shifts body).
      const { from } = ed.state.selection;
      const lineText = ed.state.doc.textBetween(Math.max(0, from - 32), from, '\n', ' ');
      const m = /(?:^|\n)\/([^\s/]{0,24})$/.exec(lineText);
      if (m) {
        setSlashOpen(true);
        setSlashQuery(m[1] ?? '');
        setSlashIdx(0);
      } else {
        setSlashOpen(false);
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

  // Float the categorized slash insert menu & inline ghost hint anchored to the live caret.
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
            height: Math.max(20, caret.bottom - caret.top),
            x: caret.left,
            y: caret.top,
            top: caret.top,
            left: caret.left,
            right: caret.left,
            bottom: caret.bottom,
          }),
        };
        if (ghostRef.current) {
          ghostRef.current.style.left = `${caret.right + 2}px`;
          ghostRef.current.style.top = `${caret.top}px`;
          ghostRef.current.style.lineHeight = `${Math.max(20, caret.bottom - caret.top)}px`;
          ghostRef.current.style.visibility = 'visible';
        }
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

  // Keep active slash item scrolled into view during ArrowUp/ArrowDown navigation.
  useEffect(() => {
    if (!slashOpen || !slashRef.current) return;
    const activeBtn = slashRef.current.querySelector<HTMLElement>('.wb-slash-item.is-active');
    activeBtn?.scrollIntoView({ block: 'nearest' });
  }, [slashOpen, slashIdx]);

  const runSlash = (id: SlashCommandId) => {
    if (!editor) return;
    const { from } = editor.state.selection;
    editor
      .chain()
      .focus()
      .deleteRange({ from: Math.max(0, from - slashQuery.length - 1), to: from })
      .run();
    setSlashOpen(false);
    executeBlockCommand(editor, id, {
      onRequestUploadImage,
      onRequestUploadArtifact: onRequestInsertEmbed ?? onRequestUploadArtifact,
      onRequestInsertCanvas,
      onRequestInsertWikiLink,
      onRequestInsertSecret,
    });
  };
  runSlashRef.current = runSlash;

  // Map flat index for keyboard nav while rendering grouped headers.
  let flatCounter = -1;

  return (
    <div
      ref={containerRef}
      className="budde-prose"
      onCompositionStart={() => onCompositionChange(true)}
      onCompositionEnd={() => onCompositionChange(false)}
    >
      <SelectionBubbleBar
        editor={editor}
        readOnly={readOnly}
        onOpenComments={onOpenComments}
        onRequestCommentQuote={onRequestCommentQuote}
      />
      <BlockHandleMenu
        editor={editor}
        containerRef={containerRef}
        readOnly={readOnly}
        serializeBlockHtml={htmlToMarkdown}
        onOpenComments={onOpenComments}
        onRequestUploadImage={onRequestUploadImage}
        onRequestUploadArtifact={onRequestUploadArtifact}
      />
      <TableFloatingBar editor={editor} readOnly={readOnly} />
      <CalloutFloatingBar editor={editor} readOnly={readOnly} />

      {slashOpen && slashQuery === '' && typeof document !== 'undefined'
        ? createPortal(
            <div
              ref={ghostRef}
              className="wb-slash-ghost"
              aria-hidden="true"
              style={{ position: 'fixed', left: 0, top: 0, visibility: 'hidden' }}
            >
              输入关键词
            </div>,
            document.body
          )
        : null}

      {slashOpen && typeof document !== 'undefined'
        ? createPortal(
            <div
              ref={slashRef}
              className="wb-slash-menu"
              style={{ position: 'fixed', left: 0, top: 0, visibility: 'hidden' }}
              role="menu"
              aria-label="斜杠插入菜单"
            >
              {filteredSlash.length === 0 ? (
                <div className="wb-slash-empty">无匹配块，按 Esc 关闭</div>
              ) : (
                SLASH_GROUPS.map((grp) => {
                  const groupItems = filteredSlash.filter((it) => it.group === grp.id);
                  if (groupItems.length === 0) return null;
                  return (
                    <div key={grp.id} className="wb-slash-group">
                      <div className="wb-slash-group-label">{grp.label}</div>
                      {groupItems.map((it) => {
                        flatCounter += 1;
                        const myIdx = flatCounter;
                        return (
                          <button
                            key={it.id}
                            type="button"
                            role="menuitem"
                            className={`wb-slash-item ${myIdx === slashIdx ? 'is-active' : ''}`}
                            onMouseEnter={() => setSlashIdx(myIdx)}
                            onMouseDown={(e) => {
                              e.preventDefault();
                              runSlash(it.id);
                            }}
                          >
                            <span className={`wb-slash-icon is-${it.colorTone}`}>
                              <BlockTypeIcon id={it.id} size={15} />
                            </span>
                            <span className="wb-slash-label">{it.label}</span>
                            <span className="wb-slash-hint">{it.hint}</span>
                          </button>
                        );
                      })}
                    </div>
                  );
                })
              )}
            </div>,
            document.body
          )
        : null}

      <EditorContent editor={editor} />
    </div>
  );
}

export default TiptapCanvas;
