# `DESIGN-05` 独立红蓝对抗评审报告（后端技术方案设计）

- **被审文档**：[`docs/design/05-backend-technical-spec.md`](../../design/05-backend-technical-spec.md)（后端技术方案设计：Go + PostgreSQL 16）
- **对照基线**：
  - 需求基线：[`PRD-00`](../../prd/00-master-prd.md) 至 [`PRD-06`](../../prd/06-storage-sync-and-portability.md)
  - 相邻设计基线：[`DESIGN-01 系统架构设计`](../../design/01-system-architecture.md)、[`DESIGN-06 前端技术方案设计`](../../design/06-frontend-technical-spec.md)
- **评审角色**：独立领域评审专家（红蓝对抗 / 蓝方证伪审查）
- **评审结论**：**`CHANGES_REQUESTED`（不予通过，须先修复全部高、中严重级别缺陷后复审）**

---

## 1. 总体结论与严重级别统计

### 1.1 严重级别统计

| 严重级别 | 数量 | 结论影响 | 核心缺陷聚焦 |
| :--- | :---: | :--- | :--- |
| **高（High）** | **6** | **合入阻塞（Blocker）** | 跨空间迁移与自身非延迟外键死锁并遗漏 7 表 `space_id` 同步；`ON DELETE RESTRICT` 与 `CASCADE` 触发序导致永久清除 HTML 产物与空间必然报错；删除初始阶段触发部分唯一索引冲突；沙箱 `/a/{render_token}` 阻断私有工作区预览且与前端隔离轨道撕裂；与 `PRD-00`/`DESIGN-01`/`DESIGN-06` 多处核心契约与安全表分裂；SSRF 拨号器双栈断联与超时/保留前缀缺口 |
| **中（Medium）** | **5** | **合入阻塞（Blocker）** | `nodes` 与 `node_search_index` 双套 GIN 索引重复维护；只追加修订触发器漏锁关键审计列；静默复盘更新可能违背 `CHECK` 约束打断正常保存；全量快照重新引入已收敛否决的 `aes256_gcm` 模式；错误码状态码摇摆、信封加密 AAD 与双连接池隔离缺失 |
| **低（Low）** | **3** | 建议修复 | `html_artifact` 载荷互斥检查不严；`node_links.target_state` 软删除/恢复联动缺失；`docker-compose.yml` 缺失本地导入卷与运维端口配置 |

### 1.2 总体评价（已核实 / 推断 / 待验证分层）

- **已核实优点**：文档工程落笔较细，覆盖了单调通用唯一按时间排序标识符（ULID）、Base62 分数索引（Fractional Indexing）、双空间升序顾问锁（Advisory Lock）、`spaces FOR UPDATE` 防写偏斜（Write Skew）、抽象语法树（AST）自底向上补丁以及 Go 1.24 `os.OpenRoot` 防符号链接逃逸等关键机制；全篇严格符合左移分层（Shift Left `L0–L2`）开源纯净度要求，经全量扫描未检出任何私有宿主、个人域名、定制外部系统或专有笔记工具标识泄露。
- **已核实阻塞性问题**：将文档内的 PostgreSQL 16 数据定义语言（DDL）与事务 SQL、Go 拨号器源码及相邻设计文档（`DESIGN-01`、`DESIGN-06`）逐行交叉推演后，发现 **3 处可在真实 PostgreSQL 16 环境中 100% 确定性触发的 SQL 约束崩溃**、**2 处直接阻断核心用户链路或造成跨空间越权/拒绝服务的架构缺陷**，以及 **1 组跨文档（`PRD-00` / `DESIGN-01` / `DESIGN-06`）系统性契约分裂**。若按当前方案直接编码落地，跨空间移动、回收站永久清除、删除初始阶段、私有空间预览交互式 HTML 产物及 IPv4 容器调用双栈域名均将直接失效。
- **未验证与局限**：本次为设计文档静态推演与跨文档核验，尚未针对实际 PostgreSQL 16 实例执行集成压测；具体 `50,000` 篇文档检索延迟与并发压测数据需待实现阶段按 `AV-07` 实测确认。

---

## 2. 蓝方证伪场景（Red/Blue Adversarial Falsification）

以下 5 个具体反例均严格基于 `05-backend-technical-spec.md` 给出的真实 DDL、SQL 事务顺序与 Go 代码推演得出，无需假设极端异常即可稳定复现。

### 场景 1：跨空间移动任意含图片、HTML 产物或生命周期的节点 → 必触发 `23503` 外键崩溃，且即便绕过外键仍造成跨空间检索泄密与历史修订毁灭

- **攻击/触发路径**：
  1. 在工作区创建 `Space A`（标准空间）与 `Space B`（`strict_private` 空间）。在 `Space A` 下创建带 1 张图片引用（写入 `asset_refs`）或纳入生命周期（写入 `node_lifecycles`）的节点 `N1`。
  2. 调用 `MoveNode(N1, targetSpace = Space B)`，按文档 §3.1（L1098-1103）顺序执行：步骤 1 `UPDATE nodes SET space_id = Space B WHERE id = N1` → 步骤 2 重绑定 `asset_refs` / `html_artifact_bundles` → 步骤 3 迁移 `node_lifecycles`。
