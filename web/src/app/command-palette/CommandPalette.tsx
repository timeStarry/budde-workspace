import { useEffect, useMemo, useRef, useState } from 'react';
import { FileCode2, FileText, Moon, Plus, Search, Settings2, Sun, Trash2, Upload } from 'lucide-react';
import { nodesApi } from '../../shared/api/endpoints';
import type { SearchHit } from '../../shared/api/types';
import { Dialog } from '../../shared/ui/Dialog';
import { useToastStore } from '../../shared/ui/Toast';
import { copyToClipboard, formatAgentNodeCitation } from '../../shared/utils/copyText';
import { useLayoutStore } from '../stores/layoutStore';
import { useTabsStore } from '../stores/tabsStore';

interface PaletteItem {
  id: string;
  label: string;
  meta: string;
  kind: 'tab' | 'action' | 'hit';
  icon: 'doc' | 'artifact' | 'plus' | 'upload' | 'theme' | 'settings' | 'trash';
  run: () => void;
}

export function CommandPalette({
  open,
  onOpenChange,
  activeSpaceId,
  activeNodeId,
  activeNodeTitle,
  lifecycleEnabled,
  onSelectSearchHit,
  onCreateMarkdown,
  onUploadArtifact,
  onOpenTrash,
  onOpenAppSettings,
  onOpenSpaceSettings,
  onOpenLifecycle,
  onOpenQuickCapture,
  onOpenInbox,
  onOpenMcpSettings,
  onOpenStorageSettings,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  activeSpaceId: string | null;
  activeNodeId?: string | null;
  activeNodeTitle?: string | null;
  lifecycleEnabled?: boolean;
  onSelectSearchHit: (hit: SearchHit) => void;
  onCreateMarkdown: () => void;
  onUploadArtifact: () => void;
  onOpenTrash: () => void;
  onOpenAppSettings: () => void;
  onOpenSpaceSettings: () => void;
  onOpenLifecycle?: () => void;
  onOpenQuickCapture?: () => void;
  onOpenInbox?: () => void;
  onOpenMcpSettings?: () => void;
  onOpenStorageSettings?: () => void;
}) {
  const tabs = useTabsStore((s) => s.tabs);
  const activateTab = useTabsStore((s) => s.activateTab);
  const pushToast = useToastStore((s) => s.push);
  const themeScheme = useLayoutStore((s) => s.themeScheme);
  const setThemeScheme = useLayoutStore((s) => s.setThemeScheme);
  const widePage = useLayoutStore((s) => s.widePage);
  const setWidePage = useLayoutStore((s) => s.setWidePage);

  const [query, setQuery] = useState('');
  const [hits, setHits] = useState<SearchHit[]>([]);
  const [searching, setSearching] = useState(false);
  const [activeIdx, setActiveIdx] = useState(0);
  const [currentSpaceOnly, setCurrentSpaceOnly] = useState(false);
  const inputRef = useRef<HTMLInputElement>(null);
  const searchSeqRef = useRef(0);

  useEffect(() => {
    if (!open) {
      searchSeqRef.current += 1;
      setQuery('');
      setHits([]);
      setSearching(false);
      setActiveIdx(0);
      return;
    }
    requestAnimationFrame(() => inputRef.current?.focus());
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const q = query.trim();
    if (!q) {
      searchSeqRef.current += 1;
      setHits([]);
      setSearching(false);
      return;
    }
    const seq = ++searchSeqRef.current;
    setSearching(true);
    const timer = window.setTimeout(() => {
      nodesApi
        .search(q, {
          spaceId: currentSpaceOnly && activeSpaceId ? activeSpaceId : undefined,
          limit: 20,
        })
        .then((res) => {
          if (seq === searchSeqRef.current) setHits(res.items);
        })
        .catch(() => {
          if (seq === searchSeqRef.current) setHits([]);
        })
        .finally(() => {
          if (seq === searchSeqRef.current) setSearching(false);
        });
    }, 180);
    return () => window.clearTimeout(timer);
  }, [open, query, currentSpaceOnly, activeSpaceId]);

  const items = useMemo<PaletteItem[]>(() => {
    const q = query.trim().toLowerCase();
    const actions: PaletteItem[] = [
      {
        id: 'act-new-md',
        label: '新建 Markdown 文档',
        meta: '操作',
        kind: 'action',
        icon: 'plus',
        run: onCreateMarkdown,
      },
      {
        id: 'act-upload-html',
        label: '上传 HTML 产物',
        meta: '操作',
        kind: 'action',
        icon: 'upload',
        run: onUploadArtifact,
      },
      {
        id: 'act-theme',
        label: `切换外观（当前：${themeScheme === 'system' ? '跟随系统' : themeScheme === 'dark' ? '深色' : '浅色'}）`,
        meta: '外观',
        kind: 'action',
        icon: 'theme',
        run: () => setThemeScheme(themeScheme === 'light' ? 'dark' : themeScheme === 'dark' ? 'system' : 'light'),
      },
      {
        id: 'act-wide',
        label: widePage ? '切换为标准页宽（760px）' : '切换为宽页模式（1040px）',
        meta: '视图',
        kind: 'action',
        icon: 'doc',
        run: () => setWidePage(!widePage),
      },
      ...(activeNodeId
        ? [
            {
              id: 'act-copy-node-id',
              label: '复制当前文档 ID',
              meta: 'Agent',
              kind: 'action' as const,
              icon: 'doc' as const,
              run: () => {
                void copyToClipboard(activeNodeId).then((ok) =>
                  pushToast(ok ? '已复制文档 ID' : '复制失败', ok ? 'ok' : 'danger')
                );
              },
            },
            {
              id: 'act-copy-node-agent',
              label: '复制当前文档 Agent 引用',
              meta: 'Agent',
              kind: 'action' as const,
              icon: 'doc' as const,
              run: () => {
                void copyToClipboard(
                  formatAgentNodeCitation(activeNodeTitle ?? '未命名文档', activeNodeId, activeSpaceId)
                ).then((ok) => pushToast(ok ? '已复制 Agent 引用' : '复制失败', ok ? 'ok' : 'danger'));
              },
            },
          ]
        : []),
      {
        id: 'act-trash',
        label: '打开当前空间回收站',
        meta: '导航',
        kind: 'action',
        icon: 'trash',
        run: onOpenTrash,
      },
      {
        id: 'act-settings',
        label: '打开应用设置',
        meta: '设置',
        kind: 'action',
        icon: 'settings',
        run: onOpenAppSettings,
      },
      {
        id: 'act-space-settings',
        label: '管理空间设置',
        meta: '设置',
        kind: 'action',
        icon: 'settings',
        run: onOpenSpaceSettings,
      },
      ...(onOpenStorageSettings
        ? [{
            id: 'act-storage',
            label: '存储同步与备份',
            meta: '设置',
            kind: 'action' as const,
            icon: 'settings' as const,
            run: onOpenStorageSettings,
          }]
        : []),
      ...(lifecycleEnabled && onOpenLifecycle
        ? [{
            id: 'act-lifecycle',
            label: '打开工作流（池 / 看板 / 归档）',
            meta: '工作流',
            kind: 'action' as const,
            icon: 'doc' as const,
            run: onOpenLifecycle,
          }]
        : []),
      ...(lifecycleEnabled && onOpenQuickCapture
        ? [{
            id: 'act-quick-capture',
            label: '快速捕获想法（⌥⇧N）',
            meta: '工作流',
            kind: 'action' as const,
            icon: 'plus' as const,
            run: onOpenQuickCapture,
          }]
        : []),
      ...(onOpenInbox
        ? [{
            id: 'act-inbox',
            label: '打开 Agent 收件箱',
            meta: '协作',
            kind: 'action' as const,
            icon: 'doc' as const,
            run: onOpenInbox,
          }]
        : []),
      ...(onOpenMcpSettings
        ? [{
            id: 'act-mcp',
            label: '管理 MCP 令牌与审计',
            meta: '安全',
            kind: 'action' as const,
            icon: 'settings' as const,
            run: onOpenMcpSettings,
          }]
        : []),
    ];

    const tabItems: PaletteItem[] = tabs.map((t) => ({
      id: `tab-${t.tabId}`,
      label: t.titleSnapshot,
      meta: '已打开标签',
      kind: 'tab',
      icon: t.nodeKind === 'html_artifact' ? 'artifact' : 'doc',
      run: () => activateTab(t.tabId),
    }));

    const searchItems: PaletteItem[] = hits.map((h) => ({
      id: `hit-${h.node_id}`,
      label: h.title,
      meta: h.snippet ? h.snippet.slice(0, 48) : h.node_kind === 'html_artifact' ? 'HTML 产物' : 'Markdown',
      kind: 'hit',
      icon: h.node_kind === 'html_artifact' ? 'artifact' : 'doc',
      run: () => onSelectSearchHit(h),
    }));

    if (!q) {
      return [...tabItems.slice(0, 8), ...actions];
    }
    const localFiltered = [...tabItems, ...actions].filter((it) => it.label.toLowerCase().includes(q));
    return [...searchItems, ...localFiltered];
  }, [
    query,
    tabs,
    hits,
    themeScheme,
    widePage,
    lifecycleEnabled,
    activateTab,
    onCreateMarkdown,
    onUploadArtifact,
    onOpenTrash,
    onOpenAppSettings,
    onOpenSpaceSettings,
    onOpenLifecycle,
    onOpenQuickCapture,
    onOpenInbox,
    onOpenMcpSettings,
    onOpenStorageSettings,
    onSelectSearchHit,
    setThemeScheme,
    setWidePage,
  ]);

  useEffect(() => {
    setActiveIdx(0);
  }, [items.length]);

  const runItem = (item: PaletteItem | undefined) => {
    if (!item) return;
    onOpenChange(false);
    item.run();
  };

  const renderIcon = (icon: PaletteItem['icon']) => {
    if (icon === 'artifact') return <FileCode2 size={14} />;
    if (icon === 'plus') return <Plus size={14} />;
    if (icon === 'upload') return <Upload size={14} />;
    if (icon === 'theme') return themeScheme === 'dark' ? <Moon size={14} /> : <Sun size={14} />;
    if (icon === 'settings') return <Settings2 size={14} />;
    if (icon === 'trash') return <Trash2 size={14} />;
    return <FileText size={14} />;
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange} variant="command" ariaLabel="命令面板与全局搜索">
      <div style={{ display: 'flex', alignItems: 'center', borderBottom: '1px solid var(--border)', paddingLeft: '14px' }}>
        <Search size={15} style={{ color: 'var(--text-3-aa)', flexShrink: 0 }} />
        <input
          ref={inputRef}
          className="wb-cmd-input"
          style={{ borderBottom: 'none' }}
          placeholder="搜索文档、标签或执行命令…"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'ArrowDown') {
              e.preventDefault();
              setActiveIdx((i) => (i + 1) % Math.max(1, items.length));
            } else if (e.key === 'ArrowUp') {
              e.preventDefault();
              setActiveIdx((i) => (i - 1 + items.length) % Math.max(1, items.length));
            } else if (e.key === 'Enter' && items[activeIdx]) {
              e.preventDefault();
              runItem(items[activeIdx]);
            }
          }}
        />
        {activeSpaceId ? (
          <button
            type="button"
            className={`budde-btn is-compact ${currentSpaceOnly ? 'is-selected' : ''}`}
            style={{ marginRight: '10px' }}
            onClick={() => setCurrentSpaceOnly((v) => !v)}
          >
            仅当前空间
          </button>
        ) : null}
      </div>

      <div className="wb-cmd-list" role="listbox" aria-label="搜索结果">
        {searching ? (
          <div style={{ padding: '12px', fontSize: '12px', color: 'var(--text-3-aa)' }}>正在检索…</div>
        ) : items.length === 0 ? (
          <div style={{ padding: '16px', fontSize: '12px', color: 'var(--text-3-aa)', textAlign: 'center' }}>
            未找到匹配结果
          </div>
        ) : (
          items.map((item, idx) => (
            <button
              key={item.id}
              type="button"
              role="option"
              aria-selected={idx === activeIdx}
              className={`wb-cmd-item ${idx === activeIdx ? 'is-active' : ''}`}
              onMouseEnter={() => setActiveIdx(idx)}
              onClick={() => runItem(item)}
            >
              <span style={{ display: 'inline-flex', alignItems: 'center', gap: '8px', minWidth: 0 }}>
                {renderIcon(item.icon)}
                <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>{item.label}</span>
              </span>
              <small style={{ flexShrink: 0 }}>{item.meta}</small>
            </button>
          ))
        )}
      </div>
    </Dialog>
  );
}
