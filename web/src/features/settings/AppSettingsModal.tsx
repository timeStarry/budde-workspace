import { useEffect, useState } from 'react';
import { Cloud, FileText, FolderKanban, Globe, KeyRound, Layers, Settings2, ShieldCheck, X } from 'lucide-react';
import type { SpaceSummary } from '../../shared/api/types';
import { Dialog } from '../../shared/ui/Dialog';
import { GeneralSettingsPanel } from './GeneralSettingsPanel';
import { EditorSettingsPanel } from './EditorSettingsPanel';
import { SpacesSettingsPanel } from './SpacesSettingsPanel';
import { LifecycleSettingsPanel } from './LifecycleSettingsPanel';
import { McpSettingsPanel } from './McpSettingsPanel';
import { SecretsSettingsPanel } from './SecretsSettingsPanel';
import { EgressSettingsPanel } from './EgressSettingsPanel';
import { StorageSettingsPanel } from './StorageSettingsPanel';
import type { EgressSubTab, McpSubTab, SettingsTabId, StorageSubTab } from './types';

interface NavGroup {
  label: string;
  items: Array<{ id: SettingsTabId; title: string; subtitle: string; icon: typeof Settings2 }>;
}

const NAV_GROUPS: NavGroup[] = [
  {
    label: '常规',
    items: [
      { id: 'general', title: '账号与外观', subtitle: '个人账号、主题模式与快捷键速查', icon: Settings2 },
      { id: 'editor', title: '编辑与阅读', subtitle: '正文宽度、字号行距、字体与编辑器行为', icon: FileText },
    ],
  },
  {
    label: '工作区',
    items: [
      { id: 'spaces', title: '空间管理', subtitle: '空间信息、密级策略与维护', icon: FolderKanban },
      { id: 'lifecycle', title: '文档类型与工作流', subtitle: '配置空间文档类型、自定义属性字段与可选生命周期流转', icon: Layers },
    ],
  },
  {
    label: 'AI 与集成',
    items: [
      { id: 'mcp', title: 'MCP 令牌与审计', subtitle: '按权限组授权外部助手并追踪调用记录', icon: KeyRound },
      { id: 'secrets', title: '密文凭据库', subtitle: '信封加密管理空间密钥，支持文档内联引用与 Agent 零明文代调用', icon: ShieldCheck },
    ],
  },
  {
    label: '外发与数据',
    items: [
      { id: 'egress', title: '分享与发布', subtitle: '公开只读分享链接与外部 Webhook 发布目标', icon: Globe },
      { id: 'storage', title: '存储与备份', subtitle: '先配置存储目标，再按需挂载镜像同步、整库快照或便携包导出', icon: Cloud },
    ],
  },
];

const ALL_ITEMS = NAV_GROUPS.flatMap((g) => g.items);

