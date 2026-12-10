# Progress: M92-reflect-build-then-store

## Current State  (rewritten each session)
Approved 2026-12-09 (design 0075 accepted; the human decided 1 (B), 2 (B), 3 (B)). No task started. Next ready task: T1.

## Decisions  (append-only, one line each)
- 2026-12-09 (the human, soundness): 0075 decision 1 (B): each reflect constructor result has an owned anchor; a store consumes a built Value with `MutValue.Take()` (moves the value out, leaves a zero value; creatable places only); a built Value used after its store is rejected.
- 2026-12-09 (the human, soundness): 0075 decision 2 (B): a translated helper returning a settable Value returns `reflect.MutValue[a]` tied to its one settable parameter; two candidate parameters or a local stay rejected.
- 2026-12-09 (the human, soundness): 0075 decision 3 (B): in-place-or-new variables get an anchor plus a flag within one function; the store happens only on the new path; across functions stays rejected.
- 2026-12-09 (planning, delegated): 0075 decision 4: read-only constructor uses get an anchor and borrows; `New(t).Interface()` as the only use is the owned `any`; setters Go would panic on (MakeMap/MakeSlice/Zero results) are reported.
- 2026-12-09 (planning, delegated): 0075 decision 5: mixed settable/read-only declarations are split when emitted.
- 2026-12-09 (planning, delegated): 0075 decision 6: `x = reflect.Append(x, e)` on a built or in-place slice becomes `x.Append(e)`.
- 2026-12-09 (planning, delegated): 0075 decision 7: sources not built here unchanged (`//gbc:clone` SetFrom; SetMapIndex from MapIndex stays reported).
- 2026-12-09 (planning, delegated): 0075 decision 8: one anchor per constructor call, one root MutValue per anchor, Take hoisted before the target's borrow.
- 2026-12-09 (planning, delegated): the reflect API gaps the decoders reach next (MapKeys, Implements, NumMethod, MapOf/SliceOf/ArrayOf, AssignableTo, Convert, Value.Addr with Unmarshaler, ...) go to queued plan M106.

## Blockers
- (none)

## Log
- 2026-12-09: approved; design 0075 accepted, tasks written.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
