# 板块五：独立公开分享网关与外部发布契约 PRD

> **文档编号**：`PRD-05`  
> **所属产品**：Budde Workspace  
> **架构分层**：`L1`（空间出站策略与独立只读公开分享网关） / `L2`（声明式外部发布目标 SPI）  
> **状态**：设计基线（Design Baseline — 已完成对抗评审收敛）  
> **关联文档**：
> - [`00-master-prd.md`](./00-master-prd.md)（总纲、`L0–L2` 架构边界、统一实体与跨模块错误码）
> - [`01-workspace-and-node-core.md`](./01-workspace-and-node-core.md)（空间信任域、不可变 `ULID`、递归文档树与空间状态机）
> - [`02-dual-mode-editor-and-artifacts.md`](./02-dual-mode-editor-and-artifacts.md)（无损 Markdown 编辑、`MediaBlob`/`NodeAssetRef` 去重与 `HtmlArtifactBundle` 沙箱）
> - [`03-lifecycle-management.md`](./03-lifecycle-management.md)（正交 `1:0..1` 生命周期模型）
> - [`04-ai-native-and-mcp.md`](./04-ai-native-and-mcp.md)（Streamable HTTP MCP 协议、空间作用域令牌与 Agent Inbox）
> - [`06-storage-sync-and-portability.md`](./06-storage-sync-and-portability.md)（存储同步与可移植工作区包安全策略重置）

---

## 1. 文档定位、设计目标与核心边界

### 1.1 问题背景与产品目标

自托管个人知识工作区在对外分发内容时，通常面临三类结构性矛盾：

1. **安全域混叠**：将公开只读阅读页与私有工作区应用部署在同一认证上下文或路由空间中，一旦出现路由误配、前端脚本漏洞或缓存残留，可能泄露工作区会话或私有节点元数据。
2. **多入口策略漂移**：当工作区同时提供 Web UI、HTTP API 与模型上下文协议（Model Context Protocol，简称 MCP）三种操作入口时，若外发控制仅停留在界面按钮禁用层面，外部脚本或人工智能代理（AI Agent）仍可绕过限制将私密空间文档暴露至公网。
3. **生态耦合膨胀**：在核心代码库中硬编码特定博客平台、内容管理系统（Content Management System，简称 CMS）或私有发布服务的 SDK，会污染核心领域模型并破坏开源产品的通用性。

本模块建立一套**默认封闭（Fail-Closed）、隔离彻底、零厂商耦合**的内容出站体系，包含三大核心能力：

- **空间出站策略强拦截（Space Egress Policy Hard Enforcement）**：以空间（`Space`）为独立信任边界，在服务端以单一事实来源（Single Source of Truth，简称 SSOT）对公开分享与外部发布实施强校验，并在 Web UI、HTTP API 与 MCP 三端保持完全一致的裁决与错误码契约。
- **独立只读公开分享网关（Isolated Read-Only Public Share Gateway）**：以独立源（Origin）或完全隔离的路由边界承载公开只读阅读与沙箱化交互式 HTML 产物（HTML Artifact）渲染，提供高熵随机短码、可选自定义别名、密码保护、有效期控制、受控单节点/子树与实时/固定版本模式以及即时 `HTTP 410 Gone`（`≤ 1s`）吊销能力。
- **声明式外部发布目标服务提供者接口（Declarative Webhook / HTTP Publish Target SPI）**：通过标准化的出站网络回调（Webhook）JSON 契约、签名防重放、拨号期服务端请求伪造（Server-Side Request Forgery，简称 SSRF）防护、短时签名媒体资产清单与正交状态回写协议（`ExternalPublication`），将 Budde Workspace 与任意外部站点、静态站构建流或发布适配器解耦。

### 1.2 核心领域不变量与架构约束

本模块的所有设计严格遵守以下不可违背的领域不变量：

1. **文档优先与递归嵌套隔离（Document-First Core，`L0`）**：
   - 每个内容节点（`Node`）拥有不可变通用唯一按时间排序标识符（Universally Unique Lexicographically Sortable Identifier，简称 `ULID`），并支持通过 `parent_id` 实现任意深度的文档嵌套（任意 Markdown 文档或 HTML Artifact 均可挂载子文档，不存在纯文件夹容器）。
   - 公开分享默认严格限定于**单节点实时视图**（`scope_mode = single_node`、`snapshot_mode = live`），严禁在未显式授权的情况下向外部暴露父节点路径、兄弟节点列表或子文档树元数据；仅当空间策略显式开启 `allow_share_subtree = true` 且创建者主动选择 `scope_mode = subtree` 时，方可向只读网关暴露该节点及其同空间活跃后代构成的受限子树（仍绝不泄露祖先链与外部兄弟节点）。
2. **纯文档零干扰（Orthogonal Separation，`L0/L1`）**：
   - 分享记录（`ShareLink`，表名 `share_links`）与外部发布记录（`ExternalPublication`，表名 `external_publications`）作为独立关联实体存在，绝不向纯文档正文、YAML Frontmatter 或 `nodes` 核心表侵入外部平台私有字段。
   - 正交生命周期状态（`NodeLifecycle`，`1:0..1`）属于工作区内部管理视图，公开分享网关与外部发布默认载荷均**不得泄露**任何生命周期阶段、看板泳道或 Agent 审阅批注信息。
3. **零特定环境耦合（`L0–L2` Purity）**：
   - 数据库结构、API 契约、事件载荷与前端界面中不得出现任何私有主机环境、个人域名、特定托管商、特定博客程序或专有笔记格式的硬编码适配。
4. **界面布局基线一致（UI Layout Baseline）**：
   - 遵循飞书级精密日光语义主题令牌（支持多主题切换）与收敛桌面几何基线：节点级分享与发布操作收敛于按需展开的 `288px` 右侧停靠面板（通过对称 `42px` 右侧停靠栏或 `38px` 紧凑文档顶栏触发），不挤占 `42px` 左侧停靠栏、`248px` 单空间递归文档树、`40px` 多文档标签栏与 `26px` 底部状态栏。
   - 当工作区无已启用发布目标或当前空间未放行任何发布目标时，界面完全隐藏外部发布相关入口。
5. **多部署形态兼容与域名隔离硬约束（Deployment Profiles Alignment）**：
   - `Profile A（Local/Private）`：工作区仅运行于本地或私有网络；允许在策略放行空间内创建分享记录，若未配置 `share_public_base_url`，界面明确提示所生成链接仅在可达网络内有效；外部发布如涉及本地资产且未配置资产公网基地址则在预检阶段显式拦截提示。
   - `Profile B（Split-Origin Share Gateway，推荐生产形态）`：工作区主域（如 `app.example.com`）、公开分享网关域（如 `share.example.com`）与 HTML Artifact 沙箱域（如 `sandbox.example.com` 或独立根域 `artifacts-sandbox.example.net`）采用**严格互无父子关系的独立源/并列域**隔离部署。**禁止将沙箱域部署为分享网关域或工作区主域的子域（例如严禁 `sandbox.share.example.com`）**，从根源阻断跨子域 Cookie 投毒（Cookie Tossing）；服务端启动与配置校验强制拒绝存在父子域包含关系的沙箱源配置。
   - `Profile C（Full Public）`：工作区与分享网关均处于公网可达环境，仍强制保持独立路由处理树、独立 Cookie 作用域、严格内容安全策略（Content-Security-Policy，简称 CSP）与独立沙箱源边界。
6. **导入与快照恢复安全不变量（对齐 `PRD-06 §1.2`）**：
   - 通过开放可移植工作区包（Portable Workspace Bundle）导入或向新空间恢复全量快照时，目标空间默认强制重置 `allow_public_share = false`、`allow_share_subtree = false`、`allowed_publish_targets = []`，且**绝不自动激活**任何历史分享链接。

---

## 2. 统一领域模型与数据契约

> **跨模块对齐说明**：本节实体命名、表名与核心列严格对齐 `PRD-00 §3.1–3.2`（`ShareLink` / `share_links`、`ExternalPublication` / `external_publications`、`Node.current_revision`、`Node.kind`、`Revision`）以及 `PRD-02`（复用 `MediaBlob`、`NodeAssetRef`、`HtmlArtifactBundle`、`ArtifactFileEntry`，不另起重复资产表）。

### 2.1 实体关系总览

```mermaid
erDiagram
    SPACE ||--o{ NODE : "contains"
    SPACE ||--|| SPACE_EGRESS_POLICY : "enforces"
    NODE ||--o{ REVISION : "versions"
    NODE ||--o{ SHARE_LINK : "exposes_via"
    NODE ||--o{ NODE_ASSET_REF : "references"
    NODE ||--o{ EXTERNAL_PUBLICATION : "publishes_to"
    PUBLISH_TARGET ||--o{ EXTERNAL_PUBLICATION : "receives"
    EXTERNAL_PUBLICATION ||--o{ PUBLISH_DELIVERY_LOG : "records"
```

### 2.2 核心实体与字段规格

#### 2.2.1 空间出站策略（`SpaceEgressPolicy`）

归属于 `Space`（存储于 `spaces.egress_policy` JSONB 列，配合 `spaces.policy_version` 乐观锁列），在空间创建时强制初始化为**全封闭默认值**。

| 字段名 | 类型 | 默认值 | 约束与说明 |
| :--- | :--- | :--- | :--- |
| `allow_public_share` | `boolean` | `false` | 空间公开分享总控开关；为 `false` 时禁止创建、恢复或访问该空间内任何节点的公开分享链接 |
| `allow_share_subtree` | `boolean` | `false` | 是否允许该空间创建 `scope_mode = subtree` 的受控子树分享（对齐 `PRD-00`/`PRD-04`）；仅在 `allow_public_share = true` 时生效 |
| `allowed_publish_targets` | `ULID[]` | `[]` | 允许该空间使用的 `PublishTarget.id` 显式白名单；空数组表示禁止任何外部发布 |
| `require_share_password` | `boolean` | `false` | 空间安全基线：开启后，该空间内新建或编辑公开分享时强制要求设置访问密码 |
| `default_share_ttl_hours` | `int \| null` | `null` | 新建公开分享时的默认有效小时数（`null` 表示默认无期限） |
| `max_share_ttl_hours` | `int \| null` | `null` | 空间允许的最长分享有效期上限；非空时禁止创建超过该时长或永不过期的链接 |
| `allow_raw_markdown_download` | `boolean` | `true` | 空间级能力上限：为 `false` 时，该空间内所有分享均禁止开启 Raw Markdown 原文下载 |
| `require_human_approval_for_mcp_egress` | `boolean` | `true` | 为 `true` 时，AI 代理经 MCP 发起 `create_share_link` 或 `trigger_publish_target (publish)` 需进入 Agent Inbox 生成审批单（状态 `pending_human_approval`）待人工确认 |
| `mcp_draft_requires_approval` | `boolean` | `false` | 显式控制当 `require_human_approval_for_mcp_egress = true` 时，MCP 发起 `action = draft` 是否同样需要人工审批；默认 `false` 允许代理推送草稿免审 |
| `policy_version` | `bigint` | `1` | 存储于 `spaces.policy_version` 的策略乐观锁版本号；每次策略变更原子递增，更新接口强制校验 `expected_policy_version` |
| `updated_at` | `timestamptz` | `now()` | 最近策略更新时间（UTC） |

#### 2.2.2 公开分享链接（`ShareLink`，表名 `share_links`）

底层数据模型按 `Node 1:0..N ShareLink` 规范化设计以完整留存历史吊销与审计记录；**v1 面向单所有者个人工作区，约定单节点同一时刻最多保留 `1` 条 `active` 主链接**（简化右侧面板交互与 Cookie 路径管理；创建替换链接时须显式更新原链接或先吊销原链接，底层表结构天然保留未来扩展多受众并行链接的演进能力）。

| 字段名 | 类型 | 约束与说明 |
| :--- | :--- | :--- |
| `id` | `ULID` | 主键，不可变 |
| `space_id` | `ULID` | 所属空间 ID，与 `nodes.space_id` 保持事务一致，支撑网关快速策略联查 |
| `node_id` | `ULID` | 目标节点不可变 `ULID`（外键指向 `nodes.id`） |
| `short_code` | `varchar(16)` | 全局唯一，由密码学安全伪随机数生成器（CSPRNG）生成的 12 位 Base62 字符（约 71.4 bit 熵），不可预测、不暴露 `ULID` 创建时间 |
| `token_hash` | `char(64)` | `SHA-256(short_code)` 唯一索引散列（对齐 `PRD-00 §3.1`），用于网关检索与审计脱敏索引 |
| `custom_slug` | `varchar(64) \| null` | 可选自定义短链别名；全局唯一，正则 `^[a-z0-9][a-z0-9-]{2,62}[a-z0-9]$`，禁止连续 `--`、系统保留词及与既有 `short_code` 冲突 |
| `scope_mode` | `enum` | `single_node`（默认） \| `subtree`（仅当 `egress_policy.allow_share_subtree == true` 时可选） |
| `snapshot_mode` | `enum` | `live`（默认，实时跟随当前版本） \| `pinned_revision`（固定版本快照；仅限 `scope_mode == single_node` 以避免跨节点快照时间偏斜） |
| `pinned_revision` | `int \| null` | 当 `snapshot_mode == pinned_revision` 时必填，绑定目标 `Revision.revision_number`；`live` 模式下为 `null` |
| `status` | `enum` | `active` \| `suspended_by_policy` \| `expired` \| `revoked` |
| `password_hash` | `text \| null` | 访问密码哈希；首选 `Argon2id`（兼容 `bcrypt`），明文不落库、不入日志 |
| `password_version` | `int` | 默认 `1`；每次设置、修改或移除密码时递增，用于使已签发的旧访客 Cookie 与 HTML 沙箱 `render_token` 即刻失效 |
| `expires_at` | `timestamptz \| null` | 过期时间（UTC）；`null` 表示无自动过期限制 |
| `show_toc` | `boolean` | 默认 `true`；是否在公开阅读页显示文档目录大纲 |
| `allow_raw_download` | `boolean` | 默认 `false`；是否提供 `/s/{key}/raw` 下载标准 GFM 原文（受 `SpaceEgressPolicy.allow_raw_markdown_download` 上限约束） |
| `view_count` | `bigint` | 默认 `0`；异步批量刷盘的访问计数（仅统计成功通过鉴权的页面访问） |
| `last_accessed_at` | `timestamptz \| null` | 最近一次有效公开访问时间 |
| `created_by` | `ULID` | 创建者身份（工作区拥有者或已授权 `McpToken.id`） |
| `created_at` | `timestamptz` | 创建时间 |
| `revoked_at` | `timestamptz \| null` | 撤销或失效时间 |
| `revoke_reason` | `enum \| null` | `manual` \| `policy_cascade` \| `node_deleted` \| `node_moved_space` \| `space_deleted` \| `space_archived` \| `expired_gc` |

