import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api } from "../../lib/api/client";
import { MetricCard } from "../../components/ui/MetricCard";
import { MoneyDisplay } from "../../components/ui/MoneyDisplay";
import { PageHeader } from "../../components/ui/PageHeader";
import { useCurrency } from "../../hooks/useCurrency";

type DashboardView = {
  requests: number;
  inputTokens: number;
  outputTokens: number;
  avgLatencyMS: number;
  configVersion: number;
  spend?: number;
};

export function DashboardPage() {
  const { t, i18n } = useTranslation();
  const [currency] = useCurrency();
  const dashboard = useQuery({
    queryKey: ["v2", "dashboard"],
    queryFn: () => api<DashboardView>("/api/admin/dashboard"),
  });
  const data = dashboard.data;
  const tokens = (data?.inputTokens ?? 0) + (data?.outputTokens ?? 0);
  const number = (value?: number) =>
    new Intl.NumberFormat(i18n.language).format(value ?? 0);

  return (
    <section>
      <PageHeader
        title={t("dashboard.title", { defaultValue: "运行概览" })}
        description={t("dashboard.subtitle", {
          defaultValue: "统一观测请求、预算、安全治理与调用成本。",
        })}
      />
      <div className="v2-kpis">
        <MetricCard
          label={t("dashboard.requests", { defaultValue: "请求总量" })}
          value={number(data?.requests)}
          note={t("dashboard.requestsNote")}
        />
        <MetricCard
          label={t("dashboard.tokens", { defaultValue: "Token" })}
          value={number(tokens)}
          note={t("dashboard.tokensNote")}
        />
        <MetricCard
          label={t("dashboard.latency", { defaultValue: "平均延迟" })}
          value={`${number(data?.avgLatencyMS)} ms`}
          note={t("dashboard.latencyNote")}
        />
        <MetricCard
          label={t("dashboard.configuration", { defaultValue: "配置版本" })}
          value={number(data?.configVersion)}
          note={t("dashboard.configurationNote")}
        />
        <MetricCard
          label={t("dashboard.spend", { defaultValue: "花费" })}
          value={
            <MoneyDisplay
              value={data?.spend}
              currency={currency}
              locale={i18n.language}
            />
          }
          note={t("dashboard.spendNote")}
        />
        <MetricCard
          label={t("dashboard.health", { defaultValue: "状态" })}
          value={t("dashboard.ready")}
          note={t("dashboard.statusNote")}
        />
      </div>
      <div className="v2-panel">
        <p style={{ margin: 0, color: "var(--v2-muted)" }}>
          {t("dashboard.subtitle")}
        </p>
      </div>
    </section>
  );
}
