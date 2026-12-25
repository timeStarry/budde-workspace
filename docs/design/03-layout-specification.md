# 布局与空间几何设计（Layout Specification）

| 文档属性 | 内容 |
| :--- | :--- |
| **文档编号** | `DESIGN-03` |
| **所属产品** | Budde Workspace |
| **架构分层** | `L0–L2` 开源核心界面架构（零私有宿主耦合） |
| **视觉基线** | 精密日光色板（Precision Daylight Palette，浅色/深色语义令牌双模与未来多主题就绪） |
| **关联需求基线** | [`00-master-prd.md`](../prd/00-master-prd.md) · [`01-workspace-and-node-core.md`](../prd/01-workspace-and-node-core.md) · [`02-dual-mode-editor-and-artifacts.md`](../prd/02-dual-mode-editor-and-artifacts.md) · [`03-lifecycle-management.md`](../prd/03-lifecycle-management.md) · [`04-ai-native-and-mcp.md`](../prd/04-ai-native-and-mcp.md) · [`05-sharing-and-external-publishing.md`](../prd/05-sharing-and-external-publishing.md) |
| **关联设计文档** | [`DESIGN.md`](../../DESIGN.md) · [`02-ui-ux-and-interaction.md`](./02-ui-ux-and-interaction.md) · [`04-motion-design.md`](./04-motion-design.md) · [`06-frontend-technical-spec.md`](./06-frontend-technical-spec.md) |

---

## 1. 设计目标、空间几何不变量与跨文档收敛裁决

本规范定义 **Budde Workspace** 从桌面宽屏工作台到移动端渐进式网页应用（Progressive Web App, PWA）的全部结构几何、网格轨道、滚动所有权、深层递归树排版、多视图内容网格、响应式断点与堆叠层级契约。前端实现必须将本文件作为像素度量、溢出规则与视口适配的单一事实来源（Single Source of Truth, SSOT），并与 [`DESIGN.md`](../../DESIGN.md) 语义令牌字典及 [`04-motion-design.md`](./04-motion-design.md) 合成器性能约束保持严格一致。

### 1.1 五项不可违背的布局不变量

1. **固定垂直外框（Chrome）预算上限 `<= 104px`**：桌面端顶部多文档标签栏（`40px`）+ 中区单行紧凑文档栏（`38px`）+ 底部状态栏（`26px`）总计严格锁定为 **`104px`**。严禁在 `38px` 文档栏下方叠加第二层常驻工具栏或常驻 `34px` 生命周期属性条（纯文档垂直额外开销恒为 `0px`；已纳入生命周期节点仅在 `38px` 顶栏内嵌紧凑状态胶囊或在可滚动正文档头内联呈现，绝不侵占固定外框高度）。
2. **对称双停靠导轨与按需检视**：桌面端左右外缘固定配置宽度相等的 **`42px` 对称停靠导轨（Dock Rails）**。左侧单空间递归文档树（默认 `248px`，可调 `200px–360px`）默认展开以提供清晰结构定位；右侧检视面板（v1 固定 `288px`）**默认收起**，由右侧 `42px` 导轨按需唤起，最大化日常写作与阅读的有效画布宽度。
3. **每窗格单一滚动宿主（Single Scroller Per Pane）**：窗口根容器严格锁定视口高度且禁止页面级滚动；每个独立工作区窗格仅允许拥有**一个**纵向滚动宿主，彻底根除嵌套双滚动条、横向页面溢出、窄容器滚动死锁以及 `1280×720` 视口下的导轨底部裁切。
4. **深层递归树视觉有界**：核心数据模型允许通过 `parent_id` 进行最深 `MAX_TREE_DEPTH = 32` 层的「文档下挂文档」无纯文件夹递归嵌套（对齐 `PRD-01` §3.2）；界面层通过 **`14px` 步进垂直导引线 + 1-based 第 7 层起视觉缩进封顶（锁定 `74px`）+ 聚焦子树（Focus Subtree）**机制，确保最深层节点在 Windows 经典滚动条与 `248px` 默认宽度下仍保留 **`>= 85px`** 可读标题净宽。
5. **容器驱动自适应、零重排面板切换与原生顶层（Top Layer）治理**：中心画布内部组件（工具栏渐进收拢、分栏退化、卡片列数）统一响应 `.center-stage` 的**容器查询（Container Query）**；桌面停靠面板切换禁止动画化 `width` / `inline-size`（执行 `0ms` 单帧落位 + 内层 GPU 合成显现）；所有模态对话框与瞬态浮层优先使用浏览器原生 `<dialog>` 与 `popover` 顶层渲染，消除 `z-index` 堆叠上下文冲突。

### 1.2 跨文档收敛裁决备忘（Cross-Document Convergence Decisions）

为消除早期原型、历史需求草图与并行设计文档间的口径分歧，本规范锁定以下全仓唯一收敛裁决，邻接文档及持续集成（Continuous Integration, CI）令牌门禁须以此表为准：

| 争议 / 收敛项 | 全仓唯一权威裁决 | 同步对齐基线与说明 |
| :--- | :--- | :--- |
| **CSS 布局与滚动条令牌命名** | 严格复用 [`DESIGN.md`](../../DESIGN.md) §2.1 既有令牌名（`--h-tabbar`、`--h-doc-bar`、`--h-status-bar`、`--w-dock-rail`、`--w-left-panel`、`--w-left-panel-min/max`、`--w-right-panel`、`--w-doc-stage`、`--w-doc-stage-wide`、`--w-page-frame`、`--h-mobile-header`、`--h-mobile-nav`、`--w-mobile-drawer`、`--scroll-thumb`），严禁在本规范中另起别名或局部覆写 `--scroll-thumb` | 保障 `06-frontend` §5.4 `lint-design-tokens.mjs` 静态门禁零失败；本规范新增的层级令牌 `--z-*` 统一注册入 `shared/tokens/layout.css` 与 `DESIGN.md` |
| **全局响应式四档断点** | 锁定四档闭合区间：**`>= 1280px`**（桌面宽/标屏）、**`1024px–1279px`**（紧凑桌面，右面板转覆层）、**`769px–1023px`**（平板，双侧转互斥覆层）、**`<= 768px`**（移动端 PWA） | 统一替代早期原型与 `DESIGN.md` §4.2 / `04-motion` §4.2 中残留的 `1180px` 单一中屏界线，消除 `1181–1279px` 区间布局与动效脱节 |
| **面板开关零重排契约** | 严禁对 `.left-panel` / `.right-panel` 声明 `transition: width` 或 `transition: inline-size`；桌面停靠态 `0ms` 单帧落位 + `.panel-inner` `var(--dur-panel)`（`180ms`）合成显影；覆层抽屉态纯 `transform: translateX()` 滑入 | 完全对齐 `04-motion-design.md` §4.1–4.2 GPU 合成器红线 |
| **右检视面板宽度与页签枚举** | v1 右面板宽度固定为 `var(--w-right-panel)`（`288px`），不提供右侧拖拽调宽；页签联合类型统一为 `RightInspectorTab = 'toc' \| 'comments' \| 'history' \| 'share' \| 'props' \| 'lifecycle' \| 'artifact_files' \| null` | 与 `DESIGN.md` §2.1、`02-ui-ux` §1.1、`04-motion` §4.2、`06-frontend` §1.3 完全一致，消除 `'files'` / `'bundle_files'` 分裂 |
| **抽屉遮罩与移动端底栏层级** | 强制执行 `--z-mobile-nav (30) < --z-backdrop (35) < --z-drawer-right (40) < --z-drawer-left (45)`；移动端抽屉全高覆盖至视口底边（`inset-block: 0`），作为真正模态抽屉覆盖底栏并对底层全部设 `inert` | 修正 `04-motion` §5.4 历史硬编码 `z-index: 42` 覆盖右抽屉（`40`）的缺陷，并消除移动端 `aria-modal="true"` 语义矛盾 |
| **垂直固定外框零二层栏** | 桌面文档视图严格锁定 `40 + 38 + 26 = 104px`，**不渲染**独立固定 `34px` 生命周期属性栏 | 对齐 `PRD-03` AC-7.1、`DESIGN.md` §7 #5 与收敛原型；替代 `PRD-00` §5.2 与 `06-frontend` §1.3 历史图示 |
| **`26px` 底部状态栏内容** | 左侧保留外部存储同步健康圆点与状态、当前空间出站策略摘要，以及条件显现的模型上下文协议（Model Context Protocol, MCP）状态指示（仅实例开启 MCP 且存在活跃令牌时显现）；右侧保留修订号与保存态、字数/阅读或 Diff 增删行统计 | 兼顾 `PRD-00` §5.2 精简四组约束与收敛原型运维可观测性 |
| **移动端 `52px` 底栏第 4 槽位** | 恒定保持 `4` 列均衡网格：当 `Space.enabled_modules.lifecycle == true` 时第 4 槽为「推进」，关闭时自动映射为「设置」（或全局检索），切换空间时底栏列数与触控坐标不跳变 | 统一 `06-frontend` §5.1.3 行为，避免切空间引发导航栏布局抖动 |

---

## 2. 桌面端 7 区窗口框架 CSS Grid 规范

### 2.1 空间拓扑与 7 区几何映射

Budde Workspace 桌面端由外层 3 行网格（`.window-frame`）嵌套中段 5 列工作台网格（`.workbench-body`）构成完整的 **7 区收敛窗口框架**：

```text
+---------------------------------------------------------------------------------------------------+
| [Zone 1] top-tabbar (40px, 跨全宽: 42px 品牌角标 | 横向可滚动多文档标签条 | ⌘K 检索 / 分享 / 更多)     |
+------+--------------------+-----------------------------------------------+----------------+------+
|Zone 2| [Zone 3]           | [Zone 4a] doc-bar (38px, 非文档视图隐藏)         | [Zone 5]       |Zone 6|
|Left  | left-panel         |   面包屑 + 收藏 + [条件胶囊] | 格式 | 编辑|分栏|源码 | right-panel    |Right |
|Dock  | 默认 248px          +-----------------------------------------------+ 默认关闭 (0px)  |Dock  |
|Rail  | (可调 200px–360px) | [Zone 4b] workspace-main (flex: 1, 唯一主滚动)  | 展开固定 288px  |Rail  |
|42px  |                    |                                               |                |42px  |
|      | 38px 面板头(空间切换) |   标准阅读列宽 800px (左右 52px 留白含 -40px 槽) | 38px 面板头     |      |
| 树    | [条件目录过滤栏]     |   宽屏 / Split 分栏 1160px                    | 独立滚动体:     | 大纲  |
| 开始  | 纯递归文档树        |   非文档视图页框 1040px                        | 大纲/批注/历史/ | 批注  |
| 动态  | (独立纵向滚动)      |                                               | 分享/属性/周期/ | 历史  |
| 推进* |                    |                                               | 产物文件        | 分享  |
| ---  |                    |                                               |                | ---  |
| 外观  |                    |                                               |                | 属性  |
| 设置  |                    |                                               |                |      |
+------+--------------------+-----------------------------------------------+----------------+------+
| [Zone 7] status-bar (26px, 跨全宽: 同步健康 · 空间出站策略 · [MCP*] | 修订号 · 保存态 · 字数/Diff)    |
+---------------------------------------------------------------------------------------------------+
(* 注: 推进管理入口受 Space.enabled_modules.lifecycle 控制显隐; 左面板头 / 中区文档栏 / 右面板头统一 38px 齐平)
```

```mermaid
flowchart TD
    WF["window-frame (display: grid; rows: var(--h-tabbar) minmax(0, 1fr) var(--h-status-bar); block-size: var(--vv-height))"]
    Z1["Zone 1: top-tabbar (40px)"]
    WB["workbench-body (display: grid; cols: var(--w-dock-rail) auto minmax(0, 1fr) auto var(--w-dock-rail))"]
    Z7["Zone 7: status-bar (26px)"]

    Z2["Zone 2: dock-rail.is-left (42px)"]
    Z3["Zone 3: left-panel (closed: display none / open: 200px-360px, default 248px)"]
    Z4["Zone 4: center-stage (minmax(0, 1fr), container: stage / inline-size)"]
    Z5["Zone 5: right-panel (closed default: display none / open: fixed 288px)"]
    Z6["Zone 6: dock-rail.is-right (42px)"]

    Z4A["Zone 4a: doc-bar (38px desktop / 44px mobile, doc view only)"]
    Z4B["Zone 4b: workspace-main (flex: 1; min-block-size: 0; overflow-y: auto)"]

    WF --> Z1
    WF --> WB
    WF --> Z7
    WB --> Z2
    WB --> Z3
    WB --> Z4
    WB --> Z5
    WB --> Z6
    Z4 --> Z4A
    Z4 --> Z4B
```

