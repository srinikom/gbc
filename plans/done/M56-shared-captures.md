---
id: M56-shared-captures
title: Captured variables shared between closures in Go source
status: done
approved: 2026-12-05
shipped: 2026-12-05
priority: 4
summary: Go code that shares a changing captured variable between closures, goroutines and the enclosing function compiles with Go's behaviour; integer and bool variables are shared as inferred atomics, other Copy types with //gbc:shared (a locked arc[mutex[T]]), instead of the capture-copy rejection (0046)
---

# M56: Captured variables shared between closures

Queued 2026-12-04 (human, reviewing the M53 T8 findings); planned and approved
2026-12-05 under the human's delegation.


## Retrospective
Closed 2026-12-05 (close-out under the human's delegation of 2026-12-05).
- **Shipped:** captured integers and bools that Go shares become shared atomics by inference (T1); `//gbc:shared` on other captured Copy locals makes them `arc[mutex[T]]` (T2); owning closures get their own `//gbc:shared sync` handle (T3); docs and corpus re-measure (T4). Design 0046.
- **Results:** run fixtures matching `go run`, sanitize and tsan green; full test suite green on the merge at f0b9ea5.
- **Surprises:** nested closures were copying where Go shares (`12 21` vs `22 23`); now treated like loop closures (stricter only). The cheaper `rc[cell[T]]` cannot be used: stored closures must be Send.
- **Follow-ups:** a `//gbc:shared sync` value read in an `if`/`for`/`switch` condition holds its lock over the whole statement (re-lock panics where Go works; in limitations). Captured maps, slices and strings, parallel subtests and returned iterators are out of scope.
- Commits: `git log --grep '^M56-shared-captures'`.

## Background
An escaping function literal (returned, stored, appended) becomes an
owning closure, and a goroutine's literal outside the `wg.Go` form
takes what it uses; both get their own copy of a captured Copy
variable, where Go shares the variable. Until 2026-12-04 such programs
compiled and printed other values (`fs := []func(){func() { n++ }};
fs[0](); fmt.Println(n)`: Go 1, GBC 0). Maintenance fixes df3736b and
338581a reject them (`internal/translate/capturecopy.go`,
`testdata/translate/fail/capture_copy.go`). No directive expresses the
sharing: `//gbc:shared` on a variable (M53 P5) takes only maps and
slices, and the struct workaround (a pointer to a `//gbc:shared sync`
struct captured by two closures) fails with "cannot clone value of
type guard[...]".

## Goal
Go code that shares a changing captured variable between closures,
goroutines and the enclosing function compiles with Go's behaviour:
integer and bool variables (the common case: counters, flags) without
a directive, other Copy types with `//gbc:shared`. The rejection stays
for code without the directive, with the directive named.

## Design
[0046-shared-captures](../../docs/design/0046-shared-captures.md)
(`Status: accepted`, delegated). Summary: integer and bool locals the
capture-copy rule rejects become `arc[atomic.T]` (inferred, class 1:
no behaviour difference); other Copy locals with `//gbc:shared` become
`arc[mutex[T]]` locked once per statement (class 2, listed by
`-explain`); every copying literal gets a clone of the handle declared
before the statement that creates it.

## Decided (2026-12-05, delegated)
- **Directive or inference:** both. Inference for integers and bools,
  lowered to atomics, which behave as Go does (no class 2 difference,
  so 0040 Q4's "the directive is the acknowledgement" does not apply).
  A directive (`//gbc:shared` on the variable) for other Copy types,
  whose lowering locks (a class 2 difference the directive
  acknowledges). Inferring the locked form was rejected: it would add
  run-time panics without a directive.
- **Thread safety:** owning closures must be Send (an owning closure
  may run on another goroutine), so `rc[cell[T]]` cannot be used for
  any copying literal; both lowerings are `arc` of a Sync value (an
  atomic, or a mutex). Reads outside the closures go through the same
  atomic operations or take the lock for their statement. The GBC
  checker verifies Send/Sync; nothing is trusted.
- **The guard clone bug:** here (T3), since the struct workaround is
  this milestone's neighbour; if its cause is outside the translator,
  it is recorded in limitations instead.
- **Loops:** each iteration's closure clones the one handle of a
  variable declared outside the loop (all share it, as in Go); a
  variable declared in the body is per iteration, as in Go.
- **Parallel subtests** (`RunOwned`, M52 T6): unchanged, out of scope
  (parallel.go keeps its own capture check).

## Constraints
- No borrow-checker or Send/Sync rule changes; the translator emits GBC
  the checker already accepts.
- The rejection stays for every case not lowered (other Copy types
  without the directive, unsupported uses: `&n`, multi-value
  assignments, parameters, returned iterators), with a message naming
  the variable and the fix.
- Deterministic output: handles and guards named and inserted in source
  order.
- Do not rewrite `ecosystem/manifest.txt` (M61 owns it in this round);
  report corpus numbers in Progress.

## Out of scope
Maps and slices (`//gbc:shared`, P5) captured by owning closures;
strings and other non-Copy captured variables written by a closure and
used afterwards; parallel subtests; atomics for small integer types.

## Acceptance (milestone)
- `testdata/translate/fail/capture_copy.go` keeps only the cases 0046
  still rejects (messages name `//gbc:shared`); a translate fixture and
  a Go-syntax run fixture (`// gocompat`) cover decisions 1-4 (counter
  pair, loop closures, goroutine, nested literal, `//gbc:shared` float
  and struct, `wg.Go` sharing), leak-free and identical to `go run`.
- `make tsan` (or `make sanitize`) clean for the goroutine run fixture.
- `-explain` lists `//gbc:shared` on a variable with the lock wording;
  inferred atomics list nothing.
- 0046 `Status: implemented (M56)`; directives.md, limitations.md,
  testing.md updated; ecosystem tests of `cenkalti/backoff/v4` and
  `spf13/pflag` re-measured (numbers in Progress).

## Tasks
[M56-shared-captures.tasks.yaml](M56-shared-captures.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | Inferred atomic sharing of integer and bool captured locals (0046 decisions 1, 2, 4, 5): handles cloned for copying literals, uses rewritten; fixtures | — |
| T2 | `//gbc:shared` on Copy-typed locals: `arc[mutex[T]]` with per-statement `LockChecked` guards (decision 3); rejection names the directive; `-explain`; fixtures | T1 |
| T3 | The "cannot clone value of type guard[...]" bug with `//gbc:shared sync` struct pointers captured by two closures (decision 7) | — |
| T4 | Docs (0046 implemented, directives, limitations, testing) and ecosystem re-measurement of backoff and pflag tests | T1, T2, T3 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
