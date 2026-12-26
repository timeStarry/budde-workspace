import { type PointerEvent as ReactPointerEvent, type RefObject, useCallback, useEffect, useId, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import type { Editor } from '@tiptap/react';
import { computePosition, flip, offset, shift } from '@floating-ui/dom';
import {
  ArrowDown,
  ArrowUp,
  Copy,
  CopyPlus,
  GripVertical,
  MessageSquarePlus,
  Plus,
  Trash2,
} from 'lucide-react';
import { escapeStack } from '../../../shared/ui/escapeStack';
import { useToastStore } from '../../../shared/ui/Toast';
import { useLayoutStore } from '../../../app/stores/layoutStore';
import {
  BLOCK_CONVERT_ITEMS,
  describeDomBlock,
  executeBlockCommand,
  type SlashCommandId,
} from './editorCommands';
import { BlockTypeIcon } from './BlockTypeIcons';

interface TargetBlockInfo {
  index: number;
  pos: number;
  nodeSize: number;
  el: HTMLElement;
  shortLabel: string;
  id: SlashCommandId;
}

function resolveTopBlockAt(editor: Editor, index: number): TargetBlockInfo | null {
  const dom = editor.view.dom as HTMLElement;
  const children = Array.from(dom.children).filter((c) => c instanceof HTMLElement) as HTMLElement[];
  const el = children[index];
  if (!el) return null;
  let pos = 0;
  let curIdx = 0;
  let nodeSize = 0;
  editor.state.doc.forEach((child, offsetPos) => {
    if (curIdx === index) {
      pos = offsetPos;
      nodeSize = child.nodeSize;
    }
    curIdx++;
  });
  if (nodeSize === 0) return null;
  const meta = describeDomBlock(el);
  return { index, pos, nodeSize, el, shortLabel: meta.shortLabel, id: meta.id };
}

function findTopBlockIndexByPoint(dom: HTMLElement, clientY: number): number {
  const children = Array.from(dom.children).filter((c) => c instanceof HTMLElement) as HTMLElement[];
  if (children.length === 0) return -1;
  for (let i = 0; i < children.length; i++) {
    const r = children[i]!.getBoundingClientRect();
    if (clientY >= r.top - 4 && clientY <= r.bottom + 4) {
      return i;
    }
  }
  return -1;
}

function isDesktopGutterAvailable(proseEl: HTMLElement): boolean {
  if (typeof window === 'undefined') return false;
  if (window.innerWidth <= 768) return false;
  if (window.matchMedia?.('(hover: none), (pointer: coarse)').matches) return false;
  const proseRect = proseEl.getBoundingClientRect();
  return proseRect.left >= 56;
}

export function BlockHandleMenu({
  editor,
  containerRef,
  readOnly,
  serializeBlockHtml,
  onOpenComments,
  onRequestUploadImage,
  onRequestUploadArtifact,
}: {
  editor: Editor | null;
  containerRef: RefObject<HTMLDivElement | null>;
  readOnly: boolean;
  serializeBlockHtml: (html: string) => string;
  onOpenComments?: () => void;
  onRequestUploadImage: () => void;
  onRequestUploadArtifact: () => void;
}) {
  const pushToast = useToastStore((s) => s.push);
  const showBlockHandle = useLayoutStore((s) => s.showBlockHandle);
  const handleRef = useRef<HTMLButtonElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  const layerId = useId();

  const [hovered, setHovered] = useState<TargetBlockInfo | null>(null);
  const [menuOpen, setMenuOpen] = useState(false);
  const [dropLine, setDropLine] = useState<{ left: number; top: number; width: number } | null>(null);
  const [handlePos, setHandlePos] = useState<{ left: number; top: number } | null>(null);
  const [highlightRect, setHighlightRect] = useState<{ left: number; top: number; width: number; height: number } | null>(null);
  const [totalBlocks, setTotalBlocks] = useState(0);

  const menuOpenRef = useRef(false);
  const hoveredRef = useRef<TargetBlockInfo | null>(null);
  const draggingRef = useRef<{
    startY: number;
    moved: boolean;
    sourceIdx: number;
    dropIdx: number;
  } | null>(null);
  menuOpenRef.current = menuOpen;
  hoveredRef.current = hovered;

  const updateGeometry = useCallback(
    (target: TargetBlockInfo | null) => {
      if (!target || !editor) {
        setHandlePos(null);
        setHighlightRect(null);
        return;
      }
      const scrollHost = containerRef.current?.closest('.wb-workspace-main') as HTMLElement | null;
      const clipRect = scrollHost?.getBoundingClientRect() ?? {
        top: 0,
        bottom: window.innerHeight,
        left: 0,
        right: window.innerWidth,
      };
      const r = target.el.getBoundingClientRect();
      if (r.bottom < clipRect.top + 8 || r.top > clipRect.bottom - 8) {
        setHandlePos(null);
        setHighlightRect(null);
        return;
      }
      const proseEl = editor.view.dom as HTMLElement;
      if (!isDesktopGutterAvailable(proseEl)) {
        setHandlePos(null);
        setHighlightRect(null);
        setMenuOpen(false);
        return;
      }
      const proseRect = proseEl.getBoundingClientRect();
      const left = proseRect.left - 48;
      setHandlePos({ left, top: Math.max(clipRect.top + 4, r.top + 2) });
      setHighlightRect({
        left: r.left - 6,
        top: r.top - 2,
        width: r.width + 12,
        height: r.height + 4,
      });
    },
    [editor, containerRef]
  );

  // Track pointer over editor + left gutter (without losing focus when entering handle).
  useEffect(() => {
    if (!editor || readOnly || !showBlockHandle) {
      setHovered(null);
      setMenuOpen(false);
      setHandlePos(null);
      setHighlightRect(null);
      return;
    }

    const onMove = (e: MouseEvent) => {
      if (menuOpenRef.current || draggingRef.current) return;
      const touchEvt = (e as MouseEvent & { sourceCapabilities?: { firesTouchEvents?: boolean } })
        .sourceCapabilities?.firesTouchEvents;
      if (touchEvt) return;
      const dom = editor.view.dom as HTMLElement;
      if (!isDesktopGutterAvailable(dom)) {
        setHovered(null);
        setHandlePos(null);
        setHighlightRect(null);
        return;
      }
      const proseRect = dom.getBoundingClientRect();
      // Ignore if pointer is far outside editor + left handle gutter
      if (e.clientX < proseRect.left - 68 || e.clientX > proseRect.right + 20) {
        if (!handleRef.current?.contains(e.target as Node)) {
          setHovered(null);
          setHandlePos(null);
          setHighlightRect(null);
        }
        return;
      }
      if (e.clientY < proseRect.top - 8 || e.clientY > proseRect.bottom + 8) {
        if (!handleRef.current?.contains(e.target as Node)) {
          setHovered(null);
          setHandlePos(null);
          setHighlightRect(null);
        }
        return;
      }
      const idx = findTopBlockIndexByPoint(dom, e.clientY);
      if (idx < 0) return;
      if (hoveredRef.current?.index === idx && hoveredRef.current.el.isConnected) {
        updateGeometry(hoveredRef.current);
        return;
      }
      const next = resolveTopBlockAt(editor, idx);
      if (next) {
        setHovered(next);
        setTotalBlocks(editor.state.doc.childCount);
        updateGeometry(next);
      }
    };

    const onScrollOrResize = () => {
      if (hoveredRef.current?.el.isConnected) {
        updateGeometry(hoveredRef.current);
      } else {
        setHovered(null);
        setHandlePos(null);
        setHighlightRect(null);
        setMenuOpen(false);
      }
    };

    document.addEventListener('mousemove', onMove);
    window.addEventListener('scroll', onScrollOrResize, true);
    window.addEventListener('resize', onScrollOrResize);
    return () => {
      document.removeEventListener('mousemove', onMove);
      window.removeEventListener('scroll', onScrollOrResize, true);
      window.removeEventListener('resize', onScrollOrResize);
    };
  }, [editor, readOnly, showBlockHandle, updateGeometry]);

  // Anchor Block Action Menu cleanly beside the handle
  useEffect(() => {
    if (!menuOpen || !handleRef.current || !menuRef.current) return;
    const anchor = handleRef.current;
    const menuEl = menuRef.current;
    const reposition = () => {
      void computePosition(anchor, menuEl, {
        strategy: 'fixed',
        placement: 'left-start',
        middleware: [offset(8), flip({ padding: 8 }), shift({ padding: 8 })],
      }).then(({ x, y }) => {
        menuEl.style.left = `${x}px`;
        menuEl.style.top = `${y}px`;
        menuEl.style.visibility = 'visible';
      });
    };
    reposition();
    const onOutside = (e: MouseEvent) => {
      const target = e.target as Node;
      if (!menuEl.contains(target) && !anchor.contains(target)) {
        setMenuOpen(false);
      }
    };
    document.addEventListener('mousedown', onOutside);
    const unreg = escapeStack.push(layerId, 2, () => setMenuOpen(false));
    return () => {
      document.removeEventListener('mousedown', onOutside);
      unreg();
    };
  }, [menuOpen, layerId]);

  const moveBlockToIndex = useCallback(
    (sourceIdx: number, targetIdx: number) => {
      if (!editor) return;
      const doc = editor.state.doc;
      const count = doc.childCount;
      if (sourceIdx < 0 || sourceIdx >= count || targetIdx < 0 || targetIdx > count) return;
      if (targetIdx === sourceIdx || targetIdx === sourceIdx + 1) return;

      const children: Array<{ pos: number; size: number }> = [];
      doc.forEach((child, offsetPos) => {
        children.push({ pos: offsetPos, size: child.nodeSize });
      });
      const srcMeta = children[sourceIdx]!;
      const srcNode = doc.nodeAt(srcMeta.pos);
      if (!srcNode) return;

      const tr = editor.state.tr;
      const insertPos =
        targetIdx >= count ? doc.content.size : children[targetIdx]!.pos;

      if (insertPos > srcMeta.pos) {
        tr.insert(insertPos, srcNode);
        tr.delete(srcMeta.pos, srcMeta.pos + srcMeta.size);
      } else {
        tr.delete(srcMeta.pos, srcMeta.pos + srcMeta.size);
        tr.insert(insertPos, srcNode);
      }
      editor.view.dispatch(tr.scrollIntoView());
      editor.commands.focus();
      setMenuOpen(false);
      setHovered(null);
      setHandlePos(null);
      setHighlightRect(null);
    },
    [editor]
  );

  const handlePointerDown = (e: ReactPointerEvent<HTMLButtonElement>) => {
    if (!editor || !hovered || e.button !== 0) return;
    e.preventDefault();
    const startY = e.clientY;
    const sourceIdx = hovered.index;
    draggingRef.current = { startY, moved: false, sourceIdx, dropIdx: sourceIdx };

    const onMove = (ev: PointerEvent) => {
      const state = draggingRef.current;
      if (!state) return;
      if (!state.moved && Math.abs(ev.clientY - state.startY) > 5) {
        state.moved = true;
        setMenuOpen(false);
      }
      if (!state.moved) return;
      const dom = editor.view.dom as HTMLElement;
      const children = Array.from(dom.children).filter((c) => c instanceof HTMLElement) as HTMLElement[];
      if (children.length === 0) return;
      const proseRect = dom.getBoundingClientRect();
      let dropIdx = children.length;
      let lineY = children[children.length - 1]!.getBoundingClientRect().bottom;
      for (let i = 0; i < children.length; i++) {
        const r = children[i]!.getBoundingClientRect();
        if (ev.clientY < r.top + r.height / 2) {
          dropIdx = i;
          lineY = r.top;
          break;
        }
      }
      state.dropIdx = dropIdx;
      setDropLine({ left: proseRect.left, top: lineY - 1, width: proseRect.width });
    };

    const onUp = () => {
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerup', onUp);
      const state = draggingRef.current;
      draggingRef.current = null;
      setDropLine(null);
      if (!state) return;
      if (state.moved) {
        moveBlockToIndex(state.sourceIdx, state.dropIdx);
      } else {
        setMenuOpen((prev) => !prev);
      }
    };

    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', onUp);
  };

  if (!editor || readOnly || !showBlockHandle || typeof document === 'undefined') return null;

  const focusBlock = (target: TargetBlockInfo) => {
    const insidePos = Math.min(editor.state.doc.content.size, target.pos + 1);
    editor.chain().setTextSelection(insidePos).focus().run();
  };

  const handleConvert = (cmdId: SlashCommandId) => {
    if (!hovered) return;
    focusBlock(hovered);
    executeBlockCommand(editor, cmdId, { onRequestUploadImage, onRequestUploadArtifact });
    setMenuOpen(false);
  };

  const handleCopyMarkdown = async () => {
    if (!hovered) return;
    const md = serializeBlockHtml(hovered.el.outerHTML).trim();
    try {
      await navigator.clipboard.writeText(md);
      pushToast('已复制块 Markdown', 'ok');
    } catch {
      pushToast('复制失败，请手动选中复制', 'warn');
    }
    setMenuOpen(false);
  };

  const handleDuplicate = () => {
    if (!hovered) return;
    const node = editor.state.doc.nodeAt(hovered.pos);
    if (!node) return;
    const insertAt = hovered.pos + hovered.nodeSize;
    editor.view.dispatch(editor.state.tr.insert(insertAt, node.copy(node.content)));
    setMenuOpen(false);
    pushToast('已复制一份', 'ok');
  };

  const handleInsertBelow = () => {
    if (!hovered) return;
    const paragraphType = editor.state.schema.nodes.paragraph;
    if (!paragraphType) return;
    const insertAt = hovered.pos + hovered.nodeSize;
    const tr = editor.state.tr.insert(insertAt, paragraphType.create());
    editor.view.dispatch(tr);
    editor.chain().setTextSelection(insertAt + 1).focus().insertContent('/').run();
    setMenuOpen(false);
    setHovered(null);
    setHandlePos(null);
    setHighlightRect(null);
  };

  const handleDelete = () => {
    if (!hovered) return;
    const tr = editor.state.tr.delete(hovered.pos, hovered.pos + hovered.nodeSize);
    editor.view.dispatch(tr);
    setMenuOpen(false);
    setHovered(null);
    setHandlePos(null);
    setHighlightRect(null);
  };

  return (
    <>
      {highlightRect && (menuOpen || hovered)
        ? createPortal(
            <div
              className={`wb-block-highlight ${menuOpen ? 'is-locked' : ''}`}
              aria-hidden="true"
              style={{
                left: `${highlightRect.left}px`,
                top: `${highlightRect.top}px`,
                width: `${highlightRect.width}px`,
                height: `${highlightRect.height}px`,
              }}
            />,
            document.body
          )
        : null}

      {dropLine
        ? createPortal(
            <div
              className="wb-block-drop-line"
              aria-hidden="true"
              style={{
                left: `${dropLine.left}px`,
                top: `${dropLine.top}px`,
                width: `${dropLine.width}px`,
              }}
            />,
            document.body
          )
        : null}

      {handlePos && hovered
        ? createPortal(
            <button
              ref={handleRef}
              type="button"
              className={`wb-block-handle ${menuOpen ? 'is-open' : ''}`}
              aria-label="块操作菜单"
              aria-haspopup="menu"
              aria-expanded={menuOpen}
              title="点击打开块菜单，拖拽调整顺序"
              style={{ left: `${handlePos.left}px`, top: `${handlePos.top}px` }}
              onPointerDown={handlePointerDown}
            >
              <span className="wb-block-handle-glyph">
                <BlockTypeIcon id={hovered.id} size={13} />
              </span>
              <GripVertical size={12} aria-hidden="true" />
            </button>,
            document.body
          )
        : null}

      {menuOpen && hovered
        ? createPortal(
            <div
              ref={menuRef}
              className="wb-block-menu"
              role="menu"
              aria-label="块操作"
              style={{ position: 'fixed', left: 0, top: 0, visibility: 'hidden' }}
            >
              <div className="wb-block-convert-grid" role="group" aria-label="快速转换块类型">
                {BLOCK_CONVERT_ITEMS.map((item) => (
                  <button
                    key={item.id}
                    type="button"
                    role="menuitem"
                    title={item.label}
                    aria-label={`转换为${item.label}`}
                    className={`wb-block-convert-btn ${hovered.id === item.id ? 'is-active' : ''}`}
                    onClick={() => handleConvert(item.id)}
                  >
                    <BlockTypeIcon id={item.id} size={14} />
                  </button>
                ))}
              </div>

              <div className="wb-block-menu-sep" role="separator" />

              {onOpenComments ? (
                <button
                  type="button"
                  role="menuitem"
                  className="wb-block-menu-item"
                  onClick={() => {
                    setMenuOpen(false);
                    onOpenComments();
                  }}
                >
                  <MessageSquarePlus size={14} />
                  <span>评论</span>
                </button>
              ) : null}

              <button
                type="button"
                role="menuitem"
                className="wb-block-menu-item"
                onClick={() => void handleCopyMarkdown()}
              >
                <Copy size={14} />
                <span>复制 Markdown</span>
              </button>

              <button
                type="button"
                role="menuitem"
                className="wb-block-menu-item"
                onClick={handleDuplicate}
              >
                <CopyPlus size={14} />
                <span>复制一份</span>
              </button>

              <button
                type="button"
                role="menuitem"
                className="wb-block-menu-item"
                disabled={hovered.index <= 0}
                onClick={() => moveBlockToIndex(hovered.index, hovered.index - 1)}
              >
                <ArrowUp size={14} />
                <span>上移</span>
              </button>

              <button
                type="button"
                role="menuitem"
                className="wb-block-menu-item"
                disabled={hovered.index >= totalBlocks - 1}
                onClick={() => moveBlockToIndex(hovered.index, hovered.index + 2)}
              >
                <ArrowDown size={14} />
                <span>下移</span>
              </button>

              <div className="wb-block-menu-sep" role="separator" />

              <button
                type="button"
                role="menuitem"
                className="wb-block-menu-item"
                onClick={handleInsertBelow}
              >
                <Plus size={14} />
                <span>在下方添加</span>
              </button>

              <button
                type="button"
                role="menuitem"
                className="wb-block-menu-item is-danger"
                onClick={handleDelete}
              >
                <Trash2 size={14} />
                <span>删除</span>
              </button>
            </div>,
            document.body
          )
        : null}
    </>
  );
}
