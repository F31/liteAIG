# LiteAIG Console V2.0 前端重构规划

> 状态：历史规划稿。M5 已执行：旧 Console 已删除，生产入口已切换为 V2。  
> 输入已归档到：
> - `docs/ui/LiteAIG_Console_Prototype_V2.html`
> - `docs/ui/LiteAIG_Console_V2.0_前端开发实施指南_OpenCode.md`
>
> HTML 只作为视觉和交互基线，不是生产代码、API 契约或真实价格来源。实际功能以当前后端实现和正式契约为准。

---

## 1. 重构目标

用 V2.0 设计完全替换现有 Console 的视觉、信息架构和页面组织，同时保持现有后端 Admin API、鉴权、Profile/Capability、配置生命周期和 Go embed 分发方式不变。

必须同时服务两类场景：

1. 企业内部 AI 资源治理：模型接入、项目/成员授权、安全策略、预算、归因和内部费用分摊。
2. AI Gateway 对外运营：逻辑模型销售价、项目协议价、计费记录、调用毛利和运营分析。

原则：

- 轻量优先：复用现有 React/Vite/Query/Router、Ant Design、i18next 和 Go embed 构建链。
- 契约优先：先核验真实 API、RBAC、数据模型、价格和账本，再写页面。
- 垂直切片交付：不允许“页面画完、数据全是 mock”就宣称完成。
- 安全边界在后端：前端只做展示/可用性控制，不把隐藏按钮当权限。
- 历史不可回算：价格、账本、审计版本变更不能覆盖历史事实。
- 不确定或未实现的能力明确标出，不使用生产 mock。

### 非目标

- 不改造后端业务语义来迎合原型演示数据。
- 不伪造项目成员、模型授权、价格、账本、汇率或运行结果。
- 不在功能未 parity 前删除旧 Console。
- 不引入第二套 UI 组件库、微前端、SSR 或额外网关。

---

## 2. 技术选型

依据实施指南，并结合当前仓库实际依赖：

| 层 | 决策 |
|---|---|
| 框架 | React 19 + TypeScript + Vite |
| UI | Ant Design 5 / ProComponents + LiteAIG Design Tokens；以现有兼容版本为准 |
| 图表 | ECharts，按页面按需加载 |
| 路由 | React Router |
| 服务端状态 | TanStack Query |
| 跨组件 UI 状态 | Zustand，仅用于主题、语言、折叠、显示密度、当前 UI scope 等 |
| 表单/校验 | React Hook Form + Zod |
| 国际化 | react-i18next，zh-CN / en-US 完整覆盖 |
| 实时通信 | SSE；统一可取消、可重连、可暂停的订阅层 |
| 测试 | Vitest + Testing Library；Playwright + axe |
| 分发 | Vite dist + Go embed.FS，复用 `scripts/build-console.sh` 与单二进制发布链 |

补充决策：

- 不切换到 Tailwind/Radix 作为首发方案；V2.0 指南明确推荐 Ant Design + Design Tokens。若后续确有视觉隔离需求，再以封装层评估。
- 所有第三方组件必须经过 `components/ui` 或业务组件封装；页面不得直接散落 Antd 内部样式和魔法颜色。
- 图表、重型编辑器、DiffViewer 按页面 lazy load。

---

## 3. 目录规划

保留仓库现有 `web/console` 包和 Go embed 路径，重构其 `src`：

```text
web/console/src/
  app/
    App.tsx
    router.tsx
    providers.tsx
    guards.tsx
  layouts/
    AppShell.tsx
    Sidebar.tsx
    Topbar.tsx
    PageHeader.tsx
    DraftBar.tsx
  features/
    dashboard/
    projects/
    providers/
    models/
    routing/
    keys/
    agents/
    guardrails/
    cache/
    budgets/
    playwright/            # 页面名用 playground，避免与测试工具混淆
    requests/
    alerts/
    health/
    graph/                 # Enterprise
    finops/
    pricing/
    profitability/
    organization/
    roles/
    integrations/
    config/
    audit/
    compliance/            # Enterprise
    settings/
    tenants/               # Platform
    shared-providers/      # Platform
  components/
    ui/
    data/
    feedback/
    charts/
  api/
    client.ts
    errors.ts
    types/
  hooks/
  stores/
  permissions/
  locales/
    zh-CN/
    en-US/
  theme/
  utils/
  tests/
```

