# 第11篇 · 请求数据面流水线的安全与性能：一条请求如何被治理

> 本文只讨论 **LiteAIG 请求数据面流水线**：请求从进入网关到返回客户端，依次经过哪些安全阶段、每个阶段的性能成本在哪里、如何让这些成本可控并可以测量。
>
> 对应实现主要位于 `internal/kernel/pipeline/`、`internal/app/pipeline_*.go`、`internal/gateway/`、`internal/finops/accounting/` 与 `internal/observability/`。

---

## 1. 一条请求的完整旅程

LiteAIG 的数据面不是“中间件列表”，而是**编译期固定顺序的七阶段管线**：

```text
Client
  │
  ▼
Admission / 入口边界
  │  Bearer 认证、租户快照、body 上限、准入背压
  ▼
InputGuardrail
  │  输入护栏、脱敏、工具/MCP/Agent 参数检查、shadow/canary
  ▼
PolicyCostPreflight
  │  审批、RPM/TPM、预算预占、缓存查询与短路决策
  ▼
Resolution
  │  RuntimeSnapshot 路由规划、参数兼容、Context Guard、凭证解析
  ▼
ExecutionResilience
  │  Provider/Tool/Agent 调用、超时、重试、回退、流预算、egress 策略
  ▼
OutputStreamGuardrail
  │  输出护栏、脱敏还原、流式护栏、response middleware
  ▼
AccountingAndTelemetry
  │  usage/成本终态、预算对账、TPM 对账、审计、事件、指标、spool
  ▼
Response / Stream
```

固定顺序由 `internal/kernel/pipeline/stage.go` 和 `runner.go` 定义。`NewRunner` 在启动时拒绝缺少任一阶段 handler 的装配；`Run` 使用 `defer` 保证 **AccountingAndTelemetry 无论前面成功或失败都执行一次**。这意味着治理、预算与记账不是“最后想起来再调一下”的可选逻辑，而是请求生命周期的一部分。

缓存不是独立安全阶段：它位于 `PolicyCostPreflight` 中。命中缓存只允许返回 `SkipResolutionExecution` 指令，**不会跳过 OutputStreamGuardrail 和 AccountingAndTelemetry**。这是后续安全语义能成立的关键。

---

## 2. 七个阶段分别在做什么

### 2.1 Admission / 入口边界：先挡住不该进入系统的请求

入口边界负责：

- API Key / 租户 / 项目身份认证与作用域解析；
- 请求 body 上限（默认 1 MiB，通过 `http.MaxBytesReader` 防止无限读取）；
- 全局与租户级并发背压、队列上限、等待超时；
- 在进入昂贵阶段前快速返回明确错误，而不是无限排队。

性能与安全原则：

> **越早失败越便宜。** 未认证、超大 body、过载请求不应该进入护栏、路由和上游调用。

入口层是有界资源的第一道闸门，但 stream memory budget 会一直跟到流真正结束才释放，避免“入口放行、输出阶段无限占内存”。

### 2.2 InputGuardrail：输入检查和脱敏

输入阶段运行请求 middleware 与 guardrail handler，覆盖：

- 输入内容护栏与敏感信息脱敏；
- 工具调用、MCP、Agent 参数的护栏检查；
- 基于 RuntimeSnapshot 的策略执行；
- shadow / canary 观测模式。

这里最重要的性能决策是：**策略不在请求热路径编译**。

`internal/gateway/guardrail/policy.go` 按不可变 RuntimeSnapshot 缓存 `Policy`，规则引擎、mask 正则、judge/groundedness 配置和 streaming guard 配置都在缓存对象中预构建。数据面每请求只读取快照和缓存中的策略对象，而不是反复解析配置、编译正则或重新构造执行器。

同时，脱敏不是日志装饰，而是安全边界：一旦启用可逆脱敏，请求不会复用共享 exact/semantic cache，避免原始值或脱敏映射通过缓存泄漏。

### 2.3 PolicyCostPreflight：预算、缓存与短路决策

这是“安全约束”和“性能短路”交汇的阶段：

- 审批（approval-gated action）在消耗配额前检查；
- RPM/TPM 预占；
- 预算预占（soft/hard budget 语义由配置决定）；
- 缓存查询：exact cache，必要时 semantic cache；
- 通过 `Directive` 决定是否短路 `Resolution + ExecutionResilience`。

缓存命中并不等于“接管整个请求”：

```text
PolicyCostPreflight
  ├─ cache hit  ──► SkipResolutionExecution
  │                    └─► OutputStreamGuardrail ──► AccountingAndTelemetry
  └─ cache miss ──► Resolution ──► ExecutionResilience ──► Output ──► Accounting
```

