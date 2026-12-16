# LiteAIG 功能规格说明书

> 文档状态：基于当前代码实现（工作树）整理，不是营销功能清单。  
> 适用范围：`cmd/liteaig` 单二进制、内嵌 Console、数据面网关和控制面 Admin API。  
> 相关文档：`docs/PRODUCT_ENVELOPE.md`、`docs/DEPLOYMENT.md`、`docs/WHITEPAPER.md`、`docs/GAP_ANALYSIS.md`。

---

## 1. 产品定义

LiteAIG 是一个**自托管 AI/Agent 治理平面**，把 Model、MCP Tool、A2A Agent 和 Human Approval 四类交互统一到同一条固定七阶段请求管线，并提供身份、路由、预算、护栏、审计、配置生命周期和运营视图。

### 1.1 定位

- AI 请求与 Agent 调用的统一治理入口。
- 支持多 Provider、多模型、逻辑模型、路由、凭证池、重试与回退。
- 支持租户/项目隔离、PostgreSQL RLS、虚拟密钥、预算、配额和 FinOps。
- 支持配置编排、签名 RuntimeBundle、LKG、回滚和控制面/数据面分离。
- 支持自托管、SQLite 单机、PostgreSQL + Redis Standard 档和 Enterprise profile。

### 1.2 明确不做

- 不做通用 Ingress、TLS 终止、WAF 或 Service Mesh；部署在 Kong、Higress、Envoy、Nginx 或云负载均衡之后。
- 不做 Agent Runtime、Planner、Workflow、Memory、RAG、Vector DB、Prompt IDE。
- 不做 100+ Provider 原生适配器竞赛；长尾通过 OpenAI-compatible 或 LiteLLM Bridge。
- 不做任意 Wasm/JS 插件运行时。
- 不做公网多租 SaaS 产品。

---

## 2. 部署与运行

### 2.1 二进制和 Console

`cmd/liteaig` 是单一 Go 二进制，包含：

- 数据面 Gateway；
- Admin API；
- 就绪/健康检查服务；
- 内嵌 Console 静态资源；
- 可选 OTLP/Prometheus 观测能力。

Console 通过 `web/console/dist` 嵌入二进制，发布包不需要单独部署前端。

### 2.2 运行模式

| 模式 | 说明 |
|---|---|
| `--mode=all` | 单进程同时运行 Control 和 Gateway；Lite 默认形态。 |
| `--mode=gateway` | 数据面角色；分裂部署时从 Control 拉取 RuntimeBundle。 |
| `--mode=control` | 控制面角色；提供 Admin API、配置发布和 Console。 |

`--mode=gateway|control` 要求 `--profile=standard` 或 `--profile=enterprise`。

### 2.3 产品 Profile

CLI 默认 `--profile=lite`。

| 能力 | Lite | Standard | Enterprise |
|---|---|---|---|
| 单二进制 / SQLite / 单进程 | 是 | 是 | 是 |
| 鉴权、虚拟密钥、租户/项目 | 是 | 是 | 是 |
| 路由、重试、回退、缓存 | 是 | 是 | 是 |
| 预算、配额、RPM/TPM | 是 | 是 | 是 |
| 输入/输出/流式护栏 | 是 | 是 | 是 |
| 审计、基础 evidence、配置生命周期 | 是 | 是 | 是 |
| MCP / A2A / 人工审批 | 是 | 是 | 是 |
| PostgreSQL / RLS / 租户连接池 | — | 是 | 是 |
| Redis/Valkey 协调 | — | 是 | 是 |
| Split gateway/control + 签名 Bundle | — | 是 | 是 |
| Dynamic catalog | — | 是 | 是 |
| OTLP / analytics sinks | — | 是 | 是 |
| OIDC SSO | — | — | 是 |
| Federation | — | — | 是 |
| Advanced evidence export | — | — | 是 |
| Advanced retention | — | — | 是 |
| External Layer 3 shadow guard | — | — | 是 |
| DR drill CLI（`cmd/drdrill`） | — | — | 独立 add-on |

Profile 是运行时能力边界，不是授权边界。身份、租户作用域、策略、预算和审计在所有 profile 下都必须执行。

### 2.4 启动、数据库和控制台

