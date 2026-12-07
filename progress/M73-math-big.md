# Progress: M73-math-big

## Current State  (rewritten each session)
- T1, T2 done. T3 in progress (uncommitted in the worktree): Go 1.26.2's math/big in stdlib/gosrc/math/big with GBC (M73) edits (allocating stack, Karatsuba in nats, prime.go Ints owning words, arith_inplace.go helpers, cacheBase10 per conversion, no threeOnce/floatZero/ratZero, fmt.Formatter/Scanner in fmt_go.go (!gbc), //gbc:recv own on nat methods returning nat, alias/same false, pointer-identity tests removed, aliasing chains split); io.ByteScanner added to GBC io; translator: temporaries in if/switch/for init bound before the header (initHost), a receiver-returning call returned from a receiver-returning method whose result is written is written (resultWritten).
- After the view helpers (natCmp, natNorm, natBitLen, ... over []Word): `go run ./stdlib/lower math/big` reports 74 errors (37 in nat/Int, the rest Float/Rat); earlier count ~90, classes: (1) read-only nat methods (cmp, bitLen, norm, isPow2, trailingZeroBits, bytes) called on views (sub-slices, view parameters) — plan: free functions over []Word at those call sites; (2) multi-result or nil-returning methods returning z (QuoRem, DivMod, Exp, ModInverse, ModSqrt, setFromScanner, scan) — need //gbc:result borrows(z) and nilable results; (3) `p = p.sqr(stk, p)`-style moves and `return z[:0]` of non-owned nats; (4) Float/Rat (T4): ErrNaN panic values, math.Frexp/Ldexp and strconv.AppendInt missing from GBC's stdlib, Rat.Num/Denom returning &x.a.
## Decisions  (append-only, one line each)
- 2026-12-06 (planning, delegated): first-gate survey on main c63696e with Go's sources in stdlib/gosrc/math/big: 120 errors, all but 4 from `Int` being inferred a borrowing struct, caused only by Karatsuba wrapping sub-slices of `z` in `&Int{abs: ...}` (natmul.go) and prime.go's `&Int{abs: n}`; the other 4 are globals (floatZero/ratZero assertions, threeOnce) and natconv's cacheBase10 table.
- 2026-12-06 (planning, delegated): `x := new(T).M()` with M returning its receiver fails today ("temporary value dropped while borrowed") and `p.f = p.f.M()` with a consuming M fails ("cannot move out of ... behind a reference"): 0070 decision 2 (bind temporary receivers) and decision 3 (`//gbc:take` in the library).
- 2026-12-06 (planning, delegated): the aliasing copy is hoisted before the statement only when nothing in the statement runs earlier that could change the receiver (calls whose arguments mention no variable are allowed): otherwise a translate error, never a silently stale copy.

- 2026-12-06 (T2): methods are never inferred as reference-result functions, so a method whose first result borrows the receiver but is not the receiver alone (SetString's (z, bool)) needs //gbc:result borrows(z); GBC references are never nil, so Go's nil-on-failure needs a library change (T3).
- 2026-12-06 (T2): recvBorrow in summaries is only a ref/mut result of the receiver's own type (an Unwrap returning ref[error] does not count): the receiver-result facts are about receiver-returning methods only.
- 2026-12-06 (T2): //gbc:unsupported methods are never inferred receiver-returning (their stripped body would vacuously qualify).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- Open design point (not soundness; to decide in T3): `QuoRem(x, y, r) (*Int, *Int)` and `DivMod(x, y, m) (*Int, *Int)` return two pointers, one borrowing the receiver and one borrowing the parameter r/m. `//gbc:result borrows(z, r)` makes each result borrow both sources (two mut borrows of each), which the checker is expected to reject; per-result sources (`borrows(z), borrows(r)`) would need a directive extension. Next session: try borrows(z, r) first; if rejected, propose per-result sources in 0070 (a translator/directive change) rather than changing the API.

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-06, planning (delegated)
- Survey re-run on c63696e (gbc check of the purego files): see Decisions. Scratch programs: `//gbc:recv own` on a `nat` method works today; `//gbc:result borrows(z)` on `Add` works but `new(Int).Add(a, b)` stored in a variable does not. Design 0070 written; plan approved and moved to plans/active; tasks T1-T6 written.

### Session: 2026-12-06, implementation (T1)
- T1: recvalias.go; run (gocompat), translate-fail, fail (index paths) and GBC-syntax fail fixtures; translate tests ok (6 min). Writing the gocompat fixture showed the class 2 difference: a method that writes its receiver and then reads the aliased argument (Go's z.Shift(z) gave [0 0], the copy [0 98]); documented in limitations, the fixture uses alias-safe methods as math/big does.

### Session: 2026-12-06, implementation (T2)
- T2: recvreturn.go, summary RecvResult/RecvBorrow (version 4), gocompat and translate-fail fixtures. TestLoweredCurrent (27 min) found tabwriter's unsupported Init inferred receiver-returning; fixed. T3 prep in scratch (see Current State).

### Session: 2026-12-06, implementation (T3, in progress)
- WIP commit: math/big sources with GBC (M73) edits in stdlib/gosrc/math/big (not yet in lower.Packages, not lowered); io.ByteScanner; translator initHost and resultWritten through returns; recv_return extended (if/switch init). go test ./internal/translate ok (243 s), TestLoweredCurrent ok (708 s), recv driver fixtures ok. Remaining errors: see Current State.
