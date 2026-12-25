# Budde Workspace 设计系统规范（`DESIGN.md`）

- **文档角色**：全仓库唯一权威视觉设计系统与语义令牌规范（Canonical Design System Specification）
- **适用范围**：Budde Workspace 开源核心（`L0`–`L2`）全部 Web 工作台、公开只读分享网关（Public Share Gateway）与渐进式网页应用（Progressive Web App, PWA）界面
- **配套设计规格**：[`docs/design/02-ui-ux-and-interaction.md`](./docs/design/02-ui-ux-and-interaction.md)（交互与状态规范）· [`docs/design/03-layout-specification.md`](./docs/design/03-layout-specification.md)（布局几何规范）· [`docs/design/04-motion-design.md`](./docs/design/04-motion-design.md)（动效规范）· [`docs/design/06-frontend-technical-spec.md`](./docs/design/06-frontend-technical-spec.md)（前端实现规格）
- **上游基线**：[`docs/prd/00-master-prd.md`](./docs/prd/00-master-prd.md) 及 `PRD-01`–`PRD-06`

---

## 1. 视觉哲学与核心约束（Visual Philosophy）

**Budde Workspace** 采用 **Precision Daylight（精密日光）** 视觉语言作为默认基线，并以完整语义令牌体系原生支持深色模式与未来多主题扩展。整体设计服务于「长时间深度阅读写作 + 高密度递归知识树导航 + 冷静审阅人工智能代理（AI Agent）修订」三类核心任务：

1. **90%+ 中性结构表面**：工作台 90% 以上的视觉面积由冷中性浅灰与纯净纸面构成，通过微弱的明度阶梯区分窗口铬壳、停靠栏、侧边目录、检视面板与正文纸面，让用户的视觉重心始终停留在文档内容与数据差异本身。
2. **单一克制品牌强调色**：全局仅保留单一冷静蓝作为主交互强调色（浅色 `#2962EB` / 深色 `#2B64EB`，悬停与焦点轮廓采用精密明度校准令牌，全面满足 AA 对比度），严格限定用于主操作按钮（CTA）、当前激活态指示线、选中底 tint、链接与键盘焦点轮廓；非核心功能绝不滥用高饱和彩色。
3. **语义色仅表达状态与域边界**：绿色（成功 / Diff 新增）、琥珀色（待复盘 / 行内批注下划线 / 警告）与红色（危险操作 / 出站策略锁定 / Diff 删除）仅用于传递明确系统状态；空间与生命周期类型标签仅允许使用受控 8 色低饱和微标体系。
4. **结构优先于装饰**：依赖精准的 `4px` 空间网格、四级墨色层级、发丝级 `1px` 边界线与表格等宽数字（Tabular Numerals）建立秩序感，拒绝廉价大投影、荧光渐变与装饰性视觉噪声。

---

## 2. 语义化设计令牌体系（Canonical Semantic CSS Tokens）

全仓库所有组件**严禁**手写硬编码十六进制色值或散落 `rgba()`，必须统一消费以下语义化自定义属性（CSS Custom Properties）。基准实现采用 CSS Color 5 `light-dark(<color>, <color>)` 函数配合 `<meta name="color-scheme">` 与显式主题覆写层，确保浅色、深色与未来自定义主题零分支逻辑切换。

> **单一令牌权威与 `light-dark()` 语法硬约束**：
> 1. 本文件第 2.1 节为全仓库唯一的 CSS 自定义属性命名与取值权威源（Single Source of Truth, SSOT）；`DESIGN-02`、`DESIGN-03`、`DESIGN-04`、`DESIGN-06` 与前端源码均须严格复用本节精确变量名，禁止另起平行别名（如 `--chrome-docbar-h`、`--h-docbar`、`--dock-rail-w` 或已废除的固定 `--h-lifecycle-bar`）。
> 2. 依据 W3C CSS Color Module Level 5 规范，`light-dark()` **仅允许接收两个 `<color>` 类型参数**；严禁将复合 `box-shadow` 字符串或非颜色值传入 `light-dark()`，以免在浏览器计算值阶段触发无效属性丢弃（Invalid At Computed-Value Time, IACVT）。

### 2.1 完整权威 CSS 令牌定义（Machine-Readable Reference）

