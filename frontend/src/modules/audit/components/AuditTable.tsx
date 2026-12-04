"use client";

import { Button, Chip, EmptyState, Table } from "@heroui/react";
import type { AuditEvent, AuditStatus } from "../types";

export interface AuditTableProps {
  events: ReadonlyArray<AuditEvent>;
  total: number;
  page: number;
  pageSize: number;
  isLoading: boolean;
  onPageChange: (nextPage: number) => void;
}

function statusChipColor(
  status: AuditStatus,
): "success" | "warning" | "danger" {
  switch (status) {
    case "SUCCESS":
      return "success";
    case "DENIED":
      return "warning";
    case "FAILURE":
      return "danger";
  }
}

function formatShortId(value: string | null): string {
  if (!value) {
    return "—";
  }
  return value.length > 10 ? `${value.slice(0, 8)}...` : value;
}

function formatEventTime(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return iso;
  }
  return date.toLocaleString();
}

export function AuditTable({
  events,
  total,
  page,
  pageSize,
  isLoading,
  onPageChange,
}: AuditTableProps) {
  if (events.length === 0) {
    return (
      <EmptyState className="flex flex-col items-center justify-center gap-2 rounded-[var(--crm-radius-lg)] border border-dashed border-[var(--crm-border)] bg-[var(--crm-surface)] p-8 text-center">
        <p className="text-base font-semibold text-[var(--crm-ink)]">
          No audit events found
        </p>
        <p className="text-sm text-[var(--crm-ink-muted)]">
          No activity matches the active filters for this workspace.
        </p>
      </EmptyState>
    );
  }

  const totalPages = Math.max(1, Math.ceil(total / pageSize));

  return (
    <div className="space-y-4">
      <Table className="rounded-[var(--crm-radius-lg)] border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
        <Table.ScrollContainer>
          <Table.Content aria-label="Workspace audit events">
            <Table.Header className="text-[var(--crm-ink)]">
              <Table.Column isRowHeader className="text-[var(--crm-ink)]">
                Action
              </Table.Column>
              <Table.Column className="text-[var(--crm-ink)]">
                Resource
              </Table.Column>
              <Table.Column className="text-[var(--crm-ink)]">
                Status
              </Table.Column>
              <Table.Column className="text-[var(--crm-ink)]">
                Role
              </Table.Column>
              <Table.Column className="text-[var(--crm-ink)]">
                Error
              </Table.Column>
              <Table.Column className="text-[var(--crm-ink)]">
                Duration
              </Table.Column>
              <Table.Column className="text-[var(--crm-ink)]">
                Time
              </Table.Column>
              <Table.Column className="text-[var(--crm-ink)]">
                Event ID
              </Table.Column>
            </Table.Header>
            <Table.Body>
              {events.map((ev) => (
                <Table.Row key={ev.event_id}>
                  <Table.Cell className="font-mono text-xs text-[var(--crm-ink)]">
                    {ev.action}
                  </Table.Cell>
                  <Table.Cell className="text-xs text-[var(--crm-ink-muted)]">
                    <span>{ev.resource_type}</span>
                    {ev.resource_id ? (
                      <span className="ml-1 font-mono">
                        ({formatShortId(ev.resource_id)})
                      </span>
                    ) : null}
                  </Table.Cell>
                  <Table.Cell>
                    <Chip
                      size="sm"
                      color={statusChipColor(ev.status)}
                      variant="soft"
                    >
                      <Chip.Label>{ev.status}</Chip.Label>
                    </Chip>
                  </Table.Cell>
                  <Table.Cell className="text-xs text-[var(--crm-ink-muted)]">
                    {ev.role_id ?? "—"}
                  </Table.Cell>
                  <Table.Cell className="font-mono text-xs text-[var(--crm-ink-muted)]">
                    {ev.error_code ?? "—"}
                  </Table.Cell>
                  <Table.Cell className="font-mono text-xs text-[var(--crm-ink-muted)]">
                    {ev.duration_ms}ms
                  </Table.Cell>
                  <Table.Cell className="text-xs text-[var(--crm-ink-muted)]">
                    {formatEventTime(ev.event_time)}
                  </Table.Cell>
                  <Table.Cell className="font-mono text-xs text-[var(--crm-ink-muted)]">
                    {formatShortId(ev.event_id)}
                  </Table.Cell>
                </Table.Row>
              ))}
            </Table.Body>
          </Table.Content>
        </Table.ScrollContainer>
      </Table>

      <div className="flex flex-wrap items-center justify-between gap-3 text-sm text-[var(--crm-ink-muted)]">
        <p>
          Showing page {page} of {totalPages} ({total} total events)
        </p>
        <div className="flex items-center gap-2">
          <Button
            size="sm"
            variant="secondary"
            isDisabled={isLoading || page <= 1}
            onPress={() => onPageChange(page - 1)}
          >
            Previous
          </Button>
          <Button
            size="sm"
            variant="secondary"
            isDisabled={isLoading || page >= totalPages}
            onPress={() => onPageChange(page + 1)}
          >
            Next
          </Button>
        </div>
      </div>
    </div>
  );
}
