import { Node, NodeViewWrapper, ReactNodeViewRenderer, mergeAttributes, type NodeViewProps } from '@tiptap/react';
import { useQuery } from '@tanstack/react-query';
import { FileText } from 'lucide-react';
import { nodesApi } from '../../../shared/api/endpoints';

const ULID_RE = /^[0-9A-HJKMNP-TV-Z]{26}$/;

function WikiLinkView({ node }: NodeViewProps) {
  const nodeId = String(node.attrs.nodeId ?? '');
  const anchor = String(node.attrs.anchor ?? '').trim();
  const alias = String(node.attrs.alias ?? '').trim();

  const resolvedQuery = useQuery({
    queryKey: ['node-title-ref', nodeId],
    queryFn: () => nodesApi.get(nodeId),
    enabled: !alias && ULID_RE.test(nodeId),
    staleTime: 5 * 60 * 1000,
    retry: false,
  });

  const label = alias || resolvedQuery.data?.title || (nodeId ? `文档 ${nodeId.slice(-6)}` : '无效链接');
  const titleHint = anchor ? `${label} #${anchor} · 点击跳转` : `${label} · 点击跳转`;

  const handleOpen = () => {
    if (!ULID_RE.test(nodeId)) return;
    window.dispatchEvent(
      new CustomEvent('budde:open-node', {
        detail: {
          nodeId,
          spaceId: resolvedQuery.data?.space_id,
          nodeKind: resolvedQuery.data?.node_kind,
          title: label,
          anchor: anchor || undefined,
        },
      })
    );
  };

  return (
    <NodeViewWrapper as="span" className="wb-wikilink-wrap" contentEditable={false}>
      <button
        type="button"
        className="wb-wikilink-pill"
        title={titleHint}
        onClick={(e) => {
          e.preventDefault();
          e.stopPropagation();
          handleOpen();
        }}
      >
        <FileText size={11} className="wb-wikilink-icon" aria-hidden="true" />
        <span className="wb-wikilink-label">{label}</span>
        {anchor ? <span className="wb-wikilink-anchor">#{anchor}</span> : null}
      </button>
    </NodeViewWrapper>
  );
}

export const WikiLinkNode = Node.create({
  name: 'wikiLink',
  group: 'inline',
  inline: true,
  atom: true,
  selectable: true,

  addAttributes() {
    return {
      nodeId: {
        default: '',
        parseHTML: (el) => {
          const id = el.getAttribute('data-budde-wikilink') ?? '';
          return ULID_RE.test(id) ? id : '';
        },
      },
      anchor: {
        default: '',
        parseHTML: (el) => el.getAttribute('data-budde-anchor') ?? '',
      },
      alias: {
        default: '',
        parseHTML: (el) => el.getAttribute('data-budde-alias') ?? '',
      },
    };
  },

  parseHTML() {
    return [{ tag: 'span[data-budde-wikilink]' }];
  },

  renderHTML({ HTMLAttributes, node }) {
    const attrs: Record<string, string> = {
      'data-budde-wikilink': String(node.attrs.nodeId ?? ''),
    };
    if (node.attrs.anchor) attrs['data-budde-anchor'] = String(node.attrs.anchor);
    if (node.attrs.alias) attrs['data-budde-alias'] = String(node.attrs.alias);
    return ['span', mergeAttributes(HTMLAttributes, attrs)];
  },

  addNodeView() {
    return ReactNodeViewRenderer(WikiLinkView);
  },
});
