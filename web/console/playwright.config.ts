import { defineConfig } from "@playwright/test";
import { tmpdir } from "node:os";
import { join } from "node:path";

const binary = join(process.cwd(), "e2e", ".bin", "liteaig-e2e");
const dbFile = join(tmpdir(), "liteaig-v2-e2e.db");
const adminAddr = "127.0.0.1:8110";
const readyAddr = "127.0.0.1:8111";
const gatewayAddr = "127.0.0.1:8112";
const providerAddr = "127.0.0.1:8113";
const executablePath = process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE;

export default defineConfig({
  testDir: "./e2e",
  timeout: 120000,
  expect: { timeout: 15000 },
  workers: 1,
  webServer: [
    {
      command: `PROVIDER_PORT=8113 node e2e/provider-server.mjs`,
      url: `http://${providerAddr}/healthz`,
      reuseExistingServer: false,
      timeout: 30000,
    },
    {
      command: `rm -f "${dbFile}" && exec "${binary}" --db file:${dbFile} --admin-addr ${adminAddr} --ready-addr ${readyAddr} --gateway-addr ${gatewayAddr}`,
      url: `http://${adminAddr}/api/admin/oidc/config`,
      reuseExistingServer: false,
      timeout: 60000,
    },
  ],
  use: {
    baseURL: `http://${adminAddr}`,
    headless: true,
    launchOptions: executablePath ? { executablePath } : {},
  },
});
