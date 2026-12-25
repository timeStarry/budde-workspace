# Budde Workspace 后端技术方案设计（Go + PostgreSQL 16）

- **文档编号**：`DESIGN-05`
- **目标文件**：`docs/design/05-backend-technical-spec.md`
- **架构层级**：开源核心仓库（左移分层 Shift Left `L0–L2`，零特定宿主或专有外部环境耦合）
- **技术栈基线**：Go `1.24+`（模块化单体 Modular Monolith） · PostgreSQL `16+` · `pgx/v5`（在线/后台双连接池隔离） · `aws-sdk-go-v2` · CommonMark/GFM 抽象语法树（Abstract Syntax Tree, AST）解析器
- **需求与架构基线对齐**：严格对齐已收敛评审的 [`PRD-00`](../prd/00-master-prd.md) 至 [`PRD-06`](../prd/06-storage-sync-and-portability.md)、上位架构设计 [`DESIGN-01`](./01-system-architecture.md) 与前端技术方案 [`DESIGN-06`](./06-frontend-technical-spec.md) 的全部物理命名、领域契约、安全不变量与 `M1–M4` 里程碑边界

> **跨文档历史口径收口声明（v1 唯一权威实现基线）**：
> 1. **物理命名与分层口径**：本文件为全仓 Go 分层与 PostgreSQL 物理命名的唯一权威基线——采用 `internal/{config,domain,app,infra,transport/{httpapp,httpmcp,httpshare,httpsandbox,httpops}}`、`internal/app/worker` 与 `owner_sessions`、`media_blobs`、`node_asset_refs`、`item_types`、`public_shares`、`agent_activities`、`pending_egress_approvals`、`workspace_events`、`sync_leases` 及 `nodes.sort_order` 唯一物理命名；REST API 路由与 DTO 以 `api/openapi.yaml` 为唯一权威契约。
> 2. **v1 `NodeLifecycle` 字段与 `note_card` 收口**：严格服从 `PRD-00 §2.2 / §3.2` 与 `DESIGN-06 §1.5`，`nodes` 表**不包含 `presentation_mode`**（保持 `L0` 纯净），轻捕获卡片形态唯一归属 `L1` `node_lifecycles.entry_presentation`（`card | expanded`）；v1 `node_lifecycles` 不含 `priority`、`due_date`、`target_date`、`assignee`。
> 3. **v1 `PublicShare` 范围收口**：严格服从 `PRD-00 §2.2 / §3.2`，v1 公开分享网关与创建 API 硬性收敛为**单节点实时只读模式**（`scope_mode = 'single_node'`、`snapshot_mode = 'live'`，`allow_share_subtree` 固定为 `false`）；数据表保留 `scope_mode` / `snapshot_mode` / `pinned_revision` 演进列，v1 传输层对传入非 `single_node` 或 `pinned_revision` 的请求明确返回 `422 ERR_VALIDATION_FAILED`。
> 4. **GC 保护集合统一口径**：全仓统一采用 **`R1–R5`**（`R1` 活跃/回收站节点当前版本、`R2` 存续历史修订与产物包、`R3` 存续公开分享锁定、`R4` 在途导出/同步/快照/发布作业锁、`R5` `24h` `grace_until > NOW()` 上传与复活宽限期）。

---

## 1. Go 模块化单体架构与依赖边界（Go Modular Monolith）

Budde Workspace 后端采用**单一可执行二进制（Single Binary）模块化单体（Modular Monolith）**形态交付。单一二进制按配置同时承载工作区应用接口（Workspace API + SPA + SSE）、流式 HTTP **模型上下文协议（Model Context Protocol, MCP）**服务端、物理监听或主机路由隔离的只读公开分享网关（Public Share Gateway）、无 Cookie 交互式 HTML 产物沙箱源（HTML Artifact Sandbox Origin）、仅内网监听的可观测性端点（Observability Listener `:9090`）以及后台异步工作器（Async Workers），并通过 CLI 子命令复用同一套领域代码完成数据库迁移、主密钥轮换、快照校验恢复与垃圾回收（Garbage Collection, GC）预演。

### 1.1 仓库目录结构与模块职责

```text
budde-workspace/
├── cmd/
│   └── budde/
│       ├── main.go                       # 入口分发：serve / migrate / restore / keys / search / gc / version
│       ├── serve.go                      # 唯一组合根：启动多监听器 (App/Share/Sandbox/Ops)、SSE Broker 与后台 Worker
│       ├── migrate.go                    # 数据库迁移执行与校验（up / status / verify）
│       ├── restore.go                    # 全量快照离线校验与恢复（restore verify / restore apply）
│       └── keys.go                       # 主密钥在线轮换（keys rotate，仅重包裹 DEK 不改明文）
├── migrations/                           # embed.FS 内嵌只向前编号 SQL 迁移文件
│   ├── embed.go
│   ├── 000001_core_identity_spaces_nodes.sql
│   ├── 000002_lifecycle_and_collab.sql
│   ├── 000003_egress_share_publish.sql
│   └── 000004_sync_and_portability.sql
├── internal/
│   ├── config/                           # 环境变量/YAML 加载、Profile A/B/C 校验、域名无父子关系断言、可信代理与 CIDR/路径白名单
│   ├── domain/                           # 纯领域层（零数据库、零 net/http、零外部 SDK 依赖）
│   │   ├── errs/                         # 规范错误码（ERR_*）与 HTTP/MCP 唯一确定性映射表
│   │   ├── id/                           # 单调递增 ULID 生成器与 CSPRNG Base62 短码生成器
│   │   ├── fracindex/                    # Base62 分数索引（sort_order）计算与局部再平衡算法
│   │   ├── identity/                     # Owner 账户、MFA TOTP 策略、会话声明、Scoped McpToken 能力与限流分级模型
│   │   ├── space/                        # Space 实体、egress_policy 预设、6 项跨空间降级判定（DetectDowngrade）
│   │   ├── node/                         # Node 递归模型、presentation_mode 升格规则、slug 白名单、AST 双链与标题章节补丁执行器
│   │   ├── revision/                     # NodeRevision 只追加语义、OCC 冲突对象、行级 Unified Diff
│   │   ├── lifecycle/                    # ItemType/LifecycleStage/NodeLifecycle (1:0..1) 状态机矩阵、复盘日期计算、INV-LC 校验
│   │   ├── collab/                       # AgentActivity、AgentProposal、PendingEgressApproval、InlineComment、折叠不变量
│   │   ├── egress/                       # PublicShare、PublishTarget、ExternalPublication 正交双状态机、EgressPolicyGuard 纯规则求值器
│   │   └── portability/                  # SyncTarget、Readable Mirror 规范路径折叠（_deep/）、Portable Bundle v1.0 图模型
│   ├── app/                              # 应用/用例层（事务编排、锁顺序、并发控制、Outbox 与事件发布，仅依赖 Port 接口）
│   │   ├── auth/                         # 所有者密码/TOTP MFA 登录、会话轮换、McpToken 签发与同步失效、security_audit_logs
│   │   ├── workspace/                    # Space CRUD、egress_policy FOR UPDATE 级联、递归树、MoveNode 全实体迁移、PurgeNode/PurgeSpace、检索
│   │   ├── editor/                       # OCC expected_revision 写入、只追加 NodeRevision、MediaBlob 秒传/EXIF 剥离、HTML 产物两阶段暂存与沙箱会话签发
│   │   ├── lifecycle/                    # 快速捕获、四视图查询、批量分诊/归档/撤销、DeleteLifecycleStage/Type 原子迁移
│   │   ├── mcp/                          # 18 个语义 MCP 工具用例、分级写入守卫、AgentProposal 采纳合并、PendingEgressApproval 防 TOCTOU 执行
│   │   ├── sharing/                      # PublicShare CRUD、retired_share_slugs、密码门禁校验、双受众 render_token 实时核验、双链脱敏
│   │   ├── publishing/                   # PublishTarget CRUD、Ping 探测、异步发布入队、签名资产端点实时核验
│   │   ├── syncing/                      # SyncTarget 管理、四步测试连接、Outbox 裁剪降级、对账与快照编排
│   │   ├── portability/                  # Portable Bundle 流式导出（登记 R3 锁）、强制 Dry-Run、分片幂等提交、四类冲突预检与可重入撤回
│   │   └── worker/                       # 后台异步工作器编排（基于 PG 队列/租约，零外部 MQ 强依赖）
│   │       ├── scheduler.go              # 统一 Worker 生命周期、优雅停机（Graceful Shutdown）与指标注册
│   │       ├── search_indexer.go         # 异步消费修订事件更新 node_search_index（目标 P99 < 1s）
│   │       ├── publish_worker.go         # SSRF 加固 Webhook 投递、指数退避重试与租约超时回收器
│   │       ├── media_gc_worker.go        # 两阶段 Mark-and-Sweep 媒体回收（严格保护 R1-R4 引用根）
│   │       ├── sync_worker.go            # Readable Mirror 去抖批处理、ETag/SHA-256 对账、Full Snapshot 备份与代际 GC
│   │       ├── portability_worker.go     # 受并发与配额保护的异步流式导出与分片导入/撤回执行器
│   │       └── housekeeping_worker.go    # 过期会话、提案、审批单、幂等键、90 天退役别名、回收站/空间到期与 Outbox 有界裁剪
│   ├── infra/                            # 基础设施实现层（实现 domain/app 定义的 Port 接口）
│   │   ├── postgres/                     # pgx/v5 双连接池（OnlinePool 70% / WorkerPool 30%）、TxRunner、顾问锁、迁移器与 SQL 仓储
│   │   │   ├── pool.go
│   │   │   ├── tx.go
│   │   │   ├── advisory_lock.go
│   │   │   └── repo/
│   │   ├── blobstore/                    # CAS Blob 存储驱动（Local FS / S3）与 R1-R4 GC 锁注册
│   │   ├── security/                     # Argon2id、RFC 6238 TOTP、信封加密（AES-256-GCM + AAD）、DialContext SSRF 安全 HTTP 客户端、MIME 魔数白名单
│   │   ├── realtime/                     # 内存 + PG workspace_events SSE Broker、连接限流与回声过滤
│   │   ├── syncspi/                      # SyncTargetDriver SPI 实现（s3_compatible / local_fs os.OpenRoot）
│   │   └── observability/                # log/slog 强制脱敏日志、Prometheus 指标注册、/healthz & /readyz 探针
│   └── transport/                        # 传输接入层（各子包互不依赖，严禁包含领域写规则）
│       ├── httpapp/                      # 主工作区 /api/v1/*、SPA、SSE (/api/v1/events/stream)、双因子 CSRF 与可信代理中间件
│       ├── httpmcp/                      # Streamable HTTP MCP (/mcp)：Host/Origin 防重绑定、会话绑定、18 工具分发
│       ├── httpshare/                    # 物理/路由隔离的只读公开分享网关（/s/*、/internal-signed-assets/*）
│       ├── httpsandbox/                  # 无 Cookie 独立 HTML 产物沙箱源（/a/*）与强制安全响应头中间件
│       └── httpops/                      # 仅内网监听的可观测性端点（:9090 -> /healthz, /readyz, /metrics）
├── pkg/                                  # 仅包含可供独立 CLI 复用的无内部状态开放包格式定义（如 bundle manifest schema）
├── Dockerfile
└── docker-compose.yml
```

### 1.2 分层依赖规则（可机检无环边界）

为防止模块化单体演进为耦合泥球，项目通过持续集成（CI）静态检查（`golangci-lint` `depguard` 规则与 `internal/arch_test.go`）强制执行严格单向无环四层依赖：

```mermaid
flowchart TD
    CMD["cmd/budde (唯一组合根与多监听器编排)"]
    T_APP["internal/transport/httpapp (Workspace REST + SSE)"]
    T_MCP["internal/transport/httpmcp (Streamable HTTP MCP)"]
    T_SHARE["internal/transport/httpshare (Isolated Share Gateway)"]
    T_SBX["internal/transport/httpsandbox (No-Cookie Sandbox)"]
    T_OPS["internal/transport/httpops (:9090 Ops & Metrics)"]
    APP["internal/app/* (用例编排与异步 Worker)"]
    DOM["internal/domain/* (纯领域模型/状态机/AST/规则)"]
    INFRA["internal/infra/* (PG 双池/Blob/Security/SyncSPI/Realtime/Obs)"]
    CFG["internal/config (静态配置与拓扑校验)"]

    CMD --> T_APP
    CMD --> T_MCP
    CMD --> T_SHARE
    CMD --> T_SBX
    CMD --> T_OPS
    CMD --> APP
    CMD --> INFRA
    CMD --> CFG

    T_APP --> APP
    T_APP --> DOM
    T_MCP --> APP
    T_MCP --> DOM
    T_SHARE --> APP
    T_SHARE --> DOM
    T_SBX --> APP
    T_SBX --> DOM
    T_OPS --> INFRA

    APP --> DOM
    APP --> CFG
    INFRA -. "implements Ports" .-> APP
    INFRA --> DOM
    INFRA --> CFG
```

**强约束条目**：
1. **`internal/domain/*` 零基础设施依赖**：严禁导入 `net/http`、`github.com/jackc/pgx`、`aws-sdk-go-v2`、`internal/infra`、`internal/app` 或 `internal/transport`。
2. **`internal/transport/*` 互不依赖**：`transport/httpshare` 与 `transport/httpsandbox` 严禁导入 `transport/httpapp` 的所有者会话认证中间件或工作区 SPA 处理器，在编译期与运行期双层根除越权路由泄露。
3. **`internal/app/*` 禁止导入 `internal/transport/*` 与具体 `internal/infra/*` 实现包**：应用层仅依赖接口（Port），由 `cmd/budde` 组合根注入 PostgreSQL 仓储、Blob 驱动、SSE Broker 与 SSRF 安全客户端。
4. **跨领域写边界单一所有权**：仅 `app/workspace` 与 `app/editor` 写入 `nodes`/`node_revisions`；跨领域原子事务（如 `MoveNode`、`PurgeNode`、`PurgeSpace`）在应用编排层共享单个 `pgx.Tx` 依次调用各领域仓储方法完成，杜绝循环依赖。

### 1.3 PostgreSQL 连接池策略（`internal/infra/postgres/pool.go`）

- **M1 精简基线**：使用单个 `pgxpool.Pool`（显式 context 超时）+ **1 条独立非池化 `LISTEN` 专用连接**（`statement_timeout = 0`，供 SSE `EventBroker` 与 `search_indexer` 使用，防池超时断连）。
- **M3/M4 扩展（双连接池隔离）**：引入重型同步/发布/导入异步工作器后，按 `OnlinePool`（70%）/ `WorkerPool`（30%）逻辑拆分为两个隔离连接池，防止大批量任务耗尽在线编辑连接：

| 连接池实例 | 连接配额占比（50k 基准 `max=32`） | 关键会话超时参数 | 承载业务范围 |
| :--- | :---: | :--- | :--- |
| **`OnlinePool`** | `70%`（默认 `MaxConns = 22`，`MinConns = 4`） | `statement_timeout = 15s`<br>`lock_timeout = 5s`<br>`idle_in_transaction_session_timeout = 10s` | Workspace REST API、SSE 补发查询、Streamable HTTP MCP、Public Share Gateway、Sandbox 实时核验 |
| **`WorkerPool`** | `30%`（默认 `MaxConns = 10`，`MinConns = 2`） | `statement_timeout = 60s`<br>`lock_timeout = 10s`<br>`idle_in_transaction_session_timeout = 30s` | Search Indexer、Publish Worker、Storage Sync Worker、Portability 分片导入/导出、Media GC 与 Housekeeping |

> **一致性快照专用连接**：`Full Snapshot` 执行 `REPEATABLE READ READ ONLY` + `pg_export_snapshot()` 期间使用独立短生命周期受控只读连接，不长期占用 `OnlinePool` 配额。

### 1.4 M1 垂直切片与分阶段落地策略

M1 严格聚焦 `PRD-01` + `PRD-02` 核心文档工作台：
- **最小数据库迁移**：M1 仅落盘 `migrations/000001_m1_core.sql`（含 `users`、`owner_sessions`、`security_audit_logs`、`spaces`、`media_blobs`、`nodes`、`node_search_index`、`html_artifact_bundles`、`artifact_file_entries`、`artifact_staging_uploads`、`node_revisions`、`node_asset_refs`、`node_links`、`workspace_events`、`worker_checkpoints`、`pending_blob_deletions`）；
- **钩子解耦**：`internal/app/workspace` 通过 `NodeMutationHooks`（`OnNodeMoved` / `OnNodePurged`）解耦 M2–M4 表，确保 M1 在不存在生命周期/MCP/分享/同步表的情况下完整运行；
- **精简运行时**：使用 Go 1.24 标准库 `http.ServeMux`、`pressly/goose/v3` 内嵌迁移器、单一 `pgxpool`、`App (:8080)` + `Sandbox (:8082)`（均暴露 `/healthz`）；将 TOTP MFA、`:8081` 分享网关、`:9090` Ops 端口、双 `pgxpool`、高阶 `tx_xid` SSE 与 Workbox `CacheFirst` 媒体缓存延至 M2–M4。

---

## 2. PostgreSQL 16 完整关系模型与 DDL 规范

### 2.1 物理表与 PRD / DESIGN-01 领域实体映射对照表

| 物理表名（PostgreSQL 16） | 对应 PRD / `DESIGN-01` 实体 | 归属层级 | 核心不变量摘要 |
| :--- | :--- | :---: | :--- |
| `users`, `owner_sessions`, `owner_mfa_totp`, `owner_recovery_codes`, `security_audit_logs` | 所有者账号、会话、TOTP MFA、恢复码与安全审计 | `L0` | 单所有者 Argon2id、信封加密 TOTP 种子（带 AAD）、30s 步长防重放、单次恢复码、全安全事件留痕 |
| `spaces` | `Space` + `SpaceEgressPolicy` | `L0/L1` | `egress_policy` 默认全封闭、`policy_version` 乐观锁、`status` 三态 |
| `nodes` | `Node` | `L0` | 不可变 ULID、`parent_id` 递归自外键、`node_kind` 不可变、`presentation_mode`（`document \| note_card`）、Base62 `sort_order`、零生命周期列、零冗余全文 GIN |
| `node_search_index` | 全文与标题模糊检索单一投影表 | `L0` | 唯一 `tsv_document`（GIN）+ `title_trgm`（`pg_trgm` GIN），按 `deleted_at IS NULL` 部分索引，支撑 5 万篇 `<150ms` P95 |
| `node_revisions` | `NodeRevision` | `L0` | 严格无条件只追加不可变（移除冗余 `space_id`，`BEFORE UPDATE` 无条件抛错），`revision_number` 严格连续，Markdown/Artifact 载荷互斥 |
| `node_links` | `NodeLink` | `L0` | AST 提取 `[[ULID]]` 边，`(source_node_id, target_node_id, occurrence_index)` 唯一，`target_state` 随软删/恢复/清除原子联动 |
| `item_types`, `lifecycle_stages`, `node_lifecycles`, `lifecycle_batches`, `lifecycle_events` | `ItemType`, `LifecycleStage`, `NodeLifecycle`, `LifecycleBatch`, `LifecycleEvent` | `L1` | 严格 `1:0..1`（PK=FK `node_id`）、v1 零 `priority`/`due_date`、延迟复合外键强制 `INV-LC-01..05`、批次 `24h` 安全撤回 |
| `media_blobs`, `node_asset_refs` | `MediaBlob`, `NodeAssetRef` | `L0` | 空间隔离 `UNIQUE(space_id, sha256) WHERE gc_state <> 'deleting'`，延迟外键消除级联删除死锁，GC 唯一事实源 |
| `html_artifact_bundles`, `artifact_file_entries` | `HtmlArtifactBundle`, `ArtifactFileEntry` | `L0` | 不可变产物包，Manifest 精确查表防路径穿越，复用同空间 `media_blobs` |
| `public_shares`, `retired_share_slugs` | `PublicShare`（别名 `ShareLink`） | `L1` | 单节点 `UNIQUE(node_id) WHERE status='active'`、v1 强制单节点实时、Argon2id、`password_version`、90 天退役别名 |
| `publish_targets`, `external_publications`, `publish_delivery_logs` | `PublishTarget`, `ExternalPublication`, `PublishDeliveryLog` | `L2` | `remote_state` 与 `delivery_state` 正交分离、信封加密凭据（含 AAD）、租约防 `409` 死锁 |
| `mcp_tokens`, `mcp_sessions`, `mcp_idempotency_keys`, `mcp_audit_logs`, `node_period_bindings`, `node_append_dedupe` | `McpToken`（含 `rate_limit_tier`）与 MCP 运行时表 | `L1` | SHA-256 散列存库、会话绑定令牌、`UNIQUE NULLS NOT DISTINCT` 周期防双建 |
| `agent_activities`, `agent_proposals`, `pending_egress_approvals`, `inline_comments`, `workspace_events` | `AgentActivity`, `AgentProposal`, `PendingEgressApproval`, `InlineComment`, SSE 事件日志 | `L1` | 活跃公开节点强入提案、审批单锁定 `snapshot_revision` 与 Argon2id 哈希、SSE `event_seq` 追赶 |
| `sync_targets`, `sync_leases`, `sync_runs`, `sync_remote_states`, `sync_outbox_events`, `sync_error_logs` | `SyncTarget` 及同步可观测表 | `L2` | 事务型 Outbox、`full_snapshot` 强制 `all_spaces`、Per-Target 排他租约 |
| `import_plans`, `import_batches`, `import_batch_items`, `import_source_mappings`, `export_jobs` | 导入预检、批次与导出任务 | `L2` | 强制 Dry-Run 计划绑定、切片检查点可重入撤回、外部 `source_id` 隔离于 `L2`、`R3` GC 保护锁 |

