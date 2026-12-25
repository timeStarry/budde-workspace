# 板块一独立对抗评审报告：`01-workspace-and-node-core.md`

| 评审属性 | 内容 |
| :--- | :--- |
| **被评审文档** | `docs/prd/01-workspace-and-node-core.md`（`PRD-01`：空间隔离、递归文档树与版本内核） |
| **交叉核查基线** | `00-master-prd.md`、`02-dual-mode-editor-and-artifacts.md`、`03-lifecycle-management.md`、`04-ai-native-and-mcp.md`、`05-sharing-and-external-publishing.md`、`06-storage-sync-and-portability.md` |
| **评审方法** | 蓝方证伪（Red/Blue Adversarial Critique）+ 六维架构与契约审计 |
| **评审结论** | **`CHANGES_REQUESTED`（不通过，存在阻塞级缺陷，须先收敛修复）** |

---

## 一、评审结论与严重级别统计

### 1.1 严重级别统计

| 严重级别 | 数量 | 判定说明 |
| :--- | :---: | :--- |
| **高（High / 阻塞定稿）** | **6** | 跨空间移动击穿生命周期与媒体隔离不变量、伪等价策略绕过分享安全基线、回收站后代跨空间父子边自相矛盾、跨模块核心实体与错误码分裂、修订压缩破坏不可变与深链接、SSE 事件流与检索缺少认证及空间作用域隔离 |
| **中（Medium / 须修复）** | **6** | 空间/节点恢复及子节点提升缺 `slug` 消重与并发锁契约、PostgreSQL 事务顾问锁键空间未定义、单用户工作区并行维护 SSE + WebSocket 过度设计、缺少节点正文上限与 `Node.slug` 安全白名单、左侧 `42px` 停靠栏职责漂移、归档空间未豁免安全止损操作且验收标准覆盖不全 |
| **低（Low / 建议优化）** | **3** | 术语首现格式与实现语言解耦、模块开关命名及 `has_children` 缓存一致性说明、`Node.icon` 与子文档指令块渲染上限约束 |

### 1.2 六维审计总览与核验分层

- **已核实事实（基于 `PRD-00` 至 `PRD-06` 原文逐项比对）**：
  1. **状态机与边界闭合**：**未通过**。跨空间子树移动、回收站软删除与恢复、后台修订压缩三条主路径均存在可构造反例击穿数据完整性。
  2. **过度设计与关键缺失**：**部分通过**。双协议实时推送（SSE + WebSocket）与后台物理删除修订压缩属于过度设计；`Node.slug` 校验、单文档体积硬上限、元数据局部重命名契约与顾问锁整型映射属于关键缺失。
  3. **开源核心边界纯净度（Shift Left `L0`–`L2`）**：**已核实通过**。经对 `PRD-01` 全文核查，未发现任何私有宿主环境、个人域名、专有外部笔记格式或特定托管基础设施泄露，`Node` 表本身保持了纯文档零流程字段污染。
  4. **跨模块契约一致性**：**未通过**。`PRD-01` 与 `PRD-00`/`02`/`03`/`04`/`05`/`06` 在错误码命名与 HTTP 状态码、`Node.kind` 枚举与可变性、`sort_order` 类型、`egress_policy` 字段与收紧语义、公开分享子文档渲染边界及 `42px` 左侧停靠栏职责上存在多处正面冲突。
  5. **安全与威胁模型**：**未通过**。SSE 事件流认证与按空间作用域过滤缺失、跨空间“伪等价策略”绕过密码/有效期约束、`Node.slug` 缺失防路径穿越字符白名单、大文档同步解析存在拒绝服务风险。
  6. **可验证验收标准**：**未通过**。部分验收条目直接断言与 `PRD-00`/`03`/`05` 冲突的错误码/状态码，缺少高危迁移与安全隔离用例，且全文检索压测标准未固定硬件与并发基线。
- **待验证事项**：文中提及的 `DESIGN.md` 文件当前在工作区根目录尚未就绪，本次评审未核对 `PRD-01` 引用的语义令牌键名（如 `accent.primary`）与视觉令牌总表的一致性，须待 `DESIGN.md` 落位后补充复核。

---

## 二、蓝方证伪场景（Adversarial Counter-Examples）

以下 5 个具体反例均直接基于 `PRD-01` 当前条款推导，无需假设极端硬件故障即可在常规业务操作中击穿系统不变量。

### 证伪场景 B-1：跨空间移动含生命周期与媒体资产的子树，触发数据库外键崩溃与媒体断链

- **目标条款**：`PRD-01` §3.5.2（第 240–246 行）
- **前置条件**：
  - `Space A` 与 `Space B` 均开启生命周期模块（`lifecycle = true`），各自维护独立的推进类型（`ItemType`）与阶段（`LifecycleStage`）。
  - `Space A` 下存在文档 `D`，已挂载 `NodeLifecycle(space_id=A, item_type_id=T_A, stage_id=S_A)`，正文引用同空间去重图片 `assets/<hash>-arch.png`（对应 `MediaBlob(space_id=A, sha256=H)`），并挂载子文档 `D1`（`html_artifact`）。
- **击穿路径**：
  1. 用户将 `D` 从 `Space A` 跨空间移动至 `Space B`。
  2. 按 `PRD-01` §3.5.2 第 244 行规定：“若目标空间 `enabled_modules.lifecycle == true`，保留子树节点的 `NodeLifecycle` 记录”，同时仅批量更新 `nodes.space_id = B`。
  3. **失效结果 1（生命周期不变量崩塌）**：若 `NodeLifecycle.space_id` 未同步改为 `B`，则 `Node.space_id != NodeLifecycle.space_id`，`Space A` 的看板持续展示已迁走的跨空间幽灵条目；若同步改为 `B`，其 `item_type_id = T_A`、`stage_id = S_A` 仍归属 `Space A`，立即击穿 `PRD-03` §2.3 `INV-LC-01` 的 PostgreSQL 复合外键约束导致事务崩溃。
  4. **失效结果 2（媒体与产物包断链及误回收）**：`PRD-02` §2.1 与 §5.2 规定 `MediaBlob` 按 `(space_id, sha256)` 严格隔离去重且按空间路由鉴权。`PRD-01` §3.5.2 未迁移或克隆 `MediaBlob`、`NodeAssetRef` 与 `HtmlArtifactBundle` 至 `Space B`，导致迁移后文档 `D` 的图片与子产物 `D1` 全部返回 `404/403`，且 `Space A` 的后台垃圾回收（Garbage Collection, GC）在引用归零后会将原文件物理清除。

