# 第0篇 · LiteAIG 是什么：问题、定位、竞品、架构与核心能力全景

> 系列开篇总纲。本文负责把「为什么会有这个项目」讲清楚，并用一张映射表把读者导引到第 1~10 篇的深度文章。
> 所有描述以仓库 V8.5 实施基线与当前代码实际状态为准，数据来自 `README.zh-CN.md` 与 `docs/WHITEPAPER.md`。

---

## 一、它解决什么问题

企业把大模型接入业务时，很快会遇到一类「不属于任何单一应用」的问题：

- **协议与供应商碎片化**：OpenAI / Anthropic / Azure / Bedrock / Vertex / Gemini 各有协议、鉴权、区域与计费口径；长尾模型还要靠 OpenAI-Compatible 兼容层接入。这些差异散落在每个业务代码里，改一个 Provider 就要动一处调用。
- **治理语义不一致**：同一条调用链上，谁能调用、能花多少钱、数据能否出境、命中了什么安全规则、失败后怎么重试——这些判断如果由各应用自己做，就会出现「A 应用拦住了、B 应用没拦住」的治理漏洞。
- **成本不可归因**：Token 花了多少、归到哪个租户/项目/Agent/Key、缓存省了多少、重试与回退额外烧了多少——没有统一事实源，FinOps 只能靠估算。
- **Agent / MCP / A2A 调用失控**：当调用方从「人写的程序」变成「Agent 自主发起的工具调用与 A2A 协作」，传统的 Key + 限流已经不够：需要委托权限交集、任务预算、循环检测、人工审批交接与联邦信任。

LiteAIG 的答案是：**做一个 AI 治理控制平面**，把模型、工具、Agent 与人工审批四类交互统一收敛到一条固定治理管线，让身份、授权、成本、数据边界、可靠性与审计对所有流量一致生效。

### 明确的边界：它不做什么

定位的一半由「不做」决定。LiteAIG **不建设**：

- Agent Runtime、Planner、Workflow、Memory、Team Runtime；
- RAG Pipeline、Vector Database、Prompt IDE；
- 模型训练、微调或评测平台；
- 通用 Ingress / Service Mesh / WAF / L7 网关；
- 任意 Wasm/JS 插件运行时，以及 100+ Provider 原生适配器竞赛。

MCP 与 A2A 只作为**协议适配器与治理对象**接入，不是第二套 Agent 平台。一句话概括职责：LiteAIG 治理「谁可以在什么预算、边界与审计上下文下调用什么」，而不负责 Agent 如何规划任务。

> 因此 LiteAIG 通常**部署在 Kong / Higress / Envoy / Nginx 之后**，由这些组件负责 TLS/WAF/Ingress，LiteAIG 专注 AI 治理层。

---

## 二、竞品分析与总体差异化

> 下表用于定位参考，不是性能基准。各项目迭代很快，请以官方文档为准（来源：`README.zh-CN.md`）。

| 维度 | **LiteAIG** | LiteLLM | Higress | Kong AI Gateway |
|---|---|---|---|---|
| 核心定位 | AI 治理与 Agentic Traffic Control Plane | LLM Proxy/SDK + MCP/Agent Gateway | 云原生 API Gateway + AI/MCP/Agent 插件 | 企业级 AI Gateway + AI 实体与策略 |
| 运行时 | Go，单静态二进制 | Python 服务/SDK | Envoy/Istio，K8s 原生或独立 Docker | Nginx/OpenResty，Kong CP/DP |
| 配置模型 | 编译期校验快照 + 签名 Bundle | YAML + Python callback/hook | K8s CRD/Gateway API + Wasm | Kong Entity + AI Policy/Plugin |
| 扩展机制 | 固定管线 + 受控检查点 | Python 生态与 callback | Wasm 插件生态、CRD | 大型插件生态；Lua/Go/Python/JS |
| Provider 覆盖 | OpenAI、Anthropic、Azure、Bedrock、Vertex、Gemini + Compatible | 非常广泛 | 通过 AI 插件支持广泛 Provider | 通过 AI 插件支持广泛 Provider |
| 治理模型 | 固定七阶段、预算、TPM/RPM、RLS、审计、证据 | Virtual Key、预算、限流、路由、缓存、护栏 | L7/WAF、AI Token 限制、缓存、内容安全、配额 | AI 限流、Prompt/Semantic Guard、PII、Semantic Cache、成本管理 |
| Agentic / MCP | A2A 1.0/0.3 + MCP 2026-07-28，同一治理路径，审批与联邦信任 | MCP Gateway + Agent Gateway | MCP Server + AI Agent；插件中心 | AI MCP Server + A2A 流量 + AI Policy |
| 部署 | Binary、Docker、Helm；SQLite 或 PostgreSQL + Redis | Python 服务 + DB/Redis | K8s 或 Docker | Konnect 或自托管 CP/DP |

