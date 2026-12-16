import { Button, Tag, Tabs } from "antd";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";
import { api, type RuntimeResources } from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";
import { ServerDataTable } from "../../components/tables/ServerDataTable";

type Provider = {
  id: string;
  type?: string;
  endpoint?: string;
  status?: string;
  owner_scope?: string;
  ownerScope?: string;
};

type Deployment = {
  id: string;
  providerId?: string;
  provider_id?: string;
  model?: string;
  upstream_model?: string;
  region?: string;
  data_region?: string;
  status: string;
  capabilities?: string[];
  contextWindow?: number;
  context_window?: number;
};

type LogicalModel = {
  id: string;
  alias?: string;
  routePolicyId?: string;
  route_policy_id?: string;
};

type Route = {
  id: string;
  strategy?: string;
  deploymentIds?: string[];
  deployment_ids?: string[];
  projectId?: string;
  project_id?: string;
  version?: number;
};

export function ModelsPage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const navigate = useNavigate();
  const runtime = useQuery({
    queryKey: ["v2", "runtime"],
    queryFn: () => api<RuntimeResources>("/api/admin/runtime"),
  });
  const providers = (runtime.data?.providers ?? []) as Provider[];
  const deployments = (runtime.data?.deployments ?? []) as Deployment[];
  const models = (runtime.data?.logicalModels ?? []) as LogicalModel[];
  const routes = (runtime.data?.routes ?? []) as Route[];
  const statusTag = (value?: string) => (
    <Tag
      color={value === "active" || value === "healthy" ? "green" : "default"}
    >
      {value || "—"}
    </Tag>
  );

  return (
    <section>
      <PageHeader
        title={zh ? "模型与供应商" : "Models & providers"}
        description={
          zh
            ? "查看 Provider、Deployment、逻辑模型与路由；编辑统一通过配置草稿发布。"
            : "Inspect providers, deployments, logical models and routes. Edits use the config draft flow."
        }
        actions={
          <Button onClick={() => navigate("/config")}>
            {zh ? "打开配置变更" : "Open config changes"}
          </Button>
        }
      />
      <Tabs
        items={[
          {
            key: "providers",
            label: `${zh ? "供应商" : "Providers"} (${providers.length})`,
            children: (
              <div className="v2-panel" style={{ padding: 0 }}>
                <ServerDataTable<Provider>
                  rowKey="id"
                  data={providers}
                  loading={runtime.isLoading}
                  error={runtime.isError ? runtime.error : undefined}
                  onRetry={() => void runtime.refetch()}
                  columns={[
                    { title: "ID", dataIndex: "id", key: "id" },
                    {
                      title: zh ? "类型" : "Type",
                      dataIndex: "type",
                      key: "type",
                    },
                    {
                      title: "Endpoint",
                      dataIndex: "endpoint",
                      key: "endpoint",
                      render: (value?: string) => value || "—",
                    },
                    {
                      title: zh ? "状态" : "Status",
                      dataIndex: "status",
                      key: "status",
                      render: statusTag,
                    },
                  ]}
                />
              </div>
            ),
          },
          {
            key: "deployments",
            label: `${zh ? "部署" : "Deployments"} (${deployments.length})`,
            children: (
              <div className="v2-panel" style={{ padding: 0 }}>
                <ServerDataTable<Deployment>
                  rowKey="id"
                  data={deployments}
                  loading={runtime.isLoading}
                  error={runtime.isError ? runtime.error : undefined}
                  onRetry={() => void runtime.refetch()}
                  columns={[
                    { title: "ID", dataIndex: "id", key: "id" },
                    {
                      title: zh ? "供应商" : "Provider",
                      key: "provider",
                      render: (_, row) =>
                        row.providerId ?? row.provider_id ?? "—",
                    },
                    {
                      title: zh ? "上游模型" : "Model",
                      key: "model",
                      render: (_, row) =>
                        row.model ?? row.upstream_model ?? "—",
                    },
                    {
                      title: zh ? "区域" : "Region",
                      key: "region",
                      render: (_, row) => row.region ?? row.data_region ?? "—",
                    },
                    {
                      title: zh ? "上下文" : "Context",
                      key: "context",
                      render: (_, row) =>
                        row.contextWindow ?? row.context_window ?? "—",
                    },
                    {
                      title: zh ? "状态" : "Status",
                      dataIndex: "status",
                      key: "status",
                      render: statusTag,
                    },
                  ]}
                />
              </div>
            ),
          },
          {
            key: "models",
            label: `${zh ? "逻辑模型" : "Logical models"} (${models.length})`,
            children: (
              <div className="v2-panel" style={{ padding: 0 }}>
                <ServerDataTable<LogicalModel>
                  rowKey="id"
                  data={models}
                  loading={runtime.isLoading}
                  error={runtime.isError ? runtime.error : undefined}
                  onRetry={() => void runtime.refetch()}
                  columns={[
                    { title: "ID", dataIndex: "id", key: "id" },
                    {
                      title: zh ? "别名" : "Alias",
                      key: "alias",
                      render: (_, row) => row.alias ?? "—",
                    },
                    {
                      title: zh ? "路由策略" : "Route policy",
                      key: "route",
                      render: (_, row) =>
                        row.routePolicyId ?? row.route_policy_id ?? "—",
                    },
                  ]}
                />
              </div>
            ),
          },
          {
            key: "routes",
            label: `${zh ? "路由" : "Routes"} (${routes.length})`,
            children: (
              <div className="v2-panel" style={{ padding: 0 }}>
                <ServerDataTable<Route>
                  rowKey="id"
                  data={routes}
                  loading={runtime.isLoading}
                  error={runtime.isError ? runtime.error : undefined}
                  onRetry={() => void runtime.refetch()}
                  columns={[
                    { title: "ID", dataIndex: "id", key: "id" },
                    {
                      title: zh ? "策略" : "Strategy",
                      dataIndex: "strategy",
                      key: "strategy",
                      render: (value?: string) => value || "—",
                    },
                    {
                      title: zh ? "候选部署" : "Deployments",
                      key: "deployments",
                      render: (_, row) =>
                        (row.deploymentIds ?? row.deployment_ids ?? []).join(
                          ", ",
                        ) || "—",
                    },
                    {
                      title: zh ? "项目" : "Project",
                      key: "project",
                      render: (_, row) =>
                        row.projectId ?? row.project_id ?? "—",
                    },
                    {
                      title: zh ? "版本" : "Version",
                      dataIndex: "version",
                      key: "version",
                      render: (value?: number) => value ?? "—",
                    },
                  ]}
                />
              </div>
            ),
          },
        ]}
      />
    </section>
  );
}

export default ModelsPage;
