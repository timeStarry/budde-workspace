# 独立对抗评审报告：`PRD-05` 独立公开分享网关与外部发布契约

> **评审对象**：`docs/prd/05-sharing-and-external-publishing.md`（板块五：独立公开分享网关与外部发布契约 PRD）  
> **交叉核验基线**：`00-master-prd.md`、`01-workspace-and-node-core.md`、`02-dual-mode-editor-and-artifacts.md`、`04-ai-native-and-mcp.md`、`06-storage-sync-and-portability.md`  
> **评审方式**：红蓝对抗证伪（Red/Blue Adversarial Critique）+ 六维架构与安全审计  
> **评审结论**：**`CHANGES_REQUESTED`（存在 5 项高严重级别阻塞项与 6 项中严重级别问题，需收敛后方可进入研发实现）**

---

## 1. 评审结论、严重级别统计与六维审计总览

### 1.1 严重级别统计

| 严重级别 | 数量 | 定级说明 | 对应编号 |
| :--- | :---: | :--- | :--- |
| **高（合入阻塞）** | **5** | 协议级实现必然失效、安全防线可被绕过、状态机死锁或跨模块契约互斥导致无法集成 | `H-01`, `H-02`, `H-03`, `H-04`, `H-05` |
| **中（需修复）** | **6** | 并发写偏斜竞态、边界状态未闭合、安全加固遗漏、无表支撑的预期承诺与验收用例缺口 | `M-01`, `M-02`, `M-03`, `M-04`, `M-05`, `M-06` |
| **低（建议优化）** | **2** | 密码强度下限偏弱、辅助字段优先级与日志清理边界表述细化 | `L-01`, `L-02` |
| **合计** | **13** | 只要存在任意高或中严重级别问题，评审结论即为 `CHANGES_REQUESTED` | — |

### 1.2 事实核验与状态分层

- **已核实**：本文全部引用、章节定位、行号区间、跨模块字段与错误码冲突，以及开源纯净度全量关键词扫描结果，均基于直接读取目标 PRD 与五份关联 PRD 原文核验得出。
- **推断**：基于浏览器规范（RFC 6265bis Cookie 前缀规则、同源策略与内容安全策略 CSP 解析语义）、PostgreSQL 默认 `READ COMMITTED` 事务可见性规则及常见网络协议行为推导的失效路径。
- **待验证**：当前处于 PRD 规格评审阶段，尚无运行时代码与浏览器集成测试证据；所有修复方案落地后须通过第 10 节补充后的自动化验收用例实测验证。

### 1.3 六维审计结论摘要

| 审计维度 | 结论 | 核心判断 |
| :--- | :---: | :--- |
| **1. 状态机与边界闭合** | **不通过** | 外部发布更新失败会覆写既有线上 `synced` 状态、Worker 异常退出导致 `(node_id, target_id)` 永久锁死、节点软删未中断在途投递任务、`Space.status`（归档/软删）未接入分享网关、并发创建分享与策略收紧存在写偏斜竞态。 |
| **2. 过度设计与核心缺项** | **不通过** | 存在无数据表支撑的双密钥无停机轮换承诺、`allow_unpublish_on_existing` 悬空配置与无生命周期边界的 `retired_share_slugs`；同时缺失 `html_artifact` 外部发布载荷定义、投递队列租约回收与 `PublishTarget` 删除语义。 |
| **3. 左移（Shift Left）`L0–L2` 纯净度** | **通过** | 全文未出现任何私有主机环境、个人域名、专有笔记格式、定制博客平台或外部代理工具标识，领域定义保持 100% 通用开源纯净。 |
| **4. 跨模块契约一致性** | **不通过** | 与 `PRD-00`、`PRD-01`、`PRD-02`、`PRD-04` 在实体/表名、标准错误码、MCP 工具名、子树/定版分享范围、跨空间移动策略、策略收紧状态、HTML 沙箱 CSP 及里程碑划分上存在多处直接冲突。 |
| **5. 安全与威胁模型** | **不通过** | `__Host-` + `Path=/s/{key}` 导致 HTTPS 密码分享彻底不可用；独立沙箱子域归属分享主域存在 Cookie 投毒风险；Webhook 出站 SSRF 存在 DNS 重绑定（TOCTOU）与 `100.64.0.0/10`、`::ffff:0:0/96` 绕过；签名资产下载端点未入白名单且缺乏撤权即时失效；`POST /s/{key}/auth` 缺 CSRF 校验且全局失败锁闭易遭拒绝服务攻击。 |
| **6. 可验证验收标准** | **不通过** | `AC-1`–`AC-5` 结构清晰，但遗漏 HTTPS Cookie 真实链路、多文件 Artifact 相对 `fetch`/模块加载、DNS 重绑定 SSRF、并发策略竞态、空间删档即时 `410` 与 Worker 崩溃恢复等核心场景，且缺少即时吊销时延量化指标。 |

---

## 2. 蓝方证伪场景（Red/Blue Adversarial Counter-Examples）

以下 5 个具体反例均直接依据 `PRD-05` 现行条款构造，能够系统性击穿草案的核心功能、安全边界或状态不变量。

### 反例 1：HTTPS 生产环境下密码保护分享陷入 100% 无限重登死循环（协议规范击穿）

- **攻击/触发路径**：
  1. 系统部署在推荐的生产形态 `Profile B`（`https://share.example.com`），管理员为某篇敏感文档开启密码保护分享，生成短码 `aB3dE5fG7hJ9`。
  2. 外部访客访问 `GET https://share.example.com/s/aB3dE5fG7hJ9`，在密码门禁页输入正确密码并提交 `POST /s/aB3dE5fG7hJ9/auth`。
  3. 服务端按 `PRD-05 §4.3(3)`（L268–274）返回 `303 See Other` 并下发：
     `Set-Cookie: __Host-budde_share_aB3dE5fG7hJ9=<token>; HttpOnly; Secure; SameSite=Lax; Path=/s/aB3dE5fG7hJ9`
