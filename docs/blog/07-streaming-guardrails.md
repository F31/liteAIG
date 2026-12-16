# 第7篇 · 流式护栏三层模型：Inline / Buffered / Shadow 的真相与边界

> 核心机制第四篇。流式输出下，护栏能做什么、不能做什么——尤其是 Shadow 模式「绝不撤回已发送内容」这条诚实边界。

---

## 1. 问题：流式输出让护栏变难

非流式响应可以「检查完再返回」。一旦开始流式输出，内容一段段发给客户端，传统护栏失效：

- 风险词可能跨 chunk 出现;
- 发现违规时，前面的内容已经到达客户端，无法撤回;
- 又不能为了检查而把整个响应缓冲住，牺牲首字节延迟。

LiteAIG 给出三种可组合的策略：**Inline / Buffered / Shadow**，并把各自的边界写在文档与实现里。

## 2. 三层模型

| 模式 | 行为 | 代价 | 适用 |
|---|---|---|---|
| **Inline** | 在滚动窗口内检查，命中即切断流 | 轻微延迟；只覆盖窗口内 | 低延迟场景，需要阻断 |
| **Buffered** | 在边界缓冲一段后再检查并放行 | 首字节延迟更高 | 需要更完整上下文的检查 |
| **Shadow** | 异步并行检查，仅记录/告警 | 零额外延迟 | 事后发现、策略调优 |

### 关键诚实边界

> Shadow 发现是**事后语义**，绝不宣称能撤回已发送内容。

这句话是设计的核心。Shadow 适合发现新型风险、生成 Security Event、驱动 Retroactive Analysis，但它不能当作阻断手段。把 Shadow 当成「事后也能拦住」会酿成安全事故，所以文档与实现都明确这点。

### 命中即切断与留痕

Inline/Buffered 一旦命中，立即停止流输出并留下 Security Event。`internal/gateway/guardrail/` 下的 `streamwire.go`、`handler.go`、`mask.go` 与 `internal/guardrail/stream.go`、`http.go` 共同实现流式检查与脱敏。

## 3. 脱敏不是日志美化，是安全边界

`mask.go` / `mask_test.go` 负责敏感信息脱敏。原则贯穿全项目：

- Webhook 只发元数据白名单（事件 kind、rule_id、severity），**绝不携带 Prompt/响应/证据/密钥**;
- Evidence Export 按构造排除 Prompt/响应与密钥;
- Live Tail 只发请求摘要，不发正文;
- Audit 事件脱敏后落库。

护栏命中本身会产生包含敏感片段的事件，因此脱敏必须在事件离开数据面之前完成。

## 4. Guardrail 不是单点规则，而是生命周期

第 0 篇提到的完整闭环在这里落地：

```text
Policy → Test Case → Impact Preview → Validate/Diff → Publish/Security Epoch
      → Runtime Enforcement → Security Event → Retroactive Analysis → Optimization
```

- `advanced_test.go`、`tools_test.go`、`shadow_test.go`、`snapshot_test.go` 覆盖复杂策略、工具/MCP 护栏、Shadow 与快照行为;
- `policy.go` 管理策略语义;
- `fast publish` 通过 `Service.OverlayGuardrail`（第 4 篇）即时覆盖安全策略，不走完整版本链；
- `Security Epoch` 把安全策略变更与其他配置变更区分开，便于审计。

## 5. 两个容易踩的坑

1. **缓存命中也要跑输出护栏**：Exact/Semantic Cache 命中短路了执行阶段，但输出护栏与记账仍必须执行（`README` 明确「Cache 命中仍执行当前 Output Guardrail」）。否则缓存会绕过最新的安全策略。
2. **外部护栏的失败语义要显式**：可选外部安全服务支持 `fail_open`、`fail_closed`、`bypass` 三档；强制安全策略必须 fail-closed，不能因为外部服务抖动而放行。

## 6. 测试如何守护语义

- `streamwire_test.go`：流式帧与切断行为;
- `mask_test.go`：脱敏正确性;
- `handler_test.go`：护栏 handler 行为;
- `shadow_test.go`：Shadow 只观测不撤回;
- `advanced_test.go` / `tools_test.go`：复杂规则与工具调用护栏。

## 7. 小结

流式护栏的设计价值不在于「更聪明地检测」，而在于**诚实地区分能阻断与只能观测的两类能力**，并为每一类提供正确的基础设施（切断流 vs 生成事件）。

---

**下一篇**：第8篇《韧性工具箱：Retry / Fallback / Circuit / Credential Pool 的协同》。
