# 动效与微交互设计规范（Motion Design）

| 属性 | 说明 |
| :--- | :--- |
| **文档编号** | `DESIGN-04`（`docs/design/04-motion-design.md`） |
| **所属产品** | Budde Workspace |
| **适用范围** | 开源核心仓库（`L0`–`L2`）桌面端 Web 工作区、中屏/平板适配与移动端渐进式网页应用（Progressive Web App, PWA） |
| **权威角色** | 全仓动效时长、缓动曲线、合成器渲染契约及减弱动态效果（Reduced Motion）降级策略的**唯一权威源（Single Source of Truth, SSOT）** |
| **视觉与布局基线** | 精密日光色板（Precision Daylight Palette，浅/深语义令牌双模与未来多主题就绪）；对称双 `42px` 停靠导轨、`40px` 多文档标签栏、`248px` 单空间递归文档树（可调 `200px–360px`）、`38px` 紧凑文档栏、`288px` 按需右侧检视面板（默认关闭，可调 `260px–420px`）、`26px` 底部状态栏；四档闭合断点（`>= 1280px` / `1024px–1279px` / `769px–1023px` / `<= 768px`）及移动端 `52px + env(safe-area-inset-bottom)` 四栏底部导航与覆层抽屉 |
| **关联规格** | [`DESIGN.md`](../../DESIGN.md) · [`02-ui-ux-and-interaction.md`](./02-ui-ux-and-interaction.md) · [`03-layout-specification.md`](./03-layout-specification.md) · [`06-frontend-technical-spec.md`](./06-frontend-technical-spec.md) · [`00-master-prd.md`](../prd/00-master-prd.md) · [`01`–`05` PRD](../prd/01-workspace-and-node-core.md) |

---

## 1. 文档定位与动效设计原则

Budde Workspace 是面向高强度阅读、长文撰写、递归知识组织与人工智能代理（AI Agent）审阅的自托管生产力工作区。动效在本系统中的唯一工程职责是**传递空间层级归属与确认异步状态变更**，绝不承担装饰或娱乐功能。

本规范确立四项不可违背的动效设计公理：

1. **速度优先于表演（Speed Over Spectacle）**：用户每日触发百次以上的高频核心操作必须维持 `0ms` 瞬时响应，杜绝为“视觉流畅”牺牲操作吞吐率。
2. **克制且收敛（Restrained & Settled）**：全工作区交互过渡时长严格封顶于 `200ms` 以内；采用快启缓收的减速曲线，严禁超调回弹（Overshoot / Bounce）与无限循环闪烁。
3. **合成器优先（Compositor-Only Performance）**：所有空间位移动画与长时渐隐严格限定在图形处理器（Graphics Processing Unit, GPU）合成器线程（Compositor Thread）执行，仅对 `transform` 与 `opacity` 做插值，禁止通过物理或逻辑布局属性动画触发布局重排（Layout Reflow）导致正文排版抖动。
4. **无障碍等效传达（Reduced-Motion Parity）**：遵循网页内容无障碍指南（Web Content Accessibility Guidelines, WCAG）2.2 要求，在用户开启减弱动态效果（Reduced Motion）时移除全部空间位移、缩放、平滑滚动与骨架扫光，同时通过令牌级时长收敛保留不透明度（Opacity）与语义色状态反馈，确保状态变化完整可感知。

> **跨文档权威裁决与同步约束**：
> - 本规范与 [`DESIGN.md`](../../DESIGN.md) 共享全部颜色与层级语义令牌（组件样式严禁裸写 `#hex` / `rgba()` 或无序 `z-index`）；
> - 响应式四档断点、面板宽度变量（`--left-panel-w` / `--right-panel-w`）与安全区变量（`--safe-bottom`）严格以 [`DESIGN-03`](./03-layout-specification.md) 为基线，同时 **`DESIGN-03` §2.4 面板过渡须遵循本规范 §4.2 零连续重排方案（移除 `.left-panel`/`.right-panel` 的 `transition: inline-size`，并将 `.pane-resizer` 过渡令牌化）**，且 **`DESIGN-03` §6.3 软键盘聚焦滚动须遵循本规范 §3.4 `getScrollBehavior()`**；
> - 减弱动态效果策略与 `<dialog>` 退场契约由本规范统一定口径，**[`DESIGN-06`](./06-frontend-technical-spec.md) §5.3.3 须移除全局 `0.01ms` 一刀切压缩规则**、§1.4 `web/src/shared/ui/Dialog.tsx` 须对接本规范 §5.3 的受控退场与代际守卫实现；
> - 全仓骨架屏防闪烁延迟阈值统一收敛为 **`150ms`**（[`DESIGN-02`](./02-ui-ux-and-interaction.md) §9.3.2 同步对齐至 `150ms`）。

---

## 2. 动效分级与零延迟决策策略（Motion Triage Policy）

为防止工程师在评审或实现阶段凭主观感觉随意添加 `transition`，所有界面交互必须先通过三级动效分诊（Motion Triage）判定是否允许存在动画时长。

### 2.1 动效准入决策流程

```mermaid
flowchart TD
    A["新交互或状态变更需求"] --> B{"日均触发频次是否 >= 100 次/日 或涉及键盘/文本输入流?"}
    B -->|"是"| T0["归入 T0 零延迟层: 0ms 瞬时切换 (禁止任何过渡动画)"]
    B -->|"否"| C{"是否改变空间层级 (浮层/抽屉/模态/拖拽) 或需要异步状态确认?"}
    C -->|"否"| T0
    C -->|"是"| D{"是否仅使用 transform / opacity 或极轻颜色反馈 (零布局重排)?"}
    D -->|"否"| E["重构实现方案: 拆分为单帧布局切换 + 合成层内容过渡, 或改为覆层位移"]
    E --> D
    D -->|"是"| F{"交互作用域属于局部微反馈/浮层还是跨区面板/模态?"}
    F -->|"按压/开关/锚点浮层/横幅淡入"| T1["归入 T1 微交互与浮层层: 100ms - 160ms"]
    F -->|"覆层抽屉/看板重排/模态对话框"| T2["归入 T2 空间与顶层切换层: 180ms - 200ms"]
```

### 2.2 三级动效分级矩阵（Authoritative Triage Matrix）

| 分级 | 时长范围 | 适用准则 | 典型交互场景（强制对齐 PRD 与四档断点） | 禁止行为 |
| :--- | :---: | :--- | :--- | :--- |
| **`T0` 零延迟即时层（Instant）** | **`0ms`** | 日均触发 `100+` 次的导航、打字、聚焦与模式切换；任何超过 `16ms` 的插值都会累积为可感知迟滞 | 1. **`⌘K` / `Ctrl+K` 全局命令面板**唤起、实时检索结果刷新与 `↑`/`↓` 选中行移动；<br>2. **`40px` 多文档标签栏**切换活动标签页与新建/关闭标签重排；<br>3. **`248px` 单空间递归文档树**节点选中切换、父子分支展开/折叠与树内过滤输入；<br>4. **编辑器文本输入**、输入法组合态（IME Composition）、光标移动与文本选区变化；<br>5. **`38px` 紧凑文档栏**三视图模式切换（`编辑 \| 分栏 \| 源码`，对应 `PRD-02` `Edit \| Split \| Source`）与 HTML 产物 `Preview \| Source` 切换；<br>6. **键盘焦点轮廓（`:focus-visible`）**出现与转移；<br>7. **浅色/深色主题全站切换**（通过原子帧守卫消除多组件异步变色残影）；<br>8. **面板拖拽调宽（`.pane-resizer` 拖动期）**与 **移动端抽屉跟手滑动期**。 | 严禁给上述操作附加延迟淡入、高度折叠动画、标签下划线滑行动画或焦点框渐显。 |
| **`T1` 微交互与锚点浮层层（Micro & Popover）** | **`100ms`–`160ms`** | 低频触发的状态确认与依附于触发器的局部浮层，需明确“从何处展开”与“已被按下” | 1. 按钮按压反馈（`100ms`，统一绑定 `[data-pressable]` 原语）；<br>2. 开关控件（`.toggle-switch`）滑块切换、面板分隔手柄悬停显色（`.pane-resizer`）、块级悬停操作区（`.block-gutter`）显现与非模态横幅（`ConflictBanner` / `EditWithFallback`）内层淡入（`140ms`）；<br>3. 下拉菜单（空间切换器、新建菜单、更多操作）、`/` 斜杠插入浮层（`.slash-popover`）、选区浮动格式栏与 `38px` 顶栏生命周期胶囊浮层（`160ms`）；<br>4. HTML 产物全屏覆盖层（`ArtifactFullscreenOverlay`）纯透明显现（`160ms`）与悬浮退出条显隐（`140ms`）；<br>5. 轻提示通知（Toast）进出场（`160ms` / `140ms`）；<br>6. 控件悬停态背景色与前景色切换（`140ms`，仅颜色绘制，零几何位移）。 | 严禁从 `scale(0)` 放大；严禁对含 `<iframe>` 容器做 `scale` 缩放；严禁超过 `160ms` 阻塞连续点击。 |
| **`T2` 空间层级与顶层模态层（Spatial & Modal）** | **`180ms`–`200ms`** | 显著改变视觉层次或空间坐标的操作，需要短促连续位移维持用户的空间心智映射 | 1. **覆层抽屉滑入滑出（`180ms`）**：紧凑桌面（`1024px–1279px`）右侧 `288px` 覆层面板、平板（`769px–1023px`）左右互斥覆层抽屉（左 `264px` / 右 `288px`）及移动端 PWA（`<= 768px`）左右互斥抽屉（左 `min(272px, 82dvw)` / 右 `min(300px, 86dvw)`）；<br>2. **停靠面板内层合成显影（`180ms`）**：桌面左面板（`>= 1024px`）与右面板（`>= 1280px`）展开后的内部内容纯合成淡入（外框轨道本身为 `0ms` 单帧落位）；<br>3. **看板视图（`PRD-03` Board View）**卡片拖拽落位、同列重排位移动画与 `409` 冲突回退（`180ms`）；<br>4. **标准确认/表单模态 `<dialog>`**（快速捕获 `⌥⇧N`、原子阶段/类型迁移弹窗、跨空间出站降级确认、空间删除确认、HTML 产物上传与冲突合并弹窗）的顶层进出场（`200ms`）。 | 严禁交互动画总时长超过 `200ms`；严禁动画化面板 `width` / `inline-size` 触发正文连续重排。 |
| **`T-Async` 非阻塞异步提示层（Non-Blocking Signals）** | **`1200ms`（单次） / `1600ms`（低对比微光）** | 不阻塞任何用户输入的只读视觉引导，强调“单次收敛”或“延迟显现” | 1. Agent Inbox / 深链接（`?diff={rev}#{heading_slug}`、`?proposal={id}`）跳转定位后的**单次纯合成高亮收敛**（`1200ms`，仅执行 `1` 次后回归静默态）；<br>2. 异步加载超过 `150ms` 阈值后触发的骨架屏低对比扫光（`1600ms`）。 | 严禁任何无限闪烁、呼吸红点或持续跳动的未读徽标。 |

---

