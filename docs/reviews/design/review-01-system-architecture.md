# `DESIGN-01` 系统架构设计独立对抗评审报告

| 评审属性 | 内容 |
| :--- | :--- |
| **被评审文档** | [`docs/design/01-system-architecture.md`](../../design/01-system-architecture.md)（系统架构设计，Architecture Baseline v1.0） |
| **评审角色** | 独立主领域评审专家（Independent Principal Domain Critic） |
| **评审基线** | [`PRD-00`](../../prd/00-master-prd.md)–[`PRD-06`](../../prd/06-storage-sync-and-portability.md) 核准需求基线 · [`DESIGN-02`](../../design/02-ui-ux-and-interaction.md) · [`DESIGN-03`](../../design/03-layout-specification.md) · [`DESIGN-04`](../../design/04-motion-design.md) · [`DESIGN-05`](../../design/05-backend-technical-spec.md) · [`DESIGN-06`](../../design/06-frontend-technical-spec.md) |
| **评审方法** | 红蓝对抗证伪（Red/Blue Adversarial Critique）+ 跨文档契约一致性核验 + 开源纯净度静态审计 |
| **评审结论** | **`CHANGES_REQUESTED`（不予通过，须先修复高/中严重级别问题后复核）** |

---

## 1. 总体结论与严重级别统计

### 1.1 总体评价

`01-system-architecture.md` 在顶层架构方向上总体合理：采用单一 Go 二进制承载的模块化单体（Modular Monolith）、PostgreSQL 16+ 统一承担事务与混合检索、单向无环分层、`Profile A / B / C` 多源部署拓扑以及异步事务性发件箱（Transactional Outbox）设计均贴合单所有者自托管定位；经静态检查，全文保持了 `L0–L2` 开源纯净度，未出现任何私有宿主、个人域名或专有外部产品泄露。

但在**红蓝对抗证伪**与**跨文档契约交叉核验**中，文档暴露出 **4 项高严重级别（阻塞合入）** 与 **5 项中严重级别** 缺陷，主要集中在四类根因：

1. **HTML 产物沙箱安全模型与工作区预览闭环断裂（H1 / H2）**：将多文件静态包放入单一共享沙箱源（`sandbox.example.com`）并同时授予 `allow-scripts` 与 `allow-same-origin`，直接违背 `PRD-02 §6.3` 防跨产物横向越权的红线；同时 `/a/{render_token}` 的实时校验逻辑写死了公开分享表条件，导致默认私有空间的工作区内部 HTML 产物预览完全失效。
2. **与后端详设（`DESIGN-05`）及 `PRD-02` 存在系统性底层契约分裂（H3）**：`Go 1.23+` 声明与 `Go 1.24` 才引入的 `os.Root` 无法编译；媒体垃圾回收（Garbage Collection, GC）沿用旧口径 `R1–R4` 而遗漏 `PRD-02 §5.4` 的 `R3`（公开分享固定版本锁定根），存在线上误删断图风险；TOTP 多因素认证（Multi-Factor Authentication, MFA）相关表与安全审计表在 `DESIGN-05` 完整数据定义语言（Data Definition Language, DDL）中完全缺失；9 张核心物理表名、包结构与环境变量全面分叉。
3. **并发事务与实时事件总线隐藏高危竞态（H4）**：跨空间移动在双空间顾问锁事务内同步执行对象存储复制易引发连接池雪崩；基于 `BIGSERIAL event_seq` 的并发事务提交乱序叠加前端单调游标过滤会导致服务器推送事件（Server-Sent Events, SSE）变更永久静默丢失。
4. **跨文档局部规格漂移与运维参数自相矛盾（M1–M5）**：包括 `34px` 生命周期栏与 `DESIGN-03` `<= 104px` 固定外框预算冲突、错误码二义性与缺项、拨号期服务端请求伪造（Server-Side Request Forgery, SSRF）缺少 IPv6 NAT64 前缀阻断、反向代理 `64 MiB` 上限阻断 `100 MiB` 合法附件上传，以及容量模型中 `<= 512 MiB` 总栈预算与 PostgreSQL `shared_buffers = 2GB` 自相矛盾。

### 1.2 严重级别统计

| 严重级别 | 数量 | 判定口径与阻塞状态 |
| :--- | :---: | :--- |
| **高（High）** | **4** | **阻塞项**：存在安全隔离击穿、核心功能 100% 不可用、数据误删断图、高并发静默丢事件或底层契约无法编译/落地问题。 |
| **中（Medium）** | **5** | **必改项**：存在跨文档布局/错误码契约冲突、SSRF 与运维部署边界缺口或文档内部容量预算自相矛盾。 |
| **低（Low）** | **2** | **建议项**：部署安全提示补强、哈希锁键计算归属澄清及术语细节打磨。 |
| **最终裁决** | — | **`CHANGES_REQUESTED`**（须清零全部 High 与 Medium 项后重新复核） |

### 1.3 核验状态分层声明

- **已核实**：本文所有行号定位、表名/字段/错误码对比、安全头与 CSP 差异、内存预算矛盾均已通过直接通读 `DESIGN-01`、`PRD-00`–`PRD-06` 与 `DESIGN-02`–`DESIGN-06` 原文逐条核实。
- **推断**：蓝方证伪场景中的并发提交乱序丢事件、锁内 I/O 连接池枯竭与跨产物同源存储投毒为基于 PostgreSQL `READ COMMITTED` / 浏览器同源策略 / Go 标准库版本的确定性机理推演。
- **待验证**：当前处于 Stage-2 设计评审阶段，尚未存在 Go / TypeScript 业务源码与集成测试环境；所有修复后的契约需在实现阶段通过 `AV-01`–`AV-07` 自动化压测与真实无头浏览器实测闭环验证。

---

## 2. 蓝方证伪场景（Red/Blue Adversarial Falsification Scenarios）

### 证伪场景 1：单域多产物同源共享导致的跨空间横向投毒与公开分享越权（击穿 H1）

