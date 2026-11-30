# CRM-0 — Project Documentation Setup

## Scope and Dependencies

Initialize `main` if the repository is empty and deliver the project documentation on `CRM-0/project-documentation-setup`. Execution requires Project Owner approval, write access to the project repository, and the existing agent instructions and architecture specification. The [progress record](progress.md) holds the approval and execution evidence.

## Documentation Requirements

| Document | Deliverable |
| --- | --- |
| `README.md` | Introduce MiniCRM, its mission, vision, six objectives, and documentation entry points. |
| `GUIDE.md` | Provide a reading order and relative links to all project documents, including both CRM-0 records. |
| `AGENTS.md` | Add one link directing agents to the implementation rules before starting a task. Preserve the existing guidance. |
| `architecture.md` | Preserve the existing target specification, changing only project-specific references, including its tooling, testing, and CI/CD guidance. |
| `development.md` | Describe the current checkout, contributor checks, and planned development environment and configuration. Link to the detailed engineering standards. |
| `production.md` | Use the heading “Production” and the single sentence “Reserved for future implementation.” |
| `rules.md` | Define approvals, the full-cycle workflow, identification and Git conventions, inventories, and closure outcomes. |
| `board.md` | Own the official status and link one CRM-0 row to its plan and progress. |
| `CRM-0/plan.md` | Record the approved scope, dependencies, requirements, change inventory, steps, and acceptance criteria. |
| `CRM-0/progress.md` | Record tasks, approvals, status transitions, findings, corrections, verification evidence, and closure. |

## Change Inventory

Codes describe the working tree at planning time. `A` means added, `M` modified, `D` deleted, and `U` preserved. This inventory describes a fresh documentation setup; reconcile it against the actual repository before execution.

```text
.
├── A  .gitignore, GUIDE.md, README.md
├── A  AGENTS.md
└── docs/
    ├── foundation/
    │   ├── A  architecture.md
    │   └── A  development.md, production.md
    └── implementations/
        ├── A  board.md, rules.md
        └── CRM-0/
            └── A  plan.md, progress.md
```

## Execution and Acceptance

1. Inspect `main`. For an empty repository, initialize and push `main` with only `.gitignore`, containing `.DS_Store` and a final newline. Otherwise, preserve the existing history and files.
2. Create or reuse the implementation branch from the verified baseline. Establish the plan and progress records and register CRM-0 as `To Do`. Move it to `In Progress` when documentation work starts. Commit and push each completed file-changing task using a Conventional Commit.
3. Verify that the branch contains exactly the ten listed Markdown documents and the expected changes relative to the verified baseline. Compare the agent instructions and architecture against their initial contents. Check relative links and anchors, heading hierarchy, tables, fenced blocks, document responsibilities, and the production reservation. Check for prohibited references and formatting attributions, and run `git diff --check`.
4. Record the candidate commit and verification results. On `PASS`, record closure, set the board to `Done`, commit and push, and open a pull request into `main` for Owner review and acceptance, then stop. On `FAIL` or `BLOCKED`, record and push the findings, retain `In Progress`, and seek authorization for corrections and revalidation. A pull request requires `PASS`.