> **约束索引**：建立部分唯一索引 `UNIQUE (node_id) WHERE status = 'active'`，在数据库层严格保证 v1 单节点最多 `1` 条活跃分享链接。

#### 2.2.3 声明式发布目标（`PublishTarget`，表名 `publish_targets`）

工作区级注册表，定义外部 Webhook / HTTP 接收端协议参数与鉴权凭据。

| 字段名 | 类型 | 约束与说明 |
| :--- | :--- | :--- |
| `id` | `ULID` | 主键，不可变 |
| `name` | `varchar(80)` | 展示名称（例如“静态文档站 Webhook”、“外部文章草稿接收端”） |
| `slug` | `varchar(64)` | 工作区未删除目标内唯一标识符，供 API 与 MCP 按稳定标识或 `ULID` 引用 |
| `description` | `varchar(240)` | 可选说明 |
| `endpoint_url` | `text` | 目标接收 URL；生产模式强制 `https://`，保存测试与每次真实拨号均执行 Dial 期 SSRF 校验 |
| `auth_type` | `enum` | `hmac_sha256`（推荐） \| `bearer` \| `hmac_and_bearer` |
| `signing_secret_enc` | `bytea \| null` | 使用工作区主密钥信封加密存储的 HMAC-SHA256 签名密钥（`M3` 支持立即覆盖轮换；过渡双密钥字段作为 `M4` 增量扩展） |
| `bearer_token_enc` | `bytea \| null` | 使用工作区主密钥信封加密存储的 Bearer 令牌 |
| `supported_actions` | `enum[]` | 非空子集：`draft`、`publish`、`unpublish` |
| `supported_node_types` | `enum[]` | 默认 `["markdown"]`，可选扩展 `["markdown", "html_artifact"]`（两类节点均具备第 6.3 节完整出站 Schema） |
| `timeout_ms` | `int` | 默认 `10000`，允许范围 `1000..30000` |
| `max_retries` | `int` | 默认 `3`，允许范围 `0..5` |
| `asset_url_ttl_sec` | `int` | 出站资产签名下载链接有效秒数；默认 `900`，允许范围 `60..3600` |
| `custom_headers` | `jsonb` | 可选静态自定义请求头键值表；最多 `16` 项、序列化总计不超过 `4 KiB`，键须匹配 `^[A-Za-z0-9-]+$`、值严禁 `\r`/`\n`/`\x00`，且禁止覆盖全部保留头（见第 6.2 节） |
| `is_enabled` | `boolean` | 默认 `true`；设为 `false` 时立即中止该目标的全部新发布与重试投递 |
| `deleted_at` | `timestamptz \| null` | 软删除时间戳；非空表示已安全下线，保留历史发布与投递日志供审计查询，禁止再被引用或投递 |
| `created_at` / `updated_at` | `timestamptz` | 创建与更新时间 |

#### 2.2.4 外部发布状态记录（`ExternalPublication`）与投递审计（`PublishDeliveryLog`）

`ExternalPublication`（表名 `external_publications`）以 `(node_id, target_id)` 为唯一业务键，采用**远端实态与投递执行态正交分离**模型，彻底避免“二次更新失败掩盖远端文章仍在线上”的状态断裂：

| 字段名 | 类型 | 约束与说明 |
| :--- | :--- | :--- |
| `id` | `ULID` | 主键 |
| `space_id` | `ULID` | 当前所属空间 ID（节点跨空间移动事务内同步更新为目标 `space_id`） |
| `node_id` | `ULID` | 目标节点 `ULID` |
| `target_id` | `ULID` | 目标 `PublishTarget.id` |
| `remote_state` | `enum` | **远端已确认状态**：`none` \| `draft` \| `published` \| `unpublished`。仅在收到远端 `2xx` 确认回执后推进；更新失败绝不篡改已有 `draft`/`published` 状态 |
| `delivery_state` | `enum` | **最近投递任务状态**：`idle` \| `pending` \| `failed`。记录当前在途或最近一次投递执行结果 |
| `last_action` | `enum \| null` | 最近一次发起的动作：`draft` \| `publish` \| `unpublish` |
| `last_idempotency_key` | `varchar(128) \| null` | 最近一次投递任务的幂等键 |
| `published_revision` | `int \| null` | 最近一次成功 `draft` 或 `publish` 对应的 `Node.current_revision` |
| `external_id` | `varchar(256) \| null` | 远端系统回写的对象唯一标识（对齐 `PRD-00 §3.1`） |
| `external_url` | `text \| null` | 远端系统回写的访问链接（入库前强制校验 `http://` 或 `https://` 协议头，对齐 `PRD-00 §3.1`） |
| `ext_meta` | `jsonb` | 远端透传扩展元数据对象（序列化上限 `16 KiB`） |
| `policy_detached` | `boolean` | 默认 `false`；当 `target_id` 从所属空间白名单移除或节点迁入未放行该目标的新空间时置为 `true`（对齐 `PRD-01 §2.3`） |
| `allow_one_time_unpublish` | `boolean` | 默认 `false`；当 `policy_detached == true` 且管理员移除白名单时选择保留下线通道时置为 `true`，仅放行针对既有 `remote_state IN ('draft', 'published')` 记录的一次性 `unpublish` |
| `lease_owner` | `varchar(64) \| null` | 当前持有该 `pending` 任务的 Worker 实例标识 |
| `lease_expires_at` | `timestamptz \| null` | 任务租约到期时间（默认 `now() + timeout_ms + 30s`），超时由租约回收器自动重新入队或收敛失败 |
| `last_error_code` | `varchar(64) \| null` | 最近失败的结构化错误码 |
| `last_error_message` | `varchar(512) \| null` | 最近失败的脱敏错误摘要 |
| `attempt_count` | `int` | 当前投递批次已尝试次数 |
| `next_retry_at` | `timestamptz \| null` | 下次计划重试时间 |
| `last_synced_at` | `timestamptz \| null` | 最近成功回写时间 |
| `updated_at` | `timestamptz` | 最近更新时间 |

> **派生投影规则（对齐 `PRD-00 §3.2`）**：
> - 兼容摘要态 `status`：`delivery_state == pending` → `pending`；`delivery_state == failed` → `failed`；`delivery_state == idle && remote_state IN ('draft', 'published')` → `succeeded`；`delivery_state == idle && remote_state == 'unpublished'` → `retracted`。
> - 派生过期标记 `is_stale`：当 `remote_state IN ('draft', 'published')` 且 `Node.current_revision > published_revision` 时为 `true`（提示「本地有未同步更新」，绝不自动静默外发）。

`PublishDeliveryLog`（表名 `publish_delivery_logs`）为只追加（Append-Only）投递日志表，记录 `delivery_id (ULID)`、`publication_id`、`node_id`、`action`、`idempotency_key`、`snapshot_revision`、`attempt_no`、`http_status`、`latency_ms`、`error_code`、`response_excerpt`（脱敏截断至 `2 KiB`，严禁记录 `Authorization` 或签名密钥）、`is_aborted (boolean)` 及 `created_at`。清理策略采用明确并集规则：**保留最近 `90` 天内的全部投递记录，且每条 `ExternalPublication` 至少保留最近 `50` 条投递日志**（仅当同时满足“早于 90 天”且“超出该发布记录最新 50 条之外”时方可清理）。

---

## 3. 空间出站策略强拦截机制与状态联动

### 3.1 统一策略评估层（`EgressPolicyGuard`）

所有涉及内容出站的写操作与读操作，必须在服务端经过统一的 `EgressPolicyGuard` 领域服务校验，前端禁用或隐藏仅作为体验优化，绝不承担安全决策职责。每次评估必须同时核验 `Space.status`、`Space.egress_policy` 与节点活跃状态（`nodes.deleted_at IS NULL`）。

```mermaid
flowchart TD
    UI["Web UI (288px Right Dock / Share Center)"] --> API["Workspace HTTP API"]
    MCP["Streamable HTTP MCP Server"] --> GUARD["EgressPolicyGuard (SSOT)"]
    API --> GUARD
    WORKER["Async Publish Worker"] --> GUARD
    GW["Isolated Share Gateway + Sandbox Origin"] --> GUARD
    GUARD --> DB[("PostgreSQL: spaces + share_links + publish_targets")]
    GUARD -->|"Allow"| EXEC["Execute Share / Publish / Serve"]
    GUARD -->|"Deny (Workspace / MCP)"| ERR403["HTTP 403 SPACE_EGRESS_FORBIDDEN + details.reason + Audit"]
    GUARD -->|"Deny (Share / Sandbox / Signed Asset)"| ERR410["HTTP 410 SHARE_LINK_GONE + Cache-Control: no-store"]
```

### 3.2 三端统一强校验矩阵（UI / HTTP API / MCP）

所有跨通道策略拒绝均统一使用 `PRD-00 §4.5` 定义的主错误码 **`SPACE_EGRESS_FORBIDDEN`**（HTTP `403` / MCP `isError: true`），并通过结构化 `details.reason` 精确区分原因：

| 拦截场景 | Web UI 行为 | HTTP API 行为 | MCP Tool 行为 | 审计日志 |
| :--- | :--- | :--- | :--- | :--- |
| `allow_public_share == false` 时尝试创建/恢复分享 | 右侧 `288px` 面板禁用创建按钮，展示“当前空间已禁止公开分享”提示与空间策略入口 | `HTTP 403`：`code = SPACE_EGRESS_FORBIDDEN`，`details.reason = public_share_disabled` | `isError: true`，同主码与 `reason`，明确告知无权绕过空间策略 | 记录 `actor`、`space_id`、`node_id`、`denied_action` |
| `allow_share_subtree == false` 时请求 `scope_mode = subtree` / `include_children = true` | 隐藏子树分享选项 | `HTTP 403`：`code = SPACE_EGRESS_FORBIDDEN`，`details.reason = subtree_share_disabled` | `isError: true`，同主码与 `reason` | 记录拦截事件 |
| `target_id` 不在 `allowed_publish_targets` 中（或目标已禁用/软删） | 目标不出现在节点发布区；若无可用目标则整块隐藏外部发布区 | `HTTP 403`：`code = SPACE_EGRESS_FORBIDDEN`，`details.reason = publish_target_denied \| publish_target_disabled` | `isError: true`，同主码与 `reason`；列表类工具仅返回允许且启用的目标 | 记录拦截事件与目标 ID |
| `Space.status == archived` 时尝试创建/恢复分享或触发发布 | 提示空间已归档为只读，禁用操作 | `HTTP 403`：`code = SPACE_EGRESS_FORBIDDEN`，`details.reason = space_archived_readonly` | `isError: true`，同主码与 `reason` | 记录拦截事件 |
| `require_share_password == true` 时创建无密码分享 | 密码输入框标记必填，未填无法提交 | `HTTP 422`：`code = SHARE_PASSWORD_REQUIRED` | `isError: true`，`code = SHARE_PASSWORD_REQUIRED` | 记录参数拒收 |
| `allow_raw_markdown_download == false` 时开启 Raw 下载 | 隐藏或锁定 Raw 下载开关并提示策略上限 | `HTTP 403`：`code = SPACE_EGRESS_FORBIDDEN`，`details.reason = raw_download_disabled`；网关 `/raw` 返回 `403` | `isError: true`，同主码与 `reason` | 记录拦截事件 |
| 分享有效期超过 `max_share_ttl_hours` | 期限选择器自动隐藏超限选项 | `HTTP 422`：`code = SHARE_TTL_EXCEEDS_POLICY` | `isError: true`，`code = SHARE_TTL_EXCEEDS_POLICY` | 记录参数拒收 |
| `require_human_approval_for_mcp_egress == true` 时 MCP 触发外发（不含 `draft` 且 `mcp_draft_requires_approval == false`） | 在 Agent Inbox 生成待审批卡片（展示目标节点、快照版本、动作与过期时间） | 不适用（人类直接经 Web UI 会话调用无需二次审批） | 返回 `status: "pending_human_approval"`、`approval_id` 与直达审批入口的 `deep_link`，不立即对外生效 | 记录审批单与最终裁决 |

#### MCP 外发审批单一致性保障（Agent Inbox Approval Integrity）

当 MCP 工具返回 `pending_human_approval` 时，系统落库不可变审批单（`egress_approval_requests`），并满足以下一致性规则：
1. **快照绑定与有效期**：审批单绑定触发时刻的 `snapshot_revision = Node.current_revision`，默认有效 `24 小时`（`expires_at = created_at + 24h`）；超时未审自动置为 `expired`，不可再批准。若请求含分享密码，创建审批单瞬间即计算 `Argon2id` 哈希写入 `share_password_hash`（**零明文或可逆加密明文落库**），审批生效、拒绝或过期后立即置 `NULL`，绝不写入 `McpAuditLog`。
2. **批准时全量复核**：工作区所有者在 Agent Inbox 点击「批准」时，服务端在 `SELECT ... FROM spaces WHERE id = $1 FOR UPDATE` 事务锁内**重新执行 `EgressPolicyGuard`**，复核 `Space.status == 'active'`、`Node.deleted_at IS NULL`、`Node.space_id == approval.space_id` 及当前策略仍放行该动作；若期间文档已被修改（`Node.current_revision > approval.snapshot_revision`），界面必须显式提示版本已变更，允许用户确认按原 `snapshot_revision` 投递或拒绝由代理重新提交。

### 3.3 并发控制、策略收紧级联与空间/节点生命周期联动

#### 3.3.1 事务串行化与策略乐观锁（消除写偏斜竞态）

在 PostgreSQL 默认 `READ COMMITTED` 隔离级别下，为杜绝“并发创建/恢复分享与关闭空间公开分享同时提交，留下幽灵 `active` 链接并在未来重开策略时未经确认自动复活”的写偏斜（Write Skew）问题：
1. **行级排他锁串行化**：所有会写入或恢复 `status = 'active'` 的分享操作（`POST /nodes/{id}/shares`、`PATCH /shares/{id}` 恢复分支、`POST /spaces/{id}/shares/batch-resume`、MCP `create_share_link` 及审批执行）与 `PATCH /spaces/{id}/egress-policy`，**必须在数据库事务开始后第一时间对目标 `spaces` 行执行 `SELECT id, status, policy_version, egress_policy FROM spaces WHERE id = $1 FOR UPDATE`**。
2. **策略乐观锁校验**：`PATCH /api/v1/spaces/{space_id}/egress-policy` 请求**必须携带 `expected_policy_version`**；若锁内读取的 `spaces.policy_version != expected_policy_version`，事务立即回滚并返回 `HTTP 409 Conflict`（错误码 `POLICY_VERSION_CONFLICT`），附带最新 `policy_version`。