- **攻击前提**：按 `DESIGN-01 §3.1 / §4.4`（L286、L422）部署 `Profile B / C`，所有 HTML 产物共用单一固定沙箱域名 `https://sandbox.example.com`，路径形式为 `/a/{render_token}/{subpath}`；多文件静态包授予 `<iframe sandbox="allow-scripts allow-same-origin allow-downloads allow-forms">`。
- **复现与攻击路径**：
  1. 攻击者通过外部网页或文档中的间接提示注入，诱导 AI 代理在允许写入的普通空间生成一个多文件交互式 HTML 产物 `Artifact_Evil`，其入口脚本在加载时向 `window.localStorage` / `IndexedDB` 写入恶意持久化负载，并持续监听 `BroadcastChannel`。
  2. 工作区所有者在浏览器中打开 `Artifact_Evil` 审阅，该 `<iframe>` 以**完整同源身份**运行于 `https://sandbox.example.com`。
  3. 同一浏览器中，所有者在另一标签页打开 `strict_private` 空间内的敏感多文件产物 `Artifact_Private`（例如本地数据可视化看板），同样运行于 `https://sandbox.example.com` 且拥有 `allow-same-origin`。
  4. 由于两个产物共享完全相同的 Origin（`https://sandbox.example.com`），`Artifact_Evil` 可通过 `localStorage`、`IndexedDB`、`BroadcastChannel` 或同源 `Cache API` 直接窃取或篡改 `Artifact_Private` 的客户端状态，打破了空间与产物间的隔离边界；同时，公开分享网关若按 §4.4 L422 允许公开访客加载 `allow-same-origin` + `connect-src 'self'` 多文件包，还违反了 `PRD-02 §6.3` 对公开分享网关「一律不授予 `allow-same-origin`、强制 `connect-src 'none'`」的收敛红线。
- **暴露的根因**：`DESIGN-01` 仅防住了「沙箱 ↔ 主工作区/分享网关」的纵向同源逃逸，却漏掉了 `PRD-02 §6.3` 已明确识别的「产物 A ↔ 产物 B」**横向同源越权**（需靠方案 A 每会话唯一临时泛域名子域 `https://{ephemeral_session_id}.sandbox.example.net` 根除）。

### 证伪场景 2：默认私有空间工作区内部 HTML 产物预览 100% 触发 `HTTP 410 Gone`（击穿 H2）

- **触发前提**：用户按 `DESIGN-01` 完成全新部署，默认创建 `strict_private` 空间（`egress_policy.allow_public_share = false`），在空间内新建或上传一篇交互式 HTML 产物节点，未创建任何公开分享链接，随后在工作区编辑界面点击预览。
- **故障演化路径**：
  1. 前端按 `DESIGN-01 §4.4`（L414、L428）请求后端签发 `render_token`，并在 `<iframe src="https://sandbox.example.com/a/{render_token}/index.html">` 中加载。
  2. 沙箱监听器收到 `GET /a/{render_token}/index.html` 后，严格执行 §4.4 L428 规定的强制核验：「每次均实时核验 `public_shares.status == 'active'`、`password_version` 一致、`nodes.deleted_at IS NULL` 及 `spaces.egress_policy.allow_public_share == true`，失效 `<= 1s` 返回 `HTTP 410 Gone`」。
  3. 由于该节点从未公开分享且所属空间禁止公开分享，上述校验必然失败，沙箱源恒定返回 `HTTP 410 Gone`。
  4. 结果：所有私有空间的工作区内部 HTML 产物预览完全瘫痪；反过来，若工程实现时临时绕过检查放行内部令牌，又因文档未定义 `workspace` 作用域令牌的会话状态实时回查（`sessions.revoked_at IS NULL`），在用户主动登出后 `15 分钟` 有效期内旧 `render_token` 仍可继续读取私有产物源码。
- **暴露的根因**：`DESIGN-01 §4.4` 将「工作区内部预览」与「公开分享访客渲染」混写为单一校验链路，未建立区分 `scope = workspace | public_share` 的双作用域 `render_token` 契约，也未核验 `PRD-02 §6.4` 的 `included_embedded_node_ids` 内嵌授权边界。

### 证伪场景 3：`BIGSERIAL event_seq` 并发事务提交空洞导致 SSE 实时同步永久静默丢事件（击穿 H4）

- **触发前提**：系统按 `DESIGN-01 §5.1`（L489）在业务写事务内向 `workspace_events` 写入 `event_seq BIGSERIAL`，事务提交后异步扇出至 SSE 客户端；前端按 `DESIGN-06 §2.5.2`（L375）以 `if (evt.event_seq <= ctx.getLastEventSeq()) return;` 作为单调去重守卫。
- **故障演化路径**：
  1. `t = 0ms`：MCP 代理的 `patch_node` 长事务 `T1` 执行 `INSERT INTO workspace_events ... RETURNING event_seq`，PostgreSQL 序列立即分配 `event_seq = 1001`；`T1` 随后继续执行节点引用更新与审计写入，尚未 `COMMIT`。
  2. `t = 5ms`：用户另一终端的轻量重命名事务 `T2` 执行 `INSERT INTO workspace_events`，获得 `event_seq = 1002`，并在 `t = 8ms` 率先 `COMMIT`。
  3. `t = 9ms`：进程内 `EventBroker` 将 `event_seq = 1002` 推送至在线浏览器，前端单调守卫将本地游标推进为 `lastEventSeq = 1002`。
  4. `t = 18ms`：`T1` 终于 `COMMIT`，`EventBroker` 扇出 `event_seq = 1001`（AI 代理刚提交的新修订与 Agent Inbox 活动）。
  5. 前端收到 `event_seq = 1001`，触发 `1001 <= 1002` 判断并直接静默丢弃！不仅当前打开的文档错过实时热更新与冲突预警，连后续断线重连携带 `Last-Event-ID: 1002` 也不会补发 `1001`，造成该次 AI 变更在在线端永久失踪直至手动全页刷新。
- **暴露的根因**：PostgreSQL 序列（`BIGSERIAL`）分配发生在事务提交前而非提交时刻，并发事务提交序与序列号天然存在乱序空洞（Sequence Commit Ordering Gap）；架构层将其直接作为客户端严格单调高水位游标，在并发写入下必然出现事件空洞丢失。

### 证伪场景 4：跨空间移动持锁同步复制引发雪崩 + 媒体 GC 漏保护根引发线上分享断图（击穿 H3 + H4）

- **场景 4A（持锁外部 I/O 阻塞雪崩）**：
  1. 按 `DESIGN-01 §2.3`（L243），跨空间移动的事务顺序为先获取源/目标双空间 `pg_advisory_xact_lock`，再在事务内克隆 `media_blobs` 到目标空间独立存储键。
  2. 用户将一棵包含 80 个高分辨率附件与多文件 HTML 产物的项目子树从 `Space A` 移至 `Space B`（底层对象存储为远程 S3）。
  3. 事务持双空间树顾问锁连续执行 80 次串行/并发 S3 `CopyObject`，在网络抖动下耗时超过 `15s`：一方面触及 `DESIGN-01 §6.2`（L597）在线池 `statement_timeout = 15s` 导致移动反复失败回滚；另一方面在持锁期间，两个空间内所有常规新建文档、树排序与 MCP 写入全部阻塞在 `pg_advisory_xact_lock` 上，迅速打满 `pgxpool` 在线连接池。
