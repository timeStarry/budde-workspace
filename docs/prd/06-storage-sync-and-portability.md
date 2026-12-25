# 板块六：通用外部存储同步、灾备与开放可移植包 PRD

> 文档编号：`PRD-06`  
> 对应文件：`docs/prd/06-storage-sync-and-portability.md`  
> 所属层级：左移分层（Shift Left）`L2`（外部存储集成、灾备与开放可移植层，无侵入服务于 `L0/L1` 核心域）  
> 适用范围：**Budde Workspace** 通用外部存储与同步目标服务提供者接口（Service Provider Interface, SPI）、双模式同步（可读镜像与全量快照）、开放可移植工作区包规范（Portable Workspace Bundle v1.0）及通用导入流程

---

## 1. 模块定位、架构边界与零锁定原则

### 1.1 目标与核心价值

个人知识与协作工作区的长期可信度，取决于用户是否随时拥有完整、可读且脱离宿主程序依然可用的数据主权。本模块为 **Budde Workspace** 定义标准化的外部存储同步、灾备恢复与双向数据可移植能力，兑现**零锁定（Zero Lock-In）**承诺：

1. **存储厂商中立**：通过服务提供者接口（SPI）抽象外部存储介质，v1 原生提供 `s3_compatible`（S3 兼容对象存储）与 `local_fs`（本地文件系统/挂载目录）两类通用驱动，不耦合任何特定云商、硬件设备或私有基础设施。
2. **数据双形态保障**：同时满足**可读镜像（Readable Mirror）**的日常只读查阅、离线审阅与纯文本留存诉求，以及**全量快照备份（Full Snapshot Backup）**的整库灾难恢复与时间点回滚诉求。
3. **开放可移植契约**：定义版本化的**开放可移植工作区包（Portable Workspace Bundle）**规范，作为导出归档、镜像目录与外部迁移脚本接入的唯一标准契约，彻底隔离第三方专有格式复杂度。
4. **安全可控导入**：所有导入流程强制经过**预检演练（Dry-Run）**、**批次级幂等性（Batch-Scoped Idempotency）**控制与**一键批次撤回（One-Click Batch Rollback）**，杜绝误导入污染既有工作区或静默覆盖后续修订。

### 1.2 核心不变式对齐（与板块 00–05 一致性约束）

| 关联板块 | 核心不变式 | 本模块承接约束 |
| :--- | :--- | :--- |
| `01` 核心文档域（L0） | 每个 `Node` 拥有不可变通用唯一按时间排序标识符（ULID）；支持任意层级文档嵌套子文档（`parent_id` 递归树，最大深度 `32`，无纯文件夹节点）；`sort_order` 为 Base62 分数索引字符串 | 可读镜像与可移植包统一采用规范叶/分支路径映射，无损表达“自身包含正文且挂载子节点”的递归文档，导出与回导后 `id`（ULID）、`parent_id` 与分数索引 `sort_order` 保持一致；超深路径自动折叠并保留真实 `parent_id` |
| `02` 编辑器与 HTML 产物（L0） | 标准 Markdown 与沙箱化互动式 HTML 产物（HTML Artifact）并列为一等节点；媒体按 `(space_id, sha256)` 空间内去重，正文引用 `assets/<sha256_prefix_2>/<sha256>.<ext>`；两阶段垃圾回收（GC）保护集合 `R1–R5` | 镜像与导出包同时承载 `.md`、独立或包级 `.html` 与去重 `assets/`，沿用 `assets/<sha256_prefix_2>/<sha256>.<ext>` 命名；导入的 HTML Artifact 严格复用 `PRD-02` 归档安全护栏并强制锁定 `csp_profile = "strict_offline"`；导出与全量快照期间注册 `R4` GC 保护锁 |
| `03` 生命周期管理（L1） | `NodeLifecycle` 以 `1:0..1` 正交附着于任意 `Node`（支持 `markdown` / `html_artifact` / `note_card`）；纯文档零工作流字段；`ItemType -> LifecycleStage` 严格按 Space 隔离 | 前导元数据（YAML Frontmatter）与 `workspace.manifest.json` 严格对齐 `PRD-03` 字段集与 `spaces[].lifecycle_schema` 空间隔离结构；纯文档严禁输出 `lifecycle` 字段 |
| `04` AI 原生与 MCP（L1） | 原生流式 HTTP 模型上下文协议（Streamable HTTP MCP）服务端、空间作用域 API 令牌、修订号乐观并发控制（Optimistic Concurrency Control, OCC） | 导入更新与批次撤回均严格遵守 `current_revision` 乐观锁防静默覆盖；外部存储凭据永不向 MCP 暴露，MCP 默认禁止修改同步配置、访问本地目录或绕过 Dry-Run 导入 |
| `05` 分享与发布（L1/L2） | Space 级出站策略（Egress Policy：`allow_public_share`、`allowed_publish_targets`）在 UI、API 与 MCP 统一强制；撤销即刻返回 `HTTP 410 Gone`；出站 HTTP 默认 Fail-Closed SSRF 防护 | `readable_mirror` 同步目标支持按 Space 白名单选择作用域，将 `strict_private` 空间纳入外部明文镜像须显式确认 `confirm_strict_private_mirror: true`；`full_snapshot` 强制覆盖 `all_spaces` 并推荐启用 `age` 公钥加密；导入新建 Space 时默认强制 `allow_public_share = false`；`s3_compatible` 端点与 `PRD-05` 采用同一套默认 Fail-Closed SSRF 防护 |
| UI 布局基线 | 飞书精准日光语义配色令牌、对称 `42px` 左右停靠栏（Dock Rail）、`40px` 多文档标签栏、`248px` 单空间递归树、`38px` 紧凑文档顶栏（`Edit \| Split \| Source`）、`288px` 按需右侧停靠面板、`26px` 底部状态栏 | `26px` 底部状态栏常驻轻量化同步健康指示；同步摘要与快捷操作可在 `288px` 按需右侧面板展开，完整仪表板与导入导出向导在主工作区以语义令牌呈现，不打断已打开的文档标签页 |

> **跨模块生命周期口径说明**：本模块中 `NodeLifecycle` 与 `spaces[].lifecycle_schema` 的序列化契约以 `PRD-03`（`status` / `item_type_slug` / `stage_slug` / `previous_*` / `is_pinned` / `review_*` 与空间级 `ItemType -> LifecycleStage` 嵌套模型）作为唯一权威事实来源。

### 1.3 架构非阻塞与信任边界

- **主链路非阻塞（Non-Blocking Write Path）**：所有外部存储同步、增量对账、全量快照与 Zip 打包均由独立的后台异步同步工作器（Async Sync Worker）完成，绝不阻塞主工作区的文档保存、修订提交、搜索索引或 MCP 工具调用。
- **单向主权原则（v1）**：v1 外部存储同步严格采用单向导出镜像/备份（`one_way_export`），PostgreSQL 数据库与空间隔离的 `MediaBlob` 资产池为唯一权威数据源（Single Source of Truth, SSOT）。外部目录的手动编辑不会自动反向覆盖主库，数据回流统一经由受控的导入流程或显式快照恢复流程完成。
- **凭据隔离原则**：外部存储访问凭据在服务端采用实例主密钥信封加密持久化，API 仅支持写入与脱敏回显（如仅展示 `access_key_id` 后 4 位），严禁写入应用日志、错误追踪、同步事件表或导出包。

---

## 2. 通用外部存储与同步目标 SPI

### 2.1 SPI 抽象接口与能力声明

后端通过统一的 `SyncTargetDriver` 接口隔离底层存储实现，驱动注册表按 `driver_type` 动态路由：

```go
type SyncTargetDriver interface {
    DriverType() string
    Capabilities() DriverCapabilities
    ValidateConfig(rawConfig json.RawMessage) error
    TestConnection(ctx context.Context, cfg DecryptedTargetConfig) (ConnectionCheckResult, error)
    PutObject(ctx context.Context, key string, body io.Reader, size int64, opts PutOptions) (ObjectMeta, error)
    GetObject(ctx context.Context, key string) (io.ReadCloser, ObjectMeta, error)
    HeadObject(ctx context.Context, key string) (ObjectMeta, error)
    DeleteObject(ctx context.Context, key string) error
    ListObjects(ctx context.Context, prefix string, cursor string) (ObjectListPage, error)
}
```

**能力声明矩阵（`DriverCapabilities`）**：

| 能力字段 | `s3_compatible`（v1） | `local_fs`（v1） | `webdav` / `git`（未来扩展预留） |
| :--- | :---: | :---: | :---: |
| `supports_etag` | 是（单段 MD5 + 自定义 `SHA-256` 元数据头） | 否（本地计算 `SHA-256` + `mtime/size` 快速缓存） | 由驱动实现声明 |
| `supports_custom_metadata` | 是（`x-amz-meta-budde-sha256`） | 否（依赖库内 `SyncRemoteState` 与本地统计缓存） | 由驱动实现声明 |
| `supports_multipart_upload` | 是（默认分片 `16 MiB`） | 不适用（流式临时文件写入） | 由驱动实现声明 |
| `supports_atomic_rename` | 否（先写新键再删旧键） | 是（同文件系统临时文件 `fsync` + 原子 `rename`） | 由驱动实现声明 |
| `supports_prefix_list` | 是（分页 `ListObjectsV2`） | 是（根受限目录递归遍历） | 由驱动实现声明 |

### 2.2 v1 内置驱动一：`s3_compatible`（S3 兼容对象存储）

面向所有遵循 Amazon S3 HTTP API 规范的对象存储服务（包括公有云对象存储与自托管 S3 兼容服务）。

| 配置字段 | 类型 | 必填 | 说明与校验规则 |
| :--- | :--- | :---: | :--- |
| `endpoint` | `string` | 是 | 标准 HTTP/HTTPS 端点 URL（如 `https://s3.example.com`），强制校验协议头与合法主机名，受默认开启的 SSRF 防护策略约束 |
| `region` | `string` | 是 | 区域标识（如 `us-east-1`、`auto` 或兼容服务端约定值） |
| `bucket` | `string` | 是 | 目标存储桶名称，符合 S3 桶命名规范 |
| `prefix` | `string` | 否 | 可选对象键前缀（如 `budde-mirror/`），规范化移除前导 `/`、补齐尾部 `/`，禁止包含 `..` 或控制字符 |
| `access_key_id` | `string` | 是 | 加密落盘；回显仅展示脱敏值 |
| `secret_access_key` | `string` | 是 | 加密落盘；永不回显，编辑时留空表示保持原值 |
| `addressing_style` | `enum` | 是 | `path_style` 或 `virtual_hosted_style`（默认 `path_style`，最大化兼容自托管与无泛域名解析环境） |
| `use_tls` | `boolean` | 否 | 默认 `true`；允许显式设为 `false` 用于经 `BUDDE_SYNC_ALLOWED_CIDRS` 放行的受信内网端点，UI 展示非加密风险提示 |
| `custom_ca_pem` | `string` | 否 | 可选 PEM 格式自定义根证书链，用于私有 CA 签发的 TLS 端点校验 |
| `insecure_skip_verify` | `boolean` | 否 | 默认 `false`；仅在显式勾选高风险确认后允许启用，并记录审计事件 |
| `part_size_mb` | `integer` | 否 | 分段上传单片大小，范围 `5–128`，默认 `16` |
| `max_concurrency` | `integer` | 否 | 单任务并发上传数，范围 `1–16`，默认 `4` |
| `request_timeout_sec` | `integer` | 否 | 单请求超时秒数，范围 `10–600`，默认 `60` |