#### 3.3.2 关闭公开分享（`allow_public_share: true -> false`）

1. **前置探查与显式二次确认**：
   - 若该空间当前存在 `active` 状态的 `ShareLink`（计数 `N > 0`），且请求未携带明确的 `cascade_action`，服务端拒绝写入并返回 `HTTP 409 Conflict`（错误码 `ACTIVE_SHARES_EXIST`），返回 `active_share_count` 与前 10 条受影响节点标题摘要。
   - Web UI 弹出强提示确认弹窗，明确告知：“关闭后，当前空间内 `N` 条活跃公开链接将立即失效并返回 `HTTP 410 Gone`”，并要求在以下两种级联动作中二选一（默认选中第一项）：
     - **`suspend`（立即暂停访问，可人工择机恢复）**：在持有 `spaces FOR UPDATE` 锁的同一事务内，将 `allow_public_share` 置为 `false`、`policy_version + 1`，并将该空间全部 `status = 'active'` 的分享置为 `suspended_by_policy`。公开分享网关与沙箱源**立即返回 `HTTP 410 Gone`（`≤ 1s`）**。日后重新开启 `allow_public_share = true` 时，被暂停链接**保持 `suspended_by_policy` 绝不自动恢复**，须由管理员在分享管理中心显式勾选确认恢复。
     - **`revoke_all`（永久吊销）**：在同一事务内将 `allow_public_share` 置为 `false`、`policy_version + 1`，同时将该空间全部 `active` 与 `suspended_by_policy` 分享永久置为 `revoked`（`revoke_reason = policy_cascade`，写入 `revoked_at`）。
   - > **跨模块收敛裁决**：本方案兼容即时安全吊销（对外等价于 `410 Gone`）与防误操作可逆性，作为 `PRD-05` 与 `PRD-01 §2.3` 统一收紧行为基线。
2. **关闭子树分享（`allow_share_subtree: true -> false`）**：若空间存在 `active` 且 `scope_mode = 'subtree'` 的分享链接，同理触发 `409 ACTIVE_SHARES_EXIST` 预检，确认后按 `suspend` 或 `revoke_all` 仅作用于受影响的 `subtree` 链接。
3. **运行时双重兜底**：公开分享网关与独立沙箱源在每次请求时，必须联查 `share_links.status == 'active'`、`spaces.egress_policy->>'allow_public_share' = 'true'` 及 `spaces.status`，任一不满足即刻返回 `HTTP 410 Gone`。

#### 3.3.3 移除已放行发布目标（从 `allowed_publish_targets` 移除 `target_id`）

1. **前置检查（基于正交双状态，零漏检）**：
   - 检查该空间中指向 `target_id` 且满足 **`delivery_state == 'pending' OR remote_state IN ('draft', 'published')`** 的 `ExternalPublication` 记录（即使最近一次更新失败 `delivery_state == 'failed'`，只要 `remote_state` 仍在线上亦必然检出）。若计数 `> 0` 且未确认，返回 `HTTP 409 Conflict`（`ACTIVE_PUBLICATIONS_EXIST`），返回在途任务数与线上存活文档数。
2. **确认后的精确语义**：
   - 同一事务内：更新 `allowed_publish_targets` 并递增 `policy_version`；将受影响记录全部置为 `policy_detached = true`；立即将所有 `delivery_state == 'pending'` 的任务标记为 `delivery_state = 'failed'`、`last_error_code = 'EGRESS_POLICY_REVOKED'`（并标记关联 `PublishDeliveryLog.is_aborted = true` 以即刻作废已签发资产下载链接）。
   - 严禁该空间内任何节点向该目标发起新的 `draft` 或 `publish`。
   - **可控远端下线通道**：确认请求携带 `allow_unpublish_on_existing: boolean`（默认 `true`），持久化至受影响且 `remote_state IN ('draft', 'published')` 记录的 `ExternalPublication.allow_one_time_unpublish`。为 `true` 时，仅允许管理员在右侧面板或分享管理中心对既有远端存活记录执行一次性 `unpublish`（下线成功后自动将 `allow_one_time_unpublish` 清零为 `false`）；为 `false` 时彻底切断远端交互，仅保留历史只读记录。

#### 3.3.4 空间归档、软删除与跨空间节点移动联动

1. **空间归档（`Space.status: active -> archived`，对齐 `PRD-01 §2.5`）**：
   - 归档空间立即冻结所有出站写操作（禁止新建/编辑/恢复分享、禁止触发新外部发布，返回 `403 SPACE_EGRESS_FORBIDDEN` / `space_archived_readonly`），并中止该空间所有在途 `pending` 发布任务。
   - 归档时按用户显式选项处理既有 `active` 分享：
     - **保持只读公开（默认）**：`share_links.status` 保持 `active`，网关在 `spaces.status == 'archived'` 且 `allow_public_share == true` 时继续允许只读访问；
     - **同时吊销全部公开分享**：同一事务内将全部 `active`/`suspended_by_policy` 分享永久置为 `revoked`（`revoke_reason = space_archived`），网关 `≤ 1s` 返回 `HTTP 410 Gone`。
2. **空间软删除（`Space.status: active|archived -> trashed`，对齐 `PRD-01 §2.5`）**：
   - 软删事务内原子完成：将空间下全部 `active`/`suspended_by_policy` 分享永久置为 `revoked`（`revoke_reason = space_deleted`），并中止全部在途 `pending` 发布任务；网关与沙箱源在 `≤ 1s` 内对所有旧链接返回 `HTTP 410 Gone`。
   - 30 天冷静期内恢复空间后，所有因删空间被吊销的分享链接**保持 `revoked` 绝不自动复活**。
3. **节点（及递归子树）跨空间移动**：
   - > **跨模块收敛裁决**：为确保信任域边界零意外泄漏，跨空间移动统一执行**强制吊销**策略（无论目标空间策略是否等价）。
   - 迁移前 Pre-flight 扫描待移动节点及全部后代子树，若存在 `active`/`suspended_by_policy` 的 `ShareLink` 且未确认，返回 `409 ACTIVE_SHARES_EXIST` 列出受影响分享清单。
   - 迁移事务提交时原子完成：
     1. 将整个待移动子树的全部 `active`/`suspended_by_policy` 分享永久置为 `revoked`（`revoke_reason = node_moved_space`），公开网关与沙箱源 `≤ 1s` 返回 `HTTP 410 Gone`；
     2. 同步更新子树内所有 `ExternalPublication` 记录的 `space_id = target_space_id`；对于 `target_id ∉ target_space.allowed_publish_targets` 的记录，置为 `policy_detached = true` 并立即中止其在途 `pending` 任务（`EGRESS_POLICY_REVOKED`）；对于目标空间已放行的目标，重置 `policy_detached = false`。
4. **节点软删除进入回收站**：
   - 软删事务内原子将节点（及级联删除子树）的全部 `active`/`suspended_by_policy` 分享置为 `revoked`（`revoke_reason = node_deleted`），同时中止该节点所有 `delivery_state == 'pending'` 的外部发布任务（`last_error_code = 'NODE_DELETED'`，作废对应签发资产链接）。从回收站恢复节点后，**绝不自动复活旧分享链接**。

---

## 4. 独立只读公开分享网关

### 4.1 双域独立路由白名单与隔离边界

公开分享网关（Share Gateway）与 HTML Artifact 独立沙箱源（Sandbox Origin）在架构上采用完全隔离的只读 HTTP 处理树与中间件链（`Profile B` 绑定独立域名与监听入口，`Profile C` 绑定零共享中间件的独立路由树）：

1. **公开分享网关（如 `share.example.com`）允许挂载的唯一路由白名单**：
   - `GET /s/{key}` — 公开分享阅读主页面或 HTML Artifact 宿主壳页（未通过密码鉴权时返回门禁页）
   - `GET /s/{key}/n/{descendant_node_id}` — 仅在 `scope_mode == subtree` 时生效的受控子树后代节点只读页（越出当前授权子树返回 `HTTP 404`）
   - `POST /s/{key}/auth` — 分享密码校验（含同源/CSRF 防护）与作用域 Cookie 签发端点
   - `GET /s/{key}/raw` — 标准 GFM Markdown 原文下载端点（仅单节点或子树目标 Markdown 节点，需 `allow_raw_download == true` 且空间策略允许）
   - `GET /s/{key}/assets/{asset_id}/{filename}` — 当前被分享节点（或授权子树内节点）直接引用的媒体资产只读分发端点
   - `GET /s/{key}/artifact/{subpath...}` — 仅在未配置独立沙箱源的同域降级模式（Mode 2）下启用的 Artifact 资源只读端点
   - `GET /internal-signed-assets/{asset_id}` — 面向外部发布 Webhook 消费端的短时签名资产只读下载端点（强制校验 HMAC 签名、`exp`、`delivery_id` 有效性及节点/策略存活态，见第 6.3 节）
   - `GET /robots.txt` — 固定返回 `User-agent: *\nDisallow: /`
   - `GET /healthz` — 仅返回无敏感信息的进程存活状态 `200 OK`
2. **独立沙箱源（如 `sandbox.example.com`）允许挂载的唯一路由白名单**：
   - `GET /a/{render_token}/{subpath...}` — HTML Artifact 入口及多文件 Bundle 子资源只读端点（每次请求强制实时回查分享链接、密码版本与空间策略，不签发亦不消费任何 Cookie）
   - `GET /healthz` — 存活探针 `200 OK`
   - `GET /robots.txt` — 固定返回 `User-agent: *\nDisallow: /`
3. **严禁挂载的路由黑名单（上述两个域均严格禁止）**：
   - 绝对不暴露工作区登录页（`/login`、`/auth/*`）、工作区 SPA 前端资源、私有业务 API（`/api/*`）、Streamable HTTP MCP 端点（`/mcp`）、WebSocket/SSE 事件流、空间列表、全文搜索或任何私有节点按 `ULID` 直接访问的端点。
   - 任何未命中白名单的路径统一返回精简 `HTTP 404 Not Found`，不返回堆栈、服务端版本号或工作区标题。
4. **身份与元数据零泄露**：
   - 公开页面及所有响应头严禁包含：工作区账号名/邮箱、所属空间名称、内部 `space_id`、祖先路径、未授权兄弟/子文档列表、`NodeLifecycle` 字段、评论批注或未引用资产清单。

### 4.2 URL 结构、短码与自定义别名生命周期

- 统一对外入口采用 `/s/{key}`：
  - `{key}` 优先按 `token_hash = SHA-256({key})` 匹配 `share_links.token_hash`（对应 `short_code`），未命中时匹配 `share_links.custom_slug`（数据库层确保 `custom_slug` 与所有 `short_code` 互不冲突）。
- **随机短码（`short_code`）**：
  - 固定 12 位 Base62（`[0-9A-Za-z]`），由操作系统 CSPRNG 生成，理论空间 $62^{12} \approx 3.22 \times 10^{21}$（约 71.4 bit 熵），抗暴力枚举；创建后不可修改。
- **可选自定义短链（`custom_slug`）**：
  - 仅允许小写字母、数字与单个连字符：`^[a-z0-9][a-z0-9-]{2,62}[a-z0-9]$`，禁止连续 `--`。
  - 系统保留字黑名单：`assets`、`artifact`、`raw`、`auth`、`n`、`a`、`healthz`、`robots.txt`、`favicon.ico`、`api`、`mcp`、`login`、`admin`、`share`、`internal-signed-assets`。
- **旧别名退役与有界清理（`retired_share_slugs`）**：
  - 当管理员修改或清除 `custom_slug` 时，旧别名立即写入 `retired_share_slugs(slug, node_id, retired_at, expires_at)`，返回 **`HTTP 410 Gone`** 且**绝不提供 `301/302` 自动重定向**。
  - **90 天有界保留**：`expires_at = retired_at + 90 days`，后台任务定期清除到期记录（清除后旧路径转为 `404` 释放命名空间）。
  - **同节点回收权**：90 天内禁止其他节点占用该退役别名，但**原 `node_id` 自身**重新绑定该别名时允许回收并原子删除对应退役记录。
  - **物理清除联动**：当所属节点或空间永久物理清除（Purge）时，级联删除其关联的 `retired_share_slugs` 记录。

### 4.3 密码保护、CSRF 防护、防爆破限流与合规作用域 Cookie

1. **密码哈希与口令强度规格**：
   - 首选 `Argon2id`（推荐参数：`memory = 64 MiB`，`time = 3`，`parallelism = 1`，`salt = 16 bytes`，`keyLen = 32 bytes`），向下兼容 `bcrypt`（`cost >= 12`），校验采用恒定时间字节比较。
   - **密码长度约束**：最低 **`6` 位**（界面推荐 `8` 位以上并提供一键生成高熵随机密码按钮），最高 `128` 字节（防计算型拒绝服务攻击）。
2. **跨站请求伪造（CSRF）防护**：
   - `POST /s/{key}/auth` 必须通过双重校验：
     1. 校验请求头 `Origin`（必须精确等于分享网关自身源）及 `Sec-Fetch-Site`（若存在须为 `same-origin`），跨站 `POST` 直接返回 `HTTP 403 Forbidden`；
     2. 门禁页表单内置短时无状态 HMAC 签名 CSRF 令牌（绑定 `share_id`、`client_nonce` 与 `15 分钟` 有效期，搭配 `SameSite=Strict` 临时 nonce Cookie），提交时恒定时间核验。
3. **抗拒绝服务的双维度防暴力破解限流**：
   - **来源维度（强锁闭）**：按 `(share_id, client_ip_or_subnet)` 滑动窗口限流（IPv4 按 `/32`，IPv6 按 `/64`），15 分钟内连续校验失败达到 `10` 次时，临时锁闭该来源 `15 分钟`，返回 `HTTP 429 Too Many Requests` 与标准 `Retry-After` 响应头。
   - **链接全局维度（告警 + 封顶慢速，严禁全局硬锁死）**：当单条 `share_id` 在 1 小时内跨 IP 累计失败超过 `100` 次时，立即向工作区所有者发出安全告警通知，并对该链接后续**未认证的新密码提交**施加封顶人工延迟（指数退避，上限 **`≤ 2s`**），**绝不全局硬锁死分享链接**；已持有有效鉴权 Cookie 的合法访客访问完全不受影响，防止攻击者利用全局阈值制造拒绝服务。
