# 板块三：内置可选生命周期推进模块 PRD（`03-lifecycle-management.md`）

| 文档属性 | 内容 |
| :--- | :--- |
| **文档编号** | `PRD-03` |
| **所属产品** | Budde Workspace |
| **架构层级** | `L1` 可选内置协作与推进层（正交挂载于 `L0` 文档核心） |
| **文档状态** | 评审收敛定稿（已对齐 `PRD-00`–`PRD-06` 跨模块契约与安全边界） |
| **关联模块** | [`00-master-prd.md`](./00-master-prd.md) / [`01-workspace-and-node-core.md`](./01-workspace-and-node-core.md) / [`02-dual-mode-editor-and-artifacts.md`](./02-dual-mode-editor-and-artifacts.md) / [`04-ai-native-and-mcp.md`](./04-ai-native-and-mcp.md) / [`05-sharing-and-external-publishing.md`](./05-sharing-and-external-publishing.md) / [`06-storage-sync-and-portability.md`](./06-storage-sync-and-portability.md) / [`DESIGN.md`](../../DESIGN.md) |

---

## 1. 模块定位与核心设计原则

### 1.1 问题定义与目标

在个人知识管理与项目协作场景中，用户常面临两类结构性割裂：

1. **知识库缺乏推进维度**：纯文档工具擅长沉淀静态笔记，但当一篇研究笔记、产品提案或技术方案需要跨周推进、分阶段跟踪与定期复盘时，用户不得不额外维护手工索引页或切换至外部任务工具，导致“推进状态”与“真实文档”脱节。
2. **传统项目管理工具侵入纯文档**：以数据库表格或任务卡片为核心的工具，往往把状态、负责人、优先级等工作流字段强行施加到所有内容对象上，破坏纯知识写作的克制体验，并难以让一条轻量想法平滑演进为包含多篇子文档与交互成果的完整知识树。

本模块定义 Budde Workspace 的**可选正交生命周期（Optional Orthogonal Lifecycle）**能力：在不改动 `L0` 文档优先核心模型的前提下，为任意需要推进的内容节点（`Node`）提供 `1:0..1` 可选挂载的状态机、多视图调度、原地生长与自定义阶段治理能力。

### 1.2 核心产品原则（不可违背约束）

1. **纯文档零侵入原则（Zero Intrusion on Pure Documents）**
   - `L0` `Node` 核心模型与数据表不包含任何生命周期字段，其内容形态枚举 `Node.kind` 严格保持创建后不可变的 `markdown | html_artifact` 二元集合（不向 `L0` 注入任何生命周期专属节点类型）；`NodeLifecycle` 通过 `1:0..1` 外键关联独立存储。
   - 未纳入推进的纯文档在阅读态、编辑态、目录树、搜索结果以及 Markdown 可读镜像（Readable Mirror）导出中，均不展示任何工作流控件，也不注入任何生命周期 YAML 前置元数据（YAML Frontmatter）。
2. **显式纳入与无损移除原则（Explicit Enrollment & Clean Un-enrollment）**
   - **显式纳入（`+ 纳入推进`）**：仅当用户（或已获授权的智能体 Agent）显式执行纳入动作，或通过推进池快速捕获创建条目时，系统才为该 `Node` 挂载 `NodeLifecycle` 记录。任意 `Node.kind`（`markdown`、`html_artifact`）均可独立纳入。
   - **无损移除（`移除推进属性`）**：用户可随时对已纳入推进的节点执行移除推进属性。该操作仅解除 `NodeLifecycle` 挂载记录（并写入一条审计事件），使节点恢复为 100% 标准纯文档（含原本以卡片态快速捕获的 `markdown` 节点）；**严禁修改或删除该节点的通用唯一按时间排序标识符（ULID）、`Node.kind`、正文内容、修订历史、`parent_id` 位置、子文档树、双向链接、附件、公开分享链接或外部发布记录**。
   - **再次纳入语义**：移除推进属性后，该节点可再次执行 `+ 纳入推进`，系统创建全新的 `NodeLifecycle` 实例（历史审计事件仍按 `node_id` 保留在活动日志中供追溯，但不强制恢复已移除的旧状态）。
3. **空间级能力开关与只读态冻结（Space-Level Module Toggle & Archive Freeze）**
   - 每个空间（`Space`）拥有独立模块布尔开关 `Space.enabled_modules.lifecycle`（对齐 `PRD-01` §2.4，默认 `false`，可按空间独立开启或关闭）。
   - 当 `Space.enabled_modules.lifecycle = false` 时：
     - 界面隐藏 `42px` 左侧停靠导轨的生命周期入口、文档 `38px` 顶栏中的生命周期胶囊、`288px` 右侧面板中的生命周期页签，以及指向该空间的全局快速捕获选项；
     - 后端 REST API 与原生流式 HTTP 模型上下文协议（Streamable HTTP MCP）服务端对指向该空间的**全部生命周期读与写请求**统一拦截并返回 `HTTP 403 Forbidden`，错误码 `ERR_SPACE_MODULE_DISABLED`（纯文档读写接口如 `get_node` / `list_tree` 正常放行且 `lifecycle` 投影返回 `null`）；
     - **零数据销毁**：关闭开关不删除该空间内已有的 `NodeLifecycle`、`ItemType`、`LifecycleStage`、`LifecycleBatch` 及 `LifecycleEvent` 数据；重新开启开关后，所有配置与推进状态原样恢复。
   - **归档空间只读冻结（对齐 `PRD-01` §2.5）**：当 `Space.status = 'archived'` 时，该空间的生命周期视图进入只读模式，**全部生命周期写操作（含单条更新、复盘确认、批量归档/撤销、类型与阶段配置变更及 MCP 写入）一律拦截并返回 `HTTP 403 Forbidden`（`ERR_SPACE_ARCHIVED_READONLY`）**，且该空间内所有条目停止触发 `needs_review` 待复盘提醒。
4. **跨空间严格隔离（Strict Space Isolation）**
   - 推进类型（`ItemType`）、自定义阶段（`LifecycleStage`）、批次记录（`LifecycleBatch`）、视图查询与统计聚合均严格限定于单个 `Space` 作用域内，禁止任何节点（含回收站软删除节点）跨空间引用其他空间的 `ItemType` 或 `LifecycleStage`。

---

## 2. 领域模型与数据契约

> **跨模块单一事实来源（SSOT）声明**：本章节定义的 `ItemType`、`LifecycleStage`、`NodeLifecycle`、`LifecycleBatch` 与 `LifecycleEvent` 为 Budde Workspace `L1` 生命周期能力的单一权威数据模型。`NodeLifecycle.status`（五态：`pool | active | paused | done | archived`）与 `PRD-00` 概览中的三泳道概念严格映射：`pool → Pool`，`active / paused / done → Active & Board`，`archived → Archive`；文档级标签统一归属 `L0` `Node.tags`（`PRD-01` §3.1），`NodeLifecycle` 不重复存储标签数组；可选字段 `priority` 与 `due_date` 直接对齐 `PRD-00`/`04`/`06` 契约。

### 2.1 实体关系图（ER Diagram）

```mermaid
erDiagram
    SPACE ||--o{ NODE : "contains"
    SPACE ||--o{ ITEM_TYPE : "defines"
    SPACE ||--o{ LIFECYCLE_STAGE : "scopes"
    SPACE ||--o{ LIFECYCLE_BATCH : "tracks"
    NODE ||--o{ NODE : "parent_id nests"
    NODE ||--o| NODE_LIFECYCLE : "attaches 1:0..1"
    ITEM_TYPE ||--|{ LIFECYCLE_STAGE : "owns >= 1"
    ITEM_TYPE |o--o{ NODE_LIFECYCLE : "classifies"
    LIFECYCLE_STAGE |o--o{ NODE_LIFECYCLE : "tracks current"
    LIFECYCLE_STAGE |o--o{ NODE_LIFECYCLE : "snapshots previous"
    NODE |o--o{ LIFECYCLE_EVENT : "audits"
    LIFECYCLE_BATCH |o--o{ LIFECYCLE_EVENT : "groups"

    SPACE {
        string id PK "ULID"
        string slug UK
        string status "active | archived | trashed"
        jsonb enabled_modules "lifecycle: boolean"
        int lifecycle_config_version
    }

    NODE {
        string id PK "Immutable ULID"
        string space_id FK
        string parent_id FK "Nullable recursive tree"
        string kind "markdown | html_artifact (immutable)"
        string title
        string content_hash "SHA-256"
        int current_revision
        timestamp deleted_at "Nullable soft delete"
    }

    NODE_LIFECYCLE {
        string node_id PK "FK to NODE.id"
        string space_id FK
        string status "pool | active | paused | done | archived"
        string entry_presentation "card | expanded"
        string item_type_id FK "Nullable in pool or pool-archived"
        string stage_id FK "Only non-null in active|paused|done"
        string previous_status "Non-null iff archived"
        string previous_stage_id FK "Non-null iff archived from active|paused|done"
        string priority "Nullable p0 | p1 | p2 | p3"
        date due_date "Nullable YYYY-MM-DD"
        boolean is_pinned
        timestamp pinned_at
        string review_mode "inherit | custom | disabled"
        int review_days_override "Nullable 1..365"
        timestamp last_reviewed_at
        timestamp next_review_due_at "Indexed nullable UTC"
        timestamp entered_stage_at
        timestamp completed_at
        timestamp archived_at
        int lifecycle_version "OCC version"
    }

    ITEM_TYPE {
        string id PK "ULID"
        string space_id FK
        string slug
        string name
        string color_token
        string icon
        int default_review_days "Nullable 1..365"
        int sort_order
        boolean is_default
    }

    LIFECYCLE_STAGE {
        string id PK "ULID"
        string space_id FK
        string item_type_id FK
        string slug
        string name
        string color_token
        int sort_order
        boolean is_initial
    }

    LIFECYCLE_BATCH {
        string id PK "ULID"
        string space_id FK
        string batch_type "batch_archive_done | batch_triage"
        string actor_type "user | system"
        string actor_id
        string idempotency_key "Nullable unique per space"
        int affected_count
        jsonb items_snapshot "node_id + post-batch lifecycle_version"
        timestamp expires_at "24h undo window"
        timestamp undone_at "Nullable"
        timestamp created_at
    }

    LIFECYCLE_EVENT {
        string id PK "ULID"
        string space_id FK
        string node_id FK "Nullable for space-level config_migrated"
        string batch_id FK "Nullable"
        string event_type
        string actor_type "user | agent | system"
        string actor_id
        jsonb from_state
        jsonb to_state
        string reason
        timestamp created_at
    }
```

### 2.2 核心实体字段定义

#### 2.2.1 `NodeLifecycle`（节点生命周期挂载表）

| 字段名 | 类型 | 必填 | 默认值 | 约束与业务语义 |
| :--- | :--- | :---: | :---: | :--- |
| `node_id` | `ULID` (PK/FK) | 是 | - | 关联 `Node.id`，全局唯一，强制保障 `1:0..1` 关系 |
| `space_id` | `ULID` (FK) | 是 | - | 与关联 `Node.space_id` 保持严格一致，用于空间隔离索引与联合外键约束 |
| `status` | `enum` | 是 | `'pool'` | 取值：`pool`、`active`、`paused`、`done`、`archived` |
| `entry_presentation` | `enum` | 是 | `'expanded'` | `L1` 展示形态：`card`（通过快速捕获创建的轻量卡片呈现，且仍为标准 `Node.kind = 'markdown'`）或 `expanded`（完整根文档呈现）；显式纳入已有文档时默认为 `'expanded'` |
| `item_type_id` | `ULID` (FK) | 条件 | `null` | `status IN ('active', 'paused', 'done')` 时**必填**；`status = 'pool'` 时可为空（支持零摩擦仅标题捕获）或预选同空间类型；`status = 'archived'` 时若 `previous_status = 'pool'` 则可为空或保留原预选类型，若 `previous_status IN ('active', 'paused', 'done')` 则**必填** |
| `stage_id` | `ULID` (FK) | 条件 | `null` | **仅当 `status IN ('active', 'paused', 'done')` 时非空**，且必须满足 `LifecycleStage.item_type_id = NodeLifecycle.item_type_id`；`status IN ('pool', 'archived')` 时**必须为 `null`** |
| `previous_status` | `enum` | 条件 | `null` | **当且仅当 `status = 'archived'` 时非空**，记录归档前状态（`pool` / `active` / `paused` / `done`），供“恢复至原阶段”使用 |
| `previous_stage_id` | `ULID` (FK) | 条件 | `null` | **当且仅当 `status = 'archived' AND previous_status IN ('active', 'paused', 'done')` 时非空**，受同类型复合外键与阶段删除原子迁移事务同步维护；其他情形（含 `previous_status = 'pool'`）必须为 `null` |
| `priority` | `enum` | 否 | `null` | 可选优先级：`p0`、`p1`、`p2`、`p3` 或 `null`（不强制填写，保持纯轻量体验） |
| `due_date` | `date` | 否 | `null` | 可选目标完成日期（`YYYY-MM-DD`），仅作参考排序与筛选，不强制触发告警 |
| `is_pinned` | `boolean` | 是 | `false` | 置顶标记，仅在 `Active` 视图各子筛选下生效 |
| `pinned_at` | `timestamptz` | 否 | `null` | 置顶时间戳（UTC）；取消置顶或退回池/归档时清零 |
| `review_mode` | `enum` | 是 | `'inherit'` | 复盘周期模式：`inherit`（继承所属 `ItemType.default_review_days`）、`custom`（使用本节点自定义天数）、`disabled`（本节点关闭复盘提醒） |
| `review_days_override` | `int` | 条件 | `null` | 当 `review_mode = 'custom'` 时必填，取值范围 `1..365`；其他模式下必须为 `null` |
| `last_reviewed_at` | `timestamptz` | 是 | `enrolled_at` | 最近一次有效复盘/推进时间戳（UTC） |
| `next_review_due_at` | `timestamptz` | 否 | 计算值 | 预计算的下一次待复盘截止时刻（UTC），用于高效索引筛选与排序；非 `active` 状态或复盘关闭时为 `null` |
| `entered_stage_at` | `timestamptz` | 否 | `null` | 进入当前 `stage_id` 的时间戳（UTC）；`stage_id` 为空时为 `null` |
| `completed_at` | `timestamptz` | 否 | `null` | 进入 `done` 状态的时间戳（UTC）；重开回到 `active` 或退回 `pool` 时清零（进入 `archived` 时保留供归档筛选与回溯） |
| `archived_at` | `timestamptz` | 否 | `null` | 进入 `archived` 状态的时间戳（UTC）；从归档恢复时清零 |
| `lifecycle_version` | `int` | 是 | `1` | 生命周期专用乐观并发控制（Optimistic Concurrency Control, OCC）版本号，与 `Node.current_revision` 严格分离；每次显式生命周期状态变更与配置迁移自增 `1`（后台正文自动保存触发的静默复盘时间刷新**不递增**此版本） |
| `enrolled_at` | `timestamptz` | 是 | `now()` | 纳入推进的时间戳（UTC） |
| `updated_at` | `timestamptz` | 是 | `now()` | 最近一次生命周期属性更新时间戳（UTC） |

