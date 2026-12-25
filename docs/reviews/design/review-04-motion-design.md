# `DESIGN-04` 独立红蓝对抗评审报告（`04-motion-design.md`）

| 评审属性 | 内容 |
| :--- | :--- |
| **被评审文档** | `docs/design/04-motion-design.md`（`DESIGN-04`：动效与微交互设计规范） |
| **评审角色** | 独立领域主审（Independent Principal Domain Critic — 红蓝对抗证伪） |
| **交叉核验基线** | `PRD-00`–`PRD-05`、`DESIGN.md`、`DESIGN-01`（`01-system-architecture.md`）、`DESIGN-02`（`02-ui-ux-and-interaction.md`）、`DESIGN-03`（`03-layout-specification.md`）、`DESIGN-06`（`06-frontend-technical-spec.md`）及收敛视觉基线原型（`v3-app.css`、`budde-workspace-v3.html`） |
| **开源纯净度审计** | **通过（已核实）**：全文 `L0`–`L2` 开源边界纯净，未检出私有环境、个人域名或特定第三方专有笔记软件耦合词 |
| **评审结论** | **`CHANGES_REQUESTED`（需修订后复审）** |

---

## 1. 总体结论与严重级别统计

### 1.1 严重级别统计

| 严重级别 | 数量 | 判定标准与阻塞说明 |
| :--- | :---: | :--- |
| **高（High — 合入阻塞）** | **`4`** | 存在可复现的层叠遮挡导致右抽屉彻底不可点击、高危弹窗保护击穿与退场竞态、跨设计文档硬性契约正面冲突、以及违反全仓设计令牌门禁的硬编码色值 |
| **中（Medium — 必改收敛）** | **`5`** | 存在主题切换资源泄漏、自动化性能门禁技术性失真（错误使用浏览器接口阈值）、安全区与移动端边界遗漏、跨文档参数与目录路径失配、以及缓动曲线体感自相矛盾 |
| **低（Low — 细节精修）** | **`3`** | 状态图与代码参数偏差、按钮按压选择器覆盖不全、首次出现英文缩写格式微调 |

### 1.2 总体评价与核验分层

`DESIGN-04` 确立了清晰的动效治理方向——三级分诊策略（Motion Triage）明确将高频操作收敛至 `0ms`、识别并指出了原型中面板 `transition: width` 引发正文重排（Layout Reflow）的结构性缺陷、并主动拒绝全局 `0.01ms` 一刀切抹除与无限循环闪烁。上述原则具备较高的工程价值。

然而，在以**蓝方证伪（Blue-Team Falsification）**视角逐行审计其 CSS/TypeScript 落地契约，并与 `DESIGN.md`、`DESIGN-02`、`DESIGN-03`、`DESIGN-06` 及 `PRD-00`–`PRD-05` 交叉对账后，暴露出 **4 项阻塞级缺陷** 与 **5 项中级契约/边界问题**，若直接按当前文档进入前端开发，将导致中屏/移动端右侧检视面板被遮罩拦截无法操作、高危确认弹窗被 `Esc` 击穿、CI 静态与性能门禁同时出现漏检与误报，且相邻设计文档对同一组件的动效与降级策略互相打架。

**核验状态分层声明**：
- **已核实**：本文全部代码行号、CSS 选择器、层级数值、断点区间、令牌名、错误码与跨文档差异，均已直接读取对应源文件原文核对确认；
- **推断**：在浏览器运行时的 `z-index` 点击拦截、动画 Promise 挂起、`transitioncancel` 泄漏与 `LoAF` `50ms` 阈值漏检，基于 W3C CSS/DOM/Performance 标准规范与文档中给出的确切 CSS/TypeScript 代码推演得出；
- **未验证与验证局限**：当前处于设计文档评审阶段，尚无实际前端构建产物可供真实浏览器（Playwright / Chrome DevTools Protocol）实测帧率（Frames Per Second, FPS）与交互延迟（Interaction to Next Paint, INP）。

---

## 2. 蓝方证伪场景（Red/Blue Adversarial Falsification Scenarios）

以下 4 个具体反例均直接基于 `DESIGN-04` 及相邻设计文档给出的现行代码与参数构造，用于证伪规范中的隐蔽失效模式。

### 场景 1：中屏/移动端右抽屉点击黑洞与移动安全区穿模

- **前置条件**：用户在 `1024×768` 中屏或 `390×844` 移动端渐进式网页应用（Progressive Web App, PWA，底部手势安全区 `env(safe-area-inset-bottom) = 34px`）打开当前文档的右侧 `288px`/`300px` 检视面板（如「分享与外发」或「批注审阅」）。
- **触发路径**：点击右侧停靠导轨图标展开 `.right-panel.is-open`，同时激活 `.drawer-backdrop.is-open`，用户随后点击面板内的「复制链接」或「采纳合并」按钮。
- **失效推演**：
  1. **点击彻底失效（阻断级）**：`DESIGN-04` §5.4（L506）将 `.drawer-backdrop` 硬编码为 `z-index: 42`，而 `DESIGN.md` §5（L259）、`DESIGN-03` §7.1（L849）与原型 `v3-app.css`（L703）均将 `.right-panel` 覆层抽屉定义为 `z-index: 40`（`--z-drawer-right: 40`）。遮罩层（`42`）严密覆盖在右抽屉（`40`）正上方，用户对右抽屉内任何控件的点击都会命中遮罩并直接关闭抽屉。
  2. **右抽屉无滑出动效且中屏/平板断层**：`DESIGN-04` §4.2（L193）声明 `.left-panel, .right-panel { display: none; }`，§5.4（L518–L550）仅在 `@media (max-width: 768px)` 下覆写了 `.left-panel`，完全缺失 `.right-panel` 在 `<= 1279px`/`<= 768px` 的 `position: fixed` + `transform: translateX(100%) -> 0` 覆层样式，也完全缺失 `DESIGN-03` §6.1 定义的平板档位（`769px–1023px`）左侧覆层抽屉动效。
  3. **移动端安全区重叠**：§5.4（L524）左抽屉硬编码 `bottom: 52px;`、§5.6（L617）移动端 Toast 硬编码 `bottom: 64px;`，均遗漏 `var(--safe-bottom)`（`34px`），而 `DESIGN-03` §6.2 的底部导航栏总高为 `52px + 34px = 86px`，导致抽屉底边与 Toast 直接压在底部 4-Tab 导航栏之上（重叠 `22px–34px`）。

