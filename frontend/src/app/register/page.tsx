import { PageHeader } from "@/core/ui";
import { RegisterPanel } from "@/plugs/auth";

export default function RegisterPage() {
  return (
    <>
      <PageHeader
        title="Create account"
        description="Register a new MiniCRM user account."
      />
      <RegisterPanel />
    </>
  );
}
