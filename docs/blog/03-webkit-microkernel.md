# 第3篇 · WebKit 微内核：不用第三方 Web 框架构建双监听 HTTP 服务

> 架构系列第三篇。为什么一个拥有大量 Admin 路由的项目，坚持只用 Go 标准库 `net/http`。

---

## 1. 一个反直觉的选择

现代 Go 项目默认会选一个 Web 框架：Gin、Echo、chi……LiteAIG 却基于 `internal/platform/webkit` 自建了一个「微内核」：

- 基于 `net/http.ServeMux`;
- 洋葱式中间件;
- 统一 `APIError` 错误渲染;
- 同时服务 Admin 面与 Gateway 面。

`docs/WHITEPAPER.md` 对此的描述很直接：**不引入任何第三方 Web 框架**。

## 2. 为什么不用框架

三层理由：

1. **控制依赖**：Web 框架往往自带路由、绑定、校验、日志、中间件生态，容易把框架概念渗入业务层，破坏第 2 篇讲的单向依赖。标准库 `http.Handler` 是最小的公共契约。
2. **双监听面的差异**：Admin 面需要会话、CSRF、RBAC；Gateway 面需要协议兼容、流式响应、限流。两者共享的其实只有「请求上下文 + 错误渲染 + 中间件链」这一薄层，自建微内核比让框架同时迁就两种场景更干净。
3. **供应链与稳定性**：单静态二进制、非 root distroless 镜像、SBOM 发布——依赖越少，攻击面越小（见第 0 篇供应链边界）。

## 3. 微内核提供什么

### 路由：`http.ServeMux`

Go 1.22+ 的 `ServeMux` 支持方法匹配与路径参数，已足够表达 Admin 的 REST 路由与 Gateway 的 `/v1/*` 端点。路由按域拆分在 `internal/controlplane/adminapi/routes_*.go` 中注册。

### 中间件：洋葱模型

典型中间件链包括：

- 认证（本地 Argon2id 或 OIDC）与会话（`session.go`、`localauth.go`、`oidc_login.go`）;
- RBAC 与 CSRF;
- 请求限流（`adminlimit.go`、`loginlimit.go`、`resetratelimit.go`）;
- 错误恢复与统一 `APIError` 渲染。

中间件的顺序本身就是安全语义：限流要在鉴权前还是后、CSRF 要覆盖哪些路由，都在这条链上显式表达。

### 错误：统一 `APIError`

所有层抛出的错误最终收敛到一种结构化错误类型，由微内核统一渲染成 HTTP 状态码与 JSON。这保证了：

- Admin API 与 Gateway 的错误形状一致;
- 内部细节不泄漏给客户端（例如密钥、堆栈、SQL）。

### 流式：SSE 帧

Console 的 Live Tail / Request Explorer 依赖 SSE。微内核提供统一的 SSE 帧写出能力（`adminapi/stream.go`），并保证**只发请求摘要，绝不流式正文**——这是可观测性与数据边界相交处的一条硬规则（见第 0 篇与第 7 篇的脱敏原则）。

## 4. 与七阶段管线的关系

注意区分两条「管线」：

- **数据面七阶段管线**：模型/Tool/Agent 调用的治理路径;
- **WebKit 中间件链**：HTTP 请求进入 Admin 或 Gateway 之前的接线层。

WebKit 不参与治理决策；它只负责把 HTTP 请求翻译成 Kernel 能消费的形态，并把结果（含流式）写回。协议适配器（`internal/access/protocol`）负责 OpenAI/Anthropic 兼容语义，`internal/connectors/model/*` 负责上游 Provider 调用——三者职责不重叠。

## 5. 取舍

- **代价**：分页、参数绑定、校验、OpenAPI 生成等都要自己写或接小工具；路由能力依赖标准库版本。
- **收益**：依赖面小、行为可预测、边界清晰，适合「治理语义必须可控」的项目定位。

这也是贯穿整个系列的取舍逻辑：**LiteAIG 宁可少一点生态便利，也要把关键语义握在自己手里。**

---

**下一篇**：第4篇《配置即代码：Draft→Compile→Sign→Prepare→ACK→Activate 的安全发布链》。
