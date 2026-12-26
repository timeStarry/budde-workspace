import { lazy, Suspense, useCallback, useMemo, useRef, useState } from 'react';
import CodeBlock from '@tiptap/extension-code-block';
import {
  NodeViewContent,
  NodeViewWrapper,
  ReactNodeViewRenderer,
  type NodeViewProps,
} from '@tiptap/react';
import { Check, Copy, Download, Maximize2 } from 'lucide-react';
import { BlockTypeIcon } from './BlockTypeIcons';

const LazyMermaidPreview = lazy(() => import('./MermaidPreview'));
const LazyMermaidFullscreenDialog = lazy(() => import('./MermaidFullscreenDialog'));

export const CODE_LANGUAGES: Array<{ value: string; label: string }> = [
  { value: '', label: '纯文本' },
  { value: 'go', label: 'Go' },
  { value: 'typescript', label: 'TypeScript' },
  { value: 'javascript', label: 'JavaScript' },
  { value: 'tsx', label: 'TSX' },
  { value: 'jsx', label: 'JSX' },
  { value: 'python', label: 'Python' },
  { value: 'rust', label: 'Rust' },
  { value: 'java', label: 'Java' },
  { value: 'c', label: 'C' },
  { value: 'cpp', label: 'C++' },
  { value: 'sql', label: 'SQL' },
  { value: 'bash', label: 'Bash' },
  { value: 'powershell', label: 'PowerShell' },
  { value: 'json', label: 'JSON' },
  { value: 'yaml', label: 'YAML' },
  { value: 'toml', label: 'TOML' },
  { value: 'html', label: 'HTML' },
  { value: 'css', label: 'CSS' },
  { value: 'markdown', label: 'Markdown' },
  { value: 'dockerfile', label: 'Dockerfile' },
  { value: 'nginx', label: 'Nginx' },
  { value: 'graphql', label: 'GraphQL' },
  { value: 'diff', label: 'Diff' },
  { value: 'mermaid', label: 'Mermaid' },
];

type MermaidViewMode = 'preview' | 'split' | 'source';

