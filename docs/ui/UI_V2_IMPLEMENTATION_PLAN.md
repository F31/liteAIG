# LiteAIG Console V2.0 实施任务计划（M0 初稿）

> 任务状态：`TODO / IN_PROGRESS / BLOCKED / VERIFIED`。  
> 原则：真实后端契约优先；原型 mock 不得进入生产。M5 已执行：旧 Console 源码与旧 e2e 已删除，生产 embed 切换为 V2。

## 里程碑

| 里程碑 | 目标 | 放行条件 |
|---|---|---|
| M0 | 现状核验与差异台账 | API/RBAC/价格/账本证据完成；计划评审 |
| M1 | 公共 UI 基座 | Shell、主题、双语、Scope、权限、组件、错误态通过 |
| M2 | 资源与授权垂直切片 | Provider→Deployment→Model→Project grant→Key→真实请求 |
| M3 | 计量、价格与运营 | 价格版本、采购/销售/协议价、预演、账本、Profitability |
| M4 | 治理与运维 | Routing/Guardrails/Cache/Budgets/Requests/Alerts/Config/Audit |
| M5 | 全量验收与切换 | E2E、a11y、性能、embed、发布 preflight；删除旧前端 |

## 任务表

| ID | 任务 | 依赖 | 状态 | 验收 |
|---|---|---|---|---|
| M0-001 | 归档 V2 HTML/指南 | 无 | VERIFIED | `docs/ui/` 文件存在 |
| M0-002 | 当前页面/API/能力盘点 | M0-001 | VERIFIED | `UI_V2_GAP_ANALYSIS.md` |
| M0-003 | Project membership/model grant 契约核验 | 后端负责人 | VERIFIED | Membership + Model Grant + effective data-plane checks 已落地 |
| M0-004 | Pricing/Profitability 契约核验 | 后端/财务语义 | IN_PROGRESS | `UI_V2_BACKEND_CONTRACT.md` 提案已建立，待财务/后端评审 |
| M0-005 | Currency/FX 语义确认 | 后端/财务语义 | IN_PROGRESS | 文档明确禁止未换算 FX，待评审 |
| M1-001 | V2 源码目录/app shell | M0-002 | IN_PROGRESS | `src-v2` shell、导航、Dashboard 已接入；双主题/双语/响应式待完善 |
| M1-002 | Design Tokens/主题 | M1-001 | IN_PROGRESS | 已有 tokens/浅深色切换；System 与组件覆盖待补 |
| M1-003 | API client/Query keys/错误模型 | M1-001 | IN_PROGRESS | 当前复用旧 API client；V2 独立封装待迁移 |
| M1-004 | Tenant/Project/Time scope | M1-001 | IN_PROGRESS | URL scope + Project/Time selector 已接入；Tenant 切换待后端契约 |
| M1-005 | CapabilityGate/RBAC UI | M1-001 | IN_PROGRESS | ProfileProvider/CapabilityGate + 导航过滤已接入 |
| M1-006 | ServerDataTable/Drawer/Wizard/DraftBar | M1-001 | VERIFIED | PageHeader/MetricCard/MoneyDisplay/ServerDataTable/FormDrawer/Wizard/DraftBar 已完成 |
| M2-000 | Projects 列表/创建/详情 | M1 | VERIFIED | 真实 `/api/admin/projects` 列表、创建和详情 Drawer；成员/授权待契约 |
| M2-001 | Provider/Deployment 页面 | M1 | IN_PROGRESS | 真实 `/api/admin/runtime` 只读 Inventory 已完成；草稿编辑待接入 |
| M2-002 | Project members/model grants | M0-003 | VERIFIED | Project members + model grants + planner/admission/model-list intersection 已完成 |
| M2-003 | API keys 多模型 allowlist | M1 | IN_PROGRESS | 真实 list/create/reveal/revoke 已完成；项目授权交集待契约 |
| M2-004 | Playground → 真实请求详情 | M2-001 | VERIFIED | 真实非流式/流式 Playground、请求详情跳转 |
| M2-005 | Routing 策略与可解释预演 | M1 | VERIFIED | 真实 Runtime routes + `/api/admin/simulator` |
| M2-006 | Agent/Tools/MCP/Delegation/Approval | M1 | IN_PROGRESS | 真实读接口、审批、Delegation 授权/撤销、MCP discover 完成；Agent/Tool 编辑待补 |
| M3-000 | Reference price read API/UI | M1 | VERIFIED | 内置参考价列表、版本、2 位小数 |
| M3-001 | 参考价/采购价/销售价/协议价 | M0-004 | IN_PROGRESS | 版本/Preview/Project Override/Deployment+LogicalModel rate scope 已完成；最终账本待补 |
| M3-002 | 价格版本/预演 | M3-001 | IN_PROGRESS | Reference/Procurement/Selling 版本 + Preview 已完成；复杂作用域待补 |
| M3-003 | 账本/成本/计费/毛利聚合 | M0-004 | IN_PROGRESS | Profitability 聚合 + billing snapshot 写入已完成；入账触发/财务语义待补 |
| M3-004 | Cache/retry/fallback 价格证据 | M3-001 | BLOCKED | T-PRICE-05..07 |
| M4-001 | Routing/Guardrails/Cache/Budgets | M1 | IN_PROGRESS | Routing/Guardrails/Cache/Budgets 观测页面已完成；策略编辑走 Config，自动化验收待补 |
| M4-002 | Requests/Decision Timeline/Live Tail | M1 | IN_PROGRESS | 请求列表/详情/Decision Timeline/Live Tail/搜索/Outcome/模型/Project 过滤已完成；自动化验收待补 |
| M4-003 | Alerts/Health/Circuits | M1 | IN_PROGRESS | Health/Provider/Circuit、Alert rules/import defaults/notifications、Ack/Resolve、Circuit reset 已完成；自动化验收待补 |
| M4-004 | Config/Audit/Organization/Settings | M1 | IN_PROGRESS | Config、Users、Audit、Settings 已完成；部门/角色待补 |
| M4-007 | Platform Tenants | M1 | IN_PROGRESS | 真实 list/create/status；Shared Providers 待契约 |
| M4-008 | Compliance Evidence | M1 | VERIFIED | 真实 `/api/admin/evidence` + 时间范围 + JSON 下载 |
| M4-009 | Integrations status | M1 | IN_PROGRESS | OIDC/Webhook 真实状态；OTLP/Secret/Egress 无配置 API |
| M5-001 | 页面 parity 与视觉验收 | M2-M4 | TODO | 原型对照 |
| M5-002 | E2E/axe/Lighthouse | M5-001 | TODO | 门禁通过 |
| M5-003 | Go embed/构建/发布 preflight | M5-002 | TODO | 单二进制可用 |
| M5-004 | 删除旧前端与文档更新 | M5-003 | DONE | 旧 `src`、旧样式、旧 e2e 已删除；生产入口为 V2 |