### 场景 2：高危模态弹窗被 `Esc` 击穿、加载态退场卡顿与快速重开永久隐形

- **前置条件**：在不支持原生顶层（Top Layer）`display` 离散退出过渡的浏览器（如部分 Firefox / Safari 版本）中，用户执行 `PRD-03` 删除阶段操作，打开强制原子迁移 `<dialog class="modal-dialog" closedby="none">`（或未保存表单弹窗），弹窗内先异步请求 `GET .../usage` 并展示 `.skeleton-block` 加载骨架。
- **触发路径**：① 用户在加载中误按 `Esc`；② 或用户关闭后在 `100ms` 退场窗口内再次通过快捷键重新唤起同一弹窗。
- **失效推演**：
  1. **高危防误关保护被击穿**：`DESIGN-04` §5.3（L488）要求统一拦截 `dialog.addEventListener('cancel', (e) => { e.preventDefault(); closeModalDialog(dialog); })`，未检查 `dialog.closedBy === 'none'`（`DESIGN-03` §7.2 与 `DESIGN-06` §1.4 明确规定高危/未保存弹窗禁止 `Esc` 关闭），导致 `Esc` 直接关闭高危确认弹窗。
  2. **无限子动画拖死退场至 `300ms` 超时**：`closeModalDialog()`（L475–L480）调用 `dialog.getAnimations({ subtree: true })` 并等待全部 `a.finished`。弹窗内部的 `.skeleton-block::after` 带有 `infinite` 扫光动画，其 `.finished` 永不兑现，导致每次关闭必然撞上 `300ms` 硬超时，既拉长关闭延迟又违背 `200ms` 上限。
  3. **快速重开竞态致界面假死**：退场期间元素挂载了 `data-closing` 属性；若在 `await` 完成前重新打开弹窗（React `open=true` 重新执行 `showModal()`，且 `DESIGN-06` §1.4 的 `Dialog.tsx` 完全不知道 `data-closing` 的存在），旧异步协程若未按代际令牌（Generation Token）取消，或在重开时未清除 `data-closing`，弹窗会以 `open` 态占据顶层并锁定背景交互，却因 `:not([data-closing])` 不匹配而保持 `opacity: 0` 完全不可见。

### 场景 3：CSS 逻辑属性绕过 CI 重排门禁 + 主题切换导致 `will-change` 显存泄漏

- **前置条件**：桌面端 `1440×900` 打开含 `200` 块（含 Mermaid 与代码块）的长文档；前端工程师按 `DESIGN-03` §2.4 实现左右面板，并接入 `DESIGN-04` §7.2 CI 静态门禁。
- **触发路径**：① 提交 `DESIGN-03` §2.4 的 `.left-panel { transition: inline-size 160ms ... }`；② 用户在拖拽看板卡片或抽屉过渡期间点击左导轨切换深/浅主题。
- **失效推演**：
  1. **CI 门禁漏检导致生产重排抖动**：`DESIGN-04` §7.2 `GATE-MOT-03`（L767）仅检查物理属性（`width`/`height`/`top`/`left`/`margin`/`padding`），遗漏 CSS 逻辑属性（`inline-size`/`block-size`/`inset-*`/`margin-inline`/`padding-inline`）。`DESIGN-03` §2.4 的 `transition: inline-size 160ms` 顺利通过 CI，但在 `120Hz` 屏幕上每次按 `⌘\` 切换目录树都会触发 `19` 次全文档布局重排，彻底击穿 `DESIGN-04` §4.2 声称已根治的正文抖动问题。
  2. **`transitioncancel` 致 `will-change` 永久泄漏与单帧竞态**：切换主题时，`:root[data-theme-switching] * { transition-duration: 0ms !important; }`（L117–L121）会强制中断正在执行的过渡，触发浏览器派发 `transitioncancel` 而非 `transitionend`。`DESIGN-04` §4.3（L236）仅在 `transitionend` / `pointerup` 时清理 `[data-animating="true"]`，导致 `will-change: transform, opacity` 长期滞留在 DOM 节点上占用 GPU 纹理内存；同时注释仅写“1 帧后移除属性”，若未在写入属性后强制触发样式计算（Reflow / `getComputedStyle`）或采用双 `requestAnimationFrame`，浏览器常将添加与移除合并于同一渲染帧，导致主题切换抑制失效。

### 场景 4：`LoAF` 性能门禁虚假绿灯与 `prefers-reduced-motion: reduce` 跨规范分裂

- **前置条件**：自动化验收流水线按 `DESIGN-04` §7.1 与 §7.3 运行；同时前端按 `DESIGN-06` §5.3.3 与 `DESIGN-04` §5.7 实现减弱动态效果和深链接高亮。
- **触发路径**：① 通过深链接 `?diff=8#conclusion` 跳转长文档，触发 `[data-highlight-pulse="diff"]` 连续 `1200ms` 动画化 `background-color`；② 在 `prefers-reduced-motion: reduce` 下操作下拉菜单、移动端抽屉、Toast 与深链接跳转。
- **失效推演**：
  1. **性能门禁永远检不出 `17ms–49ms` 掉帧**：§5.7（L631–L649）在目标块上使用 `@keyframes` 连续 `1200ms` 插值 `background-color`（非合成属性，每帧触发主线程 Paint）。在 `4x CPU Slowdown` 下若产生 `25ms–45ms` 卡顿帧，§7.1（L753）依赖 `PerformanceObserver({ type: 'long-animation-frame' })` 断言“`> 16.6ms` 主线程帧数 `= 0`”——但 W3C Long Animation Frames（LoAF）规范的触发阈值硬性固定为 **`50ms`**，永远不会上报 `16.6ms–50ms` 区间的掉帧，导致验收门禁输出**虚假绿灯**。
  2. **无障碍减弱动态契约彻底分裂**：`DESIGN-06` §5.3.3（L891）要求在 `semantic.css` 全局将过渡压至 `0.01ms`，与 `DESIGN-04` §6.1（L669）的“明令禁止”直接冲突；而即便只看 `DESIGN-04` 自身，§6.2 表格承诺在 `reduce` 模式下将浮层、抽屉、Toast 与深链接收敛至 `--dur-reduced-fade (100ms)`，但 §5.2、§5.4、§5.6、§5.7 的 CSS 实现**无一处**写入 `reduce` 时长覆盖（仍执行 `160ms`/`180ms`/`1200ms`），且完全未约束 `DESIGN-03` §6.3（L818）的 `scrollIntoView({ behavior: 'smooth' })` 在 `reduce` 模式下降级为 `instant`。