## 3. 动效令牌体系与缓动规范（Motion Tokens & Easing Curves）

全工作区严禁在组件样式表中硬编码毫秒数、`cubic-bezier(...)` 数值、裸色值或散落 `z-index`，所有动画参数必须统一引用下述语义令牌（存放于 `web/src/shared/tokens/`，与 `DESIGN-06` §1.2 目录结构严格对齐）。

### 3.1 时长令牌表（Duration Tokens）

| CSS 令牌名 | 标准值 | `reduce` 覆写值 | 语义分级 | 标准适用对象 |
| :--- | :---: | :---: | :---: | :--- |
| `--dur-instant` | `0ms` | `0ms` | `T0` | `⌘K` 打开/过滤、多标签切换、树节点切换、打字、三视图模式切换、`:focus-visible` 焦点环、停靠面板轨道落位、拖拽跟手态 |
| `--dur-press` | `100ms` | `0ms` | `T1` | 按钮按压缩放（`scale(0.98)`）、看板卡片拾起抬升 |
| `--dur-micro` | `140ms` | `100ms` | `T1` | 控件 hover 背景/墨色过渡、`.toggle-switch` 开关、`.pane-resizer` 悬停指示、`.block-gutter` 显现、非模态横幅淡入、Toast 退场、看板落点列高亮 |
| `--dur-popover` | `160ms` | `100ms` | `T1` | 空间切换下拉、新建/更多菜单、`/` 斜杠命令浮层、选区浮动格式栏、生命周期快捷浮层、产物全屏纯透明过渡、Toast 进场 |
| `--dur-panel` | `180ms` | `100ms` | `T2` | 紧凑桌面/平板/移动端覆层抽屉滑入滑出、停靠面板内层合成显影、看板卡片先测后反演播放（First, Last, Invert, Play, FLIP）落位与冲突回退、覆层遮罩淡入 |
| `--dur-modal` | `200ms` | `100ms` | `T2` | 原生 `<dialog>` 标准模态框（快速捕获、原子迁移、跨空间确认、删除确认、冲突合并、上传弹窗）顶层进出场与 `::backdrop` 过渡 |
| `--dur-diff-settle` | `1200ms` | `1200ms`（静态驻留后 `100ms` 淡出） | `T-Async` | Agent Diff 变更段落与深链接 `#heading-slug` 锚点定位后的**单次**纯合成遮罩淡出（非阻塞、不可循环） |
| `--dur-skeleton` | `1600ms` | 禁用扫光 | `T-Async` | 骨架屏微光单周期扫过时长（仅在加载超 `150ms` 且非 `reduce` 时启用） |
| `--dur-reduced-fade` | `100ms` | `100ms` | 无障碍 | `@media (prefers-reduced-motion: reduce)` 下保留的极简透明度/颜色状态确认时长 |

### 3.2 缓动曲线令牌表（Easing Curve Tokens）

| CSS 令牌名 | 贝塞尔曲线定义 | 运动特征 | 适用场景 |
| :--- | :--- | :--- | :--- |
| `--ease-out` | `cubic-bezier(0.23, 1, 0.32, 1)` | 起始瞬时响应，末端平滑收敛 | **所有进场、退场与交互反馈默认曲线**：浮层展开、抽屉滑入、模态进出场、按钮按压、Toast 显隐、HTML 产物指标条缩放 |
| `--ease-in-out` | `cubic-bezier(0.4, 0, 0.2, 1)` | 前 `25%` 即推进约 `22%` 有效位移（无起步迟钝感），末端干脆收敛 | **屏幕内既有元素的坐标迁移**：`.toggle-switch` 滑块切换、看板卡片 FLIP 同列/跨列落位与 `409` 冲突原路回退 |
| `--ease-linear` | `linear` | 匀速插值 | **严格限定**于非交互式骨架屏微光扫过（`skeleton`）、抽屉关闭 `visibility` 延迟切换与单次透明度线性收尾，禁止用于任何点击或空间位移交互 |

### 3.3 严禁模式红线（Explicit Prohibitions）

1. **严禁使用 `ease-in`（及任何前半段过缓曲线）**：前半段迟缓（如 `ease-in` 或四次对称曲线）在前 `50ms–80ms` 内几乎无可见位移，会让桌面端知识工作台呈现明显迟钝感。
2. **严禁使用 `transition: all`**：
   - 会意外触发 `width`、`inline-size`、`height`、`padding`、`border-width` 等布局属性过渡，引发重排抖动；
   - 在切换 `light-dark()` 浅/深色主题时，会导致不同元素以不同时长渐变为浑浊中间色；
   - 必须在 `transition-property` 中显式枚举受控属性（如 `opacity, transform`）。
3. **严禁使用超调回弹曲线**：禁止出现控制点 $y > 1$ 或 $y < 0$ 的贝塞尔曲线，保持精密日光工具界面的克制专业气质。
4. **严禁在组件动效 CSS 中硬编码颜色与 `z-index`**：本规范依赖 [`DESIGN.md`](../../DESIGN.md) 与 [`DESIGN-03`](./03-layout-specification.md) §7.1 注册的语义令牌；除既有 `--backdrop-modal` 与 `--z-*` 外，须在 `web/src/shared/tokens/semantic.css`（及 `DESIGN.md` §2.1）补充注册以下两项语义色令牌，供本规范各组件消费：

| 新增语义令牌（定义于 `semantic.css`） | 浅色值（Light） | 深色值（Dark） | 使用组件 |
| :--- | :--- | :--- | :--- |
| `--backdrop-drawer` | `rgba(15, 23, 42, 0.28)` | `rgba(0, 0, 0, 0.52)` | 覆层抽屉背景遮罩（`.drawer-backdrop`） |
| `--skeleton-shimmer` | `rgba(255, 255, 255, 0.55)` | `rgba(255, 255, 255, 0.06)` | 骨架屏合成层微光渐变中点（`.skeleton-block::after`） |

### 3.4 规范令牌实现定义（CSS & TypeScript Contract）

```css
/* web/src/shared/tokens/motion.css — Budde Workspace 动效权威令牌 */
:root {
  /* 1. Durations */
  --dur-instant: 0ms;
  --dur-press: 100ms;
  --dur-micro: 140ms;
  --dur-popover: 160ms;
  --dur-panel: 180ms;
  --dur-modal: 200ms;
  --dur-diff-settle: 1200ms;
  --dur-skeleton: 1600ms;
  --dur-reduced-fade: 100ms;

  /* 2. Easing Curves (Forbid ease-in, quartic lag & overshoot) */
  --ease-out: cubic-bezier(0.23, 1, 0.32, 1);
  --ease-in-out: cubic-bezier(0.4, 0, 0.2, 1);
  --ease-linear: linear;

  /* 3. Skeleton Delay Guard (全仓统一 150ms) */
  --delay-skeleton-show: 150ms;
}

/* 减弱动态效果令牌级收敛：无需在每个组件重复覆写时长，全站自动对齐 0ms / 100ms */
@media (prefers-reduced-motion: reduce) {
  :root {
    --dur-press: var(--dur-instant);
    --dur-micro: var(--dur-reduced-fade);
    --dur-popover: var(--dur-reduced-fade);
    --dur-panel: var(--dur-reduced-fade);
    --dur-modal: var(--dur-reduced-fade);
  }
}

/* 禁止无条件开启全局 scroll-behavior: smooth；滚动行为由 getScrollBehavior() 统一按偏好分流 */
html {
  scroll-behavior: auto;
}

/* 主题切换原子帧守卫：切换 light/dark 时瞬时禁用全部过渡，配合强制样式提交与 rAF 精准撤销 */
:root[data-theme-switching] *,
:root[data-theme-switching] *::before,
:root[data-theme-switching] *::after {
  transition-duration: var(--dur-instant) !important;
}
```

```ts
// web/src/shared/tokens/motion.ts — JS / Web 动画接口（Web Animations API, WAAPI）/ 拖拽与滚动编排共享契约
export const MOTION_DURATION_MS = {
  instant: 0,
  press: 100,
  micro: 140,
  popover: 160,
  panel: 180,
  modal: 200,
  diffSettle: 1200,
  skeleton: 1600,
  reducedFade: 100,
} as const;

export const MOTION_EASING = {
  out: 'cubic-bezier(0.23, 1, 0.32, 1)',
  inOut: 'cubic-bezier(0.4, 0, 0.2, 1)',
  linear: 'linear',
} as const;

export const SKELETON_SHOW_DELAY_MS = 150;

export type MotionDurationKey = keyof typeof MOTION_DURATION_MS;
export type MotionEasingKey = keyof typeof MOTION_EASING;

/** 实时检测系统减弱动态效果偏好 */
export function prefersReducedMotion(): boolean {
  return (
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia('(prefers-reduced-motion: reduce)').matches
  );
}

/**
 * 统一滚动行为契约：所有深链接 #heading-slug 跳转、Alt+]/[ Diff 跳转与移动端软键盘聚焦滚动
 * 必须调用此函数，确保 prefers-reduced-motion: reduce 下严格降级为 'instant'。
 */
export function getScrollBehavior(): ScrollBehavior {
  return prefersReducedMotion() ? 'instant' : 'smooth';
}

/**
 * 主题切换原子帧守卫：通过强制同步样式提交（offsetHeight）确保 transition-duration: 0ms
 * 在当前帧实际生效后再于下一动画帧移除属性，杜绝单帧合并导致的抑制失效。
 */
export function applyThemeSchemeAtomically(scheme: 'light' | 'dark' | 'system'): void {
  const root = document.documentElement;
  root.setAttribute('data-theme-switching', '');
  root.dataset.scheme = scheme;
  const meta = document.querySelector<HTMLMetaElement>('meta[name="color-scheme"]');
  if (meta) {
    meta.content = scheme === 'system' ? 'light dark' : scheme;
  }
  // 强制浏览器同步提交本帧样式，防止添加与移除被合入同一渲染帧
  void root.offsetHeight;
  window.requestAnimationFrame(() => {
    root.removeAttribute('data-theme-switching');
  });
}
```

---

## 4. GPU 合成性能契约与防布局抖动策略（GPU-Composited Performance Contract）

### 4.1 渲染管线约束与允许属性白名单

浏览器渲染帧经历 `Style → Layout → Paint → Composite` 四个阶段。任何触及 `Layout` 阶段的逐帧动画在长文编辑（`ProseMirror` + `CodeMirror 6` + `Mermaid` / `KaTeX` 块）场景下都会造成主线程阻塞与明显掉帧。

```mermaid
flowchart LR
    subgraph FORBIDDEN["禁止动画路径 (每帧触发 Layout + Paint 抖动)"]
        F1["修改 width / inline-size / height / block-size / inset / margin / padding / grid-template-columns"] --> F2["主线程 Layout 重排与长文行回流"]
        F2 --> F3["Paint 重绘与文本栅格化"]
        F3 --> F4["Composite 合成 (易跌破 30 FPS)"]
    end

    subgraph ALLOWED["允许动效路径 (GPU 合成器直通)"]
        A1["仅修改 transform / opacity"] --> A2["跳过 Layout 与 Paint"]
        A2 --> A3["GPU Compositor Thread 合成 (稳定 60 / 120 FPS)"]
    end
```

