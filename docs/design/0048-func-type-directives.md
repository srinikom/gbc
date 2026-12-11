# 0048 — Directives on function types: borrowed parameters and results, thread-safe callbacks

Status: accepted (delegated by the human, 2026-12-05). Plan:
M58-borrowed-func-types (M43, thread-safe func types, merged in).
Builds on 0004 (closures), 0008 (lifetimes of function values), 0010
(scoped goroutines), 0011 (Send and Sync), 0029 (functions used as
values), 0032 (shared-callable closures), 0040 (Go source mode,
directives), 0051 (borrowed interfaces are not Send or Sync). Notes
for 0044 (owning method values) and M40's callback adapters below.

## Motivation

Two things a Go function type cannot say in Go input today.

**Borrowed parameters and results.** GBC writes `func(it mut[Item])`,
`func(a, b ref[T]) int` and `func(ref[S]) ref[int]`; Go input only has
Go's types, which lower to owned values (`*Item` is a box). So a helper
that lends each element to a callback does not translate:

```go
func forEach(items []Item, f func(it *Item)) {
	for i := range items {
		f(&items[i]) // error[translate]: cannot use &items[i] (type ref[Item]) as type *Item in argument to f; ...
	}
}
```

and `sort`/`slices` callbacks over borrowed elements, closures returning
borrows and `maps`' iterators stay in gbc-tagged GBC files (M53 T3, T4;
since M58 T6 and T7 the comparison sorts and the `slices` iterators are
Go; docs/limitations.md).

