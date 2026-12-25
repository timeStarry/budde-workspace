import { type PointerEvent as ReactPointerEvent, useMemo, useRef, useState } from 'react';
import { useVirtualizer } from '@tanstack/react-virtual';
import { ChevronDown, ChevronRight, FileCode2, FileText, MoreHorizontal, Plus } from 'lucide-react';
import { useTreeUiStore } from '../../app/stores/treeUiStore';
import type { TreeNodeSummary } from '../../shared/api/types';
import { Dropdown } from '../../shared/ui/Primitives';
import { ColorDot } from '../../shared/ui/Primitives';
import { computeDropPosition, flattenVisibleTree, isDescendant, type NormalizedTreeIndex } from './treeUtils';

const EMPTY_EXPANDED_IDS: string[] = [];

export function RecursiveTree({
  index,
  selectedNodeId,
  onSelectNode,
  onCreateChild,
  onUploadChildArtifact,
  onRenameNode,
  onDeleteNode,
  onMoveIntraSpace,
  onOpenCrossSpaceMove,
}: {
  index: NormalizedTreeIndex;
  selectedNodeId: string | null;
  onSelectNode: (node: TreeNodeSummary, preview: boolean) => void;
  onCreateChild: (parentId: string | null) => void;
  onUploadChildArtifact: (parentId: string | null) => void;
  onRenameNode: (node: TreeNodeSummary) => void;
  onDeleteNode: (node: TreeNodeSummary, mode: 'cascade_trash' | 'reparent_children') => void;
  onMoveIntraSpace: (nodeId: string, anchorId: string, position: 'before' | 'inside' | 'after') => void;
  onOpenCrossSpaceMove: (node: TreeNodeSummary) => void;
}) {
  const scrollRef = useRef<HTMLDivElement>(null);
  const expandedList = useTreeUiStore((s) => s.expandedBySpace[index.spaceId] ?? EMPTY_EXPANDED_IDS);
  const focusedRootId = useTreeUiStore((s) => s.focusedRootBySpace[index.spaceId] ?? null);
  const filterQuery = useTreeUiStore((s) => s.filterQuery);
  const toggleExpanded = useTreeUiStore((s) => s.toggleExpanded);
  const setExpanded = useTreeUiStore((s) => s.setExpanded);
  const setFocusedRoot = useTreeUiStore((s) => s.setFocusedRoot);

  const expandedSet = useMemo(() => new Set(expandedList), [expandedList]);
  const rows = useMemo(
    () => flattenVisibleTree(index, expandedSet, focusedRootId, filterQuery),
    [index, expandedSet, focusedRootId, filterQuery]
  );

  const virtualizer = useVirtualizer({
    count: rows.length,
    getScrollElement: () => scrollRef.current,
    estimateSize: () => 30,
    overscan: 8,
  });

  const [draggingId, setDraggingId] = useState<string | null>(null);
  const [dropState, setDropState] = useState<{ targetId: string; pos: 'before' | 'inside' | 'after' } | null>(null);
  const hoverExpandTimer = useRef<number | null>(null);

  const clearTimer = () => {
    if (hoverExpandTimer.current !== null) {
      window.clearTimeout(hoverExpandTimer.current);
      hoverExpandTimer.current = null;
    }
  };

  const handleRowPointerDown = (e: ReactPointerEvent, nodeId: string) => {
    if (e.button !== 0 || (e.target as HTMLElement).closest('button')) return;
    const startY = e.clientY;
    let started = false;
    const onMove = (ev: PointerEvent) => {
      if (!started && Math.abs(ev.clientY - startY) > 6) {
        started = true;
        setDraggingId(nodeId);
      }
      if (!started) return;
      const el = document.elementFromPoint(ev.clientX, ev.clientY)?.closest('[data-tree-row-id]') as HTMLElement | null;
      if (!el) {
        setDropState(null);
        clearTimer();
        return;
      }
      const targetId = el.dataset.treeRowId!;
      if (isDescendant(index, nodeId, targetId)) {
        setDropState(null);
        clearTimer();
        return;
      }
      const rect = el.getBoundingClientRect();
      const pos = computeDropPosition(ev.clientY, rect.top, rect.height);
      setDropState({ targetId, pos });
      if (pos === 'inside') {
        const target = index.nodesById[targetId];
        if (target?.has_children && !expandedSet.has(targetId) && hoverExpandTimer.current === null) {
          hoverExpandTimer.current = window.setTimeout(() => {
            setExpanded(index.spaceId, targetId, true);
            hoverExpandTimer.current = null;
          }, 600);
        }
      } else {
        clearTimer();
      }
    };
    const onUp = () => {
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerup', onUp);
      clearTimer();
      if (started && dropState) {
        onMoveIntraSpace(nodeId, dropState.targetId, dropState.pos);
      }
      setDraggingId(null);
      setDropState(null);
    };
    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', onUp);
  };

  const focusedNode = focusedRootId ? index.nodesById[focusedRootId] : null;

  return (
    <div ref={scrollRef} className="wb-tree-scroll" role="tree" aria-label="空间文档目录">
      {focusedNode ? (
        <div className="wb-card" style={{ marginBottom: '8px', flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' }}>
          <span style={{ fontSize: '11.5px', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
            聚焦：{focusedNode.title}
          </span>
          <button type="button" className="budde-btn is-compact" onClick={() => setFocusedRoot(index.spaceId, null)}>
            返回
          </button>
        </div>
      ) : null}

      {rows.length === 0 ? (
        <div style={{ padding: '16px 8px', textAlign: 'center', color: 'var(--text-3-aa)', fontSize: '12px' }}>
          {filterQuery ? '未找到匹配文档' : '暂无文档，点击上方新建'}
        </div>
      ) : (
        <div style={{ height: `${virtualizer.getTotalSize()}px`, position: 'relative', width: '100%' }}>
          {virtualizer.getVirtualItems().map((vRow) => {
            const item = rows[vRow.index]!;
            const isSelected = selectedNodeId === item.id;
            const dropClass =
              dropState?.targetId === item.id && draggingId !== item.id
                ? `is-drop-${dropState.pos}`
                : '';

            return (
              <div
                key={item.id}
                data-tree-row-id={item.id}
                role="treeitem"
                aria-level={item.relativeDepth + 1}
                aria-expanded={item.hasChildren ? item.isExpanded : undefined}
                aria-selected={isSelected}
                tabIndex={isSelected ? 0 : -1}
                className={`wb-tree-row ${isSelected ? 'is-selected' : ''} ${dropClass}`}
                style={{
                  position: 'absolute',
                  top: 0,
                  left: 0,
                  width: '100%',
                  transform: `translateY(${vRow.start}px)`,
                  paddingLeft: `${4 + item.visualDepth * 14}px`,
                }}
                onPointerDown={(e) => handleRowPointerDown(e, item.id)}
                onClick={() => onSelectNode(item.node, true)}
                onDoubleClick={() => onSelectNode(item.node, false)}
              >
                <button
                  type="button"
                  className="wb-tree-chev"
                  aria-label={item.isExpanded ? '折叠子文档' : '展开子文档'}
                  style={{ visibility: item.hasChildren ? 'visible' : 'hidden' }}
                  onClick={(e) => {
                    e.stopPropagation();
                    toggleExpanded(index.spaceId, item.id);
                  }}
                >
                  {item.isExpanded ? <ChevronDown size={12} /> : <ChevronRight size={12} />}
                </button>
                {item.node.node_kind === 'html_artifact' ? (
                  <FileCode2 size={14} aria-hidden="true" style={{ flexShrink: 0, color: 'var(--accent-text)' }} />
                ) : (
                  <FileText size={14} aria-hidden="true" style={{ flexShrink: 0 }} />
                )}
                <span className="wb-tree-title">{item.node.title}</span>
                {item.node.lifecycle_badge ? (
                  <span title={item.node.lifecycle_badge.stage_name || item.node.lifecycle_badge.status} style={{ display: 'inline-flex', flexShrink: 0 }}>
                    <ColorDot token={item.node.lifecycle_badge.color_token} size={6} />
                  </span>
                ) : null}
                {item.node.has_unread_agent_activity ? (
                  <span className="wb-unread-agent-dot" title="有未读 Agent 动态" aria-label="有未读 Agent 动态" />
                ) : null}
                {item.isCapped ? <span className="wb-tree-depth-badge">L{item.relativeDepth + 1}</span> : null}
                <div className="wb-tree-row-actions" onClick={(e) => e.stopPropagation()}>
                  <button
                    type="button"
                    className="wb-tree-chev"
                    aria-label="新建子文档"
                    onClick={() => onCreateChild(item.id)}
                  >
                    <Plus size={12} />
                  </button>
                  <Dropdown
                    ariaLabel="文档操作菜单"
                    align="end"
                    trigger={<MoreHorizontal size={13} />}
                    options={[
                      { value: 'new-child', label: '新建子 Markdown 文档' },
                      { value: 'new-artifact', label: '上传子 HTML 产物' },
                      { value: 'rename', label: '重命名' },
                      { value: 'focus', label: '聚焦此子树' },
                      { value: 'move-space', label: '移动到其他空间…' },
                      { value: 'trash-cascade', label: '移入回收站（含子文档）', danger: true },
                      { value: 'trash-reparent', label: '仅删此文档（提升子文档）', danger: true },
                    ]}
                    onSelect={(val) => {
                      if (val === 'new-child') onCreateChild(item.id);
                      else if (val === 'new-artifact') onUploadChildArtifact(item.id);
                      else if (val === 'rename') onRenameNode(item.node);
                      else if (val === 'focus') setFocusedRoot(index.spaceId, item.id);
                      else if (val === 'move-space') onOpenCrossSpaceMove(item.node);
                      else if (val === 'trash-cascade') onDeleteNode(item.node, 'cascade_trash');
                      else if (val === 'trash-reparent') onDeleteNode(item.node, 'reparent_children');
                    }}
                  />
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
