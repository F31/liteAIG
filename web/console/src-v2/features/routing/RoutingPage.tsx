import { useState } from "react";
import {
  Button,
  Form,
  Select,
  Space,
  Switch,
  Table,
  Tag,
  Typography,
} from "antd";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  api,
  type RuntimeResources,
  type SimulateResult,
} from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";
import { ServerDataTable } from "../../components/tables/ServerDataTable";

type LogicalModel = { id: string; alias?: string };
type Route = {
  id: string;
  strategy?: string;
  deploymentIds?: string[];
  deployment_ids?: string[];
  projectId?: string;
  project_id?: string;
  version?: number;
};
type Project = { id: string; name: string };
type SimulateInput = {
  model: string;
  projectId: string;
  requiredCapabilities?: string[];
  requiresTools?: boolean;
};

export function RoutingPage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const [form] = Form.useForm<SimulateInput>();
  const [requireTools, setRequireTools] = useState(false);
  const runtime = useQuery({
    queryKey: ["v2", "runtime"],
    queryFn: () => api<RuntimeResources>("/api/admin/runtime"),
  });
  const projects = useQuery({
    queryKey: ["v2", "projects"],
    queryFn: () => api<Project[]>("/api/admin/projects"),
  });
  const simulate = useMutation({
    mutationFn: (values: SimulateInput) =>
      api<SimulateResult>("/api/admin/simulator", {
        method: "POST",
        body: JSON.stringify({
          ...values,
          requiresTools: requireTools,
          metrics: {},
        }),
      }),
  });
  const routes = (runtime.data?.routes ?? []) as Route[];
  const models = (runtime.data?.logicalModels ?? []) as LogicalModel[];

  const evidenceColumns = [
    { title: "Deployment", dataIndex: "deploymentId", key: "deploymentId" },
    {
      title: zh ? "可用" : "Eligible",
      dataIndex: "eligible",
      key: "eligible",
      render: (value: boolean) => (
        <Tag color={value ? "green" : "default"}>{value ? "yes" : "no"}</Tag>
      ),
    },
    {
      title: zh ? "分数" : "Score",
      dataIndex: "score",
      key: "score",
      render: (value: number) => value.toFixed(4),
    },
    {
      title: zh ? "评分明细" : "Breakdown",
      dataIndex: "breakdown",
      key: "breakdown",
      render: (value?: Record<string, number>) => (
        <Typography.Text code>
          {value ? JSON.stringify(value) : "—"}
        </Typography.Text>
      ),
    },
  ];

  return (
    <section>
      <PageHeader
        title={zh ? "智能路由" : "Routing"}
        description={
          zh
            ? "逻辑模型、路由策略、候选部署和可解释路由预演。"
            : "Logical models, route policies, candidates and explainable route simulation."
        }
      />
      <div className="v2-panel" style={{ padding: 0, marginBottom: 16 }}>
        <div style={{ padding: "16px 19px" }}>
          <h3 style={{ margin: 0 }}>{zh ? "路由策略" : "Route policies"}</h3>
        </div>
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
              title: zh ? "候选部署" : "Candidates",
              key: "deployments",
              render: (_, row) =>
                (row.deploymentIds ?? row.deployment_ids ?? []).join(", ") ||
                "—",
            },
            {
              title: zh ? "项目" : "Project",
              key: "project",
              render: (_, row) => row.projectId ?? row.project_id ?? "—",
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
      <div className="v2-panel">
        <h3 style={{ marginTop: 0 }}>{zh ? "路由预演" : "Route simulator"}</h3>
        <Typography.Paragraph type="secondary">
          {zh
            ? "使用真实 RuntimeSnapshot 和当前路由指标进行预演，不使用前端 Mock 评分。"
            : "Simulation uses the real RuntimeSnapshot and routing metrics; no frontend mock scores."}
        </Typography.Paragraph>
        <Form<SimulateInput>
          form={form}
          layout="inline"
          onFinish={(values) => simulate.mutate(values)}
        >
          <Form.Item
            name="model"
            label={zh ? "逻辑模型" : "Logical model"}
            rules={[{ required: true }]}
          >
            <Select
              style={{ width: 200 }}
              options={models.map((model) => ({
                value: model.alias ?? model.id,
                label: model.alias ?? model.id,
              }))}
            />
          </Form.Item>
          <Form.Item
            name="projectId"
            label={zh ? "项目" : "Project"}
            rules={[{ required: true }]}
          >
            <Select
              style={{ width: 180 }}
              options={(projects.data ?? []).map((project) => ({
                value: project.id,
                label: project.name || project.id,
              }))}
            />
          </Form.Item>
          <Form.Item
            name="requiredCapabilities"
            label={zh ? "能力要求" : "Capabilities"}
          >
            <Select mode="tags" style={{ minWidth: 220 }} />
          </Form.Item>
          <Form.Item label={zh ? "需要工具" : "Requires tools"}>
            <Switch checked={requireTools} onChange={setRequireTools} />
          </Form.Item>
          <Form.Item>
            <Button
              type="primary"
              htmlType="submit"
              loading={simulate.isPending}
            >
              {zh ? "运行预演" : "Run simulator"}
            </Button>
          </Form.Item>
        </Form>
        {simulate.isError ? (
          <Typography.Text type="danger">
            {zh
              ? "预演失败，请检查模型/项目/能力约束。"
              : "Simulation failed; check model/project/capabilities."}
          </Typography.Text>
        ) : null}
        {simulate.data ? (
          <div style={{ marginTop: 16 }}>
            <Space wrap>
              <Tag color="blue">
                {zh ? "已选部署" : "Selected"}: {simulate.data.selected || "—"}
              </Tag>
              <Tag>
                {zh ? "回退顺序" : "Fallback"}:{" "}
                {simulate.data.fallback?.join(", ") || "—"}
              </Tag>
            </Space>
            <Table
              style={{ marginTop: 12 }}
              rowKey="deploymentId"
              columns={evidenceColumns}
              dataSource={simulate.data.evidence ?? []}
              pagination={false}
            />
          </div>
        ) : null}
      </div>
    </section>
  );
}

export default RoutingPage;
