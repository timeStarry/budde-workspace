import { describe, expect, it, vi } from 'vitest';
import { normalizeColorToken } from '../../src/shared/utils/colorToken.ts';
import { sanitizeReturnTo } from '../../src/shared/utils/returnToGuard.ts';
import { normalizeErrorCode, parseApiError } from '../../src/shared/api/errorCodes.ts';
import { escapeStack } from '../../src/shared/ui/escapeStack.ts';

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

describe('escapeStack', () => {
  it('dismisses strictly from L1 to L6 without penetrating lower layers', () => {
    const order: string[] = [];
    const pop6 = escapeStack.push('drawer', 6, () => order.push('L6'));
    const pop4 = escapeStack.push('dialog', 4, () => order.push('L4'));
    const pop1 = escapeStack.push('popup', 1, () => order.push('L1'));
    const pop2 = escapeStack.push('menu', 2, () => order.push('L2'));
    const pop5 = escapeStack.push('diff', 5, () => order.push('L5'));
    const pop3 = escapeStack.push('fullscreen', 3, () => order.push('L3'));

    const spy = vi.fn();
    expect(escapeStack.isTop('dialog')).toBe(false);
    expect(escapeStack.isTop('popup')).toBe(true);

    escapeStack.dismissTop();
    expect(order).toEqual(['L1']);
    pop1();

    escapeStack.dismissTop();
    expect(order).toEqual(['L1', 'L2']);
    pop2();

    escapeStack.dismissTop();
    expect(order).toEqual(['L1', 'L2', 'L3']);
    pop3();

    escapeStack.dismissTop();
    expect(order).toEqual(['L1', 'L2', 'L3', 'L4']);
    pop4();

    escapeStack.dismissTop();
    expect(order).toEqual(['L1', 'L2', 'L3', 'L4', 'L5']);
    pop5();

    escapeStack.dismissTop();
    expect(order).toEqual(['L1', 'L2', 'L3', 'L4', 'L5', 'L6']);
    pop6();

    expect(escapeStack.dismissTop()).toBe(false);
    expect(spy).not.toHaveBeenCalled();
  });
});
