---
id: M37-gobyexample-translator
title: Go by Example corpus, shared closures and translator gaps
status: done
approved: 2026-11-21
shipped: 2026-11-22
priority: 37
summary: Go by Example checked in as a translate-and-run corpus with a status manifest; shared-callable and recursive closures and fmt function values in GBC (0032); the translator bugs and gaps the corpus found
---

# M37: Go by Example corpus, shared closures and translator gaps

## Retrospective
- **Shipped:** Go by Example (85 examples, upstream commit 294e508, CC BY 3.0 notice in `LICENSE.md`) checked in as `testdata/gobyexample` with `TestGoByExample`, a per-example `manifest.txt`, `make gobyexample` and a 14-entry `quick` subset in `make check` (T1); translator fixes for `-rc` generics (literal-suffix `rc(cell(...))`, generic loop-step helper, `any` -> `copyable` repair) and a diagnostic for printing a `time.Time` (T2); `go f(x)` with owned parameters, struct values passed to interface parameters (with a `_show_I` printing helper), stored literals adapted to stdlib callbacks, `return &local` as a box (T3); 0032: shared-callable closures inferred per closure with Sync-checked capture by closures and `wg.Go` (T4), recursive closures with the self-call loan rule (T5), `fmt` functions as values over `...ref[any]` (T6); translator inlining of function aliases, 0032 `Status: implemented (M37)` and docs (T7).
- **Results:** manifest at T7: 37 `ok` (mutexes, recursion, string-functions, goroutines, interfaces, structs; generics with `-rc`), 2 `unordered`, 1 `shape`, 43 `rejected`, 1 `go-fails`, 1 `no-main` (from 30 `ok`, 1 `wrong`, 49 `rejected` at T1); epoch `rejected: M39-time-and-timers` with a diagnostic instead of wrong output. New run fixtures `shared_closures`, `recursive_closures`, `fmt_values`; fail fixtures for each 0032 decision; 7 translate run fixtures and 2 translate fail fixtures; `TestStdDifferentialFmt/values`. `make check`, `make sanitize`, `make tsan` green; FuzzCompile 120 s (1.8M execs) and FuzzTranslate 120 s (23k execs) clean. Existing translate goldens unchanged; direct `fmt` calls' C output unchanged.
- **Surprises:** two GBC checker bugs found through the corpus/fuzzing and fixed as maintenance: a guarded variable stayed borrowed after `Release`/`Unlock` (5288b6c, found by `generics -rc`) and a crash promoting a method declared on a named interface type (341e602, FuzzCompile, predates M37). Reviewing T4 with the human found a data race: `wg.Go` could call a `func` parameter of unknown environment (`func` types are structurally Send/Sync); fixed as maintenance with option A (2d6352e: only locals bound once to a literal or named function), option B queued as M43 (98ffa55). T4 also rejected a previously accepted race (`adversarial.go` `closureCellToGoroutine`). 0032's `map[string]int` example is Sync under 0011, so fixtures use `map[string]rc[int]`. `interfaces` needed Go's by-value struct printing (`{...}`, not GBC's `&{...}`). Borrow checking is super-quadratic in the number of loops with borrows in one function (T6: the full fmt differential program through values took 16 s, 11 GB), so `TestStdDifferentialFmt/values` omits the 260-loop constant-format sample. Manifest statuses differ from the plan's: `ok-args`/`ok-exit` became `args=`/`stdin=`/`flags=` options (both binaries run directly), plus `wrong:PLAN` and `no-main`; a newly passing `rejected` (or matching `wrong`) example fails the test with "update manifest.txt" rather than passing with a report.
- **Follow-ups:** M43 (thread-safe `func` types, 0032's deferred `ref[func]` question); borrow-check scaling with many loops per function (no plan yet); translating a Go `fmt` value passed as an argument (`run(fmt.Printf)`); function values of other built-ins; the 43 rejected examples are assigned to M34, M38-M42.
- **Lessons promoted:** the corpus itself (`make gobyexample` in every later milestone's acceptance, `quick` subset in `make check`); regression fixtures for both maintenance bugs (`run/`/`fail/guard_release_reassign.go`, `fail/embed_types.go` `promotedFromIface` plus the fuzz corpus input) and the race (`fail/wg_func_values.go`, `run/wg_func_values.go`, `fail/adversarial.go` `funcParamCellToGoroutine`).
- Commits: `b3e1b19` (T1), `6d475fa` (T2), `1dd22f5` (T3), `13e6744` (T4), `fb32790` (T5), `3489ebb` (T6), `be39774` (T7); maintenance `5288b6c`, `2d6352e`, `341e602`.

Queued 2026-11-21 after running Go by Example (Go 1.26.2) through
`gbc translate` (then `-clone -rc`), `gbc build` and a comparison with
`go run`. Planned in the 2026-11-21 planning session.

## Goal
Results for the 84 programs (85 examples; `testing-and-benchmarking` has
no `main`):

| Result | Count | Examples |
|---|---|---|
| Same output as `go run` | 29 | atomic-counters, channel-buffering, channel-directions, channels, channel-synchronization, closing-channels, closures, constants, enums, errors, for, functions, hello-world, if-else, line-filters, methods, multiple-return-values, non-blocking-channel-operations, number-parsing, range-over-built-in-types, range-over-channels, recover, select, slices, sorting, strings-and-runes, values, variables, variadic-functions |
| Correct, output legitimately differs | 4 | command-line-arguments (needs arguments; with `a b c d` identical except argv[0]), exit (status 3; `go run` reports 1), waitgroups and worker-pools (goroutine scheduling order; same lines) |
| **Wrong output** | 1 | epoch: `fmt.Println(time.Now())` prints `{1795287401711758925 1264117584658682 true}` (GBC `time.Time` has no `String`) |
| Translator bug or gap (this plan) | 8 | generics, goroutines, interfaces, mutexes, recursion, sorting-by-functions, string-functions, structs (+ epoch above) |
| Language gaps | 6 | arrays, struct-embedding, pointers, custom-errors, range-over-iterators, maps (`clear`) → M38 |
| Standard library gaps | 35 | → M39 (time), M40 (files, processes), M41 (utility packages), M42 (reflection-based encoding), M34 (network) |
| Not runnable with plain `go run` | 1 | json (`encoding/json/v2` needs `GOEXPERIMENT=jsonv2`) |

After M37: the corpus is a test with a per-example status manifest
(`make gobyexample`), and `mutexes`, `recursion`, `string-functions`,
`goroutines`, `interfaces` and `structs` match `go run`; `generics`
translates with `-rc` and matches; `epoch` no longer runs with wrong
output (rejected until M39 provides `Time.String`).

## Design
[0032-shared-closures](../../docs/design/0032-shared-closures.md)
(`Status: accepted`). Decisions taken in the 2026-11-21 planning session:
- **Sequencing**: M37–M42 one at a time, in priority order.
- **Corpus**: checked in under `testdata/gobyexample` with Go by
  Example's LICENSE (CC BY 3.0) and an attribution README (source,
  commit, license, local changes: none).
- **Cost**: `make gobyexample` runs all examples against the manifest;
  `make check` runs a fast subset (manifest entries marked `quick`);
  every later milestone's acceptance requires the full target.
- **Language changes in M37** (0032): shared-callable closures inferred
  per closure (no new syntax), recursive closures, `fmt` functions as
  real function values over borrowed `any` arguments.

## Constraints
- Never weaken a borrow-checker rejection: each 0032 rule comes with
  fail fixtures; shared closures across goroutines need Sync captures.
- Direct `fmt` calls keep their output and fast path
  (`TestStdDifferentialFmt` unchanged).
- Existing translate goldens change only where a fix changes the output
  shape (reviewed, listed in the commit).
- Manifest statuses: `ok`, `ok-unordered` (compare sorted lines),
  `ok-args: ...`, `ok-exit: N` (binary exit status; `go run` reports 1),
  `shape` (time/random dependent: run, compare line count and exit),
  `rejected: <plan-id>` (expected translation failure), `go-fails`
  (`go run` itself fails, e.g. json without GOEXPERIMENT).

## Out of scope
Language gaps (M38), stdlib gaps (M39–M42, M34), naming shared-callable
function types (`ref[func]`), function values of other built-ins.

## Acceptance (milestone)
- `make gobyexample` green: every `ok*`/`shape` example translates,
  builds and matches; every `rejected` example still fails (a newly
  passing one is a manifest update, not a failure, reported by the
  target).
- `mutexes`, `recursion`, `string-functions`, `goroutines`,
  `interfaces`, `structs`, `generics` (with `-rc`) are `ok`; `epoch` is
  `rejected: M39-time-and-timers` with a diagnostic, never wrong output.
- 0032 implemented with run and fail fixtures; `make check`,
  `make sanitize`, `make tsan` (shared closures) green; FuzzTranslate
  and FuzzCompile 120 s clean.
- 0032 `Status: implemented (M37)`; 0004, 0010, 0014, 0016, gbc_vs_go,
  `docs/limitations.md`, `docs/testing.md` updated.

## Tasks
[M37-gobyexample-translator.tasks.yaml](M37-gobyexample-translator.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | Corpus: check in `testdata/gobyexample` (LICENSE, attribution README), `TestGoByExample` + manifest recording today's results, `make gobyexample`, `quick` subset in `make check`, `docs/testing.md` | — |
| T2 | Translator bugs: `-rc` `BorrowMut`/`Release` splice inside a composite literal (generics); printing a `time.Time` rejected with a diagnostic (epoch); regression fixtures | T1 |
| T3 | Translator gaps without language change: `go f(lit)` with owned parameters (goroutines), a struct value passed to an interface parameter (interfaces), a stored function literal adapted to a stdlib callback signature (sorting-by-functions, its local type waits for M38), `return &local` as a box (structs) | T1 |
| T4 | 0032 decisions 1–2: shared-callable closures, shared capture by closures and `wg.Go`, Sync check; run/fail fixtures; tsan | — |
| T5 | 0032 decision 3: recursive closures (borrowing and owning), self-call loan rule; run/fail fixtures | — |
| T6 | 0032 decisions 4–6: `fmt` function values, `...ref[any]` argument rule, dynamic formatting behind values; `TestStdDifferentialFmt` value-call variant | — |
| T7 | Translator for 0032 (decision 7), manifest flips (mutexes, recursion, string-functions), docs, sanitize/tsan/fuzz, milestone acceptance | T2, T3, T4, T5, T6 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