### 2.2 七区精确几何与职责规格表

| 编号 | 区域类名 / 角色 | 默认尺寸（权威令牌） | 尺寸约束与持久化 | 对齐与边界细则 | 承载内容（对齐 `PRD-00`–`PRD-05`） |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **Zone 1** | `.top-tabbar` (`<header>`) | 高 `var(--h-tabbar)`（`40px`），宽 `100%` | 桌面/平板固定 `40px`；移动端 `<= 768px` 切换 `var(--h-mobile-header)`（`44px`） | 底边 `1px solid var(--border)`；左端 `.brand-corner` 宽 `42px` 与左导轨垂直边线严格对齐 | 品牌角标、多文档横向标签条 `.tabs-strip`（单标签 `33px` 高、`min-inline-size: 96px`、`max-inline-size: 210px`，激活态下沉 `-1px` 融入画布背景 `--bg-canvas`）、新建顶层文档 `+` 按钮、右侧 `26px` `⌘K` 全局检索触发片、主分享状态按钮与更多菜单 |
| **Zone 2** | `.dock-rail.is-left` (`<nav>`) | 宽 `var(--w-dock-rail)`（`42px`），高 `100%` | 固定 `42px`，不可拖拽 | 右边 `1px solid var(--border)`；背景 `--bg-dock`；上下内边距 `8px 0 10px`；图标按钮 `32px × 32px`，间距 `4px`，激活态左侧 `-5px` 绘制 `2.5px` 垂直强调条 | 文档目录树开关、开始（Home）、动态与审阅（Agent Inbox，带未读数字角标）、推进管理（仅 `Space.enabled_modules.lifecycle == true` 显示，待复盘时静默 `6px` 琥珀点）、回收站入口；底部经 `.dock-spacer` 推底承载分割线、深浅色切换、工作台设置 |
| **Zone 3** | `.left-panel` (`<aside>`) | 展开宽 `var(--w-left-panel)`（`248px`），收起 `display: none` | 拖拽区间 **`200px–360px`**（`--w-left-panel-min/max`），按设备持久化至本地存储 | 展开态右边 `1px solid var(--border)`；内部 `.panel-inner` 承载 `overflow: hidden` 与 `contain: layout style paint`；外框 `0ms` 单帧落位（严禁 `transition: inline-size`），内层 `.panel-inner` 执行 `var(--dur-panel)` 合成显影；`.panel-head` 固定高 `38px` 与 `doc-bar` / `right-panel-head` 三段水平基线齐平 | 顶部单空间切换器（语义色点 + 空间名 + 私有锁定徽标）、目录过滤开关、新建内容菜单（当前文档下新建子文档 / 顶层 Markdown / 子 HTML 产物 / 快速捕获）、收起按钮；可选 `41px` 目录过滤框；独立滚动的纯递归文档树 `.tree-scroll` |
| **Zone 4** | `.center-stage` | 宽 `minmax(0, 1fr)`，高 `100%` | 桌面停靠态硬保护净宽 **`>= 420px`** | 声明 `container: stage / inline-size` 驱动内部视图与 `.doc-bar` 三级渐进收拢；背景 `--bg-canvas`；垂直 Flex 布局 | **Zone 4a `.doc-bar`**（桌面 `38px` / 移动 `44px`，仅文档/HTML 产物视图显示）：左区祖先面包屑 + 收藏 + 条件 `24px` 生命周期胶囊；中区格式快捷按钮（按容器宽度渐进折叠）；右区模式分段开关（`编辑 \| 分栏 \| 源码`）与 Diff/提案胶囊。<br>**Zone 4b `.workspace-main`**（`<main>`）：唯一主纵向滚动画布 |
| **Zone 5** | `.right-panel` (`<aside>`) | **默认收起（`display: none`）**；展开固定 `var(--w-right-panel)`（`288px`） | v1 桌面停靠态固定 `288px`（不提供右侧拖拽手柄）；仅桌面 `>= 1280px` 记忆展开页签 | 展开态左边 `1px solid var(--border)`；外框 `0ms` 单帧落位 + 内层 `.panel-inner` `var(--dur-panel)` 合成显影；`.right-panel-head` 固定高 `38px`；`<= 1279px` 自动转为右侧覆层抽屉 | 当前文档专属检视面板（`RightInspectorTab`）：目录大纲（`toc`）、批注与 Agent 审阅线程（`comments`）、历史版本与 Diff 入口（`history`）、单节点只读公开分享与外部发布目标（`share`）、节点属性/父子层级/反向链接（`props`）、可选生命周期详细表单（`lifecycle`）及多文件 HTML 产物只读文件浏览器（`artifact_files`） |
| **Zone 6** | `.dock-rail.is-right` (`<nav>`) | 宽 `var(--w-dock-rail)`（`42px`），高 `100%` | 固定 `42px`，与左导轨几何对称 | 左边 `1px solid var(--border)`；激活态右侧 `-5px` 绘制 `2.5px` 垂直强调条；非文档视图禁用并降透明度至 `0.35` | 互斥控制 Zone 5 展开页签：大纲、批注与审阅（带未解决计数角标）、历史版本、分享与外发、分割线、属性与反向链接（按需叠加生命周期/产物文件树槽位） |
| **Zone 7** | `.status-bar` (`<footer>`) | 高 `var(--h-status-bar)`（`26px`），宽 `100%` | 桌面/平板固定 `26px`；移动端 `<= 768px` 隐藏 | 顶边 `1px solid var(--border)`；背景 `--bg-dock`；左右内边距 `12px`，字号 `11.5px`，数字启用 `tabular-nums` | 左侧：外部存储同步健康圆点与状态、当前空间出站策略摘要（如 `允许受控分享` / `外发已锁定`）、条件显示的 MCP 状态标识；右侧：当前修订号与保存态、字数/阅读统计或 Diff 行增删统计 |

### 2.3 垂直与水平像素预算核验

#### 垂直固定外框（Chrome）预算（桌面硬上限 `<= 104px`）

| 视图类型 | 顶部栏 | 文档操作栏 | 底部栏 | 固定 Chrome 合计 | `1280×720` 画布净高（占比） | `1440×900` 画布净高（占比） |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| **桌面文档 / HTML 产物视图（纯文档或已纳入推进）** | `40px` | `38px` | `26px` | **`104px`** | `616px`（`85.6%`） | `796px`（`88.4%`） |
| **桌面非文档视图（Home / Inbox / Lifecycle / Settings）** | `40px` | `0px`（隐藏） | `26px` | **`66px`** | `654px`（`90.8%`） | `834px`（`92.7%`） |
| **移动端 PWA（`<= 768px`，无软键盘）** | `44px` | `44px`（仅文档态，达标 `44px` 触控热区） | `52px + safe-area` | `140px + safe-area`（文档）/ `96px + safe-area`（列表） | `390×844`（`safe-area=34px`）净高 `670px`（`79.4%`） | — |

#### 水平净宽分配与动态宽度夹紧（Width Clamping）

| 视口宽度 | 左导轨 | 左树面板（默认 / 极值） | 右检视面板（模式） | 右导轨 | `center-stage` 净宽 | 画布自适应响应 |
| :--- | :---: | :---: | :---: | :---: | :---: | :--- |
| **`1440px`**（单开左树） | `42px` | `248px`（停靠） | `0px`（默认闭） | `42px` | **`1108px`** | 完整容纳 `800px` 标准页宽及宽屏/分栏视图，`doc-bar` 全展开 |
| **`1440px`**（双面板齐开） | `42px` | `248px`（停靠） | `288px`（停靠） | `42px` | **`820px`** | 完整容纳 `800px` 标准页宽与 `Split` 双栏下限（`>= 820px`）；`< 960px` 收拢 `doc-bar` 格式按钮为 `格式 ▾` |
| **`1280px`**（单开左树） | `42px` | `248px`（停靠） | `0px`（默认闭） | `42px` | **`948px`** | 完整容纳 `800px` 标准页宽与 `Split` 双栏；`< 960px` 收拢 `doc-bar` 格式按钮为 `格式 ▾` |
| **`1280px`**（双面板齐开 · 默认左宽） | `42px` | `248px`（停靠） | `288px`（停靠） | `42px` | **`660px`** | 满足 `>= 420px` 硬下限；`Split` 原子切换为单列堆叠并恢复 `.workspace-main` 唯一滚动（零死锁） |
| **`1280px`**（双面板齐开 · 左树最大 `360px`） | `42px` | `360px`（停靠上限） | `288px`（停靠） | `42px` | **`548px`** | 满足 `>= 420px` 硬下限；命中 `@container stage (inline-size < 640px)` 启用 `.doc-bar` 二级收拢 |
| **`1024px`**（紧凑桌面） | `42px` | `248px`（停靠） | `288px`（**覆层抽屉**） | `42px` | **`692px`**（不受右面板挤压） | 右面板转为覆层抽屉不推挤画布，确保编辑区宽裕 |
| **`769px`**（平板竖屏） | `42px` | `264px`（**覆层抽屉**） | `288px`（**覆层抽屉**） | `42px` | **`685px`**（双侧覆层互斥） | 仅常驻双侧导轨，画布始终 `>= 685px` |

### 2.4 核心 CSS Grid 骨架、无裁剪分隔手柄与零重排面板实现

> **视口单位与令牌权威性规范**：顶层框架使用 `block-size: var(--vv-height, 100dvh); inline-size: 100%;` 替代 `width: 100vw`，杜绝经典滚动条计入视口宽引发的横向溢出；全部布局常量直接消费 [`DESIGN.md`](../../DESIGN.md) §2.1 定义的权威令牌（如 `--h-tabbar`、`--w-dock-rail`、`--w-left-panel`），绝不重复发明别名。