### 差异化的四根支柱

1. **固定治理管线，而非插件堆叠**：所有交互必须经过同一条七阶段管线，新能力只能挂到检查点，不能重排或绕过——由架构 CI 强制（见第 1、10 篇）。这使「治理语义对所有流量一致」成为结构性质，而不是约定。
2. **可解释路由 + 共享 Planner**：先硬约束过滤、再软评分，Route Explain Trace 与 Routing Simulator 复用生产 Planner 的同一实现（见第 5 篇）。
3. **Agentic 与 Model 同路径治理**：A2A/MCP 不是旁路，而是和模型调用共享身份、预算、护栏与审计（见第 7 篇的联邦信任与审批）。
4. **单二进制 + 轻量运维**：Lite 档位只需一个进程 + SQLite，Standard 才引入 PostgreSQL/Redis；治理与成本归因优先于「最大 Provider 目录」。

### 诚实的取舍

- LiteAIG 的 Provider 目录与插件生态小于成熟网关，且不是通用 L7/WAF 网关；
- 当治理语义、成本归因、审计与轻量运维优先于生态广度时，它最合适；
- 它也可以通过 LiteLLM 的 OpenAI-Compatible 端点接入长尾 Provider，但**始终是最终治理与计量入口**。

---

## 三、技术架构速览

### 模块化单体、单二进制

`cmd/liteaig` 一个进程同时提供 Admin API、数据面网关、就绪服务与内嵌 Console；`mode=all|gateway|control` 只改变运行角色。模块是所有权边界，不是微服务。

### 七条架构不变量

| 不变量 | 实现 |
|---|---|
| Modular Monolith | 一个二进制；模块是所有权边界 |
| 固定管线 | 所有 Interaction 走同一七阶段，新能力只能挂接检查点 |
| Kernel 业务中立 | `internal/kernel` 不 import Provider/Policy/Storage/Control Plane/Wire Protocol，CI 强制 |
| WebKit 微内核 | HTTP 层用 Go `net/http.ServeMux` + 中间件 + `APIError`，不引入第三方 Web 框架 |
| 控制面三层 | `adminapi → controlplane/backend → platform/storage`，依赖自上而下 |
| Compile once, sign, activate | 配置编译为不可变租户快照，签名为 RuntimeBundle，Prepare/ACK 后原子激活，无效 Bundle 保留 LKG |
| 控制面故障 ≠ 数据面故障 | 控制面/元数据库不可用时，已加载数据面继续用 LKG 服务 |

### 固定七阶段

```text
1 Admission          认证 / 租户快照解析 / Body Limit / RPM·TPM / 并发与配额
2 Input Guardrail    快速规则 / Size·Secret·PII·Prompt Injection / Context Guard
3 Cache              Exact + Semantic；命中短路执行，但仍执行输出护栏与记账
4 Resolution         Model/Tool/Agent 解析 / 硬约束 / 数据地域 / 预算预留 / ACL
5 Execution          Provider 调用 / 流式 / Retry / Fallback / Circuit / Credential Pool
6 Output Guardrail   输出检查 / Inline·Buffered·Shadow 流式护栏 / Judge
7 Accounting           Token/Cost / 归因 / 审计 / 指标 / Trace / Durable Spool + Outbox
```

