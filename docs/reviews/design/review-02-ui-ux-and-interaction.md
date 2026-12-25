# 独立领域对抗评审报告：`02-ui-ux-and-interaction.md` 与 `DESIGN.md`

| 评审属性 | 内容 |
| :--- | :--- |
| **评审目标（Target Specs）** | [`docs/design/02-ui-ux-and-interaction.md`](../../design/02-ui-ux-and-interaction.md)（`DESIGN-02`）· [`DESIGN.md`](../../../DESIGN.md) |
| **裁决结论（Verdict）** | **`CHANGES_REQUESTED`（需修订后复审）** |
| **严重级别统计** | **高（High）：`4`** · **中（Medium）：`4`** · **低（Low）：`3`** |
| **核验上游基线** | `PRD-00`–`PRD-05`（[`docs/prd/`](../../prd/00-master-prd.md)）、收敛交互原型基线（精密日光色板 + 对称 `42px` 双导轨 / `40px` 标签栏 / `248px` 树 / `38px` 文档栏 / `288px` 右侧面板 / `26px` 状态栏 / 移动端 `52px` 底栏） |
| **交叉核验相邻设计文档** | `DESIGN-01`（[`01-system-architecture.md`](../../design/01-system-architecture.md)）· `DESIGN-03`（[`03-layout-specification.md`](../../design/03-layout-specification.md)）· `DESIGN-04`（[`04-motion-design.md`](../../design/04-motion-design.md)）· `DESIGN-05`（[`05-backend-technical-spec.md`](../../design/05-backend-technical-spec.md)）· `DESIGN-06`（[`06-frontend-technical-spec.md`](../../design/06-frontend-technical-spec.md)） |
| **开源纯净度检查（Shift Left `L0–L2`）** | **通过（`0` 处命中）**：两份目标文档均未出现私有主机环境、个人域名、专有外部平台或第三方闭源笔记软件标识 |

---

## 1. 总体结论与核验分层

### 1.1 总体裁决

两份文档在整体信息架构、文档优先纯净写作约束、乐观并发控制（Optimistic Concurrency Control, OCC）冲突闭环以及无纯文件夹递归树交互上方向正确且覆盖面完整。但经独立蓝方对抗证伪与跨文档契约交叉核验，发现 **`4` 项高严重级别阻塞缺陷** 与 **`4` 项中严重级别契约/交互缺陷**，在当前状态下直接进入研发将导致：

1. **CSS 运行时失效**：`DESIGN.md` 将非颜色值 `box-shadow` 传入 CSS Color 5 `light-dark()` 函数，在主流浏览器计算值阶段触发无效属性丢弃（Invalid At Computed-Value Time, IACVT），全站浮层、模态框与分段控件投影归零；
2. **无障碍自动化门禁首日失败**：`DESIGN.md` 权威默认色板（Feishu Precision Daylight）中多项核心令牌（暗/浅色主按钮、浅色危险提示与按钮、导轨辅墨色图标、控件描边）未通过自身声明的网页内容无障碍指南（Web Content Accessibility Guidelines, WCAG）2.1 AA 对比度门禁；
3. **移动端渐进式网页应用（Progressive Web App, PWA）核心功能不可达**：`<= 768px` 隐藏双侧 `42px` 停靠导轨、`⌘K` 芯片与 `26px` 状态栏后，未定义右侧检视抽屉（大纲/批注/历史/属性/产物文件）、全局检索、设置、回收站与外观切换的触发入口；
4. **跨规格契约撕裂**：布局 CSS 令牌在 `DESIGN.md`、`DESIGN-03`、`DESIGN-06` 存在三套不兼容命名；`DESIGN-02` 在文档内生命周期区引入了后端数据定义语言（Data Definition Language, DDL）不存在的 `下一步` 字段，同时在右侧分享面板中遗漏了单节点公开分享授权内嵌 HTML 产物（`included_embedded_node_ids`）的交互控件。

上述 4 项高严重级别与 4 项中严重级别问题解除前，裁决为 **`CHANGES_REQUESTED`**。

### 1.2 事实核验分层声明

- **已核实（Verified）**：全部目标文档正文、PRD-00 至 PRD-05 契约、相邻设计文档 `DESIGN-01/03/04/05/06`、收敛原型样式与标记文件、经自动化脚本精确计算的 WCAG 2.1 相对亮度对比度数值，以及零违规字符串扫描结果。
- **推断（Inferred）**：浏览器对 `light-dark()` 非 `<color>` 参数及 4 参数语法的 IACVT 丢弃行为依据 W3C CSS Color Module Level 5 规范静态推演，尚未在实机无头浏览器中渲染截图复核。
- **未验证与验证局限（Unverified）**：本次评审为纯静态规格审查，未运行真实前端构建产物与浏览器端到端验证；待文档修订与原型/前端落地后，须按 `DESIGN.md` §8 与 `DESIGN-02` §10 补齐真实浏览器核验。

---

## 2. 蓝方证伪场景（Red/Blue Adversarial Falsification）

### 场景 1：CSS `light-dark()` 误用导致全站 Level 2 浮层投影在浏览器中全部归零

- **攻击假设**：前端工程师按 `DESIGN.md` §2.1（L116–120）原文复制 `--shadow-menu` 与 `--shadow-segment` 令牌并在下拉菜单、斜杠面板、原生 `<dialog>` 与分段控件中引用 `box-shadow: var(--shadow-menu)`。
- **触发路径**：
  1. W3C CSS Color Module Level 5 严格规定 `light-dark(<color>, <color>)` 仅接受两个 `<color>` 类型参数；
  2. `DESIGN.md` L116–119 将两层 `box-shadow` 完整值直接写入 `light-dark(...)`，导致参数既非 `<color>` 又包含 4 个逗号分隔片段：
     ```css
     --shadow-menu: light-dark(
       0 0 0 1px rgba(31, 35, 41, 0.06), 0 8px 24px rgba(31, 35, 41, 0.11),
       0 0 0 1px rgba(255, 255, 255, 0.08), 0 12px 32px rgba(0, 0, 0, 0.52)
     );
     --shadow-segment: light-dark(0 1px 2px rgba(0, 0, 0, 0.06), 0 1px 2px rgba(0, 0, 0, 0.32));
     ```
  3. 自定义属性在声明期不校验语法，但当 `box-shadow: var(--shadow-menu)` 在计算值阶段展开时，Chromium / Firefox / WebKit 均判定为 IACVT 并静默回退至初始值 `box-shadow: none`。
- **实际后果**：全站所有悬浮菜单、斜杠命令面板、命令对话框、覆层抽屉与分段控件激活项失去立体层次分隔；在深色模式下 `--bg-elevated`（`#22252B`）叠于 `--bg-panel`（`#1B1E23`）之上缺少投影承托，边界辨识度严重下降。

### 场景 2：默认精密日光色板首日击穿自身 WCAG 2.1 AA 对比度自动化门禁

