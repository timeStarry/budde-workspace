export type TopBlockKind =
  | 'frontmatter'
  | 'fence'
  | 'math_block'
  | 'callout'
  | 'table'
  | 'list'
  | 'ref_def'
  | 'footnote_def'
  | 'raw_html'
  | 'children_directive'
  | 'artifact_embed'
  | 'heading'
  | 'thematic_break'
  | 'blockquote'
  | 'paragraph';

export interface TopBlock {
  originBlockId: string | null;
  kind: TopBlockKind;
  rawSlice: string;
  leadingGap: string;
  lineStart: number;
  lineEnd: number;
  hash: string;
}

export interface OriginSpanEntry {
  rawSlice: string;
  hash: string;
  leadingGap: string;
  kind: TopBlockKind;
}

export type OriginSpanMap = Map<string, OriginSpanEntry>;

const FENCE_OPEN_RE = /^(\s{0,3})(`{3,}|~{3,})/;
const HEADING_RE = /^#{1,6}(\s+|$)/;
const THEMATIC_BREAK_RE = /^\s{0,3}([-*_])(?:\s*\1){2,}\s*$/;
const SETEXT_UNDERLINE_RE = /^\s{0,3}(=+|-+)\s*$/;
const CALLOUT_OPEN_RE = /^>\s*\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\]/i;
const REF_DEF_RE = /^\s{0,3}\[[^\]^][^\]]*\]:\s+\S+/;
const FOOTNOTE_DEF_RE = /^\s{0,3}\[\^[^\]]+\]:\s+/;
const TABLE_SEP_RE = /^\s*\|?\s*:?-{3,}:?\s*(\|\s*:?-{3,}:?\s*)+\|?\s*$/;
const LIST_ITEM_RE = /^\s{0,3}(?:[-*+]|\d+[.)])\s+/;
const CHILDREN_DIRECTIVE_RE = /^<!--\s*budde:children\b[^>]*-->\s*$/;
const ARTIFACT_EMBED_LINE_RE = /^!\[\[([0-9A-HJKMNP-TV-Z]{26})(?:\|([^\]]*))?\]\]\s*$/;
const RAW_HTML_OPEN_RE = /^<([a-zA-Z][a-zA-Z0-9-]*)(\s[^>]*)?>/;

/**
 * Normalizes CRLF/CR to LF strictly at save/import boundaries.
 */
export function normalizeLF(raw: string): string {
  if (!raw.includes('\r')) return raw;
  return raw.replace(/\r\n/g, '\n').replace(/\r/g, '\n');
}

/**
 * Fast non-cryptographic FNV-1a hex digest for structural equality checks inside editing sessions.
 */
export function hashBlockSlice(slice: string): string {
  let h = 0x811c9dc5;
  for (let i = 0; i < slice.length; i++) {
    h ^= slice.charCodeAt(i);
    h = Math.imul(h, 0x01000193);
  }
  return (h >>> 0).toString(16).padStart(8, '0');
}

/**
 * Deterministically parses normalized LF Markdown into top-level raw-slice blocks
 * while preserving exact leadingGap whitespace between blocks.
 */
export function parseTopLevelBlocks(md: string): { blocks: TopBlock[]; spanMap: OriginSpanMap; trailingNewline: boolean } {
  const spanMap: OriginSpanMap = new Map();
  if (md === '') {
    return { blocks: [], spanMap, trailingNewline: false };
  }
  const trailingNewline = md.endsWith('\n');
  const body = trailingNewline ? md.slice(0, -1) : md;
  const lines = body.split('\n');
  const blocks: TopBlock[] = [];

  let i = 0;
  let seq = 0;
  let pendingGap = '';

  const pushBlock = (kind: TopBlockKind, startIdx: number, endIdx: number) => {
    const rawSlice = lines.slice(startIdx, endIdx).join('\n');
    const id = `ob_${++seq}`;
    const hash = hashBlockSlice(rawSlice);
    blocks.push({
      originBlockId: id,
      kind,
      rawSlice,
      leadingGap: pendingGap,
      lineStart: startIdx + 1,
      lineEnd: endIdx,
      hash,
    });
    spanMap.set(id, { rawSlice, hash, leadingGap: pendingGap, kind });
    pendingGap = '';
  };

  // Capture leading empty lines before the first block.
  while (i < lines.length && (lines[i] ?? '').trim() === '') {
    pendingGap += (blocks.length === 0 && pendingGap === '' ? '' : '\n') + (lines[i] ?? '');
    if (i === 0 && (lines[i] ?? '') === '') pendingGap = '\n';
    else pendingGap += '\n';
    i++;
  }
  // Simpler exact gap accumulator: track exact blank line count.
  blocks.length = 0;
  spanMap.clear();
  i = 0;
  seq = 0;

  let gapStart = 0;
  const takeGap = (beforeLine: number): string => {
    if (blocks.length === 0) {
      return beforeLine === 0 ? '' : lines.slice(0, beforeLine).join('\n') + '\n';
    }
    // Between blocks, lines[gapStart..beforeLine-1] are blank separator lines.
    const blankLines = lines.slice(gapStart, beforeLine);
    return '\n' + blankLines.map((l) => l + '\n').join('');
  };

  const emit = (kind: TopBlockKind, startIdx: number, endIdx: number) => {
    const leadingGap = takeGap(startIdx);
    const rawSlice = lines.slice(startIdx, endIdx).join('\n');
    const id = `ob_${++seq}`;
    const hash = hashBlockSlice(rawSlice);
    blocks.push({
      originBlockId: id,
      kind,
      rawSlice,
      leadingGap,
      lineStart: startIdx + 1,
      lineEnd: endIdx,
      hash,
    });
    spanMap.set(id, { rawSlice, hash, leadingGap, kind });
    gapStart = endIdx;
  };

  while (i < lines.length) {
    const line = lines[i] ?? '';
    if (line.trim() === '') {
      i++;
      continue;
    }

    // YAML Frontmatter
    if (i === 0 && line === '---') {
      let end = -1;
      for (let j = 1; j < lines.length; j++) {
        if (lines[j] === '---' || lines[j] === '...') {
          end = j + 1;
          break;
        }
      }
      if (end !== -1) {
        emit('frontmatter', 0, end);
        i = end;
        continue;
      }
    }

    // Fenced code block (including mermaid)
    const fm = FENCE_OPEN_RE.exec(line);
    if (fm) {
      const marker = fm[2] ?? '```';
      const ch = marker[0] ?? '`';
      const closeRe = new RegExp(`^\\s{0,3}${ch}{${marker.length},}\\s*$`);
      let end = i + 1;
      while (end < lines.length) {
        if (closeRe.test(lines[end] ?? '')) {
          end++;
          break;
        }
        end++;
      }
      emit('fence', i, end);
      i = end;
      continue;
    }

    // Block math $$...$$
    if (/^\s{0,3}\$\$\s*$/.test(line)) {
      let end = i + 1;
      while (end < lines.length) {
        if (/^\s{0,3}\$\$\s*$/.test(lines[end] ?? '')) {
          end++;
          break;
        }
        end++;
      }
      emit('math_block', i, end);
      i = end;
      continue;
    }

    // Children directive
    if (CHILDREN_DIRECTIVE_RE.test(line.trim())) {
      emit('children_directive', i, i + 1);
      i++;
      continue;
    }

    // HTML artifact inline embed card
    if (ARTIFACT_EMBED_LINE_RE.test(line.trim())) {
      emit('artifact_embed', i, i + 1);
      i++;
      continue;
    }

    // GFM Alert Callout
    if (CALLOUT_OPEN_RE.test(line)) {
      let end = i + 1;
      while (end < lines.length && (lines[end] ?? '').startsWith('>')) end++;
      emit('callout', i, end);
      i = end;
      continue;
    }

    // Blockquote
    if (line.startsWith('>')) {
      let end = i + 1;
      while (end < lines.length && (lines[end] ?? '').startsWith('>')) end++;
      emit('blockquote', i, end);
      i = end;
      continue;
    }

    // Raw HTML block
    const htmlMatch = RAW_HTML_OPEN_RE.exec(line.trim());
    if (htmlMatch && !line.trim().startsWith('<!--')) {
      const tag = (htmlMatch[1] ?? '').toLowerCase();
      const closeRe = new RegExp(`</${tag}\\s*>`, 'i');
      if (closeRe.test(line) || line.trim().endsWith('/>')) {
        emit('raw_html', i, i + 1);
        i++;
        continue;
      }
      let end = i + 1;
      while (end < lines.length) {
        if (closeRe.test(lines[end] ?? '')) {
          end++;
          break;
        }
        end++;
      }
      emit('raw_html', i, end);
      i = end;
      continue;
    }

    // Reference link definition / footnote definition
    if (FOOTNOTE_DEF_RE.test(line)) {
      let end = i + 1;
      while (end < lines.length && /^\s{2,}\S/.test(lines[end] ?? '')) end++;
      emit('footnote_def', i, end);
      i = end;
      continue;
    }
    if (REF_DEF_RE.test(line)) {
      emit('ref_def', i, i + 1);
      i++;
      continue;
    }

    // Heading
    if (HEADING_RE.test(line)) {
      emit('heading', i, i + 1);
      i++;
      continue;
    }

    // Thematic break
    if (THEMATIC_BREAK_RE.test(line)) {
      emit('thematic_break', i, i + 1);
      i++;
      continue;
    }

    // GFM pipe table
    if (line.includes('|') && i + 1 < lines.length && TABLE_SEP_RE.test(lines[i + 1] ?? '')) {
      let end = i + 2;
      while (end < lines.length && (lines[end] ?? '').includes('|') && (lines[end] ?? '').trim() !== '') {
        end++;
      }
      emit('table', i, end);
      i = end;
      continue;
    }

    // List / Task list
    if (LIST_ITEM_RE.test(line)) {
      let end = i + 1;
      while (end < lines.length) {
        const next = lines[end] ?? '';
        if (next.trim() === '') break;
        if (LIST_ITEM_RE.test(next) || /^\s{2,}\S/.test(next)) {
          end++;
          continue;
        }
        break;
      }
      emit('list', i, end);
      i = end;
      continue;
    }

    // Paragraph (stop before block openers)
    let end = i + 1;
    while (end < lines.length) {
      const next = lines[end] ?? '';
      if (
        next.trim() === '' ||
        FENCE_OPEN_RE.test(next) ||
        HEADING_RE.test(next) ||
        THEMATIC_BREAK_RE.test(next) ||
        next.startsWith('>') ||
        LIST_ITEM_RE.test(next) ||
        CHILDREN_DIRECTIVE_RE.test(next.trim()) ||
        ARTIFACT_EMBED_LINE_RE.test(next.trim()) ||
        RAW_HTML_OPEN_RE.test(next.trim())
      ) {
        break;
      }
      end++;
    }
    emit('paragraph', i, end);
    i = end;
  }

  // Silence unused helper
  void pushBlock;
  return { blocks, spanMap, trailingNewline };
}

