# Progress: M73-math-big

## Current State  (rewritten each session)
- Plan approved 2026-12-06 under the human's delegation (0070, tasks T1-T6); the receiver-aliasing rule is the human's.
- Next: T1 (receiver-aliasing copies in the translator).

## Decisions  (append-only, one line each)
- 2026-12-06 (planning, delegated): first-gate survey on main c63696e with Go's sources in stdlib/gosrc/math/big: 120 errors, all but 4 from `Int` being inferred a borrowing struct, caused only by Karatsuba wrapping sub-slices of `z` in `&Int{abs: ...}` (natmul.go) and prime.go's `&Int{abs: n}`; the other 4 are globals (floatZero/ratZero assertions, threeOnce) and natconv's cacheBase10 table.
- 2026-12-06 (planning, delegated): `x := new(T).M()` with M returning its receiver fails today ("temporary value dropped while borrowed") and `p.f = p.f.M()` with a consuming M fails ("cannot move out of ... behind a reference"): 0070 decision 2 (bind temporary receivers) and decision 3 (`//gbc:take` in the library).
- 2026-12-06 (planning, delegated): the aliasing copy is hoisted before the statement only when nothing in the statement runs earlier that could change the receiver (calls whose arguments mention no variable are allowed): otherwise a translate error, never a silently stale copy.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-06, planning (delegated)
- Survey re-run on c63696e (gbc check of the purego files): see Decisions. Scratch programs: `//gbc:recv own` on a `nat` method works today; `//gbc:result borrows(z)` on `Add` works but `new(Int).Add(a, b)` stored in a variable does not. Design 0070 written; plan approved and moved to plans/active; tasks T1-T6 written.
