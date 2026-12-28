import { describe, expect, it } from 'vitest';
import { BlockTypeIcon } from './BlockTypeIcons';
import {
  BLOCK_CONVERT_ITEMS,
  filterSlashCommands,
  normalizeTableCellMarkdown,
  SLASH_COMMAND_ITEMS,
} from './editorCommands';

describe('editorCommands', () => {
  it('returns all categorized commands when query is empty', () => {
    const all = filterSlashCommands('');
    expect(all.length).toBe(SLASH_COMMAND_ITEMS.length);
    expect(all.some((it) => it.group === 'basic')).toBe(true);
    expect(all.some((it) => it.group === 'advanced')).toBe(true);
    expect(BLOCK_CONVERT_ITEMS.length).toBe(10);
  });

  it('uses BlockTypeIcon SVG for every slash command and omits legacy shortGlyph', () => {
    for (const item of SLASH_COMMAND_ITEMS) {
      expect('shortGlyph' in item).toBe(false);
      const el = BlockTypeIcon({ id: item.id });
      expect(el).toBeTruthy();
      expect(el.type).toBe('svg');
    }
  });

  it('filters commands by Chinese label, pinyin alias, English alias, and markdown hint', () => {
    expect(filterSlashCommands('表格').map((it) => it.id)).toContain('table');
    expect(filterSlashCommands('biaoge').map((it) => it.id)).toContain('table');
    expect(filterSlashCommands('todo').map((it) => it.id)).toContain('task');
    expect(filterSlashCommands('h2').map((it) => it.id)).toContain('h2');
    expect(filterSlashCommands('```').map((it) => it.id)).toContain('code');
    expect(filterSlashCommands('有序').map((it) => it.id)).toContain('ol');
    expect(filterSlashCommands('高亮').map((it) => it.id)).toContain('callout');
    expect(filterSlashCommands('不存在的指令xyz')).toHaveLength(0);
  });
});

describe('normalizeTableCellMarkdown', () => {
  it('preserves inline markdown, escapes raw pipes, and collapses newlines to <br>', () => {
    const raw = '  **核心作者** *回流*\n\n配合 `v2` | [看板](https://example.com)  ';
    expect(normalizeTableCellMarkdown(raw)).toBe(
      '**核心作者** *回流*<br>配合 `v2` \\| [看板](https://example.com)'
    );
    expect(normalizeTableCellMarkdown('已转义 \\| 竖线')).toBe('已转义 \\| 竖线');
  });
});
