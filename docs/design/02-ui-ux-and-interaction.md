# UI/UX 与交互设计规范（`02-ui-ux-and-interaction.md`）

| 文档属性 | 内容 |
| :--- | :--- |
| **文档编号** | `DESIGN-02` |
| **所属产品** | Budde Workspace（开源核心 `L0`–`L2`） |
| **权威上游基线** | [`DESIGN.md`](../../DESIGN.md) · [`00-master-prd.md`](../prd/00-master-prd.md) · [`01-workspace-and-node-core.md`](../prd/01-workspace-and-node-core.md) · [`02-dual-mode-editor-and-artifacts.md`](../prd/02-dual-mode-editor-and-artifacts.md) · [`03-lifecycle-management.md`](../prd/03-lifecycle-management.md) · [`04-ai-native-and-mcp.md`](../prd/04-ai-native-and-mcp.md) · [`05-sharing-and-external-publishing.md`](../prd/05-sharing-and-external-publishing.md) |
| **配套规格** | `03-layout-specification.md`（对称双导轨几何）· `04-motion-design.md`（动效曲线与降级）· `06-frontend-technical-spec.md`（前端实现架构） |

---

## 1. 文档定位与核心交互状态模型

本规范定义 **Budde Workspace** 全部高频人机与人工智能代理（AI Agent）协同界面的完整用户流程、有限状态机、异常反馈、全局快捷键、无障碍富互联网应用（Accessible Rich Internet Applications, ARIA）语义及移动端渐进式网页应用（Progressive Web App, PWA）交互细则。所有颜色、字号、圆角、描边与间距常量严格绑定 [`DESIGN.md`](../../DESIGN.md) 中的语义令牌。

### 1.1 工作台核心 UI 状态契约（TypeScript Interfaces）

以下客户端状态接口与后端领域实体（`Space`、`Node`、`NodeRevision`、`NodeLifecycle`、`AgentActivity`、`AgentProposal`、`PendingEgressApproval`、`PublicShare`（物理表 `share_links`）、`ExternalPublication`）保持 1:1 语义映射：

```ts
export type PrimaryView = 'doc' | 'home' | 'inbox' | 'lifecycle' | 'settings' | 'trash';
/** 全仓库唯一规范右侧检视页签联合类型（统一替代 'files' / 'bundle_files' 等局部别名） */
export type RightInspectorTab = 'toc' | 'comments' | 'history' | 'share' | 'props' | 'lifecycle' | 'artifact_files' | null;
export type MarkdownViewMode = 'edit' | 'split' | 'source';
export type ArtifactViewMode = 'preview' | 'split' | 'source';
export type SseConnectionState = 'connected' | 'reconnecting' | 'offline';

export interface DocumentTabState {
  tabId: string;                 // ULID
  nodeId: string;                // 不可变 Node ULID
  spaceId: string;               // 所属 Space ULID
  nodeKind: 'markdown' | 'html_artifact';
  viewMode: MarkdownViewMode | ArtifactViewMode;
  isPreview: boolean;            // true = 斜体单槽预览标签；false = 常驻标签
  isPinned: boolean;
  isDirty: boolean;
  hasConflict: boolean;
  diffContext: { fromRev: number; toRev: number; activityId?: string } | null;
  proposalId: string | null;     // 正在审阅的 AgentProposal ID
  scrollTop: number;
  cursorOffset: number;
  lastActiveAt: string;          // ISO-8601 UTC
}

export interface ConflictResolutionState {
  nodeId: string;
  baseRevision: number;
  latestRevision: number;
  latestAuthorType: 'owner' | 'agent' | 'system';
  latestAuthorLabel: string;
  localContent: string;
  remoteContent: string;
  persistedInIndexedDb: boolean;
}

export interface WorkspaceShellState {
  activeView: PrimaryView;
  activeSpaceId: string;
  leftPanelOpen: boolean;        // 默认 true（248px）；移动端为 272px 侧滑抽屉
  leftPanelWidth: number;        // 200..360px，默认 248px
  focusedSubtreeRootId: string | null;
  rightPanelTab: RightInspectorTab; // 默认 null（按需展开 288px）
  rightPanelWidth: number;          // 260..420px，默认 288px（>= 1280px 停靠态可调）
  openTabs: DocumentTabState[];     // 上限 24 个常驻标签
  activeTabId: string | null;
  closedTabsStack: Array<{ nodeId: string; spaceId: string; closedAt: string }>; // 上限 20
  sseState: SseConnectionState;
  widePage: boolean;
}
```

---

## 2. 文档优先纯净写作与递归嵌套交互（Document-First & Recursive Nesting）

### 2.1 对称工作台入口与 `248px` 单空间聚焦树

1. **单空间聚焦模型**：左侧 `42px` 停靠导轨承载顶层功能视图（文档树开关、开始首页、Agent Inbox 动态审阅、生命周期推进工作台、回收站、外观切换与设置）；顶部 `248px` 面板头部固定放置单空间选择器 `[● 空间名称 ▾]`（只读锁定的空间附 `lock` 微图标），点击展开 `.dropdown-panel` 切换空间或拖拽调整空间 `sort_order`。
2. **无纯文件夹容器**：树中每一个节点都是可编辑的真实 `Node`（`markdown` 或 `html_artifact`），任意节点均可通过 `parent_id` 无限递归挂载子文档（后端硬护栏 `MAX_TREE_DEPTH = 32`）。

### 2.2 树节点精确点击分区与悬停新建子文档

每条树节点行高固定 `30px`（`padding: 0 4px`），从左到右严格划分四个互不冲突的交互区：

| 槽位 | 尺寸与样式 | 触发交互与无障碍契约 |
| :--- | :--- | :--- |
| **1. 折叠箭头（`.tree-chev-btn`）** | `18×22px`；无子节点时渲染 `18×22px` 占位圆点（`3×3px`） | **仅**展开或折叠直接子文档，**不切换当前活动文档**；声明 `aria-expanded="true \| false"`；当空间节点数 `> 1,000` 且子节点尚未加载时异步按 `parent_id` 懒加载（显示微型旋转骨架，P95 `<= 50ms`） |
| **2. 节点图标 + 标题（`.tree-row-btn`）** | `flex: 1; min-width: 0`；单行省略截断 | **单击**：在顶部 `40px` 标签栏唯一的预览标签槽位（斜体标题）打开，并自动展开该节点全部祖先分支；**双击**或**`⌘+单击`**：直接以常驻标签打开；若该节点已打开，直接激活对应标签页 |
| **3. 紧凑辅助微标** | 子文档数 `.tree-child-cnt`（`10.5px` `tnum`）+ 可选状态圆点（`5px–6px`） | 仅在 `has_children == true` 时显示直接子文档数；仅在已挂载 `NodeLifecycle` 时显示 `5px` 语义色点；存在未审 Agent 修订或提案时显示 `6px` 强调色点（折叠祖先向上聚合提示） |
| **4. 悬停/聚焦 `+` 按钮（`.tree-hover-plus`）** | `22×22px`；默认 `opacity: 0`，行 `:hover` 或按钮 `:focus-visible` 时原位覆盖尾部计数槽（`position: absolute; inset-inline-end: 0`）显现 | 桌面端原位覆盖尾部计数槽确保悬停时标题宽度零抖动；单击立即在当前节点下创建 `parent_id = doc.id` 的子 Markdown 文档，自动展开该父节点分支、将新子文档固化为常驻标签并聚焦标题输入框，底部弹出轻提示 `已在「父文档」下新建子文档`；按住 `Alt/Option` 点击弹出微型选择菜单（`新建子 Markdown` / `上传子 HTML 产物`）。**触控设备（`@media (pointer: coarse)` / 平板 / 移动端 PWA）**：取消依赖悬停显现，树行尾部常驻紧凑 `···` 动作按钮（通过伪元素扩展为 `>= 44×44px` 触控热区）并支持 `500ms` 长按呼出上下文菜单，菜单首两项固定为「在此文档下新建子文档」与「上传子 HTML 产物」 |

#### 深层嵌套与树内筛选护栏

- **6 层视觉缩进封顶**：每层子文档缩进 `14px` 并绘制 `1px solid var(--border)` 垂直层级引导线；超过 `6` 层后视觉缩进不再增加，保持标题可读宽度。
- **聚焦此子树（Focus Subtree）**：右键任意父节点点击「聚焦此子树」，临时将该节点置为 `248px` 面板顶部视觉根并显示 `← 返回空间根` 栏，便于在深层项目树中专注编辑。
- **树内快速过滤**：点击面板头部搜索按钮展开 `28px` 筛选框，实时按标题匹配当前空间文档；命中子节点时自动展开其全部祖先路径并保持层级上下文，不破坏原始折叠偏好（清空搜索词即还原原折叠状态）。

### 2.3 拖拽重组、`25%/50%/25%` 命中区与跨空间安全确认流

```mermaid
flowchart TD
    Drag["拖拽节点至目标行 (高度 30px)"] --> Zone{"落点垂直位置判断"}
    Zone -->|"顶部 25% (0-7px)"| Before["显示上方 2px --accent 插入线 (position=before)"]
    Zone -->|"中部 50% (7-22px)"| Inside["整行高亮 --accent 轮廓; 悬停 600ms 自动展开折叠子节点 (position=inside)"]
    Zone -->|"底部 25% (23-30px)"| After["显示下方 2px --accent 插入线 (position=after)"]
    Before --> SameSpace{"同空间还是跨空间?"}
    Inside --> SameSpace
    After --> SameSpace
    SameSpace -->|"同空间"| IntraAPI["POST /api/v1/nodes/{id}/move"]
    IntraAPI -->|"200 OK"| UpdateTree["更新 Base62 sort_order 与 has_children"]
    IntraAPI -->|"409 ERR_NODE_CYCLE_DETECTED / 422 ERR_NODE_MAX_DEPTH_EXCEEDED"| RevertDrag["平滑回弹 + 非阻塞警示 Toast"]
    SameSpace -->|"跨空间"| Preflight["POST /api/v1/nodes/{id}/move/preflight"]
    Preflight --> CheckRisks{"检出降级 / 活跃分享 / 生命周期?"}
    CheckRisks -->|"零风险"| CrossCommit["单事务原子迁移节点 + 媒体对象"]
    CheckRisks -->|"存在一项或多项风险"| Modal["弹出跨空间迁移确认弹窗 (合并展示全部影响)"]
    Modal -->|"用户勾选确认与迁移策略"| CrossCommit
    Modal -->|"取消"| RevertDrag
```

