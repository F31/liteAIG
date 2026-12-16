import { useState } from "react";
import {
  Button,
  Descriptions,
  Drawer,
  Form,
  Input,
  InputNumber,
  List,
  message,
  Popconfirm,
  Select,
  Space,
  Tag,
  Typography,
} from "antd";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api } from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";
import { ServerDataTable } from "../../components/tables/ServerDataTable";
import { FormDrawer } from "../../components/feedback/FormDrawer";
import type { ColumnsType } from "antd/es/table";

type Project = {
  id: string;
  tenantId: string;
  name: string;
  status: string;
  residencyEnforcement: string;
  allowedDataRegions: string[];
};

type ProjectInput = {
  name: string;
  residencyEnforcement: "advisory" | "strict";
};
type ProjectMember = {
  projectId: string;
  principalId: string;
  role: string;
  status: string;
};
type LocalUser = { id: string; username: string; status: string };
type ModelGrant = {
  projectId: string;
  logicalModel: string;
  createdAt: string;
};
type LogicalModel = { id: string; alias?: string };
type PriceOverride = {
  projectId: string;
  logicalModel: string;
  currency: string;
  inputPerMillion: number;
  outputPerMillion: number;
  cacheReadPerMillion: number;
  cacheWritePerMillion: number;
};
type OverrideInput = {
  logicalModel: string;
  currency: string;
  inputPerMillion: number;
  outputPerMillion: number;
  cacheReadPerMillion: number;
  cacheWritePerMillion: number;
};

