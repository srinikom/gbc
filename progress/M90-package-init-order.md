# Progress: M90-package-init-order

## Current State  (rewritten each session)
**Closed 2026-12-05** (close-out under the human's delegation): all tasks done; full check, sanitize and tsan green on the Wave 2 merge (8c94cce); plan in plans/done/ with a retrospective.

- Plan approved 2026-12-05 under the human's delegation; design 0059 accepted (delegated). T1 done (runtime hold until main), T2 done (translator: an init starting goroutines that do not use its variables becomes their initializer), T3 done (//gbc:registry in GBC: rule F in the checker, W and R in internal/borrow/registry.go), T4 done (translator infers registries: internal/translate/registries.go), T5 done (survey, docs, tsan/sanitize sweep). All tasks done; the plan awaits a full make check (coordinator) and close-out in a planning session.

## Decisions  (append-only, one line each)
- 2026-12-05 (human): goroutines started during initialization are held until main; registries filled by other packages' init get init-only //gbc:registry.
- 2026-12-05 (planning, delegated): an initialization waiting for a held goroutine is reported by the deadlock detector (Go's message plus a line naming the rule, exit 2); undetectable waits hang (0059 decision 2).
- 2026-12-05 (planning, delegated): "read only after main" is proved by an over-approximating whole-program call graph on the IR (interface calls by name, function values/literals on any dynamic call, Drop/Error/String always, every method once reflect is reached, go statements not followed); writes by registration functions unreachable from main, goroutines, methods, function values, literals, Drop.
- 2026-12-05 (planning, delegated): registration statements are only r[k] = v and r = append(r, ...), with len(r) and _, ok := r[k] reads, so no borrow of a registry survives a statement during initialization.
- 2026-12-05 (planning, delegated): the translator infers registries (unexported, unguarded, non-once map/slice written only by registration statements in non-init package functions); //gbc:registry in Go source pins one.
- 2026-12-05 (planning, delegated): without main (library check) only rule F is checked.
- 2026-12-05 (T2, delegated): movable go statements (package function or literal using no local, constant arguments) at the top level of an init that becomes an initializer move into a new init after it; otherwise 0013's order sees the goroutine's reads as an initialization cycle (0059 decision 3).
- 2026-12-05 (T3, delegated): an init function may be a registration function (0059 decision 4 amended); a C-runtime function without function-typed parameters calls no function value (it still reaches the methods of interface parameters); reads/writes are reported once per variable per function, at the statement.
- 2026-12-05 (T4, delegated): the translator does not infer a registry for a variable an init writes itself or a once function writes (0043/0055 keep those, with their messages); //gbc:registry pins those too. A registry-shaped variable written after main now gets GBC's rule-W message (with the call chain) instead of the translator's 'modified after initialization'.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Read 0055, M86 progress (Blockers: the init-goroutine race, cross-package registries), the runtime's gbc_go/deadlock paths, codegen's main, the checker's read-only global rule and the IR. Design 0059 written; plan approved and moved to plans/active; tasks T1-T5 written.

### Session: 2026-12-05, implementation
- T1: runtime hold until main (gbc_hold / gbc_main_start, both runtimes), deadlock rule line; init_goroutine (the M86 race: TSAN failed before, clean after), init_goroutine_gbc, init_goroutine_wait fixtures; TestSched and the concurrency fixtures green.
- T2: initReason rejects only go statements referring to the variables; go targets are not helpers; movable go statements move to a new init (internal/translate/initgo.go). init_go_initializer (gocompat, tsan, sanitize), translate golden init_go, init_helpers fail cases updated.
- T3: types (Var.Registry, Func.Registers, rule F in internal/types/registry.go), IR (Local.Registry: registration statements write through a mutable global place), borrow (registry note on the read-only error; whole-program rules W and R, internal/borrow/registry.go). Fixtures registry_gbc (run), registry_gbc and registry_forms_gbc (fail); tsan and sanitize green.
- T4: translator registry inference and pinning (registries.go, directive catalog), pkgs/run/registry (was pkgs/fail/registry; GBC has no blank imports, so main calls png.Loaded()), pkgs/fail/registry (R and W at Go positions), translate/fail/registry; init_helpers' writing-helper case and unsupported's cache write adjusted (they became registries). Full translator tests PASS.
- T5: survey of upstream crypto and image registration (docs/ecosystem.md), docs (0013, 0059 implemented, limitations, gbc_vs_go, testing counts), tsan and sanitize of the six M90 run fixtures.
- 2026-12-05 — close-out: plan moved to plans/done/, retrospective written (coordinator).