### 2.2 完整 PostgreSQL 16 DDL 定义

> **外键延迟与级联防死锁设计原则**：
> 1. 所有参与跨空间移动（同时修改 `space_id`）的复合外键（`nodes`、`html_artifact_bundles`、`artifact_file_entries`、`node_asset_refs`、`node_lifecycles`）均声明为 `DEFERRABLE INITIALLY DEFERRED`，使单事务内按序更新父子表 `space_id` 在 `COMMIT` 时刻完成最终一致性校验，彻底杜绝语句中途 `SQLSTATE 23503`。
> 2. 所有可能与多路删除触发序冲突的引用保护外键均声明为 `ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED`（在 PostgreSQL 中，`RESTRICT` 不可延迟，而 `NO ACTION DEFERRABLE INITIALLY DEFERRED` 在 `COMMIT` 时同样强制禁止孤儿引用，同时允许单事务自底向上有序清除无冲突完成）。
> 3. 节点附属子表（`node_search_index`、`node_links`、`agent_activities`、`agent_proposals`、`pending_egress_approvals`、`inline_comments`、`public_shares`、`external_publications`、`node_period_bindings`、`import_source_mappings`）不建立冗余的 `space_id REFERENCES spaces(id) ON DELETE CASCADE`，彻底消除跨空间迁移后源空间物理清除误删已迁出节点数据的隐患。