- **证伪结果（已核实）**：
  - **第一重失败（必然崩溃）**：文档 §2.2 中 `asset_refs.fk_asset_refs_same_space_node`（L403-404）、`html_artifact_bundles.fk_bundle_same_space_node`（L321-322）与 `node_lifecycles.fk_lc_same_space_node`（L489-490）均声明为 `FOREIGN KEY (space_id, node_id) REFERENCES nodes(space_id, id) ON DELETE CASCADE`，既无 `DEFERRABLE INITIALLY DEFERRED`，也无 `ON UPDATE CASCADE`。PostgreSQL 16 在步骤 1 语句结束瞬间立即检查非延迟外键，直接抛出 `SQLSTATE 23503 foreign_key_violation` 回滚事务；若调换为先更新子表 `space_id = Space B`，又因 `nodes(Space B, N1)` 尚未存在同样立即报错 `23503`。
  - **第二重失败（隐蔽跨空间越权与数据毁灭）**：即便修正外键延迟性，§3.1 仍完全遗漏更新 `node_revisions.space_id`、`node_search_index.space_id`、`node_links.source_space_id`、`activities.space_id`、`inline_comments.space_id`、`node_period_bindings.space_id`，且未作废旧空间 `pending` 态 `agent_proposals` 与 `egress_approval_requests`：
    1. 迁移完成后，`node_search_index.space_id` 仍为 `Space A`，仅持有 `Space A` 只读权限的 `McpToken` 调用 `search_nodes` 可直接搜索并读取已迁入 `strict_private` `Space B` 的文档摘录；
    2. 30 天后物理清除 `Space A` 时，上述各表的 `space_id REFERENCES spaces(id) ON DELETE CASCADE` 会静默级联删除已安全存活于 `Space B` 的节点 `N1` 的全部历史修订、检索索引、双链与评论。
  - **第三重失败（事务外预拷贝竞态断图）**：§3.1 在加锁与 `BEGIN` 前做只读资产扫描并预拷贝，若期间并发编辑向子树插入新图片，锁内事务落库将引用目标空间对象存储中不存在的 `storage_key`。

### 场景 2：永久清除单个 `html_artifact` 节点或 30 天到期永久清除任意非空空间 → PostgreSQL `ON DELETE RESTRICT` 级联序必然引发 `23503` 死锁

- **攻击/触发路径**：
  1. 用户在空间内上传 1 个交互式 HTML 产物节点 `H1`（存在 `nodes`、`html_artifact_bundles`、`artifact_file_entries`、`assets` 与 `node_revisions` 行），随后将其软删除并执行「永久清除（Purge）」；或者对包含任意图片/生命周期数据的已软删空间执行 30 天到期永久清除 `DELETE FROM spaces WHERE id = $space_id`。
- **证伪结果（已核实）**：
  - 在 PostgreSQL 中，`ON DELETE RESTRICT` 是**即时且不可延迟**的校验；当父表存在多条外键 `ON DELETE CASCADE` 指向它时，PostgreSQL 按内部约束触发器顺序（通常随建表与约束创建 OID 递增）逐表级联：
    1. `html_artifact_bundles`（L309）定义早于 `node_revisions`（L343）。执行 `DELETE FROM nodes WHERE id = H1` 时，`fk_bundle_same_space_node` 先级联删除 `html_artifact_bundles`，立即触发 `node_revisions.artifact_bundle_id REFERENCES html_artifact_bundles(id) ON DELETE RESTRICT`（L352），此时 `node_revisions` 尚未被删除，**100% 确定性抛出 `SQLSTATE 23503`**，导致所有 HTML 产物节点永远无法被永久清除；
    2. `assets`（L216）定义早于 `nodes`（L244）、`artifact_file_entries`（L329）与 `asset_refs`（L395）；`lifecycle_types`/`lifecycle_stages`（L428/444）定义早于 `node_lifecycles`（L465）。执行 `DELETE FROM spaces` 时，先级联删 `assets` 或 `lifecycle_types` 立即被子表的 `ON DELETE RESTRICT` 阻断，**导致任何非空空间永久清除任务反复失败卡死**。

### 场景 3：删除 `ItemType` 的初始阶段（`is_initial = TRUE`）→ 必然触发部分唯一索引 `23505` 崩溃

- **攻击/触发路径**：
  1. 某 `ItemType` 拥有 2 个阶段：`Stage 1`（`is_initial = TRUE`）与 `Stage 2`（`is_initial = FALSE`）。
  2. 所有者调用 `DeleteLifecycleStage(old = Stage 1, target = Stage 2)`，按文档 §3.4（L1289-1291）顺序执行事务。
- **证伪结果（已核实）**：
  - 文档 §2.2（L456-457）建立了部分唯一索引 `CREATE UNIQUE INDEX uq_lifecycle_stages_initial_per_type ON lifecycle_stages(item_type_id) WHERE is_initial = TRUE;`。PostgreSQL 唯一索引无法声明为 `DEFERRABLE`。
  - §3.4 规定「步骤 5：将 `Stage 2` 升格为 `is_initial = TRUE`」位于「步骤 6：`DELETE FROM lifecycle_stages WHERE id = Stage 1`」之前。执行步骤 5 瞬间，`Stage 1` 与 `Stage 2` 同时满足 `is_initial = TRUE`，PostgreSQL 100% 确定性抛出 `SQLSTATE 23505 unique_violation`，导致任意类型的初始阶段永远无法被删除。

### 场景 4：工作区所有者在 `strict_private` 空间预览私有 HTML 产物，及多文件产物在单沙箱域下运行 → 前者恒返 `410 Gone`，后者被前端安全守卫击穿或触发跨产物同源互读

