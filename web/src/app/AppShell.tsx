import { lazy, type PointerEvent as ReactPointerEvent, Suspense, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useLocation, useNavigate, useParams } from 'react-router';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import {
  AlertTriangle,
  ArrowLeftRight,
  Bot,
  ChevronsDownUp,
  ChevronsUpDown,
  Cloud,
  CloudUpload,
  Copy,
  Download,
  FileCode2,
  FileText,
  FolderTree,
  Globe,
  History,
  Kanban,
  Link2,
  ListTree,
  Loader2,
  LogOut,
  Maximize2,
  MessageSquare,
  Minimize2,
  Monitor,
  Moon,
  MoreHorizontal,
  Network,
  PanelLeftClose,
  Pencil,
  Pin,
  PinOff,
  Plus,
  Search,
  Settings2,
  Shapes,
  Sparkles,
  Sun,
  Trash2,
} from 'lucide-react';
import { agentInboxApi, authApi, canvasApi, docTypesApi, lifecycleApi, nodesApi, spacesApi, syncApi } from '../shared/api/endpoints';
import { startRealtimeStream, type SseStatus } from '../shared/api/realtime';
import type { ArtifactUploadResponse, NodeDetail, PendingCommentQuote, SearchHit, SpaceSummary, TreeNodeSummary } from '../shared/api/types';
import { Button } from '../shared/ui/Button';
import { BuddeBrandMark } from '../shared/ui/BuddeBrandMark';
import { ColorDot, Dropdown, ShieldIcon } from '../shared/ui/Primitives';
import { DocIcon } from '../shared/ui/DocIcon';
import { Tooltip, TooltipProvider } from '../shared/ui/Tooltip';
import { useToastStore } from '../shared/ui/Toast';
import { escapeStack } from '../shared/ui/escapeStack';
import { buildDocumentUrl, copyToClipboard, formatAgentNodeCitation } from '../shared/utils/copyText';
import type { CanonicalColorToken } from '../shared/utils/colorToken';
import { buildNormalizedTree } from '../features/tree/treeUtils';
import { RecursiveTree } from '../features/tree/RecursiveTree';
import { NodeLifecycleCapsule } from '../features/lifecycle/NodeLifecycleCapsule';
import { formatSyncHealth } from '../features/sync/syncPortabilityUtils';
import { formatPolicyPresetBadge } from '../features/egress/policyPresets';
import { scrollToProseHeading } from '../features/editor/components/outlineUtils';
import { assessMindmapEligibility } from '../features/editor/components/mindmapUtils';
import { useLayoutStore, type RightPanelTab } from './stores/layoutStore';
import { useTabsStore, type ArtifactViewMode } from './stores/tabsStore';
import { useTreeUiStore } from './stores/treeUiStore';
import type { OpenSettingsOptions, SettingsTabId } from '../features/settings/types';

const MarkdownEditorHost = lazy(() =>
  import('../features/editor/components/MarkdownEditorHost').then((m) => ({
    default: m.MarkdownEditorHost,
  }))
);
const ExcalidrawCanvasEditor = lazy(() => import('../features/canvas/chunk-heavy-excalidraw'));
const RevisionHistoryView = lazy(() => import('../features/editor/components/RevisionHistoryView'));
const RightInspector = lazy(() =>
  import('./layout/RightInspector').then((m) => ({ default: m.RightInspector }))
);

const CommandPalette = lazy(() =>
  import('./command-palette/CommandPalette').then((m) => ({ default: m.CommandPalette }))
);
const TrashPanel = lazy(() => import('../features/tree/TrashPanel').then((m) => ({ default: m.TrashPanel })));
const CrossSpaceMoveModal = lazy(() =>
  import('../features/tree/CrossSpaceMoveModal').then((m) => ({ default: m.CrossSpaceMoveModal }))
);
const ArtifactWorkbenchView = lazy(() =>
  import('../features/artifacts/components/ArtifactWorkbenchView').then((m) => ({
    default: m.ArtifactWorkbenchView,
  }))
);
const ArtifactUploadModal = lazy(() =>
  import('../features/artifacts/components/ArtifactUploadModal').then((m) => ({
    default: m.ArtifactUploadModal,
  }))
);
const QuickCaptureModal = lazy(() =>
  import('../features/lifecycle/QuickCaptureModal').then((m) => ({ default: m.QuickCaptureModal }))
);
const CreateSpaceDialog = lazy(() =>
  import('./ShellDialogs').then((m) => ({ default: m.CreateSpaceDialog }))
);
const RenameNodeDialog = lazy(() =>
  import('./ShellDialogs').then((m) => ({ default: m.RenameNodeDialog }))
);

const LifecycleWorkspaceView = lazy(() => import('../features/lifecycle/LifecycleWorkspaceView'));
const LifecycleConfigModal = lazy(() =>
  import('../features/lifecycle/LifecycleConfigModal').then((m) => ({ default: m.LifecycleConfigModal }))
);
const AgentInboxView = lazy(() => import('../features/collab/AgentInboxView'));
const SpacePolicyModal = lazy(() => import('../features/egress/SpacePolicyModal'));
const AppSettingsModal = lazy(() => import('../features/settings/AppSettingsModal'));

