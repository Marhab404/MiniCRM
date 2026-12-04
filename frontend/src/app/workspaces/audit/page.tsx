"use client";

import { LoadingState, PageHeader } from "@/core/ui";
import { AuditPanel } from "@/plugs/audit";
import { ProtectedRoute } from "@/plugs/auth";
import { useWorkspaces } from "@/plugs/workspaces";

function WorkspaceAuditContent() {
  const { activeWorkspace, isLoading } = useWorkspaces();

  if (isLoading && !activeWorkspace) {
    return <LoadingState label="Loading workspace..." />;
  }

  return <AuditPanel activeWorkspace={activeWorkspace} />;
}

export default function WorkspaceAuditPage() {
  return (
    <ProtectedRoute>
      <PageHeader
        title="Audit log"
        description="Review immutable workspace activity and outbox-backed audit events."
      />
      <WorkspaceAuditContent />
    </ProtectedRoute>
  );
}
