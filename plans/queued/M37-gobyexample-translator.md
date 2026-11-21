---
id: M37-gobyexample-translator
title: Go by Example corpus and translator gaps
status: queued
priority: 37
summary: Check in Go by Example as a translate-and-run corpus with a per-example status manifest, and fix the translator bugs and gaps it found in core-language examples
---

# M37: Go by Example corpus and translator gaps (draft)

Queued 2026-11-21 after running every example in
`testdata/gobyexample/examples` (Go by Example, Go 1.26.2) through
`gbc translate` (then `-clone -rc` when that failed), `gbc build` and a
comparison with `go run`. Results for the 84 programs (85 examples; `testing-and-benchmarking`
has no `main`):

| Result | Count | Examples |
|---|---|---|
| Same output as `go run` | 29 | atomic-counters, channel-buffering, channel-directions, channels, channel-synchronization, closing-channels, closures, constants, enums, errors, for, functions, hello-world, if-else, line-filters, methods, multiple-return-values, non-blocking-channel-operations, number-parsing, range-over-built-in-types, range-over-channels, recover, select, slices, sorting, strings-and-runes, values, variables, variadic-functions |
| Correct, output legitimately differs | 4 | command-line-arguments (needs arguments; with `a b c d` identical except argv[0]), exit (status 3; `go run` reports 1), waitgroups and worker-pools (goroutine scheduling order; same lines) |
| **Wrong output** | 1 | epoch: `fmt.Println(time.Now())` prints `{1795287401711758925 1264117584658682 true}` (GBC `time.Time` has no `String`) |
| Translator bug or gap (this plan) | 8 | generics, goroutines, interfaces, mutexes, recursion, sorting-by-functions, string-functions, structs (+ epoch above) |
| Language gaps | 6 | arrays, struct-embedding, pointers, custom-errors, range-over-iterators, maps (`clear`) → M38 |
| Standard library gaps | 35 | → M39 (time), M40 (files, processes), M41 (utility packages), M42 (reflection-based encoding), M34 (network) |
| Not runnable with plain `go run` | 1 | json (`encoding/json/v2` needs `GOEXPERIMENT=jsonv2`) |

## Goal
1. **Corpus.** Check the examples in as a test (`TestGoByExample`) with a
   manifest giving each example's expected status (`ok`, `ok-unordered`,
   `ok-args: ...`, or `rejected: <plan-id>`), so passing examples stay
   passing and each later milestone flips its entries.
2. **Bugs** (wrong or malformed output; maintenance-fix candidates):
   - **epoch:** printing a `time.Time` silently differs from Go. Either
     `time.Time` gets Go's `String` (M39) or the translator rejects
     printing it until then; a translation must never run with different
     output.
   - **generics with `-rc`:** the `BorrowMut`/`Release` rewrite of
     `lst.tail.next = &element[T]{val: v}` puts `; _r.Release()` inside
     the composite literal's parentheses
     (`rc(cell(element[T]{val: v}; _r.Release()))`), so the output does
     not parse.
3. **Translator gaps** in core-language code:
   - **goroutines:** `go f("goroutine")` where `f(from string)` became
     `f(from ref[string])`: a function started with `go` needs owned
     parameters (or the literal argument copied).
   - **interfaces:** `measure(r)` with `r` a struct value and
     `measure(g geometry)`: the translator boxes `r` (`_box_rect(...)`)
     but passes the box where `ref[geometry]` is expected.
   - **sorting-by-functions:** a function literal stored in a variable
     and passed to `slices.SortFunc` keeps `func(a, b string)`
     parameters, so it doesn't match `func(ref[string], ref[string]) int`.
   - **structs:** `p := person{...}; return &p` (a constructor returning
     a pointer to a local): should become an owned box.
   - **mutexes:** one closure (`doIncrement`) called from several
     goroutines: moved at the first use; needs sharing (a plain `func`
     that captures nothing owned, or `arc`).
   - **recursion:** `var fib func(int) int; fib = func(...) { ... fib(...) }`:
     "use of possibly uninitialized fib" and "cannot borrow fib as
     mutable more than once": a self-recursive closure could become a
     local named function when it captures nothing else.
   - **string-functions:** `var p = fmt.Println` ("fmt.Println can only
     be called directly"). This is the only problem in that example
     (checked: after inlining `p`, the output equals `go run`).
     `time` and `time-formatting-parsing` use the same alias.

## Open questions (resolve before activating)
- **Licensing.** Go by Example is CC BY 3.0: keep its LICENSE and
  attribution next to the corpus; is checking it in acceptable, or
  should the test fetch it at a pinned commit?
- **Corpus cost.** 86 translations plus builds ≈ several minutes; part
  of `make check` or a separate `make gobyexample` target?
- **Nondeterministic examples.** Compare sorted lines (waitgroups,
  worker-pools), skip time-dependent ones (epoch, tickers), feed
  arguments (command-line-arguments)? Exit status of `go run` vs the
  binary.
- **Which gaps need design:** function values of variadic `fmt`
  functions, sharing one closure between goroutines, and self-recursive
  closures may need GBC language decisions (0001); the rest are
  translator work.

Tasks are written when this plan is activated, not before.
