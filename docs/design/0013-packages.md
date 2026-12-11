# 0013 — Packages, package-level variables and initialization

Status: implemented (M13.1). Builds on 0001 (ownership), 0008 (lifetimes),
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
* `gbc check DIR` also accepts a **library** package (any package other
  than `main`, M35, 0031 decision 3): it type-checks and borrow-checks the
  package and its imports exactly as when they are imported by a program,
  without requiring `func main` and without generating code. `gbc build`
  and `gbc run` still require `package main`.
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

Go (since M53): a `sync.Mutex` declared just before a variable guards it
(it lowers to a `mutex[...]` global), and an `int` global the program
writes lowers to an atomic:

```go
var Default = Config{Name: "prod", Retries: 3} // initialized once
var hits atomic.Int64                           // shared mutable state

var mu sync.Mutex // guards registry, declared just before it
var registry = map[string]int{}

var count int // written below: lowered to atomic.Int64

func Hit() int64 { return hits.Add(1) }

func Register(name string) {
	mu.Lock()
	defer mu.Unlock()
	registry[name]++
}

func Bump() { count++ } // count.Add(1)
```

`gbc translate -emit-gbc` prints `var registry =
mutex(map[string]int{})` and `_g := registry.Lock(); (*_g)[clone(*name)]++`
for `Register`. Returning a pointer into a package-level variable
(`func Get() *Config { return &Default }`) is reported as modifying it
(a translator gap, docs/limitations.md):

```
main.go:12:30: error[translate]: cannot translate: package-level variable Default is modified after initialization; GBC globals are read-only (guard it with a sync.Mutex declared just before it, or compute it in its initializer)
```

The rules below are stated in the GBC form, which the escape-hatch
dialect (a `//go:build gbc` file) writes by hand, `Get` included:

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
  state), which a global never allows — except function pointers (M91
  amendment below). Interface types do not say whether
  the value they hold is Sync, so an interface-typed global's initializer
  must show it: a conversion of a concrete Sync value
  (`var E error = &MyErr{...}`), `errors.New(...)` / `fmt.Errorf(...)`,
  another sentinel error (a re-export, M61: 0043 decision 8), or nil;
  any other initializer (e.g. a call returning `error`) is
  rejected. Interface values nested inside other types (`mutex[I]`,
  `[]I`, `map[K]I`, structs of them) are accepted, since M98 in every
  package as in the standard library: every owned interface value's
  dynamic value is Send and Sync (0039), checked where it is created;
  a borrowed interface (`ref[I]`, `mut[I]`) is a borrow and stays
  rejected (amended 2026-12-11, 0074 decision 3 (B), the human
  2026-12-09; before, such globals were rejected for the same reason
  as bare ones). A variable without an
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
  cannot be called or used as a value. (Go input: an `init` that alone
  writes package-level variables becomes their initializer, 0016 "Maps
  filled in `init`"; since M61 for several variables too, 0043 decision
  3, so its effects happen while variables are initialized, in
  dependency order, not after all of them; since M86, 0055, helpers it
  calls get twins, an `init` starting a goroutine stays rejected, and
  variables a package-level `sync.Once`, `OnceFunc`, `OnceValue` or
  `OnceValues` initializes become initializers too. The read-only rule
  itself is unchanged.)
* **Destruction.** After `main` returns, package-level variables are
  destroyed in reverse initialization order (main's last-initialized first,
  dependencies last), so a destructor may use variables of the packages it
  imports. This happens only when no other goroutine is alive: running or
  blocked goroutines may hold 'static borrows of globals, so when any
  remain (Go would just exit) globals are not destroyed and the leak check
  is skipped with a message. To make this deterministic for goroutines
  that are merely finishing (after their last send), exit waits up to
  ~100 ms while some other goroutine is still running (not blocked); this
  wait happens only when some global has a destructor. After an unrecovered panic (unwind strategy)
  globals are destroyed the same way, before the leak check; with
  `-panic=abort` nothing is destroyed. A panic in a global's initializer
  is an unrecovered panic of the program. A panic escaping a global's
  destructor ends the program like any panic escaping `Drop` (0009).

Amendment (M90, 0059): goroutines started during package
initialization are held until `main` starts, so initialization is
single-threaded; a `//gbc:registry` map or slice global is the one
exception to "read-only after its initializer": registration functions
of its package write it during initialization, and every read is
proved to run after `main` starts
(`docs/design/0059-package-init-order.md`).

## Compilation model

The whole program — `main`, every imported package and the used parts of
the GBC standard library — is checked package by package in dependency
order and compiled to one C file. Each package's names are prefixed in C
with a sanitized form of its import path. Functions that cannot be
reached from `main`, the `init` functions, methods or function values are
not emitted (methods are kept: they can be reached through interfaces).