### 证伪场景 B-2：跨空间移动“伪等价策略”绕过强密码与有效期防线

- **目标条款**：`PRD-01` §2.2（第 90–96 行）、§3.5.2（第 233–238 行）
- **前置条件**：
  - `Space A` 出口策略：`allow_public_share = true`、`allowed_publish_targets = []`、`require_share_password = false`、`max_share_ttl_hours = null`。其下文档 `N` 存在一条**无密码、永不过期**的活跃公开分享链接。
  - `Space B` 出口策略：`allow_public_share = true`、`allowed_publish_targets = []`、`require_share_password = true`、`max_share_ttl_hours = 24`。
- **击穿路径**：
  1. 用户将文档 `N` 从 `Space A` 移动至 `Space B`。
  2. 按 `PRD-01` §3.5.2 表格判定规则：“两空间 `allow_public_share` 相同且 `allowed_publish_targets` 集合相等 → 策略等价（Equivalent Policy）→ 直接执行原子迁移，无需额外安全弹窗”，且未吊销存量分享。
  3. **失效结果**：迁移静默成功，而 `Space B` 中现存一条违反该空间强密码基线与 24 小时有效期上限的永久免密公开链接；同时该行为与 `PRD-05` §3.3.3“跨空间移动必须强制原子吊销全部活跃 `PublicShare`”正面矛盾。

### 证伪场景 B-3：回收站残留子节点的跨空间父子边泄漏与“跨空间复活”

- **目标条款**：`PRD-01` §3.5.2（第 242 行）、§3.6.1（第 266 行）、§3.6.2（第 273 行）、§8 EC-04（第 674 行）
- **前置条件**：
  - `Space A` 中父文档 `P` 有活跃子文档 `C1` 与先前被单独软删除的子文档 `C2`。按 §3.6.1 软删除规则，`C2` 保留 `space_id = A`、`parent_id = P`、`original_parent_id = P`、`deleted_at != NULL`（并未清空 `parent_id`）。
- **击穿路径**：
  1. 首先，文档自身出现逻辑悖论：§3.5.2 第 242 行要求批量更新含回收站归属记录的全部后代 `space_id`，而 §8 EC-04 第 674 行要求让 `C2` 留在 `Space A` 回收站以免夹带私密回收站内容进入公开空间。
  2. 若遵循更安全的 EC-04 将 `P` 与 `C1` 移至 `Space B`、留 `C2` 在 `Space A` 回收站：因 `C2.parent_id` 仍指向 `P`，数据库瞬间产生跨空间父子边（`C2.space_id = A`，`P.space_id = B`），违反 `PRD-00` §3.2 同空间父子不变量。
  3. 随后用户在 `Space A` 回收站点击恢复 `C2`：按 §3.6.2 第 273 行，孤儿回退仅检查 `original_parent_id` 是否“已被软删除或永久物理清除”，而 `P` 在 `Space B` 处于活跃状态（`deleted_at IS NULL`）！结果 `C2` 要么因数据库约束恢复失败，要么直接重新挂载到 `Space B` 的 `P` 下，发生非预期的跨空间数据外流。

### 证伪场景 B-4：后台修订压缩误删检查点前驱版本，击穿不可变修订与永久深链接 `?diff={rev}`

- **目标条款**：`PRD-01` §6.3.1（第 490 行）、§6.3.2（第 504–509 行）对照 `PRD-04` §3.1
- **前置条件**：
  - 人类用户在 10 天前连续编辑文档，自动保存生成 `Rev #11`、`#12`、`#13`（均为 `is_checkpoint = false`）。
  - 紧接着外部智能体经模型上下文协议（Model Context Protocol, MCP）基于 `Rev #13` 提交局部补丁，生成 `Rev #14`（`is_checkpoint = true`），并向用户返回稳定深链接 `/s/eng/n/{ulid}?diff=14`。
- **击穿路径**：
  1. 第 8 天，按 `PRD-01` §6.3.2 第 509 行执行后台分层压缩：对超过 7 天且 `is_checkpoint == false` 的连续人类草稿按 30 分钟窗口压缩删除，导致 `Rev #13`（或 `#12`）被物理清除。
  2. **失效结果 1**：直接违背 §6.3.1 第 490 行“节点内严格连续单调递增版本号（`1, 2, 3...`）”及 `PRD-00` §3.2“只追加不可变（Append-Only Immutable）”核心不变量。
  3. **失效结果 2**：用户点击历史深链接 `?diff=14` 复核智能体变更时，`PRD-04` §3.1 默认计算 `v(rev - 1) → v(rev)`（即 `v13 → v14`），因 `v13` 已被删除而直接报错或被迫回退对比 `v11 → v14`（将人类编辑混入智能体差异视图），破坏审计真实性。若某条 `ExternalPublication.published_revision` 指向非检查点版本，回溯同样断裂。

### 证伪场景 B-5：SSE 实时事件流无认证/无空间作用域过滤，导致跨空间私密标题嗅探与凭据泄露

- **目标条款**：`PRD-01` §6.2（第 449–481 行）、§7.1（第 581 行）
- **前置条件**：
  - 工作区存在 `strict_private` 空间（`Space Priv`）与普通空间（`Space Std`），且实例运行于公网或签发了仅限 `Space Std` 的受限 API 令牌。
- **击穿路径**：
  1. `PRD-01` §6.2 定义 `GET /api/v1/events/stream`（及并行 `GET /api/v1/events/ws`）推送包含 `space_id`、`node_id` 与明文 `title` 的事件信封，但全文未规定该端点的认证方式、跨源 `Origin` 校验与按空间作用域过滤规则。
  2. 浏览器原生 `EventSource` 无法携带自定义 `Authorization: Bearer` 请求头，工程实现极易退化为通过 URL 查询参数传令牌（导致令牌明文泄露至反向代理访问日志与浏览器历史），或仅校验登录态/令牌有效性而不按 `space_scopes` 过滤事件表。
  3. **失效结果**：受限令牌订阅事件流（或跨站页面劫持 WebSocket 连接）后，无需访问文档正文即可实时监听 `Space Priv` 中每篇私密文档的创建、重命名与修订标题，直接击穿 Space 信任域边界。

---

## 三、问题清单（按严重级别分级）

### 高严重级别（High — 阻塞定稿）

