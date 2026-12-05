# Progress: M59-generic-and-map-borrows

## Current State  (rewritten each session)
- Planned and approved 2026-12-05 under the human's delegation (design 0045).
- T1 done (generic //gbc:borrows, generic constructors, generic //gbc:result), T2 done (map-entry and box/slice-field results under //gbc:result), T3 done (//gbc:any), T4 done (gbcsyntax rescan and conversion, doc sweep). All tasks done; ready for close-out by the coordinator.
- Left for the coordinator: full `make check` on merge.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): lifetimes follow type parameters in every generic declaration the translator writes; Go callers never name lifetimes (0045 decisions 1-4).
- 2026-12-05 (planning, delegated): map-entry results only through //gbc:result borrows(x), for pointer and slice values; the borrow freezes the whole map as 0007 already checks; struct-valued entries have no Go form (0045 decisions 6-8).
- 2026-12-05 (planning, delegated): a missing key panics at the return (GBC references are never nil); safe, documented as a difference from Go.
- 2026-12-05 (planning, delegated): //gbc:any T pins a type parameter's constraint any; inference from use not chosen (libraries have no instantiations).
- 2026-12-05 (T1): a lifetime named like a type parameter of a //gbc:borrows struct or of its generic constructor is an error at the directive ("rename one"), like the M55 rule for constructor parameters.
- 2026-12-05 (T2): slice and array elements holding a box or a slice of the //gbc:result source (x.items[i] with items []*T) are data of the source too: the same lowering as map entries, checked by the same checker rules.
- 2026-12-05 (T2): returning a box or slice field of the source (return r.current, return b.data) now lowers to &*e / e[:]; before it failed to compile (a translator bug found while probing).
- 2026-12-05 (T4): gbcsyntax cases whose checker message Go input never reaches (the translator rejects first) stay in gbcsyntax even when a Go form exists, so no checker rejection loses its test.
- 2026-12-05 (T3): //gbc:any is an API pin on exported declarations (never stale), like //gbc:param.

## Bugs found, not fixed (outside M59's scope)
- Translator: a //gbc:borrows constructor called with a parameter of the calling function (func f(ws []W) { it := NewIter(ws) ... }) makes that parameter owned, so the caller's slice is "used after it was moved" (generic or not). Worked around in run/generic_borrows.go. Candidate for M61.
- Translator: the advice "(add //gbc:clone above line N ...)" is appended to moves of a type parameter constrained by any, which can be neither taken nor cloned (seen with //gbc:any).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Probed the translator (generic borrowing structs and local entry borrows already lower; the directives and entry results do not); wrote 0045, the plan and tasks; moved the plan to plans/active/.

### Session: 2026-12-05, implementation (T1-T3)
- T1: directives on generic declarations; translate, run (gocompat), fail, types, translate/fail and adversarial fixtures; docs.
- T2: map-entry results; run (gocompat, sanitized), translate, fail and adversarial fixtures; 0007 amendment; docs.
- T3: //gbc:any; directive validation and test, translator pin, stale rule, fail, translate/fail and gosrc stale fixtures; docs.

### Session: 2026-12-05, implementation (T4)
- Rescanned gbcsyntax; moved Zero and the generic source-append case to Go, added translate/fail/generic_borrows_storage.go, headers record why the rest stays; Recent (box element of a slice field) added to the map-entry fixtures; README and testing.md.
- 2026-12-05 — close-out: plan moved to plans/done/, retrospective written (coordinator).