---

## 3. 问题清单（按严重级别分级）

### 高严重级别（High — 合入阻塞条件）

#### [H-01] 抽屉遮罩 `z-index` 压过右侧覆层抽屉，且缺失右抽屉/平板覆层样式与移动安全区适配
- **定位**：`04-motion-design.md` §2.2（L52）、§4.2（L186–L225）、§5.4（L491–L550）、§5.6（L616–L620）
- **触发条件与后果**：
  1. `.drawer-backdrop` 写死 `z-index: 42`（L506），高于 `DESIGN.md` §5（L259）与 `DESIGN-03` §7.1（L849）定义的 `.right-panel` 覆层层级（`--z-drawer-right: 40`），在中屏与移动端导致右抽屉被遮罩拦截，所有按钮无法点击；
  2. §4.2 将 `.right-panel` 默认设为 `display: none`，§5.4 仅提供了 `<= 768px` 下 `.left-panel` 的覆层 CSS，未提供 `.right-panel` 在中屏/移动端的 `transform: translateX(100%) -> 0` 与 `visibility` 过渡规则，亦缺失 `DESIGN-03` §6.1 平板档位（`769px–1023px`）左面板覆层动效；且桌面/中屏断点仍沿用原型 `1180px`，与 `DESIGN-03` §6.1 的四档闭合断点（`>=1280px` / `1024–1279px` / `769–1023px` / `<=768px`）在 `1181–1279px` 与 `769–1023px` 两个区间直接冲突；
  3. 移动端 `.left-panel` 写死 `bottom: 52px; width: 272px;`、`.pro-toast` 写死 `bottom: 64px;`，均未叠加 `var(--safe-bottom)`，在刘海屏/全面屏设备上遮挡 `52px + env(safe-area-inset-bottom)` 底部导航栏，且当 `left-panel` 同时带有 `.is-open` 时，移动端会叠加触发 §4.2 内层 `budde-panel-reveal-left` 造成双重动画。
- **最小根因修复**：
  1. 全文 `z-index` 改引用 `DESIGN-03` §7.1 语义令牌（`.drawer-backdrop` 使用 `var(--z-backdrop)` 即 `35`，严禁硬编码 `42`）；
  2. 断点矩阵与媒体查询严格对齐 `DESIGN-03` §6.1 四档闭合区间（`>=1280px`、`1024–1279px`、`769–1023px`、`<=768px`），补齐 `.right-panel`（`<=1279px`）与平板 `.left-panel`（`<=1023px`）的对称覆层滑出/滑入 CSS，并将 §4.2 内层 `budde-panel-reveal-*` 限定在 `@media (min-width: 1280px)`（左面板 `min-width: 1024px`）停靠态内，避免与移动端抽屉叠加；
  3. 移动端抽屉与 Toast 统一使用 `bottom: calc(var(--mobile-bottomnav-h) + var(--safe-bottom))`、`bottom: calc(64px + var(--safe-bottom))` 及 `width: min(272px, 82dvw)` / `min(300px, 86dvw)`，并补充 `body.is-vkb-open` 软键盘展开时 Toast 的安全底距规则。

#### [H-02] 原生 `<dialog>` 退场控制脚本存在 `closedby="none"` 击穿、无限子动画挂起与重开竞态，且与 `DESIGN-06` 封装脱节
- **定位**：`04-motion-design.md` §5.3（L451–L489）
- **触发条件与后果**：
  1. L488 无条件监听 `cancel` 并调用 `closeModalDialog(dialog)`，破坏 `DESIGN-03` §7.2 与 `DESIGN-06` §1.4 中高危确认/未保存表单弹窗 `closedby="none"` 的防误关安全约束；
  2. L475 `dialog.getAnimations({ subtree: true })` 会把弹窗内部的 `.skeleton-block::after`（`infinite` 动画）纳入 `Promise.allSettled`，导致加载态弹窗关闭时必然卡死直至触发 `300ms` 超时；
  3. 缺失关闭/重开代际序号（Generation Guard）与打开时清除 `data-closing` 契约，快速“关→开”操作会使弹窗停留在 `data-closing` 隐形态或被前序协程误调用 `dialog.close()`；
  4. 与 `DESIGN-06` §1.4 `Dialog.tsx`（同步调用 `el.close()`，无 `data-closing` 与特性探针）完全脱节。
- **最小根因修复**：
  1. `cancel` 监听必须按 `closedBy` 策略分流：仅当 `closedBy !== 'none'` 时才在降级分支调用 `closeModalDialog(dialog)`；`closedBy === 'none'` 时仅 `e.preventDefault()` 绝不关闭；
  2. 过滤退场动画集合：仅等待**目标为 `dialog` 自身或 `::backdrop` 且 `effect.getComputedTiming().iterations !== Infinity` 的有限退场动画**，绝不等待任意后代无限动画；
  3. 在 `openModalDialog(dialog)` 中递增关闭令牌并立即 `dialog.removeAttribute('data-closing')`，在 `closeModalDialog` `await` 返回后校验令牌未变且仍存在 `data-closing` 方执行 `dialog.close()`；
  4. 明确标注 `DESIGN-06` §1.4 `web/src/shared/ui/Dialog.tsx` 为唯一对接落点，将上述降级退场与 Safari `closedby` 降级合入同一 `Dialog` 组件契约。

#### [H-03] 与 `DESIGN-03` / `DESIGN-06` 存在正面契约冲突，且自身 `prefers-reduced-motion: reduce` CSS 未兑现文档承诺
- **定位**：`04-motion-design.md` §4.2（L175–L225）、§5.2（L322–L363）、§5.4（L503–L550）、§5.6（L594–L618）、§5.7（L631–L651）、§6.1–§6.2（L667–L695）、§7.2（L767）
- **触发条件与后果**：
  1. **面板重排冲突与门禁绕过**：`DESIGN-03` §2.4（L199、L214）仍在 `.left-panel` / `.right-panel` 声明 `transition: inline-size 160ms`，与 `DESIGN-04` §4.2 零连续重排方案直接矛盾，且 `GATE-MOT-03` 未覆盖 `inline-size` / `block-size` / `inset-*` 等 CSS 逻辑属性导致门禁漏检；
  2. **减弱动态策略正面冲突**：`DESIGN-06` §5.3.3（L891）要求在 `semantic.css` 全局将过渡压至 `0.01ms`，与 `DESIGN-04` §6.1（L669）明令禁止该做法直接冲突；
  3. **内部自相矛盾**：`DESIGN-04` §6.2 矩阵承诺在 `reduce` 模式下浮层、抽屉与遮罩、Toast 统一使用 `--dur-reduced-fade (100ms)`、深链接高亮保持静态底色并在 `1200ms` 后以 `100ms` 淡出，但 §5.2、§5.4、§5.6、§5.7 的 CSS 均缺少 `@media (prefers-reduced-motion: reduce)` 分支，实际仍运行 `160ms`/`180ms`/`1200ms`。
