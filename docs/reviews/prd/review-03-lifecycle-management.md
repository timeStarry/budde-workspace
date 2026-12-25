# 独立红蓝对抗评审报告：板块三（`03-lifecycle-management.md`）

| 评审属性 | 内容 |
| :--- | :--- |
| **被审文档** | [`docs/prd/03-lifecycle-management.md`](../../prd/03-lifecycle-management.md)（714 行） |
| **交叉核验基线** | [`00-master-prd.md`](../../prd/00-master-prd.md)、[`01-workspace-and-node-core.md`](../../prd/01-workspace-and-node-core.md)、[`02-dual-mode-editor-and-artifacts.md`](../../prd/02-dual-mode-editor-and-artifacts.md)、[`04-ai-native-and-mcp.md`](../../prd/04-ai-native-and-mcp.md)、[`05-sharing-and-external-publishing.md`](../../prd/05-sharing-and-external-publishing.md)、[`06-storage-sync-and-portability.md`](../../prd/06-storage-sync-and-portability.md) |
| **评审视角** | 独立红蓝对抗（蓝方证伪）+ 六维架构与产品审计 |
| **评审结论** | **`CHANGES_REQUESTED`（不予通过，存在跨模块契约撕裂与状态机闭合缺陷，须修订后复审）** |

---

## 1. 评审结论与严重级别统计

### 1.1 严重级别统计

| 严重级别 | 数量 | 编号清单 | 阻塞性质 |
| :--- | :---: | :--- | :--- |
| **高（High）** | **5** | `H-01`、`H-02`、`H-03`、`H-04`、`H-05` | **强制阻塞**：跨模块数据模型与协议契约不兼容、违反 `L0` 不可变节点约束、跨空间子树迁移漏洞、数据库约束自相矛盾与安全边界越权 |
| **中（Medium）** | **5** | `M-01`、`M-02`、`M-03`、`M-04`、`M-05` | **阻塞定稿**：空间归档只读态缺口、收敛布局基线冲突、自动保存引发乐观锁冲突放大、批量契约缺口与锁放大、定量/负向验收标准缺失 |
| **低（Low）** | **1** | `L-01` | **建议优化**：首现英文术语格式、HTTP `DELETE` 请求体兼容性、色板令牌命名对齐 |

### 1.2 六维审计总评

| 审计维度 | 评级 | 核心结论（区分已核实事实） |
| :--- | :---: | :--- |
| **1. 状态机与边界闭合** | **不通过** | 已核实：单节点常规迁移与阶段删除迁移设计较扎实，但存在 4 处可击穿路径——纯文档父节点携已纳入子文档跨空间移动漏检、池中预选类型条目归档触发字段约束矛盾、批量归档撤销缺少持久化模型与配置迁移竞态防护、归档空间只读态下复盘提醒未冻结。 |
| **2. 过度设计与关键缺失** | **需收敛** | 已核实：在 `L0` `Node` 层硬增 `note_card` 第三种形态并设计 500 字符自动升格属于侵入式过度设计；阶段/类型迁移逐条写审计日志易放大事务持锁时间；同时缺失池批量分诊 API、批量上限、`idempotency_key` 与 `child_count` 精确口径。 |
| **3. 左移（Shift Left）`L0–L2` 纯净度** | **通过** | 已核实：经全文检索与逐段核对，文档 `100%` 保持通用开源产品语义，无任何私有宿主环境、个人域名、专有外部笔记格式或特定部署拓扑泄露；默认模板（`research-writing`、`project-build`、`task-followup`）领域中立。 |
| **4. 跨模块契约一致性** | **不通过** | 已核实：本模块与 `PRD-00/01/02/04/06` 存在大面积结构性断层，覆盖 `NodeLifecycle` 字段集、`Node.kind` 枚举集合、空间开关字段与错误码、MCP 工具集与权限模型、`workspace.manifest.json` 序列化结构以及桌面端布局归属。 |
| **5. 安全与威胁模型** | **不通过** | 已核实：公开分享网关零泄露与 `egress_policy` 隔离口径与 `PRD-05` 一致；但在 MCP 侧引入 `space:admin` 令牌执行空间结构删除与批量归档，突破 `PRD-04` 控制面隔离原则；且用 `space:write` 替代独立 `lifecycle` 能力，造成权限越界。 |
| **6. 可验证验收标准** | **需补齐** | 已核实：既有 AC-1 至 AC-8 表达具体、无空泛措辞，但缺少大规模数据查询与原子迁移的定量性能门槛、并发冲突（`409`）实测用例、跨空间子树迁移验证以及 MCP 越权拦截负向测试。 |

---

## 2. 蓝方证伪场景（Adversarial Counter-Examples）

以下 4 个具体场景均严格依据现行 PRD 文本构造，可直接击穿当前草案的数据不变量、事务闭合性或安全边界。

### 证伪场景 1：纯文档父节点携“已纳入推进子文档”跨空间移动，击穿 `INV-LC-01`

- **前置状态**：
  - 空间 `S1` 与空间 `S2` 均开启生命周期，且各自拥有独立的 `ItemType` 与 `LifecycleStage`。
  - 节点 `A` 为 `S1` 中的纯 `markdown` 文档（无 `NodeLifecycle`）；其子节点 `B` 显式纳入了推进（`PRD-03` §4.3.2 明确允许），绑定 `S1` 的 `item_type_id = T_S1`、`stage_id = ST_S1`；其另一子节点 `C` 曾纳入推进后被移入回收站（`deleted_at IS NOT NULL`，仍保留 `T_S1`）。
- **攻击/触发路径**：
  1. 用户在 `248px` 文档树中将纯文档 `A` 跨空间移动至 `S2`。
  2. `PRD-03` §4.3.5（L339-L342）仅针对“将**已纳入节点**跨 `Space` 移动”弹出确认框，纯文档 `A` 不触发该交互；与此同时，`PRD-01` §3.5.2（L244）规定：“若目标空间 `enabled_modules.lifecycle == true`，保留子树节点的 `NodeLifecycle` 记录”。
  3. 事务原子更新整棵子树（`A`、`B`、`C`）的 `space_id = S2`。
