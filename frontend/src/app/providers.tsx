"use client";

import { AppShell, type NavItem, ThemeProvider } from "@/core/ui";
import { AuthProvider, useAuth } from "@/plugs/auth";
import { WorkspaceHeaderSwitcher, WorkspaceProvider } from "@/plugs/workspaces";
import { Toast } from "@heroui/react";
import type { ReactNode } from "react";

function ShellWithContext({ children }: { children: ReactNode }) {
  const { user } = useAuth();

  const navItems: NavItem[] = user
    ? [
        { label: "Overview", href: "/" },
        { label: "Companies", href: "/companies" },
        { label: "Contacts", href: "/contacts" },
        { label: "Deals", href: "/deals" },
        { label: "Workspaces", href: "/workspaces" },
        { label: "Workspace settings", href: "/workspaces/settings" },
        { label: "Members", href: "/workspaces/members" },
        { label: "Audit log", href: "/workspaces/audit" },
        { label: "Analytics", href: "/analytics" },
        { label: "Account", href: "/account" },
      ]
    : [
        { label: "Overview", href: "/" },
        { label: "Sign in", href: "/login" },
        { label: "Create account", href: "/register" },
      ];

  return (
    <WorkspaceProvider isAuthenticated={Boolean(user)}>
      <AppShell
        navItems={navItems}
        headerActions={user ? <WorkspaceHeaderSwitcher /> : null}
      >
        {children}
      </AppShell>
    </WorkspaceProvider>
  );
}

export function Providers({ children }: { children: ReactNode }) {
  return (
    <ThemeProvider>
      <Toast.Provider placement="bottom end" />
      <AuthProvider>
        <ShellWithContext>{children}</ShellWithContext>
      </AuthProvider>
    </ThemeProvider>
  );
}
