# Core + Plug-and-Play Modules + Lightweight CQRS

## Overview

This specification defines MiniCRM's target architecture. See [development practices](development.md) for the current repository state.

### Production Architecture Specification — Next.js Frontend & Go Backend

- **Frontend Stack:** Next.js (App Router, Static Export / SPA Client-Only Mode), TypeScript, Zod
- **Backend Stack:** Go (Standard Library `net/http`, `context`, `log/slog`, `errors`, `database/sql` or `pgx` for PostgreSQL)
- **Transport & Contract:** REST API over HTTPS (`application/json`, RFC 9110, RFC 9457 Problem Details)
- **Architectural Pattern:** Core + Plug-and-Play Modules + Lightweight CQRS (Ports & Adapters)
- **Governing Principles:** [Agent instructions](../../AGENTS.md) for simplicity, surgical changes, and goal-driven execution, alongside KISS, DRY, YAGNI, Single Responsibility, Dependency Inversion, and explicit Dependency Injection.

### Global Configuration

One shared `.editorconfig` at the repository root defines consistent character encoding, line endings, indentation, final newlines, and trailing-whitespace handling across the frontend and backend. Language-specific settings must respect `gofmt`, and Markdown settings must preserve meaningful hard-break whitespace.

The configuration, tooling, and hosting requirements below describe the target setup. They do not imply that configuration files, installed tools, CI workflows, or deployed resources already exist.

## Architectural Vision & Core Paradigm

**Core + Plug-and-Play Modules + Lightweight CQRS** is a strict, minimal, low-overhead modular production architecture that decouples business features (`modules/`) from framework plumbing (`app/`), transport and persistence wiring (`plugs/`), and shared technical infrastructure (`core/`).

Every feature operates as a self-contained **Module**: it declares its own contracts, encapsulates its domain or presentation rules, and remains completely unaware of databases, HTTP transports, authentication mechanisms, sibling features, or the host application. **Core** provides shared, domain-agnostic technical capabilities. **Plugs** act as the dedicated integration and dependency-injection layer that connects Modules to Core and exposes them to **App**.

### Core Tenets

1. **Strict Stack Decoupling:** Next.js operates exclusively as a browser UI and client-routing layer. Go operates as the sole authoritative backend for input validation, authentication, authorization, business invariants, and persistence.
2. **Plug-and-Play Modularity:** A feature can be added, replaced, or completely removed by adding or deleting its `modules/{feature}` and `plugs/{feature}` directories and toggling a single registration entry in `app/`, leaving zero orphaned dependencies.
3. **Lightweight CQRS:** In accordance with Martin Fowler's canonical CQRS guidance and YAGNI, state-mutating operations (**Commands**) and data-retrieval operations (**Queries**) are segregated at the logical, contract, and execution-path level over a **single shared relational database**:
   - **Commands (Write Path):** Mutate application state, enforce authoritative domain invariants, may read current state to validate business rules, execute within ACID transactions, and return minimal confirmation or resulting identifiers.
   - **Queries (Read Path):** Never mutate state, remain strictly side-effect-free, bypass domain mutation overhead, and project data directly from persistence into tailored Read Models optimized for presentation.
   - **Excluded under YAGNI:** Distributed event buses, in-memory mediator buses, eventual consistency message brokers, event sourcing, or split physical read/write databases are excluded until justified by measured production load.
4. **Zero Speculative Abstractions:** Directories, interfaces, and infrastructure wrappers exist only when actively required by a concrete feature.

### The Four Architectural Layers

| Layer | Responsibility | Allowed Dependencies | Forbidden Dependencies |
| --- | --- | --- | --- |
| `app/` | Application bootstrap, global routing table, layout composition, and global middleware pipeline. | `plugs/` for feature composition, `core/` for shared application capabilities | Direct imports from `modules/`, direct database queries, and inline business logic. |
| `plugs/` | Dependency injection, transport adapters (HTTP handlers / API clients), and persistence adapters (repositories). | `modules/`, `core/` | Other `plugs/{other_feature}` packages (no cross-plug coupling). |
| `modules/` | Independent, reusable feature logic, CQRS operations, domain validation, narrow ports, and pure UI components. | Standard library / pure validation & UI primitives only | `app/`, `plugs/`, `core/`, or other `modules/{other_feature}`. |
| `core/` | Shared, feature-agnostic technical capabilities (HTTP client, database pool, security primitives, config, observability). | Standard library and approved foundational drivers | `app/`, `plugs/`, `modules/`. |

## System Topology & Dependency Direction

The Next.js frontend and Go backend follow the same dependency direction. The arrows show allowed imports between layers. `app/` composes features through `plugs/` and may use shared capabilities from `core/` directly.

```text
app/ ──────────► plugs/ ──────────► modules/
  │                 │
  │                 ▼
  └─────────────► core/
```

### Dependency Inversion & Cross-Module Rules

1. **`modules/` and `core/` are mutually isolated:** A module never imports `core/`, and `core/` never imports a module.
2. **`plugs/` owns all wiring:** `plugs/` imports both `modules/` and `core/`, fulfilling the narrow interfaces or callbacks required by `modules/` using concrete capabilities from `core/`.
3. **Zero cross-feature coupling:** Feature module `{A}` and feature plug `{A}` never import directly from feature `{B}`:
   - **Backend:** When a workflow spans multiple features, a module defines a narrow outbound port in its `ports.go`. Its plug (`plugs/{feature}/`) fulfills that port using an adapter that queries the required persistence store or invokes the capability injected at composition time, or composition occurs through a dedicated orchestration plug.
   - **Frontend:** `app/` routes compose views exported by `plugs/` and coordinate them through URL parameters or page-level props.

## Next.js Frontend Architecture (Strictly Client-Only)

### Execution Model & Hard Boundaries

