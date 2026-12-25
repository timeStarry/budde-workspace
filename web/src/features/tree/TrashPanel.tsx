import { RotateCcw, Trash2 } from 'lucide-react';
import { useState } from 'react';
import type { TrashItem } from '../../shared/api/types';
import { Dialog } from '../../shared/ui/Dialog';

export function TrashPanel({
  items,
  onRestore,
  onPurge,
}: {
  items: TrashItem[];
  onRestore: (nodeId: string) => void;
  onPurge: (nodeId: string) => void;
}) {
  const [confirmItem, setConfirmItem] = useState<TrashItem | null>(null);

  return (
    <div className="wb-tree-scroll" style={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
      <div style={{ fontSize: '12px', fontWeight: 600, color: 'var(--text-2)', padding: '2px 4px' }}>
        回收站（{items.length}）
      </div>
      {items.length === 0 ? (
        <div style={{ fontSize: '12px', color: 'var(--text-3-aa)', textAlign: 'center', padding: '16px 4px' }}>
          回收站为空
        </div>
      ) : (
        items.map((item) => (
          <div key={item.id} className="wb-card">
            <div style={{ fontSize: '13px', fontWeight: 500, color: 'var(--text-1)' }}>{item.title}</div>
            <div style={{ fontSize: '11.5px', color: 'var(--text-3-aa)' }}>
              {item.node_kind === 'html_artifact' ? 'HTML 产物' : 'Markdown'} · {item.descendant_count} 篇子文档
            </div>
            <div style={{ display: 'flex', gap: '6px', marginTop: '4px' }}>
              <button type="button" className="budde-btn is-compact" onClick={() => onRestore(item.id)}>
                <RotateCcw size={12} /> 恢复
              </button>
              <button type="button" className="budde-btn is-danger is-compact" onClick={() => setConfirmItem(item)}>
                <Trash2 size={12} /> 彻底删除
              </button>
            </div>
          </div>
        ))
      )}

      <Dialog open={confirmItem !== null} onOpenChange={(v) => !v && setConfirmItem(null)} title="永久删除确认">
        <div className="budde-dialog-body">
          <p style={{ margin: 0, fontSize: '13px', color: 'var(--text-2)' }}>
            即将永久删除「<strong>{confirmItem?.title}</strong>」及其 {confirmItem?.descendant_count ?? 0} 篇子文档与所有历史修订，此操作不可恢复。
          </p>
        </div>
        <div className="budde-dialog-footer">
          <button type="button" className="budde-btn" autoFocus onClick={() => setConfirmItem(null)}>取消</button>
          <button
            type="button"
            className="budde-btn is-danger"
            onClick={() => {
              if (confirmItem) onPurge(confirmItem.id);
              setConfirmItem(null);
            }}
          >
            永久删除
          </button>
        </div>
      </Dialog>
    </div>
  );
}
