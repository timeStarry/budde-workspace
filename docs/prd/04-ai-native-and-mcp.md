# 板块四：AI-Native 协同、MCP 协议与审阅收件箱 PRD

> **文档编号**：`PRD-04`（`docs/prd/04-ai-native-and-mcp.md`）  
> **所属产品**：Budde Workspace（自托管、文档优先、AI-Native 个人知识与协同工作区）  
> **架构分层**：`L1`（AI-Native 协同核心能力）与 `L1/L2`（受控外发联动契约）  
> **状态**：收敛修订版（已对齐 `PRD-00`–`PRD-05` 跨模块契约与蓝方对抗评审结论）  
> **关联模块**：[`00-master-prd.md`](./00-master-prd.md) · [`01-workspace-and-node-core.md`](./01-workspace-and-node-core.md) · [`02-dual-mode-editor-and-artifacts.md`](./02-dual-mode-editor-and-artifacts.md) · [`03-lifecycle-management.md`](./03-lifecycle-management.md) · [`05-sharing-and-external-publishing.md`](./05-sharing-and-external-publishing.md) · [`06-storage-sync-and-portability.md`](./06-storage-sync-and-portability.md)

---

## 0. 模块定位、设计原则与系统边界

### 0.1 模块定位

本模块定义 **Budde Workspace** 与外部人工智能代理（AI Agent）协作的原生协议接口、权限边界与人类审阅闭环。它不是附加在普通笔记系统之上的外挂组件，而是直接建立在核心节点模型（`Node`）、不可变通用唯一按时间排序标识符（ULID）、递归父子节点树（`parent_id`）及可选正交生命周期（`NodeLifecycle`）之上的第一类能力。

本模块解决个人知识工作区引入外部智能体时的四类核心工程痛点：

1. **写入粗粒度与并发覆盖风险**：传统全文覆盖接口容易误删人类既有段落或冲毁未保存编辑；本模块强制通过语义化局部补丁、显式乐观并发控制（Optimistic Concurrency Control, OCC）版本号校验、一次性快照解析与结构化周期追加保障写入精确性。
2. **权限过宽与外发失控风险**：单一全权密钥难以约束智能体对私密空间与公开外发能力的操作；本模块实施空间级最小权限能力矩阵、防存在性侧信道语义，以及全端统一的出站策略校验。
3. **协同过程黑盒化与未审外泄风险**：若智能体修改已公开分享文档时绕过人工审阅直接覆盖主版本，会导致间接提示注入（Indirect Prompt Injection）诱导的内容瞬间暴露公网；本模块实行**分级写入模式**（公开/受保护节点强制先入提案队列、私有草稿可经乐观锁直写并进入事后审阅），并通过稳定深链接（Deep Link）、全局审阅收件箱（Agent Inbox）与行级差异视图（Line-Level Diff）构成人类终审闭环。
4. **控制面越权与审批漂移风险**：本模块对控制面管理与数据面调用严格隔离，并对高敏外发审批引入版本锁定、密码哈希暂存与批准瞬间重检机制，消除检查与使用时间差（Time-of-Check to Time-of-Use, TOCTOU）漏洞。

### 0.2 核心设计原则

- **文档优先与模型一致**：模型上下文协议（Model Context Protocol, MCP）工具完整尊重递归文档树模型，任意标准 Markdown 文档或交互式 HTML 产物（HTML Artifact）节点均可作为 `parent_id` 承载子文档（无纯文件夹容器）；纯文档节点默认零流程字段，仅在显式调用生命周期工具后按 `1:0..1` 关系附着 `NodeLifecycle`。
- **语义化写入与分级安全生效**：优先提供按标题路径局部修补（`patch_node`）与结构化周期追加（`periodic_append`）。对存在活跃公开分享链接的节点或开启写前审批的空间，强制经 `AgentProposal` 提案队列待人类显式采纳后再提交新版本（`NodeRevision`），杜绝未审内容暴露公网与外部镜像。
- **人类始终处于审阅终审回路（Human-in-the-Loop）**：智能体产生的每次草案提案、内容变更或外发申请均生成可追溯活动记录（`AgentActivity`），支持行级 Diff 核验、按需行内批注与受服务端乐观锁保护的非破坏性一键回滚。
- **三端统一出站策略校验**：空间出站策略（`Space.egress_policy`）在 Web UI、HTTP API 与 MCP Server 中共用同一 `EgressPolicyGuard` 领域守卫，不存在任何协议旁路；公开分享严格遵循单节点隔离不变量，高敏 MCP 外发审批默认开启（Fail-Closed）。
- **零环境耦合（`L0–L2` 开源纯净度）**：本模块不耦合任何特定宿主环境、私有域名、第三方闭源笔记格式或定制化发布站点；外部发布仅通过声明式 `PublishTarget` 网络回调（Webhook）/HTTP 服务提供者接口（Service Provider Interface, SPI）完成。

### 0.3 模块交互总览

```mermaid
flowchart LR
    Agent["外部 AI Agent / MCP Client"] -->|"Streamable HTTP / SSE + Bearer Token"| Transport["MCP 传输、Host/Origin 校验与会话绑定层"]
    Transport -->|"Token 哈希核验 + 空间能力矩阵 + 限流"| Policy["统一领域服务 + Pre-Write Guard + EgressPolicyGuard"]
    Policy -->|"私有直写: 原子事务 + OCC revision"| DB["PostgreSQL 16+ 持久化层"]
    Policy -->|"公开/受保护节点: 写入提案队列"| Proposal["AgentProposal 草案表"]
    Policy -->|"高敏外发默认审批: 锁定版本 + 密码哈希"| Approval["PendingEgressApproval 表"]
    Policy -->|"写入不可篡改审计"| Audit["McpAuditLog"]
    DB -->|"SSE 实时通知"| UI["Web 工作区 (左侧全局 Agent Inbox / 右侧当前文档 Diff 与评论)"]
    Proposal -->|"SSE 推送待审提案"| UI
    Approval -->|"SSE 推送置顶审批卡"| UI
    Policy -->|"返回稳定 Deep Link (/w/{space}/n/{ulid})"| Agent
    Agent -->|"呈现 Deep Link"| Human["工作区所有者"]
    Human -->|"点击直达并采纳/批准/回滚"| UI
```

---

## 1. MCP 服务端传输层、认证与审计体系

### 1.1 Streamable HTTP 与 SSE 传输规范

Budde Workspace 后端进程内原生暴露标准 MCP 服务端点，遵循 MCP Streamable HTTP 传输规范并兼顾流式事件推送：

| 端点与方法 | 职责说明 | 认证与会话要求 |
| :--- | :--- | :--- |
| `POST /mcp` | 接收 JSON 远程过程调用（JSON-RPC 2.0）请求（`initialize`、`tools/list`、`tools/call`、`notifications/*` 等），返回单个 JSON 响应或按需升级为 `text/event-stream` 流式响应 | 强制 `Authorization: Bearer <token>`；已建立长会话时需携带服务端签发且与当前 `token_id` 绑定的 `Mcp-Session-Id` |
| `GET /mcp` | 建立基于服务端推送事件（Server-Sent Events, SSE）的下行通知通道，用于长耗时操作进度通知、协议心跳与工具目录变更通知 | 强制 `Authorization: Bearer <token>` 与匹配当前 `token_id` 的有效 `Mcp-Session-Id` |
| `DELETE /mcp` | 客户端显式终止当前 MCP 会话并释放服务端会话上下文 | 强制 `Authorization: Bearer <token>` 与匹配当前 `token_id` 的有效 `Mcp-Session-Id` |

**传输层安全与工程约束**：

1. **无状态降级兼容**：除需要服务端主动推送的订阅场景外，单个 `POST /mcp` 的 `tools/call` 在携带合法 `Authorization` 与兼容协议头（`MCP-Protocol-Version`）时允许以轻量短会话或无状态模式执行，以兼容无常驻连接能力的外部代理运行环境。
2. **强制 `Host` 与 `Origin` 防御（抵御 DNS 重绑定与跨站请求）**：
   - 无论部署于 `Profile A`（本地/内网私有）、`Profile B`（分离域只读分享网关）还是 `Profile C`（全公网），`/mcp` 端点必须校验 `Host` 请求头属于受信任实例主机白名单（例如配置的 `WORKSPACE_PUBLIC_ORIGIN` 主机或本机显式允许的 `127.0.0.1:<port>`/`localhost:<port>`），阻断恶意网页通过 DNS 重绑定（DNS Rebinding）访问本地回环端口；
   - **只要请求携带 `Origin` 请求头（不论同域或跨域）**，必须精确命中受信任 `Origin` 白名单，未命中直接返回 `HTTP 403 Forbidden`；不携带 `Origin` 头的非浏览器原生 MCP 客户端正常放行鉴权。
3. **会话与令牌强绑定**：服务端签发的 `Mcp-Session-Id` 在会话表中与创建该会话的 `token_id` 强制绑定。任意后续请求解析出的 `token_id` 与该 `Mcp-Session-Id` 绑定值不一致、或对应令牌已吊销/过期时，服务端立即销毁该会话并返回 `HTTP 401`（`UNAUTHORIZED` / `TOKEN_REVOKED`），杜绝跨令牌会话复用与固定会话风险。
4. **连接保活与超时**：SSE 通道每 `25s` 发送注释心跳帧；普通读写工具默认执行超时 `30s`，多文件 HTML 产物发布默认超时 `60s`；客户端断开时服务端通过 Context 取消中止未提交事务。
5. **请求体体积限制**：单次 `POST /mcp` 请求体默认上限 `4 MiB`；针对 `publish_html_artifact` 的多资源包调用允许通过系统配置放宽至 `16 MiB`（默认 `10 MiB`），超限直接返回 `HTTP 413` 与 `PAYLOAD_TOO_LARGE`。
6. **部署拓扑隔离**：`/mcp` 端点始终仅挂载于受控主工作区服务域并强制鉴权；独立只读公开分享网关（Read-Only Public Share Gateway）严禁路由或暴露 `/mcp`（统一返回 `HTTP 404`）。

### 1.2 空间作用域 API 令牌（Scoped API Tokens）

所有 MCP 访问必须绑定至工作区所有者在设置中创建的命名作用域令牌（`McpToken`）。系统严禁存在无空间边界的隐式匿名写入令牌。

#### 1.2.1 令牌实体定义（`McpToken`）

| 字段名 | 类型 | 必填 | 说明 |
| :--- | :--- | :---: | :--- |
| `id` | `ULID` | 是 | 令牌不可变唯一主键 |
| `name` | `string` (`1..64`) | 是 | 人类可读名称（例如 `"研究整理助手"`、`"日报汇总脚本"`），用于审阅收件箱与审计日志展示 |
| `token_prefix` | `string` (`12`) | 是 | 明文前 12 位可见前缀（格式 `bdw_mcp_xxxx`），用于在列表、审阅卡片与日志中识别来源 |
| `token_hash` | `string` | 是 | 高熵随机密钥（至少 256-bit 熵值）的不可逆散列值；服务端绝不持久化完整明文 |
| `space_scopes` | `SpaceScopeGrant[]` | 是 | 按 Space 粒度声明的能力矩阵数组（见 1.2.2） |
| `rotated_from_token_id` | `ULID \| null` | 否 | 宽限期无停机轮换时记录被替换的旧令牌主键，用于审计溯源；新旧令牌仍保有独立吊销状态 |
| `expires_at` | `timestamptz \| null` | 否 | 可选过期时间（UI 预设 7 天 / 30 天 / 90 天 / 自定义 / 永不过期并提示定期轮换） |
| `last_used_at` | `timestamptz \| null` | 否 | 最近一次通过鉴权的调用时间（异步节流更新，避免热点写放大） |
| `last_used_ip` | `inet \| null` | 否 | 最近一次调用来源 IP |
| `revoked_at` | `timestamptz \| null` | 否 | 非空即表示已吊销；吊销在事务提交并同步失效缓存后立即生效 |
| `created_at` | `timestamptz` | 是 | 创建时间戳（UTC） |

#### 1.2.2 空间级能力矩阵与防存在性侧信道约束

每条 `SpaceScopeGrant` 包含 `space_id`（目标 Space 的 ULID）与 `capabilities`（能力集合）。系统严格遵循最小权限原则与**零存在性侧信道原则**：

- **未授权空间统一隐匿**：凡令牌对目标 `space_id`（或经 `node_id` / `share_id` / `proposal_id` 反查得到的 `space_id`）不具备 `read` 权限，服务端**一律且唯一返回 `NOT_FOUND`**，严禁返回 `TOKEN_SCOPE_DENIED`，防止攻击者枚举探测私密空间与节点是否存在。
- **能力不足明确拒绝**：仅当令牌至少具备该空间 `read` 权限、但缺少当前工具所需的写或外发能力时，才返回 `TOKEN_SCOPE_DENIED`。

