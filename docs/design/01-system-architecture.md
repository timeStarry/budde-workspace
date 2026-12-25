# Budde Workspace 系统架构设计（System Architecture）

| 文档属性 | 内容 |
| :--- | :--- |
| **文档编号** | `DESIGN-01` |
| **文件路径** | `docs/design/01-system-architecture.md` |
| **所属产品** | Budde Workspace（自托管、文档优先、AI-Native 个人知识与协同工作区） |
| **架构层级** | 左移分层（Shift Left）`L0–L2` 开源核心架构（零私有环境耦合） |
| **基线对齐** | `PRD-00`–`PRD-06` 核准需求基线与收敛桌面/移动端工作台布局基线 |
| **文档状态** | 设计基线（Architecture Baseline v1.1 — 已完成红蓝对抗评审收敛） |

---

## 1. 总体架构原则与高层模块化单体设计（High-Level Modular Monolith Architecture）

### 1.1 架构选型动因与核心技术栈

Budde Workspace 面向「单一所有者（Single Owner）+ 多人工智能代理协作者（Multi-Agent Collaborators）+ 受控只读外部访客」的自托管场景，核心运维诉求是**单进程低开销部署、零外部微服务治理负担、强事务一致性与长期零锁定（Zero Lock-In）**。因此，服务端采用**严格分层、边界隔离的模块化单体（Modular Monolith）**架构，由单一 Go 二进制文件承载主工作区 HTTP API、原生流式 HTTP 模型上下文协议（Model Context Protocol, MCP）服务端、只读公开分享网关（Public Share Gateway）、独立 HTML 产物沙箱分发端点以及内嵌后台异步工作器（Async Workers），并支持通过配置标志按需拆分运行不同入口监听器以适配 `Profile A / B / C` 部署形态。

| 架构层次 | 权威技术选型 | 关键选型依据与边界约束 |
| :--- | :--- | :--- |
| **后端运行时** | **Go 1.24+**（标准 `net/http` + 轻量路由 + 强类型领域包） | 编译为单一静态二进制，空闲常驻内存低（`<= 80 MiB`），原生态并发模型适合服务器推送事件（Server-Sent Events, SSE）长连接扇出、异步同步/发布工作器及 Go 1.24 原生 `os.Root`（`os.OpenRoot`）根受限本地文件访问。注：`Full Snapshot` 逻辑一致备份与离线恢复额外依赖同主版本运行时工具 `pg_dump` / `pg_restore`（`postgresql16-client`）与 `zstd`（标准容器镜像默认预装，裸机部署启用快照时由启动与 `/readyz` 探针显式校验）。 |
| **主数据存储与检索** | **PostgreSQL 16+**（`pgx/v5` 连接池 + `pg_trgm` + `GIN`） | 提供完整原子性、一致性、隔离性、持久性（ACID）事务、事务级顾问锁（`pg_advisory_xact_lock`）、`UNIQUE NULLS NOT DISTINCT`、`REPEATABLE READ` 逻辑一致性快照以及无需外部检索集群即可达标（`50k` 文档 `P95 < 150ms`）的中英文混合全文检索。 |
| **对象与资产存储** | **内容寻址存储（Content-Addressable Storage, CAS）Blob 池**（本地文件系统或 S3 兼容对象存储） | 按空间逻辑隔离（`blobs/{space_id}/{sha256}/{asset_id}`），结合 `assets`（逻辑实体 `MediaBlob`）与两阶段延迟垃圾回收（Garbage Collection, GC）保护集合 **`R1–R5`**（完整覆盖公开分享固定版本锁定与在途导出/快照作业锁），支撑不可变 HTML 产物包与零重复存储。 |
| **前端应用** | **React 19 + TypeScript + Vite SPA / 渐进式网页应用（Progressive Web App, PWA）** | 嵌入或静态托管；双模编辑器内核（ProseMirror / Tiptap + CodeMirror 6）驱动 `编辑 \| 分栏 \| 源码`（`Edit \| Split \| Source`）三视图无损 Markdown 编辑；语义 CSS 令牌支持浅/深及多主题平滑扩展。 |
| **实时通知通道** | **服务器推送事件（Server-Sent Events, SSE）** + 浏览器 `BroadcastChannel` | 单所有者多端协同不引入多人实时协同编辑（CRDT / OT），写路径全部经由 HTTP/MCP 乐观并发控制（Optimistic Concurrency Control, OCC）提交，下行变更通知收敛为轻量单向 SSE + 同浏览器广播，天然兼容反向代理与 HTTP/2。 |

### 1.2 系统高层容器架构图

```mermaid
flowchart TD
    subgraph Clients["外部客户端与访客接入"]
        Web["工作区 Web SPA / PWA (桌面收敛布局 / 移动端 PWA)"]
        Agent["外部 AI 代理 (MCP Client)"]
        Guest["只读公开访客浏览器"]
        ExtHook["外部 Webhook / CMS 接收端"]
    end

    subgraph Edge["边缘接入层 (Deployment Overlay: 反向代理 / TLS 终止)"]
        Proxy["反向代理与多源路由隔离 (Profile A / B / C)"]
    end

    subgraph Monolith["Budde Workspace 模块化单体进程 (Single Go Binary)"]
        subgraph Listeners["独立 HTTP 处理栈与中间件边界"]
            AppHTTP["Workspace API + SPA + SSE (/api/v1/*, /w/*)"]
            MCPHTTP["Streamable HTTP MCP Server (/mcp)"]
            ShareHTTP["Isolated Read-Only Share Gateway (/s/*, /internal-signed-assets/*)"]
            SandboxHTTP["No-Cookie HTML Sandbox Handler (/a/*)"]
            OpsHTTP["Observability Endpoint (/healthz, /readyz, /metrics)"]
        end

        subgraph Core["应用用例与领域层 (10 Bounded Contexts)"]
            AppLayer["Application UseCases + EgressPolicyGuard + OCC Guard"]
            DomainLayer["Domain Models, State Machines, AST/Diff, Crypto"]
        end

        subgraph Async["内嵌异步子系统 (非阻塞主写路径)"]
            Broker["Realtime Event Broker (SSE Fanout)"]
            SearchW["Async Search Indexer"]
            PubW["Async Publish Worker (SSRF-Safe Dialer)"]
            SyncW["Async Storage Sync Worker (Outbox / Reconcile / Snapshot)"]
            GCW["Media & Token GC / Lease Reaper"]
        end
    end

    subgraph Data["持久化与外部存储 (SSOT & SPI)"]
        PG[("PostgreSQL 16+ (主库 / FTS / Outbox / 队列 / 审计)")]
        Blob[("Content-Addressable Blob Store (Local FS / S3)")]
        ExtStore[("外部同步目标 (S3-Compatible / Local FS 白名单目录)")]
    end

    Web --> Proxy
    Agent --> Proxy
    Guest --> Proxy

    Proxy -->|"App Origin"| AppHTTP
    Proxy -->|"App Origin (/mcp)"| MCPHTTP
    Proxy -->|"Share Origin"| ShareHTTP
    Proxy -->|"Sandbox Origin (No-Cookie)"| SandboxHTTP

    AppHTTP --> AppLayer
    MCPHTTP --> AppLayer
    ShareHTTP --> AppLayer
    SandboxHTTP --> AppLayer

    AppLayer --> DomainLayer
    AppLayer --> PG
    AppLayer --> Blob
    AppLayer --> Broker
    Broker -. "SSE Push" .-> AppHTTP

    PG -. "Outbox / Jobs / Events" .-> SearchW
    PG -. "Publish Queue" .-> PubW
    PG -. "Sync Outbox & Leases" .-> SyncW
    PG -. "GC & Lease Scan" .-> GCW

    SearchW --> PG
    PubW -->|"DialContext SSRF-Safe HTTPS + HMAC"| ExtHook
    PubW --> PG
    SyncW --> Blob
    SyncW -->|"Storage Sync SPI"| ExtStore
    GCW --> PG
    GCW --> Blob
```

### 1.3 严格无环四层架构与模块依赖规范

模块化单体内部强制执行**单向无环四层依赖（Strictly Acyclic Layered Architecture）**，所有内层模块严禁反向导入外层实现，基础设施通过领域/应用层定义的 Go 接口（Dependency Inversion）注入：

```mermaid
flowchart TD
    T["Transport Layer (internal/transport/*: HTTP / MCP / Share / Sandbox / Ops)"]
    A["Application / UseCase Layer (internal/service/* + internal/worker/*: 事务编排 / EgressPolicyGuard / 幂等协调 / 异步工作器)"]
    D["Domain Layer (internal/domain/*: 纯领域实体 / 状态机不变量 / Base62 分数索引 / AST 与 Diff / 安全原语 / 错误语义)"]
    I["Infrastructure Layer (internal/db + internal/config + Blob CAS / Sync SPI / 信封加密 / SSE Hub)"]

    T --> A
    A --> D
    I -. "implements Domain/Service Ports" .-> D
    I -. "implements Repositories & SPI" .-> A
    T -. "Wire-up only in cmd/budde (Composition Root)" .-> I
```

#### Go 仓库物理目录与模块隔离规则（与 `DESIGN-05` 统一物理包基线）

为杜绝架构设计与后端工程实现出现两套包结构，`DESIGN-01` 与 `DESIGN-05` 统一采用以下唯一物理目录树（四层逻辑架构与 Go 物理包严格 1:1 映射）：

```text
cmd/
  budde/                    # 唯一组合根 (Composition Root): 依赖注入、多监听器启动、CLI (serve / migrate / user / keys / restore / search / gc)
migrations/                 # embed.FS 内嵌只向前编号 SQL 迁移脚本 (pressly/goose/v3)
api/
  openapi.yaml              # M1 唯一权威 REST API 契约 (OpenAPI 3.1)
internal/
  config/                   # 环境变量/YAML 配置加载、Profile A/B/C 校验、域名无父子关系断言、CIDR/本地根白名单
  domain/                   # [Domain Layer] 纯领域层: 零数据库、零 net/http、零外部 SDK 依赖
    errs/                   # 全局统一标准错误码 (ERR_*) 与 1:1 HTTP/MCP 状态码映射
    id/                     # 单调 ULID 与 12 位 CSPRNG Base62 短码生成器
    fracindex/              # Base62 分数索引 (sort_order) 与局部再平衡算法
    search/                 # 纯 Go CJK Unigram+Bigram + ASCII/CamelCase/snake_case 分词器 (CGO_ENABLED=0, 0 MiB 词典)
    identity/               # Owner 账户、可选 MFA TOTP、会话声明、Scoped McpToken 能力模型
    space/                  # SpaceEgressPolicy、6 项跨空间降级判定
    node/                   # Node 递归树、GFM AST、[[ULID]] 提取、确定性章节 Patch
    revision/               # NodeRevision 只追加语义、OCC 冲突、行级 Unified Diff
    lifecycle/              # ItemType / LifecycleStage / NodeLifecycle (1:0..1) 状态机与复盘计算 (entry_presentation 仅驻留 L1)
    collab/                 # AgentActivity、AgentProposal、PendingEgressApproval、InlineComment
    egress/                 # PublicShare、PublishTarget、ExternalPublication 正交双状态机、EgressPolicyGuard 纯规则
    portability/            # Readable Mirror 规范路径折叠 (_deep/)、Portable Bundle v1.0
  app/                      # [Application / UseCase Layer] 事务编排、顾问锁协调、NodeMutationHooks 解耦、Outbox 写入
    auth/                   # Owner 首次初始化 (/setup) / 登录 / 可选 MFA / Scoped McpToken / security_audit_logs
    workspace/              # Space CRUD、egress_policy FOR UPDATE 级联、递归树、MoveNode、PurgeNode/PurgeSpace、检索
    editor/                 # OCC expected_revision 写入、只追加 NodeRevision、MediaBlob 秒传、HTML 产物暂存与沙箱会话
    lifecycle/              # 1:0..1 纳入/迁移/批量归档/阶段配置原子迁移用例 (M2)
    mcp/                    # Streamable HTTP MCP 工具用例、AgentProposal、审批单防 TOCTOU、Agent Inbox (M2/M3)
    sharing/                # PublicShare 生命周期、退役别名、密码门禁、render_token 实时核验 (M3)
    publishing/             # PublishTarget 注册、异步发布入队、签名资产端点核验 (M3)
    syncing/                # SyncTarget 管理、四步探测、Outbox 裁剪降级、对账与快照 (M4)
    portability/            # Dry-Run 预检器、分片幂等导入、可重入撤回与流式导出 (M4)
    worker/                 # 基于 PostgreSQL 队列/租约的后台异步工作器
  infra/                    # [Infrastructure Layer] 实现 app/domain 定义的 Port 接口
    postgres/               # pgx/v5 连接池 (M1 单池; M3/M4 拆 70/30 双池) + 独立非池化 LISTEN + goose 迁移器 + SQL 仓储
    blobstore/              # CAS Blob 存储驱动 (Local FS / S3) 与 R1-R5 两阶段 GC 锁注册
    security/               # Argon2id、TOTP、信封加密 (AES-256-GCM + AAD)、HMAC-SHA256、SSRF NewSSRFSafeTransport
    realtime/               # SSE Broker (tx_xid 提交安全高水位 + EventBroker 抽象)
    syncspi/                # Storage Sync SPI (s3_compatible / local_fs os.OpenRoot)
    observability/          # 脱敏 log/slog、Prometheus 指标、/healthz & /readyz
  transport/                # [Transport Layer] 严禁包含业务规则，各子包互不依赖
    httpapp/                # 工作区主 HTTP 服务: /api/v1/*、SPA、SSE (/api/v1/events/stream)、双重 CSRF
    httpmcp/                # Streamable HTTP MCP 服务端 (/mcp) + Host/Origin 防 DNS 重绑定 (M2)
    httpshare/              # 严格白名单只读分享网关 (/s/*, /internal-signed-assets/*) (M3)
    httpsandbox/            # 无 Cookie HTML 产物沙箱源 (/a/*) + 强制安全响应头与双受众核验
    httpops/                # 内部可观测性路由 (/healthz, /readyz, /metrics) (M3/M4 独立监听; M1 在 :8080/:8082 提供 /healthz)
pkg/                        # 仅存放无内部状态的开放包规范定义 (如 Portable Workspace Bundle manifest schema)
```