- **场景 4B（`R1–R4` 遗漏 `pinned_revision` 保护根导致线上断图）**：
  1. 所有者对一篇含图片的文档的 `revision = 5` 创建固定版本公开分享（`snapshot_mode = pinned_revision`），随后在 `revision = 6` 中删除了正文里的该图片。
  2. `7 天` 后，后台压缩任务清理了旧的非检查点草稿修订（或按 `DESIGN-01 §5.2` L512 仅校验 `R1` 活跃节点、`R2` 存续修订、`R3` 导出快照锁、`R4` 宽限期，缺少 `PRD-02 §5.4` 独立的 `R3` 公开分享锁定集合，且压缩判断未把公开分享锁定作为独立保护根）。
  3. 若草稿修订 `revision = 5` 被压缩或 `MediaBlob` 被错误判定脱离 `R1–R4`，延迟 GC 物理清除该资产文件，在线公开分享页的 `/s/{key}/assets/{asset_id}/{filename}` 随即出现永久性断图。

---

## 3. 问题清单（按高 / 中 / 低分级）

### 3.1 高严重级别（High — 阻塞合入）

#### [H1] 单一共享沙箱源同时启用 `allow-scripts` 与 `allow-same-origin`，违背跨产物横向隔离红线且与 CSP 自相矛盾
- **章节与行号**：[`01-system-architecture.md`](../../design/01-system-architecture.md) §3.1（L286、L289）、§3.2（L306、L312）、§3.3（L333）、§4.4（L421–L422）、§6.3 `AV-04`（L611）
- **触发条件与后果**：
  1. 在 `Profile B / C` 下将沙箱规划为单一静态域 `https://sandbox.example.com` 并对多文件静态包授予 `allow-scripts allow-same-origin`，导致同一浏览器内不同空间、不同节点的多个 HTML 产物共享同一 Origin，可经 `localStorage`/`IndexedDB`/`BroadcastChannel` 横向窃密与投毒，直接违反 `PRD-02 §6.3` 双轨源隔离硬约束；
  2. §4.4 L421–L422 同时声明 `<iframe sandbox="... allow-forms">` 与 CSP `form-action 'none'`，属性与策略自相矛盾，且违背 `PRD-02 §6.3` 明确移除 `allow-forms` 的规定；
  3. 公开分享场景未按 `PRD-02 §6.3` 强制收敛为无 `allow-same-origin` 且 `connect-src 'none'`。
- **最小根因修复**：
  1. 对齐 `PRD-02 §6.3` 与 `DESIGN-05 §6.2` 引入双模式沙箱隔离：方案 A 要求配置泛域名独立沙箱源（`https://{ephemeral_session_id}.sandbox.example.net`）作为多文件静态包开启 `allow-same-origin` 的唯一前置条件；无泛域名时强制方案 B 不透明源（`null`，严禁 `allow-same-origin`）；
  2. 公开分享网关渲染任何 HTML 产物一律收敛为 `sandbox="allow-scripts allow-downloads"` + `connect-src 'none'`；
  3. 从 §4.4 全部场景移除 `allow-forms`，并更新 `AV-04` 增加跨产物 `localStorage`/`BroadcastChannel` 横向零共享验证断言。

#### [H2] `/a/{render_token}` 实时核验逻辑仅覆盖公开分享，导致工作区内部私有 HTML 产物预览 100% 失效且缺会话撤销校验
- **章节与行号**：[`01-system-architecture.md`](../../design/01-system-architecture.md) §3.3（L333）、§4.4（L414、L428）
- **触发条件与后果**：
  1. §4.4 声称覆盖「工作区内部预览与公开分享网关」，但 L428 要求每次请求 `/a/{render_token}/{subpath}` 均强校验 `public_shares.status == 'active'` 与 `spaces.egress_policy.allow_public_share == true`，导致所有默认 `strict_private` 空间在工作区内部预览 HTML 产物时 100% 返回 `HTTP 410 Gone`；
  2. 未定义工作区内部预览令牌对所有者会话吊销状态（`sessions.revoked_at IS NULL`）的实时校验，登出后存在最长 15 分钟的残存越权窗口；
  3. 公开分享核验未包含 `PRD-02 §6.4` 的 `included_embedded_node_ids` 与授权子树归属检查。
- **最小根因修复**：
  - 明确 `render_token` 载荷包含 `scope: "workspace" | "public_share"`、`space_id`、`node_id`、`bundle_id` 与签名绑定标识：
    - `workspace` 作用域：实时回查所有者会话有效（`revoked_at IS NULL AND expires_at > NOW()`）、`nodes.deleted_at IS NULL` 且 `nodes.space_id == token.space_id`（不查 `share_links` 与 `allow_public_share`），失效返回 `401/403`；
    - `public_share` 作用域：实时回查 `share_links.status == 'active'`、`password_version`、`expires_at`、`spaces.egress_policy.allow_public_share == true`、`spaces.status <> 'trashed'`、`nodes.deleted_at IS NULL`，并核验 `node_id` 属于该分享授权集合（`share.node_id`、`included_embedded_node_ids` 或已授权 `subtree`），任一不满足 `<= 1s` 返回 `HTTP 410 Gone`。