- **失效后果**：
  - 若 PostgreSQL 已按 `INV-LC-01` 建立 `(space_id, item_type_id)` 复合外键，整次跨空间移动事务因 `B`/`C` 仍引用 `T_S1` 直接崩溃回滚，用户无法移动纯文档 `A` 且界面无任何修复入口；
  - 若未建立硬复合外键，数据库立刻产生跨空间脏引用，`S2` 看板与阶段删除迁移全部损坏。

### 证伪场景 2：池中预选类型条目归档触发数据库约束冲突，且“批量归档撤销”在阶段删除后崩溃

- **路径 2A（数据库约束自相矛盾）**：
  1. 用户通过快速捕获（`Enter` 入池）创建条目 `N1`，折叠区预选了 `item_type_id = T1`（`PRD-03` §5.2.1 L363 明确允许），此时 `status = 'pool'`、`item_type_id = T1`、`stage_id = null`。
  2. 用户在池视图直接点击 `归档`（§3.2 L258），执行 `pool -> archived`：`status` 变为 `'archived'`、`previous_status = 'pool'`、`previous_stage_id = null`，而 `item_type_id` 仍为 `T1`、`stage_id` 仍为 `null`。
  3. 此时违背 §2.2.1（L143）的字段规则：“当 `item_type_id` 非空且 `status != 'pool'` 时 `stage_id` **必填**”，合法业务流转在数据层直接报错失败。
- **路径 2B（批量归档撤销竞态与模型缺失）**：
  1. 用户点击 `批量归档已完成 (5)`，系统返回 `batch_id = B1`（§5.4.3 L427、§8.1 L541），但第 2 章实体模型中并无存储 `batch_id` 或批次快照的数据表/字段。
  2. 随后另一标签页删除了其中 2 条记录原属的阶段 `ST_OLD`，事务将其 `previous_stage_id` 原子迁移至 `ST_NEW`。
  3. 用户点击提示条中的 `撤销本次归档`（`POST /lifecycle/batches/B1/undo`）。草案未定义配置迁移是否递增 `NodeLifecycle.revision`：若未递增且撤销回放旧快照，将向 `stage_id` 写入已删除的 `ST_OLD` 触发外键报错；若递增，则文档未定义迁移与撤销的交互契约，且撤销接口缺少时效窗口与 `Space.lifecycle_enabled` 守卫。

### 证伪场景 3：`note_card` 移除推进属性后沦为 `L0` 幽灵节点，且自动升格与三端契约冲突

- **触发路径**：
  1. 用户通过 `⌥⇧N` + `Enter` 快速捕获一条仅标题的想法，按 `PRD-03` §5.2.1 创建 `Node(node_kind = 'note_card')` + `NodeLifecycle(status = 'pool')`。
  2. 用户评估后在池视图选择 `移除推进属性`（§5.2.2 L371），意在将其作为普通纯文档保留。
  3. 系统仅删除 `NodeLifecycle` 行，节点本身保留 `node_kind = 'note_card'`。
- **失效后果**：
  1. 该节点已不属于生命周期（四大视图不可见），但在 `PRD-03` §5.1（L355）中 `note_card` 被隔离在树底部 `推进捕获（未展开）` 分组；同时 `PRD-01` §3.1（L167）声明 `Node.kind` 仅允许 `markdown | html_artifact` 且**创建后不可变**，`PRD-02`、`PRD-04` 与 `PRD-06` 均无 `note_card` 编辑器、搜索过滤或导出规范。
  2. 该纯文档变成既非标准 `markdown` 又无生命周期的幽灵对象，直接击穿“无损回归纯文档”与“零锁定可读镜像导出”两大核心不变量。

### 证伪场景 4：提示注入或宽权限 MCP 令牌凭 `space:write` / `space:admin` 击穿权限与控制面隔离

- **触发路径**：
  1. 某外部编程智能体（Agent）仅获授某空间的文档编辑能力（`PRD-04` 的 `read` + `write`，未授予 `lifecycle`），按 `PRD-03` §8.2（L593）“受控写入工具需 `space:write` 权限”，该智能体可直接调用 `lifecycle_transition` 篡改项目推进状态与复盘时钟。
  2. 更严重的是，`PRD-03` §8.2（L594）允许显式授予 `space:admin` 的 MCP 令牌执行 `DELETE` 类型/阶段原子迁移与 `batch_archive_done`。当外部智能体在读取包含恶意提示注入文本的剪藏文档后，调用 `DELETE /lifecycle/types/{id}` 并传入 `strategy = "detach_lifecycle"`，单次工具调用即可永久清空该空间内全部节点的 `NodeLifecycle` 推进状态与阶段定义，直接击穿 `PRD-04` §1.2.2（L114）确立的“MCP 令牌严禁操作空间控制面”安全红线。

---

## 3. 问题清单（按严重级别分级）

### 高严重级别（High — 阻塞定稿）

#### `[H-01]` 跨模块核心领域模型全面分裂（`PRD-03` 与 `PRD-00`/`04`/`06` 无法对齐）

- **章节定位**：`03-lifecycle-management.md` §2.1–2.2（L45-L196）、§8.3（L604）；对比 `00-master-prd.md` §3.1–3.3（L135-L236）、`04-ai-native-and-mcp.md` §2.3/2.5（L321-L331, L476-L497）、`06-storage-sync-and-portability.md` §3.2.3/5.2/5.4（L195-L202, L365, L423-L445）。
- **触发条件与后果**：
  - `PRD-03` 采用“独立 `ItemType` 表 + 从属 `LifecycleStage` 表 + `NodeLifecycle(status: pool|active|paused|done|archived, is_pinned, review_mode, next_review_due_at)`”，不含 `priority`、`due_date`/`target_date`、`tags`；
  - `PRD-00` 定义 `Space.lifecycle_schema` + `NodeLifecycle(lane: pool|active|archive, stage, priority, tags, target_date)`；
  - `PRD-04` 的 MCP 工具仅读写 `stage`、`priority`、`due_date`、`tags`、`lifecycle_version`，无 `item_type_id`、`stage_id`、`status`、`review_mode`；
  - `PRD-06` 的 `workspace.manifest.json` 将 `node_types` 与 `stages` 扁平分离（阶段不归属类型），序列化字段为 `type_key`/`stage_key`/`priority`/`due_date`，缺失 `previous_status`、`previous_stage_id`、`is_pinned` 与全部复盘字段；且 `PRD-06` 在 Readable Mirror Frontmatter 使用 `lifecycle:` 键名，而 `PRD-03` L604 写作 `budde_lifecycle` 命名空间。
  - 若直接进入研发，数据库 Schema、MCP 工具与便携包导入导出三方完全不兼容，`AC-8.2`（无损往返）与 `M2` 里程碑无法交付。