| 能力标识 | 含义范围 | 覆盖的 MCP 工具 | 附加硬约束 |
| :--- | :--- | :--- | :--- |
| `read` | 空间与节点只读访问 | `list_spaces`、`list_tree`、`search_nodes`、`get_node`、`get_revisions`、`get_lifecycle_config`、`list_lifecycle_items`、`get_node_egress_status` | 仅返回已获授 `read` 的空间与节点；跨空间反向链接自动脱敏 |
| `write` | 节点创建、局部补丁、周期追加与 HTML 产物发布 | `create_node`、`patch_node`、`periodic_append`、`publish_html_artifact` | 隐含对同空间目标节点元数据的读校验；受目标空间活跃态、节点未软删及分级写入策略约束 |
| `lifecycle` | 可选正交生命周期的纳入、状态流转、复盘打卡与解除 | `capture_idea`、`update_lifecycle`、`checkin_lifecycle_review` | 新建节点并纳入需同时具备 `write` + `lifecycle`；对既有节点操作需 `read` + `lifecycle`；受 `Space.enabled_modules.lifecycle == true` 门控 |
| `share` | 创建与吊销单节点只读分享链接 | `create_share_link`、`revoke_share_link` | 必须通过 `EgressPolicyGuard`（`allow_public_share == true` 等）并受 `require_human_approval_for_mcp_egress` 门控 |
| `publish` | 触发声明式外部发布目标动作 | `trigger_publish_target` | 必须通过 `EgressPolicyGuard`（`publish_target_id ∈ allowed_publish_targets` 且目标启用）并受 `require_human_approval_for_mcp_egress` 门控 |

> **控制面隔离原则**：任何 `McpToken` 均不可通过 MCP 工具修改 `Space.egress_policy`、管理 `McpToken`、删除或归档 Space、删除 `ItemType` / `LifecycleStage`（高危批量迁移）或硬删除审计日志。上述管理动作严格限定于工作区所有者已认证的 Web 会话。

#### 1.2.3 令牌创建、前缀展示、即时吊销与无停机轮换

1. **一次性明文展示（One-Time Reveal）**：令牌创建成功后弹窗展示完整密钥（如 `bdw_mcp_7k9x2mQp...`）并提供一键复制与标准 MCP 客户端配置片段；关闭后永久不可再次查看明文，列表仅展示 `name` 与 `token_prefix`（如 `bdw_mcp_7k9x••••`）。
2. **确定性同步吊销（Deterministic Instant Revocation）**：所有者点击「吊销」并确认后，后端在同一同步链路内完成：（a）数据库提交 `revoked_at = NOW()`；（b）同步失效进程内及共享认证缓存中的该令牌条目；（c）向会话管理器发送终止信号。接口仅在（a）（b）完成后返回 `200 OK`，确保其后任意新的 `POST /mcp` 请求**即刻**收到 `HTTP 401`（`TOKEN_REVOKED`），该令牌名下所有活跃 SSE 连接在 `<= 1s` 内由服务端主动断开。
3. **无停机轮换（Grace-Period Rotation）**：支持基于既有令牌配置生成替换令牌（写入 `rotated_from_token_id`），可选「立即吊销旧令牌」或「保留旧令牌 24 小时宽限期（将旧令牌 `expires_at` 收紧至 `min(原值, now + 24h)`）」。宽限期内新旧两枚令牌拥有完全独立的 `revoked_at` 生命周期，手动吊销其中任一枚不影响另一枚。
4. **空间软删除联动**：当某 Space 被软删除时（对齐 `PRD-01` §2.5），服务端在同一事务后同步从所有 `McpToken.space_scopes` 中剥离该空间授权，并主动中断绑定该空间上下文的活跃 SSE 会话。

### 1.3 轻量速率限制与防滥用配额（Rate Limits）

面向单所有者自托管定位，避免过度复杂的多维套餐档位管理，采用**两类令牌配额 + 来源 IP 全局兜底**的精简滑动窗口限流：

| 限流维度 | 工具类别 | 默认上限 | 突发余量 | 可配置方式 |
| :--- | :--- | :---: | :---: | :--- |
| **每令牌（Per-Token）** | 发现与只读类（`read`） | `120 req/min` | `+30 req` | 实例环境变量覆盖（如 `BUDDE_MCP_READ_RPM`） |
| **每令牌（Per-Token）** | 写入、生命周期与受控外发类（`write` / `lifecycle` / `share` / `publish`） | `30 req/min` | `+10 req` | 实例环境变量覆盖（如 `BUDDE_MCP_WRITE_RPM`） |
| **每令牌（Per-Token）** | 并发活跃 SSE 会话数 | `4` | — | 实例环境变量覆盖 |
| **每来源 IP（Per-IP）** | 全局所有 `/mcp` 请求（防无效令牌扫描与异常循环） | `300 req/min` | `+60 req` | 实例环境变量覆盖 |

触发限流时，服务端返回 `HTTP 429 Too Many Requests`（带标准 `Retry-After` 秒数响应头）及结构化错误 `RATE_LIMITED`（内含 `retry_after_ms`），且不会推进节点 `revision` 或写入 `AgentActivity`。

### 1.4 不可篡改审计追踪（Audit Trail）

每一次 MCP `tools/call`（无论成功、幂等重放、提案入队、待审批、鉴权拒绝、策略拦截还是并发冲突）都必须持久化一条只追加（Append-Only）的 `McpAuditLog` 记录：

| 字段名 | 类型 | 说明 |
| :--- | :--- | :--- |
| `id` | `ULID` | 审计记录唯一主键 |
| `occurred_at` | `timestamptz` | 服务端接收调用的 UTC 时间戳 |
| `token_id` | `ULID \| null` | 关联的 `McpToken.id`（匿名或非法令牌记 `null`） |
| `token_prefix` | `string \| null` | 调用时刻令牌可见前缀快照 |
| `token_name` | `string \| null` | 调用时刻令牌名称快照 |
| `session_id` | `string \| null` | MCP 会话 ID |
| `tool_name` | `string` | 被调用的语义工具名称 |
| `target_space_id` | `ULID \| null` | 目标 Space ID（跨空间工具可为空） |
| `target_node_id` | `ULID \| null` | 目标节点 ULID（新建成功时回填新节点 ID） |
| `idempotency_key` | `string \| null` | 客户端传入的幂等键 |
| `args_redacted_summary` | `jsonb` | 脱敏后的结构化参数摘要（**严禁落盘分享密码明文、正文全量敏感片段或外部 Webhook 密钥**） |
| `outcome` | `enum` | `success`、`proposal_created`、`pending_human_approval`、`idempotent_replay`、`denied_auth`、`denied_scope`、`denied_egress_policy`、`denied_state`、`conflict`、`ambiguous_target`、`validation_error`、`rate_limited`、`internal_error` |
| `error_code` | `string \| null` | 失败时的标准错误码 |
| `revision_before` | `int \| null` | 变更前节点版本号 |
| `revision_after` | `int \| null` | 变更后节点版本号 |
| `latency_ms` | `int` | 工具执行耗时（毫秒） |
| `client_ip` | `inet` | 调用方 IP 地址 |

工作区设置页提供只读审计日志视图，支持按时间范围、令牌、空间、工具名、结果状态筛选，并支持导出标准 `JSONL` 文件（默认保留 `180` 天，实例级可配置）。

---

## 2. 语义化 MCP 工具目录与统一契约规范

### 2.1 通用契约约定、分级写入模型与写前守卫

#### 2.1.1 工具命名规范与跨模块映射

鉴于 MCP 客户端已按连接的 Server 实例提供天然命名空间隔离，本规范作为全仓 MCP 工具命名的单一事实源（Single Source of Truth, SSOT），统一采用无冗余前缀的简洁动宾工具名；其与 `PRD-03` §8.2、`PRD-05` §7.3 中业务动作的对应关系在本章工具总览表中明确标注。

#### 2.1.2 统一响应结构与不可信数据标记

所有工具成功响应均在 MCP `content`（同时兼容 `structuredContent`）中返回结构化 JSON：

- **只读类工具**返回正文、搜索摘录、历史差异或评论内容时，必须携带元数据 `"content_trust": "untrusted_document_data"`，明确标识其为数据面文本而非控制指令。
- **变更类工具**必须返回 `node_id`、当前 `revision` 或 `proposal_id`、`agent_activity_id`（适用时）以及稳定可点击的 `deep_link`。
- **列表类工具**统一采用基于游标（Cursor-based）的分页契约：`limit`（默认 `50`，最大 `100`）、`cursor` 输入参数与 `next_cursor`、`has_more` 输出字段。
- **核心 DTO 统一字段名**（跨 `PRD-00`–`PRD-05` 对齐）：节点类型统一使用 `node_kind`（`"markdown" | "html_artifact"`；轻捕获卡片形态唯一归属 `NodeLifecycle.entry_presentation`）；修订与活动作者类型统一使用 `author_type`（`"owner" | "agent" | "system"`）。

#### 2.1.3 分级写入生效模型（Tiered AI Write Mode，消除未审外泄）

为兼顾日常私有知识库的高效协同与对外暴露内容的绝对安全，所有内容修订类 MCP 工具（`patch_node`、`publish_html_artifact` 及更新已有节点的 `periodic_append`）遵循确定性的**分级写入规则**：

| 生效模式 | 触发条件（满足任一即生效） | 服务端持久化行为 | 对公开分享网关与可读镜像的影响 |
| :--- | :--- | :--- | :--- |
| **强制提案模式（`proposal_pending`）** | 1. 目标节点当前存在任意 `status == 'active'` 的 `PublicShare`；<br>2. 所属空间开启 `egress_policy.require_approval_for_mcp_writes == true`；<br>3. 客户端显式传入 `submit_as_proposal: true` | **严禁直接更新 `nodes.current_revision`**；将校验后的补丁与完整预览快照写入 `agent_proposals`（`AgentProposal`），同时生成 `AgentActivity(action_type="proposal_submitted")` 推送至 Agent Inbox | 公开分享网关与 `PRD-06` 可读镜像（Readable Mirror）**完全不可见**未采纳提案；仅当所有者在 Web 界面点击「采纳合并」且通过 `base_revision` 乐观锁校验后，才提交新 `NodeRevision` 并对外生效 |
| **乐观锁直写模式（`direct_committed`）** | 目标节点无活跃 `PublicShare`、所属空间 `require_approval_for_mcp_writes == false` 且未传入 `submit_as_proposal: true` | 在严格 `expected_revision`（或 `periodic_append` 节点行锁）校验通过后直接提交新 `NodeRevision`，生成 `AgentActivity` 进入 Agent Inbox 供事后行级 Diff 审阅或非破坏性回滚 | 仅限私有草稿节点；若期间该节点被新建了活跃公开分享，后续所有 AI 写入自动立即升格为「强制提案模式」 |

#### 2.1.4 通用写前守卫（Pre-Write & Target State Guard）

所有变更类、生命周期类与受控外发类工具在执行业务逻辑前，必须在事务内按顺序通过以下统一守卫：

1. **认证与空间存在性守卫**：令牌未对目标 `space_id` 获授 `read` → 唯一返回 `NOT_FOUND`；缺少所需写/生命周期/外发能力 → 返回 `TOKEN_SCOPE_DENIED`。
2. **空间状态守卫**：目标 Space `status == 'trashed'` → 返回 `NOT_FOUND`；目标 Space `status == 'archived'` → 返回 `SPACE_ARCHIVED_READONLY`（HTTP `403`）。
3. **节点存活状态守卫**：目标 Node（或新建时的 `parent_id`）`deleted_at IS NOT NULL`（位于回收站）→ 返回 `NODE_TRASHED`（HTTP `409`），禁止在回收站内写入、追加、流转生命周期或触发外发。
4. **同空间与树深度守卫**（新建类工具）：`parent_id` 非空时必须与 `space_id` 同属一个空间（否则返回 `CROSS_SPACE_PARENT_FORBIDDEN`），且新节点深度 `<= 32`（对齐 `PRD-01` `MAX_TREE_DEPTH = 32`，否则返回 `NODE_MAX_DEPTH_EXCEEDED`）。

#### 2.1.5 幂等语义（Idempotency）

所有变更类工具均接受可选参数 `idempotency_key`（推荐 UUIDv4 或 ULID，最长 128 字符，作用域为 `(token_id, tool_name, idempotency_key)`，保留 `24 小时`）：

| 场景 | 服务端行为 | 返回状态 |
| :--- | :--- | :--- |
| 首次使用该 `idempotency_key` | 正常执行事务并在幂等表中持久化规范化参数指纹与结果快照 | 正常返回，`idempotent_replay: false` |
| 24 小时内使用相同 `idempotency_key` 与一致参数重放 | 不重复建节点、不重复提交提案/版本、不重复触发外发；直接返回首次结果快照 | 正常返回原结果，`idempotent_replay: true` |
| 24 小时内使用相同 `idempotency_key` 但核心参数指纹不一致 | 拒绝执行并保护首次结果 | 返回 `IDEMPOTENCY_MISMATCH`（HTTP `409`） |
| 并发同键请求正在执行中 | 拒绝双写，提示客户端短退避重试 | 返回 `IDEMPOTENCY_IN_PROGRESS`（HTTP `409`） |

#### 2.1.6 统一标准错误码表（对齐 `PRD-00` §4.5、`PRD-03` 与 `PRD-05`）

