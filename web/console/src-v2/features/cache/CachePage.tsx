import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Button, Tag, Typography } from "antd";
import { useNavigate } from "react-router-dom";
import { api, type RuntimeResources } from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";
import { MetricCard } from "../../components/ui/MetricCard";

export function CachePage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const navigate = useNavigate();
  const runtime = useQuery({
    queryKey: ["v2", "runtime"],
    queryFn: () => api<RuntimeResources>("/api/admin/runtime"),
  });
  const cache = runtime.data?.cache;
  const semantic = cache?.semantic;

  return (
    <section>
      <PageHeader
        title={zh ? "缓存策略" : "Cache"}
        description={
          zh
            ? "Exact / Semantic 缓存配置和运行状态。"
            : "Exact and semantic cache configuration and runtime state."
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
          label={zh ? "Exact Cache" : "Exact cache"}
          value={cache?.enabled ? "enabled" : "disabled"}
          note={i18n.t("notes.runtimeSnapshot")}
          tone={cache?.enabled ? "positive" : undefined}
        />
        <MetricCard
          label={i18n.t("fields.ttl")}
          value={cache?.ttlSeconds ? `${cache.ttlSeconds}s` : "—"}
          note={i18n.t("notes.exactCacheTTL")}
        />
        <MetricCard
          label={zh ? "命名空间版本" : "Namespace version"}
          value={cache?.namespaceVersion ?? "—"}
          note={i18n.t("notes.cacheIsolation")}
        />
        <MetricCard
          label={i18n.t("fields.semantic")}
          value={semantic?.enabled ? "enabled" : "disabled"}
          note={semantic?.model || "—"}
          tone={semantic?.enabled ? "positive" : undefined}
        />
      </div>
      <div className="v2-panel">
        <h3 style={{ marginTop: 0 }}>
          {zh ? "Semantic 配置" : "Semantic configuration"}
        </h3>
        <Typography.Paragraph style={{ marginBottom: 8 }}>
          {zh ? "模型" : "Model"}: <Tag>{semantic?.model || "—"}</Tag>
          {zh ? "相似度阈值" : "Threshold"}:{" "}
          <Tag>{semantic?.threshold ?? "—"}</Tag>
        </Typography.Paragraph>
        <Typography.Text type="secondary">
          {zh
            ? "缓存配置修改走 Config Draft/Publish；可逆脱敏启用时会绕过共享缓存。"
            : "Cache changes use Config Draft/Publish. Reversible masking bypasses shared caches."}
        </Typography.Text>
      </div>
    </section>
  );
}

export default CachePage;