- **最小根因修复**：
  1. 在 `GATE-MOT-03` 黑名单中补全全部 CSS 逻辑布局属性（`inline-size`、`block-size`、`min-inline-size`、`max-inline-size`、`min-block-size`、`max-block-size`、`inset`、`inset-inline*`、`inset-block*`、`margin-inline*`、`margin-block*`、`padding-inline*`、`padding-block*`），并同步要求修订 `DESIGN-03` §2.4 移除 `transition: inline-size`；
  2. 在 `DESIGN-04` §3.4 `motion.css` 顶层通过令牌级覆盖实现全局一致的减弱动态时长收敛（无需在每个组件重复写零散媒体查询）：
     ```css
     @media (prefers-reduced-motion: reduce) {
       :root {
         --dur-press: var(--dur-instant);
         --dur-micro: var(--dur-reduced-fade);
         --dur-popover: var(--dur-reduced-fade);
         --dur-panel: var(--dur-reduced-fade);
         --dur-modal: var(--dur-reduced-fade);
       }
     }
     ```
     同时为 §5.7 `[data-highlight-pulse]` 补齐 `reduce` 下的静态驻留 + `100ms` 淡出规则，并同步推动更新 `DESIGN-06` §5.3.3 废弃全局 `0.01ms` 规则，确立 `DESIGN-04` 为动效与减弱动态唯一权威源。

#### [H-04] 多处规范 CSS 硬编码裸 `rgba(...)` 色值，违反 `DESIGN.md` 令牌禁令且破坏暗色模式遮罩对比度
- **定位**：`04-motion-design.md` §5.3（L384、L405、L427）、§5.4（L507）、§5.8（L649）
- **触发条件与后果**：
  - §5.3 与 §5.4 直接手写 `rgba(15, 23, 42, 0.32)` / `0.34` / `0.28`，§5.8 直接手写 `light-dark(rgba(255, 255, 255, 0.55), rgba(255, 255, 255, 0.06))`；
  - 违反 `DESIGN.md` §2 与 §7 第 8 条（组件样式严禁裸 `#hex`/`rgba()`），会被 `DESIGN-06` §5.4 的 `lint-design-tokens.mjs` CI 门禁直接阻断；
  - `DESIGN.md` §2.1（L127）已定义 `--backdrop-modal: light-dark(rgba(15, 23, 42, 0.32), rgba(0, 0, 0, 0.56))`，硬编码浅色系 `rgba(15, 23, 42, 0.34)` 在暗色背景 `#15171a` 上几乎失去模态层级分离感。
- **最小根因修复**：
  - 将 §5.3 `::backdrop` 透明态/显示态替换为 `transparent` 与 `var(--backdrop-modal)`（注意：若需对 `light-dark()` 结果做透明到半透明过渡，需使用 `background-color: var(--backdrop-modal)` 配合 `opacity: 0 -> 1` 过渡，既避开跨主题 `rgba()` 硬编码又实现纯 GPU 合成！）；
  - 在 `DESIGN.md` 语义令牌中注册 `--backdrop-drawer` 与 `--skeleton-shimmer`，`DESIGN-04` 组件样式仅引用语义变量。

---

### 中严重级别（Medium — 边界遗漏、交互不统一或验收失真）

#### [M-01] 主题切换 `[data-theme-switching]` 存在单帧竞态与 `transitioncancel` 引发 `will-change` 泄漏
- **定位**：`04-motion-design.md` §3.4（L116–L121）、§4.3（L234–L236）
- **触发条件与后果**：
  1. 仅凭单次 `requestAnimationFrame` 移除 `data-theme-switching` 易被浏览器合并到同一布局/绘制帧中导致抑制失效；
  2. 主题切换强制 `transition-duration: 0ms !important` 会中断正在进行的过渡并派发 `transitioncancel` 而非 `transitionend`，若按 §4.3 仅监听 `transitionend` 回收 `[data-animating="true"]`，会永久残留 `will-change: transform, opacity`。
- **最小根因修复**：
  1. 明确给出主题切换原子帧守卫标准 TS 实现：设置 `data-theme-switching` → 切换 `data-scheme` / `meta[name="color-scheme"]` → `void document.documentElement.offsetHeight`（强制同步样式提交）→ `requestAnimationFrame(() => document.documentElement.removeAttribute('data-theme-switching'))`；
  2. §4.3 `[data-animating="true"]` 清理必须同时绑定 `transitionend`、`transitioncancel`、`pointerup`、`pointercancel` 及安全超时兜底（如 `dur + 100ms`）。

#### [M-02] §7.1 性能门禁存在技术性误判，且 `.skeleton-block` 使用 `contain: strict` 存在零尺寸坍缩隐患
- **定位**：`04-motion-design.md` §5.8（L641）、§7.1（L753、L755）
- **触发条件与后果**：
  1. §7.1（L753）使用 `PerformanceObserver({ type: 'long-animation-frame' })` 检测 `> 16.6ms` 主线程帧数 `= 0`，但 W3C LoAF 接口仅上报 **`> 50ms`** 帧，导致 `17ms–49ms` 卡顿全部漏检；
  2. §7.1（L755）对“骨架屏替换为真实文档”强制要求 `CLS = 0.00`，但大于 `500ms` 的异步加载在以可变高 Markdown 段落替换通用骨架块时必然存在微小几何差，与 `DESIGN-06` §5.2.1 的 `CLS <= 0.05` 冲突且极易造成 CI 脆弱误报；
  3. §5.8（L641）`.skeleton-block { contain: strict; }` 包含 `size` 遏制，任何未同时显式指定宽高（如依赖弹性布局或内容撑高）的骨架块都会坍缩为 `0×0`。