4. **严格符合 RFC 6265bis 的作用域鉴权 Cookie**：
   - `POST /s/{key}/auth` 校验通过后，服务端签发无状态 HMAC-SHA256 签名令牌（载荷：`share_id`、`password_version`、`iat`、`exp`，默认有效期 `24 小时` 且不超过 `share_links.expires_at`），返回 `303 See Other` 重定向回 `/s/{key}`。
   - Cookie 属性严格遵守 RFC 6265bis 规范（避免 `__Host-` 与非根 `Path` 冲突导致浏览器静默拒收）：
     - `Name`：HTTPS 生产环境固定使用 **`__Secure-budde_share_{short_code}`**（非 HTTPS 本地 `Profile A` 降级为 `budde_share_{short_code}`）；
     - `HttpOnly`：强制开启；
     - `Secure`：HTTPS 环境强制开启；
     - `SameSite=Lax`；
     - **`Domain`：严禁设置**（强制 Host-Only Cookie，仅归属精确分享网关主机名）；
     - `Path=/s/{key}`（精确绑定当前访问入口路径，防止跨分享越权或 Cookie 膨胀）。
   - **双路径约定**：若链接同时具备 `short_code` 与 `custom_slug`，两入口分别签发对应 `Path=/s/{short_code}` 与 `Path=/s/{custom_slug}` 的 Host-Only Cookie，互不共享；界面复制与对外分发优先使用 `custom_slug` 作为规范入口。
   - **改密即刻失效**：每次设置、修改或清除密码递增 `password_version`；网关校验 Cookie 时实时比对 `share_links.password_version`，不匹配立即拒绝、清除旧 Cookie（`Max-Age=0`）并退回密码门禁页。
5. **门禁页零元数据泄露**：
   - 受密码保护且未携带有效 Cookie 访问 `GET /s/{key}` 或 `/s/{key}/n/{id}` 时，返回统一精简门禁页，页面标题仅显示固定通用文案（“受保护的分享内容”），**严禁输出**真实文档标题、目录、摘要、更新时间、节点类型或任何资产 URL。

### 4.4 有效期控制与即时 `HTTP 410 Gone` 语义

| 场景分类 | HTTP 状态码 | 错误码与缓存头约束 | 对外展示策略 |
| :--- | :--- | :--- | :--- |
| 短码/别名从未存在（或退役别名超过 90 天已清理） | `404 Not Found` | `Cache-Control: no-store` | 通用“页面不存在”提示 |
| 手动吊销（`revoked`） | `410 Gone` | `SHARE_LINK_GONE`；`Cache-Control: no-store, private, max-age=0` | 统一“该分享链接已失效”提示 |
| 空间关闭 `allow_public_share`（`suspended_by_policy` 或运行时拦截） | `410 Gone` | `SHARE_LINK_GONE`；`Cache-Control: no-store, private, max-age=0` | 统一“该分享链接已失效”提示（不泄露策略细节） |
| 超过 `expires_at`（实时按 `now() >= expires_at` 判定） | `410 Gone` | `SHARE_LINK_GONE`；`Cache-Control: no-store, private, max-age=0` | 统一“该分享链接已失效”提示 |
| 目标节点软删/物理清除、跨空间移动，或所属空间被软删/带吊销归档 | `410 Gone` | `SHARE_LINK_GONE`；`Cache-Control: no-store, private, max-age=0` | 统一“该分享链接已失效”提示 |
| 正常公开可访问（已通过鉴权） | `200 OK` | `Cache-Control: no-store, private, max-age=0`、`Pragma: no-cache`、`Vary: Cookie` | 渲染只读内容页 |

> **关键设计约束**：
> 1. 过期判定必须在每次请求时**实时比对当前 UTC 时间与 `expires_at`**，绝不依赖后台 GC 周期，确保到期与撤回均在 **`≤ 1s`** 内返回 `HTTP 410 Gone`。
> 2. **全量 `no-store` 覆盖**：所有鉴权判定端点、HTML 文档页、Raw Markdown 下载响应、**全部公开/密码保护分享的 `/s/{key}/assets/*` 资产响应**以及 HTML 沙箱响应，一律强制携带 `Cache-Control: no-store, private, max-age=0`，阻断浏览器、代理或 CDN 缓存残留，保证撤回分享或从文档删除敏感图片后下一次请求即刻失效。
> 3. 所有公开页面与门禁页默认注入 `X-Robots-Tag: noindex, nofollow, noarchive` 与 `<meta name="robots" content="noindex, nofollow, noarchive">`。

### 4.5 公开阅读渲染、内部链接确定性脱敏与资产归属校验

1. **纯净阅读界面与受控子树导航**：
   - 采用与 `DESIGN.md` 一致的语义化精密日光阅读排版，页头仅呈现文档标题、可选“下载 Markdown”按钮及阅读辅助控件，不含工作区多标签栏、编辑模式切换器或底部状态栏。
   - `scope_mode == single_node`：仅渲染目标单节点（`live` 读最新版本，`pinned_revision` 读不可变 `Revision(node_id, pinned_revision)`）；`show_toc == true` 时在宽屏右侧呈现吸顶目录大纲。
   - `scope_mode == subtree`：仅在空间策略允许且链接显式授权时，于左侧呈现**严格限定于目标节点及其活跃后代**的只读子树导航栏，点击子文档跳转 `/s/{key}/n/{descendant_node_id}`；任何不在该子树或已软删的节点 ID 均返回 `HTTP 404`。
2. **内部双向链接（`[[ULID|Alias]]` / `[[ULID]]`）确定性安全脱敏**：
   - **含显式别名 `[[ULID|Alias]]`**：若不在已授权子树内，剥离 `ULID` 与锚点路由，降级为纯文本 `Alias`（不查库、不生成超链接）。
   - **无别名 `[[ULID]]`（默认语法，对齐 `PRD-01 §4.1`）**：
     - 在 `scope_mode == single_node` 或目标节点不在当前授权子树内时，**严禁查询目标私有节点标题**，确定性降级渲染为固定非泄露纯文本 `[关联文档]`，彻底杜绝通过无别名双链探测私有文档标题。
     - 仅在 `scope_mode == subtree` 且目标 `ULID` 属于当前已授权活跃子树时，将其解析为子树内只读相对链接 `/s/{key}/n/{target_ulid}` 并展示该已授权后代的标题。
3. **节点内嵌资产严格归属校验**：
   - 公开页面中的本地图片、音频或附件引用重写为 `/s/{key}/assets/{asset_id}/{filename}`。
   - 网关响应时除完整执行空间状态、策略、分享状态与密码 Cookie 校验外，**必须实时核验 `(target_node_id, asset_id)` 存在于 `node_asset_refs`（`pinned_revision` 模式则核验该不可变修订快照的引用集合）**，底层直接读取 `PRD-02` 的 `MediaBlob`；越权请求其他节点资产或已被正文删除的旧资产一律返回 `HTTP 404 Not Found`。
4. **Raw Markdown 下载（`GET /s/{key}/raw`）**：
   - 输出标准 GFM Markdown 原文（同样已按上述规则完成内部双链确定性脱敏，不含私有 `ULID`），响应头固定：
     - `Content-Type: text/markdown; charset=utf-8`
     - `Content-Disposition: attachment; filename="<sanitized-title>.md"; filename*=UTF-8''<rfc5987-encoded>`
     - `X-Content-Type-Options: nosniff`
     - `Cache-Control: no-store, private, max-age=0`

### 4.6 分享管理中心与右侧停靠面板交互

1. **单节点右侧 `288px` 停靠面板（Share & Publish Inspector）**：
   - 位于对称 `42px` 右侧停靠栏的「分享与发布」图标页签内，默认折叠、按需展开。
   - 「公开分享」区块聚焦 v1 主链接体验，提供：
     - 公开分享开关 / “创建公开链接”按钮（空间禁用或已归档时锁定并提示策略来源）；
     - 完整链接复制栏、可选 `custom_slug` 输入框（实时格式与冲突校验）；
     - 范围与版本选项（仅在空间开启 `allow_share_subtree` 时显示「包含子文档树」开关；单节点模式可选「实时同步」或「锁定当前修订版 `Rev #N`」）；
     - 访问密码配置（至少 6 位，附一键生成随机密码；修改/移除即时递增 `password_version`）与有效期选择器（受 `max_share_ttl_hours` 约束）；
     - 展示开关：`显示目录大纲（TOC）`、`允许下载 Raw Markdown`（受空间策略约束）；
     - “立即吊销链接”高危操作按钮。
2. **全局/空间级「分享管理中心（Share Management Center）」**：
   - 通过左侧 `42px` 停靠栏入口或空间设置打开，集中治理全部 `ShareLink`：
     - **筛选与检索**：按空间、状态（`活跃` / `策略暂停` / `已过期` / `已吊销`）、范围模式、有无密码、文档标题或短码/别名检索；
     - **核心列**：文档标题（点击在 `40px` 多标签栏新开或激活节点）、所属空间、短链/别名、范围与版本标识、密码标记、有效期与剩余时间、累计浏览量（`view_count`）与最近访问时间、状态徽章、单条操作（复制、编辑、暂停/恢复、永久吊销）；
     - **批量操作**：支持多选批量吊销（Batch Revoke，附二次确认）与空间重开策略后显式勾选恢复 `suspended_by_policy` 链接（Batch Resume）。

---

## 5. 公开 HTML Artifact 沙箱安全渲染

Budde Workspace 将交互式 HTML Artifact（单文件 `.html` 与多文件 `HtmlArtifactBundle`）作为与 Markdown 同等的一等公民节点。本节与 `PRD-02 §6.3` 保持完全一致的双层沙箱契约，兼顾多文件包内 ES Modules / `fetch('./data.json')` / WebAssembly 正常运行与零凭证窃取、零外网泄露和即时 `HTTP 410` 吊销。

### 5.1 双层隔离渲染架构与 `render_token` 实时校验

1. **宿主壳页与沙箱帧分离**：
   - 访客访问分享网关 `GET /s/{key}`（如 `share.example.com`），完成空间状态、策略、分享状态与密码 Cookie 校验。
   - 校验通过后，宿主壳页渲染极简顶栏（文档标题、全屏切换、只读标识），并在主区域挂载受控沙箱 `iframe`。
2. **两种隔离运行模式（强制二选一，严禁折中）**：
   - **轨道 A（推荐，每会话随机泛域名无 Cookie 沙箱，`Profile B/C`）**：
     - 独立泛域名沙箱（如 `https://s-<rand>.sandbox.example.net`，经启动校验确认与 `share.example.com`、`app.example.com` 严格异源且无父子域包含关系，绝不设置或读取任何 Cookie）通过 `/a/{render_token}/{entry_path}` 提供产物渲染。
     - **单文件产物（`bundle_kind == single_file`）**：`<iframe sandbox="allow-scripts allow-downloads" referrerpolicy="no-referrer">`（**不授予 `allow-same-origin` 与 `allow-forms`**）。
     - **多文件静态包（`bundle_kind == multi_file`，需相对路径 ES Modules / `fetch('./data.json')` / `.wasm`）**：`<iframe sandbox="allow-scripts allow-same-origin allow-downloads" referrerpolicy="no-referrer">`（**严禁 `allow-forms`**）。因每会话独占唯一随机子域、无任何 Cookie 且服务端严格限定于当前单包 `ArtifactFileEntry` 清单内，既满足 `AC-3.1` 又零跨产物横向污染。
     - **全量禁止**：严禁授予 `allow-forms`、`allow-top-navigation`、`allow-top-navigation-by-user-activation`、`allow-popups-to-escape-sandbox`、`allow-modals`、`allow-pointer-lock`。
   - **模式 2（同域降级不透明源模式，未配置独立沙箱源时）**：
     - 外层 `iframe` 强制配置 `sandbox="allow-scripts allow-downloads"`，**严禁同时添加 `allow-same-origin`**，保证脚本运行于不透明源（Opaque Origin `null`），彻底无法访问分享网关域的 Cookie、Storage 或 DOM。
     - 说明：在模式 2 下，依赖同源相对 `fetch()` 或 ES Module CORS 的多文件静态包受浏览器不透明源规范限制可能无法执行子资源异步拉取，界面在未配置独立沙箱源时明确提示建议配置独立 `sandbox_origin`。
3. **`render_token` 短时签发与实时回查（闭合即时 `410` 契约）**：
   - 宿主壳页每次签发的 `render_token` 为 HMAC-SHA256 签名载荷，绑定 `(share_id, node_id, resolved_revision, password_version, exp)`（默认短 TTL `15 分钟`，重新访问宿主壳页自动刷新）。
   - **强制实时状态回查**：沙箱源处理每一个 `GET /a/{render_token}/{subpath...}` 请求时，除校验签名与 `exp` 外，**必须实时校验底层共享状态**：
     1. `share_links.status == 'active'` 且 `revoked_at IS NULL`；
     2. `share_links.password_version == token.password_version`；
     3. `share_links.expires_at IS NULL OR now() < share_links.expires_at`；
     4. `nodes.deleted_at IS NULL` 且 `nodes.space_id == share_links.space_id`；
     5. `spaces.egress_policy->>'allow_public_share' = 'true'` 且 `spaces.status IN ('active', 'archived')`（非 `trashed`）。
   - 任一条件失效，立即返回 **`HTTP 410 Gone`（`SHARE_LINK_GONE`）** 与 `Cache-Control: no-store, private, max-age=0`，杜绝持旧 `render_token` 在 TTL 内继续拉取已撤回产物。

### 5.2 强制 HTTP 安全响应头矩阵（对齐 `PRD-02 §6.3`）

