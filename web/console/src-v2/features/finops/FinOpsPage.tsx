import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Button, Select, Space, Tag, Typography } from "antd";
import { useNavigate } from "react-router-dom";
import {
  api,
  type FinOpsView,
  type RecommendationView,
} from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";
import { MetricCard } from "../../components/ui/MetricCard";
import { ServerDataTable } from "../../components/tables/ServerDataTable";
import { formatMoney } from "../../components/ui/MoneyDisplay";
import { V2_CURRENCIES, useCurrency } from "../../hooks/useCurrency";

export function FinOpsPage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const navigate = useNavigate();
  const finops = useQuery({
    queryKey: ["v2", "finops"],
    queryFn: () => api<FinOpsView>("/api/admin/finops"),
  });
  const recommendations = useQuery({
    queryKey: ["v2", "recommendations"],
    queryFn: () => api<RecommendationView[]>("/api/admin/recommendations"),
  });
  const [currency, setCurrency] = useCurrency(
    (finops.data?.currency as (typeof V2_CURRENCIES)[number]) ?? "USD",
  );
  const money = (value?: number) => formatMoney(value, currency, i18n.language);
  const number = (value?: number) =>
    new Intl.NumberFormat(i18n.language).format(value ?? 0);
  const percent = (value?: number) => `${((value ?? 0) * 100).toFixed(1)}%`;
  const data = finops.data;

  return (
    <section>
      <PageHeader
        title={zh ? "用量与成本" : "Usage & cost"}
        description={
          zh
            ? "请求、Token、缓存节省、成本和优化建议。金额为参考估算，不是供应商实际账单。"
            : "Requests, tokens, cache savings, cost and recommendations. Amounts are reference estimates, not provider invoices."
        }
        actions={
          <Space>
            <span>{zh ? "展示币种" : "Display currency"}</span>
            <Select
              value={currency}
              onChange={setCurrency}
              options={V2_CURRENCIES.map((code) => ({
                value: code,
                label: code,
              }))}
              style={{ width: 96 }}
            />
          </Space>
        }
      />
      <div className="v2-kpis">
        <MetricCard
          label={zh ? "请求" : "Requests"}
          value={number(data?.requests)}
          note={i18n.t("notes.totalRequests")}
        />
        <MetricCard
          label={zh ? "输入 / 输出 Token" : "Input / output tokens"}
          value={`${number(data?.inputTokens)} / ${number(data?.outputTokens)}`}
          note={i18n.t("notes.ledgerUsage")}
        />
        <MetricCard
          label={zh ? "花费" : "Spend"}
          value={money(data?.spend)}
          note={i18n.t("notes.providerReferenceCost")}
        />
        <MetricCard
          label={zh ? "缓存命中" : "Cache hits"}
          value={percent(data?.cacheHitRate)}
          note={`${number(data?.cacheHits)} requests`}
        />
        <MetricCard
          label={zh ? "缓存预估节省" : "Cache savings"}
          value={money(data?.cacheSavings)}
          note={data?.estimateVersion || "reference"}
          tone="positive"
        />
        <MetricCard
          label={zh ? "重试/回退成本" : "Retry / fallback cost"}
          value={money((data?.retryCost ?? 0) + (data?.fallbackCost ?? 0))}
          note={i18n.t("notes.extraProviderCost")}
        />
      </div>
      <div className="v2-panel" style={{ marginBottom: 16 }}>
        <Typography.Text type="secondary">
          {zh
            ? `参考价版本 ${data?.estimateVersion || "-"}；缓存节省基于参考价估算，${number(data?.unpricedSavedTokens)} 个节省 Token 暂未定价。币种切换仅改变展示单位，不做汇率换算。`
            : `Reference version ${data?.estimateVersion || "-"}; cache savings are estimates and ${number(data?.unpricedSavedTokens)} saved tokens are unpriced. Currency selection formats only; no FX conversion is applied.`}
        </Typography.Text>
      </div>

      <div className="v2-panel" style={{ padding: 0, marginBottom: 16 }}>
        <div style={{ padding: "16px 19px" }}>
          <h3 style={{ margin: 0 }}>{zh ? "按项目" : "By project"}</h3>
        </div>
        <ServerDataTable<NonNullable<FinOpsView["byProject"]>[number]>
          rowKey="projectId"
          data={data?.byProject}
          loading={finops.isLoading}
          error={finops.isError ? finops.error : undefined}
          onRetry={() => void finops.refetch()}
          pagination={false}
          columns={[
            {
              title: zh ? "项目" : "Project",
              dataIndex: "projectName",
              key: "projectName",
            },
            {
              title: zh ? "请求" : "Requests",
              dataIndex: "requests",
              key: "requests",
            },
            {
              title: zh ? "花费" : "Spend",
              dataIndex: "spend",
              key: "spend",
              render: (value: number) => money(value),
            },
            {
              title: zh ? "缓存命中率" : "Cache hit rate",
              dataIndex: "cacheHitRate",
              key: "cacheHitRate",
              render: (value: number) => percent(value),
            },
            {
              title: zh ? "缓存节省" : "Savings",
              dataIndex: "cacheSavings",
              key: "cacheSavings",
              render: (value: number) => money(value),
            },
          ]}
        />
      </div>

      <div className="v2-panel" style={{ padding: 0, marginBottom: 16 }}>
        <div style={{ padding: "16px 19px" }}>
          <h3 style={{ margin: 0 }}>{zh ? "按模型" : "By model"}</h3>
        </div>
        <ServerDataTable<NonNullable<FinOpsView["byModel"]>[number]>
          rowKey="logicalModel"
          data={data?.byModel}
          loading={finops.isLoading}
          error={finops.isError ? finops.error : undefined}
          onRetry={() => void finops.refetch()}
          columns={[
            {
              title: zh ? "逻辑模型" : "Logical model",
              dataIndex: "logicalModel",
              key: "logicalModel",
            },
            {
              title: zh ? "请求" : "Requests",
              dataIndex: "requests",
              key: "requests",
            },
            {
              title: zh ? "花费" : "Spend",
              dataIndex: "spend",
              key: "spend",
              render: (value: number) => money(value),
            },
            {
              title: zh ? "重试 / 回退" : "Retry / fallback",
              key: "retryFallback",
              render: (_, row) => `${row.retryCount} / ${row.fallbackCount}`,
            },
            {
              title: zh ? "缓存命中率" : "Cache hit rate",
              dataIndex: "cacheHitRate",
              key: "cacheHitRate",
              render: (value: number) => percent(value),
            },
            {
              title: zh ? "缓存节省" : "Savings",
              dataIndex: "cacheSavings",
              key: "cacheSavings",
              render: (value: number) => money(value),
            },
          ]}
        />
      </div>

      <div className="v2-panel">
        <h3 style={{ marginTop: 0 }}>{zh ? "优化建议" : "Recommendations"}</h3>
        {recommendations.data?.length ? (
          recommendations.data.map((item) => (
            <div
              key={item.id}
              style={{
                borderTop: "1px solid var(--v2-line)",
                padding: "12px 0",
                display: "flex",
                gap: 12,
                justifyContent: "space-between",
              }}
            >
              <div>
                <Typography.Text strong>{item.title}</Typography.Text>
                <Typography.Paragraph
                  style={{ margin: "4px 0 0", color: "var(--v2-muted)" }}
                >
                  {item.explanation}
                </Typography.Paragraph>
              </div>
              <Space>
                <Tag color="blue">{item.metric}</Tag>
                {item.acceptable ? (
                  <Button size="small" onClick={() => navigate("/config")}>
                    {zh ? "查看配置" : "Open config"}
                  </Button>
                ) : null}
              </Space>
            </div>
          ))
        ) : (
          <Typography.Text type="secondary">
            {zh ? "暂无建议" : "No recommendations"}
          </Typography.Text>
        )}
      </div>
    </section>
  );
}

export default FinOpsPage;