- **最小修复方案**：
  1. 在架构层面明确裁决单一权威数据模型（推荐以 `PRD-03` 的关系型 `ItemType` + 类型专属 `LifecycleStage` + `NodeLifecycle` 为单一事实来源，并明确是否保留可选 `priority` / `due_date` 扩展位）；
  2. 在 `PRD-03` 中补充与 `PRD-06` 对齐的规范化 `workspace.manifest.json` 片段（`item_types[]` 内嵌 `stages[]`，`lifecycles[]` 完整涵盖 `status`、`previous_status`、`previous_stage_slug`、`is_pinned`、`review_mode`、`review_days_override`、`last_reviewed_at`）；
  3. 同步发起对 `PRD-00`、`PRD-04`、`PRD-06` 的对齐修订，统一字段名、枚举值与 Frontmatter 键名（统一使用 `lifecycle:`，且纯文档严禁输出）。

#### `[H-02]` 侵入 `L0` 节点内核新增可变 `note_card` 类型，违反文档优先与 `Node.kind` 不可变约束

- **章节定位**：`03-lifecycle-management.md` §1.2（L29）、§2.1（L71）、§4.1–4.2（L311-L330）、§5.1（L355）、`EC-10`（L619）；对比 `00-master-prd.md` §3.2（L189）、`01-workspace-and-node-core.md` §1.2（L40）与 §3.1（L167）、`02-dual-mode-editor-and-artifacts.md` §2.1（L39）。
- **触发条件与后果**：
  - `PRD-00/01/02/04/06` 一致规定 `Node` 仅有两种创建后不可变的形态：`markdown` 与 `html_artifact`（注：各模块字段命名也未统一，`PRD-00/01` 为 `kind`，`PRD-02/03` 为 `node_kind`，`PRD-04/06` 为 `node_type`）。
  - `PRD-03` 强行引入第三种 `note_card` 并在运行期原地 `UPDATE` 为 `markdown`：一方面破坏 `L0` 零侵入原则，导致编辑器、全文索引、MCP 与 Readable Mirror 全部需要为 `L1` 概念打补丁；另一方面当 `note_card` 被执行“移除推进属性”后，产生无法被其他模块识别的悬空幽灵节点（见证伪场景 3）；此外“正文超 500 字符自动升格”在 `1500ms` 自动保存期间会引入无必要的形态跳变与乐观锁耦合。
- **最小修复方案**：
  1. 移除 `Node` 上的 `note_card` 枚举值，统一对齐 `L0` 仅保留不可变的 `markdown | html_artifact`（并统一字段名为 `kind` 或在总纲锁定唯一字段名）；
  2. 快速捕获创建的条目在 `L0` 层直接就是标准 `markdown` 节点（仅含标题与可选短备忘）；将“轻量卡片展示形态”下沉为 `NodeLifecycle` 自身的可选展示属性（例如 `entry_presentation: 'card' | 'expanded'`，或在树中按 `status = 'pool' AND body_length == 0 AND !has_children` 折叠收纳）；
  3. 当用户点击“展开为完整文档”、创建子文档或主动拖入主文档树时仅切换 `NodeLifecycle.entry_presentation = 'expanded'`，彻底避免改写 `L0` 节点类型，且移除推进属性后天然是 100% 标准纯 Markdown 文档。

#### `[H-03]` 跨空间移动子树时的生命周期孤立漏检与 `PRD-01` 事务契约直接冲突

- **章节定位**：`03-lifecycle-management.md` §2.3 `INV-LC-01`（L202）、§4.3.5（L339-L342）；对比 `01-workspace-and-node-core.md` §3.5.2（L241-L246）。
- **触发条件与后果**：
  - `PRD-03` §4.3.5 仅处理“被移动节点自身已纳入推进”的单节点情形，遗漏了“移动纯文档父节点，但其活跃后代或随迁回收站后代节点挂载了源空间 `NodeLifecycle`”的子树场景，也未明确跨空间移动 `archived` 态节点时 `previous_stage_id` 的重映射规则；
  - `PRD-01` §3.5.2（L244）却要求目标空间开启生命周期时“保留子树节点的 `NodeLifecycle` 记录”，与 `PRD-03` 跨空间严格隔离不变量 `INV-LC-01` 迎面相撞，直接触发外键失败或跨空间脏引用（见证伪场景 1）；
  - 当目标空间 `lifecycle_enabled = false` 时，若按 `PRD-01` 原样保留原空间 `item_type_id`/`stage_id` 仅隐藏，同样违反 `INV-LC-01`。
- **最小修复方案**：
  1. 在 `PRD-03` §4.3.5 明确定义**整子树跨空间生命周期迁移契约**：跨空间移动预检必须递归扫描目标节点及其全部活跃与随迁回收站后代中的 `NodeLifecycle` 记录（汇总受影响节点数与涉及的原 `ItemType` 清单）；
  2. 当子树包含 `>= 1` 条 `NodeLifecycle` 且目标空间关闭生命周期时，只允许“整树移除推进属性（`detach_lifecycle`）”或“统一退回无类型池并保留隐藏（`demote_to_pool`，清除源空间 `item_type_id`/`stage_id`/`previous_stage_id`）”二选一；
  3. 当目标空间开启生命周期时，支持整树选择 `detach_lifecycle`、`demote_to_pool` 或按原 `ItemType` 映射至目标空间类型+默认阶段（对 `archived` 节点同步重映射 `item_type_id` 与 `previous_stage_id` 并保持 `archived` 态）；
  4. 同步修订 `PRD-01` §3.5.2（L244），将跨空间移动的出站降级预检与生命周期子树迁移预检合并进同一 Pre-flight 响应与单事务提交。

