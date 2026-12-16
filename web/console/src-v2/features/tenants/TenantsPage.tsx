import { useState } from "react";
import { Button, Form, Input, message, Select, Space, Tag } from "antd";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, type APIError } from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";
import { ServerDataTable } from "../../components/tables/ServerDataTable";
import { FormDrawer } from "../../components/feedback/FormDrawer";

type Tenant = {
  id: string;
  publicRef: string;
  name: string;
  status: string;
  settlementCurrency: string;
  defaultProjectId?: string;
  createdAt: string;
};
type TenantInput = {
  publicRef: string;
  name: string;
  settlementCurrency: string;
  defaultProjectName: string;
  residencyEnforcement: "advisory" | "strict";
  allowedDataRegions: string[];
};

export function TenantsPage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const [open, setOpen] = useState(false);
  const [form] = Form.useForm<TenantInput>();
  const tenants = useQuery({
    queryKey: ["v2", "tenants"],
    queryFn: () => api<Tenant[]>("/api/admin/tenants"),
  });
  const failure = (error: unknown) =>
    message.error(
      error && typeof error === "object" && "code" in error
        ? String((error as APIError).code)
        : zh
          ? "操作失败"
          : "Operation failed",
    );
  const create = useMutation({
    mutationFn: (values: TenantInput) =>
      api<Tenant>("/api/admin/tenants", {
        method: "POST",
        body: JSON.stringify(values),
      }),
    onSuccess: () => {
      setOpen(false);
      form.resetFields();
      void tenants.refetch();
      message.success(zh ? "租户已创建" : "Tenant created");
    },
    onError: failure,
  });
  const status = useMutation({
    mutationFn: ({ id, value }: { id: string; value: string }) =>
      api(`/api/admin/tenants/${encodeURIComponent(id)}/status`, {
        method: "PATCH",
        body: JSON.stringify({ status: value }),
      }),
    onSuccess: () => {
      void tenants.refetch();
      message.success(zh ? "租户状态已更新" : "Tenant updated");
    },
    onError: failure,
  });

  return (
    <section>
      <PageHeader
        title={zh ? "租户管理" : "Tenants"}
        description={
          zh
            ? "平台级租户、结算币种和默认项目。仅具备系统管理员权限时可用。"
            : "Platform tenants, settlement currency and default projects. Requires system-admin scope."
        }
        actions={
          <Button type="primary" onClick={() => setOpen(true)}>
            {zh ? "创建租户" : "Create tenant"}
          </Button>
        }
      />
      <div className="v2-panel" style={{ padding: 0 }}>
        <ServerDataTable<Tenant>
          rowKey="id"
          data={tenants.data}
          loading={tenants.isLoading}
          error={tenants.isError ? tenants.error : undefined}
          onRetry={() => void tenants.refetch()}
          emptyText={
            zh
              ? "暂无租户或当前账号无权访问"
              : "No tenants or insufficient permission"
          }
          columns={[
            { title: zh ? "名称" : "Name", dataIndex: "name", key: "name" },
            { title: "Public ref", dataIndex: "publicRef", key: "publicRef" },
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
            {
              title: zh ? "结算币种" : "Settlement currency",
              dataIndex: "settlementCurrency",
              key: "settlementCurrency",
              render: (value: string) => value || "—",
            },
            {
              title: zh ? "默认项目" : "Default project",
              dataIndex: "defaultProjectId",
              key: "defaultProjectId",
              render: (value?: string) => value || "—",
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
              render: (_, row) => (
                <Space>
                  <Button
                    size="small"
                    onClick={() =>
                      status.mutate({
                        id: row.id,
                        value: row.status === "active" ? "suspended" : "active",
                      })
                    }
                  >
                    {row.status === "active"
                      ? zh
                        ? "暂停"
                        : "Suspend"
                      : zh
                        ? "启用"
                        : "Activate"}
                  </Button>
                </Space>
              ),
            },
          ]}
        />
      </div>
      <div className="v2-panel" style={{ marginTop: 16 }}>
        <p style={{ margin: 0, color: "var(--v2-muted)" }}>
          {zh
            ? "共享供应商和跨租户资源仍缺少独立平台契约；当前页面不伪造共享资源。"
            : "Shared providers and cross-tenant resources still need a platform contract; this page does not fake shared resources."}
        </p>
      </div>

      <FormDrawer<TenantInput>
        open={open}
        title={zh ? "创建租户" : "Create tenant"}
        form={form}
        submitting={create.isPending}
        submitText={zh ? "创建" : "Create"}
        cancelText={zh ? "取消" : "Cancel"}
        onClose={() => setOpen(false)}
        onSubmit={(values) => create.mutate(values)}
      >
        <Form.Item
          name="name"
          label={zh ? "名称" : "Name"}
          rules={[{ required: true }]}
        >
          <Input autoFocus />
        </Form.Item>
        <Form.Item
          name="publicRef"
          label={i18n.t("fields.publicRef")}
          rules={[{ required: true }]}
        >
          <Input />
        </Form.Item>
        <Form.Item
          name="defaultProjectName"
          label={zh ? "默认项目名称" : "Default project name"}
          rules={[{ required: true }]}
        >
          <Input />
        </Form.Item>
        <Form.Item
          name="settlementCurrency"
          label={zh ? "结算币种" : "Settlement currency"}
          initialValue="USD"
        >
          <Select
            options={["USD", "CNY", "EUR", "JPY", "GBP"].map((value) => ({
              value,
              label: value,
            }))}
          />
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
    </section>
  );
}

export default TenantsPage;
