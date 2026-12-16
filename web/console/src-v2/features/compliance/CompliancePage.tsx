import { useMemo, useState } from "react";
import { Alert, Button, Input, Space, Tag, Typography } from "antd";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, APIError } from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";
import { ServerDataTable } from "../../components/tables/ServerDataTable";

type EvidenceRecord = {
  Kind: string;
  TenantID: string;
  ResourceID: string;
  Version: number;
  SecurityEpoch: number;
  OccurredAt: string;
  Detail?: Record<string, string>;
};
type Archive = {
  TenantID: string;
  From: string;
  To: string;
  ExportedAt: string;
  Records?: EvidenceRecord[];
};

function isoDate(offsetDays = 0) {
  const date = new Date();
  date.setUTCDate(date.getUTCDate() + offsetDays);
  return date.toISOString().slice(0, 10);
}

export function CompliancePage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const [from, setFrom] = useState(isoDate(-7));
  const [to, setTo] = useState(isoDate(1));
  const evidence = useQuery({
    queryKey: ["v2", "evidence", from, to],
    queryFn: () => {
      const params = new URLSearchParams();
      if (from) params.set("from", `${from}T00:00:00Z`);
      if (to) params.set("to", `${to}T00:00:00Z`);
      return api<Archive>(`/api/admin/evidence?${params.toString()}`);
    },
    retry: false,
  });
  const records = evidence.data?.Records ?? [];
  const errorText =
    evidence.error instanceof APIError
      ? evidence.error.code
      : zh
        ? "证据导出失败"
        : "Evidence export failed";
  const detail = useMemo(
    () => (evidence.data ? JSON.stringify(evidence.data, null, 2) : ""),
    [evidence.data],
  );
  const download = () => {
    if (!evidence.data) return;
    const blob = new Blob([detail], { type: "application/json" });
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = `liteaig-evidence-${from}-${to}.json`;
    link.click();
    URL.revokeObjectURL(url);
  };

  return (
    <section>
      <PageHeader
        title={zh ? "合规证据" : "Compliance evidence"}
        description={
          zh
            ? "Enterprise 只读证据导出：配置、RBAC、审计、护栏、Provider 目标、密钥轮换和 Federation 历史。"
            : "Enterprise read-only evidence export: config, RBAC, audit, guardrails, provider destinations, secret rotation and federation history."
        }
        actions={
          <Space>
            <Button
              onClick={() => void evidence.refetch()}
              loading={evidence.isFetching}
            >
              {zh ? "刷新" : "Refresh"}
            </Button>
            <Button type="primary" disabled={!evidence.data} onClick={download}>
              {zh ? "下载 JSON" : "Download JSON"}
            </Button>
          </Space>
        }
      />
      <div className="v2-panel" style={{ marginBottom: 16 }}>
        <Space wrap>
          <label>
            {zh ? "开始" : "From"}{" "}
            <Input
              type="date"
              value={from}
              onChange={(event) => setFrom(event.target.value)}
            />
          </label>
          <label>
            {zh ? "结束" : "To"}{" "}
            <Input
              type="date"
              value={to}
              onChange={(event) => setTo(event.target.value)}
            />
          </label>
          <Tag color="blue">advanced_evidence</Tag>
          <Typography.Text type="secondary">
            {zh
              ? "仅 Enterprise profile 可用；不包含 Prompt、响应正文或密钥。"
              : "Enterprise only; prompts, response bodies and secrets are excluded."}
          </Typography.Text>
        </Space>
      </div>
      {evidence.isError ? (
        <Alert
          style={{ marginBottom: 16 }}
          type="error"
          showIcon
          message={errorText}
          action={
            <Button size="small" onClick={() => void evidence.refetch()}>
              {zh ? "重试" : "Retry"}
            </Button>
          }
        />
      ) : null}
      <div className="v2-panel" style={{ padding: 0 }}>
        <div
          style={{
            padding: "16px 19px",
            display: "flex",
            justifyContent: "space-between",
          }}
        >
          <h3 style={{ margin: 0 }}>{zh ? "证据记录" : "Evidence records"}</h3>
          <Typography.Text type="secondary">
            {records.length} records · exported{" "}
            {evidence.data?.ExportedAt || "—"}
          </Typography.Text>
        </div>
        <ServerDataTable<EvidenceRecord>
          rowKey={(row) =>
            `${row.Kind}/${row.ResourceID}/${row.Version}/${row.OccurredAt}`
          }
          data={records}
          loading={evidence.isLoading}
          pagination={{ pageSize: 20 }}
          emptyText={
            zh ? "该时间范围没有证据记录" : "No evidence records in this range"
          }
          columns={[
            { title: "Kind", dataIndex: "Kind", key: "Kind" },
            { title: "Resource", dataIndex: "ResourceID", key: "ResourceID" },
            { title: "Version", dataIndex: "Version", key: "Version" },
            {
              title: "Security epoch",
              dataIndex: "SecurityEpoch",
              key: "SecurityEpoch",
            },
            {
              title: zh ? "时间" : "Occurred",
              dataIndex: "OccurredAt",
              key: "OccurredAt",
              render: (value: string) =>
                value ? new Date(value).toLocaleString() : "—",
            },
            {
              title: "Detail",
              dataIndex: "Detail",
              key: "Detail",
              render: (value?: Record<string, string>) => (
                <Typography.Text code>
                  {value ? JSON.stringify(value) : "—"}
                </Typography.Text>
              ),
            },
          ]}
        />
      </div>
    </section>
  );
}

export default CompliancePage;