```css
/* ============================================================================
   Budde Workspace — Canonical Semantic Design Tokens (v1.1)
   Default Theme: Precision Daylight (Light + Dark, WCAG 2.1 AA Verified)
   ============================================================================ */

:root {
  color-scheme: light dark;

  /* ── 1. Surface Hierarchy (90%+ Neutral Structure) ── */
  --bg-canvas:    light-dark(#ffffff, #15171a); /* 文档正文主纸面 */
  --bg-panel:     light-dark(#f6f7f9, #1b1e23); /* 左右停靠展开面板（248px 树 / 288px 检视器） */
  --bg-dock:      light-dark(#f0f2f5, #14161a); /* 左右 42px 停靠导轨与 26px 底部状态栏 */
  --bg-tabbar:    light-dark(#eef0f3, #111317); /* 40px 顶部多文档标签栏背景 */
  --bg-elevated:  light-dark(#ffffff, #22252b); /* 下拉菜单、弹窗、看板卡片、设置卡片、浮层 */
  --bg-subtle:    light-dark(#f7f8fa, #1d2026); /* 提示块、代码块、属性栏、表格表头、子文档卡片 */
  --bg-input:     light-dark(#e9ecf0, #121418); /* 分段控件底座、内联代码底、紧凑输入框底 */
  --bg-hover:     light-dark(rgba(31, 35, 41, 0.055), rgba(255, 255, 255, 0.065));
  --bg-active:    light-dark(rgba(41, 98, 235, 0.10), rgba(76, 136, 255, 0.17));

  /* ── 2. 4-Level Ink Hierarchy ── */
  --text-1:       light-dark(#1f2329, #eef0f4); /* 主墨色：标题、正文、激活态标签 */
  --text-2:       light-dark(#4e5969, #b0b7c3); /* 次墨色：树节点默认态、副文、工具栏按钮、正文说明 */
  --text-3:       light-dark(#76808c, #7e8694); /* 辅墨色：默认图形图标（在 dock/tabbar 上 >=3.5:1）与大字辅助标签 */
  --text-3-aa:    light-dark(#646a73, #929aa8); /* 无障碍 AA 辅墨色：须满足 >=4.5:1 的可读小字元数据 */
  --text-4:       light-dark(#b0b7c3, #58606d); /* 微弱墨色：禁用态、装饰分隔符、次要快捷键提示、占位符 */

  /* ── 3. Quiet Hairline Borders & Interactive Control Boundaries ── */
  --border:         light-dark(#e6e8ec, rgba(255, 255, 255, 0.075)); /* 装饰性结构分割线与静态容器边界 */
  --border-strong:  light-dark(#d8dce3, rgba(255, 255, 255, 0.14));  /* 浮层外框、静态卡片强调描边 */
  --border-control: light-dark(#808a97, rgba(255, 255, 255, 0.38));  /* 交互控件边界（复选框、关闭态开关、输入框外框，全表面 >=3.1:1） */

  /* ── 4. Single Disciplined Brand Accent (WCAG AA >=4.5:1 on Button Fills) ── */
  --accent:             light-dark(#2962eb, #2b64eb);
  --accent-hover:       light-dark(#1e50d0, #336cef);
  --accent-text:        light-dark(#245bdb, #7aa7ff);
  --accent-on:          #ffffff;
  --focus-ring:         light-dark(#2962eb, #4c88ff);
  --accent-soft-border: light-dark(rgba(41, 98, 235, 0.34), rgba(122, 167, 255, 0.42));

  /* ── 5. Semantic Statuses (Review, Diff, Health, Egress Lock — All >=4.5:1) ── */
  --comment-bg:        light-dark(rgba(255, 214, 102, 0.20), rgba(250, 204, 21, 0.12));
  --comment-underline: light-dark(rgba(245, 158, 11, 0.72), rgba(217, 119, 6, 0.80));

  --diff-add-bg:       light-dark(rgba(22, 163, 74, 0.09), rgba(74, 222, 128, 0.12));
  --diff-add-text:     light-dark(#166534, #86efac);
  --diff-del-bg:       light-dark(rgba(220, 38, 38, 0.08), rgba(248, 113, 113, 0.12));
  --diff-del-text:     light-dark(#991b1b, #fca5a5);

  --ok-text:           light-dark(#147236, #4ade80);
  --ok-bg:             light-dark(rgba(22, 163, 74, 0.09), rgba(74, 222, 128, 0.14));
  --warn-text:         light-dark(#a14908, #fbbf24);
  --warn-bg:           light-dark(rgba(217, 119, 6, 0.10), rgba(251, 191, 36, 0.14));
  --danger:            light-dark(#c42b23, #f87171);
  --danger-bg:         light-dark(rgba(196, 43, 35, 0.07), rgba(248, 113, 113, 0.12));
  --danger-border:     light-dark(rgba(196, 43, 35, 0.24), rgba(248, 113, 113, 0.28));

  /* ── 6. Controlled 8-Token Space & Lifecycle Palette ── */
  --tag-blue-dot:   light-dark(#2962eb, #5b93ff);
  --tag-blue-text:  light-dark(#245bdb, #8cb4ff);
  --tag-blue-bg:    light-dark(rgba(41, 98, 235, 0.10), rgba(91, 147, 255, 0.16));

  --tag-teal-dot:   light-dark(#0d9488, #2dd4bf);
  --tag-teal-text:  light-dark(#0f766e, #5eead4);
  --tag-teal-bg:    light-dark(rgba(13, 148, 136, 0.10), rgba(45, 212, 191, 0.15));

  --tag-green-dot:  light-dark(#16a34a, #4ade80);
  --tag-green-text: light-dark(#147236, #86efac);
  --tag-green-bg:   light-dark(rgba(22, 163, 74, 0.10), rgba(74, 222, 128, 0.15));

  --tag-amber-dot:  light-dark(#d97706, #fbbf24);
  --tag-amber-text: light-dark(#a14908, #fcd34d);
  --tag-amber-bg:   light-dark(rgba(217, 119, 6, 0.11), rgba(251, 191, 36, 0.15));

  --tag-orange-dot:  light-dark(#ea580c, #fb923c);
  --tag-orange-text: light-dark(#b83d0a, #fdba74);
  --tag-orange-bg:   light-dark(rgba(234, 88, 12, 0.10), rgba(251, 146, 60, 0.15));

  --tag-rose-dot:   light-dark(#e11d48, #fb7185);
  --tag-rose-text:  light-dark(#be123c, #fda4af);
  --tag-rose-bg:    light-dark(rgba(225, 29, 72, 0.09), rgba(251, 113, 133, 0.15));

  --tag-purple-dot:  light-dark(#7c3aed, #a78bfa);
  --tag-purple-text: light-dark(#6d28d9, #c4b5fd);
  --tag-purple-bg:   light-dark(rgba(124, 58, 237, 0.10), rgba(167, 139, 250, 0.16));

  --tag-slate-dot:  light-dark(#64748b, #94a3b8);
  --tag-slate-text: light-dark(#475569, #cbd5e1);
  --tag-slate-bg:   light-dark(rgba(100, 116, 139, 0.11), rgba(148, 163, 184, 0.16));

  /* ── 7. Elevation, Backdrop & Scrollbar (light-dark() strictly on <color> args) ── */
  --shadow-menu:
    0 0 0 1px light-dark(rgba(31, 35, 41, 0.06), rgba(255, 255, 255, 0.08)),
    0 8px 24px light-dark(rgba(31, 35, 41, 0.11), rgba(0, 0, 0, 0.52));
  --shadow-segment:
    0 1px 2px light-dark(rgba(0, 0, 0, 0.06), rgba(0, 0, 0, 0.32));
  --backdrop-modal: light-dark(rgba(15, 23, 42, 0.32), rgba(0, 0, 0, 0.56));
  --backdrop-drawer: light-dark(rgba(15, 23, 42, 0.28), rgba(0, 0, 0, 0.52));
  --skeleton-shimmer: light-dark(rgba(255, 255, 255, 0.55), rgba(255, 255, 255, 0.06));
  --scroll-thumb:   light-dark(rgba(31, 35, 41, 0.22), rgba(255, 255, 255, 0.24));
  --scroll-thumb-hover: light-dark(rgba(31, 35, 41, 0.38), rgba(255, 255, 255, 0.40));

  /* ── 8. Typography ── */
  --font-sans: "Inter", "Noto Sans SC", -apple-system, BlinkMacSystemFont, "PingFang SC", sans-serif;
  --font-mono: "JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, monospace;

  /* ── 9. Spacing Grid (4px Base) ── */
  --sp-0-5: 2px;
  --sp-1:   4px;
  --sp-1-5: 6px;
  --sp-2:   8px;
  --sp-2-5: 10px;
  --sp-3:   12px;
  --sp-3-5: 14px;
  --sp-4:   16px;
  --sp-5:   20px;
  --sp-6:   24px;
  --sp-7:   28px;
  --sp-8:   32px;
  --sp-9:   36px;
  --sp-12:  48px;

  /* ── 10. Border Radius Scale ── */
  --r-xs:   4px;
  --r-sm:   6px;
  --r-md:   8px;
  --r-tab:  7px 7px 0 0;
  --r-full: 999px;

  /* ── 11. Converged Workbench Chrome Constants (Canonical Single Naming Source) ── */
  --w-dock-rail:          42px;
  --h-tabbar:             40px;
  --w-left-panel:         248px;
  --w-left-panel-min:     200px;
  --w-left-panel-max:     360px;
  --h-doc-bar:            38px;
  --h-doc-bar-mobile:     44px;
  --w-right-panel:        288px; /* v1 固定宽 288px；以下 min/max 仅保留给 v2 扩展 */
  --w-right-panel-min:    260px;
  --w-right-panel-max:    420px;
  --h-status-bar:         26px;
  --h-mobile-header:      44px;
  --h-mobile-nav:         52px;
  --w-mobile-drawer:      272px;
  --w-mobile-right-drawer: 300px;
  --w-doc-stage:          800px;
  --w-doc-stage-wide:     1160px;
  --w-page-frame:         1040px;

  /* ── 12. Z-Index Stacking Scale (Backdrop strictly < Drawers) ── */
  --z-base:         0;
  --z-sticky:       10;
  --z-resizer:      20;
  --z-dock:         25;
  --z-mobile-nav:   30;
  --z-backdrop:     35;
  --z-drawer-right: 40;
  --z-drawer-left:  45;
  --z-dropdown:     60;
  --z-floating:     70;
  --z-toast:        90;
}

/* Explicit Scheme Overrides (must stay atomically synced with <meta name="color-scheme">) */
:root[data-scheme="system"] { color-scheme: light dark; }
:root[data-scheme="light"]  { color-scheme: light; }
:root[data-scheme="dark"]   { color-scheme: dark; }
```

