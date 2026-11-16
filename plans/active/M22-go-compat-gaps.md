---
id: M22-go-compat-gaps
title: Go compatibility gaps
status: active
approved: 2026-11-16
priority: 22
summary: Multi-value call arguments, %T/%#v and fmt flags, embedded basic types, translator mutable variadics
---

# M22: Go compatibility gaps

## Goal
Close small, well-understood gaps where ordinary Go is rejected for no
ownership reason, so more of the gocompat corpus and more translated programs
compile unchanged.

## Design
[0024-go-compat-gaps](../../docs/design/0024-go-compat-gaps.md). Decisions
taken in the 2026-11-16 planning session: no `...mut T` syntax (the
translator maps element-writing variadics to `mutview[T]`); `%T` prints GBC's
spelling for GBC-only types; `%#v` included, nested boxes print as
`&main.P{…}`.

## Constraints
- No change to the meaning of programs that compile today.
- Every Go-compatible fixture is marked `// gocompat` and prints exactly what `go run` prints.
- Results of a multi-value call are consumed exactly once, also while unwinding (leak check and `make sanitize` clean).

## Out of scope
`%p`; `...mut[T]` reference lists; borrowing generics (M24); translator
lifetime inference (M23).

## Acceptance (milestone)
- `make check` green; new run fixtures clean under `make sanitize`.
- The lifted limitations are removed from 0019, 0020, 0021, 0023 and [docs/limitations.md](../../docs/limitations.md); [gbc_vs_go.md](../../docs/design/gbc_vs_go.md) and its porting checklist updated; 0024 set to `Status: implemented (M22)`.
- The translator passes the new forms through (corpus entries match `go run`).

## Tasks
In `M22-go-compat-gaps.tasks.yaml`. After approval, implementation sessions edit only the `status`, `evidence`, `owner` and `since` fields there.

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