#### `[H-04]` 归档态字段约束自相矛盾，且“批量归档撤销”缺少底层模型与并发安全闭合

- **章节定位**：`03-lifecycle-management.md` §2.2.1（L142-L145）、§2.3 `INV-LC-02/03/04`（L203-L205）、§3.2（L258, L266-L268）、§5.4.3（L426-L427）、§6.3（L466）、§8.1（L541-L542）。
- **触发条件与后果**：
  1. §2.2.1（L143）要求 `item_type_id` 非空且 `status != 'pool'` 时 `stage_id` 必填，导致“在池中已预选 `item_type_id` 但无 `stage_id` 的条目”执行 `pool -> archived` 时直接触发约束报错（见证伪场景 2A）；
  2. §3.2（L266）归档时未明确 `stage_id` 是否清零，而 §6.3（L466）引用检查同时返回 `archived_current` 与 `archived_previous`，造成同一条归档记录的阶段引用语义模糊及统计重复计数风险；
  3. §5.4.3 与 §8.1 声明支持按 `batch_id` 撤销批量归档（`POST /lifecycle/batches/{batch_id}/undo`），但第 2 章实体模型未定义 `batch_id` 字段或批次持久化结构，也未规定 `config_migrated` 阶段删除迁移是否递增 `NodeLifecycle.revision`、撤销是否有有效期限制以及空间开关关闭时的拦截规则（见证伪场景 2B）。
- **最小修复方案**：
  1. 严格收口 `archived` 态不变量：进入 `archived` 时**始终将 `stage_id` 置为 `null`**，仅由 `previous_status` 与 `previous_stage_id` 保存归档前快照；将 `INV-LC-03` 与 §2.2.1 统一修正为：`status IN ('active','paused','done')` 时 `item_type_id` 与 `stage_id` 必填，`status = 'pool'` 时 `stage_id` 为空，`status = 'archived'` 时 `stage_id` 为空、若 `previous_status IN ('active','paused','done')` 则 `item_type_id` 与 `previous_stage_id` 必填、若 `previous_status = 'pool'` 则 `previous_stage_id` 必须为 `null`；删除 §6.3 冗余的 `archived_current` 计数；
  2. 明确 `LifecycleEvent` 增加可选 `batch_id (ULID)` 字段（或在 `NodeLifecycle` / 专用短生命周期批次表中记录 `last_batch_id` 与 `archived_version`），规定配置迁移同步递增 `lifecycle_version`；`undo` 接口限定有效期（如 `24h`）、校验 `Space.lifecycle_enabled`、且仅对仍处于 `archived` 且版本未变化（`current_version == batch_target_version`）的记录复用原子恢复逻辑，已发生阶段迁移或人工修改的记录跳过并返回 `skipped_ids` 与跳过原因。

#### `[H-05]` MCP 权限边界越权（`space:admin` 与 `space:write` 绕过）及模块开关/工具契约跨文档失配

- **章节定位**：`03-lifecycle-management.md` §1.2.3（L33-L37）、§8.2（L589-L595）；对比 `00-master-prd.md` §4.5（L288-L299）、`01-workspace-and-node-core.md` §2.4（L125-L128）、`04-ai-native-and-mcp.md` §1.2.2（L104-L115）与 §2.2/2.5（L199-L205, L476-L497）。
- **触发条件与后果**：
  1. **安全越权**：`PRD-03` L594 允许授予 `space:admin` 的 MCP 令牌删除 `ItemType`/`LifecycleStage` 与批量归档，直接违背 `PRD-04` L114“控制面操作严格限定于人类已认证 Web 会话、无 `space:admin` 令牌能力”的安全边界（见证伪场景 4）；同时 L593 允许凭 `space:write` 执行生命周期写操作，绕过了 `PRD-04` 专门隔离的 `lifecycle` 能力授权；
  2. **只读漏控**：`PRD-03` L36 仅声明 `Space.lifecycle_enabled = false` 时阻断“写入请求”，未定义 `GET /lifecycle/items` 及 MCP 只读工具在开关关闭时的行为（与 `PRD-01` L127 明确拒绝查询冲突）；
  3. **多端契约漂移**：开关字段（`Space.lifecycle_enabled` vs `Space.enabled_modules.lifecycle`）、错误码（`403 LIFECYCLE_DISABLED_IN_SPACE` vs `409 ERR_SPACE_MODULE_DISABLED`）、MCP 工具清单（`PRD-03` 的 6 个 `lifecycle_*` 工具 vs `PRD-04` 的 `list_lifecycle_items` / `capture_idea` / `update_lifecycle`）均无法对接。
- **最小修复方案**：
  1. 删除 `space:admin` MCP 令牌例外：`ItemType` / `LifecycleStage` 的增删与原子迁移严格限定于人类 Web 控制台会话；
  2. 对齐 `PRD-04` 空间能力矩阵：只读生命周期工具需 `read`，状态流转与复盘需 `read` + `lifecycle`，快速捕获新建节点需 `write` + `lifecycle`，禁止纯 `write` 令牌操作生命周期；
  3. 明确空间开关关闭时读写接口与 MCP 工具统一拦截（推荐统一字段 `Space.enabled_modules.lifecycle`、统一错误码 `403 ERR_SPACE_MODULE_DISABLED` 并注册至 `PRD-00` §4.5）；
  4. 将 `PRD-03` §8.2 与 `PRD-04` §2.5 的 MCP 工具名称、参数和错误码合并为唯一规范（保留细粒度的 `lifecycle_get_config` 与 `lifecycle_review_checkin` 时须同步补入 `PRD-04`）。

