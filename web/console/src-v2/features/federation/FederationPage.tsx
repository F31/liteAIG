import { useEffect, useState } from "react";
import {
  Button,
  Form,
  Input,
  message,
  Popconfirm,
  Select,
  Space,
  Statistic,
  Tag,
  Typography,
} from "antd";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, APIError } from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";
import { ServerDataTable } from "../../components/tables/ServerDataTable";
import { FormDrawer } from "../../components/feedback/FormDrawer";

type Relationship = {
  id: string;
  externalAgentID: string;
  status: string;
  assuranceLevel: string;
  dataBoundary: string;
  hasVerifiedAnchor: boolean;
  projectGrants: number;
  capabilityGrants: number;
};
type ExternalAgent = {
  id: string;
  name: string;
  externalSubject: string;
  trustBoundary: string;
  status: string;
};
type Procurement = { relationshipId: string; limit: number; spent: number };
type Outbox = {
  pending: number;
  sending: number;
  delivered: number;
  failed: number;
  earliestNextAttemptAt?: string;
};
type Federation = {
  relationships?: Relationship[];
  externalAgents?: ExternalAgent[];
  procurement?: Procurement[];
  pushOutbox?: Outbox;
};
type Delivery = {
  id: string;
  taskId: string;
  status: string;
  attempts: number;
  maxAttempts: number;
  lastError: string;
  nextAttemptAt: string;
};
type DiscoverInput = {
  url: string;
  name: string;
  projectGrants: string[];
  capabilityGrants: string[];
};
type ReviewInput = {
  projectGrants: string[];
  capabilityGrants: string[];
  password: string;
};

const timeText = (value?: string) =>
  value ? new Date(value).toLocaleString() : "—";