| 属性类别 | 具体 CSS 属性（含物理与逻辑属性） | 管线层级 | 规范判定 |
| :--- | :--- | :--- | :--- |
| **空间运动（强制白名单）** | `transform`（`translate3d` / `translateX` / `translateY` / `scale` / `scaleX`）、`opacity` | Composite Only | **唯一允许**用于位移、显隐、缩放、滑出与单次高亮渐隐的属性 |
| **顶层离散伴随属性** | `display`、`overlay`（仅搭配独立声明的 `transition-behavior: allow-discrete`）；`visibility`（仅用于抽屉关闭延迟隐藏） | Top-Layer / Visibility Lifecycle | **仅允许**用于原生 `<dialog>`、`[popover]` 顶层退出保活与覆层抽屉焦点隔离 |
| **非几何态轻量着色** | `background-color`、`color`、`border-color`、`box-shadow`（仅静态层级切态，严禁大面积实时模糊或长时关键帧动画） | Paint Only（零 Layout） | 仅允许在 `<= 140ms` 的按钮/行/手柄 hover 与看板落点边框高亮中使用 |
| **绝对禁止动画属性** | **物理布局属性**：`width`、`height`、`min-width`、`max-width`、`min-height`、`max-height`、`top`、`right`、`bottom`、`left`、`margin`、`margin-*`、`padding`、`padding-*`、`border-width`、`font-size`、`grid-template-columns`、`grid-template-rows`、`background-position`<br>**逻辑布局属性**：`inline-size`、`block-size`、`min-inline-size`、`max-inline-size`、`min-block-size`、`max-block-size`、`inset`、`inset-inline`、`inset-inline-start`、`inset-inline-end`、`inset-block`、`inset-block-start`、`inset-block-end`、`margin-inline*`、`margin-block*`、`padding-inline*`、`padding-block*`、`border-inline-width`、`border-block-width` | Layout / Full Repaint | **CI 静态门禁（`GATE-MOT-03`）一票否决**，严禁出现在任何 `transition-property` 或 `@keyframes` 中 |

### 4.2 核心工程演进：彻底消除 `left-panel` 与 `right-panel` 折叠时的正文重排抖动

在早期原型（`v3-app.css`）与初版布局草案中，`.left-panel` 与 `.right-panel` 曾对 `width` 或 `inline-size` 声明 `160ms` 过渡。在生产工作区中，该方案存在严重结构缺陷：

- 中央 `.workbench-body` 为五列网格 `grid-template-columns: 42px auto minmax(0, 1fr) auto 42px`。
- 当左侧目录树或右侧检视面板在 `160ms` 内逐帧插值 `width` / `inline-size` 时，中央 `minmax(0, 1fr)` 在 `60Hz` 屏幕下连续经历 `10` 次（`120Hz` 下 `19` 次）宽度变更，迫使 `800px` 阅读画布内的全部 Markdown 段落、代码块、GFM 表格、`Split` 双栏 CodeMirror 6 视口与 `ResizeObserver` 逐帧重新折行，产生剧烈的水平排版抖动（Prose Reflow Jitter）与掉帧。

**生产级双模式无抖动架构（严格对齐 `DESIGN-03` §6.1 四档闭合断点）**：

| 视口与停靠模式 | 适用条件（四档闭合断点） | 面板外框几何行为 | 视觉动效与性能结果 |
| :--- | :--- | :--- | :--- |
| **模式 A：桌面停靠推挤态（Desktop Docked Snap）** | 左面板：`>= 1024px`（Desktop Wide/Standard & Compact Desktop）；<br>右面板：`>= 1280px`（Desktop Wide/Standard） | 外框轨道执行 **`0ms` 单帧瞬时落位**（仅在打开/关闭瞬间触发 **1 次**确定性布局计算，零中间帧重排）；宽度严格复用 `DESIGN-03` 可调令牌 `--left-panel-w`（`200px–360px`）与 `--right-panel-w`（`260px–420px`） | 展开时，面板内部包裹层 `.panel-inner`（声明 `contain: layout style paint`）执行 `--dur-panel (180ms)` 的纯合成器显现（`opacity: 0 -> 1` + `translateX(±8px) -> 0`）；收起时 `0ms` 瞬时关闭。内层入场动画严格限定在对应停靠媒体查询内，**绝不与中屏/平板/移动端覆层抽屉叠加触发**。 |
| **模式 B：中屏、平板与移动端覆层抽屉态（Overlay Slide Drawer）** | 紧凑桌面（`1024px–1279px`）：仅右面板（`right: var(--dock-rail-w)`）；<br>平板（`769px–1023px`）：左右面板互斥（左 `left: var(--dock-rail-w)` 宽 `264px`，右 `right: var(--dock-rail-w)` 宽 `288px`）；<br>移动端 PWA（`<= 768px`）：左右面板互斥（左 `min(272px, 82dvw)`，右 `min(300px, 86dvw)`） | 脱离文档流（`position: fixed`），宽度保持恒定，绝不挤压底层画布；覆盖层位于 `--z-drawer-right (40)` / `--z-drawer-left (45)`，严格高于遮罩 `--z-backdrop (35)` | 纯 GPU 合成器位移：`transform: translateX(±100%) -> translateX(0)`（停靠导轨旁位移为 `calc(±100% ± var(--dock-rail-w))` 确保完全退出视口），耗时 `--dur-panel (180ms)`，`--ease-out`；底层画布 **`0` 次 Layout 重排**。 |

```css
/* 生产级停靠态左右面板无重排实现（取代原型 width 与布局草案 inline-size 过渡） */
.left-panel,
.right-panel {
  /* 严禁对 width / inline-size 设置 transition */
  display: none;
  flex-direction: column;
  block-size: 100%;
  min-block-size: 0;
  overflow: hidden;
  background: var(--bg-panel);
  contain: layout style paint;
}

.left-panel.is-open {
  display: flex;
  inline-size: clamp(
    var(--left-panel-min, 200px),
    var(--left-panel-w, 248px),
    var(--left-panel-max, 360px)
  );
  border-inline-end: 1px solid var(--border);
}

.right-panel.is-open {
  display: flex;
  inline-size: clamp(
    var(--right-panel-min, 260px),
    var(--right-panel-w, 288px),
    var(--right-panel-max, 420px)
  );
  border-inline-start: 1px solid var(--border);
}

.left-panel > .panel-inner,
.right-panel > .panel-inner {
  display: flex;
  flex-direction: column;
  block-size: 100%;
  min-block-size: 0;
  opacity: 1;
}

/* 仅在左面板处于停靠态 (>=1024px) 时启用内层合成显影，避免与平板/移动抽屉双重动画 */
@media (min-width: 1024px) and (prefers-reduced-motion: no-preference) {
  .left-panel.is-open > .panel-inner {
    animation: budde-panel-reveal-left var(--dur-panel) var(--ease-out) both;
  }
}

/* 仅在右面板处于停靠态 (>=1280px) 时启用内层合成显影，避免与中屏/平板/移动抽屉双重动画 */
@media (min-width: 1280px) and (prefers-reduced-motion: no-preference) {
  .right-panel.is-open > .panel-inner {
    animation: budde-panel-reveal-right var(--dur-panel) var(--ease-out) both;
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
```

### 4.3 其余原型遗留布局动画升级与 `will-change` 防泄漏治理

1. **HTML 产物进度/指标条（`.bar-fill`）**：将原型中 `transition: width 240ms` 升级为 `transform: scaleX(var(--ratio))` + `transform-origin: left center` + `transition: transform var(--dur-modal) var(--ease-out)`，彻底消除统计柱切换（`10K / 50K / 100K`）时的布局重排。
2. **`will-change` 显存防膨胀与 `transitioncancel` 防泄漏守卫**：
   - 严禁在静态样式表中对重复列表项（`.tree-row`、`.doc-tab`、`.board-card`）常驻声明 `will-change: transform`，避免大文档树（`1,000+` 节点）或大型看板触发 GPU 纹理内存爆炸；
   - 仅在指针按下拖拽手柄或覆层抽屉启动过渡前动态挂载 `[data-animating="true"] { will-change: transform, opacity; }`；
   - 清理逻辑**必须同时监听 `transitionend`、`transitioncancel`、`pointerup`、`pointercancel` 并叠加 `durationMs + 100ms` 安全超时兜底**，彻底防止主题切换（`data-theme-switching` 强制归零过渡触发 `transitioncancel`）或手势中断导致 `will-change` 永久滞留：

```ts
// web/src/shared/tokens/willChangeGuard.ts
export function markAnimatingWithGuard(el: HTMLElement, maxDurationMs: number): () => void {
  el.setAttribute('data-animating', 'true');
  let cleaned = false;
  const ac = new AbortController();

  const cleanup = () => {
    if (cleaned) return;
    cleaned = true;
    window.clearTimeout(timer);
    ac.abort();
    el.removeAttribute('data-animating');
  };

  const timer = window.setTimeout(cleanup, maxDurationMs + 100);
  const opts = { signal: ac.signal, passive: true };
  el.addEventListener('transitionend', cleanup, opts);
  el.addEventListener('transitioncancel', cleanup, opts);
  window.addEventListener('pointerup', cleanup, opts);
  window.addEventListener('pointercancel', cleanup, opts);
  return cleanup;
}
```

---

## 5. 组件动效编排目录（Component Choreography Catalog）

本节覆盖 Budde Workspace 全部核心交互组件的标准动效编排。所有空间位移与缩放均遵循“**默认静态，`@media (prefers-reduced-motion: no-preference)` 渐进增强空间运动**”原则；在 `prefers-reduced-motion: reduce` 下，§3.4 `:root` 令牌覆写会自动将所有交互过渡时长收敛至 `0ms` 或 `--dur-reduced-fade (100ms)`。

### 5.1 按钮按压反馈与开关控件（Button Tactile Press & Toggle Switch）

- **适用对象**：通过 `web/src/shared/ui/Button.tsx` 统一挂载的 `[data-pressable]` 原语与全部实体/图标按钮变体（`.btn-primary`、`.btn-primary-xs`、`.btn-outline`、`.btn-subtle-sm`、`.btn-subtle-xs`、`.btn-danger-outline`、`.dock-btn`、`.icon-btn`、`.mini-icon-btn`），以及空间出站策略与分享开关（`.toggle-switch`）。
- **排除对象**：纯文本链接（`.crumb-link`、`.inline-wikilink`）、树目录行（`.tree-row`）、多文档标签页（`.doc-tab`）**禁止**施加按压缩放，避免高频导航产生视觉晃动。

