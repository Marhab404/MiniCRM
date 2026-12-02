import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { WorkspaceProvider, WorkspacesPanel } from "../index";
import { fetchCurrentWorkspace } from "../queries";

describe("workspaces plug", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("returns null from fetchCurrentWorkspace when no workspace is selected (400)", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          type: "about:blank",
          title: "Bad Request",
          status: 400,
          detail: "No active workspace selected.",
        }),
        { status: 400 },
      ),
    );

    await expect(fetchCurrentWorkspace()).resolves.toBeNull();
  });

  it("loads workspaces when authenticated", async () => {
    const ws = {
      id: "t-1",
      name: "Acme",
      slug: "acme",
      role: "ADMIN",
      createdAt: "2026-12-02T00:00:00Z",
    };
    vi.spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ workspaces: [ws] }), { status: 200 }),
      )
      .mockResolvedValueOnce(new Response(JSON.stringify(ws), { status: 200 }));

    render(
      <WorkspaceProvider isAuthenticated>
        <WorkspacesPanel />
      </WorkspaceProvider>,
    );

    await waitFor(() => {
      expect(screen.getByText("Acme")).toBeInTheDocument();
    });
    expect(screen.getByText("Active")).toBeInTheDocument();
  });
});
