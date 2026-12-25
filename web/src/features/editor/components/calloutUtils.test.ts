import { describe, expect, it } from 'vitest';
import { buddeMarked, CALLOUT_META, parseCalloutMarker, sanitizeCalloutType } from './calloutUtils';

describe('calloutUtils', () => {
  it('sanitizes valid GFM callout types and rejects unknown values', () => {
    expect(sanitizeCalloutType('NOTE')).toBe('note');
    expect(sanitizeCalloutType('warning')).toBe('warning');
    expect(sanitizeCalloutType('Caution')).toBe('caution');
    expect(sanitizeCalloutType('arbitrary')).toBeNull();
    expect(sanitizeCalloutType('')).toBeNull();
    expect(sanitizeCalloutType(null)).toBeNull();
  });

  it('parses default, custom-titled, and multiline callout markers while ignoring plain quotes', () => {
    expect(parseCalloutMarker('[!NOTE]\n附录说明')).toEqual({
      kind: 'note',
      customTitle: '',
      remainder: '附录说明',
    });
    expect(parseCalloutMarker('[!WARNING] 安全边界\n请保持隔离')).toEqual({
      kind: 'warning',
      customTitle: '安全边界',
      remainder: '请保持隔离',
    });
    expect(parseCalloutMarker('[!TIP]')).toEqual({
      kind: 'tip',
      customTitle: '',
      remainder: '',
    });
    expect(parseCalloutMarker('普通引用文字')).toBeNull();
    expect(parseCalloutMarker('[!UNKNOWN] 标题')).toBeNull();
  });

  it('maps every callout kind to a Chinese label and semantic palette tone', () => {
    expect(CALLOUT_META.note).toEqual({ label: '说明', tone: 'blue' });
    expect(CALLOUT_META.tip).toEqual({ label: '提示', tone: 'teal' });
    expect(CALLOUT_META.important).toEqual({ label: '重要', tone: 'purple' });
    expect(CALLOUT_META.warning).toEqual({ label: '注意', tone: 'amber' });
    expect(CALLOUT_META.caution).toEqual({ label: '警告', tone: 'rose' });
  });

  it('emits inert checkbox markers via buddeMarked so sanitization preserves task state', () => {
    const html = buddeMarked.parse('- [x] 已完成\n- [ ] 待完成', { async: false }) as string;
    expect(html).toContain('<span data-budde-cb="1"></span>');
    expect(html).toContain('<span data-budde-cb="0"></span>');
    expect(html).not.toContain('<input');
  });
});