#### 2.2.2 `ItemType`（推进类型配置）

| 字段名 | 类型 | 必填 | 约束与业务语义 |
| :--- | :--- | :---: | :--- |
| `id` | `ULID` (PK) | 是 | 不可变唯一标识 |
| `space_id` | `ULID` (FK) | 是 | 所属空间 ID；单空间上限 `20` 个类型 |
| `slug` | `string` | 是 | 空间内唯一，格式 `^[a-z0-9][a-z0-9-]{0,39}$`，用于 API/MCP 与便携工作区包导出稳定引用 |
| `name` | `string` | 是 | 显示名称，`1..32` 字符，空间内去重（忽略首尾空格） |
| `color_token` | `enum` | 是 | 绑定 `DESIGN.md` 语义色板令牌：`accent-blue`、`accent-teal`、`accent-green`、`accent-amber`、`accent-orange`、`accent-rose`、`accent-purple`、`accent-slate` |
| `icon` | `string` | 是 | 标准图标标识（受控白名单，如 `book-open`、`layers`、`check-circle-2`、`compass`、`sparkles`、`flask-conical` 等） |
| `default_review_days` | `int` | 否 | 默认复盘周期天数，`1..365` 或 `null`（表示该类型默认不开启复盘提醒） |
| `sort_order` | `int` | 是 | 升序排列权重，决定 Board 泳道与下拉选项顺序 |
| `is_default` | `boolean` | 是 | 每个存在至少 1 个类型的空间内，有且仅有 1 个默认类型（供 `⌘Enter` 直达推进与快速分诊使用） |

#### 2.2.3 `LifecycleStage`（类型专属推进阶段）

| 字段名 | 类型 | 必填 | 约束与业务语义 |
| :--- | :--- | :---: | :--- |
| `id` | `ULID` (PK) | 是 | 不可变唯一标识 |
| `space_id` | `ULID` (FK) | 是 | 冗余空间 ID，与 `ItemType.space_id` 强制一致 |
| `item_type_id` | `ULID` (FK) | 是 | 所属推进类型；单个 `ItemType` 下限 `1` 个、上限 `12` 个阶段 |
| `slug` | `string` | 是 | 在 `(item_type_id, slug)` 下唯一，格式 `^[a-z0-9][a-z0-9-]{0,39}$` |
| `name` | `string` | 是 | 显示名称，`1..24` 字符，同类型下唯一 |
| `color_token` | `enum` | 是 | 绑定 `DESIGN.md` 同组 8 语义色板令牌，默认继承所属 `ItemType.color_token`，支持按阶段微调 |
| `sort_order` | `int` | 是 | 同类型下严格递增顺序，定义 Board 列顺序与“上一阶段 / 下一阶段”步进路径 |
| `is_initial` | `boolean` | 是 | 同一个 `ItemType` 内有且仅有 1 个 `is_initial = true` 阶段，作为条目首次进入 `active` 时的默认落地阶段 |

#### 2.2.4 `LifecycleBatch`（批量操作与可撤回批次记录）

用于持久化批量归档已完成与批量分诊的执行凭证，保障批次幂等性与 `24h` 安全撤回窗口：

| 字段名 | 类型 | 说明 |
| :--- | :--- | :--- |
| `id` | `ULID` (PK) | 批次唯一标识（即响应返回的 `batch_id`） |
| `space_id` | `ULID` (FK) | 所属空间 ID |
| `batch_type` | `enum` | `batch_archive_done`（支持撤回）或 `batch_triage`（仅审计与幂等） |
| `actor_type` / `actor_id` | `enum` / `string` | 固定为 `user`（或 `system`）；批量治理操作不对 MCP 开放 |
| `idempotency_key` | `string` | 可选客户端幂等键，同 `(space_id, batch_type, idempotency_key)` 24 小时内唯一 |
| `affected_count` | `int` | 实际发生变更的节点数量（硬上限 `<= 500`） |
| `items_snapshot` | `jsonb` | 仅记录 `[{ "node_id": "...", "post_batch_lifecycle_version": 6 }]` 轻量化校验清单，**不缓存易失效的旧 `stage_id`** |
| `expires_at` | `timestamptz` | 撤回截止时刻（默认 `created_at + 24h`），超期后由后台任务定期清理或拒绝撤回 |
| `undone_at` | `timestamptz` | 非空表示已执行过撤回 |
| `created_at` | `timestamptz` | 创建时刻（UTC） |

#### 2.2.5 `LifecycleEvent`（生命周期审计日志）

| 字段名 | 类型 | 说明 |
| :--- | :--- | :--- |
| `id` | `ULID` (PK) | 事件唯一标识 |
| `space_id` | `ULID` (FK) | 关联空间 ID |
| `node_id` | `ULID` (FK) | 关联节点 ID；**可为空**——单节点事件必填，空间级配置迁移（`config_migrated`）与批次摘要事件（`batch_archived`、`batch_undone`）可置 `null` 以避免批量操作产生数千行锁放大 |
| `batch_id` | `ULID` (FK) | 可选关联 `LifecycleBatch.id` |
| `event_type` | `enum` | `enrolled`、`detached`、`status_changed`、`stage_changed`、`type_changed`、`reviewed`、`expanded_presentation`、`batch_archived`、`batch_undone`、`restored`、`config_migrated`、`cross_space_migrated` |
| `actor_type` / `actor_id` | `enum` / `string` | 区分 `user`（人类用户）、`agent`（MCP Token ID）或 `system` |
| `from_state` / `to_state` | `jsonb` | 变更前后关键状态快照（配置迁移事件记录 `{ deleted_id, slug, strategy, target_id, stage_mapping, migrated_count }`） |
| `reason` | `string` | 可选说明（例如迁移策略、暂停原因或 Agent 推进备注） |
| `created_at` | `timestamptz` | 发生时刻（UTC） |

### 2.3 核心数据不变量（Database & Domain Invariants）

| 编号 | 不变量描述 | 强制层 |
| :--- | :--- | :--- |
| **INV-LC-01** | `NodeLifecycle.space_id` 必须与 `Node.space_id`、`ItemType.space_id`、`LifecycleStage.space_id` 完全一致，杜绝跨空间脏引用（涵盖活跃节点与回收站软删除节点）。 | PostgreSQL 复合外键 `(space_id, node_id)`、`(space_id, item_type_id)`、`(space_id, stage_id)`、`(space_id, previous_stage_id)` + 服务层校验 |
| **INV-LC-02** | 当 `stage_id` 非空时，`LifecycleStage.item_type_id` 必须等于 `NodeLifecycle.item_type_id`；当 `previous_stage_id` 非空时，`LifecycleStage.item_type_id` 同样必须等于 `NodeLifecycle.item_type_id`。 | PostgreSQL 复合外键 `(space_id, item_type_id, stage_id)` 与 `(space_id, item_type_id, previous_stage_id)` |
| **INV-LC-03** | **严格分态字段闭合**：<br>1. `status IN ('active', 'paused', 'done')`：`item_type_id IS NOT NULL AND stage_id IS NOT NULL AND previous_status IS NULL AND previous_stage_id IS NULL AND archived_at IS NULL`；<br>2. `status = 'pool'`：`stage_id IS NULL AND previous_status IS NULL AND previous_stage_id IS NULL AND archived_at IS NULL`（`item_type_id` 可空）；<br>3. `status = 'archived'`：`stage_id IS NULL AND archived_at IS NOT NULL AND previous_status IS NOT NULL AND previous_status != 'archived'`，且当 `previous_status = 'pool'` 时 `previous_stage_id IS NULL`，当 `previous_status IN ('active', 'paused', 'done')` 时 `item_type_id IS NOT NULL AND previous_stage_id IS NOT NULL`。 | PostgreSQL 表级 `CHECK` 约束 |
| **INV-LC-04** | `review_mode = 'custom'` 时 `review_days_override BETWEEN 1 AND 365`，其他模式下 `review_days_override IS NULL`；`status != 'active'` 或 `review_mode = 'disabled'` 时 `next_review_due_at IS NULL`。 | PostgreSQL 表级 `CHECK` 约束 |
| **INV-LC-05** | 任一 `ItemType` 在任意时刻至少存在 `1` 个 `LifecycleStage`，且有且仅有 `1` 个 `is_initial = true`；每个存在至少 `1` 个 `ItemType` 的空间有且仅有 `1` 个 `is_default = true`。 | 局部唯一索引 + 事务守卫 |
| **INV-LC-06** | 软删除（`Node.deleted_at IS NOT NULL`）节点自动从 Pool / Active / Board / Archive 四大视图与待复盘计数中过滤，但其 `NodeLifecycle` 数据与跨空间/阶段迁移一致性继续受事务维护；从回收站恢复时同步恢复视图可见性；永久清除节点时级联清理 `NodeLifecycle`。 | 查询层统一过滤条件 + 外键级联 + 迁移覆盖软删除行 |
| **INV-LC-07** | 查询性能索引约束：建立复合部分索引 `(space_id, next_review_due_at) WHERE status = 'active' AND next_review_due_at IS NOT NULL`、`(space_id, status, item_type_id, stage_id)` 与 `(space_id, archived_at DESC) WHERE status = 'archived'`，保障高条目规模下四视图查询稳定低延迟。 | PostgreSQL 索引定义 |

---

## 3. 生命周期状态机与复盘判定规则

### 3.1 完整状态机图

```mermaid
stateDiagram-v2
    [*] --> PureDocument : "创建标准 L0 文档 (kind = markdown | html_artifact)"
    PureDocument --> pool : "显式纳入 (+ 纳入推进至池)"
    PureDocument --> active : "显式纳入 (+ 纳入推进并选择类型)"
    [*] --> pool : "快速捕获 Enter (L0 markdown + card 呈现)"
    [*] --> active : "快速捕获 Cmd/Ctrl+Enter (L0 markdown + card 呈现)"

    pool --> active : "投入推进 (指定类型与初始阶段)"
    pool --> archived : "放弃/沉淀归档 (stage_id=null, prev=pool)"
    pool --> PureDocument : "移除推进属性"

    active --> active : "切换阶段 / 更换类型 / 标记已复盘"
    active --> paused : "暂缓推进"
    active --> done : "标记完成"
    active --> pool : "退回池 (重新分诊)"
    active --> archived : "中途归档 (stage_id=null, prev=active)"
    active --> PureDocument : "移除推进属性"

    paused --> active : "恢复推进"
    paused --> done : "直接标记完成"
    paused --> pool : "退回池"
    paused --> archived : "归档 (stage_id=null, prev=paused)"
    paused --> PureDocument : "移除推进属性"

    done --> active : "重新打开推进"
    done --> archived : "完成归档 / 批量归档已完成 (stage_id=null, prev=done)"
    done --> PureDocument : "移除推进属性"

    archived --> pool : "恢复至原状态 (原为 pool)"
    archived --> active : "恢复至原阶段 / 重新激活"
    archived --> paused : "恢复至原状态 (原为 paused)"
    archived --> done : "恢复至原状态 (原为 done)"
    archived --> PureDocument : "移除推进属性"
```

### 3.2 状态迁移矩阵与守卫条件

> **全局通用前置守卫（所有写迁移均强制执行）**：
> 1. `Space.status == 'active'`（归档空间返回 `403 ERR_SPACE_ARCHIVED_READONLY`，回收站空间返回 `404 ERR_NOT_FOUND`）；
> 2. `Space.enabled_modules.lifecycle == true`（否则返回 `403 ERR_SPACE_MODULE_DISABLED`）；
> 3. 目标 `Node.deleted_at IS NULL`（回收站内节点禁止流转，返回 `409 ERR_NODE_TRASHED`）；
> 4. 修改已有 `NodeLifecycle` 时校验 `expected_lifecycle_version == current.lifecycle_version`（不匹配返回 `409 ERR_LIFECYCLE_VERSION_CONFLICT`），成功提交时 `lifecycle_version += 1`。

