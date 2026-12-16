import { Descriptions, Select, Space, Tag, Typography } from "antd";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api } from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";
import { V2_CURRENCIES, useCurrency } from "../../hooks/useCurrency";

type Me = {
  username?: string;
  role?: string;
  authMethod?: string;
  scopes?: string[];
};
type Profile = { profile: string; capabilities: string[] };

const THEME_KEY = "liteaig-v2-theme";

function setTheme(value: "light" | "dark") {
  localStorage.setItem(THEME_KEY, value);
  window.dispatchEvent(
    new CustomEvent("liteaig-v2-theme-change", { detail: value }),
  );
}

export function SettingsPage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const me = useQuery({
    queryKey: ["v2", "settings-me"],
    queryFn: () => api<Me>("/api/admin/me"),
  });
  const profile = useQuery({
    queryKey: ["v2", "settings-profile"],
    queryFn: () => api<Profile>("/api/admin/profile"),
  });
  const [currency, setCurrency] = useCurrency();
  const theme =
    typeof window !== "undefined"
      ? localStorage.getItem(THEME_KEY) === "dark"
        ? "dark"
        : "light"
      : "light";

  return (
    <section>
      <PageHeader
        title={zh ? "系统设置" : "Settings"}
        description={
          zh
            ? "会话信息、展示偏好和能力边界；不作为后端配置修改入口。"
            : "Session information, display preferences and capability boundaries; not a backend config editor."
        }
      />
      <div className="v2-panel" style={{ marginBottom: 16 }}>
        <h3 style={{ marginTop: 0 }}>{zh ? "当前会话" : "Current session"}</h3>
        <Descriptions
          column={{ xs: 1, sm: 2 }}
          size="small"
          bordered
          items={[
            {
              key: "username",
              label: zh ? "用户名" : "Username",
              children: me.data?.username || "—",
            },
            {
              key: "role",
              label: zh ? "角色" : "Role",
              children: me.data?.role || "—",
            },
            {
              key: "auth",
              label: "Auth",
              children: me.data?.authMethod || "—",
            },
            {
              key: "scopes",
              label: "Scopes",
              children: me.data?.scopes?.length
                ? me.data.scopes.map((scope) => <Tag key={scope}>{scope}</Tag>)
                : "—",
            },
          ]}
        />
      </div>

      <div className="v2-panel" style={{ marginBottom: 16 }}>
        <h3 style={{ marginTop: 0 }}>
          {zh ? "展示偏好" : "Display preferences"}
        </h3>
        <Space direction="vertical" size="middle" style={{ width: "100%" }}>
          <div>
            <Typography.Text strong>{zh ? "语言" : "Language"}</Typography.Text>
            <div style={{ marginTop: 6 }}>
              <Select
                value={i18n.language.startsWith("zh") ? "zh-CN" : "en-US"}
                style={{ width: 180 }}
                options={[
                  { value: "zh-CN", label: "简体中文" },
                  { value: "en-US", label: "English" },
                ]}
                onChange={(value) => void i18n.changeLanguage(value)}
              />
            </div>
          </div>
          <div>
            <Typography.Text strong>{zh ? "主题" : "Theme"}</Typography.Text>
            <div style={{ marginTop: 6 }}>
              <Space>
                <Select
                  value={theme}
                  style={{ width: 180 }}
                  options={[
                    { value: "light", label: zh ? "浅色" : "Light" },
                    { value: "dark", label: zh ? "深色" : "Dark" },
                  ]}
                  onChange={(value) => setTheme(value as "light" | "dark")}
                />
              </Space>
            </div>
          </div>
          <div>
            <Typography.Text strong>
              {zh ? "展示币种" : "Display currency"}
            </Typography.Text>
            <div style={{ marginTop: 6 }}>
              <Select
                value={currency}
                style={{ width: 180 }}
                options={V2_CURRENCIES.map((code) => ({
                  value: code,
                  label: code,
                }))}
                onChange={(value) => setCurrency(value)}
              />
              <Typography.Text type="secondary" style={{ marginLeft: 12 }}>
                {zh
                  ? "仅格式化，不做汇率换算"
                  : "Formatting only; no FX conversion"}
              </Typography.Text>
            </div>
          </div>
        </Space>
      </div>

      <div className="v2-panel">
        <h3 style={{ marginTop: 0 }}>
          {zh ? "Profile 与能力" : "Profile & capabilities"}
        </h3>
        <Space wrap>
          <Tag color="blue">{profile.data?.profile ?? "—"}</Tag>
          {(profile.data?.capabilities ?? []).map((capability) => (
            <Tag key={capability}>{capability}</Tag>
          ))}
        </Space>
        <Typography.Paragraph
          type="secondary"
          style={{ marginBottom: 0, marginTop: 12 }}
        >
          {zh
            ? "Settings 页不直接修改 RuntimeSnapshot；Provider、路由、护栏、预算等变更统一走 Config Draft/Publish。"
            : "Settings does not mutate RuntimeSnapshot directly. Provider, routing, guardrail and budget changes use Config Draft/Publish."}
        </Typography.Paragraph>
      </div>
    </section>
  );
}

export default SettingsPage;
