# 独立对抗性评审报告：板块四 AI-Native 协同、MCP 协议与审阅收件箱 PRD

> **评审对象**：[`docs/prd/04-ai-native-and-mcp.md`](../../prd/04-ai-native-and-mcp.md)（共 844 行）  
> **交叉核对基线**：[`00-master-prd.md`](../../prd/00-master-prd.md)、[`01-workspace-and-node-core.md`](../../prd/01-workspace-and-node-core.md)、[`02-dual-mode-editor-and-artifacts.md`](../../prd/02-dual-mode-editor-and-artifacts.md)、[`03-lifecycle-management.md`](../../prd/03-lifecycle-management.md)、[`05-sharing-and-external-publishing.md`](../../prd/05-sharing-and-external-publishing.md)  
> **评审视角**：蓝方证伪（Red/Blue Adversarial Critique）与六维架构审计  
> **状态分类说明**：本报告中所有针对文档条款与跨模块差异的引用均为**已核实**（基于直接阅读各 PRD 原文）；所推演的攻击链路与并发失效路径为基于当前规格逻辑的**已核实设计缺陷**；实际运行态性能与浏览器兼容表现归为**待验证**（需进入实现与集成测试阶段核验）。

---

## 一、评审结论与严重级别统计

- **最终结论**：`CHANGES_REQUESTED`（存在阻塞性架构冲突、安全防护缝隙与跨模块契约撕裂，须完成修订并复核后方可进入技术设计与开发）
- **严重级别统计**：

| 严重级别 | 数量 | 核心定性说明 |
| :--- | :---: | :--- |
| **高（High / 阻塞）** | **5** | 写入模式与总纲架构路线冲突引发未审内容公开泄露；受控外发审批流存在检查与使用时间差（Time-of-Check to Time-of-Use, TOCTOU）与密码暂存漏洞；生命周期契约与板块三完全脱节；存在性侧信道与归档/回收站写保护缺失；HTML 产物校验缺口与周期追加并发建节点竞态 |
| **中（Medium / 需修订）** | **5** | 局部修补多操作行号坐标系未定义且未豁免代码块；15 分钟折叠组回滚会吞没夹心人类编辑；跨模块错误码/字段/路由前缀/导轨落位/里程碑冲突；树深度护栏与跨空间反链脱敏缺失；局部过度设计与验收标准关键盲区 |
| **低（Low / 建议优化）** | **2** | 未登录深链接回跳忽略浏览器不发送 URL 片段（Fragment）至服务端的限制；术语首次出现格式与令牌吊销时效口径不统一 |

### L0–L2 开源纯净度核查结果（Shift Left Purity）

- **已核实通过**：对 `04-ai-native-and-mcp.md` 全文 844 行进行逐行检索，**未发现**任何私有宿主机名、个人域名、专有第三方闭源笔记格式标识、特定模型/代理产品名或非公开本地工作区元数据路径泄露；整体外部发布与存储联动保持通用开放定位。

---

## 二、蓝方证伪场景（Adversarial Counter-Examples）

以下 4 个具体失效路径均直接依据当前 `PRD-04` 与耦合模块规格构造，在不违反 `PRD-04` 现有任何条款的前提下即可击穿系统安全或数据完整性假设。

### 反例 1：间接提示注入借道「直接写入主版本」污染已公开分享页面与可读镜像

- **前置条件**：工作区节点 `N1` 位于开放了公开分享的空间且已生成活跃只读分享链接（`PublicShare`），同时工作区启用了 S3/本地可读镜像（Readable Mirror）。外部人工智能代理（AI Agent）持有该空间仅含 `[read, write]`（不含 `share`/`publish`）的令牌，正在读取同空间内一篇包含恶意外部网页剪藏的文档 `N2`。
- **攻击与触发路径**：
  1. `N2` 正文中的间接提示注入（Indirect Prompt Injection）诱导代理调用合法的 `patch_node` 修改 `N1`，将同空间内敏感信息或钓鱼链接写入 `N1`。
  2. 依据 `PRD-04` §2.4（`L361–L431`）与 §4.4（`L638–L642`），`patch_node` 校验 `expected_revision` 通过后**直接提交新版本 `v8` 写入主文档表**，随后才在审阅收件箱（Agent Inbox）生成未读条目。
  3. 此时人类尚未审阅、更未点击「采纳」，但公网访客通过 `N1` 的活跃 `PublicShare` 链接及后台可读镜像同步任务**已立即读取并外发了未经审阅的 `v8` 正文**。
- **被击穿的承诺**：直接违背 `00-master-prd.md` §4.1（`L175`）“仅所有者显式批准才调用版本服务提交新版本”及 `PRD-04` §0.2（`L27`）“人类始终处于审阅终审回路”的安全目标。

### 反例 2：高敏外发待审批队列的 TOCTOU 载荷漂移、策略失效与明文密码暂存缝隙

- **前置条件**：空间 `S` 启用 `allow_public_share = true`、`require_human_approval_for_mcp_egress = true`。代理持有令牌 `T`（具备 `[read, write, share, publish]`）。
- **攻击与触发路径**：
  1. 代理在节点 `N` 的 `v5` 版本调用 `create_share_link(node_id=N, password="pw", include_children=true)` 或 `trigger_publish_target(node_id=N, publish_target_id=PT1)`，生成一条 `egress_approval_required` 待审批记录进入 Agent Inbox。
  2. 在人类点击「批准并执行外发」前，发生以下三类并发变化之一：
     - 同一代理（或另一代理）通过 `patch_node` 将 `N` 更新至 `v6` 并注入敏感内容，而待审批条目未锁定 `snapshot_revision`；
     - 管理员已关闭空间 `allow_public_share`、移除了白名单目标 `PT1`，或已吊销发起令牌 `T`；
     - 为使「批准后能创建带密码分享」成立，若审批记录直接序列化了调用参数中的明文 `password`，即违反了明文密码绝不落库的红线。
  3. 人类点击 `PRD-04` §4.6（`L687`）所述的「批准并执行外发」后，系统以人类身份执行外发，既可能把篡改后的 `v6` 发布至公网，也可能绕过已撤销的令牌信任前提；同时 `include_children=true` 更是直接违背 `PRD-05` §1.2（`L31`）严禁向外部暴露子文档树的单节点隔离不变量。