/**
 * Clears duplicate originBlockIds (e.g. after splitBlock or copy/paste) so two blocks
 * never overwrite each other's rawSlice.
 */
export function enforceUniqueOriginBlockIds(blocks: TopBlock[]): TopBlock[] {
  const counts = new Map<string, number>();
  for (const b of blocks) {
    if (b.originBlockId) {
      counts.set(b.originBlockId, (counts.get(b.originBlockId) ?? 0) + 1);
    }
  }
  return blocks.map((b) => {
    if (b.originBlockId && (counts.get(b.originBlockId) ?? 0) > 1) {
      return { ...b, originBlockId: null };
    }
    return b;
  });
}

/**
 * Joins two adjacent serialized blocks while guarding against Setext <h2> corruption
 * when a paragraph is directly followed by --- or ===.
 */
export function joinBlocksSafely(prev: TopBlock, curr: TopBlock, adjacencyChanged: boolean): string {
  const sep = !adjacencyChanged && curr.leadingGap !== '' ? curr.leadingGap : '\n\n';
  if (prev.kind === 'paragraph' && SETEXT_UNDERLINE_RE.test(curr.rawSlice.split('\n')[0] ?? '')) {
    return sep.includes('\n\n') ? sep : '\n\n';
  }
  return sep;
}

