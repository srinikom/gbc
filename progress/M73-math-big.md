# Progress: M73-math-big

## Current State  (rewritten each session)
**Closed 2026-12-06** (close-out under the human's delegation): all tasks done; full check and sanitize green on 1c05dae0; plan in plans/done/ with a retrospective.

- T1-T6 done (all tasks). math/big (Int, Rat, Float) and crypto/rand.Int/Prime ship with differential tests, fuzz targets, gocompat fixtures and a performance section. Remaining: full make check (coordinator) and close-out (planning session).
## Decisions  (append-only, one line each)
- 2026-12-06 (planning, delegated): first-gate survey on main be74110 with Go's sources in stdlib/gosrc/math/big: 120 errors, all but 4 from `Int` being inferred a borrowing struct, caused only by Karatsuba wrapping sub-slices of `z` in `&Int{abs: ...}` (natmul.go) and prime.go's `&Int{abs: n}`; the other 4 are globals (floatZero/ratZero assertions, threeOnce) and natconv's cacheBase10 table.
- 2026-12-06 (planning, delegated): `x := new(T).M()` with M returning its receiver fails today ("temporary value dropped while borrowed") and `p.f = p.f.M()` with a consuming M fails ("cannot move out of ... behind a reference"): 0070 decision 2 (bind temporary receivers) and decision 3 (`//gbc:take` in the library).
- 2026-12-06 (planning, delegated): the aliasing copy is hoisted before the statement only when nothing in the statement runs earlier that could change the receiver (calls whose arguments mention no variable are allowed): otherwise a translate error, never a silently stale copy.

- 2026-12-06 (T2): methods are never inferred as reference-result functions, so a method whose first result borrows the receiver but is not the receiver alone (SetString's (z, bool)) needs //gbc:result borrows(z); GBC references are never nil, so Go's nil-on-failure needs a library change (T3).
- 2026-12-06 (T2): recvBorrow in summaries is only a ref/mut result of the receiver's own type (an Unwrap returning ref[error] does not count): the receiver-result facts are about receiver-returning methods only.
- 2026-12-06 (T2): //gbc:unsupported methods are never inferred receiver-returning (their stripped body would vacuously qualify).
- 2026-12-06 (T3, delegated, 0070 decision 6): QuoRem/DivMod use `//gbc:result borrows(z, r)`: both results borrow both sources, as strict as the checker's single-source rule (testdata/fail/big_quorem_borrow.go); no per-result directive needed.
- 2026-12-06 (T3, delegated): Go's nil-on-failure results return the receiver (SetString, Float.Parse, ModInverse, Exp without inverse, ModSqrt, Rat.SetFloat64); `== nil` checks are type errors; Float.Int/Rat return a new value; Rat.Denom of a zero Rat sets the denominator (mut receiver).
- 2026-12-06 (T3): big.Int/Rat/Float are stdBoxed (a Go *big.Int is a box, as *os.File), so NewInt's result and a user's *big.Int parameter agree.
- 2026-12-06 (T3): a receiver-returning call passed to a borrowed parameter is passed as the borrow it is (no hoisted temporary); unexported methods count when resolving receiver-returning summaries (return z.norm()); nil-able receivers ref[T, nil] are keyed by T in summaries (funcKey) and stdcov.
- 2026-12-06 (T3, delegated, amends 0070 decision 1): calls before an aliasing call may mention variables of basic types (f.Mul(f, big.NewInt(i))): they cannot reach the receiver; pointers, slices, structs, func values and closures still refuse the copy.
- 2026-12-06 (T3): lowering skips the stale-directive re-translation (translatePkgs, StdPath): math/big's ~170 directives made lowering take over 10 minutes.
- 2026-12-06 (T3): Num/Denom results stay mutable borrows (exported pointer results are written-through results); reading both in one statement is a borrow error (documented).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none; the QuoRem/DivMod point was settled in T3 with borrows(z, r), see Decisions)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-06, planning (delegated)
- Survey re-run on be74110 (gbc check of the purego files): see Decisions. Scratch programs: `//gbc:recv own` on a `nat` method works today; `//gbc:result borrows(z)` on `Add` works but `new(Int).Add(a, b)` stored in a variable does not. Design 0070 written; plan approved and moved to plans/active; tasks T1-T6 written.

### Session: 2026-12-06, implementation (T1)
- T1: recvalias.go; run (gocompat), translate-fail, fail (index paths) and GBC-syntax fail fixtures; translate tests ok (6 min). Writing the gocompat fixture showed the class 2 difference: a method that writes its receiver and then reads the aliased argument (Go's z.Shift(z) gave [0 0], the copy [0 98]); documented in limitations, the fixture uses alias-safe methods as math/big does.

### Session: 2026-12-06, implementation (T2)
- T2: recvreturn.go, summary RecvResult/RecvBorrow (version 4), gocompat and translate-fail fixtures. TestLoweredCurrent (27 min) found tabwriter's unsupported Init inferred receiver-returning; fixed. T3 prep in scratch (see Current State).

### Session: 2026-12-06, implementation (T3, in progress)
- WIP commit: math/big sources with GBC (M73) edits in stdlib/gosrc/math/big (not yet in lower.Packages, not lowered); io.ByteScanner; translator initHost and resultWritten through returns; recv_return extended (if/switch init). go test ./internal/translate ok (243 s), TestLoweredCurrent ok (708 s), recv driver fixtures ok. Remaining errors: see Current State.

### Session: 2026-12-06, implementation (T3, continued)
- Rebased onto main 0371f4db (only docs/testing.md conflicted). math/big lowered completely after library edits (nat methods over views as free functions, own receivers for div/convertWords, //gbc:take on self-updates, nil results returning z, And/Or/Xor without swapping parameters, Exp with a nil-able m) and translator fixes (stdBoxed big types, receiver-returning calls as borrowed arguments, unexported receiver-returning methods in summaries, nil-able receiver keys, basic-typed variables in earlier calls, no stale check while lowering). TestStdDifferentialBigInt, fail fixture big_quorem_borrow, recv_return extended; translate (318 s) and lower (46 s) tests ok.
- T4: Rat/Float lowered with T3; TestStdDifferentialBigRat and TestStdDifferentialBigFloat (precisions 0..1000, six modes) equal go run's, sanitize ok. Num/Denom stay mutable borrows (documented in limitations).
- T5: crypto/rand util.go (Go's Int/Prime over math/big), TestStdDifferentialCryptoRandInt; fail/crypto_rand_int removed.
- T6: fuzz targets FuzzBigInt/IntText/Rat/Float (clean; inputs with huge exponents or Exp moduli over 4096 bits skipped: slow, not wrong), gocompat big_factorial/big_rat/big_float_consts, docs/performance.md (GBC 1.5-3x Go's pure-Go build), docs.
- Rebased T3-T6 onto main 886dc7cb (M75): conflicts in lower.go/stdsig.go package lists, stdBoxed, twins.go and stdcov (main's M87 already keyed ref[T, nil]; kept main's), docs/testing.md counts (run 227, fail 122/478), gbc_vs_go, stdlib-coverage (regenerated: 113 packages), ROADMAP (regenerated). Main already had strconv.AppendInt/AppendUint: M73's copies dropped. After the rebase: full re-lowering unchanged except strconv; go test ./internal/translate ok (296 s), ./stdlib/lower ok, ./scripts/stdcov ok; the M73 driver tests, fixtures, FuzzBig seeds and TestNoGCDependencies pass; make sanitize (big tests, crypto rand int, big_ and recv_return fixtures) ok (211 s).
- 2026-12-06 — close-out: plan moved to plans/done/, retrospective written (coordinator).