| 响应头 | 公开分享宿主壳页（`GET /s/{key}`） | 模式 1 独立沙箱：单文件产物 | 模式 1 独立沙箱：多文件静态包（`multi_file`） | 模式 2 同域降级沙箱 |
| :--- | :--- | :--- | :--- | :--- |
| `Content-Security-Policy` | `default-src 'self'; frame-src https://<sandbox-origin> 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none';` | `default-src 'none'; script-src 'self' 'unsafe-inline' 'unsafe-eval' blob: 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline' data: blob:; img-src 'self' data: blob:; font-src 'self' data: blob:; media-src 'self' data: blob:; connect-src 'none'; worker-src 'self' blob:; object-src 'none'; base-uri 'self'; form-action 'none'; frame-ancestors https://<share-origin>;` | `default-src 'none'; script-src 'self' 'unsafe-inline' 'unsafe-eval' blob: 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline' data: blob:; img-src 'self' data: blob:; font-src 'self' data: blob:; media-src 'self' data: blob:; connect-src 'self' data: blob:; worker-src 'self' blob:; object-src 'none'; base-uri 'self'; form-action 'none'; frame-ancestors https://<share-origin>;` | `default-src 'none'; script-src 'self' 'unsafe-inline' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; media-src 'self' blob:; connect-src 'none'; object-src 'none'; base-uri 'self'; form-action 'none'; frame-ancestors 'self';` |
| `X-Content-Type-Options` | `nosniff` | `nosniff` | `nosniff` | `nosniff` |
| `Referrer-Policy` | `no-referrer` | `no-referrer` | `no-referrer` | `no-referrer` |
| `Permissions-Policy` | `camera=(), microphone=(), geolocation=(), payment=(), usb=()` | `camera=(), microphone=(), geolocation=(), payment=(), usb=(), clipboard-read=(), clipboard-write=()` | 同左 | 同左 |
| `Cache-Control` | `no-store, private, max-age=0` | `no-store, private, max-age=0` | `no-store, private, max-age=0` | `no-store, private, max-age=0` |
| `Cross-Origin-Opener-Policy` | `same-origin` | `same-origin` | `same-origin` | `same-origin` |

> **说明**：
> 1. 若用户点击“独立沙箱全屏打开”直接顶层导航至沙箱域，对应响应将 `frame-ancestors` 设为 `'none'`，且因沙箱域与分享网关域互无父子域包含关系，顶层脚本无法向分享网关实施 Cookie 投毒。
> 2. **安全硬约束**：公开分享网关**一律强制降级为 `strict_offline`**（忽略 `allow_https_static_media` 放宽档位），**永不放行远程 `script-src https:`**；单文件与轨道 B 保持 `connect-src 'none'`，轨道 A 每会话随机子域多文件包保持 `connect-src 'self' data: blob:`。

### 5.3 MIME 类型安全与 `Content-Disposition` 规则

1. **静态白名单映射（不信任上传方声明 MIME）**：
   - 允许内联渲染（`Content-Disposition: inline`）的扩展名白名单仅限：`.html`（`text/html; charset=utf-8`）、`.css`（`text/css; charset=utf-8`）、`.js`/`.mjs`（`text/javascript; charset=utf-8`）、`.json`（`application/json; charset=utf-8`）、`.wasm`（`application/wasm`）、`.png`、`.jpg`/`.jpeg`、`.webp`、`.gif`、`.avif`、`.ico`、`.woff2`、`.woff`、`.ttf`、`.mp4`、`.webm`、`.mp3`、`.ogg`、`.svg`（受下条约束）。
   - 任何不在白名单中的扩展名（如 `.xml`、`.xhtml`、`.pdf`、`.zip`、`.exe`、`.sh` 等）或魔数检测与扩展名严重冲突的文件，强制降级返回 `Content-Type: application/octet-stream` 与 `Content-Disposition: attachment; filename="<sanitized-name>"`。
2. **SVG 独立导航防 XSS**：
   - 若请求直接导航至 `.svg`（`Sec-Fetch-Dest: document` 或 `Accept` 含 `text/html`），强制附加 `Content-Security-Policy: sandbox; default-src 'none'; style-src 'unsafe-inline'`，彻底阻断 SVG 内嵌脚本执行。

### 5.4 Artifact Bundle 子资源路由与防路径穿越

子资源读取直接复用 `PRD-02` 的不可变 `HtmlArtifactBundle` 与 `ArtifactFileEntry` 表，严格禁止将 URL 路径拼接至宿主机文件系统：

1. **原始路径预检**：在 URL 解码前直接拒绝包含空字节（`%00` / `\x00`）、反斜杠（`\` / `%5c`）、编码穿越片段（`%2e%2e`、`%2f`）或 ASCII 控制字符的请求，返回 `HTTP 400 Bad Request`。
2. **逻辑路径规范化**：执行一次路径段解码与严格 POSIX 规范化（`path.Clean`）并去除前导 `/`；校验结果非空、不等于 `..`、不以 `../` 开头，最大深度 `≤ 16` 级、总长度 `≤ 512` 字节。
3. **Manifest 精确查表与内容寻址读取**：仅以规范化 `logical_path` 在当前 `resolved_revision` 对应 `HtmlArtifactBundle` 的 `ArtifactFileEntry` 记录中执行精确字符串匹配；命中后经 `MediaBlob` 的 `SHA-256` 内容寻址键读取文件流；未命中直接返回 `HTTP 404 Not Found`（不暴露包内目录清单）。

---

## 6. 声明式 Webhook / HTTP 外部发布目标 SPI

### 6.1 架构原则与能力范围

外部发布模块处于 `L2` 扩展层，遵循**声明式契约优先**原则：工作区不耦合任何特定外部博客引擎或 CMS，外部接收端只需实现本节标准的 HTTP `POST` Webhook 协议，即可完成“全局注册目标 -> 空间白名单放行 -> 异步推送草稿/发布/下线 -> 远端链接与扩展元数据回写”的完整闭环。

### 6.2 目标注册、安全删除、签名规范与拨号期 SSRF 防护

1. **注册、密钥管理与安全软删除**：
   - `PublishTarget` 全局注册，初始不绑定任何空间；必须由管理员在目标空间的 `allowed_publish_targets` 显式放行后方可使用。
   - 密钥字段（`signing_secret_enc`、`bearer_token_enc`）信封加密落库，API 仅返回脱敏指纹（如 `whsec_****9f2a`）；`M3` 支持立即覆盖轮换密钥，过渡期双密钥无停机轮换规划于 `M4` 作为增量字段（`previous_signing_secret_enc`、`previous_secret_expires_at` 与双签名头）交付。
   - **安全软删除（`DELETE /api/v1/publish-targets/{target_id}`）**：执行前先校验目标是否仍存在于任意空间的 `allowed_publish_targets` 或存在 `delivery_state == 'pending'` 的投递任务；若存在则返回 `HTTP 409 Conflict`（`PUBLISH_TARGET_IN_USE`）列出引用空间与在途任务数。解绑且无在途任务后执行软删除（写入 `deleted_at = now()`、`is_enabled = false` 并擦除加密密钥），完整保留 `ExternalPublication` 与 `PublishDeliveryLog` 审计历史。
2. **自定义请求头防注入白名单约束**：
   - `custom_headers` 最多 `16` 项、序列化总计不超过 `4 KiB`；键名匹配 `^[A-Za-z0-9-]+$`，键值严禁包含 `\r`、`\n`、`\x00`。
   - **大小写不敏感保留头黑名单**：禁止设置 `Host`、`Content-Type`、`Content-Length`、`Authorization`、`Transfer-Encoding`、`Connection`、`Keep-Alive`、`Proxy-Authorization`、`Proxy-Connection`、`TE`、`Trailer`、`Upgrade`、`Cookie`、`Set-Cookie`、`User-Agent`、`Forwarded`、`X-Real-IP`、所有 `X-Forwarded-*` 以及所有 `X-Budde-*` 前缀。
3. **HMAC-SHA256 签名与防重放规范**：
   - 当 `auth_type` 为 `hmac_sha256` 或 `hmac_and_bearer` 时，每次出站请求携带：
     - `X-Budde-Timestamp`: 当前 Unix 秒级时间戳（例如 `1798165864`）
     - `X-Budde-Signature-256`: `sha256=<hex_lowercase(HMAC_SHA256(signing_secret, timestamp + "." + raw_json_body))>`
   - 接收端应先校验 `|now - X-Budde-Timestamp| <= 300s`，再对原始请求体字节流计算签名并执行恒定时间比对。
4. **拨号期 SSRF 强校验（彻底消除 DNS 重绑定 TOCTOU）**：
   - 禁止采用“先单独解析校验、再由标准 HTTP 客户端二次解析建连”的分离式校验。
   - 强制在出站 HTTP 客户端的自定义 **`DialContext`** 中完成单次原子流程：**DNS 解析 → 将全部 IPv4 映射 IPv6 地址（`::ffff:0:0/96`）还原为标准 IPv4 → 逐一校验所有解析 IP 是否命中保留网段 → 直接向已校验通过的具体 IP 建立 TCP 连接，同时保留原域名用于 TLS `ServerName`（SNI）、证书校验与 HTTP `Host` 请求头**。
   - **默认强制拒绝的完整保留网段清单**：
     - IPv4：`0.0.0.0/8`、`10.0.0.0/8`、`100.64.0.0/10`（运营商级 NAT / 私有组网段）、`127.0.0.0/8`、`169.254.0.0/16`（含云元数据服务）、`172.16.0.0/12`、`192.0.0.0/24`、`192.168.0.0/16`、`198.18.0.0/15`、`224.0.0.0/4`（多播）、`240.0.0.0/4`（保留）、`255.255.255.255/32`。
     - IPv6：`::/128`、`::1/128`、`::ffff:0:0/96`（还原为 IPv4 后按上表校验）、`fc00::/7`、`fe80::/10`、`ff00::/8`。
   - **受控私网例外**：仅允许通过服务端环境变量 `BUDDE_PUBLISH_ALLOWED_CIDRS` 显式声明放行的内网网段，禁止通过 Web UI、HTTP API 或 MCP 修改。
   - **重定向禁令**：出站客户端默认**完全禁用自动跟随 `3xx` 重定向**（`max_redirects = 0`），避免借 `302` 绕过地址校验。
5. **连通性自检（Ping Test）**：
   - 发送 `X-Budde-Event: publication.ping` 的轻量签名载荷（同样走上述 `DialContext` SSRF 防护），验证网络连通性、TLS 证书、签名核验与 `2xx` JSON 响应。

### 6.3 标准出站 JSON 请求契约

#### HTTP 请求头

```http
POST /webhook/budde-publish HTTP/1.1
Host: publisher.example.org
Content-Type: application/json; charset=utf-8
User-Agent: Budde-Workspace-Publisher/1.0
X-Budde-Event: publication.publish
X-Budde-Delivery-Id: 01JEZ9K2M4R8T6V1W3X5Y7Z9AB
X-Budde-Idempotency-Key: pub_01JEY8A1..._01JEX0B2..._publish_rev42_01JEZ9K1
X-Budde-Timestamp: 1798165864
X-Budde-Signature-256: sha256=8b1d5a2e3f4c...
Authorization: Bearer <optional-token-when-bearer-enabled>
```

#### 标准 JSON 请求体一：Markdown 节点（`node.kind = "markdown"`，`action = "draft" | "publish"`）

```json
{
  "schema_version": "1.0",
  "action": "publish",
  "delivery_id": "01JEZ9K2M4R8T6V1W3X5Y7Z9AB",
  "idempotency_key": "pub_01JEY8A1C2D3E4F5G6H7J8K9M0_01JEX0B2_publish_rev42_01JEZ9K1",
  "triggered_at": "2026-12-25T02:31:04Z",
  "publication": {
    "publication_id": "01JEY9P0Q1R2S3T4U5V6W7X8Y9",
    "external_id": "post_9821",
    "previous_external_url": "https://site.example.org/posts/architecture-notes",
    "ext_meta": {
      "category": "engineering"
    }
  },
  "node": {
    "id": "01JEY8A1C2D3E4F5G6H7J8K9M0",
    "kind": "markdown",
    "title": "异步存储同步设计笔记",
    "slug": "async-storage-sync-notes",
    "revision": 42,
    "tags": ["architecture", "storage"],
    "frontmatter": {
      "summary": "对比可读镜像与全量快照的一致性权衡。",
      "lang": "zh-CN"
    },
    "created_at": "2026-12-20T08:15:00Z",
    "updated_at": "2026-12-25T02:29:50Z"
  },
  "content": {
    "format": "gfm",
    "markdown": "# 异步存储同步设计笔记\n\n正文引用图片：![拓扑图](assets/a3/a3f9c0b18e42d109000000000000000000000000000000000000000000000e12.png)\n",
    "toc": [
      { "level": 1, "text": "异步存储同步设计笔记", "anchor": "异步存储同步设计笔记" }
    ],
    "word_count": 1840
  },
  "artifact": null,
  "assets": [
    {
      "asset_id": "01JEY8M9N0P1Q2R3S4T5U6V7W8",
      "logical_path": "assets/a3/a3f9c0b18e42d109000000000000000000000000000000000000000000000e12.png",
      "filename": "sync-flow.png",
      "mime_type": "image/png",
      "size_bytes": 148290,
      "sha256": "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
      "download_url": "https://share.example.com/internal-signed-assets/01JEY8M9N0P1Q2R3S4T5U6V7W8?delivery_id=01JEZ9K2M4R8T6V1W3X5Y7Z9AB&exp=1798166764&sig=9f41...",
      "expires_at": "2026-12-25T02:46:04Z"
    }
  ]
}
```

#### 标准 JSON 请求体二：HTML Artifact 节点（`node.kind = "html_artifact"`，`action = "draft" | "publish"`）

当目标的 `supported_node_types` 包含 `"html_artifact"` 时，出站载荷复用相同的顶层信封（`schema_version`、`action`、`delivery_id`、`idempotency_key`、`triggered_at`、`publication`、`node`），其中 `content` 置为 `null`、`assets` 置为 `[]`，由 `artifact` 字段完整承载包清单与短时签名下载链接：

```json
{
  "content": null,
  "artifact": {
    "bundle_id": "01JBND00000000000000000001",
    "bundle_kind": "multi_file",
    "entry_path": "index.html",
    "bundle_sha256": "7a9c1f2e...",
    "csp_profile": "strict_offline",
    "file_count": 3,
    "total_bytes": 245760,
    "files": [
      {
        "asset_id": "01JARTFILE0000000000000001",
        "logical_path": "index.html",
        "mime_type": "text/html; charset=utf-8",
        "size_bytes": 4096,
        "sha256": "4b227777...",
        "download_url": "https://share.example.com/internal-signed-assets/01JARTFILE0000000000000001?delivery_id=01JEZ9K2M4R8T6V1W3X5Y7Z9AB&exp=1798166764&sig=3a1b...",
        "expires_at": "2026-12-25T02:46:04Z"
      }
    ]
  },
  "assets": []
}
```

#### `action = "unpublish"` 最小化载荷约定

执行下线动作时，遵循数据最小化原则，请求体将 `content` 与 `artifact` 置为 `null`、`assets` 置为 `[]`，仅传递 `schema_version`、`action: "unpublish"`、`delivery_id`、`idempotency_key`、`triggered_at`、`publication`（含关键的 `external_id` 与 `ext_meta`）以及精简的 `node`（`id`、`kind`、`revision`、`slug`）。

#### 载荷内容、资产签名基地址与即时作废约束

1. **标准 GFM 与私有信息剥离**：
   - `content.markdown` 输出标准 GFM，图片与附件路径规范化为与 `assets[].logical_path` 一致的相对路径。
   - 内部双向链接遵循第 4.5 节的确定性脱敏规则：`[[ULID|Alias]]` 转为纯文本 `Alias`，无别名 `[[ULID]]` 转为固定纯文本 `[关联文档]`，绝不向外部 Webhook 泄露内部节点 `ULID` 或私有标题。
   - 载荷严禁携带 `NodeLifecycle` 状态字段、评论批注、空间私有配置或子文档列表。
2. **签名资产基地址与预检**：
   - 签名下载 URL 的基地址优先取实例级配置 `publish_asset_public_base_url`，缺省回退至 `share_public_base_url`，路径固定为已列入第 4.1 节白名单的 `GET /internal-signed-assets/{asset_id}`。
   - 当待发布节点包含本地资产或为 `html_artifact` 时，若上述两个基地址均未配置，同步触发阶段直接返回 `HTTP 422 Unprocessable Entity`（错误码 `PUBLISH_ASSET_BASE_URL_UNCONFIGURED`），避免向外部目标发出注定无法下载的坏链。
3. **短时签名资产下载链接与撤权即时 `410`**：
   - 签名查询参数通过 HMAC-SHA256 绑定 `(asset_id, delivery_id, node_id, exp)`（默认 TTL `900s`，由 `PublishTarget.asset_url_ttl_sec` 控制）。
   - `GET /internal-signed-assets/{asset_id}` 响应前**必须实时核验**：
     1. HMAC 签名合法且 `now() < exp`；
     2. `delivery_id` 对应的投递记录存在且 `is_aborted == false`，其关联的 `ExternalPublication.policy_detached == false`，且 `PublishTarget` 处于启用且未软删状态；
     3. 目标节点未被软删除（`nodes.deleted_at IS NULL`）、所属空间处于 `active`，且该资产属于本次投递快照的合法引用集合。
   - 任一校验失败立即返回 **`HTTP 410 Gone`** + `Cache-Control: no-store, private, max-age=0`，彻底消除节点删除或目标撤权后的残留资产拉取窗口。
4. **幂等键语义（`idempotency_key`）**：
   - 一次人工或 MCP 发起的发布操作生成唯一的 `idempotency_key`；该次操作触发的所有指数退避重试与 Worker 租约超时回收重试**复用完全相同的 `idempotency_key`**；下一次新发起的发布操作生成新的 `idempotency_key`。

### 6.4 标准响应契约与正交状态回写

#### 成功响应格式（`HTTP 200 OK` / `201 Created`）

```json
{
  "status": "ok",
  "external_id": "post_9821",
  "external_url": "https://site.example.org/posts/async-storage-sync-notes",
  "ext_meta": {
    "category": "engineering",
    "etag": "W/\"v42-9821\""
  },
  "message": "Published successfully"
}
```

#### 回写校验与正交状态转换规则

1. **字段安全校验**：
   - `external_id`：字符串，最大 `256` 字节；首次创建返回非空值时持久化至 `ExternalPublication.external_id` 供后续更新与 `unpublish` 使用。
   - `external_url`：可选字符串，最大 `2048` 字节；**仅允许 `http://` 或 `https://` 协议头**，任何 `javascript:`、`data:`、`file:` 或相对非法地址一律拒收并标记解析失败，防止前端展示外链引发存储型 XSS。
   - `ext_meta`：可选 JSON 对象，序列化上限 `16 KiB`；覆盖写入 `ExternalPublication.ext_meta` 并在下次推送时透传。
