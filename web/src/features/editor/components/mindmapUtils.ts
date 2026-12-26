export type MindmapNodeKind = 'root' | 'heading' | 'bullet' | 'ordered' | 'task' | 'note';

export interface MindmapNode {
  id: string;
  text: string;
  kind: MindmapNodeKind;
  depth: number;
  lineIndex: number; // -1 for root (document title)
  prefix: string;
  indent: number;
  headingLevel?: number;
  checked?: boolean;
  subtreeEndLine: number; // inclusive line index of last descendant
  children: MindmapNode[];
}

export interface MindmapEligibility {
  eligible: boolean;
  reason?: string;
}

export interface PositionedMindmapNode {
  node: MindmapNode;
  x: number;
  y: number;
  width: number;
  height: number;
  branchIndex: number; // -1 for root, 0..5 for subtrees
  hiddenCount: number;
  parentPos?: { x: number; y: number; width: number; height: number };
}

export interface MindmapEdge {
  id: string;
  d: string;
  branchIndex: number;
}

export interface MindmapLayout {
  nodes: PositionedMindmapNode[];
  edges: MindmapEdge[];
  minX: number;
  minY: number;
  maxX: number;
  maxY: number;
}

const HEADING_RE = /^(#{1,6})[ \t]+(.*)$/;
const TASK_RE = /^([ \t]*)([-*+])[ \t]+\[([ xX])\][ \t]+(.*)$/;
const BULLET_RE = /^([ \t]*)([-*+])[ \t]+(.*)$/;
const ORDERED_RE = /^([ \t]*)(\d+\.)[ \t]+(.*)$/;
const EMBED_RE = /^!\[\[/;
const IMAGE_RE = /!\[[^\]]*\]\([^)]+\)/;
const TABLE_SEP_RE = /^\|?[ \t]*:?-{3,}:?[ \t]*(\|[ \t]*:?-{3,}:?[ \t]*)+\|?[ \t]*$/;
const HTML_BLOCK_RE = /^<(details|summary|iframe|table|div|script|style)\b/i;

/**
 * Pure Markdown outline eligibility check for Mubu-style Document <-> Mindmap view.
 * Allows headings, nested bullet/ordered/task lists, and short plain-text notes.
 */
export function assessMindmapEligibility(md: string): MindmapEligibility {
  const lines = (md || '').replace(/\r\n/g, '\n').split('\n');
  for (let i = 0; i < lines.length; i++) {
    const raw = lines[i] ?? '';
    const trimmed = raw.trim();
    if (!trimmed) continue;

    if (/^(`{3,}|~{3,})/.test(trimmed)) {
      return { eligible: false, reason: '包含代码块或图表，仅纯大纲文档支持思维导图视图' };
    }
    if (EMBED_RE.test(trimmed)) {
      return { eligible: false, reason: '包含嵌入沙箱组件，仅纯大纲文档支持思维导图视图' };
    }
    if (HTML_BLOCK_RE.test(trimmed)) {
      return { eligible: false, reason: '包含折叠块或 HTML 结构，仅纯大纲文档支持思维导图视图' };
    }
    if (trimmed.startsWith('>')) {
      return { eligible: false, reason: '包含引用或提示高亮块，仅纯大纲文档支持思维导图视图' };
    }
    if (TABLE_SEP_RE.test(trimmed) || (trimmed.startsWith('|') && trimmed.endsWith('|') && trimmed.split('|').length >= 4)) {
      return { eligible: false, reason: '包含表格，仅纯大纲文档支持思维导图视图' };
    }
    if (IMAGE_RE.test(trimmed)) {
      return { eligible: false, reason: '包含图片，仅纯大纲文档支持思维导图视图' };
    }
    if (/^(-{3,}|\*{3,}|_{3,})$/.test(trimmed)) {
      continue;
    }
    if (HEADING_RE.test(raw) || TASK_RE.test(raw) || BULLET_RE.test(raw) || ORDERED_RE.test(raw)) {
      continue;
    }
    if (trimmed.length > 160) {
      return { eligible: false, reason: '包含长段落正文，仅纯大纲文档支持思维导图视图' };
    }
  }
  return { eligible: true };
}

function measureIndentWidth(ws: string): number {
  let w = 0;
  for (const ch of ws) w += ch === '\t' ? 2 : 1;
  return w;
}

function stripInlineMarks(text: string): string {
  return text
    .replace(/\*\*([^*]+)\*\*/g, '$1')
    .replace(/\*([^*]+)\*/g, '$1')
    .replace(/~~([^~]+)~~/g, '$1')
    .replace(/`([^`]+)`/g, '$1')
    .replace(/\[([^\]]+)\]\([^)]+\)/g, '$1')
    .trim();
}

export function parseMarkdownToMindmap(title: string, md: string): MindmapNode {
  const lines = (md || '').replace(/\r\n/g, '\n').split('\n');
  const root: MindmapNode = {
    id: 'root',
    text: (title || '').trim() || '无标题文档',
    kind: 'root',
    depth: 0,
    lineIndex: -1,
    prefix: '',
    indent: -1,
    headingLevel: 0,
    subtreeEndLine: Math.max(0, lines.length - 1),
    children: [],
  };

  const headingStack: MindmapNode[] = [root];
  let listStack: MindmapNode[] = [];

  for (let i = 0; i < lines.length; i++) {
    const raw = lines[i] ?? '';
    const trimmed = raw.trim();
    if (!trimmed || /^(-{3,}|\*{3,}|_{3,})$/.test(trimmed)) continue;

    const hm = HEADING_RE.exec(raw);
    if (hm) {
      const level = hm[1]!.length;
      while (headingStack.length > 1 && (headingStack[headingStack.length - 1]!.headingLevel ?? 0) >= level) {
        headingStack.pop();
      }
      const parent = headingStack[headingStack.length - 1]!;
      const node: MindmapNode = {
        id: `ln-${i}`,
        text: stripInlineMarks(hm[2] ?? '') || '未命名标题',
        kind: 'heading',
        depth: parent.depth + 1,
        lineIndex: i,
        prefix: `${hm[1]!} `,
        indent: 0,
        headingLevel: level,
        subtreeEndLine: i,
        children: [],
      };
      parent.children.push(node);
      headingStack.push(node);
      listStack = [];
      continue;
    }

    const tm = TASK_RE.exec(raw);
    if (tm) {
      const indent = measureIndentWidth(tm[1] ?? '');
      const checked = (tm[3] ?? ' ').toLowerCase() === 'x';
      while (listStack.length > 0 && listStack[listStack.length - 1]!.indent >= indent) {
        listStack.pop();
      }
      const parent = listStack[listStack.length - 1] ?? headingStack[headingStack.length - 1]!;
      const node: MindmapNode = {
        id: `ln-${i}`,
        text: stripInlineMarks(tm[4] ?? '') || '待办事项',
        kind: 'task',
        depth: parent.depth + 1,
        lineIndex: i,
        prefix: `${tm[1] ?? ''}${tm[2]!} [${checked ? 'x' : ' '}] `,
        indent,
        checked,
        subtreeEndLine: i,
        children: [],
      };
      parent.children.push(node);
      listStack.push(node);
      continue;
    }

    const bm = BULLET_RE.exec(raw);
    if (bm) {
      const indent = measureIndentWidth(bm[1] ?? '');
      while (listStack.length > 0 && listStack[listStack.length - 1]!.indent >= indent) {
        listStack.pop();
      }
      const parent = listStack[listStack.length - 1] ?? headingStack[headingStack.length - 1]!;
      const node: MindmapNode = {
        id: `ln-${i}`,
        text: stripInlineMarks(bm[3] ?? '') || '空节点',
        kind: 'bullet',
        depth: parent.depth + 1,
        lineIndex: i,
        prefix: `${bm[1] ?? ''}${bm[2]!} `,
        indent,
        subtreeEndLine: i,
        children: [],
      };
      parent.children.push(node);
      listStack.push(node);
      continue;
    }

    const om = ORDERED_RE.exec(raw);
    if (om) {
      const indent = measureIndentWidth(om[1] ?? '');
      while (listStack.length > 0 && listStack[listStack.length - 1]!.indent >= indent) {
        listStack.pop();
      }
      const parent = listStack[listStack.length - 1] ?? headingStack[headingStack.length - 1]!;
      const node: MindmapNode = {
        id: `ln-${i}`,
        text: stripInlineMarks(om[3] ?? '') || '空节点',
        kind: 'ordered',
        depth: parent.depth + 1,
        lineIndex: i,
        prefix: `${om[1] ?? ''}${om[2]!} `,
        indent,
        subtreeEndLine: i,
        children: [],
      };
      parent.children.push(node);
      listStack.push(node);
      continue;
    }

    // Short plain-text note attaches cleanly to the current heading or list node.
    const parent = listStack[listStack.length - 1] ?? headingStack[headingStack.length - 1]!;
    const node: MindmapNode = {
      id: `ln-${i}`,
      text: stripInlineMarks(trimmed),
      kind: 'note',
      depth: parent.depth + 1,
      lineIndex: i,
      prefix: '',
      indent: parent.kind === 'bullet' || parent.kind === 'ordered' || parent.kind === 'task' ? parent.indent + 2 : 0,
      subtreeEndLine: i,
      children: [],
    };
    parent.children.push(node);
  }

  const computeEnd = (n: MindmapNode): number => {
    let maxLine = n.lineIndex;
    for (const c of n.children) {
      maxLine = Math.max(maxLine, computeEnd(c));
    }
    n.subtreeEndLine = maxLine;
    return maxLine;
  };
  computeEnd(root);
  return root;
}

export function updateMindmapNodeLine(md: string, lineIndex: number, prefix: string, newText: string): string {
  const lines = (md || '').replace(/\r\n/g, '\n').split('\n');
  if (lineIndex < 0 || lineIndex >= lines.length) return md;
  const clean = newText.replace(/\r?\n/g, ' ').trim();
  lines[lineIndex] = `${prefix}${clean}`;
  return lines.join('\n');
}

export function toggleMindmapTaskLine(md: string, lineIndex: number): string {
  const lines = (md || '').replace(/\r\n/g, '\n').split('\n');
  if (lineIndex < 0 || lineIndex >= lines.length) return md;
  const m = TASK_RE.exec(lines[lineIndex] ?? '');
  if (!m) return md;
  const nextMark = (m[3] ?? ' ').toLowerCase() === 'x' ? ' ' : 'x';
  lines[lineIndex] = `${m[1] ?? ''}${m[2]!} [${nextMark}] ${m[4] ?? ''}`;
  return lines.join('\n');
}

export function addMindmapChildLine(md: string, parent: MindmapNode, newText: string): string {
  const clean = newText.replace(/\r?\n/g, ' ').trim() || '新节点';
  const raw = (md || '').replace(/\r\n/g, '\n');
  const lines = raw === '' ? [] : raw.split('\n');

  if (parent.kind === 'root') {
    if (lines.length === 0) return `- ${clean}\n`;
    const next = [...lines];
    if (next[next.length - 1]?.trim() !== '') next.push(`- ${clean}`);
    else next[next.length - 1] = `- ${clean}`;
    return `${next.join('\n').trimEnd()}\n`;
  }

  let childLine = `- ${clean}`;
  if (parent.kind === 'bullet' || parent.kind === 'ordered' || parent.kind === 'task') {
    const spaces = ' '.repeat(parent.indent + 2);
    childLine = `${spaces}- ${clean}`;
  }
  const insertAt = Math.min(lines.length, Math.max(0, parent.subtreeEndLine + 1));
  const next = [...lines];
  next.splice(insertAt, 0, childLine);
  return `${next.join('\n').trimEnd()}\n`;
}

function estimateTextWidth(text: string, isRoot: boolean, isHeading: boolean): number {
  let units = 0;
  for (const ch of text) {
    units += ch.charCodeAt(0) > 255 ? 1.8 : 0.96;
  }
  const charPx = isRoot ? 8.8 : isHeading ? 7.6 : 7.0;
  const pad = isRoot ? 42 : 34;
  return Math.max(isRoot ? 132 : 84, Math.min(280, Math.round(units * charPx + pad)));
}

function countAllDescendants(node: MindmapNode): number {
  let count = 0;
  for (const c of node.children) {
    count += 1 + countAllDescendants(c);
  }
  return count;
}

const LEVEL_GAP_X = 64;
const SIBLING_GAP_Y = 16;

export function computeMindmapLayout(root: MindmapNode, collapsedIds: Set<string>): MindmapLayout {
  const nodes: PositionedMindmapNode[] = [];
  const edges: MindmapEdge[] = [];
  const heights = new Map<string, number>();

  const sizeOf = (n: MindmapNode) => {
    const isRoot = n.kind === 'root';
    const isHeading = n.kind === 'heading';
    const w = estimateTextWidth(n.text, isRoot, isHeading) + (n.kind === 'task' ? 18 : 0);
    const h = isRoot ? 46 : isHeading ? 36 : 32;
    return { w, h };
  };

  const measureSubtree = (n: MindmapNode): number => {
    const { h } = sizeOf(n);
    const collapsed = collapsedIds.has(n.id);
    if (collapsed || n.children.length === 0) {
      heights.set(n.id, h);
      return h;
    }
    let total = 0;
    for (let i = 0; i < n.children.length; i++) {
      if (i > 0) total += SIBLING_GAP_Y;
      total += measureSubtree(n.children[i]!);
    }
    const finalH = Math.max(h, total);
    heights.set(n.id, finalH);
    return finalH;
  };

  measureSubtree(root);

  let minX = Infinity;
  let minY = Infinity;
  let maxX = -Infinity;
  let maxY = -Infinity;

  const place = (
    n: MindmapNode,
    x: number,
    centerY: number,
    branchIndex: number,
    parentPos?: { x: number; y: number; width: number; height: number }
  ) => {
    const { w, h } = sizeOf(n);
    const y = Math.round(centerY - h / 2);
    const collapsed = collapsedIds.has(n.id);
    const hiddenCount = collapsed ? countAllDescendants(n) : 0;

    nodes.push({ node: n, x, y, width: w, height: h, branchIndex, hiddenCount, parentPos });
    minX = Math.min(minX, x);
    minY = Math.min(minY, y);
    maxX = Math.max(maxX, x + w);
    maxY = Math.max(maxY, y + h);

    if (parentPos) {
      const sx = parentPos.x + parentPos.width;
      const sy = parentPos.y + parentPos.height / 2;
      const tx = x;
      const ty = y + h / 2;
      const midX = sx + (tx - sx) * 0.52;
      edges.push({
        id: `${n.id}-edge`,
        d: `M ${sx} ${sy} C ${midX} ${sy}, ${midX} ${ty}, ${tx} ${ty}`,
        branchIndex,
      });
    }

    if (collapsed || n.children.length === 0) return;

    const totalChildrenH = n.children.reduce(
      (acc, c, idx) => acc + (heights.get(c.id) ?? 32) + (idx > 0 ? SIBLING_GAP_Y : 0),
      0
    );
    let cursorY = centerY - totalChildrenH / 2;
    const myPos = { x, y, width: w, height: h };

    n.children.forEach((child, idx) => {
      const ch = heights.get(child.id) ?? 32;
      const childBranch = branchIndex === -1 ? idx % 6 : branchIndex;
      place(child, x + w + LEVEL_GAP_X, cursorY + ch / 2, childBranch, myPos);
      cursorY += ch + SIBLING_GAP_Y;
    });
  };

  place(root, 0, 0, -1);

  if (!Number.isFinite(minX)) {
    return { nodes, edges, minX: 0, minY: 0, maxX: 200, maxY: 100 };
  }
  return { nodes, edges, minX, minY, maxX, maxY };
}
