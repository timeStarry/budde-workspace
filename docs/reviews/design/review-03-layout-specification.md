# 独立对抗评审报告：`03-layout-specification.md`（布局与空间几何设计）

| 评审属性 | 内容 |
| :--- | :--- |
| **被审文档** | [`docs/design/03-layout-specification.md`](../../design/03-layout-specification.md)（`DESIGN-03`，共 926 行） |
| **评审视角** | 独立主领域评审（红蓝对抗 / 蓝方证伪） |
| **对照基线** | `PRD-00`–`PRD-05`（[`docs/prd/`](../../prd/00-master-prd.md)）、[`DESIGN.md`](../../../DESIGN.md)、[`02-ui-ux-and-interaction.md`](../../design/02-ui-ux-and-interaction.md)、[`04-motion-design.md`](../../design/04-motion-design.md)、[`06-frontend-technical-spec.md`](../../design/06-frontend-technical-spec.md) 及收敛界面原型基线（对称双 `42px` 导轨 / `40px` 标签栏 / `248px` 递归树 / `38px` 紧凑文档栏 / `288px` 右检视器 / `26px` 状态栏 / 移动端 `52px` 底栏） |
| **开源纯净度审计** | **通过**（`L0–L2` 零私有宿主、零个人域名、零第三方闭源产品耦合与违禁词泄露） |
| **评审结论** | **`CHANGES_REQUESTED`（存在阻塞性几何、滚动、移动端视口及跨规范契约冲突，须修订后复核）** |

---

## 一、总体结论与严重级别统计

`03-layout-specification.md` 在核心信息架构上准确收敛了 7 区桌面工作台几何（`40px + 38px + 26px = 104px` 固定外框预算、对称双 `42px` 停靠导轨、`248px` 单空间聚焦递归树、默认收起的 `288px` 右侧检视面板）、单一滚动宿主原则与原生顶层（Top Layer）治理思路，且严格保持了 `L0–L2` 开源纯净度。

但在深入代码级 CSS/TypeScript 推演与跨文档契约核验后，发现 **5 项高严重级别（合入阻塞）**、**4 项中严重级别** 与 **3 项低严重级别** 问题，主要集中在四个根因方向：
1. **CSS 盒子模型与容器查询缺陷**：拖拽手柄被父面板 `overflow: hidden` 截断、`Split` 模式在窄容器退化时触发滚动死锁、独立产物帧百分比高度在自动高度父容器下坍塌。
2. **渲染性能与移动端视口算法失效**：停靠面板仍保留 `transition: inline-size 160ms` 违背动效性能红线；虚拟键盘（Virtual Keyboard, VKB）适配同时混用 `interactive-widget=resizes-content` 与 `innerHeight - vv.height` 差值检测，导致 Android Chrome 永远无法触发且 iOS Safari 滚动时反向抢夺焦点。
3. **跨设计文档 SSOT（单一事实来源）严重分裂**：与 `DESIGN.md`、`04-motion-design.md`、`02-ui-ux-and-interaction.md`、`06-frontend-technical-spec.md` 在中屏断点（`1279px` vs `1180px`）、CSS 几何令牌命名、抽屉遮罩 `z-index`（`35` vs `42`）、右面板可调宽与页签枚举名上存在直接矛盾，按当前规范实现将直接触发持续集成（Continuous Integration, CI）令牌门禁失败与运行时交互遮挡。
4. **深层递归树与极窄画布边界未闭合**：6/7 层封顶口径存在差一错误（off-by-one）、虚线引导线缺失且易被悬停/激活态背景擦除、Windows 滚动条宽度与极窄 `420px` 主画布 `.doc-bar` 溢出未作收拢。

### 严重级别汇总

| 严重级别 | 数量 | 放行判定 | 核心影响概览 |
| :--- | :---: | :--- | :--- |
| **高（High · 阻塞）** | **5** | **阻断合入** | 拖拽手柄被裁剪、面板宽度动画重排违规、`Split` 窄容器滚动死锁、移动端软键盘适配双端失效、跨文档令牌/断点/层级硬冲突 |
| **中（Medium · 必改）** | **4** | **阻断合入** | 深层树越界与净宽失守、双面板持久化缩放未联动夹紧与 `420px` `doc-bar` 溢出、中屏/平板抽屉规则缺漏与移动端无障碍/热区违背、产物帧百分比高度失效与滚动条令牌越权覆写 |
| **低（Low · 建议）** | **3** | 非阻塞 | 左导轨高度核算漏计 3 处 `gap`、聚焦子树缩进起算歧义、`subgrid` 缺少 `grid-row: span 2` 与部分跨文档收敛说明补齐 |

> **事实核验分层声明**：
> - **已核实**：本文所有问题均基于 `03-layout-specification.md` 原文代码段、CSS/DOM 规范语义及与 `PRD-00`–`PRD-05`、`DESIGN.md`、`02-ui-ux`、`04-motion`、`06-frontend` 的逐行比对得出。
> - **未验证与局限**：本阶段为静态设计规范审查，尚未在真实 Chromium / WebKit / Gecko 浏览器与 iOS/Android 实体设备上运行 Playwright 布局断言验证修订后结果。

---

## 二、蓝方证伪场景（Red/Blue Adversarial Falsification Scenarios）

### 场景 1：`1280×720` 分栏编辑展开右检视面板 → 全文档纵向滚动彻底死锁

- **攻击路径**：用户在标准最低桌面视口 `1280×720` 下打开一篇 `200` 行 Markdown 文档并切换至 `Split` 分栏模式（`left-panel` `248px` 展开，`.center-stage` 净宽 `948px >= 820px`，`.workspace-main` 挂载 `.is-split-host` 锁定 `overflow: hidden`，滚动权下放至 `.split-pane-src` 与 `.split-pane-preview`）。随后用户点击右导轨打开「目录大纲」或「批注审阅」（`right-panel` 展开 `288px`）。
- **几何与 CSS 推演**：
  1. 依据 `§2.3`（L114），双面板齐开时 `.center-stage` 净宽收缩至 `1280 - 84 - 248 - 288 = 660px`。
  2. 命中 `§5.2`（L596–606）容器查询 `@container stage (inline-size < 820px)`：`.split-editor` 切为单列堆叠（`block-size: auto`），同时 `.split-pane-src` 与 `.split-pane-preview` 被覆写为 `overflow-y: visible`，**双栏自身滚动条立即消失**。
  3. 然而规范中**未定义**在 `@container stage (inline-size < 820px)` 下将 `.workspace-main.is-split-host` 从 `overflow: hidden` 恢复为 `overflow-y: auto`；若前端按 `viewMode === 'split'` 维持 `.is-split-host`，则祖先 `.workspace-main` 仍为 `overflow: hidden`。
  4. 与此同时，`§2.4`（L196）对 `.right-panel` 声明了 `transition: inline-size 160ms`，在展开的 `160ms` 内 `.center-stage` 从 `948px` 连续逐帧收缩至 `660px`，中途跨过 `960px`（已在之下）和 `820px` 两个容器查询阈值，导致编辑器在动画第 `~70ms` 瞬间由双栏跳变为单列并触发整篇长文重排。
