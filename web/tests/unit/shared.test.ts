import { describe, expect, it } from 'vitest';
import { normalizeColorToken } from '../../src/shared/utils/colorToken.ts';
import { sanitizeReturnTo } from '../../src/shared/utils/returnToGuard.ts';
import { normalizeErrorCode, parseApiError } from '../../src/shared/api/errorCodes.ts';

describe('normalizeColorToken', () => {
  it('accepts short and accent-prefixed tokens and falls back to slate', () => {
    expect(normalizeColorToken('blue')).toBe('blue');
    expect(normalizeColorToken('accent-teal')).toBe('teal');
    expect(normalizeColorToken('ACCENT-AMBER')).toBe('amber');
    expect(normalizeColorToken('invalid-hex-#fff')).toBe('slate');
    expect(normalizeColorToken(null)).toBe('slate');
  });
});

describe('sanitizeReturnTo', () => {
  it('preserves safe relative deep links and blocks open redirects', () => {
    expect(sanitizeReturnTo('/w/personal/n/01JQX7?diff=8#intro')).toBe('/w/personal/n/01JQX7?diff=8#intro');
    expect(sanitizeReturnTo('//evil.example.com/phish')).toBe('/');
    expect(sanitizeReturnTo('/\\evil.example.com')).toBe('/');
    expect(sanitizeReturnTo('https://evil.example.com')).toBe('/');
    expect(sanitizeReturnTo('/ok\nheader')).toBe('/');
  });
});

describe('errorCodes', () => {
  it('normalizes legacy aliases and parses nested error envelopes', async () => {
    expect(normalizeErrorCode('TREE_CYCLE_DETECTED')).toBe('ERR_NODE_CYCLE_DETECTED');
    expect(normalizeErrorCode('LIFECYCLE_MIGRATION_REQUIRED')).toBe('ERR_LIFECYCLE_MIGRATION_REQUIRED');
    const res = new Response(
      JSON.stringify({
        error: { code: 'ERR_REVISION_CONFLICT', message: 'conflict', details: { latest_revision: 5 } },
        request_id: '01JQX700000000000000000001',
      }),
      { status: 409, headers: { 'Content-Type': 'application/json' } }
    );
    const parsed = await parseApiError<{ latest_revision: number }>(res);
    expect(parsed.status).toBe(409);
    expect(parsed.code).toBe('ERR_REVISION_CONFLICT');
    expect(parsed.details.latest_revision).toBe(5);
  });
});
