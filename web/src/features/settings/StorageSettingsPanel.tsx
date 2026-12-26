import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Download, RotateCcw, Upload } from 'lucide-react';
import { portabilityApi } from '../../shared/api/endpoints';
import type { ImportDryRunReport, RollbackPreflightReport, SpaceSummary } from '../../shared/api/types';
import { Button } from '../../shared/ui/Button';
import { SegmentedTabs } from '../../shared/ui/Tabs';
import { useToastStore } from '../../shared/ui/Toast';
import { StorageEndpointsPanel } from '../sync/StorageEndpointsPanel';
import { SyncPoliciesPanel } from '../sync/SyncPoliciesPanel';
import { formatBytes } from '../sync/syncPortabilityUtils';
import type { StorageSubTab } from './types';

function normalizeSubTab(raw: string | undefined): StorageSubTab {
  if (raw === 'endpoints') return 'endpoints';
  if (raw === 'portability') return 'portability';
  return 'policies';
}

export function StorageSettingsPanel({
  spaces,
  activeSpaceId,
  initialSubTab = 'policies',
}: {
  spaces: SpaceSummary[];
  activeSpaceId: string | null;
  initialSubTab?: StorageSubTab;
}) {
  const [subTab, setSubTab] = useState<StorageSubTab>(() => normalizeSubTab(initialSubTab));

  return (
    <div className="wb-settings-sections">
      <div className="wb-settings-toolbar">
        <SegmentedTabs
          ariaLabel="存储与备份选项卡"
          value={subTab}
          onValueChange={setSubTab}
          items={[
            { value: 'policies', label: '备份与同步策略' },
            { value: 'endpoints', label: '存储目标' },
            { value: 'portability', label: '导入与导出' },
          ]}
        />
      </div>

      {subTab === 'policies' ? (
        <SyncPoliciesPanel spaces={spaces} onGoToEndpoints={() => setSubTab('endpoints')} />
      ) : subTab === 'endpoints' ? (
        <StorageEndpointsPanel />
      ) : (
        <PortabilitySubPanel activeSpaceId={activeSpaceId} />
      )}
    </div>
  );
}

function PortabilitySubPanel({ activeSpaceId }: { activeSpaceId: string | null }) {
  const queryClient = useQueryClient();
  const pushToast = useToastStore((s) => s.push);

  const [busy, setBusy] = useState(false);
  const [dryRunReport, setDryRunReport] = useState<ImportDryRunReport | null>(null);
  const [preflight, setPreflight] = useState<RollbackPreflightReport | null>(null);

  const exportsQuery = useQuery({
    queryKey: ['export-jobs'],
    queryFn: () => portabilityApi.listExports(),
  });
  const batchesQuery = useQuery({
    queryKey: ['import-batches'],
    queryFn: () => portabilityApi.listBatches(),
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
    <div className="wb-settings-sections">
      <section className="wb-settings-section">
        <h3 className="wb-settings-section-title">一键导出（Bundle v1.0）</h3>
        <div className="wb-settings-card" style={{ gap: '10px' }}>
          <div style={{ display: 'flex', gap: '8px', flexWrap: 'wrap' }}>
            <Button variant="primary" size="sm" disabled={busy} onClick={() => void handleExport('all_spaces')}>
              <Download size={12} /> 导出全部空间 (.zip)
            </Button>
            <Button size="sm" disabled={busy || !activeSpaceId} onClick={() => void handleExport('single_space')}>
              <Download size={12} /> 导出当前空间 (.zip)
            </Button>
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
      </section>

      <section className="wb-settings-section">
        <h3 className="wb-settings-section-title">安全导入（Dry-Run 预检）</h3>
        <div className="wb-settings-card" style={{ gap: '10px' }}>
          <div className="wb-settings-row-hint">
            先执行 Zip Slip / Bomb / 符号链接安全扫描，新建空间默认关闭公开分享。
          </div>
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
              <strong style={{ fontSize: '13px' }}>Dry-Run 预检报告</strong>
              <div className="tnum" style={{ fontSize: '12px', color: 'var(--text-2)' }}>
                空间：{dryRunReport.space_count} · 文档：{dryRunReport.node_count} · 附件：{dryRunReport.asset_count} · 冲突：{dryRunReport.collisions.length} · 断链：{dryRunReport.broken_links.length}
              </div>
              <code className="wb-mono-chip">{dryRunReport.plan_id}</code>
              <Button variant="primary" size="sm" style={{ alignSelf: 'flex-start' }} disabled={busy} onClick={() => void handleCommit()}>
                确认提交导入
              </Button>
            </div>
          ) : null}
        </div>
      </section>

      <section className="wb-settings-section">
        <h3 className="wb-settings-section-title">导入批次与撤回</h3>
        {(batchesQuery.data?.items ?? []).length === 0 ? (
          <div className="wb-empty-state">暂无导入批次记录</div>
        ) : (
          <div className="wb-lc-list">
            {(batchesQuery.data?.items ?? []).map((b) => (
              <article key={b.id} className="wb-settings-card" style={{ gap: '8px' }}>
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '8px' }}>
                  <span className="wb-mono-chip">{b.id}</span>
                  <span className={`wb-badge ${b.status === 'committed' ? 'is-ok' : b.status === 'rolled_back' ? '' : 'is-warn'}`}>{b.status}</span>
                </div>
                <div className="tnum" style={{ fontSize: '11.5px', color: 'var(--text-3-aa)' }}>
                  {new Date(b.started_at).toLocaleString()} · 策略 {b.conflict_policy}
                </div>
                {b.status === 'committed' ? (
                  <div style={{ display: 'flex', gap: '6px', flexWrap: 'wrap' }}>
                    <Button size="sm" disabled={busy} onClick={() => void handlePreflight(b.id)}>
                      撤回预检
                    </Button>
                    <Button variant="danger" size="sm" disabled={busy} onClick={() => void handleRollback(b.id, 'safe')}>
                      <RotateCcw size={12} /> 安全一键撤回
                    </Button>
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
                      <Button variant="danger" size="sm" style={{ alignSelf: 'flex-start' }} disabled={busy} onClick={() => void handleRollback(b.id, 'force_trash')}>
                        强制移入回收站并撤回
                      </Button>
                    ) : null}
                  </div>
                ) : null}
              </article>
            ))}
          </div>
        )}
      </section>
    </div>
  );
}