Next.js operates **strictly as a frontend Single-Page Application (SPA) / Static Export (`output: 'export'`)**. It owns presentation, client-side routing, user interaction state, client-side schema validation (UX feedback), and browser-to-backend HTTP communication.

- **Strictly Excluded by Design:** Next.js Route Handlers (`app/**/route.ts`), Server Actions (`'use server'`), dynamic server-side runtime middleware, Backend-for-Frontend (BFF) proxy logic, server-side database drivers, and server-held secrets.
- **Authoritative Operations:** Delegated exclusively to the Go REST API over HTTPS.

### Optimized Frontend File Tree

Directory depth is minimized in accordance with KISS and YAGNI. Files reside at the shallowest logical level within their layer and are created only when required by a concrete feature.

```text
frontend/
├── src/
│   ├── app/                        # Route entry points, layouts, and page composition
│   │   ├── layout.tsx              # Root shell and global providers
│   │   ├── {route}/
│   │   │   └── page.tsx            # Route page composing wired feature plugs
│   │   └── tests/                  # App routing, layouts, and composition tests
│   │
│   ├── core/                       # Shared, feature-agnostic frontend capabilities
│   │   ├── config.ts               # Validated public environment configuration (NEXT_PUBLIC_*)
│   │   ├── http.ts                 # Centralized fetch wrapper, credentials, and error normalization
│   │   ├── errors.ts               # Standardized client error representation (RFC 9457 mapping)
│   │   └── tests/                  # Shared core capability tests
│   │
│   ├── plugs/                      # Feature-to-backend integration and UI wiring
│   │   └── {feature}/
│   │       ├── commands.ts         # HTTP write operations (POST / PUT / PATCH / DELETE)
│   │       ├── queries.ts          # HTTP read operations (GET with AbortSignal) & cache integration
│   │       ├── index.ts            # Wired feature components/hooks exported for app/ consumption
│   │       └── tests/              # Feature integration and wiring tests
│   │
│   └── modules/                    # Pure, reusable, host-independent feature UI packages
│       └── {feature}/
│           ├── components/         # Pure React Client Components receiving data/actions via props
│           ├── schema.ts           # Client-side Zod validation schemas for inputs and read models
│           ├── types.ts            # Feature DTOs, command inputs, query read models, and props
│           ├── index.ts            # Public barrel export (strictly encapsulates module internals)
│           └── tests/              # Feature component, schema, and unit tests
│
├── tests/                          # Application-wide and end-to-end tests
├── next.config.ts                  # Configured with output: 'export'
├── package.json
└── tsconfig.json
```

### Frontend Component Responsibilities

| Component | Definitive Responsibility |
| --- | --- |
| `src/app/` | Defines URL structure, layouts, and route guards. Pages compose wired feature views exported from `src/plugs/`. |
| `src/core/config.ts` | Reads and validates public build-time environment variables (`NEXT_PUBLIC_*`, such as the Go API base URL and timeouts) once at startup. Fails fast if required configuration is missing. |
| `src/core/http.ts` | Provides a single typed wrapper around the native Fetch API. Manages base URL resolution, `Content-Type: application/json`, request timeouts, `AbortSignal` forwarding, authentication credential attachment, and automatic parsing of non-2xx backend RFC 9457 Problem Details responses into structured client errors. |
| `src/core/errors.ts` | Defines the canonical application error structure so `plugs/` and UI components handle network, validation, authentication, and domain errors uniformly. |
| `src/plugs/{feature}/commands.ts` | Implements typed asynchronous functions that invoke `core/http.ts` for state-changing requests (`POST`, `PUT`, `PATCH`, `DELETE`). Validates outbound payloads with `modules/{feature}/schema.ts` before transmission and triggers cache invalidation upon completion. |
| `src/plugs/{feature}/queries.ts` | Implements typed asynchronous functions that invoke `core/http.ts` for idempotent `GET` requests with `AbortSignal` support. Parses responses into `modules/{feature}/types.ts` Read Models and manages request deduplication, loading states, and cache lifecycles. |
| `src/plugs/{feature}/index.ts` | Injects `commands.ts` and `queries.ts` into the pure UI components from `modules/{feature}`, exporting ready-to-render feature views for `src/app/`. |
| `src/modules/{feature}/` | Owns presentation logic, local UI state (loading, optimistic transitions, form state), client-side Zod schemas (`schema.ts`), and TypeScript contracts (`types.ts`). Components accept data and command/query callbacks strictly via props, remaining 100% portable and testable without network mocks. Exports only its public contract via `index.ts`. |

### Frontend Lightweight CQRS Flows

```text
WRITE PATH (Command Flow)                     READ PATH (Query Flow)
─────────────────────────                     ──────────────────────
[User Interaction in Module Component]        [Route Mount / Filter in App or Wired Plug]
                 │                                             │
                 ▼                                             ▼
[Module Zod Schema Validation (schema.ts)]    [Plug Query Function (queries.ts)]
                 │                                             │
                 ▼                                             ▼
[Injected Plug Command (commands.ts)]         [Core HTTP Client (GET + AbortSignal)]
                 │                                             │
                 ▼                                             ▼
[Core HTTP Client (POST/PUT/PATCH/DELETE)]    [Go Backend Query Endpoint]
                 │                                             │
                 ▼                                             ▼
[Go Backend Command Endpoint]                 [Read Model Passed via Props to Module UI]
                 │
                 ▼
[UI State Update & Query Cache Invalidation]
```

### Frontend Code Quality

| Category            | Recommended Tool   |
| ------------------- | ------------------ |
| Formatting          | Biome              |
| Linting             | Biome              |
| Import Organization | Biome              |
| Type Checking       | TypeScript (`tsc`) |
| Dependency Security | `pnpm audit`       |

### Frontend Testing

