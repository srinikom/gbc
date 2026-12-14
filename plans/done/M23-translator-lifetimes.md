---
id: M23-translator-lifetimes
title: Translator lifetime inference
status: done
approved: 2026-11-16
shipped: 2026-11-16
priority: 23
summary: Translate Go pointers and sub-slices that outlive a borrow into borrowing structs, lifetime-annotated results and index rewrites
---

# M23: Translator lifetime inference

## Goal
`gbc translate` stops rejecting Go code that keeps pointers and sub-slices
into storage it does not own: structs holding borrowed slices or pointers,
methods returning parts of them, functions returning pointers into their
arguments, and search functions returning `nil` or an element pointer. The
`tokenize` benchmark twin is the reference case.

## Design
[0025-translator-lifetimes](../../docs/design/0025-translator-lifetimes.md).
Decisions taken in the 2026-11-16 planning session: one lifetime per
struct; reject (with a diagnostic) mixed-ownership and nil-able fields
rather than fall back to `-rc`; elided signatures for functions, named
lifetimes only where needed; nil-able element-pointer results become
`(int, bool)` index results.

## Constraints
- Translator only: no change to the GBC language.
- Translated programs print exactly what `go run` prints and run leak-free; no clone or `rc` is introduced by these rules.
- Output stays deterministic and gofmt-formatted (internal/translate/AGENTS.md).

## Out of scope
Nil-able pointer fields; nil-able results not into a slice parameter (need
an option type); borrowing generic structs (M24); multi-package programs.

## Acceptance (milestone)
- `bench/go/tokenize.go` translates without flags, prints what `go run` prints, and runs within 10% of the hand-written `bench/tokenize.go` (`bench/translate.sh`).
- `make check` green; translate fixtures pass under `make sanitize` (`TestTranslateRun`).
- 0016 "Still rejected" and "Unresolved questions", [docs/limitations.md](../../docs/limitations.md) and [gbc_vs_go.md](../../docs/design/gbc_vs_go.md) updated; 0025 set to `Status: implemented (M23)`.

## Tasks
In `M23-translator-lifetimes.tasks.yaml`. After approval, implementation sessions edit only the `status`, `evidence`, `owner` and `since` fields there.

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|

---
## Retrospective
- **Shipped:** `gbc translate` turns Go structs holding sub-slices or pointers into storage owned elsewhere into borrowing structs (`view[T, a]`, `ref[T, a]`, `mut[T, a]` fields, one lifetime each); functions returning pointers or sub-slices into their parameters get reference results (elided, narrowed to a named lifetime by the repair loop when needed); nil-able element-pointer results become `(int, bool)` index results; struct types that cannot borrow are rejected at Go positions with reasons.
- **Results:** `bench/go/tokenize.go` translates without flags to the hand-written `bench/tokenize.go` shape and runs as fast (0.35 s vs 0.35 s, bar 10%). Rejections caused by one-loan-set-per-local imprecision: **1** (a fixture line, none in the corpus). Corpus programs still rejected: `spawn` (real aliasing) and `rctree` without `-rc`.
- **Surprises:** stores had to be classified owning/borrowing/neutral, otherwise owning structs (`s.items = s.items[:n]`) looked borrowing; borrowing structs as function parameters/results had to be rejected beyond 0025's list; two mode-inference bugs found by `TestNarrow`.
- **Evidence:** translate fixtures `lexer`, `server`, `refs`, `search` and fail fixtures `borrowing`, `mutfield_copy`, `search`, all matching `go run`; `TestNarrow`; `FuzzTranslate` 120 s clean.
- **Decision confirmed at close-out (2026-11-16):** a method result written through by the caller is `mut[T]`/`mutview[T]` with the receiver's elided lifetime, not `mut[T, a]`.
- Commits: `d27abc6`, `c4bf788`, `c35280b`, `ae00e2a`, `408297e`, `668c5b2`.
