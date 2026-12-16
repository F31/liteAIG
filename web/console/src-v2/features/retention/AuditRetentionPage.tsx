import { useEffect } from "react";
import {
  Alert,
  Button,
  Form,
  InputNumber,
  message,
  Tag,
  Typography,
} from "antd";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, APIError } from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";

type Retention = {
  tenantId: string;
  retentionDays: number;
  updatedBy?: string;
  updatedAt?: string;
};

export function AuditRetentionPage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const [form] = Form.useForm<{ retentionDays: number }>();
  const retention = useQuery({
    queryKey: ["v2", "audit-retention"],
    queryFn: () => api<Retention>("/api/admin/audit/retention"),
    retry: false,
  });
  useEffect(() => {
    if (retention.data)
      form.setFieldValue("retentionDays", retention.data.retentionDays);
  }, [form, retention.data]);
  const save = useMutation({
    mutationFn: (values: { retentionDays: number }) =>
      api<Retention>("/api/admin/audit/retention", {
        method: "PUT",
        body: JSON.stringify(values),
      }),
    onSuccess: () => {
      void retention.refetch();
      message.success(zh ? "审计保留策略已保存" : "Audit retention saved");
    },
    onError: (error) =>
      message.error(
        error instanceof APIError
          ? error.code
          : zh
            ? "保存失败"
            : "Save failed",
      ),
  });

  return (
    <section>
      <PageHeader
        title={zh ? "审计保留策略" : "Audit retention"}
        description={
          zh
            ? "配置审计日志保留窗口。Advanced Retention 仅 Enterprise Profile 提供；缩短窗口可能影响后续合规取证。"
            : "Configure the audit-log retention window. Advanced Retention is Enterprise-only; shortening it may affect later compliance evidence."
        }
      />
      {retention.isError ? (
        <Alert
          type="error"
          showIcon
          message={
            zh
              ? "当前 Profile 不支持高级审计保留"
              : "Advanced audit retention is unavailable"
          }
          action={
            <Button size="small" onClick={() => void retention.refetch()}>
              {zh ? "重试" : "Retry"}
            </Button>
          }
        />
      ) : null}
      <div className="v2-panel" style={{ marginTop: 16 }}>
        <Form
          form={form}
          layout="inline"
          onFinish={(values) => save.mutate(values)}
        >
          <Form.Item
            name="retentionDays"
            label={zh ? "保留天数" : "Retention days"}
            rules={[{ required: true, type: "number", min: 0, max: 3650 }]}
          >
            <InputNumber min={0} max={3650} />
          </Form.Item>
          <Form.Item>
            <Button type="primary" htmlType="submit" loading={save.isPending}>
              {zh ? "保存" : "Save"}
            </Button>
          </Form.Item>
        </Form>
        <Typography.Paragraph
          type="secondary"
          style={{ marginTop: 16, marginBottom: 0 }}
        >
          {zh ? "最近更新" : "Last updated"}:{" "}
          {retention.data?.updatedAt
            ? new Date(retention.data.updatedAt).toLocaleString()
            : "—"}{" "}
          {retention.data?.updatedBy ? (
            <Tag>{retention.data.updatedBy}</Tag>
          ) : null}
        </Typography.Paragraph>
      </div>
    </section>
  );
}

export default AuditRetentionPage;