> **无环依赖静态门禁**：在持续集成（CI）中通过 `internal/arch_test.go`（AST import 扫描）与 `golangci-lint` 强制断言：`internal/domain/...` 禁止导入 `internal/app`、`internal/infra`、`internal/transport`、`net/http` 与 `github.com/jackc/pgx`；`internal/app/...` 禁止导入 `internal/transport/...`；`internal/transport/httpshare` 与 `internal/transport/httpsandbox` 严禁导入 `internal/transport/httpapp`，从编译/测试期根除路由越界。

### 1.5 M1 垂直切片与分阶段落地策略（精简起步，不削弱安全）

为避免首期工程面失控，M1 严格聚焦 `PRD-01` + `PRD-02`：仅执行 `migrations/000001_m1_core.sql`，`internal/app/workspace` 通过 `NodeMutationHooks`（`OnNodeMoved` / `OnNodePurged`）解耦 M2–M4 表；后端采用 Go 1.24 `http.ServeMux`、`pressly/goose/v3`、单一 `pgxpool`、纯 Go CJK Unigram+Bigram 分词、`App (:8080)` + `Sandbox (:8082)`（含 `/healthz`）；将 TOTP MFA、`:8081` 分享网关、`:9090` Ops 端口、70/30 双连接池、`tx_xid` 高阶 SSE 与 Workbox `CacheFirst` 媒体缓存桶按里程碑演进至 M2–M4。

### 1.4 前端 SPA/PWA 架构与收敛工作台几何映射

前端作为独立解耦的单页应用（Single-Page Application, SPA）与渐进式网页应用（PWA）消费 `/api/v1/*` 与 `/api/v1/events/stream`，所有视觉表面严格绑定精密日光语义 CSS 令牌（基于 `light-dark(...)` 的表面层级、四级文字墨色与单一品牌强调色，零硬编码色值，原生兼容浅色/深色与未来多主题切换），并严格遵守 `DESIGN-03` 规定的**桌面端固定垂直外框（Chrome）硬上限 `<= 104px`（`40 + 38 + 26`）**与收敛几何规范：

| 布局区域 | 收敛几何尺寸 | 所属前端状态切片与数据流向 |
| :--- | :--- | :--- |
| **左右对称停靠导轨（Left / Right Dock Rails）** | 两侧均固定 `42px` 宽（常驻） | **职责分工收敛说明**（相对 `PRD-00 §5.2` 早期草案，统一对齐已核准原型与 `DESIGN-02/03/06`）：**左导轨**承载跨空间与全局视图——文档目录树开关、开始（Home）、**全局动态与审阅（Agent Inbox，跨空间未读角标由 SSE 实时驱动）**、推进管理（受 `Space.enabled_modules.lifecycle` 门控）、外观切换与工作台设置（含回收站/分享管理中心）；**右导轨**按需切换当前文档专属检视页签——大纲、**当前文档批注与 Agent 审阅上下文**、修订历史、分享与发布、属性与反链、多文件 HTML 产物文件树。 |
| **顶部多文档标签栏（Multi-Document Tab Bar）** | 固定 `40px` 高（常驻） | 设备本地持久化于 `localStorage`（上限 `24` 常驻标签 + 唯一预览槽位 + `⌥⇧T` 恢复）；支持跨空间语义色点、`is_dirty` 圆点、`has_conflict` 警示与 `⌘K` 全局检索触发片。 |
| **单空间递归文档树（Focused Space Tree）** | 默认 `248px` 宽（可调 `200px–360px`，可折叠） | 顶部单空间选择器 `[Space ▾]`（`38px` 头与中区文档栏齐平）；主体纯递归文档树（`parent_id` 无限嵌套、`MAX_TREE_DEPTH = 32`、零纯文件夹容器、单空间 `> 1,000` 节点自动切换懒加载 + 虚拟滚动、6 层视觉缩进封顶 + 「聚焦此子树」）。 |
| **紧凑文档工具栏（Compact Doc Bar）** | 固定 `38px` 高 | 左侧祖先面包屑 + 收藏 + 条件内嵌 `24px` 生命周期胶囊；中区格式快捷按钮（`< 960px` 自动收拢）与视图模式分段控件（Markdown 为 `编辑 \| 分栏 \| 源码` / `Edit \| Split \| Source`；HTML 产物基线为 `Preview \| Source`，**单文件 `.html` 在主画布 `>= 960px` 宽屏下支持展开 `Preview \| Split \| Source`**）；右区修订号、保存态与分享/发布快捷入口。 |
| **条件文档内生命周期呈现** | 固定 Chrome 额外开销 **`0px`**（纯文档零 DOM 渲染） | 严格维持桌面固定外框 `<= 104px`（严禁在 `38px` 顶栏下叠加第二层常驻条）：仅当 `Space.enabled_modules.lifecycle == true` 且当前节点挂载 `NodeLifecycle` 时，在 `38px` 顶栏左区嵌入 `24px` 状态胶囊，并可选在**可滚动正文头（`.doc-header` 内部）**展开 `34px` 内联推进摘要条随正文滚动；纯文档 DOM 节点数严格为 `0`。 |
| **按需右侧检视面板（Right Inspector Panel）** | v1 固定 `288px` 宽（**默认关闭**，不设右侧调宽手柄） | 按需展开承载当前文档的大纲、行内批注与 Agent 审阅、反向链接、修订历史、分享/发布控制（无可用发布目标时整块隐藏外部发布区）、可选生命周期详细属性与多文件产物只读文件浏览器。 |
| **底部状态栏（Bottom Status Bar）** | 固定 `26px` 高（常驻） | 展示存储同步健康指示（点击展开同步摘要）、MCP 启用标识、空间出站策略徽标、`Rev #N · Saved` 与 SSE 连接态及字数统计。 |
| **移动端 PWA 适配（`<= 768px`）** | `44px` 顶栏 + `44px` 文档栏 + 底部 `52px`（+ `safe-area-inset-bottom`）4-Tab 导航栏 + 全高模态抽屉 | 严格对齐 `DESIGN-03 §6.2` 4-Tab 底部导航槽位：**开始（Home） / 书库（当前文档，再次点击展开左侧目录树抽屉） / 动态（Agent Inbox，带未读角标） / 推进（`enabled_modules.lifecycle == true` 时显示，否则确定性回退为「设置」保持 4 槽均衡）**；左右面板转为全高互斥覆层抽屉（`--z-mobile-nav: 30 < --z-backdrop: 35 < 40/45`），软键盘展开时自动隐藏底栏；离线未提交草稿按 `(user_id, space_id, node_id)` 隔离暂存 `IndexedDB`（M2/M4 启用），登出或 `401` 强制清空，且支持 `strict_private` 空间开启 `disable_offline_local_drafts = true` 禁止落盘。 |

---

## 2. 有界上下文与单一事实来源（Bounded Contexts & SSOT Ownership）

### 2.1 十大有界上下文协作拓扑

```mermaid
flowchart LR
    ID["1. Identity & Auth"]
    SP["2. Space & Egress Policy"]
    ND["3. Node, Tree & Link Core"]
    RV["4. Revision, Media & OCC"]
    LC["5. Lifecycle (1:0..1)"]
    AI["6. MCP & Agent Activity"]
    SH["7. Public Share Gateway"]
    PB["8. Publish Target SPI"]
    SY["9. Storage Sync Worker"]
    PO["10. Portable Bundle I/O"]

    ID -->|"Owner Session / Scoped McpToken"| SP
    ID -->|"Token Capability Matrix"| AI
    SP -->|"EgressPolicyGuard + Trust Domain"| ND
    SP -->|"EgressPolicyGuard"| SH
    SP -->|"EgressPolicyGuard"| PB
    SP -->|"lifecycle_enabled"| LC
    ND -->|"Immutable ULID + Tree Lock"| RV
    ND -->|"1:0..1 node_id FK"| LC
    RV -->|"OCC expected_revision + R1-R5 GC"| AI
    RV -->|"MediaBlob & ArtifactBundle"| SH
    RV -->|"Signed Assets & Snapshot"| PB
    ND -->|"Transactional Outbox"| SY
    RV -->|"Transactional Outbox + R4 Lock"| SY
    LC -->|"Orthogonal State Projection"| SY
    ND -->|"Tree & Slug Rules"| PO
    RV -->|"Revision & Media CAS + R4 Lock"| PO
    LC -->|"Space-Scoped Schema"| PO
```

### 2.2 有界上下文职责与 SSOT 所有权矩阵（含 PRD 逻辑实体 → `DESIGN-05` 物理表唯一映射）

每个有界上下文对其拥有的 PostgreSQL 表与存储前缀具备**唯一写入所有权**；其他上下文只能通过本上下文暴露的应用服务或只读投影接口访问，严禁跨上下文直接执行写 SQL。下表同时确立全仓库**唯一物理表名基线**（严格对齐 `DESIGN-05` DDL，并标明对应 PRD 逻辑实体名，彻底消除双套命名漂移）：

