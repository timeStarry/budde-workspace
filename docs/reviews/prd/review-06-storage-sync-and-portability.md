# PRD-06 独立红蓝对抗评审报告：通用外部存储同步、灾备与开放可移植包

> **被评审文档**：[`06-storage-sync-and-portability.md`](../../prd/06-storage-sync-and-portability.md)（共 712 行）  
> **交叉核验基线**：[`00-master-prd.md`](../../prd/00-master-prd.md)、[`01-workspace-and-node-core.md`](../../prd/01-workspace-and-node-core.md)、[`02-dual-mode-editor-and-artifacts.md`](../../prd/02-dual-mode-editor-and-artifacts.md)、[`03-lifecycle-management.md`](../../prd/03-lifecycle-management.md)、[`04-ai-native-and-mcp.md`](../../prd/04-ai-native-and-mcp.md)、[`05-sharing-and-external-publishing.md`](../../prd/05-sharing-and-external-publishing.md)  
> **评审视角**：独立红蓝对抗证伪（Red/Blue Adversarial Critique）与六维架构审计  
> **评审结论**：**`CHANGES_REQUESTED`（不予放行，需修订后复核）**

---

## 1. 评审结论与严重级别统计

### 1.1 严重级别统计

| 严重级别 | 数量 | 放行门禁状态 | 核心问题摘要 |
| :--- | :---: | :---: | :--- |
| **高（High）** | **6** | **阻塞** | `NodeLifecycle` 与 `PRD-03` 模型严重冲突；全量快照密钥轮换静默报废与作用域泄密；一键批次撤回静默覆盖后续修订；跨空间迁移明文残留与深层路径溢出；媒体路径/去重作用域/字段命名与 `PRD-01/02` 冲突；S3 SSRF 默认开放、`local_fs` 符号链接竞争与对称加密托管矛盾 |
| **中（Medium）** | **6** | **阻塞** | 双目录映射与改写正文双链过度设计；导入流水线 HTML Artifact 安全与 `update_existing` 边界缺口；同步控制面缺删除端点/互斥租约/Outbox 截断；里程碑切分与 `PRD-00` 冲突；Zip 导出防资源耗尽缺口；验收标准量化与安全负向用例缺失 |
| **低（Low）** | **3** | 建议修订 | 便携包与全量快照排除边界未明示；预检与错误码小口径不统一；`markdown_folder` 第三方插件告警码耦合偏细 |
| **合计** | **15** | **`CHANGES_REQUESTED`** | **6 高 / 6 中 / 3 低** |

### 1.2 事实核验与评审边界声明

- **已核实**：本文所有问题定位、行号、字段名与跨模块冲突均基于直接通读 `PRD-06` 全文（712 行）及 `PRD-00`–`PRD-05` 对应契约章节逐条比对得出。
- **公共开源纯净度（Shift Left `L0–L2`）核查结论**：对 `PRD-06` 全文扫描确认，**未发现**私有宿主机名称、个人域名、闭源专有笔记格式、私人同步脚本或特定外部私有环境标识泄漏，满足开源核心层纯净度底线（仅有 `L-03` 提及的通用 Markdown 生态插件告警码抽象度问题）。
- **验证局限**：本次评审聚焦产品需求与架构契约层（文档级静态核查），不涉及尚未编写的服务端源码或实机基准测试。

---

## 2. 蓝方证伪场景（Adversarial Counter-Examples）

以下 4 个具体失效路径均在严格遵守当前 `PRD-06` 规范文本的前提下构造，能够直接击穿其宣称的“零丢失、零锁定、可恢复、强隔离”核心承诺。

### 反例 1：加密密钥轮换叠加内容寻址去重（CAS），导致此后全部全量快照静默报废

- **涉及条款**：`§3.3.1 (L234–254)`、`§3.3.3 (L265–272)`、`§8 EC-09 (L669)`
- **攻击/故障复现路径**：
  1. 第 1 天：管理员为 S3 全量快照目标配置 `age` 公钥 `K1`，执行首次全量快照。包含 500 个附件的资产按纯明文哈希路径 `assets_cas/<xx>/<sha256>.age` 上传至远端。
  2. 第 10 天：管理员遗失私钥 `K1`（或执行例行密钥轮换），按 `EC-09` 重置加密配置为新公钥 `K2` 以保障后续快照可用。
  3. 第 11 天：定时全量快照运行。按 `§3.3.1` 规则：“仅上传 `assets_cas/` 中尚不存在的对象键”。由于 500 个旧资产对应的 `assets_cas/<xx>/<sha256>.age` 对象键已存在，同步器**全部跳过上传**，仅上传用 `K2` 加密的 `database.pgdump.zst.age` 与新 `snapshot.manifest.json`（清单仍指向这 500 个旧对象键）。
  4. 第 30 天发生灾难需要用 `K2` 恢复最新快照时，数据库可解密，但全部 500 个旧资产仍由已丢失的 `K1` 加密，**整库恢复彻底失败**。
- **叠加漏洞**：若该全量快照目标同时配置了 `SyncTarget.scope_mode = selected_spaces`（`§2.5 L114` 未禁止），因为 `§3.3.1` 执行的是整库 PostgreSQL 逻辑转储，被排除在白名单之外的严格私密空间（`strict_private`）也会连同所有凭据密文被全量外泄至外部对象存储。

### 反例 2：并发编辑或链式导入后触发“一键批次撤回”，静默销毁人类与 AI 代理后续成果

- **涉及条款**：`§6.1 (L467–478)`、`§6.5.1–6.5.2 (L527–555)`、`§8 EC-11 (L671)`
- **故障复现路径**：
  1. 10:00：用户通过导入批次 `B1` 使用 `update_existing` 策略更新已有核心架构文档 `Node X`，版本从 `rev 5` 推进至 `rev 6`（`import_batch_items` 记录 `action = updated, previous_revision = 5`）；同时 `B1` 向当前空间注册了新的自定义阶段并新建了节点 `Node Y`。
  2. 10:15：用户与外部 AI 代理（经 MCP `patch_node`）共同修订 `Node X` 至 `rev 8`，并把另一篇手工新建的文档 `Node Z` 挂进了 `B1` 新增的生命周期阶段。
  3. 10:30：用户发现 `B1` 导入的目录层级不符合预期，点击对 `B1` 执行「一键批次撤回（`safe` 模式）」。
  4. 按 `§6.5.2` 步骤 1，预检**仅检查批次新建节点**是否被编辑或挂载批次外子文档，**完全未检查 `updated` 节点 `Node X` 的 `current_revision (8) > imported_revision (6)`**；进入步骤 3 后，系统直接把 `Node X` 覆写回 `rev 5`（生成 `rev 9`），**静默销毁 `rev 7–8` 的全部人类与 AI 修订**，直接违背 `PRD-00 §4.3` 的乐观并发控制（Optimistic Concurrency Control, OCC）零静默覆盖不变量。同时，若撤回尝试删除 `B1` 创建的 `lifecycle_schema`，将因 `Node Z` 正在引用而违背 `PRD-03 INV-LC-01/05` 触发外键崩溃或孤立状态。

