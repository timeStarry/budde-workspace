import { useEffect, useState } from 'react';
import { Node, NodeViewWrapper, ReactNodeViewRenderer, mergeAttributes, type NodeViewProps } from '@tiptap/react';
import DOMPurify from 'dompurify';
import { ExternalLink, RefreshCw, Shapes, Trash2 } from 'lucide-react';
import { canvasApi } from '../../../shared/api/endpoints';

const ULID_RE = /^[0-9A-HJKMNP-TV-Z]{26}$/;
const HEIGHT_PRESETS = [320, 440, 640];

function CanvasEmbedView({ node, updateAttributes, deleteNode, editor }: NodeViewProps) {
  const nodeId = String(node.attrs.nodeId ?? '');
  const height = Number(node.attrs.height) || 440;
  const readOnly = !editor.isEditable;

  const [svgHtml, setSvgHtml] = useState<string>('');
  const [title, setTitle] = useState<string>('画板图表');
  const [spaceId, setSpaceId] = useState<string>('');
  const [error, setError] = useState<string | null>(null);
  const [nonce, setNonce] = useState(0);

  useEffect(() => {
    if (!ULID_RE.test(nodeId)) {
      setError('无效的画板节点 ID');
      return;
    }
    let active = true;
    setError(null);
    canvasApi
      .get(nodeId)
      .then((res) => {
        if (!active) return;
        setTitle(res.title || '画板图表');
        setSpaceId(res.space_id);
        if (res.preview_svg) {
          setSvgHtml(
            DOMPurify.sanitize(res.preview_svg, {
              USE_PROFILES: { svg: true, svgFilters: true },
              ADD_ATTR: ['dominant-baseline', 'text-anchor', 'marker-end', 'marker-start'],
              FORBID_TAGS: [
                'style',
                'a',
                'script',
                'foreignObject',
                'animate',
                'animateMotion',
                'animateTransform',
                'set',
                'image',
                'feImage',
              ],
            })
          );
        } else {
          setSvgHtml('');
        }
      })
      .catch((err) => {
        if (active) setError(err instanceof Error ? err.message : '加载画板预览失败');
      });
    return () => {
      active = false;
    };
  }, [nodeId, nonce]);

  const heightOptions = Array.from(new Set([...HEIGHT_PRESETS, height])).sort((a, b) => a - b);

  return (
    <NodeViewWrapper className="wb-embed-card" contentEditable={false}>
      <div className="wb-embed-head">
        <span className="wb-embed-title">
          <Shapes size={13} aria-hidden="true" />
          <span>{title}</span>
          <code className="wb-mono-chip">{nodeId.slice(-6)}</code>
        </span>
        <div className="wb-embed-actions">
          <button
            type="button"
            className="budde-icon-btn"
            style={{ width: '24px', height: '24px' }}
            title="刷新预览"
            aria-label="刷新画板预览"
            onClick={() => setNonce((n) => n + 1)}
          >
            <RefreshCw size={12} />
          </button>
          {!readOnly ? (
            <>
              <select
                className="wb-embed-height-select"
                aria-label="调整画板预览高度"
                value={height}
                onChange={(e) => updateAttributes({ height: Number(e.target.value) })}
              >
                {heightOptions.map((h) => (
                  <option key={h} value={h}>
                    {h}px
                  </option>
                ))}
              </select>
              <button
                type="button"
                className="budde-icon-btn"
                style={{ width: '24px', height: '24px' }}
                title="移除画板嵌入"
                aria-label="移除画板嵌入"
                onClick={() => deleteNode()}
              >
                <Trash2 size={12} />
              </button>
            </>
          ) : null}
          {spaceId ? (
            <button
              type="button"
              className="budde-btn is-compact"
              onClick={() =>
                window.dispatchEvent(
                  new CustomEvent('budde:open-node', { detail: { nodeId, spaceId, title } })
                )
              }
            >
              <ExternalLink size={11} /> 在画板中编辑
            </button>
          ) : null}
        </div>
      </div>

      {error ? (
        <div className="wb-embed-fallback">{error}</div>
      ) : svgHtml ? (
        <div
          className="wb-canvas-embed-svg"
          style={{ maxHeight: `${height}px` }}
          dangerouslySetInnerHTML={{ __html: svgHtml }}
        />
      ) : (
        <div className="wb-embed-fallback">画板为空，点击右上角「在画板中编辑」开始绘制或生成语义图。</div>
      )}
    </NodeViewWrapper>
  );
}

export const CanvasEmbedNode = Node.create({
  name: 'canvasEmbed',
  group: 'block',
  atom: true,
  selectable: true,

  addAttributes() {
    return {
      nodeId: {
        default: '',
        parseHTML: (el) => el.getAttribute('data-budde-canvas-embed') ?? '',
      },
      height: {
        default: 440,
        parseHTML: (el) => {
          const n = Number(el.getAttribute('data-height'));
          return Number.isFinite(n) && n >= 160 && n <= 1200 ? n : 440;
        },
      },
    };
  },

  parseHTML() {
    return [{ tag: 'div[data-budde-canvas-embed]' }];
  },

  renderHTML({ HTMLAttributes, node }) {
    return [
      'div',
      mergeAttributes(HTMLAttributes, {
        'data-budde-canvas-embed': String(node.attrs.nodeId ?? ''),
        'data-height': String(Number(node.attrs.height) || 440),
      }),
    ];
  },

  addNodeView() {
    return ReactNodeViewRenderer(CanvasEmbedView);
  },
});
