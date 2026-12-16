import { useState } from "react";
import {
  Button,
  Form,
  Input,
  List,
  message,
  Modal,
  Popconfirm,
  Select,
  Space,
  Tabs,
  Tag,
  Typography,
} from "antd";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  api,
  type ApprovalView,
  type DelegationGrantView,
  type RuntimeResources,
  type ToolCallView,
} from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";
import { ServerDataTable } from "../../components/tables/ServerDataTable";
import { FormDrawer } from "../../components/feedback/FormDrawer";

type Tool = {
  id: string;
  name: string;
  status: string;
  server_id?: string;
  dataClassification?: string;
  data_classification?: string;
};
type MCPServer = { id: string; url: string; status: string };
type Agent = { id: string; name: string; status: string };
type DelegationInput = {
  delegatorId: string;
  delegateeId: string;
  permissions: string[];
};
type DiscoveredTool = { name: string; description?: string };

export function AgentsPage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const [delegationOpen, setDelegationOpen] = useState(false);
  const [delegationForm] = Form.useForm<DelegationInput>();
  const [discovered, setDiscovered] = useState<DiscoveredTool[]>();
  const [discoverTarget, setDiscoverTarget] = useState<string>();
  const runtime = useQuery({
    queryKey: ["v2", "agents-runtime"],
    queryFn: () => api<RuntimeResources>("/api/admin/governance"),
  });
  const toolCalls = useQuery({
    queryKey: ["v2", "tool-calls"],
    queryFn: () => api<ToolCallView[]>("/api/admin/tool-calls"),
  });
  const delegations = useQuery({
    queryKey: ["v2", "delegations"],
    queryFn: () => api<DelegationGrantView[]>("/api/admin/delegations"),
  });
  const approvals = useQuery({
    queryKey: ["v2", "approvals"],
    queryFn: () => api<ApprovalView[]>("/api/admin/approvals"),
  });
  const grantDelegation = useMutation({
    mutationFn: (values: DelegationInput) =>
      api<DelegationGrantView>("/api/admin/delegations", {
        method: "POST",
        body: JSON.stringify(values),
      }),
    onSuccess: () => {
      setDelegationOpen(false);
      delegationForm.resetFields();
      void delegations.refetch();
      message.success(zh ? "委托已创建" : "Delegation granted");
    },
    onError: () => message.error(zh ? "委托创建失败" : "Grant failed"),
  });
  const revokeDelegation = useMutation({
    mutationFn: (id: string) =>
      api(`/api/admin/delegations/${encodeURIComponent(id)}`, {
        method: "DELETE",
      }),
    onSuccess: () => {
      void delegations.refetch();
      message.success(zh ? "委托已撤销" : "Delegation revoked");
    },
    onError: () => message.error(zh ? "撤销失败" : "Revoke failed"),
  });
  const discover = useMutation({
    mutationFn: (id: string) =>
      api<DiscoveredTool[]>(
        `/api/admin/mcp-servers/${encodeURIComponent(id)}/discover`,
        { method: "POST" },
      ),
    onSuccess: (tools, id) => {
      setDiscoverTarget(id);
      setDiscovered(tools);
      message.success(zh ? "工具发现完成" : "Tools discovered");
    },
    onError: () => message.error(zh ? "工具发现失败" : "Discovery failed"),
  });
  const decide = useMutation({
    mutationFn: ({ id, decision }: { id: string; decision: string }) =>
      api(`/api/admin/approvals/${encodeURIComponent(id)}/action`, {
        method: "POST",
        body: JSON.stringify({ decision }),
      }),
    onSuccess: () => {
      void approvals.refetch();
      message.success(zh ? "审批已处理" : "Approval updated");
    },
    onError: () => message.error(zh ? "审批失败" : "Approval failed"),
  });

  const tools = (runtime.data?.tools ?? []) as Tool[];
  const servers = (runtime.data?.mcpServers ?? []) as MCPServer[];
  const agents = (runtime.data?.agents ?? []) as Agent[];
  const statusTag = (value?: string) => (
    <Tag
      color={value === "active" || value === "enabled" ? "green" : "default"}
    >
      {value || "—"}
    </Tag>
  );

  return (
    <section>
      <PageHeader
        title={zh ? "Agent 与工具" : "Agents & tools"}
        description={
          zh
            ? "Agent、MCP 工具、Tool Calls、Delegation 和人工审批。"
            : "Agents, MCP tools, tool calls, delegations and human approvals."
        }
      />
      <div style={{ marginBottom: 16 }}>
        <Button type="primary" onClick={() => setDelegationOpen(true)}>
          {zh ? "创建委托" : "Grant delegation"}
        </Button>
      </div>
      <Tabs
        items={[
          {
            key: "agents",
            label: `${zh ? "Agent" : "Agents"} (${agents.length})`,
            children: (
              <div className="v2-panel" style={{ padding: 0 }}>
                <ServerDataTable<Agent>
                  rowKey="id"
                  data={agents}
                  loading={runtime.isLoading}
                  error={runtime.isError ? runtime.error : undefined}
                  onRetry={() => void runtime.refetch()}
                  columns={[
                    { title: "ID", dataIndex: "id", key: "id" },
                    {
                      title: zh ? "名称" : "Name",
                      dataIndex: "name",
                      key: "name",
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
            key: "tools",
            label: `${zh ? "工具" : "Tools"} (${tools.length})`,
            children: (
              <div className="v2-panel" style={{ padding: 0 }}>
                <ServerDataTable<Tool>
                  rowKey="id"
                  data={tools}
                  loading={runtime.isLoading}
                  error={runtime.isError ? runtime.error : undefined}
                  onRetry={() => void runtime.refetch()}
                  columns={[
                    { title: "ID", dataIndex: "id", key: "id" },
                    {
                      title: zh ? "名称" : "Name",
                      dataIndex: "name",
                      key: "name",
                    },
                    {
                      title: zh ? "数据分类" : "Data classification",
                      key: "classification",
                      render: (_, row) =>
                        row.dataClassification ??
                        row.data_classification ??
                        "—",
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
            key: "mcp",
            label: `MCP (${servers.length})`,
            children: (
              <div className="v2-panel" style={{ padding: 0 }}>
                <ServerDataTable<MCPServer>
                  rowKey="id"
                  data={servers}
                  loading={runtime.isLoading}
                  error={runtime.isError ? runtime.error : undefined}
                  onRetry={() => void runtime.refetch()}
                  columns={[
                    { title: "ID", dataIndex: "id", key: "id" },
                    { title: "URL", dataIndex: "url", key: "url" },
                    {
                      title: zh ? "状态" : "Status",
                      dataIndex: "status",
                      key: "status",
                      render: statusTag,
                    },
                    {
                      title: zh ? "操作" : "Actions",
                      key: "actions",
                      render: (_, row) => (
                        <Button
                          size="small"
                          loading={discover.isPending}
                          onClick={() => discover.mutate(row.id)}
                        >
                          {zh ? "发现工具" : "Discover tools"}
                        </Button>
                      ),
                    },
                  ]}
                />
              </div>
            ),
          },
          {
            key: "calls",
            label: `${zh ? "调用" : "Tool calls"} (${toolCalls.data?.length ?? 0})`,
            children: (
              <div className="v2-panel" style={{ padding: 0 }}>
                <ServerDataTable<ToolCallView>
                  rowKey="id"
                  data={toolCalls.data}
                  loading={toolCalls.isLoading}
                  error={toolCalls.isError ? toolCalls.error : undefined}
                  onRetry={() => void toolCalls.refetch()}
                  columns={[
                    { title: "Tool", dataIndex: "toolName", key: "toolName" },
                    { title: "Agent", dataIndex: "agentId", key: "agentId" },
                    {
                      title: "Session",
                      dataIndex: "sessionId",
                      key: "sessionId",
                    },
                    { title: "Task", dataIndex: "taskId", key: "taskId" },
                    {
                      title: zh ? "时间" : "Occurred",
                      dataIndex: "occurredAt",
                      key: "occurredAt",
                      render: (value: string) =>
                        value ? new Date(value).toLocaleString() : "—",
                    },
                  ]}
                />
              </div>
            ),
          },
          {
            key: "approvals",
            label: `${zh ? "审批" : "Approvals"} (${approvals.data?.length ?? 0})`,
            children: (
              <div className="v2-panel" style={{ padding: 0 }}>
                <ServerDataTable<ApprovalView>
                  rowKey="id"
                  data={approvals.data}
                  loading={approvals.isLoading}
                  error={approvals.isError ? approvals.error : undefined}
                  onRetry={() => void approvals.refetch()}
                  columns={[
                    {
                      title: "Requester",
                      dataIndex: "requester",
                      key: "requester",
                    },
                    {
                      title: zh ? "动作" : "Action",
                      dataIndex: "action",
                      key: "action",
                    },
                    { title: "Target", dataIndex: "target", key: "target" },
                    {
                      title: zh ? "状态" : "Status",
                      dataIndex: "status",
                      key: "status",
                      render: statusTag,
                    },
                    {
                      title: zh ? "审批人" : "Approvers",
                      dataIndex: "approvers",
                      key: "approvers",
                    },
                    {
                      title: zh ? "操作" : "Actions",
                      key: "actions",
                      render: (_, row) =>
                        row.status === "pending" ? (
                          <Space>
                            <Button
                              size="small"
                              type="primary"
                              loading={decide.isPending}
                              onClick={() =>
                                decide.mutate({
                                  id: row.id,
                                  decision: "approve",
                                })
                              }
                            >
                              {zh ? "通过" : "Approve"}
                            </Button>
                            <Button
                              size="small"
                              loading={decide.isPending}
                              onClick={() =>
                                decide.mutate({
                                  id: row.id,
                                  decision: "reject",
                                })
                              }
                            >
                              {zh ? "拒绝" : "Reject"}
                            </Button>
                          </Space>
                        ) : null,
                    },
                  ]}
                />
              </div>
            ),
          },
          {
            key: "delegations",
            label: `${zh ? "委托" : "Delegations"} (${delegations.data?.length ?? 0})`,
            children: (
              <div className="v2-panel" style={{ padding: 0 }}>
                <ServerDataTable<DelegationGrantView>
                  rowKey="id"
                  data={delegations.data}
                  loading={delegations.isLoading}
                  error={delegations.isError ? delegations.error : undefined}
                  onRetry={() => void delegations.refetch()}
                  columns={[
                    {
                      title: "Delegator",
                      dataIndex: "delegatorId",
                      key: "delegatorId",
                    },
                    {
                      title: "Delegatee",
                      dataIndex: "delegateeId",
                      key: "delegateeId",
                    },
                    {
                      title: zh ? "权限" : "Permissions",
                      dataIndex: "permissions",
                      key: "permissions",
                      render: (value: string[]) => value?.join(", ") || "—",
                    },
                    {
                      title: zh ? "创建时间" : "Created",
                      dataIndex: "createdAt",
                      key: "createdAt",
                      render: (value: string) =>
                        value ? new Date(value).toLocaleString() : "—",
                    },
                  ]}
                />
              </div>
            ),
          },
        ]}
      />
      <div className="v2-panel">
        <Typography.Text type="secondary">
          {zh
            ? "审批决策、Delegation 授权/撤销和 MCP 工具发现已接入真实 API；发现结果暂不自动写入 Config，需通过配置发布生效。"
            : "Approval decisions, delegation grant/revoke and MCP discovery use real APIs. Discovery results are not auto-written to Config; publish them through the config flow."}
        </Typography.Text>
      </div>

      <Modal
        open={discovered !== undefined}
        title={
          zh
            ? `发现工具 · ${discoverTarget}`
            : `Discovered tools · ${discoverTarget}`
        }
        footer={null}
        onCancel={() => {
          setDiscovered(undefined);
          setDiscoverTarget(undefined);
        }}
      >
        <List
          size="small"
          dataSource={discovered ?? []}
          locale={{ emptyText: zh ? "未发现工具" : "No tools discovered" }}
          renderItem={(tool) => (
            <List.Item>
              <List.Item.Meta
                title={tool.name}
                description={tool.description || "—"}
              />
            </List.Item>
          )}
        />
      </Modal>

      <FormDrawer<DelegationInput>
        open={delegationOpen}
        title={zh ? "创建委托" : "Grant delegation"}
        form={delegationForm}
        submitting={grantDelegation.isPending}
        submitText={zh ? "创建" : "Grant"}
        cancelText={zh ? "取消" : "Cancel"}
        onClose={() => setDelegationOpen(false)}
        onSubmit={(values) => grantDelegation.mutate(values)}
      >
        <Form.Item
          name="delegatorId"
          label={i18n.t("fields.delegator")}
          rules={[{ required: true }]}
        >
          <Input />
        </Form.Item>
        <Form.Item
          name="delegateeId"
          label={i18n.t("fields.delegatee")}
          rules={[{ required: true }]}
        >
          <Input />
        </Form.Item>
        <Form.Item
          name="permissions"
          label={zh ? "权限" : "Permissions"}
          rules={[{ required: true }]}
        >
          <Select mode="tags" />
        </Form.Item>
      </FormDrawer>
    </section>
  );
}

export default AgentsPage;