- **合并式跨空间迁移弹窗**：当拖放或右键「移动至其他空间」触发 `409 ERR_CROSS_SPACE_EGRESS_DOWNGRADE`、`409 ERR_ACTIVE_SHARES_EXIST` 或 `409 ERR_LIFECYCLE_MIGRATION_REQUIRED`（客户端统一归一化子模块 `ERR_CROSS_SPACE_LIFECYCLE_MIGRATION_REQUIRED`）时，系统在**同一模态框**内分段清晰列出全部影响，避免连续弹出多个确认框：
  1. **出站边界降级警示**（红/琥珀提示块）：列出目标空间放宽的具体策略项（如 `允许公开分享：关 → 开`）与受影响节点总数，需显式勾选确认；
  2. **活跃公开分享强制吊销清单**：无论两空间策略是否等价，列出待迁移子树内将被永久置为 `revoked`（立即 `HTTP 410 Gone`）的分享链接数与文档名；
  3. **正交生命周期处置选择器**（仅子树内含 `>= 1` 条 `NodeLifecycle` 时出现，预检递归覆盖全部活跃后代及随迁回收站后代）：
     - **纯文档根携已纳入后代细分提示**：若被移动的根节点本身为纯文档（`NodeLifecycle == null`）、仅其后代（含回收站随迁后代 `deleted_at IS NOT NULL`）挂载了生命周期，区块顶部必须明确提示「当前移动的根文档本身未纳入推进，但其子树内有 `N` 篇子文档（活跃 `A` · 已归档 `B` · 回收站 `C`）挂载了生命周期状态，请选择统一迁移策略」，杜绝用户困惑；
     - 按目标空间 `enabled_modules.lifecycle` 状态提供单选策略（目标开启时：`映射至目标类型与阶段` / `退回目标空间池` / `移除推进属性回归纯文档`；目标关闭时：`移除推进属性` / `退回池并保持隐藏`）。

### 2.4 祖先面包屑、`40px` 多文档标签栏与子文档卡片网格

1. **祖先面包屑（位于 `38px` 紧凑文档栏左区）**：
   - 格式：`[空间名] / [根文档] / ... / [直接父文档] / [当前文档]`；
   - 层级 `> 4` 或窄画布溢出时，中间祖先自动折叠为 `…` 按钮，**始终确保「空间名」「直接父文档」「当前文档」三段可见**；点击 `…` 弹出完整祖先路径下拉菜单；点击任意祖先跳转（`⌘+点击` 新标签打开）。
2. **`40px` 多文档标签栏**：
   - **预览 vs 常驻**：单击树节点打开斜体预览标签；双击节点、双击标签、产生编辑、固定（Pin）或 `⌘+Enter` 打开即转为常规正体常驻标签；
   - **跨空间色点**：打开非当前左侧树所属空间的文档时，标签标题前显示 `7px` 目标空间色点；切换至该标签默认同步左侧 `248px` 树至对应空间并定位高亮；
   - **脏点与关闭保护**：未落盘草稿将关闭 `×` 替换为 `6px` 实心圆点（悬停恢复为 `×`）；关闭脏标签前先自动刷新保存，若因离线或 `409` 失败则弹出三选一拦截弹窗（`重试保存` / `暂存本地稍后处理` / `丢弃更改并关闭`）；
   - **容量与恢复**：上限 `24` 个常驻标签，超限时按最近最少使用（LRU）淘汰最久未活跃的干净非固定标签；支持 `⌥⇧T`（Windows/Linux `Alt+Shift+T`，避免劫持浏览器原生 `⌘⇧T`）及命令面板 `> 恢复最近关闭的标签` 按栈恢复最近关闭的最多 `20` 个标签。
3. **子文档卡片网格与双向链接底部区（`.doc-footer-links`）**：
   - 当当前节点存在 `>= 1` 篇活跃子文档且正文未写显式 `<!-- budde:children -->` 指令时，在主画布正文下方自动渲染「子文档（N）」分区与 `+ 新建子文档` 按钮，桌面端为 `2` 列紧凑卡片网格（`.subdoc-grid`，移动端 `<= 768px` 退化为 `1` 列），每张卡片展示节点图标、标题、孙文档计数与最近更新时间；该区域纯属工作区 UI 投影，**不向 Markdown 源码写入任何字符**，且在单节点公开分享中自动屏蔽；
   - 下方紧邻「反向链接（M）」紧凑胶囊列表；正文中点击 `[[ULID]]` 断链时按状态交互：`trashed` 弹出「一键恢复并打开 / 在回收站查看」，`purged` 弹出「转为纯文本 / 重新关联至其他文档」，绝不静默改写原文。

---

## 3. 三模式无损编辑器、斜杠命令与并发冲突闭环

### 3.1 三模式切换与语法完整性预检状态机

`38px` 紧凑文档栏右侧放置单一分段控件 `编辑（Edit） | 分栏（Split） | 源码（Source）`（对应 `⌘⇧M` / `Ctrl+Shift+M` 循环切换，或编辑器聚焦态 `⌘⌥1` / `⌘⌥2` / `⌘⌥3`（Windows/Linux `Alt+1` / `Alt+2` / `Alt+3`）直达，绝不劫持浏览器原生 `⌘1/2/3` 切标签快捷键）：

```mermaid
stateDiagram-v2
    [*] --> Edit : "常规文档打开 (<= 200 KiB 且 <= 2,500 块)"
    [*] --> SourceOversized : "大文档自动保护 (> 200 KiB 或 > 2,500 块)"
    SourceOversized --> Edit : "用户手动切换 (启用块级虚拟化 + 懒渲染)"
    SourceOversized --> Split : "用户手动切换"
    Edit --> Split : "刷出挂起事务并压入跨视图历史帧"
    Edit --> Source : "刷出挂起事务并压入跨视图历史帧"
    Split --> Source : "保留光标行号与滚动锚点"
    Source --> Split : "保留光标行号与滚动锚点"
    Split --> SyntaxPreflight : "请求切入 Edit"
    Source --> SyntaxPreflight : "请求切入 Edit"
    SyntaxPreflight --> Edit : "语法闭合正常 (建立顶级 AST 源码区间映射)"
    SyntaxPreflight --> EditWithFallback : "检出未闭合 Frontmatter / 代码围栏 / 断裂表格"
    EditWithFallback --> Source : "点击顶部提示条「跳回第 L 行修复」"
    EditWithFallback --> Split : "切入分栏对照修复"
```

#### 核心编辑体验约束

