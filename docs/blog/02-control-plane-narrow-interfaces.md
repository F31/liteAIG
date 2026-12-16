# 第2篇 · 三层控制面与窄能力接口：如何避免 God Interface 回归

> 架构系列第二篇。讨论控制面如何分层，以及一个 41 方法的 God Interface 是怎样被拆成按路由域的窄能力接口的。

---

## 1. 控制面与数据面的分离

LiteAIG 把职责分成两面：

- **数据面**：数据面网关执行固定七阶段管线，追求稳定、低延迟、可降级；
- **控制面**：配置编译、校验、发布、回滚、Console/Admin API，追求可审计与可解释。

二者最重要的契约是：**控制面故障 ≠ 数据面故障**。控制面、元数据库或 PubSub 不可用时，已加载的数据面继续使用 Last Known Good（LKG）服务。这条不变量直接决定了配置交付链的设计（见第 4 篇）。

## 2. 三层服务架构

控制面内部严格三层：

| 层 | 包 | 职责 |
|---|---|---|
| 表示层 | `internal/controlplane/adminapi` | HTTP 路由、会话、CSRF、RBAC 中间件、错误渲染、SSE 帧 |
| 业务编排层 | `internal/controlplane/backend` | ControlBackend、窄能力接口、类型化 View Contract |
| 持久层 | `internal/platform/storage` | `sqlrepo.Store`、SQLite/PostgreSQL 适配器、Spool |
| 组合根 | `internal/app` | 打开存储、迁移、装配 Backend 与 HTTP Server |

依赖只能自上而下，由 `architecture/forbidden-imports.yaml` 与 `cmd/architecture-test` 强制。checker 同时覆盖模块属主、表属主、migration owner、跨模块直接 SQL 与导出 API 兼容性（见第 10 篇）。

这样做的收益：

- **存储适配器对业务层零依赖**：替换 SQLite/PostgreSQL 不影响编排逻辑；
- **表示层纯接线**：HTTP 细节（RBAC、CSRF、SSE）不渗入业务；
- **组合根唯一**：所有装配发生在 `internal/app`，避免隐式全局初始化。

## 3. 问题：Backend 曾经是 41 方法的 God Interface

当所有 Admin 路由都调用同一个 `Backend` 接口时，接口会随功能线性膨胀。后果：

- 任意新增能力都要修改这个大接口，所有实现/测试 stub 都要跟着改；
- 路由层能看到远超出它需要的权限面，违反最小暴露原则；
- 逐个方法写 mock 的成本极高，测试退化成「实现一个大假对象」。

`docs/WHITEPAPER.md` 明确记录了这个重构：`Backend` 的 41 方法 God Interface 已拆为按路由域划分的窄能力接口。

## 4. 解法：按路由域的窄能力接口 + `Set*` 槽位

做法是把大接口拆成按领域命名的窄接口，例如 Setup / Project / Dashboard / Key / Config / Runtime / Playground / Request / Alert / Security / Federation / Identity / Evidence 等。新能力通过 `Set*` 槽位接线，而不是往大接口上再加方法。

以配置服务为例，`internal/controlplane/config/service.go` 展示了这种风格：

```text
type Service struct { ... }

func (s *Service) SetSystemRepository(repo SystemConfigRepository)
func (s *Service) SetEventSink(events contracts.EventSink)
func (s *Service) SetGuardrailLoader(loader GuardrailLoader)
func (s *Service) SetLKGPublisher(publisher LKGPublisher)
func (s *Service) SetBundlePublisher(publisher BundlePublisher)
```

每个 `Set*` 注入一个只描述该依赖所需行为的小接口（`LKGPublisher`、`BundlePublisher`、`GuardrailLoader` 都是单方法接口）。这带来三个好处：

1. **按需依赖**：服务只声明自己真正需要的端口，测试时只需实现那几个小接口；
2. **可插拔**：Lite 用本地快照/LKG，Standard 用签名 Bundle，差异通过注入不同实现完成；
3. **防回归**：新增能力走新的窄接口或槽位，而不是让 God Interface 再次长大。

表示层同样保持「纯接线」：`adminapi` 的路由文件按域拆分（`routes_config.go`、`routes_keys.go`、`routes_security.go`、`routes_resources.go`、`routes_audit.go`、`routes_ops.go`、`routes_system.go` 等），每个路由域只依赖对应的窄能力。

## 5. 类型化 View Contract

层与层之间传递的不是 `map[string]any`，而是类型化 View Contract。好处是：

- 编译期即可发现字段不匹配；
- API 响应结构稳定，便于生成 OpenAPI（`architecture/openapi.json`）与做兼容性检查；
- Console 与 API 之间的契约可版本化。

## 6. 小结

三层架构 + 窄接口 + 类型化契约，本质是在保护一条边界：**控制面的复杂度不应该泄漏到数据面，也不应该让表示层膨胀成业务逻辑层**。这条边界一旦失守，最典型的表现就是 God Interface 回归与跨模块直接 SQL——而这正是架构测试要阻止的（第 10 篇）。

---

**下一篇**：第3篇《WebKit 微内核：不用第三方 Web 框架构建双监听 HTTP 服务》。
