"use client";

import { ApiError } from "@/core/errors";
import { EmptyState, ErrorState, LoadingState } from "@/core/ui";
import {
  AuditFilters,
  type AuditListFilter,
  type AuditListResult,
  AuditTable,
} from "@/modules/audit";
import { Alert, Button } from "@heroui/react";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { fetchAuditEvents } from "./queries";

export interface AuditPanelProps {
  activeWorkspace: {
    id: string;
    name: string;
    role: string;
  } | null;
}

const DEFAULT_FILTER: AuditListFilter = {
  status: "",
  resourceType: "",
  action: "",
  page: 1,
  pageSize: 20,
};

export function AuditPanel({ activeWorkspace }: AuditPanelProps) {
  const [filter, setFilter] = useState<AuditListFilter>(DEFAULT_FILTER);
  const [result, setResult] = useState<AuditListResult>({
    events: [],
    total: 0,
    page: 1,
    pageSize: 20,
  });
  const [isLoading, setIsLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const canViewAudit =
    activeWorkspace?.role === "ADMIN" || activeWorkspace?.role === "MANAGER";
  const workspaceId = activeWorkspace?.id ?? null;

  const loadAudit = useCallback(
    async (signal?: AbortSignal) => {
      if (!workspaceId || !canViewAudit) {
        setResult({ events: [], total: 0, page: 1, pageSize: 20 });
        setError(null);
        setIsLoading(false);
        return;
      }

      setIsLoading(true);
      setError(null);
      try {
        const res = await fetchAuditEvents(filter, signal);
        if (!signal?.aborted) {
          setResult(res);
        }
      } catch (err) {
        if (err instanceof Error && err.name === "AbortError") {
          return;
        }
        setError(
          err instanceof ApiError
            ? err.message
            : "Unable to load audit history.",
        );
      } finally {
        if (!signal?.aborted) {
          setIsLoading(false);
        }
      }
    },
    [workspaceId, canViewAudit, filter],
  );

  useEffect(() => {
    const controller = new AbortController();
    void loadAudit(controller.signal);
    return () => controller.abort();
  }, [loadAudit]);

  if (!activeWorkspace) {
    return (
      <EmptyState
        title="No active workspace selected"
        description="Select or create a workspace to inspect its audit history."
        action={
          <Link href="/workspaces">
            <Button size="sm">Choose workspace</Button>
          </Link>
        }
      />
    );
  }

  if (!canViewAudit) {
    return (
      <Alert status="accent">
        <Alert.Content>
          <Alert.Title>Restricted access</Alert.Title>
          <Alert.Description>
            Your role ({activeWorkspace.role}) in {activeWorkspace.name} does
            not include permission to view workspace audit history.
          </Alert.Description>
        </Alert.Content>
      </Alert>
    );
  }

  return (
    <div className="space-y-6">
      <AuditFilters
        filter={filter}
        isLoading={isLoading}
        onApply={(next) => {
          setFilter((prev) => ({
            ...prev,
            ...next,
            page: 1,
          }));
        }}
      />

      {isLoading ? (
        <LoadingState label="Loading audit events..." />
      ) : error ? (
        <ErrorState
          title="Audit history unavailable"
          message={error}
          onRetry={() => {
            void loadAudit();
          }}
        />
      ) : (
        <AuditTable
          events={result.events}
          total={result.total}
          page={result.page}
          pageSize={result.pageSize}
          isLoading={isLoading}
          onPageChange={(nextPage) => {
            setFilter((prev) => ({ ...prev, page: nextPage }));
          }}
        />
      )}
    </div>
  );
}