- **攻击假设**：按 `DESIGN.md` §2.5（L231）与 §8（L387）编写自动化对比度校验脚本并接入持续集成（Continuous Integration, CI），针对默认主题 `Feishu Precision Daylight` 执行双主题扫描。
- **精确计算结果（已通过相对亮度公式核实）**：
  | 令牌配对 | 实际渲染场景 | 计算对比度 | `DESIGN.md` 门禁要求 | 判定 |
  | :--- | :--- | :---: | :---: | :---: |
  | `--accent-on (#FFF)` / `--accent (#3370FF)` | 浅色主按钮（`12px`）、未读角标（`9.5px`） | **`4.28:1`** | `>= 4.5:1`（§2.5 L231） | **失败** |
  | `--accent-on (#FFF)` / `--accent (#4C88FF)` | 深色主按钮、未读角标 | **`3.35:1`** | `>= 4.5:1`（§2.5 L231） | **严重失败** |
  | `--accent-on (#FFF)` / `--accent-hover (#669AFF)` | 深色主按钮悬停态 | **`2.75:1`** | `>= 4.5:1`（低于大字 `3.0:1`） | **严重失败** |
  | `--danger (#D83931)` / `--danger-bg` 叠 `--bg-panel` | 浅色右侧面板 `.policy-block`、`.btn-danger-outline` | **`3.91:1`** | `>= 4.5:1`（§2.3 L201） | **失败** |
  | `--text-3 (#86909C)` / `--bg-dock (#F0F2F5)` | 浅色左右 `42px` 停靠导轨默认图标 | **`2.89:1`** | `>= 3.0:1`（§2.3 L202、§8） | **失败** |
  | `--border-strong (#D8DCE3)` / `--bg-canvas (#FFF)` | 浅色复选框、关闭态开关、输入框外框 | **`1.38:1`** | `>= 3.0:1`（§8 L387） | **严重失败** |
  | `--border-strong (rgba 255,0.14)` / `--bg-canvas (#15171A)` | 深色复选框、关闭态开关、输入框外框 | **`1.52:1`** | `>= 3.0:1`（§8 L387） | **严重失败** |
- **实际后果**：项目首个 PR 即被自己定义的对比度门禁阻断；若强行加白名单绕过，深色模式主按钮与浅色外发锁定警示在真实屏幕下确实对比度不足。

### 场景 3：移动端 PWA 功能黑洞与中/小屏右侧抽屉 `z-index` 点击死锁

- **攻击假设**：工作区所有者在 `390×844` 移动端 PWA（或 `1024×768` 中屏）打开工作台，意图查看当前文档的目录大纲/行内批注/修订历史、使用全局检索查找跨空间文档，或进入工作台设置吊销一枚泄露的 MCP 令牌。
- **触发路径**：
  1. 依据 `DESIGN-02` §9.2（L458）与 `DESIGN.md` §4.2（L272–277），`<= 768px` 隐藏左右 `42px` 停靠导轨（承载设置、回收站、外观切换及右侧全部 7 个检视页签）、隐藏顶部 `cmd-chip`（全局检索）且隐藏 `26px` 状态栏；
  2. 底部 `52px` 导航栏仅包含 `开始 / 书库 / 动态 / 推进`（关闭生命周期时退化为 3-Tab `开始 / 书库 / 动态`），顶部 `44px` 栏仅提及“左侧目录抽屉开关 + 滑动文档标签 + 精简操作”；
  3. 规范声明右侧检视器转为 `300px` 右侧滑覆层抽屉，但既未定义呼出大纲/批注/历史/属性/产物文件的触控入口，也未定义移动端进入设置、回收站、外观切换与全局检索的路径；
  4. 更严重的是，跨对照 `DESIGN.md` §5（L312，右侧覆层抽屉 `z-index: 40`，未注册遮罩层级）与 `DESIGN-04` §5.4（L522，`.drawer-backdrop` 设为 `z-index: 42`），当右侧覆层抽屉在 `<= 1180px` 或移动端打开时，半透明遮罩（`42`）反而盖在右侧面板（`40`）之上，用户点击面板内任何按钮都会被遮罩拦截并立即关闭面板。
- **实际后果**：移动端用户在紧急场景下无法吊销令牌或查看批注/历史；中/小屏打开右侧检视面板后无法点击内部任何控件。

### 场景 4：单节点公开分享内嵌 HTML 产物授权死循环与跨文档令牌/字段断裂

- **攻击假设**：所有者在 Markdown 架构报告中嵌入了一张同空间交互式基准图表 `![[01J...|display=card,height=480]]`，准备为该报告开启单节点公开分享，并允许访客查看该内嵌图表；随后前端按 `DESIGN-02`、`DESIGN-03`、`DESIGN-06` 联调 `DESIGN-05` 后端与 CI 门禁。
- **触发路径**：
  1. `DESIGN-02` §4.2（L239）规定：单节点公开分享中，未显式授权的内嵌 `![[artifact_ULID]]` 统一渲染为中性占位卡；`DESIGN-05` DDL（L628）在 `share_links` 中提供了 `included_embedded_node_ids CHAR(26)[]` 字段用于承载显式授权列表；
  2. 然而 `DESIGN-02` §7.1（L379）详列了 `288px` 右侧分享面板的 ①–⑧ 全部控件，却完全没有任何入口让用户勾选或授权文档内嵌的 `html_artifact` 节点——导致该能力在界面上永远不可达；
  3. 同时，前端若按 `DESIGN-02` §6.1（L319）在 `.doc-props-bar` 中渲染 `下一步` 字段，调用后端 `DESIGN-05` `node_lifecycles` 表（L511–570）无对应持久化列，产生前后字段失配；
  4. 执行 `DESIGN-06` §5.4 规定的静态门禁 `lint-design-tokens.mjs`（校验所有 `var(--*)` 必须在 `DESIGN.md` 注册）时，`DESIGN-03` 使用的 `--chrome-docbar-h` / `--dock-rail-w` 与 `DESIGN-06` 使用的 `--h-docbar` / `--h-lifecycle-bar` 均未在 `DESIGN.md` 中注册，构建直接报错中断。
- **实际后果**：内嵌产物分享授权成为无法触发的死功能；多份设计文档间因缺少单一令牌与接口口径同步，在编码第一周即出现大面积接口与样式返工。

---

## 3. 问题清单（按高 / 中 / 低严重级别排序）

### 高严重级别（High — 合入阻塞条件）