## 当前阻塞

1. Pricing/Profitability 后端 API 和价格模型未确认。
2. Project membership/model grant API 未确认。
3. 多币种 FX 未实现，当前只能展示 USD 参考金额。
4. 原型引用的 `LiteAIG_V2_*.png` 未提供；视觉只能以 HTML 为准。

## 旧前端处理策略

- 旧 Console 继续作为生产 fallback，不删、不切 build。
- V2 在独立分支/源码目录开发，禁止把原型合成数据接入生产。
- M5 验收通过后一次性切换构建并删除旧页面；旧实现保留在 git tag/commit。

## 当前 M1 落地说明

- 新入口：`web/console/v2.html`
- 新源码：`web/console/src-v2/`
- 新构建：`web/console/vite.v2.config.ts`，输出 `dist-v2/`
- `npm run dev:v2`：本地 V2 预览
- `npm run build:v2`：V2 类型检查 + 构建
- 旧 `web/console/src`、旧 `dist`、Go embed、生产 release 均未切换。
- V2 当前复用旧 API client/Query/i18n/Login/Setup，M5 前会迁移到 V2 独立目录并删除旧实现。
- 当前 V2 主 chunk 约 724KB（未压缩），后续 M1/M2 必须做路由/图表/Antd 依赖拆分并做 bundle 预算。

## 本轮 M2 初始切片

- 新增 `features/projects/ProjectsPage.tsx`：
  - 使用真实 `GET /api/admin/projects`
  - 使用真实 `POST /api/admin/projects`
  - 表格空态/加载/错误/重试通过 `ServerDataTable`
  - 项目成员、模型授权明确标记为后端契约待补
- 新增 `components/data/ServerDataTable.tsx`。
- Projects 页面已改为路由级 lazy load，避免进入 V2 初始 chunk。

## 本轮补充

- 新增 `components/feedback/Wizard.tsx`：多步骤表单外壳，含步骤、回退、下一步、完成和提交状态。
- 新增 `components/feedback/DraftBar.tsx` + `stores/draft.ts`：全局未发布变更提示条，已接入 AppShell。
- 新增 DraftBar 单元测试。
- V2 路由级 lazy load 已用于 Projects；主 chunk 仍约 727KB，后续继续拆分 Antd vendor。

## 本轮 M2 增量

- 新增 `features/models/ModelsPage.tsx`：
  - 真实 `GET /api/admin/runtime`
  - Providers / Deployments / Logical Models / Routes 四个 Tab
  - 真实状态、模型、区域、上下文、路由候选展示
  - 编辑操作统一提示进入 Config Changes，不在页面内伪造保存
- ModelsPage 路由级 lazy load。
- ServerDataTable 自身被 Vite 拆分为独立 chunk，Projects/Models 共用。

## 本轮 M4 初始切片

- 新增 `features/config/ConfigPage.tsx`：
  - 真实 draft 列表、创建、JSON 编辑、保存、发布
  - 真实 Diff 展示，敏感字段标记为掩码
  - 真实版本列表与回滚入口
  - 错误处理覆盖 CAPABILITY_REQUIRED / REVISION_CONFLICT
  - 与全局 DraftBar 联动
- ConfigPage 路由级 lazy load。
- Audit / Organization / Settings 仍待后续。

## 本轮 M2 API Keys

- 新增 `features/keys/KeysPage.tsx`：
  - 真实 `GET /api/admin/keys`
  - 真实 `POST /api/admin/keys`
  - 真实单次 Secret reveal / GET key
  - 真实 revoke + reauth
  
  - 项目、模型 allowlist、IP allowlist 表单
  - 敏感密钥仅展示一次，关闭后清除
- 明确提示 effective allowlist 由后端项目/模型授权决定。
- 路由级 lazy load。