### 反例 3：15 分钟折叠组夹心人类编辑导致「整组回滚」静默冲毁人工修改

- **前置条件**：节点 `N` 当前版本为 `v12`。
- **触发路径**：
  1. `10:00`，令牌 `T1` 调用 `patch_node` 生成 `v13`；
  2. `10:03`，工作区所有者在 Web 编辑器中手动修改核心结论并保存为 `v14`；
  3. `10:05`，同一令牌 `T1` 再次调用 `patch_node` 生成 `v15`。
  4. 按 `PRD-04` §4.3（`L619–L621`）“同一 `token_id` 在 15 分钟滚动窗口内对同一 `node_id` 的连续变更聚合为一张折叠卡片”，系统将 `T1` 的变更聚合展示为 `v12 → v15`。
  5. 所有者点击 `PRD-04` §5.4 `EC-06`（`L741`）的「回滚至整组变更前（`v12`）」。此时 `PRD-04` §4.6（`L683`）与 §5.1（`L703`）仅做**前端校验** `current_revision > revision_after`（当前 `15 > 15` 为假），**不触发二次确认**，直接以 `v12` 覆盖生成 `v16`，**工作区所有者在 `v14` 的人工修改被静默回滚丢失**。

### 反例 4：并发 `periodic_append` 空行竞态与 `patch_node` 多操作行号漂移/代码块误改

- **触发路径 A（并发首次创建周期节点）**：两个定时巡检代理在 `00:00:00.010` 同时调用 `periodic_append(space_id=S, period_key="2026-12-25", create_if_missing=true, dedupe_key="run-1")`（省略 `expected_revision`）。`PRD-04` §5.1（`L702`）依赖 `SELECT ... FOR UPDATE` 串行化，但数据库中尚不存在该周期节点行，行锁无法锁定空集；且文档未定义 `(space_id, parent_id, period_key)` 唯一索引与 `INSERT ... ON CONFLICT` 语义，两事务同时插入，**产生两篇重复的当日日志节点**。此外，文档未规定 `dedupe_key` 存储位置（若写入 Markdown 注释，则直接违反 `PRD-02` §3.2 零专有注释红线）。
- **触发路径 B（多操作行号漂移与代码块伪标题）**：代理单次调用 `patch_node` 传入 2 个操作：`op[0]` 向第 10 行章节追加 6 行文本；`op[1]` 使用 `mode: "lines", start_line: 40, end_line: 45` 替换文末表格；同时文档第 25 行的 Python 围栏代码块内含注释 `# 结论`。由于 `PRD-04` §2.4（`L367–L384`）既未规定多操作是共享初始 `expected_revision` 行号坐标还是动态递增坐标，也未明确标题解析器必须忽略围栏代码块内的 `#` 注释行，导致 `op[1]` 误删偏移 6 行后的无关段落，或将代码块内注释误识别为重复标题。

---

## 三、问题清单（按高 / 中 / 低分级）

### 高严重级别（High — 阻塞合入）

#### [H-1] AI 写入模型与总纲 `PRD-00` 存在架构级冲突，且导致已公开节点绕过人工审阅即刻外泄

- **章节定位**：`04-ai-native-and-mcp.md` §0.2（`L27`）、§2.4（`L361–L431`）、§4.4（`L631–L657`）、§4.6（`L681–L685`）；对照 `00-master-prd.md` §4.1（`L175`）、§6.2 `AC-M2-03`（`L398–L402`）
- **触发条件与后果**：
  - `00-master-prd.md` 定义的是「提案队列（`agent_proposals`）→ 所有者显式批准后写入新 `Revision`」的前置审批模型；`PRD-04` 定义的是「MCP 直接提交新 `Revision` → 事后在 Agent Inbox 审阅或回滚」的直接写入模型。
  - 若不统一并补齐边界，在直接写入模式下，任何带有活跃 `PublicShare` 或启用可读镜像的节点一旦被 AI 写入（含提示注入诱导写入），未经人类审阅的内容会瞬间暴露至公网与外部同步目录。
- **最小修复方案**：
  1. 在 `PRD-00` 与 `PRD-04` 之间明确架构唯一真相：
     - **方案 A（推荐，兼顾效率与安全）**：采用分级写入策略——普通私有草稿默认允许经乐观锁直写并进入事后审阅收件箱（同步修订 `PRD-00` §4.1 与 `AC-M2-03` 对齐）；但对**存在活跃 `PublicShare` 的节点**或**空间开启「AI 修改需审批后生效（`require_approval_for_mcp_writes`）」**的场景，强制落入 `AgentProposal` 草案队列，待人类点击「采纳合并」后才提交新 `Revision` 并对外可见。
     - **方案 B**：全面对齐 `PRD-00`，将 `patch_node` / `publish_html_artifact` 改为默认提交草案提案，仅 `periodic_append` 可按空间策略白名单免审直写。
  2. 明确可读镜像与分享网关对未审阅变更的可见性策略，补齐对应的端到端验收用例。

#### [H-2] 受控外发工具契约与 `PRD-05` 严重冲突，且高敏审批流存在 TOCTOU 与密码暂存漏洞

- **章节定位**：`04-ai-native-and-mcp.md` §2.3（`L227–L231`）、§2.6（`L499–L531`）、§4.6（`L687`）、§5.3（`L718–L725`）、§6.1 `AC-05`（`L799–L809`）；对照 `05-sharing-and-external-publishing.md` §1.2（`L30–L31`）、§2.2.1（`L64–L77`）、§3.2（`L175–L184`）、§6.3、§7.3（`L631–L634`）
- **触发条件与后果**：
  1. **突破单节点分享隔离**：`PRD-04` 凭空引入 `allow_share_subtree` 与 `create_share_link(include_children)`，与 `PRD-05` 单节点隔离不变量直接冲突。
  2. **安全默认值倒挂**：`PRD-05` 规定 `require_human_approval_for_mcp_egress` 默认值为 `true`（默认封闭），而 `PRD-04` 将其写为默认 `false` 的可选开关。
  3. **参数与策略校验缺失**：`create_share_link` 缺失对 `SpaceEgressPolicy.require_share_password`、`allow_raw_markdown_download`、`custom_slug`、`show_toc`、`allow_raw_download` 的校验与声明；`trigger_publish_target` 缺失核心必填参数 `action`（`draft | publish | unpublish`），且工具名与 `PRD-05` §7.3 不一致。
  4. **高敏审批流无状态机与安全约束**：未定义待审批请求实体的 `snapshot_revision` 锁定、超时过期（TTL）、批准瞬间的策略与令牌吊销重检，以及带密码分享在待审批期间的防明文落库机制（见反例 2）。