**Thread-safe callbacks (M43).** A `wg.Go` goroutine may call a `func`
value only when its environment is known (0010, 0032): a local bound
once to a literal, or a named function. A `func` parameter may hold any
closure (Rust's `dyn FnMut`, neither `Send` nor `Sync`), so a parallel
loop taking a callback is rejected twice:

```go
func parallel(n int, work func(i int)) {
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { work(i) })
		// error[translate]: wg.Go: the goroutine cannot call work (type func(int)): its captures are not known here, ...
		// error[translate]: work is used after it was moved (at line 11); ...
	}
	wg.Wait()
}
```

Rust accepts it with `F: Fn(usize) + Sync`: callable through a shared
reference, and safe to share. 0051 left the same question open for
interface parameters (`&(dyn Tr + Sync)`).

## Decisions

### 1. One directive grammar: function-type specs

A **func spec** gives the GBC modes of a Go function type, position by
position, plus an optional thread-safety marker:

```
SPEC  := "func(" [MODE {"," MODE}] ")" [RES] ["+sync" | "+static"]  |  "sync"  |  "static"
MODE  := "_" | "own" | "ref" | "mut" | "view" | "mutview"
RES   := MODE | "(" MODE {"," MODE} ")"
```

* `_` (or `own`) keeps what Go input gives the position (an owned value,
  as today). `ref`/`mut` lend a pointer, string, struct, interface or
  map (`*Item` becomes `ref[Item]`/`mut[Item]`; a by-value `T` becomes
  `ref[T]`, as `//gbc:param x=ref` does for declared functions);
  `view`/`mutview` lend a slice. A Copy type of no reference (an `int`)
  takes only `_`. These are exactly `//gbc:param`'s modes and type rules.
* A result mode `ref`/`mut`/`view`/`mutview` makes the result a borrow
  with 0008's elided lifetime: it borrows from every reference argument
  and from the closure.
* `+sync` (or the bare `sync`, which keeps every position as it is) makes
  the type thread-safe (decision 3).
* No spaces (directive arguments are space-separated); a spec may be
  quoted.

It is written as the mode of a parameter, with the existing directive:

```go
//gbc:param f=func(mut)
func forEach(items []Item, f func(it *Item)) { ... }

//gbc:param cmp=func(ref,ref)
func sortBy(xs []Rec, cmp func(a, b Rec) int) { ... }

//gbc:param work=sync
func parallel(n int, work func(i int)) { ... }

//gbc:param get=func(ref)ref+sync
func lookupAll(keys []string, get func(k *Key) *Val) { ... }
```

on functions, methods and interface methods (where every implementation
takes it, like a `//gbc:param` pin there, M49). For an interface-typed
parameter only `sync` applies (decision 5). Errors at the directive's
line: the parameter is not a function (`f is not a function; a func
spec applies to parameters of function type`), the arity differs (`f
takes 1 parameter, the spec gives 2`), a mode the position's type cannot
take (the `//gbc:param` wording: `it (int) is passed by value in GBC;
only _ or own applies`), a nested function position (`a func spec
cannot describe the parameters of a nested function type yet`), and
`sync` on a parameter that is neither a function nor an interface.

Rejected alternatives: a separate directive per half (`//gbc:sync f`
beside `//gbc:param f=...`), which the plan asked to avoid; dotted
parameter paths (`//gbc:param f.it=mut`), which need names Go function
types often lack; inferring the modes from the callee's body alone,
which cannot choose `ref` against `mut` (the callbacks decide) and would
change exported signatures with their bodies (the directive is the
pin; the translator suggests it, decision 2).

Amended by 0081 ("Amends 0013 and 0048", M82 T4): `static` and
`+static` make the parameter a static function type `func(static,
...)`, a code pointer with no environment that callers give only as a
named function or a function literal that captures nothing; see
docs/design/0081-image.md.

### 2. Borrowed parameters and results (lowering)

For `//gbc:param f=func(mut)` the parameter lowers to `f func(it
mut[Item])`. Inside the function, calls of `f` pass borrows: `f(&items[i])`
becomes `f(mut(items[i]))` (a `ref` position `f(&x)` stays `f(&x)`; a
by-value position `cmp(a, b)` becomes `cmp(&a, &b)`), and a borrowed
result is used like the result of a function with `//gbc:result
borrows(...)`. Callers adapt their arguments:

* **A function literal** (directly, or a local bound once to one) gets
  the spec's modes, as M37's library callbacks do (`callbacks.go`
  `callbackRepair`): its parameters become `ref`/`mut`/views and their
  uses are adapted; its borrowed result is checked by GBC (0008).
* **A named function of the program** used only as values that flow to
  parameters with the same spec takes the spec's modes itself (its
  declaration lowers to `func bump(it mut[Item])`), so it runs on the
  caller's element, as in Go. This makes M40's copying adapter
  (`funcAdapterRepair`, which calls the function with clones of the
  borrowed arguments) unnecessary for such functions. A named function
  that is also used as a value elsewhere keeps Go's owned modes (0029)
  and goes through the adapter, which copies: allowed for `ref`
  positions of a by-value Go parameter (the function only sees a copy of
  what it reads, as M40); rejected for `mut` positions, where the copy
  would lose the writes Go makes, and for pointer parameters, where Go
  passes the caller's pointer (`show is also used as a function value
  elsewhere, so its parameters keep Go's owned modes, and an adapter
  would hand it a copy of the borrowed argument, not the caller's value;
  ...`).
* **A function parameter** of the caller passes through only with the
  same spec (types are compared as GBC types).

Without the directive, the translator's error suggests it: `cannot use
&items[i] ... in argument to f` with `f` a function-typed parameter gets
`add //gbc:param f=func(ref) above line N to lend the argument to f, or
func(mut) if the callbacks write through it`; a literal writing through a
`ref` position names the directive to change. GBC never applies it by
itself.

**The borrow cannot be retained.** The GBC type `func(it mut[Item])` gives
`it` a lifetime local to the call (0008), so a literal that stores it
(`keep = it`, `list = append(list, it)`, a send on a channel, a capture
by an owning closure or a goroutine) is rejected by the checker as for
any borrowed parameter; the callee keeps `items` exclusively borrowed
across each call, so the callback cannot be given two aliasing `mut`s.
Nothing in the checker changes for this half: the directive only lets Go
input reach types GBC already checks.

### 3. Thread-safe function values (GBC)

A new form of the borrowing function type, written with a leading
marker like an interface's mutating methods (`M(mut, x int)`, 0005):

```go
func(sync, i int)          // or func(sync, int); func(sync) with no parameters
func(sync, k ref[Key]) ref[Val]
```

A value of this type is a borrowing closure (0004) that is
**shared-callable** (calling it is a shared use, like a shared-callable
local, 0032) and whose environment is **thread-safe** (every captured
place is Sync, so several goroutines may call it at once). This is
Rust's `&(dyn Fn(P) -> R + Sync)`. Rules:

a. **Calls** of a thread-safe value are shared uses (`CallValue.Shared`):
   several closures may capture it shared, it may be called while other
   shared borrows of it exist.
b. **`wg.Go`** literals capture it by shared reborrow (0032 decision 2)
   and may call it from every goroutine; the goroutine check accepts it
   without looking at its captures (its type guarantees them).
c. **Forgetting** is implicit: a `func(sync, P) R` value is assignable to
   `func(P) R`.
d. **Making one.** A value of type `func(P) R` converts to `func(sync,
   P) R` only if it is
   * a function literal (in the conversion position), or a local
     variable bound once to one (0032's binding rule): its captures are
     checked — none is captured exclusively (the body never assigns,
     `mut`-borrows, `take`s or exclusively calls a captured variable),
     every captured place is thread-safe (`types.ThreadSafe`, the
     predicate `wg.Go` literals use, with 0051's rule for places reached
     through a borrowed interface), and every captured `func` value is
     itself a known closure checked the same way, a named function, or
     thread-safe;
   * a named function (no environment), or a local bound once to one;
   * a borrowing method value `x.M` whose method takes a `ref` receiver
     and whose receiver type is thread-safe;
   * already thread-safe.
   Anything else — a plain `func` parameter, a variable assigned more than
   once, a call result, a `mut`-receiver method value — is rejected:
   `cannot use work (type func(int)) as func(sync, int) value in argument
   to parallel: its captures are not known here, so it may not be safe to
   call from several goroutines (pass a function literal, a named
   function or a thread-safe func)`; a literal failing the check is
   rejected at the literal with the reason (`... it assigns total, which
   the goroutines would share` / `... it captures counts (type
   rc[cell[map[string]int]]): rc handles are not thread-safe ...`).
e. **Owning closures** are not thread-safe in this milestone
   (amended by M99 T3: `*func(sync, ...)` exists, docs/design/0078
   decision 3 (C); made only from an owning literal `&func(...) {...}`
   checked as in d., or a named function; it lends a `func(sync, ...)`
   and forgets to `*func(...)`; a `*func` value of unknown captures
   does not convert):
   `*func(sync, ...)` is rejected (`an owning closure cannot be
   thread-safe yet`), and a `*func` value does not convert to `func(sync,
   ...)` (its body may update its environment on every call). A stored
   thread-safe handler (a worker pool's field) is future work.
f. **Sync only.** There is no Send-only variant (`FnMut + Send`, called by
   one goroutine at a time): a callback moved to a single goroutine is
   rare in Go code, and the owning closure (already Send) covers storing
   one. The marker means Sync and shared-callable, never less.
g. Thread-safe function values are reference types like `func`: locals,
   parameters and single results only, never fields, elements or box
   contents (0004). So `wg.Go`'s check never has to look inside a stored
   value for one (M43's "nesting" question stays closed until `func`
   values may be fields).
h. **Generics**: a thread-safe function type may be a type argument where
   a function type may; each instance is checked again with its type
   arguments (0023). Named functions with lifetime parameters still cannot
   be used as values (0029).

Globals are unchanged: a named function used from several goroutines is
already allowed (0010, 0032 decision 4), and package variables follow
their own rules (0033).

### 4. Thread-safe callbacks in Go input

`//gbc:param work=sync` (or a spec ending `+sync`) lowers the parameter
to `func(sync, ...)`. The translator also **infers** it: a function-typed
parameter of a function or method of the program that a `wg.Go` literal
in its body captures becomes thread-safe, since GBC rejects that body
otherwise. Inference is sound because the marker is checked at every
call (decision 3d): it only moves the error to a caller that passes a
closure which is not thread-safe. It is not inferred for a function used
as a value (0029: its signature keeps Go's modes) nor for an interface
method's parameter (the implementations decide; use the directive on the
interface method, which every implementation then takes). Pins make an
exported signature stable (`gbc translate -pin` writes `//gbc:param
work=sync` like other inferred modes).