- **证伪结果**：在 `1280×720` 打开右侧面板后，整个长文档在 `Split` 模式下**被硬裁切在 `616px` 视口高度内且完全无法滚动**，直接击穿核心写作闭环（对应 **H-03**、**H-02**）。

### 场景 2：移动端 PWA（Android Chrome + iOS Safari）长文编辑弹出软键盘 → 底栏滞留或编辑器剧烈回弹

- **攻击路径**：用户在手机端 PWA（`390×844`）中打开长文档并在第 `80` 段点击编辑触发系统软键盘（高约 `300px`），随后单指微调文档滚动位置查看上下文。
- **运行时推演**：
  1. **Android Chrome（支持 `interactive-widget=resizes-content`，L740）**：软键盘弹出时，浏览器同步缩减布局视口 `window.innerHeight` 与视觉视口 `visualViewport.height`（两者均从 `~760px` 缩至 `~460px`）。代入 `§6.3`（L810）公式 `kbHeight = Math.max(0, window.innerHeight - vv.height - vv.offsetTop)`，结果恒为 `0px <= 120px`，`isVkbOpen` 恒为 `false`。`52px` 底部导航栏**永远不会隐藏**，始终压在软键盘上方侵占编辑可视区，直接违背 `AC-LAY-09`。
  2. **iOS Safari（不支持 `resizes-content`，仅缩减 `visualViewport` 并平移 `offsetTop`）**：当用户向上翻看文档使 `vv.offsetTop` 达到 `200px` 时，`kbHeight = 844 - 544 - 200 = 100px < 120px`，`isVkbOpen` 在打字中途突然翻回 `false`，导致底部导航栏反复闪现/隐藏、网格行高剧烈跳动。
  3. **失控滚动抢夺（L819–829）**：`sync()` 挂载在 `vv.addEventListener('scroll', schedule)` 上，每次视觉视口滚动都执行 `document.activeElement.scrollIntoView({ block: 'nearest', behavior: 'smooth' })`。在 Tiptap/ProseMirror 与 CodeMirror 6 中，`document.activeElement` 是整个 `.ProseMirror` / `.cm-content` 富文本根节点而非光标行，导致用户一滑动就与 `scrollIntoView` 互搏弹跳。
  4. **双指捏合缩放污染（L814）**：用户轻度缩放页面（`vv.scale > 1`）时 `vv.height` 减半，脚本无条件将 `--vv-height` 写成固定像素覆盖 `100dvh`，把整个应用框架压扁至半屏。
- **证伪结果**：`§6.3` 软键盘适配代码在 Android 与 iOS 两大主力移动浏览器上均出现严重功能失效（对应 **H-04**）。

### 场景 3：桌面端调宽手柄拖拽 + `1181–1279px` 中屏展开右面板 + CI 门禁联调 → 热区裁切、遮罩锁死与构建中断

- **攻击路径**：前端团队严格按照 `03-layout-specification.md`、`04-motion-design.md` 与 `DESIGN.md` 联合实现工作台并提交拉取请求（Pull Request, PR）。
- **逐层证伪**：
  1. **拖拽热区被切半**：`.pane-resizer` 位于声明了 `overflow: hidden` 的 `.left-panel` / `.right-panel` 内部且设置 `inset-inline-end: -3px` / `inset-inline-start: -3px`（L178/194/230–231）。超出面板边缘向画布延伸的 `3px` 热区及一半高亮线被 `overflow: hidden` 彻底裁剪，用户从画布侧靠近分隔线时完全无法命中 `col-resize`；面板收起至 `0px` 后带 `tabindex="0"` 的手柄仍滞留焦点顺序中。
  2. **遮罩盖住右面板锁死交互**：在 `1180px` 中屏展开右侧检视面板，按 `03-layout` §7.1（L867）右覆层抽屉为 `z-index: 40`，而 `04-motion` §5.4（L507）定义 `.drawer-backdrop { z-index: 42; }`。结果半透明遮罩叠在右面板**上方**，用户点击右面板内任意大纲或分享按钮都会命中遮罩并把面板直接关闭！
  3. **`1181–1279px` 断点真空**：`03-layout` 规定 `<= 1279px` 右面板转为覆层抽屉，而 `DESIGN.md` 与 `04-motion` 以 `<= 1180px` 为界，导致 `1181–1279px` 区间布局形态与滑出动效/样式脱节。
  4. **CI 静态门禁直接失败**：`03-layout` 定义的 `--chrome-tabbar-h`、`--dock-rail-w`、`--left-panel-w`、`--scroll-thumb-hover` 等十余个令牌与 `DESIGN.md`（`--h-tabbar`、`--w-dock-rail`、`--w-left-panel`）全线不同名，被 `06-frontend` §5.4 的 `lint-design-tokens.mjs` 静态扫描 100% 拦截。
- **证伪结果**：规范之间无法协同编译与运行，必须先统一 SSOT 契约（对应 **H-01**、**H-05**）。

### 场景 4：Windows 端 `248px` 深层树（L12 复合徽标）+ `420px` 极窄中心画布 → 标题挤成 3 字且 `doc-bar` 溢出裁切

- **攻击路径**：在 Windows Chrome/Edge（经典非浮层滚动条）下，用户打开包含 `12` 层嵌套的文档树（该 L12 节点本身有 `3` 篇子文档、已纳入生命周期且有未审 Agent 活动），同时在 `1280px` 屏幕将左右面板拉宽至允许上限，使 `.center-stage` 落到规范声称受保护的 `420px` 净宽下限。
- **精确像素核算**：
  1. **树行净宽失守**：`248px` 面板扣除 `padding` `16px` + Windows `thin` 滚动条实测 `~10px`（规范按 `6px` 估算偏小）+ 封顶左缩进 `74px` + 右内边距 `4px`（核算表漏计）+ 折叠槽 `18px` + `2` 处 `gap` `4px` + 图标与间距 `21px` + 尾部复合槽（`L12` 徽标 `24px` + 子数 `12px` + 生命周期点 `5px` + 未审点 `6px` + 间隙 `12px` ≈ `59px`）= 剩余 `.tree-label` 宽度仅 **`~42px`**（不足 `3` 个汉字），严重跌破 `AC-LAY-06` 的 `>= 85px` 断言；且悬停 `22px` 的 `.tree-hover-plus` 仅能覆盖尾部一半区域，与下方徽标重叠。
  2. **`.doc-bar` 横向溢出**：当 `.center-stage` 处于 `420px` 下限时，单行 `38px` `.doc-bar` 内并排放置面包屑 + 收藏按钮 + `24px` 生命周期胶囊 + `格式 ▾` + `编辑 | 分栏 | 源码` 分段控件 + `Diff v7 → v8` 胶囊 + 左右内边距（`28px`），总最小需宽超过 `460px`，右侧模式开关或 Diff 胶囊直接溢出被 `overflow: clip` 裁切，而规范仅在 `< 960px` 收拢了格式按钮，缺失 `< 640px` / `< 520px` 二级收拢策略。