- **最小修复方案**：
  1. 删除 `allow_share_subtree` 与 `include_children`（或统一先在 `PRD-05` 正式立项子树分享及隔离威胁模型后再引入，严禁在 `PRD-04` 单边开洞）。
  2. 统一 `require_human_approval_for_mcp_egress` 默认值为 `true`，补全 `create_share_link` 的 `require_share_password` / `allow_raw_markdown_download` 强校验与 `trigger_publish_target` 的 `action: "draft" | "publish" | "unpublish"` 必填参数，并与 `PRD-05` §7.3 统一工具命名。
  3. 明确定义 `PendingEgressApproval` 契约：创建时即对 `password` 计算 `Argon2id` 哈希仅存 `password_hash`（严禁存明文）、锁定 `snapshot_revision`（默认有效期 `24h`）；人类点击「批准并执行外发」前，服务端必须重新执行 `EgressPolicyGuard`、校验目标节点未软删/未跨空间移动、若节点已有更新版本（`current_revision > snapshot_revision`）则明确提示按锁定版本外发或拒绝，并在发起 `McpToken` 已被吊销时展示高危拦截告警。

#### [H-3] 生命周期工具契约与 `PRD-03` 数据模型完全脱节，且缺失空间开关门控

- **章节定位**：`04-ai-native-and-mcp.md` §2.3 `list_lifecycle_items`（`L321–L331`）、§2.5 `capture_idea` / `update_lifecycle`（`L472–L497`）、§4.6（`L684`）、§6.1 `AC-04`（`L787–L797`）；对照 `03-lifecycle-management.md` §1.2（`L26–L30`）、§2.2（`L121–L141`）、§3.2（`L214–L231`）、§8.2（`L598–L604`）与 `01-workspace-and-node-core.md` §2.4（`L133–L137`）
- **触发条件与后果**：
  - `PRD-03` 的权威模型采用 `status`（`pool | active | paused | done | archived`）+ 空间自定义的 `item_type_id` + `stage_id` + `review_mode` + `is_pinned` + `revision`，**不包含 `priority` 或 `due_date`**，且 `tags` 属于 `Node` 而非 `NodeLifecycle`。
  - `PRD-04` 将 `stage` 与 `status` 混为一谈，虚构了 `priority`/`due_date`/`lifecycle_version`，缺失 `item_type_id`/`stage_id`、`paused`/`done` 状态、配置查询工具（`lifecycle_get_config`）与复盘打卡工具（`lifecycle_review_checkin`），且未校验空间 `lifecycle_enabled`（`enabled_modules.lifecycle`）开关。按此实现将直接触发数据库约束失败或绕过空间开关。
- **最小修复方案**：
  1. 以 `PRD-03` 为单一事实源（Single Source of Truth, SSOT），全面重构 §2.3/§2.5 生命周期工具契约：统一工具名与参数，新增只读 `get_lifecycle_config`（获取空间 `ItemType` 与 `LifecycleStage`），将 `capture_idea` / `update_lifecycle` 参数对齐 `status`、`item_type_id`、`stage_id`、`is_pinned`、`review_mode`、`expected_lifecycle_revision`，并补齐复盘确认操作（或独立 `checkin_lifecycle_review` 工具）。
  2. 所有生命周期读写工具前置校验目标空间生命周期模块开关，关闭时返回统一错误码（与 `PRD-01`/`PRD-03` 对齐，且不销毁底层数据）。
  3. 与 `PRD-03` §8.2 对齐能力名（统一采用 `PRD-04` 的独立 `lifecycle` 能力粒度并在 `PRD-03` 同步修正，避免 `write` 自动隐含生命周期修改权限）。

#### [H-4] 存在性探测侧信道、归档/回收站节点写保护缺失与传输层会话/来源校验缺口

- **章节定位**：`04-ai-native-and-mcp.md` §1.1（`L53–L66`）、§1.2.2（`L90–L98`）、§2.1.3（`L178, L180`）、§2.4（`L342, L361–L468`）、§2.6（`L513–L517`）、§6.1 `AC-01`（`L757`）
- **触发条件与后果**：
  1. **存在性探测侧信道**：`L90`、`L757` 允许对未授权空间返回“`ERR_NOT_FOUND` **或** `ERR_FORBIDDEN_SCOPE`”，若实现区分返回，攻击者可通过任意 `node_id`/`share_id` 枚举探测私密空间实体是否存在。
  2. **归档空间与软删除节点写保护缺失**：`PRD-01` §2.5 规定归档空间为只读冻结态、软删除空间立即剥离关联 MCP 令牌权限、软删除节点不可编辑；但 `PRD-04` 仅在 `create_node` 校验了 `parent_id` 未软删除，对已软删除节点或已归档/软删除空间调用 `patch_node`、`periodic_append`、`publish_html_artifact`、`create_share_link`、`trigger_publish_target`、`update_lifecycle` 均未定义拒绝语义。
  3. **传输层安全缺口**：`L63` 仅声明“在浏览器跨域场景下校验 `Origin` 白名单”，未覆盖本地回环部署（`Profile A`）下的恶意网页 DNS 重绑定（DNS Rebinding）防御（需对所有携带 `Origin` 请求头或非常规 `Host` 头的请求强制拦截）；且未规定 `Mcp-Session-Id` 必须与创建会话的 `token_id` 强绑定，存在跨令牌复用或固定会话 ID 风险。