## Diagnostics

* `cannot find package "M/x" (no directory .../x)`
* `import cycle not allowed: M/a imports M/b imports M/a`
* `name x not exported by package geom`; `p.x undefined (field x of geom.Point is not exported)`
* `cannot assign to Default: package-level variables are read-only after initialization; use an atomic, mutex[T] or rwmutex[T] for shared mutable state`
* `cannot move out of package-level variable Default (borrow it with &Default, or copy it with clone(Default))`
* `package-level variable cache has type rc[T], which goroutines cannot share: ...`
* `initialization cycle: a refers to f, f refers to a`

## Compatibility impact

Go code that assigns package-level variables after initialization (counters,
caches, flags set in `init`) must use atomics or `mutex[T]` (the M14
translator can rewrite simple cases). `init` functions that fill maps must
become initializer functions (`var table = buildTable()`). Everything else
— module layout, import paths, exported names, init order — follows Go.

## Implementation

* Loader (`internal/frontend/load.go`): finds `go.mod`, parses the main
  package and, depth first, every imported package; returns them in
  dependency order; reports import cycles. Unresolvable imports are
  reported by the checker at each import spec.
* Checker (`internal/types/pkg.go`, `check.go`): one checker per package
  sharing one `Info`; package scopes; `pkg.Name` resolved in calls,
  selectors and types with the exported-name rules (fields, methods,
  composite literals); globals are declared before signatures and their
  specs checked lazily on first use (in a synthetic per-package
  initializer function), recording the globals and functions each body and
  initializer names; Go's initialization-order algorithm runs after the
  bodies. The prelude (errors.New, runtime errors) is a hidden package.
* IR (`internal/ir/lower_pkg.go`): a use of a global is `*t` for a
  temporary `t = GlobalRef(X)` of type `ref[T]` that is never destroyed;
  such a reference carries no loan, so borrows through it are 'static and
  the existing mutability/move checks reject writes, mutable borrows,
  `take` and moves (with global-specific messages). Each package gets an
  init function (initializers then `init` funcs), called in order by the
  C `main`.
* Codegen: C names are prefixed with the package path (`P<path>__`);
  globals are static C variables; `gbc_drop_globals_fn` destroys them in
  reverse order and is registered with the runtime; functions unreachable
  from `main`, initializers, methods and thunks are not emitted.

## Verification

* `testdata/pkgs/run/`: `basic` (also run with `go run`, identical
  output: renamed imports, cross-package interfaces implemented in main,
  init order across and within packages, an atomic global), `globals`
  (atomics and a mutex-protected map hit from `wg.Go` goroutines,
  'static borrows of globals in loops and borrowing structs, a goroutine
  reading globals, destruction order main → reg), `ownership` (moves,
  lifetime-annotated functions, borrowing structs, interfaces and
  closures across packages; two packages named `util`), `exitlive` (a
  blocked goroutine: globals not destroyed, leak check skipped),
  `initpanic` (panic in an initializer: exit 2, initialized globals
  destroyed in reverse).
* `testdata/pkgs/fail/`: `access` (unexported fields, methods, functions,
  types, variables, constants; struct literals; methods on foreign
  types), `cycle`, `resolve` (missing directory, empty package,
  third-party module, hidden prelude, importing a `main` package, two
  package names in one directory), `globaltypes` (rc/cell/closure/borrow/
  interface/WaitGroup/zero-value rules, `init` misuse), `globalborrow`
  (assignment, `++`, `mut`, `take`, moves, map inserts, element writes,
  through boxes, in `init` and inside the declaring package),
  `initcycle` (direct, through functions, through methods, through a
  function literal). Since M53 T6 these are in GBC syntax under
  `testdata/gbcsyntax/pkgs/fail/` (Go enforces the access, cycle and
  most type rules itself, and the translator lowers writes to
  package-level variables), except the moves out of package-level
  variables, which stay in `testdata/pkgs/fail/globalborrow` in Go.
* The GC-free audit includes `pkgs/run/globals`; the package fixtures
  pass under ASan/UBSan and ThreadSanitizer.

## Unresolved questions

* ~~Globals with interface types nested in other types (`[]error`) are
  rejected~~: accepted since M98 (0074 decision 3 (B)), owned interface
  values being Send and Sync since M39.
* Globals of function type (would need shared, non-mutating closures).

* Mutable globals for single-threaded programs (would need a global
  "no goroutines" proof or a `cell`-like checked wrapper that is Sync).
* Separate compilation and caching of packages.
* Third-party modules (`require`) and vendoring.

## Amendment (2026-12-06, M91 T12): function-pointer package-level variables

