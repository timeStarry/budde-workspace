import './excalidrawAssetPath';
import { useCallback, useEffect, useRef, useState } from 'react';
import { Excalidraw, exportToSvg, MainMenu } from '@excalidraw/excalidraw';
import '@excalidraw/excalidraw/index.css';
import { Check, Copy, Loader2, Save, Sparkles } from 'lucide-react';
import { canvasApi, nodesApi } from '../../shared/api/endpoints';
import type { CanvasDetail, SemanticDiagram } from '../../shared/api/types';
import { resolveEffectiveTheme, useLayoutStore } from '../../app/stores/layoutStore';
import { Button } from '../../shared/ui/Button';
import { Dialog } from '../../shared/ui/Dialog';
import { useToastStore } from '../../shared/ui/Toast';
import { copyToClipboard } from '../../shared/utils/copyText';
import { isSafeHttpUrl } from '../artifacts/bridge/sandboxOriginGuard';

const SAMPLE_ARCH_DIAGRAM: SemanticDiagram = {
  title: '系统架构示例',
  direction: 'LR',
  style: 'clean',
  groups: [
    { id: 'edge', label: '接入层', tone: 'blue', node_ids: ['gw'] },
    { id: 'core', label: '业务服务', tone: 'teal', node_ids: ['api', 'mcp'] },
    { id: 'data', label: '存储层', tone: 'purple', node_ids: ['pg', 'blob'] },
  ],
  nodes: [
    { id: 'gw', label: 'Nginx 网关', subtitle: 'TLS / 域隔离', shape: 'rectangle', tone: 'blue' },
    { id: 'api', label: 'Workspace API', subtitle: 'REST / SSE', shape: 'rectangle', tone: 'teal' },
    { id: 'mcp', label: 'MCP 服务', subtitle: 'Agent 协同', shape: 'diamond', tone: 'amber' },
    { id: 'pg', label: 'PostgreSQL 16', subtitle: '文档与元数据', shape: 'database', tone: 'purple' },
    { id: 'blob', label: 'CAS 对象存储', subtitle: '图片与沙箱', shape: 'database', tone: 'green' },
  ],
  edges: [
    { from: 'gw', to: 'api', label: 'HTTPS' },
    { from: 'gw', to: 'mcp', label: 'JSON-RPC', dashed: true },
    { from: 'api', to: 'pg', label: 'SQL' },
    { from: 'api', to: 'blob', label: 'SHA-256' },
    { from: 'mcp', to: 'pg', label: '读写' },
  ],
};

export interface ExcalidrawCanvasEditorProps {
  nodeId: string;
  spaceId: string;
  initialTitle: string;
  readOnly?: boolean;
  onTitleUpdated?: (nextTitle: string) => void;
}

