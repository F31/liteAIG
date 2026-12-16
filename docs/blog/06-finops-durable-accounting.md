# 第6篇 · FinOps：以 Usage Ledger 为唯一事实源的 durable 记账

> 核心机制第三篇。为什么记账不宣称 Exactly Once，以及 reserve / settle / release 语义如何在故障下保护预算准确性。

---

## 1. 问题：计费不能靠「大概」

AI 网关的账单来自多个不确定源：Provider 返回的 usage、重试与回退产生的额外调用、缓存命中、语义缓存的 embedding/Judge 辅助调用。如果每个请求直接写一条「花了多少钱」，会遇到：

- 数据库抖动时丢账;
- 重复投递导致重复计费;
- 预算预留与实际用量不一致;
- 辅助调用（Judge/embedding）没归到父请求，成本黑洞。

LiteAIG 的原则：**Usage Ledger 是唯一计量事实源**，其他视图都是它的投影。

## 2. 事实源与记账路径

```text
请求(管线第7阶段)
  → Facts（token/cost/归因/attempt/route evidence）
  → SpoolRepository.Finalize  → 本地 Accounting Spool
  → Flusher.RunOnce/Run       → 批量 ingest 到 Repository（At-least-once + event_id 幂等）
  → 预算 reserve/settle/release
  → SpoolPressureReporter（背压/告警）
```

为什么先写本地 Spool？因为**数据库故障不能丢账**。Spool 是本地持久队列，失败可重放；摄取侧用 `event_id` 幂等，所以重放不会重复计费。

`internal/finops/accounting/durable.go` 的关键类型：

- `SpoolRepository.Finalize(ctx, facts) (bool, error)`：把事实写入 Spool;
- `FlusherConfig` / `Flusher.RunOnce(ctx) (int, error)` / `Flusher.Run(ctx)`：批量冲刷;
- `SpoolMetrics.RecordSpoolUsage(events, bytes, oldest)` / `RecordSpoolIngested(count)`：可观测。

`durable_test.go` 的 `TestFlusherReplaysIdempotentlyNoDuplicates` 直接验证「重放幂等无重复」这条核心性质。

## 3. At-least-once，而非虚假的 Exactly Once

架构不变量写得非常明确：

> Provider usage 先写本地 Accounting Spool；摄取采用 At-least-once + event_id 幂等，**不宣称虚假的 Exactly Once**。

这是诚实的分布式设计：网络与数据库故障下，你只能保证「至少送一次 + 幂等消费」，不能保证「恰好一次」。承认这一点反而让系统可推理：

- 重放安全：同一 `event_id` 重复到达会被去重;
- 故障语义明确：可恢复，不会静默丢账。

## 4. Finalizer：reserve / settle / release

预算预留发生在 Resolution 阶段（第 4 阶段），最终结算发生在 Accounting 阶段。`internal/finops/accounting/finalizer.go` 的 `Finalizer.Finalize(ctx) (Result, error)` 串起：

- 持久化 usage;
- `Budget.Reconcile(scope, key, actual)`：把预留对账为实际用量;
- `Budget.Release(scope, key)`：失败时释放预留。

测试锁定了几个关键行为（见 `finalizer_test.go`）：

- `TestFinalizerExactlyOnceAndIgnoresTelemetryFailure`：Finalize 幂等，且遥测失败不影响记账;
- `TestFinalizerReleasesReservationWhenPersistenceFails`：持久化失败 → 释放预留;
- `TestFinalizerReconcilesActualUsageWhenPersistenceFails`：按实际用量对账。

这组语义防止两种常见事故：预留泄漏（占着额度不释放）与少计/多计。

## 5. 多维归因与信任等级

Usage Ledger 支持 Tenant / Project / Application / Agent / Key / Org / User / Model / Provider 多维归因。特别地：

- **Attribution Trust** 区分 verified、key-bound 与 untrusted 身份：不是所有声称的身份都可信，成本归因要标注可信度;
- **语义缓存 embedding 与 Judge 辅助调用也进入预算**，并带 `parent_request_id`，避免辅助调用成为成本黑洞;
- Retry/Fallback Cost 单独统计，Cache Savings 显式计入。

## 6. 背压：Spool 压力可观测

`internal/finops/accounting/spool_pressure.go` 的 `SpoolPressureReporter` 在每次记账时记录 Spool 用量（events/bytes），失败时 `Failure(...)` 发事件。`ClassifySpoolPressure(ratio, policy)` 按阈值判定压力等级，驱动告警与降级决策。

这意味着「账本快满了」不是一个隐藏故障，而是一个可观测、可告警的状态。

## 7. 总结

1. **单一事实源**：Usage Ledger，其他都是投影。
2. **本地优先**：先落 Spool，再批量冲刷，DB 故障不丢账。
3. **诚实的一致性**：At-least-once + 幂等，不假装 Exactly Once。
4. **预算闭环**：reserve → settle/release，失败路径也有明确语义。
5. **全量归因**：辅助调用、重试、缓存都计入，且标注信任等级。

---

**下一篇**：第7篇《流式护栏三层模型：Inline / Buffered / Shadow 的真相与边界》。
