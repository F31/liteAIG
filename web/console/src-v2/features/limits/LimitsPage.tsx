import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Button, Tag, Typography } from "antd";
import { useNavigate } from "react-router-dom";
import { api, type RuntimeResources } from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";
import { MetricCard } from "../../components/ui/MetricCard";
import { ServerDataTable } from "../../components/tables/ServerDataTable";

type Budget = RuntimeResources["budgets"][number];

export function LimitsPage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const navigate = useNavigate();
  const runtime = useQuery({
    queryKey: ["v2", "runtime"],
    queryFn: () => api<RuntimeResources>("/api/admin/runtime"),
  });
  const budgets = runtime.data?.budgets ?? [];

  return (
    <section>
      <PageHeader
        title={zh ? "限流与预算" : "Limits & budgets"}
        description={
          zh
            ? "预算窗口、Token 上限、soft/hard 模式和一致性策略。"
            : "Budget windows, token limits, soft/hard mode and consistency."
        }
        actions={
          <Button type="primary" onClick={() => navigate("/config")}>
            {zh ? "编辑配置" : "Edit configuration"}
          </Button>
        }
      />
      <div
        className="v2-kpis"
        style={{ gridTemplateColumns: "repeat(3, minmax(0, 1fr))" }}
      >
        <MetricCard
          label={zh ? "预算数量" : "Budgets"}
          value={budgets.length}
          note={i18n.t("notes.activeRuntime")}
        />
        <MetricCard
          label={zh ? "Key 级" : "Key scoped"}
          value={budgets.filter((budget) => budget.keyId).length}
          note={i18n.t("notes.keyID")}
        />
        <MetricCard
          label={zh ? "项目级" : "Project scoped"}
          value={
            budgets.filter((budget) => budget.projectId && !budget.keyId).length
          }
          note={i18n.t("notes.projectID")}
        />
      </div>
      <div className="v2-panel" style={{ padding: 0 }}>
        <div style={{ padding: "16px 19px" }}>
          <h3 style={{ margin: 0 }}>{zh ? "预算策略" : "Budget policies"}</h3>
        </div>
        <ServerDataTable<Budget>
          rowKey="id"
          data={budgets}
          loading={runtime.isLoading}
          error={runtime.isError ? runtime.error : undefined}
          onRetry={() => void runtime.refetch()}
          emptyText={zh ? "暂无预算" : "No budgets"}
          columns={[
            { title: "ID", dataIndex: "id", key: "id" },
            {
              title: zh ? "作用域" : "Scope",
              key: "scope",
              render: (_, row) =>
                row.keyId
                  ? `key:${row.keyId}`
                  : row.projectId
                    ? `project:${row.projectId}`
                    : "tenant",
            },
            {
              title: zh ? "窗口" : "Window",
              dataIndex: "windowHours",
              key: "windowHours",
              render: (value: number) => `${value}h`,
            },
            {
              title: zh ? "Token 上限" : "Token limit",
              dataIndex: "tokenLimit",
              key: "tokenLimit",
              render: (value: number) =>
                new Intl.NumberFormat(i18n.language).format(value),
            },
            {
              title: zh ? "模式" : "Mode",
              dataIndex: "mode",
              key: "mode",
              render: (value: string) => (
                <Tag color={value === "hard" ? "red" : "blue"}>{value}</Tag>
              ),
            },
            {
              title: zh ? "一致性" : "Consistency",
              dataIndex: "consistency",
              key: "consistency",
              render: (value: string) => <Tag>{value}</Tag>,
            },
          ]}
        />
        <div style={{ padding: "0 19px 16px" }}>
          <Typography.Text type="secondary">
            {zh
              ? "预算预留与对账由数据面执行；本页只读展示运行时策略，编辑走 Config Draft/Publish。"
              : "Budget reservation and reconciliation run in the data plane. This page is read-only; edits use Config Draft/Publish."}
          </Typography.Text>
        </div>
      </div>
    </section>
  );
}

export default LimitsPage;
