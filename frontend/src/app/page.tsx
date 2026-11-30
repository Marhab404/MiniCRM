import { HealthStatusPanel } from "@/plugs/health";

export default function HomePage() {
  return (
    <main className="mx-auto flex min-h-screen max-w-4xl flex-col items-center justify-center gap-6 px-6 py-12">
      <header className="text-center">
        <h1 className="text-3xl font-bold tracking-tight text-[var(--crm-ink)]">
          MiniCRM
        </h1>
        <p className="mt-2 text-sm text-[var(--crm-ink-muted)]">
          Core + Plug-and-Play Modules + Lightweight CQRS Foundation
        </p>
      </header>
      <HealthStatusPanel />
    </main>
  );
}
