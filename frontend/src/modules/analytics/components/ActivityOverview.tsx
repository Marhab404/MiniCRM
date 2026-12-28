"use client";

import { Card } from "@heroui/react";
import type { ActivitySummary, OperationStatus } from "../types";

export interface ActivityOverviewProps {
  summary: ActivitySummary;
  statusFilter: OperationStatus;
}

export function ActivityOverview({
  summary,
  statusFilter,
}: ActivityOverviewProps) {
  const cards = [
    {
      label:
        statusFilter === "ALL" ? "Total events" : `Events (${statusFilter})`,
      value:
        statusFilter === "ALL"
          ? summary.totalEvents.toLocaleString()
          : summary.filteredEvents.toLocaleString(),
      hint:
        statusFilter === "ALL"
          ? `Across ${summary.windowCount} snapshot windows`
          : `Out of ${summary.totalEvents.toLocaleString()} total events`,
    },
    {
      label: "Peak active users",
      value: summary.peakActiveUsers.toLocaleString(),
      hint: "Max distinct active actors per window",
    },
    {
      label: "Success rate",
      value: `${summary.successRatePct.toFixed(1)}%`,
      hint: `${summary.successCount.toLocaleString()} successful operations`,
    },
    {
      label: "Error rate",
      value: `${summary.errorRatePct.toFixed(1)}%`,
      hint: `${summary.failureCount.toLocaleString()} failures · ${summary.deniedCount.toLocaleString()} denied`,
    },
    {
      label: "Avg duration",
      value: `${summary.avgDurationMs.toFixed(1)} ms`,
      hint: "Event-weighted execution latency",
    },
    {
      label: "Peak throughput",
      value: `${summary.maxThroughputPerSec.toFixed(2)} ev/s`,
      hint: "Highest sustained window rate",
    },
  ];

  return (
    <section aria-label="Activity key performance indicators">
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-6">
        {cards.map((card) => (
          <Card
            key={card.label}
            className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]"
          >
            <Card.Content className="space-y-1">
              <p className="text-xs font-medium uppercase tracking-wide text-[var(--crm-ink-muted)]">
                {card.label}
              </p>
              <p className="text-2xl font-bold tracking-tight text-[var(--crm-ink)]">
                {card.value}
              </p>
              <p className="text-xs text-[var(--crm-ink-muted)]">{card.hint}</p>
            </Card.Content>
          </Card>
        ))}
      </div>
    </section>
  );
}