| 原状态 | 目标状态 | 触发动作 | 专项守卫（Guards） | 字段与时间戳副作用（Side Effects） |
| :--- | :--- | :--- | :--- | :--- |
| 无（纯文档） | `pool` | `+ 纳入推进`（默认）或快速捕获 `Enter` | 若传入 `item_type_id`，必须同属当前空间 | 创建 `NodeLifecycle`：`status='pool'`、`entry_presentation`（快速捕获为 `'card'`，已有文档为 `'expanded'`）、`stage_id=null`、`previous_status=null`、`previous_stage_id=null`、`last_reviewed_at=now()`、`next_review_due_at=null` |
| 无（纯文档） | `active` | `+ 纳入推进`（选类型）或快速捕获 `⌘Enter` | 空间至少存在 1 个 `ItemType`（否则 `422 ERR_NO_ITEM_TYPE_CONFIGURED`） | 创建 `NodeLifecycle`：`status='active'`、`item_type_id=<选定或默认>`、`stage_id=<选定或 is_initial>`、`entered_stage_at=now()`、`last_reviewed_at=now()`、重算 `next_review_due_at` |
| `pool` | `active` | 投入推进 | 指定有效 `item_type_id`（缺省取预选值或空间默认类型）及有效 `stage_id`（缺省取 `is_initial`） | `status='active'`、`entered_stage_at=now()`、`last_reviewed_at=now()`、重算 `next_review_due_at` |
| `pool` | `archived` | 归档 | 无 | `previous_status='pool'`、`previous_stage_id=null`、`stage_id=null`（保留或清空 `item_type_id` 均满足 `INV-LC-03`）、`status='archived'`、`archived_at=now()`、`is_pinned=false`、`pinned_at=null`、`next_review_due_at=null` |
| `active` | `active` | 切换阶段 / 更换类型 | 目标 `stage_id` 属于目标 `item_type_id` | 更新 `item_type_id`/`stage_id`、`entered_stage_at=now()`（阶段变化时）、`last_reviewed_at=now()`、重算 `next_review_due_at` |
| `active` | `paused` | 暂停推进 | 无 | `status='paused'`、`next_review_due_at=null`（保留当前 `item_type_id` 与 `stage_id`，方便日后原位恢复） |
| `active` | `done` | 标记完成 | 无 | `status='done'`、`completed_at=now()`、`last_reviewed_at=now()`、`next_review_due_at=null`（保留所属 `item_type_id` 与末次 `stage_id` 供 Board 按类型展示已完成列与归档统计） |
| `active` / `paused` | `pool` | 退回池 | 无 | `status='pool'`、`stage_id=null`、`entered_stage_at=null`、`completed_at=null`、`is_pinned=false`、`pinned_at=null`、`next_review_due_at=null`（可保留 `item_type_id` 作为预选参考或由参数清空） |
| `paused` | `active` | 恢复推进 | 当前 `item_type_id` 与 `stage_id` 有效 | `status='active'`、`last_reviewed_at=now()`、重算 `next_review_due_at` |
| `paused` | `done` | 标记完成 | 无 | `status='done'`、`completed_at=now()`、`last_reviewed_at=now()`、`next_review_due_at=null` |
| `done` | `active` | 重新打开 | 指定或沿用有效 `stage_id` | `status='active'`、`completed_at=null`、`last_reviewed_at=now()`、重算 `next_review_due_at` |
| `active` / `paused` / `done` | `archived` | 归档 / 批量归档已完成 | 无 | `previous_status=<原状态>`、`previous_stage_id=<原 stage_id>`、**`stage_id=null`**、`status='archived'`、`archived_at=now()`、`is_pinned=false`、`pinned_at=null`、`next_review_due_at=null` |
| `archived` | `previous_status` | 恢复至原阶段 | `status = 'archived'` | `status=previous_status`、`stage_id=previous_stage_id`、`previous_status=null`、`previous_stage_id=null`、`archived_at=null`、`last_reviewed_at=now()`；若恢复后 `status='active'` 则重算 `next_review_due_at`；若恢复后 `status='done'` 则保留原 `completed_at` |
| `archived` | `active` | 恢复并重新激活 | 若原记录无 `item_type_id`（例如从 `pool` 归档），须指定目标 `item_type_id` 与 `stage_id`；若原记录为 `pool` 且已有预选类型，缺省落入其 `is_initial` 阶段 | `status='active'`、`stage_id=<指定或 previous_stage_id 或 is_initial>`、`completed_at=null`、`archived_at=null`、`previous_status=null`、`previous_stage_id=null`、`last_reviewed_at=now()`、`entered_stage_at=now()`、重算 `next_review_due_at` |
| 任意状态 | 无（纯文档） | 移除推进属性 | 节点已挂载 `NodeLifecycle` | 物理删除 `NodeLifecycle` 行；写入 `LifecycleEvent(event_type='detached')`；`Node` 标识、形态、正文、子文档树与链接完全不变 |

> **禁止的非法迁移**：`pool -> done`、`pool -> paused`、`done -> paused`、`done -> pool` 不允许直接跳转（服务端返回 `HTTP 422 ERR_INVALID_LIFECYCLE_TRANSITION`），确保状态语义清晰；若用户确实需将 `done` 条目重新纳入分诊，可先重开至 `active` 再退回 `pool`，或直接移除推进属性。

### 3.3 关键时间戳语义、节流刷新与乐观锁隔离规则

1. **`last_reviewed_at`（最近复盘/活跃推进时间）**
   - **刷新触发器（仅限以下 3 类明确信号）**：
     1. **显式复盘确认**：用户点击 `✓ 已复盘`（或调用 `POST .../review` / MCP `update_lifecycle(mark_reviewed=true)`）——递增 `lifecycle_version` 并写入 `reviewed` 审计事件。
     2. **显式生命周期流转**：纳入推进、由 `pool`/`paused`/`done`/`archived` 转为 `active`、在 `active` 下切换 `stage_id` 或 `item_type_id`、由 `archived` 恢复至原状态——递增 `lifecycle_version`。
     3. **节点正文实质变更（节流静默刷新，不触发版本冲突）**：
        - **实质变更确定性判定**：当 `Node` 提交新的 `NodeRevision` 且 `Node.content_hash`（`SHA-256`）较上一持久化版本发生变化时，视为实质正文变更。
        - **节流与无锁冲突规则**：若该节点所属 `Space.status == 'active'` 且 `NodeLifecycle.status == 'active'`，仅当满足 **`(needs_review == true) OR (now_utc - last_reviewed_at >= 5 minutes)`** 时，执行一条无乐观锁依赖的条件原子更新，将 `last_reviewed_at = now_utc` 并重算 `next_review_due_at`，**且绝不递增 `lifecycle_version`**。
        - **设计收益**：在 `PRD-02` 每 `1500ms–10s` 触发自动保存（Autosave）的连续写作过程中，既保证正在编辑的文档不会误报超期，又彻底避免后台自动保存与用户在顶栏/看板/MCP 同步切换阶段之间产生高频 `409 ERR_LIFECYCLE_VERSION_CONFLICT` 竞态。
   - **不刷新场景**：打开文档阅读、切换标签页、仅修改置顶状态（`is_pinned`）、修改 `review_mode`/`priority`/`due_date` 配置本身，或仅编辑其子文档（子文档属于独立节点，若父推进项本身需要更新结论，应更新父文档或一键点击 `✓ 已复盘`）。
2. **`archived_at`（归档时间）**
   - 仅在进入 `archived` 状态时写入当前 UTC 时间；任何归档恢复操作均将其重置为 `null`。
   - `Archive` 视图按 `archived_at DESC` 排序与按时间区间筛选，确保列表顺序稳定，不受归档后对文档正文的零星修订干扰。

### 3.4 `needs_review`（待复盘）精确判定逻辑

系统采用“**确定性有效周期 + 预计算截止时间戳 `next_review_due_at`**”机制，兼顾判定准确性与索引查询性能：

1. **前置空间与节点过滤**：
   - 若 `Space.status != 'active'`（例如归档空间）、`Space.enabled_modules.lifecycle != true` 或 `Node.deleted_at IS NOT NULL`：`needs_review` 强制为 `false`，且不计入任何待复盘徽标与列表。
2. **有效复盘天数（`effective_review_days`）计算**：
   - 若 `NodeLifecycle.status != 'active'`：返回 `null`（`pool`、`paused`、`done`、`archived` 状态**永不触发** `needs_review = true`）。
   - 若 `NodeLifecycle.review_mode == 'disabled'`：返回 `null`。
   - 若 `NodeLifecycle.review_mode == 'custom'`：返回 `NodeLifecycle.review_days_override`（范围 `1..365`）。
   - 若 `NodeLifecycle.review_mode == 'inherit'`：返回关联 `ItemType.default_review_days`（可为 `null`）。
3. **截止时间戳（`next_review_due_at`）维护**：
   - 当 `effective_review_days` 非空时：`next_review_due_at = last_reviewed_at + (effective_review_days * 86400 秒)`（精确到 UTC 秒级）。
   - 当 `effective_review_days` 为空时：`next_review_due_at = null`。
   - 当用户修改某 `ItemType.default_review_days` 时，系统在同一事务内通过单条集合 `UPDATE` 重算该类型下所有 `status = 'active' AND review_mode = 'inherit'` 记录的 `next_review_due_at`（不递增单条 `lifecycle_version`，仅递增 `Space.lifecycle_config_version`）。
4. **运行时布尔判定与超期展示**：
   - `needs_review = (Space.status == 'active') AND (Node.deleted_at IS NULL) AND (status == 'active') AND (next_review_due_at IS NOT NULL) AND (now_utc >= next_review_due_at)`。
   - **超期天数展示**：`overdue_days = floor((now_utc - next_review_due_at) / 86400s)`：
     - `overdue_days == 0`（已到复盘点但不足 24 小时）：展示 `待复盘 · 今日到期`；
     - `overdue_days >= 1`：展示 `待复盘 · 超期 {overdue_days} 天`；
   - **正常态剩余展示**：当 `status == 'active'`、`next_review_due_at IS NOT NULL` 且未到期时，`remaining_days = ceil((next_review_due_at - now_utc) / 86400s)`，在胶囊浮层与右侧 `288px` 生命周期面板中以低对比度中性文字提示 `复盘正常 · 剩余 {remaining_days} 天`。

---

## 4. 原地生长演进（In-Place Growth）

Budde Workspace 消除“轻量捕获想法”与“正式知识文档树”之间的格式鸿沟：一条从推进池随手记下的想法，从诞生之初就是标准的 `L0` `markdown` 文档节点，仅通过 `NodeLifecycle.entry_presentation` 区分轻量卡片呈现与完整文档呈现，因而可以在**零 `L0` 类型改写、不重建对象、不迁移链接、不丢失历史**的前提下，原地成长为一棵结构化子文档树。

### 4.1 三阶段原地演进路径

```mermaid
flowchart LR
    S1["阶段 1: L0 markdown + entry_presentation=card (ULID 01J...ABC · pool 或 active)"] -->|"显式展开 / 拖入主目录树 / 创建首篇子文档"| S2["阶段 2: L0 markdown + entry_presentation=expanded (同一 ULID · 完整文档呈现)"]
    S2 -->|"通过 parent_id 挂载子文档或 HTML 产物"| S3["阶段 3: 根文档 + 递归子文档树 (同一 ULID · 子节点默认纯 L0 文档)"]
```

| 演进阶段 | `L0` `Node.kind` | `L1` `entry_presentation` | 形态与触发展开规则 |
| :--- | :---: | :---: | :--- |
| **阶段 1：轻量卡片呈现** | `markdown`（始终不变） | `card` | 仅标题（必填）+ 可选数行简短备忘；通过 `⌥⇧N` 或 Pool 顶栏零摩擦创建。若 `parent_id IS NULL` 且 `has_children = false`，默认收纳于 `248px` 文档树底部的可折叠 `推进捕获（卡片态）` 分组，点击即可在标准三模编辑器（`Edit \| Split \| Source`）中直接写作 |
| **阶段 2：完整根文档呈现** | `markdown`（始终不变） | `expanded` | **仅由以下 3 类确定性动作显式切换**（不做脆弱的正文字数自动跳变，避免写作自动保存期间发生意外重排）：（1）用户在池视图或文档生命周期浮层点击 `展开为正式文档`；（2）在该节点下新建首篇子文档或将其他节点拖入为其子节点；（3）将该节点从底部捕获分组拖拽至 `248px` 主文档树任意位置 |
| **阶段 3：结构化子文档树** | 根节点 `markdown` + 任意递归子节点（`markdown` / `html_artifact`） | `expanded` | 根文档承担推进总览与结论沉淀，子文档按 `parent_id` 递归承载调研资料、方案草稿、会议纪要、交互式 HTML 产物等 |

### 4.2 原地生长不可变约束（Preservation Guarantees）

1. **`ULID` 与 `Node.kind` 永久不变**：全路径始终复用同一个 `Node.id` 且 `Node.kind = 'markdown'` 保持不可变（严格遵守 `PRD-01` §3.1），既有的 `[[ULID|标题]]` 双向链接、反向链接索引与稳定深链接（`/s/{space_slug}/n/{ulid}`）零失效。
2. **修订历史与审计连续**：切换 `entry_presentation = 'expanded'` 仅更新 `NodeLifecycle` 并追加 `LifecycleEvent(event_type='expanded_presentation')`，完全不影响 `NodeRevision` 历史与正文自动保存。
3. **移除推进属性零幽灵节点**：即使对仍处于 `entry_presentation = 'card'` 的池条目执行 `移除推进属性`，删除 `NodeLifecycle` 后该节点天然就是一篇标准 `L0` `markdown` 纯文档，立即在主文档树、三模编辑器、全文检索与可读镜像导出中正常可见，绝不产生不可识别的幽灵形态。
4. **单向展开简化原则**：`card -> expanded` 为单向切换，已展开为正式文档的节点不退回 `card`，避免包含复杂正文或子文档树的节点被重新折叠回底部捕获区。

### 4.3 递归子文档树、`html_artifact` 与跨空间整树迁移边界

