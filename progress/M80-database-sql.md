# Progress: M80-database-sql

## Current State  (rewritten each session)
Approved 2026-12-09 (design 0076 accepted; the human's soundness decisions 1 (A) and 8 recorded). No task started. Next ready task: T1 (T2 and T3 are also ready).

## Decisions  (append-only, one line each)
- 2026-12-09 (the human, soundness): 0076 decision 1 (A): Scan destinations are a ...mut[any] variadic of exclusive borrows, each argument checked as its own borrow, the list never stored, copied or returned; element type any only.
- 2026-12-09 (the human, soundness, cross-plan): 0076 decision 8: library types' pointers may be thread-safe shared handles (arc) through a library-only //gbc:shared arc directive (M80 *sql.DB; M81 expvar vars and html/template sets; M83 DWARF types; later M102/M103).
- 2026-12-09 (planning, delegated): 0076 decision 2: importers learn the arc lowering of *sql.DB, *Conn, *Stmt, *Tx through //gbc:shared arc (with a gbc vet check), not by extending 0060's inference.
- 2026-12-09 (planning, delegated): 0076 decision 3: the per-DB opener goroutine is replaced by short-lived goroutines per pending open request; Close is the destructor (//gbc:closer) of DB, Rows, Stmt, Tx and Conn; Rows/Next take closemu exclusively.
- 2026-12-09 (planning, delegated): 0076 decision 4: mutating driver interface methods are //gbc:mut; Scanner.Scan's src is borrowed for the call; sql.Register keeps Go's mutex-guarded map.
- 2026-12-09 (planning, delegated): 0076 decision 5: driver.Value stays owned any; RawBytes destinations get a copy; Exec args keep 0019's owned ...any; reflect.TypeFor added.
- 2026-12-09 (planning, delegated): 0076 decisions 6, 7: library edits marked GBC (M80) and listed in docs/limitations.md; Go's fakedb lowered as a test-only package plus a sqlmem fixture module; no cgo.

## Blockers
- (none)

## Log
- 2026-12-09: approved; design 0076 accepted, tasks written.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
