import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Plus, Shapes } from 'lucide-react';
import { canvasApi, nodesApi } from '../../../shared/api/endpoints';
import { Button } from '../../../shared/ui/Button';
import { Dialog } from '../../../shared/ui/Dialog';
import { Input } from '../../../shared/ui/Field';
import { useToastStore } from '../../../shared/ui/Toast';

export default function InsertCanvasEmbedDialog({
  open,
  onOpenChange,
  spaceId,
  onInsert,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  spaceId: string;
  onInsert: (canvasNodeId: string) => void;
}) {
  const pushToast = useToastStore((s) => s.push);
  const queryClient = useQueryClient();
  const [title, setTitle] = useState('架构画板');
  const [busy, setBusy] = useState(false);

  const treeQuery = useQuery({
    queryKey: ['tree', spaceId],
    queryFn: () => nodesApi.tree(spaceId),
    enabled: open && Boolean(spaceId),
  });
  const canvases = (treeQuery.data?.items ?? []).filter((n) => n.doc_type === 'canvas');

  const handleCreate = async () => {
    setBusy(true);
    try {
      const created = await canvasApi.create(spaceId, { title: title.trim() || '未命名画板' });
      await queryClient.invalidateQueries({ queryKey: ['tree', spaceId] });
      onInsert(created.node_id);
      onOpenChange(false);
      pushToast('已创建并嵌入画板', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '创建画板失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange} title="插入画板图表">
      <div className="budde-dialog-body" style={{ gap: '10px' }}>
        <div style={{ fontSize: '12.5px', color: 'var(--text-2)' }}>
          选择当前空间已有的画板，或新建空白画板并嵌入当前文档。
        </div>
        <div style={{ display: 'flex', gap: '8px', alignItems: 'center' }}>
          <Input
            inputSize="sm"
            placeholder="新画板标题"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
          />
          <Button variant="primary" size="sm" disabled={busy} onClick={() => void handleCreate()}>
            <Plus size={12} /> {busy ? '创建中…' : '新建并嵌入'}
          </Button>
        </div>

        {canvases.length > 0 ? (
          <div style={{ display: 'flex', flexDirection: 'column', gap: '6px', marginTop: '4px' }}>
            <div style={{ fontSize: '11.5px', color: 'var(--text-3-aa)' }}>已有画板</div>
            {canvases.map((item) => (
              <button
                key={item.id}
                type="button"
                className="wb-card"
                style={{ flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', cursor: 'pointer', textAlign: 'left' }}
                onClick={() => {
                  onInsert(item.id);
                  onOpenChange(false);
                }}
              >
                <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', fontSize: '13px', fontWeight: 500 }}>
                  <Shapes size={14} style={{ color: 'var(--accent-text)' }} />
                  {item.title}
                </span>
                <code className="wb-mono-chip">{item.id.slice(-6)}</code>
              </button>
            ))}
          </div>
        ) : null}
      </div>
      <div className="budde-dialog-footer">
        <Button onClick={() => onOpenChange(false)}>取消</Button>
      </div>
    </Dialog>
  );
}
