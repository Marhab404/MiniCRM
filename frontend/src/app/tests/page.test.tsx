import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import HomePage from "../page";

describe("HomePage", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("renders MiniCRM heading and wired health panel", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          status: "ok",
          service: "minicrm-api",
          environment: "test",
          timestamp: "2026-11-30T12:00:00Z",
        }),
        { status: 200 },
      ),
    );

    render(<HomePage />);
    expect(
      screen.getByRole("heading", { name: "MiniCRM" }),
    ).toBeInTheDocument();

    await waitFor(() => {
      expect(screen.getByText("minicrm-api")).toBeInTheDocument();
    });
  });
});
