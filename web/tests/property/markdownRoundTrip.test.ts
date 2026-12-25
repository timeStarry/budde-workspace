import { describe, expect, it } from 'vitest';
import fc from 'fast-check';
import {
  enforceUniqueOriginBlockIds,
  joinBlocksSafely,
  normalizeLF,
  parseTopLevelBlocks,
  serializeDirtyBlocks,
  toggleTaskCheckboxInMarkdown,
  updateArtifactEmbedHeightInMarkdown,
} from '../../src/features/editor/ast/canonicalBridge';
import { runSyntaxPreflight } from '../../src/features/editor/ast/syntaxPreflight';

const ULID_A = '01JFQ8X2K9M4N5P6Q7R8S9T0VW';
const ULID_B = '01JFQ8X2K9M4N5P6Q7R8S9T0VX';

const COMPOSITE_DOC = `---
title: Composite Spec
custom_unknown: keep-me
# preserved comment
---

# Architecture Overview

Intro paragraph with [[${ULID_A}|Design Doc]] and inline $E = mc^2$ plus price \\$100.

> [!WARNING] Security Boundary
> Keep sandbox scripts isolated.

| Column A | Column B | Column C |
| :---     | :---:    | ---:     |
| left     | center   |    right |

- [ ] Task one
- [x] Task two
  - [ ] Nested task three

\`\`\`mermaid
graph LR
  A --> B
\`\`\`

$$
\\int_0^1 x^2 dx = \\frac{1}{3}
$$

![[${ULID_B}|display=card,height=480,custom=1]]

<details>
<summary>Raw HTML</summary>
<p>Preserved verbatim.</p>
</details>

<!-- budde:children depth=2 -->

[spec-ref]: https://example.com/spec "Spec"
[^1]: Preserved footnote definition.
`;

const FIXTURES: string[] = [
  COMPOSITE_DOC,
  'Simple paragraph.\n',
  '# H1\n\nPara 1.\n\n\nPara 2.\n',
  '~~~ts title="demo.ts"\nconst x = 1;\n~~~\n',
  '---\nkey: val\n---\n\nBody text.\n',
  'Para before rule.\n\n---\n\nPara after rule.\n',
  '[[01JFQ8X2K9M4N5P6Q7R8S9T0VW]]\n',
  '![[01JFQ8X2K9M4N5P6Q7R8S9T0VX|display=card,height=320]]\n',
  '- item a\n* item b\n+ item c\n',
  '1. first\n2. second\n',
  '> [!NOTE]\n> Callout body.\n',
  '> [!TIP] Custom Title\n> Tip body.\n',
  '> [!IMPORTANT]\n> Important.\n',
  '> [!CAUTION]\n> Caution.\n',
  '> plain quote\n',
  '$$a + b = c$$\n',
  '| a | b |\n| - | - |\n| 1 | 2 |\n',
  '[r1]: https://example.com\n\nUse [link][r1].\n',
  '[^n1]: Footnote text.\n',
  'Escaped \\$50 and \\$60 stay text.\n',
];

