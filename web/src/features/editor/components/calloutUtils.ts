import DOMPurify from 'dompurify';
import { Marked } from 'marked';

export const MARKDOWN_PURIFY_CONFIG = {
  ADD_TAGS: ['details', 'summary'],
  ADD_ATTR: [
    'data-budde-cb',
    'data-budde-asset-ref',
    'data-budde-artifact-embed',
    'data-budde-canvas-embed',
    'data-budde-secret',
    'data-budde-wikilink',
    'data-budde-anchor',
    'data-budde-alias',
    'data-height',
  ],
  FORBID_TAGS: ['style', 'form', 'input', 'textarea', 'select', 'button'],
};

export const PREVIEW_POST_PURIFY_CONFIG = {
  ADD_TAGS: ['details', 'summary'],
  ADD_ATTR: [
    'data-callout',
    'data-callout-title',
    'data-type',
    'data-checked',
    'data-budde-wikilink',
    'data-budde-anchor',
    'data-budde-alias',
    'checked',
    'disabled',
    'aria-label',
  ],
  FORBID_TAGS: ['style', 'form', 'textarea', 'select', 'button'],
};

export type CalloutKind = 'note' | 'tip' | 'important' | 'warning' | 'caution';
export type CalloutTone = 'blue' | 'teal' | 'purple' | 'amber' | 'rose';

/**
 * Shared GFM Marked instance that converts task-list checkboxes into inert markers
 * so DOMPurify sanitization does not strip them before task-list hydration.
 */
export const buddeMarked = new Marked({ gfm: true, breaks: false });
buddeMarked.use({
  renderer: {
    checkbox({ checked }: { checked: boolean }) {
      return `<span data-budde-cb="${checked ? '1' : '0'}"></span>`;
    },
  },
});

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

    // Inspect child DOM nodes directly (never slice raw innerHTML) to prevent
    // attribute-breakout mXSS when an attribute value contains literal "<br>".
    const headParts: string[] = [];
    let splitKind: 'br' | 'newline' | 'end' = 'end';
    let splitNode: ChildNode | null = null;
    let splitNewlineIdx = -1;

    for (const child of Array.from(firstEl.childNodes)) {
      if (child.nodeType === 1 && (child as Element).tagName.toLowerCase() === 'br') {
        splitKind = 'br';
        splitNode = child;
        break;
      }
      if (child.nodeType === 3) {
        const text = child.textContent ?? '';
        const nlIdx = text.search(/\r?\n/);
        if (nlIdx >= 0) {
          headParts.push(text.slice(0, nlIdx));
          splitKind = 'newline';
          splitNode = child;
          splitNewlineIdx = nlIdx;
          break;
        }
        headParts.push(text);
        continue;
      }
      headParts.push(child.textContent ?? '');
    }

    const headText = headParts.join('');
    const parsed = parseCalloutMarker(headText);
    if (!parsed) continue;

    const meta = CALLOUT_META[parsed.kind];
    bq.setAttribute('data-callout', parsed.kind);
    bq.setAttribute('data-callout-title', parsed.customTitle || meta.label);
    bq.classList.add('wb-callout', `is-${meta.tone}`);

    if (splitKind === 'br' && splitNode) {
      while (firstEl.firstChild && firstEl.firstChild !== splitNode) {
        firstEl.removeChild(firstEl.firstChild);
      }
      if (firstEl.firstChild === splitNode) {
        firstEl.removeChild(splitNode);
      }
      if (firstEl.firstChild && firstEl.firstChild.nodeType === 3 && firstEl.firstChild.textContent) {
        firstEl.firstChild.textContent = firstEl.firstChild.textContent.replace(/^\s+/, '');
        if (!firstEl.firstChild.textContent) {
          firstEl.removeChild(firstEl.firstChild);
        }
      }
    } else if (splitKind === 'newline' && splitNode) {
      while (firstEl.firstChild && firstEl.firstChild !== splitNode) {
        firstEl.removeChild(firstEl.firstChild);
      }
      const remaining = (splitNode.textContent ?? '')
        .slice(splitNewlineIdx)
        .replace(/^\r?\n/, '');
      if (remaining) {
        splitNode.textContent = remaining;
      } else {
        firstEl.removeChild(splitNode);
      }
    } else if (parsed.remainder) {
      while (firstEl.firstChild) firstEl.removeChild(firstEl.firstChild);
      firstEl.appendChild(doc.createTextNode(parsed.remainder));
    } else {
      while (firstEl.firstChild) firstEl.removeChild(firstEl.firstChild);
    }

    if (firstEl.childNodes.length === 0 && bq.children.length > 1) {
      firstEl.remove();
    }
  }
}

/**
 * Upgrades `ul > li` lists containing `<span data-budde-cb="0|1">` markers into
 * Tiptap-compatible `ul[data-type="taskList"] > li[data-type="taskItem"]` nodes.
 * When `renderInputs` is true (used in Split Preview), also emits the
 * `<label><input type="checkbox" /></label><div>...</div>` structure directly.
 */
