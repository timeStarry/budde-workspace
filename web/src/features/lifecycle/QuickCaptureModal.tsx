import { type FormEvent, useEffect, useMemo, useState } from 'react';
import { lifecycleApi } from '../../shared/api/endpoints';
import type { EntryPresentation, ItemTypeDTO, NodeDetail, NodeLifecycleDTO } from '../../shared/api/types';
import { Dialog } from '../../shared/ui/Dialog';
import { ColorDot, Dropdown, Switch } from '../../shared/ui/Primitives';
import { useToastStore } from '../../shared/ui/Toast';

export function QuickCaptureModal({
  open,
  spaceId,
  itemTypes,
  onClose,
  onCaptured,
}: {
  open: boolean;
  spaceId: string;
  itemTypes: ItemTypeDTO[];
  onClose: () => void;
  onCaptured: (node: NodeDetail, lc: NodeLifecycleDTO, openNow: boolean) => void;
}) {
  const pushToast = useToastStore((s) => s.push);
  const defaultType = useMemo(() => itemTypes.find((t) => t.is_default) ?? itemTypes[0] ?? null, [itemTypes]);

  const [title, setTitle] = useState('');
  const [body, setBody] = useState('');
  const [target, setTarget] = useState<'pool' | 'active'>('pool');
  const [typeId, setTypeId] = useState<string>(defaultType?.id ?? '');
  const [stageId, setStageId] = useState<string>('');
  const [presentation, setPresentation] = useState<EntryPresentation>('card');
  const [openNow, setOpenNow] = useState(false);
  const [busy, setBusy] = useState(false);

  const selectedType = useMemo(() => itemTypes.find((t) => t.id === typeId) ?? defaultType, [itemTypes, typeId, defaultType]);
  const sortedStages = useMemo(
    () => (selectedType ? [...selectedType.stages].sort((a, b) => a.sort_order - b.sort_order) : []),
    [selectedType]
  );

  useEffect(() => {
    if (!open) return;
    setTitle('');
    setBody('');
    setTarget('pool');
    const nextType = itemTypes.find((t) => t.is_default) ?? itemTypes[0] ?? null;
    setTypeId(nextType?.id ?? '');
    const initSt = nextType?.stages.find((s) => s.is_initial) ?? nextType?.stages[0] ?? null;
    setStageId(initSt?.id ?? '');
    setPresentation('card');
    setOpenNow(false);
  }, [open, itemTypes]);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (!title.trim() || busy) return;
    setBusy(true);
    try {
      const res = await lifecycleApi.capture(spaceId, {
        title: title.trim(),
        body: body.trim(),
        target,
        item_type_id: selectedType?.id ?? null,
        stage_id: target === 'active' ? (stageId || sortedStages[0]?.id || null) : null,
        entry_presentation: presentation,
      });
      pushToast(target === 'pool' ? '已捕获至想法池' : '已创建并激活', 'ok');
      onCaptured(res.node, res.lifecycle, openNow);
      onClose();
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '快速捕获失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={(v) => !v && onClose()} title="快速捕获（⌥⇧N）">
      <form onSubmit={handleSubmit}>
        <div className="budde-dialog-body">
          <div className="wb-mode-switch" role="group" aria-label="捕获目标">
            <button type="button" className={`wb-mode-btn ${target === 'pool' ? 'is-active' : ''}`} onClick={() => setTarget('pool')}>
              加入想法池
            </button>
            <button type="button" className={`wb-mode-btn ${target === 'active' ? 'is-active' : ''}`} onClick={() => setTarget('active')}>
              直接激活
            </button>
          </div>

          <label className="auth-field">
            <span className="auth-label">标题</span>
            <input
              className="budde-input"
              required
              autoFocus
              placeholder="一句话记录灵感或任务…"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
            />
          </label>

          <label className="auth-field">
            <span className="auth-label">内容（可选 Markdown）</span>
            <textarea
              className="budde-input budde-textarea wb-textarea"
              rows={4}
              placeholder="补充背景、链接或关键点…"
              value={body}
              onChange={(e) => setBody(e.target.value)}
            />
          </label>

          <div className="wb-lc-form-row">
            <div className="auth-field" style={{ flex: 1 }}>
              <span className="auth-label">条目类型</span>
              <Dropdown
                ariaLabel="选择条目类型"
                trigger={
                  <span className="budde-btn is-compact" style={{ width: '100%', justifyContent: 'space-between' }}>
                    <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px' }}>
                      <ColorDot token={selectedType?.color_token ?? 'slate'} size={7} />
                      {selectedType?.name ?? '未选择'}
                    </span>
                    <span>▾</span>
                  </span>
                }
                options={itemTypes.map((t) => ({ value: t.id, label: t.name, colorToken: t.color_token }))}
                onSelect={(val) => {
                  setTypeId(val);
                  const found = itemTypes.find((t) => t.id === val);
                  const init = found?.stages.find((s) => s.is_initial) ?? found?.stages[0];
                  setStageId(init?.id ?? '');
                }}
              />
            </div>

            {target === 'active' && sortedStages.length > 0 ? (
              <div className="auth-field" style={{ flex: 1 }}>
                <span className="auth-label">初始阶段</span>
                <Dropdown
                  ariaLabel="选择初始阶段"
                  trigger={
                    <span className="budde-btn is-compact" style={{ width: '100%', justifyContent: 'space-between' }}>
                      <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px' }}>
                        <ColorDot token={sortedStages.find((s) => s.id === stageId)?.color_token ?? 'slate'} size={7} />
                        {sortedStages.find((s) => s.id === stageId)?.name ?? '默认'}
                      </span>
                      <span>▾</span>
                    </span>
                  }
                  options={sortedStages.map((s) => ({ value: s.id, label: s.name, colorToken: s.color_token }))}
                  onSelect={setStageId}
                />
              </div>
            ) : null}
          </div>

          <div className="wb-lc-form-row" style={{ alignItems: 'center', justifyContent: 'space-between' }}>
            <div className="wb-mode-switch" role="group" aria-label="呈现形式">
              <button type="button" className={`wb-mode-btn ${presentation === 'card' ? 'is-active' : ''}`} onClick={() => setPresentation('card')}>
                轻量卡片
              </button>
              <button type="button" className={`wb-mode-btn ${presentation === 'expanded' ? 'is-active' : ''}`} onClick={() => setPresentation('expanded')}>
                展开文档
              </button>
            </div>
            <label style={{ display: 'inline-flex', alignItems: 'center', gap: '8px', fontSize: '12px', color: 'var(--text-2)' }}>
              <span>创建后立即打开</span>
              <Switch checked={openNow} onChange={setOpenNow} label="创建后立即打开" />
            </label>
          </div>
        </div>
        <div className="budde-dialog-footer">
          <button type="button" className="budde-btn" onClick={onClose}>取消</button>
          <button type="submit" className="budde-btn is-primary" disabled={busy || !title.trim()}>
            {busy ? '保存中…' : '捕获'}
          </button>
        </div>
      </form>
    </Dialog>
  );
}
