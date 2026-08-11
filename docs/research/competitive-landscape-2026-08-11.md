# CPA Usage competitive landscape

检索日期：2026-08-11

研究范围：CPA / CLIProxyAPI 使用量分析、成本归因、容量观察与相邻 LLM gateway / observability 产品。

来源原则：只采用项目自身仓库、官方文档和官方产品页；没有一手证据的能力记为“未确认”，不以缺少文档直接推断产品不支持。

## 结论

1. **CLIProxyAPI 官方主推的两个 usage 替代品是 CPA Usage Keeper 与 CPA Manager Plus，但市场不止这两个项目。** CLIProxyAPI 自 v6.10.0 起不再内置 usage statistics，并明确把使用量需求导向这两项；此外，CPA-Helper、CLIProxyAPI-Monitor，以及保留旧 usage statistics 的 CPA Panel/Core LTS 也会进入真实选型。[CLIProxyAPI README](https://github.com/router-for-me/CLIProxyAPI#usage-statistics) · [CPA-Helper](https://github.com/walkingddd/CPA-Helper) · [CLIProxyAPI-Monitor](https://github.com/sxjeru/CLIProxyAPI-Monitor) · [CPA Panel LTS](https://github.com/BlueSkyXN/CPA-Panel-LTS)
2. **“免登录 + Key Alias”不是可长期占据的独家卖点。** CPA Usage Keeper 可以嵌入 CPAMC，CPA Manager Plus Full Mode 明确声明无需账号注册或 telemetry SDK，并且已提供 API Key 别名接口。CPA Usage 真正可区分的不是单个 feature，而是组合：复用已有 CPA 管理登录、别名只作为本地可读 Reference Data、Key Alias 与 Cost Rate 不写回 CPA 配置、原 key 失活后历史别名仍可读、原始 key 仍以 masked traceability 形式保留。[Keeper README](https://github.com/Willxup/cpa-usage-keeper#features) · [CPAMP README](https://github.com/seakee/CPA-Manager-Plus#production-operations) · [CPAMP Manager Server 指南](https://github.com/seakee/CPA-Manager-Plus/wiki/Manager-Server-%E4%BD%BF%E7%94%A8%E6%8C%87%E5%8D%97) · [本项目领域契约](../../CONTEXT.md)
3. **当前最有机会占据的空位是“CPA 的 non-admin、configuration-read-only、人类可读、低运维 usage sidecar”。** CPA Manager Plus、CLIProxyAPI Dashboard 和 CPA-X 都把价值延伸到配置、凭据、更新、容器或账号自动化；LiteLLM、Portkey 则是 gateway / governance。CPA Usage 可反向强调小边界：不接管 AI traffic、不替换 CPA、不成为管理台，只把已有 CPA 数据变成可信、可解释的运营读数。这里的 configuration-read-only 不代表运行时纯只读：当前 Redis `LPOP` / HTTP usage-queue ingestion 会消费并改变队列状态。这是基于产品边界的定位推断，不是已验证的市场偏好。
4. **部署易用性已是竞争短板。** CPA Manager Plus 有 guided installer；CPA-X 有 one-click installer 和 doctor 自动探测；CLIProxyAPI Dashboard 的本地安装只要求 Docker Desktop 并提供 setup script；Keeper 同时提供 Compose、Docker、Homebrew、binary、systemd。当前 CPA Usage quickstart 仍要求先有可达 CPA、手填 base URL 与 management key，再分别启动前后端；若不补齐自动发现、单命令安装和部署后自检，宣传带来的新用户会在价值出现前流失。[CPAMP installer](https://github.com/seakee/CPA-Manager-Plus#installer) · [CPA-X quick installation](https://github.com/ferretgeek/CPA-X#quick-installation) · [CLIProxyAPI Dashboard quick start](https://github.com/itsmylife44/cliproxyapi-dashboard#quick-start) · [Keeper deployment](https://github.com/Willxup/cpa-usage-keeper#deployment) · [本项目 README](../../README.md#quickstart)

## 竞品分层

### Tier 1：直接替代

用户已经运行 CPA，核心问题是“如何持久化并读懂 usage / cost / health / quota”时，首先会看到 CLIProxyAPI 官方推荐的以下两个项目。

#### CPA Usage Keeper

- 与本项目关系：本项目继承其 queue consumption、SQLite、migration、pricing、auth/session、backup、update check 和 Docker foundation；同时它也是用户可以直接安装的上游替代品。[本项目 README](../../README.md#what-it-does) · [Keeper README](https://github.com/Willxup/cpa-usage-keeper)
- 已确认能力：SQLite 持久化；request/token/cost/cache/success/RPM/TPM/latency；request-level export；usage trend、cost composition、heatmap、quota refresh；按单个 CPA API Key 的只读 usage view；Compose、Homebrew、binary 与 systemd。[Keeper features](https://github.com/Willxup/cpa-usage-keeper#features)
- 登录门槛：login protection 默认开启，需要 `LOGIN_PASSWORD`；隔离部署可显式关闭；也可通过 CPA plugin 嵌入 CPAMC。[Keeper quick start](https://github.com/Willxup/cpa-usage-keeper#quick-start)
- 数据边界：主数据保存在本地 SQLite；community ranking 是 opt-in，意味着选择启用后会发生聚合数据外发。[Keeper features](https://github.com/Willxup/cpa-usage-keeper#features)
- 竞争含义：它的优势是成熟度、覆盖面和安装路径；本项目不应宣传“有 dashboard / SQLite / quota / cost”这类同质能力。

#### CPA Manager Plus（CPAMP）

- 与本项目关系：最强的直接替代品。它既能持久化 usage，又能管理 provider、credential、OAuth、plugin、config 和账号动作，因此特别适合希望“一套面板全部处理”的 operator。[CPAMP README](https://github.com/seakee/CPA-Manager-Plus)
- 已确认能力：按 model/provider/account/credential/API key/project/channel/time 分析 token、cost、latency、failure；本地 SQLite；Codex / xAI quota 与账号健康；API Key alias；JSONL import/export；本地 model price 与多来源价格同步。[CPAMP analytics](https://github.com/seakee/CPA-Manager-Plus#cost-and-usage-analytics) · [CPAMP Manager Server 指南](https://github.com/seakee/CPA-Manager-Plus/wiki/Manager-Server-%E4%BD%BF%E7%94%A8%E6%8C%87%E5%8D%97)
- 登录门槛：Full Mode 首次 setup 后以 Admin Key 保护 management API；官方表述为 local files、无需 account registration 或 telemetry SDK。[CPAMP production operations](https://github.com/seakee/CPA-Manager-Plus#production-operations)
- 部署：单 Docker container、native package，另有 guided install script。[CPAMP installer](https://github.com/seakee/CPA-Manager-Plus#installer)
- 多用户 / 治理：可按 project、channel 和 API key 观测，但公开一手资料未确认 dashboard viewer RBAC / SSO；不要据此宣称它“不支持”。
- 竞争含义：它已经实质覆盖“免注册 + API Key alias + cost + quota”。CPA Usage 必须靠更窄、更安全、更容易读的体验取胜，而不是 feature checklist。

#### 其他直接或准直接替代

| 产品 | 已确认能力 | 竞争含义 |
|---|---|---|
| CPA-Helper | 本地 SQLite；全局与 per-user usage / cost / request；多用户、角色、独立 API Key、余额与 pricing；Docker Compose 首次引导；`doctor` 子命令。[README](https://github.com/walkingddd/CPA-Helper) | 直接挑战“团队可分享 usage 视图”，但它也是会创建/暂停/删除 CPA API Key 和巡检账号的管理面。|
| CLIProxyAPI-Monitor | 通过 adapter 读取新版 CPA 队列，写入 Postgres，并按时间、模型、Key、凭证展示 usage / cost；主要部署路径是 Vercel + Postgres。[README](https://github.com/sxjeru/CLIProxyAPI-Monitor) | 是持久 usage dashboard 的直接替代，但拓扑与数据栈更重，且 adapter 同样涉及队列消费。|
| CPA Panel LTS + CPA Core LTS | 保留上游移除前的完整 usage statistics，由 Core 直接托管单文件 management UI。[README](https://github.com/BlueSkyXN/CPA-Panel-LTS) | 是“换用保留内建统计的 CPA fork”这条架构替代路径，不是独立 sidecar。|

### Tier 2：CPA 相邻替代

这些产品不以 usage intelligence 为唯一主线，但用户若优先考虑管理、安装或 quota，可能不再安装 CPA Usage。

| 产品 | 为什么会替代 | 已确认的强项 | 与 CPA Usage 的边界 |
|---|---|---|---|
| CLIProxyAPI / CPAMC | 用户接受短期 runtime usage 或只需管理 CPA | CPA 上游、管理 API、credential / provider authority | v6.10.0 起官方不再内置 usage statistics，因此不是持久分析的直接竞品。[官方说明](https://github.com/router-for-me/CLIProxyAPI#usage-statistics) |
| CLIProxyAPI Dashboard | 用户要管理与 usage 放在同一个 Web 控制台 | Docker Desktop + setup script、首次创建 admin、provider / API key / config / logs / update / container、quota、usage analytics、团队 key ownership。[README](https://github.com/itsmylife44/cliproxyapi-dashboard#features) | 更像 CPA control plane；使用 Postgres，且扩大了写权限与运维面。|
| CPA-X | 用户最关心部署、服务控制、安全更新和基础 usage/cost | one-click installer、doctor 自动探测、systemd / Windows / Docker、日志增量统计、校验更新与回滚。[README](https://github.com/ferretgeek/CPA-X) | analytics 深度不是其唯一主线；管理配置与更新带来更大 blast radius。|
| EasyCLIProxyAPI | 桌面用户希望 CPA lifecycle 与 quota / usage 一体化 | 可携带匹配的 CPA core，覆盖启动停止、OAuth、credential、quota、usage records 和 agent client configuration。[README](https://github.com/router-for-me/EasyCLIProxyAPI) | desktop lifecycle manager，不是独立的长期 usage intelligence sidecar。|

### Tier 3：相邻 LLM gateway / observability

这些产品解决的是更广泛的 multi-provider gateway、LLM application tracing 或组织治理。它们不是 CPA usage dashboard 的 drop-in replacement，但会竞争“LLM 成本与使用量可视化”这组关键词。

| 产品 | 产品重心 | 接入 / 部署门槛 | key / usage / quota | 自托管与数据 | 多用户 / 治理 | 关系判断 |
|---|---|---|---|---|---|---|
| LiteLLM | OpenAI-compatible gateway | Proxy 可通过 CLI 或 Docker 启动；完整 spend tracking 示例使用 Postgres。[Getting Started](https://docs.litellm.ai/) | virtual key、per-key/user/team spend、budget、rate limit；这里的 key alias 是访问控制 credential，不等同于 CPA Usage 的展示别名。[官方产品页](https://www.litellm.ai/) | OSS 自托管宣称不向 LiteLLM 发送 data / telemetry。[LiteLLM OSS](https://www.litellm.ai/oss) | SSO、RBAC、audit log 属于 enterprise 增强。[官方产品页](https://www.litellm.ai/) | 架构替代：用户愿意把流量迁入新 gateway 时很强；对既有 CPA 用户不是轻量附加。|
| Helicone | gateway + request observability | SaaS 接入需经 gateway / headers；self-host all-in-one 仍涉及 Web、API、MinIO、Postgres、ClickHouse，首次用户还要创建并验证账号和 organization。[Docker self-host](https://docs.helicone.ai/getting-started/self-host/docker) | 成本、session、user/custom property、alert、rate-limit policy。[Cost tracking](https://docs.helicone.ai/guides/cookbooks/cost-tracking) | 可 self-host；官方文档提示 self-host proxy 端口默认无认证且必须自行限制。[Docker self-host](https://docs.helicone.ai/getting-started/self-host/docker) | user / property 归因强；公开资料未用于确认 self-host RBAC 档位。 | 观测替代：分析维度更广，但不是从 CPA queue 零改造读取。|
| Langfuse | trace / eval / prompt + metrics platform | 应用需要 SDK/API/OTel ingestion；self-host 生产栈包含 Web、Worker、Postgres、Redis、ClickHouse、blob store。[Self-host](https://langfuse.com/self-hosting) | token/cost、user/session/tag、Metrics API；不提供 CPA key alias 语义。[Cost tracking](https://langfuse.com/docs/observability/features/token-and-cost-tracking) | 可 VPC / on-prem，数据分布在自有 Postgres、ClickHouse、Redis、blob store。[Encryption](https://langfuse.com/self-hosting/configuration/encryption) | email/password、SSO、organization/project RBAC；细粒度 project role 含 enterprise 限制。[RBAC](https://langfuse.com/docs/administration/rbac) | LLM app observability，不是 CPA operator dashboard；能力更深但基础设施显著更重。|
| OpenLIT | OpenTelemetry-native AI engineering platform | Docker Compose + SDK/OTel Collector + ClickHouse；默认账号需登录。[GitHub README](https://github.com/openlit/openlit) | cost、health、exceptions、traces，并扩展到 eval、prompt、vault、GPU | Apache-2.0 自托管；telemetry 发往自选 OTLP endpoint | 官方 README 未给出足够信息比较细粒度 viewer governance | 观测平台相邻竞品；对只想读 CPA usage 的用户明显过宽。|
| Portkey | enterprise AI gateway + governance | SaaS 易接入；hybrid/self-host 官方路径要求 Kubernetes、Helm、object storage、enterprise image credentials 和 control-plane connectivity。[Hybrid deployment](https://portkey.ai/docs/enterprise/hybrid2) | virtual key / Model Catalog、budget、rate limit、实时 cost 与 analytics；其 alias 是 routing / credential abstraction，不是历史展示标签。[Virtual Keys](https://portkey.ai/docs/product/ai-gateway/virtual-keys) | cloud、hybrid、air-gapped 路径不同；完整 self-host 是 enterprise 场景 | organization/workspace 双层 RBAC、SSO、key access policy。[Roles](https://portkey.ai/docs/product/enterprise-offering/org-management/user-roles-and-permissions) | enterprise governance 替代；不是个人或小团队 CPA sidecar 的同一购买决策。|

### 剔除或降级处理

- **Quota Inspector、ZeroLimit、Quotio 等 quota 工具**：它们直接竞争 Live Capacity 的注意力，但核心问题是 OAuth account quota 与故障切换，不覆盖长期 usage / cost intelligence，因此不列为全产品竞品。CLIProxyAPI 官方生态列表可验证其定位。[CLIProxyAPI ecosystem](https://github.com/router-for-me/CLIProxyAPI#who-is-with-us)
- **通用 BI（Grafana、Metabase 等）**：技术上能读取导出数据，但需要用户先建数据管道和语义层，不是开箱即用替代，故不纳入本轮事实表。
- **provider 自带 billing dashboard**：只覆盖单 provider / 单计费账户，无法还原 CPA key、OAuth account pool 与本地 alias 语义；本轮未逐家调查。

## 事实对照：官方主推的直接竞品

符号仅表示本轮一手资料结论：`✓` 已确认；`—` 不适用；`?` 未从公开一手资料确认。它不是质量评分。

| 维度 | CPA Usage | CPA Usage Keeper | CPA Manager Plus |
|---|---|---|---|
| 产品边界 | non-admin usage intelligence sidecar；CPA 配置只读 | usage persistence / analytics + auth files / provider inspection | 完整 CPA management + observability |
| CPA 之外的 traffic 改造 | 不需要改 AI client；消费 CPA queue / management API | 不需要改 AI client；消费 CPA queue / management API | 不需要改 AI client；消费 CPA usage queue |
| ingestion mutation / 多 collector | 当前 Redis `LPOP` / HTTP usage-queue 消费会改变队列状态；两个 collector 会竞争消息 | 官方提醒多 collector 必须全部使用 subscription mode，否则采集可能停止或不完整 | ? 本轮未确认多 collector contract |
| 长期本地持久化 | ✓ SQLite | ✓ SQLite | ✓ SQLite |
| usage / cost / health | ✓ | ✓ | ✓ |
| live quota / capacity | ✓，受限 probe | ✓ quota refresh | ✓ quota + account health / automation |
| 人类可读 API key alias | ✓，全局本地 Reference Data | ? README 未明确 | ✓ API Key alias |
| Key Alias / Cost Rate 不写回 CPA 配置 | ✓ | ? | alias 本地 API 已确认；是否所有写路径均不影响 CPA 配置未全面审计 |
| key 失活后的历史 alias | ✓ 领域契约明确 | ? | ? |
| 登录体验 | CPA management bearer 可让同源 `/usage` 无二次登录；另有自身 password-cookie | 默认独立 password；可嵌入 CPAMC | 无账号注册；setup 后 Admin Key |
| self-host | ✓ | ✓ | ✓ |
| 安装路径 | Compose；当前需手填 CPA URL/key | Compose、Docker、Homebrew、binary、systemd | guided installer、Docker、native package |
| 外部可观测数据服务 | 无第三方 tracing SDK；update check / quota probe 会按功能访问外部端点 | 本地为主；community ranking opt-in | 本地为主、无 telemetry SDK；价格同步可访问外部价格源 |
| dashboard 多用户 / RBAC | 单共享 operator identity，无角色模型 | 单 password / per-key read-only view；未确认 RBAC | 未确认 viewer RBAC / SSO |
| 对 CPA 的 mutation blast radius | 不管理 config / credential / account；但 queue ingestion 是必要的状态变更 | 包含 queue consumption 与 auth/provider inspection，主要边界需按具体动作核验 | 高于前两者：明确管理 config / credential / account action |

CPA Usage 列的事实来源：[README](../../README.md)、[CONTEXT](../../CONTEXT.md)、[shared login](../deploy/self-hosted-shared-login.md)、[project contract](../project/contract.md)、[queue consumer](../../internal/cpa/redis_queue_client.go)、[Redis drain](../../internal/poller/redis_drain.go)。

## “免登录 + Key Alias”应该怎样表述

### 不建议

- “唯一支持免登录的 CPA usage dashboard”：Keeper 可嵌入 CPAMC，CPAMP 无账号注册；该说法不可守。
- “唯一支持 key alias”：CPAMP 已有 API Key alias；LiteLLM / Portkey 也使用 alias 一词，尽管语义不同。
- “零登录”：若实际指 `AUTH_ENABLED=false`，会把安全配置误包装成产品优势。

### 建议

**“登录一次 CPA，就直接看懂哪个 key 在用、花了多少、是否健康；用本地 Key Alias 把裸 key 变成人名 / 团队名，不改 CPA 配置，旧 key 失活后仍保留历史标签。”**

这句话把可证明的组合放在一起：

1. “登录一次”对应同源 CPA management bearer 复用，而不是关闭鉴权。
2. “看懂”对应 Usage Intelligence 的 aggregate-first 信息架构，而不是通用管理台。
3. “本地 Key Alias”对应 non-invasive Reference Data，不是新的访问 credential 或 routing alias。
4. “历史标签”只对应单个 key 不再 active 后 alias 仍可读；当前相同 alias 的多个 key 仍是独立聚合行，不代表跨 key rotation 的统一归因。

## 可占据的优势空位

以下是从事实对照得出的 **inference**，需要后续用用户访谈、安装转化或任务完成时间验证。

### 1. Non-admin / configuration-read-only by design，而不是功能较少

把“不做 admin console”变成有限且准确的产品边界：CPA Usage 不创建 credential、不改 provider、不重启 CPA、不执行账号清理，Key Alias 与 Cost Rate 只写本地库。但它不是低权限或纯 read-only sidecar：当前 Redis `LPOP` / HTTP usage-queue ingestion 会消费并改变队列状态，两个 collector 会竞争消息；同源 shared bearer 还是 operator 级 CPA management credential，并可调用 CPA Usage 的全部受保护写接口。只有上游与各 collector 未来共同采用 subscription mode，才能消除队列消费竞争。当前应定位为 operator-only companion；要形成安全承诺，还需要公开 credential trust boundary、configuration-writeback matrix、queue ownership contract 和验证证据。

### 2. Zero-instrumentation CPA intelligence

与 Helicone、Langfuse、OpenLIT 不同，用户无需改 SDK、加 tracing header 或迁移 gateway，只需连接现有 CPA queue / management API。宣传中应使用“无需修改调用方或 AI traffic path”，不要泛称“零配置”或“纯只读”，因为当前仍需 CPA URL、management key 与网络连通性，且 queue consumption 是必要的 ingestion mutation。

### 3. 从 key-local label 走向显式 alias-level attribution

当前 Key Alias 的 authority 仍是单个 `(auth_type, identity)`；相同 alias 的多个 key 会显示为多个独立行。因此它目前是鲜明的可读性 wedge，不是已经成立的跨 key identity model。最小的下一步不是先增加复杂 owner / purpose schema，而是提供显式的“按 Alias 聚合、下钻原 key”视图，让用户在保留 traceability 的同时主动把轮换 key 归到同一业务主体。实现并验证前，不应宣传跨 key rotation 的连续归因。

### 4. Trustworthy interpretation

本项目已有 Metric Completeness、Selected Analysis Window / Fixed Operational Window、Request Evidence、cache token 语义与缺失数据显示规则。可形成“告诉用户结论能不能信”的优势，而不是堆更多图表。[领域契约](../../CONTEXT.md) 竞品资料普遍强调覆盖维度和功能数量，本轮未发现它们以 metric completeness 作为产品主叙事；这只是公开定位差异，不代表它们没有相应实现。

### 5. CPA-native installation contract

最值得补的不是更多部署平台，而是把现有 CPA 自动识别成一个明确 contract：发现同机 / 同 Compose network 的 CPA、验证 management key、验证 usage queue、检查 `usage-statistics-enabled`、生成安全 session secret、启动后跑 smoke。完成后才有资格宣传“one command from CPA to intelligence”。

### 6. Future：独立低权限 viewer

直接竞品大多将观测与管理放在同一高权限界面。CPA Usage 将来可以提供不持有 CPA management bearer、不能修改 Alias / Cost Rate、不能触发 sync / quota refresh 的独立 viewer scope。但当前只有共享 operator identity，同一个 bearer 可访问全部受保护路由；在独立 viewer auth、读写路由分离和 server-side ingestion credential 落地前，不能宣传可安全分享或 multi-user governance。

## 对产品与宣传的直接影响

### 近期必须证明

1. **Time to first insight**：从一台已运行 CPA 的机器开始，记录到首屏 KPI 可用的命令数、必填项、失败原因和耗时，并与 Keeper / CPAMP 的安装路径对照。
2. **No traffic-path change**：在 quickstart 首屏明确“不需要修改任何 AI client 的 base URL / SDK / header”。
3. **Configuration-writeback 与 queue ownership 边界**：列出所有 CPA API 调用和本地写入，证明 Key Alias / Cost Rate 不写回 CPA 配置；同时明确 Redis `LPOP` / HTTP usage-queue 会改变队列状态、双 collector 会竞争，并把 subscription mode 作为未来消除竞争所需的上游 contract；Live Capacity probe 单独披露其外部调用边界。
4. **Historical labeling**：用可复现演示展示单个 key 从 active 变 inactive 后，过去 7 / 30 / 90 天仍保留 alias；若要证明跨轮换归因，必须先实现显式 alias-level aggregation。
5. **Shared login wording**：统一使用“无二次登录”或“复用 CPA 登录”，禁止用容易被理解为关闭鉴权的“免登录”。

### 不建议追赶

- 不为对齐 CPAMP / CLIProxyAPI Dashboard 而加入 credential、provider、container、update 或 account action 管理；这会破坏最清楚的差异化边界。
- 不为对齐 Langfuse / OpenLIT 而扩展 trace、prompt、eval、agent session 平台；CPA Usage 的优势来自已经存在的 CPA 数据和较小的部署面。
- 不把 SSO / SCIM / enterprise RBAC 当近期宣传项；如果真实目标仍是个人与小团队 self-host，先做安全的一键部署、operator onboarding 与明确权限边界更直接。

## 来源索引

所有链接于 2026-08-11 检索。

- CPA Usage：本仓库 [README](../../README.md)、[CONTEXT](../../CONTEXT.md)、[project contract](../project/contract.md)、[shared login](../deploy/self-hosted-shared-login.md)
- CLIProxyAPI：[official GitHub README](https://github.com/router-for-me/CLIProxyAPI)
- CPA Usage Keeper：[official GitHub README](https://github.com/Willxup/cpa-usage-keeper)
- CPA Manager Plus：[official GitHub README](https://github.com/seakee/CPA-Manager-Plus)、[official wiki](https://github.com/seakee/CPA-Manager-Plus/wiki/Manager-Server-%E4%BD%BF%E7%94%A8%E6%8C%87%E5%8D%97)
- CLIProxyAPI Dashboard：[official GitHub README](https://github.com/itsmylife44/cliproxyapi-dashboard)
- CPA-X：[official GitHub README](https://github.com/ferretgeek/CPA-X)
- EasyCLIProxyAPI：[official GitHub README](https://github.com/router-for-me/EasyCLIProxyAPI)
- CPA-Helper：[official GitHub README](https://github.com/walkingddd/CPA-Helper)
- CLIProxyAPI-Monitor：[official GitHub README](https://github.com/sxjeru/CLIProxyAPI-Monitor)
- CPA Panel LTS：[official GitHub README](https://github.com/BlueSkyXN/CPA-Panel-LTS)
- LiteLLM：[official docs](https://docs.litellm.ai/)、[official OSS page](https://www.litellm.ai/oss)
- Helicone：[official self-host docs](https://docs.helicone.ai/getting-started/self-host/docker)、[official cost docs](https://docs.helicone.ai/guides/cookbooks/cost-tracking)
- Langfuse：[official self-host docs](https://langfuse.com/self-hosting)、[official cost docs](https://langfuse.com/docs/observability/features/token-and-cost-tracking)、[official RBAC docs](https://langfuse.com/docs/administration/rbac)
- OpenLIT：[official GitHub README](https://github.com/openlit/openlit)
- Portkey：[official Virtual Keys docs](https://portkey.ai/docs/product/ai-gateway/virtual-keys)、[official cost docs](https://portkey.ai/docs/product/observability/cost-management)、[official hybrid deployment docs](https://portkey.ai/docs/enterprise/hybrid2)
