# Progress: M50-go-module-dependencies

## Current State  (rewritten each session)
- **Closed 2026-12-04** (planning session, close-out at the human's request): all tasks done; retrospective in the plan; plan and tasks in `plans/done/`.

## Decisions  (append-only, one line each)
- 2026-12-02 (planning, human): approved; design 0040 decisions 6 and 8.
- 2026-12-02 (planning, human): Autonomy (human, 2026-12-02): a task that needs a design decision the plans do not cover is set to blocked with "decision needed" in Progress, and work continues with the next ready task; stop only when nothing is ready.

- 2026-12-04 (T8): pruning applies to required modules' packages only; the main module is translated whole so its errors stay visible.
- 2026-12-04 (T9): reflect/unsafe/cgo are detected by the translator (one error per reachable function, with the chain); a missing stdlib function is left to the checker on lowered code (only it knows which calls the translator rewrites, e.g. sort.SliceStable) and gains "; reached (chain)".
- 2026-12-04 (T9): "a //gbc:unsupported hint replaces the function" is read as: the body is not compiled and the single error moves to the program's call with the hint's reason. A reachable unsupported function stays an error (M48 T16), so the hint does not make such a program build; only a twin does. A planning session may want to revisit this, e.g. for methods reached only through an interface conversion's method set.
- 2026-12-04 (T4): a dependency fix that is a statement directive (clone/take) cannot be a hint; the message says so and points to a twin in a fork.
- 2026-12-04 (close-out, human): closed; no open plan change requests.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (all resolved at close-out, 2026-12-04)
- 2026-12-04 (T10): T10 says the corpus list and reasons go in the plan's "Plan changes" table, which an implementation session may not edit. They are recorded in docs/ecosystem.md (criteria, 28 modules with versions, line counts, licences and reasons, plus the excluded modules) and ecosystem/corpus.txt (the pinned list the harness reads). Request: a planning session adds a Plan changes row pointing at docs/ecosystem.md, or accepts it as the record.

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-02, planning
- Planned in the Go source mode review; approved by the human.

### Session: 2026-12-04, implementation (T1-T9)
- T1 91f8009, T5 611705d, T6 e3813c4, T7 1459c08, T2 7fd1b0b, T3 5405fc5, T4 581f7f3, T8 42771cc, T9 4cd228d. Fixtures under testdata/gosrc/{deps,hints,vendored,depdiag,prune,unsup}; tests in internal/gosrc (deps_test, hints_test, unchanged_test) and internal/translate (writehints_test).
- Found while writing the T9 twin: a parameter whose only use is a conversion to `any` is inferred owned (so callers move), and `nil` cannot be passed to a `view[int]` parameter. The fixture pins `//gbc:param a=view b=view` and avoids nil; not fixed here.

### Session: 2026-12-04, implementation (T10-T15)
- T10 2e9482c (corpus), T11 e1cba3b (harness), T12 94887f4 (blocker report), T13 ffa28ee (directives per KLOC), T14 630ab3e (differential runs), T15 91d26a2 (docs).
- The corpus runs found three bugs, fixed as maintenance: c994f61 (translator crash in mutex planning), 1e07d21 (//gbc:clone suggested on a declaration line), cec42d2 (//gbc:result borrows suggested where rejected).
