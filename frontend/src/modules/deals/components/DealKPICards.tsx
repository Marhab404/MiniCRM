"use client";

import { Card } from "@heroui/react";
import { type PipelineKPIs, formatCurrencyCents } from "../types";

export interface DealKPICardsProps {
  kpis: PipelineKPIs;
  isLoading: boolean;
}

export function DealKPICards({ kpis, isLoading }: DealKPICardsProps) {
  const cards = [
    {
      label: "Total deal value",
      value: formatCurrencyCents(kpis.totalValueCents),
      meta: `${kpis.totalDeals} total deal${kpis.totalDeals === 1 ? "" : "s"}`,
    },
    {
      label: "Open deals",
      value: String(kpis.openDeals),
      meta: `${formatCurrencyCents(kpis.openValueCents)} in active stages`,
    },
    {
      label: "Won deals",
      value: String(kpis.wonDeals),
      meta: `${formatCurrencyCents(kpis.wonValueCents)} closed won`,
    },
    {
      label: "Conversion rate",
      value: `${kpis.conversionRate.toFixed(1)}%`,
      meta: `${kpis.wonDeals} won / ${kpis.wonDeals + kpis.lostDeals} closed`,
    },
  ];

  return (
    <section
      aria-label="Pipeline KPI summary"
      className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4"
    >
      {cards.map((item) => (
        <Card
          key={item.label}
          className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]"
        >
          <Card.Header className="pb-1">
            <p className="text-xs font-medium uppercase tracking-wide text-[var(--crm-ink-muted)]">
              {item.label}
            </p>
          </Card.Header>
          <Card.Content className="space-y-1 pt-0">
            <p className="text-2xl font-semibold text-[var(--crm-ink)]">
              {isLoading && kpis.totalDeals === 0 ? "—" : item.value}
            </p>
            <p className="text-xs text-[var(--crm-ink-muted)]">{item.meta}</p>
          </Card.Content>
        </Card>
      ))}
    </section>
  );
}
