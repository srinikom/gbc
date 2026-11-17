# Progress: M23-translator-lifetimes

## Current State  (rewritten each session)
- **Closed 2026-11-16** (planning session, close-out): plan moved to `plans/done/`, retrospective in the plan; all decisions marked "human to confirm" were confirmed.

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): one lifetime parameter per translated struct (0025 decision 1).
- 2026-11-16 (planning, human): mixed-ownership and nil-able fields are rejected with a diagnostic; no automatic `-rc` (0025 decision 5).
- 2026-11-16 (planning, human): elided signatures for pointer-returning functions; named lifetimes only where needed (0025 decision 3).
- 2026-11-16 (planning, human): nil-able element-pointer results become `(int, bool)` index results (0025 decision 4). An earlier `(ref, bool)` suggestion was withdrawn: the callee has no valid reference to return with `false`.

- 2026-11-16 (T1, human to confirm): a method result written through by a caller is `mut[T]` / `mutview[T]` with the receiver's elided lifetime, not `mut[T, a]`: GBC rejects returning a named-lifetime exclusive reference through a `mut[S[a]]` receiver (two calls would alias). Noted in 0025 decision 2.
- 2026-11-16 (T1): a slice parameter stored into a borrowing field of the receiver (`l.src = src`) takes the struct's lifetime (`view[T, a]`); without it GBC rejects the store.
- 2026-11-16 (T1): a struct qualifies only when its type name appears in literals and receivers alone; other uses (parameters, fields, elements, `var s S`, `&S{}`) keep today's translation until T3 adds diagnostics.

- 2026-11-16 (T2): a pointer field is mutable (`mut[T, a]`) when written through by assignment/`++` or by calling a method whose receiver is inferred `mut` through it; the latter is decided after mode inference (`upgradeMutCalls`).
- 2026-11-16 (T2): with one lifetime per struct, any use of a struct with a `mut[T, a]` field keeps its loan alive, so `fmt.Println(a.label, st.total)` is rejected; the fixture reads them in separate statements. Counted for T6's imprecision measurement.

- 2026-11-16 (T3): stores are owning, borrowing or neutral. Neutral stores (a field re-sliced from itself, a slice parameter, a local slice used for the last time) follow what the struct becomes; a local slice used again later borrows. Without this, owning structs like `basics` Stack (`s.items = s.items[:n]`) and calc's `&Parser{toks: toks}` were misread as borrowing.
- 2026-11-16 (T3, beyond 0025's list): a borrowing struct used as a parameter or result type of a function, or as a value field of another struct, is rejected too ("cannot be passed to or returned from a function"); receivers are allowed. Functions taking `*S` could get a named lifetime later.
- 2026-11-16 (T3): with `-clone`, a struct whose only problems concern slice fields falls back to today's cloning translation.

- 2026-11-16 (T4): reference results apply to functions only (methods are covered by T1's borrowing structs), need at least one sub-slice or address among the returns (a function returning only its parameter keeps passing ownership), and skip functions whose source parameters are stored elsewhere. Uses of a source parameter inside the returns count as reads for mode inference; the required mode (view/ref, or mutview/mut when a caller writes through the result) covers them.
- 2026-11-16 (T4): the narrowed lifetime is the first of `a`..`z` that is not a parameter name (GBC accepts a lifetime named like a parameter, but it reads badly).

- 2026-11-16 (T5): `fail/pointers.go` (M14) held only the `find` case that now translates; it was replaced by `fail/search.go` with the forms decision 4 rejects.
- 2026-11-16 (T5): rewritten names are `i`/`ok`, then `i2`/`ok2`, …, unique per function (names used anywhere in the function or at package level are skipped), so two `:=` rewrites in one block never collide.
- 2026-11-16 (T5): a pointer-receiver method call through the result (`p.bump(n)`) counts as a write, so a caller's parameter passed as the slice becomes a `mutview`.

- 2026-11-16 (T6): corpus programs still rejected: `spawn` (every goroutine writes one shared slice; real aliasing, GBC's `split` would be needed) and `rctree` without `-rc` (translates with `-rc`).
- 2026-11-16 (T6, for M24/M26 planning): rejections caused by one-loan-set-per-local imprecision (0008) over the corpus and the M23 fixtures: **1**. `server.go` first read `fmt.Println(a.label, st.total, st.max)` while `a := Counter{stats: mut(st)}`; the use of the plain field `a.label` keeps `a`'s loan on `st` alive, so the read of `st` is rejected. The fixture now prints in two statements. No corpus program hit it (they translate, or fail for other reasons).
- 2026-11-16 (close-out, human): every decision above marked "human to confirm" is confirmed.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open)

## Plan change requests
- (none open)

## Blockers
- (none)

## Log  (compacted at close-out, 2026-11-16)
- 7 sessions on 2026-11-16: one planning session (design and plan approved), one implementation session per task, close-out. Per-task details: the evidence in `plans/done/M23-translator-lifetimes.tasks.yaml` and the commits listed in the plan's retrospective.
