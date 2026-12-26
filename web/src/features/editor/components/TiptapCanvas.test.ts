import { describe, expect, it } from 'vitest';
import { resolveSpaceAssetUrls } from '../upload/mediaUpload';
import { DetailsBlock } from './ToggleBlockNode';
import { BuddeImage, BuddeLink, htmlToMarkdown, sanitizeAssetRef } from './TiptapCanvas';

const HASH_JPG = 'a'.repeat(64);
const HASH_WEBP = 'b'.repeat(64);
const HASH_PDF = 'c'.repeat(64);
const SPACE_ID = '01TESTSPACE000000000000000';

describe('Tiptap asset ref preservation', () => {
  it('preserves canonical .jpg, .webp, and .pdf refs in data-budde-asset-ref', () => {
    const html = [
      `<img alt="photo" src="assets/aa/${HASH_JPG}.jpg">`,
      `<img alt="banner" src="assets/bb/${HASH_WEBP}.webp">`,
      `<a href="assets/cc/${HASH_PDF}.pdf">Report</a>`,
    ].join('\n');

    const resolved = resolveSpaceAssetUrls(html, SPACE_ID);

    expect(resolved).toContain(`src="/api/v1/spaces/${SPACE_ID}/media/by-hash/${HASH_JPG}"`);
    expect(resolved).toContain(`data-budde-asset-ref="assets/aa/${HASH_JPG}.jpg"`);
    expect(resolved).toContain(`src="/api/v1/spaces/${SPACE_ID}/media/by-hash/${HASH_WEBP}"`);
    expect(resolved).toContain(`data-budde-asset-ref="assets/bb/${HASH_WEBP}.webp"`);
    expect(resolved).toContain(`href="/api/v1/spaces/${SPACE_ID}/media/by-hash/${HASH_PDF}"`);
    expect(resolved).toContain(`data-budde-asset-ref="assets/cc/${HASH_PDF}.pdf"`);
    expect(resolved).not.toContain('.png');
  });

  it('declares data-budde-asset-ref in BuddeImage and BuddeLink ProseMirror schemas', () => {
    expect(typeof BuddeImage.config.addAttributes).toBe('function');
    expect(typeof BuddeLink.config.addAttributes).toBe('function');

    const imgAttrs = (BuddeImage.config.addAttributes as () => Record<string, unknown>).call({
      parent: () => ({}),
    });
    const linkAttrs = (BuddeLink.config.addAttributes as () => Record<string, unknown>).call({
      parent: () => ({}),
    });

    expect(imgAttrs).toHaveProperty('data-budde-asset-ref');
    expect(linkAttrs).toHaveProperty('data-budde-asset-ref');
  });

  it('strictly validates canonical asset refs and rejects unsafe schemes or traversal', () => {
    expect(sanitizeAssetRef(`assets/aa/${HASH_JPG}.jpg`)).toBe(`assets/aa/${HASH_JPG}.jpg`);
    expect(sanitizeAssetRef(`assets/bb/${HASH_WEBP}.webp`)).toBe(`assets/bb/${HASH_WEBP}.webp`);
    expect(sanitizeAssetRef(`assets/cc/${HASH_PDF}.pdf`)).toBe(`assets/cc/${HASH_PDF}.pdf`);
    expect(sanitizeAssetRef('javascript:alert(1)')).toBeNull();
    expect(sanitizeAssetRef('https://evil.example/x.png')).toBeNull();
    expect(sanitizeAssetRef('../escape/file.png')).toBeNull();
    expect(sanitizeAssetRef('')).toBeNull();
    expect(sanitizeAssetRef(null)).toBeNull();
  });
});

