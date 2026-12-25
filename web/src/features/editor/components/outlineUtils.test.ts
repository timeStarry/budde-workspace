import { describe, expect, it } from 'vitest';
import { extractOutlineHeadings } from './outlineUtils';

describe('extractOutlineHeadings', () => {
  it('extracts H1-H4 headings and skips fenced code blocks', () => {
    const md = [
      '# 总体架构',
      '正文内容',
      '```markdown',
      '# 不是标题',
      '## 也不是标题',
      '```',
      '## 核心设计',
      '### `data_model` 与索引',
      '#### 边界条件',
      '##### 忽略五级标题',
    ].join('\n');

    const headings = extractOutlineHeadings(md);
    expect(headings).toEqual([
      { level: 1, text: '总体架构', index: 0, line: 1 },
      { level: 2, text: '核心设计', index: 1, line: 7 },
      { level: 3, text: 'data_model 与索引', index: 2, line: 8 },
      { level: 4, text: '边界条件', index: 3, line: 9 },
    ]);
  });

  it('handles tilde fences and trailing closing hashes', () => {
    const md = ['~~~sh', '# comment', '~~~', '## 安装步骤 ##'].join('\n');
    expect(extractOutlineHeadings(md)).toEqual([
      { level: 2, text: '安装步骤', index: 0, line: 4 },
    ]);
  });

  it('returns empty array for blank content', () => {
    expect(extractOutlineHeadings('')).toEqual([]);
  });
});