#### [H3] 与后端详设（`DESIGN-05`）及 `PRD-02` 存在系统性底层契约分裂（Go 版本不可编译、GC 漏保护根、MFA 表断层、9 张核心表与包结构全面分叉）
- **章节与行号**：[`01-system-architecture.md`](../../design/01-system-architecture.md) §1.1（L22、L24）、§1.3（L126–L163）、§2.2（L226–L235）、§3.3（L331–L334）、§4.1（L363–L373）、§4.5（L449）、§4.6（L455）、§5.1（L489）、§5.2（L512）
- **触发条件与后果**：
  1. **编译级矛盾**：§1.1 L22 宣称 `Go 1.23+` 且依赖 `os.Root`，而 §4.5 L449 自己注明 `Go 1.24+ os.Root`（`os.Root` 为 Go 1.24 新增 API，Go 1.23 下直接编译失败；`DESIGN-05` 基线为 `Go 1.24+`）；
  2. **数据安全缺陷（GC 保护根缺失）**：全文仅定义 `R1–R4`，遗漏 `PRD-02 §5.4` 与 `DESIGN-05` 明确的 `R3`（公开分享，尤其是固定版本 `pinned_revision` 锁定的修订与产物包），存在误删线上公开分享引用资产的风险；
  3. **持久化契约断层**：`DESIGN-01` 将 `owner_mfa_totp`、`owner_recovery_codes`、`security_audit_logs` 与 `X-Budde-CSRF` 写入核心 SSOT 与安全认证链路，但 `DESIGN-05 §2.2` 完整 DDL 中这 3 张表与 MFA 挑战流程、`X-Budde-CSRF` 中间件全部不存在；
  4. **核心表名/目录/环境变量全面分叉**：`DESIGN-01` 与 `DESIGN-05` 存在 9 处物理表名分叉（`owner_sessions`/`sessions`、`media_blobs`/`assets`、`node_asset_refs`/`asset_refs`、`item_types`/`lifecycle_types`、`agent_activities`/`activities`、`pending_egress_approvals`/`egress_approval_requests`、`public_shares`/`share_links`、`workspace_events`/`realtime_events`、`sync_leases`/`sync_target_leases`），Go 目录树（`internal/{domain,app,infra,transport}` vs `internal/{config,db,domain,service,transport,worker}`）与环境变量（`BUDDE_APP_LISTEN`/`BUDDE_WORKSPACE_LISTEN`、`BUDDE_SANDBOX_PUBLIC_ORIGIN`/`BUDDE_SANDBOX_ORIGIN`）亦完全不一致，工程落地将直接陷入实现冲突。
- **最小根因修复**：
  1. 将后端运行时统一升级为 **`Go 1.24+`**；
  2. 将媒体 GC 保护集合全文升级为 **`R1–R5`**，与 `PRD-02 §5.4` 逐项编号一致（`R3` 为存续公开分享锁定，`R4` 为在途导出/同步/发布作业锁，`R5` 为 24h 上传/复活宽限期）；
  3. 对齐 `DESIGN-01` 与 `DESIGN-05` 的唯一物理契约基线：统一物理表名、Go 目录结构与环境变量名（或在 `DESIGN-01` §2.2 明确给出「逻辑实体名 → `DESIGN-05` 唯一物理表名」对照列）；
  4. 明确裁决 TOTP MFA、`security_audit_logs` 与 `X-Budde-CSRF` 是否进入 v1 必选基线：若纳入，须同步在 `DESIGN-05` 补齐 DDL 与中间件；若作为后续安全增量，须在 `DESIGN-01` 标注可选/阶段边界，消除跨文档失真。

#### [H4] 跨空间移动持锁同步复制引发雪崩，且 `BIGSERIAL event_seq` 并发乱序提交导致 SSE 事件永久静默丢失
- **章节与行号**：[`01-system-architecture.md`](../../design/01-system-architecture.md) §2.3 第 2 点（L243）、§5.1 第 2 点（L489）、§5.2（L509）、§6.2（L597）
- **触发条件与后果**：
  1. §2.3 L243 将 `media_blobs` 跨空间克隆置于双空间 `pg_advisory_xact_lock` 事务内部，当大子树包含数十个媒体对象且底层为远程 S3 时，长耗时网络复制会阻塞双空间全部树写操作并触及 `15s` `statement_timeout` 引发雪崩（与 `DESIGN-05 §3.1` 正确的「事务前预复制」设计相悖）；
  2. §5.1 L489 在业务事务内以 `BIGSERIAL` 分配 `event_seq` 并在提交后异步扇出，PostgreSQL 并发提交乱序（`seq=1002` 早于 `seq=1001` 提交）会导致前端单调守卫静默永久丢弃 `seq=1001`（详见证伪场景 3）；
  3. 未明确 `EventBroker` 与 `Async Search Indexer` 的独立常驻 `LISTEN` 非池化连接（避免受 `statement_timeout = 15s` 杀断）及索引器持久化消费水位表。
- **最小根因修复**：
  1. 将 §2.3 跨空间移动明确拆为两阶段：**事务前只读扫描 `S_blobs` 并向目标空间独立 `storage_key` 幂等预复制** → 持双空间升序顾问锁短事务仅做数据库元数据迁移与引用重绑定（回滚残留交由延迟 GC 清理）；
  2. 修正 §5.1 事件序列机制：明确采用**提交后单调序列化扇出**（或数据库 `pg_current_xact_id()` 确认高水位 / 客户端维护带滑动窗口的 `seenEventIds` 去重集 + 延迟水位推进，避免把未提交乱序 `BIGSERIAL` 直接用于丢弃判断），并显式规定 `LISTEN/NOTIFY` 使用独立无 `statement_timeout` 专用连接、为 `Async Search Indexer` 指定持久化检查点存储。

---

### 3.2 中严重级别（Medium — 必改项）

#### [M1] 前端布局几何与 `DESIGN-03` 硬不变量冲突（`34px` 生命周期栏、移动端 4-Tab 槽位、导轨 Agent Inbox 归属与 HTML 产物模式）
- **章节与行号**：[`01-system-architecture.md`](../../design/01-system-architecture.md) §1.4 表（L173、L176、L177、L180）
- **触发条件与后果**：
  1. §1.4 L177 要求挂载 `34px` 文档内生命周期属性栏，与 `DESIGN-03 §1.1 / §2.3` 规定的「桌面固定 Chrome 严格 `<= 104px`（`40 + 38 + 26`），严禁在 `38px` 栏下叠加第二层常驻条」冲突（若不明确其属于可滚动文档头内联块，将导致前后端与布局规范打架）；
  2. §1.4 L180 移动端 4-Tab 导航槽位定义为「文档树 / 当前文档 / 生命周期 / Agent Inbox」，与 `DESIGN-03 §6.2`（槽位 1 为「开始 Home」）不一致；
  3. §1.4 L173 将全局 Agent Inbox 放在左导轨（与 `DESIGN-02`/`DESIGN-03` 一致，但与 `PRD-00 §5.2` 放在右导轨存在演进差异却未显式说明裁决）；L176 将 HTML 产物工具栏写死为 `Preview | Source`，遗漏了 `PRD-02 §4.3` 对单文件宽画布（`>= 960px`）支持 `Preview | Split | Source` 的约定。