### 反例 3：跨空间迁移敏感子树触发外部可读镜像永久明文残留，且深层中文文档树击穿路径长度上限

- **涉及条款**：`§2.5 (L117)`、`§3.2.1 (L137–161)`、`§3.2.2 (L168)`、`§3.2.4 (L212–230)`
- **故障复现路径 A（跨空间敏感内容残留）**：
  1. 目标 `T1` 配置为 `readable_mirror` + `scope_mode = selected_spaces`，仅同步 `Space A`（公开/标准空间），明确排除 `Space B`（严格私密空间）。
  2. 用户发现 `Space A` 下某包含 200 篇子文档的敏感分支误放了位置，将其整体跨空间迁移至 `Space B`（符合 `PRD-01 §3.5.2`）。
  3. 业务事务按 `§2.5` 写入单条 `SyncOutboxEvent(space_id = Space B, entity_id = root_id, event_type = reparent)`。
  4. 目标 `T1` 的异步消费器仅订阅 `space_id IN (Space A)`，**完全过滤掉该事件**；即便触发了对账，也面临长达 24 小时的外部明文暴露窗口，且父节点 `reparent` 事件未定义对 200 篇后代节点路径重算与旧路径清理的扇出契约。
- **故障复现路径 B（路径长度溢出）**：
  1. `PRD-01 §3.2` 允许递归树最大深度为 `32` 层。
  2. `PRD-06 §3.2.2 (L168)` 声称将单段 slug 截断至 `80` 个 Unicode 字符即可“避免触发 Windows 260 字符路径限制”。
  3. 实际当嵌套深度仅达到 `4` 层（$4 \times 80 = 320 > 260$）即击穿 Windows 传统 `MAX_PATH`；当嵌套深度达到 `18` 层中文标题（每段 `80` 汉字约 `240` UTF-8 字节，$18 \times 240 = 4,320$ 字节）即击穿 Linux `PATH_MAX`（4096 字节）与 S3 对象键上限（1024 字节），导致该子树在 `local_fs` 与 `s3_compatible` 上永久陷入同步失败循环。

### 反例 4：多空间便携包导出回导击穿 `PRD-03` 空间生命周期隔离与 `PRD-02` 资产零重写契约

- **涉及条款**：`§3.2.3 (L194–207)`、`§5.1 (L327–330)`、`§5.4 (L423–447)`、`§9.1 AC-5 (L697–699)`
- **故障复现路径**：
  1. 工作区存在两个启用了生命周期的空间：`Space 1`（定义推进类型 `research`，阶段为 `选题 → 调研 → 审校`，默认复盘 7 天）与 `Space 2`（同样定义 slug 为 `research` 的类型，阶段为 `构思 → 验证`，默认复盘 14 天，且存在已归档节点保存了 `previous_status / previous_stage_id` 与自定义复盘周期 `review_days_override = 3`）。
  2. 执行「一键全量 Zip 导出（全部空间）」，生成 `workspace.manifest.json`。由于 `§5.4` 将 `lifecycle_schema` 置于**全局顶层**且 `stages` 不归属于 `ItemType`：
     - 两个空间的同名 `research` 类型发生键冲突并互相覆盖；
     - 属于不同 `ItemType` 的专属阶段混为扁平列表，丢失 `ItemType -> LifecycleStage` 归属关系；
     - `review_mode`、`review_days_override`、`is_pinned`、`previous_status`、`previous_stage_id`、`paused`/`done` 状态全部无字段承载而被丢弃。
  3. 同时，导出的 Markdown 正文按 `§3.2.3` 将图片改写为 `../../assets/a3/<sha256>.png`，与 `PRD-02 §5.1` 约定的 `assets/<sha256_16>-<safe_filename>.<ext>` 零重写路径规范直接冲突，导致回导后节点元数据与资产引用均无法达成 AC-5 宣称的“100% 精确还原”。

---

## 3. 问题清单（按高 / 中 / 低分级）

### 3.1 高严重级别问题（High — 阻塞）

#### [H-01] `NodeLifecycle` 与 `lifecycle_schema` 契约与 `PRD-03` 严重撕裂，无法实现多空间无损导出回导

- **章节与行号定位**：`§3.2.3 (L194–202)`、`§5.2 (L365)`、`§5.4 (L423–447)`、`§6.2 (L489)`、`§9.1 AC-5 (L697–699)`
- **触发条件与后果**：
  1. **作用域错配**：`PRD-03 §1.2.4` 与 `INV-LC-01` 强制 `ItemType` 和 `LifecycleStage` 严格按单个 `Space` 隔离，且 `LifecycleStage` 从属于特定 `ItemType`（`INV-LC-02`）；但 `PRD-06 §5.4` 将 `lifecycle_schema` 放在全局根对象下，且 `node_types` 与 `stages` 为彼此平行的扁平数组，多空间导出必然产生键冲突，且导入后无法恢复各类型的独立看板列。
  2. **字段集不兼容**：`PRD-06` 序列化的是 `type_key`、`stage_key`、`status`、`priority: "high"`、`due_date`、`enrolled_at`、`archived_at`；而 `PRD-03 §2.2.1` 实际字段为 `status (pool|active|paused|done|archived)`、`item_type_id`、`stage_id`、`previous_status`、`previous_stage_id`、`is_pinned`、`pinned_at`、`review_mode`、`review_days_override`、`last_reviewed_at`、`next_review_due_at`、`entered_stage_at`、`completed_at`、`archived_at`（且 `PRD-03` 尚有 `node_kind = note_card` 与 `Space.lifecycle_enabled`，均被 `PRD-06` 遗漏）。
  3. **后果**：AC-5 验收标准根本无法通过，便携包回导将静默丢失归档恢复上下文、复盘节奏与看板列归属。
- **最小修复方案**：
  1. 将 `lifecycle_schema` 下沉至 `workspace.manifest.json` 的 `spaces[].lifecycle_schema`（并同步补充 `spaces[].enabled_modules.lifecycle`），结构严格嵌套为 `item_types[]`（含 `slug, name, color_token, icon, default_review_days, sort_order, is_default, stages[]`），每项 `stage` 含 `slug, name, color_token, sort_order, is_initial`。
  2. 将 YAML Frontmatter 与 `manifest.lifecycles[]` 字段与 `PRD-03` 对齐，完整承载 `status`、`item_type_slug`、`stage_slug`、`previous_status`、`previous_stage_slug`、`is_pinned`、`review_mode`、`review_days_override`、`last_reviewed_at`、`completed_at`、`archived_at`，并明确支持 `note_card` 节点形态的序列化。
  3. 同步向 `PRD-00` 发起口径对齐，消除 `PRD-00`（`lane/priority/target_date`）与 `PRD-03`/`PRD-06` 三方字段分叉。

---

#### [H-02] 全量快照存在密钥轮换静默报废、PG/CAS 时间点撕裂与 `selected_spaces` 越权泄密三重缺陷

