import { describe, expect, it } from 'vitest';
import { findScrollableFlexViolations } from '../../scripts/layout-guard.mjs';

describe('layout-guard findScrollableFlexViolations', () => {
  it('rejects CSS flex-column with overflow-y: auto', () => {
    const css = `.bad {\n  display: flex;\n  flex-direction: column;\n  max-height: 280px;\n  overflow-y: auto;\n}`;
    const res = findScrollableFlexViolations('src/app/bad.css', css);
    expect(res).toHaveLength(1);
    expect(res[0]).toContain('.bad');
    expect(res[0]).toContain('wb-scroll-stack');
  });

  it('accepts CSS Grid scroll stack with explicit grid-template-columns', () => {
    const css = `.good {\n  display: grid;\n  grid-template-columns: minmax(0, 1fr);\n  grid-auto-rows: max-content;\n  align-content: start;\n  overflow-y: auto;\n}`;
    expect(findScrollableFlexViolations('src/app/good.css', css)).toEqual([]);
  });

  it('rejects CSS Grid scroll stack missing grid-template-columns', () => {
    const css = `.bad-grid {\n  display: grid;\n  overflow-y: auto;\n}`;
    const res = findScrollableFlexViolations('src/app/bad.css', css);
    expect(res).toHaveLength(1);
    expect(res[0]).toContain('grid-template-columns');
  });

  it('rejects TSX inline scrollable flex-column', () => {
    const tsx = `<div style={{ display: 'flex', flexDirection: 'column', gap: '6px', maxHeight: '280px', overflowY: 'auto' }} />`;
    const res = findScrollableFlexViolations('src/features/demo.tsx', tsx);
    expect(res).toHaveLength(1);
    expect(res[0]).toContain('wb-scroll-stack');
  });

  it('allows explicit escape hatch comments', () => {
    const css = `/* allow-flex-scroll: virtualized spacer */\n.ok { display: flex; flex-direction: column; overflow-y: auto; }`;
    expect(findScrollableFlexViolations('src/app/ok.css', css)).toEqual([]);
    const tsx = `{/* allow-flex-scroll: intentional */}\n<div style={{ display: 'flex', flexDirection: 'column', overflowY: 'auto' }} />`;
    expect(findScrollableFlexViolations('src/features/ok.tsx', tsx)).toEqual([]);
  });
});