```css
:is(
  [data-pressable],
  .btn-primary,
  .btn-primary-xs,
  .btn-outline,
  .btn-subtle-sm,
  .btn-subtle-xs,
  .btn-danger-outline,
  .dock-btn,
  .icon-btn,
  .mini-icon-btn
) {
  transition-property: background-color, color, border-color;
  transition-duration: var(--dur-micro);
  transition-timing-function: var(--ease-out);

  @media (prefers-reduced-motion: no-preference) {
    transition-property: background-color, color, border-color, transform;
    transition-duration: var(--dur-micro), var(--dur-micro), var(--dur-micro), var(--dur-press);
  }
}

@media (prefers-reduced-motion: no-preference) {
  :is(
    [data-pressable],
    .btn-primary,
    .btn-primary-xs,
    .btn-outline,
    .btn-subtle-sm,
    .btn-subtle-xs,
    .btn-danger-outline,
    .dock-btn,
    .icon-btn,
    .mini-icon-btn
  ):active:not(:disabled):not([aria-disabled="true"]) {
    transform: scale(0.98);
  }
}

/* 空间出站策略 / 密码保护开关：屏幕内滑块位移使用 --ease-in-out，reduce 模式下自动无位移 0ms 落终态 */
.toggle-switch {
  transition: background-color var(--dur-micro) var(--ease-out);
}
.toggle-switch::after {
  transform: translateX(0);
  @media (prefers-reduced-motion: no-preference) {
    transition: transform var(--dur-micro) var(--ease-in-out);
  }
}
.toggle-switch.is-on::after,
.toggle-switch[aria-checked="true"]::after {
  transform: translateX(15px);
}
```

### 5.2 锚点感知下拉菜单、斜杠命令浮层与浮动格式栏（Origin-Aware Popovers — Radix & Native Dual Support）

- **适用对象**：基于 Radix UI `DropdownMenu` / `Popover`（对齐 `DESIGN-06` §1.1–§1.2，使用 `data-state="open" | "closed"` 与 `data-side` / `data-align`）以及原生 Top Layer `[popover]` 的全部局部浮层，包括空间切换下拉、新建/更多菜单、`38px` 文档栏生命周期胶囊浮层、`/` 斜杠命令面板（`.slash-popover`）与选区浮动格式栏。
- **核心编排规则**：
  1. **严禁 `scale(0)` 爆发**：起始缩放严格限定为 `scale(0.96)`，配合轻微方向偏移 `translateY(-4px)`（向上翻转时为 `translateY(4px)`）与 `opacity: 0`。
  2. **动态 `transform-origin` 对齐**：同时映射原生 `data-placement` 与 Radix `data-side` + `data-align`：

| 浮层展开方位（`data-placement` / Radix `data-side`+`data-align`） | `transform-origin` | 起始位移偏移量 | 典型场景 |
| :--- | :--- | :---: | :--- |
| `bottom-start` / `data-side="bottom" data-align="start"` | `top left` | `translateY(-4px) scale(0.96)` | 空间切换下拉、`/` 斜杠命令（光标下方空间充足） |
| `bottom-end` / `data-side="bottom" data-align="end"` | `top right` | `translateY(-4px) scale(0.96)` | 顶栏右侧“更多”菜单、面板头“新建”菜单 |
| `top-start` / `data-side="top" data-align="start"` | `bottom left` | `translateY(4px) scale(0.96)` | 编辑器底部光标处触发 `/` 斜杠命令向上翻转 |
| `top-center` / `data-side="top" data-align="center"` | `bottom center` | `translateY(4px) scale(0.96)` | 选区上方浮动内联格式栏（Floating Bubble Menu） |

```css
/* 公共原点映射（Radix UI 与原生 [popover] 共享） */
.popover-surface {
  --pop-offset-y: -4px;

  &[data-placement="bottom-start"],
  &[data-side="bottom"][data-align="start"] { transform-origin: top left; }
  &[data-placement="bottom-end"],
  &[data-side="bottom"][data-align="end"]   { transform-origin: top right; }
  &[data-placement="top-start"],
  &[data-side="top"][data-align="start"]    { transform-origin: bottom left; --pop-offset-y: 4px; }
  &[data-placement="top-center"],
  &[data-side="top"][data-align="center"]   { transform-origin: bottom center; --pop-offset-y: 4px; }
}

/* 路径 A：Radix UI DropdownMenu / Popover（Radix Presence 依赖 animationend 保活退场） */
.popover-surface[data-state="open"] {
  animation: budde-popover-fade-in var(--dur-popover) var(--ease-out) both;

  @media (prefers-reduced-motion: no-preference) {
    animation-name: budde-popover-spatial-in;
  }
}

.popover-surface[data-state="closed"] {
  pointer-events: none;
  animation: budde-popover-fade-out var(--dur-micro) var(--ease-out) both;

  @media (prefers-reduced-motion: no-preference) {
    animation-name: budde-popover-spatial-out;
  }
}

@keyframes budde-popover-fade-in  { from { opacity: 0; } to { opacity: 1; } }
@keyframes budde-popover-fade-out { from { opacity: 1; } to { opacity: 0; } }
@keyframes budde-popover-spatial-in {
  from { opacity: 0; transform: translateY(var(--pop-offset-y)) scale(0.96); }
  to   { opacity: 1; transform: translateY(0) scale(1); }
}
@keyframes budde-popover-spatial-out {
  from { opacity: 1; transform: translateY(0) scale(1); }
  to   { opacity: 0; transform: translateY(var(--pop-offset-y)) scale(0.96); }
}

/* 路径 B：原生 Top Layer [popover]（采用 @starting-style + 独立 transition-behavior） */
.popover-surface[popover] {
  opacity: 0;
  transition-property: opacity, display, overlay;
  transition-duration: var(--dur-popover);
  transition-timing-function: var(--ease-out);
  transition-behavior: allow-discrete;

  @media (prefers-reduced-motion: no-preference) {
    transition-property: opacity, transform, display, overlay;
    transform: translateY(var(--pop-offset-y)) scale(0.96);
  }
}

.popover-surface[popover]:popover-open:where(:not([data-closing])) {
  opacity: 1;

  @starting-style {
    opacity: 0;
  }

  @media (prefers-reduced-motion: no-preference) {
    transform: translateY(0) scale(1);

    @starting-style {
      transform: translateY(var(--pop-offset-y)) scale(0.96);
    }
  }
}
```

### 5.3 原生 `<dialog>` 顶层进出场规范（Native Top-Layer Dialog with `@starting-style`）

系统严格区分两类 `<dialog>` 顶层容器，统一由 **`web/src/shared/ui/Dialog.tsx`**（对接 `DESIGN-06` §1.4）作为唯一受控实现落点，避免高频键盘流、标准表单与高危确认弹窗混用同一策略：

| `<dialog>` 类别 | CSS 类名与 `closedBy` 策略 | 涵盖业务弹窗 | 进出场时长 | 说明 |
| :--- | :--- | :--- | :---: | :--- |
| **高频命令面板** | `dialog.cmd-dialog`（`closedby="any"`） | `⌘K` / `Ctrl+K` 全局检索与命令面板 | **`0ms`（`--dur-instant`）** | 严格遵守 `T0` 零延迟政策，按下 `⌘K` 立即聚焦输入框，零动画拖尾 |
| **常规表单模态框** | `dialog.modal-dialog`（`closedby="any"` 或 `"closerequest"`） | 快速捕获弹窗（`⌥⇧N`）、HTML 产物上传与入口选择弹窗 | **`200ms`（`--dur-modal`）** | 启用 `@starting-style` + `overlay` + `transition-behavior: allow-discrete` 顶层进出场与 `::backdrop` 纯透明过渡 |
| **高危与未保存保护模态框** | `dialog.modal-dialog`（**`closedby="none"`** 或 `"closerequest"`，对齐 `DESIGN-03` §7.2） | `PRD-03` 阶段/类型原子迁移弹窗、`PRD-01` 跨空间出站降级确认框、空间两阶段删除确认框、`PRD-02` `409` 冲突合并弹窗（未保存状态） | **`200ms`（`--dur-modal`）** | `closedby="none"` 态严禁 `Esc` 或遮罩点击击穿关闭，仅允许显式点击弹窗内安全取消或确认动作触发关闭 |

#### 规范 CSS 实现（零硬编码色值、严格分离 `transition-behavior: allow-discrete`）

```css
/* 1. 高频命令面板：严格 0ms 瞬时响应 */
dialog.cmd-dialog {
  transition: none;
}
dialog.cmd-dialog::backdrop {
  background-color: var(--backdrop-modal);
  backdrop-filter: blur(2px);
  transition: none;
}

/* 2. 标准与高危模态对话框：原生顶层 @starting-style 进出场 */
dialog.modal-dialog {
  opacity: 0;
  transition-property: opacity, display, overlay;
  transition-duration: var(--dur-modal);
  transition-timing-function: var(--ease-out);
  /* 必须独立声明在 transition 之后，防止不支持 allow-discrete 的浏览器丢弃整条规则 */
  transition-behavior: allow-discrete;

  @media (prefers-reduced-motion: no-preference) {
    transform: translateY(6px) scale(0.97);
    transition-property: opacity, transform, display, overlay;
  }
}

/* ::backdrop 采用语义令牌 var(--backdrop-modal) + 纯 GPU 合成 opacity 过渡，杜绝硬编码 rgba */
dialog.modal-dialog::backdrop {
  background-color: var(--backdrop-modal);
  opacity: 0;
  transition-property: opacity, display, overlay;
  transition-duration: var(--dur-modal);
  transition-timing-function: var(--ease-out);
  transition-behavior: allow-discrete;
}

/* 打开态与入场初始态（@starting-style 必须位于打开态内或之后） */
dialog.modal-dialog[open]:where(:not([data-closing])) {
  opacity: 1;

  @starting-style {
    opacity: 0;
  }

  @media (prefers-reduced-motion: no-preference) {
    transform: translateY(0) scale(1);

    @starting-style {
      transform: translateY(6px) scale(0.97);
    }
  }

  &::backdrop {
    opacity: 1;

    @starting-style {
      opacity: 0;
    }
  }
}
```

#### 跨浏览器受控退场、防 `closedby="none"` 击穿与代际守卫契约（合入 `web/src/shared/ui/Dialog.tsx`）

鉴于部分浏览器尚未支持原生 `overlay` 与 `display: none` 离散退出过渡，且高危弹窗存在 `closedby="none"` 保护、内部加载态存在 `.skeleton-block::after` 无限子动画、用户可能快速执行「关闭 → 立即重开」，`web/src/shared/ui/Dialog.tsx` 必须采用以下受控生命周期控制器（取代同步 `el.close()`）：

