import { useEffect, useMemo, useRef, useState } from 'react';
import { Node, NodeViewWrapper, ReactNodeViewRenderer, mergeAttributes, type NodeViewProps } from '@tiptap/react';
import { FileCode2, Maximize2, RefreshCw, Trash2 } from 'lucide-react';
import { artifactsApi } from '../../../shared/api/endpoints';
import type { ArtifactSessionResponse } from '../../../shared/api/types';
import { resolveEffectiveTheme, useLayoutStore } from '../../../app/stores/layoutStore';
import { Dialog } from '../../../shared/ui/Dialog';
import { isSafeHttpUrl, validateSandboxAttributes } from '../../artifacts/bridge/sandboxOriginGuard';
import { attachArtifactMessageBridge, postThemeSyncToArtifact } from '../../artifacts/bridge/postMessageBridge';

const ULID_RE = /^[0-9A-HJKMNP-TV-Z]{26}$/;
const HEIGHT_PRESETS = [360, 480, 680];
const SANDBOX_PERMISSIONS_POLICY =
  "camera 'none'; microphone 'none'; geolocation 'none'; payment 'none'; usb 'none'; clipboard-read 'none'; clipboard-write 'none'";

function ArtifactEmbedView({ node, updateAttributes, deleteNode, editor }: NodeViewProps) {
  const nodeId = String(node.attrs.nodeId ?? '');
  const height = Number(node.attrs.height) || 420;
  const readOnly = !editor.isEditable;
  const themeScheme = useLayoutStore((s) => s.themeScheme);

  const [session, setSession] = useState<ArtifactSessionResponse | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [nonce, setNonce] = useState(0);
  const [fullscreen, setFullscreen] = useState(false);
  const [ephemeralHeight, setEphemeralHeight] = useState<number | null>(null);
  const iframeRef = useRef<HTMLIFrameElement>(null);

  useEffect(() => {
    setEphemeralHeight(null);
  }, [height, nodeId]);

  useEffect(() => {
    if (!ULID_RE.test(nodeId)) {
      setError('无效的交互页节点 ID');
      return;
    }
    let active = true;
    setError(null);

    const load = async () => {
      try {
        const res = await artifactsApi.session(nodeId);
        if (active) setSession(res);
      } catch (err) {
        if (active) setError(err instanceof Error ? err.message : '加载沙箱会话失败');
      }
    };
    void load();

    // Auto-refresh 15-minute sandbox session every 12 minutes while embedded block stays mounted.
    const timer = window.setInterval(() => void load(), 12 * 60 * 1000);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, [nodeId, nonce]);

  const guard = useMemo(() => (session ? validateSandboxAttributes(session) : null), [session]);
  const safeEntryUrl = session && isSafeHttpUrl(session.entry_url) ? session.entry_url : null;

  useEffect(() => {
    if (!guard) return;
    return attachArtifactMessageBridge(
      iframeRef,
      guard.expectedMessageOrigin,
      'inline_card',
      (h) => setEphemeralHeight(h)
    );
  }, [guard]);

  useEffect(() => {
    if (!guard) return;
    const syncTheme = () => {
      postThemeSyncToArtifact(iframeRef.current, guard.expectedMessageOrigin, resolveEffectiveTheme(themeScheme));
    };
    syncTheme();
    if (themeScheme !== 'system' || typeof window === 'undefined' || !window.matchMedia) return;
    const mq = window.matchMedia('(prefers-color-scheme: dark)');
    mq.addEventListener('change', syncTheme);
    return () => mq.removeEventListener('change', syncTheme);
  }, [themeScheme, guard, fullscreen]);

  const frameHeight = ephemeralHeight ?? height;
  const renderIframe = (fullHeight: boolean) =>
    session && guard && safeEntryUrl ? (
      <iframe
        ref={iframeRef}
        src={safeEntryUrl}
        title={`HTML 沙箱 ${nodeId}`}
        sandbox={guard.sandboxAttr}
        referrerPolicy="no-referrer"
        allow={SANDBOX_PERMISSIONS_POLICY}
        loading={fullHeight ? undefined : 'lazy'}
        onLoad={() =>
          postThemeSyncToArtifact(
            iframeRef.current,
            guard.expectedMessageOrigin,
            resolveEffectiveTheme(themeScheme)
          )
        }
        className={fullHeight ? 'wb-artifact-frame is-fill' : 'wb-artifact-frame'}
        style={fullHeight ? undefined : { height: `${frameHeight}px` }}
      />
    ) : null;

  return (
    <NodeViewWrapper className="wb-embed-card" contentEditable={false}>
      <div className="wb-embed-head">
        <span className="wb-embed-title">
          <FileCode2 size={13} aria-hidden="true" />
          <span>交互式 HTML 沙箱</span>
          <code className="wb-mono-chip">{nodeId.slice(-6)}</code>
        </span>
        <div className="wb-embed-actions">
          <button
            type="button"
            className="budde-icon-btn"
            style={{ width: '24px', height: '24px' }}
            title="刷新沙箱"
            aria-label="刷新沙箱"
            onClick={() => setNonce((n) => n + 1)}
          >
            <RefreshCw size={12} />
          </button>
          {!readOnly ? (
            <>
              <select
                className="wb-embed-height-select"
                aria-label="调整嵌入高度"
                value={height}
                onChange={(e) => updateAttributes({ height: Number(e.target.value) })}
              >
                {Array.from(new Set([...HEIGHT_PRESETS, height]))
                  .sort((a, b) => a - b)
                  .map((h) => (
                    <option key={h} value={h}>
                      {h}px
                    </option>
                  ))}
              </select>
              <button
                type="button"
                className="budde-icon-btn"
                style={{ width: '24px', height: '24px' }}
                title="移除嵌入块"
                aria-label="移除嵌入块"
                onClick={() => deleteNode()}
              >
                <Trash2 size={12} />
              </button>
            </>
          ) : null}
          {safeEntryUrl ? (
            <button
              type="button"
              className="budde-icon-btn"
              style={{ width: '24px', height: '24px' }}
              title="沙箱内全屏预览"
              aria-label="沙箱内全屏预览"
              onClick={() => setFullscreen(true)}
            >
              <Maximize2 size={12} />
            </button>
          ) : null}
        </div>
      </div>

      {error ? (
        <div className="wb-embed-fallback">{error}</div>
      ) : !session ? (
        <div className="wb-embed-fallback">正在加载安全沙箱…</div>
      ) : !safeEntryUrl ? (
        <div className="wb-embed-fallback">沙箱入口地址无效，已拒绝渲染</div>
      ) : fullscreen ? (
        <div className="wb-embed-fallback">正在全屏安全沙箱中预览…</div>
      ) : (
        renderIframe(false)
      )}

      <Dialog
        open={fullscreen}
        onOpenChange={setFullscreen}
        title={`交互式 HTML 沙箱 · ${nodeId.slice(-6)}`}
        className="wb-artifact-fullscreen-dialog"
      >
        {fullscreen ? <div className="wb-artifact-fullscreen-stage">{renderIframe(true)}</div> : null}
      </Dialog>
    </NodeViewWrapper>
  );
}

export const ArtifactEmbedNode = Node.create({
  name: 'artifactEmbed',
  group: 'block',
  atom: true,
  selectable: true,

  addAttributes() {
    return {
      nodeId: {
        default: '',
        parseHTML: (el) => el.getAttribute('data-budde-artifact-embed') ?? '',
      },
      height: {
        default: 420,
        parseHTML: (el) => {
          const n = Number(el.getAttribute('data-height'));
          return Number.isFinite(n) && n >= 160 && n <= 1200 ? n : 420;
        },
      },
    };
  },

  parseHTML() {
    return [{ tag: 'div[data-budde-artifact-embed]' }];
  },

  renderHTML({ HTMLAttributes, node }) {
    return [
      'div',
      mergeAttributes(HTMLAttributes, {
        'data-budde-artifact-embed': String(node.attrs.nodeId ?? ''),
        'data-height': String(Number(node.attrs.height) || 420),
      }),
    ];
  },

  addNodeView() {
    return ReactNodeViewRenderer(ArtifactEmbedView);
  },
});
