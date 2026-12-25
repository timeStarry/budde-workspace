import { useEffect, useState } from 'react';
import { Dialog } from '../../../shared/ui/Dialog';

export interface ConflictState {
  nodeId: string;
  baseRevision: number;
  latestRevision: number;
  latestContent: string;
  localContent: string;
  latestAuthor?: string;
}

export function ConflictMergeDialog({
  conflict,
  onClose,
  onKeepLocal,
  onLoadLatest,
  onApplyMerged,
}: {
  conflict: ConflictState | null;
  onClose: () => void;
  onKeepLocal: () => void;
  onLoadLatest: () => void;
  onApplyMerged: (merged: string) => void;
}) {
  const [merged, setMerged] = useState(conflict?.localContent ?? '');

  useEffect(() => {
    if (conflict) {
      setMerged(conflict.localContent);
    } else {
      setMerged('');
    }
    // Reset cleanly per distinct conflict instance.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [conflict?.nodeId, conflict?.latestRevision, conflict !== null]);

  return (
    <Dialog open={conflict !== null} onOpenChange={(v) => !v && onClose()} title="版本冲突对比与合并">
      <div className="budde-dialog-body">
        <p style={{ margin: 0, fontSize: '12.5px', color: 'var(--text-2)' }}>
          当前编辑基于 <strong>r{conflict?.baseRevision}</strong>，远端已更新至{' '}
          <strong>r{conflict?.latestRevision}</strong>（{conflict?.latestAuthor || '其他终端'}）。
          请选择合并策略：
        </p>
        <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '10px' }}>
          <div style={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
            <span className="auth-label">远端最新（r{conflict?.latestRevision}，只读）</span>
            <pre className="wb-diff-pre" style={{ maxHeight: '240px', overflowY: 'auto', whiteSpace: 'pre-wrap' }}>
              {conflict?.latestContent}
            </pre>
          </div>
          <div style={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
            <span className="auth-label">合并后结果（可编辑）</span>
            <textarea
              className="budde-input"
              style={{ height: '240px', padding: '8px', fontFamily: 'var(--font-mono)', fontSize: '12px', resize: 'vertical' }}
              value={merged}
              onChange={(e) => setMerged(e.target.value)}
            />
          </div>
        </div>
      </div>
      <div className="budde-dialog-footer">
        <button type="button" className="budde-btn" onClick={onLoadLatest}>加载远端最新</button>
        <button type="button" className="budde-btn" onClick={onKeepLocal}>保留本地覆盖（远端保留在历史）</button>
        <button
          type="button"
          className="budde-btn is-primary"
          onClick={() => onApplyMerged(merged)}
        >
          应用合并并保存
        </button>
      </div>
    </Dialog>
  );
}