---

### 中严重级别（Medium — 需在定稿前补齐）

#### `[M-01]` 归档空间（`Space.status = 'archived'`）只读冻结守卫与待复盘告警缺失

- **章节定位**：`03-lifecycle-management.md` §3.2（L255-L269）、§3.4（L285-L303）、§8.1（L533-L547）；对比 `01-workspace-and-node-core.md` §2.5（L137-L139）。
- **触发条件与后果**：`PRD-01` 规定归档空间进入只读冻结态并禁止所有写操作（返回 `403 ERR_SPACE_ARCHIVED_READONLY`）。`PRD-03` 所有生命周期写入口仅检查 `lifecycle_enabled = true` 与节点未软删除，未检查 `Space.status == 'active'`；且未规定归档空间内 `active` 条目停止触发 `needs_review`，否则只读归档空间将持续出现无法点击“已复盘”消除的僵尸超期告警。
- **最小修复方案**：在所有生命周期写接口前置守卫补加 `Space.status == 'active'` 校验（否则返回 `403 ERR_SPACE_ARCHIVED_READONLY`）；在 `needs_review` 判定与聚合查询中显式排除 `Space.status != 'active'` 的空间。

#### `[M-02]` 桌面收敛布局基线冲突（`34px` 双顶栏叠加与 `42px` 左导轨入口分裂）

- **章节定位**：`03-lifecycle-management.md` §5.1（L350-L355）、§7.1–7.2（L500-L529）；对比 `00-master-prd.md` §5.2（L313-L343）、`02-dual-mode-editor-and-artifacts.md` §4.3（L165-L168）。
- **触发条件与后果**：
  - `PRD-00` §5.2 将可选生命周期属性放在按需展开的 `288px` 右侧检视面板，`PRD-02` §4.3 明确规定 `38px` 紧凑文档栏“不叠双层工具栏”且仅在左区展示极简状态胶囊；`PRD-03` §7 在 `38px` 顶栏下方固定叠加一层 `34px` 水平属性栏，导致 `40px + 38px + 34px + 26px = 138px` 固定垂直开销，直接违背 `PRD-02` 的单层工具栏约束；
  - `PRD-00` 示意图将 `Pool`、`Active`、`Board` 拆分为 3 个左侧 `42px` 导轨图标，而 `PRD-03` §5.1 收敛为 1 个生命周期入口图标 + 工作台内 4 视图分段切换。
- **最小修复方案**：统一三份文档的布局基线——保留 `PRD-03` 在 `42px` 左导轨使用单入口图标（保持导轨克制并回写 `PRD-00`）；同时对文档内 `34px` 属性条做出明确架构取舍：要么遵循 `PRD-02` 将日常类型/阶段/待复盘提示收敛为 `38px` 顶栏中的紧凑胶囊、详细设置放 `288px` 右侧面板；若确认保留 `34px` 独立单行属性条（仅对已纳入推进文档渲染），须同步修订 `PRD-00` 与 `PRD-02` 解除冲突并明确支持一键折叠。

#### `[M-03]` 乐观锁版本字段与文档 `revision` 重名，且自动保存刷新复盘时间引发高频 `409` 竞态

- **章节定位**：`03-lifecycle-management.md` §2.2.1（L155）、§3.3.1（L278）、§8.1（L538-L540）；对比 `02-dual-mode-editor-and-artifacts.md` §4.4（L175）与 `04-ai-native-and-mcp.md` §2.5（L491）。
- **触发条件与后果**：
  - `NodeLifecycle.revision`（请求参数 `expected_revision`）与 `Node.current_revision` 命名冲突，极易在前端缓存与 MCP 客户端中误传文档修订号；
  - §3.3.1（L278）要求每次文档“实质正文修订”自动刷新 `last_reviewed_at` 与 `next_review_due_at`，但未量化“实质变更”定义；在 `PRD-02` 每 `1500ms–10s` 触发自动保存（Autosave）的写作过程中，若每次正文保存都更新 `NodeLifecycle` 并递增其版本号，用户在编辑同时切换阶段、置顶或由 MCP 更新状态将频繁触发无意义的 `409 REVISION_CONFLICT`。
- **最小修复方案**：
  1. 将生命周期乐观锁字段与参数统一重命名为 `lifecycle_version` / `expected_lifecycle_version`（对齐 `PRD-04`）；
  2. 明确“正文实质变更”的确定性判定标准：`Node.content_hash` 较上一版本发生变化；
  3. 规定自动由正文修订触发的 `last_reviewed_at` 刷新采用节流条件原子更新（例如仅当 `needs_review == true` 或距上次 `last_reviewed_at >= 5 min` 时写入），且**仅更新时间戳、不递增 `lifecycle_version`**，避免打断显式状态流转乐观锁。

#### `[M-04]` API 契约缺漏、批量幂等/上限缺失、事务锁放大与 `child_count` 口径二义

- **章节定位**：`03-lifecycle-management.md` §3.4（L296）、§4.3.3（L336）、§5.2.2（L373）、§6.3（L473-L490）、§8.1（L533-L547）。
- **触发条件与后果**：
  1. §5.2.2（L373）定义了池视图的“批量投入推进 / 批量归档 / 批量移除推进属性”，但 §8.1 HTTP API 表中缺失对应的批量分诊接口；
  2. 所有生命周期写与批处理接口（`capture`、`batch-archive-done`、批量分诊）均缺少 `idempotency_key` 与单批最大条目数上限，网络超时重试易产生重复捕获节点或超大事务阻塞；
  3. §6.3 阶段/类型删除迁移要求在持有 `ItemType` 行锁的单事务内为每条受影响记录（含多年沉淀的归档记录）逐条写入 `LifecycleEvent`，当历史归档达数千条时易引发长事务与 WAL 写放大；
  4. §4.3.3（L336）对 `child_count` 表述为“直接/全部未删除子文档数量”，口径含糊；若实现为递归整树计数，在 `GET /lifecycle/items` 列表查询中容易诱发 N+1 递归查询退化。