```ts
// web/src/shared/ui/dialogMotion.ts — 供 web/src/shared/ui/Dialog.tsx 唯一调用
import { MOTION_DURATION_MS } from '../tokens/motion';

export type DialogClosedBy = 'any' | 'closerequest' | 'none';

let cachedDisplayTransitionSupport: boolean | undefined;
const dialogGeneration = new WeakMap<HTMLDialogElement, number>();

function bumpGeneration(dialog: HTMLDialogElement): number {
  const next = (dialogGeneration.get(dialog) ?? 0) + 1;
  dialogGeneration.set(dialog, next);
  return next;
}

export function canTransitionDisplay(): boolean {
  if (cachedDisplayTransitionSupport !== undefined) return cachedDisplayTransitionSupport;
  if (!window.CSS?.supports?.('transition-behavior', 'allow-discrete') || !document.body) {
    return false;
  }
  const probe = document.createElement('div');
  probe.style.cssText = 'transition: display 1s allow-discrete !important; display: block;';
  document.body.appendChild(probe);
  getComputedStyle(probe).display;
  probe.style.display = 'none';
  cachedDisplayTransitionSupport = getComputedStyle(probe).display === 'block';
  probe.remove();
  return cachedDisplayTransitionSupport;
}

export function supportsNativeTopLayerExit(): boolean {
  return Boolean(window.CSS?.supports?.('overlay', 'auto')) && canTransitionDisplay();
}

/** 受控打开：递增代际令牌并立即清除可能残留的 data-closing，杜绝快速重开永久隐形 */
export function openModalDialog(dialog: HTMLDialogElement): void {
  bumpGeneration(dialog);
  dialog.removeAttribute('data-closing');
  if (!dialog.open) {
    dialog.showModal();
  }
}

/** 受控关闭：仅等待 dialog 自身与 ::backdrop 的有限退场动画，严格过滤无限后代动画并校验代际 */
export async function closeModalDialog(dialog: HTMLDialogElement): Promise<void> {
  if (!dialog.open) return;
  const gen = bumpGeneration(dialog);

  if (!supportsNativeTopLayerExit()) {
    dialog.setAttribute('data-closing', '');
    // subtree: false 仅获取 dialog 自身及伪元素 (::backdrop) 动画，绝不纳入内部 .skeleton-block::after
    const finiteExitAnimations = dialog
      .getAnimations({ subtree: false })
      .filter((anim) => {
        const timing = anim.effect?.getComputedTiming();
        return timing !== undefined && timing.iterations !== Infinity;
      });

    if (finiteExitAnimations.length > 0) {
      await Promise.race([
        Promise.allSettled(finiteExitAnimations.map((a) => a.finished)),
        new Promise<void>((resolve) => setTimeout(resolve, MOTION_DURATION_MS.modal + 100)),
      ]);
    }

    // 若等待期间已被重新打开（代际变更或 data-closing 已移除），安全中止关闭
    if (dialogGeneration.get(dialog) !== gen || !dialog.hasAttribute('data-closing')) {
      return;
    }
    dialog.removeAttribute('data-closing');
  }

  if (dialog.open) {
    dialog.close();
  }
}

/**
 * 绑定 cancel 事件（Esc / CloseWatcher）与 Safari closedby="any" 遮罩点击降级：
 * 严格尊重 closedBy === 'none' 防误关策略。
 */
export function handleDialogCancelEvent(
  event: Event,
  dialog: HTMLDialogElement,
  closedBy: DialogClosedBy
): void {
  if (closedBy === 'none') {
    // 高危确认或未保存表单弹窗：绝对阻断 Esc 关闭
    event.preventDefault();
    return;
  }
  if (!supportsNativeTopLayerExit()) {
    event.preventDefault();
    void closeModalDialog(dialog);
  }
}
```

### 5.4 多断点覆层抽屉与遮罩淡入淡出（Responsive Slide-Over Drawers & Backdrop Fade）

严格对齐 [`DESIGN-03`](./03-layout-specification.md) §6.1 四档闭合断点与 §7.1 `z-index` 标尺（`--z-backdrop: 35` < `--z-drawer-right: 40` < `--z-drawer-left: 45` < `--z-mobile-nav: 50`），彻底杜绝遮罩拦截右抽屉点击与移动端底部安全区重叠：

- **紧凑桌面（`1024px–1279px`）**：左侧面板维持停靠态；右侧检视面板转为固定覆层抽屉（`right: var(--dock-rail-w, 42px); top: var(--chrome-tabbar-h, 40px); bottom: var(--chrome-statusbar-h, 26px)`）。
- **平板（`769px–1023px`）**：左右面板均为固定覆层抽屉（左 `left: var(--dock-rail-w, 42px)` 宽 `264px`；右 `right: var(--dock-rail-w, 42px)` 宽 `288px`），**严格互斥展开**，共享底层遮罩 `.drawer-backdrop`。
- **移动端 PWA（`<= 768px`）**：隐藏双侧 `42px` 导轨与 `26px` 状态栏；左抽屉宽 `min(272px, 82dvw)`、右抽屉宽 `min(300px, 86dvw)`，上下边界严格对齐 `top: var(--mobile-topbar-h, 44px)` 与 `bottom: calc(var(--mobile-bottomnav-h, 52px) + var(--safe-bottom))`（在 `body.is-vkb-open` 软键盘展开隐藏底栏时，自动适配 `bottom: 0`）。
- **手势跟手拖拽收起**：水平滑动跟踪指针时为抽屉设置 `data-dragging="true"` 将过渡归零（`0ms` 1:1 跟手）；松手后若位移超过抽屉宽度 `30%` 或瞬时横向速度 `> 0.4 px/ms` 则以 `--dur-panel (180ms)` 收起，否则还原至打开位。
- **焦点与背景锁定**：任一覆层抽屉展开时，为底层 `.center-stage` 设置 `inert` 与 `overscroll-behavior: contain`，防止触控滚动穿透到底层长文档。

```css
/* 抽屉背景遮罩：z-index 严格使用 --z-backdrop (35)，永不压过右抽屉 (40) 与左抽屉 (45) */
.drawer-backdrop {
  position: fixed;
  inset: 0;
  z-index: var(--z-backdrop);
  background-color: var(--backdrop-drawer);
  opacity: 0;
  pointer-events: none;
  transition: opacity var(--dur-panel) var(--ease-out);
}
.drawer-backdrop.is-open {
  opacity: 1;
  pointer-events: auto;
}

/* 1. 紧凑桌面与平板 (<= 1279px)：右侧检视面板转为固定覆层抽屉 */
@media (max-width: 1279px) {
  .right-panel,
  .right-panel.is-open {
    display: flex;
    position: fixed;
    inset-inline-end: var(--dock-rail-w, 42px);
    inset-block-start: var(--chrome-tabbar-h, 40px);
    inset-block-end: var(--chrome-statusbar-h, 26px);
    inline-size: clamp(
      var(--right-panel-min, 260px),
      var(--right-panel-w, 288px),
      var(--right-panel-max, 420px)
    );
    z-index: var(--z-drawer-right);
    box-shadow: var(--shadow-menu);
    border-inline-start: 1px solid var(--border);
    visibility: hidden;
    opacity: 0;
    transition:
      opacity var(--dur-panel) var(--ease-out),
      visibility var(--dur-instant) var(--ease-linear) var(--dur-panel);

    @media (prefers-reduced-motion: no-preference) {
      opacity: 1;
      transform: translateX(calc(100% + var(--dock-rail-w, 42px)));
      transition:
        transform var(--dur-panel) var(--ease-out),
        visibility var(--dur-instant) var(--ease-linear) var(--dur-panel);
    }
  }

  .right-panel.is-open {
    visibility: visible;
    opacity: 1;
    transition:
      opacity var(--dur-panel) var(--ease-out),
      visibility var(--dur-instant) var(--ease-linear) var(--dur-instant);

    @media (prefers-reduced-motion: no-preference) {
      transform: translateX(0);
      transition:
        transform var(--dur-panel) var(--ease-out),
        visibility var(--dur-instant) var(--ease-linear) var(--dur-instant);
    }
  }
}

/* 2. 平板 (<= 1023px)：左侧目录面板转为固定覆层抽屉（与右抽屉互斥） */
@media (max-width: 1023px) {
  .left-panel,
  .left-panel.is-open {
    display: flex;
    position: fixed;
    inset-inline-start: var(--dock-rail-w, 42px);
    inset-block-start: var(--chrome-tabbar-h, 40px);
    inset-block-end: var(--chrome-statusbar-h, 26px);
    inline-size: 264px;
    z-index: var(--z-drawer-left);
    box-shadow: var(--shadow-menu);
    border-inline-end: 1px solid var(--border);
    visibility: hidden;
    opacity: 0;
    transition:
      opacity var(--dur-panel) var(--ease-out),
      visibility var(--dur-instant) var(--ease-linear) var(--dur-panel);

    @media (prefers-reduced-motion: no-preference) {
      opacity: 1;
      transform: translateX(calc(-100% - var(--dock-rail-w, 42px)));
      transition:
        transform var(--dur-panel) var(--ease-out),
        visibility var(--dur-instant) var(--ease-linear) var(--dur-panel);
    }
  }

  .left-panel.is-open,
  body.mobile-nav-open .left-panel {
    visibility: visible;
    opacity: 1;
    transition:
      opacity var(--dur-panel) var(--ease-out),
      visibility var(--dur-instant) var(--ease-linear) var(--dur-instant);

    @media (prefers-reduced-motion: no-preference) {
      transform: translateX(0);
      transition:
        transform var(--dur-panel) var(--ease-out),
        visibility var(--dur-instant) var(--ease-linear) var(--dur-instant);
    }
  }
}

/* 3. 移动端 PWA (<= 768px)：贴边全宽抽屉并叠加底部安全区 var(--safe-bottom) */
@media (max-width: 768px) {
  .left-panel,
  .left-panel.is-open {
    inset-inline-start: 0;
    inset-block-start: var(--mobile-topbar-h, 44px);
    inset-block-end: calc(var(--mobile-bottomnav-h, 52px) + var(--safe-bottom));
    inline-size: min(272px, 82dvw);

    @media (prefers-reduced-motion: no-preference) {
      transform: translateX(-100%);
    }
  }

  .right-panel,
  .right-panel.is-open {
    inset-inline-end: 0;
    inset-block-start: var(--mobile-topbar-h, 44px);
    inset-block-end: calc(var(--mobile-bottomnav-h, 52px) + var(--safe-bottom));
    inline-size: min(300px, 86dvw);

    @media (prefers-reduced-motion: no-preference) {
      transform: translateX(100%);
    }
  }

  .left-panel.is-open,
  body.mobile-nav-open .left-panel,
  .right-panel.is-open {
    @media (prefers-reduced-motion: no-preference) {
      transform: translateX(0);
    }
  }

  /* 软键盘展开隐藏底栏时，覆层底沿自然延展至可视视口底缘 */
  body.is-vkb-open .left-panel,
  body.is-vkb-open .right-panel {
    inset-block-end: 0;
  }
}

.left-panel[data-dragging="true"],
.right-panel[data-dragging="true"] {
  transition: none !important;
}
```

### 5.5 看板卡片拖拽、防吸附冲突与阶段流转反馈（Kanban Drag/Drop & Stage Promotion）

本节严格对齐 `PRD-03` §5.4 看板视图（按 `ItemType` 分组泳道、`LifecycleStage` 列与 `已完成（Done）` 终端列、键盘步进 `← 上一阶段` / `→ 下一阶段` 以及 `expected_lifecycle_version` 乐观并发更新）：