- **攻击/触发路径**：
  1. 所有者在默认 `strict_private` 空间（`allow_public_share = false`，无 `share_links` 记录）新建或打开一个 HTML 产物节点，请求沙箱源 `/a/{render_token}/index.html` 预览；
  2. 所有者按 §6.2 `docker-compose.yml`（`BUDDE_SANDBOX_ORIGIN=http://127.0.0.1:8082`）在工作区同时打开两份多文件 HTML 产物，前端按 `DESIGN-06 §4.1` 校验 `isolation_track`。
- **证伪结果（已核实）**：
  - **路径 1 必然失效**：`DESIGN-05` §4.4（L1455-1461）规定沙箱源 `/a/{render_token}/{subpath}` 每次请求无条件回查 `share_links.status == 'active'` 与 `spaces.egress_policy->>'allow_public_share' == 'true'`，任一不满足即返 `HTTP 410 Gone`。私有空间 HTML 产物既无活跃分享，空间又关闭公开分享，导致工作区内部预览 100% 返回 `410 Gone`；且文档全程未定义前端所需的 `POST /api/v1/nodes/{id}/artifact-session` 端点与响应契约。
  - **路径 2 契约冲突与安全隐患**：`DESIGN-05` §4.4 允许在单一共享无 Cookie 沙箱源下为多文件包开放 `allow-scripts allow-same-origin`，这将令同浏览器打开的恶意产物 A 与私密产物 B 共享同一浏览器 Origin（可通过 `localStorage` / `IndexedDB` / `BroadcastChannel` 跨产物读取运行时状态）；与此同时，`DESIGN-06` §4.1（L680-683）客户端安全守卫强制规定 `isolation_track !== 'ephemeral_subdomain'` 时剥离 `allow-same-origin`，导致后端单沙箱域签发的多文件包在前端被强剥权限后 ES Modules 与 `./data.json` 全部加载失败。

### 场景 5：标准 IPv4 容器环境下的公网 Webhook/S3 调用与反向代理下公网分享密码限流 → 双栈域名必败、慢响应拖垮 Worker、代理场景引发全局 DoS 或限流绕过

- **攻击/触发路径**：
  1. 在常见仅具 IPv4 出口的 Docker 容器内，配置合法公网双栈（AAAA + A）Webhook 或 S3 端点；或攻击者配置慢速滴流响应头（Slowloris）的目标，或在 NAT64 网络中传入 `64:ff9b::169.254.169.254`；
  2. 按 `Profile B/C` 在 Nginx/Caddy 反向代理后部署公开分享网关，匿名攻击者从任意单机对公开分享链接提交 10 次错误密码。
- **证伪结果（已核实）**：
  - **双栈断联与 Slowloris**：§5.1（L1501）`NewSSRFSafeTransport` 硬编码仅拨号 `validated[0]`，若 DNS 返回首条为 IPv6 地址，IPv4 容器直接失败而不回退 `validated[1..n]`；`&http.Transport{}` 未设 `ResponseHeaderTimeout`、`TLSHandshakeTimeout` 与 `IdleConnTimeout`，慢速目标可挂死 `PublishWorker` 直至租约超期；`isBlockedIP` 未屏蔽 NAT64 前缀（`64:ff9b::/96`、`64:ff9b:1::/48`）及 `fec0::/10`、`100::/64`。
  - **反向代理限流失效/自锁**：文档全文与 §6.2 配置完全缺失 `DESIGN-01 §3.4` 定义的 `BUDDE_TRUSTED_PROXY_CIDRS` 可信代理白名单机制。若限流直接取 `RemoteAddr`（即反向代理内网 IP），1 个攻击者输错 10 次密码即令全网合法访客全部被 `HTTP 429` 封锁；若盲信 `X-Forwarded-For`，攻击者伪造请求头即可无限绕过单 IP 10 次防爆破锁定。

---

## 3. 分级问题清单

### 3.1 高严重级别（High — 6 项，均阻塞合入）

