# 板块二：双模编辑器与交互式 HTML 产物 PRD（02-dual-mode-editor-and-artifacts）

| 属性 | 说明 |
| :--- | :--- |
| **文档编号** | `PRD-02` |
| **所属产品** | Budde Workspace |
| **覆盖范围** | 双模内核驱动的三视图无损 Markdown 编辑器、块级交互与不可变修订检查点、媒体内容寻址去重与跨空间迁移、一等公民交互式 HTML 产物与纵深沙箱隔离 |
| **所属分层** | `L0` 核心知识体验（Markdown 编辑器、媒体存储、HTML 产物节点与隔离渲染）+ `L1/L2` 协同契约（MCP 修订并发、Space 出口策略联动、无锁死导出） |
| **关联模块** | [`00-master-prd.md`](./00-master-prd.md) · [`01-workspace-and-node-core.md`](./01-workspace-and-node-core.md) · [`03-lifecycle-management.md`](./03-lifecycle-management.md) · [`04-ai-native-and-mcp.md`](./04-ai-native-and-mcp.md) · [`05-sharing-and-external-publishing.md`](./05-sharing-and-external-publishing.md) · [`06-storage-sync-and-portability.md`](./06-storage-sync-and-portability.md) |

---

## 1. 文档定位与核心设计目标

### 1.1 定位与核心不变量

本模块定义 **Budde Workspace** 中用户直接消费与创作内容的主画布能力，覆盖 `L0` 仅有的两类一等公民内容节点：`kind = markdown` 的标准 Markdown 文档与 `kind = html_artifact` 的交互式 HTML 产物（HTML Artifact）。其中 Markdown 编辑器采用**双模编辑内核**（所见即所得富文本模型 + 纯文本源码模型）驱动**三种平等编辑视图**（`Edit | Split | Source`）。本模块严格遵循以下系统级不变量：

1. **标准 Markdown 单一事实来源（Single Source of Truth, SSOT）**：Markdown 文档的持久存储格式为纯 UTF-8 文本（入库边界统一为 `LF` 换行符），不引入任何专有 JSON 块数据库或闭源文档格式；所有所见即所得（WYSIWYG）与双栏分屏（Split）视图均由同一份标准 Markdown 文本映射并无损写回。
2. **文档优先与递归嵌套（Document-First Core, L0）**：每个内容节点（`Node`）拥有不可变的**通用唯一字典序标识符（Universally Unique Lexicographically Sortable Identifier, ULID）**，通过 `parent_id` 支持任意深度的「文档下挂文档」递归树结构。无论是 `markdown` 还是 `html_artifact`，均可在其下直接挂载子 Markdown 文档或子 HTML 产物，不存在仅用于分组的纯文件夹容器，亦不在 `L0` 层增设额外的卡片节点类型（轻便构想条目同样为标准 `markdown` 节点）。
3. **正交生命周期零侵入（Optional Orthogonal Lifecycle, L1）**：生命周期状态（`NodeLifecycle`）以 `1:0..1` 关系独立挂载至任意 `Node`。未纳入生命周期管理的纯文档与纯 HTML 产物，在编辑器主画布、工具栏及 YAML Frontmatter 中不注入任何任务状态、优先级或项目管理字段。
4. **AI 原生协作与不可变修订一致性（AI-Native Collaboration, L1）**：编辑器保存行为与原生流式 HTTP **模型上下文协议（Model Context Protocol, MCP）**服务端共享同一套基于 `expected_revision` 的**乐观并发控制（Optimistic Concurrency Control, OCC）**与严格只追加不可变 `NodeRevision` 快照契约，确保人类编辑与外部代理（Agent）按章节局部修补（Section Patching）之间可检测冲突、可按行级差异（Diff）审阅，绝不静默覆盖任一方写入。
5. **可控出口与纵深沙箱隔离（Controlled Egress & Defense-in-Depth, L1/L2）**：交互式 HTML 产物始终视为不可信代码，按严格双轨源隔离（每会话独立临时子域或强制不透明源）与严格**内容安全策略（Content-Security-Policy, CSP）**运行；文档中嵌入的媒体附件与 HTML 产物对外分享或发布时，统一受所属空间（`Space`）的 `egress_policy`（`allow_public_share`、`allowed_publish_targets`）约束，单节点公开分享对未显式授权的内嵌 HTML 产物默认封闭（Fail-Closed），分享撤销后即时返回 `HTTP 410 Gone` 且强制 `Cache-Control: no-store, private, max-age=0`。
6. **零锁定可迁移（Zero Lock-In, L2）**：文档正文逻辑相对媒体路径与 HTML 产物包结构无损映射至开放的「可移植工作区包（Portable Workspace Bundle）」与 S3 兼容 / 本地文件系统可读镜像规范（详见 `06-storage-sync-and-portability.md`）。

### 1.2 收敛界面布局承载契约

本模块所有编辑器与产物预览控件必须严格落位在收敛后的工作区几何基准与语义主题令牌体系（见 `DESIGN.md`）内，默认采用飞书精密日光中性色板（支持语义令牌驱动的暗色主题切换）：

| 界面区域 | 固定尺寸 / 规格 | 本模块承载内容 |
| :--- | :--- | :--- |
| **左右对称停靠栏（Left / Right Dock Rails）** | 两侧各 `42px` | 左侧切换文档树 / 检索 / 全局入口；右侧按需唤起大纲、反向链接、行内评论 / Diff 审阅、历史修订、产物包只读文件浏览器 |
| **多文档标签栏（Multi-Document Tab Bar）** | 顶高 `40px` | 承载同时打开的多个 Markdown 文档标签页与 HTML 产物独立 / 伴随标签页，显示节点类型图标与未保存状态点 |
| **单空间递归文档树（Recursive Document Tree）** | 宽 `248px` | 展示当前 Space 下 `markdown` 与 `html_artifact` 混排的递归树节点，支持拖拽重排、节点下新建子文档或上传子产物 |
| **紧凑文档工具栏（Compact Doc Bar）** | 顶高 `38px` | 左侧面包屑与节点类型标识；中部视图切换器（Markdown：`Edit \| Split \| Source`；HTML 产物基线：`Preview \| Source`，单文件宽画布支持展开 `Split`）与按宽画布溢出折叠的格式控件；右侧修订号、保存状态、分享 / 更多操作 |
| **主画布区域（Main Canvas）** | 自适应剩余宽高 | Markdown 三视图编辑区（阅读舒适列宽与可切换宽幅模式）或 HTML 产物沙箱全画布渲染 / 源码视图 |
| **按需右侧停靠面板（Right Dock Panel）** | 宽 `288px`（默认收起） | 大纲目录、行内评论与 Diff 面板、版本检查点历史、HTML 产物包只读文件树与安全策略检视器 |
| **底部状态栏（Bottom Status Bar）** | 底高 `26px` | 字数 / 字符数 / 阅读耗时、光标行列号（`Split` / `Source`）、自动保存与修订同步状态、当前编辑视图或产物文件数摘要 |

---

## 2. 核心领域模型与数据结构契约

### 2.1 领域实体定义（与 `PRD-00` / `PRD-01` 权威字段对齐）

本模块严格复用 `00-master-prd.md` 与 `01-workspace-and-node-core.md` 定义的权威 `Node` 与 `NodeRevision` 核心字段名，并扩展媒体内容寻址与 HTML 产物包实体契约：

| 实体名称 | 关键字段与类型 | 约束与说明 |
| :--- | :--- | :--- |
| **`Node`（内容视图）** | `id: ULID`（不可变）、`space_id: ULID`、`parent_id: ULID \| null`、`kind: "markdown" \| "html_artifact"`、`title: string`、`current_revision: int`、`content_body: text`、`content_hash: char(64)`、`active_artifact_bundle_id: ULID \| null`、`deleted_at: timestamptz \| null`、`updated_at: timestamptz` | 字段命名与 `PRD-00`/`PRD-01` 完全一致。`kind = markdown` 时 `content_body` 存规范化 `LF` UTF-8 Markdown 原文；`kind = html_artifact` 时 `active_artifact_bundle_id` 指向当前生效不可变产物包（单文件同时在 `content_body` 存入口源码摘要/指针）。两类节点均可作为任意其他同空间节点的 `parent_id`。 |
| **`NodeRevision`** | `id: ULID`、`node_id: ULID`、`space_id: ULID`、`revision_number: int`、`base_revision: int \| null`、`title_snapshot: string`、`content_snapshot: text`、`content_hash: char(64)`、`artifact_bundle_id: ULID \| null`、`author_type: "user" \| "mcp_agent" \| "system_import" \| "conflict_resolution"`、`author_actor_id: string`、`change_summary: string`、`is_checkpoint: bool`、`checkpoint_kind: "autosave" \| "manual" \| "mcp_patch" \| "conflict_resolution" \| "restore" \| "import"`、`created_at: timestamptz` | **严格只追加不可变（Append-Only Immutable）**：应用层与数据库权限严禁对已落库记录执行内容 `UPDATE`。`checkpoint_kind = autosave` 对应 `is_checkpoint = false`，其余类型一律 `is_checkpoint = true` 永久保留。**不在此表冗余 Blob ID 数组**，媒体引用唯一事实来源归属 `NodeAssetRef` 与 `ArtifactFileEntry`。 |
| **`MediaBlob`** | `id: ULID`、`space_id: ULID`、`sha256: char(64)`、`byte_size: int64`、`mime_type: string`、`detected_ext: string`、`original_filename: string`、`storage_key: string`、`gc_state: "active" \| "unreferenced" \| "deleting"`、`grace_until: timestamptz`、`unreferenced_since: timestamptz \| null`、`created_at: timestamptz` | **空间内去重唯一索引**：`UNIQUE (space_id, sha256) WHERE gc_state != 'deleting'`。`storage_key` 采用版本化唯一对象键 `blobs/{space_id}/{sha256}/{blob_id}`（跨空间移动时服务端复制或独立建键），杜绝跨空间侧信道探测与并发删除误伤。 |
| **`NodeAssetRef`** | `id: ULID`、`space_id: ULID`、`node_id: ULID`、`revision_number: int \| null`（`null` 表示当前活跃版本）、`blob_id: ULID`、`ref_source: "markdown_body" \| "frontmatter"`、`logical_path: string` | Markdown / Frontmatter 资产引用的**唯一事实来源（SSOT）**，记录节点当前版本与各存续历史修订对 `MediaBlob` 的引用，支撑公开分享归属校验、跨空间迁移、垃圾回收（Garbage Collection, GC）与导出重写。 |
| **`HtmlArtifactBundle`** | `id: ULID`、`space_id: ULID`、`node_id: ULID`、`bundle_kind: "single_file" \| "multi_file"`、`entry_path: string`（唯一入口事实源，须存在于 `ArtifactFileEntry.relative_path`）、`total_bytes: int64`、`file_count: int32`、`manifest_sha256: char(64)`、`csp_profile: "strict_offline" \| "strict_offline_no_eval" \| "allow_https_static_media"`、`created_at: timestamptz` | 每次更新 HTML 产物内容均生成不可变的 `HtmlArtifactBundle` 并绑定至新 `NodeRevision`，支持完整版本回退与并发隔离。`entry_path` 为包入口文件的唯一真相源。 |
| **`ArtifactFileEntry`** | `bundle_id: ULID`、`relative_path: string`（规范化 POSIX 相对路径，联合主键 `(bundle_id, relative_path)`）、`blob_id: ULID`、`mime_type: string`、`byte_size: int64` | HTML 产物包成员文件清单与包内 `MediaBlob` 引用的**唯一事实来源（SSOT）**；底层字节复用同空间 `MediaBlob`，跨版本更新时未改动文件零重复存储。 |

### 2.2 实体关系图

```mermaid
erDiagram
    SPACE ||--o{ NODE : "owns"
    NODE ||--o{ NODE : "parent_id (recursive nesting)"
    NODE ||--o| NODE_LIFECYCLE : "1:0..1 optional"
    NODE ||--o{ NODE_REVISION : "append-only history"
    NODE ||--o{ HTML_ARTIFACT_BUNDLE : "versions (html_artifact)"
    NODE_REVISION }o--o| HTML_ARTIFACT_BUNDLE : "pins bundle"
    HTML_ARTIFACT_BUNDLE ||--|{ ARTIFACT_FILE_ENTRY : "contains files (SSOT)"
    SPACE ||--o{ MEDIA_BLOB : "deduplicates active (space_id, sha256)"
    ARTIFACT_FILE_ENTRY }o--|| MEDIA_BLOB : "backed by"
    NODE ||--o{ NODE_ASSET_REF : "tracks markdown refs (SSOT)"
    NODE_REVISION ||--o{ NODE_ASSET_REF : "pins historical refs"
    MEDIA_BLOB ||--o{ NODE_ASSET_REF : "referenced by"
```

---

## 3. 双模内核与三视图无损 Markdown 编辑器

### 3.1 三种编辑视图与状态机契约

编辑器以**双模内核**（ProseMirror / Tiptap 富文本模型 + CodeMirror 6 源码模型）承接同一份权威 Markdown 文档，通过 `38px` 紧凑文档栏中央分段控件（`Edit | Split | Source`）或快捷键（`⌘⇧M` / `Ctrl+Shift+M` 循环切换，或编辑器聚焦态 `⌘1` / `⌘2` / `⌘3` 直达）瞬时切换三种视图：

