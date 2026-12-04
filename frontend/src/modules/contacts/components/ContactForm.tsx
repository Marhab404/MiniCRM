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
import { contactInputSchema } from "../schema";
import type { CompanyOption, Contact, ContactInput } from "../types";

export interface ContactFormProps {
  initialContact?: Contact | null;
  companyOptions: ReadonlyArray<CompanyOption>;
  onSubmit: (input: ContactInput) => Promise<void>;
  onCancel?: () => void;
  isSubmitting: boolean;
  error: string | null;
}

export function ContactForm({
  initialContact = null,
  companyOptions,
  onSubmit,
  onCancel,
  isSubmitting,
  error,
}: ContactFormProps) {
  const [firstName, setFirstName] = useState(initialContact?.firstName ?? "");
  const [lastName, setLastName] = useState(initialContact?.lastName ?? "");
  const [email, setEmail] = useState(initialContact?.email ?? "");
  const [phone, setPhone] = useState(initialContact?.phone ?? "");
  const [jobTitle, setJobTitle] = useState(initialContact?.jobTitle ?? "");
  const [companyKey, setCompanyKey] = useState(
    initialContact?.companyId || "NONE",
  );
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const parsed = contactInputSchema.safeParse({
      companyId: companyKey === "NONE" ? "" : companyKey,
      firstName,
      lastName,
      email,
      phone,
      jobTitle,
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
      if (!initialContact) {
        setFirstName("");
        setLastName("");
        setEmail("");
        setPhone("");
        setJobTitle("");
        setCompanyKey("NONE");
      }
    } catch {
      // Parent displays submission error via the `error` prop.
    }
  }

  const isEditing = initialContact !== null;

  return (
    <Card className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
      <Card.Header>
        <h2 className="text-lg font-semibold text-[var(--crm-ink)]">
          {isEditing
            ? `Edit ${initialContact.firstName} ${initialContact.lastName}`
            : "Add contact"}
        </h2>
        <Card.Description>
          {isEditing
            ? "Update contact details and optional workspace company association."
            : "Create a new contact inside the active workspace."}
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
              name="firstName"
              value={firstName}
              onChange={setFirstName}
              isRequired
              isDisabled={isSubmitting}
              isInvalid={Boolean(fieldErrors.firstName)}
            >
              <Label>First name</Label>
              <Input placeholder="Ada" />
              {fieldErrors.firstName ? (
                <FieldError>{fieldErrors.firstName}</FieldError>
              ) : null}
            </TextField>

            <TextField
              name="lastName"
              value={lastName}
              onChange={setLastName}
              isRequired
              isDisabled={isSubmitting}
              isInvalid={Boolean(fieldErrors.lastName)}
            >
              <Label>Last name</Label>
              <Input placeholder="Lovelace" />
              {fieldErrors.lastName ? (
                <FieldError>{fieldErrors.lastName}</FieldError>
              ) : null}
            </TextField>

            <TextField
              name="email"
              value={email}
              onChange={setEmail}
              isDisabled={isSubmitting}
              isInvalid={Boolean(fieldErrors.email)}
            >
              <Label>Email</Label>
              <Input type="email" placeholder="ada@example.com" />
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
              <Input placeholder="+1-555-0199" />
              {fieldErrors.phone ? (
                <FieldError>{fieldErrors.phone}</FieldError>
              ) : null}
            </TextField>

            <TextField
              name="jobTitle"
              value={jobTitle}
              onChange={setJobTitle}
              isDisabled={isSubmitting}
              isInvalid={Boolean(fieldErrors.jobTitle)}
            >
              <Label>Job title</Label>
              <Input placeholder="VP Engineering" />
              {fieldErrors.jobTitle ? (
                <FieldError>{fieldErrors.jobTitle}</FieldError>
              ) : null}
            </TextField>

            <div className="space-y-1.5">
              <span className="block text-sm font-medium text-[var(--crm-ink)]">
                Company
              </span>
              <Select
                aria-label="Contact company"
                value={companyKey}
                onChange={(key) => {
                  if (typeof key === "string") {
                    setCompanyKey(key);
                  }
                }}
                isDisabled={isSubmitting}
                className="w-full"
              >
                <Select.Trigger>
                  <Select.Value />
                  <Select.Indicator />
                </Select.Trigger>
                <Select.Popover>
                  <ListBox>
                    <ListBox.Item id="NONE" textValue="No company">
                      No company
                    </ListBox.Item>
                    {companyOptions.map((c) => (
                      <ListBox.Item key={c.id} id={c.id} textValue={c.name}>
                        {c.name}
                      </ListBox.Item>
                    ))}
                  </ListBox>
                </Select.Popover>
              </Select>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Button type="submit" isDisabled={isSubmitting}>
              {isSubmitting
                ? "Saving..."
                : isEditing
                  ? "Save changes"
                  : "Create contact"}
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
