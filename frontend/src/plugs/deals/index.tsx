"use client";

import { ApiError } from "@/core/errors";
import { EmptyState, ErrorState, LoadingState, notify } from "@/core/ui";
import {
  type Deal,
  type DealDetail,
  DealDetailCard,
  DealFilters,
  DealForm,
  type DealInput,
  DealKPICards,
  DealKanbanBoard,
  DealList,
  type DealListFilter,
  type DealListResult,
  type DealStage,
  type PipelineKPIs,
  type SelectOption,
} from "@/modules/deals";
import { Alert, Button } from "@heroui/react";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import {
  createDeal,
  deleteDeal,
  transitionDealStage,
  updateDeal,
} from "./commands";
import { fetchDealDetail, fetchDeals, fetchPipelineKPIs } from "./queries";

export interface DealsPanelProps {
  activeWorkspace: {
    id: string;
    name: string;
    role: string;
  } | null;
  companyOptions: ReadonlyArray<SelectOption>;
  contactOptions: ReadonlyArray<SelectOption>;
  memberOptions: ReadonlyArray<SelectOption>;
}

const DEFAULT_FILTER: DealListFilter = {
  q: "",
  stage: "",
  companyId: "",
  contactId: "",
  assignedToUserId: "",
  sortBy: "createdAt",
  sortDir: "desc",
  page: 1,
  pageSize: 20,
};

const EMPTY_KPIS: PipelineKPIs = {
  totalDeals: 0,
  openDeals: 0,
  wonDeals: 0,
  lostDeals: 0,
  totalValueCents: 0,
  openValueCents: 0,
  wonValueCents: 0,
  conversionRate: 0,
};