export function ProjectsPage() {
  const { t, i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const [createOpen, setCreateOpen] = useState(false);
  const [selected, setSelected] = useState<Project | null>(null);
  const [form] = Form.useForm<ProjectInput>();
  const [memberUser, setMemberUser] = useState<string>();
  const [memberRole, setMemberRole] = useState("project_viewer");
  const [grantModel, setGrantModel] = useState<string>();
  const [overrideOpen, setOverrideOpen] = useState(false);
  const [overrideForm] = Form.useForm<OverrideInput>();
  const projects = useQuery({
    queryKey: ["v2", "projects"],
    queryFn: () => api<Project[]>("/api/admin/projects"),
  });
  const users = useQuery({
    queryKey: ["v2", "users"],
    queryFn: () => api<LocalUser[]>("/api/admin/users"),
  });
  const members = useQuery({
    queryKey: ["v2", "project-members", selected?.id],
    queryFn: () =>
      api<ProjectMember[]>(
        `/api/admin/projects/${encodeURIComponent(selected!.id)}/members`,
      ),
    enabled: Boolean(selected),
  });
  const addMember = useMutation({
    mutationFn: () =>
      api<ProjectMember>(
        `/api/admin/projects/${encodeURIComponent(selected!.id)}/members`,
        {
          method: "POST",
          body: JSON.stringify({ principalId: memberUser, role: memberRole }),
        },
      ),
    onSuccess: () => {
      setMemberUser(undefined);
      setMemberRole("project_viewer");
      void members.refetch();
      message.success(zh ? "成员已添加" : "Member added");
    },
    onError: () => message.error(zh ? "添加成员失败" : "Add member failed"),
  });
  const runtime = useQuery({
    queryKey: ["v2", "projects-runtime-models"],
    queryFn: () =>
      api<{ logicalModels?: LogicalModel[] }>("/api/admin/runtime"),
  });
  const grants = useQuery({
    queryKey: ["v2", "project-model-grants", selected?.id],
    queryFn: () =>
      api<ModelGrant[]>(
        `/api/admin/projects/${encodeURIComponent(selected!.id)}/models`,
      ),
    enabled: Boolean(selected),
  });
  const addGrant = useMutation({
    mutationFn: () =>
      api<ModelGrant>(
        `/api/admin/projects/${encodeURIComponent(selected!.id)}/models`,
        {
          method: "POST",
          body: JSON.stringify({ logicalModel: grantModel }),
        },
      ),
    onSuccess: () => {
      setGrantModel(undefined);
      void grants.refetch();
      message.success(zh ? "模型授权已添加" : "Model grant added");
    },
    onError: () =>
      message.error(zh ? "添加模型授权失败" : "Add model grant failed"),
  });
  const overrides = useQuery({
    queryKey: ["v2", "project-price-overrides", selected?.id],
    queryFn: () =>
      api<PriceOverride[]>(
        `/api/admin/projects/${encodeURIComponent(selected!.id)}/price-overrides`,
      ),
    enabled: Boolean(selected),
  });
  const upsertOverride = useMutation({
    mutationFn: (values: OverrideInput) =>
      api<PriceOverride>(
        `/api/admin/projects/${encodeURIComponent(selected!.id)}/price-overrides`,
        { method: "POST", body: JSON.stringify(values) },
      ),
    onSuccess: () => {
      setOverrideOpen(false);
      overrideForm.resetFields();
      void overrides.refetch();
      message.success(
        zh ? "项目价格覆盖已保存" : "Project price override saved",
      );
    },
    onError: () =>
      message.error(zh ? "保存价格覆盖失败" : "Save override failed"),
  });
  const removeOverride = useMutation({
    mutationFn: (logicalModel: string) =>
      api(
        `/api/admin/projects/${encodeURIComponent(selected!.id)}/price-overrides/${encodeURIComponent(logicalModel)}`,
        { method: "DELETE" },
      ),
    onSuccess: () => {
      void overrides.refetch();
      message.success(zh ? "价格覆盖已删除" : "Price override removed");
    },
    onError: () =>
      message.error(zh ? "删除价格覆盖失败" : "Remove override failed"),
  });
  const removeGrant = useMutation({
    mutationFn: (logicalModel: string) =>
      api(
        `/api/admin/projects/${encodeURIComponent(selected!.id)}/models/${encodeURIComponent(logicalModel)}`,
        { method: "DELETE" },
      ),
    onSuccess: () => {
      void grants.refetch();
      message.success(zh ? "模型授权已撤销" : "Model grant removed");
    },
    onError: () =>
      message.error(zh ? "撤销模型授权失败" : "Remove model grant failed"),
  });
  const removeMember = useMutation({
    mutationFn: (principalId: string) =>
      api(
        `/api/admin/projects/${encodeURIComponent(selected!.id)}/members/${encodeURIComponent(principalId)}`,
        { method: "DELETE" },
      ),
    onSuccess: () => {
      void members.refetch();
      message.success(zh ? "成员已移除" : "Member removed");
    },
    onError: () => message.error(zh ? "移除成员失败" : "Remove member failed"),
  });
  const create = useMutation({
    mutationFn: (values: ProjectInput) =>
      api<Project>("/api/admin/projects", {
        method: "POST",
        body: JSON.stringify({ ...values, allowedDataRegions: [] }),
      }),
    onSuccess: () => {
      setCreateOpen(false);
      form.resetFields();
      void projects.refetch();
      message.success(zh ? "项目已创建" : "Project created");
    },
  });

  const columns: ColumnsType<Project> = [
    { title: zh ? "项目" : "Project", dataIndex: "name", key: "name" },
    {
      title: zh ? "状态" : "Status",
      dataIndex: "status",
      key: "status",
      render: (value: string) => (
        <Tag color={value === "active" ? "green" : "default"}>{value}</Tag>
      ),
    },
    {
      title: zh ? "数据驻留" : "Data residency",
      dataIndex: "residencyEnforcement",
      key: "residencyEnforcement",
    },
    {
      title: zh ? "允许区域" : "Allowed regions",
      dataIndex: "allowedDataRegions",
      key: "allowedDataRegions",
      render: (value?: string[]) => value?.join(", ") || "—",
    },
    {
      title: zh ? "操作" : "Actions",
      key: "actions",
      render: (_, row) => (
        <Button size="small" onClick={() => setSelected(row)}>
          {zh ? "查看" : "Open"}
        </Button>
      ),
    },
  ];

  return (
    <section>
      <PageHeader
        title={zh ? "项目中心" : "Projects"}
        description={
          zh
            ? "项目是资源授权、预算和安全治理边界。"
            : "Projects scope resource grants, budgets and policies."
        }
        actions={
          <Button type="primary" onClick={() => setCreateOpen(true)}>
            {zh ? "新建项目" : "New project"}
          </Button>
        }
      />
      <div className="v2-panel" style={{ padding: 0, overflow: "hidden" }}>
        <ServerDataTable
          rowKey="id"
          columns={columns}
          data={projects.data}
          loading={projects.isLoading}
          error={projects.isError ? projects.error : undefined}
          onRetry={() => void projects.refetch()}
          emptyText={t("common.empty", {
            defaultValue: zh ? "暂无项目" : "No projects",
          })}
        />
      </div>
      <div className="v2-panel" style={{ marginTop: 16 }}>
        <p style={{ margin: 0, color: "var(--v2-muted)" }}>
          {zh
            ? "项目成员、角色和逻辑模型授权的后端契约仍在核验，当前页面只接入已实现的项目查询/创建接口。"
            : "Project membership, roles and logical-model grants still need backend contract verification; this page only uses the implemented project list/create APIs."}
        </p>
      </div>

      <FormDrawer<ProjectInput>
        open={createOpen}
        title={zh ? "新建项目" : "New project"}
        form={form}
        submitting={create.isPending}
        submitText={zh ? "创建项目" : "Create project"}
        cancelText={zh ? "取消" : "Cancel"}
        onClose={() => setCreateOpen(false)}
        onSubmit={(values) => create.mutate(values)}
      >
        <Form.Item
          name="name"
          label={zh ? "项目名称" : "Project name"}
          rules={[{ required: true }]}
        >
          <Input autoFocus />
        </Form.Item>
        <Form.Item
          name="residencyEnforcement"
          label={zh ? "数据驻留策略" : "Residency enforcement"}
          initialValue="advisory"
        >
          <Select
            options={[
              { value: "advisory", label: "advisory" },
              { value: "strict", label: "strict" },
            ]}
          />
        </Form.Item>
      </FormDrawer>

      <Drawer
        open={!!selected}
        title={selected?.name}
        width={560}
        onClose={() => setSelected(null)}
        footer={
          <Button onClick={() => setSelected(null)}>
            {zh ? "关闭" : "Close"}
          </Button>
        }
      >
        {selected ? (
          <>
            <Descriptions column={1} size="small" bordered>
              <Descriptions.Item label={zh ? "项目 ID" : "Project ID"}>
                <Typography.Text code>{selected.id}</Typography.Text>
              </Descriptions.Item>
              <Descriptions.Item label={zh ? "状态" : "Status"}>
                <Tag color={selected.status === "active" ? "green" : "default"}>
                  {selected.status}
                </Tag>
              </Descriptions.Item>
              <Descriptions.Item label={zh ? "数据驻留" : "Residency"}>
                {selected.residencyEnforcement}
              </Descriptions.Item>
              <Descriptions.Item label={zh ? "允许区域" : "Allowed regions"}>
                {selected.allowedDataRegions.join(", ") || "—"}
              </Descriptions.Item>
            </Descriptions>
            <div className="v2-panel" style={{ marginTop: 16 }}>
              <h4 style={{ marginTop: 0 }}>
                {zh ? "项目成员" : "Project members"}
              </h4>
              <Space wrap style={{ marginBottom: 12 }}>
                <Select
                  showSearch
                  optionFilterProp="label"
                  placeholder={zh ? "选择用户" : "Select user"}
                  style={{ width: 220 }}
                  value={memberUser}
                  onChange={setMemberUser}
                  options={(users.data ?? [])
                    .filter((user) => user.status === "active")
                    .map((user) => ({ value: user.id, label: user.username }))}
                />
                <Select
                  value={memberRole}
                  onChange={setMemberRole}
                  style={{ width: 170 }}
                  options={[
                    "project_admin",
                    "project_operator",
                    "project_viewer",
                  ].map((role) => ({ value: role, label: role }))}
                />
                <Button
                  type="primary"
                  disabled={!memberUser}
                  loading={addMember.isPending}
                  onClick={() => addMember.mutate()}
                >
                  {zh ? "添加" : "Add"}
                </Button>
              </Space>
              <List
                size="small"
                loading={members.isLoading}
                dataSource={members.data ?? []}
                locale={{
                  emptyText: zh ? "暂无项目成员" : "No project members",
                }}
                renderItem={(member) => {
                  const user = users.data?.find(
                    (item) => item.id === member.principalId,
                  );
                  return (
                    <List.Item
                      actions={[
                        <Popconfirm
                          key="remove"
                          title={zh ? "移除该成员？" : "Remove this member?"}
                          onConfirm={() =>
                            removeMember.mutate(member.principalId)
                          }
                        >
                          <Button size="small" danger>
                            {zh ? "移除" : "Remove"}
                          </Button>
                        </Popconfirm>,
                      ]}
                    >
                      <Space>
                        <span>{user?.username ?? member.principalId}</span>
                        <Tag>{member.role}</Tag>
                        <Tag
                          color={
                            member.status === "active" ? "green" : "default"
                          }
                        >
                          {member.status}
                        </Tag>
                      </Space>
                    </List.Item>
                  );
                }}
              />
              <Typography.Text type="secondary">
                {zh
                  ? "成员角色当前只用于 Console/API 授权边界，不改变历史账单。"
                  : "Member roles currently scope Console/API authorization and do not rewrite history."}
              </Typography.Text>
            </div>
            <div className="v2-panel" style={{ marginTop: 16 }}>
              <h4 style={{ marginTop: 0 }}>
                {zh ? "模型授权" : "Model grants"}
              </h4>
              <Space wrap style={{ marginBottom: 12 }}>
                <Select
                  showSearch
                  optionFilterProp="label"
                  placeholder={zh ? "选择逻辑模型" : "Select logical model"}
                  style={{ width: 240 }}
                  value={grantModel}
                  onChange={setGrantModel}
                  options={(
                    (runtime.data?.logicalModels ?? []) as LogicalModel[]
                  ).map((model) => ({
                    value: model.alias ?? model.id,
                    label: model.alias ?? model.id,
                  }))}
                />
                <Button
                  type="primary"
                  disabled={!grantModel}
                  loading={addGrant.isPending}
                  onClick={() => addGrant.mutate()}
                >
                  {zh ? "授权" : "Grant"}
                </Button>
              </Space>
              <List
                size="small"
                loading={grants.isLoading}
                dataSource={grants.data ?? []}
                locale={{ emptyText: zh ? "暂无模型授权" : "No model grants" }}
                renderItem={(grant) => (
                  <List.Item
                    actions={[
                      <Popconfirm
                        key="remove"
                        title={
                          zh ? "撤销该模型授权？" : "Revoke this model grant?"
                        }
                        onConfirm={() => removeGrant.mutate(grant.logicalModel)}
                      >
                        <Button size="small" danger>
                          {zh ? "撤销" : "Revoke"}
                        </Button>
                      </Popconfirm>,
                    ]}
                  >
                    <Tag color="blue">{grant.logicalModel}</Tag>
                  </List.Item>
                )}
              />
              <Typography.Text type="secondary">
                {zh
                  ? "API Key 的有效模型权限将按 project grant 与 key allowlist 的交集计算；数据面接入仍待完成。"
                  : "Effective API key models will be the intersection of project grants and key allowlist; data-plane wiring is still pending."}
              </Typography.Text>
            </div>
            <div className="v2-panel" style={{ marginTop: 16 }}>
              <h4 style={{ marginTop: 0 }}>
                {zh ? "项目价格覆盖" : "Project price overrides"}
              </h4>
              <Space wrap style={{ marginBottom: 12 }}>
                <Button type="primary" onClick={() => setOverrideOpen(true)}>
                  {zh ? "添加价格覆盖" : "Add override"}
                </Button>
              </Space>
              <List
                size="small"
                loading={overrides.isLoading}
                dataSource={overrides.data ?? []}
                locale={{
                  emptyText: zh ? "暂无价格覆盖" : "No price overrides",
                }}
                renderItem={(override) => (
                  <List.Item
                    actions={[
                      <Popconfirm
                        key="remove"
                        title={
                          zh
                            ? "删除该价格覆盖？"
                            : "Remove this price override?"
                        }
                        onConfirm={() =>
                          removeOverride.mutate(override.logicalModel)
                        }
                      >
                        <Button size="small" danger>
                          {zh ? "删除" : "Remove"}
                        </Button>
                      </Popconfirm>,
                    ]}
                  >
                    <Space>
                      <Tag color="blue">{override.logicalModel}</Tag>
                      <Tag>{override.currency}</Tag>
                      <span>
                        {override.inputPerMillion} / {override.outputPerMillion}
                      </span>
                    </Space>
                  </List.Item>
                )}
              />
              <Typography.Text type="secondary">
                {zh
                  ? "项目价格覆盖用于 Selling Price Preview；最终账本计费仍需接入。"
                  : "Project overrides feed Selling Price Preview; final ledger charging is still pending."}
              </Typography.Text>
            </div>
          </>
        ) : null}
      </Drawer>
    </section>
  );
}

export default ProjectsPage;
