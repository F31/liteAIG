import { expect, test } from "@playwright/test";

test("setup, login and core pages", async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem("liteaig-lang", "en-US"));
  await page.goto("/setup");

  await expect(
    page.getByRole("heading", { name: "First-call setup" }),
  ).toBeVisible();
  await page.getByLabel("Administrator username").fill("admin");
  await page.getByLabel("Administrator password").fill("password-123456");
  await page.getByLabel("Tenant name").fill("Acme");

  await page.locator(".ant-select").first().click();
  await page
    .locator(".ant-select-item-option", { hasText: "OpenAI Compatible" })
    .click();
  await page.getByLabel("Provider endpoint").fill("http://127.0.0.1:8113");
  await page.getByLabel("Provider credential").fill("sk-test-provider");
  await page
    .getByRole("button", { name: "Create initial configuration" })
    .click();

  await expect(page.getByText(/sk-lia-v1/).first()).toBeVisible();
  await page.goto("/login");
  await page.getByLabel("Username").fill("admin");
  await page.getByLabel("Password").fill("password-123456");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();

  await expect(
    page.getByRole("heading", { name: "AI control plane" }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Projects" }).click();
  await expect(page.getByRole("heading", { name: "Projects" })).toBeVisible();
  await page.getByRole("button", { name: "Config changes" }).click();
  await expect(
    page.getByRole("heading", { name: "Config changes" }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Playground" }).click();
  await expect(page.getByRole("heading", { name: "Playground" })).toBeVisible();
});

test("all visible V2 pages render", async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem("liteaig-lang", "en-US"));
  await page.goto("/login");
  await page.getByLabel("Username").fill("admin");
  await page.getByLabel("Password").fill("password-123456");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "AI control plane" }),
  ).toBeVisible();

  const pages = [
    ["Dashboard", "/dashboard"],
    ["Projects", "/projects"],
    ["Models & providers", "/models"],
    ["Routing", "/routing"],
    ["API keys", "/keys"],
    ["Agents & tools", "/agents"],
    ["Guardrails", "/guardrails"],
    ["Cache", "/cache"],
    ["Limits & budgets", "/limits"],
    ["Playground", "/playground"],
    ["Requests", "/requests"],
    ["Alerts", "/alerts"],
    ["Health & circuits", "/health"],
    ["Usage & cost", "/finops"],
    ["Pricing management", "/pricing"],
    ["Profitability", "/profitability"],
    ["Local users", "/users"],
    ["Organization & attribution", "/organization"],
    ["Integrations", "/integrations"],
    ["Config changes", "/config"],
    ["Audit", "/audit"],
    ["Settings", "/settings"],
  ] as const;
  for (const [name, path] of pages) {
    await page.getByRole("button", { name }).click();
    await expect(page).toHaveURL(new RegExp(`${path}$`));
    await expect(page.locator("h1").first()).toBeVisible();
    await expect(page.locator(".v2-placeholder")).toHaveCount(0);
  }

  for (const path of ["/tenants", "/compliance"]) {
    await page.goto(path);
    await expect(page.locator("h1").first()).toBeVisible();
    await expect(page.locator(".v2-placeholder")).toHaveCount(0);
  }
});