#### [H-01] 跨空间移动违背 `NodeLifecycle` 空间外键不变量且遗漏空间隔离媒体资产迁移
- **章节定位**：`PRD-01` §3.5.2（第 240–246 行）
- **触发条件与后果**：如蓝方证伪场景 B-1 所示，移动含已纳入生命周期节点或含图片/HTML 产物包的子树至另一空间时，盲目保留 `NodeLifecycle` 会触发 `PRD-03` `INV-LC-01` 复合外键冲突或产生跨空间幽灵条目；同时遗漏复制/重建 `PRD-02` 按 `(space_id, sha256)` 隔离的 `MediaBlob`、`NodeAssetRef` 与 `HtmlArtifactBundle`，导致迁移后媒体资源与 HTML 产物立即可见性断裂并面临原空间 GC 清除。
- **最小修复方案**：
  1. 跨空间移动预检接口必须返回子树中已纳入生命周期节点计数、媒体引用数与产物包数；
  2. 生命周期联动严格对齐 `PRD-03` §4.3.5：目标空间关闭生命周期时仅允许“移除推进属性并移动”或取消；目标空间开启生命周期时要求调用方显式指定迁移策略（`detach` / `demote_to_pool` / `map_to_target_type_stage`），在单事务内原子更新 `NodeLifecycle.space_id`、`item_type_id`、`stage_id` 与 `previous_stage_id`；
  3. 在同一迁移事务（及资产索引更新）中，按 `(target_space_id, sha256)` 幂等复用或克隆子树当前版本与受保护修订引用的 `MediaBlob`、`NodeAssetRef` 及 `HtmlArtifactBundle`，保证迁移后媒体零断链且原空间 GC 安全。

#### [H-02] 跨空间移动“策略等价”漏检分享基线字段，且与 `PRD-05` 强制吊销契约冲突
- **章节定位**：`PRD-01` §2.2（第 90–96 行）、§3.5.2（第 233–238 行）
- **触发条件与后果**：如蓝方证伪场景 B-2 所示，仅比对 `allow_public_share` 与 `allowed_publish_targets` 会漏判 `require_share_password`、`max_share_ttl_hours`、`allow_raw_markdown_download` 等安全收紧维度；且允许存量 `PublicShare` 随节点跨空间继续生效，既遗漏了 `PublicShare.space_id` 同步，也与 `PRD-05` §3.3.3“跨空间移动强制原子吊销全部活跃公开分享”正面冲突。
- **最小修复方案**：
  1. 将 §3.5.2 的出口策略差异计算扩展至完整 `egress_policy` 字段集合；
  2. 与 `PRD-05` §3.3.3 统一语义：只要发生跨空间移动，预检即列出待迁移子树内全部活跃/暂停公开分享清单，经显式确认后在单事务内统一原子吊销（`revoke_reason = node_moved_space`）并更新其归属 `space_id`，分享网关即刻返回 `HTTP 410 Gone`，彻底消除跨空间分享策略漂移。

#### [H-03] 回收站后代跨空间迁移规则自相矛盾，且恢复孤儿判定存在跨空间挂载漏洞
- **章节定位**：`PRD-01` §3.5.2（第 242 行）、§3.6.1（第 266 行）、§3.6.2（第 273 行）、§8 EC-04（第 674 行）
- **触发条件与后果**：如蓝方证伪场景 B-3 所示，§3.5.2 与 EC-04 规则冲突；若保留回收站后代在原空间却未断开其 `parent_id`，会制造跨空间父子边；且 §3.6.2 恢复时未校验 `original_parent.space_id == node.space_id`，可能把原空间回收站节点恢复挂载至另一空间的活跃父节点下。
- **最小修复方案**：
  1. 删除 §3.5.2 第 242 行中“含其下处于回收站的归属记录”的矛盾表述，统一以 EC-04 为准：跨空间移动仅迁移活跃子树，不夹带原空间回收站条目；
  2. 明确软删除语义：当节点作为软删除批次根（`deleted_root_id == id`）进入回收站时，将 `original_parent_id = parent_id` 后把该批次根的 `parent_id` 置为 `NULL`（批次内部后代保持彼此相对 `parent_id` 边），从数据库结构上杜绝跨空间 `parent_id` 边；
  3. 补全 §3.6.2 孤儿回退条件：若 `original_parent_id` 对应节点不存在、处于回收站、所属空间已归档，或 `original_parent.space_id != restoring_node.space_id`，一律回退挂载至当前所属空间根层级并返回 `restored_to_root_fallback: true`。

#### [H-04] 跨模块领域模型、状态枚举与错误码体系多处正面冲突
- **章节定位**：`PRD-01` §2.1–§2.4、§3.1、§3.4、§4.5、§6.3.1、§7.3（详见第四节跨模块一致性核查表）
- **触发条件与后果**：
  1. **错误码与 HTTP 状态分裂**：成环检测（`PRD-01` 为 `409 ERR_NODE_CYCLE_DETECTED`，`PRD-00` 为 `422 TREE_CYCLE_DETECTED`）、生命周期关闭（`PRD-01` 为 `409 ERR_SPACE_MODULE_DISABLED`，`PRD-03` 为 `403 LIFECYCLE_DISABLED_IN_SPACE`）、出口拒绝（四份 PRD 存在四套命名）。
  2. **`Node.kind` 与原地生长冲突**：`PRD-01` 规定 `kind` 仅 `markdown | html_artifact` 且“创建后不可变”，直接阻塞 `PRD-03` 的 `note_card -> markdown` 原地升格；且字段名在 `kind` / `node_kind` / `node_type` 间漂移。
  3. **`sort_order` 类型分裂**：`PRD-01` 采用 `VARCHAR(64)` 分数索引字符串，而 `PRD-00` 与 `PRD-06` 便携包清单声明为 `integer`，导致导出/回导无法直接往返。
  4. **策略收紧语义冲突**：`PRD-01` §2.3 将关闭公开分享定义为永久 `revoked_by_space_policy`、移除发布目标定义为 `ExternalPublication.policy_detached`，与 `PRD-05` §3.3.1–§3.3.2（默认可人工恢复的 `suspended_by_policy`、支持 `revoke_all` 选项、无 `policy_detached` 枚举）冲突。
  5. **公开分享子文档渲染冲突**：`PRD-01` §4.5 声称 `<!-- budde:children -->` 在公开分享视图中渲染子文档目录，与 `PRD-05` §1.2.1 严格的 Single-Node Scope（禁止泄露父/兄弟/子文档元数据）冲突。
