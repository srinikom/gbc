# Progress: M56-shared-captures

## Current State  (rewritten each session)
- All tasks done: T1 72ca61f (atomics), T2 cd7fc3a (//gbc:shared locked), T3 5eb72df (guard clone bug), T4 (docs, ecosystem). Left for the coordinator: full make check on merge, manifest flips for the backoff/pflag tests (corpus run, M61: tests:blocked:errors-as and tests:blocked:global-mutation), close-out.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): integers and bools are shared by inference as arc[atomic.T] (no behaviour difference, so no directive); other Copy types need //gbc:shared and lower to arc[mutex[T]] locked per statement (class 2, listed by -explain).
- 2026-12-05 (planning, delegated): rc[cell[T]] is not usable for captured variables: owning closures must be Send (checked: "owning closure cannot capture _n (type rc[cell[float64]])"), so every lowering is an arc of a Sync value.
- 2026-12-05 (planning, delegated): inferring the locked form was rejected (it would add run-time panics without a directive, against 0040 Q4).
- 2026-12-05 (planning, delegated): parallel subtests, maps/slices captured by owning closures, strings and returned iterators stay out of scope (0046 decisions 5, 6).
- 2026-12-05 (T1): an enclosing function literal counts as a loop in the capture-copy rule (each call creates another closure); found while writing the nested-literal fixture (Go 22 23, GBC would have printed 12 21). Stricter only: more programs rejected or (integers, bools) shared.
- 2026-12-05 (T2): //gbc:shared sync stays an error on a variable (0046 decision 3 said it would mean the same; keeping the validator avoids a second spelling); on an integer or bool //gbc:shared is reported stale, since inference shares it already.
- 2026-12-05 (T2): a locked variable's reads copy it under the lock through a generated helper (_shared_T(&h)); only statements that change it hold a guard, so read-only statements cannot relock, and a use in an if/for condition does not hold the lock over the body.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Bugs found, not fixed (outside M56)
- //gbc:shared sync types (rc.go): an access in an if/for/switch header takes a guard held over the whole compound statement, so an access in its body relocks and panics (`if c.n == 0 { d.n = 5 }` with d := c: "mutex already locked by this goroutine"; Go prints 5). M56's locked variables avoid it (reads copy under the lock).

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Checked the lowering by hand in GBC (escape-hatch files): arc(atomic.Int64) cloned into two owning closures and a goroutine works; arc(mutex(P)) with LockChecked/Unlock guards works; rc(cell) captured by an owning closure is rejected (Send); an arc captured by a returned iterator is rejected (lifetime). Reproduced the guard clone bug (scratch module: //gbc:shared sync Counter, inc stored in a slice, get).

### Session: 2026-12-05, implementation (delegated)
- T1: sharedcaptures.go; capturecopy.go collects rejections per variable and hands them to planSharedCaptures; genAtomicUse (globals.go) takes the handle name. A racy first version of the run fixture (four goroutines incrementing without synchronization, wg pattern) was rejected by the checker as two mutable borrows (the wg.Go form borrows; Go itself races there): rewritten with a token channel.
- T1 follow-up: go test ./internal/gosrc on the T1 tree: ok (400 s).
- T2: sharedlocked.go; directives.md section; -explain wording. GBC has no float32 (the first fixture used it).
- T3: cause in the translator: the owning closure moved the arc handle; the repair of the later use wrapped clone() around the identifier rc.go had replaced with the guard. synccaptures.go gives each owning closure capturing a //gbc:shared sync pointer used again a cloned handle; rc.go names guards after it (rcRoot). Found and recorded (limitations, not fixed): rc.go holds a sync guard over a whole if/for/switch when the header accesses the value.
- T4: ecosystem, two modules: backoff tests now stop at errors.As (tests:blocked:errors-as), pflag tests at a package variable written after init (tests:blocked:global-mutation); no capture-copy diagnostic left. Manifest not rewritten (M61).
- 2026-12-05 — close-out: plan moved to plans/done/, retrospective written (coordinator).