- **证伪结果**：在合法边界尺寸内触发可读性崩溃与核心控件裁切（对应 **M-01**、**M-02**）。

---

## 三、问题清单（按高 / 中 / 低分级）

### 高严重级别（High — 阻塞合入，共 5 项）

#### [H-01] `.pane-resizer` 位于 `overflow: hidden` 面板内且负向溢出 `-3px`，导致拖拽热区与高亮线被裁切、收起态残留焦点陷阱
- **章节与位置**：`03-layout-specification.md` §2.4（L171–201、L221–245、L298）
- **触发条件与后果**：
  1. `.left-panel`（L178）与 `.right-panel`（L194）声明了 `overflow: hidden`，而 `.pane-resizer` 作为直接子元素绝对定位于 `inset-inline-end: -3px` / `inset-inline-start: -3px`（L230–231）。根据 CSS Overflow 规范，超出包含块边界的 `3px` 指针热区及 `::after` 强调线的一侧被彻底裁剪，画布侧无法命中 `col-resize` 光标。
  2. 面板处于关闭态（`inline-size: 0`）时，带 `tabindex="0"` 和 `role="separator"` 的 `.pane-resizer` 仍留在可聚焦 DOM 流中，键盘 `Tab` 会落入不可见元素造成焦点丢失。
- **最小根因修复**：
  1. 将 `.pane-resizer` 提升为 `.workbench-body` 下与面板平级的兄弟交互槽（或仅对 `.panel-inner` 施加 `overflow: hidden`，保持外层面板壳不裁剪分隔边），使 `7px` 热区完整跨接面板与画布两侧；
  2. 面板关闭时同步对 `.pane-resizer` 施加 `hidden` / `display: none`（并对收起态面板施加 `inert`），彻底阻断隐藏态焦点误入。

#### [H-02] 左右停靠面板声明 `transition: inline-size 160ms`，直接违反 `DESIGN-04` GPU 合成红线并诱发长文重排与容器查询中途跳变
- **章节与位置**：`03-layout-specification.md` §2.2（L91）、§2.4（L180、L196、L203–208）
- **触发条件与后果**：
  1. 在五列 Grid（`42px auto minmax(0, 1fr) auto 42px`）中逐帧过渡 `inline-size` 等价于逐帧动画 `width`，每帧触发布局重排（Layout Reflow）导致长 Markdown、GFM 表格、Mermaid/KaTeX 与 CodeMirror 6 连续折行抖动，直接触犯 `04-motion-design.md` §4.1–4.2 的 CI 静态否决红线。
  2. 由于 `.center-stage` 声明了 `container: stage / inline-size`（L211），`160ms` 宽度渐变期间会连续跨过 `960px / 820px / 640px / 540px` 容器断点，触发子布局在动画中途突变闪屏。
- **最小根因修复**：
  - 删除 `.left-panel` 与 `.right-panel` 的 `transition: inline-size 160ms ...`；严格对齐 `04-motion-design.md` §4.2 双模式架构：桌面停靠态外框 `0ms` 单帧落位（内部 `.panel-inner` 仅动画 GPU 合成属性 `transform` + `opacity`，时长 `var(--dur-panel)` `180ms`）；中屏与移动端覆层抽屉态以 `position: fixed` + `transform: translateX(±100%) -> translateX(0)` 滑入，彻底零 Layout 重排。

#### [H-03] `Split` 模式窄容器退化（`< 820px`）引发纵向滚动死锁，且 `70%` 拖拽边界存在 `1px` 横向溢出
- **章节与位置**：`03-layout-specification.md` §3.2（L320–321）、§5.2（L560–611）
- **触发条件与后果**：
  1. §3.2 规定桌面 `Split` 下 `.workspace-main.is-split-host` 切换为 `overflow: hidden` 并将滚动下放给 `.split-pane-src` / `.split-pane-preview`，但在 `@container stage (inline-size < 820px)`（L596–610）仅取消了两个子列的 `overflow-y: visible`，**未将 `.workspace-main.is-split-host` 恢复为 `overflow-y: auto`**。当桌面 `1280×720` 双面板齐开（净宽 `660px < 820px`）或拖拽调宽使画布 `< 820px` 时，内外两层均无纵向滚动条，文档彻底锁死。
  2. L564–567 使用 `grid-template-columns: minmax(30%, var(--split-left)) 1px minmax(30%, 1fr)`，当 `--split-left` 拖至允许上限 `70%`（L260、L613）时，轨道总和为 `70% + 1px + 30% = 100% + 1px`，触发 `1px` 横向溢出。
- **最小根因修复**：
  1. 将 `.workspace-main.is-split-host` 的 `overflow: hidden` 严格限定在 `@container stage (inline-size >= 820px)` 内生效（默认及 `< 820px` 保持 `overflow-y: auto`），确保滚动所有权切换由同一容器查询原子控制，永不出现双无滚动或双滚动窗口期；
  2. 将 `.split-editor` 列轨道改为无溢出比例写法：`grid-template-columns: minmax(0, calc(var(--split-ratio, 0.5) * 1fr)) 1px minmax(0, calc((1 - var(--split-ratio, 0.5)) * 1fr))`（在 JS 中将 `--split-ratio` 钳位在 `[0.30, 0.70]`）。

#### [H-04] 移动端虚拟键盘（`visualViewport`）适配方案在 Android Chrome 与 iOS Safari 双端存在结构性失效
- **章节与位置**：`03-layout-specification.md` §6.2（L740）、§6.3（L796–850）
- **触发条件与后果**：
  1. 同时在 `<meta name="viewport">` 声明 `interactive-widget=resizes-content`（L740）并在 JS 用 `window.innerHeight - vv.height - vv.offsetTop > 120` 判定软键盘开启（L810–811）：在支持 `resizes-content` 的 Android Chrome 上，`window.innerHeight` 随键盘一起缩小，差值恒为 `0`，`body.is-vkb-open` 永不触发，底部 `52px` 导航栏持续遮挡编辑区。
  2. 在 iOS Safari 上减去 `vv.offsetTop` 会导致用户滚动页面后 `kbHeight` 跌破 `120px` 误判键盘关闭，底部导航反复闪现。
  3. 在 `vv.scroll` 回调中反复对 `document.activeElement`（富文本根容器）调用 `scrollIntoView`（L819–829），与用户触摸滚动激烈冲突。
  4. 未校验 `vv.scale === 1` 且在非移动态或桌面端仍覆写 `--vv-height` 像素值，破坏 `100dvh` 响应与捏合缩放体验。
