"use client";

import { ApiError } from "@/core/errors";
import { EmptyState, ErrorState, LoadingState, notify } from "@/core/ui";
import {
  type Company,
  CompanyDetailCard,
  CompanyFilters,
  CompanyForm,
  type CompanyInput,
  CompanyList,
  type CompanyListFilter,
  type CompanyListResult,
} from "@/modules/companies";
import { Alert, Button } from "@heroui/react";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { createCompany, deleteCompany, updateCompany } from "./commands";
import { fetchCompanies, fetchCompanyById } from "./queries";

export interface CompaniesPanelProps {
  activeWorkspace: {
    id: string;
    name: string;
    role: string;
  } | null;
}

const DEFAULT_FILTER: CompanyListFilter = {
  q: "",
  industry: "",
  sortBy: "createdAt",
  sortDir: "desc",
  page: 1,
  pageSize: 20,
};

export function CompaniesPanel({ activeWorkspace }: CompaniesPanelProps) {
  const [filter, setFilter] = useState<CompanyListFilter>(DEFAULT_FILTER);
  const [result, setResult] = useState<CompanyListResult>({
    companies: [],
    total: 0,
    page: 1,
    pageSize: 20,
  });
  const [isLoading, setIsLoading] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);
  const [editingCompany, setEditingCompany] = useState<Company | null>(null);
  const [selectedCompany, setSelectedCompany] = useState<Company | null>(null);
  const [busyCompanyId, setBusyCompanyId] = useState<string | null>(null);

  const canMutate =
    activeWorkspace?.role === "ADMIN" || activeWorkspace?.role === "MANAGER";
  const workspaceId = activeWorkspace?.id ?? null;

  const loadCompanies = useCallback(
    async (signal?: AbortSignal) => {
      if (!workspaceId) {
        setResult({ companies: [], total: 0, page: 1, pageSize: 20 });
        setLoadError(null);
        setIsLoading(false);
        return;
      }

      setIsLoading(true);
      setLoadError(null);
      try {
        const res = await fetchCompanies(filter, signal);
        if (!signal?.aborted) {
          setResult(res);
        }
      } catch (err) {
        if (err instanceof Error && err.name === "AbortError") {
          return;
        }
        setLoadError(
          err instanceof ApiError ? err.message : "Unable to load companies.",
        );
      } finally {
        if (!signal?.aborted) {
          setIsLoading(false);
        }
      }
    },
    [workspaceId, filter],
  );

  useEffect(() => {
    const controller = new AbortController();
    void loadCompanies(controller.signal);
    return () => controller.abort();
  }, [loadCompanies]);

  async function handleSave(input: CompanyInput) {
    setIsSubmitting(true);
    setFormError(null);
    try {
      if (editingCompany) {
        const updated = await updateCompany(editingCompany.id, input);
        if (selectedCompany?.id === updated.id) {
          setSelectedCompany(updated);
        }
        setEditingCompany(null);
        notify.success(`Updated ${updated.name}`);
      } else {
        const created = await createCompany(input);
        notify.success(`Created ${created.name}`);
      }
      await loadCompanies();
    } catch (err) {
      const message =
        err instanceof ApiError ? err.message : "Unable to save company.";
      setFormError(message);
      throw err;
    } finally {
      setIsSubmitting(false);
    }
  }

  async function handleView(companyId: string) {
    setBusyCompanyId(companyId);
    try {
      const details = await fetchCompanyById(companyId);
      setSelectedCompany(details);
    } catch (err) {
      const message =
        err instanceof ApiError
          ? err.message
          : "Unable to load company details.";
      notify.danger("Load failed", { description: message });
    } finally {
      setBusyCompanyId(null);
    }
  }

  async function handleDelete(companyId: string) {
    setBusyCompanyId(companyId);
    try {
      await deleteCompany(companyId);
      if (selectedCompany?.id === companyId) {
        setSelectedCompany(null);
      }
      if (editingCompany?.id === companyId) {
        setEditingCompany(null);
      }
      notify.success("Company deleted");
      await loadCompanies();
    } catch (err) {
      const message =
        err instanceof ApiError ? err.message : "Unable to delete company.";
      notify.danger("Delete failed", { description: message });
    } finally {
      setBusyCompanyId(null);
    }
  }

  if (!activeWorkspace) {
    return (
      <EmptyState
        title="No active workspace selected"
        description="Select or create a workspace to manage its companies."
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
      {canMutate ? (
        <CompanyForm
          key={editingCompany?.id ?? "new"}
          initialCompany={editingCompany}
          onSubmit={handleSave}
          onCancel={
            editingCompany
              ? () => {
                  setEditingCompany(null);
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
              You have read-only access to companies in {activeWorkspace.name}.
              Only ADMIN and MANAGER roles can create, edit, or delete records.
            </Alert.Description>
          </Alert.Content>
        </Alert>
      )}

      {selectedCompany ? (
        <CompanyDetailCard
          company={selectedCompany}
          canMutate={Boolean(canMutate)}
          onEdit={(company) => {
            setEditingCompany(company);
            setFormError(null);
          }}
          onClose={() => setSelectedCompany(null)}
        />
      ) : null}

      <CompanyFilters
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
        <LoadingState label="Loading companies..." />
      ) : loadError ? (
        <ErrorState
          title="Companies unavailable"
          message={loadError}
          onRetry={() => {
            void loadCompanies();
          }}
        />
      ) : (
        <CompanyList
          companies={result.companies}
          total={result.total}
          page={result.page}
          pageSize={result.pageSize}
          canMutate={Boolean(canMutate)}
          busyCompanyId={busyCompanyId}
          onView={(companyId) => {
            void handleView(companyId);
          }}
          onEdit={(company) => {
            setEditingCompany(company);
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