- **最小根因修复**：
  - 统一 §1.4 与 `DESIGN-03` / `DESIGN-06` 的几何口径：明确 `34px` 生命周期栏若启用须置于可滚动文档头或收敛为 `38px` 顶栏内嵌 `24px` 胶囊，保证固定 Chrome `<= 104px`；统一移动端 4-Tab 槽位、左导轨全局 Agent Inbox 与右导轨当前文档审阅上下文的职责分工（显式标注相对 `PRD-00` 草案的架构收敛说明），补齐单文件 HTML 产物宽画布 `Split` 说明。

#### [M2] 统一错误码映射存在状态码摇摆、规范码缺项与未注册别名
- **章节与行号**：[`01-system-architecture.md`](../../design/01-system-architecture.md) §2.4（L250–L268）、§4.5（L437）
- **触发条件与后果**：
  1. `ERR_NODE_CYCLE_DETECTED` 标注为 `409 / 422`，违背 `PRD-00 §4.6` 与 `AC-M1-01` 全局唯一 `409 Conflict` 裁决，易导致前后端各自实现不同状态码断言；
  2. 遗漏 `PRD-00 §4.6` 的独立标准错误码 `ERR_PUBLISH_TARGET_NOT_ALLOWED`（`403`）与 `ERR_INVALID_LIFECYCLE_TRANSITION`（`422`）；
  3. §4.5 L437 出现未在 `PRD-00 §4.6` 或 `DESIGN-05 §4.1` 注册的别名 `ERR_SSRF_BLOCKED`；§2.4 L266 将 `422` 与 `403` 混写在同一行未做一一映射。
- **最小根因修复**：
  - 将 §2.4 表收敛为严格的 `1 错误码 : 1 HTTP 状态码` 映射：`ERR_NODE_CYCLE_DETECTED` 锁定 `409`；拆出 `ERR_PUBLISH_TARGET_NOT_ALLOWED`（`403`）、`ERR_INVALID_LIFECYCLE_TRANSITION`（`422`）、`ERR_SYNC_ENDPOINT_FORBIDDEN`（`403`）、`ERR_VALIDATION_FAILED`（`422`）；移除 §4.5 未注册错误码 `ERR_SSRF_BLOCKED`。

#### [M3] `SafeHTTPClient` 漏检 IPv6 NAT64 前缀、缺生产协议/端口约束且 Publish 与 S3 不应共享单一客户端实例
- **章节与行号**：[`01-system-architecture.md`](../../design/01-system-architecture.md) §4.5（L432–L449）
- **触发条件与后果**：
  1. IPv6 保留网段仅还原 `::ffff:0:0/96`，遗漏了 RFC 6052/8215 的 NAT64 映射前缀 `64:ff9b::/96` 与 `64:ff9b:1::/48` 以及文档/丢弃前缀 `100::/64`、`2001:db8::/32`（存在借助 NAT64 网关探测内网 IPv4 的 SSRF 绕过风险）；
  2. 未显式约束 `PublishTarget` 在生产 `Profile B/C` 强制 `https://` 且严禁 `insecure_skip_verify`；
  3. 声称 `PublishTarget` 与 `S3-Compatible` 共用唯一 `SafeHTTPClient`，但前者硬上限超时 `30s` 且禁自定义跳过校验证书，后者需支持每目标独立 `custom_ca_pem` 与最长 `600s` 大分片上传超时，共享单一 `http.Client` 实例将导致 TLS 与超时配置冲突。
- **最小根因修复**：
  - 改为共享底层 `NewSafeDialer(allowedCIDRs)` 工厂，由 `Publish` 与每个 `S3` 目标按自身超时与 TLS 配置实例化隔离的 `http.Transport`；补全 IPv6 NAT64（`64:ff9b::/96`、`64:ff9b:1::/48`）及 RFC 保留测试网段至默认阻断集；明确 `PublishTarget` 生产态强制 `https://` 与禁 `insecure_skip_verify`。

#### [M4] 反向代理 `64 MiB` 请求体上限阻断 `PRD-02` 默认 `100 MiB` 附件上传，且缺失优雅停机（Graceful Shutdown）契约
- **章节与行号**：[`01-system-architecture.md`](../../design/01-system-architecture.md) §3.4 第 4 点（L354）、§5.2（L492–L512）
- **触发条件与后果**：
  1. §3.4 L354 建议将 `App Origin` 反向代理单请求体上限设为 `64 MiB`，但 `PRD-02 §5.3` 与 `DESIGN-05 §4.1` 规定普通附件与音视频默认上限为 `100 MiB`（实例硬上限 `250 MiB`），按此部署会导致 `64–100 MiB` 合法文件全部在反代层被 `HTTP 413` 拦截；
  2. 全文未定义进程收到 `SIGTERM` 时的优雅停机与租约释放顺序，重启升级时正在执行的 `Publish` / `Sync` 任务会遗留过期租约锁死直至租约超时回收。
- **最小根因修复**：
  - 将 §3.4 反向代理配置细化为按路径分级上限：媒体上传路由（`/api/v1/spaces/*/media`）至少 `110 MiB`（对齐实例附件上限 + Multipart 封装余量），HTML ZIP 上传路由 `64 MiB`，MCP `/mcp` 路由 `16 MiB`，其余常规 API 路由 `4 MiB`；
  - 在 §5.2 补齐 4 步优雅停机契约（停止新请求接入 → 通知 SSE 关闭 → 等待短事务/异步 Worker 上下文取消并主动释放 `sync_target_leases` 与 `external_publications.lease_owner` → 关闭 `pgxpool`）。

#### [M5] 性能与容量章节内部内存预算自相矛盾，且缺失 `Full Snapshot` 外部二进制依赖与加密模式跨文档对齐
- **章节与行号**：[`01-system-architecture.md`](../../design/01-system-architecture.md) §1.1（L22）、§4.6（L472）、§6.1（L584）、§6.2（L593–L595）
- **触发条件与后果**：
  1. §6.1 L584 要求「标准 50k 库总栈 `<= 512 MiB`」，但 §6.2 L594 对同一 50k 基准档推荐 PostgreSQL `shared_buffers = 2GB`（仅数据库共享缓存即达 `2,048 MiB`，两者直接矛盾 4 倍，导致 `AV-07` 验收标准不可执行）；
  2. §1.1 强调「单一静态二进制」，未说明 `Full Snapshot` 逻辑一致转储依赖运行时外部工具 `pg_dump`（`postgresql16-client`）与 `zstd`（对应 `DESIGN-05 §6.1` Dockerfile），会导致裸机部署用户启用快照时报错才发现缺依赖；
  3. §4.6 L472 仅写 `age` 公钥模式，未明确说明与 `PRD-00 AC-M4-02` / `DESIGN-05 §5.2.3` 中可选 `aes256_gcm` 模式的收敛裁决。
