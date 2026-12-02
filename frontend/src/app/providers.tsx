"use client";

import { AppShell, ThemeProvider } from "@/core/ui";
import { Toast } from "@heroui/react";
import type { ReactNode } from "react";

export function Providers({ children }: { children: ReactNode }) {
  return (
    <ThemeProvider>
      <Toast.Provider placement="bottom end" />
      <AppShell>{children}</AppShell>
    </ThemeProvider>
  );
}