| 序号 | 有界上下文 | 核心职责与领域边界 | 单一事实来源（`DESIGN-05` 唯一物理表 / 存储 ← PRD 逻辑实体） | 跨上下文协同契约 |
| :---: | :--- | :--- | :--- | :--- |
| **1** | **Identity** | 单所有者账号初始化、密码（`Argon2id`）、会话生命周期、`McpToken` 签发/前缀展示/即时吊销/宽限期轮换、安全审计日志（**v1 必选**），以及按需启用的 TOTP 多因素认证（M3 可选）。 | `users`、`owner_sessions`（无状态 HMAC CSRF，无 `csrf_secret_enc`）、`mcp_tokens`、`mcp_sessions`、`security_audit_logs`；可选 MFA 表：`owner_mfa_totp`、`owner_recovery_codes` | 向上层 Transport 输出 `Principal`（区分 `OwnerSession` 与 `McpTokenPrincipal`）；空间软删除时接收 `Space` 上下文回调，事务外立即剥离令牌空间授权并终止关联 SSE。 |
| **2** | **Space / Egress** | 顶层信任域 CRUD、排序、归档（含安全止损豁免）、30 天两阶段安全软删、`egress_policy` 与 `policy_version` 乐观锁、`EgressPolicyGuard` 统一裁决。 | `spaces`（← `Space` + `SpaceEgressPolicy`） | 对全系统暴露唯一的 `EgressPolicyGuard` 与 `LockSpaceForUpdate(tx, spaceID)` 原语；策略收紧时协调 `Share Gateway`（`suspend`/`revoke_all`）与 `Publish SPI`（中止在途任务、置 `policy_detached`）。 |
| **3** | **Node / Tree / Link** | 不可变 `ULID` 节点（`markdown` / `html_artifact`，零生命周期列）、纯递归 `parent_id` 树（`MAX_TREE_DEPTH = 32`、Base62 `sort_order`、局部再平衡、防环顾问锁）、两阶段跨空间移动编排、软删除/回收站/永久清除、`[[ULID]]` AST 双链提取、PostgreSQL 单一全文检索索引投影。 | `nodes`、`node_links`、`node_search_index`（唯一全文检索投影表，禁止在 `nodes` 重复建 GIN）、`workspace_events`（含 `tx_xid xid8` 提交安全水位）、`worker_checkpoints`（异步索引器持久化水位） | 节点拓扑与跨空间移动时作为事务协调器，先在事务外预复制目标空间缺失对象，再在双空间升序顾问锁短事务内经 `NodeMutationHooks` 协调各子域元数据原子迁移，并向 `Sync` 上下文写入 `sync_outbox_events`。 |
| **4** | **Revision / OCC & Media** | 只追加不可变 `NodeRevision` 历史（无冗余 `space_id`）、`expected_revision` 强制乐观锁、行级 Unified Diff、非破坏性回滚；空间隔离 `MediaBlob`（`UNIQUE(space_id, sha256) WHERE gc_state <> 'deleting'`）、`node_asset_refs`、`html_artifact_bundles`、`artifact_file_entries`、`artifact_staging_uploads`、`pending_blob_deletions`、两阶段延迟 GC（受 **`R1–R5`** 完整保护集合约束）。 | `node_revisions`、`media_blobs`、`node_asset_refs`、`html_artifact_bundles`、`artifact_file_entries`、`artifact_staging_uploads`、`pending_blob_deletions`、对象存储 `blobs/{space_id}/{sha256}/{blob_id}` | 唯一允许递增 `nodes.current_revision` 的写通道；向 `Sync` 与 `Portable Bundle` 暴露 **`R4`** 作业 GC 保护锁注册接口，向 `Share Gateway` / `Sandbox` 暴露单节点与产物清单归属核验接口。 |
| **5** | **Lifecycle (`1:0..1`)** | 空间级可逆模块开关下的正交生命周期：`ItemType` 与专属 `LifecycleStage` 配置与原子阶段迁移、五态状态机（`pool/active/paused/done/archived`）、复盘周期计算（`next_review_due_at`）、Pool/Active/Board/Archive 四视图、轻量卡片 `entry_presentation`（仅驻留 L1）与原位展开、24h 可撤回批量归档。 | `item_types`、`lifecycle_stages`、`node_lifecycles`、`lifecycle_batches`、`lifecycle_events` | 严格 `1:0..1` 共享主键 `node_id`；通过 PostgreSQL 复合外键强制 `(space_id, item_type_id, stage_id)` 同域合法；独立维护 `lifecycle_version` OCC，与正文 `current_revision` 互不阻塞。 |
| **6** | **MCP / Activity** | Streamable HTTP `/mcp` 协议适配、18 个语义化工具编排、AST 围栏豁免 `patch_node`、无竞态 `periodic_append`、分级写入（活跃公开节点强制进入 `AgentProposal`）、高敏外发 `PendingEgressApproval`、**左侧全局 Agent Inbox 与右侧当前文档审阅上下文**、防夹心折叠、`InlineComment`、24h 幂等表与 `McpAuditLog`。 | `agent_activities`、`agent_proposals`、`pending_egress_approvals`、`inline_comments`、`mcp_audit_logs`、`mcp_idempotency_keys`、`node_period_bindings`、`node_append_dedupe` | 所有内容写入必须经由 `Revision / OCC` 上下文执行，绝不绕过 `expected_revision`；所有外发请求必须经由 `Space / Egress` 的 `EgressPolicyGuard` 校验；仅以只读方式查询其他上下文。 |
| **7** | **Share Gateway** | 独立只读公开分享链接管理（v1 严格 `single_node + live`、12 位 CSPRNG Base62 `short_code`、`token_hash`、可选 `custom_slug`、90 天退役别名 `retired_share_slugs`）、`Argon2id` 密码门禁与防爆破、`__Secure-` Host-Only Cookie（非 HTTPS 降级移除前缀与 `Secure`）、双链确定性脱敏、双受众 HTML 产物 `render_token` 实时回查与即时 `HTTP 410 Gone`。 | `public_shares`、`retired_share_slugs` | 每次公开请求实时联查 `spaces(status, egress_policy)` 与 `nodes(deleted_at, space_id)`；数据库层以部分唯一索引 `UNIQUE(node_id) WHERE status = 'active'` 强制 v1 单节点单主链；受 `R3` 媒体 GC 保护根锁定。 |
| **8** | **Publish Target SPI** | 声明式外部 Webhook/HTTP 目标注册、加密密钥存储、标准出站 JSON 契约（Markdown / HTML Artifact / Unpublish）、`HMAC-SHA256` 签名、短时签名资产端点校验、`ExternalPublication` 正交双状态（`remote_state` × `delivery_state`）、租约式异步投递队列与 `PublishDeliveryLog`（90 天或至少 50 条并集保留）。 | `publish_targets`、`external_publications`、`publish_delivery_logs` | 投递前与每次重试前实时复核 `EgressPolicyGuard` 与节点存活态（归档空间豁免 `unpublish` 应急下线）；通过独立实例化的拨号期 SSRF 安全传输层发送请求；所有外发失败均不阻塞主库写入。 |
| **9** | **Storage Sync Worker** | 存储与同步驱动 SPI（`s3_compatible`、`local_fs` Go 1.24 `os.OpenRoot` 根受限句柄）、`SyncOutboxEvent` 去抖聚合与有界裁剪降级、Per-Target 互斥租约、`Readable Mirror` 规范叶/分支映射与超长路径折叠、ETag/`x-amz-meta-budde-sha256` 定时对账、`Full Snapshot`（PG `REPEATABLE READ` + 开放标准 `age` 公钥代际 CAS + GFS 安全 GC）与离线 `budde restore` CLI。 | `sync_targets`、`sync_runs`、`sync_remote_states`、`sync_outbox_events`、`sync_error_logs`、`sync_leases` | 严格 v1 单向导出（`one_way_export`），永不反向改写主库；快照期间向 `Revision/Media` 登记 **`R4`** 作业 GC 保护锁；Outbox 与主业务同事务写入但不等待同步完成。 |
| **10** | **Portable Bundle I/O** | 开放可移植工作区包（Portable Workspace Bundle v1.0）异步受配额 Zip 导出（并发上限 2、10 GiB 暂存配额、**`R4`** 锁）；通用导入流程（`portable_bundle` + `markdown_folder`）、强制零副作用 `Dry-Run` 预检、恶意归档防穿越/防 Zip Bomb、分片幂等提交与 4 类冲突全覆盖的可重入一键批次撤回。 | `import_plans`、`import_batches`、`import_batch_items`、`import_source_mappings`、`export_jobs` | 外部迁移源标识隔离存储在 `L2` 表 `import_source_mappings`，严禁污染 `L0` `nodes` 表；新建空间强制重置 `allow_public_share = false`；HTML Artifact 导入强制锁定 `csp_profile = "strict_offline"`。 |

### 2.3 跨上下文关键并发控制与原子事务规范

1. **树拓扑确定性命名空间顾问锁（防成环与死锁，锁键计算唯一归属 Go 侧）**：
   - 全局注册整型锁命名空间常量 `LOCK_NS_SPACE_TREE = 0x42554401`（`int4` = `1112884225`）。
   - **唯一锁键计算归属**：统一在 Go 应用层对 `space_id` 计算确定性 32 位哈希 **`k = int32(fnv32a(space_id))`** 并完成排序后作为参数传给 SQL（严禁混用 PostgreSQL `hashtext()` 与 Go 哈希导致两套锁键分叉，同时省去额外查库往返）。
   - 同空间树变更（建节点、移动、重排、`reparent_children`、恢复）统一调用 `pg_advisory_xact_lock(1112884225, k)`，并在锁内通过递归公用表表达式（Common Table Expression, CTE）校验祖先链无环且总深度 `<= 32`，同期精确回写受影响父节点的 `has_children`。
   - 跨空间移动涉及源空间 `S_src` 与目标空间 `S_dst` 时，严格按整型升序 `min(k1, k2)` → `max(k1, k2)` 加双锁（`k1 == k2` 仅加一次），从数学上消除双向跨空间并发移动死锁。
2. **两阶段跨空间移动协议（严禁在持锁事务内执行对象存储网络 I/O）**：
   - **阶段 1（事务外只读扫描与幂等预复制）**：在获取任何顾问锁与开启写事务之前，只读扫描活跃子树 `S_active` 关联的全部当前/历史 `asset_refs` 与 `artifact_file_entries` 涉及的去重媒体集合 `S_blobs`；对目标空间尚未存在的 `sha256` 对象，在**锁外**执行对象存储预复制（S3 `CopyObject` 或本地原子复制）至目标空间独立键 `blobs/{target_space_id}/{sha256}/{new_asset_id}`。此举彻底避免大子树远端 S3 复制阻塞双空间树写操作或触发在线池 `statement_timeout = 15s` 引发雪崩。
   - **阶段 2（双空间升序顾问锁内的毫秒级纯数据库原子事务）**：按升序获取双空间顾问锁并按 `ORDER BY id FOR UPDATE` 锁定双 `spaces` 行 → 校验活跃子树 `S_active` 无环、总深度 `<= 32` 与出站降级/分享/生命周期迁移确认标志 → **并发新增资产差集复核**：核对锁内实时媒体集合是否因并发上传多出未预复制的 `sha256`，若存在差集则立即回滚事务、在锁外补复制差集并重试（上限 `3` 次）→ 纯数据库元数据原子迁移：更新 `nodes.space_id`、`parent_id`/`sort_order`/`slug` 与新旧父 `has_children`，幂等登记/复活目标空间 `media_blobs` 并重绑 `node_asset_refs`、`html_artifact_bundles`、`artifact_file_entries`（`node_revisions` 无冗余 `space_id`，零原地改写），同步更新 `node_search_index.space_id`、`node_links.source_space_id`、`agent_activities.space_id`、`inline_comments.space_id`，解绑 `node_period_bindings`，作废旧空间 `pending` 态 `agent_proposals` 与 `pending_egress_approvals`，按 `lifecycle_migration` 策略更新或卸载 `node_lifecycles`，**无条件原子吊销** `S_active` 全部分享 `public_shares`（`revoke_reason = 'node_moved_space'`），同步 `external_publications.space_id` 并中止不合规在途 `pending` 发布，写入源空间子树 `delete` + 目标空间子树 `upsert` 双 `sync_outbox_events` 与 `workspace_events`。若事务回滚，锁外预复制的未落库临时对象由延迟媒体 GC 安全清扫。
3. **空间出站策略与建链防写偏斜（Write Skew Prevention）**：
   - 所有将 `share_links.status` 置为 `active` 的操作（新建、恢复、批量恢复、MCP 审批执行）与 `PATCH /spaces/{id}/egress-policy`，均在事务首行执行 `SELECT id, status, policy_version, egress_policy FROM spaces WHERE id = $1 FOR UPDATE`，并要求策略更新携带 `expected_policy_version`，彻底消除 PostgreSQL `READ COMMITTED` 下并发建链与关闭策略并存留下的幽灵活跃链接。
4. **周期追加无竞态首建与零污染去重**：
   - 依赖 PostgreSQL 16 原生 `UNIQUE NULLS NOT DISTINCT (space_id, parent_id, period_key)` 约束于 `node_period_bindings` 表，配合 `INSERT ... ON CONFLICT DO NOTHING` 选出唯一周期节点，再对其施加 `SELECT ... FOR UPDATE` 节点行锁，查重 `node_append_dedupe(node_id, dedupe_key)` 并原子追加修订，零双建、零正文注释污染。

### 2.4 跨模块统一错误语义映射（严格 `1 错误码 : 1 HTTP 状态码`）

所有内部领域错误均收敛为 `internal/domain/errcode` 定义的规范错误码，由传输层统一映射为唯一 HTTP JSON 信封或 MCP `isError: true` 结构化错误，**严禁同一错误码对应多个摇摆 HTTP 状态码或使用未注册别名**：