1. **未编辑零差异往返**：已入库的 `LF` 文档在三模式间任意切换且未发生编辑时，内容 `SHA-256` 100% 字节级一致，绝不置脏、绝不触发自动保存。
2. **`EditWithFallback` 非破坏性兜底**：在 `Source` / `Split` 中若存在未闭合围栏代码块（```` ``` ```` / `~~~`）、未闭合 `$$` 公式或未闭合首部 YAML Frontmatter，切入 `Edit` 时仅将受损片段包裹为只读源码透传保护卡，并在 `38px` 栏下方弹出非阻塞提示条（含「跳回 Source 第 L 行」按钮），绝不吞并后续段落或改写内存源码。
3. **`Split` 双向行号同步**：左栏 CodeMirror 6 为唯一可编辑源（右栏任务框勾选与卡片高度拖拽均转化为左栏单条显式替换事务以保 `⌘Z` 一次撤销）；双向滚动通过 `data-source-line-start/end` 线性插值映射配合 `120ms` `scrollSourceLock` 防止互驱抖动；双击右栏任意段落，左栏精准滚动并柔和闪烁高亮对应源码行；中间分隔条支持拖拽 `30%–70%` 比例并本地记忆。
4. **窄画布工具栏溢出折叠**：`38px` 顶栏中区的高频格式按钮仅在主画布净宽 `>= 960px` 时展开；当净宽 `< 960px`（如 `1280px` 视口同时展开左右面板）时自动收拢为单个 `格式 ▾` 下拉入口，绝不折行或挤压分段模式控件。

### 3.2 块级操作区、斜杠命令与浮动格式栏

- **悬停块级操作区（`.block-gutter`）**：阅读与连续打字期间隐藏；指针悬停至任意顶级块或块级快捷键激活时显现 `+`（在下方插入空段并呼出 `/` 菜单；`Alt+点击` 在上方插入）与 `⋮⋮`（拖拽重排单个/框选多块，目标落点显示 `2px` `--accent` 横线；单击打开块转换/复制源码/复制锚点/删除菜单）。
- **斜杠命令面板（`.slash-popover`）**：在 `Edit` 空行首或空白后输入 `/` 弹出（底部空间不足时自动翻转至上方），支持中文名称、拼音首字母、英文别名模糊匹配；`↑`/`↓` 移动、`Enter` 插入、`Esc` 关闭并保留已键入文本。涵盖 5 组标准块：
  1. **基础文本**：H1–H4、无序/有序列表、任务清单、引用、分割线；
  2. **技术与图表**：代码块、Mermaid 图表、KaTeX 块级公式、GFM Callout（`NOTE`/`TIP`/`IMPORTANT`/`WARNING`/`CAUTION`）、GFM 表格；
  3. **知识关联**：双向链接 `[[`、子文档索引指令 `/children`；
  4. **媒体附件**：`/image`、`/file`（写入完整哈希相对路径 `assets/<sha256_prefix_2>/<sha256>.<ext>`）；
  5. **HTML 产物**：`/artifact`（嵌入已有同空间产物）、`/new-artifact`（上传单文件或 ZIP 并自动挂为当前文档子节点 + 插入内联卡片）。
- **选区浮动格式栏**：框选非空文本时于上方浮现，提供加粗、斜体、删除线、行内代码、行内公式、链接、转为 `[[ULID]]` 引用与**添加行内批注**。
- **跨视图统一撤销栈**：标签页级维护上限 `200` 步 / `20 MiB` 的统一历史栈；切换视图前将未封口变更封存为视图边界帧，切入新视图按 `⌘Z` 可平滑回溯至上一视图的编辑状态。

### 3.3 自动保存、IME 组合态保护与 OCC `409` 冲突解决弹窗

1. **保存节奏与状态反馈**：
   - 输入停止 `1500ms` 触发自动保存，连续输入最长 `15s`（Max-Wait）强制落盘一次，切换标签页或页面进入后台时立即刷新；状态栏与工具栏依次展示 `未保存变更` → `保存中…` → `r{N} · 已保存`；
   - 按 `⌘S` / `Ctrl+S` 立即取消去抖动并提交 `change_source = "web_manual"`、`is_checkpoint = true`（对应 `PRD-02` `checkpoint_kind = "manual"`）的不可变手动检查点（瞬时显示 `已创建检查点 r{N}`，可选补充变更说明）。
2. **多端 SSE 热更新与输入法组合态（IME）保护**：
   - 当收到远端 `node.revision_committed` 事件且本地 `isDirty == false` 且 `!isComposing` 时，静默拉取最新修订并保持滚动与光标锚点；
   - 若正在进行中文/日文/韩文输入法选词（`isComposing == true`），强制挂起刷新直至 `compositionend`，绝不打断上屏；
   - 若本地 `isDirty == true`，绝不覆写缓冲区，立即置 `hasConflict = true` 并进入冲突解决流。
3. **OCC `HTTP 409`（`ERR_REVISION_CONFLICT`）冲突解决闭环**：

```mermaid
sequenceDiagram
    participant User as "工作区所有者"
    participant Editor as "前端编辑器 & IndexedDB"
    participant API as "Budde API (Node Revision Service)"

    Editor->>API: "PUT /api/v1/nodes/{id} (expected_revision=10)"
    API-->>Editor: "409 Conflict (ERR_REVISION_CONFLICT, latest_revision=11, latest_content_body)"
    Editor->>Editor: "1. 暂停自动保存定时器; 2. 暂存本地草稿至 IndexedDB 冲突区"
    Editor-->>User: "在 38px 栏下方展示非模态冲突横幅 (不阻断切其他标签)"
    User->>Editor: "点击「查看差异并解决」打开冲突解决弹窗"
    alt "选项 A: 查看差异并合并 (推荐)"
        User->>Editor: "逐块选择「采纳远端」或「保留本地」并手工微调合并稿"
        Editor->>API: "PUT /api/v1/nodes/{id} (expected_revision=11, change_source=conflict_resolution, is_checkpoint=true)"
    else "选项 B: 保留本地覆盖提交"
        User->>Editor: "确认以本地为准 (远端 v11 仍永久保留于不可变历史)"
        Editor->>API: "PUT /api/v1/nodes/{id} (expected_revision=11, change_source=conflict_resolution, is_checkpoint=true)"
    else "选项 C: 加载最新远端版本"
        opt "勾选「先将本地草稿另存为当前文档的子文档副本」"
            Editor->>API: "POST /api/v1/spaces/{spaceId}/nodes (parent_id=current)"
        end
        Editor->>Editor: "重载 v11 并清除本地冲突暂存"
    end
    API-->>Editor: "200 OK (current_revision=12) -> 清除 IndexedDB 暂存并恢复自动保存"
```

- **冲突弹窗结构**：采用原生 `<dialog>` 模态框，顶部清晰标注「发现版本冲突：本地基于 `v10` 修改，远端已由 `研究整理助手` 更新至 `v11`」；主区域展示双栏行级对比（左栏远端只读基线 `v11`，右栏可编辑合并区，每处差异块带 `← 采纳远端` / `保留本地` 快捷按钮）；底部明确呈现上述三项确定性动作。若合并提交期间远端再次推进至 `v12`，服务端再次返回 `409`，弹窗自动刷新左栏基线至 `v12` 供复核，绝不静默覆盖。（单文件与多文件 HTML 产物的 `409` 并发冲突处置详见第 4.1 节。）

---

## 4. 一等公民交互式 HTML 产物体验（HTML Artifact UX）

### 4.1 独立节点视图与内联预览卡片

1. **独立节点主画布**：
   - `38px` 紧凑文档栏呈现分段切换器：`预览（Preview） | 源码（Source）`（单文件 `.html` 在主画布净宽 `>= 960px` 时扩展为 `预览 | 分栏 | 源码`）；
   - **单文件 `.html`**：支持在 `源码` / `分栏` 模式下直接编辑并通过 `PUT /api/v1/nodes/{id}/artifact`（强制 `expected_revision`）保存生成新不可变 `HtmlArtifactBundle`；若命中 `409 ERR_REVISION_CONFLICT`，立即暂停自动保存、将本地 HTML 源码暂存 `IndexedDB` 冲突区，并**完全复用第 3.3 节的非模态冲突横幅与双栏行级源码 Diff 合并弹窗**（支持「查看源码差异并合并 / 保留本地覆盖提交 / 加载远端最新并可选另存本地为子 HTML 产物副本」）。
   - **多文件静态包（M1）**：点击 `源码` 或右侧 `42px` 导轨「产物文件（`artifact_files`）」展开 `288px` 只读包目录树（标注 `entry_path` 入口徽标、文件体积与 MIME）；点击文本文件（`<= 512 KiB`）只读语法高亮查看，超限提示下载查看；更新内容通过顶栏「上传新版本替换」携带 `expected_revision` 全量提交（复用同空间未改动 `MediaBlob`）。若替换上传命中 `409 ERR_REVISION_CONFLICT`，服务端保留已校验暂存包（返回 `staging_upload_id` 免重传），前端弹出「产物包版本冲突确认弹窗」，清晰列出当前远端最新修订号、修改者、更新时间以及与待提交包的文件变更摘要（新增/修改/删除文件数），提供两项确定性选择：①「以本次上传包提交为新修订 `v(latest+1)`（远端旧包永久保留于不可变历史）」；②「放弃本次替换并加载远端最新版本」。
2. **Markdown 内联预览卡片（`![[ULID|display=card,height=480]]`）**：
   - 卡片顶部 `32px` 标题栏展示：`fileCode` 图标、实时同步的节点标题、形态标签（`HTML` 或 `HTML 包 · N 文件`），右侧固定 4 个快捷按钮：**伴随标签页打开**（在 `40px` 标签栏紧邻当前文档打开）、**全屏预览**（右上角保留半透明悬浮收起条，`Esc` 退出并归还焦点且外层滚动偏移 `0px`）、**检视源码**、**重载沙箱**；
   - 卡片底边提供 `180px–1600px` 高度拖拽调节条，松手写回 Markdown 嵌入参数并纳入撤销栈；
   - **视口懒加载与 5 实例保护**：通过 `IntersectionObserver` 懒挂载；单篇文档活跃沙箱达 `5` 个后，后续卡片默认展示静态摘要封面 + `点击激活运行` 按钮防止内存耗尽。

### 4.2 多文件上传两阶段入口选择与安全态可视化

- **两阶段入口选择（零重传 ZIP）**：拖拽或 `/new-artifact` 上传多文件 `.zip` 时，若服务端返回 `422 ERR_ARTIFACT_AMBIGUOUS_ENTRY`（附 `staging_upload_id` 与 `candidate_entries[]`），弹出精简入口选择模态框供勾选目标 `.html` 入口文件，确认后仅发送 JSON 元数据完成入库，无需重传压缩包；若命中 `422 ERR_ARTIFACT_DISALLOWED_FILE_TYPE`、路径穿越或压缩炸弹拦截，弹窗直接列出全部 `details.rejected_paths` 违规路径。
- **沙箱隔离与安全提示 UX**：
  - 默认 `strict_offline` 产物在头部微标低调显示 `隔离沙箱 · 离线运行`；
  - 若部署处于 `Profile A` 轨道 B（不透明 `null` 源，无泛域名沙箱）且多文件包发生相对 `fetch()` 失败，头部展示信息提示引导管理员配置独立泛域名沙箱，绝不提供绕过隔离的按钮；
  - 在安全设置面板将单产物切至 `allow_https_static_media` 时，仅当空间开启 `allow_artifact_external_media` 才解锁，且强制弹出风险确认框明示「允许外部 HTTPS 媒体存在脚本通过图片/样式 URL 查询参数旁路外泄数据的风险」；开启后产物头部常驻琥珀警示徽标；
  - 沙箱脚本卡死或崩溃超时后，卡片自动降级为 `预览已暂停（脚本无响应）` + `重新加载` 按钮，主工作区交互保持流畅；
  - 在单节点公开分享中，未显式授权（未勾选加入 `share_links.included_embedded_node_ids`，授权控件详见第 7.1 节）的 Markdown 内嵌 `![[artifact_ULID]]` 统一渲染为中性占位卡 `内嵌交互产物未包含在本次公开分享范围内`，零标题泄露。

---

## 5. AI 代理收件箱与行内审阅闭环（Agent Inbox → Highlight → Diff → Resolve / Rollback）

### 5.1 端到端审阅闭环架构

明确区分**左侧全局跨空间收件箱**与**右侧当前文档审阅上下文**：
- **左侧 `42px` 导轨「动态与审阅（Agent Inbox）」**：跨空间聚合全部未读 `AgentActivity`、待合入 `AgentProposal` 与待裁决 `PendingEgressApproval`；有待处理项时右上角展示紧凑角标（`1..99` / `99+`），清零时静默无红点。
- **右侧 `42px` 导轨 + `288px` 检视面板**：仅展示当前活动标签文档的「批注与审阅（`comments`）」与「历史版本（`history`）」；点击全局 Inbox 条目或外部稳定深链接时自动打开对应文档并展开右侧审阅面板。

```mermaid
sequenceDiagram
    actor Owner as "工作区所有者"
    participant Inbox as "左侧全局 Agent Inbox"
    participant Stage as "主画布 (正文高亮 / 行级 Diff)"
    participant Panel as "右侧 288px 审阅面板"
    participant API as "Budde API"

    Note over Inbox: "SSE 推送新活动 / 提案 / 外发审批, 角标递增"
    Owner->>Inbox: "查看置顶审批/提案卡或时间分组活动列表"
    Owner->>Inbox: "点击「查看 Diff」或打开稳定深链接 /w/{space}/n/{ulid}?diff=8#slug"
    Inbox->>Stage: "激活标签页, 切入 Diff 视图并平滑滚动高亮 #slug"
    Inbox->>Panel: "自动展开 288px 审阅面板定位至对应活动/提案卡"
    alt "审阅私有直写修订"
        Owner->>Stage: "按 Alt+] / Alt+[ 浏览变更块, 可选点击行尾添加按需行内批注"
        Owner->>Panel: "点击「采纳并解决」或「回滚至 v7」"
        Panel->>API: "采纳标记 accepted (零新版本) / 回滚走 POST /nodes/{id}/revert (OCC)"
    else "审阅公开/受保护节点提案 (AgentProposal)"
        Owner->>Panel: "审阅 Diff 后点击「采纳合并」或「拒绝」"
        Panel->>API: "POST /proposals/{id}/approve (校验 current_revision == base_revision)"
    else "审阅高敏外发审批 (PendingEgressApproval)"
        Owner->>Panel: "核对锁定版本 snapshot_revision 与脱敏参数, 点击「批准执行」或「拒绝」"
        Panel->>API: "事务重检策略/令牌/版本漂移 (漂移时强制展示 Diff 二次确认)"
    end
```

### 5.2 收件箱筛选、置顶优先级与防夹心折叠规则

1. **顶部筛选与排序**：提供空间筛选（`全部空间` / 指定空间）、状态标签（`待处理` / `仅未读` / `已处理`）与来源令牌筛选，右上角提供 `全部标为已读` 按钮。
2. **分区与置顶**：未决的 `PendingEgressApproval`（高敏外发审批卡）与 `AgentProposal`（待合入提案卡）固定置顶于队列最上方并配 `--accent-soft-border` / `--warn-bg` 明确标识；其余活动按 `今天` / `昨天` / `近 7 天` / `更早` 分组。
3. **严格连续修订折叠（Anti-Sandwich Folding）**：
   - 仅当同一 `token_id` 在 `15 分钟` 内对同一 `node_id` 连续执行多次直写，且修订号严格连续（期间**无任何人类编辑或其他令牌介入**）、组内均未决时，才折叠为单张汇总卡（如 `研究整理助手 · 连续 3 次修补 · v12 → v15 · +42 / -7`）；
   - 一旦中间穿插了人类修订（如 `v14`），强制拆分为两张独立卡片，绝不将人类编辑混入可一键回滚的 Agent 折叠组。

### 5.3 深链接落地、段落高亮、行级 Diff 与按需批注

1. **稳定深链接落地与未登录安全回跳**：
   - 支持 `/w/{space_slug}/n/{ulid}?diff={rev}[&base={prev}][&activity={id}][#{heading_slug}]`、`?proposal={id}`、`?approval={id}`；
   - 未登录访问时由前端路由守卫在浏览器端捕获完整 `pathname + search + hash` 写入同源 `return_to`（前后端双重校验必须单 `/` 开头且非 `//`，阻断开放重定向），登录成功后精确还原 Diff 视图与 `#heading_slug` 锚点定位；若原锚点已被后续编辑删除，在 `38px` 栏下提示「原锚点已变更，已定位至差异起始处」。
2. **阅读态变更高亮与行级 Diff**：
   - 存在未审变更时，正文涉及段落左侧绘制 `2px` `--accent` 竖条与柔和底色，标注行内批注的句子呈现 `--comment-bg` 底色与 `1.5px solid var(--comment-underline)` 下划线，点击直接打开右侧对应批注线程；
   - `38px` 顶栏动态出现 `Diff v7 → v8` 或 `待审提案` 胶囊，一键切换统一行级 Diff（Unified，宽屏可切双栏 Split），支持 `Alt+]` / `Alt+[` 跳转变更块、折叠上下文（保留上下 3 行）与忽略纯空白开关；HTML 产物 Diff 展示顶部文件变更清单 + 左侧源码 Diff + 右侧沙箱版本对比预览。
3. **安静按需行内评论**：
   - Agent 写入携带的 `summary` 直接呈现于右侧活动卡，**绝不**自动生成独立 `InlineComment` 刷屏；
   - 仅当人类在正文选区或 Diff 段落手动点击「添加批注」时创建线程（锚定于 `heading_section` 或 `artifact_file`），底部提供「复制审阅反馈上下文（含 `node_id`、`revision`、`heading_path` 与批注正文）」一键交给外部 Agent；若后续文档删除了锚定章节，未解决线程自动收纳至面板顶部「已脱离段落的评论」区，零丢失。

### 5.4 审阅处置与安全回滚交互

- **采纳并解决**：活动置为 `accepted`、关闭关联手动批注、移除正文高亮、递减未读数，**不产生多余修订版本号**。
- **非破坏性 OCC 回滚（`POST /api/v1/nodes/{id}/revert`）**：
  - 正常直写回滚携带 `expected_revision` 与 `target_revision`，服务端追加创建新修订 `v(current+1)` 还原目标内容，历史修订完整保留；
  - 若期间存在较新修订（`current_revision > activity.revision_after`）或折叠组区间含其他作者修订，服务端返回 `409` 与 `current → target_revision` 完整差异摘要，前端弹出二次确认 Diff 弹窗，须用户显式确认 `confirm_overwrite_newer: true` 方可执行。
- **高敏外发审批防 TOCTOU 提示**：点击批准时若后台重检发现发起令牌已吊销（`ERR_APPROVAL_INITIATOR_TOKEN_REVOKED`）或文档已推进（`current_revision > snapshot_revision`），弹窗直接展示高危警告或 `snapshot_revision → current_revision` 完整 Diff，要求明确二次确认或拒绝。

---

## 6. 可选 `1:0..1` 生命周期管理与原子迁移弹窗

### 6.1 纯文档零侵入与收敛文档内集成

- **零侵入不变量**：当 `Space.enabled_modules.lifecycle == false` 时，左侧 `42px` 导轨隐藏生命周期入口、`38px` 文档栏与右侧面板零生命周期控件、`⌥⇧N` 不对该空间生效；当开关开启但某文档未纳入（`NodeLifecycle == null`）时，文档主画布额外垂直高度严格为 **`0px`**，仅在文档标题元数据行（`.doc-byline`）与 `···` 溢出菜单提供极轻量的 `+ 纳入推进` 入口。**严禁**在 `38px` 文档栏下方增加任何常驻固定高度的二层生命周期属性条（如已废除的固定 `34px` `InDocLifecycleBar`）。
- **已纳入文档的收敛渐进披露（严格对齐 `PRD-03` §7.1–7.2，固定外框增量恒为 `0px`）**：
  1. **主入口：`38px` 顶栏单胶囊（`24px` 高）+ 轻量操作浮层**：嵌入左区面包屑尾端，展示 `[● 类型 · 阶段 ▾]`（待复盘超期时紧邻显示琥珀微标 `[● 待复盘 · 超期 N 天]`，悬停即现一键 `✓ 已复盘` 按钮；窄屏 `< 760px` 或 `Split` 模式下自动精简为 `[● 阶段 ▾]`）；点击胶囊呼出轻量操作浮层（`← 上一阶段` / `→ 下一阶段`、状态切换、复盘倒计时、`✓ 已复盘`、置顶、直接子文档计数跳转、`移除推进属性`），承载 90% 高频操作。
  2. **按需详单：右侧 `288px` 检视面板「生命周期（`lifecycle`）」页签**：默认关闭，按需展开编辑低频配置（更换 `ItemType`、`review_mode` 继承/自定义/关闭，以及按 `PRD-03` 扩展的可选 `priority` / `due_date`）、查看完整 `LifecycleEvent` 时间线与底部危险操作 `移除推进属性（保留纯文档）`。
  3. **可选正文档头摘要条（`.doc-props-bar`，默认关闭/折叠）**：仅当用户在阅读偏好中显式开启「文首显示推进摘要」时，渲染于可滚动 `<header class="doc-header">` 内部（随正文滚出视口，不占固定外框高度），且**仅展示后端 `node_lifecycles` 已建模字段**（`阶段`、`类型`、`复盘状态`、可选 `优先级`/`截止日期` 与 `移除推进` 快捷入口；不引入未建模字段）。

> **字段范围与里程碑口径说明**：`priority`（`p0`–`p3`）与 `due_date` 为 `PRD-03` §2.2.1 与 `DESIGN-05` DDL 定义的可选低存在感字段（默认折叠、零强迫填写）；若部署运行于严格对齐 `PRD-00` 极简 v1 裁剪口径的模式下，界面默认隐藏此两项控件，核心推进闭环完全独立可用。

### 6.2 快速捕获（`⌥⇧N`）与原地生长演进

- **全局快速捕获弹窗**：在活跃且开启生命周期的空间内按 `⌥⇧N`（Windows/Linux `Alt+Shift+N`）弹出原生 `<dialog>`，焦点直接落入唯一必填标题输入框（折叠区默认收起：简短备忘、预选类型、优先级、截止日期、父文档）：
  - 按 **`Enter`**：零摩擦创建标准 `L0` `markdown` 节点 + `NodeLifecycle(status='pool', entry_presentation='card')`，弹出轻提示（含 `打开` 快捷键）并清空输入框支持连续捕获；
  - 按 **`⌘Enter` / `Ctrl+Enter`**：直接创建并落入 `status='active'`（当前预选或空间默认 `ItemType` 及其 `is_initial` 阶段）；若空间尚未配置类型则置灰禁用并提示前往设置新建类型。
- **原地生长（`card → expanded → 递归子文档树`）**：
  - 处于 `entry_presentation = 'card'` 且位于空间根级无子节点的条目默认归置在 `248px` 树底部的可折叠 `推进捕获（卡片态）` 分组中；
  - 仅由 3 类明确动作单向切换为 `expanded`：① 点击「展开为正式文档」；② 在其下创建首篇子文档或拖入子节点；③ 将其拖入主文档树任意位置。全过程 **`Node.id`（ULID）与 `node_kind = 'markdown'` 永久不变**，零断链、零历史中断。

### 6.3 四大推进视图与安全批量操作

点击左侧 `42px` 导轨「推进管理」入口在主区打开当前空间唯一的 `推进工作台` 标签页，顶部 `38px` 单行工具栏提供四视图分段切换 `想法池（Pool） | 进行中（Active） | 看板（Board） | 归档（Archive）` + 关键字过滤 + `类型与阶段设置`：

| 视图 | 核心交互与布局规格 | 批量治理与无障碍要点 |
| :--- | :--- | :--- |
| **想法池（Pool）** | 顶部固定单行内联捕获栏（同 `Enter` / `⌘Enter` 语义）；列表默认按 `enrolled_at DESC` 排序（支持切 `最旧优先`）；单行操作：`投入推进`（弹轻量类型+阶段选择器）、`展开为正式文档`、`归档`、`移除推进属性` | 支持多选批量分诊（`POST /lifecycle/batch-triage`，上限 `500` 条）：批量投入推进 / 批量归档 / 批量移除推进属性 |
| **进行中（Active）** | 4 个子筛选标签：`活跃中`（默认）/ `待复盘`（超期附琥珀计数）/ `已暂停` / `已完成`；置顶区固定列表顶部并配 `1px` 分隔线；支持 5 种排序与类型/优先级筛选；每行高 `44px–48px`，超期项右侧提供一键 `✓ 已复盘` 按钮 | 点击 `✓ 已复盘` 立即刷新 `last_reviewed_at` 并在 `待复盘` 筛选下平滑移出；`已完成` 筛选顶部提供 `批量归档已完成` 按钮 |
| **看板（Board）** | 顶部类型筛选条（`全部类型（分组泳道）` / 指定 `ItemType`）+ `显示已暂停条目` 开关；每个泳道按 `LifecycleStage.sort_order` 横向排布阶段列 + 最右侧终端 `已完成（Done）` 列；支持同类型跨列与跨类型泳道拖拽（携带 `expected_lifecycle_version` 乐观更新，`409` 自动回滚卡片位置并提示刷新） | **无拖拽键盘与触控流转**：每张卡片均提供 `← 上一阶段` / `→ 下一阶段` / `标记完成` / `切换类型` 菜单项；支持 `批量归档已完成 (N)`（单批 `<= 500`）并在 Toast 中提供 `24h` 可撤回 `撤销本次归档`（`POST .../undo` 自动跳过版本已变更或历经阶段迁移的条目并返回 `skipped_items` 摘要） |
| **归档（Archive）** | 默认按 `archived_at DESC` 排序，支持按关键字、类型、归档来源（已完成/中途/池中）与时间段筛选 | **严格分离三类语义**：主动作 `恢复至原阶段`（精准还原 `previous_status` + `previous_stage_id`）；安全沉淀 `移除推进属性`（明示保留正文与子文档）；高危溢出菜单底部 `移入回收站`（含子文档数二次确认） |

### 6.4 强制原子删除迁移弹窗（Type & Stage Deletion Migration Dialog）

```mermaid
flowchart TD
    ClickDel["用户在设置中点击删除 ItemType 或 LifecycleStage"] --> Usage["GET .../usage (获取互斥分桶引用统计 + config_version)"]
    Usage --> IsLastStage{"删除阶段且为该类型唯一剩余阶段?"}
    IsLastStage -->|"是"| BlockLast["按钮置灰禁用 / 422 ERR_LAST_STAGE_CANNOT_DELETE: 提示须至少保留 1 个阶段"]
    IsLastStage -->|"否"| ZeroCheck{"total == 0 ?"}
    ZeroCheck -->|"是"| SimpleConfirm["轻量确认弹窗 -> POST .../delete"]
    SimpleConfirm -->|"409 ERR_MIGRATION_REQUIRED (并发新增了引用)"| MigrationModal
    SimpleConfirm -->|"200 OK"| Done["原子删除完成 + 刷新配置"]
    ZeroCheck -->|"否 (total > 0)"| MigrationModal["弹出强制原子迁移弹窗 (展示 active / paused / done / archived_previous / trashed 互斥统计)"]
    MigrationModal --> Mode{"删除阶段 还是 删除类型?"}
    Mode -->|"删除 Stage"| PickStage["必选同类型其他目标阶段 target_stage_id (未选前确认按钮禁用)"]
    Mode -->|"删除 ItemType"| PickTypeStrat["三选一策略: 1. 迁移至其他类型 (统一目标阶段 或 逐阶段映射表) / 2. 统一退回池 demote_to_pool / 3. 批量移除推进属性 detach_lifecycle"]
    PickStage --> Commit["单 PostgreSQL ACID 事务: 集合迁移 (含 archived previous_stage_id 与回收站行) + 递增 lifecycle_version + 物理删除"]
    PickTypeStrat --> Commit
    Commit -->|"200 OK"| Done
```

- **界面防呆要点**：
  - 弹窗顶部以等宽数字表格列出精确互斥引用分布（如 `进行中 4 · 已暂停 1 · 已完成 2 · 已归档 6 · 回收站 1 · 合计 14`），确保用户明确知晓归档与回收站记录同样会被安全迁移而零孤立；
  - 删除空间最后一个 `ItemType` 时自动隐藏「迁移至其他类型」，仅提供 `退回池` 与 `批量移除推进属性`；
  - 提交前若未完成必填目标映射，确认按钮保持禁用态。

---

## 7. 公开分享、外部发布抽屉与出站策略拦截

### 7.1 顶栏分享按钮与 `288px` 右侧分享/发布面板三态机

顶部 `40px` 标签栏右侧的主按钮（`#primary-share-btn`）与对称 `42px` 右侧导轨的 `share` 图标共同控制 `288px`「分享与外发」检视面板，按当前空间策略与节点状态呈现严格三态：

| 状态 | 顶栏主按钮表现 | `288px` 右侧面板「只读公开链接」区内容 |
| :--- | :--- | :--- |
| **1. 空间出站锁定态（Egress Locked）**<br>`allow_public_share == false` 或 `Space.status == archived` | 灰底描边按钮（`.is-locked`）：`lock` 图标 + `仅自己`（点击仍可展开面板查看策略原因） | 顶部渲染红调策略锁定块（`.policy-block`，`shield` 图标 + `空间外发已锁定` + 说明「当前空间已禁止公开分享」或「空间已归档为只读」），提供「前往空间策略设置」快捷跳转链接；不渲染创建分享按钮 |
| **2. 未分享态（Unshared）**<br>策略放行且无活跃链接 | 品牌主按钮（`.btn-primary`）：`share` 图标 + `分享` | 简洁单句说明 + 全宽主按钮 `创建公开链接`（支持先展开高级选项预设密码、有效期、自定义别名、范围/版本及**内嵌交互产物授权勾选清单**后创建） |
| **3. 活跃分享态（Active Share）** | 品牌主按钮：`link` 图标 + `分享中` | ① 只读链接文本框 + 一键 `复制` 按钮；② 可选自定义短链 `custom_slug`（失焦/输入防抖校验正则与保留词）；③ **范围与版本**：`M1` 基线默认为单节点实时只读分享；`M2/M3` 渐进扩展下，仅当空间开启 `allow_share_subtree` 时显示「包含子文档树（`scope_mode = subtree`）」开关，单节点模式支持选择「锁定当前版本 `Rev #N`（`snapshot_mode = pinned_revision`）」；④ **内嵌交互产物授权清单（`included_embedded_node_ids`，单节点模式核心安全控件）**：当检测到当前 Markdown 正文嵌入了 `>= 1` 个同空间 `![[artifact_ULID]]` 时自动呈现多选清单（**默认全部不勾选，Fail-Closed**），逐项展示产物标题、形态（单文件 / 多文件包）与安全说明；仅被勾选的产物随本次公开分享一同渲染，未勾选项对外统一渲染为中性占位卡且零标题泄露；⑤ 访问密码开关与输入框（`>= 6` 位 + 一键生成随机密码，修改/移除实时提示「将立即作废旧访客会话」）；⑥ 有效期选择器（自动隐藏超出 `max_share_ttl_hours` 的选项）；⑦ `显示目录大纲`、`允许下载 Raw Markdown`（受 `allow_raw_markdown_download` 锁定）；⑧ 累计浏览量（`tnum`）与最近访问时间；⑨ 底部红框危险按钮 `停止分享（立即 410 失效）` |

- **外部发布区零干扰显隐**：当工作区无已启用的 `PublishTarget`，或当前空间 `allowed_publish_targets` 与可用目标交集为空且当前节点无 `allow_one_time_unpublish == true` 记录时，面板**完全隐藏**「外部发布目标」分区（零占位、零灰色禁用框）。存在可用目标时，每个目标卡片清晰呈现正交状态：远端实态（`未发布` / `草稿 vN` / `已发布 vN` / `已下线`）、过期徽标（`本地有未同步更新`，当 `current_revision > published_revision`）、投递执行态（`投递中…` 附 `取消` 按钮 / `投递失败` 附脱敏错误摘要与 `重试` 按钮）、已校验协议的远端外链（`target="_blank" rel="noopener noreferrer"`）以及展开投递历史日志入口。

### 7.2 空间出站策略收紧级联确认弹窗

在「设置 → 空间与外发策略」中收紧出站边界时，遵循先预检/拦 `409`、再明示级联后果的强确认流程：

1. **关闭空间 `allow_public_share`（`true → false`）**：
   - 携带 `expected_policy_version` 提交（版本落后时返回 `409 ERR_POLICY_VERSION_CONFLICT` 并提示刷新最新策略）；若空间存在 `active` 公开分享，服务端返回 `409 ERR_ACTIVE_SHARES_EXIST`（含 `active_share_count` 与前 10 篇受影响文档标题）；
   - 前端弹出高对比度确认模态框，列出受影响文档清单，明确提示「关闭后上述 `N` 条链接将在 `<= 1 秒` 内返回 `HTTP 410 Gone`」，并强制在两项级联策略中二选一：
     - **`立即暂停全部链接（suspend，默认）`**：提示「日后重新开启空间公开分享时，已暂停链接**不会自动复活**，须在分享管理中心显式勾选恢复」；
     - **`永久吊销全部链接（revoke_all）`**：红色危险标注「不可逆操作，含已暂停链接一并永久作废」。
2. **从 `allowed_publish_targets` 移除目标**：
   - 若存在在途 `pending` 或远端仍存活（`remote_state IN ('draft', 'published')`）的发布记录，服务端返回 `409 ERR_ACTIVE_PUBLICATIONS_EXIST`；
   - 确认弹窗展示在途取消数与线上存活文章数，并提供勾选开关 `保留对既有已发布文章的一次性下线（unpublish）通道（默认开启）`。
3. **分享管理中心（Share Management Center）**：集中表格支持按空间、状态（`活跃`/`策略暂停`/`已过期`/`已吊销`）、密码与关键字筛选，提供批量吊销（二次确认）与空间重开策略后的显式勾选批量恢复（Batch Resume）。

---

## 8. 全局键盘快捷键体系与 `Esc` 分层消解栈

### 8.1 全局与工作区快捷键总表

严禁劫持任何浏览器核心导航与标签管理快捷键（包括 `⌘T`/`Ctrl+T`、`⌘⇧T`/`Ctrl+Shift+T`、`⌘1`–`⌘9`/`Ctrl+1`–`Ctrl+9`、`⌘R`/`Ctrl+R`、`⌘L`/`Ctrl+L`、`⌘N`/`Ctrl+N`）。在输入框或编辑器内部仅响应不与文本编辑/输入法冲突的组合键：

| 作用域 | macOS 快捷键 | Windows / Linux 快捷键 | 精确行为 |
| :--- | :--- | :--- | :--- |
| **全局命令** | `⌘K` | `Ctrl+K` | **全局唯一优先级**：无论当前焦点是否在编辑器或是否存在文本选区，始终打开全局检索与命令面板（零上下文歧义；编辑器插入超链接改用 `⌘⇧K`/`Ctrl+Shift+K`，作为对 `PRD-02` §4.3 键位冲突的收敛裁决） |
| **全局命令** | `⌘⇧P` | `Ctrl+Shift+P` | 直接以 `>` 工作区命令模式打开命令面板 |
| **全局捕获** | `⌥⇧N` | `Alt+Shift+N` | 呼出生命周期快速捕获弹窗（仅活跃且开启生命周期空间可用；弹窗内 `Enter` 入池、`⌘Enter`/`Ctrl+Enter` 直达推进） |
| **工作台布局** | `⌘\` | `Ctrl+\` | 折叠或展开左侧 `248px` 单空间递归文档树（进入/退出专注写作态） |
| **工作台布局** | `⌘⇧\` | `Ctrl+Shift+\` | 折叠或展开右侧 `288px` 检视面板（恢复上次打开的页签或默认打开大纲） |
| **标签管理** | `⌥⇧T` | `Alt+Shift+T` | 恢复应用内最近关闭的文档标签页（最多追溯 20 个；亦可通过命令面板 `> 恢复最近关闭的标签` 触发，绝不劫持浏览器原生 `⌘⇧T`/`Ctrl+Shift+T`） |
| **文档保存** | `⌘S` | `Ctrl+S` | 立即取消自动保存防抖并创建不可变手动检查点修订（`change_source = "web_manual"`, `is_checkpoint = true`） |
| **编辑器视图** | `⌘⇧M` | `Ctrl+Shift+M` | 循环切换当前文档视图（Markdown：`Edit → Split → Source`；HTML 产物：`Preview ↔ Source`） |
| **编辑器视图** | `⌘⌥1` / `⌘⌥2` / `⌘⌥3` | `Alt+1` / `Alt+2` / `Alt+3` | 编辑器聚焦态直达 `Edit` / `Split` / `Source`（HTML 产物直达 `Preview` / `Split` / `Source`，绝不劫持浏览器 `⌘1/2/3` 切标签） |
| **审阅与 Diff** | `Alt+]` / `Alt+[` | `Alt+]` / `Alt+[` | 在未审变更块或 Diff 差异块之间向后 / 向前跳转 |
| **编辑器格式** | `⌘B` / `⌘I` / `⌘E` / `⌘⇧X` / `⌘⇧K` | `Ctrl+B` / `Ctrl+I` / `Ctrl+E` / `Ctrl+Shift+X` / `Ctrl+Shift+K` | 加粗 / 斜体 / 行内代码 / 删除线 / 插入或编辑超链接 |
| **编辑器插入** | `/` · `[[` | `/` · `[[` | 空行呼出斜杠块菜单 · 行内呼出不可变 `ULID` 双向链接补全 |
| **历史撤销** | `⌘Z` / `⌘⇧Z` | `Ctrl+Z` / `Ctrl+Shift+Z`（或 `Ctrl+Y`） | 跨视图统一历史栈撤销 / 重做 |
| **分层取消** | `Esc` | `Esc` | 按第 8.2 节优先级栈逐层关闭或退出当前上下文 |

### 8.2 `Esc` 分层消解优先级栈（Deterministic Escape Stack）

按下 `Esc` 时，每次**仅消解最顶层的一层上下文**，并将焦点精准归还给触发该层的源元素：
1. **第 1 层**：关闭编辑内浮层（`/` 斜杠菜单、`[[` 链接补全、选区浮动格式栏、块菜单）；
2. **第 2 层**：关闭普通下拉菜单（空间切换、新建菜单、更多菜单、面包屑折叠菜单、生命周期快捷浮层）；
3. **第 3 层**：退出 HTML 产物全屏覆盖层（还原外层文档精确滚动位置）；
4. **第 4 层**：关闭原生 `<dialog>` 模态框（命令面板在有输入词时首次 `Esc` 清空输入、二次 `Esc` 关闭；冲突弹窗与原子迁移弹窗关闭不丢弃草稿）；
5. **第 5 层**：退出当前文档 Diff 对比模式返回正文，或收起树内搜索框并清空过滤词；
6. **第 6 层**：在覆层抽屉态（移动端 `<= 768px` 及紧凑桌面/平板 `<= 1279px`）收起当前打开的左侧或右侧覆层抽屉；在桌面宽屏停靠态（`>= 1280px`），**仅当键盘焦点当前位于右侧 `288px` 面板内部时**才收起右侧面板（若焦点仍在主编辑器内，连按 `Esc` 绝不误关正在对照阅读的大纲或批注面板）。

---

## 9. 无障碍规范、移动端 PWA 与全量系统状态矩阵

### 9.1 无障碍设计契约（WCAG 2.1 AA & ARIA）

1. **对比度与色盲友好**：
   - 严格执行 [`DESIGN.md` §2.3](../../DESIGN.md) 对比度标准（正文/可读元数据/强调字 `>= 4.5:1`，图标与边界控件 `>= 3.0:1`）；
   - 所有状态传递绝不单独依赖颜色：Diff 行同时使用 `+` / `-` 文本前缀与底色；锁定空间同时呈现 `lock` 图标与文字；待复盘同时呈现琥珀点与 `待复盘` 文字；表单报错配图标与具体错误文案。
2. **全键盘导航与焦点管理**：
   - **游走焦点（Roving Tabindex）**：`42px` 左右导轨、`40px` 多文档标签栏、`248px` 递归文档树、分段控件与看板列均支持方向键（`↑`/`↓`/`←`/`→`、`Home`/`End`）内部导航，Tab 键在区域间大步跳转；
   - **焦点陷阱与归还**：所有原生 `<dialog>` 模态框自动锁定焦点于弹窗内；关闭后 100% 归还焦点至原触发按钮。
3. **关键组件 ARIA 角色与属性契约**：

| 组件 | 必选 ARIA 角色与属性 |
| :--- | :--- |
| **顶栏多文档标签条** | 容器 `role="tablist"` + `aria-label="已打开文档标签"`；单项 `role="tab"` + `aria-selected="true\|false"`；关闭按钮 `aria-label="关闭标签：{title}"` |
| **单空间递归文档树** | 容器 `role="tree"` + `aria-label="空间文档目录"`；节点 `role="treeitem"` + `aria-level` + `aria-expanded`（有子节点时）+ `aria-current="page"`（激活节点） |
| **编辑模式分段控件** | 容器 `role="radiogroup"` 或 `role="group"` + `aria-label="编辑模式"`；按钮 `aria-pressed="true\|false"` |
| **开关控件（出站策略 / 密码 / 同步）** | `role="switch"` + `aria-checked="true\|false"` + 关联 `aria-labelledby` |
| **斜杠菜单与下拉面板** | `role="menu"` + `role="menuitem"`（或 `role="listbox"` + `role="option"` + `aria-selected`），触发器声明 `aria-haspopup` 与 `aria-expanded` |
| **状态通知与冲突横幅** | 普通 Toast 使用 `role="status" aria-live="polite"`；OCC `409` 冲突、策略锁定与错误横幅使用 `role="alert" aria-live="assertive"` |
| **减弱动态效果偏好** | 以 `04-motion-design.md` §6.1 为全仓库唯一事实来源：在 `@media (prefers-reduced-motion: reduce)` 下移除全部空间位移、缩放与骨架扫光，同时保留 `--dur-reduced-fade (100ms)` 的纯透明度与语义色状态确认；**明确禁止**使用 `* { transition-duration: 0.01ms !important }` 全局暴力覆盖 |

### 9.2 移动端 PWA 响应式交互与完整入口映射规范（`<= 768px`）

在 `<= 768px` 视口下隐藏左右 `42px` 停靠导轨、`26px` 底部状态栏与桌面 `cmd-chip` 后，**必须通过下表完整映射全部桌面功能入口，确保无物理键盘亦可完成检索、文档检视、空间策略修改、MCP 令牌紧急吊销、回收站与外观切换**：

| 移动壳层区域 | 尺寸与层级约束 | 承载入口与精确行为 |
| :--- | :--- | :--- |
| **`44px` 移动顶栏** | 高 `44px`，`border-bottom: 1px solid var(--border)` | 从左至右 5 枚固定槽位：① **目录抽屉开关**（打开 `min(272px, 82dvw)` 左侧滑抽屉）；② **当前文档标题 / 多标签选择器**（单击展开已打开文档标签列表与新建入口）；③ **全局检索图标按钮**（等价桌面 `⌘K`，打开原生 `<dialog>` 跨空间检索与命令面板）；④ **右侧检视器抽屉触发按钮**（文档/HTML 产物态显示，存在未审批注时附角标，打开 `min(300px, 86dvw)` 右侧滑抽屉）；⑤ **`···` 溢出菜单**（收藏、宽屏/排版、快速分享、导出等） |
| **左侧滑抽屉（目录与系统工具）** | `width: min(272px, 82dvw)`，`z-index: var(--z-drawer-left)`（`45`） | 顶部空间切换与树过滤；中部单空间递归文档树（每行尾部提供 `···` 触控菜单与 `500ms` 长按菜单新建子文档）；**底部固定工具栏**常驻：`[外观切换（浅/深/跟随系统）]`、`[回收站]`、`[工作台设置（含空间策略与 MCP 令牌管理）]` 与精简同步状态点 |
| **右侧滑抽屉（全量文档检视器）** | `width: min(300px, 86dvw)`，`z-index: var(--z-drawer-right)`（`40`），与左抽屉互斥 | 抽屉顶部内置可横向滚动的紧凑分段页签栏，完整承载当前文档全部 7 项检视能力：`大纲（toc）`、`批注与审阅（comments）`、`历史版本（history）`、`分享与发布（share）`、`属性与反链（props）`、按需显示 `生命周期（lifecycle）` 与 `产物文件（artifact_files）` |
| **`52px` 底部 4-Tab 主导航** | 高 `52px + env(safe-area-inset-bottom)`，`z-index: var(--z-mobile-nav)`（`50`） | 恒定保持 **4 槽均衡布局**（严格对齐 `DESIGN-03` §6.2，**绝不收缩为 3-Tab**）：槽位 1 `开始（Home）`、槽位 2 `书库（当前文档；在文档态再次点击直接展开左侧目录抽屉）`、槽位 3 `动态（Agent Inbox，带未读角标）`、槽位 4 `推进（当前空间 enabled_modules.lifecycle == true 时）`；当当前空间关闭生命周期时，槽位 4 确定性回退为 **`设置（Settings）`**，单手一步可达空间策略与 MCP 令牌管理 |

- **防遮罩死锁层级不变量**：覆层抽屉背景遮罩统一使用 `z-index: var(--z-backdrop)`（`35`），**严格低于**右覆层抽屉（`40`）、左覆层抽屉（`45`）与移动底部导航（`50`）；抽屉展开时对底层主画布施加 `inert` 与 `overscroll-behavior: contain`，点击遮罩、边缘滑动或按 `Esc` 立即关闭并归还焦点。
- **`44×44px` 最小触控热区（WCAG 2.5.5 / Mobile HIG）**：移动端全部核心可点击控件（底部 4-Tab 导航项、顶栏 5 枚图标按钮、树节点展开箭头、树行点击区与尾部 `···` 按钮、检视抽屉页签、卡片快捷操作按钮、复选框热区、关闭按钮）必须具备 `>= 44×44px` 的实际点击热区（视觉图标仍保持 `14px–16px` 克制尺寸，通过透明 padding 或伪元素扩展命中区）。
- **表单、软键盘与视图自适应**：双栏分屏编辑器、子文档 2 列网格、4 列看板与设置两栏网格在 `<= 768px` 自动转为单列纵向流；隐藏左侧 `-40px` 块悬停操作柄（改由移动端软键盘上方紧凑插入条触达 `/` 块插入）；软键盘展开时按 `visualViewport` 动态隐藏 `52px` 底栏，将全部可视高度让渡给写作区并确保 `env(safe-area-inset-*)` 零遮挡。

### 9.3 空状态、加载态、错误态与离线态完整矩阵

#### 1. 空状态（Empty States）

| 场景 | 界面呈现与下一步引导 |
| :--- | :--- |
| **空空间（无任何文档）** | 主画布居中展示极简 `book` 图标（`22px`）+ 一行说明「当前空间尚无文档」+ 两个并列按钮：`新建 Markdown 文档`（主按钮）与 `上传 HTML 产物`（次按钮） |
| **搜索无匹配 / 树筛选无命中** | 提示「未找到匹配“{query}”的文档」+ 一键 `清空筛选`（搜索命令面板补充「切换至全部已授权空间检索」按钮） |
| **Agent Inbox 全部已处理** | 展示 `inbox` 线框图标 + 「暂无待审阅的代理修订或审批请求」（零营销文案） |
| **右侧批注面板无待处理批注** | `.drawer-empty-state` 展示 `comment` 图标 + 「当前没有待处理批注」 |
| **Pool / Board 空列 / Archive 空列表** | Pool 顶部始终保留内联捕获栏，下方展示「按 `⌥⇧N` 或在上方输入第一条构想」；Board 空列仅居中显示极轻 `--text-4` 字符 `空` |

#### 2. 加载态与长耗时操作反馈（Loading & Long-Running Tasks）

- **防闪烁延迟阈值（对齐 `04-motion-design.md` §3.4 / §5.8）**：快响应操作（`< 150ms`）不展示骨架屏，避免瞬闪；超过 `150ms`（`--delay-skeleton-show: 150ms`）展示匹配实际几何结构的静默中性骨架占位（树行骨架、正文段落骨架、表格行骨架）。
- **长耗时阻塞与进度反馈**：ZIP 多文件 HTML 产物上传解析、Portable Workspace Bundle Dry-Run 预检与正式导入、全量快照导出、大批量生命周期分诊/归档（`<= 500` 条）必须展示明确进度条或阶段指示（如 `上传中 64% → 校验路径与安全策略…`）及取消按钮，并对触发按钮置入加载禁用态防止并发重复误触。

#### 3. 错误码到 UI 呈现映射表（Canonical Error Surface Matrix）

> **单一规范编码原则**：下表严格对齐 `PRD-00` §4.6 与 `DESIGN-05` §4.1 的规范 `ERR_*` 编码及 HTTP 状态码；客户端 API 适配层（`parseApiError()`）负责将任何子模块历史无前缀别名（如 `ACTIVE_SHARES_EXIST`、`POLICY_VERSION_CONFLICT`）在接入边界单点归一化为下表规范 `ERR_*` 码，UI 组件仅消费规范码。

| 规范错误码（`PRD-00` / `DESIGN-05`） | HTTP 状态码 | UI 呈现容器 | 用户可读提示与恢复动作 |
| :--- | :---: | :--- | :--- |
| `ERR_UNAUTHORIZED` / `ERR_TOKEN_REVOKED` | `401` | 全屏重登模态（保留本地未保存草稿至确认登出前；`401` 失效时按策略清理） | 「登录会话已过期或凭据已吊销，请重新登录以继续同步」+ 重新登录入口 |
| `ERR_TOKEN_SCOPE_DENIED` | `403` | 警示 Toast / 审批说明块 | 「当前凭据无权执行该空间或控制面操作」 |
| `ERR_SPACE_EGRESS_FORBIDDEN` / `ERR_PUBLISH_TARGET_NOT_ALLOWED` | `403` | 右侧面板 `.policy-block` 或警示 Toast | 按 `details.reason` / `policy_field` 精确说明受限策略并提供「查看空间策略」跳转 |
| `ERR_SPACE_MODULE_DISABLED` | `403` | 视图空态提示块 / 警示 Toast | 「当前空间未开启生命周期推进模块」+ 一键「前往空间设置开启」入口 |
| `ERR_SPACE_ARCHIVED_READONLY` / `ERR_NODE_TRASHED` | `403` / `409` | 顶部只读状态横幅 | 明确告知只读原因并提供一键「取消归档」或「从回收站恢复」入口 |
| `ERR_REVISION_CONFLICT` | `409` | `38px` 栏下非模态冲突横幅 + 冲突解决模态框（Markdown 与 HTML 产物分态） | 暂停自动保存、暂存 `IndexedDB`，引导「查看差异并合并 / 保留本地 / 加载最新」（多文件 ZIP 提示覆盖或放弃） |
| `ERR_LIFECYCLE_VERSION_CONFLICT` | `409` | 看板卡片原路回退 + 警示 Toast | 「该推进条目已被其他端或代理更新，已还原位置」+ 一键刷新最新状态 |
| `ERR_POLICY_VERSION_CONFLICT` | `409` | 设置页内联冲突警示条 | 「空间出站策略已被其他会话修改，请刷新最新策略后重新提交」+ `刷新策略` 按钮 |
| `ERR_NODE_CYCLE_DETECTED` | `409` | 拖拽回弹 + 底部警示 Toast | 「无法将文档移入自身或后代子文档」 |
| `ERR_CROSS_SPACE_EGRESS_DOWNGRADE` / `ERR_LIFECYCLE_MIGRATION_REQUIRED` | `409` | 合并式跨空间迁移确认弹窗 | 展示策略降级项、强制吊销分享数与子树（含纯文档根后代及回收站）生命周期映射选项 |
| `ERR_ACTIVE_SHARES_EXIST` / `ERR_ACTIVE_PUBLICATIONS_EXIST` | `409` | 空间策略级联确认弹窗 / 跨空间迁移弹窗 | 列出受影响分享或远端存活发布清单，要求选择 `suspend` / `revoke_all` 或保留一次性下线通道 |
| `ERR_MIGRATION_REQUIRED` | `409` | 原子删除迁移弹窗 | 展示互斥引用分布，自动切入强制目标阶段/类型迁移选择框 |
| `ERR_ROLLBACK_CONFLICT` | `409` | 回滚二次确认 Diff 弹窗 | 展示 `current → target_revision` 完整差异摘要，要求显式确认 `confirm_overwrite_newer` 后执行 |
| `ERR_APPROVAL_INITIATOR_TOKEN_REVOKED` | `409` / `403` | 外发审批高危警告弹窗 | 明确提示发起该审批的 MCP 令牌已被吊销，建议拒绝审批或需显式二次确认 |
| `ERR_PUBLISH_IN_PROGRESS` | `409` | 发布卡片内联状态提示 | 「该发布目标当前存在进行中的投递任务，请等待完成或先取消」 |
| `ERR_SHARE_GONE` / `ERR_BATCH_UNDO_EXPIRED` | `410` | 独立失效页 / 警示 Toast | 分享网关统一展示「该分享链接已失效」（零原因泄露）；批量撤销过期提示「已超过 24 小时可撤销窗口」 |
| `ERR_PAYLOAD_TOO_LARGE` | `413` | 警示 Toast / 上传槽内联错误 | 明确显示当前大小与允许上限（如 `Markdown 正文上限 2 MiB`），引导拆分子文档或转为附件 |
| `ERR_NODE_MAX_DEPTH_EXCEEDED` / `ERR_CROSS_SPACE_PARENT_FORBIDDEN` | `422` | 拖拽回弹 + 底部警示 Toast | 「嵌套层级已达 32 层上限」 / 「父文档必须与当前文档属于同一空间」 |
| `ERR_LAST_STAGE_CANNOT_DELETE` | `422` | 设置页内联禁用提示 | 「每个推进类型至少保留 1 个阶段，如需移除请删除整个类型」 |
| `ERR_ARTIFACT_AMBIGUOUS_ENTRY` / `ERR_ARTIFACT_DISALLOWED_FILE_TYPE` | `422` | 入口选择弹窗 / 违规路径清单弹窗 | 零重传选择入口文件，或逐条列出 `details.rejected_paths` 被拦截的违规文件路径 |
| `ERR_RATE_LIMITED` | `429` | 底部警示 Toast（含倒计时） | 「操作过于频繁，请 `{retry_after}s` 后重试」 |

#### 4. 离线态、SSE 重连与本地草稿安全边界

| 连接状态 | `26px` 状态栏表现 | 行为与安全契约 |
| :--- | :--- | :--- |
| **在线（`connected`）** | 绿色圆点（`--ok-text`）+ 同步健康摘要 | 正常接收 SSE 增量事件与 `BroadcastChannel` 同浏览器多窗口同步 |
| **重连中（`reconnecting`）** | 琥珀圆点（`--warn-text`）+ `连接中断，正在重连…` | 指数退避自动重连并携带 `Last-Event-ID` 增量追赶；若游标过期触发 `sync.full_resync_required` 自动校验已开标签修订号 |
| **离线（`offline`）** | 中性灰点 + `离线模式 · 本地暂存`（或 `strict_private` 禁落盘模式下的琥珀提示 `离线 · 仅内存暂存`） | 常规空间将未同步增量草稿按 `(user_id, space_id, node_id)` 暂存至 `IndexedDB`，恢复在线后携带原 `expected_revision` 自动续传（有冲突进 `409` 合并流）；若 `strict_private` 空间启用 `disable_offline_local_drafts = true`，离线草稿**仅驻留内存不写磁盘**并强提示勿关闭页面；**同步落库成功、用户登出或会话 `401` 失效时立即清除对应 `IndexedDB` 草稿记录** |

---

## 10. 可测试交互验收矩阵（Testable UI/UX Verification Criteria）

| 验收编号 | 覆盖模块 | 可执行验收条件（Given / When / Then） |
| :--- | :--- | :--- |
| **UX-AC-01** | 递归树、触控建子文档与跨空间迁移 | `Given` 聚焦于含 3 层嵌套的 Space（含纯文档父节点携已纳入推进后代），`When` 桌面端点击箭头/标题/悬停 `+`、触控屏点树行尾部 `···` 选「新建子文档」，并将纯文档父节点跨空间移动，`Then` 桌面悬停 `+` 原位覆盖尾部槽不抖动标题宽度；触控端可无悬停新建子文档；纯文档父节点跨空间移动弹出合并迁移框并明确提示受影响后代（含回收站）计数。 |
| **UX-AC-02** | 三模式与语法预检 | `Given` 含 Frontmatter、表格、Mermaid 与公式的已入库文档，`When` 连续切 `Edit → Split → Source → Edit` 无编辑，及在 `Source` 插入未闭合 ```` ```ts ```` 后切 `Edit`，`Then` 前者零置脏且 `SHA-256` 字节一致；后者仅异常段渲染为只读透传保护卡，后续段落不被吞并且提供一键定位第 L 行。 |
| **UX-AC-03** | OCC `409` 与 IME 保护 | `Given` 用户正在 `v10` 编辑且处于中文输入法组合态或已产生本地脏草稿，`When` MCP 将远端推进至 `v11`，`Then` 输入法选词不被打断、本地草稿不被覆盖并自动暂存 `IndexedDB`，弹出非模态冲突横幅与三选一合并弹窗，任选一路径均零数据丢失且保留 `v11` 于不可变历史。 |
| **UX-AC-04** | HTML 产物 UX 与 `409` 冲突 | `Given` 含 2 个顶级 `.html` 的 ZIP 包、内嵌 6 个 HTML 卡片的 Markdown 文档，以及正在并发编辑/替换的单文件与多文件 HTML 产物，`When` 上传该 ZIP、滚动查看 6 张卡片，并分别触发单文件源码与多文件 ZIP `409` 冲突，`Then` 首次 `422` 后免重传选入口完成创建；同屏仅前 5 个沙箱自动运行；单文件 `409` 进入行级源码 Diff 合并弹窗，多文件 ZIP `409` 保留暂存包弹出文件差异覆盖确认框。 |
| **UX-AC-05** | Agent Inbox 审阅闭环 | `Given` 10 分钟内令牌写入 `v13`、人类保存 `v14`、同令牌再写入 `v15`，`When` 打开左侧全局 Inbox、点击 `v15` 并尝试回滚至 `v12`，`Then` `v13` 与 `v15` 强制拆分为两张独立卡；点击 `v15` 自动打开 Diff 与右侧 `288px` 面板；回滚越过 `v14` 触发 `409 ERR_ROLLBACK_CONFLICT` 二次 Diff 确认，确认后非破坏性生成 `v16`。 |
| **UX-AC-06** | 生命周期零侵入与原子迁移 | `Given` 空间开启生命周期且阶段 S1 存在进行中、已归档与回收站共 5 条引用，`When` 新建纯文档检查主画布，随后在设置中删除阶段 S1，`Then` 纯文档零生命周期控件（额外高度 `0px`，无固定二层属性栏）；删除 S1 强制弹出迁移弹窗展示互斥分桶计数，未选目标阶段前禁止提交，确认后单事务迁移且归档恢复零报错。 |
| **UX-AC-07** | 出站策略锁定、内嵌产物授权与级联弹窗 | `Given` `Space A` 禁止公开分享、`Space B` 含内嵌 2 个 `![[artifact_ULID]]` 的文档及 3 条活跃分享且无已启用 `PublishTarget`，`When` 在 `Space B` 开启单节点公开分享仅勾选第 1 个内嵌产物，随后关闭 `Space B` 的 `allow_public_share`，`Then` `Space A` 呈锁定态；`Space B` 分享页仅渲染已勾选的第 1 个内嵌产物，第 2 个呈中性占位卡零标题泄露；关闭策略弹出 `409 ERR_ACTIVE_SHARES_EXIST` 级联确认框二选一 `suspend` / `revoke_all`，确认后 `<= 1s` 返回 `HTTP 410`。 |
| **UX-AC-08** | 快捷键、无障碍与移动端全功能闭环 | `Given` 桌面端纯键盘操作与 `390×844` 移动端 PWA 视口（含 `1024×768` 中屏），`When` 桌面端验证 `⌘K`（选区下仍开命令面板）、`⌘⇧K`（插链）、`⌘⌥1/2/3`（`Alt+1/2/3`）、`⌥⇧T`、`⌥⇧N`、`⌘\`、`⌘S`、`Esc`（编辑态连按不误关停靠右面板），并在移动端无物理键盘完成打开大纲/批注/历史检视抽屉、全局检索、进入设置吊销 MCP 令牌、切换外观与访问回收站，`Then` 全程零浏览器保留键冲突、焦点唯一无双重轮廓、抽屉遮罩（`35`）不遮挡右抽屉（`40`）控件、移动端核心热区均 `>= 44×44px` 且关闭生命周期时底栏保持 4-Tab（第 4 槽回退为设置）。 |
