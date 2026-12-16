import { useEffect, useMemo, useState } from "react";
import {
  Alert,
  Button,
  Form,
  Input,
  InputNumber,
  message,
  Select,
  Space,
  Switch,
  Tag,
  Typography,
} from "antd";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  api,
  APIError,
  type AlertView,
  type NotificationSettingsView,
  type RuleView,
} from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";
import { ServerDataTable } from "../../components/tables/ServerDataTable";
import { FormDrawer } from "../../components/feedback/FormDrawer";

const severityColor: Record<string, string> = {
  low: "blue",
  medium: "orange",
  high: "red",
  critical: "magenta",
};

export function AlertsPage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const [status, setStatus] = useState<string>();
  const [severity, setSeverity] = useState<string>();
  const [ruleOpen, setRuleOpen] = useState(false);
  const [ruleForm] = Form.useForm<RuleView>();
  const [notifyForm] = Form.useForm<NotificationSettingsView>();
  const alerts = useQuery({
    queryKey: ["v2", "alerts"],
    queryFn: () => api<AlertView[]>("/api/admin/alerts"),
  });
  const rules = useQuery({
    queryKey: ["v2", "alert-rules"],
    queryFn: () => api<RuleView[]>("/api/admin/alerts/rules"),
  });
  const notifications = useQuery({
    queryKey: ["v2", "alert-notifications"],
    queryFn: () =>
      api<NotificationSettingsView>("/api/admin/alerts/notifications"),
  });

  useEffect(() => {
    if (notifications.data) notifyForm.setFieldsValue(notifications.data);
  }, [notifications.data, notifyForm]);

  const errorText = (error: unknown) =>
    error instanceof APIError
      ? error.code
      : zh
        ? "操作失败"
        : "Operation failed";
  const action = useMutation({
    mutationFn: ({ id, action }: { id: string; action: string }) =>
      api(`/api/admin/alerts/${encodeURIComponent(id)}/action`, {
        method: "POST",
        body: JSON.stringify({ action }),
      }),
    onSuccess: () => {
      void alerts.refetch();
      message.success(zh ? "告警状态已更新" : "Alert updated");
    },
    onError: (error) => message.error(errorText(error)),
  });
  const createRule = useMutation({
    mutationFn: (rule: RuleView) =>
      api<RuleView>("/api/admin/alerts/rules", {
        method: "POST",
        body: JSON.stringify({ ...rule, enabled: true }),
      }),
    onSuccess: () => {
      setRuleOpen(false);
      ruleForm.resetFields();
      void rules.refetch();
      message.success(zh ? "规则已创建" : "Rule created");
    },
    onError: (error) => message.error(errorText(error)),
  });
  const importDefaults = useMutation({
    mutationFn: () =>
      api<RuleView[]>("/api/admin/alerts/rules/import-defaults", {
        method: "POST",
      }),
    onSuccess: () => {
      void rules.refetch();
      message.success(zh ? "默认规则已导入" : "Default rules imported");
    },
    onError: (error) => message.error(errorText(error)),
  });
  const saveNotifications = useMutation({
    mutationFn: (values: NotificationSettingsView) =>
      api<NotificationSettingsView>("/api/admin/alerts/notifications", {
        method: "PUT",
        body: JSON.stringify(values),
      }),
    onSuccess: () => {
      void notifications.refetch();
      message.success(zh ? "通知设置已保存" : "Notification settings saved");
    },
    onError: (error) => message.error(errorText(error)),
  });
  const deleteNotifications = useMutation({
    mutationFn: () =>
      api("/api/admin/alerts/notifications", { method: "DELETE" }),
    onSuccess: () => {
      void notifications.refetch();
      notifyForm.resetFields();
      message.success(zh ? "通知设置已删除" : "Notification settings removed");
    },
    onError: (error) => message.error(errorText(error)),
  });

  const filtered = useMemo(
    () =>
      (alerts.data ?? []).filter(
        (row) =>
          (!status || row.status === status) &&
          (!severity || row.severity === severity),
      ),
    [alerts.data, severity, status],
  );
  const statusOptions = Array.from(
    new Set((alerts.data ?? []).map((row) => row.status)),
  );
  const severityOptions = Array.from(
    new Set((alerts.data ?? []).map((row) => row.severity)),
  );

  return (
    <section>
      <PageHeader
        title={zh ? "告警中心" : "Alerts"}
        description={
          zh
            ? "告警收件箱、规则、通知设置和确认/解决动作。"
            : "Alert inbox, rules, notifications, acknowledge and resolve."
        }
        actions={
          <Space>
            <Button
              loading={importDefaults.isPending}
              onClick={() => importDefaults.mutate()}
            >
              {zh ? "导入默认规则" : "Import defaults"}
            </Button>
            <Button type="primary" onClick={() => setRuleOpen(true)}>
              {zh ? "新建规则" : "New rule"}
            </Button>
          </Space>
        }
      />
      <div className="v2-panel" style={{ marginBottom: 16 }}>
        <Space wrap>
          <Select
            allowClear
            placeholder={zh ? "状态" : "Status"}
            value={status}
            onChange={setStatus}
            options={statusOptions.map((value) => ({ value, label: value }))}
            style={{ width: 160 }}
          />
          <Select
            allowClear
            placeholder={zh ? "严重度" : "Severity"}
            value={severity}
            onChange={setSeverity}
            options={severityOptions.map((value) => ({ value, label: value }))}
            style={{ width: 160 }}
          />
          <span style={{ color: "var(--v2-muted)" }}>
            {filtered.length} / {(alerts.data ?? []).length}
          </span>
        </Space>
      </div>

      <div className="v2-panel" style={{ padding: 0 }}>
        <ServerDataTable<AlertView>
          rowKey="id"
          data={filtered}
          loading={alerts.isLoading}
          error={alerts.isError ? alerts.error : undefined}
          onRetry={() => void alerts.refetch()}
          pagination={{ pageSize: 20 }}
          emptyText={zh ? "暂无告警" : "No alerts"}
          columns={[
            {
              title: zh ? "状态" : "Status",
              dataIndex: "status",
              key: "status",
              render: (value: string) => (
                <Tag
                  color={
                    value === "firing"
                      ? "red"
                      : value === "resolved"
                        ? "green"
                        : "default"
                  }
                >
                  {value}
                </Tag>
              ),
            },
            {
              title: zh ? "严重度" : "Severity",
              dataIndex: "severity",
              key: "severity",
              render: (value: string) => (
                <Tag color={severityColor[value] ?? "default"}>{value}</Tag>
              ),
            },
            {
              title: zh ? "信息" : "Message",
              dataIndex: "message",
              key: "message",
            },
            {
              title: zh ? "触发时间" : "Fired at",
              dataIndex: "firedAt",
              key: "firedAt",
              render: (value?: string) =>
                value ? new Date(value).toLocaleString() : "—",
            },
            {
              title: zh ? "操作" : "Actions",
              key: "actions",
              render: (_, row) => (
                <Space>
                  {row.status === "firing" ? (
                    <Button
                      size="small"
                      loading={action.isPending}
                      onClick={() =>
                        action.mutate({ id: row.id, action: "ack" })
                      }
                    >
                      {zh ? "确认" : "Ack"}
                    </Button>
                  ) : null}
                  {row.status !== "resolved" ? (
                    <Button
                      size="small"
                      loading={action.isPending}
                      onClick={() =>
                        action.mutate({ id: row.id, action: "resolve" })
                      }
                    >
                      {zh ? "解决" : "Resolve"}
                    </Button>
                  ) : null}
                </Space>
              ),
            },
          ]}
        />
      </div>

      <div className="v2-panel" style={{ marginTop: 16, padding: 0 }}>
        <div style={{ padding: "16px 19px" }}>
          <h3 style={{ margin: 0 }}>{zh ? "告警规则" : "Alert rules"}</h3>
        </div>
        <ServerDataTable<RuleView>
          rowKey={(row) => row.id ?? row.name}
          data={rules.data}
          loading={rules.isLoading}
          error={rules.isError ? rules.error : undefined}
          onRetry={() => void rules.refetch()}
          pagination={false}
          emptyText={zh ? "暂无规则" : "No rules"}
          columns={[
            { title: zh ? "名称" : "Name", dataIndex: "name", key: "name" },
            {
              title: zh ? "类型" : "Type",
              dataIndex: "ruleType",
              key: "ruleType",
            },
            { title: "Metric", dataIndex: "metric", key: "metric" },
            {
              title: zh ? "条件" : "Condition",
              key: "condition",
              render: (_, row) => `${row.operator} ${row.threshold}`,
            },
            {
              title: zh ? "严重度" : "Severity",
              dataIndex: "severity",
              key: "severity",
              render: (value: string) => (
                <Tag color={severityColor[value] ?? "default"}>{value}</Tag>
              ),
            },
            {
              title: zh ? "启用" : "Enabled",
              dataIndex: "enabled",
              key: "enabled",
              render: (value: boolean) => (value ? "yes" : "no"),
            },
          ]}
        />
      </div>

      <div className="v2-panel" style={{ marginTop: 16 }}>
        <h3 style={{ marginTop: 0 }}>{zh ? "通知设置" : "Notifications"}</h3>
        {notifications.data?.requiresRestart ? (
          <Alert
            style={{ marginBottom: 12 }}
            type="warning"
            showIcon
            message={
              zh ? "部分设置需要重启后生效" : "Some settings require a restart"
            }
          />
        ) : null}
        <Form<NotificationSettingsView>
          form={notifyForm}
          layout="inline"
          onFinish={(values) => saveNotifications.mutate(values)}
        >
          <Form.Item
            name="webhookUrl"
            label={i18n.t("fields.webhook")}
            rules={[{ required: true }]}
            style={{ minWidth: 360 }}
          >
            <Input placeholder={"https://..."} />
          </Form.Item>
          <Form.Item
            name="enabled"
            label={zh ? "启用" : "Enabled"}
            valuePropName="checked"
          >
            <Switch />
          </Form.Item>
          <Form.Item>
            <Space>
              <Button
                type="primary"
                htmlType="submit"
                loading={saveNotifications.isPending}
              >
                {zh ? "保存" : "Save"}
              </Button>
              <Button
                danger
                loading={deleteNotifications.isPending}
                onClick={() => deleteNotifications.mutate()}
              >
                {zh ? "删除通知" : "Delete"}
              </Button>
            </Space>
          </Form.Item>
        </Form>
        <Typography.Text type="secondary">
          {zh
            ? "Webhook 只允许白名单目标，且不发送 Prompt、响应正文或密钥。"
            : "Webhooks are allowlisted and never include prompts, response bodies or secrets."}
        </Typography.Text>
      </div>

      <FormDrawer<RuleView>
        open={ruleOpen}
        title={zh ? "新建告警规则" : "New alert rule"}
        form={ruleForm}
        submitting={createRule.isPending}
        submitText={zh ? "创建" : "Create"}
        cancelText={zh ? "取消" : "Cancel"}
        onClose={() => setRuleOpen(false)}
        onSubmit={(values) => createRule.mutate(values)}
      >
        <Form.Item
          name="name"
          label={zh ? "名称" : "Name"}
          rules={[{ required: true }]}
        >
          <Input autoFocus />
        </Form.Item>
        <Form.Item
          name="ruleType"
          label={zh ? "规则类型" : "Rule type"}
          initialValue="budget"
        >
          <Select
            options={[
              { value: "budget", label: "budget" },
              { value: "rate", label: "rate" },
              { value: "cost_anomaly", label: "cost_anomaly" },
            ]}
          />
        </Form.Item>
        <Form.Item
          name="metric"
          label={i18n.t("fields.metric")}
          rules={[{ required: true }]}
        >
          <Input />
        </Form.Item>
        <Form.Item
          name="operator"
          label={zh ? "操作符" : "Operator"}
          initialValue="gt"
        >
          <Select
            options={["gt", "gte", "lt", "lte"].map((value) => ({
              value,
              label: value,
            }))}
          />
        </Form.Item>
        <Form.Item
          name="threshold"
          label={zh ? "阈值" : "Threshold"}
          rules={[{ required: true }]}
        >
          <InputNumber style={{ width: "100%" }} />
        </Form.Item>
        <Form.Item
          name="severity"
          label={zh ? "严重度" : "Severity"}
          initialValue="high"
        >
          <Select
            options={["low", "medium", "high", "critical"].map((value) => ({
              value,
              label: value,
            }))}
          />
        </Form.Item>
      </FormDrawer>
    </section>
  );
}

export default AlertsPage;