```sql
-- ============================================================================
-- Budde Workspace PostgreSQL 16+ Relational Schema (Canonical DDL)
-- ============================================================================
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- ----------------------------------------------------------------------------
-- 1. 认证、多因素认证（MFA）与安全审计（Single-Owner Identity）
-- ----------------------------------------------------------------------------
CREATE TABLE users (
    id              CHAR(26) PRIMARY KEY, -- ULID
    email           VARCHAR(255) NOT NULL UNIQUE,
    display_name    VARCHAR(80)  NOT NULL,
    password_hash   TEXT         NOT NULL, -- Argon2id
    role            VARCHAR(16)  NOT NULL DEFAULT 'owner' CHECK (role IN ('owner')),
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TABLE owner_sessions (
    id              CHAR(26) PRIMARY KEY, -- ULID
    user_id         CHAR(26) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash      CHAR(64) NOT NULL UNIQUE, -- SHA-256(opaque 256-bit session token)
    -- CSRF 令牌改为无状态 HMAC-SHA256(csrf_key, session_id)，零冗余信封加密列
    mfa_verified    BOOLEAN  NOT NULL DEFAULT FALSE,
    user_agent      VARCHAR(255) NOT NULL DEFAULT '',
    client_ip       INET,
    expires_at      TIMESTAMPTZ  NOT NULL,
    revoked_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    last_seen_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_owner_sessions_user_active
    ON owner_sessions(user_id, expires_at) WHERE revoked_at IS NULL;

CREATE TABLE owner_mfa_totp (
    user_id         CHAR(26) PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    secret_enc      BYTEA       NOT NULL, -- 信封加密 TOTP 种子（AAD: budde:v1:owner_mfa_totp:<user_id>:secret_enc）
    enabled         BOOLEAN     NOT NULL DEFAULT FALSE,
    last_used_step  BIGINT      NOT NULL DEFAULT 0, -- 记录已消费 30s 时间步长，防同窗口重放
    enabled_at      TIMESTAMPTZ,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE owner_recovery_codes (
    id              CHAR(26) PRIMARY KEY, -- ULID
    user_id         CHAR(26) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    code_hash       TEXT     NOT NULL,    -- Argon2id，单次使用即标记 used_at
    used_at         TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_owner_recovery_unused
    ON owner_recovery_codes(user_id) WHERE used_at IS NULL;

CREATE TABLE security_audit_logs (
    id               CHAR(26) PRIMARY KEY, -- ULID
    occurred_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    event_type       VARCHAR(48) NOT NULL, -- login_success / login_failed / mfa_changed / token_revoked / egress_policy_changed / ssrf_blocked / share_bruteforce_alert 等
    actor_type       VARCHAR(16) NOT NULL CHECK (actor_type IN ('owner', 'agent', 'guest', 'system')),
    actor_id         VARCHAR(64) NOT NULL DEFAULT '',
    client_ip        INET,
    user_agent       VARCHAR(255) NOT NULL DEFAULT '',
    target_space_id  CHAR(26),
    target_entity_id CHAR(26),
    outcome          VARCHAR(24) NOT NULL CHECK (outcome IN ('allowed', 'denied', 'failed', 'alert')),
    details_json     JSONB       NOT NULL DEFAULT '{}'::jsonb -- 严格脱敏，禁止写入明文凭据
);
CREATE INDEX idx_security_audit_time ON security_audit_logs(occurred_at DESC);
CREATE INDEX idx_security_audit_event_time ON security_audit_logs(event_type, occurred_at DESC);

-- ----------------------------------------------------------------------------
-- 2. 空间信任域（Spaces & Egress Policy）
-- ----------------------------------------------------------------------------
CREATE TABLE spaces (
    id                       CHAR(26) PRIMARY KEY, -- ULID
    slug                     VARCHAR(64)  NOT NULL
        CHECK (slug ~ '^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$'),
    name                     VARCHAR(80)  NOT NULL CHECK (btrim(name) <> ''),
    description              VARCHAR(500) NOT NULL DEFAULT '',
    icon                     JSONB        NOT NULL DEFAULT '{"type":"lucide","value":"book-open","color_token":"blue"}'::jsonb,
    sort_order               VARCHAR(64)  NOT NULL, -- Base62 fractional index
    policy_preset            VARCHAR(24)  NOT NULL DEFAULT 'strict_private'
        CHECK (policy_preset IN ('strict_private', 'standard', 'publish_ready', 'custom')),
    egress_policy            JSONB        NOT NULL DEFAULT '{
        "allow_public_share": false,
        "allow_share_subtree": false,
        "allowed_publish_targets": [],
        "require_share_password": false,
        "default_share_ttl_hours": null,
        "max_share_ttl_hours": null,
        "allow_raw_markdown_download": true,
        "allow_artifact_external_media": false,
        "require_human_approval_for_mcp_egress": true,
        "mcp_draft_requires_approval": false,
        "require_approval_for_mcp_writes": false,
        "disable_offline_local_drafts": false
    }'::jsonb,
    policy_version           BIGINT       NOT NULL DEFAULT 1 CHECK (policy_version >= 1),
    enabled_modules          JSONB        NOT NULL DEFAULT '{"lifecycle": false}'::jsonb,
    lifecycle_config_version INTEGER      NOT NULL DEFAULT 0 CHECK (lifecycle_config_version >= 0),
    status                   VARCHAR(16)  NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'archived', 'trashed')),
    archived_at              TIMESTAMPTZ,
    deleted_at               TIMESTAMPTZ,
    purge_after_at           TIMESTAMPTZ,
    created_at               TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at               TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_spaces_status_timestamps CHECK (
        (status = 'active'   AND archived_at IS NULL AND deleted_at IS NULL AND purge_after_at IS NULL) OR
        (status = 'archived' AND archived_at IS NOT NULL AND deleted_at IS NULL) OR
        (status = 'trashed'  AND deleted_at IS NOT NULL AND purge_after_at IS NOT NULL)
    )
);
CREATE UNIQUE INDEX uq_spaces_slug_live ON spaces(slug) WHERE status <> 'trashed';
CREATE INDEX idx_spaces_sort ON spaces(sort_order ASC, id ASC) WHERE status <> 'trashed';

-- ----------------------------------------------------------------------------
-- 3. 媒体资产池（Space-Isolated MediaBlobs）
-- ----------------------------------------------------------------------------
CREATE TABLE media_blobs (
    id                  CHAR(26) PRIMARY KEY, -- ULID (MediaBlob.id)
    space_id            CHAR(26) NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    sha256              CHAR(64) NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    byte_size           BIGINT   NOT NULL CHECK (byte_size >= 0),
    mime_type           VARCHAR(128) NOT NULL,
    detected_ext        VARCHAR(24)  NOT NULL DEFAULT '',
    original_filename   VARCHAR(255) NOT NULL DEFAULT '',
    storage_key         VARCHAR(512) NOT NULL UNIQUE, -- blobs/{space_id}/{sha256}/{blob_id}
    gc_state            VARCHAR(16)  NOT NULL DEFAULT 'active'
        CHECK (gc_state IN ('active', 'unreferenced', 'deleting')),
    grace_until         TIMESTAMPTZ  NOT NULL DEFAULT (NOW() + INTERVAL '24 hours'),
    unreferenced_since  TIMESTAMPTZ,
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (space_id, id) -- 供跨表空间一致性延迟复合外键引用
);
-- 空间内活跃/未引用去重索引（排除 deleting 状态，彻底消除上传与 GC 物理删竞态）
CREATE UNIQUE INDEX uq_media_blobs_space_sha256_live
    ON media_blobs(space_id, sha256) WHERE gc_state <> 'deleting';
CREATE INDEX idx_media_blobs_gc_sweep
    ON media_blobs(gc_state, unreferenced_since) WHERE gc_state IN ('unreferenced', 'deleting');

-- ----------------------------------------------------------------------------
-- 4. 递归文档树核心节点（Nodes — 零生命周期列、零冗余全文 GIN）
-- ----------------------------------------------------------------------------
CREATE TABLE nodes (
    id                        CHAR(26) PRIMARY KEY, -- 不可变 ULID
    space_id                  CHAR(26) NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    parent_id                 CHAR(26),             -- 递归自外键，NULL 表示空间根或软删批次根
    node_kind                 VARCHAR(24)  NOT NULL
        CHECK (node_kind IN ('markdown', 'html_artifact')),
    title                     VARCHAR(255) NOT NULL DEFAULT 'Untitled',
    slug                      VARCHAR(128) NOT NULL
        CHECK (slug ~ '^[a-z0-9]([a-z0-9-]{0,126}[a-z0-9])?$' AND position('--' in slug) = 0),
    icon                      JSONB,
    content_md                TEXT,                 -- node_kind = 'markdown' 时 NOT NULL，规范化 LF；html_artifact 严格 NULL
    frontmatter_json          JSONB        NOT NULL DEFAULT '{}'::jsonb,
    active_artifact_bundle_id CHAR(26),             -- 延迟复合外键至 html_artifact_bundles(space_id, id)
    content_hash              CHAR(64)     NOT NULL CHECK (content_hash ~ '^[0-9a-f]{64}$'),
    sort_order                VARCHAR(64)  NOT NULL, -- Base62 分数索引（全栈统一命名 sort_order）
    current_revision          INTEGER      NOT NULL DEFAULT 1 CHECK (current_revision >= 1),
    tags                      TEXT[]       NOT NULL DEFAULT '{}',
    word_count                INTEGER      NOT NULL DEFAULT 0 CHECK (word_count >= 0),
    has_children              BOOLEAN      NOT NULL DEFAULT FALSE,
    deleted_at                TIMESTAMPTZ,
    deleted_root_id           CHAR(26),
    original_parent_id        CHAR(26),
    created_at                TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at                TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (space_id, id),
    -- 强制同空间父子约束（延迟校验以支持跨空间子树原子迁移）
    CONSTRAINT fk_nodes_same_space_parent
        FOREIGN KEY (space_id, parent_id) REFERENCES nodes(space_id, id) DEFERRABLE INITIALLY DEFERRED,
    CONSTRAINT chk_nodes_no_self_parent CHECK (parent_id IS NULL OR parent_id <> id),
    -- 严格载荷互斥约束：markdown 禁挂产物包；html_artifact 禁存正文
    CONSTRAINT chk_nodes_kind_payload CHECK (
        (node_kind = 'markdown' AND content_md IS NOT NULL AND active_artifact_bundle_id IS NULL) OR
        (node_kind = 'html_artifact' AND content_md IS NULL)
    ),
    CONSTRAINT chk_nodes_trash_consistency CHECK (
        (deleted_at IS NULL AND deleted_root_id IS NULL) OR
        (deleted_at IS NOT NULL AND deleted_root_id IS NOT NULL)
    )
);
CREATE INDEX idx_nodes_tree_children
    ON nodes(space_id, parent_id, sort_order ASC, id ASC) WHERE deleted_at IS NULL;
CREATE INDEX idx_nodes_root_children
    ON nodes(space_id, sort_order ASC, id ASC) WHERE parent_id IS NULL AND deleted_at IS NULL;
CREATE UNIQUE INDEX uq_nodes_sibling_slug_live
    ON nodes(space_id, parent_id, slug) NULLS NOT DISTINCT WHERE deleted_at IS NULL;
CREATE INDEX idx_nodes_trash_roots
    ON nodes(space_id, deleted_at DESC) WHERE deleted_at IS NOT NULL AND deleted_root_id = id;
CREATE INDEX idx_nodes_deleted_root_id
    ON nodes(space_id, deleted_root_id) WHERE deleted_root_id IS NOT NULL;
CREATE INDEX idx_nodes_tags_gin ON nodes USING GIN (tags) WHERE deleted_at IS NULL;

-- 全文与标题模糊检索唯一投影表（与 nodes 正文写放大彻底分离，保护 HOT 更新并支撑 5 万篇 P95 < 150ms）
CREATE TABLE node_search_index (
    node_id        CHAR(26) PRIMARY KEY REFERENCES nodes(id) ON DELETE CASCADE,
    space_id       CHAR(26) NOT NULL, -- 由 MoveNode 同步更新，不设 spaces ON DELETE CASCADE
    node_kind      VARCHAR(24) NOT NULL,
    title_trgm     TEXT        NOT NULL,
    plain_excerpt  TEXT        NOT NULL DEFAULT '',
    tsv_document   TSVECTOR    NOT NULL,
    indexed_rev    INTEGER     NOT NULL,
    deleted_at     TIMESTAMPTZ,       -- 与 nodes.deleted_at 同步，软删/恢复 O(1) 可见性切换
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_search_tsv_gin
    ON node_search_index USING GIN (tsv_document) WHERE deleted_at IS NULL;
CREATE INDEX idx_search_title_trgm_gin
    ON node_search_index USING GIN (title_trgm gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX idx_search_space_kind
    ON node_search_index(space_id, node_kind) WHERE deleted_at IS NULL;

-- HTML 产物包与文件清单（Artifact Manifest SSOT）
CREATE TABLE html_artifact_bundles (
    id              CHAR(26) PRIMARY KEY, -- ULID
    space_id        CHAR(26) NOT NULL,    -- 同空间约束由延迟复合外键 fk_bundle_same_space_node 保障
    node_id         CHAR(26) NOT NULL,
    bundle_kind     VARCHAR(16) NOT NULL CHECK (bundle_kind IN ('single_file', 'multi_file')),
    entry_path      VARCHAR(512) NOT NULL,
    total_bytes     BIGINT       NOT NULL CHECK (total_bytes >= 0),
    file_count      INTEGER      NOT NULL CHECK (file_count >= 1 AND file_count <= 500),
    manifest_sha256 CHAR(64)     NOT NULL CHECK (manifest_sha256 ~ '^[0-9a-f]{64}$'),
    csp_profile     VARCHAR(32)  NOT NULL DEFAULT 'strict_offline'
        CHECK (csp_profile IN ('strict_offline', 'strict_offline_no_eval', 'allow_https_static_media')),
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (space_id, id),
    CONSTRAINT fk_bundle_same_space_node
        FOREIGN KEY (space_id, node_id) REFERENCES nodes(space_id, id)
        ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED
);

ALTER TABLE nodes
    ADD CONSTRAINT fk_nodes_active_artifact_bundle
    FOREIGN KEY (space_id, active_artifact_bundle_id)
    REFERENCES html_artifact_bundles(space_id, id) DEFERRABLE INITIALLY DEFERRED;

CREATE TABLE artifact_file_entries (
    bundle_id       CHAR(26)     NOT NULL REFERENCES html_artifact_bundles(id) ON DELETE CASCADE,
    space_id        CHAR(26)     NOT NULL,
    relative_path   VARCHAR(512) NOT NULL,
    blob_id         CHAR(26)     NOT NULL,
    mime_type       VARCHAR(128) NOT NULL,
    byte_size       BIGINT       NOT NULL CHECK (byte_size >= 0),
    PRIMARY KEY (bundle_id, relative_path),
    CONSTRAINT fk_artifact_entry_same_space_blob
        FOREIGN KEY (space_id, blob_id) REFERENCES media_blobs(space_id, id)
        ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX idx_artifact_entries_blob ON artifact_file_entries(blob_id);

-- 两阶段多入口 HTML 产物 ZIP 暂存表（TTL 10m，免重传压缩包）
CREATE TABLE artifact_staging_uploads (
    id                CHAR(26) PRIMARY KEY, -- ULID (staging_upload_id)
    space_id          CHAR(26) NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    target_node_id    CHAR(26),             -- 非空表示替换已有产物节点；空表示新建
    staging_path      VARCHAR(512) NOT NULL,
    candidate_entries JSONB    NOT NULL DEFAULT '[]'::jsonb,
    total_bytes       BIGINT   NOT NULL CHECK (total_bytes >= 0),
    expires_at        TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '10 minutes'),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_artifact_staging_expires ON artifact_staging_uploads(expires_at);

-- 持久化待删除物理对象队列（防止 PurgeSpace COMMIT 后进程崩溃导致对象永久泄漏）
CREATE TABLE pending_blob_deletions (
    id           CHAR(26) PRIMARY KEY, -- ULID
    storage_key  VARCHAR(512) NOT NULL UNIQUE,
    space_id     CHAR(26),
    enqueued_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    attempts     INTEGER     NOT NULL DEFAULT 0,
    last_error   VARCHAR(512) NOT NULL DEFAULT ''
);
CREATE INDEX idx_pending_blob_del_enqueued ON pending_blob_deletions(enqueued_at ASC);

-- ----------------------------------------------------------------------------
-- 5. 无条件只追加不可变修订历史（NodeRevisions）与资产/双链引用
-- ----------------------------------------------------------------------------
CREATE TABLE node_revisions (
    id                   CHAR(26) PRIMARY KEY, -- ULID
    node_id              CHAR(26) NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    revision_number      INTEGER  NOT NULL CHECK (revision_number >= 1),
    previous_revision    INTEGER,
    title_snapshot       VARCHAR(255) NOT NULL,
    content_md_snapshot  TEXT,
    frontmatter_snapshot JSONB    NOT NULL DEFAULT '{}'::jsonb,
    artifact_bundle_id   CHAR(26) REFERENCES html_artifact_bundles(id)
        ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED,
    content_hash         CHAR(64) NOT NULL,
    is_checkpoint        BOOLEAN  NOT NULL DEFAULT TRUE,
    change_source        VARCHAR(32) NOT NULL CHECK (change_source IN (
        'web_manual', 'web_autosave', 'mcp_patch', 'mcp_append', 'mcp_artifact',
        'conflict_resolution', 'metadata_title', 'rollback', 'import_batch', 'system_migration'
    )),
    author_type          VARCHAR(16) NOT NULL CHECK (author_type IN ('owner', 'agent', 'system')),
    author_id            VARCHAR(64) NOT NULL,
    summary              VARCHAR(240) NOT NULL DEFAULT '',
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (node_id, revision_number),
    CONSTRAINT chk_rev_chain CHECK (
        (revision_number = 1 AND previous_revision IS NULL) OR
        (revision_number > 1 AND previous_revision = revision_number - 1)
    ),
    CONSTRAINT chk_rev_payload_mutex CHECK (
        (content_md_snapshot IS NOT NULL AND artifact_bundle_id IS NULL) OR
        (content_md_snapshot IS NULL AND artifact_bundle_id IS NOT NULL)
    )
);
CREATE INDEX idx_node_revisions_node_desc ON node_revisions(node_id, revision_number DESC);

-- 数据库层无条件禁止任何列 UPDATE（不含冗余 space_id，跨空间移动零原地改写，彻底杜绝审计元数据篡改）
CREATE OR REPLACE FUNCTION fn_guard_node_revisions_immutable() RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'node_revisions is append-only immutable';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_node_revisions_immutable
    BEFORE UPDATE ON node_revisions
    FOR EACH ROW EXECUTE FUNCTION fn_guard_node_revisions_immutable();

-- 禁止创建后修改 nodes.node_kind（对齐 PRD-01 §3.1）
CREATE OR REPLACE FUNCTION fn_guard_node_kind_immutable() RETURNS TRIGGER AS $$
BEGIN
    IF NEW.node_kind <> OLD.node_kind THEN
        RAISE EXCEPTION 'nodes.node_kind is immutable after creation';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_nodes_kind_immutable
    BEFORE UPDATE OF node_kind ON nodes
    FOR EACH ROW EXECUTE FUNCTION fn_guard_node_kind_immutable();

-- Markdown / Frontmatter 资产引用表（GC 与分享归属校验唯一事实源）
CREATE TABLE node_asset_refs (
    id              CHAR(26) PRIMARY KEY, -- ULID
    space_id        CHAR(26) NOT NULL,
    node_id         CHAR(26) NOT NULL,
    revision_number INTEGER,              -- NULL 表示当前活跃版本；非空表示对应历史修订
    blob_id         CHAR(26) NOT NULL,
    ref_source      VARCHAR(24) NOT NULL DEFAULT 'markdown_body'
        CHECK (ref_source IN ('markdown_body', 'frontmatter')),
    logical_path    VARCHAR(512) NOT NULL,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT fk_asset_refs_same_space_node
        FOREIGN KEY (space_id, node_id) REFERENCES nodes(space_id, id)
        ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    CONSTRAINT fk_asset_refs_same_space_blob
        FOREIGN KEY (space_id, blob_id) REFERENCES media_blobs(space_id, id)
        ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED
);
CREATE UNIQUE INDEX uq_node_asset_refs_dedup
    ON node_asset_refs(node_id, revision_number, blob_id, ref_source, logical_path) NULLS NOT DISTINCT;
CREATE INDEX idx_node_asset_refs_blob_id ON node_asset_refs(blob_id);
CREATE INDEX idx_node_asset_refs_node_live ON node_asset_refs(node_id, blob_id) WHERE revision_number IS NULL;

-- 双向链接图（[[ULID]] 提取边）
CREATE TABLE node_links (
    id               CHAR(26) PRIMARY KEY, -- ULID
    source_space_id  CHAR(26) NOT NULL,    -- 由 MoveNode 同步更新，不设 spaces ON DELETE CASCADE
    source_node_id   CHAR(26) NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    target_node_id   CHAR(26) NOT NULL,    -- 不设 FK，保留 trashed/purged 断链态
    target_state     VARCHAR(16) NOT NULL DEFAULT 'active'
        CHECK (target_state IN ('active', 'trashed', 'purged')),
    display_alias    VARCHAR(255),
    heading_anchor   VARCHAR(128),
    context_snippet  VARCHAR(300) NOT NULL DEFAULT '',
    occurrence_index INTEGER      NOT NULL DEFAULT 0 CHECK (occurrence_index >= 0),
    UNIQUE (source_node_id, target_node_id, occurrence_index)
);
CREATE INDEX idx_node_links_source ON node_links(source_node_id);
CREATE INDEX idx_node_links_target ON node_links(target_node_id, source_node_id);

-- ----------------------------------------------------------------------------
-- 6. 正交可选生命周期模块（1:0..1 NodeLifecycle，v1 无 priority / due_date）
-- ----------------------------------------------------------------------------
CREATE TABLE item_types (
    id                  CHAR(26) PRIMARY KEY, -- ULID (ItemType)
    space_id            CHAR(26) NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    slug                VARCHAR(40) NOT NULL CHECK (slug ~ '^[a-z0-9][a-z0-9-]{0,39}$'),
    name                VARCHAR(32) NOT NULL CHECK (btrim(name) <> ''),
    color_token         VARCHAR(24) NOT NULL CHECK (color_token IN (
        'accent-blue', 'accent-teal', 'accent-green', 'accent-amber',
        'accent-orange', 'accent-rose', 'accent-purple', 'accent-slate'
    )),
    icon                VARCHAR(40) NOT NULL,
    default_review_days INTEGER     CHECK (default_review_days IS NULL OR default_review_days BETWEEN 1 AND 365),
    sort_order          INTEGER     NOT NULL DEFAULT 0,
    is_default          BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (space_id, id),
    UNIQUE (space_id, slug),
    UNIQUE (space_id, name)
);
CREATE UNIQUE INDEX uq_item_types_default_per_space
    ON item_types(space_id) WHERE is_default = TRUE;

CREATE TABLE lifecycle_stages (
    id              CHAR(26) PRIMARY KEY, -- ULID (LifecycleStage)
    space_id        CHAR(26) NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    item_type_id    CHAR(26) NOT NULL,
    slug            VARCHAR(40) NOT NULL CHECK (slug ~ '^[a-z0-9][a-z0-9-]{0,39}$'),
    name            VARCHAR(24) NOT NULL CHECK (btrim(name) <> ''),
    color_token     VARCHAR(24) NOT NULL CHECK (color_token IN (
        'accent-blue', 'accent-teal', 'accent-green', 'accent-amber',
        'accent-orange', 'accent-rose', 'accent-purple', 'accent-slate'
    )),
    sort_order      INTEGER     NOT NULL DEFAULT 0,
    is_initial      BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (space_id, item_type_id, id),
    UNIQUE (item_type_id, slug),
    UNIQUE (item_type_id, name),
    CONSTRAINT fk_stages_same_space_type
        FOREIGN KEY (space_id, item_type_id) REFERENCES item_types(space_id, id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX uq_lifecycle_stages_initial_per_type
    ON lifecycle_stages(item_type_id) WHERE is_initial = TRUE;

CREATE TABLE node_lifecycles (
    node_id              CHAR(26) PRIMARY KEY, -- 1:0..1 PK=FK
    space_id             CHAR(26) NOT NULL,
    status               VARCHAR(16) NOT NULL DEFAULT 'pool'
        CHECK (status IN ('pool', 'active', 'paused', 'done', 'archived')),
    entry_presentation   VARCHAR(16) NOT NULL DEFAULT 'expanded'
        CHECK (entry_presentation IN ('card', 'expanded')),
    item_type_id         CHAR(26),
    stage_id             CHAR(26),
    previous_status      VARCHAR(16) CHECK (previous_status IS NULL OR previous_status IN ('pool', 'active', 'paused', 'done')),
    previous_stage_id    CHAR(26),
    is_pinned            BOOLEAN     NOT NULL DEFAULT FALSE,
    pinned_at            TIMESTAMPTZ,
    review_mode          VARCHAR(16) NOT NULL DEFAULT 'inherit'
        CHECK (review_mode IN ('inherit', 'custom', 'disabled')),
    review_days_override INTEGER     CHECK (review_days_override IS NULL OR review_days_override BETWEEN 1 AND 365),
    last_reviewed_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    next_review_due_at   TIMESTAMPTZ,
    entered_stage_at     TIMESTAMPTZ,
    completed_at         TIMESTAMPTZ,
    archived_at          TIMESTAMPTZ,
    lifecycle_version    INTEGER     NOT NULL DEFAULT 1 CHECK (lifecycle_version >= 1),
    enrolled_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- INV-LC-01 & INV-LC-02：延迟复合外键强约束空间与类型/阶段归属，同时支持跨空间迁移与有序清除
    CONSTRAINT fk_lc_same_space_node
        FOREIGN KEY (space_id, node_id) REFERENCES nodes(space_id, id)
        ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    CONSTRAINT fk_lc_same_space_type
        FOREIGN KEY (space_id, item_type_id) REFERENCES item_types(space_id, id)
        ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED,
    CONSTRAINT fk_lc_same_type_stage
        FOREIGN KEY (space_id, item_type_id, stage_id) REFERENCES lifecycle_stages(space_id, item_type_id, id)
        ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED,
    CONSTRAINT fk_lc_same_type_prev_stage
        FOREIGN KEY (space_id, item_type_id, previous_stage_id) REFERENCES lifecycle_stages(space_id, item_type_id, id)
        ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED,
    -- INV-LC-03：严格分态字段闭合
    CONSTRAINT chk_lc_state_closure CHECK (
        (status IN ('active', 'paused', 'done')
            AND item_type_id IS NOT NULL AND stage_id IS NOT NULL
            AND previous_status IS NULL AND previous_stage_id IS NULL AND archived_at IS NULL)
        OR
        (status = 'pool'
            AND stage_id IS NULL AND previous_status IS NULL AND previous_stage_id IS NULL AND archived_at IS NULL)
        OR
        (status = 'archived'
            AND stage_id IS NULL AND archived_at IS NOT NULL AND previous_status IS NOT NULL
            AND (
                (previous_status = 'pool' AND previous_stage_id IS NULL) OR
                (previous_status IN ('active', 'paused', 'done') AND item_type_id IS NOT NULL AND previous_stage_id IS NOT NULL)
            ))
    ),
    -- INV-LC-04：复盘模式与截止时间一致性
    CONSTRAINT chk_lc_review_consistency CHECK (
        ((review_mode = 'custom' AND review_days_override IS NOT NULL) OR
         (review_mode <> 'custom' AND review_days_override IS NULL))
        AND
        (((status <> 'active' OR review_mode = 'disabled') AND next_review_due_at IS NULL) OR
         (status = 'active' AND review_mode <> 'disabled'))
    )
);
CREATE INDEX idx_lc_needs_review
    ON node_lifecycles(space_id, next_review_due_at ASC)
    WHERE status = 'active' AND next_review_due_at IS NOT NULL;
CREATE INDEX idx_lc_board_active
    ON node_lifecycles(space_id, status, item_type_id, stage_id);
CREATE INDEX idx_lc_archived_desc
    ON node_lifecycles(space_id, archived_at DESC)
    WHERE status = 'archived';

CREATE TABLE lifecycle_batches (
    id              CHAR(26) PRIMARY KEY, -- ULID
    space_id        CHAR(26) NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    batch_type      VARCHAR(32) NOT NULL CHECK (batch_type IN ('batch_archive_done', 'batch_triage')),
    actor_type      VARCHAR(16) NOT NULL CHECK (actor_type IN ('owner', 'system')),
    actor_id        VARCHAR(64) NOT NULL,
    idempotency_key VARCHAR(128),
    affected_count  INTEGER     NOT NULL CHECK (affected_count >= 0 AND affected_count <= 500),
    items_snapshot  JSONB       NOT NULL DEFAULT '[]'::jsonb,
    expires_at      TIMESTAMPTZ NOT NULL,
    undone_at       TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX uq_lc_batches_idempotency
    ON lifecycle_batches(space_id, batch_type, idempotency_key) WHERE idempotency_key IS NOT NULL;

CREATE TABLE lifecycle_events (
    id              CHAR(26) PRIMARY KEY, -- ULID
    space_id        CHAR(26) NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    node_id         CHAR(26) REFERENCES nodes(id) ON DELETE SET NULL,
    batch_id        CHAR(26) REFERENCES lifecycle_batches(id) ON DELETE SET NULL,
    event_type      VARCHAR(32) NOT NULL CHECK (event_type IN (
        'enrolled', 'detached', 'status_changed', 'stage_changed', 'type_changed',
        'reviewed', 'expanded_presentation', 'batch_archived', 'batch_undone',
        'restored', 'config_migrated', 'cross_space_migrated'
    )),
    actor_type      VARCHAR(16) NOT NULL CHECK (actor_type IN ('owner', 'agent', 'system')),
    actor_id        VARCHAR(64) NOT NULL,
    from_state      JSONB,
    to_state        JSONB,
    reason          VARCHAR(240) NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_lc_events_space_time ON lifecycle_events(space_id, created_at DESC);
CREATE INDEX idx_lc_events_node_time ON lifecycle_events(node_id, created_at DESC) WHERE node_id IS NOT NULL;

-- ----------------------------------------------------------------------------
-- 7. 独立公开分享网关与外部发布 SPI（PublicShares, PublishTargets, Publications）
-- ----------------------------------------------------------------------------
CREATE TABLE public_shares (
    id                         CHAR(26) PRIMARY KEY, -- ULID
    space_id                   CHAR(26) NOT NULL,    -- 不设 spaces ON DELETE CASCADE，随 node_id 或 PurgeSpace 清理
    node_id                    CHAR(26) NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    short_code                 VARCHAR(16) NOT NULL UNIQUE, -- 12 位 CSPRNG Base62
    token_hash                 CHAR(64)    NOT NULL UNIQUE, -- SHA-256(short_code)
    custom_slug                VARCHAR(64) UNIQUE
        CHECK (custom_slug IS NULL OR (custom_slug ~ '^[a-z0-9][a-z0-9-]{2,62}[a-z0-9]$' AND position('--' in custom_slug) = 0)),
    scope_mode                 VARCHAR(16) NOT NULL DEFAULT 'single_node'
        CHECK (scope_mode IN ('single_node', 'subtree')), -- v1 API 硬限制为 single_node
    snapshot_mode              VARCHAR(20) NOT NULL DEFAULT 'live'
        CHECK (snapshot_mode IN ('live', 'pinned_revision')), -- v1 API 硬限制为 live
    pinned_revision            INTEGER     CHECK (pinned_revision IS NULL OR pinned_revision >= 1),
    included_embedded_node_ids CHAR(26)[]  NOT NULL DEFAULT '{}', -- 显式授权单节点分享中包含的内嵌同空间 HTML 产物
    status                     VARCHAR(24) NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'suspended_by_policy', 'expired', 'revoked')),
    password_hash              TEXT,       -- Argon2id
    password_version           INTEGER     NOT NULL DEFAULT 1 CHECK (password_version >= 1),
    expires_at                 TIMESTAMPTZ,
    show_toc                   BOOLEAN     NOT NULL DEFAULT TRUE,
    allow_raw_download         BOOLEAN     NOT NULL DEFAULT FALSE,
    view_count                 BIGINT      NOT NULL DEFAULT 0,
    last_accessed_at           TIMESTAMPTZ,
    created_by                 VARCHAR(64) NOT NULL,
    created_at                 TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at                 TIMESTAMPTZ,
    revoke_reason              VARCHAR(24) CHECK (revoke_reason IS NULL OR revoke_reason IN (
        'manual', 'policy_cascade', 'node_deleted', 'node_moved_space',
        'space_deleted', 'space_archived', 'expired_gc'
    )),
    CONSTRAINT chk_share_snapshot CHECK (
        (snapshot_mode = 'live' AND pinned_revision IS NULL) OR
        (snapshot_mode = 'pinned_revision' AND scope_mode = 'single_node' AND pinned_revision IS NOT NULL)
    )
);
CREATE UNIQUE INDEX uq_public_shares_one_active_per_node ON public_shares(node_id) WHERE status = 'active';
CREATE INDEX idx_public_shares_space_status ON public_shares(space_id, status);

CREATE TABLE retired_share_slugs (
    slug        VARCHAR(64) PRIMARY KEY,
    node_id     CHAR(26)    NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    retired_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at  TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '90 days')
);
CREATE INDEX idx_retired_slugs_expires ON retired_share_slugs(expires_at);

CREATE TABLE publish_targets (
    id                   CHAR(26) PRIMARY KEY, -- ULID
    name                 VARCHAR(80)  NOT NULL,
    slug                 VARCHAR(64)  NOT NULL CHECK (slug ~ '^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$'),
    description          VARCHAR(240) NOT NULL DEFAULT '',
    endpoint_url         TEXT         NOT NULL,
    auth_type            VARCHAR(24)  NOT NULL DEFAULT 'hmac_sha256'
        CHECK (auth_type IN ('hmac_sha256', 'bearer', 'hmac_and_bearer')),
    signing_secret_enc   BYTEA,       -- 信封加密（AAD 绑定 publish_targets:<id>:signing_secret_enc）
    bearer_token_enc     BYTEA,       -- 信封加密（AAD 绑定 publish_targets:<id>:bearer_token_enc）
    secret_fingerprint   VARCHAR(32)  NOT NULL DEFAULT '', -- 脱敏尾缀如 whsec_****9f2a
    supported_actions    TEXT[]       NOT NULL CHECK (cardinality(supported_actions) >= 1),
    supported_node_types TEXT[]       NOT NULL DEFAULT ARRAY['markdown'],
    timeout_ms           INTEGER      NOT NULL DEFAULT 10000 CHECK (timeout_ms BETWEEN 1000 AND 30000),
    max_retries          INTEGER      NOT NULL DEFAULT 3 CHECK (max_retries BETWEEN 0 AND 5),
    asset_url_ttl_sec    INTEGER      NOT NULL DEFAULT 900 CHECK (asset_url_ttl_sec BETWEEN 60 AND 3600),
    custom_headers       JSONB        NOT NULL DEFAULT '{}'::jsonb,
    is_enabled           BOOLEAN      NOT NULL DEFAULT TRUE,
    deleted_at           TIMESTAMPTZ,
    created_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX uq_publish_targets_slug_live ON publish_targets(slug) WHERE deleted_at IS NULL;

CREATE TABLE external_publications (
    id                       CHAR(26) PRIMARY KEY, -- ULID
    space_id                 CHAR(26) NOT NULL,    -- 由 MoveNode 同步更新，不设 spaces ON DELETE CASCADE
    node_id                  CHAR(26) NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    target_id                CHAR(26) NOT NULL REFERENCES publish_targets(id) ON DELETE RESTRICT,
    remote_state             VARCHAR(16) NOT NULL DEFAULT 'none'
        CHECK (remote_state IN ('none', 'draft', 'published', 'unpublished')),
    delivery_state           VARCHAR(16) NOT NULL DEFAULT 'idle'
        CHECK (delivery_state IN ('idle', 'pending', 'failed')),
    last_action              VARCHAR(16) CHECK (last_action IS NULL OR last_action IN ('draft', 'publish', 'unpublish')),
    last_idempotency_key     VARCHAR(128),
    pending_snapshot_rev     INTEGER,
    published_revision       INTEGER,
    external_id              VARCHAR(256),
    external_url             TEXT CHECK (external_url IS NULL OR external_url ~* '^https?://'),
    ext_meta                 JSONB       NOT NULL DEFAULT '{}'::jsonb,
    policy_detached          BOOLEAN     NOT NULL DEFAULT FALSE,
    allow_one_time_unpublish BOOLEAN     NOT NULL DEFAULT FALSE,
    lease_owner              VARCHAR(64),
    lease_expires_at         TIMESTAMPTZ,
    last_error_code          VARCHAR(64),
    last_error_message       VARCHAR(512),
    attempt_count            INTEGER     NOT NULL DEFAULT 0,
    next_retry_at            TIMESTAMPTZ,
    last_synced_at           TIMESTAMPTZ,
    created_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (node_id, target_id)
);
CREATE INDEX idx_ext_pub_pending_due
    ON external_publications(next_retry_at ASC, lease_expires_at ASC)
    WHERE delivery_state = 'pending';
CREATE INDEX idx_ext_pub_space_target ON external_publications(space_id, target_id);

CREATE TABLE publish_delivery_logs (
    delivery_id       CHAR(26) PRIMARY KEY, -- ULID
    publication_id    CHAR(26) NOT NULL REFERENCES external_publications(id) ON DELETE CASCADE,
    node_id           CHAR(26) NOT NULL,
    action            VARCHAR(16) NOT NULL,
    idempotency_key   VARCHAR(128) NOT NULL,
    snapshot_revision INTEGER  NOT NULL,
    attempt_no        INTEGER  NOT NULL DEFAULT 1,
    http_status       INTEGER,
    latency_ms        INTEGER,
    error_code        VARCHAR(64),
    response_excerpt  VARCHAR(2048) NOT NULL DEFAULT '',
    is_aborted        BOOLEAN  NOT NULL DEFAULT FALSE,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_pub_logs_pub_time ON publish_delivery_logs(publication_id, created_at DESC);

-- ----------------------------------------------------------------------------
-- 8. MCP 令牌、会话、幂等、审计与 AI 审阅闭环（MCP & Agent Inbox）
-- ----------------------------------------------------------------------------
CREATE TABLE mcp_tokens (
    id                    CHAR(26) PRIMARY KEY, -- ULID
    name                  VARCHAR(64) NOT NULL,
    token_prefix          CHAR(12)    NOT NULL, -- bdw_mcp_xxxx
    token_hash            CHAR(64)    NOT NULL UNIQUE, -- SHA-256(raw bearer secret)
    space_scopes          JSONB       NOT NULL DEFAULT '[]'::jsonb, -- [{space_id, capabilities[], allow_cross_space_downgrade?}]
    rate_limit_tier       VARCHAR(16) NOT NULL DEFAULT 'standard'
        CHECK (rate_limit_tier IN ('restricted', 'standard', 'elevated')), -- 对齐 PRD-00 §3.2
    rotated_from_token_id CHAR(26)    REFERENCES mcp_tokens(id) ON DELETE SET NULL,
    expires_at            TIMESTAMPTZ,
    last_used_at          TIMESTAMPTZ,
    last_used_ip          INET,
    revoked_at            TIMESTAMPTZ,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_mcp_tokens_active ON mcp_tokens(token_hash) WHERE revoked_at IS NULL;

CREATE TABLE mcp_sessions (
    session_id      VARCHAR(64) PRIMARY KEY,
    token_id        CHAR(26)    NOT NULL REFERENCES mcp_tokens(id) ON DELETE CASCADE,
    protocol_ver    VARCHAR(32) NOT NULL,
    client_info     JSONB       NOT NULL DEFAULT '{}'::jsonb,
    expires_at      TIMESTAMPTZ NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_active_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_mcp_sessions_token ON mcp_sessions(token_id);

CREATE TABLE mcp_idempotency_keys (
    token_id          CHAR(26)     NOT NULL REFERENCES mcp_tokens(id) ON DELETE CASCADE,
    tool_name         VARCHAR(64)  NOT NULL,
    idempotency_key   VARCHAR(128) NOT NULL,
    request_hash      CHAR(64)     NOT NULL,
    status            VARCHAR(16)  NOT NULL CHECK (status IN ('in_progress', 'completed')),
    response_payload  JSONB,
    expires_at        TIMESTAMPTZ  NOT NULL DEFAULT (NOW() + INTERVAL '24 hours'),
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    PRIMARY KEY (token_id, tool_name, idempotency_key)
);
CREATE INDEX idx_mcp_idem_expires ON mcp_idempotency_keys(expires_at);

CREATE TABLE mcp_audit_logs (
    id                    CHAR(26) PRIMARY KEY, -- ULID
    occurred_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    token_id              CHAR(26),
    token_prefix          CHAR(12),
    token_name            VARCHAR(64),
    session_id            VARCHAR(64),
    tool_name             VARCHAR(64) NOT NULL,
    target_space_id       CHAR(26),
    target_node_id        CHAR(26),
    idempotency_key       VARCHAR(128),
    args_redacted_summary JSONB       NOT NULL DEFAULT '{}'::jsonb,
    outcome               VARCHAR(32) NOT NULL,
    error_code            VARCHAR(64),
    revision_before       INTEGER,
    revision_after        INTEGER,
    latency_ms            INTEGER     NOT NULL DEFAULT 0,
    client_ip             INET
);
CREATE INDEX idx_mcp_audit_time ON mcp_audit_logs(occurred_at DESC);
CREATE INDEX idx_mcp_audit_token_time ON mcp_audit_logs(token_id, occurred_at DESC) WHERE token_id IS NOT NULL;

-- periodic_append 并发首建唯一绑定（PostgreSQL 16 UNIQUE NULLS NOT DISTINCT，排除已软删除节点）
CREATE TABLE node_period_bindings (
    id          CHAR(26) PRIMARY KEY, -- ULID
    space_id    CHAR(26) NOT NULL,    -- 不设 spaces ON DELETE CASCADE，由 MoveNode 解绑/同步维护
    parent_id   CHAR(26),
    period_key  VARCHAR(64) NOT NULL,
    node_id     CHAR(26) NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    deleted_at  TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX uq_node_period_bindings_live
    ON node_period_bindings(space_id, parent_id, period_key) NULLS NOT DISTINCT
    WHERE deleted_at IS NULL;

-- periodic_append 零正文注释去重表
CREATE TABLE node_append_dedupe (
    node_id               CHAR(26)     NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    dedupe_key            VARCHAR(128) NOT NULL,
    revision_after        INTEGER      NOT NULL,
    inserted_heading_slug VARCHAR(128),
    created_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    PRIMARY KEY (node_id, dedupe_key)
);

-- 写前审阅提案（公开节点或开启写前审批空间）
CREATE TABLE agent_proposals (
    id                        CHAR(26) PRIMARY KEY, -- ULID
    space_id                  CHAR(26) NOT NULL,    -- 不设 spaces ON DELETE CASCADE
    node_id                   CHAR(26) NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    token_id                  CHAR(26) NOT NULL REFERENCES mcp_tokens(id) ON DELETE RESTRICT,
    tool_name                 VARCHAR(64) NOT NULL,
    base_revision             INTEGER  NOT NULL,
    proposed_operations       JSONB    NOT NULL DEFAULT '[]'::jsonb,
    proposed_content_snapshot TEXT,
    proposed_bundle_id        CHAR(26) REFERENCES html_artifact_bundles(id)
        ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED,
    summary                   VARCHAR(240) NOT NULL,
    status                    VARCHAR(16) NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'approved', 'rejected', 'superseded', 'expired', 'invalidated')),
    expires_at                TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '7 days'),
    created_at                TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    decided_at                TIMESTAMPTZ
);
CREATE INDEX idx_proposals_pending
    ON agent_proposals(space_id, node_id, created_at DESC) WHERE status = 'pending';

-- 高敏外发待审批单（防 TOCTOU，零明文密码存储）
CREATE TABLE pending_egress_approvals (
    id                      CHAR(26) PRIMARY KEY, -- ULID
    space_id                CHAR(26) NOT NULL,    -- 不设 spaces ON DELETE CASCADE
    node_id                 CHAR(26) NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    token_id                CHAR(26) NOT NULL REFERENCES mcp_tokens(id) ON DELETE RESTRICT,
    action_kind             VARCHAR(32) NOT NULL CHECK (action_kind IN ('create_share_link', 'trigger_publish_target')),
    snapshot_revision       INTEGER  NOT NULL,
    snapshot_content_sha256 CHAR(64) NOT NULL,
    sanitized_params        JSONB    NOT NULL DEFAULT '{}'::jsonb,
    share_password_hash     TEXT,    -- Argon2id 哈希，批准/拒绝/过期/作废后立即置 NULL
    status                  VARCHAR(16) NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'approved', 'rejected', 'expired', 'invalidated')),
    expires_at              TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '24 hours'),
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    decided_at              TIMESTAMPTZ
);
CREATE INDEX idx_egress_approvals_pending
    ON pending_egress_approvals(space_id, created_at DESC) WHERE status = 'pending';

-- Agent Inbox 活动流（agent_activities）
CREATE TABLE agent_activities (
    id                    CHAR(26) PRIMARY KEY, -- ULID
    space_id              CHAR(26) NOT NULL,    -- 不设 spaces ON DELETE CASCADE，由 MoveNode 同步更新
    node_id               CHAR(26) NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    token_id              CHAR(26) REFERENCES mcp_tokens(id) ON DELETE SET NULL,
    token_name_snapshot   VARCHAR(64)  NOT NULL DEFAULT '',
    token_prefix_snapshot CHAR(12)     NOT NULL DEFAULT '',
    tool_name             VARCHAR(64)  NOT NULL,
    action_type           VARCHAR(32)  NOT NULL CHECK (action_type IN (
        'created', 'patched', 'appended', 'artifact_published', 'proposal_submitted',
        'lifecycle_updated', 'egress_executed', 'egress_approval_required'
    )),
    proposal_id           CHAR(26) REFERENCES agent_proposals(id) ON DELETE SET NULL,
    approval_id           CHAR(26) REFERENCES pending_egress_approvals(id) ON DELETE SET NULL,
    revision_before       INTEGER,
    revision_after        INTEGER,
    summary               VARCHAR(240) NOT NULL DEFAULT '',
    changed_anchors       JSONB        NOT NULL DEFAULT '[]'::jsonb,
    diff_stats            JSONB        NOT NULL DEFAULT '{}'::jsonb,
    review_status         VARCHAR(16)  NOT NULL DEFAULT 'unread'
        CHECK (review_status IN ('unread', 'read', 'accepted', 'reverted', 'approved', 'rejected', 'expired')),
    created_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    reviewed_at           TIMESTAMPTZ
);
CREATE INDEX idx_agent_activities_inbox ON agent_activities(review_status, created_at DESC);
CREATE INDEX idx_agent_activities_node ON agent_activities(node_id, created_at DESC);

CREATE TABLE inline_comments (
    id                 CHAR(26) PRIMARY KEY, -- ULID
    space_id           CHAR(26) NOT NULL,    -- 不设 spaces ON DELETE CASCADE，由 MoveNode 同步更新
    node_id            CHAR(26) NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    thread_root_id     CHAR(26) NOT NULL,
    linked_activity_id CHAR(26) REFERENCES agent_activities(id) ON DELETE SET NULL,
    anchor_revision    INTEGER  NOT NULL,
    anchor_type        VARCHAR(24) NOT NULL CHECK (anchor_type IN ('heading_section', 'artifact_file')),
    anchor_payload     JSONB    NOT NULL,
    author_type        VARCHAR(16) NOT NULL CHECK (author_type IN ('owner', 'agent', 'system')),
    author_label       VARCHAR(80) NOT NULL,
    body_markdown      TEXT     NOT NULL,
    status             VARCHAR(16) NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'resolved')),
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    resolved_at        TIMESTAMPTZ
);
CREATE INDEX idx_inline_comments_node ON inline_comments(node_id, status, created_at ASC);

-- SSE 实时增量事件缓冲表（24h 或最近 10,000 条；含 tx_xid 消除并发提交序号空洞）
CREATE TABLE workspace_events (
    event_seq        BIGSERIAL PRIMARY KEY,
    event_id         CHAR(26)    NOT NULL UNIQUE,
    tx_xid           xid8        NOT NULL DEFAULT pg_current_xact_id(),
    event_type       VARCHAR(48) NOT NULL,
    space_id         CHAR(26),
    origin_client_id VARCHAR(64) NOT NULL DEFAULT '',
    actor_type       VARCHAR(16) NOT NULL,
    payload          JSONB       NOT NULL,
    occurred_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_workspace_events_time ON workspace_events(occurred_at);
CREATE INDEX idx_workspace_events_tx_xid ON workspace_events(tx_xid);

-- 后台异步工作器持久化消费水位表（保障 Search Indexer 等重启零漏消费）
CREATE TABLE worker_checkpoints (
    worker_name   VARCHAR(64) PRIMARY KEY,
    last_safe_seq BIGINT      NOT NULL DEFAULT 0,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ----------------------------------------------------------------------------
-- 9. 外部存储同步与可移植导入导出（Sync SPI & Portability）
-- ----------------------------------------------------------------------------
CREATE TABLE sync_targets (
    id                      CHAR(26) PRIMARY KEY, -- ULID
    name                    VARCHAR(80) NOT NULL,
    driver_type             VARCHAR(32) NOT NULL CHECK (driver_type IN ('s3_compatible', 'local_fs')),
    mode                    VARCHAR(24) NOT NULL CHECK (mode IN ('readable_mirror', 'full_snapshot')),
    direction               VARCHAR(24) NOT NULL DEFAULT 'one_way_export' CHECK (direction IN ('one_way_export')),
    scope_mode              VARCHAR(24) NOT NULL CHECK (scope_mode IN ('all_spaces', 'selected_spaces')),
    space_ids               CHAR(26)[]  NOT NULL DEFAULT '{}',
    on_space_trash          VARCHAR(24) NOT NULL DEFAULT 'delete_mirror'
        CHECK (on_space_trash IN ('delete_mirror', 'archive_mirror')),
    link_render_mode        VARCHAR(32) NOT NULL DEFAULT 'raw_wikilink'
        CHECK (link_render_mode IN ('raw_wikilink', 'relative_markdown_readonly')),
    enabled                 BOOLEAN     NOT NULL DEFAULT TRUE,
    status                  VARCHAR(24) NOT NULL DEFAULT 'idle'
        CHECK (status IN ('idle', 'running', 'degraded', 'auth_error', 'paused')),
    needs_full_reconcile    BOOLEAN     NOT NULL DEFAULT FALSE,
    last_outbox_id          BIGINT      NOT NULL DEFAULT 0,
    debounce_sec            INTEGER     NOT NULL DEFAULT 30 CHECK (debounce_sec BETWEEN 10 AND 300),
    reconcile_cron          VARCHAR(64) NOT NULL DEFAULT '0 3 * * *',
    retention_policy_json   JSONB       NOT NULL DEFAULT '{}'::jsonb,
    encryption_policy_json  JSONB       NOT NULL DEFAULT '{"mode":"none"}'::jsonb, -- 仅允许 none 或 age
    driver_config_encrypted BYTEA       NOT NULL, -- 信封加密（AAD: budde:v1:sync_targets:<id>:driver_config_encrypted）
    last_run_at             TIMESTAMPTZ,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_sync_snapshot_all_spaces CHECK (
        mode <> 'full_snapshot' OR (scope_mode = 'all_spaces' AND cardinality(space_ids) = 0)
    ),
    CONSTRAINT chk_sync_encryption_mode CHECK (
        (encryption_policy_json->>'mode') IN ('none', 'age')
    )
);

CREATE TABLE sync_leases (
    target_id        CHAR(26) PRIMARY KEY REFERENCES sync_targets(id) ON DELETE CASCADE,
    lease_owner      VARCHAR(64) NOT NULL,
    run_id           CHAR(26)    NOT NULL,
    lease_expires_at TIMESTAMPTZ NOT NULL,
    acquired_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE sync_runs (
    id                CHAR(26) PRIMARY KEY, -- ULID
    target_id         CHAR(26) NOT NULL REFERENCES sync_targets(id) ON DELETE CASCADE,
    trigger           VARCHAR(24) NOT NULL CHECK (trigger IN ('debounce_event', 'scheduled_reconcile', 'scheduled_snapshot', 'manual')),
    status            VARCHAR(20) NOT NULL CHECK (status IN ('queued', 'running', 'succeeded', 'partial_failed', 'failed', 'cancelled')),
    started_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at       TIMESTAMPTZ,
    duration_ms       INTEGER,
    added_count       INTEGER     NOT NULL DEFAULT 0,
    updated_count     INTEGER     NOT NULL DEFAULT 0,
    deleted_count     INTEGER     NOT NULL DEFAULT 0,
    skipped_count     INTEGER     NOT NULL DEFAULT 0,
    error_count       INTEGER     NOT NULL DEFAULT 0,
    bytes_transferred BIGINT      NOT NULL DEFAULT 0,
    gc_lock_active    BOOLEAN     NOT NULL DEFAULT FALSE, -- R4 媒体 GC 保护锁标记（快照执行期间）
    error_summary     VARCHAR(512) NOT NULL DEFAULT ''
);
CREATE INDEX idx_sync_runs_target_time ON sync_runs(target_id, started_at DESC);

CREATE TABLE sync_remote_states (
    target_id         CHAR(26)     NOT NULL REFERENCES sync_targets(id) ON DELETE CASCADE,
    entity_type       VARCHAR(24)  NOT NULL CHECK (entity_type IN ('node', 'asset', 'space_meta', 'snapshot_manifest')),
    entity_id         CHAR(26)     NOT NULL,
    space_id          CHAR(26),
    remote_key        VARCHAR(1024) NOT NULL,
    content_sha256    CHAR(64)     NOT NULL,
    remote_etag       VARCHAR(128) NOT NULL DEFAULT '',
    remote_version_id VARCHAR(128) NOT NULL DEFAULT '',
    node_revision     INTEGER,
    synced_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    PRIMARY KEY (target_id, entity_type, entity_id)
);
CREATE INDEX idx_sync_remote_key ON sync_remote_states(target_id, remote_key);

CREATE TABLE sync_outbox_events (
    id              BIGSERIAL PRIMARY KEY,
    space_id        CHAR(26)    NOT NULL,
    source_space_id CHAR(26),
    entity_type     VARCHAR(16) NOT NULL CHECK (entity_type IN ('node', 'asset', 'space')),
    entity_id       CHAR(26)    NOT NULL,
    event_type      VARCHAR(32) NOT NULL CHECK (event_type IN ('upsert', 'delete', 'reparent', 'space_slug_changed', 'space_trashed')),
    payload_json    JSONB       NOT NULL DEFAULT '{}'::jsonb,
    occurred_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_sync_outbox_space_id ON sync_outbox_events(id ASC, space_id);

CREATE TABLE sync_error_logs (
    id                CHAR(26) PRIMARY KEY, -- ULID
    run_id            CHAR(26) NOT NULL REFERENCES sync_runs(id) ON DELETE CASCADE,
    target_id         CHAR(26) NOT NULL REFERENCES sync_targets(id) ON DELETE CASCADE,
    entity_type       VARCHAR(24) NOT NULL,
    entity_id         CHAR(26),
    remote_key        VARCHAR(1024) NOT NULL DEFAULT '',
    error_code        VARCHAR(64) NOT NULL,
    http_status       INTEGER,
    message_sanitized VARCHAR(512) NOT NULL,
    retry_count       INTEGER NOT NULL DEFAULT 0,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_sync_errors_target_time ON sync_error_logs(target_id, created_at DESC);

CREATE TABLE import_plans (
    id                CHAR(26) PRIMARY KEY, -- ULID (plan_id)
    importer_type     VARCHAR(24) NOT NULL CHECK (importer_type IN ('portable_bundle', 'markdown_folder')),
    source_ref_type   VARCHAR(16) NOT NULL CHECK (source_ref_type IN ('uploaded_zip', 'local_dir')),
    staging_path      VARCHAR(512) NOT NULL,
    bundle_sha256     CHAR(64)    NOT NULL,
    target_space_id   CHAR(26),
    report_json       JSONB       NOT NULL,
    normalized_graph  JSONB       NOT NULL, -- 预检校验后的确定性导入图摘要
    status            VARCHAR(20) NOT NULL DEFAULT 'plan_ready'
        CHECK (status IN ('dry_run_scanning', 'dry_run_failed', 'plan_ready', 'consumed', 'expired')),
    expires_at        TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '24 hours'),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE import_batches (
    id                 CHAR(26) PRIMARY KEY, -- ULID
    plan_id            CHAR(26) NOT NULL REFERENCES import_plans(id) ON DELETE RESTRICT,
    idempotency_key    VARCHAR(128) NOT NULL UNIQUE,
    target_space_id    CHAR(26),
    conflict_policy    VARCHAR(24) NOT NULL CHECK (conflict_policy IN ('rename_suffix', 'skip', 'update_existing')),
    status             VARCHAR(24) NOT NULL CHECK (status IN (
        'committing', 'committed', 'commit_failed', 'rolling_back', 'rolled_back', 'rollback_failed'
    )),
    summary_json       JSONB       NOT NULL DEFAULT '{}'::jsonb,
    error_message      VARCHAR(512) NOT NULL DEFAULT '',
    started_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at        TIMESTAMPTZ
);

CREATE TABLE import_batch_items (
    id                BIGSERIAL PRIMARY KEY,
    import_batch_id   CHAR(26)    NOT NULL REFERENCES import_batches(id) ON DELETE CASCADE,
    seq_no            INTEGER     NOT NULL, -- 逆序撤回顺序依据
    entity_type       VARCHAR(24) NOT NULL CHECK (entity_type IN (
        'space', 'item_type', 'lifecycle_stage', 'node', 'lifecycle', 'asset_ref', 'source_mapping'
    )),
    entity_id         CHAR(26)    NOT NULL,
    action            VARCHAR(16) NOT NULL CHECK (action IN ('created', 'updated')),
    imported_revision INTEGER,
    previous_revision INTEGER,
    item_status       VARCHAR(16) NOT NULL DEFAULT 'pending'
        CHECK (item_status IN ('pending', 'applied', 'rolled_back')),
    UNIQUE (import_batch_id, seq_no)
);
CREATE INDEX idx_import_items_rollback
    ON import_batch_items(import_batch_id, seq_no DESC) WHERE item_status = 'applied';

CREATE TABLE import_source_mappings (
    space_id      CHAR(26)     NOT NULL,    -- 不设 spaces ON DELETE CASCADE，随 node_id 或 MoveNode 维护
    source_system VARCHAR(64)  NOT NULL,
    source_id     VARCHAR(255) NOT NULL,
    node_id       CHAR(26)     NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    last_batch_id CHAR(26)     REFERENCES import_batches(id) ON DELETE SET NULL,
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    PRIMARY KEY (space_id, source_system, source_id)
);

CREATE TABLE export_jobs (
    id                CHAR(26) PRIMARY KEY, -- ULID
    requested_by      VARCHAR(64) NOT NULL,
    scope_mode        VARCHAR(20) NOT NULL CHECK (scope_mode IN ('single_space', 'all_spaces')),
    space_id          CHAR(26),
    status            VARCHAR(16) NOT NULL CHECK (status IN ('queued', 'running', 'ready', 'failed', 'expired')),
    artifact_path     VARCHAR(512),
    zip_sha256        CHAR(64),
    total_bytes       BIGINT      NOT NULL DEFAULT 0,
    gc_lock_active    BOOLEAN     NOT NULL DEFAULT FALSE, -- R4 媒体 GC 保护锁标记（对齐 PRD-02 §5.4）
    expires_at        TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '1 hour'),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at       TIMESTAMPTZ
);
```

