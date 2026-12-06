---
id: M65-empty-non-nil-slices
title: Empty non-nil slices and maps
status: done
approved: 2026-12-05
shipped: 2026-12-05
approval: delegated by the human (2026-12-05)
priority: 56
summary: A static non-NULL sentinel with cap 0 for empty slices made by make or literals, so s == nil and json's [] / {} match Go
---

# M65: Empty non-nil slices and maps

Queued 2026-12-05. **Decided by the human (2026-12-05):** option (a) of
the M42 semantics question (progress/M42-reflection-encoding.md
Blockers): a non-nil empty sentinel. Planned 2026-12-05 under the
human's delegation.


## Retrospective
Closed 2026-12-05 (close-out under the human's delegation; the human chose the non-nil empty sentinel).
- **Shipped (0054, 0024 amendment):** one shared read-only sentinel for empty non-nil slices, never freed (`gbc_free` skips it) and never written (its page is read-only) (T1); json, xml and bytes follow Go for empty slices and maps (T2); whole-corpus sanitize, tsan on 41 concurrent fixtures, benchmark cost, docs (T3).
- **Results:** `make([]T, 0)`, `[]T{}` and `[]byte("")` are non-nil as in Go; json writes `[]`/`{}`; cost within 4% on nine slice-heavy benchmarks (noise level on this machine).
- **Surprises:** the translator passed `[]T{}` for an empty owned variadic call (fixed: nil, as Go). The full check caught a fixture `go vet` rejects (`append(s)`): fixed in 8408acb.
- **Follow-ups:** views cannot be compared with nil (Go input comparing a read-only slice parameter with nil fails to translate); C externs returning `[]byte` return nil for empty results.
- Commits: `git log --grep '^M65'`.

## Goal
GBC has no empty non-nil slice: `[]int{}` and `make([]int, 0)` are nil,
so `s == nil` is true where Go says false, and encoding/json writes
`null` where Go writes `[]` (and decodes `[]`/`{}` to nil). Give slices
made by `make` or a composite literal with no elements a static non-NULL
pointer with cap 0 that is never freed, so they compare non-nil as in Go.

## Design
[0054-empty-slices](../../docs/design/0054-empty-slices.md)
(`Status: accepted`, delegated), amending 0024 decision 4 (dated
amendment), 0001, 0007 and 0038 A3. The design doc carries the
inventory of every runtime and codegen path that tests or releases a
slice's pointer, with the test that pins each.

## Decided (2026-12-05, delegated)
- **Inventory** (was: every path testing `ptr == NULL` or freeing
  `ptr`): 0054 "Inventory". Releases go through `gbc_free`, which skips
  the sentinel; growth always allocates since the sentinel's cap is 0;
  writes are bounds-checked; the sentinel's page is made read-only at
  start-up as a guard.
- **Maps:** in scope only where they differ: `make(map)` and map
  literals already allocate (0007), so only json decoding `{}` into a
  nil map changes (a new write-path extern `wMakeEmpty`, 0054 decision 5).
- **reflect / fmt / json / xml:** `IsNil`, `IsZero`, `%#v` and json's
  `null` test `ptr == NULL` and follow Go with no change; the decoder
  stores empty non-nil slices for `[]` and makes nil maps for objects;
  `RawMessage` and `bytes.Clone` follow Go.
- **Cost:** a pointer comparison in `gbc_free`; no new allocation.
  Measured on the benchmark table (T3).
- **Docs:** "empty slices are nil" removed from docs/limitations.md and
  docs/gbc_vs_go.md (T3; json's entry in T2).

## Constraints
- Memory safety: the sentinel is never written, freed or grown in place
  (0054 invariants I1-I4); `make sanitize` green over the whole run
  corpus, `make tsan` on the concurrency fixtures.
- No borrow-checker rule changes; no rejection weakened.
- Differential tests against Go (`// gocompat` fixtures) for nil vs empty
  slices and maps across `== nil`, len/cap, append, copy, slicing, fmt,
  json, reflect.
- Parallel plans M86 (translator globals) and M88 (float32): keep to
  runtime/, codegen's slice/map paths, the stdlib's nil checks, docs.

## Out of scope
- Public reflect setters (M64), `reflect.MakeSlice`/`MakeMap`.
- `slices.Clone` (not provided by GBC's slices package).
- Making C externs that return `[]byte` return empty non-nil slices
  where Go's functions happen to (each is a separate library question).

## Acceptance (milestone)
- `[]T{}`, `make([]T, 0)`, `[]byte("")` are non-nil; nil slices stay
  nil; json writes `[]`/`{}` and decodes them to non-nil values: the
  gocompat fixtures equal `go run`.
- The whole run-fixture suite green under `GBC_SANITIZE=1`; tsan on the
  concurrency fixtures green.
- Benchmark cost recorded in docs/performance.md.
- docs/limitations.md and docs/gbc_vs_go.md no longer list "empty
  slices are nil"; 0054 `Status: implemented (M65)`.

## Tasks
[M65-empty-non-nil-slices.tasks.yaml](M65-empty-non-nil-slices.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | Runtime sentinel (`gbc_empty_slice`, `gbc_free`/`gbc_grow`, read-only guard) and codegen (make, empty literal, conversions, clone/vclone keep nil apart); fixtures; goldens; sanitize | — |
| T2 | Library: json decoder `[]`/`{}` (`wMakeEmpty`), `RawMessage`, `bytes.Clone`; json/xml/reflect/fmt gocompat fixture; 0038/0007 notes | T1 |
| T3 | Whole run corpus under sanitize, tsan on concurrency fixtures, benchmark cost, docs (limitations, gbc_vs_go, performance, testing), 0054 implemented | T1, T2 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
