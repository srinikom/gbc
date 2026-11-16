---
id: M27-error-wrapping
title: Error wrapping
status: active
approved: 2026-11-16
priority: 27
summary: "Single %w, Unwrap chains, errors.Is through chains, errors.As as a borrowing comma-ok"
---

# M27: Error wrapping

## Goal
Go's error wrapping works: `fmt.Errorf("…: %w", err)`, `Unwrap` methods,
`errors.Unwrap`, `errors.Is` through chains and `errors.As`, with every
error in a chain owned exactly once and inspection only borrowing.

## Design
[0028-error-wrapping](../../docs/design/0028-error-wrapping.md). Decisions
taken in the 2026-11-16 planning session: `errors.As[T](&err)` returns
`(ref[T], bool)` like a borrowing comma-ok assertion (the translator
rewrites Go's shape); one `%w` per `Errorf`, no `errors.Join`.

## Constraints
- Error identity (0014) is unchanged: sentinels keep their identity when wrapped.
- Destroying an error destroys its whole chain, also while unwinding (destructor counters).
- Behavior matches Go for every accepted program (gocompat fixtures; the translator handles the `errors.As` signature).

## Out of scope
Multiple `%w`, `errors.Join`, `As(any) bool` methods.

## Acceptance (milestone)
- `make check` green; new run fixtures clean under `make sanitize`.
- 0014 and 0015 (no longer "no `%w`/`Unwrap`/`errors.As`"), [docs/limitations.md](../../docs/limitations.md), [gbc_vs_go.md](../../docs/design/gbc_vs_go.md) and its porting checklist updated; 0028 set to `Status: implemented (M27)`.

## Tasks
In `M27-error-wrapping.tasks.yaml`. After approval, implementation sessions edit only the `status`, `evidence`, `owner` and `since` fields there.

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