### 部署档位

| 档位 | 存储 / 协调 | HA 基线 | 用途 |
|---|---|---|---|
| Lite | SQLite + 内存缓存 | 单进程、本地 LKG、优雅关闭 | 开发、小团队、边缘（≤200 RPS） |
| Standard | PostgreSQL HA + Valkey/Redis HA | Gateway≥3、Control≥2、多 AZ、LKG、Spool | 主流生产（≤5000 RPS/副本集） |
| Enterprise | PostgreSQL Multi-AZ + Redis Cluster | Active-Active、≥3 AZ、Region DR | 大规模多租户；50k+ RPS 目标 |

三档共享**同一二进制与同一套代码路径**，差异只在存储与协调的装配上。容量数字来自架构目标，不是 SLA 承诺，必须用 benchmark / DR Drill 验证。

---

## 四、核心功能地图（六项领先能力）

1. **AI Access**：OpenAI/Anthropic 兼容接入 + 主流 Provider 原生适配；Logical Model 与 Deployment 解耦；Virtual Key、Model ACL、Setup Wizard（5 分钟接入）。
2. **Explainable Smart Routing**：硬约束 + 软评分；Route Explain Trace；Simulator 复用生产 Planner；Cache 亲和。
3. **Enterprise AI FinOps**：Usage Ledger 唯一事实源；Tenant/Project/Application/Agent/Key 多维归因；Budget/Quota/Rate Limit；Cache Savings、Retry/Fallback Cost、Chargeback。
4. **Guardrail Lifecycle**：Policy → Test Case → Impact Preview → Validate/Diff → Publish/Security Epoch → Runtime Enforcement → Security Event → Retroactive Analysis。
5. **AI Operations**：内嵌 Console/PWA；Playground、Request Explorer、Live Tail、Decision Timeline、Routing Simulator、Config Diff、告警与审计；Prometheus/OTLP/ClickHouse。
6. **Agentic Governance & Audit**：Agent Registry/Version/Capability、Delegation 交集、Task Budget、Loop Detection、Tool ACL、Approval Handoff、Agent Graph、Federated Trust、外部采购成本。

### 四类 Interaction，一条管线

| Interaction | 示例 | 统一治理 |
|---|---|---|
| Model | Chat / Responses / Embeddings / Rerank / Audio / Batch / Files | Key、Quota、Budget、Guardrail、Routing、Accounting、Audit |
| Tool | MCP `tools/call`、`tasks/*` | Tool ACL、Schema/DLP、Approval、Tool Call Ledger |
| Agent | A2A 1.0 与 0.3 兼容流量 | Agent Identity、Delegation、Task/Hop Limit、Trust Boundary、Federation |
| Human Approval | 高风险 Tool/Agent 动作 | 短期 Grant、职责分离、Approval Audit |

四类都先归一化为 `InteractionContext` / `UnifiedRequest` 再进入 Kernel，协议适配器不做策略决策。

---

## 五、系列文章导航

| 能力域 | 系列文章 |
|---|---|
| 架构基石 | 第1篇 模块化单体与固定七阶段管线 · 第2篇 三层控制面与窄能力接口 · 第3篇 WebKit 微内核 |
| 配置与路由 | 第4篇 配置发布链 · 第5篇 可解释路由 |
| 成本与安全 | 第6篇 Durable FinOps · 第7篇 流式护栏三层模型 |
| 可靠性与运维 | 第8篇 韧性工具箱 · 第9篇 租户隔离与 Lite→Standard |
| 工程方法 | 第10篇 架构测试与四道门 |

---

## 参考

- `README.zh-CN.md` / `README.md`
- `docs/WHITEPAPER.md`
- `graphify-out/GRAPH_REPORT.md`（知识图谱导航：核心抽象与跨社区桥接节点）
