# `PRD-00` 独立对抗评审报告（`00-master-prd.md`）

- **评审对象**：[`docs/prd/00-master-prd.md`](../../prd/00-master-prd.md)（`Budde Workspace` 总体产品需求文档）
- **交叉核验基线**：[`01-workspace-and-node-core.md`](../../prd/01-workspace-and-node-core.md) · [`02-dual-mode-editor-and-artifacts.md`](../../prd/02-dual-mode-editor-and-artifacts.md) · [`03-lifecycle-management.md`](../../prd/03-lifecycle-management.md) · [`04-ai-native-and-mcp.md`](../../prd/04-ai-native-and-mcp.md) · [`05-sharing-and-external-publishing.md`](../../prd/05-sharing-and-external-publishing.md) · [`06-storage-sync-and-portability.md`](../../prd/06-storage-sync-and-portability.md) · [`AGENTS.md`](../../../AGENTS.md) · [`README.md`](../../../README.md)
- **评审角色**：独立产品与架构红蓝对抗评审方（蓝方证伪）
- **评审结论**：**`CHANGES_REQUESTED`（要求修订后复审）**

---

## 1. 评审结论与严重级别统计

### 1.1 严重级别统计

| 严重级别 | 数量 | 编号清单 | 是否阻塞进入架构与实现阶段 |
| :--- | :---: | :--- | :---: |
| **高（High）** | **5** | `H-01`, `H-02`, `H-03`, `H-04`, `H-05` | **是（阻塞）** |
| **中（Medium）** | **5** | `M-01`, `M-02`, `M-03`, `M-04`, `M-05` | **是（阻塞）** |
| **低（Low）** | **2** | `L-01`, `L-02` | 否（建议顺带收敛） |

### 1.2 总体评估

`00-master-prd.md` 确立了清晰的产品定位、左移（Shift Left）`L0–L2` 分层边界、单一事实来源（Single Source of Truth, SSOT）所有权思路与桌面端收敛布局基线；经全量文本检索与人工复核，文档在公共开源纯净度维度**未发现任何私有宿主环境、个人域名、定制站点或第三方专有笔记系统的泄露（0 项违规）**。

但从蓝方对抗与跨模块一致性角度审视，当前草案**尚不具备「基线定稿（Baseline）」条件**，存在五类阻塞级结构缺陷：

1. **AI 协同写入核心模型与 `PRD-04` 根本分裂**：总纲将所有 AI 写入定义为「进入 `agent_proposals` 队列、仅所有者显式审批后才生成新修订」，而 `PRD-04` 定义为「乐观并发控制（Optimistic Concurrency Control, OCC）直接写入不可变修订 + 事后行级差异（Diff）审阅与一键非破坏性回滚，仅高敏出站动作可选审批」。
2. **正交生命周期（`NodeLifecycle`）模型、节点类型与排序键与子模块全面脱节**：总纲使用 `lane/priority/tags/target_date`、`Space.lifecycle_schema (jsonb)` 与整型 `sort_order`，与 `PRD-01`（分数索引字符串 `sort_order`）及 `PRD-03`（规范化 `ItemType` / `LifecycleStage` 表、`status` 五态与复盘时钟、`note_card` 原地升格）直接冲突，导致数据库数据定义语言（Data Definition Language, DDL）无法统一落地。
3. **跨空间移动与子树分享存在安全边界缺口**：总纲未定义跨空间出站边界降级（Egress Downgrade）拦截与跨空间移动时存量分享的强制吊销不变量；同时引入了与 `PRD-05` 冲突且缺乏子文档防泄露约束的 `subtree + live` 分享模式。
4. **纵深安全基线遗漏多项高危攻击面且存在内容安全策略（Content-Security-Policy, CSP）冲突**：缺少对声明式网络回调（Webhook）发布目标与 S3 兼容存储端点的服务端请求伪造（Server-Side Request Forgery, SSRF）防御、分享密码防暴力破解限流、归档路径穿越/压缩炸弹（Zip Bomb）拦截及本地同步根目录白名单；总纲默认 CSP 存在脚本源继承风险，且与 `PRD-02`/`PRD-05` 冲突。
5. **跨模块标准错误码、HTTP 状态码与 `M1–M4` 里程碑切分尚未收敛**：同一业务异常在总纲与子模块间存在 3 套以上错误码命名甚至冲突的 HTTP 状态码（如树环路检测 `422` vs `409`）；各子模块的 `M1–M4` 交付切分与总纲瀑布切分严重错位。

### 1.3 事实状态分层与验证边界

- **已核实（Verified）**：本报告全部问题、行号定位、字段与错误码冲突均直接核验自 `00-master-prd.md` 与 `01`–`06` 子模块需求文档、`AGENTS.md`、`README.md` 及仓库目录实际文件清单。
- **推断（Inferred）**：各冲突在数据库建表、前后端接口联调及自动化测试阶段将产生的具体集成故障后果，基于已核实契约矛盾推演得出。
- **未验证与局限（Unverified）**：仓库当前尚未生成 `DESIGN.md` 与 `docs/design/01–06` 技术设计文档，也尚未进入源码实现阶段，因此本次评审仅覆盖产品需求与架构契约层，未涉及代码级静态分析或运行时压测。

### 1.4 需由架构负责人拍板的 3 项核心取舍

1. **AI 代理写入模式裁决（对应 `H-01`）**：确认全局统一采用 `PRD-04` 的「内容写入直写修订 + Agent Inbox 事后审阅与一键回滚，高敏出站可选审批」，还是保留「全写入先进入草案提案表审批」并重写 `PRD-04`。
2. **`note_card` 与 `NodeLifecycle` 字段范围裁决（对应 `H-02`）**：确认 `note_card` 作为独立 `node_kind`（允许单向升格为 `markdown`，同步放宽 `PRD-01` 不可变 `kind` 约束），还是收敛为 `markdown` 节点的轻量视图属性；同时裁决 `NodeLifecycle` 是完全采用 `PRD-03` 字段集（无 `priority`/`target_date`）还是补充上述字段。
3. **v1 是否支持「子树分享（`subtree`）」与「固定版本分享（`pinned_revision`）」（对应 `H-03`）**：若 v1 按 `PRD-05` 收敛为严格单节点实时分享，则需从 `PRD-00` 移除未闭环字段；若保留子树分享，则必须补全子文档显式纳入与防静默泄露规范并同步改造 `PRD-05`。

---

## 2. 六维审计结果汇总

