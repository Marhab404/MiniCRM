"use client";

import { Button, Card, Chip } from "@heroui/react";
import type { Company } from "../types";

export interface CompanyDetailCardProps {
  company: Company;
  canMutate: boolean;
  onEdit: (company: Company) => void;
  onClose: () => void;
}

export function CompanyDetailCard({
  company,
  canMutate,
  onEdit,
  onClose,
}: CompanyDetailCardProps) {
  return (
    <Card className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
      <Card.Header className="flex flex-row flex-wrap items-center justify-between gap-3">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="text-lg font-semibold text-[var(--crm-ink)]">
              {company.name}
            </h2>
            {company.industry ? (
              <Chip size="sm" variant="soft">
                <Chip.Label>{company.industry}</Chip.Label>
              </Chip>
            ) : null}
          </div>
          <p className="font-mono text-xs text-[var(--crm-ink-muted)]">
            {company.id}
          </p>
        </div>

        <div className="flex items-center gap-2">
          {canMutate ? (
            <Button
              size="sm"
              variant="secondary"
              onPress={() => onEdit(company)}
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
              Website
            </dt>
            <dd className="text-[var(--crm-ink)]">
              {company.website ? (
                <a
                  href={company.website}
                  target="_blank"
                  rel="noreferrer noopener"
                  className="underline"
                >
                  {company.website}
                </a>
              ) : (
                "—"
              )}
            </dd>
          </div>
          <div>
            <dt className="text-xs font-medium text-[var(--crm-ink-muted)]">
              Email
            </dt>
            <dd className="text-[var(--crm-ink)]">{company.email || "—"}</dd>
          </div>
          <div>
            <dt className="text-xs font-medium text-[var(--crm-ink-muted)]">
              Phone
            </dt>
            <dd className="text-[var(--crm-ink)]">{company.phone || "—"}</dd>
          </div>
          <div>
            <dt className="text-xs font-medium text-[var(--crm-ink-muted)]">
              Address
            </dt>
            <dd className="text-[var(--crm-ink)]">{company.address || "—"}</dd>
          </div>
        </dl>
      </Card.Content>
    </Card>
  );
}