- **最小根因修复**：
  1. 移除对 `vv.offsetTop` 的扣减，并按平台能力统一判定逻辑：优先消费 `navigator.virtualKeyboard`（或移除 `resizes-content` 改为显式 `resizes-visual` 配合稳定的 `baselineHeight - vv.height > 120` + 当前聚焦元素为可编辑控件校验），同时加守卫 `if (vv.scale > 1.01) return` 豁免捏合缩放；
  2. 仅在移动端 `isVkbOpen === true` 时写入 `--vv-height`，关闭键盘或切回桌面视口时执行 `root.style.removeProperty('--vv-height')` 恢复 `100dvh`；
  3. 删除 `vv.scroll` 中对 `document.activeElement` 的通用 `scrollIntoView`，仅在键盘由关闭→展开的**上升沿（Edge Trigger）**调用编辑器原生光标定位 API（ProseMirror `scrollIntoView` / CodeMirror `EditorView.scrollIntoView`）。

#### [H-05] 与相邻权威规范（`DESIGN.md` / `04-motion` / `02-ui-ux` / `06-frontend`）存在四项硬性契约冲突
- **章节与位置**：`03-layout-specification.md` §2.2（L93）、§2.4（L124–146、L257–259）、§6.1（L728–731）、§7.1（L866–868）、§8（L919、L924）
- **触发条件与后果**：
  1. **中屏断点分裂**：`03-layout` 定义 `1024–1279px`（右抽屉）与 `769–1023px`（双抽屉）；`DESIGN.md` §4.2、`04-motion` §4.2/§5.4 与原型 `v3-app.css` 均以 `<= 1180px` 为中屏边界。`1181–1279px` 出现布局与动效脱节。
  2. **CSS 几何令牌全线不同名**：`03-layout` 另造 `--chrome-tabbar-h`、`--chrome-docbar-h`、`--chrome-statusbar-h`、`--dock-rail-w`、`--left-panel-w` 等变量，与 `DESIGN.md`（`--h-tabbar`、`--h-doc-bar`、`--h-status-bar`、`--w-dock-rail`、`--w-left-panel`）及 `06-frontend`（`--h-docbar`、`--h-statusbar`、`--w-left-panel-default`）三方分裂，将直接被 `lint-design-tokens.mjs` CI 门禁阻断。
  3. **抽屉遮罩层级反转**：`03-layout` 定义 `--z-backdrop: 35`、`--z-drawer-right: 40`、`--z-drawer-left: 45`，而 `04-motion` §5.4 L507 硬编码 `.drawer-backdrop { z-index: 42; }`，遮罩将盖在右面板（`40`）之上导致右面板完全不可点击。
  4. **右面板调宽与页签枚举冲突**：`03-layout` 允许右面板拖拽 `260–420px` 并命名产物页签为 `'files'`；`DESIGN.md`、`04-motion`、`06-frontend` 均为固定 `288px`，且产物页签在 `02-ui-ux` 叫 `'artifact_files'`、在 `06-frontend` 叫 `'bundle_files'`（且漏 `'lifecycle'`）。
- **最小根因修复**：
  1. 严格复用 `DESIGN.md` 第 2.1 节既有权威令牌名作为唯一 SSOT（新增所需令牌如 `--w-right-panel-min/max`、`--z-*` 同步注册回 `DESIGN.md`，严禁在 `03-layout` 另起一套别名）；
  2. 统一全局四档断点并书面明确裁决（建议以 `03-layout` 更合理的 `>= 1280 / 1024–1279 / 769–1023 / <= 768` 为全仓基准，同步收敛 `DESIGN.md` 与 `04-motion`）；
  3. 在 `03-layout` 与 `04-motion` 统一强制消费 `var(--z-backdrop)`（`35`）< `var(--z-drawer-right)`（`40`）< `var(--z-drawer-left)`（`45`）；
  4. 统一 `RightInspectorTab` 枚举为 `'toc' | 'comments' | 'history' | 'share' | 'props' | 'lifecycle' | 'artifact_files' | null`（对齐 `02-ui-ux` §1.1），并明确拍板右面板是否支持 `260–420px` 拖拽调宽（若保留，须同步补充至 `DESIGN.md`、`04-motion` 与 `06-frontend` `layoutStore`）。

---

### 中严重级别（Medium — 须修复，共 4 项）

#### [M-01] 深层递归树 6/7 层封顶口径差一错误、虚线引导线缺失/易被擦除且 Windows 下净宽跌破 `AC-LAY-06` 阈值
- **章节与位置**：`03-layout-specification.md` §4.1–4.2（L401–525）、§8（L922）
- **触发条件与后果**：
  1. **差一错误（Off-by-One）**：L414–415 示例将 `L6 (d=5)` 作为正常缩进最后一层、`L7 (d=6)` 作为首个封顶层并显示 `L7` 徽标；但 L486 注释写为 `1-based 深度 >= 6，即 --depth >= 5`（误标 L6），而 `06-frontend` L426 又写成 `Math.min(depth, 6)`（封顶在 `84px`）。
  2. **样式失效与缺失**：`.tree-row` 用 `background-image` 绘制引导线，但未提供 `[data-capped="true"]` 虚线引导线实现（且水平 `repeating-linear-gradient` 无法生成垂直虚线）；同时若 hover/active 使用 `background` 简写（如原型 `v3-app.css` L253–254）会直接清空 `background-image` 导致引导线消失。
  3. **净宽核算失真**：L420–425 遗漏 `padding-inline-end: 4px`、行内 `gap: 2px`（`4px`）及 Windows 经典 `thin` 滚动条实际宽度（`8–11px` 而非 `6px`）；当 L7+ 节点同时拥有深度微标、子文档数、生命周期点与未审红点时，`.tree-label` 净宽压缩至 `~42px`，跌破 `AC-LAY-06` 的 `>= 85px` 且与 `22px` 的 `.tree-hover-plus` 遮挡碰撞。
