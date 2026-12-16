import { useState } from "react";
import { Button, Input, Space, Tag, Typography } from "antd";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api } from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";
import { ServerDataTable } from "../../components/tables/ServerDataTable";

type Hop = {
  order: number;
  agentId: string;
  model: string;
  cost: number;
  outcome: string;
};
type Graph = { rootTask: string; totalCost: number; hops: Hop[] };

export function AgentGraphPage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const [input, setInput] = useState("");
  const [rootTask, setRootTask] = useState("");
  const graph = useQuery({
    queryKey: ["v2", "agent-graph", rootTask],
    queryFn: () =>
      api<Graph>(`/api/admin/agent-graph/${encodeURIComponent(rootTask)}`),
    enabled: Boolean(rootTask),
    retry: false,
  });

  return (
    <section>
      <PageHeader
        title={zh ? "Agent 调用图" : "Agent graph"}
        description={
          zh
            ? "按 Root Task 查看 Agent 调用链、模型、成本与结果。回调 URL、Token 和正文不会展示。"
            : "Inspect the agent call chain, models, cost and outcomes for a root task. Callback URLs, tokens and bodies are never shown."
        }
        actions={
          <Space.Compact>
            <Input
              value={input}
              onChange={(event) => setInput(event.target.value)}
              onPressEnter={() => setRootTask(input.trim())}
              placeholder={zh ? "Root Task ID" : "Root task ID"}
              style={{ width: 320 }}
            />
            <Button type="primary" onClick={() => setRootTask(input.trim())}>
              {zh ? "查询" : "Load"}
            </Button>
          </Space.Compact>
        }
      />
      {graph.data ? (
        <Space wrap style={{ marginBottom: 16 }}>
          <Tag color="blue">{graph.data.rootTask}</Tag>
          <Typography.Text strong>
            {zh ? "总成本" : "Total cost"}: {graph.data.totalCost.toFixed(4)}
          </Typography.Text>
        </Space>
      ) : null}
      <div className="v2-panel" style={{ padding: 0 }}>
        <ServerDataTable<Hop>
          rowKey="order"
          data={graph.data?.hops}
          loading={graph.isLoading}
          error={graph.isError ? graph.error : undefined}
          onRetry={() => void graph.refetch()}
          pagination={false}
          emptyText={
            rootTask
              ? zh
                ? "该任务没有 Agent 调用记录"
                : "No agent hops for this task"
              : zh
                ? "输入 Root Task ID 查询"
                : "Enter a root task ID"
          }
          columns={[
            { title: "#", dataIndex: "order", key: "order" },
            {
              title: zh ? "Agent" : "Agent",
              dataIndex: "agentId",
              key: "agentId",
            },
            { title: zh ? "模型" : "Model", dataIndex: "model", key: "model" },
            {
              title: zh ? "成本" : "Cost",
              dataIndex: "cost",
              key: "cost",
              render: (value: number) => value.toFixed(4),
            },
            {
              title: zh ? "结果" : "Outcome",
              dataIndex: "outcome",
              key: "outcome",
              render: (value: string) => (
                <Tag color={value === "success" ? "green" : "red"}>{value}</Tag>
              ),
            },
          ]}
        />
      </div>
    </section>
  );
}

export default AgentGraphPage;