1. **子文档默认不继承生命周期**：在已纳入推进的根文档下创建子文档（`parent_id = root_node_id`）时，子文档默认为纯 `L0` 文档（不自动创建 `NodeLifecycle` 记录），避免看板与推进列表被大量过程性资料淹没。
2. **支持显式独立纳入**：若某篇子文档本身需要独立跟踪交付周期（例如子课题报告或独立评审稿），用户可对该子文档显式执行 `+ 纳入推进`；父子节点的 `NodeLifecycle` 状态机彼此独立，不产生强制级联覆盖，但视图中可展示父节点面包屑提示其归属上下文。
3. **直接子文档计数（`child_count` 精确口径）**：已纳入推进的节点在 `Active` 列表、`Board` 卡片、文档顶栏浮层与右侧检视面板中展示的 `child_count`，统一定义为**直接未删除子文档数量**（`COUNT(*) WHERE parent_id = node.id AND deleted_at IS NULL`），与 `PRD-01` 树懒加载口径完全一致，列表查询通过单次 `GROUP BY parent_id` 聚合，杜绝 N+1 递归查询退化。点击计数胶囊可在左侧 `248px` 文档树中定位并展开该节点子树。
4. **交互式 HTML 产物（`html_artifact`）直接纳入**：`html_artifact` 节点支持直接挂载 `NodeLifecycle`（`entry_presentation = 'expanded'`），例如将一份交互式数据分析报告纳入“审校”阶段，**不改变**其 `Node.kind` 与沙箱内容安全策略（Content-Security-Policy, CSP）隔离，且同样允许在其下挂载子文档。
5. **同空间移动与跨空间整子树生命周期迁移契约（对齐 `PRD-01` §3.5.2）**：
   - **同空间移动**：在同一 `Space` 内调整任意节点（及其子树）的 `parent_id` 时，子树内所有 `NodeLifecycle` 完整保留。
   - **跨空间移动（覆盖纯文档父节点携已纳入子文档情形）**：
     - 无论被移动的根节点自身是否纳入推进，只要发生跨 `Space` 移动，服务端必须在统一跨空间移动预检（与 `PRD-01` 出站策略降级/收紧预检合并在同一次预检响应中）中，**递归扫描目标节点及其全部活跃后代与随迁回收站后代（`deleted_at IS NOT NULL`）**的 `NodeLifecycle` 记录。
     - 若整棵子树中 `NodeLifecycle` 记录数为 `0`：直接按纯文档跨空间移动流程处理，不触发任何生命周期迁移弹窗。
     - 若整棵子树包含 `>= 1` 条 `NodeLifecycle` 记录（含根为纯文档、仅后代已纳入或处于回收站的情形），且请求未携带显式 `lifecycle_migration` 方案时，服务端统一拦截并返回 `HTTP 409 Conflict`（错误码 `ERR_CROSS_SPACE_LIFECYCLE_MIGRATION_REQUIRED`），附带受影响节点总数、各状态分布（含 `archived` 与 `trashed`）及涉及的源空间 `ItemType` 清单。
     - 用户确认后，后端在与 `PRD-01` §3.3 一致的**双空间字典序事务顾问锁**保护下，在**单个原子性、一致性、隔离性与持久性（ACID）事务**内连同 `Node.space_id` 更新同步完成整树生命周期处置（涵盖活跃与随迁回收站后代），确保提交瞬间 `INV-LC-01` 复合外键 100% 成立：
       - **当目标空间 `enabled_modules.lifecycle == false`**：仅允许以下二选一：
         1. `detach_lifecycle`：批量删除子树内全部 `NodeLifecycle` 记录（节点全部回归纯文档，正文与子文档树完整保留）；
         2. `demote_to_pool`：将子树内全部 `NodeLifecycle` 统一改写为 `space_id = target_space_id`、`status = 'pool'`、`item_type_id = null`、`stage_id = null`、`previous_status = null`、`previous_stage_id = null`、`archived_at = null`、`completed_at = null`、`is_pinned = false`、`pinned_at = null`、`next_review_due_at = null`，并保持隐藏直至目标空间日后开启生命周期模块（零跨空间外键引用）。
       - **当目标空间 `enabled_modules.lifecycle == true`**：允许以下三选一：
         1. `map_to_target`（默认推荐）：将涉及的源 `ItemType` 整体或逐一映射至目标空间指定 `target_item_type_id` 与 `target_stage_id`（缺省取目标类型 `is_initial` 阶段）：
            - `active` / `paused` / `done` 节点原子更新 `space_id`、`item_type_id`、`stage_id`，`active` 且 `review_mode = 'inherit'` 节点重算 `next_review_due_at`；
            - `archived` 节点保持 `archived` 态，原子更新 `space_id`；若 `previous_status IN ('active', 'paused', 'done')`，同步重映射 `item_type_id` 与 `previous_stage_id` 至目标空间对应类型与阶段；若 `previous_status = 'pool'`，按映射更新或清空 `item_type_id` 且保持 `stage_id = null`、`previous_stage_id = null`；
            - `pool` 节点原子更新 `space_id` 并按映射更新或清空预选 `item_type_id`（`stage_id` 保持 `null`）；
            - 随迁回收站后代按上述规则同步迁移 `space_id`、`item_type_id`、`stage_id` / `previous_stage_id`，确保无任何孤立外键。
         2. `demote_to_pool`：将子树全部受影响条目统一退回目标空间无类型 `pool`；
         3. `detach_lifecycle`：将子树全部受影响条目移除推进属性回归纯文档。

---

## 5. 四大统一推进视图与交互规格

### 5.1 布局基线集成（严格对齐收敛桌面布局基线）

- **视觉体系**：严格采用 `DESIGN.md` 定义的飞书精度日光语义令牌（Semantic Tokens），表面层级克制清晰，拒绝高饱和看板色块与重阴影卡片。
- **`42px` 左侧停靠导轨（Left Dock Rail）**：当当前空间 `Space.enabled_modules.lifecycle == true` 时，展示**单一克制的生命周期工作台入口图标**（收敛替代多图标分散占位，保持左导轨低噪音）；当该活跃空间存在 `needs_review = true` 条目时，图标右上角仅显示一枚安静的 `6px` 琥珀色语义圆点（不显示喧闹红底数字气泡）。
- **`40px` 多文档标签栏（Multi-Document Tab Bar）**：点击生命周期入口后，在主工作区打开或聚焦当前空间唯一的 `推进工作台` 标签页（支持与普通 Markdown / HTML 文档标签并行切换，点击任意条目直接在新标签页打开对应文档）。
- **工作台内顶部工具栏（`38px` 单层紧凑顶栏，对齐主工作区文档顶栏高度）**：
  - 左侧：四视图分段切换器 `池（Pool）` | `进行中（Active）` | `看板（Board）` | `归档（Archive）`，各项右侧附带克制灰色计数（`待复盘` 存在超期时在 `进行中` 旁附微弱琥珀点）；
  - 右侧：快速捕获按钮（`+ 新建捕获`，提示 `⌥⇧N`；归档空间只读态下隐藏）、关键词过滤框、`类型与阶段设置` 入口按钮。
- **`248px` 左侧单空间递归文档树**：已纳入推进的文档节点仅在标题右侧展示一枚 `6px` 对应状态语义圆点（悬浮提示 `类型 · 阶段`），未纳入的纯文档零额外图标；处于 `entry_presentation = 'card'` 且位于空间根级无子节点的捕获条目，默认收纳于树底部可折叠的 `推进捕获（卡片态）` 轻量分组中，一旦展开或拖入主树即归位常规层级。

### 5.2 池视图（Pool View）— 零摩擦捕获与分诊

#### 核心交互与快捷键规格

1. **全局快速捕获弹窗（Quick Capture Modal）**
   - **快捷键**：`⌥⇧N`（macOS）/ `Alt+Shift+N`（Windows / Linux）；仅在当前空间 `Space.status == 'active'` 且 `Space.enabled_modules.lifecycle == true` 时随时唤起，焦点自动落入标题输入框。
   - **零摩擦表单设计**：
     - 唯一必填项：标题输入框（`1..200` 字符，支持粘贴自动去首尾换行）。
     - 折叠扩展区（默认收起，不打断输入心流）：简短备忘正文、预选 `ItemType`（默认为“不指定”）、可选 `priority` / `due_date`、指定父文档（默认空间根节点；若指定了非空父文档则 `entry_presentation` 直接设为 `'expanded'`）。
   - **双轨提交快捷键（强制实现）**：
     - **`Enter`（入池）**：创建标准 `L0` `Node(kind='markdown')` + `NodeLifecycle(status='pool', entry_presentation='card')`；创建后在顶部显示轻量非阻塞提示条（含 `打开` 与 `继续输入` 快捷响应），支持连按连续捕获。
     - **`⌘Enter`（macOS）/ `Ctrl+Enter`（Windows / Linux，直达推进）**：跳过池，直接创建标准 `L0` `Node(kind='markdown')` + `NodeLifecycle(status='active', entry_presentation='card', item_type_id=<当前预选或空间默认类型>, stage_id=<该类型 is_initial 阶段>)`；若当前空间尚未配置任何 `ItemType`，禁用直达推进并提示先在设置中创建至少 1 个类型。
2. **池视图内联捕获栏与列表操作**
   - 池视图顶部固定一行内联捕获输入框，完全复用 `Enter`（入池）与 `⌘Enter` / `Ctrl+Enter`（直达推进）语义。
   - 列表默认按 `enrolled_at DESC` 排序，支持按关键字检索、按预选 `ItemType` 筛选以及切换 `最旧优先`（便于定时清理积压池）。
   - **单条分诊动作**：
     - `投入推进`：弹出轻量 `ItemType` + 阶段选择器（默认选中预选类型或空间默认类型及其初始阶段），一键流转至 `active`；
     - `展开为正式文档`：将 `entry_presentation` 切换为 `'expanded'` 并在新标签页打开；
     - `归档`：直接归档（记录 `previous_status = 'pool'`、`stage_id = null`、`previous_stage_id = null`）；
     - `移除推进属性`：删除 `NodeLifecycle`，保留标准 `markdown` 纯文档；
     - `移入回收站`：软删除节点。
   - **批量分诊（对应 `POST /lifecycle/batch-triage`，单批上限 `500` 条）**：支持多选条目执行“批量投入推进（统一指定类型与初始阶段）”、“批量归档”与“批量移除推进属性”。

### 5.3 进行中视图（Active View）— 聚焦推进与复盘清单

1. **四类子筛选标签（Sub-Filters）**
   - **`活跃中（Active）`**（默认）：`status = 'active'`。
   - **`待复盘（Needs Review）`**：`status = 'active' AND next_review_due_at <= now_utc`（活跃空间内存在待复盘条目时显示琥珀色计数徽标）。
   - **`已暂停（Paused）`**：`status = 'paused'`。
   - **`已完成（Done）`**：`status = 'done'`（顶部提供 `批量归档已完成` 快捷按钮）。
2. **置顶（Pin）与多维排序**
   - **置顶机制**：任意条目均可切换 `is_pinned`；置顶条目始终固定在当前子筛选列表顶部，组内按 `pinned_at DESC` 排列（与普通条目之间以 `1px` 细分隔线及 `已置顶` 小标题区分）。
   - **多维排序器（作用于非置顶组，且用户可切换）**：
     - `复盘紧迫度优先`：`next_review_due_at ASC NULLS LAST, last_reviewed_at ASC`（`待复盘` 子筛选强制默认，`活跃中` 默认推荐）；
     - `最近更新`：`Node.updated_at DESC`；
     - `按类型与阶段`：`ItemType.sort_order ASC, LifecycleStage.sort_order ASC, last_reviewed_at ASC`；
     - `按优先级与截止日期`：`priority ASC NULLS LAST, due_date ASC NULLS LAST, last_reviewed_at ASC`；
     - `纳入时间`：`NodeLifecycle.enrolled_at DESC`。
   - **叠加筛选**：支持按 `ItemType` 下拉多选过滤、按 `priority` 过滤与标题关键字实时过滤。
3. **条目行信息密度与快捷操作**
   - 单行紧凑布局（行高 `44px`–`48px`，单行展示关键信息，超长标题截断并悬浮显示全称）：
     - 左侧：置顶图钉按钮、`ItemType` 语义图标+色点、文档标题（点击在新标签页打开，若 `entry_presentation = 'card'` 附微小 `卡片` 标识）；
     - 中部：当前 `LifecycleStage` 胶囊（点击可直接切换同类型阶段或步进至下一阶段）、可选 `priority` / `due_date` 微标、直接子文档数标识（`child_count > 0` 时展示）；
     - 右侧：复盘状态标签（超期时显示琥珀色 `待复盘 · 超期 N 天` 与一键 `✓ 已复盘` 按钮，点击即刷新 `last_reviewed_at` 并在 `待复盘` 子筛选下平滑移出）、相对更新时间、`···` 更多操作（暂停 / 标记完成 / 退回池 / 归档 / 移除推进属性）。

### 5.4 看板视图（Board View）— 按类型分组的阶段可视化推进

1. **按 `ItemType` 分组的泳道结构**
   - 由于不同 `ItemType` 拥有各自独立的 `LifecycleStage` 列定义，看板顶部提供 `ItemType` 快捷切换条：`全部类型（分组泳道）` | `[类型 A]` | `[类型 B]` | `...`。
   - 在 `全部类型` 模式下，页面垂直排布各个 `ItemType` 的可折叠水平泳道（按 `ItemType.sort_order` 排序）；每个泳道内横向按 `LifecycleStage.sort_order` 渲染该类型的全部自定义阶段列，并在最右侧附带一列视觉克制的 **`已完成（Done）`** 终端列。
   - 工具栏提供选项开关：`显示已暂停条目`（默认关闭；开启后，`paused` 条目以其停驻的 `stage_id` 列内低对比度虚线边框卡片形态呈现，附 `已暂停` 标签）。
2. **阶段拖拽与无障碍步进流转**
   - **同类型跨列拖拽**：将卡片拖入同类型的另一 `LifecycleStage` 列，触发 `stage_id` 更新与 `last_reviewed_at` 刷新；拖入右侧 `已完成（Done）` 列则触发 `active -> done`；从 `已完成（Done）` 列拖回任意阶段列则触发 `done -> active` 并清除 `completed_at`。
   - **跨类型泳道拖拽**：在 `全部类型` 模式下，允许将卡片从类型 A 的某列拖入类型 B 的目标阶段列，系统单事务原子更新 `item_type_id` 与 `stage_id`，并按新类型重算 `next_review_due_at`（当 `review_mode = 'inherit'` 时）。
   - **非拖拽无障碍操作（Keyboard & Touch First）**：每张卡片悬浮或聚焦菜单均提供 `← 上一阶段`、`→ 下一阶段`、`标记完成`、`切换类型与阶段` 快捷操作，确保键盘与触控设备无需拖拽即可完成全部流转。
   - **并发乐观更新**：拖拽后前端立即乐观更新列位置，携带 `expected_lifecycle_version` 调用后端；若发生 `HTTP 409 ERR_LIFECYCLE_VERSION_CONFLICT`，前端回滚卡片位置并提示刷新最新状态。
