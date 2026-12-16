import React, { useEffect, useState } from "react";
import ReactDOM from "react-dom/client";
import { BrowserRouter } from "react-router-dom";
import { QueryClientProvider } from "@tanstack/react-query";
import { ConfigProvider, theme as antdTheme } from "antd";
import "./lib/i18n";
import "./theme/tokens.css";
import { queryClient } from "./lib/query";
import { V2App } from "./app/V2App";

function Root() {
  const [theme, setTheme] = useState<"light" | "dark">(() => {
    const stored = localStorage.getItem("liteaig-v2-theme");
    if (stored === "light" || stored === "dark") return stored;
    return window.matchMedia?.("(prefers-color-scheme: dark)").matches
      ? "dark"
      : "light";
  });

  useEffect(() => {
    document.documentElement.dataset.v2Theme = theme;
    localStorage.setItem("liteaig-v2-theme", theme);
  }, [theme]);

  useEffect(() => {
    const onThemeChange = (event: Event) => {
      const value = (event as CustomEvent<string>).detail;
      if (value === "light" || value === "dark") setTheme(value);
    };
    window.addEventListener("liteaig-v2-theme-change", onThemeChange);
    return () =>
      window.removeEventListener("liteaig-v2-theme-change", onThemeChange);
  }, []);

  return (
    <ConfigProvider
      theme={{
        algorithm:
          theme === "dark"
            ? antdTheme.darkAlgorithm
            : antdTheme.defaultAlgorithm,
        token: {
          colorPrimary: "#385bdc",
          borderRadius: 7,
          fontSize: 13,
        },
      }}
    >
      <QueryClientProvider client={queryClient}>
        <BrowserRouter>
          <V2App
            theme={theme}
            onToggleTheme={() => setTheme(theme === "dark" ? "light" : "dark")}
          />
        </BrowserRouter>
      </QueryClientProvider>
    </ConfigProvider>
  );
}

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <Root />
  </React.StrictMode>,
);