规则：

- 每个 feature 内按需放 `Page.tsx`、`components/`、`api.ts`、`queries.ts`、`schemas.ts`、`tests/`。
- 服务端状态全部走 TanStack Query；Zustand 不保存资源列表、账本、配置等权威数据。
- API client 只负责 fetch、CSRF、401、错误 envelope、超时和取消；不在组件里直接 fetch。
- 页面不得绕过 feature 的 API 封装。
- 公共组件保持窄职责，禁止构建万能表单/低代码引擎。

---

## 4. V2.0 信息架构

以原型导航为准，保留七组核心导航和平台管理入口：

| 导航组 | 页面 | 核心职责 |
|---|---|---|
| 概览 Overview | 运行概览 Dashboard | 当前范围健康、请求、Token、成本、预算和待处理事项 |
| 网关 Gateway | 项目中心 Projects | 项目 360° 资源、成员、模型授权、预算和项目分析 |
| 网关 Gateway | 模型与供应商 Models & Providers | Provider、Credential、模型目录、Deployment、采购价入口 |
| 网关 Gateway | 智能路由 Routing | 逻辑模型、路由策略、候选部署和可解释预演 |
| 网关 Gateway | 虚拟密钥 API Keys | Principal、Project、模型 allowlist、限额与吊销 |
| 网关 Gateway | Agent 与工具 Agents & Tools | Agent、MCP、Delegation、Tool Call、Approval |
| 策略 Policies | 安全护栏 Guardrails | 输入/输出/流式/Context/Tool 治理 |
| 策略 Policies | 缓存策略 Cache | Exact/Semantic、元数据、节省分析 |
| 策略 Policies | 限流与预算 Limits & Budgets | 预算、预留、剩余、RPM/TPM、并发 |
| 观测 Observe | 请求测试 Playground | 与生产治理链一致的测试入口 |
| 观测 Observe | 请求追踪 Requests | 历史、实时摘要、Decision Timeline、计费证据 |
| 观测 Observe | 告警中心 Alerts | 告警收件箱、规则、通知和定位 |
| 观测 Observe | 健康与熔断 Health & Circuits | 节点、依赖、上游健康、熔断、运行快照 |
| 观测 Observe | Agent / 任务图 Graph | Enterprise；授权后开放 |
| 成本与运营 FinOps & Operations | 用量与成本 Usage & Cost | 统一计量、成本、归因和缓存节省 |
| 成本与运营 FinOps & Operations | 价格管理 Pricing Management | 参考价、采购价、销售价、项目协议价、价格版本 |
| 成本与运营 FinOps & Operations | 运营分析 Profitability | 计费额、直接成本、调用毛利、差额率、缺价覆盖 |
| 组织 Organization | 部门与用户 Departments & Users | 用户、部门、项目成员关系 |
| 组织 Organization | 角色与成员 Roles & Memberships | 租户/项目角色与授权 |
| 系统 System | 集成管理 Integrations | 通知、可观测、护栏、Secret 等受支持集成 |
| 系统 System | 配置变更 Config Changes | Draft / Diff / Validate / Publish / Versions / Rollback |
| 系统 System | 审计日志 Audit | 操作者、动作、资源、结果、版本 |
| 系统 System | 系统设置 Settings | 语言、主题、显示偏好、运行档位、初始化 |
| 系统 System | 合规证据 Compliance | Enterprise |
| 平台 Platform | 租户管理 Tenants | 按平台角色开放 |
| 平台 Platform | 共享供应商 Shared Providers | 按平台角色和 Capability 开放 |

导航必须同时受登录状态、RBAC、Project scope、Profile/Capability 控制。前端隐藏不等于后端授权；API 仍必须拒绝越权。

---

## 5. 全局作用域与授权模型

