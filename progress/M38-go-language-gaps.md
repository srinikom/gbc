# Progress: M38-go-language-gaps

## Current State  (rewritten each session)
- T1 done (local types, 037654d), T2 done (5bbbd6a, keyed literals), T3 done (f77cb99, new(expr)/AsType/clear), T4 done (13d7514, range-over-func), T5 done (library iterators). Next: T6 (translator, manifest flips, fuzz, milestone acceptance).
- Known for T6 (translator): helpers the translator hoists to package level (_box_T) cannot name a local type; translating Go by Example sorting-by-functions needs that handled. Go `slices.All(s)` / `maps.Keys(m)` must translate to `slices.All(&s)` / `maps.Keys(&m)`, and loop variables bound to lent elements need `*w` where used as values.

## Decisions  (append-only, one line each)
- 2026-11-21 (planning, human): approved with its design doc(s); M37-M42 implemented one at a time in priority order. Planning answers are listed in the plan's Design section.
- 2026-11-21 (T1): local types are TypeNames declared in the block scope during checking (no AST hoisting); unique internal names with a '·N' suffix, stripped by GoName and by diag.List.Add. %T of a local type in a generic instance prints the instance's type arguments (Go does).
- 2026-11-21 (T3): clear takes an explicit mut borrow (clear(mut(m))), like 0033's examples; the translator (T6) adds mut() for Go's clear(m).
- 2026-11-21 (T4): returning an iterator (0034 decision 1) needed a representation: a returned borrowing literal gets a heap environment owned by the func value (by-value Copy captures, spawn path); func locals release it at the end of their storage, invisible to the borrow checker. Implementation detail under decision 1, recorded in 0034's implementation notes.
- 2026-11-21 (T4): the loop is an AST rewrite in the checker (Go's own lowering). defer in the body records argument values in function-level slices and replays them from a deferred wrapper; the deferred function is evaluated at exit (limitation recorded).
- 2026-11-21 (T4): the translator keeps literals returned as iter.Seq/Seq2 borrowing so the gocompat iterator fixtures translate; T6 handles owning iterators and captured owned values.
- 2026-11-21 T5: library iterators lend non-Copy elements as ref[T]; the checker picks unexported xCopy (copyable type args) / xRef (iterator yields a reference: clone) variants of a std function, like 0030 decision 6. Map keys are yielded as copies (always basic types), a narrowing of 0034 decision 2 recorded in 0034's notes.
- 2026-11-21 T5: strings.SplitSeq/FieldsSeq split eagerly when the loop starts (same results as Go's lazy versions).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-11-21, planning
- Planned from the Go by Example run; design doc(s), plan and tasks written; approved by the human.

### Session: 2026-11-21, implementation (T1)
- Local type declarations; run (gocompat + GBC) and fail fixtures; docs. make check green.

### Session: 2026-11-21, implementation (T2)
- Keyed array/slice literals; run (gocompat + owned/panic) and fail fixtures; docs. make check green.

### Session: 2026-11-21, implementation (T3)
- new(expr), errors.AsType, clear; run and fail fixtures; docs. make check green.

### Session: 2026-11-21, implementation (T4)
- iter package, returned iterators (heap env), range-over-func rewrite with all exits, protocol panic, defer in body; fixtures; docs. make check, sanitize, tsan green.
- 2026-11-21 T5 (agent): slices/maps/strings iterators, variant selection, iter.Seq inference; differential test + iter_library fixture match Go; make check green, sanitize green on affected fixtures.
