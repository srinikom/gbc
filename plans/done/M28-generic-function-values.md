---
id: M28-generic-function-values
title: Generic function values
status: done
approved: 2026-11-16
shipped: 2026-11-16
priority: 28
summary: Instances of generic functions as function values (f := Map[int, string]), with type arguments inferred from the target type
---

# M28: Generic function values

## Retrospective
- **Shipped:** explicit instances (`f := Show[int]`, `pkg.F[A]`) as plain function values, one compiled function per instance whether called or used as a value (T1); target-type inference in every Go position, plus composite literal elements and `append` (a superset of Go), and Go's inference order in generic calls (generic function arguments last: `Map(xs, Show)`) (T2); the translator keeps Go's owned parameter modes for functions and methods used as values, and method values of generic instances are covered (T3); docs and fuzzing (T4).
- **Results:** acceptance met: `make check`, `make sanitize` (whole run corpus) and `make tsan` green at close-out (2026-11-17, 7306450); 0023, 0029 (`implemented`), limitations and gbc_vs_go updated; fuzzing 120 s clean.
- **Surprises:** the translator change in T3 also fixed a pre-M28 failure: a non-generic `apply(xs, show)` with `show(s string)` did not translate (the parameter became `ref[string]` and no longer matched the func type). GBC fixtures could not store borrowed funcs in containers, so owning variants with Go twins were needed next to each gocompat fixture; Go twins of the inference fixture use explicit instances where GBC infers but Go does not.
- **Follow-ups:** none queued. 0029's unresolved question (function types with lifetime parameters) stays open.
- **Lessons promoted:** `TestGenericValueInstances` (one C function per instance) replaces the plan's prose constraint; no AGENTS.md change.
- Commits: `8cd8356` (T1), `3b2c195` (T2), `b4ec2ba` (T3), `fccdf33` (T4).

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
