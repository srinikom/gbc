# Progress: M84-os-runtime-extras

## Current State  (rewritten each session)
**Closed 2026-12-06** (close-out under the human's delegation): all tasks done; full check, sanitize and tsan green on c7c511bf; plan in plans/done/ with a retrospective.

T1 (syscall/os), T2 (runtime/debug), T3 (runtime/metrics), T4 (time/tzdata), All tasks T1-T7 done (2026-12-06). Not closed out: a planning session closes M84 after the coordinator's full make check (TestLoweredCurrent included) and make tsan on merge.

## Decisions  (append-only, one line each)
- 2026-12-06 (planning, delegated): runtime/debug: Stack/PrintStack honest text without frames; ReadBuildInfo from driver-embedded modinfo; Set* knobs recorded without effect, returning Go's values; WriteHeapDump, SetPanicOnFault, SetCrashOutput rejected by design (0064 table).
- 2026-12-06 (planning, delegated): syscall grows by process identity calls, Exit and Errno constants/messages only (the corpus uses none on Linux).
- 2026-12-06 (planning, delegated): runtime/metrics with four metrics; other names KindBad.
- 2026-12-06 (planning, delegated): time/tzdata data emitted by codegen as a C unit for importing programs; time reads it by copy-out externs with Go's zip reader.
- 2026-12-06 (planning, delegated): os/user pure-Go only; log/syslog with its own Unix-socket connection, no UDP, no NewLogger.
- 2026-12-06 (T1): syscall.Getgroups's extern fills a byte buffer of 4-byte ids (an extern cannot take mutview[int]).
- 2026-12-06 (T2): ReadBuildInfo's main module version is "(devel)" (no VCS stamping); dir replacements get "(devel)" as Go's do; CrashOptions is rejected with SetCrashOutput (it only configures it).
- 2026-12-06 (T3): /sched/goroutines:goroutines is NumGoroutine (Go's also counts its runtime's goroutines); compared as >= in the differential test.
- 2026-12-06 (T4): import _ "time/tzdata" is accepted like _ "embed" (the package has no code; other blank imports stay unsupported).
- 2026-12-06 (T5): os/user's Current cache is a mutex-guarded copy (sync.OnceValue rejects a function with effects).
- 2026-12-06 (T2): build information is recorded only for programs that load runtime/debug (no cost elsewhere).

## Proposed AGENTS.md changes  (human reviews, then edits)
- When a commit carries runtime C for a later task, run TestNoGCDependencies after the C is added, not before (M84: T2's evidence predated the syslog headers).

## Plan change requests
- (none)

## Blockers
- (none)

## Log
- 2026-12-06: planning under delegation: design 0068, plan moved to plans/active, tasks T1-T7.
- 2026-12-06: T1 syscall/os process identity calls, Exit, Errno table (commit 415aa75).
- 2026-12-06: T2 runtime/debug (driver modinfo, Stack, Set*, ReadGCStats, rejected members; 0064 amendment).
- 2026-12-06: T3 runtime/metrics (four metrics, differential test).
- 2026-12-06: T4 time/tzdata (embedded zip, ZONEINFO zip archives, hidden-zoneinfo differential tests).
- 2026-12-06: T5 os/user (pure Go, differential test against -tags osusergo).
- 2026-12-06: T6 log/syslog (own Unix-socket externs, net for TCP; listener-based differential test).
- 2026-12-06: T7 gocompat fixture os_runtime_extras, stdcov, docs; fixed TestNoGCDependencies (syslog's C headers from T2's commit).
- 2026-12-06: rebased onto main 23030a97 (scheduler fix, M74 container/list+ring); the TestNoGCDependencies fix folded into T2's commit; stdcov regenerated (101 of 176).
- 2026-12-06 — close-out: plan moved to plans/done/, retrospective written (coordinator).