---

## 3. 核心事务与并发控制算法

### 3.1 `MoveNode`：双空间升序顾问锁、防预拷贝竞态与全实体原子迁移

同空间或跨空间移动节点必须同时根治五类并发与安全缺陷：**并发双向成环**（`X→Y` 与 `Y→X`）、**跨空间双向移动死锁**（`S1→S2` 与 `S2→S1`）、**出站安全边界静默降级**、**事务外预拷贝新上传图片竞态断图**，以及**关联表 `space_id` 漂移造成的跨空间越权检索或级联删库**。

```mermaid
sequenceDiagram
    participant C as "Client / MCP"
    participant S as "WorkspaceUseCase.MoveNode"
    participant DB as "PostgreSQL 16 Tx"
    participant Obj as "Blob Store"

    C->>S: "MoveNode(nodeID, targetSpaceID, targetParentID, confirms, lifecycleMigration)"
    loop "最多 3 次：锁外预拷贝差集 + 锁内复核闭环（消除 TOCTOU 断图）"
        Note over S: "若跨空间：扫描子树当前与历史修订关联的 media_blobs，在锁外幂等预复制缺失物理对象至目标空间新 storage_key"
        S->>Obj: "PreCopyMissingBlobsToTargetSpace(deltaBlobs)"
        S->>DB: "BEGIN"
        S->>DB: "SELECT pg_advisory_xact_lock(0x42554401, min(k1,k2)) & max(k1,k2)"
        S->>DB: "SELECT ... FROM spaces WHERE id IN (src, dst) ORDER BY id FOR UPDATE"
        S->>DB: "WITH RECURSIVE 检查 targetParent 祖先链(防环)与 depth + subtreeMaxDepth <= 32"
        alt "检测到环路或超深"
            S->>DB: "ROLLBACK"
            S-->>C: "409 ERR_NODE_CYCLE_DETECTED / 422 ERR_NODE_MAX_DEPTH_EXCEEDED"
        else "跨空间：锁内复核实时引用 media_blobs 集合"
            alt "发现预拷贝后并发新写入的缺失 sha256"
                S->>DB: "ROLLBACK (记录 deltaBlobs，进入下一轮锁外补拷贝重试)"
            else "资产齐备：对比 6 项 egress_policy + 活跃分享 + NodeLifecycle"
                alt "缺少对应确认标记"
                    S->>DB: "ROLLBACK"
                    S-->>C: "409 ERR_CROSS_SPACE_EGRESS_DOWNGRADE / ACTIVE_SHARES_EXIST / LIFECYCLE_MIGRATION_REQUIRED"
                else "全部校验通过（所有复合外键均 DEFERRABLE INITIALLY DEFERRED）"
                    S->>DB: "1. 更新活跃子树 nodes.space_id + 根 parent_id/sort_order/slug + 重算原/新父 has_children"
                    S->>DB: "2. 幂等登记/复活目标空间 media_blobs，并重绑定 html_artifact_bundles / artifact_file_entries / node_asset_refs"
                    S->>DB: "3. 原子执行 node_lifecycles 迁移 (detach / demote_to_pool / map_to_target)"
                    S->>DB: "4. 同步更新 node_search_index / node_links / agent_activities / inline_comments / node_period_bindings / import_source_mappings 的 space_id"
                    S->>DB: "5. 原子作废子树在途 pending agent_proposals 与 pending_egress_approvals (status='invalidated', 清密码哈希) 并同步历史行 space_id"
                    S->>DB: "6. 无条件原子吊销全子树 public_shares (revoke_reason='node_moved_space') 并更新 external_publications.space_id 且中止越界 pending 任务"
                    S->>DB: "7. 写入 sync_outbox_events (源空间 delete + 目标空间 upsert) 与 workspace_events"
                    S->>DB: "COMMIT (统一核验全部延迟复合外键)"
                    S-->>C: "200 OK (新位置、吊销分享数、迁移统计)"
                end
            end
        end
    end
```

