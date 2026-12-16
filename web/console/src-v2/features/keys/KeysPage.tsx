import { useState } from "react";
import {
  Alert,
  Button,
  Form,
  Input,
  message,
  Modal,
  Select,
  Space,
  Tag,
  Typography,
} from "antd";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { APIError, api, type RuntimeResources } from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";
import { ServerDataTable } from "../../components/tables/ServerDataTable";
import { FormDrawer } from "../../components/feedback/FormDrawer";
import type { ColumnsType } from "antd/es/table";

type Project = { id: string; name: string };
type KeyRow = {
  id: string;
  name: string;
  projectId?: string;
  fingerprint: string;
  status: string;
  createdAt?: string;
  revealable?: boolean;
};
type KeyInput = {
  name: string;
  projectId: string;
  modelAllowlist?: string[];
  ipAllowlist?: string[];
};
type LogicalModel = { alias?: string; id: string };

export function KeysPage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const [form] = Form.useForm<KeyInput>();
  const [open, setOpen] = useState(false);
  const [secret, setSecret] = useState<string>();
  const [revokeTarget, setRevokeTarget] = useState<string>();
  const [reauth, setReauth] = useState("");

  const keys = useQuery({
    queryKey: ["v2", "keys"],
    queryFn: () => api<KeyRow[]>("/api/admin/keys"),
  });
  const projects = useQuery({
    queryKey: ["v2", "projects"],
    queryFn: () => api<Project[]>("/api/admin/projects"),
  });
  const runtime = useQuery({
    queryKey: ["v2", "runtime"],
    queryFn: () => api<RuntimeResources>("/api/admin/runtime"),
  });
  const models = (runtime.data?.logicalModels ?? []) as LogicalModel[];

  const errorText = (error: unknown) =>
    error instanceof APIError
      ? error.code
      : zh
        ? "操作失败"
        : "Operation failed";

  const create = useMutation({
    mutationFn: (values: KeyInput) =>
      api<{ Key: string }>("/api/admin/keys", {
        method: "POST",
        body: JSON.stringify({
          Name: values.name,
          ProjectID: values.projectId,
          ModelAllowlist: values.modelAllowlist ?? [],
          IPAllowlist: values.ipAllowlist ?? [],
        }),
      }),
    onSuccess: (result) => {
      setOpen(false);
      form.resetFields();
      setSecret(result.Key);
      void keys.refetch();
      message.success(zh ? "密钥已创建" : "Key created");
    },
    onError: (error) => message.error(errorText(error)),
  });

  const reveal = useMutation({
    mutationFn: (id: string) =>
      api<{ key: string }>(`/api/admin/keys/${encodeURIComponent(id)}`),
    onSuccess: (result) => setSecret(result.key),
    onError: (error) => message.error(errorText(error)),
  });

  const revoke = useMutation({
    mutationFn: (input: { id: string; password: string }) =>
      api(`/api/admin/keys/${encodeURIComponent(input.id)}/revoke`, {
        method: "POST",
        headers: { "X-Reauth-Token": input.password },
      }),
    onSuccess: () => {
      setRevokeTarget(undefined);
      setReauth("");
      void keys.refetch();
      message.success(zh ? "密钥已吊销" : "Key revoked");
    },
    onError: (error) => message.error(errorText(error)),
  });

  const columns: ColumnsType<KeyRow> = [
    { title: zh ? "名称" : "Name", dataIndex: "name", key: "name" },
    {
      title: zh ? "项目" : "Project",
      dataIndex: "projectId",
      key: "projectId",
      render: (value?: string) =>
        projects.data?.find((project) => project.id === value)?.name ||
        value ||
        "—",
    },
    {
      title: "Fingerprint",
      dataIndex: "fingerprint",
      key: "fingerprint",
      render: (value: string) => (
        <Typography.Text code>{value}</Typography.Text>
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
      render: (value?: string) =>
        value ? new Date(value).toLocaleString() : "—",
    },
    {
      title: zh ? "操作" : "Actions",
      key: "actions",
      render: (_, row) => (
        <Space>
          <Button
            size="small"
            disabled={!row.revealable}
            loading={reveal.isPending}
            onClick={() => reveal.mutate(row.id)}
          >
            {zh ? "查看" : "View"}
          </Button>
          {row.status === "active" ? (
            <Button size="small" danger onClick={() => setRevokeTarget(row.id)}>
              {zh ? "吊销" : "Revoke"}
            </Button>
          ) : null}
        </Space>
      ),
    },
  ];

  return (
    <section>
      <PageHeader
        title={zh ? "虚拟密钥" : "API keys"}
        description={
          zh
            ? "密钥绑定项目，模型允许列表只能在授权范围内选择。"
            : "Keys bind to projects; model allowlists must stay within granted scope."
        }
        actions={
          <Button type="primary" onClick={() => setOpen(true)}>
            {zh ? "创建密钥" : "Create key"}
          </Button>
        }
      />
      {secret ? (
        <Alert
          style={{ marginBottom: 16 }}
          type="warning"
          showIcon
          message={
            zh
              ? "请立即保存密钥，关闭后不再展示"
              : "Copy the key now; it is shown once"
          }
          description={
            <Typography.Paragraph
              copyable={{ text: secret }}
              style={{ margin: 0 }}
            >
              {secret}
            </Typography.Paragraph>
          }
          closable
          onClose={() => setSecret(undefined)}
        />
      ) : null}
      <div className="v2-panel" style={{ padding: 0 }}>
        <ServerDataTable
          rowKey="id"
          columns={columns}
          data={keys.data}
          loading={keys.isLoading}
          error={keys.isError ? keys.error : undefined}
          onRetry={() => void keys.refetch()}
          emptyText={zh ? "暂无密钥" : "No API keys"}
        />
      </div>
      <div className="v2-panel" style={{ marginTop: 16 }}>
        <p style={{ margin: 0, color: "var(--v2-muted)" }}>
          {zh
            ? "Project Membership / Model Grant 后端契约仍在核验；当前允许列表以后端实际授权为准。"
            : "Project membership and model-grant contracts are still under verification; the backend remains authoritative for effective allowlists."}
        </p>
      </div>

      <FormDrawer<KeyInput>
        open={open}
        title={zh ? "创建虚拟密钥" : "Create API key"}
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
          name="projectId"
          label={zh ? "项目" : "Project"}
          rules={[{ required: true }]}
        >
          <Select
            options={(projects.data ?? []).map((project) => ({
              value: project.id,
              label: project.name || project.id,
            }))}
          />
        </Form.Item>
        <Form.Item
          name="modelAllowlist"
          label={zh ? "模型允许列表" : "Model allowlist"}
        >
          <Select
            mode="tags"
            options={models.map((model) => ({
              value: model.alias ?? model.id,
              label: model.alias ?? model.id,
            }))}
          />
        </Form.Item>
        <Form.Item name="ipAllowlist" label={i18n.t("fields.ipAllowlist")}>
          <Select mode="tags" />
        </Form.Item>
      </FormDrawer>

      <Modal
        title={zh ? "吊销密钥" : "Revoke key"}
        open={Boolean(revokeTarget)}
        confirmLoading={revoke.isPending}
        okButtonProps={{ disabled: !reauth }}
        onCancel={() => {
          setRevokeTarget(undefined);
          setReauth("");
        }}
        onOk={() => {
          if (!revokeTarget || !reauth) return;
          revoke.mutate({ id: revokeTarget, password: reauth });
        }}
      >
        <Input.Password
          autoComplete="current-password"
          placeholder={
            zh
              ? "输入当前密码重新认证"
              : "Re-authenticate with current password"
          }
          value={reauth}
          onChange={(event) => setReauth(event.target.value)}
        />
      </Modal>
    </section>
  );
}

export default KeysPage;