- **最小修复方案**：
  1. 明确 `child_count` 统一定义为**直接未删除子文档数量**（与 `PRD-01` 树懒加载一致，单次 `GROUP BY parent_id` 即可高效聚合）；
  2. 在 §8.1 补全 `POST /lifecycle/batch-triage` 接口契约，为全部写入及批处理接口补充可选 `idempotency_key` 与单批硬上限（如 `<= 500` 条）；
  3. 将 `config_migrated` 优化为单条批量 `UPDATE` + 单条空间级配置迁移审计事件（记录 `from_id`、`to_id`、`migrated_count` 及变更摘要），避免长事务逐行插表。

#### `[M-05]` 验收标准缺失定量性能门槛、并发竞态验证与负向安全用例

- **章节定位**：`03-lifecycle-management.md` §9（L623-L712）。
- **触发条件与后果**：现有 AC-1 至 AC-8 仅覆盖了单会话功能主路径，缺少对以下高风险能力的量化验收门禁：（1）高条目规模下四大视图与待复盘查询的响应延迟基线；（2）`EC-02`（阶段删除前并发新增引用返回 `409 MIGRATION_REQUIRED`）与 `EC-04`（拖拽并发返回 `409 REVISION_CONFLICT`）的并发测试；（3）跨空间移动含已纳入子文档树的行为验收；（4）未授予 `lifecycle` 能力或尝试通过 MCP 删除阶段配置的 `403` 安全阻断验收。
- **最小修复方案**：在 §9 补充 4 条可自动化复现的定量与负向验收用例（例如：单空间 `2,000` 条生命周期记录下 `GET /lifecycle/items` 四视图 P95 `≤ 120ms`、`DELETE` 阶段原子迁移 `500` 条记录 P95 `≤ 500ms`；双并发事务精确触发 `409`；跨空间移动子树零孤立；无 `lifecycle` 权限或配置删除 MCP 调用 `100%` 返回 `403`）。

---

### 低严重级别（Low — 优化建议）

#### `[L-01]` 术语格式、HTTP `DELETE` 请求体兼容性与令牌命名细节不一致

- **章节定位**：`03-lifecycle-management.md` §1.2（L29-L30）、§2.2.2（L169）、§4.1（L322）、§6.2（L452）、§6.3（L472）、§8.1（L537, L545-L546）。
- **触发条件与后果**：
  - `ULID`、`GFM`、`ACID`、`WCAG AA` 等英文缩写首次出现时未标注「中文（English）」全称；
  - §8.1 中 `DELETE /lifecycle/stages/{stage_id}` 与 `DELETE /lifecycle/types/{type_id}` 依赖 HTTP `DELETE` 请求体传递 `expected_config_version` 与 `stage_mapping`（而同表 `DELETE /nodes/{node_id}/lifecycle` 又使用 Query/Header），部分标准 HTTP 代理或客户端库默认丢弃 `DELETE` Body，存在线上部署兼容性风险；
  - `color_token` 枚举（`blue`、`teal` 等）与 `PRD-06` 示例中的 `accent-blue`、`accent-purple` 命名风格未统一，且仓库根 `DESIGN.md` 尚未落盘，需在设计令牌定稿后对齐。
- **最小修复方案**：规范首现英文术语为「中文（English）」；将含迁移映射载荷的删除接口改为 `POST /lifecycle/stages/{stage_id}/delete`（或 `POST /lifecycle/types/{type_id}/delete`），并将单节点 `DELETE /nodes/{node_id}/lifecycle` 统一通过 `If-Match` 请求头传递 `expected_lifecycle_version`；与 `DESIGN.md` 统一语义色板令牌名称。

---

## 4. 跨模块一致性核查表

| 核查维度 | `PRD-03`（本文档） | 关联模块口径 | 一致性状态 | 对应问题 |
| :--- | :--- | :--- | :---: | :---: |
| **节点标识 `ULID` 与递归 `parent_id`** | 不可变 `ULID`，任意节点支持 `parent_id` 嵌套，子节点默认不继承生命周期 | `PRD-00/01/02/04/06` 完全一致 | **一致** | — |
| **节点形态枚举（`kind`）** | `node_kind`: `note_card \| markdown \| html_artifact`（可变升格） | `PRD-00/01`: `kind`（`markdown \| html_artifact`，创建后不可变）；`PRD-02`: `node_kind`；`PRD-04/06`: `node_type` | **严重冲突** | `H-02` |
| **`NodeLifecycle` 核心数据结构** | `status(5态)` + `ItemType` + 类型专属 `LifecycleStage` + `previous_*` + `review_*` + `is_pinned` | `PRD-00`: `lane(3态)/stage/priority/tags/target_date`；`PRD-04`: `stage/priority/due_date/tags`；`PRD-06`: 扁平 `node_types` + `stages` + `priority/due_date` | **严重冲突** | `H-01` |
| **生命周期版本号字段** | `revision` / `expected_revision`（与文档正文版本重名） | `PRD-04`: `lifecycle_version` / `expected_lifecycle_version` | **冲突** | `M-03` |
| **空间模块开关与关闭错误码** | `Space.lifecycle_enabled`；写请求返回 `403 LIFECYCLE_DISABLED_IN_SPACE`（读请求未定义） | `PRD-01`: `Space.enabled_modules.lifecycle`；查询返回 `409 ERR_SPACE_MODULE_DISABLED` | **冲突** | `H-05` |
| **跨空间移动子树联动** | 仅写已纳入单节点弹窗选择；未覆盖纯文档父节点下的已纳入后代 | `PRD-01` §3.5.2 写“目标空间开启时原样保留 `NodeLifecycle`”（直接破坏 `INV-LC-01`） | **严重冲突** | `H-03` |
| **归档空间只读态联动** | 未校验 `Space.status = 'archived'` | `PRD-01` §2.5 要求归档空间全面只读（`403 ERR_SPACE_ARCHIVED_READONLY`） | **缺失** | `M-01` |
| **MCP 工具名与令牌权限模型** | 6 个 `lifecycle_*` 工具；使用 `space:read`、`space:write`、`space:admin` | `PRD-04`: 3 个工具（`list_lifecycle_items`/`capture_idea`/`update_lifecycle`）；独立 `lifecycle` 能力；严禁控制面 `admin` 令牌 | **严重冲突** | `H-05` |
| **出站策略 `egress_policy` 与分享隔离** | 公开分享不泄露 `NodeLifecycle`；状态变更不绕过 `egress_policy` 触发外发 | `PRD-00` §4.2、`PRD-05` §1.2/§4.1 完全一致 | **一致** | — |
| **HTML 产物沙箱 CSP 隔离** | `html_artifact` 直接纳入生命周期，不改变节点类型与沙箱隔离 | `PRD-02` §1.1、`PRD-05` §1.2 完全一致 | **一致** | — |
| **可读镜像与 `workspace.manifest.json`** | 称纯文档无 Frontmatter、可选 `budde_lifecycle` 命名空间，依赖清单序列化类型/阶段 | `PRD-06`: Frontmatter 用 `lifecycle:`；`manifest` 的 `lifecycle_schema` 不支持类型专属阶段且缺复盘/置顶/归档快照字段 | **严重冲突** | `H-01` |
| **收敛桌面端 UI 布局基线** | 单左导轨入口 + 文档内常驻 `34px` 单行属性栏 + `288px` 右侧历史页签 | `PRD-00`: 左导轨 3 入口 + `288px` 右侧属性表单；`PRD-02`: `38px` 顶栏不叠双层栏 | **冲突** | `M-02` |
| **左移 `L0–L2` 开源纯净度** | 全文零私有环境、零专有格式、零特定外部系统引用 | 符合全局 `L0–L2` 纯净边界 | **一致** | — |