| 编号 | 章节与行号定位 | 触发条件与后果 | 最小根因修复方案 |
| :--- | :--- | :--- | :--- |
| **H-01** | §2.2（L300, L321-322, L346, L403-404, L415, L489-490, L816, L834, L851, L868, L896）<br>§3.1（L1084-1114） | **跨空间移动必触发 `23503` 外键崩溃 + 遗漏 7 张关联表导致越权检索与级联删库 + 锁外预拷贝 TOCTOU**：① `html_artifact_bundles`/`asset_refs`/`node_lifecycles` 引用 `nodes(space_id, id)` 未设 `DEFERRABLE INITIALLY DEFERRED`，更新 `nodes.space_id` 即刻崩溃；② 遗漏更新 `node_revisions`/`node_search_index`/`node_links`/`activities`/`inline_comments`/`node_period_bindings` 的 `space_id` 及未作废 `pending` 提案/审批单，导致源空间 MCP 令牌越权搜出迁走文档，且源空间物理清除时 `ON DELETE CASCADE` 误删已迁出节点的全部修订与评论；③ 锁外预扫描资产在并发上传新图时造成目标空间缺失物理对象。 | 1. 将 `fk_bundle_same_space_node`、`fk_asset_refs_same_space_node`、`fk_lc_same_space_node` 全部改为 `DEFERRABLE INITIALLY DEFERRED`；<br>2. 在 §3.1 事务内补齐上述全部关联表 `space_id` 同步更新，并将待迁移子树的在途 `pending` `agent_proposals` 与 `egress_approval_requests` 原子置为 `invalidated`；移除 `node_revisions` 等子节点附属表冗余的 `space_id ON DELETE CASCADE`；<br>3. 锁内复核实时 `assets` 与预拷贝差集，若发现新增 `sha256` 则回滚后在锁外补拷贝再重试（上限 3 次）。 |
| **H-02** | §2.2（L216, L244, L309-322, L329-338, L343-352, L395-406, L428-496）<br>§3.2 | **永久清除 `html_artifact` 节点与清除非空空间必然报错 `23503`**：`html_artifact_bundles` 早于 `node_revisions` 创建，`assets`/`lifecycle_types` 早于引用子表创建，触发 `DELETE FROM nodes` / `DELETE FROM spaces` 时 PostgreSQL 先级联删除被引用表，立即触发不可延迟的 `ON DELETE RESTRICT`，永久清除全部失败。 | 1. 将跨表级联冲突点（如 `node_revisions.artifact_bundle_id`）调整为 `ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED` 或由应用层显式有序删除承载；<br>2. 在 §3.2 显式定义 `PurgeNode` 与 `PurgeSpace` 的自底向上单事务删除顺序（`node_lifecycles` → 置空 `nodes.active_artifact_bundle_id` → `node_revisions` → `artifact_file_entries` / `asset_refs` → `html_artifact_bundles` → `nodes` → `assets` → `spaces`），并在集成测试 matrix 补齐 `PurgeHtmlArtifact` 与 `PurgeNonEmptySpace` 用例。 |
| **H-03** | §2.2（L456-457）<br>§3.4（L1289-1291） | **删除 `is_initial = TRUE` 阶段必触发 `23505` 唯一索引冲突**：§3.4 先升格目标阶段 `is_initial = TRUE`（步骤 5）再删除旧阶段（步骤 6），违反不可延迟的部分唯一索引 `uq_lifecycle_stages_initial_per_type`。 | 调换步骤 5 与步骤 6 顺序：先 `DELETE FROM lifecycle_stages WHERE id = $old_stage_id AND space_id = $space_id`（或先将旧阶段 `is_initial = FALSE`），再将目标/最小 `sort_order` 剩余阶段置为 `is_initial = TRUE`。 |
| **H-04** | §4.4（L1419-1461）<br>§6.2（L1697） | **沙箱源 `/a/{render_token}` 阻断私有工作区 HTML 产物预览，且与 `DESIGN-06 §4.1` 隔离轨道契约矛盾**：① 沙箱源无条件检查 `share_links.status = 'active'` 与 `allow_public_share = true`，导致私有空间 HTML 产物工作区预览恒返 `410`；② 未定义 `POST /api/v1/nodes/{id}/artifact-session` 契约；③ 单共享沙箱域下开放 `allow-same-origin` 既导致跨产物共享 Origin 存储，又被前端 `sandboxOriginGuard`（仅 `ephemeral_subdomain` 放行 `allow-same-origin`）强制剥离导致多文件包加载失败。 | 1. 将 `render_token` 明确拆分为双受众签发与核验路径：`workspace_preview`（校验 `session_id` 未吊销 + 节点未删 + 空间未删，不受 `allow_public_share` 限制）与 `public_share`（校验分享活跃 + `password_version` + `allow_public_share = true`）；<br>2. 补齐 `POST /api/v1/nodes/{id}/artifact-session` 完整请求/响应契约；<br>3. 与 `DESIGN-01` / `DESIGN-06` 统一多文件沙箱隔离轨道：生产多文件包强制泛域名 `ephemeral_subdomain`（或明确无泛域名时的降级拒收/限制策略，严禁多产物共享 Origin 读写存储）。 |
| **H-05** | §1.1（L19-78）<br>§2.1-2.2（L116-945）<br>§4.1, §4.3-4.4, §6.2 | **与 `PRD-00`、`DESIGN-01`、`DESIGN-06` 存在系统性模型、安全基础设施与命名契约分裂**：① 缺失 `nodes.presentation_mode`（`PRD-00` 与 `DESIGN-06` 必填）；② `node_lifecycles` 引入了 `PRD-00 §2.2/3.2` 明确禁止的 `priority`/`due_date`；③ 缺失 `owner_mfa_totp`/`owner_recovery_codes`/`security_audit_logs`、`X-Budde-CSRF`、`BUDDE_TRUSTED_PROXY_CIDRS`（无此项将导致反代下限流失效或全局 DoS）、`BUDDE_OPS_LISTEN`（`:9090` `/readyz` `/metrics`）；④ 9 张表名、`nodes.sort_key` vs `sort_order`、目录包名（`internal/service`/`db` vs `internal/app`/`infra`）与环境变量名与 `DESIGN-01` 全面漂移；⑤ `share_links` 范围（`subtree`/`pinned_revision`）与 `PRD-00` v1 单节点实时基线冲突，`mcp_tokens` 缺失 `rate_limit_tier`。 | 1. 补齐 `BUDDE_TRUSTED_PROXY_CIDRS`、`X-Budde-CSRF`、MFA 与 `security_audit_logs` 表、`:9090` 内部运维监听器（`/readyz`、`/metrics`）以及 `nodes.presentation_mode`；<br>2. 统一 `DESIGN-01` 与 `DESIGN-05` 的唯一物理表名、列名、Go 包分层与环境变量字典（消除双套命名）；<br>3. 显式对齐并收口 `PRD-00` 与子 PRD 历史分歧项（`priority`/`due_date`、`subtree`/`pinned_revision`、`rate_limit_tier`），形成全局唯一权威基线。 |
| **H-06** | §5.1（L1474-1515） | **SSRF 拨号器存在双栈断联、Slowloris 耗尽协程与 IPv6 保留网段漏网**：① 硬编码 `validated[0]` 导致 IPv4 容器无法回退连接双栈域名；② `&http.Transport{}` 缺少 `ResponseHeaderTimeout`、`TLSHandshakeTimeout`、`IdleConnTimeout` 与连接池上限；③ 未阻断 NAT64 嵌入 IPv4 网段（`64:ff9b::/96`、`64:ff9b:1::/48`）、`fec0::/10`、`100::/64` 及 IPv6 Zone 字面量；④ 共享拨号器硬编码返回 `ErrSyncEndpointForbidden`，在发布与媒体拉取路径返回错误语义码。 | 1. 解析前先校验 IP 字面量（拒绝含 Zone 的 IPv6），解析后按顺序遍历全部已校验 IP 尝试拨号；<br>2. `isBlockedIP` 补全 `64:ff9b::/96`、`64:ff9b:1::/48`、`fec0::/10`、`100::/64`；<br>3. 显式设置 `Proxy: nil`、`TLSHandshakeTimeout`、`ResponseHeaderTimeout`、`IdleConnTimeout`、`MaxIdleConnsPerHost`，并支持注入调用方专属错误码。 |