**跨空间全实体同步清单（锁内单事务全覆盖，零遗漏）**：
1. **`nodes`**：仅更新活跃子树 `S_active`（`deleted_at IS NULL`）的 `space_id = $dst`、迁移根的 `parent_id`/`sort_order`/`slug`，并重算原父与新父 `has_children`；由于相关复合外键均为 `DEFERRABLE INITIALLY DEFERRED`，步骤 1 不会提前触发 `23503`。
2. **`media_blobs` / `html_artifact_bundles` / `artifact_file_entries` / `node_asset_refs`**：在目标空间对每个 `sha256` 执行幂等登记（命中目标空间 `gc_state = 'unreferenced'` 时原地复活为 `'active'` 并刷新宽限期；忽略 `gc_state = 'deleting'` 并写入本次预拷贝的新 `blob_id`），随后批量重绑定全部关联行的 `space_id = $dst` 与 `blob_id = $target_blob_id`（覆盖当前版本与历史修订引用）。
3. **`node_revisions`**：因已移除冗余 `space_id`，无需任何修改，保持 100% 只追加不可变，且源空间物理清除绝不级联影响已迁出节点历史。
4. **`node_lifecycles`**：按 `lifecycle_migration`（`detach` / `demote_to_pool` / `map_to_target`）单语句完成迁移或卸载，并记录 `cross_space_migrated` 审计事件。
5. **7 张关联表 `space_id` 原子同步与在途审阅作废**：
   - `UPDATE node_search_index SET space_id = $dst, updated_at = $now WHERE node_id = ANY($subtree_ids)`（彻底封堵源空间 `McpToken` 越权搜出迁出文档）；
   - `UPDATE node_links SET source_space_id = $dst WHERE source_node_id = ANY($subtree_ids)`；
   - `UPDATE agent_activities SET space_id = $dst WHERE node_id = ANY($subtree_ids)`；
   - `UPDATE inline_comments SET space_id = $dst WHERE node_id = ANY($subtree_ids)`；
   - `node_period_bindings`：对迁出节点先删除可能与目标空间 `(space_id, parent_id, period_key)` 冲突的旧绑定，再同步剩余绑定 `space_id = $dst`（根节点同步更新 `parent_id = $target_parent_id`）；
   - `import_source_mappings`：删除目标空间已存在同 `(source_system, source_id)` 的旧冲突行后，同步更新 `space_id = $dst`；
   - **`agent_proposals` 与 `pending_egress_approvals`**：将待迁移子树所有 `status = 'pending'` 记录原子置为 `status = 'invalidated'`、`decided_at = $now`（审批单同步清空 `share_password_hash = NULL`），并同步所有关联行的 `space_id = $dst`；若存在仅被已作废/终态提案引用的独占 `proposed_bundle_id`，先置空/删除该提案独占产物包（防 `COMMIT` 触发 `fk_bundle_same_space_node` `SQLSTATE 23503`）；
   - **`node_lifecycles` `map_to_target`**：同步映射 `stage_id` 与（当 `status = 'archived' AND previous_status IN ('active','paused','done')` 时的）`previous_stage_id`；
   - **`node_period_bindings`**：软删除或跨空间移动均须先对迁出节点执行 `UPDATE node_period_bindings SET deleted_at = $now`（或解绑删除），防悬挂绑定命中异空间节点；
   - `public_shares`：无条件将 `status IN ('active', 'suspended_by_policy')` 置为 `revoked`（`revoke_reason = 'node_moved_space'`），并同步关联行 `space_id = $dst`；
   - `external_publications`：更新 `space_id = $dst`，若 `target_id` 不在目标空间 `allowed_publish_targets` 中，置 `policy_detached = true`、中止在途 `pending` 任务并将对应 `publish_delivery_logs.is_aborted = true`。

**关键 SQL 实现（防环与最大深度校验 + 活跃子树收集）**：

```sql
-- Step 1: 命名空间顾问锁（LOCK_NS_SPACE_TREE = 1112884225 = 0x42554401）
-- 跨空间时统一在 Go 层计算 k1 = int32(fnv32a(srcSpaceID)), k2 = int32(fnv32a(dstSpaceID)) 后按整型升序加锁（禁止混用 PostgreSQL hashtext()）
SELECT pg_advisory_xact_lock(1112884225, $1);
-- 若跨空间且 k1 <> k2：
SELECT pg_advisory_xact_lock(1112884225, $2);

-- Step 2: 向上追溯目标父节点祖先链（同时完成防环检测与目标深度计算）
WITH RECURSIVE ancestors AS (
    SELECT id, parent_id, space_id, 1 AS depth
    FROM nodes
    WHERE id = $target_parent_id AND space_id = $target_space_id AND deleted_at IS NULL
    UNION ALL
    SELECT n.id, n.parent_id, n.space_id, a.depth + 1
    FROM nodes n
    JOIN ancestors a ON n.id = a.parent_id AND n.space_id = a.space_id
    WHERE n.deleted_at IS NULL AND a.depth <= 33
)
SELECT
    COALESCE(MAX(depth), 0) AS target_parent_depth,
    BOOL_OR(id = $moving_node_id) AS cycle_detected
FROM ancestors;

-- Step 3: 向下收集待移动节点的全部活跃后代及其相对深度（严格排除 deleted_at IS NOT NULL）
WITH RECURSIVE subtree AS (
    SELECT id, parent_id, 1 AS rel_depth
    FROM nodes
    WHERE id = $moving_node_id AND space_id = $src_space_id AND deleted_at IS NULL
    UNION ALL
    SELECT n.id, n.parent_id, s.rel_depth + 1
    FROM nodes n
    JOIN subtree s ON n.parent_id = s.id AND n.space_id = $src_space_id
    WHERE n.deleted_at IS NULL AND s.rel_depth <= 33
)
SELECT id, rel_depth FROM subtree;
-- 校验: cycle_detected == false (否则 409 ERR_NODE_CYCLE_DETECTED)
--       且 target_parent_depth + MAX(rel_depth) <= 32 (否则 422 ERR_NODE_MAX_DEPTH_EXCEEDED)
```

**跨空间 6 项 `egress_policy` 降级判定公式（`internal/domain/space/downgrade.go`）**：

```go
func DetectDowngrade(src, dst SpaceEgressPolicy) []WeakenedConstraint {
    var diff []WeakenedConstraint
    if !src.AllowPublicShare && dst.AllowPublicShare {
        diff = append(diff, WeakenedConstraint{Field: "allow_public_share", From: false, To: true})
    }
    if added := setDiff(dst.AllowedPublishTargets, src.AllowedPublishTargets); len(added) > 0 {
        diff = append(diff, WeakenedConstraint{Field: "allowed_publish_targets", Added: added})
    }
    if src.RequireSharePassword && !dst.RequireSharePassword {
        diff = append(diff, WeakenedConstraint{Field: "require_share_password", From: true, To: false})
    }
    if src.MaxShareTTLHours != nil && (dst.MaxShareTTLHours == nil || *dst.MaxShareTTLHours > *src.MaxShareTTLHours) {
        diff = append(diff, WeakenedConstraint{Field: "max_share_ttl_hours", From: src.MaxShareTTLHours, To: dst.MaxShareTTLHours})
    }
    if !src.AllowRawMarkdownDownload && dst.AllowRawMarkdownDownload {
        diff = append(diff, WeakenedConstraint{Field: "allow_raw_markdown_download", From: false, To: true})
    }
    if src.RequireHumanApprovalForMCPEgress && !dst.RequireHumanApprovalForMCPEgress {
        diff = append(diff, WeakenedConstraint{Field: "require_human_approval_for_mcp_egress", From: true, To: false})
    }
    return diff
}
```

### 3.2 子树软删除、子节点提升、恢复与自底向上永久清除（`PurgeNode` / `PurgeSpace`）

1. **级联软删除（`cascade_trash`）**：持有空间顾问锁后，仅递归收集 `deleted_at IS NULL` 的活跃子树，将批次根 `parent_id` 置空（原位置保存于 `original_parent_id`），保持批次内后代相对 `parent_id`，全量写入相同的 `deleted_at` 与 `deleted_root_id = $root_id`；**同事务同步更新 `node_search_index.deleted_at` 与指向被删节点的入站 `node_links.target_state = 'trashed'`**，原子吊销子树全部分享（`node_deleted`）、中止在途发布并重算原父节点 `has_children`：

```sql
WITH RECURSIVE active_subtree AS (
    SELECT id FROM nodes
    WHERE id = $root_id AND space_id = $space_id AND deleted_at IS NULL
    UNION ALL
    SELECT n.id FROM nodes n
    JOIN active_subtree s ON n.parent_id = s.id AND n.space_id = $space_id
    WHERE n.deleted_at IS NULL
),
updated_nodes AS (
    UPDATE nodes
    SET original_parent_id = CASE WHEN id = $root_id THEN parent_id ELSE original_parent_id END,
        parent_id          = CASE WHEN id = $root_id THEN NULL      ELSE parent_id          END,
        deleted_at         = $now,
        deleted_root_id    = $root_id,
        updated_at         = $now
    WHERE id IN (SELECT id FROM active_subtree)
    RETURNING id
),
hidden_search AS (
    UPDATE node_search_index
    SET deleted_at = $now, updated_at = $now
    WHERE node_id IN (SELECT id FROM updated_nodes)
),
marked_inbound_links AS (
    UPDATE node_links
    SET target_state = 'trashed'
    WHERE target_node_id IN (SELECT id FROM updated_nodes)
      AND target_state = 'active'
),
revoked_shares AS (
    UPDATE public_shares
    SET status = 'revoked', revoked_at = $now, revoke_reason = 'node_deleted'
    WHERE node_id IN (SELECT id FROM updated_nodes)
      AND status IN ('active', 'suspended_by_policy')
    RETURNING id
),
aborted_pubs AS (
    UPDATE external_publications
    SET delivery_state = 'failed', last_error_code = 'NODE_DELETED',
        lease_owner = NULL, lease_expires_at = NULL, updated_at = $now
    WHERE node_id IN (SELECT id FROM updated_nodes) AND delivery_state = 'pending'
    RETURNING id
)
SELECT (SELECT COUNT(*) FROM updated_nodes) AS deleted_count,
       (SELECT COUNT(*) FROM revoked_shares) AS revoked_share_count;
```

2. **仅删当前并提升子节点（`reparent_children`）**：在同一空间顾问锁内将直接活跃子节点按原 `(sort_order ASC, id ASC)` 顺序重分配新 `sort_order`（间隙不足或新键长度 `> 48` 字节时触发目标父层局部再平衡并广播 `tree.rebalanced`）、逐项对目标层碰撞 `slug` 追加短后缀消重、改写 `parent_id = old_parent_id`，仅将目标节点本身置入回收站，并同步更新目标节点的 `node_search_index.deleted_at = $now`、入站 `node_links.target_state = 'trashed'` 与自身分享吊销。
3. **回收站恢复（`RestoreNode`）与完备孤儿回退**：持有空间顾问锁，先计算该 `deleted_root_id` 批次内部相对最大深度 `batch_depth`，再核验 `original_parent_id` 对应父节点 `P` 是否同时满足：`P EXISTS AND P.deleted_at IS NULL AND P.space_id = $space_id AND P.depth + batch_depth <= 32`。任一条件不满足则令 `target_parent_id = NULL`（`restored_to_root_fallback = true`）；最后统一清空 `nodes.deleted_at` 与 `deleted_root_id`，同事务清空 `node_search_index.deleted_at = NULL`、将指向恢复集合的入站 `node_links.target_state` 从 `'trashed'` 置回 `'active'`，对批次根执行同层 `slug` 消重与末尾 `sort_order` 分配并精确回写父节点 `has_children`。**恢复事务绝不修改 `public_shares`，已吊销分享永不自动复活**。
4. **自底向上单事务永久清除（`PurgeNode` 与 `PurgeSpace`，零 `23503` 外键序冲突）**：
   为彻底杜绝 PostgreSQL 隐式 `ON DELETE CASCADE` 触发顺序与引用保护约束冲突，永久清除绝不依赖对父表执行裸 `DELETE` 触发级联，而是严格按自底向上引用拓扑在同一事务内显式有序执行：

   - **`PurgeNode(spaceID, deletedRootID)` 单事务删除序**（持有 `LOCK_NS_SPACE_TREE` 空间锁）：
     1. 锁定并收集回收站批次集合 `S_purge`（`WHERE space_id = $space_id AND deleted_root_id = $root_id AND deleted_at IS NOT NULL`）；
     2. 联动双链：`UPDATE node_links SET target_state = 'purged' WHERE target_node_id = ANY(S_purge)`；`DELETE FROM node_links WHERE source_node_id = ANY(S_purge)`；
     3. 清理生命周期：`DELETE FROM node_lifecycles WHERE node_id = ANY(S_purge)`（`lifecycle_events.node_id` 经 `ON DELETE SET NULL` 保留脱敏历史）；
     4. 解除循环外键：`UPDATE nodes SET active_artifact_bundle_id = NULL WHERE id = ANY(S_purge)`；
     5. 清理协作与辅助表：`DELETE FROM agent_proposals / pending_egress_approvals / inline_comments / agent_activities / node_period_bindings / node_append_dedupe / import_source_mappings WHERE node_id = ANY(S_purge)`；
     6. 清理修订与资产引用：`DELETE FROM node_revisions WHERE node_id = ANY(S_purge)` → `DELETE FROM artifact_file_entries WHERE bundle_id IN (SELECT id FROM html_artifact_bundles WHERE node_id = ANY(S_purge))` → `DELETE FROM node_asset_refs WHERE node_id = ANY(S_purge)`；
     7. 清理产物包、分享、发布、检索与节点主体：`DELETE FROM html_artifact_bundles / public_shares / retired_share_slugs / external_publications / node_search_index WHERE node_id = ANY(S_purge)` → `DELETE FROM nodes WHERE id = ANY(S_purge)`；
     8. 脱钩的 `media_blobs` 交由两阶段延迟 GC（保护 `R1–R4`）回收，绝不在清除事务内同步删物理对象。

   - **`PurgeSpace(spaceID)` 30 天到期单事务删除序**（`housekeeping_worker` 在 `spaces FOR UPDATE` 核验 `status = 'trashed' AND purge_after_at <= NOW()` 后执行）：
     1. 联动跨空间入站双链：`UPDATE node_links SET target_state = 'purged' WHERE target_node_id IN (SELECT id FROM nodes WHERE space_id = $space_id)`；删除本空间全部出站 `node_links`；
     2. 自底向上清理生命周期：`DELETE FROM node_lifecycles WHERE space_id = $space_id` → `DELETE FROM lifecycle_events / lifecycle_batches WHERE space_id = $space_id` → `DELETE FROM lifecycle_stages WHERE space_id = $space_id` → `DELETE FROM item_types WHERE space_id = $space_id`；
     3. 解除产物循环外键：`UPDATE nodes SET active_artifact_bundle_id = NULL WHERE space_id = $space_id`；
     4. 清理全部协作与辅助表：`agent_proposals` → `pending_egress_approvals` → `inline_comments` → `agent_activities` → `node_period_bindings` → `node_append_dedupe` → `import_source_mappings`；
     5. 清理修订与资产引用：`DELETE FROM node_revisions WHERE node_id IN (SELECT id FROM nodes WHERE space_id = $space_id)` → `DELETE FROM artifact_file_entries WHERE space_id = $space_id` → `DELETE FROM node_asset_refs WHERE space_id = $space_id` → `DELETE FROM html_artifact_bundles WHERE space_id = $space_id`；
     6. 清理分享、发布、检索与节点：`public_shares` / `retired_share_slugs` → `external_publications` → `node_search_index` → `nodes`；
     7. 将本空间全部 `media_blobs.storage_key` 批量写入 `pending_blob_deletions`（避开 `R4` 快照锁，防崩溃泄漏），`UPDATE sync_targets SET space_ids = array_remove(space_ids, $space_id)`，`DELETE FROM media_blobs WHERE space_id = $space_id` → `DELETE FROM spaces WHERE id = $space_id`；
     8. 写入 `sync_outbox_events`（镜像目录清理）与 `security_audit_logs`。

### 3.3 `expected_revision` 原子 OCC 更新与确定性 `patch_node` 执行器

#### 3.3.1 原子乐观锁与分级写入守卫

每次内容写入先在事务外完成 Markdown AST 解析、出链提取、字数统计与 `SHA-256` 哈希计算，再进入精简数据库写事务：

```sql
-- 1. 行锁读取当前节点状态、活跃分享计数与空间写入策略
SELECT n.id, n.space_id, n.current_revision, n.content_hash, n.deleted_at,
       s.status AS space_status,
       (s.egress_policy->>'require_approval_for_mcp_writes')::boolean AS require_mcp_approval,
       EXISTS (
           SELECT 1 FROM public_shares ps
           WHERE ps.node_id = n.id AND ps.status = 'active'
             AND (ps.expires_at IS NULL OR ps.expires_at > NOW())
       ) AS has_active_public_share
FROM nodes n
JOIN spaces s ON s.id = n.space_id
WHERE n.id = $node_id
FOR UPDATE OF n;

-- 2. 校验 current_revision == $expected_revision（不匹配立即 ROLLBACK 并返回 409 ERR_REVISION_CONFLICT）
-- 3. 若调用方为 MCP 且 (has_active_public_share OR require_mcp_approval OR submit_as_proposal)：
--      -> INSERT INTO agent_proposals(...) + INSERT INTO agent_activities(action_type='proposal_submitted')
--      -> 不更新 nodes.current_revision，公开分享与可读镜像零可见
-- 4. 否则（直写模式）执行带版本号守卫的原子更新并追加不可变修订：
UPDATE nodes
SET title            = $new_title,
    content_md       = $new_content_md,
    frontmatter_json = $new_frontmatter,
    content_hash     = $new_hash,
    word_count       = $word_count,
    current_revision = current_revision + 1,
    updated_at       = $now
WHERE id = $node_id AND current_revision = $expected_revision
RETURNING current_revision;

INSERT INTO node_revisions (
    id, node_id, revision_number, previous_revision,
    title_snapshot, content_md_snapshot, frontmatter_snapshot,
    content_hash, is_checkpoint, change_source, author_type, author_id, summary, created_at
) VALUES (
    $rev_id, $node_id, $new_rev, $expected_revision,
    $new_title, $new_content_md, $new_frontmatter,
    $new_hash, $is_checkpoint, $change_source, $author_type, $author_id, $summary, $now
);
```

> **幂等短路径**：若 `new_title == old_title && new_hash == old_hash`，直接返回 `200 OK` 与原 `current_revision`，不产生空修订。
> **静默复盘节流联动（对齐 `PRD-03 §3.3`，严格守卫 `chk_lc_review_consistency`）**：当 `new_hash != old_hash` 且空间处于 `active` 时，在同一事务末尾关联 `item_types` 精确按 `review_mode` 与可空 `default_review_days` 更新复盘时间戳（**绝不递增 `lifecycle_version`**，绝不对 `review_mode = 'disabled'` 写入非空截止时间）：

```sql
UPDATE node_lifecycles nl
SET last_reviewed_at = $now,
    next_review_due_at = CASE
        WHEN nl.review_mode = 'disabled' THEN NULL
        WHEN nl.review_mode = 'custom'   THEN $now + make_interval(days => nl.review_days_override)
        WHEN nl.review_mode = 'inherit' AND it.default_review_days IS NOT NULL
                                         THEN $now + make_interval(days => it.default_review_days)
        ELSE NULL
    END,
    updated_at = $now
FROM item_types it
WHERE nl.node_id = $node_id
  AND nl.space_id = $space_id
  AND nl.status = 'active'
  AND it.id = nl.item_type_id
  AND it.space_id = nl.space_id
  AND (
      (nl.next_review_due_at IS NOT NULL AND nl.next_review_due_at <= $now)
      OR nl.last_reviewed_at <= $now - INTERVAL '5 minutes'
  );
```

#### 3.3.2 确定性标题路径 `patch_node` 执行器算法

`internal/domain/node/patcher.go` 基于标准 CommonMark/GFM 解析器（如 `yuin/goldmark` 启用位置偏移追踪）实现零漂移、零误匹配的补丁执行器：

