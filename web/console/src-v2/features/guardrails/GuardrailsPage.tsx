import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Button, Tag, Typography } from "antd";
import { useNavigate } from "react-router-dom";
import {
  api,
  type RuntimeResources,
  type SecurityEventView,
  type ToolCallView,
} from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";
import { MetricCard } from "../../components/ui/MetricCard";
import { ServerDataTable } from "../../components/tables/ServerDataTable";

export function GuardrailsPage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const navigate = useNavigate();
  const governance = useQuery({
    queryKey: ["v2", "governance"],
    queryFn: () => api<RuntimeResources>("/api/admin/governance"),
  });
  const events = useQuery({
    queryKey: ["v2", "security-events"],
    queryFn: () => api<SecurityEventView[]>("/api/admin/security-events"),
  });
  const calls = useQuery({
    queryKey: ["v2", "tool-calls"],
    queryFn: () => api<ToolCallView[]>("/api/admin/tool-calls"),
  });
  const guardrail = governance.data?.guardrail;

  return (
    <section>
      <PageHeader
        title={zh ? "安全护栏" : "Guardrails"}
        description={
          zh
            ? "输入/输出/流式护栏、Judge、Groundedness、安全事件与工具调用。"
            : "Input/output/stream guardrails, judge, groundedness, security events and tool calls."
        }
        actions={
          <Button type="primary" onClick={() => navigate("/config")}>
            {zh ? "编辑配置" : "Edit configuration"}
          </Button>
        }
      />
      <div
        className="v2-kpis"
        style={{ gridTemplateColumns: "repeat(4, minmax(0, 1fr))" }}
      >
        <MetricCard
          label={zh ? "模式" : "Mode"}
          value={guardrail?.mode ?? "—"}
          note={i18n.t("notes.runtimeSnapshot")}
        />
        <MetricCard
          label={zh ? "规则数" : "Rules"}
          value={guardrail?.ruleCount ?? 0}
          note={i18n.t("notes.compiledPolicy")}
        />
        <MetricCard
          label={i18n.t("fields.judge")}
          value={guardrail?.judge?.enabled ? "enabled" : "disabled"}
          note={guardrail?.judge?.model || "—"}
          tone={guardrail?.judge?.enabled ? "positive" : undefined}
        />
        <MetricCard
          label={i18n.t("fields.groundedness")}
          value={guardrail?.groundedness?.enabled ? "enabled" : "disabled"}
          note={
            guardrail?.groundedness?.minOverlap !== undefined
              ? `min overlap ${guardrail.groundedness.minOverlap}`
              : "—"
          }
          tone={guardrail?.groundedness?.enabled ? "positive" : undefined}
        />
      </div>

      <div className="v2-panel" style={{ marginBottom: 16 }}>
        <Typography.Text type="secondary">
          {zh
            ? "护栏策略的修改走 Config Draft/Publish；本页展示当前运行时策略和观测结果，不提供绕过发布流程的直接保存。"
            : "Guardrail policy changes use Config Draft/Publish. This page observes the active runtime policy and results; it does not bypass publishing."}
        </Typography.Text>
      </div>

      <div className="v2-panel" style={{ padding: 0, marginBottom: 16 }}>
        <div style={{ padding: "16px 19px" }}>
          <h3 style={{ margin: 0 }}>{zh ? "安全事件" : "Security events"}</h3>
        </div>
        <ServerDataTable<SecurityEventView>
          rowKey="id"
          data={events.data}
          loading={events.isLoading}
          error={events.isError ? events.error : undefined}
          onRetry={() => void events.refetch()}
          columns={[
            { title: "ID", dataIndex: "id", key: "id" },
            { title: "Rule", dataIndex: "ruleId", key: "ruleId" },
            {
              title: zh ? "动作" : "Action",
              dataIndex: "action",
              key: "action",
              render: (value: string) => <Tag>{value}</Tag>,
            },
            {
              title: zh ? "时间" : "Occurred",
              dataIndex: "occurredAt",
              key: "occurredAt",
              render: (value: string) =>
                value ? new Date(value).toLocaleString() : "—",
            },
          ]}
        />
      </div>

      <div className="v2-panel" style={{ padding: 0 }}>
        <div style={{ padding: "16px 19px" }}>
          <h3 style={{ margin: 0 }}>{zh ? "工具调用" : "Tool calls"}</h3>
        </div>
        <ServerDataTable<ToolCallView>
          rowKey="id"
          data={calls.data}
          loading={calls.isLoading}
          error={calls.isError ? calls.error : undefined}
          onRetry={() => void calls.refetch()}
          columns={[
            { title: "Tool", dataIndex: "toolName", key: "toolName" },
            { title: "Agent", dataIndex: "agentId", key: "agentId" },
            { title: "Session", dataIndex: "sessionId", key: "sessionId" },
            { title: "Task", dataIndex: "taskId", key: "taskId" },
            {
              title: zh ? "时间" : "Occurred",
              dataIndex: "occurredAt",
              key: "occurredAt",
              render: (value: string) =>
                value ? new Date(value).toLocaleString() : "—",
            },
          ]}
        />
      </div>
    </section>
  );
}

export default GuardrailsPage;
