import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { DealsPanel } from "../index";

describe("deals plug", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("renders read-only notice, KPIs, and switches between list and Kanban views for MEMBER role", async () => {
    const sampleDealsPayload = {
      deals: [
        {
          id: "11111111-1111-4111-8111-111111111111",
          tenantId: "22222222-2222-4222-8222-222222222222",
          title: "Platform License",
          stage: "NEGOTIATION",
          amountCents: 500000,
          expectedCloseDate: "2026-12-31",
          closedAt: null,
          assignedToUserId: "33333333-3333-4333-8333-333333333333",
          assignedToName: "Jordan Owner",
          companyId: "44444444-4444-4444-8444-444444444444",
          companyName: "Orbit Labs",
          contactId: "",
          contactName: "",
          createdAt: "2026-12-05T10:00:00Z",
          updatedAt: "2026-12-05T10:00:00Z",
        },
      ],
      total: 1,
      page: 1,
      pageSize: 20,
    };

    const sampleKPIsPayload = {
      totalDeals: 1,
      openDeals: 1,
      wonDeals: 0,
      lostDeals: 0,
      totalValueCents: 500000,
      openValueCents: 500000,
      wonValueCents: 0,
      conversionRate: 0,
    };

    vi.spyOn(globalThis, "fetch").mockImplementation((input) => {
      const url = typeof input === "string" ? input : input.toString();
      if (url.includes("/deals/summary")) {
        return Promise.resolve(
          new Response(JSON.stringify(sampleKPIsPayload), { status: 200 }),
        );
      }
      return Promise.resolve(
        new Response(JSON.stringify(sampleDealsPayload), { status: 200 }),
      );
    });

    render(
      <DealsPanel
        activeWorkspace={{
          id: "22222222-2222-4222-8222-222222222222",
          name: "Orbit Org",
          role: "MEMBER",
        }}
        companyOptions={[
          { id: "44444444-4444-4444-8444-444444444444", label: "Orbit Labs" },
        ]}
        contactOptions={[]}
        memberOptions={[]}
      />,
    );

    expect(
      screen.getByText(/read-only access to the sales pipeline/i),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Create deal" }),
    ).not.toBeInTheDocument();

    await waitFor(() => {
      expect(screen.getByText("Platform License")).toBeInTheDocument();
    });
    expect(screen.getAllByText("$5,000.00").length).toBeGreaterThan(0);

    fireEvent.click(screen.getByRole("button", { name: "Kanban view" }));
    await waitFor(() => {
      expect(
        screen.getByLabelText("Sales pipeline Kanban board"),
      ).toBeInTheDocument();
    });
  });
});
