# 第10篇 · 用架构测试守住边界：Golden / Soak / Benchmark / DR Drill 四道门

> 工程方法收官篇。架构不变量如果只写在文档里，就会腐化；LiteAIG 把它们变成 CI 可执行的检查。

---

## 1. 文档不是约束，可执行检查才是

这个系列反复提到若干架构不变量：Kernel 业务中立、控制面单向依赖、模块/表属主、固定管线、禁止跨模块直接 SQL。它们都靠 `cmd/architecture-test` 读取配置在 CI 中强制：

- `architecture/forbidden-imports.yaml`：禁止反向依赖;
- `architecture/modules.yaml`：模块边界;
- `architecture/table-owners.yaml`：表属主;
- migration owner 检查;
- 导出 API 兼容性检查（`architecture/exported.json`）。

这个 checker 同时覆盖表示层、编排层、持久层的依赖方向。一旦有人让 `internal/kernel` import 了 Provider，或让业务层直接写跨模块 SQL，CI 会失败。这是把「架构决策」变成「机器可验证的事实」。

## 2. 四道门

### 门一：Golden 场景回归

`tests/golden/` 下的场景测试（如 `scenario_d_advanced_test.go`、`scenario_d_e_test.go`）锁定端到端行为。Golden 测试回答的是「从用户视角看，系统行为有没有变」。它们覆盖多模型统一出向、高级治理场景等。

### 门二：Soak 长稳

`tests/soak/soak_test.go` 长时间运行，发现只在持续负载下才暴露的问题：连接泄漏、内存增长、游标堆积、游标/锁竞争。短测试发现不了这类缺陷。

### 门三：Benchmark 容量

`docs/GATEWAY_BENCHMARK.md`、`cmd/benchmark`、`cmd/loadbench`、`internal/loadtest/loadtest.go` 构成性能证据。README 明确容量数字是目标而非 SLA，必须用 benchmark 按自己的拓扑与模型组合验证。

### 门四：DR Drill

`cmd/drdrill`、`docs/DR_RUNBOOK.md`、`docs/UPGRADE_DRILL.md` 构成容灾验证。HA 是 Core Correctness，不能靠「部署了多副本」推断——必须实际演练。Enterprise 的完整 HA/DR 证据仍在路线图中，正是诚实地承认「尚未验证就不宣称」。

## 3. 测试金字塔的其他层

- **单元测试**：各治理域都有 `*_test.go`，尤其对失败路径有明确断言（如第 6 篇 Finalizer 的失败释放预留、第 7 篇 Shadow 不撤回、第 5 篇 Simulator 与生产一致）;
- **契约测试**：`internal/tenancy/contracttest/` 验证仓库契约；`MODEL_SDK_CONFORMANCE.md`、`A2A_CONFORMANCE.md`、`SDK_COMPATIBILITY.md` 验证协议兼容;
- **端到端**：`internal/app/*_e2e_test.go`（LKG 启动、联邦 A2A、官方 SDK 互通等）;
- **前端门禁**：Console 用 axe（WCAG 2A/AA）、Lighthouse、Playwright 守护（第 0 篇）。

## 4. 质量门禁如何与开发流程结合

- `Makefile` 集中测试/检查入口;
- `.github/` 工作流在 CI 跑架构检查与测试;
- `openspec/` 记录变更规格;
- 最近提交 `fix(gateway): harden streaming, routing, masking, and resilience` 同时修改大量实现与测试，说明「改动 + 对应测试」是同一变更的一部分。

## 5. 一个方法论总结

1. **不变量要可执行**：写进 yaml + CI，而不是只写进 README。
2. **行为要可回归**：Golden 锁定用户视角。
3. **长时间要可验证**：Soak 发现慢性缺陷。
4. **容量与 HA 要可证伪**：Benchmark 与 DR Drill 让「我们的系统能撑住」成为可检验的命题。
5. **诚实标注未验证项**：Enterprise HA/DR 仍在路线图，就不提前宣称。

这与系列前面各篇一脉相承：可解释路由、durable 记账、流式护栏的诚实边界——本质都是**把关键性质做成可验证的事实，而不是口头承诺**。

---

## 系列结语

第 0~10 篇从「为什么做」走到「怎样保证做对」：

```text
00 总览 → 01 架构 → 02 控制面 → 03 WebKit
→ 04 配置链 → 05 路由 → 06 FinOps → 07 护栏
→ 08 韧性 → 09 隔离 → 10 工程门禁
```

统一的主线是：**用结构性约束保证治理语义对所有流量一致，并把每一条关键性质变成可验证的事实。**

---

## 全系列参考索引

- `README.md` / `README.zh-CN.md`
- `docs/WHITEPAPER.md`
- `architecture/forbidden-imports.yaml`、`modules.yaml`、`table-owners.yaml`、`exported.json`
- `graphify-out/GRAPH_REPORT.md`
