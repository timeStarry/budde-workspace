import { useEffect, useMemo, useRef, useState } from 'react';
import { ChevronsLeft, ListTree } from 'lucide-react';
import { useLayoutStore } from '../../../app/stores/layoutStore';
import { extractOutlineHeadings, scrollToProseHeading } from './outlineUtils';

export function DocumentOutlineRail({
  title,
  markdown,
  scrollRootRef,
}: {
  title: string;
  markdown: string;
  scrollRootRef: React.RefObject<HTMLDivElement | null>;
}) {
  const outlineOpen = useLayoutStore((s) => s.outlineOpen);
  const setOutlineOpen = useLayoutStore((s) => s.setOutlineOpen);
  const headings = useMemo(() => extractOutlineHeadings(markdown), [markdown]);
  const [activeIndex, setActiveIndex] = useState(0);
  const lockUntilRef = useRef(0);

  useEffect(() => {
    setActiveIndex(0);
  }, [title, headings.length]);

  useEffect(() => {
    if (!outlineOpen || headings.length === 0) return;
    const scroller = scrollRootRef.current;
    if (!scroller) return;

    let raf = 0;
    const updateActive = () => {
      raf = 0;
      if (Date.now() < lockUntilRef.current) return;
      const prose = scroller.querySelector('.budde-prose');
      if (!prose) return;
      const els = Array.from(prose.querySelectorAll('h1, h2, h3, h4')) as HTMLElement[];
      if (els.length === 0) return;
      const rootTop = scroller.getBoundingClientRect().top + 96;
      let current = 0;
      for (let i = 0; i < els.length; i++) {
        if (els[i]!.getBoundingClientRect().top <= rootTop) {
          current = i;
        } else {
          break;
        }
      }
      setActiveIndex(current);
    };

    const onScroll = () => {
      if (!raf) raf = requestAnimationFrame(updateActive);
    };
    updateActive();
    scroller.addEventListener('scroll', onScroll, { passive: true });
    return () => {
      scroller.removeEventListener('scroll', onScroll);
      if (raf) cancelAnimationFrame(raf);
    };
  }, [outlineOpen, headings.length, scrollRootRef]);

  if (headings.length === 0) return null;

  if (!outlineOpen) {
    return (
      <div className="wb-outline-anchor">
        <button
          type="button"
          className="wb-outline-fab"
          aria-label="展开文档目录"
          title="展开文档目录 (⌘⇧O)"
          onClick={() => setOutlineOpen(true)}
        >
          <ListTree size={15} />
        </button>
      </div>
    );
  }

  return (
    <div className="wb-outline-anchor">
      <aside className="wb-outline-rail" aria-label="文档目录">
        <div className="wb-outline-head">
          <button
            type="button"
            className="budde-icon-btn wb-outline-collapse-btn"
            aria-label="收起文档目录"
            title="收起文档目录 (⌘⇧O)"
            onClick={() => setOutlineOpen(false)}
          >
            <ChevronsLeft size={15} />
          </button>
          <span className="wb-outline-doc-title" title={title}>
            {title || '无标题文档'}
          </span>
        </div>
        <nav className="wb-outline-list" aria-label="章节导航">
          {headings.map((h) => {
            const isActive = h.index === activeIndex;
            return (
              <button
                key={`${h.line}-${h.index}`}
                type="button"
                className={`wb-outline-item is-h${h.level} ${isActive ? 'is-active' : ''}`}
                title={h.text}
                aria-current={isActive ? 'location' : undefined}
                onClick={() => {
                  lockUntilRef.current = Date.now() + 850;
                  setActiveIndex(h.index);
                  scrollToProseHeading(h.index);
                }}
              >
                {h.text}
              </button>
            );
          })}
        </nav>
      </aside>
    </div>
  );
}
