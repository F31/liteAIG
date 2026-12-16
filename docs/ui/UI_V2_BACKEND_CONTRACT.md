# LiteAIG Console V2.0 后端契约提案（M0）

> 目的：在实现 Projects / Organization / Pricing / Profitability 之前，先固定最小后端契约，避免前端用 Mock 假实现。
> 状态：提案，需后端/产品/财务语义评审后再落库和写 API。

## 1. 共同约束

- Tenant 是业务、数据、预算和结算边界。
- Project 是资源治理边界；Project 不是 OrgUnit/User 的下级。
- 历史账本、价格版本、审计事实不可回算；价格变更创建新版本。
- 未定价不能等同于零价；缺少价格必须显示 `unpriced/unknown`。
- 所有金额同时携带 `currency`、`priceVersion`、`source`。
- 前端不得伪造会员、模型授权、价格、毛利或 FX。
- 所有写操作必须受 RBAC 和 Profile/Capability 约束。
- 不引入第二套身份体系；Project Membership 的 principal 类型必须先明确。

## 2. Project Membership

### 2.1 身份来源决策

当前仓库存在两类身份：

- `local_admins`：Console 本地登录主体。
- organization `users` / `tenant_memberships`：组织成员与成本归因主体。

建议：

- **Console 权限成员**（Project member role）使用 `local_admins.id` 作为 principal。
- **成本归因成员**继续使用 organization user。
- 若要求项目成员与组织成员一一绑定，需要先新增 identity link，不在本阶段隐式合并。

### 2.2 最小表结构

```sql
CREATE TABLE project_memberships (
  tenant_id uuid NOT NULL,
  project_id uuid NOT NULL,
  principal_id uuid NOT NULL, -- local_admins.id
  role text NOT NULL CHECK (role IN ('project_admin', 'project_operator', 'project_viewer')),
  status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
  created_at timestamptz NOT NULL,
  updated_at timestamptz NOT NULL,
  PRIMARY KEY (tenant_id, project_id, principal_id)
);
```

RLS：

```sql
tenant_id = current_setting('app.tenant_id', true)::uuid
```

### 2.3 API

| Method | Path | 说明 |
|---|---|---|
| GET | `/api/admin/projects/{id}/members` | 项目成员列表 |
| POST | `/api/admin/projects/{id}/members` | 添加/更新成员角色 |
| PATCH | `/api/admin/projects/{id}/members/{principalId}` | 修改角色 |
| DELETE | `/api/admin/projects/{id}/members/{principalId}` | 移除成员 |

权限：

- 读取：项目或租户管理员。
- 写入：项目管理员或租户管理员。
- 禁止删除最后一个 `project_admin`。
- 禁止跨租户 principal。

## 3. Project → Logical Model Grant

### 3.1 契约

Logical Model 来自 RuntimeSnapshot，不是独立数据库表。Project grant 使用稳定的 logical model ID/alias，发布配置时需要验证引用。

建议表：

```sql
CREATE TABLE project_model_grants (
  tenant_id uuid NOT NULL,
  project_id uuid NOT NULL,
  logical_model text NOT NULL,
  created_at timestamptz NOT NULL,
  PRIMARY KEY (tenant_id, project_id, logical_model)
);
```

### 3.2 有效权限

```text
effective_key_models =
  tenant_model_policy
  ∩ project_model_grants
  ∩ key.model_allowlist
```

规则：

- 空 allowlist 语义必须是“无限制”还是“无模型”需要产品确认；建议显式区分 `absent` 与 `[]`。
- 撤销 Project Grant 后，现有 Key 下次鉴权立即收窄。
- Model 删除/重命名时，配置校验必须阻止悬空 grant。
- 前端 API Key 创建只展示项目已授权模型。

### 3.3 API

| Method | Path | 说明 |
|---|---|---|
| GET | `/api/admin/projects/{id}/models` | 项目模型授权 |
| PUT | `/api/admin/projects/{id}/models/{model}` | 添加授权 |
| DELETE | `/api/admin/projects/{id}/models/{model}` | 撤销授权 |

## 4. Pricing / Profitability

### 4.1 三套价格

| 类型 | 归属 | 必需字段 |
|---|---|---|
| Reference Price | provider/model/region/tier | currency, input, output, cacheRead, cacheWrite, sourceVersion |
| Procurement Price | deployment/contract | currency, input, output, cacheRead, cacheWrite, effectiveFrom/To |
| Selling Price | logical model，可带 project override | currency, rules, version, effectiveFrom/To |

### 4.2 价格不变量

- 每个价格版本不可变；修改 = 新版本。
- `effective_at` 由版本区间决定，不允许前端直接覆盖历史账本。
- 0 价是明确配置；缺失价格是 unknown/unpriced。
- cache read/write 必须独立于 input/output。
- retry/fallback 成本按实际 attempts 聚合，不能重复向客户收费。
- 任何换算必须使用带版本/来源的 FX；当前无 FX，禁止伪造 CNY/EUR 金额。

### 4.3 最小 API

| Method | Path | 说明 |
|---|---|---|
| GET/POST | `/api/admin/pricing/reference` | 参考价版本 |
| GET/POST | `/api/admin/pricing/procurement` | 采购价版本 |
| GET/POST | `/api/admin/pricing/selling` | 销售价版本 |
| GET/PUT | `/api/admin/projects/{id}/price-override` | 项目协议价 |
| POST | `/api/admin/pricing/preview` | 输入 token/缓存/重试场景返回成本、计费、毛利 |
| GET | `/api/admin/profitability` | 按项目/模型/时间聚合计费额、直接成本、毛利、缺价覆盖 |

建议统一价格记录：

```json
{
  "id": "price_...",
  "type": "reference|procurement|selling",
  "currency": "USD",
  "scope": {"provider":"openai","model":"gpt","deploymentId":"...","logicalModel":"..."},
  "rates": {"inputPerMillion":0,"outputPerMillion":0,"cacheReadPerMillion":0,"cacheWritePerMillion":0},
  "version": 3,
  "effectiveFrom": "2026-12-01T00:00:00Z",
  "effectiveTo": null,
  "source": "manual|contract|builtin",
  "createdBy": "admin"
}
```

### 4.4 Profitability 聚合

至少返回：

- billed amount
- direct provider cost
- gross margin / margin rate
- cache savings
- priced coverage / unpriced coverage
- currency and priceVersion
- by project / model / deployment / time bucket

聚合必须和 usage ledger 使用同一 scope/time/currency/version 过滤。

## 5. 验收与实现顺序

1. 审核身份来源：Project Member 用 local_admin 还是 organization user。
2. 审核 “空 allowlist” 语义和 Project Grant 与 Key allowlist 的交集规则。
3. 先实现 Project Membership 表/API/RLS/审计/测试。
4. 再实现 Project Model Grant，并接入 API Key 有效权限。
5. 最后实现 Pricing 版本/API/预演，再实现 Profitability。
6. 每个阶段先补后端契约测试，再开发 V2 页面；不允许前端先用 Mock 代替。

## 6. 当前结论

- 可以立即继续开发但不触碰假数据的页面：只读 Inventory、Requests、Alerts、Health、Audit、Config、FinOps 只读。
- 必须等待契约确认的页面：Projects 成员/模型授权、Pricing、Profitability、Roles/Departments、Shared Providers。
- 在契约未确认前，V2 不应展示“保存成功”的伪操作。
