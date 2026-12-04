# Progress: M50-go-module-dependencies

## Current State  (rewritten each session)
- T1-T9 done (2026-12-04): required modules resolve through `go list` (internal/gomod), vendor works, the module cache stays read-only, dependency diagnostics are at module@version paths with gbc.hints suggestions, gbc.hints is parsed, applied and written (`-hints`), unreachable dependency code is pruned, reachable reflect/unsafe/cgo is one error with the call chain.
- Next: T10 corpus selection, then T11 harness (needs network: `make ecosystem`), T12-T14 (corpus results), T15 docs.
- make check: not yet green for this milestone. The T1 run timed out in internal/driver (TestMutations, external load); a driver-only re-run with -timeout 60m passed (1554.9s). A milestone-wide make check must run before close-out and be cited in every task's evidence (AGENTS.md batching).

## Decisions  (append-only, one line each)
- 2026-12-02 (planning, human): approved; design 0040 decisions 6 and 8.
- 2026-12-02 (planning, human): Autonomy (human, 2026-12-02): a task that needs a design decision the plans do not cover is set to blocked with "decision needed" in Progress, and work continues with the next ready task; stop only when nothing is ready.

- 2026-12-04 (T8): pruning applies to required modules' packages only; the main module is translated whole so its errors stay visible.
- 2026-12-04 (T9): reflect/unsafe/cgo are detected by the translator (one error per reachable function, with the chain); a missing stdlib function is left to the checker on lowered code (only it knows which calls the translator rewrites, e.g. sort.SliceStable) and gains "; reached (chain)".
- 2026-12-04 (T9): "a //gbc:unsupported hint replaces the function" is read as: the body is not compiled and the single error moves to the program's call with the hint's reason. A reachable unsupported function stays an error (M48 T16), so the hint does not make such a program build; only a twin does. A planning session may want to revisit this, e.g. for methods reached only through an interface conversion's method set.
- 2026-12-04 (T4): a dependency fix that is a statement directive (clone/take) cannot be a hint; the message says so and points to a twin in a fork.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- 2026-12-04 (T10): T10 says the corpus list and reasons go in the plan's "Plan changes" table, which an implementation session may not edit. They are recorded in docs/ecosystem.md (criteria, 28 modules with versions, line counts, licences and reasons, plus the excluded modules) and ecosystem/corpus.txt (the pinned list the harness reads). Request: a planning session adds a Plan changes row pointing at docs/ecosystem.md, or accepts it as the record.

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-02, planning
- Planned in the Go source mode review; approved by the human.

### Session: 2026-12-04, implementation (T1-T9)
- T1 25a04ae, T5 0c17849, T6 26694e1, T7 7973e05, T2 19eac21, T3 bdaff92, T4 a644c50, T8 73a7cec, T9 6c33cb1. Fixtures under testdata/gosrc/{deps,hints,vendored,depdiag,prune,unsup}; tests in internal/gosrc (deps_test, hints_test, unchanged_test) and internal/translate (writehints_test).
- Found while writing the T9 twin: a parameter whose only use is a conversion to `any` is inferred owned (so callers move), and `nil` cannot be passed to a `view[int]` parameter. The fixture pins `//gbc:param a=view b=view` and avoids nil; not fixed here.
