# LiteAIG Console V2.0 差异与契约缺口分析（M0 初稿）

> 本文是 M0 的初始盘点，不是最终验收结论。  
> 事实来源：当前仓库代码、已归档 V2 HTML 原型、实施指南。  
> 原型中的价格、账本、请求、成员和价格版本数据均为合成演示数据，不能作为生产数据来源。

## 1. 当前前端与 V2 范围

### 1.1 当前 Console 页面

- Dashboard
- FinOps
- Resources
- Playground
- Requests
- Config
- Health
- Alerts
- Governance
- Users
- Setup / Login

### 1.2 V2.0 目标页面

- Overview：Dashboard
- Gateway：Projects、Models & Providers、Routing、API Keys、Agents & Tools
- Policies：Guardrails、Cache、Limits & Budgets
- Observe：Playground、Requests、Alerts、Health & Circuits、Agent/Task Graph（Enterprise）
- FinOps & Operations：Usage & Cost、Pricing Management、Profitability
- Organization：Departments & Users、Roles & Memberships
- System：Integrations、Config、Audit、Settings、Compliance（Enterprise）
- Platform：Tenants、Shared Providers

### 1.3 页面级差距

| V2 页面 | 当前对应能力 | 差距 |
|---|---|---|
| Dashboard | Dashboard 已有 | 需按 V2 重构布局、Scope、成本/预算卡片 |
| Projects | 当前无独立页面 | 缺少项目中心、成员、模型授权、项目级用量/成本 |
| Models & Providers | Resources / config draft 部分已有 | 需拆分 Provider、Deployment、采购价入口 |
| Routing | Resources / simulator | 需按逻辑模型/策略/预演重组 |
| API Keys | Resources 中 Keys | 需支持项目绑定、有效模型交集、一次性 Secret 展示 |
| Agents & Tools | Governance / MCP / tool-calls 部分已有 | 需整合 Agent、MCP、Delegation、Approval |
| Guardrails | Governance 已有 | 需按 V2 策略生命周期和影响预演重组 |
| Cache | Config 中 cache 资源 | 需独立页面、节省分析和成本口径 |
| Limits & Budgets | Config 中 budgets | 需预算预留/剩余/限额可视化 |
| Requests | Requests 已有 | 需对齐真实 Decision Timeline、计费证据 |
| Alerts | Alerts 已有 | 需规则/通知/范围联动 |
| Health & Circuits | Health 已有 | 需依赖/节点/快照视图 |
| Graph | Agent Graph API 已有 | Enterprise 入口与页面待实现 |
| Usage & Cost | FinOps 已有 | 需按 V2 三套价格体系重组，明确估算/实际 |
| Pricing | **无完整页面/API** | 参考价、采购价、销售价、版本、预演均缺 |
| Profitability | **无页面/API** | 计费额、直接成本、调用毛利、覆盖率缺 |
| Departments & Users | Users 已有 | 缺部门/组织树、项目成员关系 |
| Roles & Memberships | 租户 Roles 已有 | 缺项目角色/成员授权契约 |
| Integrations | **无独立 API/页面** | 需根据真实通知/观测/Secret 能力确定 |
| Config | Config 已有 | 需 DraftBar、语义 Diff、冲突和收敛状态 |
| Audit | Audit API 已有 | 需按 V2 过滤、导出和版本证据 |
| Settings | 仅 profile/system 部分 | 需明确可配置项，不伪造设置 |
| Tenants / Shared Providers | Tenants API 部分已有 | Shared Provider 平台能力未核验 |

## 2. 后端契约核验

### 2.1 已有且可直接复用的接口

依据 `internal/controlplane/adminapi/server.go` 当前路由：

- Setup/Auth：`/api/admin/setup`、`/session`、`/me`、`/password/*`、`/oidc/*`
- Scope：`/tenants`、`/projects`、`/session/tenant`
- Config：`/config/drafts`、`/publish`、`/rollback`、`/versions`、`/rebase`
- Resources：`/runtime`、`/resource-catalog`、`/keys`、`/credentials`、MCP discover
- Ops：`/dashboard`、`/finops`、`/recommendations`、`/requests`、`/usage`、`/health`、`/alerts`、`/live`
- Governance：`/governance`、`/guardrail/publish`、`/security-events`、`/simulator`、`/delegations`、`/approvals`、`/agent-graph`
- Users：`/users` 及角色/状态/密码子路由
- Profile/Capability：`/profile`
- Enterprise gates：`/federation`、`/audit/retention`、`/evidence`

