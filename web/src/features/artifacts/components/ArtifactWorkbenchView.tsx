import { lazy, Suspense, useEffect, useMemo, useRef, useState } from 'react';
import { Download, Maximize2, RefreshCw, ShieldAlert } from 'lucide-react';
import { artifactsApi } from '../../../shared/api/endpoints';
import type { ArtifactSessionResponse, NodeDetail } from '../../../shared/api/types';
import { resolveEffectiveTheme, useLayoutStore } from '../../../app/stores/layoutStore';
import type { ArtifactViewMode } from '../../../app/stores/tabsStore';
import { useToastStore } from '../../../shared/ui/Toast';
import { Dialog } from '../../../shared/ui/Dialog';
import { isSafeHttpUrl, validateSandboxAttributes } from '../bridge/sandboxOriginGuard';
import { attachArtifactMessageBridge, postThemeSyncToArtifact } from '../bridge/postMessageBridge';

const LazyCodeMirror = lazy(() =>
  import('../../editor/components/CodeMirrorCanvas').then((m) => ({ default: m.CodeMirrorCanvas }))
);

export function ArtifactWorkbenchView({
  node,
  viewMode,
  onSaved,
}: {
  node: NodeDetail;
  viewMode: ArtifactViewMode;
  onSaved: () => void;
}) {
  const pushToast = useToastStore((s) => s.push);
  const themeScheme = useLayoutStore((s) => s.themeScheme);
  const [session, setSession] = useState<ArtifactSessionResponse | null>(null);
  const [frameKey, setFrameKey] = useState(0);
  const [runtimeHeight, setRuntimeHeight] = useState(640);
  const [fullscreen, setFullscreen] = useState(false);
  const [sourceHTML, setSourceHTML] = useState('');
  const [error, setError] = useState('');
  const iframeRef = useRef<HTMLIFrameElement>(null);

  useEffect(() => {
    let active = true;
    setError('');
    artifactsApi
      .session(node.id)
      .then((res) => {
        if (active) setSession(res);
      })
      .catch((err: Error) => {
        if (active) setError(err.message);
      });
    return () => {
      active = false;
    };
  }, [node.id, node.current_revision, frameKey]);

  useEffect(() => {
    if (viewMode === 'preview') return;
    artifactsApi
      .files(node.id)
      .then((list) => artifactsApi.fileContent(node.id, list.entry_path))
      .then((res) => setSourceHTML(res.content))
      .catch(() => {});
  }, [node.id, node.current_revision, viewMode]);

  const guard = useMemo(() => (session ? validateSandboxAttributes(session) : null), [session]);
  const safeEntryUrl = session && isSafeHttpUrl(session.entry_url) ? session.entry_url : null;

  useEffect(() => {
    if (!guard) return;
    return attachArtifactMessageBridge(
      iframeRef,
      guard.expectedMessageOrigin,
      'standalone',
      (h) => setRuntimeHeight(h)
    );
  }, [guard]);

  useEffect(() => {
    if (!guard) return;
    postThemeSyncToArtifact(iframeRef.current, guard.expectedMessageOrigin, resolveEffectiveTheme(themeScheme));
  }, [themeScheme, guard]);

  const saveSingleHTML = async () => {
    try {
      await artifactsApi.updateSingle(node.id, {
        expected_revision: node.current_revision,
        content_html: sourceHTML,
        summary: 'Updated HTML source',
      });
      setFrameKey((k) => k + 1);
      onSaved();
      pushToast('HTML 产物已更新并生成新版本', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '保存失败', 'danger');
    }
  };

  const sandboxIframe =
    session && guard && safeEntryUrl ? (
      <iframe
        key={frameKey}
        ref={iframeRef}
        src={safeEntryUrl}
        title={`HTML 产物预览：${node.title}`}
        sandbox={guard.sandboxAttr}
        referrerPolicy="no-referrer"
        allow="camera 'none'; microphone 'none'; geolocation 'none'; payment 'none'; usb 'none'; clipboard-read 'none'; clipboard-write 'none'"
        loading="lazy"
        onLoad={() =>
          postThemeSyncToArtifact(
            iframeRef.current,
            guard.expectedMessageOrigin,
            resolveEffectiveTheme(themeScheme)
          )
        }
        className="wb-artifact-frame"
        style={{ height: `${runtimeHeight}px` }}
      />
    ) : null;

  return (
    <div className="wb-workspace-main" style={{ display: 'flex', flexDirection: 'column' }}>
      {session?.degraded_reason === 'wildcard_sandbox_domain_required' ? (
        <div className="wb-banner is-warn" role="status">
          <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px' }}>
            <ShieldAlert size={14} /> 当前运行于不透明源降级模式（轨道 B）；多文件动态 fetch 建议配置泛域名沙箱（如 *.sandbox.localhost）
          </span>
        </div>
      ) : null}

      <div className="wb-artifact-card-head">
        <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px' }}>
          <strong>{session?.bundle_kind === 'multi_file' ? '多文件静态包' : '单文件 HTML'}</strong>
          <span className="wb-badge">{session?.csp_profile ?? 'strict_offline'}</span>
        </span>
        <span style={{ display: 'inline-flex', alignItems: 'center', gap: '4px' }}>
          <button type="button" className="budde-icon-btn" aria-label="重载沙箱" onClick={() => setFrameKey((k) => k + 1)}>
            <RefreshCw size={13} />
          </button>
          <button type="button" className="budde-icon-btn" aria-label="全屏预览" onClick={() => setFullscreen(true)}>
            <Maximize2 size={13} />
          </button>
          <a className="budde-icon-btn" href={artifactsApi.downloadUrl(node.id)} aria-label="下载产物">
            <Download size={13} />
          </a>
        </span>
      </div>

      {error ? (
        <div className="auth-error" style={{ margin: '16px' }}>{error}</div>
      ) : viewMode === 'source' ? (
        <div style={{ flex: 1, minHeight: '420px' }}>
          <Suspense fallback={<div style={{ padding: '24px' }}>加载源码编辑器…</div>}>
            <LazyCodeMirror
              value={sourceHTML}
              language="html"
              readOnly={session?.bundle_kind === 'multi_file'}
              onChange={setSourceHTML}
              onSave={() => void saveSingleHTML()}
            />
          </Suspense>
        </div>
      ) : viewMode === 'split' ? (
        <div className="wb-split-grid">
          <div className="wb-split-pane is-source" style={{ width: '50%' }}>
            <Suspense fallback={<div style={{ padding: '24px' }}>加载源码…</div>}>
              <LazyCodeMirror
                value={sourceHTML}
                language="html"
                readOnly={session?.bundle_kind === 'multi_file'}
                onChange={setSourceHTML}
                onSave={() => void saveSingleHTML()}
              />
            </Suspense>
          </div>
          <div className="wb-split-pane" style={{ flex: 1 }}>{fullscreen ? null : sandboxIframe}</div>
        </div>
      ) : (
        <div style={{ flex: 1 }}>{fullscreen ? null : sandboxIframe}</div>
      )}

      <Dialog open={fullscreen} onOpenChange={setFullscreen} title={`${node.title} — 全屏预览`}>
        {fullscreen ? <div style={{ width: '100%', height: '75dvh' }}>{sandboxIframe}</div> : null}
      </Dialog>
    </div>
  );
}