```text
Tenant
 ├─ Project
 ├─ Organization / Department
 │    └─ User
 ├─ Logical Model
 └─ Shared Provider / Catalog / Deployment
```

- Tenant：最高业务、数据、安全、预算与结算边界。
- Project：资源治理边界，不是部门/用户的下级。
- User 通过 Tenant Membership + Project Membership/Role 加入多个项目。
- Project 与 Logical Model 是多对多授权，不复制 Provider 凭证。
- API Key 的有效模型权限取租户、项目、主体、Key allowlist 的交集。
- OrgUnit/User 是成本归因轴；调岗不重算历史账本。
- 切换租户必须清理旧 SSE、旧 Query 缓存、短生命周期 Secret 和项目上下文；不能短暂闪现旧租户数据。
- 单项目场景可隐藏项目切换器，但 URL/路由上下文仍规范化。

---

## 6. V2.0 核心增量：三套价格体系

这是 V2.0 与当前 Console 最大的功能增量，不能只做前端静态表格。

| 价格类型 | 归属 | 用途 |
|---|---|---|
| Reference Price | Provider/模型/地域/计费层级 | 官方/内置参考价，估算基准 |
| Procurement Price | 实际 Deployment/采购渠道/合同 | 上游采购成本、自建模型估算成本 |
| Selling Price | Logical Model；可有项目协议价 | 对外计费或内部费用分摊 |

必须区分：

- 普通输入、输出、上游 cache read、上游 cache write；
- 网关 Exact Cache 与 Semantic Cache；
- 重试、回退、再生成成本；
- 零价、未定价、不适用；
- 参考价、采购价、销售价、实际账本金额；
- 币种、价格来源、价格版本、生效/失效时间；
- 计费额、直接成本、调用毛利、毛利额/差额率；
- 内部费用分摊 vs 对外计费。

### 6.1 当前后端的已知缺口

当前代码已有 `internal/finops/pricing`、usage ledger 和部分成本语义，但没有完整的 V2 价格管理 Admin API、项目协议价、价格版本 CRUD、定价预演、运营聚合/毛利 API。实施时必须先做 M0 契约核验，再决定最小后端补丁。

原则：

- 前端不硬编码原型中的 `costBook` / `sellBook` / `price-demo-v1`。
- 原型中的合成账本、时间倍率和示例价格不得进入生产逻辑。
- 当前 FinOps 仍以 USD 参考价和展示币种为主；FX 未实现时不能伪造 CNY/ EUR 换算。
- 历史价格版本和已入账金额不可回算；回滚创建新版本，不覆盖历史。

### 6.2 价格相关页面

- 参考价格库：模型/Provider/版本/来源/单位/是否定价。
- 采购成本价：Deployment、输入/输出/cache 读写、来源、生效时间、编辑。
- 运营销售价：Logical Model、项目协议价、计费规则、版本。
- 价格版本：Diff、状态、生效区间、审计。
- 定价预演：项目、模型、候选部署、Token 场景、价格快照、成本/计费/毛利/缺价。
- 运营分析：按项目、模型、部署、用户等授权维度聚合；缺少后端数据时明确“未验证/未实现”。

---

## 7. 页面到后端接口映射

