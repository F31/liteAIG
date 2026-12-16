import { render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, test, vi } from "vitest";
import LoginPage from "./LoginPage";

vi.mock("../../lib/api/client", () => ({
  APIError: class APIError extends Error {
    code?: string;
  },
  api: vi.fn(async (url: string) => {
    if (url.includes("oidc/config")) return { enabled: false };
    if (url.includes("password/forgot/config")) return { enabled: false };
    return {};
  }),
  setCSRFToken: vi.fn(),
}));

describe("LoginPage", () => {
  test("renders local sign-in form", async () => {
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    render(
      <QueryClientProvider client={client}>
        <MemoryRouter>
          <LoginPage />
        </MemoryRouter>
      </QueryClientProvider>,
    );
    expect(await screen.findByText("Sign in to LiteAIG")).toBeInTheDocument();
    expect(screen.getByLabelText("Username")).toBeInTheDocument();
    expect(screen.getByLabelText("Password")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Sign in" })).toBeInTheDocument();
  });
});
