# 板块一：空间隔离、递归文档树与版本内核 PRD（`01-workspace-and-node-core.md`）

| 属性 | 值 |
| :--- | :--- |
| **文档编号** | `PRD-01` |
| **所属层级** | `L0` 文档内核层（承接 `L1/L2` 扩展契约） |
| **目标产品** | Budde Workspace |
| **关联规格** | [`00-master-prd.md`](./00-master-prd.md)、[`02-dual-mode-editor-and-artifacts.md`](./02-dual-mode-editor-and-artifacts.md)、[`03-lifecycle-management.md`](./03-lifecycle-management.md)、[`04-ai-native-and-mcp.md`](./04-ai-native-and-mcp.md)、[`05-sharing-and-external-publishing.md`](./05-sharing-and-external-publishing.md)、[`06-storage-sync-and-portability.md`](./06-storage-sync-and-portability.md)、[`DESIGN.md`](../../DESIGN.md) |
| **状态** | 基线定稿（Baseline Approved — Converged） |

---

## 1. 模块定位、边界与核心不变量

### 1.1 职责定位

本规格定义 Budde Workspace 的 **`L0` 空间与节点内核**：覆盖多空间信任域（Trust Domain）、任意深度递归文档树（Recursive Document Tree）、不可变标识双向链接（Bidirectional Links）、中英文混合全文检索与命令面板（Command Palette）、多标签工作区（Multi-Tab Workspace）、单用户多端实时同步，以及只追加不可变修订快照（Append-Only Immutable Revision Snapshot）与乐观并发控制（Optimistic Concurrency Control, OCC）。

本模块向上层 `L1/L2` 能力提供统一的领域原语与边界约束，并**严格保持 `L0` 纯粹性**：不向纯文档节点注入项目管理字段，不耦合任何特定外部发布平台，不假设宿主部署拓扑或第三方私有存储实现。

```mermaid
flowchart LR
    PRD01["PRD-01 L0 空间、递归文档树与版本内核"]
    PRD02["PRD-02 三模式编辑器与 HTML 产物沙箱"]
    PRD03["PRD-03 正交生命周期管理 (1:0..1)"]
    PRD04["PRD-04 原生 MCP 与评审闭环"]
    PRD05["PRD-05 出站策略、公开分享与发布 SPI"]
    PRD06["PRD-06 存储镜像同步与便携包规范"]

    PRD01 -->|"Node 正文/产物引用与 Revision 契约"| PRD02
    PRD01 -->|"Node ULID、lifecycle_enabled 与跨空间迁移契约"| PRD03
    PRD01 -->|"expected_revision 锁与空间作用域隔离"| PRD04
    PRD01 -->|"Space egress_policy 与跨空间强制吊销契约"| PRD05
    PRD01 -->|"递归树拓扑、slug 白名单与便携包排序映射"| PRD06
```

### 1.2 核心领域不变量（Non-Negotiable Invariants）

1. **不可变全局标识（Immutable ULID）**：每个 `Space`、`Node`、`NodeRevision` 均在创建时分配全局唯一且按时间单调有序的**通用唯一字典序标识符（Universally Unique Lexicographically Sortable Identifier, ULID）**，终生不可变更。重命名、移动层级或跨空间迁移均不改变 `Node.id`。
2. **文档优先与无刚性纯文件夹（Document-First & No Folder-Only Containers）**：`L0` 内核仅定义承载真实内容的两类节点形态（`node_kind`: `markdown` 与 `html_artifact`，创建后不可变）。任意 `Node` 均可通过 `parent_id` 承载子文档（Document-Under-Document Nesting），不存在无法撰写正文或无法被链接的纯文件夹容器。
3. **正交生命周期零污染（Orthogonal 1:0..1 Lifecycle）**：`Node` 核心表与基础视图不包含任何阶段流转、优先级或截止日期字段。生命周期能力由 `PRD-03` 的 `NodeLifecycle` 表以 `1:0..1` 外键独立挂载，并受 `Space.lifecycle_enabled` 开关控制；`PRD-03` 中的轻量捕获想法卡在 `L0` 层仍存储为标准 `markdown` 节点，仅通过 `L1` 捕获呈现状态标记实现原位展开，不扩展 `L0` 的 `node_kind` 枚举。
4. **空间出站策略单一裁决（Uniform Egress Enforcement）**：`Space.egress_policy`（完整 8 字段契约见第 2.2 节，与 `PRD-05` 双向对齐）是公开分享与外部发布的唯一授权前置条件，在 Web UI、HTTP API 与流式 HTTP **模型上下文协议（Model Context Protocol, MCP）**三条入口强制执行同一套服务端裁决逻辑。
5. **只追加不可变修订与强制乐观锁（Append-Only Revisions & Mandatory Revision Guard）**：任何修改节点正文或标题的写路径（人类编辑、多端同步、MCP 章节修补、周期追加）均须校验 `expected_revision` 并追加写入不可变 `NodeRevision` 快照（一经落库永不物理删除，仅随节点永久清除级联释放），杜绝静默覆盖（Silent Overwrite）与历史深链接失效。
6. **无损可迁移性（Zero Lock-In Compatibility）**：核心树结构、`Node.slug` 字符白名单、双向链接语法与节点元数据均能无损映射至标准目录树 + YAML Frontmatter + 相对路径 `assets/` 的开放可移植工作区包（Portable Workspace Bundle）规范（见 `PRD-06`）。

### 1.3 工作区界面布局基线映射

本模块所有交互严格落位在 `PRD-00` §5.2 收敛的桌面端六区几何基线与 `DESIGN.md` 飞书精度日光语义令牌（支持多主题令牌无缝扩展）之中：

| 布局区域 | 固定尺寸 | 本模块（`PRD-01`）承载的核心交互 |
| :--- | :--- | :--- |
| **左侧停靠导轨（Left Dock Rail）** | `42px` 宽（常驻） | 严格遵循 `PRD-00` §5.2 顶层功能视图入口：文档树视图、可选生命周期视图（仅当前空间 `lifecycle_enabled = true` 时呈现）、Agent Inbox、全局检索（`⌘K`）、回收站与系统设置（不将全部空间列表平铺于 `42px` 导轨中） |
| **单空间递归文档树（Focused Space Tree）** | `248px` 宽（可调 `200px–360px` / 可折叠） | **顶部单空间选择器 `[Space ▾]`**（展示当前空间图标、名称与出站策略微标；点击展开空间切换列表、空间拖拽排序与空间管理抽屉、新建根文档）；主体承载无限递归文档树（展开/折叠、拖放重排、右键上下文菜单、聚焦子树） |
| **顶部多文档标签栏（Multi-Document Tab Bar）** | `40px` 高（常驻） | 多文档标签切换、预览标签/常驻标签、固定标签（Pin）、未保存状态（Dirty）圆点、跨空间语义色点标识、新建与恢复已关闭标签 |
| **紧凑文档工具栏（Compact Doc Bar）** | `38px` 高 | 左侧祖先面包屑导航（`Space / 祖先 / 父文档 / 当前文档`）；中右区三模式切换（`Edit \| Split \| Source`）、修订历史入口、分享/发布与更多操作菜单 |
| **按需右侧停靠面板（Right Dock Panel）** | `288px` 宽（默认收起） | 反向链接（Backlinks）与出链清单、修订历史时间线、文档属性与空间策略摘要（与 `PRD-02`/`03`/`04`/`05` 共用按需停靠槽位） |
| **右侧停靠导轨（Right Dock Rail）** | `42px` 宽（常驻） | 与左侧导轨对称，按需切换右侧面板页签（大纲、反向链接、修订历史、评审/评论、生命周期属性、分享/发布） |
| **底部状态栏（Bottom Status Bar）** | `26px` 高（常驻） | 当前空间出站策略徽标、SSE 实时连接状态（在线/重连中/离线）、当前修订号（`Rev #N`）与自动保存状态、字数统计 |

---

## 2. 空间信任域与治理策略（Space Trust Domains）

### 2.1 空间领域模型（`Space`）

**空间（Space）**是 Budde Workspace 的顶层安全边界与信息组织隔离域（Trust Domain）。每个 `Node` 必须且仅能归属于一个 `Space`。

