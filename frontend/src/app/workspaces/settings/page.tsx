import { PageHeader } from "@/core/ui";
import { ProtectedRoute } from "@/plugs/auth";
import { WorkspaceSettingsPanel } from "@/plugs/workspaces";

export default function WorkspaceSettingsPage() {
  return (
    <ProtectedRoute>
      <PageHeader
        title="Workspace settings"
        description="Configure the active workspace name and slug."
      />
      <WorkspaceSettingsPanel />
    </ProtectedRoute>
  );
}