```css
/* 运行时动态几何与堆叠层级扩展令牌（补充注册至 shared/tokens/layout.css） */
:root {
  --safe-bottom: env(safe-area-inset-bottom, 0px);
  --safe-left: env(safe-area-inset-left, 0px);
  --safe-right: env(safe-area-inset-right, 0px);
  --vv-height: 100dvh;

  /* 统一 Z-Index 标尺令牌（与第 7 节严格一一对应） */
  --z-base: 0;
  --z-sticky: 10;
  --z-resizer: 20;
  --z-dock: 25;
  --z-mobile-nav: 30;
  --z-backdrop: 35;
  --z-drawer-right: 40;
  --z-drawer-left: 45;
  --z-dropdown: 60;
  --z-floating: 70;
  --z-toast: 90;
}

/* 7 区桌面主框架 */
.window-frame {
  display: grid;
  grid-template-rows: var(--h-tabbar) minmax(0, 1fr) var(--h-status-bar);
  block-size: var(--vv-height, 100dvh);
  inline-size: 100%;
  overflow: clip;
}

.workbench-body {
  display: grid;
  grid-template-columns:
    var(--w-dock-rail)
    auto
    minmax(0, 1fr)
    auto
    var(--w-dock-rail);
  grid-template-areas: "left-dock left-panel center right-panel right-dock";
  min-block-size: 0;
  min-inline-size: 0;
  block-size: 100%;
  overflow: clip;
}

/* 显式区域归属：防止面板 display: none 或转为 position: fixed 覆层时触发 Grid 自动排布错列 */
.dock-rail.is-left  { grid-area: left-dock; }
.left-panel         { grid-area: left-panel; }
.center-stage       { grid-area: center; }
.right-panel        { grid-area: right-panel; }
.dock-rail.is-right { grid-area: right-dock; }

/* 左右停靠面板外框：严禁对 width / inline-size 设置 transition（对齐 DESIGN-04 §4.2） */
.left-panel,
.right-panel {
  display: none;
  position: relative;
  min-block-size: 0;
  block-size: 100%;
  /* 外框保持 overflow: visible，确保跨边界 7px .pane-resizer 热区与高亮线不被裁剪 */
  overflow: visible;
  background: var(--bg-panel);
}

.left-panel.is-open {
  display: flex;
  inline-size: clamp(var(--w-left-panel-min), var(--left-panel-width, var(--w-left-panel)), var(--w-left-panel-max));
  border-inline-end: 1px solid var(--border);
}

.right-panel.is-open {
  display: flex;
  inline-size: var(--w-right-panel);
  border-inline-start: 1px solid var(--border);
}

/* 面板内容裁剪与合成显影边界：overflow: hidden 与 containment 严格收敛在 .panel-inner */
.panel-inner {
  inline-size: 100%;
  block-size: 100%;
  min-block-size: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  contain: layout style paint;
}

/* 桌面停靠态展开：外框 0ms 瞬时落位，仅内层执行纯 GPU 合成显影，零正文连续重排 */
@media (min-width: 1280px) and (prefers-reduced-motion: no-preference) {
  .left-panel.is-open > .panel-inner {
    animation: budde-panel-reveal-left var(--dur-panel) var(--ease-out) both;
  }
  .right-panel.is-open > .panel-inner {
    animation: budde-panel-reveal-right var(--dur-panel) var(--ease-out) both;
  }
}

@media (min-width: 1024px) and (max-width: 1279px) and (prefers-reduced-motion: no-preference) {
  .left-panel.is-open > .panel-inner {
    animation: budde-panel-reveal-left var(--dur-panel) var(--ease-out) both;
  }
}

@keyframes budde-panel-reveal-left {
  from { opacity: 0; transform: translateX(-8px); }
  to   { opacity: 1; transform: translateX(0); }
}

@keyframes budde-panel-reveal-right {
  from { opacity: 0; transform: translateX(8px); }
  to   { opacity: 1; transform: translateX(0); }
}

/* 拖拽调宽期间抑制文本选区，保持 1:1 实时跟手 */
.workbench-body.is-resizing {
  user-select: none;
  cursor: col-resize;
}

.center-stage {
  container: stage / inline-size;
  display: flex;
  flex-direction: column;
  min-inline-size: 0;
  min-block-size: 0;
  block-size: 100%;
  background: var(--bg-canvas);
  overflow: clip;
}

/* 左侧面板拖拽分隔手柄：视觉 2px 高亮线，跨面板与画布双侧完整 7px 指针热区（零裁剪） */
.pane-resizer {
  position: absolute;
  inset-block: 0;
  inset-inline-end: -4px;
  inline-size: 7px;
  cursor: col-resize;
  z-index: var(--z-resizer);
  touch-action: none;
}
.pane-resizer::after {
  content: "";
  position: absolute;
  inset-block: 0;
  inset-inline-start: 3px;
  inline-size: 2px;
  background-color: transparent;
  transition: background-color var(--dur-micro) var(--ease-out);
}
.pane-resizer:hover::after,
.pane-resizer:focus-visible::after,
.pane-resizer[data-dragging="true"]::after {
  background-color: var(--accent);
}

/* 面板收起态或进入覆层抽屉断点时彻底移除分隔手柄，消除不可见焦点陷阱 */
.left-panel:not(.is-open) > .pane-resizer,
.pane-resizer[hidden] {
  display: none;
}
```

#### 面板宽度持久化、联动重算与键盘无障碍 TypeScript 接口

```ts
export type RightInspectorTab =
  | 'toc'
  | 'comments'
  | 'history'
  | 'share'
  | 'props'
  | 'lifecycle'
  | 'artifact_files'
  | null;

export interface WorkspaceLayoutPrefs {
  schemaVersion: 1;
  leftPanelOpen: boolean;
  /** 合法区间 [200, 360]，默认 248 */
  leftPanelWidth: number;
  /** 默认 null（关闭）；仅桌面 >= 1280px 记忆展开态 */
  rightPanelTab: RightInspectorTab;
  /** Split 模式左栏占比 [0.30, 0.70]，默认 0.50 */
  splitEditorRatio: number;
  /** 文档宽屏开关 */
  widePage: boolean;
}

export const LAYOUT_BOUNDS = {
  LEFT_MIN: 200,
  LEFT_DEFAULT: 248,
  LEFT_MAX: 360,
  RIGHT_FIXED: 288,
  CENTER_MIN_DOCKED: 420,
  DOCK_RAIL_W: 42,
  BREAKPOINT_DESKTOP: 1280,
  BREAKPOINT_COMPACT: 1024,
  BREAKPOINT_MOBILE: 768,
} as const;

export interface ReconciledDockedLayout {
  leftDockedWidth: number;
  rightDockedWidth: number;
  /** 若受极窄停靠窗口或缩放影响导致停靠态无法满足 >= 420px，将右面板自动降级为覆层 */
  forceRightOverlay: boolean;
  centerStageWidth: number;
}

/**
 * 视口缩放、初始化水合与拖拽联合夹紧算法：
 * 在任意停靠组合下严格保证 center-stage >= 420px。
 */
export function reconcileDockedPaneWidths(
  viewportWidth: number,
  leftOpen: boolean,
  leftRequestedWidth: number,
  rightOpen: boolean,
  rightWidth: number = LAYOUT_BOUNDS.RIGHT_FIXED
): ReconciledDockedLayout {
  const usableWidth = viewportWidth - LAYOUT_BOUNDS.DOCK_RAIL_W * 2;
  const isRightOverlayBreakpoint = viewportWidth < LAYOUT_BOUNDS.BREAKPOINT_DESKTOP;
  const isLeftOverlayBreakpoint = viewportWidth < LAYOUT_BOUNDS.BREAKPOINT_COMPACT;

  let leftDockedWidth = 0;
  let rightDockedWidth = 0;
  let forceRightOverlay = isRightOverlayBreakpoint;

  if (!isLeftOverlayBreakpoint && leftOpen) {
    leftDockedWidth = Math.round(
      Math.min(Math.max(leftRequestedWidth, LAYOUT_BOUNDS.LEFT_MIN), LAYOUT_BOUNDS.LEFT_MAX)
    );
  }
  if (!forceRightOverlay && rightOpen) {
    rightDockedWidth = rightWidth;
  }

  // 若双停靠合计挤压中心画布低于 420px，优先压缩可调左面板至 200px 下限
  if (usableWidth - leftDockedWidth - rightDockedWidth < LAYOUT_BOUNDS.CENTER_MIN_DOCKED) {
    if (leftDockedWidth > 0) {
      const maxAllowedLeft = usableWidth - rightDockedWidth - LAYOUT_BOUNDS.CENTER_MIN_DOCKED;
      leftDockedWidth = Math.max(LAYOUT_BOUNDS.LEFT_MIN, Math.min(leftDockedWidth, Math.round(maxAllowedLeft)));
    }
  }

  // 若压缩左面板后仍不足 420px（例如浏览器高倍率缩放），自动将右面板降级为覆层抽屉
  if (rightDockedWidth > 0 && usableWidth - leftDockedWidth - rightDockedWidth < LAYOUT_BOUNDS.CENTER_MIN_DOCKED) {
    rightDockedWidth = 0;
    forceRightOverlay = true;
  }

  return {
    leftDockedWidth,
    rightDockedWidth,
    forceRightOverlay,
    centerStageWidth: Math.max(0, usableWidth - leftDockedWidth - rightDockedWidth),
  };
}
```

- **分隔手柄无障碍与收起态焦点防护**：
  - `.pane-resizer` 仅在左面板处于桌面/紧凑桌面**展开停靠态**（`>= 1024px && leftPanelOpen`）时挂载可见；收起态或覆层断点下同步设置 `hidden` 属性，并对收起态 `.left-panel` / `.right-panel` 施加 `inert`，彻底消除不可见元素进入键盘 `Tab` 序列的焦点陷阱。
  - 展开态 `.pane-resizer` 标注 `role="separator"`、`aria-orientation="vertical"`、`aria-controls="left-panel"`、`aria-valuemin="200"`、`aria-valuemax="360"`、`aria-valuenow` 及 `tabindex="0"`；支持 `ArrowLeft` / `ArrowRight` 按 `16px` 步进调节、`Home` / `End` 跳至最小/最大边界、双击指针或按 `Enter` 复位至默认 `248px`。

---

## 3. 滚动所有权与溢出不变量（Scroll Ownership & Overflow Invariants）

### 3.1 单一滚动宿主注册表（Authorized Scroll Hosts）

为了根除嵌套双滚动条、滚轮事件错乱与焦点跳动，系统严格限制全页面仅存在以下 **5 类受控滚动宿主**；其余所有结构容器（`html`、`body`、`.window-frame`、`.workbench-body`、`.center-stage`、`.left-panel`、`.right-panel`、`.panel-inner`）均严禁出现独立滚动条。

| 滚动宿主选择器 | 滚动轴向 | 滚动条策略 | 滚动链隔离 | 约束与禁止项 |
| :--- | :--- | :--- | :--- | :--- |
| **1. `.tabs-strip`** | 仅水平 `overflow-x: auto; overflow-y: hidden` | `scrollbar-width: none`（支持滚轮转横向与溢出下拉菜单） | `overscroll-behavior-x: contain` | 严禁折行；单标签 `flex-shrink: 0` |
| **2. `.dock-rail.is-left` / `.is-right`** | 仅极端矮屏兜底 `overflow-y: auto; overflow-x: hidden` | `scrollbar-width: none` | `overscroll-behavior-y: contain` | 在 `height >= 400px`（含 `1280×720`）时内容总高远小于容器高，**0 滚动、0 底部裁切** |
| **3. `.tree-scroll`** | 仅纵向 `overflow-y: auto; overflow-x: hidden` | 定制细滚动条（`.scroller`）+ `scrollbar-gutter: stable` | `overscroll-behavior: contain` | 虚拟滚动列表直接挂载于此宿主；严禁子节点再出现内部滚动 |
| **4. `.workspace-main`** | 仅纵向 `overflow-y: auto; overflow-x: hidden`（宽屏 `Split` 宿主下移规则见 §3.2） | 定制细滚动条（`.scroller`） | `overscroll-behavior: contain` | 唯一主内容纵向滚动宿主；内部仅允许代码块（`.code-block`）、宽表格（`.doc-table-wrap`）、超 4 列看板泳道（`.board-lane-track`）执行局部**水平**滚动（`overflow-x: auto; overflow-y: visible`） |
| **5. `.right-panel-body`** | 仅纵向 `overflow-y: auto; overflow-x: hidden` | 定制细滚动条（`.scroller`）+ `scrollbar-gutter: stable` | `overscroll-behavior: contain` | 面板内大纲、批注、历史版本、分享卡片、产物文件树自然流纵向延展，严禁内部再嵌套固定高度纵向滚动盒子 |

> **模态与浮层滚动隔离豁免**：位于原生 Top Layer 的 `<dialog>` 内部列表（如命令面板 `.cmd-list` `max-block-size: min(320px, 50dvh)`）及弹出下拉菜单拥有独立纵向滚动，同时必须在 `dialog:modal` 与 `dialog::backdrop` 上施加 `overscroll-behavior: contain`（且 `dialog::backdrop` 附加 `overflow: hidden`），彻底阻断背景滚动链穿透。

### 3.2 `Split` 双栏模式防双滚动条与防死锁原子契约

在 `Edit | Split | Source` 的 `Split` 模式下，为了同时满足「零嵌套双滚动条」、「左右源码/预览双向行号同步滚动」（对齐 `PRD-02` §3.1）以及「`1280×720` 展开右侧面板自动退化时绝不触发纵向滚动死锁」，所有滚动所有权切换必须**原子绑定到同一个 `@container stage (inline-size >= 820px)` 容器查询**：

- **默认与窄容器态（`@container stage (inline-size < 820px)`，含 `1280×720` 双面板齐开时的 `660px` 画布与移动端）**：
  - `.workspace-main`（无论是否携带 `.is-split-host` 类）始终保持 **`overflow-y: auto; overflow-x: hidden;`**；
  - `.split-editor` 退化为单列上下堆叠（`block-size: auto`），`.split-pane-src` 与 `.split-pane-preview` 均为 `overflow-y: visible`，随 `.workspace-main` 单一主滚动自然延展。
- **宽容器双栏态（仅在 `@container stage (inline-size >= 820px)` 内生效）**：
  - `.workspace-main.is-split-host` 原子切换为 `overflow: hidden; display: flex; flex-direction: column;`；
  - `.split-editor` 填满 `flex: 1; min-block-size: 0;`，并将纵向滚动所有权原子下放给并列同级的 `.split-pane-src` 与 `.split-pane-preview`（两者均 `overflow-y: auto; overscroll-behavior: contain; scrollbar-gutter: stable;`），经 `120ms` 滚动源锁驱动行号插值同步。