## 本轮 M4 Requests

- 新增 `features/requests/RequestsPage.tsx`：
  - 真实 `GET /api/admin/requests`
  - 真实 `GET /api/admin/requests/{id}`
  - 请求详情、token、provider cost、延迟、guardrail、snapshot/security epoch
  - 实际 attempts 和 route evidence 生成 Decision Timeline
  - 点击列表进入详情
- Requests 页面路由级 lazy load。
- Live Tail、筛选、项目 scope 联动仍待后续。

## 本轮 Requests Live Tail

- 新增 `features/requests/LiveTailPanel.tsx`：
  - 复用可取消 SSE 订阅
  - 仅接收 `request.summary`
  - 最多保留 50 条摘要
  - 支持暂停/继续、清空
  - 不渲染 Prompt、响应正文或密钥
  - SSE 断线重连状态可见
- 已挂载到 Requests 列表页。

## 本轮 Requests 过滤与 Scope

- Requests 列表新增：
  - Request ID / 模型 / 部署全文搜索
  - Outcome 过滤
  - Logical Model 过滤
  - 当前 URL Project Scope 过滤
  - 清除筛选和结果计数
- 仍保留 Decision Timeline 与 Live Tail summary。

## 本轮 Health / Alerts

- 新增 `features/health/HealthPage.tsx`：
  - 真实 `GET /api/admin/health`
  - Provider 健康、reason、circuit state
  - Runtime ready / config drift 指标
- 新增 `features/alerts/AlertsPage.tsx`：
  - 真实 `GET /api/admin/alerts`
  - 状态/严重度过滤
  - Ack / Resolve 真实动作
  - 规则管理、通知设置、默认规则导入、Circuit reset 仍待后续
- 两个页面均为路由级 lazy load。

## 本轮 Alerts 完整化

- Alerts 新增：
  - 规则列表
  - 导入默认规则
  - 新建规则 Drawer
  - 通知设置读取/保存/删除
  - requiresRestart 提示
  - Webhook 只发送白名单元数据的说明
- Health 新增：
  - Circuit reset 真实动作，带确认和后端审计提示
- Health/Alerts 仍为路由级 lazy load。

## 本轮 Routing

- 新增 `features/routing/RoutingPage.tsx`：
  - 真实 `GET /api/admin/runtime` 路由策略
  - 真实 `/api/admin/simulator` 路由预演
  - logical model / project / capabilities / requiresTools 输入
  - selected、fallback、各 deployment eligibility/score/breakdown
  - 明确使用真实 RuntimeSnapshot 与后端指标，不使用前端 Mock 评分
- Routing 页面路由级 lazy load。

## 本轮 Guardrails

- 新增 `features/guardrails/GuardrailsPage.tsx`：
  - 真实 `GET /api/admin/governance`
  - Guardrail mode / rule count / judge / groundedness
  - 真实 `/api/admin/security-events`
  - 真实 `/api/admin/tool-calls`
  - 明确策略修改走 Config Draft/Publish，不绕过发布流程
- Guardrails 页面路由级 lazy load。
- Cache / Limits & Budgets 页面仍待后续。

## 本轮 Cache / Limits & Budgets

- 新增 `features/cache/CachePage.tsx`：
  - 真实 `GET /api/admin/runtime`
  - Exact cache enabled/TTL/namespace version
  - Semantic cache enabled/model/threshold
  - 明确脱敏绕过共享缓存、编辑走 Config
- 新增 `features/limits/LimitsPage.tsx`：
  - 真实 runtime budgets
  - tenant/project/key scope
  - window、token limit、mode、consistency
  - 明确预算预留/对账在数据面，编辑走 Config
- 两页均为路由级 lazy load。

## 本轮 Playground

- 新增 `features/playground/PlaygroundPage.tsx`：
  - 真实 `GET /api/admin/runtime` 模型列表
  - 真实非流式 `POST /api/admin/playground`
  - 真实流式 SSE Playground
  - 输出、部署、Token、延迟、成本
  - 失败请求直接跳转 Request detail
  - 前置检查：模型和输入必填
- Playground 页面路由级 lazy load。

## 本轮 Agent & Tools

- 新增 `features/agents/AgentsPage.tsx`：
  - 真实 `/api/admin/governance` Agents / Tools / MCP
  - 真实 `/api/admin/tool-calls`
  - 真实 `/api/admin/approvals`
  - 真实 `/api/admin/delegations`
  - 六个 Tab：Agents、Tools、MCP、Tool calls、Approvals、Delegations
  - 明确审批决策、Delegation 授权/撤销、MCP discover 尚未接入
- Agents 页面路由级 lazy load。

## 本轮 MCP Discover / Approval / Delegation

- Agents 页面新增：
  - MCP discover 真实 `POST /api/admin/mcp-servers/{id}/discover`
  - 发现结果 Modal 展示，不自动写入 Config
  - Approval approve / reject 真实操作
  - Delegation grant / revoke 真实操作
- 明确发现结果必须通过 Config 发布流程生效。

## 本轮 Users

- 新增 `features/users/UsersPage.tsx`：
  - 真实 `/api/admin/users`
  - 创建用户
  - 角色修改
  - 启用/禁用
  - 重置密码
  - 删除用户
  - 当前用户识别