- **最小修复方案**：
  1. 明确单一不可泄露策略：凡令牌对目标 `space_id`（或通过 `node_id`/`share_id` 反查得到的 `space_id`）不具备 `read` 权限，一律**唯一返回 `NOT_FOUND`**；仅当令牌至少具备该空间 `read` 权限但缺少 `write`/`lifecycle`/`share`/`publish` 时，才返回 `TOKEN_SCOPE_DENIED`。
  2. 在通用写前校验（Pre-Write Guard）中强制增加：目标空间 `status == 'active'`（归档返回只读错误，软删返回 `NOT_FOUND`）且目标节点 `deleted_at IS NULL`；补充空间软删除时实时剥离所有 `McpToken` 对该空间授权并中断相关 SSE 会话的联动规则。
  3. 明确 `/mcp` 传输层要求：只要请求携带 `Origin` 头即必须命中允许来源白名单，否则返回 `HTTP 403`；校验 `Host` 头匹配受信任实例主机；服务端将 `Mcp-Session-Id` 与 `token_id` 强绑定，令牌不匹配或已吊销时拒绝并返回 `HTTP 401`。

#### [H-5] `publish_html_artifact` 安全规格与 `PRD-02`/`05` 冲突，且 `periodic_append` 存在并发建节点竞态与去重存储缺口

- **章节定位**：`04-ai-native-and-mcp.md` §1.1（`L65`）、§2.4 `periodic_append`（`L433–L447`）、`publish_html_artifact`（`L449–L470`）、§5.1（`L702`）；对照 `02-dual-mode-editor-and-artifacts.md` §2.1、§6.2–6.3 与 `05-sharing-and-external-publishing.md` §5.3–5.4
- **触发条件与后果**：
  1. **HTML 产物契约与安全校验断层**：`PRD-04` 定义的 `csp_profile: "strict_self" | "sandbox_scripts"` 与 `PRD-02` 的 `"strict_offline" | "allow_https_media"` 枚举不一致；`publish_html_artifact` 信任入参 `content_type` 而未要求服务端魔数（Magic Bytes）校验，未检测仅大小写不同的路径冲突（如 `App.js` 与 `app.js`，破坏便携包导出至 Windows/macOS 文件系统的兼容性），未限制 Base64 解码后的单文件/总包解压字节上限及目录最大深度，也未约束 SVG 独立访问安全响应头。
  2. **`periodic_append` 并发建节点双写与 `dedupe_key` 持久化盲区**：省略 `expected_revision` 并发首次创建同一 `period_key` 节点时，`SELECT ... FOR UPDATE` 无法锁定尚不存在的行（见反例 4A）；同时文档未定义 `period_key` 与 `dedupe_key` 的数据库存储模型（严禁把 `dedupe_key` 作为隐藏注释写入 Markdown 正文，否则破坏 `PRD-02` §3.2 零专有语法原则）。
- **最小修复方案**：
  1. 对齐 `PRD-02` 的 `csp_profile` 枚举（默认 `strict_offline`），并显式声明 `publish_html_artifact` 复用 `PRD-02` §6.2 的全套服务端校验（魔数嗅探、大小写归一化冲突检测、NUL/控制字符/反斜杠拦截、解码后累计字节上限与目录深度 `<= 10` 上限、SVG 防脚本策略）。
  2. 为 `periodic_append` 明确独立数据库索引与幂等表：通过 `node_period_bindings(space_id, parent_scope_id, period_key)` 唯一约束配合 `INSERT ... ON CONFLICT DO NOTHING` + 重查行锁消除首次并发双建竞态；通过独立的 `node_append_dedupe(node_id, dedupe_key)` 唯一表实现去重，保持 Markdown 正文零专有注释污染。

---

### 中严重级别（Medium — 需在设计冻结前修订）

#### [M-1] `patch_node` 多操作行号坐标系未定义且标题解析未豁免围栏代码块

- **章节定位**：`04-ai-native-and-mcp.md` §2.4 `patch_node`（`L367–L408`）、§5.4 `EC-03`（`L738`）
- **触发条件与后果**：单次请求允许传入 `1..20` 个 `PatchOperation`，并混用 `heading` 与 `lines` 模式。文档未定义前序操作增删行后，后续操作的行号与 `occurrence` 是否基于原始文档快照坐标，也未声明标题扫描必须基于标准 GFM 抽象语法树（Abstract Syntax Tree, AST）跳过围栏代码块与缩进代码块内的 `#` 文本（见反例 4B），极易造成静默错位修改。
- **最小修复方案**：
  1. 规定单次 `patch_node` 内所有操作的目标区间均基于 `expected_revision` 的原始 AST/行号快照一次性解析：若任意两个操作的目标行区间发生重叠，整个事务直接拒绝并返回验证错误；解析无重叠后按文档**自底向上（行号降序）**原子应用，彻底消除行号漂移。
  2. 明确标题路径与锚点提取必须通过标准 CommonMark/GFM 解析器完成，严格忽略围栏代码块、缩进代码块及行内代码中的 `#` 符号。

#### [M-2] 「15 分钟折叠组」未按人类介入切分，且回滚保护仅置于前端

- **章节定位**：`04-ai-native-and-mcp.md` §4.3（`L619–L623`）、§4.6（`L683`）、§5.1（`L703`）、§5.4 `EC-06`（`L741`）
- **触发条件与后果**：如反例 3 所示，仅按 `(token_id, node_id, 15min)` 聚合会在同一折叠组内跨越人类或其他令牌插入的修订；叠加回滚冲突检查仅写在前端（`L703`），会导致“整组回滚”或并发回滚静默覆盖人类刚保存的编辑。
- **最小修复方案**：
  1. 修改折叠分组不变量：仅当同一 `token_id` 对同一 `node_id` 在 `15 分钟` 窗口内产生的修订版本号**严格连续（无其他作者或人类修订插入，且全部条目仍处于未决状态）**时才允许聚合为折叠组；一旦中间插入人类编辑或其他令牌修订，强制断开为新卡片。
  2. 回滚接口改为服务端强制乐观锁：`POST /api/v1/nodes/{node_id}/revert` 必须接收 `expected_revision` 与 `target_revision`；若服务端当前 `revision != expected_revision`，一律返回 `409 REVISION_CONFLICT` 及差异摘要，由前端引导二次确认后重发。

#### [M-3] 跨模块错误码、实体字段、路由前缀、Agent Inbox 落位与里程碑规划存在系统性冲突