- **最小根因修复**：
  - 修正 §6.1 / §6.2 预算口径：区分「Go 进程空闲 RSS `<= 80 MiB`」「轻量 10k 档总栈 `<= 512 MiB`（PG `shared_buffers = 128MB–256MB`）」与「50k 压测基准档硬件配置 `4 vCPU / 8 GiB RAM`（PG `shared_buffers = 2GB`）」；
  - 在 §1.1 与 §5.3.1 `/readyz` 明确声明 `Full Snapshot` 对同主版本 `pg_dump` / `zstd` 的外部运行时依赖及启动检测；
  - 统一 `Full Snapshot` 客户端加密模式枚举，消除与 `PRD-00` / `DESIGN-05` 的二义性。

---

### 3.3 低严重级别（Low — 建议优化）

#### [L1] `HSTS includeSubDomains` 在 `Profile B` 同根域内网场景下的误锁风险未提示
- **章节与行号**：[`01-system-architecture.md`](../../design/01-system-architecture.md) §3.4 第 2 点（L349）
- **触发条件与后果**：在 `Profile B` 中若用户将公网 `share.example.com` 与无公开证书的内部子域挂在同一根域下，在根域或共享前缀盲目下发 `includeSubDomains` 会锁死内网子域 HTTP 访问。
- **最小根因修复**：补充说明仅在具体独立 FQDN 或确认全部子域均具备有效 TLS 证书时附加 `includeSubDomains`。

#### [L2] 顾问锁键 `hashtext(space_id)` 计算位置与部分术语首现格式可进一步精确
- **章节与行号**：[`01-system-architecture.md`](../../design/01-system-architecture.md) §1.2（L59）、§1.3（L145）、§2.2（L231）、§2.3（L240）
- **触发条件与后果**：
  1. §2.3 L240 写 `k = hashtext(space_id)`，未明确须**全部在 PostgreSQL SQL 内执行 `hashtext($1)`** 或**全部在 Go 侧以确定性 `fnv32a` 计算 `int32`**，防止混合实现产生两套不同锁键导致防环失效；
  2. `OCC`、`TOCTOU`、`LRU`、`CSPRNG`、`GFS` 等英文缩写首次出现处可补齐「中文（English）」全称；§2.2 L231「右侧 Agent Inbox」与 §1.4 L173「左导轨：全局 Agent Inbox」口径宜统一。
- **最小根因修复**：锁定锁键计算唯一归属（建议 Go 侧统一以 `fnv32a(space_id)` 转为 `int32` 排序后传参给 SQL，天然兼容跨空间升序排序，无需先查库算 `hashtext`）；补全术语首现释义并统一左右导轨描述。

---

## 4. 跨文档契约对齐核查表（对比 PRD 与相邻设计文档）

| 核查维度 | 上游权威基线（`PRD-00`–`PRD-06`） | 相邻设计文档（`DESIGN-02`–`06`） | `DESIGN-01` 现状 | 对齐结论 |
| :--- | :--- | :--- | :--- | :---: |
| **开源纯净度（`L0–L2`）** | `PRD-00 §1.2`：零私有环境、零专有外部产品耦合 | `DESIGN-02`–`06` 均遵循 `L0–L2` 纯净度 | 静态扫描零违规词、零机械/物理类比 | **通过** |
| **Go 运行时与本地安全驱动** | `PRD-06 §2.3`：`os.Root` / `openat+O_NOFOLLOW` | `DESIGN-05 §1 / §5.2.1`：`Go 1.24+` + `os.OpenRoot` | §1.1 写 `Go 1.23+` 却用 `os.Root`，§4.5 写 `Go 1.24+` | **不通过（H3）** |
| **HTML 产物沙箱双模式隔离与 CSP** | `PRD-02 §6.3`：每会话临时子域防横向越权；移除 `allow-forms`；公开分享禁 `allow-same-origin` 与 `connect-src 'none'` | `DESIGN-05 §4.4 / §6.2`：支持 `*.sandbox.example.net` 泛域临时子域 | 单一静态 `sandbox.example.com` + 多文件授 `allow-same-origin` + 保留 `allow-forms`；`/a/{render_token}` 漏工作区内部预览 | **不通过（H1, H2）** |
| **物理数据表、包目录与环境变量** | `PRD-00 §3.2` 定义逻辑实体基线 | `DESIGN-05 §1.1 / §2.2 / §6.2` 定义唯一 DDL、包树与环境变量 | 9 张物理表名、Go 4 层目录树与关键环境变量全部与 `DESIGN-05` 分叉；`owner_mfa_totp` 等 3 表在 `DESIGN-05` 中缺失 | **不通过（H3）** |
| **媒体两阶段 GC 保护集合** | `PRD-02 §5.4`：`R1–R5`（含 `R3` 公开分享固定版本锁定） | `DESIGN-05 §1.1 / §5.3`：`R1–R5` | 全文沿用旧 `R1–R4`，遗漏公开分享 `pinned_revision` 保护根 | **不通过（H3）** |
| **跨空间移动与防写偏斜锁协议** | `PRD-01 §3.5.2`、`PRD-05 §3.3` | `DESIGN-05 §3.1 / §3.5`：事务前预复制对象 + 双空间升序锁 + `spaces FOR UPDATE` | `spaces FOR UPDATE` 对齐，但跨空间移动将媒体克隆放在双空间锁内 | **部分通过（H4）** |
| **实时事件总线（SSE + BroadcastChannel）** | `PRD-01 §6.2`：SSE + `Last-Event-ID` + 回声抑制 | `DESIGN-05 §4.2`（`pg_notify`）、`DESIGN-06 §2.5.2`（单调守卫） | `BIGSERIAL` 并发提交空洞与前端单调丢弃冲突，缺少防乱序与独立 `LISTEN` 连接规范 | **不通过（H4）** |
| **SSRF 拨号期防护** | `PRD-05 §6.2`、`PRD-06 §2.2`：Fail-Closed 拨号校验 + 禁重定向 | `DESIGN-05 §5.1`：`NewSSRFSafeTransport` + `Unmap()` | 覆盖基本网段与禁重定向，但缺 IPv6 NAT64 前缀、生产态 HTTPS 强制及 Publish/S3 客户端隔离 | **部分通过（M3）** |
| **桌面/移动端收敛布局几何** | `PRD-00 §5.2`：42/248/40/38/288/26px + `34px` 生命周期栏 | `DESIGN-03 §1.1 / §6.2`：固定 Chrome 严格 `<= 104px`；移动槽位 1 为 Home | §1.4 仍写 `34px` 栏且未澄清非固定 Chrome；移动端 4-Tab 槽位与 HTML 产物 `Split` 口径分叉 | **不通过（M1）** |
| **标准错误码注册表** | `PRD-00 §4.6`：`ERR_NODE_CYCLE_DETECTED` 唯一 `409`；含 `ERR_PUBLISH_TARGET_NOT_ALLOWED` | `DESIGN-05 §4.1`、`DESIGN-06 §1.5` | `ERR_NODE_CYCLE_DETECTED` 写 `409/422`，缺 2 项标准码，多出未注册 `ERR_SSRF_BLOCKED` | **不通过（M2）** |
| **反向代理上限与容量预算** | `PRD-02 §5.3`：默认附件 `100 MiB`；`PRD-01`：50k 检索 `P95 < 150ms` | `DESIGN-05 §4.1 / §6.1`：附件 `100 MiB`、`pg_dump` 容器依赖 | 反代 `64 MiB` 阻断 `100 MiB` 合法附件；§6.1 `512 MiB` 总栈与 §6.2 `shared_buffers=2GB` 自相矛盾；缺优雅停机与 `pg_dump` 依赖说明 | **不通过（M4, M5）** |