- **最小根因修复**：
  1. 拆分 §7.1 帧预算指标：用 CDP `Tracing` / `requestAnimationFrame` 帧间隔统计 `> 16.6ms` 掉帧预算，用 `long-animation-frame` 专项断言 `> 50ms` 长动画帧 `= 0`；
  2. 将 `CLS` 验收分层：固定 Chrome、树行（`30px`）、Toast 与生命周期内联胶囊严格要求 **`CLS = 0.00`**；异步长文档骨架替换对齐 `DESIGN-06` 要求 **`CLS <= 0.05`**；
  3. 将 `.skeleton-block` 的 `contain: strict` 改为 `contain: layout style paint`。

#### [M-03] 缺失四类高频交互的动效与无障碍边界规范（平滑滚动、产物全屏/冲突横幅、Toast 队列仲裁、看板拖拽防吸附）
- **定位**：`04-motion-design.md` §5.3、§5.5（L552–L565）、§5.6（L584–L589）、§5.7（L622–L628）、§6.2
- **触发条件与后果**：
  1. **平滑滚动缺失 `reduce` 降级**：深链接 `#heading-slug` 跳转、`Alt+]`/`Alt+[` Diff 变更块跳转以及 `DESIGN-03` §6.3（L818）软键盘 `scrollIntoView({ behavior: 'smooth' })` 在 `prefers-reduced-motion: reduce` 下仍会执行平滑滚动，易引发前庭敏感用户不适；
  2. **遗漏核心组件动效**：未覆盖 `PRD-02` / `DESIGN-06` §4.2 的 HTML 产物全屏浮层（`ArtifactFullscreenOverlay`）及悬浮退出条显隐、未覆盖 `DESIGN-03` §2.4 面板调宽手柄（`.pane-resizer` 现行 `120ms ease` 硬编码）、未覆盖 `PRD-02` `409 ConflictBanner` 与 `EditWithFallback` 非模态提示条的无抖动进入方式；
  3. **单槽 Toast 优先级空洞**：§5.6 仅定义旧通知为普通信息时可被替换，未定义当常驻不自动消失的 `role="alert"`（错误/`409` 冲突）Toast 处于显示态时，新到达的普通 `role="status"` Toast 应如何处理（若直接覆盖将丢失错误告警）；同时需明确文档 `409` 冲突由 `38px` 栏下 `ConflictBanner` 承载，仅看板等列表态 `409` 走 Toast；
  4. **多列看板拖拽与 `scroll-snap` 冲突**：`DESIGN-03` §5.6 为超过 `4` 列的看板泳道开启 `scroll-snap-type: x proximity`，拖拽卡片跨列触发边缘自动滚动时若未临时关闭 `scroll-snap-type`，会出现吸附回弹抖动。
- **最小根因修复**：
  1. 增补统一滚动辅助契约：`getScrollBehavior()` 在 `prefers-reduced-motion: reduce` 下恒返回 `'instant'`，标准态返回 `'smooth'`，并在 CSS 根样式禁用无条件 `scroll-behavior: smooth`；
  2. 补齐 `ArtifactFullscreenOverlay`（归入 `T2` `200ms` 或 `0ms` 明确定级）、`.pane-resizer`（统一改用 `var(--dur-micro) var(--ease-out)`，拖拽态 `0ms`）、以及非模态横幅（采用 `0ms` 单帧布局落位 + 内层 `opacity` 淡入）的编排条目；
  3. 在 §5.6 补充明确仲裁规则：活跃 `role="alert"` Toast 不可被低优先级 `role="status"` 覆盖（新信息入短队列或降级写入状态栏提示，仅用户关闭或同类更高优先级告警可替换）；
  4. 在 §5.5 补充：看板拖拽激活期间在泳道容器挂 `[data-dragging="true"] { scroll-snap-type: none; }`。

#### [M-04] 跨文档工程契约多处失配（骨架阈值、目录路径、变量名、Radix 原语与 `1200ms` 重绘）
- **定位**：`04-motion-design.md` §3.4（L115、L124）、§4.2（L203、L209）、§5.2（L322–L363）、§5.7（L631–L649）、§5.8（L656）
- **触发条件与后果**：
  1. 骨架屏防闪阈值：`DESIGN-04` 规定 **`150ms`**，而 `DESIGN-02` §9.3.2（L454）规定 **`200ms`**；
  2. 代码路径与变量名：`DESIGN-04` 使用 `packages/ui/src/tokens/motion.ts`、`--left-panel-width` 及硬编码 `.right-panel.is-open { width: 288px }`，而 `DESIGN-06` §1.2 目录为 `web/src/shared/tokens/`、`DESIGN-03` §2.4 使用 `--left-panel-w` 与可调 `--right-panel-w`（`260px–420px`）；
  3. 浮层原语机制：`DESIGN-04` §5.2 仅面向原生 `:popover-open` + `transition-behavior: allow-discrete` 编写，而 `DESIGN-06` §1.1–§1.2 选型 Radix UI `DropdownMenu`（采用 `data-state="open" | "closed"` 驱动进出场动画，非原生 `[popover]`）；
  4. §5.7 `[data-highlight-pulse]` 直接对目标块做 `1200ms` `background-color` 关键帧动画，在长代码块/大段落上每帧触发主线程 Paint，违背 §1 公理 3「合成器优先」。
- **最小根因修复**：
  1. 与 `DESIGN-02` 对齐统一骨架屏防闪阈值（建议全仓收敛为 `150ms` 并修订 `DESIGN-02` §9.3.2）；
  2. 将令牌路径统一为 `web/src/shared/tokens/motion.css` 与 `web/src/shared/tokens/motion.ts`，面板宽度变量统一复用 `DESIGN-03` 的 `--left-panel-w` 与 `--right-panel-w`（含 `clamp(...)`）；
  3. §5.2 同时给出 Radix `data-state="open" | "closed"` 与原生 `:popover-open` 两套等效选择器映射，确保与 `DESIGN-06` 实现直接闭环；
  4. §5.7 改用绝对定位伪元素 `::before` 承载静态高亮底色，仅对 `opacity: 1 -> 0` 执行 `1200ms` 纯 GPU 合成淡出。