### 2.2 表面、墨色与状态令牌对照表（Human-Readable Spec）

| 令牌名 | 浅色值（Light） | 深色值（Dark） | 核心语义与使用边界 |
| :--- | :--- | :--- | :--- |
| `--bg-canvas` | `#FFFFFF` | `#15171A` | 主文档编辑与阅读纸面、激活态文档标签底色 |
| `--bg-panel` | `#F6F7F9` | `#1B1E23` | `248px` 左侧单空间文档树与 `288px` 右侧检视面板 |
| `--bg-dock` | `#F0F2F5` | `#14161A` | 左右对称 `42px` 停靠导轨、`26px` 底部状态栏、左上角品牌角标区 |
| `--bg-tabbar` | `#EEF0F3` | `#111317` | `40px` 顶部多文档标签栏背景（最深/最冷的顶层窗口铬壳） |
| `--bg-elevated` | `#FFFFFF` | `#22252B` | 悬浮菜单、`<dialog>` 模态框、看板卡片、设置卡片、右侧面板内嵌信息卡 |
| `--bg-subtle` | `#F7F8FA` | `#1D2026` | 提示块（Callout）、代码块、属性栏、子文档卡片、未读动态行、表头 |
| `--bg-input` | `#E9ECF0` | `#121418` | 分段控件底槽、行内代码底、搜索与捕获输入框底 |
| `--bg-hover` | `rgba(31,35,41,0.055)` | `rgba(255,255,255,0.065)` | 全部列表行、按钮、标签页与菜单项的通用悬停态 |
| `--bg-active` | `rgba(41,98,235,0.10)` | `rgba(76,136,255,0.17)` | 树选中节点、导轨激活按钮、Diff 横幅、筛选激活胶囊 |
| `--text-1` | `#1F2329` | `#EEF0F4` | 正文与标题主墨色（相对 `--bg-canvas` 精确对比度 Light `15.78:1` / Dark `15.74:1`） |
| `--text-2` | `#4E5969` | `#B0B7C3` | 次级墨色（相对 `--bg-canvas` 精确对比度 Light `7.10:1` / Dark `8.90:1`） |
| `--text-3` | `#76808C` | `#7E8694` | 辅助图形图标默认色（在 `--bg-dock` / `--bg-tabbar` / `--bg-canvas` 上 Light `3.51:1`–`4.01:1` / Dark `4.19:1`–`4.94:1`，全部满足 `>= 3.0:1`；见 2.3 使用边界） |
| `--text-3-aa` | `#646A73` | `#929AA8` | 需严格满足网页内容无障碍指南（Web Content Accessibility Guidelines, WCAG）2.1 AA `>= 4.5:1` 的可读元数据与辅助文案（相对 `--bg-canvas` Light `5.45:1` / Dark `6.34:1`，全表面均 `>= 4.78:1`） |
| `--text-4` | `#B0B7C3` | `#58606D` | 仅用于禁用态、装饰分隔点、次要 `<kbd>` 键帽与非关键占位符 |
| `--border` | `#E6E8EC` | `rgba(255,255,255,0.075)` | 装饰性面板分割线、静态卡片边框、表格分割线、树缩进垂直引导线 |
| `--border-strong` | `#D8DCE3` | `rgba(255,255,255,0.14)` | 浮层外框、静态卡片强调轮廓 |
| `--border-control` | `#808A97` | `rgba(255,255,255,0.38)` | 交互控件边界：复选框、关闭态开关、表单输入框与描边按钮边框（全表面 Light `3.12:1`–`3.50:1` / Dark `3.46:1`–`3.58:1`，严格满足 WCAG 1.4.11 `>= 3.0:1`） |
| `--accent` / `--accent-hover` | `#2962EB` / `#1E50D0` | `#2B64EB` / `#336CEF` | 主按钮底色与悬停底色、激活导轨 `2.5px` 竖条、开关开启态（与 `--accent-on #FFFFFF` 对比度 Light `5.20:1` / `6.74:1`，Dark `5.09:1` / `4.63:1`，全部满足 `>= 4.5:1`） |
| `--focus-ring` | `#2962EB` | `#4C88FF` | 全局 `:focus-visible` 键盘焦点轮廓（相对 `--bg-canvas` / `--bg-elevated` Light `>= 4.63:1` / Dark `>= 4.59:1`） |
| `--accent-text` | `#245BDB` | `#7AA7FF` | 强调色文字、双向链接文字、激活态树行文字（相对 `--bg-canvas` 精确对比度 Light `5.84:1` / Dark `7.52:1`，相对 `--bg-panel` / `--bg-elevated` 均 `>= 5.45:1`） |
| `--comment-bg` / `--comment-underline` | `rgba(255,214,102,0.20)` / `rgba(245,158,11,0.72)` | `rgba(250,204,21,0.12)` / `rgba(217,119,6,0.80)` | 行内评论与 AI 审阅锚点高亮底色与 `1.5px` 底部标线 |
| `--diff-add-*` / `--diff-del-*` | `#166534` / `#991B1B` | `#86EFAC` / `#FCA5A5` | 行级 Diff 新增行与删除行文字及低饱和语义底色（Light `6.46:1` / `7.35:1`；Dark `10.10:1` / `8.02:1`） |
| `--ok-text` / `--warn-text` / `--danger` | `#147236` / `#A14908` / `#C42B23` | `#4ADE80` / `#FBBF24` / `#F87171` | 同步健康、待复盘超期警示、出站策略锁定与危险撤销确认（在各自语义半透明底叠加 `--bg-panel` / `--bg-elevated` 上全部实测 `>= 4.65:1`） |

