import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { AccountSettings } from "../components/AccountSettings";
import { LoginForm } from "../components/LoginForm";
import { RegisterForm } from "../components/RegisterForm";

describe("auth module components", () => {
  it("validates and submits LoginForm", async () => {
    const onSubmit = vi.fn().mockResolvedValue(undefined);
    render(<LoginForm onSubmit={onSubmit} isSubmitting={false} error={null} />);

    fireEvent.change(screen.getByLabelText(/Email/i), {
      target: { value: "alice@example.com" },
    });
    fireEvent.change(screen.getByLabelText(/Password/i), {
      target: { value: "password123" },
    });
    const signInForm = screen
      .getByRole("button", { name: "Sign in" })
      .closest("form");
    if (!signInForm) throw new Error("expected form element");
    fireEvent.submit(signInForm);

    await waitFor(() => {
      expect(onSubmit).toHaveBeenCalledWith({
        email: "alice@example.com",
        password: "password123",
      });
    });
  });

  it("shows validation feedback on short RegisterForm password", async () => {
    const onSubmit = vi.fn().mockResolvedValue(undefined);
    render(
      <RegisterForm onSubmit={onSubmit} isSubmitting={false} error={null} />,
    );

    fireEvent.change(screen.getByLabelText(/Full name/i), {
      target: { value: "Alice" },
    });
    fireEvent.change(screen.getByLabelText(/Email/i), {
      target: { value: "alice@example.com" },
    });
    fireEvent.change(screen.getByLabelText(/Password/i), {
      target: { value: "short" },
    });
    const registerForm = screen
      .getByRole("button", { name: "Create account" })
      .closest("form");
    if (!registerForm) throw new Error("expected form element");
    fireEvent.submit(registerForm);

    await waitFor(() => {
      expect(
        screen.getByText("Password must be at least 8 characters"),
      ).toBeInTheDocument();
    });
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it("renders AccountSettings and triggers profile update and logout", async () => {
    const onUpdateProfile = vi.fn().mockResolvedValue(undefined);
    const onChangePassword = vi.fn().mockResolvedValue(undefined);
    const onLogout = vi.fn().mockResolvedValue(undefined);

    render(
      <AccountSettings
        user={{
          id: "u-1",
          name: "Alice",
          email: "alice@example.com",
          createdAt: "2026-12-02T00:00:00Z",
          updatedAt: "2026-12-02T00:00:00Z",
        }}
        onUpdateProfile={onUpdateProfile}
        onChangePassword={onChangePassword}
        onLogout={onLogout}
        isUpdatingProfile={false}
        isChangingPassword={false}
        isLoggingOut={false}
        profileError={null}
        passwordError={null}
      />,
    );

    fireEvent.change(screen.getByLabelText(/Full name/i), {
      target: { value: "Alice Updated" },
    });
    const profileForm = screen
      .getByRole("button", { name: "Save profile" })
      .closest("form");
    if (!profileForm) throw new Error("expected form element");
    fireEvent.submit(profileForm);

    await waitFor(() => {
      expect(onUpdateProfile).toHaveBeenCalledWith({ name: "Alice Updated" });
    });

    fireEvent.click(screen.getByRole("button", { name: "Sign out" }));
    expect(onLogout).toHaveBeenCalledTimes(1);
  });
});
