# Progress: M89-translator-corpus-gaps-2

## Current State  (rewritten each session)
**Closed 2026-12-05** (close-out under the human's delegation): all tasks done; full check, sanitize and tsan green on the merge (d9efb41) plus the lowered-reflect fix (7bc40a0); plan in plans/done/ with a retrospective.

- T1-T9 done (rebased onto main e0fba05). Named function types are owning closure types; struct/array equality; constants in any order (ulid checker crash fixed); contextual shift types; comma-ok assertions on borrowed interfaces; //gbc:clone on guarded returns; calls of function values in package-level containers are reads. Corpus re-run: manifest rewritten, docs/ecosystem.md "M89 re-run". No package became ok: the packages the two classes blocked now stop at methods on named function types (0063 unresolved). Close-out (planning) remains: retrospective, move to plans/done; full make check by the coordinator.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): classes chosen from the baseline: named function types (66 errors / 9 packages) and struct/array equality (30 / 5); borrowing-struct, reflect-setter, receiver returns, views stored as slices and mutating library-interface implementations left out with reasons (0063 "Unresolved questions").
- 2026-12-05 (planning, delegated): named function types become owning closure types `type F *func(...)` (as GBC's context.CancelFunc), owning also as parameters; methods on them stay rejected.
- 2026-12-05 (planning, delegated): struct/array == is defined on the map-key set (Hashable, no Drop); structs with boxes, slices, maps, interfaces or funcs stay not comparable (no pointer identity).
- 2026-12-05 (planning, delegated): function-typed package-level variables stay rejected by 0013; T6 only removes the false write (semver stays blocked; open question in 0063).
- 2026-12-05 (T4, delegated): 0063 decision 3 refined: the result of a comma-ok assertion on a borrowed interface is a borrowed variable (Copy results read through the borrow, changing one rejected), not an owned copy; plan change row added.
- 2026-12-05 (T7): parameters of a named function type lend pointer parameters mutably and share interface parameters (as 0048's callback specs); calling an F value needs exclusive access; captures move into F literals (captured parameters owned).
- 2026-12-05 (T7): calling an F stored in a map is not supported (a map lookup lends shared); the run fixture's handler table is a slice of routes; recorded in 0063 and limitations.
- 2026-12-05 (T8): equality excludes type parameters (a `comparable`-free T keeps its message); reflect.Type == is accepted (field equality = Equal).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none). No soundness decision needed: every change accepts programs whose GBC form the checkers verify; no rejection was weakened (reflect_value_types' `==` annotation was removed because reflect.Type is now a comparable struct, the same as Type.Equal).

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Corpus re-run on main 06f1de1 with diagnostics (54 s); 818 distinct package-code errors and 356 test errors classified; the seven bugs reproduced in isolation (the ulid crash: `const (A = E(iota); B)` before E's underlying type is resolved). Design 0063 written; plan approved under delegation and moved to plans/active; tasks T1-T9 written.

### Session: 2026-12-05, implementation
- T1: ecoKinds named-func-type and struct-equality; manifest rewritten (tlog -> struct-equality; backoff, mux -> named-func-type).
- T2: constants checked in dependency order on demand (pendingConst), cycles reported; conversions to defined types in constants resolve the type early; the ulid crash (nil underlying type) fixed. Commit b0894bc.
- T3: untyped constants in non-constant shifts take the context type (binaryHint/shiftHint). Commit 97acd29.
- T4: comma-ok assertions on a borrowed interface bind a borrowed variable (planAssertBorrow). Commit 424d760.
- T5: guarded fields matched in the clone repair (guardedPlace). Commit 47dff6d.
- T6: closure calls through elements/fields of globals and copied-out calls are reads (closureCall, hasFuncType). Commit d234e6a.
- T7: named function types: owning closure types, specs, captures, checker assignability/conversion, methods rejected. Commit 8a6860e.
- T8: struct/array ==/!= via keyEq; NotComparableWhy; sanitize on all new run fixtures green. Commit d40a7f7.
- T9: rebased onto main (ROADMAP conflicts regenerated); corpus re-run 103 s against the rewritten manifest PASS; named-function-type errors 65 -> 1 (not ours), struct == 59 -> 0, methods on named function types now 34 (5 packages); all error lines 2363 -> 2064; docs (ecosystem, limitations, testing counts), 0063 implemented.
- Bugs found, not fixed: calling an owning closure stored in a map (GBC map lookups lend shared); an F parameter passed on in a loop/recursion is moved and the hint suggests //gbc:clone, which cannot clone a closure; //gbc:clone above a statement moving two slice elements (`[2]V{vs[0], vs[1]}`) still reports the move of the second.
- 2026-12-05 — close-out: plan moved to plans/done/, retrospective written (coordinator).
