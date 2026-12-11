# Progress: M98-globals-written-after-start

## Current State  (rewritten each session)
Approved 2026-12-09 (design 0074 accepted; the human's soundness decisions 3 (B), 4 (B) and 6 recorded). T1 done (2026-12-11, lane f): defer-first lock pairs. T2 done (2026-12-11, lane f): lock-holding package functions (internal/translate/lockedpkg.go). T3 done (2026-12-11, lane f): owned interface values nested in globals accepted (internal/types/pkg.go). T6 done (2026-12-11, lane f): 0055's initializer check limited to the variable's own package. T5 done (2026-12-11, lane f): copies of crypto/rand.Reader become rand.NewReader() (internal/translate/freshglobals.go). Next ready: T4.

uuid after T2 (scratch copy, tests removed): 1 error, uuid.go:321 rander (modified after initialization).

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

- 2026-12-11 (lane f, T2): a function called both inside and outside lock regions of a package-level mutex, touching its data, is made a helper so that the error is at the outside call (0074's message); its own writes do not join the guarded set, so a variable only it writes keeps its rules (no program accepted before is rejected for that reason). Inferred helpers that touch none of the mutex's data stay ordinary functions. A call inside a function literal within a region counts as outside. Default taken under the human's delegation of 2026-12-10 (pending review).

- 2026-12-11 (lane f, T5): the stateless-singleton annotation of 0074 decision 5 is a translator table (freshGlobals, "path.Var" -> constructor) plus a GBC-only exported constructor in the library (crypto/rand.NewReader), not a new //gbc: directive: the translator does not read library sources, and the constructor is needed because user code cannot name crypto/rand's unexported reader type. Only stored uses are rewritten (initializer, assignment, return, composite element, send); a call argument keeps Reader (a borrow). Default taken under the human's delegation of 2026-12-10 (pending review).

## Blockers
- (none)

## Log
- 2026-12-09: approved; design 0074 accepted, tasks written.
- 2026-12-11 (lane f): T1 done: defer m.Unlock(); m.Lock() pairs are lock regions (mutex.go); a returned guarded package-level string is copied exactly like a guarded field (repair.go guardedPlace). uuid re-run recorded in Current State.
- 2026-12-11 (lane f): T2 done: package functions run with their caller's package-level mutex held, //gbc:locked or inferred (lockedpkg.go); uuid down to rander. translate/fail/held_locks.go: a package function called both inside and outside logMu's regions is now reported at the outside call (new message) instead of at the inside one; an exported function called inside the region keeps the old message (new case).
- 2026-12-11 (lane f): T3 done: internal/types no longer rejects owned interface values nested in a user package's global (mutex[Clock], []error, []any); three fixtures that expected the old rejection updated (http_handler, http_handlerfunc, gbcsyntax globaltypes).
- 2026-12-11 (lane f): T6 done: initReason scans only the variables' own package's initializers. yaml.v3 through an importing module no longer reports resolve.go:36/88/90. Found: yaml's init shape "t := resolveTable; t[...] = ..." (a local alias of the global written in init) is rejected on its own ("resolveTable is used after it was moved"); the fixture writes the tables directly; no plan owns the alias shape yet (yaml.v3 alone stops earlier, at borrowing structs and reflect setters).
- 2026-12-11 (lane f): T5 done: the "library annotation" is the translator's freshGlobals table (crypto/rand.Reader -> NewReader), checked against stdlib/gosrc by TestFreshGlobalsStateless; crypto/rand gains the GBC extension NewReader; internal/types accepts rand.NewReader() as an interface global's initializer.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