2. **正交双状态收敛规则**：
   - **`2xx` 成功回写**：置 `delivery_state = 'idle'`、清空 `last_error_*` 与租约字段，并按 `action` 推进 `remote_state`：
     - `action == 'draft'` → `remote_state = 'draft'`，`published_revision = snapshot_revision`；
     - `action == 'publish'` → `remote_state = 'published'`，`published_revision = snapshot_revision`；
     - `action == 'unpublish'` → `remote_state = 'unpublished'`，若此前 `allow_one_time_unpublish == true` 则自动清零为 `false`。
   - **失败收敛（不覆写线上实态）**：无论重试耗尽、收到 `4xx` 业务拒绝还是策略撤回中止，仅置 **`delivery_state = 'failed'`** 并写入 `last_error_code` / `last_error_message`，**`remote_state`、`external_id`、`external_url` 与 `published_revision` 完整保持原值不变**，确保用户与策略预检始终准确知晓远端文章仍处于线上存活态。
3. **错误响应格式（可选结构化解析）**：

```json
{
  "error": {
    "code": "INVALID_FRONTMATTER",
    "message": "Field 'summary' exceeds remote limit of 200 chars",
    "retryable": false
  }
}
```

### 6.5 异步非阻塞投递、租约回收、重试矩阵与并发互斥

1. **完全非阻塞交互**：
   - `POST /api/v1/nodes/{node_id}/publications/{target_id}/actions` 在同步阶段完成权限校验、`EgressPolicyGuard` 校验、资产基地址预检、`(node_id, target_id)` 互斥锁校验与不可变修订快照捕获，写入 PostgreSQL 投递队列后立即返回 `HTTP 202 Accepted`（含 `publication_id`、`delivery_id`、`delivery_state: "pending"` 及当前 `remote_state`）。
   - `Async Publish Worker` 异步消费队列完成出站调用与状态回写，并通过工作区实时事件流（SSE）推送至右侧 `288px` 面板。
2. **Worker 租约超时回收与人工取消（杜绝永久 `409` 死锁）**：
   - Worker 认领任务时原子写入 `lease_owner` 与 `lease_expires_at = now() + timeout_ms + 30s`。
   - 后台租约扫描器每 `15s` 检查 `delivery_state == 'pending' AND lease_expires_at < now()` 的异常遗留任务（例如 Worker 进程崩溃或主机重启）：
     - 若 `attempt_count < max_retries`，清空旧 `lease_owner` 并按退避策略重新入队，**复用同一 `idempotency_key`** 保证幂等安全；
     - 若重试次数已耗尽，收敛为 `delivery_state = 'failed'`、`last_error_code = 'WORKER_LEASE_EXPIRED'` 并释放并发互斥锁（保持 `remote_state` 不变）。
   - 提供 `POST /api/v1/publications/{publication_id}/cancel` 接口，允许工作区所有者主动取消排期中或卡滞的 `pending` 任务（置 `delivery_state = 'failed'`、`last_error_code = 'CANCELLED_BY_USER'` 并标记关联 `PublishDeliveryLog.is_aborted = true`）。
3. **超时、响应体上限与重试分类矩阵**：
   - 每次投递受 `PublishTarget.timeout_ms`（默认 `10000 ms`，范围 `1000..30000 ms`）全链路超时约束；响应体读取硬上限 **`256 KiB`**，超限立即截断判定为失败。
   - **发送前强制复核**：Worker 在每次发起实际 TCP 连接前（含首次与每次重试），必须复核：`node.deleted_at IS NULL`、`node.space_id == publication.space_id`、`space.status == 'active'`（**`action == 'unpublish'` 应急止损永久豁免归档只读限制，允许 `space.status == 'archived'`**）、`target.is_enabled == true && target.deleted_at IS NULL`，以及 `EgressPolicyGuard`（针对 `action == 'unpublish'` 时认可 `allow_one_time_unpublish == true`）；任一不通过即刻中止任务，置 `delivery_state = 'failed'`（`EGRESS_POLICY_REVOKED` / `NODE_DELETED`）且绝不发出网络请求。

| 故障类型 | 是否自动重试 | 退避、优先级与终止策略 |
| :--- | :--- | :--- |
| 连接超时、读取超时、TLS/TCP 连接重置 | 是 | 指数退避 + 15% 随机抖动（`2s -> 8s -> 32s -> 120s`），最多 `max_retries` 次，全程复用同一 `idempotency_key` |
| `HTTP 429 Too Many Requests` | 是 | 优先遵守响应头 `Retry-After`（上限截断至 `60s`），计入 `max_retries` |
| `HTTP 500` / `502` / `503` / `504` | 条件是 | 若响应体显式声明 `error.retryable == false`，则尊重远端声明立即中止重试；否则同网络超时指数退避，重试耗尽后置 `delivery_state = failed` |
| `HTTP 400` / `401` / `403` / `404` / `422` | 否 | 立即终止重试（**即使远端返回 `error.retryable == true` 亦严禁重试**），置 `delivery_state = failed` 并保留原 `remote_state` |
| 拨号期 SSRF 阻断 / 响应超 `256 KiB` / JSON 非法 / 非法 `external_url` 协议 | 否 | 立即终止重试，置 `delivery_state = failed` |
| 发送前策略/节点/目标复核失败 | 否 | 立即中止并不发网络请求，置 `delivery_state = failed` 并标记 `is_aborted = true` |

4. **同节点同目标并发互斥**：
   - 同一 `(node_id, target_id)` 同时仅允许存在一个 `delivery_state == 'pending'` 的投递任务；在途期间新触发请求返回 `HTTP 409 Conflict`（`PUBLISH_IN_PROGRESS`），并配合上述租约回收与人工取消机制确保绝不永久死锁。

### 6.6 零干扰 UI 隐藏原则

- 当工作区没有任何 `is_enabled == true && deleted_at IS NULL` 的 `PublishTarget`，**或**当前空间 `allowed_publish_targets` 与可用目标交集为空且当前节点不存在 `allow_one_time_unpublish == true` 的残留记录时：
  - 右侧 `288px` 停靠面板**完全隐藏**“外部发布”分区（不渲染禁用按钮、灰色占位卡片或引导广告）；
  - `38px` 紧凑文档顶栏、右键菜单与快捷命令面板**完全不出现**任何外部发布命令项。
- 当前空间存在可用目标时，右侧 `288px` 面板按目标的 `supported_actions` 与当前 `(remote_state, delivery_state, is_stale)` 动态展示操作按钮、状态徽章、远端外链（`rel="noopener noreferrer"`）、最近失败摘要、重试与取消按钮。

---

## 7. 关键端到端时序与 API / MCP 契约摘要

### 7.1 时序图 1：公开分享密码鉴权、合规 Cookie 与策略关闭即时 410

```mermaid
sequenceDiagram
    actor Visitor as "External Visitor"
    participant GW as "Public Share Gateway (share.example.com)"
    participant Guard as "EgressPolicyGuard + DB"
    actor Owner as "Workspace Owner"

    Visitor->>GW: "GET /s/{key}"
    GW->>Guard: "Lookup share_links + spaces(status, egress_policy)"
    Guard-->>GW: "active + password_hash present + allow_public_share=true"
    GW-->>Visitor: "Password Gate HTML + CSRF token (no title/body, Cache-Control: no-store)"

    Visitor->>GW: "POST /s/{key}/auth {password, csrf_token} (Origin verified)"
    GW->>Guard: "Verify CSRF + rate limit + Argon2id"
    Guard-->>GW: "Verified (password_version=1)"
    GW-->>Visitor: "303 See Other + Set-Cookie (__Secure-budde_share_{short_code}, HttpOnly, Secure, SameSite=Lax, Path=/s/{key})"

    Visitor->>GW: "GET /s/{key} (with Host-Only Scoped Cookie)"
    GW->>Guard: "Verify active + space status & policy + cookie sig & password_version"
    Guard-->>GW: "Allowed + sanitized content + asset_refs"
    GW-->>Visitor: "200 OK (Read-Only View, Cache-Control: no-store)"

    Owner->>Guard: "PATCH /spaces/{id}/egress-policy (FOR UPDATE + expected_policy_version, allow_public_share=false, cascade_action=suspend)"
    Guard-->>Owner: "200 OK (policy_version+1, shares=suspended_by_policy)"

    Visitor->>GW: "GET /s/{key} (next request <= 1s)"
    GW->>Guard: "Verify active + space.egress_policy.allow_public_share"
    Guard-->>GW: "Denied (SHARE_LINK_GONE)"
    GW-->>Visitor: "410 Gone (Cache-Control: no-store)"
```

### 7.2 时序图 2：声明式外部发布异步投递、拨号期 SSRF 防护与正交回写

```mermaid
sequenceDiagram
    actor User as "User / Authorized MCP"
    participant API as "Workspace API"
    participant Guard as "EgressPolicyGuard"
    participant Queue as "PostgreSQL Publish Queue"
    participant Worker as "Async Publish Worker"
    participant Remote as "External Webhook Target"

    User->>API: "POST /api/v1/nodes/{id}/publications/{targetId}/actions {action: publish}"
    API->>Guard: "Verify token/session + space status & allowed_publish_targets + asset base URL"
    Guard-->>API: "Allowed"
    API->>Queue: "Lock (node_id, target_id) + capture snapshot_revision + enqueue delivery"
    API-->>User: "202 Accepted {publication_id, delivery_id, delivery_state: pending, remote_state}"

    Worker->>Queue: "Claim job with lease_owner & lease_expires_at"
    Worker->>Guard: "Re-verify node active + space active & policy + target enabled"
    Worker->>Remote: "DialContext (DNS->IPv4-unmap->CIDR filter->Direct IP TLS/SNI) POST JSON + HMAC + Idempotency-Key"
    Remote-->>Worker: "200 OK {external_id, external_url, ext_meta}"
    Worker->>Queue: "Validate external_url & ext_meta + set delivery_state=idle, remote_state=published + write DeliveryLog"
    Worker-->>User: "SSE Event: publication.updated (remote_state=published, external_url)"
```

### 7.3 核心 HTTP API 与 MCP 工具契约摘要（对齐 `PRD-04`）

