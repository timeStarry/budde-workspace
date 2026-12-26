import { useState } from 'react';
import { Node, NodeViewWrapper, ReactNodeViewRenderer, mergeAttributes, type NodeViewProps } from '@tiptap/react';
import { Check, Copy, Lock } from 'lucide-react';
import { secretsApi } from '../../../shared/api/endpoints';
import { useToastStore } from '../../../shared/ui/Toast';
import { copyToClipboard } from '../../../shared/utils/copyText';

const SECRET_SLUG_RE = /^[a-z0-9][a-z0-9._-]{0,95}$/;

export interface SecretHandleNodeOptions {
  getSpaceId: () => string;
}

function SecretHandleView({ node, extension }: NodeViewProps) {
  const slug = String(node.attrs.slug ?? '');
  const pushToast = useToastStore((s) => s.push);
  const [copied, setCopied] = useState(false);
  const [busy, setBusy] = useState(false);

  const handleCopySecretValue = async () => {
    const getSpaceId = (extension.options as SecretHandleNodeOptions).getSpaceId;
    const spaceId = getSpaceId ? getSpaceId() : '';
    if (!spaceId || !SECRET_SLUG_RE.test(slug) || busy) return;
    setBusy(true);
    try {
      const res = await secretsApi.revealBySlug(spaceId, slug);
      const ok = await copyToClipboard(res.value);
      if (ok) {
        setCopied(true);
        pushToast(`已复制凭据 ${slug} 的明文值（已记录审计）`, 'ok');
        window.setTimeout(() => setCopied(false), 1800);
      } else {
        pushToast('复制到剪贴板失败', 'danger');
      }
    } catch (err) {
      pushToast(err instanceof Error ? err.message : `未找到凭据 ${slug}（请在设置 → 密文凭据库中创建）`, 'warn');
    } finally {
      setBusy(false);
    }
  };

  return (
    <NodeViewWrapper as="span" className="wb-secret-pill" contentEditable={false}>
      <Lock size={11} className="wb-secret-pill-icon" aria-hidden="true" />
      <span className="wb-secret-pill-slug">{slug}</span>
      <button
        type="button"
        className="wb-secret-pill-btn"
        title={`复制密文 ${slug} 的值（需本人登录态，自动记录审计）`}
        aria-label={`复制密文 ${slug} 的值`}
        disabled={busy}
        onClick={(e) => {
          e.preventDefault();
          e.stopPropagation();
          void handleCopySecretValue();
        }}
      >
        {copied ? <Check size={10} /> : <Copy size={10} />}
      </button>
    </NodeViewWrapper>
  );
}

export const SecretHandleNode = Node.create<SecretHandleNodeOptions>({
  name: 'secretHandle',
  group: 'inline',
  inline: true,
  atom: true,
  selectable: true,

  addOptions() {
    return {
      getSpaceId: () => '',
    };
  },

  addAttributes() {
    return {
      slug: {
        default: '',
        parseHTML: (el) => {
          const v = el.getAttribute('data-budde-secret') ?? '';
          return SECRET_SLUG_RE.test(v) ? v : '';
        },
      },
    };
  },

  parseHTML() {
    return [{ tag: 'span[data-budde-secret]' }];
  },

  renderHTML({ HTMLAttributes, node }) {
    return [
      'span',
      mergeAttributes(HTMLAttributes, {
        'data-budde-secret': String(node.attrs.slug ?? ''),
      }),
    ];
  },

  addNodeView() {
    return ReactNodeViewRenderer(SecretHandleView);
  },
});
