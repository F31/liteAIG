import { useMemo, useState } from "react";
import { Button, Input, Select, Space, Tag, Typography } from "antd";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, type AuditRecord } from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";
import { ServerDataTable } from "../../components/tables/ServerDataTable";

export function AuditPage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const [query, setQuery] = useState("");
  const [action, setAction] = useState<string>();
  const [result, setResult] = useState<string>();
  const audit = useQuery({
    queryKey: ["v2", "audit"],
    queryFn: () => api<AuditRecord[]>("/api/admin/audit"),
  });
  const records = audit.data ?? [];
  const filtered = useMemo(() => {
    const needle = query.trim().toLowerCase();
    return records.filter((row) => {
      if (action && row.action !== action) return false;
      if (result && row.result !== result) return false;
      if (!needle) return true;
      return [row.action, row.resourceType, row.resourceId, row.actor]
        .join(" ")
        .toLowerCase()
        .includes(needle);
    });
  }, [action, query, records, result]);
  const actions = Array.from(new Set(records.map((row) => row.action))).filter(
    Boolean,
  );
  const results = Array.from(new Set(records.map((row) => row.result))).filter(
    Boolean,
  );

  return (
    <section>
      <PageHeader
        title={zh ? "审计日志" : "Audit"}
        description={
          zh
            ? "敏感操作、配置发布、权限和资源变更的只读审计记录。"
            : "Read-only audit trail for sensitive actions, config publishing, permissions and resource changes."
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
                ? "搜索 action / resource / actor"
                : "Search action / resource / actor"
            }
            style={{ width: 320 }}
          />
          <Select
            allowClear
            value={action}
            onChange={setAction}
            placeholder={zh ? "动作" : "Action"}
            options={actions.map((value) => ({ value, label: value }))}
            style={{ width: 190 }}
          />
          <Select
            allowClear
            value={result}
            onChange={setResult}
            placeholder={zh ? "结果" : "Result"}
            options={results.map((value) => ({ value, label: value }))}
            style={{ width: 150 }}
          />
          <Button
            onClick={() => {
              setQuery("");
              setAction(undefined);
              setResult(undefined);
            }}
          >
            {zh ? "清除筛选" : "Clear filters"}
          </Button>
          <span style={{ color: "var(--v2-muted)" }}>
            {filtered.length} / {records.length}
          </span>
        </Space>
      </div>
      <div className="v2-panel" style={{ padding: 0 }}>
        <ServerDataTable<AuditRecord>
          rowKey="id"
          data={filtered}
          loading={audit.isLoading}
          error={audit.isError ? audit.error : undefined}
          onRetry={() => void audit.refetch()}
          pagination={{ pageSize: 20 }}
          scroll={{ x: true }}
          emptyText={zh ? "暂无审计记录" : "No audit records"}
          columns={[
            { title: "Action", dataIndex: "action", key: "action" },
            {
              title: zh ? "资源" : "Resource",
              key: "resource",
              render: (_, row) => (
                <Typography.Text code>
                  {row.resourceId
                    ? `${row.resourceType} · ${row.resourceId}`
                    : row.resourceType}
                </Typography.Text>
              ),
            },
            {
              title: zh ? "操作者" : "Actor",
              dataIndex: "actor",
              key: "actor",
            },
            {
              title: zh ? "详情" : "Details",
              key: "details",
              render: (_, row) =>
                row.details ? (
                  <Typography.Text code style={{ whiteSpace: "pre-wrap" }}>
                    {JSON.stringify(row.details)}
                  </Typography.Text>
                ) : (
                  "—"
                ),
            },
            {
              title: zh ? "结果" : "Result",
              dataIndex: "result",
              key: "result",
              render: (value: string) => (
                <Tag
                  color={
                    value === "success" || value === "ok" ? "green" : "default"
                  }
                >
                  {value || "—"}
                </Tag>
              ),
            },
            {
              title: zh ? "时间" : "Occurred",
              dataIndex: "occurredAt",
              key: "occurredAt",
              render: (value?: string) =>
                value ? new Date(value).toLocaleString() : "—",
            },
          ]}
        />
      </div>
    </section>
  );
}

export default AuditPage;