- `--db` 为必需项才能启用管理面和 Console；不传时 `management=false`，只有数据面/就绪服务。
- SQLite：传 `--db file:...`，自动生成/使用同目录 master key sidecar。
- PostgreSQL：传 `postgres://...`，必须设置 `LITEAIG_MASTER_KEY`。
- `--admin-addr` 默认 `127.0.0.1:8081`；`--gateway-addr` 默认 `:8082`；`--ready-addr` 默认 `:8080`。
- `--auto-ports`：检测监听端口占用，从请求端口开始寻找下一个空闲端口，并在启动日志中打印实际 `ready-addr`、`admin-addr`、`gateway-addr`。
- 首次启动没有默认账号密码，必须通过 Setup Wizard 创建第一个管理员；本机 loopback 可直接初始化，远程 Console 还需启动日志中的 `X-Bootstrap-Token`。

### 2.5 发布与运维产物

- GitHub Release 提供 Linux/macOS/Windows 自包含二进制归档和 `SHA256SUMS`。
- Dockerfile 构建 distroless、非 root 镜像。
- Helm chart 支持 Lite、Standard split-plane 和 Enterprise profile values。
- 支持 SIGTERM 优雅 drain、`/healthz`、`/readyz` 和 SQLite/PostgreSQL 持久化。
- `cmd/drdrill` 为独立 Enterprise DR 检查 CLI，不属于 `liteaig` 运行时。

---

## 3. 核心资源模型

| 资源 | 作用 |
|---|---|
| Tenant | 隔离、结算币种、默认项目和配置边界。 |
| Project | 租户内的业务/预算/数据驻留作用域。 |
| Provider | 上游模型/工具/Agent 供应商配置。 |
| Credential | Provider 凭据，支持轮换、禁用和删除。 |
| Deployment | Provider + 上游模型 + 区域 + 能力 + 上下文窗口。 |
| Logical Model | 对客户端暴露的模型别名，引用 Route Policy。 |
| Route Policy | 部署集合、优先级/加权/轮询/智能评分、策略版本。 |
| Virtual Key | 数据面访问凭证，绑定租户/项目、模型 allowlist、IP allowlist。 |
| Budget / Quota | 租户/项目/Key 级预算、Token/RPM/TPM 限制和一致性模式。 |
| Cache Policy | Exact/Semantic 缓存开关、TTL、阈值和命名空间。 |
| Guardrail Policy | 输入/输出/流式护栏、脱敏、Judge、Groundedness、shadow/canary。 |
| MCP Server / Tool | MCP 服务、工具定义、工具 ACL 和发现结果。 |
| Agent / Delegation | Agent 身份、能力、委托、任务/会话和调用图。 |
| Approval | 高风险 Tool/Agent 操作的人工审批和审计。 |
| Config Draft / Version | 配置草稿、Diff、发布、回滚、Rebase 和版本历史。 |
| RuntimeBundle / LKG | 签名快照、Data Plane 激活和 Last Known Good 回退。 |
| Usage / Request Record | 请求、usage、provider cost、outcome、latency 和归因事实。 |

---

## 4. 数据面功能

### 4.1 支持的入口协议

| 方法/路径 | 功能 |
|---|---|
| `GET /.well-known/agent-card.json` | A2A Agent Card 发布。 |
| `GET /v1/models` | OpenAI 兼容模型列表。 |
| `POST /v1/chat/completions` | Chat，支持流式和非流式。 |
| `POST /v1/responses` | OpenAI Responses 兼容入口。 |
| `POST /v1/embeddings` | Embedding。 |
| `POST /v1/rerank` | Rerank。 |
| `POST /v1/audio/transcriptions` | 语音转文字。 |
| `POST /v1/audio/translations` | 语音翻译。 |
| `POST /v1/audio/speech` | 语音合成。 |
| `POST /v1/batches` | 批量任务创建。 |
| `GET /v1/batches` | 批量任务列表。 |
| `GET /v1/batches/{id}` | 批量任务查询。 |
| `POST /v1/batches/{id}/cancel` | 批量任务取消。 |
| `POST /v1/files` / `GET /v1/files` | 文件上传和列表。 |
| `GET /v1/files/{id}` / `DELETE /v1/files/{id}` | 文件查询和删除。 |
| `GET /v1/files/{id}/content` | 文件内容读取。 |
| `POST /v1/messages` | Anthropic Messages 兼容入口。 |
| `POST /mcp` | MCP 工具调用。 |
| `POST /a2a` | A2A Agent 调用和流式交互。 |

