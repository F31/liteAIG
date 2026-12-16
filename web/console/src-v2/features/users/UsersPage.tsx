import { useState } from "react";
import {
  Button,
  Form,
  Input,
  message,
  Modal,
  Popconfirm,
  Select,
  Space,
  Tag,
} from "antd";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, APIError } from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";
import { ServerDataTable } from "../../components/tables/ServerDataTable";
import { FormDrawer } from "../../components/feedback/FormDrawer";
import type { ColumnsType } from "antd/es/table";

type LocalUser = {
  id: string;
  username: string;
  role: string;
  status: string;
  email?: string;
  createdAt: string;
  isSelf: boolean;
};
type CreateInput = {
  username: string;
  password: string;
  role: string;
  email?: string;
};
type ResetInput = { password: string };
const ROLES = ["tenant_admin", "tenant_operator", "viewer"];

export function UsersPage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const [createOpen, setCreateOpen] = useState(false);
  const [resetTarget, setResetTarget] = useState<LocalUser>();
  const [createForm] = Form.useForm<CreateInput>();
  const [resetForm] = Form.useForm<ResetInput>();
  const users = useQuery({
    queryKey: ["v2", "users"],
    queryFn: () => api<LocalUser[]>("/api/admin/users"),
  });
  const failure = (error: unknown) =>
    message.error(
      error instanceof APIError
        ? error.code
        : zh
          ? "操作失败"
          : "Operation failed",
    );
  const refresh = () => void users.refetch();
  const create = useMutation({
    mutationFn: (values: CreateInput) =>
      api<LocalUser>("/api/admin/users", {
        method: "POST",
        body: JSON.stringify(values),
      }),
    onSuccess: () => {
      setCreateOpen(false);
      createForm.resetFields();
      refresh();
      message.success(zh ? "用户已创建" : "User created");
    },
    onError: failure,
  });
  const changeRole = useMutation({
    mutationFn: (input: { id: string; role: string }) =>
      api(`/api/admin/users/${encodeURIComponent(input.id)}/role`, {
        method: "PATCH",
        body: JSON.stringify({ role: input.role }),
      }),
    onSuccess: () => {
      refresh();
      message.success(zh ? "角色已更新" : "Role updated");
    },
    onError: failure,
  });
  const changeStatus = useMutation({
    mutationFn: (input: { id: string; status: string }) =>
      api(`/api/admin/users/${encodeURIComponent(input.id)}/status`, {
        method: "POST",
        body: JSON.stringify({ status: input.status }),
      }),
    onSuccess: () => {
      refresh();
      message.success(zh ? "状态已更新" : "Status updated");
    },
    onError: failure,
  });
  const resetPassword = useMutation({
    mutationFn: (input: { id: string; password: string }) =>
      api(`/api/admin/users/${encodeURIComponent(input.id)}/reset-password`, {
        method: "POST",
        body: JSON.stringify({ password: input.password }),
      }),
    onSuccess: () => {
      setResetTarget(undefined);
      resetForm.resetFields();
      message.success(zh ? "密码已重置" : "Password reset");
    },
    onError: failure,
  });
  const remove = useMutation({
    mutationFn: (id: string) =>
      api(`/api/admin/users/${encodeURIComponent(id)}`, { method: "DELETE" }),
    onSuccess: () => {
      refresh();
      message.success(zh ? "用户已删除" : "User deleted");
    },
    onError: failure,
  });

  const columns: ColumnsType<LocalUser> = [
    {
      title: zh ? "用户名" : "Username",
      dataIndex: "username",
      key: "username",
    },
    {
      title: "Email",
      dataIndex: "email",
      key: "email",
      render: (value?: string) => value || "—",
    },
    {
      title: zh ? "角色" : "Role",
      dataIndex: "role",
      key: "role",
      render: (value: string, row) =>
        row.isSelf ? (
          <Tag color="gold">{value}</Tag>
        ) : (
          <Select
            size="small"
            value={value}
            style={{ width: 150 }}
            options={ROLES.map((role) => ({ value: role, label: role }))}
            onChange={(role) => changeRole.mutate({ id: row.id, role })}
          />
        ),
    },
    {
      title: zh ? "状态" : "Status",
      dataIndex: "status",
      key: "status",
      render: (value: string) => (
        <Tag color={value === "active" ? "green" : "default"}>{value}</Tag>
      ),
    },
    {
      title: zh ? "创建时间" : "Created",
      dataIndex: "createdAt",
      key: "createdAt",
      render: (value: string) =>
        value ? new Date(value).toLocaleString() : "—",
    },
    {
      title: zh ? "操作" : "Actions",
      key: "actions",
      render: (_, row) =>
        row.isSelf ? (
          <Tag>{zh ? "当前用户" : "You"}</Tag>
        ) : (
          <Space wrap>
            <Button
              size="small"
              onClick={() =>
                changeStatus.mutate({
                  id: row.id,
                  status: row.status === "active" ? "disabled" : "active",
                })
              }
            >
              {row.status === "active"
                ? zh
                  ? "禁用"
                  : "Disable"
                : zh
                  ? "启用"
                  : "Enable"}
            </Button>
            <Button size="small" onClick={() => setResetTarget(row)}>
              {zh ? "重置密码" : "Reset password"}
            </Button>
            <Popconfirm
              title={zh ? "确认删除该用户？" : "Delete this user?"}
              onConfirm={() => remove.mutate(row.id)}
            >
              <Button size="small" danger>
                {zh ? "删除" : "Delete"}
              </Button>
            </Popconfirm>
          </Space>
        ),
    },
  ];

  return (
    <section>
      <PageHeader
        title={zh ? "部门与用户" : "Departments & users"}
        description={
          zh
            ? "本地用户、租户角色和账号状态；项目成员/部门树等待组织契约补齐。"
            : "Local users, tenant roles and account status; project membership and org tree await contracts."
        }
        actions={
          <Button type="primary" onClick={() => setCreateOpen(true)}>
            {zh ? "创建用户" : "Create user"}
          </Button>
        }
      />
      <div className="v2-panel" style={{ padding: 0 }}>
        <ServerDataTable<LocalUser>
          rowKey="id"
          data={users.data}
          loading={users.isLoading}
          error={users.isError ? users.error : undefined}
          onRetry={() => void users.refetch()}
          pagination={false}
          emptyText={zh ? "暂无用户" : "No users"}
          columns={columns}
        />
      </div>
      <div className="v2-panel" style={{ marginTop: 16 }}>
        <p style={{ margin: 0, color: "var(--v2-muted)" }}>
          {zh
            ? "当前接入的是租户本地用户 API；部门、项目成员和项目角色需要 Organization/Project Membership 后端契约。"
            : "This page uses the tenant local-user API. Departments, project members and project roles require the organization/project-membership contracts."}
        </p>
      </div>

      <FormDrawer<CreateInput>
        open={createOpen}
        title={zh ? "创建用户" : "Create user"}
        form={createForm}
        submitting={create.isPending}
        submitText={zh ? "创建" : "Create"}
        cancelText={zh ? "取消" : "Cancel"}
        onClose={() => setCreateOpen(false)}
        onSubmit={(values) => create.mutate(values)}
      >
        <Form.Item
          name="username"
          label={zh ? "用户名" : "Username"}
          rules={[{ required: true }]}
        >
          <Input autoFocus />
        </Form.Item>
        <Form.Item
          name="password"
          label={zh ? "初始密码" : "Initial password"}
          rules={[{ required: true, min: 8 }]}
        >
          <Input.Password autoComplete="new-password" />
        </Form.Item>
        <Form.Item
          name="role"
          label={zh ? "角色" : "Role"}
          initialValue="viewer"
        >
          <Select
            options={ROLES.map((role) => ({ value: role, label: role }))}
          />
        </Form.Item>
        <Form.Item name="email" label={i18n.t("fields.email")}>
          <Input type="email" />
        </Form.Item>
      </FormDrawer>

      <Modal
        open={Boolean(resetTarget)}
        title={
          zh
            ? `重置密码 · ${resetTarget?.username ?? ""}`
            : `Reset password · ${resetTarget?.username ?? ""}`
        }
        confirmLoading={resetPassword.isPending}
        okButtonProps={{ disabled: !resetForm.getFieldValue("password") }}
        onCancel={() => {
          setResetTarget(undefined);
          resetForm.resetFields();
        }}
        onOk={() => resetForm.submit()}
      >
        <Form<ResetInput>
          form={resetForm}
          onFinish={(values) => {
            if (!resetTarget) return;
            resetPassword.mutate({
              id: resetTarget.id,
              password: values.password,
            });
          }}
        >
          <Form.Item
            name="password"
            label={zh ? "新密码" : "New password"}
            rules={[{ required: true, min: 8 }]}
          >
            <Input.Password autoComplete="new-password" />
          </Form.Item>
        </Form>
      </Modal>
    </section>
  );
}

export default UsersPage;