- **章节与行号定位**：`§2.5 (L114)`、`§3.3.1 (L234–254)`、`§3.3.3 (L265–272)`、`§3.3.4 (L273–281)`、`§8 EC-09 (L669)`
- **触发条件与后果**：
  1. **密钥轮换静默污染**：`assets_cas/` 仅以明文 `sha256` 命名并在键存在时跳过上传；发生密钥轮换或按 `EC-09` 重置密钥后，后续新快照会继续引用旧密钥加密的资产对象，导致后续所有备份静默失效。
  2. **数据库与资产一致性撕裂**：`§3.3.1` 未规定在开启 PostgreSQL `REPEATABLE READ` 转储前必须先向 `PRD-02 §5.4` 的受保护引用集合 `R3` 登记快照作业锁，也未规定资产扫描清单必须源自同一个数据库一致性快照视图，存在转储期间并发垃圾回收（GC）误删或漏传资产的风险。
  3. **作用域泄密与主密钥恢复缺失**：`SyncTarget` 允许同时设置 `mode = full_snapshot` 与 `scope_mode = selected_spaces`，但全量转储实际导出整库，直接将未授权同步的私密空间全量写往外部存储；此外，整库转储包含经实例主密钥信封加密的 `SyncTarget` 与 `PublishTarget` 凭据，`§3.3.4` 恢复流程完全未说明全新实例如何恢复实例主密钥或安全失效历史密文凭据。
- **最小修复方案**：
  1. 在数据模型与接口校验中硬性约束：`mode == full_snapshot` 时强制 `scope_mode = all_spaces`（禁止选择部分空间）。
  2. 加密快照的 `assets_cas` 对象键必须包含当前加密密钥代际指纹前缀（例如 `assets_cas/<key_fingerprint_12>/<xx>/<sha256>.age`），并在 `snapshot.manifest.json` 记录 `encryption_key_fingerprint`，确保轮换密钥后自动按新代际完整上传且 GC 仅在旧快照过期后回收旧代际资产。
  3. 规定全量快照流程必须先写入活跃快照作业锁（接入 `PRD-02` `R3` 保护集合），并在同一个 PostgreSQL `REPEATABLE READ` 只读事务快照内导出库表与所需 `MediaBlob` 哈希集合，全部资产上传并校验完成后再提交 `latest.json` 并释放作业锁。
  4. 在 `§3.3.4` 明确灾备恢复时的实例主密钥处理契约：提供 `--master-key-file` 注入以无损恢复全部外部凭据，或提供 `--reset-encrypted-credentials` 在主密钥遗失时将恢复后的 `SyncTarget`/`PublishTarget` 置为 `paused/disabled` 并清除不可解凭据，禁止服务启动崩溃。

---

#### [H-03] 一键批次撤回遗漏 `updated` 节点乐观锁检查与非节点实体依赖校验，且状态机缺少中断恢复态

- **章节与行号定位**：`§6.1 (L467–478)`、`§6.5.1–6.5.2 (L527–555)`、`§8 EC-11 (L671)`
- **触发条件与后果**：
  1. **静默覆盖后续修订**：`§6.5.2` 步骤 1 仅对批次**新建**节点检测 `current_revision > imported_revision`，步骤 3 却直接将批次 `updated` 的既有节点覆盖回 `previous_revision`，一旦人类用户、AI 代理或后续批次修改过该节点，撤回将无告警覆盖最新内容。
  2. **跨实体依赖破坏**：`import_batch_items` 记录了 `space` 与 `lifecycle_schema` 创建记录，但撤回预检未检测新建 `Space` 内是否已产生批次外文档，也未检测新增 `ItemType`/`LifecycleStage` 是否已被批次外节点引用，强行撤回将违反 `PRD-03` 零孤立状态不变量或误删手工内容。
  3. **长事务与崩溃卡死**：最大 `2 GiB` / `50,000` 文件的导入/撤回无法全部塞入单个同步数据库事务；`§6.1` 状态机缺乏 `rolling_back` 与 `rollback_failed` 状态，撤回中途进程崩溃将导致批次处于不一致半成品状态；同时 `§6.5.1` 的 `idempotency_key` 唯一约束未定义命中 `commit_failed` 或 `rolled_back` 批次时的行为（会导致合法重试被误拦或返回旧结果）。
- **最小修复方案**：
  1. 将 `Rollback Preflight` 扩展覆盖四类冲突：`created` 节点后续修改/外部子节点/公开分享、`updated` 节点的 `current_revision > imported_revision`、新建 `Space` 内的批次外节点、以及新增 `lifecycle_schema` 的批次外引用。在 `safe` 模式下任一冲突即阻断并返回明细；在明确确认的强制模式下对 `updated` 节点允许选择「跳过已后续编辑节点」或「强制创建新版本还原并保留旧版本在历史中」。
  2. 在 `§6.1` 状态机中增加 `RollingBack` 与 `RollbackFailed` 状态，要求批次提交与撤回按幂等步骤可重入恢复；并明确 `idempotency_key` 仅在 `running / committed` 状态下执行幂等复用，对 `commit_failed` 允许显式新键重试，对 `rolled_back` 返回明确状态码禁止静默当作成功。

---

#### [H-04] Readable Mirror 在跨空间迁移、分支改名与深层中文树场景存在明文残留泄露与路径长度溢出

- **章节与行号定位**：`§2.5 (L117)`、`§3.2.1 (L137–161)`、`§3.2.2 (L168)`、`§3.2.4 (L212–230)`
- **触发条件与后果**：
  1. **跨空间移出范围后明文残留**：`SyncOutboxEvent` 仅记录单个 `space_id`。当节点或子树从已启用同步的空间移入被排除的私密空间时，目标消费器收不到移出事件，导致敏感文档残留在外部存储中。
  2. **分支改名/移动未定义子树扇出**：更改含子节点父文档的 `title` 或 `parent_id` 会改变全部后代的远端路径及相对资产路径层级（`../../assets/...`），仅发单节点事件会导致整个后代子树在下次对账前滞留于旧路径甚至与新路径冲突。
  3. **路径长度数学溢出**：`PRD-01 §3.2` 允许 `MAX_TREE_DEPTH = 32`，而 `PRD-06 §3.2.2` 单段上限为 `80` Unicode 字符（中文达 `240` UTF-8 字节），4 层即超 Windows 260 字符限制、18 层中文即超 Linux 4096 字节与 S3 1024 字节键长限制，缺乏总路径超限保护机制。
  4. **回收站与空间状态语义空白**：未定义节点进入回收站（`deleted_at IS NOT NULL`）、从回收站恢复、空间归档（`archived`）、空间软删除（`trashed`）及空间 `slug` 变更时可读镜像的具体处置规则。
