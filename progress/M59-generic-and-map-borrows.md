# Progress: M59-generic-and-map-borrows

## Current State  (rewritten each session)
- Planned and approved 2026-12-05 under the human's delegation (design 0045). Next: T1.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): lifetimes follow type parameters in every generic declaration the translator writes; Go callers never name lifetimes (0045 decisions 1-4).
- 2026-12-05 (planning, delegated): map-entry results only through //gbc:result borrows(x), for pointer and slice values; the borrow freezes the whole map as 0007 already checks; struct-valued entries have no Go form (0045 decisions 6-8).
- 2026-12-05 (planning, delegated): a missing key panics at the return (GBC references are never nil); safe, documented as a difference from Go.
- 2026-12-05 (planning, delegated): //gbc:any T pins a type parameter's constraint any; inference from use not chosen (libraries have no instantiations).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Probed the translator (generic borrowing structs and local entry borrows already lower; the directives and entry results do not); wrote 0045, the plan and tasks; moved the plan to plans/active/.
