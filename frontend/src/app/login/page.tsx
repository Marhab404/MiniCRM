import { PageHeader } from "@/core/ui";
import { LoginPanel } from "@/plugs/auth";

export default function LoginPage() {
  return (
    <>
      <PageHeader
        title="Sign in"
        description="Authenticate with your MiniCRM account."
      />
      <LoginPanel />
    </>
  );
}
