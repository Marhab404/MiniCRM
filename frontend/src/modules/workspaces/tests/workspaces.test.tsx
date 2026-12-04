import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { CreateWorkspaceForm } from "../components/CreateWorkspaceForm";
import { WorkspaceList } from "../components/WorkspaceList";
import { WorkspaceSettingsForm } from "../components/WorkspaceSettingsForm";

describe("workspaces module components", () => {
  it("auto-suggests slug and submits CreateWorkspaceForm", async () => {
    const onSubmit = vi.fn().mockResolvedValue(undefined);
    render(
      <CreateWorkspaceForm
        onSubmit={onSubmit}
        isSubmitting={false}
        error={null}
      />,
    );

    fireEvent.change(screen.getByLabelText(/Workspace name/i), {
      target: { value: "Acme Sales" },
    });
    expect(screen.getByLabelText(/Workspace slug/i)).toHaveValue("acme-sales");

    const form = screen
      .getByRole("button", { name: "Create workspace" })
      .closest("form");
    if (!form) throw new Error("expected form element");
    fireEvent.submit(form);

    await waitFor(() => {
      expect(onSubmit).toHaveBeenCalledWith({
        name: "Acme Sales",
        slug: "acme-sales",
      });
    });
  });

  it("renders WorkspaceList empty state and switching", () => {
    const { rerender } = render(
      <WorkspaceList
        workspaces={[]}
        activeWorkspaceId={null}
        onSelect={vi.fn()}
        isSwitching={false}
      />,
    );
    expect(screen.getByText("No workspaces yet")).toBeInTheDocument();

    const onSelect = vi.fn().mockResolvedValue(undefined);
    rerender(
      <WorkspaceList
        workspaces={[
          {
            id: "t-1",
            name: "Acme",
            slug: "acme",
            role: "ADMIN",
            createdAt: "2026-12-02T00:00:00Z",
          },
          {
            id: "t-2",
            name: "Beta",
            slug: "beta",
            role: "MEMBER",
            createdAt: "2026-12-02T00:00:00Z",
          },
        ]}
        activeWorkspaceId="t-1"
        onSelect={onSelect}
        isSwitching={false}
      />,
    );

    expect(screen.getByText("Active")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Switch" }));
    expect(onSelect).toHaveBeenCalledWith("t-2");
  });

  it("disables WorkspaceSettingsForm for non-ADMIN members", () => {
    render(
      <WorkspaceSettingsForm
        workspace={{
          id: "t-2",
          name: "Beta",
          slug: "beta",
          role: "MEMBER",
          createdAt: "2026-12-02T00:00:00Z",
        }}
        onSubmit={vi.fn()}
        isSubmitting={false}
        error={null}
      />,
    );

    expect(
      screen.getByText("Only workspace administrators can update settings."),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Save settings" }),
    ).toBeDisabled();
  });
});