A caller's literal is unchanged (`parallel(4, func(i int) { acc.Add(i)
})`); GBC checks it at the call. The worker-pool example of the
motivation translates and runs when `Acc` guards its sum with a mutex
(`//gbc:guards`); the same call with a literal that writes a captured
`total` is rejected with the reason.

### 5. Thread-safe borrowed interface parameters (0051's proposal)

Accepted. GBC writes `ref[I, sync]`: a shared borrow of an interface
whose dynamic value is Sync, so the reference is Send and Sync (Rust's
`&(dyn I + Sync)`). Only `ref` (a `mut[I]` is never shared, and Rust's
`&mut dyn I + Send` is not needed to call methods from several
goroutines); only with an elided lifetime (`sync` is not a lifetime
name; `ref[I, a, sync]` is not supported). Conversions:

* a concrete value lent as `ref[I, sync]` must be Sync (checked at the
  lending site, as 2026-11-22's rule did for every `ref[I]`);
* an owned interface variable lent so is accepted (its dynamic value
  was checked Send and Sync when it was made, 0011);
* `ref[I, sync]` converts to `ref[I]` (forgets) and to `ref[J, sync]`
  for an interface `J` that `I` implements;
* `ref[I]` and `mut[I]` never convert to `ref[I, sync]`: their dynamic
  value is unknown (this is the 0051 `mut[I] → ref[I]` hole, closed by
  construction).

In Go input `//gbc:param w=sync` on an interface parameter that the
translator lends (`ref[I]`) makes it `ref[I, sync]`; the same inference
as decision 4 applies to an interface parameter a `wg.Go` literal
captures. A parameter the translator makes owned (it is stored, sent or
used by a `go` statement) is already thread-safe; the directive is then
reported stale.

### 6. Iterators and named function types

* **Iterators yielding borrows** (M58 T7; see the T7 notes):
  `//gbc:result borrows(x)` on a
  function or method whose result is `iter.Seq[*V]` or `iter.Seq2[K,
  *V]` (or `[]V` element views) lowers the yielded pointers to `ref[V]`
  borrowing `x` (`func (l ref[List]) All() iter.Seq[ref[string]]`). This
  uses the existing directive; no func spec is needed for results.
  Used to move `maps` and the gbc-tagged iterator functions of `slices`
  to Go (M53 T3, T4).
* **Named function types** (`type Visitor func(it *Item)`) do not lower
  in GBC today ("reference types cannot be stored in a type definition").
  When they do (a translator inlining, not planned here), a `//gbc:func
  SPEC` directive on the type spec would carry the same spec. Out of
  scope.

## Accepted examples

Go input:

```go
type Item struct {
	Name string
	Qty  int
}

//gbc:param f=func(mut)
func forEach(items []Item, f func(it *Item)) {
	for i := range items {
		f(&items[i])
	}
}

func bump(it *Item) { it.Qty++ } // only used as forEach's callback: takes mut[Item]

//gbc:param cmp=func(ref,ref)
func maxBy(xs []Item, cmp func(a, b Item) int) Item {
	best := 0
	for i := range xs {
		if cmp(xs[i], xs[best]) > 0 {
			best = i
		}
	}
	return xs[best]
}

type Acc struct {
	mu  sync.Mutex //gbc:guards sum
	sum int
}

func (a *Acc) Add(n int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sum += n
}

func parallel(n int, work func(i int)) { // work inferred thread-safe
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { work(i) })
	}
	wg.Wait()
}

func main() {
	items := []Item{{"bolt", 3}, {"nut", 5}}
	n := 10
	forEach(items, func(it *Item) { it.Qty += n })
	forEach(items, bump)
	fmt.Println(items, maxBy(items, func(a, b Item) int { return a.Qty - b.Qty }))

	acc := &Acc{}
	parallel(4, func(i int) { acc.Add(i) })
	fmt.Println(acc.sum)
}
```

`gbc translate -emit-gbc` prints `func forEach(items mutview[Item], f
func(it mut[Item]))`, `f(mut(items[i]))`, `func bump(it mut[Item])`,
`func maxBy(xs view[Item], cmp func(a, b ref[Item]) int) Item` with
`cmp(&xs[i], &xs[best])`, and `func parallel(n int, work func(sync, i
int))`. GBC syntax:

```go
//go:build gbc

func each(xs view[int], f func(sync, x int)) {
	var wg sync.WaitGroup
	for _, x := range xs {
		wg.Go(func() { f(x) })
	}
	wg.Wait()
}

func show(x int) { fmt.Println(x) }

func main() {
	var total atomic.Int64
	each([]int{1, 2, 3}, func(x int) { total.Add(int64(x)) }) // checked at the call
	each([]int{4}, show)                                      // a named function
	add := func(x int) { total.Add(int64(x)) }
	each([]int{5}, add)                                       // a local bound once
	var plain func(x int) = add
	plain(1)
	fmt.Println(total.Load())
}
```

Inside `each`, `var p func(x int) = f` forgets the marker (decision 3c).

## Rejected examples

Go input (`gbc check`; each in its own program):

```go
var keep *Item
forEach(items, func(it *Item) { keep = it }) // f=func(mut)
// error[translate]: cannot translate: ... it does not live long enough / borrowed parameter it escapes (GBC's lifetime error at the Go line)

total := 0
parallel(4, func(i int) { total += i })
// error[translate]: cannot translate: cannot use func literal as func(sync, int) value in argument to parallel: it assigns total, which the goroutines would share (use a mutex or an atomic)

//gbc:shared
counts := map[string]int{}
parallel(2, func(i int) { _ = len(counts) })
// error[translate]: ... it captures counts (type rc[cell[map[string]int]]): rc handles are not thread-safe (their counts are not atomic); use arc[T]

func run(f func(int)) { parallel(2, f) } // run used as a value: f stays plain
// error[translate]: cannot use f (type func(int)) as func(sync, int) value in argument to parallel: its captures are not known here, ...

func each(g getter) { // //gbc:param g=sync
	var wg sync.WaitGroup
	wg.Go(func() { fmt.Println(g.Get()) })
	wg.Wait()
}
each(cellHolder{})
// error[translate]: cannot lend cellHolder as a thread-safe getter (ref[getter, sync]) in argument to each: it contains a cell[int], which checks its borrows without synchronization; use mutex[T]
```

GBC syntax (adversarial):

```go
var f func(sync, x int) = func(x int) { n++ }        // error: assigns n
var g func(x int) = func(x int) {}
var h func(sync, x int) = g                          // error[send]: captures are not known here
var o *func(sync)                                    // error[unsupported]: an owning closure cannot be thread-safe yet
var r ref[getter] = &v
var s ref[getter, sync] = r                          // error[send]: a borrowed interface's dynamic value is not known to be thread-safe
var m mut[getter] = mut(w)
var t ref[getter, sync] = m                          // error[send]: same
k := func(x int) { cb(x) }                           // cb a plain func parameter, called exclusively
each(xs, k)                                          // error[send]: it calls cb, which ... not thread-safe
```

## Ownership invariants

* A thread-safe function value never writes its captured variables (no
  exclusive capture) and every place it reaches through its environment
  is Sync, so concurrent calls only perform reads of Sync data (or go
  through Sync interior mutability: mutexes, atomics, channels): data-race
  free by 0011's argument. Its loans are those of a shared-callable
  closure (shared borrows of its captures, 0032), so the captured
  variables outlive every goroutine that calls it (the `WaitGroup` holds
  the reborrow until `Wait`, 0010).
* The only ways to obtain one are decision 3d's, each of which either
  inspects the environment or has none; no conversion from an opaque
  `func`, `*func`, or borrowed interface exists, so the marker cannot be
  laundered (`func` → `func(sync)` through a parameter, a reassigned
  variable, a call result or a `mut` receiver).
* `ref[I, sync]` is obtained only from a value checked Sync at the
  lending site, an owned interface (checked when made), or another
  `ref[J, sync]`.
* Borrowed parameters of function types have the call's lifetime; a
  callee that lends elements keeps the source borrowed across each call
  (0008). The directive adds no checker rule: it lets Go input reach
  GBC types the checker already handles.

## Compatibility impact

* Accepts more: Go programs with the directive (or the inferred marker);
  GBC programs using `func(sync, ...)` and `ref[I, sync]`. The two
  existing rejections in the motivation become accepted when the callee
  is marked, and stay (with a hint naming `//gbc:param f=...`) when it is
  not.
* Rejects more: a caller of a function whose parameter is now inferred
  thread-safe and that passes a closure which is not (a plain `func`
  parameter of its own, or a literal writing captured state) is rejected
  at the call instead of in the callee's body. Exported API changes like
  other inferred modes (pins).
* Translator: `//gbc:param` accepts func specs and `sync`; M40's adapter
  is no longer used for named functions whose value uses all agree on a
  spec; an adapter for a `mut` position is now rejected rather than
  copying (no fixture relied on it; measured during M58 T2).
* GBC syntax: `func(sync, ...)` and `ref[I, sync]` are new forms; a
  parameter named `sync` as the first of a function type is read as the
  marker (as `mut` is in interface methods).

## Implementation notes

* **T1 (decision 3, GBC).** `types.Type.SyncMark` on `Fn` (part of
  `Identical`; printed `func(sync, ...)`); the marker is parsed by
  `splitMarker` (shared with the interface `mut` marker) in type
  expressions only, so a literal's own signature never carries it;
  `*func(sync, ...)` is rejected where the type is resolved.
  `Coercible` forgets the marker; `checker.syncConv` (expr.go) accepts a
  literal or a local variable (recorded in `Info.SyncConvs`), a named
  function, or a `ref`-receiver method value whose receiver expression
  is `ThreadSafe`, and rejects owning closures and every other
  expression. The IR marks the literal (`MakeClosure.Sync`) and records
  a variable conversion (`Func.SyncChecks`); calls of a thread-safe value
  are `CallValue.Shared` (by type, `sharedCall`), `wg.Go` captures it by
  shared reborrow (`spawnByVal`), and passing it on is a shared
  `FnBorrow`. The borrow checker (`checkSyncConvs`, `syncEnvWhy`) rejects
  an exclusive capture (`it changes n ...`, `it calls cb, which is not
  thread-safe ...`), a captured place that is not `ThreadSafe` (0051's
  rule for places behind a borrowed interface included), and a captured
  function value that is neither a known closure (checked recursively), a
  named function nor thread-safe; `checkSpawnEnvs` accepts thread-safe
  places without walking them. Fixtures:
  `testdata/gbcsyntax/run/sync_funcs.go` (literal, named function, local,
  method value, passing on and forgetting, a borrowed result; Res values
  destroyed on normal, early-return and panic paths; its Go twin in a
  comment), `testdata/gbcsyntax/fail/sync_funcs.go` and
  `sync_funcs_types.go` (every rejected source above, a recursive closure
  writing its capture, a capture assigned while the value lives).
* **T2 (decisions 1-2, translator).** `internal/directive/funcspec.go`
  parses and validates the spelling (`ParseFuncSpec`, called from
  `//gbc:param` validation); `internal/translate/funcspecs.go` checks a
  spec against the parameter's Go type (`specParam`: not a function,
  arity, a mode the position's type cannot take, a variadic position,
  a function used as a value), records it
  (`translator.fnSpecs`), renders the GBC type (`specType`, used by
  `genFields` and, for interface methods, `genInterfaces`; an interface
  method's spec is given to every implementation in the program,
  `implSpecs`) and gives calls of the parameter the spec's modes
  (`specArgModes` in `argModes`), so the existing call-site lending
  applies. Literal arguments are repaired by M37's `callbackRepair`
  unchanged. `planSpecFuncs` pins a named function whose every use as a
  value is an argument to a parameter with the same spec to the spec's
  modes and drops it from `valueFuncs`. `funcAdapterRepair` no longer
  builds a copying adapter for a `mut` position (`specValueHint`
  explains); `funcSpecHint` and `sharedSpecHint` add the suggestions.
  Fixtures: `testdata/run/func_specs.go` (gocompat; literals, named
  callbacks, `func(ref,ref)` by-value comparison, an interface method,
  early return, a recovered panic in the callback),
  `testdata/fail/func_specs.go` and `func_specs_shared.go` (a callback
  storing the borrow in a captured variable or slice, a goroutine
  capturing it, a named function kept at Go's modes, a write through a
  `ref` position), `testdata/translate/func_specs.go` (golden),
  `testdata/translate/fail/func_specs_bad.go` and `func_specs_syntax.go`.