- 明确部门/项目成员/项目角色仍需 Organization/Project Membership 后端契约。
- Users 页面路由级 lazy load。

## 本轮 Audit

- 新增 `features/audit/AuditPage.tsx`：
  - 真实 `GET /api/admin/audit`
  - action / resource / actor 全文搜索
  - action / result 过滤
  - 结果计数和清除筛选
  - 资源类型 + ID code 展示
- Audit 页面路由级 lazy load。

## 本轮 FinOps / Settings

- 新增 `features/finops/FinOpsPage.tsx`：
  - 真实 `/finops` 与 `/recommendations`
  - 用量、Token、Spend、Cache、Retry/Fallback
  - 按项目/模型聚合
  - 2 位小数、币种展示、参考价与未定价 Token 说明
- 新增 `features/settings/SettingsPage.tsx`：
  - 真实 `/me`、`/profile`
  - 语言、主题、展示币种偏好
  - Profile/Capabilities 显示
  - 不直接修改 RuntimeSnapshot，配置统一走 Config Draft/Publish
- 两页均路由级 lazy load。

## 本轮 Platform Tenants

- 新增 `features/tenants/TenantsPage.tsx`：
  - 真实 `/api/admin/tenants`
  - 创建租户
  - 结算币种、默认项目、residency enforcement
  - 启用/暂停租户
  - 明确 Shared Providers / 跨租户共享资源仍缺契约
- Tenants 页面路由级 lazy load。

## 本轮 Compliance Evidence

- 新增 `features/compliance/CompliancePage.tsx`：
  - 真实 `GET /api/admin/evidence?from=&to=`
  - 时间范围过滤
  - EvidenceRecord 列表
  - JSON 下载
  - 明确 advanced_evidence Enterprise 门禁与敏感内容排除
- Compliance 页面路由级 lazy load。

## 本轮 Integrations

- 新增 `features/integrations/IntegrationsPage.tsx`：
  - 真实 `/api/admin/oidc/config`
  - 真实 `/api/admin/alerts/notifications`
  - OIDC 与 Webhook 状态展示
  - OTLP/Analytics、Secret/Egress 明确标记当前无 Admin 配置 API
  - 不伪造连接器创建/测试/启停
- Integrations 页面路由级 lazy load。

## 本轮 Project Membership

- 新增迁移 `049_project_memberships.sql`，owner `organization`，并接入 PostgreSQL RLS。
- 新增 `project_memberships` repository：list / upsert / remove。
- 新增后端 API：
  - `GET /api/admin/projects/{id}/members`
  - `POST /api/admin/projects/{id}/members`
  - `DELETE /api/admin/projects/{id}/members/{principalId}`
- V2 Projects 详情 Drawer 增加项目成员列表、添加成员、移除成员。
- 禁止删除最后一个 project_admin。
- 增加 SQL repository 测试。
- Model Grant 仍未实现，是下一步。

## 本轮 Project Model Grant

- 新增迁移 `050_project_model_grants.sql`，owner `organization`，并接入 PostgreSQL RLS。
- 新增 repository：list / upsert / remove。
- 新增 Admin API：
  - `GET /api/admin/projects/{id}/models`
  - `POST /api/admin/projects/{id}/models`
  - `DELETE /api/admin/projects/{id}/models/{model}`
- V2 Projects 详情 Drawer 增加模型授权列表、添加和撤销。
- 明确：effective API key model allowlist 将是 project grants 与 key allowlist 的交集，数据面接入仍待完成。
- SQL repository 测试覆盖 grant 添加/列表/撤销。

## 本轮 Effective Model Grant

- Project Model Grant 已进入 RuntimeSnapshot。
- config.Service 增加 ProjectGrantLoader，publish/rollback/reconcile/ReconcileAll 编译时注入 grants。
- Planner、Admission、`/v1/models` 均执行：
  `key allowlist ∩ project model grants`。
- 新增 runtime snapshot 与 OpenAI models 的 grant 测试。
- Project grant 变更后会触发 ReconcileAll 刷新数据面快照。
- M0-003 / M2-002 标记为 `VERIFIED`。

## 本轮 Model Grant 增量刷新

- 新增 `config.Service.ReconcileTenant`：
  - 只重编译/激活目标租户最新已发布版本；
  - 保留 fast-published guardrail overlay；
  - 没有已发布版本时安全返回，不触发全量 reconcile。
- Project Model Grant 添加/撤销后改为租户级刷新，不再调用 ReconcileAll。
- 数据面 `/v1/models`、Planner、Admission 继续使用 effective model grant。

## 本轮 Project Access 自动化验收

- 新增 `TestProjectAccessRoutes`：
  - GET/POST/DELETE project members
  - GET/POST/DELETE project model grants
  - 非法空 principal / 空 logical model 返回 400
- 与已有 SQL repository 测试共同覆盖：
  - 表/RLS 数据路径
  - Admin API 路由与请求校验

## 本轮 Pricing Reference

- 新增后端 `GET /api/admin/pricing/reference`：
  - 返回内置 `lite-reference-v1` 版本和模型费率；
  - input/output/cache read/cache write。
- 新增 V2 `features/pricing/PricingPage.tsx`：
  - 真实参考价列表
  - 2 位小数
  - 明确参考价不是供应商账单
  - 采购价、销售价、项目协议价、版本编辑和 Pricing Preview 仍待实现。
