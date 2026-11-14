# 0013 — Packages, package-level variables and initialization

Status: proposed (M13.1). Builds on 0001 (ownership), 0008 (lifetimes),
0010–0012 (Send/Sync).

## Motivation

Until M13 a program was one `package main` directory. Real programs are
split into packages, and the standard library (M13.2/M13.3) is a set of
packages too. Go packages also bring package-level variables, `init`
functions and an initialization order, all of which interact with
ownership: a global has no enclosing scope that ends, and every goroutine
can reach it.

## Module layout and import resolution

```text
myprog/
  go.mod            module example.com/myprog
  main.go           package main; import "example.com/myprog/geom"
  geom/shape.go     package geom
```

* `gbc build|run|check DIR` (or files of one directory) compiles the
  `main` package in DIR. GBC looks for `go.mod` in DIR and its parents; its
  `module` line gives the module path. An import path `M/sub/dir` where `M`
  is the module path resolves to the directory `sub/dir` below the module
  root. Paths of the GBC standard library (`fmt`, `errors`, `sync`, ...)
  resolve to the compiler's own packages. Anything else is rejected
  ("cannot find package"); there are no third-party dependencies (`go.mod`
  `require` lines are ignored, and a module that needs them is rejected at
  the import).
* One package per directory: every non-test `.go` file of the directory,
  all with the same `package` clause. An imported directory must not be
  `package main`. The package name need not equal the last path element;
  the import's default local name is the package name. Renamed imports
  (`import g "M/geom"`) work; dot and blank imports are rejected.
* Import cycles are rejected, naming the cycle:
  `import cycle not allowed: M/a imports M/b imports M/a`.
* Without `go.mod`, only standard-library imports are available (as
  before).

## Exported names and cross-package access

Go's rule: an identifier starting with an upper-case letter is exported.
`pkg.Name` may name an exported constant, type, function or package-level
variable; unexported names, fields and methods of another package's types
are not accessible (`p.x` where `x` is an unexported field of a type
declared elsewhere is rejected, as is a composite literal setting it).
Methods are declared only in the package of their receiver type, as in Go,
and a type satisfies an interface of another package structurally.

Ownership and lifetimes cross packages unchanged: signatures (moves,
`ref`/`mut` parameters, lifetime parameters, borrowing structs) are part of
a function's type and are checked at every call site, whichever package
declares it. The borrow checker works per function and never looks into
callee bodies, so separate packages need nothing new.

## Package-level variables

```go
package config

var Default = Config{Name: "prod", Retries: 3} // initialized once
var hits atomic.Int64                           // shared mutable state
var registry mutex[map[string]int]

func Hit() int64 { return hits.Add(1) }
func Get() ref[Config] { return &Default }      // borrow for the whole program
```

* **Read-only.** A package-level variable is assigned exactly once, by its
  initializer (or holds its zero value). Afterwards it can be read, copied
  (Copy types), cloned and borrowed shared, never assigned, moved out of,
  taken (`take`) or borrowed mutably — in every function, including
  `init`. Rationale: every goroutine can reach a global, so unsynchronized
  mutation would be a data race, and a global has no owner that could
  hand out a `mut` borrow. Mutable global state uses types with interior
  mutability that only need shared access: atomics, `mutex[T]`,
  `rwmutex[T]` (and `arc[...]` of them).
  This is stricter than the M13 plan's "read-only after init": letting
  `init` assign globals would need the borrow checker to prove that no
  borrow of a global taken during initialization outlives an assignment,
  for no expressiveness that `var X = computeX()` does not already give.
* **Borrows are 'static.** `&X` (and borrows of its fields/elements) may be
  returned from functions, stored in borrowing structs and live for the
  whole program; they never conflict with anything because nothing writes
  `X` directly. (They are still borrows, so they are not Send: `go`
  goroutines reach globals by name.)