| 规范错误码 | 唯一 HTTP 状态码 | 触发上下文与典型场景 |
| :--- | :---: | :--- |
| `ERR_UNAUTHORIZED` | `401` | 会话失效、URL 查询参数违规传令牌或 `Mcp-Session-Id` 与 `token_id` 不匹配。 |
| `ERR_TOKEN_REVOKED` | `401` | `McpToken` 已被吊销或过期（吊销后 `<= 100ms` 生效）。 |
| `ERR_TOKEN_SCOPE_DENIED` | `403` | 令牌具备目标空间 `read` 权限但缺少所需写/生命周期/外发能力，或受限令牌尝试访问控制面/全局 SSE。 |
| `ERR_SPACE_EGRESS_FORBIDDEN` | `403` | 违反 `Space.egress_policy`（`details.reason` 细分为 `public_share_disabled`、`subtree_share_disabled`、`raw_download_disabled`、`space_archived_readonly`）。 |
| `ERR_PUBLISH_TARGET_NOT_ALLOWED` | `403` | 目标 `target_id` 不在空间 `allowed_publish_targets` 白名单内或发布目标已禁用/软删除。 |
| `ERR_SPACE_MODULE_DISABLED` | `403` | 目标空间 `enabled_modules.lifecycle == false` 时发起生命周期写/视图请求。 |
| `ERR_SPACE_ARCHIVED_READONLY` | `403` | 对 `archived` 空间执行内容或生命周期写操作（安全止损收紧与吊销分享除外）。 |
| `ERR_SYNC_ENDPOINT_FORBIDDEN` | `403` | 同步/出站目标命中拨号期服务端请求伪造（Server-Side Request Forgery, SSRF）默认阻断网段或 `local_fs` 路径越出白名单根。 |
| `ERR_NOT_FOUND` | `404` | 资源不存在，或受限 MCP/API 令牌请求未获授 `read` 权限的空间/节点（防存在性侧信道枚举）。 |
| `ERR_REVISION_CONFLICT` | `409` | `expected_revision` / `expected_lifecycle_revision` / `expected_policy_version` 落后于服务端当前版本。 |
| `ERR_NODE_CYCLE_DETECTED` | `409` | 节点移动导致自引用或祖先移入自身后代拓扑成环（全局唯一 `409 Conflict`，对齐 `PRD-00 §4.6` 与 `AC-M1-01`）。 |
| `ERR_ACTIVE_SHARES_EXIST` / `ERR_ACTIVE_PUBLICATIONS_EXIST` | `409` | 收紧空间策略或跨空间移动涉及活跃分享/在途或线上发布且未携带显式级联确认。 |
| `ERR_CROSS_SPACE_EGRESS_DOWNGRADE` | `409` | 跨空间移动放宽源空间任一出站安全基线且未传 `confirm_egress_downgrade: true`。 |
| `ERR_PUBLISH_IN_PROGRESS` / `ERR_ROLLBACK_CONFLICT` | `409` | 同 `(node_id, target_id)` 已有在途任务；或安全模式批次撤回命中 4 类依赖冲突。 |
| `ERR_SHARE_GONE` | `410` | 分享链接已吊销、过期、暂停、节点删除/跨空间移动、空间关闭策略或退役别名；强制附带 `Cache-Control: no-store, private, max-age=0`。 |
| `ERR_PAYLOAD_TOO_LARGE` | `413` | 单篇 Markdown 正文超限（默认 `2 MiB`）、MCP 载荷、媒体附件或导入包/产物包超配额。 |
| `ERR_CROSS_SPACE_PARENT_FORBIDDEN` | `422` | 指定的 `parent_id` 与当前节点不属于同一 `space_id`。 |
| `ERR_NODE_MAX_DEPTH_EXCEEDED` | `422` | 节点创建或子树移动后嵌套深度超过 `MAX_TREE_DEPTH = 32`。 |
| `ERR_INVALID_LIFECYCLE_TRANSITION` | `422` | 非法生命周期五态迁移，或 `stage_id` 与 `item_type_id` 不匹配（对齐 `PRD-00 §4.6`）。 |
| `ERR_VALIDATION_FAILED` | `422` | 参数格式非法、缺少策略要求的分享密码、TTL 超限、归档路径穿越/Zip Bomb 或非法 `external_url` 协议。 |
| `ERR_RATE_LIMITED` | `429` | 触发 MCP 令牌/IP 限流、分享密码来源锁闭或导出并发超限，必带 `Retry-After`。 |

---

## 3. 多拓扑部署架构与路由隔离契约（Deployment Profiles A / B / C）

### 3.1 三类标准部署形态对比矩阵

Budde Workspace 通过单一二进制加环境配置支持三种标准部署形态（Profile），**严禁任何形态默认免密访问工作区或破坏沙箱异源红线**：

| 维度 | `Profile A`（本地 / 内网私有部署） | `Profile B`（分离源只读分享网关，**生产推荐**） | `Profile C`（全公网 HTTPS + 独立分享源） |
| :--- | :--- | :--- | :--- |
| **网络暴露面** | 仅监听本机回环或私有内网（公网不可达） | 工作区主域与 `/mcp` 仅私网/隧道可达；仅公开分享网关与无 Cookie 沙箱域暴露公网 | 主工作区、分享网关与无 Cookie 沙箱域均经公网 HTTPS 暴露 |
| **源（Origin）规划示例** | App: `http://127.0.0.1:8080`<br>Sandbox: `http://127.0.0.1:8082`（独立端口，轨道 B 不透明源） | App: `https://app.internal.example`（私网）<br>Share: `https://share.example.com`（公网）<br>Sandbox: **`https://*.sandbox.example.net`**（公网泛域名独立无 Cookie 沙箱基域，轨道 A） | App: `https://app.example.com`（公网）<br>Share: `https://share.example.com`（公网）<br>Sandbox: **`https://*.sandbox.example.net`**（公网泛域名独立无 Cookie 沙箱基域，轨道 A） |
| **认证与 MFA 要求** | 强制所有者登录会话 + 作用域 `McpToken`（MFA 可选） | 强制所有者登录会话 + 作用域 `McpToken`（推荐启用可选 TOTP MFA）；分享网关完全无工作区会话 | **强推荐启用 TOTP MFA** + 严格登录限流；三域路由与 Cookie 作用域物理隔离 |
| **公开分享行为** | 仅私网可达；未配 `BUDDE_SHARE_PUBLIC_BASE_URL` 时界面明确提示 | 完整对外只读交付，公网反向代理完全屏蔽 `/api/*` 与 `/mcp` | 完整对外只读交付，独立分享监听器与零共享认证中间件 |
| **HTML 产物沙箱轨道** | 轨道 B 不透明源（`null` 源，严禁 `allow-same-origin`）；支持单文件 `srcdoc`/独立端口；依赖动态 `fetch()` 的多文件包提示配置轨道 A | **推荐轨道 A（每会话唯一随机临时子域 `https://{ephemeral_id}.sandbox.example.net`）**；未配泛域名 TLS 时自动降级轨道 B（严禁共享单沙箱域开放 `allow-same-origin`）；公开分享一律禁 `allow-same-origin` | 同 `Profile B`（推荐轨道 A 泛域名每会话临时子域；无泛域名降级轨道 B；公开分享一律禁 `allow-same-origin`） |
| **监听端口拆分模式** | 单端口或三端口本地监听（Workspace `:8080` + Share `:8081` + Sandbox `:8082`） | 三监听器拆分：Workspace (`:8080`, 私网绑定)、Share (`:8081`, 仅公开路由)、Sandbox (`:8082`, 仅 `/a/*`) + 内部 Ops (`127.0.0.1:9090`) | 同 `Profile B` 三监听器拆分，由公网 TLS 反向代理按 `Host` 分发 |

### 3.2 部署拓扑与网络隔离图

```mermaid
flowchart LR
    subgraph ProfileA["Profile A: 本地 / 私有内网"]
        A_User["本机 / 内网用户与代理"]
        A_App["Workspace + MCP (:8080)"]
        A_Sbx["Local Sandbox Origin (:8082, Track B)"]
        A_User --> A_App
        A_User --> A_Sbx
    end

    subgraph ProfileB["Profile B: 分离源生产推荐 (Private App + Public Read-Only Share)"]
        B_Priv["私有网络 / 加密隧道接入"] --> B_App["Workspace + MCP Listener (:8080, Private Bind)"]
        B_Pub["公网访客 HTTPS"] --> B_RP["公网反向代理 (TLS 1.3)"]
        B_RP -->|"Host: share.example.com"| B_Share["Share Gateway Listener (:8081, Whitelist Only)"]
        B_RP -->|"Host: *.sandbox.example.net"| B_Sbx["Per-Session No-Cookie Sandbox (:8082, /a/* Only)"]
    end

    subgraph ProfileC["Profile C: 全公网 HTTPS + 独立分享与泛域沙箱"]
        C_Net["公网所有者 / 代理 / 访客 (HTTPS)"] --> C_RP["公网反向代理 (TLS 1.3 + WAF/RateLimit)"]
        C_RP -->|"Host: app.example.com"| C_App["Workspace + MCP Listener (:8080, Auth + Optional MFA)"]
        C_RP -->|"Host: share.example.com"| C_Share["Share Gateway Listener (:8081, Whitelist Only)"]
        C_RP -->|"Host: *.sandbox.example.net"| C_Sbx["Per-Session No-Cookie Sandbox (:8082, /a/* Only)"]
    end
```

### 3.3 精确路由隔离与启动期域关系校验

为彻底阻断反向代理配置失误或跨子域 Cookie 投毒（Cookie Tossing），服务端在启动阶段与 HTTP 路由器层实施双重硬边界（环境变量名与 `DESIGN-05 §6.2` 完全统一）：

1. **严格三域独立路由器（独立 `http.ServeMux` 实例，不共享中间件链）**：

| 监听器 / 域角色 | 允许挂载的唯一路由白名单 | 明确阻断（恒返 `404`） |
| :--- | :--- | :--- |
| **Workspace App Origin**（`BUDDE_APP_LISTEN`，默认 `:8080`） | `/w/*`（SPA 工作区深链接）、`/setup`、`/login`、`/assets/*`（SPA 静态构建产物）、`/api/v1/*`（含 `POST /api/v1/nodes/{id}/artifact-session`）、`/api/v1/events/stream`、`/mcp`、`GET /healthz` | `/s/*`（`Profile B/C` 分离源模式下不挂载）、`/a/*`（仅独立沙箱监听器挂载） |
| **Public Share Gateway Origin**（`BUDDE_SHARE_LISTEN`，默认 `:8081`） | `GET /s/{key}`、`POST /s/{key}/auth`、`GET /s/{key}/raw`、`GET /s/{key}/assets/{blob_id}/{filename}`、`GET /internal-signed-assets/{blob_id}`、`GET /robots.txt`、`GET /healthz`（`GET /s/{key}/n/{descendant_id}` 仅预留 v2；无独立沙箱源的同域降级模式才开放 `/s/{key}/artifact/*`） | `/login`、`/auth/*`、`/w/*`、`/api/*`、`/mcp`、`/metrics` 及一切工作区 SPA 静态文件 |
| **HTML Sandbox Origin**（`BUDDE_SANDBOX_LISTEN`，默认 `:8082`） | `GET /a/{render_token}/{subpath...}`（支持 `workspace_preview` 与 `public_share` 双受众实时核验）、`GET /robots.txt`、`GET /healthz` | 一切其他路径；且中间件强制禁止下发 `Set-Cookie`、忽略任何入站 `Cookie` 请求头并拒绝 Service Worker 脚本作用域注册 |
| **Observability Listener**（`BUDDE_OPS_LISTEN`，默认 `127.0.0.1:9090`） | `GET /healthz`、`GET /readyz`、`GET /metrics` | 严禁暴露至公网反向代理 |

2. **启动期父子域关系硬拒绝（Anti Cookie-Tossing Startup Check）**：
   - 当配置 `BUDDE_SANDBOX_PUBLIC_ORIGIN`（支持轨道 A 泛域模式 `https://*.sandbox.example.net` / 本地 `http://*.sandbox.localhost:8082` 或轨道 B 单域模式 `https://sandbox.example.net`）时，服务端启动阶段提取 `BUDDE_APP_PUBLIC_ORIGIN`、`BUDDE_SHARE_PUBLIC_ORIGIN` 与 `BUDDE_SANDBOX_PUBLIC_ORIGIN`（剥离前导 `*.` 后取沙箱基域）三者的标准主机名：
   - **必须满足**：沙箱基域主机名既不等于、也不是工作区主域或分享网关域的父域或子域（例如配置 `share.example.com` + `*.sandbox.share.example.com` 或 `app.example.com` + `sandbox.app.example.com` 时，进程启动立即返回致命配置错误并拒绝运行；推荐使用完全独立根域 `*.sandbox.example.net` 或严格并列子域 `app.example.com` / `share.example.com` / `*.sandbox.example.com`）。
   - 同时校验 `BUDDE_APP_PUBLIC_ORIGIN` 与 `BUDDE_SHARE_PUBLIC_ORIGIN` 在 `Profile B / C` 下必须启用 `https://` 协议，禁止明文 HTTP 承载公网会话 Cookie。

### 3.4 反向代理、TLS 终止与可信头契约

部署覆盖层（Deployment Overlay）中的反向代理（如 Nginx、Caddy、Traefik）须遵守以下标准契约，服务端据此准确识别来源 IP、协议与长连接语义：

1. **可信代理 CIDR 白名单（`BUDDE_TRUSTED_PROXY_CIDRS`）**：
   - 仅当直接 TCP 对端 IP 命中 `BUDDE_TRUSTED_PROXY_CIDRS`（默认为空，不信任任何代理头）时，服务端才采信 `X-Forwarded-For`（取从右向左首个非可信代理 IP）与 `X-Forwarded-Proto`，彻底防止公网攻击者伪造 `X-Forwarded-For` 绕过分享密码与 MCP 限流，或反向代理下按代理内网 IP 计数导致全网误封。
2. **TLS 与传输层安全头**：
   - 反向代理终止 TLS 1.2+/1.3，向客户端下发 `Strict-Transport-Security: max-age=31536000`（仅 HTTPS 域；**仅在具体独立完全限定域名（FQDN）或确认全部同根子域均具备有效 TLS 证书时才附加 `includeSubDomains`**，避免在 `Profile B` 同根域部署下意外锁死无公开证书的内网 HTTP 子域，且绝不在沙箱域设置宽域 Cookie）。
   - 必须透传真实 `Host` 与 `Origin` 请求头，以便 `/mcp`、`/api/v1/events/stream` 与泛域沙箱执行精确 `Host`/`Origin` 校验。
3. **SSE 与 Streamable HTTP 长连接代理配置**：
   - 对 `GET /api/v1/events/stream` 与 `/mcp` 路由必须关闭代理响应缓冲（服务端同步下发 `X-Accel-Buffering: no` 与 `Cache-Control: no-cache, no-transform`），并将代理读取超时（`proxy_read_timeout`）设置为 `>= 120s`（覆盖服务端 `25s` SSE 心跳周期）。
