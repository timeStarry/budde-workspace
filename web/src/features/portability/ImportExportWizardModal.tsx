import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Download, RotateCcw, Upload } from 'lucide-react';
import { portabilityApi } from '../../shared/api/endpoints';
import type { ImportDryRunReport, RollbackPreflightReport } from '../../shared/api/types';
import { Dialog } from '../../shared/ui/Dialog';
import { useToastStore } from '../../shared/ui/Toast';
import { formatBytes } from '../sync/syncPortabilityUtils';

export default function ImportExportWizardModal({
  open,
  onOpenChange,
  activeSpaceId,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  activeSpaceId: string | null;
}) {
  const queryClient = useQueryClient();
  const pushToast = useToastStore((s) => s.push);

  const [tab, setTab] = useState<'export' | 'import' | 'batches'>('export');
  const [busy, setBusy] = useState(false);
  const [dryRunReport, setDryRunReport] = useState<ImportDryRunReport | null>(null);
  const [preflight, setPreflight] = useState<RollbackPreflightReport | null>(null);

  const exportsQuery = useQuery({
    queryKey: ['export-jobs'],
    queryFn: () => portabilityApi.listExports(),
    enabled: open && tab === 'export',
  });
  const batchesQuery = useQuery({
    queryKey: ['import-batches'],
    queryFn: () => portabilityApi.listBatches(),
    enabled: open && tab === 'batches',
  });

  const handleExport = async (scopeMode: 'all_spaces' | 'single_space') => {
    setBusy(true);
    try {
      await portabilityApi.createExport(scopeMode, scopeMode === 'single_space' ? activeSpaceId : null);
      await queryClient.invalidateQueries({ queryKey: ['export-jobs'] });
      pushToast('便携包导出完成，可立即下载', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '导出失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleFileChange = async (file: File | null) => {
    if (!file) return;
    setBusy(true);
    try {
      const rep = await portabilityApi.dryRunZip(file, 'portable_bundle', null);
      setDryRunReport(rep);
      pushToast(`Dry-Run 预检完成：${rep.node_count} 篇文档`, 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : 'Dry-Run 校验失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleCommit = async () => {
    if (!dryRunReport) return;
    setBusy(true);
    try {
      await portabilityApi.commitImport({
        plan_id: dryRunReport.plan_id,
        conflict_policy: 'rename_suffix',
      });
      setDryRunReport(null);
      setTab('batches');
      await queryClient.invalidateQueries({ queryKey: ['import-batches'] });
      await queryClient.invalidateQueries({ queryKey: ['spaces'] });
      await queryClient.invalidateQueries({ queryKey: ['tree'] });
      await queryClient.invalidateQueries({ queryKey: ['node'] });
      await queryClient.invalidateQueries({ queryKey: ['sync-health'] });
      await queryClient.invalidateQueries({ queryKey: ['lifecycle-items'] });
      pushToast('导入批次提交完成', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '导入提交失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handlePreflight = async (batchId: string) => {
    setBusy(true);
    try {
      const pf = await portabilityApi.rollbackPreflight(batchId);
      setPreflight(pf);
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '撤回预检失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleRollback = async (batchId: string, mode: 'safe' | 'force_trash') => {
    setBusy(true);
    try {
      await portabilityApi.rollback(batchId, mode);
      setPreflight(null);
      await queryClient.invalidateQueries({ queryKey: ['import-batches'] });
      await queryClient.invalidateQueries({ queryKey: ['spaces'] });
      await queryClient.invalidateQueries({ queryKey: ['tree'] });
      await queryClient.invalidateQueries({ queryKey: ['node'] });
      await queryClient.invalidateQueries({ queryKey: ['sync-health'] });
      await queryClient.invalidateQueries({ queryKey: ['lifecycle-items'] });
      pushToast('批次已回滚', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '回滚冲突，请检查预检结果', 'danger');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange} title="可移植导入 / 导出向导（Bundle v1.0）" className="wb-dialog-wide">
      <div className="budde-dialog-body" style={{ maxHeight: '65vh', overflowY: 'auto' }}>
        <div className="wb-mode-switch" role="group" aria-label="导入导出选项卡">
          <button type="button" className={`wb-mode-btn ${tab === 'export' ? 'is-active' : ''}`} onClick={() => setTab('export')}>
            一键导出
          </button>
          <button type="button" className={`wb-mode-btn ${tab === 'import' ? 'is-active' : ''}`} onClick={() => setTab('import')}>
            Dry-Run 导入
          </button>
          <button type="button" className={`wb-mode-btn ${tab === 'batches' ? 'is-active' : ''}`} onClick={() => setTab('batches')}>
            批次与撤回
          </button>
        </div>

        {tab === 'export' ? (
          <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
            <div style={{ display: 'flex', gap: '8px', flexWrap: 'wrap' }}>
              <button type="button" className="budde-btn is-primary is-compact" disabled={busy} onClick={() => void handleExport('all_spaces')}>
                <Download size={12} /> 导出全部空间 (.zip)
              </button>
              <button type="button" className="budde-btn is-compact" disabled={busy || !activeSpaceId} onClick={() => void handleExport('single_space')}>
                <Download size={12} /> 导出当前空间 (.zip)
              </button>
            </div>
            {(exportsQuery.data?.items ?? []).map((j) => (
              <div key={j.id} className="wb-card tnum" style={{ fontSize: '12px' }}>
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '8px' }}>
                  <span>
                    <span className={`wb-badge ${j.status === 'ready' ? 'is-ok' : 'is-warn'}`}>{j.status}</span>{' '}
                    {j.scope_mode} · {formatBytes(j.total_bytes)}
                  </span>
                  {j.status === 'ready' ? (
                    <a className="budde-btn is-compact" href={portabilityApi.downloadUrl(j.id)}>
                      <Download size={12} /> 下载
                    </a>
                  ) : null}
                </div>
                {j.zip_sha256 ? <code className="wb-mono-chip">sha256: {j.zip_sha256.slice(0, 20)}…</code> : null}
              </div>
            ))}
          </div>
        ) : null}

        {tab === 'import' ? (
          <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
            <p style={{ margin: 0, fontSize: '12px', color: 'var(--text-3-aa)' }}>
              所有导入强制先执行 Dry-Run 安全扫描（Zip Slip / Bomb / 符号链接校验），且新建空间默认关闭公开分享。
            </p>
            <label className="budde-btn is-compact" style={{ alignSelf: 'flex-start', cursor: 'pointer' }}>
              <Upload size={12} /> 选择 .zip 文件执行 Dry-Run
              <input
                type="file"
                accept=".zip"
                className="wb-sr-only"
                onChange={(e) => {
                  const file = e.target.files?.[0] ?? null;
                  e.target.value = '';
                  void handleFileChange(file);
                }}
              />
            </label>

            {dryRunReport ? (
              <div className="wb-card">
                <strong style={{ fontSize: '13px' }}>Dry-Run 预检报告（plan_id）</strong>
                <div className="tnum" style={{ fontSize: '12px', color: 'var(--text-2)' }}>
                  空间：{dryRunReport.space_count} · 文档：{dryRunReport.node_count} · 附件：{dryRunReport.asset_count} · 冲突：{dryRunReport.collisions.length} · 断链：{dryRunReport.broken_links.length}
                </div>
                <code className="wb-mono-chip">{dryRunReport.plan_id}</code>
                <button type="button" className="budde-btn is-primary is-compact" style={{ alignSelf: 'flex-start' }} disabled={busy} onClick={() => void handleCommit()}>
                  确认提交导入
                </button>
              </div>
            ) : null}
          </div>
        ) : null}

        {tab === 'batches' ? (
          <div className="wb-lc-list">
            {(batchesQuery.data?.items ?? []).length === 0 ? (
              <div className="wb-empty-state">暂无导入批次记录</div>
            ) : (
              (batchesQuery.data?.items ?? []).map((b) => (
                <article key={b.id} className="wb-card">
                  <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '8px' }}>
                    <span className="wb-mono-chip">{b.id}</span>
                    <span className={`wb-badge ${b.status === 'committed' ? 'is-ok' : b.status === 'rolled_back' ? '' : 'is-warn'}`}>{b.status}</span>
                  </div>
                  <div className="tnum" style={{ fontSize: '11.5px', color: 'var(--text-3-aa)' }}>
                    {new Date(b.started_at).toLocaleString()} · 策略 {b.conflict_policy}
                  </div>
                  {b.status === 'committed' ? (
                    <div style={{ display: 'flex', gap: '6px', flexWrap: 'wrap' }}>
                      <button type="button" className="budde-btn is-compact" disabled={busy} onClick={() => void handlePreflight(b.id)}>
                        撤回预检
                      </button>
                      <button type="button" className="budde-btn is-danger is-compact" disabled={busy} onClick={() => void handleRollback(b.id, 'safe')}>
                        <RotateCcw size={12} /> 安全一键撤回
                      </button>
                    </div>
                  ) : null}
                  {preflight && preflight.batch_id === b.id ? (
                    <div className="wb-card" style={{ padding: '8px 10px' }}>
                      <div style={{ fontSize: '12px', color: preflight.safe_ok ? 'var(--ok-text)' : 'var(--warn-text)' }}>
                        {preflight.safe_ok ? '无依赖冲突，可安全撤回' : `检测到 ${preflight.conflicts.length} 项后续修改冲突`}
                      </div>
                      {preflight.conflicts.map((c, idx) => (
                        <div key={idx} style={{ fontSize: '11.5px', color: 'var(--text-2)' }}>• {c.message}</div>
                      ))}
                      {!preflight.safe_ok ? (
                        <button type="button" className="budde-btn is-danger is-compact" style={{ alignSelf: 'flex-start' }} disabled={busy} onClick={() => void handleRollback(b.id, 'force_trash')}>
                          强制移入回收站并撤回
                        </button>
                      ) : null}
                    </div>
                  ) : null}
                </article>
              ))
            )}
          </div>
        ) : null}
      </div>
      <div className="budde-dialog-footer">
        <button type="button" className="budde-btn" onClick={() => onOpenChange(false)}>关闭</button>
      </div>
    </Dialog>
  );
}
