# Progress: M56-shared-captures

## Current State  (rewritten each session)
- Plan approved under the delegation (2026-12-05); design 0046 accepted. Next: T1 (inferred atomic sharing).

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): integers and bools are shared by inference as arc[atomic.T] (no behaviour difference, so no directive); other Copy types need //gbc:shared and lower to arc[mutex[T]] locked per statement (class 2, listed by -explain).
- 2026-12-05 (planning, delegated): rc[cell[T]] is not usable for captured variables: owning closures must be Send (checked: "owning closure cannot capture _n (type rc[cell[float64]])"), so every lowering is an arc of a Sync value.
- 2026-12-05 (planning, delegated): inferring the locked form was rejected (it would add run-time panics without a directive, against 0040 Q4).
- 2026-12-05 (planning, delegated): parallel subtests, maps/slices captured by owning closures, strings and returned iterators stay out of scope (0046 decisions 5, 6).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Checked the lowering by hand in GBC (escape-hatch files): arc(atomic.Int64) cloned into two owning closures and a goroutine works; arc(mutex(P)) with LockChecked/Unlock guards works; rc(cell) captured by an owning closure is rejected (Send); an arc captured by a returned iterator is rejected (lifetime). Reproduced the guard clone bug (scratch module: //gbc:shared sync Counter, inc stored in a slice, get).