- **最小修复方案**：
  1. 扩展 `SyncOutboxEvent` 增加 `source_space_id`（并在跨空间移动事务中显式向源空间写入子树 `delete` 事件、向目标空间写入子树 `upsert` 事件），确保移出同步白名单的敏感文档在单个去抖周期内从外部存储清除。
  2. 明确分支节点的 `title` 变更、`reparent` 及叶子↔分支切换由增量规划器按 `parent_id` 展开全部受影响后代，统一按“先上传全部新键并更新 `SyncRemoteState` → 再删除旧键与空目录”执行。
  3. 增加完整相对路径长度护栏（如 `local_fs` 控制相对路径 `≤ 200` 字符、`s3_compatible` 控制完整对象键 `≤ 900` UTF-8 字节）：单段建议下调至 `48` 字符，且当祖先总长度超限时自动将超深分支折叠至 `<space_slug>/_deep/<ulid_last_8>/` 并在 Frontmatter 中完整保留真实 `parent_id`，保证跨平台永不失败。
  4. 明确约定：节点进入回收站视同从可读镜像移除（`local_fs` 遵循 `delete_mode`），恢复时重新同步；空间 `archived` 保持只读保留镜像，空间 `trashed` 立即停止同步并按目标策略清理或归档目录；空间 `slug` 修改走先写新前缀再删旧前缀迁移。

---

#### [H-05] 媒体路径规范、去重/GC 作用域及核心字段类型与 `PRD-00/01/02` 存在多处直接冲突

- **章节与行号定位**：`§3.2.3 (L182, L190, L206–207)`、`§5.1 (L327–330)`、`§5.2 (L354–361)`、`§5.3 (L371)`、`§6.5.2 (L551)`
- **触发条件与后果**：
  1. **相对媒体路径直接冲突**：`PRD-02 §5.1` 明确约定 Markdown 正文资产引用为 `assets/<sha256_16>-<safe_filename>.<ext>` 并以此声明导出/镜像“无需路径重写”；`PRD-06 §3.2.3/§5.1` 却规定资产存放于 `<space_slug>/assets/<sha256_prefix_2>/<sha256>.<ext>` 并按深度重写为 `../../assets/...`，两份规范直接打架，且重写丢失可读文件名。
  2. **去重与引用计数违背 Space 隔离**：`PRD-02 §5.2` 强制按 `UNIQUE (space_id, sha256)` 空间隔离去重以杜绝跨空间存在性侧信道探测，并要求接入 `R1–R4` 两阶段 GC；但 `PRD-06 §5.3` 与 `§6.5.2` 使用“目标库全局复用”与“全库引用计数降为 0”，破坏空间边界且绕过历史修订 `R2` 保护。
  3. **核心字段类型与命名失配**：
     - `sort_order`：`PRD-01 §3.1/§3.4` 为 Base62 分数索引字符串（`VARCHAR(64)`），`PRD-06 §5.2/§5.4` 错写为 `integer`（`100`/`200`）；
     - `source_id`：`PRD-06 §5.2/§6.4` 将 `source_id` 作为跨批次 `update_existing` 的持久化匹配键，但 `PRD-01`/`PRD-02` 的 `Node` 表并无 `source_id` 列；
     - 节点主键与类型字段：`PRD-00 AC-M4-01` 写 `id: ULID`，`PRD-06` 写 `ulid`；节点类型字段在 `PRD-01` 为 `kind`、在 `PRD-02/03` 为 `node_kind`、在 `PRD-06` 为 `node_type`。
- **最小修复方案**：
  1. 统一 `PRD-02` 与 `PRD-06` 的媒体路径策略：采用带安全文件名尾缀的确定性结构（如 `<space_slug>/assets/<sha256_prefix_2>/<sha256_16>-<safe_filename>.<ext>`，或在 `PRD-02` 显式区分内部相对路径与跨层级镜像路径重写规则），保证两份 PRD 字节级一致。
  2. 明确导入去重与撤回资产回收严格限定于 `target_space_id` 作用域内，且撤回仅移除该批次写入的 `NodeAssetRef`，由 `PRD-02` 两阶段 GC（保护 `R1–R4`）统一回收无引用对象。
  3. 将 `sort_order` 契约改为分数索引 `string`（兼容导入外部无序包时自动生成 Base62 序列）；将 `source_id` 持久化收敛至独立的 `import_source_mappings(space_id, source_system, source_id, node_id)` 表以保持 `L0` `Node` 表纯净；统一 Frontmatter 与 JSON 契约的 `id` / `node_kind` / `current_revision` 命名。

---

#### [H-06] S3 端点 SSRF 默认未封闭、`local_fs` 存在子路径符号链接竞争，且 `aes_256_gcm` 加密模型自相矛盾

- **章节与行号定位**：`§1.2 (L29)`、`§2.2 (L76)`、`§2.3 (L96)`、`§3.3.3 (L265–272)`、`§6.2 (L483)`、`§7.1 (L560–575)`、`§8 EC-09 (L669)`
- **触发条件与后果**：
  1. **S3 SSRF 防护默认弱化**：`§2.2 (L76)` 仅写“开启 SSRF 防护配置时校验允许网段策略”，未默认阻断云元数据（`169.254.169.254`）、回环与私网段，未要求拨号阶段复核解析 IP 防 DNS 重绑定（DNS Rebinding），未禁止 HTTP 重定向。配合 `POST /api/v1/storage/targets/{id}/test` 返回的逐步诊断与 `latency_ms`，可被滥用为内网探测预言机。
  2. **`local_fs` 符号链接 TOCTOU 逃逸与服务端导入路径权限缺口**：仅在配置或启动时对 `root_path` 执行 `filepath.EvalSymlinks`，无法防御挂载卷内子目录在运行期被替换为指向宿主机敏感路径的符号链接；此外，`§6.2` 支持“管理员指定的服务端白名单目录路径”导入，但未定义独立白名单环境变量与仅限 `admin:storage` 角色的强制鉴权，普通 `space:import_export` 令牌存在越权读盘风险。
  3. **对称加密无人值守矛盾**：`§3.3.3` 定义 `aes_256_gcm` 用于每日定时全量快照，却在 `EC-09` 宣称“服务端不托管可恢复私钥/口令”。对称加密若要每日无人值守执行，服务端必然持久化加密密钥/派生密钥，一旦服务端失陷历史快照即全部明文暴露，违背零信任备份假设。
  4. **Space 级同步加密约束悬空**：`§1.2 (L29)` 宣称“高敏空间可强制要求客户端加密或仅允许本地备份”，但全篇数据模型及 `Space.egress_policy` 均无对应字段和运行时守卫。
- **最小修复方案**：
  1. 对齐 `PRD-05 §6.2.3`，将 `s3_compatible` 的 SSRF 防护设为**默认开启（Fail-Closed）**：阻断回环、链路本地、元数据与私网段，仅允许通过服务端环境变量 `BUDDE_SYNC_ALLOWED_CIDRS` 显式放行内网自托管对象存储，并在拨号期校验真实 IP 且禁止跨主机重定向。
  2. 要求 `local_fs` 驱动对目录树全部读写删操作采用根受限文件系统原语（如 POSIX `openat` + `O_NOFOLLOW` 或 Go `os.Root` 机制），彻底消除子路径符号链接 TOCTOU 逃逸；为服务端目录导入单设 `BUDDE_ALLOWED_LOCAL_IMPORT_ROOTS` 白名单且强制仅允许管理员会话 / `admin:storage` 调用。
  3. **收敛 v1 客户端加密方案**：移除自研二进制封装的 `aes_256_gcm` 模式，v1 客户端加密统一收敛至开放标准 **`age` 公钥模式**（服务端仅存 `age1...` 公钥，私钥离线保管），同时消除密码学矛盾与维护独立 CLI 解密器的额外负担。
  4. 若需保留“高敏空间同步限制”，必须在 `Space` 策略中显式定义 `sync_policy`（如 `allow_external_mirror: bool`、`require_encrypted_snapshot: bool`）并在创建/更新 `SyncTarget` 及同步运行时强校验；否则从 `§1.2` 删除该未落地描述。