---

## 5. 修订门禁清单（解除 `CHANGES_REQUESTED` 的必做项）

完成以下 9 项修改后，可提交进入复核：

1. **修复 H1**：重构 §3.1–§3.3 与 §4.4 HTML 产物沙箱章节，采用 `PRD-02 §6.3` 双模式隔离（多文件 `allow-same-origin` 强制绑定每会话唯一临时泛域名子域，公开分享统一禁止 `allow-same-origin` 且 `connect-src 'none'`，全量移除 `allow-forms`）。
2. **修复 H2**：将 `/a/{render_token}` 升级为 `workspace | public_share` 双作用域令牌，补齐工作区会话实时吊销核验与公开分享 `included_embedded_node_ids`/授权子树归属核验。
3. **修复 H3**：统一 `Go 1.24+` 基线；将媒体 GC 保护集合补全为 `R1–R5`；与 `DESIGN-05` 双向收敛物理表名、Go 目录结构、环境变量，并明确 TOTP MFA、`security_audit_logs` 与 `X-Budde-CSRF` 的权威范围与 DDL 落位。
4. **修复 H4**：将跨空间移动媒体对象复制移出双空间顾问锁事务之前执行预复制；消除 `BIGSERIAL event_seq` 并发提交空洞丢事件缺陷，并明确独立 `LISTEN` 非池化连接与搜索索引器持久化水位。
5. **修复 M1–M5**：对齐 `DESIGN-03` `<= 104px` 固定 Chrome 与移动端 4-Tab 槽位；收敛 §2.4 唯一 HTTP 状态码与标准错误码全集；补全 SSRF IPv6 NAT64 前缀与 Publish/S3 客户端实例隔离；将媒体上传反代上限对齐 `>= 110 MiB` 并补齐优雅停机契约；消除 §6.1/§6.2 内存预算自相矛盾并显式声明 `pg_dump` 运行时依赖与快照加密模式口径。

---

## 6. 二轮独立复核与放行结论（Round 2 Re-Verification）

| 复核属性 | 内容 |
| :--- | :--- |
| **复核对象** | [`docs/design/01-system-architecture.md`](../../design/01-system-architecture.md)（Architecture Baseline v1.1，662 行） |
| **复核方式** | 直接从磁盘全量重读修订后文档 + 静态一致性与 `L0–L2` 开源纯净度扫描 + 逐项机理回归检查 |
| **残余高严重级别（High）** | **0** |
| **残余中严重级别（Medium）** | **0** |
| **最终门禁结论** | **`APPROVED`（通过放行）** |

### 6.1 逐项关闭核验矩阵

