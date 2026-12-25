# Budde Workspace 总体产品需求文档（Master PRD）

- **文档编号**：`PRD-00`
- **文档状态**：基线定稿（Baseline Approved — Converged）
- **适用范围**：Budde Workspace 开源核心仓库（`L0`–`L2`）
- **文档权威性**：本文件是全局产品定位、里程碑切分与分层边界基线；REST API 路由/DTO/错误码唯一权威为 [`api/openapi.yaml`](../../api/openapi.yaml)，Go/PG16 物理命名唯一权威为 [`DESIGN-05`](../design/05-backend-technical-spec.md)。
- **关联索引**：[`README.md`](../../README.md) · [`01`–`06` 子模块需求文档](#7-子模块需求文档索引) · [`DESIGN.md`](../../DESIGN.md) · [`docs/design/01`–`06`](../design/01-system-architecture.md)

---

## 1. 产品定位、分层边界与统一术语（Shift Left L0–L2）

### 1.1 产品定位

**Budde Workspace** 是一款自托管（Self-Hosted）、文档优先（Document-First）、原生面向人工智能代理（AI-Native）的个人知识与轻量协作工作区。其核心目标是将以下四类高频个人研发与知识工作统一在同一套开放、无供应商锁定（Zero Lock-In）的数据模型与界面体系内：

1. **递归文档知识库**：以标准 Markdown（含 GitHub Flavored Markdown，简称 GFM）与隔离沙箱渲染的交互式 HTML 产物（HTML Artifact）作为一等公民内容节点，支持任意深度的文档下挂文档（Document-under-Document）递归层级（默认深度护栏 `MAX_TREE_DEPTH = 32`）与不可变**通用唯一按时间排序标识符（ULID）**双向链接。
2. **原生 AI 代理协作面**：内置符合标准流式 HTTP 传输的**模型上下文协议（Model Context Protocol, MCP）**服务端，使外部编程代理、自动化脚本与个人助手可通过最小权限空间令牌执行检索、乐观并发受控分节补丁（Section Patch）与周期追加（Periodic Append）；所有内容写入在乐观锁通过后直接生成不可变修订版本（`NodeRevision`）并向 **Agent Inbox** 写入审阅活动记录，由工作区所有者在统一界面内完成行级差异（Diff）审查、行内批注或一键非破坏性回滚；仅高敏外部出站动作按空间策略进入可选人工审批门禁。
3. **受控外发与只读分享**：以**空间（Space）**作为独立信任边界，提供统一贯穿界面、HTTP API 与 MCP 的**出站策略（Egress Policy）**，支持独立隔离域的单节点只读公开分享网关（支持即时撤销并统一返回 `HTTP 410 Gone`）以及面向通用外部系统的声明式**网络回调（Webhook）**/HTTP 发布扩展接口。
4. **可选正交生命周期管理**：纯文档节点保持零项目管理字段污染；仅当空间开启生命周期模块且用户显式纳入追踪时，通过 `1:0..1` 正交挂载的 `NodeLifecycle`（基于规范化 `ItemType` 与 `LifecycleStage` 关系表）参与收集池（Pool）、进行中（Active）、看板（Board）与归档（Archive）视图，并支持轻量捕获卡片在原位无损升格为完整子文档树。

### 1.2 Shift Left 分层架构边界（L0–L2 开源核心 vs 实例部署覆盖层）

为确保公共开源仓库长期保持架构纯净、零私有环境耦合与高可测试性，Budde Workspace 严格实行**左移（Shift Left）分层边界**：所有通用能力沉淀在 `L0`–`L2` 开源核心层；任何与特定宿主环境、私有网络拓扑、个人域名、专有外部平台相关的适配均隔离在仓库之外的实例部署覆盖层（Deployment Overlay / L3）。

系统原生兼容三类标准部署拓扑：
- **`Profile A`（本地/内网私有部署）**：工作区运行于本机或私有网络内，优先通过独立本地回环端口隔离 HTML 产物沙箱源。
- **`Profile B`（分离源只读分享网关部署，生产推荐）**：工作区主域、独立只读公开分享网关域与无 Cookie HTML 产物沙箱域物理或源级分离，公网反向代理仅暴露公开分享网关与沙箱域。
- **`Profile C`（全公网 HTTPS 部署）**：主工作区、分享网关与沙箱域均在公网 HTTPS 可达，仍强制保持独立路由处理栈、独立 Cookie 作用域与独立沙箱源边界。

```mermaid
flowchart TD
    subgraph CORE["开源核心仓库 (Public Repository: L0 - L2)"]
        L0["L0 文档核心层: Space / Node 递归树 / NodeRevision / 三模无损编辑器 / HTML 沙箱 / 检索"]
        L1["L1 协作与演进层: NodeLifecycle (1:0..1) / 原生 MCP Server / Agent Inbox / Diff 审阅 / 单节点只读分享网关"]
        L2["L2 开放扩展与可移植层: Storage & Sync SPI (S3 / Local FS) / Publish Target SPI / Portable Workspace Bundle"]
        L0 --> L1
        L1 --> L2
    end

    subgraph OVERLAY["实例部署覆盖层 (Out-of-Repo: Instance Deployment Overlay)"]
        O1["网络拓扑与接入层: 反向代理 / TLS 终止 / 私有隧道 / Profile A-B-C 域名映射"]
        O2["外部发布接收端: 静态站点构建器 / 博客 CMS / 通知服务 (消费标准 Publish Target Webhook)"]
        O3["异构数据迁移脚本: 第三方格式转换器 (输出标准 Portable Workspace Bundle)"]
    end

    L2 -. "标准 SPI / 开放包格式" .-> OVERLAY
```

#### 分层职责与边界判定矩阵

| 层级 | 所属范围 | 核心包含内容 | 明确排除内容（严禁进入该层） |
| :--- | :--- | :--- | :--- |
| **L0：文档核心层** | 开源核心仓库 | `Space`、`Node`（递归 `parent_id` 树与 `Base62` 分数索引排序）、`NodeRevision`、`MediaBlob`、不可变 `ULID` 双向链接、三模式无损编辑器（所见即所得 What You See Is What You Get, WYSIWYG / 分屏 Split / 源码 Source）、交互式 HTML 产物沙箱预览、全文检索、多标签页工作台。 | 工作流状态字段、特定外部图床 SDK、专有文档格式解析器。 |
| **L1：AI 协作与受控流转层** | 开源核心仓库 | 可选 `1:0..1` `NodeLifecycle`（`ItemType` / `LifecycleStage` / Pool / Active / Board / Archive）、Streamable HTTP `MCP Server`、空间作用域 API 令牌（`McpToken`）、修订版本受控分节补丁、周期追加、Agent Inbox（`AgentActivity` / `InlineComment` / `EgressApproval`）、空间出站策略与隔离单节点只读分享网关（`PublicShare`）。 | 特定大模型厂商私有 SDK 强绑定、硬编码的代理身份或宿主路径、未经空间策略校验的公开路由。 |
| **L2：开放 SPI 与零锁定层** | 开源核心仓库 | **存储与同步服务提供者接口（Storage / Sync SPI）**（标准 `S3-Compatible` 与 `Local FS` 实现，支持可读镜像与全量快照）、**声明式发布目标扩展接口（Publish Target SPI）**（通用 HTTP/Webhook 契约与 `ExternalPublication` 状态追踪）、**开放可移植工作区包（Portable Workspace Bundle）**导入导出规范（强制预检演练 Dry-Run 与批次幂等回滚）。 | 特定云厂商专有控制面 API、硬编码第三方博客/CMS 适配代码、第三方闭源笔记格式直接解析逻辑。 |
| **部署覆盖层（Out-of-Repo）** | 用户自有运维环境 | 反向代理配置、域名路由与 TLS 证书（适配 `Profile A` / `Profile B` / `Profile C`）、第三方 Webhook 消费端、将外部历史笔记转换为 Portable Workspace Bundle 的独立转换脚本。 | 不得反向污染开源核心的数据模型、默认配置模板、测试夹具或文档示例。 |

### 1.3 全仓库统一术语表（Canonical Glossary）

为消除跨文档译名与概念漂移，全仓库需求、设计与接口文档统一采用以下规范称谓：

| 规范中文术语 | 对应英文 / 代码标识 | 禁用或须统一的变体 | 核心语义界定 |
| :--- | :--- | :--- | :--- |
| **空间** | `Space` | 工作空间（易与全局 Workspace 混淆） | 顶层安全信任边界与隔离单元 |
| **出站策略** | `egress_policy` (`SpaceEgressPolicy`) | 出口策略、外发策略 | 空间级公开分享与外部发布统一强制边界 |
| **节点** | `Node` | 文档项（混称时） | 统一承载 Markdown 或交互式 HTML 产物的内容实体 |
| **节点修订** | `NodeRevision` | `Revision`（作为表/契约名时统一用 `NodeRevision`） | 只追加不可变的历史内容快照 |
| **公开分享** | `PublicShare` | `ShareLink` | 面向外部访客的单节点只读公开访问记录 |
| **交互式 HTML 产物** | `html_artifact`（HTML Artifact） | HTML 制品（统一用“产物”） | 沙箱隔离运行的单文件或多文件静态 HTML 节点 |
| **开放可移植工作区包** | `Portable Workspace Bundle` | 便携包（首现需写全称） | 开放目录树 + YAML Frontmatter + 相对 `assets/` + 可选清单规范 |
| **可读镜像** | `Readable Mirror` | 明文镜像 | 单向同步至外部存储的离线可读 Markdown/HTML 目录树 |
| **全量快照** | `Full Snapshot` | 整库快照 | 一致性逻辑库转储 + 内容寻址去重资产的可选加密备份 |
| **预检演练** | `Dry-Run` | 模拟导入 | 正式写入前零副作用的解析、冲突与安全检验阶段 |

---

## 2. 目标角色与明确非目标（Personas & Explicit Non-Goals）

### 2.1 目标角色（Target Personas）

Budde Workspace 围绕**单一所有者（Single Owner）+ 多 AI 代理协作者（Multi-Agent Collaborators）**的真实个人高频工作模式设计，同时兼顾受控只读外部访客：

| 角色类型 | 核心标识与权限边界 | 典型高频任务 | 核心体验诉求 |
| :--- | :--- | :--- | :--- |
| **工作区所有者（Workspace Owner）** | 唯一主管理员账号，拥有全部 Space、令牌签发、出站策略、分享撤销、生命周期视图与备份恢复控制权。 | 1. 在多标签工作台撰写长文、整理递归文档树与交互式 HTML 产物。<br>2. 在收集池快速记录构想，并在原位逐步升格扩充为带子文档的项目规范。<br>3. 在 Agent Inbox 审阅 AI 代理直写产生的不可变修订 Diff、发表行内评论、按需一键非破坏性回滚，以及裁决高敏外发审批请求。<br>4. 一键生成带过期时间或密码的单节点只读公开分享，并随时即时撤销。 | 界面冷静克制、低视觉噪音；Markdown 源码与富文本切换零字节损耗；数据随时可在本地目录或 S3 中直接以明文 Markdown 阅读。 |
| **AI 代理协作者（AI Agent Collaborators）** | 通过空间作用域 API 令牌（`McpToken`）接入 MCP 服务端或 REST API 的外部自动化代理（编程助手、研究代理、定时汇总任务等）。 | 1. 检索特定 Space 内的规范文档与双向链接上下文。<br>2. 携带 `expected_revision` 与 `idempotency_key` 对指定标题章节执行精确分节补丁，成功即落盘新修订并返回稳定深链接。<br>3. 向周期性日志节点执行幂等周期追加（Periodic Append）。<br>4. 生成自包含或多文件交互式 HTML 产物作为子节点挂载到主文档下，并附上稳定深度链接通知所有者。 | 契约确定性高、错误码语义统一（如 `ERR_REVISION_CONFLICT` / `ERR_SPACE_EGRESS_FORBIDDEN`）；令牌按空间与能力矩阵最小权限隔离；写入幂等、可审计、可回滚。 |
| **受控只读访客（Read-Only Share Guest）** | 匿名或凭分享密码访问独立分享网关（Public Share Gateway）的外部阅读者，**无工作区登录会话**，无法探知任何其他 Space、父路径、兄弟节点或子文档。 | 1. 打开单篇 Markdown 文档或交互式 HTML 产物的只读视图。<br>2. 复制代码块、查看渲染后的图表与该节点直接引用的附件。<br>3. 在链接过期、撤销或空间关闭公开分享后立即收到统一的 `HTTP 410 Gone` 失效状态。 | 无需注册即可快速打开；交互式 HTML 产物在严格安全沙箱内正常运行且不影响阅读流畅度。 |

### 2.2 明确非目标（Explicit Non-Goals）

为防止产品范围蔓延导致复杂度失控，Budde Workspace **明确不做**以下能力：

1. **不做多租户企业级 SaaS 与复杂组织基于角色的访问控制（Role-Based Access Control, RBAC）**：不引入租户计费、部门树、多级审批流或按段落分配多人类协作者权限矩阵；面向个人所有者与受控 AI 代理即可满足核心场景。
2. **不做多人实时协同编辑（无冲突复制数据类型 Conflict-Free Replicated Data Type, CRDT / 操作转换 Operational Transformation, OT）**：不为了极低频的多人同时敲字引入高复杂度的分布式冲突合并状态机；人机协同采用更可控、可审查的**乐观并发控制（Optimistic Concurrency Control, OCC）+ 不可变修订直写 + Agent Inbox 事后行级 Diff 审阅与一键回滚**模式。
3. **不做重型项目管理套件**：不引入燃尽图、工时核算、跨团队迭代速度预测、甘特图资源排期，也不在 v1 `NodeLifecycle` 中引入 `priority`、`due_date`、`target_date`、`assignee` 等重型任务表单字段；生命周期仅服务于文档自然推进、分阶段跟踪与复盘节律。
4. **不做内建 AI 模型托管或聊天机器人门户**：不内嵌多厂商模型计费代理或通用聊天窗口；Budde Workspace 作为**知识上下文与受控协作宿主（MCP Server）**，由用户自由接入任意兼容 MCP 的外部客户端或代理。
5. **不做专有二进制存储格式或闭源导入适配**：核心不内置任何第三方闭源笔记软件的专有数据库解析器；所有外部迁移统一通过开放的 `Portable Workspace Bundle` 与标准 Markdown 目录规范接入，导出数据永远保持人类可读。
6. **不做全功能静态博客站点生成器、子树公开站点或社区评论系统**：v1 公开分享严格收敛为受控**单节点**只读交付；对外发布至博客/网站仅通过通用 `Publish Target` Webhook/HTTP SPI 触发外部系统完成，不内置公开匿名评论区或社交互动流。

---

## 3. 统一正交领域模型与规范契约字典（Unified Domain Model）

Budde Workspace 的核心设计原则是**数据结构正交解耦**：文档组织树、不可变版本历史、规范化可选生命周期、单节点公开分享、外部发布状态、AI 协同审阅活动与存储同步状态均作为独立实体围绕不可变的 `Node.id`（`ULID`）关联，严禁在核心 `Node` 表上堆砌流程字段或外部平台私有属性。

### 3.1 领域实体关系图（ER Overview）

```mermaid
erDiagram
    SPACE ||--o{ NODE : "contains"
    SPACE ||--o{ ITEM_TYPE : "defines"
    SPACE ||--o{ LIFECYCLE_STAGE : "scopes"
    SPACE ||--o{ MEDIA_BLOB : "dedups"
    SPACE ||--o{ AGENT_ACTIVITY : "records"
    SPACE ||--o{ EGRESS_APPROVAL : "gates"
    NODE ||--o{ NODE : "parent_id nests"
    NODE ||--o{ NODE_REVISION : "versions"
    NODE ||--o| NODE_LIFECYCLE : "attaches 1:0..1"
    NODE ||--o{ INLINE_COMMENT : "annotates"
    NODE ||--o{ PUBLIC_SHARE : "exposes"
    NODE ||--o{ EXTERNAL_PUBLICATION : "publishes"
    ITEM_TYPE ||--|{ LIFECYCLE_STAGE : "owns >= 1"
    ITEM_TYPE |o--o{ NODE_LIFECYCLE : "classifies"
    LIFECYCLE_STAGE |o--o{ NODE_LIFECYCLE : "tracks"
    PUBLISH_TARGET ||--o{ EXTERNAL_PUBLICATION : "dispatches_to"
    MCP_TOKEN ||--o{ AGENT_ACTIVITY : "attributes"
    MCP_TOKEN ||--o{ EGRESS_APPROVAL : "requests"

    SPACE {
        ulid id PK
        string slug UK
        string name
        string sort_order
        enum policy_preset
        jsonb egress_policy
        jsonb enabled_modules
        enum status
        timestamptz deleted_at
        timestamptz updated_at
    }

    NODE {
        ulid id PK
        ulid space_id FK
        ulid parent_id FK
        enum node_kind
        enum presentation_mode
        string title
        string slug
        string sort_order
        int current_revision
        string content_hash
        string_array tags
        boolean has_children
        timestamptz deleted_at
        ulid deleted_root_id
        ulid original_parent_id
        timestamptz updated_at
    }

    NODE_REVISION {
        ulid id PK
        ulid node_id FK
        int revision_number
        enum author_type
        string author_id
        enum change_source
        string summary
        text content_markdown
        ulid artifact_bundle_id
        int parent_revision
        timestamptz created_at
    }

    ITEM_TYPE {
        ulid id PK
        ulid space_id FK
        string slug
        string name
        string color_token
        int default_review_days
        int sort_order
        boolean is_default
    }

    LIFECYCLE_STAGE {
        ulid id PK
        ulid space_id FK
        ulid item_type_id FK
        string slug
        string name
        string color_token
        int sort_order
        boolean is_initial
    }

    NODE_LIFECYCLE {
        ulid node_id PK
        ulid space_id FK
        enum status
        ulid item_type_id FK
        ulid stage_id FK
        enum previous_status
        ulid previous_stage_id FK
        boolean is_pinned
        enum review_mode
        int review_days_override
        timestamptz last_reviewed_at
        timestamptz next_review_due_at
        int revision
    }

    MEDIA_BLOB {
        ulid id PK
        ulid space_id FK
        string sha256
        string mime_type
        bigint byte_size
        enum gc_state
        timestamptz created_at
    }

    MCP_TOKEN {
        ulid id PK
        string name
        string token_prefix
        string token_hash
        jsonb space_scopes
        enum rate_limit_tier
        timestamptz expires_at
        timestamptz revoked_at
    }

    AGENT_ACTIVITY {
        ulid id PK
        ulid space_id FK
        ulid node_id FK
        ulid token_id FK
        string tool_name
        int revision_before
        int revision_after
        enum review_state
        timestamptz created_at
    }

    INLINE_COMMENT {
        ulid id PK
        ulid node_id FK
        enum author_type
        string author_id
        jsonb anchor_range
        text body
        enum status
        timestamptz created_at
    }

    EGRESS_APPROVAL {
        ulid id PK
        ulid space_id FK
        ulid node_id FK
        ulid token_id FK
        enum action_type
        jsonb payload_snapshot
        enum status
        timestamptz decided_at
    }

    PUBLIC_SHARE {
        ulid id PK
        ulid space_id FK
        ulid node_id FK
        string short_code UK
        string custom_slug UK
        enum status
        string password_hash
        int password_version
        timestamptz expires_at
        boolean allow_raw_download
        timestamptz revoked_at
        enum revoke_reason
    }

    PUBLISH_TARGET {
        ulid id PK
        string slug UK
        string name
        string endpoint_url
        enum auth_type
        string_array supported_actions
        boolean is_enabled
    }

    EXTERNAL_PUBLICATION {
        ulid id PK
        ulid space_id FK
        ulid node_id FK
        ulid target_id FK
        enum sync_status
        enum last_action
        int published_revision
        string remote_id
        string remote_url
        string last_idempotency_key
        timestamptz last_synced_at
    }
```

### 3.2 唯一规范契约字典（Canonical Schema & Enum Dictionary）

以下实体名、字段名、类型与枚举值为全仓库**唯一规范口径**；子模块文档（`PRD-01`–`PRD-06`）必须对齐此表，不得使用并行别名：

| 核心实体 | 规范主键与关键字段 / 类型 | 规范枚举取值 | 核心领域不变量 |
| :--- | :--- | :--- | :--- |
| **`Space`** | `id: ULID`、`slug: VARCHAR(64)`、`sort_order: VARCHAR(64)`（Base62 分数索引）、`policy_preset`、`egress_policy: JSONB`、`enabled_modules: JSONB`（默认 `{"lifecycle": false}`）、`status`、`archived_at`、`deleted_at`、`purge_after_at` | `policy_preset`: `strict_private \| standard \| publish_ready \| custom`<br>`status`: `active \| archived \| trashed` | 1. 作为**信任边界与出站隔离单元**；默认采用最小暴露策略（`strict_private`：`allow_public_share: false`、`allowed_publish_targets: []`、`require_human_approval_for_mcp_egress: true`）。<br>2. 关闭 `enabled_modules.lifecycle` 仅隐藏界面并拒绝写入，**绝不销毁**既有生命周期数据。<br>3. 禁止删除或归档最后一个 `active` 空间。 |
| **`Node`** | `id: ULID`、`space_id: ULID`、`parent_id: ULID \| null`、`node_kind`、`presentation_mode`、`title`、`slug`、`sort_order: VARCHAR(64)`（Base62 分数索引）、`current_revision: int`、`content_hash: CHAR(64)`、`tags: TEXT[]`、`has_children: boolean`、`deleted_at`、`deleted_root_id`、`original_parent_id` | `node_kind`: `markdown \| html_artifact`（创建后不可变）<br>`presentation_mode`: `document \| note_card`（仅 `markdown` 可用） | 1. **文档下挂文档无限制递归**：任意 `markdown` 或 `html_artifact` 均可作为 `parent_id` 承载子节点，**不存在纯文件夹节点**；写路径强制最大深度 `MAX_TREE_DEPTH = 32`。<br>2. **原位升格无断链**：`PRD-03` 轻量捕获卡片统一建模为 `node_kind = markdown` + `presentation_mode = note_card`，展开正文、插入富结构或挂载首篇子节点时单向原位升格为 `presentation_mode = document`，`id` 与修订历史连续不变。<br>3. **同空间无环与确定性排序**：`parent_id` 必须同 `space_id` 且无环；兄弟排序使用 Base62 分数索引并固定 `ORDER BY sort_order ASC, id ASC`；`Node` 表**严禁包含 `is_archived` 或任何生命周期字段**。<br>4. 双向链接统一绑定 `[[ULID\|可选别名]]`，重命名或移动层级永不断链。 |
| **`NodeRevision`** | `id: ULID`、唯一键 `(node_id, revision_number)`、`author_type`、`author_id`、`change_source`、`summary`、`content_markdown`、`artifact_bundle_id`、`parent_revision`、`created_at` | `author_type`: `owner \| agent \| system`（全库唯一枚举，禁用 `user`/`human`/`mcp_agent` 混用）<br>`change_source`: `web_manual \| web_autosave \| mcp_patch \| mcp_append \| mcp_artifact \| rollback \| import_batch \| system_migration` | 1. **只追加不可变（Append-Only Immutable）**：历史修订一旦持久化不得原地修改或删除（除非节点物理清除），确保 Diff 审查、审计追踪与一键非破坏性回滚可靠。<br>2. 每次有效内容写入（含 AI 代理写入与回滚）均原子递增 `Node.current_revision` 并写入新 `NodeRevision`。 |
| **`ItemType` & `LifecycleStage`** | `ItemType`: `id`, `space_id`, `slug`, `name`, `color_token`, `default_review_days`, `sort_order: int`, `is_default`<br>`LifecycleStage`: `id`, `space_id`, `item_type_id`, `slug`, `name`, `color_token`, `sort_order: int`, `is_initial` | 规范化独立关系表（取代非结构化 JSON 阶段配置） | 1. 严格限定于单 `Space` 作用域内；每个 `ItemType` 至少拥有 `1` 个 `LifecycleStage` 且恰好有 `1` 个 `is_initial = true`。<br>2. 删除或调整阶段必须通过原子迁移事务指定目标阶段映射（详见 `PRD-03`），保证零孤立状态。 |
| **`NodeLifecycle`** | 共享主键 `node_id: ULID`（FK → `Node.id`）、`space_id`、`status`、`item_type_id`、`stage_id`、`previous_status`、`previous_stage_id`、`is_pinned`、`pinned_at`、`review_mode`、`review_days_override`、`last_reviewed_at`、`next_review_due_at`、`entered_stage_at`、`completed_at`、`archived_at`、`revision: int` | `status`: `pool \| active \| paused \| done \| archived`<br>`review_mode`: `inherit \| custom \| disabled` | 1. **严格 `1:0..1` 正交关联**：纯文档无 `NodeLifecycle` 记录，前端渲染 `0px`、镜像与导出零生命周期字段。<br>2. PostgreSQL 复合外键强约束 `space_id` 与 `(item_type_id, stage_id)` 同属合法；v1 明确不含 `priority`、`due_date`、`target_date`、`assignee`。<br>3. 纳入或解除生命周期绝不改变 `Node.id`、正文、子文档树、双链或分享状态。 |
| **`PublicShare`** | `id: ULID`、`space_id`、`node_id`、`short_code: VARCHAR(16)`（12 位 CSPRNG Base62）、`custom_slug`、`status`、`password_hash`、`password_version`、`expires_at`、`show_toc`、`allow_raw_download`、`revoked_at`、`revoke_reason` | `status`: `active \| suspended_by_policy \| expired \| revoked`<br>`revoke_reason`: `manual \| policy_cascade \| node_deleted \| node_moved_space \| expired_gc` | 1. **v1 严格单节点实时只读范围（Single-Node Live Scope）**：绝不隐式暴露父路径、兄弟节点或子文档树（多节点/子树分享与固定快照版本不在 v1 范围，防止新增子文档静默公网暴露）。<br>2. 创建、访问与 Raw 下载全程受 `Space.egress_policy` 双重兜底校验；失效态在网关一律返回 `HTTP 410 Gone` + `Cache-Control: no-store`。 |
| **`PublishTarget` & `ExternalPublication`** | `PublishTarget`: `id`, `slug`, `name`, `endpoint_url`, `auth_type`, `signing_secret_enc`, `bearer_token_enc`, `supported_actions`, `timeout_ms`, `max_retries`, `is_enabled`<br>`ExternalPublication`: 业务唯一键 `(node_id, target_id)`, `sync_status`, `last_action`, `published_revision`, `remote_id`, `remote_url`, `ext_meta`, `last_idempotency_key` | `sync_status`: `pending \| synced \| failed \| unpublished`（派生展示态 `stale`：`synced` 且 `Node.current_revision > published_revision`）<br>`last_action`: `draft \| publish \| unpublish` | 1. 核心模型不耦合任何特定外部平台语义；触发前与 Worker 重试前均强制校验 `target_id ∈ Space.egress_policy.allowed_publish_targets` 且目标已启用。<br>2. 同一 `(node_id, target_id)` 同时仅允许 1 个在途 `pending` 任务。 |
| **`McpToken` / `AgentActivity` / `InlineComment` / `EgressApproval` / `McpAuditLog`** | `McpToken`: `space_scopes`, `rate_limit_tier`, `token_prefix`, `token_hash`<br>`AgentActivity`: `node_id`, `token_id`, `tool_name`, `revision_before`, `revision_after`, `review_state`<br>`EgressApproval`: `action_type`, `payload_snapshot`, `status` | `capabilities`: `read \| write \| lifecycle \| share \| publish`<br>`review_state`: `unread \| reviewed \| rolled_back`<br>`EgressApproval.status`: `pending \| approved \| rejected \| expired` | 1. 所有 MCP 内容写入在乐观锁通过后直接生成 `NodeRevision` 并写入 `AgentActivity`（事后审阅与一键非破坏性回滚）。<br>2. 仅当 `require_human_approval_for_mcp_egress == true` 时，MCP 触发的公开分享或外发请求进入 `EgressApproval` 待人工批准。<br>3. 严禁记录明文令牌、分享密码或 Webhook 密钥。 |

### 3.3 典型正交投影契约示例

API 返回的节点视图严格保持正交边界（纯文档与已纳入生命周期节点仅差 `lifecycle` 嵌套对象；`sort_order` 统一为 Base62 分数索引字符串）：

```json
{
  "id": "01JQX7K8M9P2R4T6V8W0Y2Z4A6",
  "space_id": "01JQX700000000000000000001",
  "parent_id": "01JQX7A1B2C3D4E5F6G7H8J9K0",
  "node_kind": "markdown",
  "presentation_mode": "document",
  "title": "缓存一致性设计方案",
  "sort_order": "a0V",
  "current_revision": 7,
  "has_children": true,
  "tags": ["architecture", "storage"],
  "lifecycle": null,
  "updated_at": "2026-12-25T09:15:00Z"
}
```

当用户将上述节点纳入生命周期后，`Node` 自身结构与 `id` 保持不变，仅附加规范化 `lifecycle` 投影：

```json
{
  "id": "01JQX7K8M9P2R4T6V8W0Y2Z4A6",
  "space_id": "01JQX700000000000000000001",
  "parent_id": "01JQX7A1B2C3D4E5F6G7H8J9K0",
  "node_kind": "markdown",
  "presentation_mode": "document",
  "title": "缓存一致性设计方案",
  "sort_order": "a0V",
  "current_revision": 7,
  "has_children": true,
  "tags": ["architecture", "storage"],
  "lifecycle": {
    "status": "active",
    "item_type_id": "01JQX7TYPE0000000000000001",
    "stage_id": "01JQX7STG00000000000000002",
    "is_pinned": false,
    "review_mode": "inherit",
    "last_reviewed_at": "2026-12-25T09:20:00Z",
    "next_review_due_at": "2027-01-01T09:20:00Z",
    "revision": 1
  },
  "updated_at": "2026-12-25T09:20:00Z"
}
```

---

## 4. 跨模块系统不变量、安全基线与契约注册表

### 4.1 单一事实来源（SSOT）与数据所有权矩阵

为杜绝多处状态漂移、缓存覆盖事实或同步回路冲突，系统每一类核心状态严格限定唯一的写入所有权模块与持久化真相源：

| 状态类别 | 单一事实来源（SSOT） | 唯一写入所有权模块 | 派生/只读消费方 | 一致性保障机制 |
| :--- | :--- | :--- | :--- | :--- |
| 空间定义、`egress_policy` 与模块开关 | PostgreSQL `spaces` 表 | `PRD-01` Workspace Core Service | UI、API、MCP Server、Public Share Gateway、Publish Dispatcher | 领域服务层事务写入 + `policy_version` 乐观锁 + 每次出站/访问实时联合校验 |
| 节点树结构与当前正文 | PostgreSQL `nodes` + `node_revisions` | `PRD-01` / `PRD-02` Node & Revision Service | 全文索引、反向链接图、Readable Mirror、MCP 读工具 | 空间级事务顾问锁防成环 + 单事务原子更新 `nodes` 与追加 `node_revisions`；版本过期强制 `HTTP 409` |
| 静态资源与 HTML 产物包 | 对象存储/本地 Blob 池（按空间隔离 `UNIQUE(space_id, sha256)`）+ `media_blobs` / `html_artifact_bundles` | `PRD-02` Media & Artifact Service | 编辑器预览、HTML 沙箱域、Public Share Gateway、Bundle 导出 | 空间内内容哈希去重、不可变对象写入、受历史版本与宽限期保护的两阶段延迟 GC |
| 可选生命周期配置与状态 | PostgreSQL `item_types` + `lifecycle_stages` + `node_lifecycles` + `lifecycle_events` | `PRD-03` Lifecycle Service | Pool / Active / Board / Archive 视图、文档内 `34px` 属性栏、MCP 生命周期工具 | 共享主键 `node_id` + 复合外键防孤立阶段 + 生命周期独立 `revision` 乐观锁 |
| AI 协同活动、行内评审与高敏出站审批 | PostgreSQL `agent_activities` + `inline_comments` + `egress_approvals` + `mcp_audit_logs` | `PRD-04` AI Collaboration Service | 右侧导轨 Agent Inbox、编辑器行级 Diff 视图、审计日志页 | 内容写入经 Node Revision Service 乐观锁直写并同事务记录 `agent_activities`；高敏出站经 `egress_approvals` 审批后执行 |
| 单节点公开分享状态 | PostgreSQL `public_shares` + `retired_share_slugs` | `PRD-05` Sharing & Publishing Service | 独立 Read-Only Public Share Gateway | 撤销/策略收紧/跨空间移动/删除即时原子落库，网关联合查询空间策略，统一返回 `HTTP 410 Gone` |
| 外部发布回执与投递队列 | PostgreSQL `publish_targets` + `external_publications` + `publish_delivery_logs` | `PRD-05` Async Publish Worker | 右侧面板发布历史、分享与发布管理中心 | 同 `(node_id, target_id)` 互斥锁 + 幂等键 + `HMAC-SHA256` 签名 + 每次重试前复核 `egress_policy` |
| 可读镜像与快照同步状态 | PostgreSQL `sync_targets` + `sync_runs` + `sync_remote_states` + `sync_outbox_events` | `PRD-06` Async Sync Worker | 底部状态栏健康指示、设置页同步仪表板 | 同事务 Outbox + v1 严格单向导出（`one_way_export`）；数据回流仅通过强制 Dry-Run 导入或显式快照恢复 |

### 4.2 跨通道一致的出站策略与跨空间移动防线

空间级别的 `egress_policy` 是全局强制安全边界，其完整规范结构定义如下：

```json
{
  "allow_public_share": false,
  "allowed_publish_targets": [],
  "require_share_password": false,
  "default_share_ttl_hours": null,
  "max_share_ttl_hours": 720,
  "allow_raw_markdown_download": true,
  "require_human_approval_for_mcp_egress": true,
  "policy_version": 1
}
```

**强制不变量**：
1. **统一领域守卫（Domain-Layer Enforcement）**：出站校验逻辑由服务端 `EgressPolicyGuard` 统一执行，确保 Web UI、REST API、MCP Server、Async Publish Worker 与 Public Share Gateway 产生 100% 一致的裁决结果。当违反策略时，REST API 返回 `HTTP 403 Forbidden`，MCP 返回 `isError: true`，携带同一规范错误码 `ERR_SPACE_EGRESS_FORBIDDEN` 或 `ERR_PUBLISH_TARGET_NOT_ALLOWED`：

```json
{
  "error": {
    "code": "ERR_SPACE_EGRESS_FORBIDDEN",
    "detail_code": "public_share_disabled",
    "message": "Target space prohibits public sharing under current egress_policy.",
    "space_id": "01JQX700000000000000000001",
    "policy_field": "allow_public_share"
  }
}
```

2. **策略收紧即时生效与零自动复活**：
   - 将空间 `allow_public_share` 由 `true` 改为 `false` 且存在活跃 `PublicShare` 时，未携带显式级联策略（`cascade_action: "suspend" | "revoke_all"`）直接返回 `HTTP 409 Conflict`（`ERR_ACTIVE_SHARES_EXIST`）。
   - 确认提交后，在同一事务内将存量活跃分享置为 `suspended_by_policy` 或 `revoked`；同时 Public Share Gateway 每次请求均实时联查 `Space.egress_policy.allow_public_share`，对已撤销、已过期、已暂停或所属空间策略关闭的分享**一律返回 `HTTP 410 Gone` + `Cache-Control: no-store`**，严禁通过差异化状态码或错误文案泄露空间策略或失效原因。
   - **永不自动复活（No Auto-Resurrection）**：日后重新开启 `allow_public_share = true`、从回收站恢复节点或恢复已软删除空间时，任何先前暂停或吊销的 `PublicShare` **绝不自动恢复对外访问**，必须由所有者显式重新授权或重建链接。
3. **跨空间移动双向安全防线（统一向最严安全基线收敛）**：
   - **边界降级强制预检与确认（Egress Downgrade Guard）**：当节点或子树从较严格空间移入较开放空间（目标新增公开分享或新增允许的外部发布目标）时，未携带 `confirm_egress_downgrade: true` 一律拦截并返回 `HTTP 409 Conflict`（`ERR_CROSS_SPACE_EGRESS_DOWNGRADE`），附带受影响节点总数与新增出站能力摘要；MCP 令牌若缺少双空间写权限及显式跨空间降级授权，一律返回 `HTTP 403 Forbidden`（`ERR_TOKEN_SCOPE_DENIED`）。移入后所有节点保持未分享、未发布默认态。
   - **跨空间移动无条件原子吊销全子树分享**：无论策略变化方向如何，只要待迁移节点或子树中存在 `active` / `suspended_by_policy` 状态的 `PublicShare`，预检必须提示确认并在迁移事务提交时**无条件原子置为 `revoked`（`revoke_reason = node_moved_space`）**，立即在公开网关返回 `HTTP 410 Gone`（各子模块统一服从此严格规则）。既有 `ExternalPublication` 仅保留历史元数据，后续再触发发布时严格按目标空间 `allowed_publish_targets` 校验。

### 4.3 乐观并发控制（OCC）、直写修订与零静默覆盖

面对「人类在浏览器编辑 + 多个 AI 代理并发通过 MCP 写入」的核心场景，所有修改 `Node` 正文或核心元数据的写接口（Web 自动保存/手动保存、REST `PUT/PATCH`、MCP `patch_node` / `periodic_append` / `publish_html_artifact`）均强制遵循以下并发契约：

- **成功路径**：仅当数据库当前 `Node.current_revision == expected_revision`（生命周期写操作校验 `NodeLifecycle.revision == expected_revision`）时，事务提交并原子递增版本号、追加不可变 `NodeRevision`；MCP 写操作同时支持 `idempotency_key` 防重放，并同步写入 `AgentActivity` 推送至右侧 Agent Inbox 与返回直达 Diff 深链接（`?diff=<rev>#<heading-slug>`）。
- **冲突路径**：若版本不匹配，服务端拒绝写入并返回 `HTTP 409 Conflict`（MCP 返回 `isError: true` 且附带最新修订上下文），**绝不允许静默覆盖（Last-Write-Wins）**：

```json
{
  "error": {
    "code": "ERR_REVISION_CONFLICT",
    "message": "Node has been modified since expected_revision 7.",
    "node_id": "01JQX7K8M9P2R4T6V8W0Y2Z4A6",
    "expected_revision": 7,
    "current_revision": 9,
    "resolution_hint": "Fetch latest node revision via get_node, merge changes against current content, and retry with expected_revision 9."
  }
}
```

### 4.4 纵深防御与安全威胁基线

1. **全部署拓扑强制认证与网关路由隔离**：
   - 无论部署于 `Profile A`、`Profile B` 还是 `Profile C`，主工作区 API 与 `/mcp` 端点均强制校验所有者会话或作用域 `McpToken`，禁止默认免密访问；`/mcp` 额外校验 `Origin` 白名单防 DNS 重绑定。
   - Public Share Gateway 仅挂载严格白名单路由（`/s/{key}`、`/s/{key}/auth`、`/s/{key}/raw`、`/s/{key}/assets/...`、`/s/{key}/artifact/...`、`/robots.txt`、`/healthz`），严禁暴露 `/api/*`、`/mcp`、`/login` 或主工作区 SPA。
2. **交互式 HTML 产物双层隔离红线与权威 CSP 契约**：
   - **独立无 Cookie 沙箱源红线**：`Profile B` / `Profile C` 强制通过独立无 Cookie 沙箱源加载产物；`Profile A` 本地部署优先绑定独立回环端口（不同 Origin）。**不可违背红线：严禁在与主工作区或分享网关同源的 `<iframe sandbox>` 上同时启用 `allow-scripts` 与 `allow-same-origin`**（单端口无独立沙箱源时，单文件强制 `srcdoc` 且禁用 `allow-same-origin`，多文件拒绝降级并提示配置独立沙箱源）。
   - **最小权限 `<iframe sandbox>`**：单文件产物限定 `sandbox="allow-scripts allow-downloads"`（禁 `allow-forms`）；多文件静态包仅在轨道 A 每会话随机泛域名子域（`https://s-<rand>.sandbox.example.net` 或本地 `*.sandbox.localhost`）下允许增加 `allow-same-origin`；全面禁用 `allow-forms`、`allow-top-navigation`、`allow-top-navigation-by-user-activation`、`allow-popups-to-escape-sandbox`、`allow-modals`、`allow-pointer-lock`。
   - **权威默认 `strict_offline` 内容安全策略（Content-Security-Policy, CSP）**：显式声明所有关键指令（杜绝 `script-src` 隐式继承 `data:`），并统一 `PRD-02` 与 `PRD-05` 的 `connect-src` 语义：
     - 通用基线指令：`default-src 'none'; script-src 'self' 'unsafe-inline' 'unsafe-eval' blob: 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline' data: blob:; img-src 'self' data: blob:; font-src 'self' data: blob:; media-src 'self' data: blob:; worker-src 'self' blob:; object-src 'none'; base-uri 'self'; form-action 'none'; frame-ancestors <configured-workspace-and-share-origins>;`
     - `connect-src` 分形态强制裁决：**单文件 HTML 产物**及轨道 B 无泛域名降级统一采用 `connect-src 'none'`；**多文件静态包**在轨道 A 每会话唯一随机无 Cookie 沙箱子域下采用 `connect-src 'self' data: blob:`（工作区及 M3 公开多文件分享均适用；严禁放行远程 `script-src https:`）。
     - 同步下发 `X-Content-Type-Options: nosniff` 与 `Referrer-Policy: no-referrer`。
3. **出站请求 SSRF 防护与外部回写校验（Webhook & S3-Compatible）**：
   - 保存配置及每次发起出站 HTTP 请求前，对 `PublishTarget.endpoint_url` 与 `S3-Compatible` 端点执行 DNS 解析后目标 IP 校验：默认阻断回环（`127.0.0.0/8`、`::1`）、私有网段（`10.0.0.0/8`、`172.16.0.0/12`、`192.168.0.0/16`、`fc00::/7`）、链路本地与云元数据地址（`169.254.0.0/16`、`fe80::/10`、重点拦截 `169.254.169.254`）及未指定/组播地址（`Profile A` 仅允许通过管理员环境变量显式白名单放行受信内网 S3 端点）。
   - 出站 HTTP 客户端默认禁用自动跟随 `3xx` 重定向（或逐跳重跑完整 SSRF 校验），严格限制超时与响应体读取上限（Webhook 响应体硬上限 `256 KiB`，脱敏日志截断 `2 KiB`）。
   - `ExternalPublication.remote_url` 落库前强制校验协议白名单，仅允许 `http://` 或 `https://`，阻断 `javascript:` / `data:` 导致的存储型跨站脚本（Cross-Site Scripting, XSS）。
4. **公开分享门禁防暴力破解与作用域 Cookie**：
   - 分享密码使用 `Argon2id`（恒定时间校验，密码长度 `6..128` 字节）；实施双维度限流（单 `(share_id, IP/子网)` 15 分钟失败 `10` 次锁定并返回 `HTTP 429` + `Retry-After`；单 `share_id` 全局 1 小时跨 IP 失败 `100` 次施加指数退避并告警所有者）。
   - 鉴权通过后签发 `__Secure-`（HTTPS 生产，Host-Only 无 `Domain`）/ `HttpOnly` / `Secure` / `SameSite=Lax` / 精确 `Path=/s/{key}` 作用域 Cookie（符合 RFC 6265bis；非 HTTPS `Profile A` 同时移除 `__Secure-` 前缀与 `Secure` 属性），内嵌 `password_version`（改密或清除密码立即作废旧 Cookie）；未鉴权门禁页严禁泄露真实文档标题、目录或资产路径。
5. **归档解压防穿越/炸弹与 `Local FS` 根目录白名单**：
   - 所有 HTML Artifact Bundle 与 Portable Workspace Bundle 导入在流式解压阶段强制阻断绝对路径、`..` 路径穿越、NUL/控制字符、符号链接/硬链接、大小写折叠冲突、超限文件数/目录深度/总解压字节数及异常压缩比（Zip Bomb：`> 100:1` 且解压超过 `10 MiB`）。
   - `Local FS` 同步目标路径必须位于管理员显式配置的 `BUDDE_ALLOWED_LOCAL_SYNC_ROOTS` 白名单内，并在 `EvalSymlinks` 解析后复核防符号链接逃逸。
6. **敏感凭据静态加密与零泄露**：
   - `McpToken` 创建时仅一次性展示明文，持久化仅存高熵散列；`PublishTarget` 密钥与 `SyncTarget` 凭据采用信封加密持久化；审计日志、Readable Mirror 与 Portable Workspace Bundle 导出严禁包含任何令牌、密码散列或敏感凭据。

### 4.5 删除与恢复跨模块级联契约（Deletion & Restoration Cascade Matrix）

| 触发操作 | `Node` / 树结构 | `PublicShare` | `NodeLifecycle` | `NodeLink` / `MediaBlob` | 外部发布与同步 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **节点软删除（级联整树 / 提升子节点）** | 置位 `deleted_at`（级联模式记录 `deleted_root_id`，提升模式将直接子节点挂回原父节点） | 原子永久吊销全部被删节点的 `active` / `suspended_by_policy` 分享（`revoke_reason = node_deleted`），网关立即返 `HTTP 410` | 保留数据库记录，但从 Pool / Active / Board / Archive 四视图与待复盘计数自动过滤 | `NodeLink` 标记目标已进入回收站；`MediaBlob` 保留引用（防误删回收） | 取消尚未发出的 `pending` 发布任务；向 Readable Mirror 发出删除同步事件 |
| **节点回收站恢复** | 清空 `deleted_at`（原父节点仍存在则归位，否则归位空间根） | **绝不自动复活**已吊销分享，需所有者显式重建 | 自动恢复在四视图与复盘提醒中的可见性 | 双向链接与嵌入卡片自动恢复解析 | 触发 Readable Mirror 增量补回 |
| **节点永久物理清除（Purge）** | 物理删除 `Node` 与全部 `NodeRevision` | 级联清除关联记录 | 级联删除 `NodeLifecycle`（保留必要脱敏审计摘要或按策略清理） | 指向该节点的 `NodeLink` 标记为 `purged`；释放 `MediaBlob` 引用进入 `7 天` 延迟 GC | 清理相关发布记录或归档日志 |
| **空间软删除（30 天冷静期）** | 禁止删除最后 1 个活跃空间；需精确输入空间名确认；置 `status = trashed` | 原子永久吊销该空间全部公开分享（立即 `HTTP 410`） | 随空间整体不可见，冷静期内数据保留 | 立即剥离所有 `McpToken` 对该空间的访问授权 | 取消全部未发出异步发布任务；冷静期恢复后旧分享保持吊销态；到期物理清除全空间数据与镜像目录 |

### 4.6 跨模块标准错误码注册表（Canonical Error Registry）

所有子模块（`PRD-01`–`PRD-06`）必须严格复用下表规范错误码（统一 `ERR_*` 前缀）与 HTTP 状态码映射，严禁在子模块中另造同义码或修改 HTTP 状态码：

| 规范错误码 | HTTP 状态码 | MCP 表现 | 触发场景与处理契约 |
| :--- | :---: | :--- | :--- |
| `ERR_UNAUTHORIZED` | `401` | `isError: true` | 缺少或无效的会话凭据 / Bearer 令牌。 |
| `ERR_TOKEN_REVOKED` | `401` | `isError: true` | API 令牌已被吊销或已过期（吊销后 `≤ 100ms` 生效）。 |
| `ERR_TOKEN_SCOPE_DENIED` | `403` | `isError: true` | 令牌未获目标 Space 授权、缺少所需能力，或缺少跨空间边界降级授权。 |
| `ERR_SPACE_EGRESS_FORBIDDEN` | `403` | `isError: true` | 违反目标 Space 的 `egress_policy`（`detail_code`: `public_share_disabled` / `raw_download_disabled`）。 |
| `ERR_PUBLISH_TARGET_NOT_ALLOWED` | `403` | `isError: true` | 目标 `target_id` 不在空间 `allowed_publish_targets` 白名单或目标已禁用。 |
| `ERR_SPACE_MODULE_DISABLED` | `403` | `isError: true` | 目标 Space 的 `enabled_modules.lifecycle == false` 时尝试执行生命周期操作（`PRD-01`/`PRD-03` 统一为 `403`）。 |
| `ERR_SPACE_ARCHIVED_READONLY` | `403` | `isError: true` | 尝试对已归档（`archived`）空间执行任何写操作。 |
| `ERR_REVISION_CONFLICT` | `409` | `isError: true` | 写入携带的 `expected_revision` 落后于服务端最新版本（`Node.current_revision` 或 `NodeLifecycle.revision`）。 |
| `ERR_NODE_CYCLE_DETECTED` | `409` | `isError: true` | 节点移动导致自引用或祖先移入自身后代拓扑环路（全局统一 `409 Conflict`）。 |
| `ERR_CROSS_SPACE_EGRESS_DOWNGRADE` | `409` | `isError: true` | 跨空间移动导致出站边界降级且未携带 `confirm_egress_downgrade: true`。 |
| `ERR_ACTIVE_SHARES_EXIST` | `409` | `isError: true` | 关闭空间公开分享或跨空间移动涉及存量活跃分享且未携带显式确认/级联策略。 |
| `ERR_PUBLISH_IN_PROGRESS` | `409` | `isError: true` | 同一 `(node_id, target_id)` 存在在途 `pending` 发布任务。 |
| `ERR_SHARE_GONE` | `410` | N/A（分享网关） | 分享链接已撤销、已过期、已暂停或所属空间关闭公开分享；响应必须携带 `Cache-Control: no-store` 且不泄露具体失效原因。 |
| `ERR_PAYLOAD_TOO_LARGE` | `413` | `isError: true` | 请求体、HTML 产物包或导入包超过体积/条目上限。 |
| `ERR_CROSS_SPACE_PARENT_FORBIDDEN` | `422` | `isError: true` | 指定的 `parent_id` 与当前节点不属于同一 `space_id`。 |
| `ERR_NODE_MAX_DEPTH_EXCEEDED` | `422` | `isError: true` | 节点创建或子树移动后嵌套深度超过 `MAX_TREE_DEPTH = 32`。 |
| `ERR_INVALID_LIFECYCLE_TRANSITION` | `422` | `isError: true` | 非法生命周期状态迁移或 `stage_id` 与 `item_type_id` 不匹配。 |
| `ERR_VALIDATION_FAILED` | `422` | `isError: true` | 参数非法、缺少空间要求的分享密码、TTL 超上限、归档路径穿越/Zip Bomb 或非法 `remote_url` 协议。 |
| `ERR_RATE_LIMITED` | `429` | `isError: true` | 触发 MCP 令牌/IP 限流或分享密码防爆破锁定，响应必须附带 `Retry-After`。 |

---

## 5. 收敛信息架构总览（Converged Information Architecture）

Budde Workspace 采用高信息密度、低视觉噪点的收敛桌面级布局（详细设计令牌、组件度量与动效规范将在架构设计阶段的 `DESIGN.md` 与 `docs/design/02–04` 中落地），确保用户长时间沉浸写作、查阅递归文档树与处理 AI 审阅任务时不产生界面疲劳。

### 5.1 视觉基线与语义主题契约

- **默认基调**：采用**精密日光色板（Precision Daylight Palette）**作为默认浅色基线——以柔和冷中性灰作为画布与侧边栏结构区分，纯白纸面承载文档编辑区，高可读深炭黑作为正文墨色，克制单一主题蓝色仅用于当前激活态与核心主操作。
- **语义令牌强制绑定**：全站组件禁止硬编码色值，严格消费 [`DESIGN.md`](../../DESIGN.md) 定义的语义令牌（`--bg-canvas`、`--bg-panel`、`--bg-dock`、`--text-1`、`--border`、`--border-control`、`--accent`、`--focus-ring`），为深色与未来多主题无缝切换提供统一契约。
- **收敛布局与职责对齐（以 `DESIGN-03` 为权威）**：桌面端固定垂直外框严格锁定 `40 + 38 + 26 = 104px`（不叠加固定 `34px` 生命周期二层栏；纯文档额外高度恒为 `0px`）；**左侧 `42px` 导轨**承载跨空间全局入口（文档树开关、开始、**全局 Agent Inbox**、按空间开关显隐的推进管理、外观切换、设置）；**空间切换器**位于 `248px` 左面板头部；**右侧 `42px` 导轨 + v1 固定 `288px` 检视面板（默认关闭）**按需承载当前文档的大纲、批注与审阅上下文、修订历史、分享/发布（M3）、属性反链与产物文件树。

### 5.2 桌面端收敛空间几何结构

主工作区采用**对称双侧 `42px` 停靠导轨 + `248px` 单空间聚焦递归树 + `40px` 多文档标签栏 + `38px` 紧凑文档顶栏 + 条件 `34px` 文档内生命周期属性栏 + `288px` 按需右侧检视面板 + `26px` 底部状态栏**的收敛布局：

```text
+------+----------------+-----------------------------------------------+------------------+------+
| Left |                |  [Tab 1] [Tab 2 *] [Tab 3]  [+]   (40px)      |                  |Right |
| Rail |  Space Tree    +-----------------------------------------------+  Inspector Dock  | Rail |
| 42px |  (248px)       |  Breadcrumb  |  Edit | Split | Source  (38px) |  (288px, toggle) | 42px |
|      |                +-----------------------------------------------+                  |      |
| Spc1 |  [Space Title] |  [Optional 34px Lifecycle Bar; 0px pure doc]  |  - Agent Inbox   | Inbx |
| Spc2 |  > Doc A       +-----------------------------------------------+  - Outline       | Out  |
| ---- |    - Subdoc A1 |                                               |  - Backlinks     | Link |
| Tree |    - Subdoc A2 |            Document / Artifact                |  - Comments/Diff | Diff |
| Life*|  > Report.html |            Main Canvas                        |  - Share/Publish | Shr  |
| Srch |    - Notes     |            (Markdown / Split / Source         |  - Revisions     | Hist |
| Shr* |                |             or Sandboxed HTML Artifact)       |  - Bundle Files  | File |
| ---- |                |                                               |                  |      |
| Trsh |                |                                               |                  |      |
| Sett |                |                                               |                  |      |
+------+----------------+-----------------------------------------------+------------------+------+
| Status Bar (26px): Space Egress Badge | Rev #7 · Saved | Sync: Healthy | Words: 1,420           |
+-------------------------------------------------------------------------------------------------+
(* 注: Life 入口仅当当前空间 enabled_modules.lifecycle=true 时显示; Shr 入口按空间出站策略显隐)
```

#### 功能区尺寸、导轨槽位与职责规范（全局唯一裁决）

| 区域 | 基准尺寸（桌面端） | 折叠/切换行为 | 核心职责与固定槽位 |
| :--- | :--- | :--- | :--- |
| **左侧导轨（Left Dock Rail）** | 固定宽 `42px` | 常驻 | 顶部：**空间切换器**（图标 + 信任域徽标）；中段：**文档树开关**、**生命周期统一入口**（内部切换 `Pool / Active / Board / Archive` 四视图，仅空间 `enabled_modules.lifecycle == true` 时显示）、**全局搜索（`Cmd/Ctrl+K`）**、**分享与发布管理中心**；底部：**回收站**、**系统设置**。 |
| **左栏单空间递归文档树（Focused Space Tree）** | 默认宽 `248px`（支持拖拽微调 `200px–360px`） | 快捷键一键收起为专注写作模式 | 顶部展示当前空间标题、出站策略徽标与新建根文档/HTML 产物入口；主体以单空间聚焦展示无限递归文档树（缩进 6 层封顶 + 支持「聚焦此子树」），区分 Markdown、`note_card` 与 HTML 产物图标，支持就地新建子节点与 `25%/50%/25%` 拖放重组。 |
| **多文档标签栏（Multi-Document Tab Bar）** | 固定高 `40px` | 常驻于主编辑区顶部 | 多文档并行打开、预览/常驻态、未保存状态点、跨空间色点标识、固定标签（Pin）与工作区会话标签恢复。 |
| **紧凑文档工具栏（Compact Doc Bar）** | 固定高 `38px` | 随当前活动节点类型动态适配 | 左侧展示祖先面包屑路径（点击跳父文档）；右侧展示内容模式分段控件（Markdown 为 `Edit \| Split \| Source`；单文件 HTML 产物为 `Preview \| Split \| Source`；多文件 HTML 产物包为 `Preview \| Files & Source`）、快捷纳入生命周期入口（按空间开关显隐）与分享入口。 |
| **条件文档内生命周期属性栏（In-Doc Lifecycle Bar）** | `34px`（仅已纳入节点） / **`0px`（纯文档零渲染）** | 纯文档或未开启生命周期空间完全不渲染 | 紧贴 `38px` 工具栏下方，单行展示当前节点类型、状态与阶段切换、置顶、复盘倒计时/超期提示及一键「已复盘」按钮。 |
| **按需右侧检视面板（On-Demand Right Inspector）+ 右侧导轨（Right Dock Rail）** | 右侧导轨固定宽 `42px`；展开面板默认宽 `288px` | **默认收起**，点击右侧导轨图标按需展开 | 对称于左侧导轨，固定承载：**Agent Inbox**（带未审红点计数，紧邻 `288px` 审阅面板直接查看 AI 修订 Diff 与高敏出站审批卡片）、**文档大纲（Outline）**、**反向链接（Backlinks）**、**评论与 Diff（Comments）**、**分享与外部发布（Share & Publish；无可用目标时整块隐藏外部发布区）**、**修订历史（Revisions）**及多文件产物清单。 |
| **底部状态栏（Bottom Status Bar）** | 固定高 `26px` | 常驻 | 克制展示四组确定性信息：当前空间出站策略徽标（如 `Strict Private` / `Share Enabled`）、当前文档版本号与实时保存/连接状态（`Rev #7 · Saved`）、存储同步健康指示（`Sync: Healthy`）及字数统计（`Words`）；不常驻无确定语义的 MCP 会话计数，AI 协同提醒统一收敛至右侧 `42px` 导轨 Agent Inbox 角标。 |

### 5.3 响应式与渐进式网页应用（PWA）适配原则

- **平板与窄屏（`< 1024px`）**：左栏文档树与右侧检视面板自动转为覆层抽屉（Overlay Drawer），保证主阅读/编辑画布始终拥有充裕有效宽度；保留双侧精简入口与顶部多标签滑动切换。
- **移动端（`< 768px`）**：底部单栏主导航承载「文档树 / 当前文档 / 生命周期（按空间开关显隐） / Agent Inbox」，支持快速文字捕获与批注审查，并提供基础 PWA 离线缓存只读查阅能力。

---

## 6. 公共产品路线图与定量验收标准（M1–M4 Roadmap）

### 6.1 全局唯一里程碑交付矩阵（Authoritative Milestone Matrix）

本表为全仓库**唯一权威里程碑交付口径**（各子模块文档 `PRD-01`–`PRD-06` 的里程碑映射表必须严格对齐本矩阵，不得自行跨里程碑提前或延后核心门禁）：

| 里程碑 | 阶段名称 | 核心交付范围（严格边界） | 承接子模块 PRD |
| :--- | :--- | :--- | :--- |
| **M1** | **文档核心能力（Document-First Core）** | Space 信任域与预设策略、递归 `parent_id` 文档树（`MAX_TREE_DEPTH = 32`、Base62 分数索引、空间顾问锁防成环）、不可变 `ULID` 双向链接、中英文全文检索、收敛对称多标签工作台、三模式字节级无损 Markdown 编辑器、空间隔离媒体去重与延迟 GC、单/多文件交互式 HTML 产物与严格 CSP 沙箱隔离、`NodeRevision` 乐观并发基线。 | `PRD-01`（全部）、`PRD-02`（全部） |
| **M2** | **AI 原生协作与正交生命周期（AI-Native & Lifecycle）** | 可选 `1:0..1` `NodeLifecycle`（规范化 `ItemType` / `LifecycleStage`、五态状态机、复盘节律、Pool/Active/Board/Archive 四视图、文档内 `34px` 紧凑栏、`note_card -> document` 原位生长与安全阶段迁移）；原生 Streamable HTTP `MCP Server`、空间作用域 `McpToken`、限流与 `McpAuditLog`、只读/写入/生命周期 MCP 工具（`patch_node`、`periodic_append`、`publish_html_artifact` 等直写不可变修订）、右侧导轨 Agent Inbox、稳定深链接、行内评论、行级 Diff 审阅与一键非破坏性回滚。 | `PRD-03`（全部）、`PRD-04`（核心 MCP 与审阅闭环；MCP 外发工具随 M3 启用） |
| **M3** | **受控分享与通用外发（Controlled Egress & Publishing）** | `EgressPolicyGuard` 全通道强制校验与跨空间移动安全防线（降级确认 + 无条件原子吊销全子树分享）；独立只读 Public Share Gateway（单节点实时视图、密码防爆破与作用域 Cookie、有效期与即时 `HTTP 410` 零缓存残留撤销）；声明式 `PublishTarget` Webhook/HTTP SPI（SSRF 防护、`HMAC-SHA256`、短时签名资产链接、异步重试与 `ExternalPublication` 状态回写）；启用 MCP 受控外发工具（`create_share_link` / `revoke_share_link` / `trigger_publish_target`）与 `EgressApproval` 审批门禁。 | `PRD-05`（全部）、`PRD-04`（MCP 受控外发工具与审批门禁） |
| **M4** | **零锁定同步与开放迁移（Zero Lock-In & Portability）** | `Storage / Sync SPI`（`S3-Compatible` 与 `Local FS` 根目录白名单驱动）；异步去抖 + ETag/SHA-256 对账的 `Readable Mirror`；可选客户端加密的 `Full Snapshot` 备份与离线恢复验证；`Portable Workspace Bundle v1.0` 导出规范与通用导入流程（含 `portable_bundle` 与标准 Markdown 目录导入、强制 Dry-Run 预检、恶意归档拦截、批次幂等提交与一键批次撤回）。 | `PRD-06`（全部） |

### 6.2 各里程碑定量验收标准（Acceptance Criteria）

#### M1：文档核心能力验收标准

- **AC-M1-01（递归文档树、并发防环与深度护栏）**：
  - **Given** 同一 Space 内已创建 5 层嵌套文档节点（含 Markdown 与 HTML Artifact 互为父子），
  - **When** 将顶层祖先节点拖拽移动到其自身后代下、并发执行「A 移入 B」与「B 移入 A」、跨 Space 指定父节点，或尝试构造第 33 层嵌套，
  - **Then** 环路操作 100% 返回 `HTTP 409 Conflict`（`ERR_NODE_CYCLE_DETECTED`），跨空间父节点与超深嵌套返回 `HTTP 422 Unprocessable Entity`（`ERR_CROSS_SPACE_PARENT_FORBIDDEN` / `ERR_NODE_MAX_DEPTH_EXCEEDED`），树结构与 Base62 `sort_order` 零损坏。
- **AC-M1-02（三模式字节级无损往返与最小差异编辑）**：
  - **Given** 包含 YAML Frontmatter（含未知自定义字段与注释）、GFM 表格、嵌套任务列表、Mermaid 图表、KaTeX 公式、原始 `<details>` HTML 块及 `[[ULID|标题]]` 双向链接的基准测试集（不少于 20 篇复合文档），
  - **When** ① 连续切换 `Edit → Split → Source → Edit → Source` 共 10 次且不做编辑；② 在 `Edit` 模式仅修改 1 个段落文字与 1 个任务勾选框并保存，
  - **Then** ① 零脏状态、零自动保存且全文 `SHA-256` 与原始文本 100% 字节级一致；② 文本 Diff 严格仅包含被修改行，未触及块与 Frontmatter 零格式漂移。
- **AC-M1-03（HTML 产物双层隔离、防逃逸与恶意包拦截）**：
  - **Given** ① 一个尝试读取 `window.parent.document.cookie`、访问主域 `localStorage`、向外部主机发起 `fetch()` 及改写 `top.location` 的恶意 HTML 产物；② 包含 `../evil.js` 路径穿越、符号链接及 `300 MiB` 高压缩比 Zip Bomb 的 3 个恶意 ZIP 包，
  - **When** 在工作台内加载测试产物并分别上传恶意 ZIP 包，以及验证 `Profile A` 单端口无独立沙箱源降级模式，
  - **Then** 全部越权脚本行为被独立沙箱源、`<iframe sandbox>` 与默认 `strict_offline` CSP 100% 拦截；`Profile A` 同源场景绝不出现 `allow-scripts` 与 `allow-same-origin` 共存；3 个恶意 ZIP 包在流式解压阶段全部被原子拒绝，数据库与磁盘零残留。
- **AC-M1-04（大规模检索性能基线与乐观并发控制）**：
  - **Given** 单实例自托管 PostgreSQL 16+ 环境中装载 `50,000` 篇中英文混合文档（单篇均长 `2–5 KiB`，含多层级嵌套树），在 `10` 并发检索负载下，
  - **When** 执行全文检索、展开任意树分支节点，以及提交过时 `expected_revision` 的并发写入，
  - **Then** 全文检索 P95 响应时间 `≤ 150ms`，树节点懒加载展开 P95 渲染时间 `≤ 50ms`，过时版本写入 `100%` 返回 `HTTP 409 Conflict`（`ERR_REVISION_CONFLICT`）且无静默覆盖。

#### M2：AI 原生协作与正交生命周期验收标准

- **AC-M2-01（纯文档零污染、空间开关可逆与原位生长）**：
  - **Given** 在开启生命周期的 Space 中新建普通 Markdown 文档 `D1`，并在 Pool 视图快速捕获轻量卡片 `C1`（`presentation_mode = note_card`），
  - **When** ① 检查 `D1` 的数据库 `node_lifecycles` 表与文档区；② 将 `C1` 展开为正式文档并挂载 3 篇子文档、推进至 `active` 并校验待复盘到期；③ 关闭空间 `enabled_modules.lifecycle = false` 后再重新开启，
  - **Then** ① `D1` 无 `node_lifecycles` 记录且文档内属性栏为 `0px`；② `C1` 全程 `Node.id`（ULID）不变、自动升格为 `presentation_mode = document` 且反向链接完整保留；③ 关闭期间生命周期写请求返回 `HTTP 403`（`ERR_SPACE_MODULE_DISABLED`），重开后原配置与全部 `NodeLifecycle` 状态 100% 恢复。
- **AC-M2-02（MCP 空间作用域隔离、即时吊销与限流审计）**：
  - **Given** 签发一枚仅限 `Space A` 只读与写入（`read`, `write`）且 `restricted` 限流档位的 `McpToken`，
  - **When** 外部 MCP 客户端尝试读取 `Space B`、触发 `Space A` 生命周期写入、超出写限流阈值，以及在所有者一键吊销该令牌 `100ms` 后再次调用，
  - **Then** 跨空间与越权调用 100% 返回 `ERR_TOKEN_SCOPE_DENIED`，超限返回 `HTTP 429`（`ERR_RATE_LIMITED` + `Retry-After`），吊销后立即返回 `HTTP 401`（`ERR_TOKEN_REVOKED`），所有尝试均写入脱敏 `McpAuditLog`。
- **AC-M2-03（分节补丁直写修订、周期追加、Agent Inbox 审阅与一键回滚）**：
  - **Given** 文档当前处于 `revision = 7`，
  - **When** AI 代理依次通过 MCP 携带 `expected_revision` 与 `idempotency_key` 调用 `patch_node` 与 3 次 `periodic_append`（随后重放相同 `idempotency_key`），接着所有者在右侧导轨 Agent Inbox 查看行级 Diff、发表行内评论并点击「一键回滚」；同时并发提交一份基于 `expected_revision = 7` 的过期补丁，
  - **Then** 有效写入原子递增修订号至 `11`、未触及章节字节级不变并返回可直达的 `?diff=<rev>#<slug>` 深链接；重放相同幂等键不重复递增修订；一键回滚以非破坏性方式追加 `revision = 12` 还原目标内容；过期补丁 100% 触发 `HTTP 409`（`ERR_REVISION_CONFLICT`），零静默覆盖。

#### M3：受控分享与通用外发验收标准

- **AC-M3-01（跨通道出站策略一致性、MCP 审批门禁与跨空间移动防线）**：
  - **Given** `Space A`（`allow_public_share = false`）与 `Space B`（`allow_public_share = true`、`require_human_approval_for_mcp_egress = true`），
  - **When** ① 经 Web UI / REST API / MCP 尝试分享 `Space A` 文档；② 经 MCP 尝试分享 `Space B` 文档；③ 将 `Space A` 子树拖入 `Space B`；④ 将 `Space B` 含活跃分享的子树移入另一空间，
  - **Then** ① 三端 100% 拦截（REST 与 MCP 均返回 `ERR_SPACE_EGRESS_FORBIDDEN`）；② MCP 返回 `pending_approval` 并在右侧 Agent Inbox 生成待审批卡片；③ 未确认的边界降级返回 `HTTP 409`（`ERR_CROSS_SPACE_EGRESS_DOWNGRADE`）；④ 跨空间移动提交后，原活跃分享 100% 原子吊销并在分享网关返回 `HTTP 410 Gone`。
- **AC-M3-02（只读分享零缓存残留撤销、到期即时 410、无复活与防爆破）**：
  - **Given** 一条已开启密码保护的活跃 `PublicShare`（指向单文档或交互式 HTML 产物）且刚刚被访客成功打开（`HTTP 200`），
  - **When** ① 同一来源 IP 连续提交 10 次错误密码；② 改密后使用旧 Cookie 访问；③ 所有者撤销该分享、或等待链接到期、或关闭空间 `allow_public_share` 后在 `1s` 内再次请求同一 URL 与 HTML 产物资源 URL；④ 重新开启空间 `allow_public_share = true`，
  - **Then** ① 第 10 次失败立即触发 `HTTP 429` + `Retry-After`；② 旧 Cookie 立即失效回退密码门禁页且门禁页零文档标题泄露；③ 撤销/到期/策略关闭三类场景均在 `1s` 内统一返回 `HTTP 410 Gone` + `Cache-Control: no-store`（零缓存残留、零失效原因侧信道）；④ 重开策略后已暂停/吊销链接保持不可访问，绝不自动复活。
- **AC-M3-03（通用 Publish Target SPI 可靠投递与 SSRF / 存储型 XSS 防护）**：
  - **Given** 配置合法本地 Mock Webhook 接收端（首次返回 `HTTP 503`，第二次返回 `HTTP 200`）并加入空间白名单，
  - **When** ① 触发发布并观察重试与回写；② 尝试保存或投递指向 `127.0.0.1`、`169.254.169.254` 或 `302` 跳转至内网 IP 的 Webhook；③ 接收端在 `200` 响应中回写 `remote_url: "javascript:alert(1)"`，
  - **Then** ① 重试复用同一 `idempotency_key` 与有效 `HMAC-SHA256` 签名最终成功落库 `sync_status = synced`；② 所有私网/元数据/重定向 SSRF 尝试均被服务端拦截失败；③ 非法协议 `remote_url` 被服务端拒收且不落库。

#### M4：零锁定同步与开放迁移验收标准

- **AC-M4-01（Readable Mirror 明文可读性与 `Local FS` 白名单防逃逸）**：
  - **Given** 配置 `Local FS`（位于 `BUDDE_ALLOWED_LOCAL_SYNC_ROOTS` 内）与 `S3-Compatible` 同步目标并启用可读镜像，
  - **When** ① 在工作区创建含父子嵌套的 Markdown 与 HTML 产物、上传图片并重命名节点；② 尝试将 `Local FS` 目标配置至白名单外路径或经由符号链接指向白名单外目录，
  - **Then** ① 同步在 `≤ 60s` 内输出规范叶/分支目录树（`index.md` / `.md`）、含 `ulid` 的 YAML Frontmatter（纯文档零 `lifecycle` 字段）及相对 `assets/`，离线通用编辑器 100% 可读；② 越权路径与符号链接逃逸尝试 100% 被服务端拒绝。
- **AC-M4-02（全量加密快照离线解密与恢复完整性）**：
  - **Given** 触发一次开启客户端加密（`age` 公钥模式，唯一加密选项；不加密为 `none`）的 Full Snapshot 备份，
  - **When** 在全新的空 PostgreSQL 16+ 实例与空对象存储目录执行离线解密与全量恢复流程，
  - **Then** Space、Node 递归树、全部 `NodeRevision` 历史、`ItemType`/`LifecycleStage`/`NodeLifecycle`、`MediaBlob` 与双向链接恢复一致率达到 `100%`（通过清单校验和与实体/版本计数核对验证）。
- **AC-M4-03（Bundle 预检演练、恶意归档拦截与批次幂等回滚）**：
  - **Given** ① 一个包含 `500` 篇文档、嵌套目录、相对图片与 `workspace.manifest.json` 的合法 `Portable Workspace Bundle`；② 包含 `../` 路径穿越、符号链接及高压缩比 Zip Bomb 的恶意导入包，
  - **When** 对合法包依次执行 Dry-Run 预检 → 正式导入 → 重复提交同一批次 → 一键批次撤回，并对恶意包执行 Dry-Run 预检，
  - **Then** Dry-Run 零业务库写入并准确输出新增/冲突/断链/缺失资产报告；重复提交幂等无重复节点；一键批次撤回精确恢复至导入前状态（含新建节点清除与孤儿资产安全回收）；所有恶意包在 Dry-Run 阶段即被原子拦截且零持久化残留。

---

## 7. 子模块需求文档索引

本总体需求文档（`PRD-00`）定义了全局架构不变量、唯一规范契约字典、安全威胁基线与 `M1–M4` 权威里程碑门禁；各垂直模块的详细用例、状态机、接口契约与异常边界矩阵由以下六份子模块需求文档承接（如子模块中存在历史命名差异，一律以本文件为准并同步收敛）：

| 文档编号 | 文档链接 | 核心覆盖范围 | 对应里程碑 |
| :--- | :--- | :--- | :--- |
| **PRD-01** | [`01-workspace-and-node-core.md`](./01-workspace-and-node-core.md) | Space 信任域、递归 `parent_id` 文档树（Base62 分数索引与顾问锁防成环）、不可变 `ULID` 双向链接、多标签工作台、全文检索与乐观并发控制。 | `M1` |
| **PRD-02** | [`02-dual-mode-editor-and-artifacts.md`](./02-dual-mode-editor-and-artifacts.md) | `Edit \| Split \| Source` 三模式字节级无损 Markdown 编辑器、空间隔离媒体去重与 GC、单/多文件交互式 HTML 产物与严格 CSP 沙箱。 | `M1` |
| **PRD-03** | [`03-lifecycle-management.md`](./03-lifecycle-management.md) | 可选 `1:0..1` `NodeLifecycle`（规范化 `ItemType` / `LifecycleStage`）、五态状态机与复盘节律、Pool / Active / Board / Archive 四视图、`note_card` 原位生长与安全阶段迁移。 | `M2` |
| **PRD-04** | [`04-ai-native-and-mcp.md`](./04-ai-native-and-mcp.md) | Streamable HTTP `MCP Server` 工具契约、空间作用域 `McpToken`、分节补丁与周期追加直写修订、右侧导轨 Agent Inbox、稳定深链接与行级 Diff / 评论 / 一键回滚闭环（受控外发工具随 M3 启用）。 | `M2`（核心） / `M3`（外发工具） |
| **PRD-05** | [`05-sharing-and-external-publishing.md`](./05-sharing-and-external-publishing.md) | 空间 `egress_policy` 全通道强制校验、独立单节点只读公开分享网关（`PublicShare`、密码防爆破与即时 `HTTP 410` 撤销）、声明式 `PublishTarget` Webhook/HTTP SPI 与 `ExternalPublication`。 | `M3` |
| **PRD-06** | [`06-storage-sync-and-portability.md`](./06-storage-sync-and-portability.md) | `Storage / Sync SPI`（`S3-Compatible` 与 `Local FS` 白名单）、Readable Mirror 镜像规则、可选加密 Full Snapshot 备份恢复、`Portable Workspace Bundle v1.0` 与强制 Dry-Run 批次幂等导入/回滚。 | `M4` |

### 关联工程与设计规范（基线定稿）

- 视觉设计令牌与组件度量基线：[`DESIGN.md`](../../DESIGN.md)
- 系统架构与部署拓扑（`Profile A/B/C`）：[`docs/design/01-system-architecture.md`](../design/01-system-architecture.md)
- UI/UX 交互与无障碍规范：[`docs/design/02-ui-ux-and-interaction.md`](../design/02-ui-ux-and-interaction.md)
- 对称双导轨布局几何规范：[`docs/design/03-layout-specification.md`](../design/03-layout-specification.md)
- 动效规范：[`docs/design/04-motion-design.md`](../design/04-motion-design.md)
- 后端与前端技术规格说明书：[`docs/design/05-backend-technical-spec.md`](../design/05-backend-technical-spec.md)、[`docs/design/06-frontend-technical-spec.md`](../design/06-frontend-technical-spec.md)
- M1 OpenAPI 权威契约：[`api/openapi.yaml`](../../api/openapi.yaml)

> **跨文档收口备忘**：轻捕获卡片形态唯一归属 `L1` `NodeLifecycle.entry_presentation`（`L0 nodes` 无 `presentation_mode`）；M2 包含分级写入提案队列 `AgentProposal`；M3 `ExternalPublication` 采用正交双态 `remote_state × delivery_state`；GC 保护集合统一为 `R1–R5`。
