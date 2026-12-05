# Progress: M58-borrowed-func-types

## Current State  (rewritten each session)
- Planned and approved 2026-12-05 under the human's delegation (design 0048).
- T1 done: GBC thread-safe function values func(sync, ...) (types, IR, borrow checker; gbcsyntax run/fail fixtures; tsan green).
- T2 done: translator func specs //gbc:param f=func(M,...) (functions, methods, interface methods); named callbacks adopt the spec; no copying adapter for mut or pointer positions.
- T3 done: //gbc:param f=sync, func(...)+sync, and inference of func(sync, ...) for parameters a wg.Go literal captures; -pin writes it.
- T4 done: borrowed results in func specs (func(ref)ref, func(mut)mut, func(ref)view); literal returns lent; named callbacks adopted.
- T5 done: ref[I, sync] in GBC and Go input (//gbc:param w=sync, inference for wg.Go-captured interface parameters).
- Rebased onto main f645639 (coordinator); T6 done: the comparison-function sorts of sort and slices are Go with func specs.
- T7 done (plan change 2026-12-05): //gbc:result borrows(s) on iter.Seq[*T] / iter.Seq2[K, *T] results lowers to iter.Seq[ref[T]] (mut[T] for mutview sources); slices.All/Values/Backward are Go; maps stays GBC (reasons in the 0048 T7 notes).
- All seven tasks done. Close-out is a planning session.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): one directive grammar, a func spec in //gbc:param f=func(M,...)R+sync or f=sync; named function types out of scope (they do not lower in GBC today).
- 2026-12-05 (planning, delegated): thread-safe function values are Sync only (shared-callable, Sync captures), GBC form func(sync, P...) R; no Send-only variant; owning closures not thread-safe yet.
- 2026-12-05 (planning, delegated): plain to thread-safe only from a checked literal, a named function, a local bound once to either, a ref-receiver method value of a thread-safe receiver, or a thread-safe value.
- 2026-12-05 (planning, delegated): the translator infers the marker for parameters captured by wg.Go (sound: every caller's argument is checked), not for functions used as values or interface methods.
- 2026-12-05 (planning, delegated): M44's proposal accepted as ref[I, sync] (decision 5), lent only from checked sources.
- 2026-12-05 (planning, delegated): M40's copying adapter kept only for ref positions; named functions whose value uses agree on a spec take its modes; mut positions through an adapter rejected.

- 2026-12-05 (T1): a method value converts to func(sync, ...) when its method has a ref receiver and the receiver expression's type is ThreadSafe (checked by the type checker, not the closure walk); an interface method value through ref[I] is rejected (0051).
- 2026-12-05 (T1): passing a thread-safe value on is a shared FnBorrow (a read), so goroutines may pass their shared capture to other functions.
- 2026-12-05 (T2): M40's adapter is also refused for a ref position whose Go parameter is a pointer (it would lend a pointer to a copy, and produced an ill-typed func(ref[*T]) anyway); only by-value ref positions keep it.
- 2026-12-05 (T2): an interface method's func spec is given to every implementation in the program (implSpecs), like M49 pins; implementations in packages that do not import the interface are not covered (same as M49's unseen case).
- 2026-12-05 (T3): inference also covers the go func() { defer wg.Done() ... }() form (it becomes wg.Go), and skips methods implementing any interface declared in the program, not only those whose interface method has a directive.
- 2026-12-05 (T3): fixtures wg_func_values/shared_closures expected the goroutine-side error for a captured func parameter; with inference the error moves to callers, so those cases now reject a caller instead.
- 2026-12-05 (T4): a named function adopted for a spec with a mut result has its refFunc result marked written, since refFuncs are planned before pins (planRefFuncs runs before planPins).
- 2026-12-05 (T5): the owned-interface source of ref[I, sync] is recognized syntactically (&x of a place without a dereference): a ref[I] variable and &x of an owned interface share the type ref[I], so the type alone cannot tell them apart.
- 2026-12-05 (T5): //gbc:param w=sync is not accepted on interface methods' parameters (the implementations' parameters can be marked); decision 5 did not cover it.
- 2026-12-05 (T5): iface_borrow_send.go's goroutine cases now infer ref[getter, sync]; the rejection moved to callers lending //gbc:shared values.
- 2026-12-05 (T7): the yielded borrow's mode follows the sources' pins (mut when any source is pinned mut/mutview, else ref); no new directive syntax.
- 2026-12-05 (T7): every return of an iterator-yielding-borrows function must be a function literal; anything else is reported on the function (no inference through helper calls).
- 2026-12-05 (T7): maps stays one GBC file: Values/All yield borrows of map values (not addressable in Go), and Keys/Collect alone hit a translator limitation (range over a generic map pinned ref: "invalid indirect of k"), recorded in docs/limitations.md.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- 2026-12-05 (T6): decision 6's iterators yielding borrows (//gbc:result borrows(x) on an iter.Seq[*T] / iter.Seq2[K, *V] result lowering to iter.Seq[ref[T]], for the returned literal and the consumer's range loop) were not implemented; the slices iterators and maps stay GBC. Proposed: a follow-up task (or plan) for that translator feature and the conversion of slices iterators and maps. **Approved 2026-12-05** (delegation, coordinator): new task T7.

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Reproduced both gaps with gbc run: forEach(items, f func(*Item)) ("cannot use &items[i] (type ref[Item]) as type *Item in argument to f") and parallel(n, work func(int)) (unknown captures, then "work is used after it was moved").
- Wrote 0048, the plan and tasks; moved the plan to plans/active/.

