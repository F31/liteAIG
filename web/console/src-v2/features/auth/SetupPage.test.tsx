import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, test, vi } from "vitest";
import SetupPage from "./SetupPage";

vi.mock("../../lib/api/client", () => ({
  APIError: class APIError extends Error {
    code?: string;
  },
  api: vi.fn(async () => ({
    initialized: true,
    ready: true,
    tenantName: "Acme",
    adminUsername: "admin",
  })),
}));

describe("SetupPage", () => {
  test("shows completed setup summary", async () => {
    render(
      <MemoryRouter>
        <SetupPage />
      </MemoryRouter>,
    );
    expect(
      await screen.findByText("Initialization complete"),
    ).toBeInTheDocument();
    expect(screen.getByText("Acme")).toBeInTheDocument();
    expect(screen.getByText("admin")).toBeInTheDocument();
  });
});