#### [M-05] `--ease-in-out` 选用过陡四次贝塞尔曲线自违响应速度原则，且 §5.4 示例代码自违 `GATE-MOT-04`
- **定位**：`04-motion-design.md` §3.2（L78）、§3.3（L84）、§3.4（L111）、§5.4（L530–L544）、§7.2（L768）
- **触发条件与后果**：
  1. `--ease-in-out: cubic-bezier(0.77, 0, 0.175, 1)`（Quartic 曲线）在前 `25%` 时长（`180ms` FLIP 的前 `45ms`）内仅产生约 `5.3%` 位移，存在明显起步滞后感，直接违背 §3.3 “前 `50ms–80ms` 内几乎无可见位移会导致明显迟钝感”的设计论断；
  2. §5.4 示例代码手写 `visibility 0ms linear var(--dur-panel)`，硬编码了 `0ms` 与 `linear`，直接触发本规范 §7.2 `GATE-MOT-04` 拦截。
- **最小根因修复**：
  1. 将 `--ease-in-out` 调整为更干脆的屏幕内位移动效曲线（如 `cubic-bezier(0.4, 0, 0.2, 1)`，前 `25%` 推进约 `22%` 位移且末端平滑收敛）；
  2. 将 §5.4 代码中的 `0ms linear` 替换为 `var(--dur-instant) var(--ease-linear)`，确保规范自身全部示例代码 100% 通过 `GATE-MOT-01`–`06`。

---

### 低严重级别（Low — 文案与局部一致性精修）

#### [L-01] §5.6 Toast 退场位移图文参数不一致
- **定位**：`04-motion-design.md` §5.6（L582 vs L602）
- **触发条件与后果**：状态机图标注退场为 `translateY 0->4px`，而 CSS 代码退回初始态 `translate(-50%, 6px)`（实际为 `0->6px`）。
- **最小根因修复**：统一状态图与 CSS 位移量为 `6px`（或引入退出态独立位移 `4px` 并保持图文一致）。

#### [L-02] §5.1 按钮按压选择器遗漏高频按钮变体
- **定位**：`04-motion-design.md` §5.1（L255–L274）
- **触发条件与后果**：仅列出 `.btn-primary`、`.btn-outline`、`.btn-subtle-sm`、`.dock-btn`，遗漏 `DESIGN.md` §6.2 与 `v3-app.css` 中的 `.btn-danger-outline`、`.btn-primary-xs`、`.btn-subtle-xs`、`.icon-btn`、`.mini-icon-btn`，导致同区域相邻按钮按压手感不统一。
- **最小根因修复**：改为基于统一交互原语属性/类名（如 `[data-pressable]` 或补全全部按钮变体类），与 `DESIGN-06` `shared/ui/Button.tsx` 绑定。

#### [L-03] 术语首次出现全称顺序与 `GATE-MOT-05` 探针豁免说明待完善
- **定位**：`04-motion-design.md` §3.1（L70）、§3.4（L124）、§5.3（L460）、§7.1（L741、L750）、§7.2（L769）
- **触发条件与后果**：`FLIP` 在 §3.1 首次出现而全称延后至 §5.5；`WAAPI` 与 `INP` 首次出现未标注规范中文全称；§5.3 特性探针 `canTransitionDisplay()` 内联字符串 `transition: display 1s allow-discrete` 若被静态正则扫描会误触 `GATE-MOT-05`。
- **最小根因修复**：按“中文（English）”规范在首现处补全 `Web 动画接口（Web Animations API, WAAPI）`、`下次绘制交互延迟（Interaction to Next Paint, INP）` 与 `先测后反演播放（First, Last, Invert, Play, FLIP）`；在 `GATE-MOT-05` 明确限定仅扫描 CSS/Stylelint 样式源，豁免运行时特性探测工具函数。

---

## 4. 跨文档契约对齐核查表

| 核查维度 | `04-motion-design.md` 现行定义 | 关联权威文档定义 | 对齐状态 | 处置要求 |
| :--- | :--- | :--- | :---: | :--- |
| **桌面/中屏/平板/移动四档断点** | `>1180px` / `<=1180px` / `<=768px`（3 档，无平板左抽屉） | `DESIGN-03` §6.1：`>=1280px` / `1024–1279px` / `769–1023px` / `<=768px`（4 档闭合） | **冲突（高）** | 按 `DESIGN-03` 四档统一重构 §2.2/§4.2/§5.4 |
| **覆层抽屉与遮罩 `z-index`** | `.drawer-backdrop` 硬编码 `42`（高于右抽屉 `40`） | `DESIGN.md` §5 & `DESIGN-03` §7.1：`--z-backdrop: 35` < `--z-drawer-right: 40` < `--z-drawer-left: 45` | **冲突（高）** | 改为 `var(--z-backdrop)`，彻底消除右抽屉点击遮挡 |
| **桌面左右面板宽度过渡** | 强制 `0ms` 单帧落位 + 内层合成显影，严禁 `transition: width` | `DESIGN-03` §2.4 仍声明 `transition: inline-size 160ms`；`GATE-MOT-03` 未禁逻辑属性 | **冲突（高）** | `GATE-MOT-03` 补逻辑属性，并同步修订 `DESIGN-03` 移除 `inline-size` 过渡 |
| **移动端安全区（`safe-area-inset-bottom`）** | `.left-panel` `bottom: 52px`；`.pro-toast` `bottom: 64px` | `DESIGN-03` §6.2 & §7.1：均叠加 `var(--safe-bottom)` | **冲突（高）** | 补齐 `calc(... + var(--safe-bottom))` 与软键盘适配 |
| **原生 `<dialog>` 退场与 `closedby="none"`** | `cancel` 无条件关闭；`data-closing` 异步等待 `{ subtree: true }` | `DESIGN-03` §7.2 高危弹窗 `closedby="none"`；`DESIGN-06` §1.4 `Dialog.tsx` 同步 `el.close()` | **冲突（高）** | 按 `closedBy` 分流、过滤无限子动画、统一对接 `Dialog.tsx` |
| **`prefers-reduced-motion: reduce` 策略** | 明令禁止全局 `0.01ms`，保留 `100ms` 淡入（但自身 4 处 CSS 未落实） | `DESIGN-06` §5.3.3 要求全局 `0.01ms` 压缩；`DESIGN-03` §6.3 无条件 `behavior: 'smooth'` | **冲突（高）** | `motion.css` 顶层令牌统一覆写 `reduce` 时长，补滚动降级，推动收敛 `DESIGN-06` |
| **语义颜色令牌纯净度** | §5.3/§5.4/§5.8 多处硬编码 `rgba(...)` | `DESIGN.md` §2/§7.8 & `DESIGN-06` §5.4 严禁裸 `rgba()`，已定义 `--backdrop-modal` | **冲突（高）** | 全部替换为 `DESIGN.md` 语义令牌 |
| **骨架屏防闪烁延迟阈值** | `150ms`（`SKELETON_SHOW_DELAY_MS`） | `DESIGN-02` §9.3.2：`200ms` | **冲突（中）** | 全仓统一为单一阈值（建议 `150ms` 并同步更新 `DESIGN-02`） |
| **面板可调宽度与变量名** | `--left-panel-width`；右面板写死 `288px` | `DESIGN-03` §2.4：`--left-panel-w (200–360px)`、`--right-panel-w (260–420px)` | **失配（中）** | 复用 `DESIGN-03` 变量名与 `clamp(...)` |
| **前端代码路径与下拉原语** | `packages/ui/src/tokens/motion.ts`；`.popover-surface:popover-open` | `DESIGN-06` §1.1–§1.2：`web/src/shared/tokens/`；Radix `DropdownMenu`（`data-state`） | **失配（中）** | 路径对齐 `web/src/shared/tokens/`，补齐 Radix `data-state` 映射 |
| **高频 `T0` 零延迟与非阻塞异步原则** | `⌘K`/标签/树/三视图切换/焦点环 `0ms`；禁止无限闪烁与红点呼吸 | `PRD-01`–`PRD-04`、`DESIGN.md`、`DESIGN-02` 全面一致 | **已对齐** | 保持 |
| **业务场景映射（树 `25/50/25%` 拖放、看板 `409`、深链接锚点）** | 与 `PRD-01` §3.4、`PRD-03` §3.2 & §5.4、`PRD-04` §3.2 & §4.5 吻合 | 注：`PRD-00` §4.6 统一主码为 `ERR_REVISION_CONFLICT`，`PRD-03` 与 `DESIGN-06` 细分为 `ERR_LIFECYCLE_VERSION_CONFLICT`（经前端单点归一化） | **基本对齐** | 保持，并在 §5.5 注明错误码归一化兼容 `ERR_REVISION_CONFLICT` |
| **开源纯净度（`L0`–`L2` Shift Left）** | 零私有服务器、个人域名、专有笔记软件与外部私有平台引用 | 严格符合 `PRD-00` §1.2 与仓库开源边界红线 | **已对齐** | 保持 |