- **击穿结果**：
  - 依据互联网工程任务组标准 RFC 6265bis，凡以 `__Host-` 为前缀的 Cookie **必须**同时满足 `Secure`、省略 `Domain` 且 `Path=/`。携带 `Path=/s/aB3dE5fG7hJ9` 的 `__Host-` Cookie 会被 Chrome、Firefox、Safari、Edge 等全部现代浏览器**静默拒收**。
  - 浏览器跟随 `303` 重定向再次请求 `GET /s/aB3dE5fG7hJ9` 时不携带任何 Cookie，服务端再次返回密码门禁页，**所有 HTTPS 密码保护分享完全无法打开**。
  - **连锁安全隐患**：若实现者为绕过该故障而将前缀降级为 `__Secure-`，同时保留 `§1.2`（L52）与 `§5.1`（L320）设计的父子域名拓扑（`share.example.com` 与 `sandbox.share.example.com`），则当访客按 `§5.2`（L325）“独立沙箱全屏打开”直访恶意 HTML Artifact 时，恶意脚本在 `sandbox.share.example.com` 顶层上下文中可通过 `document.cookie = "__Secure-budde_share_xxx=malicious; Domain=share.example.com; Path=/s/xxx; Secure"` 实施跨子域 Cookie 投毒（Cookie Tossing）。

### 反例 2：多文件 HTML Artifact 在推荐的独立沙箱模式下必然加载失败，且撤回后渲染令牌仍可继续泄露内容

- **攻击/触发路径**：
  1. 管理员上传一个标准交互式数据报告 Bundle（包含 `index.html`、`./app.js`（ES Module）、`./data.json` 与 `./calc.wasm`），通过 `Profile B` 独立沙箱模式（`§5.1` L320）公开分享。
  2. 访客访问 `GET /s/{key}`，宿主壳页按 `§5.1` 加载 `<iframe sandbox="allow-scripts allow-downloads" src="https://sandbox.share.example.com/a/{ephemeral_render_token}/index.html">`；沙箱响应按 `§5.2`（L329）下发 `script-src 'self' ...; connect-src 'none'`。
  3. 与此同时，访客复制该 `ephemeral_render_token` URL，10 秒后管理员立即点击「吊销分享链接」或关闭空间 `allow_public_share`。
- **击穿结果**：
  - **功能击穿（双重自相矛盾）**：
    1. `iframe` 未设置 `allow-same-origin`，导致沙箱内文档获得不透明源（Opaque Origin `null`），`<script type="module" src="./app.js">` 的跨域资源共享（CORS）校验与 CSP `'self'` 匹配直接失败；
    2. `connect-src 'none'` 彻底拦截 `fetch('./data.json')` 与 `WebAssembly.instantiateStreaming(fetch('./calc.wasm'))`，令 `§5.3` 明文放行的 `.json` 与 `.wasm` 静态包资源无法被脚本读取，且与 `PRD-02 §6.3`（对多文件独立沙箱要求 `allow-same-origin` + `connect-src 'self' data: blob:`）直接冲突。
  - **安全不变量击穿**：若 `ephemeral_render_token` 按 `§5.1` 括号所述采用无状态 HMAC 签名路径且未强制实时回查数据库状态，则撤回链接或关闭空间策略后，持令牌访客在令牌有效期内仍可持续拉取完整 Artifact 内容，直接打破「即时 `HTTP 410 Gone`」核心安全承诺。

### 反例 3：Webhook 出站 SSRF 的 DNS 重绑定（TOCTOU）与内网网段绕过 + 签名资产端点 `404` 失效

- **攻击/触发路径**：
  1. **SSRF 击穿**：恶意配置或被劫持的外部发布目标使用自控域名 `rebind.attacker.example`（DNS `TTL=0`）。按 `PRD-05 §6.2(3)`（L382–389），服务端先执行一次 DNS 解析预检，攻击者 DNS 首次返回公网地址 `93.184.216.34` 通过预检；紧接着 HTTP 客户端发起真实连接执行第二次 DNS 解析，攻击者返回 `169.254.169.254`（云主机元数据服务）或 `127.0.0.1`。此外，若目标直接解析为 `100.64.0.10`（运营商级 NAT 网段，常用于私有组网内网服务）或 IPv4 映射 IPv6 地址 `::ffff:127.0.0.1`，均不在 `§6.2(3)` 的默认拒绝网段列表中，可直接穿透预检。
  2. **正常链路击穿**：合法外部 Webhook 收到 `§6.3`（L459）下发的 `download_url: "https://share.example.com/internal-signed-assets/{asset_id}?exp=...&sig=..."`，随即发起 `GET` 拉取文章配图。
- **击穿结果**：
  - 攻击者可绕过 SSRF 防线探测内网服务与元数据接口；
  - 合法 Webhook 消费者按 `§4.1`（L234–243）严格白名单访问 `/internal-signed-assets/*` 时必定收到 **`HTTP 404 Not Found`**，因为白名单中根本未注册该路由；即使事后放行该路由，若在 `asset_url_ttl_sec`（最高 `3600s`）窗口内管理员删除文档或撤回目标白名单，仅凭 `(asset_id, delivery_id, exp)` 签名仍可继续下载已被删除的私有图片。

### 反例 4：外部发布更新失败覆写线上存活态，叠加 Worker 异常退出导致永久 `409` 死锁

- **攻击/触发路径**：
  1. 文档 `N1` 的 `rev 10` 已成功发布至目标 `T1`（`ExternalPublication`: `sync_status = synced`, `published_revision = 10`, `remote_id = "post_9821"`）。
  2. 作者修改 `N1` 至 `rev 15` 并点击「更新发布」，入库变为 `sync_status = pending`。
  3. **分支 A（更新失败）**：远端接口因正文某 Frontmatter 字段超长返回 `HTTP 422`（不重试），Worker 按 `§6.5(3)` 将 `ExternalPublication.sync_status` 覆写为 `failed`。随后管理员从空间移除 `T1` 的发布白名单，系统按 `§3.3.2`（L209–214）检查 `sync_status IN ('pending', 'synced')` 时**漏检 `N1`**，未给出 `409` 预警，且将 `N1` 排除在“允许对既有 `synced` 记录执行一次性 `unpublish`”的规则之外，导致远端 `post_9821` 成为无法经系统下线的孤儿公开文章。
  4. **分支 B（进程中断）**：Worker 刚取出 `pending` 任务并在发出 HTTP 请求前因主机重启或内存溢出被终止。由于 `§6.5` 未定义任务租约超时与回收机制，`sync_status` 永久停留在 `pending`。作者之后每次重试发布均被 `§6.5(4)` 的并发互斥逻辑永久拦截返回 `HTTP 409 PUBLISH_IN_PROGRESS`。

### 反例 5：策略关闭与创建分享的并发写偏斜，导致重开策略时幽灵外链自动公网复活

