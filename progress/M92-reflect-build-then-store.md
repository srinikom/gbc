# Progress: M92-reflect-build-then-store

## Current State  (rewritten each session)
**Closed 2026-12-11** (close-out under the human's delegation, by the coordinator): T1-T5 done (lane f; commits in the plan's retrospective); full make check green at e5bda862; plan in plans/done/ with a retrospective; 0075 implemented. Open for the human: the defaults taken under the delegation of 2026-12-10 (Decisions, "pending review"). Next reflect blockers of toml, mapstructure and go-querystring: queued M106 (docs/ecosystem.md "M92 re-run").

## Decisions  (append-only, one line each)
- 2026-12-09 (the human, soundness): 0075 decision 1 (B): each reflect constructor result has an owned anchor; a store consumes a built Value with `MutValue.Take()` (moves the value out, leaves a zero value; creatable places only); a built Value used after its store is rejected.
- 2026-12-09 (the human, soundness): 0075 decision 2 (B): a translated helper returning a settable Value returns `reflect.MutValue[a]` tied to its one settable parameter; two candidate parameters or a local stay rejected.
- 2026-12-09 (the human, soundness): 0075 decision 3 (B): in-place-or-new variables get an anchor plus a flag within one function; the store happens only on the new path; across functions stays rejected.
- 2026-12-09 (planning, delegated): 0075 decision 4: read-only constructor uses get an anchor and borrows; `New(t).Interface()` as the only use is the owned `any`; setters Go would panic on (MakeMap/MakeSlice/Zero results) are reported.
- 2026-12-09 (planning, delegated): 0075 decision 5: mixed settable/read-only declarations are split when emitted.
- 2026-12-09 (planning, delegated): 0075 decision 6: `x = reflect.Append(x, e)` on a built or in-place slice becomes `x.Append(e)`.
- 2026-12-09 (planning, delegated): 0075 decision 7: sources not built here unchanged (`//gbc:clone` SetFrom; SetMapIndex from MapIndex stays reported).
- 2026-12-09 (planning, delegated): 0075 decision 8: one anchor per constructor call, one root MutValue per anchor, Take hoisted before the target's borrow.
- 2026-12-11 (T1, default taken under the human's delegation of 2026-12-10 (pending review)): `Take` of the pointer view of a variable that is not an `any` panics (GBC has no box to move out; moving the value would leave the variable zero where Go keeps it), and of an empty-interface place panics as `New` does (creatable places only, as 0075 says).
- 2026-12-09 (planning, delegated): the reflect API gaps the decoders reach next (MapKeys, Implements, NumMethod, MapOf/SliceOf/ArrayOf, AssignableTo, Convert, Value.Addr with Unmarshaler, ...) go to queued plan M106.

- 2026-12-11 (T2, default taken under the human's delegation of 2026-12-10 (pending review)): anchors are hoisted temporaries in the constructor's statement's block; a constructor assigned with `=` to a variable of an outer block is reported (no function-scope anchor; go-querystring's read-only `sv` stays reported); Take emitted in place, not hoisted; stores from parameters keep 0057's reports; `Zero(t).Interface() == v.Interface()` becomes `v.Equal(...)` with a new `reflect.Value.Equal` (GBC compares no interface values); mixed `var` specs split into one `var` per name.
- 2026-12-11 (T3, default taken under the human's delegation of 2026-12-10 (pending review)): helper results traced through locals, navigation, Indirect, ValueOf of a pointer/interface parameter and other helpers to exactly one parameter, which alone names the lifetime (other parameters untied); methods keep the elided lifetime (no method lifetime parameters in GBC); named results and two Value results reported; `return x` of a local navigation of the source with constant arguments in a function that sets nothing becomes the navigation (the reborrow cannot be returned); a helper's result is taken to be its argument when deciding unaddressable-setter reports (conservative); toml's `indirect` stays reported because of its `v.Addr()` return (M106).
- 2026-12-11 (T4, default taken under the human's delegation of 2026-12-10 (pending review)): candidates are `v := target` (a := declaration) plus constructor assignments (not Zero) and in-place appends, one `target.Set(v)` statement in the declaration's block after them, target never reassigned; the anchor is a nil `any` declared before the variable; on the in-place path `reflect.Append` appends to the target directly (differs from Go only if a panic leaves the function between the append and the store); the variable passed with its target to a call, and a use after the store, are reported.

## Blockers
- (none)

## Log
- 2026-12-09: approved; design 0075 accepted, tasks written.
- 2026-12-11 (lane f): T1 done (af15e3de before landing): `MutValue.Take` (`mTake`, `mTakeIface`); the pointer view now holds the lent variable itself; fixtures `gbcsyntax/run/reflect_take` (+ Go equivalent, outputs equal), `reflect_take_panics`, `gbcsyntax/fail/reflect_take`; TestGBCSyntax, narrowed sanitize, reflect run/fail fixtures, stdlib/lower, gotest green; full make check batched.

- 2026-12-11 (lane f): T2 done: internal/translate/reflbuild.go, reflect.Value.Equal (runtime vEqual, codegen reflectEq), run fixture reflect_build (gocompat), translate fixture and fail fixture reflect_build; driver reflect fixtures, TestGBCSyntax, narrowed sanitize, translate/lower/gotest green; full make check batched.
- 2026-12-11 (lane f): T3 done: internal/translate/reflhelper.go; run fixture reflect_helpers (gocompat), translate/fail reflect_helpers and reflect_helper_borrow; reflect driver fixtures, narrowed sanitize, translate/lower/gotest/gosrc green; full make check batched.
- 2026-12-11 (lane f): T4 done: internal/translate/reflinplace.go; run fixture reflect_inplace (gocompat), translate/fail reflect_inplace; reflect driver fixtures, narrowed sanitize, translate/lower/gotest/gosrc green; full make check batched.
- 2026-12-11 (lane f): T5 corpus re-run (toml x6, mapstructure, go-querystring, yaml.v3, pflag, x/sync): statuses unchanged except x/sync/syncmap tests (needs-hints); next blockers in docs/ecosystem.md "M92 re-run"; 0075 implemented. Full make check pending (batched).

- 2026-12-11: close-out (planning, delegated to the coordinator): full make check green at e5bda862 (coordinator batch run, cited in every task's evidence; T5 set done); retrospective written; plan moved to plans/done/. No plan change requests.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
