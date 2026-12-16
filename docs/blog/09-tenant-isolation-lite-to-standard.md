# 第9篇 · 从 Lite 到 Standard：租户隔离、RLS 与跨副本协调

> 可靠性系列第二篇。同一套代码如何支撑从单进程到多副本的演进，以及为什么 Tenant 是隔离边界。

---

## 1. 部署档位不是两套架构

LiteAIG 的 Lite / Standard / Enterprise 共享同一个二进制与同一套代码路径，差异只在**存储与协调的装配**：

| 维度 | Lite | Standard | Enterprise |
|---|---|---|---|
| 进程拓扑 | 单个 `mode=all` | `gateway` / `control` 分离副本 | Active-Active |
| 存储 | SQLite + Master Key Sidecar | PostgreSQL + 签名 RuntimeBundle | PostgreSQL Multi-AZ |
| 协调 | 进程内 | PostgreSQL 租约 + Redis 账本/租约 | Redis Cluster |
| 缓存 | 进程内 Exact + 有界 Semantic | Redis Exact + 进程内 Semantic | 同左 + 扩展 |
| 故障行为 | 重启并从本地状态恢复 | 控制面故障保留 LKG；副本故障由 HPA/PDB 处理 | Region DR |

容量数字来自架构目标（Lite ≤200 RPS，Standard ≤5000 RPS/副本集，Enterprise 50k+ RPS），不是 SLA 承诺，必须用 benchmark/DR Drill 验证（第 10 篇）。

## 2. Tenant 是隔离边界

架构不变量明确：**Tenant 是隔离边界**。具体实现：

- 不可变 `TenantRuntimeSnapshot`（第 4 篇）;
- `TenantScope` 贯穿仓库调用;
- PostgreSQL RLS（行级安全）;
- Redis namespace 隔离;
- Cache namespace 隔离;
- 租户连接池。

`internal/tenancy/` 提供 `context.go`、`model.go`、`repository.go`，并有 `contracttest/` 做仓库契约测试。提交历史中出现 `enforce Postgres RLS and close AI governance gaps`，说明 RLS 是显式强化的治理边界，不是数据库默认行为。

**为什么 RLS 重要**：多租户共享一张表时，应用层忘记带 tenant filter 就会串数据；RLS 在数据库层兜底，即使应用有 bug 也不会跨租户泄露。

## 3. 跨副本协调：租约与账本

Standard 档位下，多网关副本需要协调：

- `internal/platform/coordination/redisleases.go`：Redis 租约，避免重复处理;
- Redis 账本（ledger）：跨副本的状态记录;
- `internal/platform/storage/redis/routingstate.go`：路由状态存储;
- `internal/policy/rate/redis.go`：跨副本共享的限流计数。

A2A Push Worker 的多进程场景就是典型例子：`a2a_standard_process_smoke_test.go` 验证「两个 gateway 进程 + Postgres/Redis 下 exactly-once 投递」——通过租约与 outbox 保证任务不被重复消费。

## 4. LKG 与启动时降级

单副本 Lite 从本地状态恢复；Standard 下控制面故障时从签名有效的 LKG 启动。但降级有边界：

- suspended tenant 仍然拒绝服务;
- 安全 fail-closed 策略仍然优先;
- 可用不能越过安全（第 4、7 篇）。

## 5. 隔离与性能的平衡

- Redis Exact Cache 跨副本共享，提升命中率；Semantic Cache 保留进程内以控制成本;
- 租户连接池避免单租户耗尽连接;
- 缓存/Rate Limit/Budget/Secret/DB/PubSub 各自定义 fail-open/closed 策略（第 8 篇）。

## 6. HA 是 Core Correctness，不是开关

README 强调「高可用属于 Core Correctness，不是单独的功能开关」。这意味着 HA 能力必须体现在代码路径与测试中，而不是部署文档里的一个配置项。Enterprise 的完整 HA/DR 证据仍在路线图，必须通过 Chaos/DR Drill 验证，不能仅凭部署档位推断（第 10 篇）。

## 7. 小结

Lite→Standard 的平滑演进之所以成立，是因为：

1. 架构相同，只有装配不同;
2. 租户边界在数据层（RLS）与状态层（namespace）都加固;
3. 跨副本协调通过租约/账本/outbox 等显式机制完成;
4. 降级路径在代码中有对应测试，不是文档承诺。

---

**下一篇**：第10篇《用架构测试守住边界：Golden / Soak / Benchmark / DR Drill 四道门》。
