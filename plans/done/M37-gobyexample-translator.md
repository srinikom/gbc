---
id: M37-gobyexample-translator
title: Go by Example corpus, shared closures and translator gaps
status: active
approved: 2026-11-21
priority: 37
summary: Go by Example checked in as a translate-and-run corpus with a status manifest; shared-callable and recursive closures and fmt function values in GBC (0032); the translator bugs and gaps the corpus found
---

# M37: Go by Example corpus, shared closures and translator gaps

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