- **数学证明**：由于祖先取消滚动与双子列启用滚动严格位于同一条 `@container stage (inline-size >= 820px)` 规则块中，容器宽度跨过 `820px` 阈值（如在 `1280×720` 展开或关闭右侧检视面板）时发生同步原子翻转，**在任意像素宽度下纵向滚动层数严格等于 `1`，绝不会出现双滚动条或零滚动死锁**。

### 3.3 `1280×720` 停靠导轨零底部裁切验证

以最低桌面标准视口 **`1280×720`** 进行最坏情况（最满槽位，含全部 Flex `gap: 4px` 精确计数）静态高度核算：

- **停靠导轨可用净高**：`720px`（视口高）`- 40px`（`top-tabbar`）`- 26px`（`status-bar`）= **`654px`**。
- **左停靠导轨最大内容高度（共 `9` 个 Flex 子项 → `8` 处 `4px` 间距）**：
  - 上下内边距：`8px + 10px = 18px`
  - 顶部功能按钮（最多 `5` 枚：文档树 / 开始 / 动态 / 推进 / 回收站）：`5 × 32px = 160px`
  - 弹性间隔器下限 `.dock-spacer { flex: 1; min-block-size: 8px; }`：`8px`
  - 分割线 `.dock-sep`（`1px` 高 + 上下各 `4px` 外边距）：`9px`
  - 底部固定按钮（最多 `2` 枚：外观切换 / 工作台设置）：`2 × 32px = 64px`
  - Flex `gap` 合计（`9 - 1 = 8` 处）：`8 × 4px = 32px`
  - **总需高度** = `18 + 160 + 8 + 9 + 64 + 32 = 291px`（剩余垂直余量 **`363px`**，安全裕度 **`55.5%`**）。
- **右停靠导轨最大内容高度（共 `8` 个 Flex 子项：最多 `7` 枚检查器按钮 + `1` 条分割线 → `7` 处 `4px` 间距）**：
  - `18 + 7 × 32 + 9 + 7 × 4 = 279px`（剩余垂直余量 **`375px`**，安全裕度 **`57.3%`**）。
- **结论**：在 `1280×720` 下双侧导轨均具有超过 `55%` 的安全余量，且所有 `.dock-btn` 显式声明 `flex-shrink: 0`，**绝不发生按钮压缩或底部裁切**；即使桌面窗口被用户极端拉矮至 `< 360px`，导轨自身具备 `overflow-y: auto` 兜底滚动，确保底部设置按钮始终可达。

### 3.4 跨浏览器定制滚动条标准实现（严格复用 `DESIGN.md` 令牌）

遵循现代 CSS 滚动条标准（优先采用 Baseline 标准属性 `scrollbar-width` 与 `scrollbar-color`，通过 `@supports not (scrollbar-color: auto)` 精准隔离 WebKit 降级规则）。本规范**直接消费** [`DESIGN.md`](../../DESIGN.md) §2.1 注册的唯一 `--scroll-thumb` 令牌，严禁局部覆写色值或私造未注册滚动条令牌（高对比度偏好由 `DESIGN.md` 令牌层统一维护）：

```css
.scroller {
  scrollbar-width: thin;
  scrollbar-color: var(--scroll-thumb) transparent;
  overscroll-behavior: contain;
}

@supports not (scrollbar-color: auto) {
  .scroller {
    /* 必须重置为 auto，避免支持 scrollbar-width 但不支持 scrollbar-color 的引擎屏蔽 ::-webkit-scrollbar */
    scrollbar-width: auto;
  }
  .scroller::-webkit-scrollbar {
    width: 6px;
    height: 6px;
  }
  .scroller::-webkit-scrollbar-track {
    background: transparent;
  }
  .scroller::-webkit-scrollbar-thumb {
    background: var(--scroll-thumb);
    border-radius: var(--r-full);
  }
}
```

---

## 4. 递归文档树深层嵌套布局规则（Recursive Tree Deep-Nesting）

Budde Workspace 取消刚性文件夹容器，支持任意 `markdown` 与 `html_artifact` 节点通过 `parent_id` 向下递归嵌套至写路径上限 `MAX_TREE_DEPTH = 32`（`PRD-01` §3.2）。为了在默认 `248px` 的单空间目录面板内（含 Windows 经典非浮层滚动条场景）兼顾层次清晰度与深层标题可读性，定义以下精确几何契约。

### 4.1 缩进几何公式、第 7 层封顶口径与聚焦子树起算规则

令空间顶层根文档的 0-based 逻辑深度为 `depth = 0`（对应 1-based 层级 `level = depth + 1`）：

- **基础行内边距**：`base_pad = 4px`
- **单层缩进步长**：`indent_step = 14px`（对齐 `PRD-01` §3.2 与 `02-ui-ux` §2.2）
- **最大视觉缩进阶梯**：`MAX_VISUAL_DEPTH = 5`：
  - **1-based 第 1 层至第 6 层（`relative_depth = 0..5`）**逐级递增 `14px` 缩进（`4, 18, 32, 46, 60, 74px`）；
  - **1-based 第 7 层及以上（`relative_depth >= 6`，即 `level >= 7`，挂载 `data-capped="true"`）**统一视觉缩进封顶于 **`4 + 5 × 14 = 74px`**，在第 5 根引导线槽位切换为垂直虚线引导，并在尾部单槽呈现紧凑深度微标 `L{level}`（如 `L7`、`L12`）。
- **聚焦子树（Focus Subtree）零浪费起算规则**：
  - 当用户对某节点 `F`（逻辑深度 `focus_root_depth`）触发「聚焦此子树」时，`F` 本身提升至 `.tree-scroll` 上方的 `30px` `.tree-focus-bar` 中展示，**不再在 `.tree-scroll` 列表内重复渲染**；
  - 因此 `F` 的直接子节点从 `relative_depth = 0`（左缩进 `4px`）重新起算，公式统一为：

$$\text{relative\_depth} = \begin{cases} \text{depth}, & \text{未启用聚焦子树} \\ \max(0,\; \text{depth} - (\text{focus\_root\_depth} + 1)), & \text{启用聚焦子树于 } F \end{cases}$$

$$\text{indent\_px} = 4 + \min(\text{relative\_depth},\; 5) \times 14$$

```text
248px left-panel (内边距左 6px + 右 4px + Windows thin 滚动条最坏 10px -> 行有效总宽 228px)
|<------------------------------ 228px ------------------------------>|
L1 (d=0, +0px):  [v] [doc] Budde Workspace 架构总览               3
L2 (d=1, +14px):  | [v] [doc] 公开分享网关与空间外发策略设计        2
L3 (d=2, +28px):  |  | [·] [html] search-benchmark.html
L4 (d=3, +42px):  |  |  | [v] [doc] 压测口径说明文档               1
L5 (d=4, +56px):  |  |  |  | [v] [doc] PostgreSQL 参数基线         1
L6 (d=5, +70px):  |  |  |  |  | [v] [doc] 连接池调优记录           1   <-- 正常缩进末层 (74px)
L7 (d=6, +70px):  |  |  |  |  ┆ [·] [doc] 生产超时排查纪要…       L7   <-- 封顶 (74px) + 虚线导引 + L7 单槽
                                                                 [+]* (* 悬停时原位隐去尾部元信息并显现 22px +)
```

#### `248px` 面板最深层标题净宽核算（按 Windows 经典滚动条最坏口径）

| 节点行组成要素 | 占用宽度 | 精确说明 |
| :--- | :---: | :--- |
| `.tree-scroll` 左右内边距（`6px + 4px`）+ Windows `thin` 滚动条实测最坏预留（`10px`） | `20px` | `248 - 20 = 228px` 单行净宽（macOS 浮层滚动条下为 `238px`） |
| 最大封顶左内边距（`relative_depth >= 6`，即 `L7..L32`） | `4 + 70 = 74px` | 由 `::before` 独立层绘制 `1px solid var(--border)` 垂直实线；`[data-capped="true"]::after` 在第 5 槽位覆写为垂直虚线 |
| 行右内边距 `padding-inline-end` | `4px` | 尾部安全留白 |
| 折叠箭头槽 `.tree-chev-btn` / 叶节点圆点槽 | `18px` | 固定宽，保证同层文档图标严格垂直对齐 |
| 行内 Flex 间隙（`3` 子项 → `2 × 2px`） | `4px` | `.tree-chev-btn` / `.tree-row-btn` / `.tree-tail-slot` 间距 |
| 节点类型图标 `.tree-doc-ic`（`15px`）+ 图标与标题间距（`5px`） | `20px` | 生命周期点与未审 Agent 活动点作为 `5px` 角标点附着于图标右上角，不横向抢占标题宽度 |
| **尾部单槽预算 `.tree-tail-slot`（严格 `max-inline-size: 22px`）** | **`<= 22px`** | **严格单槽优先级**：超深层（`L7+`）仅展示紧凑 `L{N}` 深度徽标（`<= 22px`，子文档数迁入悬停 Tooltip）；`L1–L6` 仅展示直接子文档数。行悬停/聚焦时 `.tree-tail-meta` 淡出至 `opacity: 0`，`22×22px` 的 `.tree-hover-plus` 精确原位替换，**零重叠、零标题宽度跳动** |
| **剩余 `.tree-label` 可读净宽（L12 Windows 最坏保底）** | **`>= 86px`** | `228 - (74 + 4 + 18 + 4 + 20 + 22) = 86px`，稳定满足 `AC-LAY-06`（`>= 85px`）；macOS 达 `96px`，拉宽至 `320px` 时可达 `158px` |

### 4.2 虚拟滚动兼容的扁平 DOM 与抗擦除引导线 CSS 规范

由于单空间活跃节点超过 `1,000` 篇时须启用虚拟滚动（`PRD-01` §3.2），统一采用**扁平化树行结构**（每行挂载 `style="--depth: N"` 与 `data-capped="true|false"`）。为彻底根除悬停/激活态背景色擦除引导线以及缺失虚线导引的问题，**垂直引导线必须独立绘制于 `::before` / `::after` 伪元素**，行交互状态仅允许修改 `background-color`：

```css
.tree-scroll {
  flex: 1;
  min-block-size: 0;
  overflow-y: auto;
  overflow-x: hidden;
  padding: 6px 4px 16px 6px;
  scrollbar-gutter: stable;
}

.tree-row {
  --visual-depth: min(var(--depth, 0), 5);
  position: relative;
  display: flex;
  align-items: center;
  block-size: 30px; /* 紧凑密度可切换 28px */
  padding-inline-start: calc(4px + var(--visual-depth) * 14px);
  padding-inline-end: 4px;
  gap: 2px;
  border-radius: 5px;
  color: var(--text-2);
  /* 严禁使用 background 简写，仅切换 background-color 保证引导线不被覆盖 */
  transition: background-color var(--dur-micro) var(--ease-out), color var(--dur-micro) var(--ease-out);
}

.tree-row:hover {
  background-color: var(--bg-hover);
  color: var(--text-1);
}
.tree-row.is-active {
  background-color: var(--bg-active);
  color: var(--accent-text);
  font-weight: 500;
}

/* 独立实线引导层：按 14px 间隔绘制 1px 垂直层级引导线，仅覆盖缩进区 */
.tree-row::before {
  content: "";
  position: absolute;
  inset-block: 0;
  inset-inline-start: 4px;
  inline-size: calc(var(--visual-depth) * 14px);
  pointer-events: none;
  background-image: repeating-linear-gradient(
    to right,
    transparent 0,
    transparent 12px,
    var(--border) 12px,
    var(--border) 13px,
    transparent 13px,
    transparent 14px
  );
  background-repeat: no-repeat;
}

/* 超深层（1-based 深度 >= 7，即 relative_depth >= 6）：第 5 根引导线切换为垂直虚线强调 */
.tree-row[data-capped="true"]::before {
  inline-size: calc(4 * 14px); /* 前 4 根保持实线 */
}
.tree-row[data-capped="true"]::after {
  content: "";
  position: absolute;
  inset-block: 2px;
  inset-inline-start: calc(4px + 4 * 14px + 12px); /* 第 5 根引导线精确坐标 72px */
  inline-size: 1px;
  pointer-events: none;
  background-image: repeating-linear-gradient(
    to bottom,
    var(--border-strong) 0 3px,
    transparent 3px 6px
  );
}

.tree-row-btn {
  flex: 1 1 auto;
  min-inline-size: 0;
  block-size: 100%;
  display: flex;
  align-items: center;
  gap: 5px;
  text-align: start;
  font-size: 13px;
}

/* 图标容器承载状态角标点（生命周期 / 未审 Agent 活动），不占用横向标题宽度 */
.tree-doc-ic-wrap {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  inline-size: 15px;
  block-size: 15px;
  flex-shrink: 0;
}
.tree-ic-status-dot {
  position: absolute;
  inset-block-start: -2px;
  inset-inline-end: -2px;
  inline-size: 5px;
  block-size: 5px;
  border-radius: var(--r-full);
  background-color: var(--accent);
  box-shadow: 0 0 0 1.5px var(--bg-panel);
}

.tree-label {
  flex: 1 1 auto;
  min-inline-size: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* 严格单槽尾部容器（<= 22px）：悬停时整槽原位切换为 22px 新建子文档按钮，零遮挡重叠 */
.tree-tail-slot {
  position: relative;
  inline-size: 22px;
  block-size: 22px;
  display: inline-flex;
  align-items: center;
  justify-content: flex-end;
  flex-shrink: 0;
}
.tree-tail-meta {
  display: inline-flex;
  align-items: center;
  justify-content: flex-end;
  transition: opacity var(--dur-micro) var(--ease-out);
}
.tree-depth-pill {
  font-family: var(--font-mono);
  font-size: 9.5px;
  line-height: 1;
  padding: 2px 3px;
  border-radius: 3px;
  color: var(--text-3-aa);
  background-color: var(--bg-input);
  font-variant-numeric: tabular-nums;
}
.tree-hover-plus {
  position: absolute;
  inset: 0;
  inline-size: 22px;
  block-size: 22px;
  border-radius: var(--r-xs);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--text-3);
  opacity: 0;
  pointer-events: none;
  transition: opacity var(--dur-micro) var(--ease-out);
}
.tree-row:hover .tree-tail-meta,
.tree-row:focus-within .tree-tail-meta {
  opacity: 0;
}
.tree-row:hover .tree-hover-plus,
.tree-row:focus-within .tree-hover-plus {
  opacity: 1;
  pointer-events: auto;
}
```

