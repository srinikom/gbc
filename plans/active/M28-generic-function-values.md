---
id: M28-generic-function-values
title: Generic function values
status: active
approved: 2026-11-16
priority: 28
summary: Instances of generic functions as function values (f := Map[int, string]), with type arguments inferred from the target type
---

# M28: Generic function values

Split out of M24 in the 2026-11-16 planning session.

## Goal
Generic function instances are function values: `f := Show[int]`,
`apply(xs, Show[int])`, and `Show` alone wherever a function type
determines its type arguments, as in Go.

## Design
[0029-generic-function-values](../../docs/design/0029-generic-function-values.md).
Decisions taken in the 2026-11-16 planning session: explicit instances
and inference from the target type, as in Go; the translator passes
these through.

## Constraints
- An instance used as a value is the same compiled function calls use (no extra copies per use site).
- No change to programs that compile today (all fixtures, goldens and the translator corpus unchanged).

## Out of scope
Generic methods; function types with lifetime parameters (0029 decision 5).

## Acceptance (milestone)
- `make check` green; new run fixtures clean under `make sanitize`.
- 0023 (no longer "generic functions can only be called"), [docs/limitations.md](../../docs/limitations.md) and [gbc_vs_go.md](../../docs/design/gbc_vs_go.md) updated; 0029 set to `Status: implemented (M28)`.

## Tasks
In `M28-generic-function-values.tasks.yaml`. After approval, implementation sessions edit only the `status`, `evidence`, `owner` and `since` fields there.

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
