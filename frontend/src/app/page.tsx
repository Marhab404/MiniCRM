import { PageHeader } from "@/core/ui";
import { HealthStatusPanel } from "@/plugs/health";

export default function HomePage() {
  return (
    <>
      <PageHeader
        title="MiniCRM"
        description="Core + Plug-and-Play Modules + Lightweight CQRS Foundation"
      />
      <HealthStatusPanel />
    </>
  );
}