4. **按路由分级请求体上限（严格对齐 `PRD-02 §5.3` 与 `DESIGN-05 §4.1`）**：
   - `Workspace Origin` 反向代理必须按路径分级放行，避免统一小上限误拦截合法大附件：
     - **媒体上传路由**（`/api/v1/spaces/*/media`）：**`>= 110 MiB`**（对齐默认 `100 MiB` 附件/音视频上限 + Multipart 封装余量；若管理员上调实例上限至 `250 MiB`，反代同步调至 `>= 260 MiB`）；
     - **HTML 产物 ZIP 上传路由**（`/api/v1/spaces/*/artifacts`、`/api/v1/nodes/*/artifact`）：**`64 MiB`**（覆盖 `50 MiB` ZIP 包 + Multipart 余量）；
     - **Portable Bundle 分片导入路由**：**`>= 20 MiB`**（单分片 `<= 16 MiB`）；
     - **MCP 端点**（`/mcp`）：**`16 MiB`**；
     - **其余常规 Workspace API 路由**：**`4 MiB`**。
   - `Share Origin` 反向代理 `POST /s/{key}/auth` 请求体上限严格限制在 `16 KiB` 以内，阻断大包拒绝服务攻击。

---

## 4. 纵深防御安全架构（Defense-in-Depth Security Architecture）

### 4.1 身份认证、会话治理与多因素认证（Owner Auth & MFA）

Budde Workspace 为单一所有者工作区，身份上下文采用最小攻击面、无外部身份提供商强依赖的强认证设计：

1. **口令存储与登录限流**：
   - 所有者主密码使用 `Argon2id`（推荐参数：`memory = 64 MiB`、`time = 3`、`parallelism = 1`、`salt = 16 bytes`、`keyLen = 32 bytes`）与恒定时间校验。
   - 登录端点 `POST /api/v1/auth/login` 按来源 IP 与全局账户实施滑动窗口限流（单 IP 15 分钟失败 `10` 次锁定并返回 `HTTP 429` + `Retry-After`），全部失败事件写入 `security_audit_logs`。
2. **可选多因素认证（MFA — v1 可选安全模块，`Profile C` 公网部署强推荐）**：
   - 默认安装仅启用主密码 + 会话 + 双重跨站请求伪造（Cross-Site Request Forgery, CSRF）防护；工作区所有者可在安全设置页按需启用基于时间的一次性密码（Time-based One-Time Password, TOTP，RFC 6238，SHA-1/6 位/30 秒步长，容忍 `±1` 步长并记录已用步长防 30 秒内重放）。
   - 架构契约要求 `DESIGN-05` 迁移脚本同步提供 `owner_mfa_totp`（TOTP 种子以信封加密持久化于 `secret_enc`）与 `owner_recovery_codes`（启用时一次性生成 `10` 组高熵单次恢复码，仅存 `Argon2id` 哈希，用后即焚）两张表，以及 `security_audit_logs`（v1 必选安全审计表）。
   - 处于 MFA 半认证态（仅通过主密码校验）时，签发有效期 `5 分钟` 的受限挑战令牌，**绝不授予任何工作区业务会话权限**。
3. **所有者会话 Cookie 与跨站请求伪造（CSRF）防护（v1 必选基线）**：
   - 会话令牌为 `256-bit` CSPRNG 随机值，数据库 `sessions` 表仅存 `SHA-256(session_token)`；登录或权限升级（如刚完成 MFA、修改密码）时**强制轮换会话 ID** 防会话固定攻击。
   - Cookie 属性：HTTPS 生产环境命名 `__Host-budde_session`（`HttpOnly; Secure; SameSite=Lax; Path=/`，禁设 `Domain`）；本地非 HTTPS `Profile A` 降级为 `budde_session`。
   - 所有非幂等浏览器写请求（`POST`/`PUT`/`PATCH`/`DELETE`）强制通过双重 CSRF 防护（须在 `DESIGN-05` 中间件层统一落位）：① 校验 `Origin` / `Sec-Fetch-Site` 精确命中 `BUDDE_WORKSPACE_PUBLIC_ORIGIN`；② 校验自定义请求头 `X-Budde-CSRF`（绑定当前会话的无状态 HMAC 令牌）。
   - 登出与未登录深链接回跳（`return_to`）经前后端双重校验：必须以单 `/` 开头且不以 `//` 开头、不含协议头与控制字符，彻底拦截开放重定向。

### 4.2 空间作用域 MCP 令牌校验与抗提示注入防线

1. **令牌格式与校验链路**：
   - 令牌明文格式 `bdw_mcp_<4-char-visible-id><43-char-base64url-secret>`（`>= 256-bit` 随机熵），仅创建瞬间一次性展示；表内存储 `token_prefix`（前 12 位）与 `SHA-256(raw_token)`（高熵随机数使用单轮 `SHA-256` 恒定时间比对，避免高并发 MCP 调用因慢哈希耗尽 CPU）。
   - 每次 `/mcp` 请求执行严格 6 步顺序鉴权：
     1. **传输层 `Host` 与 `Origin` 白名单校验**：阻断 DNS 重绑定与跨站浏览器脚本调用（携带任何未命中白名单的 `Origin` 直接返 `403`）。
     2. **令牌散列与缓存核验**：先查内存最近最少使用（Least Recently Used, LRU）认证缓存（TTL `30s`），未命中查 PostgreSQL，校验 `revoked_at IS NULL` 且 `expires_at` 未过期。
     3. **确定性同步吊销（`<= 100ms`）**：吊销 API 在数据库提交 `revoked_at = NOW()` 后**同步清除内存缓存条目**并向 MCP 会话管理器发送断连信号，完成后才返回 `200 OK`，保证后续调用立返 `401 ERR_TOKEN_REVOKED`，活跃 SSE 在 `<= 1s` 内断开。
     4. **`Mcp-Session-Id` 与 `token_id` 强绑定**：会话表 `mcp_sessions` 记录 `session_id -> token_id`，跨令牌复用会话立即销毁会话并返回 `401`。
     5. **滑动窗口限流**：每令牌只读 `120 req/min`（突发 `+30`）、写入/外发 `30 req/min`（突发 `+10`）、并发 SSE 上限 `4`；每来源 IP 兜底 `300 req/min`。
     6. **防存在性侧信道能力矩阵裁决**：对目标 `space_id`（含由 `node_id`/`share_id` 反查得到的 `space_id`）不具备 `read` 权限时**一律唯一返回 `404 ERR_NOT_FOUND`**；具备 `read` 但缺少 `write`/`lifecycle`/`share`/`publish` 时返回 `403 ERR_TOKEN_SCOPE_DENIED`。
2. **对抗间接提示注入的分级写入与数据面隔离**：
   - 所有只读 MCP 工具响应强制注入 `"content_trust": "untrusted_document_data"` 标记。
   - **活跃公开节点强制写前提案**：当目标节点存在任意 `active` 的 `ShareLink`（`share_links`）或空间开启 `require_approval_for_mcp_writes == true` 时，`patch_node` / `periodic_append` / `publish_html_artifact` 自动降级写入 `agent_proposals`（不递增 `nodes.current_revision`，对公开网关与可读镜像完全不可见），待所有者审阅 Diff 采纳合并后才生效。
   - **高敏外发默认审批防检查与使用时间差（Time-of-Check to Time-of-Use, TOCTOU）**：`require_human_approval_for_mcp_egress` 默认 `true`，审批单 `egress_approval_requests` 锁定 `snapshot_revision`、`snapshot_content_sha256`、`24h` 有效期与即时计算的 `Argon2id` `share_password_hash`（零明文落库）；批准瞬间加 `spaces FOR UPDATE` 锁重跑 `EgressPolicyGuard`、令牌吊销状态与版本漂移校验。

### 4.3 统一三层空间出站策略强制执行

系统在 **表现层（UI）→ 传输层（API / MCP / Gateway）→ 领域层（`EgressPolicyGuard`）** 实施三层纵深拦截，并以领域层 `EgressPolicyGuard` 作为全局唯一裁决真相源：

```mermaid
flowchart TD
    subgraph L1["第一层: 前端 UI 引导 (体验优化, 非安全边界)"]
        UI1["288px 右侧面板隐藏/禁用受限分享与发布入口"]
    end

    subgraph L2["第二层: 多通道传输与鉴权边界"]
        T1["Workspace REST API (Owner Session + CSRF)"]
        T2["MCP Server (Scoped Token + share/publish 能力)"]
        T3["Async Publish Worker (发送前与每次重试前)"]
        T4["Public Share Gateway & Sandbox Origin (每次请求实时联查)"]
    end

    subgraph L3["第三层: 领域层唯一裁决 EgressPolicyGuard (SSOT)"]
        G["EgressPolicyGuard.Evaluate(ctx, space, node, action, target)"]
        DB[("PostgreSQL: spaces.egress_policy + spaces.status + nodes.deleted_at + publish_targets")]
        G --> DB
    end

    UI1 --> T1
    T1 --> G
    T2 --> G
    T3 --> G
    T4 --> G

    G -->|"Workspace / MCP 拒绝"| R1["HTTP 403 / MCP isError: ERR_SPACE_EGRESS_FORBIDDEN + 审计"]
    G -->|"Share / Sandbox / Signed Asset 拒绝"| R2["HTTP 410 ERR_SHARE_GONE + Cache-Control: no-store"]
    G -->|"Publish Worker 发送前拒绝"| R3["中止投递 (EGRESS_POLICY_REVOKED) + 标记 is_aborted=true"]
```

### 4.4 HTML 产物双轨源隔离、双作用域令牌与权威 CSP 沙箱契约

所有 `node_kind = html_artifact` 的单文件与多文件产物（工作区内部预览与公开分享网关）统一视为不可信代码，严格对齐 `PRD-02 §6.3–6.4` 与 `DESIGN-06 §4.1`，执行不可逾越的**纵向（沙箱 ↔ 主站/分享网关）与横向（产物 A ↔ 产物 B）双维度隔离红线**：

1. **核心双红线**：
   - **纵向红线**：严禁在与主工作区或分享网关同源的 `<iframe sandbox>` 上同时授予 `allow-scripts` 与 `allow-same-origin`。
   - **横向红线**：**严禁多个不同产物或不同空间在开启 `allow-same-origin` 的状态下共享同一静态沙箱域**（防止经 `localStorage` / `IndexedDB` / `BroadcastChannel` / `Cache API` 跨空间横向窃密与投毒）；仅当配置泛域名 TLS（轨道 A：每会话唯一高熵随机临时子域）时，才允许为工作区内部多文件静态包授予 `allow-same-origin`。
2. **双轨隔离与公开分享收敛矩阵（全量移除与 `form-action 'none'` 冲突的 `allow-forms`）**：

| 场景形态与隔离轨道 | 承载源（Origin） | `<iframe sandbox>` 强制属性 | `Content-Security-Policy` 关键裁决 |
| :--- | :--- | :--- | :--- |
| **轨道 A（推荐）：工作区单文件产物**（`Profile B/C` 泛域名或本地 `*.sandbox.localhost`） | 每会话唯一随机临时子域 `https://{ephemeral_id}.sandbox.example.net/a/{render_token}/...`（无 Cookie、禁 Service Worker） | `allow-scripts allow-downloads`（**禁 `allow-same-origin`、禁 `allow-forms`**） | `default-src 'none'; script-src 'self' 'unsafe-inline' 'unsafe-eval' blob: 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline' data: blob:; img-src 'self' data: blob:; font-src 'self' data: blob:; media-src 'self' data: blob:; connect-src 'none'; worker-src 'self' blob:; object-src 'none'; base-uri 'self'; form-action 'none'; frame-ancestors <configured-workspace-origin>;` |
| **轨道 A（推荐）：工作区多文件静态包**（需 ES Modules / `./data.json` / `.wasm`） | **每会话唯一随机临时子域** `https://{ephemeral_id}.sandbox.example.net/a/{render_token}/...`（会话结束即废、绝不跨产物复用，且基域与主/分享域无父子域关系） | `allow-scripts allow-same-origin allow-downloads`（**禁 `allow-forms`**） | 同上基线，但 `connect-src 'self' data: blob:`（`'self'` 严格限定于该单次随机临时子域内的当前包 `artifact_file_entries` 白名单静态资源，禁任何外域请求、Cookie 与跨产物共享存储） |
| **轨道 B（降级）：无泛域名 TLS / 本地 `Profile A` 共享端口** | 强制**不透明源（Opaque Origin `null`）**（`allow-scripts allow-downloads`，无 `allow-same-origin`） | `allow-scripts allow-downloads`（**严禁 `allow-same-origin`、禁 `allow-forms`**） | 强制 `connect-src 'none'; object-src 'none'; base-uri 'self'; form-action 'none';`；依赖动态相对 `fetch()` 的多文件包返回 `degraded_reason: "wildcard_sandbox_domain_required"` 并提示配置轨道 A（本地推荐 `*.sandbox.localhost`） |
| **公开分享网关（M3，按轨道安全收敛）** | 轨道 A 泛域名（每会话唯一随机子域）时支持多文件包 `allow-same-origin` + `connect-src 'self' data: blob:`；单文件或无泛域名轨道 B 一律收敛为 `allow-scripts allow-downloads` + `connect-src 'none'` | **严禁 `allow-forms` 与 `script-src https:`**；公开多文件仅在轨道 A 每会话随机子域下允许 `allow-same-origin` | **一律强制 `strict_offline`**（忽略 `allow_https_static_media` 放宽档位），`default-src 'none'; base-uri 'self'; worker-src 'self' blob:; form-action 'none';` |

   - **统一 `csp_profile` 档位治理**：支持 `strict_offline`（默认）、`strict_offline_no_eval`（移除 `'unsafe-inline'` 与 `'unsafe-eval'`）及受控可选档位 `allow_https_static_media`（仅工作区 Web 在空间 `egress_policy.allow_artifact_external_media == true` 且二次确认存在 URL 旁路外泄风险后开启，永不放行远程 `script-src https:`，MCP 禁止启用，公开分享网关强制降级为 `strict_offline`）。
