"use client";

import {
  Alert,
  Button,
  Card,
  FieldError,
  Form,
  Input,
  Label,
  TextField,
} from "@heroui/react";
import { type FormEvent, useEffect, useState } from "react";
import { changePasswordSchema, updateProfileSchema } from "../schema";
import type { ChangePasswordInput, UpdateProfileInput, User } from "../types";

export interface AccountSettingsProps {
  user: User;
  onUpdateProfile: (input: UpdateProfileInput) => Promise<void>;
  onChangePassword: (input: ChangePasswordInput) => Promise<void>;
  onLogout: () => Promise<void>;
  isUpdatingProfile: boolean;
  isChangingPassword: boolean;
  isLoggingOut: boolean;
  profileError: string | null;
  passwordError: string | null;
}

export function AccountSettings({
  user,
  onUpdateProfile,
  onChangePassword,
  onLogout,
  isUpdatingProfile,
  isChangingPassword,
  isLoggingOut,
  profileError,
  passwordError,
}: AccountSettingsProps) {
  const [name, setName] = useState(user.name);
  const [profileFieldError, setProfileFieldError] = useState<string | null>(
    null,
  );

  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [passwordFieldErrors, setPasswordFieldErrors] = useState<
    Record<string, string>
  >({});

  useEffect(() => {
    setName(user.name);
  }, [user.name]);

  async function handleProfileSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const parsed = updateProfileSchema.safeParse({ name });
    if (!parsed.success) {
      setProfileFieldError(parsed.error.issues[0]?.message ?? "Invalid name");
      return;
    }
    setProfileFieldError(null);
    await onUpdateProfile(parsed.data);
  }

  async function handlePasswordSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const parsed = changePasswordSchema.safeParse({
      currentPassword,
      newPassword,
    });
    if (!parsed.success) {
      const next: Record<string, string> = {};
      for (const issue of parsed.error.issues) {
        const key = String(issue.path[0] ?? "");
        if (key && !next[key]) {
          next[key] = issue.message;
        }
      }
      setPasswordFieldErrors(next);
      return;
    }

    setPasswordFieldErrors({});
    await onChangePassword(parsed.data);
    setCurrentPassword("");
    setNewPassword("");
  }

  return (
    <div className="grid gap-6 md:grid-cols-2">
      <Card className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
        <Card.Header>
          <h2 className="text-lg font-semibold text-[var(--crm-ink)]">
            Profile
          </h2>
          <Card.Description>
            Update your display name and review your account email.
          </Card.Description>
        </Card.Header>

        <Card.Content>
          <Form onSubmit={handleProfileSubmit} className="space-y-4">
            {profileError ? (
              <Alert status="danger">
                <Alert.Indicator />
                <Alert.Content>
                  <Alert.Description>{profileError}</Alert.Description>
                </Alert.Content>
              </Alert>
            ) : null}

            <TextField name="account-email" value={user.email} isDisabled>
              <Label>Email</Label>
              <Input type="email" readOnly />
            </TextField>

            <TextField
              name="account-name"
              value={name}
              onChange={setName}
              isRequired
              isDisabled={isUpdatingProfile}
              isInvalid={Boolean(profileFieldError)}
            >
              <Label>Full name</Label>
              <Input type="text" autoComplete="name" />
              {profileFieldError ? (
                <FieldError>{profileFieldError}</FieldError>
              ) : null}
            </TextField>

            <Button type="submit" isDisabled={isUpdatingProfile}>
              {isUpdatingProfile ? "Saving..." : "Save profile"}
            </Button>
          </Form>
        </Card.Content>

        <Card.Footer className="justify-between border-t border-[var(--crm-border)] pt-4">
          <span className="text-xs text-[var(--crm-ink-muted)]">
            Session active
          </span>
          <Button
            variant="danger"
            size="sm"
            isDisabled={isLoggingOut}
            onPress={() => {
              void onLogout();
            }}
          >
            {isLoggingOut ? "Signing out..." : "Sign out"}
          </Button>
        </Card.Footer>
      </Card>

      <Card className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
        <Card.Header>
          <h2 className="text-lg font-semibold text-[var(--crm-ink)]">
            Security
          </h2>
          <Card.Description>
            Change your password and rotate active sessions.
          </Card.Description>
        </Card.Header>

        <Card.Content>
          <Form onSubmit={handlePasswordSubmit} className="space-y-4">
            {passwordError ? (
              <Alert status="danger">
                <Alert.Indicator />
                <Alert.Content>
                  <Alert.Description>{passwordError}</Alert.Description>
                </Alert.Content>
              </Alert>
            ) : null}

            <TextField
              name="current-password"
              value={currentPassword}
              onChange={setCurrentPassword}
              isRequired
              isDisabled={isChangingPassword}
              isInvalid={Boolean(passwordFieldErrors.currentPassword)}
            >
              <Label>Current password</Label>
              <Input type="password" autoComplete="current-password" />
              {passwordFieldErrors.currentPassword ? (
                <FieldError>{passwordFieldErrors.currentPassword}</FieldError>
              ) : null}
            </TextField>

            <TextField
              name="new-password"
              value={newPassword}
              onChange={setNewPassword}
              isRequired
              isDisabled={isChangingPassword}
              isInvalid={Boolean(passwordFieldErrors.newPassword)}
            >
              <Label>New password</Label>
              <Input type="password" autoComplete="new-password" />
              {passwordFieldErrors.newPassword ? (
                <FieldError>{passwordFieldErrors.newPassword}</FieldError>
              ) : null}
            </TextField>

            <Button type="submit" isDisabled={isChangingPassword}>
              {isChangingPassword ? "Updating..." : "Update password"}
            </Button>
          </Form>
        </Card.Content>
      </Card>
    </div>
  );
}
