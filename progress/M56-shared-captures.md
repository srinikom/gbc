# Progress: M56-shared-captures

## Current State  (rewritten each session)
- T1 done (inferred atomic sharing of captured integers and bools). Next: T2 (//gbc:shared on other Copy locals, arc[mutex[T]]), T3 (guard clone bug), T4 (docs, ecosystem).

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): integers and bools are shared by inference as arc[atomic.T] (no behaviour difference, so no directive); other Copy types need //gbc:shared and lower to arc[mutex[T]] locked per statement (class 2, listed by -explain).
- 2026-12-05 (planning, delegated): rc[cell[T]] is not usable for captured variables: owning closures must be Send (checked: "owning closure cannot capture _n (type rc[cell[float64]])"), so every lowering is an arc of a Sync value.
- 2026-12-05 (planning, delegated): inferring the locked form was rejected (it would add run-time panics without a directive, against 0040 Q4).
- 2026-12-05 (planning, delegated): parallel subtests, maps/slices captured by owning closures, strings and returned iterators stay out of scope (0046 decisions 5, 6).
- 2026-12-05 (T1): an enclosing function literal counts as a loop in the capture-copy rule (each call creates another closure); found while writing the nested-literal fixture (Go 22 23, GBC would have printed 12 21). Stricter only: more programs rejected or (integers, bools) shared.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Checked the lowering by hand in GBC (escape-hatch files): arc(atomic.Int64) cloned into two owning closures and a goroutine works; arc(mutex(P)) with LockChecked/Unlock guards works; rc(cell) captured by an owning closure is rejected (Send); an arc captured by a returned iterator is rejected (lifetime). Reproduced the guard clone bug (scratch module: //gbc:shared sync Counter, inc stored in a slice, get).

### Session: 2026-12-05, implementation (delegated)
- T1: sharedcaptures.go; capturecopy.go collects rejections per variable and hands them to planSharedCaptures; genAtomicUse (globals.go) takes the handle name. A racy first version of the run fixture (four goroutines incrementing without synchronization, wg pattern) was rejected by the checker as two mutable borrows (the wg.Go form borrows; Go itself races there): rewritten with a token channel.