- **攻击/触发路径**：
  1. 空间 `S2` 当前 `allow_public_share = true`。
  2. 在 PostgreSQL 默认 `READ COMMITTED` 隔离级别下，事务 T1（`POST /api/v1/nodes/{N}/shares`）与事务 T2（`PATCH /api/v1/spaces/{S2}/egress-policy`, `allow_public_share = false, cascade_action = "suspend"`）并发执行：
     - `t1`：T1 查询 `spaces.egress_policy` 读到 `allow_public_share = true`，通过 `EgressPolicyGuard`；
     - `t2`：T2 更新 `spaces.egress_policy` 为 `false`，并将当前已提交的所有 `active` 分享更新为 `suspended_by_policy`，随即提交；
     - `t3`：T1 插入新记录 `PublicShare(status = 'active')` 并提交（未触发任何锁冲突）。
  3. 此时数据库内出现矛盾态：`allow_public_share = false` 但存在一条 `status = active` 的分享记录。虽然当前网关运行时联查返回 `410`，但 30 天后管理员为分享另一篇新文档重新将 `S2` 的 `allow_public_share` 改为 `true`。
- **击穿结果**：
  - 该幽灵分享记录因为状态始终是 `active` 而非 `suspended_by_policy`，在空间重开分享开关的瞬间**未经任何人工勾选确认即自动对外恢复公开访问**，直接击穿 `PRD-05 §3.3.1` 与 `EC-02` 的“重开策略绝不自动暴露历史链接”安全不变量。

---

## 3. 问题清单（按严重级别分级）

### 高严重级别（High — 合入阻塞条件）

#### `H-01`：`__Host-` Cookie 前缀与 `Path=/s/{key}` 违反 RFC 6265bis，且沙箱域存在跨子域 Cookie 投毒风险
- **章节定位**：`§1.2`（L52）、`§4.3(3)`（L268–274）、`§5.1`（L320）、`§5.2`（L325）
- **触发条件与后果**：HTTPS 下响应 `Set-Cookie: __Host-budde_share_{short_code}=...; Path=/s/{key}` 被所有主流浏览器依据 RFC 6265bis 静默拒绝，导致密码保护分享在生产环境完全不可用；若改用 `__Secure-` 而继续将沙箱域部署为分享网关的子域（`sandbox.share.example.com`），顶层打开恶意 HTML Artifact 时可向 `Domain=share.example.com` 实施 Cookie 投毒。
- **最小修复方案**：
  1. 推荐拓扑中将沙箱域与分享网关域改为**无父子关系的并列子域或独立域**（如 `share.example.com` 与 `sandbox.example.com`，避免 `sandbox.share.example.com`）；
  2. 鉴权 Cookie 改为 `__Secure-budde_share_{short_code}`（HTTPS）/`budde_share_{short_code}`（本地 HTTP），强制 `HttpOnly`、`Secure`（HTTPS）、`SameSite=Lax`、**严禁设置 `Domain`**（Host-Only）并保持 `Path=/s/{key}`；若坚持使用 `__Host-` 前缀，则必须改用 `Path=/` 并明确单浏览器并发活跃分享 Cookie 数量治理策略；
  3. 明确同时具备 `short_code` 与 `custom_slug` 的链接如何统一鉴权路径（建议设置 `custom_slug` 后统一规范或仅以访问入口各自签发对应 `Path` 并在文档中写明双路径不共享 Cookie）。

#### `H-02`：HTML Artifact 沙箱属性与 CSP 自相矛盾，且 `ephemeral_render_token` 未闭合即时 `410` 吊销与路由白名单
- **章节定位**：`§4.1`（L234–243）、`§5.1`（L317–322）、`§5.2`（L325–334）、`§5.3`（L338）；对照 `PRD-02 §6.3`（L398–432）
- **触发条件与后果**：
  1. 独立沙箱模式未赋予 `allow-same-origin` 且 CSP 设置 `connect-src 'none'`，导致多文件 Bundle 内的 ES Modules 与相对路径 `fetch('./data.json')` / `.wasm` 全部失效，且与 `PRD-02 §6.3` 直接矛盾；
  2. `/a/{ephemeral_render_token}/{subpath...}` 未列入 `§4.1` 路由白名单；
  3. 无状态签名 `ephemeral_render_token` 若不在沙箱网关每次请求回查策略与链接状态，链接撤销、改密或空间关停后在 TTL 内仍可继续泄露内容。
- **最小修复方案**：
  1. 与 `PRD-02 §6.3` 统一隔离策略：确认独立无 Cookie 异源沙箱域的前提下，单文件产物保持 `sandbox="allow-scripts allow-downloads"`（无 `allow-same-origin`），多文件静态包使用 `sandbox="allow-scripts allow-same-origin allow-downloads"` 并将 CSP 设为 `connect-src 'self' data: blob:`（仅限当前沙箱同源且服务端按令牌前缀严格限定在当前 Bundle 内，外网与主站依然全部阻断）；同域降级模式严禁同时开启 `allow-scripts` 与 `allow-same-origin`；
  2. 在 `§4.1` 明确拆分「分享网关路由白名单」与「独立沙箱域路由白名单（仅 `/a/{render_token}/{subpath...}` 与 `/healthz`）」；
  3. 强制沙箱域处理每个请求时实时校验 `share_id` 活跃态、`password_version`（与令牌签发时一致）、`expires_at`、`spaces.status == 'active'` 及 `spaces.egress_policy.allow_public_share == true`，任一不满足立即返回 `HTTP 410 Gone` + `Cache-Control: no-store`。

#### `H-03`：与 `PRD-00`/`01`/`02`/`04` 存在系统性跨模块契约冲突，且遗漏 `Space.status`（归档/软删）联动
- **章节定位**：`§2.2`、`§3.2`、`§3.3.1–3.3.3`、`§7.3`、`§10.2`；对照 `PRD-00 §3.1–3.2 / §4.5 / §6.1`、`PRD-01 §2.3 / §2.5 / §3.5.2 / §4.5`、`PRD-04 §2.1.3 / §2.2 / §2.6 / §6.2`
- **触发条件与后果**：实体表名（`public_shares` vs `share_links`）、核心字段（是否支持 `scope_mode`/`snapshot_mode`/`pinned_revision`、`remote_id`/`sync_status` vs `external_id`/`status`）、错误码（四套前缀与枚举并存）、MCP 工具名（`budde_*` vs `create_share_link` 等）、策略收紧状态（`suspended_by_policy` vs `revoked_by_space_policy`）、跨空间移动规则（无条件吊销 vs 仅收紧时吊销）以及 `M2/M3` 里程碑归属均存在直接冲突；此外 `EgressPolicyGuard` 未校验 `Space.status == 'active'`，导致 `PRD-01 §2.5` 规定的空间软删除或带吊销选项的归档无法在分享网关实时拦截。
- **最小修复方案**：
  1. 以 `PRD-00` 为统一契约锚点对齐全部表名、列名、状态枚举、错误码（统一主码 `SPACE_EGRESS_FORBIDDEN` / `SHARE_LINK_GONE` + 结构化 `reason` 细分子码）与 MCP 工具名（取消 `PRD-05` 独创的 `budde_` 前缀，与 `PRD-04` 统一为 `create_share_link`、`revoke_share_link`、`trigger_publish_target` 及 `pending_human_approval`）；
  2. 明确裁决 v1 公开分享是否仅支持单节点实时视图（若裁剪子树与定版分享，需同步修订 `PRD-00`/`01`/`04` 移除 `scope_mode`/`allow_share_subtree`/`snapshot_mode`）；
  3. 统一跨空间移动与策略收紧语义，并在 `PRD-05` 的 `EgressPolicyGuard` 联查条件中强制加入 `spaces.status = 'active'`（归档空间仅在未选择吊销时允许只读访问既有分享，软删空间一律即刻 `410`），在 `revoke_reason` 增补 `space_deleted` 与 `space_archived`；
  4. 将 `§10.2` 里程碑映射与 `PRD-00 §6.1`、`PRD-04 §6.2` 完全对齐（明确本模块核心交付归属 `M3`，或经总纲评审后统一切分）。

