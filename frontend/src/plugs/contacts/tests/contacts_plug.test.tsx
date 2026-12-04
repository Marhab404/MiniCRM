import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ContactsPanel } from "../index";

describe("contacts plug", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("renders read-only notice for MEMBER role while displaying contacts", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          contacts: [
            {
              id: "ct-1",
              tenantId: "t-1",
              companyId: "c-1",
              companyName: "Acme Corp",
              firstName: "Ada",
              lastName: "Lovelace",
              email: "ada@acme.example.com",
              phone: "+1-555-0199",
              jobTitle: "CTO",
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
      <ContactsPanel
        activeWorkspace={{ id: "t-1", name: "Acme", role: "MEMBER" }}
        companyOptions={[{ id: "c-1", name: "Acme Corp" }]}
      />,
    );

    expect(
      screen.getByText(/read-only access to contacts/i),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Create contact" }),
    ).not.toBeInTheDocument();

    await waitFor(() => {
      expect(screen.getByText("Ada Lovelace")).toBeInTheDocument();
    });
    expect(
      screen.getByRole("gridcell", { name: "Acme Corp" }),
    ).toBeInTheDocument();
  });
});
