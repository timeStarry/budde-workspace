# Budde Workspace 前端技术方案设计（React + TypeScript + Tiptap + CodeMirror 6）

| 属性 | 说明 |
| :--- | :--- |
| **文档编号** | `DESIGN-06` |
| **对应文件** | `docs/design/06-frontend-technical-spec.md` |
| **架构层级** | `L0–L2` 开源前端工作台与 PWA 运行时（严格遵循左移分层 Shift Left 边界，零私有环境耦合） |
| **对齐基线** | `PRD-00`–`PRD-06`（`docs/prd/00`–`06`）· `DESIGN.md`（精密日光语义令牌与多主题扩展契约）· `DESIGN-01`–`DESIGN-05` · 收敛桌面与移动端布局基线 |
| **覆盖范围** | 技术栈与工程目录架构、规范化状态管理与虚拟化递归树、三模式无损 Markdown 编辑器（Tiptap ↔ CodeMirror 6）、沙箱 HTML 产物渲染与行级 Diff 审阅、PWA 离线壳层、性能预算、无障碍规则与自动化验证矩阵 |

---

## 1. 技术栈选型、工程目录架构与核心契约

### 1.1 前端技术栈矩阵

Budde Workspace 前端定位为高密度、低视觉噪点的自托管桌面级知识与人工智能代理（AI Agent）协同工作台，同时兼容平板与移动端渐进式网页应用（Progressive Web App, PWA）。选型坚持**标准 Web 平台优先、按需懒加载、强类型边界与严格语义令牌绑定**四项工程原则：

| 层次 | 选型方案 | 版本基线 | 选型理由与硬约束 |
| :--- | :--- | :--- | :--- |
| **核心框架** | React + TypeScript | React `19.x` / TS `5.7+` | 严格模式（`strict: true`、`noUncheckedIndexedAccess: true`、`exactOptionalPropertyTypes: true`）；利用并发过渡（`useTransition`）与 `useDeferredValue` 隔离高频树过滤与长文档预览渲染。 |
| **构建与打包** | Vite | Vite `6.x` | 原生 ESM 开发体验、精准 `manualChunks` 拆包、原生 Web Worker 打包（`new Worker(new URL(..., import.meta.url), { type: 'module' })`）与构建产物预算检查。 |
| **样式与设计令牌** | Tailwind CSS v4 + CSS 自定义属性 | Tailwind `4.x` | 通过 `@theme` 将全部颜色、圆角、阴影、字号严格绑定至 `DESIGN.md` 语义自定义属性（CSS Custom Properties，基于原生 `light-dark()` 与 `[data-theme]` 扩展）；业务代码严禁出现硬编码十六进制色值或原始 `rgb()`/`hsl()`。 |
| **无障碍基础原语** | Radix UI（按组件按需引入）+ 原生 `<dialog closedby="any">` | Radix `1.x` / Native HTML | 下拉菜单、弹出层、开关、工具提示采用无样式网页无障碍富互联网应用（Accessible Rich Internet Applications, ARIA）原语；命令面板（`⌘K`）与确认弹窗统一采用原生 `<dialog closedby="any">`，并内置 Safari 特性检测降级适配器与 `DESIGN-04 §5.3` 顶层退场守卫（见第 1.4 节）。 |
| **服务端状态** | TanStack Query（`@tanstack/react-query`） | `5.x` | 统一承载空间、文档树、节点详情、修订列表、生命周期视图、Agent Inbox、分享与同步目标的请求缓存、乐观更新回滚与并发请求取消（`AbortSignal`）。 |
| **客户端工作台状态** | Zustand | `5.x` | 承载多文档标签栏、对称双停靠栏展开态与可调宽偏好、单空间聚焦树展开态与子树聚焦栈、编辑器视图模式、离线草稿索引与实时连接健康态；仅对稳定布局状态开启持久化，编辑高频击键绝不触发全局 Store 重渲染。 |
| **富文本编辑内核** | Tiptap + ProseMirror | Tiptap `2.x+` / PM `1.x` | 可扩展文档模型（Schema）精准映射规范化 GitHub 风格 Markdown（GitHub Flavored Markdown, GFM）与 Budde 扩展抽象语法树（Abstract Syntax Tree, AST），支持不可变通用唯一按时间排序标识符（Universally Unique Lexicographically Sortable Identifier, ULID）双链、Callout、Mermaid、KaTeX、HTML 产物卡片与原始 HTML 透传节点。 |
| **源码编辑内核** | CodeMirror 6 | `@codemirror/*` `6.x` | 虚拟化视口渲染、低内存开销处理 `> 200 KiB` / `> 2,500` 块大文档、原生不可变事务栈与精确行号坐标系，动态懒加载语言高亮包。 |
| **虚拟滚动** | TanStack Virtual（`@tanstack/react-virtual`） | `3.x` | 支撑 `5,000+` 节点递归文档树、大文档行级差异（Diff）视图与审计日志长列表的稳定 60fps 滚动。 |
| **图标体系** | Lucide React（受控白名单子集） | `0.4x+` | 严格对齐 `PRD-01 §2.1.1` 受控图标名白名单（`^[a-z0-9-]{1,40}$`）与 `DESIGN.md §6.1` 描边规范，统一 `12 / 14 / 15 / 16 / 22px` 五档尺寸（`.ic-xxs` 至 `.ic-lg`）。 |
| **本地持久化与 PWA** | `idb`（异步加载）+ `vite-plugin-pwa`（Workbox） | `idb 8.x` / Workbox `7.x` | 承载断网增量草稿与 `HTTP 409` 冲突暂存区（按 `(user_id, space_id, node_id)` 隔离），严格执行登出/`401` 的 `authEpoch` 零残留清除与 `strict_private` 禁落盘开关。 |

### 1.2 工程目录架构（Feature-Sliced Modularity）

前端源码统一收口在 `web/` 目录下，严格划分应用壳层（`app`）、垂直业务特性模块（`features/*`）与底层共享内核（`shared/*`），单向依赖规则为：`app -> features -> shared`，禁止 `features` 间循环依赖，禁止 `shared` 反向导入 `features`。

```text
web/
├── index.html                          # 极简首屏壳 + 防闪烁 color-scheme / data-theme 同步内联脚本
├── public/
│   ├── manifest.webmanifest            # PWA 应用清单（图标、独立窗口模式、快捷方式）
│   └── icons/                          # 标准 PWA 图标集
├── src/
│   ├── main.tsx                        # React 19 createRoot、全局 ErrorBoundary 与 PWA SW 注册
│   ├── app/                            # 应用壳层、全局布局几何、认证路由与实时事件总线
│   │   ├── AppShell.tsx                # 桌面 7 区对称双停靠栏 + 40px 标签栏 + 26px 状态栏 + 移动端 52px 底栏
│   │   ├── Router.tsx                  # /login、/login/mfa (TOTP/恢复码挑战) 与 /w/{space_slug}/n/{ulid} 深链接守卫
│   │   ├── providers/                  # QueryClientProvider、ThemeProvider、RealtimeProvider、EscapeStackProvider
│   │   ├── layout/                     # LeftDockRail(42px)、RightDockRail(42px)、TopTabBar(40px)、BottomStatusBar(26px)、MobileBottomNav(52px)、PaneResizer
│   │   ├── stores/                     # workbenchLayoutStore、tabsStore、realtimeStore (Zustand)
│   │   └── command-palette/            # 全局检索与命令面板 (⌘K / ⌘⇧P，壳层内联触发，检索体异步拆包)
│   ├── features/
│   │   ├── auth/                       # 登录表单、TOTP 多因素认证 (MFA) 半认证挑战与恢复码验证页
│   │   ├── tree/                       # 248px 单空间聚焦递归文档树、空间切换器、虚拟滚动、25%/50%/25% 拖放、跨空间迁移预检弹窗
│   │   │   ├── components/             # SpaceSwitcher、RecursiveTree、TreeRow、SubtreeFocusHeader、CrossSpaceMoveModal
│   │   │   ├── hooks/                  # useNormalizedTree、useTreeDnd、useTreeKeyboardNav
│   │   │   ├── utils/                  # flattenVisibleTree.ts、fractionalIndex.ts、dropZoneMath.ts
│   │   │   └── treeStore.ts            # 展开态、聚焦子树根、树内过滤词、乐观移动快照
│   │   ├── editor/                     # 三模式无损编辑器 (Edit | Split | Source)、AST 桥接、并发冲突解决与媒体上传
│   │   │   ├── components/             # CompactDocBar(38px)、TiptapCanvas、CodeMirrorCanvas、SplitSyncView、HoverBlockGutter、SlashCommandMenu、BubbleFormatMenu、ConflictBanner、ConflictMergeDialog
│   │   │   ├── ast/                    # canonicalParser.ts、originBlockIdPlugin.ts、dirtyBlockSerializer.ts、boundaryGuard.ts、syntaxPreflight.ts
│   │   │   ├── extensions/             # WikiLinkNode、CalloutNode、MermaidBlock、KaTeXNode、HtmlArtifactEmbedCard、RawHtmlPassThroughNode、FrontmatterHeader、ChildrenDirectiveNode、RawSourceFallbackBlock
│   │   │   ├── history/                # unifiedHistoryManager.ts (跨视图 Undo/Redo 边界帧)
│   │   │   ├── sync/                   # autosaveController.ts、imeGuard.ts、offlineDraftDb.ts (动态加载 idb)
│   │   │   └── upload/                 # mediaUploadPipeline.ts、sha256.worker.ts、pasteDropHandler.ts、assetPathResolver.ts
│   │   ├── artifacts/                  # 一等公民交互式 HTML 产物沙箱渲染、postMessage 桥接、包浏览器与上传向导
│   │   │   ├── components/             # ArtifactSandboxFrame、ArtifactToolbar、ArtifactFullscreenOverlay、BundleFileExplorer、ArtifactUploadModal、AmbiguousEntryDialog
│   │   │   ├── bridge/                 # postMessageBridge.ts、sandboxOriginGuard.ts
│   │   │   └── hooks/                  # useArtifactSession、useConcurrentSandboxLimiter (同屏上限 5)
│   │   ├── lifecycle/                  # 可选 1:0..1 正交生命周期：Pool / Active / Board / Archive 四视图、38px 顶栏单胶囊、可滚动文档头内联属性条、⌥⇧N 快速捕获
│   │   │   ├── components/             # LifecycleWorkbench、PoolView、ActiveView、BoardView、ArchiveView、DocBarLifecyclePill、DocHeaderPropsBar、LifecycleInspectorTab、QuickCaptureModal、StageMigrationModal
│   │   │   └── hooks/                  # useLifecycleQueries、useLifecycleMutations
│   │   ├── inbox/                      # 左侧全局 Agent Inbox、右侧检视器当前文档审阅面板、行级 Diff 查看器与行内评论
│   │   │   ├── components/             # GlobalAgentInbox、DocReviewInspector、ProposalCard、EgressApprovalCard、LineDiffViewer、InlineCommentPanel、DetachedCommentsBucket
│   │   │   ├── diff/                   # diff.worker.ts (Myers / diff-match-patch 行级与行内词级 Diff)
│   │   │   └── anchors/                # commentAnchorResolver.ts (heading_section / artifact_file 锚点解析)
│   │   ├── share/                      # 右侧分享与发布面板、全局分享管理中心、发布目标与投递日志查看器
│   │   │   ├── components/             # SharePublishInspector、ShareManagementCenter、ShareConfigForm、ExternalPublishSection、DeliveryLogDrawer
│   │   │   └── hooks/                  # useEgressPolicyGuardUI、useShareMutations、usePublicationActions
│   │   └── settings/                   # 工作台设置：空间与出站策略、MCP Token 一次性签发/吊销/审计日志、S3/Local FS 同步仪表板、Portable Bundle 导入导出向导
│   │       ├── components/             # SpacePolicySettings、McpTokenManager、AuditLogViewer、SyncDashboard、PortableImportWizard、ExportBundlePanel
│   │       └── hooks/
│   └── shared/
│       ├── tokens/                     # DESIGN.md / DESIGN-03 / DESIGN-04 语义 CSS 变量唯一定义源 + Tailwind v4 @theme 映射
│       │   ├── semantic.css            # 精密日光浅/深语义令牌（含 --text-3-aa 与 8 色 --tag-*-*）及 [data-theme] 扩展槽
│       │   ├── layout.css              # 对齐 DESIGN.md / DESIGN-03 的固定外框与可调面板几何度量变量
│       │   ├── motion.css              # 对齐 DESIGN-04 §3.4 的 --dur-* / --ease-* 动效令牌与主题切换原子帧守卫
│       │   └── tailwind-theme.css      # @theme inline 绑定至 var(--*)
│       ├── api/                        # 强类型 HTTP 客户端、CSRF 注入、标准错误码解包、SSE 订阅与 BroadcastChannel 适配
│       │   ├── client.ts               # fetch 封装、credentials: 'same-origin'、X-Budde-CSRF、X-Budde-Client-Id、401/403/409/429 解包
│       │   ├── types.ts                # 与 DESIGN-05 §2.2 DDL 及 PRD-00~06 逐字段对齐的规范 DTO 与枚举
│       │   ├── errorCodes.ts           # 完整 CanonicalErrorCode 枚举与旧别名归一化映射表
│       │   ├── realtime.ts             # SSE 流客户端 (ContiguousSeqWindow + Last-Event-ID) + BroadcastChannel 桥接
│       │   └── endpoints/              # auth.ts、spaces.ts、nodes.ts、revisions.ts、media.ts、artifacts.ts、lifecycle.ts、inbox.ts、shares.ts、publications.ts、sync.ts
│       ├── ui/                         # 纯展示无障碍设计系统基础组件 (Zero 业务耦合)
│       │   ├── Dialog.tsx              # 原生 <dialog closedby="any"> + variant('command'|'modal') + EscapeStack + Safari 降级
│       │   ├── escapeStack.ts          # 对齐 DESIGN-02 §8.2 的 6 层确定性 Esc 消解栈
│       │   ├── Button.tsx              # Primary / Outline / Subtle / Danger / Icon 变体
│       │   ├── DropdownMenu.tsx        # Radix DropdownMenu + 令牌样式（接入 EscapeStack）
│       │   ├── Switch.tsx              # 34×19px 语义开关 (role="switch")
│       │   ├── Toast.tsx               # 非阻断底部轻量反馈 (role="status" / role="alert")
│       │   ├── StatusBadge.tsx         # 语义状态胶囊与圆点
│       │   └── Icon.tsx                # 受控 Lucide 白名单渲染器
│       └── utils/                      # ulid.ts、escapeHtml.ts、returnToGuard.ts、clampDockedPaneWidth.ts、dateFormat.ts
├── scripts/
│   ├── lint-design-tokens.mjs          # CSS / TSX 硬编码色值、非法令牌与禁止动画属性静态门禁检查脚本
│   └── check-bundle-budget.mjs         # Vite 构建产物分块体积预算与首屏重型依赖隔离断言脚本
└── tests/
    ├── unit/                           # Vitest 单元测试（状态归约、乱序 SSE、锚点解析、SSRF/URL 守卫）
    ├── property/                       # fast-check Markdown 往返无损、块分裂与安全分隔符属性测试
    └── e2e/                            # Playwright 端到端集成测试 + axe-core 无障碍审计
```

