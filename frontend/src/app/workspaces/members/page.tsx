"use client";

import { LoadingState, PageHeader } from "@/core/ui";
import { ProtectedRoute, useAuth } from "@/plugs/auth";
import { MembershipsPanel } from "@/plugs/memberships";
import { useWorkspaces } from "@/plugs/workspaces";

function WorkspaceMembersContent() {
  const { user } = useAuth();
  const { activeWorkspace, isLoading } = useWorkspaces();

  if (isLoading && !activeWorkspace) {
    return <LoadingState label="Loading workspace..." />;
  }

  return (
    <MembershipsPanel
      activeWorkspace={activeWorkspace}
      currentUserId={user?.id ?? ""}
    />
  );
}

export default function WorkspaceMembersPage() {
  return (
    <ProtectedRoute>
      <PageHeader
        title="Workspace members"
        description="Manage workspace team members and their RBAC roles."
      />
      <WorkspaceMembersContent />
    </ProtectedRoute>
  );
}
