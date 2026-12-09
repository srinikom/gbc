# Progress: M95-maps-rest

## Current State  (rewritten each session)
T1 (bca6b35c) and T2 done: every exported name of Go's maps is provided for GBC and Go programs. No task left; the plan is ready for close-out (a planning session). Open for the human: the std-only `clone` of cloneable type parameters (Decisions, 0039's open question) and the environment notes under Blockers.

## Decisions  (append-only, one line each)
- 2026-12-08 (planning, delegated): maps.Clone is the clone built-in, as slices.Clone (0066 decision 8); Copy clones stored values; Insert moves pairs in; DeleteFunc/EqualFunc lend values to the callback, copyable values passed by value; Copy(m, m) stays rejected.
- 2026-12-09 (T1): Copy and insertRef need `clone` on a type parameter; 0039 leaves `clone` of a `cloneable`-constrained T open, so the checker allows it in the standard library only (types.stdCloneableParam; every type argument is checked cloneable at the call). User generic code keeps 0039's rule (gbcsyntax/fail/maps_rest_types.go `dup`). Flagged for the human: lifting it for user code is 0039's open question, not decided here.
- 2026-12-09 (T1): maps.Clone is also declared in the package (`clone(*m)`) so stdcov and the translator's summaries list it; calls never reach it. A non-map argument is rejected ("cannot use xs (type []int) as a map in argument to maps.Clone").
- 2026-12-09 (T1): the xRef variant is picked by the argument at the generic's first iter.Seq/Seq2 parameter (was: always the first argument), so Insert(m, seq) selects insertRef.
- 2026-12-09 (T1): constraint diagnostics print an interface literal as `interface{ cloneable }` (was "expression").
- 2026-12-09 (T2): -explain lists maps.Clone/Copy calls, and maps.Insert(m, maps.All(x)) (insertRef clones too), whose values hold a pointer, slice, map or interface, not only pointers: Go shares the backing array of a slice value as well. Calls over basic, string and plain struct values are not listed. Insert from other iterators is not listed (it moves owned values).
- 2026-12-09 (T2): bug fix in inference: `ref[V]`/`mut[V]` against a slice argument no longer binds V to the element type (it did, so `func(k string, xs []int) bool` for maps.DeleteFunc and `func(a, b []int) int` for slices.SortFunc failed with "does not match inferred type" instead of the argument mismatch the translator's callback repair rewrites).

## Blockers
- 2026-12-09 baseline (main 4bc23d71, before any change): `make check` red for environmental reasons. (1) `internal/driver` hit go test's 30m timeout twice (the machine is thermally throttled: idle_inject threads at ~2.6% CPU each, load 12-19; M53 noted the same at load 19). (2) With the default PATH, linuxbrew's gcc/libstdc++ fails to link ASan binaries ("undefined reference to arc4random@GLIBC_2.36"): TestLineASan failed; with /home/linuxbrew removed from PATH (go kept) it links. (3) Once, under that load, TestGBCSyntaxRunFixtures/mutex_lockchecked/threads exited 3 (leak report after the expected panic) instead of 2; it passes alone (-count=5). Proceeded because nothing points at the code: with the clean PATH, gofmt/vet/roadmap checks and `go test -timeout 90m ./...` are green with T1 applied (driver 2206s). Suggest a maintenance look at the mutex_lockchecked flake and at the 30m timeout.

## Log
- 2026-12-08: plan, design 0071 and tasks written and approved (delegated).
- 2026-12-09: T1 — maps.Clone (clone built-in), Copy, Insert/insertRef, DeleteFunc/deleteFuncCopy, EqualFunc/equalFuncCopy; gbcsyntax run fixture maps_rest (destruction counters, equivalent Go program) and fail fixtures maps_rest, maps_rest_types; sanitize ok on maps_rest; full suite green with -timeout 90m.
- 2026-12-09: T2 — Go programs: inference fix for slice-valued callbacks, -explain notes for Clone/Copy/Insert, TestStdDifferentialMapsGo and TestStdDifferentialMaps, gocompat run fixture maps_rest, fail fixtures maps_rest and maps_rest_types, translate fixture maps_callbacks, docs (0014, 0071, limitations, testing). Full suite green with -timeout 90m after generating the missing maps_callbacks.report.golden; sanitize ok on the new tests.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