### 1.3 语义设计令牌与 Tailwind CSS v4 绑定契约

所有视觉样式严格对齐 `DESIGN.md §2.1`（精密日光色板，Precision Daylight Palette）、`DESIGN-03 §2.4` 与 `DESIGN-04 §3.4`。语义变量集中声明于 `web/src/shared/tokens/`，通过原生 CSS `light-dark()` 自动响应浅/深外观，并通过根元素属性 `data-scheme="system | light | dark"` 与 `data-theme="daylight | <theme_id>"` 为后续多主题扩展预留无侵入覆盖点：

| 语义分类 | CSS 自定义属性（严格对齐 `DESIGN.md §2.1`） | 浅色基准值（Light） | 深色基准值（Dark） | Tailwind v4 映射类示例 |
| :--- | :--- | :--- | :--- | :--- |
| **画布与层级表面** | `--bg-canvas` / `--bg-panel` / `--bg-dock` / `--bg-tabbar` / `--bg-elevated` / `--bg-subtle` / `--bg-input` | `#ffffff` / `#f6f7f9` / `#f0f2f5` / `#eef0f3` / `#ffffff` / `#f7f8fa` / `#e9ecf0` | `#15171a` / `#1b1e23` / `#14161a` / `#111317` / `#22252b` / `#1d2026` / `#121418` | `bg-canvas`、`bg-panel`、`bg-dock`、`bg-tabbar`、`bg-elevated` |
| **交互态底色** | `--bg-hover` / `--bg-active` | `rgba(31,35,41,0.055)` / `rgba(51,112,255,0.10)` | `rgba(255,255,255,0.065)` / `rgba(76,136,255,0.17)` | `hover:bg-hover`、`bg-active` |
| **墨色层级（含 AA 辅墨色）** | `--text-1` / `--text-2` / `--text-3` / `--text-3-aa` / `--text-4` | `#1f2329` / `#4e5969` / `#86909c` / `#646a73` / `#b0b7c3` | `#eef0f4` / `#b0b7c3` / `#7e8694` / `#929aa8` / `#58606d` | `text-ink-1`、`text-ink-2`、`text-ink-3`、`text-ink-3-aa`、`text-ink-4` |
| **发丝级边框** | `--border` / `--border-strong` | `#e6e8ec` / `#d8dce3` | `rgba(255,255,255,0.075)` / `rgba(255,255,255,0.14)` | `border-hairline`、`border-hairline-strong` |
| **克制单品牌强调色** | `--accent` / `--accent-hover` / `--accent-text` / `--accent-on` / `--accent-soft-border` | `#3370ff` / `#245bdb` / `#245bdb` / `#ffffff` / `rgba(51,112,255,0.34)` | `#4c88ff` / `#669aff` / `#7aa7ff` / `#ffffff` / `rgba(122,167,255,0.40)` | `bg-accent`、`text-accent-ink`、`border-accent-soft` |
| **Diff 与批注语义** | `--diff-add-bg` / `--diff-add-text` / `--diff-del-bg` / `--diff-del-text` / `--comment-bg` / `--comment-underline` | 绿底 `#166534`、红底 `#991b1b`、琥珀批注下划线 | 暗绿底 `#86efac`、暗红底 `#fca5a5`、暗琥珀下划线 | `bg-diff-add`、`text-diff-add`、`bg-diff-del`、`bg-comment` |
| **状态反馈语义** | `--ok-text`/`--ok-bg`、`--warn-text`/`--warn-bg`、`--danger`/`--danger-bg`/`--danger-border` | `#15803d` / `#b45309` / `#d83931` | `#4ade80` / `#fbbf24` / `#f87171` | `text-ok`、`text-warn`、`text-danger` |
| **受控 8 色空间与生命周期微标** | `--tag-{blue,teal,green,amber,orange,rose,purple,slate}-{dot,text,bg}` | 严格映射 `DESIGN.md §2.4` 8 组低饱和点/字/底令牌 | 暗色高可读对应值 | `bg-tag-*`、`text-tag-*`（严禁自由十六进制输入） |
| **圆角、阴影与字体** | `--r-xs`(`4px`)、`--r-sm`(`6px`)、`--r-md`(`8px`)、`--r-tab`、`--r-full`、`--shadow-menu`、`--shadow-segment`、`--font-sans`、`--font-mono` | Inter + Noto Sans SC / JetBrains Mono | 同左（暗色加深阴影不透明度至 `0.52`） | `rounded-sm`、`rounded-md`、`shadow-menu`、`font-mono` |

**布局几何令牌（`shared/tokens/layout.css`，与 `DESIGN.md §2.1` 及 `DESIGN-03 §1.1 & §2.4` 严格一致）**：

> **固定垂直外框红线（`<= 104px`）**：桌面端常驻固定外框严格由 `--h-tabbar (40px)` + `--h-doc-bar (38px)` + `--h-status-bar (26px)` = `104px` 构成。**严禁**新增第二层常驻生命周期顶栏；已纳入生命周期的文档仅在 `38px` `doc-bar` 左区面包屑尾端内嵌 `24px` 紧凑胶囊，以及按需在可滚动 `<header class="doc-header">` 内渲染随正文滚动的 `.doc-props-bar`（纯文档额外高度严格为 `0px`）。

```css
:root {
  /* 固定外框几何常量（严格对齐 DESIGN.md §2.1） */
  --w-dock-rail:        42px;    /* 左右对称停靠导轨 */
  --h-tabbar:           40px;    /* 顶部多文档标签栏 */
  --h-doc-bar:          38px;    /* 唯一紧凑文档操作栏 */
  --h-status-bar:       26px;    /* 底部状态栏 */

  /* 可调停靠面板几何约束（对齐 DESIGN-03 §2.4） */
  --w-left-panel:       248px;   /* 默认宽；由 layoutStore 实时覆写 */
  --w-left-panel-min:   200px;
  --w-left-panel-max:   360px;
  --w-right-panel:      288px;   /* 默认宽；支持 260px–420px 拖拽记忆 */
  --w-right-panel-min:  260px;
  --w-right-panel-max:  420px;

  /* 内容画布与移动端安全区常量 */
  --w-doc-stage:        800px;
  --w-doc-stage-wide:   1160px;
  --w-page-frame:       1040px;
  --h-mobile-header:    44px;    /* 移动端 (<=768px) 顶栏 */
  --h-mobile-nav:       52px;    /* 移动端 (<=768px) 四标签底栏 */
  --w-mobile-drawer:    272px;   /* 移动端左侧树滑出抽屉 */
  --safe-bottom:        env(safe-area-inset-bottom, 0px);
}
```

### 1.4 原生 `<dialog closedby="any">` 封装、顶层退场与 6 层 `Esc` 栈协同

命令面板（`⌘K`）、跨空间迁移确认框、409 冲突合并弹窗、阶段/类型原子迁移弹窗与高危删除确认框统一通过 `shared/ui/Dialog.tsx` 渲染在浏览器顶层（Top Layer），彻底消除 `z-index` 层叠上下文冲突，并严格对齐三项跨规范约束：

1. **零悬空 `aria-labelledby`（无障碍门禁合规）**：类型层面强制至少提供 `title` 或 `ariaLabel` 之一；仅当渲染内置可见标题 `<h2 id={titleId}>{title}</h2>` 时绑定 `aria-labelledby={titleId}`，无内置标题时仅输出 `aria-label={ariaLabel}`，杜绝 `axe-core` `aria-valid-attr-value` 违规。
2. **双变体动效隔离（对齐 `DESIGN-04 §5.3`）**：
   - `variant="command"`（`dialog.cmd-dialog`）：严格遵守 `T0` `0ms` 瞬时开启与关闭，零过渡延迟；
   - `variant="modal"`（`dialog.modal-dialog`）：启用 `200ms` `@starting-style` 顶层进出场，退场统一经 `closeModalDialog` 运行时特性探针（`canTransitionDisplay()` + `data-closing` + `getAnimations({ subtree: true })` 空集合零阻塞兜底），兼容 Firefox / Safari 离散退出差异。
3. **6 层 `Esc` 确定性消解栈协同（对齐 `DESIGN-02 §8.2`）**：
   - `shared/ui/escapeStack.ts` 维护全局分层栈（`L1` 编辑浮层 → `L2` 下拉菜单 → `L3` 产物全屏 → `L4` 原生 `<dialog>` → `L5` Diff/树搜索 → `L6` 覆层抽屉/右侧面板）；
   - 当 `<dialog>` 内打开了 Radix 下拉或自定义菜单（位于更顶层）时，按 `Esc` 触发 `cancel` 事件后校验 `escapeStack.isTop(layerId)`：非栈顶时 `e.preventDefault()` 阻止穿透关闭外层弹窗，仅消解栈顶浮层。

```tsx
// web/src/shared/ui/Dialog.tsx
import { useEffect, useId, useRef, type ReactNode } from 'react';
import { escapeStack } from './escapeStack';
import { closeModalDialog } from './dialogExit';

interface DialogBaseProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  variant?: 'command' | 'modal';
  closedBy?: 'any' | 'closerequest' | 'none';
  className?: string;
  children: ReactNode;
}

export type DialogProps =
  | (DialogBaseProps & { title: string; ariaLabel?: never })
  | (DialogBaseProps & { title?: undefined; ariaLabel: string });

const supportsClosedBy =
  typeof HTMLDialogElement !== 'undefined' &&
  'closedBy' in HTMLDialogElement.prototype;

export function Dialog({
  open,
  onOpenChange,
  variant = 'modal',
  closedBy = 'any',
  title,
  ariaLabel,
  className,
  children,
}: DialogProps) {
  const ref = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  const layerId = useId();

  const requestClose = () => {
    const el = ref.current;
    if (!el || !el.open) return;
    if (variant === 'command') {
      el.close();
    } else {
      void closeModalDialog(el);
    }
  };

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    if (open) {
      if (!el.open) el.showModal();
      const unregister = escapeStack.push(layerId, 4, () => {
        if (closedBy !== 'none') requestClose();
      });
      return unregister;
    } else if (el.open) {
      requestClose();
    }
  }, [open, closedBy, layerId, variant]);

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const handleClose = () => onOpenChange(false);
    const handleCancel = (e: Event) => {
      // 若弹窗内存在更高优先级浮层（L1/L2）或禁止取消，拦截浏览器原生关闭
      if (closedBy === 'none' || !escapeStack.isTop(layerId)) {
        e.preventDefault();
        if (!escapeStack.isTop(layerId)) escapeStack.dismissTop();
        return;
      }
      if (variant === 'modal') {
        e.preventDefault();
        void closeModalDialog(el);
      }
    };
    // Safari 降级：仅主按键且点击坐标严格落在对话框外框矩形之外（排除内部滚动条点击）时关闭
    const handlePointerDown = (e: PointerEvent) => {
      if (supportsClosedBy || closedBy !== 'any' || e.button !== 0 || e.target !== el) return;
      if (!escapeStack.isTop(layerId)) return;
      const rect = el.getBoundingClientRect();
      const strictlyOutside =
        e.clientX < rect.left ||
        e.clientX > rect.right ||
        e.clientY < rect.top ||
        e.clientY > rect.bottom;
      if (strictlyOutside) requestClose();
    };
    el.addEventListener('close', handleClose);
    el.addEventListener('cancel', handleCancel);
    el.addEventListener('pointerdown', handlePointerDown);
    return () => {
      el.removeEventListener('close', handleClose);
      el.removeEventListener('cancel', handleCancel);
      el.removeEventListener('pointerdown', handlePointerDown);
    };
  }, [closedBy, layerId, onOpenChange, variant]);

  const variantClass = variant === 'command' ? 'cmd-dialog' : 'modal-dialog';

  return (
    <dialog
      ref={ref}
      aria-labelledby={title ? titleId : undefined}
      aria-label={title ? undefined : ariaLabel}
      className={[variantClass, className].filter(Boolean).join(' ')}
      {...({ closedby: closedBy } as Record<string, string>)}
    >
      {title ? (
        <header className="dialog-header">
          <h2 id={titleId} className="dialog-title">{title}</h2>
        </header>
      ) : null}
      {children}
    </dialog>
  );
}
```

### 1.5 核心领域 TypeScript 契约、CSRF 安全客户端与错误归一化（`shared/api/`）

#### 1.5.1 浏览器认证、双重 CSRF 防护与 MFA 半认证路由契约（`shared/api/client.ts`）

严格对齐 `DESIGN-01 §4.1` 与 `DESIGN-05 §4.1`：
- 所有工作区 API 请求强制携带 `credentials: 'same-origin'` 与当前标签页唯一随机 ULID 请求头 `X-Budde-Client-Id`（供 SSE 回声识别）；
- 应用启动（`GET /api/v1/auth/session`）或登录/权限升级（MFA 验证成功、修改密码导致会话轮换）响应中返回当前会话绑定的无状态 HMAC 令牌 `csrf_token`（驻留内存，严禁写入 URL）；所有非安全浏览器方法（`POST`、`PUT`、`PATCH`、`DELETE`）由 `client.ts` 自动注入 `X-Budde-CSRF: <csrf_token>` 请求头，与浏览器原生 `Origin` / `Sec-Fetch-Site` 构成双重跨站请求伪造（Cross-Site Request Forgery, CSRF）防线；
- **多因素认证（Multi-Factor Authentication, MFA）流转**：`POST /api/v1/auth/login` 若返回 `{ mfa_required: true, challenge_token, expires_at }`（5 分钟半认证挑战态），路由守卫自动导航至 `/login/mfa`（保留经 `sanitizeReturnTo` 校验的 `return_to`），提交 6 位 TOTP 验证码或单次恢复码至 `POST /api/v1/auth/mfa/verify` 换取正式业务会话与新的 `csrf_token`。

#### 1.5.2 规范领域 DTO（与 `DESIGN-05 §2.2` PostgreSQL 16 DDL 逐字段对齐）