| 字段名 | 类型 | 约束与默认值 | 说明 |
| :--- | :--- | :--- | :--- |
| `id` | `CHAR(26)` (`ULID`) | `PRIMARY KEY`, 不可变 | 空间唯一标识 |
| `slug` | `VARCHAR(64)` | `UNIQUE`（活跃空间内，部分唯一索引 `WHERE status != 'trashed'`）, `^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$` | 空间短标识，用于深链接、搜索过滤 `space:<slug>` 及镜像根目录名 |
| `name` | `VARCHAR(80)` | `NOT NULL`, 非空去首尾空格 | 空间显示名称 |
| `description` | `VARCHAR(500)` | 默认 `""` | 空间用途说明 |
| `icon` | `JSONB` | 受控结构校验，默认 `{ "type": "lucide", "value": "book-open", "color_token": "blue" }` | 空间图标与语义色令牌（校验约束见 2.1.1），展示于 `248px` 树顶空间选择器与跨空间标签微标 |
| `sort_order` | `VARCHAR(64)` | `NOT NULL`, Base62 分数索引 | 决定空间切换器抽屉中的排列顺序 |
| `policy_preset` | `ENUM` | `strict_private \| standard \| publish_ready \| custom` | 策略预设类型；手工覆写细项后自动转为 `custom` |
| `egress_policy` | `JSONB` | `NOT NULL` | 空间出站策略完整 8 字段对象（与 `PRD-05` §2.2.1 一致，结构见 2.2） |
| `lifecycle_enabled` | `BOOLEAN` | `NOT NULL`, 默认 `false` | 空间级生命周期模块开关（DB/API 规范字段为 `enabled_modules.lifecycle`，对齐 `PRD-00`/`PRD-03`/`api/openapi.yaml`） |
| `lifecycle_config_version` | `INTEGER` | `NOT NULL`, 默认 `0` | 生命周期配置乐观锁版本号（由 `PRD-03` 维护） |
| `status` | `ENUM` | `active \| archived \| trashed`，默认 `active` | 空间生命周期状态 |
| `archived_at` | `TIMESTAMPTZ` | 可空 | 归档时间戳（UTC） |
| `deleted_at` | `TIMESTAMPTZ` | 可空 | 软删除进入回收站时间戳（UTC） |
| `purge_after_at` | `TIMESTAMPTZ` | 可空 | 计划物理清除时间（默认 `deleted_at + 30 days`） |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL` | 创建时间（UTC） |
| `updated_at` | `TIMESTAMPTZ` | `NOT NULL` | 最近更新时间（UTC） |

#### 2.1.1 `icon` 载荷校验约束（`Space.icon` 与 `Node.icon` 共用）

- `type`：仅允许 `"lucide"` 或 `"emoji"`。
- `value`：
  - 当 `type == "lucide"` 时，必须命中受控 Lucide 图标名白名单（`^[a-z0-9-]{1,40}$`）；
  - 当 `type == "emoji"` 时，仅允许单个规范化 Emoji 字素簇（UTF-8 编码不超过 `16` 字节，禁止控制字符与 HTML 元字符）。
- `color_token`（`Space.icon` 必填，`Node.icon` 可选）：仅允许 `DESIGN.md` 受控语义色板枚举（`blue`、`teal`、`green`、`amber`、`orange`、`rose`、`purple`、`slate`），严禁写入任意十六进制色值或 CSS 注入串。

### 2.2 出站策略完整结构与三套信任域预设（Policy Presets）

`Space.egress_policy` 以 `PRD-05` §2.2.1 为权威字段全集，空间创建时强制初始化为最小暴露默认值：

```json
{
  "allow_public_share": false,
  "allowed_publish_targets": [],
  "require_share_password": false,
  "default_share_ttl_hours": null,
  "max_share_ttl_hours": null,
  "allow_raw_markdown_download": true,
  "require_human_approval_for_mcp_egress": true,
  "policy_version": 1
}
```

> **字段职责说明**：`policy_version` 作为策略乐观锁版本号，每次出站策略更新单调自增；`allow_public_share`、`allowed_publish_targets`、`require_share_password`、`max_share_ttl_hours`、`allow_raw_markdown_download`、`require_human_approval_for_mcp_egress` 共同构成空间出站安全基线（详细校验规则见 `PRD-05` §2.2.1 与 §3.2）。

系统内置三套开箱即用的信任域预设，创建空间时必须显式选择其一（默认选中 `strict_private`）：

| 策略预设 | 中文标签 | `allow_public_share` | `allowed_publish_targets` | `require_share_password` | `require_human_approval_for_mcp_egress` | 典型使用场景 |
| :--- | :--- | :---: | :--- | :---: | :---: | :--- |
| `strict_private` | **严格私密** | `false` | `[]`（强制空集） | `false`（不适用） | `true` | 个人隐私记录、财务与凭据备忘、未成熟草稿、私密日记 |
| `standard` | **标准隔离** | `true` | `[]`（默认禁止外部推送） | `false`（可按需收紧） | `true` | 个人知识库、研究笔记、项目设计稿（允许按需生成单节点受控只读分享链接） |
| `publish_ready` | **可发布域** | `true` | `["<target_id>", ...]`（显式白名单） | `false` | `true`（可配置放行草稿） | 公开技术专栏、对外文档站草稿、向外部通用 Webhook/HTTP 目标发布的内容域 |

> **自定义覆写（`custom`）与跨空间安全判定**：
> 当用户在高级设置中单独调整 `egress_policy` 任意字段使其偏离三套预设默认值时，`policy_preset` 自动标记为 `custom`。跨空间移动的出站边界检查绝不依赖预设名称，而是逐项对比全部安全基线字段（详见第 3.5.2 节）。

### 2.3 出站策略变更的联动与三端一致裁决

1. **三端一致裁决（Web UI / HTTP API / MCP）**：
   - 所有公开分享与外部发布入口均须经过服务端统一领域守卫校验目标节点所属空间的实时 `egress_policy`。
   - 当 `allow_public_share == false` 或 `target_id ∉ allowed_publish_targets` 或 `allow_raw_markdown_download == false` 被触发时，HTTP API 统一返回 `403 Forbidden`（标准错误码 `SPACE_EGRESS_FORBIDDEN`，并在 `error.details.policy_field` 精确指明受阻字段，与 `PRD-00` §4.5 完全一致），MCP 工具返回 `isError: true` 且携带同一错误码 `SPACE_EGRESS_FORBIDDEN`。
2. **关闭公开分享（`allow_public_share: true -> false`，与 `PRD-05` §3.3.1 严格对齐）**：
   - 若该空间存在 `active` 状态的 `PublicShare` 记录（计数 `N > 0`），且请求未携带明确的 `cascade_action`，服务端拒绝修改并返回 `409 Conflict`（`ACTIVE_SHARES_EXIST`），响应附带 `active_share_count` 与受影响节点摘要。
   - 用户确认收紧时必须在两种级联模式中二选一：
     - **`suspend`（默认）**：在同一事务内将 `allow_public_share` 置为 `false` 并将全部活跃分享置为 `suspended_by_policy`。公开分享网关**即时返回 `HTTP 410 Gone`**（`Cache-Control: no-store`）。即使日后重新开启 `allow_public_share = true`，被暂停的链接**绝不自动恢复对外访问**，须由所有者在分享管理中心显式逐项或批量确认恢复。
     - **`revoke_all`**：在同一事务内将全部活跃与暂停分享永久置为 `revoked`（`revoke_reason = 'policy_cascade'`），不可逆。
   - **运行时双重兜底**：公开分享网关在每次请求均联查 `spaces.egress_policy->>'allow_public_share' = 'true'` 与 `public_shares.status = 'active'`，确保策略落库瞬间即返回 `HTTP 410 Gone`。
3. **移除外部发布目标（从 `allowed_publish_targets` 移除 `target_id`，与 `PRD-05` §3.3.2 严格对齐）**：
   - 若存在关联该 `target_id` 且处于 `pending` 或 `synced` 的 `ExternalPublication`，未确认前返回 `409 Conflict`（`ACTIVE_PUBLICATIONS_EXIST`）。
   - 确认后：中止全部在途/重试中的 `pending` 任务（标记为 `failed`），立即阻断该空间向该目标发起任何新 `draft` 或 `publish` 请求；保留既有 `ExternalPublication` 历史元数据（不自创额外枚举状态），并允许管理员按 `allow_unpublish_on_existing`（默认 `true`）保留对已发布远端内容的一次性 `unpublish` 下线通道。
4. **策略放宽（Relaxing）原则**：
   - 放宽任意出站安全基线（例如开启 `allow_public_share`、新增 `allowed_publish_targets`、关闭 `require_share_password`、放宽 `max_share_ttl_hours`、开启 `allow_raw_markdown_download` 或关闭 `require_human_approval_for_mcp_egress`）须携带 `confirm_policy_relaxation: true` 与 `expected_policy_version`；放宽后空间内既有文档**保持未分享、未发布默认态**。

### 2.4 空间级生命周期模块开关（`lifecycle_enabled`）

- `Space.lifecycle_enabled`（布尔列，默认 `false`）：控制该空间是否启用 `PRD-03` 正交生命周期能力（Pool / Active / Board / Archive 视图及节点单行属性栏）。
- **无损可逆切换**：
  - 当 `lifecycle_enabled == false` 时：前端隐藏该空间的生命周期入口与「+ 纳入推进」控件；后端 HTTP API 与 MCP 工具对该空间的生命周期写操作统一返回 **`403 Forbidden`（`LIFECYCLE_DISABLED_IN_SPACE`）**（与 `PRD-03` §1.2.3 严格一致）。
  - 数据库中已存在的 `NodeLifecycle`、`ItemType`、`LifecycleStage` 与 `LifecycleEvent` 记录**完整保留、不做物理删除**。重新开启 `lifecycle_enabled = true` 后全部原样恢复。

### 2.5 空间排序、归档与安全删除规则

1. **创建与排序**：
   - 工作区初始化时自动创建默认空间（名称 `Personal`，`slug: "personal"`，预设 `strict_private`，`lifecycle_enabled: false`）。
   - 用户在 `248px` 文档树顶部的空间选择器抽屉中拖放调整空间顺序，更新 `Space.sort_order`（Base62 分数索引），并通过实时事件同步至其他已打开终端。
2. **空间归档（Archive）与安全止损豁免**：
   - 将 `status` 置为 `archived` 并写入 `archived_at`。
   - **内容只读冻结**：禁止创建、编辑、移动、重命名、软删除该空间下任何 `Node` 或修改其生命周期状态，禁止空间作用域 MCP 令牌对该空间执行任何写入（返回 `403 Forbidden` / `SPACE_ARCHIVED_READONLY`）。
   - **安全止损操作永久豁免（Security Kill-Switch Exemption）**：即使空间处于 `archived` 只读态，工作区所有者**始终有权无需解冻即直接执行安全收紧操作**——包括收紧 `egress_policy`（关闭 `allow_public_share`、缩减 `allowed_publish_targets`、强化密码或有效期上限）、吊销任意活跃或暂停的 `PublicShare` 链接、中止待发发布任务或对既有 `synced` 发布执行 `unpublish` 下线，以及撤回/剥离指向该空间的 MCP API 令牌权限。
   - 归档空间默认折叠至空间选择器底部的「已归档空间」分组，全文检索默认排除（可通过 `in:archived` 显式检索）；归档确认弹窗默认提供「同时暂停/吊销全部活跃公开分享」选项，支持随时一键取消归档（Unarchive）。
3. **空间两阶段安全删除（Two-Phase Safe Deletion）**：
   - **禁止删除或归档最后一个活跃空间**：若当前工作区仅剩 1 个 `active` 空间，返回 `409 Conflict`（`LAST_ACTIVE_SPACE`）。
   - **前置预检（`GET /api/v1/spaces/{id}/delete-preflight`）**：返回活跃文档总数、回收站文档数、活跃与暂停公开分享数、关联 `ExternalPublication` 数、未处理 Agent Inbox 提案数、绑定该空间的活跃 MCP 令牌数。
   - **第一阶段：软删除（Soft Delete Space）**：
     - 必须由用户输入精确空间名称作为二次确认（请求携带 `confirm_space_name`）。
     - 在单事务内原子完成：
       1. 将 `Space.status` 置为 `trashed`，记录 `deleted_at` 与 `purge_after_at`（默认 30 天后）；
       2. 立即永久吊销该空间下全部活跃与暂停的 `PublicShare`（`revoke_reason = 'policy_cascade'`，分享网关即时返回 `HTTP 410 Gone` + `Cache-Control: no-store`）；
       3. 立即撤回或剥离所有 MCP API 令牌对该空间的访问授权；
       4. 取消全部尚未执行的异步外部发布队列任务。
     - **冷静期恢复规则（Restore Space）**：
       - 在 30 天冷静期内支持完整恢复空间（`POST /api/v1/spaces/{id}/restore`）；
       - **`slug` 冲突自动消解**：若该空间原 `slug` 已被新建活跃空间占用，服务端自动追加确定性后缀（如 `<old-slug>-restored-<4位随机Base36>`），并在响应中返回 `slug_renamed: true` 与 `slug` 供 UI 明确提示；
       - **安全权限不自动复苏**：恢复后，原已吊销的公开分享链接与原已撤回/剥离的 MCP 令牌授权**均保持失效态**，须由所有者显式重新创建分享或重新签发/授权令牌，彻底防止误删恢复引发隐性数据暴露。
   - **第二阶段：永久物理清除（Permanent Purge）**：
     - 到期由后台清理任务执行，或在空间回收站内由用户再次输入空间名称手动触发。
     - 彻底清除空间及其下所有 `Node`、`NodeRevision`、`NodeLifecycle`、`MediaBlob`、`HtmlArtifactBundle`、评论、搜索索引，将跨空间指向已清除节点的外部 `node_links` 标记为 `target_state = 'purged'`，并异步回收底层对象存储文件与可读镜像目录。

---

## 3. 递归文档树与节点内核（Recursive Document-Under-Document Node Model）

### 3.1 节点领域模型（`Node`）

| 字段名 | 类型 | 约束与默认值 | 说明 |
| :--- | :--- | :--- | :--- |
| `id` | `CHAR(26)` (`ULID`) | `PRIMARY KEY`, 不可变 | 节点全局唯一不可变标识，作为双向链接、深链接与外键锚点 |
| `space_id` | `CHAR(26)` (`ULID`) | `NOT NULL`, FK → `spaces(id)` | 所属空间 ID；任意活跃父子边两端必须保持同一 `space_id` |
| `parent_id` | `CHAR(26)` (`ULID`) | 可空, FK → `nodes(id)` | 父文档 ID；`NULL` 表示空间根层级节点（或软删除批次根）；同空间任意 `markdown` 或 `html_artifact` 均可作为父节点 |
| `node_kind` | `ENUM` | `markdown \| html_artifact`, 创建后不可变 | 文档内容形态（与 `PRD-02` 一致；不含 `folder` 类型） |
| `title` | `VARCHAR(255)` | `NOT NULL`, 默认 `"Untitled"` | 文档标题 |
| `slug` | `VARCHAR(128)` | `NOT NULL`, 满足安全白名单正则，同 `(space_id, parent_id)` 活跃节点内自动消重 | 面向可读 URL 与镜像导出的短名称（校验规则见 3.1.1） |
| `icon` | `JSONB` | 可空，遵循 2.1.1 校验约束 | 可选文档图标（Emoji / Lucide 名称），未设时按 `node_kind` 展示默认图标 |
| `sort_order` | `VARCHAR(64)` | `NOT NULL`, Base62 分数索引 | 同一 `(space_id, parent_id)` 下的兄弟节点排序键（便携包导出映射规则见 3.4） |
| `markdown_body` | `TEXT` | 可空（`node_kind = 'markdown'` 时 `NOT NULL`） | 当前最新版本标准 Markdown 正文（与 `PRD-02` §2.1 一致；单文档写路径硬上限 `2 MiB`，可配至 `5 MiB`） |
| `active_artifact_bundle_id` | `CHAR(26)` (`ULID`) | 可空（`node_kind = 'html_artifact'` 时 `NOT NULL`）, FK → `html_artifact_bundles(id)` | 指向当前生效的不可变 HTML 产物包版本（与 `PRD-02` §2.1 一致） |
| `content_hash` | `CHAR(64)` | `NOT NULL`, `SHA-256` 十六进制 | `markdown_body` 或 `HtmlArtifactBundle.manifest_sha256` 摘要，用于幂等去重与冲突比对 |
| `current_revision` | `INTEGER` | `NOT NULL`, 默认 `1`, 单调递增 | 当前版本号，用于乐观锁 `expected_revision` 校验 |
| `tags` | `TEXT[]` | `NOT NULL`, 默认 `'{}'` | 文档级标签数组（小写标准化，单个标签 `1..48` 字符，单文档上限 `32` 个） |
| `word_count` | `INTEGER` | `NOT NULL`, 默认 `0` | 中英文混合字数统计（展示于 `26px` 底部状态栏） |
| `has_children` | `BOOLEAN` | `NOT NULL`, 默认 `false` | 是否存在未删除子节点（维护机制见 3.1.2） |
| `deleted_at` | `TIMESTAMPTZ` | 可空 | 软删除时间戳；非空表示位于回收站 |
| `deleted_root_id` | `CHAR(26)` (`ULID`) | 可空 | 级联软删除时的批次根节点 ID，用于精确整树还原 |
| `original_parent_id` | `CHAR(26)` (`ULID`) | 可空 | 软删除前的 `parent_id` 快照，辅助回收站同空间还原定位 |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL` | 创建时间（UTC） |
| `updated_at` | `TIMESTAMPTZ` | `NOT NULL` | 最近更新时间（UTC） |

> **正交隔离约束**：`Node` 核心表中严禁出现 `stage`、`item_type_id`、`priority`、`due_date`、`kanban_column` 等生命周期字段。`NodeLifecycle` 通过 `node_id` 独立挂载（见 `PRD-03`）。
> **跨模块字段映射说明**：`PRD-00` 概念模型中的 `kind` 与 `PRD-04`/`06` 外部投影中的 `node_type` 均对应持久化列 `node_kind`（取值固定为 `markdown | html_artifact`）。

#### 3.1.1 `Node.slug` 安全白名单与正文体积硬上限

