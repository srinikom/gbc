---
id: M79-reflection-driven-packages
title: DeepEqual, reflective calls and reflection-driven testing
status: active
priority: 69
approved: 2026-12-09
approval: delegated by the human (2026-12-09); soundness decision of design 0079 by the human (2026-12-09): 3 (a)
summary: reflect.DeepEqual, a GBC-only reflect.Func for library calls of run-time functions, testing/quick and testing/slogtest; gob and net/rpc split to M107
---

# M79: DeepEqual, reflective calls and reflection-driven testing

Queued 2026-12-05 from the standard-library survey (the human approved
the tiering of the missing packages and asked for them to be queued).
Approved 2026-12-09 under the human's delegation (design 0079), on
main 3ac64a40. Split the same day: `encoding/gob`, `net/rpc` and
`net/rpc/jsonrpc` (0079 decisions 5-8) moved to the queued plan
M107-gob-net-rpc.

**Survey method:** for each package, Go 1.26.2's source files for
linux/amd64 with the `purego` tag (`go list -tags purego`) were copied
into a module and checked with `gbc check`. The counts are first-gate
diagnostics: the translator's rejections hide later borrow and move
errors, so a package that translates cleanly may still fail later, and
fixing the listed blockers can reveal more. "Blockers" names the
largest diagnostic classes (borrowing-struct: a struct holding a
pointer or slice it does not own; global-mutation: a package-level
variable written after initialization; pkg: a missing package;
pkg-member: a missing function of a GBC package; translate: other
translator rejections).

**Tier:** 2

## Goal
`reflect.DeepEqual`, reflective calls of functions known only at run
time (a GBC-only `reflect.Func`, 0079 decision 3 (a)),
`testing/quick` and `testing/slogtest`. `DeepEqual` is needed by
quick's `CheckEqual`, slogtest and directly by corpus tests. Corpus
motivation: only `testing/quick` is reached (tests of go-shellquote,
oklog/ulid/v2, go-humanize, x/sync/syncmap); go-shellquote is `ok` with
`tests:blocked:reflect`.

## Packages (survey, 2026-12-05)

| package | lines | diagnostics | blockers |
|---|---|---|---|
| `testing/quick` | 385 | 3 | reflect 2, global-mutation 1 |
| `testing/slogtest` | 391 | 2 | global-mutation 1, reflect 1 |

(`encoding/gob`, `net/rpc`, `net/rpc/jsonrpc`: M107.)

## Out of scope
- M107: `encoding/gob`, `net/rpc`, `net/rpc/jsonrpc`.
- Public `reflect.Value.Call`/`Method`/`NumMethod`/`In`/`Out` for Go
  input (0079 decision 3 (b), not chosen; later by corpus need, M106).
- Go input that itself does reflect build-then-store: M92.

## Decided
- The human (soundness, 2026-12-09): 0079 decision 3 (a): a GBC-only
  `reflect.Func[a]`, an exclusive, non-Copy, non-Send borrow of a
  function value made by the compiler only at a call of a library
  function with a `reflect.Func` parameter and dead when that call
  returns; arguments are owned values moved in and lent per call;
  function types with a borrowed result or a func parameter cannot be
  passed; no public `Value.Call`.
- Delegated (2026-12-09): `DeepEqual` with Go's rules over borrowed
  `any`s, `rc`/`arc` handles by identity (d1); library code builds
  values in GBC syntax over `MutValue` (0057), only creatable types, no
  dependency on M92 (d2); quick: Go's algorithm and messages,
  `Value`/`Generate` return `any`, the translator rewrites
  `return reflect.ValueOf(x)` in `Generate` (d4); slogtest over M99's
  `slog.Handler` interface (d9); the split into M79 and M107.

## Tasks
[M79-reflection-driven-packages.tasks.yaml](M79-reflection-driven-packages.tasks.yaml).
Design: [0079](../../docs/design/0079-reflection-driven-packages.md).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | `reflect.DeepEqual` (d1) | — |
| T2 | Reflective calls: function-type thunks, `reflect.Func` (d3 (a)) | — |
| T3 | `testing/quick` in GBC syntax; Generator/Values rewrites; corpus (go-shellquote tests) (d4) | T1, T2 |
| T4 | `testing/slogtest` (d9; after M99 T11) | T1 |
| T5 | Docs, stdcov, corpus re-run, full `make check` | T1-T4 |

## Depends on
- M64, M63 and M68 (done). M99 T11 (slog `Handler` interface) for T4
  only. Not M92 (0079 decision 2).

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-09 | Split: `encoding/gob`, `net/rpc`, `net/rpc/jsonrpc` (0079 decisions 5-8, draft tasks T4-T8) moved to the new queued plan M107-gob-net-rpc; M79 keeps DeepEqual, reflective calls, testing/quick and testing/slogtest (5 tasks) | planning, delegated |