- Pricing 页面路由级 lazy load。
- M3-000 标记为 `VERIFIED`。

## 本轮 Pricing Preview

- 新增 `POST /api/admin/pricing/preview`：
  - 按 Logical Model 路由解析 upstream model
  - 使用内置 `lite-reference-v1` 参考价
  - 计算 input/output/cache read/cache write 预估成本
- V2 Pricing 页面新增定价预演表单：
  - Logical Model
  - Input / Output / Cache Read / Cache Write tokens
  - upstream model、版本、预估成本
- 明确 Preview 只使用内置参考价，采购价/销售价/协议价/版本编辑仍待实现。

## 本轮 Pricing Versions

- 新增迁移 `051_pricing_versions.sql`：
  - tenant-scoped immutable price versions
  - kind：reference/procurement/selling
  - active/archived
  - rates_json
  - 单租户/kind 唯一 active 版本
- 新增 SQL PricingStore：
  - ListVersions
  - ActiveVersion
  - CreateVersion（归档旧 active 并创建新 active）
- 新增 Admin API：
  - `GET /api/admin/pricing/versions?kind=reference`
  - `POST /api/admin/pricing/versions`
- `PricingReference` 与 `PricingPreview` 已优先使用租户 active Reference Version，缺少时回退内置 `lite-reference-v1`。
- V2 Pricing 页面新增参考价版本列表和创建 Drawer（多模型费率）。
- 新增 SQL PricingStore 生命周期测试。
- Procurement/Selling/Project Override 和 Profitability 仍待后续。

## 本轮 Pricing Kinds

- Pricing 页面新增 kind 选择：
  - reference
  - procurement
  - selling
- 版本列表按 kind 查询。
- 新建价格版本按当前 kind 创建并激活。
- Pricing Preview 支持 kind：
  - reference 使用租户 active reference 或内置 fallback；
  - procurement/selling 使用对应 active tenant 版本；
  - 无对应版本时返回不可定价。
- 仍需补充：
  - procurement 与 deployment/contract 作用域
  - selling 与 logical model/project override
  - 项目协议价
  - 价格版本显式激活/回滚 UI

## 本轮 Project Price Override

- 新增迁移 `052_project_price_overrides.sql`（finops owner，RLS）。
- PricingStore 新增 Project Override list/upsert/remove。
- Admin API：
  - `GET /api/admin/projects/{id}/price-overrides`
  - `POST /api/admin/projects/{id}/price-overrides`
  - `DELETE /api/admin/projects/{id}/price-overrides/{model}`
- V2 Projects 详情 Drawer 新增项目价格覆盖列表、添加和删除。
- Pricing Preview 在 `kind=selling` 且带 projectId 时优先使用 Project Override。
- 新增 SQL/Admin API 测试。
- 仍待：
  - Procurement 与 Deployment/Contract 作用域
  - Selling version 与 logical model 作用域的精确匹配
  - Profitability 聚合和最终账本计费

## 本轮 Profitability

- 新增 `GET /api/admin/profitability`：
  - Billed / Direct Cost / Gross Margin / Margin Rate
  - Priced / Unpriced requests
  - 按项目、按逻辑模型聚合
  - Selling Price active version + Project Price Override
- 未定价、缺 provider cost、币种不一致的请求不参与毛利计算。
- 新增 V2 `features/profitability/ProfitabilityPage.tsx`：
  - 指标卡和项目/模型表
  - 2 位小数
  - 明确未定价不是零价
- Profitability 页面路由级 lazy load。
- 仍待：最终账本持久化/对外计费、FX、采购价作用域与显式版本激活 UI。

## 本轮 Pricing Scope / Profitability

- PricingRate 新增作用域字段：
  - logicalModel
  - deploymentId
- V2 Pricing 版本编辑支持填写 Logical Model / Deployment 作用域。
- Pricing Preview：
  - selling 优先匹配 logical model rate 或 project override；
  - procurement 匹配 deployment rate，其次 upstream model。
- 新增 `GET /api/admin/profitability` 和 Profitability V2 页面：
  - 使用 active selling version + project override 计算 billed；
  - provider cost 与 billed 都不完整时计入 unpriced；
  - 展示项目/模型毛利与毛利率。
- 仍待：最终账本持久化、FX、采购合同/作用域解析、Profitability 财务语义（退款/税/账期）。

## 本轮 Pricing Activation / Scope Validation

- PricingStore 新增 ActivateVersion：
  - 归档当前 active
  - 激活指定 archived 版本
  - 单事务完成
- Admin API：
  - `POST /api/admin/pricing/versions/{id}/activate`
- V2 Pricing 版本列表增加 Activate 操作。
- CreatePricingVersion 增加作用域校验：
  - logicalModel 必须存在于 active RuntimeSnapshot
  - deploymentId 必须存在于 active RuntimeSnapshot
- PricingRate 支持 logicalModel / deploymentId 作用域。
- Pricing Preview 按 kind 匹配作用域费率。
- SQL PricingStore 测试覆盖 activate 切换。

## 本轮 Billing Ledger Snapshot

- 新增迁移 `053_billing_ledger.sql`（finops owner，RLS）。
- 新增 `POST /api/admin/billing/snapshot`：
  - 读取当前窗口 usage/request facts
  - 使用 active selling version / project override
  - 写入 `billing_ledger_entries`
  - 记录 billed、currency、provider cost、gross margin、pricing version/source
