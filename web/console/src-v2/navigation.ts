export type V2NavItem = {
  key: string;
  path: string;
  zh: string;
  en: string;
  enterprise?: boolean;
  systemOnly?: boolean;
};

export type V2NavGroup = {
  zh: string;
  en: string;
  platform?: boolean;
  items: V2NavItem[];
};

export const v2Navigation: V2NavGroup[] = [
  {
    zh: "概览",
    en: "Overview",
    items: [
      { key: "dashboard", path: "/dashboard", zh: "运行概览", en: "Dashboard" },
    ],
  },
  {
    zh: "网关",
    en: "Gateway",
    items: [
      { key: "projects", path: "/projects", zh: "项目中心", en: "Projects" },
      {
        key: "models",
        path: "/models",
        zh: "模型与供应商",
        en: "Models & providers",
      },
      { key: "routing", path: "/routing", zh: "智能路由", en: "Routing" },
      { key: "keys", path: "/keys", zh: "虚拟密钥", en: "API keys" },
      {
        key: "agents",
        path: "/agents",
        zh: "Agent 与工具",
        en: "Agents & tools",
      },
      {
        key: "federation",
        path: "/federation",
        zh: "Agent 联邦",
        en: "Agent federation",
        enterprise: true,
      },
    ],
  },
  {
    zh: "策略",
    en: "Policies",
    items: [
      {
        key: "guardrails",
        path: "/guardrails",
        zh: "安全护栏",
        en: "Guardrails",
      },
      { key: "cache", path: "/cache", zh: "缓存策略", en: "Cache" },
      {
        key: "limits",
        path: "/limits",
        zh: "限流与预算",
        en: "Limits & budgets",
      },
    ],
  },
  {
    zh: "观测",
    en: "Observe",
    items: [
      {
        key: "playground",
        path: "/playground",
        zh: "请求测试",
        en: "Playground",
      },
      { key: "requests", path: "/requests", zh: "请求追踪", en: "Requests" },
      { key: "alerts", path: "/alerts", zh: "告警中心", en: "Alerts" },
      {
        key: "health",
        path: "/health",
        zh: "健康与熔断",
        en: "Health & circuits",
      },
      {
        key: "agent-graph",
        path: "/agent-graph",
        zh: "Agent 调用图",
        en: "Agent graph",
        enterprise: true,
      },
    ],
  },
  {
    zh: "成本与运营",
    en: "FinOps & operations",
    items: [
      { key: "finops", path: "/finops", zh: "用量与成本", en: "Usage & cost" },
      {
        key: "pricing",
        path: "/pricing",
        zh: "价格管理",
        en: "Pricing management",
      },
      {
        key: "profit",
        path: "/profitability",
        zh: "运营分析",
        en: "Profitability",
      },
    ],
  },
  {
    zh: "组织",
    en: "Organization",
    items: [
      {
        key: "users",
        path: "/users",
        zh: "本地用户",
        en: "Local users",
      },
      {
        key: "organization",
        path: "/organization",
        zh: "组织与归属",
        en: "Organization & attribution",
      },
    ],
  },
  {
    zh: "系统",
    en: "System",
    items: [
      {
        key: "integrations",
        path: "/integrations",
        zh: "集成管理",
        en: "Integrations",
      },
      { key: "config", path: "/config", zh: "配置变更", en: "Config changes" },
      { key: "audit", path: "/audit", zh: "审计日志", en: "Audit" },
      {
        key: "retention",
        path: "/audit-retention",
        zh: "审计保留",
        en: "Audit retention",
        enterprise: true,
      },
      { key: "settings", path: "/settings", zh: "系统设置", en: "Settings" },
      {
        key: "compliance",
        path: "/compliance",
        zh: "合规证据",
        en: "Compliance",
        enterprise: true,
      },
    ],
  },
  {
    zh: "平台",
    en: "Platform",
    platform: true,
    items: [
      {
        key: "tenants",
        path: "/tenants",
        zh: "租户管理",
        en: "Tenants",
        systemOnly: true,
      },
      {
        key: "system-config",
        path: "/system-config",
        zh: "系统配置",
        en: "System config",
        systemOnly: true,
      },
    ],
  },
];

export function visibleNavigation(
  profile?: string,
  role?: string,
): V2NavGroup[] {
  const enterprise = profile === "enterprise";
  return v2Navigation
    .filter((group) => !group.platform || profile !== "lite")
    .map((group) => ({
      ...group,
      items: group.items.filter(
        (item) =>
          (!item.enterprise || enterprise) &&
          (!item.systemOnly || role === "system_admin"),
      ),
    }));
}