**默认开启的出站 SSRF 防护（Fail-Closed，对齐 `PRD-05 §6.2.3`）**：
1. 保存配置、执行 `TestConnection` 与每次同步请求前，先解析 `endpoint` 域名并对全部 IPv4/IPv6 地址执行默认阻断校验：默认拒绝回环地址（`127.0.0.0/8`、`::1`）、链路本地与云元数据地址（`169.254.0.0/16`、`fe80::/10`）、私有网段（`10.0.0.0/8`、`172.16.0.0/12`、`192.168.0.0/16`、`fc00::/7`）、`0.0.0.0/8` 及多播地址。
2. 自托管管理员若需连接内网 S3 兼容存储，必须在服务端环境变量 `BUDDE_SYNC_ALLOWED_CIDRS` 中显式声明允许放行的私网网段白名单，禁止通过 Web UI 或 API 参数绕过。
3. **拨号期 IP 复核与重定向拦截**：HTTP 传输层在建立 TCP 连接（自定义 `DialContext`）时复核最终拨号目标 IP，彻底防范 DNS 重绑定（DNS Rebinding）；客户端默认禁止自动跟随跨主机 `3xx` 重定向。
4. **反探测脱敏**：触发 SSRF 拦截时统一返回标准错误码 `ERR_SYNC_ENDPOINT_FORBIDDEN`（不回显内网探测耗时、端口状态或原始套接字错误细节），且 `TestConnection` 仅限 `admin:storage` 角色调用。

### 2.3 v1 内置驱动二：`local_fs`（本地文件系统镜像目标）

面向本机磁盘目录、容器挂载卷或操作系统层已挂载的网络文件系统路径，仅通过标准操作系统文件 API 读写，不引入任何硬件或厂商专有协议。

| 配置字段 | 类型 | 必填 | 说明与校验规则 |
| :--- | :--- | :---: | :--- |
| `root_path` | `string` | 是 | 目标绝对路径；经路径规范化与符号链接解析后**必须**严格位于服务端环境变量 `BUDDE_ALLOWED_LOCAL_SYNC_ROOTS` 允许的根目录白名单内 |
| `atomic_write` | `boolean` | 否 | 默认 `true`；先写入同目录 `.budde-tmp-<ulid>` 临时文件并执行 `fsync`，再原子 `rename` 替换目标文件 |
| `dir_mode` / `file_mode` | `string` | 否 | POSIX 权限掩码，默认 `0750` / `0640`（Windows 忽略 POSIX 位） |
| `preserve_mtime` | `boolean` | 否 | 默认 `true`；将镜像文件的修改时间对齐为 `Node.updated_at` |
| `delete_mode` | `enum` | 否 | `hard_delete`（默认，同步删除已移除文档对应的远端文件）或 `move_to_trash`（移至 `<root_path>/.budde-deleted/<date>/` 保留防误删） |

**运行时防符号链接竞争逃逸（TOCTOU 防护）**：
- 仅在配置校验阶段调用 `filepath.EvalSymlinks` 不足以抵御挂载卷内子目录在运行期被替换为符号链接的检查与使用时间差（Time-of-Check to Time-of-Use, TOCTOU）攻击。
- `local_fs` 驱动对 `root_path` 内全部目录遍历、打开、写入、重命名与删除操作，**必须**采用根受限文件系统原语（POSIX 平台使用 `openat` + `O_NOFOLLOW` 逐级锚定或 Go `os.Root` 根沙箱句柄；Windows 平台打开句柄时禁用重解析点跟随并在根句柄内校验规范路径），遇到任意指向白名单外的符号链接或越界路径立即拒绝并记录审计告警。

### 2.4 未来扩展预留缝（WebDAV / Git）

为避免 v1 过度设计并确保后续平滑扩展，仅在数据模型与接口层保留最小扩展缝：

1. **驱动类型与配置隔离**：`sync_targets.driver_type` 使用字符串枚举扩展点，`driver_config_encrypted` 保存版本化驱动配置 JSON。
2. **方向声明预留**：`sync_targets.direction` 在 v1 仅接受 `one_way_export`，为后续引入双向或拉取型驱动保留字段语义，但 v1 **不实现** WebDAV 协议栈、Git 仓库对象管理、提交图构建或三方冲突合并。
3. **版本标识预留**：远端状态表同时保留 `remote_etag` 与 `remote_version_id`，未来接入支持提交哈希或版本 ID 的目标时无需破坏主表结构。

### 2.5 核心领域实体模型

| 实体 | 核心字段 | 说明与约束 |
| :--- | :--- | :--- |
| `SyncTarget` | `id` (ULID), `name`, `driver_type` (`s3_compatible` \| `local_fs`), `mode` (`readable_mirror` \| `full_snapshot`), `direction` (`one_way_export`), `scope_mode` (`all_spaces` \| `selected_spaces`), `space_ids` (ULID[]), `on_space_trash` (`delete_mirror` \| `archive_mirror`), `link_render_mode` (`raw_wikilink` \| `relative_markdown_readonly`), `enabled`, `status` (`idle` \| `running` \| `degraded` \| `auth_error` \| `paused`), `needs_full_reconcile` (bool), `last_outbox_id` (BIGINT), `debounce_sec`, `reconcile_cron`, `retention_policy_json`, `encryption_policy_json`, `driver_config_encrypted`, `last_run_at`, `created_at`, `updated_at` | **硬约束**：`mode == "full_snapshot"` 时强制 `scope_mode == "all_spaces"` 且 `space_ids == []`（否则返回 `HTTP 422 ERR_SNAPSHOT_REQUIRES_ALL_SPACES`）。同一工作区允许并存多个目标（例如目标 A 负责实时可读镜像至本地挂载目录，目标 B 负责每日 `age` 加密全量快照至 S3） |
| `SyncRun` | `id` (ULID), `target_id`, `trigger` (`debounce_event` \| `scheduled_reconcile` \| `scheduled_snapshot` \| `manual`), `status` (`queued` \| `running` \| `succeeded` \| `partial_failed` \| `failed` \| `cancelled`), `started_at`, `finished_at`, `duration_ms`, `added_count`, `updated_count`, `deleted_count`, `skipped_count`, `error_count`, `bytes_transferred`, `error_summary` | 记录每次执行的完整可观测指标与起止耗时 |
| `SyncRemoteState` | `target_id`, `entity_type` (`node` \| `asset` \| `space_meta` \| `snapshot_manifest`), `entity_id`, `space_id`, `remote_key`, `content_sha256`, `remote_etag`, `remote_version_id`, `node_revision`, `synced_at` | 联合主键 `(target_id, entity_type, entity_id)`；支撑节点重命名/移动/跨空间迁移时的旧路径追踪、增量对比与对账修复 |
| `SyncOutboxEvent` | `id` (BIGSERIAL), `space_id`, `source_space_id` (可空), `entity_type` (`node` \| `asset` \| `space`), `entity_id`, `event_type` (`upsert` \| `delete` \| `reparent` \| `space_slug_changed` \| `space_trashed`), `payload_json`, `occurred_at` | 业务事务内与主数据同事务落盘（Transactional Outbox）。各 `SyncTarget` 独立维护消费水位 `last_outbox_id`。表实施全局保留上限（默认 `7 天` 或最多 `100,000` 条，先到者触发裁剪），裁剪前将滞后目标标记为 `needs_full_reconcile = true`，彻底防止长期暂停目标导致 Outbox 无限膨胀 |
| `SyncErrorLog` | `id` (ULID), `run_id`, `target_id`, `entity_type`, `entity_id`, `remote_key`, `error_code`, `http_status`, `message_sanitized`, `retry_count`, `created_at` | 存储脱敏后的逐项错误明细，供仪表板检索与排障 |
| `ImportSourceMapping` | `space_id` (ULID), `source_system` (`string`), `source_id` (`string`), `node_id` (ULID), `last_batch_id` (ULID), `updated_at` | 联合唯一键 `(space_id, source_system, source_id)`；作为 `L2` 扩展表承载外部迁移源标识与内部不可变 `Node.id` 的映射，保持 `L0` `Node` 核心表纯净无外部导入字段污染 |

---

## 3. 双模式同步与灾备机制

### 3.1 双模式定位对比

| 维度 | 模式 A：Readable Mirror（可读目录树镜像） | 模式 B：Full Snapshot Backup（全量快照备份） |
| :--- | :--- | :--- |
| **核心目的** | 脱离软件直接可读、可检索、可离线审阅的明文目录镜像 | 整库灾难恢复（Disaster Recovery）、误删整空间回滚、跨服务器迁移 |
| **作用范围** | `all_spaces` 或 `selected_spaces`（将 `strict_private` 空间纳入明文镜像须二次确认 `confirm_strict_private_mirror: true`） | **强制 `all_spaces`**（逻辑整库备份，严禁配置为部分空间以防作用域误导与越权外泄） |
| **包含内容** | 按 Space 组织的递归 `.md` / `.html` 文档树、YAML Frontmatter、空间内去重相对路径 `assets/`、`_space.yaml` | PostgreSQL 逻辑一致转储（全部业务表 + 迁移版本）+ 按加密代际隔离的去重 `assets_cas/` + 快照清单 |
| **触发机制** | 变更去抖批处理（默认 `30s`）+ 定时实体标签（Entity Tag, ETag）/ `SHA-256` 对账（默认每日） | 定时 Cron 调度（默认每日）+ 手动触发 |
| **删除与保留** | 镜像同步最新状态（`local_fs` 可选移入 `.budde-deleted/`） | 多版本时间点保留策略（GFS：日/周/月保留数）+ 延迟安全 GC |
| **客户端加密** | 不适用（定位为人类可读明文镜像；高敏 `strict_private` 空间建议排除出明文镜像，改由加密全量快照保障） | 原生支持可选 `age` 公钥客户端加密（零信任，服务端不存私钥） |
| **目标恢复时间（参考）** | 分钟级（经由 Portable Bundle 导入器恢复单文档或单空间） | 分钟至十分钟级（标准 CLI 整库还原 + 资产回填） |

### 3.2 模式 A：Readable Mirror（可读目录树镜像）

#### 3.2.1 统一规范路径映射规则（`canonical_leaf_or_index`）

因为 Budde Workspace 的 `L0` 不变式规定**任意 Markdown 文档或 HTML Artifact 均可递归承载子节点，不存在纯文件夹节点**，v1 全链路（Readable Mirror 与 Portable Workspace Bundle）**统一锁定单一规范映射规则 `canonical_leaf_or_index`**，彻底消除多布局并存带来的路径深度分裂与迁移复杂度：

1. **Space 根目录**：`<prefix>/<space_slug>/`，内置 `<space_slug>/_space.yaml`（记录 `id`、`name`、`slug`、`description`、`icon`、`policy_preset`、`egress_policy`、`enabled_modules`）及 `<space_slug>/assets/`（该 Space 独立的去重媒体目录）。
2. **无子节点的 Markdown 文档与想法卡（Leaf `markdown` / `note_card`）**：
   - 映射为：`<parent_dir>/<slug>.md`（`note_card` 同样以标准 `.md` 文件输出并在 Frontmatter 标注 `node_kind: "note_card"`，确保离线文本阅读器直接可读）。
3. **拥有子节点的 Markdown 文档（Branch `markdown`）**：
   - 映射为：`<parent_dir>/<slug>/index.md`
   - 其全部活跃子节点递归放置于 `<parent_dir>/<slug>/` 目录下。
