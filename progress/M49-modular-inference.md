# Progress: M49-modular-inference

## Current State  (rewritten each session)
- T1-T10 done (2026-12-04): summaries, the bottom-up driver with the three accepted rules, cross-package interfaces, API stability tracing, the per-package summary cache (memory and disk, seeded by one whole-program analysis when cold), standard-library summaries, parallel analysis, the 201-package scale benchmark (docs/performance.md) and docs. Milestone-wide make check green at d6b2aad.
- Ready for close-out (planning session): retrospective, Q8 in 0040 (answered: yes under rules 1-3, with the listed limits), and confirming //gbc:param on interface methods (Decisions, T4).

## Decisions  (append-only, one line each)
- 2026-12-02 (planning, human): approved; design 0040 decision 1 (inference step) and open question 8.
- 2026-12-02 (planning, human): Autonomy (human, 2026-12-02): a task that needs a design decision the plans do not cover is set to blocked with "decision needed" in Progress, and work continues with the next ready task; stop only when nothing is ready.
- 2026-12-04 (human, answering T1's decision needed): accept 0040's rules for upward facts: interface modes unify only within the interface's package; each package is decided from its own code, conservatively, with directives to override; -rc in an importer is an error suggesting //gbc:shared. T1 unblocked.
- 2026-12-04 (T3): "conservatively" for pointer results is read as: a pointer result of exported API (exported function or method of an exported type, outside package main) is always mut, as the T1 rule text says ("mut results when an exported accessor's result is a pointer"); slice results count only the own package's writes.
- 2026-12-04 (T3): a //gbc:borrows struct with an exported borrowing field is a borrowing struct even if its own package stores nothing (importers may set the field).
- 2026-12-04 (T4): the rule's "a //gbc: directive in A overrides" is implemented for interface parameters by accepting //gbc:param on interface methods (named parameters; also as a method I.M hint). It is a new placement of an existing directive; a planning session may want to confirm it in 0040's directive catalog.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-02, planning
- Planned in the Go source mode review; approved by the human.

### Session: 2026-12-04, implementation
- T1: inventory written into 0040; blocked on the human's review (acceptance) and the upward-fact rules.
- T1 done after the human's review (2026-12-04).
- T2 edeac8b: summary format with round-trip tests.
- T3 51d2351: bottom-up driver. Probing showed facts leaking upward beyond the fixtures: function values, -rc, borrowing structs, pointer results written by importers, interface parameter modes. All but the last now follow the rules; interface parameter modes go to T4. The probe also found the driver dropping errors in an import's file that only the importer's analysis produced; fixed before commit (diagnostics are deduplicated, not filtered).
- T4 a8c131e: interface parameter modes are package-local; //gbc:param on interface methods. Found: a composite literal passed directly to an interface parameter (a.Feed(Zero{}, xs), with a value receiver) lowers to the invalid `&&_t1`, a pre-existing translator bug, to be fixed as maintenance.
- T5 b7bd1aa: per-package cache entries and API-change tracing (TestAPIStability).
- T6 1db910d: summary cache on disk; cold runs seed it from one whole-program analysis (package-by-package cold was 7x slower); program reachability computed by a pre-pass, since pruning and "unsupported code reached from main" are program-level facts; implementations in packages that do not import the interface's package keep their own modes (error at the first conversion on mismatch).
- T7 2ffdc94: stdsig backed by std summaries. T8 542e7be: parallel analysis, deterministic. T9 e1503cc: scale benchmark (make scale). T10 d6b2aad: docs.
- Maintenance fix ca013ea (the &&_t1 bug noted under T4), progress/maintenance.md.
- Milestone-wide make check at d6b2aad: green (driver 1529 s), cited in every task's evidence.