1. **`Node.slug` 校验规则**：
   - 自动派生或手工指定 `slug` 必须满足正则 `^[a-z0-9]([a-z0-9-]{0,126}[a-z0-9])?$`（仅允许小写 ASCII 字母、数字与非首尾连字符，禁止连续 `--`，长度 `1..128` 字符）。
   - 严禁包含路径穿越或文件系统非法字符（如 `.`、`..`、`/`、`\`、空格及控制字符），并拒绝系统与跨平台保留词黑名单（`assets`、`_space`、`_bundle`、`_artifact`、`index`、`con`、`prn`、`aux`、`nul`、`com1`–`com9`、`lpt1`–`lpt9`）。
   - 手工输入非法 `slug` 时直接返回 `422 Unprocessable Entity`（`NODE_SLUG_INVALID`）；由中文或符号标题自动派生时经安全音译/归一化并在为空或命中保留词时回退为 `doc-<ulid后8位小写>`。
2. **正文体积硬上限与写锁隔离**：
   - 单篇 `markdown_body` 写路径默认硬上限 **`2 MiB`**（实例管理员可在 `1 MiB–5 MiB` 区间配置）；超出上限的请求在反序列化前拦截并返回 `413 Payload Too Large`（`PAYLOAD_TOO_LARGE`）。
   - `html_artifact` 产物包体积与文件数上限遵循 `PRD-02` §6 规定。
   - **事务外预处理**：Markdown 抽象语法树（AST）出链提取、`content_hash` 计算与字数统计均在**开启数据库写事务之前于内存中完成**；全文检索分词与 `node_search_index` 写入通过事务内发出的异步事件由后台索引队列执行，既满足 `< 1s` 检索可见性 SLA，又避免大文档解析拉长数据库写锁持有时间。

#### 3.1.2 `has_children` 一致性维护契约

- 任何可能改变某父节点下活跃子节点数量的写操作（创建节点、同/跨空间移动、软删除、子节点提升 `reparent_children`、回收站恢复、永久清除）均须在**空间级事务顾问锁**保护的同一事务内，对所有受影响的原父节点与新父节点执行精确回写：`has_children = EXISTS(SELECT 1 FROM nodes WHERE space_id = $1 AND parent_id = $2 AND deleted_at IS NULL)`，彻底杜绝文档树展开箭头状态漂移。

### 3.2 任意深度递归嵌套规则（Document-Under-Document Nesting）

1. **平等承载能力**：
   - `markdown` 文档下可挂 `markdown` 与 `html_artifact` 子文档；
   - `html_artifact`（如交互式报表、可视化原型）下同样可挂 `markdown`（如口径说明、复盘笔记）或衍生 `html_artifact` 子文档。
2. **深度与扇出工程护栏**：
   - 数据模型不限固定层级，写路径强制校验最大树深度 **`MAX_TREE_DEPTH = 32`**（空间根节点深度为 `1`）；移动整棵子树时校验 `target_parent.depth + moving_subtree.max_relative_depth <= 32`，超限返回 `422 Unprocessable Entity`（`NODE_MAX_DEPTH_EXCEEDED`）。该上限同步适用于 `PRD-06` 便携包导入校验。
   - **UI 缩进与子树聚焦**：左侧 `248px` 文档树每层缩进 `14px`，超过 `6` 层后视觉缩进封顶并显示垂直层级引导线；右键任意节点可点击「聚焦此子树（Focus Subtree）」，临时将该节点置为树面板顶部视觉根（附「返回空间根」按钮），确保深层树在 `248px` 宽度下仍清晰可操作。
   - **大树懒加载与虚拟滚动**：单空间活跃节点数 `<= 1,000` 时首屏一次拉取轻量树结构摘要（仅 `id, parent_id, node_kind, title, icon, sort_order, has_children`）；超过 `1,000` 节点时默认返回顶层 2 级结构摘要 + 当前已打开标签的祖先链，深层分支在展开时按 `parent_id` 异步懒加载，渲染层统一采用虚拟滚动（Virtual List）。

### 3.3 防循环约束与确定性顾问锁契约（Cycle Prevention & Advisory Lock Keyspace）

将节点 `N` 移动至目标父节点 `P`（`P != NULL`）时，必须满足以下拓扑不变量：
1. **同空间约束**：若未执行显式跨空间迁移，`P.space_id` 必须等于 `N.space_id`，否则返回 `422 Unprocessable Entity`（`CROSS_SPACE_PARENT_FORBIDDEN`）。
2. **禁止自引用与移入后代**：`P.id != N.id`，且 `P.id` 不得出现在 `N` 的任何活跃后代节点集合中。
3. **命名空间事务顾问锁与死锁根除**：
   - PostgreSQL `pg_advisory_xact_lock` 仅接受整型键，禁止直接传入 26 位 `ULID` 字符串。
   - 系统为树拓扑写事务注册全局唯一命名空间常量 `LOCK_NS_SPACE_TREE = 0x42554401`（`int4`），对任意空间 `S` 派生整型锁键 `k = hashtext(S.id)`，通过 `pg_advisory_xact_lock(LOCK_NS_SPACE_TREE, k)` 串行化同空间全部树拓扑变更（移动、创建、重排、`reparent_children`、恢复）。
   - **跨空间双锁确定性排序**：跨空间移动涉及源空间 `S_src` 与目标空间 `S_dst` 时，先分别计算整型键 `k1 = hashtext(S_src.id)` 与 `k2 = hashtext(S_dst.id)`，严格按整型升序 `min(k1, k2)` → `max(k1, k2)` 依次调用 `pg_advisory_xact_lock`（若 `k1 == k2` 仅加锁一次），从数学上彻底根除并发双向跨空间移动死锁。
   - 获取锁后，通过 PostgreSQL 递归 CTE 自 `P` 向上追溯至根，确认祖先链不包含 `N.id` 且总深度不超过 `MAX_TREE_DEPTH`；若检出环路，回滚事务并返回 **`422 Unprocessable Entity`（`TREE_CYCLE_DETECTED`）**（与 `PRD-00` §4.5 完全一致）。

### 3.4 兄弟节点排序（Fractional Indexing / `sort_order`）

1. **编码方案**：采用基于 Base62 字母表（`0-9A-Za-z`，按 ASCII/UTF-8 字节序单调递增）的变长分数索引字符串（`VARCHAR(64)`）。
   - 首个子节点初始键为 `"a0"`；末尾追加取递增键；头部插入取递减键；任意两相邻兄弟 `prev` 与 `next` 之间插入时，计算严格满足 `prev < mid < next` 的最短中间字符串。
   - 常规拖放重排仅更新被移动的 **1 行记录**（$O(1)$ 写放大）。
2. **确定性平局规则（Tie-Breaker）**：所有树查询排序统一使用 `ORDER BY sort_order ASC, id ASC`，确保全终端顺序 100% 确定一致。
3. **局部自动再平衡（Local Rebalance）**：
   - 当新计算的 `sort_order` 长度 `> 48` 字节，或批量插入（如 `reparent_children`）间隙不足 / `prev == next` 无法生成严格中间值时，在同一顾问锁保护的写事务内，仅对该目标 `(space_id, parent_id)` 下的直接兄弟节点按当前 `(sort_order, id)` 顺序重分配等距短索引（`a0`, `a1`, `a2`, ...），并广播 `tree.rebalanced` 实时事件通知客户端原子刷新该层排序。
4. **跨模块便携包序列化契约（与 `PRD-00` / `PRD-06` 对齐）**：
   - 数据库与运行时 API 统一使用 `VARCHAR(64)` 分数索引字符串；
   - 导出至 `PRD-06` `Portable Workspace Bundle` 的 `workspace.manifest.json` 时，按各 `(space_id, parent_id)` 组内 `(sort_order ASC, id ASC)` 顺序序列化为规范同级整数序号（`sort_order: integer`，如 `0, 1, 2...`）；导入该便携包时再由内核按该同级序号生成平衡的 Base62 分数索引字符串，实现零信息损失的双向往返。
5. **文档树拖放命中区规范**：
   - 拖拽节点悬浮在目标行（高度 `28px`）上方时：
     - 顶部 `25%`（`0–7px`）：上方插入指示线，松手落位为 `position = "before"`；
     - 中部 `50%`（`7–21px`）：高亮目标整行轮廓，松手落位为 `position = "inside"`（悬停（Hover）超 `600ms` 自动展开折叠的目标节点）；
     - 底部 `25%`（`21–28px`）：下方插入指示线，松手落位为 `position = "after"`。

### 3.5 节点移动与跨空间迁移完整事务契约（Move & Cross-Space Migration）

#### 3.5.1 同空间移动（Intra-Space Move）

- 在源空间顾问锁内校验防循环与最大深度 `<= 32`；移动节点 `N` 时其整个活跃子树随 `N` 整体迁移（后代节点无需改写 `parent_id`），保留 `N` 及全部后代的 `ULID`、历史 `NodeRevision`、双向链接、`PublicShare`、`ExternalPublication`、`MediaBlob` 与 `NodeLifecycle`。
- 若目标 `(space_id, parent_id)` 下已存在同名活跃 `slug`，自动为 `N.slug` 追加短后缀消重（如 `-2`），不影响 `title` 与 `ULID`。

#### 3.5.2 跨空间移动（Cross-Space Move）— 预检、安全裁决与全实体原子联动

跨空间移动会改变活跃子树所属的信任域、生命周期配置域与媒体隔离域，因此必须在双空间顾问锁保护下执行严格的多维校验与全实体联动。

##### 步骤一：强制迁移预检（`POST /api/v1/nodes/{id}/move/preflight`）

预检只读扫描 `N` 及其全部活跃后代子树（**严格排除 `deleted_at IS NOT NULL` 的历史回收站条目**），返回：
- `affected_node_count` 与 `max_relative_depth`；
- `egress_diff`：逐字段对比 `source_space.egress_policy` 与 `target_space.egress_policy` 的全部 6 项安全基线字段（`allow_public_share`、`allowed_publish_targets`、`require_share_password`、`max_share_ttl_hours`、`allow_raw_markdown_download`、`require_human_approval_for_mcp_egress`）；
- `active_and_suspended_shares[]`：待迁移活跃子树中全部 `status IN ('active', 'suspended_by_policy')` 的 `PublicShare` 清单；
- `affected_publications[]`：待迁移子树中目标不在 `target_space.egress_policy.allowed_publish_targets` 内的 `ExternalPublication` 清单；
- `enrolled_lifecycle_nodes[]`：待迁移子树中已挂载 `NodeLifecycle` 的节点列表及原 `ItemType`/`LifecycleStage` 分布；
- `media_blob_count` 与 `artifact_bundle_count`：待迁移子树引用的源空间隔离媒体与 HTML 产物包数量。

##### 步骤二：全维度出站策略与安全确认规则

| 校验维度 | 触发判定条件 | 服务端拦截与强制确认契约 |
| :--- | :--- | :--- |
| **1. 出站边界降级（Egress Downgrade / 开放度扩大或基线弱化）** | 目标空间放宽了源空间的任一项出站安全约束：`(!src.allow_public_share && dst.allow_public_share)` **OR** `(dst.allowed_publish_targets \ src.allowed_publish_targets ≠ ∅)` **OR** `(src.require_share_password && !dst.require_share_password)` **OR** `(src.max_share_ttl_hours IS NOT NULL && (dst.max_share_ttl_hours IS NULL \|\| dst.max_share_ttl_hours > src.max_share_ttl_hours))` **OR** `(!src.allow_raw_markdown_download && dst.allow_raw_markdown_download)` **OR** `(src.require_human_approval_for_mcp_egress && !dst.require_human_approval_for_mcp_egress)` | 未携带 `confirm_egress_downgrade: true` 时返回 **`409 Conflict`（`CROSS_SPACE_EGRESS_DOWNGRADE`）**；UI 弹出高对比度风险确认框。MCP 渠道须同时拥有源/目标空间写权限及显式 `allow_cross_space_downgrade` 令牌授权，否则返回 **`403 Forbidden`（`CROSS_SPACE_MCP_DENIED`）**。 |
| **2. 存量公开分享强制原子吊销（Mandatory Share Revocation，对齐 `PRD-05` §3.3.3）** | 待迁移子树存在 `>= 1` 条 `status IN ('active', 'suspended_by_policy')` 的 `PublicShare`（**无论两空间出站策略是否等价，均必须强制吊销**，杜绝跨空间策略基线漂移与 `PublicShare.space_id` 越域） | 未携带 `confirm_policy_tightening: true` 时返回 **`409 Conflict`（`CROSS_SPACE_POLICY_TIGHTENING`）** 并列出全部受影响分享清单；确认后在迁移事务内**全部原子置为 `status = 'revoked'`, `revoke_reason = 'node_moved_space'`, `revoked_at = NOW()`**，同步更新 `PublicShare.space_id = target_space_id`，分享网关即时返回 `HTTP 410 Gone`（`Cache-Control: no-store`）。 |
| **3. 外部发布策略收紧** | 待迁移子树存在目标不在目标空间 `allowed_publish_targets` 内的 `pending` 或 `synced` `ExternalPublication` | 未携带 `confirm_policy_tightening: true` 时合并返回 **`409 Conflict`（`CROSS_SPACE_POLICY_TIGHTENING`）**；确认后中止 `pending` 投递任务，更新 `ExternalPublication.space_id = target_space_id` 保留历史元数据，后续触发发布一律按目标空间白名单重新校验。 |
| **4. 生命周期跨空间映射（对齐 `PRD-03` §4.3.5 与 `INV-LC-01`）** | 待迁移子树存在 `>= 1` 篇已挂载 `NodeLifecycle` 的节点 | 因 `ItemType` 与 `LifecycleStage` 严格按空间隔离且受 PostgreSQL 复合外键 `INV-LC-01` 约束，未提供合法 `lifecycle_migration` 参数时返回 **`409 Conflict`（`LIFECYCLE_MIGRATION_REQUIRED`）**：<br>- 目标空间 `lifecycle_enabled == false`：仅允许 `strategy = "detach"`（移除推进属性并保留纯文档）或取消；<br>- 目标空间 `lifecycle_enabled == true`：调用方须显式选择 `strategy ∈ {"detach", "demote_to_pool", "map_to_target"}`（选 `map_to_target` 时提供目标空间有效的 `target_item_type_id` 与 `target_stage_id` / 阶段映射表）。 |

##### 步骤三：跨空间迁移单事务原子执行顺序

在按整型升序持有双空间顾问锁后，服务端在单一 PostgreSQL ACID 事务内执行：
1. **活跃子树范围锁定与防环/深度校验**：仅选取 `N` 及其 `deleted_at IS NULL` 的活跃后代集合 `S_active`（不触碰任何回收站条目，彻底消除回收站跨空间夹带与跨空间父子边）。校验目标父节点属于目标空间且总深度 `<= 32`。
2. **节点归属与排序更新**：批量将 `S_active` 中所有节点的 `space_id` 更新为 `target_space_id`，更新 `N.parent_id`、`N.sort_order` 及同层去重后的 `N.slug`，同步精确重算原父节点与新父节点的 `has_children`。
3. **隔离媒体资产与 HTML 产物包空间迁移（对齐 `PRD-02` §2.1 & §5.2）**：
   - 收集 `S_active` 全部节点当前版本与全部历史 `NodeRevision` 在 `NodeAssetRef` 中登记的源空间 `MediaBlob` 集合及全部历史/当前 `HtmlArtifactBundle`；
   - 在目标空间按 `(target_space_id, sha256)` 幂等复用或克隆 `MediaBlob` 元数据记录（底层内容寻址对象按存储驱动策略共享不可变底层对象或预先完成跨前缀复制后再提交数据库事务）；
   - 将受迁移节点的 `NodeAssetRef`、`HtmlArtifactBundle` 与 `ArtifactFileEntry` 原子重绑至目标空间及其目标 `blob_id`，确保迁移后所有 Markdown 图片、附件与交互式 HTML 产物立即可访问，且源空间后续垃圾回收（Garbage Collection, GC）绝不误删目标空间在用资源。
4. **生命周期状态原子迁移**：按调用方确认的 `lifecycle_migration` 策略，在事务内执行移除（`DELETE NodeLifecycle` + `LifecycleEvent(detached)`）、退回目标空间池（`space_id = dst, status = 'pool', item_type_id = NULL, stage_id = NULL`）或映射至目标空间合法类型与阶段（原子更新 `space_id`, `item_type_id`, `stage_id`, `previous_stage_id` 并重算 `next_review_due_at`），100% 满足 `INV-LC-01`。
5. **公开分享强制吊销与外部发布归属同步**：将 `S_active` 下所有活跃/暂停 `PublicShare` 原子置为 `revoked`（`revoke_reason = 'node_moved_space'`）并更新 `space_id`；同步 `ExternalPublication.space_id` 并取消不合规在途任务。
6. **异步派生事件与审计落库**：写入结构化审计日志，发射源/目标空间树变更实时事件及 `PRD-06` 异步可读镜像迁移事件。

### 3.6 子树删除、回收站与永久清除策略（Delete Subtree Policies）

```mermaid
stateDiagram-v2
    [*] --> Active: "创建节点 (ULID)"
    Active --> TrashedRoot: "软删除 (cascade_trash: original_parent_id=parent_id, 批次根 parent_id=NULL)"
    Active --> TrashedSingle: "软删除 (reparent_children: 子节点提升一级, 自身 parent_id=NULL)"
    TrashedRoot --> Active: "整树恢复 (校验原父存在且同空间活跃; 否则回退空间根)"
    TrashedSingle --> Active: "单节点恢复 (校验原父存在且同空间活跃; 否则回退空间根)"
    TrashedRoot --> Purged: "永久清除 / 回收站到期清理"
    TrashedSingle --> Purged: "永久清除 / 回收站到期清理"
    Purged --> [*]