describe('Lossless Markdown AST bridge (Spike 1)', () => {
  it('achieves 10x zero-edit byte identity on 20+ composite GFM fixtures', () => {
    for (const fixture of FIXTURES) {
      let current = normalizeLF(fixture);
      for (let i = 0; i < 10; i++) {
        const parsed = parseTopLevelBlocks(current);
        const next = serializeDirtyBlocks(parsed.blocks, parsed.spanMap, parsed.trailingNewline);
        expect(next).toBe(current);
        current = next;
      }
    }
  });

  it('preserves Frontmatter, tables, raw HTML, and ref defs on single-paragraph edit', () => {
    const parsed = parseTopLevelBlocks(COMPOSITE_DOC);
    const paraIdx = parsed.blocks.findIndex((b) => b.kind === 'paragraph');
    expect(paraIdx).toBeGreaterThan(-1);
    const updated = parsed.blocks.map((b, idx) =>
      idx === paraIdx ? { ...b, rawSlice: 'Modified single paragraph only.' } : b
    );
    const out = serializeDirtyBlocks(updated, parsed.spanMap, parsed.trailingNewline);
    expect(out).toContain('Modified single paragraph only.');
    expect(out).toContain('custom_unknown: keep-me\n# preserved comment');
    expect(out).toContain('| :---     | :---:    | ---:     |');
    expect(out).toContain('<details>\n<summary>Raw HTML</summary>\n<p>Preserved verbatim.</p>\n</details>');
    expect(out).toContain('[spec-ref]: https://example.com/spec "Spec"');
    expect(out).toContain('[^1]: Preserved footnote definition.');
  });

  it('toggles task checkbox via exact single-line slice splice', () => {
    const md = '- [ ] First\n- [x] Second\n  - [ ] Nested\n';
    const toggled = toggleTaskCheckboxInMarkdown(md, 0);
    expect(toggled).toBe('- [x] First\n- [x] Second\n  - [ ] Nested\n');
    expect(toggleTaskCheckboxInMarkdown(toggled, 1)).toBe('- [x] First\n- [ ] Second\n  - [ ] Nested\n');
  });

  it('updates only height inside artifact embed preserving unknown params', () => {
    const md = `Intro\n![[${ULID_B}|display=card,height=480,custom=1]]\nOutro`;
    expect(updateArtifactEmbedHeightInMarkdown(md, ULID_B, 720)).toBe(
      `Intro\n![[${ULID_B}|display=card,height=720,custom=1]]\nOutro`
    );
    expect(updateArtifactEmbedHeightInMarkdown(md, ULID_B, 9999)).toContain('height=1600');
    expect(updateArtifactEmbedHeightInMarkdown(md, ULID_B, 50)).toContain('height=180');
  });

  it('clears duplicate originBlockIds on split/paste and prevents Setext h2 corruption', () => {
    const parsed = parseTopLevelBlocks('Hello paragraph\n\n---\n\nTail\n');
    const first = parsed.blocks[0]!;
    const dupBlocks = enforceUniqueOriginBlockIds([first, { ...first, rawSlice: 'Split part' }]);
    expect(dupBlocks[0]?.originBlockId).toBeNull();
    expect(dupBlocks[1]?.originBlockId).toBeNull();

    const sep = joinBlocksSafely(
      { ...first, kind: 'paragraph', rawSlice: 'Text' },
      { ...first, kind: 'thematic_break', rawSlice: '---', leadingGap: '\n' },
      true
    );
    expect(sep).toBe('\n\n');
  });

  it('property-tests zero-edit round-trip identity across random block compositions', () => {
    const blockArb = fc.constantFrom(
      '# Heading',
      'Plain paragraph with **bold** and `code`.',
      '- [ ] Todo item\n- [x] Done item',
      '> [!NOTE]\n> Callout text.',
      '```ts\nconst a = 1;\n```',
      '| A | B |\n| - | - |\n| 1 | 2 |',
      '---',
      '<details><summary>s</summary>body</details>'
    );
    fc.assert(
      fc.property(fc.array(blockArb, { minLength: 1, maxLength: 12 }), (blocks) => {
        const doc = blocks.join('\n\n') + '\n';
        const parsed = parseTopLevelBlocks(doc);
        const out = serializeDirtyBlocks(parsed.blocks, parsed.spanMap, parsed.trailingNewline);
        expect(out).toBe(doc);
      }),
      { numRuns: 50 }
    );
  });

  it('isolates unclosed frontmatter and unclosed code fences without swallowing trailing paragraphs', () => {
    const unclosedFence = 'Para 1\n\n```ts\nconst x = 1;\n\nPara 2 survives\n';
    const res = runSyntaxPreflight(unclosedFence);
    expect(res.ok).toBe(false);
    expect(res.issues[0]?.kind).toBe('unclosed_fence');
    expect(res.segments.some((s) => s.kind === 'normal' && s.rawSlice.includes('Para 2 survives'))).toBe(true);

    const unclosedFM = '---\ntitle: Oops\n\nTrailing paragraph stays visible.\n';
    const fmRes = runSyntaxPreflight(unclosedFM);
    expect(fmRes.ok).toBe(false);
    expect(fmRes.issues[0]?.kind).toBe('unclosed_frontmatter');
    expect(fmRes.segments.some((s) => s.kind === 'normal' && s.rawSlice.includes('Trailing paragraph'))).toBe(true);
  });
});
