import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Button, message, Popconfirm, Space, Tag, Typography } from "antd";
import { api, type HealthView } from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";
import { MetricCard } from "../../components/ui/MetricCard";
import { ServerDataTable } from "../../components/tables/ServerDataTable";

export function HealthPage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const health = useQuery({
    queryKey: ["v2", "health"],
    queryFn: () => api<HealthView>("/api/admin/health"),
  });
  const providers = health.data?.providers ?? [];
  const circuits = health.data?.circuits ?? [];
  const reset = useMutation({
    mutationFn: (row: HealthView["circuits"][number]) =>
      api("/api/admin/circuits/reset", {
        method: "POST",
        body: JSON.stringify({
          deploymentId: row.deploymentId,
          credentialId: row.credentialId,
        }),
      }),
    onSuccess: () => {
      void health.refetch();
      message.success(zh ? "熔断已重置" : "Circuit reset");
    },
    onError: () => message.error(zh ? "重置失败" : "Reset failed"),
  });

  return (
    <section>
      <PageHeader
        title={zh ? "健康与熔断" : "Health & circuits"}
        description={
          zh
            ? "上游 Provider、熔断状态、运行快照就绪度和配置漂移。"
            : "Provider health, circuit state, snapshot readiness and drift."
        }
      />
      <div
        className="v2-kpis"
        style={{ gridTemplateColumns: "repeat(3, minmax(0, 1fr))" }}
      >
        <MetricCard
          label={zh ? "运行状态" : "Runtime"}
          value={
            health.data?.ready
              ? zh
                ? "Ready"
                : "Ready"
              : zh
                ? "Not ready"
                : "Not ready"
          }
          note={i18n.t("notes.runtimeSnapshot")}
          tone={health.data?.ready ? "positive" : "negative"}
        />
        <MetricCard
          label={zh ? "Provider" : "Providers"}
          value={`${providers.filter((item) => item.healthy).length} / ${providers.length}`}
          note={zh ? "健康 / 总数" : "healthy / total"}
        />
        <MetricCard
          label={zh ? "配置漂移" : "Config drift"}
          value={health.data?.drift || "none"}
          note={i18n.t("notes.activeSnapshot")}
          tone={
            health.data?.drift && health.data.drift !== "none"
              ? "negative"
              : "positive"
          }
        />
      </div>
      <div className="v2-panel" style={{ padding: 0, marginBottom: 16 }}>
        <div style={{ padding: "16px 19px" }}>
          <h3 style={{ margin: 0 }}>
            {zh ? "Provider 健康" : "Provider health"}
          </h3>
        </div>
        <ServerDataTable<HealthView["providers"][number]>
          rowKey="id"
          data={providers}
          loading={health.isLoading}
          error={health.isError ? health.error : undefined}
          onRetry={() => void health.refetch()}
          columns={[
            { title: "ID", dataIndex: "id", key: "id" },
            { title: zh ? "类型" : "Type", dataIndex: "type", key: "type" },
            {
              title: zh ? "状态" : "State",
              key: "healthy",
              render: (_, row) => (
                <Tag color={row.healthy ? "green" : "red"}>
                  {row.healthy
                    ? zh
                      ? "健康"
                      : "Healthy"
                    : zh
                      ? "异常"
                      : "Unhealthy"}
                </Tag>
              ),
            },
            {
              title: zh ? "原因" : "Reason",
              dataIndex: "reason",
              key: "reason",
              render: (value?: string) => value || "—",
            },
          ]}
        />
      </div>
      <div className="v2-panel" style={{ padding: 0 }}>
        <div style={{ padding: "16px 19px" }}>
          <h3 style={{ margin: 0 }}>{zh ? "熔断状态" : "Circuit state"}</h3>
        </div>
        <ServerDataTable<HealthView["circuits"][number]>
          rowKey={(row) => `${row.deploymentId}/${row.credentialId}`}
          data={circuits}
          loading={health.isLoading}
          columns={[
            {
              title: "Deployment",
              dataIndex: "deploymentId",
              key: "deploymentId",
            },
            {
              title: "Credential",
              dataIndex: "credentialId",
              key: "credentialId",
            },
            {
              title: zh ? "状态" : "State",
              dataIndex: "state",
              key: "state",
              render: (value: string) => (
                <Tag
                  color={
                    value === "closed"
                      ? "green"
                      : value === "open"
                        ? "red"
                        : "orange"
                  }
                >
                  {value}
                </Tag>
              ),
            },
          ]}
        />
        <div style={{ padding: "0 19px 16px" }}>
          <Typography.Text type="secondary">
            {zh
              ? "重置操作会调用真实 Circuits API；审计由后端记录。"
              : "Reset calls the real Circuits API; audit is recorded by the backend."}
          </Typography.Text>
        </div>
      </div>
    </section>
  );
}

export default HealthPage;