| 审计维度 | 审计状态 | 核心发现摘要 |
| :--- | :---: | :--- |
| **1. 状态机与边界闭合** | **未通过** | AI 提案队列缺多提案失效/重放状态机（`H-01`）；`NodeLifecycle` 状态机三态 vs 五态分裂（`H-02`）；缺跨空间边界降级与子树删除/恢复联动闭环（`H-03`, `M-03`）。 |
| **2. 过度设计与缺漏核查** | **未通过** | 总纲引入了未在 `PRD-05` 闭环的 `subtree`/`pinned_revision` 分享与全量写入 `agent_proposals` 门禁，同时在 `26px` 状态栏放置无确定语义的 `MCP: 2 Active`（`L-02`）；但核心安全边界（SSRF、防爆破、跨空间降级拦截）反而缺漏（`H-03`, `H-04`）。 |
| **3. Shift Left `L0–L2` 纯净度** | **通过** | 经正则全量扫描与逐段审读，`00-master-prd.md` 零私有基础设施、零个人域名、零专有第三方笔记格式或内部工具名称泄露，分层边界表述清晰。 |
| **4. 跨模块契约一致性** | **未通过** | 节点类型字段名、`sort_order` 类型、`NodeLifecycle` 结构、`author_type` 枚举、标准错误码与 HTTP 状态码、布局导轨槽位及 `M1–M4` 里程碑切分均存在大面积跨文档冲突（`H-01`, `H-02`, `H-05`, `M-01`, `M-02`）。 |
| **5. 安全与威胁模型** | **未通过** | HTML 产物默认 CSP 存在脚本源继承隐患且未封禁同源 `allow-scripts + allow-same-origin` 逃逸组合；缺失 Webhook/S3 SSRF 防护、分享密码防爆破、归档路径穿越拦截与 `Local FS` 根目录白名单（`H-04`）。 |
| **6. 可验证验收标准** | **未通过** | 检索性能基线（`5,000` 节点）与 `PRD-01`（`50,000` 文档）相差 10 倍且缺并发/文档体量约束；无损往返仅校验 AST 相等而弱于字节级零差异；缺安全对抗验收用例（`M-04`）。 |

---

## 3. 蓝方证伪场景（Adversarial Counter-Examples）

以下 4 个具体反例直接基于 `00-master-prd.md` 现有条文构造，展示当前草案在安全隔离、人机并发、纵深防御与跨模块集成中的具体失效路径。

### 反例 1：「实时子树分享 + 跨空间拖拽」双链路突破空间出站隔离

- **针对条款**：`00-master-prd.md` 第 3.1 节（L152–L153 `scope_mode` / `snapshot_mode`）、第 3.2 节（L189、L192）、第 4.2 节（L286）。
- **失效路径 A（新子文档静默公网暴露）**：
  1. 工作区所有者在允许分享的空间中，为父文档 `P` 创建一条 `scope_mode = subtree`、`snapshot_mode = live` 的活跃 `ShareLink`。
  2. 两周后，所有者或外部 AI 代理在 `P` 下新建一篇内部草稿子文档 `C_draft`，或将一篇敏感笔记拖拽挂载到 `P` 之下。
  3. 由于 `PRD-00` 仅定义了 `subtree + live` 组合，完全未规定「子文档纳入分享需显式授权」或「向已分享子树拖入子节点时的强拦截告警」，`C_draft` 在操作者无感知的情况下瞬间被公网只读网关直接暴露。
- **失效路径 B（跨空间边界降级与外链带出）**：
  1. 所有者将 `allow_public_share = false` 私密空间内包含 10 篇敏感文档的子树整体拖拽至 `allow_public_share = true` 的空间（甚至直接作为已分享父文档 `P` 的子节点）。
  2. `PRD-00` 全文未定义跨空间移动的出站边界降级（Egress Downgrade）预检与二次确认不变量，也未强制裁决跨空间移动时存量 `ShareLink` 的处理规则（`PRD-01` 仅在策略收紧时吊销，而 `PRD-05` 一律强制吊销），导致信任域边界在单次拖拽操作下直接失效。

### 反例 2：「AI 提案审批队列 vs 乐观锁直写」引发并发连锁失效与工具契约断裂

- **针对条款**：`00-master-prd.md` 第 4.1 节（L253 `agent_proposals`）、第 4.3 节（L303）、第 6.2 节 `AC-M2-03`（L424–L427），对比 `04-ai-native-and-mcp.md` 第 2.4 节与第 4.4 节。
- **失效路径**：
  1. 自动化巡检代理按 `PRD-04` 契约，每小时调用一次 `periodic_append` 向日报节点追加观测条目，并期望获得递增后的 `revision_after` 与直达差异深链接 `?diff=<rev>#<slug>` 供后续代理读取引用。
  2. 若后端按 `PRD-00` L253 执行「所有 MCP 写入先入 `agent_proposals`，仅所有者显式 Approve 后才提交新 `Revision`」，则首次调用不会产生真实 `NodeRevision`，`?diff=<rev>` 链接无法指向有效修订，后续代理读取 `get_node` 也看不到刚追加的条目。
  3. 更严重的是，若所有者周末离线 48 小时，队列中将堆积 48 份全部基于 `base_revision = 7` 的提案；周一所有者一旦采纳第 1 份提案使文档推进到 `v8`，其余 47 份提案将全部触发 `REVISION_CONFLICT` 连锁失效，而 `PRD-00` 未定义任何提案重放、自动变基（Rebase）或合并冲突处理状态机。

### 反例 3：「宽泛默认 CSP + 未封禁同源沙箱组合 + 缺失 SSRF 校验」导致沙箱逃逸与内网探测

- **针对条款**：`00-master-prd.md` 第 4.4 节（L311–L313）、第 3.2 节（L193 `ExternalPublication`）、第 6.2 节 `AC-M1-03`（L405–L408）。
- **失效路径 A（单端口部署沙箱逃逸与脚本源污染）**：
  1. `PRD-00` L311 给出默认 CSP：`default-src 'self' data: blob:; connect-src 'none'; form-action 'none'`，未显式声明 `script-src`、`object-src 'none'`、`base-uri 'none'` 与 `frame-ancestors`，导致 `script-src` 隐式继承 `data:` 与 `blob:`；同时未在总纲红线中禁止「在主工作区同源下对 `<iframe sandbox>` 同时启用 `allow-scripts` 与 `allow-same-origin`」。
  2. 在 `Profile A` 单端口本地部署场景下，若实现方为让多文件 HTML 产物读取相对路径资源而在同源下同时开启了 `allow-scripts allow-same-origin`，恶意 HTML 产物脚本可直接通过 `window.frameElement.removeAttribute('sandbox')` 解除自身沙箱并冒用所有者登录会话调用主工作区管理 API。
  3. 同时，若按 `PRD-00` L311 强制 `connect-src 'none'`，合法的多文件 HTML 产物（如通过 `fetch('./chart-data.json')` 加载同包静态数据）将全部瘫痪（与 `PRD-02` 第 6.3 节 `connect-src 'self' data: blob:` 直接冲突）。