| 编号 | 原严重级别 | 修订落位（v1.1 行号） | 独立核验结果与机理检查 | 处置状态 |
| :---: | :---: | :--- | :--- | :---: |
| **H1** | 高 | §3.1（L301、L304）、§3.3（L344、L348）、§4.4（L444–L468）、§6.3 `AV-04`（L659） | 已核实：工作区多文件静态包授予 `allow-same-origin` 严格绑定每会话唯一随机泛域名临时子域（无 Cookie、禁 Service Worker、禁跨产物复用）；无泛域名自动降级为不透明源（`null`，禁 `allow-same-origin`）；公开分享网关全形态统一收敛为 `sandbox="allow-scripts allow-downloads"` + `strict_offline` + `connect-src 'none'` + `form-action 'none'`；全文全部有效场景已彻底移除 `allow-forms`（剩余出现均为显式禁用/验证断言）。 | **已关闭** |
| **H2** | 高 | §3.3（L342、L344）、§4.4 第 3 点（L460–L463）、§6.3 `AV-04`（L659） | 已核实：`render_token` 已拆分为 `workspace` 与 `public_share` 双作用域。`workspace` 作用域由 `POST /api/v1/nodes/{id}/artifact-session` 签发，每次请求实时核验 `sessions.revoked_at IS NULL AND expires_at > NOW()` 与节点/空间存活归属（不查 `share_links` 与 `allow_public_share`），修复私有空间预览恒返 `410` 与登出后 15 分钟越权窗口；`public_share` 作用域补齐 `included_embedded_node_ids` 与授权子树核验，失效 `<= 1s` 返回 `HTTP 410 Gone` + `Cache-Control: no-store`。 | **已关闭** |
| **H3** | 高 | §1.1（L22、L24）、§1.3（L124–L172）、§2.1–§2.2（L214–L244）、§3.3（L342–L350）、§4.1（L382–L398）、§5.2（L568–L574） | 已核实：后端运行时全文统一为 `Go 1.24+`（零 `Go 1.23` 残留），与 `os.OpenRoot` 一致；媒体 GC 保护集合全文升级为 `R1–R5`（含 `R3` 公开分享固定版本锁定与 `R4` 作业锁、`R5` 24h 宽限期，零 `R1–R4` 残留）；9 张核心物理表名、Go 目录树与环境变量已 100% 对齐 `DESIGN-05`（零旧名残留）；明确 `security_audit_logs` 与 `X-Budde-CSRF` 为 v1 必选基线、TOTP MFA 表为 v1 可选安全模块，并声明须在 `DESIGN-05` 同步落位。 | **已关闭** |
| **H4** | 高 | §2.3（L254–L256）、§5.1（L535–L546）、§5.2（L568）、§6.2（L639）、§6.3 `AV-02`（L657） | 已核实：跨空间移动已重构为「阶段 1 锁外只读扫描并幂等预复制媒体对象 + 阶段 2 双空间升序顾问锁纯数据库短事务（含并发新增 `sha256` 差集复核最多重试 3 次及旧空间在途提案/审批作废）」，消除持锁网络 I/O 阻塞雪崩；`realtime_events` 引入 `tx_xid xid8 DEFAULT pg_current_xact_id()` 配合 `pg_snapshot_xmin(pg_current_snapshot())` 仅下发提交安全水位 `safe_watermark_seq` 作为 SSE `id:`，叠加前端 `seenEventIds`（2,000 ULID）滑动去重与单节点 `revision_number` 守卫，从数学上根除 `BIGSERIAL` 并发提交空洞丢事件；明确独立非池化 `LISTEN` 连接（`statement_timeout = 0`）与 `worker_checkpoints` 持久化消费水位表。 | **已关闭** |
| **M1** | 中 | §1.4（L176–L189） | 已核实：桌面端固定垂直外框严格锁定 `<= 104px`（`40 + 38 + 26`），生命周期呈现明确 `0px` 固定外框额外开销（`38px` 顶栏内嵌 `24px` 胶囊 + 可滚动 `.doc-header` 内可选 `34px` 摘要条）；移动端 4-Tab 底部导航槽位、左/右导轨 Agent Inbox 职责分工说明及单文件 HTML 产物宽画布（`>= 960px`）`Split` 模式均已与 `DESIGN-03` / `PRD-02 §4.3` 对齐。 | **已关闭** |
| **M2** | 中 | §2.4（L264–L290）、§4.5（L485） | 已核实：§2.4 收敛为严格 `1 错误码 : 1 HTTP 状态码` 映射，`ERR_NODE_CYCLE_DETECTED` 锁定唯一 `409`，补齐 `ERR_PUBLISH_TARGET_NOT_ALLOWED`（`403`）与 `ERR_INVALID_LIFECYCLE_TRANSITION`（`422`），拆分 `ERR_SYNC_ENDPOINT_FORBIDDEN`（`403`）与 `ERR_VALIDATION_FAILED`（`422`），移除未注册别名 `ERR_SSRF_BLOCKED`。 | **已关闭** |
| **M3** | 中 | §4.5（L470–L498）、§6.3 `AV-05`（L660） | 已核实：改为底层共享 `NewSafeDialer` 工厂、按调用方实例化隔离 `http.Transport`（`PublishTarget` 生产态强制 `https://`、禁 `insecure_skip_verify`、`1s..30s` 超时、`Proxy: nil`；`S3-Compatible` 每目标独立 TLS 与最长 `600s` 超时）；默认阻断网段补齐 `64:ff9b::/96`、`64:ff9b:1::/48`、`100::/64`、`2001:db8::/32`、`fec0::/10` 及 RFC 5737 IPv4 段；支持双栈校验后顺序拨号回退并拒收带 Zone 的 IPv6 字面量。 | **已关闭** |
| **M4** | 中 | §3.4（L363–L371）、§5.2（L576–L582）、§6.3 `AV-06`（L661） | 已核实：反向代理请求体上限已按路径分级对齐（媒体上传 `>= 110 MiB` 覆盖默认 `100 MiB` 附件上限，HTML ZIP `64 MiB`，分片导入 `>= 20 MiB`，MCP `16 MiB`，常规 API `4 MiB`，分享鉴权 `16 KiB`）；补齐 `SIGTERM` / `SIGINT` 4 步优雅停机与租约主动释放契约。 | **已关闭** |
| **M5** | 中 | §1.1（L22）、§4.6（L519）、§5.3.1（L593–L604）、§6.1–§6.3（L626–L662） | 已核实：分档内存预算自洽（Go 空闲 RSS `<= 80 MiB`、10k 轻量总栈 `<= 512 MiB`、50k 基准档 `4 vCPU / 8 GiB RAM` 含 `shared_buffers=2GB`）；§1.1 与 `/readyz`（`snapshot_tools` 检查）已显式声明 `pg_dump` / `pg_restore` 与 `zstd` 运行时依赖；`Full Snapshot` 加密枚举统一收敛为 `none | age`。 | **已关闭** |
| **L1 / L2** | 低 | §1.1、§2.2–§2.3、§3.4、§4.1–§4.2 | 已核实：`HSTS includeSubDomains` 误锁提示已补充；树顾问锁键计算锁定 Go 侧 `int32(fnv32a(space_id))`；首现术语与左右导轨措辞已统一。 | **已关闭** |

### 6.2 回归检查、开源纯净度与跨文档同步注记

1. **开源纯净度与无新回归**：静态扫描确认修订版 `01-system-architecture.md` 零私有宿主/个人域名/专有产品泄露，零本地绝对路径泄露，无新增状态机或安全边界回归。
2. **下游配套文档同步提醒（不阻塞 `DESIGN-01` 放行）**：在后续 `DESIGN-05` 与 `DESIGN-06` 修订收敛时，须同步落位本次架构收敛新增的 4 项跨文档契约：① `DESIGN-05` 补齐 `security_audit_logs`、可选 `owner_mfa_totp`/`owner_recovery_codes`、`worker_checkpoints`、`realtime_events.tx_xid` DDL、`X-Budde-CSRF` 中间件，并将快照加密枚举统一收敛为 `none | age`；② `DESIGN-05` 顾问锁键计算统一对齐 Go 侧 `int32(fnv32a(space_id))`；③ `DESIGN-06` §2.5.2 将前端 SSE 去重由 `event_seq <= lastEventSeq` 升级为 `seenEventIds`（ULID）滑动集合 + `safe_watermark_seq` 续传游标；④ 文本层面可选将两处沿用上游文档的比喻词做进一步纯工程化润色。
3. **最终裁决**：`DESIGN-01`（`docs/design/01-system-architecture.md`）全部高、中、低严重级别发现均已根因闭合，满足 Stage-2 架构设计基线放行条件，判定 **`APPROVED`**。