3. **双受众 `render_token` 签发与实时核验闭环（修复私有工作区预览与登出撤销）**：
   - 沙箱渲染令牌 `render_token` 为 HMAC-SHA256 签名的短时能力令牌（`exp <= 15m`），载荷强制携带明确受众字段 `aud: "workspace_preview" | "public_share"`、`space_id`、`node_id`、`bundle_id`、`revision` 及绑定标识，绝不混用两条校验链路：
     - **`aud = "workspace_preview"`（工作区内部预览）**：由前端调用 `POST /api/v1/nodes/{id}/artifact-session`（需有效所有者会话）签发，令牌绑定 `session_id` 与可选 `ephemeral_subdomain`。沙箱监听器每处理一次 `GET /a/{render_token}/{subpath}` 均实时回查数据库：**`owner_sessions.revoked_at IS NULL AND owner_sessions.expires_at > NOW()`、`nodes.deleted_at IS NULL`、`nodes.space_id == token.space_id`、`spaces.status <> 'trashed'`**（**不查询 `public_shares` 亦不受 `allow_public_share` 限制**）；所有者主动登出或会话失效立即返回 **`HTTP 401`**，节点删除或跨空间移动返回 **`HTTP 404`**，并附 `Cache-Control: no-store`。
     - **`aud = "public_share"`（独立公开分享访客渲染，M3）**：由 Share Gateway 在通过密码门禁后签发，令牌绑定 `share_id` 与 `password_version`。沙箱监听器每次请求均实时回查数据库：**`public_shares.status == 'active'`、`password_version` 一致、`expires_at IS NULL OR expires_at > NOW()`、`spaces.egress_policy->>'allow_public_share' == 'true'`、`spaces.status <> 'trashed'`、`nodes.deleted_at IS NULL`、`nodes.space_id == public_shares.space_id`**，并核验目标 `node_id` 属于该分享的有效授权集合（`public_shares.node_id` 或显式授权的 `included_embedded_node_ids`）；任一不满足在 `<= 1s` 内返回 **`HTTP 410 Gone`** + `Cache-Control: no-store`。
4. **全链路防逃逸与安全响应头**：
   - 全量禁止 `allow-top-navigation`、`allow-top-navigation-by-user-activation`、`allow-popups`、`allow-popups-to-escape-sandbox`、`allow-modals`、`allow-pointer-lock`、`allow-forms`。
   - 强制附加 `X-Content-Type-Options: nosniff`、`Referrer-Policy: no-referrer`、`Cross-Origin-Opener-Policy: same-origin`、`Permissions-Policy: camera=(), microphone=(), geolocation=(), payment=(), usb=(), clipboard-read=(), clipboard-write=()` 以及 `Cache-Control: no-store, private, max-age=0`。
   - 包内读取仅对规范化 POSIX 相对路径查 `artifact_file_entries` 精确白名单并经 `assets` 内容寻址流式读取，零宿主机路径拼接；直接导航 `.svg` 附加 `Content-Security-Policy: sandbox; default-src 'none'; style-src 'unsafe-inline'`；非白名单扩展名强制降级 `application/octet-stream` + `Content-Disposition: attachment`。

### 4.5 拨号期 SSRF 安全出站传输工厂（`NewSafeDialer`）与客户端隔离

`PublishTarget` Webhook 投递、`S3-Compatible` 存储同步与富文本外链图片本地化拉取**共享底层拨号器工厂 `internal/domain/security.NewSafeDialer(allowedCIDRs)`**，但**绝不共用单一 `http.Client` / `http.Transport` 实例**，而是按调用方安全与超时边界实例化隔离的 `http.Transport`：

```go
// NewSafeDialer 构造零 DNS 重绑定、遍历全部已校验 IP 的原子拨号函数 (TLS SNI 与 HTTP Host 保留原域名)
func NewSafeDialer(allowedCIDRs []netip.Prefix, dialTimeout time.Duration, blockErr error) func(ctx context.Context, network, addr string) (net.Conn, error)
```

1. **隔离客户端配置边界**：
   - **PublishTarget 客户端**：生产 `Profile B / C` 强制端点协议为 **`https://`** 且**严禁启用 `insecure_skip_verify`**；强制 `Proxy: nil`、单次请求超时硬上限 `1s..30s`，显式配置 `TLSHandshakeTimeout = 10s`、`ResponseHeaderTimeout = timeout`、`IdleConnTimeout = 30s`；仅受 `BUDDE_PUBLISH_ALLOWED_CIDRS` 放行。
   - **Per-Target S3-Compatible 客户端**：每个 `SyncTarget` 按自身配置实例化独立 `http.Transport`，支持每目标独立的 `custom_ca_pem`、显式二次确认并审计的 `insecure_skip_verify` 以及最长 `600s` 的大分片上传超时；仅受 `BUDDE_SYNC_ALLOWED_CIDRS` 放行。
2. **单次原子拨号流程（兼容双栈回退与反 DNS 重绑定）**：
   - 拆分 `host:port` → 若 `host` 为 IP 字面量则拒绝含 IPv6 Zone 标识的地址并直接校验；若为域名则解析获取全部 `netip.Addr` → 对每个地址执行 `addr.Unmap()` 将 `::ffff:0:0/96` 还原为标准 IPv4 校验 → **任一解析结果**命中默认禁止网段且未命中对应环境变量白名单时，立即整次拒绝（同步端点返回标准码 `ERR_SYNC_ENDPOINT_FORBIDDEN`，发布配置保存返 `ERR_VALIDATION_FAILED`，发布投递日志记录内部码 `SSRF_BLOCKED`）→ 对通过校验的 IP 列表按顺序依次尝试 TCP 拨号（避免仅具 IPv4 出口的容器遇到双栈域名首条 `AAAA` 直接断联），同时 `tls.Config.ServerName` 与 HTTP `Host` 保持原始域名。
3. **默认强制拦截的保留网段全集（Fail-Closed）**：
   - **IPv4**：`0.0.0.0/8`、`10.0.0.0/8`、`100.64.0.0/10`（CGNAT / 私有组网段）、`127.0.0.0/8`、`169.254.0.0/16`（含云元数据 `169.254.169.254`）、`172.16.0.0/12`、`192.0.0.0/24`、`192.0.2.0/24`、`192.168.0.0/16`、`198.18.0.0/15`、`198.51.100.0/24`、`203.0.113.0/24`、`224.0.0.0/4`、`240.0.0.0/4`、`255.255.255.255/32`。
   - **IPv6**：`::/128`、`::1/128`、`::ffff:0:0/96`（`Unmap()` 后按 IPv4 校验）、**`64:ff9b::/96`（RFC 6052 NAT64 映射前缀）**、**`64:ff9b:1::/48`（RFC 8215 本地 NAT64 前缀）**、**`100::/64`（丢弃前缀）**、**`2001:db8::/32`（文档测试网段）**、**`2002::/16`（6to4 嵌入 IPv4）**、**`fec0::/10`（废弃站点本地网段）**、`fc00::/7`、`fe80::/10`、`ff00::/8`。
4. **传输附加护栏与本地文件根锚定**：
   - **禁用自动跟随 `3xx` 重定向**（`CheckRedirect` 返回 `http.ErrUseLastResponse`，防止 `302` 跳转内网）。
   - **Webhook 响应硬截断**：使用 `io.LimitReader(resp.Body, 256*1024+1)` 硬限制 `256 KiB`，超限直接判败；审计日志 `response_excerpt` 脱敏截断至 `2 KiB`；`custom_headers` 强过滤保留头与 CRLF 注入；回写 `external_url` 仅放行 `http://` / `https://` 协议。
   - **本地文件系统驱动防符号链接逃逸**：`local_fs` 同步与本地目录导入分别受独立白名单环境变量 `BUDDE_ALLOWED_LOCAL_SYNC_ROOTS` 与 `BUDDE_ALLOWED_LOCAL_IMPORT_ROOTS` 约束，并在运行时使用 **Go 1.24+ `os.OpenRoot`**（POSIX 底层 `openat` + `O_NOFOLLOW`、Windows 禁重解析点越界）逐级锚定访问，根除运行期目录替换符号链接的 TOCTOU 越界。

### 4.6 敏感凭据信封加密与密钥治理（Envelope Encryption）

所有持久化敏感凭据（`publish_targets.signing_secret_enc`、`publish_targets.bearer_token_enc`、`sync_targets.driver_config_encrypted`、可选 `owner_mfa_totp.secret_enc`）统一由 `internal/domain/security` 信封加密模块采用**双层信封加密（Envelope Encryption）**保护：

1. **密钥层级与加密格式**：
   - **主密钥加密密钥（Key Encryption Key, KEK）**：由环境变量 `BUDDE_MASTER_KEY`（或密钥文件 `BUDDE_MASTER_KEY_FILE`，`32 bytes` Base64 高熵密钥，支持配置多版本密钥环 `key_id -> key_bytes` 以支持平滑轮换）注入进程内存，**绝不落盘于数据库**。
   - **数据加密密钥（Data Encryption Key, DEK）**：每条记录每次写入时使用 CSPRNG 独立生成随机 `32 bytes` `DEK` 与独立 `12 bytes` 随机 Nonce。
   - **认证加密与上下文绑定（AAD）**：
     - 数据层：`ciphertext = AES-256-GCM(DEK, data_nonce, plaintext, AAD)`；
     - 密钥包裹层：`wrapped_dek = AES-256-GCM(KEK[kek_id], wrap_nonce, DEK, AAD)`；
     - **关联认证数据（Additional Authenticated Data, AAD）**固定绑定 `fmt.Sprintf("budde:v1:%s:%s:%s", table_name, entity_id, column_name)`，从密码学层面杜绝将某条记录的密文列复制到另一实体行实施密文替换攻击。
   - **持久化二进制信封结构**：
     ```text
     [1B version=0x01][1B kek_id_len][NB kek_id][12B wrap_nonce][48B wrapped_dek+tag][12B data_nonce][MB ciphertext+tag]
     ```
2. **主密钥轮换与灾备恢复契约**：
   - 管理员可通过 `budde keys rotate` CLI 在线使用新 `KEK` 仅重包裹各表的 `wrapped_dek`（无需改动业务明文），并支持在全量快照恢复时通过 `--master-key-file` 完整恢复凭据，或在原主密钥遗失时通过 `--reset-encrypted-credentials` 安全清空密文字段并将 `sync_targets` 置为 `paused`、`publish_targets` 置为 `disabled`，保证恢复实例零崩溃启动。
   - **全量快照加密模式全局收敛（对齐 `PRD-06 §3.3.3` 与 `PRD-00 AC-M4-02`）**：`Full Snapshot` 外部灾备的客户端加密枚举全局唯一收敛为 **`none` | `age`**——采用开放标准 **`age` 公钥模式**（服务端仅存 `age1...` 公钥，按 `age_<key_fingerprint_12>` 隔离 CAS 代际，不存私钥，100% 满足 `PRD-00 AC-M4-02` 的客户端加密与离线解密恢复要求）；明确弃用服务端持有对称密钥的 `aes256_gcm` 快照分支，避免服务端失陷导致全部历史备份同时泄密并与服务端运行期信封加密职责彻底分离。

---

## 5. 实时事件总线、异步可靠执行与可观测性契约

### 5.1 实时事件总线（Realtime Event Bus）与防并发提交空洞机制

1. **传输收敛与内部抽象**：
   - 结合 `PRD-00 §2.2`（明确不做多人 CRDT/OT）与 `PRD-01 §6.2`，工作区所有内容与状态变更均通过标准 HTTP REST / Streamable HTTP MCP 乐观锁写路径完成，实时总线仅承担**服务端向工作区所有者多设备的单向变更扇出**（文档树、修订更新、左导轨全局 Agent Inbox 未读角标、提案/审批到达、发布状态回写、同步健康变化）。
   - 因此 v1 对外传输层收敛为 **SSE（`GET /api/v1/events/stream`）** + 同浏览器多标签页 **`BroadcastChannel("budde-workspace-sync")`**；同时在 `internal/transport/http` 中通过传输无关的 `EventBroker` 接口抽象事件订阅与扇出（`Publish(EventEnvelope)` / `Subscribe(principal, lastSafeSeq)`），若未来版本存在双向低延迟场景，可零侵入挂载 WebSocket 适配器而无需改动领域与应用层。