export function upgradeTaskListsInDocument(
  doc: Document,
  opts?: { renderInputs?: boolean; readOnly?: boolean }
): void {
  const renderInputs = opts?.renderInputs === true;
  const readOnly = opts?.readOnly === true;

  for (const ul of Array.from(doc.querySelectorAll('ul'))) {
    const lis = Array.from(ul.children).filter((c) => c.tagName.toLowerCase() === 'li');
    const isTaskList =
      lis.length > 0 &&
      lis.every(
        (li) =>
          li.querySelector(':scope > span[data-budde-cb], :scope > p > span[data-budde-cb]') !== null
      );
    if (!isTaskList) continue;

    ul.setAttribute('data-type', 'taskList');
    for (const li of lis) {
      const marker = li.querySelector(
        ':scope > span[data-budde-cb], :scope > p > span[data-budde-cb]'
      );
      const checked = marker?.getAttribute('data-budde-cb') === '1';
      marker?.remove();
      li.setAttribute('data-type', 'taskItem');
      li.setAttribute('data-checked', checked ? 'true' : 'false');

      if (!renderInputs) continue;

      const label = doc.createElement('label');
      const input = doc.createElement('input');
      input.type = 'checkbox';
      input.setAttribute('aria-label', '切换任务完成状态');
      if (checked) {
        input.checked = true;
        input.setAttribute('checked', 'checked');
      }
      if (readOnly) {
        input.disabled = true;
      }
      label.appendChild(input);

      const content = doc.createElement('div');
      while (li.firstChild) {
        content.appendChild(li.firstChild);
      }
      // Remove redundant leading whitespace emitted after GFM checkbox markers.
      const firstText = content.firstChild;
      if (firstText && firstText.nodeType === 3 && firstText.textContent) {
        firstText.textContent = firstText.textContent.replace(/^\s+/, '');
      } else if (content.firstElementChild?.tagName.toLowerCase() === 'p') {
        const pFirst = content.firstElementChild.firstChild;
        if (pFirst && pFirst.nodeType === 3 && pFirst.textContent) {
          pFirst.textContent = pFirst.textContent.replace(/^\s+/, '');
        }
      }

      li.appendChild(label);
      li.appendChild(content);
    }
  }
}

const WIKILINK_INLINE_RE = /(?<!!)\[\[([0-9A-HJKMNP-TV-Z]{26})(?:#([^|\]]{1,128}))?(?:\|([^\]]{1,200}))?\]\]/g;

/**
 * Upgrades canonical Budde internal links (`[[ULID]]`, `[[ULID|alias]]`, `[[ULID#heading|alias]]`)
 * in text nodes outside `<code>` / `<pre>` into inert span markers (for Tiptap) or styled anchors (for Preview).
 */
export function upgradeWikiLinksInDocument(doc: Document, opts?: { asAnchor?: boolean }): void {
  const asAnchor = opts?.asAnchor === true;
  const walker = doc.createTreeWalker(doc.body, NodeFilter.SHOW_TEXT);
  const textNodes: Text[] = [];
  let cur = walker.nextNode();
  while (cur) {
    const parent = cur.parentElement;
    if (parent && !parent.closest('code, pre') && cur.textContent && cur.textContent.includes('[[')) {
      textNodes.push(cur as Text);
    }
    cur = walker.nextNode();
  }
  for (const tn of textNodes) {
    const raw = tn.textContent ?? '';
    WIKILINK_INLINE_RE.lastIndex = 0;
    if (!WIKILINK_INLINE_RE.test(raw)) continue;
    WIKILINK_INLINE_RE.lastIndex = 0;
    const frag = doc.createDocumentFragment();
    let lastIdx = 0;
    let m: RegExpExecArray | null;
    while ((m = WIKILINK_INLINE_RE.exec(raw)) !== null) {
      if (m.index > lastIdx) {
        frag.appendChild(doc.createTextNode(raw.slice(lastIdx, m.index)));
      }
      const nodeId = m[1]!;
      const anchor = (m[2] ?? '').trim();
      const alias = (m[3] ?? '').trim();
      if (asAnchor) {
        const a = doc.createElement('a');
        a.className = 'wb-wikilink-pill';
        a.setAttribute('href', `#wikilink-${nodeId}`);
        a.setAttribute('data-budde-wikilink', nodeId);
        if (anchor) a.setAttribute('data-budde-anchor', anchor);
        if (alias) a.setAttribute('data-budde-alias', alias);
        a.textContent = alias || `文档 ${nodeId.slice(-6)}`;
        frag.appendChild(a);
      } else {
        const span = doc.createElement('span');
        span.setAttribute('data-budde-wikilink', nodeId);
        if (anchor) span.setAttribute('data-budde-anchor', anchor);
        if (alias) span.setAttribute('data-budde-alias', alias);
        frag.appendChild(span);
      }
      lastIdx = m.index + m[0].length;
    }
    if (lastIdx < raw.length) {
      frag.appendChild(doc.createTextNode(raw.slice(lastIdx)));
    }
    tn.parentNode?.replaceChild(frag, tn);
  }
}

/**
 * Decorates sanitized preview HTML (e.g. Split Preview) with GFM task lists,
 * callout cards, clickable internal wikilinks, and horizontally scrollable table wrappers matching Tiptap edit view.
 */
export function enhancePreviewHtml(sanitizedHtml: string, opts?: { readOnly?: boolean }): string {
  const doc = new DOMParser().parseFromString(sanitizedHtml, 'text/html');
  upgradeTaskListsInDocument(doc, { renderInputs: true, readOnly: opts?.readOnly });
  decorateCalloutsInDocument(doc);
  upgradeWikiLinksInDocument(doc, { asAnchor: true });
  for (const table of Array.from(doc.querySelectorAll('table'))) {
    if (table.parentElement?.classList.contains('tableWrapper')) continue;
    const wrapper = doc.createElement('div');
    wrapper.className = 'tableWrapper';
    table.parentNode?.insertBefore(wrapper, table);
    wrapper.appendChild(table);
  }
  const html = doc.body.innerHTML;
  return DOMPurify.isSupported ? DOMPurify.sanitize(html, PREVIEW_POST_PURIFY_CONFIG) : html;
}