这个设计保证缓存优化不会绕过输出护栏、最新安全策略和记账。

性能点：

- 预算/配额在调用上游前完成，避免“先调模型再发现超预算”；
- 配额和不可用原因支持批量读取，减少多次 Redis RTT；
- 预算预留与最终对账分离，流式/失败路径也有明确释放逻辑；
- 缓存 key 复用规范化后的请求，减少重复 JSON 序列化。

### 2.4 Resolution：路由、能力约束与 Context Guard

Resolution 阶段：

- 从不可变 RuntimeSnapshot 解析模型、Provider、deployment、工具或 Agent；
- 使用同一套 Planner 做硬约束过滤和软评分；
- 检查参数兼容性；
- 执行 Context Guard，在真正调用上游前拒绝超过模型上下文窗口的请求。

路由决策会综合考虑优先级、能力、健康度、延迟、失败率、成本和会话亲和度，但**不会在请求路径上发网络健康探针**。Provider 健康状态通过后台 probe 刷新，路由只读取本地有界缓存；affinity 也是本地缓存 + 有界后台刷新。

因此 Resolution 阶段的核心成本是内存计算和快照读取，而不是阻塞网络调用。

### 2.5 ExecutionResilience：访问外部 Provider 的韧性边界

执行阶段把请求交给 provider/tool/agent connector，涉及：

- 统一 egress 策略与 SSRF 防护；
- attempt/total/stream idle/first-token 等超时；
- 重试、fallback、凭证池、熔断与不可用冷却；
- 流式响应与 stream collector；
- 单流与全局活跃流内存预算。

流预算是一个典型例子：

```text
单流默认上限：16 MiB
全局活跃流上限：256 MiB
超限：终止流并返回 STREAM_TOO_LARGE（HTTP 413 语义）
```

它防止“一个慢客户端或超大响应拖垮整个进程”，而不是只依赖上游 provider 的良心。

执行阶段不会因为重试而吞掉安全语义：失败的 attempt 会留下 routing/unavailable/credential 观测，预算和 token 的最终对账在 Accounting 阶段统一完成。

### 2.6 OutputStreamGuardrail：输出、还原与流式边界

输出阶段运行：

- 输出护栏与 response middleware；
- 可逆脱敏的还原；
- 流式护栏的 inline/buffered/shadow 行为；
- tool-call 参数与最终响应的安全检查。

这里有两个重要边界：

1. **流式响应不能无限缓冲。** 流式检测采用增量/窗口方式；需要更强上下文时才使用 buffered 模式，代价是首字节延迟上升。
2. **Shadow 是事后语义。** Shadow 检测只记录/告警，不阻断、不修改、不撤回已发送内容。外部 Layer 3 shadow 也必须受到有界并发、独立超时和队列限制，不能变成隐藏的阻塞路径。

### 2.7 AccountingAndTelemetry：治理的最后闭环

Accounting 不是简单写一条日志，而是完成整个请求的治理闭环：

- usage/cost 终态计算与归因；
- 预算对账（实际 token 与预估差异）；
- TPM 实际值对账；
- 路由成功/失败指标；
- 审计、安全事件、evidence、spool/outbox；
- 失败路径的预算释放与清理。

`Runner.Run` 的 `defer` 保证即使前面阶段返回错误，Accounting 仍会执行。实现上，`internal/finops/accounting/finalizer.go` 把预算结算与 usage 持久化拆开：实际 token 仍需对账，持久化失败不会让预算预留悬挂，但错误也不会被静默吞掉；spool 压力会通过事件与指标暴露。

---

## 3. 安全为什么不能被绕过

### 3.1 七阶段固定顺序

新增治理能力只能挂到既有阶段，不能重排或绕过阶段。`pipeline.NewRunner` 在启动时校验七阶段完整性；不存在“某个特殊入口绕过护栏/预算/记账”的合法路径。

### 3.2 控制面编译，数据面只读快照

Guardrail Policy、租户配置、路由配置来自不可变 RuntimeSnapshot。请求路径不读取可变控制面对象，也不在请求中修改策略。

这带来两个结果：

- 安全策略与路由行为在同一快照内一致；
- 控制面更新不会在请求中途改变同一请求的治理语义。

### 3.3 缓存命中仍执行输出护栏与记账

缓存只短路 Resolution/Execution，不短路 OutputStreamGuardrail 和 AccountingAndTelemetry。否则缓存会成为绕过新安全策略或账本的后门。