#### [H-01] `DESIGN.md` 中 `--shadow-menu` 与 `--shadow-segment` 误用 CSS `light-dark()` 导致浏览器 IACVT 丢弃投影
- **定位**：[`DESIGN.md` §2.1 L116–120](../../../DESIGN.md#L116-L120)
- **触发条件与后果**：CSS Color 5 `light-dark()` 仅接受两个 `<color>` 参数；将完整 `box-shadow` 值（含长度与多层逗号）传入 `light-dark()` 会在所有现代浏览器中触发 IACVT，导致下拉菜单、斜杠命令面板、原生 `<dialog>`、覆层抽屉与分段控件激活态全部丢失阴影（`box-shadow: none`）。
- **最小根因修复**：
  1. 仅对阴影中的 `<color>` 参数调用 `light-dark()`，修改 `DESIGN.md` §2.1 L116–120 为：
     ```css
     --shadow-menu:
       0 0 0 1px light-dark(rgba(31, 35, 41, 0.06), rgba(255, 255, 255, 0.08)),
       0 8px 24px light-dark(rgba(31, 35, 41, 0.11), rgba(0, 0, 0, 0.52));
     --shadow-segment:
       0 1px 2px light-dark(rgba(0, 0, 0, 0.06), rgba(0, 0, 0, 0.32));
     ```
  2. 若需浅深色区分扩散半径（如 `24px` vs `32px`），则拆分独立方案覆写或改用 `--shadow-menu-ring` / `--shadow-menu-drop` 颜色令牌配合 `:root[data-scheme="dark"]` 覆写半径。
- **验证方法**：在 Chromium / Firefox / Safari 中读取 `getComputedStyle(el).boxShadow`，断言浅/深色下返回值均不为 `"none"`；在 Stylelint 增加 `light-dark()` 参数类型校验。

#### [H-02] `DESIGN.md` 默认精密日光色板多项核心令牌未满足自身声明的 WCAG 2.1 AA 对比度门禁
- **定位**：[`DESIGN.md` §2.1 L50, L56, L59–62, L78–79](../../../DESIGN.md#L50-L79)；[`DESIGN.md` §2.2 L189–195](../../../DESIGN.md#L189-L195)；[`DESIGN.md` §2.3 L201–203](../../../DESIGN.md#L201-L203)；[`DESIGN.md` §2.5 L231](../../../DESIGN.md#L231)；[`DESIGN.md` §8 L387](../../../DESIGN.md#L387)
- **触发条件与后果**：
  1. `--accent-on (#FFFFFF)` 置于 `--accent` 上：浅色 `#3370FF` 为 `4.28:1`、深色 `#4C88FF` 为 `3.35:1`、深色悬停 `#669AFF` 为 `2.75:1`，全面违反 §2.5 L231 的 `>= 4.5:1` 准入门禁；
  2. `--danger (#D83931)` 置于浅色 `--danger-bg` 叠加 `--bg-panel (#F6F7F9)` 上为 `3.91:1`（叠加 `--bg-canvas` 为 `4.19:1`），违反 §2.3 L201 的 `>= 4.5:1` 规则；
  3. `--text-3 (#86909C)` 置于 `--bg-dock (#F0F2F5)` 上为 `2.89:1`（置于 `--bg-tabbar` 为 `2.83:1`），违反 §2.3 L202 与 WCAG 1.4.11 的 `>= 3.0:1` 图标对比度规则；
  4. `--border-strong` 在浅色（`1.38:1`）与深色（`1.52:1`）下均远低于 §8 L387 要求的“边框控件 `>= 3.0:1`”，导致复选框、关闭态开关与输入框边界在低对比度显示器上难以辨识；
  5. §2.2 表格内多组标注对比度数值与精确计算结果存在偏差（如 `--accent-text` 浅色实测 `5.84:1` 而非 `6.3:1`）。
- **最小根因修复**：
  1. 将主按钮填充色与强调色校准至满足 `>= 4.5:1`：浅色 `--accent` 调深至 `#2962EB`（相对 `#FFFFFF` 为 `4.95:1`，悬停 `#1E50D0` 为 `6.57:1`）；深色采用 `#2B64EB` + `#FFFFFF`（`4.86:1`，悬停 `#356FF2` 为 `4.52:1`）或保留 `#5B93FF` 填充并将深色 `--accent-on` 切换为 `#0B1220`（`6.68:1`）；
  2. 浅色 `--danger` 调深至 `#C42B23`（在 `--danger-bg` 叠 `--bg-panel` 上 `>= 4.75:1`）；浅色 `--text-3` 调深至 `#76808C`（在 `--bg-dock` 与 `--bg-tabbar` 上均 `>= 3.30:1`）；
  3. 新增独立交互控件边界令牌 `--border-control: light-dark(#87919E, rgba(255, 255, 255, 0.38))`（双主题对主表面均 `>= 3.0:1`），专用于复选框、关闭态开关与表单输入框描边，保留 `--border` / `--border-strong` 用于纯装饰结构分割线并修正 §8 描述边界；
  4. 使用统一脚本重算并修正 §2.2 全部对比度标注。
- **验证方法**：执行 `DESIGN.md` §8 自动化 WCAG 2.1 AA 对比度脚本，覆盖全部表面组合（`canvas`、`panel`、`dock`、`tabbar`、`elevated` 及透明语义底色混合态），断言 `0` 项失败。

#### [H-03] 移动端 PWA（`<= 768px`）隐藏双侧导轨与顶栏芯片后缺少关键功能入口，且底部导航降级规则跨文档冲突
- **定位**：[`docs/design/02-ui-ux-and-interaction.md` §9.2 L456–461](../../design/02-ui-ux-and-interaction.md#L456-L461)；[`DESIGN.md` §4.2 L271–277](../../../DESIGN.md#L271-L277)
- **触发条件与后果**：在 `<= 768px` 视口下，左右 `42px` 停靠导轨、`cmd-chip` 全局检索与 `26px` 状态栏全部隐藏，但 `DESIGN-02` §9.2 未规定任何替代触发入口，导致移动端用户无法进入：右侧 `300px` 检视抽屉的 7 个页签（大纲、批注与审阅、历史版本、节点属性/反链、生命周期详情、HTML 产物文件树）、全局检索、工作台设置（含空间策略与 MCP 令牌吊销）、回收站与外观切换。此外，§9.2 规定空间关闭生命周期时底栏收缩为 3-Tab，与 `DESIGN-03` §6.2（第 4 槽替换为检索/设置以保持 4-Tab 均衡）及 `DESIGN-01` §1.4 直接冲突。
- **最小根因修复**：
  1. 在 `DESIGN-02` §9.2 补齐完整的移动端入口映射表：
     - `44px` 移动顶栏固定槽位：`[目录抽屉]` + `[文档标题/标签选择器]` + `[检索图标]` + `[检视器抽屉触发按钮（打开 300px 右侧抽屉，顶部内嵌分段页签切换大纲/批注/历史/分享/属性/生命周期/产物文件）]` + `[··· 溢出菜单]`；
     - `272px` 左侧滑出抽屉底部固定工具区承载 `[外观切换]`、`[回收站]`、`[工作台设置]`；
     - 统一 `52px` 底部 4-Tab 导航槽位与 `DESIGN-03` §6.2 对齐：`开始` / `书库` / `动态` / `推进`（关闭生命周期时第 4 槽统一回退为 `检索` 或 `设置`，不收缩为 3-Tab，并在 `DESIGN-01` / `DESIGN-03` / `DESIGN-06` 保持同一口径）。
- **验证方法**：在 `390×844` Playwright 移动端用例中，验证用户无需物理键盘即可完成「打开大纲与批注抽屉 → 发起全局检索 → 进入设置吊销 MCP 令牌 → 切换深浅色 → 访问回收站」全链路闭环。

#### [H-04] 跨规格核心契约断裂：布局 CSS 令牌三套命名、生命周期未建模字段与三层重复、分享面板缺失内嵌 HTML 产物授权 UI
- **定位**：
  - [`DESIGN.md` §2.1 L151–164](../../../DESIGN.md#L151-L164) vs `DESIGN-03` §2.4 L113–131 vs `DESIGN-06` §1.3 L155–166
  - [`docs/design/02-ui-ux-and-interaction.md` §1.1 L22](../../design/02-ui-ux-and-interaction.md#L22) vs `DESIGN-03` L219 vs `DESIGN-06` L326
  - [`docs/design/02-ui-ux-and-interaction.md` §6.1 L318–319](../../design/02-ui-ux-and-interaction.md#L318-L319) vs `PRD-03` §7.1–7.2 vs `DESIGN-05` L511–570 vs `DESIGN-06` L158
  - [`docs/design/02-ui-ux-and-interaction.md` §4.2 L239](../../design/02-ui-ux-and-interaction.md#L239) & [§7.1 L379](../../design/02-ui-ux-and-interaction.md#L379) vs `DESIGN-05` L628
- **触发条件与后果**：
  1. **三套不兼容布局令牌名**：`DESIGN.md` 定义 `--w-dock-rail` / `--h-doc-bar` / `--h-status-bar` / `--w-left-panel`，`DESIGN-03` 使用 `--dock-rail-w` / `--chrome-docbar-h` / `--chrome-statusbar-h` / `--left-panel-w`，`DESIGN-06` 使用 `--h-docbar` / `--h-statusbar` / `--w-left-panel-default`；违反 `DESIGN.md` 作为全仓唯一权威令牌源定位并触发 `lint-design-tokens.mjs` 报错；
  2. **生命周期未建模字段与界面层级分歧**：`DESIGN-02` §6.1 L319 在 `.doc-props-bar` 中展示了后端 `node_lifecycles` DDL（`DESIGN-05` L511–570）与 `PRD-03` 均**不存在的 `下一步` 字段**；同时 `DESIGN-02` 在顶栏胶囊与右侧面板之外又叠加 `.doc-props-bar`，而 `DESIGN-01` / `DESIGN-06` 甚至仍保留固定 `34px` `InDocLifecycleBar`（违反 `DESIGN.md` §7 #5 与 `PRD-03` §7.1 的 `0px` 固定顶栏增量约束）；
  3. **单节点分享内嵌 HTML 产物授权 UI 缺失**：`DESIGN-02` §4.2 L239 声明未显式授权的内嵌 `![[artifact_ULID]]` 在公开分享中渲染占位卡，但 §7.1 L379 分享面板 ①–⑧ 控件列表完全缺失对应 `share_links.included_embedded_node_ids` 的勾选授权区，导致用户无法完成显式授权；
  4. **`RightInspectorTab` 联合类型漂移**：`DESIGN-02` 用 `'artifact_files'`，`DESIGN-03` 用 `'files'`，`DESIGN-06` 用 `'bundle_files'` 且遗漏 `'lifecycle'`。
- **最小根因修复**：
  1. 锁定 `DESIGN.md` §2.1 为全仓唯一 CSS 令牌命名基线（并在 `DESIGN.md` 同步补齐是否允许右侧面板调宽的 `--w-right-panel-min/max` 决策），同步回收 `DESIGN-03` 与 `DESIGN-06` 中的平行令牌名，删除 `DESIGN-01`/`DESIGN-06` 中的固定 `34px` `InDocLifecycleBar`；
  2. 从 `DESIGN-02` §6.1 L319 移除未建模的 `下一步` 字段，并明确 `.doc-props-bar` 为用户可折叠/默认隐藏的可选正文档头摘要（主交互统一收敛至 `PRD-03` §7.2 定义的 `38px` 顶栏单胶囊 + 浮层 + `288px` 右侧面板）；
  3. 在 `DESIGN-02` §7.1 L379「活跃分享态」及创建高级选项中补齐「内嵌交互产物授权列表（检测到正文存在同空间 `![[artifact_ULID]]` 时呈现，默认全不勾选，对应 `included_embedded_node_ids`）」；
  4. 统一全仓 `RightInspectorTab` 枚举为 `'toc' | 'comments' | 'history' | 'share' | 'props' | 'lifecycle' | 'artifact_files' | null`。
- **验证方法**：核对 `DESIGN.md` 与 `DESIGN-02/03/05/06` 令牌字典及 DTO 契约 100% 同名；新增单节点分享勾选内嵌 HTML 产物的验收用例至 `DESIGN-02` §10 `UX-AC-07`。

---

### 中严重级别（Medium）

#### [M-01] `02-ui-ux-and-interaction.md` 错误码命名与 HTTP 状态码未收敛至 `PRD-00` / `DESIGN-05` 单一标准
- **定位**：[`docs/design/02-ui-ux-and-interaction.md` §2.3 L109, L117](../../design/02-ui-ux-and-interaction.md#L109-L117)；[§9.3 L481–493](../../design/02-ui-ux-and-interaction.md#L481-L493)
- **触发条件与后果**：
  1. L109 流程图将成环拦截标为 `422 TREE_CYCLE_DETECTED`，与 `PRD-00` §4.6 及 `DESIGN-05` §4.1 规定的 **`409 ERR_NODE_CYCLE_DETECTED`** 不一致；
  2. L117 引用 `409 CROSS_SPACE_POLICY_TIGHTENING`，而 `PRD-05` §3.3.4 与 `DESIGN-05` §3.1 统一使用 `ERR_ACTIVE_SHARES_EXIST`；
  3. L483–490 同时混写带前缀与不带前缀别名（如 `ERR_ACTIVE_SHARES_EXIST / ACTIVE_PUBLICATIONS_EXIST`、`LIFECYCLE_MIGRATION_REQUIRED`），且缺少 `ERR_POLICY_VERSION_CONFLICT`、`ERR_LIFECYCLE_VERSION_CONFLICT`、`ERR_APPROVAL_INITIATOR_TOKEN_REVOKED`、`ERR_SPACE_MODULE_DISABLED` 的 UI 映射条目。
- **最小根因修复**：§2.3 与 §9.3 统一采用 `PRD-00` §4.6 / `DESIGN-05` §4.1 的规范 `ERR_*` 编码与 HTTP 状态码，明确客户端错误解析层统一归一化，并补全缺失错误码的 UI 容器与恢复动作。
- **验证方法**：对照 `DESIGN-05` §4.1 错误注册表逐行核验 `DESIGN-02` §9.3 无遗漏、无裸别名。

#### [M-02] 快捷键体系存在浏览器保留键劫持与跨模块键位冲突（`⌘1/2/3`、`⌘⇧T`、`⌘K`）
- **定位**：[`docs/design/02-ui-ux-and-interaction.md` §3.1 L142](../../design/02-ui-ux-and-interaction.md#L142)；[§8.1 L405–420](../../design/02-ui-ux-and-interaction.md#L405-L420)
- **触发条件与后果**：
  1. §8.1 L405 明确禁止劫持浏览器核心导航快捷键，但 L415 仍将 **`⌘1` / `⌘2` / `⌘3`**（`Ctrl+1/2/3`）绑定为切换 `Edit / Split / Source`，该组合键是 Chrome/Edge/Firefox/Safari 浏览器原生切标签快捷键，高频误触或被浏览器底层拦截；
  2. §8.1 L412 绑定 **`⌘⇧T` / `Ctrl+Shift+T`** 恢复应用内关闭标签，同样与浏览器原生「重新打开已关闭浏览器标签页」快捷键冲突；
  3. §8.1 L407 将 `⌘K` 唯一分配给全局命令面板，但 `PRD-02` §4.3 L249 将编辑器选区下的 `⌘K` 分配给「插入超链接」，规范未定义选区非空时的抢占优先级，易导致不同开发者实现相反行为。
- **最小根因修复**：
  1. 将编辑器视图直达快捷键改为非浏览器保留组合（如 `Alt+1/2/3` 或 `⌘⌥1/2/3`），恢复已关闭标签改用 `Alt+Shift+T` 或仅通过命令面板触发；
  2. 明确裁决 `⌘K` 永远打开全局命令面板（零上下文歧义），编辑器插入超链接统一使用 `⌘⇧K`（Windows/Linux `Ctrl+Shift+K`），并同步标注对 `PRD-02` §4.3 的修订说明。
- **验证方法**：在 Chrome/Firefox/Safari 桌面版手动与自动化测试全部 §8.1 快捷键，确认无浏览器保留行为被吞没或双触发。

#### [M-03] 响应式断点、Z-Index 注册表、骨架屏延迟阈值与减弱动态偏好存在跨文档不一致
- **定位**：[`DESIGN.md` §4.2 L271–277](../../../DESIGN.md#L271-L277)、[§5 L307–316](../../../DESIGN.md#L307-L316)；[`docs/design/02-ui-ux-and-interaction.md` §9.1 L453](../../design/02-ui-ux-and-interaction.md#L453)、[§9.3 L477](../../design/02-ui-ux-and-interaction.md#L477)
- **触发条件与后果**：
  1. **断点区间错位**：`DESIGN.md` §4.2 与 `DESIGN-04` 按 `> 1180px` / `769–1180px` / `<= 768px` 三档划分，而 `DESIGN-03` §6.1 按 `>= 1280px` / `1024–1279px` / `769–1023px` / `<= 768px` 四档划分，`1181px–1279px` 区间右侧面板停靠还是覆层行为互斥；
  2. **Z-Index 注册表缺口引发遮罩穿透死锁**：`DESIGN.md` §5 未注册抽屉遮罩与移动端底栏层级，导致 `DESIGN-04` L522 将 `.drawer-backdrop` 设为 `42`，高于 `DESIGN.md` / `DESIGN-03` 定义的右侧覆层抽屉（`40`）；
  3. **骨架屏防闪烁阈值冲突**：`DESIGN-02` §9.3 L477 规定 `200ms`，而 `DESIGN-04` §3.4 / §5.8 / §7.1 自动化门禁规定 `150ms`；
  4. **减弱动态降级规则漂移**：`DESIGN-02` §9.1 L453 指向 `DESIGN-04`（保留 `100ms` 纯透明度状态反馈、禁用 `0.01ms` 全局通配），而 `DESIGN-06` §5.3 L889 规定全局压至 `0.01ms`，两者互斥。
- **最小根因修复**：
  1. 在 `DESIGN.md` §4.2 收敛为与 `DESIGN-03` §6.1 一致的四档闭区间断点（或统一回三档并同步修订 `DESIGN-03`），并明确右侧面板是否支持 `260px–420px` 调宽；
  2. 在 `DESIGN.md` §5 补全完整层级令牌（`--z-resizer: 20`、`--z-dock: 25`、`--z-backdrop: 35`、`--z-drawer-right: 40`、`--z-drawer-left: 45`、`--z-mobile-nav: 50`），强制所有抽屉遮罩严格 `< 40`；
  3. 统一骨架屏延迟阈值为 `150ms`，并以 `DESIGN-04` §6.1 为减弱动态效果的单一事实来源。
- **验证方法**：核查四档视口（`1440`、`1200`、`900`、`390`）下遮罩永不覆盖活跃抽屉，且静态检查确认全局无 `0.01ms` 暴力覆盖。

#### [M-04] 局部交互边界缺失：HTML 产物编辑 `409` 冲突、纯文档携已纳入子文档跨空间提示与触控端新建子文档入口
- **定位**：[`docs/design/02-ui-ux-and-interaction.md` §2.2 L91](../../design/02-ui-ux-and-interaction.md#L91)、[§2.3 L120](../../design/02-ui-ux-and-interaction.md#L120)、[§3.3 L191–215](../../design/02-ui-ux-and-interaction.md#L191-L215)、[§4.1 L223–224](../../design/02-ui-ux-and-interaction.md#L223-L224)
- **触发条件与后果**：
  1. §4.1 L223 允许单文件 `.html` 产物在线编辑并校验 `expected_revision`，多文件包允许替换上传；但 §3.3 `409` 冲突解决闭环仅覆盖 Markdown 文本，未定义单文件 HTML 源码冲突合并及多文件 ZIP 替换命中 `409` 时的交互路径（如覆盖新修订确认或放弃替换）；
  2. §2.2 L91 的悬停 `+` 按钮（`.tree-hover-plus`）未说明采用原位覆盖尾部计数槽避免标题宽度跳动（对齐 `DESIGN-03` §4.2 L334），且在无悬停（Hover）态的平板/手机触控设备上缺少新建子文档的显式触发方式；
  3. §2.3 L120 未说明当被移动根节点本身为纯文档、仅其后代（含回收站随迁后代）存在 `NodeLifecycle` 时（对齐 `PRD-03` §4.3.5），弹窗应明确区分提示受影响后代数量与状态分布，避免用户误解“纯文档为何弹生命周期迁移框”。
- **最小根因修复**：
  1. 在 §4.1 补充 HTML 产物写路径 `409` 处置：单文件源码复用 §3.3 行级 Diff 合并弹窗；多文件 ZIP 替换弹出覆盖确认框展示当前远端版本摘要与文件变更；
  2. 在 §2.2 明确 `.tree-hover-plus` 在桌面端原位覆盖尾部计数槽，并在触控设备下于树节点尾部 `···` 菜单或长按上下文菜单首项提供「新建子文档」；
  3. 在 §2.3 补充跨空间合并弹窗的「后代含生命周期条目」细分提示规则。
- **验证方法**：针对上述 3 类边界补充端到端验收用例（覆盖单文件 HTML 并发修改 `409`、触控屏建子文档、纯文档父节点跨空间迁移）。

---

### 低严重级别（Low）

#### [L-01] `DESIGN.md` `data-scheme="system"` 缺少显式 CSS 声明与 `<meta name="color-scheme">` 同步契约
- **定位**：[`DESIGN.md` §2.1 L168–170](../../../DESIGN.md#L168-L170)；[§2.5 L227–229](../../../DESIGN.md#L227-L229)
- **触发条件与后果**：§2.5 L227 声明 `data-scheme` 取值为 `system | light | dark` 并同步修改 `<meta name="color-scheme">`，但 §2.1 仅定义了 `[data-scheme="light"]` 与 `[data-scheme="dark"]`。当用户从手动 `dark` 切回 `system` 时，若未同步将 `<meta name="color-scheme">` 重置回 `light dark`，浏览器原生滚动条与控件极性会滞留暗色。
- **最小根因修复**：补充 `:root[data-scheme="system"] { color-scheme: light dark; }`，并明文约定主题切换器必须原子同步 `dataset.scheme` 与 `meta[name="color-scheme"]`，同时在切换帧复用 `DESIGN-04` §3.4 的 `[data-theme-switching]` 零延迟防混色守卫。

#### [L-02] `DESIGN.md` 受控 8 色令牌存在双轨枚举名（`blue` vs `accent-blue`），缺少规范映射声明
- **定位**：[`DESIGN.md` §2.4 L208–219](../../../DESIGN.md#L208-L219)
- **触发条件与后果**：`PRD-01`（`Space.icon.color_token`）使用短名 `blue`..`slate`，`PRD-03` 与 `DESIGN-05`（`lifecycle_types.color_token`）使用 `accent-blue`..`accent-slate`。`DESIGN.md` §2.4 并列展示两者但未规定统一前端归一化规则，通用组件（如 `<ColorDot>` / `<TagPill>`）易因未兼容双格式导致丢色。
- **最小根因修复**：在 §2.4 明确规定前端共享组件入口执行单点归一化 `normalizeColorToken(raw) -> 'blue' | ... | 'slate'`，并给出标准 CSS 属性选择器映射 `[data-color="blue"]`。

#### [L-03] `DESIGN-02` `Esc` 第 6 层行为与修订字段命名微调
- **定位**：[`docs/design/02-ui-ux-and-interaction.md` §1.1 L14](../../design/02-ui-ux-and-interaction.md#L14)、[§3.3 L186, L197](../../design/02-ui-ux-and-interaction.md#L186-L197)、[§8.2 L426](../../design/02-ui-ux-and-interaction.md#L426)
- **触发条件与后果**：
  1. §8.2 L426 规定按下 `Esc` 第 6 层在桌面端直接收起右侧 `288px` 面板：若用户在编辑器中连按两次 `Esc` 取消选区/退出浮层，会误关正在对照阅读的目录大纲或批注面板；
  2. §3.3 L186 / L197 使用 `checkpoint_kind = "manual" | "conflict_resolution"`（对齐 `PRD-02`），而 `DESIGN-05` L383 已收敛为 `change_source = "web_manual" | "conflict_resolution"` + `is_checkpoint: boolean`，§1.1 L14 仍沿用 `ShareLink` 而 `PRD-00` 术语表规范为 `PublicShare`（物理表 `share_links`）。
- **最小根因修复**：限定 `Esc` 第 6 层在桌面停靠态仅当键盘焦点位于右侧面板内部或面板处于覆层态（`<= 1279px` / `<= 768px`）时才关闭；统一说明 `change_source` / `is_checkpoint` 与 `PublicShare`（`ShareLink`）对应关系。

---

## 4. 跨文档契约对齐核查表（PRD 与相邻设计文档交叉审计）

| 核查维度 | `DESIGN-02` / `DESIGN.md` 现状 | 上游 PRD 基线（`PRD-00`–`05`） | 相邻设计文档（`DESIGN-01/03/04/05/06`） | 对齐判定与修复方向 |
| :--- | :--- | :--- | :--- | :--- |
| **视觉色板与语义令牌** | 精密日光色板，`light-dark()`；`--shadow-*` 语法非法且多项对比度未过 AA | `PRD-00` 要求语义双模与 WCAG AA | `DESIGN-06` 依赖 `DESIGN.md` 执行 `lint-design-tokens.mjs` | **不一致（H-01、H-02）**：须修复 `light-dark()` 阴影语法并校准主按钮/危险/图标/控件描边色值 |
| **布局 CSS 变量命名** | `--w-dock-rail`、`--h-doc-bar`、`--w-left-panel`、`--h-status-bar` | 固定 `42/40/248/38/288/26px` | `DESIGN-03` 用 `--dock-rail-w` / `--chrome-docbar-h`；`DESIGN-06` 用 `--h-docbar` / `--h-lifecycle-bar` | **不一致（H-04）**：三份设计文档各自命名，须以 `DESIGN.md` 统一收敛 |
| **右侧检视面板页签与调宽** | 7 页签含 `lifecycle` / `artifact_files`；固定 `288px` 不可调 | 按需 `288px` 默认关闭 | `DESIGN-03` 命名 `files` 且可调 `260–420px`；`DESIGN-06` 命名 `bundle_files` 且缺 `lifecycle` | **不一致（H-04、M-03）**：统一页签枚举并拍板右面板是否支持调宽 |
| **响应式断点与遮罩层级** | 3 档（`>1180` / `769–1180` / `<=768`）；`DESIGN.md` 未定义遮罩 `z-index` | 桌面 + 移动端 `<=768px` PWA | `DESIGN-03` 为 4 档（`1280` / `1024` / `768`）；`DESIGN-04` 遮罩 `z-index: 42` 高于右抽屉 `40` | **不一致（M-03）**：收敛断点区间并补全 `--z-backdrop: 35` 低于右抽屉 `40` |
| **移动端 PWA 入口完整度** | 隐藏双导轨、检索片与状态栏，仅留 4/3-Tab 底栏，缺检视器/检索/设置/回收站入口 | 完整移动端 PWA 可用 | `DESIGN-03` 第 4 槽回退检索/设置；`DESIGN-01` 4 槽定义与原型名称不同 | **不一致（H-03）**：补齐移动端入口矩阵并统一 4-Tab 降级槽位 |
| **文档内生命周期集成** | `38px` 胶囊 + 可滚动 `.doc-props-bar`（含未建模 `下一步`）+ 右面板 | `PRD-03` §7 仅 `38px` 胶囊 + 浮层 + 右面板（`0px` 固定增量） | `DESIGN-01` & `DESIGN-06` 仍存在固定 `34px` `InDocLifecycleBar` | **不一致（H-04）**：移除 `下一步` 与固定 `34px` 栏，统一对齐 `PRD-03` §7 |
| **三模式编辑与并发 OCC** | `Edit \| Split \| Source`、语法预检、IME 保护、`409` 三选一弹窗 | `PRD-02` §3–4 完整一致 | `DESIGN-05` / `DESIGN-06` 一致（仅 HTML 产物 `409` 交互未展开） | **基本一致（M-04）**：补齐单/多文件 HTML 产物 `409` 处置流 |
| **单节点分享内嵌 HTML 产物授权** | §4.2 声明未授权呈中性占位卡，§7.1 面板缺少授权勾选控件 | `PRD-02` §1.1 & `PRD-05` 要求显式授权 | `DESIGN-05` DDL 已建 `share_links.included_embedded_node_ids` | **不一致（H-04）**：在 `DESIGN-02` §7.1 补齐内嵌产物勾选清单 |
| **错误码与 HTTP 状态码** | 混用 `422 TREE_CYCLE_DETECTED`、无前缀别名与 `CROSS_SPACE_POLICY_TIGHTENING` | `PRD-00` §4.6 规定 `409 ERR_NODE_CYCLE_DETECTED` 与统一 `ERR_*` | `DESIGN-05` §4.1 采用统一 `ERR_*` 注册表 | **不一致（M-01）**：全部收敛至规范 `ERR_*` 编码与状态码 |
| **动效性能与减弱动态降级** | 引用 `DESIGN-04`；骨架屏阈值写 `200ms` | — | `DESIGN-04` 骨架屏 `150ms`、禁 `0.01ms` 通配；`DESIGN-06` 写 `0.01ms` 压缩 | **不一致（M-03）**：统一骨架屏 `150ms` 与减弱动态降级策略 |
| **开源 `L0–L2` 纯净度** | `0` 处私有宿主/个人域/第三方专有软件泄露 | `PRD-00` §1.2 Shift Left 边界 | `DESIGN-01/03/04/05/06` 同步纯净 | **通过** |

---

## 5. 需拍板取舍项（上游 PRD 分歧收敛决策）

以下两项源于上游 `PRD-00`（总纲）与子模块 `PRD-03` / `PRD-05` 之间的历史口径差异，`DESIGN-02` 当前选择了跟随子模块 PRD，建议在修订前由产品负责人做最终一次性确认，以免前端、后端与验收测试口径割裂：

1. **生命周期 `priority` / `due_date` 是否纳入 v1**：
   - `PRD-00` §2.2 / §3.2 声明 v1 `NodeLifecycle` 不包含 `priority` 与 `due_date`；
   - `PRD-03` §2.2.1、`DESIGN-05` DDL（`node_lifecycles`）与 `DESIGN-02` §6.1–6.2 均已包含可选的 `priority`（`p0`–`p3`）与 `due_date`。
   - **建议**：若保留为可选低存在感字段（默认折叠、零强迫填写），应同步更新 `PRD-00` §2.2 / §3.2 消除冲突；若严格遵循 `PRD-00` 精简 v1，则从 `DESIGN-02` §6 与 `DESIGN-05` DDL 中一并移除。
2. **公开分享 `scope_mode = subtree` 与 `snapshot_mode = pinned_revision` 是否纳入 v1**：
   - `PRD-00` §2.2 / §3.2 声明 v1 仅支持单节点实时只读分享；
   - `PRD-05` §2.2.2、`DESIGN-05` DDL（`share_links`）与 `DESIGN-02` §7.1 均已支持受 `allow_share_subtree` 门控的子树分享与单节点 `pinned_revision` 锁定。
   - **建议**：明确按 `M1`（单节点实时）与 `M2/M3`（受控子树 + 固定快照版本）分里程碑标注于 `DESIGN-02` §7.1 与 `PRD-00`，避免同一版本验收口径冲突。

---

## 二轮独立复核与放行结论（Round 2 Re-Verification）

| 复核属性 | 内容 |
| :--- | :--- |
| **复核方式** | 从磁盘重新全量读取修订后的 [`DESIGN.md`](../../../DESIGN.md)（425 行）与 [`docs/design/02-ui-ux-and-interaction.md`](../../design/02-ui-ux-and-interaction.md)（543 行），独立运行 55 组双主题 WCAG 2.1 AA 对比度计算脚本与 `L0–L2` 开源纯净度扫描 |
| **剩余阻塞计数** | **高（High）：`0`** · **中（Medium）：`0`** · **低（Low）：`0`** |
| **二轮放行状态** | **`APPROVED`（通过放行）** |

### 逐项闭环核验表（Per-Item Disposition）

| 编号 | 原严重级别 | 独立磁盘核验结果与代码/行号证据 | 处置状态 |
| :--- | :---: | :--- | :---: |
| **H-01** | 高 | [`DESIGN.md` §2 L27](../../../DESIGN.md#L27)、[§2.1 L121–125](../../../DESIGN.md#L121-L125)、[§8 L420](../../../DESIGN.md#L420)：`--shadow-menu` 与 `--shadow-segment` 已改为仅在 `<color>` 槽位调用 `light-dark(<color>, <color>)`，彻底消除浏览器 IACVT 丢弃投影缺陷，且已补入 CI 静态与计算样式断言 | **已关闭（Closed）** |
| **H-02** | 高 | [`DESIGN.md` §2.1 L50–118](../../../DESIGN.md#L50-L118)、[§2.2 L209–232](../../../DESIGN.md#L209-L232)、[§2.3 L236–239](../../../DESIGN.md#L236-L239)：独立脚本全量校验 55 组浅/深色表面与半透明混合态配对全部通过（**`55/55 PASS`，`0` 项失败**）：主按钮 `--accent-on / --accent` 浅 `5.20:1`（悬停 `6.74:1`）、深 `5.09:1`（悬停 `4.63:1`）；`--danger` 叠加 `--danger-bg` 与 `--bg-panel` 浅 `4.74:1` / 深 `4.65:1`；`--text-3` 于 `--bg-dock`/`--bg-tabbar` 浅 `3.58:1`/`3.51:1`、深 `>= 4.19:1`；新增 `--border-control` 于全部承载面 `>= 3.07:1`（`--bg-tabbar` `3.07:1`、`--bg-dock` `3.12:1`、`--bg-canvas` `3.50:1`、深色 `>= 3.46:1`）；新增 `--focus-ring` `>= 4.59:1`；全部 8 色标签文字在浅/深半透明底混合态下均 `>= 4.56:1` | **已关闭（Closed）** |
| **H-03** | 高 | [`02-ui-ux-and-interaction.md` §9.2 L468–482](../../design/02-ui-ux-and-interaction.md#L468-L482)、[`DESIGN.md` §4.2 L298–305](../../../DESIGN.md#L298-L305)：完整补齐移动端 `44px` 顶栏 5 槽位（目录抽屉 / 标题与标签选择器 / 全局检索 / 含 7 页签横向分段条的 `300px` 右侧检视抽屉 / `···` 更多）与 `272px` 左抽屉底部固定系统工具栏（外观切换 / 回收站 / 工作台设置与 MCP 令牌吊销）；统一 `52px` 底部 4-Tab 导航在关闭生命周期时第 4 槽回退为「设置」保持 4 槽均衡 | **已关闭（Closed）** |
| **H-04** | 高 | [`DESIGN.md` §2 L26](../../../DESIGN.md#L26)、[§2.1 L156–185](../../../DESIGN.md#L156-L185) 与 [`02-ui-ux-and-interaction.md` §1.1 L23, L63](../../design/02-ui-ux-and-interaction.md#L23-L63)、[§4.2 L243](../../design/02-ui-ux-and-interaction.md#L243)、[§6.1 L322–329](../../design/02-ui-ux-and-interaction.md#L322-L329)、[§7.1 L387–388](../../design/02-ui-ux-and-interaction.md#L387-L388)：已确立 `DESIGN.md` 单一令牌权威源并明确废除平行命名及固定 `34px` 生命周期栏；统一 `RightInspectorTab` 枚举并补齐 `rightPanelWidth`；移除未建模字段 `下一步` 并将 `.doc-props-bar` 收敛为默认关闭的可选正文档头摘要；在分享面板完整补齐单节点内嵌 HTML 产物授权清单（`included_embedded_node_ids`，默认全不勾选 Fail-Closed）与 `M1`/`M2-M3` 里程碑标注 | **已关闭（Closed）** |
| **M-01** | 中 | [`02-ui-ux-and-interaction.md` §2.3 L111, L119](../../design/02-ui-ux-and-interaction.md#L111-L119)、[§5.4 L314](../../design/02-ui-ux-and-interaction.md#L314)、[§7.2 L396–400](../../design/02-ui-ux-and-interaction.md#L396-L400)、[§9.3 L497–523](../../design/02-ui-ux-and-interaction.md#L497-L523)：全量收敛至 `PRD-00` §4.6 与 `DESIGN-05` §4.1 的规范 `ERR_*` 编码与 HTTP 状态码（含 `409 ERR_NODE_CYCLE_DETECTED`、补齐全部策略/生命周期/审批/令牌/回滚冲突映射） | **已关闭（Closed）** |
| **M-02** | 中 | [`02-ui-ux-and-interaction.md` §2.4 L133](../../design/02-ui-ux-and-interaction.md#L133)、[§3.1 L145](../../design/02-ui-ux-and-interaction.md#L145)、[§8.1 L414–431](../../design/02-ui-ux-and-interaction.md#L414-L431)：视图直达改用 `⌘⌥1/2/3`（`Alt+1/2/3`），恢复标签改用 `⌥⇧T`（`Alt+Shift+T`），显式禁止劫持 `⌘1–⌘9` 与 `⌘⇧T`；裁决 `⌘K` 全局唯一打开命令面板、编辑器插链统一改用 `⌘⇧K`（`Ctrl+Shift+K`） | **已关闭（Closed）** |
| **M-03** | 中 | [`DESIGN.md` §2.1 L174–185](../../../DESIGN.md#L174-L185)、[§4.2 L296–305](../../../DESIGN.md#L296-L305)、[§5 L333–351](../../../DESIGN.md#L333-L351) 与 [`02-ui-ux-and-interaction.md` §9.1 L464](../../design/02-ui-ux-and-interaction.md#L464)、[§9.2 L479](../../design/02-ui-ux-and-interaction.md#L479)、[§9.3 L493](../../design/02-ui-ux-and-interaction.md#L493)：四档闭合断点统一对齐 `DESIGN-03` §6.1；补全 `--z-backdrop: 35 < --z-drawer-right: 40 < --z-drawer-left: 45 < --z-mobile-nav: 50` 杜绝遮罩死锁；骨架屏延迟阈值统一 `150ms`；减弱动态效果以 `04-motion-design.md` §6.1 为唯一事实源并明确禁止 `0.01ms` 全局通配 | **已关闭（Closed）** |
| **M-04** | 中 | [`02-ui-ux-and-interaction.md` §2.2 L93](../../design/02-ui-ux-and-interaction.md#L93)、[§2.3 L123](../../design/02-ui-ux-and-interaction.md#L123)、[§4.1 L227–228](../../design/02-ui-ux-and-interaction.md#L227-L228)、[§10 L536, L539](../../design/02-ui-ux-and-interaction.md#L536-L539)：补齐单文件 HTML 源码与多文件 ZIP 替换 `409` 冲突处理流、桌面悬停 `+` 原位覆盖及触控端 `···`/长按新建子文档入口、纯文档根携已纳入后代（含回收站随迁后代）跨空间迁移细分提示，并同步更新验收矩阵 | **已关闭（Closed）** |
| **L-01** | 低 | [`DESIGN.md` §2.1 L188](../../../DESIGN.md#L188)、[§2.5 L259–261](../../../DESIGN.md#L259-L261)：补齐 `:root[data-scheme="system"] { color-scheme: light dark; }` 与 `<meta name="color-scheme">` / `[data-theme-switching]` 原子同步契约 | **已关闭（Closed）** |
| **L-02** | 低 | [`DESIGN.md` §2.4 L250](../../../DESIGN.md#L250)：规定共享原语入口单点归一化 `normalizeColorToken(raw)` 与 `data-color` 属性映射，消除 `blue` 与 `accent-blue` 双轨遗漏风险 | **已关闭（Closed）** |
| **L-03** | 低 | [`02-ui-ux-and-interaction.md` §1.1 L15](../../design/02-ui-ux-and-interaction.md#L15)、[§3.3 L190, L201](../../design/02-ui-ux-and-interaction.md#L190-L201)、[§8.2 L440](../../design/02-ui-ux-and-interaction.md#L440)：统一 `PublicShare`（物理表 `share_links`）与 `change_source`/`is_checkpoint` 命名；限定 `Esc` 第 6 层在桌面停靠态仅当焦点位于右侧面板内时关闭 | **已关闭（Closed）** |

### 回归与副作用复查及跨模块后续协同提示

1. **开源 `L0–L2` 纯净度回归扫描**：修订后的 `DESIGN.md` 与 `02-ui-ux-and-interaction.md` 均通过自动化扫描（`0` 处命中私有宿主或第三方专有软件标识）。
2. **无新引入矛盾**：两份目标文档内部令牌、快捷键、断点、层级、错误码与验收标准自洽，且与 `PRD-00`–`PRD-05` 及 `DESIGN-05` 后端 DDL 一致。
3. **跨模块同步备忘（非本模块阻塞项）**：`DESIGN.md` v1.1 与 `DESIGN-02` 已完成权威基线收敛；相邻设计文档 `DESIGN-01`、`DESIGN-03`、`DESIGN-04`、`DESIGN-06` 在其各自二轮修订时须同步对齐本基线（统一引用 `DESIGN.md` 布局与 `--z-backdrop: 35` 令牌、统一 `RightInspectorTab` 枚举、移除固定 `34px` `InDocLifecycleBar` 与 `0.01ms` 减弱动态通配）。

**最终门禁结论**：**`APPROVED`**（`remaining_high = 0`，`remaining_medium = 0`，准予进入 Stage-3 工程实现阶段）。
