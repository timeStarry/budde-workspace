import {
  type PointerEvent as ReactPointerEvent,
  type WheelEvent as ReactWheelEvent,
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react';
import { Check, Copy, Download, Maximize2, MoveHorizontal, RotateCcw, ZoomIn, ZoomOut } from 'lucide-react';
import { Dialog } from '../../../shared/ui/Dialog';
import { Button } from '../../../shared/ui/Button';

const MIN_SCALE = 0.25;
const MAX_SCALE = 6;

function parseSvgNaturalSize(svgHtml: string): { w: number; h: number } {
  const vbMatch = svgHtml.match(/viewBox\s*=\s*["']([^"']+)["']/i);
  if (vbMatch?.[1]) {
    const parts = vbMatch[1]
      .trim()
      .split(/[\s,]+/)
      .map(Number);
    if (parts.length === 4 && Number.isFinite(parts[2]) && Number.isFinite(parts[3]) && parts[2]! > 0 && parts[3]! > 0) {
      return { w: parts[2]!, h: parts[3]! };
    }
  }
  const wMatch = svgHtml.match(/\bwidth\s*=\s*["'](\d+(?:\.\d+)?)(?:px)?["']/i);
  const hMatch = svgHtml.match(/\bheight\s*=\s*["'](\d+(?:\.\d+)?)(?:px)?["']/i);
  if (wMatch?.[1] && hMatch?.[1]) {
    const w = Number(wMatch[1]);
    const h = Number(hMatch[1]);
    if (w > 0 && h > 0) return { w, h };
  }
  return { w: 800, h: 600 };
}

function clampScale(s: number): number {
  return Math.max(MIN_SCALE, Math.min(MAX_SCALE, Number(s.toFixed(3))));
}

export default function MermaidFullscreenDialog({
  open,
  onOpenChange,
  svgHtml,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  svgHtml: string;
}) {
  const viewportRef = useRef<HTMLDivElement>(null);
  const stageRef = useRef<HTMLDivElement>(null);
  const [scale, setScale] = useState(1);
  const [offset, setOffset] = useState({ x: 0, y: 0 });
  const [dragging, setDragging] = useState(false);
  const [copied, setCopied] = useState(false);
  const dragStartRef = useRef<{ x: number; y: number; ox: number; oy: number } | null>(null);
  const fitModeRef = useRef<'screen' | 'width'>('screen');

  const natSize = useMemo(() => parseSvgNaturalSize(svgHtml), [svgHtml]);

  const measureNatural = useCallback((): { w: number; h: number } => {
    const svgEl = stageRef.current?.querySelector('svg');
    const vb = svgEl?.viewBox?.baseVal;
    if (vb && vb.width > 0 && vb.height > 0) {
      return { w: vb.width, h: vb.height };
    }
    return natSize;
  }, [natSize]);

  const applyView = useCallback(
    (nextScale: number, alignTopIfTall: boolean) => {
      const vp = viewportRef.current;
      const { w: natW, h: natH } = measureNatural();
      const s = clampScale(nextScale);
      const renderedW = natW * s;
      const renderedH = natH * s;
      if (!vp) {
        setScale(s);
        setOffset({ x: 0, y: 0 });
        return;
      }
      const x = Math.round((vp.clientWidth - renderedW) / 2);
      const y =
        alignTopIfTall && renderedH > vp.clientHeight - 48
          ? 24
          : Math.round((vp.clientHeight - renderedH) / 2);
      setScale(s);
      setOffset({ x, y });
    },
    [measureNatural]
  );

  const fitToScreen = useCallback(() => {
    const vp = viewportRef.current;
    if (!vp) return;
    const { w: natW, h: natH } = measureNatural();
    const availW = Math.max(200, vp.clientWidth - 64);
    const availH = Math.max(200, vp.clientHeight - 64);
    const fit = Math.min(availW / natW, availH / natH, 1.8);
    fitModeRef.current = 'screen';
    applyView(fit, false);
  }, [applyView, measureNatural]);

  const fitToWidth = useCallback(() => {
    const vp = viewportRef.current;
    if (!vp) return;
    const { w: natW } = measureNatural();
    const availW = Math.max(200, vp.clientWidth - 80);
    const fit = Math.min(availW / natW, 1.35);
    fitModeRef.current = 'width';
    applyView(fit, true);
  }, [applyView, measureNatural]);

  const smartInitialFit = useCallback(() => {
    const vp = viewportRef.current;
    if (!vp) return;
    const { w: natW, h: natH } = measureNatural();
    const availW = Math.max(200, vp.clientWidth - 64);
    const availH = Math.max(200, vp.clientHeight - 64);
    const fitScreen = Math.min(availW / natW, availH / natH);
    // Tall diagrams (e.g. long vertical sequence diagrams) open at readable width top-aligned instead of tiny zoomed-out strips.
    if (natH / natW > 1.25 && fitScreen < 0.78) {
      const readableScale = Math.max(0.78, Math.min((vp.clientWidth - 80) / natW, 1.15));
      fitModeRef.current = 'width';
      applyView(readableScale, true);
      return;
    }
    fitModeRef.current = 'screen';
    applyView(Math.min(fitScreen, 1.5), false);
  }, [applyView, measureNatural]);

  useEffect(() => {
    if (!open) return;
    const raf = requestAnimationFrame(() => smartInitialFit());
    return () => cancelAnimationFrame(raf);
  }, [open, svgHtml, smartInitialFit]);

  // Directly resize the SVG vector dimensions instead of CSS transform scale() so Chromium/WebKit
  // always re-rasterizes vector strokes and text at full HiDPI resolution at every zoom level.
  useLayoutEffect(() => {
    if (!open) return;
    const svgEl = stageRef.current?.querySelector('svg');
    if (!svgEl) return;
    const vb = svgEl.viewBox?.baseVal;
    const baseW = vb && vb.width > 0 ? vb.width : natSize.w;
    const baseH = vb && vb.height > 0 ? vb.height : natSize.h;
    const w = Math.max(1, Math.round(baseW * scale));
    const h = Math.max(1, Math.round(baseH * scale));
    svgEl.setAttribute('width', String(w));
    svgEl.setAttribute('height', String(h));
    svgEl.style.width = `${w}px`;
    svgEl.style.height = `${h}px`;
    svgEl.style.maxWidth = 'none';
    svgEl.style.display = 'block';
  }, [open, svgHtml, scale, natSize.w, natSize.h]);

  const zoomAroundPoint = useCallback((nextScaleRaw: number, cx: number, cy: number) => {
    setScale((prevScale) => {
      const nextScale = clampScale(nextScaleRaw);
      if (nextScale === prevScale) return prevScale;
      const ratio = nextScale / prevScale;
      setOffset((prev) => ({
        x: Math.round(cx - (cx - prev.x) * ratio),
        y: Math.round(cy - (cy - prev.y) * ratio),
      }));
      return nextScale;
    });
  }, []);

  const zoomCentered = useCallback(
    (factor: number) => {
      const vp = viewportRef.current;
      const cx = vp ? vp.clientWidth / 2 : 0;
      const cy = vp ? vp.clientHeight / 2 : 0;
      zoomAroundPoint(scale * factor, cx, cy);
    },
    [scale, zoomAroundPoint]
  );

  const handleWheel = (e: ReactWheelEvent<HTMLDivElement>) => {
    e.preventDefault();
    const vp = viewportRef.current;
    if (!vp) return;
    const rect = vp.getBoundingClientRect();
    const cx = e.clientX - rect.left;
    const cy = e.clientY - rect.top;
    const factor = e.deltaY < 0 ? 1.14 : 1 / 1.14;
    zoomAroundPoint(scale * factor, cx, cy);
  };

  const handlePointerDown = (e: ReactPointerEvent<HTMLDivElement>) => {
    if (e.button !== 0) return;
    e.currentTarget.setPointerCapture(e.pointerId);
    setDragging(true);
    dragStartRef.current = { x: e.clientX, y: e.clientY, ox: offset.x, oy: offset.y };
  };

  const handlePointerMove = (e: ReactPointerEvent<HTMLDivElement>) => {
    if (!dragStartRef.current) return;
    const dx = e.clientX - dragStartRef.current.x;
    const dy = e.clientY - dragStartRef.current.y;
    setOffset({
      x: Math.round(dragStartRef.current.ox + dx),
      y: Math.round(dragStartRef.current.oy + dy),
    });
  };

  const handlePointerUp = (e: ReactPointerEvent<HTMLDivElement>) => {
    if (!dragStartRef.current) return;
    try {
      e.currentTarget.releasePointerCapture(e.pointerId);
    } catch {
      // ignore
    }
    dragStartRef.current = null;
    setDragging(false);
  };

  const handleCopySvg = async () => {
    if (!svgHtml) return;
    try {
      await navigator.clipboard.writeText(svgHtml);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1500);
    } catch {
      // clipboard unavailable
    }
  };

  const handleDownloadSvg = () => {
    if (!svgHtml) return;
    const blob = new Blob([svgHtml], { type: 'image/svg+xml;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `mermaid-diagram-${Date.now()}.svg`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  };

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title="Mermaid 图表全屏查看"
      className="wb-mmd-lightbox-dialog"
    >
      <div className="wb-mmd-lightbox-shell">
        <div className="wb-mmd-lightbox-toolbar">
          <div style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', flexWrap: 'wrap' }}>
            <Button type="button" size="sm" aria-label="缩小" onClick={() => zoomCentered(1 / 1.2)}>
              <ZoomOut size={13} />
            </Button>
            <span className="wb-mono-chip tnum" style={{ minWidth: '52px', textAlign: 'center' }}>
              {Math.round(scale * 100)}%
            </span>
            <Button type="button" size="sm" aria-label="放大" onClick={() => zoomCentered(1.2)}>
              <ZoomIn size={13} />
            </Button>
            <Button type="button" size="sm" onClick={() => applyView(1, true)}>
              <RotateCcw size={12} /> 100%
            </Button>
            <Button type="button" size="sm" onClick={fitToWidth}>
              <MoveHorizontal size={12} /> 适配宽度
            </Button>
            <Button type="button" size="sm" onClick={fitToScreen}>
              <Maximize2 size={12} /> 适配屏幕
            </Button>
          </div>

          <div style={{ display: 'inline-flex', alignItems: 'center', gap: '6px' }}>
            <Button type="button" size="sm" onClick={() => void handleCopySvg()}>
              {copied ? <Check size={12} /> : <Copy size={12} />}
              {copied ? '已复制 SVG' : '复制 SVG'}
            </Button>
            <Button type="button" size="sm" onClick={handleDownloadSvg}>
              <Download size={12} /> 下载 .svg
            </Button>
          </div>
        </div>

        <div
          ref={viewportRef}
          className={`wb-mmd-lightbox-viewport ${dragging ? 'is-dragging' : ''}`}
          onWheel={handleWheel}
          onPointerDown={handlePointerDown}
          onPointerMove={handlePointerMove}
          onPointerUp={handlePointerUp}
          onPointerCancel={handlePointerUp}
          onDoubleClick={() => {
            if (fitModeRef.current === 'width') {
              fitToScreen();
            } else {
              fitToWidth();
            }
          }}
          title="滚轮以指针为中心无损矢量缩放，按住拖拽平移，双击切换适配宽度 / 适配屏幕"
        >
          <div
            ref={stageRef}
            className="wb-mmd-lightbox-stage"
            style={{
              transform: `translate(${offset.x}px, ${offset.y}px)`,
            }}
            dangerouslySetInnerHTML={{ __html: svgHtml }}
          />
        </div>
      </div>
    </Dialog>
  );
}