### 3.4 失败语义显式，而不是“静默 fail-open”

每个阶段都必须定义：

- 失败时拒绝、降级、shadow 记录，还是返回明确错误？
- 是否释放预算/TPM/流内存？
- 是否写审计、安全事件和指标？
- 错误码是否可被客户端/运维理解？

例如：

- 过载/限流：`429` / `503`，有界队列，不无限阻塞；
- 流超限：`STREAM_TOO_LARGE`（`413` 语义）；
- 上下文超限：`CONTEXT_EXCEEDED`，在调用上游前拒绝；
- 护栏命中：按策略动作阻断或记录；
- Shadow：只观测，不伪装成阻断能力。

### 3.5 所有旁路有界

- 外部 shadow guard 有并发和超时上限；
- route health probe 后台刷新且有并发边界；
- audit/telemetry/spool 异步且有队列/压力指标；
- 流式检测和流式响应有字节预算；
- 任何异步组件都不能无限积压 goroutine、内存或请求。

---

## 4. 性能从哪里来

### 4.1 把昂贵工作移出热路径

| 工作 | 放在哪里 | 数据面每请求做什么 |
|---|---|---|
| Guardrail 规则编译 | 控制面 / Policy 缓存构建 | 读取缓存对象 |
| Mask 正则编译 | Policy 构建 | 复用已编译 masker |
| 路由健康探测 | 后台 probe | 读取本地缓存/指标快照 |
| 配额/不可用原因查询 | 批量查询/缓存 | 一次批量读写或本地读取 |
| Telemetry/审计持久化 | 异步 spool/outbox | 投递或记录，不阻塞主响应 |
| 预算终态对账 | Accounting 阶段 | 统一 reconcile/release |

### 4.2 减少无意义分配和复制

- ReadOnly middleware Hook 不深拷贝请求；
- 语义缓存复用规范化 key；
- 每请求使用独立 `pipelineRun` 状态，避免全局锁和共享可变状态；
- 路由指标与请求状态隔离，导出 `/metrics` 不污染请求执行；
- 流式路径按块处理并配合预算，不保存无限历史。

### 4.3 用批量、异步和有界并发减少抖动

- route health 后台刷新，请求路径不等待网络探测；
- affinity 本地缓存 + 有界后台刷新；
- 配额和不可用状态批量读取，减少 Redis RTT；
- 自适应路由使用 EWMA/P99 和连续成功恢复，避免一次抖动导致永久拉黑；
- 外部 shadow/审计旁路有界，不让最慢的下游决定主请求 p99。

### 4.4 本项目的测量结果

以下是仓库内可重复的本地基线，**不是生产容量承诺**；它们用于发现回归和解释热路径成本。

| 测量项 | 结果 |
|---|---|
| Core pipeline P99（20,000 samples） | 约 `95ns`，测试门槛 `6ms` |
| `BenchmarkCorePipeline` | `17.61 ns/op`，`0 allocs/op` |
| cached `CompilePolicy` | `17.80 ns/op`，`0 allocs/op` |
| `Policy.NewMasker` | `8.86 ns/op`，`0 allocs/op` |
| SQLite Lite + mock provider chat | 约 `1,398 RPS`，P99 `7.97ms` |
| SQLite Lite + mock provider stream | 约 `1,390 RPS`，P99 `13.03ms`，TTFT P99 `12.82ms` |
| Standard 单实例 Postgres+Redis chat | 约 `270 RPS`，P99 `55.34ms` |
| Standard 单实例 Postgres+Redis stream | 约 `274 RPS`，P99 `110.86ms`，TTFT P99 `110.77ms` |

测试条件是本机、固定 mock provider、固定并发/时长/参数；Standard 基线是单实例 PostgreSQL + Redis，不是多副本拆分拓扑。跨机器或跨拓扑直接比较绝对 RPS 没有意义。

从这些数字可以得到的**合理结论**：

- 治理编排本身约百纳秒级，不是传统意义上的网络/模型延迟；
- 端到端 mock chat 的约 8ms P99 里，HTTP、存储和 mock provider 是主要成本；
- 真实大模型请求的延迟通常由模型 TTFT/生成时间主导，网关治理编排在总延迟中的占比通常很小；
- 但开护栏、开审计、开 spool 会增加内存、CPU 和存储开销，必须用同一拓扑做前后对比，而不是只看核心 benchmark。

---

## 5. 如何给读者一个性能体感，以及如何看同业对比

### 5.1 用“每百万请求”和“相对模型延迟”建立直觉