| 视图标识 | 中文名称 | 底层内核定位 | 核心能力与适用场景 |
| :--- | :--- | :--- | :--- |
| **`Edit`** | 所见即所得（WYSIWYG） | ProseMirror / Tiptap 文档模型 | 日常深度写作与阅读；支持块级悬停操作柄、斜杠命令、表格可视化编辑、Mermaid / KaTeX / Callout 实时渲染、内联 HTML 产物卡片直接交互。 |
| **`Split`** | 双栏实时同步（Split Side-by-Side） | 左栏 CodeMirror 6 源码 + 右栏实时渲染预览 | 编写复杂公式、图表、原始 HTML 片段、校验精确 Markdown 结构或对照审阅长文档；默认 50%/50% 可拖拽分隔条（范围 `30%–70%`，按本地偏好记忆）。 |
| **`Source`** | Markdown 源码（Source） | CodeMirror 6 纯文本编辑器 | 精确编辑原始文本、批量正则查找替换、核对 YAML Frontmatter、审阅 AI Agent 写入的原始 Markdown 语法、低开销处理超大文档。 |

#### 视图切换与语法完整性预检状态机

为彻底杜绝用户在 `Source` / `Split` 模式输入未闭合围栏代码块或未闭合 YAML Frontmatter 后误切 `Edit` 导致全文被吞并毁损的问题，切换至 `Edit` 前强制执行轻量级确定性语法预检：

```mermaid
stateDiagram-v2
    [*] --> Edit : "Open Markdown Node (<=200 KiB & <=2500 blocks)"
    [*] --> Source : "Auto-fallback on Oversized Doc (>200 KiB or >2500 blocks)"
    Edit --> Split : "Switch to Split (flush pending transaction)"
    Edit --> Source : "Switch to Source (flush pending transaction)"
    Split --> Source : "Switch to Source (preserve cursor & scroll)"
    Source --> Split : "Switch to Split (preserve cursor & scroll)"
    Split --> SyntaxPreflight : "Request switch to Edit"
    Source --> SyntaxPreflight : "Request switch to Edit"
    SyntaxPreflight --> Edit : "Syntax valid (parse & map source spans)"
    SyntaxPreflight --> EditWithFallback : "Unclosed Frontmatter / Fence / Broken Table"
    EditWithFallback --> Source : "One-click jump to syntax error line"
    EditWithFallback --> Split : "Switch to Split for side-by-side fix"
```

1. **`Source / Split → Edit` 语法完整性预检与非破坏性兜底（`EditWithFallback`）**：
   - 切入 `Edit` 前，预检器扫描三类高危未闭合结构：① 首部未闭合的 YAML Frontmatter（存在起始 `---` 但缺少闭合 `---`）；② 未闭合的围栏代码块（```` ``` ```` / `~~~`）或块级公式（`$$`）；③ 严重列数失配或断裂的表格结构。
   - **命中异常时的保护行为**：
     - 仅将未闭合或受损局部区段封装为**原始源码透传保护块（Raw Source Fallback Block，在 `Edit` 中以只读源码高亮卡片呈现，附「存在未闭合语法，建议切回 Source 修复」徽标）**，绝不允许解析器将后续正常段落吞并进代码块或截断文档；
     - 预检兜底本身**绝不改写内存权威源码、绝不置脏（`is_dirty` 保持原值）、绝不触发自动保存**；
     - 在 `38px` 紧凑文档栏正下方弹出非阻断提示条，提供「切回 Source 定位第 L 行」快捷按钮。
2. **`Split` 模式双向滚动与焦点同步**：
   - 基于源码块起止行号（`data-source-line-start` / `data-source-line-end`）建立源码行与右栏预览 DOM 块的线性插值映射，而非脆弱的百分比硬对齐（避免长图片或高卡片导致错位）。
   - 仅当当前触发滚动的一侧主动滚屏时驱动另一侧平滑跟进，使用滚动源锁（`scrollSourceLock` 持续 `120ms`）彻底避免双侧互驱抖动。
   - 右栏预览中双击任意文本块，左栏源码自动跳转定位到对应行号并高亮闪烁提示。
3. **视图偏好与大文档保护**：
   - 每个标签页在会话内独立记忆当前视图；新开文档采用用户默认偏好（默认 `Edit`）。
   - 当单篇 Markdown 体积超过 `200 KiB` **或**顶级块节点数超过 `2,500` 个时，自动优先以 `Source` 模式打开并在文档栏给出非阻断提示（用户仍可手动切换 `Edit` 或 `Split`，系统对大文档自动启用块级视口虚拟化渲染与 Mermaid / 卡片懒加载）。

### 3.2 严格无损往返保真规则（Round-Trip Fidelity Contract）

#### 核心保真不变量与换行符边界

1. **换行符入库规范化边界（消除字节一致与规范化矛盾）**：
   - 所有 Markdown 文档在**入库边界（首次导入或用户提交保存）**统一将行尾符规范化为标准 `LF`（`\n`）（保留代码块与文本内的显式转义序列）。
   - 对工作区内已入库的权威 `LF` 文档，在 `Edit ↔ Split ↔ Source` 间任意次数切换且不做内容编辑时，内存与持久内容必须与原始输入**100% 字节级一致（`SHA-256` 完全相等）**，绝不触发脏状态（Dirty Flag），绝不触发自动保存。
   - 若处于只读浏览态打开未规范化外部文本，或向 `Source` 粘贴含 `CRLF` 的片段：只读视图切换绝不主动规范化或置脏；仅当用户显式发生编辑并提交落库时，才在入库边界统一转为 `LF` 并计算权威 `content_hash`。
2. **局部编辑最小差异与脏区间合并边界（Dirty-Node Serialization）**：
   - 序列化器以**顶级抽象语法树（Abstract Syntax Tree, AST）块（Top-Level Block）**为最小源码区间映射（Source Span Mapping）单元：当用户在 `Edit` 模式下仅修改第 `k` 个段落时，仅重新序列化该脏顶级块，其余未触碰段落、列表符号偏好（`-` / `*` / `+`）、强调符号偏好（`**` / `__`）、硬换行风格、引用缩进及原始表格列宽对齐空格均按原文切片保留。
   - **跨块编辑与跨容器拖拽合并规则**：当用户在 `Edit` 模式执行跨多个顶级块的选区删除 / 合并，或使用 `⋮⋮` 手柄将块拖入 / 拖出引用块、提示块（Callout）或列表容器导致缩进前缀结构变化时，序列化器自动将受影响的源/目标连续顶级块合并为一个连续脏区间统一按规范重新序列化，同时其余未波及的顶级块依然按原文切片完整保留。
   - **引用式链接与脚注定义保护**：文档中的引用式链接定义（`[ref-id]: https://example.com "title"`）与 GFM 脚注定义（`[^1]: ...`）在解析器中登记为独立的**不可破坏定义段（Preserved Definition Block）**，严格保留其在文档中的原始位置与定义语法（默认在 `Edit` 中折叠提示或按源码锚定，仅在 `Source` 模式编辑），严禁在未编辑它们时自动内联展开或重排迁移。
3. **零专有语法锁死**：严禁在标准 Markdown 正文中写入专有不可读内部块 ID 或特定客户端专属语法；所有扩展均采用业界通用标准或可优雅降级的纯文本语法。

#### 语法支持与往返保真矩阵