- **失效路径 B（Publish Target Webhook / S3 端点 SSRF）**：
  1. `PRD-00` 引入了用户可配置的通用 HTTP/Webhook `Publish Target` 与 `S3-Compatible` 端点，但第 4.4 节安全基线完全未定义 DNS 解析后 IP 段过滤（阻断回环、私有网段及云元数据地址 `169.254.169.254`）、重定向拦截与响应体大小上限。
  2. 攻击者通过配置指向跳板域名（返回 `302` 跳转至内网服务）的发布目标或存储端点，可在服务端发起内网端口探测或敏感元数据读取。

### 反例 4：「`NodeLifecycle` 与 `sort_order` 契约分裂」导致核心表 DDL 与可移植包导入直接失败

- **针对条款**：`00-master-prd.md` 第 3.1 节（L105、L116、L135–L144）、第 3.2 节（L188–L191）对比 `PRD-01`（L141、L173）、`PRD-03`（L93–L190、L300）、`PRD-06`（L309、L414–L446）。
- **失效路径**：
  1. 后端按 `PRD-01` 将 `nodes.sort_order` 实现为 Base62 分数索引字符串（`VARCHAR(64)`，值如 `"a0"`、`"a0V"`）以实现 $O(1)$ 拖拽重排；而前端与 `PRD-06` 导入器按 `PRD-00` L116/L207 定义将其序列化与反序列化为整数（`2000`），导致 API 契约与 Bundle 导入校验直接报类型错误。
  2. 后端按 `PRD-00` L105 将生命周期阶段定义存在 `Space.lifecycle_schema (jsonb)`，并按 L138 建表 `lane/stage/priority/tags/target_date`；而 `PRD-03` 依赖 `ItemType` 与 `LifecycleStage` 独立关系表及 PostgreSQL 复合外键强制保障 `active/paused/done/archived.previous_stage_id` 零孤立状态，且依赖 `note_card` 节点形态实现零摩擦捕获与原地升格——三者在同一数据库中互不相容。

---

## 4. 问题清单（按严重级别分级）

### 高严重级别（High — 阻塞进入设计定稿与编码）

#### [H-01] AI 代理协作写入模型在总纲与 `PRD-04` 之间根本分裂

- **章节定位**：`00-master-prd.md` 第 4.1 节（L253）、第 4.3 节（L303）、第 6.2 节 `AC-M2-03`（L424–L427）；对比 `04-ai-native-and-mcp.md` 第 0.2 节、第 2.4 节、第 4.2.1 节、第 4.4 节及第 4.6 节。
- **触发条件与后果**：
  - 总纲规定 AI 写入落入 `agent_proposals` 表，必须由所有者显式批准（Approve）后才调用 Node Revision Service 提交新版本。
  - `PRD-04` 规定 `create_node`、`patch_node`、`periodic_append`、`publish_html_artifact` 均在乐观锁校验通过后直接写入不可变 `NodeRevision`，同步生成 `AgentActivity` 与 `InlineComment`，由所有者在 Agent Inbox 中事后采纳或非破坏性回滚；仅高敏出站操作（`require_human_approval_for_mcp_egress = true`）走待审批门禁。
  - 两种模型在数据表、API 返回值、深链接协议、并发恢复策略上完全互斥，直接阻断 M2 后端与 MCP 服务端设计。
- **最小修复方案与验证方法**：
  - **修复**：在 `PRD-00` 中正式裁决统一采用 `PRD-04` 的「内容写入乐观锁直写 + 不可变修订 + Agent Inbox 事后行级 Diff 审阅与一键回滚；高敏出站操作支持可选人工审批门禁」模型；将 L253 的 SSOT 实体更新为 `agent_activities` + `inline_comments`（及出站审批记录），修正 L303 提示文案与 `AC-M2-03` 验收场景。
  - **验证**：核对 `PRD-00` 第 4.1/4.3/6.2 节与 `PRD-04` 第 2.4/4.2/4.4 节的实体名、版本号递进时机与审批触发条件 100% 一致。

#### [H-02] `NodeLifecycle` 数据模型、空间开关与 `note_card` 形态与 `PRD-01` / `PRD-03` / `PRD-04` / `PRD-06` 严重冲突

- **章节定位**：`00-master-prd.md` 第 3.1 节（L105、L135–L144）、第 3.2 节（L188–L191）、第 3.3 节（L227–L234）；对比 `01-workspace-and-node-core.md` 第 2.1/2.4/3.1 节、`03-lifecycle-management.md` 第 2.1–2.3/3.1/4.1 节、`04-ai-native-and-mcp.md` 第 2.5 节、`06-storage-sync-and-portability.md` 第 3.2.3/5.4 节。
- **触发条件与后果**：
  - `PRD-00` 采用 `Space.lifecycle_schema (jsonb)` + `NodeLifecycle(lane, stage, priority, tags, target_date)`；而 `PRD-03` 采用独立关系表 `ItemType` + `LifecycleStage` + `NodeLifecycle(status 五态, item_type_id, stage_id, previous_status, previous_stage_id, is_pinned, review_mode, next_review_due_at, revision)`，且二者字段几乎无交集。
  - `PRD-00`（L189）与 `PRD-01`（L137）声明 `Node.kind` 仅允许 `markdown | html_artifact` 且创建后不可变，但 `PRD-03` 第 4.1 节引入 `note_card` 并要求支持 `note_card -> markdown` 原地升格。
  - `PRD-00` 的 `Space` 实体遗漏空间级生命周期模块开关（且 `PRD-01` 命名为 `enabled_modules.lifecycle`，`PRD-03` 命名为 `lifecycle_enabled`）。
- **最小修复方案与验证方法**：
  - **修复**：在 `PRD-00` 第 3 节以 `PRD-03` 的规范化关系模型为基线，将 `ItemType` 与 `LifecycleStage` 纳入总纲 ER 图，替换 `Space.lifecycle_schema (jsonb)`；明确统一 `NodeLifecycle` 权威字段集合（裁决 `priority`/`target_date` 去留并同步收敛 `PRD-04`/`PRD-06`）；明确 `note_card` 形态策略（建议作为 `markdown` 的轻量捕获形态标记，或正式纳入 `node_kind` 并限定仅允许 `note_card -> markdown` 单向升格且同步修订 `PRD-01`）；在 `Space` 中统一声明 `enabled_modules.lifecycle`。
  - **验证**：逐字段比对 `PRD-00`、`PRD-01`、`PRD-03`、`PRD-04`、`PRD-06` 的 `Space`、`Node`、`NodeLifecycle` 字段表，实现零字段名和枚举值冲突。