* **T3 (decision 4, translator).** `inferSyncSpecs` (funcspecs.go, run
  from `planSpecFuncs`) gives a bare `sync` spec to a function-typed
  parameter captured by a `wg.Go` literal or by the `go func() { defer
  wg.Done() ... }()` form, skipping functions used as values, pinned
  parameters and methods implementing an interface of the program
  (`implementsIface`); `//gbc:param f=sync` and `func(...)+sync` go
  through `specParam`. The marker is printed by `specType`; T1's checks
  do the rest at each call. `apiPins` writes `//gbc:param f=sync` for an
  inferred parameter of an exported function; `syncSpecHint` suggests
  the directive when a plain function parameter is passed on to a
  thread-safe one. Fixtures: `testdata/run/sync_callbacks.go` (gocompat;
  inferred `wg.Go` and `go`+`Done` helpers, an interface method marked
  `sync` with a concurrent and a serial implementation, a named
  function, literals capturing atomics and a channel, a recovered
  panic; tsan and ASan/UBSan green), `testdata/fail/sync_callbacks.go`
  (a literal writing a capture, one capturing a `//gbc:shared` value, a
  plain parameter passed on), `testdata/translate/sync_callbacks.go`
  (golden).
* **T4 (decisions 1-2, borrowed results).** `specParam` takes result
  modes with the parameter rules (`fnSpec.results`); `specType` renders
  them (`func(it ref[Item]) ref[int]`). The function calling the
  parameter needs nothing new: GBC types the call's result as a borrow
  of the arguments and the closure (0008), so a write to the element or
  a second mutable call while it lives is rejected. `genLitResults`
  gives a literal argument the borrowed result type and lends its
  returns with `adaptArg` (`return mut(it.Qty)`, `it.Tags[:]`); GBC
  rejects a return of the literal's own local. `planSpecFuncs` also
  adopts named functions for specs with results (their result's borrow
  is inferred by 0025; a `mut` result is marked written in its
  `refFunc`). Fixtures: `testdata/run/func_spec_results.go` (gocompat:
  `func(ref)ref`, `func(mut)mut`, `func(ref)view`, a capture returned,
  named callbacks, early return, recovered panic),
  `testdata/fail/func_spec_results.go` (a write while the result lives,
  two mutable results, a returned local, a mutable result from a shared
  argument).