- V2 Profitability 页面新增“写入计费账本”按钮。
- PricingStore 新增 `UpsertBillingEntries`，SQL 测试覆盖写入。
- Profitability 指标仍按实时聚合展示；账本读取/重算 UI 待后续。

## 本轮 Append-only Billing Ledger

- 迁移 `054_billing_ledger_append_only.sql`：
  - 删除早期可变 billing ledger
  - `billing_periods` open/locked
  - `billing_snapshots` 快照头
  - `billing_ledger_entries` 以 (tenant, snapshot, request) 为主键
- PricingStore：
  - `CreateBillingSnapshot`：先检查账期锁定，再写入不可变快照和明细
  - `LockBillingPeriod`：账期锁定
- Admin API：
  - `POST /api/admin/billing/snapshot` 接收 `period`
  - `POST /api/admin/billing/periods/{period}/lock`
- V2 Profitability 页面新增：
  - 账期输入
  - 写入计费账本
  - 锁定账期
- SQL 测试覆盖：
  - 同一账期多次 snapshot 追加
  - 锁定后 snapshot 返回 `ErrBillingPeriodLocked`
- 仍未：Profitability 从 ledger 读取、账期列表/解锁、快照对比、税/退款/调整单。

## 本轮 Profitability Ledger Read

- Profitability API 支持 `?source=live|ledger`：
  - live：当前窗口实时聚合
  - ledger：读取最新 billing snapshot + entries
- Ledger 聚合返回 snapshotId、period、billed/cost/margin/unpriced。
- V2 Profitability 页面新增 Live / Latest ledger 切换和 snapshot/period 标签。
- 仍待：账期列表、快照对比、自动结账、税/退款/调整单、FX。

## 本轮账期与历史快照

- Billing 查询：
  - `GET /api/admin/billing/periods`
  - `GET /api/admin/billing/snapshots?period=YYYY-MM`
  - Profitability ledger 支持 `snapshotId` 选择历史快照
- Store 新增 `GetBillingSnapshot`、`ListBillingSnapshots`、`ListBillingPeriods`。
- V2 Profitability：
  - 账期选择显示 open/locked 与快照数
  - ledger 模式可选历史 snapshot
  - 修正写入 snapshot 时未提交 period 的问题
- 测试覆盖账期 open/locked、snapshot 列表和历史读取。
- 仍待：自动结账调度、快照对比、反结账、税/退款/调整单、FX。

## 本轮自动结账

- 新增 `POST /api/admin/billing/periods/{period}/settle`：
  - 按账期过滤请求
  - 生成最终 snapshot
  - 同事务锁定账期
- PricingStore 新增 `SettleBillingPeriod`：
  - 条件更新 `open -> locked` 抢占账期
  - 并发/重试幂等，第二次返回 0
- 后台任务：
  - 每小时结算上一个 UTC 自然月
  - 使用 coordination lease，单实例执行
  - `system:billing` 作为操作者
- AccountingRepository 新增 `ListRequestsForPeriod`：
  - UTC 月区间过滤 `received_at`
  - 单次上限 10k，超大租户后续改服务端聚合
- V2 Profitability 新增“结账并锁定”，保留“仅锁定”。
- 测试覆盖账期快照、锁定、重复结算幂等、按账期过滤。
- 仍待：反结账、账期关账审批、税/退款/调整单、FX、超 10k 聚合。

## 本轮重开账期

- 新增 `POST /api/admin/billing/periods/{period}/reopen`：
  - 仅允许 locked -> open
  - 保留所有历史 immutable snapshots
  - 设置 `auto_close=false`
- 自动结账只处理 `auto_close=true` 的 open 账期，重开后不会被下一小时再次自动锁定。
- 手动“结账并锁定”仍可关闭重开账期。
- V2 Profitability：
  - locked 账期显示“重开账期”
  - 重开账期标记为“手动关账”
- 迁移 `055_billing_period_reopen.sql`。
- 测试覆盖重开、自动结账跳过、手动再关账、未锁定账期重开报错。
- 仍待：结账审批、Snapshot 对比、税/退款/调整单、FX。

## 本轮重开审计与快照差异

- 重开账期必须填写 `reason`：
  - API 校验非空
  - 成功后写 tenant audit：
    - action `billing.period.reopen`
    - resource type `billing_period`
    - resource id 携带账期与原因
- V2 重开改为 Modal，强制输入原因。
- 新增 Snapshot 对比：
  - `GET /api/admin/billing/snapshots/diff?base=&target=`
  - 按 requestId 对比 added/removed/changed
  - 比较 billed amount 与 pricing version
  - 最多返回 500 条差异
- V2 Profitability：
  - ledger 模式可选择基准 Snapshot
  - 展示 added/removed/changed 数量与差异明细
- 仍待：结账审批流、差异导出、税/退款/调整单、FX。

## 本轮结构化审计详情

- audit_events.details 已贯通读写：
  - AuditRecorder.RecordWithDetails
  - AuditRepository 返回 Details
- 重开账期审计改为结构化：
  - resource_id = period
  - details = {period, reason}
- V2 Audit 页面新增 Details 列。
- 测试覆盖 details 写入与读取。
- 仍待：结账审批流、审批人权限、差异字段扩展与导出。

## 本轮结账审批

