import { describe, expect, it } from 'vitest';
import {
  formatApprovalAction,
  formatDeliveryState,
  formatRemoteState,
  formatShareStatus,
  parseCustomHeadersText,
} from './egressUtils';

describe('egressUtils', () => {
  it('formats share statuses accurately', () => {
    expect(formatShareStatus('active')).toEqual({ label: '已启用', tone: 'ok' });
    expect(formatShareStatus('suspended_by_policy').tone).toBe('warn');
    expect(formatShareStatus('revoked').tone).toBe('danger');
  });

  it('formats orthogonal remote x delivery states', () => {
    expect(formatRemoteState('published').label).toBe('远端已发布');
    expect(formatRemoteState('draft').tone).toBe('warn');
    expect(formatDeliveryState('failed').tone).toBe('danger');
    expect(formatDeliveryState('pending').label).toBe('投递中');
  });

  it('formats approval action labels', () => {
    expect(formatApprovalAction('create_share_link')).toContain('公开分享');
    expect(formatApprovalAction('trigger_publish_target')).toContain('外部发布');
  });

  it('parses custom headers text safely', () => {
    expect(parseCustomHeadersText('X-Team: core\nX-Env: staging\n')).toEqual({
      headers: { 'X-Team': 'core', 'X-Env': 'staging' },
    });
    expect(parseCustomHeadersText('invalid-line').error).toBeTruthy();
  });
});