```ts
// web/src/shared/api/types.ts
export type Ulid = string;
export type NodeKind = 'markdown' | 'html_artifact';
export type SpaceStatus = 'active' | 'archived' | 'trashed';
export type PolicyPreset = 'strict_private' | 'standard' | 'publish_ready' | 'custom';
export type LifecycleStatus = 'pool' | 'active' | 'paused' | 'done' | 'archived';
export type LifecyclePriority = 'p0' | 'p1' | 'p2' | 'p3';
export type CspProfile = 'strict_offline' | 'strict_offline_no_eval' | 'allow_https_static_media';
export type TagColorToken =
  | 'accent-blue' | 'accent-teal' | 'accent-green' | 'accent-amber'
  | 'accent-orange' | 'accent-rose' | 'accent-purple' | 'accent-slate';

export interface SpaceEgressPolicy {
  allow_public_share: boolean;
  allow_share_subtree: boolean;
  allowed_publish_targets: Ulid[];
  require_share_password: boolean;
  default_share_ttl_hours: number | null;
  max_share_ttl_hours: number | null;
  allow_raw_markdown_download: boolean;
  allow_artifact_external_media: boolean;
  require_human_approval_for_mcp_egress: boolean;
  mcp_draft_requires_approval: boolean;
  require_approval_for_mcp_writes: boolean;
  disable_offline_local_drafts: boolean;
}

export interface SpaceSummary {
  id: Ulid;
  slug: string;
  name: string;
  description: string;
  icon: { type: 'lucide' | 'emoji'; value: string; color_token: TagColorToken };
  sort_order: string;                  // Base62 分数索引
  policy_preset: PolicyPreset;
  egress_policy: SpaceEgressPolicy;
  policy_version: number;              // 顶层列，对齐 spaces.policy_version (OCC)
  enabled_modules: { lifecycle: boolean };
  lifecycle_config_version: number;    // 顶层列，对齐 spaces.lifecycle_config_version (阶段/类型删除 OCC)
  status: SpaceStatus;
  archived_at: string | null;
  deleted_at: string | null;
  updated_at: string;
}

export interface TreeNodeSummary {
  id: Ulid;
  space_id: Ulid;
  parent_id: Ulid | null;
  node_kind: NodeKind;
  title: string;
  slug: string;
  icon: { type: 'lucide' | 'emoji'; value: string; color_token?: TagColorToken } | null;
  sort_order: string;                  // Base62 分数索引（映射后端 nodes.sort_key），排序: sort_order ASC, id ASC
  current_revision: number;
  has_children: boolean;
  /** 纯文档为 null；仅已纳入生命周期时携带（entry_presentation 收口于此，不污染 nodes 表） */
  lifecycle_badge: {
    status: LifecycleStatus;
    entry_presentation: 'card' | 'expanded';
    color_token: TagColorToken;
    needs_review: boolean;
  } | null;
  has_unread_agent_activity: boolean;
  updated_at: string;
}

export interface NodeDetail extends TreeNodeSummary {
  content_body: string | null;
  content_hash: string;
  active_artifact_bundle_id: Ulid | null;
  tags: string[];
  word_count: number;
  ancestors: Array<{ id: Ulid; title: string; node_kind: NodeKind }>;
  lifecycle: NodeLifecycleProjection | null; // 纯文档严格为 null，前端渲染 0px
  deleted_at: string | null;
}

export interface NodeLifecycleProjection {
  status: LifecycleStatus;
  entry_presentation: 'card' | 'expanded';
  item_type_id: Ulid | null;
  stage_id: Ulid | null;
  previous_status: Exclude<LifecycleStatus, 'archived'> | null;
  previous_stage_id: Ulid | null;
  priority: LifecyclePriority | null;
  due_date: string | null;             // YYYY-MM-DD
  is_pinned: boolean;
  pinned_at: string | null;
  review_mode: 'inherit' | 'custom' | 'disabled';
  review_days_override: number | null;
  last_reviewed_at: string;
  next_review_due_at: string | null;
  entered_stage_at: string | null;
  completed_at: string | null;
  archived_at: string | null;
  needs_review: boolean;
  overdue_days: number;
  lifecycle_version: number;
  enrolled_at: string;
}
```

#### 1.5.3 规范错误码全集与后端嵌套错误信封解包（`shared/api/errorCodes.ts`）

后端所有错误响应采用嵌套信封 `{ error: { code, message, details }, request_id }`（对齐 `DESIGN-05 §4.1` 与 `PRD-00 §4.6`）。客户端在 `parseApiError()` 中单点完成嵌套信封解包与历史无前缀别名归一化，确保上层组件只消费唯一的 `CanonicalErrorCode` 联合类型：

```ts
// web/src/shared/api/errorCodes.ts
export type CanonicalErrorCode =
  | 'ERR_UNAUTHORIZED'
  | 'ERR_TOKEN_REVOKED'
  | 'ERR_TOKEN_SCOPE_DENIED'
  | 'ERR_SPACE_EGRESS_FORBIDDEN'
  | 'ERR_PUBLISH_TARGET_NOT_ALLOWED'
  | 'ERR_SPACE_MODULE_DISABLED'
  | 'ERR_SPACE_ARCHIVED_READONLY'
  | 'ERR_NOT_FOUND'
  | 'ERR_TARGET_NOT_FOUND'
  | 'ERR_REVISION_CONFLICT'
  | 'ERR_LIFECYCLE_VERSION_CONFLICT'
  | 'ERR_POLICY_VERSION_CONFLICT'
  | 'ERR_NODE_CYCLE_DETECTED'
  | 'ERR_CROSS_SPACE_EGRESS_DOWNGRADE'
  | 'ERR_ACTIVE_SHARES_EXIST'
  | 'ERR_ACTIVE_PUBLICATIONS_EXIST'
  | 'ERR_MIGRATION_REQUIRED'
  | 'ERR_ROLLBACK_CONFLICT'
  | 'ERR_PUBLISH_IN_PROGRESS'
  | 'ERR_SHARE_GONE'
  | 'ERR_BATCH_UNDO_EXPIRED'
  | 'ERR_PAYLOAD_TOO_LARGE'
  | 'ERR_CROSS_SPACE_PARENT_FORBIDDEN'
  | 'ERR_NODE_MAX_DEPTH_EXCEEDED'
  | 'ERR_INVALID_LIFECYCLE_TRANSITION'
  | 'ERR_LAST_STAGE_CANNOT_DELETE'
  | 'ERR_AMBIGUOUS_TARGET'
  | 'ERR_ARTIFACT_AMBIGUOUS_ENTRY'
  | 'ERR_ARTIFACT_DISALLOWED_FILE_TYPE'
  | 'ERR_SYNC_ENDPOINT_FORBIDDEN'
  | 'ERR_IMPORT_DRY_RUN_REQUIRED'
  | 'ERR_VALIDATION_FAILED'
  | 'ERR_RATE_LIMITED'
  | 'ERR_EXPORT_CONCURRENCY_LIMIT'
  | 'ERR_UNKNOWN';

export interface RawApiErrorBody<TDetails = Record<string, unknown>> {
  error?: {
    code?: string;
    message?: string;
    details?: TDetails;
  };
  request_id?: string;
}

export interface ApiErrorEnvelope<TDetails = Record<string, unknown>> {
  status: number;
  code: CanonicalErrorCode;
  message: string;
  details: TDetails;
  request_id?: string;
}

const LEGACY_ERROR_CODE_ALIASES: Record<string, CanonicalErrorCode> = {
  TREE_CYCLE_DETECTED: 'ERR_NODE_CYCLE_DETECTED',
  ACTIVE_SHARES_EXIST: 'ERR_ACTIVE_SHARES_EXIST',
  ACTIVE_PUBLICATIONS_EXIST: 'ERR_ACTIVE_PUBLICATIONS_EXIST',
  SPACE_EGRESS_FORBIDDEN: 'ERR_SPACE_EGRESS_FORBIDDEN',
  REVISION_CONFLICT: 'ERR_REVISION_CONFLICT',
  LIFECYCLE_DISABLED_IN_SPACE: 'ERR_SPACE_MODULE_DISABLED',
  LIFECYCLE_MIGRATION_REQUIRED: 'ERR_MIGRATION_REQUIRED',
  CROSS_SPACE_EGRESS_DOWNGRADE: 'ERR_CROSS_SPACE_EGRESS_DOWNGRADE',
};

export function normalizeErrorCode(raw?: string): CanonicalErrorCode {
  if (!raw) return 'ERR_UNKNOWN';
  if (raw in LEGACY_ERROR_CODE_ALIASES) return LEGACY_ERROR_CODE_ALIASES[raw]!;
  return raw as CanonicalErrorCode;
}

export async function parseApiError<TDetails = Record<string, unknown>>(
  res: Response
): Promise<ApiErrorEnvelope<TDetails>> {
  let body: RawApiErrorBody<TDetails> = {};
  try {
    body = (await res.json()) as RawApiErrorBody<TDetails>;
  } catch {
    // 非 JSON 代理错误回退至状态码默认信息
  }
  return {
    status: res.status,
    code: normalizeErrorCode(body.error?.code),
    message: body.error?.message ?? res.statusText,
    details: (body.error?.details ?? {}) as TDetails,
    request_id: body.request_id ?? res.headers.get('X-Request-Id') ?? undefined,
  };
}
```

---

## 2. 状态管理、多标签工作台与虚拟化递归树架构

### 2.1 三层状态边界与单一职责划分

为防止复杂编辑态与高频树更新造成整树重渲染或前后端状态漂移，前端状态严格划分为三层：

```mermaid
flowchart TD
    subgraph S1["层 1: 服务端权威缓存 (TanStack Query v5)"]
        Q1["spaces / activeSpacePolicy"]
        Q2["NormalizedTreeIndex (spaceId -> nodesById & childrenByParent)"]
        Q3["nodeDetail(nodeId) / revisions / links / inbox / shares"]
    end

    subgraph S2["层 2: 客户端工作台持久态 (Zustand v5 + localStorage)"]
        Z1["tabsStore (openTabs<=24, previewTabId, closedStack<=20)"]
        Z2["layoutStore (leftPanelOpen/Width, rightPanelTab/Width, splitRatio, theme, widePage)"]
        Z3["treeUiStore (expandedBySpace, focusedRootBySpace, filterQuery)"]
        Z4["realtimeStore (clientId, contiguousSeq, sseStatus)"]
    end

    subgraph S3["层 3: 高频局部编辑与瞬态 (ProseMirror / CM6 内部状态 + Refs)"]
        E1["当前活跃编辑缓冲区、选区、光标、IME isComposing 与 pendingRemoteRevision"]
        E2["UnifiedSessionHistory (跨视图 Undo/Redo 栈 <=200 步)"]
        E3["IndexedDB 未同步草稿 / 409 冲突暂存区 (异步按需加载 idb)"]
    end

    SSE["SSE Stream -> Leader 无条件 BroadcastChannel 扇出"] -->|"有界去重 + 连续低水位游标 + 单节点修订守卫"| S1
    SSE -->|"非活跃/洁净热更新 or IME 挂起 or 冲突通知"| S3
    S2 -->|"驱动订阅键"| S1
    S3 -->|"Autosave 1500ms / ⌘S"| S1
```

### 2.2 规范化文档树缓存与乐观更新回滚机制

#### 2.2.1 规范化数据结构（`NormalizedTreeIndex`）

单空间文档树以扁平规范化索引存储于 TanStack Query 缓存（`queryKey: ['tree', spaceId]`），配合 `select` 或独立选择器构建 `O(1)` 查表结构，彻底避免深层嵌套对象在每次节点重命名/移动时发生整树深拷贝：

```ts
export interface NormalizedTreeIndex {
  spaceId: Ulid;
  nodesById: Record<Ulid, TreeNodeSummary>;
  /** key 为 parent_id，根节点列表使用常量 '__ROOT__' */
  childrenByParent: Record<string, Ulid[]>;
  /** 超过 1,000 节点空间按需懒加载标记 */
  loadedParents: Record<string, boolean>;
  /** 空间总活跃节点数，>1000 时触发顶层 2 级 + 打开标签祖先链懒加载 */
  totalActiveCount: number;
}
```

**确定性排序比较器（严格对齐 `PRD-01 §3.4`）**：

```ts
export function compareSiblingNodes(a: TreeNodeSummary, b: TreeNodeSummary): number {
  if (a.sort_order !== b.sort_order) {
    // Base62 字母表按 ASCII / UTF-8 码点严格单调递增，严禁使用 localeCompare
    return a.sort_order < b.sort_order ? -1 : 1;
  }
  return a.id < b.id ? -1 : a.id > b.id ? 1 : 0;
}
```

#### 2.2.2 乐观更新与 `409` / `403` 确定性回滚状态机

所有树结构写操作（新建子文档、同空间拖拽重排、右键重命名、软删除）遵循标准 `onMutate → API → onError Rollback / onSettled Reconcile` 闭环：

| 操作类型 | 乐观预测变更 | 服务端返回错误时的确定性回滚与处理 |
| :--- | :--- | :--- |
| **同空间拖拽移动 / 重排** | 立即在客户端基于 `fractionalIndex.ts` 计算预估 `sort_order`，将节点从原 `childrenByParent[oldParent]` 移至新 `childrenByParent[newParent]` 并更新 `has_children`；记录变更前快照 `prevSnapshot`。 | - `409/422 ERR_NODE_CYCLE_DETECTED`：立即回滚至 `prevSnapshot`，弹出 Toast「不能将文档移入其自身子文档下」；<br>- `422 ERR_NODE_MAX_DEPTH_EXCEEDED`：回滚并提示「超出最大递归深度上限（32 层）」；<br>- `403 ERR_SPACE_ARCHIVED_READONLY`：回滚并提示「当前空间已归档为只读」；<br>- 成功后若服务端触发局部再平衡（`tree.rebalanced` 事件或响应携带 `rebalanced_siblings[]`），原子替换目标 `parent_id` 整层 `sort_order`。 |
| **跨空间拖拽 / 移动** | **禁止乐观移动**（因涉及出站边界降级、存量公开分享强制吊销、生命周期映射与隔离媒体复制）；先调用只读 `POST /api/v1/nodes/{id}/move/preflight`。 | 若预检或提交返回 `409`（`ERR_CROSS_SPACE_EGRESS_DOWNGRADE`、`ERR_ACTIVE_SHARES_EXIST`、`ERR_MIGRATION_REQUIRED`），打开合并式 `CrossSpaceMoveModal` 展示精确受影响清单；用户确认携带显式确认标记提交成功后，原子失效源/目标两空间 `['tree', spaceId]` 缓存并同步更新已打开标签的 `space_id`。 |
| **右键重命名 / 改图标** | 携带 `expected_revision` 调用 `PATCH /api/v1/nodes/{id}/metadata`，乐观更新 `nodesById[id].title` 与顶部标签标题。 | `409 ERR_REVISION_CONFLICT`：回滚节点标题并触发 `invalidateQueries(['node', id])` 拉取最新修订；`403`：回滚并提示空间只读。 |
| **切换空间出站策略 / 分享开关** | **严禁乐观放行外发**（安全控制面坚持服务端确认后生效）；携带 `expected_policy_version` 提交。 | 失败（`409 ERR_POLICY_VERSION_CONFLICT` / `403 ERR_SPACE_EGRESS_FORBIDDEN` / `409 ERR_ACTIVE_SHARES_EXIST` / `409 ERR_ACTIVE_PUBLICATIONS_EXIST`）驱动刷新或策略级联确认弹窗（选择 `suspend` 或 `revoke_all`）。成功后同步广播 `space.egress_policy_changed`，立即刷新 `38px` 顶栏分享按钮锁定态、`26px` 状态栏策略徽标、右侧分享面板，并在策略收紧时主动清空该空间 SW 媒体缓存桶。 |

### 2.3 虚拟化递归文档树（支撑 `5,000+` 节点无卡顿）

单空间递归树宽度基线为 `248px`（可拖拽调整 `200px–360px`），每一行采用严格等高 `30px`（与 `DESIGN-03 §4.2` `.tree-row` 对齐），结合 `@tanstack/react-virtual` 实现恒定 `O(Viewport)` DOM 节点数（无论树含 `500` 还是 `10,000` 个节点，DOM 仅挂载约 `25–35` 行）：