#### `H-04`：Webhook SSRF 防护存在 DNS 重绑定（TOCTOU）与网段遗漏，签名资产下载端点未入白名单且存在撤权滞留
- **章节定位**：`§4.1`（L234–243）、`§6.2(3)`（L382–389）、`§6.3`（L459、L472–475）
- **触发条件与后果**：先解析校验再独立建连会遭 `TTL=0` DNS 重绑定绕过；黑名单漏掉 `100.64.0.0/10`、`::ffff:0:0/96`、`::/128` 与 `198.18.0.0/15`；`/internal-signed-assets/{asset_id}` 不在 `§4.1` 白名单导致真实发布必然 `404`；未配置公网分享域时无下载基地址；节点删除或目标撤权后已签发短时下载链接在最长 `3600s` 内仍可拉取资产。
- **最小修复方案**：
  1. 要求出站 HTTP 客户端通过自定义 `DialContext` 在建立 TCP 连接的同一环节完成 DNS 解析、将所有 IPv4 映射 IPv6 还原为 IPv4 后统一执行完整保留网段过滤（补齐 `100.64.0.0/10`、`::ffff:0:0/96`、`::/128`、`192.0.0.0/24`、`198.18.0.0/15` 及多播/保留地址），并直接连接校验后的目标 IP 同时保持原主机名的 TLS SNI 与 `Host` 校验；
  2. 在 `§4.1` 显式注册 `GET /internal-signed-assets/{asset_id}` 端点，并定义独立配置项 `publish_asset_public_base_url`（缺省复用公开分享网关基地址；若两者均未配置且节点含本地资产，触发发布前在预检阶段给出明确提示或阻断）；
  3. 签名资产下载端点除校验 HMAC 与 `exp` 外，必须核查 `delivery_id` 对应任务未因策略撤权/节点删除而作废，且 `(node_id, asset_id)` 仍归属未软删的目标节点，失效时即刻返回 `HTTP 410 Gone`。

#### `H-05`：外部发布状态机存在四处关键断裂（覆写线上存活态、Worker 崩溃死锁、删文未停在途投递、`html_artifact` 载荷空白）
- **章节定位**：`§2.2.3`（L127）、`§2.2.4`（L145–155）、`§3.3.2`（L209–214）、`§6.3`（L415–465）、`§6.5`（L512–534）
- **触发条件与后果**：
  1. 已发布节点的二次更新失败后，`sync_status` 被覆写为 `failed`，掩盖远端文章仍在线上的事实，并破坏 `§3.3.2` 的策略移除预检与一次性 `unpublish` 下线通道；
  2. `§6.5(4)` 对 `(node_id, target_id)` 做 `pending` 互斥但无 Worker 租约超时回收与人工取消能力，进程崩溃将永久卡死在 `409 PUBLISH_IN_PROGRESS`；
  3. 节点软删除或跨空间移动时，队列中等待重试的 `pending` 任务未被中止，且 `external_publications.space_id` 在跨空间移动时未同步更新；
  4. `§2.2.3` 声明 `supported_node_types` 可扩展 `html_artifact`，但 `§6.3` 完全缺失 `html_artifact` 的 JSON 请求结构。
- **最小修复方案**：
  1. 将 `ExternalPublication` 状态拆分为正交双字段：`remote_state`（`none | draft | published | unpublished`）表示远端已确认状态，`delivery_state`（`idle | pending | failed`）表示最近一次投递任务状态；`§3.3.2` 预检与 `unpublish` 权限均依据 `remote_state IN ('draft', 'published')` 判定；
  2. 投递队列增加 `lease_owner`、`lease_expires_at`（如 `timeout_ms + 30s`）与超时扫描回收机制，并补充 `POST /api/v1/publications/{id}/cancel` 供管理员中止卡滞任务；
  3. Worker 每次实际发送前强制复核 `node.deleted_at IS NULL` 且 `node.space_id == publication.space_id`；节点软删事务中立即中止该节点所有 `pending` 任务；跨空间移动事务中原子同步更新 `external_publications.space_id = target_space_id` 并中止在新空间不合规的在途任务；
  4. 为 `html_artifact` 补齐 `§6.3` 完整出站 Schema（`entry_path`、`bundle_sha256`、文件清单及短时签名下载链接），或在 v1 明确将 `supported_node_types` 收口为仅支持 `["markdown"]`。

---

### 中严重级别（Medium — 需在设计阶段修复）

#### `M-01`：`PATCH /egress-policy` 与 `POST /shares` 存在并发写偏斜，且 `policy_version` 乐观锁未接入接口
- **章节定位**：`§2.2.1`（L85）、`§3.3.1`（L202）、`§7.3`（L624）
- **触发条件与后果**：在 PostgreSQL `READ COMMITTED` 下，并发创建分享与关闭空间公开分享可能留下 `status = active` 的幽灵记录，导致未来重开空间开关时历史链接未经人工确认即自动公开，违背 `EC-02`；同时 `policy_version` 字段在 `§7.3` 更新接口中未被消费校验。
- **最小修复方案**：在 `POST /nodes/{id}/shares`、`PATCH /shares/{id}`（恢复操作）、`POST /spaces/{id}/shares/batch-resume` 与 `PATCH /spaces/{id}/egress-policy` 事务内统一对目标 `spaces` 行执行 `SELECT ... FOR UPDATE`；在 `PATCH /spaces/{id}/egress-policy` 请求中强制要求 `expected_policy_version`，不匹配时返回 `HTTP 409 Conflict`。