- 迁移 `055_billing_period_reopen.sql` 追加 `billing_settlement_requests`：
  - pending / approved / rejected
  - 申请原因、申请人与时间
  - 审批人、审批时间与意见
- API：
  - `POST /billing/periods/{period}/settle-request`
  - `POST /billing/periods/{period}/settle-decision`
  - `GET /billing/settlement-requests`
- 审批权限：
  - 新增 `billing.settle.approve`
  - system_admin / tenant_admin 可审批
  - 路由使用 RBAC 强制校验
- 批准时先结算并锁定账期，再记录审批结果；失败可重试。
- 驳回只记录审批结果，不改账期。
- V2 Profitability：
  - “申请结账”必填原因
  - pending 时显示批准/驳回
  - 驳回必须填写原因
- 测试覆盖申请、读取、列表、批准、重复审批失败。
- 仍待：申请人/审批人分离、快照差异字段扩展、导出、税/退款/调整单、FX。

## 本轮强制审批

- 删除直接结账/锁定入口：
  - `POST /billing/periods/{period}/settle`
  - `POST /billing/periods/{period}/lock`
- 自动结账不再直接锁定：
  - 上一 UTC 月自动创建 pending 结账申请
  - 已有申请、locked 或 auto_close=false 的账期跳过
  - 自动申请操作者为 `system:billing`
- 申请人/审批人分离：
  - requester 不能批准自己的申请
  - 返回 `ErrSettlementSelfApproval`
- 审批仍要求 `billing.settle.approve`。
- V2：
  - 移除“结账并锁定”和“仅锁定”
  - 申请按钮在 locked / pending 时禁用
- 测试更新：
  - RBAC 验证 operator/viewer 不能审批
  - 账期结算、重开、审批存储流程保持通过
- 仍待：审批通知、完整多轮审批历史、差异字段扩展与导出。

## 本轮审批历史与在页提醒

- 新增 `billing_settlement_events`：
  - requested / approved / rejected
  - actor、reason、occurred_at
  - 每轮申请与审批都追加，不覆盖历史
- 申请、批准、驳回在事务中写事件和最新状态。
- 新增 API：
  - `GET /api/admin/billing/settlement-events?period=YYYY-MM`
- V2 Profitability：
  - pending 时顶部 Alert 提醒待审批
  - 展示审批历史表
- 自动结账只创建申请；V2 无直接结账/锁定入口。
- 仍待：Webhook/邮件审批通知、申请人/审批人分离后的多管理员引导、差异字段扩展与导出。

## 本轮审批通知

- 审批申请/批准/驳回触发租户通知：
  - 复用 Notification Settings 的 Webhook targets
  - 事件类型 approval.created / approval.approved / approval.rejected
  - 只发送 action、status、period、severity，不发送原因
  - 异步发送，失败仅记录日志
- NotificationEvent 元数据白名单增加 period。
- 页面内仍有待审批 Alert。
- 仍待：SMTP 审批通知、审批历史分页与导出、差异字段扩展。

## 本轮审批历史分页与导出

- `ListBillingSettlementEvents` 支持 limit/offset：
  - 默认 50
  - 最大 5000
- `GET /billing/settlement-events` 支持 `limit` / `offset`。
- 新增 `GET /billing/settlement-events/export?period=YYYY-MM`：
  - text/csv
  - 字段 period, action, actor, reason, occurred_at
- V2 Profitability：
  - 审批历史服务端分页，每页 20
  - 新增导出 CSV
- 测试覆盖 limit/offset 第二页。
- 仍待：Snapshot 差异字段扩展与导出、SMTP 审批邮件。

## 本轮 Snapshot 差异扩展

- Diff 现在比较：
  - billed amount
  - pricing version
  - provider cost
  - gross margin
  - currency
- Diff 明细新增 base/target cost、margin、currency。
- 新增 `GET /billing/snapshots/diff/export?base=&target=`：
  - CSV 包含计费、成本、毛利、币种
- V2 Profitability：
  - 差异表展示成本、毛利、币种
  - 新增差异 CSV 导出
- 增加纯函数 diff 单元测试，覆盖 cost/margin 变化。
- 仍待：500 条截断、异步大导出、SMTP 审批邮件、税/退款/调整单、FX。

## 本轮导出不截断与 SMTP 通知

- Snapshot diff 移除 500 条截断：
  - API 返回完整差异
  - CSV 导出完整差异
  - V2 差异表客户端分页，每页 20
- 审批通知增加 SMTP：
  - 复用现有 alert SMTP sender / Mail.AlertTo
  - 与 Webhook 一起异步发送
  - 仍不包含审批原因
- 测试覆盖 501 条差异不被截断。
- 仍待：真正的异步导出任务、专用审批邮件模板、税/退款/调整单、FX。

## 本轮专用审批邮件

- 新增 `settlementEmailFor`：
  - 复用 MailOptions SMTP 配置
  - 收件人使用 Mail.AlertTo
  - 独立审批邮件主题与正文
  - 内容仅 period/status/tenant，不含审批原因
- ControlBackend 增加 `SetSettlementEmail`：
  - Webhook 仍异步发送
  - SMTP 审批邮件异步发送
  - 取消复用通用 alert 邮件模板，避免重复/误导
- 仍待：异步导出任务、税/退款/调整单、FX、Webhook 重试。

## 本轮异步导出任务

