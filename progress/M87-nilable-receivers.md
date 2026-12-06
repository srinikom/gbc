# Progress: M87-nilable-receivers

## Current State  (rewritten each session)
**Closed 2026-12-05** (close-out under the human's delegation): all tasks done; full check, sanitize and tsan green on the Wave 2 merge (8c94cce); plan in plans/done/ with a retrospective.

- Plan approved 2026-12-05 under the human's delegation; design 0058 accepted (delegated). T1 done (ref[T, nil]/mut[T, nil] and the nil-test analysis). T2 done (translator: nil-able receivers and parameters, nilrecv.go). T3 done (ecosystem re-run, stdlib survey, docs). All tasks done; next: close-out (planning session) after the coordinator's full make check on merge.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): a nil-able reference type ref[T, nil]/mut[T, nil] (0058 decision 1) rather than ref[*T]: a borrow of a box variable cannot take &local, a ref or nil.
- 2026-12-05 (planning, delegated): the nil test must dominate every use (static must-analysis on the IR, borrow/nilable.go); codegen keeps Go's nil check as defence in depth.
- 2026-12-05 (planning, delegated): inferred for pointer receivers compared with nil; M37's nil-compared parameters also become nil-able (fixes the M61 &local/nil argument bug).
- 2026-12-05 (planning, delegated): interfaces holding a nil *T are out of scope (0058 decision 5): GBC keeps converting a nil box to a nil interface; Go's behaviour needs null-data interface values everywhere (later plan).

- 2026-12-05 (T1, implementer): ref[T, nil] is allowed only where checker.nilableAt points (receiver, declared parameter, local var type); function literal parameters and function types cannot spell it.
- 2026-12-05 (T1, implementer): a box passed for a nil-able parameter is written &p / mut(p) (a borrow of the box variable converts to its pointee, nil passing through); a box is never converted implicitly.
- 2026-12-05 (T1, implementer): the analysis keeps conditional facts per boolean local (facts when true / when false) so the value-producing lowering of || and && narrows; a landing block knows nothing.
- 2026-12-05 (T2, implementer): only a receiver or parameter itself compared with nil becomes nil-able (comparedWithNil); a parameter whose field alone is compared keeps M37's ref[*T]; an assignment of a box place to a nil-able receiver lends it (t = &t.next), other boxes are left to the type check.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Read 0043 decision 4, M61 Blockers, M37's nil-able box parameters; corpus sites read (fatih/color Equals, shlex Token.Equal, semver Version.Equal, mapstructure Error.WrappedErrors). Design 0058 written; plan approved and moved to plans/active; tasks T1-T3 written.

### Session: 2026-12-05, implementation
- T1: nil-able references in types/ir/codegen and borrow/nilable.go; gbcsyntax run (sanitize, tsan) and fail fixtures. Found and fixed a pre-existing codegen bug (maintenance f02bedf): borrowing method values of one method shared one closure environment.
- T2: translator (nilrecv.go): nil-able receivers and parameters, call-site and assignment adaptation; run fixture nil_receivers (gocompat, sanitize), fail fixture nil_receivers (10 cases). Pre-existing failure seen, not fixed: TestGoStillBuilds/run/empty_slices.go (M65 fixture, go vet "append with no values").
- T3: ecosystem re-run (fatih/color: translate -> unsafe), manifest rewritten; stdlib survey (72 nil-receiver methods; the go/ast, x509, regexp/syntax, ring, tls shapes translate); 0058 implemented.
- 2026-12-05 — close-out: plan moved to plans/done/, retrospective written (coordinator).
