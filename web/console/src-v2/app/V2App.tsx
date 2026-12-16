import { lazy, Suspense, useEffect } from "react";
import {
  Navigate,
  Route,
  Routes,
  useLocation,
  useNavigate,
} from "react-router-dom";
import { Spin } from "antd";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  api,
  APIError,
  setCSRFToken,
  UNAUTHORIZED_EVENT,
} from "../lib/api/client";
import { useAuth } from "../lib/auth";
import { visibleNavigation } from "../navigation";
import { AppShell } from "../layouts/AppShell";
import { ComingSoon } from "../features/shared/ComingSoon";
import { DashboardPage } from "../features/dashboard/DashboardPage";
import { ProfileProvider } from "../context/ProfileContext";

const ProjectsPage = lazy(() => import("../features/projects/ProjectsPage"));
const ModelsPage = lazy(() => import("../features/models/ModelsPage"));
const ConfigPage = lazy(() => import("../features/config/ConfigPage"));
const KeysPage = lazy(() => import("../features/keys/KeysPage"));
const RequestsPage = lazy(() => import("../features/requests/RequestsPage"));
const HealthPage = lazy(() => import("../features/health/HealthPage"));
const AlertsPage = lazy(() => import("../features/alerts/AlertsPage"));
const RoutingPage = lazy(() => import("../features/routing/RoutingPage"));
const GuardrailsPage = lazy(
  () => import("../features/guardrails/GuardrailsPage"),
);
const CachePage = lazy(() => import("../features/cache/CachePage"));
const LimitsPage = lazy(() => import("../features/limits/LimitsPage"));
const PlaygroundPage = lazy(
  () => import("../features/playground/PlaygroundPage"),
);
const AgentsPage = lazy(() => import("../features/agents/AgentsPage"));
const FederationPage = lazy(
  () => import("../features/federation/FederationPage"),
);
const AgentGraphPage = lazy(
  () => import("../features/agentgraph/AgentGraphPage"),
);
const SystemConfigPage = lazy(
  () => import("../features/systemconfig/SystemConfigPage"),
);
const AuditRetentionPage = lazy(
  () => import("../features/retention/AuditRetentionPage"),
);
const UsersPage = lazy(() => import("../features/users/UsersPage"));
const OrganizationPage = lazy(
  () => import("../features/organization/OrganizationPage"),
);
const AuditPage = lazy(() => import("../features/audit/AuditPage"));
const FinOpsPage = lazy(() => import("../features/finops/FinOpsPage"));
const SettingsPage = lazy(() => import("../features/settings/SettingsPage"));
const TenantsPage = lazy(() => import("../features/tenants/TenantsPage"));
const CompliancePage = lazy(
  () => import("../features/compliance/CompliancePage"),
);
const IntegrationsPage = lazy(
  () => import("../features/integrations/IntegrationsPage"),
);
const PricingPage = lazy(() => import("../features/pricing/PricingPage"));
const ProfitabilityPage = lazy(
  () => import("../features/profitability/ProfitabilityPage"),
);

const Login = lazy(() => import("../features/auth/LoginPage"));
const Setup = lazy(() => import("../features/auth/SetupPage"));

type MeResponse = {
  tenantId?: string;
  username?: string;
  role?: string;
  scopes?: string[];
  authMethod?: string;
  csrfToken?: string;
};

type ProfileResponse = { profile: string; capabilities: string[] };