### 2.3 四级墨色与边界无障碍使用规范（WCAG 2.1 AA Compliance Rule）

- **强制 `>= 4.5:1` 文本对比度场景**：正文、标题、主/次按钮标签（含 `--accent-on` 置于 `--accent` 与 `--accent-hover` 之上）、表单标签、错误提示、状态栏文字、出站策略锁定说明（`.policy-block`）、冲突横幅与全部核心可读元数据，必须使用 `--text-1`、`--text-2`、`--text-3-aa` 或具备 AA 对比度的语义文字令牌（`--accent-text`、`--ok-text`、`--warn-text`、`--danger`、`--diff-add-text`、`--diff-del-text`）。
- **`--text-3` 使用边界**：仅用于图形图标默认色（满足非文本 UI 组件 `>= 3.0:1` 对比度：在 `--bg-dock` / `--bg-tabbar` 上 Light `>= 3.51:1` / Dark `>= 4.19:1`）或字号 `>= 18px` / `14px bold` 的次要标签；在 `11.5px–13px` 的重要可读说明文本中必须使用 `--text-3-aa` 或 `--text-2`。
- **交互控件边界与装饰分割线分治**：`--border` 与 `--border-strong` 仅用于面板分隔线、树引导线、静态卡片轮廓等非交互结构边界；凡承担视觉识别职责的交互式表单控件外框（复选框未选框、关闭态开关轨道、输入框边框、可点击描边按钮边框）**必须使用 `--border-control`**（全表面 `>= 3.12:1`，满足 WCAG 1.4.11 非文本对比度要求）。
- **`--text-4` 使用边界**：仅限 `disabled` 不可用控件（WCAG 1.4.3 豁免）、纯装饰性分隔符（如 `·`、`/`）、次要快捷键提示 `<kbd>` 及占位符，绝不用于承载必须阅读的状态结论。

### 2.4 受控 8 色语义色板映射与单点归一化（对齐 `PRD-01` & `PRD-03`）

`Space.icon.color_token`（`PRD-01` 采用短名 `blue`..`slate`）、`ItemType.color_token` 与 `LifecycleStage.color_token`（`PRD-03` / `DESIGN-05` 采用带前缀名 `accent-blue`..`accent-slate`）严格限定为以下 8 组受控枚举（禁止用户自由输入任意十六进制色值）：

| 规范短名（前端归一化输出） | 后端兼容枚举（`PRD-01` / `PRD-03`） | CSS 令牌前缀 | 浅色圆点 / 文字（在 `--tag-*-bg` 叠 `--bg-panel` 上均 `>= 4.5:1`） | 深色圆点 / 文字（在 `--tag-*-bg` 叠 `--bg-elevated` 上均 `>= 5.7:1`） | 使用原则 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `blue` | `blue` / `accent-blue` | `--tag-blue-*` | `#2962EB` / `#245BDB` | `#5B93FF` / `#8CB4FF` | 默认空间标识、研究与写作类型 |
| `teal` | `teal` / `accent-teal` | `--tag-teal-*` | `#0D9488` / `#0F766E` | `#2DD4BF` / `#5EEAD4` | 项目与构建类型、技术架构域 |
| `green` | `green` / `accent-green` | `--tag-green-*` | `#16A34A` / `#147236` | `#4ADE80` / `#86EFAC` | 验证通过阶段、健康完成态 |
| `amber` | `amber` / `accent-amber` | `--tag-amber-*` | `#D97706` / `#A14908` | `#FBBF24` / `#FCD34D` | 事务与跟进、待复盘提醒 |
| `orange` | `orange` / `accent-orange` | `--tag-orange-*` | `#EA580C` / `#B83D0A` | `#FB923C` / `#FDBA74` | 需关注阶段、实验性域 |
| `rose` | `rose` / `accent-rose` | `--tag-rose-*` | `#E11D48` / `#BE123C` | `#FB7185` / `#FDA4AF` | 事故复盘、高优先级标记 |
| `purple` | `purple` / `accent-purple` | `--tag-purple-*` | `#7C3AED` / `#6D28D9` | `#A78BFA` / `#C4B5FD` | 创意与探索域、扩展分类 |
| `slate` | `slate` / `accent-slate` | `--tag-slate-*` | `#64748B` / `#475569` | `#94A3B8` / `#CBD5E1` | 归档、通用备忘、中性分组 |

