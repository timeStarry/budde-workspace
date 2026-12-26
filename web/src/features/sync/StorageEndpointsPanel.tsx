import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import {
  Activity,
  CheckCircle2,
  Cloud,
  HardDrive,
  Pencil,
  Plus,
  Trash2,
  XCircle,
} from 'lucide-react';
import { syncApi } from '../../shared/api/endpoints';
import type { ConnectionDiagnostic, StorageEndpointDTO } from '../../shared/api/types';
import { Button } from '../../shared/ui/Button';
import { Dialog } from '../../shared/ui/Dialog';
import { FormField, Input } from '../../shared/ui/Field';
import { Select } from '../../shared/ui/Select';
import { useToastStore } from '../../shared/ui/Toast';
import { formatDriverLabel } from './syncPortabilityUtils';

export function StorageEndpointsPanel() {
  const queryClient = useQueryClient();
  const pushToast = useToastStore((s) => s.push);

  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<StorageEndpointDTO | null>(null);
  const [name, setName] = useState('');
  const [driverType, setDriverType] = useState<'local_fs' | 's3_compatible'>('local_fs');
  const [rootPath, setRootPath] = useState('');
  const [s3Endpoint, setS3Endpoint] = useState('');
  const [s3Bucket, setS3Bucket] = useState('');
  const [s3Region, setS3Region] = useState('us-east-1');
  const [s3Prefix, setS3Prefix] = useState('');
  const [s3AccessKey, setS3AccessKey] = useState('');
  const [s3SecretKey, setS3SecretKey] = useState('');
  const [s3UsePathStyle, setS3UsePathStyle] = useState(false);
  const [s3InsecureSkipVerify, setS3InsecureSkipVerify] = useState(false);
  const [s3TimeoutSeconds, setS3TimeoutSeconds] = useState('30');
  const [busy, setBusy] = useState(false);

  const [diagId, setDiagId] = useState<string | null>(null);
  const [diagResult, setDiagResult] = useState<ConnectionDiagnostic | null>(null);
  const [deleteConfirm, setDeleteConfirm] = useState<StorageEndpointDTO | null>(null);

  const endpointsQuery = useQuery({
    queryKey: ['storage-endpoints'],
    queryFn: () => syncApi.listEndpoints(),
  });
  const endpoints = endpointsQuery.data?.items ?? [];

  const refresh = async () => {
    await queryClient.invalidateQueries({ queryKey: ['storage-endpoints'] });
    await queryClient.invalidateQueries({ queryKey: ['sync-targets'] });
  };

  const openCreate = () => {
    setEditing(null);
    setName('');
    setDriverType('local_fs');
    setRootPath('');
    setS3Endpoint('');
    setS3Bucket('');
    setS3Region('us-east-1');
    setS3Prefix('');
    setS3AccessKey('');
    setS3SecretKey('');
    setS3UsePathStyle(false);
    setS3InsecureSkipVerify(false);
    setS3TimeoutSeconds('30');
    setModalOpen(true);
  };

  const openEdit = (ep: StorageEndpointDTO) => {
    setEditing(ep);
    setName(ep.name);
    setDriverType(ep.driver_type);
    setRootPath(ep.config_preview.root_path ?? '');
    setS3Endpoint(ep.config_preview.endpoint ?? '');
    setS3Bucket(ep.config_preview.bucket ?? '');
    setS3Region(ep.config_preview.region || 'us-east-1');
    setS3Prefix(ep.config_preview.prefix ?? '');
    setS3AccessKey('');
    setS3SecretKey('');
    setS3UsePathStyle(ep.config_preview.use_path_style ?? false);
    setS3InsecureSkipVerify(Boolean(ep.config_preview.insecure_skip_verify));
    setS3TimeoutSeconds(String(ep.config_preview.timeout_seconds || 30));
    setModalOpen(true);
  };

  const handleSave = async () => {
    if (!name.trim()) return;
    setBusy(true);
    try {
      const parsedTimeout = Math.max(5, Math.min(300, Math.round(Number(s3TimeoutSeconds) || 30)));
      const driverConfig =
        driverType === 'local_fs'
          ? { root_path: rootPath.trim() }
          : {
              endpoint: s3Endpoint.trim(),
              bucket: s3Bucket.trim(),
              region: s3Region.trim() || 'us-east-1',
              prefix: s3Prefix.trim(),
              use_path_style: s3UsePathStyle,
              insecure_skip_verify: s3InsecureSkipVerify,
              timeout_seconds: parsedTimeout,
              ...(s3AccessKey.trim() ? { access_key_id: s3AccessKey.trim() } : {}),
              ...(s3SecretKey.trim() ? { secret_access_key: s3SecretKey.trim() } : {}),
            };
      if (editing) {
        await syncApi.updateEndpoint(editing.id, {
          name: name.trim(),
          driver_config: driverConfig,
        });
        pushToast('存储目标已更新', 'ok');
      } else {
        await syncApi.createEndpoint({
          name: name.trim(),
          driver_type: driverType,
          driver_config: driverConfig,
        });
        pushToast('存储目标已创建（凭据已信封加密）', 'ok');
      }
      setModalOpen(false);
      await refresh();
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '保存存储目标失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleTest = async (id: string) => {
    setBusy(true);
    setDiagId(id);
    try {
      const res = await syncApi.testEndpoint(id);
      setDiagResult(res);
      pushToast(res.ok ? '4 步连接诊断全部通过' : '连接诊断存在失败项', res.ok ? 'ok' : 'danger');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '诊断失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleConfirmDelete = async () => {
    if (!deleteConfirm) return;
    setBusy(true);
    try {
      await syncApi.deleteEndpoint(deleteConfirm.id);
      setDeleteConfirm(null);
      await refresh();
      pushToast('存储目标已移除（远端文件未删除）', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '删除存储目标失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const canSave =
    name.trim().length > 0 &&
    (driverType === 'local_fs'
      ? rootPath.trim().length > 0
      : s3Endpoint.trim().length > 0 &&
        s3Bucket.trim().length > 0 &&
        (editing !== null || (s3AccessKey.trim().length > 0 && s3SecretKey.trim().length > 0)));

  return (
    <div className="wb-settings-sections">
      <div className="wb-settings-row" style={{ alignItems: 'center' }}>
        <div>
          <div className="wb-settings-row-title">已配置存储目标</div>
          <div className="wb-settings-row-hint">连接信息只配一次，可在「备份与同步策略」中按子目录复用</div>
        </div>
        <Button variant="primary" size="sm" onClick={openCreate}>
          <Plus size={13} /> 添加存储目标
        </Button>
      </div>

      {endpointsQuery.isLoading ? (
        <div className="wb-empty-state">加载中…</div>
      ) : endpointsQuery.isError ? (
        <div className="wb-empty-state" style={{ color: 'var(--danger)' }}>
          加载存储目标失败：{endpointsQuery.error instanceof Error ? endpointsQuery.error.message : '未知错误'}
        </div>
      ) : endpoints.length === 0 ? (
        <div className="wb-empty-state">尚未配置任何存储目标，可添加受限本地目录或 S3 / R2 / MinIO 对象存储</div>
      ) : (
        <div className="wb-lc-list">
          {endpoints.map((ep) => (
            <article key={ep.id} className="wb-settings-card" style={{ gap: '10px' }}>
              <div className="wb-inbox-head">
                <span className="wb-inbox-actor">
                  {ep.driver_type === 'local_fs' ? <HardDrive size={14} /> : <Cloud size={14} />}
                  <strong>{ep.name}</strong>
                  <span className="wb-badge">{formatDriverLabel(ep.driver_type)}</span>
                  <span className={`wb-badge ${ep.policy_count > 0 ? 'is-ok' : ''}`}>
                    被 {ep.policy_count} 条策略引用
                  </span>
                </span>
              </div>

              <div style={{ fontSize: '12px', color: 'var(--text-3-aa)', wordBreak: 'break-all' }}>
                <code>{ep.endpoint_summary || '已加密'}</code>
              </div>

              <div style={{ display: 'flex', gap: '6px', flexWrap: 'wrap' }}>
                <Button size="sm" disabled={busy} onClick={() => void handleTest(ep.id)}>
                  <Activity size={12} /> 4 步连接诊断
                </Button>
                <Button size="sm" disabled={busy} onClick={() => openEdit(ep)}>
                  <Pencil size={12} /> 编辑
                </Button>
                <Button
                  variant="danger"
                  size="sm"
                  disabled={busy || ep.policy_count > 0}
                  title={ep.policy_count > 0 ? '请先移除引用此目标的策略后再删除' : undefined}
                  onClick={() => setDeleteConfirm(ep)}
                >
                  <Trash2 size={12} /> 删除
                </Button>
              </div>

              {diagId === ep.id && diagResult ? (
                <div className="wb-card" style={{ padding: '8px 10px' }}>
                  {diagResult.steps.map((step) => (
                    <div
                      key={step.step}
                      className="tnum"
                      style={{ display: 'flex', alignItems: 'center', gap: '6px', fontSize: '12px' }}
                    >
                      {step.ok ? (
                        <CheckCircle2 size={13} style={{ color: 'var(--ok-text)' }} />
                      ) : (
                        <XCircle size={13} style={{ color: 'var(--danger)' }} />
                      )}
                      <strong>{step.step}</strong>
                      <span style={{ color: 'var(--text-3-aa)', wordBreak: 'break-word' }}>
                        ({step.latency_ms}ms) {step.message}
                      </span>
                    </div>
                  ))}
                </div>
              ) : null}
            </article>
          ))}
        </div>
      )}

      <Dialog
        open={modalOpen}
        onOpenChange={setModalOpen}
        title={editing ? '编辑存储目标' : '添加存储目标'}
      >
        <div className="budde-dialog-body">
          <FormField label="目标名称">
            <Input
              inputSize="sm"
              placeholder="例如 本地归档目录 / R2 备份桶"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </FormField>

          <FormField label="存储驱动">
            <Select
              ariaLabel="选择存储驱动"
              value={driverType}
              disabled={editing !== null}
              onValueChange={(v) => setDriverType(v as 'local_fs' | 's3_compatible')}
              options={[
                { value: 'local_fs', label: '本地目录（local_fs）', description: '受白名单保护的本地挂载目录' },
                { value: 's3_compatible', label: 'S3 兼容存储', description: 'AWS S3 / Cloudflare R2 / MinIO' },
              ]}
            />
          </FormField>

          {driverType === 'local_fs' ? (
            <FormField
              label="目标根目录"
              hint="必须位于服务端 BUDDE_ALLOWED_LOCAL_SYNC_ROOTS 白名单内"
            >
              <Input
                inputSize="sm"
                placeholder="例如 /var/lib/budde/sync"
                value={rootPath}
                onChange={(e) => setRootPath(e.target.value)}
              />
            </FormField>
          ) : (
            <>
              <FormField label="Endpoint">
                <Input
                  inputSize="sm"
                  placeholder="https://s3.example.com"
                  value={s3Endpoint}
                  onChange={(e) => setS3Endpoint(e.target.value)}
                />
              </FormField>
              <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '10px' }}>
                <FormField label="Bucket">
                  <Input
                    inputSize="sm"
                    placeholder="budde-backup"
                    value={s3Bucket}
                    onChange={(e) => setS3Bucket(e.target.value)}
                  />
                </FormField>
                <FormField
                  label="Region"
                  hint="填写桶所在地域 ID，如 cn-beijing / us-east-1 / auto"
                >
                  <Input
                    inputSize="sm"
                    placeholder="us-east-1"
                    value={s3Region}
                    onChange={(e) => setS3Region(e.target.value)}
                  />
                </FormField>
              </div>
              <FormField label="寻址风格（Addressing）">
                <Select
                  ariaLabel="选择寻址风格"
                  value={s3UsePathStyle ? 'path' : 'virtual'}
                  onValueChange={(v) => setS3UsePathStyle(v === 'path')}
                  options={[
                    {
                      value: 'virtual',
                      label: 'Virtual-hosted-style',
                      description: 'bucket.endpoint（S3 规范默认）',
                    },
                    {
                      value: 'path',
                      label: 'Path-style',
                      description: 'endpoint/bucket（适用于 MinIO / 裸 IP / 部分自建网关）',
                    },
                  ]}
                />
              </FormField>
              <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '10px' }}>
                <FormField label="TLS 证书校验">
                  <Select
                    ariaLabel="选择 TLS 证书校验方式"
                    value={s3InsecureSkipVerify ? 'skip' : 'verify'}
                    onValueChange={(v) => setS3InsecureSkipVerify(v === 'skip')}
                    options={[
                      { value: 'verify', label: '校验（推荐）' },
                      { value: 'skip', label: '跳过校验（Skip）' },
                    ]}
                  />
                </FormField>
                <FormField label="超时时间（秒）">
                  <Input
                    inputSize="sm"
                    type="number"
                    min={5}
                    max={300}
                    value={s3TimeoutSeconds}
                    onChange={(e) => setS3TimeoutSeconds(e.target.value)}
                  />
                </FormField>
              </div>
              <FormField label="基础前缀（可选）" hint="各策略会在此前缀下再附加各自子目录">
                <Input
                  inputSize="sm"
                  placeholder="例如 workspace-prod"
                  value={s3Prefix}
                  onChange={(e) => setS3Prefix(e.target.value)}
                />
              </FormField>
              <FormField label="Access Key ID">
                <Input
                  inputSize="sm"
                  autoComplete="off"
                  placeholder={editing?.config_preview.has_credentials ? '留空保持原凭据' : ''}
                  value={s3AccessKey}
                  onChange={(e) => setS3AccessKey(e.target.value)}
                />
              </FormField>
              <FormField label="Secret Access Key">
                <Input
                  inputSize="sm"
                  type="password"
                  autoComplete="new-password"
                  placeholder={editing?.config_preview.has_credentials ? '留空保持原凭据' : ''}
                  value={s3SecretKey}
                  onChange={(e) => setS3SecretKey(e.target.value)}
                />
              </FormField>
            </>
          )}
        </div>
        <div className="budde-dialog-footer">
          <Button onClick={() => setModalOpen(false)}>取消</Button>
          <Button variant="primary" disabled={busy || !canSave} onClick={() => void handleSave()}>
            {editing ? '保存修改' : '保存目标'}
          </Button>
        </div>
      </Dialog>

      <Dialog
        open={deleteConfirm !== null}
        onOpenChange={(v) => !v && setDeleteConfirm(null)}
        title="删除存储目标"
      >
        <div className="budde-dialog-body">
          <p style={{ margin: 0, fontSize: '13px', color: 'var(--text-2)', lineHeight: 1.55 }}>
            确认移除存储目标「<strong>{deleteConfirm?.name}</strong>」吗？此操作不会删除远端目录或对象存储中的已同步文件。
          </p>
        </div>
        <div className="budde-dialog-footer">
          <Button disabled={busy} onClick={() => setDeleteConfirm(null)}>
            取消
          </Button>
          <Button variant="danger" disabled={busy} onClick={() => void handleConfirmDelete()}>
            确认删除
          </Button>
        </div>
      </Dialog>
    </div>
  );
}