4. **交互式 HTML 产物（`html_artifact`）**：
   - 无子节点且为单文件（`bundle_kind = single_file`）：`<parent_dir>/<slug>.html` + 伴生元数据 `<parent_dir>/<slug>.meta.yaml`；
   - 多文件包（`bundle_kind = multi_file`）或拥有子节点：主入口映射为 `<parent_dir>/<slug>/index.html`，伴生元数据为 `<parent_dir>/<slug>/_artifact.meta.yaml`，私有静态资源固定隔离于 `<parent_dir>/<slug>/_bundle/`，子节点正常映射为 `<parent_dir>/<slug>/<child_slug>.md` 或 `<parent_dir>/<slug>/<child_slug>/index.md`，确保 Artifact 资源与子文档目录绝不冲突。

**节点形态转换、分支改名与子树扇出规则**：
- 当原本为叶子节点 `<dir>/architecture.md` 的文档新增第一个子节点（叶子 → 分支）、分支退化为叶子、或分支节点的 `title`/`slug`/`parent_id` 发生变更时，增量规划器必须沿 `parent_id` 展开该节点及其**全部活跃后代子树**，统一按**先增后删两阶段顺序**执行：
  1. 重新计算整棵受影响子树的目标路径及相对 `assets/` 路径层级，上传全部新对象键；
  2. 确认新路径写入并原子更新 `SyncRemoteState`；
  3. 删除全部失效旧对象键（`local_fs` 同时按自底向上顺序清理空目录）。
- 该顺序保证任何故障时刻远端均不会同时丢失两份文件，且不会遗留旧路径孤儿目录。

**回收站、跨空间迁移与空间状态同步规则**：
- **节点软删除与恢复**：节点进入回收站（`deleted_at IS NOT NULL`）视为从可读镜像移除（遵循目标删除策略 `hard_delete` 或 `move_to_trash`）；从回收站恢复时写入 `upsert` 事件重新同步。
- **跨空间移动（防敏感明文残留）**：当节点或整棵子树从 `Space A` 跨空间迁移至 `Space B` 时，业务事务在同一数据库事务中同时向 `SyncOutboxEvent` 写入两类事件：针对 `source_space_id = Space A` 的子树 `delete` 事件（列出全部移出节点的 `entity_id`）以及针对 `space_id = Space B` 的子树 `upsert` 事件。若同步目标仅包含 `Space A` 而排除 `Space B`，消费器在单个去抖周期内即从远端彻底清除移出的敏感文档，杜绝跨空间明文残留。
- **空间归档（`archived`）**：保持现有镜像目录只读留存，不触发删除也不再接受新写入；取消归档后恢复增量同步。
- **空间软删除（`trashed`）**：立即停止向该空间前缀写入新内容，并按目标 `on_space_trash` 策略（默认 `delete_mirror`，可选 `archive_mirror` 移至 `_archived_spaces/<slug>_<date>/`）处置远端目录。
- **空间 `slug` 重命名**：触发 `space_slug_changed` 事件，按“全量上传至新前缀 → 更新 `SyncRemoteState` → 删除旧前缀”安全迁移。

#### 3.2.2 确定性文件名生成、冲突消解与路径总长护栏

为保证跨操作系统（Windows / macOS / Linux）与 S3 兼容对象存储（单键上限 `1024` UTF-8 字节）在支持 `PRD-01` 最大 `32` 层递归树且含中文标题时永不溢出，执行以下确定性算法：

1. **字符规范化**：对 `Node.title` 执行 Unicode `NFC` 规范化；将路径非法字符（`/`、`\`、`:`、`*`、`?`、`"`、`<`、`>`、`|` 及 ASCII 控制字符 `0x00–0x1F`）替换为 `-`；压缩连续空白与连字符，剔除首尾 `.` 与空格。
2. **单段长度与空值回退**：单段 slug 截断至不超过 **`48` 个 Unicode 字符且不超过 `120` UTF-8 字节**（按完整 Unicode 码点截断）；若清理后为空，回退为 `untitled`。
3. **保留名避让**：若规范化结果（忽略大小写）命中 `index`、`assets`、`_bundle`、`_deep`、`_space`、`_artifact.meta`、`workspace.manifest` 或 Windows 设备保留名（`CON`, `PRN`, `AUX`, `NUL`, `COM1`–`COM9`, `LPT1`–`LPT9`），自动追加 `--<ulid_last_6_lower>`。
4. **同级重名确定性消解**：
   - 在同一父目录内按小写折叠键（`strings.ToLower(slug)`）检测冲突，防止大小写不敏感文件系统互相覆盖；
   - 冲突集合按 `(created_at ASC, id ASC)` 排序：最早创建的节点保留裸名 `<slug>`，其余同名节点命名为 `<slug>--<ulid_last_6_lower>`。因后缀源自不可变 `ULID`，增删其他兄弟节点不会引起既有节点连锁改名。
5. **路径总长溢出折叠护栏（Path Budget Guardrail）**：
   - 设定跨平台安全路径预算：`local_fs` 相对 `root_path` 的完整路径长度 `≤ 200` 字符（为宿主机 `root_path` 前缀留足 Windows `260` 字符安全余量）；`s3_compatible` 完整对象键（含 `prefix`）`≤ 900` UTF-8 字节（安全低于 S3 `1024` 字节与 Linux `PATH_MAX` 上限）。
   - 当某节点的递归拼接路径即将超出预算时，规划器自动将该节点（及其超深子树）确定性折叠至 `<space_slug>/_deep/<id_last_8_lower>/<slug>.md`（分支节点为 `<space_slug>/_deep/<id_last_8_lower>/<slug>/index.md`），同时在 YAML Frontmatter 与 `workspace.manifest.json` 中**原样保留真实的 `parent_id`**。该机制确保深至 `32` 层的全中文递归树在任何平台与对象存储上均 100% 确定性落盘且无损可回导。

#### 3.2.3 YAML Frontmatter、相对资源与双链输出规则

每份镜像输出的 Markdown 文件顶部均包含完整、结构化的 YAML Frontmatter（与 `PRD-01/02/03` 字段完全对齐）；HTML Artifact 在同目录生成轻量伴生元数据文件 `<slug>.meta.yaml`（分支/多文件包模式为 `<slug>/_artifact.meta.yaml`），不破坏原始 `.html` 渲染结构。

```yaml
---
budde_schema: "budde.node.v1"
id: "01J8XK9M4P7Q2R5S8T0V1W2X3Y"
space_id: "01J8XJ00000000000000000001"
parent_id: "01J8XK11111111111111111111"
node_kind: "markdown"
title: "架构演进与数据契约"
icon:
  type: "lucide"
  value: "file-text"
tags:
  - "architecture"
  - "storage"
sort_order: "a1"
current_revision: 14
created_at: "2026-12-10T08:15:00Z"
updated_at: "2026-12-25T14:22:30Z"
# 仅当节点显式挂载 NodeLifecycle (1:0..1) 时输出以下块；纯文档严禁包含 lifecycle 字段
lifecycle:
  status: "active"
  item_type_slug: "feature"
  stage_slug: "in-progress"
  previous_status: null
  previous_stage_slug: null
  is_pinned: false
  pinned_at: null
  review_mode: "inherit"
  review_days_override: null
  last_reviewed_at: "2026-12-24T09:00:00Z"
  entered_stage_at: "2026-12-20T09:00:00Z"
  completed_at: null
  archived_at: null
  created_at: "2026-12-12T09:00:00Z"
---
```

**相对 `assets/` 路径规则（与 `PRD-02 §5.1` 统一）**：
- Space 内所有去重媒体文件统一存放于 `<space_slug>/assets/<sha256_prefix_2>/<sha256>.<ext>`，与 `PRD-02 §5.1` 的完整 SHA-256 分桶命名规范字节级一致，彻底消除截断哈希碰撞与单目录文件数膨胀（原始文件名完整保存于 `MediaBlob.original_filename` 及下载头）。
- Space 根目录下的文档（深度 `0`）正文引用保持 `assets/<sha256_prefix_2>/<sha256>.<ext>` 零重写；位于子目录深度 `d`（含 `_deep/<id8>/`）的文档在镜像/导出时按深度补齐相对前缀（如 `../../assets/<sha256_prefix_2>/<sha256>.<ext>`），确保离线 Markdown 阅读器直接显示图片；导入时自动剥离前导 `../` 还原为标准 `assets/<sha256_prefix_2>/<sha256>.<ext>`。

**内部双向链接输出策略（消除重命名写放大）**：
- `raw_wikilink`（**默认策略**）：镜像与便携包均直接保留权威原文 `[[ULID]]` / `[[ULID#heading-slug|Alias]]`，严格遵守 `PRD-01 §4.1` 重命名零改写原则——任一父节点重命名、移动或形态转换时，无需重写并重传所有引用它的文档正文。
- `relative_markdown_readonly`（可选只读浏览策略，仅用于 Readable Mirror 目标）：将正文双链渲染为当前快照可点击的相对链接 `[显示标题](./child-doc.md#heading-slug)`，同时在 Frontmatter 写入结构化 `outbound_links` 索引 `[{ "occurrence_index": 0, "relative_target": "./child-doc.md", "target_id": "<ULID>", "heading_anchor": "heading-slug", "label": "显示标题" }]`。该模式在目标界面明确标注为只读浏览友好选项，并提示：被引用文档改名或移动将触发反向链接文档同步重传，回导时优先依据 `outbound_links[].target_id` 还原不可变 `ULID`。

#### 3.2.4 去抖批处理、Per-Target 互斥租约与定时 ETag 对账

```mermaid
flowchart LR
    A["主库事务提交 (Node / Asset / Tree / Cross-Space 变更)"] --> B["同事务写入 SyncOutboxEvent"]
    B --> C["主业务立即返回成功 (非阻塞)"]
    B -. 异步消费 .-> D["去抖聚合窗口 (默认 30s, 最大等待 120s)"]
    D --> E["获取 Per-Target 执行租约"]
    E --> F["增量规划器 (子树扇出 / 路径折叠 / 相对资源重写)"]
    F --> G["SPI 并发传输 (先写新键再删旧键)"]
    G --> H["更新 SyncRemoteState / last_outbox_id / SyncRun"]
    I["定时对账调度器 / 手动 Reconcile / Outbox 裁剪降级"] --> E
    E -. 对账路径 .-> J["列举远端清单与 ETag / x-amz-meta-budde-sha256"]
    J --> K["对比本地权威状态 (补齐缺失 / 清理孤儿)"]
    K --> G
```

1. **Per-Target 串行执行租约（Exclusive Execution Lease）**：同一 `SyncTarget` 上的去抖同步、定时对账、手动对账、全量快照与快照 GC 在执行前必须获取基于 PostgreSQL 事务/会话租约表的排他锁（按 `target_id` 隔离），防止并发作业交错覆写 `SyncRemoteState` 或令 GC 误删在途上传对象。
2. **去抖批处理（Debounce Batching）**：Worker 监听 `SyncOutboxEvent`，针对同一 `(target_id, entity_id)` 在 `debounce_sec` 窗口内（默认 `30s`，可配 `10s–300s`）发生的连续编辑合并为单次最终状态上传，并设置最大等待上限 `max_batch_wait_sec = 120s`。若目标的 `needs_full_reconcile == true`（例如暂停时间超过 Outbox 保留水位），Worker 自动跳过已裁剪的增量事件并转为执行一次完整对账追平。
3. **定时 ETag / `SHA-256` 对账（Scheduled Reconciliation）**：
   - S3 多段上传返回的 `ETag` 并非文件整段 MD5（常形如 `<md5>-<part_count>`）。因此所有经 SPI 上传至 S3 的对象**必须**附带自定义元数据头 `x-amz-meta-budde-sha256` 存储完整 `SHA-256`。
   - 对账阶段优先比对 `SyncRemoteState.remote_etag` 与 `ListObjectsV2` 返回的 `ETag` 快速过滤；当 `ETag` 缺失、变化或存在漂移时，通过 `HeadObject` 核验 `x-amz-meta-budde-sha256`（`local_fs` 结合 `size + mtime` 缓存与按需 `SHA-256` 校验），精确补齐漏传对象并清理孤儿对象。