- **前端单点归一化契约**：所有共享展示原语（`<ColorDot>`、`<TagPill>`、`<StageCapsule>`）必须在入口调用统一函数 `normalizeColorToken(raw: string): CanonicalColorToken`（剥离可选 `accent-` 前缀并校验白名单，非法值回退至 `'slate'`），渲染时统一挂载属性 `data-color="blue" | ... | "slate"` 并通过属性选择器绑定对应 `--tag-<color>-*` 令牌，彻底消除跨模块枚举格式差异导致的丢色风险。

> **克制呈现约束**：上述 8 色仅以 `6px–8px` 色点（`.sp-dot` / `.tree-lc-dot`）或低饱和度 `10%–16%` 透明底微胶囊呈现，严禁铺满整张卡片背景或使用高饱和实心色块。

### 2.5 未来多主题扩展契约（Future Theme-Override Contract）

为了保证后续引入新主题（例如暖纸阅读主题 `warm-paper`、高对比度主题 `high-contrast` 或社区主题包）时无需修改任何业务组件 CSS，规定以下覆写契约：

1. **属性挂载点与原子同步**：根元素 `<html>` 承载两个正交属性：
   - `data-scheme="system | light | dark"`：控制亮暗极性与 CSS `color-scheme`；用户切换外观（含从手动 `dark`/`light` 切回 `system`）时，主题切换器必须**原子同步更新** `document.documentElement.dataset.scheme` 与 `<meta name="color-scheme">`（`system -> "light dark"`、`light -> "light"`、`dark -> "dark"`），并在切换当帧挂载 `[data-theme-switching]` 守卫（见 `04-motion-design.md` §3.4）防止多组件异步过渡混色；
   - `data-theme="daylight | <theme-id>"`：控制主题色板覆写层（缺省为 `daylight`）。
2. **首屏零闪烁（Zero-FOUC）初始化**：在 `<head>` 同步内联脚本于首帧渲染前读取本地偏好并原子写入 `<meta name="color-scheme">` 与 `document.documentElement.dataset.scheme / dataset.theme`。
3. **主题包覆写范围**：自定义主题仅允许覆写第 2.1 节第 1–7 组颜色、投影与滚动条令牌，**禁止**覆写第 9–12 组的布局尺寸与层级常量（如 `42px` / `40px` / `248px` / `38px` / `288px` / `26px` 与 `--z-*`），以保障布局几何、层级秩序与键盘/触控热区稳定不变形。
4. **对比度准入门禁**：任何新增主题包必须通过自动化对比度测试：`--text-1` / `--text-2` / `--text-3-aa` / `--accent-text` 及所有语义文字在对应底色混合态上全部 `>= 4.5:1`，`--accent-on` 在 `--accent` 与 `--accent-hover` 上 `>= 4.5:1`，`--text-3`、`--border-control` 与 `--focus-ring` 相对承载表面 `>= 3.0:1`。

---

## 3. 排版与字阶规范（Typography & Scale）

### 3.1 字体栈与渲染基线

- **无衬线界面与正文栈（`--font-sans`）**：`"Inter", "Noto Sans SC", -apple-system, BlinkMacSystemFont, "PingFang SC", sans-serif`
- **等宽代码与数据栈（`--font-mono`）**：`"JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, monospace`
- **抗锯齿与排版细节**：
  - 根容器启用 `-webkit-font-smoothing: antialiased`，严禁对小字号正文施加非整数缩放或模糊滤镜，确保 Windows 高分屏与非高分屏均无锯齿发虚；
  - 文档主标题使用 `text-wrap: balance`，正文段落使用 `text-wrap: pretty`，减少孤立尾字；
  - 中英文及数字混排保持自然字距，不强行注入空格字符篡改 Markdown 原文。

### 3.2 字阶矩阵（Type Scale）

| 角色层级 | 字号 | 字重 | 行高 | 字距 | 字体栈 | 典型应用场景 |
| :--- | :---: | :---: | :---: | :---: | :--- | :--- |
| **文档主标题（Doc H1）** | `30px` | `700` | `1.30` | `-0.02em` | `--font-sans` | 可编辑文档主标题（`.doc-h1`） |
| **KPI 大数字** | `22px` | `600` | `1.25` | `-0.01em` | `--font-sans` (`tnum`) | HTML 产物指标卡片主数值 |
| **工作台页标题（Page H1）** | `21px` | `600` | `1.30` | `-0.02em` | `--font-sans` | 首页、Agent Inbox、生命周期工作台、设置页标题 |
| **文档二级标题（Doc H2）** | `19px` | `600` | `1.40` | `-0.01em` | `--font-sans` | Markdown 二级章节标题 |
| **文档三级标题 / 卡片标题** | `16px` | `600` | `1.45` | `-0.005em` | `--font-sans` | Markdown 三级标题、设置区块标题、产物头部标题 |
| **文档正文（Prose Body）** | `15px` | `400` | `1.80` | `0` | `--font-sans` | `Edit` / 阅读态正文段落与列表（高可读宽松行距） |
| **UI 标准文本** | `14px` | `400` / `500` | `1.60` | `0` | `--font-sans` | 提示块正文、命令面板输入、列表行标题、全局默认基准 |
| **紧凑导航与正文代码** | `13px` | `400` / `500` / `600` | `1.50`–`1.70` | `0` | `--font-sans` / `--font-mono` | 递归树节点、源码编辑器、子文档卡片标题、表格正文 |
| **紧凑控件与工具栏** | `12.5px` | `400` / `500` | `1.45` | `0` | `--font-sans` / `--font-mono` | 文档标签页、面包屑、下拉菜单项、Diff 代码行、批注正文 |
| **按钮与元数据** | `12px` | `400` / `500` | `1.40` | `0` | `--font-sans` / `--font-mono` | 主/次按钮、属性键值对、表头、分享配置行、ULID 截断展示 |
| **状态栏与微标** | `11.5px` | `400` / `500` | `1.35` | `0` | `--font-sans` / `--font-mono` | `26px` 底部状态栏、分段模式切换器、安静标签、时间提示 |
| **微计数与键帽** | `10.5px`–`11px` | `500` / `600` | `1.20` | `0` | `--font-mono` | 树子节点计数、快捷键 `<kbd>`、看板顶栏版本号 |
| **导轨未读角标** | `9.5px` | `600` | `1.00` | `0` | `--font-sans` (`tnum`) | `42px` 导轨图标右上角未读数字角标（`min-width: 14px; height: 14px`） |