| 领域 | 接口 / 工具标识 | 职责与核心约束 |
| :--- | :--- | :--- |
| 空间出站策略 | `GET /api/v1/spaces/{space_id}/egress-policy` | 读取 `egress_policy`、`policy_version` 与活跃分享计数 |
| 空间出站策略 | `PATCH /api/v1/spaces/{space_id}/egress-policy` | 事务锁 `spaces FOR UPDATE` + 必填 `expected_policy_version`（不匹配返 `409 POLICY_VERSION_CONFLICT`）；收紧存在活跃分享/发布时返 `409 ACTIVE_SHARES_EXIST` / `ACTIVE_PUBLICATIONS_EXIST` |
| 公开分享管理 | `POST /api/v1/nodes/{node_id}/shares` | 事务锁 `spaces FOR UPDATE` + `EgressPolicyGuard`；支持 `scope_mode`、`snapshot_mode`、`pinned_revision`、`custom_slug`、密码与有效期 |
| 公开分享管理 | `PATCH /api/v1/shares/{share_id}` | 更新别名、密码（递增 `password_version`）、有效期、TOC/Raw 开关或恢复 `suspended_by_policy` 链接（恢复路径加 `spaces FOR UPDATE` 锁） |
| 公开分享管理 | `DELETE /api/v1/shares/{share_id}` | 立即永久吊销（`status = revoked`），网关与沙箱源 `≤ 1s` 返回 `410 SHARE_LINK_GONE` |
| 分享管理中心 | `GET /api/v1/shares` | 跨空间/按空间分页查询分享列表、状态、范围、访问计数与最近访问时间 |
| 分享管理中心 | `POST /api/v1/shares/batch-revoke` | 批量吊销指定 `share_ids`（事务原子更新） |
| 分享管理中心 | `POST /api/v1/spaces/{space_id}/shares/batch-resume` | 事务锁 `spaces FOR UPDATE`；空间重开策略后显式批量恢复选中的 `suspended_by_policy` 链接 |
| 发布目标注册 | `GET/POST/PATCH/DELETE /api/v1/publish-targets` | 工作区级发布目标 CRUD（密钥只写不回显；`DELETE` 校验解绑且无在途任务后安全软删） |
| 发布目标自检 | `POST /api/v1/publish-targets/{target_id}/ping` | 经 Dial 期 SSRF 防护发送 `publication.ping` 签名探测 |
| 外部发布操作 | `GET /api/v1/nodes/{node_id}/publications` | 查询当前节点发布状态（`remote_state`、`delivery_state`、`is_stale`、`policy_detached`、`external_url`） |
| 外部发布操作 | `POST /api/v1/nodes/{node_id}/publications/{target_id}/actions` | 异步触发 `draft` / `publish` / `unpublish`，返回 `202 Accepted` |
| 外部发布取消 | `POST /api/v1/publications/{publication_id}/cancel` | 人工取消排期或卡滞的 `pending` 任务并释放并发互斥锁 |
| 外部发布审计 | `GET /api/v1/publications/{publication_id}/deliveries` | 查看最近投递日志、HTTP 状态码、重试记录与脱敏错误信息 |
| MCP 工具（对齐 `PRD-04`） | `create_share_link` | 入参含 `node_id`、`expires_in_hours`、`password`、`include_children`、`snapshot_mode`、`summary`、`idempotency_key`；受令牌空间权限 + `EgressPolicyGuard` + `require_human_approval_for_mcp_egress` 三重约束，需审批时返回 `status: "pending_human_approval"` |
| MCP 工具（对齐 `PRD-04`） | `revoke_share_link` | 立即吊销指定 `share_id`，网关与沙箱源 `≤ 1s` 返回 `410` |
| MCP 工具（对齐 `PRD-04`） | `trigger_publish_target` | 入参含 `node_id`、`publish_target_id`、`action`（默认 `publish`）、`revision`、`dry_run`、`extra_metadata`、`summary`、`idempotency_key`；`dry_run = true` 仅校验并返回脱敏预览不发外网；需审批时返回 `status: "pending_human_approval"` |
| MCP 只读查询 | `get_node_egress_status` | 只读查询节点当前分享链接状态（不含密码明文）及已放行目标的发布正交状态 |

---

## 8. 边界场景矩阵（Edge Cases Matrix）

| 编号 | 边界场景 | 预期系统行为与数据不变量 |
| :--- | :--- | :--- |
| EC-01 | 并发执行 `POST /nodes/{id}/shares` 与 `PATCH /spaces/{id}/egress-policy (allow_public_share=false)` | 两者均对 `spaces` 行执行 `SELECT ... FOR UPDATE` 串行化；不存在写偏斜遗留的幽灵 `active` 分享；策略落库为 `false` 后网关 `≤ 1s` 返回 `410` |
| EC-02 | 管理员关闭后又重新开启空间 `allow_public_share` | 原 `suspended_by_policy` 链接**绝不自动恢复为 `active`**；须在分享管理中心显式勾选确认后按需恢复 |
| EC-03 | 节点（或其父节点，连带整个递归子文档树）被跨空间移动 | 移动前 Pre-flight 提示受影响活跃分享数；提交事务内强制将整棵子树的全部活跃/暂停分享永久 `revoked (node_moved_space)`，同步更新 `external_publications.space_id` 并对新空间未放行目标置 `policy_detached = true` 且中止在途任务 |
| EC-04 | 节点软删入回收站，随后恢复；或空间软删，随后在冷静期恢复 | 节点或空间软删瞬间原子吊销全部关联分享（`node_deleted` / `space_deleted`）并中止在途发布与签名资产下载；恢复节点或空间后**绝不自动复活任何旧分享链接** |
| EC-05 | 分享链接修改密码，而访客仍持有旧 Cookie 或 HTML 沙箱旧 `render_token` | 改密递增 `password_version`；旧 Cookie 与旧 `render_token` 校验 `password_version` 不匹配，立即返回密码门禁页或 `HTTP 410` |
| EC-06 | 修改或清除 `custom_slug`，90 天内被其他节点或原节点再次申请 | 旧别名立即写入 `retired_share_slugs` 返回 `410` 且不重定向；90 天内其他节点不可占用，原 `node_id` 可回收重绑；满 90 天清理后转为 `404` |
| EC-07 | 文档含 `[[ULID\|Alias]]` 与无别名 `[[ULID]]` 双链 | 公开单节点渲染、Raw 下载与外部发布均将 `[[ULID\|Alias]]` 转为纯文本 `Alias`、无别名 `[[ULID]]` 确定性转为 `[关联文档]`，零私有标题查询；仅 `subtree` 模式下指向同子树已授权后代的双链转为子树内只读链接 |
| EC-08 | 已分享文档删除某张敏感图片，访客重放旧图片 URL（无论有无密码） | 保存时同步更新 `node_asset_refs`；因全部 `/s/{key}/assets/*` 响应均带 `Cache-Control: no-store`，下一次请求归属校验失败立即返回 `HTTP 404` |
| EC-09 | 已发布文档二次更新失败（如远端返 `422`），随后管理员将目标从空间白名单移除 | 失败仅置 `delivery_state = failed` 而保留 `remote_state = published`；移除目标时预检必能检出该线上存活记录并弹出 `409` 确认，允许保留一次性 `unpublish` 下线远端文章 |
| EC-10 | Worker 认领 `pending` 发布任务后进程崩溃 | 租约到期（`lease_expires_at < now()`）后由租约扫描器自动回收，复用同一 `idempotency_key` 重试或收敛失败并释放并发锁；管理员亦可主动调用 `/cancel` 解除卡滞 |
| EC-11 | 远端 Webhook 在 `asset_url_ttl_sec` 窗口内拉取图片，但期间节点被删除或目标被撤权 | `/internal-signed-assets/{asset_id}` 实时校验 `delivery_id` 未作废且节点/策略仍有效，撤权或删文后 `≤ 1s` 返回 `HTTP 410 Gone` |
| EC-12 | 恶意 Webhook 使用 `TTL=0` DNS 重绑定或解析至 `100.64.0.10` / `::ffff:127.0.0.1` | 出站 HTTP 客户端在 `DialContext` 环节单次解析、还原 IPv4 映射 IPv6 并拦截全部保留 CIDR，直接拒绝建连且不重试 |
| EC-13 | 外部 Webhook 返回恶意 `external_url`（如 `javascript:alert(1)`）或超大响应体（`> 256 KiB`） | 响应体超 `256 KiB` 立即截断失败；非 `http://`/`https://` 的 `external_url` 直接拒收，不写入数据库亦不渲染为外链 |
| EC-14 | 多文件 HTML Artifact Bundle 存在恶意相对路径（如 `../../etc/passwd` 或 `%2e%2e%2f`） | 原始路径预检返回 `400`，合法路径仅在 `ArtifactFileEntry` 精确查表后经 `MediaBlob` 内容寻址读取，零宿主机路径拼接 |

---

## 9. 威胁模型与安全基线

| 威胁编号 | 威胁类别与攻击向量 | 防护控制与架构保证 |
| :--- | :--- | :--- |
| `T-01` | **短链遍历与元数据探测**：批量扫描 `/s/{key}`、从密码门禁页窃取标题或借无别名 `[[ULID]]` 探测私有节点标题 | 12 位 CSPRNG Base62 短码（~71.4 bit 熵）；门禁页零元数据输出；无别名 `[[ULID]]` 确定性降级为 `[关联文档]` 不查私有库；失效统一返回 `410` 不暴露原因；全站 `noindex, nofollow, noarchive` |
| `T-02` | **密码爆破、CSRF 注入、跨子域 Cookie 投毒与全局限流 DoS**：字典爆破、跨站提交登录表单、恶意沙箱子域覆写 Cookie、刷满全局阈值阻断合法访客 | `Argon2id`（≥6 位）+ 恒定时间比对；`Origin`/`Sec-Fetch-Site` + 表单 CSRF 令牌；合规 `__Secure-` + `HttpOnly` + `Secure` + `SameSite=Lax` + Host-Only（无 `Domain`）+ `Path=/s/{key}`；沙箱域强制无父子域关系；来源级 `429` 锁闭 + 全局级封顶延迟 `≤ 2s`（不硬锁已认证会话）；`password_version` 递增即刻作废旧会话 |
| `T-03` | **撤回/删文/关策略后的缓存与令牌残留泄露**：代理缓存旧图片或持旧沙箱 `render_token` 继续拉取内容 | 全部网关页面、Raw、**全部公开/加密分享资产**与沙箱响应强制 `Cache-Control: no-store, private, max-age=0`；沙箱 `render_token` 与签名资产端点每次请求实时回查数据库状态，`≤ 1s` 返回 `410` |
| `T-04` | **恶意 HTML Artifact 窃密与内网探测**：交互式 HTML 含恶意脚本窃取 Cookie、外传数据或扫描内网 | 独立无 Cookie 异源沙箱域（单文件无 `allow-same-origin` + `connect-src 'none'`；多文件包隔离在单次令牌路径 + `connect-src 'self' data: blob:`）；同域降级严格禁止同开 `allow-scripts` 与 `allow-same-origin`；禁用敏感 `Permissions-Policy`；外层壳页 `frame-ancestors 'none'` |
| `T-05` | **路径穿越与跨节点附件越权访问**：构造 `../` 访问宿主机文件或替换 `asset_id` 窃取私有图片 | Artifact 复用 `ArtifactFileEntry` 白名单查表 + `MediaBlob` 内容寻址读取，零宿主机路径拼接；分享资产实时校验 `node_asset_refs` 归属 |
| `T-06` | **Webhook DNS 重绑定 SSRF、请求头注入、超大响应与密钥泄露**：利用 `TTL=0` DNS 重绑定或 `100.64.0.0/10` / `::ffff:127.0.0.1` 探测内网，或借 CRLF 注入恶意头 | `DialContext` 原子解析与全保留 CIDR 过滤（含 CGNAT 与 IPv4 映射 IPv6）+ 直连目标 IP 保持 SNI + 禁用 `3xx` 重定向；`custom_headers` 完整保留头黑名单与 CRLF 拦截；响应上限 `256 KiB`；Secret 信封加密且仅回显掩码；HMAC-SHA256 + Timestamp 防重放 |
| `T-07` | **经 API/MCP 绕过 UI 或审批单过期篡改**：提示词注入诱导 AI 代理外发，或在审批单批准前篡改正文/策略 | 服务端统一 `EgressPolicyGuard`（统一 `SPACE_EGRESS_FORBIDDEN`）；MCP Token 空间能力隔离；审批单绑定 `snapshot_revision` 与 24h 有效期，批准时加锁重跑策略复核 |
| `T-08` | **并发写偏斜、跨空间移动、空间删档与导入复苏绕过外链治理**：并发建链留下幽灵外链或迁移/恢复导致外链静默复活 | `spaces FOR UPDATE` 串行化 + `expected_policy_version` 乐观锁；跨空间移动、节点/空间软删原子永久吊销子树全部分享；回收站与快照导入恢复绝不自动激活分享 |

---

## 10. 可验证验收标准（Acceptance Criteria）与里程碑映射

### 10.1 可验证验收标准（Given / When / Then）

#### AC-1：空间出站策略三端强一致、并发防写偏斜与生命周期联动

- **AC-1.1（默认封闭与三端统一错误码）**  
  - **Given** 新建空间 `S1`（默认 `allow_public_share = false`、`allow_share_subtree = false`、`allowed_publish_targets = []`）。  
  - **When** 分别通过 Web UI 打开右侧 `288px` 面板、调用 `POST /api/v1/nodes/{id}/shares`、以及经有效 MCP 令牌调用 `create_share_link` 或 `trigger_publish_target`。  
  - **Then** Web UI 禁用分享创建并完全隐藏外部发布区；HTTP API 返回 `HTTP 403`（`code = SPACE_EGRESS_FORBIDDEN`，`details.reason = public_share_disabled` / `publish_target_denied`）；MCP 返回 `isError: true` 且携带完全一致的 `SPACE_EGRESS_FORBIDDEN` 错误码，数据库零写入且审计表记录拦截事件。

- **AC-1.2（关闭策略前置确认、乐观锁与即时 410）**  
  - **Given** 空间 `S2` 开启 `allow_public_share = true`（`policy_version = 3`）且存在 `3` 条 `active` 公开分享链接。  
  - **When** 管理员发送 `PATCH /api/v1/spaces/{S2}/egress-policy`：先传入过期 `expected_policy_version = 2`，再传入正确 `expected_policy_version = 3` 但未提供 `cascade_action`，最后传入 `cascade_action = "suspend"`。  
  - **Then** 首次请求返回 `409 POLICY_VERSION_CONFLICT`；二次请求返回 `409 ACTIVE_SHARES_EXIST (active_share_count = 3)`；三次提交成功后在 **`≤ 1s`** 内请求全部 3 条链接均返回 `HTTP 410 Gone (SHARE_LINK_GONE)` + `Cache-Control: no-store`；重开 `allow_public_share = true` 后，该 3 条链接保持 `suspended_by_policy` 继续返回 `410`，直至在分享管理中心显式恢复。

