# Implementation Rules

## Authority and Operating Modes

The Project Owner is the sole human developer and final decision-maker. The Owner sets requirements, priorities, architecture, and project rules, reviews implementation plans, and decides acceptance. Merges, releases, and subsequent stages require Owner authorization.

Every implementation follows two operating modes.

1. **Plan Mode.** Review the requirements, relevant documentation, and repository state. Present the proposed scope, actions, dependencies, constraints, and verification criteria for Owner review and adjustment. Repository access is read-only during planning.
2. **Execution Mode.** The Project Owner’s **“Yes, implement this plan”** authorizes all actions, tasks, and operations explicitly covered by the approved plan. Execute them within the approved scope. Obtain additional Project Owner approval only before making a change or performing an operation outside the approved scope. Verify the result, record evidence, report the outcome, and stop for Owner review.

## Full-Cycle Workflow

Present one end-to-end plan covering preparation, implementation, verification, and closure. After Owner approval, create or reuse the branch, establish the records, and register `To Do`. Move the board to `In Progress`, implement the plan, check the candidate against its acceptance criteria, and apply the closure outcome. Record this result as self-verification.

## Identification, Records, and Git

| Item | Rule |
| --- | --- |
| Implementation ID | Assign a unique `CRM-{number}` once. Use it across the branch, board, and records. |
| Branch | Create or reuse `CRM-{number}/{branch-name}` with a lowercase kebab-case description. |
| Commits | Make and push one Conventional Commit in the form `<type>: <message>` per completed task that changes tracked files. Skip empty commits. |
| Board | The [implementation board](board.md) owns the official `To Do`, `In Progress`, or `Done` status and links each implementation to its records. |
| Plan | `CRM-{number}/plan.md` holds the approved scope, requirements, dependencies, execution steps, complete repository file tree, and acceptance criteria. |
| Progress | `CRM-{number}/progress.md` records tasks, execution history, findings, verification evidence, corrections, approvals, and closure. |

In the plan’s repository tree, prefix each file with `A` (added), `M` (modified), `D` (deleted), or `U` (unchanged). Group files of the same status within each directory and retain their paths.

```text
.
├── A  {new-file}
├── M  {modified-file}, {another-modified-file}
├── D  {deleted-file}
├── U  {unchanged-file}
└── {directory}/
    ├── A  {new-file}
    └── {feature}/
        ├── M  {modified-file}
        └── U  {unchanged-file}
```

## Verification and Closure

Record the result in the implementation’s progress record.

| Result | Board status | Required action |
| --- | --- | --- |
| `PASS` | `Done` | Record closure, branch, and latest verified commit. Commit and push the closure and open a pull request for Owner review, then stop. |
| `FAIL` or `BLOCKED` | `In Progress` | Record the findings and supporting evidence. Flag any work outside the approved scope for Owner approval. Commit and push the findings and report them to the Owner. |

A pull request requires a passing result. After a failed or blocked check, carry out the corrections and revalidation explicitly covered by the approved plan. The Owner makes the acceptance decision and authorizes integration. Do not merge or start the next implementation without Owner authorization.
