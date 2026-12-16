# 第4篇 · 配置即代码：Draft→Compile→Sign→Prepare→ACK→Activate 的安全发布链

> 核心机制第一篇。配置变更如何在不中断数据面的前提下安全落地，以及为什么 NACK 不会留下半配置。

---

## 1. 问题：配置变更是最危险的操作

改一行路由策略、加一条护栏规则，可能影响全部流量。直接热更新风险极高：

- 新旧配置混杂，同一批请求走不同规则;
- 非法配置让网关起不来;
- 控制面发布失败时，数据面无配置可用。

LiteAIG 的做法是把配置变成**不可变、可校验、可签名、可原子切换**的对象。

## 2. 完整交付链

```text
Control Plane
  Draft → Validate → Diff → Publish
    → Compile Tenant Snapshot
    → Sign RuntimeBundle
    → Distribute
Data Plane
  → Prepare (schema, signature, checksum, references)
  → ACK / NACK
  → Atomic Activate
  → Keep previous + last-known-good on disk
```

### Draft / Validate / Diff / Publish

`internal/controlplane/config/service.go` 提供完整生命周期：

- `CreateDraft` / `UpdateDraft`：编辑草稿，带 `revision` 做乐观并发;
- `Validate` / `Diff`：发布前校验与变更预览;
- `Publish(scope, draftID, expectedRevision, actorID)`：基于期望 revision 发布，避免覆盖并发修改;
- `Rollback` / `Reconcile` / `ReconcileAll`：回滚与对账;
- `Rebase`：把旧草稿重放到新基线;
- `OverlayGuardrail`：安全策略的 Fast Publish，即时生效但不走完整版本发布。

每一步都带 `actorID`，审计事件由 `SetEventSink` 注入的 sink 发出。

### Compile：编译期校验的不可变快照

`internal/controlplane/config/compiler.go` 把 `TenantConfig` 编译成 `runtime.TenantRuntimeSnapshot`：

```text
Compile(document, version, publishedAt) → (*TenantRuntimeSnapshot, error)
CompileWithSystemDefaultsAndAPIKeys(system, document, version, publishedAt, keys, ...) → ...
```

编译期完成：

- 策略继承展开（System → Tenant → Project → Agent，见 `inheritTenantProjectPolicy`、`effectiveAgentRequireApproval`）;
- Key 与 Pepper 索引构建（`CompileRuntimeKeyAndPepperIndexes`）;
- Cache / Spool / Guardrail Judge / Groundedness 策略下沉到快照;
- 不可变索引构建（`TestCompileBuildsImmutableIndexes`）。

**编译期校验的意义**：所有非法组合在发布前就被拒绝，数据面拿到的快照永远是结构合法的。

### Sign + Prepare + ACK

Standard/Enterprise 中，快照被签名成 RuntimeBundle 后分发；Lite 可用本地快照或 checksum。数据面执行 `Prepare`（`internal/platform/bundle/prepare.go`）：

- 校验 schema 版本;
- 校验签名与 checksum;
- 校验引用完整性（引用到的 Provider/Credential/Model 是否存在）。

只有通过 Prepare 才 ACK；失败则 NACK，**不会留下半配置**。

## 3. Atomic Activate 与 LKG

激活是原子的：要么整体切换，要么保持原状。磁盘上保留「上一版本 + Last Known Good」。

这直接支撑最关键的不变量：**控制面故障 ≠ 数据面故障**。

- 控制面、元数据库、PubSub 不可用时，已加载的数据面继续用 LKG 服务；
- 从签名有效的 LKG 启动时，`suspended tenant` 与安全 fail-closed 策略仍然优先——即可用性不能越过安全边界（`internal/app/lkg_boot_e2e_test.go` 覆盖 LKG 启动回退）。

## 4. 测试如何守护这条链

`internal/controlplane/config/compiler_test.go` 逐项验证编译语义：不可变索引、策略继承矩阵、Key/Pepper 索引、Spool/Cache 策略、Judge/Groundedness、Agent 审批默认值、联邦治理关系等。

`internal/app/lkg_boot_e2e_test.go` 验证 LKG 启动回退；`internal/app/lifecycle_test.go` 验证 Drain 时配置/onflight 的处理。

## 5. 设计要点总结

1. **配置是数据，不是代码热补丁**：有版本、有校验、有审计主体。
2. **不可变快照**：数据面只读快照，消除并发读写与半更新。
3. **显式降级**：签名/LKG/checksum 是安全边界，不能为了可用性绕过。
4. **Fast Publish 例外受控**：安全策略可即时覆盖（`OverlayGuardrail`），但仍走窄接口与事件审计。

---

**下一篇**：第5篇《可解释路由：硬约束、软评分与共享 Planner 的 Simulator》。