/**
 * Dirty-block serializer: untouched blocks with valid unique originBlockId replay their
 * exact rawSlice and leadingGap; modified/new blocks emit canonical text with boundary guards.
 */
export function serializeDirtyBlocks(
  rawBlocks: TopBlock[],
  spanMap: OriginSpanMap,
  trailingNewline: boolean
): string {
  const blocks = enforceUniqueOriginBlockIds(rawBlocks);
  if (blocks.length === 0) return trailingNewline ? '\n' : '';

  const parts: string[] = [];
  for (let i = 0; i < blocks.length; i++) {
    const curr = blocks[i]!;
    const orig = curr.originBlockId ? spanMap.get(curr.originBlockId) : undefined;
    const isClean = orig !== undefined && hashBlockSlice(curr.rawSlice) === orig.hash;
    const text = isClean ? orig.rawSlice : curr.rawSlice;

    if (i === 0) {
      parts.push(isClean ? orig.leadingGap + text : text);
      continue;
    }
    const prev = blocks[i - 1]!;
    const prevOrig = prev.originBlockId ? spanMap.get(prev.originBlockId) : undefined;
    const prevClean = prevOrig !== undefined && hashBlockSlice(prev.rawSlice) === prevOrig.hash;
    const adjacencyChanged = !isClean || !prevClean || curr.leadingGap === '';
    parts.push(joinBlocksSafely(prev, curr, adjacencyChanged) + text);
  }
  return parts.join('') + (trailingNewline ? '\n' : '');
}