### 3.3 等宽数字（`tabular-nums`）强制适用范围

所有可动态变化或纵向对齐的数值必须应用 `.tnum`（`font-variant-numeric: tabular-nums`），杜绝数据刷新或列对齐时的水平抖动：
- 修订版本号（`v7` / `r14`）、Diff 增删行统计（`+42 / -7`）；
- 文档树子节点计数、生命周期视图计数、看板列计数、导轨角标数字；
- 底部状态栏字数统计、分享浏览次数、同步对象数、表格时间戳与延迟指标。

---

## 4. 空间网格、布局度量与圆角体系（Spacing, Metrics & Radius）

### 4.1 `4px` 基础空间网格

所有内边距、外边距与控件间距均以 `4px` 为基准模数（微调允许 `2px` 步进）：
- **微间距（`2px`–`6px`）**：标签页间隙 `2px`、分段控件内槽 `2px`、导轨按钮间隙 `4px`、图标与文字间距 `6px`。
- **紧凑控件间距（`8px`–`12px`）**：树面板内边距 `6px 8px 16px`、按钮水平内边距 `10px–11px`、看板卡片间距 `8px`、工具栏区块间距 `10px`、底部状态栏项间距 `12px`。
- **内容区留白（`14px`–`36px`）**：右侧检视面板内边距 `14px`、设置卡片内边距 `20px`、非文档页框架内边距 `28px 36px 72px`、文档编辑纸面内边距 `34px 52px 84px`（窄屏移动端 `<= 768px` 收敛为 `20px 16px 72px`）。

### 4.2 收敛工作台核心几何与四档闭合响应式断点（对齐 `DESIGN-03` §6.1）

| 区域 | 桌面宽屏 / 标准（`>= 1280px`） | 紧凑桌面（`1024px–1279px`） | 平板（`769px–1023px`） | 移动端 PWA（`<= 768px`） |
| :--- | :--- | :--- | :--- | :--- |
| **顶部标签栏** | 高 `40px`（标签高 `33px`，宽 `96px–210px`） | 同桌面端 | 同桌面端（标签横向滑动） | 顶栏高 `44px`（目录开关 + 文档标题/标签选择器 + 检索 + 检视器触发键 + 更多） |
| **对称左右停靠导轨** | 左右各固定宽 `42px`（按钮 `32×32px`） | 左右各固定宽 `42px` | 左右各固定宽 `42px` | 隐藏（核心视图迁入 `52px` 4-Tab 底部导航，工具入口迁入顶栏与左抽屉底栏） |
| **左侧单空间递归树** | 停靠态默认宽 `248px`（可调 `200px–360px`，行高 `30px`） | 停靠态默认宽 `248px`（可折叠） | 覆层抽屉（`left: 42px; width: 264px`，与右抽屉互斥） | 左侧滑覆层抽屉（`width: min(272px, 82dvw)`，底部承载外观/回收站/设置） |
| **紧凑文档工具栏** | 单行高 `38px`（零二层工具栏叠加） | 单行高 `38px`（画布 `< 960px` 中区格式折叠） | 单行高 `38px`（格式自动折叠） | 单行高 `44px`（保障 `>= 44×44px` 触控热区，保留精简面包屑 + 模式分段切换） |
| **右侧按需检视面板** | 停靠态默认收起 `0px`；展开固定 `288px`（v1 不设右侧调宽手柄） | 展开时转为右侧固定覆层（`right: 42px; width: 288px`，不推挤画布） | 覆层抽屉（`right: 42px; width: 288px`，与左抽屉互斥） | 右侧滑覆层抽屉（全高 `inset-block: 0`，`width: min(300px, 86dvw)`，顶部内嵌页签切换器） |
| **底部状态栏 / 导航** | 底部状态栏高 `26px` | 底部状态栏高 `26px` | 底部状态栏高 `26px`（隐藏次要字数项） | 状态栏隐藏，替换为 `52px + env(safe-area-inset-bottom)` 4-Tab 底部导航栏（关闭生命周期时第 4 槽回退为「设置」保持 4 槽均衡） |

### 4.3 圆角梯度（Border-Radius Scale）

| 令牌 | 数值 | 严格适用组件 |
| :--- | :---: | :--- |
| `--r-xs` | `4px` | 分段控件激活项、行内代码、标签关闭按钮、任务复选框、安静小标签、树折叠按钮、`<kbd>` 键帽 |
| `--r-sm` | `6px` | 全部常规按钮（`.btn-primary` / `.btn-outline`）、导轨按钮、输入框、提示块、代码块、子文档卡片、看板内卡片、Toast、品牌角标 |
| `--r-tab` | `7px 7px 0 0` | 顶部多文档标签页（与底部主画布无缝衔接） |
| `--r-md` | `8px` | 下拉菜单、斜杠命令面板、原生 `<dialog>` 模态框、HTML 产物外框、看板列容器、表格容器、设置卡片、空间卡片 |
| `--r-full` | `999px` | 导轨未读角标、状态开关（Toggle Switch）、在线状态圆点、滚动条滑块、状态徽章（如 `达标`） |

---

## 5. 深度、层级与阴影策略（Depth & Elevation Strategy）

Budde Workspace 拒绝无节制的卡片投影堆叠，采用**三层递进深度模型**：