#### [H-03] 跨空间移动、子树分享与策略收紧存在安全边界漏项及与 `PRD-01`/`PRD-05` 冲突

- **章节定位**：`00-master-prd.md` 第 3.1 节（L152–L154）、第 3.2 节（L189、L192）、第 4.2 节（L286）、第 6.1 节（L390）；对比 `01-workspace-and-node-core.md` 第 3.5.2 节与 `05-sharing-and-external-publishing.md` 第 1.2/2.2.2/3.3.1/3.3.3 节。
- **触发条件与后果**：
  - **跨空间边界降级无保护**：总纲未将「私密空间节点/子树移入开放空间需服务端强制预检与显式确认」确立为系统不变量；同时对跨空间移动时的存量分享处理，`PRD-01`（仅策略收紧时吊销）与 `PRD-05`（一律强制永久吊销子树全部分享）互相矛盾，总纲未作裁决。
  - **子树实时分享引发静默泄露**：`PRD-00` 在 `ShareLink` 中声明了 `scope_mode (single_node | subtree)` 与 `snapshot_mode (live | pinned_revision)`，但 `PRD-05` 明确禁止未显式授权暴露子文档树且实体无上述字段；总纲未定义向已分享子树新增/拖入子文档时的隔离防线。
  - **策略关闭响应态泄密与复苏风险**：L286 允许返回「`HTTP 410 Gone` 或策略禁用拒绝态」，可能暴露空间策略侧信道，且未声明「策略重开或节点从回收站恢复后，已停用/吊销的分享链接绝不自动复活」。
- **最小修复方案与验证方法**：
  - **修复**：（1）在 `PRD-00` 第 4.2 节补充跨空间移动安全不变量：边界降级强制预检与二次确认，且跨空间移动与软删除统一**原子吊销整棵子树全部活跃分享**（统一向 `PRD-05` 严格安全基线收敛，并要求 `PRD-01` 同步对齐）；（2）明确 v1 公开分享收敛为单节点隔离模式（移除 `PRD-00` 中未闭环的 `subtree`/`pinned_revision` 占位，或补全显式子文档白名单授权契约并同步扩展 `PRD-05`）；（3）将 L286 统一收紧为「一律返回 `HTTP 410 Gone` + `Cache-Control: no-store`，禁止区分暴露失效原因，且策略重开与回收站恢复永不自动复活旧链接」。
  - **验证**：以反例 1 中的两条攻击路径逐条对照修订后条款，确认服务端均存在显式拦截与统一 `HTTP 410` 契约。

#### [H-04] 第 4.4 节纵深防御与沙箱安全基线缺失关键攻击面防护且存在 CSP 冲突

- **章节定位**：`00-master-prd.md` 第 4.4 节（L307–L313）、第 6.2 节 `AC-M1-03`（L405–L408）；对比 `02-dual-mode-editor-and-artifacts.md` 第 6.2–6.3 节、`05-sharing-and-external-publishing.md` 第 4.3/5.1–5.4/6.2 节、`06-storage-sync-and-portability.md` 第 2.2–2.3/6.4 节。
- **触发条件与后果**：
  - **CSP 策略缺陷与跨模块冲突**：`PRD-00` L311 仅写 `default-src 'self' data: blob:; connect-src 'none'; form-action 'none'`，未显式限制 `script-src`（导致隐式继承 `data:`/`blob:`）、遗漏 `object-src 'none'` / `base-uri 'none'` / `frame-ancestors`；未声明「严禁在主工作区同源下同时设置 `allow-scripts` 与 `allow-same-origin`」红线；且与 `PRD-02`（`connect-src 'self' data: blob:` 支持多文件 Bundle 同源只读资源加载）和 `PRD-05`（`connect-src 'none'`）互相矛盾。
  - **缺失 Webhook / S3 出站 SSRF 防护**：未对 `Publish Target` 与 `S3-Compatible` 端点声明 DNS 解析后私网/回环/云元数据网段阻断、禁止未校验 `3xx` 重定向及响应体硬上限。
  - **缺失多项核心安全红线**：未涵盖分享密码防暴力破解（`Argon2id` + IP/单链接双维限流 + 改密作废旧 Cookie）、Artifact Bundle 与 Portable Bundle 解压防路径穿越/符号链接/Zip Bomb、`Local FS` 同步根目录白名单防逃逸，以及外部回写 `remote_url` 协议白名单防存储型跨站脚本（Cross-Site Scripting, XSS）。
- **最小修复方案与验证方法**：
  - **修复**：将第 4.4 节重构为完整安全基线列表，覆盖：（1）HTML Artifact 双层隔离红线（严格异源沙箱、单端口降级禁用 `allow-same-origin`、明确单文件与多文件 Bundle 的权威 CSP 模板并统一裁决 `PRD-02`/`PRD-05` 的 `connect-src` 语义）；（2）出站请求 SSRF 强校验与 `remote_url` 协议白名单；（3）分享门禁密码防爆破与作用域 Cookie；（4）归档路径穿越/Zip Bomb 防御与 `Local FS` 允许根目录白名单。
  - **验证**：对照 OWASP Web 与自托管威胁清单及反例 3，确认每一类高危入口在 `PRD-00` 均有可追溯的强制安全不变量。

#### [H-05] 跨模块标准错误码、HTTP 状态码与核心实体字段类型全面冲突

- **章节定位**：`00-master-prd.md` 第 3.1 节（L116、L127）、第 3.2 节（L189–L192）、第 4.2 节（L273–L284）、第 4.3 节（L298）、第 4.5 节（L315–L327）、第 6.2 节（L400、L434）；对比 `PRD-01` 第 3.1/7.3 节、`PRD-02` 第 2.1 节、`PRD-03` 第 2.2/8.1 节、`PRD-04` 第 2.1.3 节、`PRD-05` 第 2.2/3.2 节、`PRD-06` 第 3.2.3/5.2 节。
- **触发条件与后果**：
  - **错误码多轨分裂**：如空间出站拦截同时出现 `SPACE_EGRESS_FORBIDDEN`（`PRD-00`）、`ERR_SPACE_EGRESS_FORBIDDEN` / `ERR_PUBLISH_TARGET_NOT_ALLOWED`（`PRD-01`）、`ERR_EGRESS_POLICY_BLOCKED`（`PRD-04`）、`EGRESS_PUBLIC_SHARE_DISABLED` / `EGRESS_PUBLISH_TARGET_DENIED`（`PRD-05`）；版本冲突同时出现 `REVISION_CONFLICT` 与 `ERR_REVISION_CONFLICT`。
  - **HTTP 状态码直接冲突**：树环路错误在 `PRD-00`（L326、L400）为 `HTTP 422`，在 `PRD-01`（L171、L619）为 `HTTP 409`。
  - **核心字段类型与命名不兼容**：`Node.sort_order` 在 `PRD-00`/`PRD-06` 为 `int`，在 `PRD-01` 为 `VARCHAR(64)` 分数索引；节点内容类型字段在 7 份文档中出现 `kind`、`node_kind`、`node_type`、`type` 四种命名；修订作者枚举 `author_type` 出现 `owner|agent|system`、`user|mcp_agent|system_import|conflict_resolution`、`user|agent|system`、`human|agent` 四套值；分享实体命名为 `ShareLink`（`PRD-00`）与 `PublicShare`（`PRD-05`）。