describe('htmlToMarkdown unified document serialization', () => {
  it('ToggleBlock renderHTML places block content inside div.wb-toggle-content, not summary', () => {
    const render = DetailsBlock.config.renderHTML as unknown as (args: {
      HTMLAttributes: Record<string, unknown>;
      node: { attrs: Record<string, unknown> };
    }) => unknown[];
    const spec = render({ HTMLAttributes: {}, node: { attrs: { summary: '展开详情' } } });
    expect(spec[0]).toBe('details');
    expect((spec[1] as Record<string, unknown>)['data-summary']).toBe('展开详情');
    expect(spec[2]).toEqual(['div', { class: 'wb-toggle-content' }, 0]);
  });

  it('serializes h5/h6 headings, fenced code languages, toggle blocks, and artifact embeds cleanly', () => {
    type FakeNode = {
      nodeType: number;
      textContent: string;
      tagName?: string;
      attrs?: Record<string, string>;
      childNodes: FakeNode[];
      parentElement: FakeNode | null;
      getAttribute?: (name: string) => string | null;
      querySelector?: (sel: string) => FakeNode | null;
      className?: string;
    };
    const mkText = (t: string): FakeNode => ({
      nodeType: 3,
      textContent: t,
      childNodes: [],
      parentElement: null,
    });
    const mkEl = (
      tag: string,
      attrs: Record<string, string>,
      children: FakeNode[]
    ): FakeNode => {
      const el: FakeNode = {
        nodeType: 1,
        tagName: tag.toUpperCase(),
        attrs,
        className: attrs.class ?? '',
        childNodes: children,
        parentElement: null,
        get textContent() {
          return children.map((c) => c.textContent).join('');
        },
        getAttribute: (name: string) => attrs[name] ?? null,
        querySelector: (sel: string) => {
          if (sel === ':scope > summary') {
            return children.find((c) => c.tagName === 'SUMMARY') ?? null;
          }
          if (sel === 'code') {
            return children.find((c) => c.tagName === 'CODE') ?? null;
          }
          return null;
        },
      };
      for (const c of children) c.parentElement = el;
      return el;
    };

    const body = mkEl('body', {}, [
      mkEl('h5', {}, [mkText('Level Five')]),
      mkEl('h6', {}, [mkText('Level Six')]),
      mkEl('pre', {}, [mkEl('code', { class: 'language-go' }, [mkText('fmt.Println("hi")')])]),
      mkEl('details', { 'data-summary': '展开详情' }, [
        mkEl('div', { class: 'wb-toggle-content' }, [mkEl('p', {}, [mkText('内部内容')])]),
      ]),
      mkEl('div', { 'data-budde-artifact-embed': '01ARZ3NDEKTSV4RRFFQ69G5FAV', 'data-height': '480' }, []),
      mkEl('p', {}, [mkText('Token: '), mkEl('span', { 'data-budde-secret': 'cf-api-token' }, [])]),
      mkEl('p', {}, [
        mkText('See '),
        mkEl('span', { 'data-budde-wikilink': '01ARZ3NDEKTSV4RRFFQ69G5FAV', 'data-budde-alias': '架构说明' }, []),
        mkText(' and '),
        mkEl('span', { 'data-budde-wikilink': '01ARZ3NDEKTSV4RRFFQ69G5FAV', 'data-budde-anchor': 'overview', 'data-budde-alias': '总览' }, []),
      ]),
    ]);

    const prevNode = (globalThis as { Node?: unknown }).Node;
    const prevDOMParser = (globalThis as { DOMParser?: unknown }).DOMParser;
    (globalThis as { Node?: unknown }).Node = class {
      static TEXT_NODE = 3;
      static ELEMENT_NODE = 1;
    };
    (globalThis as { DOMParser?: unknown }).DOMParser = class {
      parseFromString() {
        return { body };
      }
    };
    let md = '';
    try {
      md = htmlToMarkdown('<ignored/>');
    } finally {
      (globalThis as { Node?: unknown }).Node = prevNode;
      (globalThis as { DOMParser?: unknown }).DOMParser = prevDOMParser;
    }
    expect(md).toContain('##### Level Five\n\n');
    expect(md).toContain('###### Level Six\n\n');
    expect(md).toContain('```go\nfmt.Println("hi")\n```\n\n');
    expect(md).toContain('<details>\n<summary>展开详情</summary>\n\n内部内容\n\n</details>\n\n');
    expect(md).toContain('![[01ARZ3NDEKTSV4RRFFQ69G5FAV|display=card,height=480]]');
    expect(md).toContain('Token: {{secret:cf-api-token}}');
    expect(md).toContain('See [[01ARZ3NDEKTSV4RRFFQ69G5FAV|架构说明]] and [[01ARZ3NDEKTSV4RRFFQ69G5FAV#overview|总览]]');
  });
});
