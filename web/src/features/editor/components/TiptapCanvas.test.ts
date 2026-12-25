import { describe, expect, it } from 'vitest';
import { resolveSpaceAssetUrls } from '../upload/mediaUpload';
import { BuddeImage, BuddeLink, sanitizeAssetRef } from './TiptapCanvas';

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
