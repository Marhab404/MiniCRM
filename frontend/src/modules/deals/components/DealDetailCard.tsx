"use client";

import { Button, Card, Chip } from "@heroui/react";
import {
  DEAL_STAGE_META,
  type Deal,
  type DealDetail,
  type DealStage,
  formatCurrencyCents,
} from "../types";

export interface DealDetailCardProps {
  detail: DealDetail;
  canMutate: boolean;
  onEdit: (deal: Deal) => void;
  onClose: () => void;
}

function stageLabel(rawStage: string): string {
  if (rawStage in DEAL_STAGE_META) {
    return DEAL_STAGE_META[rawStage as DealStage].label;
  }
  return rawStage;
}

export function DealDetailCard({
  detail,
  canMutate,
  onEdit,
  onClose,
}: DealDetailCardProps) {
  const { deal, history } = detail;
  const stageMeta = DEAL_STAGE_META[deal.stage];

  return (
    <Card className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
      <Card.Header className="flex flex-row flex-wrap items-center justify-between gap-3">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="text-lg font-semibold text-[var(--crm-ink)]">
              {deal.title}
            </h2>
            <Chip size="sm" variant="soft" color={stageMeta.color}>
              <Chip.Label>{stageMeta.label}</Chip.Label>
            </Chip>
          </div>
          <p className="font-mono text-xs text-[var(--crm-ink-muted)]">
            {deal.id}
          </p>
        </div>

        <div className="flex items-center gap-2">
          {canMutate ? (
            <Button size="sm" variant="secondary" onPress={() => onEdit(deal)}>
              Edit details
            </Button>
          ) : null}
          <Button size="sm" variant="secondary" onPress={onClose}>
            Close
          </Button>
        </div>
      </Card.Header>

      <Card.Content className="space-y-5">
        <dl className="grid gap-3 text-sm sm:grid-cols-2 lg:grid-cols-3">
          <div>
            <dt className="text-xs font-medium text-[var(--crm-ink-muted)]">
              Deal value
            </dt>
            <dd className="font-semibold text-[var(--crm-ink)]">
              {formatCurrencyCents(deal.amountCents)}
            </dd>
          </div>
          <div>
            <dt className="text-xs font-medium text-[var(--crm-ink-muted)]">
              Expected close date
            </dt>
            <dd className="text-[var(--crm-ink)]">
              {deal.expectedCloseDate || "—"}
            </dd>
          </div>
          <div>
            <dt className="text-xs font-medium text-[var(--crm-ink-muted)]">
              Assigned member
            </dt>
            <dd className="text-[var(--crm-ink)]">
              {deal.assignedToName || "Unassigned"}
            </dd>
          </div>
          <div>
            <dt className="text-xs font-medium text-[var(--crm-ink-muted)]">
              Company
            </dt>
            <dd className="text-[var(--crm-ink)]">
              {deal.companyName || "No company"}
            </dd>
          </div>
          <div>
            <dt className="text-xs font-medium text-[var(--crm-ink-muted)]">
              Contact
            </dt>
            <dd className="text-[var(--crm-ink)]">
              {deal.contactName || "No contact"}
            </dd>
          </div>
          <div>
            <dt className="text-xs font-medium text-[var(--crm-ink-muted)]">
              Closed at
            </dt>
            <dd className="text-[var(--crm-ink)]">
              {deal.closedAt
                ? new Date(deal.closedAt).toLocaleString()
                : "Open"}
            </dd>
          </div>
        </dl>

        <div className="space-y-2 border-t border-[var(--crm-border)] pt-4">
          <h3 className="text-sm font-semibold text-[var(--crm-ink)]">
            Stage history
          </h3>
          {history.length === 0 ? (
            <p className="text-xs text-[var(--crm-ink-muted)]">
              No stage transitions recorded yet.
            </p>
          ) : (
            <ol className="space-y-2 text-xs">
              {history.map((entry) => (
                <li
                  key={entry.id}
                  className="flex flex-wrap items-center justify-between gap-2 rounded border border-[var(--crm-border)] px-3 py-2"
                >
                  <span className="font-medium text-[var(--crm-ink)]">
                    {entry.fromStage
                      ? `${stageLabel(entry.fromStage)} -> ${stageLabel(entry.toStage)}`
                      : `Created in ${stageLabel(entry.toStage)}`}
                  </span>
                  <span className="text-[var(--crm-ink-muted)]">
                    {entry.changedByName ? `${entry.changedByName} · ` : ""}
                    {new Date(entry.changedAt).toLocaleString()}
                  </span>
                </li>
              ))}
            </ol>
          )}
        </div>
      </Card.Content>
    </Card>
  );
}
