import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { ContactForm } from "../components/ContactForm";
import { ContactList } from "../components/ContactList";
import type { Contact } from "../types";

const sampleContacts: Contact[] = [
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
];

describe("contacts module components", () => {
  it("validates required names in ContactForm before calling onSubmit", async () => {
    const onSubmit = vi.fn().mockResolvedValue(undefined);
    render(
      <ContactForm
        companyOptions={[{ id: "c-1", name: "Acme Corp" }]}
        onSubmit={onSubmit}
        isSubmitting={false}
        error={null}
      />,
    );

    const form = screen
      .getByRole("button", { name: "Create contact" })
      .closest("form");
    expect(form).not.toBeNull();
    if (form) {
      fireEvent.submit(form);
    }

    expect(
      await screen.findByText("First name is required"),
    ).toBeInTheDocument();
    expect(onSubmit).not.toHaveBeenCalled();

    fireEvent.change(screen.getByLabelText(/First name/i), {
      target: { value: "Ada" },
    });
    fireEvent.change(screen.getByLabelText(/Last name/i), {
      target: { value: "Lovelace" },
    });
    if (form) {
      fireEvent.submit(form);
    }

    await waitFor(() => {
      expect(onSubmit).toHaveBeenCalledWith(
        expect.objectContaining({
          firstName: "Ada",
          lastName: "Lovelace",
          companyId: "",
        }),
      );
    });
  });

  it("renders ContactList actions and confirms deletion", async () => {
    const onView = vi.fn();
    const onEdit = vi.fn();
    const onDelete = vi.fn().mockResolvedValue(undefined);
    const onPageChange = vi.fn();

    render(
      <ContactList
        contacts={sampleContacts}
        total={1}
        page={1}
        pageSize={20}
        canMutate
        busyContactId={null}
        onView={onView}
        onEdit={onEdit}
        onDelete={onDelete}
        onPageChange={onPageChange}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "View Ada Lovelace" }));
    expect(onView).toHaveBeenCalledWith("ct-1");

    fireEvent.click(
      screen.getByRole("button", { name: "Delete Ada Lovelace" }),
    );
    expect(await screen.findByText("Delete contact")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Confirm delete" }));

    await waitFor(() => {
      expect(onDelete).toHaveBeenCalledWith("ct-1");
    });
  });
});
