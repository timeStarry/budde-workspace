import { useEffect, useState } from 'react';
import { nodesApi } from '../../shared/api/endpoints';
import type { MoveNodePreflightResponse, SpaceSummary, TreeNodeSummary } from '../../shared/api/types';
import { Dialog } from '../../shared/ui/Dialog';
import { ColorDot } from '../../shared/ui/Primitives';

export function CrossSpaceMoveModal({
  open,
  node,
  spaces,
  onClose,
  onMoved,
}: {
  open: boolean;
  node: TreeNodeSummary | null;
  spaces: SpaceSummary[];
  onClose: () => void;
  onMoved: (targetSpaceId: string) => void;
}) {
  const candidates = spaces.filter((s) => s.status === 'active' && s.id !== node?.space_id);
  const [targetSpaceId, setTargetSpaceId] = useState(candidates[0]?.id ?? '');
  const [preflight, setPreflight] = useState<MoveNodePreflightResponse | null>(null);
  const [confirmed, setConfirmed] = useState(false);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (open && node) {
      const nextId = candidates[0]?.id ?? '';
      setTargetSpaceId(nextId);
      setConfirmed(false);
      setError('');
      setPreflight(null);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, node?.id]);

  useEffect(() => {
    if (!open || !node || !targetSpaceId) return;
    let active = true;
    nodesApi
      .movePreflight(node.id, targetSpaceId, null)
      .then((res) => {
        if (active) setPreflight(res);
      })
      .catch((err: Error) => {
        if (active) setError(err.message);
      });
    return () => {
      active = false;
    };
  }, [open, node, targetSpaceId]);

  const hasDowngrade = (preflight?.egress_downgrade_fields.length ?? 0) > 0;

  const submit = async () => {
    if (!node || !targetSpaceId) return;
    setBusy(true);
    setError('');
    try {
      await nodesApi.move(node.id, {
        target_space_id: targetSpaceId,
        target_parent_id: null,
        position: 'inside',
        confirm_egress_downgrade: confirmed,
      });
      onMoved(targetSpaceId);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : '迁移失败');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={(v) => !v && onClose()} title="跨空间迁移文档">
      <div className="budde-dialog-body">
        {candidates.length === 0 ? (
          <p className="auth-sub">当前没有其他可用的活跃目标空间。</p>
        ) : (
          <>
            <div className="auth-field">
              <span className="auth-label">目标空间</span>
              <div style={{ display: 'flex', flexDirection: 'column', gap: '6px' }}>
                {candidates.map((sp) => (
                  <button
                    key={sp.id}
                    type="button"
                    className={`budde-btn ${sp.id === targetSpaceId ? 'is-primary' : ''}`}
                    style={{ justifyContent: 'flex-start' }}
                    onClick={() => {
                      setTargetSpaceId(sp.id);
                      setConfirmed(false);
                    }}
                  >
                    <ColorDot token={sp.icon.color_token} size={7} />
                    {sp.name}
                  </button>
                ))}
              </div>
            </div>
            {preflight ? (
              <div className="wb-card">
                <span className="tnum" style={{ fontSize: '12px' }}>
                  活跃子树节点：<strong>{preflight.active_node_count}</strong> · 媒体对象：<strong>{preflight.media_blob_count}</strong> · HTML 产物包：<strong>{preflight.artifact_bundle_count}</strong>
                </span>
                {hasDowngrade ? (
                  <div className="auth-error">
                    目标空间放宽了以下出站安全约束：{preflight.egress_downgrade_fields.join(', ')}
                    <label style={{ display: 'flex', alignItems: 'center', gap: '8px', marginTop: '8px', cursor: 'pointer' }}>
                      <input type="checkbox" checked={confirmed} onChange={(e) => setConfirmed(e.target.checked)} />
                      我已了解风险并确认执行迁移
                    </label>
                  </div>
                ) : null}
              </div>
            ) : null}
            {error ? <div role="alert" className="auth-error">{error}</div> : null}
          </>
        )}
      </div>
      <div className="budde-dialog-footer">
        <button type="button" className="budde-btn" onClick={onClose}>取消</button>
        <button
          type="button"
          className="budde-btn is-primary"
          disabled={busy || !targetSpaceId || (hasDowngrade && !confirmed)}
          onClick={submit}
        >
          {busy ? '迁移中…' : '确认迁移'}
        </button>
      </div>
    </Dialog>
  );
}