- **最小修复方案**：
  1. 以 `PRD-00` §4.5 为唯一错误码注册表收敛规范，统一去掉或统一保留 `ERR_` 前缀并固定成环（`422`）、模块关闭（`403`）、出口禁止（`403`）状态码；
  2. 明确 `Node` 类型字段统一命名（建议 `node_kind`），并与 `PRD-03` 协同裁决 `note_card` 建模方式（推荐：`L0` 仅存 `markdown | html_artifact` 且不可变，将 `note_card` 收敛为 `markdown` 节点的轻量捕获展示标记或 `NodeLifecycle` 捕获态属性，避免污染 `L0` 节点枚举）；
  3. 将 `sort_order` 跨模块统一为 `VARCHAR(64)` 分数索引字符串（或明确 `PRD-06` 便携包清单序列化为同级整数序号并在导入时重生成分数索引）；
  4. 将 `egress_policy` 完整字段及关闭级联策略（`suspend` / `revoke_all`）、`ExternalPublication` 状态枚举与 `PRD-05` 双向对齐；明确在 Single-Node 公开分享模式下静默移除/忽略 `budde:children` 指令块，严禁泄露子文档列表。

#### [H-05] 后台修订压缩破坏不可变快照不变量与深链接 `?diff={rev}` 完整性
- **章节定位**：`PRD-01` §6.3.1（第 490 行）、§6.3.2（第 504–509 行）
- **触发条件与后果**：如蓝方证伪场景 B-4 所示，后台物理删除 7 天前非检查点修订会制造版本号空洞，破坏 `PRD-00` §3.2“只追加不可变”承诺，并导致 `PRD-04` 的 `?diff={rev}`（依赖 `v(rev-1)`）及 `ExternalPublication.published_revision` / `ShareLink.pinned_revision` 指向已删除修订而失效。
- **最小修复方案**：
  1. 取消后台物理删行压缩，与 `PRD-02` §4.4 统一为写入侧自动保存归并策略（同一人类操作者短期连续编辑在草稿缓冲区或受控时间窗内合并提交），或确保任意已分配 `revision_number` 的快照一旦落库即不可删除；
  2. 若出于容量治理确需保留远期草稿清理能力，必须在 `NodeRevision` 中增加显式 `previous_revision` 字段（消除对 `rev - 1` 连续性的隐式假设），并强制豁免所有被检查点 `base_revision`、`AgentActivity`、`InlineComment`、`ExternalPublication` 及 `ShareLink` 引用的修订版本。

#### [H-06] 实时事件流（SSE）与检索/节点读取端点缺失认证、空间作用域过滤与跨源防护契约
- **章节定位**：`PRD-01` §5.3（第 385–396 行）、§6.2（第 449–481 行）、§7.1（第 559–582 行）
- **触发条件与后果**：如蓝方证伪场景 B-5 所示，SSE 广播载荷包含明文文档标题但未定义认证机制、`Origin` 校验与按主体授权空间集合过滤事件；同时 `GET /api/v1/search` 与 `GET /api/v1/nodes/{id}` 未显式声明空间作用域交集过滤与越权 `404` 响应规范，存在私密空间元数据探测风险。
- **最小修复方案**：
  1. 在 §6.2 明确 `GET /api/v1/events/stream` 仅面向已认证的工作区所有者会话（基于 `HttpOnly`/`SameSite` 会话 Cookie + 严格 `Origin` 白名单校验，或基于 `fetch` 流式请求携带 `Authorization: Bearer` 请求头），**严禁接受 URL 查询参数传递认证令牌**；空间作用域受限的 MCP 令牌仅通过 `PRD-04` 的 `/mcp` 端点接入，禁止订阅全局工作区事件流；
  2. 在事件分发层、全文检索层与单节点读取层强制叠加主体授权 `space_ids` 过滤；当受限调用方请求未授权空间的 `node_id` 时统一返回 `404` 而非 `403`，杜绝通过 `ULID` 探测私密空间节点存在性。

---

### 中严重级别（Medium — 边界遗漏、过度设计或契约缺口）

#### [M-01] 空间与节点回收站恢复、`reparent_children` 缺少 `slug` 消重、并发锁与令牌复原语义
- **章节定位**：`PRD-01` §2.1（第 69 行）、§2.5（第 147–152 行）、§3.6.1–§3.6.2（第 264–277 行）
- **触发条件与后果**：
  1. 软删除 `Space A` 后若同名 `slug` 被新活跃空间占用，30 天内恢复 `Space A` 会违反活跃空间 `slug` 唯一约束；恢复 `Node` 至原父或根层级、或 `reparent_children` 将多个子节点提升至上层时，同样可能与目标层已有兄弟节点发生 `slug` 冲突。
  2. §3.6.1 的 `reparent_children` 批量改写子节点 `parent_id` 与 `sort_order`，未要求获取空间级 `pg_advisory_xact_lock`，未定义批量插入超过窄间隙时的局部再平衡，也未明确原父节点的 `has_children` 刷新逻辑。
  3. §2.5 第 150 行在软删除空间时剥离 MCP 令牌权限，但未明确恢复空间后令牌权限保持剥离还是自动复原。
- **最小修复方案**：
  1. 规定空间恢复命中活跃 `slug` 冲突时自动追加短后缀（如 `-restored-<4位短码>`）并在响应中告知前端提示用户；明确空间恢复后既有 MCP 令牌授权与公开分享一致，**保持失效/剥离态**须人工重新授权；
  2. 明确 `reparent_children` 与 `restore` 均属于树拓扑写事务，必须获取空间级事务顾问锁，对提升/恢复节点执行同层 `slug` 自动消重、批量分数索引分配（必要时触发局部再平衡）与关联父节点 `has_children` 重算。

#### [M-02] PostgreSQL 事务顾问锁的键空间类型不匹配与跨空间加锁排序风险
- **章节定位**：`PRD-01` §3.3（第 202 行）、§8 EC-02（第 672 行）
- **触发条件与后果**：`pg_advisory_xact_lock` 仅支持 `bigint` 或 `(int4, int4)` 整型参数，无法直接传入 26 字符 `ULID` 字符串；若文档仅笼统声明“按 `space_id` 字典序获取顾问锁”，不同实现路径在哈希转换后可能未按整型锁键排序，或与其他模块共用无命名空间的锁键，引发跨模块阻塞或死锁。
- **最小修复方案**：显式规范锁键派生与排序规则——采用双参数命名空间顾问锁 `pg_advisory_xact_lock(LOCK_NS_SPACE_TREE, hashtext(space_id))`（其中 `LOCK_NS_SPACE_TREE` 为全局注册的独立 `int4` 常量）；跨空间操作先计算两个目标整型键 `k1, k2`，严格按 `min(k1, k2)` → `max(k1, k2)` 顺序加锁（若 `k1 == k2` 则仅加锁一次）。