- **章节定位**：`04-ai-native-and-mcp.md` §2.1.3（`L172–L189`）、§2.3（`L250, L284, L319`）、§3.1（`L544`）、§4.1（`L573–L574`）、§6.2（`L837–L844`）
- **触发条件与后果**：
  1. **错误码割裂**：`PRD-04` 使用 `ERR_*` 自定义命名，与 `00-master-prd.md` §4.5 注册的跨模块标准码（`TOKEN_SCOPE_DENIED`、`SPACE_EGRESS_FORBIDDEN`、`REVISION_CONFLICT`）及 `PRD-05` 错误码不统一。
  2. **路由前缀冲突**：`PRD-04` 深链接使用 `/s/{space_slug}/n/{node_ulid}`，与 `PRD-05` 公开分享网关路径 `/s/{key}` 共享 `/s/` 前缀，在 `Profile C`（全公网同域或共享反代）部署下极易产生路由碰撞或误将私有路径暴露至公开路由组。
  3. **Agent Inbox 入口位置冲突**：`00-master-prd.md` §5.2 明确将 Agent Inbox 挂在 **左侧 `42px` 停靠导轨**（全局跨空间队列），右侧 `42px` 导轨仅承载当前文档的检视面板（评论/Diff 等）；而 `PRD-04` §4.1 把全局审阅收件箱移到了 **右侧 `42px` 停靠导轨**。
  4. **字段命名漂移**：`node_type`（`PRD-04`）vs `kind`（`PRD-00`/`01`）vs `node_kind`（`PRD-02`/`03`）；`author_type: human`（`PRD-04`）vs `owner`（`PRD-00`）vs `user`（`PRD-02`/`03`）。
  5. **里程碑归属倒置**：`PRD-04` §6.2 将 MCP 核心塞进 `M1`、把生命周期 MCP 延至 `M3`，直接违背 `00-master-prd.md` §6.1（`M1` 纯文档核心、`M2` 生命周期 + MCP/Agent Inbox、`M3` 受控外发）。
- **最小修复方案**：
  1. 全文错误码对齐 `PRD-00` §4.5 与 `PRD-05` 主注册表，新增专属码（如 `AMBIGUOUS_TARGET`、`IDEMPOTENCY_MISMATCH`）统一去掉不一致的 `ERR_` 前缀并回填至 `PRD-00` 总表。
  2. 将主工作区深链接路径前缀与公开分享 `/s/{key}` 彻底隔离（建议主工作区统一为 `/w/{space_slug}/n/{node_ulid}`，并同步修正 `PRD-03` §4.2 中的引用）。
  3. 明确界面分工对齐 `PRD-00`：左侧 `42px` 导轨提供全局「Agent Inbox」视图入口与未读计数；右侧 `42px` 导轨 + `288px` 面板承载当前打开文档的「审阅上下文与行内评论」，点击 Inbox 条目或深链接时打开文档并自动展开右侧当前文档审阅面板。
  4. 统一采用单一规范字段名（如 `node_kind`、`author_type` 枚举），并将 §6.2 里程碑表严格对齐 `PRD-00` 的 `M1–M4` 分期。

#### [M-4] 缺失树深度护栏、大树分页遍历序规范与跨空间反向链接脱敏规则

- **章节定位**：`04-ai-native-and-mcp.md` §2.3 `list_tree`（`L240–L250`）、`get_node`（`L265–L309`）、§2.4 `create_node`（`L337–L359`）；对照 `01-workspace-and-node-core.md` §3.2（`L190`）、§4.2（`L296`）
- **触发条件与后果**：
  1. `create_node` 未声明遵循 `PRD-01` 的 `MAX_TREE_DEPTH = 32` 约束，循环调用的代理可构造超深树导致客户端与递归查询退化。
  2. `list_tree` 同时提供 `max_depth` 与 `limit`/`cursor`，但未定义遍历顺序与分页边界（若按固定 `limit` 截断递归 JSON，可能导致子节点失去父节点上下文或游标漏读）。
  3. `get_node(include_backlinks=true)` 未声明跨空间权限隔离规则：若 Space B 的私密文档引用了 Space A 的节点，仅获授 Space A `read` 权限的令牌可能通过反链读取到 Space B 私密文档的标题与摘录（直接违背 `PRD-01` §4.2）。
- **最小修复方案**：
  1. 在 `create_node` 前置校验中补齐树深度上限校验（超限返回 `NODE_MAX_DEPTH_EXCEEDED` / `422`）。
  2. 将 `list_tree` 明确为按 `(sort_order ASC, id ASC)` 确定性前序遍历返回扁平带 `parent_id` 与 `depth` 的节点列表（或按单层 `parent_id` 懒加载分页），明确游标边界无丢节点、无重复。
  3. 在 `get_node` 的 `include_backlinks` 契约中强制对齐 `PRD-01` §4.2：对端节点不在当前令牌授权空间内时，严禁返回对端标题、空间名与上下文摘录，仅返回 `{ "node_id": "...", "access": "restricted" }`（或直接过滤隐藏）。

#### [M-5] 局部过度设计项与可验证验收标准（AC）关键盲区

- **章节定位**：`04-ai-native-and-mcp.md` §1.2.3（`L105–L106`）、§1.3（`L108–L119`）、§2.6（`L527–L529`）、§4.2.2（`L605`）、§6.1 `AC-01`–`AC-08`（`L751–L836`）
- **触发条件与后果**：
  1. **过度设计候选**：
     - 面向单用户个人自托管工作区（`PRD-00` 明确非多租户 SaaS），§1.3 设计了 3 类工具 × 3 种限流档位 × 双维度（令牌 + IP）的 9 组独立令牌桶矩阵并在 M4 单列“档位管理”，运维与测试成本不成比例；
     - `trigger_publish_target` 的 `dry_run` 宣称校验“模板”与“Target 声明式 Schema”（`L527–L528`），但 `PRD-05` 中 `PublishTarget` 并无模板或自定义字段 Schema 概念，属于虚构契约；
     - `InlineComment` 同时引入 4 种锚点类型与前后文 32 字符指纹模糊重锚算法（`L605`、`L671`），未给出确定性匹配与失效阈值，复杂度高且不可测试；
     - 每次 `patch_node` / `periodic_append` 均强制自动创建一条独立 `InlineComment`（`L427, L669`），高频自动化写入会淹没真正的人工批注。
  2. **验收标准关键盲区**：
     - 缺失「人类未保存编辑草稿期间，Agent 写入新版本时编辑器不静默覆盖草稿」的端到端验收用例；
     - 缺失「未登录点击深链接后安全回跳且拦截跨站开放重定向（如 `return_to=//evil.com`）」的验收用例；
     - 缺失「并发首次 `periodic_append` 同一 `period_key` 仅建单节点」与「归档空间/软删除节点拒绝写入」的验收用例；
     - `AC-01`（`L757`）存在“返回 `ERR_NOT_FOUND` 或 `ERR_FORBIDDEN_SCOPE`”的模糊断言，无法稳定自动化验证。