| 页面/模块 | 主要接口/契约 | 当前状态 |
|---|---|---|
| Setup / Login | `/api/admin/setup/status`, `/setup`, `/session`, `/me`, OIDC APIs | 已有；需未初始化自动跳 Setup |
| Dashboard | `/api/admin/dashboard`, `/health`, `/recommendations` | 已有 |
| Projects | `/api/admin/projects` 等 | 项目查询/创建已有；成员/角色/模型授权契约需核验和补齐 |
| Models & Providers | `/api/admin/runtime`, `/resource-catalog`, config drafts | Provider/Deployment 主要通过配置草稿管理；模型测试/发现能力需核验 |
| Routing | `/api/admin/runtime`, config draft, `/simulator` | 已有配置和模拟器；V2 页面需整合 |
| API Keys | `/api/admin/keys`、credential APIs | 已有；多模型 allowlist/Project 绑定需核验 |
| Agents & Tools | `/api/admin/governance`, `/tool-calls`, `/approvals`, `/delegations` | 部分已有；MCP Agent UI 需按能力补齐 |
| Guardrails | `/api/admin/governance`, `/guardrail/publish`, `/security-events`, `/simulator` | 已有 |
| Cache / Budgets | `/api/admin/runtime`, config draft | 已有配置面；预算预留/实际账本视图需核验 |
| Playground | `/api/admin/playground` | 已有 |
| Requests | `/api/admin/requests`, `/requests/{id}`, `/usage/{id}`, `/live` | 已有 |
| Alerts | `/api/admin/alerts`, rules/notifications/circuits | 已有 |
| Health | `/api/admin/health` | 已有 |
| Graph / Compliance | `/agent-graph`, `/evidence`, etc. | Enterprise/capability 门禁 |
| FinOps | `/api/admin/finops`, `/recommendations` | 已有；币种/FX 限制需保留明确说明 |
| Pricing | 当前无完整 Admin API | **需 M0 核验并补最小后端契约** |
| Profitability | 当前无完整 Admin API | **需后端运营聚合契约** |
| Organization / Roles | `/api/admin/users` 部分已有 | 部门/项目成员/RBAC 契约需核验补齐 |
| Integrations | 当前无完整 Admin API | 按实际支持的通知/观测能力决定 UI |
| Config / Audit | config drafts/publish/versions/rollback、`/audit` | 已有 |
| Settings | `/api/admin/profile`, system config | 需明确哪些设置为真实能力 |
| Tenants / Shared Providers | `/api/admin/tenants`, platform APIs | 系统管理员与平台 role 需核验 |

原则：先复用真实端点；缺口先记录在 `UI_V2_GAP_ANALYSIS.md`，经确认后做最小契约补丁，不为每个按钮新建后端服务。

---

## 8. 前端设计系统与交互规范

### 8.1 外壳与容器

- 左侧分组导航，支持折叠和移动端抽屉。
- 顶部：租户、项目、全局搜索、时间范围、语言、主题、用户菜单。
- 页面：面包屑、标题、作用域、主操作、筛选、列表/详情/工作流。
- 复杂编辑使用全页或双栏；简单编辑使用 Drawer/Modal；创建使用 Wizard。
- 配置草稿存在时显示全局 Draft Bar，跨页面看 Diff、校验、发布和冲突。
- 移动端优先 Dashboard、Alerts、Requests、Usage；复杂价格/路由/策略编辑提示桌面端完成。

### 8.2 设计 tokens 与主题

- 品牌蓝、surface、line、text、muted、success/warn/danger、focus。
- 4/8/12/16/24/32 间距、4/8/12 圆角、数字使用 tabular-nums。
- Light / Dark / System；语言 zh-CN / en-US。
- 状态不能仅靠颜色；所有状态有文字/图标。
- 默认舒适密度，可切换紧凑密度。

### 8.3 公共组件

- `TenantProjectScope`、`GlobalTimeRange`
- `AccessBoundary`、`CapabilityGate`
- `ServerDataTable`、`FilterBar`
- `ResourceStatusBadge`、`BudgetMeter`
- `ResourceDrawer`、`ConfirmRisk`、`Wizard`
- `DraftBar`、`SemanticDiffViewer`
- `PolicyInheritanceView`
- `DecisionTimeline`、`RouteExplain`
- `PriceEditor`、`PriceVersionView`、`PricePreview`
- `AttributionBadge`、`MoneyDisplay`
- `SecretOneTimeView`
- `EmptyState`、`ErrorState`、`AsyncJobStatus`
- `AlertRuleBuilder`

`MoneyDisplay` 要求：金额统一 2 位小数、明确币种、估算/实际/未知状态可见；不得用 JS 浮点作为账本事实。

---

## 9. 状态、API 与安全规范