```

#### 3.6.1 三种删除模式精确语义

| 删除模式 | API 参数 | 锁与结构约束 | 对直接及后代子节点的影响 | 对公开分享/链接/版本的影响 |
| :--- | :--- | :--- | :--- | :--- |
| **1. 级联软删除（默认）** | `DELETE /api/v1/nodes/{id}?strategy=cascade_trash` | 获取空间级顾问锁；批次根 `N` 记录 `original_parent_id = parent_id` 后**将 `N.parent_id` 置为 `NULL`**，并写入 `deleted_at = NOW()`、`deleted_root_id = N.id`，精确重算原父节点 `has_children` | 仅对当前**仍处于活跃状态**（`deleted_at IS NULL`）的后代节点写入相同 `deleted_at` 与 `deleted_root_id = N.id`（保持批次内部后代彼此的相对 `parent_id` 边；先前已单独在回收站的孙节点因 `parent_id` 早已被置空且 `deleted_root_id` 不同，不受任何影响） | 子树内全部活跃/暂停公开分享立即永久吊销（`revoke_reason = 'node_deleted'`，返回 `HTTP 410`）；历史 `NodeRevision` 与 `NodeLifecycle` 保留；指向它们的外部 `[[ULID]]` 链接渲染为「已移入回收站」态 |
| **2. 仅删当前并提升子节点** | `DELETE /api/v1/nodes/{id}?strategy=reparent_children` | 获取空间级顾问锁；目标节点 `N` 记录 `original_parent_id = N.parent_id`、置 `N.parent_id = NULL`、`deleted_root_id = N.id`、`deleted_at = NOW()` | 在同一顾问锁事务内，将 `N` 的全部活跃直接子节点批量改写 `parent_id = N.original_parent_id`，保持原有 `(sort_order, id)` 相对顺序分配新 `sort_order`（间隙不足或超长时自动触发目标层局部再平衡），对每个提升子节点在目标层执行 `slug` 自动消重，并重算原父节点 `has_children` | 仅吊销 `N` 自身的公开分享；被提升的子节点完全保持活跃、链接、生命周期与分享不受影响 |
| **3. 永久物理删除（Purge）** | `DELETE /api/v1/nodes/{id}/purge` | 获取空间级顾问锁；仅允许对 `deleted_at IS NOT NULL` 的节点调用（或显式携带 `force_purge=true` + 二次确认） | 若目标为回收站批次根，连带物理清除所有归属同一 `deleted_root_id` 的后代节点 | 物理清除 `Node`、`NodeRevision`、`NodeLifecycle`、`NodeAssetRef`、评论与搜索索引；指向已清除 `ULID` 的外部 `node_links` 标记为 `target_state = 'purged'`；引用归零的 `MediaBlob` 进入 `PRD-02` 两阶段延迟 GC |

> **为什么软删除批次根必须置空 `parent_id`**：通过将进入回收站的批次根的 `parent_id` 置为 `NULL` 并把原位置快照保存在 `original_parent_id` 中，数据库在结构层面**永久杜绝**活跃节点跨空间迁移后残留跨空间 `parent_id` 外键边的问题。

#### 3.6.2 回收站恢复规则（Restore）

- **事务与锁保障**：恢复操作（`POST /api/v1/nodes/{id}/restore`）必须获取所属空间的事务顾问锁。
- **整树还原**：对 `deleted_root_id == id` 的回收站条目点击恢复时，将所有 `deleted_root_id == id` 且属于同一 `space_id` 的节点一次性清除 `deleted_at`、`deleted_root_id`，完整复原批次内部的子树层级。
- **完备孤儿回退判定（Orphan Fallback）**：检查 `original_parent_id` 指向的父节点 `P`；当且仅当以下任一条件成立时，自动将恢复根节点的 `parent_id` 保持为 `NULL`（挂载至当前所属空间根层级），并在响应中返回 `restored_to_root_fallback: true`：
  1. `original_parent_id IS NULL` 或 `P` 已被永久物理清除；
  2. `P` 当前仍处于回收站（`P.deleted_at IS NOT NULL`）；
  3. **`P.space_id != restoring_node.space_id`**（原父节点已跨空间迁移至其他空间，严禁跨空间挂载）；
  4. 挂载至 `P` 后将导致子树总深度超过 `MAX_TREE_DEPTH = 32`。
- **同层 `slug` 消重与排序分配**：在最终落位 `(space_id, target_parent_id)` 层中自动对恢复根节点执行 `slug` 冲突消重与末尾 `sort_order` 分配，并精确回写父节点的 `has_children`；若触发孤儿回退，界面弹出轻提示（Toast）说明“原父文档已不存在或已迁出当前空间，已将该文档及其 N 篇子文档恢复至空间根目录”。
- **分享安全不自动复苏**：从回收站恢复节点后，软删除时被吊销的公开分享链接**保持失效态**，用户须显式重新创建分享。
- **保留周期**：回收站节点默认保留 `30` 天（实例可配 `7–365` 天或关闭自动物理清除），回收站列表展示剩余保留天数。

---

## 4. 双向链接、反向链接与结构化导航（Bidirectional Links, Backlinks & Navigation）

### 4.1 不可变链接语法与解析契约

1. **标准持久化语法**：
   - 带自定义展示名：`[[<ULID>|<Display>]]`（示例：`[[01JFQ8X2K9M4N5P6Q7R8S9T0UV|架构决策记录]]`）
   - 动态绑定目标标题：`[[<ULID>]]`（渲染时实时读取目标节点最新 `title`）
   - 带章节锚点：`[[<ULID>#<heading-slug>|<Display>]]`（跳转并平滑滚动定位至目标文档对应 Markdown 标题，与 `PRD-04` 深链接一致）
2. **重命名与移动不变性（Rename & Move Invariance）**：
   - 因持久化正文仅引用不可变 `ULID`，目标节点重命名、修改 `slug`、更改父节点或跨空间迁移时，所有引用该节点的源文档 Markdown 正文**零改写、零断链**。
   - 用户通过 `[[` 内联补全选中目标文档时，编辑器默认插入 `[[<ULID>]]`；仅当用户显式修改显示文本时写入 `[[<ULID>|<CustomDisplay>]]`。
3. **AST 精准提取规则**：
   - 仅解析标准 Markdown 段落、列表项、表格单元格、引用块与标题中的 `[[...]]` 语法。
   - **严格忽略**围栏代码块（Fenced Code Block ```` ``` ````）、缩进代码块、行内代码（`` `...` ``）以及反斜杠转义（`\[[...]]`）中的字面量。
   - `html_artifact` 节点默认不解析其内部任意 HTML/JS 代码为双向链接，但允许通过节点关联元数据登记外链。

### 4.2 链接索引表（`NodeLink`）与反向链接面板

每次 `markdown` 节点提交正文新 `Revision` 时，服务端在开启写事务前于内存解析出链集合，并在提交事务内差量更新 `node_links` 表：

| 字段名 | 类型 | 说明 |
| :--- | :--- | :--- |
| `id` | `CHAR(26)` (`ULID`) | 链接记录 ID |
| `source_node_id` | `CHAR(26)` (`ULID`) | 引用方节点 ID（FK → `nodes(id)` `ON DELETE CASCADE`） |
| `target_node_id` | `CHAR(26)` (`ULID`) | 被引用目标节点 ID（**不设硬外键级联删除**，以支持断链态追踪） |
| `target_state` | `ENUM` | `active \| trashed \| purged`（动态关联或清除时同步更新） |
| `display_alias` | `VARCHAR(255)` | 可空；`[[ULID\|Display]]` 中的自定义显示文本 |
| `heading_anchor` | `VARCHAR(128)` | 可空；`#heading-slug` |
| `context_snippet` | `VARCHAR(300)` | 链接所在段落前后共约 120 字符纯文本摘录，用于反向链接列表预览 |
| `occurrence_index` | `INTEGER` | 同一源文档多次引用同一目标时的出现序号（从 `0` 计） |

**右侧 `288px` 停靠面板「反向链接（Backlinks）」交互**：
- 展示两个分区：**「反向链接（引用当前文档）」**与**「出链（当前文档引用）」**。
- 每条反向链接卡片显示：源文档图标、标题、所属空间名称（跨空间时高亮空间微标）、命中段落上下文摘录及最近更新时间；自动过滤处于回收站的源文档。
- **跨空间最小权限隔离**：当通过空间作用域受限的 API/MCP 令牌读取某文档的反向链接或出链元数据时，若对端节点所在空间不在令牌授权范围内，服务端不得返回对端标题、所属空间名或上下文摘录，仅返回 `{ "target_node_id": "...", "access": "restricted" }`。

### 4.3 断链处理矩阵（Broken Link Handling）

严禁在目标删除时静默改写源文档正文，仅在渲染与交互层按目标实时状态反馈：

| 目标节点状态 | 编辑器 WYSIWYG 渲染样式 | 悬停 / 点击交互 | 源文档 Markdown 原文 |
| :--- | :--- | :--- | :--- |
| **`active`（活跃）** | 标准主题强调色链接 + 目标节点类型微图标 | 悬停 `350ms` 展示轻量预览卡（标题、面包屑、前 2 行摘要）；单击跳转 | 保持 `[[ULID]]` 或 `[[ULID\|Display]]` |
| **`trashed`（回收站中）** | 弱化中性色 + 虚下划线 + 回收站微图标 | 悬停提示“目标文档已移入回收站（原标题：X）”；点击弹出操作浮层：「一键恢复并打开」/「在回收站中查看」 | 保持原样不改写 |
| **`purged`（已永久删除或不存在）** | 警示语义弱化胶囊 + 断链微图标（展示原 `Display` 或 `ULID` 后 8 位） | 悬停提示“目标文档已永久删除”；点击提供快捷修复：「转为纯文本」或「重新关联至其他文档」 | 用户确认修复后才显式改写源文档并生成新 `Revision` |
| **`self`（自引用）** | 正常可点击链接（带锚点时支持文内章节跳转） | 点击带 `#heading` 时平滑滚动至对应标题；无锚点时轻微提示“当前文档” | 保持原样 |

### 4.4 祖先面包屑契约（Ancestor Breadcrumb Contract）

1. **展示位置**：位于 `38px` 紧凑文档工具栏左侧区域。
2. **路径构成**：`[Space 图标 + Space 名称] / [根文档] / ... / [直接父文档] / [当前文档标题]`。
3. **溢出折叠规则**：
   - 当层级深度 `<= 4` 且水平空间充足时展示完整链路（单段超长标题最大宽度 `160px` 省略号截断，悬停显示全称）。
   - 当层级深度 `> 4` 或视口收窄时，中间祖先自动折叠为单个 `…` 按钮；**始终保证「Space 根」「直接父文档」「当前文档」三项直接可见**。点击 `…` 弹出完整祖先下拉菜单。
4. **交互行为**：点击任意祖先段跳转至该文档（`⌘+点击` 在新标签打开）；点击 Space 名称定位左侧 `248px` 文档树顶部。

### 4.5 父文档内的子文档索引块（Sub-Document Index Block）

为替代传统纯文件夹列表视图，系统提供两种互补的子文档导航机制：

1. **自动文档底部子文档区（Non-Intrusive Footer Index）**：
   - 当当前节点存在 `>= 1` 篇活跃子文档，且正文中未显式包含 `budde:children` 指令时，在工作区编辑器/阅读区正文下方自动渲染可折叠的「子文档（N）」面板（支持切换列表 / 紧凑卡片视图，并内嵌「+ 新建子文档」快捷按钮）。
   - 该区域纯属工作区 UI 视图层渲染，**不向 Markdown 源文件注入任何额外字符**。
2. **显式 Markdown 子文档指令块（Explicit Directive Block）**：
   - 用户可在 Markdown 正文任意位置输入 `/children` 快捷指令或手动键入标准 HTML 注释语法：
     ```markdown
     <!-- budde:children view="list" depth="1" sort="tree" limit="100" -->
     ```
   - 支持参数：
     - `view`：`list`（紧凑单行列表，默认）| `grid`（双列摘要卡片）
     - `depth`：`1`（仅直接子节点，默认）| `2`（两层嵌套缩进列表）
     - `sort`：`tree`（遵循文档树 `(sort_order, id)`，默认）| `updated_desc`（按最近更新时间倒序）| `title_asc`（按标题字典序）
     - `limit`：单块最大渲染条目上限，默认 `100`（允许范围 `1..200`）；若实际活跃子文档超过上限，渲染前 `limit` 项并在底部提供「在文档树中查看全部 N 项」折叠跳转入口，防止大子树引发 DOM 渲染膨胀。
   - **开放兼容性**：在第三方外部 Markdown 编辑器或 Git 预览中，HTML 注释天然静默无噪音。
   - **公开分享单一节点边界（严格对齐 `PRD-05` §1.2.1）**：在单节点（Single-Node Scope）只读公开分享网关视图中，**自动底部子文档区与所有 `<!-- budde:children ... -->` 指令块均被静默屏蔽/忽略**，严禁向外部匿名访客泄露任何子文档标题、数量或层级结构元数据（仅在未来 `PRD-05` 显式授权子树分享模式时，方可受控渲染授权子树内的条目）。

---

## 5. 全文检索与命令面板（Full-Text Search & Command Palette `⌘K`）

### 5.1 性能与规模 SLA 目标

| 指标维度 | 目标规模基线与基准验证环境 | 验收指标 |
| :--- | :--- | :--- |
| **全文检索服务端延迟** | `50,000` 篇中英文混合文档（单篇均长 `3 KB`，总语料约 `150 MB`）；基准测试环境：单节点 `4 vCPU / 8 GiB RAM`、PostgreSQL 16 标准调优配置、`10` 并发客户端持续压测 `60s`（混合 CJK 短词、英文词根、短语及复合过滤查询） | **P50 < 60ms，P95 < 150ms** |
| **标题前缀 / 快速跳转延迟** | 同上基准规模与环境 | **P95 < 50ms** |
| **本地已打开标签 / 最近文档过滤** | 客户端内存即时过滤 | **< 16ms（0 网络往返）** |
| **索引近实时可见延迟** | 单文档提交新 `Revision` 后至异步索引队列落库可被检索命中 | **P99 < 1,000ms** |
| **外部基础设施依赖** | 单机自托管最小部署 | **零外部检索集群强制依赖**（纯 PostgreSQL 16+ 开箱即用） |

### 5.2 中英文混合分词与相关性排序（CJK + Latin Tokenization）

1. **零外部集群的混合索引架构（PostgreSQL 16+）**：
   - 在 `node_search_index` 表中维护预处理的检索列（由后台异步索引队列消费修订事件更新，避免阻塞写事务）：
     - `tsv_document`（`TSVECTOR`，配置 `GIN` 索引）：由服务端内置轻量分词器对中英文混合内容进行预分词——英文与代码标识符保留原文、小写词根及驼峰/下划线拆分词元（例如 `CrossSpaceMove` 产出 `crossspacemove`、`cross`、`space`、`move`）；中日韩文（CJK）采用词典分词叠加 CJK 二元组（Bigram）兜底输出以空格分隔的词元序列再写入 `to_tsvector('simple', ...)`。
     - `title_trgm`（`TEXT`，配置 `pg_trgm` `GIN` 索引）：专门支撑 CJK 单字/短子串模糊匹配、拼写容错与标题前缀即时补全。
   - 优势：不强绑特定宿主语言或第三方 C 扩展编译环境，兼容所有标准托管及容器版 PostgreSQL 16+。
2. **字段分级权重（Weighted Ranking）**：
   - `setweight(..., 'A')`（权重 `1.0`）：文档 `title`、`slug`、`ULID` 精确前缀匹配
   - `setweight(..., 'B')`（权重 `0.6`）：Markdown 各级标题（`H1–H3`）与 `tags` 数组
   - `setweight(..., 'C')`（权重 `0.3`）：Markdown 剥离标记语法后的纯正文文本（剔除图片 Base64、链接 URL 噪音）
   - `setweight(..., 'D')`（权重 `0.1`）：`html_artifact` 经服务端 HTML 解析剥离 `<script>`、`<style>`、注释后的可见文本与 `<title>`/`<meta description>`
3. **高亮摘要（Snippet）**：
   - 返回最多 2 段命中上下文（单段 `80–140` 字符），仅使用结构化偏移或白名单 `<mark>` 包装命中词，其余文本严格执行 HTML 转义，防止检索结果注入跨站脚本（XSS）。

### 5.3 过滤维度、内联查询语法与空间作用域强制交集

同时提供 UI 筛选胶囊与键盘内联语法（两者双向同步）：

| 语法令牌 | 示例 | 语义说明 |
| :--- | :--- | :--- |
| `space:<slug>` | `space:personal` | 限定在指定空间内检索（支持重复多个实现多空间 OR 过滤）；默认高亮当前空间，一键切换全部已授权空间 |
| `tag:<tag>` | `tag:architecture tag:v1` | 按标签过滤，多个 `tag:` 取交集（AND） |
| `kind:<type>` | `kind:html_artifact` | 按节点类型过滤（`markdown` 或 `html_artifact`） |
| `in:<scope>` | `in:active` / `in:archived` / `in:trash` | 范围过滤；未指定时默认仅检索 `active` 空间中的未删除节点 |
| `title:<text>` | `title:乐观锁` | 仅在文档标题字段中检索 |
| `"<phrase>"` | `"HTTP 410"` | 精确短语匹配 |

> **空间作用域强制隔离（Space-Scope Enforcement）**：`GET /api/v1/search` 在 SQL 查询规划层强制附加 `WHERE space_id = ANY($authorized_space_ids)` 条件，将用户传入的 `space:<slug>` 与调用方主体授权空间集合求交集。若受限 API 令牌显式过滤未授权的 `space:<slug>`，直接返回空结果集（不暴露该空间是否存在）。

### 5.4 命令面板（Command Palette `⌘K` / `Ctrl+K`）交互规范

1. **双模式切换**：
   - **检索与跳转模式（`⌘K` / `Ctrl+K`）**：
     - 空输入时展示「最近访问文档（最多 8 条）」与「当前空间常用动作」；
     - 键入关键词后同时执行本地即时过滤（已打开标签、空间列表）与防抖 `120ms` 服务端全文检索（借助 `AbortController` 自动中止过期在途请求，避免结果乱序闪烁）；
     - 若命中文档已在顶部 `40px` 标签栏打开，右侧展示「已打开」徽标，回车直接激活该标签而非重复新建标签。
   - **工作区命令模式（`⌘⇧P` / `Ctrl+Shift+P` 或在 `⌘K` 中输入 `>` 前缀）**：
     - 支持模糊匹配高频命令：新建根文档、新建子文档、切换空间、切换编辑模式（`Edit / Split / Source`）、展开/折叠右侧反向链接面板、查看当前文档修订历史、打开回收站、切换主题、执行当前文档导出等。
2. **全键盘导航契约**：
   - `↑` / `↓`（或 `Ctrl+P` / `Ctrl+N`）：在结果列表与分组间循环移动焦点；
   - `Enter`：在当前活跃标签打开选中文档（或执行选中命令）；
   - `⌘+Enter` / `Ctrl+Enter`：在新建常驻标签中打开选中文档；
   - `Alt+Enter`：在左侧 `248px` 文档树中展开并定位该节点；
   - `Tab`：将输入焦点在搜索框与快捷筛选胶囊（当前空间/全部空间、文档类型）间切换；
   - `Esc`：有输入内容时先清空输入，空输入时关闭面板并将焦点归还触发前的编辑器光标位置。

---

## 6. 多标签工作区、多端实时同步与版本内核

### 6.1 多标签工作区生命周期（`40px` Multi-Document Tab Bar）

1. **标签状态模型（客户端本地持久 + 设备独立）**：
   ```json
   {
     "tab_id": "01J...",
     "node_id": "01J...",
     "space_id": "01J...",
     "view_mode": "edit",
     "is_preview": false,
     "is_pinned": false,
     "is_dirty": false,
     "has_conflict": false,
     "scroll_top": 420,
     "cursor_offset": 1085,
     "last_active_at": "2026-12-25T10:30:00Z"
   }
   ```
2. **预览标签与常驻标签（Preview vs Permanent Tab）**：
   - 单击文档树中节点：在唯一的**预览槽位**打开（标签标题呈斜体），再次单击其他节点复用该槽位，避免快速浏览时标签栏泛滥。
   - 满足任一条件即固化为常驻标签：双击文档树节点、双击预览标签头、在文档内发生编辑、固定（Pin）或使用 `⌘+Enter` 打开。
3. **跨空间标签协同**：
   - 支持同时打开归属不同空间的多个文档标签；归属非当前左侧文档树空间的标签在标题左侧展示该空间的语义色点微标（悬停提示所属空间名）。
   - 切换至另一空间的标签时，默认开启「同步左侧文档树至所属空间」选项（自动切换 `248px` 树至对应空间并高亮定位该节点）。
4. **容量限制、持久化与关闭保护**：
   - 建议上限 `24` 个常驻标签（支持横向平滑滚动与溢出下拉菜单）；超限时按最近最少使用（LRU）策略自动关闭最久未活跃的**非固定且非未保存状态（Dirty）**标签。
   - 标签栏快照实时写入浏览器 `localStorage` / `IndexedDB`，刷新或重启渐进式网页应用（PWA）自动还原；支持 `⌘⇧T` / `Ctrl+Shift+T` 恢复最近关闭的最多 `20` 个标签。
   - 关闭含未保存变更（`is_dirty == true`）的标签时先自动执行一次立即保存（Flush）；若因离线或版本冲突保存失败，弹出明确拦截提示（「重试保存 / 保留本地并稍后处理 / 丢弃更改并关闭」）。
   - 若已打开标签对应的文档被另一端或 MCP 移入回收站或永久删除，该标签不静默关闭，而在内容区展示只读提示横幅（支持另存副本、一键恢复或手动关闭）。

### 6.2 单用户多端实时同步（SSE + BroadcastChannel）

依据 `PRD-00` §2.2，Budde Workspace 明确不做多人实时协同编辑（CRDT / OT），所有写操作均经标准 HTTP REST 或 Streamable HTTP MCP 完成，实时通道仅承担服务端向客户端的单向下行变更通知。因此 v1 严格收敛为单一轻量协议栈，不并行维护冗余 WebSocket 通道：

1. **传输通道收敛**：
   - **跨设备/服务端推送**：统一采用 **服务器推送事件（Server-Sent Events, SSE）**（`GET /api/v1/events/stream`），天然兼容反向代理、HTTP/2 多路复用与断线重连。
   - **同浏览器多窗口瞬时协同**：同一浏览器多个标签页间通过 `BroadcastChannel("budde-workspace-sync")` 即时广播本地提交与标签操作，减少冗余网络往返。
2. **强制认证、跨源防护与空间作用域隔离（安全契约）**：
   - **会话认证机制**：`GET /api/v1/events/stream` 仅面向已认证的工作区所有者会话开放，采用 `HttpOnly` + `SameSite=Lax`（或 `Strict`）会话 Cookie，或使用支持自定义请求头的流式 `fetch` 客户端携带 `Authorization: Bearer <owner_session_token>`。
   - **严禁 URL 传参凭据**：服务端严格拒绝通过 URL 查询参数（如 `?token=`、`?access_token=`）传递任何认证令牌，命中时返回 `401 UNAUTHORIZED`，彻底杜绝凭据泄露至反向代理访问日志与浏览器历史。
   - **严格 `Origin` 白名单校验**：使用 Cookie 认证建立 SSE 长连接时，服务端强制校验 `Origin` 请求头与配置的工作区主域白名单完全匹配，拒绝跨站页面窃听事件流。
   - **MCP 令牌通道隔离**：空间作用域受限的 MCP API 令牌**禁止**接入全局工作区 SSE 事件流（一律返回 `403 TOKEN_SCOPE_DENIED`），外部智能体统一通过 `PRD-04` 定义的 `/mcp` 协议端点交互。
   - **按授权空间过滤分发**：事件流分发层在向连接写入任何事件前强制校验事件 `space_id ∈ caller.authorized_space_ids`，避免未来扩展受限会话时发生跨空间私密标题嗅探。
3. **标准事件信封（Event Envelope）**：
   ```json
   {
     "event_seq": 48291,
     "event_id": "01JFQ9A1...",
     "type": "node.revision_committed",
     "occurred_at": "2026-12-25T10:31:04Z",
     "origin_client_id": "cli_desktop_a1b2",
     "actor_type": "mcp_agent",
     "space_id": "01JFQ8...",
     "payload": {
       "node_id": "01JFQ8X2...",
       "revision_number": 14,
       "content_hash": "e3b0c442...",
       "title": "空间隔离与版本内核"
     }
   }
   ```
   - 客户端在每次 HTTP 写请求头中携带 `X-Budde-Client-Id`，收到 `origin_client_id == self` 的回声事件时仅推进本地 `last_event_seq` 游标而不重复重载编辑器。
4. **核心广播事件清单**：
   - 空间类：`space.created`、`space.updated`、`space.reordered`、`space.archived`、`space.deleted`、`space.restored`、`space.egress_policy_changed`
   - 树与节点类：`node.created`、`node.moved`、`node.renamed`、`node.metadata_updated`、`node.trashed`、`node.restored`、`node.purged`、`tree.rebalanced`
   - 内容与链接类：`node.revision_committed`、`link.graph_updated`
   - 同步控制类：`sync.heartbeat`（每 `25s`）、`sync.full_resync_required`
5. **断线重连与增量追赶（Reconnect Catch-Up）**：
   - 服务端在 PostgreSQL 事件日志表（保留最近 `24` 小时或最近 `10,000` 条事件）中持久化单调递增 `event_seq`。
   - 客户端断网重连后通过请求头 `Last-Event-ID: <last_event_seq>`（或重连参数 `cursor` 仅传非敏感序列号）增量补发缺漏事件；若游标超出缓冲窗口，服务端立即下发 `sync.full_resync_required`，客户端随即拉取空间列表摘要、当前空间树结构摘要并批量校验已打开标签的 `current_revision` 与 `content_hash`。

### 6.3 只追加不可变修订快照内核（Append-Only Immutable Revision Snapshots）

#### 6.3.1 `NodeRevision` 领域模型

| 字段名 | 类型 | 约束 | 说明 |
| :--- | :--- | :--- | :--- |
| `id` | `CHAR(26)` (`ULID`) | `PRIMARY KEY` | 修订快照唯一标识 |
| `node_id` | `CHAR(26)` (`ULID`) | `NOT NULL`, FK → `nodes(id)` `ON DELETE CASCADE` | 所属节点 ID |
| `revision_number` | `INTEGER` | `NOT NULL`, `UNIQUE(node_id, revision_number)` | 节点内严格连续单调递增版本号（`1, 2, 3...`，无空洞） |
| `previous_revision` | `INTEGER` | 可空（首版 `rev=1` 为 `NULL`，其余固定为 `revision_number - 1`） | 显式前驱修订号，供 `PRD-04` `?diff={rev}` 稳定追溯 |
| `title_snapshot` | `VARCHAR(255)` | `NOT NULL` | 提交时的文档标题快照 |
| `markdown_snapshot` | `TEXT` | 可空（`markdown` 节点 `NOT NULL`） | 不可变完整 Markdown 正文快照（底层存储启用数据库透明压缩） |
| `artifact_bundle_id` | `CHAR(26)` (`ULID`) | 可空（`html_artifact` 节点 `NOT NULL`）, FK → `html_artifact_bundles(id)` | 不可变 HTML 产物包版本引用（与 `PRD-02` §2.1 一致） |
| `content_hash` | `CHAR(64)` | `NOT NULL`, `SHA-256` | 正文或产物清单哈希，用于幂等去重与完整校验 |
| `checkpoint_kind` | `ENUM` | `autosave \| manual \| mcp_patch \| conflict_resolution \| metadata_title \| restore \| import` | 修订来源类型（与 `PRD-02` §2.1 对齐） |
| `author_type` | `ENUM` | `user \| mcp_agent \| system` | 操作者类别 |
| `author_actor_id` | `VARCHAR(64)` | `NOT NULL` | 操作用户 ID 或 MCP 令牌标识 |
| `change_summary` | `VARCHAR(240)` | 默认 `""` | 变更说明（如 MCP 传入的 patch reason 或“回滚自修订 #7”） |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL` | 修订落库时间（UTC） |

#### 6.3.2 严格不可变性与写入侧节流治理（废除后台删行压缩）

1. **严格只追加不可变（Zero Background Deletion）**：
   - 应用层与数据库角色权限禁止对 `node_revisions` 执行内容 `UPDATE` 或后台周期性 `DELETE`。
   - **废除后台按时间窗口物理删除历史修订的机制**：任意已分配 `revision_number` 的快照一旦落库，在节点被永久清除（Purge）之前永久保留，严格保证：
     - `revision_number` 永远严格连续（`1, 2, 3...`），零版本号空洞；
     - `PRD-04` 历史深链接 `?diff={rev}` 永远能精确计算 `previous_revision → rev` 的真实差异，不发生人类编辑与智能体补丁混叠；
     - `ExternalPublication.published_revision`、`ShareLink.pinned_revision` 与行内评论锚点永不悬空。
2. **写入侧节奏控制与存储效率优化（对齐 `PRD-02` §4.4）**：
   - **前端防抖与草稿落盘**：连续输入防抖 `1.5s`、最长等待 `10s` 触发自动保存；在持续编辑阶段，若需进一步降低存储增长，仅允许在**写入侧**对未曾被外部引用（无检查点、无 MCP 提交、无分享/发布/评论引用）的同一人类作者草稿通过客户端草稿缓冲节流，或对超龄只读快照行采用数据库透明块压缩（如 PostgreSQL TOAST / zstd 压缩存储，**绝不删除行或破坏 `revision_number` 连续性**）。
   - **写路径幂等**：若提交的 `title` 与 `content_hash` 与当前 `current_revision` 完全一致，服务端返回 `200 OK` 并原样返回当前版本号，不产生空修订。
   - **显式检查点（`⌘S` / `Ctrl+S`）**：立即创建 `checkpoint_kind = 'manual'` 修订记录，并在右侧 `288px` 历史面板高亮标记。
3. **无损回滚（Non-Destructive Restore）**：
   - 选中历史版本 `#K` 点击恢复时，服务端校验当前 `expected_revision == #M`，以 `#K` 的快照内容追加创建新修订 **`#M+1`**（`previous_revision = #M`，`checkpoint_kind = 'restore'`，`change_summary = "Restored from revision #K"`），历史 `#K..#M` 完整保留。

### 6.4 乐观并发控制与冲突解决闭环（Optimistic Concurrency Control & Conflict UI）

```mermaid
sequenceDiagram
    participant DevA as "设备 A (人类编辑中)"
    participant Server as "Budde API & Revision Core"
    participant Agent as "MCP Agent / 设备 B"

    DevA->>Server: "加载文档 (获得 Rev #10)"
    Agent->>Server: "PATCH /nodes/{id} (expected_revision=10)"
    Server->>Server: "校验 10==10 成功 -> 追加写入 Rev #11"
    Server-->>Agent: "200 OK (current_revision=11)"
    Server-->>DevA: "SSE: node.revision_committed (Rev #11)"

    alt "设备 A 本地无未保存变更 (Clean)"
        DevA->>Server: "GET /nodes/{id} 拉取 Rev #11"
        DevA->>DevA: "静默热更新内容并保持滚动位置"
    else "设备 A 本地有未保存草稿 (Dirty)"
        DevA->>DevA: "暂停自动保存, 持久化草稿至 IndexedDB"
        DevA->>DevA: "弹出冲突横幅 (View Diff / Keep Local / Load Latest)"
        opt "用户直接尝试保存旧草稿"
            DevA->>Server: "PUT /nodes/{id} (expected_revision=10)"
            Server-->>DevA: "409 Conflict (REVISION_CONFLICT, latest=11)"
        end
        DevA->>Server: "用户裁决后携带 expected_revision=11 提交"
        Server->>Server: "校验 11==11 成功 -> 追加写入 Rev #12 (conflict_resolution)"
        Server-->>DevA: "200 OK (current_revision=12)"
    end
```

#### 6.4.1 冲突解决 UI 状态机（Conflict Resolution States）

当活跃标签处于 `has_conflict == true` 状态时：
- **状态保护**：立即暂停该标签自动保存定时器；将本地未提交草稿以 `{ node_id, base_revision, local_content, detected_latest_revision }` 持久化至本地 `IndexedDB` 冲突暂存区，防止页面刷新或崩溃丢失本地变更。
- **非模态冲突横幅**：显示在 `38px` 紧凑文档工具栏正下方（不阻断切换其他标签），明确告知冲突来源与修订号，提供三种确定性操作：

| 冲突解决动作 | 交互行为 | 服务端提交语义 | 数据安全性保证 |
| :--- | :--- | :--- | :--- |
| **1. 查看差异（View Diff）** | 打开行级双栏/统一 Diff 对比视图：左侧为远端最新修订 `#M`（只读），右侧为基于 `#K` 的本地可编辑合并区；支持逐变更块点击「采纳远端」或「保留本地」，完成后点击「保存合并结果」 | 携带 `expected_revision = #M`、`checkpoint_kind = "conflict_resolution"` 提交合并文本，追加生成 **`#M+1`** | 双边历史 `#K`、`#M` 与合并结果 `#M+1` 全部不可变留存 |
| **2. 保留本地（Keep Local）** | 用户确认以本地草稿为准提交新修订（明确说明“远端版本 `#M` 将完整保留在修订历史中”） | 携带 `expected_revision = #M`、`checkpoint_kind = "conflict_resolution"` 提交本地草稿，追加生成 **`#M+1`** | 远端修订 `#M` 仍完整存在于不可变 `NodeRevision` 历史中，随时可查可回滚 |
| **3. 加载最新（Load Latest）** | 放弃当前本地冲突草稿并加载远端最新修订 `#M`（弹窗提供勾选项：“先将本地冲突草稿另存为当前文档的子文档副本”） | 无需改写当前节点（若勾选另存副本则调用创建子文档接口），客户端重载 `#M` 并清除未保存与冲突标记 | 避免误点丢失本地草稿，支持一键转存子文档 |

> **二次冲突防护**：若用户在 Diff 合并期间远端再次推进至 `#M+2`，提交携带 `expected_revision = #M` 将再次返回 `409 REVISION_CONFLICT`，界面刷新远端基线至 `#M+2` 供复核，绝不静默覆盖。

---

## 7. 核心 API 契约与标准错误码字典

### 7.1 核心 HTTP API 端点清单（`L0` 范围）

> **统一鉴权与越权响应不变量**：
> 1. 所有 `/api/v1/*` 端点强制要求有效认证（工作区所有者会话或已授权的 API 令牌）。
> 2. 所有按 `node_id` 或 `space_id` 读取/检索端点（`GET /api/v1/nodes/{id}`、`GET /api/v1/nodes/{id}/links`、`GET /api/v1/nodes/{id}/revisions*`、`GET /api/v1/search`）强制执行主体授权空间集合交集过滤；当空间作用域受限的调用方请求未授权空间的 `node_id` 时，服务端统一返回 **`404 Not Found`（`NOT_FOUND`）**而非 `403`，杜绝通过 `ULID` 探测私密空间文档存在性。

| 资源域 | 方法与路径 | 核心职责与关键参数 |
| :--- | :--- | :--- |
| **Space** | `GET /api/v1/spaces` | 列出主体已授权空间（按 `sort_order` 排序；`?include=archived\|trashed`） |
| **Space** | `POST /api/v1/spaces` | 创建空间（指定 `name`、`slug`、`icon`、`policy_preset`、`egress_policy`、`lifecycle_enabled`） |
| **Space** | `PATCH /api/v1/spaces/{id}` | 更新名称、图标、排序、`lifecycle_enabled` 或 `egress_policy`（变更出站策略须带 `expected_policy_version` 及对应确认参数；归档态允许安全收紧） |
| **Space** | `POST /api/v1/spaces/{id}/archive` / `unarchive` | 空间只读归档与解冻 |
| **Space** | `GET /api/v1/spaces/{id}/delete-preflight` | 空间删除前置风险检查清单 |
| **Space** | `DELETE /api/v1/spaces/{id}` / `POST .../restore` / `DELETE .../purge` | 空间两阶段安全软删除（需 `confirm_space_name`）、恢复（含 `slug` 冲突自动重命名）与永久物理清除 |
| **Node & Tree** | `GET /api/v1/spaces/{space_id}/tree` | 获取单空间树结构摘要（支持 `?parent_id=` 懒加载与 `?depth=` 深度控制） |
| **Node & Tree** | `POST /api/v1/spaces/{space_id}/nodes` | 创建 `markdown` 或 `html_artifact` 节点（支持 `parent_id`、`insert_position`、`slug` 白名单校验、正文上限校验） |
| **Node & Tree** | `GET /api/v1/nodes/{id}` | 获取节点详情（含 `current_revision`、`ancestors[]`、直接子节点计数；越权空间返回 `404`） |
| **Node & Tree** | `PUT /api/v1/nodes/{id}` | 更新文档正文（及可选标题/标签）（**必填 `expected_revision`**，正文硬上限 `2 MiB` 默认，返回新 `current_revision`） |
| **Node & Tree** | `PATCH /api/v1/nodes/{id}/metadata` | **轻量局部元数据更新**（支持仅更新 `title`、`slug`、`icon`、`tags`；**必填 `expected_revision`**；修改 `title` 时递增 `current_revision` 并写入 `NodeRevision(metadata_title)`；仅修改 `slug`/`icon`/`tags` 时校验 `expected_revision` 后原子更新元数据并广播 `node.metadata_updated`，不重写大体积正文快照） |
| **Node & Tree** | `POST /api/v1/nodes/{id}/move/preflight` | 跨空间移动只读预检（返回受影响节点数、全维度 `egress_diff`、活跃/暂停分享、发布绑定、已纳入生命周期节点与媒体/产物包统计） |
| **Node & Tree** | `POST /api/v1/nodes/{id}/move` | 同空间重排/换父或跨空间迁移（双空间整型顾问锁、防循环、深度、出站确认、分享强制吊销、生命周期迁移策略与媒体空间克隆） |
| **Node & Tree** | `DELETE /api/v1/nodes/{id}` | 软删除（`?strategy=cascade_trash\|reparent_children`；批次根置空 `parent_id`） |
| **Node & Tree** | `GET /api/v1/spaces/{space_id}/trash` | 列出空间回收站条目（按 `deleted_root_id` 聚合展示） |
| **Node & Tree** | `POST /api/v1/nodes/{id}/restore` / `DELETE /api/v1/nodes/{id}/purge` | 回收站整树恢复（空间顾问锁、完备同空间孤儿回退与 `slug` 消重）与永久物理清除 |
| **Links** | `GET /api/v1/nodes/{id}/links` | 获取当前节点的反向链接与出链（跨空间受限令牌自动脱敏为 `restricted`） |
| **Search** | `GET /api/v1/search` | 全文检索（`?q=&space_id=&tag=&kind=&scope=active\|archived\|trash&limit=&cursor=`，强制叠加授权空间过滤） |
| **Revisions** | `GET /api/v1/nodes/{id}/revisions` | 分页获取只追加不可变修订列表；`GET .../revisions/{rev}` 获取指定快照 |
| **Revisions** | `GET /api/v1/nodes/{id}/revisions/diff?from=A&to=B` | 服务端计算两修订间的结构化行级 Diff |
| **Revisions** | `POST /api/v1/nodes/{id}/revisions/{rev}/restore` | 以历史版本内容追加创建新修订（**必填 `expected_revision`**） |
| **Realtime** | `GET /api/v1/events/stream` | 唯一 SSE 增量事件流（仅工作区所有者会话 + `Origin` 校验，禁 URL 令牌传参，支持 `Last-Event-ID` 断线追赶） |

### 7.2 关键请求与响应负载示例

#### 示例 A：跨空间移动触发出站边界降级拦截（`409 Conflict`）

**请求**：
```http
POST /api/v1/nodes/01JFQ8X2K9M4N5P6Q7R8S9T0UV/move
Content-Type: application/json
X-Budde-Client-Id: cli_web_9f3a

{
  "target_space_id": "01JFQ7PUBLICSPACE000000001",
  "target_parent_id": null,
  "position": "inside"
}
```

**响应（未确认降级时被服务端拦截）**：
```json
{
  "error": {
    "code": "CROSS_SPACE_EGRESS_DOWNGRADE",
    "message": "Target space weakens egress security constraints compared to source space; explicit confirmation is required.",
    "details": {
      "source_space_id": "01JFQ7PRIVATESPACE00000001",
      "target_space_id": "01JFQ7PUBLICSPACE000000001",
      "affected_node_count": 14,
      "weakened_constraints": {
        "allow_public_share": { "from": false, "to": true },
        "added_publish_targets": ["target_01JFQ8..."]
      }
    }
  },
  "request_id": "req_01JFQ9Z0..."
}
```

#### 示例 B：乐观并发版本冲突响应（`409 Conflict`）

**响应**：
```json
{
  "error": {
    "code": "REVISION_CONFLICT",
    "message": "Expected revision 10 does not match current server revision 11.",
    "details": {
      "node_id": "01JFQ8X2K9M4N5P6Q7R8S9T0UV",
      "expected_revision": 10,
      "current_revision": 11,
      "latest_content_hash": "8f434346648f6b96df89dda901c5176b10a6d83961dd3c1ac88b59b2dc327aa4",
      "latest_author_type": "mcp_agent",
      "latest_author_actor_id": "mcp_tok_01JFQ...",
      "latest_updated_at": "2026-12-25T10:31:04Z"
    }
  },
  "request_id": "req_01JFQ9Z5..."
}
```

### 7.3 标准错误码字典（严格对齐 `PRD-00` §4.5 注册表）

| 标准错误码 | HTTP 状态 | 触发条件 | 客户端处理建议 |
| :--- | :---: | :--- | :--- |
| `UNAUTHORIZED` | `401` | 缺少有效凭据、会话失效或试图经 URL 查询参数传递令牌 | 引导重新登录；修正客户端认证头 |
| `TOKEN_SCOPE_DENIED` | `403` | API/MCP 令牌缺少所需权限、或受限令牌尝试连接全局 SSE 流 | 提示权限范围不足并记录审计事件 |
| `NOT_FOUND` | `404` | 目标空间/节点不存在，或受限调用方请求未授权空间的 `node_id` | 提示资源不可访问（不区分不存在与无权） |
| `SPACE_EGRESS_FORBIDDEN` | `403` | 违反目标空间 `egress_policy`（`allow_public_share=false`、目标不在 `allowed_publish_targets` 或 `allow_raw_markdown_download=false`） | 依据 `details.policy_field` 展示对应空间策略限制说明 |
| `LIFECYCLE_DISABLED_IN_SPACE` | `403` | 对 `lifecycle_enabled=false` 的空间执行生命周期写操作（与 `PRD-03` 对齐） | 引导前往空间设置开启生命周期模块 |
| `SPACE_ARCHIVED_READONLY` | `403` | 向已归档空间执行内容写入、移动或删除（安全止损收紧操作豁免） | 提示空间已只读归档，提供「取消归档」引导 |
| `CROSS_SPACE_MCP_DENIED` | `403` | MCP 令牌试图执行越权跨空间迁移或未获授权的出站边界降级 | 记录审计日志并返回明确权限不足原因 |
| `SPACE_SLUG_CONFLICT` | `409` | 同工作区活跃空间中 `slug` 重复 | 提示用户修改 `slug` 或采用系统建议后缀 |
| `LAST_ACTIVE_SPACE` | `409` | 试图归档或删除工作区最后一个活跃空间 | 拦截操作并提示工作区至少保留一个活跃空间 |
| `ACTIVE_SHARES_EXIST` | `409` | 关闭 `allow_public_share` 时存在活跃分享且未指定 `cascade_action`（与 `PRD-05` 对齐） | 弹出确认框让用户选择 `suspend` 或 `revoke_all` |
| `ACTIVE_PUBLICATIONS_EXIST` | `409` | 移除 `allowed_publish_targets` 项时存在在途或已同步发布记录且未确认（与 `PRD-05` 对齐） | 展示受影响发布清单并确认下线通道策略 |
| `CROSS_SPACE_EGRESS_DOWNGRADE` | `409` | 跨空间移动放宽了源空间任一出站安全基线且未携带 `confirm_egress_downgrade: true` | 弹出风险确认框，确认后携带标记重试 |
| `CROSS_SPACE_POLICY_TIGHTENING` | `409` | 跨空间移动存在将被强制吊销的存量分享或受限发布绑定且未携带 `confirm_policy_tightening: true` | 展示将被立即吊销的分享与受限发布清单，确认后重试 |
| `LIFECYCLE_MIGRATION_REQUIRED` | `409` | 跨空间移动子树含已纳入生命周期节点但未指定合法 `lifecycle_migration` 策略 | 弹出生命周期迁移选项（移除/退回池/映射至目标类型与阶段） |
| `NODE_ALREADY_DELETED` | `409` | 对已在回收站的节点执行编辑、移动或重复软删除 | 提示文档位于回收站，须先恢复再编辑 |
| `NODE_NOT_IN_TRASH` | `409` | 未经 `force_purge` 直接对活跃节点调用永久物理清除 | 引导先移入回收站 |
| `REVISION_CONFLICT` | `409` | 写请求携带的 `expected_revision` 与服务端 `current_revision` 不一致 | 暂停自动保存，进入三态冲突解决 UI |
| `SHARE_LINK_GONE` | `410` | 分享链接已撤销、暂停、过期或所属空间关闭公开分享（带 `Cache-Control: no-store`） | 公开网关渲染明确失效提示页 |
| `PAYLOAD_TOO_LARGE` | `413` | 单篇 Markdown 正文超过配置硬上限（默认 `2 MiB`） | 提示拆分子文档或将重型资源作为附件上传 |
| `TREE_CYCLE_DETECTED` | `409` | 移动节点将导致 `parent_id` 出现自引用或闭环（规范码 `ERR_NODE_CYCLE_DETECTED`，对齐 `PRD-00 §4.6` 与 `api/openapi.yaml`） | 撤销拖放动画并轻提示不可移入自身子文档 |
| `CROSS_SPACE_PARENT_FORBIDDEN` | `422` | 指定 `parent_id` 与当前节点不属于同一 `space_id`（与 `PRD-00` §4.5 对齐） | 拦截操作并提示使用显式跨空间移动接口 |
| `NODE_MAX_DEPTH_EXCEEDED` | `422` | 创建或移动子树后总深度超过 `32` 层 | 阻断操作并提示层级深度已达上限（32 层） |
| `NODE_SLUG_INVALID` | `422` | `Node.slug` 违反字符白名单或命中保留词黑名单 | 高亮 `slug` 输入框提示合规格式 |
| `SPACE_DELETE_CONFIRM_MISMATCH` | `400` | 软删除或清除空间时输入的确认空间名不匹配 | 高亮输入框提示精确核对空间名称 |
| `SORT_ORDER_INVALID` | `400` | 非法字符或超长的排序定位参数 | 刷新局部树状态后重试 |
| `SEARCH_QUERY_INVALID` | `400` | 检索语法非法或查询串超长（`> 512` 字符） | 提示修正查询语法 |

---

## 8. 边界条件与异常场景矩阵

| 编号 | 边界场景 | 预期系统行为与约束 |
| :---: | :--- | :--- |
| **EC-01** | **并发双向成环移动**（客户端 A 移 X→Y 下，同时客户端 B 移 Y→X 下） | 服务端在 Go 侧计算确定性锁键 `int32(fnv32a(space_id))` 并调用 `pg_advisory_xact_lock(LOCK_NS_SPACE_TREE, k)` 串行化同空间拓扑变更；先到事务成功，后到事务在 CTE 祖先链校验中检出环路并返回 `409 ERR_NODE_CYCLE_DETECTED`，数据库零环路。 |
| **EC-02** | **跨空间双向并发移动死锁**（同时移 Space1→Space2 与 Space2→Space1） | 服务端计算两空间整型锁键 `k1, k2` 并严格按 `min(k1, k2)` → `max(k1, k2)` 升序获取双空间顾问锁（`k1 == k2` 时仅锁一次），从根因消除数据库死锁。 |
| **EC-03** | **跨空间迁移含生命周期、隔离媒体与 HTML 产物包的深层子树** | 预检准确统计活跃节点数、已纳入生命周期节点、媒体与产物包数；确认后单事务原子迁移 `nodes.space_id`、按指定策略迁移或移除 `NodeLifecycle`（满足 `INV-LC-01`）、按 `(target_space_id, sha256)` 克隆/复用 `MediaBlob` 与 `HtmlArtifactBundle` 并强制吊销子树内全部公开分享。 |
| **EC-04** | **子树存在先前已单独软删除的子节点时执行跨空间移动** | 因软删除批次根在进入回收站时已将 `parent_id` 置空（仅留 `original_parent_id`），跨空间移动仅迁移活跃子树，不夹带原空间回收站条目，且数据库零跨空间父子边；后续在原空间恢复该回收站条目时，因 `original_parent.space_id != restoring_node.space_id` 触发孤儿回退至原空间根目录。 |
| **EC-05** | **跨空间移动“伪等价策略”绕过密码或有效期上限** | 即使两空间 `allow_public_share` 与 `allowed_publish_targets` 相同，只要 `require_share_password`、`max_share_ttl_hours`、`allow_raw_markdown_download` 或 `require_human_approval_for_mcp_egress` 存在差异即触发全维度边界对比；且所有跨空间移动均强制原子吊销存量 `PublicShare`（`HTTP 410`），彻底杜绝策略绕过。 |
| **EC-06** | **将空间 `allow_public_share` 由 `true` 改为 `false`** | 存在活跃分享时返回 `409 ACTIVE_SHARES_EXIST` 要求选择 `suspend` 或 `revoke_all`；提交后分享网关基于运行时联合校验立即返回 `HTTP 410 Gone` + `Cache-Control: no-store`；即使日后重开 `allow_public_share = true`，已暂停或吊销链接均不自动恢复对外访问。 |
| **EC-07** | **归档空间下发生分享链接泄露或令牌异常需要应急止损** | 归档空间虽冻结一切内容写入，但永久豁免安全收紧操作：所有者无需取消归档即可直接关闭 `allow_public_share`、吊销泄露的 `PublicShare`、中止外发或撤回 MCP 令牌权限。 |
| **EC-08** | **软删除空间后同名 `slug` 被新空间占用，30 天内恢复旧空间** | 恢复事务检测到活跃 `slug` 冲突后自动追加确定性后缀（如 `-restored-a9k2`）并返回 `slug_renamed: true`；恢复后原已吊销的公开分享与已剥离的 MCP 令牌授权均保持失效态。 |
| **EC-09** | **删除含子文档的父文档时存在已单独删除的孙节点** | `cascade_trash` 仅标记 `deleted_at IS NULL` 的活跃后代使用本次 `deleted_root_id`；早先单独删除的孙节点保持其原 `deleted_root_id`，恢复父文档时不会误恢复早先主动删除的孙节点。 |
| **EC-10** | **对高扇出节点执行 `reparent_children` 且目标层存在同名 `slug` 或排序间隙过窄** | `reparent_children` 在空间顾问锁内批量提升直接子节点，自动对目标层 `slug` 碰撞项追加后缀消重，间隙不足或 `sort_order > 48` 字节时自动执行该层局部再平衡并广播 `tree.rebalanced`，同时精确重算原父节点 `has_children`。 |
| **EC-11** | **跨 7 天以上的历史修订经 `?diff={rev}` 深链接复核 AI 补丁** | 因废除后台删行压缩，所有历史 `NodeRevision` 保持只追加不可变与连续 `revision_number`（显式记录 `previous_revision`），任意历史 `?diff={rev}` 与 `ExternalPublication.published_revision` 永久精确可溯。 |
| **EC-12** | **受限 MCP 令牌尝试订阅全局 SSE 流或探测未授权空间 `node_id`** | 全局 SSE 端点拒绝 MCP 令牌（`403 TOKEN_SCOPE_DENIED`）及任何 URL 查询参数传令牌（`401 UNAUTHORIZED`）；受限令牌调用节点详情或搜索未授权空间时统一返回 `404 NOT_FOUND` 或空结果，反向链接跨空间节点脱敏为 `restricted`。 |
| **EC-13** | **文档正文超 `2 MiB`、非法 `Node.slug`（如 `../etc`）或高频右键重命名** | 超限正文直接返回 `413 PAYLOAD_TOO_LARGE`；非法 `slug` 返回 `422 NODE_SLUG_INVALID`；右键重命名/改图标走 `PATCH /api/v1/nodes/{id}/metadata` 并校验 `expected_revision`，避免与编辑器全量正文保存产生竞态覆盖。 |
| **EC-14** | **含 `<!-- budde:children -->` 指令的父文档被生成单节点公开分享链接** | 工作区内部实时渲染子文档目录（单块默认上限 `100` 条）；在 `PRD-05` 单节点公开分享网关视图中静默忽略该指令块与自动底部子文档区，零子文档标题泄露。 |
| **EC-15** | **离线编辑后重新连网且远端已被 MCP Agent 修改** | 客户端断网期间将草稿暂存 `IndexedDB`；重连后携带原 `expected_revision` 自动提交并触发 `409 REVISION_CONFLICT`，自动进入三选一冲突解决横幅。 |
| **EC-16** | **代码块内出现 `[[01J...]]` 字面量与 `html_artifact` 作为父文档** | AST 解析器跳过围栏代码块与行内代码中的 `[[...]]`，零误报反向链接；`html_artifact` 节点可正常承载 `markdown` 与 `html_artifact` 子文档，面包屑与子文档树一视同仁。 |

---

## 9. 可验证验收标准（Acceptance Criteria）

### 9.1 空间信任域、出站治理与归档止损（对应 `M1` 基础 + `M3` 出站联动）

- **AC-1.1（预设与三端出站强制一致）**：`Given` 在 `strict_private` 空间中存在文档 `N`，`When` 分别通过 Web UI、HTTP API 及拥有该空间写权限的 MCP 令牌尝试创建公开分享或触发外部发布，`Then` Web UI 禁用操作并提示策略限制，HTTP API 返回 `403 SPACE_EGRESS_FORBIDDEN`（附 `policy_field`），MCP 返回 `isError: true` 且错误码 `SPACE_EGRESS_FORBIDDEN`，数据库零分享/发布记录生成。
- **AC-1.2（策略收紧级联双模式与即时 `410`）**：`Given` `standard` 空间存在 3 条活跃公开分享，`When` 未传 `cascade_action` 将 `allow_public_share` 改为 `false`，`Then` 返回 `409 ACTIVE_SHARES_EXIST`；`When` 分别以 `cascade_action = "suspend"` 与 `"revoke_all"` 确认提交，`Then` 全部 3 条分享立即在公开分享网关返回 `HTTP 410 Gone` 且响应头包含 `Cache-Control: no-store`；随后将 `allow_public_share` 改回 `true` 时，既有 `suspended_by_policy` 与 `revoked` 分享均保持不可访问（零自动复苏）。
- **AC-1.3（生命周期模块开关可逆无损）**：`Given` 某空间开启 `lifecycle_enabled = true` 且有 5 篇节点已纳入生命周期，`When` 关闭 `lifecycle_enabled` 后再次重新开启，`Then` 关闭期间生命周期入口隐藏、API/MCP 写操作返回 `403 LIFECYCLE_DISABLED_IN_SPACE`，重新开启后 5 篇节点的 `NodeLifecycle` 与配置 100% 原样恢复。
- **AC-1.4（安全删除、恢复冲突与归档应急止损）**：
  - `Given` 工作区仅剩 1 个活跃空间，`When` 尝试归档或删除该空间，`Then` 返回 `409 LAST_ACTIVE_SPACE`。
  - `Given` 存在 `>= 2` 个活跃空间，软删除 `Space A` 后创建同名 `slug` 的新活跃空间，`When` 30 天内恢复 `Space A`，`Then` `Space A` 自动重命名 `slug`（返回 `slug_renamed: true`），且原已吊销的公开分享与 MCP 令牌授权均保持失效态。
  - `Given` `Space B` 处于 `archived` 只读态且保留 1 条公开分享，`When` 尝试编辑其下文档，`Then` 返回 `403 SPACE_ARCHIVED_READONLY`；`When` 在不取消归档的情况下直接关闭 `allow_public_share` 或吊销该分享，`Then` 操作成功且网关立即返回 `HTTP 410 Gone`（`Cache-Control: no-store`）。

### 9.2 递归文档树、跨空间全实体迁移与回收站（对应 `M1` + `M2/M3` 联动）

- **AC-2.1（任意递归与跨类型嵌套）**：`Given` 空间根下存在 `html_artifact` 文档 `A`，`When` 在 `A` 下创建 `markdown` 子文档 `B`，再在 `B` 下创建 `html_artifact` 子文档 `C`，`Then` 文档树、祖先面包屑（`Space / A / B / C`）与子文档索引块均准确呈现，且三者均可独立编辑或沙箱预览。
- **AC-2.2（防循环、跨空间父节点与深度护栏）**：`Given` 链式子树 `A → B → C`，`When` 尝试将 `A` 移入 `C` 之下（含并发双向移动 `A→B` 与 `B→A`），`Then` 服务端在双参数命名空间顾问锁内阻断环路并返回 `422 TREE_CYCLE_DETECTED`；指定异空间 `parent_id` 返回 `422 CROSS_SPACE_PARENT_FORBIDDEN`；移动后总深度超过 `32` 层返回 `422 NODE_MAX_DEPTH_EXCEEDED`。
- **AC-2.3（跨空间移动全实体闭环：生命周期 + 媒体 + 全维度策略 + 强制吊销）**：
  - `Given` `Space A`（`require_share_password = false`、`lifecycle_enabled = true`）下有文档 `D`（含 2 篇子文档、1 个已纳入生命周期条目、1 张空间隔离图片 `MediaBlob`、1 个 `html_artifact` 子产物包及 1 条无密码活跃公开分享），目标为 `Space B`（`require_share_password = true`、`lifecycle_enabled = true`）；
  - `When` 执行预检与跨空间迁移（确认吊销分享并指定 `lifecycle_migration.strategy = "map_to_target"`）；
  - `Then`（1）原无密码分享被原子置为 `revoked`（`revoke_reason = 'node_moved_space'`）并在网关立即返回 `HTTP 410 Gone`；（2）`NodeLifecycle` 的 `space_id`、`item_type_id`、`stage_id` 在单事务内合法映射至 `Space B`（满足 `INV-LC-01`）；（3）文档图片与 HTML 产物包在 `Space B` 下 `100%` 正常渲染，且在 `Space A` 执行 GC 后 `Space B` 资源零损坏。
  - 若目标空间放宽任意 6 项 `egress_policy` 安全约束且未携带 `confirm_egress_downgrade: true`，必须返回 `409 CROSS_SPACE_EGRESS_DOWNGRADE`。
- **AC-2.4（回收站无跨空间父子边与孤儿安全回退）**：`Given` `Space A` 中父文档 `P` 有活跃子文档 `C1` 与先前单独软删除的子文档 `C2`，`When` 将 `P` 跨空间移至 `Space B` 后，在 `Space A` 回收站点击恢复 `C2`，`Then` 迁移后 `C2` 留在 `Space A` 且数据库无跨空间 `parent_id` 边；恢复 `C2` 时自动触发孤儿回退挂载至 `Space A` 根目录（`restored_to_root_fallback: true`），绝不跨空间挂载至 `Space B` 的 `P` 下。
- **AC-2.5（`reparent_children` 消重、分数索引再平衡与写边界防护）**：`Given` 对含子节点且同层已有冲突 `slug` 的父文档执行 `reparent_children`，`Then` 子节点自动提升并完成 `slug` 消重、`sort_order` 分配（连续同间隙插入 `60` 次后自动触发局部再平衡并推送 `tree.rebalanced`）与 `has_children` 精确回写；提交非法 `Node.slug`（如 `../a`、`con`）返回 `422 NODE_SLUG_INVALID`，提交超 `2 MiB` 正文返回 `413 PAYLOAD_TOO_LARGE`，通过 `PATCH /api/v1/nodes/{id}/metadata` 修改图标不覆盖并发编辑器正文。

### 9.3 双向链接、反向链接与导航（对应 `M1`）

- **AC-3.1（重命名与移动不变性）**：`Given` 文档 `A` 正文包含 `[[ULID_B]]` 与 `[[ULID_B|自定义名]]`，`When` 将文档 `B` 重命名为 `B-New` 并移动至另一空间的深层子树下，`Then` 文档 `A` 原文零改写，无别名链接实时渲染为 `B-New`，带别名链接保留 `自定义名`，两者均可跳转至新位置，且 `B` 的反向链接面板正常展示 `A`。
- **AC-3.2（软/硬删除断链与代码块隔离）**：`Given` 文档 `A` 链接至 `B` 且在围栏代码块内含 `[[ULID_C]]`，`Then` `node_links` 不收录 `ULID_C`；软删除 `B` 时 `A` 渲染为「回收站态」并支持一键恢复；永久清除 `B` 时 `A` 渲染为「断链态」并提供修复选项，源正文未被静默改写。
- **AC-3.3（子文档索引块上限与公开分享静默屏蔽）**：`Given` 父文档含 `150` 篇子文档且正文包含 `<!-- budde:children view="list" depth="1" sort="tree" -->`，`Then` 工作区阅读页默认渲染前 `100` 项并展示「查看全部 150 项」入口；将该父文档生成单节点公开分享后，公开阅读页静默屏蔽该指令块与自动底部子文档区，响应 HTML 中不包含任何子文档标题。

### 9.4 全文检索与命令面板（对应 `M1`）

- **AC-4.1（可复现规模与延迟压测）**：`Given` 单节点 `4 vCPU / 8 GiB RAM` 基准环境运行标准调优的 PostgreSQL 16，预置 `50,000` 篇中英文混合文档（均长 `3 KB`，含 Markdown 与 HTML Artifact），`When` 以 `10` 并发客户端持续 `60s` 执行含 CJK 单/双字短词、英文词干、精确短语及 `space:`/`tag:`/`kind:` 组合过滤的混合检索查询，`Then` 服务端全文检索响应 **P95 < 150ms**，标题前缀检索 **P95 < 50ms**，新提交修订经异步索引在 **P99 < 1,000ms** 内可被命中。
- **AC-4.2（全键盘 `⌘K` 与空间作用域过滤）**：`Given` 打开 `⌘K` 面板快速连续键入字符，`When` 仅使用 `↑/↓`、`Tab`、`Enter`、`⌘+Enter`、`Esc` 操作，`Then` 无鼠标即可完成过滤、激活已打开标签或新建标签打开，过期在途请求被 `AbortController` 中止无闪回；受限令牌调用 `/api/v1/search` 仅返回授权空间结果，指定未授权 `space:` 返回空集。

### 9.5 多标签、实时同步安全、不可变修订与乐观并发（对应 `M1` + `M2` 协同）

- **AC-5.1（SSE 认证安全与跨空间存在性防探测）**：`Given` 工作区存在 `strict_private` 空间与受限 MCP 令牌，`When` 尝试以 URL 查询参数 `?token=...` 连接 `/api/v1/events/stream`，`Then` 返回 `401 UNAUTHORIZED`；`When` 使用受限 MCP 令牌连接 `/api/v1/events/stream`，`Then` 返回 `403 TOKEN_SCOPE_DENIED`；`When` 跨站非法 `Origin` 携带 Cookie 请求 SSE，`Then` 服务端拒绝连接；`When` 受限令牌通过 `GET /api/v1/nodes/{private_ulid}` 探测私密空间节点，`Then` 统一返回 `404 NOT_FOUND`。
- **AC-5.2（多端静默热更新与断线追赶）**：`Given` 设备 A 与设备 B 均以所有者会话打开同一文档（无本地未保存更改），`When` 设备 B 提交 `Rev #5`，`Then` 设备 A 在 `2s` 内经 SSE 收到事件并静默刷新至 `Rev #5` 且保持滚动位置；设备 A 断网 `5` 分钟后重连可凭 `Last-Event-ID` 增量补齐期间变更。
- **AC-5.3（乐观并发冲突闭环与只追加不可变深链接）**：`Given` 设备 A 在 `Rev #5` 上存在本地未保存草稿，同时 MCP 代理基于 `Rev #5` 提交 `Rev #6`，`When` 设备 A 触发保存，`Then` 服务端返回 `409 REVISION_CONFLICT`，设备 A 暂停自动保存并将草稿暂存 `IndexedDB`；经「View Diff / Keep Local / Load Latest」完成闭环后追加生成 `Rev #7`。同时，系统在运行超过 `30` 天后，任意历史修订（含非手动检查点及前驱版本）均保持只追加不可变且 `revision_number` 严格连续，历史深链接 `?diff={rev}` 与回滚操作 `100%` 精确可用。
