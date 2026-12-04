import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { AddMemberForm } from "../components/AddMemberForm";
import { MemberList } from "../components/MemberList";
import type { Member } from "../types";

const sampleMembers: Member[] = [
  {
    userId: "u-1",
    name: "Alice Admin",
    email: "alice@example.com",
    role: "ADMIN",
    joinedAt: "2026-12-04T00:00:00Z",
  },
  {
    userId: "u-2",
    name: "Bob Member",
    email: "bob@example.com",
    role: "MEMBER",
    joinedAt: "2026-12-04T00:05:00Z",
  },
];

describe("memberships module components", () => {
  it("validates email client-side before calling onSubmit", async () => {
    const onSubmit = vi.fn().mockResolvedValue(undefined);
    render(
      <AddMemberForm onSubmit={onSubmit} isSubmitting={false} error={null} />,
    );

    fireEvent.change(screen.getByLabelText(/User email/i), {
      target: { value: "invalid" },
    });
    const form = screen
      .getByRole("button", { name: "Add member" })
      .closest("form");
    expect(form).not.toBeNull();
    if (form) {
      fireEvent.submit(form);
    }

    expect(
      await screen.findByText("Enter a valid email address"),
    ).toBeInTheDocument();
    expect(onSubmit).not.toHaveBeenCalled();

    fireEvent.change(screen.getByLabelText(/User email/i), {
      target: { value: "bob@example.com" },
    });
    if (form) {
      fireEvent.submit(form);
    }

    await waitFor(() => {
      expect(onSubmit).toHaveBeenCalledWith({
        email: "bob@example.com",
        role: "MEMBER",
      });
    });
  });

  it("protects the sole admin and confirms removal for other members", async () => {
    const onChangeRole = vi.fn().mockResolvedValue(undefined);
    const onRemove = vi.fn().mockResolvedValue(undefined);

    render(
      <MemberList
        members={sampleMembers}
        currentUserId="u-1"
        isAdmin
        busyUserId={null}
        onChangeRole={onChangeRole}
        onRemove={onRemove}
      />,
    );

    expect(screen.getByText("You")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Remove Alice Admin" }),
    ).toBeDisabled();

    const removeBob = screen.getByRole("button", { name: "Remove Bob Member" });
    expect(removeBob).toBeEnabled();
    fireEvent.click(removeBob);

    expect(await screen.findByText("Remove member")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Confirm removal" }));

    await waitFor(() => {
      expect(onRemove).toHaveBeenCalledWith("u-2");
    });
  });
});
