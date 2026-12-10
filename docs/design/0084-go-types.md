# 0084 — go/types: a cyclic object graph behind handles

Status: proposed (feasibility; plan kept queued until M77 and the
human's decisions). Decisions 1 and 2 are soundness questions for the
human, deferred on 2026-12-09. Decided under the delegation
(2026-12-09): 5, `go/importer` moves into M78 (source importer only);
3, 4 and 6 as written, applying if the human chooses 1 (A). Plan:
M78-go-types. Builds on 0001
(ownership), 0005 (interfaces: equality only with nil and between
`error`s), 0011 (mutexes), 0012 (`rc`/`weak`/`arc`; non-Send values
cannot become interface values), 0013 (package-level variables
guarded by a mutex), 0014 (standard library), 0057 (library types
presented to Go differently), 0064 (out-of-scope packages), 0067
(linked containers: arena-owned nodes and run-time-checked handles,
the human's decision of 2026-12-06), 0070 (math/big, for
`go/constant`), 0083 (go/ast as an owned tree; node identity deferred
here).

Items marked **Decision needed (soundness, the human)** decide how
GBC represents shared, cyclic library data; the recommendation is never
taken here. **Decided (delegated)** items add no checker rule.

## Motivation and the question

`go/types` (24 377 lines in Go 1.26.2, 74 files; 336 first-gate
diagnostics in the 2026-12-05 survey, 248 of them borrowing structs) is
the type checker behind linters, code generators and `gopls`. M78 asks
whether a faithful port is possible under GBC's model at all, what it
would need, and whether to start it now.

**Short answer.** Not with Go's pointer graph: the graph is cyclic by
construction and shared everywhere, so no single-owner reading exists,
and GBC's shared handles cannot express it (below). It is possible
behind **handles into arenas** (0067's mechanism, generalised), which
GBC can already express in library code with no checker change (a
scratch prototype runs, below), plus a way to key `types.Info` by AST
nodes. Both are decisions for the human. M78 should **stay queued**
until M77 has shipped and a feasibility spike (the tasks below) has
measured the cost and API distortion.

## Why Go's graph does not fit

From Go 1.26.2's source:

```go
type Scope struct {
	parent   *Scope
	children []*Scope        // parent <-> children: a cycle
	elems    map[string]Object
	...
}

type object struct {
	parent *Scope            // object -> its scope -> the object: a cycle
	pkg    *Package          // shared by every object of the package
	typ    Type
	...
}

type Named struct {
	check      *Checker
	obj        *TypeName     // Named <-> TypeName: a cycle
	mu         sync.Mutex    // lazy expansion after checking
	underlying Type          // type List struct{ next *List }: Named -> Struct -> Pointer -> Named
	methods    []*Func       // method -> Signature -> receiver Var -> Named: a cycle
	...
}

type Info struct {
	Types map[ast.Expr]TypeAndValue   // keyed by AST node identity
	Defs  map[*ast.Ident]Object
	Uses  map[*ast.Ident]Object
	Implicits  map[ast.Node]Object
	Selections map[*ast.SelectorExpr]*Selection
	Scopes     map[ast.Node]*Scope
	...
}
```

* **Cycles are data-dependent.** A recursive type (`type List
  struct{ next *List }`) makes a cycle through ordinary edges
  (`Pointer.base`); which edge closes the cycle depends on the program
  being checked, so `//gbc:weak` (0012) cannot be placed statically.
  Strong `rc` cycles leak (0012: "Cycles leak").
* **Shared everywhere.** One `*Package` is referenced by every object
  of the package and by every importer; `types.Typ[...]` and
  `Universe` are package-level values shared by all packages; one
  `Object` is the value of many `Info.Uses` entries.
* **Interfaces.** `Type` and `Object` are interfaces. GBC refuses `rc`
  handles in interface values (scratch repro, 0083):
  ```
  error[translate]: cannot translate: cannot use f.Fields[0].Doc (type rc[cell[CommentGroup]]) as Node value in variable declaration: an interface value may be sent to or shared between goroutines, and rc handles are not thread-safe (their counts are not atomic); use arc[T]
  ```
  `arc` has no `weak` (0012 "No `weak` for `arc`"), so cycles of `arc`
  leak too, and `arc[mutex[T]]` would lock on every edge followed.
* **Identity.** Go compares types and objects with `==` (12 `== Typ[`
  / `!= Typ[` in go/types itself, and pervasively in tools: `if obj
  == other`, `t == types.Typ[types.String]`). GBC has no pointer
  identity and no interface equality beyond `error` (0005).
* **Mutation after construction.** Checking mutates types in place
  (`SetUnderlying`, `AddMethod`, lazy `Named` expansion under
  `Named.mu` even after checking, for concurrent readers).
* **Info is keyed by AST node identity**, the question 0083 decision 5
  deferred (`CommentMap`).

So the three classical encodings fail: owned tree (cycles), `rc`+`weak`
everywhere (interfaces, data-dependent cycles, run-time borrow panics
during checking), `arc` everywhere (no weak; a lock per edge).

## What does fit: handles into an arena

go/types' exported API is almost entirely **methods on pointers**
(`t.Underlying()`, `n.Obj()`, `n.Method(i)`, `obj.Type()`,
`pkg.Scope().Lookup(name)`); the exceptions are a few plain structs
(`Config`, `Info`, `TypeAndValue`, `Error`, `Initializer`,
`Instance`, `ArgumentError`, `StdSizes`). That is what makes handles
viable here when they were not for `go/ast` (0083 decision 1), whose
API is public fields.

A scratch prototype (written in Go and run with
today's `gbc run`; output equal to `go run`'s) models a recursive type
`type List *List`-shaped cycle with plain-data handles:

```go
type node struct { kind int; name string; under int32 }
type arena struct { nodes []node }

var mu sync.Mutex                 // 0013: a mutex declared before the guarded global
var arenas = map[uint64]*arena{}  // registry: arena id -> arena

type Named struct { a uint64; idx int32 }   // a handle: Copy, no pointer

func (t *Named) Underlying() Type { return wrap(t.a, get(t.a, t.idx).under) }
```

`var t Type = &Named{1, 1}; t.Underlying().(*Pointer)` works: handles
box into interfaces, type assertions work, the cycle is an index. No
`rc`, no new rule: the registry is a mutex-guarded package-level map
(0013), and every access locks, looks the arena up and reads by index.

## Decisions

### 1. The representation of types, objects, scopes and packages

**Decision needed (soundness, the human)** (deferred 2026-12-09: plan
stays queued). By 0067's precedent
(library pointers that become run-time-checked handles were the
human's), and because it decides what every go/types program may do:

* **(A) Copy handles into registry-held arenas, checked at run time.**
  `*types.Named`, `*types.Var`, `*types.Scope`, ... are plain data
  `{arena id, index, generation}`. An arena holds every type, object
  and scope made by one checking session; a process-wide registry
  (mutex-guarded, 0013) finds an arena from its id. **Lifetime:** an
  arena lives while an *owning* value of it lives: the `*types.Package`
  returned by `Config.Check`/`NewPackage` and the importer's package
  cache are owning handles (moved, not Copy; dropping the last one
  frees the arena); every other handle is Copy and is checked on each
  use (arena present, index in range, generation equal); a stale
  handle panics (`types: Var used after its package was released`),
  never reads freed memory. Cost: a lock and three checks per handle
  access; Go's goroutine-safety for completed packages comes for free.
  No checker change; the whole mechanism is library code that GBC's
  checkers verify (prototype above).
* **(B) Handles that carry an `arc` to their arena.** No registry and
  no staleness (the arena lives while any handle does), but handles
  are not Copy: Go copies `Type` values freely, so GBC would need
  "implicitly cloned library types" (a clone inserted at every Go
  copy), a language change, and an atomic increment per copy.
* **(C) Out of scope.** Add go/types (and go/importer) to 0064's
  out-of-scope list (Tier 4) with a message pointing at running Go
  tools with Go.

Recommendation: **(A) for the feasibility spike**, with (C) as the
outcome if the spike's measurements (task T2) show the cost or the API
changes are too high. Never (B) without a separate proposal.

Accepted under (A) (Go; prints what `go run` prints, as in the spike's
fixture):

```go
pkg := types.NewPackage("p", "p")
obj := types.NewTypeName(token.NoPos, pkg, "List", nil)
named := types.NewNamed(obj, nil, nil)
named.SetUnderlying(types.NewStruct([]*types.Var{
	types.NewField(token.NoPos, pkg, "next", types.NewPointer(named), false),
}, nil))
pkg.Scope().Insert(obj)
fmt.Println(named.Underlying())                     // struct{next *p.List}
fmt.Println(pkg.Scope().Lookup("List").Type() == named) // true: handle equality (decision 3)
```

Run-time panics under (A) (Go keeps the package alive through the
handle; GBC frees it with its last owner):

```go
func lookup() types.Object {
	pkg, _ := conf.Check("p", fset, files, nil)
	return pkg.Scope().Lookup("X") // pkg (the owner) is dropped at return
}
obj := lookup()
fmt.Println(obj.Type()) // panic: types: Var used after its package was released
```

Whether this shape is common in real tools is a spike measurement; a
translator warning at a function that returns a Copy handle while
dropping its owner is possible (`-explain` note) and would make it
visible at compile time.

### 2. `types.Info`: maps keyed by AST nodes

`Info.Types`, `Defs`, `Uses`, `Implicits`, `Selections`, `Scopes`,
`Instances`, `FileVersions` are Go maps keyed by node pointers. Tools
both look up (`info.TypeOf(e)`, `info.Uses[id]`) and iterate (`for id,
obj := range info.Defs { fmt.Println(fset.Position(id.Pos()), id.Name)
}`).

**Decision needed (soundness, the human)** (deferred 2026-12-09: plan
stays queued):

* **(A) Node IDs.** Every go/ast node gets a hidden identity (assigned
  by the parser; for nodes a program builds, on first use, from an
  atomic counter through a shared borrow, which is sound interior
  mutability). `Info` maps are keyed by IDs; Go's `info.Uses[id]` is
  translated to a lookup by `id`'s ID. Iterating `Defs`/`Uses`/
  `Instances` yields a copy of the `*ast.Ident` (small: position and
  name), so the loop above works; iterating `Types`, `Implicits`,
  `Selections`, `Scopes` yields only what can be copied cheaply and is
  otherwise rejected with a message. No new borrow rule; changes go/ast
  (a hidden field: unkeyed composite literals of ast node types stop
  compiling).
* **(B) Maps that borrow the files.** `Info` becomes a borrowing
  struct over the `[]*ast.File` it was checked with; keys are shared
  references compared by address; iteration yields the references.
  Exact Go API, but a new language form: references stored in maps
  (0001 forbids it; 0072 decision 13 chose indices over borrowing maps
  for the same reason). The files cannot be edited while the `Info`
  lives (Go allows it).
* **(C) Lookups only.** `Info` keeps its maps private and offers
  `TypeOf`, `ObjectOf`, `Types[e]`-style lookups; iteration rejected.

Recommendation: **(A)**, the only one that needs no new borrow rule
and keeps the common loops; the spike measures how many sample-tool
loops fall in the rejected part. (B) if the human prefers exactness
and accepts a new borrow-carrying container. 0083 decision 5's
`ast.CommentMap` follows whichever is chosen.

### 3. Type identity

**Decided (delegated, 2026-12-09)**, applies under 1(A): handles are comparable plain data.
The translator maps `==`/`!=` between two values whose static types
are go/types interfaces (`Type`, `Object`) or handle types
(`*types.Named`, ...) to `types.Same(a, b)` (same arena, index and
generation; nil equals nil). No change to 0005's interface equality
rule (only these library types are mapped, as 0067 maps `e == f` on
list elements). `types.Identical` is unchanged.

### 4. Concurrency and lazy expansion

**Decided (delegated, 2026-12-09)**, applies under 1(A): the registry holds an RWMutex; a
handle read takes the read lock, lazy `Named` expansion and checking
take the write lock. Checking one package at a time per arena; parallel
`Config.Check` calls use different arenas. Measured in the spike.

### 5. Importers

**Decided (delegated, 2026-12-09)**: GBC cannot read gc export data, so
`importer.Default()` and `importer.For("gc", nil)` return Go's
*source* importer (`go/internal/srcimporter` over `go/build`, which
type-checks imported packages from GOROOT sources): slower than Go's,
listed. `go/importer` moves into M78 from M77 (0083 decision 10). Needs
`go/build`, which M77's split puts in M104-go-doc-build-template-parse.

### 6. How the source is obtained

**Decided (delegated, 2026-12-09)**, applies under 1(A): go/types cannot be lowered as written: every
pointer field and dereference of a type, object or scope changes to a
handle operation. The port is a mechanical rewrite of the data layer
(`type.go`, `basic.go`, `named.go`, `object.go`, `scope.go`,
`package.go`, `signature.go`, `struct.go`, ... about a quarter of the
package) into handle types, with the checker's algorithms kept as Go's
source where they only call methods. Every change marked `GBC (M78)`.
Estimated size: the largest library plan so far (math/big, 9 700
lines, took 6 tasks; go/types is 2.5 times larger and structurally
harder): 12-20 sessions after the spike. The spike decides whether to
write those tasks.

## Ownership invariants (under 1(A))

* An arena is owned by its owning handles (counted in the registry);
  it is freed exactly once, when the last owning handle is dropped.
* A Copy handle owns nothing and holds no pointer; every use checks
  arena presence, bounds and generation under the registry lock
  before reading. Stale handles panic; they never read freed memory.
* Values read through a handle are copies or borrows scoped to the
  lock; no reference into an arena escapes an operation.
* The library holds no unsafe code and no extern; the registry is a
  mutex-guarded package-level variable (0013).

## Compatibility impact (under 1(A), 2(A))

Listed in docs/limitations.md and reported by `-explain` where
observable:

* A type, object or scope used after every owner of its package is
  dropped panics (Go keeps it alive).
* `==` on go/types values is handle equality (Go's pointer identity:
  same results).
* Iterating `Info.Types`, `Implicits`, `Selections`, `Scopes` with the
  key used as a node is rejected; `Defs`/`Uses` yield copied idents.
* Importing is from source only (slower; needs GOROOT).
* Every access locks: slower than Go; numbers in docs/performance.md.

## Unresolved questions

* The spike's go/no-go thresholds (proposed: the sample tools need no
  more than a handful of edits each; handle access within 3x of Go on
  `types.TypeString` over a large package; checking `net/http` from
  source finishes and matches Go's `TypeString` of every exported
  object).
* Whether owning handles beyond `*Package` are needed (a `*Checker`
  kept by a tool).
* `go/types` parts that depend on `go/constant` (M77) and `go/build`
  (M104) are prerequisites, not decisions.