### 3.3 模式 B：Full Snapshot Backup（全量快照备份）

#### 3.3.1 快照存储结构、加密代际隔离与一致性视图

全量快照强制覆盖整个工作区（`scope_mode = all_spaces`），将数据库逻辑转储与内容寻址媒体库分离存放，避免每日全量打包重复上传 GB 级资产，并通过**加密代际前缀**彻底隔离不同加密密钥下的密文资产：

```text
<prefix>/snapshots/
├── assets_cas/
│   ├── plain/                          # encryption_mode = none 时的明文代际
│   │   └── a3/
│   │       └── a3f9c0...e12.bin
│   └── age_7f3c91a0b4e2/               # encryption_mode = age 时的公钥集合指纹代际
│       └── a3/
│           └── a3f9c0...e12.age
├── runs/
│   ├── 2026-12-25T020000Z_01JQ.../
│   │   ├── database.pgdump.zst(.age)   # PostgreSQL 逻辑一致性转储（zstd 压缩 + 可选 age 加密）
│   │   └── snapshot.manifest.json      # 快照清单（含加密代际指纹、Schema 版本、校验和与资产列表）
│   └── 2026-12-26T020000Z_01JQ.../
└── latest.json                         # 指向最近一次校验通过的快照指针
```

**原子一致性快照执行顺序（杜绝 PG/CAS 时间点撕裂）**：
1. 获取该 `SyncTarget` 的 Per-Target 执行租约，并向 `PRD-02 §5.4` 的受保护引用集合 **`R4`** 登记活跃快照作业锁（锁定期间后台资产 GC 禁止物理清除任何活跃或待清理 `MediaBlob`）。
2. 开启单个 PostgreSQL `REPEATABLE READ READ ONLY` 只读事务快照（通过 `pg_export_snapshot()` 共享至转储会话），确保不在主库产生写锁，且**数据库转储与所需 `MediaBlob` 哈希清单源自同一一致性事务时间点**；自动排除短期易失表（临时会话、过期导入预检暂存），完整保留全部业务表、历史 `NodeRevision`、评论、`ShareLink`、`NodeLifecycle`、空间配置与迁移版本号 `schema_migration_version`。
3. 计算当前加密代际前缀 `cas_gen`（明文为 `plain`，`age` 加密为 `age_<key_fingerprint_12>`，其中 `key_fingerprint_12` 为排序后全部配置 `age1...` 公钥拼接串的 `SHA-256` 前 12 位小写十六进制字符）。遍历同一事务快照内查出的全部引用资产，仅上传 `assets_cas/<cas_gen>/<xx>/<sha256>.*` 中尚不存在的对象键并校验摘要。
4. 流式上传 `database.pgdump.zst[.age]` 与包含 `encryption_mode`、`encryption_key_fingerprint`、`asset_cas_prefix`、`schema_migration_version` 及全部资产校验和的 `snapshot.manifest.json`；全部对象写入校验通过后最后更新 `latest.json`，随后释放 `R4` 作业锁与执行租约。

#### 3.3.2 保留策略与安全垃圾回收（Retention & GC）

- **GFS 保留策略配置**：支持组合设定 `keep_daily`（默认 `7`）、`keep_weekly`（默认 `4`）、`keep_monthly`（默认 `6`）及硬上限 `max_snapshots`。
- **两阶段安全 GC（兼容多加密代际）**：
  1. 清理过期快照目录（`runs/<snapshot_dir>/`）时，绝不立即删除其引用的 `assets_cas/` 对象；
  2. 独立执行低频 GC 阶段（持有 Per-Target 执行租约）：汇总所有**现存有效快照清单**（跨全部历史与当前 `asset_cas_prefix` 代际）及**过去 24 小时内新建快照**所引用的 `(asset_cas_prefix, sha256)` 并集，仅删除未被任何有效清单引用且对象创建时间超过保护窗口（默认 `24h`）的孤儿对象。发生密钥轮换后，旧代际密文仅在所有旧快照自然过期清理后才被安全回收。

#### 3.3.3 可选客户端加密（收敛为开放标准 `age` 公钥模式）

为避免无人值守定时备份中“服务端持有对称密钥导致失陷即全盘泄密”的密码学矛盾，v1 全量快照客户端加密统一收敛为两种明确模式：`none` 与 `age`。

| 加密模式 | 密钥模型 | 格式与离线可恢复性 | 风险与操作约束 |
| :--- | :--- | :--- | :--- |
| `none` | 无加密 | 标准 `.zst` 与明文资产，依赖传输层 TLS 与存储侧加密 | 适用于受信本地存储或已配置底层全盘加密卷的场景 |
| `age` | 遵循开放标准 `age-encryption.org/v1`；服务端**仅存储**一个或多个 `age1...` 公钥接收方，**绝不保存任何私钥** | 100% 兼容社区标准 `age` 命令行离线解密，无需维护专有自研解密器 | 推荐用于公有云对象存储零信任灾备；启用前强制二次确认“私钥由用户离线保管，丢失后历史加密快照不可恢复”。更换/轮换公钥后自动生成新 `key_fingerprint_12` 代际前缀，新快照将按新公钥完整上传全部活跃资产，杜绝静默复用旧密钥密文 |

#### 3.3.4 灾难恢复与实例主密钥处理契约

服务端提供标准恢复校验与执行命令行（`budde restore verify` / `budde restore apply`），流程如下：
1. 读取 `snapshot.manifest.json`，校验应用大版本与 `schema_migration_version` 兼容性（若快照版本高于当前部署版本，立即阻断并输出版本升级提示，禁止强行灌库）；
2. 若快照加密模式为 `age`，要求提供离线 `age` 私钥文件路径（`--age-identity-file`），在内存中流式解密并逐项核验 `database.pgdump.zst` 及 `asset_cas_prefix` 下全部关联资产的 `SHA-256` 完整性；
3. **实例信封主密钥处置（强制二选一）**：整库转储包含经原实例主密钥信封加密的 `SyncTarget` 与 `PublishTarget` 凭据，`budde restore apply` 必须显式指定以下参数之一：
   - `--master-key-file <path>`（或环境变量 `BUDDE_MASTER_KEY`）：注入原实例主密钥，无损恢复全部外部存储与发布目标凭据；
   - `--reset-encrypted-credentials`：当原主密钥遗失时，自动清空无法解密的凭据密文字段，并将恢复后的 `SyncTarget` 置为 `paused`、`PublishTarget` 置为 `disabled`（写入审计记录），保证新实例正常启动不因解密失败崩溃，待管理员重新录入凭据后启用；
4. 在目标空数据库与空存储目录执行原子恢复，并自动触发全文检索索引与反向链接索引重建。

---

## 4. 同步可观测性、可靠性与操作体验

### 4.1 容错分级与指数退避重试（Exponential Backoff）

| 错误分类 | 典型触发场景 | 系统处理策略 | 目标状态迁移 |
| :--- | :--- | :--- | :--- |
| **瞬态可重试错误** | HTTP `429`、`500/502/503/504`、DNS 抖动、TCP 重置、读写超时 | 指数退避 + 随机抖动（`5s → 15s → 45s → 120s → 300s`，最多 5 次）；耗尽后记入 `SyncErrorLog` 并标为 `partial_failed`，等待下一轮对账自动重拾 | 保持 `idle` 或短暂 `degraded` |
| **确定性配置/权限错误** | HTTP `401/403`、Bucket `404`、签名不匹配、SSRF 策略拦截、TLS 证书链不可信、本地目录无写权限或不在白名单、`ENOSPC` 磁盘满 | **立即中止当前批次（Fail-Fast，自动重试次数为 `0`）**，暂停后续自动去抖重试，避免产生无效重试风暴；在底部状态栏与仪表板高亮告警与修复建议 | 立即转入 `auth_error` 或 `degraded` |
| **单对象内容异常** | 源文件句柄丢失、极少数损坏元数据 | 跳过受损单项并记录详尽 `SyncErrorLog`，**不阻断**同一批次内其他正常文档的同步 | 任务标为 `partial_failed` |

### 4.2 同步状态仪表板与 UI 布局收敛

遵循既定桌面端界面布局基线（飞书精准日光语义令牌，无突兀弹窗干扰）：

1. **`26px` 底部状态栏（Bottom Status Bar）轻量化常驻指示**：
   - 右侧呈现同步健康状态指示项，使用语义状态色点与极简文案：
     - 正常：`已同步 · 2 分钟前`
     - 运行中：`同步中 14/48`
     - 降级/错误：`同步异常（1 个目标）`
   - 点击状态指示项可在 `288px` 按需右侧停靠面板快速展开「同步摘要面板」（展示各目标最近运行状态与快捷「立即对账」按钮），或跳转至完整设置视图，不打断 `40px` 多文档标签栏当前工作流。
2. **同步状态仪表板（Sync Status Dashboard）**：
   - **目标概览卡片**：展示驱动类型、同步模式、作用 Space 范围、加密模式与公钥指纹徽章、当前状态、最近运行时间（`last_run_at`）、耗时（`duration_ms`）、下次计划时间。
   - **变更计数明细**：清晰呈现最近运行及历史运行列表的 `新增（added）`、`更新（updated）`、`删除（deleted）`、`跳过（skipped）`、`传输流量（bytes）`、`失败数（errors）`。
   - **结构化错误日志面板**：支持按目标与时间筛选，展示错误码、受影响节点标题/ULID（可一键跳转至该文档）、远端路径、HTTP 状态码与脱敏诊断详情，支持一键复制诊断摘要。
   - **核心运维操作按钮**：
     - **测试连接（Test Connection）**：执行四步探针校验（SSRF 与 TLS 校验 → 鉴权与列举权限 → 写入微型探针对象 `.budde-probe-<ulid>` → 读取校验并立即删除探针），返回逐步诊断结果。
     - **立即对账（Reconcile Now）**：手动触发一次完整 ETag/`SHA-256` 对账（基于 Per-Target 租约防并发重入，运行中返回当前 `run_id`）。
     - **暂停 / 恢复（Pause / Resume）**：维护远端存储时临时暂停后台任务；恢复时若未超过 Outbox 保留水位则按增量追平，超过则自动执行一次完整对账。
     - **删除目标（Delete Target）**：中止在途任务并清理本地目标元数据与同步状态记录，**默认保留外部存储中已同步的文件**（需二次确认）。
     - **一键全量 Zip 导出（One-Click Full Zip Export）**：支持选择「当前 Space」或「全部空间」，异步流式生成符合 **Portable Workspace Bundle v1.0** 规范的 `.zip` 归档。为防范资源耗尽与竞态损坏，强制执行：单实例并发导出任务上限（默认 `2`，超限返回 `HTTP 429 ERR_EXPORT_CONCURRENCY_LIMIT`）、暂存目录配额上限（默认 `10 GiB`）及过期/失败自动清理（默认 `1h`）、打包期间登记 `PRD-02` `R4` GC 保护锁，以及下载端点强制复核调用者身份与目标空间读权限。

---

## 5. 开放可移植工作区包规范（Portable Workspace Bundle v1.0）

