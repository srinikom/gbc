# Progress: M64-reflect-setters

## Current State  (rewritten each session)
**Closed 2026-12-05** (close-out under the human's delegation): all tasks done; full check, sanitize and tsan green on the Wave 2 merge (8c94cce); plan in plans/done/ with a retrospective.

- Plan approved 2026-12-05 under the human's delegation; design 0057 accepted (delegated); 0038 A4 points to it.
- T1 done: gbc_rtype gains vt/mdel/clone/ovt; runtime write-path externs in gbc_std.h; stdlib reflect has MutValue (stdlib/gosrc/reflect/mutvalue_gbc.go), Type with a pointer level; three run fixtures (two match go run), two fail fixtures; docs 0014, limitations, gbc_vs_go, testing counts updated.
- T2 done: internal/translate/reflectmut.go groups Go reflect.Values by data flow and rewrites the settable ones to MutValue (0057 decision 9 updated); fixtures run/reflect_setters (gocompat), translate/reflect_setters, translate/fail/reflect_setters, fail/reflect_setters_alias.
- T3 done: the reflect-blocked corpus packages are now blocked:reflect-setter (shapes the translator reports), not missing API; docs/ecosystem.md "M64 re-run"; manifest, stdcov, performance, 0057 Status implemented.
- All tasks done. Next: close-out (planning session): retrospective, the follow-up design questions below, plan to plans/done/.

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
- 2026-12-05 (T2): Go's `v.Set(w)` from a read-only Value becomes `SetFrom` only under //gbc:clone or -clone (Go shares slices/maps/pointers, SetFrom copies; a Value's static type cannot prove the copy exact); otherwise reported.
- 2026-12-05 (T2): the "uses package reflect (...)" diagnostic says "GBC's reflect" instead of "GBC's read-only reflect"; New, Zero, MakeSlice, MakeMap(WithSize) and Append left the unsupported list.
- 2026-12-05 (T2): a borrowed x in an unwrapped reflect.ValueOf(x) is cloned by the repair loop only when the clone is exact (strings, scalars), as Go copies it into the Value.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Follow-up questions (for close-out; not decided here)
- Build-then-store: Go fills a `reflect.New`/`MakeMap`/`MakeSlice` Value and then `Set`s it (mapstructure: 28 + 24 sites). GBC could lend the owned `any` to a MutValue and move it into the target at `Set`, but Go keeps using the filled Value after `Set` (sharing); needs a design and its soundness argument (decision needed (soundness) if pursued).
- Settable Values returned by helpers (toml `rvalue`/`indirect`, mapstructure `dereferencePtrToStructIfNeeded`): a MutValue result tied to a parameter's lifetime.
- `reflect.New(t)` used read-only (go-querystring: an encoder's zero value) and `Type.Implements`.

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Design 0057, plan moved to active, tasks T1-T3, this file; 0038 A4 decided.

### Session: 2026-12-05, implementation T1
- Reflection data, runtime externs and reflect.MutValue; fixtures reflect_mutvalue{,_panics,_gbc} (run) and reflect_mutvalue{,_types} (fail); reflect/json/xml/template fixtures, differential tests and sanitize green; docs updated.
- Noted, not changed: Go input `reflect.ValueOf(&t)` gives a struct Value today (the read path lends the pointee), so `.Elem()` on it panics where Go returns the struct; T2's MutValueOf follows Go.

### Session: 2026-12-05, implementation T2
- Translator rule for Go reflect setters (reflectmut.go; hooks in modes.go argModes/initialMode, repair.go, uses.go); fixtures and docs (0057, limitations, testing counts).
- Bugs found, not fixed (pre-existing translator gaps, worked around in the fixture): a comma-ok assertion on a borrowed `any` to a Copy type gives `ref[int]` (`int64(n)` and `n < 0` fail to translate); ranging over a slice or map asserted from a borrowed `any` fails ("cannot range over reference items"); passing such an asserted map to a borrowing parameter gives `&sub` ("references to references"). Also: TestGoStillBuilds fails on M65's testdata/run/empty_slices.go (`go vet`: append with no values).

### Session: 2026-12-05, implementation T3
- Ecosystem re-run of toml, mapstructure, go-querystring (and the six modules whose tests were blocked:reflect, unchanged); new blocker kind reflect-setter; manifest (8 lines), docs/ecosystem.md, stdcov, performance.md, 0057 Status implemented.
- 2026-12-05 — close-out: plan moved to plans/done/, retrospective written (coordinator).
