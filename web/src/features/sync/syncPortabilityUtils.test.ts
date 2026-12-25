import { describe, expect, it } from 'vitest';
import { formatBytes, formatSyncHealth, formatSyncTargetStatus } from './syncPortabilityUtils';

describe('syncPortabilityUtils', () => {
  it('formats sync health states accurately', () => {
    expect(formatSyncHealth('ok')).toEqual({ label: '同步正常', tone: 'ok' });
    expect(formatSyncHealth('auth_error').tone).toBe('danger');
    expect(formatSyncHealth('none').label).toBe('未配置同步');
  });

  it('formats sync target status badges', () => {
    expect(formatSyncTargetStatus('idle').cls).toBe('is-ok');
    expect(formatSyncTargetStatus('auth_error').cls).toBe('is-danger');
  });

  it('formats human readable byte sizes', () => {
    expect(formatBytes(512)).toBe('512 B');
    expect(formatBytes(2048)).toBe('2.0 KiB');
    expect(formatBytes(2 * 1024 * 1024)).toBe('2.00 MiB');
  });
});
