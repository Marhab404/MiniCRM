# CRM-4 — Shared HeroUI Design System

## Scope and Dependencies

Establish the shared HeroUI and Tailwind CSS design system for MiniCRM on `CRM-4/shared-heroui-design-system`, preserving the **Core + Plug-and-Play Modules + Lightweight CQRS** architecture and strict dependency boundaries. Execution requires Project Owner approval and the existing `frontend/` toolchain (`@heroui/react`, `@heroui/styles`, `tailwindcss`, `vitest`, `playwright`).

CRM-4 is strictly scoped to:
- Centralized design tokens in `frontend/src/app/globals.css` (colors, typography, spacing, borders, shadows, light/dark modes).
- Theme management (`ThemeProvider`, `useTheme`, `ThemeSwitcher`) supporting `light`, `dark`, and `system` modes in `frontend/src/core/ui/theme.tsx`.
- Responsive application shell (`AppShell` with sidebar, header, navigation, mobile drawer, skip-to-content link) in `frontend/src/core/ui/shell.tsx`.
- Reusable UI patterns for loading/empty/error states (`states.tsx`) and page headers, forms, tables, confirmation dialogs, and toast notifications (`patterns.tsx`).
- App integration (`providers.tsx`, `layout.tsx`, `page.tsx`), unit/component/E2E tests, and updated [development.md](../../foundation/development.md).
- Excluded: unnecessary wrappers, additional UI libraries, database changes, authentication, and CRM business features.

## Deliverables

| Deliverable | Purpose |
| --- | --- |
| `frontend/src/app/globals.css` | Centralized Tailwind v4 `@theme` and `:root` / `.dark` design tokens. |
| `frontend/src/core/ui/theme.tsx` | `ThemeProvider`, `useTheme`, `ThemeSwitcher`, and pre-hydration script helper. |
| `frontend/src/core/ui/shell.tsx` | Responsive `AppShell` (sidebar, header, mobile drawer, navigation, skip link). |
| `frontend/src/core/ui/states.tsx` | `LoadingState`, `EmptyState`, and `ErrorState` patterns. |
| `frontend/src/core/ui/patterns.tsx` | `PageHeader`, `ConfirmDialog`, `DataTable`, and `FormField` patterns. |
| `frontend/src/core/ui/index.ts` | Public barrel export for `core/ui`. |
| `frontend/src/app/providers.tsx`, `layout.tsx`, `page.tsx` | Global `ThemeProvider`, `Toast.Provider`, `AppShell`, and `PageHeader` composition. |
| `frontend/src/core/tests/`, `app/tests/`, `tests/health.spec.ts` | Unit, component, responsive, theme, and `axe-core` accessibility tests. |
| `docs/foundation/development.md`, `board.md`, `CRM-4/` records | Updated dev guide and CRM-4 tracking records. |

## Change Inventory

```text
.
├── docs/
│   ├── foundation/
│   │   └── M  development.md
│   └── implementations/
│       ├── M  board.md
│       └── CRM-4/
│           └── A  plan.md, progress.md
└── frontend/
    ├── src/
    │   ├── app/
    │   │   ├── M  globals.css, layout.tsx, page.tsx, providers.tsx
    │   │   └── tests/
    │   │       └── M  page.test.tsx
    │   └── core/
    │       ├── ui/
    │       │   └── A  index.ts, patterns.tsx, shell.tsx, states.tsx, theme.tsx
    │       └── tests/
    │           └── A  patterns.test.tsx, shell.test.tsx, states.test.tsx, theme.test.tsx
    └── tests/
        └── M  health.spec.ts
```

## Execution and Acceptance

1. Create `CRM-4/shared-heroui-design-system` from `main`, establish `CRM-4/plan.md` and `CRM-4/progress.md`, and register `CRM-4` on `board.md` as `In Progress`.
2. Implement centralized tokens in `globals.css` and `frontend/src/core/ui/` (`theme.tsx`, `shell.tsx`, `states.tsx`, `patterns.tsx`, `index.ts`).
3. Wire `providers.tsx`, `layout.tsx`, and `page.tsx`, and add unit/component tests and Playwright + `axe-core` checks.
4. Verify with `pnpm lint`, `pnpm typecheck`, `pnpm audit --audit-level=high`, `pnpm test`, `pnpm build`, and `pnpm test:e2e` against PostgreSQL + Go backend, then tear down Docker cleanly (`down -v`).
5. Update `docs/foundation/development.md`, record closure in `CRM-4/progress.md`, update `board.md` to `Done`, commit and push with Conventional Commits, and stop for Owner review.