**Portable Workspace Bundle** 是 Budde Workspace 的官方开放、纯文本优先的数据交换标准。任何合规导出包均可在无 Budde 运行时的情况下直接阅读；任何外部工具只需输出符合本规范的目录或 `.zip` 包，即可被 Budde 无损导入。

### 5.1 规范目录结构与包含/排除边界

```text
budde-bundle-2026-12-25/
├── workspace.manifest.json                     # 可选：全局清单、多空间配置、ID 映射、层级排序与空间级生命周期定义
└── spaces/
    ├── engineering-notes/
    │   ├── _space.yaml                         # Space 元数据（id / slug / name / icon / policy_preset / egress_policy / enabled_modules）
    │   ├── assets/
    │   │   ├── a3/a3f9c0b18e42d109000000000000000000000000000000000000000000000e12.png  # 空间内去重共享资产（与 PRD-02 零重写命名一致）
    │   │   └── 8c4412aa7b01de44-spec.pdf
    │   ├── system-architecture/
    │   │   ├── index.md                        # 拥有子文档的父节点 Markdown（携带完整 YAML Frontmatter）
    │   │   ├── storage-spi.md                  # 子文档（叶子节点）
    │   │   └── interactive-benchmark/
    │   │       ├── index.html                  # HTML Artifact（含多资源包与子文档）
    │   │       ├── _artifact.meta.yaml         # Artifact 元数据（id / 标题 / 标签 / 可选 lifecycle）
    │   │       ├── _bundle/                    # Artifact 私有相对资源（JS / CSS / JSON 数据）
    │   │       │   └── chart-data.json
    │   │       └── benchmark-notes.md          # 挂载于该 HTML Artifact 下的子 Markdown 文档
    │   └── quick-note.md                       # 纯文档叶子节点（无 lifecycle 字段）
    └── reading-archive/
        ├── _space.yaml
        └── book-notes.md
```

> **最小合规子集**：当第三方手工打包或轻量化导出时，允许省略 `workspace.manifest.json` 与 `_space.yaml`——仅包含标准 Markdown 文件与相对路径图片的目录树同样属于合法输入，由导入器按默认规则推导层级与元信息。

**便携包（Portable Bundle）与全量快照（Full Snapshot）范围边界**：

| 维度 | 明确包含在 Portable Bundle v1.0 | 明确排除（归属 Full Snapshot Backup 灾备边界） |
| :--- | :--- | :--- |
| **内容与树结构** | 全部活跃节点（`markdown`、`html_artifact`、`note_card`）最新版本正文、`id`（ULID）、`parent_id` 递归树、Base62 `sort_order`、标签与 `icon` | 回收站节点（`deleted_at IS NOT NULL`）、历史 `NodeRevision` 版本链 |
| **资产与产物** | Space 内活跃引用的去重 `assets/` 与 HTML Artifact `_bundle/` 静态资源 | 仅被历史版本引用或待回收的未引用 `MediaBlob` |
| **协作与生命周期** | Space 元数据（`icon`、`policy_preset`、`egress_policy`、`enabled_modules`）、空间隔离的 `lifecycle_schema`（`ItemType -> LifecycleStage`）与当前 `NodeLifecycle` 状态、双向链接 | 行内评论、Agent Inbox 待审提案、公开 `ShareLink`、外部 `ExternalPublication`、API/MCP 令牌、外部存储同步目标凭据、`Activity` / `LifecycleEvent` 审计日志 |

### 5.2 YAML Frontmatter 规范（`budde.node.v1`）

| 字段路径 | 类型 | 必填 | 说明与缺失回退规则 |
| :--- | :--- | :---: | :--- |
| `budde_schema` | `string` | 否 | 固定 `"budde.node.v1"`；缺失时按通用 Markdown Frontmatter 兼容解析 |
| `id` | `string` | 否 | 26 位标准 Crockford Base32 ULID（导入时兼容读取历史别名 `ulid`）；缺失时由导入器生成新 ULID |
| `source_id` | `string` | 否 | 外部源系统原始唯一标识，导入后写入 `L2` 表 `import_source_mappings`（不写入 `L0` `Node` 表），用于跨批次幂等更新与链接映射 |
| `space_id` | `string` | 否 | 所属 Space ULID；未提供时以目标导入 Space 为准 |
| `parent_id` | `string \| null` | 否 | 父节点 ULID；缺失时按目录树父子结构自动推导 |
| `node_kind` | `enum` | 否 | `markdown`（默认）、`html_artifact` 或 `note_card` |
| `title` | `string` | 否 | 文档标题；缺失时优先取正文首个 H1 标题，其次取去扩展名后的文件名 |
| `icon` | `object \| null` | 否 | 可选节点图标 `{ "type": "emoji\|lucide", "value": "..." }` |
| `tags` | `string[]` | 否 | 标签数组，自动小写规范化与去重 |
| `sort_order` | `string` | 否 | Base62 分数索引字符串（对齐 `PRD-01 §3.4`，如 `"a0"`、`"a1"`）；缺失时按清单顺序或文件名字典序自动生成单调分数索引 |
| `current_revision` | `integer` | 否 | 导出时修订号（仅作参考，导入创建新节点时初始化为 `1`，更新既有节点时按服务端乐观锁递增） |
| `created_at` / `updated_at` | `string` | 否 | RFC 3339 / ISO 8601 UTC 时间戳；缺失时回退至文件 `mtime` 或导入时刻 |
| `outbound_links` | `object[]` | 否 | 仅当可读镜像启用 `relative_markdown_readonly` 时附带的结构化双链索引（`[{ "occurrence_index", "relative_target", "target_id", "heading_anchor", "label" }]`） |
| `lifecycle` | `object` | 否 | **严格 1:0..1（对齐 `PRD-03 §2.2.1`）**：仅已纳入生命周期的节点包含此对象（`status`, `item_type_slug`, `stage_slug`, `previous_status`, `previous_stage_slug`, `is_pinned`, `pinned_at`, `review_mode`, `review_days_override`, `last_reviewed_at`, `entered_stage_at`, `completed_at`, `archived_at`, `created_at`）；纯文档严禁输出 |

### 5.3 相对资源路径与空间隔离去重规则

1. **允许格式**：支持 Space 共享相对路径（规范路径 `assets/<sha256_prefix_2>/<sha256>.<ext>`、兼容旧式 `assets/<sha256_16>-<safe_filename>.<ext>` 及其祖先层级形式 `../../assets/...`）以及文档同级相对路径（`./images/diagram.png`、`media/clip.mp4`）。
2. **禁止项**：严禁引用绝对文件系统路径（`/etc/...`、`C:\...`）、严禁使用 `../` 越出 Bundle 根目录、严禁包含指向外部路径的符号链接（Symlink）。
3. **Space 级去重与路径标准化**：导入器在目标 Space 作用域内对合法引用资源独立计算服务端 `SHA-256` 与 Magic Bytes 真实类型，严格遵循 `PRD-02 §5.2` 的 `UNIQUE (target_space_id, sha256)` 空间内去重策略（严禁跨 Space 秒传复用）；正文内引用路径统一标准化为 `assets/<sha256_prefix_2>/<sha256>.<ext>`。

### 5.4 可选 `workspace.manifest.json` 规范（v1.0）

当需要**完整无损迁移**多空间结构、精确 `parent_id` 顺序、外部源 ID 到 ULID 的双向链接映射，以及**空间隔离的自定义生命周期配置（`ItemType -> LifecycleStage`）**时，Bundle 根目录附带 `workspace.manifest.json`：

```json
{
  "spec_version": "1.0",
  "bundle_id": "01JQ9A0B1C2D3E4F5G6H7J8K9M",
  "exported_at": "2026-12-25T15:00:00Z",
  "exporter": {
    "name": "budde-workspace",
    "version": "1.0.0"
  },
  "spaces": [
    {
      "source_id": "space-eng",
      "id": "01J8XJ00000000000000000001",
      "slug": "engineering-notes",
      "name": "Engineering Notes",
      "description": "Architecture & RFC documentation",
      "icon": { "type": "lucide", "value": "book-open", "color_token": "accent.primary" },
      "policy_preset": "strict_private",
      "egress_policy": {
        "allow_public_share": false,
        "allowed_publish_targets": [],
        "require_share_password": false,
        "max_share_ttl_hours": null
      },
      "enabled_modules": {
        "lifecycle": true
      },
      "lifecycle_schema": {
        "item_types": [
          {
            "slug": "feature",
            "name": "Feature",
            "color_token": "blue",
            "icon": "sparkles",
            "default_review_days": 7,
            "sort_order": 10,
            "is_default": true,
            "stages": [
              { "slug": "spec", "name": "Spec", "color_token": "slate", "sort_order": 10, "is_initial": true },
              { "slug": "in-progress", "name": "In Progress", "color_token": "blue", "sort_order": 20, "is_initial": false },
              { "slug": "review", "name": "Review", "color_token": "amber", "sort_order": 30, "is_initial": false }
            ]
          }
        ]
      }
    }
  ],
  "id_mapping": {
    "ext-doc-1001": "01J8XK11111111111111111111",
    "ext-doc-1002": "01J8XK9M4P7Q2R5S8T0V1W2X3Y"
  },
  "hierarchy": [
    {
      "id": "01J8XK11111111111111111111",
      "source_id": "ext-doc-1001",
      "space_slug": "engineering-notes",
      "parent_id": null,
      "node_kind": "markdown",
      "path": "spaces/engineering-notes/system-architecture/index.md",
      "sort_order": "a0"
    },
    {
      "id": "01J8XK9M4P7Q2R5S8T0V1W2X3Y",
      "source_id": "ext-doc-1002",
      "space_slug": "engineering-notes",
      "parent_id": "01J8XK11111111111111111111",
      "node_kind": "markdown",
      "path": "spaces/engineering-notes/system-architecture/storage-spi.md",
      "sort_order": "a1"
    }
  ],
  "lifecycles": [
    {
      "node_id": "01J8XK9M4P7Q2R5S8T0V1W2X3Y",
      "space_slug": "engineering-notes",
      "status": "active",
      "item_type_slug": "feature",
      "stage_slug": "in-progress",
      "previous_status": null,
      "previous_stage_slug": null,
      "is_pinned": false,
      "pinned_at": null,
      "review_mode": "inherit",
      "review_days_override": null,
      "last_reviewed_at": "2026-12-24T09:00:00Z",
      "entered_stage_at": "2026-12-20T09:00:00Z",
      "completed_at": null,
      "archived_at": null,
      "created_at": "2026-12-12T09:00:00Z"
    }
  ],
  "assets": [
    {
      "space_slug": "engineering-notes",
      "sha256": "a3f9c0b18e42d109000000000000000000000000000000000000000000000e12",
      "path": "spaces/engineering-notes/assets/a3/a3f9c0b18e42d109000000000000000000000000000000000000000000000e12.png",
      "mime_type": "image/png",
      "size_bytes": 184320,
      "original_filename": "sync-flow.png"
    }
  ]
}
```

**清单权威优先级**：若 `workspace.manifest.json` 存在，`parent_id`、`sort_order`、`id_mapping` 与 `spaces[].lifecycle_schema` 以清单为权威来源，并与文件 Frontmatter 交叉校验；若发现声明路径缺失、`sha256` 不匹配或违反 `PRD-03 INV-LC-01`–`05`（如 `stage_slug` 不属于对应 `item_type_slug`），必须在 Dry-Run 预检报告中显式列出。

---

## 6. 通用导入流程（Generic Importer Pipeline）

### 6.1 导入与撤回状态机架构

