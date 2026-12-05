---
id: M52-gbc-test
title: gbc test for Go test files
status: done
approved: 2026-12-02
shipped: 2026-12-04
priority: 52
summary: gbc test runs a Go package's _test.go files (Test, Example and Benchmark functions) under GBC, with a testing package in the standard library, so a project's own tests are the compatibility evidence (0040 Q9)
---

# M52: `gbc test` for Go test files

Queued 2026-12-02 from the 0040 review (Q9: its own milestone). Needs M47
and M48; M50 for packages with dependencies.


## Retrospective
Closed 2026-12-04 (planning session, close-out at the human's request, branch `go-compatible-directives`).
- **Shipped:** `gbc test` (T1-T5): test file selection, the generated runner with Go's output and exit codes, `-run`, `-v`, `-short`, `-count`, Example functions, `TestMain`; benchmarks (T7); `testing/fstest` and `testing/iotest` (T9); fuzz targets as seed tests through a translator adapter (T8, option a); parallel tests through owning Send closures (T6, option a); reporting arguments formatted at the call site (T13); `TestGoTestParity` and the ecosystem tests column (T11); README and 0040 notes (T12).
- **Results:** `TestGoTestParity` (in make check): 14 of 16 Go-source fixture packages give go test's outcomes, the 2 differences listed; make check green at 934c1f2, sanitize and tsan recorded per task. No corpus package's tests can be compared yet: each is blocked by its own code or its tests' code (docs/ecosystem.md). After the maintenance fix 2edde2d (human, at the M53 review: test graph for `gbc test` only), modules required only by tests resolve.
- **Surprises:** `-run` with `/` needs a regexp package (plan change: rejected with a clear error until M41); `t.Errorf("%v", xs)` with a slice needed T13 (plan change). A codegen bug put `mutex[T]` of an unexported T in the public C header (fixed as maintenance). One timing flake (time_timer_deadlock under double load).
- **Follow-ups:** the testing packages stay GBC syntax (M53 T5); converting them waits for borrowed function types (M58). Subtest `-run` patterns wait for a regexp package (M41).
- Commits: T1 d10812c ... T6 ddb8ae6 (19 commits `M52-gbc-test/...`).

## Goal
`gbc test ./...` on a Go module runs its tests as `go test` does and
reports the same pass/fail results. A project whose tests pass under both
toolchains has strong evidence that GBC preserved its behaviour.

## Tasks
The tasks file `M52-gbc-test.tasks.yaml` is authoritative; the table is the plan
as approved. Deps on other milestones are listed in task descriptions.
| ID | Task | Deps | Acceptance |
|---|---|---|---|
| T1 | **Scope.** Decided in review (2026-12-02): `T` (Error/Fatal/Log/Run/Helper/Cleanup/TempDir/Setenv), `Example` output checks, `TestMain`, `-run`, `-v`, plus benchmarks, `t.Parallel`, fuzz targets run over their seed corpus only (no fuzzing engine), and `testing/fstest` and `testing/iotest`. Record the API list in 0040. | — | list recorded |
| T2 | **File selection.** `_test.go` files of the package (internal tests) and `package x_test` (external tests) with build constraints. | M47 T2 | fixtures for both kinds |
| T3 | **`testing` package** in the GBC standard library: `T` as an owned handle passed by `mut`; `t.Run` subtests with borrowing closures; `Cleanup` order; `Fatal` unwinding the test goroutine. | T1 | stdlib differential test against Go's output format |
| T4 | **Test main generation**: discover tests, examples and benchmarks; emit the runner; exit status as `go test`. | T2, T3 | `TestGbcTestDiscovery` |
| T5 | **Example functions**: capture stdout and compare with `// Output:` / `// Unordered output:`. | T4 | fixtures pass and fail like `go test` |
| T6 | **Parallel tests** (`t.Parallel`) on GBC's scheduler; Send/Sync rules for captured state. | T3 | run under tsan |
| T7 | **Benchmarks** (`b.N`, `b.Loop`, `-bench`, `-benchmem` mapped to GBC's allocation counters). | T3 | fixture; output format matches Go's |
| T8 | **Fuzz targets as seed tests**: `Fuzz` functions run over `f.Add` seeds and `testdata/fuzz` entries, as `go test` without `-fuzz`. | T3 | fixture passes and fails like `go test` |
| T9 | **`testing/fstest` and `testing/iotest`** in the standard library. | T3 | differential tests vs Go |
| T10 | **Leak check per test** (optional `-leakcheck`): a test that leaks fails. | T4 | fixture |
| T11 | **`go test` vs `gbc test` harness**: same pass/fail per test over the Go-source fixtures and (with M50) the ecosystem corpus's packages. | T4, M50 T11 | manifest column added |
| T13 | **Reporting arguments**: boxed clones for the formatting-only `...any` parameters of testing's reporting methods (plan change 2026-12-04). | T3 | fixture |
| T12 | **Docs.** README, 0040 implementation notes, limitations, testing.md. | all | docs |

## Decided in review (2026-12-02)
In scope: benchmarks, `t.Parallel`, fuzz targets as seed tests,
`testing/fstest` and `testing/iotest` (T1, T8, T9).

## Open questions
- `httptest` (with M34).

## Approval
Approved 2026-12-02 by the human (planning session, review of the Go
source mode track). Design: 0040 (review Q9). Work order on this branch (human, 2026-12-02): M47, M51, M48, M49, M50, M52, M53; M40-M42 stay with main.

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-04 | T6 decided: a `t.Run` literal that calls `t.Parallel()` becomes an owning `*func(mut[T])` closure that must be Send, its captures moved or cloned into it (Go's `tc := tc` pattern fits; a capture used after the `Run` call is an error); top-level parallel tests run concurrently. | human |
| 2026-12-04 | T8 decided: the translator adapts a literal passed to `f.Fuzz`: GBC's `F.Fuzz(ff func(mut[T], ref[[]any]))`; the adapter clones each argument out of the slice and calls the user's literal; GBC-syntax tests write the adapter form; gbc test parses corpus files when generating the runner. | human |
| 2026-12-04 | T4: `-run` patterns with `/` (subtests) wait for a regexp package (M41); until then gbc test rejects them with a clear error. | human |
| 2026-12-04 | New T13: the translator passes a boxed clone to the formatting-only `...any` parameters of testing's reporting methods (Log/Error/Fatal/Skip families), so `t.Errorf("got %v", xs)` with a slice, map or struct translates; a clone is not observable since formatting only reads. T12 depends on it. | human |