| Category              | Recommended Tool               |
| --------------------- | ------------------------------ |
| Unit Testing          | Vitest                         |
| Component Testing     | React Testing Library + Vitest |
| Integration Testing   | Vitest                         |
| End-to-End Testing    | Playwright                     |
| Accessibility Testing | axe-core + Playwright          |
| Code Coverage         | Vitest V8 Coverage             |

Place layer-specific tests in `src/app/tests/`, `src/core/tests/`, `src/modules/{feature}/tests/`, and `src/plugs/{feature}/tests/`. Keep application-wide end-to-end and accessibility tests in `frontend/tests/`.

Module tests exercise pure components, schemas, and presentation behavior with injected callbacks. Integration tests cover plug wiring and API interactions; end-to-end and accessibility tests exercise the static frontend with the corresponding Go backend.

### Frontend CI/CD

| Category              | Recommended Tool |
| --------------------- | ---------------- |
| CI Pipelines          | GitHub Actions   |
| Package Management    | pnpm             |
| Build Verification    | Next.js Build    |
| Preview Deployments   | Vercel           |
| Production Deployment | Vercel           |

GitHub Actions verifies code quality, types, dependency security, tests, and the Next.js static export build. Vercel hosts preview and production deployments using the [deployment specification](#vercel-full-stack-hosting).

## Go Backend Architecture (Authoritative API & Domain)

### Execution Model & Hard Boundaries

The Go backend is the **single authoritative system of record**. It enforces transport security, authentication, authorization, input and domain validation, CQRS execution, transactional integrity, and database persistence.

- **Standard Library First:** Uses Go's native `net/http` router (`http.ServeMux` method and wildcard pattern matching introduced in Go 1.22+), `context.Context` for request lifecycle management, `log/slog` for structured JSON logging, `errors`, and `database/sql` (or `pgx` for PostgreSQL) over heavy third-party web frameworks or ORMs.
- **Compiler-Enforced Encapsulation:** All application packages reside under `internal/`, preventing external module imports of internal implementation details in accordance with official Go module layout guidance.
- **On-Demand Infrastructure (YAGNI):** `internal/core/` includes only active foundational capabilities. Secondary infrastructure adapters (such as caching, object storage, or external third-party providers) are added to `internal/core/` only when a module declares a port requiring them.

### Optimized Backend File Tree

```text
backend/
├── cmd/
│   └── api/
│       └── main.go                 # Process entry point, dependency wiring, graceful shutdown
│
├── internal/
│   ├── app/                        # HTTP server composition and global middleware
│   │   ├── router.go               # Top-level ServeMux registration and route mounting
│   │   ├── middleware.go           # CORS, recovery, request logging, auth, rate limiting
│   │   └── tests/                  # Application routing and middleware tests
│   │
│   ├── core/                       # Shared technical capabilities (feature-agnostic)
│   │   ├── config.go               # Environment configuration loading and startup validation
│   │   ├── database.go             # Database connection pool, health check, and tx helpers
│   │   ├── security.go             # Token/session verification, password hashing, CORS/CSRF, RBAC
│   │   ├── observability.go        # Structured logging (log/slog) and request correlation IDs
│   │   ├── httpx.go                # Strict JSON decoding, RFC 9457 responses, context helpers
│   │   └── tests/                  # Shared core capability tests
│   │
│   ├── plugs/                      # Feature adapters and dependency wiring
│   │   └── {feature}/
│   │       ├── plug.go             # Feature composition root, DI wiring, and route mounting
│   │       ├── handler.go          # HTTP transport adapter (decode, invoke CQRS, encode response)
│   │       ├── repository.go       # SQL adapter implementing module WritePort and ReadPort
│   │       └── tests/              # Feature HTTP and persistence integration tests
│   │
│   └── modules/                    # Pure domain & CQRS business logic (zero internal imports)
│       └── {feature}/
│           ├── commands.go         # Command handlers, write business rules, state transitions
│           ├── queries.go          # Query handlers and side-effect-free read projections
│           ├── ports.go            # Consumer-defined ReadPort, WritePort, and external interfaces
│           ├── types.go            # Domain entities, Command/Query DTOs, deterministic validation
│           ├── errors.go           # Sentinel domain errors and validation failure definitions
│           └── tests/              # Feature domain and CQRS unit tests
│
├── tests/                          # Application-wide integration and API tests
├── go.mod
└── go.sum
```

### Backend Component Responsibilities

| Component | Definitive Responsibility |
| --- | --- |
| `cmd/api/main.go` | Loads `core.Config`, initializes `internal/core` resources (database pool, structured logger, security primitives), constructs feature plugs, mounts the router, starts `http.Server` with explicit timeouts, and coordinates graceful shutdown on `SIGINT`/`SIGTERM`. |
| `internal/app/` | Initializes the root `http.ServeMux`, composes the global middleware chain (`middleware.go`), and mounts each feature plug's routes (`router.go`) under versioned API prefixes (e.g., `/api/v1/`). |
| `internal/core/config.go` | Parses environment variables into an immutable configuration struct, validating all required secrets, timeouts, and allowed origins at startup. |
| `internal/core/database.go` | Manages the relational database connection pool, health checks, and context-bound transaction execution helpers. |
| `internal/core/security.go` | Provides cryptographic verification, session/JWT parsing, password hashing, CORS origin evaluation, CSRF verification, rate-limiting primitives, and principal extraction into `context.Context`. |
| `internal/core/observability.go` | Configures structured JSON logging via `log/slog`, panic recovery, and correlation/request ID attachment to request contexts. |
| `internal/core/httpx.go` | Centralizes strict JSON request decoding (`http.MaxBytesReader` body limits and `DisallowUnknownFields()`) and RFC 9457 Problem Details response serialization. |
| `internal/plugs/{feature}/plug.go` | Composition root for a single feature. Instantiates `Repository` (injecting `core.Database`), instantiates the module's Command and Query handlers (injecting the repository via `ports.go` interfaces), instantiates `Handler`, and binds routes to the `http.ServeMux`. |
| `internal/plugs/{feature}/handler.go` | Extracts path/query/body parameters and authenticated principal metadata from `r.Context()`, invokes the module's Command or Query function, and translates module domain errors into deterministic HTTP status codes and RFC 9457 JSON responses. |
| `internal/plugs/{feature}/repository.go` | Implements the `WritePort` and `ReadPort` interfaces declared by `internal/modules/{feature}/ports.go` using parameterized SQL statements executed with `context.Context`. |
| `internal/modules/{feature}/` | Pure Go domain package (`Accept interfaces, return structs`). `commands.go` validates inputs, verifies invariants via ports, and executes state mutations. `queries.go` validates filter/pagination parameters and retrieves read projections. `ports.go` defines narrow consumer-owned interfaces. `types.go` and `errors.go` define DTOs, entities, validation logic, and sentinel errors (`ErrNotFound`, `ErrConflict`, `ErrValidation`, `ErrForbidden`). |

### Backend Lightweight CQRS Flows

```text
WRITE PATH (Command Flow)                     READ PATH (Query Flow)
─────────────────────────                     ──────────────────────
[HTTP POST / PUT / PATCH / DELETE]            [HTTP GET]
                 │                                             │
                 ▼                                             ▼
[Global Middleware: CORS → Rate Limit →       [Global Middleware: CORS → Rate Limit →
 Auth → CSRF → Timeout]                        Auth → Timeout]
                 │                                             │
                 ▼                                             ▼
[Plug Handler (handler.go):                   [Plug Handler (handler.go):
 Decode JSON & Extract Auth Principal]         Parse Query Params & Extract Principal]
                 │                                             │
                 ▼                                             ▼
[Module Command (commands.go):                [Module Query (queries.go):
 1. Structural & Domain Input Validation       1. Validate Filter & Pagination Params
 2. Authorization & Invariant Check            2. Request Projection via ReadPort]
 3. Mutate State via WritePort]                                │
                 │                                             ▼
                 ▼                            [Plug Repository (repository.go):
[Plug Repository (repository.go):              Optimized Parameterized Read SQL]
 Parameterized SQL in ACID Transaction]                        │
                 │                                             ▼
                 ▼                            [Single Relational Database]
[Single Relational Database]                                   │
                 │                                             ▼
                 ▼                            [Tailored Read Model DTO → HTTP 200 JSON]
[HTTP 200 / 201 / 204 Response]
```

### Backend Code Quality

| Category               | Recommended Tool |
| ---------------------- | ---------------- |
| Formatting             | `gofmt`          |
| Static Analysis        | `go vet`         |
| Dependency Integrity   | `go mod verify`  |
| Vulnerability Scanning | `govulncheck`    |

### Backend Testing

| Category | Recommended Tool |
| --- | --- |
| Unit Testing | Go `testing` |
| HTTP Integration Testing | `net/http/httptest` |
| PostgreSQL Integration Testing | Go `testing` + Vercel Marketplace Neon test branch |
| Redis Integration Testing | Go `testing` + Vercel Marketplace Upstash Redis test database |
| Blob Integration Testing | Go `testing` + Vercel Blob test store |
| Race Detection | Go Race Detector |
| Code Coverage | Go Coverage |
| Benchmark Testing | Go `testing.B` |
| API Load Testing | k6 |

Place layer-specific tests in `internal/app/tests/`, `internal/core/tests/`, `internal/modules/{feature}/tests/`, and `internal/plugs/{feature}/tests/`. Keep application-wide integration and API tests in `backend/tests/`.

Module unit tests remain isolated from hosted services through their existing ports. Integration tests verify the relevant persistence and infrastructure boundaries against dedicated test resources, separate from production. Isolate test fixtures and clean them up after each run; perform load testing against an authorized test environment.

### Backend CI/CD

| Category | Recommended Tool |
| --- | --- |
| CI Pipelines | GitHub Actions |
| Build Verification | `go build` |
| Integration Environment | Vercel Marketplace Neon + Upstash Redis + Vercel Blob test resources |
| Preview Deployments | Vercel |
| Production Deployment | Vercel |

GitHub Actions performs code-quality and dependency checks, applicable tests, race detection, coverage collection, and Go build verification. Benchmarks and API load tests use the specified tools where relevant to the implementation. Test credentials remain in the CI environment, separate from production credentials. Vercel deploys the standalone server as specified in [Vercel Full-Stack Hosting](#vercel-full-stack-hosting).

## End-to-End Full-Stack Communication & Contracts

The arrows below show runtime calls and data flow. The allowed imports are defined in [dependency direction](#system-topology--dependency-direction).

```text
┌─────────────────────────────────────────────────────────────────────────┐
│                    NEXT.JS FRONTEND (BROWSER ONLY)                      │
│                                                                         │
│  ┌──────────────────┐    ┌──────────────────┐    ┌───────────────────┐  │
│  │  modules/{feat}  │◄──►│   plugs/{feat}   │───►│   core/http.ts    │  │
│  │  (UI + Schema)   │    │ (Commands/Queries│    │ (Fetch + Error Map│  │
│  └──────────────────┘    └──────────────────┘    └─────────┬─────────┘  │
└────────────────────────────────────────────────────────────┼────────────┘
                                                             │
                                      HTTPS / REST JSON      │
                                      (RFC 9457 Errors)      │
                                                             ▼
┌─────────────────────────────────────────────────────────────────────────┐
│                     GO BACKEND (AUTHORITATIVE API)                      │
│                                                                         │
│  ┌──────────────────┐    ┌──────────────────┐    ┌───────────────────┐  │
│  │  app/middleware  │───►│   plugs/{feat}   │───►│   modules/{feat}  │  │
│  │   & app/router   │    │   (handler.go)   │    │(commands/queries) │  │
│  └──────────────────┘    └──────────────────┘    └─────────┬─────────┘  │
│                                                            │            │
│                                                  WritePort / ReadPort   │
│                                                            ▼            │
│                          ┌──────────────────┐    ┌───────────────────┐  │
│                          │  core/database   │◄───│   plugs/{feat}    │  │
│                          │ (Single DB Pool) │    │  (repository.go)  │  │
│                          └──────────────────┘    └───────────────────┘  │
└─────────────────────────────────────────────────────────────────────────┘
```

### Contract Standards

1. **HTTP Method Alignment:**
   - **Commands:** Mapped strictly to `POST` (creation or action execution), `PUT`/`PATCH` (state modification), and `DELETE` (removal).
   - **Queries:** Mapped strictly to idempotent `GET` requests using URL path parameters and query strings for filtering, sorting, and cursor/offset pagination.
2. **Zero-Leakage Error Contract (RFC 9457 Problem Details):**
   - Modules return strongly typed sentinel or validation errors (`ErrNotFound`, `ErrConflict`, `ErrValidation`, `ErrForbidden`).
   - Plug handlers translate module errors into deterministic HTTP status codes (`400`, `401`, `403`, `404`, `409`, `422`, `429`, `500`) using an RFC 9457 JSON structure (`type`, `title`, `status`, `detail`, and field-level `errors`).
   - Unexpected database or runtime failures are logged with full diagnostic context and a correlation request ID via `core/observability.go` (`log/slog`) and return a generic `500 Internal Server Error` payload—never exposing stack traces or raw SQL errors to the client.
3. **Context & Cancellation Propagation:**
   - Frontend plugs pass `AbortSignal` to `core/http.ts` to cancel stale in-flight queries on route change or component unmount.
   - Go handlers propagate `r.Context()` through module commands and queries into repository SQL calls so client disconnects or server timeouts immediately abort active database operations.

## Defense-in-Depth Security Architecture

Because Next.js runs entirely in the user's browser, the **frontend is an untrusted environment**. All security boundaries are enforced in the Go backend in compliance with OWASP API and REST Security standards.

| Security Domain | Production Enforcement Standard |
| --- | --- |
| **Transport & Security Headers** | Mandate HTTPS (`Strict-Transport-Security`) for all production traffic. Enforce `X-Content-Type-Options: nosniff`, `Content-Security-Policy: frame-ancestors 'none'`, and explicit `Content-Type: application/json; charset=utf-8` on responses. |
| **CORS Policy** | Configure `internal/app/middleware.go` with an explicit allowlist of approved frontend origins from `core/config.go`. Never combine wildcard origins (`*`) with `Access-Control-Allow-Credentials: true`. |
| **Authentication & Credentials** | Issue and validate session tokens or JWTs exclusively in Go. Use `HttpOnly`, `Secure`, `SameSite=Strict` (or `Lax`) cookies, or short-lived access tokens held strictly in browser memory. Never store sensitive long-lived tokens or secrets in `localStorage` or `sessionStorage`. For JWTs, explicitly pin the cryptographic algorithm in `core/security.go` and validate `iss`, `aud`, and `exp` claims on every request. |
| **CSRF Protection** | For cookie-authenticated state-changing requests (`POST`, `PUT`, `PATCH`, `DELETE`), enforce Cross-Site Request Forgery checks in Go middleware using Go 1.25+ `http.CrossOriginProtection`, Fetch Metadata headers (`Sec-Fetch-Site`), strict `Origin` header validation, or cryptographic anti-CSRF tokens. |
| **Authorization (RBAC & Ownership)** | Enforce coarse route authentication in `internal/app/middleware.go` and inject the verified principal into `context.Context`. Enforce fine-grained resource ownership, role permissions, and finite state-machine transition rules inside `internal/modules/{feature}/` on every mutation to prevent Broken Object Level Authorization (BOLA/IDOR) and out-of-order workflow execution. |
| **Tenant Isolation** | Go enforces access and data isolation between tenants within the shared application. Apply the tenant boundary to both reads and writes. |
| **Dual-Boundary Input Validation** | Validate inputs via Zod in `frontend/src/modules/{feature}/schema.ts` for immediate UX feedback and response integrity. Enforce authoritative validation in Go: limit body sizes via `http.MaxBytesReader`, reject unknown JSON fields via `DisallowUnknownFields()`, and execute structural and domain validation inside `backend/internal/modules/{feature}/`. |
| **SQL Injection & Server Timeouts** | Execute all SQL queries in `repository.go` using parameterized statements (`$1`, `$2` or `?`). Configure explicit `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, and `IdleTimeout` on `http.Server` in `cmd/api/main.go`. |

## Modularity, Practical Scalability & Verification Governance

### Organic Module Granularity (Anti-Bloat Rule)

Module directory trees represent **maximum bounds, not mandatory boilerplate**:

- **Start minimal:** A read-only feature (such as a health dashboard or static catalog) omits `commands.go`, `commands.ts`, and `WritePort` entirely. A simple module may co-locate types and errors inside `commands.go` and `queries.go` until shared domain rules justify extracting `types.go` or `errors.go`.
- **Complex features:** A domain module with intricate business rules may split `commands.go` into focused files within the same `modules/{feature}/` package, provided no sub-packages or circular dependencies are introduced.
- **No speculative abstractions:** Do not create empty files, pass-through service layers, generic base repositories, or interface abstractions without an external dependency boundary.

### Practical Scalability Path

This architecture scales from a single developer to high-throughput production workloads without structural rewrites:

1. **Phase 1 — Single Binary & Single Database (Default):** Commands and Queries execute against the same relational database pool. Queries leverage targeted SQL projections and indexes rather than loading heavyweight domain graphs. Both the static Next.js export (served via CDN) and the compiled Go binary (stateless process) scale horizontally behind standard load balancers.
2. **Phase 2 — Read Replica Offloading:** Because `ReadPort` and `WritePort` are already segregated in `modules/{feature}/ports.go`, `plugs/{feature}/repository.go` can route `ReadPort` queries to a read-replica connection pool and `WritePort` commands to the primary pool with **zero changes to `modules/`**.
3. **Phase 3 — Targeted Caching or Materialized Views:** High-traffic read paths can wrap `ReadPort` inside `plugs/{feature}/` with a cache decorator or query a database materialized view without altering module domain logic or frontend contracts.

### Goal-Driven Verification Strategy & Implementation Sequence

Testing mirrors the dependency graph to maximize speed and isolation:

- **Backend Module Unit Tests (`internal/modules/{feature}/tests/*_test.go`):** Use Go `testing` to test Commands, Queries, and validation rules in complete isolation using in-memory test doubles implementing `ports.go`. Zero database, network, or HTTP mocks required.
- **Frontend Module Unit Tests (`src/modules/{feature}/tests/`):** Use Vitest and React Testing Library to test pure UI components and Zod schemas in isolation by passing mock command/query callbacks via props.
- **Plug Integration Tests (`plugs/{feature}/tests/`):** Verify parameterized SQL queries in `repository.go` against a dedicated Neon test branch and verify HTTP serialization and status code mapping in `handler.go` using `net/http/httptest`. Use the [backend test resources](#backend-testing) for applicable Redis and Blob integrations; use Vitest for frontend plug integration tests.

Playwright verifies end-to-end Command and Query flows across paired frontend and backend deployments, with axe-core for accessibility checks. Coverage, race detection, benchmarks, and load testing follow the stack-specific testing sections without changing the dependency boundaries above.

Every implementation phase must conclude with an explicit verification gate (`AGENTS.md` Goal-Driven Execution):

| Step | Next.js Frontend Action | Go Backend Action | Verification Gate |
| --- | --- | --- | --- |
| **1. Core Foundation** | Configure `next.config.ts` (`output: 'export'`), `core/config.ts`, `core/errors.ts`, and `core/http.ts`. | Initialize `cmd/api/main.go`, `core/config.go`, `core/database.go`, `core/security.go`, `core/observability.go`, `core/httpx.go`, and `app/` middleware/router. | Frontend builds static export cleanly; Go server boots, passes health check, and enforces CORS and server timeouts. |
| **2. Feature Module** | Define `modules/{feature}/types.ts`, `schema.ts`, and pure `components/` accepting props. | Define `modules/{feature}/ports.go`, `types.go`, `errors.go`, `commands.go`, and `queries.go`. | Module unit tests pass in complete isolation without database, network, or HTTP setup. |
| **3. Feature Plug** | Implement `plugs/{feature}/commands.ts`, `queries.ts`, and wired component exports in `index.ts`. | Implement `plugs/{feature}/repository.go`, `handler.go`, and `plug.go` dependency wiring. | Integration tests verify SQL repository adapters and HTTP handler status/error mappings. |
| **4. App Composition** | Mount the wired plug export inside `app/{route}/page.tsx`. | Register the feature plug routes in `internal/app/router.go`. | End-to-end Command and Query flows succeed across browser and Go API with RFC 9457 error handling verified. |

## Non-Negotiable Architectural Rules Checklist

- [ ] **Strict Frontend Boundary:** Next.js contains zero Route Handlers (`route.ts`), Server Actions (`'use server'`), BFF proxies, database clients, or private credentials.
- [ ] **Strict Backend Authority:** Go validates, authenticates, and authorizes every incoming request independently of frontend checks.
- [ ] **Module Isolation:** Neither `frontend/src/modules/` nor `backend/internal/modules/` imports from `core/`, `plugs/`, `app/`, or sibling modules.
- [ ] **Core Isolation:** Neither `frontend/src/core/` nor `backend/internal/core/` imports from `modules/`, `plugs/`, or `app/`.
- [ ] **Plug Mediation:** All communication between `modules/` and `core/` is wired exclusively inside `plugs/`, and no plug imports another feature's plug.
- [ ] **Feature Composition:** Frontend routes import wired feature views from `plugs/`.
- [ ] **CQRS Purity:** Commands enforce invariants and mutate state within transactions without returning unvalidated raw database models; Queries never mutate state or trigger side effects.
- [ ] **Single Database Default:** Commands and Queries share one relational database unless measured production load proves a separate read store is necessary.
- [ ] **Surgical Simplicity (`AGENTS.md`):** Every file, interface, and dependency traces directly to a concrete requirement.

## Vercel Full-Stack Hosting

### Hosting Topology

Deploy the specified `frontend/` and `backend/` directories as **two Vercel projects** connected to the same repository, with their respective directories configured as project roots. Each project has its own preview and production deployment settings, following [Vercel's monorepo guidance](https://vercel.com/docs/monorepos).

| Category             | Approach                               |
| -------------------- | -------------------------------------- |
| Frontend Hosting     | Vercel — Next.js Static SPA            |
| Backend Hosting      | Vercel — Standalone Go HTTP Server     |
| Backend Runtime      | Vercel Go Support + Fluid Compute      |
| Communication        | HTTPS / REST JSON                      |
| Database             | Neon PostgreSQL via Vercel Marketplace |
| Cache                | Upstash Redis via Vercel Marketplace   |
| Object Storage       | Vercel Blob                            |
| CI/CD                | GitHub Actions + Vercel                |
| Preview & Production | Vercel Deployments                     |
| Monitoring           | Vercel Logs & Observability            |

The Next.js project retains `output: 'export'` and browser-only execution. Its public API base URL is configured at build time for the corresponding backend environment. Pair frontend and backend preview deployments from the same candidate, and configure the Go backend's explicit CORS allowlist for the associated frontend origins. Preserve the established authentication, cookie or token, and CSRF policies when configuring production and preview domains.

### Standalone Go Runtime Requirements

Compatibility was checked against [Vercel's official Go runtime documentation](https://vercel.com/docs/functions/runtimes/go) on 2026-11-16. The runtime is currently **Beta** and supports standard `net/http` servers, including the specified `cmd/api/main.go` entrypoint.

| Deployment Requirement | MiniCRM Configuration |
| --- | --- |
| Framework preset | Set the backend project's framework preset to `go` |
| Module root | Keep `go.mod` at the backend project root (`backend/`) and commit `go.sum` when present |
| Entrypoint | Retain `backend/cmd/api/main.go`; no entrypoint relocation is required |
| Toolchain | Declare the compatible Go version in `go.mod`; Vercel uses a `toolchain` directive in preference to the `go` directive when present |
| Listener | Configure the standalone HTTP server to listen on the platform-provided `PORT` |

Vercel's [standalone Go backend support](https://vercel.com/changelog/zero-configuration-go-backend-support) uses Fluid Compute without requiring conversion to `/api` function handlers or additional application adapters. Preserve `http.Server`, `http.ServeMux`, dependency wiring, explicit timeouts, and graceful shutdown. Deployment configuration must respect the platform's applicable execution limits without altering application-layer responsibilities.

### Managed Services and Environment Isolation

Neon PostgreSQL provides the shared relational database for Commands and Queries within each environment. Upstash Redis and Vercel Blob provide the selected cache and object-storage services through the existing infrastructure boundaries, introduced only when a concrete feature requires them. Provider selection does not change module isolation, port ownership, or dependency direction.

Use a Neon test branch, an Upstash Redis test database, and a Vercel Blob test store for the corresponding integration tests. Keep development, preview/test, and production credentials and data isolated. Backend service credentials remain private; frontend public configuration contains no database, cache, or storage secrets. Tests clean up their fixtures and must not mutate production resources.

### CI/CD and Observability Responsibilities

GitHub Actions owns quality, security, testing, coverage, and build verification. Vercel owns hosting and preview/production deployment of both projects. Coordinate the two projects' candidate references, environment configuration, and deployment URLs before running full-stack preview checks or integrating a production release.

Record verification and deployment results against the relevant candidate. Workflow triggers, tool versions, coverage thresholds, and performance budgets are defined when operational tooling is implemented; this specification does not assume they already exist. Platform documentation confirms deployment compatibility, while actual builds, tests, and deployment checks remain required once application code is available.

Use Vercel Logs & Observability for deployment and runtime monitoring. Preserve the backend's structured `log/slog` output and request correlation IDs; observability does not introduce business logic or new dependencies into feature modules.

## Official Documentation & Authoritative References

### Next.js & Frontend Standards

1. **Next.js Official Documentation — Single-Page Applications (SPAs):** [https://nextjs.org/docs/app/guides/single-page-applications](https://nextjs.org/docs/app/guides/single-page-applications)
2. **Next.js Official Documentation — Static Exports (`output: 'export'`):** [https://nextjs.org/docs/app/guides/static-exports](https://nextjs.org/docs/app/guides/static-exports)
3. **Next.js Official Documentation — Project Structure & Colocation:** [https://nextjs.org/docs/app/getting-started/project-structure](https://nextjs.org/docs/app/getting-started/project-structure)
4. **Zod Official Documentation — Schema Validation & Type Inference:** [https://zod.dev/](https://zod.dev/)

### Go Backend Standards

5. **Go Official Documentation — Organizing a Go Module (`cmd/`, `internal/`, Flat Packages):** [https://go.dev/doc/modules/layout](https://go.dev/doc/modules/layout)
6. **Go Official Documentation — Effective Go:** [https://go.dev/doc/effective_go](https://go.dev/doc/effective_go)
7. **Go Official Wiki — Code Review Comments (Interfaces & Package Design):** [https://go.dev/wiki/CodeReviewComments](https://go.dev/wiki/CodeReviewComments)
8. **Go Standard Library `net/http` & Routing Enhancements (`http.ServeMux`):** [https://pkg.go.dev/net/http](https://pkg.go.dev/net/http) | [https://go.dev/blog/routing-enhancements](https://go.dev/blog/routing-enhancements)
9. **Go Official Blog — Structured Logging with `slog` (`log/slog`):** [https://go.dev/blog/slog](https://go.dev/blog/slog)

### Architectural Patterns & API / Security Specifications

10. **Martin Fowler — CQRS (Command Query Responsibility Segregation):** [https://martinfowler.com/bliki/CQRS.html](https://martinfowler.com/bliki/CQRS.html)
11. **Alistair Cockburn — Hexagonal Architecture (Ports and Adapters):** [https://alistair.cockburn.us/hexagonal-architecture](https://alistair.cockburn.us/hexagonal-architecture)
12. **IETF RFC 9110 (HTTP Semantics) & RFC 9457 (Problem Details for HTTP APIs):** [https://www.rfc-editor.org/rfc/rfc9457.html](https://www.rfc-editor.org/rfc/rfc9457.html)
13. **OWASP API Security Top 10:** [https://owasp.org/API-Security/](https://owasp.org/API-Security/)
14. **OWASP REST Security Cheat Sheet:** [https://cheatsheetseries.owasp.org/cheatsheets/REST_Security_Cheat_Sheet.html](https://cheatsheetseries.owasp.org/cheatsheets/REST_Security_Cheat_Sheet.html)
15. **OWASP Cross-Site Request Forgery (CSRF) Prevention Cheat Sheet:** [https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html)
16. **OWASP HTML5 Security & Token Storage Cheat Sheet:** [https://cheatsheetseries.owasp.org/cheatsheets/HTML5_Security_Cheat_Sheet.html](https://cheatsheetseries.owasp.org/cheatsheets/HTML5_Security_Cheat_Sheet.html)

### Vercel Hosting, Managed Services & CI/CD

17. **Vercel Go Runtime — Server Deployment, Entrypoints, and Toolchains:** [Go runtime documentation](https://vercel.com/docs/functions/runtimes/go)
18. **Vercel Go Backends — Standalone Servers and Fluid Compute:** [Go backend support](https://vercel.com/changelog/zero-configuration-go-backend-support)
19. **Vercel Monorepos — Separate Project Roots:** [Monorepo deployment guidance](https://vercel.com/docs/monorepos)
20. **Vercel Marketplace — PostgreSQL and Redis:** [Postgres integrations](https://vercel.com/docs/postgres) | [Redis integrations](https://vercel.com/docs/redis)
21. **Vercel Blob — Object Storage:** [Blob documentation](https://vercel.com/docs/vercel-blob)
22. **Vercel and GitHub — Deployment Integration:** [GitHub integration and Actions](https://vercel.com/docs/git/vercel-for-github)
23. **Vercel Monitoring:** [Logs](https://vercel.com/docs/logs) | [Observability](https://vercel.com/docs/observability)

### Global Configuration & Frontend Tooling

24. **EditorConfig — Configuration Specification:** [https://spec.editorconfig.org/](https://spec.editorconfig.org/)
25. **Biome — Formatting, Linting & Import Organization:** [https://biomejs.dev/installation/quick-start/](https://biomejs.dev/installation/quick-start/)
26. **TypeScript — `tsc` Compiler Options:** [https://www.typescriptlang.org/docs/handbook/compiler-options.html](https://www.typescriptlang.org/docs/handbook/compiler-options.html)
27. **pnpm — Package Management & Dependency Auditing:** [pnpm documentation](https://pnpm.io/) | [`pnpm audit`](https://pnpm.io/cli/audit)
28. **Next.js — Build and CLI Commands:** [https://nextjs.org/docs/app/api-reference/cli/next](https://nextjs.org/docs/app/api-reference/cli/next)

### Frontend Testing & Accessibility

29. **Vitest — Unit and Integration Testing:** [https://vitest.dev/guide/](https://vitest.dev/guide/)
30. **React Testing Library — Component Testing:** [https://testing-library.com/docs/react-testing-library/intro/](https://testing-library.com/docs/react-testing-library/intro/)
31. **Playwright — End-to-End Testing:** [https://playwright.dev/docs/intro](https://playwright.dev/docs/intro)
32. **axe-core & Playwright — Accessibility Testing:** [Playwright accessibility testing](https://playwright.dev/docs/accessibility-testing) | [axe-core documentation](https://github.com/dequelabs/axe-core)
33. **Vitest — V8 Code Coverage:** [https://vitest.dev/guide/coverage](https://vitest.dev/guide/coverage)

### Go Code Quality, Testing & Toolchain

34. **Go — `gofmt` Formatting:** [https://pkg.go.dev/cmd/gofmt](https://pkg.go.dev/cmd/gofmt)
35. **Go — `go vet` Static Analysis:** [https://pkg.go.dev/cmd/vet](https://pkg.go.dev/cmd/vet)
36. **Go — `go mod verify` Dependency Integrity:** [Go command documentation](https://pkg.go.dev/cmd/go#hdr-Verify_dependencies)
37. **Go — `govulncheck` Vulnerability Scanning:** [https://go.dev/doc/tutorial/govulncheck](https://go.dev/doc/tutorial/govulncheck)
38. **Go — Unit Tests and Benchmarks (`testing`, `testing.B`):** [https://pkg.go.dev/testing](https://pkg.go.dev/testing)
39. **Go — HTTP Integration Tests (`net/http/httptest`):** [https://pkg.go.dev/net/http/httptest](https://pkg.go.dev/net/http/httptest)
40. **Go — Race Detector:** [https://go.dev/doc/articles/race_detector](https://go.dev/doc/articles/race_detector)
41. **Go — Code Coverage:** [https://go.dev/blog/cover](https://go.dev/blog/cover)
42. **Go — Module Files and Toolchain Directives:** [https://go.dev/ref/mod](https://go.dev/ref/mod)
43. **Go — Build and Test Commands:** [https://pkg.go.dev/cmd/go](https://pkg.go.dev/cmd/go)
44. **Go — PostgreSQL Driver (`pgx`):** [https://pkg.go.dev/github.com/jackc/pgx/v5](https://pkg.go.dev/github.com/jackc/pgx/v5)
45. **Go — Core Standard Library:** [`context`](https://pkg.go.dev/context) | [`errors`](https://pkg.go.dev/errors) | [`database/sql`](https://pkg.go.dev/database/sql)
46. **Grafana k6 — API Load Testing:** [https://grafana.com/docs/k6/latest/](https://grafana.com/docs/k6/latest/)

### CI/CD, Managed Services & HTTP Standards

47. **GitHub Actions — CI/CD Workflows:** [https://docs.github.com/en/actions](https://docs.github.com/en/actions)
48. **Neon PostgreSQL — Database Branching and Test Environments:** [https://neon.com/docs/introduction/branching](https://neon.com/docs/introduction/branching)
49. **Upstash Redis — Managed Redis Documentation:** [https://upstash.com/docs/redis/overall/getstarted](https://upstash.com/docs/redis/overall/getstarted)
50. **IETF RFC 9110 — HTTP Semantics:** [https://www.rfc-editor.org/rfc/rfc9110.html](https://www.rfc-editor.org/rfc/rfc9110.html)