3. **批量归档已完成（Batch Archive Done）与安全撤回契约**
   - 看板顶部工具栏（作用于当前筛选范围内的所有类型）以及每个 `ItemType` 泳道的 `已完成（Done）` 列标题旁，均提供 `批量归档已完成 (N)` 按钮（当 `N = 0` 时置灰禁用）。
   - 单批处理硬上限为 `500` 条（若当前已完成数超过 `500`，按 `completed_at ASC` 分批归档前 `500` 条并提示继续）。
   - 确认后，后端在单个 ACID 事务内执行：
     1. 锁定目标范围内全部 `status = 'done' AND Node.deleted_at IS NULL` 记录；
     2. 单条集合 `UPDATE` 将 `previous_status = 'done'`、`previous_stage_id = stage_id`、`stage_id = null`、`status = 'archived'`、`archived_at = now()`、`is_pinned = false`、`pinned_at = null`、`next_review_due_at = null`、`lifecycle_version = lifecycle_version + 1`；
     3. 持久化 1 条 `LifecycleBatch(batch_type='batch_archive_done', expires_at=now()+24h)`，在 `items_snapshot` 中仅记录各节点的 `node_id` 与更新后的 `post_batch_lifecycle_version`；
     4. 写入 1 条批次汇总 `LifecycleEvent(event_type='batch_archived', batch_id=batch.id)`。
   - **安全撤回规则（`POST /lifecycle/batches/{batch_id}/undo`）**：
     - 仅在 `24h` 有效期内、且 `Space.status == 'active'` 且 `Space.enabled_modules.lifecycle == true` 时允许撤回；
     - 撤回时**严禁回放过期快照中的旧 `stage_id`**，而是逐项校验当前数据库行是否满足：`Node.deleted_at IS NULL AND status == 'archived' AND previous_status == 'done' AND lifecycle_version == post_batch_lifecycle_version`；
     - 校验通过的条目通过标准 `archived -> done` 恢复逻辑使用当前实时有效的 `previous_stage_id` 还原并递增 `lifecycle_version`；
     - 若期间某条目经历了阶段删除迁移（`lifecycle_version` 已递增）、人工恢复、移除推进属性或移入回收站，则安全跳过并在响应 `skipped_items` 中返回 `{ node_id, reason }`，绝不触发外键冲突或静默覆盖后续操作。

### 5.5 归档视图（Archive View）— 沉淀检索与安全恢复

1. **检索与多维筛选**
   - 展示当前空间下全部 `status = 'archived'` 且未软删除的节点，默认按 `archived_at DESC` 排序。
   - 支持标题与正文关键词搜索、按 `ItemType` 筛选、按归档前来源状态筛选（`全部` / `已完成归档` / `中途归档` / `池中归档`）以及归档时间段筛选（`近 7 天` / `近 30 天` / `近 90 天` / `全部`）。
2. **三类语义严格区分的动作**
   - **`恢复至原阶段`（主恢复动作）**：根据实时有效的 `previous_status` 与 `previous_stage_id` 精确还原节点至归档前所处的状态与阶段，清除 `archived_at`，并刷新 `last_reviewed_at = now()`（避免刚恢复的条目立刻触发陈旧超期告警）；若 `previous_status = 'done'`，同时在下拉菜单中提供 `恢复并重新激活` 选项直接回到 `active`。
   - **`移除推进属性`（安全沉淀动作）**：删除 `NodeLifecycle` 记录，使该节点作为纯粹的知识文档继续留存在空间文档树与全文检索中；界面明确文案说明“仅移除推进属性，文档内容与子文档完整保留”。
   - **`移入回收站` / `永久删除`（高危分离动作）**：置于溢出菜单底部并以危险语义色分隔，点击须经过显式二次确认弹窗；若该节点包含子文档，弹窗必须准确告知受影响的子文档数量（遵循 `PRD-01` §3.6 的回收站与级联删除规则），防止用户将“清理归档”误操作为“删除知识文档”。

---

## 6. 自定义类型与阶段治理（Custom Types & Stages Governance）

### 6.1 空间默认初始化模板

当空间首次启用 `Space.enabled_modules.lifecycle = true` 且尚未存在任何 `ItemType` 时，系统自动预置 3 套领域中立、可直接编辑或删除的默认模板（`lifecycle_config_version` 初始化为 `1`）：

| 默认类型名称 | `slug` | 语义色 (`color_token`) | 图标 (`icon`) | 默认复盘周期 | 默认阶段序列（首项 `is_initial = true`） |
| :--- | :--- | :--- | :--- | :---: | :--- |
| **研究与写作**（默认类型） | `research-writing` | `accent-blue` | `book-open` | `7` 天 | `选题` → `调研` → `起草` → `审校` |
| **项目与构建** | `project-build` | `accent-teal` | `layers` | `5` 天 | `构思` → `设计` → `实施` → `验证` |
| **事务与跟进** | `task-followup` | `accent-amber` | `check-circle-2` | `3` 天 | `待处理` → `推进中` → `等待反馈` |

### 6.2 颜色、图标与复盘周期治理规范

1. **语义色板约束**：类型与阶段颜色仅允许从 `DESIGN.md` 定义的 8 组受控语义令牌（`accent-blue`、`accent-teal`、`accent-green`、`accent-amber`、`accent-orange`、`accent-rose`、`accent-purple`、`accent-slate`）中选取，严禁自由输入任意十六进制色值，以确保在浅色与后续深色主题下均满足网页内容无障碍指南 AA 级（WCAG AA）文本对比度标准。
2. **类型与阶段增改规则**：
   - 所有配置结构增删改**严格限定于人类已认证 Web 会话**（禁止任何 MCP 令牌操作空间生命周期结构），且须满足 `Space.status == 'active'` 与 `Space.enabled_modules.lifecycle == true`。
   - 支持对 `ItemType` 与 `LifecycleStage` 进行重命名、修改颜色/图标、拖拽重排 `sort_order`、修改 `default_review_days`（`1..365` 或关闭）以及切换 `is_default` / `is_initial`。
   - 任何配置结构变更均自增 `Space.lifecycle_config_version`（作为配置级乐观锁），防止多标签页并发管理造成配置漂移。
   - **无阶段类型禁止**：新建 `ItemType` 时必须同时定义至少 1 个阶段（并指定其 `is_initial = true`）；删除某类型下的最后一个阶段将被严格阻断（`HTTP 422 ERR_LAST_STAGE_CANNOT_DELETE`）。

### 6.3 强制原子迁移机制（零孤立状态与无锁放大保障）

**核心不变量**：系统严禁出现任何引用了已删除 `ItemType` 或 `LifecycleStage` 的“孤立状态（Orphan State）”记录，覆盖范围包括 **`pool`、`active`、`paused`、`done`、`archived`（含 `previous_stage_id`）全状态及回收站内的软删除节点**。

#### 场景 A：删除 `LifecycleStage`

1. **前置检查（Preflight Inspection）**：
   - 前端点击删除阶段时，调用 `GET /api/v1/spaces/{space_id}/lifecycle/stages/{stage_id}/usage`，返回该阶段在各互斥分桶下的精确引用分布：
     - `{ active, paused, done, archived_previous, trashed, total }` 及当前 `config_version`；
     - **互斥统计口径（零重复计数）**：`active`、`paused`、`done`（匹配 `stage_id`）与 `archived_previous`（匹配 `previous_stage_id`，因 `archived` 态 `stage_id` 恒为 `null`）仅统计 `Node.deleted_at IS NULL` 的未删除节点；`trashed` 统计 `Node.deleted_at IS NOT NULL` 且 `stage_id = id OR previous_stage_id = id` 的回收站节点；`total` 为上述 5 项之和。
   - 若该阶段为所属 `ItemType` 的唯一剩余阶段，前端直接禁用删除并提示“每个类型至少保留一个阶段，如需移除请删除整个类型”。
2. **零引用快速删除**：
   - 若 `total == 0`，经简单确认后通过 `POST /api/v1/spaces/{space_id}/lifecycle/stages/{stage_id}/delete` 执行删除；若被删阶段原本为 `is_initial = true`，事务内自动将同类型下 `sort_order` 最小的新首阶段设为 `is_initial = true`。
3. **非零引用强制原子迁移弹窗（Mandatory Atomic Migration Dialog）**：
   - 若 `total > 0`，界面**强制**弹出原子迁移确认框，列出各状态受影响条目数（例如：`进行中 4 · 已暂停 1 · 已完成 2 · 已归档 6 · 回收站 1`），用户**必须**从同 `ItemType` 的其他阶段中选定一个 `target_stage_id`，确认按钮才变为可用。
   - 确认后，后端通过 `POST /api/v1/spaces/{space_id}/lifecycle/stages/{stage_id}/delete` 在**单个 PostgreSQL ACID 事务**内执行：
     1. 校验 `Space.status == 'active'`、`Space.enabled_modules.lifecycle == true` 与 `expected_config_version`，并对所属 `ItemType` 持行级锁；
     2. 执行**单条集合 `UPDATE`**，将所有 `stage_id = old_stage_id` 的行更新为 `stage_id = target_stage_id`、将所有 `previous_stage_id = old_stage_id` 的行更新为 `previous_stage_id = target_stage_id`（覆盖活跃与回收站行），**并同步递增受影响行的 `lifecycle_version = lifecycle_version + 1`**（使未过期批量撤销批次感知到结构迁移，避免竞态）；
     3. 若 `old_stage` 为 `is_initial = true`，将 `target_stage_id`（或最小排序剩余阶段）更新为 `is_initial = true`；
     4. 写入 **1 条空间级 `LifecycleEvent(node_id=null, event_type='config_migrated')`**（记录 `old_stage_id`、`target_stage_id`、`migrated_count` 与摘要），彻底避免持锁期间逐行写入数千条审计记录引发长事务与 WAL 写放大；
     5. 物理删除 `old_stage` 并自增 `Space.lifecycle_config_version`。
   - **并发兜底**：如果在用户打开零引用确认框至点击提交的间隙，有其他会话将某条目移入了该阶段，后端事务复检发现引用数 `> 0`，立即中止删除并返回 `HTTP 409 ERR_MIGRATION_REQUIRED` 附最新互斥统计分布，前端自动切换为迁移弹窗。

#### 场景 B：删除 `ItemType`

1. **前置检查**：调用 `GET /api/v1/spaces/{space_id}/lifecycle/types/{type_id}/usage`，返回该类型及其全部阶段在各互斥状态桶下的总引用分布：`{ pool, active, paused, done, archived_previous, archived_pool, trashed, total }` 与 `config_version`。
2. **零引用直接删除**：`total == 0` 时，确认后单事务通过 `POST /api/v1/spaces/{space_id}/lifecycle/types/{type_id}/delete` 删除该 `ItemType` 及其下全部未被引用的 `LifecycleStage`；若该类型原本为 `is_default = true` 且空间存在其他类型，自动将 `sort_order` 最小的剩余类型设为 `is_default = true`。
3. **非零引用强制原子迁移弹窗**：
   - 展示受影响条目分布，并要求用户选择以下明确迁移策略之一：
     - **策略 1：`migrate_to_type`（迁移至其他类型，空间存在其他类型时默认推荐）**：选定 `target_item_type_id`，并提供两种映射粒度：
       - **统一映射**：全部受影响条目统一迁入目标类型的指定 `fallback_stage_id`；
       - **逐阶段映射（Stage Mapping Table）**：为原类型的每一个有引用的阶段分别指定目标类型的对应阶段（如 `调研 → 构思`、`起草 → 实施`）。
       - 单条集合 `UPDATE` 同步迁移 `item_type_id`、`stage_id`、`previous_stage_id`（覆盖活跃与回收站行），递增受影响行 `lifecycle_version`，并对 `review_mode = 'inherit'` 且 `status = 'active'` 条目重算 `next_review_due_at`。
     - **策略 2：`demote_to_pool`（统一退回池）**：将所有受影响条目（含原 `active`/`paused`/`done`、`archived` 与回收站行）通过单条集合 `UPDATE` 重置为 `status = 'pool'`、`item_type_id = null`、`stage_id = null`、`previous_status = null`、`previous_stage_id = null`、`archived_at = null`、`completed_at = null`、`is_pinned = false`、`pinned_at = null`、`next_review_due_at = null`、`lifecycle_version = lifecycle_version + 1`（适合空间删除最后一个类型时保留条目清单）。
     - **策略 3：`detach_lifecycle`（批量移除推进属性）**：单条集合 `DELETE` 移除所有受影响条目的 `NodeLifecycle` 记录，使对应节点全部回归标准纯文档（正文、子文档树与链接零损失）。
   - 上述任一策略均在**单个 ACID 事务**内完成集合迁移、写入 1 条空间级 `config_migrated` 审计事件、`is_default` 重算与原 `ItemType` / `LifecycleStage` 删除，确保数据库永远不存在悬空外键。

---

## 7. 文档内收敛界面集成（零双顶栏叠加）

为严格贯彻 `PRD-00` §5.2 与 `PRD-02` §4.3 确立的收敛桌面布局基线（“**`38px` 紧凑文档顶栏不叠双层工具栏**”），生命周期模块在打开普通文档或 HTML 产物时**绝不**在 `38px` 顶栏下方额外叠加第二条常驻水平属性栏（垂直额外开销恒为 **`0px`**），而是采用“**`38px` 顶栏单胶囊 + 轻量操作浮层 + `288px` 右侧按需检视面板**”的三层渐进披露模型。

