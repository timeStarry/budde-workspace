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