#### [M-03] 过度设计：单用户工作区并行维护 SSE 与 WebSocket 两套实时通道
- **章节定位**：`PRD-01` §6.2.1（第 452 行）
- **触发条件与后果**：依据 `PRD-00` §2.2，Budde Workspace 明确不做多人实时协同编辑（无冲突复制数据类型 CRDT / 操作转换 OT），所有写操作均经由标准 HTTP REST 或 Streamable HTTP MCP 完成，实时通道仅承担服务端向客户端的单向下行状态广播。并行维护 WebSocket 端点（`GET /api/v1/events/ws`）与 SSE 端点（`GET /api/v1/events/stream`）不仅没有额外业务收益，还使连接保活、认证鉴权、跨站 WebSocket 劫持（Cross-Site WebSocket Hijacking, CSWSH）防护、反向代理配置及测试矩阵翻倍。
- **最小修复方案**：v1 明确收敛为单一 **SSE（`GET /api/v1/events/stream`）+ 同浏览器 `BroadcastChannel`** 架构，移除 WebSocket 并行通道定义；保留标准事件信封结构以兼容未来演进。

#### [M-04] 缺少核心写路径安全与交互边界：`Node.slug` 校验、正文体积硬上限与局部元数据更新契约
- **章节定位**：`PRD-01` §3.1（第 168–175 行）、§4.2（第 297 行）、§5.2（第 379 行）、§7.1（第 570 行）
- **触发条件与后果**：
  1. `Node.slug` 允许手动指定，但与 `Space.slug` 不同，完全缺乏字符白名单正则与系统保留词校验，非法值（如 `..`、`.`、含斜杠或操作系统设备保留名）将威胁可读 URL 解析与下游 `PRD-06` 镜像路径安全。
  2. `POST/PUT` 节点写接口未规定单文档 `content_body` 最大字节上限，结合 §4.2“在事务内同步解析出链”与 §5.2 服务端 HTML/Markdown 解析分词，单次恶意大载荷请求可引发内存放大与数据库写锁阻塞。
  3. 文档树右键重命名（触发 `node.renamed`）、改图标或改标签等高频轻量操作，未定义独立的元数据更新端点，若复用全量正文 `PUT /api/v1/nodes/{id}` 既易造成前后端竞态覆盖正文，也未说明修改图标/标签是否产生 `NodeRevision`。
- **最小修复方案**：
  1. 为 `Node.slug` 增加正则约束（如 `^[a-z0-9][a-z0-9-]{0,126}[a-z0-9]$` 或单字符 `[a-z0-9]`）及保留词黑名单；
  2. 明确单篇 Markdown 正文写接口硬上限（如 `2 MiB`，可配上限 `5 MiB`），明确 AST 链接提取在开启数据库写事务之前于内存中完成，全文索引更新采用异步事件队列满足 `< 1s` SLA；
  3. 拆出 `PATCH /api/v1/nodes/{id}/metadata`（支持 `title`、`slug`、`icon`、`tags` 局部更新，明确携带 `expected_revision` 与修订快照触发边界）。

#### [M-05] `42px` 左侧停靠栏空间切换器布局与 `PRD-00` 收敛基线冲突
- **章节定位**：`PRD-01` §1.3（第 52 行）、§2.5（第 134 行）对照 `PRD-00` §5.2
- **触发条件与后果**：`PRD-01` 将全部空间图标与拖拽排序直接平铺在固定 `42px` 左侧停靠栏中；而 `PRD-00` §5.2 与 `PRD-03` §5.1 已将 `42px` 左侧导轨规划给固定功能视图入口（文档树、Pool、Active、Board、Archive、收件箱、搜索、设置），并将单空间切换器 `[Space v]` 置于 `248px` 文档树顶部。空间数量增长后直接塞入 `42px` 左侧导轨会导致纵轴拥挤并破坏统一信息架构。
- **最小修复方案**：将空间切换与空间拖拽排序统一收敛至 `248px` 递归文档树顶部的空间选择器下拉菜单/空间管理抽屉（`42px` 左侧停靠栏仅展示当前空间单一徽标图标或严格遵循 `PRD-00` §5.2 图标槽位分配），并同步更新 §1.3 与 §2.5 描述。

#### [M-06] 归档空间冻结态未豁免安全止损操作，且验收标准存在盲区与不可复现缺口
- **章节定位**：`PRD-01` §2.5（第 137–139 行）、§9（第 690–722 行）
- **触发条件与后果**：
  1. 空间归档允许用户勾选“保持只读公开”，但 §2.5 将归档空间定义为禁止一切写入的只读冻结态，未豁免“收紧 `egress_policy`”或“吊销泄露公开分享/撤回 MCP 令牌”等安全止损动作，导致应急止损必须先解冻空间。
  2. 第 9 节验收标准存在多处盲区：AC-1.1/1.3/2.2 断言的错误码或状态码与 `PRD-00`/`03`/`05` 冲突；缺少跨空间迁移含生命周期与媒体资产、策略收紧、回收站跨空间恢复、SSE 权限过滤及 `Node.slug` 注入防护的验收用例；AC-1.2 未验证 `Cache-Control: no-store`；AC-4.1 性能验收未声明测试并发度、查询分布与基准硬件规格，难以客观复现。
- **最小修复方案**：
  1. 在 §2.5 明确归档空间冻结内容写入的同时，**始终允许**安全收紧操作（关闭 `allow_public_share`、缩减 `allowed_publish_targets`、吊销已有 `PublicShare` 及撤回令牌授权）；
  2. 按高/中风险项补全第 9 节验收用例，修正冲突错误码，并在 AC-4.1 中补充基准验证环境与并发参数（例如：单节点 4 vCPU / 8 GiB 内存、PostgreSQL 16 默认调优配置、10 并发工作线程持续压测 60 秒）。

---

### 低严重级别（Low — 表达与局部完善建议）