2. **安全、防并发序列空洞与断线追赶机制**：
   - **认证与防泄漏**：仅允许已认证所有者会话（`__Host-budde_session` + `Origin` 精确白名单校验）接入；严格拒绝 URL 查询参数携带令牌（命中返 `401`）；严格拒绝空间受限 `McpToken`（命中返 `403 ERR_TOKEN_SCOPE_DENIED`）。
   - **消除 `BIGSERIAL` 并发提交乱序空洞（Commit-Safe Watermark + `event_id` 去重）**：
     - PostgreSQL `BIGSERIAL` 在 `INSERT` 时即分配序号而非 `COMMIT` 时刻；若事务 `T1`（`seq=1001`）晚于 `T2`（`seq=1002`）提交，直接以 `event_seq` 作为客户端单调丢弃游标会永久静默丢弃 `1001`。
     - **根因解决方案**：
       1. `realtime_events` 表同时存储 `event_seq BIGSERIAL PRIMARY KEY`、`event_id CHAR(26) UNIQUE`（ULID）与 **`tx_xid xid8 NOT NULL DEFAULT pg_current_xact_id()`**；业务事务内写入事件并发出 `pg_notify('budde_realtime', event_seq::text)`。
       2. `RealtimeHub` 与 `Async Search Indexer` 共用一条**独立非池化 PostgreSQL `LISTEN` 专用连接**（显式设置 `statement_timeout = 0`，脱离在线 `pgxpool` 与 `15s` 超时限制，内置断线自动重连与积压追赶）。
       3. `RealtimeHub` 收到唤醒后立即查询新可见的已提交行并零延迟扇出至在线客户端；同时借助 `pg_snapshot_xmin(pg_current_snapshot())` 仅推进**提交安全高水位 `safe_watermark_seq`**（即小于当前全部活跃未提交事务 `xmin` 的最大已提交 `event_seq`），并将 `safe_watermark_seq` 作为 SSE 协议帧的 `id:` 字段下发（消息体仍携带每条事件自身的 `event_id` 与 `event_seq`）。
       4. 客户端**严禁**按 `event_seq <= lastEventSeq` 丢弃迟到事件，而应维护**有界滑动去重集合 `seenEventIds`**（按 `event_id` ULID 去重，保留最近 `2,000` 条）+ **单节点维度 `revision_number` 单调守卫**，并将 SSE `id:`（`safe_watermark_seq`）存为断线重连 `Last-Event-ID` 游标。即使 `T2` 先提交、`T1` 后提交，在线端均完整接收且不重复应用；重连时从 `safe_watermark_seq` 补发，同样零事件遗漏。
     - `realtime_events` 保留最近 `24 小时` 或最新 `10,000` 条记录；若客户端 `Last-Event-ID` 已被裁剪，服务端下发 `sync.full_resync_required` 触发客户端摘要对齐。
   - **心跳与连接配额**：每 `25s` 发送 `sync.heartbeat` 保活帧；单所有者默认并发 SSE 连接上限 `16`（超限淘汰最旧非活跃连接），客户端通过 `X-Budde-Client-Id` 过滤自身回声事件并保护中文输入法组合态（IME Composition）与本地未保存草稿不被覆盖。

### 5.2 异步工作器、事务性发件箱可靠性与优雅停机契约

**主链路零阻塞硬约束**：外部存储同步、Webhook 发布、全文检索更新、Zip 导出打包与媒体延迟 GC **一律异步执行**；即使外部 S3 端点黑洞超时、Webhook 接收端宕机或磁盘接近阈值，主工作区文档保存延迟增幅必须 `<= 10%`（`P95 <= 150ms`），且绝不回滚或阻塞主业务事务。

```mermaid
flowchart LR
    TX["主业务事务 (Node / Revision / Tree / Share / Lifecycle)"] -->|"同事务原子写入"| Outbox[("PostgreSQL: sync_outbox_events / realtime_events / external_publications")]
    TX -->|"立即返回 200 / 202"| Client["Web / MCP 客户端 (非阻塞)"]

    Outbox -. "1. 异步索引 (<1s, 持久化水位)" .-> IDX["Async Search Indexer (CJK + Latin 分词 -> node_search_index)"]
    Outbox -. "2. 去抖 30s + Per-Target 租约" .-> SYNC["Async Storage Sync Worker (Readable Mirror / Full Snapshot)"]
    Outbox -. "3. 租约认领 + 指数退避" .-> PUB["Async Publish Worker (SafeDialer + HMAC)"]
    Outbox -. "4. 低频扫描" .-> GC["Media GC (R1-R5) & Lease Reaper & Outbox Trimmer"]
```

| 异步工作器 | 持久化队列 / 触发源 | 并发与可靠性保障 | 故障降级与防积压机制 |
| :--- | :--- | :--- | :--- |
| **Async Search Indexer** | 专用非池化 `LISTEN` 唤醒消费 `workspace_events`（受 `tx_xid < xmin` 提交安全水位保护，防止乱序漏索引）+ 持久化消费水位表 `worker_checkpoints(worker_name, last_safe_seq, updated_at)` + 定时漏项扫表兜底 | 事务外执行 Markdown/HTML 文本抽取与**纯 Go CJK 一元+二元组（Unigram+Bigram）+ 英文驼峰/下划线拆分**分词（零词典内存、`CGO_ENABLED=0`），批量 `UPSERT node_search_index`；P99 索引可见延迟 `< 1,000ms`。 | 进程重启后从 `worker_checkpoints` 精确续跑；支持 `budde search reindex` 全量重建。 |
| **Async Publish Worker** | `external_publications`（`delivery_state = 'pending'`） | 同 `(node_id, target_id)` 互斥锁；认领时写入 `lease_owner` + `lease_expires_at = now() + timeout_ms + 30s`；后台租约回收器每 `15s` 扫超期任务并复用同一 `idempotency_key` 重试或收敛失败；每次发送前实时复核 `EgressPolicyGuard` 与节点存活态。 | 网络/`5xx`/`429` 按指数退避+抖动重试（最多 `max_retries`）；`4xx`/SSRF/非法回写立即 Fail-Fast，绝不覆写既有 `remote_state`；支持人工 `/cancel`。 |
| **Async Storage Sync Worker** | `sync_outbox_events`（各 `SyncTarget` 独立水位 `last_outbox_id`）+ Cron 调度器 | 基于 `sync_target_leases` 的 Per-Target 排他执行租约；去抖批处理（默认 `30s`，最大等待 `120s`）；子树形态切换先写新键再删旧键；`Full Snapshot` 获取 PG `REPEATABLE READ` 快照并向 `Media` 上下文注册 **`R4`** 作业 GC 保护锁。 | `401/403`/SSRF/`ENOSPC` 立即 Fail-Fast 转 `auth_error`/`degraded`；Outbox 达 `7 天` 或 `100,000` 条上限时裁剪旧记录并将滞后目标自动置 `needs_full_reconcile = true`，恢复后走完整 ETag/`SHA-256` 对账追平，根除表膨胀。 |
| **Media GC & Maintenance Worker** | 定时低频调度（每小时 / 每日） | 两阶段延迟 GC：标记未引用（`unreferenced_since`）并等待宽限期（默认 `7 天`），删除前强制校验不在 **`R1–R5`** 五类完整保护集合内（对齐 `PRD-02 §5.4`）：**`R1`**（活跃与回收站节点当前版本）、**`R2`**（存续历史修订与产物包）、**`R3`**（存续公开分享，特别是固定版本 `pinned_revision` 锁定修订与产物包）、**`R4`**（在途导出/同步/快照/发布作业锁）、**`R5`**（`24h` 上传与复活宽限期 `grace_until > NOW()`）。 | 同步负责清理过期 `import_plans`（24h）、`mcp_idempotency_keys`（24h）、超期 `export_jobs`（1h）、退役 `retired_share_slugs`（90d）、`publish_delivery_logs`（90d 且每记录保留至少 50 条）与到期待清除回收站条目。 |

#### 进程优雅停机契约（Graceful Shutdown on `SIGTERM` / `SIGINT`）

为防止滚动重启或容器升级造成租约僵尸锁死（直至超时回收）或事务半截中断，进程收到 `SIGTERM` / `SIGINT` 后严格按 4 步有序收敛（总停机预算默认 `30s`）：
1. **摘流与就绪下线**：立即将 `/readyz` 置为 `503 Service Unavailable`，并并行调用 4 个 HTTP 监听器（Workspace / Share / Sandbox / Ops）的 `Shutdown(drainCtx)`（排空超时 `15s`）停止接收新请求并等待在途短请求完成。
2. **实时通道有序闭合**：向全部在线工作区 SSE 与 MCP SSE 连接发送关闭通知并优雅结束流响应，随后关闭专用非池化 `LISTEN` 连接。
3. **异步工作器取消与租约主动释放**：取消所有后台 Worker 的根 `context.Context`，等待正在进行的单批次/单切片短事务完成，并使用独立短超时清理上下文（`5s`）**主动释放本实例持有的 `sync_target_leases`、`external_publications.lease_owner` 及在途 `R4` 作业锁**（使新启动实例可在秒级无缝接管，无需苦等租约超时）。
4. **刷盘与连接池关闭**：刷新 `slog` 缓冲并依次关闭后台 `pgxpool` 与在线 `pgxpool` 连接池后退出进程。

### 5.3 可观测性契约（Observability Contract）

#### 5.3.1 健康探针接口（Health & Readiness）

- **`GET /healthz`（Liveness Probe，无敏感信息）**：
  - 挂载于各监听器白名单与 `BUDDE_OPS_LISTEN`，不查询外部网络依赖，仅验证 HTTP 事件循环存活；返回 `200 OK`：
    ```json
    { "status": "ok" }
    ```
- **`GET /readyz`（Readiness Probe，仅挂载于 `BUDDE_OPS_LISTEN` 或内网受控入口）**：
  - 在 `2s` 超时内并行探测 PostgreSQL 连通性（`SELECT 1` + 迁移版本一致）、主 Blob 存储可读写性、必要安全配置（主密钥、沙箱域无父子关系）以及**`Full Snapshot` 外部工具链探针**（当存在已启用 `full_snapshot` 目标时，校验同主版本 `pg_dump` 与 `zstd` 可执行文件在 `PATH` 中可用；未启用快照目标时返回 `"status": "optional_missing"` 告警不阻断工作区启动）；全部必检项通过返回 `200 OK`，任一必检项失败或停机摘流期返回 `503 Service Unavailable`：
    ```json
    {
      "status": "ready",
      "checks": {
        "postgres": { "status": "ok", "latency_ms": 2 },
        "blob_store": { "status": "ok", "latency_ms": 4 },
        "schema_migration": { "status": "ok", "version": 12 },
        "snapshot_tools": { "status": "ok", "pg_dump": "16.x", "zstd": "1.5.x" }
      }
    }
    ```

#### 5.3.2 Prometheus 指标契约（`GET /metrics`）

`GET /metrics` 严格仅暴露于内部观测端口 `BUDDE_OPS_LISTEN`（默认 `127.0.0.1:9090`，绝不挂载于公开分享网关或沙箱域），遵循 OpenMetrics / Prometheus 命名规范，禁止在标签（Label）中放入高基数用户标识符（如 `node_id`、`token_id`、`short_code`、`client_ip`）：

| 指标名称 | 类型 | 标签（Low-Cardinality） | 监控告警与 SLO 用途 |
| :--- | :--- | :--- | :--- |
| `budde_http_requests_total` | Counter | `listener`, `route`, `method`, `status_class` | 各监听器（app/mcp/share/sandbox）吞吐与错误率 |
| `budde_http_request_duration_seconds` | Histogram | `listener`, `route`, `method` | 核心接口 P50/P95/P99 延迟（重点观测保存、树查询与搜索） |
| `budde_search_query_duration_seconds` | Histogram | `scope`, `mode` | 验证 50k 文档 `P95 < 150ms` 检索 SLO |
| `budde_occ_conflicts_total` | Counter | `channel`, `entity` | 观测 Web 与 MCP 并发写入冲突频次 |
| `budde_mcp_tool_calls_total` | Counter | `tool_name`, `outcome` | 观测 MCP 调用分布、提案比例、限流与策略拦截率 |
| `budde_egress_policy_denials_total` | Counter | `channel`, `reason` | 监控越权外发探测与策略拦截趋势 |
| `budde_share_gateway_responses_total` | Counter | `status_code`, `kind` | 监控分享网关 `200`/`410`/`429` 比例与异常爆破峰值 |
| `budde_publish_deliveries_total` | Counter | `action`, `outcome` | 外部发布成功率、SSRF 拦截与重试收敛监控 |
| `budde_publish_pending_jobs` | Gauge | `state` | 在途发布任务数与租约超期回收告警 |
| `budde_sync_outbox_backlog` | Gauge | `target_mode` | 同步发件箱滞后条目数与降级全量对账告警 |
| `budde_sync_runs_total` | Counter | `driver_type`, `mode`, `status` | 可读镜像与全量快照执行健康度 |
| `budde_realtime_sse_connections` | Gauge | `channel` | 当前活跃工作区 SSE 与 MCP SSE 长连接数 |
| `budde_media_gc_reclaimed_bytes_total` | Counter | `stage` | 两阶段媒体 GC 回收空间统计 |
| `go_memstats_alloc_bytes` / `process_resident_memory_bytes` | Gauge | — | 监控低空闲常驻内存预算与大导入内存峰值 |

