import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { EmptyState, ErrorState, LoadingState } from "../ui/states";

describe("UI state patterns", () => {
  it("renders LoadingState with status role", () => {
    render(<LoadingState label="Loading contacts..." />);
    expect(screen.getByRole("status")).toHaveTextContent("Loading contacts...");
  });

  it("renders EmptyState with title and description", () => {
    render(
      <EmptyState
        title="No deals yet"
        description="Create your first deal to get started."
      />,
    );
    expect(screen.getByText("No deals yet")).toBeInTheDocument();
    expect(
      screen.getByText("Create your first deal to get started."),
    ).toBeInTheDocument();
  });

  it("renders ErrorState and calls onRetry", () => {
    const onRetry = vi.fn();
    render(
      <ErrorState
        title="Load failed"
        message="Network timeout"
        onRetry={onRetry}
      />,
    );

    expect(screen.getByText("Load failed")).toBeInTheDocument();
    expect(screen.getByText("Network timeout")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(onRetry).toHaveBeenCalledTimes(1);
  });
});
