import { cleanup, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, expect, test, vi } from "vitest";
import { useCapability } from "./profile";

function Probe() {
  return <span>{useCapability("federation") ? "enabled" : "disabled"}</span>;
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test("capability gate follows the admin profile response", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          profile: "lite",
          capabilities: ["core_governance", "guardrails"],
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      ),
    ),
  );
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <Probe />
    </QueryClientProvider>,
  );
  expect(await screen.findByText("disabled")).toBeInTheDocument();
});