#### 5.3.3 结构化 JSON 日志与不可篡改审计体系

1. **结构化 JSON 日志（Go 标准库 `log/slog`）**：
   - 每行输出单条 JSON，标准字段：`ts`（RFC3339Nano UTC）、`level`、`msg`、`request_id`（ULID，经 `X-Request-Id` 贯穿同步请求与异步任务）、`listener`、`component`、`actor_type`、`latency_ms`、`error_code`。
   - **强制日志脱敏中间件（Redacting Handler）**：对所有结构化属性键及错误文本执行统一脱敏过滤，凡命中 `password`、`secret`、`token`、`authorization`、`cookie`、`signing_secret`、`access_key`、`master_key`、`age_identity` 模式一律替换为 `"[REDACTED]"`，**绝不允许任何明文凭据进入标准输出或日志文件**。
2. **四类只追加业务与安全审计日志**：
   - `mcp_audit_logs`：记录每次 MCP `tools/call` 完整结果、参数脱敏摘要与版本变化（默认保留 `180 天`，支持 `JSONL` 导出）。
   - `publish_delivery_logs`：记录每次外部发布投递与响应截断摘要（`<= 2 KiB`），按「保留 90 天且每条发布记录至少保留 50 条」并集策略治理。
   - `lifecycle_events`：记录节点纳入、阶段变更、复盘打卡与空间配置迁移。
   - `security_audit_logs`：记录登录成功/失败、MFA 变更、令牌签发/吊销/轮换、空间出站策略变更、跨空间降级迁移确认、分享密码连续爆破告警与 SSRF/路径越界拦截事件。

---

## 6. 性能预算、容量模型与架构验证清单

### 6.1 端到端性能预算（Performance Budgets）

性能预算以 `PRD-00`–`PRD-06` 定义的基准规模为准：**单实例自托管 PostgreSQL 16+，装载 `10,000–100,000` 篇中英文混合文档（基准压测档为 `50,000` 篇，单篇均长 `3 KiB`，总文本约 `150 MiB`），硬件基准 `4 vCPU / 8 GiB RAM`、`10` 并发客户端**。

| 能力维度 | 指标定义 | 目标预算（SLO） | 关键架构保障手段 |
| :--- | :--- | :---: | :--- |
| **全文检索** | `50,000` 文档混合中英文 + 标签/空间复合检索 | **P50 < 60ms，P95 < 150ms** | `node_search_index` 预处理 `tsv_document`（GIN）+ 空间过滤前置 + 分级权重 `A/B/C/D` |
| **标题前缀 / 快速跳转** | `⌘K` 标题前缀与模糊匹配 | **P95 < 50ms**（已开标签 `< 16ms` 零网络） | `title_trgm`（`pg_trgm` GIN）+ 前端 `120ms` 防抖与 `AbortController` |
| **文档保存（主写路径）** | 常规 Markdown `PUT /api/v1/nodes/{id}`（含不可变修订追加与 Outbox） | **P95 <= 150ms**（外部同步故障时增幅 `<= 10%`） | AST/Hash 在事务外预计算；检索与外部同步全异步化；单事务精简写入 |
| **递归文档树展开** | 单层懒加载与前端虚拟列表渲染 | **服务端 P95 <= 30ms，端到端渲染 P95 <= 50ms** | `(space_id, parent_id, sort_order, id)` 复合覆盖索引 + `> 1,000` 节点自动按层懒加载 + 虚拟滚动 |
| **异步索引近实时可见** | 文档保存提交后至全文检索可命中 | **P99 < 1,000ms** | 事件驱动异步索引工作器 + 批量微批写入 |
| **安全撤销生效时延** | MCP 令牌吊销生效；分享撤销/到期/策略关闭返回 `HTTP 410` | **令牌吊销 `<= 100ms`；分享/沙箱/签名资产 `410` `<= 1,000ms`** | 令牌同步清缓存；分享/沙箱/签名资产全链路 `Cache-Control: no-store` + 每次请求实时联查数据库状态 |
| **空闲与分档内存占用** | Go 进程常驻内存（RSS）与分档全栈内存预算 | **Go 进程空闲 RSS `<= 80 MiB`**（50k 并发压测峰值 `<= 256 MiB`）；**10k 轻量档总栈（Go + PG）`<= 512 MiB`**（PG `shared_buffers=128MB–256MB`）；**50k 基准压测档硬件基线 `4 vCPU / 8 GiB RAM`**（PG `shared_buffers=2GB`） | 无 JVM/重型常驻搜索进程；流式 I/O 解压与导出避免全包驻留内存；轻量档与 50k 压测档分档配额互不矛盾 |
| **前端交互与加载** | 三视图切换（`Edit / Split / Source`）、大文档打开 | **视图切换 `< 100ms`；`> 200 KiB` 或 `> 2,500` 块自动降级 `Source` 零卡顿** | 顶级块级脏区间局部序列化 + 大文档自动降级与视口虚拟化 |

### 6.2 容量估算模型（10k – 100k 文档）

假设单篇文档平均有效正文 `3 KiB`、平均每篇累积 `12` 个历史不可变 `NodeRevision`（启用 PostgreSQL TOAST `lz4`/`pglz` 透明压缩，压缩比约 `2.5:1`）、平均每 `4` 篇文档关联 `1` 份去重媒体资产（均大小 `250 KiB`）：

| 规模档位 | `nodes` + `node_links` | `node_revisions`（压缩后） | `node_search_index`（含 GIN + `pg_trgm`） | PostgreSQL 总库体积估算（含审计与预留） | 去重 `assets`（`MediaBlob`）存储估算 | 推荐实例规格、内存预算与连接池配置 |
| :--- | :---: | :---: | :---: | :---: | :---: | :--- |
| **10,000 篇文档**（个人轻量） | ~50 MiB | ~180 MiB | ~90 MiB | **~0.5 GiB** | ~0.6 GiB | `1–2 vCPU / 1–2 GiB RAM`（**总栈空闲 `<= 512 MiB`**）；PG `shared_buffers=128MB–256MB`；Go `pgxpool` `max=15` |
| **50,000 篇文档**（标准基准） | ~250 MiB | ~900 MiB | ~450 MiB | **~2.2 GiB** | ~3.0 GiB | `4 vCPU / 8 GiB RAM`（Go 空闲 `<= 80 MiB`）；PG `shared_buffers=2GB`、`work_mem=16MB`；Go `pgxpool` `max=32` |
| **100,000 篇文档**（高密知识库） | ~500 MiB | ~1.8 GiB | ~900 MiB | **~4.5 GiB** | ~6.0 GiB | `4–8 vCPU / 16 GiB RAM`；PG `shared_buffers=4GB`、`effective_cache_size=10GB`；Go `pgxpool` `max=50` |

> **关键容量约束与治理边界**：
> 1. **索引与并发连接拆分**：Go 后端将 `pgxpool` 逻辑划分为「在线请求池（约 70% 连接，短事务优先，设置 `statement_timeout = 15s`）」与「后台工作器池（约 30% 连接，承载异步同步、快照、导入切片与 GC）」，外加 **1 条独立非池化 `LISTEN` 专用连接**（`statement_timeout = 0`，供 `RealtimeHub` 与 `Async Search Indexer` 实时事件唤醒），防止批量导入或全量对账耗尽在线编辑连接，亦防止 `15s` 超时杀断 `LISTEN` 通道。
> 2. **大对象流式处理**：单文档正文写上限默认 `2 MiB`（可配至 `5 MiB`）；导入包与 Zip 导出严格采用流式 `archive/zip` 与限流并发（导出并发上限默认 `2`、暂存目录配额上限 `10 GiB`），避免单次 `2 GiB` 导入引发 Go 堆内存激增（OOM）。
> 3. **有界辅助表清理**：`realtime_events`（24h / 10k）、`sync_outbox_events`（7d / 100k）、`mcp_idempotency_keys`（24h）、`import_plans`（24h）与 `retired_share_slugs`（90d）均配有界清理任务，避免辅助表随运行年限无限膨胀。

### 6.3 可测试架构验证清单（Architecture Verification Criteria）

架构设计与后续工程实现进入发布门禁前，必须通过以下自动化与实景验证：

| 验证编号 | 验证领域 | 自动化 / 实景验证方法与通过标准 |
| :---: | :--- | :--- |
| **AV-01** | **无环分层与传输隔离** | 运行 `golangci-lint`（`depguard`）静态检查：`internal/domain/...` 零外层与基础设施依赖，`internal/transport/share` 与 `internal/transport/sandbox` 零引用 `internal/transport/http` 工作区会话包；校验通过率 `100%`。 |
| **AV-02** | **并发防环、防死锁、防写偏斜与 SSE 防乱序丢事件** | PostgreSQL 16 集成压测：① 20 并发执行 `A→B` 与 `B→A` 移动及双向跨空间含大媒体子树移动（验证锁外预复制不阻塞常规树写），零死锁、零环路、成环恒返 `HTTP 409 ERR_NODE_CYCLE_DETECTED`；② 20 并发建链与 1 路关闭 `allow_public_share` 竞争提交，提交后活跃分享数严格为 `0`；③ 制造 `T1(seq=1001)` 晚于 `T2(seq=1002)` 提交并发场景，验证 SSE 在线端与重连端均 `100%` 收到 `1001` 与 `1002`，零静默丢失。 |
| **AV-03** | **Profile B 三域隔离与启动自检** | ① 尝试配置 `*.sandbox.share.example.com` 或 `sandbox.app.example.com` 启动服务端，进程立即拒启报错；② 分别向 Share 与 Sandbox 监听端口请求 `/api/v1/spaces`、`/mcp`、`/login`、`/metrics`，100% 返回 `404`。 |
| **AV-04** | **HTML 产物双轨隔离、双作用域预览与即时 `410` 闭环** | 真实无头浏览器实测：① **私有工作区预览**：在默认 `strict_private` 空间打开单/多文件 HTML 产物返回 `200`，所有者登出后原 `workspace` 作用域 `render_token` 立即返回 `401`；② **横向与纵向隔离**：在轨道 A 同时打开两个不同空间多文件产物，向 `localStorage`/`IndexedDB`/`BroadcastChannel` 写入探针，断言彼此 `0` 共享且外连 `fetch`、`parent.document.cookie` 与 `allow-forms` `100%` 阻断；③ **公开分享收敛与即时 `410`**：验证公开分享侧 `iframe` 不含 `allow-same-origin` 且 `connect-src 'none'`，未授权内嵌产物默认封闭；撤销分享或改密后 `<= 1s` 内请求 `/s/{key}`、`/s/{key}/assets/*` 与 `/a/{render_token}/...` 全部返回 `HTTP 410` + `Cache-Control: no-store`。 |
| **AV-05** | **SSRF、信封加密与本地路径安全** | ① 对 `TTL=0` DNS 重绑定、`100.64.0.10`、`::ffff:127.0.0.1`、`64:ff9b::169.254.169.254`（NAT64）、`169.254.169.254` 及跨主机 `302` 重定向发起 Webhook/S3 拨号测试，`100%` 在 `NewSafeDialer` 阻断；验证生产态 `PublishTarget` 拒绝 `http://` 与 `insecure_skip_verify`；② 篡改数据库密文列跨行复制触发 AAD 校验失败；③ 在 `local_fs` 白名单子目录植入指向外部文件的符号链接，Go 1.24 `os.OpenRoot` `100%` 拒绝访问。 |
| **AV-06** | **主链路非阻塞、R1–R5 GC 保护与优雅停机** | ① 将 S3 目标指向 `60s` 黑洞端点，持续保存 `50` 次文档，主写延迟 `P95 <= 150ms` 且增幅 `<= 10%`；② 验证固定版本公开分享（`R3`）与在途快照/导出（`R4`）引用的 `assets` 历经延迟 GC 周期 `100%` 零误删；③ 发送 `SIGTERM` 验证 `<= 30s` 完成排空并主动释放 `sync_target_leases` 与 `external_publications.lease_owner`；强制 `SIGKILL` 后验证租约回收器复用同一 `idempotency_key` 重试收敛。 |
| **AV-07** | **50k 性能基准、分档内存预算与观测验证** | ① 在轻量 `10k` 档验证 Go + PG 总栈空闲 `<= 512 MiB`；② 在 `4 vCPU / 8 GiB RAM` 基准容器装入 `50,000` 篇中英文混合文档执行 `10` 并发检索 `60s`：全文检索 `P50 < 60ms`、`P95 < 150ms`，标题前缀 `P95 < 50ms`，Go 进程空闲 RSS `<= 80 MiB`（压测峰值 `<= 256 MiB`）；③ 验证 `/healthz`、`/readyz`（含 `snapshot_tools` 探测）、`/metrics` 与脱敏 `slog` JSON 输出无任何明文凭据。 |