| 交互阶段 | 目标元素 | 动效规格 | 时长与曲线 | 说明 |
| :--- | :--- | :--- | :---: | :--- |
| **1. 卡片拾起（Pickup）** | 悬浮拖拽层（Drag Overlay） | `transform: scale(1.02)` + `--shadow-menu` 边框提亮；原占位卡切为 `opacity: 0.4` 虚线轮廓占位（固定高度不塌陷） | `--dur-press (100ms)` / `--ease-out` | 不倾斜旋转卡片（拒绝夸张 `rotate(3deg)` 装饰），保持理性精度 |
| **2. 悬停目标列与超 4 列防吸附（Column Hover）** | 目标 `.board-col` 与 `.board-lane-track` | 目标列 `background-color: var(--bg-active)` + `border-color: var(--accent-soft-border)`，落点间隙显示 `2px` `--accent` 指示线；**拖拽期间在 `.board-lane-track` 挂 `[data-dragging="true"] { scroll-snap-type: none; }` 临时禁用水平吸附** | `--dur-micro (140ms)` / `--ease-out` | 防止超 4 列泳道（`DESIGN-03` §5.6 `scroll-snap-type: x proximity`）边缘自动滚动时发生吸附回弹抖动 |
| **3. 释放落位与同列重排（Drop & Sibling FLIP）** | 释放卡片及同列受推挤卡片 | 采用 FLIP 仅通过 `transform: translate3d(dx, dy, 0) -> translate3d(0, 0, 0)` 平滑归位 | `--dur-panel (180ms)` / `--ease-in-out` | 纯合成器位移；通过 `markAnimatingWithGuard` 管理 `will-change`，完成后清除内联 `transform` |
| **4. 键盘/快捷按钮步进推进（Stage Promotion）** | 点击 `移至下一阶段 →` 或胶囊步进后的目标卡片 | 卡片落入目标列后触发一次克制的边框语义色高亮收敛（`--accent-soft-border -> --border`） | `--dur-panel (180ms)` / `--ease-out` | 若为 `待复盘` 列表点击 `✓ 已复盘`，当前行执行 `opacity: 1 -> 0`（`--dur-micro`）后移出筛选结果 |
| **5. 乐观锁冲突回退（`HTTP 409`）** | 冲突卡片（前端单点归一化兼容 `ERR_LIFECYCLE_VERSION_CONFLICT` 与 `PRD-00` `ERR_REVISION_CONFLICT`） | 通过 FLIP 从目标列沿直线回退至原列，并施加一次 `--warn-bg` 柔和提示底色 + 底部 `role="alert"` 警告 Toast | `--dur-panel (180ms)` / `--ease-in-out` | 明确告知状态已被其他终端或 AI Agent 更新，不采用剧烈左右抖动 |
| **6. 递归文档树 `25%/50%/25%` 拖放** | `.tree-row` 拖拽指示 | 顶部/底部 `25%` 呈现 `0ms` 瞬时 `2px` `--accent` 插入线；中部 `50%` 呈现整行 `--accent-soft-border` 轮廓（悬停 `600ms` 自动展开折叠子树） | `0ms`（指示线） / `--dur-micro (140ms)`（轮廓着陆） | 与 `PRD-01` §3.4 拖放命中区精确匹配 |

```css
/* 超 4 列看板泳道在卡片拖拽激活期临时关闭 scroll-snap，防止边缘自动滚动回弹抖动 */
.board-lane-track[data-dragging="true"] {
  scroll-snap-type: none;
}
```

### 5.6 轻提示通知生命周期与优先级仲裁（Toast Notification Lifecycle & Arbitration）

Toast（`.pro-toast`）用于传递非阻塞状态确认（如“已创建检查点 r14”、“已复制分享链接”、“已归档 5 项，支持撤销”）与列表/看板级冲突或错误提示。

> **冲突承载面分工**：文档正文乐观锁冲突（`HTTP 409 ERR_REVISION_CONFLICT`）由 `38px` 文档栏下方的非模态 `ConflictBanner` 与冲突合并 `<dialog>` 承载（见 §5.9）；看板拖拽、树移动防环与局部操作冲突走 `role="alert"` Toast。

#### 定位防遮挡安全区

- **桌面端与平板（`> 768px`）**：水平居中，距底 `38px`（清晰悬于 `26px` 底部状态栏之上 `12px`，不遮挡状态栏与右侧停靠导轨）；
- **移动端 PWA（`<= 768px`，常规态）**：水平居中，距底 `calc(64px + var(--safe-bottom))`（清晰悬于 `52px + safe-area-inset-bottom` 四栏底部导航之上 `12px`，零安全区重叠）；
- **移动端软键盘展开态（`body.is-vkb-open`）**：底部导航已隐藏且 `--vv-height` 已收紧至键盘上方，Toast 自动收拢至 `bottom: 16px`，紧贴键盘上沿安全可见。

#### 状态机与单槽优先级仲裁规则

```mermaid
stateDiagram-v2
    [*] --> Hidden
    Hidden --> Entering : "触发通知 (160ms --ease-out: opacity 0->1, translateY 6px->0)"
    Entering --> Visible : "过渡完成"
    Visible --> Paused : "指针悬停或键盘聚焦撤销按钮 (暂停计时器)"
    Paused --> Visible : "指针离开且失焦 (恢复剩余时长, 最少保留 1200ms)"
    Visible --> Exiting : "计时到期 (信息 2200ms / 含撤销操作 5000ms) 或用户关闭"
    Exiting --> Hidden : "退场完成 (140ms --ease-out: opacity 1->0, translateY 0->6px)"
```

- **单槽优先级仲裁（严防静默吞掉错误告警）**：
  1. 同一时刻界面最多仅显示 `1` 条活跃 Toast；
  2. 当活跃槽为低优先级 **`role="status"`**（普通确认 / 撤销提示）时：新到达的 `status` 可直接原位替换文本并重置计时器；新到达的 **`role="alert"`**（错误 / `409` 冲突）立即抢占显示；
  3. 当活跃槽为常驻不自动消失的 **`role="alert"`** 时：**严禁**被后到的低优先级 `role="status"` 覆盖——新到达的 `status` 进入容量为 `1` 的待显尾槽（待用户关闭或解决告警后再顺位展示，或降级写入 `26px` 底部状态栏简短提示）；仅同类更高优先级 `alert` 或用户显式关闭方可替换当前告警。
- **无障碍语义**：常规提示使用 `role="status"` + `aria-live="polite"`；错误与冲突提示使用 `role="alert"` + `aria-live="assertive"` 且不自动消失（需点击关闭或修复动作）。

```css
.pro-toast {
  position: fixed;
  inset-inline-start: 50%;
  inset-block-end: 38px;
  z-index: var(--z-toast);
  opacity: 0;
  pointer-events: none;
  transform: translate(-50%, 0);
  transition: opacity var(--dur-micro) var(--ease-out);

  @media (prefers-reduced-motion: no-preference) {
    transform: translate(-50%, 6px);
    transition:
      opacity var(--dur-micro) var(--ease-out),
      transform var(--dur-micro) var(--ease-out);
  }
}

.pro-toast.is-visible {
  opacity: 1;
  pointer-events: auto;
  transition-duration: var(--dur-popover);

  @media (prefers-reduced-motion: no-preference) {
    transform: translate(-50%, 0);
  }
}

@media (max-width: 768px) {
  .pro-toast {
    inset-block-end: calc(64px + var(--safe-bottom));
    max-inline-size: calc(100dvw - 32px);
  }

  body.is-vkb-open .pro-toast {
    inset-block-end: 16px;
  }
}
```

### 5.7 AI 修订高亮收敛与深链接锚点定位（GPU-Composited One-Shot Highlight）

本节严格对齐 `PRD-04` §3.2 稳定深链接（`?diff={rev}#{heading_slug}`、`?proposal={id}`）与 §4.5 行级 Diff 审阅、变更段落跳转（`Alt + ]` / `Alt + [`）及 `PRD-02` `Split` 预览双击定位源码行：

- **红线规则：严格禁止无限循环闪烁或呼吸脉冲**。未读审阅圆点（`6px` 语义色点）、底部状态栏同步绿点（`.live-dot`）与 Agent Diff 左侧 `2px` 静态语义竖条**一律保持静态常亮**，严禁添加 `infinite` 闪烁动画。
- **定位滚动无障碍分流**：跳转至目标锚点或 Diff 变更块时，必须调用 `target.scrollIntoView({ block: 'center', behavior: getScrollBehavior() })`（在 `prefers-reduced-motion: reduce` 下严格执行 `'instant'` 瞬时定位）。
- **纯 GPU 合成单次高亮收敛（Pseudo-Element `opacity` Only）**：
  - 严禁在目标大段落或长代码块上直接对 `background-color` 做 `1200ms` 关键帧动画（每帧触发主线程大面积 Paint）；
  - 改为由目标块内部的绝对定位伪元素 `::before` 承载静态语义底色（`--bg-active` 或 `--diff-add-bg`），仅在合成器线程对 `opacity: 1 -> 0` 执行 **1 次**收敛动画；
  - 动画触发 `animationend` / `animationcancel`（或 `1400ms` 超时兜底）后立即移除 `data-highlight-pulse` 属性，清除临时堆叠隔离。

```css
/* 纯 GPU 合成单次高亮收敛：严禁对 background-color 做长时关键帧动画，严禁 infinite 循环 */
[data-highlight-pulse] {
  position: relative;
  isolation: isolate;
}

[data-highlight-pulse]::before {
  content: "";
  position: absolute;
  inset: -2px -6px;
  border-radius: var(--r-sm);
  pointer-events: none;
  z-index: -1;
  opacity: 0;
}

[data-highlight-pulse="anchor"]::before {
  background-color: var(--bg-active);
  animation: budde-highlight-fade var(--dur-diff-settle) var(--ease-out) 1 forwards;
}

[data-highlight-pulse="diff"]::before {
  background-color: var(--diff-add-bg);
  animation: budde-highlight-fade var(--dur-diff-settle) var(--ease-out) 1 forwards;
}

@keyframes budde-highlight-fade {
  0%   { opacity: 1; }
  25%  { opacity: 1; }
  100% { opacity: 0; }
}

/* 减弱动态效果模式：静态色块驻留 1200ms 后以 --dur-reduced-fade (100ms) 纯合成淡出 */
@media (prefers-reduced-motion: reduce) {
  [data-highlight-pulse="anchor"]::before,
  [data-highlight-pulse="diff"]::before {
    animation: budde-highlight-reduced-hold
      calc(var(--dur-diff-settle) + var(--dur-reduced-fade))
      var(--ease-linear)
      1
      forwards;
  }
}

@keyframes budde-highlight-reduced-hold {
  0%, 92.3% { opacity: 1; }
  100%      { opacity: 0; }
}
```

### 5.8 骨架屏加载微光（Skeleton Loading Shimmer）

骨架屏用于首屏加载大文档（`> 200 KiB`）、树分支异步懒加载（`> 1,000` 节点空间）或右侧 `288px` 修订历史 / Diff 拉取场景。

1. **全仓统一延迟显现阈值（Delay-Before-Skeleton = `150ms`）**：本地或局域网自托管实例响应常低于 `100ms`；组件在发起请求后必须等待 `150ms` 再挂载骨架屏，避免极快加载时出现刺眼的“骨架闪屏（Skeleton Flash）”。
2. **几何零坍缩与低偏移**：骨架行高与占位高度必须匹配真实内容度量（树行 `30px`、文档标题 `39px`、正文段落 `15px × 1.8`、看板卡片 `104px`）；容器仅声明 **`contain: layout style paint`**（**严禁** `contain: strict`，避免包含 `size` 遏制导致弹性或自动高度骨架块坍缩为 `0×0`）。
3. **纯 GPU 合成扫光（零硬编码色值）**：严禁使用 `animation` 驱动 `background-position`（每帧触发全区域 Paint）；必须使用伪元素 `::after` 承载语义微光令牌 `var(--skeleton-shimmer)`，仅通过 `transform: translateX(-100%) -> translateX(100%)` 在合成器线程完成扫光。

