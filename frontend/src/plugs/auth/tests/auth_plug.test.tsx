import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AuthProvider, ProtectedRoute } from "../index";
import { fetchCurrentUser } from "../queries";

const replaceMock = vi.fn();

vi.mock("next/navigation", () => ({
  useRouter: () => ({
    replace: replaceMock,
    push: vi.fn(),
  }),
}));

describe("auth plug", () => {
  afterEach(() => {
    vi.restoreAllMocks();
    replaceMock.mockReset();
  });

  it("returns null on 401 from fetchCurrentUser", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          type: "about:blank",
          title: "Unauthorized",
          status: 401,
          detail: "Authentication is required.",
        }),
        { status: 401 },
      ),
    );

    await expect(fetchCurrentUser()).resolves.toBeNull();
  });

  it("redirects unauthenticated users from ProtectedRoute to /login", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          type: "about:blank",
          title: "Unauthorized",
          status: 401,
        }),
        { status: 401 },
      ),
    );

    render(
      <AuthProvider>
        <ProtectedRoute>
          <div>Secret Account Area</div>
        </ProtectedRoute>
      </AuthProvider>,
    );

    await waitFor(() => {
      expect(replaceMock).toHaveBeenCalledWith("/login");
    });
    expect(screen.queryByText("Secret Account Area")).not.toBeInTheDocument();
  });
});
