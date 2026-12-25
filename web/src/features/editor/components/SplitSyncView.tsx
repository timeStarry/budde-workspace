import { type MouseEvent, useMemo, useRef } from 'react';
import { marked } from 'marked';
import DOMPurify from 'dompurify';
import { CodeMirrorCanvas, type CodeMirrorHandle } from './CodeMirrorCanvas';
import { resolveSpaceAssetUrls } from '../upload/mediaUpload';
import { toggleTaskCheckboxInMarkdown } from '../ast/canonicalBridge';

export function SplitSyncView({
  spaceId,
  value,
  splitRatio,
  readOnly,
  onChange,
  onSplitRatioChange,
  onSave,
}: {
  spaceId: string;
  value: string;
  splitRatio: number;
  readOnly: boolean;
  onChange: (next: string) => void;
  onSplitRatioChange: (ratio: number) => void;
  onSave: () => void;
}) {
  const cmRef = useRef<CodeMirrorHandle>(null);
  const previewRef = useRef<HTMLDivElement>(null);
  const scrollLockRef = useRef<'none' | 'src' | 'preview'>('none');
  const lockTimerRef = useRef<number | null>(null);
  const gridRef = useRef<HTMLDivElement>(null);

  const safeHtml = useMemo(() => {
    const raw = marked.parse(value || '', { gfm: true, breaks: false, async: false }) as string;
    return DOMPurify.sanitize(resolveSpaceAssetUrls(raw, spaceId));
  }, [value, spaceId]);

  const setLock = (who: 'src' | 'preview') => {
    scrollLockRef.current = who;
    if (lockTimerRef.current !== null) window.clearTimeout(lockTimerRef.current);
    lockTimerRef.current = window.setTimeout(() => {
      scrollLockRef.current = 'none';
    }, 120);
  };

  const handleSrcScroll = (top: number, height: number, client: number) => {
    if (scrollLockRef.current === 'preview' || !previewRef.current) return;
    const maxSrc = Math.max(1, height - client);
    const ratio = top / maxSrc;
    setLock('src');
    const p = previewRef.current;
    p.scrollTop = ratio * Math.max(0, p.scrollHeight - p.clientHeight);
  };

  const handlePreviewScroll = () => {
    if (scrollLockRef.current === 'src' || !previewRef.current) return;
    const scroller = cmRef.current?.getScrollElement();
    if (!scroller) return;
    const p = previewRef.current;
    const ratio = p.scrollTop / Math.max(1, p.scrollHeight - p.clientHeight);
    setLock('preview');
    scroller.scrollTop = ratio * Math.max(0, scroller.scrollHeight - scroller.clientHeight);
  };

  const handlePreviewClick = (e: MouseEvent) => {
    const target = e.target as HTMLElement;
    if (target.tagName === 'INPUT' && (target as HTMLInputElement).type === 'checkbox') {
      const checkboxes = Array.from(previewRef.current?.querySelectorAll('input[type="checkbox"]') ?? []);
      const idx = checkboxes.indexOf(target as HTMLInputElement);
      if (idx >= 0) {
        let seen = 0;
        const lines = value.split('\n');
        for (let i = 0; i < lines.length; i++) {
          if (/^\s*(?:[-*+]|\d+[.)])\s+\[[ xX]\]/.test(lines[i] ?? '')) {
            if (seen === idx) {
              onChange(toggleTaskCheckboxInMarkdown(value, i));
              return;
            }
            seen++;
          }
        }
      }
    }
  };

  const startResize = (e: MouseEvent) => {
    e.preventDefault();
    const grid = gridRef.current;
    if (!grid) return;
    const onMove = (ev: globalThis.MouseEvent) => {
      const r = grid.getBoundingClientRect();
      onSplitRatioChange((ev.clientX - r.left) / Math.max(1, r.width));
    };
    const onUp = () => {
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
    };
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
  };

  return (
    <div ref={gridRef} className="wb-split-grid">
      <div className="wb-split-pane is-source" style={{ width: `${(splitRatio * 100).toFixed(2)}%` }}>
        <CodeMirrorCanvas
          ref={cmRef}
          value={value}
          readOnly={readOnly}
          onChange={onChange}
          onSave={onSave}
          onScroll={handleSrcScroll}
        />
      </div>
      <div className="wb-split-divider" role="separator" aria-orientation="vertical" onMouseDown={startResize} />
      <div
        ref={previewRef}
        className="wb-split-pane is-preview budde-prose"
        style={{ flex: 1 }}
        onScroll={handlePreviewScroll}
        onClick={handlePreviewClick}
        dangerouslySetInnerHTML={{ __html: safeHtml }}
      />
    </div>
  );
}

export default SplitSyncView;
