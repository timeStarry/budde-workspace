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

export function formatDebounceDuration(sec: number): string {
  if (!sec || sec <= 0) return '30 秒';
  if (sec < 60) return `${sec} 秒`;
  if (sec % 60 === 0) return `${sec / 60} 分钟`;
  return `${sec} 秒`;
}

export function formatSchedulePreset(preset: SyncSchedulePreset, debounceSec?: number, cronExpr?: string): string {
  switch (preset) {
    case 'on_change':
      return debounceSec ? `变更后自动同步（防抖 ${formatDebounceDuration(debounceSec)}）` : '变更后自动同步';
    case 'cron':
      return cronExpr?.trim() ? `Cron 定时（${cronExpr.trim()}）` : 'Cron 定时';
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

function parseCronField(field: string, minVal: number, maxVal: number, wrapSeven: boolean): Set<number> | null {
  if (!field) return null;
  const out = new Set<number>();
  for (const rawPart of field.split(',')) {
    const part = rawPart.trim();
    if (!part) return null;
    const [rangePart = '', stepStr] = part.split('/');
    if (part.split('/').length > 2) return null;
    let step = 1;
    if (stepStr !== undefined) {
      if (!/^\d+$/.test(stepStr)) return null;
      step = Number(stepStr);
      if (step <= 0) return null;
    }
    let start: number;
    let end: number;
    if (rangePart === '*') {
      start = minVal;
      end = wrapSeven ? 6 : maxVal;
    } else if (rangePart.includes('-')) {
      const [aStr = '', bStr = ''] = rangePart.split('-');
      if (rangePart.split('-').length !== 2 || !/^\d+$/.test(aStr) || !/^\d+$/.test(bStr)) return null;
      start = Number(aStr);
      end = Number(bStr);
      if (start < minVal || end > maxVal || start > end) return null;
    } else {
      if (!/^\d+$/.test(rangePart)) return null;
      start = Number(rangePart);
      if (start < minVal || start > maxVal) return null;
      end = stepStr !== undefined ? (wrapSeven ? 6 : maxVal) : start;
    }
    for (let v = start; v <= end; v += step) {
      out.add(wrapSeven && v === 7 ? 0 : v);
    }
  }
  return out.size > 0 ? out : null;
}

/**
 * Validates a standard 5-field POSIX cron expression and returns up to `count`
 * upcoming local Date timestamps strictly after `ref`.
 */
export function previewCronNextRuns(
  rawExpr: string,
  count = 3,
  ref: Date = new Date()
): { valid: boolean; error?: string; nextRuns: Date[] } {
  const fields = rawExpr.trim().split(/\s+/).filter(Boolean);
  if (fields.length !== 5) {
    return { valid: false, error: '请输入标准 5 段 Cron 表达式（分 时 日 月 周），例如 0 */6 * * *', nextRuns: [] };
  }
  const minutes = parseCronField(fields[0]!, 0, 59, false);
  const hours = parseCronField(fields[1]!, 0, 23, false);
  const doms = parseCronField(fields[2]!, 1, 31, false);
  const months = parseCronField(fields[3]!, 1, 12, false);
  const dows = parseCronField(fields[4]!, 0, 7, true);
  if (!minutes || !hours || !doms || !months || !dows) {
    return { valid: false, error: 'Cron 表达式字段值或语法不合法', nextRuns: [] };
  }
  const domWild = fields[2] === '*';
  const dowWild = fields[4] === '*';
  const dayMatches = (d: Date) => {
    if (domWild && dowWild) return true;
    if (domWild) return dows.has(d.getDay());
    if (dowWild) return doms.has(d.getDate());
    return doms.has(d.getDate()) || dows.has(d.getDay());
  };

  const out: Date[] = [];
  const cur = new Date(ref.getTime());
  cur.setSeconds(0, 0);
  cur.setMinutes(cur.getMinutes() + 1);
  const limitMs = cur.getTime() + 366 * 24 * 3600 * 1000;

  while (out.length < count && cur.getTime() <= limitMs) {
    if (!months.has(cur.getMonth() + 1)) {
      cur.setMonth(cur.getMonth() + 1, 1);
      cur.setHours(0, 0, 0, 0);
      continue;
    }
    if (!dayMatches(cur)) {
      cur.setDate(cur.getDate() + 1);
      cur.setHours(0, 0, 0, 0);
      continue;
    }
    if (!hours.has(cur.getHours())) {
      cur.setHours(cur.getHours() + 1, 0, 0, 0);
      continue;
    }
    if (minutes.has(cur.getMinutes())) {
      out.push(new Date(cur.getTime()));
    }
    cur.setMinutes(cur.getMinutes() + 1);
  }
  return { valid: true, nextRuns: out };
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