1. **增量扁平化可视行投影（`flattenVisibleTree`）**：
   - 仅从 `focusedRootId ?? '__ROOT__'` 开始执行前序深度优先遍历（Pre-order DFS），仅展开 `expandedSet.has(id)` 或处于过滤命中祖先链上的分支；
   - 令顶层根文档的 0-based 相对深度为 `relativeDepth = 0`（对应 1-based 第 1 层）。每个扁平化行对象仅包含 `{ id, relativeDepth, visualDepth: Math.min(relativeDepth, 5), isCapped: relativeDepth >= 5, hasChildren, isExpanded, isLoadingChildren, matchRange }`，其中 `visualDepth` 严格封顶于 **`5`（即 1-based 第 6 层，`4px + 5 × 14px = 74px` 封顶，与 `DESIGN-03 §4.1` 完全一致）**；超深层（`relativeDepth >= 5`）不再右移，在尾部槽位显示弱化深度微标（如 `L7`）并支持右键「聚焦此子树」复位相对深度为 `0`，确保 `248px` 面板下最深层标题仍有 `>= 89px` 净宽。
2. **大树懒加载阈值策略**：
   - 当空间活跃节点数 `<= 1,000` 时首屏一次性拉取轻量摘要；
   - 当空间活跃节点数 `> 1,000` 时首屏仅拉取顶层 2 级与当前已打开标签的完整祖先链；用户展开未加载分支（`has_children === true && !loadedParents[id]`）时，按 `GET /api/v1/spaces/{space_id}/tree?parent_id={id}&depth=1` 懒加载并插入延迟 `150ms` 显现的 `30px` 骨架占位行，展开 P95 渲染时间 `<= 50ms`。
3. **精确 `25% / 50% / 25%` 拖放命中区与 `600ms` 自动展开**：
   - 基于 Pointer Events（而非存在跨浏览器幽灵图抖动的原生 HTML5 Drag API）实现拖拽，并在悬浮于目标 `30px` 行时实时计算相对纵坐标比例 `ratio = (clientY - rowRect.top) / rowRect.height`：
     - `ratio < 0.25`：`position = 'before'`（行顶 `0ms` 瞬时绘制 `2px` `--accent` 插入线）；
     - `0.25 <= ratio <= 0.75`：`position = 'inside'`（高亮整行 `--accent-soft-border` 轮廓，若目标折叠且有子节点，启动 `600ms` 定时器自动展开分支）；
     - `ratio > 0.75`：`position = 'after'`（行底 `0ms` 瞬时绘制 `2px` `--accent` 插入线）。
   - 拖拽前在客户端即刻预检目标是否为被拖节点的后代（`O(depth <= 32)` 向上溯源），命中环路时鼠标显示禁止态且不渲染落点指示线，同时服务端仍执行最终顾问锁防环校验。

### 2.4 多文档标签栏（`40px`）与对称停靠布局状态持久化

#### 可辨识联合多文档标签状态机（`tabsStore.ts`，1:1 对齐 `DESIGN-02 §1.1`）

```ts
export type MarkdownViewMode = 'edit' | 'split' | 'source';
export type ArtifactViewMode = 'preview' | 'split' | 'source';

export interface OpenTabBase {
  tabId: Ulid;
  nodeId: Ulid;
  spaceId: Ulid;
  titleSnapshot: string;
  isPreview: boolean;       // 单击树节点复用唯一预览槽（标题斜体）；双击/编辑/Pin 固化
  isPinned: boolean;
  isDirty: boolean;
  hasConflict: boolean;
  lifecycleState: 'active' | 'trashed' | 'purged';
  diffContext: { fromRev: number; toRev: number; activityId?: Ulid } | null;
  proposalId: Ulid | null;  // 正在审阅的 AgentProposal ID
  scrollTop: number;
  cursorOffset: number;
  lastActiveAt: number;
}

export type OpenTab =
  | (OpenTabBase & { nodeKind: 'markdown'; viewMode: MarkdownViewMode })
  | (OpenTabBase & { nodeKind: 'html_artifact'; viewMode: ArtifactViewMode });
```

- **编译期状态约束**：通过 `nodeKind` 可辨识联合类型（Discriminated Union）从编译期杜绝非法状态组合（如 `html_artifact` 切入 `'edit'`），并保留每个标签独立的 `diffContext` 与 `proposalId` 审阅上下文。
- **容量上限与 LRU 淘汰**：最多保持 `24` 个常驻标签；超限时按 `lastActiveAt` 升序淘汰最久未活跃的**非固定（`!isPinned`）且非脏（`!isDirty`）**标签；全部被占用时保留并提示用户手动关闭标签。
- **关闭历史恢复**：维护最多 `20` 条已关闭标签栈，支持 `⌘⇧T` / `Ctrl+Shift+T` 逆序恢复。
- **关闭脏标签保护**：关闭 `isDirty === true` 的标签前先同步调用一次 `autosaveController.flushNow(nodeId)`；若因离线或 `HTTP 409` 失败，弹出 `<dialog>` 阻断确认（「重试保存 / 保留本地并稍后处理 / 丢弃更改并关闭」）。
- **跨空间协同**：非当前树空间的标签在标题左侧显示对应空间受控 8 色语义色点；激活该标签时若开启「同步左侧树至当前标签空间」（默认开启），自动切换 `activeSpaceId` 并展开祖先链滚动定位该节点。
- **对称双停靠布局持久化（`layoutStore.ts`，对齐 `DESIGN-03 §2.4` 与 `DESIGN-02 §1.1`）**：
  - `leftPanelOpen`（默认 `true`）、`leftPanelWidth`（默认 `248`，拖拽区间 `200..360`）；
  - `rightPanelTab`（默认 `null`，完整枚举 `'toc' | 'comments' | 'history' | 'share' | 'props' | 'lifecycle' | 'artifact_files' | null`）、`rightPanelWidth`（默认 `288`，拖拽区间 `260..420`）；
  - `splitEditorRatio`（`0.30..0.70`，默认 `0.50`）、`widePage`、`themeScheme`（`system | light | dark`）与 `themeId`（默认 `daylight`），持久化至 `localStorage`（命名空间 `budde:layout:v1`）；
  - 所有视口缩放或面板拖拽统一经 `clampDockedPaneWidth()` 动态夹紧，**在桌面停靠态强制保证 `.center-stage >= 420px`**。

### 2.5 跨浏览器标签页同步（`BroadcastChannel`）与乱序容忍 SSE 事件归约器

遵循 `PRD-01 §6.2` 与 `DESIGN-05 §4.2`，工作区下行实时通知统一采用 **服务器推送事件（Server-Sent Events, SSE）**（`GET /api/v1/events/stream`），辅以同浏览器 **`BroadcastChannel("budde-workspace-sync")`** 消除多窗口重复连接；同时在 `shared/api/realtime.ts` 中抽象 `RealtimeTransport` 接口保留未来扩展点。

#### 2.5.1 认证、Web Locks 单连接选举与 Leader 优先广播顺序

1. **安全建连**：使用支持同源 `HttpOnly` Cookie 的 `fetch` 流式 SSE 解析器（附带同源 `Origin` 校验），**严禁在 URL 查询参数中拼接任何令牌**（遵循 `PRD-01 §6.2` 安全红线），每次 HTTP 写请求均附加当前标签页唯一 `X-Budde-Client-Id`。
2. **多标签共享连接与强制先广播后过滤原则**：
   - 利用 `navigator.locks.request('budde-sse-leader', ...)` 选举唯一 Leader 标签维持单条 SSE 连接；
   - **关键不变量（消除同浏览器跨标签漏更新）**：Leader 收到任意 SSE 业务事件后，**必须先无条件将原始事件信封通过 `BroadcastChannel("budde-workspace-sync")` 扇出给所有 Follower 标签**，然后各标签页（含 Leader 自身）各自独立调用 `applyRealtimeEventWithGuard`，在本地比对 `evt.origin_client_id === selfTabClientId` 决定是否跳过本标签正文重载。因此 Leader Tab A 提交的修订，打开同一文档的 Follower Tab B 必然实时收到并热更新或进入冲突提示。
   - Leader 关闭时锁自动释放，`< 300ms` 内下一标签接管并携带 `Last-Event-ID: <contiguousSeq>` 增量续传。浏览器不支持 Web Locks 时降级为每标签独立 SSE 连接。

#### 2.5.2 兼容 PostgreSQL 并发提交乱序的有界去重 + 连续低水位游标（`ContiguousSeqWindow`）

后端 `realtime_events.event_seq` 由 PostgreSQL `BIGSERIAL` 分配并在事务提交时发送 `pg_notify`（`DESIGN-05 §2.2 & §4.2`）。在并发事务下，先分配 `seq = 100` 的长事务（如 `space.egress_policy_changed`）完全可能晚于 `seq = 101` 的短事务提交并到达前端。因此**严禁**以 `evt.event_seq <= lastEventSeq` 粗暴丢弃较小序号事件！

前端 `ContiguousSeqWindow` 采用**有界已见集合 + 连续低水位游标**：
- 维护容量 `2,048` 条的 FIFO 有界集合 `seenEventIds: Set<Ulid>`，按全局唯一 `event_id` 精确去重（防 `BroadcastChannel` 与重连补发重复应用）；
- 维护连续低水位游标 `contiguousSeq`（所有 `<= contiguousSeq` 的序号均已连续收到）与乱序缓冲集合 `outOfOrderSeqs: Set<number>`：
  - 收到 `evt.event_seq` 后，若 `seenEventIds.has(evt.event_id)` 则跳过；否则登记 `seenEventIds` 并**立即正常应用该事件**（无论 `evt.event_seq` 大于还是小于此前已见的最大序号）；
  - 将 `evt.event_seq` 纳入连续窗口推进 `contiguousSeq`（循环当 `outOfOrderSeqs.has(contiguousSeq + 1)` 时递增 `contiguousSeq`）；
  - 若某空洞序号持续 `> 5s` 未到达（例如对应事务回滚导致 `BIGSERIAL` 永久跳号），发起一次轻量对账或推进低水位跳过已确认回滚的空洞，同时断线重连始终携带 `Last-Event-ID: <contiguousSeq>` 确保绝不遗漏延迟提交的低序号事务；
  - 对单节点文档内容更新，继续以节点级 `revision_number <= cached.current_revision` 保证强单调性。

```ts
// web/src/shared/api/realtimeReducer.ts
export interface WorkspaceRealtimeEvent {
  event_seq: number;
  event_id: Ulid;
  type:
    | 'space.created' | 'space.updated' | 'space.reordered' | 'space.archived'
    | 'space.deleted' | 'space.restored' | 'space.egress_policy_changed'
    | 'node.created' | 'node.moved' | 'node.renamed' | 'node.metadata_updated'
    | 'node.trashed' | 'node.restored' | 'node.purged' | 'tree.rebalanced'
    | 'node.revision_committed' | 'link.graph_updated'
    | 'agent.activity_created' | 'agent.proposal_created' | 'egress.approval_created'
    | 'publication.updated' | 'sync.heartbeat' | 'sync.full_resync_required';
  origin_client_id: string;
  space_id: Ulid;
  payload: Record<string, unknown>;
}

export function applyRealtimeEventWithGuard(
  evt: WorkspaceRealtimeEvent,
  ctx: RealtimeReducerContext
): void {
  if (evt.type === 'sync.heartbeat') return;

  // 1. 按 event_id 有界集合精确去重，并推进连续低水位游标（严禁按 <= maxSeq 丢弃乱序提交事件）
  if (ctx.seqWindow.hasSeen(evt.event_id)) return;
  ctx.seqWindow.record(evt.event_id, evt.event_seq);

  if (evt.type === 'sync.full_resync_required') {
    ctx.triggerFullResync();
    return;
  }

  // 2. 本标签页回声跳过正文重载（其余标签已通过 BroadcastChannel 独立消费，不丢更新）
  if (evt.origin_client_id === ctx.selfTabClientId) return;

  // 3. 按事件类别路由至对应缓存与工作台状态更新（见下表）
  dispatchRealtimeEventByType(evt, ctx);
}
```

#### 2.5.3 全量 21 类实时事件归约路由表

| 事件类别 | TanStack Query / Zustand / 编辑器 / SW 确定性处置 |
| :--- | :--- |
| **`node.revision_committed`** | 校验 `revision_number > cached.current_revision`（落后则跳过）。未打开节点：失效 `['node', nodeId]` 并更新树修订号；已打开节点按三分支处置：① `isDirty === true` → 暂停自动保存、固化草稿至 IndexedDB、进入 `Conflict` 态并弹横幅；② `isComposing === true` → 仅记录 `pendingRemoteRevision = revision_number`，待 `compositionend` 判定（无变更热重载，**有变更转脏则立即转入 `Conflict` 态**）；③ 洁净且非组合态 → 拉取新版本保光标/滚动静默热更新。 |
| **`space.egress_policy_changed`** | 原子刷新 `['spaces']` 与 `['shares', spaceId]`、立即重算 `38px` 分享按钮锁定态与 `26px` 状态栏策略徽标；若策略收紧为 `strict_private` 或开启 `disable_offline_local_drafts`，立即向 Service Worker 发送 `PURGE_SPACE_CACHE(spaceId)` 清除该空间旧媒体缓存并清理该空间本地离线草稿。 |
| **`space.created / updated / reordered / archived / deleted / restored`** | 失效 `['spaces']`；若当前活跃空间变为 `archived`，切换该空间已打开标签为只读提示；若变为 `trashed`，将活跃空间切换至首个活跃空间并提示。 |
| **`node.created / moved / renamed / metadata_updated`** | 原地修补或失效源/目标 `['tree', spaceId]`；若节点已打开于标签栏，同步更新标签 `titleSnapshot` 与 `spaceId`（跨空间移动时自动刷新该文档分享面板）。 |
| **`node.trashed / restored / purged`** | 失效 `['tree', spaceId]` 与 `['trash', spaceId]`；若节点正打开于标签栏，将标签 `lifecycleState` 置为 `'trashed'`（挂载顶部「此文档已移入回收站 · 恢复 / 关闭」只读横幅）或 `'purged'`（只读归档态提示，若有未保存草稿允许另存为新文档）。 |
| **`tree.rebalanced`** | 原子替换目标 `parent_id` 整层节点的 `sort_order` 并重排 `childrenByParent[parentId]`。 |
| **`link.graph_updated`** | 若当前打开文档命中受影响节点，失效 `['node-links', nodeId]` 刷新底部反向链接与出链四态。 |
| **`agent.activity_created` / `agent.proposal_created` / `egress.approval_created`** | 递增左侧 `42px` 导轨 Agent Inbox 未读角标、更新树节点 `has_unread_agent_activity` 标记，失效 `['inbox']` 及对应文档 `['doc-review', nodeId]`。 |
| **`publication.updated`** | 失效对应节点的 `['publications', nodeId]`，实时刷新右侧分享/发布面板正交双状态（`remote_state` × `delivery_state`）。 |
| **`sync.full_resync_required`** | 失效 `['spaces']`、`['tree', activeSpaceId]`、`['inbox']`，并对所有 `openTabs` 批量执行版本号核验（脏标签若版本落后即转 `Conflict` 态）。 |

---

## 3. 三模式无损编辑器（`Edit | Split | Source`）架构

### 3.1 规范 GFM + 扩展 AST 与双模桥接架构

