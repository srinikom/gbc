# 0022 — Deferred calls in loops and deferred function values

Status: implemented (M20). Builds on 0004 (deferred literals), 0009
(panics), 0018 (`goto` loops), 0020 (named results).

## Motivation

Go programs defer inside loops (`for _, f := range files { ...; defer
cleanup(f) }`), defer function values (`undo := setup(); defer undo()`),
and use `goto` loops. GBC rejected all three: every defer statement had one
static slot (a flag plus argument locals), so it could run at most once
per call.

## Semantics

* A defer statement may run any number of times. As in Go, the function
  value and arguments are evaluated when the defer statement runs, and
  all deferred calls of the call run in reverse order of registration (one
  LIFO across all defer statements of the function) when the function
  returns normally or unwinds.
* **Ownership.** Arguments are moved (or copied, for Copy types) into the
  deferred call when the defer statement runs; each recorded value is
  destroyed exactly once, after its call. `defer use(r)` in a loop moves
  `r` on the first iteration: the second is `use of moved value: r`.
* **Function values** (`defer f()`, `defer cleanup(x)` with `cleanup` a
  `func` or `*func` value) are moved into the deferred call like an
  argument: Go evaluates the function value at the defer statement.
  Function literals keep the 0004 rule: the literal is created when the
  call runs at exit and borrows its captures only then.
* **Borrows.** A deferred call keeps the borrows of its arguments until it
  runs at function exit. In a loop, every iteration adds its borrows:
  `defer bump(mut(x))` in a loop is a second exclusive borrow of `x` on
  the second iteration; `defer show(&xs[i])` keeps `xs` borrowed, so a
  later `xs = append(xs, 3)` is rejected; a variable declared in the loop
  body cannot be borrowed by a deferred call (`v does not live long
  enough`). Diagnostics say the borrow is held "by a deferred call, which
  keeps the borrow until it runs at function exit".
* **Captures of deferred literals** must be alive at function exit. A
  literal deferred in a loop cannot use the loop's per-iteration
  variables; pass them as arguments (Go's pre-1.22 idiom, which also
  prints the same values under Go 1.22):

  ```go
  for i := 0; i < 3; i++ {
  	defer func() { fmt.Println(i) }()      // error[translate]: cannot translate: deferred function literal uses i, which may be uninitialized or already destroyed when the deferred call runs at function exit; pass it as an argument instead: defer func(i int) { ... }(i)
  	defer func(i int) { fmt.Println(i) }(i) // ok
  }
  ```
* Panics: a panic in the middle of a loop runs every recorded call
  (including those of earlier iterations) while unwinding; a deferred
  call may recover, and named results are returned (0020). A panic raised
  by a deferred call is handled as before (0009); the remaining recorded
  calls still run.
* Deferred calls of interface methods and of variadic functions remain
  unsupported (unchanged: 0019 explains the variadic case).

## Implementation

* Types: the loop restriction is lifted; `Info.LoopDefers` marks defer
  statements inside a `for`/`range` body or a `goto`-formed loop.
* IR: a function containing such a statement keeps **all** its deferred
  calls in one run-time list (a local of the internal type `DeferList`),
  so ordering across statements is exact. `DeferPush` moves the function
  value and arguments into a new record tagged with the defer statement;
  every exit and every landing block **drains** the list: `DeferTop`
  reads the newest tag (0 when empty, which also frees the storage),
  `DeferPop` moves the record's values back into the statement's slots,
  and the statement's call runs, in a loop. Functions without loop defers
  keep the static flags: no cost.
* A drain has one branch per defer statement. `pruneDrains` removes the
  branches whose records cannot be in the list at that drain (no path
  from a push of that statement to the drain, following normal and unwind
  edges; from the push's own block, the unwind edge counts only if a
  later statement may panic). This keeps the analyses precise: a deferred
  literal's captures are only required where its record may exist.
* Borrow checking: the list local is a loan holder like a scoped
  `sync.WaitGroup`. A push adds the arguments' loans to it, a pop gives
  them to the slots, and the list is *read* (not overwritten) by every
  list operation, so it stays live — and its loans with it — from the
  first push to the end of the drain on every path, including the
  unwinding paths of later panics. Temporaries of a deferred call end
  with it, so one round of a drain loop does not carry loans into the
  next.
* Runtime (`gbc_rt.h`): `gbc_dlist` is a byte stack of records (values
  padded to 16 bytes, then a `{tag, size}` header), grown by doubling
  from 256 bytes; `gbc_dl_push`, `gbc_dl_top`, `gbc_dl_pop`. The C record
  type is a struct of the statement's slot types.

* Translator: a deferred call in a loop whose argument would be borrowed
  from a hoisted temporary becomes `defer func(_t1 T) { f(&_t1) }(_t1)`:
  the temporary is moved into the deferred call. A loop-local *variable*
  borrowed by a deferred call is still rejected (`does not live long
  enough`); it would need a clone.

## Cost

`bench/deferloop.go` (same source for both compilers): 1M calls of a
function deferring 16 calls in a loop, then 5M calls of a function with
three static defers. GBC 0.13 s, Go 4.1 s (Go allocates a defer record and
an escaping closure per loop defer; GBC pushes onto one amortized buffer
per call). The static-defer half is unchanged in GBC.

## Limitations

* Every deferred call's borrows in a function with a loop defer are
  released only when the whole list has drained (the drain is a loop, so
  the checker cannot tell which records are already gone). A deferred
  literal that mutates data another deferred call of the same function
  borrows is rejected even when, in Go, the borrowing call ran first.
* Deferring the same non-Copy function value twice (e.g. in a loop) is a
  use after move; create the closure inside the loop.

## Tests

* `testdata/run/defer_loop.go` (`// gocompat`): LIFO across statements,
  early return, `break`/`continue` and labeled `continue`, nested loops,
  `goto` loops, ranges, a panic in the middle of a loop recovered with
  named results, function values, defers in function literals.
* `testdata/run/defer_loop_drop.go`: 5000 pending records (list growth),
  values destroyed once after their calls, panics with pending records,
  owned closures, borrows of outer data.
* `testdata/fail/defer_loop.go`: body variables, captured loop
  variables, repeated exclusive borrows (also in a `goto` loop), moves,
  growth of a borrowed slice, a moved function value.
