import { describe, expect, it } from 'vitest';
import {
  buddeMarked,
  CALLOUT_META,
  decorateCalloutsInDocument,
  MARKDOWN_PURIFY_CONFIG,
  parseCalloutMarker,
  sanitizeCalloutType,
} from './calloutUtils';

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

  it('forbids style and form controls in raw markdown DOMPurify config', () => {
    expect(MARKDOWN_PURIFY_CONFIG.FORBID_TAGS).toEqual(
      expect.arrayContaining(['style', 'form', 'input', 'textarea', 'select', 'button'])
    );
  });

  it('decorates callouts via DOM traversal without touching innerHTML (prevents <br> attribute-breakout mXSS)', () => {
    type MiniNode = {
      nodeType: number;
      tagName?: string;
      textContent: string;
      childNodes: MiniNode[];
      children: MiniNode[];
      firstChild: MiniNode | null;
      firstElementChild: MiniNode | null;
      attrs: Record<string, string>;
      classes: Set<string>;
      classList: { add: (...cls: string[]) => void };
      setAttribute: (k: string, v: string) => void;
      removeChild: (c: MiniNode) => void;
      appendChild: (c: MiniNode) => void;
      remove: () => void;
    };

    const mkText = (text: string): MiniNode => ({
      nodeType: 3,
      textContent: text,
      childNodes: [],
      children: [],
      firstChild: null,
      firstElementChild: null,
      attrs: {},
      classes: new Set(),
      classList: { add: () => {} },
      setAttribute: () => {},
      removeChild: () => {},
      appendChild: () => {},
      remove: () => {},
    });

    const mkEl = (tag: string, children: MiniNode[], attrs: Record<string, string> = {}): MiniNode => {
      const node: MiniNode = {
        nodeType: 1,
        tagName: tag.toUpperCase(),
        childNodes: [...children],
        get children() {
          return this.childNodes.filter((c) => c.nodeType === 1);
        },
        get firstChild() {
          return this.childNodes[0] ?? null;
        },
        get firstElementChild() {
          return this.children[0] ?? null;
        },
        get textContent() {
          return this.childNodes.map((c) => c.textContent).join('');
        },
        set textContent(v: string) {
          this.childNodes = [mkText(v)];
        },
        attrs: { ...attrs },
        classes: new Set(),
        classList: {
          add: (...cls: string[]) => {
            for (const c of cls) node.classes.add(c);
          },
        },
        setAttribute: (k, v) => {
          node.attrs[k] = v;
        },
        removeChild: (c) => {
          const idx = node.childNodes.indexOf(c);
          if (idx >= 0) node.childNodes.splice(idx, 1);
        },
        appendChild: (c) => {
          node.childNodes.push(c);
        },
        remove: () => {},
      };
      // Guard: if code ever reads/writes innerHTML, fail loudly!
      Object.defineProperty(node, 'innerHTML', {
        get() {
          throw new Error('decorateCalloutsInDocument must never read innerHTML');
        },
        set() {
          throw new Error('decorateCalloutsInDocument must never write innerHTML');
        },
      });
      return node;
    };

    // Craft attribute containing literal "<br><img src=x onerror=alert(1)>"
    const evilSpan = mkEl('span', [mkText('safeTitle')], {
      title: 'x<br><img src=x onerror=alert(1)>',
    });
    const bodyStrong = mkEl('strong', [mkText('bold body')]);
    const p = mkEl('p', [mkText('[!NOTE] '), evilSpan, mkText('\nhello '), bodyStrong]);
    const bq = mkEl('blockquote', [p]);
    const fakeDoc = {
      querySelectorAll: () => [bq],
      createTextNode: mkText,
    } as unknown as Document;

    decorateCalloutsInDocument(fakeDoc);

    expect(bq.attrs['data-callout']).toBe('note');
    expect(bq.attrs['data-callout-title']).toBe('safeTitle');
    expect(p.childNodes).toHaveLength(2);
    expect(p.childNodes[0]?.textContent).toBe('hello ');
    expect(p.childNodes[1]?.tagName).toBe('STRONG');
  });
});