Budde Workspace 坚持**标准 UTF-8 `LF` Markdown 为唯一事实来源（Single Source of Truth, SSOT）**。编辑器内部维护一套规范化 AST 桥接层（基于 `remark-parse` + `remark-gfm` + `remark-frontmatter` + `remark-math` + Budde 自定义插件），实现 ProseMirror 文档树与 CodeMirror 6 源码文本之间的确定性双向映射：

```mermaid
flowchart LR
    MD["权威 Markdown 原文 (UTF-8 LF)"] --> PRE["语法完整性预检器 (SyntaxPreflight)"]
    PRE --> PARSE["Canonical GFM+Ext Parser (remark + OriginBlockSpanMap)"]
    PARSE --> PM["Tiptap / ProseMirror 文档树 (Edit 视图)"]
    PM -->|"OriginBlockIdHygienePlugin + tr.mapping"| DIRTY["Dirty-Block Serializer + BoundaryGuard"]
    DIRTY -->|"未触碰且唯一保留 originBlockId 的块原样回放 rawSlice"| SER["Deterministic Markdown Serializer"]
    SER --> MD
    MD <-->|"唯一编辑源 (Split/Source 视图)"| CM6["CodeMirror 6 (源码视图)"]
    CM6 -->|"150ms 防抖增量解析 + data-source-line"| SPLIT["Split 右栏只读预览 (Checkbox/高度回写单事务)"]
```

### 3.2 Tiptap / ProseMirror 自定义节点扩展规范

所有自定义扩展均位于 `web/src/features/editor/extensions/`，严格绑定标准 Markdown 或可优雅降级的纯文本语法，绝不向正文注入专有二进制或闭源块 ID：

| 扩展类名 | 权威 Markdown 语法 | ProseMirror Node 属性（`attrs`） | `Edit` 视图渲染与交互行为 | 无损往返序列化规则 |
| :--- | :--- | :--- | :--- | :--- |
| **`WikiLinkNode`** | `[[ULID]]`<br>`[[ULID\|Alias]]`<br>`[[ULID#heading-slug\|Alias]]` | `{ targetId: Ulid, alias: string \| null, headingAnchor: string \| null, rawToken: string }` | 行内原子节点（`inline: true, atom: true`）。动态订阅 `NormalizedTreeIndex` 渲染目标最新标题（有 `alias` 时优先显示 `alias`）；悬停 `350ms` 展示预览气泡；按 `PRD-01 §4.3` 渲染 `active / trashed / purged / self` 四态，**绝不静默改写断链原文**。 | 始终持久化不可变 `ULID`；未修改节点直接输出 `rawToken`；新建/修改后按 `[[ULID]]` 或 `[[ULID#anchor\|alias]]` 输出。 |
| **`CalloutNode`** | GFM Alert：`> [!NOTE\|TIP\|IMPORTANT\|WARNING\|CAUTION] 可选标题` | `{ variant: 'note' \| 'tip' \| 'important' \| 'warning' \| 'caution', title: string \| null, originBlockId: string \| null }` | 块级容器（`content: 'block+'`），左侧 `3px` 语义色边框 + 对应 Lucide 图标，内部原生支持段落、列表与代码块。 | 首行输出 `> [!VARIANT]`（有标题时附空格与标题），子节点每行前补 `> `；外部 GFM 渲染器 100% 兼容。 |
| **`MermaidBlock`** | ```` ```mermaid ```` 围栏块 | `{ code: string, fenceChar: '`' \| '~', infoMeta: string, viewMode: 'preview' \| 'code' \| 'split', originBlockId: string \| null }` | NodeView 懒加载 `mermaid`（按当前 `light`/`dark` 主题配置语义色渲染 SVG）；支持点击切换预览/源码/分屏；语法错误时原地保留源码并展示行级错误提示，不崩溃。 | 保留原始围栏字符（`` ` `` 或 `~`）与 `infoMeta`，原样输出 `code` 文本。 |
| **`KaTeXInline` / `KaTeXBlock`** | 行内 `$E=mc^2$` / 块级 `$$...$$` | `{ latex: string, displayMode: boolean, originBlockId?: string \| null }` | 懒加载 `katex` 与样式；点击行内公式弹出轻量化定位气泡编辑，块级公式上下分栏实时预览；严格遵守转义 `\$` 不误识别为公式。 | 严格保留 `latex` 内部原始空格与换行；行内以 `$...$`、块级以 `$$\n...\n$$` 输出。 |
| **`HtmlArtifactEmbedCard`** | `![[ULID]]` 或 `![[ULID\|display=card,height=480]]` | `{ targetId: Ulid, display: 'card', height: number, extraParams: Record<string, string>, rawToken: string, originBlockId: string \| null }` | 块级 NodeView：`32px` 标题栏（动态同步产物标题 + 文件数徽标 + 打开伴随标签 / 全屏 / 检视源码 / 重载 4 按钮）+ 沙箱 `<iframe>` + 底边用户手动拖拽调高柄（`180px–1600px`）。通过 `IntersectionObserver` 懒加载并受同屏最多 `5` 个活跃沙箱限制；跨空间/不存在目标渲染封闭占位，零元数据泄露。 | **仅用户手动拖拽松手**时通过单条可撤销事务更新 `height`（`180–1600`），**原样保留所有未识别的 `extraParams`**；产物内部 `postMessage` 自报高度绝不修改 Markdown 正文、绝不置脏；未编辑时输出 `rawToken`。 |
| **`RawHtmlPassThroughNode`** | 任意行内或块级原始 HTML（如 `<details>`、`<kbd>`、`<table>`） | `{ rawHtml: string, isBlock: boolean, originBlockId?: string \| null }` | 预览时经严格白名单 `DOMPurify` 清洗（剥离 `<script>`、`<iframe>`、`on*` 事件、`javascript:` 协议）后安全展示；双击或点击「HTML」徽标展开源码原地编辑框。 | **清洗仅限于 DOM 渲染层**，持久化严格输出原始 `rawHtml`，严禁静默剥离标签或改写属性顺序。 |
| **`FrontmatterHeader`** | 文档首行 `---\n...\n---` YAML 区块 | `{ rawYaml: string, parsedEntries: Array<[string, unknown]>, collapsed: boolean, originBlockId: string \| null }` | 位于文档 H1 标题下方，**默认折叠**为极简元数据条（无 Frontmatter 的纯文档完全不渲染，占 `0px`）；展开支持键值查看或跳转源码编辑。 | 编辑正文时字节级原样透传 `rawYaml`（保留所有未知键、注释、缩进与空行）；**严禁自动写入 `NodeLifecycle` 或内部系统字段**。 |
| **`ChildrenDirectiveNode` & `PreservedDefinitionBlock`** | `<!-- budde:children ... -->`、引用式链接 `[id]: url`、脚注 `[^1]: ...` | `{ rawText: string, directiveAttrs?: Record<string, string>, originBlockId: string \| null }` | 指令块在工作区内实时渲染直接/两层子文档列表（上限 `limit <= 200`）；引用式链接与脚注定义作为受保护定义段保留在原位。 | 未显式修改时 100% 输出 `rawText`，严禁自动内联展开或重排定义段位置。 |
| **`RawSourceFallbackBlock`** | 语法预检捕获的未闭合围栏 / 未闭合 Frontmatter / 断裂表格 | `{ rawSlice: string, errorLine: number, reason: string, originBlockId: string \| null }` | 在 `Edit` 模式以只读高亮保护卡片呈现，附「切回 Source 定位第 L 行」按钮，防止后续正常段落被解析器吞并。 | **零修改原样输出 `rawSlice`**，且进入兜底态不置脏、不触发自动保存。 |

### 3.3 基于唯一不可复制 `originBlockId` 的无损脏块序列化器（Dirty-Block Serialization）

传统富文本编辑器在「Markdown → AST → ProseMirror → 全文重新序列化」过程中会破坏未修改段落的列表符号、表格对齐空格与注释位置；而简单的“按顶级块下标追踪脏区”又会在增删块、回车分裂（`splitBlock` 克隆节点 `attrs`）以及删除相邻中间块时引发索引漂移与语法畸变。Budde Workspace 采用**事务步映射 + 唯一不可复制 `originBlockId` + 块间安全分隔校验**从根因彻底解决：

1. **入库换行符边界**：仅在导入或保存落库边界统一规范化为 `LF`（`\n`）；对已入库的 `LF` 文档，任意次无编辑 `Edit ↔ Split ↔ Source` 切换直接复用内存权威字符串，保证 `SHA-256` 100% 一致且 `isDirty === false`。
2. **解析期绑定不可变源块表（`OriginBlockSpanMap`）**：
   - Parser 为每个顶级 AST 块分配唯一 `originBlockId`（仅驻留内存编辑会话，绝不写入持久化 Markdown），在会话只读映射表 `spanMap: Map<string, { rawSlice: string; canonicalNodeHash: string; leadingGap: string }>` 中记录原始源码切片、初始 ProseMirror 节点结构哈希与前导原始空白分隔符，并将 `originBlockId` 挂载到对应顶级 ProseMirror 节点的 `attrs` 上。
3. **编辑期 `OriginBlockIdHygienePlugin`（根治块分裂、粘贴复制与索引漂移）**：
   - 注册 ProseMirror `appendTransaction` 钩子：
     - **受改步定位**：通过 `tr.steps` 与 `tr.mapping` 计算所有被修改、合并、跨容器拖拽涉及的顶级节点位置，将对应顶级节点的 `originBlockId` 置为 `null`（标记为新建/脏块）；
     - **分裂与复制去重**：单次 `O(TopBlocks)` 线性扫描顶级块列表，维护 `seenIds: Set<string>`；当 ProseMirror 原生 `splitBlock`（回车拆分段落/列表）或复制粘贴导致多个顶级块出现相同 `originBlockId` 时，将全部重复命中项的 `originBlockId` 统一清空为 `null`（同时标记为脏块），彻底消除两块共享同一 `rawSlice` 导致的覆盖或丢段；
     - **天然兼容 Undo / Redo**：由于 `originBlockId` 属于可逆事务步更新的节点属性，且序列化阶段同时比对 `canonicalNodeHash`，当用户按 `⌘Z` 撤销回原始未修改状态时，对应块自动恢复其原始 `originBlockId` 与 `rawSlice`，无需额外维护独立脏区回滚栈。
4. **块间安全边界校验器（`boundaryGuard.ts`）**：
   - 序列化器逐块输出：若块具备非空 `originBlockId` 且当前结构哈希等于 `spanMap.get(id).canonicalNodeHash`，直接原样回放 `rawSlice`；否则调用规范 GFM 序列化器输出该块；
   - **拼接边界防语法畸变**：当相邻两块 `(prev, curr)` 至少一方被修改，或原本夹在两者之间的块被删除/重排（即原邻接关系被破坏）时，`boundaryGuard` 显式校验衔接边界：
     - 若 `prev` 为普通段落且 `curr` 以 Setext 标题下划线模式开头（如水平分隔线 `---` 或 `===`），强制补齐双换行空行分隔（`\n\n`），杜绝「段落 + `---`」被下一次解析静默畸变为二级 Setext 标题（`<h2>`）；
     - 若相邻两个独立列表或引用块原本分离且拼接后可能合并，强制补齐规范空行分隔或 HTML 注释隔离；
     - 其余保持原邻接关系的未修改块之间 100% 保留原始 `leadingGap`（单空行或多空行原样不变）。
5. **`Source / Split → Edit` 语法完整性预检（`syntaxPreflight.ts`）**：
   - 切入 `Edit` 前在 `< 10ms` 内扫描三类异常：未闭合 YAML Frontmatter、未闭合围栏代码块/块级公式、列数严重断裂表格；
   - 命中异常时，仅将受损区段切片包裹为 `RawSourceFallbackBlock`，其余正常内容仍以富文本渲染，同时在 `38px` 顶栏下显示非阻断提示条与「定位第 L 行」按钮。

### 3.4 `Split` 模式双向同步、大文档工程可行优化与统一跨视图 Undo/Redo

1. **CodeMirror 6 配置与大文档安全渲染策略**：
   - 主题扩展（`buddeCmTheme`）全部颜色严格引用 `var(--bg-subtle)`、`var(--text-1..4)`、`var(--accent)` 等语义令牌，自动随浅/深主题切换，零重挂载。
   - 启用 `@codemirror/lang-markdown`（带 GFM 表格/任务/删除线与动态懒加载的代码块语言高亮）、`@codemirror/search`（正则查找替换）与行号槽。
   - **双阈值自动保护（对齐 `PRD-02 §3.1`）与可编辑区域合规优化**：
     - 打开文档前检测字节体积 `> 200 KiB` **或**顶级块数量 `> 2,500` 时，自动默认以 `Source` 模式（CodeMirror 6 原生视口虚拟化）打开并弹出非阻断提示（`<= 500ms` 首屏可交互）；
     - 若用户手动强制切入 `Edit` / `Split`，**严禁**在 ProseMirror `contenteditable` 容器中做 DOM 移除式虚拟化（会破坏浏览器原生跨屏选区、`⌘A`、页面查找、IME 与 ProseMirror `posAtCoords` / `domAtPos` 映射），而是采用浏览器原生可行方案：对非焦点顶级块施加 CSS `content-visibility: auto; contain-intrinsic-size: auto 48px;` 跳过视口外布局与绘制（完整保留 DOM 树与选区语义），并配合 `IntersectionObserver` 懒渲染重型 NodeView（Mermaid / KaTeX / HTML 产物卡片）。
2. **`Split` 视图单权威模型、滚动所有权切换与双向同步（对齐 `DESIGN-03 §3.2`）**：
   - **单一滚动宿主切换契约（根除嵌套双滚动条）**：
     - 在 `@container stage (inline-size >= 820px)` 下进入 `Split` 模式时，`.workspace-main.is-split-host` 切换为 `overflow: hidden; display: flex; flex-direction: column;`，将纵向滚动所有权下放至同级双列容器 `.split-pane-src`（CodeMirror 6）与 `.split-pane-preview`（两者均设置 `overflow-y: auto; overscroll-behavior: contain; scrollbar-gutter: stable`），确保任意像素点纵向滚动层数严格等于 `1`；
     - 在 `@container stage (inline-size < 820px)`（窄容器或移动端）下，`.split-editor` 退化为单列上下堆叠，内部双列取消 `overflow-y: auto` 改为 `overflow-y: visible`，纵向滚动所有权归还 `.workspace-main`。
   - **单权威编辑流**：左栏 CodeMirror 6 持有唯一可编辑文档状态；源码变更经 `150ms` 防抖（大文档放宽至 `250ms`）增量更新右栏预览 DOM。点击右栏任务勾选框或拖拽内联 HTML 卡片高度时，不直接修改预览 DOM，而是向左栏 CM6 派发**单条显式原子文本替换事务**，彻底消除双向循环同步与双步撤销。
   - **基于源码行号的精确双向滚动同步**：右栏每个渲染块挂载 `data-source-line-start` 与 `data-source-line-end` 属性；滚动时采用**块起止行号分段线性插值**计算对侧目标 `scrollTop`，并设置 `120ms` `scrollSourceLock` 互斥锁防止双栏互驱抖动；右栏双击任意文本块即刻将左栏 CM6 光标跳转至对应行号并触发 `DESIGN-04 §5.7` 单次色度收敛高亮。