#### `M-02`：无别名内部双链 `[[ULID]]` 公开渲染来源缺失，且无密码分享的媒体资产遗漏 `no-store` 缓存禁令
- **章节定位**：`§4.4`（L289）、`§4.5(2)`（L298）、`§4.5(4)`（L303）、`EC-08`（L654）
- **触发条件与后果**：
  1. `PRD-01 §4.1` 默认生成无别名的 `[[ULID]]`，但 `PRD-05` 既无分享静态快照又禁止公开渲染时查询目标节点，导致“缺省时保留快照标题文本”无数据来源，易迫使实现层偷偷查询私有目标标题造成元数据泄露；
  2. `§4.4` 仅要求密码保护分享的资产响应携带 `Cache-Control: no-store`，遗漏无密码公开分享资产，导致撤销分享或从文中删除敏感图片（`EC-08`）后，客户端/代理缓存仍可继续加载旧图片。
- **最小修复方案**：明确无别名 `[[ULID]]` 在公开渲染、Raw 下载与外部 Webhook 导出中的确定性降级策略（例如统一降级为通用非泄露文本 `[关联文档]`，或仅当目标节点与当前节点同空间且作者在分享配置显式授权时读取，否则严禁查询私有标题）；将 `Cache-Control: no-store, private, max-age=0` 强制覆盖到**所有** `/s/{key}/assets/*` 响应，无论链接是否启用密码。

#### `M-03`：`PublishTarget` 删除语义、移除目标后的 `allow_unpublish_on_existing` 存储及 MCP 外发审批单一致性未闭合
- **章节定位**：`§2.2.1`（L84）、`§2.2.3`、`§3.3.2`（L213）、`§7.3`（L631）
- **触发条件与后果**：
  1. `DELETE /api/v1/publish-targets/{target_id}` 未规定当目标仍被空间白名单引用或存在历史发布记录/投递日志时的行为；
  2. `§3.3.2` 提出的 `allow_unpublish_on_existing` 标志与 `§2.2.1` 括号提及的“（`draft` 动作可按配置免确认）”均未在 `§2.2` 数据模型中落列，属于悬空字段；
  3. MCP 触发 `pending_human_approval` 后若数小时后才获人类审批，期间文档正文或空间出站策略可能已变化，未规定审批单绑定快照修订号、超时过期及批准时复核策略。
- **最小修复方案**：
  1. 规定删除 `PublishTarget` 前须先从所有空间解绑且无在途 `pending` 任务（否则返回 `409`），删除采用软删（`deleted_at`）以完整保留 `ExternalPublication` 与 `PublishDeliveryLog` 历史审计；
  2. 在 `ExternalPublication` 明确记录 `policy_detached` 及 `allow_one_time_unpublish: boolean`（或与 `PRD-01` 统一），并在 `SpaceEgressPolicy` 显式增加 `mcp_egress_approval_mode`（`all | publish_and_share | none`）替代括号口头说明；
  3. 明确 MCP 外发审批单绑定 `snapshot_revision`、默认 `24h` 过期（超时自动置为 `expired`），人类点击批准时必须再次运行 `EgressPolicyGuard` 并校验节点未被软删或跨空间迁移。

#### `M-04`：`POST /s/{key}/auth` 缺 CSRF 校验，全局 100 次失败冷却易被滥用为拒绝服务，且自定义头黑名单不完整
- **章节定位**：`§2.2.3`（L131）、`§4.3(2)-(3)`（L261–274）
- **触发条件与后果**：
  1. `POST /s/{key}/auth` 无同源检查或 CSRF 令牌保护；
  2. 单条 `share_id` 跨 IP 累计 100 次错误即全局指数退避冷却，攻击者只需掌握公开短链即可轻松刷满阈值，阻断所有合法访客登录；
  3. `PublishTarget.custom_headers` 未禁止 `Transfer-Encoding`、`Connection`、`Cookie`、`Proxy-Authorization`、`X-Forwarded-*` 及 CRLF（`\r\n`）头注入，也未限制键值数量与长度。
- **最小修复方案**：为 `POST /s/{key}/auth` 增加 `Origin` / `Sec-Fetch-Site` 严格同源检查及无状态表单 CSRF 令牌；调整全局限流语义为“仅对未认证新提交施加封顶延迟（如 `≤ 2s`）并触发安全告警，已持有有效 Cookie 的访问不受影响，禁止全局硬锁死”；补全 `custom_headers` 保留头黑名单、禁止 `\r`/`\n` 字符并限定单目标最多 `16` 个自定义头、总计不超过 `4 KiB`。

#### `M-05`：局部过度设计与未闭合承诺（无 Schema 的双密钥轮换、无界 `retired_share_slugs` 与单节点多链接复杂度）
- **章节定位**：`§2.2.2`（L90、L98）、`§2.2.3`（L124）、`§4.2`（L255）、`§6.2(1)-(2)`（L375–380）
- **触发条件与后果**：
  1. `§6.2(1)` 声称支持“过渡双密钥无停机轮换”，但 `PublishTarget` 仅存单一 `signing_secret_enc`，`X-Budde-Signature-256` 亦无多签名格式约定（且 `§10.2` 将其放在 `M4`），正文中存在规格承诺与模型脱节；
  2. `retired_share_slugs` 表未定义 TTL 清理策略、同节点回收自身旧别名机制以及节点物理清除后是否转为 `404`；
  3. 面向单所有者个人工作区，单节点支持 `10` 条并行活跃分享并叠加 `custom_slug` 与异步批刷 `view_count`，导致界面状态、Cookie 路径映射与多链接管理复杂度明显高于核心诉求。
- **最小修复方案**：在 `§6.2` 明确标注过渡双密钥轮换属于 `M4` 增强项（若保留在 v1 则补齐 `previous_signing_secret_enc`、`previous_secret_expires_at` 与双签名头格式 `t=...,v1=...,v1_prev=...`）；明确 `retired_share_slugs` 默认保留 `90` 天后自动清理，且同一节点在原分享未转让给其他文档时允许重新绑定旧别名；评估在 v1 将单节点默认活跃分享收口为 `1` 条主链接（保留底层 `0..N` 扩展表结构，延后多链接 UI 折叠清单）。