export function AppShell({ onLoggedOut }: { onLoggedOut: () => void }) {
  const navigate = useNavigate();
  const location = useLocation();
  const params = useParams<{ spaceSlug?: string; nodeId?: string }>();
  const queryClient = useQueryClient();
  const pushToast = useToastStore((s) => s.push);

  const {
    leftPanelOpen,
    leftPanelWidth,
    rightPanelTab,
    outlineOpen,
    widePage,
    themeScheme,
    activeSpaceId,
    mobileLeftOpen,
    mobileRightOpen,
    commandPaletteOpen,
    setLeftPanelOpen,
    setLeftPanelWidth,
    setRightPanelTab,
    toggleRightPanelTab,
    toggleOutlineOpen,
    setWidePage,
    setThemeScheme,
    setActiveSpaceId,
    setMobileLeftOpen,
    setMobileRightOpen,
    setCommandPaletteOpen,
    syncFromStorage,
  } = useLayoutStore();

  const { tabs, activeTabId, openNode, activateTab, closeTab, reopenLastClosed, updateTabMeta, setTabViewMode, clearAll } =
    useTabsStore();

  const activeLeftView = useTreeUiStore((s) => s.activeLeftView);
  const setActiveLeftView = useTreeUiStore((s) => s.setActiveLeftView);
  const filterQuery = useTreeUiStore((s) => s.filterQuery);
  const setFilterQuery = useTreeUiStore((s) => s.setFilterQuery);
  const expandAll = useTreeUiStore((s) => s.expandAll);
  const collapseAll = useTreeUiStore((s) => s.collapseAll);
  const expandAncestors = useTreeUiStore((s) => s.expandAncestors);
  const togglePinned = useTreeUiStore((s) => s.togglePinned);
  const expandedBySpace = useTreeUiStore((s) => s.expandedBySpace);
  const pinnedBySpace = useTreeUiStore((s) => s.pinnedBySpace);

  const [sseStatus, setSseStatus] = useState<SseStatus>('connecting');
  const [isMobile, setIsMobile] = useState(() => (typeof window !== 'undefined' ? window.innerWidth <= 768 : false));
  const [isNarrow, setIsNarrow] = useState(() => (typeof window !== 'undefined' ? window.innerWidth <= 1023 : false));
  const [createSpaceOpen, setCreateSpaceOpen] = useState(false);
  const [renameTarget, setRenameTarget] = useState<TreeNodeSummary | null>(null);
  const [moveTarget, setMoveTarget] = useState<TreeNodeSummary | null>(null);
  const [uploadArtifactOpen, setUploadArtifactOpen] = useState(false);
  const [uploadArtifactParentId, setUploadArtifactParentId] = useState<string | null>(null);
  const [quickCaptureOpen, setQuickCaptureOpen] = useState(false);
  const [lifecycleConfigOpen, setLifecycleConfigOpen] = useState(false);
  const [lifecycleTargetSpace, setLifecycleTargetSpace] = useState<SpaceSummary | null>(null);
  const [policyModalOpen, setPolicyModalOpen] = useState(false);
  const [policyTargetSpace, setPolicyTargetSpace] = useState<SpaceSummary | null>(null);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [settingsTab, setSettingsTab] = useState<SettingsTabId>('general');
  const [settingsSubTab, setSettingsSubTab] = useState<string | undefined>(undefined);
  const [settingsSpaceId, setSettingsSpaceId] = useState<string | null>(null);
  const [editorSaving, setEditorSaving] = useState(false);
  const [historyViewOpen, setHistoryViewOpen] = useState(false);
  const [exportDocOpen, setExportDocOpen] = useState(false);
  const [pendingQuote, setPendingQuote] = useState<PendingCommentQuote | null>(null);

  const openSettings = useCallback((tab: SettingsTabId, opts?: OpenSettingsOptions) => {
    setSettingsTab(tab);
    setSettingsSubTab(opts?.subTab);
    setSettingsSpaceId(opts?.spaceId ?? null);
    setSettingsOpen(true);
  }, []);

  const isLegacySyncRoute = location.pathname.endsWith('/sync');
  const centerView: 'document' | 'lifecycle' | 'inbox' = location.pathname.endsWith('/lifecycle')
    ? 'lifecycle'
    : location.pathname.endsWith('/inbox')
    ? 'inbox'
    : 'document';

  useEffect(() => {
    if (isLegacySyncRoute) {
      openSettings('storage', { subTab: 'policies' });
    }
  }, [isLegacySyncRoute, openSettings]);

  // Fetch spaces
  const spacesQuery = useQuery({
    queryKey: ['spaces'],
    queryFn: () => spacesApi.list(false),
  });
  const spaces = useMemo(() => spacesQuery.data?.items ?? [], [spacesQuery.data?.items]);

  // Resolve active space
  const activeSpace: SpaceSummary | null = useMemo(() => {
    if (params.spaceSlug) {
      const bySlug = spaces.find((s) => s.slug === params.spaceSlug);
      if (bySlug) return bySlug;
    }
    if (activeSpaceId) {
      const byId = spaces.find((s) => s.id === activeSpaceId);
      if (byId) return byId;
    }
    return spaces[0] ?? null;
  }, [spaces, params.spaceSlug, activeSpaceId]);

  useEffect(() => {
    if (activeSpace && activeSpace.id !== activeSpaceId) {
      setActiveSpaceId(activeSpace.id);
    }
  }, [activeSpace, activeSpaceId, setActiveSpaceId]);

  // Fetch tree & trash for active space
  const treeQuery = useQuery({
    queryKey: ['tree', activeSpace?.id],
    queryFn: () => nodesApi.tree(activeSpace!.id),
    enabled: Boolean(activeSpace?.id),
  });

  const trashQuery = useQuery({
    queryKey: ['trash', activeSpace?.id],
    queryFn: () => nodesApi.trash(activeSpace!.id),
    enabled: Boolean(activeSpace?.id),
  });

  const lifecycleEnabled = Boolean(activeSpace?.enabled_modules?.lifecycle);

  const docTypesQuery = useQuery({
    queryKey: ['doc-types', activeSpace?.id],
    queryFn: () => docTypesApi.list(activeSpace!.id),
    enabled: Boolean(activeSpace?.id),
  });

  const lifecycleConfigQuery = useQuery({
    queryKey: ['lifecycle-config', activeSpace?.id],
    queryFn: () => lifecycleApi.getConfig(activeSpace!.id),
    enabled: Boolean(activeSpace?.id && lifecycleEnabled),
  });

  const lifecycleModalSpace = lifecycleTargetSpace ?? activeSpace;
  const lifecycleModalConfigQuery = useQuery({
    queryKey: ['doc-types', lifecycleModalSpace?.id],
    queryFn: () => docTypesApi.list(lifecycleModalSpace!.id),
    enabled: Boolean(
      lifecycleConfigOpen &&
        lifecycleModalSpace?.id &&
        lifecycleModalSpace.id !== activeSpace?.id
    ),
  });

  const inboxBadgeQuery = useQuery({
    queryKey: ['agent-inbox', 'badge'],
    queryFn: () => agentInboxApi.list({ limit: 1 }),
    refetchInterval: 30_000,
  });
  const inboxBadgeCount = (inboxBadgeQuery.data?.unread_count ?? 0) + (inboxBadgeQuery.data?.pending_count ?? 0);

  const syncHealthQuery = useQuery({
    queryKey: ['sync-health'],
    queryFn: () => syncApi.health(),
    refetchInterval: 60_000,
  });
  const syncHealth = syncHealthQuery.data ?? null;
  const syncHealthBadge = syncHealth ? formatSyncHealth(syncHealth.overall_state) : null;

  const treeIndex = useMemo(() => {
    if (!activeSpace || !treeQuery.data) return null;
    return buildNormalizedTree(activeSpace.id, treeQuery.data.items, treeQuery.data.total_active_count);
  }, [activeSpace, treeQuery.data]);

  const activeTab = useMemo(() => tabs.find((t) => t.tabId === activeTabId) ?? null, [tabs, activeTabId]);
  const activeNodeId = (centerView === 'document' ? params.nodeId : null) ?? activeTab?.nodeId ?? null;

  // Fetch active node detail
  const nodeQuery = useQuery({
    queryKey: ['node', activeNodeId],
    queryFn: () => nodesApi.get(activeNodeId!),
    enabled: Boolean(activeNodeId),
  });
  const activeNode: NodeDetail | null = nodeQuery.data ?? null;
  const isCanvasNode = activeNode?.doc_type === 'canvas';

  const mindmapCheck = useMemo(
    () =>
      activeNode && activeNode.node_kind === 'markdown'
        ? assessMindmapEligibility(activeNode.content_md ?? '')
        : { eligible: false, reason: '仅纯大纲 Markdown 文档支持思维导图视图' },
    [activeNode]
  );

  useEffect(() => {
    if (activeTab?.nodeKind === 'markdown' && activeTab.viewMode === 'mindmap' && !mindmapCheck.eligible) {
      setTabViewMode(activeTab.tabId, 'edit');
    }
  }, [activeTab, mindmapCheck.eligible, setTabViewMode]);

  // Derived sidebar/rail visibility & context-adaptive right drawer tabs (Option A1 symmetry)
  const showDocSidebars = centerView === 'document' && !historyViewOpen;
  const showRightRail = showDocSidebars && Boolean(activeNode);
  const allowedRightTabs = useMemo<Array<Exclude<RightPanelTab, null>>>(
    () =>
      activeNode?.node_kind === 'html_artifact'
        ? ['artifact_files', 'comments', 'egress']
        : isMobile
        ? ['toc', 'comments', 'links', 'egress']
        : ['comments', 'links', 'egress'],
    [activeNode?.node_kind, isMobile]
  );
  const effectiveRightTab: RightPanelTab =
    rightPanelTab && allowedRightTabs.includes(rightPanelTab) ? rightPanelTab : null;

  // Clear pending comment quote and close history mode on node switch
  useEffect(() => {
    setPendingQuote(null);
    setHistoryViewOpen(false);
  }, [activeNodeId]);

  useEffect(() => {
    if (!historyViewOpen) return;
    return escapeStack.push('revision-history-view', 5, () => setHistoryViewOpen(false));
  }, [historyViewOpen]);

  // Hydrate tab from deep-linked route param & auto-expand active node ancestors
  useEffect(() => {
    if (params.nodeId && activeNode && activeNode.id === params.nodeId) {
      openNode({
        nodeId: activeNode.id,
        spaceId: activeNode.space_id,
        nodeKind: activeNode.node_kind,
        title: activeNode.title,
        preview: false,
      });
    }
    if (activeNode && activeNode.ancestors.length > 0) {
      expandAncestors(activeNode.space_id, activeNode.ancestors.map((a) => a.id));
    }
  }, [params.nodeId, activeNode, openNode, expandAncestors]);

  // Sync canonical URL with active tab
  const navigateToNode = useCallback(
    (spaceId: string, nodeId: string) => {
      const sp = spaces.find((s) => s.id === spaceId) ?? activeSpace;
      if (sp) {
        navigate(`/w/${sp.slug}/n/${nodeId}`, { replace: false });
      }
    },
    [spaces, activeSpace, navigate]
  );

  // Open node from embedded cards & inline [[ULID]] wikilinks (same-space or cross-space).
  useEffect(() => {
    const onOpenNode = (ev: Event) => {
      const detail = (ev as CustomEvent<{
        nodeId?: string;
        spaceId?: string;
        nodeKind?: 'markdown' | 'html_artifact';
        title?: string;
      }>).detail;
      if (!detail?.nodeId) return;
      const openResolved = (spaceId: string, nodeId: string, nodeKind: 'markdown' | 'html_artifact', title: string) => {
        openNode({
          nodeId,
          spaceId,
          nodeKind,
          title,
          preview: false,
        });
        navigateToNode(spaceId, nodeId);
      };
      if (detail.spaceId) {
        openResolved(detail.spaceId, detail.nodeId, detail.nodeKind ?? 'markdown', detail.title ?? '文档');
        return;
      }
      void nodesApi
        .get(detail.nodeId)
        .then((n) => {
          openResolved(n.space_id, n.id, n.node_kind, n.title);
        })
        .catch(() => {
          pushToast('目标文档不存在或已移入回收站', 'warn');
        });
    };
    window.addEventListener('budde:open-node', onOpenNode);
    return () => window.removeEventListener('budde:open-node', onOpenNode);
  }, [openNode, navigateToNode, pushToast]);

  const onLoggedOutRef = useRef(onLoggedOut);
  onLoggedOutRef.current = onLoggedOut;

  // SSE live updates
  useEffect(() => {
    return startRealtimeStream({
      onStatus: setSseStatus,
      onUnauthorized: () => onLoggedOutRef.current(),
      onFullResync: () => {
        void queryClient.invalidateQueries({ queryKey: ['spaces'] });
        void queryClient.invalidateQueries({ queryKey: ['tree'] });
        void queryClient.invalidateQueries({ queryKey: ['node'] });
        void queryClient.invalidateQueries({ queryKey: ['agent-inbox'] });
        void queryClient.invalidateQueries({ queryKey: ['lifecycle-items'] });
        void queryClient.invalidateQueries({ queryKey: ['lifecycle-config'] });
        void queryClient.invalidateQueries({ queryKey: ['doc-types'] });
        void queryClient.invalidateQueries({ queryKey: ['sync-health'] });
        void queryClient.invalidateQueries({ queryKey: ['sync-targets'] });
        void queryClient.invalidateQueries({ queryKey: ['shares'] });
        void queryClient.invalidateQueries({ queryKey: ['node-shares'] });
        void queryClient.invalidateQueries({ queryKey: ['node-publications'] });
      },
      onEvent: (evt) => {
        if (evt.event_type.startsWith('space.')) {
          void queryClient.invalidateQueries({ queryKey: ['spaces'] });
        }
        if (evt.event_type.startsWith('share.')) {
          void queryClient.invalidateQueries({ queryKey: ['shares'] });
          void queryClient.invalidateQueries({ queryKey: ['node-shares'] });
        }
        if (evt.event_type.startsWith('sync.') || evt.event_type.startsWith('export.') || evt.event_type.startsWith('import.')) {
          void queryClient.invalidateQueries({ queryKey: ['sync-health'] });
          void queryClient.invalidateQueries({ queryKey: ['sync-targets'] });
          void queryClient.invalidateQueries({ queryKey: ['export-jobs'] });
          void queryClient.invalidateQueries({ queryKey: ['import-batches'] });
        }
        if (evt.event_type.startsWith('inbox.')) {
          void queryClient.invalidateQueries({ queryKey: ['agent-inbox'] });
          void queryClient.invalidateQueries({ queryKey: ['tree'] });
        }
        if (evt.event_type.startsWith('lifecycle.')) {
          void queryClient.invalidateQueries({ queryKey: ['lifecycle-items'] });
          void queryClient.invalidateQueries({ queryKey: ['lifecycle-config'] });
          void queryClient.invalidateQueries({ queryKey: ['doc-types'] });
          void queryClient.invalidateQueries({ queryKey: ['node'] });
        }
        if (evt.space_id) {
          void queryClient.invalidateQueries({ queryKey: ['tree', evt.space_id] });
          void queryClient.invalidateQueries({ queryKey: ['trash', evt.space_id] });
        }
        const nid = evt.payload.node_id;
        if (typeof nid === 'string') {
          void queryClient.invalidateQueries({ queryKey: ['node', nid] });
          void queryClient.invalidateQueries({ queryKey: ['node-comments', nid] });
          void queryClient.invalidateQueries({ queryKey: ['node-publications', nid] });
        }
      },
    });
  }, [queryClient]);

  // Cross-tab storage sync for theme & layout
  useEffect(() => {
    const onStorage = (e: StorageEvent) => {
      if (e.key === 'budde:layout:v1') syncFromStorage();
    };
    window.addEventListener('storage', onStorage);
    return () => window.removeEventListener('storage', onStorage);
  }, [syncFromStorage]);

  // Keep --vv-height synchronized with mobile visualViewport when soft keyboards open.
  useEffect(() => {
    const vv = window.visualViewport;
    if (!vv) return;
    const syncVv = () => {
      document.documentElement.style.setProperty('--vv-height', `${Math.round(vv.height)}px`);
    };
    syncVv();
    vv.addEventListener('resize', syncVv);
    return () => vv.removeEventListener('resize', syncVv);
  }, []);

  // Global keyboard shortcuts (Cmd/Ctrl+K, Alt+Shift+T, Esc L6 drawer)
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setCommandPaletteOpen(!commandPaletteOpen);
      } else if (e.altKey && e.shiftKey && e.key.toLowerCase() === 't') {
        e.preventDefault();
        reopenLastClosed();
      } else if (e.altKey && e.shiftKey && e.key.toLowerCase() === 'n' && lifecycleEnabled) {
        e.preventDefault();
        setQuickCaptureOpen(true);
      } else if ((e.metaKey || e.ctrlKey) && e.key === '\\') {
        e.preventDefault();
        setLeftPanelOpen(!leftPanelOpen);
      } else if ((e.metaKey || e.ctrlKey) && e.shiftKey && e.key.toLowerCase() === 'o') {
        e.preventDefault();
        toggleOutlineOpen();
      } else if ((e.metaKey || e.ctrlKey) && e.key === '.') {
        e.preventDefault();
        if (effectiveRightTab !== null) setRightPanelTab(null);
        else setRightPanelTab(activeNode?.node_kind === 'html_artifact' ? 'artifact_files' : 'comments');
      } else if (e.key === 'Escape') {
        escapeStack.dismissTop();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [commandPaletteOpen, setCommandPaletteOpen, reopenLastClosed, lifecycleEnabled, leftPanelOpen, setLeftPanelOpen, toggleOutlineOpen, effectiveRightTab, setRightPanelTab, activeNode?.node_kind]);

  // Responsive breakpoint tracking (prevents desktop open panels from covering narrow/mobile viewports)
  useEffect(() => {
    const mqMobile = window.matchMedia('(max-width: 768px)');
    const mqNarrow = window.matchMedia('(max-width: 1023px)');
    const sync = () => {
      const nextMobile = mqMobile.matches;
      const nextNarrow = mqNarrow.matches;
      setIsMobile(nextMobile);
      setIsNarrow(nextNarrow);
      if (nextMobile) {
        setMobileLeftOpen(false);
        setMobileRightOpen(false);
      } else if (nextNarrow) {
        // Auto-collapse docked overlay drawers when narrowing to <= 1023px without overwriting desktop preferences
        const layout = useLayoutStore.getState();
        if (layout.leftPanelOpen) {
          layout.setLeftPanelOpen(false, { persist: false });
        }
        if (layout.rightPanelTab !== null) {
          layout.setRightPanelTab(null, { persist: false });
        }
      }
    };
    sync();
    mqMobile.addEventListener('change', sync);
    mqNarrow.addEventListener('change', sync);
    return () => {
      mqMobile.removeEventListener('change', sync);
      mqNarrow.removeEventListener('change', sync);
    };
  }, [setMobileLeftOpen, setMobileRightOpen]);

  // L6 escape registration for mobile drawers & tablet overlay right panel
  useEffect(() => {
    const tabletRightOpen = isNarrow && !isMobile && rightPanelTab !== null;
    if (!mobileLeftOpen && !mobileRightOpen && !tabletRightOpen) return;
    return escapeStack.push('mobile-drawer', 6, () => {
      setMobileLeftOpen(false);
      setMobileRightOpen(false);
      if (isNarrow && !isMobile) setRightPanelTab(null, { persist: false });
    });
  }, [isNarrow, isMobile, rightPanelTab, mobileLeftOpen, mobileRightOpen, setMobileLeftOpen, setMobileRightOpen, setRightPanelTab]);

  // Left panel resize drag
  const handleResizePointerDown = (e: ReactPointerEvent) => {
    e.preventDefault();
    const startX = e.clientX;
    const startW = leftPanelWidth;
    const onMove = (ev: PointerEvent) => setLeftPanelWidth(startW + (ev.clientX - startX));
    const onUp = () => {
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerup', onUp);
    };
    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', onUp);
  };

  // Actions
  const handleCreateMarkdown = async (parentId: string | null = null) => {
    if (!activeSpace) return;
    try {
      const created = await nodesApi.create(activeSpace.id, {
        parent_id: parentId,
        title: '未命名文档',
        content_md: '',
      });
      await queryClient.invalidateQueries({ queryKey: ['tree', activeSpace.id] });
      openNode({
        nodeId: created.id,
        spaceId: created.space_id,
        nodeKind: 'markdown',
        title: created.title,
        preview: false,
      });
      navigateToNode(created.space_id, created.id);
      setMobileLeftOpen(false);
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '创建失败', 'danger');
    }
  };

  const handleCreateCanvas = async (parentId: string | null = null) => {
    if (!activeSpace) return;
    try {
      const created = await canvasApi.create(activeSpace.id, {
        parent_id: parentId,
        title: '未命名画板',
      });
      await queryClient.invalidateQueries({ queryKey: ['tree', activeSpace.id] });
      openNode({
        nodeId: created.node_id,
        spaceId: created.space_id,
        nodeKind: 'markdown',
        title: created.title,
        preview: false,
      });
      navigateToNode(created.space_id, created.node_id);
      setMobileLeftOpen(false);
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '创建画板失败', 'danger');
    }
  };

  const handleOpenUploadArtifact = (parentId: string | null = null) => {
    setUploadArtifactParentId(parentId);
    setUploadArtifactOpen(true);
  };

  const handleArtifactUploaded = async (res: ArtifactUploadResponse) => {
    await queryClient.invalidateQueries({ queryKey: ['tree', res.space_id] });
    openNode({
      nodeId: res.node_id,
      spaceId: res.space_id,
      nodeKind: 'html_artifact',
      title: res.title,
      preview: false,
    });
    navigateToNode(res.space_id, res.node_id);
    pushToast(`HTML 产物「${res.title}」已入库`, 'ok');
  };

  const handleSelectTreeNode = (node: TreeNodeSummary, preview: boolean) => {
    openNode({
      nodeId: node.id,
      spaceId: node.space_id,
      nodeKind: node.node_kind,
      title: node.title,
      preview,
    });
    navigateToNode(node.space_id, node.id);
    setMobileLeftOpen(false);
  };

  const handleCreateSpace = async (name: string, slugInput: string, colorToken: CanonicalColorToken = 'blue') => {
    const slug = slugInput.trim() || name.trim().toLowerCase().replace(/[^a-z0-9-]+/g, '-');
    try {
      const created = await spacesApi.create({
        name: name.trim(),
        slug: slug || `space-${Date.now()}`,
        policy_preset: 'strict_private',
        icon: { type: 'lucide', value: 'book-open', color_token: colorToken },
      });
      await queryClient.invalidateQueries({ queryKey: ['spaces'] });
      setActiveSpaceId(created.id);
      navigate(`/w/${created.slug}`);
      setCreateSpaceOpen(false);
      pushToast(`已创建空间「${created.name}」`, 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '创建空间失败', 'danger');
    }
  };

  const handleRenameSubmit = async (target: TreeNodeSummary, nextTitle: string) => {
    try {
      const updated = await nodesApi.updateMetadata(target.id, {
        expected_revision: target.current_revision,
        title: nextTitle,
      });
      updateTabMeta(updated.id, { titleSnapshot: updated.title });
      await queryClient.invalidateQueries({ queryKey: ['tree', target.space_id] });
      await queryClient.invalidateQueries({ queryKey: ['node', target.id] });
      setRenameTarget(null);
      pushToast('已重命名', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '重命名失败', 'danger');
    }
  };

  const handleDeleteNode = async (node: TreeNodeSummary, mode: 'cascade_trash' | 'reparent_children') => {
    try {
      await nodesApi.remove(node.id, mode);
      await queryClient.invalidateQueries({ queryKey: ['tree', node.space_id] });
      await queryClient.invalidateQueries({ queryKey: ['trash', node.space_id] });
      await queryClient.invalidateQueries({ queryKey: ['node', node.id] });
      updateTabMeta(node.id, { lifecycleState: 'trashed' });
      pushToast(`已将「${node.title}」移入回收站`, 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '删除失败', 'danger');
    }
  };

  const handleRestoreNode = async (nodeId: string) => {
    if (!activeSpace) return;
    try {
      const res = await nodesApi.restore(nodeId);
      await queryClient.invalidateQueries({ queryKey: ['tree', activeSpace.id] });
      await queryClient.invalidateQueries({ queryKey: ['trash', activeSpace.id] });
      pushToast(res.fallback_to_root ? '已恢复至根目录（原父级仍在回收站）' : '文档已恢复', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '恢复失败', 'danger');
    }
  };

  const handlePurgeNode = async (nodeId: string) => {
    if (!activeSpace) return;
    try {
      await nodesApi.purge(nodeId);
      await queryClient.invalidateQueries({ queryKey: ['trash', activeSpace.id] });
      const matchingTab = tabs.find((t) => t.nodeId === nodeId);
      if (matchingTab) closeTab(matchingTab.tabId);
      pushToast('文档已永久删除', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '永久删除失败', 'danger');
    }
  };

  const handleMoveIntraSpace = async (nodeId: string, anchorId: string, position: 'before' | 'inside' | 'after') => {
    if (!activeSpace) return;
    try {
      await nodesApi.move(nodeId, {
        target_space_id: activeSpace.id,
        anchor_node_id: anchorId,
        target_parent_id: position === 'inside' ? anchorId : undefined,
        position,
      });
      await queryClient.invalidateQueries({ queryKey: ['tree', activeSpace.id] });
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '移动失败', 'danger');
    }
  };

  const handleSelectSearchHit = (hit: SearchHit) => {
    openNode({
      nodeId: hit.node_id,
      spaceId: hit.space_id,
      nodeKind: hit.node_kind,
      title: hit.title,
      preview: false,
    });
    setActiveSpaceId(hit.space_id);
    navigateToNode(hit.space_id, hit.node_id);
  };

  const handleLogout = async () => {
    await authApi.logout();
    clearAll();
    queryClient.clear();
    onLoggedOut();
  };

  const cycleTheme = () => {
    setThemeScheme(themeScheme === 'light' ? 'dark' : themeScheme === 'dark' ? 'system' : 'light');
  };

  const themeIcon = themeScheme === 'light' ? <Sun size={14} /> : themeScheme === 'dark' ? <Moon size={14} /> : <Monitor size={14} />;

  return (
    <TooltipProvider>
      <div className="wb-root">
      {/* Mobile Header (<= 768px) */}
      <header className="wb-mobile-header">
        <button type="button" className="budde-icon-btn" aria-label="打开目录" onClick={() => setMobileLeftOpen(true)}>
          <FolderTree size={18} />
        </button>
        <span style={{ fontSize: '14px', fontWeight: 600, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
          {centerView === 'inbox'
            ? 'Agent 收件箱'
            : centerView === 'lifecycle'
            ? '工作流'
            : activeNode?.title ?? activeSpace?.name ?? 'Budde Workspace'}
        </span>
        <button type="button" className="budde-icon-btn" aria-label="全局搜索" onClick={() => setCommandPaletteOpen(true)}>
          <Search size={18} />
        </button>
      </header>

      {/* Desktop Top 40px Tab Bar */}
      <div className="wb-tabbar">
        <div className="wb-brand-slot">
          <BuddeBrandMark size={22} />
          <span>Budde</span>
        </div>

        <div
          className="wb-tabs-strip"
          role="tablist"
          aria-label="已打开文档标签"
          onKeyDown={(e) => {
            if (tabs.length === 0) return;
            const curIdx = tabs.findIndex((t) => t.tabId === activeTabId);
            let nextIdx = -1;
            if (e.key === 'ArrowRight') nextIdx = (curIdx + 1) % tabs.length;
            else if (e.key === 'ArrowLeft') nextIdx = (curIdx - 1 + tabs.length) % tabs.length;
            else if (e.key === 'Home') nextIdx = 0;
            else if (e.key === 'End') nextIdx = tabs.length - 1;
            if (nextIdx >= 0) {
              e.preventDefault();
              const nextTab = tabs[nextIdx]!;
              activateTab(nextTab.tabId);
              navigateToNode(nextTab.spaceId, nextTab.nodeId);
              const el = e.currentTarget.querySelectorAll<HTMLElement>('[role="tab"]')[nextIdx];
              el?.focus();
            }
          }}
        >
          {tabs.map((tab) => {
            const isActive = centerView === 'document' && tab.tabId === activeTabId;
            return (
              <div
                key={tab.tabId}
                role="tab"
                aria-selected={isActive}
                tabIndex={isActive ? 0 : -1}
                className={`wb-tab ${isActive ? 'is-active' : ''} ${tab.isPreview ? 'is-preview' : ''}`}
                onClick={() => {
                  activateTab(tab.tabId);
                  navigateToNode(tab.spaceId, tab.nodeId);
                }}
              >
                {(() => {
                  const tn = treeIndex?.nodesById[tab.nodeId];
                  return <DocIcon icon={tn?.icon} docType={tn?.doc_type} nodeKind={tab.nodeKind} size={13} />;
                })()}
                <span className="wb-tab-title">{tab.titleSnapshot}</span>
                {tab.isDirty ? <span className="wb-tab-dirty" aria-label="未保存" /> : null}
                <button
                  type="button"
                  className="wb-tab-close"
                  aria-label={`关闭 ${tab.titleSnapshot}`}
                  onClick={(e) => {
                    e.stopPropagation();
                    closeTab(tab.tabId);
                  }}
                >
                  ×
                </button>
              </div>
            );
          })}
        </div>

        <button
          type="button"
          className="budde-icon-btn"
          aria-label="新建文档"
          style={{ alignSelf: 'center' }}
          onClick={() => void handleCreateMarkdown(null)}
        >
          <Plus size={14} />
        </button>

        <div className="wb-tabbar-spacer" />

        <div className="wb-tabbar-actions">
          <button
            type="button"
            className="budde-btn is-compact"
            aria-label="打开命令面板"
            onClick={() => setCommandPaletteOpen(true)}
          >
            <Search size={12} /> ⌘K
          </button>
          <button type="button" className="budde-icon-btn" aria-label="切换主题" onClick={cycleTheme}>
            {themeIcon}
          </button>
          <button type="button" className="budde-icon-btn" aria-label="退出登录" onClick={() => void handleLogout()}>
            <LogOut size={14} />
          </button>
        </div>
      </div>

      {/* Middle 5-column Workbench Body */}
      <div className="wb-body">
        <div
          className={`wb-backdrop ${mobileLeftOpen || mobileRightOpen || (isNarrow && !isMobile && rightPanelTab !== null) ? 'is-open' : ''}`}
          onClick={() => {
            setMobileLeftOpen(false);
            setMobileRightOpen(false);
            if (isNarrow && !isMobile) setRightPanelTab(null, { persist: false });
          }}
        />

        {/* Left 42px Rail — Primary Mode Navigation (Option A1: strictly mutually exclusive) */}
        <nav className="wb-rail is-left" aria-label="主导航">
          <Tooltip
            content={
              centerView === 'document'
                ? leftPanelOpen
                  ? '文档（点击收起目录）'
                  : '文档（点击展开目录）'
                : '返回文档'
            }
            shortcut="⌘\"
            side="right"
          >
            <button
              type="button"
              className={`wb-rail-btn ${centerView === 'document' ? 'is-active' : ''}`}
              aria-label="文档"
              aria-current={centerView === 'document' ? 'page' : undefined}
              onClick={() => {
                if (centerView !== 'document') {
                  setActiveLeftView('tree');
                  if (activeTab) navigateToNode(activeTab.spaceId, activeTab.nodeId);
                  else if (activeSpace) navigate(`/w/${activeSpace.slug}`);
                  return;
                }
                if (activeLeftView === 'trash') {
                  setActiveLeftView('tree');
                  setLeftPanelOpen(true);
                } else {
                  const nextOpen = !leftPanelOpen;
                  setLeftPanelOpen(nextOpen);
                  if (nextOpen && isNarrow) setRightPanelTab(null);
                }
              }}
            >
              <FileText size={16} />
            </button>
          </Tooltip>
          {lifecycleEnabled && activeSpace ? (
            <Tooltip content="工作流（池 / 看板 / 归档）" side="right">
              <button
                type="button"
                className={`wb-rail-btn ${centerView === 'lifecycle' ? 'is-active' : ''}`}
                aria-label="工作流"
                aria-current={centerView === 'lifecycle' ? 'page' : undefined}
                onClick={() => navigate(`/w/${activeSpace.slug}/lifecycle`)}
              >
                <Kanban size={16} />
              </button>
            </Tooltip>
          ) : null}
          {activeSpace ? (
            <Tooltip content="Agent 收件箱" side="right">
              <button
                type="button"
                className={`wb-rail-btn ${centerView === 'inbox' ? 'is-active' : ''}`}
                aria-label="Agent 收件箱"
                aria-current={centerView === 'inbox' ? 'page' : undefined}
                onClick={() => navigate(`/w/${activeSpace.slug}/inbox`)}
              >
                <Bot size={16} />
                {inboxBadgeCount > 0 ? (
                  <span className="wb-rail-badge tnum">{inboxBadgeCount > 99 ? '99+' : inboxBadgeCount}</span>
                ) : null}
              </button>
            </Tooltip>
          ) : null}
          <div className="wb-rail-spacer" />
          <div className="wb-rail-divider" aria-hidden="true" />
          <Tooltip
            content={
              syncHealthBadge && (syncHealthBadge.tone === 'warn' || syncHealthBadge.tone === 'danger')
                ? `应用设置（${syncHealthBadge.label}）`
                : '应用设置'
            }
            side="right"
          >
            <button
              type="button"
              className={`wb-rail-btn ${settingsOpen ? 'is-active' : ''}`}
              aria-label="应用设置"
              onClick={() => openSettings('general')}
            >
              <Settings2 size={16} />
              {syncHealthBadge && (syncHealthBadge.tone === 'warn' || syncHealthBadge.tone === 'danger') ? (
                <span
                  className={`wb-rail-dot is-${syncHealthBadge.tone}`}
                  aria-hidden="true"
                />
              ) : null}
            </button>
          </Tooltip>
        </nav>

        {/* Left Panel (document-context sidebar; hidden on full-canvas Workflow/Inbox/History views) */}
        {(isMobile ? mobileLeftOpen : showDocSidebars && leftPanelOpen) ? (
          <aside className="wb-left-panel" style={{ width: `${leftPanelWidth}px` }} aria-label="空间与目录">
            <div className="wb-space-bar">
              <Dropdown
                ariaLabel="切换空间"
                trigger={
                  <span className="wb-space-btn">
                    <ColorDot token={activeSpace?.icon.color_token ?? 'slate'} size={8} />
                    <span>{activeSpace?.name ?? '选择空间'}</span>
                    <span style={{ color: 'var(--text-3-aa)' }}>▾</span>
                  </span>
                }
                options={[
                  ...spaces.map((sp) => ({
                    value: sp.id,
                    label: sp.name,
                    description: sp.status === 'archived' ? '已归档' : formatPolicyPresetBadge(sp.policy_preset).shortLabel,
                    colorToken: sp.icon.color_token,
                    checked: sp.id === activeSpace?.id,
                  })),
                  ...(activeSpace
                    ? [{ value: '__MANAGE__', label: '管理当前空间…', icon: <Settings2 size={14} />, dividerBefore: true }]
                    : []),
                  { value: '__CREATE__', label: '新建空间…', icon: <Plus size={14} />, dividerBefore: !activeSpace },
                ]}
                onSelect={(val) => {
                  if (val === '__MANAGE__' && activeSpace) {
                    openSettings('spaces', { spaceId: activeSpace.id });
                  } else if (val === '__CREATE__') {
                    setCreateSpaceOpen(true);
                  } else {
                    setActiveSpaceId(val);
                    const sp = spaces.find((s) => s.id === val);
                    if (sp) navigate(`/w/${sp.slug}`);
                  }
                }}
              />
              <div style={{ display: 'inline-flex', alignItems: 'center', gap: '2px' }}>
                <Dropdown
                  ariaLabel="新建内容"
                  align="end"
                  trigger={
                    <span className="budde-icon-btn" title="新建文档 / 画板 / 交互页">
                      <Plus size={14} />
                    </span>
                  }
                  options={[
                    { value: 'markdown', label: '文档', description: '标准 Markdown 文档', icon: <FileText size={14} /> },
                    {
                      value: 'canvas',
                      label: '画板',
                      description: '无限白板与架构图',
                      icon: <Shapes size={14} />,
                      dividerBefore: true,
                      sectionLabel: '文档应用',
                    },
                    {
                      value: 'artifact',
                      label: '交互页（HTML）',
                      description: '沙箱隔离的交互式网页产物',
                      icon: <FileCode2 size={14} />,
                    },
                    ...(lifecycleEnabled
                      ? [
                          {
                            value: 'capture',
                            label: '快速捕获',
                            description: '记入空间想法池',
                            shortcut: '⌥⇧N',
                            icon: <Sparkles size={14} />,
                            dividerBefore: true,
                          },
                        ]
                      : []),
                  ]}
                  onSelect={(val) => {
                    if (val === 'markdown') void handleCreateMarkdown(null);
                    else if (val === 'canvas') void handleCreateCanvas(null);
                    else if (val === 'artifact') handleOpenUploadArtifact(null);
                    else if (val === 'capture') setQuickCaptureOpen(true);
                  }}
                />
                <button
                  type="button"
                  className="budde-icon-btn"
                  aria-label="收起侧栏"
                  title="收起侧栏 (⌘\)"
                  onClick={() => {
                    if (isMobile) setMobileLeftOpen(false);
                    else setLeftPanelOpen(false);
                  }}
                >
                  <PanelLeftClose size={14} />
                </button>
              </div>
            </div>

            {activeLeftView === 'tree' ? (
              <>
                <div className="wb-tree-tools">
                  <input
                    className="budde-input is-compact"
                    placeholder="过滤当前空间标题…"
                    value={filterQuery}
                    onChange={(e) => setFilterQuery(e.target.value)}
                  />
                  {activeSpace && treeIndex ? (
                    (() => {
                      const expandableIds = Object.values(treeIndex.nodesById)
                        .filter((n) => n.has_children || (treeIndex.childrenByParent[n.id]?.length ?? 0) > 0)
                        .map((n) => n.id);
                      const hasExpanded = (expandedBySpace[activeSpace.id] ?? []).length > 0;
                      return (
                        <button
                          type="button"
                          className="budde-icon-btn"
                          style={{ width: '26px', height: '26px', flexShrink: 0 }}
                          aria-label={hasExpanded ? '折叠全部目录' : '展开全部目录'}
                          title={hasExpanded ? '折叠全部目录' : '展开全部目录'}
                          disabled={expandableIds.length === 0}
                          onClick={() => {
                            if (hasExpanded) collapseAll(activeSpace.id);
                            else expandAll(activeSpace.id, expandableIds);
                          }}
                        >
                          {hasExpanded ? <ChevronsDownUp size={13} /> : <ChevronsUpDown size={13} />}
                        </button>
                      );
                    })()
                  ) : null}
                </div>
                {treeIndex ? (
                  <RecursiveTree
                    index={treeIndex}
                    spaceSlug={activeSpace?.slug}
                    selectedNodeId={activeNodeId}
                    onSelectNode={handleSelectTreeNode}
                    onCreateChild={(pid) => void handleCreateMarkdown(pid)}
                    onUploadChildArtifact={handleOpenUploadArtifact}
                    onRenameNode={(n) => {
                      setRenameTarget(n);
                    }}
                    onDeleteNode={(n, mode) => void handleDeleteNode(n, mode)}
                    onMoveIntraSpace={(nid, aid, pos) => void handleMoveIntraSpace(nid, aid, pos)}
                    onOpenCrossSpaceMove={(n) => setMoveTarget(n)}
                  />
                ) : (
                  <div style={{ padding: '16px', fontSize: '12px', color: 'var(--text-3-aa)' }}>加载目录…</div>
                )}
              </>
            ) : (
              <Suspense fallback={null}>
                <TrashPanel
                  items={trashQuery.data?.items ?? []}
                  onRestore={(nid) => void handleRestoreNode(nid)}
                  onPurge={(nid) => void handlePurgeNode(nid)}
                />
              </Suspense>
            )}
            <div className="wb-left-footer">
              <button
                type="button"
                className={`wb-left-footer-btn ${activeLeftView === 'trash' ? 'is-active' : ''}`}
                onClick={() => setActiveLeftView(activeLeftView === 'trash' ? 'tree' : 'trash')}
              >
                {activeLeftView === 'trash' ? (
                  <>
                    <FolderTree size={14} aria-hidden="true" />
                    <span>返回文档目录</span>
                  </>
                ) : (
                  <>
                    <Trash2 size={14} aria-hidden="true" />
                    <span>回收站</span>
                    {(trashQuery.data?.items.length ?? 0) > 0 ? (
                      <span className="wb-left-footer-count tnum">{trashQuery.data!.items.length}</span>
                    ) : null}
                  </>
                )}
              </button>
            </div>
            {isMobile ? (
              <div style={{ display: 'flex', gap: '6px', padding: '8px 10px', borderTop: '1px solid var(--border)', flexShrink: 0 }}>
                <button
                  type="button"
                  className="budde-btn is-compact"
                  style={{ flex: 1 }}
                  onClick={() => {
                    setMobileLeftOpen(false);
                    openSettings('general');
                  }}
                >
                  <Settings2 size={12} /> 应用设置
                </button>
                <button
                  type="button"
                  className="budde-btn is-compact"
                  onClick={() => {
                    setMobileLeftOpen(false);
                    void handleLogout();
                  }}
                >
                  <LogOut size={12} /> 退出
                </button>
              </div>
            ) : null}
          </aside>
        ) : null}

        {!isMobile && showDocSidebars && leftPanelOpen ? <div className="wb-resizer" onPointerDown={handleResizePointerDown} /> : null}

        {/* Center Main Stage */}
        <main className="wb-main-stage">
          {centerView === 'lifecycle' && activeSpace && lifecycleEnabled ? (
            <Suspense fallback={<div className="wb-empty-state">加载工作流…</div>}>
              <LifecycleWorkspaceView
                spaceId={activeSpace.id}
                config={lifecycleConfigQuery.data ?? null}
                onOpenNode={(nid) => {
                  const found = treeIndex?.nodesById[nid];
                  if (found) {
                    openNode({ nodeId: found.id, spaceId: found.space_id, nodeKind: found.node_kind, title: found.title, preview: false });
                  }
                  navigateToNode(activeSpace.id, nid);
                }}
                onOpenQuickCapture={() => setQuickCaptureOpen(true)}
                onOpenConfig={() => {
                  setLifecycleTargetSpace(activeSpace);
                  setLifecycleConfigOpen(true);
                }}
              />
            </Suspense>
          ) : centerView === 'inbox' ? (
            <Suspense fallback={<div className="wb-empty-state">加载收件箱…</div>}>
              <AgentInboxView
                activeSpaceId={activeSpace?.id ?? null}
                onOpenNode={(spId, nid) => {
                  setActiveSpaceId(spId);
                  navigateToNode(spId, nid);
                }}
              />
            </Suspense>
          ) : activeNode && activeTab ? (
            historyViewOpen ? (
              <Suspense fallback={<div className="wb-empty-state">加载历史记录…</div>}>
                <RevisionHistoryView
                  node={activeNode}
                  onClose={() => setHistoryViewOpen(false)}
                  onReverted={(updated) => {
                    queryClient.setQueryData(['node', updated.id], updated);
                    void queryClient.invalidateQueries({ queryKey: ['tree', updated.space_id] });
                  }}
                />
              </Suspense>
            ) : (
            <>
              <div className="wb-doc-bar">
                <div className="wb-doc-bar-left">
                  <nav className="wb-breadcrumbs" aria-label="文档路径">
                    <span>{activeSpace?.name ?? 'Workspace'}</span>
                    {activeNode.ancestors.map((a) => (
                      <span key={a.id} style={{ display: 'inline-flex', alignItems: 'center', gap: '4px' }}>
                        <span className="wb-breadcrumb-sep">/</span>
                        <span>{a.title}</span>
                      </span>
                    ))}
                    <span className="wb-breadcrumb-sep">/</span>
                    <span className="wb-breadcrumb-current">{activeNode.title}</span>
                  </nav>

                  {activeSpace ? (() => {
                    const isPinnedDoc = (pinnedBySpace[activeSpace.id] ?? []).includes(activeNode.id);
                    const badge = formatPolicyPresetBadge(activeSpace.policy_preset);
                    const saveTitle = activeTab.hasConflict
                      ? '存在版本冲突，点击查看差异'
                      : editorSaving
                      ? '正在保存…'
                      : activeTab.isDirty
                      ? '有未保存修改'
                      : `已自动保存 · 点击查看历史记录`;
                    return (
                      <div className="wb-doc-meta-icons">
                        <Tooltip content={isPinnedDoc ? '取消置顶文档' : '置顶文档'} side="bottom">
                          <button
                            type="button"
                            className={`wb-doc-pin-btn ${isPinnedDoc ? 'is-pinned' : ''}`}
                            aria-label={isPinnedDoc ? '取消置顶文档' : '置顶文档'}
                            onClick={() => togglePinned(activeSpace.id, activeNode.id)}
                          >
                            {isPinnedDoc ? <PinOff size={12} /> : <Pin size={12} />}
                          </button>
                        </Tooltip>
                        <Tooltip content={`空间密级：${badge.shortLabel}（点击调整）`} side="bottom">
                          <button
                            type="button"
                            className={`wb-policy-pill is-compact-tier is-${badge.tone}`}
                            aria-label={`空间密级：${badge.shortLabel}`}
                            onClick={() => {
                              setPolicyTargetSpace(activeSpace);
                              setPolicyModalOpen(true);
                            }}
                          >
                            <ShieldIcon size={13} />
                            <span className="wb-policy-tier">{badge.tier}</span>
                          </button>
                        </Tooltip>
                        <Tooltip content={saveTitle} side="bottom">
                          <button
                            type="button"
                            className={`wb-doc-save-btn ${activeTab.hasConflict ? 'is-conflict' : editorSaving ? 'is-saving' : activeTab.isDirty ? 'is-dirty' : 'is-saved'}`}
                            aria-label={saveTitle}
                            onClick={() => setHistoryViewOpen(true)}
                          >
                            {activeTab.hasConflict ? (
                              <AlertTriangle size={13} aria-hidden="true" />
                            ) : editorSaving ? (
                              <Loader2 size={13} className="wb-spin" aria-hidden="true" />
                            ) : activeTab.isDirty ? (
                              <CloudUpload size={13} aria-hidden="true" />
                            ) : (
                              <Cloud size={13} aria-hidden="true" />
                            )}
                          </button>
                        </Tooltip>
                      </div>
                    );
                  })() : null}
                </div>

                <div className="wb-doc-bar-right">
                  {lifecycleEnabled ? (
                    <NodeLifecycleCapsule
                      node={activeNode}
                      itemTypes={lifecycleConfigQuery.data?.item_types ?? []}
                      onChanged={(nextLC) => {
                        queryClient.setQueryData(['node', activeNode.id], (prev: NodeDetail | undefined) =>
                          prev ? { ...prev, lifecycle: nextLC } : prev
                        );
                        void queryClient.invalidateQueries({ queryKey: ['tree', activeNode.space_id] });
                        void queryClient.invalidateQueries({ queryKey: ['lifecycle-items', activeNode.space_id] });
                      }}
                    />
                  ) : null}

                  {isCanvasNode ? null : activeTab.nodeKind === 'markdown' ? (
                    activeTab.viewMode === 'split' || activeTab.viewMode === 'source' ? (
                      <Button size="sm" onClick={() => setTabViewMode(activeTab.tabId, 'edit')}>
                        返回文档视图
                      </Button>
                    ) : (
                      <div className="wb-doc-view-switch" role="group" aria-label="文档呈现方式">
                        <button
                          type="button"
                          className={`wb-doc-view-btn ${activeTab.viewMode === 'edit' ? 'is-active' : ''}`}
                          onClick={() => setTabViewMode(activeTab.tabId, 'edit')}
                          title="文档视图"
                          aria-pressed={activeTab.viewMode === 'edit'}
                        >
                          <FileText size={12} />
                          <span>文档</span>
                        </button>
                        {mindmapCheck.eligible ? (
                          <button
                            type="button"
                            className={`wb-doc-view-btn ${activeTab.viewMode === 'mindmap' ? 'is-active' : ''}`}
                            onClick={() => setTabViewMode(activeTab.tabId, 'mindmap')}
                            title="思维导图视图（幕布样式）"
                            aria-pressed={activeTab.viewMode === 'mindmap'}
                          >
                            <Network size={12} />
                            <span>导图</span>
                          </button>
                        ) : (
                          <Tooltip content={mindmapCheck.reason ?? '仅纯大纲文档支持思维导图视图'} side="bottom">
                            <button
                              type="button"
                              className="wb-doc-view-btn is-disabled"
                              aria-disabled="true"
                              onClick={() => pushToast(mindmapCheck.reason ?? '当前文档格式较复杂，暂不支持思维导图', 'info')}
                            >
                              <Network size={12} />
                              <span>导图</span>
                            </button>
                          </Tooltip>
                        )}
                      </div>
                    )
                  ) : (
                    <div className="wb-mode-switch" role="group" aria-label="交互页视图模式">
                      {(['preview', 'split', 'source'] as ArtifactViewMode[]).map((m) => (
                        <button
                          key={m}
                          type="button"
                          className={`wb-mode-btn ${activeTab.viewMode === m ? 'is-active' : ''}`}
                          onClick={() => setTabViewMode(activeTab.tabId, m)}
                        >
                          {m === 'preview' ? '预览' : m === 'split' ? '分屏' : '源码'}
                        </button>
                      ))}
                    </div>
                  )}

                  <Button
                    variant="primary"
                    size="sm"
                    onClick={() => setRightPanelTab('egress')}
                  >
                    <Globe size={12} /> 分享
                  </Button>

                  <Tooltip content="历史记录" side="bottom">
                    <button
                      type="button"
                      className="budde-icon-btn"
                      style={{ width: '28px', height: '28px' }}
                      aria-label="历史记录"
                      onClick={() => setHistoryViewOpen(true)}
                    >
                      <History size={15} />
                    </button>
                  </Tooltip>

                  {activeSpace ? (
                    <Dropdown
                      ariaLabel="文档更多操作"
                      align="end"
                      trigger={
                        <span className="budde-icon-btn" style={{ width: '28px', height: '28px' }} title="更多操作">
                          <MoreHorizontal size={15} />
                        </span>
                      }
                      options={[
                        ...(activeTab.nodeKind === 'markdown' && !isCanvasNode && !isMobile
                          ? [{ value: 'wide', label: widePage ? '恢复标准页宽' : '切换宽页模式', icon: widePage ? <Minimize2 size={14} /> : <Maximize2 size={14} /> }]
                          : []),
                        ...(activeTab.nodeKind === 'markdown' && !isCanvasNode && !isNarrow
                          ? [{ value: 'outline', label: outlineOpen ? '收起文档目录' : '展开文档目录', icon: <ListTree size={14} /> }]
                          : []),
                        {
                          value: 'pin',
                          label: (pinnedBySpace[activeSpace.id] ?? []).includes(activeNode.id)
                            ? '取消置顶文档'
                            : '置顶文档',
                          icon: (pinnedBySpace[activeSpace.id] ?? []).includes(activeNode.id)
                            ? <PinOff size={14} />
                            : <Pin size={14} />,
                        },
                        { value: 'rename', label: '重命名文档', icon: <Pencil size={14} /> },
                        { value: 'copy-id', label: '复制文档 ID', icon: <Copy size={14} />, dividerBefore: true },
                        { value: 'copy-agent', label: '复制 Agent 引用', icon: <Sparkles size={14} /> },
                        { value: 'copy-link', label: '复制文档链接', icon: <Link2 size={14} /> },
                        { value: 'history', label: '查看历史记录', icon: <History size={14} />, dividerBefore: true },
                        ...(activeTab.nodeKind === 'markdown' && !isCanvasNode
                          ? [
                              ...(mindmapCheck.eligible
                                ? [{ value: 'mode-mindmap', label: activeTab.viewMode === 'mindmap' ? '切换回文档视图' : '切换为思维导图', icon: <Network size={14} /> }]
                                : []),
                              { value: 'export-doc', label: '导出文档（MD / HTML / PDF）…', icon: <Download size={14} /> },
                              { value: 'mode-split', label: activeTab.viewMode === 'split' ? '退出分屏视图' : '分屏对照视图', icon: <FileCode2 size={14} /> },
                              { value: 'mode-source', label: activeTab.viewMode === 'source' ? '返回文档视图' : '查看 Markdown 源码', icon: <FileText size={14} /> },
                            ]
                          : []),
                        { value: 'export', label: '空间导入 / 导出…', icon: <ArrowLeftRight size={14} /> },
                        { value: 'policy', label: '空间密级与出站策略…', icon: <ShieldIcon size={14} />, dividerBefore: true },
                        { value: 'space_settings', label: '空间设置…', icon: <Settings2 size={14} /> },
                        { value: 'trash', label: '移入回收站（含子文档）', icon: <Trash2 size={14} />, danger: true, dividerBefore: true },
                      ]}
                      onSelect={(val) => {
                        if (val === 'wide') setWidePage(!widePage);
                        else if (val === 'outline') toggleOutlineOpen();
                        else if (val === 'pin') togglePinned(activeSpace.id, activeNode.id);
                        else if (val === 'copy-id') {
                          void copyToClipboard(activeNode.id).then((ok) =>
                            pushToast(ok ? '已复制文档 ID' : '复制失败', ok ? 'ok' : 'danger')
                          );
                        } else if (val === 'copy-agent') {
                          void copyToClipboard(
                            formatAgentNodeCitation(activeNode.title, activeNode.id, activeNode.space_id)
                          ).then((ok) => pushToast(ok ? '已复制 Agent 引用' : '复制失败', ok ? 'ok' : 'danger'));
                        } else if (val === 'copy-link') {
                          void copyToClipboard(buildDocumentUrl(activeSpace.slug, activeNode.id)).then((ok) =>
                            pushToast(ok ? '已复制文档链接' : '复制失败', ok ? 'ok' : 'danger')
                          );
                        } else if (val === 'policy') {
                          setPolicyTargetSpace(activeSpace);
                          setPolicyModalOpen(true);
                        } else if (val === 'space_settings') {
                          openSettings('spaces', { spaceId: activeSpace.id });
                        } else if (val === 'history') setHistoryViewOpen(true);
                        else if (val === 'export-doc') setExportDocOpen(true);
                        else if (val === 'mode-mindmap') setTabViewMode(activeTab.tabId, activeTab.viewMode === 'mindmap' ? 'edit' : 'mindmap');
                        else if (val === 'mode-split') setTabViewMode(activeTab.tabId, activeTab.viewMode === 'split' ? 'edit' : 'split');
                        else if (val === 'mode-source') setTabViewMode(activeTab.tabId, activeTab.viewMode === 'source' ? 'edit' : 'source');
                        else if (val === 'export') openSettings('storage', { subTab: 'portability' });
                        else if (val === 'rename') {
                          const found = treeIndex?.nodesById[activeNode.id];
                          if (found) {
                            setRenameTarget(found);
                          }
                        } else if (val === 'trash') {
                          const found = treeIndex?.nodesById[activeNode.id];
                          if (found) void handleDeleteNode(found, 'cascade_trash');
                        }
                      }}
                    />
                  ) : null}
                </div>
              </div>

              {activeNode.node_kind === 'html_artifact' && activeTab.nodeKind === 'html_artifact' ? (
                <Suspense fallback={<div className="wb-empty-state">加载产物预览…</div>}>
                  <ArtifactWorkbenchView
                    node={activeNode}
                    viewMode={activeTab.viewMode}
                    onSaved={() => {
                      void queryClient.invalidateQueries({ queryKey: ['node', activeNode.id] });
                      void queryClient.invalidateQueries({ queryKey: ['tree', activeNode.space_id] });
                    }}
                  />
                </Suspense>
              ) : isCanvasNode ? (
                <Suspense fallback={<div className="wb-canvas-loading"><Loader2 size={16} className="wb-spin" /><span>正在加载画板引擎…</span></div>}>
                  <ExcalidrawCanvasEditor
                    nodeId={activeNode.id}
                    spaceId={activeNode.space_id}
                    initialTitle={activeNode.title}
                    readOnly={Boolean(activeNode.deleted_at)}
                    onTitleUpdated={(nextTitle) => {
                      updateTabMeta(activeNode.id, { titleSnapshot: nextTitle });
                      void queryClient.invalidateQueries({ queryKey: ['tree', activeNode.space_id] });
                      void queryClient.invalidateQueries({ queryKey: ['node', activeNode.id] });
                    }}
                  />
                </Suspense>
              ) : activeTab.nodeKind === 'markdown' ? (
                <Suspense fallback={<div style={{ padding: '32px', color: 'var(--text-3-aa)' }}>加载编辑器…</div>}>
                  <MarkdownEditorHost
                    node={activeNode}
                    tabId={activeTab.tabId}
                    viewMode={activeTab.viewMode}
                    onViewModeChange={(m) => setTabViewMode(activeTab.tabId, m)}
                    onSaved={(updated) => {
                      queryClient.setQueryData(['node', updated.id], updated);
                      void queryClient.invalidateQueries({ queryKey: ['tree', updated.space_id] });
                    }}
                    onSavingChange={setEditorSaving}
                    onRequestUploadArtifact={() => handleOpenUploadArtifact(activeNode.id)}
                    onOpenComments={() => setRightPanelTab('comments')}
                    onRequestCommentQuote={(q) => {
                      setPendingQuote(q);
                      setRightPanelTab('comments');
                      if (isMobile) setMobileRightOpen(true);
                    }}
                    docTypes={docTypesQuery.data?.item_types ?? []}
                    onManageDocTypes={() => openSettings('lifecycle', { spaceId: activeSpace?.id ?? null })}
                    onAutoEnrollWorkflow={
                      lifecycleEnabled
                        ? async (itemTypeId) => {
                            const dt = (docTypesQuery.data?.item_types ?? []).find((t) => t.id === itemTypeId);
                            if (!dt || !dt.workflow_enabled) return;
                            const defaultStage = dt.stages.find((s) => s.is_initial) ?? dt.stages[0];
                            if (activeNode.lifecycle) {
                              await lifecycleApi.updateNode(activeNode.id, {
                                expected_lifecycle_version: activeNode.lifecycle.lifecycle_version,
                                item_type_id: itemTypeId,
                                stage_id: defaultStage?.id ?? null,
                              });
                            } else {
                              await lifecycleApi.enroll(activeNode.id, {
                                status: 'active',
                                item_type_id: itemTypeId,
                                stage_id: defaultStage?.id ?? null,
                              });
                            }
                            await queryClient.invalidateQueries({ queryKey: ['node', activeNode.id] });
                            await queryClient.invalidateQueries({ queryKey: ['lifecycle-items', activeNode.space_id] });
                            await queryClient.invalidateQueries({ queryKey: ['tree', activeNode.space_id] });
                          }
                        : undefined
                    }
                    exportOpen={exportDocOpen}
                    onExportOpenChange={setExportDocOpen}
                  />
                </Suspense>
              ) : null}
            </>
            )
          ) : (
            <div style={{ flex: 1, display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center', gap: '14px', padding: '24px' }}>
              <div style={{ fontSize: '18px', fontWeight: 600, color: 'var(--text-1)' }}>
                {activeSpace ? activeSpace.name : 'Budde Workspace'}
              </div>
              <div style={{ fontSize: '13px', color: 'var(--text-3-aa)', textAlign: 'center', maxWidth: '380px' }}>
                从左侧目录选择一篇文档，或创建新 Markdown 文档 / 上传交互式 HTML 产物开始工作。
              </div>
              <div style={{ display: 'flex', gap: '8px', flexWrap: 'wrap', justifyContent: 'center' }}>
                <button type="button" className="budde-btn is-primary" onClick={() => void handleCreateMarkdown(null)}>
                  <Plus size={14} /> 新建文档
                </button>
                <button type="button" className="budde-btn" onClick={() => void handleCreateCanvas(null)}>
                  <Shapes size={14} /> 新建画板
                </button>
                <button type="button" className="budde-btn" onClick={() => handleOpenUploadArtifact(null)}>
                  <FileCode2 size={14} /> 新建交互页（HTML）
                </button>
              </div>
            </div>
          )}
        </main>

        {/* Right Inspector & Rail (100% pure drawer panels, context-adaptive to active document) */}
        {showRightRail && effectiveRightTab && (isMobile ? mobileRightOpen : true) ? (
          <Suspense
            fallback={
              <aside className="wb-right-panel" aria-label="加载检查器">
                <div style={{ padding: '16px', fontSize: '12px', color: 'var(--text-3-aa)' }}>加载检查器…</div>
              </aside>
            }
          >
            <RightInspector
              activeTab={effectiveRightTab}
              node={activeNode}
              space={activeSpace}
              onClose={() => {
                setRightPanelTab(null);
                setMobileRightOpen(false);
              }}
              onNavigateNode={(nid) => {
                if (activeSpace) navigateToNode(activeSpace.id, nid);
              }}
              onNodeReverted={(updated) => {
                queryClient.setQueryData(['node', updated.id], updated);
                void queryClient.invalidateQueries({ queryKey: ['tree', updated.space_id] });
              }}
              onOpenShareCenter={() => openSettings('egress', { subTab: 'shares' })}
              onOpenPublishTargets={() => openSettings('egress', { subTab: 'targets' })}
              onJumpToHeading={(idx) => scrollToProseHeading(idx)}
              pendingQuote={pendingQuote}
              onClearPendingQuote={() => setPendingQuote(null)}
            />
          </Suspense>
        ) : null}

        {/* Right 42px Rail — strictly drawer toggles for the active document */}
        {showRightRail ? (
        <nav className="wb-rail is-right" aria-label="文档面板">
          {activeNode?.node_kind === 'html_artifact' ? (
            <Tooltip content="产物文件" side="left">
              <button
                type="button"
                className={`wb-rail-btn ${effectiveRightTab === 'artifact_files' ? 'is-active' : ''}`}
                aria-label="产物文件"
                onClick={() => toggleRightPanelTab('artifact_files')}
              >
                <FileCode2 size={16} />
              </button>
            </Tooltip>
          ) : null}
          <Tooltip content="行内评论" side="left">
            <button
              type="button"
              className={`wb-rail-btn ${effectiveRightTab === 'comments' ? 'is-active' : ''}`}
              aria-label="行内评论"
              onClick={() => toggleRightPanelTab('comments')}
            >
              <MessageSquare size={16} />
            </button>
          </Tooltip>
          {activeNode?.node_kind === 'markdown' && !isCanvasNode ? (
            <Tooltip content="双向链接" side="left">
              <button
                type="button"
                className={`wb-rail-btn ${effectiveRightTab === 'links' ? 'is-active' : ''}`}
                aria-label="双向链接"
                onClick={() => toggleRightPanelTab('links')}
              >
                <Link2 size={16} />
              </button>
            </Tooltip>
          ) : null}
          <Tooltip content="分享与发布" side="left">
            <button
              type="button"
              className={`wb-rail-btn ${effectiveRightTab === 'egress' ? 'is-active' : ''}`}
              aria-label="分享与发布"
              onClick={() => toggleRightPanelTab('egress')}
            >
              <Globe size={16} />
            </button>
          </Tooltip>
        </nav>
        ) : null}
      </div>

      {/* Desktop Bottom 26px Status Bar */}
      <footer className="wb-statusbar">
        <div className="wb-status-group">
          <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px' }}>
            <span className={`wb-sse-dot is-${sseStatus}`} aria-hidden="true" />
            {sseStatus === 'connected' ? '实时已连接' : sseStatus === 'reconnecting' ? '正在重连' : sseStatus === 'offline' ? '离线' : '连接中'}
          </span>
          {activeSpace ? <span>{activeSpace.slug}</span> : null}
          {activeSpace && syncHealthBadge ? (
            <button
              type="button"
              onClick={() => openSettings('storage')}
              title="查看存储同步与快照状态"
              style={{
                display: 'inline-flex',
                alignItems: 'center',
                gap: '5px',
                border: 'none',
                background: 'transparent',
                padding: '0 4px',
                cursor: 'pointer',
                fontSize: 'inherit',
                color:
                  syncHealthBadge.tone === 'danger'
                    ? 'var(--danger)'
                    : syncHealthBadge.tone === 'warn'
                    ? 'var(--warn-text)'
                    : syncHealthBadge.tone === 'ok'
                    ? 'var(--ok-text)'
                    : 'var(--text-3-aa)',
              }}
            >
              <Cloud size={11} aria-hidden="true" />
              <span>{syncHealthBadge.label}</span>
            </button>
          ) : null}
        </div>
        <div className="wb-status-group tnum">
          {activeNode ? <span>{activeNode.word_count} 字</span> : null}
          <span>{treeIndex?.totalActiveCount ?? 0} 文档</span>
        </div>
      </footer>

      {/* Mobile Bottom 4-Tab Nav (<= 768px) */}
      <nav className="wb-mobile-nav" aria-label="移动端导航">
        <button
          type="button"
          className={`wb-mobile-nav-btn ${mobileLeftOpen && activeLeftView === 'tree' ? 'is-active' : ''}`}
          onClick={() => {
            setActiveLeftView('tree');
            setMobileLeftOpen(true);
          }}
        >
          <FolderTree size={16} />
          <span>目录</span>
        </button>
        <button
          type="button"
          className="wb-mobile-nav-btn"
          onClick={() => setCommandPaletteOpen(true)}
        >
          <Search size={16} />
          <span>搜索</span>
        </button>
        <button
          type="button"
          className={`wb-mobile-nav-btn ${centerView === 'inbox' ? 'is-active' : ''}`}
          onClick={() => {
            if (activeSpace) navigate(`/w/${activeSpace.slug}/inbox`);
          }}
        >
          <Bot size={16} />
          <span>收件箱</span>
        </button>
        <button
          type="button"
          className={`wb-mobile-nav-btn ${mobileRightOpen ? 'is-active' : ''}`}
          disabled={!showRightRail}
          onClick={() => {
            setRightPanelTab(
              effectiveRightTab ?? (activeNode?.node_kind === 'html_artifact' ? 'artifact_files' : 'toc')
            );
            setMobileRightOpen(true);
          }}
        >
          <ListTree size={16} />
          <span>检查器</span>
        </button>
      </nav>

      {/* Modals & Palette */}
      {commandPaletteOpen ? (
        <Suspense fallback={null}>
          <CommandPalette
            open={commandPaletteOpen}
            onOpenChange={setCommandPaletteOpen}
            activeSpaceId={activeSpace?.id ?? null}
            activeNodeId={activeNode?.id ?? null}
            activeNodeTitle={activeNode?.title ?? null}
            lifecycleEnabled={lifecycleEnabled}
            onSelectSearchHit={handleSelectSearchHit}
            onCreateMarkdown={() => void handleCreateMarkdown(null)}
            onUploadArtifact={() => handleOpenUploadArtifact(null)}
            onOpenTrash={() => {
              setActiveLeftView('trash');
              setLeftPanelOpen(true);
            }}
            onOpenAppSettings={() => openSettings('general')}
            onOpenSpaceSettings={() => openSettings('spaces', { spaceId: activeSpace?.id ?? null })}
            onOpenLifecycle={activeSpace ? () => navigate(`/w/${activeSpace.slug}/lifecycle`) : undefined}
            onOpenQuickCapture={lifecycleEnabled ? () => setQuickCaptureOpen(true) : undefined}
            onOpenInbox={activeSpace ? () => navigate(`/w/${activeSpace.slug}/inbox`) : undefined}
            onOpenMcpSettings={() => openSettings('mcp')}
            onOpenStorageSettings={() => openSettings('storage')}
          />
        </Suspense>
      ) : null}

      {createSpaceOpen ? (
        <Suspense fallback={null}>
          <CreateSpaceDialog
            open={createSpaceOpen}
            onOpenChange={setCreateSpaceOpen}
            onSubmit={handleCreateSpace}
          />
        </Suspense>
      ) : null}

      {renameTarget !== null ? (
        <Suspense fallback={null}>
          <RenameNodeDialog
            target={renameTarget}
            onClose={() => setRenameTarget(null)}
            onSubmit={handleRenameSubmit}
          />
        </Suspense>
      ) : null}

      {moveTarget !== null ? (
        <Suspense fallback={null}>
          <CrossSpaceMoveModal
            open={moveTarget !== null}
            node={moveTarget}
            spaces={spaces}
            onClose={() => setMoveTarget(null)}
            onMoved={(targetSpaceId) => {
              void queryClient.invalidateQueries({ queryKey: ['tree'] });
              setActiveSpaceId(targetSpaceId);
              pushToast('文档已迁移至目标空间', 'ok');
            }}
          />
        </Suspense>
      ) : null}

      {activeSpace && uploadArtifactOpen ? (
        <Suspense fallback={null}>
          <ArtifactUploadModal
            open={uploadArtifactOpen}
            spaceId={activeSpace.id}
            parentId={uploadArtifactParentId}
            onClose={() => setUploadArtifactOpen(false)}
            onUploaded={(res) => void handleArtifactUploaded(res)}
          />
        </Suspense>
      ) : null}

      {activeSpace && lifecycleEnabled && quickCaptureOpen ? (
        <Suspense fallback={null}>
          <QuickCaptureModal
            open={quickCaptureOpen}
            spaceId={activeSpace.id}
            itemTypes={lifecycleConfigQuery.data?.item_types ?? []}
            onClose={() => setQuickCaptureOpen(false)}
            onCaptured={(node, _lc, openNow) => {
              void queryClient.invalidateQueries({ queryKey: ['tree', activeSpace.id] });
              void queryClient.invalidateQueries({ queryKey: ['lifecycle-items', activeSpace.id] });
              if (openNow) {
                openNode({ nodeId: node.id, spaceId: node.space_id, nodeKind: node.node_kind, title: node.title, preview: false });
                navigateToNode(node.space_id, node.id);
              }
            }}
          />
        </Suspense>
      ) : null}

      {settingsOpen ? (
        <Suspense fallback={null}>
          <AppSettingsModal
            open={settingsOpen}
            onOpenChange={(next) => {
              setSettingsOpen(next);
              if (!next && isLegacySyncRoute && activeSpace) {
                navigate(`/w/${activeSpace.slug}`, { replace: true });
              }
            }}
            initialTab={settingsTab}
            initialSubTab={settingsSubTab}
            initialSpaceId={settingsSpaceId}
            spaces={spaces}
            activeSpaceId={activeSpace?.id ?? null}
            onSelectActiveSpace={(sid) => {
              setActiveSpaceId(sid);
              const sp = spaces.find((s) => s.id === sid);
              if (sp) navigate(`/w/${sp.slug}`);
            }}
            onSpaceUpdated={(updated) => {
              void queryClient.invalidateQueries({ queryKey: ['spaces'] });
              queryClient.setQueryData(['spaces'], (prev: { items: SpaceSummary[] } | undefined) =>
                prev ? { items: prev.items.map((s) => (s.id === updated.id ? updated : s)) } : prev
              );
            }}
            onSpaceDeleted={(deletedId) => {
              void queryClient.invalidateQueries({ queryKey: ['spaces'] });
              if (activeSpaceId === deletedId) {
                setActiveSpaceId(null);
                navigate('/');
              }
            }}
            onRequestCreateSpace={() => setCreateSpaceOpen(true)}
            onOpenPolicyModal={(sp) => {
              setPolicyTargetSpace(sp);
              setPolicyModalOpen(true);
            }}
            onOpenLifecycleConfig={(sp) => {
              setLifecycleTargetSpace(sp);
              setLifecycleConfigOpen(true);
            }}
            onLoggedOut={() => {
              setSettingsOpen(false);
              void handleLogout();
            }}
          />
        </Suspense>
      ) : null}

      {lifecycleModalSpace && lifecycleConfigOpen ? (
        <Suspense fallback={null}>
          <LifecycleConfigModal
            open={lifecycleConfigOpen}
            spaceId={lifecycleModalSpace.id}
            config={
              lifecycleModalSpace.id === activeSpace?.id
                ? (docTypesQuery.data ?? lifecycleConfigQuery.data ?? null)
                : (lifecycleModalConfigQuery.data ?? null)
            }
            onClose={() => {
              setLifecycleConfigOpen(false);
              setLifecycleTargetSpace(null);
            }}
            onUpdated={() => {
              const targetId = lifecycleModalSpace.id;
              void queryClient.invalidateQueries({ queryKey: ['doc-types', targetId] });
              void queryClient.invalidateQueries({ queryKey: ['lifecycle-config', targetId] });
              void queryClient.invalidateQueries({ queryKey: ['lifecycle-items', targetId] });
              void queryClient.invalidateQueries({ queryKey: ['tree', targetId] });
            }}
          />
        </Suspense>
      ) : null}

      {(policyTargetSpace ?? activeSpace) && policyModalOpen ? (
        <Suspense fallback={null}>
          <SpacePolicyModal
            open={policyModalOpen}
            onOpenChange={(v) => {
              setPolicyModalOpen(v);
              if (!v) setPolicyTargetSpace(null);
            }}
            space={(policyTargetSpace ?? activeSpace)!}
            onSpaceUpdated={(updated) => {
              void queryClient.invalidateQueries({ queryKey: ['spaces'] });
              queryClient.setQueryData(['spaces'], (prev: { items: SpaceSummary[] } | undefined) =>
                prev ? { items: prev.items.map((s) => (s.id === updated.id ? updated : s)) } : prev
              );
            }}
          />
        </Suspense>
      ) : null}
      </div>
    </TooltipProvider>
  );
}
