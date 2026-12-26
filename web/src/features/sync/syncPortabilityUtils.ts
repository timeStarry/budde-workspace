import type { SyncHealthSummary, SyncSchedulePreset, SyncTargetDTO } from '../../shared/api/types';

export function formatSyncHealth(state: SyncHealthSummary['overall_state']): { label: string; tone: 'ok' | 'warn' | 'danger' | 'neutral' } {
  switch (state) {
    case 'ok':
      return { label: '同步正常', tone: 'ok' };
    case 'running':
      return { label: '同步中', tone: 'warn' };
    case 'degraded':
      return { label: '同步降级', tone: 'warn' };
    case 'auth_error':
      return { label: '同步鉴权异常', tone: 'danger' };
    case 'paused':
      return { label: '同步已暂停', tone: 'neutral' };
    case 'none':
      return { label: '未配置同步', tone: 'neutral' };
  }
}

export function formatSyncTargetStatus(status: SyncTargetDTO['status']): { label: string; cls: string } {
  switch (status) {
    case 'idle':
      return { label: '就绪', cls: 'is-ok' };
    case 'running':
      return { label: '运行中', cls: 'is-warn' };
    case 'degraded':
      return { label: '降级', cls: 'is-warn' };
    case 'auth_error':
      return { label: '鉴权失败', cls: 'is-danger' };
    case 'paused':
      return { label: '已暂停', cls: '' };
  }
}

export function formatSchedulePreset(preset: SyncSchedulePreset): string {
  switch (preset) {
    case 'on_change':
      return '变更后自动同步';
    case 'every_6h':
      return '每 6 小时';
    case 'daily_03':
      return '每天 03:00';
    case 'weekly_sun_03':
      return '每周日 03:00';
    case 'manual':
    default:
      return '仅手动';
  }
}

export function formatRetentionKeepLast(keepLast: number): string {
  if (!keepLast || keepLast <= 0) return '全部保留';
  return `保留最近 ${keepLast} 份`;
}

export function formatDriverLabel(driverType: 'local_fs' | 's3_compatible'): string {
  return driverType === 'local_fs' ? '本地目录' : 'S3 兼容存储';
}

export function suggestPolicySubPath(mode: 'readable_mirror' | 'full_snapshot', selectedSpaceSlug?: string): string {
  if (mode === 'full_snapshot') return 'snapshots';
  const clean = (selectedSpaceSlug ?? '').trim().replace(/^\/+|\/+$/g, '');
  return clean ? `mirror/${clean}` : 'mirror';
}

export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KiB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MiB`;
}