---

### 3.2 中严重级别问题（Medium — 阻塞）

#### [M-01] 过度设计与写放大：`sibling_file_and_dir` 双布局模式与改写正文的双链策略得不偿失

- **章节与行号定位**：`§3.2.1 (L152–154)`、`§3.2.3 (L208–210)`
- **触发条件与后果**：
  1. `§3.2.1` 同时支持 `canonical_leaf_or_index` 与 `sibling_file_and_dir` 两种目录映射（但 Portable Bundle `§5.1` 仅支持前者），导致路径层级深度计算分裂、模式切换全量迁移逻辑复杂，缺乏明确业务刚需。
  2. `§3.2.3` 默认双链模式名为 `relative_markdown_with_ulid_comment`，实际却将映射放在 Frontmatter 的扁平数组 `outbound_links: [{ulid, label}]` 中（命名与实现不符）。更严重的是，该模式把正文 `[[ULID|标题]]` 改写为相对路径 `[标题](./child.md)`，导致任意热门父文档改名、移动或从叶子变为分支时，**所有引用它的文档正文全部需要重写并重新上传**，不仅违背 `PRD-01 §4.1` 重命名零改写原则，还会引发大面积同步写放大；且当正文存在多处相同显示文本或带 `#heading` 锚点的双链时，仅靠 Frontmatter 扁平列表无法无损反推精确对应关系。
- **最小修复方案**：
  1. v1 精简并锁定单一路径规范 `canonical_leaf_or_index`，移除 `sibling_file_and_dir`。
  2. 明确便携包（Portable Bundle）默认保留 `[[ULID|标题]]`（配合 `workspace.manifest.json` 无损往返）；若 Readable Mirror 启用相对链接可读转换，须正名为 `relative_markdown_readonly`，明确其为只读浏览友好输出，或在 `outbound_links` 中携带 `(occurrence_index, relative_target, ulid, heading_anchor)` 并声明回导以不可变 `ULID` 为准。

---

#### [M-02] 导入流水线 HTML Artifact 安全校验缺失、`.html` 目录识别空白及 `update_existing` 边界未闭合

- **章节与行号定位**：`§6.2 (L490)`、`§6.3 (L492–504)`、`§6.4 (L517)`、`§7.2.2 (L645)`
- **触发条件与后果**：
  1. 导入含 HTML Artifact 与 `_bundle/` 的包时，未强制复用 `PRD-02 §6.2–6.3` 的安全护栏（单包上限 `500` 文件、`150 MiB`、嵌套深度 `10`、大小写冲突拦截、Magic Bytes 真实类型嗅探），也未规定导入后的 `HtmlArtifactBundle.csp_profile` **强制锁定为 `strict_offline`**（防止导入清单静默提权开启 `allow_https_media`）。
  2. `§7.2.2` 响应示例对 `markdown_folder` 导入器返回了 `Reports/Q1-Chart.html` 的告警，但 `§6.3` 规格表根本未说明 `markdown_folder` 遇到 `.html` 文件时是创建为 `html_artifact`、作为附件下载还是跳过；同时 `§6.3` 中的 Callout 示例 `> [!info]` 并不在 `PRD-02 §3.2` 定义的标准 GFM Alert 列表（`NOTE/TIP/IMPORTANT/WARNING/CAUTION`）中。
  3. `§6.4` 的 `update_existing` 冲突策略未规定当目标 `ULID`/`source_id` 命中的既有节点满足以下任一边界条件时的行为：节点处于回收站（`deleted_at IS NOT NULL`）、节点归属其他 Space、节点类型与源包不一致（`markdown` vs `html_artifact`，违背 `PRD-01 §3.1` 创建后 `kind` 不可变约束）。
- **最小修复方案**：
  1. 在 `§6.2` 明确所有导入的 HTML Artifact 必须经过与上传接口完全一致的 `PRD-02` 归档与 MIME 校验，且默认强制 `csp_profile = "strict_offline"`。
  2. 在 `§6.3` 补充 `.html` 文件导入选项（默认作为单文件 `html_artifact` 经沙箱清洗或显式跳过）及 `info -> note` 等 Callout 标准化映射表。
  3. 在 `§6.4` 明确 `update_existing` 仅允许更新**同一 `target_space_id` 内未删除且 `node_kind` 相同**的既有节点；命中跨空间、回收站或类型不匹配时在 Dry-Run 中标为阻塞冲突或强制回退为新建新 `ULID`。

---

#### [M-03] 同步控制面缺口：无删除目标 API、缺 Per-Target 并发互斥租约、Outbox 存在无限膨胀风险

- **章节与行号定位**：`§2.5 (L114–117)`、`§4.2 (L306–312)`、`§7.1 (L560–575)`
- **触发条件与后果**：
  1. `§7.1` 列出了存储目标的增改查与测试接口，但**缺少 `DELETE /api/v1/storage/targets/{id}`**，未定义删除目标时如何中止在途 `SyncRun`、清理 `SyncRemoteState` / `SyncErrorLog` 以及明确“删除目标默认不删除远端外部存储已同步文件”。
  2. 未定义同一 `SyncTarget` 上“去抖同步任务、定时对账、手动对账、全量快照与快照 GC”之间的排他租约（Per-Target Execution Lease）；并发运行会导致旧任务晚提交覆盖较新的 `SyncRemoteState` 或 GC 误删在途上传对象。
  3. `§4.2` 声称暂停目标时不丢失 `SyncOutboxEvent`，但单张 Outbox 表若存在长期 `paused` 或 `auth_error` 的目标，其滞后消费水位将阻止表数据清理，导致数据库持续膨胀。
- **最小修复方案**：
  1. 补充 `DELETE /api/v1/storage/targets/{id}` 契约（中止在途任务、级联清除目标元数据、默认保留远端对象）。
  2. 规定基于 PostgreSQL 顾问锁或数据库租约表的 Per-Target 串行执行约束，支持抢占取消或排队去重。
  3. 为 `SyncOutboxEvent` 设定全局保留上限（例如保留 `7` 天或最近 `100,000` 条）；任何目标滞后超过保留水位后自动标记 `needs_full_reconcile = true`，恢复时跳过过期增量并直接执行一次完整对账追平。

---

#### [M-04] 里程碑切分与总体路线图（`PRD-00`）存在直接冲突

