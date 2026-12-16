import { useEffect } from "react";
import {
  Alert,
  Button,
  Form,
  Input,
  InputNumber,
  message,
  Select,
  Space,
  Tag,
} from "antd";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, APIError } from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";

type SystemConfig = {
  tenant_defaults?: {
    allowed_data_regions?: string[];
    residency_enforcement?: string;
  };
  file_mapping_retention_days?: number;
};
type SystemConfigForm = {
  retentionDays: number;
  residency: string;
  regions: string[];
  password: string;
};

export function SystemConfigPage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const [form] = Form.useForm<SystemConfigForm>();
  const config = useQuery({
    queryKey: ["v2", "system-config"],
    queryFn: () => api<SystemConfig>("/api/admin/system/config"),
  });
  useEffect(() => {
    if (!config.data) return;
    form.setFieldsValue({
      retentionDays: config.data.file_mapping_retention_days ?? 30,
      residency:
        config.data.tenant_defaults?.residency_enforcement ?? "advisory",
      regions: config.data.tenant_defaults?.allowed_data_regions ?? [],
      password: "",
    });
  }, [config.data, form]);
  const save = useMutation({
    mutationFn: (values: SystemConfigForm) =>
      api<SystemConfig>("/api/admin/system/config", {
        method: "PUT",
        headers: { "X-Reauth-Token": values.password },
        body: JSON.stringify({
          file_mapping_retention_days: values.retentionDays,
          tenant_defaults: {
            residency_enforcement: values.residency,
            allowed_data_regions: values.regions,
          },
        }),
      }),
    onSuccess: () => {
      form.setFieldValue("password", "");
      void config.refetch();
      message.success(zh ? "系统配置已保存" : "System config saved");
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
        title={zh ? "系统配置" : "System config"}
        description={
          zh
            ? "系统级租户默认值与文件映射保留策略。写入需要当前管理员密码进行二次认证。"
            : "System-wide tenant defaults and file-mapping retention. Writes require step-up re-authentication with the current password."
        }
      />
      {config.isError ? (
        <Alert
          type="error"
          showIcon
          message={zh ? "无法读取系统配置" : "Unable to load system config"}
          action={
            <Button size="small" onClick={() => void config.refetch()}>
              {zh ? "重试" : "Retry"}
            </Button>
          }
        />
      ) : null}
      <div className="v2-panel" style={{ marginTop: 16 }}>
        <Form<SystemConfigForm>
          form={form}
          layout="vertical"
          onFinish={(values) => save.mutate(values)}
        >
          <Form.Item
            name="retentionDays"
            label={zh ? "文件映射保留天数" : "File mapping retention days"}
            rules={[{ required: true, type: "number", min: 0, max: 3650 }]}
          >
            <InputNumber min={0} max={3650} style={{ width: 220 }} />
          </Form.Item>
          <Form.Item
            name="residency"
            label={zh ? "默认数据驻留策略" : "Default residency enforcement"}
          >
            <Select
              style={{ width: 220 }}
              options={[
                { value: "advisory", label: zh ? "提示" : "Advisory" },
                { value: "strict", label: zh ? "严格" : "Strict" },
                { value: "", label: zh ? "未设置" : "Unset" },
              ]}
            />
          </Form.Item>
          <Form.Item
            name="regions"
            label={zh ? "租户允许的数据区域" : "Allowed tenant data regions"}
          >
            <Select
              mode="tags"
              placeholder={zh ? "us-east-1, eu-west-1" : "us-east-1, eu-west-1"}
            />
          </Form.Item>
          <Form.Item
            name="password"
            label={
              zh
                ? "当前密码（二次认证）"
                : "Current password (re-authentication)"
            }
            rules={[{ required: true }]}
          >
            <Input.Password autoComplete="current-password" />
          </Form.Item>
          <Space>
            <Button type="primary" htmlType="submit" loading={save.isPending}>
              {zh ? "保存" : "Save"}
            </Button>
            <Tag>system_admin</Tag>
          </Space>
        </Form>
      </div>
    </section>
  );
}

export default SystemConfigPage;