#### [L-01] 工程术语首现格式与技术实现解耦优化
- **章节定位**：`PRD-01` §1.2（第 39 行）、§4.4（第 331 行）、§5.2（第 373 行）、§6.1（第 428 行）、§7.3（第 654 行）
- **问题说明**：`ULID` 首现未给中文全称“通用唯一字典序标识符（ULID）”；正文中多处裸用英文交互词 `Dirty`、`Hover`、`Toast`；§5.2 在产品需求规格中写死“Go 内置轻量分词器”，略微提前绑定语言实现细节。
- **最小修复方案**：按“中文（English）”规范首现术语，正文改用“未保存状态（Dirty）”、“悬停（Hover）”、“轻提示（Toast）”，并将分词器描述收敛为“服务端内置轻量分词器（词典分词 + CJK 二元组兜底）”。

#### [L-02] 空间模块开关字段命名未跨文档对齐，`has_children` 缓存位缺乏一致性治理说明
- **章节定位**：`PRD-01` §2.1（第 78 行）、§3.1（第 177 行）
- **问题说明**：`PRD-01` 使用 JSONB `enabled_modules.lifecycle`，而 `PRD-03` 使用顶层布尔列 `lifecycle_enabled`；此外 `Node.has_children` 作为冗余缓存位在并发移动、软删除、恢复与提升子节点路径上若任一处漏维护即会导致文档树展开箭头永久错乱。
- **最小修复方案**：与 `PRD-03` 统一空间模块开关存储字段命名；对 `has_children` 明确写事务维护规则（在空间级顾问锁内通过 `EXISTS(SELECT 1 FROM nodes WHERE parent_id = ... AND deleted_at IS NULL)` 精确回写），或在懒加载树查询中直接按 `parent_id` 批量聚合计算以消除冗余状态漂移。

#### [L-03] `Node.icon` 载荷与 `<!-- budde:children -->` 渲染规模缺少上限约束
- **章节定位**：`PRD-01` §2.1（第 74 行）、§3.1（第 170 行）、§4.5（第 344–353 行）
- **问题说明**：`icon` JSONB 未限定图标名称白名单、Emoji 最大字节数与语义色令牌白名单；`budde:children` 在 `depth="2"` 且子树包含数百篇文档时缺乏最大渲染条目上限，易造成阅读页文档对象模型（DOM）膨胀卡顿。
- **最小修复方案**：限定 `icon` 的 `type`、`value`（Lucide 白名单或单 Emoji 字符簇）与 `color_token` 合法集合；为 `budde:children` 增加默认上限（如单块最多渲染 `100` 条并附“在文档树中查看全部 N 项”折叠入口）。

---

## 四、跨模块一致性核查表

| 核查契约项 | `PRD-01` 当前定义 | 关联模块定义 | 一致性状态 | 收敛裁决建议 |
| :--- | :--- | :--- | :---: | :--- |
| **不可变 `ULID` 主键** | `Space`/`Node`/`NodeRevision` 均为不可变 `CHAR(26)` ULID | `PRD-00`/`02`/`03`/`04`/`05`/`06` 全量一致 | **一致** | 保持 |
| **递归 `parent_id`（无纯文件夹）** | 任意 `markdown`/`html_artifact` 可挂载子文档，最大深度 `32` | `PRD-00`/`02`/`03`/`04`/`06` 全量一致 | **一致** | 保持（建议同步将 `MAX_TREE_DEPTH = 32` 写入 `PRD-00`/`PRD-06` 导入校验） |
| **`Node` 类型字段名与枚举** | `kind`: `markdown \| html_artifact`（创建后不可变） | `PRD-02`: `node_kind`；`PRD-03`: `node_kind` 含 `note_card` 且原地升格为 `markdown`；`PRD-04`/`06`: `node_type` | **冲突（高）** | 统一字段名；`L0` 保持 2 枚举不可变，将 `PRD-03` `note_card` 转为轻量捕获标记或统一升级契约 |
| **`Node` 正文与产物字段** | `content_body: TEXT` 混存原文或清单指针 | `PRD-02`: `markdown_body` + `active_artifact_bundle_id` 分离 | **冲突（中/高）** | `PRD-01` 应对齐 `PRD-02` 的字段拆分，避免单字段多态存储 |
| **`sort_order` 数据类型** | `VARCHAR(64)` Base62 分数索引字符串 | `PRD-00` §3.1/§3.3: `int`；`PRD-06` §5.4 manifest: `integer` | **冲突（高）** | 内核统一采用 `VARCHAR(64)` 分数索引；明确 `PRD-06` 便携包序列化为同级序数整数并在导入时重算分数索引 |
| **树成环错误码与 HTTP 状态** | `409 Conflict` / `ERR_NODE_CYCLE_DETECTED` | `PRD-00` §4.5 & AC-M1-01: `422 Unprocessable Entity` / `TREE_CYCLE_DETECTED` | **冲突（高）** | 严格对齐 `PRD-00`（`422` + 统一错误码注册表） |
| **空间出口拒绝错误码** | `ERR_SPACE_EGRESS_FORBIDDEN` / `ERR_PUBLISH_TARGET_NOT_ALLOWED` | `PRD-00`: `SPACE_EGRESS_FORBIDDEN`；`PRD-04`: `ERR_EGRESS_POLICY_BLOCKED`；`PRD-05`: `EGRESS_PUBLIC_SHARE_DISABLED` / `EGRESS_PUBLISH_TARGET_DENIED` | **冲突（高）** | 由 `PRD-00` 统一收口标准错误码，各子 PRD 禁止自行派生别名 |
| **生命周期关闭错误码与状态** | `409 Conflict` / `ERR_SPACE_MODULE_DISABLED` | `PRD-03` §1.2.3: `403 Forbidden` / `LIFECYCLE_DISABLED_IN_SPACE` | **冲突（高）** | 统一为单一 HTTP 状态码与错误码（推荐对齐 `PRD-03` 或在 `PRD-00` 统一裁决） |
| **`Space.egress_policy` 结构** | 4 个字段（不含 `default_share_ttl_hours`、`allow_raw_markdown_download`、`require_human_approval_for_mcp_egress`、`policy_version`） | `PRD-05` §2.2.1 定义 8 个字段；`PRD-04` §2.3.1 另含 `allow_share_subtree` | **冲突（高）** | 以 `PRD-05` 为出站策略字段权威源，`PRD-01` 引用完整结构并同步收敛 `allow_share_subtree` 归属 |
| **关闭公开分享的级联状态** | 一律永久置为 `revoked_by_space_policy` | `PRD-05` §3.3.1 默认 `suspended_by_policy`（可人工确认恢复），可选 `revoke_all` | **冲突（高）** | `PRD-01` 改为对接 `PRD-05` 级联双选项（`suspend` / `revoke_all`），并保持运行时双重兜底立即 `410` |
| **移除发布目标后旧记录状态** | 标记 `ExternalPublication` 为 `policy_detached` | `PRD-05` §2.2.4 无 `policy_detached` 枚举，支持可选保留既有文档下线权限 | **冲突（高）** | 以 `PRD-05` 状态机为准，移除 `PRD-01` 自创的 `policy_detached` 状态 |
| **跨空间移动与 `NodeLifecycle`** | 目标开启生命周期则直接保留原记录；关闭则保留并隐藏 | `PRD-03` `INV-LC-01` 禁止跨空间引用 `ItemType`/`LifecycleStage`，§4.3.5 强制用户选择移除/退回池/映射 | **冲突（高）** | `PRD-01` 必须改为强制迁移映射或移除，消除数据库外键崩溃 |
| **跨空间移动与 `PublicShare`** | 仅策略收紧时吊销；“策略等价”时保留活跃分享 | `PRD-05` §3.3.3 跨空间移动一律强制原子吊销全部活跃分享 | **冲突（高）** | 统一按 `PRD-05` 强制吊销，杜绝跨空间策略绕过 |
| **公开分享渲染 `budde:children`** | §4.5 声称公开分享视图中渲染授权可访问的子文档条目 | `PRD-05` §1.2.1 严格单节点作用域，严禁泄露子文档元数据 | **冲突（高）** | 明确单节点公开分享中静默屏蔽 `budde:children`（若后续支持子树分享再由 `PRD-05` 统一开启） |
| **修订快照保留与不可变性** | §6.3.2 后台按 30 分钟窗口物理删除 7 天前非检查点修订 | `PRD-00` §3.2 只追加不可变；`PRD-02` §4.4 写时 5 分钟窗口折叠；`PRD-04` §3.1 依赖 `v(rev-1)` 深链接 | **冲突（高）** | 废弃后台删行压缩，统一为写入侧归并或保护全部被引用前驱修订并显式记录 `previous_revision` |
| **空间模块开关字段命名** | `Space.enabled_modules.lifecycle`（JSONB） | `PRD-03`: `Space.lifecycle_enabled`（Boolean 列）+ `lifecycle_config_version` | **不一致（低）** | 工程实现前统一字段模型 |
| **`42px` 左侧停靠栏职责** | 放置全部空间图标列表与拖拽排序 | `PRD-00` §5.2 放置功能导航入口，单空间切换器位于 `248px` 树顶部 | **冲突（中）** | 统一对齐 `PRD-00` §5.2 桌面几何基线 |

