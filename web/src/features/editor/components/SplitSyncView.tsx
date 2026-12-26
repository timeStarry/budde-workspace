import { type MouseEvent, useEffect, useMemo, useRef } from 'react';
import DOMPurify from 'dompurify';
import { CodeMirrorCanvas, type CodeMirrorHandle } from './CodeMirrorCanvas';
import { resolveSpaceAssetUrls } from '../upload/mediaUpload';
import { toggleTaskCheckboxInMarkdown } from '../ast/canonicalBridge';
import { buddeMarked, enhancePreviewHtml, MARKDOWN_PURIFY_CONFIG } from './calloutUtils';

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
  const resizeCleanupRef = useRef<(() => void) | null>(null);

  useEffect(() => {
    return () => {
      if (lockTimerRef.current !== null) window.clearTimeout(lockTimerRef.current);
      resizeCleanupRef.current?.();
    };
  }, []);

  const safeHtml = useMemo(() => {
    const raw = buddeMarked.parse(value || '', { async: false }) as string;
    const clean = DOMPurify.sanitize(resolveSpaceAssetUrls(raw, spaceId), MARKDOWN_PURIFY_CONFIG);
    return enhancePreviewHtml(clean, { readOnly });
  }, [value, spaceId, readOnly]);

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
    const wikiAnchor = target.closest('[data-budde-wikilink]') as HTMLElement | null;
    if (wikiAnchor) {
      e.preventDefault();
      const nodeId = wikiAnchor.getAttribute('data-budde-wikilink');
      if (nodeId) {
        window.dispatchEvent(
          new CustomEvent('budde:open-node', {
            detail: {
              nodeId,
              anchor: wikiAnchor.getAttribute('data-budde-anchor') || undefined,
              title: wikiAnchor.getAttribute('data-budde-alias') || wikiAnchor.textContent || undefined,
            },
          })
        );
      }
      return;
    }
    if (target.tagName === 'INPUT' && (target as HTMLInputElement).type === 'checkbox') {
      e.preventDefault();
      if (readOnly) return;
      const checkboxes = Array.from(previewRef.current?.querySelectorAll('input[type="checkbox"]') ?? []);
      const idx = checkboxes.indexOf(target as HTMLInputElement);
      if (idx >= 0) {
        let seen = 0;
        let inFence = false;
        let fenceChar = '';
        let fenceLen = 0;
        const lines = value.split('\n');
        for (let i = 0; i < lines.length; i++) {
          const line = lines[i] ?? '';
          const fm = /^\s*(`{3,}|~{3,})/.exec(line);
          if (fm) {
            const ch = fm[1]![0]!;
            const len = fm[1]!.length;
            if (!inFence) {
              inFence = true;
              fenceChar = ch;
              fenceLen = len;
            } else if (ch === fenceChar && len >= fenceLen) {
              inFence = false;
              fenceChar = '';
              fenceLen = 0;
            }
            continue;
          }
          if (inFence) continue;
          if (/^\s*(?:[-*+]|\d+[.)])\s+\[[ xX]\]/.test(line)) {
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
    resizeCleanupRef.current?.();
    const onUp = () => {
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
      resizeCleanupRef.current = null;
    };
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
    resizeCleanupRef.current = onUp;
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