### 3.2 中严重级别（Medium — 5 项，阻塞合入）

| 编号 | 章节与行号定位 | 触发条件与后果 | 最小根因修复方案 |
| :--- | :--- | :--- | :--- |
| **M-01** | §2.2（L257, L290-291, L294-307） | **`nodes` 与 `node_search_index` 重复维护两套 `TSVECTOR` + `pg_trgm` GIN 索引**：直接抵消「分离大体积预分词向量与正文写放大」的设计目标，破坏 `nodes` 表 HOT 更新并令 50k–100k 文档 GIN 内存与磁盘占用翻倍，且制造检索双真相源。 | 删除 `nodes.search_tsv`、`idx_nodes_search_tsv_gin` 与 `idx_nodes_title_trgm_gin`，全文与标题模糊检索统一消费 `node_search_index` 单一投影表（同步增加 `deleted_at` 或在软删/恢复/迁空间时同步维护该投影表）。 |
| **M-02** | §2.2（L371-386） | **只追加修订触发器漏锁关键审计列**：`fn_guard_node_revisions_immutable` 未校验 `previous_revision`、`frontmatter_snapshot`、`is_checkpoint`、`change_source`、`author_id` 与 `summary`，允许原地篡改历史快照元数据与检查点标记。 | 将 `node_revisions` 中冗余的 `space_id` 移除（通过 `node_id` 关联）并将 `BEFORE UPDATE` 设为无条件 `RAISE EXCEPTION`；若保留 `space_id`，则改用白名单校验（除 `space_id` 外任一字段 `IS DISTINCT FROM` 即抛出异常）。 |
| **M-03** | §2.2（L515-522）<br>§3.3.1（L1255） | **静默复盘联动更新未守卫 `review_mode = 'disabled'` 及可空 `default_review_days`**：当 `review_mode = 'disabled'` 的活跃节点在 5 分钟后再次保存正文时，命中更新条件若写入非空 `next_review_due_at`，会违背 `chk_lc_review_consistency` 导致**正文保存事务整体失败**。 | 在静默复盘 SQL 中显式关联 `lifecycle_types`，按 `review_mode`（`disabled` → `NULL`、`custom` → `review_days_override`、`inherit` → 仅当 `default_review_days IS NOT NULL` 时计算）精确写入 `next_review_due_at`。 |
| **M-04** | §5.2.3（L1609-1612） | **全量快照违背收敛基线重新引入服务端持密钥的 `aes256_gcm` 模式**：`PRD-06 §3.3.3` 与 `DESIGN-01 §4.6` 已明确因“服务端失陷即全盘泄密”否决对称加密模式、收敛为 `none` + 标准 `age` 公钥模式；`DESIGN-05` 重引 `aes256_gcm` 制造跨文档冲突与冗余自研流式解密维护成本。 | 移除 `Full Snapshot` 的 `aes256_gcm` 分支，严格与 `PRD-06 §3.3.3` 及 `DESIGN-01 §4.6` 收敛为 `none` 与 `age` 公钥模式（完全覆盖 `PRD-00 AC-M4-02` 的「`AES-256-GCM` 或 `age`」验收标准）。 |
| **M-05** | §1.1, §3.1（L1097）, §4.1（L1372） | **错误码 HTTP 状态码摇摆 + 缺失信封加密 AAD 与在线/后台双连接池隔离**：① `ERR_NODE_CYCLE_DETECTED` 摇摆于 `409 / 422`，违背 `PRD-00 §4.6` 固定 `409`；② 未定义信封加密二进制格式、防跨行替换的 `AAD` 绑定与 `budde keys rotate`；③ 未落实 `DESIGN-01 §6.2` 要求的 `pgxpool` 在线池（70%，`statement_timeout=15s`）与后台池（30%）物理隔离，批量导入/对账可能挤占在线编辑连接。 | 1. 全局唯一锁定 `ERR_NODE_CYCLE_DETECTED` → `HTTP 409`；<br>2. 补齐与 `DESIGN-01 §4.6` 一致的信封加密 `AAD` 绑定规范及 `budde keys rotate` 子命令；<br>3. 在 `internal/db/pool.go` 明确在线/后台双连接池配额与超时参数。 |

