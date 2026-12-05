import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { DealDetailCard } from "../components/DealDetailCard";
import { DealForm } from "../components/DealForm";
import { DealKPICards } from "../components/DealKPICards";
import { DealKanbanBoard } from "../components/DealKanbanBoard";
import { DealList } from "../components/DealList";
import type { Deal, PipelineKPIs } from "../types";

const sampleDeals: Deal[] = [
  {
    id: "d-1",
    tenantId: "t-1",
    title: "Enterprise Cloud Deal",
    stage: "NEGOTIATION",
    amountCents: 1250000,
    expectedCloseDate: "2026-12-31",
    closedAt: null,
    assignedToUserId: "u-1",
    assignedToName: "Jordan Owner",
    companyId: "c-1",
    companyName: "Orbit Labs",
    contactId: "ct-1",
    contactName: "Ada Lovelace",
    createdAt: "2026-12-05T10:00:00Z",
    updatedAt: "2026-12-05T10:00:00Z",
  },
];

describe("deals module components", () => {
  it("renders Pipeline KPI cards with formatted values", () => {
    const kpis: PipelineKPIs = {
      totalDeals: 4,
      openDeals: 2,
      wonDeals: 1,
      lostDeals: 1,
      totalValueCents: 1500000,
      openValueCents: 500000,
      wonValueCents: 750000,
      conversionRate: 50,
    };

    render(<DealKPICards kpis={kpis} isLoading={false} />);

    expect(screen.getByText("$15,000.00")).toBeInTheDocument();
    expect(screen.getByText("50.0%")).toBeInTheDocument();
    expect(screen.getByText("1 won / 2 closed")).toBeInTheDocument();
  });

  it("validates required title in DealForm before calling onSubmit", async () => {
    const onSubmit = vi.fn().mockResolvedValue(undefined);
    render(
      <DealForm
        companyOptions={[
          { id: "11111111-1111-4111-8111-111111111111", label: "Orbit Labs" },
        ]}
        contactOptions={[
          {
            id: "22222222-2222-4222-8222-222222222222",
            label: "Ada Lovelace",
          },
        ]}
        memberOptions={[
          {
            id: "33333333-3333-4333-8333-333333333333",
            label: "Jordan Owner",
          },
        ]}
        onSubmit={onSubmit}
        isSubmitting={false}
        error={null}
      />,
    );

    const form = screen
      .getByRole("button", { name: "Create deal" })
      .closest("form");
    expect(form).not.toBeNull();
    if (form) {
      fireEvent.submit(form);
    }

    expect(
      await screen.findByText("Deal title is required"),
    ).toBeInTheDocument();
    expect(onSubmit).not.toHaveBeenCalled();

    fireEvent.change(screen.getByLabelText(/Deal title/i), {
      target: { value: "Northwind Renewal" },
    });
    fireEvent.change(screen.getByLabelText(/Deal value/i), {
      target: { value: "4250.50" },
    });
    if (form) {
      fireEvent.submit(form);
    }

    await waitFor(() => {
      expect(onSubmit).toHaveBeenCalledWith(
        expect.objectContaining({
          title: "Northwind Renewal",
          stage: "NEW",
          amountCents: 425050,
        }),
      );
    });
  });

  it("renders DealList actions and confirms deletion", async () => {
    const onView = vi.fn();
    const onEdit = vi.fn();
    const onDelete = vi.fn().mockResolvedValue(undefined);

    render(
      <DealList
        deals={sampleDeals}
        total={1}
        page={1}
        pageSize={20}
        canMutate
        busyDealId={null}
        onView={onView}
        onEdit={onEdit}
        onDelete={onDelete}
        onPageChange={vi.fn()}
      />,
    );

    fireEvent.click(
      screen.getByRole("button", { name: "View Enterprise Cloud Deal" }),
    );
    expect(onView).toHaveBeenCalledWith("d-1");

    fireEvent.click(
      screen.getByRole("button", { name: "Delete Enterprise Cloud Deal" }),
    );
    expect(await screen.findByText("Delete deal")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Confirm delete" }));

    await waitFor(() => {
      expect(onDelete).toHaveBeenCalledWith("d-1");
    });
  });

  it("renders DealKanbanBoard columns and DealDetailCard status history", () => {
    render(
      <>
        <DealKanbanBoard
          deals={sampleDeals}
          canMutate
          busyDealId={null}
          onView={vi.fn()}
          onTransitionStage={vi.fn().mockResolvedValue(undefined)}
        />
        <DealDetailCard
          detail={{
            deal: sampleDeals[0],
            history: [
              {
                id: "h-1",
                dealId: "d-1",
                fromStage: "NEW",
                toStage: "NEGOTIATION",
                changedByUserId: "u-1",
                changedByName: "Jordan Owner",
                changedAt: "2026-12-05T11:00:00Z",
              },
            ],
          }}
          canMutate
          onEdit={vi.fn()}
          onClose={vi.fn()}
        />
      </>,
    );

    expect(
      screen.getByLabelText("Negotiation stage column"),
    ).toBeInTheDocument();
    expect(screen.getByText("New -> Negotiation")).toBeInTheDocument();
  });
});