### 4.3 聚焦子树栏与拖放命中区几何

1. **聚焦子树顶部返回条（`.tree-focus-bar`）**：当启用「聚焦此子树」时，在 `.tree-scroll` 上方固定插入 `30px` 高度条（`border-block-end: 1px solid var(--border)`，`z-index: var(--z-sticky)`），左侧显示返回按钮 `← 空间根`（或上一级祖先），右侧显示当前聚焦节点标题（单行省略）。
2. **拖放三分命中区（对齐 `PRD-01` §3.4）**：按统一比例 `25% / 50% / 25%` 动态计算，兼容 `30px` 标准行高与 `28px` 紧凑行高：
   - 顶部 `0%–25%`（`30px` 行高为 `0–7.5px`）：行顶绘制 `2px` 实线 `--accent` + 左侧 `5px` 实心圆点，落位为 `position = "before"`；
   - 中部 `25%–75%`（`30px` 行高为 `7.5–22.5px`）：整行叠加 `1.5px solid var(--accent)` 轮廓与 `--bg-active` 浅底，落位为 `position = "inside"`（悬停 `>= 600ms` 自动展开折叠分支）；
   - 底部 `75%–100%`（`30px` 行高为 `22.5–30px`）：行底绘制 `2px` 实线 `--accent`，落位为 `position = "after"`。

---

## 5. 视图专属内容网格规范（View-Specific Content Grids）

所有主画布视图均渲染在 Zone 4b（`.workspace-main`）内，严格受 `.center-stage` 容器查询（`container: stage / inline-size`）调节，确保在展开任意侧边栏或将中心画布压至 `420px` 硬下限时均保持零裁切、零横向溢出与清晰信息层级。

### 5.1 紧凑文档栏三级渐进收拢、Markdown 画布与 HTML 产物帧

#### 5.1.1 `.doc-bar` 三级 `@container stage` 渐进收拢契约（保障 `420px` 下限零溢出）

| `.center-stage` 容器宽度 | 左区（面包屑 / 收藏 / 生命周期） | 中区（格式化工具栏） | 右区（模式切换 / Diff / 更多） |
| :--- | :--- | :--- | :--- |
| **`>= 960px`**（全展开） | 祖先面包屑（超 `4` 层折叠中间为 `…`）+ 收藏星标 + 完整 `24px` 生命周期胶囊（类型 · 阶段） | `.doc-bar-center` 全部高频格式按钮展开 | `编辑 \| 分栏 \| 源码` 三段式分段控件 + 完整 `Diff v7 → v8` 胶囊 |
| **`640px–959px`**（一级收拢） | 同上，面包屑按需截断保持「空间 / 直接父 / 当前」三段可见 | `.doc-bar-center` 收拢为单枚 **`格式 ▾`** `popover` 按钮 | `编辑 \| 分栏 \| 源码` 三段式分段控件 + 完整 Diff 胶囊 |
| **`500px–639px`**（二级收拢） | 面包屑仅保留 `[直接父 / 当前]`（其余入 `…`）；生命周期胶囊隐去类型前缀仅留阶段名；收藏星标迁入顶栏 `···` 菜单 | 保持紧凑 **`格式 ▾`** 按钮 | `编辑 \| 分栏 \| 源码` 保持三段式；Diff 胶囊缩写为 `Diff` |
| **`420px–499px`**（三级极窄保护） | 面包屑仅保留当前文档标题（保底 `>= 120px` 单行省略）+ 阶段微胶囊（`max-inline-size: 68px`） | **`格式`** 退化为 `26px` 纯图标按钮 | 模式分段控件折叠为单枚紧凑模式下拉 **`编辑 ▾`**（`~64px`）+ `Diff` 徽章；全栏总需宽 `<= 396px`，零水平裁切 |

```css
.doc-bar {
  block-size: var(--h-doc-bar);
  padding-inline: 14px;
  border-block-end: 1px solid var(--border);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-shrink: 0;
  min-inline-size: 0;
}
.doc-bar-left { display: flex; align-items: center; gap: 5px; flex: 1 1 auto; min-inline-size: 0; overflow: hidden; }
.doc-bar-center { display: flex; align-items: center; gap: 1px; flex-shrink: 0; }
.doc-bar-right { display: flex; align-items: center; gap: 6px; flex-shrink: 0; }

.doc-fmt-menu-trigger,
.doc-mode-dropdown { display: none; }

@container stage (inline-size < 960px) {
  .doc-bar-center { display: none; }
  .doc-fmt-menu-trigger { display: inline-flex; }
}

@container stage (inline-size < 640px) {
  .doc-bar { padding-inline: 10px; gap: 6px; }
  .doc-bar .crumb-ancestor-mid,
  .doc-bar .doc-star-btn,
  .doc-bar .lc-pill-type-prefix { display: none; }
}

@container stage (inline-size < 500px) {
  .doc-bar .mode-switch { display: none; }
  .doc-bar .doc-mode-dropdown { display: inline-flex; }
  .doc-bar .doc-fmt-menu-trigger .btn-label { display: none; }
  .doc-bar .crumb-cur { min-inline-size: 120px; }
}
```

#### 5.1.2 Markdown 文档主画布与 `-40px` 块操作槽净空

- **阅读测度与双宽切换**：
  - 标准阅读态 `.doc-stage`：`max-inline-size: var(--w-doc-stage)`（`800px`）`; margin-inline: auto; padding: 34px 52px 84px;`。有效正文列宽 `696px`，中文每行约 `44–46` 字，英文约 `78–86` 字符，降低长文扫视疲劳。
  - 宽屏态 `.doc-stage.is-wide`：`max-inline-size: var(--w-doc-stage-wide)`（`1160px`）（适用于宽表格、架构 Mermaid 图与交互式 HTML 产物）。
- **`-40px` 悬停块操作槽净空几何**：
  - `.block-gutter` 宽度 `34px`（`16px` `+` 按钮 + `2px` 间距 + `16px` `⋮⋮` 拖拽柄），绝对定位于 `.doc-block` 左侧 `inset-inline-start: -40px; inset-block-start: 3px;`。
  - 由于 `.doc-stage` 桌面态 `padding-inline-start` 恒定为 `52px`，在最紧凑容器状态下操作槽左侧仍保留 **`52px - 40px = 12px`** 物理净空，绝不触碰左边界或产生负偏移裁切。
  - 当 `@container stage (inline-size < 640px)` 或移动端 `<= 768px` 时，`.doc-stage` 水平内边距收窄至 `16px`，同时 `.block-gutter` 隐藏（`display: none`），块插入改由 `/` 斜杠命令与格式菜单触发。
- **生命周期属性位置与 `0px` 固定外框约束**：
  - 未纳入生命周期的纯文档在顶栏与画布顶部渲染 **`0px`** 流程控件；
  - 已纳入生命周期的文档，优先在 `38px` `doc-bar` 左区面包屑尾端嵌入 `24px` 紧凑内联状态胶囊（点击弹出轻量操作浮层，对齐 `PRD-03` §7.2）；若用户偏好在文首展开结构化推进摘要条（`.doc-props-bar`），该条位于可滚动 `<header class="doc-header">` 内部（`margin-block-start: 14px; padding: 8px 12px; display: flex; flex-wrap: wrap; gap: 16px`），随正文滚动而不增加固定 Chrome 高度。

#### 5.1.3 交互式 HTML 产物帧（`.artifact-frame`）确定性高度契约

为彻底避免 `<iframe>` 在 `auto` 高度父容器内使用 `calc(100% - 40px)` 退化为浏览器默认 `150px` 坍塌，HTML 产物帧按承载形态严格采用两种确定性定高布局：

1. **全画布专注预览态（`.workspace-main.is-artifact-canvas`）**：用于无下方扩展内容或聚焦产物本身运行交互仪表板/可视化时，主滚动区切换为 Flex 满高容器，由沙箱内部独立管理滚动：
   ```css
   .workspace-main.is-artifact-canvas {
     display: flex;
     flex-direction: column;
     overflow: hidden;
     padding: 16px 20px;
   }
   .workspace-main.is-artifact-canvas > .artifact-frame {
     flex: 1 1 auto;
     min-block-size: 0;
     display: flex;
     flex-direction: column;
   }
   .artifact-frame > .artifact-head {
     block-size: 40px;
     flex-shrink: 0;
   }
   .workspace-main.is-artifact-canvas > .artifact-frame > iframe {
     flex: 1 1 auto;
     min-block-size: 0;
     inline-size: 100%;
     display: block; /* 消除默认 inline 基线 4px 幽灵间隙 */
     border: 0;
   }
   ```
2. **文档流内独立节点态（含可编辑 `.doc-header` 与下方 `.doc-footer-links` 子文档/反链）及 Markdown 内联嵌入卡（`![[ULID|display=card,height=480]]`）**：
   - 严禁对 `<iframe>` 声明未定高的百分比高度；
   - 独立节点文档流态使用明确视口预算定高：`block-size: clamp(480px, calc(var(--vv-height, 100dvh) - var(--h-tabbar) - var(--h-doc-bar) - var(--h-status-bar) - 180px), 860px); inline-size: 100%; display: block; border: 0;`；
   - Markdown 内联嵌入卡由嵌入参数 `height`（合法钳位区间 `180px–1600px`，默认 `480px`）显式设定 `block-size`；
   - 产物内嵌指标卡等结构采用 `repeat(4, minmax(0, 1fr))`，在 `@container stage (inline-size < 640px)` 降级为 `repeat(2, minmax(0, 1fr))`。

### 5.2 `Split` 双栏 50/50 实时同步编辑器布局（零溢出 + 原子滚动切换）

```css
/* 默认及窄容器（< 820px）：.workspace-main 保持唯一纵向滚动，Split 单列上下堆叠 */
.workspace-main {
  flex: 1 1 auto;
  min-block-size: 0;
  overflow-y: auto;
  overflow-x: hidden;
  position: relative;
}

.split-editor {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  grid-template-rows: auto 1px auto;
  gap: 0;
  block-size: auto;
}

.split-pane-src,
.split-pane-preview {
  min-inline-size: 0;
  min-block-size: 0;
  overflow-y: visible;
  overflow-x: hidden;
  padding: 18px 16px 24px;
}

.split-divider {
  background-color: var(--border);
  position: relative;
  cursor: default;
}

/* 宽容器（>= 820px）：同一容器查询内原子切换滚动所有权与左右分栏，零滚动死锁、零 1px 溢出 */
@container stage (inline-size >= 820px) {
  .workspace-main.is-split-host {
    overflow: hidden;
    display: flex;
    flex-direction: column;
  }

  .workspace-main.is-split-host .split-editor {
    --split-ratio: 0.5; /* JS 钳位在 [0.30, 0.70]；使用合法百分比长度表达式 + 1fr 吸收剩余宽度，避免 calc() 内非法使用 fr 单位 */
    flex: 1 1 auto;
    min-block-size: 0;
    block-size: 100%;
    grid-template-columns:
      minmax(0, calc(var(--split-ratio) * (100% - 1px)))
      1px
      minmax(0, 1fr);
    grid-template-rows: minmax(0, 1fr);
  }

  .workspace-main.is-split-host .split-pane-src,
  .workspace-main.is-split-host .split-pane-preview {
    overflow-y: auto;
    padding: 24px 28px 72px;
    scrollbar-gutter: stable;
    overscroll-behavior: contain;
  }

  .workspace-main.is-split-host .split-divider {
    cursor: col-resize;
  }
  .workspace-main.is-split-host .split-divider::after {
    content: "";
    position: absolute;
    inset-block: 0;
    inset-inline: -4px; /* 9px 指针命中区 */
    z-index: var(--z-resizer);
  }
}
```