```css
.skeleton-block {
  position: relative;
  overflow: hidden;
  border-radius: var(--r-sm);
  background: var(--bg-input);
  /* 严禁使用 contain: strict，防止无显式宽高的流式骨架坍缩为 0x0 */
  contain: layout style paint;
}

@media (prefers-reduced-motion: no-preference) {
  .skeleton-block::after {
    content: "";
    position: absolute;
    inset: 0;
    transform: translateX(-100%);
    background: linear-gradient(
      90deg,
      transparent 0%,
      var(--skeleton-shimmer) 50%,
      transparent 100%
    );
    animation: budde-skeleton-sweep var(--dur-skeleton) var(--ease-linear) infinite;
  }
}

@keyframes budde-skeleton-sweep {
  from { transform: translateX(-100%); }
  to   { transform: translateX(100%); }
}
```

### 5.9 HTML 产物全屏覆盖层、调宽手柄与非模态提示横幅（Artifact Fullscreen, Resizer & Banners）

补齐三类工作区高频边界组件的确定性动效契约，消除与 `DESIGN-03` / `DESIGN-06` 之间的空白地带：

| 组件 | 归属文档与场景 | 动效规格 | 时长与曲线 | 性能与无障碍约束 |
| :--- | :--- | :--- | :---: | :--- |
| **HTML 产物全屏覆盖层（`ArtifactFullscreenOverlay`）** | `PRD-02` / `DESIGN-06` §4.2（基于原生 Top Layer `<dialog>`） | 外层容器仅执行纯 `opacity: 0 -> 1` 过渡（`display, overlay` 离散保活），**严禁对含 `<iframe>` 的全屏容器施加 `scale` 或 `translate` 缩放位移**；右上角半透明悬浮退出条在指针悬停或键盘聚焦时以 `opacity: 0.65 -> 1` 显影 | 全屏层 `--dur-popover (160ms)`；悬浮条 `--dur-micro (140ms)` / `--ease-out` | `Esc` 退出并精确归还焦点，外层文档滚动偏移严格保持 `0px`；`reduce` 模式下统一收敛至 `--dur-reduced-fade (100ms)` |
| **面板与分栏调宽手柄（`.pane-resizer` / `.split-divider`）** | `DESIGN-03` §2.4 & §5.2 | 仅悬停或 `:focus-visible` 时对内部 `2px` 强调条执行 `background-color` 过渡（取代 `DESIGN-03` 硬编码 `120ms ease`）；进入拖拽态 `[data-dragging="true"]` 时过渡归零（`0ms`），面板宽度 `0ms` 1:1 跟手 | 悬停 `--dur-micro (140ms)` / `--ease-out`；拖拽期 `--dur-instant (0ms)` | 拖拽全程对 `.workbench-body.is-resizing` 保持零宽度过渡与 `user-select: none` |
| **非模态顶部横幅（`ConflictBanner` / `EditWithFallback`）** | `PRD-02` / `DESIGN-02` §3.1 & §3.3（`38px` 栏下 `409` 冲突条与语法预检条） | 横幅外框执行 **`0ms` 单帧布局落位**（严禁 `height: 0 -> auto` 或 `max-height` 展开动画挤压正文），仅对其内层内容 `.banner-inner` 执行纯合成 `opacity: 0 -> 1` 淡入 | 外框 `0ms`；内层 `--dur-micro (140ms)` / `--ease-out` | `ConflictBanner` 标注 `role="alert"`、`EditWithFallback` 标注 `role="status"`；零连续重排 |

```css
/* 1. 调宽手柄悬停强调条（统一令牌化） */
.pane-resizer::after {
  transition: background-color var(--dur-micro) var(--ease-out);
}
.pane-resizer[data-dragging="true"]::after {
  transition: none;
}

/* 2. HTML 产物全屏覆盖层：纯透明过渡，严禁缩放 iframe */
dialog.artifact-fullscreen {
  opacity: 0;
  transition-property: opacity, display, overlay;
  transition-duration: var(--dur-popover);
  transition-timing-function: var(--ease-out);
  transition-behavior: allow-discrete;
}
dialog.artifact-fullscreen::backdrop {
  background-color: var(--backdrop-modal);
  opacity: 0;
  transition-property: opacity, display, overlay;
  transition-duration: var(--dur-popover);
  transition-timing-function: var(--ease-out);
  transition-behavior: allow-discrete;
}
dialog.artifact-fullscreen[open]:where(:not([data-closing])) {
  opacity: 1;
  @starting-style { opacity: 0; }
  &::backdrop {
    opacity: 1;
    @starting-style { opacity: 0; }
  }
}
.artifact-fullscreen-bar {
  opacity: 0.72;
  transition: opacity var(--dur-micro) var(--ease-out);
}
.artifact-fullscreen-bar:hover,
.artifact-fullscreen-bar:focus-within {
  opacity: 1;
}

/* 3. 非模态横幅：外框 0ms 落位，内层纯合成显影 */
.inline-banner > .banner-inner {
  animation: budde-banner-fade-in var(--dur-micro) var(--ease-out) both;
}
@keyframes budde-banner-fade-in {
  from { opacity: 0; }
  to   { opacity: 1; }
}
```

---

## 6. 无障碍与减弱动态效果规范（Accessibility & Reduced Motion）

### 6.1 核心策略：精准降级，禁止全局一刀切

本规范**明令禁止**在全局样式表（含 `web/src/shared/tokens/semantic.css`）中使用 `* { animation-duration: 0.01ms !important; transition-duration: 0.01ms !important; }` 粗暴抹除动效，原因如下：
- 会破坏组件依赖的异步状态确认（如深链接锚点提示瞬灭、开关切换失去过渡感知）；
- 容易导致依赖 `transitionend` / `getAnimations()` 的关闭逻辑出现边界异常。

正确策略采用**两层协同治理**：
1. **空间运动静态优先**：所有空间位移、缩放与骨架扫光（`translateX` / `translateY` / `scale` / `budde-skeleton-sweep`）统一包裹在 `@media (prefers-reduced-motion: no-preference)` 内，减弱动态模式下天然零空间位移；
2. **非空间反馈令牌级收敛**：§3.4 `motion.css` 顶层 `@media (prefers-reduced-motion: reduce)` 将 `--dur-press` 归零、将 `--dur-micro` / `--dur-popover` / `--dur-panel` / `--dur-modal` 统一收敛至 `--dur-reduced-fade (100ms)`，同时 `getScrollBehavior()` 将一切程序化滚动降级为 `'instant'`。

### 6.2 组件级减弱动态效果映射矩阵（Reduced-Motion Parity Matrix）

| 组件 / 场景 | 标准模式（`no-preference`） | 减弱动态模式（`reduce`） | 状态可见性保留验证 |
| :--- | :--- | :--- | :--- |
| **按钮按压（`[data-pressable]` 等）** | `scale(0.98)`（`100ms`）+ 背景色变化（`140ms`） | **移除 `scale`**（`--dur-press: 0ms`）；保留背景/边框色反馈（`100ms`） | 清晰反馈按下态 |
| **开关控件（`.toggle-switch`）** | 滑块水平位移 `15px`（`140ms` `--ease-in-out`）+ 底色切换 | **移除位移过渡**（滑块 `0ms` 直接落至终态）；保留底色切换（`100ms`） | 开/关终态与 `aria-checked` 一致 |
| **下拉菜单 / `/` 斜杠浮层 / 胶囊浮层** | `opacity` + `translateY(±4px)` + `scale(0.96 -> 1)`（`160ms`） | **移除位移与缩放**；保留纯 `opacity: 0 -> 1`（`100ms`） | 浮层边界与焦点清晰出现 |
| **标准 / 高危 `<dialog>` 模态框** | `@starting-style` `opacity` + `translateY(6px)` + `scale(0.97 -> 1)`（`200ms`） | **移除位移与缩放**；保留 `opacity` 与 `::backdrop` 渐变（`100ms`） | 顶层隔离、防误关与焦点陷阱完整有效 |
| **`⌘K` 命令面板 / 标签 / 树 / 模式切换** | `0ms` 瞬时响应 | `0ms` 瞬时响应（完全一致） | 零延迟 |
| **停靠态左右面板（左 `>=1024px` / 右 `>=1280px`）** | 外框 `0ms` 单帧落位 + 内层 `translateX(±8px)` + `opacity`（`180ms`） | 外框 `0ms` 单帧落位 + **移除 `translateX`**，内层直接呈现（`0ms`） | 零抖动、内容立即可读 |
| **覆层抽屉（紧凑桌面右 / 平板双侧 / 移动双侧）** | `translateX(±100% -> 0)` + 遮罩淡入（`180ms`） | **移除滑动位移**；抽屉与遮罩纯 `opacity: 0 -> 1`（`100ms`） | 覆盖层级与退出入口明确 |
| **看板拖拽与 FLIP 落位** | 拾起 `scale(1.02)` + 落位 FLIP `translate3d`（`180ms`） | **移除 `scale` 与 FLIP 滑行**；保留落点列语义色边框与静默直落 | 卡片所属列变更清晰可见 |
| **Toast 轻提示** | `opacity` + `translateY(6px -> 0)`（`160ms` / `140ms`） | **移除垂直位移**；保留纯 `opacity: 0 -> 1`（`100ms`） | 文本、撤销按钮与读屏播报完整 |
| **Agent Diff / 深链接高亮与滚动** | `getScrollBehavior() === 'smooth'` + 伪元素单次 `1200ms` 纯 `opacity` 收敛 | **`getScrollBehavior() === 'instant'`** + 静态色块驻留 `1200ms` 后 `100ms` 纯 `opacity` 淡出 | 深链接定位块清晰可辨且零眩晕 |
| **HTML 产物全屏与非模态横幅** | 纯 `opacity` 过渡（`160ms` / `140ms`） | 保留纯 `opacity` 过渡（自动收敛至 `100ms`） | 零重排、焦点归还完整 |
| **骨架屏加载** | 合成层 `translateX` 低对比扫光（`1600ms`） | **停止扫光动画**；渲染静态中性灰占位块（`--bg-input`） | 布局骨架稳定，零扫光干扰 |

### 6.3 附加无障碍硬约束