export function FederationPage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const [discoverOpen, setDiscoverOpen] = useState(false);
  const [reviewTarget, setReviewTarget] = useState<Relationship | null>(null);
  const [discoverForm] = Form.useForm<DiscoverInput>();
  const [reviewForm] = Form.useForm<ReviewInput>();
  const federation = useQuery({
    queryKey: ["v2", "federation"],
    queryFn: () => api<Federation>("/api/admin/federation"),
    retry: false,
  });
  const deliveries = useQuery({
    queryKey: ["v2", "federation-push"],
    queryFn: () =>
      api<Delivery[]>("/api/admin/federation/push-outbox?status=failed"),
    retry: false,
  });
  const failure = (error: unknown) =>
    message.error(
      error instanceof APIError
        ? error.code
        : zh
          ? "操作失败"
          : "Operation failed",
    );
  const refresh = () => {
    void federation.refetch();
    void deliveries.refetch();
  };
  const discover = useMutation({
    mutationFn: (values: DiscoverInput) =>
      api<Relationship>("/api/admin/federation/discover", {
        method: "POST",
        body: JSON.stringify(values),
      }),
    onSuccess: () => {
      setDiscoverOpen(false);
      discoverForm.resetFields();
      refresh();
      message.success(
        zh ? "已完成发现，等待审核" : "Discovered; pending review",
      );
    },
    onError: failure,
  });
  const review = useMutation({
    mutationFn: (values: ReviewInput) =>
      api(
        `/api/admin/federation/${encodeURIComponent(reviewTarget!.id)}/review`,
        {
          method: "POST",
          headers: values.password
            ? { "X-Reauth-Token": values.password }
            : undefined,
          body: JSON.stringify({
            approved: true,
            projectGrants: values.projectGrants,
            capabilityGrants: values.capabilityGrants,
          }),
        },
      ),
    onSuccess: () => {
      setReviewTarget(null);
      reviewForm.resetFields();
      refresh();
      message.success(zh ? "Federation 已批准" : "Federation approved");
    },
    onError: failure,
  });
  const suspend = useMutation({
    mutationFn: (id: string) =>
      api(`/api/admin/federation/${encodeURIComponent(id)}/suspend`, {
        method: "POST",
      }),
    onSuccess: () => {
      refresh();
      message.success(zh ? "Federation 已暂停" : "Federation suspended");
    },
    onError: failure,
  });
  const reject = useMutation({
    mutationFn: (id: string) =>
      api(`/api/admin/federation/${encodeURIComponent(id)}/review`, {
        method: "POST",
        body: JSON.stringify({ approved: false }),
      }),
    onSuccess: () => {
      refresh();
      message.success(zh ? "Federation 已拒绝" : "Federation rejected");
    },
    onError: failure,
  });

  useEffect(() => {
    if (reviewTarget) {
      reviewForm.setFieldsValue({
        projectGrants: [],
        capabilityGrants: [],
        password: "",
      });
    }
  }, [reviewForm, reviewTarget]);

  const outbox = federation.data?.pushOutbox;
  return (
    <section>
      <PageHeader
        title={zh ? "Agent 联邦" : "Agent federation"}
        description={
          zh
            ? "发现并审核外部 Agent Card、管理 trust relationship 与回推投递。发现不等于信任，批准需要二次认证。"
            : "Discover and review external Agent Cards, manage trust relationships and push delivery. Discovery is not trust; approval requires step-up re-authentication."
        }
        actions={
          <Button type="primary" onClick={() => setDiscoverOpen(true)}>
            {zh ? "发现 Agent" : "Discover agent"}
          </Button>
        }
      />
      {federation.isError ? (
        <Typography.Paragraph type="danger">
          {zh ? "无法读取 Federation 数据" : "Unable to load federation data"}
        </Typography.Paragraph>
      ) : null}
      <div
        style={{
          display: "grid",
          gridTemplateColumns: "repeat(auto-fit, minmax(150px, 1fr))",
          gap: 12,
          marginBottom: 16,
        }}
      >
        {[
          ["pending", zh ? "待投递" : "Pending", outbox?.pending],
          ["sending", zh ? "投递中" : "Sending", outbox?.sending],
          ["delivered", zh ? "已投递" : "Delivered", outbox?.delivered],
          ["failed", zh ? "失败" : "Failed", outbox?.failed],
        ].map(([key, title, value]) => (
          <div className="v2-panel" key={String(key)}>
            <Statistic title={String(title)} value={Number(value ?? 0)} />
          </div>
        ))}
      </div>

      <div className="v2-panel" style={{ padding: 0 }}>
        <div style={{ padding: "16px 19px" }}>
          <h3 style={{ margin: 0 }}>
            {zh ? "信任关系" : "Trust relationships"}
          </h3>
        </div>
        <ServerDataTable<Relationship>
          rowKey="id"
          data={federation.data?.relationships}
          loading={federation.isLoading}
          error={federation.isError ? federation.error : undefined}
          onRetry={() => void federation.refetch()}
          pagination={false}
          emptyText={
            zh ? "暂无 Federation 关系" : "No federation relationships"
          }
          columns={[
            {
              title: zh ? "Agent" : "Agent",
              dataIndex: "externalAgentID",
              key: "externalAgentID",
            },
            {
              title: zh ? "状态" : "Status",
              dataIndex: "status",
              key: "status",
              render: (value: string) => (
                <Tag
                  color={
                    value === "active"
                      ? "green"
                      : value === "suspended"
                        ? "red"
                        : "blue"
                  }
                >
                  {value}
                </Tag>
              ),
            },
            {
              title: zh ? "保障级别" : "Assurance",
              dataIndex: "assuranceLevel",
              key: "assuranceLevel",
            },
            {
              title: zh ? "数据边界" : "Boundary",
              dataIndex: "dataBoundary",
              key: "dataBoundary",
            },
            {
              title: zh ? "锚点" : "Anchor",
              dataIndex: "hasVerifiedAnchor",
              key: "hasVerifiedAnchor",
              render: (value: boolean) =>
                value ? (
                  <Tag color="green">{zh ? "已验证" : "verified"}</Tag>
                ) : (
                  <Tag>{zh ? "无" : "none"}</Tag>
                ),
            },
            {
              title: zh ? "授权" : "Grants",
              key: "grants",
              render: (_: unknown, row: Relationship) => (
                <Space>
                  <Tag>P {row.projectGrants}</Tag>
                  <Tag>C {row.capabilityGrants}</Tag>
                </Space>
              ),
            },
            {
              title: zh ? "操作" : "Actions",
              key: "actions",
              render: (_: unknown, row: Relationship) => (
                <Space wrap>
                  {row.status !== "active" ? (
                    <Button size="small" onClick={() => setReviewTarget(row)}>
                      {zh ? "批准" : "Approve"}
                    </Button>
                  ) : null}
                  {row.status !== "active" ? (
                    <Popconfirm
                      title={
                        zh ? "拒绝该 Federation？" : "Reject this federation?"
                      }
                      onConfirm={() => reject.mutate(row.id)}
                    >
                      <Button size="small" danger>
                        {zh ? "拒绝" : "Reject"}
                      </Button>
                    </Popconfirm>
                  ) : (
                    <Popconfirm
                      title={
                        zh ? "暂停该 Federation？" : "Suspend this federation?"
                      }
                      onConfirm={() => suspend.mutate(row.id)}
                    >
                      <Button size="small" danger>
                        {zh ? "暂停" : "Suspend"}
                      </Button>
                    </Popconfirm>
                  )}
                </Space>
              ),
            },
          ]}
        />
      </div>

      <div className="v2-panel" style={{ padding: 0, marginTop: 16 }}>
        <div style={{ padding: "16px 19px" }}>
          <h3 style={{ margin: 0 }}>{zh ? "外部 Agent" : "External agents"}</h3>
        </div>
        <ServerDataTable<ExternalAgent>
          rowKey="id"
          data={federation.data?.externalAgents}
          pagination={false}
          emptyText={zh ? "暂无外部 Agent" : "No external agents"}
          columns={[
            { title: zh ? "名称" : "Name", dataIndex: "name", key: "name" },
            {
              title: zh ? "主体" : "Subject",
              dataIndex: "externalSubject",
              key: "externalSubject",
            },
            {
              title: zh ? "信任边界" : "Boundary",
              dataIndex: "trustBoundary",
              key: "trustBoundary",
            },
            {
              title: zh ? "状态" : "Status",
              dataIndex: "status",
              key: "status",
              render: (value: string) => <Tag>{value}</Tag>,
            },
          ]}
        />
      </div>

      <div className="v2-panel" style={{ padding: 0, marginTop: 16 }}>
        <div style={{ padding: "16px 19px" }}>
          <h3 style={{ margin: 0 }}>
            {zh ? "失败的回推投递" : "Failed push deliveries"}
          </h3>
        </div>
        <ServerDataTable<Delivery>
          rowKey="id"
          data={deliveries.data}
          loading={deliveries.isLoading}
          error={deliveries.isError ? deliveries.error : undefined}
          onRetry={() => void deliveries.refetch()}
          pagination={false}
          emptyText={zh ? "没有失败投递" : "No failed deliveries"}
          columns={[
            { title: zh ? "任务" : "Task", dataIndex: "taskId", key: "taskId" },
            {
              title: zh ? "尝试" : "Attempts",
              key: "attempts",
              render: (_: unknown, row: Delivery) =>
                `${row.attempts}/${row.maxAttempts}`,
            },
            {
              title: zh ? "最近错误" : "Last error",
              dataIndex: "lastError",
              key: "lastError",
            },
            {
              title: zh ? "下次尝试" : "Next attempt",
              dataIndex: "nextAttemptAt",
              key: "nextAttemptAt",
              render: (value: string) => timeText(value),
            },
          ]}
        />
      </div>

      <FormDrawer<DiscoverInput>
        open={discoverOpen}
        title={zh ? "发现外部 Agent" : "Discover external agent"}
        form={discoverForm}
        submitting={discover.isPending}
        submitText={zh ? "发现" : "Discover"}
        cancelText={zh ? "取消" : "Cancel"}
        onClose={() => setDiscoverOpen(false)}
        onSubmit={(values) => discover.mutate(values)}
      >
        <Form.Item
          name="url"
          label={zh ? "Agent Card URL" : "Agent Card URL"}
          rules={[{ required: true }]}
        >
          <Input
            placeholder={"https://peer.example/.well-known/agent-card.json"}
            autoFocus
          />
        </Form.Item>
        <Form.Item name="name" label={zh ? "名称" : "Name"}>
          <Input />
        </Form.Item>
        <Form.Item
          name="projectGrants"
          label={zh ? "项目授权" : "Project grants"}
        >
          <Select mode="tags" placeholder={zh ? "项目 ID" : "project-id"} />
        </Form.Item>
        <Form.Item
          name="capabilityGrants"
          label={zh ? "能力授权" : "Capability grants"}
        >
          <Select mode="tags" placeholder={zh ? "能力" : "chat"} />
        </Form.Item>
      </FormDrawer>

      <FormDrawer<ReviewInput>
        open={reviewTarget !== null}
        title={
          zh
            ? `批准 Federation · ${reviewTarget?.externalAgentID ?? ""}`
            : `Approve federation · ${reviewTarget?.externalAgentID ?? ""}`
        }
        form={reviewForm}
        submitting={review.isPending}
        submitText={zh ? "批准" : "Approve"}
        cancelText={zh ? "取消" : "Cancel"}
        onClose={() => setReviewTarget(null)}
        onSubmit={(values) => review.mutate(values)}
      >
        <Form.Item
          name="projectGrants"
          label={zh ? "项目授权" : "Project grants"}
        >
          <Select mode="tags" placeholder={zh ? "项目 ID" : "project-id"} />
        </Form.Item>
        <Form.Item
          name="capabilityGrants"
          label={zh ? "能力授权" : "Capability grants"}
        >
          <Select mode="tags" placeholder={zh ? "能力" : "chat"} />
        </Form.Item>
        <Form.Item
          name="password"
          label={
            zh ? "当前密码（二次认证）" : "Current password (re-authentication)"
          }
          rules={[{ required: true }]}
        >
          <Input.Password autoComplete="current-password" />
        </Form.Item>
      </FormDrawer>
    </section>
  );
}

export default FederationPage;