---

## 5. 必改放行清单（Must-Fix Checklist Before Approval）

在重新提交复审前，必须完成以下全部修改项：

1. **修复覆层层级、断点与移动安全区（`H-01`）**：将 `.drawer-backdrop` 层级改为 `var(--z-backdrop)`（低于 `--z-drawer-right`），按 `DESIGN-03` §6.1 四档断点补齐 `.right-panel` 与平板 `.left-panel` 覆层滑出 CSS，移动端抽屉与 Toast 补齐 `var(--safe-bottom)`，并将桌面面板内层入场动画隔离在停靠断点内。
2. **重写原生 `<dialog>` 退场控制契约（`H-02`）**：修复 `cancel` 监听尊重 `closedby="none"`，过滤退场 `getAnimations()` 排除无限后代动画，增加开/关代际守卫避免重开隐形竞态，并与 `DESIGN-06` `Dialog.tsx` 保持单一实现口径。
3. **消除跨文档重排与减弱动态冲突（`H-03`）**：将 CSS 逻辑布局属性纳入 `GATE-MOT-03`；在 `motion.css` 通过 `:root` 媒体查询将 `reduce` 模式下交互时长统一收敛至 `--dur-reduced-fade`，补全 §5.7 减弱动态分支；同步标注需要联动修订 `DESIGN-03` §2.4（移除 `transition: inline-size`）与 `DESIGN-06` §5.3.3（移除 `0.01ms` 全局覆盖）。
4. **清除全部硬编码 `rgba(...)`（`H-04`）**：替换为 `--backdrop-modal`（配合 `opacity` 过渡）、`--backdrop-drawer` 与 `--skeleton-shimmer` 语义令牌。
5. **修复运行时竞态、门禁失真与跨文档漂移（`M-01`–`M-05`）**：修正主题切换双帧/强制同步样式提交与 `transitioncancel` 清理；修正 §7.1 `LoAF`（`> 50ms`）与 `rAF`/Tracing（`> 16.6ms`）分层采集及 `CLS` 分层阈值；将 `.skeleton-block` 改为 `contain: layout style paint`；补齐平滑滚动 `reduce` 降级、产物全屏/横幅/调宽手柄编排、单槽 Toast `alert` 优先级仲裁、看板拖拽禁用 `scroll-snap-type`；统一骨架延迟阈值、令牌路径、面板宽度变量、Radix `data-state` 选择器、伪元素 GPU 合成 Diff 淡出、以及 `--ease-in-out` 曲线与 §5.4 令牌化时长。

---

## 二轮独立复核与放行结论（Round 2 Re-Verification）

| 复核属性 | 内容 |
| :--- | :--- |
| **复核对象** | 修订后 [`docs/design/04-motion-design.md`](../../design/04-motion-design.md)（共 `1200` 行，直接自磁盘全量重读） |
| **自动化辅助核验** | 全文 CSS 代码块扫描（校验 `rgb/rgba`、`#hex`、正整数裸 `z-index`、过渡/动画手写 `ms/s`）：**`0` 违规**；开源纯净度（`L0`–`L2`）禁用词扫描：**`0` 违规** |
| **遗留高/中/低问题** | 高 **`0`** · 中 **`0`** · 低 **`0`** |
| **最终放行状态** | **`APPROVED`（通过，准予进入开发与跨文档基线同步）** |

### 逐项闭环核验明细（Per-Item Disposition）

