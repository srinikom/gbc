# Progress: M98-globals-written-after-start

## Current State  (rewritten each session)
Approved 2026-12-09 (design 0074 accepted; the human's soundness decisions 3 (B), 4 (B) and 6 recorded). T1 done (2026-12-11, lane f): defer-first lock pairs. Next ready: T2 (T3, T5, T6 also ready).

uuid after T1 (scratch copy, tests removed): 7 errors: the helpers (node.go:36, node.go:64, version1.go:38, version6.go:50: "nodeMu is locked here and this call may lock it again"), interfaces (node_net.go:22), clockSeq (time.go:63), rander (uuid.go:321).

## Decisions  (append-only, one line each)
- 2026-12-09 (the human, soundness): 0074 decision 3 (B): owned interface values nested in a package-level variable's type (mutex[I], rwmutex[I], []I, map[K]I, structs) are accepted in user packages, as in the standard library; borrowed interfaces stay rejected.
- 2026-12-09 (the human, soundness): 0074 decision 4 (B): an unexported hook variable written after initialization only by its own package, without a lock, gets its own lock (mutex[T], rwmutex[T] when every non-write use is shared), held for each access; -explain and docs/limitations.md list the serialization and deadlock difference.
- 2026-12-09 (the human, soundness): 0074 decision 6: command-line program state (cobra flag variables, version set from main, command trees) is out of M98; new queued plan M105-cli-program-state.
- 2026-12-09 (planning, delegated): 0074 decision 1: a defer m.Unlock() immediately followed by m.Lock() is the lock region m.Lock(); defer m.Unlock().
- 2026-12-09 (planning, delegated): 0074 decision 2: //gbc:locked on package functions for a package-level mutex, inferred for unexported functions called only inside lock regions; their writes join the guarded set.
- 2026-12-09 (planning, delegated): 0074 decision 5 (a): crypto/rand.Reader where an owned value is needed is a fresh equivalent reader, named by a library annotation; identity comparison differs (-explain).
- 2026-12-09 (planning, delegated): 0074 decision 7 (bug): 0055 decision 4's "no other initializer reads it" counts only the variable's own package.
- 2026-12-09 (planning, delegated): M97's B6 "the caller holds the lock" through a stored pointer (0073 decision 7) is recorded in 0074's unresolved questions, not a task; a run-time held-lock check would go to the human.
- 2026-12-09 (the human): confirmed 0074 decision 3 as (B) in its broad form: owned interface values anywhere in a global's type, not only inside mutex-guarded globals.

## Blockers
- (none)

## Log
- 2026-12-09: approved; design 0074 accepted, tasks written.
- 2026-12-11 (lane f): T1 done: defer m.Unlock(); m.Lock() pairs are lock regions (mutex.go); a returned guarded package-level string is copied exactly like a guarded field (repair.go guardedPlace). uuid re-run recorded in Current State.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
