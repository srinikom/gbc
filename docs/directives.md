# `//gbc:` directives: reference

GBC compiles ordinary Go (`docs/design/0040-go-source-mode.md`). Where
the translator cannot infer an ownership decision, a `//gbc:` comment
states it. Directives are comments, so the go command ignores them and
the files keep building with Go (`TestGoStillBuilds`). This page lists
every directive; the design and its rationale are in 0040
("Implementation notes (M48)").

## Syntax

```go
//gbc:NAME [ARG ...]
```

* A line of its own, directly above what it applies to (a declaration,
  type spec, field, interface method or statement), or trailing on that
  line. No space after `//`, like `//go:` directives.
* Arguments are separated by spaces; quote one with spaces:
  `//gbc:unsupported "uses reflect"`.
* Above a top-level declaration with a doc comment, gofmt separates them
  with a `//` line; `gbc translate -w` writes it that way.
* A misplaced, unknown or malformed directive is an error at its line
  (`unknown directive //gbc:shard (did you mean //gbc:shared?)`,
  `//gbc:clone applies to a statement, not a field`).

## Directives

| Directive | On | Effect | Differs from Go? |
|---|---|---|---|
| `//gbc:param x=MODE ...` | function, method, interface method | Pins a parameter's mode: `own`, `ref`, `mut` (maps, pointers, strings, interfaces, structs), `view`, `mutview`, `own` (slices); `mut` on a variadic `...any` makes it a list of exclusive borrows, `...mut[any]` (Scan destinations, M80, 0076 decision 1 (A)). The signature no longer follows the body. On an interface method, every implementation takes the mode, including those in other packages, which cannot otherwise change it (M49). On a function-typed parameter, a func spec `f=func(MODE,...)` gives the parameters of the function borrowed modes (`_` keeps one), and `f=sync` (or `+sync`) makes it thread-safe (M58, 0048). | no |
| `//gbc:recv ref\|mut` | method with a pointer receiver | Pins the receiver mode. | no |
| `//gbc:recv own` | method with a value receiver | The method consumes its receiver (GBC's by-value receiver): a call moves it, where Go copies it, so a later use is "use of moved value". Such a method cannot implement an interface method (0044). | no (stricter) |
| `//gbc:result borrows(x)` | function, method | Pointer and slice results borrow from parameter or receiver `x` (accessors such as `func (inv *Inventory) At(i int) *Item`). `borrows(x, y)` lists several sources: each return is data of one of them, and the result borrows all of them. On a generic function the lifetime follows the type parameters (0045). `x` may be a map: a result `x[k]` (or `x.f[k]` through a source) of a map holding pointers or slices lends the entry in place, and the map is frozen while it is used; a missing key panics at the return, where Go returns nil (0045). `ref borrows(x)` makes the borrowed results shared borrows (`ref[T]`, `view[T]`) even where GBC would make them mutable (an exported method's pointer result): the source can be read while the result is held, the result cannot be written through (M76, 0077 decision 7). | no |
| `//gbc:result ref` | interface method | The method's pointer and slice results are shared borrows of the receiver (`ref[T]`, `view[T]`), so an implementation marked `//gbc:result ref borrows(recv)` implements it; the result cannot outlive the interface value (M76). | no |
| `//gbc:mut` | interface method | The method mutates its receiver, so implementations in other packages may take `mut`. | no |
| `//gbc:clone` | statement | Copies where Go shares, for this statement only (the `-clone` flag, per site). | yes |
| `//gbc:take` | statement | Moves out of a field, element or reused variable and leaves it zero. | yes |
| `//gbc:move` | statement | The values the statement assigns or passes to owned parameters move, as in GBC, where Go copies a string or struct: a later use is "use of moved value", not repaired with a copy. Never reported stale. | no (stricter) |
| `//gbc:shared` | type | `*T` becomes `rc[cell[T]]`: shared owners, run-time borrow checks (the `-rc` flag, per type). | yes |
| `//gbc:shared` | `x := ...` or `var x = ...` of a map or slice | The value becomes `rc[cell[...]]`, shared by `y := x` copies in the same function; each statement borrows it at run time (a conflicting write panics). Use it only by index, slice, range or as a call argument. | yes |
| `//gbc:shared` | `x := ...` or `var x T` of another Copy type (float, struct, array) | The variable becomes `arc[mutex[T]]`, shared with the closures and goroutines that capture it (each owning closure gets a handle); a statement that changes it locks it, reads copy it under the lock (re-locking in the same goroutine panics). Integers and bools need no directive: they are shared as atomics. | yes |
| `//gbc:shared sync` | type | `*T` becomes `arc[mutex[T]]` for values that reach goroutines; each statement locks. | yes |
| `//gbc:shared arc` | type (library packages) | `*T` becomes `arc[T]` in the package and every importer (recorded in the package summary): copies clone the handle, goroutines get their own, the value is freed when the last handle drops (a `//gbc:closer` Close then runs), `==` on handles is rejected. The type must pass the check `gbc vet` also runs: unexported fields, pointer receivers that only share the value (a field a method changes is `//gbc:guards`-guarded, or an atomic or a channel). M80, 0076 decision 8. | no |
| `//gbc:weak` | `*T` field | A back pointer (parent, prev): `weak[cell[T]]`, so cycles don't leak; makes `T` shared if it is not marked. The field reads nil once no strong pointer is left. A local (or parameter) holding a `T` keeps it to the end of its scope, also when its last use passes it to a call (the call gets a clone of the handle), so a tree built from `root := &Node{}` reads its root until `root` goes out of scope; after that only other strong pointers keep it (a leaf returned from the function that built the tree loses its parent). | yes |
| `//gbc:borrows` | struct type | The struct borrows (a lifetime struct, 0025); constructors returning its literal take the lifetime. `//gbc:borrows k v` names two or more lifetimes, tracked separately (0049): each borrowing field then picks one with `//gbc:lifetime`. On a generic type the lifetimes follow the type parameters (0045). | no |
| `//gbc:lifetime k` | borrowing field of a `//gbc:borrows k v` struct | The field borrows for lifetime `k` only: data read from it, and results of methods returning it, keep only `k`'s source borrowed. | no |

| `//gbc:guards f g ...` | `sync.Mutex`/`RWMutex` field | The fields this mutex protects move into `mutex[...]`; accessing them unlocked is an error. | no |
| `//gbc:locked mu` | method | A "Locked" helper: it runs with its caller holding the receiver's `mu` and uses the caller's lock (a hidden guard parameter) for the data `mu` guards. Callable only directly, on the receiver of an enclosing `mu` lock region or from another `//gbc:locked mu` method; never as a method value or in `go`/`defer` (0047). | no |
| `//gbc:closer` | `Close` method | `Close` becomes the destructor: a value the program forgets to close is closed at the end of its scope; a second `Close` returns nil. | yes (second `Close`) |
| `//gbc:drop` | `Drop` method | Acknowledges that a method named `Drop` is GBC's destructor: it runs when the value is destroyed (end of scope, early return, panic), where Go never calls it. A `Drop` method without it is an error. Needs a pointer receiver, no arguments, no results. | yes |
| `//gbc:any T ...` | generic function or type | The named type parameters keep the constraint `any`: GBC does not infer `copyable` for them, so a copy, zero value or move out of a reference of `T` is an error at that statement (a type's methods included). An API pin: never stale on an exported declaration. Errors: no type parameters, an unknown name, a constraint other than `any`. | no (stricter) |
| `//gbc:registry` | package-level map or slice variable | A registry (0059): written only during package initialization, by registration statements (`r[k] = v`, `r = append(r, ...)`) in package-level functions of its package that only `init` functions and initializers (of any package) call; read only by code that runs after `main` starts. Inferred for an unexported variable with that shape that no `init` writes itself (`crypto.RegisterHash`, `image.RegisterFormat`, `sql.Register`); the directive pins it (an exported one too, or one an `init` writes), and a pinned variable without the shape is an error. | no (stricter) |
| `//gbc:unsupported "why"` | function, method | GBC does not compile the body; reaching it is an error naming the reason, an unused one is allowed. | no (never runs) |

"Differs from Go" is class 2 of 0040: the directive is the
acknowledgement, and `-explain` lists every such site (below). A
`//gbc:closer` type's second `Close` returns nil without running, where
Go runs it again.

## Examples

Every example is a complete `package main` in its module (only the
relevant part is shown); the output is what `gbc run .` and `go run .`
print.

### Signatures: `//gbc:param`, `//gbc:recv`

Pins keep a signature from following its body, and say what the body
alone does not:

```go
// Total sums xs. Pinned: a later body that writes xs[i] would
// otherwise change the inferred signature to mutview[int].
//
//gbc:param xs=view
func Total(xs []int) int {
	t := 0
	for _, x := range xs {
		t += x
	}
	return t
}

type Log struct{ lines []string }

// Len only reads, but the API reserves a mutable receiver.
//
//gbc:recv mut
func (l *Log) Len() int { return len(l.lines) }

// Add keeps line: the caller hands it over (a move) instead of lending
// it (a borrow, and a copy here).
//
//gbc:param line=own
func (l *Log) Add(line string) { l.lines = append(l.lines, line) }
```

`gbc translate` lists the result (`func Total(xs view[int]) int`,
`func (l mut[Log]) Len() int`, `func (l mut[Log]) Add(line string)`).

### Destination lists: `//gbc:param dest=mut` on `...any`

A variadic `...any` parameter whose arguments are pointers the function
writes through (`database/sql`'s `Rows.Scan(&id, &name)` and helpers of
its shape) is pinned `mut`. It becomes GBC's `dest ...mut[any]`, and
each `&x` argument an exclusive borrow lent for the call:

```go
//gbc:param dest=mut
func (r *Row) Scan(dest ...any) error {
	for i := range dest {
		if err := assign(dest[i], r.cols[i]); err != nil { // assign: //gbc:param v=mut
			return err
		}
	}
	return nil
}

r.Scan(&u.ID, &u.Name) // r.Scan(mut(u.ID), mut(u.Name))
```

Each argument is checked as its own borrow: `r.Scan(&a, &a)`, a variable
and its field, or two elements of one slice are rejected ("cannot borrow
a as mutable more than once at a time"). In the function, use `dest[i]`
(lent on for one use: a call, a type switch), `len(dest)`, `for i :=
range dest` and `f(dest...)` to forward the list to another such
function; storing, copying, returning or capturing the list, ranging
over its values, keeping an element, or replacing one (`dest[i] = &y`)
is rejected. A `[]any` of pointers built in a loop cannot be spread
into it (a slice cannot hold borrows). Only `...any` takes the pin
(`...mut[T]` for other `T` is not provided).

A pointer to an `any` variable (or field) is lent as the variable
itself (0076 decision 1 (A)): the function's `case *any:` matches it
and `*d = v` replaces its value, as in Go; no other case matches it:

```go
switch d := v.(type) { // v: an element dest[i], or a parameter pinned mut
case *int64:
	*d = n
case *any:
	*d = src // var x any; r.Scan(&x): x now holds src, its old value dropped
}
```

### Callbacks over borrowed values: func specs

A function-typed parameter takes a **func spec**: one mode per
parameter of the function (`_` keeps the Go mode). The helper then lends
each argument to the callback instead of handing it a pointer it could
keep:

```go
//gbc:param f=func(mut)
func forEach(items []Item, f func(it *Item)) {
	for i := range items {
		f(&items[i])
	}
}

func bump(it *Item) { it.Qty++ }

//gbc:param cmp=func(ref,ref)
func maxBy(xs []Item, cmp func(a, b Item) int) int { ... }
```

`forEach` lowers to `func forEach(items mutview[Item], f func(it
mut[Item]))`; function literals passed to it take `mut[Item]`, and so
does `bump` when it is used as a value only for parameters with the same
spec. A callback that keeps the borrow (`last = it`, `append(all, it)`,
a goroutine capturing it) is rejected, as is a write through a `ref`
position. On an interface method the spec binds every implementation.
A result mode lends the callback's result (`//gbc:param
key=func(ref)ref` for `key func(it *Item) *int`): the literal's result
becomes `ref[int]`, what it returns must be data of its arguments or
captures (never its own local), and the function calling `key` cannot
change the element while the result is in use.
Without the directive, `gbc translate` suggests it where a helper passes
`&items[i]` to its callback.

A callback that goroutines call at the same time is **thread-safe**:
`//gbc:param work=sync` (or a spec ending `+sync`, `func(ref)+sync`)
lowers it to `func(sync, i int)`. It is inferred when a `wg.Go`
goroutine of the function captures the parameter, and `gbc translate
-pin` writes the directive on exported functions:

```go
func parallel(n int, work func(i int)) {
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Go(func() { work(i) })
	}
	wg.Wait()
}
```

Every caller's argument is checked: a literal whose captures are
thread-safe (atomics, channels, values it only reads) or a named
function is accepted; a literal writing a captured variable, capturing
a `//gbc:shared` value, or a plain function parameter passed on is
rejected (the last with a suggestion to mark that parameter `sync`
too). On an interface method, the directive binds every
implementation. On an interface parameter, `//gbc:param w=sync` (also
inferred when a `wg.Go` goroutine reads `w`) lends it as `ref[I, sync]`:
callers lend a value that is safe to share (no `//gbc:shared` state, no
`cell` or `rc`) or an owned interface variable, and a function passing
on its own interface parameter needs the directive too. Nested function types and named function types are not
supported yet (docs/limitations.md).

### Consuming receivers: `//gbc:recv own`

A value receiver is borrowed in GBC (`ref[T]`). A method that takes its
receiver over (a builder's `Build`, a handle giving up its resource)
says so; the call then moves the receiver, where Go copies it:

```go
type Builder struct{ parts []string }

func (b *Builder) Add(s string) { b.parts = append(b.parts, s) }

// Build consumes the builder.
//
//gbc:recv own
func (b Builder) Build() string { return strings.Join(b.parts, "+") }

b := Builder{}
b.Add("a")
fmt.Println(b.Build()) // b moves into Build
// b.Add("x") here: use of moved value (Go would use its copy)
```

`go c.Report(done)` of such a method gives the goroutine the receiver.
A method body that moves out of its borrowed value receiver is rejected
with the advice to add the directive. Rejected: on a pointer receiver
("//gbc:recv: own needs a value receiver ..."), and a type whose
consuming method would implement an interface method ("Doc.String
consumes its receiver (//gbc:recv own); an interface call borrows it").
Design: 0044.

### Results that borrow: `//gbc:result borrows(...)`

Without it, a `*T` result is an owning box and a slice result an owned
slice:

```go
// At returns a pointer into the inventory, not a new box.
//
//gbc:result borrows(inv)
func (inv *Inventory) At(i int) *Item { return &inv.items[i] }

// Longer returns whichever slice is longer: the result borrows both.
//
//gbc:result borrows(a, b)
func Longer(a, b []int) []int {
	if len(a) >= len(b) {
		return a
	}
	return b
}
```

While the result is used, the borrowed values cannot change (below,
`//gbc:borrows`).

A result can borrow a map entry that holds a pointer or a slice
(docs/design/0045-generic-and-map-borrows.md); the caller writes
through it in place, and the map cannot change while it is used:

```go
type Registry struct{ byName map[string]*Counter }

//gbc:result borrows(r)
func (r *Registry) Get(name string) *Counter { return r.byName[name] }

func main() {
	r := Registry{byName: map[string]*Counter{"a": {}}}
	c := r.Get("a")
	c.N++                       // writes the entry
	r.byName["b"] = &Counter{}  // rejected while c is used:
	fmt.Println(c.N)            // "cannot insert into map r.byName because it is borrowed"
}
```

GBC references are never nil, so a missing key panics in `Get` (Go
returns nil, and panics where the caller dereferences it).

An exported method's pointer result borrowed this way is a *mutable*
borrow (callers in other packages may write through it), so the
receiver cannot be used otherwise while it is held. `ref` before
`borrows` makes it a shared borrow: the receiver can still be read, the
result cannot be written through, and it still cannot outlive its
source. On an interface method, `//gbc:result ref` (no source: the
result can borrow only the receiver) makes its results shared borrows
of the receiver, so such methods implement it (M76,
docs/design/0077-public-key-crypto.md decision 7; crypto/ecdh's
`PrivateKey.PublicKey` and `KeyExchanger`):

```go
type Exchanger interface {
	//gbc:result ref
	Public() *Public
	Agree(remote *Public) int
}

//gbc:result ref borrows(k)
func (k *Key) Public() *Public { return k.pub }

func main() {
	k := keys.New("alice", 5)
	fmt.Println(k.Agree(k.Public())) // two shared uses of k
	p := k.Public()
	k.Rotate()  // rejected while p is used: "cannot borrow *k as mutable because it is also borrowed as shared"
	p.N = 0     // rejected: "cannot assign to ..., which is behind a shared reference"
}
```

### Interface methods: `//gbc:mut`, `//gbc:param`

An interface whose implementations live in other packages decides
their modes:

```go
// Sink is implemented in other packages: the modes are decided here.
type Sink interface {
	//gbc:mut
	//gbc:param xs=view
	Put(xs []int)
}
```

Without `//gbc:mut`, an implementation in package `main` whose `Put`
changes its receiver is rejected:

```
main.go:11:15: error[translate]: (*Sum).Put mutates its receiver, but Sink.Put (out/out.go:6) is read-only; add //gbc:mut above it
```

### Statements: `//gbc:clone`, `//gbc:take`

```go
// Flush hands over the pending items and leaves the queue empty.
func (q *Queue) Flush() []string {
	//gbc:take
	out := q.pending // Go leaves q.pending as it was
	return out
}

func main() {
	a := []int{1, 2, 3}
	//gbc:clone
	b := a // GBC copies; Go shares the array
	b[0] = 9
	fmt.Println(a, b)

	q := Queue{pending: []string{"x", "y"}}
	fmt.Println(q.Flush(), len(q.pending))
}
```

```
$ gbc run .
[1 2 3] [9 2 3]
[x y] 0
$ go run .
[9 2 3] [9 2 3]
[x y] 2
```

Both directives change what the program does, and the output shows it:
that is why they are never inferred.

### Statements: `//gbc:move`

Go copies a struct or string passed by value; `//gbc:move` makes the
call hand it over, as GBC does, so a later use is an error rather than
a copy. The parameter must own its argument (`//gbc:param m=own`; an
inferred parameter that only reads is a borrow, and nothing moves):

```go
//gbc:param m=own
func send(m Msg) { fmt.Println("sent", m.Body) }

func main() {
	m := Msg{"hi"}
	//gbc:move
	send(m) // m is handed over, as GBC moves it
	fmt.Println(m.Body)
}
```

```
main.go:14:2: error[translate]: use of moved value: m (moved at line 13, //gbc:move)
```

Without the pin, `m` would be a borrowed parameter, and a `//gbc:move`
out of it in `send` is an error that names the pin, never a copy
("//gbc:move cannot move m: it is a borrowed parameter of send
(inferred, not owned); pin it owned with //gbc:param m=own on send to
move it").

### Shared pointers: `//gbc:shared`, `//gbc:weak`

```go
// Two services share one *Config.
//
//gbc:shared
type Config struct{ Verbose bool }

type Service struct {
	name string
	cfg  *Config
}

// A tree with back pointers. //gbc:weak makes Node shared too.
type Node struct {
	name     string
	children []*Node
	//gbc:weak
	parent *Node
}

func main() {
	cfg := &Config{}
	api := Service{"api", cfg}
	db := Service{"db", cfg}
	cfg.Verbose = true
	fmt.Println(api.cfg.Verbose, db.cfg.Verbose)

	root := &Node{name: "root"}
	leaf := &Node{name: "leaf", parent: root}
	root.children = append(root.children, leaf)
	fmt.Println(leaf.parent.name, len(root.children))
}
```

```
$ gbc run .
true true
root 1
$ gbc build -explain .
main.go:7:1: note[divergence]: //gbc:shared: pointers are counted with run-time borrow checks (rc[cell[T]]): a conflicting borrow panics, where Go reads or writes
main.go:19:2: note[divergence]: //gbc:weak: the field does not keep its object alive: it reads nil once no strong pointer is left (locals hold theirs to the end of their scope), where Go keeps the object
```

### Library handles: `//gbc:shared arc`

A library type whose values many goroutines use through one pointer
(`*sql.DB`, a pool, a registry) is marked `//gbc:shared arc`. Its
methods share the receiver: what they change sits behind a
`//gbc:guards` mutex, in atomics or in channels.

```go
package pool

//gbc:shared arc
type Pool struct {
	name string
	mu   sync.Mutex //gbc:guards st
	st   state
	hits atomic.Int64
}

func (p *Pool) Take() int { ... } // locks p.mu, p.hits.Add(1)

//gbc:closer
func (p *Pool) Close() error { ... }
```

`*pool.Pool` is `arc[pool.Pool]` in the package and in every importer:
`q := p`, `go worker(p)`, a goroutine literal and a struct field each
hold a handle, and the pool's `Close` runs once: when called, or when
the last handle drops. A method that writes an unguarded field
(`p.n++`), calls a mutating method on one, or has a value receiver, and
an exported field, are errors at the directive; `gbc vet` reports the
same. Outside the methods, a write through a handle is GBC's error
("cannot assign to s.name, which is shared by an arc handle"), and
handles do not compare with `==`.

### Across goroutines and locks: `//gbc:shared sync`, `//gbc:guards`

```go
// Counter values reach several goroutines.
//
//gbc:shared sync
type Counter struct{ n int }

type Stats struct {
	mu   sync.Mutex //gbc:guards hits
	hits map[string]int
}

func (s *Stats) Hit(page string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hits[page]++
}

func bump(c *Counter, done chan<- bool) {
	c.n++
	done <- true
}
```

`go bump(c, done)` passes a counted handle, and each statement that
touches the counter locks it. `hits` lives inside the mutex, so reading
it without the lock is an error:

```go
func main() {
	st := Stats{hits: map[string]int{}}
	st.Hit("home")
	fmt.Println(st.hits["home"])
}
```

```
main.go:28:14: error[translate]: cannot translate: st.hits is guarded by mu (//gbc:guards); lock st.mu first
```

### Helpers that run locked: `//gbc:locked`

Go code often splits a locked operation into a helper that relies on
its caller holding the mutex. `//gbc:locked mu` says so: the helper
reads and writes the fields `mu` guards through its caller's lock
(0047 decision 5).

```go
type Stats struct {
	mu    sync.Mutex //gbc:guards total
	total int
}

//gbc:locked mu
func (s *Stats) addLocked(n int) { s.total += n }

func (s *Stats) Add(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.addLocked(n) // s.addLocked(mut(*_g), n): the caller's guard
}
```

Without the directive the helper is an unlocked access (an error with
`//gbc:guards`); for a mutex whose data the translator infers, the
helper would lock again and deadlock, so the call is an error that
names the directive:

```
main.go:16:9: error[translate]: cannot translate: s.mu is locked here and s.totalLocked would lock it again where it uses s.total (GBC locks each access outside a lock region; Go does not lock there): mark totalLocked //gbc:locked mu
```

A `//gbc:locked` method called without the lock, on another value, as
a method value or in a `go` or `defer` statement, one that locks its
own mutex, and a writing helper under `RLock` are errors; it cannot
return a pointer or sub-slice into the data it guards. A `defer
mu.Unlock()` must be in the function's top-level block: Go holds the
lock until the function returns, GBC's guard only to the end of its
block.

### References declared before they are assigned

No directive is needed for a pointer or slice variable declared without
a value and assigned later, as long as every assignment borrows (`&x`,
a sub-slice, a parameter, a call whose result borrows): it becomes a
reference (`ref`, `mut`, `view`, `mutview`), and GBC checks that every
path assigns it before a use and that what it refers to lives long
enough (0047).

```go
func larger(a, b *Item) string {
	var big *Item // ref[Item]
	if a.count > b.count {
		big = a
	} else {
		big = b
	}
	return big.name
}
```

A variable assigned a borrow on one path and an owned value (`new`,
`&T{...}`, `make`, ...) on another is an error naming both lines
("q is assigned a borrow (&x, line 10) and an owned value here"); one
that is returned, stored, compared with `nil` or used in a function
literal stays an owning pointer.

### A shared local: `//gbc:shared` on a variable

```go
	//gbc:shared
	grid := []int{0, 0, 0, 0}
	row := grid
	fill(row, 7)
	fmt.Println(grid)
```

`row` and `grid` are one `rc[cell[[]int]]`: the program prints
`[7 7 7 7]`, as Go does.

### A variable shared with closures: `//gbc:shared` on a captured variable

A closure that outlives its statement (returned, stored, started with
`go`) owns what it captures. Go shares a captured variable with the
function and the other closures; GBC does the same for integers and
bools without a directive (they become atomics behind a counted handle)
and, with `//gbc:shared`, for other Copy types:

```go
func meter() (func(float64), func() float64) {
	//gbc:shared
	total := 0.0
	calls := 0 // an integer: shared without a directive
	add := func(x float64) { total += x; calls++ }
	avg := func() float64 { return total / float64(calls) }
	return add, avg
}
```

`total` becomes `arc[mutex[float64]]`: `add` locks it for its statement,
`avg` reads a copy under the lock. Without the directive the program is
rejected ("total is captured by a function literal that outlives its
statement and is changed while code outside the literal also uses it
... mark the variable //gbc:shared to share it"). `gbc build -explain`
lists the directive: a statement that holds the lock and calls code
using the variable again panics, and other goroutines wait for the
statement (docs/design/0046-shared-captures.md).

### Borrowing structs: `//gbc:borrows`

```go
// Tokenizer reads words out of a buffer it does not own.
//
//gbc:borrows
type Tokenizer struct {
	src []byte
	pos int
}

func NewTokenizer(src []byte) Tokenizer { return Tokenizer{src: src} }

// Next returns the next word, a sub-slice of the source.
func (t *Tokenizer) Next() ([]byte, bool) {
	for t.pos < len(t.src) && t.src[t.pos] == ' ' {
		t.pos++
	}
	start := t.pos
	for t.pos < len(t.src) && t.src[t.pos] != ' ' {
		t.pos++
	}
	return t.src[start:t.pos], start < t.pos
}

func main() {
	src := []byte("own borrow move")
	tz := NewTokenizer(src)
	w1, _ := tz.Next()
	w2, _ := tz.Next()
	fmt.Println(string(w1), string(w2))
}
```

The words borrow `src` (not the tokenizer), so `w1` stays valid while
`Next` runs again. Writing `src` while they are used is rejected:

```go
	w2, _ := tz.Next()
	src[0] = 'O' // rejected: w1 and w2 still borrow src
	fmt.Println(string(w1), string(w2))
```

```
main.go:32:11: error[translate]: cannot translate: cannot assign to src[_] because it is borrowed; a view or borrow of src[_] is still used later (Go shares the data; reorder so the borrow ends first, or copy the data explicitly in Go)
```

A struct borrowing from two sources names a lifetime for each with
`//gbc:borrows k v`, and every borrowing field picks one with
`//gbc:lifetime` (docs/design/0049-per-field-lifetimes.md). Data read
from a field then keeps only that field's source borrowed:

```go
//gbc:borrows k v
type Entry struct {
	key []byte //gbc:lifetime k
	val []byte //gbc:lifetime v
}

func NewEntry(key, val []byte) *Entry { return &Entry{key: key, val: val} }

func (e *Entry) Key() []byte { return e.key[:] }

func main() {
	keys := []byte("user")
	vals := []byte("ada")
	e := NewEntry(keys, vals)
	k := e.Key()   // borrows keys only
	vals[0] = 'A'  // allowed: e is no longer used and k does not borrow vals
	fmt.Println(string(k))
}
```

`gbc translate -emit-gbc` prints `type Entry[k, v lifetime] struct {
key view[byte, k]; val view[byte, v] }`, `func NewEntry[k, v
lifetime](key view[byte, k], val view[byte, v]) Entry[k, v]` and
`func (e ref[Entry[k, v]]) Key() view[byte, k]`. With a plain
`//gbc:borrows` the write to `vals` is rejected: the struct's one
lifetime covers both buffers. A method result that is data of fields
with different lifetimes borrows the receiver. Errors: one name only
(`//gbc:borrows k`), a name given twice or not an identifier,
`//gbc:lifetime` on a field of a struct without named lifetimes, on a
field that holds no borrowed data, or with an unknown name, a borrowing
field without `//gbc:lifetime`, and a lifetime named like a parameter
of the constructor.

### Generic declarations

Both directives work on generic declarations (M59,
docs/design/0045-generic-and-map-borrows.md); the lifetimes follow the
type parameters, and callers never name them:

```go
//gbc:borrows
type Iter[T any] struct {
	s []T
	i int
}

func NewIter[T any](s []T) *Iter[T] { return &Iter[T]{s: s} }

func (it *Iter[T]) Next() (*T, bool) {
	if it.i >= len(it.s) {
		return &it.s[0], false
	}
	it.i++
	return &it.s[it.i-1], true
}

//gbc:result borrows(x)
func Larger[T cmp.Ordered](x, y *T) *T {
	if *x >= *y {
		return x
	}
	return x
}

func main() {
	xs := []int{1, 2, 3}
	it := NewIter(xs)
	a, _ := it.Next()
	b, _ := it.Next()
	n, m := 7, 9
	r := Larger(&n, &m)
	m = 20 // r borrows n only
	fmt.Println(*a, *b, *r, m) // 1 2 7 20
}
```

`gbc translate -emit-gbc` prints `type Iter[T any, a lifetime] struct
{ s view[T, a]; i int }`, `func NewIter[T any, a lifetime](s view[T,
a]) Iter[T, a]` and `func Larger[T cmp.Ordered, a lifetime](x ref[T,
a], y ref[T]) ref[T, a]`. A type argument is never a borrow: `Box[Tok]`
with `Tok` a borrowing struct is rejected ("Tok borrows and cannot be
used as a type here"), and a lifetime named like a type parameter is an
error at the directive.

### Keeping a type parameter `any`: `//gbc:any`

Go copies values of a type parameter freely; GBC lets a `T any` stand
for a type with a destructor, which only moves. When generic code
copies `T`, GBC therefore infers the constraint `copyable`, and an
instantiation with a non-copyable type is rejected at the call.
`//gbc:any T` keeps `T` constrained by `any` and reports the copy
where it happens instead:

```go
//gbc:any T
func Fill[T any](xs []T, v T) {
	for i := range xs {
		xs[i] = v
	}
}
```

```
main.go:9:11: error[translate]: cannot translate: v is used after it was moved (at line 9); ...
```

Without the directive `Fill` translates as `func Fill[T copyable](xs
mutview[T], v T)`.

### Destructors: `//gbc:drop`, `//gbc:closer`

```go
type File struct{ name string }

// Drop is GBC's destructor; Go never calls it.
//
//gbc:drop
func (f *File) Drop() { fmt.Println("closing", f.name) }

func work() {
	a := File{"a"}
	b := File{"b"}
	if len(b.name) > 0 {
		return // b, then a, are destroyed here
	}
	fmt.Println(a.name)
}

func main() {
	work()
	fmt.Println("done")
}
```

```
$ gbc run .
closing b
closing a
done
$ go run .
done
```

`//gbc:closer` turns an existing `Close` into the destructor, so a
value the program forgets to close is closed at the end of its scope:

```go
type Conn struct{ name string }

//gbc:closer
func (c *Conn) Close() error {
	fmt.Println("close", c.name)
	return nil
}

func use(name string) {
	c := &Conn{name: name}
	if name == "early" {
		return // GBC closes c here; Go leaks it
	}
	c.Close()
}

func main() {
	use("early")
	use("late")
}
```

```
$ gbc run .
close early
close late
$ go run .
close late
```

### Registries: `//gbc:registry`

A table that importers fill from their `init` functions, as
`crypto.RegisterHash` and `image.RegisterFormat` are, needs no
directive when it has the registry shape: the translator infers it
(`docs/design/0059-package-init-order.md`).

```go
package reg

var formats []string // inferred: //gbc:registry

func Register(name string) { formats = append(formats, name) }

func Count() int { return len(formats) }
```

```go
package png

func init() { reg.Register("png") }
```

GBC proves on the whole program that every registration runs during
package initialization and every read after `main` starts. Reading it
during initialization (say `fmt.Println(reg.Count())` in png's `init`)
or registering from `main` is an error naming the call chain:

```
reg/reg.go:7:27: error[translate]: cannot translate: registry formats is read by reg.Count, which may run during package initialization (before every registration is done): an init function of package example.com/m/png calls reg.Count; read it only after main starts (docs/design/0059-package-init-order.md)
main.go:12:2: error[translate]: cannot translate: registration function reg.Register writes registry formats, but it may run after main starts: main calls reg.Register; call it only during package initialization (docs/design/0059-package-init-order.md)
```

Write `//gbc:registry` above the variable to pin it (an exported
registry, or to get an error naming the write that breaks the shape).

### `//gbc:unsupported`

```go
// Describe uses reflect, which GBC does not have.
//
//gbc:unsupported "uses reflect"
func Describe(v any) string { return reflect.TypeOf(v).String() }
```

The package compiles; a call that can be reached is an error with its
call chain:

```
main.go:28:14: error[translate]: call of Describe, which is //gbc:unsupported: "uses reflect" (main → Describe)
```

## Errors that a directive fixes

When the translator needs a directive, the error says which and where.
For this `main.go`:

```go
func main() {
	a := []int{1, 2, 3}
	b := a
	b[0] = 9
	fmt.Println(a, b)
}
```

```
$ gbc run .
main.go:9:2: error[translate]: cannot translate: a is used after it was moved (at line 7); Go slices share their elements, GBC slices have one owner (add //gbc:clone above line 7 to copy here, which changes behavior if a copy is modified)
$ gbc translate .
directives needed (1):
  main.go:7: //gbc:clone
	for main.go:9: a is used after it was moved (at line 7); Go slices share their elements, GBC slices have one owner (add //gbc:clone above line 7 to copy here, which changes behavior if a copy is modified)

GBC decisions:
  main.go:5: func main()

1 directive(s) needed, 0 other error(s)
$ gbc translate -w .
gbc translate: wrote main.go
GBC decisions:
  main.go:5: func main()

ok: translates with no directives needed
```

`-w` wrote the `//gbc:clone` line above `b := a`. The program then
prints `[1 2 3] [9 2 3]` where Go prints `[9 2 3] [9 2 3]` (the
`//gbc:clone` example above): whether a directive's difference is
acceptable is yours to decide, so read what `-w` inserts.

The suggestion names the line (`above line N`), another file
(`above node.go:N`) or a type (`above type Node (line 4)`). A rejection
no directive fixes gets no suggestion. GBC never applies a directive by
itself.

## Tools

| Command | What it does |
|---|---|
| `gbc translate PATH` | Reports which directives the package needs, stale ones, what cannot be translated, warnings and the decisions GBC made. |
| `gbc translate -w PATH` | Inserts the needed directives into the Go files (only `//gbc:` and `//` lines change), repeating until none is missing; a second run changes nothing. Placeholders (`//gbc:guards FIELD...`) are left to you. |
| `gbc translate -pin PATH` | As `-w`, and pins the inferred modes of exported functions and methods outside `main` (`//gbc:recv`, `//gbc:param`), so API modes stop following bodies. |
| `gbc translate -hints PATH` | Writes the directives that packages of other modules need into the main module's `gbc.hints` (their files are read-only). |
| `gbc translate -emit-gbc PATH` | Prints the GBC translation (the old output). |
| `gbc build\|run\|check -explain` | Adds the inferred GBC to each error, and lists every class-2 directive site as `note[divergence]`. |
| `-strict` | A stale directive (one whose removal changes nothing) is an error, not a warning. Pins of exported API are never stale. |
| `gbc vet` | Checks `//go:build gbc` / `!gbc` twin files declare the same API, and that the types marked `//gbc:shared arc` can be shared through arc handles (M80). |

## Dependencies: `gbc.hints`

Packages of other modules cannot be edited, so their directives go in
`gbc.hints` next to `go.mod`, one section per package and module
version (`docs/design/0040-go-source-mode.md`, "Hints file format"):

```
example.com/counter@v0.1.0
	type Counter   //gbc:shared
```

Targets are `func F`, `func (T).M`, `func (*T).M`, `type T`, `field
T.f` and `method I.M`; statement directives cannot be hints. A section
for a version the build no longer uses is reported stale and not
applied.

## Escape hatches

* `//gbc:unsupported` for a function GBC should not compile.
* A `//go:build gbc` file written in GBC syntax, beside a `//go:build
  !gbc` Go twin, for what no directive expresses. A function or method
  declared in both must have the signature its Go twin lowers to (a
  mismatch is an error at the Go declaration, showing both), and `gbc
  vet` checks that the pair declares the same exported API. The dialect
  and its uses: README.md, "GBC syntax: the escape-hatch dialect"; its
  constructs, their Go equivalents and complete examples:
  [gbc-syntax.md](gbc-syntax.md).
  GBC syntax outside a gbc-tagged file still compiles, with a
  deprecation warning (`warning[gbc-syntax]`, silenced by
  `-gbc-syntax`).
* `-clone` and `-rc` still apply to the whole program and warn at each
  site; the directives are their per-site forms.

Limits: `docs/limitations.md` ("Go source mode" and the directive
entries).
