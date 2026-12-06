# 0063 — Translator corpus gaps, round 2

Status: implemented (M89; accepted under the human's delegation, 2026-12-05). Plan:
M89-translator-corpus-gaps-2. Builds on 0043 (round 1, the method),
0004 (closures, owning closures `*func(...)`), 0005 (interfaces), 0013
(package-level variables), 0016 (translator), 0032 (shared-callable
closures), 0040 (Go source mode), 0047 (held guards), 0052 (borrowing
structs).

## Motivation

M61 (0043) classified the ecosystem corpus's translator rejections and
fixed the largest classes. Since then M63, M64, M68, M86, M87, M88, M90
and M65 shipped, so the corpus was re-run on main 06f1de1
(`GBC_ECOSYSTEM=1 GBC_ECOSYSTEM_DIAGS=1`, 57 packages in 28 modules) and
every distinct error (deduplicated by file position) was classified.
The table is in the plan (`plans/active/M89-translator-corpus-gaps-2.md`,
"Baseline"). Besides `borrowing-struct` (218 errors, mostly one
owns-and-borrows field per type, linked nodes and shared pointers: out
of scope below) and `reflect-setter` (152), the largest classes that
are ordinary Go GBC could express are:

* **named function types** (`type Handle func(...)`, the options
  pattern `type Option func(*T)`): 66 errors in 9 packages
  (`httprouter`, `doublestar`, `backoff`, `mux`, `dirhash`, `tlog`,
  `semver`, `toml/internal/tag`, `errgroup` tests). GBC has no form for
  them (docs/limitations.md: "named function types have no GBC form").
* **struct and array equality** (`h == tlog.Hash{}`, `t1 != t2`): 30
  errors in 5 packages (`x/mod/{module,sumdb,sumdb/note,sumdb/tlog}`,
  `difflib`). GBC defines `==` on scalars and strings only, and the
  message ("GBC has no pointer identity comparison") is wrong for a
  `[32]byte`.

and seven bugs other agents found (checker crash, constants, shifts,
type assertions, a directive ignored, a false global write). Two rules
hold throughout, as in 0043: the translator never weakens GBC's checks
(everything it emits is checked again), and a rewrite preserves Go's
semantics for every program GBC accepts.

## Decisions

### 1. Constants in any order; conversions to a defined type in a constant

Go declares package-level constants in dependency order, not source
order: `const A = B * 2` may precede `const B = 21`. The checker now
checks a package-level constant on demand when an identifier names one
not checked yet (with its own `iota` and implicit repetition), and a
constant referring to itself through others is an "initialization
cycle" error. A conversion to a defined type in a constant
(`NoError = ErrorCode(iota)`) resolves the type's underlying type on
demand, as a typed constant declaration already did (it crashed the
checker: a nil pointer dereference in `conversion`, found translating
`oklog/ulid/v2/cmd/ulid`, whose dependency `pborman/getopt` declares
`const (NoError = ErrorCode(iota); ...)`). Go semantics; no new form.

### 2. Untyped constants in non-constant shifts take the context's type

Go's rule (spec, "Operators"): in a non-constant shift, an untyped
constant left operand gets the type it would have if the shift were
replaced by the left operand alone. `var u uint64 = 1 << k` shifts a
`uint64`; `uint8(1<<k)` an `uint8`. GBC typed it `int`
("cannot use 1 << k (type int) as type uint64"). The checker now
converts the left operand to the target type when one is known
(assignment, conversion, comparison and arithmetic with a typed
operand), and to `int` otherwise, as Go does.

### 3. Comma-ok assertions on a borrowed interface

`v, ok := a.(T)` (or `v := a.(T)`) where `a` is a borrowed interface
(`ref[any]`): GBC types `v` as `ref[T]`, a borrow of the interface's
dynamic value (a static zero value when the assertion fails). The
translator now treats `v` as a borrowed variable, like a borrowed
parameter: it dereferences `v` where Go uses it as a value (`*v * 2`,
`int64(*v)`, `range *v`, `switch *v`) and passes it on unchanged where
a parameter borrows it (no `&v`, a reference to a reference). Go copies
a Copy `T` into `v`; reading through the borrow gives the same value,
since nothing can change the interface while it is borrowed. Still
rejected: changing `v` (`n++` on a Copy result: the reference stays,
GBC rejects the increment) and changing what a non-Copy result refers
to (`xs[0] = 0`, `m[k] = v`: the interface is borrowed shared). A
mutably borrowed interface (`mut[any]`) gives `mut[T]`. Translator
only.

### 4. `//gbc:clone` on a return of a guarded field

`//gbc:clone` above `return g.names` (or `return errors.New(g.msg)`),
where `g.names` is guarded by a mutex locked in the function, copies
the field as the directive says; it was ignored and the error asked for
the directive already there. Bug fix.

### 5. Calling a function value read from a package-level container

`constraintOps[op](v, c)` reads the map: it no longer counts as a write
of the package-level variable (it did, so the variable's `init` could
not become its initializer, M61 0043 decision 3). Calling a closure
still needs exclusive access to the closure (0004); 0013's rule on
function types in package-level variables is unchanged (see Unresolved
questions), so such a global is still rejected, now by that rule and
its own message. The same holds for a function value copied out of
such a variable and called (`f := ops[k]; f(x)`): for a package-level
variable whose type holds function values, uses that only need
exclusive access to an element are not writes of the variable.

### 6. Struct and array equality

`==` and `!=` are defined on arrays and structs whose elements and
fields are comparable in GBC (booleans, numbers, strings, and arrays
and structs of those), element by element and field by field in
declaration order, as Go does (so a `NaN` element makes `==` false).
This is the set GBC already accepts as map keys (`Hashable`), and code
generation reuses the map key equality. Types with a `Drop` method are
excluded, like map keys. Not comparable: structs or arrays containing
boxes (`*T`), slices, maps, channels, function values or interfaces
(Go compares pointers and interface values; GBC has no pointer identity
(0001) and compares interface values only with `nil` (0005)): the
error now names the field or element type that is not comparable
instead of "pointer identity". Comparing through a reference compares
the referenced values (`*r == x`), as for strings. Type switches and
`switch x { case v: }` on such values follow the same rule.

### 7. Named function types are owning closure types

A Go defined function type `type F func(P) R` translates to the GBC
type `type F *func(P') R'`: its values are owning closures (0004), boxed
and nil-able, as an unnamed function type already is where it outlives
a call (a field, a result, an element, a package-level variable,
`owningFuncType`), and as GBC's own `context` declares
`type CancelFunc *func()`. Every value of a named function type owns its
closure, also as a parameter: Go's options pattern passes `F` values
that the callee keeps, which a borrowed parameter could not.

* A function literal, a named function or a method value assigned,
  passed, returned or converted to `F` becomes an owning closure
  (`&func(...) {...}`, a wrapper literal for a named function), and its
  captures move into it, so a literal capturing a borrowed variable is
  rejected by the checker ("owning closure cannot capture"), as for
  fields today.
* GBC's checker gains Go's assignability between an unnamed
  `*func(...)` and a defined type with that underlying type (Go's
  rule: identical underlying types and one of them not named), and the
  conversion `F(x)`.
* `nil`, `f == nil`, the zero value of an `F` field and of `var f F`
  are a nil box, as for `*func` fields.
* Calling an `F` value is a call of a closure: it needs exclusive
  access (0004), so a range over `[]F` borrows each element mutably
  (`for _, opt := range opts { opt(g) }`), and a callee calling a
  field of type `F` takes its receiver mutably.
* The parameters of `F` follow Go's sharing as library callbacks do
  (0048 decision 2): a pointer parameter is lent mutably (`type
  GlobOption func(*glob)` becomes `*func(mut[glob])`), an interface
  parameter is shared (`ref[error]`); other parameters keep Go's modes.
  Function literals of type `F` take these modes for their parameters.
* What an `F` literal captures moves into it (a parameter it captures
  is owned by its function, `func WithPrefix(p string) GlobOption`); a
  Copy local it changes is shared as for goroutines (0046).
* Methods on a named function type (`func (f HandlerFunc)
  ServeHTTP(...)`) are not translated: rejected with "methods on a
  named function type are not supported", unchanged otherwise.
  Generic named function types and named function types with `//gbc:`
  func specs (0048) keep their current handling.

Rejected:

```go
type Getter func() string

func (s *store) getter(i int) Getter {
	p := &s.names[i]
	return func() string { return *p } // error: owning closure cannot capture p
}

type Handle func(n int) int

func register(r *Router, h Handle) {
	r.Add(h)
	r.Add(h) // error: h is used after it was moved
}
```

A literal capturing a borrow cannot be an owning closure, and an `F`
value has one owner: Go code that stores or passes one `F` value twice
(including a recursive walker passing its visitor on in a loop) must
restructure. Calling an `F` stored in a map is not supported yet (a map
lookup lends its value shared; see Unresolved questions).

## Examples

Accepted after M89:

```go
const A = B * 2 // B declared later
const B = 21

type Hash [32]byte
func (h Hash) IsZero() bool { return h == Hash{} }

type GlobOption func(*glob)
func WithCaseInsensitive() GlobOption { return func(g *glob) { g.caseInsensitive = true } }
func newGlob(opts ...GlobOption) *glob {
	g := &glob{}
	for _, opt := range opts { opt(g) }
	return g
}

func f(a any) float64 {
	if g, ok := a.(float64); ok { return g * 2 }
	return 0
}
```

Still rejected: a struct with a pointer field compared with `==`;
methods on a named function type (accepted since M91: 0066 decision 6,
`mut[F]` receivers when they call the closure); a named function type's literal
capturing a borrowed local; a package-level variable of function type
(0013).

## Ownership invariants

* Decisions 1, 2 and 6 are type rules with no ownership effect:
  comparison reads both operands (shared borrows); constants have no
  storage.
* Decision 3 adds no copy: the asserted value stays the borrow GBC
  gives it (`ref[T]`), checked by the borrow checker; the translator
  only inserts the dereferences Go's value uses need.
* Decision 4 inserts the clone the directive asks for, under the held
  guard (0047); the guarded field is only read.
* Decision 5 changes a translator effect from "write" to "read" for a
  read of a container element; the call itself is still checked by
  GBC (exclusive access to the closure, 0004).
* Decision 7 maps named function types onto owning closures, whose
  rules (captures move, calls exclusive, Send/Sync from captures) the
  checker already enforces; no new reference form.

## Compatibility impact

Go programs: more translate (above). GBC syntax: struct/array `==` and
`*func` assignability to a defined type are new accepted forms;
nothing accepted before is rejected. The one Go-visible difference:
a named function type value is a box, so `%T` of such a value prints
its GBC type (as for owning closures in fields today).

## Unresolved questions

* Package-level variables of function type (0013): a global whose
  values are all named functions or capture-free literals could be
  callable through a shared reference (Rust's `fn` pointers). Not
  decided here; `Masterminds/semver`'s `constraintOps` needs it.
* Methods on named function types (`http.HandlerFunc`-style adapters;
  `gorilla/mux`'s `MiddlewareFunc` and `MatcherFunc`, `backoff`'s
  `Operation`).
* Calling an owning closure stored in a map (`handlers[k](x)`): a map
  lookup lends its value shared and calling needs exclusive access;
  needs a mutable map lookup in GBC.
* Lending an `F` value: a parameter of a named function type is owned,
  so a recursive walker passing its visitor on in a loop moves it, and
  a literal passed down for the duration of a call cannot capture
  borrows (`doublestar`'s `GlobWalkFunc` callbacks capturing the
  receiver); a borrowing form of `F` for callees that only call it and
  pass it on would lend it instead.
* `borrowing-struct` (218 errors): owns-and-borrows fields fixed by a
  `//gbc:clone` hint (`x/mod/modfile`'s `Line.Token`), linked nodes
  (`blackfriday.Node`, M74) and shared copy-on-write pointers
  (`btree`, `-rc`); not translator rules.
* `reflect-setter` build-then-store (0057): an ownership design, not a
  translation.
* Mutating methods against shared library interfaces (`x/text`'s
  `Transformer`, `md2man`'s `Renderer`): an interface's GBC modes are
  fixed by its declaration; a design for per-implementation modes is
  needed.
