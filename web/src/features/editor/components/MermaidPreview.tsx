import { useEffect, useId, useRef, useState } from 'react';
import DOMPurify from 'dompurify';
import { resolveEffectiveTheme, useLayoutStore } from '../../../app/stores/layoutStore';

let mermaidLoader: Promise<typeof import('mermaid').default> | null = null;
const FALLBACK_MERMAID_FONT = '"Inter", "Noto Sans SC", "PingFang SC", "Microsoft YaHei", sans-serif';

function loadMermaid() {
  if (!mermaidLoader) {
    mermaidLoader = import('mermaid').then((m) => m.default);
  }
  return mermaidLoader;
}

/**
 * Mermaid v13 measures label widths using Canvas 2D `ctx.font = "400 14px <fontFamily>"`.
 * Passing `"inherit"` or `"var(--font-sans)"` is invalid in Canvas 2D and causes Chromium to
 * silently keep its 10px default font (measuring CJK labels ~40% too narrow -> box overflow).
 * Always resolve a concrete font stack and self-verify that Canvas 2D accepts it at 14px.
 */
function resolveMermaidFontFamily(): string {
  if (typeof window === 'undefined' || typeof document === 'undefined') {
    return FALLBACK_MERMAID_FONT;
  }
  const computed = getComputedStyle(document.body).fontFamily?.trim();
  const rootVar = getComputedStyle(document.documentElement).getPropertyValue('--font-sans')?.trim();
  const candidates = [computed, rootVar, FALLBACK_MERMAID_FONT].filter(
    (v): v is string => Boolean(v) && !/\binherit\b/i.test(v) && !v.includes('var(')
  );
  const ctx = (() => {
    try {
      if (typeof OffscreenCanvas !== 'undefined') {
        return new OffscreenCanvas(1, 1).getContext('2d');
      }
      return document.createElement('canvas').getContext('2d');
    } catch {
      return null;
    }
  })();

  for (const raw of candidates) {
    // Ensure a CJK fallback is present on Windows/macOS/Linux and strip system tokens that older Canvas parsers reject.
    const cleaned = raw
      .split(',')
      .map((s) => s.trim())
      .filter((s) => s && !/^(-apple-system|BlinkMacSystemFont|system-ui)$/i.test(s));
    if (!cleaned.some((f) => /Microsoft YaHei/i.test(f))) {
      const sansIdx = cleaned.findIndex((f) => /^sans-serif$/i.test(f));
      if (sansIdx >= 0) cleaned.splice(sansIdx, 0, '"Microsoft YaHei"');
      else cleaned.push('"Microsoft YaHei"', 'sans-serif');
    }
    const stack = cleaned.join(', ');
    if (!ctx) return stack;
    ctx.font = '10px sans-serif';
    ctx.font = `400 14px ${stack}`;
    if (ctx.font.includes('14px')) {
      return stack;
    }
  }
  return FALLBACK_MERMAID_FONT;
}

async function waitForFontsBrief(): Promise<void> {
  if (typeof document === 'undefined' || !('fonts' in document) || !document.fonts?.ready) return;
  await Promise.race([
    document.fonts.ready.then(() => undefined).catch(() => undefined),
    new Promise<void>((resolve) => window.setTimeout(resolve, 250)),
  ]);
}

export function MermaidPreview({
  code,
  onSvgReady,
}: {
  code: string;
  onSvgReady?: (svg: string) => void;
}) {
  const themeScheme = useLayoutStore((s) => s.themeScheme);
  const reactId = useId().replace(/[^a-zA-Z0-9_-]/g, '');
  const [svgHtml, setSvgHtml] = useState<string>('');
  const [error, setError] = useState<string | null>(null);
  const renderSeqRef = useRef(0);
  const [domTheme, setDomTheme] = useState<'light' | 'dark'>(() => resolveEffectiveTheme(themeScheme));

  // Track both layoutStore themeScheme and direct data-scheme DOM changes (e.g. system preference).
  useEffect(() => {
    const syncTheme = () => {
      const ds = document.documentElement.dataset.scheme;
      if (ds === 'light' || ds === 'dark') {
        setDomTheme(ds);
      } else {
        setDomTheme(resolveEffectiveTheme(themeScheme));
      }
    };
    syncTheme();
    const mo = new MutationObserver(syncTheme);
    mo.observe(document.documentElement, { attributes: true, attributeFilter: ['data-scheme'] });
    return () => mo.disconnect();
  }, [themeScheme]);

  useEffect(() => {
    const trimmed = code.trim();
    if (!trimmed) {
      setSvgHtml('');
      setError(null);
      onSvgReady?.('');
      return;
    }

    let cancelled = false;
    const timer = window.setTimeout(async () => {
      try {
        const [mermaid] = await Promise.all([loadMermaid(), waitForFontsBrief()]);
        if (cancelled) return;
        const fontFamily = resolveMermaidFontFamily();
        mermaid.initialize({
          startOnLoad: false,
          securityLevel: 'strict',
          theme: domTheme === 'dark' ? 'dark' : 'default',
          fontFamily,
          flowchart: {
            useMaxWidth: true,
            padding: 18,
            wrappingWidth: 220,
            nodeSpacing: 44,
            rankSpacing: 52,
            diagramPadding: 14,
            subGraphTitleMargin: { top: 10, bottom: 10 },
          },
          sequence: {
            useMaxWidth: true,
            actorMargin: 56,
            messageMargin: 38,
            boxMargin: 12,
            noteMargin: 12,
            mirrorActors: true,
          },
        });
        const seq = ++renderSeqRef.current;
        const id = `budde-mmd-${reactId}-${seq}`;
        const { svg } = await mermaid.render(id, trimmed);
        if (cancelled) return;
        const safeSvg = DOMPurify.sanitize(svg, {
          USE_PROFILES: { svg: true, svgFilters: true, html: true },
          ADD_TAGS: ['foreignObject'],
          ADD_ATTR: ['dominant-baseline', 'text-anchor', 'marker-end', 'marker-start', 'xml:space'],
        });
        setSvgHtml(safeSvg);
        setError(null);
        onSvgReady?.(safeSvg);
      } catch (err) {
        if (cancelled) return;
        // Mermaid leaves a stray error container in document.body on failed renders.
        const stray = document.getElementById(`dbudde-mmd-${reactId}-${renderSeqRef.current}`);
        stray?.remove();
        setError(err instanceof Error ? err.message : 'Mermaid 语法解析失败');
        onSvgReady?.('');
      }
    }, 220);

    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [code, domTheme, reactId]);

  if (!code.trim()) {
    return <div className="wb-mmd-empty">输入 Mermaid 语法以实时预览图表</div>;
  }

  if (error) {
    return (
      <div className="wb-mmd-error" role="status">
        <div className="wb-mmd-error-title">Mermaid 语法待修正</div>
        <pre className="wb-mmd-error-detail">{error}</pre>
      </div>
    );
  }

  if (!svgHtml) {
    return <div className="wb-mmd-empty">正在渲染图表…</div>;
  }

  return (
    <div
      className="wb-mmd-preview"
      dangerouslySetInnerHTML={{ __html: svgHtml }}
    />
  );
}

export default MermaidPreview;