1. **AST 扫描与围栏豁免**：将 `expected_revision` 对应的原始 `LF` 文本按行切片（1-based 索引 `lines[1..N]`），遍历 AST 仅采集顶级与合法容器标题节点（ATX `#..######` 与 Setext 标题），自动跳过所有围栏代码块（```` ``` ```` / `~~~`）、缩进代码块、行内代码与 YAML Frontmatter 区域。
2. **层级栈构建与章节区间闭合**：维护标题层级栈，为每个标题计算：
   - 完整 `heading_path`（如 `["阶段二：基准测试", "结论"]`）；
   - 规范化 `slug`（小写化、保留中文字符与连字符、同文档重名按出现序自动追加 `-2`、`-3`）；
   - `start_line`（标题所在行号）与 `end_line`（下一个 `level <= current.level` 标题的前一行，或文档末行 `N`）。
3. **一次性快照坐标解析与消歧**：
   - 将 `operations[0..m-1]` 全部基于原始快照一次性解析为确定性操作区间 `[start, end]`；
   - 若某 `heading` 模式操作匹配候选数 `== 0` → 返回 `404 ERR_TARGET_NOT_FOUND`；
   - 若匹配候选数 `> 1` 且未指定合法 `occurrence`（1-based）→ 中止全部操作并返回 `422 ERR_AMBIGUOUS_TARGET` 及完整 `candidates[]`（含 `occurrence`、`heading_path`、`slug`、`start_line`、`end_line`、`preview_line`）；
   - 若 `lines` 模式携带 `expected_snippet_sha256` 且与 `SHA-256(lines[start..end])` 不匹配 → 返回 `409 ERR_REVISION_CONFLICT`。
4. **互斥区间检测与自底向上原子应用**：
   - 将全部解析后的操作按 `(start_line ASC, end_line ASC)` 排序；校验任意相邻两项不存在区间重叠（`op[i].end_line >= op[i+1].start_line` 或同一插入锚点冲突），发现重叠立即拒绝并返回 `422 ERR_VALIDATION_FAILED`；
   - 确认互不重叠后，按行号**降序（自底向上）**依次在切片副本上执行替换、插入或删除，从数学上保证高位行号绝不因低位增删行而漂移。

### 3.4 `DeleteLifecycleStage` / `DeleteLifecycleType` 原子迁移事务

为杜绝孤立状态（覆盖 `pool`/`active`/`paused`/`done`/`archived` 的 `previous_stage_id` 及回收站软删除行）、防止持锁期逐行写审计造成锁放大，并**避免触发部分唯一索引 `uq_lifecycle_stages_initial_per_type` 的 `23505` 冲突**，采用「先删旧阶段再升格新初始阶段 + 单条集合迁移 + 单条空间级审计」事务序：

```sql
-- DeleteLifecycleStage 原子迁移事务
BEGIN;

-- 1. 锁定空间行核验活跃态、lifecycle 开关与 config_version 乐观锁
SELECT status, (enabled_modules->>'lifecycle')::boolean AS lc_enabled, lifecycle_config_version
FROM spaces WHERE id = $space_id FOR UPDATE;
-- 校验: status = 'active', lc_enabled = true, lifecycle_config_version = $expected_config_version

-- 2. 锁定所属 ItemType 行并核验剩余阶段数 > 1（否则返回 422 ERR_LAST_STAGE_CANNOT_DELETE）
SELECT id FROM item_types WHERE id = $item_type_id AND space_id = $space_id FOR UPDATE;
SELECT id, is_initial FROM lifecycle_stages
WHERE item_type_id = $item_type_id AND space_id = $space_id
ORDER BY sort_order ASC, id ASC FOR UPDATE;

-- 3. 若未传 target_stage_id，复核实时总引用数（涵盖活跃、归档 previous_stage_id 与回收站）
SELECT COUNT(*) FROM node_lifecycles
WHERE space_id = $space_id AND (stage_id = $old_stage_id OR previous_stage_id = $old_stage_id);
-- 若引用数 > 0 且 target_stage_id IS NULL -> ROLLBACK 返回 409 ERR_MIGRATION_REQUIRED + 互斥分桶计数

-- 4. 单条集合迁移（同步覆盖 stage_id、previous_stage_id 及回收站行，并递增 lifecycle_version 防批量撤回竞态）
WITH migrated AS (
    UPDATE node_lifecycles
    SET stage_id          = CASE WHEN stage_id = $old_stage_id THEN $target_stage_id ELSE stage_id END,
        previous_stage_id = CASE WHEN previous_stage_id = $old_stage_id THEN $target_stage_id ELSE previous_stage_id END,
        lifecycle_version = lifecycle_version + 1,
        updated_at        = NOW()
    WHERE space_id = $space_id
      AND (stage_id = $old_stage_id OR previous_stage_id = $old_stage_id)
    RETURNING node_id
)
SELECT COUNT(*) AS migrated_count FROM migrated;

-- 5. 先物理删除旧阶段（释放 uq_lifecycle_stages_initial_per_type 唯一槽位，绝不触发 23505）
DELETE FROM lifecycle_stages WHERE id = $old_stage_id AND space_id = $space_id;

-- 6. 若被删阶段原为 is_initial = TRUE，立即将目标阶段（或最小 sort_order 剩余阶段）升格为 is_initial = TRUE
UPDATE lifecycle_stages
SET is_initial = TRUE, updated_at = NOW()
WHERE id = $promoted_stage_id AND space_id = $space_id AND $old_was_initial = TRUE;

-- 7. 递增 Space.lifecycle_config_version 并写入 1 条空间级聚合审计事件（node_id = NULL）
UPDATE spaces SET lifecycle_config_version = lifecycle_config_version + 1, updated_at = NOW()
WHERE id = $space_id;

INSERT INTO lifecycle_events (id, space_id, node_id, event_type, actor_type, actor_id, from_state, to_state)
VALUES ($evt_id, $space_id, NULL, 'config_migrated', 'owner', $owner_id, $old_meta, $migration_summary);

COMMIT;
```

`DeleteLifecycleType` 遵循相同事务框架（删除 `is_default = TRUE` 的 `ItemType` 时同样执行「先删除旧类型再升格剩余默认类型」，规避 `uq_item_types_default_per_space` 冲突），依据调用方显式策略分支执行单条集合 SQL：
- `migrate_to_type`：按 `stage_mapping`（JSONB 映射表或 `fallback_stage_id`）同步重映射 `item_type_id`、`stage_id`、`previous_stage_id`，递增 `lifecycle_version`，并在同语句内对 `status = 'active' AND review_mode = 'inherit'` 行依据目标类型可空 `default_review_days` 精确重算 `next_review_due_at`；
- `demote_to_pool`：单条集合 `UPDATE` 重置为 `status = 'pool'`、清空类型/阶段/归档/置顶/复盘截止时间戳并递增 `lifecycle_version`；
- `detach_lifecycle`：单条集合 `DELETE FROM node_lifecycles WHERE space_id = $space_id AND item_type_id = $old_type_id`。

### 3.5 `Space.egress_policy` 行锁级联与防写偏斜（Write Skew Prevention）

> **补充 §3.6 纯 Go CJK + Latin 全文检索规范（`internal/domain/search/tokenizer.go`）**：为满足 `CGO_ENABLED=0` 与 Go 空闲 RSS `<= 80 MiB`，M1 不嵌入重型词典，采用**纯 Go CJK 一元+二元组（Unigram+Bigram）+ 英文/驼峰/下划线拆分**同源分词（0 MiB 词典）写入 `to_tsvector('simple', ...)`，查询侧使用 `to_tsquery('simple', ...)` / `phraseto_tsquery('simple', ...)` 并叠加 `title_trgm` `pg_trgm` GIN 索引；权重分层 `A`（标题/slug/ULID）、`B`（各级标题/标签）、`C`（Markdown 正文）、`D`（HTML 可见文本）。

PostgreSQL 默认隔离级别为 `READ COMMITTED`。若并发执行「创建分享 `POST /nodes/{id}/shares`」与「关闭公开分享 `PATCH /spaces/{id}/egress-policy`」，无锁查询会引发典型写偏斜并遗留幽灵 `active` 链接。

**统一串行化锁协议**：
1. 凡改变 `spaces.egress_policy` 的事务，以及凡将 `public_shares.status` 置为 `active` 的全部写路径（创建、单条恢复、批量恢复、MCP 创建、审批执行），**必须**在事务首步执行：
   ```sql
   SELECT id, status, policy_version, egress_policy
   FROM spaces
   WHERE id = $space_id
   FOR UPDATE;
   ```
2. `PATCH /spaces/{id}/egress-policy` 校验 `policy_version == expected_policy_version`（否则 `409 ERR_POLICY_VERSION_CONFLICT`）；当 `allow_public_share: true -> false` 且锁内查得 `active` 分享数 `> 0` 且未提供 `cascade_action` 时，回滚并返回 `409 ERR_ACTIVE_SHARES_EXIST`；携带 `suspend` 或 `revoke_all` 时，在同一 `FOR UPDATE` 事务内原子更新 `egress_policy`、`policy_version + 1`、批量更新 `public_shares.status` 并写入 `security_audit_logs`。
3. 移除 `allowed_publish_targets` 项时，锁内查 `external_publications` 中满足 `delivery_state = 'pending' OR remote_state IN ('draft', 'published')` 的记录；确认后在同事务内置 `policy_detached = true`、`allow_one_time_unpublish = $opt`、中止 `pending` 任务并标记对应 `publish_delivery_logs.is_aborted = true`（即刻令已签发资产下载链接返回 `410`）。

---

## 4. 传输层架构：REST API、SSE 实时枢纽、MCP 服务端、隔离分享网关与运维端点

### 4.1 工作区 HTTP REST API、双因子 CSRF、可信代理与标准错误信封

#### 中间件执行链（按顺序，挂载于 `transport/httpapp`）

1. `RequestIDMiddleware`：注入 ULID `X-Request-Id` 与脱敏 `log/slog` 上下文。
2. `TrustedProxyMiddleware`（对齐 `DESIGN-01 §3.4`，根治反向代理下限流误锁与伪造头绕过）：
   - 读取管理员环境变量 `BUDDE_TRUSTED_PROXY_CIDRS`（逗号分隔 CIDR 白名单，默认空 = 不信任任何代理头）；
   - 仅当直接 TCP 对端 IP 命中白名单时，才从右向左解析 `X-Forwarded-For` 中首个非可信代理 IP 作为权威 `client_ip` 并采信 `X-Forwarded-Proto`；未命中时强制以 `RemoteAddr` 为权威 `client_ip` 并忽略外部伪造代理头。该中间件同步复用于 `httpmcp` 与 `httpshare` 监听器。
3. `RecoveryAndMetricsMiddleware`：捕获 Panic、统计低基数路由延迟直方图（输出至 `httpops` `/metrics`）。
4. `BodyLimitMiddleware`：默认请求体上限 `4 MiB`；媒体上传与多文件 HTML 产物路由独立配置上限（单文件图片 `20 MiB` / 附件 `100 MiB` / HTML ZIP `50 MiB` / 导入 ZIP 流式分片 `<= 16 MiB`）。
5. `AuthAndCSRFMiddleware`：
   - **明确拒绝 URL 查询参数传递任何令牌**（检测到 `?token=` / `?access_token=` 立即返回 `401 ERR_UNAUTHORIZED`）；
   - 优先解析 `Authorization: Bearer <token>`（识别 `bdw_mcp_` 前缀走 `McpToken` 认证并标记 `principal.Type = "mcp_token"`；否则走所有者会话令牌校验）；
   - **首次安装初始化与恢复契约（详见 `api/openapi.yaml`）**：`GET /api/v1/auth/status` 返回 `{ initialized: boolean }`；`POST /api/v1/auth/setup` 在单事务 `users` 计数为 `0` 守卫下创建唯一所有者并自动初始化默认 `Personal` 空间（`strict_private`）；CLI 提供 `budde user init | reset-password | disable-mfa` 与 `budde keys generate`。
   - 次选解析工作区 `HttpOnly` 会话 Cookie（**`Secure` 属性仅在 `BUDDE_APP_PUBLIC_ORIGIN` 为 `https://` 或经可信代理确认 `X-Forwarded-Proto == https` 时启用**；HTTPS 生产命名 `__Host-budde_session`：`HttpOnly; Secure; SameSite=Lax; Path=/`，禁设 `Domain`；非 HTTPS `Profile A` **同时移除 `__Host-` 前缀与 `Secure` 属性**，降级为 `budde_session; HttpOnly; SameSite=Lax; Path=/`），并对非安全方法（`POST`/`PUT`/`PATCH`/`DELETE`）执行**双重 CSRF 防护**：① `Origin` / `Sec-Fetch-Site` 精确命中 `BUDDE_APP_PUBLIC_ORIGIN`；② 强制校验自定义请求头 `X-Budde-CSRF`（无状态 `HMAC-SHA256(csrf_key, session_id)`）。
   - 启用 TOTP MFA（M3 可选）的所有者在完成主密码校验后仅获 `5 分钟` 受限 MFA 挑战态（`mfa_verified = false`），**严禁访问除 `/api/v1/auth/mfa/verify` 外的任何业务端点**；通过 TOTP（含 `last_used_step` 30s 防重放）或单次 `owner_recovery_codes` 后**强制轮换会话 ID** 防会话固定，并写入 `security_audit_logs`。
6. `ControlPlaneGuardMiddleware`：对空间管理、策略修改、MFA/会话/令牌管理、生命周期类型/阶段删除、批量治理与存储同步配置路由，硬性拒绝 `principal.Type == "mcp_token"`，返回 `403 ERR_TOKEN_SCOPE_DENIED`。
7. `RateLimitMiddleware`：基于权威 `client_ip` + 主体 ID 执行令牌桶与滑动窗口限流（登录端点单 IP 15 分钟失败 10 次锁定），超限返回 `429 ERR_RATE_LIMITED` + `Retry-After`。

#### 统一 JSON 错误信封（严格对齐 `PRD-00 §4.6` 与 `DESIGN-06 §1.5`）

```json
{
  "error": {
    "code": "ERR_REVISION_CONFLICT",
    "message": "Expected revision 10 does not match current server revision 11.",
    "details": {
      "node_id": "01JFQ8X2K9M4N5P6Q7R8S9T0UV",
      "expected_revision": 10,
      "current_revision": 11,
      "latest_revision": 11,
      "latest_content_md": "...",
      "latest_author_type": "agent",
      "latest_author_label": "research-assistant"
    }
  },
  "request_id": "01JFQ9Z5A0B1C2D3E4F5G6H7J8"
}
```

| 规范错误码 | 唯一 HTTP 状态码 | 典型触发模块 |
| :--- | :---: | :--- |
| `ERR_UNAUTHORIZED` / `ERR_TOKEN_REVOKED` | `401` | 会话失效、MFA 未完成、URL 传令牌、吊销后即刻拒绝 |
| `ERR_TOKEN_SCOPE_DENIED` | `403` | 令牌缺少能力或尝试访问控制面 / 全局 SSE 流 |
| `ERR_SPACE_EGRESS_FORBIDDEN` / `ERR_PUBLISH_TARGET_NOT_ALLOWED` | `403` | `EgressPolicyGuard` 跨通道统一拦截（附 `details.reason`） |
| `ERR_SPACE_MODULE_DISABLED` / `ERR_SPACE_ARCHIVED_READONLY` | `403` | 空间关闭生命周期模块或处于只读归档态 |
| `ERR_NOT_FOUND` / `ERR_TARGET_NOT_FOUND` | `404` | 资源不存在或受限令牌探测未授权空间节点（防枚举隐匿） |
| `ERR_REVISION_CONFLICT` / `ERR_LIFECYCLE_VERSION_CONFLICT` / `ERR_POLICY_VERSION_CONFLICT` | `409` | 乐观锁冲突、审批/提案版本落后 |
| `ERR_NODE_CYCLE_DETECTED` | `409` | 节点移动导致树拓扑成环（严格锁定 `PRD-00 §4.6` 唯一状态码 `409`） |
| `ERR_CROSS_SPACE_EGRESS_DOWNGRADE` / `ERR_ACTIVE_SHARES_EXIST` / `ERR_ACTIVE_PUBLICATIONS_EXIST` / `ERR_MIGRATION_REQUIRED` / `ERR_LIFECYCLE_MIGRATION_REQUIRED` / `ERR_ROLLBACK_CONFLICT` / `ERR_PUBLISH_IN_PROGRESS` / `ERR_NODE_TRASHED` | `409` | 需二次确认、前置迁移策略或节点位于回收站禁写的业务冲突 |
| `ERR_SHARE_GONE` / `ERR_BATCH_UNDO_EXPIRED` | `410` | 分享撤销/到期/策略关闭（含 `Cache-Control: no-store`）或批量撤回过期 |
| `ERR_PAYLOAD_TOO_LARGE` | `413` | 正文、产物包或导入包超体积/条目上限 |
| `ERR_CROSS_SPACE_PARENT_FORBIDDEN` / `ERR_NODE_MAX_DEPTH_EXCEEDED` / `ERR_INVALID_LIFECYCLE_TRANSITION` / `ERR_LAST_STAGE_CANNOT_DELETE` / `ERR_AMBIGUOUS_TARGET` / `ERR_ARTIFACT_AMBIGUOUS_ENTRY` / `ERR_ARTIFACT_DISALLOWED_FILE_TYPE` / `ERR_IMPORT_DRY_RUN_REQUIRED` / `ERR_VALIDATION_FAILED` | `422` | 语义、层级深度、状态机、多入口歧义或参数格式校验失败 |
| `ERR_SYNC_ENDPOINT_FORBIDDEN` | `403` | 同步/发布目标命中 SSRF 保留网段或 `local_fs` 路径越出白名单根 |
| `ERR_RATE_LIMITED` / `ERR_EXPORT_CONCURRENCY_LIMIT` | `429` | 速率限制、密码防爆破或并发导出配额满（必带 `Retry-After`） |

### 4.2 实时同步枢纽（SSE Event Broker + PostgreSQL Catch-Up）

遵循 `PRD-01 §6.2` 与 `DESIGN-01 §5.1`，工作区下行实时通知统一采用**服务器推送事件（Server-Sent Events, SSE）**（`GET /api/v1/events/stream`），内部通过传输无关 `EventBroker` 接口抽象：

- **安全门槛**：仅接受已完成 MFA 的工作区所有者认证会话；Cookie 建连强制校验 `Origin == BUDDE_APP_PUBLIC_ORIGIN`；严禁 URL 传参凭据；严禁 `McpToken` 连接（返回 `403 ERR_TOKEN_SCOPE_DENIED`）；响应强制下发 `X-Accel-Buffering: no` 与 `Cache-Control: no-cache, no-transform`。
- **事件流架构**：
  1. 业务事务提交时在同一事务内 `INSERT INTO workspace_events(..., tx_xid) VALUES (..., pg_current_xact_id()) RETURNING event_seq`，并发送 `SELECT pg_notify('budde_realtime', event_seq::text)`；
  2. `EventBroker` 通过一条**独立非池化 PostgreSQL `LISTEN` 专用连接**（`statement_timeout = 0`）监听 `budde_realtime`，结合 `pg_snapshot_xmin(pg_current_snapshot())` 计算提交安全高水位 `safe_watermark_seq`（写入 SSE `id:` 帧）并扇出至在线所有者连接（单所有者默认并发上限 `16`）；
  3. 每 `25s` 写入 `: heartbeat\n\n` 注释帧保持反向代理连接活跃；
  4. **断线追赶**：重连携带标准 `Last-Event-ID: <seq>` 头时，先查询 `workspace_events` 最小保留序列号 `min_seq`：若 `seq >= min_seq - 1`，按序补发缺漏事件；若游标已落出 `24h / 10,000` 条保留窗口，立即下发 `event: sync.full_resync_required` 通知前端刷新树与已打开标签修订号；
  5. **回声抑制**：前端写请求携带 `X-Budde-Client-Id`，SSE 载荷原样回传 `origin_client_id`，发起端收到自身回声时仅推进本地游标不重载编辑器。

### 4.3 原生 Streamable HTTP MCP 服务端（JSON-RPC 2.0）

挂载于主工作区监听器 `/mcp`（`transport/httpmcp`，支持 `POST`、`GET`、`DELETE`），绝不挂载于公开分享网关。

1. **防 DNS 重绑定与会话强绑定**：
   - `Host` 头必须命中受信任主机白名单（`BUDDE_APP_PUBLIC_ORIGIN` 主机及显式配置的本机回环监听地址）；
   - 凡携带 `Origin` 请求头，必须精确命中受信任 `Origin` 白名单，否则直接返回 `HTTP 403`；
   - `Authorization: Bearer bdw_mcp_...` 经 `SHA-256` 查进程内短缓存（TTL `30s`）+ `mcp_tokens` 表（恒定时间核验）；管理员吊销令牌时同步执行 `DB UPDATE revoked_at = NOW()` → `tokenCache.Invalidate(tokenHash)` → `sessionMgr.DisconnectToken(tokenID)` → `security_audit_logs`，确保吊销接口返回 `200 OK` 后下一次请求立即 `401 ERR_TOKEN_REVOKED`，活跃 SSE 连接 `<= 1s` 内断开；
   - `Mcp-Session-Id` 与 `token_id` 强绑定，令牌不匹配立即销毁会话返回 `401`。
2. **按 `rate_limit_tier` 分级限流与全量 18 个语义工具**：
   - 依据 `mcp_tokens.rate_limit_tier` 执行每令牌读/写滑动窗口限流：`restricted`（读 `30/min`、写 `10/min`）、`standard`（默认读 `120/min + 30`、写 `30/min + 10`）、`elevated`（读 `300/min + 60`、写 `60/min + 20`），叠加每权威 `client_ip` 兜底 `300 req/min + 60` 与每令牌并发 SSE `<= 4`；
   - 空间存在性防枚举守卫（无目标空间 `read` 权限统一返回 `404 ERR_NOT_FOUND`）→ 24 小时幂等表查重 → 领域用例执行 → 写入只追加脱敏 `mcp_audit_logs`；
   - 所有只读返回文档正文、摘要、Diff 或评论的结果注入 `"content_trust": "untrusted_document_data"`；变更类工具统一生成 `/w/{space_slug}/n/{node_ulid}[?diff=...|?proposal=...|?approval=...][&activity=...][#heading-slug]` 规范深链接。

### 4.4 隔离只读公开分享网关、双受众 HTML 产物沙箱源与运维端点

后端通过**四个物理分离的 HTTP Listener（主工作区 `:8080`、公开分享网关 `:8081`、无 Cookie 沙箱源 `:8082`、内部可观测性 `:9090`）**严格隔离安全域。

#### 启动期域名拓扑安全自检（`internal/config/origins.go`）

