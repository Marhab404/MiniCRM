"use client";

import { Button, Card, Chip, Spinner } from "@heroui/react";
import type { HealthStatusProps } from "../types";

export function HealthStatus({
  report,
  isLoading,
  error,
  onRefresh,
}: HealthStatusProps) {
  return (
    <Card className="w-full max-w-lg border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-sm">
      <Card.Header className="flex flex-row items-center justify-between gap-4">
        <div>
          <Card.Title className="text-lg font-semibold text-[var(--crm-ink)]">
            Backend Connectivity
          </Card.Title>
          <Card.Description className="text-sm text-[var(--crm-ink-muted)]">
            Authoritative Go API health status
          </Card.Description>
        </div>
        {report ? (
          <Chip color="success" variant="soft">
            <Chip.Label>{report.status.toUpperCase()}</Chip.Label>
          </Chip>
        ) : error ? (
          <Chip color="danger" variant="soft">
            <Chip.Label>UNAVAILABLE</Chip.Label>
          </Chip>
        ) : (
          <Chip color="default" variant="soft">
            <Chip.Label>CHECKING</Chip.Label>
          </Chip>
        )}
      </Card.Header>

      <Card.Content className="space-y-3 text-sm">
        {isLoading && !report ? (
          <div className="flex items-center gap-2 text-[var(--crm-ink-muted)]">
            <Spinner size="sm" />
            <span>Checking API health...</span>
          </div>
        ) : error ? (
          <p className="rounded-lg border border-danger/30 bg-danger/10 p-3 text-danger">
            {error}
          </p>
        ) : report ? (
          <dl className="grid grid-cols-2 gap-2 rounded-lg bg-[var(--crm-surface-subtle)] p-3">
            <dt className="text-[var(--crm-ink-muted)]">Service</dt>
            <dd className="font-medium text-[var(--crm-ink)]">
              {report.service}
            </dd>
            <dt className="text-[var(--crm-ink-muted)]">Environment</dt>
            <dd className="font-medium text-[var(--crm-ink)]">
              {report.environment}
            </dd>
            <dt className="text-[var(--crm-ink-muted)]">Timestamp</dt>
            <dd className="font-mono text-xs text-[var(--crm-ink)]">
              {report.timestamp}
            </dd>
          </dl>
        ) : null}
      </Card.Content>

      <Card.Footer className="flex justify-end">
        <Button
          variant="secondary"
          size="sm"
          onPress={onRefresh}
          isDisabled={isLoading}
        >
          {isLoading ? "Refreshing..." : "Refresh Health"}
        </Button>
      </Card.Footer>
    </Card>
  );
}