原生 Provider 覆盖 OpenAI、Anthropic、Azure、Bedrock、Vertex、Gemini；长尾通过 OpenAI-compatible 或 LiteLLM Bridge。

### 4.2 固定七阶段请求管线

代码定义于 `internal/kernel/pipeline/stage.go` 和 `runner.go`：

1. **Admission / 入口边界**
   - Bearer/虚拟密钥认证、租户/项目作用域；
   - Body 大小上限（默认 1 MiB）；
   - 全局/租户级并发背压、队列上限和等待超时；
   - 在进入昂贵阶段前快速失败。

2. **InputGuardrail**
   - 输入内容护栏、敏感信息脱敏、工具/MCP/Agent 参数检查；
   - 基于不可变 RuntimeSnapshot 的预编译 Policy；
   - shadow/canary 观测模式；
   - 启用可逆脱敏时绕过共享 Exact/Semantic Cache。

3. **PolicyCostPreflight**
   - 审批检查、RPM/TPM 预留、预算预留；
   - Exact/Semantic Cache 查询；
   - 缓存命中返回 `SkipResolutionExecution`，跳过 Resolution/Execution；
   - 缓存命中仍执行 OutputStreamGuardrail 和 AccountingAndTelemetry。

4. **Resolution**
   - 从 RuntimeSnapshot 解析模型、Provider、Deployment、Tool 或 Agent；
   - 硬约束过滤 + 软评分路由；
   - 参数兼容性检查；
   - Context Guard 在调用上游前拒绝超上下文请求。

5. **ExecutionResilience**
   - Provider/Tool/Agent 调用；
   - 连接/首 token/流式 idle/总超时；
   - 重试、Fallback、Circuit、Credential Pool；
   - Egress SSRF/allowlist 策略；
   - 流式 collector 和单流/全局活跃流内存预算。

6. **OutputStreamGuardrail**
   - 输出护栏和 response middleware；
   - 可逆脱敏还原；
   - Inline/Buffered/Shadow 流式护栏；
   - 可选 Judge 和 Groundedness；
   - 外部 Layer 3 shadow guard 有界并发和独立超时。

7. **AccountingAndTelemetry**
   - usage/cost 终态、归因、预算对账、TPM 对账；
   - 审计、安全事件、evidence、spool/outbox；
   - 路由成功/失败指标；
   - 失败路径仍执行 Accounting，并尽量释放预算/TPM/流资源。

`pipeline.NewRunner` 在启动时校验全部七个阶段 handler；`Runner.Run` 使用 `defer` 保证 AccountingAndTelemetry 无论前面成功或失败都执行一次。

### 4.3 缓存

- Exact Cache：进程内或 Standard 档 Redis 共享。
- Semantic Cache：进程内有界向量缓存，支持 embedding 模型和相似度阈值。
- 缓存 Key 使用规范化请求；可逆脱敏启用时跳过共享缓存。
- 缓存命中不绕过输入/输出护栏，不绕过记账，不绕过预算对账。
- 默认 exact capacity 64；semantic capacity 1024；semantic lookup timeout 2s。

### 4.4 速率、配额和预算

- RPM/TPM 支持租户/项目维度；Standard 档通过 Redis 跨副本执行。
- 预算支持 soft/hard 语义；`PolicyCostPreflight` 预留，`Accounting` 对账/释放。
- 全局/租户级 backpressure 有界：默认全局 1024 并发、256 排队、2s 等待；租户默认 64 并发、8 排队、1s 等待。
- 超载返回明确 503/429，不无限排队。

### 4.5 路由

- 策略：priority、weighted、round-robin、soft（成本/延迟/负载/缓存亲和评分）。
- 先做硬约束：能力、上下文窗口、ACL、区域/驻留、健康、可用性。
- 自适应指标包含 EWMA 延迟、近似 P99、失败率、成本、缓存亲和度。
- Provider 健康由后台 probe 维护；请求路径不阻塞网络健康探测。
- 支持不可用冷却、熔断、凭证池、fallback 和会话 affinity。