- **最小修复方案与验证方法**：
  - **修复**：在 `PRD-00` 中确立**唯一规范契约字典（Canonical Schema & Error Registry）**：（1）统一 `sort_order` 为 `string`（Base62 分数索引，对齐 `PRD-01` $O(1)$ 写放大特性）；（2）统一核心字段名（`node_kind`、`author_type` 规范枚举、`PublicShare` 或 `ShareLink` 二选一）；（3）统一标准错误码前缀与细分码层级，裁决树环路唯一 HTTP 状态码（推荐 `409 Conflict` 表拓扑状态冲突或 `422` 全局统一），并在总纲明文规定子模块禁止另造同义错误码。
  - **验证**：以第 5 节跨模块一致性核查表逐行核对，所有实体名、字段类型、枚举值与错误码在 7 份 PRD 中实现单一口径。

---

### 中严重级别（Medium — 需在基线定稿前修复）

#### [M-01] `M1–M4` 里程碑交付范围与 `PRD-04` / `PRD-05` / `PRD-06` 严重错位

- **章节定位**：`00-master-prd.md` 第 6.1 节（L385–L392）、第 7 节（L466–L472）；对比 `04-ai-native-and-mcp.md` 第 6.2 节、`05-sharing-and-external-publishing.md` 第 10.2 节、`06-storage-sync-and-portability.md` 第 9.2 节。
- **触发条件与后果**：
  - `PRD-00` 将四个里程碑按模块块状切分：`M1 = PRD-01+02`、`M2 = PRD-03+04`、`M3 = PRD-05`、`M4 = PRD-06`。
  - 但 `PRD-04` 将基础 MCP Server 与 `patch_node` 划入 `M1`、生命周期工具划入 `M3`；`PRD-05` 将只读分享网关划入 `M2`、发布 SPI 划入 `M3`；`PRD-06` 将 Zip 导出划入 `M1`、Bundle 导入划入 `M2`、Readable Mirror 划入 `M3`、Full Snapshot 划入 `M4`。
  - 里程碑归属互相矛盾会导致发版门禁无法界定，阶段交付范围失控。
- **最小修复方案与验证方法**：
  - **修复**：在 `PRD-00` 第 6.1 节明确确立**全局唯一里程碑交付矩阵**（推荐保留 `PRD-00` 按能力闭环逐层推进的 `M1–M4` 节奏，或正式采纳垂直切片方案并精确写明每阶段纳入的子模块切片），同步要求 `PRD-04`/`05`/`06` 的里程碑映射表严格服从 `PRD-00`。
  - **验证**：任选一个功能项（如 MCP `patch_node`、Share Gateway、Bundle Import、Readable Mirror），在 `PRD-00` 与对应子 PRD 中的所属里程碑完全一致。

#### [M-02] 收敛界面布局基线在导轨槽位、工具栏模式与文档内属性栏上与子模块不一致

- **章节定位**：`00-master-prd.md` 第 5.2 节（L340–L368）；对比 `01-workspace-and-node-core.md` 第 1.3 节、`02-dual-mode-editor-and-artifacts.md` 第 4.3/6.1 节、`03-lifecycle-management.md` 第 5.1/7.1 节、`04-ai-native-and-mcp.md` 第 4.1 节。
- **触发条件与后果**：
  - **左右 `42px` 导轨槽位冲突**：`PRD-00` 将空间选择放于 `248px` 树顶下拉框、将 `Pool/Actv/Bord` 拆成独立左侧导轨按钮且将 `Agent Inbox` 放左侧导轨（且漏掉 `Archive`）；而 `PRD-01` 将空间切换器放在左侧 `42px` 导轨，`PRD-03` 在左侧导轨仅放 1 个生命周期总入口（避免未开启/未高频使用时膨胀左侧导轨），`PRD-04` 将 `Agent Inbox` 固定在**右侧 `42px` 导轨**（紧邻右侧 `288px` 审阅面板）。
  - **HTML 产物工具栏模式不统一**：`PRD-00` L366 写 `Preview | Source`，而 `PRD-02` 定义为单文件 `Preview | Split | Source`、多文件 `Preview | Files & Source`。
  - **缺少文档内 `34px` 紧凑生命周期属性栏说明**：`PRD-00` 仅将生命周期属性列于右侧 `288px` 面板，未体现 `PRD-03` 的文档内单行 `34px` 紧凑属性栏（以及纯文档 `0px` 零渲染契约）。
- **最小修复方案与验证方法**：
  - **修复**：在 `PRD-00` 第 5.2 节明确裁决并固定左右 `42px` 导轨槽位表（推荐：左侧 `42px` 承载「空间切换/文档树、生命周期统一入口（按空间开关显隐）、全局搜索、分享管理中心、设置」，右侧 `42px` 承载「Agent Inbox（与右侧 `288px` 审阅面板紧邻）、大纲、反向链接、评论/Diff、分享与发布、版本历史」）；补齐 HTML 产物工具栏模式及已纳入节点的 `34px` 单行紧凑属性栏说明。
  - **验证**：对照 `PRD-01`–`PRD-06` 布局映射表，确认同一入口不出现在左右两个不同导轨。

#### [M-03] `Node` 软删除字段自相矛盾且缺失节点/空间删除的跨模块级联契约

- **章节定位**：`00-master-prd.md` 第 3.1 节 ER 图（L87–L121）、第 3.2 节（L189）；对比 `01-workspace-and-node-core.md` 第 2.5/3.6 节与 `03-lifecycle-management.md` 第 2.3 节。
- **触发条件与后果**：
  - 同一文档内部自相矛盾：L119 ER 图 `NODE` 实体写 `boolean is_archived` 且缺少 `deleted_at`，而 L189 实体表写 `deleted_at` 且无 `is_archived`；`is_archived` 亦与正交生命周期的 `archived` 概念混淆，违背纯文档零流程字段原则。
  - ER 图关系区（L87–L97）声明了 `API_TOKEN`、`ASSET`、`COMMENT`、`PUBLISH_TARGET`，但实体定义块中全部缺失。
  - 总纲未定义「节点软删除（级联 vs 提升子节点）、节点永久清除（Purge）与空间软删除」对 `ShareLink`、`NodeLifecycle`、`NodeLink`（断链状态）、`Asset` 引用回收及异步发布任务的跨模块联动契约。
