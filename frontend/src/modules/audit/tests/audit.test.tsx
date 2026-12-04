import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { AuditFilters } from "../components/AuditFilters";
import { AuditTable } from "../components/AuditTable";
import type { AuditEvent } from "../types";

const sampleEvents: AuditEvent[] = [
  {
    event_id: "11111111-1111-4111-8111-111111111111",
    tenant_id: "22222222-2222-4222-8222-222222222222",
    user_id: "33333333-3333-4333-8333-333333333333",
    role_id: "ADMIN",
    resource_id: "44444444-4444-4444-8444-444444444444",
    resource_type: "membership",
    action: "membership.add",
    status: "SUCCESS",
    error_code: null,
    duration_ms: 7,
    event_time: "2026-12-04T20:00:00Z",
  },
  {
    event_id: "55555555-5555-4555-8555-555555555555",
    tenant_id: "22222222-2222-4222-8222-222222222222",
    user_id: "66666666-6666-4666-8666-666666666666",
    role_id: "MEMBER",
    resource_id: null,
    resource_type: "audit",
    action: "audit.list",
    status: "DENIED",
    error_code: "FORBIDDEN",
    duration_ms: 2,
    event_time: "2026-12-04T20:01:00Z",
  },
];

describe("audit module components", () => {
  it("submits and resets audit filters cleanly", () => {
    const onApply = vi.fn();
    render(
      <AuditFilters
        filter={{
          status: "",
          resourceType: "",
          action: "",
          page: 1,
          pageSize: 20,
        }}
        isLoading={false}
        onApply={onApply}
      />,
    );

    fireEvent.change(screen.getByLabelText(/Action contains/i), {
      target: { value: "  workspace.update  " },
    });
    const form = screen
      .getByRole("button", { name: "Apply filters" })
      .closest("form");
    expect(form).not.toBeNull();
    if (form) {
      fireEvent.submit(form);
    }

    expect(onApply).toHaveBeenCalledWith({
      status: "",
      resourceType: "",
      action: "workspace.update",
    });

    fireEvent.click(screen.getByRole("button", { name: "Reset" }));
    expect(onApply).toHaveBeenLastCalledWith({
      status: "",
      resourceType: "",
      action: "",
    });
  });

  it("renders audit events and handles pagination", () => {
    const onPageChange = vi.fn();
    render(
      <AuditTable
        events={sampleEvents}
        total={25}
        page={1}
        pageSize={20}
        isLoading={false}
        onPageChange={onPageChange}
      />,
    );

    expect(screen.getByText("membership.add")).toBeInTheDocument();
    expect(screen.getByText("FORBIDDEN")).toBeInTheDocument();
    expect(
      screen.getByText("Showing page 1 of 2 (25 total events)"),
    ).toBeInTheDocument();

    expect(screen.getByRole("button", { name: "Previous" })).toBeDisabled();
    fireEvent.click(screen.getByRole("button", { name: "Next" }));
    expect(onPageChange).toHaveBeenCalledWith(2);
  });
});
