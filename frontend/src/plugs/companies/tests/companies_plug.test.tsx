import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { CompaniesPanel } from "../index";

describe("companies plug", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("renders read-only notice for MEMBER role while loading companies", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          companies: [
            {
              id: "c-1",
              tenantId: "t-1",
              name: "Acme Corporation",
              industry: "Software",
              website: "https://acme.example.com",
              email: "sales@acme.example.com",
              phone: "+1-555-0100",
              address: "100 Market St",
              createdAt: "2026-12-04T21:00:00Z",
              updatedAt: "2026-12-04T21:00:00Z",
            },
          ],
          total: 1,
          page: 1,
          pageSize: 20,
        }),
        { status: 200 },
      ),
    );

    render(
      <CompaniesPanel
        activeWorkspace={{ id: "t-1", name: "Acme", role: "MEMBER" }}
      />,
    );

    expect(
      screen.getByText(/read-only access to companies/i),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Create company" }),
    ).not.toBeInTheDocument();

    await waitFor(() => {
      expect(screen.getByText("Acme Corporation")).toBeInTheDocument();
    });
  });
});