1. **防闪烁合规（WCAG 2.3.1）**：全系统不存在任何频次超过 `3` 次/秒的明暗闪烁（无论用户是否开启 `prefers-reduced-motion`）。
2. **持续动画可停止与零自动轮播（WCAG 2.2.2）**：工作区不包含任何自动轮播或持续滚动文本；唯一可超过 `5` 秒的骨架屏仅在真实网络请求进行期间存在，请求完成或取消后自动销毁，并在超时态切换为静态“重试”按钮。
3. **焦点指示器防裁切**：凡使用 `overflow: hidden`、`clip-path` 或 `contain: paint` 的可交互滚动容器（如 `.tabs-strip`、`.tree-scroll`），内部可聚焦子元素必须留出至少 `2px` 内边距或采用 `outline-offset: -2px`，确保 `0ms` 键盘焦点环（`:focus-visible`）永不被裁切。
4. **JS 动画等待空集合与无限动画过滤保护**：所有等待退场动画后再卸载 DOM 或调用 `dialog.close()` 的逻辑，必须仅检查自身及伪元素的有限时长动画（`subtree: false` 且 `iterations !== Infinity`）；当活跃有限动画数组为空时**立即同步继续**，严禁挂起于永不触发的 `transitionend` 或永不结束的骨架动画。

---

## 7. 可量化验证标准与静态门禁（Measurable Verification Criteria & CI Gates）

本规范的所有条款均须通过自动化静态检查与浏览器性能采样验收，禁止以“肉眼观察流畅”替代量化指标。

### 7.1 运行时性能与卡顿验收阈值（FPS / INP / Layout / LoAF / CLS）

基准测试环境：桌面端模拟中端硬件（`4x CPU Slowdown`，`1440×900` 与 `1024×768` 视口，打开含 `200` 个块且带 Mermaid/代码块的长文档与 `500` 节点递归文档树）及移动端模拟（`390×844` 视口，含 `safe-area-inset-bottom: 34px`，`4x CPU Slowdown`）。

| 验证指标 | 测量场景 | 强制达标阈值 | 采集工具与方式 |
| :--- | :--- | :---: | :--- |
| **高频 `T0` 下次绘制交互延迟（Interaction to Next Paint, INP）** | `⌘K` 打开、多文档标签切换、递归树切换文档、`Edit \| Split \| Source` 切换 | **P95 `<= 50ms`**，视觉过渡帧数 = `0` | Playwright + `PerformanceObserver({ type: 'event' })` |
| **面板开关布局重排次数（Layout Count）** | 桌面端（`1440×900`）连续 `10` 次开关 `.left-panel` 与 `.right-panel`；紧凑桌面（`1024×768`）开关右覆层抽屉 | 桌面停靠单次开关主文档 Layout **`<= 1` 次**；覆层抽屉开关主文档 Layout **`= 0` 次** | Chrome DevTools Protocol (CDP) `Tracing` 统计 `Layout` 事件数 |
| **60Hz 帧率（Frames Per Second, FPS）与掉帧预算** | 移动端 `272px` / `300px` 抽屉滑入滑出；紧凑桌面 `288px` 右抽屉滑入；看板 `30` 张卡片跨列拖拽 FLIP；深链接 `1200ms` 伪元素高亮淡出 | **平均帧率 `>= 58 FPS`**；单帧超 `16.6ms` 占比 `<= 2%`；连续丢帧（`> 33.3ms`）数 **`= 0`** | CDP `Tracing` 帧时间线采样 + `requestAnimationFrame` 帧间隔直方图 |
| **长动画帧阻塞门禁（Long Animation Frames, LoAF `> 50ms`）** | 浮层展开、模态 `<dialog>` 进出场、Toast 显隐、抽屉滑出与高亮淡出 | 由动效或过渡编排触发的 **`> 50ms` 长动画帧数 `= 0`**（注：W3C LoAF 规范固定阈值 `50ms`，专门捕获阻塞级卡顿；`16.6ms–50ms` 由上行 `rAF`/Tracing 捕获） | `PerformanceObserver({ type: 'long-animation-frame' })` |
| **累积布局偏移（Cumulative Layout Shift, CLS）** | **分层验收**：<br>① 固定外框、树行（`30px`）、Toast、非模态横幅与生命周期内联胶囊；<br>② 大文档（`> 500ms` 加载）骨架屏替换为真实可变高 Markdown 正文 | ① 固定结构与瞬态提示严格 **`CLS = 0.00`**；<br>② 异步长文档骨架替换对齐 `DESIGN-06` §5.2.1 **`CLS <= 0.05`** | Web Vitals `layout-shift` 采样 |
| **骨架屏防闪烁验证** | Mock 接口响应耗时 `80ms`（`< 150ms` 阈值） | `.skeleton-block` 渲染次数 **`= 0`** | Playwright DOM Mutation 断言 |
| **单次 Diff 高亮收敛校验** | 通过深链接 `?diff=8#conclusion` 打开文档并等待 `1500ms` | 伪元素动画精确执行 `1` 次，`1500ms` 后 `getAnimations({ subtree: true })` 活跃数为 `0` 且 `data-highlight-pulse` 已清理 | Playwright `getAnimations()` + 属性断言 |

### 7.2 静态代码质量门禁（CI CSS / Stylelint Rules）

在前端构建与持续集成（Continuous Integration, CI）流水线中启用以下确定性静态检查规则，违规直接阻断合并：

| 门禁编号 | 校验目标 | 违规判定规则 | 修复指引 |
| :--- | :--- | :--- | :--- |
| **GATE-MOT-01** | 禁止 `transition: all` | 检出 `transition: all` 或 `transition-property: all` | 显式声明白名单属性（如 `opacity, transform`） |
| **GATE-MOT-02** | 禁止 `ease-in` 与起步过缓曲线 | 检出 `ease-in` 关键字或首位控制点 `x1 > 0.5 && y1 < 0.2` 的自定义贝塞尔曲线 | 替换为 `var(--ease-out)` 或 `var(--ease-in-out)` |
| **GATE-MOT-03** | 禁止物理与逻辑布局属性动画 | `transition-property` 或 `@keyframes` 中出现任意物理布局属性（`width`、`height`、`min/max-width`、`min/max-height`、`top`、`right`、`bottom`、`left`、`margin*`、`padding*`、`border-width`、`font-size`、`grid-template-*`、`background-position`）或 **CSS 逻辑布局属性**（`inline-size`、`block-size`、`min/max-inline-size`、`min/max-block-size`、`inset`、`inset-inline*`、`inset-block*`、`margin-inline*`、`margin-block*`、`padding-inline*`、`padding-block*`） | 改用 `transform`（`translate` / `scale` / `scaleX`）、`opacity` 或单帧布局切态 |
| **GATE-MOT-04** | 禁止硬编码交互时长与超限时长 | CSS 样式中交互过渡直接手写 `ms`/`s` 数值或裸关键字（如 `0ms linear`、`120ms ease`），或非 `T-Async` 过渡时长 `> 200ms` | 统一引用 `--dur-*` 与 `--ease-*` 令牌 |
| **GATE-MOT-05** | 禁止 `allow-discrete` 混入简写 | 扫描 **CSS / Stylelint 样式源文件**检出 `transition:` 简写行内包含 `allow-discrete`（明确豁免 `dialogMotion.ts` 内用于运行时特性探测的 `canTransitionDisplay()` 离屏探针字符串） | 拆分为独立的 `transition-behavior: allow-discrete;` 声明 |
| **GATE-MOT-06** | 禁止未受控无限动画 | `@keyframes` 调用含 `infinite` 但未标注白名单（仅允许 `.skeleton-block::after` 且必须包裹于 `@media (prefers-reduced-motion: no-preference)`） | 改为单次收敛动画或静态语义状态标识 |
| **GATE-MOT-07** | 禁止动效样式裸色值与无序 `z-index` | 组件动效 CSS 检出裸 `#hex` / `rgb()` / `rgba()` 或非 `var(--z-*)` 的硬编码层级（除 `isolation: isolate` 局部伪元素背景层 `z-index: -1` 外；联动 `DESIGN-06` `lint-design-tokens.mjs`） | 替换为 `--backdrop-modal`、`--backdrop-drawer`、`--skeleton-shimmer` 与 `--z-*` 语义令牌 |

### 7.3 减弱动态效果与边界场景自动化验收用例（E2E Matrix）

在 Playwright 端到端测试中显式配置 `page.emulateMedia({ reducedMotion: 'reduce' })` 及常规视口矩阵，强制通过以下 8 项核心断言：

1. **AC-MOT-R1（空间位移归零与时长收敛）**：在 `reduce` 模式下打开 Radix 下拉菜单、`/` 斜杠浮层、标准模态 `<dialog>` 与四档断点覆层抽屉，验证 `getComputedStyle(el).transform` 恒为 `none`（居中 Toast 仅含 `translateX(-50%)` 且垂直偏移为 `0px`），且实际过渡时长 `=== 100ms`（`--dur-reduced-fade`）。
2. **AC-MOT-R2（对话框防误关、零卡死关闭与快速重开）**：
   - 在不支持原生离散退场的浏览器模拟条件下，打开含 `.skeleton-block` 加载态的高危弹窗（`closedby="none"`），按 `Esc` 验证弹窗保持打开（不被击穿）；点击取消按钮验证关闭耗时 `<= 220ms`（不被骨架无限动画拖至 `300ms` 超时）；
   - 在关闭后 `50ms` 内立即重新打开弹窗，验证 `dialog.open === true`、`!dialog.hasAttribute('data-closing')` 且 `opacity === '1'`（无隐形假死竞态）；
   - 在 `reduce` 模式下关闭弹窗在 `<= 150ms` 内完成。
3. **AC-MOT-R3（右抽屉点击可达与移动端安全区零重叠）**：在 `1024×768`、`820×1180` 与 `390×844`（模拟 `safe-area-inset-bottom: 34px`）视口下展开 `.right-panel`，验证 `z-index(right-panel) > z-index(drawer-backdrop)`、面板内主按钮可正常命中点击，且移动端抽屉底边与 Toast 底边均位于 `52px + 34px` 底部导航栏之上零重叠。
4. **AC-MOT-R4（状态反馈完整保留与 Toast 优先级仲裁）**：在 `reduce` 模式下切换开关与触发复制链接，验证开关终态与 Toast 正常呈现；当常驻 `role="alert"` Toast 处于可见态时触发普通 `role="status"` Toast，验证告警不被覆盖直至用户手动关闭。
5. **AC-MOT-R5（主题切换零残留 `will-change`）**：在抽屉过渡中途触发 `applyThemeSchemeAtomically('dark')`，验证所有元素过渡瞬时落位无浑浊中间色，且 `transitioncancel` 触发后节点 `data-animating` 立即清除（零 `will-change` 残留）。
6. **AC-MOT-R6（骨架屏零扫光与零坍缩）**：在 `reduce` 模式下模拟 `500ms` 延迟接口，验证流式 `.skeleton-block` 渲染高度 `> 0`（无 `contain: strict` 坍缩）且伪元素 `getAnimations().length === 0`。
7. **AC-MOT-R7（深链接平滑滚动降级与单次高亮）**：在 `reduce` 模式下通过 `?diff=8#conclusion` 跳转，验证 `getScrollBehavior() === 'instant'`、伪元素高亮保持静态 `1200ms` 后 `100ms` 淡出并移除标记。
8. **AC-MOT-R8（焦点轮廓瞬时可见与看板拖拽防吸附）**：在标准与 `reduce` 模式下使用 `Tab` 遍历工作区壳层，验证 `:focus-visible` `0ms` 可见且无裁切；在超 `4` 列看板拖拽卡片期间验证 `.board-lane-track` 的 `scroll-snap-type === 'none'`。