### 4.6 流式和失败语义

- 单流默认最大 16 MiB；全局活跃流默认 256 MiB；超限返回 `STREAM_TOO_LARGE`/413 语义。
- 流式支持 first-token、idle 和可选总时长超时。
- Shadow 只观测，不阻断、不修改、不撤回已发送内容。
- 明确错误包括但不限于：`UNAUTHORIZED`、`FORBIDDEN`、`RATE_LIMITED`、`TPM_LIMITED`、`STREAM_TOO_LARGE`、`CONTEXT_EXCEEDED`、`CAPABILITY_REQUIRED`。

---

## 5. 控制面功能

### 5.1 认证与会话

- 首次 Setup Wizard；无默认管理员账号。
- 本地账号使用 Argon2id 密码哈希。
- 支持 OIDC SSO（Enterprise）。
- 会话 Cookie + CSRF；Admin 使用独立监听地址。
- 本地账号支持改密、忘记密码（配置 SMTP 时）、紧急重置（loopback + bootstrap token）。
- 远程初始化需要启动日志中的 `X-Bootstrap-Token`。

### 5.2 RBAC

角色包括 `system_admin`、`tenant_admin`、`tenant_operator`、`viewer`；Admin API 按角色和权限 scopes 校验。高风险操作支持 reauth / 审批。

### 5.3 配置生命周期

1. 读取当前配置；
2. 创建/编辑 Draft；
3. Diff；
4. Validate；
5. Publish；
6. 生成不可变 RuntimeSnapshot；
7. 签名 RuntimeBundle（Standard/Enterprise）；
8. Prepare/ACK；
9. 原子 Activate；
10. 失败保留 LKG；支持 Rollback 和 Rebase。

Profile 与能力校验同时作用于 Draft、Publish、Rollback、Reconcile 和 Rebase：

- Lite/Standard 不能发布包含 Federation 字段的配置；
- Enterprise 才能通过 Federation、advanced retention、advanced evidence 等能力；
- 不满足能力时返回明确的 `capability_required` 诊断或 `403 CAPABILITY_REQUIRED`。

### 5.4 Admin API 功能分组

**Setup / Auth**

- `POST /api/admin/setup`
- `POST /api/admin/session` / `DELETE /api/admin/session`
- `POST /api/admin/password/reset` / `POST /api/admin/password/change`
- `GET /api/admin/oidc/config`、`POST /api/admin/oidc/start`、`POST /api/admin/oidc/session`
- `GET /api/admin/setup/status`、`GET /api/admin/profile`

**租户 / 项目**

- `GET /api/admin/tenants`、`POST /api/admin/tenants`、`PATCH /api/admin/tenants/{id}/status`
- `GET /api/admin/projects`、`POST /api/admin/projects`
- `POST /api/admin/session/tenant`

**配置**

- `GET/POST /api/admin/config/drafts`
- `GET/PUT /api/admin/config/drafts/{id}`
- `GET /api/admin/config/drafts/{id}/diff`
- `POST /api/admin/config/drafts/{id}/publish`
- `POST /api/admin/config/rollback`
- `POST /api/admin/config/rebase`
- `GET /api/admin/config/versions`
- `GET /api/admin/runtime`
- `GET /api/admin/resource-catalog`

**资源**

- Virtual Key：`GET/POST /api/admin/keys`、`GET /api/admin/keys/{id}`、`POST /api/admin/keys/{id}/revoke`
- Credential：`POST /api/admin/credentials`、rotate/disable/delete
- MCP：`POST /api/admin/mcp-servers/{id}/discover`

**Ops / FinOps**

- `GET /api/admin/dashboard`
- `GET /api/admin/finops`
- `GET /api/admin/recommendations`
- `GET /api/admin/requests`、`GET /api/admin/requests/{id}`
- `GET /api/admin/usage/{id}`
- `GET /api/admin/health`
- `GET /api/admin/alerts`、rules / notifications / action
- `GET /api/admin/live`（SSE Live Tail，仅摘要）
- `POST /api/admin/playground`
- `POST /api/admin/circuits/reset`
- `GET /api/admin/audit`
- `GET/PUT /api/admin/audit/retention`（Enterprise capability）
- `GET /api/admin/evidence`（Enterprise `advanced_evidence`）