### 7.1 纯文档与已纳入文档的界面差异对照

| 界面区域 | 纯文档（`lifecycle = false`） | 纯文档（`lifecycle = true`） | 已纳入推进文档（`lifecycle = true`） |
| :--- | :--- | :--- | :--- |
| **`38px` 紧凑文档顶栏**（`Edit \| Split \| Source`） | 仅保留面包屑、编辑模式、分享与文档操作 | 不在顶栏常驻按钮；仅在 `···` 溢出菜单提供低存在感 `+ 纳入推进` 入口 | 保持原始 `38px` 单行高度不变（**零二层工具栏叠加**）；在左区面包屑尾端嵌入 **1 枚紧凑内联状态胶囊** |
| **主画布上方额外垂直高度** | **`0px`** | **`0px`** | **`0px`** |
| **`248px` 左侧文档树** | 纯标题与层级折叠图标 | 纯标题与层级折叠图标 | 标题右侧附加 `6px` 语义状态圆点（悬浮展示 `类型 · 阶段`） |
| **`42px` 右侧停靠导轨 & `288px` 按需面板** | 大纲 / 反链 / 评论 / 历史 | 额外提供可按需打开的 `生命周期` 面板页签（仅展示极简 `+ 纳入推进` 引导） | `生命周期` 面板页签承载完整属性表单（类型、阶段、优先级、截止日期、复盘周期、子文档定位、移除推进属性）与推进事件时间线（默认收起，按需展开） |
| **`26px` 底部状态栏** | 空间策略 / 修订号 / 同步 / 字数 | 保持不变 | 保持原有文档统计，不重复堆砌生命周期按钮 |

### 7.2 `38px` 顶栏内联胶囊与渐进交互规格

```text
38px 紧凑文档顶栏（单行不折行，不叠第二层）：
┌───────────────────────────────────────────────────────────────────────────────────────────────┐
│ 面包屑 / 标题  [● 研究与写作 · 起草 ▾] [● 待复盘] │ [Edit | Split | Source] │ r14 · 已保存 [分享] [···] │
└───────────────────────────────────────────────────────────────────────────────────────────────┘
```

1. **内联状态胶囊（嵌入 `38px` 顶栏左区尾端，高度 `24px`）**：
   - 正常态：展示 `ItemType` 语义色点 + `类型 · 阶段`（若处于 `pool` 则展示 `池中 · 未分类` 或 `池中 · {TypeName}`；若处于 `paused` / `done` / `archived` 则展示对应柔和语义状态文本）。
   - 待复盘提示：当 `needs_review = true` 时，胶囊右侧紧邻渲染一枚紧凑琥珀微标 `[● 待复盘 · 超期 N 天]`（悬浮直接浮现一键 `✓ 已复盘` 按钮，单击即可完成复盘确认，无需打开面板）。
   - **窄屏 / `Split` 分屏退化规则**：当主工作区宽度 `< 760px` 或处于 `Split` 双栏模式时，胶囊自动精简为 `[● {StageName} ▾]`（待复盘仅保留 `6px` 琥珀圆点），**绝不折行、绝不挤压 `Edit | Split | Source` 分段控件**。
2. **胶囊轻量操作浮层（Quick Action Popover，点击胶囊即刻呼出）**：
   - 满足 90% 的高频单步操作，无需离开写作焦点：
     - `← 上一阶段` / `→ 下一阶段` 快捷步进按钮与同类型阶段直选列表；
     - 主状态快速切换（`池` / `推进中` / `暂停` / `完成` / `归档`；归档态提供一键 `恢复至原阶段`）；
     - 复盘状态摘要（`待复盘 · 超期 N 天` 或 `复盘正常 · 剩余 M 天`）与 `✓ 立即标记已复盘` 按钮；
     - 置顶开关（`is_pinned`）、直接子文档计数跳转（`子文档 N`、`child_count > 0` 时展示）、卡片展开按钮（`entry_presentation = 'card'` 时展示 `展开为正式文档`）；
     - 底部快捷入口：`在右侧面板管理详细属性 →`、`在推进工作台查看`、`移除推进属性`。
3. **`288px` 右侧按需检视面板（`生命周期` 页签）**：
   - 承载低频结构化配置：切换 `ItemType`、编辑 `priority`（`p0`–`p3` / 无）、`due_date`、复盘周期模式（`inherit` / `custom (1..365)` / `disabled`）、浏览完整 `LifecycleEvent` 推进时间线、以及底部危险分区 `移除推进属性（回归纯文档）`。

---

## 8. API 与 MCP 契约、跨模块协同与边界矩阵

### 8.1 核心 HTTP API 契约摘要

所有接口路径均挂载在空间作用域 `/api/v1/spaces/{space_id}/...` 下，统一执行鉴权、`Space.status == 'active'`（写接口）、`Space.enabled_modules.lifecycle == true`（读与写接口统一校验，关闭时返回 `403 ERR_SPACE_MODULE_DISABLED`）以及乐观锁校验（`expected_lifecycle_version` / `expected_config_version`）。所有写与批量接口均支持请求头 `Idempotency-Key`（24 小时窗口幂等）。

| 能力 | 方法与路径 | 关键请求头 / 请求体 / 参数 | 典型响应与错误码 |
| :--- | :--- | :--- | :--- |
| **快速捕获（入池或直达推进）** | `POST /lifecycle/capture` | Header `Idempotency-Key?`; Body `{ "title": "...", "body?": "...", "target": "pool" \| "active", "item_type_id?": "...", "stage_id?": "...", "priority?": "p1", "due_date?": "2027-01-15", "parent_id?": "..." }` | `201` 返回 `{ node, lifecycle }`（`node.kind = "markdown"`）；`403 ERR_SPACE_MODULE_DISABLED` / `ERR_SPACE_ARCHIVED_READONLY`；`422 ERR_NO_ITEM_TYPE_CONFIGURED` |
| **显式纳入已有节点** | `POST /nodes/{node_id}/lifecycle` | Header `Idempotency-Key?`; Body `{ "status": "pool" \| "active", "item_type_id?": "...", "stage_id?": "...", "priority?": "...", "due_date?": "...", "review_mode?": "inherit" }` | `201` 返回 `NodeLifecycle`；`409 ERR_ALREADY_ENROLLED` |
| **无损移除推进属性** | `DELETE /nodes/{node_id}/lifecycle` | Header `If-Match: "<expected_lifecycle_version>"` | `200` `{ "detached": true, "node_id": "..." }`；`404 ERR_NOT_ENROLLED`；`409 ERR_LIFECYCLE_VERSION_CONFLICT` |
| **状态/阶段/属性更新** | `PATCH /nodes/{node_id}/lifecycle` | Header `Idempotency-Key?`; Body `{ "expected_lifecycle_version": 3, "status?": "...", "item_type_id?": "...", "stage_id?": "...", "entry_presentation?": "expanded", "priority?": "...", "due_date?": "...", "is_pinned?": true, "review_mode?": "...", "review_days_override?": 10 }` | `200` 返回更新后的 `NodeLifecycle`；`422 ERR_INVALID_LIFECYCLE_TRANSITION`；`409 ERR_LIFECYCLE_VERSION_CONFLICT` |
| **显式复盘确认** | `POST /nodes/{node_id}/lifecycle/review` | Header `Idempotency-Key?`; Body `{ "expected_lifecycle_version": 3, "note?": "..." }` | `200` 返回刷新后的 `last_reviewed_at`、`next_review_due_at` 与递增的 `lifecycle_version` |
| **从归档恢复** | `POST /nodes/{node_id}/lifecycle/restore` | Header `Idempotency-Key?`; Body `{ "expected_lifecycle_version": 4, "mode": "previous" \| "reactivate", "item_type_id?": "...", "stage_id?": "..." }` | `200` 返回恢复后的 `NodeLifecycle` |
| **池批量分诊（仅人类 Web 会话）** | `POST /lifecycle/batch-triage` | Header `Idempotency-Key?`; Body `{ "action": "activate" \| "archive" \| "detach", "node_ids": ["..."], "item_type_id?": "...", "stage_id?": "..." }`（`node_ids.length <= 500`） | `200` `{ "batch_id": "01J...", "affected_count": 12, "skipped_items": [] }`；`422 ERR_BATCH_LIMIT_EXCEEDED` |
| **批量归档已完成（仅人类 Web 会话）** | `POST /lifecycle/batch-archive-done` | Header `Idempotency-Key?`; Body `{ "item_type_id?": "...", "node_ids?": ["..."] }`（单批上限 `500`） | `200` `{ "batch_id": "01J...", "archived_count": 5, "expires_at": "...", "has_more": false }` |
| **撤销批量归档（仅人类 Web 会话）** | `POST /lifecycle/batches/{batch_id}/undo` | Header `Idempotency-Key?`; Body `{}` | `200` `{ "restored_count": 4, "skipped_items": [{ "node_id": "...", "reason": "version_changed_or_migrated" }] }`；`410 ERR_BATCH_UNDO_EXPIRED` |
| **四大视图统一查询** | `GET /lifecycle/items` | `?view=pool\|active\|board\|archive&sub_filter=active\|needs_review\|paused\|done&item_type_id=...&priority=...&sort=...&q=...&include_paused=false&limit=50&cursor=...` | `200` 返回分页/分组条目列表（附带 `kind`、`title`、`child_count`、`needs_review`、`overdue_days`）与视图计数摘要 |
| **类型/阶段配置查询** | `GET /lifecycle/config` | - | `200` 返回 `{ config_version, item_types: [{ ..., stages: [...] }] }` |
| **类型/阶段引用预检** | `GET /lifecycle/types/{id}/usage` / `GET /lifecycle/stages/{id}/usage` | - | `200` `{ "config_version": 7, "usage": { "active": 4, "paused": 1, "done": 2, "archived_previous": 6, "trashed": 1, "total": 14 } }` |
| **原子删除阶段（仅人类 Web 会话）** | `POST /lifecycle/stages/{stage_id}/delete` | Header `Idempotency-Key?`; Body `{ "expected_config_version": 7, "target_stage_id?": "01J..." }` | `200` `{ "deleted_stage_id": "...", "migrated_count": 14, "config_version": 8 }`；`409 ERR_MIGRATION_REQUIRED`；`422 ERR_LAST_STAGE_CANNOT_DELETE` |
| **原子删除类型（仅人类 Web 会话）** | `POST /lifecycle/types/{type_id}/delete` | Header `Idempotency-Key?`; Body `{ "expected_config_version": 8, "strategy": "migrate_to_type" \| "demote_to_pool" \| "detach_lifecycle", "target_item_type_id?": "...", "fallback_stage_id?": "...", "stage_mapping?": { "old_s1": "new_s1" } }` | `200` `{ "deleted_type_id": "...", "migrated_count": 14, "config_version": 9 }`；`409 ERR_MIGRATION_REQUIRED` |

> **HTTP 动词兼容性说明**：含迁移映射载荷的阶段/类型删除接口统一采用 `POST .../delete` 而非 `DELETE` 携带请求体，彻底规避反向代理或 HTTP 客户端库丢弃 `DELETE` Body 的兼容性隐患；单节点无载荷解除挂载则使用 `DELETE /nodes/{node_id}/lifecycle` 配合标准 `If-Match` 请求头。

#### 示例响应载荷（`NodeLifecycle` 标准视图对象）

```json
{
  "node_id": "01JGQ8M9W2K7X5R3V9T2P4N6B8",
  "space_id": "01JGQ1A0B2C3D4E5F6G7H8J9K0",
  "kind": "markdown",
  "title": "分布式存储一致性方案调研",
  "child_count": 4,
  "status": "active",
  "entry_presentation": "expanded",
  "item_type": {
    "id": "01JGQ2T1A1B2C3D4E5F6G7H8J1",
    "slug": "research-writing",
    "name": "研究与写作",
    "color_token": "accent-blue",
    "icon": "book-open"
  },
  "stage": {
    "id": "01JGQ2S3A1B2C3D4E5F6G7H8J3",
    "slug": "drafting",
    "name": "起草",
    "color_token": "accent-blue",
    "sort_order": 3
  },
  "priority": "p1",
  "due_date": "2027-01-15",
  "is_pinned": true,
  "pinned_at": "2026-12-20T09:15:00Z",
  "review_mode": "inherit",
  "effective_review_days": 7,
  "last_reviewed_at": "2026-12-16T08:00:00Z",
  "next_review_due_at": "2026-12-23T08:00:00Z",
  "needs_review": true,
  "overdue_days": 2,
  "entered_stage_at": "2026-12-16T08:00:00Z",
  "completed_at": null,
  "archived_at": null,
  "lifecycle_version": 5,
  "enrolled_at": "2026-12-10T08:00:00Z",
  "updated_at": "2026-12-20T09:15:00Z"
}
```

### 8.2 MCP 工具与空间权限隔离契约（严格对齐 `04-ai-native-and-mcp.md`）

生命周期模块通过原生 Streamable HTTP MCP Server 暴露最小权限工具集，**严格遵循 `PRD-04` §1.2.2 空间级能力矩阵与控制面隔离红线**：