- **章节与行号定位**：`§9.2 (L705–712)` 对照 [`00-master-prd.md §6.1`](../../prd/00-master-prd.md#L422-L431)
- **触发条件与后果**：`PRD-00 §6.1` 将 `PRD-06` 的全部能力统一划归 **M4（零锁定同步与开放迁移）**；而 `PRD-06 §9.2` 却将其拆散前置到 M1（单 Space Zip 导出）、M2（完整 Portable Bundle + 通用导入 + 批次撤回）、M3（Storage SPI + Readable Mirror）、M4（Full Snapshot + 加密）。两份规范对 M1–M4 的交付门禁定义不一致，容易导致架构评审与迭代排期冲突（例如 M1 尚未交付 `PRD-03` 生命周期，却要求交付含便携包结构的导出）。
- **最小修复方案**：与 `PRD-00` 对齐统一里程碑口径——若维持 `PRD-00` 的 M4 集中交付方案，则 `PRD-06 §9.2` 仅在 M1–M3 标注“底层表与契约预留（`ULID` / `SHA-256` / `SyncOutboxEvent`）”，主体能力归属 M4；若确认分期前置交付，则同步修订 `PRD-00 §6.1` 路线图基线。

---

#### [M-05] 一键全量 Zip 导出缺乏并发配额、临时存储清理与 GC 锁定契约

- **章节与行号定位**：`§4.2 (L312)`、`§7.1 (L568–571)`
- **触发条件与后果**：`POST /api/v1/exports/bundle` 异步打包全部空间时，若用户或自动化脚本连续触发多次大体积导出，且未限定并发作业数与临时归档存储上限，极易耗尽宿主机磁盘或内存；此外，打包流式读取资产期间若未登记 `PRD-02` `R3` GC 锁定，正在被打包的资产可能被低频 GC 清除导致打包失败；临时下载链接也未声明须校验“调用方与任务发起者一致且仍具备对应空间权限”。
- **最小修复方案**：在 `§4.2` / `§7.1` 明确单实例导出任务并发上限（默认 `2`）、临时文件目录配额与失败/过期自动清理机制、打包期间接入 `PRD-02` `R3` GC 锁，以及下载端点强制二次鉴权与空间范围校验。

---

#### [M-06] 验收标准存在模糊量化项，且缺失关键安全负向用例与端到端整库恢复验证

- **章节与行号定位**：`§9.1 (L678–704)`
- **触发条件与后果**：
  1. AC-3“全部文档保存请求延迟不受同步影响”属于定性表述，无法编写自动化压测断言，且未验证 `401/403` 权限失效时 Fail-Fast 零重试风暴。
  2. AC-4 仅验证离线校验和一致性，未按 `PRD-00 AC-M4-02` 要求验证在全新空 PostgreSQL 与空存储实例上的端到端还原，也未覆盖密钥轮换后增量快照恢复与高版本 Schema 拦截（`EC-10`）。
  3. 整份验收清单缺少核心安全负向测试：S3 SSRF 阻断、`local_fs` 越界与子路径符号链接逃逸拦截、Zip Bomb / Zip Slip（`EC-07`）拦截，以及 `updated` 节点后续编辑后的批次撤回冲突保护。
- **最小修复方案**：将 AC-3 量化为“外部存储黑洞超时（`60s`）期间，主库文档保存 P95 延迟 `≤ 150ms` 且较基线增幅 `≤ 10%`；`403` 响应后自动重试次数为 `0`”；在 AC-4 补齐全新空实例端到端还原与密钥轮换测试；新增 AC-7 覆盖上述安全负向用例与撤回冲突用例。

---

### 3.3 低严重级别问题（Low — 建议完善）

#### [L-01] Portable Workspace Bundle v1.0 未显式声明包含范围与明确排除项

- **章节与行号定位**：`§5.1–5.4 (L315–459)`
- **触发条件与后果**：文档未显式说明 Portable Bundle 仅承载最新版本内容、递归树、去重资产与当前生命周期状态，**不包含**历史 `NodeRevision`、行内评论、公开分享链接、`ExternalPublication` 与 `McpToken`，且未提及 `Space.icon`、`Space.policy_preset` 与 `Node.icon` 是否纳入导出，易导致用户混淆便携包与全量快照的灾备边界。
- **最小修复方案**：在 `§5.1` 补充「导出范围与明确排除项」对比清单，并在 `_space.yaml` / YAML Frontmatter 中将 `icon`、`policy_preset` 作为可选字段补齐。

#### [L-02] 契约细节口径存在局部不一致（策略放行确认字段、错误码与示例时间）

- **章节与行号定位**：`§6.2 (L486)`、`§7.2.2 (L652)`、`§9.1 AC-6 (L703)`
- **触发条件与后果**：`§6.2` 允许在预检确认页勾选保留源包的 `allow_public_share = true`，但未定义提交请求中的显式确认字段（应与 `PRD-01 §2.3` 的 `confirm_policy_relaxation: true` 对齐）；`§9.1 AC-6` 的 `HTTP 400` 未给出标准结构化错误码；文档示例时间戳使用 `2026-03-28`，与其余 PRD 统一使用的 `2026-12-25` 略有出入。
- **最小修复方案**：在 `POST /api/v1/imports/commit` 中明确 `confirm_egress_policy_relaxation` 参数与 `ERR_IMPORT_DRY_RUN_REQUIRED` 错误码，并统一示例时间戳口径。

#### [L-03] `markdown_folder` 适配器中特定 Markdown 生态插件告警码颗粒度偏细

- **章节与行号定位**：`§6.3 (L492–504)`、`§7.2.2 (L638–643)`
- **触发条件与后果**：`UNSUPPORTED_DATAVIEW_BLOCK`、`UNSUPPORTED_CANVAS_FILE` 等枚举直接耦合具体社区插件名称，随着外部生态演化会造成核心枚举膨胀。
- **最小修复方案**：收敛为通用结构化告警码 `UNSUPPORTED_CODE_FENCE_DIALECT`（附 `dialect: "dataview"`）与 `SKIPPED_UNSUPPORTED_FILE`（附 `extension: ".canvas"`），提升 `L2` 核心规范的长期通用性。

---

## 4. 跨模块一致性核查表

| 核查维度 | 关联模块 | `PRD-06` 当前约定 | 关联模块权威约定 | 一致性判定 | 对应问题编号 |
| :--- | :--- | :--- | :--- | :---: | :---: |
| **不可变 `ULID` 与递归树** | `PRD-00` / `PRD-01` | 任意 Markdown / HTML Artifact 可承载子节点；无纯文件夹节点；Frontmatter 用 `ulid` / `node_type` | `Node.id`（`PRD-00 AC-M4-01` Frontmatter 写 `id: ULID`）；`PRD-01` 用 `kind`，`PRD-02/03` 用 `node_kind`；最大深度 `32` | **部分冲突** | `H-04`、`H-05` |
| **同级排序键 `sort_order`** | `PRD-01` | `integer`（示例 `100`、`200`） | `VARCHAR(64)` Base62 分数索引字符串（如 `"a0"`） | **直接冲突** | `H-05` |
| **节点修订号与乐观并发** | `PRD-00` / `PRD-01` / `PRD-04` | 同步读取 `node_revision` 防旧覆盖；导入撤回未检查 `updated` 节点的 `current_revision` | 所有写路径强制乐观锁校验，绝不允许静默覆盖（`REVISION_CONFLICT`） | **直接冲突** | `H-03` |
| **媒体相对路径与去重/GC** | `PRD-02` | `<space_slug>/assets/<xx>/<sha256>.<ext>` 深度重写；全库去重与全库引用计数归零 | `assets/<sha256_16>-<safe_filename>.<ext>` 零重写；Space 内 `UNIQUE (space_id, sha256)` 隔离去重；`R1–R4` 两阶段 GC | **直接冲突** | `H-02`、`H-05` |
| **HTML Artifact 沙箱与包校验** | `PRD-02` / `PRD-05` | 导入仅提示外链脚本受 CSP 拦截，未复用单包体积/文件数/大小写冲突/MIME 嗅探及锁定 `strict_offline` | 强制单包上限 `500` 文件 / `150 MiB`、防路径穿越、Magic Bytes 校验、默认 `strict_offline` 沙箱 CSP | **缺口** | `M-02` |
| **正交 `NodeLifecycle` 模型** | `PRD-03` / `PRD-00` | 全局 `lifecycle_schema` + 扁平 `stages`；字段为 `type_key/stage_key/priority/due_date` | Space 级隔离 `ItemType -> LifecycleStage`；字段为 `status (含 paused/done)`、`previous_*`、`review_*`、`is_pinned`；支持 `note_card` | **严重冲突** | `H-01` |
| **Space 出站策略与安全默认值** | `PRD-01` / `PRD-05` | 新建 Space 默认 `allow_public_share = false`；撤回含分享节点触发 `HTTP 410`；宣称支持高敏空间同步限制但无模型字段 | 统一 `egress_policy` 强守卫；无 `sync_policy` 字段；跨空间移出/删节点即时 `HTTP 410` | **部分冲突** | `H-04`、`H-06` |
| **外部 HTTP 端点 SSRF 防护** | `PRD-05` | `s3_compatible` 仅在“开启 SSRF 防护配置时”校验 | 默认 Fail-Closed 阻断私网/元数据 IP + 环境变量 CIDR 白名单 + 禁重定向 | **安全降级** | `H-06` |
| **MCP 权限边界** | `PRD-04` | MCP 默认禁止修改同步配置、读取凭据或绕过 Dry-Run 导入 | 控制面隔离，禁止 MCP 修改管理配置或读取凭据 | **一致** | — |
| **UI 收敛布局基线** | `PRD-00` / `PRD-01` | 复用 `26px` 底部状态栏与 `288px` 按需右侧面板及语义令牌，不打断 `40px` 标签页 | 对称 `42px` 双导轨 + `40px` 标签栏 + `248px` 树 + `38px` 顶栏 + `288px` 右侧面板 + `26px` 状态栏 | **一致** | — |
| **里程碑交付规划（M1–M4）** | `PRD-00` | 拆分前置至 M1/M2/M3/M4 | `PRD-06` 整体归属 M4 | **直接冲突** | `M-04` |

---

## 5. 过度设计精简与最小修订路线建议

为在消除全部高/中严重级别阻断项的同时避免实现膨胀，建议按以下顺序修订 `06-storage-sync-and-portability.md`：

1. **做减法（剥离高风险低收益复杂度）**：
   - 取消 v1 的 `sibling_file_and_dir` 第二套目录映射，全链路统一为 `canonical_leaf_or_index`（`M-01`）。
   - 取消 v1 自研二进制格式的 `aes_256_gcm` 客户端加密及独立解密工具，统一收敛为开放标准 `age` 公钥模式（`H-06`）。
   - 取消 `full_snapshot` 与 `selected_spaces` 的危险组合，全量快照强制限定 `all_spaces`（`H-02`）。
2. **修契约（恢复跨模块单一事实源）**：
   - 按 `PRD-03` 重写 `spaces[].lifecycle_schema`（`ItemType -> LifecycleStage`）与 `NodeLifecycle` 完整序列化字段（`H-01`）。
   - 与 `PRD-02`、`PRD-01` 统一相对媒体路径格式、Space 级去重/GC 边界、`sort_order` 分数索引类型及独立 `import_source_mappings` 表（`H-05`）。
   - 与 `PRD-00` 统一 M1–M4 里程碑归属（`M-04`）。
3. **补闭环（封堵数据损坏与安全逃逸面）**：
   - 全量快照引入加密密钥代际前缀、`R3` 作业锁 + 同快照视图资产清单、以及实例主密钥恢复选项（`H-02`）。
   - 一键批次撤回补齐 `updated` 节点修订号冲突检查、空间/生命周期依赖检查与 `RollingBack/RollbackFailed` 可重入状态（`H-03`）。
   - Readable Mirror 补齐跨空间移出清理、分支子树扇出、路径总长折叠护栏与回收站同步规则（`H-04`）。
   - 补齐 S3 默认 Fail-Closed SSRF 防护、`local_fs` 根受限防符号链接逃逸、`DELETE /storage/targets/{id}`、Per-Target 互斥租约、Outbox 截断降级与量化/负向验收门禁（`H-06`、`M-02`、`M-03`、`M-05`、`M-06`）。

---

## 二轮独立复核与放行结论（Round 2 Re-Verification）

> **复核对象**：[`06-storage-sync-and-portability.md`](../../prd/06-storage-sync-and-portability.md)（修订后全文共 799 行，已逐行通读核验）  
> **复核方式**：直接从磁盘读取修订稿全文，逐条核对一轮 6 高 / 6 中 / 3 低问题及 4 个蓝方证伪场景，并扫描开源纯净度与新引入回归风险  
> **最终放行结论**：**`APPROVED`（剩余高风险 `0` / 剩余中风险 `0` / 剩余低风险 `0`）**

### 1. 逐项关闭核验清单（Per-Item Disposition）

| 编号 | 原严重级别 | 复核状态 | 磁盘核验依据（修订后章节定位） |
| :--- | :---: | :---: | :--- |
| **H-01** | 高 | **已关闭** | `§1.2` 明确 `PRD-03` 为生命周期唯一权威源；`§5.4` 将 `lifecycle_schema` 下沉至 `spaces[].lifecycle_schema` 并嵌套为 `item_types[] -> stages[]`，补充 `spaces[].enabled_modules`；`§3.2.3`/`§5.2`/`§5.4` 完整对齐 `PRD-03 §2.2.1` 字段并支持 `note_card`；`§9.1 AC-5` 覆盖多空间同名 slug 往返验证 |
| **H-02** | 高 | **已关闭** | `§2.5`/`§3.1` 强制 `full_snapshot` 仅限 `all_spaces`（`HTTP 422 ERR_SNAPSHOT_REQUIRES_ALL_SPACES`）；`§3.3.1`–`§3.3.2` 引入 `plain/` 与 `age_<key_fingerprint_12>/` 加密代际前缀与跨代际两阶段安全 GC，且强制先取 Per-Target 租约与 `PRD-02 R3` 作业锁再开启 `REPEATABLE READ READ ONLY` + `pg_export_snapshot()` 统一快照视图；`§3.3.4` 补齐 `--master-key-file` 与 `--reset-encrypted-credentials` 恢复契约 |
| **H-03** | 高 | **已关闭** | `§6.1` 增补 `RollingBack` 与 `RollbackFailed` 状态；`§6.5.1` 明确分切片事务、`import_batch_items.item_status` 可重入检查点及 `idempotency_key` 全状态响应契约（`202`/`200`/`409`）；`§6.5.2` 将撤回预检扩展覆盖 4 类冲突（含 `updated` 节点 `current_revision > imported_revision`、新建 Space 外部节点、新增 `ItemType`/`LifecycleStage` 外部引用），`safe` 模式返回 `HTTP 409 ERR_ROLLBACK_CONFLICT`，`force_trash` 明确 `updated_conflict_policy` |
| **H-04** | 高 | **已关闭** | `§2.5`/`§3.2.1` 扩展 `SyncOutboxEvent.source_space_id` 并规定跨空间移动同事务写入源空间子树 `delete` 与目标空间子树 `upsert`；明确分支改名/移动与叶子↔分支转换全子树扇出及先增后删顺序；补齐软删/恢复、`archived`/`trashed` 与 `slug` 改名同步语义；`§3.2.2` 收紧单段至 `48` 字符/`120` 字节并新增 `200` 字符/`900` 字节总路径折叠护栏（`_deep/<id8>/`） |
| **H-05** | 高 | **已关闭** | `§3.2.3`/`§5.1`/`§5.3` 统一 `<space_slug>/assets/<sha256_16>-<safe_filename>.<ext>` 命名与 Space 内 `UNIQUE (target_space_id, sha256)` 去重；`§6.5.2` 撤回仅删本批次 `NodeAssetRef` 并交由 `PRD-02` 两阶段 GC（`R1–R4`）；`§2.5`/`§5.2`/`§5.4` 将 `sort_order` 改为 Base62 分数索引字符串、统一 `id`/`node_kind`/`current_revision`，并将 `source_id` 独立至 `L2` 表 `ImportSourceMapping` |
| **H-06** | 高 | **已关闭** | `§2.2` 将 `s3_compatible` SSRF 升级为默认 Fail-Closed（含 `BUDDE_SYNC_ALLOWED_CIDRS`、`DialContext` 拨号期 IP 复核、禁跨主机重定向与 `ERR_SYNC_ENDPOINT_FORBIDDEN` 脱敏）；`§2.3`/`§6.2` 明确 `local_fs` 根受限防符号链接 TOCTOU 及独立 `BUDDE_ALLOWED_LOCAL_IMPORT_ROOTS`（仅 `admin:storage`）；`§3.3.3` 移除自研 `aes_256_gcm` 收敛为 `age` 公钥模式；`§1.2`/`§7.1` 改为基于 `PRD-01` `strict_private` 预设执行 `confirm_strict_private_mirror: true` 显式确认 |
| **M-01** | 中 | **已关闭** | `§3.2.1` 移除 `sibling_file_and_dir` 统一锁定 `canonical_leaf_or_index`；`§3.2.3` 默认双链策略切换为 `raw_wikilink` 消除重命名写放大，可选只读转换正名为 `relative_markdown_readonly` 并携带完整 `outbound_links` 定位元组 |
| **M-02** | 中 | **已关闭** | `§6.2` 明确导入 HTML Artifact 复用 `PRD-02 §6.2–6.3` 安全护栏并强制锁定 `csp_profile = "strict_offline"`；`§6.3` 补充 `html_file_policy` 与 GFM Alert 对齐映射；`§6.4` 限定 `update_existing` 同空间、活跃态、同 `node_kind` 硬边界 |
| **M-03** | 中 | **已关闭** | `§7.1` 补齐 `DELETE /api/v1/storage/targets/{id}`；`§3.2.4`/`§3.3.1` 定义 Per-Target 数据库排他执行租约；`§2.5`/`§3.2.4` 设定 Outbox 保留上限（`7 天` / `100,000` 条）与 `needs_full_reconcile` 自动降级全量对账 |
| **M-04** | 中 | **已关闭** | `§9.2` 与 `PRD-00 §6.1` 对齐：`M1–M3` 仅保留跨模块底层契约预留，主体能力归属 `M4a` / `M4b` |
| **M-05** | 中 | **已关闭** | `§4.2`/`§7.1` 补充单实例导出并发上限（默认 `2`，`HTTP 429 ERR_EXPORT_CONCURRENCY_LIMIT`）、`10 GiB` 暂存配额与自动清理、`R3` GC 锁及 `/download` 二次鉴权 |
| **M-06** | 中 | **已关闭** | `§9.1` 量化 AC-3（`60s` 黑洞超时保存 P95 `≤ 150ms`、增幅 `≤ 10%`、`403` 自动重试 `0` 次），增强 AC-4（空库空存储端到端还原、K1→K2 密钥轮换、`--reset-encrypted-credentials`、高版本拦截），新增 AC-7 覆盖 SSRF、符号链接逃逸、恶意归档/CSP 锁定与撤回冲突保护 |
| **L-01** | 低 | **已关闭** | `§5.1` 新增 Portable Bundle 与 Full Snapshot 包含/排除边界对照表，补齐 `icon` 与 `policy_preset` 字段 |
| **L-02** | 低 | **已关闭** | `§6.2`/`§6.4`/`§7.1` 明确 `confirm_egress_policy_relaxation` 与 `ERR_IMPORT_DRY_RUN_REQUIRED`，全文示例时间统一至 `2026-12-25` |
| **L-03** | 低 | **已关闭** | `§6.3`/`§7.2.2` 收敛为通用结构化告警码 `UNSUPPORTED_CODE_FENCE_DIALECT` 与 `SKIPPED_UNSUPPORTED_FILE` |

### 2. 回归与开源纯净度复核结论

- **4 个蓝方证伪场景复核**：加密密钥轮换 CAS 静默报废、并发编辑后一键撤回静默覆盖、跨空间迁移明文残留与 32 层中文路径溢出、多空间便携包生命周期与媒体路径冲突均已在修订稿中从数据模型、状态机与验收门禁三个层面彻底闭合。
- **残留与纯净度扫描**：修订后 `PRD-06` 全文扫描确认无任何私有环境或禁用标识泄漏，且一轮被移除的旧设计枚举（`aes_256_gcm`、`sibling_file_and_dir`、`relative_markdown_with_ulid_comment`、`type_key`、`stage_key` 等）残留数为 `0`，未引入新的跨模块矛盾。
- **跨文档提示（非 `PRD-06` 阻塞项）**：`PRD-06` 已以 `PRD-03` 作为生命周期序列化单一事实源完成对齐；建议总纲维护阶段同步将 `PRD-00 §3.2–3.3` 中的历史示例字段与 `PRD-03` 统一。
- **最终门禁判定**：**`APPROVED`**（`remaining_high = 0`，`remaining_medium = 0`），准予进入后续技术规格与实施阶段。