* **T5 (decision 5).** GBC: `refType` reads `ref[I, sync]` (I an
  interface, `SyncMark` on the `Ref`; `mut[I, sync]`, `ref[T, sync]` for
  a non-interface `T`, `ref[I, a, sync]` and a lifetime named `sync`
  rejected); `Identical` compares the mark, `String` prints it,
  `sendSync` makes it Send and Sync; `Coercible` never reborrows
  `mut[I]` into it; `ifaceAssignable` calls `syncIfaceLend`: another
  `ref[J, sync]`, `&x` of an owned interface place that goes through no
  dereference (`derefs`), or a borrow of a concrete Sync value; a
  `ref[I]`/`mut[I]` is rejected (`a borrowed interface may refer to a
  value that is not safe to share between goroutines`). Translator:
  `//gbc:param w=sync` on an interface parameter and `inferSyncSpecs`
  for one a `wg.Go` literal captures record `syncIfaces`; `genFields`
  renders a lent one `ref[I, sync]` (an owned one is already
  thread-safe); `syncSpecHint` suggests the directive for a function
  passing its own interface parameter on. Not on interface methods'
  parameters (reported). Fixtures: `testdata/gbcsyntax/fail/sync_ifaces.go`
  (ref[I], mut[I], a cell and an rc holder, `&*g`, the spellings),
  `testdata/run/sync_ifaces.go` (gocompat: inferred and marked, atomic,
  mutex-guarded and plain values, an owned interface; tsan and
  ASan/UBSan green), `testdata/fail/sync_ifaces.go` (a `//gbc:shared`
  value, a value holding one, a parameter passed on).