---

## 5. 修订放行门禁（Exit Criteria）

本评审给出 **`CHANGES_REQUESTED`** 结论。待作者与关联模块负责人完成以下闭环修复并提交复审后，方可转为 `APPROVED`：

1. **必须完成（阻塞项）**：关闭全部 5 项高严重级别问题（`H-01`–`H-05`）与 5 项中严重级别问题（`M-01`–`M-05`）；
2. **跨文档联动修订**：至少同步核对并修订 `PRD-00`、`PRD-01`、`PRD-02`、`PRD-04`、`PRD-06` 中与 `H-01`、`H-02`、`H-03`、`H-05`、`M-02`、`M-03` 冲突的对应条款，确保全仓单一事实来源成立；
3. **复审验证方式**：按 4 个蓝方证伪场景逐一走查修订后的数据模型、状态机守卫、API/MCP 契约与验收标准，确认无残留矛盾或新增回归。

---

## 二轮独立复核与放行结论（Round 2 Re-Verification）

| 复核属性 | 内容 |
| :--- | :--- |
| **复核对象** | [`docs/prd/03-lifecycle-management.md`](../../prd/03-lifecycle-management.md)（修订版，892 行） |
| **复核方式** | 直接从磁盘通读全文 + 遗留标识符/禁词自动化检索 + 四大蓝方证伪场景逐条回测 |
| **剩余阻塞项** | **高（High）：`0` ｜ 中（Medium）：`0` ｜ 低（Low）：`0`** |
| **最终门禁状态** | **`APPROVED`（通过放行）** |

### 1. 逐项关闭核查清单（Per-Item Disposition）