- **最小修复方案**：
  1. **精简过度设计**：限流收敛为「每令牌两类配额（读 / 写与外发）+ 每 IP 防滥用全局兜底」，提供默认阈值与实例级覆盖即可；删除 `trigger_publish_target` 中虚构的模板校验与未定义 `extra_metadata` Schema（改为仅传递符合 `PRD-05` 的 `action` 与 `revision`）；将 `summary` 默认展示在 `AgentActivity` 审阅卡片中，仅当人类或显式审阅回复发起讨论时才生成 `InlineComment` 线程，并将锚点收敛为「标题路径 + 起始行提示 / HTML 产物文件名」。
  2. 补齐上述 4 项缺失的 Given/When/Then 验收用例，并将 `AC-01` 改为单一确定性错误码断言；补充令牌宽限期轮换的数据模型字段（`rotated_from_token_id`）及手动吊销独立性说明。

---

### 低严重级别（Low — 建议优化）

#### [L-1] 未登录深链接回跳忽略浏览器不发送 URL Fragment（`#heading-slug`）至服务端的限制

- **章节定位**：`04-ai-native-and-mcp.md` §3.2（`L563`）
- **触发条件与后果**：HTTP 协议规定 URL 中的 `#heading-slug` 片段仅存在于浏览器端，不会随请求发送至服务端。若认证拦截在服务端以 `HTTP 302` 完成，服务端无法读取 `#heading-slug`，导致登录后定位锚点丢失。
- **最小修复方案**：明确未登录深链接的 `return_to` 捕获由前端路由守卫读取完整 `pathname + search + hash` 后编码传递（或在登录前写入同源 `sessionStorage` 并在登录回调校验后消费），同时在服务端与前端双重校验 `return_to` 必须为严格同源相对路径（以单 `/` 开头且非 `//`），防止开放重定向漏洞。

#### [L-2] 首次出现英文术语格式与令牌吊销时效口径未完全统一

- **章节定位**：`04-ai-native-and-mcp.md` §0.1（`L14`）、§1.2.3（`L105`）、§6.1 `AC-01`（`L759`）等
- **触发条件与后果**：`L105` 要求令牌吊销后 `100ms` 内返回 `401`，而 `AC-01`（`L759`）表述为活跃 SSE 连接 `1s` 内断开且未说明“吊销写库与同步缓存失效完成后再返回吊销成功”的确定性验收口径；部分英文术语（如 `ULID`、`GFM`、`SPI`、`JSON-RPC`、`MIME`）在首次出现时未统一遵循「中文（English）」写法。
- **最小修复方案**：将吊销生效契约统一为确定性同步语义（吊销接口在数据库提交且本地/共享认证缓存同步失效后返回 `200`，其后任意新 `POST /mcp` 请求即刻返回 `HTTP 401`，活跃 SSE 连接在 `<= 1s` 内由服务端主动断开）；通读全文补全首次出现英文工程术语的中文全称标注。

---

## 四、跨模块一致性核查表

