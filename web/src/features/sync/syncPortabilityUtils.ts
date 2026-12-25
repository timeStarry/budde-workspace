import type { SyncHealthSummary, SyncTargetDTO } from '../../shared/api/types';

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

export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KiB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MiB`;
}