### 3.3 低严重级别（Low — 3 项，建议修复）

| 编号 | 章节与行号定位 | 触发条件与后果 | 最小根因修复方案 |
| :--- | :--- | :--- | :--- |
| **L-01** | §2.2（L276-279, L343-364） | **`html_artifact` 与修订表载荷互斥约束偏松**：`chk_nodes_kind_payload` 允许 `html_artifact` 写入非空 `content_md`；`node_revisions` 缺少 `content_md_snapshot` 与 `artifact_bundle_id` 互斥约束。 | 将 `nodes` 约束收紧为 `node_kind = 'html_artifact' AND content_md IS NULL`；在 `node_revisions` 增加 `CHECK ((content_md_snapshot IS NOT NULL AND artifact_bundle_id IS NULL) OR (content_md_snapshot IS NULL AND artifact_bundle_id IS NOT NULL))`。 |
| **L-02** | §2.2（L413-424）<br>§3.2（L1163-1197） | **`node_links` 缺少唯一约束及软删/恢复/清除状态联动**：软删除事务 SQL 未同步更新指向被删节点的 `node_links.target_state = 'trashed'`（恢复置回 `'active'`、清除置为 `'purged'`），导致反链四态展示漂移。 | 为 `node_links` 补充 `UNIQUE (source_node_id, target_node_id, occurrence_index)`，并在 §3.2 软删/恢复/清除事务中补齐 `target_state` 集合更新。 |
| **L-03** | §6.1（L1653）, §6.2（L1699, L1706-1709） | **`docker-compose.yml` 声明了本地导入路径但未建目录或挂载卷**：`BUDDE_ALLOWED_LOCAL_IMPORT_ROOTS=/var/lib/budde/imports` 在 `Dockerfile` 与 `volumes` 中均未创建/挂载，开箱执行本地目录导入直接报错；且缺 `BUDDE_OPS_LISTEN` 与 `BUDDE_TRUSTED_PROXY_CIDRS` 配置项。 | 在 `Dockerfile` 与 `docker-compose.yml` 补充 `/var/lib/budde/imports` 目录与卷映射，以及 `BUDDE_OPS_LISTEN=127.0.0.1:9090`、`BUDDE_TRUSTED_PROXY_CIDRS=` 配置占位。 |

---

## 4. 跨文档契约对齐核查表

| 核查维度 | `PRD-00`–`06` 权威要求 | `DESIGN-01`（架构） / `DESIGN-06`（前端） | `DESIGN-05`（后端，本文档） | 对齐结论 |
| :--- | :--- | :--- | :--- | :---: |
| **开源纯净度（Shift Left `L0–L2`）** | 零私有宿主、个人域名、专有外部平台泄露 | 零泄露 | 零泄露（已全量扫描核实） | **通过** |
| **递归文档树与防环顾问锁** | `parent_id` 递归、`MAX_TREE_DEPTH = 32`、Base62 排序、升序双锁 | `LOCK_NS_SPACE_TREE = 0x42554401`、双锁升序 | 算法一致，但非延迟外键导致跨空间移动 `23503` 崩溃，且 `ERR_NODE_CYCLE_DETECTED` 状态码摇摆 | **不通过（H-01, M-05）** |
| **节点展示态与生命周期正交边界** | `PRD-00`: `Node.presentation_mode` (`document \| note_card`)，v1 禁 `priority`/`due_date`（`PRD-03` 历史保留该两列） | `DESIGN-06`: `TreeNodeSummary.presentation_mode` 必填；`NodeLifecycleProjection` 无 `priority`/`due_date` | 缺 `nodes.presentation_mode`；`node_lifecycles` 包含 `priority`/`due_date` | **不通过（H-05）** |
| **永久清除与阶段迁移原子性** | 节点/空间永久清除零孤儿残留；阶段删除原子迁移无孤立态 | 事务内原子迁移与清理 | `ON DELETE RESTRICT` 触发序导致删产物/删空间必败 `23503`；删初始阶段必败 `23505` | **不通过（H-02, H-03）** |
| **HTML 产物沙箱与双源隔离** | 严禁同源同开 `allow-scripts + allow-same-origin`；支持工作区内部与公开分享双场景 | `DESIGN-06`: 依赖 `POST /nodes/{id}/artifact-session` 且仅 `ephemeral_subdomain` 放行 `allow-same-origin` | `/a/{render_token}` 仅验公开分享导致私有预览 `410`；缺 session API；单沙箱域放行 `allow-same-origin` 冲突 | **不通过（H-04）** |
| **认证、MFA、CSRF 与可信代理** | 全 Profile 强制认证、防爆破、防 CSRF、防伪造 IP | `DESIGN-01`: `owner_mfa_totp`、`security_audit_logs`、`X-Budde-CSRF`、`BUDDE_TRUSTED_PROXY_CIDRS` | 全部缺失（仅保留基础密码与 `Origin` 校验） | **不通过（H-05）** |
| **物理表名、目录分层与观测端点** | 统一实体术语与可观测性契约 | `DESIGN-01`: `owner_sessions`/`media_blobs`/`public_shares`/`workspace_events`/`internal/{app,infra}`/`:9090` `/readyz` `/metrics` | `sessions`/`assets`/`share_links`/`realtime_events`/`internal/{service,db}`；缺 `:9090` `/readyz` `/metrics` | **不通过（H-05）** |
| **SSRF 防护与本地目录逃逸** | `DialContext` 防 DNS 重绑定、禁重定向、根受限 `os.Root` | `DESIGN-01`: 完整保留网段 + 拨号期防护 + `os.Root` | `os.OpenRoot` 对齐良好，但 `validated[0]` 双栈断联、缺超时与 NAT64 拦截 | **不通过（H-06）** |
| **全文检索与连接池治理** | 50k 文档 `P95 < 150ms`、主链路非阻塞 | `DESIGN-01`: `node_search_index` 独立投影 + 在线/后台双 `pgxpool` | `nodes` 与 `node_search_index` 重复建两套 GIN；缺双池隔离 | **不通过（M-01, M-05）** |
| **全量快照加密收敛** | `PRD-06 §3.3.3`: 收敛为 `none` 与 `age` 公钥模式 | `DESIGN-01 §4.6`: 仅 `none` 与 `age` | 重新引入服务端持密钥 `aes256_gcm` 模式 | **不通过（M-04）** |
| **公开分享范围与 MCP 限流字段** | `PRD-00`: v1 单节点实时分享 + `McpToken.rate_limit_tier`（`PRD-05`/`04` 存在历史分歧） | `DESIGN-01`: 兼容 `subtree` 路由 | 引入 `subtree`/`pinned_revision` 且缺 `rate_limit_tier`，未与 `PRD-00` 正式裁决收口 | **需收口（H-05）** |

