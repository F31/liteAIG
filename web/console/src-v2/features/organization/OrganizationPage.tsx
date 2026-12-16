import { useState } from "react";
import {
  Button,
  Form,
  Input,
  message,
  Select,
  Space,
  Tag,
  Typography,
} from "antd";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, APIError } from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";
import { ServerDataTable } from "../../components/tables/ServerDataTable";
import { FormDrawer } from "../../components/feedback/FormDrawer";

type OrgUnit = {
  id: string;
  parentId?: string;
  name: string;
  code?: string;
  path: string;
  status: string;
};
type OrgUnitInput = { parentId?: string; name: string; code?: string };
type OrganizationUser = {
  id: string;
  displayName: string;
  email?: string;
  status: string;
  orgUnitId?: string;
  orgUnitName?: string;
  orgPath?: string;
  validFrom?: string;
};
type UserInput = { displayName: string; email?: string };
type AssignmentInput = { orgUnitId: string };

const timeText = (value?: string) =>
  value ? new Date(value).toLocaleString() : "—";

export function OrganizationPage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const [unitOpen, setUnitOpen] = useState(false);
  const [userOpen, setUserOpen] = useState(false);
  const [assignTarget, setAssignTarget] = useState<OrganizationUser | null>(
    null,
  );
  const [unitForm] = Form.useForm<OrgUnitInput>();
  const [userForm] = Form.useForm<UserInput>();
  const [assignForm] = Form.useForm<AssignmentInput>();

  const units = useQuery({
    queryKey: ["v2", "organization-org-units"],
    queryFn: () => api<OrgUnit[]>("/api/admin/organization/org-units"),
  });
  const users = useQuery({
    queryKey: ["v2", "organization-users"],
    queryFn: () => api<OrganizationUser[]>("/api/admin/organization/users"),
  });
  const failure = (error: unknown) =>
    message.error(
      error instanceof APIError
        ? error.code
        : zh
          ? "操作失败"
          : "Operation failed",
    );
  const createUnit = useMutation({
    mutationFn: (values: OrgUnitInput) =>
      api<OrgUnit>("/api/admin/organization/org-units", {
        method: "POST",
        body: JSON.stringify(values),
      }),
    onSuccess: () => {
      setUnitOpen(false);
      unitForm.resetFields();
      void units.refetch();
      message.success(zh ? "组织单元已创建" : "Org unit created");
    },
    onError: failure,
  });
  const createUser = useMutation({
    mutationFn: (values: UserInput) =>
      api<OrganizationUser>("/api/admin/organization/users", {
        method: "POST",
        body: JSON.stringify(values),
      }),
    onSuccess: () => {
      setUserOpen(false);
      userForm.resetFields();
      void users.refetch();
      message.success(zh ? "归属用户已创建" : "Attribution user created");
    },
    onError: failure,
  });
  const assignUser = useMutation({
    mutationFn: (values: AssignmentInput) =>
      api<OrganizationUser>(
        `/api/admin/organization/users/${encodeURIComponent(assignTarget!.id)}/assignment`,
        {
          method: "POST",
          body: JSON.stringify({
            orgUnitId: values.orgUnitId,
            isPrimary: true,
          }),
        },
      ),
    onSuccess: () => {
      setAssignTarget(null);
      assignForm.resetFields();
      void users.refetch();
      message.success(zh ? "组织归属已更新" : "Attribution updated");
    },
    onError: failure,
  });

  const unitOptions = (units.data ?? []).map((unit) => ({
    value: unit.id,
    label: `${unit.path} · ${unit.name}`,
  }));

  return (
    <section>
      <PageHeader
        title={zh ? "组织与归属" : "Organization & attribution"}
        description={
          zh
            ? "OrgUnit 与用户归属是成本轴，独立于 Project。归属按有效期写入 Usage，人员调整不会回写历史账本。"
            : "OrgUnits and user attribution are the cost axis, separate from Projects. Attribution is effective-dated and written into usage facts without rewriting history."
        }
        actions={
          <Space wrap>
            <Button onClick={() => setUnitOpen(true)}>
              {zh ? "新建组织单元" : "New org unit"}
            </Button>
            <Button type="primary" onClick={() => setUserOpen(true)}>
              {zh ? "新建归属用户" : "New attribution user"}
            </Button>
          </Space>
        }
      />

      <div className="v2-panel" style={{ padding: 0 }}>
        <div style={{ padding: "16px 19px" }}>
          <h3 style={{ margin: 0 }}>{zh ? "组织单元" : "Org units"}</h3>
        </div>
        <ServerDataTable<OrgUnit>
          rowKey="id"
          data={units.data}
          loading={units.isLoading}
          error={units.isError ? units.error : undefined}
          onRetry={() => void units.refetch()}
          pagination={false}
          emptyText={zh ? "暂无组织单元" : "No org units"}
          columns={[
            { title: zh ? "名称" : "Name", dataIndex: "name", key: "name" },
            { title: zh ? "编码" : "Code", dataIndex: "code", key: "code" },
            { title: "Path", dataIndex: "path", key: "path" },
            {
              title: zh ? "状态" : "Status",
              dataIndex: "status",
              key: "status",
              render: (value: string) => (
                <Tag color={value === "active" ? "green" : "default"}>
                  {value}
                </Tag>
              ),
            },
          ]}
        />
      </div>

      <div className="v2-panel" style={{ padding: 0, marginTop: 16 }}>
        <div style={{ padding: "16px 19px" }}>
          <h3 style={{ margin: 0 }}>{zh ? "归属用户" : "Attribution users"}</h3>
        </div>
        <ServerDataTable<OrganizationUser>
          rowKey="id"
          data={users.data}
          loading={users.isLoading}
          error={users.isError ? users.error : undefined}
          onRetry={() => void users.refetch()}
          pagination={false}
          emptyText={zh ? "暂无归属用户" : "No attribution users"}
          columns={[
            {
              title: zh ? "用户" : "User",
              dataIndex: "displayName",
              key: "displayName",
            },
            { title: "Email", dataIndex: "email", key: "email" },
            {
              title: zh ? "组织单元" : "Org unit",
              dataIndex: "orgUnitName",
              key: "orgUnitName",
              render: (value?: string, row?: OrganizationUser) =>
                value || row?.orgUnitId || "—",
            },
            {
              title: "Path",
              dataIndex: "orgPath",
              key: "orgPath",
              render: (value?: string) => value || "—",
            },
            {
              title: zh ? "生效开始" : "Effective from",
              dataIndex: "validFrom",
              key: "validFrom",
              render: (value?: string) => timeText(value),
            },
            {
              title: zh ? "操作" : "Actions",
              key: "actions",
              render: (_: unknown, row: OrganizationUser) => (
                <Button
                  size="small"
                  onClick={() => {
                    setAssignTarget(row);
                    assignForm.setFieldsValue({ orgUnitId: row.orgUnitId });
                  }}
                >
                  {zh ? "调整归属" : "Assign"}
                </Button>
              ),
            },
          ]}
        />
        <Typography.Paragraph
          type="secondary"
          style={{ padding: "0 19px 16px", margin: 0 }}
        >
          {zh
            ? "User/OrgUnit 预算仅在请求携带签名 X-LiteAIG-User-Context 时执行；普通 API Key 归属仍为 key_bound。"
            : "User/OrgUnit budgets only run for a signed X-LiteAIG-User-Context; plain API keys remain key_bound."}
        </Typography.Paragraph>
      </div>

      <FormDrawer<OrgUnitInput>
        open={unitOpen}
        title={zh ? "新建组织单元" : "New org unit"}
        form={unitForm}
        submitting={createUnit.isPending}
        submitText={zh ? "创建" : "Create"}
        cancelText={zh ? "取消" : "Cancel"}
        onClose={() => setUnitOpen(false)}
        onSubmit={(values) => createUnit.mutate(values)}
      >
        <Form.Item
          name="name"
          label={zh ? "名称" : "Name"}
          rules={[{ required: true }]}
        >
          <Input autoFocus />
        </Form.Item>
        <Form.Item name="code" label={zh ? "编码" : "Code"}>
          <Input />
        </Form.Item>
        <Form.Item name="parentId" label={zh ? "上级单元" : "Parent unit"}>
          <Select allowClear options={unitOptions} />
        </Form.Item>
      </FormDrawer>

      <FormDrawer<UserInput>
        open={userOpen}
        title={zh ? "新建归属用户" : "New attribution user"}
        form={userForm}
        submitting={createUser.isPending}
        submitText={zh ? "创建" : "Create"}
        cancelText={zh ? "取消" : "Cancel"}
        onClose={() => setUserOpen(false)}
        onSubmit={(values) => createUser.mutate(values)}
      >
        <Form.Item
          name="displayName"
          label={zh ? "显示名称" : "Display name"}
          rules={[{ required: true }]}
        >
          <Input autoFocus />
        </Form.Item>
        <Form.Item name="email" label={i18n.t("fields.email")}>
          <Input type="email" />
        </Form.Item>
      </FormDrawer>

      <FormDrawer<AssignmentInput>
        open={assignTarget !== null}
        title={
          zh
            ? `调整归属 · ${assignTarget?.displayName ?? ""}`
            : `Assign · ${assignTarget?.displayName ?? ""}`
        }
        form={assignForm}
        submitting={assignUser.isPending}
        submitText={zh ? "保存" : "Save"}
        cancelText={zh ? "取消" : "Cancel"}
        onClose={() => setAssignTarget(null)}
        onSubmit={(values) => assignUser.mutate(values)}
      >
        <Form.Item
          name="orgUnitId"
          label={zh ? "组织单元" : "Org unit"}
          rules={[{ required: true }]}
        >
          <Select options={unitOptions} />
        </Form.Item>
        <Typography.Text type="secondary">
          {zh
            ? "保存后会关闭上一条有效归属，并立即对新请求生效。"
            : "Saving closes the previous effective assignment and applies to new requests immediately."}
        </Typography.Text>
      </FormDrawer>
    </section>
  );
}

export default OrganizationPage;