/**
 * Toggles a single GFM task checkbox (`[ ]` <-> `[x]`) strictly on lineIndex (0-based),
 * leaving every other character in the document byte-for-byte unchanged.
 */
export function toggleTaskCheckboxInMarkdown(md: string, lineIndex: number): string {
  const lines = md.split('\n');
  const line = lines[lineIndex];
  if (line === undefined) return md;
  const unchecked = /^(\s*(?:[-*+]|\d+[.)])\s+\[) (\]\s*.*$)/;
  const checked = /^(\s*(?:[-*+]|\d+[.)])\s+\[)[xX](\]\s*.*$)/;
  if (unchecked.test(line)) {
    lines[lineIndex] = line.replace(unchecked, '$1x$2');
    return lines.join('\n');
  }
  if (checked.test(line)) {
    lines[lineIndex] = line.replace(checked, '$1 $2');
    return lines.join('\n');
  }
  return md;
}

/**
 * Updates only `height=<n>` inside `![[targetId|...]]`, preserving all unknown params.
 */
export function updateArtifactEmbedHeightInMarkdown(md: string, targetId: string, height: number): string {
  const clamped = Math.min(1600, Math.max(180, Math.round(height)));
  const re = new RegExp(`(!\\[\\[${targetId})(?:\\|([^\\]]*))?(\\]\\])`, 'g');
  return md.replace(re, (_match, prefix: string, paramsRaw: string | undefined, suffix: string) => {
    if (!paramsRaw) {
      return `${prefix}|display=card,height=${clamped}${suffix}`;
    }
    const tokens = paramsRaw.split(',').map((t) => t.trim()).filter(Boolean);
    let found = false;
    const nextTokens = tokens.map((tok) => {
      if (tok.startsWith('height=')) {
        found = true;
        return `height=${clamped}`;
      }
      return tok;
    });
    if (!found) nextTokens.push(`height=${clamped}`);
    return `${prefix}|${nextTokens.join(',')}${suffix}`;
  });
}