export default function AppSettingsModal({
  open,
  onOpenChange,
  initialTab = 'general',
  initialSubTab,
  initialSpaceId = null,
  spaces,
  activeSpaceId,
  onSelectActiveSpace,
  onSpaceUpdated,
  onSpaceDeleted,
  onRequestCreateSpace,
  onOpenPolicyModal,
  onOpenLifecycleConfig,
  onLoggedOut,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  initialTab?: SettingsTabId;
  initialSubTab?: string;
  initialSpaceId?: string | null;
  spaces: SpaceSummary[];
  activeSpaceId: string | null;
  onSelectActiveSpace: (spaceId: string) => void;
  onSpaceUpdated: (updated: SpaceSummary) => void;
  onSpaceDeleted: (spaceId: string) => void;
  onRequestCreateSpace: () => void;
  onOpenPolicyModal: (space: SpaceSummary) => void;
  onOpenLifecycleConfig: (space: SpaceSummary) => void;
  onLoggedOut: () => void;
}) {
  const [activeTab, setActiveTab] = useState<SettingsTabId>(initialTab);

  useEffect(() => {
    if (open) {
      setActiveTab(initialTab);
    }
  }, [open, initialTab]);

  const currentMeta = ALL_ITEMS.find((it) => it.id === activeTab) ?? ALL_ITEMS[0]!;

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      ariaLabel="应用设置"
      className="wb-settings-dialog"
    >
      <div className="wb-settings-shell">
        <header className="wb-settings-header">
          <h2>设置</h2>
          <button
            type="button"
            className="budde-icon-btn"
            aria-label="关闭设置"
            onClick={() => onOpenChange(false)}
          >
            <X size={16} />
          </button>
        </header>

        <div className="wb-settings-body">
          <nav className="wb-settings-nav" aria-label="设置分类">
            {NAV_GROUPS.map((grp) => (
              <div key={grp.label} className="wb-settings-nav-group">
                <div className="wb-settings-nav-label">{grp.label}</div>
                {grp.items.map((item) => {
                  const Icon = item.icon;
                  const active = activeTab === item.id;
                  return (
                    <button
                      key={item.id}
                      type="button"
                      className={`wb-settings-nav-item ${active ? 'is-active' : ''}`}
                      aria-current={active ? 'page' : undefined}
                      onClick={() => setActiveTab(item.id)}
                    >
                      <Icon size={15} aria-hidden="true" />
                      <span>{item.title}</span>
                    </button>
                  );
                })}
              </div>
            ))}
          </nav>

          <main className="wb-settings-canvas">
            <div className="wb-settings-canvas-inner">
              <div className="wb-settings-canvas-head">
                <h3>{currentMeta.title}</h3>
                <p>{currentMeta.subtitle}</p>
              </div>

              {activeTab === 'general' ? (
                <GeneralSettingsPanel onLoggedOut={onLoggedOut} />
              ) : null}
              {activeTab === 'editor' ? (
                <EditorSettingsPanel />
              ) : null}
              {activeTab === 'spaces' ? (
                <SpacesSettingsPanel
                  spaces={spaces}
                  initialSpaceId={initialSpaceId ?? activeSpaceId}
                  onSelectActiveSpace={onSelectActiveSpace}
                  onSpaceUpdated={onSpaceUpdated}
                  onSpaceDeleted={onSpaceDeleted}
                  onRequestCreateSpace={onRequestCreateSpace}
                  onOpenPolicyModal={onOpenPolicyModal}
                />
              ) : null}
              {activeTab === 'lifecycle' ? (
                <LifecycleSettingsPanel
                  spaces={spaces}
                  initialSpaceId={initialSpaceId ?? activeSpaceId}
                  onSelectActiveSpace={onSelectActiveSpace}
                  onSpaceUpdated={onSpaceUpdated}
                  onOpenLifecycleConfig={onOpenLifecycleConfig}
                />
              ) : null}
              {activeTab === 'mcp' ? (
                <McpSettingsPanel
                  spaces={spaces}
                  initialSubTab={
                    initialSubTab === 'audit' ? ('audit' as McpSubTab) : 'tokens'
                  }
                />
              ) : null}
              {activeTab === 'secrets' ? (
                <SecretsSettingsPanel
                  spaces={spaces}
                  initialSpaceId={initialSpaceId ?? activeSpaceId}
                />
              ) : null}
              {activeTab === 'egress' ? (
                <EgressSettingsPanel
                  initialSubTab={
                    initialSubTab === 'targets' ? ('targets' as EgressSubTab) : 'shares'
                  }
                />
              ) : null}
              {activeTab === 'storage' ? (
                <StorageSettingsPanel
                  spaces={spaces}
                  activeSpaceId={activeSpaceId}
                  initialSubTab={
                    initialSubTab === 'portability'
                      ? ('portability' as StorageSubTab)
                      : initialSubTab === 'endpoints'
                      ? ('endpoints' as StorageSubTab)
                      : 'policies'
                  }
                />
              ) : null}
            </div>
          </main>
        </div>
      </div>
    </Dialog>
  );
}