3. **跨视图统一 Undo / Redo 历史栈（`unifiedHistoryManager.ts`）**：
   - 单标签会话上限 `200` 步或 `20 MiB`（FIFO 淘汰）；
   - 同视图内原生复用 ProseMirror History / CodeMirror 6 History（`500ms` 连续打字合并）；
   - 切换视图（如 `Edit → Source`）前若存在未封口变更，向统一栈压入一帧 `ModeBoundaryCheckpoint { markdown, blockIndex, charOffset }`；在新视图按 `⌘Z` 且本地栈耗尽时，无缝弹出上一边界帧恢复内容并保留在当前视图；远端加载最新或历史回滚同样作为独立帧入栈，支持误点后立即 `⌘Z` 撤回。

### 3.5 自动保存、IME 组合态冲突闭环与 `HTTP 409` 解决流

```mermaid
stateDiagram-v2
    [*] --> Clean : "加载文档 (revision = R)"
    Clean --> Composing : "compositionstart (IME 选词中)"
    Composing --> Clean : "compositionend (无变更; 若有 pendingRemoteRev 则静默热重载)"
    Composing --> Dirty : "compositionend (有变更且无 pendingRemoteRev)"
    Composing --> Conflict : "compositionend (有变更且 pendingRemoteRev > R; 保留上屏文本并固化草稿)"
    Clean --> Dirty : "用户输入 / 格式修改"
    Dirty --> Saving : "停止输入 1500ms / 连续输入满 15s / 切标签 / ⌘S"
    Saving --> Clean : "200 OK (revision = R+1, 清除本地草稿)"
    Saving --> OfflineQueued : "网络断连 / 5xx (按策略写入 IndexedDB)"
    OfflineQueued --> Saving : "online 事件触发自动续传 (带 expected_revision)"
    Saving --> Conflict : "409 ERR_REVISION_CONFLICT"
    Dirty --> Conflict : "SSE 收到远端新修订 (revision > R)"
    Conflict --> Saving : "View Diff 合并 / Keep Local (expected_revision = latest)"
    Conflict --> Clean : "Load Latest (可选先另存本地为子文档副本)"
```

1. **输入法组合态（Input Method Editor Composition, IME Composition）冲突闭合规则**：
   - 在 `Composing` 期间（`isComposing === true`）若收到远端 `node.revision_committed`（`revision_number > localBaseRevision`），绝不触碰编辑器 DOM，仅记录 `pendingRemoteRevision = revision_number`；
   - 当 `compositionend` 触发时立即执行二选一闭环：
     - 若文档正文未发生实际变化（例如用户取消选词，`Composing → Clean`）：消费 `pendingRemoteRevision` 执行静默热重载；
     - 若用户选词上屏导致正文变更（`Composing → Dirty`）：检测到 `pendingRemoteRevision !== null && pendingRemoteRevision > localBaseRevision` 时，**立即清空挂起重载并直接转入 `Conflict` 态**（保留用户刚上屏的完整 CJK 文本、暂停自动保存、固化草稿至 IndexedDB、弹出 `ConflictBanner`），彻底消除“覆盖刚上屏文本”或“滞留过期基线继续编辑”两类竞态。
2. **自动保存与检查点节奏（对齐 `PRD-02 §4.4`）**：
   - 普通编辑：`1500ms` 防抖（Debounce）+ `15s` 最大等待（Max-Wait）调用 `PUT /api/v1/nodes/{id}`（`checkpoint_kind: "autosave"`，携带 `expected_revision`、`X-Budde-CSRF` 与 `X-Budde-Client-Id`）。
   - 显式检查点：`⌘S` / `Ctrl+S` 立即取消防抖定时器并提交 `checkpoint_kind: "manual"`（支持轻气泡补充可选 `change_summary`）。
   - 离页/切标签兜底：监听 `visibilitychange === 'hidden'` 与标签切换事件触发立即保存（`flushNow`）。
3. **`HTTP 409 ERR_REVISION_CONFLICT` 冲突解决 UI**：
   - 收到 `409` 或脏态/上屏转脏命中远端新修订 SSE 时：立即暂停自动保存定时器，将 `{ nodeId, baseRevision, localContent, latestRevision, latestContent }` 持久化至 `IndexedDB` 冲突区，并在 `38px` 工具栏正下方挂载非模态 `ConflictBanner`（不阻塞切换其他标签）：
     - **查看差异并合并（View Diff）**：打开 `ConflictMergeDialog`（复用第 4.4 节 Worker 行级 Diff 模块），左栏展示远端最新修订 `#M`（只读）、右栏展示可编辑合并区，支持逐变更块点击「采纳远端」或「保留本地」，完成后携带 `expected_revision = #M` 与 `checkpoint_kind = "conflict_resolution"` 提交生成 `#M+1`；
     - **保留本地（Keep Local）**：明确提示远端 `#M` 仍永久保留于不可变历史，携带 `expected_revision = #M` 提交本地正文生成 `#M+1`；
     - **加载最新（Load Latest）**：提供勾选框「先将本地冲突草稿另存为当前文档的子文档副本」，确认后重载 `#M` 并清空冲突状态。

### 3.6 剪贴板粘贴与拖拽上传处理链路（Media & Artifact Drop Flow）

```mermaid
sequenceDiagram
    participant User as "用户 (粘贴 / 拖拽文件)"
    participant Handler as "PasteDropHandler"
    participant Worker as "SHA-256 Web Worker"
    participant API as "Workspace Media API"
    participant Editor as "Tiptap / CM6"

    User->>Handler: "Paste / Drop File(s)"
    alt "文件为 .html 或含 .html 的 .zip"
        Handler-->>User: "弹出确认气泡: 新建为子 HTML 产物并嵌入卡片 / 仅作为普通附件"
    else "位图图片或普通附件"
        Handler->>Editor: "在光标处插入带进度条与取消按钮的临时占位节点"
        alt "未开启 strip_exif 或非位图附件"
            Handler->>Worker: "流式计算完整 SHA-256 (不阻塞主线程)"
            Worker-->>Handler: "hex sha256"
            Handler->>API: "POST /api/v1/spaces/{space_id}/media/preflight"
            alt "exists == true (未命中 deleting 且已复活)"
                API-->>Handler: "返回 asset_ref (秒传完成)"
            else "exists == false"
                Handler->>API: "POST /api/v1/spaces/{space_id}/media (multipart + AbortSignal)"
                API-->>Handler: "201 Created { asset_ref }"
            end
        else "开启 strip_exif 且为 JPEG/WebP/PNG/AVIF"
            Handler->>API: "跳过 Preflight 直接流式上传 POST /media?strip_exif=true"
            API-->>Handler: "服务端剥离 EXIF 后计算权威哈希并去重返回 asset_ref"
        end
        Handler->>Editor: "单事务将占位节点替换为标准相对资产引用"
    end
```

- **资产逻辑路径双格式兼容解析（`assetPathResolver.ts`）**：
  - 写入新上传媒体时统一按 `PRD-02 §5.1` 规范输出 `assets/{prefix_2}/{sha256}.{ext}`，渲染器映射至 `GET /api/v1/spaces/{space_id}/media/by-hash/{sha256}`；
  - 渲染解析同时兼容 `PRD-06 §3.2.3` 便携工作区包或历史镜像回导前的 `assets/{sha256_16}-{safe_filename}.{ext}` 相对路径（经 `by-ref` / 哈希前缀查表解析），避免跨模块口径切换或离线回导出现断图。
- **两阶段多入口 ZIP 产物处理**：拖拽或 `/new-artifact` 上传多文件 `.zip` 时，若服务端返回 `422 ERR_ARTIFACT_AMBIGUOUS_ENTRY`（携带 `staging_upload_id` 与 `candidate_entries[]`），前端打开 `AmbiguousEntryDialog` 让用户选择入口文件后仅提交轻量 JSON `{ staging_upload_id, entry_path, title, parent_id }`，**无需重传压缩包**。
- **富文本外链图片防护**：粘贴外部网页富文本时默认保留原外链、**绝不静默自动拉取**；仅在弹出轻提示经用户点击「本地化图片」后调用服务端受服务端请求伪造（Server-Side Request Forgery, SSRF）保护的拉取接口。

---

## 4. 沙箱化交互式 HTML 产物渲染与行级 Diff 审阅架构

### 4.1 交互式 HTML 产物双轨源隔离渲染（`features/artifacts/`）

前端严格将所有 `node_kind = html_artifact` 节点视为**不可信代码**，在渲染层强制执行与 `PRD-02 §6.3`、`DESIGN-01 §4.4` 及 `DESIGN-05 §4.4 & §6.2` 完全对齐的多拓扑纵深隔离契约：

1. **会话签发与三种合规隔离轨道**：
   - 挂载产物前调用 `POST /api/v1/nodes/{id}/artifact-session`（可附 `revision` 参数用于历史 Diff 对比预览），获取：
     ```ts
     export type ArtifactIsolationTrack =
       | 'ephemeral_subdomain'      // 轨道 A（泛域名临时子域，Profile B/C 推荐）
       | 'dedicated_sandbox_origin' // 轨道 A 并列独立无 Cookie 沙箱源（Profile B/C 固定并列域或 Profile A 独立端口，经后端启动期父子域隔离校验）
       | 'opaque_fallback';         // 轨道 B（无独立沙箱源的 Profile A 单端口降级不透明源）

     export interface ArtifactSessionResponse {
       node_id: Ulid;
       revision_number: number;
       bundle_kind: 'single_file' | 'multi_file';
       isolation_track: ArtifactIsolationTrack;
       sandbox_origin: string | 'null';
       entry_url: string | null;
       /** 仅在无独立 URL 路径的单文件离线 srcDoc 预览模式由服务端返回，已由后端注入受控 CSP/Referrer meta，前端严禁做脚本清洗 */
       csp_wrapped_single_html?: string;
       sandbox_attr: string;
       csp_profile: CspProfile;
       expires_at: string;
     }
     ```
2. **轨道 B（单端口降级）的 CSP 闭合契约**：
   - 轨道 B 优先通过 `<iframe src={session.entry_url} sandbox="allow-scripts allow-downloads">` 加载服务端受管端点（携带完整 HTTP `Content-Security-Policy: default-src 'none'; ...; connect-src 'none'; form-action 'none';`、`Referrer-Policy: no-referrer` 与 `Cache-Control: no-store` 响应头，且强制不授予 `allow-same-origin`，使帧天然落入不透明 `null` 源）；
   - 仅当服务端明确返回 `entry_url === null` 且提供 `csp_wrapped_single_html` 时才使用 `<iframe srcDoc={session.csp_wrapped_single_html}>`：该字段由服务端在 HTML `<head>` 最首部强制注入与 `strict_offline` 等价的 `<meta http-equiv="Content-Security-Policy" content="...">`（含 `connect-src 'none'`）与 `<meta name="referrer" content="no-referrer">`；**前端严禁对 `csp_wrapped_single_html` 运行 `DOMPurify` 或任何剥离 `<script>` 的 HTML 清洗**，确保合法交互脚本正常运行且网络外联 100% 受阻。
3. **客户端不可违背安全断言（`sandboxOriginGuard.ts`）**：
   - 与 `DESIGN-01 §4.4` / `DESIGN-05 §4.4` / `PRD-02 SEC-02` 收敛统一：**允许**在 `ephemeral_subdomain` 或经后端启动期父子域自检通过的 `dedicated_sandbox_origin` 上运行 `multi_file` 包时放行 `allow-same-origin`（使相对 `fetch('./data.json')`、ES Modules 与 `.wasm` 正常工作）；
   - **绝对红线**：只要满足以下任一条件，客户端强制剥离 `allow-same-origin`：① `sandboxOrigin === window.location.origin`（同源）；② `sandboxHost` 与 `window.location.hostname` 互为父子域关系（防 Cookie Tossing）；③ `isolation_track === 'opaque_fallback'`；④ `bundle_kind === 'single_file'`；⑤ 当前运行于只读公开分享网关（`isPublicShareGateway === true`）；
   - **最小权限白名单**：始终从白名单过滤 `sandbox` 令牌，仅允许 `allow-scripts`、`allow-downloads` 以及上述严格受控条件下的 `allow-same-origin`；**一律禁用** `allow-forms`（与内容安全策略（Content-Security-Policy, CSP）`form-action 'none'` 保持一致，对齐 `PRD-02 SEC-02`）、`allow-top-navigation`、`allow-top-navigation-by-user-activation`、`allow-popups`、`allow-popups-to-escape-sandbox`、`allow-modals`、`allow-pointer-lock`。

```ts
// web/src/features/artifacts/bridge/sandboxOriginGuard.ts
function isParentOrChildDomain(hostA: string, hostB: string): boolean {
  const a = hostA.toLowerCase().replace(/\.$/, '');
  const b = hostB.toLowerCase().replace(/\.$/, '');
  return a === b || a.endsWith(`.${b}`) || b.endsWith(`.${a}`);
}

export function validateSandboxAttributes(
  session: ArtifactSessionResponse,
  isPublicShareGateway: boolean
): { sandboxAttr: string; expectedMessageOrigin: string | 'null'; useSrcDoc: boolean } {
  const useSrcDoc =
    session.isolation_track === 'opaque_fallback' &&
    !session.entry_url &&
    typeof session.csp_wrapped_single_html === 'string';

  let canAllowSameOrigin = false;
  let expectedMessageOrigin: string | 'null' = 'null';

  if (
    !useSrcDoc &&
    !isPublicShareGateway &&
    session.bundle_kind === 'multi_file' &&
    (session.isolation_track === 'ephemeral_subdomain' ||
      session.isolation_track === 'dedicated_sandbox_origin') &&
    session.entry_url
  ) {
    const parsed = new URL(session.entry_url);
    const sameOrigin = parsed.origin === window.location.origin;
    const isLoopbackDiffPort =
      parsed.hostname === window.location.hostname &&
      (parsed.hostname === '127.0.0.1' || parsed.hostname === 'localhost') &&
      parsed.port !== window.location.port;
    const parentChildOverlap =
      !isLoopbackDiffPort && isParentOrChildDomain(parsed.hostname, window.location.hostname);

    if (!sameOrigin && !parentChildOverlap) {
      canAllowSameOrigin = true;
      expectedMessageOrigin = parsed.origin;
    }
  }

  const requested = new Set(session.sandbox_attr.split(/\s+/).filter(Boolean));
  const allowedTokens = ['allow-scripts'];
  if (requested.has('allow-downloads')) allowedTokens.push('allow-downloads');
  if (canAllowSameOrigin && requested.has('allow-same-origin')) {
    allowedTokens.push('allow-same-origin');
  } else {
    expectedMessageOrigin = 'null';
  }

  return { sandboxAttr: allowedTokens.join(' '), expectedMessageOrigin, useSrcDoc };
}
```

4. **`<iframe>` 强制安全属性模板**：
   ```tsx
   <iframe
     ref={iframeRef}
     src={useSrcDoc ? undefined : session.entry_url ?? undefined}
     srcDoc={useSrcDoc ? session.csp_wrapped_single_html : undefined}
     title={`HTML 产物预览：${node.title}`}
     sandbox={sandboxAttr}
     referrerPolicy="no-referrer"
     allow="camera 'none'; microphone 'none'; geolocation 'none'; payment 'none'; usb 'none'; clipboard-read 'none'; clipboard-write 'none'"
     loading="lazy"
     onLoad={() => postThemeSyncToArtifact(iframeRef.current, expectedMessageOrigin, activeTheme)}
     className="block w-full border-0 bg-canvas"
     style={{ height: `${runtimeHeight}px` }}
   />
   ```
