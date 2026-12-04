"use client";

import { LoadingState, PageHeader } from "@/core/ui";
import { ProtectedRoute } from "@/plugs/auth";
import { CompaniesPanel } from "@/plugs/companies";
import { useWorkspaces } from "@/plugs/workspaces";

function CompaniesContent() {
  const { activeWorkspace, isLoading } = useWorkspaces();

  if (isLoading && !activeWorkspace) {
    return <LoadingState label="Loading workspace..." />;
  }

  return (
    <CompaniesPanel
      key={activeWorkspace?.id ?? "none"}
      activeWorkspace={activeWorkspace}
    />
  );
}

export default function CompaniesPage() {
  return (
    <ProtectedRoute>
      <PageHeader
        title="Companies"
        description="Manage workspace company profiles, search records, and keep directory details up to date."
      />
      <CompaniesContent />
    </ProtectedRoute>
  );
}
