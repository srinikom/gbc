# Progress: M73-math-big

## Current State  (rewritten each session)
- Plan approved 2026-12-06 under the human's delegation (0070, tasks T1-T6); the receiver-aliasing rule is the human's.
- T1 done (receiver-aliasing copies, recvalias.go); T2 done (receiver-returning methods, temporary receivers, summary version 4).
- Next: T3 (nat and Int). Prepared in scratch, not yet in the tree: Go 1.26.2's math/big with the stack allocating, Karatsuba in nats, prime.go's Ints owning their words, in-place arith helpers (arith_inplace.go), cacheBase10 rebuilt per conversion, threeOnce/floatZero/ratZero removed, fmt.Formatter/Scanner methods in a !gbc file, //gbc:recv own on nat methods returning nat.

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
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-06, planning (delegated)
- Survey re-run on c63696e (gbc check of the purego files): see Decisions. Scratch programs: `//gbc:recv own` on a `nat` method works today; `//gbc:result borrows(z)` on `Add` works but `new(Int).Add(a, b)` stored in a variable does not. Design 0070 written; plan approved and moved to plans/active; tasks T1-T6 written.

### Session: 2026-12-06, implementation (T1)
- T1: recvalias.go; run (gocompat), translate-fail, fail (index paths) and GBC-syntax fail fixtures; translate tests ok (6 min). Writing the gocompat fixture showed the class 2 difference: a method that writes its receiver and then reads the aliased argument (Go's z.Shift(z) gave [0 0], the copy [0 98]); documented in limitations, the fixture uses alias-safe methods as math/big does.

### Session: 2026-12-06, implementation (T2)
- T2: recvreturn.go, summary RecvResult/RecvBorrow (version 4), gocompat and translate-fail fixtures. TestLoweredCurrent (27 min) found tabwriter's unsupported Init inferred receiver-returning; fixed. T3 prep in scratch (see Current State).