#### `M-06`：可验证验收标准缺失关键高危安全、并发与故障恢复用例
- **章节定位**：`§10.1`（L688–766）
- **触发条件与后果**：现有验收标准未覆盖真正容易在工程落地时失守的链路，包括：HTTPS 浏览器真实 Cookie 往返、多文件 Artifact 相对 `fetch`/ES Module 正常运行与外连拦截双面测试、DNS 重绑定及全保留 CIDR SSRF 防护、并发建链与策略关停竞态、空间软删/归档即时 `410`、Worker 崩溃租约回收与更新失败保留线上态，且 `AC-2.3` 未给出即时失效的量化时延门禁。
- **最小修复方案**：在 `§10.1` 增补上述 6 项可自动化执行的 Given/When/Then 验收条款，并对齐 `PRD-00 AC-M3-02` 为所有即时 `410` 吊销与过期场景补充 `≤ 1s` 的可测时延约束。

---

### 低严重级别（Low — 细节优化建议）

#### `L-01`：分享密码最低长度仅 4 位偏弱
- **章节定位**：`§4.3(1)`（L259）
- **触发条件与后果**：4 位密码空间过小，公网暴露场景下抗在线猜测能力有限。
- **最小修复方案**：建议将密码最低长度提升至 `6` 位（界面推荐 `8` 位以上并提供一键生成高熵随机密码功能）；若保留 `4` 位下限，须在创建界面明确提示弱口令风险。

#### `L-02`：错误响应 `retryable` 优先级及 `PublishDeliveryLog` 清理语义存在歧义
- **章节定位**：`§2.2.4`（L159）、`§6.4(2)`（L507）、`§6.5(3)`（L523–530）
- **触发条件与后果**：`§6.4(2)` 定义了 `error.retryable` 布尔字段，但 `§6.5(3)` 重试矩阵仅按 HTTP 状态码决策，未说明两者冲突时以谁为准；`§2.2.4`“最近 90 天或每条发布最近 50 次记录”未说明是取并集还是交集。
- **最小修复方案**：明确 `error.retryable == false` 仅可提前中止原本可重试的 `5xx` 任务，绝不允许远端通过 `retryable == true` 迫使服务端对 `4xx`/SSRF/非法响应发起重试；将日志保留规则明确表述为“保留最近 90 天内的记录，且每条发布记录至少保留最近 50 条投递日志”。

---

## 4. 跨模块一致性核查表

| 核查项 | `PRD-05` 当前定义 | 关联 PRD 定义 | 一致性状态 | 冲突影响与统一建议 |
| :--- | :--- | :--- | :---: | :--- |
| **公开分享实体与表名** | `PublicShare`（表 `public_shares`），单节点实时视图，含 `short_code`、`custom_slug`、`status`、`password_version` | `PRD-00 §3.1–3.2`：`ShareLink`（表 `share_links`），含 `token_hash`、`scope_mode(single_node\|subtree)`、`snapshot_mode(live\|pinned_revision)`、`pinned_revision` | **冲突（高）** | 表名、字段与核心产品范围完全不一致。须拍板唯一表名与字段，并明确 v1 是否裁掉子树分享与定版快照。 |
| **子树公开分享能力** | `§1.2` 明确限定单节点，无 `allow_share_subtree` 与 `include_children` | `PRD-00 §3.2`（`scope_mode: subtree`）、`PRD-01 §4.5`（公开页过滤渲染已授权子文档）、`PRD-04 §2.6`（`include_children` + `egress_policy.allow_share_subtree`） | **冲突（高）** | 三份上游/并行 PRD 均假定支持受控子树分享，仅 `PRD-05` 禁止。须统一范围（推荐 v1 先收口为单节点，并同步回改 `PRD-00/01/04` 标明子树分享延后至后续版本）。 |
| **外部发布实体字段** | `ExternalPublication`：`sync_status (pending\|synced\|failed\|unpublished)`、`remote_id`、`remote_url` | `PRD-00 §3.1–3.2`：`status (pending\|succeeded\|failed\|retracted)`、`external_id`、`external_url`；`PRD-01 §2.3`：`policy_detached` | **冲突（高）** | 列名与状态枚举不统一，且均未分离“远端实态”与“投递态”。建议统一为 `remote_state` + `delivery_state` + `policy_detached` 并同步更新 `PRD-00/01`。 |
| **跨通道标准错误码** | `EGRESS_PUBLIC_SHARE_DISABLED`、`EGRESS_PUBLISH_TARGET_DENIED`、`EGRESS_RAW_DOWNLOAD_DISABLED` | `PRD-00 §4.5`：`SPACE_EGRESS_FORBIDDEN`、`SHARE_LINK_GONE`；`PRD-01 §2.3`：`ERR_SPACE_EGRESS_FORBIDDEN`；`PRD-04 §2.1.3`：`ERR_EGRESS_POLICY_BLOCKED` | **冲突（高）** | 四份文档出现四套错误码命名。建议统一以 `PRD-00` 为主码（`SPACE_EGRESS_FORBIDDEN` / `SHARE_LINK_GONE`），在响应 `details.reason` 中区分具体细分原因。 |
| **MCP 出站工具名与审批态** | `§7.3`：`budde_get_node_egress_status`、`budde_create_public_share`、`budde_revoke_public_share`、`budde_trigger_external_publish`；状态 `pending_approval` | `PRD-04 §2.2 & §2.6`：`create_share_link`、`revoke_share_link`、`trigger_publish_target`（含 `dry_run`、`extra_metadata`）；状态 `pending_human_approval` | **冲突（高）** | MCP 工具名、参数与状态枚举完全不兼容。应以 `PRD-04` 为 MCP 工具契约单一事实源，同步修订 `PRD-05 §7.3` 与 `§3.2`。 |
| **策略收紧级联语义** | `§3.3.1`：默认 `suspend`（`suspended_by_policy`），可选 `revoke_all` | `PRD-01 §2.3`：收紧后立即全部置为 `revoked_by_space_policy`（无暂停态） | **冲突（高）** | 同一操作在两份 PRD 产生不同终态。`PRD-05` 的 `suspend` + 不自动恢复兼顾防误操作与即时安全，建议采纳并同步更新 `PRD-01 §2.3`。 |
| **跨空间移动分享处理** | `§3.3.3`：无论目标空间策略如何，一律永久 `revoked (node_moved_space)` | `PRD-01 §3.5.2`：策略等价时保留分享，仅策略收紧时吊销 | **冲突（高）** | 行为互斥。出于信任边界零意外原则，建议拍板统一采用 `PRD-05` 的“跨空间移动强制吊销（防域迁移泄漏）”或明确等价保留的权限审计条件，消除分歧。 |
| **空间归档/软删状态联动** | `PRD-05` 未提及 `Space.status`（`active\|archived\|trashed`） | `PRD-01 §2.5`：空间归档可选保持或吊销分享；空间软删必须立即吊销全部分享并取消未执行外部发布 | **缺失（高）** | `PRD-05` 网关查询与 `revoke_reason` 遗漏空间级生命周期状态，必须补齐。 |
| **HTML Artifact 沙箱 CSP** | `§5.1–5.2`：独立源无 `allow-same-origin`，`connect-src 'none'`，`form-action 'none'` | `PRD-02 §6.3`：独立源多文件包允许 `allow-same-origin` + `allow-forms`，`connect-src 'self' data: blob:`，支持 `csp_profile` | **冲突（高）** | 同一 HTML Artifact 在工作区预览可正常运行，公开分享后多文件包必挂。须统一沙箱矩阵。 |
| **节点修订号与资产引用** | 使用 `Node.revision`、`node_asset_refs`、`artifact_manifest` | `PRD-00/01` 使用 `Node.current_revision`；`PRD-02` 使用 `Node.revision`、`NodeAssetRef`、`HtmlArtifactBundle`/`ArtifactFileEntry` | **部分漂移（中）** | 需统一字段名（`revision` vs `current_revision`）并确保分享资产与 Artifact 读取复用 `PRD-02` 的 `MediaBlob` 与 `ArtifactFileEntry` 模型，避免另起一套存储表。 |
| **导入/快照对策略重置** | 未提及 | `PRD-06 §1.2`：导入外部包时默认安全重置 `allow_public_share = false` | **兼容（通过）** | 与 `PRD-05` 默认封闭原则一致；建议在 `PRD-05` 补充说明导入或恢复快照后的分享状态安全不自动激活。 |
| **里程碑交付映射** | `§10.2`：`M2` 公开分享与沙箱，`M3` AI 协作与外发 SPI | `PRD-00 §6.1` & `PRD-04 §6.2`：`M2` AI 协作与生命周期，`M3` 受控分享与通用外发（完整 `PRD-05`） | **冲突（高）** | 路线图排期前后倒置，须与 `PRD-00` 保持严格一致。 |

