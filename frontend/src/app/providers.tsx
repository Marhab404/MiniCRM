"use client";

import { AppShell, type NavItem, ThemeProvider } from "@/core/ui";
import { AuthProvider, useAuth } from "@/plugs/auth";
import { Toast } from "@heroui/react";
import type { ReactNode } from "react";

function ShellWithAuthNav({ children }: { children: ReactNode }) {
  const { user } = useAuth();

  const navItems: NavItem[] = user
    ? [
        { label: "Overview", href: "/" },
        { label: "Account", href: "/account" },
      ]
    : [
        { label: "Overview", href: "/" },
        { label: "Sign in", href: "/login" },
        { label: "Create account", href: "/register" },
      ];

  return <AppShell navItems={navItems}>{children}</AppShell>;
}

export function Providers({ children }: { children: ReactNode }) {
  return (
    <ThemeProvider>
      <Toast.Provider placement="bottom end" />
      <AuthProvider>
        <ShellWithAuthNav>{children}</ShellWithAuthNav>
      </AuthProvider>
    </ThemeProvider>
  );
}
