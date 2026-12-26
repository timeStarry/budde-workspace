import { useEffect, useId, useRef, useState } from 'react';
import DOMPurify from 'dompurify';
import { resolveEffectiveTheme, useLayoutStore } from '../../../app/stores/layoutStore';

let mermaidLoader: Promise<typeof import('mermaid').default> | null = null;

function loadMermaid() {
  if (!mermaidLoader) {
    mermaidLoader = import('mermaid').then((m) => m.default);
  }
  return mermaidLoader;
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
        const mermaid = await loadMermaid();
        mermaid.initialize({
          startOnLoad: false,
          securityLevel: 'strict',
          theme: domTheme === 'dark' ? 'dark' : 'default',
          fontFamily: 'inherit',
        });
        const seq = ++renderSeqRef.current;
        const id = `budde-mmd-${reactId}-${seq}`;
        const { svg } = await mermaid.render(id, trimmed);
        if (cancelled) return;
        const safeSvg = DOMPurify.sanitize(svg, {
          USE_PROFILES: { svg: true, svgFilters: true, html: true },
          ADD_TAGS: ['foreignObject'],
          ADD_ATTR: ['dominant-baseline', 'text-anchor', 'marker-end', 'marker-start'],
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
