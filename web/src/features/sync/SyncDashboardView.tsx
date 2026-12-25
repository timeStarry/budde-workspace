import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Activity, CheckCircle2, Cloud, HardDrive, Pause, Play, Plus, RefreshCw, Shield, Trash2, XCircle } from 'lucide-react';
import { syncApi } from '../../shared/api/endpoints';
import type { ConnectionDiagnostic, SyncRunDTO } from '../../shared/api/types';
import { Dialog } from '../../shared/ui/Dialog';
import { Dropdown } from '../../shared/ui/Primitives';
import { useToastStore } from '../../shared/ui/Toast';
import { formatBytes, formatSyncTargetStatus } from './syncPortabilityUtils';

export default function SyncDashboardView({
  onOpenImportExport,
}: {
  onOpenImportExport: () => void;
}) {
  const queryClient = useQueryClient();
  const pushToast = useToastStore((s) => s.push);

  const [createOpen, setCreateOpen] = useState(false);
  const [name, setName] = useState('');
  const [driverType, setDriverType] = useState<'local_fs' | 's3_compatible'>('local_fs');
  const [mode, setMode] = useState<'readable_mirror' | 'full_snapshot'>('readable_mirror');
  const [rootPath, setRootPath] = useState('');
  const [s3Endpoint, setS3Endpoint] = useState('');
  const [s3Bucket, setS3Bucket] = useState('');
  const [s3AccessKey, setS3AccessKey] = useState('');
  const [s3SecretKey, setS3SecretKey] = useState('');
  const [ageRecipient, setAgeRecipient] = useState('');
  const [busy, setBusy] = useState(false);

  const [diagTarget, setDiagTarget] = useState<string | null>(null);
  const [diagResult, setDiagResult] = useState<ConnectionDiagnostic | null>(null);
  const [runsByTarget, setRunsByTarget] = useState<Record<string, SyncRunDTO[]>>({});
  const [deleteConfirm, setDeleteConfirm] = useState<{ id: string; name: string } | null>(null);

  const targetsQuery = useQuery({
    queryKey: ['sync-targets'],
    queryFn: () => syncApi.listTargets(),
  });
  const targets = targetsQuery.data?.items ?? [];

  const refresh = async () => {
    await queryClient.invalidateQueries({ queryKey: ['sync-targets'] });
    await queryClient.invalidateQueries({ queryKey: ['sync-health'] });
  };

  const handleCreate = async () => {
    setBusy(true);
    try {
      const driverConfig =
        driverType === 'local_fs'
          ? { root_path: rootPath.trim() }
          : {
              endpoint: s3Endpoint.trim(),
              bucket: s3Bucket.trim(),
              access_key_id: s3AccessKey.trim(),
              secret_access_key: s3SecretKey.trim(),
            };
      await syncApi.createTarget({
        name: name.trim(),
        driver_type: driverType,
        mode,
        scope_mode: 'all_spaces',
        encryption_policy:
          mode === 'full_snapshot' && ageRecipient.trim()
            ? { mode: 'age', recipients: [ageRecipient.trim()] }
            : { mode: 'none' },
        driver_config: driverConfig,
      });
      setCreateOpen(false);
      setName('');
      setRootPath('');
      setS3Endpoint('');
      setS3Bucket('');
      setS3AccessKey('');
      setS3SecretKey('');
      setAgeRecipient('');
      await refresh();
      pushToast('同步目标已创建（凭据已信封加密）', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '创建同步目标失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleTest = async (id: string) => {
    setBusy(true);
    setDiagTarget(id);
    try {
      const res = await syncApi.testTarget(id);
      setDiagResult(res);
      pushToast(res.ok ? '4 步连接诊断全部通过' : '连接诊断存在失败项', res.ok ? 'ok' : 'danger');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '诊断失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleRun = async (id: string) => {
    setBusy(true);
    try {
      const run = await syncApi.runTarget(id);
      await refresh();
      const runs = await syncApi.listRuns(id);
      setRunsByTarget((m) => ({ ...m, [id]: runs.items }));
      pushToast(
        run.status === 'succeeded'
          ? `同步完成：新增 ${run.added_count} · 更新 ${run.updated_count} · 跳过 ${run.skipped_count}`
          : `同步状态：${run.status}`,
        run.status === 'succeeded' ? 'ok' : 'warn'
      );
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '触发同步失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleLoadRuns = async (id: string) => {
    try {
      const runs = await syncApi.listRuns(id);
      setRunsByTarget((m) => ({ ...m, [id]: runs.items }));
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '加载运行记录失败', 'danger');
    }
  };

  const handleConfirmDelete = async () => {
    if (!deleteConfirm) return;
    setBusy(true);
    try {
      await syncApi.deleteTarget(deleteConfirm.id);
      setDeleteConfirm(null);
      await refresh();
      pushToast('目标配置已移除（远端文件未删除）', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '删除目标失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="wb-page-scroll">
      <div className="wb-page-inner">
        <header className="wb-page-head">
          <div>
            <h1 className="wb-page-title">
              <Cloud size={20} aria-hidden="true" />
              <span>存储同步与加密快照</span>
            </h1>
            <p className="wb-page-sub">单向可读镜像 · age 客户端公钥加密全量快照 · 可移植导入导出</p>
          </div>
          <div style={{ display: 'flex', gap: '8px', flexWrap: 'wrap' }}>
            <button type="button" className="budde-btn is-compact" onClick={onOpenImportExport}>
              导入 / 导出向导
            </button>
            <button type="button" className="budde-btn is-primary is-compact" onClick={() => setCreateOpen(true)}>
              <Plus size={13} /> 添加目标
            </button>
          </div>
        </header>

        {targetsQuery.isLoading ? (
          <div className="wb-empty-state">加载中…</div>
        ) : targetsQuery.isError ? (
          <div className="wb-empty-state" style={{ color: 'var(--danger)' }}>
            加载同步目标失败：{targetsQuery.error instanceof Error ? targetsQuery.error.message : '未知错误'}
          </div>
        ) : targets.length === 0 ? (
          <div className="wb-empty-state">尚未配置任何同步或快照目标</div>
        ) : (
          <div className="wb-lc-list">
            {targets.map((t) => {
              const st = formatSyncTargetStatus(t.status);
              const runs = runsByTarget[t.id];
              return (
                <article key={t.id} className="wb-card">
                  <div className="wb-inbox-head">
                    <span className="wb-inbox-actor">
                      {t.driver_type === 'local_fs' ? <HardDrive size={14} /> : <Cloud size={14} />}
                      <strong>{t.name}</strong>
                      <span className="wb-badge">{t.mode === 'readable_mirror' ? '可读镜像' : '全量快照'}</span>
                      {t.encryption_policy.mode === 'age' ? (
                        <span className="wb-badge is-ok"><Shield size={10} /> age 加密</span>
                      ) : null}
                      <span className={`wb-badge ${st.cls}`}>{st.label}</span>
                    </span>
                    <span className="tnum" style={{ fontSize: '11.5px', color: 'var(--text-3-aa)' }}>
                      {t.last_run_at ? `上次运行：${new Date(t.last_run_at).toLocaleString()}` : '尚未运行'}
                    </span>
                  </div>
                  <div style={{ fontSize: '12px', color: 'var(--text-3-aa)', wordBreak: 'break-all' }}>
                    {t.driver_type} · <code>{t.endpoint_summary || '已加密'}</code>
                  </div>
                  <div style={{ display: 'flex', gap: '6px', flexWrap: 'wrap' }}>
                    <button type="button" className="budde-btn is-compact" disabled={busy} onClick={() => void handleTest(t.id)}>
                      <Activity size={12} /> 4 步连接诊断
                    </button>
                    <button type="button" className="budde-btn is-primary is-compact" disabled={busy || !t.enabled} onClick={() => void handleRun(t.id)}>
                      <RefreshCw size={12} /> 立即对账同步
                    </button>
                    <button
                      type="button"
                      className="budde-btn is-compact"
                      disabled={busy}
                      onClick={async () => {
                        setBusy(true);
                        try {
                          if (t.enabled) await syncApi.pauseTarget(t.id);
                          else await syncApi.resumeTarget(t.id);
                          await refresh();
                          pushToast(t.enabled ? '已暂停同步目标' : '已恢复同步目标', 'ok');
                        } catch (err) {
                          pushToast(err instanceof Error ? err.message : '切换同步状态失败', 'danger');
                        } finally {
                          setBusy(false);
                        }
                      }}
                    >
                      {t.enabled ? <><Pause size={12} /> 暂停</> : <><Play size={12} /> 恢复</>}
                    </button>
                    <button type="button" className="budde-btn is-compact" onClick={() => void handleLoadRuns(t.id)}>
                      运行记录
                    </button>
                    <button
                      type="button"
                      className="budde-btn is-danger is-compact"
                      disabled={busy}
                      onClick={() => setDeleteConfirm({ id: t.id, name: t.name })}
                    >
                      <Trash2 size={12} /> 删除
                    </button>
                  </div>

                  {diagTarget === t.id && diagResult ? (
                    <div className="wb-card" style={{ padding: '8px 10px' }}>
                      {diagResult.steps.map((step) => (
                        <div key={step.step} className="tnum" style={{ display: 'flex', alignItems: 'center', gap: '6px', fontSize: '12px' }}>
                          {step.ok ? <CheckCircle2 size={13} style={{ color: 'var(--ok-text)' }} /> : <XCircle size={13} style={{ color: 'var(--danger)' }} />}
                          <strong>{step.step}</strong>
                          <span style={{ color: 'var(--text-3-aa)' }}>({step.latency_ms}ms) {step.message}</span>
                        </div>
                      ))}
                    </div>
                  ) : null}

                  {runs && runs.length > 0 ? (
                    <div className="wb-card" style={{ padding: '8px 10px' }}>
                      {runs.slice(0, 5).map((r) => (
                        <div key={r.id} className="tnum" style={{ fontSize: '11.5px', color: 'var(--text-2)' }}>
                          <span className={`wb-badge ${r.status === 'succeeded' ? 'is-ok' : 'is-warn'}`}>{r.status}</span>{' '}
                          新增 {r.added_count} · 更新 {r.updated_count} · 删除 {r.deleted_count} · 跳过 {r.skipped_count} · {formatBytes(r.bytes_transferred)}
                        </div>
                      ))}
                    </div>
                  ) : null}
                </article>
              );
            })}
          </div>
        )}
      </div>

      <Dialog open={createOpen} onOpenChange={setCreateOpen} title="新增同步 / 快照目标">
        <div className="budde-dialog-body">
          <label className="auth-field">
            <span className="auth-label">目标名称</span>
            <input className="budde-input is-compact" placeholder="例如 本地可读镜像" value={name} onChange={(e) => setName(e.target.value)} />
          </label>
          <div className="auth-field">
            <span className="auth-label">存储驱动</span>
            <Dropdown
              ariaLabel="选择存储驱动"
              trigger={<span className="budde-btn is-compact" style={{ width: '100%', justifyContent: 'space-between' }}><span>{driverType === 'local_fs' ? 'local_fs（白名单受限本地目录）' : 's3_compatible（S3 / R2 / MinIO）'}</span><span>▾</span></span>}
              options={[
                { value: 'local_fs', label: 'local_fs（白名单受限本地目录）' },
                { value: 's3_compatible', label: 's3_compatible（S3 / R2 / MinIO）' },
              ]}
              onSelect={(v) => setDriverType(v as typeof driverType)}
            />
          </div>
          <div className="auth-field">
            <span className="auth-label">模式</span>
            <Dropdown
              ariaLabel="选择同步模式"
              trigger={<span className="budde-btn is-compact" style={{ width: '100%', justifyContent: 'space-between' }}><span>{mode === 'readable_mirror' ? 'Readable Mirror（可读 Markdown 镜像）' : 'Full Snapshot（一致性全量快照）'}</span><span>▾</span></span>}
              options={[
                { value: 'readable_mirror', label: 'Readable Mirror（可读 Markdown 镜像）' },
                { value: 'full_snapshot', label: 'Full Snapshot（一致性全量快照）' },
              ]}
              onSelect={(v) => setMode(v as typeof mode)}
            />
          </div>
          {driverType === 'local_fs' ? (
            <label className="auth-field">
              <span className="auth-label">目标路径（必须位于 BUDDE_ALLOWED_LOCAL_SYNC_ROOTS 内）</span>
              <input className="budde-input is-compact" placeholder="例如 /var/lib/budde/sync/mirror" value={rootPath} onChange={(e) => setRootPath(e.target.value)} />
            </label>
          ) : (
            <>
              <label className="auth-field">
                <span className="auth-label">S3 Endpoint URL</span>
                <input className="budde-input is-compact" placeholder="https://s3.example.com" value={s3Endpoint} onChange={(e) => setS3Endpoint(e.target.value)} />
              </label>
              <label className="auth-field">
                <span className="auth-label">Bucket</span>
                <input className="budde-input is-compact" value={s3Bucket} onChange={(e) => setS3Bucket(e.target.value)} />
              </label>
              <label className="auth-field">
                <span className="auth-label">Access Key ID</span>
                <input className="budde-input is-compact" value={s3AccessKey} onChange={(e) => setS3AccessKey(e.target.value)} />
              </label>
              <label className="auth-field">
                <span className="auth-label">Secret Access Key</span>
                <input className="budde-input is-compact" type="password" value={s3SecretKey} onChange={(e) => setS3SecretKey(e.target.value)} />
              </label>
            </>
          )}
          {mode === 'full_snapshot' ? (
            <label className="auth-field">
              <span className="auth-label">age1 公钥（可选，严禁填写私钥）</span>
              <input className="budde-input is-compact" placeholder="age1..." value={ageRecipient} onChange={(e) => setAgeRecipient(e.target.value)} />
            </label>
          ) : null}
        </div>
        <div className="budde-dialog-footer">
          <button type="button" className="budde-btn" onClick={() => setCreateOpen(false)}>取消</button>
          <button type="button" className="budde-btn is-primary" disabled={busy || !name.trim()} onClick={() => void handleCreate()}>
            保存目标
          </button>
        </div>
      </Dialog>

      <Dialog open={deleteConfirm !== null} onOpenChange={(v) => !v && setDeleteConfirm(null)} title="删除同步目标">
        <div className="budde-dialog-body">
          <p style={{ margin: 0, fontSize: '13px', color: 'var(--text-2)', lineHeight: 1.55 }}>
            确认移除同步目标「<strong>{deleteConfirm?.name}</strong>」的配置吗？此操作不会删除远端目录或对象存储中的已同步文件。
          </p>
        </div>
        <div className="budde-dialog-footer">
          <button type="button" className="budde-btn" disabled={busy} onClick={() => setDeleteConfirm(null)}>取消</button>
          <button type="button" className="budde-btn is-danger" disabled={busy} onClick={() => void handleConfirmDelete()}>
            确认删除
          </button>
        </div>
      </Dialog>
    </div>
  );
}
