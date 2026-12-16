# 第5篇 · 可解释路由：硬约束、软评分与共享 Planner 的 Simulator

> 核心机制第二篇。「为什么选了它」不是一个日志问题，而是一个架构问题：Simulator 必须与生产决策共享同一实现。

---

## 1. 目标：让路由决策可被追问

网关选了一个 Deployment，运维会问：

- 为什么是它，不是更便宜的那个？
- 哪个候选被排除了，因为什么（Context 不够？ACL 不允许？区域不合规？健康度差？）
- 如果我把权重调一下，结果会怎么变？

LiteAIG 的答案是把路由拆成两段，并保留每个候选的证据：

1. **硬约束（Eligibility）**：不满足就直接排除；
2. **软评分（Scoring）**：在合格候选中按 Cost / Latency / Load / Quality / Cache Affinity 打分排序。

## 2. 数据模型：决策是一份可检查的证据包

`internal/routing/model/planner.go` 定义了核心类型：

```text
Input                  路由输入（请求、快照、指标、健康视图…）
DeploymentMetrics      滚动窗口的延迟/成本/负载/成功率
Exclusion { Code }     排除原因码
CandidateEvidence      每个候选的淘汰/入选证据
RoutePlan              决策结果：Selected + Fallback[] + Evidence[]
```

`RoutePlan` 暴露 `Selected()`、`Fallback()`、`Evidence()`，以及 `TenantSnapshotVersion()`、`PolicyVersion()`、`LogicalModel()`、`RoutePolicyID()`。这意味着一条决策自带「基于哪一版快照与策略」的溯源信息。

## 3. Planner：两段式决策

`Planner.Plan(input) (*RoutePlan, error)` 的流程：

1. **硬约束过滤**（`hasCapabilities`、`allowedModel`、ACL、Region、Residency、Health、Circuit）：不满足的候选进入 `Exclusion`，附原因码；
2. **软评分**（`softScores`、`weightedScore`、`defaultScoreWeights`）：对合格候选计算各维度分数与加权总分，保留 breakdown；
3. **偏好调整**：
   - `preferDeployment`：Cache 亲和，优先命中同源部署，降低语义缓存穿透；
   - `deprioritizeUnavailable`：把处于不可用冷却期的部署降权（`UnavailableCache` 的 Mark/Reason/Clear）;
4. **策略排序**：priority / weighted / round-robin（`roundRobin` 用 `sync.Map` + 原子计数，保证并发可复现）;
5. **产出**：Selected + Fallback 顺序 + 每个候选的 evidence。

软评分对 P99 尾延迟敏感（`TestSoftScorePenalizesP99TailLatency`），并在未配置权重时保持 priority 语义（`TestSoftDefaultsPreservePriorityWhenUnweighted`）。

## 4. Simulator：复用生产 Planner，而非另写一套

`internal/routing/model/simulator.go`：

```text
type Simulator struct { planner *Planner }
func NewSimulator(planner *Planner) *Simulator
func (s *Simulator) Replay(input Input) (*RoutePlan, error)
func (s *Simulator) Plan() *Planner
```

关键在 `NewSimulator(planner)` —— Simulator 持有的是**同一个 Planner 实例**，`Replay` 直接调用它。因此 Console 里的 Routing Simulator / Decision Timeline 显示的结果，就是生产会做出的决策，不会「预演与实际不一致」。

`TestSimulatorMatchesProductionDecision` 专门锁死这条性质。

## 5. 健康与不可用：运行时感知

- `CircuitView.Open(deploymentID, credentialID)` 把熔断状态接入硬约束；
- `internal/app/pipeline_routing.go` 的 `routeHealth` / `warmHealth` 维护健康视图；
- `unavailableKey` / `recordUnavailable` 在失败后标记部署不可用并冷却；
- `conversationAffinityKey` 为会话级亲和生成 key。

这些让路由成为**运行时感知**，而不仅是静态权重配置。

## 6. 数据面的挂接

`internal/app/pipeline_routing.go` 的 `planRoute(ctx, req)` 在生产管线 Resolution 阶段调用 Planner，并通过 `recordRoutingMetrics` 记录路由指标。硬约束的 required capabilities 由 `requiredCapabilities(request)` 从请求推导。

## 7. 为什么这条设计重要

1. **可解释性不是事后补日志**：evidence 是决策的一等产物。
2. **Simulator 与生产同构**：避免「模拟器说好、线上不一样」的经典陷阱。
3. **硬约束优先于软评分**：合规、ACL、健康是不可被权重「买通」的。
4. **亲和是优化项**：Cache 亲和只在同一层内调整偏好，不越过硬约束。

---

**下一篇**：第6篇《FinOps：以 Usage Ledger 为唯一事实源的 durable 记账》。