- **最小修复方案与验证方法**：
  - **修复**：从 `NODE` ER 图中移除 `is_archived`、补齐 `deleted_at` 及关键缺失实体摘要；在第 4 节新增「删除与恢复跨模块联动表」（覆盖软删级联/提升子节点、物理清除、回收站恢复与空间软删）。
  - **验证**：检查第 3.1 节 ER 图与第 3.2 节表格字段完全一致，无自相矛盾。

#### [M-04] 第 6.2 节验收标准存在基准规模冲突、往返保真标准偏弱及安全验收缺口

- **章节定位**：`00-master-prd.md` 第 6.2 节（L395–L458）；对比 `01-workspace-and-node-core.md` 第 5.1/9.4 节、`02-dual-mode-editor-and-artifacts.md` 第 3.2 节、`05-sharing-and-external-publishing.md` 第 10.1 节、`06-storage-sync-and-portability.md` 第 9.1 节。
- **触发条件与后果**：
  - **性能基线相差 10 倍且缺可复现条件**：`AC-M1-04` 以 `5,000` 节点验证检索 `P95 <= 150ms`，而 `PRD-01` 要求 `50,000` 篇文档（均长 `2–5 KB`）下 `P95 < 150ms`；且 `PRD-00` 缺少文档平均大小、并发数与测试环境基线，无法客观复现。
  - **无损往返判据过宽**：`AC-M1-02` 仅要求「规范化抽象语法树（Abstract Syntax Tree, AST）差异率为 `0%`」，允许编辑器静默改写未修改段落的原始格式、空白对齐、原始 HTML 与 YAML Frontmatter 注释，低于 `PRD-02` 的「未修改字节级零差异（Zero-Diff）」基线。
  - **高危安全场景缺失验收门禁**：`AC-M3-02` 未验证「撤销前已访问命中响应后的缓存零残留」与「到期实时 410」；`M3` 缺少分享密码暴力破解 `HTTP 429` 限流、Webhook SSRF 拦截与恶意 `remote_url` 拒收验收；`M4` 缺少客户端加密快照离线解密校验与 Zip Slip / Zip Bomb 恶意导入包在 Dry-Run 阶段拦截验收。
- **最小修复方案与验证方法**：
  - **修复**：统一检索压测基线为 `50,000` 篇混合文档（含中英文与单篇均长说明）；将 `AC-M1-02` 升级为「未编辑切换字节级零差异 + 局部编辑仅变更受影响块」；在 `M3`/`M4` 补充安全对抗定量验收项。
  - **验证**：检查全部 `AC-*` 均具备明确前置条件（数据规模/攻击载荷）、触发操作与可自动化断言的量化结果。

#### [M-05] 文档状态过早标注为「基线定稿（Baseline）」且存在 7 处未创建文件死链

- **章节定位**：`00-master-prd.md` L4、L6、L331、L476–L481。
- **触发条件与后果**：
  - 当前 `PRD-00` 存在上述高/中级别跨模块冲突，且同目录 `PRD-01`–`PRD-06` 尚处于评审收敛阶段，标注「基线定稿（Baseline）」会误导后续设计或研发人员把冲突契约当作已定稿基线。
  - 文档链接的 `DESIGN.md` 与 `docs/design/01-system-architecture.md` 至 `06-frontend-technical-spec.md` 共 7 个文件经核查在当前仓库中尚未存在，点击全部为死链，且未标注规划态。
- **最小修复方案与验证方法**：
  - **修复**：在全部高/中问题闭环复审通过前，将文档状态调整为 `待评审收敛（Under Review）`；对尚未产出的 `DESIGN.md` 与 `docs/design/01–06` 显式标注「（规划中，待架构设计阶段产出）」或暂改用纯文本路径引用直至文件创建。
  - **验证**：校验文档中所有活动 Markdown 相对链接均指向仓库内真实存在的文件。

---

### 低严重级别（Low — 文本与局部体验优化建议）

#### [L-01] 局部错别字、术语首现格式与跨文档中文译名轻微不统一

- **章节定位**：`00-master-prd.md` L18、L47、L51、L188、L310。
- **触发条件与后果**：
  - L188 存在错别字「详见证 `PRD-03`」（应为「详见 `PRD-03`」）。
  - L47 首次提及 `Profile A / Profile B / Profile C` 时未给出中文含义，直至 L310 才补注；L51 `WYSIWYG` 未给出首次出现英文全称。
  - `egress_policy` 在 `PRD-00`/`05` 译为「出站策略」，在 `PRD-01` 译为「出口策略」，在 `PRD-04` 译为「外发策略」，建议在 `PRD-00` 第 1 节确立全仓库统一术语表。
- **最小修复方案**：修正错别字、补齐首次出现英文概念的规范写法，并在 `PRD-00` 增加精简术语约定。

#### [L-02] 底部 `26px` 状态栏中的 `MCP: 2 Active` 缺乏确定性语义

- **章节定位**：`00-master-prd.md` 第 5.2 节（L356、L368）。
- **触发条件与后果**：
  - `PRD-04` 第 1.1 节明确支持 Streamable HTTP 无状态短请求模式，在此模式下并不存在稳定的“活跃 MCP 会话数”，在 `26px` 窄状态栏常驻展示 `MCP: 2 Active` 容易与真实连接数脱节，并增加 5 组信息并排时的视觉拥挤。
- **最小修复方案**：收敛状态栏信息密度，仅在存在活跃 SSE 订阅或异常时展示轻量指示，将 AI 协同提醒收敛至右侧 `42px` 导轨 Agent Inbox 未读角标。

---

## 5. 跨模块一致性核查表（`PRD-00` vs `PRD-01`–`PRD-06`）

