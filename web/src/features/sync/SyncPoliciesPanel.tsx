import { useMemo, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import {
  Archive,
  Cloud,
  HardDrive,
  Pause,
  Pencil,
  Play,
  Plus,
  RefreshCw,
  Trash2,
} from 'lucide-react';
import { syncApi } from '../../shared/api/endpoints';
import type { SpaceSummary, SyncRunDTO, SyncSchedulePreset, SyncTargetDTO } from '../../shared/api/types';
import { Button } from '../../shared/ui/Button';
import { Dialog } from '../../shared/ui/Dialog';
import { FormField, Input } from '../../shared/ui/Field';
import { ShieldIcon } from '../../shared/ui/Primitives';
import { Select } from '../../shared/ui/Select';
import { SegmentedTabs } from '../../shared/ui/Tabs';
import { useToastStore } from '../../shared/ui/Toast';
import {
  formatBytes,
  formatRetentionKeepLast,
  formatSchedulePreset,
  formatSyncTargetStatus,
  previewCronNextRuns,
  suggestPolicySubPath,
} from './syncPortabilityUtils';

const CRON_SHORTCUTS = [
  { label: '每 6 小时', expr: '0 */6 * * *' },
  { label: '每 12 小时', expr: '0 */12 * * *' },
  { label: '每天 03:00', expr: '0 3 * * *' },
  { label: '每周日 03:00', expr: '0 3 * * 0' },
];

const DEBOUNCE_OPTIONS = [
  { value: '30', label: '30 秒', description: '适合可读镜像近实时同步' },
  { value: '120', label: '2 分钟', description: '编辑停顿后快速同步' },
  { value: '180', label: '3 分钟（整库快照推荐）', description: '平衡低 RPO 与低频写入' },
  { value: '300', label: '5 分钟', description: '合并连续编辑批次后增量快照' },
  { value: '900', label: '15 分钟', description: '低打扰长窗口合并' },
];

function normalizeEditableSchedule(preset: SyncSchedulePreset, cronExpr: string): {
  preset: 'on_change' | 'cron' | 'manual';
  cron: string;
} {
  if (preset === 'on_change' || preset === 'manual') {
    return { preset, cron: cronExpr || '0 */6 * * *' };
  }
  if (preset === 'cron') {
    return { preset: 'cron', cron: cronExpr || '0 */6 * * *' };
  }
  if (preset === 'every_6h') return { preset: 'cron', cron: '0 */6 * * *' };
  if (preset === 'weekly_sun_03') return { preset: 'cron', cron: '0 3 * * 0' };
  return { preset: 'cron', cron: cronExpr || '0 3 * * *' };
}

export function SyncPoliciesPanel({
  spaces,
  onGoToEndpoints,
}: {
  spaces: SpaceSummary[];
  onGoToEndpoints: () => void;
}) {
  const queryClient = useQueryClient();
  const pushToast = useToastStore((s) => s.push);

  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<SyncTargetDTO | null>(null);
  const [name, setName] = useState('');
  const [endpointId, setEndpointId] = useState('');
  const [mode, setMode] = useState<'readable_mirror' | 'full_snapshot'>('readable_mirror');
  const [subPath, setSubPath] = useState('mirror');
  const [subPathTouched, setSubPathTouched] = useState(false);
  const [scopeMode, setScopeMode] = useState<'all_spaces' | 'selected_spaces'>('all_spaces');
  const [spaceIds, setSpaceIds] = useState<string[]>([]);
  const [schedulePreset, setSchedulePreset] = useState<SyncSchedulePreset>('on_change');
  const [debounceSec, setDebounceSec] = useState<string>('30');
  const [cronExpr, setCronExpr] = useState<string>('0 */6 * * *');
  const [retentionKeepLast, setRetentionKeepLast] = useState<string>('7');
  const [encMode, setEncMode] = useState<'none' | 'age'>('none');
  const [ageRecipient, setAgeRecipient] = useState('');
  const [linkRenderMode, setLinkRenderMode] = useState<'raw_wikilink' | 'relative_markdown_readonly'>('raw_wikilink');
  const [onSpaceTrash, setOnSpaceTrash] = useState<'delete_mirror' | 'archive_mirror'>('delete_mirror');
  const [busy, setBusy] = useState(false);

  const [runsByTarget, setRunsByTarget] = useState<Record<string, SyncRunDTO[]>>({});
  const [deleteConfirm, setDeleteConfirm] = useState<SyncTargetDTO | null>(null);

  const endpointsQuery = useQuery({
    queryKey: ['storage-endpoints'],
    queryFn: () => syncApi.listEndpoints(),
  });
  const targetsQuery = useQuery({
    queryKey: ['sync-targets'],
    queryFn: () => syncApi.listTargets(),
  });

  const endpoints = endpointsQuery.data?.items ?? [];
  const targets = targetsQuery.data?.items ?? [];

  const spaceNameMap = new Map(spaces.map((s) => [s.id, s.name]));

  const refresh = async () => {
    await queryClient.invalidateQueries({ queryKey: ['sync-targets'] });
    await queryClient.invalidateQueries({ queryKey: ['storage-endpoints'] });
    await queryClient.invalidateQueries({ queryKey: ['sync-health'] });
  };

  const openCreate = () => {
    setEditing(null);
    setName('');
    setEndpointId(endpoints[0]?.id ?? '');
    setMode('readable_mirror');
    setSubPath('mirror');
    setSubPathTouched(false);
    setScopeMode('all_spaces');
    setSpaceIds([]);
    setSchedulePreset('on_change');
    setDebounceSec('30');
    setCronExpr('0 */6 * * *');
    setRetentionKeepLast('7');
    setEncMode('none');
    setAgeRecipient('');
    setLinkRenderMode('raw_wikilink');
    setOnSpaceTrash('delete_mirror');
    setModalOpen(true);
  };

  const openEdit = (t: SyncTargetDTO) => {
    setEditing(t);
    setName(t.name);
    setEndpointId(t.endpoint_id ?? endpoints[0]?.id ?? '');
    setMode(t.mode);
    setSubPath(t.sub_path);
    setSubPathTouched(true);
    setScopeMode(t.scope_mode);
    setSpaceIds(t.space_ids ?? []);
    const norm = normalizeEditableSchedule(t.schedule_preset || 'manual', t.reconcile_cron || '');
    setSchedulePreset(norm.preset);
    setDebounceSec(String(t.debounce_sec || (t.mode === 'full_snapshot' ? 180 : 30)));
    setCronExpr(norm.cron);
    setRetentionKeepLast(String(t.retention_keep_last ?? 0));
    setEncMode(t.encryption_policy.mode === 'age' ? 'age' : 'none');
    setAgeRecipient(t.encryption_policy.recipients?.[0] ?? '');
    setLinkRenderMode(t.link_render_mode === 'relative_markdown_readonly' ? 'relative_markdown_readonly' : 'raw_wikilink');
    setOnSpaceTrash(t.on_space_trash === 'archive_mirror' ? 'archive_mirror' : 'delete_mirror');
    setModalOpen(true);
  };

  const handleModeChange = (nextMode: 'readable_mirror' | 'full_snapshot') => {
    setMode(nextMode);
    if (!subPathTouched) {
      setSubPath(suggestPolicySubPath(nextMode));
    }
    if (nextMode === 'full_snapshot') {
      setScopeMode('all_spaces');
      setSchedulePreset('on_change');
      setDebounceSec('180');
    } else {
      setSchedulePreset('on_change');
      setDebounceSec('30');
    }
  };

  const toggleSpace = (id: string) => {
    setSpaceIds((prev) => {
      const next = prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id];
      if (!subPathTouched && mode === 'readable_mirror') {
        const slug = next.length === 1 ? spaces.find((s) => s.id === next[0])?.slug : undefined;
        setSubPath(suggestPolicySubPath('readable_mirror', slug));
      }
      return next;
    });
  };

  const handleSave = async () => {
    if (!name.trim()) return;
    setBusy(true);
    try {
      const encryption_policy =
        mode === 'full_snapshot' && encMode === 'age'
          ? { mode: 'age' as const, recipients: [ageRecipient.trim()] }
          : { mode: 'none' as const };
      const common = {
        name: name.trim(),
        endpoint_id: endpointId || undefined,
        sub_path: subPath.trim(),
        schedule_preset: schedulePreset,
        debounce_sec: Math.max(10, Math.min(3600, Number(debounceSec) || (mode === 'full_snapshot' ? 180 : 30))),
        reconcile_cron: schedulePreset === 'cron' ? cronExpr.trim() : '',
        ...(mode === 'readable_mirror'
          ? {
              scope_mode: scopeMode,
              space_ids: scopeMode === 'selected_spaces' ? spaceIds : [],
              link_render_mode: linkRenderMode,
              on_space_trash: onSpaceTrash,
            }
          : {
              scope_mode: 'all_spaces' as const,
              space_ids: [] as string[],
              retention_keep_last: Number(retentionKeepLast) || 0,
              encryption_policy,
            }),
      };
      if (editing) {
        await syncApi.updateTarget(editing.id, common);
        pushToast('策略已更新', 'ok');
      } else {
        await syncApi.createTarget({
          ...common,
          mode,
        });
        pushToast('备份与同步策略已创建', 'ok');
      }
      setModalOpen(false);
      await refresh();
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '保存策略失败', 'danger');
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
          ? `执行完成：新增 ${run.added_count} · 更新 ${run.updated_count} · 跳过 ${run.skipped_count}`
          : `执行状态：${run.status}`,
        run.status === 'succeeded' ? 'ok' : 'warn'
      );
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '触发执行失败', 'danger');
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
      pushToast('策略已删除（远端文件未删除）', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '删除策略失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const cronPreview = useMemo(
    () => (schedulePreset === 'cron' ? previewCronNextRuns(cronExpr, 3) : null),
    [schedulePreset, cronExpr]
  );

  const canSave =
    name.trim().length > 0 &&
    (editing !== null || endpointId.length > 0) &&
    (schedulePreset !== 'cron' || Boolean(cronPreview?.valid)) &&
    (mode === 'full_snapshot'
      ? encMode === 'none' || ageRecipient.trim().startsWith('age1')
      : scopeMode === 'all_spaces' || spaceIds.length > 0);

  const scheduleOptions = [
    {
      value: 'on_change',
      label: '变更后自动增量同步（推荐）',
      description:
        mode === 'full_snapshot'
          ? '文档、画板或附件变更后静默增量快照，跳过已有附件 CAS，无变更零流量'
          : '变更防抖后增量上传变动文件，无变更零流量',
    },
    {
      value: 'cron',
      label: 'Cron 定时表达式',
      description: '自由定义标准 5 段 Cron 计划（分 时 日 月 周）',
    },
    {
      value: 'manual',
      label: '仅手动触发',
      description: '不自动调度，仅在点击立即运行时执行',
    },
  ];

  return (
    <div className="wb-settings-sections">
      <div className="wb-settings-row" style={{ alignItems: 'center' }}>
        <div>
          <div className="wb-settings-row-title">同步与快照策略</div>
          <div className="wb-settings-row-hint">将存储目标按子目录挂载为可读 Markdown 镜像或整库灾备快照</div>
        </div>
        {endpoints.length > 0 ? (
          <Button variant="primary" size="sm" onClick={openCreate}>
            <Plus size={13} /> 添加策略
          </Button>
        ) : null}
      </div>

      {endpointsQuery.isLoading || targetsQuery.isLoading ? (
        <div className="wb-empty-state">加载中…</div>
      ) : targetsQuery.isError ? (
        <div className="wb-empty-state" style={{ color: 'var(--danger)' }}>
          加载策略失败：{targetsQuery.error instanceof Error ? targetsQuery.error.message : '未知错误'}
        </div>
      ) : endpoints.length === 0 && targets.length === 0 ? (
        <div className="wb-settings-card" style={{ gap: '12px', alignItems: 'flex-start' }}>
          <div style={{ fontSize: '13.5px', fontWeight: 600, color: 'var(--text-1)' }}>
            两步完成存储与备份配置
          </div>
          <div style={{ fontSize: '12.5px', color: 'var(--text-2)', lineHeight: 1.65 }}>
            1. 先在「存储目标」中添加本地目录或 S3 / R2 / MinIO 对象存储并完成连接诊断；<br />
            2. 再回到此处挂载「可读镜像（全部或指定空间）」或「整库版本快照」策略。
          </div>
          <Button variant="primary" size="sm" onClick={onGoToEndpoints}>
            <Plus size={13} /> 添加存储目标
          </Button>
        </div>
      ) : targets.length === 0 ? (
        <div className="wb-empty-state">已配置存储目标，点击右上角「添加策略」开始同步或快照</div>
      ) : (
        <div className="wb-lc-list">
          {targets.map((t) => {
            const st = formatSyncTargetStatus(t.status);
            const runs = runsByTarget[t.id];
            const scopeLabel =
              t.mode === 'full_snapshot'
                ? '全库（DB + 附件）'
                : t.scope_mode === 'all_spaces'
                ? '全部空间'
                : t.space_ids.map((id) => spaceNameMap.get(id) ?? id.slice(0, 8)).join('、') || '指定空间';
            return (
              <article key={t.id} className="wb-settings-card" style={{ gap: '10px' }}>
                <div className="wb-inbox-head">
                  <span className="wb-inbox-actor">
                    {t.mode === 'full_snapshot' ? <Archive size={14} /> : t.driver_type === 'local_fs' ? <HardDrive size={14} /> : <Cloud size={14} />}
                    <strong>{t.name}</strong>
                    <span className="wb-badge">{t.mode === 'readable_mirror' ? '可读镜像' : '整库快照'}</span>
                    {t.encryption_policy.mode === 'age' ? (
                      <span className="wb-badge is-ok">
                        <ShieldIcon size={12} /> age 加密
                      </span>
                    ) : null}
                    <span className={`wb-badge ${st.cls}`}>{st.label}</span>
                  </span>
                  <span className="tnum" style={{ fontSize: '11.5px', color: 'var(--text-3-aa)' }}>
                    {t.last_run_at ? `上次运行：${new Date(t.last_run_at).toLocaleString()}` : '尚未运行'}
                  </span>
                </div>

                <div style={{ display: 'flex', flexWrap: 'wrap', gap: '8px 14px', fontSize: '12px', color: 'var(--text-2)' }}>
                  <span>
                    目标：<strong>{t.endpoint_name || '内联配置'}</strong>
                    {t.sub_path ? <code> /{t.sub_path}</code> : null}
                  </span>
                  <span>范围：{scopeLabel}</span>
                  <span>调度：{formatSchedulePreset(t.schedule_preset, t.debounce_sec, t.reconcile_cron)}</span>
                  {t.mode === 'full_snapshot' ? (
                    <span>保留：{formatRetentionKeepLast(t.retention_keep_last)}</span>
                  ) : null}
                </div>

                <div style={{ display: 'flex', gap: '6px', flexWrap: 'wrap' }}>
                  <Button variant="primary" size="sm" disabled={busy || !t.enabled} onClick={() => void handleRun(t.id)}>
                    <RefreshCw size={12} /> 立即运行
                  </Button>
                  <Button size="sm" disabled={busy} onClick={() => openEdit(t)}>
                    <Pencil size={12} /> 编辑
                  </Button>
                  <Button
                    size="sm"
                    disabled={busy}
                    onClick={async () => {
                      setBusy(true);
                      try {
                        if (t.enabled) await syncApi.pauseTarget(t.id);
                        else await syncApi.resumeTarget(t.id);
                        await refresh();
                        pushToast(t.enabled ? '已暂停策略' : '已恢复策略', 'ok');
                      } catch (err) {
                        pushToast(err instanceof Error ? err.message : '切换状态失败', 'danger');
                      } finally {
                        setBusy(false);
                      }
                    }}
                  >
                    {t.enabled ? (
                      <>
                        <Pause size={12} /> 暂停
                      </>
                    ) : (
                      <>
                        <Play size={12} /> 恢复
                      </>
                    )}
                  </Button>
                  <Button size="sm" onClick={() => void handleLoadRuns(t.id)}>
                    运行记录
                  </Button>
                  <Button variant="danger" size="sm" disabled={busy} onClick={() => setDeleteConfirm(t)}>
                    <Trash2 size={12} /> 删除
                  </Button>
                </div>

                {runs && runs.length > 0 ? (
                  <div className="wb-card" style={{ padding: '8px 10px' }}>
                    {runs.slice(0, 5).map((r) => (
                      <div key={r.id} className="tnum" style={{ fontSize: '11.5px', color: 'var(--text-2)' }}>
                        <span className={`wb-badge ${r.status === 'succeeded' ? 'is-ok' : 'is-warn'}`}>{r.status}</span>{' '}
                        {r.trigger} · 新增 {r.added_count} · 更新 {r.updated_count} · 删除 {r.deleted_count} · 跳过 {r.skipped_count} · {formatBytes(r.bytes_transferred)}
                      </div>
                    ))}
                  </div>
                ) : null}
              </article>
            );
          })}
        </div>
      )}

      <Dialog
        open={modalOpen}
        onOpenChange={setModalOpen}
        title={editing ? '编辑备份与同步策略' : '添加备份与同步策略'}
      >
        <div className="budde-dialog-body">
          <FormField label="策略名称">
            <Input
              inputSize="sm"
              placeholder="例如 技术文档镜像 / 每晚整库快照"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </FormField>

          <FormField label="存储目标">
            <Select
              ariaLabel="选择存储目标"
              value={endpointId}
              onValueChange={setEndpointId}
              placeholder="请先添加存储目标"
              options={endpoints.map((ep) => ({
                value: ep.id,
                label: ep.name,
                description: ep.endpoint_summary,
              }))}
            />
          </FormField>

          {!editing ? (
            <FormField label="策略类型">
              <SegmentedTabs
                ariaLabel="选择策略类型"
                value={mode}
                onValueChange={handleModeChange}
                items={[
                  { value: 'readable_mirror', label: '可读镜像' },
                  { value: 'full_snapshot', label: '整库版本快照' },
                ]}
              />
            </FormField>
          ) : null}

          <FormField
            label="隔离前缀 / 子目录（可选）"
            hint="同一存储目标下挂载多条策略时，建议用不同子目录隔离（如 mirror/tech、snapshots）"
          >
            <Input
              inputSize="sm"
              placeholder={mode === 'full_snapshot' ? 'snapshots' : 'mirror'}
              value={subPath}
              onChange={(e) => {
                setSubPathTouched(true);
                setSubPath(e.target.value);
              }}
            />
          </FormField>

          {mode === 'readable_mirror' ? (
            <>
              <FormField label="同步范围">
                <SegmentedTabs
                  ariaLabel="选择同步范围"
                  value={scopeMode}
                  onValueChange={(v) => setScopeMode(v)}
                  items={[
                    { value: 'all_spaces', label: '全部空间' },
                    { value: 'selected_spaces', label: '指定空间' },
                  ]}
                />
              </FormField>

              {scopeMode === 'selected_spaces' ? (
                <FormField
                  label="选择要镜像的空间"
                  error={spaceIds.length === 0 ? '请至少选择一个空间' : undefined}
                >
                  <div style={{ display: 'flex', flexWrap: 'wrap', gap: '6px' }}>
                    {spaces.map((sp) => {
                      const active = spaceIds.includes(sp.id);
                      return (
                        <Button
                          key={sp.id}
                          size="sm"
                          variant={active ? 'selected' : 'secondary'}
                          onClick={() => toggleSpace(sp.id)}
                        >
                          {sp.name}
                        </Button>
                      );
                    })}
                  </div>
                </FormField>
              ) : null}

              <FormField label="同步触发方式">
                <Select
                  ariaLabel="选择同步触发方式"
                  value={schedulePreset}
                  onValueChange={(v) => setSchedulePreset(v as SyncSchedulePreset)}
                  options={scheduleOptions}
                />
              </FormField>

              {schedulePreset === 'on_change' ? (
                <FormField label="变更防抖窗口" hint="连续编辑期间合并批次，停顿满该时长后自动增量上传">
                  <Select
                    ariaLabel="选择变更防抖窗口"
                    value={debounceSec}
                    onValueChange={setDebounceSec}
                    options={DEBOUNCE_OPTIONS}
                  />
                </FormField>
              ) : null}

              {schedulePreset === 'cron' ? (
                <FormField
                  label="Cron 表达式（分 时 日 月 周）"
                  error={cronPreview && !cronPreview.valid ? cronPreview.error : undefined}
                  hint={
                    cronPreview?.valid && cronPreview.nextRuns.length > 0
                      ? `接下来 3 次触发：${cronPreview.nextRuns.map((d) => d.toLocaleString()).join(' / ')}`
                      : undefined
                  }
                >
                  <Input
                    inputSize="sm"
                    placeholder="0 */6 * * *"
                    value={cronExpr}
                    onChange={(e) => setCronExpr(e.target.value)}
                  />
                  <div style={{ display: 'flex', flexWrap: 'wrap', gap: '6px', marginTop: '6px' }}>
                    {CRON_SHORTCUTS.map((sc) => (
                      <Button key={sc.expr} size="sm" variant="secondary" onClick={() => setCronExpr(sc.expr)}>
                        {sc.label} ({sc.expr})
                      </Button>
                    ))}
                  </div>
                </FormField>
              ) : null}

              <details style={{ fontSize: '12.5px', color: 'var(--text-2)' }}>
                <summary style={{ cursor: 'pointer', userSelect: 'none', marginBottom: '8px' }}>
                  高级选项
                </summary>
                <div style={{ display: 'flex', flexDirection: 'column', gap: '10px', paddingTop: '4px' }}>
                  <FormField label="双链渲染格式">
                    <Select
                      ariaLabel="选择双链渲染格式"
                      value={linkRenderMode}
                      onValueChange={(v) => setLinkRenderMode(v as 'raw_wikilink' | 'relative_markdown_readonly')}
                      options={[
                        { value: 'raw_wikilink', label: '保留 [[wikilink]] 原文' },
                        { value: 'relative_markdown_readonly', label: '转为相对 Markdown 链接（只读）' },
                      ]}
                    />
                  </FormField>
                  <FormField label="空间移入回收站时">
                    <Select
                      ariaLabel="空间移入回收站时的处理策略"
                      value={onSpaceTrash}
                      onValueChange={(v) => setOnSpaceTrash(v as 'delete_mirror' | 'archive_mirror')}
                      options={[
                        { value: 'delete_mirror', label: '同步清理远端镜像' },
                        { value: 'archive_mirror', label: '保留远端归档' },
                      ]}
                    />
                  </FormField>
                </div>
              </details>
            </>
          ) : (
            <>
              <div className="wb-settings-row-hint">
                捕获全库一致快照（PostgreSQL 完整数据 + 本地缓存 CAS 增量去重附件，仅上传变动部分，适合无感自动云备与整站灾备）。
              </div>
              <FormField label="备份触发方式">
                <Select
                  ariaLabel="选择快照触发方式"
                  value={schedulePreset}
                  onValueChange={(v) => setSchedulePreset(v as SyncSchedulePreset)}
                  options={scheduleOptions}
                />
              </FormField>
              {schedulePreset === 'on_change' ? (
                <FormField label="变更防抖窗口" hint="有文档、画板或附件变动时自动增量备份，无变动不消耗流量">
                  <Select
                    ariaLabel="选择快照防抖窗口"
                    value={debounceSec}
                    onValueChange={setDebounceSec}
                    options={DEBOUNCE_OPTIONS}
                  />
                </FormField>
              ) : null}
              {schedulePreset === 'cron' ? (
                <FormField
                  label="Cron 表达式（分 时 日 月 周）"
                  error={cronPreview && !cronPreview.valid ? cronPreview.error : undefined}
                  hint={
                    cronPreview?.valid && cronPreview.nextRuns.length > 0
                      ? `接下来 3 次触发：${cronPreview.nextRuns.map((d) => d.toLocaleString()).join(' / ')}`
                      : undefined
                  }
                >
                  <Input
                    inputSize="sm"
                    placeholder="0 */6 * * *"
                    value={cronExpr}
                    onChange={(e) => setCronExpr(e.target.value)}
                  />
                  <div style={{ display: 'flex', flexWrap: 'wrap', gap: '6px', marginTop: '6px' }}>
                    {CRON_SHORTCUTS.map((sc) => (
                      <Button key={sc.expr} size="sm" variant="secondary" onClick={() => setCronExpr(sc.expr)}>
                        {sc.label} ({sc.expr})
                      </Button>
                    ))}
                  </div>
                </FormField>
              ) : null}
              <FormField label="快照保留策略">
                <Select
                  ariaLabel="选择快照保留份数"
                  value={retentionKeepLast}
                  onValueChange={setRetentionKeepLast}
                  options={[
                    { value: '7', label: '保留最近 7 份' },
                    { value: '30', label: '保留最近 30 份' },
                    { value: '0', label: '全部保留' },
                  ]}
                />
              </FormField>
              <FormField label="客户端加密">
                <Select
                  ariaLabel="选择快照加密方式"
                  value={encMode}
                  onValueChange={(v) => setEncMode(v as 'none' | 'age')}
                  options={[
                    { value: 'none', label: '不加密' },
                    { value: 'age', label: 'age 公钥加密', description: '服务端仅存公钥，离线恢复时需私钥' },
                  ]}
                />
              </FormField>
              {encMode === 'age' ? (
                <FormField label="age1 公钥" hint="严禁填写 AGE-SECRET-KEY 私钥">
                  <Input
                    inputSize="sm"
                    placeholder="age1..."
                    value={ageRecipient}
                    onChange={(e) => setAgeRecipient(e.target.value)}
                  />
                </FormField>
              ) : null}
            </>
          )}
        </div>
        <div className="budde-dialog-footer">
          <Button onClick={() => setModalOpen(false)}>取消</Button>
          <Button variant="primary" disabled={busy || !canSave} onClick={() => void handleSave()}>
            {editing ? '保存修改' : '保存策略'}
          </Button>
        </div>
      </Dialog>

      <Dialog
        open={deleteConfirm !== null}
        onOpenChange={(v) => !v && setDeleteConfirm(null)}
        title="删除备份与同步策略"
      >
        <div className="budde-dialog-body">
          <p style={{ margin: 0, fontSize: '13px', color: 'var(--text-2)', lineHeight: 1.55 }}>
            确认删除策略「<strong>{deleteConfirm?.name}</strong>」吗？此操作不会删除存储目标本身，也不会删除远端已同步文件。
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
