"use client";

import {
  Alert,
  Button,
  Card,
  FieldError,
  Form,
  Input,
  Label,
  ListBox,
  Select,
  TextField,
} from "@heroui/react";
import { type FormEvent, useState } from "react";
import { addMemberSchema } from "../schema";
import type { AddMemberInput, Role } from "../types";

export interface AddMemberFormProps {
  onSubmit: (input: AddMemberInput) => Promise<void>;
  isSubmitting: boolean;
  error: string | null;
}

const ROLE_OPTIONS: ReadonlyArray<{ id: Role; label: string }> = [
  { id: "ADMIN", label: "ADMIN" },
  { id: "MANAGER", label: "MANAGER" },
  { id: "MEMBER", label: "MEMBER" },
];

export function AddMemberForm({
  onSubmit,
  isSubmitting,
  error,
}: AddMemberFormProps) {
  const [email, setEmail] = useState("");
  const [role, setRole] = useState<Role>("MEMBER");
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const parsed = addMemberSchema.safeParse({ email, role });
    if (!parsed.success) {
      const next: Record<string, string> = {};
      for (const issue of parsed.error.issues) {
        const key = String(issue.path[0] ?? "");
        if (key && !next[key]) {
          next[key] = issue.message;
        }
      }
      setFieldErrors(next);
      return;
    }

    setFieldErrors({});
    try {
      await onSubmit(parsed.data);
      setEmail("");
      setRole("MEMBER");
    } catch {
      // Parent surfaces server errors via the `error` prop.
    }
  }

  return (
    <Card className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
      <Card.Header>
        <h2 className="text-lg font-semibold text-[var(--crm-ink)]">
          Add workspace member
        </h2>
        <Card.Description>
          Add an existing registered user to this workspace and assign a role.
        </Card.Description>
      </Card.Header>

      <Card.Content>
        <Form onSubmit={handleSubmit} className="space-y-4">
          {error ? (
            <Alert status="danger">
              <Alert.Content>
                <Alert.Description>{error}</Alert.Description>
              </Alert.Content>
            </Alert>
          ) : null}

          <TextField
            name="email"
            value={email}
            onChange={setEmail}
            isRequired
            isDisabled={isSubmitting}
            isInvalid={Boolean(fieldErrors.email)}
          >
            <Label>User email</Label>
            <Input
              type="email"
              placeholder="teammate@example.com"
              autoComplete="email"
            />
            {fieldErrors.email ? (
              <FieldError>{fieldErrors.email}</FieldError>
            ) : null}
          </TextField>

          <div className="space-y-1.5">
            <span className="block text-sm font-medium text-[var(--crm-ink)]">
              Role
            </span>
            <Select
              aria-label="Member role"
              value={role}
              onChange={(key) => {
                if (typeof key === "string") {
                  setRole(key as Role);
                }
              }}
              isDisabled={isSubmitting}
              className="w-full sm:w-56"
            >
              <Select.Trigger>
                <Select.Value />
                <Select.Indicator />
              </Select.Trigger>
              <Select.Popover>
                <ListBox>
                  {ROLE_OPTIONS.map((opt) => (
                    <ListBox.Item
                      key={opt.id}
                      id={opt.id}
                      textValue={opt.label}
                    >
                      {opt.label}
                    </ListBox.Item>
                  ))}
                </ListBox>
              </Select.Popover>
            </Select>
          </div>

          <Button type="submit" isDisabled={isSubmitting}>
            {isSubmitting ? "Adding..." : "Add member"}
          </Button>
        </Form>
      </Card.Content>
    </Card>
  );
}
