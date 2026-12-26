import { type PointerEvent as ReactPointerEvent, type WheelEvent as ReactWheelEvent, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  Check,
  ChevronsDownUp,
  ChevronsUpDown,
  Download,
  ImageDown,
  Maximize,
  Minus,
  Plus,
} from 'lucide-react';
import {
  addMindmapChildLine,
  computeMindmapLayout,
  type MindmapNode,
  parseMarkdownToMindmap,
  toggleMindmapTaskLine,
  updateMindmapNodeLine,
} from './mindmapUtils';

const BRANCH_DOT_COLORS = [
  'var(--tag-blue-dot)',
  'var(--tag-teal-dot)',
  'var(--tag-purple-dot)',
  'var(--tag-green-dot)',
  'var(--tag-amber-dot)',
  'var(--tag-orange-dot)',
];

const BRANCH_FALLBACK_HEX = ['#3b82f6', '#14b8a6', '#8b5cf6', '#22c55e', '#f59e0b', '#f97316'];

function resolveVarColor(cssVar: string, fallback: string): string {
  if (typeof window === 'undefined') return fallback;
  const m = /var\((--[^)]+)\)/.exec(cssVar);
  if (!m) return fallback;
  const val = getComputedStyle(document.documentElement).getPropertyValue(m[1]!).trim();
  return val || fallback;
}