- 桌面激活 `Split` 模式时，默认 `var(--split-ratio) = 0.5`（50/50 均分），中线拖拽在 `[0.30, 0.70]` 内平滑调节并持久化至 `splitEditorRatio`；即使拖至极端 `0.30` 或 `0.70`，两列合计仍严格等于 `calc(100% - 1px)`，零横向溢出。

### 5.3 父文档底部子文档 2 列卡片网格与反向链接

- 容器位于 `<footer class="doc-footer-links">`（`margin-block-start: 38px; padding-block-start: 18px; border-block-start: 1px solid var(--border)`）。
- **子文档 2 列网格**：
  ```css
  .subdoc-grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px;
    margin-block-end: 22px;
  }
  @container stage (inline-size < 540px) {
    .subdoc-grid { grid-template-columns: minmax(0, 1fr); }
  }
  ```
- 每张 `.subdoc-card` 高度自适应（单行基准 `40px`，`padding: 10px 12px`），左侧图标 + 截断标题（`min-inline-size: 0; text-overflow: ellipsis`），右侧子文档数与相对更新时间（`flex-shrink: 0; font-variant-numeric: tabular-nums`）。
- 反向链接区 `.footer-links-list` 采用 `display: flex; flex-wrap: wrap; gap: 8px;` 呈现紧凑胶囊链接。
- **公开分享网关隔离**：默认单节点实时只读分享页（对齐 `PRD-00` §3.2、`PRD-01` §4.5、`PRD-05` §1.2）严格不渲染 `.doc-footer-links` 与 `<!-- budde:children -->` 区块（`0px`，零子文档标题泄露）；若后续演进启用受控子树分享（`allow_share_subtree`），子树目录仅在独立网关侧栏按显式授权边界渲染，不影响单节点隔离基线。

### 5.4 开始页（Home）：空间卡片网格与高密度最近编辑表

- 外框 `.page-frame`：`max-inline-size: var(--w-page-frame)`（`1040px`）`; margin-inline: auto; padding: 28px 36px 72px;`。
- **空间卡片网格 `.space-cards`**：
  - 桌面宽画布（`>= 860px`）：`grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 12px;`；
  - 中等画布（`540px–859px`）：`grid-template-columns: repeat(2, minmax(0, 1fr));`；
  - 窄画布（`< 540px`）：`grid-template-columns: minmax(0, 1fr);`。
  - **跨卡行对齐渐进增强**：基础态每张 `.space-card` 使用 `display: grid; grid-template-rows: auto 1fr; gap: 6px;`，在支持 CSS `subgrid` 的浏览器中声明跨两行对齐，防止子项压入单轨道重叠：
    ```css
    .space-card {
      display: grid;
      grid-template-rows: auto 1fr;
      gap: 6px;
    }
    @supports (grid-template-rows: subgrid) {
      .space-card {
        grid-row: span 2;
        grid-template-rows: subgrid;
      }
    }
    ```
- **高密度最近编辑表 `.doc-table-wrap`**：
  - 桌面 5 列布局（文档名称、所属空间 / 父文档、最近更新 `tnum`、推进阶段、外发状态），表头行高 `36px`，数据行高 `42px`；外层包裹 `overflow-x: auto; border: 1px solid var(--border); border-radius: var(--r-md);`。
  - 窄画布（`@container stage (inline-size < 680px)`）：隐藏「推进阶段」与「外发状态」次要列，或降级为 2 行紧凑行卡片（首行标题 + 空间点，次行更新时间 + 状态微标），避免水平溢出裁切主标题。

### 5.5 动态与审阅收件箱（Agent Inbox List）

- 复用 `.page-frame`（`max-inline-size: var(--w-page-frame)`），顶部固定标题区与筛选条（空间 / 状态 / 来源令牌）及「全部标为已读」动作按钮。
- **分组与置顶布局**：
  - 存在待处理的 `PendingEgressApproval`（高敏外发审批）或 `AgentProposal`（待合入提案）时，置于列表顶部独立卡片区（`margin-block-end: 16px`，左侧 `3px` 语义高亮边框标识高优先级）；
  - 其下按时间桶（今天 / 昨天 / 近 7 天 / 更早）分组渲染 `.feed-table`。
- **行内几何（`.feed-row`）**：
  - 桌面态：`display: flex; align-items: center; justify-content: space-between; gap: 16px; padding: 14px 16px;`；左侧 `.feed-left`（`7px` 未读圆点 + 元数据行 + 标题按钮 + `2` 行截断摘要）设置 `min-inline-size: 0; flex: 1`，右侧 `.feed-actions` 设 `flex-shrink: 0`。
  - 窄画布（`@container stage (inline-size < 640px)`）：切换为 `flex-direction: column; align-items: stretch; gap: 10px;`，右侧按钮组左对齐或底栏分布，防止挤压摘要文字成竖排单字。

### 5.6 推进管理视图（Lifecycle：Pool / Active / 4 列看板 Board / Archive）

外框复用 `.page-frame`；当处于 `Board` 视图时，容器放宽至 `max-inline-size: 1320px`（居中对齐，左右内边距 `28px`）以充分利用宽屏空间。

| 子视图 | 布局骨架与列规则 | 响应式退化规则 |
| :--- | :--- | :--- |
| **池视图（Pool）** | 顶部 `34px` 内联快速捕获栏（`display: flex; gap: 8px`）+ 单列 `.clean-list`（单行 `48px` 高，左标题/备忘，右空间/时间 + `展开为文档` / `投入推进` 操作） | `< 640px` 行内右侧操作区折行至底部 |
| **进行中（Active）** | 顶部子筛选胶囊（`全部 / 待复盘 / 已暂停 / 已完成`）+ 单列紧凑清单（行高 `44px–48px`；置顶区以 `1px` 分隔线固定于顶部） | `< 640px` 保留标题、阶段胶囊与一键 `✓ 已复盘`，收纳其余次要元数据 |
| **看板（Board）** | **默认 `<= 4` 阶段列**：`display: grid; grid-template-columns: repeat(4, minmax(220px, 1fr)); gap: 12px; align-items: start;`。<br>**自定义阶段 `> 4` 列（最多 12 阶段 + `已完成` 终端列）**：按 `ItemType` 垂直排布可折叠泳道，泳道内部采用水平流式轨道 `grid-auto-flow: column; grid-auto-columns: minmax(256px, 288px); overflow-x: auto; scroll-snap-type: x proximity; padding-block-end: 8px;`。列内卡片流自然纵向延伸（**严禁列内嵌套固定高度纵向滚动条**） | `769px–1279px` 或 `@container stage (inline-size < 980px)`：标准 4 列降级为 `repeat(2, minmax(0, 1fr))`（超 4 列泳道维持水平滑动）；<br>`<= 768px`：切换为顶部阶段分段选择器 + 单列 `1fr` 卡片流，避免手机横向误滑 |
| **归档（Archive）** | 顶部多维筛选条 + 单列 `.clean-list`（按 `archived_at DESC` 排序，右侧提供 `恢复至原阶段` 与溢出菜单分离的高危操作） | `< 640px` 筛选条允许 `flex-wrap: wrap` 折行，行内操作折至次行 |

### 5.7 工作台设置页（Settings 2-Column Master-Detail Layout）

```css
.settings-grid {
  display: grid;
  grid-template-columns: 196px minmax(0, 1fr);
  gap: 24px;
  align-items: start;
}

.settings-nav {
  position: sticky;
  inset-block-start: 20px;
  z-index: var(--z-sticky);
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.settings-card {
  padding: 20px;
  border-radius: var(--r-md);
  border: 1px solid var(--border);
  background-color: var(--bg-elevated);
  margin-block-end: 16px;
}

.set-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding-block: 12px;
  border-block-start: 1px solid var(--border);
}

@container stage (inline-size < 700px) {
  .settings-grid {
    grid-template-columns: minmax(0, 1fr);
    gap: 14px;
  }
  .settings-nav {
    position: static;
    flex-direction: row;
    overflow-x: auto;
    scrollbar-width: none;
    padding-block-end: 4px;
    border-block-end: 1px solid var(--border);
  }
  .settings-nav button {
    flex-shrink: 0;
    white-space: nowrap;
  }
}
```

---

## 6. 响应式断点矩阵、覆层抽屉与移动端 PWA 适配规范

### 6.1 全视口四档响应式断点矩阵

采用无间隙闭合断点区间（Media Query 治理全局窗口壳层与面板停靠/覆层形态，Container Query 治理 `.center-stage` 内部组件与 `.doc-bar` 渐进收拢）：

| 断点档位 | 视口宽度范围 | 顶部栏 | 左/右 `42px` 导轨 | `left-panel`（目录树） | `right-panel`（检视器） | 底部栏 | 关键内容区行为 |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **Desktop Wide / Standard** | **`>= 1280px`** | `40px` 多标签栏 | 双侧 `42px` 常驻对称 | 停靠（Docked），默认展开 `248px`（可调 `200–360px`），`0ms` 落位 + 内层合成显影 | 停靠（Docked），默认关闭，展开固定 `288px`，`0ms` 落位 + 内层合成显影 | `26px` 状态栏常驻 | 完整 7 区网格；`doc-stage` `800px` / `1160px`；4 列空间卡与 4 列看板 |
| **Compact Desktop** | **`1024px–1279px`** | `40px` 多标签栏 | 双侧 `42px` 常驻对称 | 停靠（Docked），默认展开 `248px`（可调 `200–360px`、可收起） | **覆层抽屉（Overlay Drawer）**：`position: fixed; inset-inline-end: 42px; inset-block: 40px 26px; inline-size: 288px;` + `--shadow-menu`，`transform` 滑入，不推挤画布 | `26px` 状态栏常驻 | `.doc-bar` 按容器宽渐进收拢；空间卡与标准看板按容器降为 `2` 列 |
| **Tablet** | **`769px–1023px`** | `40px` 多标签栏（横向滑动） | 双侧 `42px` 常驻 | **覆层抽屉（Overlay）**：`inset-inline-start: 42px; inset-block: 40px 26px; inline-size: 264px;`，默认收起，配 `.drawer-backdrop` 遮罩 | **覆层抽屉（Overlay）**：`inset-inline-end: 42px; inset-block: 40px 26px; inline-size: 288px;`，与左抽屉**互斥展开** | `26px` 状态栏常驻（隐藏次要字数项） | 画布净宽恒定 `>= 685px`；`Split` 原子退化为单列上下堆叠；`.pane-resizer` 隐藏 |
| **Mobile PWA** | **`<= 768px`** | **`44px`** 移动顶栏（左目录触发键 `44×44px` + 精简标签 + 分享/更多） | **隐藏**（释放 `84px` 净宽） | **全高模态侧滑抽屉**：`inset-inline-start: 0; inset-block: 0; inline-size: min(272px, 82dvw);`，覆盖底栏与顶栏（`z-index: 45`） | **全高模态侧滑抽屉**：`inset-inline-end: 0; inset-block: 0; inline-size: min(300px, 86dvw);`（`z-index: 40`，与左抽屉互斥） | **`52px` + `env(safe-area-inset-bottom)`** 4 标签导航栏（`z-index: 30`；隐藏 `26px` 状态栏） | 移动端 `.doc-bar` 放宽至 **`44px`** 保障 `>= 44×44px` 触控靶；隐藏 `-40px` 块操作槽与 `⌘K` 芯片；`doc-stage` / `page-frame` 边距 `16px`；子文档/看板/设置/分栏全降为单列 `1fr` |

