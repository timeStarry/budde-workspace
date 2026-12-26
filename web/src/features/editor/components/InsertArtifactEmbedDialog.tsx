import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { FileCode2, Upload } from 'lucide-react';
import { artifactsApi, nodesApi } from '../../../shared/api/endpoints';
import { Button } from '../../../shared/ui/Button';
import { Dialog } from '../../../shared/ui/Dialog';
import { useToastStore } from '../../../shared/ui/Toast';

export default function InsertArtifactEmbedDialog({
  open,
  onOpenChange,
  spaceId,
  onInsert,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  spaceId: string;
  onInsert: (artifactNodeId: string) => void;
}) {
  const pushToast = useToastStore((s) => s.push);
  const queryClient = useQueryClient();
  const [busy, setBusy] = useState(false);

  const treeQuery = useQuery({
    queryKey: ['tree', spaceId],
    queryFn: () => nodesApi.tree(spaceId),
    enabled: open && Boolean(spaceId),
  });
  const artifacts = (treeQuery.data?.items ?? []).filter((n) => n.node_kind === 'html_artifact');

  const handleUploadNew = async (file: File | null) => {
    if (!file) return;
    setBusy(true);
    try {
      const title = file.name.replace(/\.(html|htm|zip)$/i, '') || '交互页';
      const created = await artifactsApi.upload(spaceId, file, { title });
      await queryClient.invalidateQueries({ queryKey: ['tree', spaceId] });
      onInsert(created.node_id);
      onOpenChange(false);
      pushToast('已创建并嵌入交互式 HTML 沙箱', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '上传失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange} title="插入交互式 HTML 沙箱块">
      <div className="budde-dialog-body">
        <div style={{ fontSize: '12.5px', color: 'var(--text-2)' }}>
          选择当前空间已有的交互页，或直接上传 `.html` / `.zip` 文件创建并嵌入正文。
        </div>

        <label className="budde-btn is-primary is-compact" style={{ alignSelf: 'flex-start', cursor: 'pointer' }}>
          <Upload size={12} /> {busy ? '上传中…' : '上传并嵌入新 HTML'}
          <input
            type="file"
            accept=".html,.htm,.zip"
            className="wb-sr-only"
            disabled={busy}
            onChange={(e) => {
              const f = e.target.files?.[0] ?? null;
              e.target.value = '';
              void handleUploadNew(f);
            }}
          />
        </label>

        {artifacts.length > 0 ? (
          <div style={{ display: 'flex', flexDirection: 'column', gap: '6px', marginTop: '4px' }}>
            <div style={{ fontSize: '11.5px', color: 'var(--text-3-aa)' }}>当前空间已有交互页</div>
            {artifacts.map((item) => (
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
                  <FileCode2 size={14} style={{ color: 'var(--accent-text)' }} />
                  {item.title}
                </span>
                <code className="wb-mono-chip">{item.id.slice(-6)}</code>
              </button>
            ))}
          </div>
        ) : (
          <div style={{ fontSize: '12px', color: 'var(--text-3-aa)', padding: '8px 0' }}>
            当前空间暂无已有交互页，可直接上传创建。
          </div>
        )}
      </div>
      <div className="budde-dialog-footer">
        <Button onClick={() => onOpenChange(false)}>取消</Button>
      </div>
    </Dialog>
  );
}