---

## 五、阻塞解除条件（Must-Fix 核验清单）

在 `PRD-01` 再次提交终审前，以下 6 项高优先级缺陷与核心跨模块冲突必须全部完成修订并同步更新 `PRD-00` / 关联子 PRD：

1. 重写 §3.5.2 跨空间移动事务契约：完整闭环 `NodeLifecycle` 空间映射/移除、`MediaBlob`/`HtmlArtifactBundle` 空间资产复制或关联、全维度 `egress_policy` 对比及活跃 `PublicShare` 强制原子吊销。
2. 消除 §3.5.2 与 §8 EC-04 的回收站后代矛盾：明确批次根软删除置空 `parent_id`，并在 §3.6.2 孤儿回退校验中补齐 `original_parent.space_id == node.space_id` 判定。
3. 协同 `PRD-00`–`PRD-06` 统一全局错误码与 HTTP 状态码字典、`Node` 类型与正文/产物字段、`sort_order` 序列化契约、`egress_policy` 字段全集与公开分享对 `budde:children` 的静默屏蔽规则。
4. 移除 §6.3.2 会破坏版本号连续性与深链接 `?diff={rev}` 的后台物理删行压缩策略，统一修订保留与前驱指针契约。
5. 补齐 §6.2 与 §7.1 的 SSE 认证、防跨源劫持、按主体空间作用域过滤及跨空间 `node_id` 越权返回 `404` 安全规范，并删除冗余 WebSocket 通道定义。
6. 补全 `Node.slug` 字符白名单、单文档体积硬上限、顾问锁整型命名空间排序、归档空间安全止损豁免、空间/节点恢复 `slug` 冲突消解规则及对应可复现验收标准。

---

## 二轮独立复核与放行结论（Round 2 Re-Verification）

| 复核属性 | 内容 |
| :--- | :--- |
| **复核对象** | `docs/prd/01-workspace-and-node-core.md`（修订后全文 824 行，独立读取原文件逐条核验） |
| **剩余阻塞项统计** | **高（High）：`0`** · **中（Medium）：`0`** · **低（Low）：`0`** |
| **终审放行结论** | **`APPROVED`（通过放行）** |

### 一、逐项核验处置清单（Per-Item Disposition）