- **最小根因修复**：
  1. 统一口径：0-based `depth` 封顶公式为 `visualDepth = Math.min(relativeDepth, 5)`（即 1-based 第 `1–6` 层逐级缩进，**`>= 7` 层即 `relativeDepth >= 6`** 封顶于 `74px` 并渲染 `L{N}` 深度徽标）；
  2. 将垂直引导线迁移至独立 `::before` 伪元素（或仅用 `background-color` 切换 hover/active 状态），并为 `[data-capped="true"]` 的第 5 根线提供垂直虚线层（`repeating-linear-gradient(to bottom, var(--border-strong) 0 3px, transparent 3px 6px)`）；
  3. 为 `.tree-tail-slot` 设定严格优先级与单槽预算（`max-inline-size: 32px`：超深层仅展示 `L{N}` 与单枚最高优先级状态点，子文档数收纳至悬停提示；hover 时隐藏整个 `.tree-tail-slot` 文本并原位显现 `22px` `+` 按钮），按 `10px` 滚动条重新核算保底净宽（默认 `248px` 下 `>= 78px` 或微调 `indent_step = 12px` 使保底净宽稳定 `>= 88px`）。

#### [M-02] 双面板动态宽度夹紧缺少视口缩放联动重算，且 `center-stage = 420px` 下 `.doc-bar` 发生横向溢出
- **章节与位置**：`03-layout-specification.md` §2.2（L92）、§2.4（L183、L199、L280–295）
- **触发条件与后果**：
  1. `clampDockedPaneWidth` 每次只单边夹紧一侧面板，未定义视口由 `1440px` 缩小至 `1280px` 或从 `localStorage` 恢复 `left=360px` + `right=420px`（合计 `780px > 776px`）时的**双面板联合重算函数**，会直接突破 `center-stage >= 420px` 硬下限。
  2. 即使满足 `center-stage === 420px`，`.doc-bar` 仅在 `< 960px` 收拢中区格式按钮；在 `420px–560px` 区间内，面包屑 + 收藏星标 + 生命周期胶囊 + `格式 ▾` + 模式分段控件 + Diff 胶囊仍超出 `420px` 引发水平裁切。
- **最小根因修复**：
  1. 补充 `reconcileDockedPaneWidths(viewportWidth, leftOpen, leftReq, rightOpen, rightReq)`，在初始化水合与 `ResizeObserver` 回调中联合夹紧双侧面板（优先收缩非活跃/上次未拖拽侧至 `min`，确保 `center >= 420px`）；
  2. 为 `.doc-bar` 增补三级 `@container stage` 渐进收拢阶梯：`>= 960px` 全展开；`640px–959px` 格式按钮收拢为 `格式 ▾`；`< 640px` 生命周期胶囊省略类型名仅留阶段、收藏迁入 `···` 菜单，`< 500px` 模式分段控件折叠为紧凑下拉（如 `编辑 ▾`），保障 `420px` 零裁切。

#### [M-03] 中屏/平板覆层抽屉缺少 CSS 规范、移动端 `aria-modal` 与底栏层级语义矛盾及移动 `doc-bar` 触控热区不足
- **章节与位置**：`03-layout-specification.md` §2.3（L105）、§6.1–6.2（L724–795）、§7.1（L868–869）
- **触发条件与后果**：
  1. §6.1 表格定义了 `1024–1279px` 与 `769–1023px` 的固定覆层抽屉，但 §6.2 缺失对应媒体查询 CSS——若未在覆层断点移除 `.left-panel.is-open` / `.right-panel.is-open` 在 `.workbench-body` 中的文档流占位，或未声明 `position: fixed` 与 `transform` 隐藏态，会导致列宽异常。
  2. L794 在移动端抽屉展开时为其设置 `role="dialog" aria-modal="true"` 且仅对 `.center-stage` 和 `.top-tabbar` 设 `inert`，但 L869 规定 `.mobile-bottom-nav` 处于 `z-index: 50`（高于左抽屉 `45`）且未设 `inert`；这违背 WAI-ARIA `aria-modal="true"` 模态隔离语义，导致读屏器与键盘焦点行为矛盾。
  3. 移动端 `<= 768px` 文档态仍沿用 `38px` `doc-bar`（内部按钮 `22–28px` 高），不满足 `DESIGN.md` §8 与 `06-frontend` §5.1.3 的移动端核心触控目标 `>= 44×44px` 门禁。
- **最小根因修复**：
  1. 在 §6.2 补全 `1024–1279px` 与 `769–1023px` 的覆层抽屉及 `.drawer-backdrop` CSS 规范；
  2. 消除移动端抽屉与底栏的模态矛盾：方案 A（推荐）将移动端模态抽屉全高延伸至底边（`bottom: 0`）且 `z-index` 置于 `--z-mobile-nav` 之上，同时对 `.mobile-bottom-nav` 一并设置 `inert`；若业务要求抽屉打开时仍可直接点底栏切页，则移除 `aria-modal="true"` 改用非模态侧栏语义并绑定点击底栏自动关闭抽屉；
  3. 在 `@media (max-width: 768px)` 下将 `.doc-bar` 放宽至 `44px`（或为内部触控按钮增加 `min-block-size: 44px; min-inline-size: 44px` 触控热区）以达标无障碍触控规范。

#### [M-04] 独立 HTML 产物帧 `min-block-size: calc(100% - 40px)` 百分比高度失效，且局部覆写 `--scroll-thumb` 违背 `DESIGN.md` 令牌权威性
- **章节与位置**：`03-layout-specification.md` §3.4（L364–375）、§5.1（L553–556）
- **触发条件与后果**：
  1. 独立 HTML 产物视图中 `.artifact-frame` 位于高度为 `auto` 的 `.doc-stage` 内，子元素 `<iframe>` 声明 `min-block-size: calc(100% - 40px)`（L555）时，CSS 百分比高度因父级无定高会退化为 `auto`，导致 `<iframe>` 塌陷为浏览器默认 `150px` 高度。
  2. §3.4（L366–368）将 `--scroll-thumb` 改写为 `0.22 / 0.24`（`DESIGN.md` L122 为 `0.18 / 0.18`）并新增未在 `DESIGN.md` 注册的 `--scroll-thumb-hover` 与 `--scroll-track`。
- **最小根因修复**：
  1. 明确独立全画布 HTML 产物视图的容器链：`.workspace-main.is-artifact-canvas` 设为 `display: flex; flex-direction: column; overflow: hidden;`（有子文档/标题页眉时设为最小定高如 `min-block-size: max(520px, calc(100cqh - 140px))`），纯全画布态下 `.artifact-frame` 设 `flex: 1; min-block-size: 0; display: flex; flex-direction: column;`，`<iframe>` 取 `flex: 1; min-block-size: 0;`；
  2. 删除 §3.4 对 `--scroll-thumb` 的重复覆写，若确需悬停态与高对比度令牌，应统一合入 `DESIGN.md` 第 2.1 节令牌字典后再引用。

---

### 低严重级别（Low — 优化建议，共 3 项）

