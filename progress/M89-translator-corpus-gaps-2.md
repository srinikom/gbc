# Progress: M89-translator-corpus-gaps-2

## Current State  (rewritten each session)
- Plan approved 2026-12-05 under the human's delegation; design 0063 accepted (delegated). Baseline corpus run on main 06f1de1 classified (plan "Baseline"). T1 done (report kinds named-func-type, struct-equality; manifest renamed three statuses). Next: T2.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): classes chosen from the baseline: named function types (66 errors / 9 packages) and struct/array equality (30 / 5); borrowing-struct, reflect-setter, receiver returns, views stored as slices and mutating library-interface implementations left out with reasons (0063 "Unresolved questions").
- 2026-12-05 (planning, delegated): named function types become owning closure types `type F *func(...)` (as GBC's context.CancelFunc), owning also as parameters; methods on them stay rejected.
- 2026-12-05 (planning, delegated): struct/array == is defined on the map-key set (Hashable, no Drop); structs with boxes, slices, maps, interfaces or funcs stay not comparable (no pointer identity).
- 2026-12-05 (planning, delegated): function-typed package-level variables stay rejected by 0013; T6 only removes the false write (semver stays blocked; open question in 0063).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Corpus re-run on main 06f1de1 with diagnostics (54 s); 818 distinct package-code errors and 356 test errors classified; the seven bugs reproduced in isolation (the ulid crash: `const (A = E(iota); B)` before E's underlying type is resolved). Design 0063 written; plan approved under delegation and moved to plans/active; tasks T1-T9 written.

### Session: 2026-12-05, implementation
- T1: ecoKinds named-func-type and struct-equality; manifest rewritten (tlog -> struct-equality; backoff, mux -> named-func-type).
