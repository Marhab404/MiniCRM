"use client";

import { Button, Card, Chip, EmptyState } from "@heroui/react";
import type { Workspace } from "../types";

export interface WorkspaceListProps {
  workspaces: ReadonlyArray<Workspace>;
  activeWorkspaceId: string | null;
  onSelect: (tenantId: string) => Promise<void>;
  isSwitching: boolean;
}

export function WorkspaceList({
  workspaces,
  activeWorkspaceId,
  onSelect,
  isSwitching,
}: WorkspaceListProps) {
  if (workspaces.length === 0) {
    return (
      <EmptyState className="flex flex-col items-center justify-center gap-2 rounded-[var(--crm-radius-lg)] border border-dashed border-[var(--crm-border)] bg-[var(--crm-surface)] p-8 text-center">
        <p className="text-base font-semibold text-[var(--crm-ink)]">
          No workspaces yet
        </p>
        <p className="text-sm text-[var(--crm-ink-muted)]">
          Create your first workspace to establish an active tenant context.
        </p>
      </EmptyState>
    );
  }

  return (
    <div className="space-y-3">
      {workspaces.map((ws) => {
        const isActive = ws.id === activeWorkspaceId;
        return (
          <Card
            key={ws.id}
            className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]"
          >
            <Card.Header className="flex flex-row flex-wrap items-center justify-between gap-3">
              <div className="space-y-1">
                <div className="flex items-center gap-2">
                  <h2 className="text-base font-semibold text-[var(--crm-ink)]">
                    {ws.name}
                  </h2>
                  <Chip size="sm" variant="soft">
                    <Chip.Label>{ws.role}</Chip.Label>
                  </Chip>
                  {isActive ? (
                    <Chip size="sm" color="success" variant="soft">
                      <Chip.Label>Active</Chip.Label>
                    </Chip>
                  ) : null}
                </div>
                <p className="font-mono text-xs text-[var(--crm-ink-muted)]">
                  {ws.slug}
                </p>
              </div>

              <Button
                size="sm"
                variant={isActive ? "secondary" : "primary"}
                isDisabled={isActive || isSwitching}
                onPress={() => {
                  void onSelect(ws.id);
                }}
              >
                {isActive ? "Selected" : "Switch"}
              </Button>
            </Card.Header>
          </Card>
        );
      })}
    </div>
  );
}
