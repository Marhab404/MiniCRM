import { PageHeader } from "@/core/ui";
import { AccountPanel, ProtectedRoute } from "@/plugs/auth";

export default function AccountPage() {
  return (
    <ProtectedRoute>
      <PageHeader
        title="Account"
        description="Manage your profile details and password security."
      />
      <AccountPanel />
    </ProtectedRoute>
  );
}
