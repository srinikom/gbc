# Progress: M80-database-sql

## Current State  (rewritten each session)
T1 done (2026-12-10, lane b): database/sql/driver lowered from Go 1.26.2's source with its differential test and the ulid/semver-shaped run fixture; oklog/ulid/v2 moved to blocked:translate (next blockers in Log). Next ready task: T2 (T3 is also ready; T4 needs T1 and T3).

## Decisions  (append-only, one line each)
- 2026-12-09 (the human, soundness): 0076 decision 1 (A): Scan destinations are a ...mut[any] variadic of exclusive borrows, each argument checked as its own borrow, the list never stored, copied or returned; element type any only.
- 2026-12-09 (the human, soundness, cross-plan): 0076 decision 8: library types' pointers may be thread-safe shared handles (arc) through a library-only //gbc:shared arc directive (M80 *sql.DB; M81 expvar vars and html/template sets; M83 DWARF types; later M102/M103).
- 2026-12-09 (planning, delegated): 0076 decision 2: importers learn the arc lowering of *sql.DB, *Conn, *Stmt, *Tx through //gbc:shared arc (with a gbc vet check), not by extending 0060's inference.
- 2026-12-09 (planning, delegated): 0076 decision 3: the per-DB opener goroutine is replaced by short-lived goroutines per pending open request; Close is the destructor (//gbc:closer) of DB, Rows, Stmt, Tx and Conn; Rows/Next take closemu exclusively.
- 2026-12-09 (planning, delegated): 0076 decision 4: mutating driver interface methods are //gbc:mut; Scanner.Scan's src is borrowed for the call; sql.Register keeps Go's mutex-guarded map.
- 2026-12-09 (planning, delegated): 0076 decision 5: driver.Value stays owned any; RawBytes destinations get a copy; Exec args keep 0019's owned ...any; reflect.TypeFor added.
- 2026-12-09 (planning, delegated): 0076 decisions 6, 7: library edits marked GBC (M80) and listed in docs/limitations.md; Go's fakedb lowered as a test-only package plus a sqlmem fixture module; no cgo.
- 2026-12-10 (T1): reflect.TypeFor is replaced in database/sql/driver, not added to GBC's reflect: its one use is TypeFor[Valuer]().Implements (GBC's reflect has neither Implements nor an interface descriptor for a zero interface), and a nil *T in a GBC interface is a nil interface, so ConvertValue calls Value directly. T5 does the same for database/sql's two uses.
- 2026-12-10 (T1): decimalDecompose.Decompose's buf is pinned view (//gbc:param buf=view): an implementation that ignores buf infers view[byte] and would otherwise not implement the unexported interface.

## Blockers
- (none)

## Log
- 2026-12-09: approved; design 0076 accepted, tasks written.
- 2026-12-10 (T1, lane b): database/sql/driver from Go's source (stdlib/gosrc/database/sql/driver; 21 //gbc:mut interface methods; IsValue borrows; ConvertValue's reflect fallback recurses on the Value and copies named []byte; a *time.Time box converts to a copy). TestStdDifferentialSQLDriver, run fixture sql_driver_valuer (gocompat), make sanitize on both. Corpus: oklog/ulid/v2 blocked:pkg:database/sql/driver -> blocked:translate; its next blockers, none owned by a plan: ulid.go:110 a mutating MonotonicRead through a type-switched borrowed io.Reader; ulid.go:135 a package-level io.Reader made by a func literal; ulid.go:137/606 LockedMonotonicReader's embedded interface beside its mutex; ulid.go:270 id[:] returned as []byte; ulid.go:555 return id.MarshalBinary() returned as (driver.Value, error) (GBC's type check wants identical tuple types: a translator split into temporaries would fix it; candidate for M94's successor); ulid.go:579/588 a bufio.Reader over a borrowed reader in an owned interface field. Masterminds/semver/v3 unchanged (constraints.go:208, M94); its version.go/collection.go, which use driver, check clean alone.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