---

## 5. 需要项目负责人拍板的跨文档分歧收口项

以下 3 项属于 `PRD-00` 与子模块 PRD（`PRD-03`/`04`/`05`）之间尚存的历史口径分歧，`DESIGN-05` 修订前需明确唯一裁决并同步回写相关文档：

1. **v1 `NodeLifecycle` 是否包含 `priority` / `due_date`**：`PRD-00 §2.2/3.2` 与 `DESIGN-06` 明确不含；`PRD-03` 与 `DESIGN-05` 包含。建议以 `PRD-00` 为准在 v1 移除以保持纯轻量正交定位。
2. **v1 `PublicShare` 是否支持 `subtree` 与 `pinned_revision`**：`PRD-00 §2.2/3.2` 明确收口为单节点实时只读；`PRD-05`、`DESIGN-01` 与 `DESIGN-05` 包含 `subtree` 与 `pinned_revision`。建议明确为「v1 仅开放单节点实时，DDL 仅保留演进字段但 API 写死拒收」或正式修订 `PRD-00`。
3. **物理命名与目录结构唯一口径**：以 `DESIGN-01`（`internal/{domain,app,infra,transport}` + `owner_sessions`/`media_blobs`/`public_shares`/`workspace_events`）还是 `DESIGN-05`（`internal/{domain,service,db,transport}` + `sessions`/`assets`/`share_links`/`realtime_events`）作为全仓 Go 实现唯一标准。建议以 `DESIGN-01` 为架构上位基线统一 `DESIGN-05`。

---

## 二轮独立复核与放行结论（Round 2 Re-Verification）

- **复核方式**：直接从磁盘全量重读修订后的 [`docs/design/05-backend-technical-spec.md`](../../design/05-backend-technical-spec.md)（共 2,041 行），逐条核验一轮全部 6 项高严重级别、5 项中严重级别、3 项低严重级别缺陷的落地情况，并执行残余旧标识符扫描、开源纯净度扫描与回归排查。
- **复核结论**：**`APPROVED`（放行通过；`remaining_high = 0`、`remaining_medium = 0`、`remaining_low = 0`）**

### 逐项复核处置表

