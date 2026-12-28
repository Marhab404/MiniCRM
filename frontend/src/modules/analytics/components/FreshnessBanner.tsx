"use client";

import { Alert, Button, Card, Chip } from "@heroui/react";
import type { AnalyticsSource, FreshnessMetadata } from "../types";

export interface FreshnessBannerProps {
  source: AnalyticsSource;
  tenantId: string;
  freshness: FreshnessMetadata | null;
  autoRefreshEnabled: boolean;
  refreshIntervalSeconds: number;
  isRefreshing: boolean;
  onToggleAutoRefresh: () => void;
  onRefreshNow: () => void;
}

function formatAge(seconds: number): string {
  if (seconds < 60) {
    return `${seconds}s ago`;
  }
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) {
    return `${minutes}m ago`;
  }
  const hours = Math.floor(minutes / 60);
  const remMinutes = minutes % 60;
  return `${hours}h ${remMinutes}m ago`;
}

function formatTimestamp(iso: string | null): string {
  if (!iso) {
    return "Unavailable";
  }
  const parsed = new Date(iso);
  if (Number.isNaN(parsed.getTime())) {
    return iso;
  }
  return parsed.toLocaleString();
}

export function FreshnessBanner({
  source,
  tenantId,
  freshness,
  autoRefreshEnabled,
  refreshIntervalSeconds,
  isRefreshing,
  onToggleAutoRefresh,
  onRefreshNow,
}: FreshnessBannerProps) {
  const isStale = freshness?.isStale ?? false;

  return (
    <div className="space-y-3">
      <Card className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
        <Card.Content className="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
          <div className="flex flex-wrap items-center gap-2.5">
            <Chip
              size="sm"
              variant="soft"
              color={source === "REAL" ? "success" : "warning"}
            >
              {source === "REAL"
                ? "REAL Workspace Snapshots"
                : "SIMULATED Academic Demo"}
            </Chip>
            <Chip
              size="sm"
              variant="soft"
              color={isStale ? "warning" : "accent"}
            >
              {freshness
                ? isStale
                  ? `Stale (${formatAge(freshness.ageSeconds)})`
                  : `Fresh (${formatAge(freshness.ageSeconds)})`
                : "Awaiting snapshot"}
            </Chip>
            <span className="font-mono text-xs text-[var(--crm-ink-muted)]">
              Tenant: {tenantId}
            </span>
          </div>

          <div className="flex flex-wrap items-center gap-3 text-xs text-[var(--crm-ink-muted)]">
            <span>
              Generated:{" "}
              <strong className="font-medium text-[var(--crm-ink)]">
                {formatTimestamp(freshness?.latestGeneratedAt ?? null)}
              </strong>
            </span>
            <span>
              Exported:{" "}
              <strong className="font-medium text-[var(--crm-ink)]">
                {formatTimestamp(freshness?.latestExportedAt ?? null)}
              </strong>
            </span>
            <span>
              Snapshots:{" "}
              <strong className="font-medium text-[var(--crm-ink)]">
                {freshness?.snapshotCount ?? 0}
              </strong>
            </span>
            <Button
              size="sm"
              variant="secondary"
              onPress={onToggleAutoRefresh}
              aria-pressed={autoRefreshEnabled}
            >
              Auto-refresh ({refreshIntervalSeconds}s):{" "}
              {autoRefreshEnabled ? "On" : "Off"}
            </Button>
            <Button
              size="sm"
              variant="primary"
              isDisabled={isRefreshing}
              onPress={onRefreshNow}
            >
              {isRefreshing ? "Refreshing..." : "Refresh now"}
            </Button>
          </div>
        </Card.Content>
      </Card>

      {isStale && freshness ? (
        <Alert status="warning">
          <Alert.Indicator />
          <Alert.Content>
            <Alert.Title>Analytics snapshots are stale</Alert.Title>
            <Alert.Description>
              The newest PostgreSQL snapshot was exported{" "}
              {formatAge(freshness.ageSeconds)}, exceeding the{" "}
              {Math.round(freshness.staleThresholdSeconds / 60)}-minute
              freshness threshold. Trigger or wait for the scheduled Big Data
              exporter run to refresh figures.
            </Alert.Description>
          </Alert.Content>
        </Alert>
      ) : null}
    </div>
  );
}
