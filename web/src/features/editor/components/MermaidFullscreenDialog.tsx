import { type PointerEvent as ReactPointerEvent, type WheelEvent as ReactWheelEvent, useCallback, useEffect, useRef, useState } from 'react';
import { Check, Copy, Download, Maximize2, RotateCcw, ZoomIn, ZoomOut } from 'lucide-react';
import { Dialog } from '../../../shared/ui/Dialog';
import { Button } from '../../../shared/ui/Button';

const MIN_SCALE = 0.25;
const MAX_SCALE = 4;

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
  const contentRef = useRef<HTMLDivElement>(null);
  const [scale, setScale] = useState(1);
  const [offset, setOffset] = useState({ x: 0, y: 0 });
  const [dragging, setDragging] = useState(false);
  const [copied, setCopied] = useState(false);
  const dragStartRef = useRef<{ x: number; y: number; ox: number; oy: number } | null>(null);

  const fitToViewport = useCallback(() => {
    const vp = viewportRef.current;
    const inner = contentRef.current?.querySelector('svg');
    if (!vp || !inner) {
      setScale(1);
      setOffset({ x: 0, y: 0 });
      return;
    }
    const vb = inner.viewBox?.baseVal;
    const natW = vb && vb.width > 0 ? vb.width : inner.getBoundingClientRect().width || 800;
    const natH = vb && vb.height > 0 ? vb.height : inner.getBoundingClientRect().height || 600;
    const availW = Math.max(200, vp.clientWidth - 64);
    const availH = Math.max(200, vp.clientHeight - 64);
    const fit = Math.min(availW / natW, availH / natH, 2.2);
    setScale(Math.max(MIN_SCALE, Math.min(MAX_SCALE, Number(fit.toFixed(2)))));
    setOffset({ x: 0, y: 0 });
  }, []);

  useEffect(() => {
    if (!open) return;
    const raf = requestAnimationFrame(() => fitToViewport());
    return () => cancelAnimationFrame(raf);
  }, [open, svgHtml, fitToViewport]);

  const handleWheel = (e: ReactWheelEvent<HTMLDivElement>) => {
    e.preventDefault();
    const factor = e.deltaY < 0 ? 1.12 : 1 / 1.12;
    setScale((prev) => Math.max(MIN_SCALE, Math.min(MAX_SCALE, Number((prev * factor).toFixed(3)))));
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
    setOffset({ x: dragStartRef.current.ox + dx, y: dragStartRef.current.oy + dy });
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
          <div style={{ display: 'inline-flex', alignItems: 'center', gap: '6px' }}>
            <Button
              type="button"
              size="sm"
              aria-label="缩小"
              onClick={() => setScale((s) => Math.max(MIN_SCALE, Number((s / 1.2).toFixed(2))))}
            >
              <ZoomOut size={13} />
            </Button>
            <span className="wb-mono-chip tnum" style={{ minWidth: '52px', textAlign: 'center' }}>
              {Math.round(scale * 100)}%
            </span>
            <Button
              type="button"
              size="sm"
              aria-label="放大"
              onClick={() => setScale((s) => Math.min(MAX_SCALE, Number((s * 1.2).toFixed(2))))}
            >
              <ZoomIn size={13} />
            </Button>
            <Button
              type="button"
              size="sm"
              onClick={() => {
                setScale(1);
                setOffset({ x: 0, y: 0 });
              }}
            >
              <RotateCcw size={12} /> 100%
            </Button>
            <Button type="button" size="sm" onClick={fitToViewport}>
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
          onDoubleClick={fitToViewport}
          title="滚轮缩放，按住拖拽平移，双击重置视图"
        >
          <div
            ref={contentRef}
            className="wb-mmd-lightbox-stage"
            style={{
              transform: `translate3d(${offset.x}px, ${offset.y}px, 0) scale(${scale})`,
            }}
            dangerouslySetInnerHTML={{ __html: svgHtml }}
          />
        </div>
      </div>
    </Dialog>
  );
}