| 核查维度 | `PRD-00`（总纲） | 子模块实际定义 | 一致性判定 | 关联问题 |
| :--- | :--- | :--- | :---: | :---: |
| **`ULID` 不可变主键** | `Space`/`Node`/`Revision` 等使用不可变 `ULID`，双链 `[[ULID\|别名]]` | `PRD-01`–`06` 均严格遵循不可变 `ULID` 与双链语法 | **一致** | — |
| **递归文档树（`parent_id`）** | 任意 `markdown` / `html_artifact` 可递归挂载子节点，无纯文件夹 | `PRD-01`–`06` 核心不变量一致（`PRD-01` 补充 `MAX_TREE_DEPTH = 32`） | **基本一致**（总纲可补深度上限） | — |
| **节点类型字段与取值** | `Node.kind`: `markdown \| html_artifact` | `PRD-01`: `kind`（不可变）；`PRD-02`: `node_kind`；`PRD-03`: `node_kind` 新增 `note_card` 可升格；`PRD-04`/`06`: `node_type`；`PRD-05`: `type` | **冲突** | `H-02`, `H-05` |
| **排序键 `sort_order`** | `int`（示例 `2000`） | `PRD-01`: `VARCHAR(64)` Base62 分数索引（`"a0"`）；`PRD-06`: `integer`（`100`/`200`） | **冲突** | `H-05` |
| **乐观并发 `revision` 与 OCC** | `current_revision` + `expected_revision` / `base_revision`，冲突返 `409` | `PRD-01`–`04` 均采用 `revision` 乐观锁（字段名在 `current_revision`/`revision` 与 `expected_revision`/`base_revision` 间略有漂移） | **部分一致**（需统一命名） | `H-05` |
| **AI 协同写入与审阅闭环** | `agent_proposals` 审批队列，仅 Approve 后生成 `Revision` | `PRD-04`: 乐观锁直写 `NodeRevision` + `AgentActivity` 事后 Diff 审阅/一键回滚，仅高敏出站审批 | **严重冲突** | `H-01` |
| **正交 `NodeLifecycle` 模型** | `Space.lifecycle_schema (jsonb)`；`lane/stage/priority/tags/target_date` | `PRD-03`: 独立表 `ItemType`+`LifecycleStage`；`status` 五态 + `review_mode` + `next_review_due_at`（无 `priority/tags/target_date`）；`PRD-04`/`06` 另混用 `priority/due_date` | **严重冲突** | `H-02` |
| **空间生命周期开关** | `Space` 实体缺失开关字段 | `PRD-01`: `enabled_modules.lifecycle`（关闭返 `409`）；`PRD-03`: `lifecycle_enabled`（关闭返 `403`） | **冲突** | `H-02`, `H-05` |
| **出站策略与 `ShareLink`** | `ShareLink` 含 `scope_mode (single_node\|subtree)`、`snapshot_mode (live\|pinned_revision)` | `PRD-05`: 实体名 `PublicShare`，严格单节点模式，无 `scope_mode`/`snapshot_mode`/`pinned_revision`；扩展 `allow_raw_markdown_download`、`require_human_approval_for_mcp_egress` | **严重冲突** | `H-03`, `H-05` |
| **跨空间移动与分享吊销** | 未定义跨空间边界降级与分享级联规则 | `PRD-01`: 仅策略收紧时吊销不合规分享；`PRD-05`: 跨空间移动一律强制永久吊销子树全部分享 | **冲突且总纲缺位** | `H-03` |
| **HTML 产物 CSP 策略** | `default-src 'self' data: blob:; connect-src 'none'` | `PRD-02`: `connect-src 'self' data: blob:`（支持多文件 Bundle）；`PRD-05`: `connect-src 'none'` + 完整无 `data:`/`blob:` 的 `script-src` | **冲突** | `H-04` |
| **标准错误码与 HTTP 状态码** | `SPACE_EGRESS_FORBIDDEN`、`REVISION_CONFLICT`、`TREE_CYCLE_DETECTED (422)` | `PRD-01`: `ERR_*`、`ERR_NODE_CYCLE_DETECTED (409)`；`PRD-04`: `ERR_EGRESS_POLICY_BLOCKED`；`PRD-05`: `EGRESS_PUBLIC_SHARE_DISABLED` 等 | **严重冲突** | `H-05` |
| **Portable Bundle 清单契约** | 概述为目录树 + YAML Frontmatter + `assets/` + 可选 `workspace.manifest.json` | `PRD-06` `workspace.manifest.json` 使用 `sort_order: int` 与 `lifecycle_schema (node_types/stages)` 及 `priority/due_date`，与 `PRD-01`/`PRD-03` 均存在偏差 | **部分冲突** | `H-02`, `H-05` |
| **桌面端布局导轨与工具栏** | 左侧 `42px` 放 Tree/Pool/Actv/Bord/Inbox；HTML 工具栏 `Preview\|Source` | `PRD-01`: 左侧放 Space 切换；`PRD-03`: 左侧单一入口 + 文档内 `34px` 属性栏；`PRD-04`: Agent Inbox 在右侧 `42px` 导轨；`PRD-02`: HTML 工具栏支持 `Split`/`Files & Source` | **冲突** | `M-02` |
| **`M1–M4` 里程碑切分** | 按模块块状切分：`M1(01,02)`、`M2(03,04)`、`M3(05)`、`M4(06)` | `PRD-04`/`05`/`06` 各自按功能切片纵贯 `M1–M4` | **严重错位** | `M-01` |

---

## 6. 修订放行条件（Exit Criteria）

本评审结论保持 **`CHANGES_REQUESTED`**，满足以下全部条件并完成二次复审后方可转为 `APPROVED`：

1. 完成全部 **5 项高严重级别问题（`H-01`–`H-05`）**与 **5 项中严重级别问题（`M-01`–`M-05`）**的实质修订；
2. `PRD-00` 确立唯一权威的实体字段字典、枚举值字典、标准错误码与 HTTP 状态码表以及 `M1–M4` 里程碑交付矩阵，使后续对 `PRD-01`–`PRD-06` 的对齐修订拥有无歧义单一基准；
3. 4 个蓝方证伪场景在修订后的条款与验收门禁中均获得确定性拦截或状态机闭合，且继续保持 Shift Left `L0–L2` 零私有环境泄露。

---

## 二轮独立复核与放行结论（Round 2 Re-Verification）

- **复核对象**：直接重读修订后的 [`docs/prd/00-master-prd.md`](../../prd/00-master-prd.md)（Revision 2，共 671 行）
- **复核方式**：逐条对照一轮 5 高 / 5 中 / 2 低问题与 4 个蓝方证伪场景核验原文条款，并执行违禁词扫描、历史冲突字段残留扫描与相对链接存在性脚本校验。
- **放行结论**：**`APPROVED`（剩余高严重级别：0，剩余中严重级别：0；允许转为基线定稿并作为 `PRD-01`–`PRD-06` 对齐与架构设计的唯一权威基准）**

### 逐项复核处置表

