import { useMemo, useState } from "react";
import { Button, Descriptions, Input, Select, Space, Timeline } from "antd";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { useNavigate, useParams } from "react-router-dom";
import { api, type RequestRecord } from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";
import { ServerDataTable } from "../../components/tables/ServerDataTable";
import { formatMoney } from "../../components/ui/MoneyDisplay";
import { LiveTailPanel } from "./LiveTailPanel";
import { useV2Scope } from "../../hooks/useScope";

export function RequestsPage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const navigate = useNavigate();
  const { id } = useParams();
  const scope = useV2Scope();
  const [query, setQuery] = useState("");
  const [outcome, setOutcome] = useState<string>();
  const [model, setModel] = useState<string>();
  const history = useQuery({
    queryKey: ["v2", "requests"],
    queryFn: () => api<RequestRecord[]>("/api/admin/requests"),
    enabled: !id,
  });
  const detail = useQuery({
    queryKey: ["v2", "request", id],
    queryFn: () =>
      api<RequestRecord>(`/api/admin/requests/${encodeURIComponent(id!)}`),
    enabled: Boolean(id),
  });

  const filtered = useMemo(() => {
    const rows = history.data ?? [];
    const needle = query.trim().toLowerCase();
    return rows.filter((row) => {
      if (scope.project !== "all" && row.projectId !== scope.project)
        return false;
      if (outcome && row.outcome !== outcome) return false;
      if (model && row.logicalModel !== model) return false;
      if (!needle) return true;
      return [row.requestId, row.outcome, row.logicalModel, row.deploymentId]
        .join(" ")
        .toLowerCase()
        .includes(needle);
    });
  }, [history.data, model, outcome, query, scope.project]);
  const outcomeOptions = useMemo(
    () =>
      Array.from(new Set((history.data ?? []).map((row) => row.outcome)))
        .filter(Boolean)
        .map((value) => ({ value, label: value })),
    [history.data],
  );
  const modelOptions = useMemo(
    () =>
      Array.from(new Set((history.data ?? []).map((row) => row.logicalModel)))
        .filter(Boolean)
        .map((value) => ({ value, label: value })),
    [history.data],
  );

  if (id) {
    const record = detail.data;
    return (
      <section>
        <PageHeader
          title={zh ? "请求详情" : "Request detail"}
          description={id}
          actions={
            <Button onClick={() => navigate("/requests")}>
              {zh ? "返回列表" : "Back to requests"}
            </Button>
          }
        />
        {record ? (
          <>
            <div className="v2-panel">
              <Descriptions
                column={{ xs: 1, sm: 2 }}
                size="small"
                bordered
                items={[
                  {
                    key: "requestId",
                    label: "Request ID",
                    children: record.requestId,
                  },
                  {
                    key: "outcome",
                    label: zh ? "结果" : "Outcome",
                    children: record.outcome,
                  },
                  {
                    key: "model",
                    label: zh ? "逻辑模型" : "Logical model",
                    children: record.logicalModel,
                  },
                  {
                    key: "deployment",
                    label: zh ? "部署" : "Deployment",
                    children: record.deploymentId,
                  },
                  {
                    key: "input",
                    label: "Input tokens",
                    children: record.inputTokens,
                  },
                  {
                    key: "output",
                    label: "Output tokens",
                    children: record.outputTokens,
                  },
                  {
                    key: "cost",
                    label: zh ? "上游成本" : "Provider cost",
                    children:
                      record.providerCost === undefined
                        ? "—"
                        : formatMoney(
                            record.providerCost,
                            record.providerCurrency || "USD",
                            i18n.language,
                          ),
                  },
                  {
                    key: "latency",
                    label: zh ? "延迟" : "Latency",
                    children: `${record.latencyMS} ms`,
                  },
                  {
                    key: "guardrail",
                    label: "Guardrail",
                    children: record.guardrailStatus,
                  },
                  {
                    key: "snapshot",
                    label: "Snapshot",
                    children: record.snapshotVersion,
                  },
                  {
                    key: "security",
                    label: "Security epoch",
                    children: record.securityEpoch,
                  },
                  { key: "source", label: "Source", children: record.source },
                ]}
              />
            </div>
            <div className="v2-panel" style={{ marginTop: 16 }}>
              <h3 style={{ marginTop: 0 }}>
                {zh ? "决策时间线" : "Decision timeline"}
              </h3>
              <Timeline
                items={[
                  {
                    color: "blue",
                    children:
                      "Admission → Input Guardrail → Policy/Cost Preflight",
                  },
                  {
                    color: "blue",
                    children: `Resolution · ${record.routeEvidence?.length ?? 0} candidates`,
                  },
                  ...((record.attempts ?? []) as Record<string, unknown>[]).map(
                    (attempt) => ({
                      color:
                        String(attempt.outcome ?? attempt.Outcome ?? "") ===
                        "success"
                          ? "green"
                          : "red",
                      children: `Attempt #${attempt.number ?? attempt.Number ?? 1} · ${
                        attempt.deploymentId ??
                        attempt.DeploymentID ??
                        record.deploymentId
                      } · ${attempt.outcome ?? attempt.Outcome ?? "unknown"}`,
                    }),
                  ),
                  {
                    color: record.outcome === "success" ? "green" : "red",
                    children: `Output/Stream Guardrail → AccountingAndTelemetry · ${record.outcome}`,
                  },
                ]}
              />
            </div>
          </>
        ) : (
          <div className="v2-panel">
            {detail.isLoading
              ? zh
                ? "加载中…"
                : "Loading…"
              : zh
                ? "请求不存在"
                : "Request not found"}
          </div>
        )}
      </section>
    );
  }

  return (
    <section>
      <PageHeader
        title={zh ? "请求追踪" : "Requests"}
        description={
          zh
            ? "历史请求、路由证据、失败尝试和账本事实。"
            : "Request history, routing evidence, attempts and ledger facts."
        }
      />
      <div className="v2-panel" style={{ marginBottom: 16 }}>
        <Space wrap>
          <Input.Search
            allowClear
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder={
              zh
                ? "搜索 Request ID / 模型 / 部署"
                : "Search request ID / model / deployment"
            }
            style={{ width: 320 }}
          />
          <Select
            allowClear
            value={outcome}
            onChange={setOutcome}
            options={outcomeOptions}
            placeholder={zh ? "结果" : "Outcome"}
            style={{ width: 150 }}
          />
          <Select
            allowClear
            value={model}
            onChange={setModel}
            options={modelOptions}
            placeholder={zh ? "逻辑模型" : "Logical model"}
            style={{ width: 190 }}
          />
          <Button
            onClick={() => {
              setQuery("");
              setOutcome(undefined);
              setModel(undefined);
            }}
          >
            {zh ? "清除筛选" : "Clear filters"}
          </Button>
          <span style={{ color: "var(--v2-muted)" }}>
            {filtered.length} / {(history.data ?? []).length}
          </span>
        </Space>
      </div>
      <div className="v2-panel" style={{ padding: 0 }}>
        <ServerDataTable<RequestRecord>
          rowKey="requestId"
          data={filtered}
          loading={history.isLoading}
          error={history.isError ? history.error : undefined}
          onRetry={() => void history.refetch()}
          pagination={{ pageSize: 20 }}
          onRow={(row) => ({
            onClick: () =>
              navigate(`/requests/${encodeURIComponent(row.requestId)}`),
            style: { cursor: "pointer" },
          })}
          columns={[
            { title: "Request ID", dataIndex: "requestId", key: "requestId" },
            {
              title: zh ? "结果" : "Outcome",
              dataIndex: "outcome",
              key: "outcome",
            },
            {
              title: zh ? "模型" : "Model",
              dataIndex: "logicalModel",
              key: "logicalModel",
            },
            {
              title: zh ? "部署" : "Deployment",
              dataIndex: "deploymentId",
              key: "deploymentId",
            },
            {
              title: zh ? "输入/输出 Token" : "Input / output",
              key: "tokens",
              render: (_, row) => `${row.inputTokens} / ${row.outputTokens}`,
            },
            {
              title: zh ? "延迟" : "Latency",
              dataIndex: "latencyMS",
              key: "latencyMS",
              render: (value: number) => `${value} ms`,
            },
          ]}
        />
      </div>
      <LiveTailPanel zh={zh} />
    </section>
  );
}

export default RequestsPage;
