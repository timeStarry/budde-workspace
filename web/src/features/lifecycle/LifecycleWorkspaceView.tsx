import { useMemo, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Archive, ArchiveRestore, CheckCircle2, Pin, Plus, Settings2, Undo2 } from 'lucide-react';
import { lifecycleApi } from '../../shared/api/endpoints';
import type { LifecycleConfigResponse, NodeLifecycleDTO } from '../../shared/api/types';
import { ColorDot, Dropdown } from '../../shared/ui/Primitives';
import { useToastStore } from '../../shared/ui/Toast';
import { formatOverdueLabel, groupItemsByStage, STATUS_LABELS } from './lifecycleUtils';

type LifecycleViewTab = 'pool' | 'active' | 'board' | 'archive';

export default function LifecycleWorkspaceView({
  spaceId,
  config,
  onOpenNode,
  onOpenQuickCapture,
  onOpenConfig,
}: {
  spaceId: string;
  config: LifecycleConfigResponse | null;
  onOpenNode: (nodeId: string) => void;
  onOpenQuickCapture: () => void;
  onOpenConfig: () => void;
}) {
  const queryClient = useQueryClient();
  const pushToast = useToastStore((s) => s.push);

  const [tab, setTab] = useState<LifecycleViewTab>('active');
  const [activeFilter, setActiveFilter] = useState<'active' | 'needs_review' | 'paused' | 'done'>('active');
  const [sort, setSort] = useState('urgency');
  const [boardTypeId, setBoardTypeId] = useState('');
  const [selectedPoolIds, setSelectedPoolIds] = useState<string[]>([]);
  const [undoBanner, setUndoBanner] = useState<{ batchId: string; count: number } | null>(null);
  const [busy, setBusy] = useState(false);

  const itemTypes = config?.item_types ?? [];
  const selectedBoardType = useMemo(
    () => itemTypes.find((t) => t.id === boardTypeId) ?? itemTypes.find((t) => t.is_default) ?? itemTypes[0] ?? null,
    [itemTypes, boardTypeId]
  );

  const listQuery = useQuery({
    queryKey: ['lifecycle-items', spaceId, tab, activeFilter, sort, selectedBoardType?.id],
    queryFn: () =>
      lifecycleApi.listItems(spaceId, {
        view: tab,
        status: tab === 'active' ? activeFilter : undefined,
        item_type_id: tab === 'board' ? selectedBoardType?.id : undefined,
        sort,
        limit: 200,
      }),
    enabled: Boolean(spaceId),
  });

  const items = listQuery.data?.items ?? [];
  const counts = listQuery.data?.counts ?? { pool: 0, active: 0, needs_review: 0, paused: 0, done: 0, archived: 0 };
  const boardColumns = useMemo(() => groupItemsByStage(selectedBoardType, items), [selectedBoardType, items]);

  const refresh = async () => {
    await queryClient.invalidateQueries({ queryKey: ['lifecycle-items', spaceId] });
    await queryClient.invalidateQueries({ queryKey: ['tree', spaceId] });
    await queryClient.invalidateQueries({ queryKey: ['node'] });
  };

  const togglePoolSelect = (nodeId: string) => {
    setSelectedPoolIds((prev) => (prev.includes(nodeId) ? prev.filter((id) => id !== nodeId) : [...prev, nodeId]));
  };

  const handleBatchTriage = async (action: 'activate' | 'archive' | 'detach') => {
    if (selectedPoolIds.length === 0 || busy) return;
    setBusy(true);
    try {
      const defType = itemTypes.find((t) => t.is_default) ?? itemTypes[0];
      const initStage = defType?.stages.find((s) => s.is_initial) ?? defType?.stages[0];
      const res = await lifecycleApi.batchTriage(spaceId, {
        action,
        node_ids: selectedPoolIds,
        ...(action === 'activate' && defType && initStage ? { item_type_id: defType.id, stage_id: initStage.id } : {}),
      });
      setSelectedPoolIds([]);
      await refresh();
      pushToast(`批量处理完成（${res.affected_count} 条）`, 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '批量处理失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleBatchArchiveDone = async () => {
    if (busy) return;
    setBusy(true);
    try {
      const res = await lifecycleApi.batchArchiveDone(spaceId, {});
      if (res.affected_count > 0) {
        setUndoBanner({ batchId: res.batch_id, count: res.affected_count });
        pushToast(`已归档 ${res.affected_count} 条已完成条目`, 'ok');
      } else {
        pushToast('当前没有可归档的已完成条目', 'warn');
      }
      await refresh();
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '批量归档失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleUndoBatch = async () => {
    if (!undoBanner || busy) return;
    setBusy(true);
    try {
      const res = await lifecycleApi.undoBatch(spaceId, undoBanner.batchId);
      setUndoBanner(null);
      await refresh();
      pushToast(`已撤销归档，恢复 ${res.restored_count} 条条目`, 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '撤销失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleCheckin = async (item: NodeLifecycleDTO) => {
    setBusy(true);
    try {
      await lifecycleApi.reviewCheckin(item.node_id, item.lifecycle_version, '工作台回顾打卡');
      await refresh();
      pushToast('已打卡回顾', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '打卡失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleMoveStage = async (item: NodeLifecycleDTO, stageId: string) => {
    try {
      await lifecycleApi.updateNode(item.node_id, {
        expected_lifecycle_version: item.lifecycle_version,
        stage_id: stageId,
        status: item.status === 'pool' ? 'active' : item.status,
      });
      await refresh();
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '更新阶段失败', 'danger');
    }
  };

  const handleRestore = async (item: NodeLifecycleDTO, mode: 'previous' | 'reactivate') => {
    try {
      await lifecycleApi.restore(item.node_id, {
        expected_lifecycle_version: item.lifecycle_version,
        mode,
      });
      await refresh();
      pushToast('已恢复条目', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '恢复失败', 'danger');
    }
  };

  const handleQuickActivate = async (item: NodeLifecycleDTO) => {
    const t = itemTypes.find((x) => x.id === item.item_type?.id) ?? itemTypes.find((x) => x.is_default) ?? itemTypes[0];
    const st = t?.stages.find((s) => s.is_initial) ?? t?.stages[0];
    if (!t || !st) {
      pushToast('请先配置至少一个条目类型与阶段', 'warn');
      return;
    }
    try {
      await lifecycleApi.updateNode(item.node_id, {
        expected_lifecycle_version: item.lifecycle_version,
        status: 'active',
        item_type_id: t.id,
        stage_id: st.id,
      });
      await refresh();
      pushToast('已激活条目', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '激活失败', 'danger');
    }
  };

  return (
    <div className="wb-page-scroll">
      <div className="wb-page-inner">
        <header className="wb-page-head">
          <div>
            <h1 className="wb-page-title">工作流</h1>
            <p className="wb-page-sub">想法池、推进队列、阶段看板与归档（不改变原文档目录树）</p>
          </div>
          <div style={{ display: 'flex', gap: '8px', flexWrap: 'wrap' }}>
            <button type="button" className="budde-btn is-compact" onClick={onOpenConfig}>
              <Settings2 size={13} /> 类型与阶段
            </button>
            <button type="button" className="budde-btn is-primary is-compact" onClick={onOpenQuickCapture}>
              <Plus size={13} /> 快速捕获
            </button>
          </div>
        </header>

        {undoBanner ? (
          <div className="wb-banner is-warn" style={{ borderRadius: 'var(--r-sm)', marginBottom: '12px' }}>
            <span>已批量归档 {undoBanner.count} 条已完成条目（24 小时内可撤销）</span>
            <button type="button" className="budde-btn is-compact" disabled={busy} onClick={() => void handleUndoBatch()}>
              <Undo2 size={12} /> 撤销
            </button>
          </div>
        ) : null}

        <div className="wb-lc-toolbar">
          <div className="wb-mode-switch" role="tablist" aria-label="工作流视图">
            {([
              ['pool', `想法池 ${counts.pool}`],
              ['active', `进行中 ${counts.active}`],
              ['board', '看板'],
              ['archive', `已归档 ${counts.archived}`],
            ] as Array<[LifecycleViewTab, string]>).map(([k, lbl]) => (
              <button
                key={k}
                type="button"
                role="tab"
                aria-selected={tab === k}
                className={`wb-mode-btn tnum ${tab === k ? 'is-active' : ''}`}
                onClick={() => setTab(k)}
              >
                {lbl}
              </button>
            ))}
          </div>

          {tab === 'active' ? (
            <div style={{ display: 'flex', gap: '8px', alignItems: 'center', flexWrap: 'wrap' }}>
              <div className="wb-mode-switch" role="group" aria-label="推进子筛选">
                {([
                  ['active', `活跃 ${counts.active}`],
                  ['needs_review', `待回顾 ${counts.needs_review}`],
                  ['paused', `已暂停 ${counts.paused}`],
                  ['done', `已完成 ${counts.done}`],
                ] as const).map(([k, lbl]) => (
                  <button key={k} type="button" className={`wb-mode-btn tnum ${activeFilter === k ? 'is-active' : ''}`} onClick={() => setActiveFilter(k)}>
                    {lbl}
                  </button>
                ))}
              </div>
              <Dropdown
                ariaLabel="排序方式"
                align="end"
                trigger={<span className="budde-btn is-compact">排序 ▾</span>}
                options={[
                  { value: 'urgency', label: '回顾紧迫度' },
                  { value: 'updated', label: '最近更新' },
                  { value: 'enrolled', label: '最近加入' },
                  { value: 'oldest', label: '最早加入' },
                ]}
                onSelect={setSort}
              />
              {activeFilter === 'done' && counts.done > 0 ? (
                <button type="button" className="budde-btn is-compact" disabled={busy} onClick={() => void handleBatchArchiveDone()}>
                  <Archive size={12} /> 一键归档已完成
                </button>
              ) : null}
            </div>
          ) : null}

          {tab === 'board' && itemTypes.length > 0 ? (
            <div className="wb-mode-switch" role="group" aria-label="选择看板条目类型">
              {itemTypes.map((t) => (
                <button
                  key={t.id}
                  type="button"
                  className={`wb-mode-btn ${selectedBoardType?.id === t.id ? 'is-active' : ''}`}
                  onClick={() => setBoardTypeId(t.id)}
                >
                  <ColorDot token={t.color_token} size={6} /> {t.name}
                </button>
              ))}
            </div>
          ) : null}
        </div>

        {/* Pool Batch Triage Bar */}
        {tab === 'pool' && selectedPoolIds.length > 0 ? (
          <div className="wb-banner is-warn" style={{ borderRadius: 'var(--r-sm)', marginBottom: '12px' }}>
            <span className="tnum">已选中 {selectedPoolIds.length} 条想法</span>
            <div style={{ display: 'flex', gap: '6px' }}>
              <button type="button" className="budde-btn is-primary is-compact" disabled={busy} onClick={() => void handleBatchTriage('activate')}>批量激活</button>
              <button type="button" className="budde-btn is-compact" disabled={busy} onClick={() => void handleBatchTriage('archive')}>批量归档</button>
              <button type="button" className="budde-btn is-danger is-compact" disabled={busy} onClick={() => void handleBatchTriage('detach')}>批量退出</button>
            </div>
          </div>
        ) : null}

        {listQuery.isLoading ? (
          <div className="wb-empty-state">加载中…</div>
        ) : tab === 'board' ? (
          <div className="wb-board-grid">
            {boardColumns.map((col) => (
              <section key={col.stageId} className="wb-board-col">
                <header className="wb-board-col-head">
                  <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px' }}>
                    <ColorDot token={col.colorToken} size={7} />
                    <strong>{col.name}</strong>
                  </span>
                  <span className="wb-badge tnum">{col.items.length}</span>
                </header>
                <div className="wb-board-col-body">
                  {col.items.length === 0 ? (
                    <div className="wb-board-empty">暂无条目</div>
                  ) : (
                    col.items.map((item) => (
                      <article key={item.node_id} className="wb-card wb-lc-card">
                        <button type="button" className="wb-lc-title-btn" onClick={() => onOpenNode(item.node_id)}>
                          {item.is_pinned ? <Pin size={11} /> : null}
                          <span>{item.title || '未命名'}</span>
                        </button>
                        <div className="wb-lc-card-meta">
                          {formatOverdueLabel(item) ? (
                            <span className="wb-badge is-warn">{formatOverdueLabel(item)}</span>
                          ) : (
                            <span className="tnum">{item.child_count > 0 ? `${item.child_count} 子文档` : item.entry_presentation === 'card' ? '卡片' : '文档'}</span>
                          )}
                          {selectedBoardType ? (
                            <Dropdown
                              ariaLabel="移动阶段"
                              align="end"
                              trigger={<span className="budde-btn is-compact">移动 ▾</span>}
                              options={selectedBoardType.stages.map((s) => ({
                                value: s.id,
                                label: s.name,
                                colorToken: s.color_token,
                              }))}
                              onSelect={(sid) => void handleMoveStage(item, sid)}
                            />
                          ) : null}
                        </div>
                      </article>
                    ))
                  )}
                </div>
              </section>
            ))}
          </div>
        ) : items.length === 0 ? (
          <div className="wb-empty-state">
            <span>当前视图暂无条目。</span>
            {tab === 'pool' ? (
              <button type="button" className="budde-btn is-primary is-compact" onClick={onOpenQuickCapture}>
                + 捕获第一条想法
              </button>
            ) : null}
          </div>
        ) : (
          <div className="wb-lc-list">
            {items.map((item) => {
              const curType = itemTypes.find((t) => t.id === item.item_type?.id);
              const overdue = formatOverdueLabel(item);
              return (
                <article key={item.node_id} className="wb-card wb-lc-row">
                  <div className="wb-lc-row-main">
                    {tab === 'pool' ? (
                      <input
                        type="checkbox"
                        className="budde-checkbox"
                        checked={selectedPoolIds.includes(item.node_id)}
                        aria-label={`选择 ${item.title ?? item.node_id}`}
                        onChange={() => togglePoolSelect(item.node_id)}
                      />
                    ) : null}
                    <ColorDot token={item.stage?.color_token ?? item.item_type?.color_token ?? 'slate'} size={8} />
                    <button type="button" className="wb-lc-title-btn" onClick={() => onOpenNode(item.node_id)}>
                      {item.is_pinned ? <Pin size={12} /> : null}
                      <span>{item.title || '未命名'}</span>
                    </button>
                    {item.item_type ? <span className="wb-badge">{item.item_type.name}</span> : null}
                    {item.stage ? <span className="wb-badge">{item.stage.name}</span> : null}
                    {tab === 'archive' && item.previous_status ? (
                      <span className="wb-badge">归档前：{STATUS_LABELS[item.previous_status]}</span>
                    ) : null}
                    {overdue ? <span className="wb-badge is-warn">{overdue}</span> : null}
                  </div>
                  <div className="wb-lc-row-actions">
                    {tab === 'pool' ? (
                      <button type="button" className="budde-btn is-compact" onClick={() => void handleQuickActivate(item)}>
                        激活
                      </button>
                    ) : null}
                    {tab === 'active' && overdue ? (
                      <button type="button" className="budde-btn is-compact" disabled={busy} onClick={() => void handleCheckin(item)}>
                        <CheckCircle2 size={12} /> 打卡回顾
                      </button>
                    ) : null}
                    {tab === 'active' && curType ? (
                      <Dropdown
                        ariaLabel="切换阶段"
                        align="end"
                        trigger={<span className="budde-btn is-compact">阶段 ▾</span>}
                        options={curType.stages.map((s) => ({ value: s.id, label: s.name, colorToken: s.color_token }))}
                        onSelect={(sid) => void handleMoveStage(item, sid)}
                      />
                    ) : null}
                    {tab === 'archive' ? (
                      <>
                        <button type="button" className="budde-btn is-compact" onClick={() => void handleRestore(item, 'previous')}>
                          <ArchiveRestore size={12} /> 恢复原位
                        </button>
                        <button type="button" className="budde-btn is-compact" onClick={() => void handleRestore(item, 'reactivate')}>
                          重新激活
                        </button>
                      </>
                    ) : null}
                  </div>
                </article>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
}