* **T6 (decision 6, standard library).** `sort.Slice`,
  `sort.SliceIsSorted`, `slices.SortFunc`, `slices.IsSortedFunc` and
  their pdqsort helpers moved from the gbc-tagged `sort_gbc.go` and
  `slices_gbc.go` to the Go sources (`stdlib/gosrc/sort/sort.go`,
  `stdlib/gosrc/slices/slices.go`) with `//gbc:param less=func(ref,ref)`
  / `cmp=func(ref,ref)`; `go run ./stdlib/lower` regenerates
  `stdlib/_src` with the same GBC signatures as before (compared line by
  line); `sort_gbc.go` is gone. **Still GBC**, with the reason: the
  `slices` iterators `All`, `Values`, `Backward` and their `copyable`
  variants, `collectRef` and `sortedRef` (they yield or consume
  `iter.Seq[ref[T]]`; decision 6's `//gbc:result borrows(s)` on an
  `iter.Seq[*T]` result is not implemented: the translator does not yet
  lower a yielded `*T` to `ref[T]` in the returned literal nor in the
  consumer's range loop), and all of `maps` (its functions return such
  iterators). `path/filepath.WalkDir` (a callback receiving a borrowed
  path) could now use a func spec; not part of this plan.
* **T7 (decision 6, iterators yielding borrows).** `//gbc:result
  borrows(s)` on a function whose only result is `iter.Seq[*T]` or
  `iter.Seq2[K, *T]` (`internal/translate/iterborrows.go`) renders the
  result as `iter.Seq[ref[T]]` (`mut[T]` when a source is pinned
  `mutview`/`mut`), gives each returned literal's `yield` parameter the
  borrowed type (an internal func spec, so `yield(i, &s[i])` lends the
  element) and lends the sources (`view`/`ref`, `mutview`/`mut`). The
  consumer needs nothing: its range variables take the yielded type, and
  the GBC checker does the rest: the iterator borrows `s` for as long as
  it is used, a yielded borrow lives for one call of the loop body. Every
  return must be a function literal (`return func(yield ...) {...}`),
  otherwise the directive is reported. Fixtures:
  `testdata/run/iter_borrows.go` (gocompat: `Seq` and `Seq2`, generic,
  a `mutview` iterator updating in place, early return, nested loops, a
  recovered panic), `testdata/fail/iter_borrows.go` (the source written
  inside the loop or while the iterator lives, reassigned by `append`,
  a write through a shared yielded borrow, two mutable iterators or a
  mutable and a shared one over one slice) and
  `testdata/fail/iter_borrows_kept.go` (a yielded borrow kept in an
  outer variable or slice, the iterator returned past its source).
  Standard library: `slices.All`, `Values` and `Backward` moved to
  `stdlib/gosrc/slices/slices.go`; their lowered GBC is unchanged.
  **Still GBC**, with the reason: the `copyable` variants (`allCopy`,
  `valuesCopy`, `backwardCopy`: Go has no `copyable` constraint),
  `collectRef` and `sortedRef` (an `iter.Seq[ref[T]]` parameter: func
  specs do not reach nested function types), and all of `maps`:
  `Values`/`All` yield borrows of map values, which Go cannot address;
  their copyable variants and `collectRef` as above; `Equal` compares
  values in place (`&(*m)[k]`); and `Keys` and `Collect` alone hit a
  translator limitation (a range over a generic map parameter pinned
  `ref` fails with "invalid indirect of k"), so the package stays one
  GBC file rather than splitting two functions out.

## Unresolved questions

* Thread-safe owning closures (`*func(sync, ...)`), for handlers stored
  in a worker pool's fields: needs a shared-callable owning closure
  (its body must not update its environment) and Sync captures; and a
  Send-only (`FnMut + Send`) variant.
* Func specs for nested function positions (an iterator parameter
  `seq func(yield func(*V) bool)`), and for function-typed results and
  fields (`//gbc:result func(ref)`, owning closures with borrowed
  parameters).
* Named function types (decision 6).
* `mut[I]` thread-safe variants and explicit lifetimes with `sync`.