function CodeBlockNodeView({ node, updateAttributes, editor }: NodeViewProps) {
  const rawLang = String(node.attrs.language ?? '').trim().toLowerCase();
  const isMermaid = rawLang === 'mermaid';
  const readOnly = !editor.isEditable;
  const codeText = node.textContent ?? '';
  const lineCount = Math.max(1, codeText.split('\n').length);

  const [copied, setCopied] = useState(false);
  const [svgCopied, setSvgCopied] = useState(false);
  const [fullscreenOpen, setFullscreenOpen] = useState(false);
  const [latestSvg, setLatestSvg] = useState<string>('');
  const [mmdMode, setMmdMode] = useState<MermaidViewMode>(() =>
    codeText.trim() ? 'preview' : 'split'
  );
  const latestSvgRef = useRef<string>('');

  const languageOptions = useMemo(() => {
    if (!rawLang || CODE_LANGUAGES.some((it) => it.value === rawLang)) {
      return CODE_LANGUAGES;
    }
    return [...CODE_LANGUAGES, { value: rawLang, label: rawLang }];
  }, [rawLang]);

  const handleCopyCode = useCallback(async () => {
    try {
      await navigator.clipboard.writeText(codeText);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1500);
    } catch {
      // clipboard unavailable
    }
  }, [codeText]);

  const handleCopySvg = useCallback(async () => {
    if (!latestSvgRef.current) return;
    try {
      await navigator.clipboard.writeText(latestSvgRef.current);
      setSvgCopied(true);
      window.setTimeout(() => setSvgCopied(false), 1500);
    } catch {
      // clipboard unavailable
    }
  }, []);

  const lineNumbers = useMemo(() => {
    const arr: number[] = [];
    for (let i = 1; i <= lineCount; i++) arr.push(i);
    return arr;
  }, [lineCount]);

  const showSource = !isMermaid || mmdMode !== 'preview';
  const showPreview = isMermaid && mmdMode !== 'source';

  return (
    <NodeViewWrapper className={`wb-code-block ${isMermaid ? 'is-mermaid' : ''}`}>
      <div className="wb-code-header" contentEditable={false}>
        <div className="wb-code-header-left">
          {isMermaid ? (
            <span className="wb-code-mmd-badge">
              <BlockTypeIcon id="mermaid" size={13} />
              <span>Mermaid 图表</span>
            </span>
          ) : null}
          <select
            className="wb-code-lang-select"
            aria-label="代码块语言"
            value={rawLang}
            disabled={readOnly}
            onChange={(e) => {
              const nextLang = e.target.value;
              updateAttributes({ language: nextLang || null });
              if (nextLang === 'mermaid') {
                setMmdMode(codeText.trim() ? 'preview' : 'split');
              }
            }}
          >
            {languageOptions.map((opt) => (
              <option key={opt.value || '__plain__'} value={opt.value}>
                {opt.label}
              </option>
            ))}
          </select>
        </div>

        <div className="wb-code-header-right">
          {isMermaid ? (
            <div className="wb-code-mmd-tabs" role="group" aria-label="Mermaid 视图模式">
              {(['preview', 'split', 'source'] as MermaidViewMode[]).map((mode) => (
                <button
                  key={mode}
                  type="button"
                  className={`wb-code-mmd-tab ${mmdMode === mode ? 'is-active' : ''}`}
                  onClick={() => setMmdMode(mode)}
                >
                  {mode === 'preview' ? '预览' : mode === 'split' ? '分屏' : '源码'}
                </button>
              ))}
            </div>
          ) : null}

          {isMermaid && showPreview ? (
            <>
              <button
                type="button"
                className="wb-code-action-btn"
                title="全屏查看并缩放图表"
                aria-label="全屏查看 Mermaid 图表"
                disabled={!latestSvg}
                onClick={() => setFullscreenOpen(true)}
              >
                <Maximize2 size={12} />
                <span>全屏</span>
              </button>
              <button
                type="button"
                className="wb-code-action-btn"
                title="复制 SVG 源码"
                aria-label="复制 SVG"
                onClick={() => void handleCopySvg()}
              >
                {svgCopied ? <Check size={12} /> : <Download size={12} />}
                <span>{svgCopied ? '已复制' : 'SVG'}</span>
              </button>
            </>
          ) : null}

          <button
            type="button"
            className="wb-code-action-btn"
            title={isMermaid ? '复制 Mermaid 源码' : '复制代码'}
            aria-label="复制代码"
            onClick={() => void handleCopyCode()}
          >
            {copied ? <Check size={12} /> : <Copy size={12} />}
            <span>{copied ? '已复制' : isMermaid ? '源码' : '复制'}</span>
          </button>
        </div>
      </div>

      {isMermaid && showPreview ? (
        <div
          className="wb-mmd-stage"
          contentEditable={false}
          onDoubleClick={() => {
            if (latestSvg) {
              setFullscreenOpen(true);
            } else if (!readOnly) {
              setMmdMode('split');
            }
          }}
        >
          <Suspense fallback={<div className="wb-mmd-empty">正在加载图表引擎…</div>}>
            <LazyMermaidPreview
              code={codeText}
              onSvgReady={(svg) => {
                latestSvgRef.current = svg;
                setLatestSvg(svg);
              }}
            />
          </Suspense>
          {latestSvg ? (
            <button
              type="button"
              className="wb-mmd-expand-fab"
              title="全屏查看（支持滚轮缩放与拖拽）"
              aria-label="全屏查看 Mermaid 图表"
              onClick={(e) => {
                e.stopPropagation();
                setFullscreenOpen(true);
              }}
            >
              <Maximize2 size={13} />
              <span>全屏</span>
            </button>
          ) : null}
        </div>
      ) : null}

      {isMermaid && fullscreenOpen && latestSvg ? (
        <Suspense fallback={null}>
          <LazyMermaidFullscreenDialog
            open={fullscreenOpen}
            onOpenChange={setFullscreenOpen}
            svgHtml={latestSvg}
          />
        </Suspense>
      ) : null}

      <div className={`wb-code-body ${!showSource ? 'wb-mmd-code-hidden' : ''}`}>
        <div className="wb-code-gutter tnum" contentEditable={false} aria-hidden="true">
          {lineNumbers.map((n) => (
            <div key={n} className="wb-code-ln">
              {n}
            </div>
          ))}
        </div>
        <pre className="wb-code-pre">
          <NodeViewContent<'code'> as="code" className={rawLang ? `language-${rawLang}` : undefined} />
        </pre>
      </div>
    </NodeViewWrapper>
  );
}

export const BuddeCodeBlock = CodeBlock.configure({
  languageClassPrefix: 'language-',
  exitOnTripleEnter: true,
  exitOnArrowDown: true,
}).extend({
  addNodeView() {
    return ReactNodeViewRenderer(CodeBlockNodeView);
  },
});
