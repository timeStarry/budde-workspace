import { describe, expect, it } from 'vitest';
import {
  addMindmapChildLine,
  assessMindmapEligibility,
  computeMindmapLayout,
  parseMarkdownToMindmap,
  toggleMindmapTaskLine,
  updateMindmapNodeLine,
} from './mindmapUtils';

describe('mindmapUtils', () => {
  it('allows pure Markdown outlines and blocks complex documents', () => {
    expect(
      assessMindmapEligibility('# 模块\n\n- 要点一\n  - 子项\n- [ ] 待办任务')
    ).toEqual({ eligible: true });

    expect(assessMindmapEligibility('')).toEqual({ eligible: true });
    expect(assessMindmapEligibility('```go\nfmt.Println()\n```').eligible).toBe(false);
    expect(assessMindmapEligibility('| a | b |\n| --- | --- |\n| 1 | 2 |').eligible).toBe(false);
    expect(assessMindmapEligibility('![[01ARZ3NDEKTSV4RRFFQ69G5FAV|display=card]]').eligible).toBe(false);
    expect(assessMindmapEligibility('> [!NOTE]\n> 提示内容').eligible).toBe(false);
    expect(assessMindmapEligibility('<details><summary>a</summary>b</details>').eligible).toBe(false);
    expect(assessMindmapEligibility('字'.repeat(180)).eligible).toBe(false);
  });

  it('parses headings and nested lists into a rooted tree and supports lossless edits', () => {
    const md = [
      '## 架构设计',
      '- 存储层',
      '  - PostgreSQL',
      '  - [ ] 备份校验',
      '## 发布计划',
      '1. 灰度上线',
    ].join('\n');

    const tree = parseMarkdownToMindmap('系统方案', md);
    expect(tree.text).toBe('系统方案');
    expect(tree.children).toHaveLength(2);
    expect(tree.children[0]!.text).toBe('架构设计');
    expect(tree.children[0]!.children[0]!.children).toHaveLength(2);
    expect(tree.children[0]!.children[0]!.children[1]!.checked).toBe(false);

    const toggled = toggleMindmapTaskLine(md, 3);
    expect(toggled).toContain('  - [x] 备份校验');

    const renamed = updateMindmapNodeLine(md, 1, '- ', '数据存储层');
    expect(renamed).toContain('- 数据存储层');

    const added = addMindmapChildLine(md, tree.children[0]!.children[0]!, '缓存层');
    expect(added).toContain('  - 缓存层');

    const layout = computeMindmapLayout(tree, new Set());
    expect(layout.nodes.length).toBe(7);
    expect(layout.edges.length).toBe(6);
  });
});
