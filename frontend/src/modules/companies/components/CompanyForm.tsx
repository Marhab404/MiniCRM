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
import { companyInputSchema } from "../schema";
import type { Company, CompanyInput } from "../types";

export interface CompanyFormProps {
  initialCompany?: Company | null;
  onSubmit: (input: CompanyInput) => Promise<void>;
  onCancel?: () => void;
  isSubmitting: boolean;
  error: string | null;
}

export function CompanyForm({
  initialCompany = null,
  onSubmit,
  onCancel,
  isSubmitting,
  error,
}: CompanyFormProps) {
  const [name, setName] = useState(initialCompany?.name ?? "");
  const [industry, setIndustry] = useState(initialCompany?.industry ?? "");
  const [website, setWebsite] = useState(initialCompany?.website ?? "");
  const [email, setEmail] = useState(initialCompany?.email ?? "");
  const [phone, setPhone] = useState(initialCompany?.phone ?? "");
  const [address, setAddress] = useState(initialCompany?.address ?? "");
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const parsed = companyInputSchema.safeParse({
      name,
      industry,
      website,
      email,
      phone,
      address,
    });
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
      if (!initialCompany) {
        setName("");
        setIndustry("");
        setWebsite("");
        setEmail("");
        setPhone("");
        setAddress("");
      }
    } catch {
      // Parent displays submission error via the `error` prop.
    }
  }

  const isEditing = initialCompany !== null;

  return (
    <Card className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
      <Card.Header>
        <h2 className="text-lg font-semibold text-[var(--crm-ink)]">
          {isEditing ? `Edit ${initialCompany.name}` : "Add company"}
        </h2>
        <Card.Description>
          {isEditing
            ? "Update company profile fields for the active workspace."
            : "Create a new company record inside the active workspace."}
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

          <div className="grid gap-4 sm:grid-cols-2">
            <TextField
              name="name"
              value={name}
              onChange={setName}
              isRequired
              isDisabled={isSubmitting}
              isInvalid={Boolean(fieldErrors.name)}
            >
              <Label>Company name</Label>
              <Input placeholder="Acme Corporation" />
              {fieldErrors.name ? (
                <FieldError>{fieldErrors.name}</FieldError>
              ) : null}
            </TextField>

            <TextField
              name="industry"
              value={industry}
              onChange={setIndustry}
              isDisabled={isSubmitting}
              isInvalid={Boolean(fieldErrors.industry)}
            >
              <Label>Industry</Label>
              <Input placeholder="Software" />
              {fieldErrors.industry ? (
                <FieldError>{fieldErrors.industry}</FieldError>
              ) : null}
            </TextField>

            <TextField
              name="website"
              value={website}
              onChange={setWebsite}
              isDisabled={isSubmitting}
              isInvalid={Boolean(fieldErrors.website)}
            >
              <Label>Website</Label>
              <Input type="url" placeholder="https://acme.example.com" />
              {fieldErrors.website ? (
                <FieldError>{fieldErrors.website}</FieldError>
              ) : null}
            </TextField>

            <TextField
              name="email"
              value={email}
              onChange={setEmail}
              isDisabled={isSubmitting}
              isInvalid={Boolean(fieldErrors.email)}
            >
              <Label>Contact email</Label>
              <Input type="email" placeholder="contact@acme.example.com" />
              {fieldErrors.email ? (
                <FieldError>{fieldErrors.email}</FieldError>
              ) : null}
            </TextField>

            <TextField
              name="phone"
              value={phone}
              onChange={setPhone}
              isDisabled={isSubmitting}
              isInvalid={Boolean(fieldErrors.phone)}
            >
              <Label>Phone</Label>
              <Input placeholder="+1-555-0100" />
              {fieldErrors.phone ? (
                <FieldError>{fieldErrors.phone}</FieldError>
              ) : null}
            </TextField>

            <TextField
              name="address"
              value={address}
              onChange={setAddress}
              isDisabled={isSubmitting}
              isInvalid={Boolean(fieldErrors.address)}
            >
              <Label>Address</Label>
              <Input placeholder="100 Market St, San Francisco, CA" />
              {fieldErrors.address ? (
                <FieldError>{fieldErrors.address}</FieldError>
              ) : null}
            </TextField>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Button type="submit" isDisabled={isSubmitting}>
              {isSubmitting
                ? "Saving..."
                : isEditing
                  ? "Save changes"
                  : "Create company"}
            </Button>
            {onCancel ? (
              <Button
                type="button"
                variant="secondary"
                isDisabled={isSubmitting}
                onPress={onCancel}
              >
                Cancel
              </Button>
            ) : null}
          </div>
        </Form>
      </Card.Content>
    </Card>
  );
}