export default function ExcalidrawCanvasEditor({
  nodeId,
  initialTitle,
  readOnly = false,
  onTitleUpdated,
}: ExcalidrawCanvasEditorProps) {
  const pushToast = useToastStore((s) => s.push);
  const themeScheme = useLayoutStore((s) => s.themeScheme);
  const [domTheme, setDomTheme] = useState<'light' | 'dark'>(() => resolveEffectiveTheme(themeScheme));

  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [title, setTitle] = useState(initialTitle);
  const [detail, setDetail] = useState<CanvasDetail | null>(null);
  const [revision, setRevision] = useState(1);
  const [saving, setSaving] = useState(false);
  const [dirty, setDirty] = useState(false);
  const [embedCopied, setEmbedCopied] = useState(false);
  const [semanticOpen, setSemanticOpen] = useState(false);
  const [semanticText, setSemanticText] = useState(() =>
    JSON.stringify(SAMPLE_ARCH_DIAGRAM, null, 2)
  );
  const [semanticBusy, setSemanticBusy] = useState(false);
  const [sceneKey, setSceneKey] = useState(0);

  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const excalidrawApiRef = useRef<any>(null);
  const revRef = useRef(1);
  const dirtyRef = useRef(false);
  const saveTimerRef = useRef<number | null>(null);
  const hydratedRef = useRef(false);
  const lastSavedSigRef = useRef<string>('');
  const centeredKeyRef = useRef<number>(-1);
  revRef.current = revision;
  dirtyRef.current = dirty;

  const computeSceneSig = useCallback((elements: unknown): string => {
    if (!Array.isArray(elements)) return '0';
    let sum = 0;
    let deleted = 0;
    for (const el of elements as Array<{ version?: number; isDeleted?: boolean }>) {
      sum += el.version ?? 0;
      if (el.isDeleted) deleted += 1;
    }
    return `${elements.length}:${deleted}:${sum}`;
  }, []);

  // Keep Excalidraw theme synced with Budde's active light/dark scheme.
  useEffect(() => {
    const sync = () => {
      const ds = document.documentElement.dataset.scheme;
      if (ds === 'light' || ds === 'dark') setDomTheme(ds);
      else setDomTheme(resolveEffectiveTheme(themeScheme));
    };
    sync();
    const mo = new MutationObserver(sync);
    mo.observe(document.documentElement, { attributes: true, attributeFilter: ['data-scheme'] });
    return () => mo.disconnect();
  }, [themeScheme]);

  const loadCanvas = useCallback(async () => {
    setLoading(true);
    setError(null);
    hydratedRef.current = false;
    try {
      const data = await canvasApi.get(nodeId);
      setDetail(data);
      setTitle(data.title);
      setRevision(data.revision);
      revRef.current = data.revision;
      setDirty(false);
      dirtyRef.current = false;
      const loadedEls = (data.scene_json as { elements?: unknown[] } | undefined)?.elements ?? [];
      lastSavedSigRef.current = computeSceneSig(loadedEls);
      if (data.semantic_json) {
        setSemanticText(JSON.stringify(data.semantic_json, null, 2));
      }
      setSceneKey((k) => k + 1);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载画板失败');
    } finally {
      setLoading(false);
      window.setTimeout(() => {
        hydratedRef.current = true;
      }, 250);
    }
  }, [nodeId, computeSceneSig]);

  useEffect(() => {
    void loadCanvas();
    return () => {
      if (saveTimerRef.current !== null) window.clearTimeout(saveTimerRef.current);
    };
  }, [loadCanvas]);

  const performSave = useCallback(async () => {
    if (readOnly || !excalidrawApiRef.current) return;
    if (saveTimerRef.current !== null) {
      window.clearTimeout(saveTimerRef.current);
      saveTimerRef.current = null;
    }
    const elements = excalidrawApiRef.current.getSceneElements();
    const appState = excalidrawApiRef.current.getAppState();
    const files = excalidrawApiRef.current.getFiles();

    const scenePayload: Record<string, unknown> = {
      type: 'excalidraw',
      version: 2,
      source: 'budde-workspace',
      elements,
      appState: {
        gridSize: appState?.gridSize ?? 20,
        viewBackgroundColor: appState?.viewBackgroundColor ?? '#ffffff',
      },
      files,
    };

    let previewSvg = '';
    try {
      if (Array.isArray(elements) && elements.some((el: { isDeleted?: boolean }) => !el.isDeleted)) {
        const svgEl = await exportToSvg({
          elements,
          appState: { ...appState, exportBackground: true, viewBackgroundColor: '#ffffff' },
          files,
        });
        previewSvg = svgEl.outerHTML;
      }
    } catch {
      // Non-fatal; backend keeps previous SVG preview when empty.
    }

    setSaving(true);
    try {
      const saved = await canvasApi.save(nodeId, {
        expected_revision: revRef.current,
        scene_json: scenePayload,
        preview_svg: previewSvg,
      });
      setRevision(saved.revision);
      revRef.current = saved.revision;
      lastSavedSigRef.current = computeSceneSig(elements);
      setDirty(false);
      dirtyRef.current = false;
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '保存画板失败', 'danger');
    } finally {
      setSaving(false);
    }
  }, [nodeId, pushToast, readOnly, computeSceneSig]);

  const handleSceneChange = useCallback(
    (elements: readonly unknown[]) => {
      if (readOnly || !hydratedRef.current) return;
      const sig = computeSceneSig(elements);
      if (sig === lastSavedSigRef.current) return;
      if (!dirtyRef.current) {
        setDirty(true);
        dirtyRef.current = true;
      }
      if (saveTimerRef.current !== null) window.clearTimeout(saveTimerRef.current);
      saveTimerRef.current = window.setTimeout(() => {
        void performSave();
      }, 2000);
    },
    [performSave, readOnly, computeSceneSig]
  );

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 's') {
        e.preventDefault();
        void performSave();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [performSave]);

  const handleTitleBlur = async () => {
    const trimmed = title.trim() || '未命名画板';
    if (trimmed === detail?.title) return;
    try {
      const node = await nodesApi.get(nodeId);
      await nodesApi.updateMetadata(nodeId, { expected_revision: node.current_revision, title: trimmed });
      setTitle(trimmed);
      setDetail((prev) => (prev ? { ...prev, title: trimmed } : prev));
      onTitleUpdated?.(trimmed);
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '更新标题失败', 'danger');
    }
  };

  const handleCopyEmbed = async () => {
    const ok = await copyToClipboard(`![[${nodeId}|display=canvas,height=440]]`);
    if (ok) {
      setEmbedCopied(true);
      pushToast('已复制画板嵌入语法，可粘贴到任意文档', 'ok');
      window.setTimeout(() => setEmbedCopied(false), 1600);
    }
  };

  const handleApplySemantic = async () => {
    setSemanticBusy(true);
    try {
      const parsed = JSON.parse(semanticText) as SemanticDiagram;
      const res = await canvasApi.applySemantic(nodeId, {
        title: parsed.title || title,
        diagram: parsed,
        preserve_positions: true,
        replace_all: false,
      });
      pushToast(`已自动布局生成 ${res.element_count} 个画板元素`, 'ok');
      setSemanticOpen(false);
      await loadCanvas();
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '生成语义图失败，请检查 JSON 格式', 'danger');
    } finally {
      setSemanticBusy(false);
    }
  };

  if (loading) {
    return (
      <div className="wb-canvas-loading">
        <Loader2 size={16} className="wb-spin" />
        <span>正在加载画板引擎…</span>
      </div>
    );
  }
  if (error || !detail) {
    return (
      <div className="wb-canvas-loading">
        <span>{error ?? '无法加载画板'}</span>
        <Button size="sm" onClick={() => void loadCanvas()}>
          重试
        </Button>
      </div>
    );
  }

  const rawScene = (detail.scene_json ?? {}) as {
    elements?: unknown[];
    appState?: Record<string, unknown>;
    files?: Record<string, unknown>;
  };

  return (
    <div className="wb-canvas-shell">
      <div className="wb-canvas-toolbar">
        <input
          type="text"
          className="wb-canvas-title-input"
          value={title}
          readOnly={readOnly}
          aria-label="画板标题"
          onChange={(e) => setTitle(e.target.value)}
          onBlur={() => void handleTitleBlur()}
        />
        <span className="wb-badge tnum">
          {saving ? '保存中…' : dirty ? '未保存' : `已保存 · v${revision}`}
        </span>
        <div style={{ flex: 1 }} />
        <Button size="sm" onClick={() => void handleCopyEmbed()}>
          {embedCopied ? <Check size={12} /> : <Copy size={12} />}
          {embedCopied ? '已复制' : '复制嵌入语法'}
        </Button>
        {!readOnly ? (
          <>
            <Button size="sm" onClick={() => setSemanticOpen(true)}>
              <Sparkles size={12} /> 语义图生成
            </Button>
            <Button variant="primary" size="sm" disabled={saving} onClick={() => void performSave()}>
              <Save size={12} /> 保存
            </Button>
          </>
        ) : null}
      </div>

      <div className="wb-canvas-surface">
        <Excalidraw
          key={`${nodeId}-${sceneKey}`}
          excalidrawAPI={(api) => {
            excalidrawApiRef.current = api;
            if (api && centeredKeyRef.current !== sceneKey) {
              centeredKeyRef.current = sceneKey;
              window.setTimeout(() => {
                try {
                  const els = api.getSceneElements();
                  if (Array.isArray(els) && els.length > 0) {
                    api.scrollToContent(els, {
                      fitToViewport: true,
                      viewportZoomFactor: 0.72,
                    });
                    lastSavedSigRef.current = computeSceneSig(els);
                  }
                } catch {
                  // Ignore if unmounted during async centering
                }
              }, 80);
            }
          }}
          theme={domTheme}
          langCode="zh-CN"
          viewModeEnabled={readOnly}
          libraryReturnUrl="about:blank"
          UIOptions={{
            canvasActions: {
              saveToActiveFile: false,
              export: { saveFileToDisk: true },
            },
          }}
          onLinkOpen={(element, event) => {
            if (!isSafeHttpUrl(element.link)) {
              event.preventDefault();
              pushToast('已拦截非安全协议链接', 'warn');
            }
          }}
          initialData={{
            // eslint-disable-next-line @typescript-eslint/no-explicit-any
            elements: (rawScene.elements ?? []) as any,
            // eslint-disable-next-line @typescript-eslint/no-explicit-any
            appState: {
              gridSize: 20,
              viewBackgroundColor: domTheme === 'dark' ? '#121212' : '#ffffff',
              ...(rawScene.appState ?? {}),
              collaborators: new Map(),
            } as any,
            // eslint-disable-next-line @typescript-eslint/no-explicit-any
            files: (rawScene.files ?? {}) as any,
          }}
          onChange={handleSceneChange}
        >
          <MainMenu>
            <MainMenu.DefaultItems.LoadScene />
            <MainMenu.DefaultItems.Export />
            <MainMenu.DefaultItems.SaveAsImage />
            <MainMenu.DefaultItems.SearchMenu />
            <MainMenu.DefaultItems.Help />
            <MainMenu.DefaultItems.ClearCanvas />
            <MainMenu.Separator />
            <MainMenu.DefaultItems.ChangeCanvasBackground />
          </MainMenu>
        </Excalidraw>
      </div>

      <Dialog open={semanticOpen} onOpenChange={setSemanticOpen} title="语义图自动布局生成">
        <div className="budde-dialog-body" style={{ gap: '10px' }}>
          <div style={{ fontSize: '12.5px', color: 'var(--text-2)', lineHeight: 1.5 }}>
            输入高层语义拓扑 JSON（分组 / 节点 / 连线），系统会自动计算防重叠坐标与绑定箭头；重复生成会默认保留你手动拖动过的节点与自由草图。Agent 也可直接调用 MCP 工具 <code>upsert_canvas_diagram</code>。
          </div>
          <textarea
            className="wb-canvas-semantic-input"
            value={semanticText}
            onChange={(e) => setSemanticText(e.target.value)}
            rows={14}
            spellCheck={false}
          />
        </div>
        <div className="budde-dialog-footer">
          <Button onClick={() => setSemanticText(JSON.stringify(SAMPLE_ARCH_DIAGRAM, null, 2))}>
            恢复示例
          </Button>
          <Button onClick={() => setSemanticOpen(false)}>取消</Button>
          <Button variant="primary" disabled={semanticBusy} onClick={() => void handleApplySemantic()}>
            {semanticBusy ? '生成中…' : '自动布局并生成'}
          </Button>
        </div>
      </Dialog>
    </div>
  );
}
