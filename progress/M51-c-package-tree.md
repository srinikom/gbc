# Progress: M51-c-package-tree

## Current State  (rewritten each session)
- T1 (f66b69d), T2 (2392fe1), T3 (90c1494), T4 (571f5e1), T5 (f41b23c), T6 (0a9ffc1), T7 (bb115d8), T8 (e6bd230), T9 (7a99b0c), T10 (99be467), T11 (4852a33), T12 (5362301), T13 (2654c45) done. T14 in progress (docs).
- Units include the package headers and then a program header for what T4-T6 move (composites and instances, closure environments, unit-local prototypes, helpers, descriptors).
- Maintenance fixes on the way (progress/maintenance.md): 7c6c648 (closure environments in same-named packages), 2e1cb78 (context.go race), cb75c76 (checker merged instances over []x/util.T and []y/util.T).
- Work order on this branch (human, 2026-12-02): M47, M51, M48, M49, M50, M52, M53; M40-M42 stay with main.

## Decisions  (append-only, one line each)
- 2026-12-02 (planning, human): approved; design 0041.
- 2026-12-02 (planning, human): Autonomy (human, 2026-12-02): a task that needs a design decision the plans do not cover is set to blocked with "decision needed" in Progress, and work continues with the next ready task; stop only when nothing is ready.
- 2026-12-03 (T13): 0041 question 6 answered from measurements: instance files compiled in batches split at UnitSplitBytes (all.c, all#2.c), replacing T6's single unit.
- 2026-12-03 (T11): -release uses -fwhole-program (gcc; clang ignores it) to restore internal linkage instead of emitting static/external variants of every definition.
- 2026-12-03 (T8): a work directory is emptied only if gbc wrote it (.gbc-work marker); otherwise refused. Two generated files at one path are an error (user packages under gbc/ or std/; docs/limitations.md).
- 2026-12-03 (T7): 0041 question 4 answered from measurements: the 256 KB split is kept, per Go file.
- 2026-12-03 (T6): instance helper files are compiled together in one unit (gbc/instances) that includes each; per-file compilation is decided by T13's measurements (0041 unresolved question 6). Type definitions stay guarded in headers; generic function instances stay in their generic's package unit.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- 2026-12-03 (T10, decision needed): move what is left in gbc/program.h (closure environments and spawn records, shared helpers, instance prototypes, forward typedefs of composite types) into the package headers or per-instance headers, so a unit includes only its package's headers and their imports. Today an exported-type change recompiles every user unit, not only importers (0041 decision 5 says "recompiles its importers"). Suggested as a new task after T10, before T13's measurements; not in any current task.

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-02, planning
- Planned in the Go source mode review; approved by the human.
- 2026-12-02 T1: inventory table in 0041 (f66b69d). Finding: gbc_tN, environment and descriptor names come from program-wide counters; T2 must replace them for per-package stability.
- 2026-12-02 T2: mangling (2392fe1). Old prefixes merged a/b_c and a_b/c (link failure); instance names merged util.T from two packages (C type conflict). Both fixed and covered by testdata/pkgs/run/samename. Corrected T1's table: the program-wide counters are T4-T6's, not T2's.
- 2026-12-03 T3: per-package headers (90c1494). Shared composite and instance definitions are emitted guarded (GBC_DEF_) in every header that holds them by value, until T6 gives them their own files.
- 2026-12-03 T4: private headers (571f5e1). With helpers still shared, a function or type a helper uses counts as public, so private headers mostly hold unexported variables until T5.
- 2026-12-03 T5: named-type helpers in their package (f41b23c); size neutral. First make check failed the release tests: the one-file program got both the static and the external copy of each moved helper; unit bodies now take a oneFile flag.
- 2026-12-03 T6: instances (0a9ffc1). Bug found on the way: gbc_mzero_ (zero value of map lookups, compared by address for comma-ok) must be defined once too, or a lookup in an instance file returned another unit's copy (maps.go printed nothing for a missing key). Decision: instance files compiled as one batch unit until T13 measures Q6.
- 2026-12-03 T7: one unit per Go file (bb115d8). Q4 answered: split kept (4.0 s vs 14.8 s). Source-less code (variable initializers) first collided with a file named after the package (std strconv link failure); now _package.c.
- 2026-12-03 T8: tree on disk (e6bd230). Units renamed to tree paths (visible in -x and compiler errors; one-time cache miss); the shared prelude and program header became files every unit includes; -work refuses a non-empty directory without the .gbc-work marker; long instance file names hashed (a latent 255-byte limit since T6).
- 2026-12-03 T9: #line for GBC input (7a99b0c). gbc build still compiles GBC input without -g (Go input has it, 0040); not changed here, noted in 0041.
- 2026-12-03 T10: user units cached (99be467). Body edit: one unit; API change: every user unit (program.h includes all package headers): plan change requested.
- 2026-12-03 T11: unity release (4852a33). perf is unavailable (perf_event_paranoid 4): noise judged by machine-code comparison and repeated medians.
- 2026-12-03 T12: build.ninja and compile_commands.json (5362301); emit-c -tree now takes the build flags of the command line.
- 2026-12-03 T13: measurements (2654c45). Warm/body-edit builds 2-3x faster; cold +22% (module) and instance-heavy +27% are regressions, recorded. Q6: 256 KB instance batches.
