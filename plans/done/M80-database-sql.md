---
id: M80-database-sql
title: database/sql
status: done
priority: 66
approved: 2026-12-09
shipped: 2026-12-11
approval: delegated by the human (2026-12-09); soundness decisions of design 0076 by the human (2026-12-09): 1 (A, Scan destinations as a ...mut[any] list of exclusive borrows), 8 (library types shared through //gbc:shared arc, cross-plan)
summary: database/sql and database/sql/driver: connection pool, Rows scanning into any
---

# M80: database/sql

Queued 2026-12-05 from the standard-library survey (the human approved
the tiering of the missing packages and asked for them to be queued).
Approved 2026-12-09 under the human's delegation (design 0076), on
main 897265f8.

**Survey method:** for each package, Go 1.26.2's source files for
linux/amd64 with the `purego` tag (`go list -tags purego`) were copied
into a module and checked with `gbc check`. The counts are first-gate
diagnostics: the translator's rejections hide later borrow and move
errors, so a package that translates cleanly may still fail later, and
fixing the listed blockers can reveal more. "Blockers" names the
largest diagnostic classes (borrowing-struct: a struct holding a
pointer or slice it does not own; global-mutation: a package-level
variable written after initialization; pkg: a missing package;
pkg-member: a missing function of a GBC package; translate: other
translator rejections).

**Tier:** 2

## Retrospective
Closed 2026-12-11 (close-out under the human's delegation, by the
coordinator).
- **Shipped:** `database/sql/driver` from Go's source (T1, 90a74878);
  `...mut[any]` Scan destinations with the human's "lend the slot" for
  `any` variables (T2, cc0a359f and 8c845ca7); `//gbc:shared arc`
  library handles with `Close` as the last handle's destructor (T3,
  0c61ee0f); `database/sql`'s DB, pool, Exec/Query, Conn, Stats over
  Go's fakedb (T4, 9c87af82 and e80421a8); Rows, Row, Scan,
  convertAssign, Null types and Scanners (T5, 3f339f64); Stmt, Tx and
  contexts (T6, 27b5b3f8); the sqlmem fixture module, benchmark, stdcov
  and docs (T7, 46530574). Design 0076 (now implemented).
- **Results:** four differential tests against Go
  (`TestStdDifferentialSQLDriver`, `SQL`, `SQLScan`, `SQLTx`); run
  fixtures for the pool, Scan, transfers and dropped DB/Rows;
  `database/sql/driver` 46/46 in stdcov. Inserts about half Go's rate,
  `QueryRow` faster, 100-row scans slower (docs/performance.md).
  Corpus: oklog/ulid/v2 `blocked:pkg:database/sql/driver` ->
  `blocked:translate` (its `Value`/`Scan` translate; next `ulid.go:110`,
  no plan, listed in M108); Masterminds/semver's driver use translates.
- **Decisions:** the human's: 0076 decisions 1 (A) and 8, and (A)
  "lend the slot" for an `any` variable as a destination (also changes
  `json.Unmarshal(&v)`). Defaults under the delegation of 2026-12-10,
  pending review (progress/M80 Decisions): `Conn.Close` twice returns
  nil; `**T` destinations and cursor columns unsupported; a `Tx` has no
  destructor; `Conn.Raw` not provided.
- **Surprises:** T2 broke a GBC-syntax run fixture that no narrowed
  run covered (fixed on main by d44dcf4d; lanes now run `TestGBCSyntax`
  for checker changes), and M94 T8's red `TestLoweredCurrent` held T4
  back (fixed by 17001b2b); GBC evaluated a nested call argument before
  an earlier one (fixed as maintenance, `call_order`); `//gbc:clone`
  does not clone a receiver used twice in one statement (worked
  around).
- **Lesson:** a decision needed in the middle of a task (T2's `any`
  slot) cost a session; asking it at planning, from the design's
  rejected examples, would have saved it.
- Full check green at b6ffe0a4 (coordinator batch run 2026-12-11; T1
  and T3 also had their own); per-task sanitize/tsan in the evidence.
- Commits: `git log --grep '^M80'`.

## Goal
`database/sql` (4 400 lines, 35 diagnostics) keeps a pool of
connections shared by goroutines and scans rows into `any` destinations
through `reflect` (`Rows.Scan(&a, &b)`).

Corpus: `oklog/ulid/v2` and `Masterminds/semver/v3` need only
`database/sql/driver` (T1, one session).

