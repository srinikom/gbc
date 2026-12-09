# Progress: M95-maps-rest

## Current State  (rewritten each session)
**Closed 2026-12-09** (close-out under the human's delegation): T1 (bca6b35c) and T2 (50e6f80a) done; full test suite and `make sanitize` green at 4fbf2bc8; plan in plans/done/ with a retrospective. Open for the human: whether user generic code may `clone` a `cloneable` type parameter (0039's open question; the standard library may, see Decisions).

## Decisions  (append-only, one line each)
- 2026-12-08 (planning, delegated): maps.Clone is the clone built-in, as slices.Clone (0066 decision 8); Copy clones stored values; Insert moves pairs in; DeleteFunc/EqualFunc lend values to the callback, copyable values passed by value; Copy(m, m) stays rejected.
- 2026-12-09 (T1): Copy and insertRef need `clone` on a type parameter; 0039 leaves `clone` of a `cloneable`-constrained T open, so the checker allows it in the standard library only (types.stdCloneableParam; every type argument is checked cloneable at the call). User generic code keeps 0039's rule (gbcsyntax/fail/maps_rest_types.go `dup`). Flagged for the human: lifting it for user code is 0039's open question, not decided here.
- 2026-12-09 (T1): maps.Clone is also declared in the package (`clone(*m)`) so stdcov and the translator's summaries list it; calls never reach it. A non-map argument is rejected ("cannot use xs (type []int) as a map in argument to maps.Clone").
- 2026-12-09 (T1): the xRef variant is picked by the argument at the generic's first iter.Seq/Seq2 parameter (was: always the first argument), so Insert(m, seq) selects insertRef.
- 2026-12-09 (T1): constraint diagnostics print an interface literal as `interface{ cloneable }` (was "expression").
- 2026-12-09 (T2): -explain lists maps.Clone/Copy calls, and maps.Insert(m, maps.All(x)) (insertRef clones too), whose values hold a pointer, slice, map or interface, not only pointers: Go shares the backing array of a slice value as well. Calls over basic, string and plain struct values are not listed. Insert from other iterators is not listed (it moves owned values).
- 2026-12-09 (T2): bug fix in inference: `ref[V]`/`mut[V]` against a slice argument no longer binds V to the element type (it did, so `func(k string, xs []int) bool` for maps.DeleteFunc and `func(a, b []int) int` for slices.SortFunc failed with "does not match inferred type" instead of the argument mismatch the translator's callback repair rewrites).

## Blockers
- Resolved 2026-12-09: `make check`'s 30-minute limit (the suite's size, not throttling; `fix:` 4fbf2bc8 raised it to 60) and Homebrew's binutils breaking ASan links (unlinked by the human). The `mutex_lockchecked/threads` failure under load was not seen again (full sanitize green at 4fbf2bc8).

## Log
- 2026-12-08: plan, design 0071 and tasks written and approved (delegated).
- 2026-12-09: T1 — maps.Clone (clone built-in), Copy, Insert/insertRef, DeleteFunc/deleteFuncCopy, EqualFunc/equalFuncCopy; gbcsyntax run fixture maps_rest (destruction counters, equivalent Go program) and fail fixtures maps_rest, maps_rest_types; sanitize ok on maps_rest; full suite green with -timeout 90m.
- 2026-12-09: T2 — Go programs: inference fix for slice-valued callbacks, -explain notes for Clone/Copy/Insert, TestStdDifferentialMapsGo and TestStdDifferentialMaps, gocompat run fixture maps_rest, fail fixtures maps_rest and maps_rest_types, translate fixture maps_callbacks, docs (0014, 0071, limitations, testing). Full suite green with -timeout 90m after generating the missing maps_callbacks.report.golden; sanitize ok on the new tests.
- 2026-12-09: close-out: make check suite green (driver 2119 s with a 120m limit; 4fbf2bc8 raises make test to 60m), make sanitize green (1225 s); retrospective written; plan moved to plans/done/.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
