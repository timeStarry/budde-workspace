import { useEffect, useId, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import type { Editor } from '@tiptap/react';
import { computePosition, flip, offset, shift } from '@floating-ui/dom';
import {
  Bold,
  ChevronDown,
  Code,
  Italic,
  Link2,
  MessageSquarePlus,
  RemoveFormatting,
  Strikethrough,
  Unlink,
} from 'lucide-react';
import type { PendingCommentQuote } from '../../../shared/api/types';
import { escapeStack } from '../../../shared/ui/escapeStack';
import {
  BLOCK_CONVERT_ITEMS,
  describeActiveBlock,
  executeBlockCommand,
  type SlashCommandId,
} from './editorCommands';
import { BlockTypeIcon } from './BlockTypeIcons';

const BUBBLE_TYPE_IDS: SlashCommandId[] = [
  'paragraph',
  'h1',
  'h2',
  'h3',
  'ol',
  'ul',
  'task',
  'quote',
  'code',
];

const BUBBLE_TYPE_ITEMS = BLOCK_CONVERT_ITEMS.filter((it) => BUBBLE_TYPE_IDS.includes(it.id));

export function SelectionBubbleBar({
  editor,
  readOnly,
  onOpenComments,
  onRequestCommentQuote,
}: {
  editor: Editor | null;
  readOnly: boolean;
  onOpenComments?: () => void;
  onRequestCommentQuote?: (quote: PendingCommentQuote) => void;
}) {
  const barRef = useRef<HTMLDivElement>(null);
  const typeTriggerRef = useRef<HTMLButtonElement>(null);
  const typeMenuRef = useRef<HTMLDivElement>(null);
  const linkInputRef = useRef<HTMLInputElement>(null);
  const typeLayerId = useId();

  const [visible, setVisible] = useState(false);
  const [linkOpen, setLinkOpen] = useState(false);
  const [linkDraft, setLinkDraft] = useState('');
  const [typeMenuOpen, setTypeMenuOpen] = useState(false);
  const [, setTick] = useState(0);

  useEffect(() => {
    if (!editor || readOnly) {
      setVisible(false);
      setLinkOpen(false);
      setTypeMenuOpen(false);
      return;
    }

    const positionBar = () => {
      const { empty, from, to } = editor.state.selection;
      if (empty) {
        setVisible(false);
        setLinkOpen(false);
        setTypeMenuOpen(false);
        return;
      }
      setVisible(true);
      setTick((t) => t + 1);
      requestAnimationFrame(() => {
        if (!barRef.current) return;
        try {
          const start = editor.view.coordsAtPos(from);
          const end = editor.view.coordsAtPos(to);
          const rect = {
            width: Math.abs(end.left - start.left),
            height: Math.max(18, Math.abs(end.bottom - start.top)),
            x: Math.min(start.left, end.left),
            y: Math.min(start.top, end.top),
            top: Math.min(start.top, end.top),
            left: Math.min(start.left, end.left),
            right: Math.max(start.left, end.left),
            bottom: Math.max(start.bottom, end.bottom),
          };
          void computePosition(
            { getBoundingClientRect: () => rect },
            barRef.current,
            {
              strategy: 'fixed',
              placement: 'top',
              middleware: [offset(10), flip({ padding: 8 }), shift({ padding: 8 })],
            }
          ).then(({ x, y }) => {
            if (!barRef.current) return;
            barRef.current.style.left = `${x}px`;
            barRef.current.style.top = `${y}px`;
            barRef.current.style.visibility = 'visible';
          });
        } catch {
          setVisible(false);
        }
      });
    };

    const onTx = () => positionBar();
    const onBlur = () => {
      // Allow clicking inputs inside the bubble bar without prematurely hiding.
      setTimeout(() => {
        const active = document.activeElement;
        if (barRef.current?.contains(active) || typeMenuRef.current?.contains(active)) return;
        if (!editor.isFocused && !linkOpen && !typeMenuOpen) {
          setVisible(false);
        }
      }, 60);
    };

    editor.on('selectionUpdate', onTx);
    editor.on('transaction', onTx);
    editor.on('blur', onBlur);
    window.addEventListener('scroll', positionBar, true);
    window.addEventListener('resize', positionBar);

    return () => {
      editor.off('selectionUpdate', onTx);
      editor.off('transaction', onTx);
      editor.off('blur', onBlur);
      window.removeEventListener('scroll', positionBar, true);
      window.removeEventListener('resize', positionBar);
    };
  }, [editor, readOnly, linkOpen, typeMenuOpen]);

  useEffect(() => {
    if (!typeMenuOpen || !typeTriggerRef.current || !typeMenuRef.current) return;
    const triggerEl = typeTriggerRef.current;
    const menuEl = typeMenuRef.current;
    const reposition = () => {
      void computePosition(triggerEl, menuEl, {
        strategy: 'fixed',
        placement: 'bottom-start',
        middleware: [offset(6), flip({ padding: 8 }), shift({ padding: 8 })],
      }).then(({ x, y }) => {
        menuEl.style.left = `${x}px`;
        menuEl.style.top = `${y}px`;
        menuEl.style.visibility = 'visible';
      });
    };
    reposition();
    const onOutside = (e: MouseEvent) => {
      const target = e.target as Node;
      if (!menuEl.contains(target) && !triggerEl.contains(target)) {
        setTypeMenuOpen(false);
      }
    };
    document.addEventListener('mousedown', onOutside);
    const unreg = escapeStack.push(typeLayerId, 2, () => setTypeMenuOpen(false));
    return () => {
      document.removeEventListener('mousedown', onOutside);
      unreg();
    };
  }, [typeMenuOpen, typeLayerId]);

  if (!editor || readOnly || !visible || typeof document === 'undefined') return null;

  const activeBlock = describeActiveBlock(editor);
  const currentLinkHref = (editor.getAttributes('link')?.href as string | undefined) ?? '';
  const hasLink = editor.isActive('link');

  const applyLink = () => {
    const trimmed = linkDraft.trim();
    if (trimmed) {
      editor.chain().focus().unsetLink().setLink({ href: trimmed }).run();
    } else if (hasLink) {
      editor.chain().focus().unsetLink().run();
    }
    setLinkOpen(false);
    setLinkDraft('');
  };

  return (
    <>
      {createPortal(
        <div
          ref={barRef}
          className="wb-bubble-bar"
          role="toolbar"
          aria-label="选区格式工具栏"
          style={{ position: 'fixed', left: 0, top: 0, visibility: 'hidden' }}
        >
          {linkOpen ? (
            <div className="wb-bubble-link-form">
              <input
                ref={linkInputRef}
                type="url"
                className="budde-input is-compact"
                style={{ width: '216px', height: '24px' }}
                placeholder="https://example.com"
                value={linkDraft}
                onChange={(e) => setLinkDraft(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') {
                    e.preventDefault();
                    applyLink();
                  } else if (e.key === 'Escape') {
                    e.preventDefault();
                    setLinkOpen(false);
                    setLinkDraft('');
                    editor.commands.focus();
                  }
                }}
              />
              <button
                type="button"
                className="budde-btn is-primary is-compact"
                onMouseDown={(e) => e.preventDefault()}
                onClick={applyLink}
              >
                应用
              </button>
              {hasLink ? (
                <button
                  type="button"
                  className="budde-icon-btn"
                  aria-label="移除链接"
                  title="移除链接"
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={() => {
                    editor.chain().focus().unsetLink().run();
                    setLinkOpen(false);
                    setLinkDraft('');
                  }}
                >
                  <Unlink size={13} />
                </button>
              ) : null}
            </div>
          ) : (
            <>
              <button
                ref={typeTriggerRef}
                type="button"
                className={`wb-bubble-type-btn ${typeMenuOpen ? 'is-active' : ''}`}
                aria-label="切换块类型"
                aria-haspopup="menu"
                aria-expanded={typeMenuOpen}
                title="切换块类型"
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => setTypeMenuOpen((v) => !v)}
              >
                <span className="wb-bubble-type-glyph">
                  <BlockTypeIcon id={activeBlock.id} size={14} />
                </span>
                <ChevronDown size={11} />
              </button>

              <span className="wb-bubble-sep" aria-hidden="true" />

              <button
                type="button"
                className={`wb-bubble-btn ${editor.isActive('bold') ? 'is-active' : ''}`}
                aria-label="加粗"
                aria-pressed={editor.isActive('bold')}
                title="加粗 (⌘B)"
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => editor.chain().focus().toggleBold().run()}
              >
                <Bold size={14} />
              </button>
              <button
                type="button"
                className={`wb-bubble-btn ${editor.isActive('strike') ? 'is-active' : ''}`}
                aria-label="删除线"
                aria-pressed={editor.isActive('strike')}
                title="删除线 (⌘⇧X)"
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => editor.chain().focus().toggleStrike().run()}
              >
                <Strikethrough size={14} />
              </button>
              <button
                type="button"
                className={`wb-bubble-btn ${editor.isActive('italic') ? 'is-active' : ''}`}
                aria-label="斜体"
                aria-pressed={editor.isActive('italic')}
                title="斜体 (⌘I)"
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => editor.chain().focus().toggleItalic().run()}
              >
                <Italic size={14} />
              </button>
              <button
                type="button"
                className={`wb-bubble-btn ${editor.isActive('code') ? 'is-active' : ''}`}
                aria-label="行内代码"
                aria-pressed={editor.isActive('code')}
                title="行内代码 (⌘E)"
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => editor.chain().focus().toggleCode().run()}
              >
                <Code size={14} />
              </button>
              <button
                type="button"
                className={`wb-bubble-btn ${hasLink ? 'is-active' : ''}`}
                aria-label="插入链接"
                aria-pressed={hasLink}
                title="超链接"
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => {
                  setTypeMenuOpen(false);
                  setLinkDraft(currentLinkHref);
                  setLinkOpen(true);
                  requestAnimationFrame(() => linkInputRef.current?.focus());
                }}
              >
                <Link2 size={14} />
              </button>
              <button
                type="button"
                className="wb-bubble-btn"
                aria-label="清除行内格式"
                title="清除行内格式"
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => editor.chain().focus().unsetAllMarks().run()}
              >
                <RemoveFormatting size={14} />
              </button>

              {onOpenComments || onRequestCommentQuote ? (
                <>
                  <span className="wb-bubble-sep" aria-hidden="true" />
                  <button
                    type="button"
                    className="wb-bubble-btn"
                    aria-label="评论"
                    title="对选中文字添加批注"
                    onMouseDown={(e) => e.preventDefault()}
                    onClick={() => {
                      if (onRequestCommentQuote) {
                        const { from, to } = editor.state.selection;
                        const quote = editor.state.doc.textBetween(from, to, ' ').trim().slice(0, 500);
                        if (quote) {
                          const prefixStart = Math.max(0, from - 24);
                          const suffixEnd = Math.min(editor.state.doc.content.size, to + 24);
                          const prefix = editor.state.doc.textBetween(prefixStart, from, ' ');
                          const suffix = editor.state.doc.textBetween(to, suffixEnd, ' ');
                          onRequestCommentQuote({ quote, prefix, suffix });
                          return;
                        }
                      }
                      onOpenComments?.();
                    }}
                  >
                    <MessageSquarePlus size={14} />
                  </button>
                </>
              ) : null}
            </>
          )}
        </div>,
        document.body
      )}

      {typeMenuOpen
        ? createPortal(
            <div
              ref={typeMenuRef}
              className="wb-bubble-type-menu"
              role="menu"
              aria-label="块类型转换"
              style={{ position: 'fixed', left: 0, top: 0, visibility: 'hidden' }}
            >
              {BUBBLE_TYPE_ITEMS.map((item) => {
                const isCurrent = activeBlock.id === item.id;
                return (
                  <button
                    key={item.id}
                    type="button"
                    role="menuitem"
                    className={`wb-slash-item ${isCurrent ? 'is-active' : ''}`}
                    onMouseDown={(e) => {
                      e.preventDefault();
                      executeBlockCommand(editor, item.id, {
                        onRequestUploadImage: () => {},
                        onRequestUploadArtifact: () => {},
                      });
                      setTypeMenuOpen(false);
                    }}
                  >
                    <span className={`wb-slash-icon is-${item.colorTone}`}>
                      <BlockTypeIcon id={item.id} size={15} />
                    </span>
                    <span className="wb-slash-label">{item.label}</span>
                    <span className="wb-slash-hint">{item.hint}</span>
                  </button>
                );
              })}
            </div>,
            document.body
          )
        : null}
    </>
  );
}