在 `Profile B` / `Profile C` 配置独立沙箱源（支持泛域名 `https://*.sandbox.example.net` 或并列独立域）时，启动期强制执行 `ValidateOriginIsolation(appOrigin, shareOrigin, sandboxOrigin)`：
- 解析三者标准主机名（小写、去除前导 `*.` 通配符与尾点），断言三者主机名互不相等；
- 断言沙箱基础域与主工作区域、分享域之间**不存在任何父子域名包含关系**（如拦截 `sandbox.share.example.com` 与 `share.example.com`），违背即拒绝启动（Fail-Closed），从根源阻断跨子域 Cookie 投毒；
- `Profile B` / `Profile C` 强制断言 `appOrigin` 与 `shareOrigin` 必须使用 `https://` 协议。

#### 双受众 HTML 产物会话签发契约（`POST /api/v1/nodes/{id}/artifact-session`）

挂载于主工作区 `transport/httpapp`（需已认证所有者会话 + 目标空间读权限，支持私有 `strict_private` 空间预览与可选 `?revision` 历史版本对比）：

- **请求体（可选 JSON）**：`{ "revision": 3 }`（省略时取当前活跃 `active_artifact_bundle_id`）
- **响应体（`200 OK`）**：

```json
{
  "node_id": "01JART00000000000000000001",
  "revision_number": 3,
  "bundle_kind": "multi_file",
  "isolation_track": "ephemeral_subdomain",
  "sandbox_origin": "https://s-9k2m7p4x8v1q.sandbox.example.net",
  "entry_url": "https://s-9k2m7p4x8v1q.sandbox.example.net/a/<render_token>/index.html",
  "sandbox_attr": "allow-scripts allow-same-origin allow-downloads",
  "csp_profile": "strict_offline",
  "degraded_reason": null,
  "expires_at": "2026-12-25T10:45:00Z"
}
```

#### 双轨沙箱隔离与与前端 `sandboxOriginGuard` 完全对齐规则

| 部署配置与产物形态 | 签发 `isolation_track` | 签发 `sandbox_attr` | `Content-Security-Policy` 关键指令 | 跨产物隔离保证 |
| :--- | :--- | :--- | :--- | :--- |
| **轨道 A：已配置泛域名沙箱（`*.sandbox.example.net` 或本地 `*.sandbox.localhost`）+ 多文件静态包** | `ephemeral_subdomain`（每会话唯一随机前缀 `s-<12B-base32>`） | `allow-scripts allow-same-origin allow-downloads`（严禁 `allow-forms` / `allow-top-navigation` / `allow-popups` / `allow-modals`） | `default-src 'none'; script-src 'self' 'unsafe-inline' 'unsafe-eval' blob: 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline' data: blob:; img-src 'self' data: blob:; font-src 'self' data: blob:; media-src 'self' data: blob:; connect-src 'self' data: blob:; worker-src 'self' blob:; object-src 'none'; base-uri 'self'; form-action 'none'; frame-ancestors <configured-origins>;` | 每产物会话独占浏览器 Origin（工作区与 M3 公开多文件分享均适用），零跨产物 `localStorage`/`IndexedDB`/`BroadcastChannel` 互读 |
| **轨道 A：泛域名沙箱 + 单文件产物** | `ephemeral_subdomain` | `allow-scripts allow-downloads`（**禁 `allow-same-origin`**） | 同上基线，但强制 `connect-src 'none'` | 不透明源 `null` + 独立随机子域双重隔离 |
| **轨道 B：无泛域名沙箱（单共享沙箱主机或单端口）** | `opaque_null_origin` | `allow-scripts allow-downloads`（**严禁在共享沙箱域下开放 `allow-same-origin`**） | `connect-src 'none'`；多文件包返回 `degraded_reason: "wildcard_sandbox_domain_required"`，前端明确提示配置轨道 A（本地推荐 `*.sandbox.localhost`） | 彻底阻断多产物共享 Origin 读写存储 |

#### 双受众 `render_token` 实时核验与规范路径牢笼（`transport/httpsandbox`）

```mermaid
flowchart LR
    subgraph APP["App Listener (:8080)"]
        A1["POST /api/v1/nodes/{id}/artifact-session"]
    end

    subgraph GW["Share Gateway Listener (:8081)"]
        R1["GET /s/{key}"]
        R2["POST /s/{key}/auth (TrustedProxy+Origin+CSRF+Argon2id)"]
        R3["GET /s/{key}/raw (脱敏 GFM)"]
        R4["GET /s/{key}/assets/{blob_id}/{name}"]
        R5["GET /internal-signed-assets/{blob_id}"]
        R6["GET /robots.txt & /healthz"]
    end

    subgraph SBX["Sandbox Origin Listener (:8082)"]
        S1["GET /a/{render_token}/{subpath...}"]
        S2["GET /robots.txt & /healthz"]
    end

    A1 -. "签发 aud=workspace_preview render_token (15m)" .-> S1
    R1 -. "签发 aud=public_share render_token (15m)" .-> S1
    S1 -->|"按 aud 分流实时回查 DB 状态"| Guard["Dual-Audience Live Verifier"]
    R1 --> Guard
    R4 --> Guard
    R5 -->|"校验 delivery_id + 节点/策略存活"| Guard
    Guard -->|"任一条件失效立即返 410 Gone + no-store"| Err410["HTTP 410 ERR_SHARE_GONE"]
```

- **全量零缓存与隐私头**：分享网关与沙箱源所有响应强制写入 `Cache-Control: no-store, private, max-age=0`、`Pragma: no-cache`、`X-Content-Type-Options: nosniff`、`Referrer-Policy: no-referrer`、`X-Robots-Tag: noindex, nofollow, noarchive`、`Cross-Origin-Opener-Policy: same-origin` 与 `Permissions-Policy: camera=(), microphone=(), geolocation=(), payment=(), usb=(), clipboard-read=(), clipboard-write=()`；沙箱源中间件强制丢弃入站 `Cookie` 且禁止下发 `Set-Cookie`。
- **分享密码门禁与防爆破**：`POST /s/{key}/auth` 经 `TrustedProxyMiddleware` 解析权威 `client_ip`，校验 `Origin` + `Sec-Fetch-Site` + 短时 HMAC CSRF 令牌；单 `(share_id, client_ip/64)` 15 分钟 10 次失败返 `429` + `Retry-After`；单 `share_id` 1 小时跨 IP 100 次失败写入 `security_audit_logs` 告警并对未认证新提交施加 `<= 2s` 封顶延迟；通过后签发 Host-Only（禁设 `Domain`）Cookie：HTTPS 下为 `__Secure-budde_share_{short_code}`（`HttpOnly; Secure; SameSite=Lax; Path=/s/{key}`），**非 HTTPS `Profile A` 同时移除 `__Secure-` 前缀与 `Secure` 属性**（`budde_share_{short_code}; HttpOnly; SameSite=Lax; Path=/s/{key}`），内嵌 `password_version`。
- **子资源流式分发牢笼与双受众实时回查**：
  1. URL 解码前预检原始路径：含 `%00`/`\x00`/`\`/`%5c`/`%2e%2e`/`%2f` 或控制字符直接返回 `400 Bad Request`；
  2. 单次路径段解码 + `path.Clean` 剥离前导 `/` → 校验非空、无 `..` 段、嵌套深度 `<= 16`、总字节 `<= 512`；
  3. 验签 `render_token`（含 `exp <= 15m`、`host` 与签发随机子域匹配），并按 `aud` 执行实时回查：
     - **`aud == "workspace_preview"`**：核验 `owner_sessions(id = session_id)` 未吊销未过期（失效立即返回 **`HTTP 401`**）、`spaces.status <> 'trashed'`、`nodes.deleted_at IS NULL`、`nodes.space_id == token.space_id`、`html_artifact_bundles` 归属匹配（删除或跨空间移动返回 **`HTTP 404`**）；**不受 `allow_public_share` 限制，私有空间预览 100% 可用**；
     - **`aud == "public_share"`**：核验 `public_shares.status == 'active'`、`password_version` 一致、`expires_at` 未过、`spaces.egress_policy->>'allow_public_share' == 'true'`、`spaces.status <> 'trashed'`、`nodes.deleted_at IS NULL` 且 `node_id == share.node_id OR node_id = ANY(share.included_embedded_node_ids)`；任一失效立即返 **`HTTP 410 Gone`**；
  4. 仅以规范路径精确查表 `artifact_file_entries(bundle_id, relative_path)` → 取 `blob_id` 对应不可变 `media_blobs.storage_key` 流式输出（**永不拼接宿主机文件系统路径**）；非白名单扩展名强制 `application/octet-stream` + `Content-Disposition: attachment`；直接导航 `.svg` 强制附 `Content-Security-Policy: sandbox; default-src 'none'; style-src 'unsafe-inline'`。

#### 内部可观测性监听器（`transport/httpops`，`BUDDE_OPS_LISTEN=127.0.0.1:9090`）

仅绑定本机回环或私有运维网段，严禁经公网反向代理暴露，提供三个只读端点（严格对齐 `DESIGN-01 §5.3`）：
- `GET /healthz`：存活探针，无外部依赖，返回 `200 {"status":"ok"}`。
- `GET /readyz`：就绪探针，`2s` 超时内并行验证 PostgreSQL 连通与迁移版本、Blob 存储读写、安全配置就绪态及 `snapshot_tools`（`pg_dump`/`zstd`，未启用快照目标时仅标记 `optional_missing` 不阻断启动），异常返回 `503 Service Unavailable`；进程收到 `SIGTERM`/`SIGINT` 时按 4 步优雅停机（摘流 `/readyz=503` → 关闭 HTTP → 断开 SSE/`LISTEN` → 取消 Worker 并释放租约与 `R4` 锁）。
- `GET /metrics`：暴露低基数 Prometheus OpenMetrics 指标（`budde_http_requests_total`、`budde_http_request_duration_seconds`、`budde_search_query_duration_seconds`、`budde_occ_conflicts_total`、`budde_mcp_tool_calls_total`、`budde_egress_policy_denials_total`、`budde_share_gateway_responses_total`、`budde_publish_deliveries_total`、`budde_sync_outbox_backlog`、`budde_realtime_sse_connections`、`budde_media_gc_reclaimed_bytes_total` 等，严禁含 `node_id`/`token_id`/`short_code`/`client_ip` 高基数标签）。

---

## 5. 异步工作器、外部 SPI 与信封加密实现规范

### 5.1 SSRF 加固出站 HTTP 客户端与 Outbox 发布投递器

#### 拨号期原子 SSRF 防护（双栈回退 + 防 Slowloris + 完整 IPv6/NAT64 拦截）

`PublishWorker`、`PublishTarget.Ping`、`S3-Compatible` 驱动与富文本外链图片本地化拉取共用 `internal/infra/security/ssrf_dialer.go`，支持调用方注入专属领域错误码，彻底消除 DNS 重绑定 TOCTOU、IPv4 单栈容器调用双栈域名断联与慢速响应头耗尽协程缺陷：

```go
type SSRFTransportConfig struct {
    AllowedCIDRs          []netip.Prefix
    TLSConfig             *tls.Config
    DialTimeout           time.Duration // 默认 5s
    TLSHandshakeTimeout   time.Duration // 默认 5s
    ResponseHeaderTimeout time.Duration // 默认 10s（受目标 timeout_ms 约束）
    BlockedErr            error         // 调用方注入专属错误码（如 ErrPublishEndpointForbidden / ErrSyncEndpointForbidden）
}

// NewSSRFSafeTransport 构造零 DNS 重绑定、支持双栈回退、禁用环境变量代理与防 Slowloris 的出站 Transport
func NewSSRFSafeTransport(cfg SSRFTransportConfig) *http.Transport {
    resolver := &net.Resolver{}
    baseDialer := &net.Dialer{Timeout: cfg.DialTimeout, KeepAlive: 30 * time.Second}
    blockedErr := cfg.BlockedErr
    if blockedErr == nil {
        blockedErr = errs.ErrSSRFBlocked
    }

    return &http.Transport{
        Proxy:                 nil, // 显式禁用 HTTP_PROXY/HTTPS_PROXY 环境变量劫持
        TLSClientConfig:       cfg.TLSConfig,
        TLSHandshakeTimeout:   cfg.TLSHandshakeTimeout,
        ResponseHeaderTimeout: cfg.ResponseHeaderTimeout,
        ExpectContinueTimeout: 1 * time.Second,
        IdleConnTimeout:       30 * time.Second,
        MaxIdleConns:          64,
        MaxIdleConnsPerHost:   8,
        MaxConnsPerHost:       16,
        ForceAttemptHTTP2:     true,
        DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
            host, port, err := net.SplitHostPort(addr)
            if err != nil {
                return nil, blockedErr
            }

            var candidates []netip.Addr
            if literalIP, parseErr := netip.ParseAddr(host); parseErr == nil {
                // 拒绝携带 Zone 标识符的 IPv6 字面量（如 fe80::1%eth0）
                if literalIP.Zone() != "" {
                    return nil, blockedErr
                }
                candidates = []netip.Addr{literalIP}
            } else {
                ips, lookupErr := resolver.LookupNetIP(ctx, "ip", host)
                if lookupErr != nil || len(ips) == 0 {
                    return nil, blockedErr
                }
                candidates = ips
            }

            // 严格全集校验：任一解析结果命中保留网段即整体拒绝（防部分投毒 DNS 应答）
            validated := make([]netip.Addr, 0, len(candidates))
            for _, rawIP := range candidates {
                if rawIP.Zone() != "" {
                    return nil, blockedErr
                }
                ip := rawIP.Unmap() // 强制将 ::ffff:127.0.0.1 还原为标准 IPv4 校验
                if isBlockedIP(ip, cfg.AllowedCIDRs) {
                    return nil, blockedErr
                }
                validated = append(validated, ip)
            }

            // 顺序遍历全部已校验 IP 实现 IPv6/IPv4 双栈平滑回退；TLS SNI 与 HTTP Host 保持原域名
            var lastErr error
            for _, ip := range validated {
                if ctx.Err() != nil {
                    return nil, ctx.Err()
                }
                target := net.JoinHostPort(ip.String(), port)
                conn, dialErr := baseDialer.DialContext(ctx, network, target)
                if dialErr == nil {
                    return conn, nil
                }
                lastErr = dialErr
            }
            return nil, lastErr
        },
    }
}
```

- **默认阻断保留网段全集（Fail-Closed）**：
  - **IPv4**：`0.0.0.0/8`、`10.0.0.0/8`、`100.64.0.0/10`、`127.0.0.0/8`、`169.254.0.0/16`、`172.16.0.0/12`、`192.0.0.0/24`、`192.0.2.0/24`、`192.168.0.0/16`、`198.18.0.0/15`、`198.51.100.0/24`、`203.0.113.0/24`、`224.0.0.0/4`、`240.0.0.0/4`、`255.255.255.255/32`；
  - **IPv6**：`::/128`、`::1/128`、`64:ff9b::/96`（Well-Known NAT64，阻断嵌入 `169.254.169.254` 等内网 IPv4）、`64:ff9b:1::/48`（Local-Use NAT64）、`100::/64`（Discard-Only）、`2001:db8::/32`、`2002::/16`（6to4 嵌入 IPv4）、`fc00::/7`、`fe80::/10`、`fec0::/10`（Site-Local）、`ff00::/8`。
- **PublishTarget 生产 TLS 约束**：`Profile B/C` 下强制 `PublishTarget.endpoint_url` 使用 `https://` 且严禁 `insecure_skip_verify = true`（`S3-Compatible` 可按目标显式二次确认开启）。
- **仅管理员环境变量放行**：`BUDDE_PUBLISH_ALLOWED_CIDRS`（发布目标）与 `BUDDE_SYNC_ALLOWED_CIDRS`（自托管内网 S3），禁止经由 API/UI/MCP 篡改；所有 SSRF 拦截写入 `security_audit_logs`。
- **重定向与响应硬上限**：`http.Client.CheckRedirect` 返回 `http.ErrUseLastResponse`（`max_redirects = 0`）；响应体使用 `io.LimitReader(resp.Body, 256*1024+1)` 截断检测，超过 `256 KiB` 直接判定失败；`external_url` 仅接受 `http://` 或 `https://`。
- **签名与重试状态机**：
  - 签名串：`fmt.Sprintf("%d.%s", ts, rawJSONBody)` → `X-Budde-Signature-256: sha256=<hex>`；
  - 每次实际发送前再次事务复核 `EgressPolicyGuard`、节点未软删、空间活跃与目标启用；
  - 后台租约扫描器每 `15s` 回收 `delivery_state = 'pending' AND lease_expires_at < NOW()` 的孤立任务，复用相同 `last_idempotency_key` 重试或在耗尽后置 `delivery_state = 'failed'`（`WORKER_LEASE_EXPIRED`），**永不篡改既有 `remote_state`**。

### 5.2 `StorageSyncWorker`：双驱动 SPI、可读镜像与 `age` 加密全量快照

#### 5.2.1 驱动实现细节

1. **`s3_compatible`（基于 `aws-sdk-go-v2/service/s3`）**：
   - 使用上述 `NewSSRFSafeTransport`（注入 `errs.ErrSyncEndpointForbidden`）构造自定义 `HTTPClient`（支持可选 `custom_ca_pem` 自定义根证书与显式确认的 `insecure_skip_verify`），默认启用 `UsePathStyle = true`（可切 `virtual_hosted_style`）；
   - 上传小文件与 `manager.Uploader` 分段上传（默认 `16 MiB` 分片、`max_concurrency = 4`）均强制写入对象自定义元数据头 `x-amz-meta-budde-sha256: <hex>`，彻底规避 S3 多段上传 `ETag`（`<md5>-<parts>`）与整文件摘要不一致引发的反复重传。
2. **`local_fs`（根受限防 TOCTOU 符号链接逃逸）**：
   - 配置校验及每次作业启动时，先验证目标 `root_path` 经规范化并解析符号链接后严格位于环境变量 `BUDDE_ALLOWED_LOCAL_SYNC_ROOTS` 允许根之内；
   - 运行期所有文件读写、列举、重命名与删除统一通过 Go 1.24+ 标准库 **`os.OpenRoot(rootPath)`**（POSIX 底层使用 `openat2`/`openat` + `O_NOFOLLOW` 逐级锚定，Windows 禁用重解析点越界）执行，先写同目录 `.budde-tmp-<ulid>` 并 `Sync()`，再原子 `Rename()`，彻底杜绝运行期子目录被替换为符号链接的 TOCTOU 越界攻击。

#### 5.2.2 `Readable Mirror` 规范路径映射（`canonical_leaf_or_index`）

`internal/domain/portability/mirror_mapper.go` 确定性映射任意深度（最高 32 层）递归文档树：

- **节点规则**：
  - 叶子 `markdown`：`<parent_dir>/<slug>.md`；
  - 分支 `markdown`（`has_children == true`）：`<parent_dir>/<slug>/index.md`，子节点位于 `<parent_dir>/<slug>/` 下；
  - 单文件叶子 `html_artifact`：`<parent_dir>/<slug>.html` + `<parent_dir>/<slug>.meta.yaml`；
  - 多文件包或有子节点的 `html_artifact`：`<parent_dir>/<slug>/index.html` + `<parent_dir>/<slug>/_artifact.meta.yaml`，私有包静态资源固定隔离于 `<parent_dir>/<slug>/_bundle/`，子文档放置于 `<parent_dir>/<slug>/<child_slug>.md`。
- **跨平台确定性与路径总长护栏**：
  - Unicode `NFC` 规范化 → 替换非法字符 → 单段截断 `<= 48` Unicode 字符且 `<= 120` UTF-8 字节 → 保留名（`index`/`assets`/`_bundle`/`_deep`/`_space`/Windows `CON..LPT9`）与同级大小写折叠碰撞按 `(created_at ASC, id ASC)` 对非最早创建项确定性追加 `--<ulid_last_6_lower>`；
  - 路径总预算检查：`local_fs` 相对路径超过 `200` 字符或 `s3_compatible` 完整键超过 `900` UTF-8 字节时，自动确定性折叠至 `<space_slug>/_deep/<id_last_8_lower>/<slug>[/index].md`，同时在 YAML Frontmatter 完整保留真实 `parent_id`。
- **增量去抖、两阶段变更与 Outbox 有界降级**：
  - Worker 按 Per-Target 租约表（`sync_leases`）串行执行；去抖聚合默认 `30s`（最大等待 `120s`）；
  - 节点发生叶↔分支形态切换或分支改名/移动时，展开整棵受影响子树，严格执行**「先写全部新键 → 原子更新 `sync_remote_states` → 再删全部失效旧键」**两阶段提交；
  - `housekeeping_worker` 维持 `sync_outbox_events` 上限（默认 `7 天` 或 `100,000` 条），裁剪前将 `last_outbox_id < cut_id` 的滞后目标原子置为 `needs_full_reconcile = true`，恢复同步时自动转入完整 ETag/`x-amz-meta-budde-sha256` 对账追平。

#### 5.2.3 `Full Snapshot Backup` 一致性备份与收敛客户端加密（`none` / `age`）

全量快照强制 `scope_mode = all_spaces`，执行顺序：
1. 申请目标排他租约（`sync_leases`），并向媒体 GC 保护集合 **`R1–R5`** 中的 **`R4`**（对齐 `PRD-02 §5.4` 与 `DESIGN-01 §5.2`）登记活跃快照作业锁；
2. 开启独立只读连接的 PostgreSQL `REPEATABLE READ READ ONLY` 事务并调用 `SELECT pg_export_snapshot()`，将导出的快照标识传入逻辑转储通道（`pg_dump --snapshot=<id> --format=custom` 排除易失会话与过期暂存表）与同一事务内查询的全部活跃/历史引用 `media_blobs` 清单，彻底消除数据库转储与对象存储资产之间的时间点撕裂；
3. **可选客户端流式加密（严格收敛为两种模式，对齐 `PRD-06 §3.3.3` 与 `DESIGN-01 §4.6`）**：
   - **`age` 公钥模式（推荐，零信任默认加密选项，覆盖 `PRD-00 AC-M4-02`）**：使用开放标准 `filippo.io/age` 流式加密，服务端仅持久化一个或多个 `age1...` 公钥、**绝不存储任何私钥**（从根源消除“服务端失陷即备份全盘泄密”矛盾，且 100% 兼容社区标准 `age` CLI 离线恢复）；按排序后公钥集合计算 `key_fingerprint_12`，资产落盘于独立加密代际前缀 `snapshots/assets_cas/age_<fp12>/<xx>/<sha256>.age`，轮换公钥自动切换新代际前缀，绝不静默复用旧密钥密文；
   - **`none` 明文模式**：资产落盘 `snapshots/assets_cas/plain/<xx>/<sha256>.bin`，数据库转储采用 `zstd` 流式压缩。