| 核查维度 | `PRD-04` 当前定义 | 耦合模块权威定义 | 一致性状态 | 修订方向 |
| :--- | :--- | :--- | :---: | :--- |
| **AI 写入与审阅时机** | `patch_node` 直接递增 `revision` 写主表，事后 Inbox 审阅/回滚（§2.4、§4.4） | `PRD-00` §4.1 / AC-M2-03：先写入 `agent_proposals` 草案，人类 Approve 后再提交 `Revision` | **冲突（高）** | 统一为明确的分级策略（私有节点直写 vs 已公开/受保护节点强制草案审批），双向同步 `PRD-00` 与 `PRD-04` |
| **生命周期实体与状态机** | `stage` 混作状态，含 `priority`/`due_date`/`tags`/`lifecycle_version`，缺空间开关校验（§2.5） | `PRD-03` §2.2 / §3.2：`status` + 必填 `item_type_id`/`stage_id` + 复盘周期 + `revision` + `lifecycle_enabled` 开关 | **冲突（高）** | 以 `PRD-03` 为 SSOT 重写 `PRD-04` 生命周期工具并补齐空间开关门控与配置查询工具 |
| **公开分享子树与密码策略** | 引入 `allow_share_subtree`、`include_children`；漏掉 `require_share_password` 与 `allow_raw_markdown_download`（§2.6） | `PRD-05` §1.2 / §2.2.1：严格单节点隔离（无子树分享字段）；强制校验 `require_share_password` 等 | **冲突（高）** | 移除 `allow_share_subtree`/`include_children`，补齐 `PRD-05` 全量出站策略字段校验 |
| **高敏 MCP 外发审批默认值** | 示例与正文中默认为 `false`（可选开启）（§2.3 `L231`、§5.3 `L724`） | `PRD-05` §2.2.1（`L73`）：`require_human_approval_for_mcp_egress` 默认 `true` | **冲突（高）** | 统一为默认 `true`（默认封闭），并补全待审批实体的版本锁定、重检与密码哈希暂存语义 |
| **外部发布工具契约** | `trigger_publish_target` 无 `action` 参数，含未定义的 `dry_run` 模板与 `extra_metadata` Schema（§2.6） | `PRD-05` §6.3 / §7.3：必填 `action`（`draft`/`publish`/`unpublish`），工具名 `budde_trigger_external_publish` | **冲突（高）** | 补齐必填 `action`，移除虚构模板校验，与 `PRD-05` 统一工具名称 |
| **HTML 产物 CSP 档位与校验** | `csp_profile: "strict_self" \| "sandbox_scripts"`；仅做基础路径与 MIME 白名单（§2.4） | `PRD-02` §2.1 / §6.2–6.3：`csp_profile: "strict_offline" \| "allow_https_media"` + 魔数/大小写冲突/解压配额/SVG 沙箱 | **冲突（高）** | 统一枚举名称与默认 `strict_offline`，完整复用 `PRD-02` 产物包安全校验链路 |
| **跨空间反链与归档空间规则** | `get_node(include_backlinks)` 未脱敏跨空间反链；未拦归档/软删空间写操作（§2.3–2.4） | `PRD-01` §2.5 / §4.2：归档空间只读；软删空间剥离 Token；跨空间反链仅返回 `restricted` | **缺失（高/中）** | 补齐写前空间状态/软删校验及反链最小权限脱敏规则 |
| **标准错误码体系** | 自定义 `ERR_*` 前缀（`ERR_EGRESS_POLICY_BLOCKED` 等）（§2.1.3） | `PRD-00` §4.5 与 `PRD-05`：`SPACE_EGRESS_FORBIDDEN`、`TOKEN_SCOPE_DENIED`、`REVISION_CONFLICT` 等 | **冲突（中）** | 全仓收口至 `PRD-00` 统一错误码注册表 |
| **深链接路径前缀** | `{origin}/s/{space_slug}/n/{node_ulid}`（§3.1） | `PRD-05` §4.1–4.2：公开分享网关路径 `/s/{key}` | **冲突（中）** | 主工作区深链改用 `/w/{space_slug}/n/{node_ulid}` 避免 `Profile C` 路由碰撞 |
| **Agent Inbox 界面布局落位** | 置于 **右侧 `42px` 停靠导轨**（§4.1、`AC-07`） | `PRD-00` §5.2：Agent Inbox 位于 **左侧 `42px` 停靠导轨**，右侧仅放文档检视面板 | **冲突（中）** | 对齐 `PRD-00` 布局基线：左侧导轨放全局 Inbox，右侧面板放当前文档审阅/评论 |
| **节点类型与作者字段名** | `node_type`、`author_type: human`（§2.3） | `PRD-00`/`01` 用 `kind`/`owner`，`PRD-02`/`03` 用 `node_kind`/`user` | **冲突（中）** | 全仓统一核心 DTO 字段名（建议统一 `node_kind` 与 `author_type: owner \| agent \| system`） |
| **里程碑演进映射** | MCP 核心在 `M1`，生命周期 MCP 在 `M3`（§6.2） | `PRD-00` §6.1：`M1` 文档核心、`M2` 生命周期 + MCP/Inbox、`M3` 分享与外发 | **冲突（中）** | 将 `PRD-04` §6.2 严格对齐 `PRD-00` 的 `M1–M4` 交付划分 |
| **Shift Left L0–L2 纯净度** | 零私有主机/域名/闭源笔记泄露 | `PRD-00` §1.2：公共开源核心零私域耦合 | **通过** | 保持现状 |

---

## 五、需要产品与架构拍板的取舍项

1. **AI 写入生效模式（关联 H-1）**：针对“普通私有文档”是否保留 `PRD-04` 的「乐观锁直写 + 事后审阅与回滚」体验，而仅对「已开启活跃公开分享的文档」或「显式开启前置审批的空间」强制走 `PRD-00` 的 `AgentProposal` 草案队列？还是全部写作工具统一改为前置提案模式？
2. **MCP 工具命名规范（关联 H-2、H-3）**：全局 MCP 工具是否统一加 `budde_` 前缀（如 `PRD-05` 的 `budde_create_public_share`）还是保持无前缀简短动词（如 `PRD-04` 的 `create_share_link`、`patch_node`）？需在 `PRD-00`/`03`/`04`/`05` 四份文档中一次性定案。
3. **工作区深链接路由前缀（关联 M-3）**：将主工作区深链接从 `/s/{space_slug}/n/{node_ulid}` 调整为 `/w/{space_slug}/n/{node_ulid}`（与公开分享 `/s/{key}` 物理错开）时，需同步修订 `PRD-03` §4.2 中的路径示例。

---

## 二轮独立复核与放行结论（Round 2 Re-Verification）

> **复核对象**：[`docs/prd/04-ai-native-and-mcp.md`](../../prd/04-ai-native-and-mcp.md)（修订后共 972 行）  
> **复核方式**：直接全量重读修订后文档原文，并结合正则扫描逐条核验全部高/中/低问题、4 个蓝方反例、开源纯净度与新引入回归风险（不采信修订摘要声明）。

### 1. 逐项关闭核查表