export function DealsPanel({
  activeWorkspace,
  companyOptions,
  contactOptions,
  memberOptions,
}: DealsPanelProps) {
  const [viewMode, setViewMode] = useState<"list" | "kanban">("list");
  const [filter, setFilter] = useState<DealListFilter>(DEFAULT_FILTER);
  const [result, setResult] = useState<DealListResult>({
    deals: [],
    total: 0,
    page: 1,
    pageSize: 20,
  });
  const [kpis, setKpis] = useState<PipelineKPIs>(EMPTY_KPIS);
  const [isLoading, setIsLoading] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);
  const [editingDeal, setEditingDeal] = useState<Deal | null>(null);
  const [selectedDetail, setSelectedDetail] = useState<DealDetail | null>(null);
  const [busyDealId, setBusyDealId] = useState<string | null>(null);

  const canMutate =
    activeWorkspace?.role === "ADMIN" || activeWorkspace?.role === "MANAGER";
  const workspaceId = activeWorkspace?.id ?? null;

  const loadPipeline = useCallback(
    async (signal?: AbortSignal) => {
      if (!workspaceId) {
        setResult({ deals: [], total: 0, page: 1, pageSize: 20 });
        setKpis(EMPTY_KPIS);
        setLoadError(null);
        setIsLoading(false);
        return;
      }

      setIsLoading(true);
      setLoadError(null);
      try {
        const effectiveFilter =
          viewMode === "kanban"
            ? { ...filter, page: 1, pageSize: 100 }
            : filter;
        const [dealsRes, kpiRes] = await Promise.all([
          fetchDeals(effectiveFilter, signal),
          fetchPipelineKPIs(signal),
        ]);
        if (!signal?.aborted) {
          setResult(dealsRes);
          setKpis(kpiRes);
        }
      } catch (err) {
        if (err instanceof Error && err.name === "AbortError") {
          return;
        }
        setLoadError(
          err instanceof ApiError ? err.message : "Unable to load deals.",
        );
      } finally {
        if (!signal?.aborted) {
          setIsLoading(false);
        }
      }
    },
    [workspaceId, filter, viewMode],
  );

  useEffect(() => {
    const controller = new AbortController();
    void loadPipeline(controller.signal);
    return () => controller.abort();
  }, [loadPipeline]);

  async function refreshSelectedDetail(dealId: string) {
    if (selectedDetail?.deal.id === dealId) {
      const updated = await fetchDealDetail(dealId);
      setSelectedDetail(updated);
    }
  }

  async function handleSave(input: DealInput) {
    setIsSubmitting(true);
    setFormError(null);
    try {
      if (editingDeal) {
        const updated = await updateDeal(editingDeal.id, input);
        await refreshSelectedDetail(updated.id);
        setEditingDeal(null);
        notify.success(`Updated "${updated.title}"`);
      } else {
        const created = await createDeal(input);
        notify.success(`Created "${created.title}"`);
      }
      await loadPipeline();
    } catch (err) {
      const message =
        err instanceof ApiError ? err.message : "Unable to save deal.";
      setFormError(message);
      throw err;
    } finally {
      setIsSubmitting(false);
    }
  }

  async function handleView(dealId: string) {
    setBusyDealId(dealId);
    try {
      const detail = await fetchDealDetail(dealId);
      setSelectedDetail(detail);
    } catch (err) {
      const message =
        err instanceof ApiError ? err.message : "Unable to load deal details.";
      notify.danger("Load failed", { description: message });
    } finally {
      setBusyDealId(null);
    }
  }

  async function handleTransitionStage(dealId: string, targetStage: DealStage) {
    setBusyDealId(dealId);
    try {
      const updated = await transitionDealStage(dealId, targetStage);
      await refreshSelectedDetail(dealId);
      if (editingDeal?.id === dealId) {
        setEditingDeal(updated);
      }
      notify.success(`Moved "${updated.title}" to ${updated.stage}`);
      await loadPipeline();
    } catch (err) {
      const message =
        err instanceof ApiError
          ? err.message
          : "Unable to transition deal stage.";
      notify.danger("Stage change failed", { description: message });
    } finally {
      setBusyDealId(null);
    }
  }

  async function handleDelete(dealId: string) {
    setBusyDealId(dealId);
    try {
      await deleteDeal(dealId);
      if (selectedDetail?.deal.id === dealId) {
        setSelectedDetail(null);
      }
      if (editingDeal?.id === dealId) {
        setEditingDeal(null);
      }
      notify.success("Deal deleted");
      await loadPipeline();
    } catch (err) {
      const message =
        err instanceof ApiError ? err.message : "Unable to delete deal.";
      notify.danger("Delete failed", { description: message });
    } finally {
      setBusyDealId(null);
    }
  }

  if (!activeWorkspace) {
    return (
      <EmptyState
        title="No active workspace selected"
        description="Select or create a workspace to manage its sales pipeline."
        action={
          <Link href="/workspaces">
            <Button size="sm">Choose workspace</Button>
          </Link>
        }
      />
    );
  }

  return (
    <div className="space-y-6">
      <DealKPICards kpis={kpis} isLoading={isLoading} />

      {canMutate ? (
        <DealForm
          key={editingDeal?.id ?? "new"}
          initialDeal={editingDeal}
          companyOptions={companyOptions}
          contactOptions={contactOptions}
          memberOptions={memberOptions}
          onSubmit={handleSave}
          onCancel={
            editingDeal
              ? () => {
                  setEditingDeal(null);
                  setFormError(null);
                }
              : undefined
          }
          isSubmitting={isSubmitting}
          error={formError}
        />
      ) : (
        <Alert status="accent">
          <Alert.Content>
            <Alert.Description>
              You have read-only access to the sales pipeline in{" "}
              {activeWorkspace.name}. Only ADMIN and MANAGER roles can create,
              edit, move, or delete deals.
            </Alert.Description>
          </Alert.Content>
        </Alert>
      )}

      {selectedDetail ? (
        <DealDetailCard
          detail={selectedDetail}
          canMutate={Boolean(canMutate)}
          onEdit={(deal) => {
            setEditingDeal(deal);
            setFormError(null);
          }}
          onClose={() => setSelectedDetail(null)}
        />
      ) : null}

      <div className="flex flex-wrap items-center justify-between gap-3">
        <fieldset
          aria-label="Pipeline view mode"
          className="m-0 flex items-center gap-2 border-0 p-0"
        >
          <Button
            size="sm"
            variant={viewMode === "list" ? "primary" : "secondary"}
            aria-pressed={viewMode === "list"}
            onPress={() => setViewMode("list")}
          >
            List view
          </Button>
          <Button
            size="sm"
            variant={viewMode === "kanban" ? "primary" : "secondary"}
            aria-pressed={viewMode === "kanban"}
            onPress={() => setViewMode("kanban")}
          >
            Kanban view
          </Button>
        </fieldset>
      </div>

      <DealFilters
        filter={filter}
        companyOptions={companyOptions}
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
        <LoadingState label="Loading deals..." />
      ) : loadError ? (
        <ErrorState
          title="Deals unavailable"
          message={loadError}
          onRetry={() => {
            void loadPipeline();
          }}
        />
      ) : viewMode === "kanban" ? (
        <DealKanbanBoard
          deals={result.deals}
          canMutate={Boolean(canMutate)}
          busyDealId={busyDealId}
          onView={(dealId) => {
            void handleView(dealId);
          }}
          onTransitionStage={handleTransitionStage}
        />
      ) : (
        <DealList
          deals={result.deals}
          total={result.total}
          page={result.page}
          pageSize={result.pageSize}
          canMutate={Boolean(canMutate)}
          busyDealId={busyDealId}
          onView={(dealId) => {
            void handleView(dealId);
          }}
          onEdit={(deal) => {
            setEditingDeal(deal);
            setFormError(null);
          }}
          onDelete={handleDelete}
          onPageChange={(nextPage) => {
            setFilter((prev) => ({ ...prev, page: nextPage }));
          }}
        />
      )}
    </div>
  );
}