5. **外部 HTTPS 媒体风险显式提示与并发上限保护**：
   - 当 `session.csp_profile === 'allow_https_static_media'` 时，产物标题栏常驻 `--warn-text` / `--warn-bg` 语义警示徽标「已放行外部 HTTPS 媒体（存在 URL 旁路外泄风险）」，点击可打开安全策略检视器。
   - `useConcurrentSandboxLimiter` 以全局计数器管理当前活跃渲染的嵌入卡片数量，默认上限为 **`5`** 个；超出阈值或未进入视口（`IntersectionObserver` `rootMargin: '200px'`）的卡片渲染轻量静态封面与「点击激活运行」按钮；提供「重载沙箱」按钮（通过递增 React `key` 彻底销毁并重建 `<iframe>` 进程释放内存，并在新帧 `onLoad` 时自动重新同步主题）。

### 4.2 安全 `postMessage` 高度、主题与全屏通信桥接

`features/artifacts/bridge/postMessageBridge.ts` 仅开放两条受控消息协议，并严格分离「用户手动持久化高度」与「产物运行期自适应高度」边界：

- **高度边界统一与零脏态隔离**：
  - **内联卡片（`context === 'inline_card'`）**：高度区间严格锁定 `[180, 1600]`（与 `PRD-02 §6.1` 对齐）；**仅当用户主动拖拽卡片底边调高柄松手时**，才通过单条可撤销事务将新 `height` 写回 Markdown 嵌入参数 `![[ULID|display=card,height=...]]`；
  - **独立全画布视图（`context === 'standalone'`）**：允许运行时响应高度上限放宽至 `[180, 4000]`；
  - **运行期 `postMessage` 零置脏红线**：产物脚本自主上报的 `budde:artifact:resize` 消息**仅更新当前会话 React 局部渲染高度 state**，**严禁改写 Markdown 正文、严禁将文档置为 `isDirty = true`、严禁触发自动保存**，确保只读打开含交互产物的文档严格满足 `PRD-02 AC-01` 零脏态不变量。

```ts
export const ARTIFACT_HEIGHT_MIN = 180;
export const ARTIFACT_INLINE_CARD_MAX = 1600;
export const ARTIFACT_STANDALONE_MAX = 4000;

export function attachArtifactMessageBridge(
  iframeRef: React.RefObject<HTMLIFrameElement | null>,
  expectedOrigin: string | 'null',
  context: 'inline_card' | 'standalone',
  onEphemeralResize: (clampedHeight: number) => void
): () => void {
  const maxHeight =
    context === 'inline_card' ? ARTIFACT_INLINE_CARD_MAX : ARTIFACT_STANDALONE_MAX;

  const onMessage = (event: MessageEvent) => {
    const iframeWin = iframeRef.current?.contentWindow;
    // 1. 强校验消息必须来自当前受管 iframe 实例
    if (!iframeWin || event.source !== iframeWin) return;
    // 2. 强校验 Origin（独立源匹配精确 Origin；不透明源仅接受 'null'）
    if (event.origin !== expectedOrigin) return;
    // 3. 严格运行时 Schema 校验，忽略任何未知消息类型
    const data = event.data as unknown;
    if (
      typeof data === 'object' &&
      data !== null &&
      (data as { type?: unknown }).type === 'budde:artifact:resize' &&
      typeof (data as { height?: unknown }).height === 'number' &&
      Number.isFinite((data as { height: number }).height)
    ) {
      const clamped = Math.min(
        maxHeight,
        Math.max(ARTIFACT_HEIGHT_MIN, Math.round((data as { height: number }).height))
      );
      onEphemeralResize(clamped);
    }
  };

  window.addEventListener('message', onMessage);
  return () => window.removeEventListener('message', onMessage);
}

export function postThemeSyncToArtifact(
  iframe: HTMLIFrameElement | null,
  targetOrigin: string | 'null',
  theme: 'light' | 'dark'
): void {
  if (!iframe?.contentWindow) return;
  const resolvedTarget = targetOrigin === 'null' ? '*' : targetOrigin;
  iframe.contentWindow.postMessage({ type: 'budde:theme:sync', theme }, resolvedTarget);
}
```

- **首次挂载与重载同步主题**：除监听全局浅/深外观切换外，`ArtifactSandboxFrame` 在每次 `<iframe>` 触发 `onLoad`（含首次加载与点击「重载沙箱」重建后）均立即补发一次 `postThemeSyncToArtifact`。
- **全屏交互覆盖层（`ArtifactFullscreenOverlay`）**：基于 Top Layer `<dialog>`（接入 `EscapeStack` L3）展开，右上角常驻半透明可收起悬浮条（标题、重载、退出全屏）；按 `Esc` 立即关闭并将焦点精确归还触发按钮，外层文档滚动条偏移保持 `0px`。
- **多文件包只读文件浏览器（M1 基线）**：点击工具栏 `Source` 或右侧导轨文件图标展开右侧检视面板（默认 `288px`，可调 `260px–420px`），拉取 `GET /api/v1/nodes/{id}/artifact/files?revision={rev}` 渲染折叠目录树并标出 `entry_path` 入口徽标；点击文本文件在主画布只读 CodeMirror 6 高亮查看（单文件 `> 512 KiB` 显示截断提示与整包 `.zip` 下载入口）。

### 4.3 行内 Agent 批注锚点解析与 Agent Inbox 协同视图

1. **三阶确定性评论锚点解析（`commentAnchorResolver.ts`）**：
   对齐 `PRD-04 §4.2.4` 与 `§4.5`，针对 `anchor_type: 'heading_section' | 'artifact_file'` 执行确定性解析：
   - **一阶精确命中**：在当前文档 AST 大纲中精确匹配 `heading_path` 与 `occurrence`（HTML 产物精确匹配 `relative_path`）；
   - **二阶启发式回退**：若标题顺序微调导致 `occurrence` 偏移，按末级标题文本 + 最接近 `line_hint` 匹配，命中时渲染柔和提示「锚点位置已随版本微调」；
   - **三阶确定性脱离归档**：若目标标题或包文件已在后续修订中被删除，**绝不静默丢弃**，将该未解决线程统一归类至右侧检视面板顶部的「已脱离段落的评论（Detached Comments）」折叠桶中，供所有者审阅与解决。
2. **安静按需评论与上下文复制**：智能体直写/提案的 `summary` 仅展示于右侧审阅卡片中，不自动制造评论红点；所有者在正文或 Diff 行点击「添加批注」才创建线程，并在线程底部提供一键「复制审阅反馈上下文（含 `node_id`、`revision`、`heading_path` 与评论正文）」。
3. **全局 Agent Inbox 置顶与连续修订防交错折叠不变量**：
   - 左侧 `42px` 导轨 Inbox 角标汇总跨空间未读 `AgentActivity` + `pending` `AgentProposal` + `pending` `PendingEgressApproval`；
   - 收件箱视图严格将待审批外发卡与待合入提案卡置顶；对 `15 分钟` 窗口内同令牌同节点连续直写记录，前端展示折叠卡片前校验服务端返回的连续修订标记（中间一旦存在 `owner` 或其他令牌插入修订，强制断开折叠组，杜绝误回滚覆盖人类编辑）。

### 4.4 高性能行级 Diff 查看器（Web Worker + 虚拟滚动）

行级 Diff 查看器复用于三处高频场景：**Agent Inbox 修订审阅（`?diff=v` / `?base=a&diff=b`）**、**待审提案对比（`?proposal=id`）**与 **`HTTP 409` 乐观并发控制（Optimistic Concurrency Control, OCC）冲突合并**。

```mermaid
flowchart LR
    INPUT["基准文本 baseText + 目标文本 targetText"] --> WORKER["diff.worker.ts (Myers 行级 Diff + 变更行内词级 Diff)"]
    WORKER --> HUNK["Hunk 聚合器 (保留上下 3 行上下文, 折叠长未变区)"]
    HUNK --> VLIST["@tanstack/react-virtual 虚拟行列表"]
    VLIST --> UNIFIED["统一行级视图 (Unified Diff)"]
    VLIST --> SPLITD["双栏对比视图 (Split Diff, 容器宽 >= 1024px)"]
```

- **主线程零阻塞**：Diff 计算封装在 `features/inbox/diff/diff.worker.ts` 中，使用 Myers 线性空间行级算法计算增删块（Hunk），仅对成对修改行执行 `diff-match-patch` 细粒度字符/词级高亮；单篇 `10,000` 行文档计算耗时控制在 `< 80ms` 且主线程 INP 为 `0ms` 阻塞。
- **交互能力**：
  - 默认折叠未变更上下文（保留变更块上下各 `3` 行，点击展开区间）；
  - 支持「忽略纯空白变化」开关与 `Alt+]` / `Alt+[` 在变更 Hunk 间快捷跳转，定位后触发 `DESIGN-04 §5.7` 单次 `1200ms` 色度收敛高亮（严禁无限闪烁）；
  - HTML 产物节点 Diff 顶部渲染文件清单变化表（新增 / 修改 / 删除 / 未变），选中文本文件展示行级源码 Diff，并支持切换左右并排沙箱预览对比（`vN-1` vs `vN` 或 `当前` vs `提案`）；
  - 严格遵守无障碍非纯色传达：每行增删不仅使用 `--diff-add-bg` / `--diff-del-bg`，同时提供语义前缀符号（`+` / `-`）与屏幕阅读器 `aria-label`。

---

## 5. PWA 离线壳层、响应式适配、性能预算、无障碍规则与验证矩阵

### 5.1 PWA 离线壳层、深链接守卫与隐私安全清理

#### 5.1.1 服务工作线程（Service Worker, SW）缓存策略矩阵与防竞态隐私边界（Workbox）

| 资源路径模式 | 缓存策略 | 安全与失效约束（彻底消除跨线程隐私残留竞态） |
| :--- | :--- | :--- |
| **App Shell 静态产物**（`/assets/*.js`, `*.css`, `*.woff2`, `/index.html`） | `Precache` + `StaleWhileRevalidate`（内容哈希不可变文件名） | 检测到新版本 SW 时在 `26px` 底部状态栏展示非阻断提示「有新版本可用 · 点击刷新」，**绝不在用户打字期间强制刷新页面**。 |
| **工作区已认证媒体**（`/api/v1/spaces/{space_id}/media/*`） | `CacheFirst`（按空间独立分桶 `budde-media-{space_id}` + 总 LRU 上限 `200 MiB`） | **三道隐私防线（零跨线程依赖）**：<br>① **响应头门禁**：对开启 `strict_private` 禁缓存的空间，服务端媒体接口返回 `Cache-Control: no-store, private, max-age=0`；SW `cacheWillUpdate` 插件强制仅缓存 `status === 200` 且 `Cache-Control` 不含 `no-store` 的响应；<br>② **策略收紧主动清桶**：前端收到 `space.egress_policy_changed` 收紧某空间策略时，立即向 SW 发送 `PURGE_SPACE_CACHE(spaceId)` 清除历史 `budde-media-{spaceId}` 缓存桶；<br>③ **`authEpoch` 代际防在途回填**：SW 维护单调递增 `currentAuthEpoch`；每次媒体请求发出前捕获 `reqEpoch`，`cacheWillUpdate` 严格校验 `reqEpoch === currentAuthEpoch` 才允许写入，登出或 `401` 时立即递增 `currentAuthEpoch` 并清空全部媒体缓存桶，杜绝在途请求晚到回填敏感图片。 |
| **业务 JSON API 与实时流**（`/api/v1/*`, `/mcp`） | **`NetworkOnly`** | 绝不在 SW 层缓存可变业务 JSON；离线写作草稿统一由应用层 `IndexedDB` 受控管理。 |
| **公开分享与沙箱源路径**（`/s/*`, `/a/*`, `/internal-signed-assets/*`） | **严格绕过 SW（永不缓存）** | 100% 尊重后端 `Cache-Control: no-store, private, max-age=0`，确保公开分享撤回与策略关闭 `<= 1s` 返回 `HTTP 410 Gone` 零缓存残留。 |

#### 5.1.2 离线草稿安全边界与强制登出清除（对齐 `PRD-02 §4.4`）

- `IndexedDB` 数据库名 `budde-offline-drafts-v1`（`idb` 适配器仅在真正发生离线排队或 `409` 冲突时动态导入，不占首屏主包），按复合键 `[userId, spaceId, nodeId]` 存储 `{ baseRevision, contentBody, updatedAt, conflictLatestRevision? }`。
- **空间策略尊重**：当目标空间 `policy_preset === 'strict_private'` 且 `egress_policy.disable_offline_local_drafts === true` 时，断网草稿**仅驻留内存**，严禁写入 `IndexedDB`，底部状态栏提示「当前私密空间禁止离线落盘，请保持网络畅通后保存」；空间策略动态开启该项时立即清除该空间既有 IndexedDB 草稿。
- **零残留清理触发器**：在草稿同步成功、用户主动登出、收到 `HTTP 401 ERR_UNAUTHORIZED` 或切换账号时，按顺序执行：① 中止全局 `AbortController` 取消在途业务/媒体请求；② 向 SW 派发 `PURGE_ALL_AUTH_CACHES`（递增 `currentAuthEpoch` 并删除全部 `budde-media-*` 缓存）；③ 同步执行 `clearAllOfflineDrafts()` 清空 `IndexedDB` 与内存态敏感缓存，确保共享设备零数据遗留。

#### 5.1.3 四档响应式断点收敛布局（与 `DESIGN-03 §6.1` 无间隙闭合对齐）

| 断点档位 | 视口宽度 | 顶部与底部壳层 | 左侧目录树（`left-panel`） | 右侧检视面板（`right-panel`） | 画布与交互适配 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **Desktop Wide / Standard** | **`>= 1280px`** | `40px` 多标签栏 + 双 `42px` 导轨 + `26px` 状态栏 | 停靠（Docked），默认 `248px`（可调 `200–360px`） | 停靠（Docked），默认关闭，展开 `288px`（可调 `260–420px`） | `clampDockedPaneWidth` 保障主画布 `>= 420px`；桌面停靠面板外框 `0ms` 落位 + 内层合成显影（禁用 `width` 过渡） |
| **Compact Desktop** | **`1024px–1279px`** | 同桌面端 | 停靠（Docked），默认 `248px`（可折叠） | **固定覆层抽屉**：`right: 42px; top: 40px; bottom: 26px; width: 288px`，不推挤主画布 | `@container stage (inline-size < 960px)` 自动收拢 `38px` 顶栏低频格式按钮；空间卡与标准看板降为 `2` 列 |
| **Tablet** | **`769px–1023px`** | `40px` 多标签栏 + 双 `42px` 导轨 + `26px` 状态栏 | **覆层抽屉**：`left: 42px; width: 264px`，默认收起 | **覆层抽屉**：`right: 42px; width: 288px`，与左抽屉**互斥展开** | 主画布净宽恒定 `>= 685px`；`Split` `< 820px` 退化为上下堆叠且纵向滚动归还 `.workspace-main` |
| **Mobile PWA** | **`<= 768px`** | `44px` 移动顶栏 + **`52px + env(safe-area-inset-bottom)` 四标签底栏**（隐藏双 `42px` 导轨与 `26px` 状态栏） | **`272px` 全高侧滑抽屉**（`transform: translateX(-100%) -> 0` 纯合成器动画 + `inert` 背景锁） | **`300px` 全高侧滑抽屉**（与左抽屉互斥展开） | 四标签槽位为「开始 / 书库 / 动态 / 推进」（空间未开生命周期时隐藏「推进」或替换为检索）；所有核心触控靶面积 `>= 44×44px`；隐藏 `-40px` 块操作槽 |

