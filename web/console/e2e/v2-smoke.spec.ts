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
