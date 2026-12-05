# Progress: M57-consuming-receivers

## Current State  (rewritten each session)
- T1 done: GBC borrow conversions `ref[T](r)`, `mut[T](r)` (types, IR, codegen; borrow checker unchanged).
- T2 done: the translator lends named slice conversions passed to borrowed parameters or used as receivers (`sort.Sort(byAge(people))` translates and runs as in Go).
- T3 done: `//gbc:recv own`; `gbcsyntax/fail/recv_move` and `gbcsyntax/run/cleanup_paths` converted to Go.
- T4 done: owning method values inferred from escape, `go v.M()` of value receivers and `go f()` of local closures; `gbcsyntax/run/conc_scoped` converted to Go.
- All tasks done; ready for close-out by the coordinator. Left for the coordinator: full `make check` on merge (T1 touched codegen: `make sanitize` was run for its fixture only).

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): consuming receivers by the directive //gbc:recv own (value receivers only), not inferred from the body.
- 2026-12-05 (planning, delegated): a consuming method cannot implement an interface method (GBC already rejects; the translator words it in Go terms).
- 2026-12-05 (planning, delegated): owning method values inferred from escape, as function literals; Copy receiver of a pointer method rejected when sharing is observable.
- 2026-12-05 (planning, delegated): go v.M() of a value receiver becomes go (&v.M)(...); pointer receivers stay rejected.
- 2026-12-05 (planning, delegated): sort.Sort(byAge(people)) via a new GBC borrow conversion mut[T](r)/ref[T](r); move-and-restore rejected (differs under recovered panics).
- 2026-12-05 (planning, delegated): sort.Reverse out of scope (needs an interface holding a borrow).
- 2026-12-05 (T1): ref[T](r) also accepts a mut r (a shared reborrow), and the operand is lowered as a call argument (a mut variable is reborrowed, not moved), so mut[T](m) can be used repeatedly on a mut parameter; 0044 decision 6 refined.
- 2026-12-05 (T2): a slice parameter (not a receiver) converted for a borrowed use stays owned (a view has no header to lend); its caller moves it.
- 2026-12-05 (T3): a consuming call through a pointer or out of a field is not an escape of the root variable; GBC reports the move out of the place, with the copy advice.
- 2026-12-05 (T4, soundness-preserving): a method value of a //gbc:recv own method is rejected rather than made owning, because GBC (soundly) has no once-callable closure; 0044 decision 4 revised.
- 2026-12-05 (T4): `go f(...)` of a local closure makes it owning (needed by conc_scoped; Copy captures checked by capturecopy.go as for other owning closures).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Found, not fixed
- Ranging over a slice of owning closures and calling the element (`for _, g := range fs { g() }`) is rejected ("cannot call *g through a shared reference"); indexing works. Candidate for M61.
- A `wg.Go` literal reading a Copy variable that the loop changes afterwards (racy in Go) gets a copy in GBC; the translator does not report it (race-free programs are unaffected).

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Wrote 0044, the plan and tasks; moved the plan to plans/active/.

### Session: 2026-12-05, implementation (T1-T4)
- T1: borrow conversions in types/IR/codegen with GBC-syntax run, fail and type fixtures; sanitize on the run fixture.
- T2: lendconv.go; run (gocompat, with a recovered panic in Less), translate and translate/fail fixtures.
- T3: //gbc:recv own (directive, pins, moving calls, interface wording, advice); run, drop, fail, translate/fail fixtures; two gbcsyntax fixtures converted.
- T4: owning method values and go of value receivers/closures; run, fail, translate/fail fixtures; conc_scoped converted.
- 2026-12-05 — close-out: plan moved to plans/done/, retrospective written (coordinator).
