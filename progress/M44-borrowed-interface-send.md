# Progress: M44-borrowed-interface-send

## Current State  (rewritten each session)
- Planned and approved 2026-12-05 under the human's delegation (design 0051). T1 (checker, fail fixtures for every crossing path) and T2 (run fixtures, docs) done.
- Left for the coordinator: full `make check` on the merged result, then close-out. No tsan needed (no runtime or concurrency codegen change).
- Behaviour change to note at close-out: a `wg.Go` goroutine can no longer use any borrowed interface (in Go input, an interface parameter that is only read), even one made from a thread-safe value; proposal for M58 below.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): a borrowed interface is never Send or Sync (0051 decision 1); any value may be lent as one (decision 2); no per-borrow bit, no signature syntax or inference (decision 3); thread-safe borrowed-interface parameters are left to M58's directive.
- 2026-12-05 (planning, delegated): new design doc 0051 rather than an amendment to 0011/0005 (it supersedes a rule of 0011 and audits every crossing path); 0011 and 0005 point to it.
- 2026-12-05 (planning): compatibility measured with decision 1 applied: go test ./internal/types ./internal/borrow ./internal/translate ./stdlib/... ok; fail fixtures fail only on shared_types.go's two lending lines; gbc check over every fixture, bench and Go by Example program using wg.Go reports nothing new.
- 2026-12-05 (T1): the translator no longer appends its lifetime hint ("Go pointers into a value's storage cannot outlive a borrow") to send diagnostics.
- 2026-12-05 (T1): Go-input fixtures cover the cases Go can state (an interface parameter that is only read borrows); method values, go statements and channels of borrowed interfaces only exist in GBC syntax (Go input makes such parameters owned) and are in the gbcsyntax fixtures.
- 2026-12-05 (T2): the Go-input run fixture relies on the leak check for the normal, early-return and panic paths (Go input has no destructor counters without //gbc:drop, which would break gocompat).

## Bugs found, not fixed (outside M44's scope)
- Translator, printing interface values (internal/translate/printiface.go, M37): printing the `any` from `recover()` with `%v` or `fmt.Sprint` generates a `_show` helper whose cases include every type the program stores by value in *any* interface (here `chunky`, lent as io.Reader), and fails with "cannot format v (type ref[chunky])" when that type is not printable (it holds an rc), reported at the end of main. Worked around in `run/iface_borrow_local.go` (assert the recovered value to string).
- Translator: `msg = "recovered: " + s` with `s` from `recover().(string)` is rejected ("cannot use \"recovered: \" (untyped string) as ref[string] value"); worked around with Sprintf.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Proposals for a planning session
- M58 (thread-safe function types): let the same thread-safety directive mark a borrowed-interface parameter (Go: a parameter of interface type) thread-safe, as Rust's `&(dyn Tr + Sync)`: the body may then capture it in `wg.Go`, and lending checks Sync (ref) / Send (mut) at the call. Also consider inferring it for Go functions whose interface parameter reaches `wg.Go` (as M58 already plans for func parameters). Until then such Go code is rejected (0051 compatibility impact).

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Reproduced the mut[I] -> ref[I] race under ThreadSanitizer (gbc build -tsan, cell holder lent as mut[getter], converted to ref[getter], used by wg.Go and the spawner).
- Found that method values bound through a borrowed interface escape the wg.Go walk (the receiver place has the interface type); fix planned in T1.
- Wrote 0051, the plan and tasks; moved the plan to plans/active/. Commit 0de69f9.

### Session: 2026-12-05, T1 and T2 (delegated)
- T1 (0fc84b1): sendSync false for borrowed interfaces, lending unchecked, wg.Go walk checks method-value receivers through a borrowed interface; fail fixtures (fail/iface_borrow_send*.go, gbcsyntax/fail/iface_borrow_send*.go, adversarial_gbc mutIfaceToRefIfaceShared); shared_types lending lines accepted; docs.
- T2: cell counters restored in gbcsyntax/run/std_bufio.go and TestStdDifferentialIO; run/iface_borrow_local.go (gocompat); sanitize green; 0051 implemented.
- 2026-12-05 — close-out: plan moved to plans/done/, retrospective written (coordinator).
