# Progress: M61-translator-corpus-gaps

## Current State  (rewritten each session)
- Plan approved 2026-12-05 under the human's delegation; design 0043 accepted (delegated), now Status: implemented.
- All tasks T1-T9 done (2026-12-05). The plan is ready for close-out in a planning session (not done here).
- Corpus after M61, rebased onto main (M41, M56 merged; manifest rewritten, `make ecosystem` green): not-addressable, fmt-interface, errors-as, string-bytes 0 errors; nil-reference 15, waitgroup 6, global-mutation 30; 3 of 57 packages ok, 1 needs-hints (x/mod/semver); 19 stop on other translator messages (docs/ecosystem.md "M61 re-run").
- T2-T8 were implemented in one tree and committed one task at a time; the corpus was measured once for them (per class) and again for T9.
- Full `make check` not run in this session: coordinator, on merge.
- Open: decisions needed in Blockers (nil receivers; global mutation and shared WaitGroups, soundness); two bugs found (Blockers).

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): all eight classes designed in 0043; mechanical: not-addressable, errors-as, string-bytes, sentinel re-export.
- 2026-12-05 (planning, delegated): fmt-interface by implicit boxing of every type with a value descriptor (amends 0019 decision 4), not by extending the M37 `_show` helpers: only the run-time descriptor can follow values through `[]any` forwarding and interface-to-interface conversions.
- 2026-12-05 (planning, delegated): global-mutation translates only variables written by one `init` alone (combined initializer); writes after initialization stay rejected (soundness decision, Blockers).
- 2026-12-05 (planning, delegated): nil-reference folds comparisons of never-nil references to constants; nil-able references are out of scope.
- 2026-12-05 (planning, delegated): waitgroup translates Add(1)/Add(n)-before-a-loop with a last or deferred Done to wg.Go; shared WaitGroups stay rejected (soundness decision, Blockers).
- 2026-12-05 (planning, delegated): M45 folded in as T8: sentinel initialisers only (errors.New, fmt.Errorf per 0028, another sentinel); 0013's order; 0014 and 0028 amended.

- 2026-12-05 (T1, implementer): a borrowed temporary in a switch case expression is no longer hoisted before the switch (Go evaluates it only when the earlier cases fail): rejected instead, like a for post statement.
- 2026-12-05 (T1, implementer): nested hoisted temporaries are declared innermost first, then in source order (fixes `_t1 := f(&_t2); _t2 := ...`).
- 2026-12-05 (T2, implementer): a T stored by value whose Go String/Error/GoString has a pointer receiver is rejected by the translator, not skipped as the acceptance item expected: GBC calls ref methods on interface contents (0005), and a Go value receiver of a non-copyable type is lowered to ref too, so the two cannot be told apart at run time without a new descriptor field. 0043 decision 2 records it.
- 2026-12-05 (T2, implementer): a value passed for a fixed ref[I] parameter is borrowed for the call (borrowAnyArg, as for ...ref[any]) and carries the borrowed value descriptor; an interface or box argument still passes as &x.
- 2026-12-05 (T2, implementer): owned value descriptors (gbc_typeo_*) use T's ref methods for fmt; borrowed value descriptors keep 0032 decision 6's direct-operand rule; gbc_type gains a `value` flag, and interface-to-interface conversion picks the vtable by it.

