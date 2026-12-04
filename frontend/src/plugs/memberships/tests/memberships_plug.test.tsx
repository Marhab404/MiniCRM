import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { MembershipsPanel } from "../index";

describe("memberships plug", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("blocks member directory fetch for MEMBER role with restricted message", () => {
    const fetchSpy = vi.spyOn(globalThis, "fetch");
    render(
      <MembershipsPanel
        activeWorkspace={{ id: "t-1", name: "Acme", role: "MEMBER" }}
        currentUserId="u-2"
      />,
    );

    expect(screen.getByText("Restricted access")).toBeInTheDocument();
    expect(fetchSpy).not.toHaveBeenCalled();
  });

  it("loads and renders members for ADMIN and omits mutations for MANAGER", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          members: [
            {
              userId: "u-1",
              name: "Alice Admin",
              email: "alice@example.com",
              role: "ADMIN",
              joinedAt: "2026-12-04T00:00:00Z",
            },
          ],
        }),
        { status: 200 },
      ),
    );

    render(
      <MembershipsPanel
        activeWorkspace={{ id: "t-1", name: "Acme", role: "MANAGER" }}
        currentUserId="u-2"
      />,
    );

    await waitFor(() => {
      expect(screen.getByText("Alice Admin")).toBeInTheDocument();
    });
    expect(screen.queryByText("Add workspace member")).not.toBeInTheDocument();
  });
});