| MCP 工具名 | 所需空间能力（Capabilities） | 职责与核心参数 | 门控与安全约束 |
| :--- | :--- | :--- | :--- |
| **`get_lifecycle_config`** | `read` | 读取指定空间的 `config_version`、`ItemType[]` 及其下属 `LifecycleStage[]` 定义 | 校验 `Space.enabled_modules.lifecycle == true`（否则返回 `ERR_SPACE_MODULE_DISABLED`） |
| **`list_lifecycle_items`** | `read` | 按 `view`（`pool\|active\|board\|archive`）、`sub_filter`、`item_type_slug`、`stage_slug`、`priority` 游标分页查询生命周期条目，返回含 `needs_review`、`child_count`、`lifecycle_version` 与稳定 `deep_link` | 校验 `Space.enabled_modules.lifecycle == true`；仅返回令牌获授 `read` 的空间条目，绝不返回纯文档 |
| **`capture_idea`** | 新建节点并纳入：`write` + `lifecycle`；仅纳入已有节点：`read` + `lifecycle` | 支持新建标准 `markdown` 节点入池/直达推进，或将 `existing_node_id` 纳入生命周期；支持 `item_type_slug`、`stage_slug`、`priority`、`due_date`、`summary`、`idempotency_key` | 校验 `Space.status == 'active'` 与 `Space.enabled_modules.lifecycle == true`；**仅具 `write` 而无 `lifecycle` 的令牌一律拒绝并返回 `403 ERR_FORBIDDEN_SCOPE`** |
| **`update_lifecycle`** | `read` + `lifecycle` | 统一承载单节点生命周期变更：流转 `status`、`item_type_slug`、`stage_slug`、更新 `priority`/`due_date`/`is_pinned`/`review_mode`/`entry_presentation`、执行显式复盘打卡（`mark_reviewed: true`）、从归档恢复（`restore_mode: "previous" \| "reactivate"`）或解除挂载（`detach: true`）；强制要求 `expected_lifecycle_version`（除幂等重试外）与 `summary`、`idempotency_key` | 校验 `Space.status == 'active'` 与 `Space.enabled_modules.lifecycle == true`；**仅具 `write` 而无 `lifecycle` 的令牌一律拒绝并返回 `403 ERR_FORBIDDEN_SCOPE`** |

> **不可逾越的控制面安全红线（杜绝提示注入破坏空间结构）**：
> 1. **不存在 `space:admin` MCP 令牌能力**：创建、编辑、重排或删除/迁移 `ItemType` 与 `LifecycleStage`、开关 `Space.enabled_modules.lifecycle`，以及批量治理操作（`batch-archive-done`、`batch-triage`、`batches/{id}/undo`）**严格限定于人类已认证 Web 会话**，MCP 协议层不暴露任何对应工具，且 HTTP 控制面接口显式拒绝任何 Bearer MCP Token（返回 `HTTP 403 ERR_FORBIDDEN_SCOPE`）。
> 2. **完整审计与 Agent Inbox 协同**：所有 MCP 生命周期变更同步写入 `McpAuditLog` 与 `LifecycleEvent(actor_type='agent', actor_id=token.id)`，并通过 `AgentActivity` 附带稳定深链接呈现在工作区 Agent Inbox 中供人类复核。

### 8.3 跨模块协同边界与便携工作区包规范化契约

| 关联模块 | 协同规则与强约束 |
| :--- | :--- |
| **`01-workspace-and-node-core.md`** | 复用不可变 `ULID`、不可变 `Node.kind`（`markdown \| html_artifact`）与递归 `parent_id`；归档空间（`Space.status = 'archived'`）全面冻结写操作与待复盘提醒；节点移入回收站时自动隐身于四大视图且保留 `NodeLifecycle`；跨空间移动无论根是否纳入均执行整子树生命周期预检与单事务迁移（同步收敛 `PRD-01` §3.5.2）。 |
| **`02-dual-mode-editor-and-artifacts.md`** | 严格遵守 `38px` 单层文档顶栏不叠加第二层工具栏的布局约束；编辑器自动保存仅在 `content_hash` 变化且满足节流条件时静默刷新 `last_reviewed_at` 而不递增 `lifecycle_version`；支持 `html_artifact` 直接纳入生命周期而不改动其渲染沙箱与 CSP 隔离。 |
| **`04-ai-native-and-mcp.md`** | 统一使用 `lifecycle_version` / `expected_lifecycle_version` 与 `read` / `write` / `lifecycle` 能力矩阵；统一采用 `get_lifecycle_config`、`list_lifecycle_items`、`capture_idea`、`update_lifecycle` 四工具集并严禁任何控制面 MCP 操作。 |
| **`05-sharing-and-external-publishing.md`** | **严格外发隔离**：只读公开分享网关（Read-Only Share Gateway）渲染被分享文档时，**绝对不暴露**其 `NodeLifecycle` 状态、阶段名称、复盘超期信息或推进日志；生命周期状态变更（包括进入 `done` 或 `archived`）**不得**隐式绕过空间 `egress_policy`（`allow_public_share`、`allowed_publish_targets`）触发任何自动对外分享或外部网络回调（Webhook）发布。 |
| **`06-storage-sync-and-portability.md`** | **零锁定与无损往返契约**：可读镜像（Readable Mirror）导出中，纯文档严禁输出 `lifecycle` Frontmatter 键；已纳入文档可选在 Frontmatter 中统一使用 **`lifecycle:`** 键名输出可读摘要；便携工作区包（Portable Workspace Bundle）将空间级类型/阶段层级与完整 `NodeLifecycle` 状态序列化于 `workspace.manifest.json`（规范见下），导入前须经 Dry-Run 预检校验引用完整性，杜绝导入产生孤立状态。 |

#### 便携工作区包 `workspace.manifest.json` 规范化片段（对齐 `PRD-06` 无损往返）

```json
{
  "lifecycle_schema": {
    "spaces": [
      {
        "space_slug": "engineering-notes",
        "enabled_modules": { "lifecycle": true },
        "item_types": [
          {
            "slug": "research-writing",
            "name": "研究与写作",
            "color_token": "accent-blue",
            "icon": "book-open",
            "default_review_days": 7,
            "sort_order": 10,
            "is_default": true,
            "stages": [
              { "slug": "topic", "name": "选题", "color_token": "accent-blue", "sort_order": 10, "is_initial": true },
              { "slug": "research", "name": "调研", "color_token": "accent-blue", "sort_order": 20, "is_initial": false },
              { "slug": "drafting", "name": "起草", "color_token": "accent-blue", "sort_order": 30, "is_initial": false },
              { "slug": "review", "name": "审校", "color_token": "accent-blue", "sort_order": 40, "is_initial": false }
            ]
          }
        ]
      }
    ]
  },
  "lifecycles": [
    {
      "node_ulid": "01JGQ8M9W2K7X5R3V9T2P4N6B8",
      "space_slug": "engineering-notes",
      "status": "active",
      "entry_presentation": "expanded",
      "item_type_slug": "research-writing",
      "stage_slug": "drafting",
      "previous_status": null,
      "previous_stage_slug": null,
      "priority": "p1",
      "due_date": "2027-01-15",
      "is_pinned": true,
      "pinned_at": "2026-12-20T09:15:00Z",
      "review_mode": "inherit",
      "review_days_override": null,
      "last_reviewed_at": "2026-12-16T08:00:00Z",
      "entered_stage_at": "2026-12-16T08:00:00Z",
      "completed_at": null,
      "archived_at": null,
      "enrolled_at": "2026-12-10T08:00:00Z"
    }
  ]
}
```

### 8.4 边界场景与异常处理矩阵

| 编号 | 边界场景 | 预期系统行为 |
| :--- | :--- | :--- |
| **EC-01** | 空间已有 20 条推进条目后，管理员关闭 `Space.enabled_modules.lifecycle` | UI 隐藏全部生命周期入口、顶栏胶囊与右侧面板；API 与 MCP 的全部生命周期**读与写**请求统一返回 `403 ERR_SPACE_MODULE_DISABLED`；数据库保留全部 `NodeLifecycle` 与配置；重新开启后原样恢复并按当前时间重算 `needs_review`。 |
| **EC-02** | 用户在 A 标签页打开阶段删除确认框（显示引用数 0），同时 B 标签页将一条条目拖入该阶段 | A 提交 `POST .../stages/{id}/delete` 时，后端在事务内检测到引用数 `> 0` 或 `config_version` 不匹配，返回 `409 ERR_MIGRATION_REQUIRED` 及最新互斥引用分布，A 自动弹出强制迁移选择框。 |
| **EC-03** | 某条目在“调研”阶段被归档（`stage_id = null`、`previous_stage_id = 调研`），随后“调研”阶段被删除并迁移至“构思”，之后用户从归档恢复该条目 | 阶段删除事务已同步将归档记录的 `previous_stage_id` 更新为“构思”并递增 `lifecycle_version`；恢复时准确落入“构思”阶段，零报错、零孤立。 |
| **EC-04** | 用户在 `Board` 拖拽卡片时，另一会话（或 MCP Agent）刚更新了该卡片状态 | 请求携带的 `expected_lifecycle_version` 校验失败，返回 `409 ERR_LIFECYCLE_VERSION_CONFLICT`；前端平滑回滚卡片至原列并提示刷新最新视图数据。 |
| **EC-05** | 用户把空间内仅剩的最后 1 个 `ItemType` 删除，且尚有 5 条活跃条目 | 迁移弹窗隐藏“迁移至其他类型”选项，仅提供 `退回池（demote_to_pool）` 与 `批量移除推进属性（detach_lifecycle）` 两项；确认后单事务完成，空间 `ItemType` 归零，此时 `⌘Enter` 直达推进自动禁用并引导新建类型。 |
| **EC-06** | 用户对已纳入推进（含 `entry_presentation = 'card'` 的快速捕获项）的节点执行 `移除推进属性`，该节点下有 6 篇子文档和 2 条公开分享链接 | 仅删除该节点的 `NodeLifecycle` 记录；节点保持标准 `Node.kind = 'markdown'`（零幽灵节点），正文、6 篇子文档树、双向链接、修订历史与 2 条公开分享链接 100% 不受影响。 |
| **EC-07** | 已纳入推进的 `active` 节点被移入回收站 10 天后恢复 | 移入回收站期间不计入 `Active` 与 `待复盘` 计数（但仍参与所属阶段/类型删除迁移及跨空间子树迁移）；从回收站恢复后，节点重新出现在对应视图，且系统按恢复时刻重新评估 `needs_review`。 |
| **EC-08** | 用户将 `ItemType.default_review_days` 从 `7` 天修改为 `3` 天或关闭（`null`） | 事务内通过单条集合 `UPDATE` 立即重算该类型下全部 `status = 'active' AND review_mode = 'inherit'` 条目的 `next_review_due_at`；设置了 `review_mode = 'custom'` 或 `'disabled'` 的个体节点不受影响。 |
| **EC-09** | `needs_review` 跨时区与跨日边界 | 所有存储与比较统一基于 UTC 时间戳（`now_utc >= next_review_due_at`），避免客户端本地时区变更导致列表抖动；界面展示相对日期与本地化时间字符串。 |
| **EC-10** | 池中预选了 `item_type_id`（`stage_id = null`）的条目直接执行 `pool -> archived` | 合法流转：`status = 'archived'`、`previous_status = 'pool'`、`stage_id = null`、`previous_stage_id = null`、`item_type_id` 保留预选值（完全满足 `INV-LC-03`），支持日后无损恢复回 `pool` 或直接重激活至 `active`。 |
| **EC-11** | 纯文档父节点 `A`（无 `NodeLifecycle`）下挂已纳入子文档 `B` 与回收站已纳入子文档 `C`，用户将 `A` 跨空间移动至 `S2` | 预检递归扫描整棵子树发现 `B`、`C` 挂载了 `S1` 生命周期，未传 `lifecycle_migration` 时返回 `409 ERR_CROSS_SPACE_LIFECYCLE_MIGRATION_REQUIRED`；确认策略后在双空间顾问锁与单事务内一并迁移 `A`/`B`/`C`，零外键错误、零跨空间脏引用。 |
| **EC-12** | 批量归档已完成（`B1`）后，其中 2 条记录所属阶段被删除并迁移，随后用户在 24 小时内点击 `撤销本次归档` | 阶段删除已将那 2 条记录的 `lifecycle_version` 递增；`undo` 校验版本不匹配后安全跳过这 2 条并在 `skipped_items` 说明 `version_changed_or_migrated`，其余未受影响条目按实时 `previous_stage_id` 无损恢复回 `done`，零外键异常。 |
| **EC-13** | 空间被归档（`Space.status = 'archived'`）后，原空间内存在超期 10 天的 `active` 推进条目 | 空间进入只读冻结态：所有待复盘徽标与 `needs_review` 自动置为 `false`（不产生僵尸告警），任意生命周期写 API / MCP 调用一律返回 `403 ERR_SPACE_ARCHIVED_READONLY`。 |

---

## 9. 可验证验收标准（Acceptance Criteria）

### AC-1：纯文档零侵入与显式纳入 / 无损移除

- **AC-1.1（纯文档洁净性）**：
  - **Given** 空间已启用 `Space.enabled_modules.lifecycle = true`，用户新建一篇标准 Markdown 文档且未点击纳入推进；
  - **When** 用户在阅读、编辑、目录树、搜索及可读镜像导出中检查该文档；
  - **Then** 数据库 `node_lifecycles` 表中无该 `node_id` 记录；`38px` 顶栏无生命周期胶囊、主画布上方无附加栏（额外高度 `0px`）；目录树无状态圆点；可读镜像导出文件不含 `lifecycle:` Frontmatter。
- **AC-1.2（显式纳入与无损移除）**：
  - **Given** 一篇拥有 3 篇子文档、2 条反向链接与 5 个历史修订的文档已纳入推进并处于 `active` 态，以及一条通过快速捕获创建的 `entry_presentation = 'card'` 池条目；
  - **When** 分别对两条记录执行 `移除推进属性`；
  - **Then** 两条记录均从四大视图消失且顶栏胶囊消失；原有文档的 `ULID`、`Node.kind`、正文内容、3 篇子文档树、2 条反向链接与 5 个历史修订全部保持原样；原快速捕获条目作为标准 `Node(kind='markdown')` 在主文档树、编辑器与可读镜像中完整可用（零幽灵节点），且 `lifecycle_events` 新增 `detached` 记录。

### AC-2：空间级开关、归档空间冻结与跨空间子树隔离

