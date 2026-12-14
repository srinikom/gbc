# Progress: M51-c-package-tree

## Current State  (rewritten each session)
- **Closed 2026-12-03** (planning session, close-out at the human's request): T1-T14 done (T1 83f6be1 ... T14 4a17aba); retrospective in the plan; plan and tasks in `plans/done/`. The program.h split is queued as M54; GBC input without -g is documented, not changed.

## Decisions  (append-only, one line each)
- 2026-12-02 (planning, human): approved; design 0041.
- 2026-12-02 (planning, human): Autonomy (human, 2026-12-02): a task that needs a design decision the plans do not cover is set to blocked with "decision needed" in Progress, and work continues with the next ready task; stop only when nothing is ready.
- 2026-12-03 (T13): 0041 question 6 answered from measurements: instance files compiled in batches split at UnitSplitBytes (all.c, all#2.c), replacing T6's single unit.
- 2026-12-03 (T11): -release uses -fwhole-program (gcc; clang ignores it) to restore internal linkage instead of emitting static/external variants of every definition.
- 2026-12-03 (T8): a work directory is emptied only if gbc wrote it (.gbc-work marker); otherwise refused. Two generated files at one path are an error (user packages under gbc/ or std/; docs/limitations.md).
- 2026-12-03 (T7): 0041 question 4 answered from measurements: the 256 KB split is kept, per Go file.
- 2026-12-03 (T6): instance helper files are compiled together in one unit (gbc/instances) that includes each; per-file compilation is decided by T13's measurements (0041 unresolved question 6). Type definitions stay guarded in headers; generic function instances stay in their generic's package unit.
- 2026-12-03 (close-out, human): the T10 plan change request (split gbc/program.h) is queued as M54 rather than added as T15; GBC-syntax input keeps building without -g (retired for users in M53), documented in docs/limitations.md.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- 2026-12-03 (T10, decision needed; resolved at close-out: queued as M54): move what is left in gbc/program.h (closure environments and spawn records, shared helpers, instance prototypes, forward typedefs of composite types) into the package headers or per-instance headers, so a unit includes only its package's headers and their imports. Today an exported-type change recompiles every user unit, not only importers (0041 decision 5 says "recompiles its importers"). Suggested as a new task after T10, before T13's measurements; not in any current task.

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-02, planning
- Planned in the Go source mode review; approved by the human.
- 2026-12-02 T1: inventory table in 0041 (83f6be1). Finding: gbc_tN, environment and descriptor names come from program-wide counters; T2 must replace them for per-package stability.
- 2026-12-02 T2: mangling (a7a2a4b). Old prefixes merged a/b_c and a_b/c (link failure); instance names merged util.T from two packages (C type conflict). Both fixed and covered by testdata/pkgs/run/samename. Corrected T1's table: the program-wide counters are T4-T6's, not T2's.
- 2026-12-03 T3: per-package headers (cf633e0). Shared composite and instance definitions are emitted guarded (GBC_DEF_) in every header that holds them by value, until T6 gives them their own files.
- 2026-12-03 T4: private headers (d3459b6). With helpers still shared, a function or type a helper uses counts as public, so private headers mostly hold unexported variables until T5.
- 2026-12-03 T5: named-type helpers in their package (83a1e67); size neutral. First make check failed the release tests: the one-file program got both the static and the external copy of each moved helper; unit bodies now take a oneFile flag.
- 2026-12-03 T6: instances (9ccdfaa). Bug found on the way: gbc_mzero_ (zero value of map lookups, compared by address for comma-ok) must be defined once too, or a lookup in an instance file returned another unit's copy (maps.go printed nothing for a missing key). Decision: instance files compiled as one batch unit until T13 measures Q6.
- 2026-12-03 T7: one unit per Go file (eea452d). Q4 answered: split kept (4.0 s vs 14.8 s). Source-less code (variable initializers) first collided with a file named after the package (std strconv link failure); now _package.c.
- 2026-12-03 T8: tree on disk (b4a108d). Units renamed to tree paths (visible in -x and compiler errors; one-time cache miss); the shared prelude and program header became files every unit includes; -work refuses a non-empty directory without the .gbc-work marker; long instance file names hashed (a latent 255-byte limit since T6).
- 2026-12-03 T9: #line for GBC input (0b7bc6a). gbc build still compiles GBC input without -g (Go input has it, 0040); not changed here, noted in 0041.
- 2026-12-03 T10: user units cached (59d4f48). Body edit: one unit; API change: every user unit (program.h includes all package headers): plan change requested.
- 2026-12-03 T11: unity release (03cb6e3). perf is unavailable (perf_event_paranoid 4): noise judged by machine-code comparison and repeated medians.
- 2026-12-03 T12: build.ninja and compile_commands.json (5362301); emit-c -tree now takes the build flags of the command line.
- 2026-12-03 T13: measurements (8dac3a9). Warm/body-edit builds 2-3x faster; cold +22% (module) and instance-heavy +27% are regressions, recorded. Q6: 256 KB instance batches.
- 2026-12-03 T14: docs (4a17aba). Milestone tasks complete; close-out pending (planning session).