| 编号 | 级别 | 处置状态 | 二轮实证核验结论（对应修订后行号） |
| :--- | :---: | :---: | :--- |
| **`H-01`** | 高 | **已关闭** | 全文已彻底移除 `agent_proposals`（扫描 0 命中）；L17、L87、L322、L391、L437–L452 与 `AC-M2-03`（L613–L616）统一收敛为「乐观锁直写不可变 `NodeRevision` + 右侧导轨 Agent Inbox 事后行级 Diff 审阅与一键非破坏性回滚；仅高敏出站按策略进入 `EgressApproval` 门禁」，反例 2 彻底闭合。 |
| **`H-02`** | 高 | **已关闭** | `Space.lifecycle_schema (jsonb)` 已移除（0 命中）；L181–L218、L315–L319 与第 3.3 节已升格规范化 `ItemType` / `LifecycleStage` 实体并统一五态 `NodeLifecycle`（明确 v1 不含 `priority`/`due_date`/`target_date`/`assignee`）；`Space` 补齐 `enabled_modules`（默认 `{"lifecycle": false}`，关闭返 `HTTP 403 ERR_SPACE_MODULE_DISABLED`）；`note_card` 合理收敛为 `markdown` 的 `presentation_mode = note_card` 单向原位升格，兼顾 `node_kind` 不可变性与零摩擦捕获，反例 4 闭合。 |
| **`H-03`** | 高 | **已关闭** | 实体统一为 `PublicShare`，未闭环的 `scope_mode`/`snapshot_mode`/`pinned_revision` 均已移除（0 命中），v1 明确收敛为严格单节点实时只读范围（L102、L320）；L420–L427 补全策略收紧级联（`ERR_ACTIVE_SHARES_EXIST` + `suspend \| revoke_all`）、网关统一返回 `HTTP 410 Gone` + `Cache-Control: no-store`（零原因侧信道）、永不自动复活不变量，以及跨空间移动边界降级确认（`ERR_CROSS_SPACE_EGRESS_DOWNGRADE`）与无条件原子吊销全子树活跃分享，反例 1 闭合。 |
| **`H-04`** | 高 | **已关闭** | 第 4.4 节（L455–L476）完整补齐：① 严禁同源 `<iframe sandbox>` 同时启用 `allow-scripts` 与 `allow-same-origin` 及 `Profile A` 单端口安全降级红线；② 显式声明 `default-src 'none'` 与无 `data:` 继承的 `script-src`，并按形态清晰裁决 `connect-src`（单文件 `'none'`；异源无 Cookie 沙箱源多文件包 `'self' data: blob:`）；③ `PublishTarget` 与 `S3-Compatible` 端点 DNS 后置 SSRF 防护、禁未校验重定向、`256 KiB` 响应上限及 `remote_url` 协议白名单；④ `Argon2id` + 双维防爆破 `HTTP 429` + `password_version` 作用域 Cookie；⑤ 流式解压路径穿越/符号链接/Zip Bomb 拦截与 `Local FS` `BUDDE_ALLOWED_LOCAL_SYNC_ROOTS` + `EvalSymlinks` 白名单，反例 3 闭合。 |
| **`H-05`** | 高 | **已关闭** | 第 3.2 节统一全库规范字段字典（`sort_order: VARCHAR(64)` Base62 分数索引、`node_kind`、`author_type: owner \| agent \| system`、`PublicShare`、`NodeRevision`、`expected_revision`）；第 4.6 节（L488–L511）建立 19 项统一 `ERR_*` 错误码与唯一 HTTP 状态码映射（`ERR_NODE_CYCLE_DETECTED -> 409`、`ERR_SPACE_MODULE_DISABLED -> 403`、`ERR_SHARE_GONE -> 410` 等）。 |
| **`M-01`** | 中 | **已关闭** | 第 6.1 节（L576–L587）确立全局唯一权威 `M1–M4` 交付矩阵，明确 `PRD-04` 核心归 `M2`、MCP 受控外发工具与 `EgressApproval` 随 `M3` 启用，且与第 7 节索引表 100% 一致。 |
| **`M-02`** | 中 | **已关闭** | 第 5.2 节（L524–L566）明确裁决左右 `42px` 导轨槽位（左侧空间切换/文档树/单一生命周期入口/搜索/分享中心/回收站/设置；右侧紧邻 `288px` 面板的 Agent Inbox/大纲/反向链接/评论 Diff/分享发布/历史/多文件清单），补齐 HTML 产物工具栏模式与条件 `34px` 文档内生命周期属性栏（纯文档 `0px`）。 |
| **`M-03`** | 中 | **已关闭** | ER 图已移除矛盾的 `is_archived`（0 命中）并补齐 `deleted_at`、`deleted_root_id`、`original_parent_id` 及全部关联实体定义块；新增第 4.5 节（L478–L486）删除与恢复跨模块级联契约表。 |
| **`M-04`** | 中 | **已关闭** | 第 6.2 节（L589–L648）将全文检索压测基线统一为 `50,000` 篇混合文档（均长 `2–5 KiB`、`10` 并发，`P95 ≤ 150ms`），升级 `AC-M1-02` 为未编辑 `SHA-256` 100% 字节级一致 + 局部最小差异，并补齐防逃逸、缓存零残留 `410`、防爆破 `429`、SSRF/XSS 拦截、`Local FS` 白名单、加密快照离线解密与恶意 Bundle Dry-Run 拦截验收条目。 |
| **`M-05`** | 中 | **已关闭** | 文档状态已调整为复审态（放行后可升为 Baseline）；全部 7 处尚未创建的 `DESIGN.md` / `docs/design/01–06` 死链已转为标注「（规划中）」的纯文本路径；脚本校验全部 7 条保留相对 Markdown 链接 `exists=True`。 |
| **`L-01`** | 低 | **已关闭** | 错别字已修复（0 命中），补全 `Profile A/B/C` 与 `WYSIWYG` 首现说明，并新增第 1.3 节全仓库统一术语表。 |
| **`L-02`** | 低 | **已关闭** | 已移除 `26px` 底部状态栏中缺乏确定性语义的 `MCP: 2 Active`（0 命中），AI 协同提醒统一收敛至右侧 `42px` 导轨 Agent Inbox 角标。 |

### 回归检查与跨文档联动提示（非阻塞）

- **开源纯净度与无回归验证**：二轮自动化扫描确认 `00-master-prd.md` 违禁词 `0` 命中、死链 `0` 处、ER 图与第 3.2 节字段表自洽，未引入新的逻辑矛盾或边界退化。
- **后续联动提示（不阻塞 `PRD-00` 放行）**：本文件现已确立全仓库唯一规范口径，后续对 `PRD-01`–`PRD-06` 的独立复审与收敛修订须以本文件为准逐一消除子模块中的历史字段/状态码/里程碑残留差异（例如 `PRD-01` 跨空间分享吊销与模块关闭状态码、`PRD-03` `presentation_mode` 与空间开关名、`PRD-04` 枚举与里程碑切分、`PRD-05` 多文件包 `connect-src`、`PRD-06` Base62 `sort_order` 与 v1 `NodeLifecycle` 清单字段）。
