# Progress: M64-reflect-setters

## Current State  (rewritten each session)
- Plan approved 2026-12-05 under the human's delegation; design 0057 accepted (delegated); 0038 A4 points to it.
- T1 done: gbc_rtype gains vt/mdel/clone/ovt; runtime write-path externs in gbc_std.h; stdlib reflect has MutValue (stdlib/gosrc/reflect/mutvalue_gbc.go), Type with a pointer level; three run fixtures (two match go run), two fail fixtures; docs 0014, limitations, gbc_vs_go, testing counts updated.
- Next: T2 (translator rule). A draft (data-flow groups by union-find, MutValue retyping, Reborrow insertion, Set/SetMapIndex/Append argument rewrites, reports for other shapes) is parked outside the repo; the gocompat decoder fixture is drafted and its go run output recorded.

## Decisions  (append-only, one line each)
- 2026-12-05 (human): public reflect setters → option (a), an affine MutValue (M42 Blockers, 0038 A4).
- 2026-12-05 (planning, delegated): navigation consumes the MutValue (chains keep the target's lifetime); `Reborrow()` (mut receiver, result borrowing it) keeps the parent; navigation through a mut receiver was rejected (a stored chain borrows a temporary). Prototyped: the checker rejects two reborrows, copy-then-use, parent use while a child lives, the target used while borrowed, escaping results.
- 2026-12-05 (planning, delegated): MutValueOf(mut(x)) is Go's ValueOf(&x): a pointer view (Kind Pointer, Elem() is x); Type gains a pointer-level count instead of a *T descriptor.
- 2026-12-05 (planning, delegated): constructors return owned `any` (GBC's representation of Go's *T in an interface): New needs no pointer descriptor; Set(x any) moves x into a T or *T place.
- 2026-12-05 (planning, delegated): SetFrom(Value) clones through a descriptor clone thunk (deep, Go shares); only when the program uses it.
- 2026-12-05 (planning, delegated): json/xml keep their write paths; DeepEqual and type constructors not in this plan; encoding/binary is M70's.
- 2026-12-05 (T1): checkExtern accepts owned `any` results (reflect's constructors); the clone thunk and the owned any table (ovt) are emitted only when the program calls SetFrom.
- 2026-12-05 (T1): SetMapIndex(k, nil) deletes, so a nil interface element cannot be stored with it (documented in limitations); MakeSlice needs a creatable element only when len > 0.
- 2026-12-05 (T1): a refused setter drops the owned argument during unwinding (fixture `set mismatch`).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Design 0057, plan moved to active, tasks T1-T3, this file; 0038 A4 decided.

### Session: 2026-12-05, implementation T1
- Reflection data, runtime externs and reflect.MutValue; fixtures reflect_mutvalue{,_panics,_gbc} (run) and reflect_mutvalue{,_types} (fail); reflect/json/xml/template fixtures, differential tests and sanitize green; docs updated.
- Noted, not changed: Go input `reflect.ValueOf(&t)` gives a struct Value today (the read path lends the pointee), so `.Elem()` on it panics where Go returns the struct; T2's MutValueOf follows Go.
