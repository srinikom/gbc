# Progress: M23-translator-lifetimes

## Current State  (rewritten each session)
- **Session:** 2026-11-16, implementation: T1 (45a2faf) and T2 (fba5d34) done. Borrowing structs live in `internal/translate/lifetimes.go`.
- **Next action:** T3 (rejection diagnostics for structs that cannot borrow); T4 is also ready.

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

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open)

## Plan change requests
- (none open)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-11-16, planning
- Probed `gbc translate` on `bench/go/tokenize.go` (5 rejections: sub-slice/pointer results and struct literals holding `buf[:]`/`lens[:]`) and on a scratch program (`find` returning `&xs[i]`/`nil`, `Server{cfg: &cfg}`): both rejected with "pointers into a value's storage cannot outlive a borrow".
- Wrote 0025, the plan and six tasks; approved.

### Session 2: 2026-11-16, implementation (T1)
- Added `internal/translate/lifetimes.go`: candidate structs (slice fields), qualification (every store borrows), field mutability (writes through `x.f[i]`, written results), method results derived from fields, lifetime parameters for stored slices.
- `bench/go/tokenize.go` translates to the hand-written `bench/tokenize.go`; new fixture `testdata/translate/lexer.go`; determinism check added to `TestTranslateRun`; corpus expectation updated.
- `make check` green.

### Session 3: 2026-11-16, implementation (T2)
- Pointer fields (`*T` to a type of this package) are borrowing candidates; stores must be `&place`. Field declarations become `ref[T, a]` / `mut[T, a]`; `&x` stores into a `mut` field become `mut(x)`.
- `checkMutCopies` rejects copies (assignments, returns, literals, sends) of structs with a `mut` field.
- New fixtures `testdata/translate/server.go`, `testdata/translate/fail/mutfield_copy.go`. `make check` green.