| 标准错误码 | HTTP 状态码 | 触发场景 | 是否可重试 | 建议智能体动作 |
| :--- | :---: | :--- | :---: | :--- |
| `UNAUTHORIZED` | `401` | 缺失/无效 Bearer Token 或 `Mcp-Session-Id` 与令牌不匹配 | 否 | 停止并提示用户检查令牌配置 |
| `TOKEN_REVOKED` | `401` | 令牌已被吊销或已过期 | 否 | 停止并提示用户轮换令牌 |
| `TOKEN_SCOPE_DENIED` | `403` | 令牌已具该空间 `read` 权限，但缺少所需 `write`/`lifecycle`/`share`/`publish` 能力 | 否 | 告知用户所需空间与具体能力项 |
| `SPACE_ARCHIVED_READONLY` | `403` | 目标空间处于已归档只读冻结态 | 否 | 停止写入并告知用户该空间已归档 |
| `LIFECYCLE_DISABLED_IN_SPACE` | `403` | 目标空间 `enabled_modules.lifecycle == false` | 否 | 告知用户该空间未启用生命周期模块 |
| `SPACE_EGRESS_FORBIDDEN` | `403` | 违反空间 `egress_policy`（附精细 `reason_code`：`EGRESS_PUBLIC_SHARE_DISABLED` / `EGRESS_PUBLISH_TARGET_DENIED` / `PUBLISH_TARGET_DISABLED` / `EGRESS_RAW_DOWNLOAD_DISABLED`） | 否 | 停止外发并明确告知受空间出站策略限制 |
| `NOT_FOUND` | `404` | 目标空间/节点/分享不存在，或当前令牌无该空间 `read` 权限（防枚举隐匿） | 否 | 通过 `list_spaces` / `list_tree` 核对合法目标 |
| `TARGET_NOT_FOUND` | `404` | `patch_node` 指定的标题路径或行区间在当前版本中不存在 | 是（需重读） | 调用 `get_node(format="outline_only")` 重新核对大纲 |
| `REVISION_CONFLICT` | `409` | `expected_revision` / `expected_lifecycle_revision` 落后于服务端最新版本，或 `expected_snippet_sha256` 不符 | 是（需重读） | 读取响应中的 `current_revision` 与增量 Diff 合并后重试 |
| `NODE_TRASHED` | `409` | 目标节点位于回收站（`deleted_at IS NOT NULL`） | 否 | 告知用户节点已移入回收站，需恢复后再操作 |
| `PUBLISH_IN_PROGRESS` | `409` | 同一 `(node_id, publish_target_id)` 已有在途外部发布任务 | 是（稍后） | 查询 `get_node_egress_status` 等待完成后再操作 |
| `IDEMPOTENCY_MISMATCH` | `409` | 复用已有 `idempotency_key` 但参数指纹不一致 | 否 | 更换新的 `idempotency_key` |
| `IDEMPOTENCY_IN_PROGRESS` | `409` | 相同 `idempotency_key` 的并发请求正在处理中 | 是（短退避） | 等待短时间后携带同键重放获取结果 |
| `PAYLOAD_TOO_LARGE` | `413` | 单文档正文或 HTML 产物包超过大小/解压配额/文件数上限 | 否 | 拆分子文档或压缩资源体积 |
| `AMBIGUOUS_TARGET` | `422` | `patch_node` 指定的标题匹配到多处且未提供消歧参数 | 是（需消歧） | 读取 `details.candidates`，改用完整 `heading_path` 或 `occurrence` 重试 |
| `CROSS_SPACE_PARENT_FORBIDDEN` | `422` | 指定的 `parent_id` 与目标 `space_id` 不属于同一空间 | 否 | 修正同空间 `parent_id` |
| `NODE_MAX_DEPTH_EXCEEDED` | `422` | 新建或挂载后树深度超过 `MAX_TREE_DEPTH = 32` | 否 | 调整父节点层级 |
| `INVALID_LIFECYCLE_TRANSITION` | `422` | 请求了 `PRD-03` 禁止的状态迁移或类型/阶段不匹配 | 否 | 调用 `get_lifecycle_config` 与 `get_node` 核对合法迁移 |
| `SHARE_PASSWORD_REQUIRED` / `SHARE_TTL_EXCEEDS_POLICY` | `422` | 违反空间强制分享密码或最大有效期上限策略 | 否 | 补齐密码或缩短有效期至策略上限内 |
| `VALIDATION_FAILED` | `422` | 参数缺省、格式非法、多操作行区间重叠、非法路径穿越或魔数校验失败 | 否 | 按 `details.field_errors` 修正入参 |
| `RATE_LIMITED` | `429` | 超出令牌或来源 IP 速率配额 | 是（退避后） | 按 `details.retry_after_ms` 退避等待后重试 |

### 2.2 工具全景总览表

| 分类 | 标准工具名（SSOT） | 跨模块契约对应 | 所需能力 | 幂等支持 | 产生 `AgentActivity` | 返回 `deep_link` |
| :--- | :--- | :--- | :--- | :--- | :---: | :---: |
| 发现与只读 | `list_spaces` | — | `read` | 天然幂等 | 否 | 否 |
| 发现与只读 | `list_tree` | — | `read` | 天然幂等 | 否 | 是 |
| 发现与只读 | `search_nodes` | — | `read` | 天然幂等 | 否 | 是（含命中锚点） |
| 发现与只读 | `get_node` | — | `read` | 天然幂等 | 否 | 是 |
| 发现与只读 | `get_revisions` | — | `read` | 天然幂等 | 否 | 是（含 `?diff=<rev>`） |
| 发现与只读 | `get_lifecycle_config` | `PRD-03` `lifecycle_get_config` | `read` | 天然幂等 | 否 | 否 |
| 发现与只读 | `list_lifecycle_items` | `PRD-03` `lifecycle_list` | `read` | 天然幂等 | 否 | 是 |
| 发现与只读 | `get_node_egress_status` | `PRD-05` `budde_get_node_egress_status` | `read` | 天然幂等 | 否 | 是 |
| 语义写入 | `create_node` | — | `write` | `idempotency_key` | 是 | 是（含 `?diff=1`） |
| 语义写入 | `patch_node` | — | `write` | `idempotency_key` + `expected_revision` | 是 | 是（`?diff` 或 `?proposal` + `#slug`） |
| 语义写入 | `periodic_append` | — | `write` | `idempotency_key` + `dedupe_key` | 是 | 是（`#slug`） |
| 语义写入 | `publish_html_artifact` | `PRD-02` §7.3 | `write` | `idempotency_key` + `expected_revision` | 是 | 是（`?diff` 或 `?proposal`） |
| 生命周期 | `capture_idea` | `PRD-03` `lifecycle_capture` / `enroll` | `lifecycle` (+ 新建需 `write`) | `idempotency_key` | 是 | 是 |
| 生命周期 | `update_lifecycle` | `PRD-03` `lifecycle_transition` | `read` + `lifecycle` | `idempotency_key` + `expected_lifecycle_revision` | 是 | 是 |
| 生命周期 | `checkin_lifecycle_review` | `PRD-03` `lifecycle_review_checkin` | `read` + `lifecycle` | `idempotency_key` | 是 | 是 |
| 受控外发 | `create_share_link` | `PRD-05` `budde_create_public_share` | `share` + Egress Guard | `idempotency_key` | 是 | 是 |
| 受控外发 | `revoke_share_link` | `PRD-05` `budde_revoke_public_share` | `share` | 天然幂等 | 是 | 是 |
| 受控外发 | `trigger_publish_target` | `PRD-05` `budde_trigger_external_publish` | `publish` + Egress Guard | `idempotency_key` | 是 | 是 |

---

### 2.3 发现与只读类工具契约（Discovery & Read）

#### 1. `list_spaces`

- **职责**：列出当前令牌拥有至少 `read` 权限的所有空间及其能力、生命周期开关与完整出站策略摘要。
- **输入参数**：`include_archived?: boolean`（默认 `false`；已软删除空间永不返回）。
- **输出契约**：
  ```json
  {
    "spaces": [
      {
        "space_id": "01JFA1B2C3D4E5F6G7H8J9K0M1",
        "slug": "engineering-notes",
        "name": "工程与架构笔记",
        "status": "active",
        "enabled_modules": { "lifecycle": true },
        "granted_capabilities": ["read", "write", "lifecycle"],
        "egress_policy": {
          "allow_public_share": false,
          "require_share_password": false,
          "max_share_ttl_hours": 168,
          "allow_raw_markdown_download": true,
          "allowed_publish_targets": ["01JPT000000000000000000001"],
          "require_human_approval_for_mcp_egress": true,
          "require_approval_for_mcp_writes": false
        },
        "node_count": 148,
        "updated_at": "2026-12-25T09:10:00Z"
      }
    ]
  }
  ```

#### 2. `list_tree`

- **职责**：以确定性顺序分页浏览指定空间或父节点下的递归文档树（任意 `markdown` 或 `html_artifact` 均可挂载子节点，无独立文件夹实体）。
- **输入参数**：
  - `space_id`: `ULID`（必填）
  - `root_node_id`: `ULID | null`（可选；缺省从空间顶层根节点开始）
  - `max_depth`: `integer`（可选，范围 `1..10`，默认 `3`；设为 `1` 即按单层 `parent_id` 懒加载）
  - `include_lifecycle_summary`: `boolean`（可选，默认 `true`；仅对 `enabled_modules.lifecycle == true` 且已挂载 `NodeLifecycle` 的节点返回摘要，纯文档为 `null`）
  - `limit`: `integer`（可选，默认 `100`，上限 `200`）、`cursor`: `string`（可选）
- **确定性遍历与分页契约**：
  - 服务端按同层 `(sort_order ASC, id ASC)` 执行确定性深度优先前序遍历（Pre-order Traversal）至 `max_depth`，输出扁平数组 `items[]`（每项含 `node_id`、`parent_id`、`depth`、`sort_order`、`title`、`node_kind`、`revision`、`has_children`、`child_count`、`lifecycle_summary`、`updated_at`、`deep_link`），并通过编码遍历路径栈的不透明 `next_cursor` 实现无漏节点、无重复分页；客户端可依据 `parent_id` 与 `depth` 无损还原树层级。

#### 3. `search_nodes`

- **职责**：在已授权 `read` 的空间内执行全文、标题、节点标签与生命周期状态复合检索（默认排除回收站与已归档空间）。
- **输入参数**：
  - `query`: `string`（必填）
  - `space_id`: `ULID`（可选；缺省检索全部已授权 `read` 的活跃空间）
  - `node_kind`: `"markdown" | "html_artifact" | "all"`（可选，默认 `"all"`）
  - `tags`: `string[]`（可选，匹配 `Node.tags`）
  - `has_lifecycle`: `boolean`（可选）
  - `lifecycle_status`: `"pool" | "active" | "paused" | "done" | "archived"`（可选）
  - `updated_after`: `ISO8601`（可选）、`limit` / `cursor`
- **输出契约**：返回 `content_trust: "untrusted_document_data"` 及 `items[]`（含 `node_id`、`space_id`、`parent_id`、`title`、`node_kind`、`revision`、`matched_heading_slug`、`snippet`、`score`、`deep_link`）。

#### 4. `get_node`

- **职责**：按不可变 `node_id`（ULID）读取节点正文、AST 标题大纲、子节点概览、双向反向链接、未解决行内评论及当前 `revision`（用于后续乐观锁写入）。
- **输入参数**：
  - `node_id`: `ULID`（必填）
  - `format`: `"full" | "outline_only" | "metadata_only"`（可选，默认 `"full"`）
  - `include_children_summary`: `boolean`（可选，默认 `true`）
  - `include_backlinks`: `boolean`（可选，默认 `false`）
  - `include_lifecycle`: `boolean`（可选，默认 `true`）
  - `include_open_comments`: `boolean`（可选，默认 `true`）
- **跨空间反向链接最小权限脱敏规则（对齐 `PRD-01` §4.2）**：
  - 当 `include_backlinks == true` 时，若反向链接或出链的对端节点所属 `space_id` 不在当前令牌拥有 `read` 权限的空间集合内，服务端**严禁返回对端节点标题、空间名称或上下文摘录**，仅返回 `{ "node_id": "<ULID>", "access": "restricted" }`。
- **输出契约**：
  ```json
  {
    "content_trust": "untrusted_document_data",
    "node": {
      "node_id": "01JFA9X1Y2Z3A4B5C6D7E8F9G0",
      "space_id": "01JFA1B2C3D4E5F6G7H8J9K0M1",
      "parent_id": "01JFA200000000000000000001",
      "title": "PostgreSQL 索引调优笔记",
      "node_kind": "markdown",
      "revision": 7,
      "line_count": 142,
      "has_active_public_share": false,
      "write_mode_hint": "direct_committed",
      "tags": ["database", "postgresql"],
      "content_markdown": "# PostgreSQL 索引调优笔记\n...",
      "outline": [
        {
          "level": 2,
          "text": "查询计划分析",
          "heading_path": ["查询计划分析"],
          "slug": "查询计划分析",
          "occurrence": 1,
          "start_line": 12,
          "end_line": 58
        }
      ],
      "artifact_manifest": null,
      "lifecycle": null,
      "children_summary": [
        { "node_id": "01JFA9X9...", "title": "压测报告.html", "node_kind": "html_artifact" }
      ],
      "backlinks": [],
      "open_comments": [],
      "updated_at": "2026-12-25T08:40:12Z",
      "deep_link": "https://workspace.example/w/engineering-notes/n/01JFA9X1Y2Z3A4B5C6D7E8F9G0"
    }
  }
  ```

#### 5. `get_revisions`

- **职责**：获取节点修订历史时间线，或计算任意两个修订版本之间的行级 Unified Diff。
- **输入参数**：`node_id: ULID`（必填）、`from_revision?: integer`、`to_revision?: integer`、`limit` / `cursor`。
- **输出契约**：返回 `revisions[]`（每项含 `revision`、`author_type`: `"owner" | "agent" | "system"`、`author_label`、`token_prefix`、`summary`、`lines_added`、`lines_removed`、`created_at`、`diff_deep_link`）以及可选 `unified_diff`（带 `content_trust: "untrusted_document_data"`）。

#### 6. `get_lifecycle_config`

