"use client";

import { Drawer } from "@heroui/react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import type { ReactNode } from "react";
import { ThemeSwitcher } from "./theme";

export interface NavItem {
  label: string;
  href: string;
}

export const DEFAULT_NAV_ITEMS: ReadonlyArray<NavItem> = [
  { label: "Overview", href: "/" },
];

export interface AppShellProps {
  children: ReactNode;
  navItems?: ReadonlyArray<NavItem>;
  brandName?: string;
  headerActions?: ReactNode;
}

function SidebarNav({
  items,
  pathname,
  onNavigate,
}: {
  items: ReadonlyArray<NavItem>;
  pathname: string;
  onNavigate?: () => void;
}) {
  return (
    <nav aria-label="Primary navigation" className="flex flex-col gap-1 p-3">
      {items.map((item) => {
        const isActive =
          item.href === "/" ? pathname === "/" : pathname.startsWith(item.href);
        return (
          <Link
            key={item.href}
            href={item.href}
            aria-current={isActive ? "page" : undefined}
            onClick={onNavigate}
            className={`rounded-[var(--crm-radius-md)] px-3 py-2 text-sm font-medium transition-colors ${
              isActive
                ? "bg-[var(--crm-accent)] text-[var(--crm-accent-ink)]"
                : "text-[var(--crm-ink-muted)] hover:bg-[var(--crm-surface-subtle)] hover:text-[var(--crm-ink)]"
            }`}
          >
            {item.label}
          </Link>
        );
      })}
    </nav>
  );
}

export function AppShell({
  children,
  navItems = DEFAULT_NAV_ITEMS,
  brandName = "MiniCRM",
  headerActions,
}: AppShellProps) {
  const pathname = usePathname() ?? "/";

  return (
    <div className="min-h-screen bg-[var(--crm-bg)] text-[var(--crm-ink)]">
      <a
        href="#main-content"
        className="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-50 focus:rounded-[var(--crm-radius-md)] focus:bg-[var(--crm-accent)] focus:px-3 focus:py-2 focus:text-sm focus:font-medium focus:text-[var(--crm-accent-ink)]"
      >
        Skip to content
      </a>

      <div className="flex min-h-screen">
        <aside className="hidden w-60 shrink-0 border-r border-[var(--crm-border)] bg-[var(--crm-surface)] md:flex md:flex-col">
          <div className="flex h-14 items-center border-b border-[var(--crm-border)] px-4">
            <Link
              href="/"
              className="text-base font-bold tracking-tight text-[var(--crm-ink)]"
            >
              {brandName}
            </Link>
          </div>
          <SidebarNav items={navItems} pathname={pathname} />
        </aside>

        <div className="flex min-w-0 flex-1 flex-col">
          <header className="flex h-14 items-center justify-between gap-4 border-b border-[var(--crm-border)] bg-[var(--crm-surface)] px-4 sm:px-6">
            <div className="flex items-center gap-3">
              <Drawer>
                <Drawer.Trigger
                  aria-label="Open navigation menu"
                  className="button button--sm button--secondary md:hidden"
                >
                  Menu
                </Drawer.Trigger>
                <Drawer.Backdrop>
                  <Drawer.Content placement="left">
                    <Drawer.Dialog>
                      <Drawer.Header>
                        <Drawer.Heading>{brandName}</Drawer.Heading>
                        <Drawer.CloseTrigger />
                      </Drawer.Header>
                      <Drawer.Body className="p-0">
                        <SidebarNav items={navItems} pathname={pathname} />
                      </Drawer.Body>
                    </Drawer.Dialog>
                  </Drawer.Content>
                </Drawer.Backdrop>
              </Drawer>
              <span className="text-sm font-semibold text-[var(--crm-ink)] md:hidden">
                {brandName}
              </span>
            </div>
            <div className="flex items-center gap-3">
              {headerActions}
              <ThemeSwitcher />
            </div>
          </header>

          <main
            id="main-content"
            className="mx-auto w-full max-w-6xl flex-1 space-y-6 px-4 py-6 sm:px-6"
          >
            {children}
          </main>
        </div>
      </div>
    </div>
  );
}