**Survey refresh (2026-12-09, Go 1.26.2, `gbc check` of a copy):**
`database/sql` 36 diagnostics (28 lock hand-offs and `*Locked`
helpers, 1 `//gbc:guards` missing, 2 `reflect.Value.Set` copies, 2
`reflect.TypeFor`, 2 `//gbc:mut` on `driver.Tx`, 1
receiver-as-argument on `addDep`, 1 `time.Time` printed in a struct);
`database/sql/driver` 1 (`reflect.TypeFor`). These are first-gate
only: the Scan destinations (0076 decision 1) and the pool's sharing
(decision 2) surface after them.

## Out of scope
- cgo drivers (SQLite, ...); network drivers (pq, mysql) beyond what
  the corpus reaches.
- `...mut[T]` for element types other than `any`.
- Generic row scanners that spread a `[]any` of pointers into `Scan`
  (stay rejected, documented).

## Packages (survey, 2026-12-05)

| package | lines | diagnostics | blockers |
|---|---|---|---|
| `database/sql` | 4420 | 35 | translate 32, reflect 3 |
| `database/sql/driver` | 855 | 1 | reflect 1 |
| **total** | 5275 | 36 | |

## Depends on
- M64-reflect-setters, M63-shared-waitgroup (both done). No other plan
  blocks M80.

## Decided
Answers to the queued plan's open questions (details in 0076):
- (the human, 2026-12-09) **Scan destinations** (0076 decision 1 (A)):
  a `...mut[any]` variadic of exclusive borrows, each argument checked
  as its own borrow, the list never stored, copied or returned.
- (the human, 2026-12-09, cross-plan) **Library types' pointers as
  thread-safe shared handles** (0076 decision 8): the library-only
  directive `//gbc:shared arc`; also used by M81, M83, M102, M103.
- (delegated) **Pool and `*sql.DB` shared across goroutines:** `arc`,
  not a whole-value lock: `*sql.DB`, `*Conn`, `*Stmt`, `*Tx` are
  `arc[T]` handles of Sync types (0060 decision 5's lowering), learned
  by importers through `//gbc:shared arc`; every changing field behind
  `//gbc:guards` mutexes or atomics; connections are `arc[driverConn]`.
  `Rows` keep the connection checked out by holding a handle, not a
  borrow; no lifetime on public types.
- (delegated) **DB lifetime:** the per-DB opener goroutine is replaced
  by short-lived goroutines per pending open request; `Close` is the
  destructor of `DB`, `Rows`, `Stmt`, `Tx` and `Conn` (`//gbc:closer`).
- (delegated) **A driver to test against:** Go's own `fakedb_test.go`
  lowered as a test-only package for differential tests, and a small
  in-memory driver module for fixtures. No cgo, no SQLite.
- (delegated) Driver methods that mutate are `//gbc:mut`;
  `Scanner.Scan`'s `src` is borrowed for the call; `RawBytes`
  destinations get a copy; `Rows`/`Next` take `closemu` exclusively;
  `sql.Register` keeps Go's mutex-guarded map; `Exec` args keep 0019's
  owned `...any`.

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.

## Tasks
[M80-database-sql.tasks.yaml](M80-database-sql.tasks.yaml). Design:
[0076](../../docs/design/0076-database-sql.md).

| ID | Task | Deps |
|----|------|------|
| T1 | `database/sql/driver` from Go's source; `reflect.TypeFor`; ulid/semver re-run | — |
| T2 | Scan destinations: `...mut[any]` (0076 d1 (A), the human) | — |
| T3 | Library types shared through `arc` (`//gbc:shared arc`, vet check), `Close` as the last handle's destructor | — |
| T4 | `database/sql` core: DB, pool, Exec/Query, Conn, Stats; fakedb | T1, T3 |
| T5 | Rows, Row, Scan, convertAssign twin, RawBytes, Scanner | T2, T4 |
| T6 | Stmt, Tx, contexts, awaitDone | T5 |
| T7 | Fixtures (sqlmem module), docs, performance, stdcov, corpus | T6 |

Estimate: 9-11 sessions (T4 sized at two).

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-11 | T2 also changed `json.Unmarshal(&v)` of an `any` variable (the human's (A) "lend the slot" applies to every `mut[any]` argument); recorded at close-out, no task added | planning, delegated (coordinator, 2026-12-11) |