| 原问题编号 | 严重级别 | 复核定位（修订版行号） | 核验结论 | 实测核验依据（直接来自磁盘文件） |
| :--- | :---: | :--- | :---: | :--- |
| **`H-01`** | 高 | §1（L9）、§2.2（L56）、§4.2（L271–L326）、§5.4（L671–L835）、§5.6（L881–L942） | **已闭环（CLOSED）** | `.drawer-backdrop` 已改用 `var(--z-backdrop)`（`35` < `--z-drawer-right: 40` < `--z-drawer-left: 45`）；严格对齐 `DESIGN-03` 四档闭合断点并补全 `<=1279px` 右抽屉、`<=1023px` 平板左抽屉与 `<=768px` 移动端双抽屉；停靠内层显现动画已隔离至 `min-width: 1024px`（左）与 `min-width: 1280px`（右）；移动端抽屉与 Toast 均叠加 `var(--safe-bottom)` 并覆盖 `body.is-vkb-open` 软键盘态。 |
| **`H-02`** | 高 | §5.3（L517–L669） | **已闭环（CLOSED）** | 明确区分高频命令面板、常规表单模态框与 `closedby="none"` 高危保护弹窗；`handleDialogCancelEvent()` 在 `closedBy === 'none'` 时仅 `preventDefault()` 绝不关闭；`closeModalDialog()` 改用 `dialog.getAnimations({ subtree: false })` 并过滤 `iterations !== Infinity` 彻底规避内部 `.skeleton-block::after` 无限动画挂起；引入 `WeakMap` 代际令牌与配对 `openModalDialog()` 消除快速“关→开”隐形竞态，并明确对接 `web/src/shared/ui/Dialog.tsx`。 |
| **`H-03`** | 高 | §1（L21–L25）、§3.4（L130–L138）、§4.1（L252）、§5.7（L985–L999）、§6.1（L1092–L1101）、§7.2（L1142） | **已闭环（CLOSED）** | `GATE-MOT-03` 与 §4.1 禁令表补齐全部 CSS 逻辑布局属性（`inline-size`、`block-size`、`inset-*`、`margin/padding-inline/block*` 等）；`motion.css` 顶层 `@media (prefers-reduced-motion: reduce)` 将交互时长令牌统一收敛至 `0ms` / `100ms`，同时 §5.7 补齐 `1200ms` 静态驻留 + `100ms` 淡出；§1 显式确立本规范为动效与减弱动态唯一权威源并标明联动修订 `DESIGN-03`、`DESIGN-06`、`DESIGN-02` 的同步约束。 |
| **`H-04`** | 高 | §3.3（L95–L99）、§5.3（L534、L553）、§5.4（L676）、§5.8（L1024）、§5.9（L1063）、§7.2（L1146） | **已闭环（CLOSED）** | 全文组件 CSS 代码块经自动扫描确认 `0` 处裸 `rgba()` / `#hex`；`<dialog>::backdrop` 全面采用 `var(--backdrop-modal)` + 纯 GPU `opacity` 过渡；注册 `--backdrop-drawer` 与 `--skeleton-shimmer` 语义令牌并新增 `GATE-MOT-07` 联动令牌门禁。 |
| **`M-01`** | 中 | §3.4（L186–L198）、§4.3（L344–L363） | **已闭环（CLOSED）** | 补齐 `applyThemeSchemeAtomically()`（同步 `void root.offsetHeight` 强制提交样式 + `rAF` 卸载守卫）与 `markAnimatingWithGuard()`（同时绑定 `transitionend`、`transitioncancel`、`pointerup`、`pointercancel` 与超时兜底），无 `will-change` 泄漏风险。 |
| **`M-02`** | 中 | §5.8（L1014）、§7.1（L1124–L1127） | **已闭环（CLOSED）** | `.skeleton-block` 改为 `contain: layout style paint`；§7.1 拆分 `> 16.6ms` 掉帧预算（CDP `Tracing` + `rAF`）与 `> 50ms` 长动画帧（W3C `long-animation-frame`），并将 `CLS` 分层为固定结构 `= 0.00` 与大文档骨架替换 `<= 0.05`。 |
| **`M-03`** | 中 | §3.4（L141–L143、L176–L178）、§5.5（L856–L869）、§5.6（L876、L903–L907）、§5.9（L1035–L1086） | **已闭环（CLOSED）** | 补充 `getScrollBehavior()` 与 `html { scroll-behavior: auto; }` 实现 `reduce` 下平滑滚动瞬时降级；新增 §5.9 完整覆盖 `ArtifactFullscreenOverlay`、`.pane-resizer` 与非模态横幅；明确 `ConflictBanner` 与 Toast 分工及单槽 `role="alert"` 防覆盖仲裁；看板拖拽期间通过 `.board-lane-track[data-dragging="true"]` 临时禁用 `scroll-snap-type`。 |
| **`M-04`** | 中 | §1（L25）、§3.4（L111、L153）、§4.2（L286–L302）、§5.2（L445–L515）、§5.7（L955–L999） | **已闭环（CLOSED）** | 统一骨架防闪阈值 `150ms`、令牌路径 `web/src/shared/tokens/motion.{css,ts}` 与面板宽度变量 `--left-panel-w`/`--right-panel-w`；§5.2 提供 Radix `data-state` 与原生 `[popover]` 双路径映射；§5.7 升级为 `::before` 伪元素纯 GPU `opacity` 单次淡出。 |
| **`M-05`** | 中 | §3.2（L84）、§3.4（L124、L168）、§5.4（L699–L770） | **已闭环（CLOSED）** | `--ease-in-out` 调整为 `cubic-bezier(0.4, 0, 0.2, 1)` 消除起步迟滞；§5.4 全部 `visibility` 过渡均改用 `var(--dur-instant)` 与 `var(--ease-linear)`，通过 `GATE-MOT-04`。 |
| **`L-01`–`L-03`** | 低 | §3.1（L72）、§3.4（L153）、§5.1（L376–L411）、§5.6（L899）、§7.1（L1122–L1126）、§7.2（L1144） | **已闭环（CLOSED）** | Toast 退场位移图文统一为 `6px`；按钮按压补全 `[data-pressable]` 与全部 9 类按钮变体；补齐 `FLIP`/`WAAPI`/`INP`/`FPS`/`CLS` 首现规范全称与 `GATE-MOT-05` 运行时探针豁免说明。 |

### 复核备注（下游联动提醒）

- 本次核验仅针对 `docs/design/04-motion-design.md` 自身闭合度；进入前端实现前，仍须按 `04-motion-design.md` §1 跨文档同步约束，在后续设计收敛提交中同步更新相邻文档的对应条款（`DESIGN-03` §2.4 移除 `transition: inline-size` 与硬编码 `.pane-resizer` 过渡、§6.3 接入 `getScrollBehavior()`；`DESIGN-06` §5.3.3 移除 `0.01ms` 全局覆盖、§1.4 对接 `dialogMotion.ts`；`DESIGN-02` §9.3.2 将骨架屏防闪阈值统一为 `150ms`；`DESIGN.md` §2.1 补充 `--backdrop-drawer` 与 `--skeleton-shimmer`）。上述联动已在 `DESIGN-04` §1 明确声明，不构成 `DESIGN-04` 自身放行阻塞。
