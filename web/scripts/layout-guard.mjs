const ALLOW_ESCAPE_RE = /allow-flex-scroll\s*:/i;

function lineNumberAt(text, index) {
  let line = 1;
  for (let i = 0; i < index; i += 1) {
    if (text.charCodeAt(i) === 10) line += 1;
  }
  return line;
}

/**
 * Detects scrollable vertical stack anti-patterns in CSS and inline TSX styles.
 *
 * Per CSS Flexbox Level 1 §4.5, flex items with `overflow !== visible` get an implied
 * minimum size of `0`, so combining `display: flex; flex-direction: column` with
 * `overflow-y: auto|scroll` silently crushes child cards instead of scrolling.
 * Use `.wb-scroll-stack` or `display: grid; grid-template-columns: minmax(0, 1fr);
 * grid-auto-rows: max-content; align-content: start;`.
 */
export function findScrollableFlexViolations(relPath, content) {
  const violations = [];

  if (relPath.endsWith('.css')) {
    const blockRe = /([^{}]+)\{([^{}]+)\}/g;
    let m;
    while ((m = blockRe.exec(content)) !== null) {
      const selector = m[1].trim().replace(/\s+/g, ' ');
      const rawBody = m[2];
      // Check preceding comment lines or inline comment for escape hatch.
      const beforeBlock = content.slice(Math.max(0, m.index - 200), m.index);
      if (
        ALLOW_ESCAPE_RE.test(rawBody) ||
        ALLOW_ESCAPE_RE.test(m[1]) ||
        ALLOW_ESCAPE_RE.test(beforeBlock)
      ) {
        continue;
      }
      const body = rawBody.replace(/\/\*[\s\S]*?\*\//g, '');
      const hasFlex = /\bdisplay\s*:\s*(?:inline-)?flex\b/i.test(body);
      const hasCol =
        /\bflex-direction\s*:\s*column(?:-reverse)?\b/i.test(body) ||
        /\bflex-flow\s*:\s*column\b/i.test(body);
      const hasGrid = /\bdisplay\s*:\s*(?:inline-)?grid\b/i.test(body);
      const hasScroll = /\boverflow(?:-y)?\s*:\s*(?:auto|scroll)\b/i.test(body);
      const hasGridCols = /\bgrid-template-columns\s*:/i.test(body);

      if (hasFlex && hasCol && hasScroll) {
        const line = lineNumberAt(content, m.index);
        violations.push(
          `${relPath}:${line} (${selector}): scrollable flex-column causes Flexbox §4.5 child clipping; use .wb-scroll-stack or display: grid; grid-template-columns: minmax(0, 1fr); grid-auto-rows: max-content; align-content: start;`
        );
      } else if (hasGrid && hasScroll && !hasGridCols) {
        const line = lineNumberAt(content, m.index);
        violations.push(
          `${relPath}:${line} (${selector}): scrollable CSS grid must declare grid-template-columns (e.g. minmax(0, 1fr)) to avoid horizontal blowout`
        );
      }
    }
    return violations;
  }

  if (/\.(tsx|ts)$/.test(relPath)) {
    const inlineStyleRe = /style=\{\{([\s\S]*?)\}\}/g;
    let m;
    while ((m = inlineStyleRe.exec(content)) !== null) {
      const styleBody = m[1];
      const nearContext = content.slice(Math.max(0, m.index - 120), m.index);
      if (ALLOW_ESCAPE_RE.test(styleBody) || ALLOW_ESCAPE_RE.test(nearContext)) {
        continue;
      }
      const hasCol = /\bflexDirection\s*:\s*['"]column(?:-reverse)?['"]/.test(styleBody);
      const hasScroll = /\boverflowY?\s*:\s*['"](?:auto|scroll)['"]/.test(styleBody);
      if (hasCol && hasScroll) {
        const line = lineNumberAt(content, m.index);
        violations.push(
          `${relPath}:${line}: inline scrollable flex-column causes Flexbox §4.5 child clipping; use className="wb-scroll-stack"`
        );
      }
    }
  }

  return violations;
}
