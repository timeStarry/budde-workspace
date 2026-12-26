import { describe, expect, it } from 'vitest';
import {
  formatDriverLabel,
  formatRetentionKeepLast,
  formatSchedulePreset,
  previewCronNextRuns,
  suggestPolicySubPath,
} from './syncPortabilityUtils';

describe('syncPortabilityUtils', () => {
  it('formats schedule presets and cron expressions cleanly', () => {
    expect(formatSchedulePreset('on_change')).toBe('变更后自动同步');
    expect(formatSchedulePreset('on_change', 180)).toBe('变更后自动同步（防抖 3 分钟）');
    expect(formatSchedulePreset('cron', 30, '0 */6 * * *')).toBe('Cron 定时（0 */6 * * *）');
    expect(formatSchedulePreset('every_6h')).toBe('每 6 小时');
    expect(formatSchedulePreset('daily_03')).toBe('每天 03:00');
    expect(formatSchedulePreset('weekly_sun_03')).toBe('每周日 03:00');
    expect(formatSchedulePreset('manual')).toBe('仅手动');
  });

  it('validates 5-field cron expressions and previews upcoming run times', () => {
    const ref = new Date(2026, 11, 27, 10, 15, 0, 0);
    const res = previewCronNextRuns('0 */6 * * *', 3, ref);
    expect(res.valid).toBe(true);
    expect(res.nextRuns).toHaveLength(3);
    expect(res.nextRuns[0]?.getHours()).toBe(12);
    expect(res.nextRuns[1]?.getHours()).toBe(18);
    expect(res.nextRuns[2]?.getHours()).toBe(0);

    expect(previewCronNextRuns('bad cron').valid).toBe(false);
    expect(previewCronNextRuns('60 * * * *').valid).toBe(false);
  });

  it('formats retention keep last', () => {
    expect(formatRetentionKeepLast(0)).toBe('全部保留');
    expect(formatRetentionKeepLast(7)).toBe('保留最近 7 份');
    expect(formatRetentionKeepLast(30)).toBe('保留最近 30 份');
  });

  it('formats driver labels', () => {
    expect(formatDriverLabel('local_fs')).toBe('本地目录');
    expect(formatDriverLabel('s3_compatible')).toBe('S3 兼容存储');
  });

  it('suggests isolated policy sub-paths', () => {
    expect(suggestPolicySubPath('full_snapshot')).toBe('snapshots');
    expect(suggestPolicySubPath('readable_mirror')).toBe('mirror');
    expect(suggestPolicySubPath('readable_mirror', '/tech-docs/')).toBe('mirror/tech-docs');
  });
});