- TanStack Query 管理服务端状态；Zustand 只管理 UI 偏好。
- Tenant/Project/Time/Tab/筛选条件放 URL 或统一路由上下文，便于分享和恢复。
- 统一 API client：fetch、CSRF、Cookie、401、错误码、request_id、409 冲突、取消和超时。
- 非幂等写操作不做盲目自动重试。
- 新类型使用真实契约；未知/可空字段显式处理；禁止 `any` 扩散。
- 所有授权/隔离由后端强制；前端菜单隐藏、URL、disabled 不构成安全边界。
- Secret 只在一次性场景展示，超时遮蔽；不进入 Query Cache/localStorage/日志。
- Live Tail 只推送授权摘要，正文受独立权限控制；SSE 有界、可取消、可暂停采样、可重连。
- 模型输出按纯文本/安全 Markdown 渲染；配置 CSP、XSS/CSRF 防护、CSV 公式注入防护。
- PWA 只缓存静态 shell，不缓存敏感 Admin API、请求正文、账本、安全事件。
- 配置修改遵循 Draft → Diff → Validate → Publish；普通编辑不能直接改生产态。
- 紧急撤权/吊销等即时安全操作按后端正式契约执行，不能等待草稿发布造成越权窗口。

---

## 10. 开发阶段与交付门禁

沿用实施指南的 M0–M5，但结合当前仓库调整：

### M0：现状核验
- 已确认 V2 原型和指南已归档到 `docs/ui/`。
- 核验现有 Admin API、RBAC、租户/项目/价格/账本实现。
- 产出 `docs/ui/UI_V2_GAP_ANALYSIS.md` 和 `docs/ui/UI_V2_IMPLEMENTATION_PLAN.md`。
- 执行现有 `npm run check`、Go 测试作为基线；记录真实结果。
- 不开始删除旧前端。

### M1：公共基座
- AppShell、主题、双语、响应式、Scope 切换、权限展示。
- API Client、Query key 规范、错误/空态/加载态。
- Design Tokens、ServerDataTable、Drawer/Wizard/DraftBar。
- 验收：双主题双语、390px 响应式、Scope 切换清理旧请求/SSE、基础测试通过。

### M2：资源与授权垂直切片
- Provider → Deployment → Logical Model → Project membership/grant → Key → 真实调用 → Request detail。
- 先做真实后端已有能力；缺 Project Membership/Model Grant/多模型 Key 契约时记录并补最小接口。
- 验收：多项目、多用户、撤权、Key 越权拒绝、租户/项目切换。

### M3：计量、价格与运营
- 参考价、采购价、销售价、项目协议价、价格版本、预演、账本、运营分析。
- 这是 V2 最大新增，必须先完成后端契约和账本语义核验。
- 验收：零价 vs 未知、缓存桶、重试/回退、历史不回算、缺价覆盖、币种不伪造、内部/对外不混算。

### M4：治理与运维
- Routing、Guardrails、Cache、Budgets、Playground、Requests、Alerts、Health、Config、Audit、Organization。
- 保持旧 Console 已实现能力不倒退；Enterprise 能力按 Profile 展示。

### M5：全量验收与切换
- 逐页对照原型和真实 API。
- E2E、axe、Lighthouse、Go embed 构建、容器/Release preflight。
- 通过后切换构建并删除旧 `src/pages`、旧组件和旧样式。
- 更新 README、部署文档、实施报告。

---

## 11. 验收矩阵（摘要）