所有导入来源均先经由**来源适配器（Source Adapter）**归一化为统一的**标准导入图（Normalized Import Graph）**，随后进入强制预检、分块幂等提交与可重入撤回生命周期。

```mermaid
stateDiagram-v2
    [*] --> Uploaded: 上传 Zip 或管理员选择白名单目录
    Uploaded --> DryRunScanning: 解析目录 / 清单 / 链接 / 资产与安全校验
    DryRunScanning --> DryRunFailed: 格式非法 / 安全拦截 (Zip Bomb / 路径穿越 / 符号链接)
    DryRunScanning --> PlanReady: 生成不可变 ImportPlan 与预检报告
    PlanReady --> Expired: 超过预检有效期 (默认 24h) 自动清理暂存
    PlanReady --> Committing: 用户确认策略 + 提交 (plan_id + idempotency_key)
    Committing --> Committed: 分批幂等落库 + 记录 import_batch_items + 触发异步同步
    Committing --> CommitFailed: 落库异常中止并自动清理未提交暂存态
    Committed --> RollbackPreflight: 发起撤回预检 (覆盖 4 类依赖冲突)
    RollbackPreflight --> RollingBack: 确认撤回策略后进入可重入分批撤回
    RollingBack --> RolledBack: 全部批次项撤销完成 + 触发异步镜像同步
    RollingBack --> RollbackFailed: 中断或部分失败 (保留检查点允许重试续跑)
    RollbackFailed --> RollingBack: 管理员重试续跑撤回
```

### 6.2 内置导入器一：`portable_bundle`

- **输入形式**：符合第 5 节规范的 `.zip` 压缩包（经浏览器分片上传）或服务端本地目录路径。
  - **本地目录导入安全隔离**：仅允许配置在独立环境变量 `BUDDE_ALLOWED_LOCAL_IMPORT_ROOTS` 白名单内的绝对路径（执行根受限句柄防符号链接逃逸），且**强制仅限 `admin:storage` 角色调用**；普通 `space:import_export` 令牌仅允许通过 HTTP 上传 `.zip`，严禁读取宿主机本地路径。
- **核心行为**：
  1. 校验 `spec_version`（支持 `1.x` 向后兼容）；
  2. 解析 Space 映射：允许用户选择「导入到现有 Space（挂载于指定父节点或根层级）」或「按包内结构新建 Space」；
  3. **安全出站策略默认降级**：无论源包 `egress_policy.allow_public_share` 为何值，导入新建 Space 时**强制默认置为 `false`**；仅当用户在预检确认页显式勾选并在提交请求中携带 `confirm_egress_policy_relaxation: true`（对齐 `PRD-01 §2.3`）时，才允许保留源包的公开分享开关；
  4. 依据 `id_mapping`、`id` 与 `import_source_mappings` 执行两阶段链接解析，重建节点间 `NodeLink` 与正文内 `[[ULID]]` 引用；
  5. **空间隔离生命周期对齐**：针对每个目标 Space 独立核对 `spaces[].lifecycle_schema`，按 `slug` 幂等补齐缺失的 `ItemType` 与归属 `LifecycleStage`（校验满足 `PRD-03 INV-LC-01`–`05`），设置 `enabled_modules.lifecycle`，再附着 `NodeLifecycle` 记录；
  6. **HTML Artifact 全量安全复核**：导入的所有单文件及多文件 `_bundle/` HTML Artifact 必须逐项通过与在线上传完全一致的 `PRD-02 §6.2–6.3` 归档护栏（单包上限 `500` 文件、`150 MiB` 解压体积、嵌套深度 `≤ 16`、大小写冲突拦截、符号链接拒绝、Magic Bytes 真实类型嗅探），且入库后 **`HtmlArtifactBundle.csp_profile` 强制锁定为 `"strict_offline"`**（忽略源清单中任何试图开启 `allow_https_media` 的声明），并在 Dry-Run 报告提示外链脚本/资源将在运行时受严格沙箱 CSP 拦截。

### 6.3 内置导入器二：`markdown_folder`（标准 Markdown 与双链目录）

面向通用标准 Markdown 文件夹及主流本地双链笔记目录约定（支持 `[[WikiLink]]`、`![[embed]]`、Callout 与 YAML Frontmatter）：

| 源结构 / 语法 | 转换与处理规则 | 异常 / 降级处理 |
| :--- | :--- | :--- |
| **普通子目录（无同名索引文件）** | 遵循 L0「无纯文件夹节点」不变式：<br>1. 若目录内存在 `index.md`、`README.md` 或与目录同名的 `<dirname>.md`，直接提升该文件为父文档节点；<br>2. 否则默认采用 `synthesize_index_node` 为每个非空目录创建轻量索引父文档（标题取目录名），其下文件成为子文档 | 预检报告明确标出自动合成索引父节点数量 |
| **目录内的 `.html` / `.htm` 文件** | 提供可选参数 `html_file_policy`：`import_as_artifact`（默认，作为单文件 `html_artifact` 经 `PRD-02` 校验入库并强制 `csp_profile = "strict_offline"`）或 `skip`（跳过并记录于预检告警） | 检测到外链 `<script>`/`<iframe>` 时在 Dry-Run 发出 `HTML_EXTERNAL_SCRIPT_CSP_WARNING` 告警 |
| **`[[WikiLink]]`、`[[Path/Note#Heading\|Alias]]`** | 两阶段解析：第一阶段收集全部文档相对路径、文件名与 Frontmatter `aliases` 索引；第二阶段替换为不可变 `[[ULID#Heading\|Alias]]` | 目标不存在时保留原文本并记入「断链清单」；存在多个同名候选且未指定路径时按最近公共目录消歧并在预检中给出歧义告警 |
| **`![[embed]]`（图片 / PDF / 附件 / 笔记嵌入）** | 媒体类嵌入定位文件、在目标 Space 内按 `SHA-256` 去重入库并转为标准 `assets/<sha256_prefix_2>/<sha256>.<ext>` 引用；Markdown 笔记嵌入降级为带源链接的引用块或指向目标 ULID 的链接 | 找不到嵌入文件记入「缺失资产清单」；块级嵌入（`![[Note#^block-id]]`）在预检中给出语法降级告警 |
| **Callouts / Alerts** | 严格对齐 `PRD-02 §3.2` 的标准 GFM Alert 类型（`NOTE` / `TIP` / `IMPORTANT` / `WARNING` / `CAUTION`）：常见别名自动映射（如 `info`/`abstract`/`summary` → `NOTE`、`hint`/`success` → `TIP`、`danger`/`bug`/`failure` → `CAUTION`），保留原始首行自定义标题 | 未识别类型降级为 `> [!NOTE]` 并保留原始类型标题 |
| **YAML Frontmatter** | 提取 `title`、`tags`（支持行内 `#tag` 合并选项）、`aliases`、`created`/`updated`；其余自定义键值对保留在文档扩展 Frontmatter 区域 | YAML 语法损坏时降级为纯正文保留并在预检报告标出文件路径与行号 |
| **环境目录与噪声过滤** | 默认自动忽略常见工具元数据目录与系统噪声（`.obsidian/`、`.trash/`、`.git/`、`.DS_Store`、`Thumbs.db`、`node_modules/`） | 预检摘要展示忽略文件总数 |
| **非标准扩展围栏与不支持文件** | 未知动态查询围栏块原样保留为普通代码块；不支持的专有扩展名文件跳过 | 统一使用通用结构化告警码 `UNSUPPORTED_CODE_FENCE_DIALECT`（附 `dialect` 字段）与 `SKIPPED_UNSUPPORTED_FILE`（附 `extension` 字段） |

### 6.4 强制预检演练（Mandatory Dry-Run Preflight）

**前置强制约束**：所有导入必须先调用 Dry-Run 阶段生成不可变的 `ImportPlan`（含 `plan_id`、`bundle_sha256`、`expires_at`），严禁任何接口跳过 Dry-Run 直接写入正式业务表；直接携带无效或缺失 `plan_id` 调用提交接口必须返回 `HTTP 400 Bad Request`（错误码 `ERR_IMPORT_DRY_RUN_REQUIRED`）。

**预检报告（`ImportDryRunReport`）必含内容**：
1. **资产与节点统计汇总**：待创建/更新/跳过节点总数（细分 `markdown`、`html_artifact`、`note_card`、`synthesized_index`）；待附着 `NodeLifecycle` 记录数及将补齐的 Space 级 `ItemType`/`LifecycleStage` 数；媒体资产总数、总字节数、目标 Space 内命中去重数量与节省体积。
2. **标题与标识冲突清单（Collisions）及 `update_existing` 安全边界**：
   - 列出同级重名节点、目标 Space 内同名同路径节点以及 `id` / `source_id` 命中清单；
   - 可选冲突策略：`rename_suffix`（默认，为新导入节点追加后缀）、`skip`（跳过冲突项）、`update_existing`（仅当 `id` 或 `import_source_mappings` 中的 `source_id` 精确匹配时更新并递增 `current_revision`）。
   - **`update_existing` 硬性边界**：仅允许更新**归属同一 `target_space_id`、处于活跃态（`deleted_at IS NULL`）且 `node_kind` 完全一致**的既有节点（遵守 `PRD-01 §3.1` 节点类型创建后不可变约束）。命中跨空间 ID、回收站节点或类型不匹配时，预检必须将其标为阻塞型冲突（`cross_space_id_conflict` / `trashed_target_conflict` / `node_kind_mismatch`），仅允许用户选择 `create_new_id` 或 `skip`。
3. **断链与缺失资产清单（Broken Links & Missing Assets）**：逐条列出源文件相对路径、行号、原始引用与失败原因。
4. **不支持或降级语法告警（Warnings）**：采用通用结构化告警码（`UNSUPPORTED_CODE_FENCE_DIALECT`、`SKIPPED_UNSUPPORTED_FILE`、`HTML_EXTERNAL_SCRIPT_CSP_WARNING`、`MALFORMED_FRONTMATTER`）。
5. **安全检查结果**：流式解压总体积（默认上限 `2 GiB`）、压缩膨胀比（默认阈值 `100:1`）、最大文件数（默认 `50,000`）、路径穿越与符号链接拦截结果，以及 HTML Artifact 归档校验摘要。

### 6.5 批次级幂等导入与一键批次撤回

#### 6.5.1 批次级幂等机制与分批落库（`import_batch_id` + `idempotency_key`）

- 每次正式提交需传入 `plan_id` 与 `idempotency_key`（客户端生成或默认取 `SHA-256(plan_id + target_space_id + conflict_policy)`）。
- 为避免大包（最高 `2 GiB` / `50,000` 文件）撑爆单个长数据库事务，提交与撤回均按固定切片（例如每 `200` 条目一个事务切片）推进，并在 `import_batch_items` 表中逐项维护检查点状态（`item_status`: `pending` \| `applied` \| `rolled_back`）。
- 服务端在 `import_batches` 表对 `idempotency_key` 建立唯一约束并按状态精确响应：
  - `committing`：返回 `HTTP 202 Accepted` 与现有 `import_batch_id` 供轮询进度；
  - `committed`：幂等返回既有批次结果摘要（`HTTP 200 OK`），绝不产生重复文档；
  - `commit_failed`：返回 `HTTP 409 Conflict`（`ERR_IMPORT_BATCH_FAILED`），附带失败原因并要求客户端使用新 `idempotency_key` 重新提交；
  - `rolling_back` / `rolled_back` / `rollback_failed`：返回 `HTTP 409 Conflict`（`ERR_IMPORT_BATCH_ROLLED_BACK` 或 `ERR_IMPORT_BATCH_ROLLBACK_IN_PROGRESS`），绝不将已撤回批次误报为成功。
