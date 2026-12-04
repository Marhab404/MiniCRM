import { PageHeader } from "@/core/ui";
import { ProtectedRoute } from "@/plugs/auth";
import { WorkspacesPanel } from "@/plugs/workspaces";

export default function WorkspacesPage() {
  return (
    <ProtectedRoute>
      <PageHeader
        title="Workspaces"
        description="Create, switch, and manage your multi-tenant workspaces."
      />
      <WorkspacesPanel />
    </ProtectedRoute>
  );
}
