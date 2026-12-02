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
import { type FormEvent, useState } from "react";
import { createWorkspaceSchema } from "../schema";
import type { CreateWorkspaceInput } from "../types";

export interface CreateWorkspaceFormProps {
  onSubmit: (input: CreateWorkspaceInput) => Promise<void>;
  isSubmitting: boolean;
  error: string | null;
}

function toSlug(value: string): string {
  return value
    .toLowerCase()
    .trim()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 63);
}

export function CreateWorkspaceForm({
  onSubmit,
  isSubmitting,
  error,
}: CreateWorkspaceFormProps) {
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [slugEdited, setSlugEdited] = useState(false);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});

  function handleNameChange(nextName: string) {
    setName(nextName);
    if (!slugEdited) {
      setSlug(toSlug(nextName));
    }
  }

  function handleSlugChange(nextSlug: string) {
    setSlugEdited(true);
    setSlug(nextSlug);
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const parsed = createWorkspaceSchema.safeParse({ name, slug });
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
    setName("");
    setSlug("");
    setSlugEdited(false);
  }

  return (
    <Card className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
      <Card.Header>
        <h2 className="text-lg font-semibold text-[var(--crm-ink)]">
          Create workspace
        </h2>
        <Card.Description>
          You will be assigned the ADMIN role automatically.
        </Card.Description>
      </Card.Header>

      <Card.Content>
        <Form onSubmit={handleSubmit} className="space-y-4">
          {error ? (
            <Alert status="danger">
              <Alert.Indicator />
              <Alert.Content>
                <Alert.Description>{error}</Alert.Description>
              </Alert.Content>
            </Alert>
          ) : null}

          <TextField
            name="workspace-name"
            value={name}
            onChange={handleNameChange}
            isRequired
            isDisabled={isSubmitting}
            isInvalid={Boolean(fieldErrors.name)}
          >
            <Label>Workspace name</Label>
            <Input type="text" placeholder="Acme Corp" />
            {fieldErrors.name ? (
              <FieldError>{fieldErrors.name}</FieldError>
            ) : null}
          </TextField>

          <TextField
            name="workspace-slug"
            value={slug}
            onChange={handleSlugChange}
            isRequired
            isDisabled={isSubmitting}
            isInvalid={Boolean(fieldErrors.slug)}
          >
            <Label>Workspace slug</Label>
            <Input type="text" placeholder="acme-corp" />
            {fieldErrors.slug ? (
              <FieldError>{fieldErrors.slug}</FieldError>
            ) : null}
          </TextField>

          <Button type="submit" isDisabled={isSubmitting}>
            {isSubmitting ? "Creating..." : "Create workspace"}
          </Button>
        </Form>
      </Card.Content>
    </Card>
  );
}