| 编号 | 原严重级别 | 复核处置 | 磁盘核验依据（修订后 `03-lifecycle-management.md` 定位） |
| :--- | :---: | :---: | :--- |
| **`H-01`** | 高 | **已关闭** | §2 明确确立 `ItemType` + 类型专属 `LifecycleStage` + `NodeLifecycle` 为单一权威数据模型（SSOT），补齐可选 `priority`（`p0`–`p3`）与 `due_date`（`YYYY-MM-DD`），明确文档标签归属 `L0` `Node.tags` 及五态到三泳道的确定性映射；§8.3 统一可读镜像 Frontmatter 键名为 `lifecycle:`（纯文档严禁输出，已确认零 `budde_lifecycle` 残留），并补充嵌套 `item_types[].stages[]` 与全量 `lifecycles[]` 字段的 `workspace.manifest.json` 规范片段。 |
| **`H-02`** | 高 | **已关闭** | 全文扫描确认 `note_card`、`node_kind`、`500 字符`、`promoted_to_markdown` 均已清零；§1.2、§2.1、§4.1–4.2、§5.2 与 `AC-1.2`/`AC-4.1` 全面对齐 `L0` 不可变 `Node.kind`（`markdown \| html_artifact`），将轻量卡片呈现下沉为 `NodeLifecycle.entry_presentation`（`card \| expanded`），移除推进属性后直接回归标准 `markdown` 纯文档，证伪场景 3 彻底闭合。 |
| **`H-03`** | 高 | **已关闭** | §4.3.5、`EC-11` 与 `AC-2.2` 完整定义了跨空间移动整子树预检与单事务迁移契约：无论根节点是否为纯文档，均递归扫描全部活跃与随迁回收站后代的 `NodeLifecycle`，缺失迁移方案时返回 `409 ERR_CROSS_SPACE_LIFECYCLE_MIGRATION_REQUIRED`；在双空间字典序顾问锁与单 ACID 事务内按目标空间模块开关执行 `map_to_target`（含 `archived` 态 `previous_stage_id` 与回收站后代同步重映射）、`demote_to_pool` 或 `detach_lifecycle`，证伪场景 1 彻底闭合。 |
| **`H-04`** | 高 | **已关闭** | §2.2.1、`INV-LC-02/03`、§3.2 与 `EC-10`/`AC-3.1` 严格收口归档态不变量：`status = 'archived'` 时 `stage_id` 恒为 `null`，`previous_status = 'pool'` 时允许保留预选 `item_type_id` 且 `previous_stage_id = null`；§6.3 删除冗余 `archived_current`，确立零重复互斥分桶口径；新增 `LifecycleBatch` 持久化实体（§2.1、§2.2.4、§5.4.3、`EC-12`、`AC-9.2`），配置迁移同步递增受影响行 `lifecycle_version`，`undo` 在 24h 窗口内校验空间状态、模块开关与版本后按实时 `previous_stage_id` 恢复并安全跳过已迁移/已改动条目，证伪场景 2A/2B 彻底闭合。 |
| **`H-05`** | 高 | **已关闭** | §6.2、§8.1 与 §8.2 彻底移除 `space:admin` MCP 令牌例外（显式禁止任何 Bearer MCP Token 访问类型/阶段治理及批量操作控制面，拒绝返回 `403 ERR_FORBIDDEN_SCOPE`）；严格对齐 `PRD-04` 空间能力矩阵（`read` / `write` / `lifecycle`，纯 `write` 令牌操作生命周期返回 `403`）；统一空间开关字段为 `Space.enabled_modules.lifecycle`，关闭时对 HTTP 与 MCP 的全部生命周期读与写请求统一拦截返回 `403 ERR_SPACE_MODULE_DISABLED`；工具目录收敛为 `get_lifecycle_config`、`list_lifecycle_items`、`capture_idea`、`update_lifecycle`，证伪场景 4 彻底闭合。 |
| **`M-01`** | 中 | **已关闭** | §1.2.3、§3.2、§3.4、`EC-13` 与 `AC-2.3` 补齐 `Space.status == 'active'` 全局写守卫（归档空间返回 `403 ERR_SPACE_ARCHIVED_READONLY`），并在 `needs_review` 判定中显式排除非活跃空间，杜绝僵尸超期告警。 |
| **`M-02`** | 中 | **已关闭** | §5.1、§7.1–7.2 与 `AC-7.1` 移除 `34px` 固定第二层属性条（全文扫描确认 `34px` 清零，主画布上方额外垂直开销恒为 `0px`），收敛为“`42px` 左导轨单一入口 + `38px` 顶栏内联状态胶囊与轻量浮层 + `288px` 右侧按需生命周期面板”，与 `PRD-00` §5.2 及 `PRD-02` §4.3 完全对齐。 |
| **`M-03`** | 中 | **已关闭** | 全文扫描确认 `expected_revision` 清零，生命周期乐观锁字段统一为 `lifecycle_version` / `expected_lifecycle_version`（冲突码 `409 ERR_LIFECYCLE_VERSION_CONFLICT`）；§3.3.1 与 `AC-3.3` 以 `Node.content_hash` 变化量化正文实质修订，按 `(needs_review == true) OR (距上次 >= 5 min)` 执行节流静默更新且不递增 `lifecycle_version`，彻底消除自动保存引发的并发 `409` 放大。 |
| **`M-04`** | 中 | **已关闭** | §4.3.3 与 `AC-4.1` 明确 `child_count` 为直接未删除子文档数（单次 `GROUP BY parent_id` 聚合）；§8.1 补齐 `POST /lifecycle/batch-triage`、全写接口 `Idempotency-Key` 与单批 `<= 500` 上限；§6.3 将配置迁移收敛为单条集合 `UPDATE` + 单条空间级 `LifecycleEvent(node_id=null, event_type='config_migrated')`；`INV-LC-07` 补齐关键部分复合索引。 |
| **`M-05`** | 中 | **已关闭** | §9 新增 `AC-2.3` 与 `AC-9`（`AC-9.1` 涵盖 2,000 条查询 P95 `≤ 120ms` 与 500 条原子迁移 P95 `≤ 500ms`；`AC-9.2` 涵盖三类并发 `409` 与批量撤销竞态；`AC-9.3` 涵盖 MCP 权限越界与控制面 `403` 阻断负向用例）。 |
| **`L-01`** | 低 | **已关闭** | 首现英文术语规范为「中文（English）」；含迁移映射载荷的删除接口改为 `POST /lifecycle/stages/{stage_id}/delete` 与 `POST /lifecycle/types/{type_id}/delete`，单节点解绑改为 `DELETE` + `If-Match` 请求头；语义色板统一采用 `accent-*` 令牌命名。 |

### 2. 回归检查与开源纯净度复核

1. **左移 `L0–L2` 纯净度复核**：对修订后全文再次执行禁词与私有环境扫描，结果 **0 命中**，无任何私有基础设施、个人域名或专有外部笔记格式渗透。
2. **新增回归检查**：逐节核查新增的 `entry_presentation`、`LifecycleBatch`、跨空间整子树迁移、`INV-LC-03` 约束及 `AC-9` 用例，内部逻辑自洽、无新增矛盾。
3. **跨文档联动跟进备忘（非本模块阻塞项）**：
   - 随本模块定稿，建议在全仓 PRD 一致性同步阶段核对以下关联模块对本权威契约的引用：`PRD-00`（三泳道与 `PRD-03` 五态/关系型 Schema 对齐、左导轨单入口）、`PRD-01`（§2.4 开关错误码对齐为 `403 ERR_SPACE_MODULE_DISABLED`、§3.5.2 跨空间子树生命周期迁移对齐 `PRD-03` §4.3.5）、`PRD-04`（补齐 `get_lifecycle_config` 工具及 `item_type_slug`/`stage_slug` 参数）、`PRD-06`（`workspace.manifest.json` 采纳 §8.3 嵌套 `item_types[].stages[]` 规范）。
   - 实现阶段工程提示：在 PostgreSQL 迁移脚本中，跨空间事务同步更新 `nodes.space_id` 与 `node_lifecycles.space_id` 时，需将复合外键 `(space_id, node_id)` 声明为 `DEFERRABLE INITIALLY DEFERRED`；在 `demote_to_pool` 批量 SQL 中同步将 `entered_stage_at` 置 `null` 以满足 §2.2.1 字段语义。

### 3. 最终结论

`docs/prd/03-lifecycle-management.md` 全部高、中、低严重级别缺陷均已闭环修复，4 个蓝方证伪场景全部失效，剩余高/中危阻塞项均为 `0`，正式给出 **`APPROVED`** 放行结论。
