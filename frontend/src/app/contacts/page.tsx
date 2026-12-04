"use client";

import { LoadingState, PageHeader } from "@/core/ui";
import type { CompanyOption } from "@/modules/contacts";
import { ProtectedRoute } from "@/plugs/auth";
import { fetchCompanies } from "@/plugs/companies/queries";
import { ContactsPanel } from "@/plugs/contacts";
import { useWorkspaces } from "@/plugs/workspaces";
import { useEffect, useState } from "react";

function ContactsContent() {
  const { activeWorkspace, isLoading } = useWorkspaces();
  const [companyOptions, setCompanyOptions] = useState<CompanyOption[]>([]);
  const workspaceId = activeWorkspace?.id ?? null;

  useEffect(() => {
    if (!workspaceId) {
      setCompanyOptions([]);
      return;
    }

    const controller = new AbortController();
    fetchCompanies(
      {
        q: "",
        industry: "",
        sortBy: "name",
        sortDir: "asc",
        page: 1,
        pageSize: 100,
      },
      controller.signal,
    )
      .then((res) => {
        if (!controller.signal.aborted) {
          setCompanyOptions(
            res.companies.map((c) => ({ id: c.id, name: c.name })),
          );
        }
      })
      .catch(() => {
        if (!controller.signal.aborted) {
          setCompanyOptions([]);
        }
      });

    return () => controller.abort();
  }, [workspaceId]);

  if (isLoading && !activeWorkspace) {
    return <LoadingState label="Loading workspace..." />;
  }

  return (
    <ContactsPanel
      key={workspaceId ?? "none"}
      activeWorkspace={activeWorkspace}
      companyOptions={companyOptions}
    />
  );
}

export default function ContactsPage() {
  return (
    <ProtectedRoute>
      <PageHeader
        title="Contacts"
        description="Manage workspace contacts, associate people with companies, and keep details organized."
      />
      <ContactsContent />
    </ProtectedRoute>
  );
}
