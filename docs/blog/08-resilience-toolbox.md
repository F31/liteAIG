# 第8篇 · 韧性工具箱：Retry / Fallback / Circuit / Credential Pool 的协同

> 可靠性系列第一篇。执行阶段不是简单地「调一下上游」，而是一组有明确失败语义的机制协同工作。

---

## 1. 执行阶段的复杂性

管线第 5 阶段（Execution & Resilience）负责真正的 Provider/Tool/Agent 调用。这里同时存在多个不确定性：

- Provider 限流/超时/返回错误;
- 某个凭据额度耗尽;
- 某个部署持续不健康;
- 流式连接中断。

LiteAIG 把应对手段做成可组合的机制，并让每一种都有明确的触发条件与边界。

## 2. Retry / Fallback / Circuit

| 机制 | 作用 | 关键约束 |
|---|---|---|
| Retry | 同一部署重试 | 不能违反幂等与预算；重试成本单独计量（第 6 篇） |
| Fallback | 切到备选部署/模型 | 不能越过硬约束（ACL/Region/数据地域，第 5 篇） |
| Circuit | 持续失败时打开熔断 | `CircuitView.Open(deploymentID, credentialID)` 接入硬约束过滤 |
| Timeout | 可配置超时 | 防止慢调用耗尽并发额度 |

`internal/routing/model/unavailable.go` 的 `UnavailableCache`（`Mark`/`Reason`/`Clear`，带 TTL）记录部署不可用原因；`deprioritizeUnavailable` 在排序时降权。熔断状态与不可用冷却一起构成运行时感知的路由输入。

`internal/app/pipeline_routing.go` 的 `breakerConfigFromSnapshot` 把快照中的熔断配置转成运行时配置；`recordUnavailable` 在失败后标记。

## 3. Credential Pool：多凭据下的额度与配额

一个 Deployment 可能挂多个凭据（多 API Key / 多账号）。`internal/resilience/credentialpool/quota.go` 管理凭据池的配额语义。

管线侧 `internal/app/pipeline_credentials.go` 把凭据池接入执行阶段：

- `inflightObserver`：观测每个凭据的在飞请求数;
- `credentialState` / `prefetchQuotaBatch`：读取/预取凭据额度状态;
- `credentialPicker`：按状态选择凭据;
- `successfulCredential(attempts)`：从尝试记录中找出成功的凭据;
- `recordCredentialQuota`：记账时回写配额消耗。

这解决的是「单 Key 打满限额导致整体不可用」的问题：凭据池把额度分散到多个凭据，并在失败时切换。

## 4. 连接器的差异收敛

不同 Provider 的鉴权方式差异巨大，连接器层负责收敛：

- `internal/connectors/model/openai/connector.go`
- `anthropic/connector.go`
- `azure/connector.go`
- `bedrock/connector.go`（含 SigV4）
- `vertex/connector.go` + `vertextoken/token.go`（含 OAuth Token）
- `gemini/connector.go`

`internal/access/protocol/anthropic/adapter.go` 与 `openai/compat.go` 负责入站协议兼容。韧性机制位于这些连接器之上，因此不必为每个 Provider 重写重试逻辑。

## 5. 显式降级矩阵

依赖故障时，行为是显式定义的，而不是「看情况」：

| 依赖 | 失败行为 |
|---|---|
| Cache | bypass（穿透到上游） |
| Soft Budget | 可 fail-open 并告警 |
| Hard Budget / 强制安全策略 | fail-closed（拒绝） |
| Provider | Circuit / Fallback |
| Accounting | 幂等重放（第 6 篇） |
| Secret / DB / PubSub | 各自定义 bypass/fallback |
| 控制面 | 保留 LKG（第 4 篇） |

这张矩阵是可靠性的核心资产：它把「出事时系统怎么做」从运行时猜测变成设计期决策。

## 6. 流式硬化

最近一次提交（`fix(gateway): harden streaming, routing, masking, and resilience`）涉及流式硬化：流中断、背压（`internal/gateway/backpressure/keyed.go`、`limiter.go`）、流预算（`internal/app/stream_budget.go`）都在保护执行阶段不被慢客户端或异常流拖垮。

## 7. 小结

韧性不是一个「重试装饰器」，而是路由、凭据、预算、记账共同参与的协同机制。理解这一点，才能理解为什么这些能力必须挂在固定管线的同一阶段，而不是散落在业务代码里。

---

**下一篇**：第9篇《从 Lite 到 Standard：租户隔离、RLS 与跨副本协调》。
