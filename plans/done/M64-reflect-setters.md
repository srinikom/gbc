---
id: M64-reflect-setters
title: Public reflect setters through an affine MutValue
status: done
approved: 2026-12-05
shipped: 2026-12-05
approval: delegated by the human (2026-12-05)
priority: 57
summary: reflect.MutValue made from a mutable borrow (navigation consumes or reborrows, setters drop the old value) for Set*, New, Zero, MakeSlice, MakeMap, SetMapIndex
---

# M64: Public reflect setters through an affine MutValue

Queued 2026-12-05. **Decided by the human (2026-12-05):** option (a) of
design 0038 amendment A4 (progress/M42-reflection-encoding.md Blockers):
an affine `MutValue[a]`. Go's copyable `Value` with a run-time `CanSet`
flag is rejected (copies alias a mutable place). Planned 2026-12-05
under the human's delegation.


## Retrospective
Closed 2026-12-05 (close-out under the human's delegation; the human chose the affine MutValue).
- **Shipped (0057, pointer in 0038 A4):** `reflect.MutValue` made only from a mutable borrow, not copyable; navigation consumes it, `Reborrow()` keeps the parent; setters and `New`/`Zero`/`MakeSlice`/`MakeMap` with Go's panics and messages (T1); the translator turns a Go `reflect.Value` that is set into a MutValue, reporting shapes it cannot express safely (T2); corpus re-run with a new blocker kind `blocked:reflect-setter` (T3).
- **Results:** toml (6 packages), mapstructure and go-querystring no longer blocked by missing reflect; now by setter shapes the translator reports (build-then-store, helpers returning settable Values) and, for toml, borrowing structs.
- **Surprises:** Go's `Set(w)` from a read-only Value shares data where GBC copies; translated only under `//gbc:clone`.
- **Follow-ups:** the build-then-store pattern (would need a soundness decision), MapOf/SliceOf/ArrayOf, DeepEqual; translator bugs on comma-ok assertions of borrowed `any` (handed to M89).
- Commits: `git log --grep '^M64'`.

## Goal
Go's `Value.Set*`, `New`, `MakeMap`, `MakeSlice`, `Zero` and
`SetMapIndex` (~140 uses in toml, yaml.v3, mapstructure) need a mutable
reflection handle. Add `reflect.MutValue[a]`, made from `mut[any, a]`:
affine (not Copy), navigation consumes its receiver or goes through an
explicit `Reborrow`, setters type-check at run time with Go's panics and
destroy what they overwrite; constructors return owned `any` values.
It is the write path json and xml already use (M42 T5/T7), made public
with the same rules: only creatable types (zero value all zero bytes, no
user `Drop`: `GBC_RT_ZERO`) are created, references (`GBC_RT_REF`) are
never written through.

## Design
[0057-reflect-mutvalue](../../docs/design/0057-reflect-mutvalue.md)
(`Status: accepted`, delegated); 0038 A4 records the human's decision
and points to it.

## Decided (2026-12-05, delegated)
- **Calls** (was: which of the corpus list): `MutValueOf` (Go's
  `ValueOf(&x)`, a pointer view), `Reborrow`, `Value`, the read methods
  of `Value`, navigation `Elem`/`Field`/`FieldByName`/`Index`, setters
  `Set`, `SetFrom`, `SetInt`, `SetUint`, `SetFloat` (float32 too),
  `SetBool`, `SetString`, `SetBytes`, `SetZero`, `SetLen`, `SetCap`,
  `Append`, `SetMapIndex`; constructors `New`, `Zero`, `MakeSlice`,
  `MakeMap`, `MakeMapWithSize`. Not: `Addr` (a MutValue already is the
  place), `reflect.Append` as a function, `Convert`, type constructors,
  `Method`/`Call` (0057 decision 8).
- **Go input** (was: translator rule or rejection): a translator rule
  over data-flow groups of `reflect.Value`s; a group with a setter
  becomes `MutValue` (0057 decision 9); shapes outside the rule are
  reported with the reason.
- **DeepEqual**: not in this plan (read-only, independent of setters;
  a later plan by corpus need, mostly tests use it).
- **Corpus target**: toml, mapstructure, yaml.v3 (not in the corpus:
  measured only if present), go-querystring; measured, not required to
  translate (the remaining blockers are recorded).
- **json / xml**: keep their package-private write paths (same
  operations, fuzzed); not moved onto MutValue.
- **encoding/binary.Read**: not here: `encoding/binary` does not exist
  yet (M70), which can build on MutValue.

## Constraints
- Soundness first (0057 invariants I1-I5): a MutValue never aliases
  another live borrow of its place; nothing writes through a `Value` or
  a reference field; no setter frees storage a live borrow points into.
  Never weaken a rejection.
- Compile-fail fixtures for every aliasing attempt (two MutValues of one
  place, a copy, parent use while a child lives, a setter while a
  `Value`/`Interface()` borrow lives, the original variable used while
  borrowed, a MutValue outliving its borrow) next to compile-pass run
  fixtures with allocation/`Drop` counters.
- `make sanitize` on every reflect/json/xml fixture; differential tests
  against Go (GBC-syntax fixtures record the Go program; Go-input
  fixtures are `// gocompat`).
- Parallel plans M87 (translator/checker: nil-able receivers) and M90
  (runtime: init goroutines, registries): keep to reflect, codegen's
  reflection data, the translator's reflect rule, docs.

## Out of scope
- `DeepEqual`, `Convert`, `SliceOf`/`MapOf`/`PointerTo`, `Method`/`Call`,
  `Addr`.
- Replacing an `any` variable through `MutValueOf(mut(a))` (lends the
  held value, as json).
- encoding/binary (M70).

## Acceptance (milestone)
- GBC-syntax programs set fields, elements, map entries and boxes of
  arbitrary types through MutValue with Go's results and panics; leak
  check and sanitizers clean; every aliasing attempt rejected at
  compile time.
- Go programs using the common setter shapes translate and print what
  `go run` prints (gocompat), or are reported with the reason.
- The corpus decoders are re-measured and their remaining blockers
  recorded (docs/ecosystem.md); docs (limitations, gbc_vs_go, testing,
  stdcov) updated.

## Tasks
[M64-reflect-setters.tasks.yaml](M64-reflect-setters.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | Reflection data (`vt`, `mdel`, clone thunk), runtime write externs, `reflect.MutValue` API in GBC syntax; run, panic and fail fixtures; sanitize | — |
| T2 | Translator: Go `reflect.Value` groups with setters become `MutValue` (0057 decision 9); gocompat fixtures; precise reports for other shapes | T1 |
| T3 | Corpus re-measure (toml, mapstructure, go-querystring), docs (limitations, gbc_vs_go, testing, stdcov, 0014), 0057 implemented | T1, T2 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
