import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import {
  ConfirmDialog,
  DataTable,
  FormField,
  PageHeader,
} from "../ui/patterns";

describe("Reusable UI patterns", () => {
  it("renders PageHeader with title, description, and actions", () => {
    render(
      <PageHeader
        title="Contacts"
        description="Manage customer contacts"
        actions={<button type="button">New Contact</button>}
      />,
    );

    expect(
      screen.getByRole("heading", { level: 1, name: "Contacts" }),
    ).toBeInTheDocument();
    expect(screen.getByText("Manage customer contacts")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "New Contact" }),
    ).toBeInTheDocument();
  });

  it("renders FormField with label and validation error", () => {
    const onChange = vi.fn();
    render(
      <FormField
        name="email"
        label="Email"
        value=""
        onChange={onChange}
        errorMessage="Email is required"
      />,
    );

    expect(screen.getByLabelText("Email")).toBeInTheDocument();
    expect(screen.getByText("Email is required")).toBeInTheDocument();
  });

  it("renders DataTable rows and empty state", () => {
    const columns = [
      {
        key: "name",
        header: "Name",
        render: (row: { id: string; name: string }) => row.name,
      },
    ];

    const { rerender } = render(
      <DataTable
        ariaLabel="Sample table"
        columns={columns}
        rows={[{ id: "1", name: "Acme Corp" }]}
        getRowKey={(r) => r.id}
      />,
    );

    expect(screen.getByText("Acme Corp")).toBeInTheDocument();

    rerender(
      <DataTable
        ariaLabel="Sample table"
        columns={columns}
        rows={[]}
        getRowKey={(r) => r.id}
        emptyTitle="No rows"
      />,
    );

    expect(screen.getByText("No rows")).toBeInTheDocument();
  });

  it("renders ConfirmDialog and triggers onConfirm", () => {
    const onConfirm = vi.fn();
    const onOpenChange = vi.fn();

    render(
      <ConfirmDialog
        isOpen
        onOpenChange={onOpenChange}
        title="Delete record"
        description="This action cannot be undone."
        confirmLabel="Delete"
        isDestructive
        onConfirm={onConfirm}
      />,
    );

    expect(screen.getByText("Delete record")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Delete" }));
    expect(onConfirm).toHaveBeenCalledTimes(1);
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });
});