| 编号 | 原严重级别 | 复核定位（修订后 `04-ai-native-and-mcp.md`） | 处置结论 | 核验依据（已核实） |
| :--- | :---: | :--- | :---: | :--- |
| **H-1** | 高 | §0.1–0.3、§2.1.3、§2.4、§4.2.2、§4.4、§4.6、§5.3、`AC-05` | **已关闭** | 已建立确定性分级写入模型：存在活跃 `PublicShare` 的节点、开启 `require_approval_for_mcp_writes` 的空间或显式传 `submit_as_proposal: true` 均强制写入 `AgentProposal`，未合入前对公开分享网关与可读镜像完全不可见；采纳合并强制执行 `base_revision` 乐观锁校验，反例 1 已闭合 |
| **H-2** | 高 | §2.3、§2.6、§4.2.3、§4.6、`AC-05` | **已关闭** | 已彻底移除 `allow_share_subtree` 与 `include_children`（全文扫描 0 残留）；`require_human_approval_for_mcp_egress` 默认统一为 `true`；补全 `create_share_link` 全量策略校验、`trigger_publish_target` 必填 `action` 与 `get_node_egress_status`；`PendingEgressApproval` 已明确 `snapshot_revision` 锁定、`24h` TTL、创建即 `Argon2id` 哈希存储及批准前 5 项防 TOCTOU 重检，反例 2 已闭合 |
| **H-3** | 高 | §2.2–2.3、§2.5、§4.6、`AC-04` | **已关闭** | 已以 `PRD-03` 为 SSOT 重写生命周期工具（移除虚构的 `priority`/`due_date`/`lifecycle_version`，全文扫描 0 残留），补齐 `get_lifecycle_config` 与 `checkin_lifecycle_review`，全面对齐 `status`/`item_type_id`/`stage_id`/`review_mode`/`expected_lifecycle_revision` 及 `Space.enabled_modules.lifecycle` 门控（`LIFECYCLE_DISABLED_IN_SPACE`） |
| **H-4** | 高 | §1.1、§1.2.2–1.2.3、§2.1.4、§2.1.6、§5.4、`AC-01`、`AC-09` | **已关闭** | 未授权空间统一且唯一返回 `NOT_FOUND`（消除存在性侧信道）；写前守卫补齐归档空间（`SPACE_ARCHIVED_READONLY`）、软删空间（`NOT_FOUND`）与回收站节点（`NODE_TRASHED`）拦截及空间软删剥离令牌联动；传输层强制校验 `Host` 白名单、任意携带 `Origin` 白名单（`403`）及 `Mcp-Session-Id` 与 `token_id` 强绑定 |
| **H-5** | 高 | §2.4、§5.1、`AC-03` | **已关闭** | `publish_html_artifact` 的 `csp_profile` 已对齐 `"strict_offline" \| "allow_https_media"`（默认 `strict_offline`），并补全魔数校验、大小写路径冲突检测、流式 Base64 解码上限、目录深度 `<= 10` 及 SVG 防脚本策略；`periodic_append` 已定义 `node_period_bindings`（`UNIQUE NULLS NOT DISTINCT` + `ON CONFLICT DO NOTHING` + 行锁）与独立 `node_append_dedupe` 表，彻底消除并发双建与正文注释污染，反例 4A 已闭合 |
| **M-1** | 中 | §2.4 `patch_node`、§5.4 `EC-03`、`AC-02` | **已关闭** | 明确单次多操作基于 `expected_revision` 原始快照一次性解析、区间重叠整事务拒绝、无重叠按行号降序自底向上原子应用；标题解析强制走 CommonMark/GFM AST 并豁免围栏/缩进代码块与行内代码，反例 4B 已闭合 |
| **M-2** | 中 | §4.3、§4.6、§5.1、§5.4 `EC-06`、`AC-07` | **已关闭** | 15 分钟折叠组限定为版本号严格连续、无人类或其他令牌插入且均未决时方可聚合，遇人类编辑强制断开；回滚下沉至服务端强制乐观锁接口 `POST /api/v1/nodes/{node_id}/revert`（必填 `expected_revision`、`target_revision` 与覆盖确认守卫），反例 3 已闭合 |
| **M-3** | 中 | §2.1.1–2.1.2、§2.1.6、§2.2、§3.1、§4.1、§6.2 | **已关闭** | 全部 `ERR_*` 残留已清除并收口至 `PRD-00`/`03`/`05` 标准错误码；工作区深链接改用 `/w/{space_slug}/n/{node_ulid}` 与 `/s/{key}` 物理隔离；全局 Agent Inbox 回归左侧 `42px` 导轨，右侧 `288px` 聚焦当前文档审阅；字段名统一为 `node_kind` 与 `author_type`；§6.2 里程碑严格对齐 `PRD-00` 的 `M1–M4` |
| **M-4** | 中 | §2.1.4、§2.3 `list_tree`/`get_node`、§2.4、`AC-02`、`AC-09` | **已关闭** | 新建与挂载节点强制校验 `MAX_TREE_DEPTH = 32`；`list_tree` 明确按 `(sort_order ASC, id ASC)` 前序遍历输出扁平列表与路径栈游标；`get_node(include_backlinks=true)` 强制将未授权空间反链脱敏为 `{ "node_id": "...", "access": "restricted" }` |
| **M-5** | 中 | §1.2.1、§1.2.3、§1.3、§2.6、§4.2.4、§4.5、§6.1 `AC-01`–`AC-09` | **已关闭** | 限流已收敛为每令牌两类配额 + 来源 IP 全局兜底；补齐 `rotated_from_token_id` 与独立吊销语义；移除虚构 `dry_run` 模板与未定义 `extra_metadata` Schema；`summary` 直接展示于审阅卡片，行内评论按需发起并收敛为两类确定性锚点；补齐人机草稿保护、开放重定向拦截、并发周期建节点、归档/回收站写保护与反链脱敏全部定量验收用例 |
| **L-1** | 低 | §3.2、`AC-06` | **已关闭** | 已明确由前端路由守卫捕获完整 `pathname + search + hash` 并在前后端双重校验同源相对路径防开放重定向 |
| **L-2** | 低 | §1.2.3、`AC-01` 及全文术语 | **已关闭** | 令牌吊销已统一为写库与同步失效缓存后返回 `200`、随后新请求即刻 `401` 且活跃 SSE `<= 1s` 断开的确定性口径；首次出现英文术语已补齐「中文（English）」标注 |

### 2. 回归与纯净度复核

- **L0–L2 开源纯净度**：对修订后 972 行全文执行扫描，**0 处**私域/专有敏感词残留，通过。
- **旧定义残留扫描**：`ERR_`、`allow_share_subtree`、`include_children`、`priority`、`due_date`、`lifecycle_version`、`strict_self`、`sandbox_scripts`、`node_type`、`/s/{space_slug}`、`extra_metadata`、`dry_run`、`100ms` 均已完全清零，无半截修改引发的自相矛盾。
- **跨文档联动提示（非 `PRD-04` 阻塞项）**：`PRD-04` 已完成自身收敛并建立 MCP 工具命名、`/w/` 深链前缀与分级写入的清晰契约；后续进入全仓跨文档同步或技术设计阶段时，需顺带将 `PRD-00`（§4.1/`AC-M2-03` 分级写入表述）、`PRD-03`（§4.2 深链前缀示例与 §8.2 工具名映射）及 `PRD-05`（§2.2.1 可选 `require_approval_for_mcp_writes` 字段与 §7.3 工具名映射）同步对齐。

### 3. 最终门禁结论

- **剩余高严重级别问题（`remaining_high`）**：`0`
- **剩余中严重级别问题（`remaining_medium`）**：`0`
- **最终门禁状态**：**`APPROVED`**（允许进入后端/前端技术规格设计与实施阶段）