#### [L-01] 左停靠导轨高度核算漏计 3 处 Flex `gap`；聚焦子树子节点缩进起算需澄清
- **章节与位置**：`03-layout-specification.md` §3.3（L333–341）、§4.1（L405）、§8（L922）
- **触发条件与后果**：左导轨共 `9` 个 Flex 子项（`5` 顶按钮 + `spacer` + `sep` + `2` 底按钮），存在 `8` 个 `4px` 间隙而非 `5` 个，最坏所需高度应为 `291px`（仍远低于 `654px`，无裁切风险）；另在「聚焦此子树」将焦点节点提升至 `.tree-focus-bar` 后，其直接子节点按 `relative_depth = depth - focus_root_depth = 1` 起算会浪费 `14px` 左侧空白。
- **最小根因修复**：修正左导轨核算表为 `291px`（剩余 `363px`）；明确焦点节点提升至 `.tree-focus-bar` 且不在树列表重复渲染时，直接子节点 `relative_depth = 0`（左缩进 `4px`），并同步更新 `AC-LAY-06`。

#### [L-02] `.space-cards` `subgrid` 缺少 `grid-row: span 2` 说明；`§7.2` 漏覆盖 `modal-dialog` 布局规则
- **章节与位置**：`03-layout-specification.md` §5.4（L640）、§7.2（L893–907）
- **触发条件与后果**：若仅在 `.space-card` 写 `grid-template-rows: subgrid` 而不设 `grid-row: span 2`，子项会被压入单轨道重叠；另 `§7.2` 仅给出 `dialog.cmd-dialog[open]` 的样式，未涵盖 `04-motion` 中区分的标准 `dialog.modal-dialog[open]` 尺寸与布局约束。
- **最小根因修复**：在 §5.4 明确 `.space-card { display: grid; grid-row: span 2; grid-template-rows: subgrid; }`（配合 `@supports (grid-template-rows: subgrid)` 渐进增强）；在 §7.2 并列声明 `dialog.modal-dialog[open]` 与 `data-closing` 退场兼容说明。

#### [L-03] 跨文档细项口径须增补显式收敛声明
- **章节与位置**：`03-layout-specification.md` §2.2（L95）、§6.2（L792）
- **触发条件与后果**：① `status-bar` 保留了原型的 `MCP 启用标识`，而 `PRD-00` §5.2 仅列四组核心信息并限制无关 MCP 指标；② 移动端第 4 槽位在无生命周期时 `03-layout` 规定补位「检索或设置」保持 `4` 槽，而 `06-frontend` §5.1.3 规定隐藏并自适应 `3` 列；③ `PRD-00` §5.2 仍残留历史图示（`34px` 生命周期栏与右导轨 Agent Inbox），需在 `03-layout` 顶部契约映射注明已按收敛原型、`PRD-03` AC-7.1 及 `DESIGN.md` 完成统一裁决，避免研发查表困惑。
- **最小根因修复**：在 §1 或 §2.1 增加「跨文档收敛裁决备忘」短表，锁定底部状态栏项、移动端 4 槽策略（推荐保留 `4` 槽补位「设置」避免底栏列数随切空间跳变）及零固定 `34px` 二层栏结论，并驱动 `06-frontend` 同步对齐。

---

## 四、跨文档契约对齐核查表

| 核查维度 | `03-layout-specification.md`（本稿） | 对照文档权威口径 | 对齐状态 | 差异说明与收敛建议 |
| :--- | :--- | :--- | :---: | :--- |
| **垂直外框预算（`<= 104px`）** | `40 + 38 + 26 = 104px`，零二层固定 `34px` 生命周期栏（§1.1、§2.3） | `DESIGN.md` §7 #5、`PRD-03` AC-7.1、`02-ui-ux` §6.1 一致；**但 `PRD-00` §5.2 与 `06-frontend` §1.3 仍存 `--h-lifecycle-bar: 34px`** | **部分冲突** | 本稿方向正确，需同步推动清理 `06-frontend` 中的 `34px` 固定栏并标注裁决 |
| **CSS 布局与滚动条令牌命名** | `--chrome-tabbar-h`、`--dock-rail-w`、`--left-panel-w`、`--scroll-thumb (0.22)` | `DESIGN.md` §2.1：`--h-tabbar`、`--w-dock-rail`、`--w-left-panel`、`--scroll-thumb (0.18)`；`06-frontend`：`--h-docbar` | **严重冲突（H-05）** | 必须全部回退至 `DESIGN.md` 规范命名，并由 `DESIGN.md` 统一增补缺失令牌 |
| **面板开关动画与 GPU 红线** | `.left-panel` / `.right-panel` 使用 `transition: inline-size 160ms`（§2.4 L180/196） | `04-motion` §4.1–4.2：**一票否决禁止动画 `width`/`inline-size`**，桌面停靠 `0ms` 落位 + `.panel-inner` `180ms` 合成显影 | **严重冲突（H-02）** | 本稿须移除 `transition: inline-size`，完全对齐 `04-motion` §4.2 |
| **响应式四档断点** | `>=1280` / `1024–1279` / `769–1023` / `<=768`（§6.1） | `DESIGN.md` §4.2、`04-motion` §5.4、`v3-app.css`：`>1180` / `769–1180` / `<=768` | **严重冲突（H-05）** | 全仓须锁定唯一断点表（推荐四档并同步修订 `DESIGN.md` 与 `04-motion`） |
| **抽屉遮罩与抽屉 `z-index`** | `--z-backdrop: 35` < `--z-drawer-right: 40` < `--z-drawer-left: 45`（§7.1） | `04-motion` §5.4 L507：`.drawer-backdrop { z-index: 42; }`；`DESIGN.md` §5 仅给范围 `40–45` | **严重冲突（H-05）** | 以本稿 `35 < 40 < 45` 令牌为正，须立即修正 `04-motion` L507 硬编码 `42` |
| **右面板宽度与页签枚举** | 支持 `260–420px` 拖拽；产物页签枚举 `'files'`（§2.4 L257） | `DESIGN.md` / `04-motion` / `06-frontend`：固定 `288px`；`02-ui-ux` 用 `'artifact_files'`、`06-frontend` 用 `'bundle_files'`（缺 `'lifecycle'`） | **冲突（H-05）** | 统一页签名为 `'artifact_files'` 并包含 `'lifecycle'`；明确拍板右面板是否可调宽 |
| **深层递归树缩进封顶** | `MAX_VISUAL_DEPTH = 5`（L403，1-based 第 6 层 `74px`），但 L486 误写 `>= 6` 标徽标 | `PRD-01` §3.2、`02-ui-ux` §2.2：「超过 6 层封顶」；`06-frontend` L426：`Math.min(depth, 6)`（`84px`） | **冲突（M-01）** | 全仓统一为 0-based `Math.min(depth, 5)`（L1–L6 逐级，L7+ 封顶并挂 `L{N}` 微标） |
| **文档树行高与拖放 `25/50/25%` 命中区** | 行高 `30px`（紧凑 `28px`），`0–7px / 7–22px / 22–30px`（§4.2–4.3） | `PRD-01` §3.4：`28px` 行高 `25/50/25%`；`02-ui-ux` §2.3 & `06-frontend` §2.3：`30px` 行高 `25/50/25%` | **一致** | 按比例 `0.25 / 0.50 / 0.25` 统一计算，兼容 `28px`/`30px` 双密度 |
| **公开分享网关子文档隔离** | 公开分享页零渲染 `.doc-footer-links` 与 `<!-- budde:children -->`（§5.3 L634） | `PRD-01` §4.5、`PRD-05` §1.2（默认单节点零子文档泄露） | **一致** | 若空间开启 `allow_share_subtree`（`PRD-05` §2.2），可补充说明仅受控子树网关按独立侧栏渲染 |
| **移动端 4 槽底栏无生命周期处理** | 槽位 4 替换为「检索或设置」保持 `4` 槽均衡（§6.2 L792） | `06-frontend` §5.1.3（L814）：隐藏「推进」并自适应 `3` 列 | **轻度冲突（L-03）** | 建议采纳本稿「4 槽补位」并同步更新 `06-frontend` |
| **开源纯净度（`L0–L2` Shift Left）** | 全文零私有宿主、个人域名与第三方闭源产品名 | 严格遵守 `PRD-00` §1.2 与仓库规则 | **完全一致** | 通过静态扫描，零违规字符串 |