The human decided (2026-12-06, progress M91 "Blockers", option (b)): a
package-level variable whose type holds function values (`func(...)`,
an owning closure type `*func(...)` such as a translated `type Hash
func(...)`, or maps, slices, arrays and structs of them) is accepted
when every function value its initializer stores is a **named
function** or a **function literal that captures nothing** (it may name
other package-level variables and functions, which are not captures).
Such a variable is still read-only after its initializer (the rule
above; a Go write after initialization stays "modified after
initialization", 0055 has no set-once form for it), so every value it
ever holds is a plain code pointer with no environment, like Rust's
`fn`: calling it, or a function value read out of it, is a **shared
use** of the variable, from any goroutine. Closures with captures stay
rejected, and so does any other initializer (a call returning a
closure), because nothing would show that the value has no state. A
nil function is not a code pointer either: when the zero value itself
holds one (a function type, a struct or array of one), a missing
initializer, `nil`, a struct literal omitting a function field or an
array literal shorter than its length is rejected; a map, slice or
pointer without an initializer is empty and accepted (a missing key's
call panics, as a nil owning closure's call does in GBC, through a
checked nil dereference).

Set-once initialization (0055, M86's rule) counts as initialization: a
variable without a value that one `init` fills becomes `var w =
initW()` (0043 decision 3), and is accepted when that initializer
function can only produce named functions and capture-free literals:
every function literal in its body captures nothing, it takes no method
values, receives no function values from a channel or an interface,
reads no other function-holding package-level variable that is not a
function pointer, and calls nothing but builtins and conversions that
takes or returns function values (semver's `init` filling
`constraintOps` with its named functions). The checker decides it once
bodies are typed. Writes that do not name the
variable on the left (`p := &DefaultHash; *p = Hash2`, `ops[k] = f`
from a goroutine) are the existing "modified after initialization" and
"cannot insert into map" errors. Registries of function values filled
by registration functions (`crypto.RegisterHash`) stay rejected; M90's
`//gbc:registry` is the route for them, a follow-up after M91. Uses
are not rewritten into direct calls (option (c) was not chosen; the
older function-alias rewrite of 0032 decision 7 for a single named
function bound in the same file is unchanged).

Accepted:

```go
type Hash func(files []string, open func(string) (string, error)) (string, error)
var DefaultHash Hash = Hash1                       // x/mod/sumdb/dirhash
var constraintOps = map[string]func(v, w string) bool{"": eq, "<": lt,
	">": func(v, w string) bool { return v > w }}  // semver
var exit = os.Exit                                  // getopt
var rules = []rule{{"long", isLong}}               // a struct field of function type
var initOps map[string]func(v, w string) bool       // filled by init with named functions
func init() { initOps = map[string]func(v, w string) bool{"<": lt} }
```

Rejected:

```go
var next = counter()                 // a call: the closure may capture state
var Callback func()                  // no initializer: a nil function
var ops map[string]func(int) int     // filled by init with scaler(2): a call
func init() { ops = map[string]func(int) int{"double": scaler(2)} }
func swap() { p := &scale; *p = triple } // a write through its address
var ops = map[string]func(int) int{"double": pick(true)}
func useTriple() { scale = triple }  // written after initialization
```

Amended by 0074 decision 4 (M98, 2026-12-11): an unexported variable
of a package other than `main` that its package's functions write after
initialization is no longer rejected but becomes a hook behind its own
lock; a function-typed one (`useTriple` above, outside `main`) becomes
`mutex[*func(...)]` and may only ever hold named functions and function
literals that capture nothing, as before; the checker allows only the
forms `*G.Lock() = f`, `(*G.Lock())(...)` and comparison with nil for a
user package's `mutex[F]` global (docs/design/0074-globals-written-after-start.md).

Ownership invariants: the variable owns no environment, so there is
nothing to drop, move or borrow mutably; a call through it reads only
the code pointer; a local read out of it (`f := ops[k]`, `for _, r :=
range rules`) is a shared borrow of the global and is called as one.
The checker records the property on the variable (`types.Var.FnPtr`);
the IR marks calls rooted at such a variable, or at a local declared
once from one, as shared calls (`CallValue.Shared`), which the borrow
checker treats as reads.

Amended again by 0081 ("Amends 0013 and 0048", the human, 2026-12-09,
implemented in M82 T4): static function values (`func(static, ...)`,
code pointers made only from named functions and function literals
that capture nothing) are Copy, Send and Sync and may be stored in
fields, slices, maps and mutex-guarded package-level tables such as
`image.RegisterFormat`'s, which the function-pointer rule above does
not cover (it keeps the variable read-only after initialization); see
docs/design/0081-image.md.