1. **Level 0 — 色调微差（Whisper Surface Tint）**：通过 `--bg-tabbar` → `--bg-dock` → `--bg-panel` → `--bg-canvas` 的 2%–5% 明度梯度自然区隔固定工作台分区，零阴影。
2. **Level 1 — 发丝级边界（Hairline `1px` Border）**：文档内代码块、子文档卡片、看板卡片、右侧检视器内卡片与设置面板仅使用 `1px solid var(--border)`（悬停或强调时过渡至 `var(--border-strong)`），保持平面印刷级锐利感。
3. **Level 2 — 分层浮层投影（Layered Menu Shadow）**：仅悬浮于主工作区之上的瞬态层（下拉菜单、斜杠菜单、命令面板、模态对话框、中屏/移动端覆层抽屉）使用 `--shadow-menu`（内层 `1px` 低透明描边 + 外层柔和扩散阴影），配合 `--backdrop-modal` 轻量背景遮罩（`backdrop-filter: blur(2px)`）。

### Z-Index 分层注册表（权威层级令牌，严格防遮罩穿透死锁）

> **强制层级不变量**：移动端底栏（`--z-mobile-nav: 30`）与所有覆层抽屉背景遮罩（`--z-backdrop: 35`）必须**严格低于**右覆层抽屉（`--z-drawer-right: 40`）与左覆层抽屉（`--z-drawer-left: 45`），杜绝遮罩盖住抽屉导致的点击拦截死锁，并确保移动端全高模态抽屉正确覆盖底栏（配合 `inert` 隔离）。

| 层级名称 | CSS 变量令牌 | `z-index` / 层 | 适用元素 |
| :--- | :--- | :---: | :--- |
| 基础画布层 | `--z-base` | `0` | 主画布正文、编辑块、卡片 |
| 局部粘性层 | `--z-sticky` | `10` | 聚焦子树返回条、数据表吸顶表头、设置页粘性侧栏 |
| 面板分隔手柄 | `--z-resizer` | `20` | 左侧停靠面板调宽手柄（`.pane-resizer`）、Split 中线手柄 |
| 停靠导轨与固定铬壳 | `--z-dock` | `25` | 左右 `42px` 停靠导轨、顶栏 `40px`、底部状态栏 `26px` |
| 移动端底部导航 | `--z-mobile-nav` | `30` | `<= 768px` 移动端 `52px` 4-Tab 底部导航栏（严格 `< --z-backdrop: 35`） |
| 覆层抽屉遮罩 | `--z-backdrop` | `35` | `<= 1279px` / 平板 / 移动端覆层抽屉点击关闭遮罩（严格 `< 40`） |
| 右侧覆层抽屉 | `--z-drawer-right` | `40` | `<= 1279px` / 移动端全高覆层态 `right-panel` |
| 左侧覆层抽屉 | `--z-drawer-left` | `45` | `<= 1023px` / 移动端全高覆层态 `left-panel` |
| 降级下拉菜单层 | `--z-dropdown` | `60` | 不支持原生 `popover` 时的降级空间切换、新建与更多菜单 |
| 降级编辑上下文浮层 | `--z-floating` | `70` | 降级 `/` 斜杠命令面板、选区浮动格式栏、双向链接补全 |
| 全局反馈 Toast | `--z-toast` | `90` | 底部居中非阻塞轻提示（`.pro-toast`，桌面 `bottom: 38px` / 移动 `bottom: calc(64px + env(safe-area-inset-bottom))`） |
| 原生 Top-Layer | **Native Top Layer** | **`popover` / `<dialog>`** | 原生 `popover="auto"\|"manual"` 菜单与 `<dialog>.showModal()` 命令面板、冲突解决弹窗、原子迁移弹窗、空间删除确认框 |

---

## 6. 图标与核心原语规范（Iconography & Core Primitives）

### 6.1 统一 `1.65px` 描边 SVG 图标契约

全站图标遵循统一几何线框规范（对齐 Lucide / 商业精密文档产品工艺标准），禁止混用不同风格图标库或未经对齐的位图图标：

- **标准画布与属性**：`viewBox="0 0 24 24"`、`fill="none"`、`stroke="currentColor"`、`stroke-linecap="round"`、`stroke-linejoin="round"`。
- **描边宽度规范**：
  - 标准结构与功能图标：`stroke-width="1.65"`（如 `book`、`fileText`、`fileCode`、`sidebar`、`inbox`、`kanban`、`share`、`history`、`comment`、`shield`、`lock`、`settings`、`database`、`key`、`sliders`）；
  - 微小指示与线性编辑图标（光学补偿）：`stroke-width="1.7"`–`"1.8"`（如 `search`、`plus`、`chevronRight`、`chevronDown`、`x`、`more`、`undo`、`redo`、`toc`、`link`、`externalLink`）；
  - 极高辨识度勾选与粗体图标：`stroke-width="2.0"`–`"2.1"`（`check`、`bold`）；
  - 拖拽手柄（`drag`）：6 点实心圆点矩阵（`r="1.4"`, `fill="currentColor"`）。
- **5 档光学尺寸**：

| 类名 | 渲染尺寸 | 典型位置 |
| :--- | :---: | :--- |
| `.ic-xxs` | `12×12px` | 树折叠箭头、标签关闭 `×`、任务复选框对勾、状态栏微图标、行内小按钮图标 |
| `.ic-xs` | `14×14px` | 文档工具栏按钮、树悬停 `+`、面包屑收藏星标、顶部搜索框图标、主按钮前缀图标 |
| `.ic-sm` | `15×15px` | 左右 `42px` 导轨图标、文档树节点类型图标、下拉菜单图标、子文档卡片图标 |
| `.ic` | `16×16px` | 标准默认尺寸、弹窗标题前缀、表单字段图标 |
| `.ic-lg` | `22×22px` | 右侧面板空状态插图图标、大尺寸引导图标 |

- **语义清晰约束**：所有装饰性图标包裹于 `aria-hidden="true"` 容器内；纯图标按钮必须具备显式 `aria-label` 与悬停 `title`（及快捷键提示）。

### 6.2 核心交互原语状态契约