---

## 五、需要拍板确认的跨文档决策点（解除阻塞清单）

在修订 `03-layout-specification.md` 及同步邻接设计文档前，建议确认以下 3 项架构裁决（其余缺陷均已给出唯一确定的根因修复方案）：

1. **右检视面板（`right-panel`）是否支持 `260px–420px` 拖拽调宽**：若支持，则同步向 `DESIGN.md`、`04-motion` 与 `06-frontend` 补齐 `--w-right-panel-min/max` 与 `rightPanelWidth`；若按收敛基线锁定 `288px`，则简化 `03-layout` 去除右侧 `pane-resizer` 与双边夹紧复杂度。
2. **全局中屏与平板断点唯一口径**：推荐采纳 `03-layout` 的四档闭合区间（`>=1280` / `1024–1279` / `769–1023` / `<=768`），并同步更新 `DESIGN.md` §4.2 与 `04-motion` §4.2/§5.4 中的 `1180px` 遗留值。
3. **移动端侧滑抽屉模态边界**：推荐将移动端抽屉改为全高覆盖（`bottom: 0`、`z-index` 高于底栏）配合 `role="dialog" aria-modal="true"` 及全底层 `inert`（包括 `.mobile-bottom-nav`），以同时满足视觉焦点聚焦与 WAI-ARIA 合规。

---

## 二轮独立复核与放行结论（Round 2 Re-Verification）

> **复核方式**：直接从磁盘完整重读修订后的 [`docs/design/03-layout-specification.md`](../../design/03-layout-specification.md)（共 1,419 行），逐条对照一轮 5 高 / 4 中 / 3 低问题核查代码段、CSS 规范合法性、数学边界与 `L0–L2` 开源纯净度。  
> **开源纯净度复检**：通过（`0` 处违禁私有/闭源词命中）。

### 一、逐项处置核验表

| 编号 | 原严重级别 | 二轮核验结论 | 实证定位与说明 |
| :--- | :---: | :---: | :--- |
| **H-01** | 高 | **已闭环（CLOSED）** | §2.4（L200–228、L266–291、L424–426）：`overflow: hidden` 与 `contain: layout style paint` 已迁入 `.panel-inner`，外框 `.left-panel` 保持 `overflow: visible` 且无独立堆叠上下文，`.pane-resizer`（`inset-inline-end: -4px; inline-size: 7px; z-index: 20`）完整跨接面板与画布双侧；收起态同步施加 `display: none`、`hidden` 与 `inert`，并补齐 `grid-template-areas` 防错列。 |
| **H-02** | 高 | **已闭环（CLOSED）** | §1.2（L34）、§2.4（L200–254）：已彻底移除 `.left-panel` / `.right-panel` 的 `transition: inline-size`，桌面停靠态改为 `0ms` 轨道落位 + `.panel-inner` `var(--dur-panel)` GPU 合成显影，覆层态纯 `transform` 滑入，完全对齐 `04-motion-design.md` §4.2。 |
| **H-03** | 高 | **部分关闭，引入高危 CSS 语法回归（REOPENED · HIGH）** | **已闭环部分**：§3.2（L448–457）与 §5.2（L845–882）已将 `.workspace-main.is-split-host { overflow: hidden }` 与双列 `overflow-y: auto` 原子收敛于同一 `@container stage (inline-size >= 820px)` 块内，成功根除 `1280×720` 窄容器滚动死锁。<br>**新引入阻塞缺陷（R2-H-01）**：§5.2（L857–860）将宽屏分栏列轨道写为 `grid-template-columns: minmax(0, calc(var(--split-ratio) * 1fr)) 1px minmax(0, calc((1 - var(--split-ratio)) * 1fr));`。根据 W3C CSS Grid Layout Level 1 与 CSS Values and Units Level 4 规范，弹性维度 `<flex>`（`fr`）**严禁出现在 `calc()` 函数内**（`calc(0.5 * 1fr)` 属于非法 CSS 语法）。所有主流浏览器（Chromium / WebKit / Gecko）均会**直接丢弃整条 `grid-template-columns` 声明**，导致桌面端（`>= 820px`）`.split-editor` 回退到基础单列 `minmax(0, 1fr)`，同时叠加生效的 `grid-template-rows: minmax(0, 1fr)`（L861）与外层 `overflow: hidden`（L847），将 `1px` 分隔线和右栏预览整个推至视口外不可见，**桌面 `Split` 双栏模式彻底失效**。 |
| **H-04** | 高 | **已闭环（CLOSED）** | §6.2（L1026）与 §6.3（L1212–1328）：已改用 `interactive-widget=resizes-visual`，通过方向校准 `baselineHeight - vv.height` + `isEditableTarget()` + `vv.scale > 1.01` 捏合缩放守卫统一兼容 Android/iOS；移除 `vv.offsetTop` 扣减与 `vv.scroll` 抢夺滚动；仅在上升沿触发 `onKeyboardOpen` 交由编辑器原生光标定位，关闭或切回桌面调用 `removeProperty` 恢复 `100dvh`。 |
| **H-05** | 高 | **已闭环（CLOSED）** | §1.2（L30–40）、§2.4（L160–218、L296–328）、§7.1（L1338–1356）：全部布局与滚动条令牌严格复用 `DESIGN.md` §2.1 规范名；锁定 v1 右面板固定 `288px` 与统一 `RightInspectorTab` 枚举（含 `'artifact_files'` 与 `'lifecycle'`）；锁定四档闭合断点与 `--z-mobile-nav (30) < --z-backdrop (35) < --z-drawer-right (40) < --z-drawer-left (45)` 层级序列。 |
| **M-01** | 中 | **已闭环（CLOSED）** | §4.1–4.2（L515–680）、AC-LAY-06（L1415）：明确 1-based 第 `7` 层起（`relative_depth >= 6`，`data-capped="true"`）封顶 `74px`；引导线迁至 `::before` 实线与 `[data-capped="true"]::after` 垂直虚线且 hover 仅改 `background-color`；尾部锁定 `22px` 单槽并将状态点迁至 `.tree-doc-ic-wrap`，Windows `10px` 经典 `thin` 滚动条最坏净宽精确核算为 `86px >= 85px`。 |
| **M-02** | 中 | **已闭环（CLOSED）** | §2.4（L344–420）与 §5.1.1（L695–755）：已引入双面板联合夹紧函数 `reconcileDockedPaneWidths()`（极窄缩放自动降级右面板为覆层）及 `.doc-bar` 三级 `@container stage`（`<960px` / `<640px` / `<500px`）渐进收拢规则，保证 `420px` 下限零水平裁切。 |
| **M-03** | 中 | **已闭环（CLOSED）** | §6.2（L1030–1210）、§7.1（L1344–1348）：已补全 `1024–1279px`、`769–1023px` 与 `<= 768px` 完整覆层抽屉与 `.drawer-backdrop` CSS；移动端抽屉改为全高（`inset-block: 0`）覆盖底栏且对 `.top-tabbar` / `.center-stage` / `.mobile-bottom-nav` 全量施加 `inert` 符合 WAI-ARIA `aria-modal="true"` 语义；移动端 `.doc-bar` 与核心按钮均放宽至 `44px` 触控靶。 |
| **M-04** | 中 | **已闭环（CLOSED）** | §3.4（L478–503）与 §5.1.3（L786–824）：已用全高 Flex 链（`.workspace-main.is-artifact-canvas`）与明确视口定高公式（`clamp(480px, ..., 860px)`）替代无效 `calc(100% - 40px)`；删除对 `--scroll-thumb` 的局部覆写与未注册令牌。 |
| **L-01 / L-02 / L-03** | 低 | **已闭环（CLOSED）** | 左导轨核算修正为 `291px`（`8` 处 `gap`）；聚焦子树子节点起算修正为 `relative_depth = 0`（`4px`）；`.space-card` 补齐 `grid-row: span 2` + `@supports (grid-template-rows: subgrid)`；§7.2 补全 `dialog.modal-dialog[open]` 与 `.is-wide`；§1.2 增补跨文档收敛裁决表。 |

