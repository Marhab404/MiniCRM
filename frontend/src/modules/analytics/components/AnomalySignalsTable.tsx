"use client";

import { Card, Chip, EmptyState, Table } from "@heroui/react";
import type { GraphAnomaly } from "../types";

export interface AnomalySignalsTableProps {
  anomalies: ReadonlyArray<GraphAnomaly>;
}

function severityColor(severity: string): "default" | "warning" | "danger" {
  switch (severity.toUpperCase()) {
    case "HIGH":
      return "danger";
    case "MEDIUM":
      return "warning";
    default:
      return "default";
  }
}

export function AnomalySignalsTable({ anomalies }: AnomalySignalsTableProps) {
  return (
    <Card className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
      <Card.Header className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h2 className="text-lg font-semibold text-[var(--crm-ink)]">
            Graph Anomaly Review Signals
          </h2>
          <p className="text-xs text-[var(--crm-ink-muted)]">
            Signals detected by GraphFrames &amp; GraphX are classified as
            review signals requiring human assessment, not confirmed security
            violations.
          </p>
        </div>
        <Chip size="sm" variant="soft" color="warning">
          {anomalies.length} signals
        </Chip>
      </Card.Header>

      <Card.Content>
        {anomalies.length === 0 ? (
          <EmptyState className="flex flex-col items-center justify-center gap-2 rounded-[var(--crm-radius-md)] border border-dashed border-[var(--crm-border)] p-6 text-center">
            <p className="text-sm font-semibold text-[var(--crm-ink)]">
              No anomaly review signals
            </p>
            <p className="text-xs text-[var(--crm-ink-muted)]">
              No multi-role, cross-tenant, unauthorized-access, or fan-out
              review signals were emitted for this tenant snapshot.
            </p>
          </EmptyState>
        ) : (
          <Table>
            <Table.ScrollContainer>
              <Table.Content aria-label="Graph anomaly review signals">
                <Table.Header className="text-[var(--crm-ink)]">
                  <Table.Column isRowHeader className="text-[var(--crm-ink)]">
                    Signal Type
                  </Table.Column>
                  <Table.Column className="text-[var(--crm-ink)]">
                    Engine
                  </Table.Column>
                  <Table.Column className="text-[var(--crm-ink)]">
                    Classification
                  </Table.Column>
                  <Table.Column className="text-[var(--crm-ink)]">
                    Severity
                  </Table.Column>
                  <Table.Column className="text-[var(--crm-ink)]">
                    Entity / Vertex
                  </Table.Column>
                  <Table.Column className="text-[var(--crm-ink)]">
                    Metric
                  </Table.Column>
                  <Table.Column className="text-[var(--crm-ink)]">
                    Details
                  </Table.Column>
                </Table.Header>
                <Table.Body>
                  {anomalies.map((signal) => (
                    <Table.Row key={`${signal.engine}:${signal.signalId}`}>
                      <Table.Cell className="font-mono text-xs text-[var(--crm-ink)]">
                        {signal.signalType}
                      </Table.Cell>
                      <Table.Cell className="text-xs text-[var(--crm-ink-muted)]">
                        {signal.engine}
                      </Table.Cell>
                      <Table.Cell>
                        <Chip size="sm" variant="soft" color="accent">
                          {signal.classification}
                        </Chip>
                      </Table.Cell>
                      <Table.Cell>
                        <Chip
                          size="sm"
                          variant="soft"
                          color={severityColor(signal.severity)}
                        >
                          {signal.severity}
                        </Chip>
                      </Table.Cell>
                      <Table.Cell className="font-mono text-xs text-[var(--crm-ink-muted)]">
                        {signal.entityId || signal.vertexId}
                      </Table.Cell>
                      <Table.Cell className="text-xs font-medium text-[var(--crm-ink)]">
                        {signal.metricValue}
                      </Table.Cell>
                      <Table.Cell className="text-xs text-[var(--crm-ink-muted)]">
                        {signal.details || "—"}
                      </Table.Cell>
                    </Table.Row>
                  ))}
                </Table.Body>
              </Table.Content>
            </Table.ScrollContainer>
          </Table>
        )}
      </Card.Content>
    </Card>
  );
}
