# Progress: M38-go-language-gaps

## Current State  (rewritten each session)
- All tasks done: T1 (037654d), T2 (5bbbd6a), T3 (f77cb99), T4 (13d7514), T5 (ef06943), T6 (translator, Go by Example, docs). Milestone acceptance evidence is in T6. Next: close-out (planning session).
- Known after T6: ranging over a map whose key is a type parameter and using the key as a value does not translate (pre-existing; GBC binds the key as ref for non-Copy instantiations, as a value under the Copy archetype); recorded in docs/limitations.md.

## Decisions  (append-only, one line each)
- 2026-11-21 (planning, human): approved with its design doc(s); M37-M42 implemented one at a time in priority order. Planning answers are listed in the plan's Design section.
- 2026-11-21 (T1): local types are TypeNames declared in the block scope during checking (no AST hoisting); unique internal names with a '·N' suffix, stripped by GoName and by diag.List.Add. %T of a local type in a generic instance prints the instance's type arguments (Go does).
- 2026-11-21 (T3): clear takes an explicit mut borrow (clear(mut(m))), like 0033's examples; the translator (T6) adds mut() for Go's clear(m).
- 2026-11-21 (T4): returning an iterator (0034 decision 1) needed a representation: a returned borrowing literal gets a heap environment owned by the func value (by-value Copy captures, spawn path); func locals release it at the end of their storage, invisible to the borrow checker. Implementation detail under decision 1, recorded in 0034's implementation notes.
- 2026-11-21 (T4): the loop is an AST rewrite in the checker (Go's own lowering). defer in the body records argument values in function-level slices and replays them from a deferred wrapper; the deferred function is evaluated at exit (limitation recorded).
- 2026-11-21 (T4): the translator keeps literals returned as iter.Seq/Seq2 borrowing so the gocompat iterator fixtures translate; T6 handles owning iterators and captured owned values.
- 2026-11-21 T5: library iterators lend non-Copy elements as ref[T]; the checker picks unexported xCopy (copyable type args) / xRef (iterator yields a reference: clone) variants of a std function, like 0030 decision 6. Map keys are yielded as copies (always basic types), a narrowing of 0034 decision 2 recorded in 0034's notes.
- 2026-11-21 T5: strings.SplitSeq/FieldsSeq split eagerly when the loop starts (same results as Go's lazy versions).
- 2026-11-21 T6: Go `iter.Seq[T]` is kept, not mapped to `iter.Seq[ref[T]]` as the task description suggests: Go iterators yield copies, which exact clones preserve, and lending would change the signature for the iterator's other callers. No acceptance item needs the mapping; a planning session may revisit.
- 2026-11-21 T6: Go by Example pointers is `shape`, not `ok`: it prints `&i`, a random address in Go (GBC prints the value), so no run can match exactly. range-over-iterators is `ok flags=-rc` (its list's head and tail alias).
- 2026-11-21 T6: maps.Equal added to the library (Go by Example maps uses it), ahead of M41's maps package.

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
- 2026-11-21 T6 (agent): translator maps clear, errors.AsType, library-iterator borrows, lent loop variables (in place or clone), captured rc reads in closures; maps.Equal; translate fixture iterators + fail/iterators; 7 Go by Example programs flipped; 0033/0034 implemented, 0016, gbc_vs_go, limitations, testing updated; make check, make gobyexample, FuzzCompile/FuzzTranslate 120 s green.
