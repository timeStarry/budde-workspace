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

export function inferS3EndpointDefaults(endpointUrl: string): { region?: string; usePathStyle?: boolean } {
  const raw = endpointUrl.trim();
  if (!raw) return {};
  let parsed: URL;
  try {
    parsed = new URL(raw.includes('://') ? raw : `https://${raw}`);
  } catch {
    return {};
  }
  const host = parsed.hostname.toLowerCase();
  if (!host) return {};

  // Volcengine TOS: tos-s3-<region>.volces.com(.cn)
  const tosMatch = host.match(/(?:^|\.)tos(?:-s3)?-([a-z0-9-]+)\.volces\.com(?:\.cn)?$/);
  if (tosMatch) return { region: tosMatch[1], usePathStyle: false };

  // Aliyun OSS: oss-<region>.aliyuncs.com
  const ossMatch = host.match(/(?:^|\.)oss-([a-z0-9-]+?)(?:-internal)?\.aliyuncs\.com$/);
  if (ossMatch) return { region: ossMatch[1], usePathStyle: false };

  // Tencent COS: cos.<region>.myqcloud.com
  const cosMatch = host.match(/(?:^|\.)cos\.([a-z0-9-]+)\.myqcloud\.com$/);
  if (cosMatch) return { region: cosMatch[1], usePathStyle: false };

  // Huawei OBS: obs.<region>.myhuaweicloud.com
  const obsMatch = host.match(/(?:^|\.)obs\.([a-z0-9-]+)\.myhuaweicloud\.com$/);
  if (obsMatch) return { region: obsMatch[1], usePathStyle: false };

  // AWS S3: s3.<region>.amazonaws.com
  const awsMatch = host.match(/(?:^|\.)s3\.([a-z0-9-]+)\.amazonaws\.com$/);
  if (awsMatch) return { region: awsMatch[1], usePathStyle: false };

  // Cloudflare R2
  if (host.endsWith('.r2.cloudflarestorage.com')) {
    return { region: 'auto', usePathStyle: true };
  }

  return {};
}