| 原语组件 | 高度 / 尺寸 | 关键交互状态规范 |
| :--- | :--- | :--- |
| **主按钮（`.btn-primary`）** | `26px`（工具栏）/ `32px`（表单全宽） | 背景 `--accent`、文字 `--accent-on`；悬停 `--accent-hover`；按压 `scale(0.98)`；锁定态（`.is-locked`）转为 `--bg-elevated` + `1px solid var(--border)` + `--text-3-aa` 与锁图标，点击仍可展开说明原因 |
| **次按钮（`.btn-outline` / `.btn-subtle-sm`）** | `28px`（微按钮 `26px`） | 描边使用 `1px solid var(--border-control)` 保障控件边界对比度；禁用态 `opacity: 0.45; cursor: not-allowed` 且移除悬停变色 |
| **危险按钮（`.btn-danger-outline`）** | `32px` | 红字 `--danger` + `--danger-bg` + `1px solid var(--danger-border)`；用于停止分享（立即 `410`）、删除节点/空间等高危动作 |
| **分段控件（`.mode-switch`）** | 外框 `28px` / 项高 `22px` | 互斥模式必用单一分段控件（`编辑 \| 分栏 \| 源码`、`预览 \| 源码`），严禁并排放置易混淆双按钮；激活项底色 `--bg-elevated` + `--shadow-segment` |
| **状态开关（`.toggle-switch`）** | `34×19px`（滑块 `15×15px`） | 必须声明 `role="switch"` 与 `aria-checked`；关闭态轨道使用 `--border-control`（`>= 3.1:1`），开启态使用 `--accent`，滑块仅动画 `transform: translateX(15px)` |
| **选择器与下拉菜单** | 行高 `30px`（双行空间项 `44px`） | 统一使用自定义主题化 `.dropdown-panel`（`role="menu"` / `role="listbox"`），支持键盘 `↑`/`↓`/`Enter`/`Esc` 与点击外部关闭 |
| **统一键盘焦点环** | `2px solid var(--focus-ring)` | 全局统一仅在 `:focus-visible` 生效，`outline-offset: 1px`；鼠标点击不残留杂乱焦点框 |

---

## 7. 显式反模式红线（Explicit Anti-Patterns）

任何界面实现、组件库扩展或 PR 审查若触犯以下任一条，**一律打回整改**：

1. **禁止彩虹高饱和胶囊与廉价看板色块**：严禁为标签、类型、阶段或空间使用高饱和荧光实心背景，或允许用户自由输入任意十六进制颜色破坏双主题对比度。
2. **禁止裸露未经定制的浏览器原生 `<select>` 表单控件**：所有空间选择、阶段切换、类型映射、筛选排序与有效期选择均须使用符合本规范语义令牌的自定义下拉组件或分段控件。
3. **禁止双重焦点框叠加**：严禁在自定义焦点边框（如 `box-shadow` / `border-color`）之外同时残留浏览器默认 `outline`；统一通过 `:focus-visible` 呈现唯一清晰的 `2px solid var(--focus-ring)` 焦点轮廓。
4. **禁止装饰性 AI 星星图标、霓虹渐变与营销口号**：Agent 身份统一采用克制的 `bot` 线框图标与命名令牌前缀（如 `bdw_mcp_7k9x`），禁止使用闪烁星星、紫粉发光边框、脉冲炫光或“AI 赋能”类装饰文案。
5. **禁止双层堆叠文档顶栏**：`38px` 紧凑文档栏为画布上方唯一工具条；未纳入生命周期的纯文档在正上方与文档头部绝不渲染任何生命周期控件（额外高度严格 `0px`）；已纳入节点的紧凑属性信息收敛于 `38px` 顶栏单胶囊与文档头部可滚动内联属性条，绝不新增第二条常驻固定顶栏。
6. **禁止在操作区堆砌大段说明文字**：按钮、菜单与设置行仅保留领域通行简短标签；详细解释收纳至悬停 Tooltip、`info` 图标或展开确认弹窗中。
7. **禁止嵌套双滚动条与边缘裁切**：工作区壳层根容器 `overflow: hidden`，仅各内容独立列（`.tree-scroll`、`.workspace-main`、`.right-panel-body`）内部滚动；边缘按钮悬停微动效不得导致父容器裁切或撑出横向滚动条。
8. **禁止散落硬编码色值与无障碍空白节点**：组件样式中禁止直接出现裸 `#hex` / `rgb()`（令牌定义文件除外）；所有纯图标交互按钮必须提供 `aria-label`，禁止屏幕阅读器读出空按钮。

---

## 8. 自动化校验与验收门禁（Verification Gate）

设计系统在 CI 与发版前须通过以下四项可验证检查：

| 检查项 | 校验方式 | 通过标准 |
| :--- | :--- | :--- |
| **令牌纯粹性与 CSS 语法静态检查** | 扫描前端源码 CSS / TSX 中非令牌文件内的裸色值、未注册 `var(--*)` 引用及 `light-dark()` 参数类型 | `0` 处未注册令牌或硬编码色值；`0` 处将非 `<color>` 值传入 `light-dark()`；Chromium/Firefox/Safari 实测 `getComputedStyle(el).boxShadow !== "none"` |
| **双主题 WCAG AA 对比度核验** | 自动化脚本计算 `light` 与 `dark`（及所有扩展主题）下全部文字/表面与半透明混合态的相对亮度比 | 主/次/AA 辅墨色、`--accent-on` 置于 `--accent`/`--accent-hover`、全部语义与 8 色标签文字对比度 `>= 4.5:1`；`--text-3` 图标、`--border-control` 交互控件边界与 `--focus-ring` 对比度 `>= 3.0:1`（`--border` / `--border-strong` 仅限纯装饰分割线） |
| **原生控件与焦点框审计** | 代码审查与无头浏览器 Tab 键遍历检测 | `0` 个裸 `<select>`；每次 Tab 聚焦仅呈现单一 `2px` `--focus-ring` 轮廓 |
| **四档视口真实视觉与层级核验** | 在 `1440×900`（桌面）、`1200×800`（紧凑桌面）、`900×1024`（平板）与 `390×844`（移动端 PWA）双主题下实测截图与交互 | 无文字折行重叠、无嵌套双滚动条、抽屉遮罩永不覆盖活跃抽屉、底部 Toast 不遮挡核心操作按钮、移动端核心触控目标 `>= 44×44px` |
