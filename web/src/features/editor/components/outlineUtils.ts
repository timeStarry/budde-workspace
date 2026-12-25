export interface OutlineHeading {
  level: 1 | 2 | 3 | 4;
  text: string;
  index: number;
  line: number;
}

/**
 * Extracts H1-H4 headings from raw Markdown while ignoring fenced code blocks.
 * Returns zero-based `index` aligned with rendered prose headings.
 */
export function extractOutlineHeadings(md: string): OutlineHeading[] {
  const out: OutlineHeading[] = [];
  if (!md) return out;
  let inFence = false;
  let fenceChar = '';
  const lines = md.split('\n');
  for (let i = 0; i < lines.length; i++) {
    const trimmed = lines[i]!.trim();
    const fenceMatch = /^(`{3,}|~{3,})/.exec(trimmed);
    if (fenceMatch) {
      const ch = fenceMatch[1]![0]!;
      if (!inFence) {
        inFence = true;
        fenceChar = ch;
      } else if (ch === fenceChar) {
        inFence = false;
        fenceChar = '';
      }
      continue;
    }
    if (inFence) continue;
    const m = /^(#{1,4})\s+(.+?)\s*$/.exec(lines[i]!);
    if (m) {
      const text = m[2]!
        .replace(/\s+#+$/, '')
        .replace(/`([^`]+)`/g, '$1')
        .replace(/\*\*([^*]+)\*\*/g, '$1')
        .replace(/\*([^*]+)\*/g, '$1')
        .trim();
      if (!text) continue;
      out.push({
        level: m[1]!.length as 1 | 2 | 3 | 4,
        text,
        index: out.length,
        line: i + 1,
      });
    }
  }
  return out;
}

/** Scrolls the `index`-th rendered heading into view with subtle pulse feedback. */
export function scrollToProseHeading(index: number): boolean {
  if (typeof document === 'undefined') return false;
  const host =
    document.querySelector('.wb-workspace-main .budde-prose') ??
    document.querySelector('.wb-split-pane.is-preview .budde-prose');
  if (!host) return false;
  const nodes = host.querySelectorAll('h1, h2, h3, h4');
  const target = nodes[index] as HTMLElement | undefined;
  if (!target) return false;
  const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
  target.scrollIntoView({ behavior: reduced ? 'auto' : 'smooth', block: 'start' });
  target.classList.remove('wb-heading-pulse');
  // Trigger reflow so repeated clicks replay the subtle highlight.
  void target.offsetWidth;
  target.classList.add('wb-heading-pulse');
  window.setTimeout(() => target.classList.remove('wb-heading-pulse'), 1300);
  return true;
}

/**
 * Finds and briefly highlights a quoted text snippet inside rendered prose.
 * Uses CSS Custom Highlight API when available, falling back to DOM selection + scroll.
 */
export function highlightQuoteInProse(quote: string, prefix = '', suffix = ''): boolean {
  if (typeof document === 'undefined') return false;
  const needle = quote.trim();
  if (!needle) return false;
  const host =
    document.querySelector('.wb-workspace-main .budde-prose') ??
    document.querySelector('.wb-split-pane.is-preview .budde-prose');
  if (!host) return false;

  const walker = document.createTreeWalker(host, NodeFilter.SHOW_TEXT);
  const textNodes: Array<{ node: Text; start: number; end: number }> = [];
  let fullText = '';
  let cur: Node | null;
  while ((cur = walker.nextNode())) {
    const t = cur as Text;
    const val = t.nodeValue ?? '';
    if (!val) continue;
    textNodes.push({ node: t, start: fullText.length, end: fullText.length + val.length });
    fullText += val;
  }

  let matchIdx = -1;
  if (prefix || suffix) {
    const ctxNeedle = `${prefix}${needle}${suffix}`;
    const ctxIdx = fullText.indexOf(ctxNeedle);
    if (ctxIdx >= 0) matchIdx = ctxIdx + prefix.length;
  }
  if (matchIdx < 0) matchIdx = fullText.indexOf(needle);
  if (matchIdx < 0) {
    // Collapse whitespace fallback for line-wrapped blocks.
    const compactNeedle = needle.replace(/\s+/g, '');
    let stripped = '';
    const map: number[] = [];
    for (let i = 0; i < fullText.length; i++) {
      if (!/\s/.test(fullText[i]!)) {
        map.push(i);
        stripped += fullText[i];
      }
    }
    const si = stripped.indexOf(compactNeedle);
    if (si >= 0) {
      matchIdx = map[si]!;
    } else {
      return false;
    }
  }
  const matchEnd = Math.min(fullText.length, matchIdx + needle.length);
  const startEntry = textNodes.find((e) => e.end > matchIdx);
  const endEntry = textNodes.find((e) => e.end >= matchEnd);
  if (!startEntry || !endEntry) return false;

  const range = document.createRange();
  range.setStart(startEntry.node, Math.max(0, matchIdx - startEntry.start));
  range.setEnd(endEntry.node, Math.max(0, matchEnd - endEntry.start));

  const rect = range.getBoundingClientRect();
  const anchorEl = startEntry.node.parentElement;
  const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
  if (anchorEl) {
    anchorEl.scrollIntoView({ behavior: reduced ? 'auto' : 'smooth', block: 'center' });
  } else if (rect.top === 0) {
    return false;
  }

  const win = window as unknown as {
    CSS?: { highlights?: { set: (k: string, h: unknown) => void; delete: (k: string) => void } };
    Highlight?: new (r: Range) => unknown;
  };
  if (win.CSS?.highlights && typeof win.Highlight === 'function') {
    const hl = new win.Highlight(range);
    win.CSS.highlights.set('budde-comment-quote', hl);
    window.setTimeout(() => {
      try {
        win.CSS?.highlights?.delete('budde-comment-quote');
      } catch {
        // ignore
      }
    }, 2200);
  } else {
    const sel = window.getSelection();
    sel?.removeAllRanges();
    sel?.addRange(range);
  }
  return true;
}
