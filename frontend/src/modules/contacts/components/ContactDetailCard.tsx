"use client";

import { Button, Card, Chip } from "@heroui/react";
import type { Contact } from "../types";

export interface ContactDetailCardProps {
  contact: Contact;
  canMutate: boolean;
  onEdit: (contact: Contact) => void;
  onClose: () => void;
}

export function ContactDetailCard({
  contact,
  canMutate,
  onEdit,
  onClose,
}: ContactDetailCardProps) {
  const fullName = `${contact.firstName} ${contact.lastName}`;

  return (
    <Card className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
      <Card.Header className="flex flex-row flex-wrap items-center justify-between gap-3">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="text-lg font-semibold text-[var(--crm-ink)]">
              {fullName}
            </h2>
            {contact.companyName ? (
              <Chip size="sm" variant="soft">
                <Chip.Label>{contact.companyName}</Chip.Label>
              </Chip>
            ) : null}
          </div>
          <p className="font-mono text-xs text-[var(--crm-ink-muted)]">
            {contact.id}
          </p>
        </div>

        <div className="flex items-center gap-2">
          {canMutate ? (
            <Button
              size="sm"
              variant="secondary"
              onPress={() => onEdit(contact)}
            >
              Edit details
            </Button>
          ) : null}
          <Button size="sm" variant="secondary" onPress={onClose}>
            Close
          </Button>
        </div>
      </Card.Header>

      <Card.Content>
        <dl className="grid gap-3 text-sm sm:grid-cols-2">
          <div>
            <dt className="text-xs font-medium text-[var(--crm-ink-muted)]">
              Job title
            </dt>
            <dd className="text-[var(--crm-ink)]">{contact.jobTitle || "—"}</dd>
          </div>
          <div>
            <dt className="text-xs font-medium text-[var(--crm-ink-muted)]">
              Company
            </dt>
            <dd className="text-[var(--crm-ink)]">
              {contact.companyName || "No company"}
            </dd>
          </div>
          <div>
            <dt className="text-xs font-medium text-[var(--crm-ink-muted)]">
              Email
            </dt>
            <dd className="text-[var(--crm-ink)]">{contact.email || "—"}</dd>
          </div>
          <div>
            <dt className="text-xs font-medium text-[var(--crm-ink-muted)]">
              Phone
            </dt>
            <dd className="text-[var(--crm-ink)]">{contact.phone || "—"}</dd>
          </div>
        </dl>
      </Card.Content>
    </Card>
  );
}