| 编号 | 原严重级别 | 复核结果 | 核验依据（修订后章节锚点） |
| :--- | :---: | :---: | :--- |
| **H-01**（B-1） | 高 | **已关闭** | §3.5.2 与 §7.1 新增 `POST /api/v1/nodes/{id}/move/preflight`；跨空间迁移单事务严格按 `PRD-03` §4.3.5 与 `INV-LC-01` 强制 `detach`/`demote_to_pool`/`map_to_target`（缺失返回 `409 LIFECYCLE_MIGRATION_REQUIRED`），并按 `(target_space_id, sha256)` 幂等复用或克隆全部当前与历史修订引用的 `MediaBlob`、重绑 `NodeAssetRef`/`HtmlArtifactBundle`/`ArtifactFileEntry`；EC-03 与 AC-2.3 同步闭环。 |
| **H-02**（B-2） | 高 | **已关闭** | §2.2 对齐 `PRD-05` §2.2.1 完整 8 字段 `egress_policy`；§3.5.2 边界降级覆盖全部 6 项安全基线字段消除“伪等价策略”；任意跨空间移动统一强制原子吊销存量活跃/暂停 `PublicShare`（`revoke_reason = 'node_moved_space'`，分享网关即时 `HTTP 410` + `Cache-Control: no-store`）；EC-05 与 AC-2.3 已覆盖。 |
| **H-03**（B-3） | 高 | **已关闭** | §3.5.2 删除夹带回收站后代的矛盾表述，明确仅迁移活跃子树（`deleted_at IS NULL`）；§3.6.1 明确软删除批次根将 `parent_id` 置为 `NULL` 并保留 `original_parent_id`，结构性根除跨空间父子边；§3.6.2 孤儿回退补齐 `original_parent.space_id != restoring_node.space_id` 与超最大深度 `32` 判定；EC-04 与 AC-2.4 已验证。 |
| **H-04** | 高 | **已关闭** | §7.3 全局错误码字典移除 `ERR_` 前缀并对齐 `PRD-00` §4.5、`PRD-03` 与 `PRD-05`（`422 TREE_CYCLE_DETECTED`、`422 CROSS_SPACE_PARENT_FORBIDDEN`、`403 SPACE_EGRESS_FORBIDDEN`、`403 LIFECYCLE_DISABLED_IN_SPACE`、`409 ACTIVE_SHARES_EXIST`、`409 ACTIVE_PUBLICATIONS_EXIST`）；`Node` 统一采用不可变 `node_kind` 并拆分 `markdown_body` 与 `active_artifact_bundle_id`；§3.4.4 明确 `sort_order` 分数索引与 `PRD-06` 便携包整数序号无损互转；§2.3 移除自创 `policy_detached` 枚举并接入 `suspend`/`revoke_all` 双模式；§4.5 明确单节点公开分享静默屏蔽 `<!-- budde:children -->` 与自动底部子文档区。 |
| **H-05**（B-4） | 高 | **已关闭** | §1.2.5、§6.3.1 与 §6.3.2 彻底废除后台按时间窗口删行压缩，确保 `revision_number` 严格连续无空洞，显式增加 `previous_revision`、`checkpoint_kind`、`markdown_snapshot`、`artifact_bundle_id`，仅保留写入侧防抖节流与数据库透明压缩；EC-11 与 AC-5.3 完整闭环。 |
| **H-06**（B-5） | 高 | **已关闭** | §6.2.2 明确 `GET /api/v1/events/stream` 仅面向所有者会话（`HttpOnly`/`SameSite` Cookie + 严格 `Origin` 白名单或流式 `fetch` 携带 `Authorization: Bearer`），严禁 URL 查询参数传令牌（`401 UNAUTHORIZED`），禁止受限 MCP 令牌接入（`403 TOKEN_SCOPE_DENIED`），并叠加授权空间过滤；§5.3 与 §7.1 明确检索与节点读端点强制授权空间交集过滤且越权 `node_id` 返回 `404 NOT_FOUND`；EC-12、AC-4.2 与 AC-5.1 已覆盖。 |
| **M-01** | 中 | **已关闭** | §2.5.3 补齐空间恢复 `slug` 冲突自动重命名（`slug_renamed: true`）与公开分享/MCP 令牌授权均不自动复苏约束；§3.6.1–§3.6.2 明确 `reparent_children` 与 `restore` 须持空间顾问锁并执行同层 `slug` 消重、批量 `sort_order` 分配/再平衡与 `has_children` 精确回写。 |
| **M-02** | 中 | **已关闭** | §3.3.3 明确采用双参数命名空间顾问锁 `pg_advisory_xact_lock(LOCK_NS_SPACE_TREE, hashtext(space_id))`（常量 `0x42554401` 为合法正 `int4`），跨空间严格按整型锁键 `min(k1, k2)` → `max(k1, k2)` 升序加锁（`k1 == k2` 仅锁一次）。 |
| **M-03** | 中 | **已关闭** | §1.3 与 §6.2 移除冗余 WebSocket 端点定义，单用户工作区 v1 收敛为单一 SSE（`GET /api/v1/events/stream`）+ `BroadcastChannel`。 |
| **M-04** | 中 | **已关闭** | §3.1.1 补齐 `Node.slug` 正则白名单与跨平台保留词黑名单（`422 NODE_SLUG_INVALID`）、`markdown_body` 默认 `2 MiB` 硬上限（`413 PAYLOAD_TOO_LARGE`）及事务外内存 AST 解析 + 异步索引队列契约；§7.1 新增 `PATCH /api/v1/nodes/{id}/metadata` 局部元数据更新接口并明确修订触发边界。 |
| **M-05** | 中 | **已关闭** | §1.3 与 §2.5.1 对齐 `PRD-00` §5.2 布局基线：`42px` 左侧导轨仅承接顶层功能视图入口，单空间切换与拖拽排序收敛至 `248px` 文档树顶部 `[Space ▾]` 选择器抽屉。 |
| **M-06** | 中 | **已关闭** | §2.5.2 新增归档空间安全止损操作永久豁免（无需解冻即可收紧出站策略、吊销分享、下线或撤回令牌）；§5.1 与 §9 补齐全部高危路径验收用例、修正冲突错误码，并为 AC-4.1 明确 `4 vCPU / 8 GiB RAM` + PostgreSQL 16 + `10` 并发持续 `60s` 的可复现压测基线。 |
| **L-01** | 低 | **已关闭** | 统一 `ULID` 等术语首现规范，消除裸用英文交互词，§5.2 移除特定后端语言绑定描述。 |
| **L-02** | 低 | **已关闭** | §2.1 空间模块开关统一为 `lifecycle_enabled` + `lifecycle_config_version`；§3.1.2 明确 `has_children` 在顾问锁事务内以 `EXISTS(...)` 精确回写。 |
| **L-03** | 低 | **已关闭** | §2.1.1 为 `icon` JSONB 补充 Lucide/Emoji/语义色板白名单校验；§4.5 为 `<!-- budde:children -->` 增加 `limit`（默认 `100`，上限 `200`）渲染上限与折叠跳转入口。 |

### 二、回归与纯净度核查结论

1. **开源核心边界（Shift Left `L0`–`L2`）复检**：经对修订后的 `01-workspace-and-node-core.md` 全文扫描，零私有环境标识泄露、零禁用遗留错误码前缀（`ERR_`）、零已移除字段（`enabled_modules`、`content_body`、`policy_detached`、`revoked_by_space_policy`、`events/ws`）残留、零机械隐喻。
2. **跨文档协同说明（非本文件阻塞）**：`PRD-01` 已严格向 `PRD-00` 全局注册表及 `PRD-02`/`03`/`05`/`06` 核心语义完成单向收敛；后续在其余子 PRD（如 `PRD-03` 的 `note_card` 呈现层定位、`PRD-04`/`05` 的局部错误码别名与 `PRD-06` 的 `sort_order` 映射说明）复审收敛时保持同步即可。
3. **最终门禁判定**：`remaining_high = 0`，`remaining_medium = 0`，准予 **`APPROVED`（放行）**。