- 2026-12-05 (T3, implementer): a combined initializer requires each variable declared alone (one name per spec) in the init's file; an init writing one variable keeps the M37 path unchanged.
- 2026-12-05 (T4, implementer): a pointer receiver compared with nil stays rejected (folding changes Go behaviour; Blockers). A pointer parameter folds only when the function is unexported, used only by calls, and every call passes &x, new(T) or a never-nil field; otherwise it keeps the M37 nil-able box form.
- 2026-12-05 (T5, implementer): errors.As is translated as the leftmost operand of an &&/|| chain in an if condition (negated or not), with the target's declaration hoisted before the if (hoistDecl, braced for else-if/init via hoistAnchor); other positions stay rejected with the existing messages.
- 2026-12-05 (T6, implementer): the runtime's new rune helpers are gbc_runes_count/gbc_runes_decode/gbc_str_from_runes (gbc_rune_count already existed with another meaning); a borrowed string or slice converts through the borrow and copies.
- 2026-12-05 (T7, implementer): wg.Add is removed only when it is provably matched (Add(1) right before the go statements it counts, or Add(n) right before a loop with exactly one top-level go per iteration and no break/continue/goto/return); every other Add of a rewritten WaitGroup is now rejected instead of silently dropped.
- 2026-12-05 (human): waitgroup (0043 decision 7) → option (b), a counting WaitGroup shared through arc whose goroutines may not borrow; queued as M63-shared-waitgroup.
- 2026-12-05 (human): global-mutation (0043 decision 3) → keep rejecting plain writes (as safe Rust), and queue checked one-time initialization (Rust's OnceLock): M86-set-once-globals.
- 2026-12-05 (human): nil receivers (0043 decision 4) → nil-able receiver form, queued as M87-nilable-receivers; rejected until it ships.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- **Bug found (T2, not fixed, documented in docs/limitations.md).** A value-receiver `String` of a non-copyable type is ignored when the value is a direct `fmt` operand, goes through a borrowed interface parameter, or through a `fmt` function value (the translator lowers the receiver to `ref`; 0032 decision 6's direct-operand rule does not call ref methods). Pre-existing; a fix needs a descriptor flag for "Go value receiver" (planning).
- **Decision needed (Go compatibility, not memory safety), nil receivers (T4, 0043 decision 4).** `if r == nil` on a pointer receiver (fatih/color, shlex, semver, mapstructure, test helpers; 10 errors in 7 packages). GBC borrows the receiver, so a method call on a nil pointer panics in GBC where Go runs the method. Options: (a) keep rejecting (current); (b) fold to false and accept the different behaviour for nil receivers (memory-safe, a Go-compat divergence to list in docs/limitations.md); (c) translate such methods with a nil-able receiver (`ref[*T]`-like, a new receiver form). Needs the human.
- **Bug found (pre-existing, T4).** A pointer parameter compared with nil (M37 nil-able box, `ref[*T]`) cannot take `&local` ('cannot borrow reference variable _t1') or `nil` ('cannot use nil (untyped nil) as ref[*T] value'); testdata/translate/fail/nilarg.go pins the second. T4's fold covers the callers that never pass nil.
- **Decision needed (soundness), global-mutation (0043 decision 3).** Package-level variables written after initialization outside a mutex pattern (`func SetClock(c Clock) { clock = c }` in samber/lo/internal/xtime, uuid's `clockSeq`/`nodeID`, test setup assigning globals, `flag.BoolVar(&global, ...)` in toml's tomlv). Options: (a) keep rejecting (current; chosen for M61); (b) an automatic guard mutex locked by every access of the variable (sound, but changes blocking behaviour and deadlocks on re-entry, e.g. a method of the guarded value that reads the variable again); (c) a `//gbc:` directive asserting the variable is only used by one goroutine (unchecked: a data race GBC cannot detect). (b) and (c) need the human.
- **Decision needed (soundness), waitgroup (0043 decision 7).** A `sync.WaitGroup` stored in a struct or passed by pointer and shared with goroutines (`errgroup.Group.wg`, `singleflight`'s `call.wg`). Its goroutines are not scoped by any local GBC can see, so their borrows cannot be bounded. Options: (a) keep rejecting (current; chosen for M61); (b) a counting WaitGroup type whose goroutines may not borrow (only `go` statements, which already cannot), shared through `arc` (new type and translation of the struct to shared ownership); (c) accept `Add`/`Done` anywhere (unsound: goroutines could outlive borrowed data). (b) is a language decision for the human.

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Corpus re-run with diagnostics; every site of the eight classes read; design 0043 written; plan approved under delegation and moved to plans/active; tasks T1-T9 written.

### Session: 2026-12-05, implementation
- T1: temporaries in conditions and initializers (condhoist.go); corpus: 9 packages moved off not-addressable.
- T2: implicit boxing of every value with a value descriptor; M37 printiface removed; pointer-receiver String of a stored value rejected; corpus: fmt-interface 17 packages/121 errors -> 0.
- T3: combined initializer for an init writing several variables (globals.go combinedInit/genCombinedInit); corpus: global-mutation 35 -> 29 errors (semver, x/text cases, spew bypass).
- T4: borrowing-struct pointer fields and never-nil parameters compared with nil fold to constants (nilfold.go); receivers stay rejected (Blockers); corpus: nil-reference 91 -> 15 errors.
- T5: errors.As forms (negated, leftmost in a chain, initialized targets, else-if, if-init); corpus: errors-as 7 packages -> 0 (pkg/errors's interface-target forwarding gets a precise message).
- T6: []rune(string), string([]rune), conversions through borrows (runtime, codegen, types, ir); sanitize ok; corpus: string-bytes 58 errors -> 0.
- T7: WaitGroup shapes to wg.Go (Done last or deferred; Add(1)/Add(n) checked); corpus: waitgroup 18 -> 6 errors (samber/lo x3).
- T8: sentinel re-exports in user packages keep the source's identity (types/pkg.go); corpus: doublestar's two sentinel errors gone.
- T9: corpus re-run, manifest rewritten (21 packages changed), docs/ecosystem.md M61 section, 0043 implemented, counts in testing.md/limitations.md.
- Rebased onto main (4767b22; plan commit dropped). Conflicts: generate.go (M41 handledFlag + T1 resetCondHoists; M57 lendConversion now checked before T2's ref[I] early return, so sort.Sort(byAge(x)) keeps lending), globals.go (M56 genAtomicUse + T3 helpers), ROADMAP.md (regenerated), docs/testing.md (recounted). Re-verified; corpus re-run and manifest rewritten in T9.
- 2026-12-05 — close-out: plan moved to plans/done/, retrospective written (coordinator).
