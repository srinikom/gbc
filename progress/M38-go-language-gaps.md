# Progress: M38-go-language-gaps

## Current State  (rewritten each session)
- T1 done (local types, 037654d), T2 done (5bbbd6a, keyed literals), T3 done (f77cb99, new(expr)/AsType/clear). Next: T4 (range-over-func iterators).
- Known for T6 (translator): helpers the translator hoists to package level (_box_T) cannot name a local type; translating Go by Example sorting-by-functions needs that handled.

## Decisions  (append-only, one line each)
- 2026-11-21 (planning, human): approved with its design doc(s); M37-M42 implemented one at a time in priority order. Planning answers are listed in the plan's Design section.
- 2026-11-21 (T1): local types are TypeNames declared in the block scope during checking (no AST hoisting); unique internal names with a '·N' suffix, stripped by GoName and by diag.List.Add. %T of a local type in a generic instance prints the instance's type arguments (Go does).
- 2026-11-21 (T3): clear takes an explicit mut borrow (clear(mut(m))), like 0033's examples; the translator (T6) adds mut() for Go's clear(m).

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