4. 全部差异 CAS 资产、加密/压缩数据库转储与 `snapshot.manifest.json`（含 `schema_migration_version`、`encryption_mode`、`asset_cas_prefix` 与校验和）均验证落盘后，最后原子写入 `latest.json` 并释放 `R4` 锁。
5. **GFS 保留与安全两阶段 GC**：按 `keep_daily` / `keep_weekly` / `keep_monthly` 清理过期 `runs/<dir>/`，独立 GC 扫描所有现存有效清单及过去 `24h` 新建快照引用的 `(asset_cas_prefix, sha256)` 并集，仅回收无引用且超过 `24h` 宽限期的 CAS 对象。

### 5.3 `PortableBundle` 流式 Dry-Run / 幂等提交 / 可重入撤回服务

1. **流式安全解压防线（`Dry-Run` 阶段强制执行）**：
   - 在流式读取 `.zip` 时实时统计累计解压字节（硬上限 `2 GiB`）、文件总数（`50,000`）、单目录深度（`<= 32`）及压缩膨胀比（`> 100:1` 且解压超 `10 MiB` 立即中止报 `DryRunFailed`）；
   - 拒绝绝对路径、`..`、反斜杠、控制字符、符号链接/硬链接（`S_IFLNK`）与大小写折叠冲突；本地目录导入限定所有者角色并使用 `os.OpenRoot` 锚定在独立环境变量 `BUDDE_ALLOWED_LOCAL_IMPORT_ROOTS` 内；
   - 对包内所有 HTML Artifact 逐项复用 `PRD-02` 归档白名单校验并强制锁定 `csp_profile = "strict_offline"`；对新建 Space 强制将 `egress_policy.allow_public_share = false`（除非提交时显式传入 `confirm_egress_policy_relaxation: true`）；
   - 产出不可变 `import_plans`（TTL `24h`）与完整 `ImportDryRunReport`（含阻塞型 `update_existing` 边界检查：跨空间 ID、回收站节点、`node_kind` 不匹配）。
2. **分片幂等提交（`Commit` 阶段）**：
   - 校验有效 `plan_id`（缺失返回 `400 ERR_IMPORT_DRY_RUN_REQUIRED`）与唯一 `idempotency_key`（`committing` 返 `202`、`committed` 幂等返 `200`、`commit_failed`/`rolled_back` 返 `409`）；
   - 按 `200` 条目一个数据库事务切片推进：空间创建 → 空间 `item_types`/`lifecycle_stages` 幂等对齐 → 节点创建/更新（两阶段先建节点后替换 `[[WikiLink]]` 为 `[[ULID]]`）→ 空间隔离 `media_blobs` 去重与 `node_asset_refs` 写入 → `node_lifecycles` 附着 → `import_source_mappings` 登记；每条记录写入 `import_batch_items(seq_no, item_status='applied')`。
3. **四类依赖预检与可重入一键撤回（`Rollback` 阶段）**：
   - `preflight` 一次性检查 4 类冲突：① `created` 节点下是否新增批次外子文档/活跃分享/外部发布/后续修订；② `updated` 节点是否满足 `current_revision > imported_revision`；③ 新建 Space 是否含批次外节点；④ 新增 `item_types`/`lifecycle_stages` 是否被批次外 `node_lifecycles` 引用；
   - `safe` 模式存在任意冲突即返回 `409 ERR_ROLLBACK_CONFLICT`；`force_trash` 模式按显式策略处理冲突（新建冲突子树 `cascade_trash` 并吊销分享、`updated` 冲突节点按 `skip` 或 `restore_as_new_revision` 追加新版本、跳过被外部引用的 Space 与生命周期配置）；
   - 按 `import_batch_items.seq_no DESC` 每 `200` 条切片逆序撤回并将 `item_status` 置为 `rolled_back`；若进程中途崩溃停在 `rollback_failed`，重调撤回接口自动跳过已 `rolled_back` 项幂等续跑；所有脱钩的 `media_blobs` 交由两阶段 GC（严格保护 `R1–R4`）安全延迟清理，并向 `sync_outbox_events` 发射镜像清理事件。

### 5.4 敏感凭据信封加密（AAD 绑定）与主密钥轮换（`internal/infra/security/envelope.go`）

严格对齐 `DESIGN-01 §4.6`，所有静态持久化凭据（`publish_targets.signing_secret_enc`、`publish_targets.bearer_token_enc`、`sync_targets.driver_config_encrypted`、`owner_mfa_totp.secret_enc`、`owner_sessions.csrf_secret_enc`）统一经双层信封加密封装：

1. **密钥层级与关联认证数据（AAD）**：
   - **KEK（Key Encryption Key）**：经 `BUDDE_MASTER_KEY` 或 `BUDDE_MASTER_KEY_FILE` 注入进程内存（支持多版本密钥环 `kek_id -> 32B`），绝不落盘于数据库；
   - **DEK（Data Encryption Key）**：每条记录每次写入生成独立 CSPRNG `32B` DEK 与独立 `12B` `wrap_nonce`、`12B` `data_nonce`；
   - **强制 AAD 上下文绑定**：`AAD = fmt.Sprintf("budde:v1:%s:%s:%s", tableName, entityID, columnName)`，同时用于 `AES-256-GCM(DEK, data_nonce, plaintext, AAD)` 与 `AES-256-GCM(KEK[kek_id], wrap_nonce, DEK, AAD)`，从密码学上阻断跨行或跨列密文替换攻击。
2. **持久化二进制信封格式**：
   ```text
   [1B version=0x01][1B kek_id_len][NB kek_id][12B wrap_nonce][48B wrapped_dek+tag][12B data_nonce][MB ciphertext+tag]
   ```
3. **在线轮换与恢复命令**：
   - `budde keys rotate --from-kek <old_id> --to-kek <new_id>`：在短事务批次内仅解密并重包裹 `wrapped_dek`，不改动业务明文且保持同一 AAD，操作结果写入 `security_audit_logs`；
   - `budde restore apply` 强制二选一传入 `--master-key-file`（无损恢复全部凭据）或 `--reset-encrypted-credentials`（清空不可解密密文并将 `sync_targets` 置 `paused`、`publish_targets` 置 `disabled`，保障零崩溃启动）。

---

## 6. 打包部署（Profiles A/B/C）、迁移策略与测试矩阵

### 6.1 多阶段构建 `Dockerfile`

```dockerfile
# syntax=docker/dockerfile:1.7
FROM node:22-alpine AS web-builder
WORKDIR /web
RUN corepack enable && corepack prepare pnpm@9.0.4 --activate
COPY web/package.json web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm run build

FROM golang:1.24-alpine AS builder
WORKDIR /src
RUN apk add --no-cache ca-certificates tzdata
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web-builder /web/dist ./web/dist
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w -X main.version=${VERSION}" \
    -o /out/budde ./cmd/budde

FROM alpine:3.21 AS runtime
# 仅安装 CA 证书、时区、zstd 与 postgresql16-client（供全量快照逻辑转储 pg_dump/pg_restore 使用）
RUN apk add --no-cache ca-certificates tzdata zstd postgresql16-client \
    && addgroup -S -g 10001 budde \
    && adduser -S -u 10001 -G budde -H -s /sbin/nologin budde \
    && mkdir -p /var/lib/budde/blobs /var/lib/budde/staging /var/lib/budde/sync /var/lib/budde/imports \
    && chown -R budde:budde /var/lib/budde

COPY --from=builder /out/budde /usr/local/bin/budde
USER budde:budde
WORKDIR /var/lib/budde

# 8080: Workspace App + MCP | 8081: Isolated Share Gateway | 8082: No-Cookie Sandbox | 9090: Internal Ops (/readyz, /metrics)
EXPOSE 8080 8081 8082 9090
HEALTHCHECK --interval=15s --timeout=3s --start-period=10s --retries=3 \
    CMD wget -qO- http://127.0.0.1:9090/healthz || exit 1

ENTRYPOINT ["/usr/local/bin/budde"]
CMD ["serve"]
```

### 6.2 `docker-compose.yml`（覆盖 Profile A / B / C 部署拓扑）

```yaml
services:
  postgres:
    image: postgres:16-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: budde
      POSTGRES_USER: budde
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD:?set strong database password}
    volumes:
      - pg_data:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U budde -d budde"]
      interval: 5s
      timeout: 3s
      retries: 10

  budde:
    image: ghcr.io/example/budde-workspace:latest
    restart: unless-stopped
    depends_on:
      postgres:
        condition: service_healthy
    environment:
      BUDDE_PROFILE: ${BUDDE_PROFILE:-profile_a} # profile_a | profile_b | profile_c
      BUDDE_DATABASE_URL: postgres://budde:${POSTGRES_PASSWORD}@postgres:5432/budde?sslmode=disable
      BUDDE_DB_ONLINE_MAX_CONNS: ${BUDDE_DB_ONLINE_MAX_CONNS:-22}
      BUDDE_DB_WORKER_MAX_CONNS: ${BUDDE_DB_WORKER_MAX_CONNS:-10}
      BUDDE_MASTER_KEY_FILE: /run/secrets/budde_master_key
      BUDDE_BLOB_ROOT: /var/lib/budde/blobs
      BUDDE_STAGING_ROOT: /var/lib/budde/staging
      # 四个物理分离监听端口（按需由反向代理分流；9090 严格仅内网绑定）
      BUDDE_APP_LISTEN: ":8080"
      BUDDE_SHARE_LISTEN: ":8081"
      BUDDE_SANDBOX_LISTEN: ":8082"
      BUDDE_OPS_LISTEN: "127.0.0.1:9090"
      # Profile A 本地默认示例；Profile B/C 设为严格互无父子关系的独立 HTTPS 源：
      #   APP=https://app.example.com
      #   SHARE=https://share.example.com
      #   SANDBOX=https://*.sandbox.example.net (推荐泛域名轨道 A)
      BUDDE_APP_PUBLIC_ORIGIN: ${BUDDE_APP_PUBLIC_ORIGIN:-http://127.0.0.1:8080}
      BUDDE_SHARE_PUBLIC_ORIGIN: ${BUDDE_SHARE_PUBLIC_ORIGIN:-http://127.0.0.1:8081}
      BUDDE_SANDBOX_PUBLIC_ORIGIN: ${BUDDE_SANDBOX_PUBLIC_ORIGIN:-http://127.0.0.1:8082}
      # 反向代理可信 CIDR 白名单（默认空，不信任外部 X-Forwarded-For；Profile B/C 填入反代内网 CIDR）
      BUDDE_TRUSTED_PROXY_CIDRS: ${BUDDE_TRUSTED_PROXY_CIDRS:-}
      BUDDE_ALLOWED_LOCAL_SYNC_ROOTS: /var/lib/budde/sync
      BUDDE_ALLOWED_LOCAL_IMPORT_ROOTS: /var/lib/budde/imports
      # 仅管理员显式放行内网网段（默认空，Fail-Closed）
      BUDDE_PUBLISH_ALLOWED_CIDRS: ${BUDDE_PUBLISH_ALLOWED_CIDRS:-}
      BUDDE_SYNC_ALLOWED_CIDRS: ${BUDDE_SYNC_ALLOWED_CIDRS:-}
    ports:
      # Profile A: 仅绑定 127.0.0.1 回环；Profile B: 仅反代暴露 8081/8082 至公网，8080 保持私网；Profile C: 三者经 HTTPS 反代暴露
      - "${BUDDE_BIND_HOST:-127.0.0.1}:8080:8080"
      - "${BUDDE_SHARE_BIND_HOST:-127.0.0.1}:8081:8081"
      - "${BUDDE_SANDBOX_BIND_HOST:-127.0.0.1}:8082:8082"
    volumes:
      - budde_blobs:/var/lib/budde/blobs
      - budde_staging:/var/lib/budde/staging
      - budde_sync:/var/lib/budde/sync
      - budde_imports:/var/lib/budde/imports
    secrets:
      - budde_master_key
    logging:
      driver: json-file
      options:
        max-size: "10m"
        max-file: "3"

volumes:
  pg_data:
  budde_blobs:
  budde_staging:
  budde_sync:
  budde_imports:

secrets:
  budde_master_key:
    file: ./secrets/budde_master_key.txt
```

**三种部署形态路由与隔离速查表**：

| 拓扑形态 | 适用场景 | 公网反向代理暴露端口 | 沙箱隔离轨道 |
| :--- | :--- | :--- | :--- |
| **`Profile A`（Local/Private）** | 个人本机或私网自托管 | 不暴露公网；仅监听 `127.0.0.1:8080/8081/8082`（不同端口构成不同 Origin） | 轨道 B 不透明源（`allow-scripts allow-downloads`，禁 `allow-same-origin`）；多文件动态包需配置本地泛域名如 `*.sandbox.localhost` 升格轨道 A |
| **`Profile B`（Split-Origin Share，生产推荐）** | 工作区仅私网/隧道可达，公开分享与沙箱公网可达 | 公网反代**仅**将 `share.example.com → :8081` 与 `*.sandbox.example.net → :8082` 暴露公网；`:8080` 与 `:9090` 保持内网隔离 | 轨道 A（与主域/分享域无父子关系的泛域名临时随机子域） |
| **`Profile C`（Full Public HTTPS）** | 全部服务公网 HTTPS 可达 | `app.example.com → :8080`、`share.example.com → :8081`、`*.sandbox.example.net → :8082`（`:9090` 永不公网暴露） | 轨道 A 独立泛域名无 Cookie 沙箱源；强制开启 TOTP MFA 与 `BUDDE_TRUSTED_PROXY_CIDRS` |

### 6.3 数据库迁移策略（`pressly/goose/v3`）

1. **内嵌只向前编号迁移（Forward-Only Embedded SQL）**：所有 DDL 位于 `migrations/` 并通过 Go `embed.FS` 编译入二进制，命名规范 `000001_<name>.sql`，统一采用成熟开源库 **`pressly/goose/v3`**（原生支持 `-- +goose StatementBegin/End` PL/pgSQL 触发器块、`-- +goose NO TRANSACTION` 并发建索引及 PostgreSQL 事务顾问锁串行化），不在业务代码中手写迁移框架。
2. **零停机演进与快照版本门禁**：遵循 Expand → Migrate → Contract 三步演进；全量快照清单记录当前 `schema_migration_version`，`budde restore verify/apply` 发现快照版本高于当前程序内嵌最高迁移版本时立即阻断并提示升级，严禁强行降级灌库。

### 6.4 Go 单元测试、集成测试与竞态检测矩阵（`go test -race ./...`）

所有测试在 CI 中必须开启 Go 竞态检测器（`-race`）并通过零泄漏校验：

| 测试层级与命令 | 覆盖核心模块与关键断言 | 目标验证的 PRD / 架构验收项 |
| :--- | :--- | :--- |
| **1. 架构与纯领域单测**<br>`go test -race ./internal/domain/... ./internal/config/...` | `depguard` 无环分层与 `httpshare`/`httpsandbox` 隔离验证；Base62 `sort_order` 中点插入与超 `48B` 再平衡；AST `patch_node`（围栏代码块豁免、同名标题 `AMBIGUOUS_TARGET`、多操作行区间重叠拒收、自底向上零漂移）；`DetectDowngrade` 6 字段对比；`mirror_mapper` 32 层中文路径 `_deep/` 折叠与保留名避让；`lifecycle` 五态非法迁移与 `needs_review` UTC 计算；`ValidateOriginIsolation` 拦截父子域沙箱配置；信封加密 AAD 跨行密文替换失败测试。 | `AV-01`, `AV-03`, `AV-05`, `AC-M1-01/02`, `PRD-03 AC-3`, `PRD-04 AC-02`, `PRD-06 AC-2` |
| **2. PostgreSQL 16 并发与事务集成测试**<br>`go test -race -tags=integration ./internal/app/... ./internal/infra/postgres/...` | 基于临时 PostgreSQL 16 容器执行真实高并发与蓝方反例回归测试：<br>- **成环与跨空间死锁测试**：20 协程并发 `A→B` / `B→A`（断言固定返回 `409 ERR_NODE_CYCLE_DETECTED`）与跨空间双向 `S1↔S2` 移动，验证零死锁、零环路、双空间顾问锁升序生效；<br>- **跨空间全实体迁移 + 并发上传图片 + 源空间物理清除（`MoveNode` + `PurgeSpace`）**：移动含图片、多文件 HTML 产物、`NodeLifecycle`、评论、提案与审批单的子树，同时并发插入新图片触发锁内差集重试，验证延迟复合外键零 `23503`、源空间 `McpToken` 零越权搜出迁出文档、30 天后物理清除源空间后目标空间修订/评论/索引 100% 完好；<br>- **永久清除回归（`PurgeHtmlArtifact` 与 `PurgeNonEmptySpace`）**：永久清除含多版本历史包与引用的 `html_artifact` 节点及含图片/生命周期的非空空间，验证自底向上清除序零 `23503` 且入站 `node_links.target_state = 'purged'`；<br>- **初始阶段删除回归（`DeleteInitialLifecycleStage`）**：删除 `is_initial = TRUE` 阶段并迁移在途/归档/回收站引用，验证先删后升格零 `23505` 且唯一初始阶段不变量保持；<br>- **静默复盘边界回归**：对 `review_mode = 'disabled'` 及 `default_review_days IS NULL` 的活跃节点在 5 分钟后保存正文，验证零 `CHECK` 约束报错且 `lifecycle_version` 未递增；<br>- **防写偏斜与 OCC 并发测试**：20 路并发 `CreateShareLink` 与 1 路 `allow_public_share=false` 竞态验证 `active` 数为 `0`；10 协程并发首建同 `period_key` 仅产生 1 篇节点；两阶段媒体 GC 保护 `R1–R4` 零误删。 | `AV-02`, `AC-M1-01/04`, `PRD-01 AC-2.2/2.3`, `PRD-02 AC-10/12/18`, `PRD-03 AC-6/9.2`, `PRD-04 AC-03/07`, `PRD-05 AC-1.4` |
| **3. 传输层、安全与对抗负向测试**<br>`go test -race -tags=integration ./internal/transport/... ./internal/infra/security/...` | - **认证、MFA、CSRF 与可信代理**：MFA 未完成阻断业务路由、TOTP 同 30s 步长重放拦截、缺 `X-Budde-CSRF` 拒绝写请求、未配置 `BUDDE_TRUSTED_PROXY_CIDRS` 时伪造 `X-Forwarded-For` 无法绕过限流、正确配置后单访客爆破不影响其他访客；<br>- **MCP 安全**：伪造 `Origin`/`Host` 拦截、未授权空间统一 `404`、令牌同步吊销后即刻 `401` 且 SSE `<= 1s` 断开、`rate_limit_tier` 分级限流、活跃公开节点自动转 `AgentProposal`；<br>- **双受众沙箱与分享网关**：私有 `strict_private` 空间通过 `POST /api/v1/nodes/{id}/artifact-session` 获取 `aud=workspace_preview` 预览成功（绝不返 `410`），登出/删节点后立即 `410`；共享沙箱域（轨道 B）绝不签发 `allow-same-origin`；公开分享撤销/改密/关策略后 `<= 1s` 全链路返 `410` + `no-store`；非白名单路由全 `404`；<br>- **SSRF 双栈与 Local FS 逃逸**：IPv4-only 环境访问双栈（AAAA + A）合法目标自动回退 IPv4 成功；Slowloris 慢响应头触发 `ResponseHeaderTimeout` 快速中止；Mock `TTL=0` DNS 重绑定至 `169.254.169.254`、`64:ff9b::169.254.169.254`、`100.64.0.10`、`::ffff:127.0.0.1`、`fe80::1%eth0` 与 `302` 重定向全部拦截；`local_fs` 植入运行期符号链接逃逸 100% 拒绝；<br>- **归档、导出与运维端点**：Zip Slip/Symlink/Zip Bomb 100% 拦截；`age` 全量快照导出与离线 `budde restore verify/apply`（含 `--reset-encrypted-credentials`）端到端通过；`:9090` `/healthz`、`/readyz`、`/metrics` 校验通过且日志零明文凭据。 | `AV-03`, `AV-04`, `AV-05`, `AV-06`, `AC-M1-03`, `AC-M2-02`, `AC-M3-01/02/03`, `AC-M4-01/02/03`, `PRD-06 AC-7` |
| **4. 规模基准压测（Benchmark）**<br>`go test -tags=bench -bench=. ./internal/app/workspace/... ./internal/app/lifecycle/...` | `50,000` 篇中英文混合文档（均长 `3 KiB`）10 并发持续压测：校验全文检索（单一 `node_search_index`）`P50 < 60ms`、`P95 < 150ms`、标题前缀 `P95 < 50ms`、新修订索引可见 `P99 < 1,000ms`；外部 S3 模拟 `60s` 黑洞超时下主写 `P95 <= 150ms` 且增幅 `<= 10%`；`2,000` 条生命周期记录四视图 `P95 <= 120ms` 及 `500` 条单事务阶段迁移 `P95 <= 500ms`。 | `AV-06`, `AV-07`, `PRD-01 AC-4.1`, `PRD-03 AC-9.1` |