- **AC-1.3（跨空间移动子树吊销与外发解绑）**  
  - **Given** 空间 `S2` 中的父节点 `P` 及其子文档 `C` 均存在 `active` 分享链接，且 `P` 绑定了仅 `S2` 放行的发布目标 `T1`（存在 `pending` 任务）。  
  - **When** 将父节点 `P`（连同子树 `C`）跨空间移动至空间 `S1`。  
  - **Then** 迁移完成后 **`≤ 1s`** 内 `P` 与 `C` 的公开分享均变为 `revoked (node_moved_space)` 且网关返回 `HTTP 410 Gone`；`P` 的 `ExternalPublication.space_id` 同步更新为 `S1`、`policy_detached = true`，其在途 `pending` 任务立即中止不再发起网络请求。

- **AC-1.4（并发建链与关闭策略零写偏斜）**  
  - **Given** 空间 `S2` 当前 `allow_public_share = true`。  
  - **When** 自动化并发测试同时发起 20 路 `POST /api/v1/nodes/{id}/shares` 与 1 路 `PATCH /api/v1/spaces/{S2}/egress-policy (allow_public_share = false, cascade_action = suspend)`。  
  - **Then** `spaces FOR UPDATE` 保证事务严格串行化：策略提交后数据库中该空间 `status = 'active'` 的分享链接数量严格为 `0`；随后重新开启 `allow_public_share = true`，自动恢复可访问的幽灵链接数量为 `0`。

- **AC-1.5（空间归档与软删除联动）**  
  - **Given** 空间 `S2` 存在 `active` 分享链接与 `pending` 发布任务。  
  - **When** 先测试将 `S2` 归档（选择保留既有分享），再测试将 `S2` 软删除（`status = trashed`）并于冷静期恢复。  
  - **Then** 归档态下既有分享保持只读 `200 OK`，但新建分享与触发新发布均返回 `403 SPACE_EGRESS_FORBIDDEN (space_archived_readonly)`；软删除后 **`≤ 1s`** 内全部分享返回 `HTTP 410 Gone (space_deleted)` 且在途发布任务全部中止；恢复空间后旧分享链接仍保持 `410 Gone` 不自动复活。

#### AC-2：独立只读公开分享网关、HTTPS Cookie 链路与即时吊销

- **AC-2.1（双域路由白名单与元数据隔离）**  
  - **Given** `Profile B` 部署独立分享网关（`share.example.com`）与并列独立沙箱源（`sandbox.example.com`）。  
  - **When** 外部未认证客户端向两域请求 `/login`、`/api/v1/spaces`、`/mcp` 或私有节点路径；并验证启动配置拒绝将 `sandbox.share.example.com` 设为沙箱源。  
  - **Then** 所有非白名单路径返回 `HTTP 404 Not Found`；配置校验明确拦截父子域关系；正常公开页面不含空间名、账号、祖先链、未授权子文档及 `NodeLifecycle` 字段。

- **AC-2.2（真实 HTTPS 浏览器 Cookie 往返、CSRF 防护、抗 DoS 限流与改密失效）**  
  - **Given** HTTPS 环境下存在一条密码保护分享链接（密码长度 ≥ 6 位）。  
  - **When** 在真实无头浏览器中访问 `GET /s/{key}`：先发送无有效 CSRF 令牌或跨站 `Origin` 的 `POST /s/{key}/auth`；再从单 IP 连续输错 10 次密码；再用另一合法客户端提交正确密码并刷新页面；同时模拟跨 IP 100 次错误密码冲击；最后由管理员修改分享密码。  
  - **Then** 跨站/缺 CSRF 请求返回 `HTTP 403`；错误 IP 第 11 次返回 `HTTP 429` + `Retry-After`；合法浏览器成功接收 `__Secure-budde_share_{short_code}`（`HttpOnly`、`Secure`、`SameSite=Lax`、无 `Domain`、`Path=/s/{key}`）并正常打开页面无重定向死循环；跨 IP 爆破冲击下已认证合法浏览器访问零中断（未认证新提交仅受 `≤ 2s` 封顶延迟并生成安全告警）；修改密码后 **`≤ 1s`** 内旧 Cookie 刷新立即退回密码门禁页。

- **AC-2.3（过期、删文与手动撤回即时 410 时延门禁）**  
  - **Given** 分别准备三条活跃分享链接：链接 A 设定到期时间、链接 B 手动吊销、链接 C 对应节点移入回收站。  
  - **When** 到达过期时刻、完成手动吊销、或完成节点软删后 **`≤ 1s`** 内再次请求 `GET /s/{key}`。  
  - **Then** 三条链接均立即返回 `HTTP 410 Gone (SHARE_LINK_GONE)` 与 `Cache-Control: no-store, private, max-age=0`；将链接 C 节点从回收站恢复后，链接 C 仍保持 `410 Gone`。

- **AC-2.4（双链确定性脱敏、全资产 `no-store` 与 Raw 下载）**  
  - **Given** 一篇含 `[[01JEY8...|机密架构图]]`、无别名 `[[01JEY9...]]` 与本地图片的 Markdown 节点以单节点无密码模式分享（`show_toc = true`、`allow_raw_download = true`）。  
  - **When** 访问 `/s/{key}`、`/s/{key}/raw`、图片 URL `/s/{key}/assets/{asset_id}/{name}`，随后在编辑器删除该图片并再次请求旧图片 URL，并尝试替换为其他私有节点的 `asset_id`。  
  - **Then** 页面与 `/raw` 将含别名双链渲染为“机密架构图”、无别名双链确定性渲染为 `[关联文档]` 且零 `ULID` 与私有标题泄露；无密码分享的图片响应同样携带 `Cache-Control: no-store, private, max-age=0`；删图后旧图片 URL 与越权 `asset_id` 均立即返回 `HTTP 404`。

#### AC-3：HTML Artifact 双层沙箱安全渲染

- **AC-3.1（多文件 Bundle 正常运行与外连/窃密双面验收）**  
  - **Given** `Profile B` 独立沙箱源下公开分享一个多文件 `HtmlArtifactBundle`（含 `index.html`、ES Module `./app.js`、`./data.json`、`./calc.wasm` 以及尝试调用 `fetch('https://example.com')` 与读取 `window.parent.document.cookie` 的探针脚本）。  
  - **When** 在真实浏览器打开 `/s/{key}` 完成加载，随后管理员点击「立即吊销」并在 **`≤ 1s`** 内直接请求此前获取的独立沙箱 URL `/a/{render_token}/index.html`。  
  - **Then** `./app.js`、`fetch('./data.json')` 与 `./calc.wasm` 在独立沙箱域内全部 `200 OK` 正常运行；外连 `fetch('https://example.com')` 被 CSP `connect-src 'self' data: blob:` 拦截，跨帧访问宿主 Cookie 抛出安全异常；吊销后 **`≤ 1s`** 内直接持旧 `render_token` 访问返回 `HTTP 410 Gone (SHARE_LINK_GONE)` + `Cache-Control: no-store`。

- **AC-3.2（子资源防路径穿越、SVG 隔离与 MIME 白名单）**  
  - **Given** 多文件 Artifact Bundle 包含 `./app.js`、带内嵌 `<script>` 的 `./icon.svg` 与非法扩展名 `./payload.xml`。  
  - **When** 分别请求合法子资源、`/a/{token}/../../etc/passwd`、`%2e%2e%2fsecret`、直接浏览器导航打开 `./icon.svg` 以及请求 `./payload.xml`。  
  - **Then** `./app.js` 正常返回 `text/javascript; charset=utf-8`；路径穿越请求返回 `HTTP 400`/`404`；直接导航 `./icon.svg` 返回 `Content-Security-Policy: sandbox; default-src 'none'; style-src 'unsafe-inline'` 且脚本不执行；`./payload.xml` 强制降级为 `application/octet-stream` 与 `Content-Disposition: attachment`。

#### AC-4：声明式外部发布目标 SPI、拨号期 SSRF 与故障恢复

- **AC-4.1（签名、Markdown / Artifact 载荷、签名资产拉取与回写）**  
  - **Given** 已启用 `PublishTarget T1`（`auth_type = hmac_sha256`，支持 `markdown` 与 `html_artifact`）并加入空间 `S2` 白名单。  
  - **When** 对含本地图片的 Markdown 节点及多文件 HTML Artifact 节点分别触发 `publish`。  
  - **Then** 接口立即返回 `HTTP 202 Accepted`；Mock Webhook 校验 `X-Budde-Signature-256` 与 `X-Budde-Timestamp` 通过，收到合规 JSON 载荷并通过 `GET /internal-signed-assets/{asset_id}` 成功拉取附件；回写 `external_id`、`external_url` 与 `ext_meta` 后，`delivery_state = idle`、`remote_state = published`；继续编辑节点保存后 `is_stale = true`。

- **AC-4.2（重试幂等、`retryable` 优先级与非法外链拦截）**  
  - **Given** 目标端前两次返回 `HTTP 503` 第三次返回 `200 OK`；另测 `HTTP 503` 携带 `error.retryable = false` 与 `HTTP 422` 携带 `error.retryable = true`；另测返回 `external_url: "javascript:alert(1)"`。  
  - **When** 分别触发投递。  
  - **Then** 常规 `503` 指数退避重试三次且携带完全一致的 `X-Budde-Idempotency-Key` 并收敛成功；`503 + retryable=false` 立即中止；`422 + retryable=true` 严禁重试；恶意 `javascript:` 协议外链被拒收不入库。

- **AC-4.3（拨号期 DNS 重绑定 SSRF 防护与签名资产撤权即时 410）**  
  - **Given** 构造 `TTL=0` DNS 重绑定测试域名（首次解析公网 IP、第二次返回 `169.254.169.254`），以及分别解析至 `100.64.0.10` 和 `::ffff:127.0.0.1` 的目标；另准备一条已签发的 `/internal-signed-assets/{asset_id}` 链接。  
  - **When** 对上述恶意目标执行 `ping` 或发布；对正常目标在签发资产链接后立即软删该节点或将目标移出空间白名单并在 **`≤ 1s`** 内请求该签名资产 URL。  
  - **Then** 三类 SSRF 探测全部在 `DialContext` 环节被阻断且不产生内网 TCP 连接；节点删除或目标撤权后签名资产 URL 在 **`≤ 1s`** 内返回 `HTTP 410 Gone` + `Cache-Control: no-store`。

- **AC-4.4（更新失败保留线上存活态与 Worker 崩溃租约回收）**  
  - **Given** 节点 `N1` 已在 `T1` 发布成功（`remote_state = published`, `external_id = "post_9821"`）。  
  - **When** 场景 A：修改 `N1` 后再次触发 `publish` 且远端返回 `HTTP 422`，随后管理员尝试将 `T1` 移出空间白名单；场景 B：再次触发发布，在 Worker 认领 `pending` 任务后强制终止 Worker 进程。  
  - **Then** 场景 A：`delivery_state` 置为 `failed` 但 `remote_state` 保持 `published`，移除白名单时触发 `409 ACTIVE_PUBLICATIONS_EXIST` 且允许经一次性 `unpublish` 下线远端文章；场景 B：超过 `lease_expires_at` 后租约扫描器自动回收任务并复用同一 `idempotency_key` 重试完成（或可通过 `/cancel` 人工中止），不存在永久 `409 PUBLISH_IN_PROGRESS` 死锁。

#### AC-5：零干扰 UI、MCP 审批闭环与分享管理中心

- **AC-5.1（零配置干净隐藏）**  
  - **Given** 当前空间 `allowed_publish_targets` 为空（或无已启用目标）且无待一次性下线记录。  
  - **When** 打开节点右侧 `288px` 停靠面板、文档顶栏菜单与命令面板。  
  - **Then** 界面不渲染任何外部发布按钮、分区或空状态占位框。

- **AC-5.2（分享管理中心批量吊销与 MCP 审批单复核）**  
  - **Given** 分享管理中心存在 5 条活跃链接；另有一条开启 `require_human_approval_for_mcp_egress = true` 的空间收到 MCP `create_share_link` 请求进入 Agent Inbox（`pending_human_approval`）。  
  - **When** 批量吊销其中 3 条链接；在批准该 MCP 审批单前先关闭空间 `allow_public_share = false`，再尝试点击批准。  
  - **Then** 被批量吊销的 3 条链接 **`≤ 1s`** 返回 `HTTP 410 Gone`、其余 2 条不受影响；审批执行因复核当前策略失败返回 `403 SPACE_EGRESS_FORBIDDEN`，不产生违规分享链接。

### 10.2 里程碑交付映射（严格对齐 `PRD-00 §6.1` `M1–M4`）

| 里程碑 | 本模块（`PRD-05`）交付与协同范围 |
| :--- | :--- |
| **`M1`（文档核心能力）** | 在 `PRD-01` `spaces` 表落位 `egress_policy` 全封闭默认值（`allow_public_share = false`、`allow_share_subtree = false`、`allowed_publish_targets = []`）与 `policy_version` 乐观锁列，搭建 `EgressPolicyGuard` 领域服务骨架 |
| **`M2`（AI 原生协作与正交生命周期）** | 在 `PRD-04` 侧预留 `share`/`publish` 令牌能力位与 Agent Inbox 外发审批单承载结构，对接 `EgressPolicyGuard` 统一主错误码 `SPACE_EGRESS_FORBIDDEN` |
| **`M3`（受控分享与通用外发 — 核心完整交付）** | 完整交付 `SpaceEgressPolicy` 三端强校验与级联/并发防写偏斜、独立只读公开分享网关（`share_links`、合规 `__Secure-` 作用域 Cookie、CSRF 与抗 DoS 限流、单节点/受控子树、实时/固定版本、即时 `≤ 1s` `HTTP 410`）、HTML Artifact 双层沙箱与 `render_token` 实时回查、分享管理中心、声明式 `PublishTarget` Webhook/HTTP SPI（含拨号期 SSRF 防护、Markdown + Artifact 载荷、签名资产即时作废、正交状态机、租约回收与人工取消）、零干扰 UI 隐藏及 MCP 外发工具（`create_share_link`、`revoke_share_link`、`trigger_publish_target`）完整闭环 |
| **`M4`（零锁定同步、审计加固与高阶运维）** | 与 `PRD-06` 导入/快照恢复安全策略重置联调验收、过渡双密钥无停机轮换（`previous_signing_secret_enc` + 双签名头）、异常爆破安全告警与完整审计导出、`Profile B` 独立双域（分享网关 + 并列无父子域沙箱）生产部署模板与可观测性指标 |
