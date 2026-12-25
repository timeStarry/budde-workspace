export type CalloutKind = 'note' | 'tip' | 'important' | 'warning' | 'caution';
export type CalloutTone = 'blue' | 'teal' | 'purple' | 'amber' | 'rose';

export const CALLOUT_META: Record<CalloutKind, { label: string; tone: CalloutTone }> = {
  note: { label: '说明', tone: 'blue' },
  tip: { label: '提示', tone: 'teal' },
  important: { label: '重要', tone: 'purple' },
  warning: { label: '注意', tone: 'amber' },
  caution: { label: '警告', tone: 'rose' },
};

const CALLOUT_MARKER_RE =
  /^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\](?:[ \t]+([^\r\n]*))?(?:\r?\n([\s\S]*))?$/i;

export function sanitizeCalloutType(val: string | null | undefined): CalloutKind | null {
  if (!val) return null;
  const lower = val.toLowerCase();
  return lower in CALLOUT_META ? (lower as CalloutKind) : null;
}

export function parseCalloutMarker(
  text: string
): { kind: CalloutKind; customTitle: string; remainder: string } | null {
  const m = CALLOUT_MARKER_RE.exec(text.trimStart());
  if (!m) return null;
  const kind = sanitizeCalloutType(m[1]);
  if (!kind) return null;
  return {
    kind,
    customTitle: (m[2] ?? '').trim(),
    remainder: m[3] ?? '',
  };
}

/**
 * Upgrades GFM alert blockquotes (`> [!NOTE] ...`) into styled callout nodes
 * preserving the original kind and optional custom title in data attributes
 * so Markdown round-trips losslessly.
 */
export function decorateCalloutsInDocument(doc: Document): void {
  for (const bq of Array.from(doc.querySelectorAll('blockquote'))) {
    const firstEl = bq.firstElementChild;
    if (!firstEl || firstEl.tagName.toLowerCase() !== 'p') continue;

    // Handle HTML emitted by Marked where `[!NOTE]` may be followed by `\n` or `<br>`
    const rawHtml = firstEl.innerHTML;
    const brIdx = rawHtml.search(/<br\s*\/?>/i);
    const headText = (brIdx >= 0 ? rawHtml.slice(0, brIdx) : firstEl.textContent ?? '').replace(
      /<[^>]+>/g,
      ''
    );

    const parsed = parseCalloutMarker(headText);
    if (!parsed) continue;

    const meta = CALLOUT_META[parsed.kind];
    bq.setAttribute('data-callout', parsed.kind);
    bq.setAttribute('data-callout-title', parsed.customTitle || meta.label);
    bq.classList.add('wb-callout', `is-${meta.tone}`);

    if (brIdx >= 0) {
      const afterBr = rawHtml.slice(brIdx).replace(/^<br\s*\/?>\s*/i, '');
      firstEl.innerHTML = afterBr;
    } else if (parsed.remainder) {
      firstEl.textContent = parsed.remainder;
    } else if (bq.children.length > 1) {
      firstEl.remove();
    } else {
      firstEl.innerHTML = '';
    }
  }
}

/**
 * Decorates sanitized preview HTML (e.g. Split Preview) with GFM callout cards
 * and horizontally scrollable table wrappers matching Tiptap edit view.
 */
export function enhancePreviewHtml(sanitizedHtml: string): string {
  const doc = new DOMParser().parseFromString(sanitizedHtml, 'text/html');
  decorateCalloutsInDocument(doc);
  for (const table of Array.from(doc.querySelectorAll('table'))) {
    if (table.parentElement?.classList.contains('tableWrapper')) continue;
    const wrapper = doc.createElement('div');
    wrapper.className = 'tableWrapper';
    table.parentNode?.insertBefore(wrapper, table);
    wrapper.appendChild(table);
  }
  return doc.body.innerHTML;
}