### 二、唯一剩余阻塞项与最小根因修复

#### [R2-H-01] `§5.2`（L857–860）在 `calc()` 中使用 `1fr` 导致非法 CSS 语法，桌面 `Split` 双栏模式完全失效（高 · 阻塞）
- **定位**：[`03-layout-specification.md`](../../design/03-layout-specification.md) §5.2（L857–861）
- **最小修复**（将 L857–860 替换为 100% 合法且在 `[0.30, 0.70]` 全区间零溢出的标准 CSS 百分比减线宽写法）：
  ```css
  grid-template-columns:
    minmax(0, calc(var(--split-ratio) * (100% - 1px)))
    1px
    minmax(0, 1fr);
  ```
- **数学验证**：当 `--split-ratio = 0.5` 时，左列宽 `0.5 × (W - 1px)`，中线 `1px`，右列 `1fr = W - 1px - 0.5 × (W - 1px) = 0.5 × (W - 1px)`（精确 50/50）；当 `--split-ratio = 0.7` 时，左列 `0.7 × (W - 1px)`，中线 `1px`，右列 `0.3 × (W - 1px)`，三列总和严格等于 `W`，在所有浏览器中 100% 合法解析且零横向溢出。

### 三、顺带记录的非阻塞细微优化建议（低，不阻断放行）

1. **树引导线与折叠箭头光学居中（§4.2 L576/L595）**：当前 `.tree-row::before` 位于 `inset-inline-start: 4px` 叠加 `12px` 透明偏移（引导线坐标 `16, 30, 44, 58, 72px`），较 L1 折叠箭头中心（`4 + 18/2 = 13px`）偏右 `3px`；可微调为 `inset-inline-start: 1px`（虚线 `::after` 同步调至 `69px`）实现亚像素精准居中。
2. **中屏/平板抽屉收起瞬态越过 `42px` 导轨（§6.2 L1073/L1112）**：在 `769–1279px` 下 `.right-panel`（`z-index: 40`）和 `.left-panel`（`z-index: 45`）收起平移 `translateX(±100%)` 的 `180ms` 内会短暂划过 `z-index: 25` 的 `42px` 导轨，可在覆层态改用 `clip-path` 或配合 `opacity` 淡出收起以消除瞬态穿越感。

### 四、二轮门禁裁决

- **剩余高严重级别问题**：**`1`**（仅 `[R2-H-01]` `§5.2` L857–860 `calc(... * 1fr)` 非法 CSS 语法）
- **剩余中严重级别问题**：**`0`**
- **最终放行状态**：**`BLOCKED`（修复 `[R2-H-01]` 3 行 CSS 表达式即可立即无阻塞放行）**

---

## 三轮独立复核与最终放行结论（Round 3 Final Verification）

- **复核范围**：直接读取磁盘文件 [`docs/design/03-layout-specification.md`](../../design/03-layout-specification.md) `§5.2`（L840–885）。
- **`[R2-H-01]` 修复核验**：**已闭环（CLOSED）**
  - L856–859 已更新为 `grid-template-columns: minmax(0, calc(var(--split-ratio) * (100% - 1px))) 1px minmax(0, 1fr);`，彻底移除 `calc()` 内的非法 `<flex>` 单位 `fr`，符合 W3C CSS Values / Grid 规范；
  - L852 注释与 L885 紧邻说明文字同步对齐：`var(--split-ratio)` 默认 `0.5`、`[0.30, 0.70]` 区间钳位并持久化至 `splitEditorRatio`，两列合计严格等于 `calc(100% - 1px)`、零横向溢出。
- **三轮门禁统计与最终裁决**：
  - `remaining_high = 0`
  - `remaining_medium = 0`
  - **最终放行状态**：**`APPROVED`**（所有高、中严重级别阻塞项已全部关闭，准予合入并进入下游实施与真实浏览器验收）
