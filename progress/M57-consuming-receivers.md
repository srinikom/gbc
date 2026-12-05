# Progress: M57-consuming-receivers

## Current State  (rewritten each session)
- Plan approved under the human's delegation (2026-12-05); design 0044 accepted. All tasks todo.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): consuming receivers by the directive //gbc:recv own (value receivers only), not inferred from the body.
- 2026-12-05 (planning, delegated): a consuming method cannot implement an interface method (GBC already rejects; the translator words it in Go terms).
- 2026-12-05 (planning, delegated): owning method values inferred from escape, as function literals; Copy receiver of a pointer method rejected when sharing is observable.
- 2026-12-05 (planning, delegated): go v.M() of a value receiver becomes go (&v.M)(...); pointer receivers stay rejected.
- 2026-12-05 (planning, delegated): sort.Sort(byAge(people)) via a new GBC borrow conversion mut[T](r)/ref[T](r); move-and-restore rejected (differs under recovered panics).
- 2026-12-05 (planning, delegated): sort.Reverse out of scope (needs an interface holding a borrow).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Wrote 0044, the plan and tasks; moved the plan to plans/active/.
