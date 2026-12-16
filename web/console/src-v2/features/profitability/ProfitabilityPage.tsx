import { useEffect, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Alert, Button, Input, message, Modal, Select, Space, Tag } from "antd";
import {
  api,
  type BillingPeriodView,
  type BillingExportJob,
  type BillingSettlementEvent,
  type BillingSettlementRequest,
  type BillingSnapshotDiffView,
  type BillingSnapshotView,
  type ProfitabilityView,
} from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";
import { MetricCard } from "../../components/ui/MetricCard";
import { ServerDataTable } from "../../components/tables/ServerDataTable";
import { formatMoney } from "../../components/ui/MoneyDisplay";

type Row = ProfitabilityView["byProject"][number];

export function ProfitabilityPage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const [period, setPeriod] = useState(new Date().toISOString().slice(0, 7));
  const [source, setSource] = useState<"live" | "ledger">("live");
  const [snapshotID, setSnapshotID] = useState("");
  const [compareID, setCompareID] = useState("");
  const [reopenOpen, setReopenOpen] = useState(false);
  const [reopenReason, setReopenReason] = useState("");
  const [requestOpen, setRequestOpen] = useState(false);
  const [requestReason, setRequestReason] = useState("");
  const [decision, setDecision] = useState<"approved" | "rejected" | null>(
    null,
  );
  const [decisionReason, setDecisionReason] = useState("");
  const [historyPage, setHistoryPage] = useState(1);
  const requests = useQuery({
    queryKey: ["v2", "billing-settlement-requests"],
    queryFn: () =>
      api<BillingSettlementRequest[]>("/api/admin/billing/settlement-requests"),
  });
  useEffect(() => setHistoryPage(1), [period]);
  const settlementEvents = useQuery({
    queryKey: ["v2", "billing-settlement-events", period, historyPage],
    queryFn: () =>
      api<BillingSettlementEvent[]>(
        `/api/admin/billing/settlement-events?period=${encodeURIComponent(period)}&limit=20&offset=${(historyPage - 1) * 20}`,
      ),
  });
  const exportJobs = useQuery({
    queryKey: ["v2", "billing-export-jobs"],
    queryFn: () => api<BillingExportJob[]>("/api/admin/billing/export-jobs"),
    refetchInterval: 5000,
  });
  const revokeExport = useMutation({
    mutationFn: (id: string) =>
      api(`/api/admin/billing/export-jobs/${id}/revoke`, {
        method: "POST",
      }),
    onSuccess: () => {
      message.success(zh ? "下载链接已撤销" : "Download revoked");
      void exportJobs.refetch();
    },
    onError: () => message.error(zh ? "撤销失败" : "Revoke failed"),
  });
  const queueExport = useMutation({
    mutationFn: (input: {
      kind: "settlement_events" | "snapshot_diff";
      period?: string;
      baseSnapshotId?: string;
      targetSnapshotId?: string;
    }) =>
      api<BillingExportJob>("/api/admin/billing/export-jobs", {
        method: "POST",
        body: JSON.stringify(input),
      }),
    onSuccess: () => {
      message.success(zh ? "导出任务已创建" : "Export queued");
      void exportJobs.refetch();
    },
    onError: () =>
      message.error(zh ? "导出任务创建失败" : "Export request failed"),
  });
  const periods = useQuery({
    queryKey: ["v2", "billing-periods"],
    queryFn: () => api<BillingPeriodView[]>("/api/admin/billing/periods"),
  });
  const snapshots = useQuery({
    queryKey: ["v2", "billing-snapshots", period],
    queryFn: () =>
      api<BillingSnapshotView[]>(
        `/api/admin/billing/snapshots?period=${encodeURIComponent(period)}`,
      ),
    enabled: source === "ledger",
  });
  const diff = useQuery({
    queryKey: ["v2", "billing-diff", snapshotID, compareID],
    queryFn: () =>
      api<BillingSnapshotDiffView>(
        `/api/admin/billing/snapshots/diff?base=${encodeURIComponent(compareID)}&target=${encodeURIComponent(snapshotID)}`,
      ),
    enabled:
      source === "ledger" &&
      snapshotID !== "" &&
      compareID !== "" &&
      snapshotID !== compareID,
  });
  const data = useQuery({
    queryKey: ["v2", "profitability", source, snapshotID],
    queryFn: () =>
      api<ProfitabilityView>(
        `/api/admin/profitability?source=${source}${snapshotID ? `&snapshotId=${encodeURIComponent(snapshotID)}` : ""}`,
      ),
  });
  const snapshot = useMutation({
    mutationFn: () =>
      api<{ entries: number }>("/api/admin/billing/snapshot", {
        method: "POST",
        body: JSON.stringify({ period }),
      }),
    onSuccess: (result) => {
      message.success(
        zh
          ? `已写入 ${result.entries} 条计费账本`
          : `Persisted ${result.entries} billing entries`,
      );
      setSnapshotID("");
      void data.refetch();
      void periods.refetch();
      void snapshots.refetch();
    },
    onError: () =>
      message.error(zh ? "计费账本写入失败" : "Billing snapshot failed"),
  });
  const view = data.data;
  const money = (value?: number) =>
    formatMoney(value, view?.currency ?? "USD", i18n.language);
  const percent = (value?: number) => `${((value ?? 0) * 100).toFixed(1)}%`;
  const rows = (items?: Row[]) => items ?? [];
  const columns = (kind: "project" | "model") => [
    {
      title:
        kind === "project"
          ? zh
            ? "项目"
            : "Project"
          : zh
            ? "逻辑模型"
            : "Logical model",
      dataIndex: "name",
      key: "name",
    },
    { title: zh ? "请求" : "Requests", dataIndex: "requests", key: "requests" },
    {
      title: zh ? "已定价" : "Priced",
      dataIndex: "pricedRequests",
      key: "pricedRequests",
    },
    {
      title: zh ? "未定价" : "Unpriced",
      dataIndex: "unpricedRequests",
      key: "unpricedRequests",
    },
    {
      title: zh ? "计费额" : "Billed",
      dataIndex: "billed",
      key: "billed",
      render: (value: number) => money(value),
    },
    {
      title: zh ? "直接成本" : "Direct cost",
      dataIndex: "cost",
      key: "cost",
      render: (value: number) => money(value),
    },
    {
      title: zh ? "毛利" : "Gross margin",
      dataIndex: "grossMargin",
      key: "grossMargin",
      render: (value: number) => money(value),
    },
    {
      title: zh ? "毛利率" : "Margin rate",
      dataIndex: "marginRate",
      key: "marginRate",
      render: (value: number) => percent(value),
    },
  ];

  const requestSettlement = useMutation({
    mutationFn: (reason: string) =>
      api<BillingSettlementRequest>(
        `/api/admin/billing/periods/${encodeURIComponent(period)}/settle-request`,
        { method: "POST", body: JSON.stringify({ reason }) },
      ),
    onSuccess: () => {
      message.success(zh ? "结账申请已提交" : "Settlement request submitted");
      setRequestOpen(false);
      setRequestReason("");
      void requests.refetch();
      void settlementEvents.refetch();
    },
    onError: () => message.error(zh ? "申请失败" : "Request failed"),
  });
  const decideSettlement = useMutation({
    mutationFn: (input: {
      decision: "approved" | "rejected";
      reason: string;
    }) =>
      api<{ entries: number }>(
        `/api/admin/billing/periods/${encodeURIComponent(period)}/settle-decision`,
        { method: "POST", body: JSON.stringify(input) },
      ),
    onSuccess: () => {
      message.success(zh ? "审批已处理" : "Decision recorded");
      setDecision(null);
      setDecisionReason("");
      void requests.refetch();
      void periods.refetch();
      void data.refetch();
      void settlementEvents.refetch();
    },
    onError: () => message.error(zh ? "审批失败" : "Decision failed"),
  });
  const reopenPeriod = useMutation({
    mutationFn: (reason: string) =>
      api(`/api/admin/billing/periods/${encodeURIComponent(period)}/reopen`, {
        method: "POST",
        body: JSON.stringify({ reason }),
      }),
    onSuccess: () => {
      message.success(zh ? "账期已重开" : "Billing period reopened");
      setReopenOpen(false);
      setReopenReason("");
      void periods.refetch();
    },
    onError: () => message.error(zh ? "重开失败" : "Reopen failed"),
  });

  const requestForPeriod = (requests.data ?? []).find(
    (item) => item.period === period,
  );
  const selectedPeriod = (periods.data ?? []).find(
    (item) => item.period === period,
  );

  return (
    <section>
      <PageHeader
        title={zh ? "运营分析" : "Profitability"}
        description={
          zh
            ? "按销售价/项目覆盖价计算计费额，对比上游直接成本与调用毛利。未定价和缺成本请求单独计数。"
            : "Billed amount from selling/project override prices compared with direct provider cost. Unpriced and cost-missing requests are counted separately."
        }
        actions={
          <Space wrap>
            <Select
              value={source}
              onChange={(value) => {
                setSource(value);
                setSnapshotID("");
              }}
              options={[
                { value: "live", label: zh ? "实时聚合" : "Live" },
                { value: "ledger", label: zh ? "最新账本" : "Latest ledger" },
              ]}
              style={{ width: 140 }}
            />
            {source === "ledger" ? (
              <>
                <Select
                  value={period}
                  onChange={(value) => {
                    setPeriod(value);
                    setSnapshotID("");
                  }}
                  options={(periods.data ?? []).map((item) => ({
                    value: item.period,
                    label: `${item.period} · ${item.status}${
                      item.snapshotCount
                        ? ` · ${item.snapshotCount} snapshots`
                        : ""
                    }`,
                  }))}
                  style={{ width: 190 }}
                />
                <Select
                  value={snapshotID || undefined}
                  onChange={(value) => setSnapshotID(value ?? "")}
                  allowClear
                  loading={snapshots.isLoading}
                  placeholder={zh ? "最新快照" : "Latest snapshot"}
                  options={(snapshots.data ?? []).map((item) => ({
                    value: item.id,
                    label: `${item.createdAt.slice(0, 19).replace("T", " ")} · ${item.entryCount} entries`,
                  }))}
                  style={{ width: 260 }}
                />
                <Select
                  value={compareID || undefined}
                  onChange={(value) => setCompareID(value ?? "")}
                  allowClear
                  loading={snapshots.isLoading}
                  placeholder={zh ? "对比基准快照" : "Compare against"}
                  options={(snapshots.data ?? [])
                    .filter((item) => item.id !== snapshotID)
                    .map((item) => ({
                      value: item.id,
                      label: `${item.createdAt.slice(0, 19).replace("T", " ")} · ${item.entryCount} entries`,
                    }))}
                  style={{ width: 260 }}
                />
              </>
            ) : (
              <Input
                value={period}
                onChange={(event) => setPeriod(event.target.value)}
                placeholder={"YYYY-MM"}
                style={{ width: 110 }}
              />
            )}
            <Button
              type="primary"
              loading={snapshot.isPending}
              onClick={() => snapshot.mutate()}
            >
              {zh ? "写入计费账本" : "Persist billing snapshot"}
            </Button>
            <Button
              onClick={() => setRequestOpen(true)}
              disabled={
                selectedPeriod?.status === "locked" ||
                requestForPeriod?.status === "pending"
              }
            >
              {zh ? "申请结账" : "Request settlement"}
            </Button>
            {requestForPeriod?.status === "pending" ? (
              <>
                <Button
                  type="primary"
                  onClick={() => {
                    setDecision("approved");
                    setDecisionReason("");
                  }}
                >
                  {zh ? "批准" : "Approve"}
                </Button>
                <Button
                  danger
                  onClick={() => {
                    setDecision("rejected");
                    setDecisionReason("");
                  }}
                >
                  {zh ? "驳回" : "Reject"}
                </Button>
              </>
            ) : null}
            <Button
              loading={reopenPeriod.isPending}
              onClick={() => setReopenOpen(true)}
              disabled={
                (periods.data ?? []).find((item) => item.period === period)
                  ?.status !== "locked"
              }
            >
              {zh ? "重开账期" : "Reopen period"}
            </Button>
          </Space>
        }
      />
      {requestForPeriod?.status === "pending" ? (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          message={
            zh
              ? `账期 ${requestForPeriod.period} 有待审批的结账申请`
              : `Settlement approval pending for ${requestForPeriod.period}`
          }
          description={`${requestForPeriod.requestedBy}: ${requestForPeriod.requestReason}`}
        />
      ) : null}
      <div className="v2-kpis">
        <MetricCard
          label={zh ? "计费额" : "Billed"}
          value={money(view?.billed)}
          note={view?.pricingVersion || "selling price"}
        />
        <MetricCard
          label={zh ? "直接成本" : "Direct cost"}
          value={money(view?.cost)}
          note={i18n.t("notes.providerCost")}
        />
        <MetricCard
          label={zh ? "毛利" : "Gross margin"}
          value={money(view?.grossMargin)}
          note={zh ? "仅统计已定价且成本已知请求" : "Priced + cost-known only"}
        />
        <MetricCard
          label={zh ? "毛利率" : "Margin rate"}
          value={percent(view?.marginRate)}
          note={`${view?.pricedRequests ?? 0} priced`}
        />
        <MetricCard
          label={zh ? "未定价" : "Unpriced"}
          value={view?.unpricedRequests ?? 0}
          note={`${view?.requests ?? 0} total requests`}
          tone={(view?.unpricedRequests ?? 0) > 0 ? "negative" : "positive"}
        />
      </div>
      <div className="v2-panel" style={{ marginBottom: 16 }}>
        <Space wrap>
          <Tag color={source === "ledger" ? "blue" : "default"}>
            {source === "ledger"
              ? zh
                ? "已持久化账本"
                : "Persisted ledger"
              : zh
                ? "实时聚合"
                : "Live aggregation"}
          </Tag>
          {view?.period ? <Tag>period: {view.period}</Tag> : null}
          {view?.snapshotId ? <Tag>snapshot: {view.snapshotId}</Tag> : null}
          {requestForPeriod ? (
            <Tag
              color={
                requestForPeriod.status === "approved"
                  ? "green"
                  : requestForPeriod.status === "rejected"
                    ? "red"
                    : "gold"
              }
            >
              {zh ? "结账申请" : "settlement"}: {requestForPeriod.status}
            </Tag>
          ) : null}
          {(periods.data ?? []).map((item) => (
            <Tag
              key={item.period}
              color={item.status === "locked" ? "red" : "green"}
            >
              {item.period}: {item.status}
            </Tag>
          ))}
        </Space>
        <p style={{ margin: "8px 0 0", color: "var(--v2-muted)" }}>
          {zh
            ? "计费额来自 Selling Price 或 Project Override；直接成本来自 usage facts。未定价不是零价，缺成本请求不参与毛利计算。"
            : "Billed uses Selling Price or Project Override. Direct cost comes from usage facts. Unpriced is not zero; cost-missing requests are excluded from margin."}
        </p>
      </div>
      {source === "ledger" && diff.data ? (
        <div className="v2-panel" style={{ padding: 0, marginBottom: 16 }}>
          <div style={{ padding: "16px 19px" }}>
            <div
              style={{
                display: "flex",
                justifyContent: "space-between",
                alignItems: "center",
              }}
            >
              <h3 style={{ margin: 0 }}>{zh ? "快照差异" : "Snapshot diff"}</h3>
              <Space>
                <Button
                  size="small"
                  onClick={() =>
                    window.open(
                      `/api/admin/billing/snapshots/diff/export?base=${encodeURIComponent(compareID)}&target=${encodeURIComponent(snapshotID)}`,
                      "_blank",
                    )
                  }
                >
                  {zh ? "导出 CSV" : "Export CSV"}
                </Button>
                <Button
                  size="small"
                  onClick={() =>
                    queueExport.mutate({
                      kind: "snapshot_diff",
                      baseSnapshotId: compareID,
                      targetSnapshotId: snapshotID,
                    })
                  }
                >
                  {zh ? "后台导出" : "Queue export"}
                </Button>
              </Space>
            </div>
            <Space wrap style={{ marginTop: 8 }}>
              <Tag color="green">+{diff.data.added}</Tag>
              <Tag color="red">-{diff.data.removed}</Tag>
              <Tag color="orange">~{diff.data.changed}</Tag>
              <span style={{ color: "var(--v2-muted)" }}>
                {zh ? "基准" : "Base"}: {diff.data.baseSnapshotId.slice(0, 8)} →{" "}
                {zh ? "目标" : "Target"}:{" "}
                {diff.data.targetSnapshotId.slice(0, 8)}
              </span>
            </Space>
          </div>
          <ServerDataTable
            rowKey="requestId"
            data={diff.data.entries}
            pagination={{ pageSize: 20 }}
            loading={diff.isLoading}
            error={diff.isError ? diff.error : undefined}
            onRetry={() => void diff.refetch()}
            columns={[
              { title: "Request", dataIndex: "requestId", key: "requestId" },
              {
                title: zh ? "模型" : "Model",
                dataIndex: "logicalModel",
                key: "logicalModel",
              },
              {
                title: zh ? "变化" : "Change",
                dataIndex: "change",
                key: "change",
              },
              {
                title: zh ? "基准计费" : "Base billed",
                dataIndex: "baseBilled",
                key: "baseBilled",
                render: (value: number) => money(value),
              },
              {
                title: zh ? "目标计费" : "Target billed",
                dataIndex: "targetBilled",
                key: "targetBilled",
                render: (value: number) => money(value),
              },
              {
                title: zh ? "基准成本" : "Base cost",
                dataIndex: "baseCost",
                key: "baseCost",
                render: (value?: number) =>
                  value == null ? "—" : money(value),
              },
              {
                title: zh ? "目标成本" : "Target cost",
                dataIndex: "targetCost",
                key: "targetCost",
                render: (value?: number) =>
                  value == null ? "—" : money(value),
              },
              {
                title: zh ? "基准毛利" : "Base margin",
                dataIndex: "baseMargin",
                key: "baseMargin",
                render: (value?: number) =>
                  value == null ? "—" : money(value),
              },
              {
                title: zh ? "目标毛利" : "Target margin",
                dataIndex: "targetMargin",
                key: "targetMargin",
                render: (value?: number) =>
                  value == null ? "—" : money(value),
              },
              {
                title: zh ? "币种" : "Currency",
                key: "currency",
                render: (_, row) =>
                  `${row.baseCurrency || "—"} → ${row.targetCurrency || "—"}`,
              },
            ]}
          />
        </div>
      ) : null}
      {(settlementEvents.data ?? []).length > 0 ? (
        <div className="v2-panel" style={{ padding: 0, marginBottom: 16 }}>
          <div style={{ padding: "16px 19px" }}>
            <h3 style={{ margin: 0 }}>
              {zh ? "审批历史" : "Approval history"}
            </h3>
          </div>
          <ServerDataTable
            rowKey="id"
            data={settlementEvents.data ?? []}
            pagination={{
              current: historyPage,
              pageSize: 20,
              onChange: setHistoryPage,
              total:
                (historyPage - 1) * 20 +
                (settlementEvents.data?.length ?? 0) +
                (settlementEvents.data?.length === 20 ? 20 : 0),
            }}
            columns={[
              {
                title: zh ? "动作" : "Action",
                dataIndex: "action",
                key: "action",
              },
              {
                title: zh ? "操作者" : "Actor",
                dataIndex: "actorId",
                key: "actorId",
              },
              {
                title: zh ? "原因" : "Reason",
                dataIndex: "reason",
                key: "reason",
              },
              {
                title: zh ? "时间" : "At",
                dataIndex: "occurredAt",
                key: "occurredAt",
                render: (value: string) => value.slice(0, 19).replace("T", " "),
              },
            ]}
          />
        </div>
      ) : null}
      {(exportJobs.data ?? []).length > 0 ? (
        <div className="v2-panel" style={{ padding: 0, marginBottom: 16 }}>
          <div style={{ padding: "16px 19px" }}>
            <h3 style={{ margin: 0 }}>{zh ? "导出任务" : "Export jobs"}</h3>
          </div>
          <ServerDataTable
            rowKey="id"
            data={exportJobs.data ?? []}
            pagination={false}
            columns={[
              { title: "Kind", dataIndex: "kind", key: "kind" },
              {
                title: zh ? "范围" : "Scope",
                key: "scope",
                render: (_, row) =>
                  row.period ||
                  `${row.baseSnapshotId?.slice(0, 8)} → ${row.targetSnapshotId?.slice(0, 8)}`,
              },
              {
                title: zh ? "状态" : "Status",
                dataIndex: "status",
                key: "status",
              },
              {
                title: zh ? "尝试" : "Attempts",
                dataIndex: "attempts",
                key: "attempts",
              },
              {
                title: zh ? "错误" : "Error",
                dataIndex: "error",
                key: "error",
                render: (value?: string) => value || "—",
              },
              {
                title: zh ? "文件" : "File",
                key: "file",
                render: (_, row) =>
                  row.revoked ? (
                    <Tag color="red">{zh ? "已撤销" : "revoked"}</Tag>
                  ) : row.status === "completed" ? (
                    <Space>
                      <Button
                        type="link"
                        size="small"
                        onClick={() =>
                          window.open(
                            `/api/admin/billing/export-jobs/${row.id}/download`,
                            "_blank",
                          )
                        }
                      >
                        {row.fileName || "download"}
                      </Button>
                      <Button
                        danger
                        size="small"
                        loading={revokeExport.isPending}
                        onClick={() => revokeExport.mutate(row.id)}
                      >
                        {zh ? "撤销" : "Revoke"}
                      </Button>
                    </Space>
                  ) : (
                    "—"
                  ),
              },
            ]}
          />
        </div>
      ) : null}
      <div className="v2-panel" style={{ padding: 0, marginBottom: 16 }}>
        <div style={{ padding: "16px 19px" }}>
          <h3 style={{ margin: 0 }}>{zh ? "按项目" : "By project"}</h3>
        </div>
        <ServerDataTable<Row>
          rowKey="id"
          data={rows(view?.byProject)}
          loading={data.isLoading}
          error={data.isError ? data.error : undefined}
          onRetry={() => void data.refetch()}
          columns={columns("project")}
        />
      </div>
      <div className="v2-panel" style={{ padding: 0 }}>
        <div style={{ padding: "16px 19px" }}>
          <h3 style={{ margin: 0 }}>{zh ? "按模型" : "By model"}</h3>
        </div>
        <ServerDataTable<Row>
          rowKey="id"
          data={rows(view?.byModel)}
          loading={data.isLoading}
          error={data.isError ? data.error : undefined}
          onRetry={() => void data.refetch()}
          columns={columns("model")}
        />
      </div>
      <Modal
        title={zh ? "重开账期" : "Reopen billing period"}
        open={reopenOpen}
        onCancel={() => setReopenOpen(false)}
        confirmLoading={reopenPeriod.isPending}
        okText={zh ? "重开" : "Reopen"}
        onOk={() => {
          if (!reopenReason.trim()) {
            message.error(zh ? "请填写重开原因" : "Reason is required");
            return;
          }
          reopenPeriod.mutate(reopenReason.trim());
        }}
      >
        <p style={{ color: "var(--v2-muted)" }}>
          {zh
            ? "历史快照不会被删除，自动结账将暂停，直到人工再次锁定。"
            : "Snapshots are preserved, and automatic settlement stays paused until an operator locks again."}
        </p>
        <Input.TextArea
          rows={3}
          value={reopenReason}
          onChange={(event) => setReopenReason(event.target.value)}
          placeholder={zh ? "重开原因（必填）" : "Reason (required)"}
        />
      </Modal>
      <Modal
        title={zh ? "申请结账" : "Request settlement"}
        open={requestOpen}
        onCancel={() => setRequestOpen(false)}
        confirmLoading={requestSettlement.isPending}
        okText={zh ? "提交" : "Submit"}
        onOk={() => {
          if (!requestReason.trim()) {
            message.error(zh ? "请填写申请原因" : "Reason is required");
            return;
          }
          requestSettlement.mutate(requestReason.trim());
        }}
      >
        <Input.TextArea
          rows={3}
          value={requestReason}
          onChange={(event) => setRequestReason(event.target.value)}
          placeholder={zh ? "申请原因（必填）" : "Reason (required)"}
        />
      </Modal>
      <Modal
        title={
          decision === "approved"
            ? zh
              ? "批准结账"
              : "Approve settlement"
            : zh
              ? "驳回结账"
              : "Reject settlement"
        }
        open={decision !== null}
        onCancel={() => setDecision(null)}
        confirmLoading={decideSettlement.isPending}
        okText={zh ? "确认" : "Confirm"}
        onOk={() => {
          if (!decision) return;
          if (decision === "rejected" && !decisionReason.trim()) {
            message.error(
              zh ? "驳回必须填写原因" : "Rejection reason is required",
            );
            return;
          }
          decideSettlement.mutate({
            decision,
            reason: decisionReason.trim(),
          });
        }}
      >
        <Input.TextArea
          rows={3}
          value={decisionReason}
          onChange={(event) => setDecisionReason(event.target.value)}
          placeholder={
            decision === "rejected"
              ? zh
                ? "驳回原因（必填）"
                : "Rejection reason (required)"
              : zh
                ? "审批备注（可选）"
                : "Decision note (optional)"
          }
        />
      </Modal>
    </section>
  );
}

export default ProfitabilityPage;