* **Types.** The type must not hold a borrow (`ref`, `view`, borrowing
  closures, borrowing structs) — globals cannot borrow each other — and
  must be Sync (0011): `rc`, `weak`, `cell` and types containing them are
  rejected with the usual explanation. Function types are rejected too:
  calling a closure is an exclusive use (it may update its captured
  state), which a global never allows. Interface types do not say whether
  the value they hold is Sync, so an interface-typed global's initializer
  must show it: a conversion of a concrete Sync value
  (`var E error = &MyErr{...}`), `errors.New(...)` / `fmt.Errorf(...)`,
  or nil; any other initializer (e.g. a call returning `error`) is
  rejected (interface values nested inside other types are rejected for
  the same reason). A variable without an
  initializer needs a type with a zero value (as for local `var`).
* **Initialization order** (Go's rules): packages are initialized in
  dependency order (an imported package before its importers; `main`
  last). Within a package, a variable is initialized after the variables
  its initializer refers to, directly or through the functions and
  methods it names (transitively; calls through interfaces and function
  values are not followed, as in Go); otherwise in declaration order
  (files in name order). A cycle (`var a = f(); func f() int { return a }`)
  is rejected: `initialization cycle: a refers to f, f refers to a`. Then
  the package's `init()` functions run in source order. A variable read
  through an untracked path before its initializer ran holds its zero
  value (memory-safe: storage is zeroed and globals hold no borrows).
* **`func init()`**: no parameters or results, any number per package,
  cannot be called or used as a value.
* **Destruction.** After `main` returns, package-level variables are
  destroyed in reverse initialization order (main's last-initialized first,
  dependencies last), so a destructor may use variables of the packages it
  imports. This happens only when no other goroutine is alive: running or
  blocked goroutines may hold 'static borrows of globals, so when any
  remain (Go would just exit) globals are not destroyed and the leak check
  is skipped with a message. After an unrecovered panic (unwind strategy)
  globals are destroyed the same way, before the leak check; with
  `-panic=abort` nothing is destroyed. A panic in a global's initializer
  is an unrecovered panic of the program. A panic escaping a global's
  destructor ends the program like any panic escaping `Drop` (0009).

## Compilation model

The whole program — `main`, every imported package and the used parts of
the GBC standard library — is checked package by package in dependency
order and compiled to one C file. Each package's names are prefixed in C
with a sanitized form of its import path. Functions that cannot be
reached from `main`, the `init` functions, methods or function values are
not emitted (methods are kept: they can be reached through interfaces).

## Diagnostics

* `cannot find package "M/x" (no directory .../x in module M)`
* `import cycle not allowed: M/a imports M/b imports M/a`
* `name x not exported by package geom`; `p.x undefined (field x of geom.Point is not exported)`
* `cannot assign to package-level variable Default: package-level variables are read-only after initialization (use an atomic, mutex[T] or rwmutex[T] for shared mutable state)`
* `cannot move out of package-level variable Default (borrow it with &Default or copy it with clone(Default))`
* `package-level variable cache has type rc[T], which goroutines cannot share: ...`
* `initialization cycle: a refers to f, f refers to a`

## Compatibility impact

Go code that assigns package-level variables after initialization (counters,
caches, flags set in `init`) must use atomics or `mutex[T]` (the M14
translator can rewrite simple cases). `init` functions that fill maps must
become initializer functions (`var table = buildTable()`). Everything else
— module layout, import paths, exported names, init order — follows Go.

## Verification

Multi-package fixtures under `testdata/pkgs/<name>/` (each with `go.mod`;
run fixtures also compared with `go run` where compatible): cross-package
types, methods, interfaces, borrows and lifetime-annotated functions,
renamed imports, global read-only access, atomics/mutex globals, init
order across and within packages with destruction order observed by
`Drop`, exit with live goroutines; fail fixtures: unexported access, import
cycle, missing package, assignment/move/mut-borrow of globals, non-Sync
global, initialization cycle, `init` misuse.

## Unresolved questions

* Mutable globals for single-threaded programs (would need a global
  "no goroutines" proof or a `cell`-like checked wrapper that is Sync).
* Separate compilation and caching of packages.
* Third-party modules (`require`) and vendoring.