export function V2App({
  theme,
  onToggleTheme,
}: {
  theme: "light" | "dark";
  onToggleTheme: () => void;
}) {
  const { i18n } = useTranslation();
  const navigate = useNavigate();
  const location = useLocation();
  const setAuth = useAuth((state) => state.setAuth);
  const resetAuth = useAuth((state) => state.resetAuth);
  const authRoute =
    location.pathname === "/login" || location.pathname === "/setup";

  const me = useQuery({
    queryKey: ["v2", "me"],
    queryFn: () => api<MeResponse>("/api/admin/me"),
    enabled: !authRoute,
    retry: false,
  });
  const setup = useQuery({
    queryKey: ["v2", "setup-status"],
    queryFn: () =>
      api<{ initialized: boolean; ready: boolean }>("/api/admin/setup/status"),
    retry: false,
  });
  const profile = useQuery({
    queryKey: ["v2", "profile"],
    queryFn: () => api<ProfileResponse>("/api/admin/profile"),
    enabled: !!me.data,
    retry: false,
  });

  useEffect(() => {
    if (!me.data) return;
    if (me.data.csrfToken) setCSRFToken(me.data.csrfToken);
    setAuth({
      username: me.data.username,
      role: me.data.role,
      scopes: me.data.scopes,
      authMethod: me.data.authMethod,
    });
  }, [me.data, setAuth]);

  useEffect(() => {
    const onUnauthorized = () => {
      resetAuth();
      if (!authRoute) navigate("/login", { replace: true });
    };
    window.addEventListener(UNAUTHORIZED_EVENT, onUnauthorized);
    return () => window.removeEventListener(UNAUTHORIZED_EVENT, onUnauthorized);
  }, [authRoute, navigate, resetAuth]);

  if (location.pathname === "/login") {
    return (
      <Suspense fallback={<Spin />}>
        <Login />
      </Suspense>
    );
  }
  if (location.pathname === "/setup") {
    return (
      <Suspense fallback={<Spin />}>
        <Setup />
      </Suspense>
    );
  }
  if (setup.isLoading) return <Spin fullscreen />;
  if (setup.data && setup.data.ready === false) {
    return <Navigate to="/setup" replace />;
  }
  if (me.isLoading) return <Spin fullscreen />;
  if (!me.data) {
    return <Navigate to="/login" replace />;
  }

  const profileName = profile.data?.profile ?? "lite";
  const nav = visibleNavigation(profileName, me.data.role);
  const current = nav
    .flatMap((g) => g.items)
    .find((item) => item.path === location.pathname);
  const title = current
    ? i18n.language.startsWith("zh")
      ? current.zh
      : current.en
    : "LiteAIG Console V2";

  return (
    <ProfileProvider
      profile={profileName}
      capabilities={profile.data?.capabilities ?? []}
    >
      <AppShell
        profile={profileName}
        theme={theme}
        onToggleTheme={onToggleTheme}
      >
        <Routes>
          <Route path="/dashboard" element={<DashboardPage />} />
          <Route
            path="/projects"
            element={
              <Suspense fallback={<Spin />}>
                <ProjectsPage />
              </Suspense>
            }
          />
          <Route
            path="/models"
            element={
              <Suspense fallback={<Spin />}>
                <ModelsPage />
              </Suspense>
            }
          />
          <Route
            path="/config"
            element={
              <Suspense fallback={<Spin />}>
                <ConfigPage />
              </Suspense>
            }
          />
          <Route
            path="/keys"
            element={
              <Suspense fallback={<Spin />}>
                <KeysPage />
              </Suspense>
            }
          />
          <Route
            path="/requests"
            element={
              <Suspense fallback={<Spin />}>
                <RequestsPage />
              </Suspense>
            }
          />
          <Route
            path="/requests/:id"
            element={
              <Suspense fallback={<Spin />}>
                <RequestsPage />
              </Suspense>
            }
          />
          <Route
            path="/health"
            element={
              <Suspense fallback={<Spin />}>
                <HealthPage />
              </Suspense>
            }
          />
          <Route
            path="/alerts"
            element={
              <Suspense fallback={<Spin />}>
                <AlertsPage />
              </Suspense>
            }
          />
          <Route
            path="/routing"
            element={
              <Suspense fallback={<Spin />}>
                <RoutingPage />
              </Suspense>
            }
          />
          <Route
            path="/guardrails"
            element={
              <Suspense fallback={<Spin />}>
                <GuardrailsPage />
              </Suspense>
            }
          />
          <Route
            path="/cache"
            element={
              <Suspense fallback={<Spin />}>
                <CachePage />
              </Suspense>
            }
          />
          <Route
            path="/limits"
            element={
              <Suspense fallback={<Spin />}>
                <LimitsPage />
              </Suspense>
            }
          />
          <Route
            path="/playground"
            element={
              <Suspense fallback={<Spin />}>
                <PlaygroundPage />
              </Suspense>
            }
          />
          <Route
            path="/agents"
            element={
              <Suspense fallback={<Spin />}>
                <AgentsPage />
              </Suspense>
            }
          />
          <Route
            path="/users"
            element={
              <Suspense fallback={<Spin />}>
                <UsersPage />
              </Suspense>
            }
          />
          <Route
            path="/organization"
            element={
              <Suspense fallback={<Spin />}>
                <OrganizationPage />
              </Suspense>
            }
          />
          <Route
            path="/federation"
            element={
              <Suspense fallback={<Spin />}>
                <FederationPage />
              </Suspense>
            }
          />
          <Route
            path="/agent-graph"
            element={
              <Suspense fallback={<Spin />}>
                <AgentGraphPage />
              </Suspense>
            }
          />
          <Route
            path="/system-config"
            element={
              <Suspense fallback={<Spin />}>
                <SystemConfigPage />
              </Suspense>
            }
          />
          <Route
            path="/audit-retention"
            element={
              <Suspense fallback={<Spin />}>
                <AuditRetentionPage />
              </Suspense>
            }
          />
          <Route
            path="/audit"
            element={
              <Suspense fallback={<Spin />}>
                <AuditPage />
              </Suspense>
            }
          />
          <Route
            path="/finops"
            element={
              <Suspense fallback={<Spin />}>
                <FinOpsPage />
              </Suspense>
            }
          />
          <Route
            path="/settings"
            element={
              <Suspense fallback={<Spin />}>
                <SettingsPage />
              </Suspense>
            }
          />
          <Route
            path="/tenants"
            element={
              <Suspense fallback={<Spin />}>
                <TenantsPage />
              </Suspense>
            }
          />
          <Route
            path="/compliance"
            element={
              <Suspense fallback={<Spin />}>
                <CompliancePage />
              </Suspense>
            }
          />
          <Route
            path="/integrations"
            element={
              <Suspense fallback={<Spin />}>
                <IntegrationsPage />
              </Suspense>
            }
          />
          <Route
            path="/pricing"
            element={
              <Suspense fallback={<Spin />}>
                <PricingPage />
              </Suspense>
            }
          />
          <Route
            path="/profitability"
            element={
              <Suspense fallback={<Spin />}>
                <ProfitabilityPage />
              </Suspense>
            }
          />
          <Route path="*" element={<ComingSoon title={title} />} />
        </Routes>
      </AppShell>
    </ProfileProvider>
  );
}