---

## 5. 需统一拍板的关键取舍项

在修订 `PRD-05` 及同步收敛关联文档前，以下 4 项跨模块产品边界需要明确裁决：

1. **公开分享范围（单节点实时 vs 子树/定版快照）**：v1 是坚持 `PRD-05` 的单节点实时视图（同步裁剪 `PRD-00/01/04` 中的 `subtree`、`pinned_revision`、`allow_share_subtree`），还是按 `PRD-00` 在 `PRD-05` 中补齐子树授权过滤与定版快照模型？
2. **跨空间移动时的既有公开分享**：统一采纳 `PRD-05` 的“凡跨空间移动即强制永久吊销”（最安全、零边界歧义），还是采纳 `PRD-01` 的“仅在策略收紧时吊销、策略等价时保留”？
3. **关闭 `allow_public_share` 的级联动作**：统一采纳 `PRD-05` 的“默认 `suspend`（重开不自动恢复）+ 可选 `revoke_all`”并回改 `PRD-01`，还是统一简化为直接永久吊销？
4. **v1 外部发布是否包含 `html_artifact`**：是在 `§6.3` 补全完整的 HTML Artifact（含多文件 Bundle）出站 Webhook JSON 契约，还是在 v1 将 `PublishTarget.supported_node_types` 明确收敛为仅支持 `markdown`？


---

## 二轮独立复核与放行结论（Round 2 Re-Verification）

> **复核方式**：直接从磁盘完整重读修订后的 [`05-sharing-and-external-publishing.md`](../../prd/05-sharing-and-external-publishing.md)（920 行）并执行全量关键词与旧标识残留扫描，逐条核验原 `H-01`–`H-05`、`M-01`–`M-06`、`L-01`–`L-02` 处置结果及新增回归风险。  
> **放行结论**：**`APPROVED`（剩余高严重级别 `0` 项，剩余中严重级别 `0` 项，允许进入下一阶段架构细化与研发实现）**

### 一、逐条问题核验台账

