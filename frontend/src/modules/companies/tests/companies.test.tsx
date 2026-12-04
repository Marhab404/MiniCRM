import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { CompanyForm } from "../components/CompanyForm";
import { CompanyList } from "../components/CompanyList";
import type { Company } from "../types";

const sampleCompanies: Company[] = [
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
];

describe("companies module components", () => {
  it("validates CompanyForm client-side and submits valid payloads", async () => {
    const onSubmit = vi.fn().mockResolvedValue(undefined);
    render(
      <CompanyForm onSubmit={onSubmit} isSubmitting={false} error={null} />,
    );

    const submitBtn = screen.getByRole("button", { name: "Create company" });
    const form = submitBtn.closest("form");
    expect(form).not.toBeNull();
    if (form) {
      fireEvent.submit(form);
    }
    expect(
      await screen.findByText("Company name is required"),
    ).toBeInTheDocument();
    expect(onSubmit).not.toHaveBeenCalled();

    fireEvent.change(screen.getByLabelText(/Company name/i), {
      target: { value: "Acme Corporation" },
    });
    fireEvent.change(screen.getByLabelText(/Website/i), {
      target: { value: "https://acme.example.com" },
    });
    if (form) {
      fireEvent.submit(form);
    }

    await waitFor(() => {
      expect(onSubmit).toHaveBeenCalledWith(
        expect.objectContaining({
          name: "Acme Corporation",
          website: "https://acme.example.com",
        }),
      );
    });
  });

  it("renders CompanyList actions and confirms deletion", async () => {
    const onView = vi.fn();
    const onEdit = vi.fn();
    const onDelete = vi.fn().mockResolvedValue(undefined);
    const onPageChange = vi.fn();

    render(
      <CompanyList
        companies={sampleCompanies}
        total={1}
        page={1}
        pageSize={20}
        canMutate
        busyCompanyId={null}
        onView={onView}
        onEdit={onEdit}
        onDelete={onDelete}
        onPageChange={onPageChange}
      />,
    );

    fireEvent.click(
      screen.getByRole("button", { name: "View Acme Corporation" }),
    );
    expect(onView).toHaveBeenCalledWith("c-1");

    fireEvent.click(
      screen.getByRole("button", { name: "Delete Acme Corporation" }),
    );
    expect(await screen.findByText("Delete company")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Confirm delete" }));

    await waitFor(() => {
      expect(onDelete).toHaveBeenCalledWith("c-1");
    });
  });
});
