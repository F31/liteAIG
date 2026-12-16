# 第1篇 · 为什么是「模块化单体 + 固定七阶段管线」

> 架构系列第一篇。核心问题：当治理能力不断增加时，怎样保证新能力不会绕过治理、也不会把核心拖垮？

---

## 1. 两个看似矛盾的诉求

AI 网关的产品面很宽：协议适配、路由、缓存、护栏、预算、记账、Agent 联邦……如果每加一个能力就加一层中间件或一条独立路径，很快会变成：

- 同一个请求在不同路径上被不同规则处理，治理语义不一致；
- 新功能直接 import 存储/供应商 SDK，核心被外部依赖污染，无法独立测试；
- 流量路径无法枚举，出问题难以审计。

LiteAIG 的答案是同时坚持两条：**模块化单体**（所有权边界清晰）与**固定七阶段管线**（执行路径唯一）。

## 2. 模块化单体：模块是所有权边界，不是微服务

`cmd/liteaig` 一个进程提供 Admin API、数据面网关、就绪服务与内嵌 Console。`mode=all|gateway|control` 只改变运行角色，不改变代码结构。

分层的依赖方向是单向的：

```text
internal/kernel           稳定核心：contracts / pipeline / runtime snapshot / lifecycle
internal/access           协议适配：OpenAI / Anthropic / MCP / A2A → 归一化 Interaction
internal/connectors       Model / MCP Tool / A2A Agent 连接器
internal/{governance}     routing / guardrail / finops / policy / agentic / federation …
internal/platform         存储 / 安全 / 协调 / 邮件等平台能力
web/console               内嵌 Console（构建产物嵌入二进制）
```

关键点在 `internal/kernel`：它只拥有契约、管线、运行时快照与生命周期，**不 import Provider、Policy、Storage、Control Plane 或 Wire Protocol**。这不是口头约定，而是由 `cmd/architecture-test` 读取 `architecture/forbidden-imports.yaml` 在 CI 中强制。

微内核的好处是：业务中立的 Kernel 可以被独立推理与测试，治理组件通过受控端口接入，而不是硬编码进核心。

> Lite 与 Standard 是**部署形态，不是两套架构**：Lite 为单进程 + SQLite，Standard 拆副本 + PostgreSQL/Redis，但跑的是同一套代码路径。

## 3. 固定七阶段：所有流量走同一条路

```text
Admission → Input Guardrail → Cache → Resolution → Execution → Output Guardrail → Accounting
```

| # | 阶段 | 职责 |
|---|---|---|
| 1 | Admission | Virtual Key 认证、租户快照解析、Body Limit、RPM/TPM、并发与配额 |
| 2 | Input Guardrail | 本地快速规则、Size/Secret/PII/Prompt Injection、Context Guard、可选外部安全带 |
| 3 | Cache | Exact/Semantic；命中短路执行，但仍执行输出护栏与记账 |
| 4 | Resolution | Model/Tool/Agent 解析、硬约束、数据地域、预算预留、Capability/ACL |
| 5 | Execution | Provider/Tool/Agent 调用、流式、Retry、Fallback、Circuit、Credential Pool |
| 6 | Output Guardrail | 输出检查、Inline/Buffered/Shadow 流式护栏、Judge/Groundedness |
| 7 | Accounting | Token/Cost 计量、归因、审计、指标、Trace、Durable Spool/Outbox |

**关键规则：新能力只能以「检查点」挂接到既有阶段，不能重排或绕过。** 这使得「治理对所有流量一致」成为结构性保证：

- 模型调用、MCP 工具调用、A2A Agent 调用、人工审批交接都先归一化为 `InteractionContext` / `UnifiedRequest`；
- 协议适配器（access 层）只做协议转换与归一化，**不做策略决策**;
- 因此一条安全规则或预算规则一旦生效，对所有四类交互都生效。

## 4. 代码里长什么样

管线的编排集中在 `internal/app` 这一组合根：

- `internal/app/pipeline_builder.go` 负责把各阶段 handler 装配成一条实例；
- `internal/app/pipeline_run.go` 定义 `pipelineRun`，其 `handlers()` 返回 `pipeline.Handlers`，`execute(ctx)` 串起整条链；
- `internal/app/pipeline_routing.go` 实现 `planRoute`，把路由决策挂到 Resolution 阶段；
- `internal/app/pipeline_credentials.go` 实现凭据池与配额观测；
- 各阶段的横切逻辑（预算、记账、治理、工具、token）被拆到 `pipeline_budget.go`、`pipeline_accounting.go`、`pipeline_tool.go` 等文件，避免单文件膨胀。

这种「一个阶段一个文件、装配集中在一处」的组织方式，让管线既固定又可扩展。

## 5. 为什么这个设计值得

1. **可审计**：请求生命周期是有限、已知的状态序列，Decision Timeline 可以直接从阶段事件重建。
2. **可解释**：路由、护栏、预算的决策都发生在明确阶段，能留下结构化证据（见第 5 篇）。
3. **可测试**：Kernel 业务中立，治理组件可独立注入 stub 做单元测试。
4. **可演进**：新增治理能力 = 挂检查点 + 编译期注册，而不是复制一条新路径。

## 6. 代价与边界

- 固定管线意味着**灵活性受限**：你不能为某个特殊场景插入一条完全不同的路径。这是有意的取舍。
- 单二进制意味着模块间通过接口而非网络调用，模块边界靠 CI 守护；一旦检查器被绕过，边界会快速腐化（见第 10 篇）。

---

**下一篇**：第2篇《三层控制面与窄能力接口：如何避免 God Interface 回归》。