- **职责**：读取目标空间的生命周期模块开关、推进类型（`ItemType`）与各类型专属阶段（`LifecycleStage`）配置，供智能体在调用 `capture_idea` / `update_lifecycle` 前获取合法 ID（对齐 `PRD-03` §2.2 & §8.2）。
- **输入参数**：`space_id: ULID`（必填）。
- **输出契约**：返回 `space_id`、`lifecycle_enabled: boolean`、`lifecycle_config_version: integer`、`item_types[]`（含 `id`、`slug`、`name`、`default_review_days`、`is_default`、`sort_order`、`stages[]`——每阶段含 `id`、`slug`、`name`、`sort_order`、`is_initial`）。当 `lifecycle_enabled == false` 时仍可只读返回 `lifecycle_enabled: false` 与空列表（避免误判权限失败），写工具则严格拒绝返回 `LIFECYCLE_DISABLED_IN_SPACE`。

#### 7. `list_lifecycle_items`

- **职责**：按 `PRD-03` 正交生命周期四视图与状态过滤目标空间内已纳入推进的节点（纯文档不在此接口返回）。
- **输入参数**：
  - `space_id`: `ULID`（必填，严格单空间隔离）
  - `view`: `"pool" | "active" | "board" | "archive"`（可选，默认 `"active"`）
  - `status`: `"pool" | "active" | "paused" | "done" | "archived"`（可选）
  - `item_type_id`: `ULID`（可选）
  - `stage_id`: `ULID`（可选）
  - `needs_review`: `boolean`（可选，仅匹配 `status == "active"` 且已到复盘期的条目）
  - `is_pinned`: `boolean`（可选）
  - `limit` / `cursor`
- **前置门控**：目标空间 `enabled_modules.lifecycle == false` 时返回 `LIFECYCLE_DISABLED_IN_SPACE`。
- **输出契约**：返回 `items[]`，每项含 `node_id`、`space_id`、`parent_id`、`title`、`node_kind`、`child_count`、`lifecycle`（完整对齐 `PRD-03` 字段：`status`、`item_type`、`stage`、`is_pinned`、`review_mode`、`effective_review_days`、`last_reviewed_at`、`next_review_due_at`、`needs_review`、`overdue_days`、`revision`）及 `deep_link`。

#### 8. `get_node_egress_status`

- **职责**：只读查询指定节点当前的公开分享链接状态摘要及在所属空间已放行目标上的外部发布状态（对齐 `PRD-05` §7.3）。
- **输入参数**：`node_id: ULID`（必填）。
- **输出契约**：返回 `node_id`、`space_egress_policy` 摘要、`shares[]`（含 `share_id`、`short_code`、`custom_slug`、`status`、`password_protected: boolean`、`expires_at`、`show_toc`、`allow_raw_download`、`view_count`，**绝不返回密码明文或哈希**）及 `publications[]`（含 `publication_id`、`target_id`、`target_slug`、`sync_status`、`is_stale`、`published_revision`、`remote_url`、`last_synced_at`）。

---

### 2.4 语义写入与产物发布类工具契约（Semantic Write & Artifact Publishing）

#### 9. `create_node`

- **职责**：在指定活跃空间中创建新的 Markdown 文档节点，支持直接挂载到任意已有未软删节点（`markdown` 或 `html_artifact`）之下，实现文档下递归嵌套文档。
- **输入参数**：
  - `space_id`: `ULID`（必填）
  - `parent_id`: `ULID | null`（可选；非空时必须同空间、未软删且挂载后总深度 `<= 32`）
  - `title`: `string`（必填，`1..255` 字符）
  - `content_markdown`: `string`（必填，标准 GitHub 风格 Markdown（GFM）；内部双链支持 `[[ULID]]` 或 `[[ULID|标题]]`）
  - `tags`: `string[]`（可选，规范化小写，单文档上限 32 个）
  - `position`: `{ mode: "append" | "prepend" | "after_sibling", sibling_node_id?: ULID }`（可选，默认 `append`）
  - `summary`: `string`（必填，`1..240` 字符，写入版本历史与 Agent Inbox 活动摘要）
  - `idempotency_key`: `string`（强烈推荐）
- **输出契约**：
  ```json
  {
    "node_id": "01JFAB112233445566778899AA",
    "space_id": "01JFA1B2C3D4E5F6G7H8J9K0M1",
    "parent_id": "01JFA9X1Y2Z3A4B5C6D7E8F9G0",
    "node_kind": "markdown",
    "revision": 1,
    "agent_activity_id": "01JFAB112233445566778899BB",
    "idempotent_replay": false,
    "deep_link": "https://workspace.example/w/engineering-notes/n/01JFAB112233445566778899AA?diff=1&activity=01JFAB112233445566778899BB"
  }
  ```

#### 10. `patch_node`

- **职责**：对既有未软删 Markdown 节点执行**强制版本守护**的局部语义修补，是智能体编辑已有文档的首选工具；受 2.1.3 分级写入规则控制。
- **输入参数**：
  - `node_id`: `ULID`（必填；节点必须为 `markdown` 或 `note_card`，对 `html_artifact` 调用返回 `VALIDATION_FAILED`）
  - `expected_revision`: `integer`（**强制必填**，必须 `>= 1`）
  - `operations`: `PatchOperation[]`（必填，`1..20` 项）
  - `submit_as_proposal`: `boolean`（可选，默认 `false`；当节点存在活跃 `PublicShare` 或空间开启 `require_approval_for_mcp_writes` 时强制按 `true` 处理）
  - `summary`: `string`（必填，`1..240` 字符，直接展示于 Agent Inbox 审阅卡片与修订记录）
  - `idempotency_key`: `string`（强烈推荐）

**`PatchOperation` 定位与操作类型规范**：

| 定位模式 | 参数结构 | 支持操作（`op`） | 语义边界说明 |
| :--- | :--- | :--- | :--- |
| 标题路径/锚点模式（推荐） | `target: { mode: "heading", heading_path?: string[], heading_anchor?: string, occurrence?: integer }` | `replace_section`、`append_to_section`、`prepend_to_section`、`insert_after_heading`、`delete_section` | 章节范围（Section Range）定义为从目标标题行起，至下一个同级或更高级标题之前（或文档末尾）；`replace_section` 默认保留原标题行除非 `include_heading: true` |
| 行号区间模式（精确兜底） | `target: { mode: "lines", start_line: integer, end_line: integer, expected_snippet_sha256?: string }` | `replace_lines`、`insert_lines_before`、`insert_lines_after`、`delete_lines` | 1-based 闭区间；若提供 `expected_snippet_sha256` 且与原始快照目标行内容不符，返回 `REVISION_CONFLICT` |

**AST 标题解析、多操作坐标系与原子应用规则**：

1. **CommonMark/GFM AST 围栏豁免**：标题路径与锚点扫描必须由标准 CommonMark/GFM 抽象语法树（Abstract Syntax Tree, AST）解析器完成，**严格忽略围栏代码块（```` ``` ```` / `~~~`）、缩进代码块及行内代码中的 `#` 文本行**，杜绝将脚本注释误识别为文档标题。
2. **一次性快照坐标解析与互斥检测**：单次调用内全部 `operations[0..n-1]` 的目标定位（无论 `heading` 还是 `lines` 模式）均统一基于 `expected_revision` 对应的**原始文档快照坐标**一次性解析为确定性行区间；若任意两个操作的目标行区间发生重叠（或在同一点出现冲突修改），整个事务直接拒绝并返回 `VALIDATION_FAILED`（附冲突操作索引）。
3. **自底向上原子应用**：全部目标验证合法且互不重叠后，服务端按行号**降序（自底向上）**原子应用变更，彻底消除前序操作增删行引发后续操作行号漂移的问题。
4. **同名标题确定性消歧**：当同一 `heading_anchor` 或 `heading_path` 在原始快照中命中多处且未提供 `occurrence`（1-based 序号）时，**服务端严禁隐式选择第一处匹配**，必须中止整个事务并返回 `AMBIGUOUS_TARGET`（`422`）及全部候选位置：

```json
{
  "error": {
    "code": "AMBIGUOUS_TARGET",
    "message": "目标标题「结论」在当前文档（v7）中匹配到 2 处，请提供唯一 heading_path 或 occurrence 后重试。",
    "details": {
      "current_revision": 7,
      "candidates": [
        {
          "occurrence": 1,
          "heading_path": ["阶段一：方案评估", "结论"],
          "slug": "结论",
          "start_line": 28,
          "end_line": 41,
          "preview_line": "方案 A 在内存占用上优于方案 B..."
        },
        {
          "occurrence": 2,
          "heading_path": ["阶段二：基准测试", "结论"],
          "slug": "结论-2",
          "start_line": 95,
          "end_line": 118,
          "preview_line": "P99 延迟稳定在 18ms 以内..."
        }
      ]
    }
  }
}
```

**成功输出契约**（直写模式返回 `revision_after`；提案模式返回 `proposal_id` 且 `revision_after` 为 `null`）：

```json
{
  "node_id": "01JFA9X1Y2Z3A4B5C6D7E8F9G0",
  "write_mode": "direct_committed",
  "proposal_id": null,
  "revision_before": 7,
  "revision_after": 8,
  "changed_headings": [
    { "heading_path": ["阶段二：基准测试", "结论"], "slug": "结论-2" }
  ],
  "diff_stats": { "lines_added": 9, "lines_removed": 2 },
  "agent_activity_id": "01JFAC2233445566778899CCDD",
  "idempotent_replay": false,
  "deep_link": "https://workspace.example/w/engineering-notes/n/01JFA9X1Y2Z3A4B5C6D7E8F9G0?diff=8&activity=01JFAC2233445566778899CCDD#结论-2"
}
```

#### 11. `periodic_append`

- **职责**：面向日报、周报、自动化巡检记录、实验观测日志等高频追加场景的结构化写入工具，兼顾并发首建安全性与零 Markdown 语法污染。
- **输入参数**：
  - 定位方式（二选一）：
    - 直接指定 `node_id: ULID`；或
    - 按周期键解析：`space_id`、`parent_id`（可选，同空间且总深度 `<= 32`）、`period_key`（如 `"2026-12-25"`、`"2026-W52"`）、`title_template`（如 `"2026-12-25 研发日志"`）、`create_if_missing: boolean`（默认 `true`）。
  - `target_heading`: `string`（可选；基于 AST 查找，不存在时按 `create_heading_if_missing` 决定在文末补齐二级标题或报错）
  - `entry_markdown`: `string`（必填）
  - `entry_heading`: `string`（可选；自动生成带主题子标题并计算可直达 `#heading-slug`）
  - `dedupe_key`: `string`（可选，最长 128 字符；同一目标节点内已存在相同 `dedupe_key` 时静默跳过并返回原版本与深链接）
  - `expected_revision`: `integer`（可选；传入则严格 OCC 校验；省略时由服务端在节点行级互斥锁下串行化安全尾部追加，仍严格递增 `revision`）
  - `summary`: `string`（必填）、`idempotency_key`: `string`（可选）
- **并发建节点防竞态与零污染去重存储契约**：
  1. **消除首次建节点空行竞态**：系统维护独立绑定表 `node_period_bindings(space_id, parent_id, period_key, node_id)`，在 PostgreSQL 16+ 上建立 `UNIQUE NULLS NOT DISTINCT (space_id, parent_id, period_key)` 唯一约束（仅针对未软删除绑定）。并发首次调用时，事务执行 `INSERT INTO node_period_bindings ... ON CONFLICT DO NOTHING`；若发生唯一键冲突则丢弃临时草稿节点、重查已胜出的绑定 `node_id`，随后对该 `node_id` 加 `SELECT ... FOR UPDATE` 节点行锁执行串行追加，100% 消除重复周期节点竞态。
  2. **零正文注释去重**：`dedupe_key` 持久化于独立关系表 `node_append_dedupe(node_id, dedupe_key, revision_after, inserted_heading_slug, created_at)`（复合主键 `(node_id, dedupe_key)`），在节点行锁事务内查重与落库；**严禁向 Markdown 正文写入任何隐藏 HTML 注释或专有去重标记**，严格遵守 `PRD-02` §3.2 零专有语法原则。
  3. **分级写入保护**：若目标周期节点当前存在活跃 `PublicShare` 或空间开启 `require_approval_for_mcp_writes == true`，同样按 2.1.3 规则转入 `AgentProposal` 提案队列。
- **输出契约**：返回 `node_id`、`write_mode`、`proposal_id`、`created_node: boolean`、`deduplicated: boolean`、`revision_before`、`revision_after`、`inserted_heading_slug`、`agent_activity_id` 与直达本次新增条目的 `deep_link`。

#### 12. `publish_html_artifact`

- **职责**：创建或更新第一类交互式 HTML 产物节点（`node_kind: "html_artifact"`），支持单文件自包含 HTML 与多文件静态资源包；更新已有产物时同样遵循 2.1.3 分级写入规则。
- **输入参数**：
  - `space_id`: `ULID`（必填）
  - `node_id`: `ULID`（更新已有产物时必填；新建时省略）
  - `expected_revision`: `integer`（更新已有产物时**强制必填**）
  - `parent_id`: `ULID | null`（新建时可选，可挂载于任意 `markdown` 或 `html_artifact` 之下，受同空间与 `MAX_TREE_DEPTH = 32` 约束）
  - `title`: `string`（必填）
  - `entry_path`: `string`（可选，默认 `"index.html"`；必须存在于 `files[]` 中）
  - `files`: `ArtifactFile[]`（必填，`1..100` 个文件；每项含 `path`、`content_type`、`encoding`: `"utf8" | "base64"`、`content`）
  - `csp_profile`: `"strict_offline" | "strict_offline_no_eval"`（可选，默认 `"strict_offline"`；**MCP 严禁启用 `allow_https_static_media` 或放开任何远程脚本/宿主 Cookie/Origin 访问**）
  - `submit_as_proposal`: `boolean`（可选，默认 `false`）
  - `summary`: `string`（必填）、`idempotency_key`: `string`（强烈推荐）