- `import_batch_items` 记录字段：`import_batch_id`、`entity_type`（`node` \| `lifecycle` \| `asset_ref` \| `space` \| `item_type` \| `lifecycle_stage` \| `source_mapping`）、`entity_id`、`action`（`created` \| `updated`）、`imported_revision`、`previous_revision`（仅 `updated` 节点）、`item_status`。

#### 6.5.2 一键批次撤回（One-Click Batch Rollback）

针对任意 `committed` 批次，支持通过 `preflight` → `safe` / `force_trash` 执行安全、可重入的一键撤回：

1. **全维度撤回前依赖预检（4 类冲突全覆盖）**：
   - **冲突类 A（`created` 节点外部依赖）**：该批次新建节点下是否新增了批次外子文档、是否创建了活跃公开 `ShareLink` 或 `ExternalPublication`、或是否已被用户/Agent 再次编辑（`current_revision > imported_revision`）；
   - **冲突类 B（`updated` 节点后续修订冲突）**：该批次更新过的既有节点是否已被人类用户、AI 代理或后续导入批次继续修改（`current_revision > imported_revision`），严格守卫 `PRD-00 §4.3` 乐观并发零静默覆盖底线；
   - **冲突类 C（新建 Space 外部内容）**：该批次新建的 Space 内是否已产生批次外创建的节点；
   - **冲突类 D（新增生命周期配置外部引用）**：该批次新增的 `ItemType` 或 `LifecycleStage` 是否已被批次外 `NodeLifecycle` 记录引用（守卫 `PRD-03 INV-LC-01/05`）。
2. **两档安全撤回策略**：
   - **`safe`（默认安全模式）**：当且仅当上述 4 类冲突全部为空时，按 `import_batch_items` 逆序可重入执行撤销；存在任意冲突时立即阻断并返回 `HTTP 409 Conflict`（`ERR_ROLLBACK_CONFLICT`）及完整冲突明细，绝不静默覆盖或破坏外键。
   - **`force_trash`（显式确认模式）**：要求请求携带对冲突项的明确处置策略：
     - 含外部子文档或后续修改的 `created` 节点连同子树安全移入 Space 回收站（`cascade_trash`），并即时吊销相关公开分享（`HTTP 410 Gone`）；
     - 存在 `current_revision > imported_revision` 的 `updated` 节点按 `updated_conflict_policy` 处理：`skip`（默认，保留最新人类/AI 修订不回退）或 `restore_as_new_revision`（在不可变修订历史末尾追加新版本号还原至 `previous_revision`，中间版本仍保留于历史中可追溯）；
     - 存在批次外内容的新建 Space 或存在批次外引用的 `ItemType`/`LifecycleStage` 一律保留跳过并在撤回摘要中明确报告，绝不删除批次外业务数据或破坏外键约束。
3. **空间级资产安全回收与同步联动**：
   - 撤回仅移除本批次在 `target_space_id` 内写入的 `NodeAssetRef` 记录，**绝不直接按全库计数物理删文件**；无引用 `MediaBlob` 交由 `PRD-02 §5.4` 两阶段 GC（保护 `R1–R5`）延迟安全清理。
   - 撤回中途若发生进程崩溃，批次停留在 `rollback_failed`，再次调用撤回接口依据 `import_batch_items.item_status` 幂等续跑剩余未撤回项；完成后向 `SyncOutboxEvent` 写入对应变更事件，驱动 Readable Mirror 自动同步清理远端文件。

---

## 7. API 契约与权限边界

### 7.1 核心 HTTP API 端点清单

所有端点均需通过工作区认证（Session Cookie 或具备 `admin:storage` / `space:import_export` 作用域的 Token）；**MCP 工具默认不开放存储目标写操作、凭据访问、本地目录导入或批量导入提交权限**（仅可选暴露只读同步健康摘要 `workspace_sync_health`，且严格过滤凭据与内网端点细节）。

| 领域 | 方法与路径 | 所需权限 | 用途与关键契约 |
| :--- | :--- | :--- | :--- |
| 存储目标 | `GET /api/v1/storage/targets` | `admin:storage` | 列出所有同步目标、脱敏配置、加密指纹与健康状态，严禁返回密钥明文 |
| 存储目标 | `POST /api/v1/storage/targets` | `admin:storage` | 创建同步目标（`s3_compatible` / `local_fs`）；校验 SSRF/路径白名单、`full_snapshot` 强制 `all_spaces`、纳入 `strict_private` 空间明文镜像须传 `confirm_strict_private_mirror: true` |
| 存储目标 | `PATCH /api/v1/storage/targets/{id}` | `admin:storage` | 更新目标配置、作用域、加密公钥或暂停/恢复；密钥字段留空保留原值 |
| 存储目标 | `DELETE /api/v1/storage/targets/{id}` | `admin:storage` | 取消在途 `SyncRun`、释放执行租约、级联清理本地目标元数据与同步状态表；**默认不删除远端外部存储已同步文件** |
| 存储目标 | `POST /api/v1/storage/targets/{id}/test` | `admin:storage` | 执行四步探针测试连接（SSRF/TLS → 鉴权列举 → 探针写入 → 读取校验并删除）；SSRF 拦截响应脱敏 |
| 同步控制 | `POST /api/v1/storage/targets/{id}/reconcile` | `admin:storage` | 手动触发立即对账或立即快照；受 Per-Target 租约防重入，运行中返回当前 `run_id` |
| 同步观测 | `GET /api/v1/storage/targets/{id}/runs` | `admin:storage` | 分页查询运行历史、指标计数与脱敏错误日志 |
| 导出归档 | `POST /api/v1/exports/bundle` | `space:import_export` | 异步发起一键 Portable Bundle Zip 导出（受并发上限默认 `2`、暂存配额与 `R4` GC 锁保护） |
| 导出归档 | `GET /api/v1/exports/{job_id}` | 发起者或 `admin:storage` | 查询打包进度与校验和；下载端点 `/download` 强校验调用者身份与目标 Space 实时读权限 |
| 通用导入 | `POST /api/v1/imports/dry-run` | `space:import_export`（本地目录模式强制 `admin:storage`） | 上传 Zip 或指定白名单目录并执行强制预检演练，返回不可变 `plan_id` 与完整报告 |
| 通用导入 | `POST /api/v1/imports/commit` | 同上 | 提交已预检导入计划；必填 `plan_id` + `idempotency_key`；保留源包公开分享须显式传 `confirm_egress_policy_relaxation: true` |
| 批次管理 | `GET /api/v1/imports/batches` | `space:import_export` | 分页查询历史导入批次状态与规模 |
| 批次撤回 | `POST /api/v1/imports/batches/{batch_id}/rollback` | `space:import_export` | 预检或执行可重入一键批次撤回；支持 `mode: "preflight" \| "safe" \| "force_trash"` 与 `updated_conflict_policy: "skip" \| "restore_as_new_revision"` |

### 7.2 代表性契约载荷示例

#### 7.2.1 测试连接响应（`POST /api/v1/storage/targets/{id}/test`）

```json
{
  "ok": true,
  "driver_type": "s3_compatible",
  "checked_at": "2026-12-25T15:10:02Z",
  "latency_ms": 184,
  "steps": [
    { "step": "ssrf_and_tls", "status": "passed", "detail": "Endpoint passed SSRF policy and TLS 1.3 verification" },
    { "step": "auth_and_list", "status": "passed", "detail": "ListObjectsV2 succeeded on bucket 'workspace-archive'" },
    { "step": "write_probe", "status": "passed", "detail": "PutObject with x-amz-meta-budde-sha256 succeeded" },
    { "step": "read_and_cleanup_probe", "status": "passed", "detail": "Probe object verified and deleted" }
  ]
}
```

#### 7.2.2 强制预检报告响应（`POST /api/v1/imports/dry-run`）

```json
{
  "plan_id": "01JQ9B2C3D4E5F6G7H8J9K0M1N",
  "importer_type": "markdown_folder",
  "bundle_sha256": "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
  "expires_at": "2026-12-26T15:12:00Z",
  "summary": {
    "spaces_to_create": 0,
    "target_space_id": "01J8XJ00000000000000000001",
    "nodes_to_create": 142,
    "nodes_to_update": 3,
    "synthesized_index_nodes": 11,
    "html_artifacts": 4,
    "note_cards": 0,
    "lifecycles_to_attach": 0,
    "assets_total": 68,
    "assets_deduplicated_in_space": 12,
    "total_uncompressed_bytes": 48291044
  },
  "collisions": [
    {
      "source_path": "Architecture/Overview.md",
      "conflict_type": "duplicate_title_in_parent",
      "existing_node_id": "01J8XK11111111111111111111",
      "suggested_resolution": "rename_suffix"
    }
  ],
  "broken_links": [
    {
      "source_path": "RFC/004-sync.md",
      "line": 42,
      "raw_target": "[[Legacy Spec]]",
      "reason": "target_not_found"
    }
  ],
  "warnings": [
    {
      "code": "UNSUPPORTED_CODE_FENCE_DIALECT",
      "dialect": "dataview",
      "source_path": "Dashboard.md",
      "line": 15,
      "message": "Unsupported dynamic code fence dialect preserved as plain code block."
    },
    {
      "code": "SKIPPED_UNSUPPORTED_FILE",
      "extension": ".canvas",
      "source_path": "Boards/SystemMap.canvas",
      "message": "Unsupported non-document file skipped."
    },
    {
      "code": "HTML_EXTERNAL_SCRIPT_CSP_WARNING",
      "source_path": "Reports/Q1-Chart.html",
      "line": 8,
      "message": "Imported as html_artifact with csp_profile='strict_offline'; external script reference will be blocked at runtime."
    }
  ],
  "security_checks": {
    "zip_bomb_check": "passed",
    "path_traversal_check": "passed",
    "symlink_check": "passed",
    "html_artifact_guard_check": "passed",
    "egress_policy_safe_default": true
  }
}
```

---

## 8. 边界条件、故障场景与安全矩阵

