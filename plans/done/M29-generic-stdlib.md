---
id: M29-generic-stdlib
title: Generic sort and slices library
status: done
approved: 2026-11-16
shipped: 2026-11-17
priority: 29
summary: The swap idiom for any type; sort and slices as generic GBC library code with Go's algorithms and sort.Interface
---

# M29: Generic sort and slices library

## Retrospective
- **Shipped:** the swap idiom `p, q = q, p` exchanges two places of any type, including computed indices (T1); `slices` (T2) and `sort` (T3) as generic GBC packages porting Go's pdqsort, insertion sort and symMerge, with `sort.Interface` (`Swap(mut, i, j int)`), `sort.Sort`, `Stable` and `IsSorted` new; the replaced checker table entries and C helpers removed and the translator reading the library's signatures (T4); docs and fuzzing (T5). Design 0030 implemented.
- **Results:** library code at least as fast as the built-ins it replaced: `slices.Sort` −12%, `SortFunc` −22%, `sort.Ints`/`Float64s`/`Strings` −9.5%, `sort.Slice` −22%, the rest within +4%; textproc −7.3% (T2) and +1.6% (T3), generics within 1%. Nine functions remain compiler built-ins, all documented (0014, 0030, limitations): five by the 2026-11-17 plan change (Copy-dependent signatures: `Contains`, `Index`, `BinarySearch`, `Max`, `Min`) and four under the performance rule (`SortStableFunc` and `sort.SliceStable` +73–74%, `IndexFunc`/`ContainsFunc` +16%). `TestStdDifferentialSort` compares whole outputs with Go, ties included; `make check`, `make sanitize` green; fuzz clean (1.88M execs).
- **Surprises:** a direct port of the sorts exposed the swap idiom's gap for computed indices (`s[j-1]`); a one-character index slip in `breakPatterns` showed up only as tie orders differing from Go, which the tie-heavy differential test caught; the in-place stable sort cannot compete with a buffered merge sort that moves elements bitwise.
- **Follow-ups:** M32 (implicit borrows of Copy arguments) would let the five Copy-dependent built-ins move; a buffered stable sort in library code needs uninitialized buffers of `T`; `slices.Insert`/`Delete`/`Compact` (0030 Unresolved questions).
- **Lessons promoted:** differential tests with tie-heavy comparators; a general "pass mut(x)" hint for every mutview parameter (no longer special to sort). The performance rule (decision 5) worked as written: measure each function, keep the built-in when it misses.
- Commits: `f51dcfa` (T1), `7d8b6a2`, `3e3b9f8`, `d8c90c0` (T2), `9a4e531` (T3), `fb28ffd` (T4), `7a7dd61` (T5).

Split out of M24 in the 2026-11-16 planning session. Depends on M24 T3
(constraints that refer to type parameters) and M28 (generic function
values, for passing comparators and instances).

## Goal
`sort` and `slices` become generic GBC code under `stdlib/_src` instead of
compiler built-ins with per-type C helpers (0014). They sort exactly as
Go does (ties included), gain `sort.Sort`/`sort.Stable` with
`sort.Interface`, and the compiler loses its special cases. The swap idiom
`a, b = b, a` works for every type.

## Design
[0030-generic-stdlib](../../docs/design/0030-generic-stdlib.md). Decisions
taken in the 2026-11-16 planning session: Go's swap idiom becomes an
in-place exchange for any type (no new builtin); Go's pdqsort and
stable-sort algorithms are ported so results equal Go's; generic code must
be within 10% of the built-ins or that function keeps its built-in.

## Constraints
- 0014's signatures unchanged (views, mutviews, element-borrowing comparators); the translator corpus unchanged. `slices.Contains`, `Index`, `BinarySearch`, `Max` and `Min`, whose signatures depend on whether `T` is Copy, stay compiler built-ins (Plan changes; 0030 decision 6).
- Performance rule of 0030 decision 5 (best of 3, `-release`).
- Sorting never copies, clones or drops elements (destructor counters).

## Out of scope
`slices.Insert`/`Delete`/`Compact` and other length-changing functions;
Go's `any`-typed `sort.Slice` parameter.

## Acceptance (milestone)
- `make check`, `make sanitize` green; differential tests against Go (`TestStdDifferentialSort` and new ones) compare whole outputs, ties included.
- The built-in table and C sort helpers are removed for every function that met the performance rule.
- 0014, [docs/limitations.md](../../docs/limitations.md), [gbc_vs_go.md](../../docs/design/gbc_vs_go.md), docs/performance.md updated; 0030 set to `Status: implemented (M29)`.

## Tasks
In `M29-generic-stdlib.tasks.yaml`. After approval, implementation sessions edit only the `status`, `evidence`, `owner` and `since` fields there.

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-11-17 | `slices.Contains`, `Index`, `BinarySearch`, `Max`, `Min` stay compiler built-ins: 0014 passes their value (and returns `Max`/`Min`) by value for Copy `T` and by `ref[T]` otherwise, which one generic signature cannot express. T2 moves the other nine `slices` functions; T4 keeps those five as documented exceptions. Implicit borrows of Copy arguments queued separately (M32). | human (planning session) |