- 新增 `billing_export_jobs`：
  - queued / running / completed / failed
  - settlement_events / snapshot_diff
  - 保存文件名、CSV 内容、错误
- API：
  - `POST /billing/export-jobs`
  - `GET /billing/export-jobs`
  - `GET /billing/export-jobs/{id}/download`
- 后台 worker：
  - 每 5 秒扫描活跃租户的 queued job
  - singleton coordination lease
  - 生成 CSV 后写回任务
- V2 Profitability：
  - 审批历史与 Snapshot 差异支持“后台导出”
  - 展示导出任务状态和下载链接
  - 任务列表 5 秒轮询
- 测试覆盖：
  - 创建/claim/complete/get/list 导出任务
- 已知限制：
  - 每租户最多扫描最近 100 个任务
  - 结算事件导出上限 5000 条
  - 下载直接返回 CSV，无签名 URL/TTL
  - 任务内容存 DB，大文件会占用数据库空间

## 本轮导出重试与签名下载

- 导出任务新增 attempts：
  - 每次 claim 自增
  - failed 且 attempts < 3 自动 requeue
  - 3 次后保持 failed
- 下载改为签名链接：
  - HMAC-SHA256，使用 pepper 派生密钥
  - 15 分钟过期
  - 缺少/过期/错误 token 拒绝
  - 仅在 completed 时签发
- V2 下载链接自动带 expires/token。
- 测试覆盖 claim attempts、failed requeue、下载令牌基础路径。
- 仍待：对象存储落盘、签名 URL 撤销、失败原因展示、CSV BOM。

## 本轮导出文件落盘与撤销

- 导出 CSV 默认写入文件系统：
  - SQLite：数据库目录下 `liteaig-exports/<tenant>/<job>.csv`
  - 有 accounting spool dir：`<spool>/exports/...`
  - Postgres 无 spool dir 时回退到 DB content
  - 文件权限 0600，目录 0700
- 下载时从文件读取；DB 不再保存常规大内容。
- 新增撤销：
  - `POST /billing/export-jobs/{id}/revoke`
  - 撤销后签名链接拒绝
  - 同时删除落盘文件
- V2：
  - 导出任务显示 attempts、error、revoked
  - 支持撤销下载
- 测试覆盖文件写入/读取与撤销标记。
- 仍待：真正 S3/MinIO 适配、文件生命周期清理、失败原因更细粒度。

## 本轮 BlobStore 抽象

- 新增 `internal/platform/blob`：
  - `Store` 接口：Put/Get/Delete
  - `Local` 文件系统实现
  - 防止 `..` / 绝对路径逃逸
  - 文件 0600，目录 0700
- ControlBackend 导出改为依赖 BlobStore：
  - 完成导出时 Put
  - 下载时 Get
  - 撤销时 Delete
  - 无 BlobStore 时回退 DB content
- App 自动装配：
  - SQLite 数据目录 `liteaig-exports`
  - accounting spool dir `exports`
- 测试覆盖本地 Blob 读写、删除、路径逃逸拒绝。
- 仍待：S3/MinIO 适配器、导出过期清理、真正多实例共享存储。

## 简化导出下载

- 回退 BlobStore 抽象与 HMAC 签名 URL：
  - 当前单实例部署不需要对象存储适配层
  - 删除 `internal/platform/blob`
  - 删除下载 token/expiry 逻辑
- 保留更直接的做法：
  - 导出任务 + 本地文件
  - 同源 Admin API 鉴权下载
  - 撤销时删除文件
  - 失败重试、attempts、error 展示
- 本地目录仍按 SQLite 数据目录或 accounting spool 派生。
- 暂不引入 S3/MinIO，等多实例共享需求明确后再加。

## M5 清理执行记录

- 删除 `web/console/src/`（旧 App、页面、组件、旧样式、旧测试）。
- 共享 API/认证/i18n/query 迁入 `web/console/src-v2/lib/`。
- Login/Setup 迁入 `src-v2/features/auth/` 并使用 V2 样式。
- `web/console/index.html` 直接指向 `src-v2/main.tsx`。
- 删除 `v2.html`、`vite.v2.config.ts`、`tsconfig.v2.json`、`dist-v2/`。
- `npm run build` 现在直接输出 `dist/`，Go embed 无需切换。
- 删除旧 Playwright e2e 与 `test:e2e`；保留 V2 单测/格式/i18n/硬编码检查。
- V2 vendor 拆分：React、Antd、Query、i18n 独立 chunk；主应用 chunk 约 73KB。

## 本轮 V2 浏览器烟测

- 恢复 V2 Playwright e2e，新增 `e2e/v2-smoke.spec.ts`：
  - Setup → Login → Dashboard → Projects → Config → Playground
- 新增 V2 `playwright.config.ts`：
  - 临时 SQLite
  - 独立 mock provider
  - 可复用现有 Chromium：`PLAYWRIGHT_CHROMIUM_EXECUTABLE`
- 修复 Auth 路由误跳转：
  - `/setup`/`/login` 不再触发 `/me` 401 事件跳回登录页
  - Setup 页面现在可正常打开
- V2 Auth 单测：
  - Login 表单
  - Setup 已完成摘要
- Dashboard 移除过期的 M1 scaffold 文案。
- `npm run test:e2e` 已恢复；Playwright 浏览器由 CI/开发者安装。