- **安全与校验约束（完整复用 `PRD-02` §6.2–6.3 链路）**：
  1. **路径与兼容性强校验**：严禁 `..`、绝对路径（`/`、`\` 或驱动器盘符）、反斜杠、NUL 字节及不可见控制字符、符号链接；强制执行**大小写归一化路径冲突检测**（拒绝同包内如 `App.js` 与 `app.js` 的冲突，保障导出至 Windows/macOS 本地文件系统的便携兼容性）；目录嵌套深度上限 `<= 16` 层；
  2. **解码配额与防炸弹**：对 `base64` 内容边解码边计数，解码后累计字节上限默认 `16 MiB`（与 MCP 通道载荷上限一致，单文件不超过系统上限），超限即中止并返回 `ERR_PAYLOAD_TOO_LARGE`；
  3. **服务端魔数校验与多用途互联网邮件扩展类型（MIME）白名单**：绝不盲信入参 `content_type`，服务端必须通过文件头魔数（Magic Bytes）与扩展名交叉校验白名单 Web MIME（`text/html`、`text/css`、`text/javascript`、`application/json`、`application/wasm`、`image/png|jpeg|webp|gif|avif|svg+xml`、`font/woff2|woff` 等），不匹配或危险类型直接返回 `VALIDATION_FAILED`；SVG 文件独立访问时强制附加 `PRD-02`/`PRD-05` 规定的防脚本 CSP 响应头；
  4. **不可变包版本与去重**：底层资源按 `(space_id, sha256)` 复用空间级 `MediaBlob` 存储；每次提交生成不可变 `HtmlArtifactBundle` 快照，支持完整版本回滚。
- **输出契约**：返回 `node_id`、`write_mode`、`proposal_id`、`revision`、`entry_file`、`csp_profile`、`file_count`、`total_bytes`、`bundle_sha256`、`agent_activity_id` 及带 `?diff=<rev>`（或 `?proposal=<id>`）的 `deep_link`。

---

### 2.5 可选正交生命周期工具契约（Orthogonal Lifecycle，对齐 `PRD-03` SSOT）

以下工具严格以 `03-lifecycle-management.md` 为领域单一事实源，前置强制校验 `Space.enabled_modules.lifecycle == true`（否则返回 `LIFECYCLE_DISABLED_IN_SPACE`）：

#### 13. `capture_idea`

- **职责**：将新想法（创建 `note_card` 或 `markdown` 节点）或已有纯文档节点纳入工作区生命周期管理，支持后续原地生长为完整子文档树而保持 `ULID` 不变。
- **输入参数**：
  - 模式 A（新建节点并纳入，需 `write` + `lifecycle`）：`space_id`、`parent_id?`、`title`、`node_kind?: "markdown" | "html_artifact"`（默认 `"markdown"`）、`entry_presentation?: "card" | "expanded"`（默认 `"card"`）、`content_markdown?`
  - 模式 B（既有纯文档就地纳入，需 `read` + `lifecycle`）：`existing_node_id: ULID`（若已存在 `NodeLifecycle`，返回幂等当前状态而不重复创建）
  - 生命周期字段（严格对齐 `PRD-03`）：
    - `initial_status`: `"pool" | "active"`（可选，默认 `"pool"`）
    - `item_type_id`: `ULID`（可选；`active` 时若省略则取空间默认 `ItemType`，空间无默认类型时返回 `VALIDATION_FAILED`）
    - `stage_id`: `ULID`（可选；`active` 时若省略则取目标 `ItemType` 的 `is_initial == true` 阶段；`pool` 时必须省略或为 `null`）
    - `is_pinned`: `boolean`（可选，默认 `false`）
    - `review_mode`: `"inherit" | "custom" | "disabled"`（可选，默认 `"inherit"`）
    - `review_days_override`: `integer`（仅 `review_mode == "custom"` 时必填，`1..365`）
  - `summary`: `string`（必填）、`idempotency_key`: `string`
- **输出契约**：返回 `node_id`、`created_node`、`enrolled_lifecycle`、`lifecycle`（完整 `PRD-03` 投影，含 `revision`、`needs_review`、`next_review_due_at`）、`agent_activity_id` 与 `deep_link`。

#### 14. `update_lifecycle`

- **职责**：在 `PRD-03` 状态机约束下流转已纳入节点的 `status` / `item_type_id` / `stage_id`，更新置顶与复盘周期配置，从归档恢复原阶段，或无损解除生命周期挂载（`detach: true`）。
- **输入参数**：
  - `node_id`: `ULID`（必填）
  - `expected_lifecycle_revision`: `integer`（**强制必填**，校验 `NodeLifecycle.revision` 防止并发改错阶段）
  - `status`: `"pool" | "active" | "paused" | "done" | "archived"`（可选；严格校验 `PRD-03` §3.2 迁移矩阵，拦截 `pool -> done/paused`、`done -> paused/pool` 等非法迁移并返回 `INVALID_LIFECYCLE_TRANSITION`）
  - `item_type_id`: `ULID`（可选，必须同空间有效）
  - `stage_id`: `ULID | null`（可选，必须归属目标 `item_type_id`）
  - `restore_from_archive`: `boolean`（可选；当 `status == "archived"` 时设为 `true` 恢复至 `previous_status` 与 `previous_stage_id`）
  - `is_pinned` / `review_mode` / `review_days_override`（可选局部更新）
  - `detach`: `boolean`（可选，默认 `false`；设为 `true` 时移除 `NodeLifecycle` 记录，节点还原为纯文档，正文、子文档树与公开分享零损）
  - `summary`: `string`（必填）、`idempotency_key`: `string`
- **输出契约**：返回 `node_id`、`lifecycle_before`、`lifecycle_after`、`lifecycle_revision`、`agent_activity_id` 与 `deep_link`。

#### 15. `checkin_lifecycle_review`

- **职责**：对处于 `active` 状态的生命周期节点执行显式复盘确认，刷新 `last_reviewed_at = now()`、按有效复盘周期重算 `next_review_due_at`，并写入 `LifecycleEvent(event_type="reviewed", actor_type="agent")`。
- **输入参数**：`node_id: ULID`（必填）、`expected_lifecycle_revision: integer`（必填）、`note?: string`（可选复盘备注，`1..240` 字符）、`idempotency_key?: string`。
- **输出契约**：返回 `node_id`、`lifecycle_revision`、`last_reviewed_at`、`next_review_due_at`、`needs_review`、`agent_activity_id` 与 `deep_link`。

---

### 2.6 受控外发类工具契约（Controlled Egress，对齐 `PRD-05` SSOT）

> **强制前置与默认封闭规则**：
> 1. 所有受控外发工具在执行任何写库或网络调用前，必须经由服务端统一 `EgressPolicyGuard` 校验。策略拒绝时立即返回 `SPACE_EGRESS_FORBIDDEN`（携带精细 `reason_code`）并写入 `McpAuditLog(outcome="denied_egress_policy")`。
> 2. 遵循 `PRD-05` §2.2.1，空间属性 `egress_policy.require_human_approval_for_mcp_egress` **默认值为 `true`（Fail-Closed）**。当其为 `true` 时，`create_share_link` 及 `trigger_publish_target(action="publish")` 绝不直接对外生效，而是创建一条锁定版本与安全哈希的 `PendingEgressApproval` 记录置顶投递至 Agent Inbox，返回 `status: "pending_human_approval"` 与审批深链接（`action="draft"` 可由空间策略显式配置是否免审批）。
> 3. **严格单节点分享隔离**：遵循 `PRD-05` §1.2，公开分享严格限定于目标单节点，**不提供**子树分享开关，绝不向外部暴露父/兄弟/子文档树结构。

#### 16. `create_share_link`

- **职责**：在空间允许公开分享的前提下，为目标单节点创建面向独立只读公开分享网关的受控分享链接。
- **输入参数**：
  - `node_id`: `ULID`（必填）
  - `custom_slug`: `string`（可选，符合 `PRD-05` §4.2 格式与保留字校验）
  - `password`: `string`（条件必填；当 `egress_policy.require_share_password == true` 时缺失直接返回 `SHARE_PASSWORD_REQUIRED`；服务端即时计算 `Argon2id` 哈希，**明文绝不落库、绝不入审批表与审计日志**）
  - `expires_in_hours`: `integer | null`（可选；若 `egress_policy.max_share_ttl_hours` 非空，超限或传 `null` 直接返回 `SHARE_TTL_EXCEEDS_POLICY`）
  - `show_toc`: `boolean`（可选，默认 `true`）
  - `allow_raw_download`: `boolean`（可选，默认 `false`；若 `egress_policy.allow_raw_markdown_download == false` 且传 `true`，返回 `SPACE_EGRESS_FORBIDDEN` / `EGRESS_RAW_DOWNLOAD_DISABLED`）
  - `summary`: `string`（必填）、`idempotency_key`: `string`
- **输出契约**：返回 `share_id`（待审批时为 `null`）、`approval_id`（待审批时非空）、`status`（`"active"` 或 `"pending_human_approval"`）、`snapshot_revision`、`share_url`（待审批时为 `null`）、`expires_at`、`password_protected: boolean`、`agent_activity_id` 与 `deep_link`。

#### 17. `revoke_share_link`

- **职责**：立即永久吊销指定只读分享链接，使公开分享网关下一次请求即刻返回 `HTTP 410 Gone`（`Cache-Control: no-store`）。
- **输入参数**：`share_id: ULID`（必填；先校验其所属空间授权，无权返回 `NOT_FOUND`）、`reason?: string`（可选）。
- **输出契约**：返回 `share_id`、`node_id`、`revoked_at`、`already_revoked: boolean`、`agent_activity_id` 与 `deep_link`。

#### 18. `trigger_publish_target`

- **职责**：通过 `PRD-05` 声明式 `PublishTarget` HTTP/Webhook SPI 对指定节点触发标准外部发布动作，生成或更新 `ExternalPublication` 记录（异步队列投递）。
- **输入参数**：
  - `node_id`: `ULID`（必填）
  - `publish_target_id`: `ULID`（必填；必须位于目标空间 `egress_policy.allowed_publish_targets` 白名单中且 `is_enabled == true`，同时目标 `supported_node_types` 覆盖当前 `node_kind`）
  - `action`: `"draft" | "publish" | "unpublish"`（**必填**，必须位于目标 `supported_actions` 集合中）
  - `revision`: `integer`（可选；默认锁定当前最新 `revision`；`unpublish` 时仅作审计记录）
  - `summary`: `string`（必填）、`idempotency_key`: `string`
- **输出契约**：返回 `publication_id`（待审批时为 `null`）、`approval_id`（待审批时非空）、`delivery_id`（已入队时非空）、`publish_target_id`、`action`、`snapshot_revision`、`status`（`"pending_human_approval" | "pending" | "synced" | "failed"`）、`agent_activity_id` 与 `deep_link`。

---

## 3. 稳定 Web 深链接规范（Stable Web Deep Links）

### 3.1 规范 URL 格式与路由隔离

为与 `PRD-05` 独立只读公开分享网关的 `/s/{key}` 路径前缀彻底物理隔离（消除 `Profile C` 同域部署下的路由碰撞风险），工作区内部规范深链接统一采用 **`/w/`** 前缀：

```text
{workspace_origin}/w/{space_slug}/n/{node_ulid}[?diff={rev}[&base={prev_rev}]|?proposal={proposal_ulid}|?approval={approval_ulid}][&activity={activity_ulid}][&comment={comment_ulid}][#{heading_slug}]
```

| URL 组成部分 | 是否必填 | 稳定性与解析规则 |
| :--- | :---: | :--- |
| `{workspace_origin}` | 是 | 由实例配置项 `WORKSPACE_PUBLIC_ORIGIN` 唯一决定（严禁从不可信 `Host` 请求头拼接） |
| `/w/{space_slug}` | 是 | 人类可读工作区空间路径；若空间改名导致 `slug` 变更，路由层依据 `{node_ulid}` 解析真实归属空间并静默规范化地址栏（`replaceState`） |
| `/n/{node_ulid}` | 是 | 节点不可变 `ULID` 主键；**重命名、层级移动、原地升格或纳入/退出生命周期均不改变此标识** |
| `?diff={rev}` / `&base={prev_rev}` | 直写变更默认 | 打开节点时自动激活行级 Diff 视图（默认 `v(rev-1) → v(rev)`；传入 `base` 时展示 `base → rev` 连续聚合 Diff） |
| `?proposal={proposal_ulid}` | 提案模式默认 | 打开节点并直接加载该 `AgentProposal` 与当前版本的行级对比审阅视图 |
| `?approval={approval_ulid}` | 待外发审批默认 | 打开节点并在右侧 `288px` 面板直接定位至该 `PendingEgressApproval` 审阅详情卡 |
| `&activity={activity_ulid}` | 变更类默认 | 自动展开右侧 `288px` 当前文档审阅面板并定位至该条活动记录 |
| `&comment={comment_ulid}` | 可选 | 高亮并展开对应行内评论线程 |
| `#{heading_slug}` | 命中章节时 | 按 AST 确定性规则生成的章节锚点（小写、保留中文与连字符、重名自动追加 `-2`、`-3`），页面就绪后滚动定位 |

### 3.2 跳转恢复、未登录 Fragment 保留与降级矩阵

| 访问场景 | 预期客户端与服务端行为 |
| :--- | :--- |
| 已登录且目标节点、版本/提案与锚点均有效 | 在 `40px` 多文档标签栏打开或复用该节点标签页；左侧 `248px` 树自动展开父链并高亮；主画布激活对应 Diff 或提案对比并滚动至 `#heading-slug` 柔和脉冲高亮；右侧 `288px` 面板展开当前文档审阅上下文 |
| 未登录会话点击含 `#heading-slug` 的深链接 | 因 HTTP 协议下浏览器不会将 URL 片段（`#heading-slug`）发送至服务端，未登录拦截与回跳捕获**必须由前端路由守卫在浏览器端执行**：读取完整 `location.pathname + location.search + location.hash`，经同源相对路径校验后编码传入登录页 `return_to` 参数（或写入同源 `sessionStorage` 临时键）；登录成功后前端与服务端**双重校验 `return_to` 必须以单 `/` 开头且不以 `//` 开头、不含协议头与控制字符**（彻底拦截 `//evil.com` 等开放重定向攻击），校验通过后无损回跳至目标锚点与 Diff 视图 |
| `#heading-slug` 已被后续人工编辑删除或改名 | 仍正常打开节点与 Diff/提案视图，在 `38px` 文档栏下方显示非阻塞提示条：「锚点 `#xxx` 在当前版本中已变更，已定位至差异起始处」 |
| `?diff={rev}` 指向不存在的版本号 | 降级渲染当前最新版本，底部状态栏提示「未找到指定修订版本，已显示当前版本 `vM`」 |
| 目标节点位于回收站 | 展示回收站只读预览页并提供「恢复节点」快捷操作 |
| 当前用户无权访问该工作区节点 | 返回标准 `403/404` 拦截页，不泄露标题或正文 |

---

## 4. 审阅收件箱与行内审阅闭环（Agent Inbox & Inline Review Workflow）

### 4.1 工作区布局集成与视觉克制原则（严格对齐 `PRD-00` §5.2）

本模块严格遵守 Budde Workspace 收敛桌面布局与飞书精密日光色系（语义化主题 Token，支持暗色切换），明确区分「左侧全局跨空间收件箱」与「右侧当前文档检视上下文」：

- **左侧 `42px` 停靠导轨（Left Dock Rail）**：承载全局跨空间「审阅收件箱（Agent Inbox）」入口图标；存在未读 `AgentActivity`、待审 `AgentProposal` 或待批 `PendingEgressApproval` 时显示紧凑未读角标（`1..99` / `99+`）；无待处理项时保持零噪声静默。点击打开全局审阅队列视图。
- **右侧 `42px` 停靠导轨 + `288px` 按需展开面板（Right Dock Panel）**：仅承载**当前活动标签页文档**的检视面板（「审阅、提案与评论」页签），默认收起；点击左侧全局 Inbox 条目或外部深链接时，在主区打开该文档并自动展开右侧 `288px` 面板展示该文档的审阅上下文、快捷操作与行内评论线程。
- **左侧 `248px` 单空间递归文档树**：含未审阅智能体活动或待审提案的节点在行尾显示 `6px` 语义强调圆点，折叠态祖先节点向上透传柔和聚合提示点。
- **`40px` 多文档标签栏**：支持并行打开多个待审文档，处于 Diff/提案审阅态的标签显示极简差异指示标记。
- **`38px` 紧凑文档栏**：保留 `Edit | Split | Source` 三态切换；当文档存在未审修订或待审提案时，右侧动态出现轻量「`Diff vN-1 → vN`」或「`待审提案`」切换胶囊，支持在阅读/编辑态与审阅态间一键无损切换。
- **`26px` 底部状态栏**：左侧展示当前版本 `vN` 与最近编辑者标签（如 `研究整理助手 · bdw_mcp_7k9x`），右侧展示 Diff 行统计（`+9 / -2`）与当前文档待处理项数。

### 4.2 核心领域实体

#### 4.2.1 审阅活动条目（`AgentActivity`）

| 字段名 | 类型 | 说明 |
| :--- | :--- | :--- |
| `id` | `ULID` | 活动记录主键 |
| `space_id` | `ULID` | 所属空间 |
| `node_id` | `ULID` | 关联节点 ULID |
| `token_id` | `ULID` | 触发动作的 `McpToken.id` |
| `token_name_snapshot` | `string` | 令牌可读名称快照 |
| `token_prefix_snapshot` | `string` | 令牌前缀快照（如 `bdw_mcp_7k9x`） |
| `tool_name` | `string` | MCP 工具名 |
| `action_type` | `enum` | `created`、`patched`、`appended`、`artifact_published`、`proposal_submitted`、`lifecycle_updated`、`egress_executed`、`egress_approval_required` |
| `proposal_id` | `ULID \| null` | 关联的 `AgentProposal.id` |
| `approval_id` | `ULID \| null` | 关联的 `PendingEgressApproval.id` |
| `revision_before` | `int \| null` | 变更前版本号（提案态为 `base_revision`） |
| `revision_after` | `int \| null` | 变更后版本号（提案未合入前为 `null`） |
| `summary` | `string` | 智能体提交的变更说明（直接呈现于审阅卡片，不强制制造冗余行内评论） |
| `changed_anchors` | `jsonb` | 涉及修改的标题路径与 `slug` 数组 |
| `diff_stats` | `jsonb` | `{ lines_added, lines_removed, files_changed? }` |
| `review_status` | `enum` | `unread`、`read`、`accepted`、`reverted`、`approved`、`rejected`、`expired` |
| `created_at` | `timestamptz` | 发生时间（UTC） |
| `reviewed_at` | `timestamptz \| null` | 人类审阅处理时间（UTC） |

#### 4.2.2 写前审阅提案实体（`AgentProposal`，对应 `PRD-00` `agent_proposals`）

| 字段名 | 类型 | 说明 |
| :--- | :--- | :--- |
| `id` | `ULID` | 提案主键 |
| `space_id` / `node_id` / `token_id` | `ULID` | 所属空间、目标节点与发起令牌 |
| `tool_name` | `string` | `patch_node` / `periodic_append` / `publish_html_artifact` |
| `base_revision` | `int` | 提交提案时校验通过的基准版本号 |
| `proposed_operations` | `jsonb` | 经解析验证的结构化补丁或操作元数据 |
| `proposed_content_snapshot` | `text \| null` | Markdown 提案应用后的完整候选文本快照（供 Diff 与合并校验） |
| `proposed_bundle_id` | `ULID \| null` | HTML 产物提案对应的不可变候选 `HtmlArtifactBundle` |
| `summary` | `string` | 提案说明 |
| `status` | `enum` | `pending`、`approved`、`rejected`、`superseded`、`expired` |
| `expires_at` | `timestamptz` | 默认 `created_at + 7 days`；超期自动失效，不污染主文档 |
| `created_at` / `decided_at` | `timestamptz` | 创建与裁决时间（UTC） |

#### 4.2.3 高敏外发待审批实体（`PendingEgressApproval`，防 TOCTOU 与零明文密码）

| 字段名 | 类型 | 说明 |
| :--- | :--- | :--- |
| `id` | `ULID` | 审批单主键 |
| `space_id` / `node_id` / `token_id` | `ULID` | 所属空间、目标节点与发起令牌 |
| `action_kind` | `enum` | `create_share_link`、`trigger_publish_target` |
| `snapshot_revision` | `int` | 申请时刻强制锁定的目标节点版本号 |
| `snapshot_content_sha256` | `char(64)` | 锁定版本的内容摘要 |
| `sanitized_params` | `jsonb` | 脱敏后的申请参数（`custom_slug`、`expires_in_hours`、`show_toc`、`allow_raw_download`、`publish_target_id`、`action` 等） |
| `share_password_hash` | `text \| null` | 仅当 `create_share_link` 携带密码时，于**创建审批单瞬间计算 `Argon2id` 哈希**存此列；**严禁持久化明文密码** |
| `status` | `enum` | `pending`、`approved`、`rejected`、`expired`、`invalidated` |
| `expires_at` | `timestamptz` | 默认 `created_at + 24 hours`；超期后禁止批准 |
| `created_at` / `decided_at` | `timestamptz` | 创建与裁决时间（UTC） |

#### 4.2.4 按需行内评论线程（`InlineComment`）

| 字段名 | 类型 | 说明 |
| :--- | :--- | :--- |
| `id` | `ULID` | 评论主键 |
| `node_id` | `ULID` | 关联节点 ULID |
| `thread_root_id` | `ULID` | 线程根评论 ID（首条评论自身为其根） |
| `linked_activity_id` | `ULID \| null` | 关联的 `AgentActivity.id`（可选） |
| `anchor_revision` | `int` | 创建时锚定的节点版本号 |
| `anchor_type` | `enum` | `heading_section`（标题路径 + 出现序号 + 起始行提示）、`artifact_file`（相对路径 + 行号提示） |
| `anchor_payload` | `jsonb` | 确定性定位数据：`{ heading_path, occurrence, line_hint }` 或 `{ relative_path, line_hint }` |
| `author_type` | `enum` | `owner`、`agent`、`system` |
| `author_label` | `string` | 作者显示名 |
| `body_markdown` | `string` | 评论正文 |
| `status` | `enum` | `open`、`resolved` |
| `created_at` / `resolved_at` | `timestamptz` | 创建与解决时间（UTC） |

### 4.3 审阅收件箱分组规则与安全折叠不变量

1. **筛选维度**：全局 Agent Inbox 顶部提供紧凑筛选栏——空间范围（`全部空间` / 指定空间）、状态标签（`待处理` / `仅未读` / `已处理`）、来源令牌筛选。
2. **置顶优先级**：未处理的 `PendingEgressApproval`（高敏外发审批）与 `AgentProposal`（待合入提案）自动置顶于收件箱顶部并配清晰语义边框，其次按时间桶分组（`今天`、`昨天`、`近 7 天`、`更早`）。
3. **严格连续修订折叠不变量（防夹心覆盖）**：
   - 仅当同一 `token_id` 对同一 `node_id` 在 `15 分钟` 滚动窗口内执行的多次直写变更满足以下**全部条件**时，才允许聚合为一张折叠卡片（如「`研究整理助手` · 连续 `3` 次修补 · `v12 → v15` · `+42 / -7`」）：
     1. 修订版本号**严格连续**（`rev_k.revision_before == rev_{k-1}.revision_after`），期间**不存在任何人类（`owner`）或其他令牌插入的修订**；
     2. 组内所有活动均处于未决审阅状态（`unread` 或 `read`）。
   - 一旦中间插入了人类编辑或其他令牌修订，系统**强制断开折叠组**并开启新卡片，彻底杜绝整组回滚静默吞没人类编辑的风险。
   - 点击折叠卡片默认打开 `?base=12&diff=15` 聚合 Diff；展开后可查看单步 `summary` 与单步 Diff，并支持对整组批量采纳或单步处理。

### 4.4 行内审阅闭环与交互时序

```mermaid
sequenceDiagram
    participant Agent as "外部 AI Agent"
    participant MCP as "MCP Server & 领域守卫"
    participant DB as "PostgreSQL"
    participant UI as "Web 工作区 (左侧 Inbox / 右侧审阅面板)"
    participant Owner as "工作区所有者"

    Agent->>MCP: "patch_node(node_id, expected_revision=7, summary)"
    alt "节点有活跃 PublicShare 或空间开启写前审批"
        MCP->>DB: "写入 AgentProposal(base_revision=7) + AgentActivity(proposal_submitted)"
        MCP-->>Agent: "返回 write_mode=proposal_pending, proposal_id, deep_link(?proposal=...)"
        DB-->>UI: "SSE 推送左侧 Inbox 待审提案 +1 (公开分享与镜像零泄露)"
        Owner->>UI: "点击提案 -> 审阅行级 Diff -> 点击「采纳合并」"
        UI->>DB: "事务校验 current_revision==7 -> 原子提交 v8 + proposal=approved"
    else "私有节点且未开启写前审批"
        MCP->>DB: "事务校验 revision==7 -> 原子提交 v8 + AgentActivity(patched)"
        MCP-->>Agent: "返回 write_mode=direct_committed, revision=8, deep_link(?diff=8...)"
        DB-->>UI: "SSE 推送左侧 Inbox 未读 +1"
        Owner->>UI: "点击条目或 deep_link -> 打开节点 + 右侧 288px 审阅面板"
        Owner->>UI: "审阅行级 Diff，执行采纳 / 按需批注 / 服务端 OCC 回滚 / 纳入推进 / 标为已读"
    end
```

### 4.5 行级 Diff 视图与按需行内评论规范

1. **变更段落高亮（阅读/编辑态）**：打开未审变更或待审提案节点后，正文区对涉及修改的段落左侧绘制 `2px` 语义高亮细条与淡底色，支持 `Alt + ]` / `Alt + [` 在变更块间快速跳转。
2. **行级 Diff 视图**：通过 `38px` 文档栏「Diff / 提案」胶囊或深链接自动进入；默认提供统一行级视图（Unified Diff），宽屏支持切换双栏对比（Split Diff），支持折叠未变更上下文（默认保留上下各 3 行）与忽略纯空白变化开关。HTML 产物节点 Diff 上方展示文件变更清单（新增/修改/删除/未变），左侧展示文本源码行级 Diff，右侧提供隔离沙箱对比预览（`vN-1` vs `vN` 或 `当前 vs 提案`）。
3. **安静按需行内评论（Quiet On-Demand Inline Comments）**：
   - 智能体的 `summary` 直接展示在右侧 `288px` 面板的活动/提案卡片中，**不**自动生成独立 `InlineComment` 线程，防止高频自动化写入淹没人工批注；
   - 当所有者在 Diff 或正文标题段落点击「添加批注」时，创建锚定于 `heading_section`（或 `artifact_file`）的 `InlineComment` 线程，仅在正文右侧边缘呈现低干扰评论微标；线程底部提供「复制审阅反馈上下文（含 `node_id`、`revision`、`heading_path` 与评论正文）」快捷按钮供粘贴给外部 Agent 继续修订；
   - 若后续版本中锚定的 `heading_path` 或 `relative_path` 已不存在，系统确定性地将该未解决线程归类至面板顶部「已脱离段落的评论」区，绝不静默丢失。

### 4.6 快捷审阅操作精确语义与服务端防线

| 快捷操作 | 适用对象 | 后端状态变更与服务端强校验 |
| :--- | :--- | :--- |
| **采纳合并（Approve & Merge Proposal）** | `AgentProposal(status="pending")` | 调用 `POST /api/v1/proposals/{id}/approve`（带 `expected_revision`）；服务端行锁校验 `node.space_id == proposal.space_id` 且 `node.current_revision == proposal.base_revision`（跨空间移动已原子作废在途提案）；一致则提交新 `NodeRevision`、置提案为 `approved` 并刷新公开分享/镜像可见内容；若期间人类已修改，返回 `409 ERR_REVISION_CONFLICT` 及双版本差异，绝不静默覆盖 |
| **拒绝提案（Reject Proposal）** | `AgentProposal(status="pending")` | 置提案为 `rejected`（可填拒绝原因），主文档版本零变化 |
| **采纳并解决（Accept & Resolve）** | 直写类 `AgentActivity(unread \| read)` | 将活动置为 `accepted`、关闭关联的手动批注线程、移除高亮、未读数递减；**不产生**多余文档版本号；支持对连续折叠组一键批量采纳 |
| **回滚至上一版本（Revert）** | 直写类 `AgentActivity`（含有效 `revision_before`） | **服务端强制乐观锁接口** `POST /api/v1/nodes/{node_id}/revert`，必填 `expected_revision`、`target_revision` 与可选 `confirm_overwrite_newer: boolean`（默认 `false`）：① 校验 `current_revision == expected_revision`（不匹配返回 `409 REVISION_CONFLICT`）；② 若 `current_revision > activity.revision_after` 或整组回滚区间存在非该令牌修订，未传 `confirm_overwrite_newer: true` 时服务端拒绝执行并返回最新差异摘要，由前端展示 `current → target_revision` 完整 Diff 二次确认后再提交；③ 执行时以 `target_revision` 内容创建**非破坏性新版本 `v(current + 1)`**，保留历史版本可供再次复查 |
| **纳入推进（Enroll into Lifecycle）** | `Space.enabled_modules.lifecycle == true` 且目标节点 `NodeLifecycle == null` | 按 `1:0..1` 关系就地附着 `NodeLifecycle`（默认进 `Pool`，下拉可选选定 `ItemType` 直接进 `Active`），`ULID` 与子文档树不变；若空间未开启生命周期模块则隐藏该按钮 |
| **标为已读（Mark as Read）** | `review_status == "unread"` | 将活动置为 `read`，未读数递减，保留采纳/回滚操作可用；支持当前筛选范围「全部标为已读」 |
| **批准并执行外发（Approve Egress）** | `PendingEgressApproval(status="pending")` | **原子防 TOCTOU 重检**：点击批准后，服务端在事务内依次重检：① 审批单仍为 `pending` 且未过 `expires_at`；② 重跑 `EgressPolicyGuard`（校验策略与目标启用态仍合法）；③ 目标节点未软删且未跨空间移动；④ 校验发起令牌 `token_id` 未被吊销/过期（若已吊销则拦截并返回高危警告 `APPROVAL_INITIATOR_TOKEN_REVOKED`，默认建议拒绝）；⑤ 校验版本漂移（`node.current_revision > snapshot_revision` 时：外部发布严格按锁定 `snapshot_revision` 投递并展示新旧 Diff；公开分享则阻断直接放行，要求审阅 `snapshot_revision → current_revision` 完整 Diff 并显式二次确认）。校验通过后使用预存 `share_password_hash` 激活分享或投递发布队列 |
| **拒绝外发（Reject Egress）** | `PendingEgressApproval(status="pending")` | 置审批单与活动为 `rejected`（销毁 `share_password_hash`），不创建分享且不发送外部 Webhook |

---

## 5. 并发控制、冲突恢复与纵深安全防护体系

### 5.1 乐观并发控制与人机协同冲突矩阵

节点每次实质内容变更严格递增 `revision`。数据库写路径在行锁事务内通过 `UPDATE nodes SET ..., current_revision = current_revision + 1 WHERE id = $1 AND current_revision = $2` 保证强一致性：

| 并发场景 | 系统处理策略 | 用户 / 智能体体验保障 |
| :--- | :--- | :--- |
| **Agent A 与 Agent B 同时 `patch_node(expected_revision=7)`** | 先提交者成功推进至 `v8`；后提交者失败返回 `REVISION_CONFLICT`（附 `current_revision: 8` 及 `v7 → v8` 增量 Diff 摘要） | 零静默覆盖；后提交者可基于增量 Diff 重读合并后以 `expected_revision=8` 重试 |
| **人类在编辑器有未保存草稿，期间 Agent 提交成功 `v8`** | 后端落盘 `v8` 并经 SSE 推送版本更新；前端编辑器**严禁强制刷新覆盖人类未保存缓冲区** | `38px` 文档栏显示非侵入提示条「智能体已更新至 v8（查看差异 / 合并）」，暂停自动覆盖保存；人类手动保存时触发 `409 REVISION_CONFLICT` 并引导在双版本 Diff 中合并，绝不丢失未保存编辑 |
| **人类先保存至 `v8`，Agent 携带过时 `expected_revision=7` 提交** | MCP 服务端拒绝返回 `REVISION_CONFLICT`（标记 `last_modified_by: "owner"`） | 严格保护人类最新编辑不被过时上下文冲掉 |
| **多 Agent 并发首次对尚不存在的 `period_key` 执行 `periodic_append`** | 通过 `node_period_bindings` 的 `UNIQUE NULLS NOT DISTINCT (space_id, parent_id, period_key)` 配合 `INSERT ... ON CONFLICT DO NOTHING` 选出唯一周期节点，再加 `SELECT ... FOR UPDATE` 行锁串行化查 `node_append_dedupe` 并追加 | 并发首建仅产出 1 篇周期节点，后续条目依次产出 `v2`、`v3`，零双建、零正文注释污染 |
| **人类在 `v15` 尝试回滚至 `v12`，而 `v14` 为人类编辑或并发产生了 `v16`** | 折叠规则已在 `v14` 处强制断开折叠组；且回滚接口强制校验 `expected_revision` 与中间作者连续性，不匹配时服务端返回 `409 REVISION_CONFLICT` 与 `current → target` Diff | 彻底杜绝夹心人工编辑被静默回滚冲毁 |

### 5.2 智能体冲突恢复协议（Conflict Recovery Protocol）

1. **遇到 `REVISION_CONFLICT`**：解析响应中的 `current_revision` 与 `recent_diff_summary`；若修改章节与最新变更无重叠，调用 `get_node(format="full")` 核对后以新 `expected_revision` 重试（建议上限 `3` 次）；若同一段落刚被人类修改，停止自动重试并向人类汇报冲突与 `deep_link`。
2. **遇到 `AMBIGUOUS_TARGET`**：直接读取 `error.details.candidates`，依据 `heading_path` 与 `preview_line` 选定唯一目标后改用完整 `heading_path` + `occurrence` 重试。
3. **遇到 `RATE_LIMITED`**：严格按 `retry_after_ms` 执行退避等待。
4. **网络超时或连接中断**：变更类工具调用前生成稳定 `idempotency_key`，超时后携带同键重试，依赖服务端 24 小时幂等表防止重复写入或重复外发。

### 5.3 提示注入与外发纵深防护（Prompt-Injection & Egress Guardrails）

当智能体读取包含外部剪藏或不可信文本的文档时，间接提示注入可能企图诱导智能体篡改已公开文档、创建分享链接或经 Webhook 窃取私密数据。本模块建立六道纵深防线：

1. **已公开节点强制写前提案（Anti-Defacement & Anti-Exfiltration）**：凡存在活跃 `PublicShare` 的节点（或开启写前审批的空间），AI 写入强制落入 `AgentProposal`，未经所有者审阅合并绝不进入主版本、公开分享网关或可读镜像。
2. **默认封闭的出站策略（Default-Deny Space Egress Policy）**：新建 Space 默认 `allow_public_share = false`、`allowed_publish_targets = []`、`require_human_approval_for_mcp_egress = true`；三端共用 `EgressPolicyGuard`，单节点分享严格隔离无子树暴露。
3. **防 TOCTOU 高敏审批与密码哈希暂存**：待审批请求强制锁定 `snapshot_revision`、`24h` TTL 与 `Argon2id` 密码哈希，批准瞬间重跑策略、节点状态、令牌吊销与版本漂移校验。
4. **最小权限空间隔离与防枚举**：未授权空间统一返回 `NOT_FOUND`，跨空间反向链接仅返回 `restricted`，杜绝跨空间横向读取。
5. **数据面不可信标识**：所有返回文档内容、搜索片段、历史 Diff 与评论的只读工具显式标记 `content_trust: "untrusted_document_data"`。
6. **传输层与控制面硬边界**：强制 `Host` + `Origin` 校验防 DNS 重绑定、`Mcp-Session-Id` 与 `token_id` 强绑定；严禁通过 MCP 修改 `egress_policy`、管理令牌或执行破坏性空间治理；HTML 产物复用 `PRD-02` 全套路径/魔数/大小写冲突/沙箱 CSP 防御。

### 5.4 关键边界与异常场景矩阵

| 场景编号 | 边界场景描述 | 预期系统行为 |
| :--- | :--- | :--- |
| EC-01 | 令牌仅具 Space A `write` 权限，在 Space A 新建节点时传入 Space B 的 `parent_id` | 拒绝并返回 `CROSS_SPACE_PARENT_FORBIDDEN`（`422`），不泄露 Space B 节点标题 |
| EC-02 | `create_node` 传入的 `parent_id` 指向一个 `html_artifact` 节点（深度 `<= 32`） | **合法允许**，新 Markdown 成为该 HTML 产物的子节点；若深度超 `32` 则返回 `NODE_MAX_DEPTH_EXCEEDED` |
| EC-03 | `patch_node` 单次传入 2 个操作且目标行区间重叠，或第 2 个标题不存在，或代码块内含 `# 结论` 注释 | 全部基于原始快照解析：区间重叠返回 `VALIDATION_FAILED`；目标不存在返回 `TARGET_NOT_FOUND` 且整事务回滚；代码块内 `# 结论` 被 AST 解析器严格忽略 |
| EC-04 | 节点处于回收站（`deleted_at IS NOT NULL`）或所属空间已归档（`status == 'archived'`）时发起写入/生命周期/外发调用 | 回收站节点返回 `NODE_TRASHED`（`409`）；已归档空间返回 `SPACE_ARCHIVED_READONLY`（`403`） |
| EC-05 | 令牌正在执行长耗时 `publish_html_artifact` 期间被所有者一键吊销 | 事务提交前复核令牌状态；已吊销则中止提交并返回 `TOKEN_REVOKED`，同时 `<= 1s` 内断开活跃 SSE |
| EC-06 | 同一节点 15 分钟内：令牌 `T1` 写入 `v13`，人类编辑保存 `v14`，令牌 `T1` 再写入 `v15` | `v14` 人类编辑强制断开折叠组，`v13` 与 `v15` 展示为两张独立卡片；若试图直接回滚至 `v12` 而未确认覆盖 `v14`，服务端返回 `409 REVISION_CONFLICT` 保护人类修改 |
| EC-07 | 同一 `idempotency_key` 以不同正文重试调用 `create_node` | 拒绝返回 `IDEMPOTENCY_MISMATCH`（`409`） |
| EC-08 | `create_share_link` 带入密码并进入 `PendingEgressApproval` 待审批，随后检查数据库、审批列表与 `McpAuditLog` | 审批表仅存 `Argon2id` `share_password_hash`，审计日志仅记 `"password_protected": true`，全链路零明文密码 |

---

## 6. 可验证验收标准（Acceptance Criteria）与里程碑映射

### 6.1 核心验收用例（Given / When / Then）

#### AC-01：Streamable HTTP 安全传输、空间能力矩阵、防枚举与确定性吊销

- **Given**：工作区存在 Space A 与 Space B；管理员创建命名令牌 `T1`（前缀 `bdw_mcp_xxxx`），仅授予 Space A `[read, write]` 权限，未授予 Space B 任何权限。
- **When**：
  1. 携带伪造 `Origin: https://evil.example` 请求 `/mcp`；
  2. 携带 `T1` 依次调用 `list_spaces`、读取 Space B 某已知节点 `ULID`、对 Space A 执行 `create_share_link`；
  3. 管理员在 Web 设置页点击「吊销 `T1`」并收到 `200 OK` 后，客户端立即发起新 `POST /mcp` 请求，并观察既有活跃 SSE 连接。
- **Then**：
  1. 非白名单 `Origin` 请求被立即拦截返回 `HTTP 403`；
  2. `list_spaces` 仅返回 Space A；读取 Space B 节点**唯一返回 `NOT_FOUND`**（绝不返回 `TOKEN_SCOPE_DENIED`，零标题泄露）；对 Space A 调用 `create_share_link` 返回 `TOKEN_SCOPE_DENIED`；
  3. 吊销接口返回 `200` 后，下一次 `POST /mcp` 立即返回 `HTTP 401`（`TOKEN_REVOKED`），活跃 SSE 连接在 `<= 1s` 内由服务端断开；
  4. 全部请求写入 `McpAuditLog` 且无令牌明文。

#### AC-02：递归嵌套、树深护栏、AST 围栏豁免、`patch_node` 无漂移多操作与消歧

- **Given**：Space A 存在 Markdown 节点 `N1`（`revision = 3`），文档第 15 行与第 60 行各含一个 `## 备注` 标题，第 25 行 Python 围栏代码块内含注释 `# 备注`，另存在 HTML 产物节点 `H1` 与深度已达 `32` 的深层节点 `D32`。
- **When**：
  1. 调用 `create_node(space_id=A, parent_id=H1, ...)` 与 `create_node(space_id=A, parent_id=D32, ...)`；
  2. 调用 `patch_node(node_id=N1, expected_revision=3, target={mode:"heading", heading_anchor:"备注"})`（未消歧）；
  3. 单次 `patch_node` 传入 2 个互不重叠操作（`op[0]` 在第 15 行章节追加 6 行、`op[1]` 替换第 60 行章节），并在另一请求中传入 2 个区间重叠操作；
  4. 另一客户端携带过时 `expected_revision=3` 调用 `patch_node`。
- **Then**：
  1. `H1` 下创建子文档成功并分配不可变 `ULID`；`D32` 下创建被拒绝并返回 `NODE_MAX_DEPTH_EXCEEDED`；
  2. 未消歧调用返回 `AMBIGUOUS_TARGET`，`candidates` 仅列出第 15 行与第 60 行共 2 处，**自动忽略**代码块内 `# 备注`；
  3. 2 个互不重叠操作自底向上原子生效推进至 `v4`，第 60 行内容未因前序追加 6 行产生行号漂移；区间重叠请求整事务回滚返回 `VALIDATION_FAILED`；
  4. 过时版本号调用返回 `REVISION_CONFLICT`，附 `current_revision: 4` 与 `v3 → v4` 差异摘要。

#### AC-03：并发 `periodic_append` 防双建/零污染去重与 `publish_html_artifact` 全套校验

- **Given**：Space A 具备 `write` 权限的令牌 `T1`。
- **When**：
  1. 两个并发客户端在同一毫秒以相同 `period_key="2026-12-25"`、`create_if_missing=true`、`dedupe_key="run-001"` 与 `"run-002"` 调用 `periodic_append`（省略 `expected_revision`），随后再次重放 `dedupe_key="run-001"`；
  2. 调用 `publish_html_artifact` 提交合法多文件包（默认 `csp_profile: "strict_offline"`），以及分别提交含 `../escape.js`、含大小写冲突 `App.js` + `app.js`、含伪装为 PNG 的脚本魔数文件的恶意调用。
- **Then**：
  1. 并发首次调用仅创建 **1 篇**周期节点并按序写入两条条目（`v1` → `v2`）；重放 `run-001` 命中 `node_append_dedupe` 返回 `deduplicated: true`；检查该文档原始 Markdown 正文**不含任何专有注释标记**；
  2. 合法包成功创建为 `node_kind: "html_artifact"` 且默认应用 `strict_offline` 沙箱 CSP；三类恶意产物包均被拒绝返回 `VALIDATION_FAILED`。

#### AC-04：可选正交生命周期工具（对齐 `PRD-03`）与空间开关门控

- **Given**：Space A 开启 `enabled_modules.lifecycle = true` 且配置了默认 `ItemType` 与初始阶段，含纯文档 `N2`（`NodeLifecycle == null`）；Space B 关闭 `enabled_modules.lifecycle = false`。令牌 `T2` 拥有两空间 `[read, write, lifecycle]` 权限。
- **When**：
  1. 对 Space B 调用 `capture_idea`；
  2. 对 Space A 依次调用 `get_lifecycle_config`、`capture_idea(existing_node_id=N2, initial_status="pool")`、`update_lifecycle(status="done")`（非法跳转）、`update_lifecycle(status="active", item_type_id=..., expected_lifecycle_revision=1)`、`checkin_lifecycle_review`、最后调用 `update_lifecycle(detach=true, ...)`。
- **Then**：
  1. Space B 写入被拦截返回 `LIFECYCLE_DISABLED_IN_SPACE`；
  2. `pool -> done` 非法跳转返回 `INVALID_LIFECYCLE_TRANSITION`；合法转入 `active` 后正确生成 `stage_id` 与 `next_review_due_at`，`N2` 的 `ULID` 与子文档树不变；`checkin_lifecycle_review` 刷新 `last_reviewed_at`；`detach=true` 后 `N2` 还原为纯文档（`lifecycle == null`），正文与子文档完整保留。

#### AC-05：分级写入防公开泄露、出站策略三端一致与防 TOCTOU 高敏审批

- **Given**：Space A 设置 `allow_public_share = false`、`allowed_publish_targets = [PT_ALPHA]`；Space B 设置 `allow_public_share = true`、`require_share_password = true`、`require_human_approval_for_mcp_egress = true`（默认），其中节点 `N_PUB` 存在活跃 `PublicShare` 链接，节点 `N_DRAFT` 无公开分享。令牌 `T3` 拥有两空间 `[read, write, share, publish]` 权限。
- **When**：
  1. 代理对 `N_PUB` 调用 `patch_node`；
  2. 对 Space A 节点调用 `create_share_link` 及 `trigger_publish_target(publish_target_id=PT_BETA, action="publish")`；
  3. 对 Space B 的 `N_DRAFT` 调用无密码 `create_share_link`，再带密码调用 `create_share_link` 生成 `PendingEgressApproval`（锁定 `v1`）；在所有者点击批准前，先将 `N_DRAFT` 更新至 `v2`，再尝试批准。
- **Then**：
  1. 对活跃公开节点 `N_PUB` 的 `patch_node` 自动进入 `AgentProposal`（`write_mode: "proposal_pending"`），公网访客通过分享网关读取 `N_PUB` 与可读镜像均**完全不可见**该未审补丁，直至所有者采纳合并；
  2. Space A 的越权分享与 `PT_BETA` 发布均返回 `SPACE_EGRESS_FORBIDDEN`；
  3. Space B 无密码分享返回 `SHARE_PASSWORD_REQUIRED`；带密码请求进入置顶审批单（数据库仅存 `Argon2id` 哈希，审计日志无明文密码）；因节点已演进至 `v2 > snapshot_revision(v1)`，批准操作阻断静默放行，要求审阅 `v1 → v2` Diff 二次确认后方可激活，随后 `revoke_share_link` 立即使公开链接返回 `HTTP 410`。

#### AC-06：稳定深链接 `/w/` 隔离、跨移动持久性与未登录安全回跳

- **Given**：智能体调用 `patch_node` 修改节点 `N1` 的 `## 架构决策` 章节至 `v5`，获得 `/w/engineering-notes/n/{ULID}?diff=5&activity=...#架构决策`。
- **When**：
  1. 所有者将 `N1` 重命名并移至另一父节点下，再在已登录标签页打开原深链接；
  2. 未登录浏览器打开该深链接完成登录；
  3. 构造恶意跳转 `/login?return_to=//evil.example/phish` 或 `https://evil.example`。
- **Then**：
  1. 已登录访问通过 `ULID` 准确打开 `N1`、静默规范化地址栏、展示 `v4 → v5` 行级 Diff 并定位高亮 `#架构决策`；
  2. 未登录访问由前端守卫保留完整 `pathname + search + hash`，登录后无损恢复至 `?diff=5` 与 `#架构决策`；
  3. 恶意 `return_to` 被前后端双重拦截并回落至工作区默认首页，零开放重定向。

#### AC-07：左侧全局 Agent Inbox、右侧文档审阅面板、防夹心折叠切分与服务端 OCC 回滚

- **Given**：节点 `N1` 当前为 `v12`。10 分钟内令牌 `T1` 写入 `v13`，所有者手工编辑保存 `v14`，令牌 `T1` 再次写入 `v15`。
- **When**：
  1. 所有者查看左侧 `42px` 导轨 Agent Inbox 角标并打开队列；
  2. 点击 `v15` 条目进入 `N1` 并展开右侧 `288px` 当前文档审阅面板；
  3. 尝试直接调用 `POST /api/v1/nodes/{N1}/revert` 回滚 `v13`（携带过时 `expected_revision=13` 或未确认覆盖 `v14`/`v15`）。
- **Then**：
  1. 左侧全局 Inbox 显示未读角标，且 `v13` 与 `v15` 因中间存在人类修订 `v14` 而**强制切分为两张独立卡片**（不错误折叠为 `v12 → v15`）；
  2. 审阅摘要直接呈现于卡片中，未自动制造冗余 `InlineComment` 噪声；人类手动发起批注后才创建 `InlineComment` 线程；
  3. 服务端回滚接口拒绝静默覆盖并返回 `409 REVISION_CONFLICT` 与差异摘要；经二次确认后非破坏性生成 `v16`，`v14` 与 `v15` 均完整保留于修订历史。

#### AC-08：限流与幂等保护

- **Given**：实例配置写类每令牌默认配额 `30 req/min`（测试环境可调低至 `5 req/min`）。
- **When**：1 分钟内连续发起超额不同参数 `create_node` 请求，并对第 1 次成功请求的 `idempotency_key` 分别以相同参数和修改标题各重放一次。
- **Then**：超额请求返回 `HTTP 429`（含 `Retry-After`）与 `RATE_LIMITED`；同键同参重放返回原始 `node_id` 与 `idempotent_replay: true`；同键异参重放返回 `IDEMPOTENCY_MISMATCH`。

#### AC-09：人类未保存草稿保护、归档/回收站写保护与跨空间反链脱敏

- **Given**：
  1. 所有者在浏览器编辑 `N1`（基于 `v7`）且存在未保存草稿；
  2. 空间 `S_ARCH` 已归档，节点 `N_TRASH` 位于回收站；
  3. Space B 某私密文档包含指向 Space A 节点 `N1` 的双向链接，令牌 `T1` 仅具 Space A `read` 权限。
- **When**：
  1. 期间代理通过 `patch_node` 将 `N1` 推进至 `v8`；
  2. 代理尝试对 `S_ARCH` 下节点或 `N_TRASH` 执行 `patch_node`；
  3. 代理使用 `T1` 调用 `get_node(node_id=N1, include_backlinks=true)`。
- **Then**：
  1. 浏览器收到 `v8` SSE 通知后，**绝不覆盖**所有者未保存草稿，在 `38px` 文档栏弹出差异合并提示，手动保存时经 `409` Diff 合并零丢稿；
  2. 对已归档空间写入返回 `SPACE_ARCHIVED_READONLY`，对回收站节点写入返回 `NODE_TRASHED`；
  3. `get_node` 返回的反链中指向 Space B 的记录仅输出 `{ "node_id": "...", "access": "restricted" }`，不泄露 Space B 标题、空间名或摘录。

### 6.2 里程碑演进映射（严格对齐 `PRD-00` §6.1 `M1–M4`）

| 里程碑 | 本模块交付范围 | 跨模块前置依赖 |
| :--- | :--- | :--- |
| **M1（文档核心基线）** | 本模块不提前塞入 MCP 运行时；仅锁定与 `PRD-01`/`02` 的共享基线（不可变 `ULID`、递归树 `MAX_TREE_DEPTH = 32`、`revision` OCC 模型与 `Space` 状态枚举） | `PRD-01`、`PRD-02` |
| **M2（AI 原生协作与正交生命周期）** | Streamable HTTP `/mcp` 端点（含 `Host`/`Origin` 防御与会话绑定）、`McpToken`（创建/前缀/确定性同步吊销）、最小权限能力矩阵与防枚举语义、发现/只读工具、`create_node` / `patch_node`（AST 围栏豁免 + 快照无漂移多操作 + 消歧）/ `periodic_append`（并发防双建 + 零污染去重表）/ `publish_html_artifact`（`PRD-02` 全套安全校验）、分级写入与 `AgentProposal` 提案队列、全套 `PRD-03` 生命周期 MCP 工具（`get_lifecycle_config`/`list_lifecycle_items`/`capture_idea`/`update_lifecycle`/`checkin_lifecycle_review`）、稳定深链接 `/w/{space}/n/{ulid}`、左侧全局 Agent Inbox + 右侧当前文档审阅面板（行级 Diff、按需行内评论、连续修订安全折叠与服务端 OCC 回滚） | `M1` 完成 + `PRD-03` 生命周期内核 |
| **M3（受控分享与通用外发协同）** | `get_node_egress_status`、`create_share_link`（单节点隔离 + 全量策略校验）、`revoke_share_link`、`trigger_publish_target`（含必填 `action`）、`EgressPolicyGuard` 三端统一拦截、`PendingEgressApproval` 默认封闭审批流（`snapshot_revision` 锁定 + `Argon2id` 哈希暂存 + 批准瞬间防 TOCTOU 重检）与活跃公开节点自动升格写前提案联动 | `PRD-05` 分享网关与 Publish Target SPI |
| **M4（治理强化与可观测性）** | `McpAuditLog` 完整查询与 `JSONL` 导出、令牌宽限期无停机轮换（`rotated_from_token_id`）、24 小时幂等表与过期提案/审批清理任务、精简双类限流运行时指标暴露 | 全量模块稳定运行 |
