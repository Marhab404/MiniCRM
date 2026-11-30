import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { HealthStatus } from "../components/HealthStatus";

describe("HealthStatus", () => {
  it("renders report details when healthy", () => {
    render(
      <HealthStatus
        report={{
          status: "ok",
          service: "minicrm-api",
          environment: "test",
          timestamp: "2026-11-30T12:00:00Z",
        }}
        isLoading={false}
        error={null}
        onRefresh={vi.fn()}
      />,
    );

    expect(screen.getByText("OK")).toBeInTheDocument();
    expect(screen.getByText("minicrm-api")).toBeInTheDocument();
    expect(screen.getByText("test")).toBeInTheDocument();
  });

  it("renders error state and triggers refresh", () => {
    const onRefresh = vi.fn();
    render(
      <HealthStatus
        report={null}
        isLoading={false}
        error="Connection refused"
        onRefresh={onRefresh}
      />,
    );

    expect(screen.getByText("UNAVAILABLE")).toBeInTheDocument();
    expect(screen.getByText("Connection refused")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Refresh Health" }));
    expect(onRefresh).toHaveBeenCalledTimes(1);
  });
});