#### 5.1.4 未登录深链接 Fragment 保留与开放重定向防线（对齐 `PRD-04 §3.2`）

```ts
// web/src/shared/utils/returnToGuard.ts
export function captureSafeReturnTo(): string {
  const candidate = `${window.location.pathname}${window.location.search}${window.location.hash}`;
  return sanitizeReturnTo(candidate);
}

export function sanitizeReturnTo(raw: string | null | undefined): string {
  if (!raw) return '/';
  // 严格拦截 //evil.com、/\evil.com、协议头与 ASCII 控制字符
  if (
    !raw.startsWith('/') ||
    raw.startsWith('//') ||
    raw.startsWith('/\\') ||
    /[\u0000-\u001f\u007f]/.test(raw)
  ) {
    return '/';
  }
  try {
    const resolved = new URL(raw, window.location.origin);
    if (resolved.origin !== window.location.origin) return '/';
    return `${resolved.pathname}${resolved.search}${resolved.hash}`;
  } catch {
    return '/';
  }
}
```

### 5.2 前端性能预算与按需拆包策略（Performance Budgets & Code Splitting）

#### 5.2.1 硬性性能预算指标

| 指标维度 | 预算红线（桌面基线 / 4x CPU 降速移动端） | 测量方法与 CI 门禁 |
| :--- | :--- | :--- |
| **最大内容绘制（Largest Contentful Paint, LCP）** | 桌面 `<= 1.5s` / 移动端 `<= 2.2s` | Lighthouse CI + Playwright 性能采集 |
| **下次绘制交互延迟（Interaction to Next Paint, INP）** | P75 `<= 100ms` / P95 `<= 200ms`（`T0` 高频导航 P95 `<= 50ms`） | 真实击键、树节点展开、标签切换与 Diff 滚动采集 |
| **累积布局偏移（Cumulative Layout Shift, CLS）** | `<= 0.05` | 固定几何尺寸（`40px / 38px / 42px / 26px`）与等高骨架预占位 |
| **首屏主入口 JS（Gzipped）** | `<= 180 KiB` | `web/scripts/check-bundle-budget.mjs` + CI 体积断言 |
| **首屏主入口 CSS（Gzipped）** | `<= 25 KiB` | Tailwind v4 按需裁剪 + CI 体积断言 |
| **5,000 节点递归树滚动帧率** | P95 帧耗时 `<= 16.7ms`（稳定 60fps） | Playwright + Chrome DevTools Performance Trace |
| **单分支懒加载展开延迟** | P95 `<= 50ms`（前端渲染） | Vitest 基准 + Playwright 计时 |
| **本地已打开标签/最近文档检索** | `< 16ms`（0 网络往返） | 单元测试性能断言 |
| **大文档（`250 KiB` 或 `3,000` 块）首屏可交互** | `<= 500ms`（自动降级 `Source`） | Playwright 大文档夹具用例 |

#### 5.2.2 Vite 精准代码拆分边界（严禁首屏打包重型或低频依赖）

为确保 `chunk-core` 留有充足安全裕量不击穿 `180 KiB` 红线，在 `vite.config.ts` 中强制将编辑内核、重型渲染器、低频 Radix 原语、离线草稿 `idb` 适配器与命令面板检索体隔离为独立异步分块（Dynamic `import()`）：

| 异步 Chunk 名称 | 包含依赖 | 懒加载触发时机 | 预算上限（Gzipped） |
| :--- | :--- | :--- | :---: |
| `chunk-core`（首屏极简壳） | React 19、Router、TanStack Query、Zustand、轻量 `AppShell`、受控图标子集、虚拟树核心与原生 `<dialog>` 封装 | 首次访问工作台 | `<= 180 KiB` |
| `chunk-overlays` | 低频 Radix 下拉/弹出原语、`CommandPalette` 模糊检索体、跨空间迁移/原子阶段迁移弹窗 | 首次点击菜单、按 `⌘K` 或触发弹窗时加载（空闲预取） | `<= 35 KiB` |
| `chunk-offline-idb` | `idb` 与 `offlineDraftDb.ts` 离线草稿/冲突持久化适配器 | 首次发生离线排队、`409` 冲突或登出清理时按需加载 | `<= 12 KiB` |
| `chunk-tiptap` | Tiptap、ProseMirror 核心与轻量化扩展、AST 桥接与 `OriginBlockId` 脏块序列化器 | 首次打开 Markdown 文档进入 `Edit` 模式 | `<= 140 KiB` |
| `chunk-codemirror` | CodeMirror 6 核心、Markdown 语言包、查找扩展 | 切入 `Split` / `Source` 模式、大文档自动降级或查看 HTML 源码 | `<= 110 KiB` |
| `chunk-cm-langs/*` | 各编程语言高亮扩展（Go / Rust / Python / SQL / JSON 等） | 仅当文档出现对应围栏代码块语言标识时按语言动态加载 | 按需单语言 `< 15 KiB` |
| `chunk-mermaid` | `mermaid` 图表渲染库 | 仅当文档包含 ```` ```mermaid ```` 块且进入视口时加载 | 独立按需分块 |
| `chunk-katex` | `katex` 排版库与字体 CSS | 仅当文档包含 `$...$` / `$$...$$` 公式节点时加载 | 独立按需分块 |
| `chunk-diff-worker` | `diff.worker.ts`（Myers + `diff-match-patch`） | 进入 Diff 审阅视图或触发 `409` 冲突合并弹窗时加载 | `<= 25 KiB` |
| `chunk-settings` | 同步仪表板、MCP 审计日志与 Portable Bundle 导入导出向导 | 进入「工作台设置」视图时加载 | `<= 60 KiB` |

### 5.3 无障碍（WCAG 2.1 AA）与动效合规规则清单

所有核心交互组件必须满足以下可自动化与人工核验的契约：

1. **语义角色、完整键盘导航与 `Esc` 6 层栈（WAI-ARIA Authoring Practices）**：
   - **递归文档树**：容器标注 `role="tree"`、`aria-label="空间文档目录"`；节点行标注 `role="treeitem"`、`aria-expanded`（有子节点时）、`aria-level`、`aria-selected`；采用移动焦点（Roving `tabindex`），支持 `↑/↓` 移动、`→` 展开或进入首个子节点、`←` 折叠或返回父节点、`Enter` 打开文档、`F2` 原地重命名。
   - **多文档标签栏**：`role="tablist"` 与 `role="tab"`（`aria-selected`），支持 `←/→`、`Home/End` 切换与 `Delete` 关闭当前焦点标签。
   - **命令面板（`⌘K`）与模态 `<dialog>`**：置于原生 `<dialog>` 模态顶层，严格确保无悬空 `aria-labelledby`（见第 1.4 节）；命令面板输入框标注 `role="combobox"`、`aria-expanded`、`aria-controls`、`aria-activedescendant`，统一受 `EscapeStack` 6 层栈管理（优先消解内层浮层或清空输入，再关闭弹窗并将焦点精确归还触发前元素）。
   - **对称停靠栏与可调面板**：停靠按钮标注 `aria-pressed` / `aria-controls` / `aria-expanded`；拖拽分隔手柄（`.pane-resizer`）标注 `role="separator"`、`aria-orientation="vertical"` 与 `aria-valuenow` 支持键盘步进；收起态面板施加 `inert` 属性防止 Tab 键误入。
2. **对比度与非纯色表达（对齐 `DESIGN.md §2.3`）**：
   - 正文与主要标签文字（`--text-1` / `--text-2` / `--text-3-aa` 置于 `--bg-canvas` / `--bg-panel`）对比度 `>= 4.5:1`；UI 图标、边框与唯一焦点轮廓（`2px solid var(--accent)`）对比度 `>= 3:1`；
   - 所有状态徽标（同步正常/异常、待复盘、空间锁定、Diff 增删行）严禁仅靠红绿色差表达，必须同时附带图标或文字符号前缀。
3. **减弱动态效果精准降级（严格对齐 `DESIGN-04 §4.2 & §6.1`）**：
   - **明令禁止**在全局样式表中使用 `* { animation-duration: 0.01ms !important; transition-duration: 0.01ms !important; }` 一刀切压缩规则（会破坏依赖 `getAnimations()` 的弹窗退场与深链接单次提示）；
   - 采用**双媒体查询按需分流**：所有空间位移、缩放与骨架扫光统一包裹在 `@media (prefers-reduced-motion: no-preference)` 中默认关闭；在 `@media (prefers-reduced-motion: reduce)` 下保留纯不透明度与颜色语义状态确认并将过渡时长收敛至 `--dur-reduced-fade: 100ms`；深链接/Diff 高亮收敛保留静态温和底色提示后以 `100ms` 淡回；
   - 桌面端左右停靠面板开关采用**外框 `0ms` 单帧落位 + 内层 `.panel-inner` 纯合成器显影**，严禁对 `width` / `inline-size` 添加过渡动画。

### 5.4 自动化验证与质量门禁矩阵（Automated Verification Matrix）

所有验证脚本纳入 CI 流水线（`.github/workflows/ci.yml`），任一门禁失败即阻断合并：

| 验证维度 | 工具与路径 | 核心覆盖用例与断言标准 | 触发时机 |
| :--- | :--- | :--- | :--- |
| **1. 静态类型与构建预算** | `tsc --noEmit` + `web/scripts/check-bundle-budget.mjs` | 零 TypeScript 严格模式错误；`chunk-core` Gzip `<= 180 KiB`、`chunk-overlays <= 35 KiB`、`chunk-offline-idb <= 12 KiB`；验证 `mermaid` / `katex` / `codemirror` / `idb` 未被打入首屏主包。 | 每次 PR / Push |
| **2. CSS 语义令牌与动效红线门禁** | `web/scripts/lint-design-tokens.mjs` + Stylelint | 扫描 `web/src/features/**`、`web/src/app/**`、`web/src/shared/ui/**` 全部 `.css` / `.tsx` 文件：检出任意硬编码 `#hex`、`rgb()`、`rgba()`、`hsl()`（除 `shared/tokens/` 外）、未注册 `var(--*)`、禁止的 `transition: all`、`width`/`height` 布局动画或全局 `0.01ms` 减弱动效覆写即返回非零退出码。 | 每次 PR / Push |
| **3. 单元测试（Unit）** | Vitest（`web/tests/unit/**`） | 覆盖 `compareSiblingNodes`（Base62 排序）、`flattenVisibleTree`（`5,000` 节点投影与 0-based `visualDepth <= 5` 封顶）、`clampDockedPaneWidth`（保主画布 `>= 420px`）、`dropZoneMath`（`25/50/25%` 与防环预检）、`ContiguousSeqWindow` + `applyRealtimeEventWithGuard`（PostgreSQL 并发乱序到达 `101 -> 100` 不丢事件、Leader 广播先于回声过滤、IME `Composing -> Dirty` 命中挂起修订转 `Conflict`）、`parseApiError`（嵌套解包与旧别名映射）、`sanitizeReturnTo`、`validateSandboxAttributes`（泛域名/独立无 Cookie 并列域放行多文件、同源/父子域/单文件/公开网关强制剥离 `allow-same-origin`、禁用 `allow-forms`）、`postMessageBridge`（`1600`/`4000` 上限与零置脏）、`commentAnchorResolver`（三阶解析与脱离桶）、`escapeStack`（6 层栈不穿透）。 | 每次 PR / Push |
| **4. Markdown 往返属性测试（Property-Based）** | Vitest + `fast-check`（`web/tests/property/markdownRoundTrip.spec.ts`） | 基于随机与复合夹具生成器（组合 YAML Frontmatter 未知键与注释、GFM 表格对齐、嵌套任务列表、引用式链接定义、水平分隔线 `---`、Mermaid、KaTeX 与转义 `\$`、Callout、`[[ULID\|Alias]]`、`![[ULID\|height=480,custom=1]]`、原始 `<details>` HTML）：<br>① **恒等不变量**：任意合法 `LF` 文档经 `Parse → Tiptap → DirtySerializer` 无编辑往返 `10` 次后输出与输入 `SHA-256` 100% 相等；<br>② **最小差异与块分裂不变量**：随机修改单一段落、回车执行 `splitBlock` 拆块、或删除段落与 `---` 之间的中间块后，验证唯一 `originBlockId` 零重复覆盖、不会误畸变为 Setext `<h2>`，其余未触及块与 Frontmatter 字节零变更；<br>③ **语法预检不变量**：随机注入未闭合围栏或未闭合 Frontmatter 切入 `Edit` 不吞并后续块且 `isDirty === false`。 | 每次 PR / Push |
| **5. 端到端集成与安全测试（E2E）** | Playwright（`web/tests/e2e/**`） | ① **工作台、认证与树**：登录 + TOTP MFA 挑战 + `X-Budde-CSRF` 写请求校验；创建 3 层跨类型嵌套树、拖拽重排与环路拦截、`5,000` 节点虚拟滚动流畅度、多标签预览/固化/关闭恢复、`Split` 单一滚动宿主验证；<br>② **三模编辑与并发**：`Edit ↔ Split ↔ Source` 零脏状态切换、跨视图 `⌘Z` 撤销、模拟并发乱序 SSE 与中文 IME 上屏冲突触发 `409` 横幅并通过 Diff 合并提交；<br>③ **HTML 产物沙箱与安全**：加载尝试读取 `parent.document.cookie`、外部 `fetch()`、`top.location` 的恶意 HTML 产物断言 100% 被拦截（含轨道 B `srcDoc` CSP 元标签生效验证）；验证 `Profile B/C` 独立并列沙箱域多文件相对 `fetch('./data.json')` 正常加载且同源/公开网关绝不同开 `allow-scripts + allow-same-origin`；验证 `budde:artifact:resize` 绝不置脏 Markdown 文档；<br>④ **策略、SW 缓存竞态与响应式**：验证 `strict_private` 切换即时清理 SW 媒体缓存桶、`401` 登出期间在途媒体响应被 `authEpoch` 拦截零回填、`1440px / 1180px / 900px / 390px` 四档断点无双滚动条与裁切。 | PR 合并前 / 主干 CI |
| **6. 无障碍自动化门禁** | Playwright + `@axe-core/playwright` | 对工作台主编辑页、命令面板与模态 `<dialog>` 打开态（零悬空 `aria-labelledby`）、Agent Inbox Diff 视图、生命周期看板、设置页及移动端视口在**浅色/深色双主题**与 **`prefers-reduced-motion: reduce`** 模式下分别执行 `wcag2a` + `wcag2aa` 规则扫描，要求 **`0` 个 Critical / Serious 违规**，并验证键盘全链路与 6 层 `Esc` 栈无焦点陷阱。 | PR 合并前 / 主干 CI |
