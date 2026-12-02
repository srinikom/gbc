---
id: M52-gbc-test
title: gbc test for Go test files
status: queued
priority: 52
summary: gbc test runs a Go package's _test.go files (Test, Example and Benchmark functions) under GBC, with a testing package in the standard library, so a project's own tests are the compatibility evidence (0040 Q9)
---

# M52: `gbc test` for Go test files (draft)

Queued 2026-12-02 from the 0040 review (Q9: its own milestone). Needs M47
and M48; M50 for packages with dependencies.

## Goal
`gbc test ./...` on a Go module runs its tests as `go test` does and
reports the same pass/fail results. A project whose tests pass under both
toolchains has strong evidence that GBC preserved its behaviour.

## Draft tasks
| ID | Task | Deps | Acceptance (draft) |
|---|---|---|---|
| T1 | **Scope.** Which of `testing` is in: `T` (Error/Fatal/Log/Run/Helper/Cleanup/TempDir/Setenv), `Example` output checks, `B` (benchmarks), `F` (fuzzing: likely out), `TestMain`, `-run` filtering, `-v` output format. | — | list approved by the human |
| T2 | **File selection.** `_test.go` files of the package (internal tests) and `package x_test` (external tests) with build constraints. | M47 T2 | fixtures for both kinds |
| T3 | **`testing` package** in the GBC standard library: `T` as an owned handle passed by `mut`; `t.Run` subtests with borrowing closures; `Cleanup` order; `Fatal` unwinding the test goroutine. | T1 | stdlib differential test against Go's output format |
| T4 | **Test main generation**: discover tests, examples and benchmarks; emit the runner; exit status as `go test`. | T2, T3 | `TestGbcTestDiscovery` |
| T5 | **Example functions**: capture stdout and compare with `// Output:` / `// Unordered output:`. | T4 | fixtures pass and fail like `go test` |
| T6 | **Parallel tests** (`t.Parallel`) on GBC's scheduler; Send/Sync rules for captured state. | T3 | run under tsan |
| T7 | **Benchmarks** (`b.N`, `b.Loop`, `-bench`, `-benchmem` mapped to GBC's allocation counters). | T3 | fixture; output format matches Go's |
| T8 | **Leak check per test** (optional `-leakcheck`): a test that leaks fails. | T4 | fixture |
| T9 | **`go test` vs `gbc test` harness**: same pass/fail per test over the Go-source fixtures and (with M50) the ecosystem corpus's packages. | T4, M50 T11 | manifest column added |
| T10 | **Docs.** README, 0040 implementation notes, limitations, testing.md. | all | docs |

## Open questions
- `testing/fstest`, `testing/iotest`, `httptest` (with M34): in scope?
- Fuzz targets: compile as plain tests over their seed corpus, or skip?