### 6.2 中屏、平板与移动端覆层抽屉及 PWA 安全区完整 CSS 规范

1. **Viewport 与安全区声明**：
   - 使用 `interactive-widget=resizes-visual` 统一 Android Chrome 与 iOS Safari 软键盘行为（确保布局视口不被悄悄收缩破坏基线检测，见 §6.3）：
   ```html
   <meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover, interactive-widget=resizes-visual">
   ```
2. **三档覆层抽屉、遮罩与移动端 PWA 壳层完整 CSS**：
   ```css
   /* 共享覆层抽屉遮罩：严格消费 --z-backdrop (35) < --z-drawer-right (40) < --z-drawer-left (45) */
   .drawer-backdrop {
     position: fixed;
     inset: 0;
     z-index: var(--z-backdrop);
     background-color: var(--backdrop-modal);
     opacity: 0;
     pointer-events: none;
     transition: opacity var(--dur-panel) var(--ease-out);
   }
   .drawer-backdrop.is-open {
     opacity: 1;
     pointer-events: auto;
   }

   /* ── 档位 2：紧凑桌面（1024px–1279px）仅右面板转覆层抽屉 ── */
   @media (max-width: 1279px) {
     .right-panel,
     .right-panel.is-open {
       display: flex;
       position: fixed;
       inset-inline-end: var(--w-dock-rail);
       inset-block-start: var(--h-tabbar);
       inset-block-end: var(--h-status-bar);
       inline-size: var(--w-right-panel);
       z-index: var(--z-drawer-right);
       border-inline-start: 1px solid var(--border);
       box-shadow: var(--shadow-menu);
       visibility: hidden;
       opacity: 0;
       transition: opacity var(--dur-panel) var(--ease-out), visibility 0ms linear var(--dur-panel);
     }
     .right-panel.is-open {
       visibility: visible;
       opacity: 1;
       transition: opacity var(--dur-panel) var(--ease-out), visibility 0ms linear 0ms;
     }

     @media (prefers-reduced-motion: no-preference) {
       .right-panel {
         opacity: 1;
         transform: translateX(100%);
         transition: transform var(--dur-panel) var(--ease-out), visibility 0ms linear var(--dur-panel);
       }
       .right-panel.is-open {
         transform: translateX(0);
         transition: transform var(--dur-panel) var(--ease-out), visibility 0ms linear 0ms;
       }
     }
   }

   /* ── 档位 3：平板（769px–1023px）左面板亦转为覆层抽屉，与右面板互斥 ── */
   @media (max-width: 1023px) {
     .pane-resizer {
       display: none;
     }
     .left-panel,
     .left-panel.is-open {
       display: flex;
       position: fixed;
       inset-inline-start: var(--w-dock-rail);
       inset-block-start: var(--h-tabbar);
       inset-block-end: var(--h-status-bar);
       inline-size: 264px;
       z-index: var(--z-drawer-left);
       border-inline-end: 1px solid var(--border);
       box-shadow: var(--shadow-menu);
       visibility: hidden;
       opacity: 0;
       transition: opacity var(--dur-panel) var(--ease-out), visibility 0ms linear var(--dur-panel);
     }
     .left-panel.is-open {
       visibility: visible;
       opacity: 1;
       transition: opacity var(--dur-panel) var(--ease-out), visibility 0ms linear 0ms;
     }

     @media (prefers-reduced-motion: no-preference) {
       .left-panel {
         opacity: 1;
         transform: translateX(-100%);
         transition: transform var(--dur-panel) var(--ease-out), visibility 0ms linear var(--dur-panel);
       }
       .left-panel.is-open {
         transform: translateX(0);
         transition: transform var(--dur-panel) var(--ease-out), visibility 0ms linear 0ms;
       }
     }
   }

   /* ── 档位 4：移动端 PWA（<= 768px）全高模态抽屉 + 44px 顶栏/文档栏 + 52px 底栏 ── */
   @media (max-width: 768px) {
     .window-frame {
       grid-template-rows:
         var(--h-mobile-header)
         minmax(0, 1fr)
         calc(var(--h-mobile-nav) + var(--safe-bottom));
     }
     .workbench-body {
       grid-template-columns: minmax(0, 1fr);
       grid-template-areas: "center";
     }
     .dock-rail,
     .status-bar,
     .cmd-chip,
     .pane-resizer,
     .block-gutter {
       display: none;
     }

     /* 移动端文档操作栏放宽至 44px，保障所有核心交互控件 >= 44×44px 触控靶面积 */
     .doc-bar {
       block-size: var(--h-mobile-header);
       padding-inline: 8px;
     }
     .doc-bar button,
     .top-tabbar .mobile-nav-trigger {
       min-block-size: 44px;
       min-inline-size: 44px;
     }

     /* 移动端左右抽屉全高覆盖至视口顶/底边，位于 --z-backdrop (35) 与 --z-mobile-nav (30) 之上 */
     .left-panel,
     .left-panel.is-open {
       inset-inline-start: 0;
       inset-block: 0;
       inline-size: min(var(--w-mobile-drawer), 82dvw);
       padding-block-end: var(--safe-bottom);
     }
     .right-panel,
     .right-panel.is-open {
       inset-inline-end: 0;
       inset-block: 0;
       inline-size: min(300px, 86dvw);
       padding-block-end: var(--safe-bottom);
     }
     .left-panel[data-dragging="true"],
     .right-panel[data-dragging="true"] {
       transition: none !important;
     }

     .mobile-bottom-nav {
       display: grid;
       grid-template-columns: repeat(4, minmax(0, 1fr));
       block-size: calc(var(--h-mobile-nav) + var(--safe-bottom));
       padding-block-end: var(--safe-bottom);
       padding-inline: var(--safe-left) var(--safe-right);
       background-color: var(--bg-elevated);
       border-block-start: 1px solid var(--border);
       z-index: var(--z-mobile-nav);
     }
     .mobile-bottom-nav button {
       min-block-size: 48px;
       display: flex;
       flex-direction: column;
       align-items: center;
       justify-content: center;
       gap: 2px;
       font-size: 10.5px;
       color: var(--text-3);
     }
     .mobile-bottom-nav button.is-active {
       color: var(--accent-text);
       font-weight: 600;
     }
   }
   ```
3. **4 标签底部导航栏槽位分配（恒定 4 列均衡）**：
   - 槽位 1：**开始（Home）**
   - 槽位 2：**书库（当前文档 / 再次点击展开左侧目录树抽屉）**
   - 槽位 3：**动态（Agent Inbox，带未读数字微标）**
   - 槽位 4：**推进（当 `Space.enabled_modules.lifecycle == true`）** / **设置（当当前空间未开启生命周期模块时，保持 4 槽均衡与触控坐标稳定）**。
4. **移动端全高模态抽屉无障碍与焦点隔离契约（WAI-ARIA 合规）**：
   - 进入移动端（`<= 768px`）展开任一侧滑抽屉时，该抽屉全高覆盖整个视口（`inset-block: 0`，`z-index` 高于 `.drawer-backdrop` `35` 及 `.mobile-bottom-nav` `30`），动态挂载 `role="dialog"` 与 `aria-modal="true"`，并同步对**全部底层区域（`.top-tabbar`、`.center-stage`、`.mobile-bottom-nav`）**设置 `inert`；
   - 支持点击遮罩、手势边缘滑动收起（拖移超 `30%` 宽度或瞬时横向速度 `> 0.4 px/ms`）或按 `Esc` 关闭，关闭后立即移除 `inert` 并将焦点归还触发按钮；
   - 切回桌面宽屏时自动清理 `role="dialog"`、`aria-modal` 与底层 `inert`。

### 6.3 移动端虚拟键盘（`visualViewport`）跨端可靠适配

为根除 Android Chrome 与 iOS Safari 在软键盘弹出时的双端失效问题（`resizes-content` 吞掉 `innerHeight` 差值、iOS 滚动时 `offsetTop` 误翻关闭、捏合缩放误压缩全屏、`vv.scroll` 中对富文本根容器反复调用 `scrollIntoView` 抢夺滚动），采用以下**方向基线 + 焦点校验 + 上升沿光标滚动**契约：

```ts
export interface VisualViewportAdapterOptions {
  /** 仅在软键盘由闭合变为展开的上升沿调用，交由编辑器原生光标定位 API（ProseMirror / CM6）滚动当前光标行 */
  onKeyboardOpen?: (activeElement: HTMLElement) => void;
}

function isEditableTarget(el: Element | null): el is HTMLElement {
  if (!(el instanceof HTMLElement)) return false;
  if (el.isContentEditable) return true;
  if (el.tagName === 'TEXTAREA') return !(el as HTMLTextAreaElement).readOnly;
  if (el.tagName === 'INPUT') {
    const input = el as HTMLInputElement;
    return !input.readOnly && !['checkbox', 'radio', 'button', 'submit', 'file'].includes(input.type);
  }
  return Boolean(el.closest('.ProseMirror, .cm-content'));
}

export function installVisualViewportAdapter(
  options: VisualViewportAdapterOptions = {}
): () => void {
  const vv = window.visualViewport;
  if (!vv) return () => {};

  const VKB_THRESHOLD_PX = 120;
  const mobileMq = window.matchMedia('(max-width: 768px)');
  let rafId = 0;
  let wasVkbOpen = false;
  let baselineHeight = Math.max(window.innerHeight, vv.height);

  const resetCssVars = () => {
    const root = document.documentElement;
    root.style.removeProperty('--vv-height');
    root.style.removeProperty('--vkb-height');
    document.body.classList.remove('is-vkb-open');
  };

  const sync = () => {
    rafId = 0;

    // 1. 非移动端或用户双指捏合缩放时绝不覆写 100dvh，防止压扁应用框架
    if (!mobileMq.matches) {
      wasVkbOpen = false;
      resetCssVars();
      return;
    }
    if (vv.scale > 1.01) return;

    const editableFocused = isEditableTarget(document.activeElement);
    // 2. 在无编辑焦点时持续校准当前屏幕方向基线（同时兼容 resizes-visual 与 resizes-content 引擎）
    const currentMax = Math.max(window.innerHeight, vv.height);
    if (!editableFocused || currentMax > baselineHeight) {
      baselineHeight = currentMax;
    }

    // 3. 严禁扣减 vv.offsetTop，避免 iOS Safari 向上滚动阅读上下文时误判键盘关闭
    const kbHeight = Math.max(0, Math.round(baselineHeight - vv.height));
    const isVkbOpen = editableFocused && kbHeight > VKB_THRESHOLD_PX;

    const root = document.documentElement;
    if (isVkbOpen) {
      root.style.setProperty('--vv-height', `${Math.round(vv.height)}px`);
      root.style.setProperty('--vkb-height', `${kbHeight}px`);
      document.body.classList.add('is-vkb-open');
    } else {
      resetCssVars();
    }

    // 4. 仅在软键盘闭合 -> 展开的上升沿执行一次精准光标定位，绝不在 vv.scroll 中反复抢夺用户手势滚动
    if (!wasVkbOpen && isVkbOpen && document.activeElement instanceof HTMLElement) {
      if (options.onKeyboardOpen) {
        options.onKeyboardOpen(document.activeElement);
      } else if (
        document.activeElement.tagName === 'INPUT' ||
        document.activeElement.tagName === 'TEXTAREA'
      ) {
        document.activeElement.scrollIntoView({ block: 'nearest' });
      }
    }
    wasVkbOpen = isVkbOpen;
  };

  const schedule = () => {
    if (!rafId) rafId = window.requestAnimationFrame(sync);
  };

  const onOrientationChange = () => {
    baselineHeight = Math.max(window.innerHeight, vv.height);
    schedule();
  };

  vv.addEventListener('resize', schedule);
  window.addEventListener('focusin', schedule);
  window.addEventListener('focusout', schedule);
  window.addEventListener('orientationchange', onOrientationChange);
  mobileMq.addEventListener('change', schedule);
  sync();

  return () => {
    vv.removeEventListener('resize', schedule);
    window.removeEventListener('focusin', schedule);
    window.removeEventListener('focusout', schedule);
    window.removeEventListener('orientationchange', onOrientationChange);
    mobileMq.removeEventListener('change', schedule);
    if (rafId) window.cancelAnimationFrame(rafId);
    resetCssVars();
  };
}
```