| 编号 | 原级别 | 核验位置（修订版） | 复核验证结果与依据 | 处置状态 |
| :--- | :---: | :--- | :--- | :---: |
| **H-01** | 高 | §2.2（L271-273, L325-339, L387-393, L461-471）、§3.1（L1085-1155） | 参与跨空间迁移的复合外键已全部声明为 `DEFERRABLE INITIALLY DEFERRED`；`node_revisions` 已移除冗余 `space_id`，10 张节点附属子表已移除冗余 `spaces(id) ON DELETE CASCADE`；`MoveNode` 已补齐锁内 `media_blobs` 差集复核与最多 3 轮锁外补拷贝重试闭环，并在单事务内同步 `node_search_index`、`node_links`、`agent_activities`、`inline_comments`、`node_period_bindings`、`import_source_mappings`、`public_shares`、`external_publications` 及作废在途 `pending` 提案与审批单（同步清空审批密码哈希）。 | **已关闭（Closed）** |
| **H-02** | 高 | §2.2（L348, L371, L409, L474-482, L736）、§3.2（L1264-1287）、§6.4 | 跨表级联冲突外键已统一调整为 `ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED`；§3.2 已显式给出 `PurgeNode` 与 `PurgeSpace` 自底向上 8 步单事务删除序（先解循环外键与子表引用再删 `html_artifact_bundles`/`nodes`/`media_blobs`/`spaces`），§6.4 已补充 `PurgeHtmlArtifact` 与 `PurgeNonEmptySpace` 集成回归用例。 | **已关闭（Closed）** |
| **H-03** | 高 | §3.4（L1399-1413）、§6.4 | `DeleteLifecycleStage` 事务已调整为先 `DELETE FROM lifecycle_stages WHERE id = $old_stage_id`（步骤 5）释放 `uq_lifecycle_stages_initial_per_type` 槽位、再升格剩余阶段为 `is_initial = TRUE`（步骤 6），并同步覆盖 `DeleteLifecycleType` 默认类型场景及 §6.4 回归测试。 | **已关闭（Closed）** |
| **H-04** | 高 | §4.4（L1651-1748） | 已补齐 `POST /api/v1/nodes/{id}/artifact-session` 完整契约；`/a/{render_token}/{subpath}` 已拆分为 `aud = "workspace_preview"`（核验 `owner_sessions` 活跃与节点/空间存活，不受 `allow_public_share` 限制）与 `aud = "public_share"` 双受众实时核验；双轨隔离与 `DESIGN-06 §4.1` `sandboxOriginGuard` 完全一致（仅泛域名 `ephemeral_subdomain` 放行多文件 `allow-scripts allow-same-origin allow-downloads` 且禁 `allow-forms`，无泛域名轨道 B 绝不开放 `allow-same-origin` 并返回 `degraded_reason: "wildcard_sandbox_domain_required"`）。 | **已关闭（Closed）** |
| **H-05** | 高 | 文首收口声明、§1.1-1.2、§2.1-2.2、§4.1、§4.3-4.4、§6.2 | Go 分层（`internal/{config,domain,app,infra,transport}` + `httpops`）、全套物理表/列名与环境变量已与 `DESIGN-01` 统一（全文扫描零残余旧表/旧列名）；已补齐 `nodes.presentation_mode`、`mcp_tokens.rate_limit_tier`、`owner_mfa_totp`、`owner_recovery_codes`、`security_audit_logs`、双因子 CSRF（`X-Budde-CSRF`）、`TrustedProxyMiddleware`（`BUDDE_TRUSTED_PROXY_CIDRS`）与 `:9090` 内部运维监听器（`/healthz`、`/readyz`、`/metrics`）；已按 `PRD-00` 正式收口 v1 `node_lifecycles` 移除 `priority`/`due_date` 与 `public_shares` v1 单节点实时 API 门禁。 | **已关闭（Closed）** |
| **H-06** | 高 | §5.1（L1756-1840） | `NewSSRFSafeTransport` 已支持先校验 IP 字面量并拒收含 Zone 的 IPv6、全集校验全部解析结果后顺序遍历 `validated` 实现双栈回退；补全 NAT64（`64:ff9b::/96`、`64:ff9b:1::/48`）、`100::/64`、`2001:db8::/32`、`2002::/16`、`fec0::/10` 拦截；显式设置 `Proxy: nil`、`TLSHandshakeTimeout`、`ResponseHeaderTimeout`、`IdleConnTimeout` 与连接数上限，并支持调用方注入专属 `BlockedErr`。 | **已关闭（Closed）** |
| **M-01** | 中 | §2.2（L245-315） | 已移除 `nodes.search_tsv` 及冗余 GIN 索引，`node_search_index` 作为唯一检索投影表并增补 `deleted_at` 局部索引与全生命周期同步。 | **已关闭（Closed）** |
| **M-02** | 中 | §2.2（L360-396） | 已移除 `node_revisions.space_id` 并将 `fn_guard_node_revisions_immutable` 收紧为无条件拒绝任意 `UPDATE`。 | **已关闭（Closed）** |
| **M-03** | 中 | §3.3.1（L1324-1343） | 静默复盘 SQL 已显式关联 `item_types` 并以 `CASE` 精确处理 `disabled` / `custom` / `inherit`（含可空 `default_review_days`），100% 满足 `chk_lc_review_consistency` 且不递增 `lifecycle_version`。 | **已关闭（Closed）** |
| **M-04** | 中 | §2.2（L860-862）、§5.2.3（L1875-1886） | 已彻底移除 `aes256_gcm` 模式，DDL `chk_sync_encryption_mode` 与 §5.2.3 严格收敛为 `none` 与 `age` 公钥模式，与 `PRD-06 §3.3.3` 及 `DESIGN-01 §4.6` 一致。 | **已关闭（Closed）** |
| **M-05** | 中 | §1.3、§3.1、§4.1、§5.4 | `ERR_NODE_CYCLE_DETECTED` 已唯一锁定为 `HTTP 409`；§1.3 已落地 `OnlinePool`（70%，`statement_timeout=15s`）与 `WorkerPool`（30%）双连接池隔离；§5.4 已补全信封加密二进制格式、强制 `AAD` 绑定与 `budde keys rotate` CLI。 | **已关闭（Closed）** |
| **L-01–L-03** | 低 | §2.2、§3.2、§6.1-6.2 | `chk_nodes_kind_payload` 与 `chk_rev_payload_mutex` 已收紧；`node_links` 已增唯一约束与全流程 `target_state` 联动；`Dockerfile` 与 `docker-compose.yml` 已补齐 `/var/lib/budde/imports`、`EXPOSE 9090`、`BUDDE_OPS_LISTEN` 与 `BUDDE_TRUSTED_PROXY_CIDRS`。 | **已关闭（Closed）** |

### 回归与纯净度复核确认

- **开源纯净度（Shift Left `L0–L2`）**：对修订后全文再次执行全量扫描，零私有环境、零个人域名、零专有外部工具标识泄露。
- **跨文档一致性与无回归确认**：修订后全文无任何残余旧物理表名、旧列名或旧包路径，无新增 SQL 约束冲突或状态机缺口。当前设计基线满足进入后续工程实现阶段的质量门禁，正式**放行（`APPROVED`）**。