| 语法类别 | 权威 Markdown 表达 | `Edit`（WYSIWYG）与 `Split` 预览表现 | 往返序列化与降级规则 |
| :--- | :--- | :--- | :--- |
| **基础 CommonMark** | 标题 `#`–`######`、段落、粗体 / 斜体、行内代码、引用 `>`、有序 / 无序列表、分隔线 `---`、标准链接 / 图片 / 引用式链接 | 原生富文本块与内联样式，支持 Markdown 输入规则（Input Rules）即时转换 | 保留用户未编辑块的原始标记风格与引用式链接定义段；新建块使用统一规范（`- `、`1. `、`**text**`、`---`）。 |
| **GFM 表格** | 标准竖线分隔表格（Pipe Table，含 `:---` / `:---:` / `---:` 对齐标记） | 可视化表格控件：支持行列增删、对齐切换、列宽拖动预览、Tab 单元格导航 | 未改动表格保留原始列对齐空格；修改后按规范 GFM 表格语法输出，保留各列对齐声明。 |
| **GFM 任务列表** | `- [ ] 待办` / `- [x] 已完成`（支持多层嵌套） | 可点击勾选框，勾选时实时更新对应 `- [x]` 字符并触发自动保存 | 仅切换勾选状态时只替换对应行的 `[ ]` ↔ `[x]`，不重排列表缩进与其他行内容。 |
| **围栏代码块** | `` ```lang meta `` 与 `~~~` 围栏 | 语法高亮代码块，右上角提供语言选择器、一键复制按钮、可选自动换行切换 | 完整保留围栏语言与附加信息串（Info String，如 `ts title="api.ts"`）；原使用 `~~~` 且未改动结构时保留原围栏符。 |
| **Mermaid 图表** | `` ```mermaid `` 围栏块 | 实时渲染 SVG 图表；支持点击切换「图表预览 / 源码编辑 / 分屏」，语法错误时保留源码并展示行级错误提示 | 存储层始终为标准 `` ```mermaid `` 代码块，在外部任意 Markdown 工具中可读。 |
| **KaTeX 数学公式** | 行内 `` `$E=mc^2$` `` 与块级 `` `$$...$$` `` | 行内公式点击弹出轻量化公式编辑气泡；块级公式提供上下实时源码与排版预览；渲染报错时清晰提示错误位置而不崩溃 | 严格区分行内与块级公式界定符；转义货币符号 `\$` 不误解析为公式；原公式内部空格与换行保持不变。 |
| **提示块（Callout）** | GFM 兼容语法：`> [!NOTE]` / `> [!TIP]` / `> [!IMPORTANT]` / `> [!WARNING]` / `> [!CAUTION]`（支持首行自定义标题，如 `> [!WARNING] 注意事项`） | 对应语义色边框与标题图标卡片（颜色取自 `DESIGN.md` 语义令牌），内部支持嵌套段落、列表与代码块 | 完全复用标准 GFM Alert 语法，无自定义围栏或 HTML 标签；在通用 GFM 渲染器或纯文本阅读器下均可自然降级为引用块。 |
| **不可变双向链接（Wikilink）** | `[[ULID]]` 或 `[[ULID\|自定义显示名]]`（支持锚点 `[[ULID#heading-slug\|显示名]]`） | 显示为可点击内联链接芯片；未指定别名时动态渲染目标节点最新标题；目标改名后链接仍有效；悬停展示目标摘要卡片；目标位于回收站或已清除时按 `PRD-01` §4.3 展示状态（不改写原文） | 正文持久化始终保存不可变 `ULID`；禁止自动替换为易失效的标题路径。导出 Readable Mirror 时按 `PRD-06` 规范可选择保留 `[[ULID]]` 或输出标准相对链接 + Frontmatter `outbound_links`。 |
| **内联 HTML 产物卡片** | `![[ULID]]` 或 `![[ULID\|display=card,height=480]]`（当目标 `ULID` 为同空间 `kind = html_artifact` 时生效） | 在 Markdown 正文中直接渲染受限沙箱预览卡片（带头部控制条与高度拖拽手柄） | 未识别参数键值原样保留；当目标节点不是 `html_artifact` 时按普通嵌入提示处理；纯文本查看时语义明确无专有二进制结构。 |
| **未知 / 原始 HTML** | 任意行内或块级原始 HTML（如 `<details>`、`<kbd>`、`<table>`、自定义 `<div class="...">`） | 封装为**原始 HTML 透传节点（Raw HTML Passthrough Node）**：预览时经严格白名单安全清洗渲染（剥离 `<script>`、`<iframe>`、`on*` 事件属性与 `javascript:` 协议）；双击或点击徽标可展开原地编辑原始 HTML 源码 | **严禁静默剥离、改写属性或折叠标签**。安全清洗仅作用于浏览器 DOM 渲染层，存储层 100% 保留用户原始文本。 |
| **YAML Frontmatter** | 文档首行起止于 `---` 的 YAML 区块 | 仅当文档存在 Frontmatter 时，在 `Edit` 模式标题下方展示默认折叠的「Frontmatter 元数据条」（点击展开可键值查看或切源码编辑）；纯无 Frontmatter 文档不展示该条 | 完整保留所有未知字段、注释、键顺序与原始缩进；编辑正文时字节级原样透传 Frontmatter，不自动写入任何私有系统字段或 `NodeLifecycle` 字段。 |
| **未知围栏与扩展语法** | 未注册的围栏块或自定义指令语法（如 `<!-- budde:children ... -->`） | 以只读 / 可编辑原始代码块或指令渲染节点呈现，标注语法类型但不改写内容 | 原样无损往返保留，杜绝静默丢失数据。 |

---

## 4. 块级交互体验、斜杠命令与不可变修订检查点

### 4.1 块级操作区（Hover Block Gutter）

在 `Edit` 模式下，为每个顶级块节点（段落、标题、列表项、引用、代码块、表格、Callout、图片、公式块、HTML 产物卡片）提供低干扰的左侧悬停操作区：

1. **视觉呈现约束**：
   - 默认阅读与连续打字期间完全隐藏，仅当指针悬停在块行或块级快捷键激活时以柔和过渡显现，不占用正文列宽（利用主画布左侧留白承载）。
2. **双控件交互**：
   - **`+` 插入按钮**：点击在当前块下方插入空段落并自动打开斜杠命令菜单；按住 `Alt/Option` 点击则在当前块上方插入。
   - **`⋮⋮` 拖拽与菜单手柄**：
     - **拖拽重排**：按住拖动即可上下移动单个或多个框选块，目标落点显示 `2px` 语义强调指示线；支持将列表项缩进 / 反缩进或跨列表 / 引用容器重排（触发第 3.2 节脏区间合并序列化）；拖拽操作作为一个原子 Undo 事务记录。
     - **单击菜单**：弹出块上下文菜单，提供「转换块类型（段落 / H1–H3 / 列表 / 任务 / 引用 / Callout）」「复制锚点链接」「复制该块 Markdown 源码」「向上 / 向下移动」「复制副本」「删除块」。

### 4.2 斜杠命令菜单（`/` Insert Menu）

在 `Edit` 模式空行首或空白字符后键入 `/` 立即在光标下方弹出悬浮命令面板（空间不足时自动翻转至上方）：

- **检索与键盘导航**：支持中文名称、拼音首字母、英文命令名与别名模糊搜索（例如 `/dm` 或 `/code` 匹配代码块，`/hm` 或 `/html` 匹配 HTML 产物）；`↑` / `↓` 选择，`Enter` 插入，`Esc` 或继续输入无匹配词时关闭面板并保留已输入普通文本。
- **标准命令分组**：

| 分组 | 命令项（示例别名） | 执行行为 |
| :--- | :--- | :--- |
| **基础文本** | 标题 1–4（`/h1`–`/h4`）、无序列表（`/ul`）、有序列表（`/ol`）、任务列表（`/todo`）、引用（`/quote`）、分割线（`/hr`） | 将当前空块转换为目标块结构 |
| **技术与图表** | 代码块（`/code`）、Mermaid 图表（`/mermaid`）、块级公式（`/math` / `/katex`）、提示块（`/callout` / `/note` / `/warn`）、表格（`/table`） | 插入对应标准语法块并自动聚焦到内容编辑区 |
| **知识关联** | 双向链接（`/link` / `[[`）、子文档索引指令（`/children`） | 唤起同 Space 节点模糊检索选择器插入 `[[ULID]]`，或插入标准 `<!-- budde:children ... -->` 注释指令 |
| **媒体与附件** | 上传图片（`/image`）、上传附件（`/file`） | 打开系统文件选择器，经由第 5 节媒体链路上传并插入标准逻辑相对路径引用 |
| **交互式 HTML 产物** | 嵌入已有 HTML 产物（`/artifact`）、上传新建 HTML 产物子节点（`/new-artifact`） | 前者检索同 Space 内 `html_artifact` 节点并插入 `![[ULID\|display=card,height=480]]`；后者弹出单文件 / ZIP 包上传对话框，自动创建为当前文档的子节点（`parent_id = current_node.id`）并同时在光标处插入预览卡片 |

### 4.3 `38px` 紧凑文档工具栏、溢出折叠优先级与浮动内联格式栏

1. **`38px` 紧凑文档栏布局与窄画布溢出优先级**（单行紧凑排布，严禁折行、严禁横向裁剪重叠）：
   - **左区（常驻最高优先级）**：当前节点在递归树中的祖先面包屑（按 `PRD-01` §4.4 规则自动折叠中间段）+ 节点类型徽标（Markdown / HTML 产物）+ 若已挂载 `NodeLifecycle` 仅在右侧边角展示极简状态胶囊（纯文档完全无此元素）。
   - **中区（视图切换常驻，格式按钮按宽画布渐进展开）**：
     - 视图切换分段控件（常驻）：Markdown 文档为 `Edit | Split | Source`；HTML 产物基线为 `Preview | Source`（对齐 `PRD-00` §5.2），单文件 `.html` 在主画布 `≥ 960px` 时允许切换展开 `Preview | Split | Source`。
     - 高频格式触发组（按主画布有效宽度动态折叠）：高频格式操作默认优先由选区浮动格式栏与 `/` 斜杠命令承载；仅当主画布净宽 `≥ 960px` 时在工具栏中区按需展开精简格式按钮（标题、粗体、代码、链接、任务、插入媒体 / 产物）；当主画布净宽 `< 960px`（例如 `1280px` 视口同时展开 `248px` 文档树与 `288px` 右侧面板，主画布仅余约 `660px` 时）自动收拢为单个「格式 `▾`」下拉触发器。
   - **右区（常驻次高优先级）**：修订号与保存态微标（如 `r14 · 已保存` / `保存中…` / `冲突`，超窄屏折叠为纯状态点 + `r14`）、显式检查点保存按钮（`⌘S`）、分享 / 发布入口（受 Space `egress_policy` 控制）、右侧 `288px` 停靠面板切换按钮。
2. **选区浮动内联格式栏（Floating Bubble Menu）**：
   - 在 `Edit` 模式框选非空文本时于选区上方轻量化浮现，提供：加粗（`⌘B`）、斜体（`⌘I`）、删除线（`⌘⇧X`）、行内代码（`⌘E`）、行内公式、超链接（`⌘K`）、转为 `[[ULID]]` 引用、**发起行内评论**（联动 `04-ai-native-and-mcp.md` 审阅闭环）。

### 4.4 自动保存、严格不可变检查点、多端热更新与离线草稿安全边界

| 机制 | 触发条件 | 服务端行为与 `revision` 规则（对齐 `PRD-01` §6.3–6.4） | 界面状态反馈 |
| :--- | :--- | :--- | :--- |
| **自动保存（Autosave Debounce）** | 停止编辑 `1500ms` 触发；持续连续输入时最长间隔 **`15s`**（Max-Wait，与 `PRD-01` §6.3.2 对齐）强制落盘一次；切换标签页或页面进入 `visibilitychange=hidden` 时立即刷新未落盘内容 | 携带 `expected_revision` 调用 `PUT /api/v1/nodes/{id}`。**写路径幂等**：若 `title` 与 `content_hash` 未变则直接返回 `200 OK` 与原版本号；有变更时原子递增 `current_revision` 并**严格只追加（Append-Only）**一条不可变 `NodeRevision`（`is_checkpoint = false`，`checkpoint_kind = autosave`），**禁止任何写路径原地折叠或 `UPDATE`**。后台周期任务仅对超过 `7 天` 且 `is_checkpoint == false`（且未被固定版本分享引用的）同一人类作者连续草稿按 `30 分钟` 窗口低优先级压缩 | `38px` 工具栏与 `26px` 状态栏从 `未保存变更` 过渡到 `保存中…` → `r{N} · 已保存` |
| **显式检查点（`⌘S` / `Ctrl+S`）** | 用户主动按下 `⌘S` / `Ctrl+S` 或点击保存按钮 | 立即取消待执行去抖动定时器，追加创建一条 **`is_checkpoint = true`** 的独立不可变 `NodeRevision`（`checkpoint_kind = manual`），支持在轻气泡中补充可选 `change_summary`；该记录**永久豁免后台压缩** | 工具栏显示瞬时确认态 `已创建检查点 r{N}`，可在右侧 `288px` 历史面板永久追溯与非破坏性回滚（回滚生成新修订 `r{M+1}`） |
| **并发冲突拦截（`HTTP 409 ERR_REVISION_CONFLICT`）** | 提交时的 `expected_revision != server_current_revision`（如 AI Agent 刚通过 MCP `patch_node` 写入新修订，或另一终端已更新） | 服务端拒绝覆盖并返回标准结构化错误信封（`code = ERR_REVISION_CONFLICT`，含最新 `latest_revision`、`latest_author_type`、`latest_content_body`） | 编辑器**立即暂停自动保存**，将本地草稿暂存至 `IndexedDB` 冲突区，在 `38px` 工具栏下方展示非模态冲突横幅，提供 `PRD-01` §6.4.1 三项确定性决策：①「查看差异并合并（View Diff）」；②「保留本地（Keep Local，远端保留于历史）」；③「加载最新（Load Latest，可选另存本地为子文档副本）」 |
| **多端 SSE 热更新与输入法组合态保护** | 收到**服务器推送事件（Server-Sent Events, SSE）** `node.revision_committed` 或同浏览器 `BroadcastChannel("budde-workspace-sync")` 广播且 `origin_client_id != self` | 客户端按本地编辑态与**输入法组合态（Input Method Editor Composition, IME Composition）**分支处理：<br>1. `is_dirty == false && !isComposing`：静默拉取并热更新编辑器内容，保持滚动位置与光标锚点；<br>2. `is_dirty == false && isComposing`：挂起远端刷新事件至 `compositionend` 结束，绝不打断中文 / 日文 / 韩文选词上屏；上屏后若文档变脏则自动转入冲突分支；<br>3. `is_dirty == true`：绝不覆写本地内容，立即置 `has_conflict = true`、暂停自动保存并弹出冲突横幅 | 静默刷新在 `26px` 状态栏轻提示 `已同步远端修订 r{N}`；冲突态走标准冲突横幅闭环 |
| **断网与渐进式网页应用（PWA）离线草稿安全边界** | 浏览器离线或写请求网络中断 / `5xx` 超时 | 客户端将未同步草稿按 `(user_id, space_id, node_id)` 隔离持久化至本地 `IndexedDB`（仅存未同步增量草稿，不宣称无外部密钥的伪加密）。**强制清理契约**：在草稿同步落库成功、用户主动登出（Logout）、会话失效（`401`）或切换账号时，立即执行事务彻底清除对应 `IndexedDB` 草稿记录。对 `strict_private` 空间提供可选策略 `disable_offline_local_drafts = true`（开启时断网仅驻留内存、禁止写入磁盘 `IndexedDB`） | 底部 `26px` 状态栏提示 `离线草稿已本地暂存`（或私密禁落盘警告）；网络恢复后自动携带 `expected_revision` 续传，无冲突静默同步，有冲突进入 `409` Diff 合并流 |

### 4.5 跨视图 Undo / Redo 历史边界规范

为消除双模内核编辑器常见的「切视图清空撤销栈」或「切视图后撤销损坏格式」缺陷，制定以下确定性边界契约：

1. **统一跨视图历史栈（Unified Session History）**：
   - 每个打开的标签页维护独立的会话历史管理器（上限 `200` 步或 `20 MiB` 内存，超限按先进先出淘汰最旧帧）。
   - **同视图内**：直接复用当前底层编辑器原生事务栈（ProseMirror History / CodeMirror 6 History），保证连续打字合并（Typing Coalescing，默认 `500ms` 窗口）与精确选区恢复。
   - **跨视图切换边界**：
     - 切换视图前，若当前视图自上次快照以来存在未封口变更，强制将当前权威 Markdown 文本、光标逻辑锚点（顶级块索引 + 字符偏移）作为一个「视图边界快照帧（Mode-Boundary Checkpoint）」压入统一历史栈。
     - 在新视图下直接按 `⌘Z`（Undo）时，若当前视图本地栈为空，则消费统一历史栈中的上一稳定快照帧，将文档恢复至切换前的上一状态并保持在当前视图中（同时允许 `⌘⇧Z` Redo 前进）。
2. **`Split` 视图单权威事务**：
   - `Split` 视图下仅左栏 CodeMirror 6 持有可编辑文档状态，右栏为受控只读 / 任务框回写预览；点击右栏任务勾选框或拖动 HTML 卡片高度时，均转化为左栏 CodeMirror 的单条显式文本替换事务（Single Transaction），确保一次 `⌘Z` 即可精准撤销，绝不产生双重撤销步或循环同步。
3. **外部修订注入边界**：
   - 当用户通过 Diff 合并或点击「加载最新 / 历史回滚」刷新文档内容时，将其作为独立历史节点压栈（不销毁此前的本地可撤销记录），允许用户在误点后立即 `⌘Z` 撤回本地视图。

---

## 5. 附件、媒体内容寻址去重与跨空间迁移链路

### 5.1 上传入口、统一逻辑资产路径与多通道映射规范

1. **多入口无感上传**：
   - **剪贴板粘贴**：支持直接粘贴系统截图（PNG / WebP）、复制的本地图片 / 文件，以及从外部网页复制的富文本（可选弹出轻提示询问是否将外链图片本地化拉取入库，默认不自动抓取外链，启用拉取时严格执行第 9 节 `SEC-09` 的**服务端请求伪造（Server-Side Request Forgery, SSRF）**与配额防护）。
   - **拖拽释放**：支持将一个或多个本地文件直接拖入 `Edit` / `Split` / `Source` 编辑区的精确光标位置。
   - **斜杠命令与工具栏选择**：`/image`、`/file` 唤起系统文件选择器。
2. **统一无截断逻辑路径（消除哈希截断碰撞并对齐 `PRD-05` / `PRD-06`）**：
   - 文件拖入或粘贴后立即在编辑区渲染本地预览占位（带上传进度条与取消按钮）。
   - 上传校验完成后，写入 Markdown 正文采用**完整 `SHA-256` 标准逻辑相对路径**（与 `PRD-06` §3.2.3 的物理目录布局保持 1:1 对齐，彻底消除 16 位截断哈希碰撞歧义）：
     - 图片：`![可选替代文本](assets/<sha256_prefix_2>/<sha256>.<ext>)`
     - 普通附件：`[原始文件名](assets/<sha256_prefix_2>/<sha256>.<ext>)`（原始文件名同步保存于 `MediaBlob.original_filename` 与下载头）
3. **三通道确定性解析与重写映射（明确运行时与离线导出边界）**：

| 消费通道 | 资产访问路径 / 形式 | 映射与权限校验机制 |
| :--- | :--- | :--- |
| **工作区主界面（Workspace UI）** | `/api/v1/spaces/{space_id}/media/by-hash/{sha256}`（或经 `NodeAssetRef` 映射至 `/api/v1/spaces/{space_id}/media/{blob_id}`） | 前端渲染器根据当前节点所属 `space_id` 透明解析 `assets/<prefix_2>/<sha256>.<ext>`；服务端校验当前会话对该 `space_id` 的读权限，严格不跨空间检索。 |
| **公开分享网关（对齐 `PRD-05` §4.5）** | `/s/{key}/assets/{asset_id}/{filename}`（`asset_id == MediaBlob.id`） | 公开分享渲染时，服务端依据 `NodeAssetRef` 将节点有效引用重写为分享作用域 URL；网关响应时校验分享状态、空间策略、密码 Cookie 及 `(node_id, asset_id)` 归属，并强制 `Cache-Control: no-store, private, max-age=0`。 |
| **Readable Mirror 与 Portable Workspace Bundle（对齐 `PRD-06` §3.2.3 & §5.3）** | 物理文件落盘至 `<space_slug>/assets/<sha256_prefix_2>/<sha256>.<ext>`；正文按文档目录深度 `d` 重写为 `d` 层 `../` + `assets/<prefix_2>/<sha256>.<ext>` | 导出器按文档所在嵌套深度（如 `<space_slug>/a/b/doc.md` 深度 `d = 2`，重写为 `../../assets/...`）执行确定性相对路径重写，保证深层子文档在任意离线 Markdown 阅读器中 100% 正常显图；导入回流时逆向还原为统一逻辑路径 `assets/<prefix_2>/<sha256>.<ext>`。 |

### 5.2 Space 内 SHA-256 内容寻址去重、并发竞态防护与 EXIF 一致性

1. **去重边界**：严格按 `Space` 维度对非删除中对象建立唯一约束 `UNIQUE (space_id, sha256) WHERE gc_state != 'deleting'`。即使两个不同 Space 上传了完全相同的二进制文件，其 `MediaBlob` 元数据记录、对象存储键 `blobs/{space_id}/{sha256}/{blob_id}` 与鉴权生命周期完全独立，禁止跨 Space 秒传探测。
2. **两步秒传与防 `deleting` 竞态契约**：
   - **步骤 1（条件性 Preflight 秒传预检）**：
     - **适用条件**：仅当**未开启** `strip_exif=true`，或上传文件为不含可剥离 EXIF 的非位图附件时执行客户端 Preflight（`POST /api/v1/spaces/{space_id}/media/preflight`）。
     - **防竞态事务逻辑**：服务端在同一数据库事务中查询目标 `(space_id, sha256)`：
       - 若命中 `gc_state = 'active'`：直接返回 `exists: true`、现有 `blob_id` 与标准逻辑 `asset_ref`；
       - 若命中 `gc_state = 'unreferenced'`：在同一事务行锁内原子复活为 `gc_state = 'active'`、清空 `unreferenced_since` 并刷新 `grace_until = NOW() + 24h`，随后返回 `exists: true`；
       - 若目标不存在或仅存在 `gc_state = 'deleting'`：一律返回 `exists: false`，强制客户端走真实流式上传；服务端落盘时分配全新 `blob_id` 与独立版本化存储键 `blobs/{space_id}/{sha256}/{new_blob_id}`，与旧 `deleting` 清理任务完全隔离，彻底消除竞态断图。
   - **步骤 2（流式上传、服务端 EXIF 剥离与权威哈希去重）**：
     - 当 Preflight 未命中，或开启 `strip_exif=true` 上传位图图片（`image/jpeg` / `image/webp` / `image/png` / `image/avif`，客户端跳过 Preflight 直接流式上传以避免剥离前/后哈希错位导致 0% 命中）时，通过 `POST /api/v1/spaces/{space_id}/media` 上传。
     - **服务端权威计算**：服务端读取流式字节，基于**文件魔数（Magic Bytes）**嗅探真实 MIME；若 `strip_exif=true`，由服务端统一剥离 GPS 与设备**可交换图像文件格式（Exchangeable Image File Format, EXIF）**元数据后，对剥离后的权威字节流计算最终 `SHA-256` 与字节大小；若剥离后哈希命中同空间既有 `active` / `unreferenced` 对象，则事务幂等复用（复活）既有 `MediaBlob` 并丢弃冗余临时字节，返回 `deduplicated: true`。

### 5.3 MIME 白名单、体积配额与分通道缓存安全响应头

| 分类 | 允许的真实文件类型（Magic Bytes 嗅探） | 默认单文件上限（Space 可配，受实例硬上限约束） | 浏览器加载与响应头策略（区分工作区主会话与公开分享） |
| :--- | :--- | :--- | :--- |
| **安全位图图片** | `image/png`、`image/jpeg`、`image/webp`、`image/gif`、`image/avif` | `20 MiB`（实例硬上限 `50 MiB`） | `X-Content-Type-Options: nosniff`；可配 `strip_exif=true` 由服务端剥离 GPS/设备 EXIF 后去重。**缓存分流**：主工作区已认证端点下发 `Cache-Control: private, max-age=31536000, immutable`；公开分享网关端点强制 `Cache-Control: no-store, private, max-age=0`。 |
| **矢量图片（高风险）** | `image/svg+xml` | `5 MiB` | **禁止作为主文档直接导航渲染**；通过 `<img>` 引用时正常返回并强制 `Content-Security-Policy: default-src 'none'; sandbox` + `X-Content-Type-Options: nosniff`；直接新标签页导航强制 `Content-Disposition: attachment`；公开分享侧强制 `Cache-Control: no-store, private, max-age=0`。 |
| **文档与归档附件** | `application/pdf`、`text/plain`、`text/csv`、`application/json`、`application/zip`、常见办公文档（`.docx` / `.xlsx` / `.pptx`） | `100 MiB`（实例硬上限 `250 MiB`） | 强制 `Content-Disposition: attachment; filename*=UTF-8''...` 与 `X-Content-Type-Options: nosniff`（PDF 仅在受限预览器或显式下载时展示）；公开分享侧强制 `Cache-Control: no-store, private, max-age=0`。 |
| **音视频媒体** | `audio/mpeg`、`audio/ogg`、`audio/wav`、`video/mp4`、`video/webm` | `100 MiB` | 支持 HTTP `Range` 分片播放；强制 `X-Content-Type-Options: nosniff`；公开分享侧强制 `Cache-Control: no-store, private, max-age=0`。 |
| **禁止作为普通媒体内联执行的类型** | `.html` / `.htm` / `.xhtml` / `.js` / `.mjs` / `.swf` | — | 普通附件上传若为 `.html`，引导用户作为「交互式 HTML 产物节点」导入，或作为普通附件强制 `Content-Disposition: attachment` 下载，**绝不以 `text/html` 在主工作区源下内联渲染**。 |

### 5.4 垃圾回收（GC）单一事实来源与引用保护红线

> [!CAUTION]
> **GC 数据零误删红线**：垃圾回收任务绝对不得物理删除仍被任意活跃节点、回收站节点、存续历史 `NodeRevision`、活跃或固定版本公开分享（`PublicShare`）、进行中的导出 / 同步 / 发布任务，或处于上传 / 复活宽限期内的 `MediaBlob`。

**引用根唯一事实来源（SSOT）**：GC 扫描器统一以 `NodeAssetRef`（Markdown 与 Frontmatter 引用）与 `ArtifactFileEntry`（HTML 产物包文件引用）两张关系表作为唯一权威引用根，结合两阶段标记清除（Two-Phase Mark-and-Sweep）执行：

1. **受保护引用集合（Protected Reference Set = `R1 ∪ R2 ∪ R3 ∪ R4 ∪ R5`）**：
   - `R1`：所有未彻底物理清除 `Node`（包含活跃状态与回收站软删除状态）当前版本在 `NodeAssetRef`（`revision_number IS NULL`）以及当前 `active_artifact_bundle_id` 对应 `ArtifactFileEntry` 中引用的 `MediaBlob`；
   - `R2`：所有存续 `NodeRevision` 在 `NodeAssetRef`（`revision_number = rev.revision_number`）及 `rev.artifact_bundle_id` 对应 `ArtifactFileEntry` 中引用的 `MediaBlob`。当且仅当 `PRD-01` §6.3.2 后台分层压缩任务正式物理移除超过 `7 天` 且 `is_checkpoint == false`（且未被公开分享锁定）的历史草稿修订时，在同一事务中一并删除该被压缩修订独占的 `NodeAssetRef`；
   - `R3`：所有存续公开分享（`PublicShare`，特别是固定版本模式 `snapshot_mode = pinned_revision` 锁定的 `NodeRevision` 与 `HtmlArtifactBundle`）通过 `NodeAssetRef` / `ArtifactFileEntry` 引用的 `MediaBlob`；
   - `R4`：所有状态为 `pending` / `running` 的 Portable Workspace Bundle 导出任务、外部存储同步作业（`PRD-06`）与 `ExternalPublication` 发布作业锁定的 `MediaBlob`；
   - `R5`：**新上传与复活宽限期保护**：`grace_until > NOW()`（默认创建或从 `unreferenced` 复活起 `24h`）的 `MediaBlob`。
2. **状态流转与物理清理**：
   - **Phase 1（标记）**：后台 GC 扫描器定期扫描不在 `R1 ∪ R2 ∪ R3 ∪ R4 ∪ R5` 内的 `active` 对象，将其原子更新为 `gc_state = unreferenced` 并记录 `unreferenced_since = NOW()`；若宽限期内发生秒传复用、节点恢复或跨空间迁移命中，事务内立即重置回 `active`、清空 `unreferenced_since` 并刷新 `grace_until = NOW() + 24h`。
   - **Phase 2（延迟清除）**：仅对 `gc_state = unreferenced` 且持续满宽限保留期（默认 `7 天`，管理员可配）的对象，在数据库行锁下二次核验仍不在 `R1..R5` 内后，原子将其状态更新为 `gc_state = deleting`（脱离活跃去重索引），随后删除其专属版本化存储键 `storage_key` 对应的底层对象存储物理文件，最终删除元数据行。
   - **可观测性与 Dry-Run**：Space 设置中提供只读存储用量视图与「GC 预演（Dry-Run）」按钮，列出可回收对象数与字节数，管理员确认后方可触发立即回收。

### 5.5 跨空间移动节点的媒体与 HTML 产物包原子迁移契约

当用户执行 `PRD-01` §3.5.2 定义的跨空间移动操作（将单节点或整棵递归子树从 `source_space_id` 迁移至 `target_space_id`）时，为确保迁移后图片、附件、HTML 产物包及全部历史修订零 `404` 且绝不被源空间 GC 误删，强制执行以下原子迁移流程：

1. **迁移范围收集（双空间顾问锁保护）**：
   - 在 `PRD-01` 事务按 `min(src, dst) -> max(src, dst)` 字典序获取双空间顾问锁后，收集待移动活跃子树所有节点关联的全部活跃 `NodeAssetRef`、全部历史 `NodeRevision` 关联的 `NodeAssetRef`、以及全部关联 `HtmlArtifactBundle`（当前与历史版本）及其 `ArtifactFileEntry` 所指向的去重 `MediaBlob` 集合 `S_blobs`。
2. **目标空间媒体对象幂等物化（预拷贝 + 事务提交）**：
   - 对 `S_blobs` 中每个 `sha256`：
     - 若目标空间已存在相同 `sha256` 且 `gc_state IN ('active', 'unreferenced')` 的 `MediaBlob`：在事务内原子复活（如原为 `unreferenced`）并刷新 `grace_until = NOW() + 24h`，得到映射 `old_blob_id -> target_blob_id`；
     - 若目标空间不存在（或仅存在 `deleting`）：预先在对象存储层执行服务端对象复制（S3 `CopyObject` 或本地文件系统硬链接 / 原子复制）至目标空间独立存储键 `blobs/{target_space_id}/{sha256}/{new_blob_id}`，并在同一事务内插入目标空间 `MediaBlob`（`gc_state = 'active'`，`grace_until = NOW() + 24h`）。
3. **关联引用原子切换**：
   - 在同一数据库事务中，将待移动子树全部 `NodeRevision.space_id`、`HtmlArtifactBundle.space_id`、`NodeAssetRef.space_id` 原子更新为 `target_space_id`，并按映射表将 `NodeAssetRef.blob_id` 与 `ArtifactFileEntry.blob_id` 全部重绑定至目标空间的 `target_blob_id`。
   - Markdown 正文中的逻辑相对路径 `assets/<sha256_prefix_2>/<sha256>.<ext>` 因仅依赖不可变内容哈希，**无需改写任何正文字符，即可在目标空间即时解析命中**。
4. **源空间安全回收与回滚保障**：
   - 若跨空间移动事务因任何原因回滚，预复制到目标空间独立键的新增临时对象不落库并由孤儿清扫任务清理，源空间全部数据零受损；
   - 迁移提交成功后，源空间原有的 `MediaBlob` 若不再被源空间剩余节点或历史引用，将按第 5.4 节标准两阶段 GC 安全回收；因目标空间持有独立 `MediaBlob` 与独立 `storage_key`，源空间 GC 永不影响已迁移节点及其历史版本。

---

## 6. 一等公民交互式 HTML 产物（First-Class Interactive HTML Artifacts）

交互式 HTML 产物（`kind = html_artifact`）用于承载 AI Agent 生成或用户上传的交互式数据看板、可运行原型、演示文稿、交互式报告、可视化图表及静态微型 Web 应用，与 Markdown 文档享有同等的一等公民地位。

### 6.1 两种承载形态、递归树协同与 M1 能力边界

#### 形态一：文档树独立节点（Standalone Tree Node）

- **任意位置嵌套**：HTML 产物是一个标准 `Node`，拥有不可变 `ULID` 和 `parent_id`。它既可以独立位于 Space 顶层，也可以直接嵌套在任意 Markdown 文档之下（例如「Q4 架构评估报告.md」下挂「性能压测交互仪表盘.html」），反过来也可以在 HTML 产物节点之下继续挂载子 Markdown 文档（例如「交互原型」下挂「评审纪要.md」与「改版需求.md」）。
- **生命周期与标签页平等性**：支持在 `40px` 多文档标签栏独立打开；可按需独立挂载 `1:0..1` `NodeLifecycle` 参与 `Pool / Active / Board / Archive` 视图（纯产物同样零工作流干扰）；可被其他文档通过 `[[ULID]]` 引用并计入反向链接。
- **主画布与 M1 能力收敛**：
  - 打开后主画布全区域展示沙箱隔离预览，`38px` 紧凑文档栏呈现基线视图切换器 `Preview | Source`（对齐 `PRD-00` §5.2；其中**单文件 `.html`** 在宽画布 `≥ 960px` 下额外提供 `Split` 实时分屏并支持在线编辑保存；**多文件静态包在 M1 收敛为只读文件树与源码检视 + 全量替换上传更新 + `.zip` 下载**，包内单文件增量在线编辑规划于后续演进迭代，不膨胀 M1 复杂度）。

#### 形态二：Markdown 内联预览卡片与伴随标签页（Inline Preview Card & Companion Tab）

- **标准内联嵌入语法**：在任意 Markdown 文档正文中使用 `![[ULID|display=card,height=480]]`（`ULID` 指向同 Space 内的 `html_artifact` 节点；省略参数时默认 `display=card,height=420`）。
- **卡片结构与控件**：
  - **顶部精简标题栏（`32px`）**：展示产物节点图标、最新标题（动态同步节点标题）、形态标签（`HTML` 或 `HTML Bundle · 12 files`）、以及 4 个直达按钮：
    1. **在伴随标签页打开（Open Companion Tab）**：在 `40px` 标签栏中紧邻当前 Markdown 文档打开该 HTML 产物的独立完整视图；
    2. **全屏预览（Fullscreen）**：直接以全屏覆盖层展开交互；
    3. **检视源码（Inspect Source）**：跳转或展开源码 / 只读文件树查看器；
    4. **重载沙箱（Reload）**：销毁并重建当前 `<iframe>` 实例（用于重置交互状态或从脚本卡死中恢复）。
  - **可调预览高度**：卡片底边提供拖拽调节条（范围 `180px–1600px`），松手后将新 `height` 值回写至 Markdown 嵌入参数并纳入自动保存与撤销栈。
- **性能与嵌套协同规则**：
  - 单篇 Markdown 文档内嵌多个 HTML 产物卡片时，默认启用视口交叉检测（`IntersectionObserver`）懒加载；当同屏活跃沙箱数超过阈值（默认 `5` 个）时，超出卡片默认以「静态占位封面 + 点击激活运行」态呈现，防止多实例 WebGL / Canvas 耗尽浏览器渲染内存。
  - **新建即嵌套**：在 Markdown 文档内通过 `/new-artifact` 或直接拖入 `.html` / 含 `.html` 入口的 `.zip` 产物包时，系统提供确认气泡：「作为当前文档的子节点创建 HTML 产物并嵌入卡片（推荐）」或「仅作为普通下载附件」。选择前者时自动创建子节点（`parent_id = current_doc.id`）并插入 `![[new_ULID|display=card,height=480]]`。
  - **跨空间与公开分享引用边界**：若 Markdown 中出现指向其他 Space 或不存在节点的 `![[ULID]]`，**严禁加载或暴露目标标题**，卡片统一渲染为受限占位态「无法访问该产物（不存在或不属于当前空间）」。在公开分享场景下，遵循第 6.4 节默认封闭（Fail-Closed）授权规则。

### 6.2 单文件与多文件静态包上传、两阶段入口选择与路径穿越防御

#### 支持形态、分通道配额与入口识别

| 上传形态 | 输入方式 | 入口解析与版本管理规则 |
| :--- | :--- | :--- |
| **单文件 `.html`** | 拖拽 `.html` / `.htm` 文件、文件选择器、新建空白产物在线编写、或 AI Agent 通过 MCP `publish_html_artifact` 写入 | `bundle_kind = single_file`，`entry_path = "index.html"`（保留原始显示文件名于节点 `title`）。M1 支持在 `Source` / `Split` 视图直接编辑保存并生成新不可变 `HtmlArtifactBundle` 与 `NodeRevision`。 |
| **多文件静态包（Static Bundle）** | HTTP Multipart 上传 `.zip` 压缩包或目录上传（`webkitdirectory`），或经 MCP JSON 通道传入 `files[]` | `bundle_kind = multi_file`。入口解析优先级：① 请求显式指定 `entry_path`；② 根目录下 `index.html`；③ 自动剥离单一冗余外层目录后（如包内全部条目均位于 `report-dist/` 下）的 `index.html`；④ 若剥离后根下恰好仅有 `1` 个 `.html` 文件则自动设为入口；⑤ 若存在多个候选顶级 `.html` 且未指定 `entry_path`，服务端暂存已校验通过的包（生成 `staging_upload_id`，TTL `10 min`）并返回 `HTTP 422 ERR_ARTIFACT_AMBIGUOUS_ENTRY` 附 `candidate_entries[]`，用户选定入口后仅提交 `staging_upload_id + entry_path` 即可完成入库，**无需重传 ZIP**。 |

**跨通道体积与文件数限额显式对齐（与 `PRD-04` / `PRD-05` 一致）**：

| 限制维度 | HTTP Multipart 上传通道（`PRD-02` Web / REST） | MCP JSON 通道（对齐 `PRD-04` §1.1 & §2.4） | 说明 |
| :--- | :---: | :---: | :--- |
| **单次上传负载 / 压缩包上限** | `50 MiB` | `10 MiB`（实例可配上限 `16 MiB`） | MCP 通道因 JSON Base64 编码开销与 RPC 帧大小约束采用更小默认值 |
| **解压后累计体积上限** | `150 MiB`（流式边解压边计数） | 同上（单包解码后总字节 `≤ 16 MiB`） | 超限立即中断流，绝不完整落盘 |
| **最大文件条目数** | `500` 个 | `100` 个 | 超过拒绝并返回 `413` / `422` |
| **最大目录嵌套深度与路径长度** | **`16` 级**，总长度 `≤ 512` 字节 | **`16` 级**，总长度 `≤ 512` 字节 | 与 `PRD-05` §5.4 严格统一 |
| **异常压缩比拦截** | 解压比 `> 100:1` 且解压体积 `> 10 MiB` 立即拦截 | 不适用（未压缩文件数组） | 防御 Zip Bomb 拒绝服务攻击 |

#### 路径穿越与严格白名单安全校验（强制服务端执行）

所有 `.zip` 与多文件上传在解压和入库前必须逐条通过以下服务端安全校验，任一违规即整包原子拒绝并记录审计日志：

1. **路径规范化与压缩包路径穿越（Zip Slip）拦截**：
   - 仅接受规范 POSIX 相对路径，直接拒绝反斜杠（`\`）、绝对路径（以 `/` 或 Windows 盘符如 `C:` 开头）、任意 `..` 路径段、NUL 字节（`\0`）及 ASCII 控制字符；
   - 严禁符号链接（Symlink）与硬链接条目（检测 ZIP 外部属性 UNIX mode `S_IFLNK`）；
   - 大小写归一化冲突检测：禁止同包内出现仅大小写不同的重复路径（如 `App.js` 与 `app.js`），确保导出至 Windows / macOS 本地文件系统零冲突。
2. **静态前端资产扩展名严格白名单（零模糊二选一，对齐 `PRD-05` §5.3）**：
   - 自动安全跳过操作系统元数据垃圾文件（`__MACOSX/**`、`.DS_Store`、`Thumbs.db`）；
   - 其余所有成员文件**必须**命中静态前端资产扩展名白名单（且通过 Magic Bytes 一致性复核）：`.html` / `.htm`、`.css`、`.js` / `.mjs`、`.json`、`.wasm`、`.png` / `.jpg` / `.jpeg` / `.webp` / `.gif` / `.avif` / `.ico` / `.svg`、`.woff2` / `.woff` / `.ttf` / `.otf`、`.mp4` / `.webm` / `.mp3` / `.ogg` / `.wav`、`.txt` / `.csv` / `.map`；
   - **任何不在白名单中的文件**（如 `.php`、`.sh`、`.exe`、`.bat`、`.dll`、`.jsp`、`.py` 等服务端脚本或可执行文件）一律**整包拒绝**，返回 `HTTP 422 Unprocessable Entity`（错误码 `ERR_ARTIFACT_DISALLOWED_FILE_TYPE`）并在 `details.rejected_paths` 中列出全部违规路径。
3. **内容寻址存储隔离**：静态包内所有文件均写入空间内容寻址 `MediaBlob` 并登记于 `ArtifactFileEntry` Manifest，运行期**仅按 Manifest 精确查表读取**，永不将 URL 路径直接拼接至宿主机文件系统。

### 6.3 纵深安全隔离：双轨沙箱源、`<iframe>` 与严格 CSP 契约

HTML 产物包含用户或 AI 生成的任意 JavaScript，**必须视为不可信代码（Untrusted Code）**，执行强制纵深隔离，不仅防范逃逸至主工作区，同样防范**跨产物、跨空间横向越权与旁路数据外泄**。

#### 隔离架构图

```mermaid
flowchart LR
    User["User Browser"] --> WorkspaceOrigin["Workspace Origin (workspace.example.com)"]
    WorkspaceOrigin -- "1. Request scoped capability session" --> API["Workspace Backend API"]
    API -- "2. Verify Auth / Share & Egress Policy" --> Session["Ephemeral Per-Session Sandbox URL"]
    WorkspaceOrigin -- "3. Mount restricted iframe" --> SandboxFrame["Sandboxed iframe (Minimal sandbox attr + Strict CSP)"]
    SandboxFrame -- "4. Load entry & Manifest-backed assets" --> SandboxOrigin["Track A: https://{ephemeral_id}.sandbox.example.com (Unique Origin, Cookie-less) OR Track B: Opaque null Origin"]
    SandboxOrigin -- "5. Real-time auth check + Stream Blob with CSP" --> BlobStore["Space-Isolated MediaBlob Store"]
    SandboxFrame -. "6. Whitelisted postMessage (resize / theme only)" .-> WorkspaceOrigin
```

#### 第一层：双轨源隔离硬约束（彻底消除跨产物共享源横向越权）

严禁多个 HTML 产物在开启 `allow-same-origin` 的状态下共享同一个浏览器源（Origin）。部署与运行期强制采用以下双轨之一：

| 隔离轨道 | 适用拓扑 | 源隔离实现 | `<iframe sandbox>` 强制属性 | 持久化存储与 `connect-src` 约束 |
| :--- | :--- | :--- | :--- | :--- |
| **轨道 A（推荐：每会话独立临时子域）** | `Profile B` / `Profile C`（配置泛域名 TLS 如 `*.sandbox.example.com`，无主站 Cookie） | 每次打开产物会话分配高熵随机一次性子域 `https://{ephemeral_session_id}.sandbox.example.com/`（会话结束即作废，绝不跨产物或跨 Space 复用同一子域） | 单文件：`sandbox="allow-scripts allow-downloads"`（不授予 `allow-same-origin`）；<br>多文件静态包（仅工作区内需相对 `fetch()` / ES Modules 时）：`sandbox="allow-scripts allow-same-origin allow-downloads"` | 禁止注册 Service Worker（服务端拒绝提供非 Manifest 脚本且不授权 SW 作用域），每次会话子域唯一使 `localStorage` / `IndexedDB` / `BroadcastChannel` 天然零横向共享；单文件强制 `connect-src 'none'`，多文件静态包限定 `connect-src 'self' data: blob:`（`'self'` 仅指向该会话唯一子域内的当前只读 Manifest 清单）。 |
| **轨道 B（单域名 / 本地 `Profile A` 降级：不透明源）** | 无泛域名通配 TLS 的单域名或本地单端口 / 独立端口部署 | 强制使用**不透明源（Opaque Origin `null`）**——单文件采用 `iframe srcdoc` 或独立端口；多文件静态包由服务端将静态子资源改写为无凭证只读能力链接或受控内联清单 | **统一强制 `sandbox="allow-scripts allow-downloads"`，严禁设置 `allow-same-origin`** | 不透明 `null` 源彻底禁用 `localStorage` / `IndexedDB` / `BroadcastChannel` / Service Worker 与同源读取；CSP 强制 `connect-src 'none'`。若某复杂多文件静态包依赖运行时动态 `fetch()` 相对 JSON，提示管理员配置轨道 A 泛域名沙箱，**绝不允许在共享源或主工作区同源下同时开启 `allow-scripts` 与 `allow-same-origin`**。 |

> **公开分享网关统一收敛约束（对齐 `PRD-00` §4.4 与 `PRD-05` §5.2）**：在独立只读公开分享网关渲染任意 HTML 产物时，外层 `iframe` 一律收敛为 `sandbox="allow-scripts allow-downloads"`，CSP 强制 `connect-src 'none'`、`form-action 'none'`，且禁止任何外部 HTTPS 资产放宽项。

#### 第二层：最小权限 `<iframe>` 禁止项与特性策略

- 明确移除与 `form-action 'none'` 冲突的 `allow-forms`；
- 明确禁止：`allow-top-navigation`、`allow-top-navigation-by-user-activation`、`allow-popups`、`allow-popups-to-escape-sandbox`、`allow-modals`、`allow-pointer-lock`；
- 附加属性：`referrerpolicy="no-referrer"`、`allow="camera 'none'; microphone 'none'; geolocation 'none'; payment 'none'; usb 'none'; clipboard-read 'none'; clipboard-write 'none'"`。

#### 第三层：统一 `csp_profile` 枚举与诚实外泄风险边界

全系统统一 `csp_profile` 枚举（明确承接 `PRD-04` §2.4 命名映射，消除跨模块分裂）：

| `csp_profile` 规范值 | 跨模块映射（`PRD-04` 兼容） | 默认 HTTP `Content-Security-Policy` 策略 | 适用场景与安全边界 |
| :--- | :--- | :--- | :--- |
| **`strict_offline`（默认）** | 对应 `PRD-04` `sandbox_scripts` | `default-src 'none'; script-src 'self' 'unsafe-inline' 'unsafe-eval' blob: 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline' data: blob:; img-src 'self' data: blob:; font-src 'self' data: blob:; media-src 'self' data: blob:; connect-src <'none' (单文件/轨道B/公开分享) \| 'self' data: blob: (仅轨道A多文件)>; worker-src blob:; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors <configured-workspace-or-share-origin>;` | 零外部网络访问，兼容绝大多数 AI 生成自包含可视化与交互原型。 |
| **`strict_offline_no_eval`** | 对应 `PRD-04` `strict_self` | 同 `strict_offline`，但移除 `'unsafe-inline'` 与 `'unsafe-eval'`（仅允许包内独立 `.js` / `.wasm` 脚本文件执行） | 高安全静态应用包。 |
| **`allow_https_static_media`** | 仅工作区 Web 安全面板显式开启（MCP 禁止直接设为此档位） | 同 `strict_offline`，但将 `img-src` / `font-src` / `style-src` 放宽为 `'self' https: data: blob:`；**永不放行远程 `script-src https:`**，`connect-src` 仍维持离线限制 | **诚实安全声明**：即使禁止外部脚本与 `connect-src`，放行 `img-src` / `style-src` 为 `https:` 仍存在脚本通过动态构造图片或样式 URL 查询串实现**旁路数据外泄（Side-Channel Exfiltration）**的风险。因此仅当目标 Space 的 `egress_policy.allow_artifact_external_media == true`（默认 `false`）且用户在安全面板完成二次风险确认（写审计日志）后方可开启；界面必须常驻醒目警示徽标「已放行外部 HTTPS 媒体（存在 URL 旁路外泄风险）」；**公开分享网关强制忽略此档位并降级为 `strict_offline`**。 |

所有沙箱响应同时强制附带：`X-Content-Type-Options: nosniff`、`Referrer-Policy: no-referrer`、`Cross-Origin-Opener-Policy: same-origin`、`Permissions-Policy: camera=(), microphone=(), geolocation=(), payment=(), usb=()`。

#### 第四层：受控 `postMessage` 通信白名单

- 仅支持两条最小化消息协议（JSON Schema 严格校验）：
  - 子 → 父：`{ type: "budde:artifact:resize", height: number }`（主界面校验 `event.source === iframe.contentWindow`、`event.origin` 与当前会话沙箱源匹配或受控不透明源，且 `height` 钳位在 `[180, 4000]`）；
  - 父 → 子：`{ type: "budde:theme:sync", theme: "light" | "dark" }`（允许产物可选响应主题切换）。
- 主界面忽略所有未注册消息类型，绝不向产物上下文传递任意 Token、节点内容或空间信息。

### 6.4 产物交互控件、源码检视、下载与公开分享 Fail-Closed 联动

1. **全屏交互模式（Fullscreen）**：
   - 支持从独立产物标签页或 Markdown 内联卡片一键进入视口全屏遮罩（可选切换浏览器原生全屏），右上角保留半透明可收起的极简悬浮操作条（标题、重载、退出全屏，`Esc` 立即退出并将焦点准确归还触发按钮、保持外层文档滚动位置偏移 `0px`）。
2. **源码检视与包文件浏览器（M1 收敛范围）**：
   - **单文件 `.html`**：在 `38px` 工具栏提供 `Preview | Source`（宽画布可展开 `Split`）；源码视图基于 CodeMirror 6 提供 HTML / CSS / JS 混合语法高亮、折叠与查找替换，支持直接修改保存（调用 `PUT /api/v1/nodes/{id}/artifact`，严格走 `expected_revision` 乐观锁与 `⌘S` 不可变检查点机制）。
   - **多文件静态包（M1）**：点击工具栏 `Source` 或右侧停靠栏「产物文件」展开 `288px` 面板，展示包内只读目录树（按目录折叠、标注 `entry_path` 入口徽标、显示每文件大小与 MIME）。点击任意文本文件（`.html` / `.css` / `.js` / `.json` / `.svg` / `.txt`）在主区只读高亮查看（单文件超过 `512 KiB` 时提示截断预览或下载查看）；更新多文件包内容通过「上传新版本替换」调用 `PUT /api/v1/nodes/{id}/artifact` 生成新的不可变 `HtmlArtifactBundle`（未改动文件直接复用同空间原 `MediaBlob`，零存储冗余）并递增 `Node.current_revision`。
3. **下载导出（Download）**：
   - 单文件产物：直接下载原始 `.html` 文件（文件名取规范化节点标题 + `.html`）。
   - 多文件静态包：服务端基于 `ArtifactFileEntry` 与 `MediaBlob` 实时流式打包输出标准 `.zip` 文件，保留完整相对目录结构，不夹带任何平台私有文件。
4. **公开分享与外部发布联动（严格对齐 `PRD-05` 单节点隔离与即时 `HTTP 410` 红线）**：
   - **空间出站策略强校验**：分享任意 HTML 产物节点或含内嵌产物的 Markdown 文档前，UI、HTTP API 与 MCP 统一强校验所属 Space `egress_policy.allow_public_share == true`。
   - **Markdown 内嵌 HTML 产物默认封闭（Fail-Closed）**：
     - 当所有者仅为 Markdown 文档创建**单节点范围（`scope_mode = single_node`）**公开分享时，正文内嵌的 `![[artifact_ULID]]` **默认禁止渲染、不签发令牌、不泄露目标标题**，统一降级渲染为只读占位提示：「内嵌交互产物未包含在本次公开分享范围内」。
     - 仅当满足以下任一显式授权条件时，公开分享网关才允许为该内嵌产物签发分享作用域渲染令牌：① 分享配置中经预检清单显式勾选授权「包含本文直接嵌入的 N 个同空间 HTML 产物」（持久化至 `PublicShare.included_embedded_node_ids`，且要求全部目标仍属当前空间未删除节点）；② 处于显式子树分享（`scope_mode = subtree`）且被嵌入产物属于已授权子树内。
   - **即时 `HTTP 410 Gone` 吊销与零缓存红线**：
     - 公开分享网关及沙箱侧的所有响应（页面、入口 HTML、全部子资源及分享资产）**一律强制携带 `Cache-Control: no-store, private, max-age=0`、`Pragma: no-cache`**，严禁设置任何短时缓存或公共缓存。
     - 沙箱端点在**每次请求**收到分享作用域能力令牌（绑定 `share_id`、`space_id`、`node_id`、`bundle_id`、`revision`）时，实时核验数据库（或同步失效的强一致状态）：`PublicShare.status == 'active'`、`expires_at IS NULL OR now() < expires_at`、`Space.egress_policy.allow_public_share == true`、`Node.deleted_at IS NULL`、`Node.space_id == share.space_id`（以及若为内嵌产物，仍位于有效授权集合内）。任一条件不满足立即返回 **`HTTP 410 Gone`**。
   - **外部发布联动**：通过声明式 Publish Target SPI（`ExternalPublication`）交付产物元数据或签名下载包，统一受 Space `allowed_publish_targets` 白名单管控。

---

## 7. API 与协议契约概要（与 `PRD-01` / `PRD-04` / `PRD-05` 完全对齐）

### 7.1 更新 Markdown 文档内容（统一端点、乐观锁与结构化错误信封）

- **请求**：`PUT /api/v1/nodes/{id}`（与 `PRD-01` §7.1 统一为同一端点，支持 `checkpoint_kind` 与 `change_summary`）

```json
{
  "expected_revision": 14,
  "title": "无损编辑器规格",
  "checkpoint_kind": "manual",
  "change_summary": "补全第三节语法预检与无损往返规则",
  "content_body": "# 标题\n\n正文内容与 ![[01JABCDEF1234567890ABCDEFG|display=card,height=480]]"
}
```

- **成功响应（`200 OK`）**：

```json
{
  "node_id": "01JNODE0000000000000000001",
  "current_revision": 15,
  "is_checkpoint": true,
  "checkpoint_kind": "manual",
  "content_hash": "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
  "updated_at": "2026-12-25T10:30:00Z"
}
```

- **并发冲突响应（`409 Conflict`）**（与 `PRD-01` §7.2 结构化错误信封及 `PRD-00` `REVISION_CONFLICT` 语义完全对齐）：

```json
{
  "error": {
    "code": "ERR_REVISION_CONFLICT",
    "message": "Expected revision 14 does not match current server revision 15.",
    "details": {
      "node_id": "01JNODE0000000000000000001",
      "expected_revision": 14,
      "latest_revision": 15,
      "latest_content_hash": "8f434346648f6b96df89dda901c5176b10a6d83961dd3c1ac88b59b2dc327aa4",
      "latest_author_type": "mcp_agent",
      "latest_checkpoint_kind": "mcp_patch",
      "latest_content_body": "# 标题\n\n由 MCP 写入的最新内容...",
      "latest_updated_at": "2026-12-25T10:29:52Z"
    }
  },
  "request_id": "req_01JFQ9Z5..."
}
```

### 7.2 媒体秒传预检、上传与按哈希读取

- **预检请求（仅非 `strip_exif` 场景调用）**：`POST /api/v1/spaces/{space_id}/media/preflight`

```json
{
  "sha256": "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
  "byte_size": 248310,
  "filename": "architecture-diagram.png"
}
```

- **预检命中响应（`200 OK`，排除 `deleting`，命中 `unreferenced` 已在事务内原子复活并刷新 `24h` 宽限期）**：

```json
{
  "exists": true,
  "blob_id": "01JBLOB0000000000000000009",
  "sha256": "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
  "mime_type": "image/png",
  "asset_ref": "assets/9f/9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08.png"
}
```

- **流式上传**：`POST /api/v1/spaces/{space_id}/media`（`multipart/form-data`，字段 `file` 与可选 `strip_exif=true`），服务端独立剥离 EXIF（如启用）并计算权威 `SHA-256` 幂等去重，返回 `201 Created`（附 `deduplicated: true | false`）。
- **工作区受权读取**：`GET /api/v1/spaces/{space_id}/media/by-hash/{sha256}`（及按 `blob_id` 读取 `GET /api/v1/spaces/{space_id}/media/{blob_id}`），强校验当前用户对该 Space 的读权限。

### 7.3 创建 / 更新 HTML 产物、只读包检视、安全配置与沙箱会话

1. **创建单文件或多文件产物节点**：`POST /api/v1/spaces/{space_id}/artifacts`
   - **首次上传（`multipart/form-data`）**：`parent_id`（可选，同空间任意 Markdown 或 HTML 产物 ULID）、`title`、`bundle_kind`（`single_file` | `multi_file`）、`entry_path`（可选）、`csp_profile`（默认 `strict_offline`）、`file`（`.html` 或 `.zip`）。
   - **多候选入口两阶段确认（`application/json`）**：当首次上传返回 `422 ERR_ARTIFACT_AMBIGUOUS_ENTRY`（携带 `staging_upload_id` 与 `candidate_entries[]`）后，客户端提交 `{ "staging_upload_id": "...", "entry_path": "report.html", "title": "...", "parent_id": "..." }` 完成入库，免重传 ZIP。
   - **成功响应（`201 Created`）**：

```json
{
  "node_id": "01JART00000000000000000001",
  "space_id": "01JSPC00000000000000000001",
  "parent_id": "01JNODE0000000000000000001",
  "kind": "html_artifact",
  "title": "Q4 压测交互仪表盘",
  "current_revision": 1,
  "bundle": {
    "id": "01JBND00000000000000000001",
    "bundle_kind": "multi_file",
    "entry_path": "index.html",
    "file_count": 14,
    "total_bytes": 1843200,
    "csp_profile": "strict_offline"
  }
}
```

2. **更新已有 HTML 产物内容（单文件在线编辑或全量替换上传）**：`PUT /api/v1/nodes/{id}/artifact`
   - 支持 `application/json`（单文件在线更新：`expected_revision`、`content_html`、`checkpoint_kind`、`change_summary`）或 `multipart/form-data` / `staging_upload_id`（全量替换多文件静态包，**强制必填 `expected_revision`**）；
   - 乐观锁冲突返回标准 `409 ERR_REVISION_CONFLICT`；成功生成新不可变 `HtmlArtifactBundle`（复用同空间未改动 `MediaBlob`）并递增 `current_revision`。
3. **只读检视多文件包清单与文本源码**：
   - `GET /api/v1/nodes/{id}/artifact/files?revision={rev}`：返回包内 `ArtifactFileEntry[]` 清单与 `entry_path`；
   - `GET /api/v1/nodes/{id}/artifact/files/content?path={relative_path}&revision={rev}`：校验 `path` 精确命中 Manifest 后返回只读文本内容（单文件 `> 512 KiB` 返回截断提示与下载指引）。
4. **受控修改产物安全策略（带审计）**：`PATCH /api/v1/nodes/{id}/artifact/security`
   - 请求：`{ "expected_revision": 3, "csp_profile": "allow_https_static_media", "confirm_external_media_risk": true }`；
   - 校验所属 Space `egress_policy.allow_artifact_external_media == true`（未开启则返回 `403 ERR_SPACE_EGRESS_FORBIDDEN`），更新并写入不可变审计事件 `artifact.csp_profile_updated`（仅限人类 Web 会话调用，MCP 禁止放宽）。
5. **签发短期独立沙箱预览会话**：`POST /api/v1/nodes/{id}/artifact-session`（可选 `revision` 查看历史版本产物）
   - **响应（`200 OK`）**：

```json
{
  "node_id": "01JART00000000000000000001",
  "revision_number": 1,
  "isolation_track": "ephemeral_subdomain",
  "sandbox_origin": "https://s-9k2m7p4x8v1q.sandbox.example.com",
  "entry_url": "https://s-9k2m7p4x8v1q.sandbox.example.com/s/eyJhbGciOi.../index.html",
  "sandbox_attr": "allow-scripts allow-same-origin allow-downloads",
  "csp_profile": "strict_offline",
  "expires_at": "2026-12-25T10:45:00Z"
}
```

---

## 8. 边界场景与异常处理矩阵

| 编号 | 边界场景 | 预期系统行为 |
| :--- | :--- | :--- |
| **EC-01** | **混合换行符（CRLF / LF）与只读浏览保真** | 仅在文档首次导入或编辑保存落库边界统一规范化为 `LF`；工作区内已入库 `LF` 文档在 `Edit ↔ Split ↔ Source` 无编辑切换 100% 字节级一致（`SHA-256` 相等）；只读浏览或粘贴含 `CRLF` 文本不触发自动置脏，仅在提交编辑时规范化落库且仅当内容 `content_hash` 变化才递增 `current_revision`。 |
| **EC-02** | **超大 Markdown 文档（`> 200 KiB` 或 `> 2,500` 顶级块）** | 自动降级以 `Source` 模式打开并弹出非阻断提示；若用户强切 `Edit` / `Split`，开启块级视口虚拟化，Mermaid 与嵌入 HTML 卡片均延迟至进入视口渲染。 |
| **EC-03** | **AI Agent 通过 MCP 并发修补或另一终端同时编辑文档** | 若本地洁净且非 IME 组合态，经 SSE 静默热更新；若本地存在未保存变更或处于中文 / 日文 / 韩文输入法组合态，挂起覆盖并触发 `409 ERR_REVISION_CONFLICT` / 冲突横幅，支持行级 Diff 合并，绝不丢弃任一方内容或打断选词上屏。 |
| **EC-04** | **文档内嵌入的 HTML 产物被删除或移至其他 Space** | 节点放入回收站或移出当前 Space 后，Markdown 内联卡片显示「目标产物不可用（已删除或无权访问）」占位并保留原 `![[ULID]]` 文本；从回收站恢复后自动恢复正常渲染；在单节点公开分享中，未显式授权的内嵌产物默认封闭降级占位。 |
| **EC-05** | **HTML 产物内脚本死循环或内存泄漏** | 独立沙箱进程 / 帧隔离，不阻塞主工作区 UI；卡片与产物栏始终提供可用「重载 / 暂停预览」控件；检测到连续崩溃或超时未响应时自动降级为「已暂停，点击重新加载」。 |
| **EC-06** | **单文档内嵌套超过 5 个交互式 HTML 产物卡片** | 首屏外卡片懒加载，活跃运行实例达 `5` 个后，后续卡片默认展示静态摘要封面 +「点击激活运行」按钮，防止浏览器渲染进程**内存耗尽（Out of Memory, OOM）**。 |
| **EC-07** | **ZIP 包内无 `index.html`、多层嵌套目录或存在多候选 `.html`** | 自动尝试剥离单一外层包装目录（如 `build/index.html` → `index.html`）；若剥离后存在多个顶级 `.html` 文件且未指定入口，服务端暂存校验通过的包并返回 `422 ERR_ARTIFACT_AMBIGUOUS_ENTRY`（含 `staging_upload_id` 与 `candidate_entries[]`），用户选定入口后提交确认即可入库，无需重传 ZIP。 |
| **EC-08** | **媒体上传中途断网、取消或命中 `gc_state = deleting`** | 客户端中止上传并移除占位；服务端丢弃不完整分片。Preflight 命中 `deleting` 时返回 `exists: false` 走真实上传并分配新 `blob_id` 与独立 `storage_key`，零并发断图。 |
| **EC-09** | **多文件 HTML 产物节点下挂子 Markdown 文档并导出（对齐 `PRD-06` `_bundle/` 布局）** | 导出为 Portable Workspace Bundle / Readable Mirror 时，产物入口映射为 `<slug>/index.html`，元数据为 `<slug>/_artifact.meta.yaml`，产物包私有静态子资源统一隔离在 `<slug>/_bundle/` 目录下（重写入口相对引用基准以保离线可用），挂在其下的子 Markdown 文档置于 `<slug>/<child_slug>.md`，彻底消除命名空间冲突；导入回流时无损还原树结构与包内相对路径。 |
| **EC-10** | **`Profile A` 单域名 / 单端口部署缺少泛域名沙箱** | 后端自动切换至第 6.3 节「轨道 B（不透明源）」：强制 `sandbox="allow-scripts allow-downloads"`（严禁 `allow-same-origin`）与 `connect-src 'none'`；对依赖动态相对 `fetch()` 的多文件包在 UI 明确提示配置独立泛域名沙箱，拒绝任何不安全降级。 |
| **EC-11** | **`Source → Edit` 存在未闭合围栏代码块或未闭合 YAML Frontmatter** | 预检拦截异常区段并封装为只读源码透传保护块，绝不吞并后续段落或置脏自动保存；文档栏弹出非阻断提示引导一键跳回 `Source` 异常行修复。 |
| **EC-12** | **含图片与多文件 HTML 产物的子树跨空间移动** | 按第 5.5 节在双空间顾问锁事务内原子物化目标空间 `MediaBlob` 并重绑定所有当前与历史 `NodeAssetRef` / `HtmlArtifactBundle` / `ArtifactFileEntry`，同时吊销原空间活跃公开分享（对齐 `PRD-05` §3.3.3）；迁移后零 `404`，原空间 GC 永不误删目标空间文件。 |

---

## 9. 安全威胁模型与纵深防御矩阵

| 威胁编号 | 威胁场景与攻击向量 | 潜在风险 | 强制防御控制 |
| :--- | :--- | :--- | :--- |
| **SEC-01** | **Markdown 原始 HTML / 链接 XSS 注入**：外部文档注入 `<script>`、`<img onerror=...>`、`javascript:alert(1)` 链接 | 主工作区会话窃取、越权调用工作区 API 或 MCP 配置接口 | 渲染层对所有 Raw HTML 与 Markdown 链接协议执行严格白名单清洗（仅允许 `http:`、`https:`、`mailto:`、相对路径与受控内部链接）；主工作区启用严格自身 CSP；存储层保留原始文本但不执行。 |
| **SEC-02** | **HTML 产物沙箱逃逸与跨产物横向越权**：恶意 HTML 尝试读取 `window.parent`、主站 `Cookie`，或利用共享沙箱源通过 `localStorage` / `BroadcastChannel` / Service Worker / 同源 `fetch()` 窃取另一 Space 产物数据 | 接管用户工作区或跨 Space 窃取机密交互式报告 | 强制双轨隔离：轨道 A 采用每产物会话唯一随机临时子域且禁止 Service Worker；轨道 B 与公开分享强制不透明 `null` 源（绝不设置 `allow-same-origin`）；严禁在共享源或主工作区同源下同时开启 `allow-scripts` 与 `allow-same-origin`；禁止 `allow-top-navigation` / `allow-forms`；`postMessage` 源与 Schema 白名单校验。 |
| **SEC-03** | **HTML 产物静默数据外泄（含媒体 URL 旁路外泄）**：不可信 HTML 通过 `fetch()` 或动态 `new Image().src` / `<script src=...>` 向外部攻击者外传敏感数据 | 隐私或业务敏感数据外泄 | 默认强制 `strict_offline`（无外部网络访问，单文件 / 轨道 B / 公开分享强制 `connect-src 'none'`、`form-action 'none'`、`Referrer-Policy: no-referrer`）；**永不放行远程 `script-src https:`**；可选 `allow_https_static_media` 档位须空间策略与单产物二次风险确认双重放行、显著标注 URL 旁路外泄风险且公开分享网关强制禁用。 |
| **SEC-04** | **压缩包路径穿越（Zip Slip）与符号链接攻击**：产物包内含 `../../etc/passwd` 或指向宿主机文件的 Symlink | 任意文件读写、越权暴露宿主机文件 | 服务端严格 POSIX 路径规范化校验（拒绝 `..`、反斜杠、绝对路径、盘符、NUL 字节、Symlink），且强制采用静态前端资产扩展名白名单整包拒绝非法文件；运行期仅通过 Manifest 查表读取 `MediaBlob`，从不拼接宿主机路径。 |
| **SEC-05** | **ZIP 炸弹与资源耗尽（DoS）**：极高压缩比归档包或海量小文件耗尽磁盘与内存 | 服务端 OOM 或存储写满 | 流式解压实时统计总字节（`≤ 150 MiB`）、文件数（`≤ 500`）、目录深度（`≤ 16`）、路径长（`≤ 512B`）与压缩比（`≤ 100:1`），超限立即中断清理。 |
| **SEC-06** | **SVG / HTML 伪装普通附件攻击**：上传恶意 SVG 或伪装扩展名的 HTML 文件并通过主站媒体 URL 打开 | 在主工作区同源下触发存储型 XSS | 服务端基于 Magic Bytes 判定真实 MIME；强制 `X-Content-Type-Options: nosniff`；SVG 返回 `Content-Security-Policy: default-src 'none'; sandbox` 且直接导航强制 `Content-Disposition: attachment`；普通媒体接口永不返回 `text/html`。 |
| **SEC-07** | **跨 Space SHA-256 秒传侧信道探测**：攻击者通过预检接口试探另一私密 Space 是否上传过某份机密文件 | 跨信任域信息存在性泄露 | 去重索引强制按 `(space_id, sha256)` 逻辑隔离，存储键独立空间化，预检接口仅查询当前已鉴权目标 Space 内记录。 |
| **SEC-08** | **公开分享内嵌产物越权暴露与撤销残留访问**：单节点分享隐式暴露未授权内嵌 HTML 产物，或撤销后重放沙箱 URL / 命中缓存继续读取 | 传递性机密泄露与 `HTTP 410` 吊销绕过 | 单节点公开分享对未显式授权的内嵌 `![[artifact_ULID]]` 默认封闭（Fail-Closed）；公开分享与分享侧沙箱端点全部强制 `Cache-Control: no-store, private, max-age=0`，每次请求实时核验 `PublicShare.status`、`expires_at`、`Space.egress_policy.allow_public_share` 与节点存活 / 归属，撤销即刻返回 `HTTP 410 Gone`。 |
| **SEC-09** | **富文本粘贴外链图片本地化拉取 SSRF 与资源耗尽**：恶意粘贴的 HTML 内含指向 `http://127.0.0.1`、`http://169.254.169.254`、内网服务或超大响应体的 `<img>` 地址 | 内网端口扫描、云元数据窃取或服务端线程与带宽打满 | 复用 `PRD-05` §6.2 SSRF IP 阻断网段（`127.0.0.0/8`、`::1`、`10.0.0.0/8`、`172.16.0.0/12`、`192.168.0.0/16`、`169.254.0.0/16`、`fe80::/10`、`fc00::/7`、`0.0.0.0/8`）；采用连接前 DNS 复检 + Pin IP 直连防 DNS 重绑定；仅允许 `http://` / `https://`、最多 `2` 跳重定向（每跳重检 IP）；单图超时 `10s`、流式字节上限 `20 MiB`、强制 Magic Bytes 仅放行安全位图 MIME；单次粘贴上限 `20` 张且每用户并发 `≤ 3`。 |

---

## 10. 可量化验收标准（Acceptance Criteria）

### 10.1 双模内核三视图无损 Markdown 编辑器

- **AC-01（未编辑零差异往返与换行符边界）**：
  - **Given** 一篇已入库规范化为 `LF`、同时包含 YAML Frontmatter（含未知自定义字段与注释）、GFM 表格（含自定义对齐与列宽）、引用式链接定义（`[spec][ref-1]`）、任务列表、Mermaid 图表、KaTeX 行内与块级公式、GFM Callout、`[[ULID|Alias]]`、`![[artifact_ULID|height=480]]` 以及原始 `<details>` HTML 块的复合文档；另有一篇包含 `CRLF` 换行符的未规范化导入测试文档；
  - **When** 对已入库文档连续切换 `Edit → Split → Source → Edit → Source` 共 10 次且不做编辑；另在 `Source` 粘贴含 `CRLF` 文本后先不保存、再提交保存；
  - **Then** 已入库文档全程不进入脏状态、不触发自动保存且最终文本 `SHA-256` 100% 一致；含 `CRLF` 文本仅在提交保存入库时规范化为 `LF`，且再次无编辑切换 `SHA-256` 100% 一致。
- **AC-02（局部编辑最小差异与跨容器拖拽合并）**：
  - **Given** 上述复合文档；
  - **When** ① 仅在 `Edit` 修改 1 个段落文字并勾选 1 个任务项；② 将某普通段落通过 `⋮⋮` 手柄拖入引用块容器内；
  - **Then** ① 文本 Diff 仅包含该段落行与 `[ ] → [x]` 变更，Frontmatter、引用式链接定义段、原始 HTML 块与其他未编辑块零变动；② 拖拽后仅受影响的源/目标顶级块按规范重序列化，其余块零变动且单次 `⌘Z` 完整复原。
- **AC-03（双栏分屏同步精度）**：
  - **Given** 一篇包含 30 个章节、多张高大图与 3 个 Mermaid 图表的长文档处于 `Split` 模式；
  - **When** 滚动左栏源码至任意章节或双击右栏预览任意段落；
  - **Then** 另一栏在 `≤ 200ms` 内按源码行映射定位至对应内容，且不发生双向循环抖动。
- **AC-04（不可变双向链接稳定性）**：
  - **Given** 文档 A 中存在 `[[ULID_B]]` 引用文档 B；
  - **When** 文档 B 修改标题并移动到递归树的另一层级父节点下；
  - **Then** 文档 A 在 `Edit` 与 `Split` 模式下自动展示文档 B 的新标题，点击正常跳转，且文档 A 源码中 `[[ULID_B]]` 保持不变。
- **AC-05（大文档保护降级与双阈值覆盖）**：
  - **Given** 在标准桌面浏览器（主线程 1x 无节流基线）下准备两篇测试文档：文档 1 体积 `250 KiB`（超过 `200 KiB` 阈值），文档 2 体积 `120 KiB` 但包含 `3,000` 个顶级列表 / 段落块（超过 `2,500` 块阈值）；
  - **When** 用户从文档树分别打开文档 1 与文档 2；
  - **Then** 两篇文档均在 `≤ 500ms` 内默认以 `Source` 模式完成首屏可交互渲染并展示非阻断降级提示；手动切入 `Edit` 时块级虚拟化生效，滚动帧耗时 P95 `≤ 16.7ms`。
- **AC-06（`Source → Edit` 未闭合语法非破坏性兜底）**：
  - **Given** 一篇含 20 个段落的文档，用户在 `Source` 模式第 3 段前键入未闭合围栏 ```` ```ts ````（或删除 Frontmatter 闭合 `---`）；
  - **When** 按 `⌘⇧M` 切换至 `Edit` 模式；
  - **Then** 预检将异常区段封装为只读源码透传保护块，后续 17 个段落不被吞并，内存权威源码字节不变，不额外置脏且提供一键跳回 `Source` 定位异常行按钮。

### 10.2 块级交互、斜杠命令与不可变修订检查点

- **AC-07（斜杠命令全覆盖与键盘流）**：
  - **Given** 光标位于 `Edit` 模式空行；
  - **When** 输入 `/mer` 并回车，或输入 `/art` 选择已有 HTML 产物；
  - **Then** 对应插入标准 `` ```mermaid `` 块或 `![[ULID|display=card,height=480]]` 卡片；输入 `/nonexistent` 后按 `Esc` 菜单关闭且原文保留。
- **AC-08（严格只追加不可变修订、`⌘S` 检查点与 `409` 冲突保护）**：
  - **Given** 用户打开 `r10` 版本文档并连续编辑触发多次自动保存（在 5 分钟内分别产生 `r11`、`r12`），随后外部 MCP 客户端将文档更新至 `r13`；
  - **When** ① 检视数据库 `node_revisions` 表；② 用户基于 `r12` 修改后停止输入 `1500ms` 触发自动保存（或按 `⌘S`）；
  - **Then** ① `r11` 与 `r12` 均为独立只追加不可变记录（零原地 `UPDATE` 折叠）；② 服务端返回 `HTTP 409` 标准结构化错误 `ERR_REVISION_CONFLICT`，前端暂停自动覆盖并弹出冲突条，经行级 Diff 合并后生成 `is_checkpoint = true` 的 `r14` 永久保留。
- **AC-09（跨视图 Undo / Redo 连续性）**：
  - **Given** 用户在 `Edit` 模式输入一段文本，切换至 `Source` 模式再追加一行文本；
  - **When** 连续按下两次 `⌘Z`；
  - **Then** 第一次撤销 `Source` 模式下的追加行，第二次经由统一历史栈边界帧撤销 `Edit` 模式下的输入，且两次 `⌘⇧Z` 可完整重做。

### 10.3 附件与媒体处理链路

- **AC-10（Space 内去重、跨 Space 隔离与防 `deleting` 竞态）**：
  - **Given** Space A 已上传附件 `F`（`SHA-256 = H`）；另有一对象 `F_del` 在 Space A 中处于 `gc_state = deleting`；
  - **When** ① 在 Space A 再次预检 `F`；② 在 Space B 预检 `F`；③ 在 Space A 预检并上传与 `F_del` 同哈希的文件；
  - **Then** ① Space A 命中秒传（`exists = true`）；② Space B 预检返回 `exists = false` 并建独立记录与独立 `storage_key`；③ 命中 `deleting` 时预检返回 `exists = false`，真实上传分配新 `blob_id` 与新 `storage_key`，旧删除任务不影响新对象读取。
- **AC-11（MIME 嗅探与恶意附件防护）**：
  - **Given** 一个包含 `<script>alert(1)</script>` 的 HTML 文件被改名为 `photo.png`；
  - **When** 用户尝试通过图片粘贴或媒体接口上传；
  - **Then** 服务端 Magic Bytes 检测识别真实类型为 `text/html`，拒绝作为图片入库；上传合法 `.svg` 时响应强制携带 `X-Content-Type-Options: nosniff` 与沙箱 CSP，主域直接导航强制下载。
- **AC-12（GC 单一事实源引用保护红线）**：
  - **Given** `B1` 在 `r1`（Markdown `NodeAssetRef`）中被引用而在 `r2` 移除；`B2` 为多文件 HTML 产物历史包 `ArtifactFileEntry` 引用的脚本；`B3` 被某固定版本公开分享（`pinned_revision`）锁定；`B4` 刚上传 `2 小时` 尚未入文；`B5` 无任何 `R1..R5` 引用且持续 `8 天`；
  - **When** 执行 GC 两阶段标记清除任务；
  - **Then** `B1`、`B2`、`B3`、`B4` 均 100% 保持完好可访问；仅 `B5` 被物理清理，且 Dry-Run 报告对象数与字节数与实际执行完全一致。

### 10.4 一等公民交互式 HTML 产物与纵深安全

- **AC-13（递归嵌套、双形态承载与两阶段入口选择）**：
  - **Given** 空间中存在 Markdown 文档 `M1`；以及一个包含 `report.html` 与 `slides.html` 两个顶级 `.html` 的 ZIP 包；
  - **When** 用户在 `M1` 内通过 `/new-artifact` 上传该 ZIP 包，在 `422 ERR_ARTIFACT_AMBIGUOUS_ENTRY` 弹窗选择 `report.html` 完成入库创建 `A1`，随后在文档树于 `A1` 下新建子 Markdown 文档 `M2`；
  - **Then** 第二阶段确认无需重传 ZIP 包即完成入库，`A1.parent_id == M1.id` 且 `M2.parent_id == A1.id`；`M1` 正文内联渲染 `A1` 卡片，点击「伴随标签页」在 `40px` 标签栏并排打开 `A1`。
- **AC-14（路径穿越、危险扩展名白名单与 ZIP 炸弹拦截）**：
  - **Given** 四个恶意构造的 ZIP 包：① 包含 `../evil.js`；② 包含指向 `/etc/hosts` 的 Symlink；③ 包含 `shell.php` 非白名单文件；④ 解压体积达 `300 MiB` 的高压缩比 Zip Bomb；
  - **When** 分别调用产物上传接口；
  - **Then** 四个请求均在服务端流式校验阶段被原子拒绝（`400` / `413` / `422`，③ 返回 `ERR_ARTIFACT_DISALLOWED_FILE_TYPE` 含违规路径），无任何文件写入持久存储或数据库。
- **AC-15（沙箱逃逸与默认离线 CSP 阻断）**：
  - **Given** 一个尝试执行 `window.parent.document.cookie`、读取主域 `localStorage`、向 `https://attacker.example/collect` 发起 `fetch()`、动态插入 `<script src="https://attacker.example/x.js">` 及执行 `top.location = "https://phishing.example"` 的测试 HTML 产物；
  - **When** 在主工作区标签页及 Markdown 内联卡片中加载该产物；
  - **Then** 全部五项操作均被浏览器同源策略、`sandbox` 属性与 `strict_offline` CSP 拦截，主工作区会话与页面状态零受影响。
- **AC-16（全屏焦点还原、M1 替换更新复用、下载与分享 `HTTP 410` 撤销）**：
  - **Given** 空间已开启 `egress_policy.allow_public_share = true`，且多文件 HTML 产物 `A1`（含 10 个文件）已生成公开分享链接；
  - **When** ① 用户在距顶部滚动 `480px` 处点击全屏并按 `Esc` 退出；② 仅修改其中 `styles.css` 后通过 `PUT /api/v1/nodes/{id}/artifact` 上传新包替换；③ 点击下载 `.zip`；④ 通过公开分享链接访问后立即撤销该分享并在 `1s` 内重放原分享 URL 及已提取的沙箱子资源 URL；
  - **Then** ① 退出全屏后焦点准确归还全屏触发按钮且外层文档滚动位置偏移为 `0px`；② 生成新 `HtmlArtifactBundle` 与 `current_revision + 1`，未改动的 9 个文件 100% 复用原 `MediaBlob`（新增 Blob 仅 1 个）；③ 下载的 `.zip` 保持原相对目录结构可本地离线打开；④ 撤销后分享主页面与先前签发的产物沙箱 URL 均立即返回 `HTTP 410 Gone` 且响应头携带 `Cache-Control: no-store, private, max-age=0`。
- **AC-17（纯文档、`_bundle/` 布局与零锁定导出合规）**：
  - **Given** 未纳入生命周期管理的纯 Markdown 文档与下挂子 Markdown 文档的多文件 HTML 产物，另有一篇 3 层深度的子 Markdown 文档引用了图片；
  - **When** 检视界面元素并将其所属 Space 导出为 Portable Workspace Bundle；
  - **Then** 主编辑区、工具栏与 Frontmatter 中零任务管理字段污染；深层子文档正文图片引用已确定性重写为 `../../../assets/<prefix_2>/<sha256>.<ext>` 离线打开全部显图；多文件 HTML 产物私有资源隔离在 `<slug>/_bundle/` 下与子文档 `<slug>/<child>.md` 零冲突。

### 10.5 跨空间安全、隔离红线与离线协同（补齐蓝方证伪防线）

- **AC-18（跨空间移动资产与产物包原子保全及原空间 GC 防误删）**：
  - **Given** `Space_A` 中文档 `M1` 引用 5 张图片并下挂多文件 HTML 产物 `A1`（含 2 条历史修订）；
  - **When** 将 `M1` 及其子树跨空间移动至 `Space_B`，随后在 `Space_A` 模拟推进宽限期超过 `7 天` 并执行完整两阶段 GC；
  - **Then** 移动后 `M1` 在 `Space_B` 中全部 5 张图片、`A1` 当前版本及全部历史修订 100% 正常加载（零 `404`）；`Space_A` 执行 GC 清理原空间无引用旧对象后，`Space_B` 中已迁移文档、产物与历史修订仍 100% 完好可访问。
- **AC-19（跨 HTML 产物横向隔离与单域名不透明源防御）**：
  - **Given** `Space_Private` 的机密多文件产物 `A_priv` 与 `Space_Public` 的测试产物 `A_evil`（尝试通过 `localStorage`、`BroadcastChannel`、Service Worker 注册及 `fetch()` 读取 `A_priv` 资源 URL）；
  - **When** 在轨道 A（每会话独立临时子域）与轨道 B（单域名降级）下分别同时打开 `A_priv` 与 `A_evil`；
  - **Then** 轨道 A 下两者位于不同临时子域 origin，轨道 B 下两者均为不透明 `null` 源；`A_evil` 对 `A_priv` 的全部存储探测、信道监听、SW 劫持与跨产物 `fetch()` 拦截率均为 `100%`。
- **AC-20（单节点公开分享内嵌产物默认封闭与显式授权吊销）**：
  - **Given** `Space_S` 开启 `allow_public_share = true`，文档 `M1` 内嵌同空间未单独分享的敏感 HTML 产物 `![[A_internal]]`；
  - **When** ① 为 `M1` 创建默认单节点公开分享并匿名访问；② 显式勾选授权包含 `A_internal` 后访问，随后将 `A_internal` 移入回收站或移至其他 Space 并立即重放已获取的 `A_internal` 沙箱 URL；
  - **Then** ① 公开页不加载 `A_internal`、不签发令牌且不泄露其标题，仅展示默认封闭占位提示；② 移入回收站或跨空间后，已提取的沙箱 URL 在下一次请求即刻返回 `HTTP 410 Gone` 且响应带 `Cache-Control: no-store, private, max-age=0`。
- **AC-21（富文本外链图片本地化 SSRF 拦截与 `strip_exif` 去重一致性）**：
  - **Given** 剪贴板粘贴的富文本含指向 `http://127.0.0.1:8080/secret.png`、`http://169.254.169.254/latest/meta-data` 及公网重定向至 `10.0.0.1` 的恶意图片 URL；另准备两张视觉完全相同但携带不同 GPS EXIF 坐标的 JPEG 图片；
  - **When** ① 触发外链图片本地化拉取；② 开启 `strip_exif=true` 先后上传两张 JPEG；
  - **Then** ① 全部 3 个私网 / 重定向目标均在连接前被 SSRF 防线拦截，零请求发出至内网；② 两张 JPEG 经服务端剥离 EXIF 后计算得到相同权威 `SHA-256`，第二次上传返回 `deduplicated: true` 且共享同一 `MediaBlob`，下载检验确认 GPS EXIF 已完全清除。
- **AC-22（离线草稿登出清理与多端 SSE 热更新 / IME 组合态保护）**：
  - **Given** 浏览器 A 打开文档 `r5`，且分别测试：① 浏览器 A 洁净无修改；② 浏览器 A 正在中文输入法组合态输入拼音候选词尚未上屏；③ 浏览器 A 断网编辑产生离线 `IndexedDB` 草稿后执行主动登出；
  - **When** 浏览器 B 提交 `r6` 触发 SSE `node.revision_committed`，以及在场景 ③ 点击登出；
  - **Then** ① 浏览器 A 在 `≤ 2s` 内静默热更新至 `r6` 且滚动条位置不变；② 组合输入不被打断，候选词完整上屏后进入冲突横幅闭环不丢字；③ 登出后检验 `IndexedDB` 目标草稿表记录数为 `0`。