### Session: 2026-12-05, T1 (delegated)
- T1: SyncMark on Fn types, syncConv in the type checker, MakeClosure.Sync / Func.SyncChecks in the IR, checkSyncConvs in the borrow checker; gbcsyntax/run/sync_funcs (Go twin in a comment), gbcsyntax/fail/sync_funcs{,_types}. Run/fail fixture suites, tsan and sanitize for the fixture green.

### Session: 2026-12-05, T2 (delegated)
- T2: directive.ParseFuncSpec, translate/funcspecs.go (specParam, specType, specArgModes, implSpecs, planSpecFuncs, hints), adapter refused for mut/pointer positions. Fixtures run/func_specs (gocompat), fail/func_specs{,_shared}, translate/func_specs (+goldens), translate/fail/func_specs_{bad,syntax}. directive+translate tests (429 s), driver run/fail/gocompat (159 s), vet, gofmt green.

### Session: 2026-12-05, T3 (delegated)
- T3: inferSyncSpecs, syncSpecHint, apiPins for inferred sync; run/sync_callbacks (gocompat, tsan, sanitize), fail/sync_callbacks, translate/sync_callbacks golden; two older fail fixtures moved their func-parameter rejection to a caller. directive+translate (236 s), driver run/fail/gocompat, vet, gofmt green.

### Session: 2026-12-05, T4 (delegated)
- T4: result modes in func specs, genLitResults, named adoption with results; run/fail func_spec_results. directive+translate (194 s), driver run/fail/gocompat/gbcsyntax-fail (100 s), vet, gofmt green.

### Session: 2026-12-05, T5 (delegated)
- T5: ref[I, sync] (types: refType, Identical, String, sendSync, Coercible, syncIfaceLend), translator syncIfaces + inference + hint; gbcsyntax/fail/sync_ifaces, run/sync_ifaces (tsan, sanitize), fail/sync_ifaces; iface_borrow_send updated. types/borrow/directive/translate, driver suites, vet, gofmt green.

### Session: 2026-12-05, rebase + T6 (delegated)
- Rebased the six M58 commits onto main f645639; conflicts only in ROADMAP.md (regenerated) and docs/testing.md / limitations.md (main's text kept, M58's added, counts recounted in the T6 commit). Coordinator accepted the three moved fail fixtures.
- T6: sort and slices comparison sorts moved to Go with func specs; lowered output unchanged in signature. Verification: package tests, driver (467 PASS), sanitize, tsan green.

### Session: 2026-12-05, T7 (delegated)
- T7: translate/iterborrows.go (planIterBorrows from planResultBorrows, genIterBorrows); run/iter_borrows (gocompat), fail/iter_borrows (source written/reassigned/aliased, write through shared borrow), fail/iter_borrows_kept (kept past iteration, iterator past source). slices iterators moved to gosrc; maps attempted and reverted (limitation). No soundness decision needed: every dangling case probed is rejected by the GBC checker.
- 2026-12-05 — close-out: plan moved to plans/done/, retrospective written (coordinator).
