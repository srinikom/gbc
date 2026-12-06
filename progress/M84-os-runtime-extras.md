# Progress: M84-os-runtime-extras

## Current State  (rewritten each session)
Planned and approved 2026-12-06 under the human's delegation (design 0068). Next: T1.

## Decisions  (append-only, one line each)
- 2026-12-06 (planning, delegated): runtime/debug: Stack/PrintStack honest text without frames; ReadBuildInfo from driver-embedded modinfo; Set* knobs recorded without effect, returning Go's values; WriteHeapDump, SetPanicOnFault, SetCrashOutput rejected by design (0064 table).
- 2026-12-06 (planning, delegated): syscall grows by process identity calls, Exit and Errno constants/messages only (the corpus uses none on Linux).
- 2026-12-06 (planning, delegated): runtime/metrics with four metrics; other names KindBad.
- 2026-12-06 (planning, delegated): time/tzdata data emitted by codegen as a C unit for importing programs; time reads it by copy-out externs with Go's zip reader.
- 2026-12-06 (planning, delegated): os/user pure-Go only; log/syslog with its own Unix-socket connection, no UDP, no NewLogger.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log
- 2026-12-06: planning under delegation: design 0068, plan moved to plans/active, tasks T1-T7.