**Governance / Agent**

- `GET /api/admin/governance`
- `POST /api/admin/guardrail/publish`
- `GET /api/admin/security-events`
- `GET /api/admin/tool-calls`
- `POST /api/admin/simulator`
- `GET/POST/DELETE /api/admin/delegations`
- `GET /api/admin/approvals`、`POST /api/admin/approvals/{id}/action`
- `GET /api/admin/agent-graph/{rootTaskId}`
- Federation（Enterprise）：`GET /api/admin/federation`、push-outbox、suspend、discover、review

**Users**

- 列出、创建、修改角色/邮箱/状态、重置密码、删除用户、更新自己的邮箱。

### 5.5 Console 页面

内嵌 Console 提供：

- Dashboard
- FinOps / 成本洞察
- Resources / 资源与路由
- Playground
- Requests / Request Explorer
- Config / 配置版本与 Diff
- Health
- Alerts
- Governance
- Users
- Setup

Setup 完成前，首次访问 Console 应进入初始化向导；未初始化的安装不应停留在登录页。当前代码已在 Console 层增加该重定向。

---

## 6. FinOps 与计量

### 6.1 数据来源

- `usage_events` / `request_records` 记录 token、outcome、provider cost、latency、路由证据和归因信息。
- Provider Cost 与 Customer Charge 分离；内置参考价版本为 `lite-reference-v1`（USD）。
- `FinOpsView` 提供总请求、token、spend、retry/fallback cost、cache hits、semantic hits、cache savings、按项目/模型聚合和优化建议。

### 6.2 缓存节省

- 缓存节省是基于内置参考价的可避免成本估算，**不是供应商实际账单**。
- 只对能唯一解析到参考价模型的缓存命中计入 priced savings；其他计入 `unpricedSavedTokens`。
- UI 会显示参考价版本和未定价 Token 数量。

### 6.3 币种

- 当前后端 FinOps 聚合金额以 UTC/USD 参考价语义返回，`FinOpsView.currency` 当前为 `USD`。
- Console 支持统一展示币种选择：`USD`、`CNY`、`EUR`、`JPY`、`GBP`，保存在浏览器本地设置。
- 当前实现是**展示格式/单位切换**，不做汇率换算；UI 明确提示账本参考金额为 USD。
- 真正的多币种结算/FX 需要后端汇率版本和转换逻辑，尚未实现。

### 6.4 预算与配额

- 支持租户/项目/Key 级预算和 Token/RPM/TPM。
- 支持 soft/hard budget；Standard 档通过 Redis 跨副本协调。
- 预算在 `PolicyCostPreflight` 预留，在 `AccountingAndTelemetry` 对账；失败路径释放未使用预留。

---

## 7. Agentic 治理

### 7.1 MCP

- MCP Server 注册、工具发现、工具 ACL。
- MCP 工具调用与 Model 调用共用同一七阶段管线。
- 支持工具参数护栏、审批和 Tool Call Ledger。

### 7.2 A2A

- 支持 A2A Agent Card、Agent 发现/调用、流式 A2A。
- Agent 身份、委托、任务/会话、调用图、循环限制、trust boundary。
- 支持 A2A 1.0 与 0.3 兼容流量。
- Federation 在 Enterprise profile 才启用；Lite/Standard 的管理面和数据面 Federation 路径均被拒绝。

### 7.3 人工审批

- 高风险 Tool/Agent 行动可配置 `require_approval`。
- 审批在预算/配额消耗前检查；审批人必须为有效本地用户。
- 审批决定写入审计。

### 7.4 Federation / DR

- Federation 管理 API、数据面 inbound auth 和 outbound external federated relay 均受 profile/能力门禁。
- Federation 配置字段在低 profile 下 Draft/Publish/Reconcile 拒绝。
- DR 检查使用独立 `cmd/drdrill`，要求 `--profile=enterprise`；区域 LKG 检查和归档报告不进入 `liteaig` 核心运行时。

---

## 8. 可观测性与运营