- **AC-2.1（空间开关无损切换与读写全拦截）**：
  - **Given** 空间 A 存在 3 条处于不同推进状态的条目，管理员将空间 A 的 `enabled_modules.lifecycle` 设为 `false`；
  - **When** 刷新空间 A 工作区并分别通过 HTTP API 与 MCP 对空间 A 发起生命周期**读与写**请求；
  - **Then** 左侧 `42px` 导轨隐藏生命周期入口，文档顶栏胶囊不可见，所有生命周期读写 API/MCP 均返回 `HTTP 403 ERR_SPACE_MODULE_DISABLED`；重新开启开关后，原有 3 条条目及其状态、阶段与历史 100% 完整恢复。
- **AC-2.2（跨空间隔离与整子树跨空间移动）**：
  - **Given** 空间 `S1` 与空间 `S2` 均开启生命周期且拥有独立 `ItemType`；`S1` 中纯文档父节点 `A`（无 `NodeLifecycle`）下挂已纳入推进的子文档 `B`（`active`）与已移入回收站的已纳入子文档 `C`（`deleted_at IS NOT NULL`）；
  - **When** 尝试直接将 `S1` 节点绑定 `S2` 的 `item_type_id`；以及将纯文档 `A` 跨空间移动至 `S2`；
  - **Then** 直接跨空间绑定被外键与校验拒绝（`HTTP 422`）；移动 `A` 未带迁移方案时返回 `409 ERR_CROSS_SPACE_LIFECYCLE_MIGRATION_REQUIRED` 且报告受影响数 `2`（含 `B` 与回收站 `C`）；提交 `map_to_target` / `demote_to_pool` / `detach_lifecycle` 任一方案后单事务原子完成，数据库零跨空间外键残留。
- **AC-2.3（归档空间只读冻结与待复盘静默）**：
  - **Given** 空间 A 内存在已超期 5 天的 `active` 条目，管理员将空间 A 归档（`Space.status = 'archived'`）；
  - **When** 查询待复盘列表/徽标，并尝试通过 UI、REST API 与 MCP 对空间 A 执行复盘打卡或阶段流转；
  - **Then** 空间 A 的 `needs_review` 全部返回 `false` 且不触发任何超期告警；所有写请求 `100%` 返回 `HTTP 403 ERR_SPACE_ARCHIVED_READONLY`。

### AC-3：状态机流转、节流复盘与 `needs_review` 精确计算

- **AC-3.1（非法迁移拦截与池预选类型归档闭合）**：
  - **Given** 某条目当前处于 `pool` 状态且预选了 `item_type_id = T1`（`stage_id = null`）；
  - **When** 尝试将其直接转为 `done` 或 `paused`；随后将其合法流转为 `archived`；
  - **Then** `pool -> done/paused` 返回 `HTTP 422 ERR_INVALID_LIFECYCLE_TRANSITION`；`pool -> archived` 成功落库且满足 `stage_id = null`、`previous_status = 'pool'`、`previous_stage_id = null`、`item_type_id = T1`，无任何数据库约束冲突。
- **AC-3.2（`needs_review` 计算与状态过滤）**：
  - **Given** 某类型 `default_review_days = 5`，其下有 4 条节点分别处于 `active`、`paused`、`done`、`archived`，且它们的 `last_reviewed_at` 均为 6 天前；
  - **When** 查询 `待复盘（Needs Review）` 子筛选与各节点详情；
  - **Then** 仅 `active` 节点返回 `needs_review = true`、`overdue_days = 1` 并出现在 `待复盘` 列表；`paused`、`done`、`archived` 节点均返回 `needs_review = false` 且 `next_review_due_at = null`。
- **AC-3.3（显式复盘与正文自动保存节流刷新）**：
  - **Given** 上述处于 `待复盘` 的 `active` 节点（`lifecycle_version = 3`）；
  - **When** 用户编辑正文并经自动保存落盘新 `content_hash`，同时另一操作在顶栏切换其阶段（携带 `expected_lifecycle_version = 3`）；
  - **Then** 正文自动保存静默将 `last_reviewed_at` 刷新为当前 UTC、顺延 `next_review_due_at` 5 天且**不递增 `lifecycle_version`**，并行的阶段切换正常成功（零误报 `409`）。

### AC-4：原地生长（轻量卡片呈现 → 正式文档 → 子文档树）

- **AC-4.1（全路径身份、不可变 `kind` 与历史连续）**：
  - **Given** 用户通过 `⌥⇧N` + `Enter` 创建了一条快速捕获条目（记录其 `ULID = U1`），在另一篇文档中以 `[[U1|初始想法]]` 引用它，并将其推进至 `active` 的“调研”阶段；
  - **When** 用户点击 `展开为正式文档` 编辑长文，并在其下新建 1 篇 Markdown 子文档与 1 个 HTML Artifact 子节点（再在子文档下新建 1 篇孙文档）；
  - **Then** 根节点 `ULID` 仍为 `U1`、`Node.kind` 始终为 `markdown`、`entry_presentation` 转为 `expanded`，`[[U1|...]]` 双向链接与反向链接继续有效；新建子节点默认不挂载 `NodeLifecycle`；根节点的直接子文档数 `child_count` 准确返回 `2`。

### AC-5：四大统一推进视图交互验收

- **AC-5.1（Pool 快捷键双轨提交与批量分诊）**：
  - **Given** 用户在活跃且开启生命周期的空间内按下 `⌥⇧N`（Windows/Linux `Alt+Shift+N`）并仅输入标题；
  - **When** 按下 `Enter`；再唤起一次仅输入标题并按下 `⌘Enter`（Windows/Linux `Ctrl+Enter`）；随后在池中多选 3 条执行 `POST /lifecycle/batch-triage`；
  - **Then** 第一条以 `Node(kind='markdown')` + `status = 'pool'`、`entry_presentation = 'card'` 进入池视图；第二条直接以 `status = 'active'` 及空间默认类型的 `is_initial` 阶段进入进行中与看板视图；批量分诊单事务完成并支持 `Idempotency-Key` 幂等重放。
- **AC-5.2（Active 子筛选、置顶与多维排序）**：
  - **Given** 空间内存在跨 `active`（含待复盘与正常）、`paused`、`done` 状态的多个条目，且其中 2 条标记为置顶；
  - **When** 用户切换 4 个子筛选标签并依次切换“复盘紧迫度 / 最近更新 / 类型与阶段 / 优先级与截止日期 / 纳入时间”排序；
  - **Then** 每个子筛选准确过滤对应状态集合与计数；置顶条目始终停留在列表顶部区块，非置顶条目严格按所选排序规则排列。
- **AC-5.3（Board 按类型分组、流转与批量归档已完成）**：
  - **Given** 空间存在 2 个 `ItemType`，类型 A 的 `已完成（Done）` 列中有 3 条条目；
  - **When** 用户通过拖拽及键盘步进按钮分别推进卡片阶段，随后点击类型 A 的 `批量归档已完成 (3)` 并确认；
  - **Then** 拖拽与步进均正确更新 `stage_id` 并递增 `lifecycle_version`；批量归档在单事务内将 3 条条目全部迁移至 `archived`（`stage_id = null`、`previous_status = 'done'`、`previous_stage_id = 原阶段`），持久化 `LifecycleBatch` 并支持 24 小时内安全撤销。
- **AC-5.4（Archive 检索、恢复原阶段与安全操作区分）**：
  - **Given** 归档视图中存在分别由 `active`（“起草”阶段）与 `done` 状态归档的条目；
  - **When** 用户按关键词检索到原“起草”阶段归档条目并点击 `恢复至原阶段`；
  - **Then** 该条目恢复为 `status = 'active'`、`stage = '起草'`、`archived_at = null` 且 `last_reviewed_at` 刷新为当前时刻；界面上 `移除推进属性` 与 `移入回收站` 明确分区且高危删除要求二次确认。

### AC-6：类型与阶段治理及原子迁移（零孤立状态）

- **AC-6.1（删除被引用阶段触发强制原子迁移与单审计事件）**：
  - **Given** 某阶段被 2 条 `active` 条目、3 条 `archived` 条目（`previous_stage_id`）与 1 条回收站条目引用；
  - **When** 用户调用 `GET .../usage` 后通过 `POST .../stages/{id}/delete` 选定同类型的目标阶段确认提交；
  - **Then** 预检返回互斥计数 `{ active: 2, archived_previous: 3, trashed: 1, total: 6 }`（无重复计数）；提交后单事务集合更新全部 6 条记录并递增其 `lifecycle_version`，仅写入 1 条空间级 `config_migrated` 审计事件，旧阶段残留引用数为 `0`。
- **AC-6.2（删除最后阶段阻断与删除类型迁移）**：
  - **Given** 某类型仅剩 1 个阶段时尝试删除该阶段；以及尝试删除一个仍被 4 条条目引用的 `ItemType`；
  - **Then** 删除最后阶段被拒绝（`422 ERR_LAST_STAGE_CANNOT_DELETE`）；删除被引用 `ItemType` 强制打开迁移弹窗，支持 `migrate_to_type`（含逐阶段映射）、`demote_to_pool` 或 `detach_lifecycle` 任一原子策略，执行后系统内零孤立状态。

### AC-7：文档内收敛布局合规（零双顶栏叠加）

- **AC-7.1（`38px` 单行顶栏胶囊与 `288px` 右侧面板协同）**：
  - **Given** 打开一篇已纳入推进的 Markdown 文档，并在标准宽度（`1440px`）与 `Split` 双栏窄宽度（主区 `< 760px`）间切换；
  - **When** 测量文档头部高度并操作顶栏内联状态胶囊浮层与右侧 `288px` 生命周期面板；
  - **Then** 文档顶部严格保持 `38px` 单层工具栏（`0px` 额外属性条高度），胶囊在任意宽度下不折行、不挤压三模切换器，全部颜色严格引用 `DESIGN.md` 语义令牌；所有高频操作可在胶囊浮层内直达生效，详细属性与时间线在右侧 `288px` 面板按需展开并实时同步至四大视图。

### AC-8：外发隔离与便携无锁定验证

- **AC-8.1（公开分享零泄露与外发策略尊重）**：
  - **Given** 一篇已纳入推进（处于“起草”阶段且待复盘超期 3 天）的文档被创建公开只读分享链接；
  - **When** 匿名访问公开分享网关页面并检查 HTML/API 响应；
  - **Then** 公开页面与接口响应中不包含任何 `NodeLifecycle` 字段、阶段名或复盘状态；将条目推进至 `done` 或 `archived` 不会绕过空间 `egress_policy` 触发任何自动对外分享或外部发布。
- **AC-8.2（便携工作区包往返完整性）**：
  - **Given** 包含纯文档、已纳入推进文档（含 `active`、`pool`、`archived` 与自定义复盘配置）及自定义类型/阶段的空间；
  - **When** 导出为 Portable Workspace Bundle（校验可读镜像中纯文档无 `lifecycle:` 键、已纳入文档使用 `lifecycle:` 键，且 `workspace.manifest.json` 含完整嵌套 `item_types[].stages[]` 与 `lifecycles[]`）并在目标空空间执行 Dry-Run 预检与幂等导入；
  - **Then** 纯文档导入后仍为纯文档（无生命周期字段）；已纳入文档的 `NodeLifecycle`（含 `previous_status`、`previous_stage_slug`、`is_pinned`、`review_mode`、`priority`、`due_date`）与类型/阶段配置 100% 无损还原且无孤立引用。

### AC-9：定量性能门槛、并发竞态与安全负向验收

- **AC-9.1（高条目规模查询与批量迁移性能基线）**：
  - **Given** 单空间内预置 `2,000` 条跨 4 状态（含历史归档与直接子文档）的生命周期记录，且某目标阶段关联 `500` 条记录；
  - **When** 并发压测 `GET /lifecycle/items` 四大视图查询，以及执行 `POST /lifecycle/stages/{id}/delete` 将 `500` 条记录原子迁移至目标阶段；
  - **Then** `GET /lifecycle/items` 四大视图 P95 响应时间 `≤ 120ms`；`500` 条记录单事务阶段迁移 P95 响应时间 `≤ 500ms`，且仅产生 `1` 条空间级 `config_migrated` 审计日志（零逐行插表锁放大）。
- **AC-9.2（并发竞态与批量撤销安全闭合）**：
  - **Given** 两个并发会话操作同一空间；
  - **When** 依次执行：（1）会话 A 发起零引用阶段删除的同时会话 B 将一条条目移入该阶段；（2）会话 A 与会话 B 同时拖拽同一看板卡片；（3）批量归档 5 条 `done` 条目产生 `batch_id`，随后删除其中 2 条原属阶段并迁移，再调用 `POST /lifecycle/batches/{batch_id}/undo`；
  - **Then** （1）精确返回 `409 ERR_MIGRATION_REQUIRED`；（2）落后方精确返回 `409 ERR_LIFECYCLE_VERSION_CONFLICT` 且前端回滚；（3）`undo` 成功将未受影响的 3 条按实时 `previous_stage_id` 恢复回 `done`，跳过已发生迁移的 2 条并在 `skipped_items` 返回 `version_changed_or_migrated`，全程零外键异常。
- **AC-9.3（MCP 权限边界与控制面阻断负向测试）**：
  - **Given** 签发一枚仅含空间 A `["read", "write"]`（无 `lifecycle`）能力的 MCP 令牌 `T_NO_LC`，以及一枚含空间 A `["read", "write", "lifecycle"]` 能力的 MCP 令牌 `T_LC`；
  - **When** （1）使用 `T_NO_LC` 调用 `capture_idea` 与 `update_lifecycle`；（2）使用 `T_LC` 直接请求 `POST /lifecycle/types/{id}/delete`、`POST /lifecycle/stages/{id}/delete` 与 `POST /lifecycle/batch-archive-done`；
  - **Then** 上述所有越权及控制面调用 `100%` 被服务端拒绝并返回 `HTTP 403 ERR_FORBIDDEN_SCOPE`，同步写入 `McpAuditLog(outcome='denied_scope')`，数据库中目标空间的类型、阶段与节点生命周期数据零变化。
