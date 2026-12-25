export interface PreflightIssue {
  line: number;
  kind: 'unclosed_frontmatter' | 'unclosed_fence' | 'unclosed_math' | 'broken_table';
  reason: string;
}

export interface PreflightSegment {
  kind: 'normal' | 'fallback';
  rawSlice: string;
  startLine: number;
  endLine: number;
  issue?: PreflightIssue;
}

export interface SyntaxPreflightResult {
  ok: boolean;
  issues: PreflightIssue[];
  segments: PreflightSegment[];
}

const FENCE_RE = /^(\s{0,3})(`{3,}|~{3,})(.*)$/;
const TABLE_SEP_RE = /^\s*\|?\s*:?-{3,}:?\s*(\|\s*:?-{3,}:?\s*)+\|?\s*$/;

function countTableCols(line: string): number {
  const trimmed = line.trim().replace(/^\|/, '').replace(/\|$/, '');
  if (!trimmed) return 0;
  return trimmed.split(/(?<!\\)\|/).length;
}

/**
 * Lightweight <10ms deterministic syntax preflight before entering Edit mode.
 * Isolates damaged slices into non-destructive fallback segments without modifying
 * source text or setting dirty state.
 */
export function runSyntaxPreflight(md: string): SyntaxPreflightResult {
  if (!md) {
    return { ok: true, issues: [], segments: [] };
  }
  const lines = md.split('\n');
  const issues: PreflightIssue[] = [];
  const segments: PreflightSegment[] = [];

  let i = 0;
  let normalStart = 0;

  const flushNormal = (endExclusive: number) => {
    if (endExclusive > normalStart) {
      segments.push({
        kind: 'normal',
        rawSlice: lines.slice(normalStart, endExclusive).join('\n'),
        startLine: normalStart + 1,
        endLine: endExclusive,
      });
    }
  };

  // 1. Check YAML Frontmatter at line 1
  if (lines[0] === '---') {
    let closedAt = -1;
    for (let j = 1; j < lines.length; j++) {
      if (lines[j] === '---' || lines[j] === '...') {
        closedAt = j;
        break;
      }
      // If we hit a blank line followed by Markdown heading/fence, treat frontmatter as unclosed early.
      if (j > 1 && lines[j]?.trim() === '' && /^#{1,6}\s/.test(lines[j + 1] ?? '')) {
        break;
      }
    }
    if (closedAt === -1) {
      // Isolate only up to first blank line or end so trailing paragraphs are NOT swallowed.
      let endIdx = lines.findIndex((l, idx) => idx > 0 && l.trim() === '');
      if (endIdx === -1) endIdx = lines.length;
      const issue: PreflightIssue = {
        line: 1,
        kind: 'unclosed_frontmatter',
        reason: 'YAML Frontmatter 缺少闭合的 --- 分隔符',
      };
      issues.push(issue);
      segments.push({
        kind: 'fallback',
        rawSlice: lines.slice(0, endIdx).join('\n'),
        startLine: 1,
        endLine: endIdx,
        issue,
      });
      i = endIdx;
      normalStart = endIdx;
    } else {
      i = closedAt + 1;
    }
  }

  // 2. Scan remaining lines for unclosed fences, math blocks, and broken tables.
  while (i < lines.length) {
    const line = lines[i] ?? '';

    // Fenced code block
    const fenceMatch = FENCE_RE.exec(line);
    if (fenceMatch) {
      const marker = fenceMatch[2] ?? '```';
      const ch = marker[0] ?? '`';
      const minLen = marker.length;
      const closeRe = new RegExp(`^\\s{0,3}${ch}{${minLen},}\\s*$`);
      let closedAt = -1;
      for (let j = i + 1; j < lines.length; j++) {
        if (closeRe.test(lines[j] ?? '')) {
          closedAt = j;
          break;
        }
      }
      if (closedAt === -1) {
        flushNormal(i);
        // Isolate unclosed fence up to the next blank line (or single block) so trailing paragraphs survive.
        let endIdx = i + 1;
        while (endIdx < lines.length && (lines[endIdx] ?? '').trim() !== '') {
          endIdx++;
        }
        const issue: PreflightIssue = {
          line: i + 1,
          kind: 'unclosed_fence',
          reason: `第 ${i + 1} 行围栏代码块（${marker}）未闭合`,
        };
        issues.push(issue);
        segments.push({
          kind: 'fallback',
          rawSlice: lines.slice(i, endIdx).join('\n'),
          startLine: i + 1,
          endLine: endIdx,
          issue,
        });
        i = endIdx;
        normalStart = endIdx;
        continue;
      }
      i = closedAt + 1;
      continue;
    }

    // Block math $$...$$
    if (/^\s{0,3}\$\$\s*$/.test(line)) {
      let closedAt = -1;
      for (let j = i + 1; j < lines.length; j++) {
        if (/^\s{0,3}\$\$\s*$/.test(lines[j] ?? '')) {
          closedAt = j;
          break;
        }
      }
      if (closedAt === -1) {
        flushNormal(i);
        let endIdx = i + 1;
        while (endIdx < lines.length && (lines[endIdx] ?? '').trim() !== '') {
          endIdx++;
        }
        const issue: PreflightIssue = {
          line: i + 1,
          kind: 'unclosed_math',
          reason: `第 ${i + 1} 行块级公式 $$ 未闭合`,
        };
        issues.push(issue);
        segments.push({
          kind: 'fallback',
          rawSlice: lines.slice(i, endIdx).join('\n'),
          startLine: i + 1,
          endLine: endIdx,
          issue,
        });
        i = endIdx;
        normalStart = endIdx;
        continue;
      }
      i = closedAt + 1;
      continue;
    }

    // Severely mismatched GFM pipe table
    if (
      line.includes('|') &&
      i + 1 < lines.length &&
      TABLE_SEP_RE.test(lines[i + 1] ?? '')
    ) {
      const headerCols = countTableCols(line);
      const sepCols = countTableCols(lines[i + 1] ?? '');
      let tableEnd = i + 2;
      let broken = headerCols !== sepCols;
      while (tableEnd < lines.length && (lines[tableEnd] ?? '').includes('|') && (lines[tableEnd] ?? '').trim() !== '') {
        if (countTableCols(lines[tableEnd] ?? '') !== headerCols) {
          broken = true;
        }
        tableEnd++;
      }
      if (broken) {
        flushNormal(i);
        const issue: PreflightIssue = {
          line: i + 1,
          kind: 'broken_table',
          reason: `第 ${i + 1} 行表格列数不一致`,
        };
        issues.push(issue);
        segments.push({
          kind: 'fallback',
          rawSlice: lines.slice(i, tableEnd).join('\n'),
          startLine: i + 1,
          endLine: tableEnd,
          issue,
        });
        i = tableEnd;
        normalStart = tableEnd;
        continue;
      }
      i = tableEnd;
      continue;
    }

    i++;
  }

  flushNormal(lines.length);
  return {
    ok: issues.length === 0,
    issues,
    segments,
  };
}