### 2.2 缺失或需要最小补丁的契约

| 需求 | 当前状态 | 影响 | 建议 |
|---|---|---|---|
| Project membership | 无项目成员 Admin API | V2 Projects/Organization 无法真实读写 | 先核验 tenancy 模型，补 Project Member/Role API |
| Project model grant | 无项目-逻辑模型授权 API | V2 项目授权和 Key allowlist 交集无法真实执行 | 补 Project↔LogicalModel 授权及撤权生效机制 |
| Pricing CRUD/version | `internal/finops/pricing` 有参考价计算，无 Admin API/价格表 | Pricing、Profitability 无法真实实现 | 先定价格模型/版本/来源，再补最小 API |
| Procurement price | 无采购价 API | 成本/毛利无法与原型对齐 | 与 Deployment/合同归属建模 |
| Selling price / project override | 无销售价 API | 运营分析无法真实计费 | 与 Logical Model/Project 绑定 |
| Price preview | 无后端预演 API | 前端只能做演示，不能生产 | 由后端返回价格快照/缺价明细 |
| Profitability aggregation | 无运营聚合 API | 毛利率/计费额缺权威数据 | 基于 usage ledger 增加聚合契约 |
| Organization/Department | 未见完整 Admin API | 组织页无法真实实现 | 核验模型后补最小组织接口 |
| Integrations | 通知设置已有，其他集成无统一 API | 集成页无法全量实现 | 按真实 webhook/OTLP/Secret 能力做子集 |
| Settings | 仅 profile/system config | 需区分真实可配置项与只读项 | 不把演示设置当产品能力 |
| Shared Providers | 无完整平台共享资源 API | Platform 页无法真实实现 | 按 profile/role 核验后决定是否延期 |

### 2.3 当前价格/币种事实

- `FinOpsView.Currency` 当前为 `USD`。
- `pricing.LiteReferencePriceVersion` 是 USD 参考价估算，不是供应商实际账单。
- 前端已有展示币种选择（USD/CNY/EUR/JPY/GBP），但**没有 FX 换算**。
- 因此 V2 Pricing/Profitability 不得将 CNY/EUR 等符号用于未换算金额。
- 原型中的 `costBook`、`sellBook`、`override`、`price-demo-v1`、合成 ledger 只能作为交互参考。

## 3. 权限、Profile 和 Scope 差距

| 约束 | 当前代码 | V2 要求 |
|---|---|---|
| 租户隔离 | TenantScope、PostgreSQL RLS、Lite 本地隔离 | 切换 scope 清理旧 Query/SSE，不能闪现旧数据 |
| 项目维度 | 有 Project 资源与 `/projects`，但项目成员/授权不完整 | Project 作为资源治理边界，成员/模型授权可审计 |
| Profile | `--profile` / `/api/admin/profile` / capability gates | 导航/页面按 capability 显示；API 仍拒绝越权 |
| RBAC | 租户角色/权限中间件 | 项目角色不能冒充租户 RBAC，需真实契约 |
| 货币 | USD 参考语义 + 展示格式化 | 不伪造 FX；价格/账本/覆盖范围可解释 |
| 草稿 | config draft/publish/rollback/versions | DraftBar、跨页草稿、语义 Diff、冲突处理 |

## 4. 处理旧前端的结论

- M5 已执行：旧 Console 源码、旧样式和旧 e2e 已删除；`web/console/dist` 现在由 V2 构建。
- M1–M4 在独立 V2 开发分支/独立源码目录推进；旧 Console 只接收安全/严重缺陷修复。
- V2 必须真实对接 API，不以原型 mock 作为生产数据。
- M5 parity 通过后：
  1. 切换 `scripts/build-console.sh` / `web/console/embed.go` 到 V2 构建；
  2. 运行完整 Go embed、Console、E2E、发布 preflight；
  3. 删除旧 `src/pages`、旧组件和旧样式；
  4. 用 tag/commit 保留旧实现供回滚和考古，不维持双前端产品。
- 在后端 Pricing/Profitability/Project membership 契约未确认前，不删除旧实现、不宣称 V2 功能完整。

## 5. M0 后续动作

1. 生成 `UI_V2_IMPLEMENTATION_PLAN.md` 任务表（ID、依赖、验收、证据）。
2. 核验并确认 Project membership/model grant、Pricing/Profitability、Currency 三组后端契约。
3. 建立真实 API 映射测试和页面验收矩阵。
4. 启动 M1 公共基座，不删除旧前端。