| ID | 场景 | 验收 |
|---|---|---|
| T-SCOPE-01 | 指定项目切换 | Dashboard/模型/Key/Requests/FinOps 按真实 scope 联动 |
| T-SCOPE-02 | 公共资源 | 项目切换不隐藏租户级 Provider/Catalog/Users/Pricing |
| T-SCOPE-03 | 租户切换 | 取消旧请求、清理 SSE/Query 缓存，不闪现旧数据 |
| T-PROJ-01 | 用户加入两个项目 | 独立角色、独立有效权限，不强绑部门 |
| T-PROJ-02 | 授予/撤销模型 | 后端生效，受影响 Key 有效权限正确收窄 |
| T-KEY-01 | 多模型 Key | UI/API 均限制在项目授权交集 |
| T-PRICE-01 | 编辑采购价 | Draft 不改变生效价，发布后新版本生效 |
| T-PRICE-02 | 项目协议价 | 项目覆盖优先级正确 |
| T-PRICE-03 | 历史价格 | 新价不影响历史账本 |
| T-PRICE-04 | 未定价/零价 | 未知不为零；零价需要明确配置 |
| T-PRICE-05 | 上游缓存 | 输入/缓存桶归一化，不重复计费 |
| T-PRICE-06 | 网关缓存 | Exact 不虚增上游成本，Semantic 附加成本独立 |
| T-PRICE-07 | 重试/回退 | 实际尝试入成本，不重复向客户收费 |
| T-FIN-01 | 聚合一致 | 明细/聚合同范围、时间、币种、版本 |
| T-FIN-02 | 亏损/零收入 | 不产生虚假成功/Infinity |
| T-CFG-01 | Draft/发布/回滚 | UI 与 API 同门禁，历史只读 |
| T-OBS-01 | Decision Timeline | 真实阶段、跳过/失败/运行版本一致 |
| T-OBS-02 | Live Tail | 无正文/敏感数据；断线重连和权限正确 |
| T-I18N/THEME/A11Y | 双语文/三主题/无障碍 | 全流程通过 |
| T-BUILD-01 | 构建嵌入 | dist 嵌入、真实启动、无生产 mock |

性能目标：Dashboard LCP ≤2.5s；缓存路由切换 ≤300ms；筛选反馈 ≤500ms；Live P95 ≤100ms；搜索打开 ≤100ms；WCAG AA 目标。均为设计目标，需记录真实测试条件。

---

## 12. 主要风险与待确认

1. **Pricing/Profitability 后端契约缺口**：当前代码没有完整价格管理、项目协议价、价格版本、预演和毛利 API。M3 前必须核验并补最小契约，否则不能做真实页面。
2. **Project membership / model grant / role API 缺口**：原型中的项目成员和模型授权必须先确认现有 RBAC 与项目模型，不能直接照搬 demo 角色。
3. **Currency/FX**：当前账本为 USD 参考语义；V2 不得用其他币种符号伪装已换算金额。FX 应独立规划。
4. **Mock 进入生产**：原型含合成价格、合成账本、固定成功结果和时间倍率，必须全部替换为真实 API/账本。
5. **旧前端删除时机**：必须等 M5 parity 和安全验收通过；建议分支/标签保留旧实现，最终只保留 V2。
6. **原型截图缺失**：实施指南引用的 `LiteAIG_V2_*.png` 未提供；需要补充或允许从 HTML 还原视觉。
7. **UI 组件库冲突**：按指南保留 Ant Design 5/ProComponents；不再引入第二套 UI 库。

---

## 13. M0 产出

- `docs/ui/UI_V2_GAP_ANALYSIS.md`：当前页面/API/契约缺口和旧前端处理结论。
- `docs/ui/UI_V2_IMPLEMENTATION_PLAN.md`：M0–M5 任务、依赖、阻塞和验收清单。

## 14. 推荐下一步

1. 审核并补齐 M0 契约缺口：Project Membership/Model Grant、Pricing/Profitability、Currency/FX。
2. 优先确认 Pricing/Profitability、Project Membership/Model Grant、Currency 三组后端契约。
3. 开始 M1 公共基座，不删除旧前端；每条垂直切片通过真实 API、E2E 和验收后再进入下一阶段。
4. 最终 M5 切换 `web/console` 构建、删除旧 `src/pages` 和旧样式，并更新发布文档。

## 15. M0 后端契约提案

已新增：`docs/ui/UI_V2_BACKEND_CONTRACT.md`

覆盖：
- Project Membership 身份源、表结构、RLS、API、权限和不变量；
- Project→Logical Model Grant 与 API Key allowlist 交集；
- Reference / Procurement / Selling Price 三套价格；
- Pricing Preview / Profitability 聚合契约；
- 价格版本、币种、缓存桶、重试/回退、历史不回算约束；
- 当前可继续开发的只读页面与必须等待契约的写页面。
