import type { ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Button, Space, Tag, Typography } from "antd";
import { useNavigate } from "react-router-dom";
import { api, type NotificationSettingsView } from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";

type OIDCConfig = { enabled: boolean };

function IntegrationCard({
  title,
  status,
  description,
  action,
}: {
  title: string;
  status: string;
  description: string;
  action?: ReactNode;
}) {
  return (
    <div className="v2-panel" style={{ minHeight: 150 }}>
      <div
        style={{ display: "flex", justifyContent: "space-between", gap: 12 }}
      >
        <h3 style={{ margin: 0 }}>{title}</h3>
        <Tag
          color={
            status === "enabled"
              ? "green"
              : status === "unavailable"
                ? "default"
                : "blue"
          }
        >
          {status}
        </Tag>
      </div>
      <Typography.Paragraph style={{ color: "var(--v2-muted)", marginTop: 12 }}>
        {description}
      </Typography.Paragraph>
      {action}
    </div>
  );
}

export function IntegrationsPage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const navigate = useNavigate();
  const oidc = useQuery({
    queryKey: ["v2", "oidc-config"],
    queryFn: () => api<OIDCConfig>("/api/admin/oidc/config"),
  });
  const notifications = useQuery({
    queryKey: ["v2", "alert-notifications"],
    queryFn: () =>
      api<NotificationSettingsView>("/api/admin/alerts/notifications"),
  });

  return (
    <section>
      <PageHeader
        title={zh ? "集成管理" : "Integrations"}
        description={
          zh
            ? "当前 Admin API 可观测的集成状态；未暴露配置能力的集成不会被伪造为可编辑。"
            : "Integration status observable through the current Admin API. Integrations without a config API are not presented as editable."
        }
      />
      <div
        style={{
          display: "grid",
          gridTemplateColumns: "repeat(auto-fit, minmax(280px, 1fr))",
          gap: 16,
        }}
      >
        <IntegrationCard
          title={zh ? "OIDC 单点登录" : "OIDC SSO"}
          status={
            oidc.isError
              ? "unavailable"
              : oidc.data?.enabled
                ? "enabled"
                : "disabled"
          }
          description={
            zh
              ? "Enterprise profile 的 OIDC 登录状态。配置来自启动参数/环境，不在 Console 内编辑。"
              : "OIDC login status for Enterprise profile. Configuration comes from startup flags/environment, not this Console."
          }
        />
        <IntegrationCard
          title={zh ? "告警 Webhook" : "Alert webhook"}
          status={
            notifications.isError
              ? "unavailable"
              : notifications.data?.enabled
                ? "enabled"
                : "disabled"
          }
          description={
            zh
              ? "告警通知 Webhook。只发送白名单元数据，不包含 Prompt、响应正文或密钥。"
              : "Alert notification webhook. Only allowlisted metadata is sent; prompts, response bodies and secrets are excluded."
          }
          action={
            <Button size="small" onClick={() => navigate("/alerts")}>
              {zh ? "打开告警设置" : "Open alert settings"}
            </Button>
          }
        />
        <IntegrationCard
          title={zh ? "OTLP / 分析" : "OTLP / Analytics"}
          status="unavailable"
          description={
            zh
              ? "当前 Admin API 未提供 OTLP/ClickHouse 配置编辑；由启动参数/env 配置，Console 只展示运行态能力。"
              : "The current Admin API does not expose OTLP/ClickHouse configuration editing; these are startup/env settings."
          }
        />
        <IntegrationCard
          title={zh ? "Secret / Egress" : "Secrets & egress"}
          status="unavailable"
          description={
            zh
              ? "Provider Secret 与 Egress 策略通过资源配置和启动参数管理，当前不在此页直接编辑。"
              : "Provider secrets and egress policy are managed via resource config and startup settings; this page does not edit them directly."
          }
        />
      </div>
      <div className="v2-panel" style={{ marginTop: 16 }}>
        <Space direction="vertical" size={4}>
          <Typography.Text type="secondary">
            {zh
              ? "下一步需要真实 Integration API 后再提供连接器创建、测试和启用/停用操作。"
              : "Connector creation, testing and enable/disable actions will require a real integration API."}
          </Typography.Text>
          <Button
            type="link"
            style={{ padding: 0 }}
            onClick={() => navigate("/settings")}
          >
            {zh ? "打开设置" : "Open settings"}
          </Button>
        </Space>
      </div>
    </section>
  );
}

export default IntegrationsPage;