| 场景编号 | 边界或故障场景 | 预期系统行为与防护策略 |
| :--- | :--- | :--- |
| `EC-01` | 叶子文档新增子节点或分支改名/移动（`<slug>.md` ↔ `<slug>/index.md`） | 增量规划器展开全部受影响后代，先上传全部新路径对象键并原子更新 `SyncRemoteState`，再删除旧路径与空目录；中途崩溃由下次对账自动清理旧键，全程零丢失 |
| `EC-02` | HTML Artifact 既是父节点又含私有 `_bundle/` 静态资源 | 主入口固定为 `<slug>/index.html`，包资源严格隔离于 `<slug>/_bundle/`，子文档置于 `<slug>/<child_slug>.md`，且 `_bundle` 与 `_deep` 列为保留名，彻底消除命名冲突 |
| `EC-03` | 跨平台文件名冲突与深层中文递归树（深至 `32` 层）路径溢出 | 统一 NFC 规范化 + 单段 `48` 字符/`120` 字节截断 + 保留名避让 + 大小写折叠判重 + 基于不可变 ULID 后 6 位后缀；总路径超 `200` 字符（`local_fs`）或 `900` 字节（`s3_compatible`）自动折叠至 `<space_slug>/_deep/<id8>/` 并保留真实 `parent_id` |
| `EC-04` | S3 多段上传 `ETag` 与文件 MD5 不一致导致对账反复重传 | 上传强制附带 `x-amz-meta-budde-sha256` 自定义头；对账优先匹配已记录 `remote_etag`，变动时核对 `x-amz-meta-budde-sha256`，精确增量零误传 |
| `EC-05` | 跨空间迁移敏感子树（从同步白名单空间移入排除的 `strict_private` 空间） | 业务事务同事务写入源空间子树 `delete` 与目标空间子树 `upsert` 双事件；仅订阅源空间的目标在单去抖周期内从外部存储清除敏感明文，无明文残留 |
| `EC-06` | 远端对象存储宕机、限流（`429`）或密钥过期（`401/403`） | 主库写入与前端编辑完全不受影响；`429/5xx` 触发指数退避重试；`401/403` 与 SSRF 拦截立即 Fail-Fast（自动重试次数 `0`）并置目标为 `auth_error`；Outbox 达保留上限后自动截断并标记 `needs_full_reconcile = true` |
| `EC-07` | 恶意导入包包含 Zip Bomb、Zip Slip（`../../etc/passwd`）、符号链接或越权 HTML Artifact | 流式解压强制限制总体积、文件数与膨胀比，拒绝越界路径与符号链接；HTML Artifact 复用 `PRD-02` 归档上限与 Magic Bytes 校验并锁定 `strict_offline` |
| `EC-08` | S3 SSRF 内网探测或 `local_fs` 运行期子目录符号链接 TOCTOU 逃逸 | `s3_compatible` 默认 Fail-Closed 阻断私网/元数据 IP + 拨号期 IP 复核 + 禁跨主机重定向；`local_fs` 与本地目录导入统一使用根受限文件句柄（`openat` + `O_NOFOLLOW` / `os.Root`）且白名单互相隔离 |
| `EC-09` | `age` 加密全量快照的离线私钥丢失或执行例行公钥轮换 | 服务端仅存 `age1...` 公钥不存私钥；重置/轮换公钥后自动生成新 `age_<key_fingerprint_12>` 资产代际前缀，后续快照完整按新公钥上传全部活跃资产，绝不静默复用已失效旧密钥密文 |
| `EC-10` | 跨版本恢复快照时 `schema_migration_version` 高于当前部署版本，或原实例主密钥丢失 | 高版本 Schema 在读取 `snapshot.manifest.json` 时立即阻断并提示升级；原实例主密钥丢失时支持 `--reset-encrypted-credentials` 安全清空不可解密凭据并将目标置为 `paused/disabled`，确保新实例正常启动 |
| `EC-11` | 一键批次撤回时命中 `updated` 节点后续编辑、`created` 节点外部子文档/分享，或新增生命周期配置被批次外节点引用 | `safe` 模式全面阻断并返回 4 类冲突明细；`force_trash` 模式按显式 `updated_conflict_policy` 保护后续修订、将含外部子文档的新建子树移入回收站并吊销分享（`HTTP 410`）、跳过被外部引用的 Space 与生命周期配置，且支持中断后可重入续跑 |
| `EC-12` | 同一导入包短时间内因网络超时重复提交，或对已失败/已撤回批次复用旧 `idempotency_key` | `committing` 返回 `202`、`committed` 幂等返回 `200` 零重复副本；`commit_failed` 与 `rolled_back` 返回 `409` 明确状态码，防止误判成功 |

---

## 9. 可验证验收标准（Acceptance Criteria）与里程碑切分

### 9.1 核心验收清单（Given / When / Then）

1. **AC-1（SPI 驱动与四步连接诊断）**：
   - `Given` 管理员配置有效 `s3_compatible` 端点（含 `path_style` 与自定义 CA PEM）或 `BUDDE_ALLOWED_LOCAL_SYNC_ROOTS` 白名单内 `local_fs` 路径；
   - `When` 调用「测试连接（Test Connection）」；
   - `Then` 系统在 `10s` 内完成 SSRF/TLS、鉴权列举、探针写入、探针核验与清理四步检查，返回全绿诊断结果，且 API 响应与日志中均不出现明文 `secret_access_key`。
2. **AC-2（Readable Mirror 递归树、跨空间清除与深层路径折叠）**：
   - `Given` 一个包含 3 层递归嵌套（父文档既有正文又有子文档、含同名兄弟文档、含多资源 HTML Artifact 及共享图片、部分节点挂载 `NodeLifecycle` 而部分为纯文档）的 Space，以及一条包含 `20` 层全中文长标题的深层文档链；
   - `When` 执行去抖同步或「立即对账」，随后将其中包含 `5` 篇子文档的分支跨空间移入被排除的 `strict_private` 空间；
   - `Then` 远端精确生成 `<slug>/index.md`、`<slug>--<ulid6>.md`、`<slug>/index.html` + `_bundle/`、去重 `assets/<sha256_prefix_2>/<sha256>.<ext>` 及超长路径折叠目录 `_deep/<id8>/`；纯文档 Frontmatter 无 `lifecycle` 字段，已纳入节点完整输出符合 `PRD-03` 的 `lifecycle` 块；被移入排除空间的 `5` 篇敏感文档在单去抖周期内从远端镜像完全清除。
3. **AC-3（主链路非阻塞量化门禁与 Fail-Fast 自愈）**：
   - `Given` 将 S3 目标指向模拟 `60s` 黑洞超时的端点，随后再切换为返回 `HTTP 403` 的失效凭据；
   - `When` 黑洞超时期间用户连续保存 `50` 次文档；随后在 `403` 状态下触发同步；最后恢复正常端点并点击「立即对账」；
   - `Then` 黑洞超时期间主库文档保存 P95 延迟 `≤ 150ms` 且较无同步基线增幅 `≤ 10%`；`403` 响应下自动重试次数严格为 `0`（立即转入 `auth_error`）；恢复连通并对账后全部最终状态完整同步，远端无缺失或孤儿文件。
4. **AC-4（Full Snapshot 整库空实例还原、密钥轮换与主密钥恢复）**：
   - `Given` 为 `all_spaces` 全量快照目标启用 `age` 公钥 `K1` 并执行两次快照（期间仅新增纯文档、未新增图片），随后轮换为新公钥 `K2` 执行第三次快照；
   - `When` 使用 `K2` 私钥配合 `budde restore apply --reset-encrypted-credentials` 将第三次快照还原至**全新空白 PostgreSQL 实例与空白对象存储目录**；同时使用高于当前程序版本的模拟快照清单执行 `budde restore verify`；
   - `Then` 第二次快照未重复上传既有 `assets_cas/age_<fp_K1>/` 对象；轮换至 `K2` 后的第三次快照完整上传新代际 `assets_cas/age_<fp_K2>/` 对象，且仅凭 `K2` 在空实例上实现 Space、递归树、全部 `NodeRevision`、空间级 `NodeLifecycle`、资产与双链 `100%` 还原，实例启动无解密崩溃；高版本快照被校验器明确阻断。
5. **AC-5（多空间 Portable Workspace Bundle 导出与无损往返）**：
   - `Given` 工作区存在两个均启用生命周期且定义同名 `slug: "research"` 但阶段列不同的 Space（含已归档恢复上下文 `previous_status/previous_stage_slug`、`review_days_override`、`note_card`、递归文档、双链、去重图片与多文件 HTML Artifact）；
   - `When` 执行「一键全量 Zip 导出（全部空间）」，并在全新空白实例经 Dry-Run 预检后提交导入；
   - `Then` 两个 Space 的 `lifecycle_schema` 零冲突完整还原，全部节点的 `id`、`parent_id`、Base62 `sort_order`、`node_kind`、正文、双链、去重资产引用及 `NodeLifecycle` 全部字段 `100%` 精确还原，且新导入 Space 的 `egress_policy.allow_public_share` 默认安全置为 `false`（未传 `confirm_egress_policy_relaxation: true` 时）。
6. **AC-6（通用 Markdown 目录导入、强制 Dry-Run 与一键批次撤回）**：
   - `Given` 一份包含嵌套文件夹、`[[WikiLink]]`、`![[embed]]` 图片、Callout、单文件 `.html`、1 处断链与 1 处标题冲突的压缩包；
   - `When` 先跳过 Dry-Run 直接调用 `commit`，再按规范执行 Dry-Run → 提交 → 重复提交同一 `idempotency_key` → 最终执行一键批次撤回；
   - `Then` 跳过 Dry-Run 返回 `HTTP 400`（`ERR_IMPORT_DRY_RUN_REQUIRED`）；Dry-Run 准确输出统计、冲突、断链行号与通用结构化告警码；重复提交返回同一 `import_batch_id` 无重复节点；批次撤回完成后工作区恢复至导入前精确状态，既有共享资产仅通过 `PRD-02` GC 规则受保护零误删，且 Readable Mirror 同步清理对应远端文件。
7. **AC-7（安全负向用例与撤回冲突保护门禁）**：
   - `Given` 依次构造四类对抗测试：① 指向 `http://169.254.169.254`、`http://127.0.0.1` 及跨主机 302 重定向的 `s3_compatible` 目标；② 白名单外 `local_fs` 路径及运行期在白名单子目录内植入指向 `/etc/passwd` 的符号链接；③ 含 Zip Slip（`../../evil`）、超 `100:1` 膨胀比 Zip Bomb 及企图声明 `csp_profile: "allow_https_media"` 的 HTML Artifact 导入包；④ 对导入批次中已 `updated` 的节点再由人类/MCP 编辑推进至 `current_revision > imported_revision`，且用批次外节点引用批次新建的 `LifecycleStage`；
   - `When` 分别触发配置创建/同步、导入 Dry-Run 与 `safe` 模式批次撤回；
   - `Then` ① 全部被默认 SSRF 策略阻断返回 `ERR_SYNC_ENDPOINT_FORBIDDEN`；② 越界路径与运行期符号链接逃逸均被根受限句柄拒绝；③ 恶意归档被拦截返回 `DryRunFailed`，合规 HTML Artifact 强制锁定 `strict_offline`；④ `safe` 撤回返回 `HTTP 409`（`ERR_ROLLBACK_CONFLICT`）并列出 `updated` 修订冲突与生命周期配置引用冲突，零静默覆盖、零外键破坏。

### 9.2 里程碑交付切分（严格对齐 `PRD-00 §6.1` M1–M4 总体路线）

| 里程碑 | 本模块契约与交付范围 |
| :--- | :--- |
| **M1–M3（跨模块前置契约预留）** | 随 `PRD-01`/`02`/`03`/`05` 同步落地底层前置契约：不可变 `ULID`、Base62 分数索引 `sort_order`、Space 内 `UNIQUE (space_id, sha256)` 与 `assets/<sha256_prefix_2>/<sha256>.<ext>` 命名规范、`PRD-02` `R4` GC 保护接口，以及 `SyncOutboxEvent` 事务写入钩子 |
| **M4a（外部存储 SPI 与可读镜像）** | 交付 `Storage / Sync SPI`（`s3_compatible` 默认 Fail-Closed SSRF + `local_fs` 根受限防符号链接逃逸）、Per-Target 互斥租约与 Outbox 有界保留降级、`Readable Mirror`（规范叶/分支映射、路径总长折叠、跨空间清除、去抖批处理与定时 ETag/`SHA-256` 对账）、同步状态仪表板与 `26px` 底部状态栏指示 |
| **M4b（全量灾备与开放迁移闭环）** | 交付 `Full Snapshot Backup`（强制 `all_spaces`、PG 一致性快照 + `R4` 锁、加密代际 CAS、GFS 安全 GC、`age` 公钥加密与 `budde restore` CLI 含实例主密钥处置）、一键受配额保护的 `Portable Workspace Bundle v1.0` Zip 导出、通用导入流程（`portable_bundle` + `markdown_folder`）、强制 Dry-Run、批次幂等导入与可重入一键批次撤回 |
