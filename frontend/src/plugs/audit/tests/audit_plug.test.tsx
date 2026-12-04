import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AuditPanel } from "../index";

describe("audit plug", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("restricts audit history view for MEMBER role without network request", () => {
    const fetchSpy = vi.spyOn(globalThis, "fetch");
    render(
      <AuditPanel
        activeWorkspace={{ id: "t-1", name: "Acme", role: "MEMBER" }}
      />,
    );

    expect(screen.getByText("Restricted access")).toBeInTheDocument();
    expect(fetchSpy).not.toHaveBeenCalled();
  });

  it("loads tenant audit events for ADMIN", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          events: [
            {
              event_id: "11111111-1111-4111-8111-111111111111",
              tenant_id: "t-1",
              user_id: "u-1",
              role_id: "ADMIN",
              resource_id: "t-1",
              resource_type: "workspace",
              action: "workspace.create",
              status: "SUCCESS",
              error_code: null,
              duration_ms: 5,
              event_time: "2026-12-04T20:00:00Z",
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
      <AuditPanel
        activeWorkspace={{ id: "t-1", name: "Acme", role: "ADMIN" }}
      />,
    );

    await waitFor(() => {
      expect(screen.getByText("workspace.create")).toBeInTheDocument();
    });
  });
});
