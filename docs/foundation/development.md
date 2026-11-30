# Development

## Current Checkout

CRM-0 establishes the project documentation. Git and a Markdown viewer are sufficient to review this checkout. The frontend, backend, and CI workflows are planned for subsequent implementations.

## Reviewing a Documentation Change

Start with the approved plan linked from the [implementation board](../implementations/board.md). From the repository root, use the check that matches the state of the change.

| Change state | Command | What to review |
| --- | --- | --- |
| Working tree | `git status --short` | New, edited, and staged paths against the plan’s inventory. |
| Unstaged edits | `git diff --check` | Whitespace errors in tracked edits. |
| Staged files | `git diff --cached --check` | Whitespace errors in the proposed commit, including newly staged files. |
| Committed branch | `git diff --check origin/main...HEAD` | Whitespace errors across the full branch change. |

Preview the changed pages. Follow each relative link from its containing file, including links to headings. Check that the board leads to the correct plan and progress record, and record the checks performed for the candidate commit.

## Planned Environment and Configuration

The target frontend is a static Next.js and TypeScript browser application. Its build receives public settings such as the Go API base URL. The Go backend owns private configuration and service credentials. Separate development, preview/test, and production resources when configuring Neon PostgreSQL, Upstash Redis, and Vercel Blob. The architecture specifies the [shared editor settings](architecture.md#global-configuration) and [environment isolation](architecture.md#managed-services-and-environment-isolation).

## Engineering Standards

Use these sections when an implementation introduces the relevant application code or tooling.

| Topic | Frontend | Backend |
| --- | --- | --- |
| Coding standards and quality checks | [Frontend code quality](architecture.md#frontend-code-quality) | [Backend code quality](architecture.md#backend-code-quality) |
| Test tools and placement | [Frontend testing](architecture.md#frontend-testing) | [Backend testing](architecture.md#backend-testing) |
| Build and delivery workflow | [Frontend CI/CD](architecture.md#frontend-cicd) | [Backend CI/CD](architecture.md#backend-cicd) |