| 原编号 | 级别 | 核验状态 | 修订版落位与独立核验证据 |
| :--- | :---: | :---: | :--- |
| `H-01` | 高 | **已关闭** | `§1.2(5)`（L50）明确禁止沙箱域与分享网关/工作区主域存在父子域关系（启动配置校验拒绝 `sandbox.share.example.com`）；`§4.3(4)`（L330–337）与 `§7.1` 统一为符合 RFC 6265bis 的 `__Secure-budde_share_{short_code}`（`HttpOnly`、`Secure`、`SameSite=Lax`、Host-Only 无 `Domain`、`Path=/s/{key}`）并明确 `short_code` 与 `custom_slug` 双路径独立 Cookie 语义；`AC-2.1`/`AC-2.2` 覆盖验证。 |
| `H-02` | 高 | **已关闭** | `§5.1(2)`–`§5.2`（L411–444）与 `PRD-02 §6.3` 完全对齐：独立无 Cookie 沙箱域下区分单文件（无 `allow-same-origin` + `connect-src 'none'`）与多文件静态包（`allow-same-origin` + `connect-src 'self' data: blob:`），同域降级模式严禁同开 `allow-scripts` 与 `allow-same-origin`；`§4.1(2)`（L282–285）显式注册独立沙箱路由白名单 `GET /a/{render_token}/{subpath...}`；`§5.1(3)`（L418–425）强制沙箱源每次请求实时回查 `share_links`、`password_version`、`expires_at`、`nodes.deleted_at` 与 `spaces` 状态及策略，失效即刻返回 `410 SHARE_LINK_GONE` + `no-store`。 |
| `H-03` | 高 | **已关闭** | `§2.2` 统一实体与表名为 `ShareLink`（`share_links`，含 `token_hash`、`scope_mode`、`snapshot_mode`、`pinned_revision`）、`ExternalPublication`（`external_id`、`external_url`、`policy_detached` 及兼容投影 `status`）、`Node.current_revision`、`Node.kind`、`Revision` 并复用 `PRD-02` 资产/产物模型；`§3.2` 统一跨通道主错误码为 `SPACE_EGRESS_FORBIDDEN`（+ `details.reason`）与 `SHARE_LINK_GONE`；`§7.3` 对齐 `PRD-04` 工具名（`create_share_link`、`revoke_share_link`、`trigger_publish_target`）及 `pending_human_approval`；`§3.3.4` 补齐 `Space.status`（`archived`/`trashed`）联动；`§10.2` 将核心交付里程碑对齐 `PRD-00 §6.1` 的 `M3`；全量残留扫描确认旧命名零残余。 |
| `H-04` | 高 | **已关闭** | `§6.2(4)`（L486–494）强制在出站 HTTP 客户端自定义 `DialContext` 中完成单次原子 DNS 解析、IPv4 映射 IPv6（`::ffff:0:0/96`）还原、完整保留网段过滤（已补齐 `100.64.0.0/10`、`::ffff:0:0/96`、`::/128`、`192.0.0.0/24`、`198.18.0.0/15`、`240.0.0.0/4`、`255.255.255.255/32` 及多播段）并直连校验后 IP 同时保持原域名 TLS SNI 与 `Host`，默认禁用 `3xx` 重定向；`§4.1(1)`（L278）显式注册 `GET /internal-signed-assets/{asset_id}`；`§6.3`（L598–608）明确 `publish_asset_public_base_url` 预检与下载端实时校验节点/策略/投递作废并即时返回 `410`。 |
| `H-05` | 高 | **已关闭** | `§2.2.4`、`§3.3.3`、`§6.4(2)` 拆分为正交 `remote_state`（`none\|draft\|published\|unpublished`）与 `delivery_state`（`idle\|pending\|failed`），更新失败绝不覆写线上实态；`§2.2.4`、`§6.5(2)`、`§7.3` 增加 `lease_owner`/`lease_expires_at`、15 秒租约回收器（复用原 `idempotency_key`）与 `POST /api/v1/publications/{publication_id}/cancel`；`§3.3.4(3)-(4)` 与 `§6.5(3)` 闭合节点软删/跨空间移动即时中止在途任务及 `space_id` 同步；`§6.3`（L555–582）补齐 `node.kind = "html_artifact"` 完整出站 JSON Schema。 |
| `M-01` | 中 | **已关闭** | `§3.3.1`（L216–220）与 `§7.3` 强制全部建链、恢复与策略更新事务对 `spaces` 行执行 `SELECT ... FOR UPDATE` 串行化，并在 `PATCH /egress-policy` 强制校验 `expected_policy_version`（`409 POLICY_VERSION_CONFLICT`）；`AC-1.2`/`AC-1.4` 覆盖并发验证。 |
| `M-02` | 中 | **已关闭** | `§4.5(2)`（L368–371）与 `§6.3(1)` 明确无别名 `[[ULID]]` 在非授权子树外确定性降级为 `[关联文档]` 且零私有标题查询；`§4.4`（L355）将 `Cache-Control: no-store, private, max-age=0` 强制覆盖至全部公开与密码保护分享的 `/s/{key}/assets/*` 响应。 |
| `M-03` | 中 | **已关闭** | `§2.2.3` 与 `§6.2(1)` 补齐 `PublishTarget.deleted_at` 安全软删（引用检查 `409 PUBLISH_TARGET_IN_USE` + 擦除密钥 + 保留审计）；`§2.2.1`/`§2.2.4` 补齐 `mcp_draft_requires_approval`、`policy_detached`、`allow_one_time_unpublish` 持久化字段；`§3.2`（L207–211）闭合 Agent Inbox 外发审批单的 `snapshot_revision` 绑定、24h TTL 与批准时加锁重跑 `EgressPolicyGuard`。 |
| `M-04` | 中 | **已关闭** | `§4.3(2)-(3)`（L318–326）为 `POST /s/{key}/auth` 增加 `Origin`/`Sec-Fetch-Site` 与无状态 HMAC 表单 CSRF 防护，并将全局 100 次失败收敛为仅对未认证新提交施加 `≤ 2s` 封顶延迟与告警（绝不硬锁死或影响已认证会话）；`§6.2(2)`（L478–481）补齐完整保留头黑名单、CRLF/NUL 拦截与 `16` 项/`4 KiB` 上限。 |
| `M-05` | 中 | **已关闭** | `§2.2.3`/`§6.2(1)`/`§10.2` 将过渡双密钥轮换明确收敛至 `M4`；`§4.2`（L304–308）明确 `retired_share_slugs` 90 天清理周期、原节点回收权与物理清除级联删除；`§2.2.2`（L118）经部分唯一索引收敛 v1 单节点最多 `1` 条活跃主链接同时保留底层 `0..N` 扩展表结构。 |
| `M-06` | 中 | **已关闭** | `§10.1` 增补并发写偏斜（`AC-1.4`）、空间归档/软删（`AC-1.5`）、真实 HTTPS Cookie 与 CSRF/抗 DoS（`AC-2.2`）、多文件 Artifact 模块/fetch 与 `render_token` 吊销（`AC-3.1`）、DNS 重绑定 SSRF 与签名资产撤权 `410`（`AC-4.3`）、更新失败保活与 Worker 租约回收（`AC-4.4`）等自动化验收标准，并统一补齐 `≤ 1s` 即时 `410` 时延门禁。 |
| `L-01` | 低 | **已关闭** | `§4.3(1)`（L317）将分享密码最低长度提升至 `6` 位并推荐 `8` 位以上配一键随机密码生成。 |
| `L-02` | 低 | **已关闭** | `§6.5(3)`（L646–647）明确 `error.retryable == false` 可中止 `5xx` 重试而 `4xx` 严禁重试；`§2.2.4`（L175）明确 `PublishDeliveryLog` 取“90 天与每条发布至少 50 条”的并集保留规则。 |

### 二、回归复查与后续协同提示（非阻塞）

1. **左移 `L0–L2` 开源纯净度复检**：修订版全量扫描结果纯净，零私有环境、零个人域名、零专有外部平台泄露。
2. **新增变更内部一致性复查**：全篇实体名、字段名、状态枚举、路由白名单与时序图完全自洽，未引入新的协议冲突或状态机断裂。
3. **非阻塞工程落位备忘**：
   - 在 `scope_mode == subtree` 模式下对后代 `html_artifact` 节点签发 `render_token` 后，工程实现阶段建议在 `§5.1(3)` 的沙箱实时回查中顺带校验 `token.node_id` 仍位于当前分享根节点的活跃子树内（防范同空间移出子树在 15 分钟令牌窗口内的边界暴露）；
   - `PRD-01`（`§2.3`、`§3.5.2`）与 `PRD-04`（`§2.1.3`）中尚存的旧措辞（如 `revoked_by_space_policy`、跨空间等价移动保留分享、`ERR_EGRESS_POLICY_BLOCKED`）可在对应子模块同步收敛阶段向 `PRD-00` 与本修订版 `PRD-05` 的统一裁决对齐，不阻塞 `PRD-05` 放行。