- 健康：`/healthz`（进程存活）、`/readyz`（是否已加载可用 tenant runtime）。
- Prometheus metrics：请求、outcome、latency、token、预算、usage、guardrail、catalog、routing、A2A outbox、spool 等。
- OTLP：traces / metrics / logs（Standard/Enterprise）。
- ClickHouse analytics sink（Standard/Enterprise）。
- 审计事件、security events、evidence archive、Request Explorer、Decision Timeline、Live Tail（仅摘要，不流正文）。
- Alerts：默认规则导入、告警收件箱、规则/通知设置、circuit reset。
- Webhook / SMTP：告警、审批、密码重置等；Webhook 只发送白名单元数据，不发送 Prompt/响应/密钥。
- 优雅关闭：SIGTERM 后 drain in-flight 和流式请求，刷出 accounting spool 后退出。

---

## 9. 安全与隔离

- 租户是隔离边界：TenantScope、RuntimeSnapshot、PostgreSQL RLS、租户连接池、Redis namespace、cache namespace。
- SQLite master key sidecar；PostgreSQL 使用 `LITEAIG_MASTER_KEY`。
- Provider 凭据加密存储；凭据支持轮换/禁用/删除。
- Egress 统一 SSRF/allowlist 策略；外部护栏与 connector 使用同一 egress 策略。
- Mask/脱敏在事件、日志、evidence 和 Webhook 前完成；Webhook 不带 Prompt/响应/密钥。
- 缓存不绕过最新输出护栏；mask 启用时绕过共享缓存。
- 签名 RuntimeBundle + LKG，控制面故障时数据面继续用最后可用快照。
- 发布链路：CI + release preflight（Console 检查、npm audit、govulncheck、gitleaks、架构/复杂度、profile matrix、Helm、load smoke、race、容器 smoke、SBOM、跨平台二进制）。

---

## 10. 关键默认值与限制

| 项 | 默认/行为 |
|---|---|
| Profile | `lite` |
| 数据库 | `--db` 为空时管理面关闭，`management=false` |
| Admin 地址 | `127.0.0.1:8081` |
| Gateway 地址 | `:8082` |
| Ready 地址 | `:8080` |
| Body 上限 | 1 MiB |
| 单流字节上限 | 16 MiB |
| 全局活跃流字节上限 | 256 MiB |
| 全局并发/队列/等待 | 1024 / 256 / 2s |
| 租户并发/队列/等待 | 64 / 8 / 1s |
| RPM 默认 | 600 |
| Semantic cache TTL/容量 | 向量 TTL 由策略控制；容量默认 1024 |
| Exact cache 容量 | 64（有 Redis coordinator 时使用 Redis 共享缓存） |
| 密码最小长度 | 默认 8（可配置，降低有安全风险） |
| Profile 能力 | 用宿主/启动校验；不满足时启动或 API 明确报错，不静默忽略 |

---

## 11. 当前边界与未实现项

- **FinOps 币种**：UI 支持展示币种选择，但后端金额仍是 USD 参考语义，未做 FX 换算。
- **多币种结算**：`settlement_currency` 字段存在，但跨币种聚合/汇率转换尚未形成完整产品闭环。
- **Federation**：低 profile 已做管理面和数据面拒绝，但配置解析仍可能保留企业语义；深层模块物理卸载未完成。
- **DR**：`cmd/drdrill` 是独立 add-on，不包含在 `liteaig` 发布二进制中；未打包进跨平台 release assets。
- **部分实现**：Enterprise multi-AZ/region DR 自动化、分布式 Semantic Cache、SCIM、MCP Task Store/Subscription、OrgUnit/User budget execution。
- **未实现/不建设**：SAML、gRPC Extension Bridge、Slack/Teams/PagerDuty、FX/价格源、Admin API OpenAPI baseline、Terraform Provider、通用 Ingress/WAF、Agent Runtime、RAG/Vector DB。

---

## 12. 相关文档

- `docs/PRODUCT_ENVELOPE.md`：定位、profile、add-on 边界。
- `docs/DEPLOYMENT.md`：部署和配置。
- `docs/WHITEPAPER.md`：架构与设计原则。
- `docs/GATEWAY_BENCHMARK.md`：性能基线方法。
- `docs/DR_RUNBOOK.md`：备份恢复与 DR drill。
- `docs/RELEASE.md`：发布检查清单。
- `docs/GAP_ANALYSIS.md`：企业能力缺口台账。