export function MindmapView({
  title,
  markdown,
  readOnly = false,
  onTitleChange,
  onChange,
}: {
  title: string;
  markdown: string;
  readOnly?: boolean;
  onTitleChange: (nextTitle: string) => void;
  onChange: (nextMarkdown: string) => void;
}) {
  const stageRef = useRef<HTMLDivElement>(null);
  const panRef = useRef<{ startX: number; startY: number; origX: number; origY: number } | null>(null);
  const skipBlurRef = useRef(false);

  const [collapsedIds, setCollapsedIds] = useState<Set<string>>(() => new Set());
  const [selectedId, setSelectedId] = useState<string>('root');
  const [editingId, setEditingId] = useState<string | null>(null);
  const [editDraft, setEditDraft] = useState<string>('');
  const [zoom, setZoom] = useState<number>(1);
  const [pan, setPan] = useState<{ x: number; y: number }>({ x: 64, y: 240 });
  const [isPanning, setIsPanning] = useState(false);

  const root = useMemo(() => parseMarkdownToMindmap(title, markdown), [title, markdown]);
  const layout = useMemo(() => computeMindmapLayout(root, collapsedIds), [root, collapsedIds]);

  const nodeMap = useMemo(() => {
    const m = new Map<string, MindmapNode>();
    const walk = (n: MindmapNode) => {
      m.set(n.id, n);
      for (const c of n.children) walk(c);
    };
    walk(root);
    return m;
  }, [root]);

  const fitToView = useCallback(() => {
    const el = stageRef.current;
    if (!el) return;
    const rect = el.getBoundingClientRect();
    const contentW = Math.max(240, layout.maxX - layout.minX + 120);
    const contentH = Math.max(180, layout.maxY - layout.minY + 120);
    const scale = Math.max(0.35, Math.min(1.15, Math.min(rect.width / contentW, rect.height / contentH)));
    const centerX = (layout.minX + layout.maxX) / 2;
    const centerY = (layout.minY + layout.maxY) / 2;
    setZoom(Number(scale.toFixed(2)));
    setPan({
      x: Math.round(rect.width / 2 - centerX * scale),
      y: Math.round(rect.height / 2 - centerY * scale),
    });
  }, [layout.maxX, layout.maxY, layout.minX, layout.minY]);

  useEffect(() => {
    const t = window.setTimeout(fitToView, 60);
    return () => window.clearTimeout(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const commitEdit = useCallback(
    (nodeId: string, nextVal: string) => {
      const target = nodeMap.get(nodeId);
      setEditingId(null);
      if (!target || readOnly) return;
      const trimmed = nextVal.trim();
      if (!trimmed) return;
      if (target.kind === 'root') {
        if (trimmed !== title) onTitleChange(trimmed);
        return;
      }
      if (trimmed !== target.text) {
        onChange(updateMindmapNodeLine(markdown, target.lineIndex, target.prefix, trimmed));
      }
    },
    [markdown, nodeMap, onChange, onTitleChange, readOnly, title]
  );

  const handleAddChild = useCallback(
    (parentNode: MindmapNode) => {
      if (readOnly) return;
      const nextMd = addMindmapChildLine(markdown, parentNode, '新节点');
      onChange(nextMd);
      if (collapsedIds.has(parentNode.id)) {
        setCollapsedIds((prev) => {
          const copy = new Set(prev);
          copy.delete(parentNode.id);
          return copy;
        });
      }
    },
    [collapsedIds, markdown, onChange, readOnly]
  );

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.defaultPrevented || editingId) return;
      if (e.key === 'Tab' && !readOnly) {
        const target = nodeMap.get(selectedId);
        if (target) {
          e.preventDefault();
          handleAddChild(target);
        }
      } else if (e.key === 'Enter' && !readOnly) {
        const target = nodeMap.get(selectedId);
        if (target && document.activeElement?.tagName !== 'INPUT') {
          e.preventDefault();
          setEditingId(target.id);
          setEditDraft(target.text);
        }
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [editingId, handleAddChild, nodeMap, readOnly, selectedId]);

  const toggleCollapse = (id: string) => {
    setCollapsedIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const collapseToFirstLevel = () => {
    const next = new Set<string>();
    for (const c of root.children) {
      if (c.children.length > 0) next.add(c.id);
    }
    setCollapsedIds(next);
  };

  const handlePointerDown = (e: ReactPointerEvent<HTMLDivElement>) => {
    if ((e.target as HTMLElement).closest('.wb-mindmap-node, .wb-mindmap-toolbar')) return;
    if (e.button !== 0) return;
    panRef.current = { startX: e.clientX, startY: e.clientY, origX: pan.x, origY: pan.y };
    setIsPanning(true);
    e.currentTarget.setPointerCapture(e.pointerId);
  };

  const handlePointerMove = (e: ReactPointerEvent<HTMLDivElement>) => {
    if (!panRef.current) return;
    setPan({
      x: panRef.current.origX + (e.clientX - panRef.current.startX),
      y: panRef.current.origY + (e.clientY - panRef.current.startY),
    });
  };

  const handlePointerUp = (e: ReactPointerEvent<HTMLDivElement>) => {
    if (!panRef.current) return;
    panRef.current = null;
    setIsPanning(false);
    try {
      e.currentTarget.releasePointerCapture(e.pointerId);
    } catch {
      // ignore
    }
  };

  const handleWheel = (e: ReactWheelEvent<HTMLDivElement>) => {
    if (e.ctrlKey || e.metaKey) {
      e.preventDefault();
      const factor = e.deltaY < 0 ? 1.1 : 0.91;
      setZoom((z) => Number(Math.max(0.3, Math.min(2.2, z * factor)).toFixed(2)));
    } else {
      setPan((p) => ({ x: p.x - e.deltaX, y: p.y - e.deltaY }));
    }
  };

  const buildExportSvg = useCallback((): string => {
    const pad = 48;
    const width = Math.max(400, Math.round(layout.maxX - layout.minX + pad * 2));
    const height = Math.max(240, Math.round(layout.maxY - layout.minY + pad * 2));
    const ox = -layout.minX + pad;
    const oy = -layout.minY + pad;

    const bg = resolveVarColor('var(--bg-canvas)', '#ffffff');
    const cardBg = resolveVarColor('var(--bg-elevated)', '#ffffff');
    const borderCol = resolveVarColor('var(--border)', '#d4d4d8');
    const textCol = resolveVarColor('var(--text-1)', '#18181b');
    const accentBg = resolveVarColor('var(--accent)', '#2563eb');
    const escapeXml = (s: string) =>
      s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

    const edgeEls = layout.edges
      .map((edge) => {
        const col = resolveVarColor(
          BRANCH_DOT_COLORS[edge.branchIndex % BRANCH_DOT_COLORS.length]!,
          BRANCH_FALLBACK_HEX[edge.branchIndex % BRANCH_FALLBACK_HEX.length]!
        );
        return `<path d="${edge.d}" transform="translate(${ox},${oy})" fill="none" stroke="${col}" stroke-opacity="0.55" stroke-width="2" />`;
      })
      .join('');

    const nodeEls = layout.nodes
      .map((pn) => {
        const x = pn.x + ox;
        const y = pn.y + oy;
        const isRoot = pn.node.kind === 'root';
        const dotCol = isRoot
          ? accentBg
          : resolveVarColor(
              BRANCH_DOT_COLORS[Math.max(0, pn.branchIndex) % BRANCH_DOT_COLORS.length]!,
              BRANCH_FALLBACK_HEX[Math.max(0, pn.branchIndex) % BRANCH_FALLBACK_HEX.length]!
            );
        const fill = isRoot ? accentBg : cardBg;
        const stroke = isRoot ? accentBg : borderCol;
        const fg = isRoot ? '#ffffff' : textCol;
        const fs = isRoot ? 15 : pn.node.kind === 'heading' ? 13 : 12.5;
        const fw = isRoot || pn.node.kind === 'heading' ? 600 : 400;
        return [
          `<rect x="${x}" y="${y}" width="${pn.width}" height="${pn.height}" rx="8" fill="${fill}" stroke="${stroke}" stroke-width="1" />`,
          isRoot ? '' : `<rect x="${x + 1}" y="${y + 8}" width="3" height="${pn.height - 16}" rx="1.5" fill="${dotCol}" />`,
          `<text x="${x + (isRoot ? 16 : 14)}" y="${y + pn.height / 2 + 4.5}" fill="${fg}" font-family="system-ui,-apple-system,sans-serif" font-size="${fs}" font-weight="${fw}">${escapeXml(pn.node.text)}</text>`,
        ].join('');
      })
      .join('');

    return `<?xml version="1.0" encoding="UTF-8"?><svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="0 0 ${width} ${height}"><rect width="${width}" height="${height}" fill="${bg}"/>${edgeEls}${nodeEls}</svg>`;
  }, [layout]);

  const handleExportSvg = () => {
    const svg = buildExportSvg();
    const blob = new Blob([svg], { type: 'image/svg+xml;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `${(title || 'mindmap').replace(/[^a-zA-Z0-9\u4e00-\u9fa5-_]+/g, '-').slice(0, 48)}.svg`;
    a.click();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
  };

  const handleExportPng = () => {
    const svg = buildExportSvg();
    const img = new Image();
    const blob = new Blob([svg], { type: 'image/svg+xml;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    img.onload = () => {
      const scale = 2;
      const canvas = document.createElement('canvas');
      canvas.width = img.width * scale;
      canvas.height = img.height * scale;
      const ctx = canvas.getContext('2d');
      if (ctx) {
        ctx.scale(scale, scale);
        ctx.drawImage(img, 0, 0);
        canvas.toBlob((pngBlob) => {
          if (!pngBlob) return;
          const pngUrl = URL.createObjectURL(pngBlob);
          const a = document.createElement('a');
          a.href = pngUrl;
          a.download = `${(title || 'mindmap').replace(/[^a-zA-Z0-9\u4e00-\u9fa5-_]+/g, '-').slice(0, 48)}.png`;
          a.click();
          window.setTimeout(() => URL.revokeObjectURL(pngUrl), 1000);
        }, 'image/png');
      }
      URL.revokeObjectURL(url);
    };
    img.src = url;
  };

  return (
    <div className="wb-mindmap-shell">
      <div className="wb-mindmap-toolbar" role="toolbar" aria-label="思维导图工具栏">
        <button
          type="button"
          className="budde-icon-btn"
          title="缩小"
          aria-label="缩小"
          onClick={() => setZoom((z) => Number(Math.max(0.3, z - 0.1).toFixed(2)))}
        >
          <Minus size={14} />
        </button>
        <span className="wb-mindmap-zoom tnum">{Math.round(zoom * 100)}%</span>
        <button
          type="button"
          className="budde-icon-btn"
          title="放大"
          aria-label="放大"
          onClick={() => setZoom((z) => Number(Math.min(2.2, z + 0.1).toFixed(2)))}
        >
          <Plus size={14} />
        </button>
        <button type="button" className="budde-btn is-compact" onClick={fitToView}>
          <Maximize size={12} /> 适应画布
        </button>
        <button type="button" className="budde-btn is-compact" onClick={() => setCollapsedIds(new Set())}>
          <ChevronsUpDown size={12} /> 全部展开
        </button>
        <button type="button" className="budde-btn is-compact" onClick={collapseToFirstLevel}>
          <ChevronsDownUp size={12} /> 收起到一级
        </button>
        <span className="wb-mindmap-sep" aria-hidden="true" />
        <button type="button" className="budde-btn is-compact" onClick={handleExportSvg}>
          <Download size={12} /> SVG
        </button>
        <button type="button" className="budde-btn is-compact" onClick={handleExportPng}>
          <ImageDown size={12} /> PNG
        </button>
        <span className="wb-mindmap-hint">双击编辑 · Tab 添加子节点 · 拖拽平移</span>
      </div>

      <div
        ref={stageRef}
        className={`wb-mindmap-stage ${isPanning ? 'is-panning' : ''}`}
        onPointerDown={handlePointerDown}
        onPointerMove={handlePointerMove}
        onPointerUp={handlePointerUp}
        onPointerCancel={handlePointerUp}
        onWheel={handleWheel}
      >
        <div
          className="wb-mindmap-viewport"
          style={{ transform: `translate(${pan.x}px, ${pan.y}px) scale(${zoom})` }}
        >
          <svg className="wb-mindmap-edges" overflow="visible" aria-hidden="true">
            {layout.edges.map((edge) => (
              <path
                key={edge.id}
                d={edge.d}
                fill="none"
                stroke={BRANCH_DOT_COLORS[edge.branchIndex % BRANCH_DOT_COLORS.length]}
                strokeOpacity={0.58}
                strokeWidth={2}
              />
            ))}
          </svg>

          {layout.nodes.map((pn) => {
            const { node } = pn;
            const isRoot = node.kind === 'root';
            const isSelected = selectedId === node.id;
            const isEditing = editingId === node.id;
            const branchColor = BRANCH_DOT_COLORS[Math.max(0, pn.branchIndex) % BRANCH_DOT_COLORS.length];
            const hasChildren = node.children.length > 0;
            const isCollapsed = collapsedIds.has(node.id);

            return (
              <div
                key={node.id}
                className={`wb-mindmap-node is-${node.kind} ${isSelected ? 'is-selected' : ''} ${node.checked ? 'is-checked' : ''}`}
                style={{
                  left: `${pn.x}px`,
                  top: `${pn.y}px`,
                  width: `${pn.width}px`,
                  height: `${pn.height}px`,
                }}
                onClick={(e) => {
                  e.stopPropagation();
                  setSelectedId(node.id);
                }}
                onDoubleClick={(e) => {
                  e.stopPropagation();
                  if (readOnly) return;
                  skipBlurRef.current = false;
                  setSelectedId(node.id);
                  setEditingId(node.id);
                  setEditDraft(node.text);
                }}
              >
                {!isRoot ? (
                  <span
                    className="wb-mindmap-accent"
                    style={{ background: branchColor }}
                    aria-hidden="true"
                  />
                ) : null}

                {node.kind === 'task' ? (
                  <button
                    type="button"
                    className={`wb-mindmap-check ${node.checked ? 'is-checked' : ''}`}
                    aria-label={node.checked ? '取消完成' : '标记完成'}
                    onClick={(e) => {
                      e.stopPropagation();
                      if (!readOnly) onChange(toggleMindmapTaskLine(markdown, node.lineIndex));
                    }}
                  >
                    {node.checked ? <Check size={10} /> : null}
                  </button>
                ) : null}

                {isEditing ? (
                  <input
                    autoFocus
                    type="text"
                    className="wb-mindmap-input"
                    value={editDraft}
                    onChange={(e) => setEditDraft(e.target.value)}
                    onBlur={(e) => {
                      if (skipBlurRef.current) {
                        skipBlurRef.current = false;
                        return;
                      }
                      commitEdit(node.id, e.currentTarget.value);
                    }}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter' && !e.nativeEvent.isComposing) {
                        e.preventDefault();
                        e.stopPropagation();
                        skipBlurRef.current = true;
                        commitEdit(node.id, e.currentTarget.value);
                      } else if (e.key === 'Escape') {
                        e.preventDefault();
                        e.stopPropagation();
                        skipBlurRef.current = true;
                        setEditingId(null);
                      }
                    }}
                  />
                ) : (
                  <span className="wb-mindmap-label">{node.text}</span>
                )}

                {hasChildren ? (
                  <button
                    type="button"
                    className={`wb-mindmap-toggle ${isCollapsed ? 'is-collapsed' : ''}`}
                    aria-label={isCollapsed ? '展开子节点' : '折叠子节点'}
                    onClick={(e) => {
                      e.stopPropagation();
                      toggleCollapse(node.id);
                    }}
                  >
                    {isCollapsed ? pn.hiddenCount : '−'}
                  </button>
                ) : null}

                {isSelected && !readOnly && !isEditing ? (
                  <button
                    type="button"
                    className="wb-mindmap-add"
                    title="添加子节点 (Tab)"
                    aria-label="添加子节点"
                    onClick={(e) => {
                      e.stopPropagation();
                      handleAddChild(node);
                    }}
                  >
                    <Plus size={11} />
                  </button>
                ) : null}
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}

export default MindmapView;
