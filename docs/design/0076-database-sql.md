# 0076 — `database/sql`: a shared pool, Scan destinations, driver values

Status: implemented (M80, 2026-12-11; accepted under the human's delegation, 2026-12-09). The human decided the
soundness question on 2026-12-09: decision 1 (A), Scan destinations are
a `...mut[any]` variadic of exclusive borrows, each checked separately,
never stored, copied or returned; and, across plans (decision 8),
library types' pointers may be thread-safe shared handles through a
library-only `//gbc:shared arc` directive. Decided under the delegation:
2 (the directive `//gbc:shared arc`), 3 (the per-DB opener goroutine
replaced by short-lived goroutines per open request; `Close` as the
destructor), 4-7 as written. Plan: M80-database-sql. Builds on 0005 and 0051
(owned and borrowed interfaces; owned interfaces are Send and Sync),
0010/0011 (goroutines, Send/Sync, `mutex[T]`), 0012 (`arc`), 0019
(variadics), 0038 A3 and 0057 (writes through `mut[any]`,
`reflect.MutValue`), 0040 (`//gbc:shared`), 0047 (held guards,
`//gbc:locked`), 0059 (registries), 0060 (types shared through `arc`),
0062 (state behind a mutex), 0072 decision 1 (`sync.Once`).

Items 1 and 8 are the human's decisions (2026-12-09): they make GBC
accept code it rejects today on aliasing or sharing grounds. Every
other item adds no checker rule: what the lowering emits is checked
again by GBC's checkers, and is marked "Decided (delegated,
2026-12-09)".

## Motivation

`database/sql` (4 420 lines) and `database/sql/driver` (855 lines) are
missing. Two corpus modules stop at `cannot find package
"database/sql/driver"` (`oklog/ulid/v2` `ulid.go:19`,
`Masterminds/semver/v3` after its M94 blocker); both only implement
`driver.Valuer` and `sql.Scanner` on their own types. Programs that use
a database need all of `database/sql`.

The package has four ownership-hard parts:

1. **`Rows.Scan(dest ...any)`** writes through pointers to the caller's
   variables (`rows.Scan(&id, &name)`). GBC's `...any` moves owned
   values in (0019); a pointer to a local is a borrow and cannot become
   an owned interface. Today (Go input, `gbc check`, a `scan(dest
   ...any)` of the same shape):

   ```
   main.go:30:17: error[translate]: cannot translate: cannot use &a (type ref[int64]) as any value in argument to scan: an owned interface value cannot be made from a reference; use ref[any] / mut[any], or move a box; ...
   ```

   One `mut[any]` works today (`json.Unmarshal(data, &v)` lends `v`
   mutably, 0038 A3); a *list* of exclusive borrows (`...mut[T]`) does
   not exist (0024: "`...mut[T]` lists of exclusive references are not
   provided; no use case so far needs them"). This is the use case.
2. **A pool shared by goroutines.** A `*sql.DB` is opened once and used
   from every goroutine; its connections move between goroutines;
   `Rows`, `Stmt`, `Tx` and `Conn` keep a connection checked out of the
   pool until they are closed, and a context watcher goroutine
   (`awaitDone`) may close a `Rows` or `Tx` while the user's goroutine
   reads it.
3. **`driver.Value` is `any`**, and drivers hand out `[]byte` values
   that Go documents as valid only until the next `Next`
   (`sql.RawBytes` exposes them without a copy).
4. **Go's lock hand-offs.** `database/sql` locks in one function and
   unlocks in another (`dc.Lock()` ... `dc.Unlock()` across `defer`s,
   `closemu.RLock()` released by a callee). The survey (Go 1.26.2,
   `gbc check` of a copy, 2026-12-09) shows 36 translator rejections in
   `database/sql`, 28 of them this shape:

   ```
   sql.go:1004:23: error[translate]: cannot translate: db.mu is locked here and db.maxIdleConnsLocked would lock it again where it uses db.maxIdleCount (...): mark maxIdleConnsLocked //gbc:locked mu
   sql.go:2082:2: error[translate]: cannot translate: dc.Mutex.Lock() without a matching Unlock in the same block: GBC unlocks when the guard returned by Lock goes out of scope
   sql.go:2172:2: error[translate]: cannot translate: cannot tell what closemu protects: no variable is written while it is locked (add //gbc:guards FIELD... above line 2172, naming the fields it protects)
   sql.go:2287:15: error[translate]: (*Tx).Commit mutates its receiver, but Tx.Commit (driver.go:520) is read-only; add //gbc:mut above it
   sql.go:2809:16: error[translate]: cannot translate: s.db is both the receiver and an argument of addDep, and sql.Stmt cannot be copied
   convert.go:415:11: error[translate]: cannot translate: reflect.Value.Set from another Value: Go shares the slices, maps and pointers it holds, GBC's SetFrom copies them (...)
   types.go:219:25: error[translate]: var valuerReflectType uses package reflect (reflect.TypeFor), which GBC's reflect does not provide (...)
   ```

   (`database/sql/driver` has only the last one.)

## Decisions

### 1. Scan destinations: a list of exclusive borrows — **Decided (the human, 2026-12-09): (A)**

**Decided (the human, 2026-12-09): (A) — a `...mut[any]` variadic
parameter of exclusive borrows, each argument checked as its own
borrow, the list never stored, copied or returned. Implemented for
element type `any` only (Unresolved 1).**

Go shape: `func (rs *Rows) Scan(dest ...any) error`, `func (r *Row)
Scan(dest ...any) error`, called as `rows.Scan(&a, &b, &c)`; each
`dest[i]` is a pointer of any type (`*int64`, `*string`, `*[]byte`,
`*sql.NullString`, `*time.Time`, `*any`, a pointer to a `Scanner`).
Scan converts column `i` into `*dest[i]`, in order, and returns at the
first error (earlier destinations stay written).

Today: rejected (above). No form of GBC lets one call lend several
places mutably through one variadic parameter.

Options:

* **(A) A variadic list of exclusive borrows, `...mut[any]`
  (chosen).** A parameter `dest ...mut[any]` takes one exclusive
  borrow per argument. At the call each argument `&x` (Go) or
  `mut(x)` (GBC) is a separate mutable borrow, checked as if each were
  its own parameter: two arguments that may overlap are the ordinary
  conflict ("cannot borrow a as mutable more than once at a time"), so
  `rows.Scan(&a, &a)`, `rows.Scan(&s, &s.f)` and `rows.Scan(&xs[i],
  &xs[j])` are rejected. Inside the callee `dest` is a borrowed list
  that is neither Copy nor storable: it can be indexed and ranged over,
  each element reborrowed for one use (`convert(dest[i], v)` lends
  `mut[any]` for that call), never copied out, stored, sent, or
  returned. This is Rust's `&mut [&mut dyn Any]`: the callee can only
  reach one destination at a time, and every destination is a distinct
  place the caller cannot touch during the call. The spread form
  `rows.Scan(ptrs...)` is accepted only when `ptrs` is itself such a
  list (forwarding, `func (r *Row) Scan(dest ...any) error { return
  r.rows.Scan(dest...) }`); a Go `[]any` of pointers built in a loop
  (`ptrs[i] = &vals[i]`) stays rejected, because a slice cannot hold
  borrows (the existing rule: "reference types ... cannot be stored in
  a slice or array"). The same form would later serve `fmt.Sscan`,
  `Sscanf` and `Fscan` (now `//gbc:unsupported`).
* **(B) No new form; the translator splits the call.** `err :=
  rows.Scan(&a, &b)` becomes `err := rows.ScanBegin(2); if err == nil
  { err = rows.ScanColumn(0, mut(a)) }; if err == nil { err =
  rows.ScanColumn(1, mut(b)) }`, which is Go's order and first-error
  behaviour. Only literal argument lists in statement positions are
  handled (an expression statement, `:=`/`=`, `if` init, `return`);
  `Scan(dest...)` forwarding and every other position is rejected,
  including Go's `Row.Scan`, which forwards to `Rows.Scan` (rewritten
  in the library). No checker change; more translator code, and every
  wrapper that forwards `dest ...any` (common in user helpers such as
  `func scanOne(row *sql.Row, dest ...any) error`) is rejected.
* **(C) Owned destinations only.** `Scan` accepts only owned boxes
  (`new(int64)`, moved into the call and handed back) — not Go code;
  rejects essentially every real program. Listed for completeness.

Recommendation (taken): **(A)**. The rule is the borrow checker's ordinary
rule applied per argument; the risk is in the implementation (the
list's representation, a pointer array on the caller's stack that
lives for the call, and making sure no element escapes), which fail
fixtures cover: two overlapping arguments, storing `dest` or
`dest[i]` in a field or global, returning it, sending it, capturing it
in an owning closure or a goroutine, keeping a reborrow of `dest[i]`
while using `dest[i]` again, and assigning `dest[i] = other`.

Representation (A): `...mut[any]` is `{ptr, len}` over a caller-stack
array of borrowed interface values (`{data, vtable}` each, 0005), built
for the call like 0019's temporary array; it is destroyed at the end
of the statement and owns nothing.

The library's conversion code (`convertAssign`) is written as a GBC
twin over `mut[any]` (`convert_gbc.go`), as `encoding/json`'s decoder
is (0038 A3): in GBC a `mut[any]` lent from `x` has `x`'s type as its
dynamic type (`int64`, not `*int64`), so Go's `switch d :=
dest.(type) { case *string: ... }` becomes `case string:` with `d` a
`mut[string]`, and the reflect fallback uses `reflect.MutValueOf`
(0057). `dest` of type `*any` (`var v any; rows.Scan(&v)`) is a
`mut[any]` whose dynamic value is the interface variable itself (0038
A3's `kInterface` case), so the column's value is stored into it as Go
does.

**Implementation (M80 T2, 2026-12-10).** Types: a final parameter
`...mut[any]` has type `mutview[mut[any]]` (`types.IsMutList`); other
`...mut[T]` stay "cannot be stored in a variadic parameter"; a
signature with such a parameter cannot have a reference result ("a
function with a ...mut[any] parameter cannot return a reference"). The
call builds 0019's temporary array, of `mut[any]` elements, and lends
it as a mutable view: each argument's loan lives in the array, so the
borrow checker's ordinary conflicts reject overlapping arguments, and
inside the callee `dest[i]` is reborrowed through the view (two live
reborrows of it conflict; moving it out is "cannot move out of
dest[_], which is behind a view"). The list itself is a mutable view:
it cannot be stored (references to references), captured by an owning
closure or goroutine, and `x := dest` moves it. Replacing an element
(`dest[i] = mut(y)`, `dest[i] = dest[j]`) is rejected by the borrow
checker ("cannot assign to dest[_]: the elements of a ...mut[any] list
are the caller's borrows, lent for the call"): it would hand a
forwarding caller a borrow that may not outlive the call. Translator:
`//gbc:param dest=mut` on a variadic `...any` makes it `...mut[any]`;
`&x` arguments become `mut(x)`, `dest[i]` and `f(dest...)` pass as they
are, and uses that keep the list or an element are reported in Go's
words ("dest is a list of borrows lent for the call ...").

**An `any` variable as a destination — Decided (the human, 2026-12-10):
(A) "lend the slot".** When an `any` variable is passed as a
`...mut[any]` destination (`rows.Scan(&v)` with `var v any`), the
callee receives an exclusive borrow of the interface variable itself
and may store a new value into it (the old value is dropped), like
Rust's `&mut Box<dyn Any>`; this matches Go, and `json.Unmarshal(&v)`
gains the same behaviour. (Options not taken: (B) keep lending the
variable's value, a nil `any` rejected at run time; (C) reject `&v` of
an `any` as a destination at compile time.)

Implemented (M80 T2, 2026-12-10):

* **Which arguments.** `mut(v)` (Go: `&v`) of a variable, field or
  element whose type is exactly the unnamed empty interface `any`
  (`interface{}`, no lifetime), passed as a `mut[any]` argument — an
  element of a `...mut[any]` list or a `mut[any]` parameter (so also
  `json.Unmarshal`, `json.Decoder.Decode`, json/v2's `Unmarshal`,
  `xml.Unmarshal`, `binary.Read`, `reflect.MutValueOf`) — lends the
  variable: the borrowed interface's data is the variable's address and
  its dynamic type is `any` itself (0038 A3's `kInterface` case, as an
  `any` field reached by json). A nil `any` is lent too. Everywhere else
  (`mut(v)` returned or bound, a named empty interface, an `any[a]`, a
  non-empty interface) `mut(v)` still lends `v`'s dynamic value.
* **The callee: `case *any`.** In a type switch over a `mut[any]`,
  `case *any:` (Go's own spelling; `*any` is otherwise "pointer to
  interface type any is not supported") matches a lent variable and
  binds `d` as a `mut[any]` marked as borrowing the variable
  (`types.Type.AnySlot`); `*d` is the variable: `*d = x` stores an
  owned value, dropping the old one, and `*d` reads it. No other case
  matches a lent variable (`case int:` does not, as Go's `*any` is not
  `*int`), and `case *any` over a `ref[any]` or a non-`any` interface
  keeps the error; `v.(*any)` assertions are not supported. A switch
  without a `case *any`, and an assertion `x.(T)`, read a lent
  variable's value: their cases to a concrete type or a non-empty
  interface match what the variable holds and bind an exclusive borrow
  of it, as before slots were lent (`func modify(x mut[any]) { switch v
  := x.(type) { case C: v.N = 100 } }` called with `mut(v)` of an `any`
  holding a `C` writes the caller's value; maintenance 2026-12-10,
  default taken under the human's delegation of 2026-12-10, pending
  review). In a switch with a `case *any` no other case matches a lent
  variable (Go's `*any` is no other pointer type). `case any` matches a
  lent variable itself. A
  `mut[any]` without the mark cannot be assigned to a variable with it
  ("cannot use ... as a borrow of an any variable"), so `*d` is only
  ever a lent variable; `d` passed on as a `mut[any]` stays the
  variable (a forwarding callee's `case *any` matches it), and
  `mut(*d)` lends it again.
* **Ownership.** The argument is an ordinary exclusive borrow of the
  variable for the call: lending it twice, reading it (directly or
  through a closure) or moving it while lent is rejected. What the
  callee stores is an owned `any` (a borrowing struct, a borrowing
  closure, a `mut[any]` element, a view or a pointer to a local are
  type errors), `*d` is never moved out ("cannot move out of *d, which
  is behind a reference"), and replacing it while a borrow of its old
  value is live is the ordinary conflict ("cannot borrow *d as mutable
  because it is also borrowed as shared"). Fixtures: gbcsyntax run
  `mut_variadic` and `json_decode_gbc`, Go run `scan_dest` (gocompat),
  gbcsyntax fail `mut_variadic_slot(_types)`, Go fail
  `scan_dest_slot(_types)` and `adversarial`.
* **json.** A lent `any` is decoded as Go's `indirect` does: a nil or
  non-pointer value is replaced by the decoded value; one holding a
  non-nil pointer to a struct or an array is decoded through it unless
  the value is `null` (`wHoldsPtr`/`wIfaceElem`, runtime/gbc_std.h); the
  same now holds for `any` fields. A boxed basic value (`*int` in an
  `any`) cannot be told from the value and is replaced.
  `reflect.MutValueOf` still unwraps a lent `any` to its dynamic value
  (0057 "Unresolved").

### 2. `*sql.DB` and the pool are shared through `arc` — Decided (delegated, 2026-12-09)

Go shape: `db, err := sql.Open("fake", dsn)` returns `*DB`, used from
many goroutines (`go worker(db)`, a `db` field in a server struct,
handlers capturing `db`). `*DB`'s methods change its state under
`db.mu` and atomics.

Lowering: `DB` is a Sync struct whose methods all take a shared
receiver (`ref[DB]`): every field that changes after `OpenDB` is behind
`db.mu` (`//gbc:guards`), an atomic, or a channel; read-only fields
(`connector`, `stop`) are set by `OpenDB`. A `*sql.DB` in user code is
an `arc[sql.DB]` handle, exactly as 0060 decision 5 lowers a struct
with a WaitGroup field: `sql.Open` returns the handle; a copy of the
pointer clones it; a goroutine literal or `go f(db)` gets its own clone
(0046, 0060 decision 6); field accesses are impossible (all fields are
unexported). The same holds for `*sql.Conn`, `*sql.Stmt` and `*sql.Tx`,
which goroutines also share in Go (a `Stmt` is documented as safe for
concurrent use).

The internal `driverConn` is an `arc[driverConn]` with its fields
behind its embedded mutex: the pool's free list, every `Rows`, `Stmt`
(per-connection `connStmt`) and `Tx` that has it checked out each hold
a clone. "Rows borrow the connection" is therefore not a GBC borrow:
the run-time protocol (`inUse`, `releaseConn`) is Go's, and the
connection's memory is kept alive by the handles, so a `Rows` can be
returned from a function, stored, or outlive a closed `DB` (its methods
then report Go's errors), as in Go. No lifetime parameter appears on
any public type.

Why `arc` and not `//gbc:shared sync`'s `arc[mutex[T]]`: a whole-value
lock would be held across blocking calls (`db.conn` waits for a free
connection that another goroutine's `Rows.Close` must return: a
deadlock), the reason 0060 decision 5 gave for WaitGroup structs.

**Decided (delegated, 2026-12-09): the `//gbc:shared arc` directive**
(decision 8 records the human's cross-plan rule): how the translator
learns that `*sql.DB` is an `arc` handle. 0060 decision 5 infers it only for a struct with a
`sync.WaitGroup` field. Chosen: a library-only type directive
`//gbc:shared arc` (accepted only in the standard library and in
packages that also pass `gbc vet`'s check that every method takes a
shared receiver and every changing field is synchronized), recorded in
the package summary like 0060's inference, so every importer lowers
`*T` the same way. Alternative: extend 0060's inference to "a struct
whose methods all take shared receivers and which holds a `sync.Mutex`
with `//gbc:guards`" — implicit, and it would change the lowering of
existing user types, so not recommended.

Neither choice relaxes a rule: `arc` gives shared access only, and the
checker rejects any unsynchronized write through it ("cannot assign
... through a shared reference").

### 3. Goroutines inside the package — Decided (delegated, 2026-12-09)

Go starts three kinds: `connectionOpener` (one per `DB`, for its whole
life), `connectionCleaner` (when a max lifetime or idle time is set)
and `awaitDone` (per `Tx`, and per `Rows` with a cancellable context).
Each gets its own `arc` clone of what it uses; all shared state they
touch is behind a mutex or atomic (Send: 0010's `go` rule, checked).

* `awaitDone` may call `rs.close(ctx.Err())` while the user's goroutine
  is in `rs.Next()`. Go guards this with `closemu` (an `RWMutex`) and
  calls the driver's `Next` under the *read* lock, mutating `rs`'s
  buffers under a shared lock. GBC's `rwmutex` gives only shared access
  under `RLock`, so `Next`, `Scan` and `Close` take the write lock
  (`closemu.Lock`) in GBC. Observable difference: none for correct Go
  programs (Go documents `Rows` as not safe for concurrent `Next`;
  concurrent `Next` calls now serialize instead of racing).
* A `DB` that the program never closes: its opener goroutine holds a
  clone, so the `DB` is never destroyed (as in Go, where the goroutine
  keeps it reachable). **Decided (delegated, 2026-12-09):**
  replace the per-DB opener goroutine with a short-lived goroutine per
  pending open request (Go's opener only serves `maybeOpenNewConnections`'
  requests), so that a `DB` whose last user handle is dropped has no
  internal clone left, and make `DB.Close` its destructor
  (`//gbc:closer`: closed at the end of its owner's scope, a second
  `Close` returns nil as Go's). The cleaner goroutine still holds a
  clone while a lifetime is set (Go's behaviour); documented. The
  alternative (keep Go's opener) leaks every unclosed `DB` at exit,
  which the leak check reports in tests.
* `Rows`, `Stmt`, `Tx`, `Conn`: `Close` becomes the destructor too
  (`//gbc:closer`), so a `Rows` the program forgets to close returns
  its connection at the end of its scope (Go leaks the connection until
  GC finalization, which never happens for `Rows`).

* Implemented (M80 T6): `Tx` and `Rows` `awaitDone` goroutines each own
  a handle of their state (`txAwaitDone`, `rowsAwaitDone`); Go's
  `tx.cancel` and `rs.cancel` are channels closed by `Commit`/`Rollback`
  and `Rows.close`; `closemu` of `Tx` and `Stmt` is a count of
  operations in progress, as `Conn`'s. Defaults taken under the human's
  delegation of 2026-12-10 (pending review): a `Tx` has no destructor
  (one neither committed nor rolled back is rolled back when its
  context is done, as in Go); a closed `Stmt` closes its driver
  statements once its last running call or open `Rows` ends
  (`Stmt.Close` does not wait); `Conn.Raw` is not provided (its
  function would need a borrowed `any` parameter, which no rule gives a
  function-typed argument). Listed in docs/limitations.md.

### 4. Driver interfaces — Decided (delegated, 2026-12-09)

* Interface methods that implementations mutate through are
  `//gbc:mut`: `Conn.Prepare`, `Conn.Close`, `Conn.Begin`,
  `ConnBeginTx.BeginTx`, `ConnPrepareContext`, `ExecerContext`,
  `QueryerContext`, `SessionResetter`, `Validator`, `Stmt.Close`,
  `Stmt.Exec`/`Query` (and the `Context` forms), `Rows.Next`,
  `Rows.Close`, `RowsNextResultSet`, `Tx.Commit`, `Tx.Rollback`, and
  `sql.Scanner.Scan`. `database/sql` calls them only while holding the
  connection's (or `Rows`') mutex, which gives `mut` access.
  `Driver.Open`, `Connector.Connect`, `Valuer.Value`, `Result.*` and
  the `Column*` methods stay shared.
* Driver values are owned interfaces, hence Send and Sync (0051): a
  driver whose `Conn` holds a non-Sync value (an `rc`, a borrowed
  interface) cannot be used. Go has no such rule; GBC's is stricter
  (an `arc[mutex[...]]` field is the fix). See Unresolved 2.
* `sql.Register` keeps Go's `driversMu`-guarded map (as `crypto`'s hash
  table, 0062 decision 6 as implemented): registration also works after
  `main` starts (tests register fake drivers in `TestMain`), which an
  M90 `//gbc:registry` would reject.
* `Scanner.Scan(src any)` takes `src` as `ref[any]`
  (`//gbc:param src=ref`): Go documents that reference values passed
  to `Scan` "are only valid until the next call to Scan and should not
  be retained"; GBC enforces it. A user `Scan` that stores the `[]byte`
  it was given is rejected (a borrow outliving the call; the exact message is fixed by the fail fixture): copy it
  (`append([]byte(nil), x...)`), which is what Go's docs require.
  oklog/ulid's and semver's `Scan` methods only read `src`.

### 5. `driver.Value`, `[]byte` and `RawBytes` — Decided (delegated, 2026-12-09)

* `driver.Value` stays `any` (owned). `Rows.Next(dest []Value)` fills
  `dest` with owned values; `database/sql` keeps them in `lastcols` for
  the row, so `Scan` can be called more than once per row (Go allows
  it) and copies out of them (Go copies `[]byte` into `*[]byte`,
  `*any` and `*string` destinations already).
* `*sql.RawBytes` destinations get a copy where Go lends the driver's
  buffer. Same values; the bytes stay valid after the next `Next`
  (Go's are undefined then), and one allocation more per column. Class
  2 difference in docs/limitations.md; performance recorded.
* Arguments: `Exec(query string, args ...any)` keeps 0019's owned
  `...any`: a `[]byte` or struct argument moves into the call. A Go
  program that uses the slice afterwards gets the translator's existing
  advice (`b is used after it was moved ... add //gbc:clone above line
  N`). No new rule; the corpus has no such call yet. Integers, strings,
  `time.Time` and other Copy values are copied as in Go.
* `driver.DefaultParameterConverter`, `IsValue`, `IsScanValue`,
  `Null`, `NotNull`, `Bool`, `Int32`, `String` lower from Go's source;
  `reflect.TypeFor[Valuer]()` (missing from GBC's reflect) is added to
  GBC's reflect (`TypeFor[T]` returns `TypeOf` of the zero `T`; for an
  interface type the descriptor of the interface), or replaced by a
  type assertion in the two places it is used.

* Implemented (M80 T5): `convertAssign` takes `dest` as `mut[any]` and
  `src` as `ref[any]`; values stored into `*any`, `*[]byte` and
  `*RawBytes` are copies of the column; `Scanner.Scan`'s src is pinned
  `ref` (decision 4), and a method `Scan(src any) error` of a package
  importing `database/sql` or `database/sql/driver` takes the same mode,
  so oklog/ulid's `ULID` implements GBC's `Scanner`; Go's reflect
  fallback is rewritten over `MutValue` without `AssignableTo`,
  `ConvertibleTo` and `Convert`. Defaults taken under the human's
  delegation of 2026-12-10 (pending review): a pointer destination
  (`**T`) is set to nil from NULL and otherwise reported as an
  unsupported Scan (GBC's reflect cannot allocate the pointee in place);
  a cursor column (`driver.Rows` into `*Rows`) is not supported;
  `ColumnType.ScanType` is the zero `reflect.Type` when the driver
  reports none. Listed in docs/limitations.md.

### 6. Library edits from Go's source (`GBC (M80)`) — Decided (delegated, 2026-12-09)

Go 1.26.2's `database/sql` lowered with each change marked `GBC (M80)`
and listed in docs/limitations.md:

* Lock hand-offs (the 28 lock diagnostics) are restructured
  into guard-scoped regions; `*Locked` helpers get `//gbc:locked mu`;
  `dc.Lock()` ... `dc.Unlock()` around `withLock` stays Go's
  `withLock(dc, func() {...})`.
* `releaseConn func(error)` fields become method calls on the stored
  `driverConn` handle (no owning closure in a Sync struct).
* `contextDone atomic.Pointer[error]` becomes a mutex-guarded `error`
  (GBC has no `atomic.Pointer`).
* `s.db.addDep(s, ...)` (the dependency graph keyed by `any` pointer
  identity, used to close statements before their DB) is keyed by an
  integer id per `Stmt`/`Tx`; same closing order.
* `ColumnType.ScanType` returns `reflect.Type` from GBC's read-only
  reflect; driver `ColumnTypeScanType` likewise.
* `runtime.Stack` in the debug helper `stack()` is dropped (debug only).
* No `sync.Pool` (none used); `math/rand/v2` for the
  `connectionCleaner` jitter is GBC's.

### 7. Testing against a driver — Decided (delegated, 2026-12-09)

Go's own tests use `fakedb_test.go` (an in-memory driver, 1 300
lines). GBC lowers it as a test-only package (`stdlib/gosrc/database/
sql/internal/fakedb`, not importable by programs) and a small
in-memory example driver for fixtures (`testdata/pkgs/run/sqlmem/`, a
module), so that run fixtures are ordinary Go programs that `go run`
prints the same output for. No cgo, no SQLite.

### 8. Library types shared through `//gbc:shared arc` (cross-plan) — **Decided (the human, 2026-12-09)**

**Decided (the human, 2026-12-09):** a pointer to a library type may be
a thread-safe shared handle: the type carries the library-only
directive `//gbc:shared arc`, and every importer lowers `*T` as
`arc[T]` (0012, 0060 decision 5's lowering). This is the canonical
statement of the rule; other designs cite it.

* **Where it is accepted:** in the standard library, and in packages
  that pass `gbc vet`'s check for it. It is recorded in the package
  summary, so every importer lowers `*T` the same way. User types do
  not change lowering by inference.
* **What the type must satisfy** (checked by the directive's vet
  check): every method takes a shared receiver (`ref[T]`); every field
  changed after construction is behind a mutex (`//gbc:guards`), an
  atomic or a channel; `T` is Sync. Fields stay unexported.
* **What importers get:** a copy of the pointer clones the handle; a
  goroutine (`go f(p)`, a goroutine literal) gets its own clone (0046,
  0060 decision 6); the value is freed when the last handle drops, and
  a `//gbc:closer` method then runs as its destructor; `==` and `!=`
  on two handles of the type compare identity (0073 decision 5, M97
  T4; rejected before).
* **Why it is sound:** an `arc` hands out shared access only; any
  unsynchronized write through it is rejected by the checker ("cannot
  assign ... through a shared reference"). Nothing is accepted that
  the checker cannot verify; the directive only tells importers the
  lowering.
* **Users (2026-12-09):** M80 `*sql.DB`, `*sql.Conn`, `*sql.Stmt`,
  `*sql.Tx`; M81 `expvar` variables and `html/template` sets (0080,
  when handles replace the one owned set); M83 DWARF types (0082);
  later M76's split plans (M102 keys and certificates, M103 TLS
  configurations and connections), each in its own design.

**Implementation (M80 T3, 2026-12-10).** Translator
(internal/translate/sharedarc.go): the directive's argument `arc`
joins `sync`; the type becomes an arc type of 0060's machinery
(`*T` → `arc[T]`, `&T{...}` → `arc(T{...})`, copies clone, `go f(p)`
and goroutine literals get their own clones). The check runs after the
receivers' modes are inferred and reports at the directive: an
exported field; a method with a value receiver; a method that writes a
field of `T` not guarded by a `//gbc:guards` mutex (also through an
element, `p.f[i] = v`); a method GBC would give a `mut` receiver. A
write through a handle outside the methods is the checker's ("cannot
assign to s.name, which is shared by an arc handle"); `==` on handles
was the existing "GBC has no pointer identity comparison" until 0073
decision 5 (M97 T4) made it handle identity (testdata/fail/
shared_arc_eq.go became the `Pool` part of run/shared_identity.go). It is run in
every package, the standard library's too, so "accepted outside the
standard library only if it passes" holds by construction; `gbc vet`
runs the same check over the packages whose Go files use the
directive (`translate.VetSharedArc`). Summaries record `Shared: "arc"`
(version 5); a standard-library type is recognised from its GBC
source's `//gbc:shared arc` comment (`stdSharedArc`). `//gbc:closer`
on an arc type keeps Close's shared receiver: the closed flag is an
`atomic.Bool` (`Swap(true)` at Close's start) and the generated
`Drop`, run when the last handle drops, calls Close if it has not
run. The type's own `Sync`-ness is left to the checker (`arc[T]`
crossing a `go` statement requires it).

## Ownership invariants

* Every connection, statement and transaction is reachable only through
  `arc` handles whose shared state is behind a mutex or atomic; a
  driver value is only called with `mut` access while its owner's
  mutex is held.
* Scan destinations (decision 1, option A) are distinct places,
  borrowed exclusively for the call only; the library keeps no
  reference to any of them after `Scan` returns.
* `Scanner.Scan`'s `src` is a borrow for the call; `RawBytes` own their
  bytes.
* No borrow crosses a goroutine: `awaitDone`, the opener and the
  cleaner own `arc` clones only.

## Accepted examples (Go input)

```go
db, err := sql.Open("sqlmem", "test")
defer db.Close()
_, err = db.Exec("CREATE TABLE users (id INTEGER, name TEXT)")
_, err = db.Exec("INSERT INTO users VALUES (?, ?)", 1, "ann")
rows, err := db.Query("SELECT id, name FROM users")
defer rows.Close()
for rows.Next() {
	var id int64
	var name string
	if err := rows.Scan(&id, &name); err != nil { // decision 1 (A)
		log.Fatal(err)
	}
	fmt.Println(id, name)
}

var n int
err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&n)

var wg sync.WaitGroup
for i := range 4 {
	wg.Add(1)
	go func() { defer wg.Done(); db.Exec("INSERT ...", i) }() // a clone of db
}
wg.Wait()

var id ulid.ULID
err = db.QueryRow("SELECT id FROM t").Scan(&id) // id.Scan(src) through sql.Scanner
```

## Rejected examples

```go
rows.Scan(&a, &a)          // cannot borrow a as mutable more than once at a time (option A)
ptrs := make([]any, n)
for i := range vals { ptrs[i] = &vals[i] }  // cannot use &vals[i] ... as any value (unchanged)
rows.Scan(ptrs...)

func (s *saver) Scan(src any) error { s.last = src.([]byte); return nil }
                           // rejected: src is borrowed for the call (Go: "should not be retained")

func keep(dest ...any) { global = dest[0] } // a list of borrows cannot be stored (option A)
```

## Compatibility impact

* Programs that build a `[]any` of pointers for `Scan` (generic row
  scanners) stay rejected; the advice names a struct of destinations or
  per-column `Scan` calls.
* `RawBytes` copies (class 2); `Rows` and `DB` close at the end of
  scope when forgotten (class 2: Go leaks them); `Rows.Next` from two
  goroutines serializes (a race in Go).
* Arguments that are slices move into `Exec`/`Query` (existing advice).
* Drivers must be Send and Sync.
* Performance: pure-Go pool, one extra copy per `RawBytes` column;
  recorded, not a bar.

## Unresolved questions

1. Option A's `...mut[T]` for other element types (`...mut[int]`) is
   not needed by `database/sql`; the plan implements `...mut[any]`
   only (the human's decision names `...mut[any]`).
2. A driver `Conn` that is Send but not Sync could be allowed, since
   `database/sql` only touches it under a mutex (Rust: `Mutex<T: Send>`
   is `Sync`). Needs an interface-level "Send only" marker: a separate
   soundness question, not raised until a driver needs it.
3. `sql.Null[T]` (generic) and `driver.Valuer` on pointer receivers
   (Go calls `Value` on a nil pointer: `callValuerValue`) need the
   reflect `IsNil` path on interfaces; checked in T5.
