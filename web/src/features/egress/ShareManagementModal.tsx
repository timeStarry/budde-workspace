import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Check, Copy, ExternalLink, Globe, Lock, Trash2 } from 'lucide-react';
import { egressApi } from '../../shared/api/endpoints';
import { Dialog } from '../../shared/ui/Dialog';
import { useToastStore } from '../../shared/ui/Toast';
import { formatShareStatus } from './egressUtils';

export default function ShareManagementModal({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const queryClient = useQueryClient();
  const pushToast = useToastStore((s) => s.push);
  const [statusFilter, setStatusFilter] = useState('');
  const [busy, setBusy] = useState(false);
  const [copiedId, setCopiedId] = useState<string | null>(null);

  const sharesQuery = useQuery({
    queryKey: ['shares', statusFilter],
    queryFn: () => egressApi.listShares({ status: statusFilter || undefined }),
    enabled: open,
  });
  const items = sharesQuery.data?.items ?? [];

  const refresh = async () => {
    await queryClient.invalidateQueries({ queryKey: ['shares'] });
    await queryClient.invalidateQueries({ queryKey: ['node-shares'] });
  };

  const handleCopy = async (id: string, url: string) => {
    try {
      await navigator.clipboard.writeText(url);
      setCopiedId(id);
      pushToast('已复制链接', 'ok');
      setTimeout(() => setCopiedId((c) => (c === id ? null : c)), 1500);
    } catch {
      pushToast('复制失败', 'warn');
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange} title="公开分享管理中心" className="wb-dialog-wide">
      <div className="budde-dialog-body" style={{ maxHeight: '65vh', overflowY: 'auto' }}>
        <div className="wb-mode-switch" role="group" aria-label="分享状态筛选">
          {([
            ['', '全部'],
            ['active', '已启用'],
            ['suspended_by_policy', '策略暂停'],
            ['revoked', '已撤销'],
          ] as const).map(([val, lbl]) => (
            <button key={val || 'all'} type="button" className={`wb-mode-btn ${statusFilter === val ? 'is-active' : ''}`} onClick={() => setStatusFilter(val)}>
              {lbl}
            </button>
          ))}
        </div>

        {sharesQuery.isLoading ? (
          <div className="wb-empty-state">加载中…</div>
        ) : items.length === 0 ? (
          <div className="wb-empty-state">暂无匹配的分享记录</div>
        ) : (
          <div className="wb-lc-list">
            {items.map((sh) => {
              const st = formatShareStatus(sh.status);
              return (
                <article key={sh.id} className="wb-card">
                  <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '8px', flexWrap: 'wrap' }}>
                    <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', fontWeight: 600, fontSize: '13px' }}>
                      <Globe size={13} />
                      {sh.node_title || sh.node_id}
                      {sh.space_name ? <span className="wb-mono-chip">{sh.space_name}</span> : null}
                    </span>
                    <span className={`wb-badge ${st.tone === 'ok' ? 'is-ok' : st.tone === 'warn' ? 'is-warn' : st.tone === 'danger' ? 'is-danger' : ''}`}>
                      {st.label}
                    </span>
                  </div>
                  <div style={{ display: 'flex', alignItems: 'center', gap: '8px', flexWrap: 'wrap', fontSize: '12px', color: 'var(--text-3-aa)' }} className="tnum">
                    <code className="wb-mono-chip">{sh.share_url}</code>
                    {sh.has_password ? <span className="wb-badge"><Lock size={10} /> 口令</span> : null}
                    <span>浏览 {sh.view_count} 次</span>
                  </div>
                  <div style={{ display: 'flex', gap: '6px', flexWrap: 'wrap' }}>
                    <button type="button" className="budde-btn is-compact" onClick={() => void handleCopy(sh.id, sh.share_url)}>
                      {copiedId === sh.id ? <Check size={12} /> : <Copy size={12} />} 复制
                    </button>
                    {sh.status === 'active' ? (
                      <a className="budde-btn is-compact" href={sh.share_url} target="_blank" rel="noreferrer">
                        <ExternalLink size={12} /> 打开
                      </a>
                    ) : null}
                    {sh.status === 'suspended_by_policy' ? (
                      <button
                        type="button"
                        className="budde-btn is-primary is-compact"
                        disabled={busy}
                        onClick={async () => {
                          setBusy(true);
                          try {
                            await egressApi.restoreShare(sh.id);
                            await refresh();
                            pushToast('分享已恢复', 'ok');
                          } catch (err) {
                            pushToast(err instanceof Error ? err.message : '恢复失败', 'danger');
                          } finally {
                            setBusy(false);
                          }
                        }}
                      >
                        恢复
                      </button>
                    ) : null}
                    {sh.status !== 'revoked' ? (
                      <button
                        type="button"
                        className="budde-btn is-danger is-compact"
                        disabled={busy}
                        onClick={async () => {
                          setBusy(true);
                          try {
                            await egressApi.revokeShare(sh.id);
                            await refresh();
                            pushToast('分享已撤销（410 Gone）', 'ok');
                          } catch (err) {
                            pushToast(err instanceof Error ? err.message : '撤销失败', 'danger');
                          } finally {
                            setBusy(false);
                          }
                        }}
                      >
                        <Trash2 size={12} /> 撤销
                      </button>
                    ) : null}
                  </div>
                </article>
              );
            })}
          </div>
        )}
      </div>
      <div className="budde-dialog-footer">
        <button type="button" className="budde-btn" onClick={() => onOpenChange(false)}>关闭</button>
      </div>
    </Dialog>
  );
}
