import { describe, expect, it } from 'vitest';
import { buildCleanMarkdownExport } from './exportUtils';
import { COVER_GRADIENTS, resolveCoverAssetUrl, resolveCoverGradientCss } from '../../../shared/ui/DocIcon';
import { filterSlashCommands } from './editorCommands';

describe('unified document helpers', () => {
  it('exports clean markdown without frontmatter by default', () => {
    const out = buildCleanMarkdownExport({
      title: 'My Spec',
      markdown: '# Heading\n\nBody text.',
      docType: 'spec',
      tags: ['arch'],
      createdAt: '2026-12-26T00:00:00Z',
      includeFrontmatter: false,
    });
    expect(out).toBe('# Heading\n\nBody text.\n');
    expect(out).not.toContain('doc_type:');
  });

  it('includes YAML frontmatter when requested', () => {
    const out = buildCleanMarkdownExport({
      title: 'My Spec',
      markdown: 'Hello',
      docType: 'spec',
      tags: ['arch', 'v2'],
      createdAt: '2026-12-26T00:00:00Z',
      includeFrontmatter: true,
    });
    expect(out).toContain('---');
    expect(out).toContain('doc_type: spec');
    expect(out).toContain('tags: ["arch", "v2"]');
    expect(out).toContain('Hello');
  });

  it('resolves cover gradients and asset URLs safely', () => {
    expect(COVER_GRADIENTS.length).toBeGreaterThanOrEqual(8);
    expect(resolveCoverGradientCss('forest')).toContain('linear-gradient');
    const sha = 'ab'.repeat(32);
    expect(
      resolveCoverAssetUrl('sp1', { type: 'asset', asset_ref: `assets/ab/${sha}.png` })
    ).toBe(`/api/v1/spaces/sp1/media/by-hash/${sha}`);
    expect(
      resolveCoverAssetUrl('sp1', { type: 'asset', asset_ref: 'https://evil.example/a.png' })
    ).toBeNull();
  });

  it('exposes toggle and artifact embed slash commands', () => {
    expect(filterSlashCommands('toggle').some((it) => it.id === 'toggle')).toBe(true);
    expect(filterSlashCommands('折叠').some((it) => it.id === 'toggle')).toBe(true);
    expect(filterSlashCommands('embed').some((it) => it.id === 'artifact')).toBe(true);
  });
});
