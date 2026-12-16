import type { ReactNode } from "react";
import { Button, Select, Space, Tag } from "antd";
import { useLocation, useNavigate } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { useQuery } from "@tanstack/react-query";
import { api } from "../lib/api/client";
import { visibleNavigation } from "../navigation";
import type { V2NavItem } from "../navigation";
import { useV2Scope, V2_TIME_RANGES } from "../hooks/useScope";
import { DraftBar } from "../components/feedback/DraftBar";
import { useDraftStore } from "../stores/draft";

type Project = { id: string; name: string; status: string };

type Props = {
  children: ReactNode;
  profile: string;
  theme: "light" | "dark";
  onToggleTheme: () => void;
};

export function AppShell({ children, profile, theme, onToggleTheme }: Props) {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const location = useLocation();
  const zh = i18n.language.startsWith("zh");
  const groups = visibleNavigation(profile);
  const scope = useV2Scope();
  const draft = useDraftStore();
  const projects = useQuery({
    queryKey: ["v2", "projects"],
    queryFn: () => api<Project[]>("/api/admin/projects"),
  });

  const label = (item: V2NavItem) => (zh ? item.zh : item.en);
  const groupLabel = (zhLabel: string, enLabel: string) =>
    zh ? zhLabel : enLabel;

  return (
    <div className="v2-shell">
      <aside className="v2-sidebar">
        <div className="v2-brand">
          <div className="v2-logo">L</div>
          <div>
            <strong>
              {"LiteAIG"}
              <span style={{ color: "var(--v2-primary)" }}>.</span>
            </strong>
            <small>{"AI CONTROL PLANE"}</small>
          </div>
        </div>
        <nav className="v2-nav">
          {groups.map((group) => (
            <div key={group.en}>
              <div className="v2-nav-group">
                {groupLabel(group.zh, group.en)}
              </div>
              {group.items.map((item) => (
                <button
                  key={item.key}
                  type="button"
                  className={`v2-nav-item ${location.pathname === item.path ? "active" : ""}`}
                  onClick={() => navigate(item.path)}
                >
                  {label(item)}
                </button>
              ))}
            </div>
          ))}
        </nav>
        <div className="v2-side-foot">
          <Space size={6}>
            <Tag color="blue">V2</Tag>
            <span>{t("common.version", { defaultValue: "V2.0" })}</span>
          </Space>
          <div style={{ marginTop: 8 }}>{"Self-hosted control plane"}</div>
        </div>
      </aside>

      <header className="v2-topbar">
        <Space size={8} wrap>
          <Select
            value={profile}
            options={[
              { value: "lite", label: "lite" },
              { value: "standard", label: "standard" },
              { value: "enterprise", label: "enterprise" },
            ]}
            style={{ width: 120 }}
            disabled
            aria-label={zh ? "配置档" : "Profile"}
          />
          <Select
            value="all"
            options={[
              { value: "all", label: zh ? "全部项目" : "All projects" },
            ]}
            style={{ width: 130 }}
            disabled
            aria-label={zh ? "项目范围" : "Project scope"}
          />
        </Space>
        <div style={{ flex: 1 }} />
        <Button
          onClick={() => void i18n.changeLanguage(zh ? "en-US" : "zh-CN")}
        >
          {zh ? "EN" : "中文"}
        </Button>
        <Button onClick={onToggleTheme}>
          {theme === "dark" ? "Light" : "Dark"}
        </Button>
        <Tag color="blue">{zh ? "管理员" : "admin"}</Tag>
      </header>

      <main className="v2-main">{children}</main>
      <DraftBar
        count={draft.changed}
        label={
          draft.label ||
          (zh ? "未发布的配置变更" : "Unpublished config changes")
        }
        onReview={() => navigate("/config")}
        onDiscard={draft.clear}
        onPublish={() => navigate("/config")}
      />
    </div>
  );
}