```css
/* 移动端软键盘展开时隐藏 52px 底部导航栏，将全部剩余视觉视口让渡给写作区 */
@media (max-width: 768px) {
  body.is-vkb-open .window-frame {
    grid-template-rows: var(--h-mobile-header) minmax(0, 1fr) 0px;
  }
  body.is-vkb-open .mobile-bottom-nav {
    display: none;
  }
}
```

---

## 7. Z-Index 堆叠层级标尺与原生 Top Layer 治理

全仓库严禁在组件样式中手写任意无序 `z-index` 数值（包括在动效样式中硬编码 `z-index: 42` 等越权数值）。所有层叠关系统一受下表 CSS 语义令牌及浏览器原生**顶层（Top Layer）**机制治理。

### 7.1 统一层级标尺表

| 层级类别 | CSS 变量令牌 | 数值 / 渲染层 | 归属元素与典型场景 | 交互与防穿透约束 |
| :--- | :--- | :---: | :--- | :--- |
| **基础画布层** | `--z-base` | `0` | 主画布正文、HTML 产物卡片、主页表格、看板卡片 | 不主动创建无必要的堆叠上下文 |
| **局部粘性层** | `--z-sticky` | `10` | 聚焦子树返回条、设置页粘性侧栏、数据表粘性表头 | 仅在其单一滚动宿主内部粘性生效 |
| **分隔手柄层** | `--z-resizer` | `20` | 左侧停靠面板调宽手柄（`.pane-resizer`）、Split 中线手柄 | 仅覆盖面板边缘 `7px` / 中线 `9px` 热区 |
| **固定外框导轨层** | `--z-dock` | `25` | 左/右 `42px` 停靠导轨、顶栏 `40px`/`44px`、底部状态栏 `26px` | 始终高于画布滚动内容与粘性表头 |
| **移动端底栏层** | `--z-mobile-nav` | `30` | `<= 768px` 移动端 `52px` 底部 4 标签导航栏 | 高于画布与顶栏，但**严格低于**抽屉遮罩（`35`）与全高模态抽屉（`40`/`45`），保证模态抽屉展开时底栏被遮罩覆盖并设 `inert` |
| **抽屉遮罩层** | `--z-backdrop` | `35` | 紧凑桌面/平板/移动端覆层抽屉激活时的半透明点击关闭遮罩（`.drawer-backdrop`） | 严格小于右抽屉（`40`）与左抽屉（`45`），点击立即关闭活跃抽屉并释放 `inert` |
| **右覆层抽屉层** | `--z-drawer-right` | `40` | `<= 1279px` 下覆层态展开的 `right-panel` | 叠加 `--shadow-menu` 阴影与边框区分；位于遮罩之上，交互零遮挡 |
| **左覆层抽屉层** | `--z-drawer-left` | `45` | `<= 1023px` / 移动端侧滑展开的 `left-panel` | 与右抽屉互斥；位于遮罩之上，关闭态平移出左边界 |
| **降级菜单层** | `--z-dropdown` | `60` | 不支持 `popover` 引擎下的降级下拉菜单（空间切换、新建、更多） | 现代浏览器优先走原生 Top Layer `popover="auto"` |
| **降级浮动层** | `--z-floating` | `70` | 降级态斜杠命令菜单、选区浮动格式栏、双链悬停预览卡 | 自动翻转避开视口边缘，不遮挡焦点光标 |
| **全局轻提示层** | `--z-toast` | `90` | 非阻断状态轻提示 `.pro-toast` | 桌面态 `inset-block-end: 38px`（避开 `26px` 状态栏）；移动态 `inset-block-end: calc(64px + var(--safe-bottom))`（避开 `52px` 底部栏）；`pointer-events: none` |
| **原生顶层 · 非模态** | **Native Top Layer** | **`popover="auto"` / `"manual"`** | 下拉菜单、斜杠命令浮层、块菜单、提示框、非模态查找条 | 脱离 DOM 祖先 `overflow: clip` 与 `z-index` 限制；自带轻点外部与 `Esc` 关闭；配合 `@supports` 渐进增强 |
| **原生顶层 · 模态** | **Native Top Layer** | **`<dialog>` `.showModal()`** | `⌘K` 全局命令面板（`.cmd-dialog`）、`⌥⇧N` 快速捕获弹窗、跨空间出站降级确认框、阶段原子迁移确认框、空间删除二次确认框、HTML 产物全屏覆盖层 | 浏览器原生提供 `::backdrop`、底层页面 `inert`、焦点陷阱、焦点归还与 `Esc` 关闭；严禁重复手写 `role="dialog"` 或 `aria-modal` |

### 7.2 原生 `<dialog>` 与 `popover` 布局安全与降级细则

```css
/* 原生模态框背景滚动穿透阻断（强制规则） */
dialog:modal {
  overscroll-behavior: contain;
  max-inline-size: calc(100dvw - 32px);
  max-block-size: calc(100dvh - 48px);
}
dialog::backdrop {
  background-color: var(--backdrop-modal);
  backdrop-filter: blur(2px);
  overflow: hidden;
  overscroll-behavior: contain;
}

/* 严禁无条件对 dialog 声明 display，必须限定于 [open]（同时兼容 DESIGN-04 §5.3 的 [data-closing] 退场态） */
dialog.cmd-dialog[open],
dialog.modal-dialog[open] {
  display: flex;
  flex-direction: column;
  padding: 0;
  border-radius: var(--r-md);
  border: 1px solid var(--border-strong);
  background-color: var(--bg-elevated);
  color: var(--text-1);
  box-shadow: var(--shadow-menu);
}

dialog.cmd-dialog[open] {
  inline-size: min(560px, calc(100dvw - 32px));
}

dialog.modal-dialog[open] {
  inline-size: min(520px, calc(100dvw - 32px));
}
dialog.modal-dialog.is-wide[open] {
  inline-size: min(760px, calc(100dvw - 32px)); /* 用于 409 冲突双栏合并弹窗等宽模态 */
}
```

- **点击外部关闭降级**：`⌘K` 命令面板标注 `closedby="any"`；在尚未支持 `HTMLDialogElement.prototype.closedBy` 的浏览器中，按指针边界矩形检测 `pointerdown` 与 `pointerup` 均落在对话框外部后调用受控关闭方法（对齐 `04-motion-design.md` §5.3 `closeModalDialog`，避免文本拖选滑出边界时误关）。
- **高危确认弹窗保护**：空间软删除、跨空间出站降级、阶段删除原子迁移、409 冲突合并等高危或有状态弹窗严禁使用 `closedby="any"`，保持 `closedby="closerequest"`（或未保存表单使用 `closedby="none"`），且默认将 `autofocus` 落在安全操作按钮（如「取消」）。

---

## 8. 可验证布局验收标准与自动化回归矩阵

以下验收标准须在前端 CI 与真实浏览器视口验收（Playwright 自动化布局断言 + 实机/真机验证）中全部通过，方可声明布局架构达标：

| 编号 | 验收项 | 测试视口 / 条件 | 定量判定标准（Pass Criteria） |
| :--- | :--- | :--- | :--- |
| **AC-LAY-01** | **7 区固定 Chrome 高度预算** | `1280×720`、`1440×900`（纯文档 + 已纳入生命周期文档） | `topTabbar.height === 40`，`docBar.height === 38`，`statusBar.height === 26`；三者总高 `=== 104px`（严格 `<= 104px`，零额外 `34px` 固定栏）；左面板头、中区 `doc-bar`、右面板头三者 `getBoundingClientRect().top` 与 `.height` 误差 `<= 1px` |
| **AC-LAY-02** | **默认态、对称导轨与零重排面板切换** | `1280×720`、`1440×900` | `leftDock.width === 42`，`rightDock.width === 42`，`leftPanel.width === 248`，`rightPanel` 默认不可见（`display: none` 且带 `inert`）；展开右面板后 `rightPanel.width === 288`；左右面板外框 `getComputedStyle().transitionProperty` 不含 `width` / `inline-size` / `all` |
| **AC-LAY-03** | **左面板调宽无裁剪、联合夹紧与无障碍** | `1280×720`、`1440×900`（含缩窄视口与刷新恢复） | `.pane-resizer` 左右 `7px` 热区均不被父级 `overflow` 裁切（画布侧 `x = leftPanelRect.right + 2` 命中 `col-resize`）；左面板在 `[200, 360]` 内夹紧，且任意视口缩放与双开组合下经 `reconcileDockedPaneWidths` 保持 `centerStage.width >= 420`；收起左面板后 `.pane-resizer` 脱离 Tab 顺序；双击或 `Enter` 准确复位 `248px` |
| **AC-LAY-04** | **零嵌套纵向双滚动条与 `Split` 零死锁** | 全部 5 类视图及 `Split` 模式（含 `1280×720` 双面板齐开 `centerStage = 660px`） | 遍历 DOM 中所有非 `<dialog>` 元素：从任意叶节点向上至 `document.documentElement`，纵向实际可滚动容器数量 **`<= 1`**；在 `1280×720` `Split` 模式展开右侧面板后长文档仍可由 `.workspace-main` 正常纵向滚至文末（零滚动死锁）；`Split` 拖至 `0.30` / `0.70` 时 `scrollWidth <= clientWidth`（零 `1px` 溢出） |
| **AC-LAY-05** | **`1280×720` 导轨零底部裁切** | `1280×720`（开启生命周期且含全部 5 顶 + 2 底常驻槽位） | 左、右 `.dock-rail` 内最后一枚按钮的 `bottom <= railRect.bottom`，且 `rail.scrollHeight <= rail.clientHeight`（左导轨内容高 `<= 291px`，右导轨 `<= 279px`） |
| **AC-LAY-06** | **深层递归树第 7 层封顶、虚线导引与 Windows 净宽** | `left-panel` `248px`（含经典 `10px` 滚动条）构造深度 `1..12` 层含复合状态节点树 | 1-based 第 `1–6` 层 `padding-inline-start` 依次为 `4, 18, 32, 46, 60, 74px`；第 `7–12` 层（`data-capped="true"`）均锁定 `74px`、渲染第 5 槽垂直虚线导引与 `L7`–`L12` 单槽微标；hover/active 时引导线零消失且 `+` 按钮零重叠；第 12 层 `.tree-label` 渲染宽度 **`>= 85px`**；启用「聚焦此子树」后焦点节点直接子项重置为 **`4px`** 缩进 |
| **AC-LAY-07** | **`.doc-bar` 极窄收拢、块操作槽与产物定高** | `1440×900`、`1280×720`、模拟 `centerStage = 420px` | `centerStage = 420px` 下 `.doc-bar` 零水平裁切（`scrollWidth <= clientWidth`）；桌面态 `.block-gutter` 的 `rect.left >= workspaceMainRect.left + 8`；独立文档流态 HTML 产物 `<iframe>` 渲染高度 `>= 480px`（不坍塌至 `150px`）；Board 超过 4 阶段列时仅水平滚动、零列内嵌套纵向滚动 |
| **AC-LAY-08** | **紧凑桌面与平板覆层抽屉及层级正确性** | `1180×768`、`1024×768`、`820×1180` | `1024px–1279px` 展开右面板不改变 `centerStage.width`（覆层 `right: 42px`），且点击右面板内任意控件命中面板而非遮罩（验证 `--z-backdrop (35) < --z-drawer-right (40)`）；`769px–1023px` 展开左抽屉自动关闭右抽屉（互斥展开） |
| **AC-LAY-09** | **移动端 PWA 触控热区、模态抽屉与双端虚拟键盘** | `390×844`（`safe-area-inset-bottom: 34px`；模拟 Android `resizes-visual`/`resizes-content` 与 iOS `visualViewport` 偏移） | 顶栏 `44px`，文档栏 `44px`（核心触控控件 `>= 44×44px`），底栏 `52px + 34px = 86px`（恒定 `4` 槽均衡）；展开移动抽屉后全高覆盖底栏（`z-index > 30`）且底层含底栏均带 `inert`；弹出软键盘后双端均触发 `body.is-vkb-open` 隐藏底栏，iOS 滚动时不闪现底栏，双指缩放（`scale > 1.01`）不压扁视口 |
| **AC-LAY-10** | **Top Layer 模态、令牌门禁与滚动穿透** | `1280×720`、`390×844` + CI 静态扫描 | 打开 `⌘K` / `modal-dialog` 后位于 Top Layer、遮盖全部固定栏与抽屉，内部滚至底时不驱动底层 `.workspace-main` 发生 `scrollTop` 变化，关闭后焦点准确归还触发按钮；`lint-design-tokens.mjs` 扫描本规范全部引用 CSS 变量 `0` 未注册报错 |
