---
id: M22-go-compat-gaps
title: Go compatibility gaps
status: queued
priority: 22
summary: Multi-value call arguments, missing fmt verbs and flags, ...mut T, embedded basic types
---

# M22: Go compatibility gaps

> Drafted 2026-11-16 during the PLAN/PROGRESS reorganization from the
> "Unresolved questions" of 0019, 0020, 0021 and 0023. Next step: a
> planning session to review scope, order and the draft tasks; on approval
> the plan moves to plans/active/ (AGENTS.md, "Milestone lifecycle").

## Goal
Close small, well-understood gaps where ordinary Go is rejected for no
ownership reason, so more of the gocompat corpus and more translated programs
compile unchanged.

## Constraints
- No change to the meaning of programs that compile today.
- `...mut T` is new user-visible semantics: a proposal (`docs/design/0024-*.md`, `Status: proposed`) is accepted by a human before it is implemented (T3 → T4).
- Every Go-compatible fixture is marked `// gocompat` and must print exactly what `go run` prints.

## Out of scope
`%p` (prints addresses, not comparable with Go output), borrowing generics
(M24), translator lifetime inference (M23).

## Acceptance (milestone)
- `go test ./...` and `go vet ./...` green; new run fixtures clean under `GBC_SANITIZE=1`.
- The limitations removed here are deleted from 0019, 0020, 0021, 0023 and [docs/limitations.md](../../docs/limitations.md), and [docs/design/gbc_vs_go.md](../../docs/design/gbc_vs_go.md) is updated.
- The translator passes the new forms through (corpus entries match `go run`).

## Tasks
Draft in `M22-go-compat-gaps.tasks.yaml`, to be reviewed with the plan. After approval, implementation sessions edit only the `status`, `evidence`, `owner` and `since` fields there.

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
