"use client";

import {
  Alert,
  Button,
  Card,
  Chip,
  FieldError,
  Form,
  Input,
  Label,
  TextField,
} from "@heroui/react";
import { type FormEvent, useEffect, useState } from "react";
import { updateWorkspaceSchema } from "../schema";
import type { UpdateWorkspaceInput, Workspace } from "../types";

export interface WorkspaceSettingsFormProps {
  workspace: Workspace;
  onSubmit: (input: UpdateWorkspaceInput) => Promise<void>;
  isSubmitting: boolean;
  error: string | null;
}

export function WorkspaceSettingsForm({
  workspace,
  onSubmit,
  isSubmitting,
  error,
}: WorkspaceSettingsFormProps) {
  const [name, setName] = useState(workspace.name);
  const [slug, setSlug] = useState(workspace.slug);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const isAdmin = workspace.role === "ADMIN";

  useEffect(() => {
    setName(workspace.name);
    setSlug(workspace.slug);
  }, [workspace.name, workspace.slug]);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!isAdmin) {
      return;
    }

    const parsed = updateWorkspaceSchema.safeParse({ name, slug });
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
    await onSubmit(parsed.data);
  }

  return (
    <Card className="max-w-xl border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
      <Card.Header className="flex flex-row items-center justify-between gap-4">
        <div>
          <h2 className="text-lg font-semibold text-[var(--crm-ink)]">
            Workspace settings
          </h2>
          <Card.Description>
            Manage the active workspace name and URL slug.
          </Card.Description>
        </div>
        <Chip size="sm" variant="soft">
          <Chip.Label>{workspace.role}</Chip.Label>
        </Chip>
      </Card.Header>

      <Card.Content>
        <Form onSubmit={handleSubmit} className="space-y-4">
          {!isAdmin ? (
            <Alert status="warning">
              <Alert.Indicator />
              <Alert.Content>
                <Alert.Description>
                  Only workspace administrators can update settings.
                </Alert.Description>
              </Alert.Content>
            </Alert>
          ) : null}

          {error ? (
            <Alert status="danger">
              <Alert.Indicator />
              <Alert.Content>
                <Alert.Description>{error}</Alert.Description>
              </Alert.Content>
            </Alert>
          ) : null}

          <TextField
            name="settings-workspace-name"
            value={name}
            onChange={setName}
            isRequired
            isDisabled={!isAdmin || isSubmitting}
            isInvalid={Boolean(fieldErrors.name)}
          >
            <Label>Workspace name</Label>
            <Input type="text" />
            {fieldErrors.name ? (
              <FieldError>{fieldErrors.name}</FieldError>
            ) : null}
          </TextField>

          <TextField
            name="settings-workspace-slug"
            value={slug}
            onChange={setSlug}
            isRequired
            isDisabled={!isAdmin || isSubmitting}
            isInvalid={Boolean(fieldErrors.slug)}
          >
            <Label>Workspace slug</Label>
            <Input type="text" />
            {fieldErrors.slug ? (
              <FieldError>{fieldErrors.slug}</FieldError>
            ) : null}
          </TextField>

          <Button type="submit" isDisabled={!isAdmin || isSubmitting}>
            {isSubmitting ? "Saving..." : "Save settings"}
          </Button>
        </Form>
      </Card.Content>
    </Card>
  );
}