- Core pipeline 约 `95ns/请求`，理论上 100 万次编排约 `0.095s`；
- 真实 LLM 首 token 往往是数百毫秒到数秒，治理编排属于远小于毫秒级的固定成本；
- 端到端成本主要来自：网络、Postgres/Redis、SQLite I/O、上游模型调用、流式传输；
- 安全性真正可能变重的地方是：外部 judge/guardrail 调用、审计持久化、流缓冲和影子旁路——这些必须异步/有界或显式承担延迟。

### 5.2 同业产品怎么比，才不误导

当前仓库没有可直接对外引用的“同一 harness、同一机器、同一拓扑”的同业横向实测。业界公开材料中常见的是厂商自报口径：

- **Bifrost**（Go 单二进制）：官方宣称约 `11µs` 额外开销、5k RPS 量级；
- **Portkey Gateway**（Node/TS、Cloudflare Workers 等形态）：官方宣称小于 `1ms` 网关开销；
- **LiteLLM**（Python SDK/Proxy，新版引入 Rust core）：provider 覆盖广，代理开销取决于部署与功能开关；
- **Agent Router / Envoy AI Gateway、Higress、Kong**：依赖 Envoy/Nginx/K8s/插件拓扑，不适合与单进程 SQLite Lite 直接比 RPS；
- **Cloudflare AI Gateway / OpenRouter**：SaaS，不能自托管复现相同数据面。

这些数字只能作为“公开宣称”背景，不能写成 LiteAIG 的性能胜负表。要发布真实横向对比，至少需要：

1. 同一台机器/同一容器资源限制；
2. 同一 mock provider；
3. 同一请求体、并发、持续时长和冷启动处理；
4. 同一功能档位（无护栏、基础护栏、全量护栏/审计/预算）；
5. 同时报告 RPS、P50/P95/P99/P999、TTFT、错误率、RSS 和镜像/二进制体积；
6. 明确区分“代理自身开销”和“模型调用延迟”。

### 5.3 最有价值的对比不是“谁 RPS 高”，而是“安全成本是多少”

建议在文章中优先呈现：

- 直连 mock provider vs 经过 LiteAIG；
- 不开启扩展护栏 vs 开启 Input/Output guardrail；
- 不开启缓存 vs 开启 exact/semantic cache；
- 同步 telemetry vs 异步 spool/outbox；
- 相同安全档位下不同产品/拓扑的 P99 与 RSS。

这样即使模型 provider 变化，读者仍能理解网关流水线的真实成本。

---

## 6. 取舍与反模式

1. **不做 stage 并行化**
   七阶段有依赖顺序：认证/准入 → 输入护栏 → 预算/缓存 → 路由 → 执行 → 输出 → 记账。串行固定路径更容易推理、审计和测量；性能靠预编译、异步旁路和有界资源，而不是把安全阶段并行化。

2. **Shadow 优先，但要诚实**
   新策略先 shadow/canary 观测命中率与误报，再升级 enforce；shadow 不能撤回已发送内容，也不能无限占用资源。

3. **异步不等于无限制**
   审计、telemetry、spool、health probe 必须队列有界、并发有界、超时可取消，并暴露压力指标。

4. **缓存不能绕过安全**
   缓存命中仍执行输出护栏和记账；可逆脱敏启用时绕过共享缓存。

5. **不要把企业功能默认塞进 Lite**
   Profile 是产品分发边界，不是安全边界；身份、策略、预算、审计、租户隔离在任何 profile 下都应在请求流水线中执行。

6. **不要让基准变成营销**
   没有同 harness 的同业对比，就不要写“性能领先”；本地基线只证明回归趋势和热路径成本。

---

## 7. 小结：一条请求的治理 Checklist

- 入口是否在昂贵阶段前完成认证、body/资源上限和背压？
- Guardrail/routing 策略是否基于不可变快照预构建，避免请求热路径编译？
- 预算/配额是否在调用上游前预占，并在成功/失败/流式路径正确对账释放？
- 缓存短路是否仍执行输出护栏与记账？
- 路由健康探测、affinity、telemetry 是否异步且有界，不把慢下游传导到请求 p99？
- 流式路径是否有增量处理、内存硬上限、shadow 有界和明确切断语义？
- 失败时错误码、审计、事件、指标和资源释放是否全部明确？
- 性能数字是否标注了拓扑、mock provider、并发和拓扑差异？

> **LiteAIG 数据面流水线的目标不是把更多检查堆到请求上，而是让每个请求在固定阶段、可预测的成本和显式失败语义下，被安全地治理。**
