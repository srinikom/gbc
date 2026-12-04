# GBC compared with Go

GBC uses Go's syntax, packages, interfaces, `defer`, goroutines and
channels, but it doesn't share Go's memory model. Go has a tracing
garbage collector, so any number of variables may point at the same
memory and the runtime frees it when nothing refers to it any more. GBC
has no garbage collector. Every value has exactly one owner, the
compiler checks every borrow, and values are freed at a point the
compiler decides. Almost every difference below comes from that.

**GBC is not a drop-in Go compiler.** Most real Go programs need
changes, and `gbc translate` (`0016-translator.md`) makes many of them
mechanically. Every compiler error and output shown in this document
comes from running the example through `gbc` at commit `388ec5d`.

Related documents: `0001-ownership-model.md` (the core rules),
`gbc_vs_rust.md` (the comparison with Rust).

## At a glance

| Area | Go | GBC |
|---|---|---|
| Memory management | tracing GC | ownership and deterministic destruction; no GC in compiled programs |
| `b := a` for a slice, map, string, pointer or channel | copies the header; both names share the data | **moves**: `a` can't be used afterwards |
| Copyable types | every type | scalars, `ref[T]`, and arrays/structs made only of those |
| `*T` | shared, garbage-collected pointer | **owning** box; `&x` is a borrow written `ref[T]` |
| Pointer receivers | `func (s *T) M()` | `func (s mut[T]) M()` or `func (s ref[T]) M()` |
| Sub-slices `s[a:b]` | alias the backing array | **borrow** it (`view[T]`); the borrow checker stops `s` changing meanwhile |
| Substrings `s[a:b]` | share bytes | copy |
| Maps | reference type, random iteration order | owned value, **insertion-order** iteration, entries can be borrowed |
| Interfaces | hold any value | an owned interface holds a heap box (`&T{}`); assertions borrow |
| Closures | capture by reference, live as long as needed | `func` **borrows** its captures; `&func` **owns** them (`*func` type) |
| Cleanup | finalizers, `Close()` by hand | `Drop` methods, run on every exit path |
| `defer` | anywhere, including loops | anywhere; a deferred call keeps its arguments' borrows until function exit |
| `go f(x)` | `x` is shared with the goroutine | `x` **moves** to the goroutine and must hold no borrow |
| Channels | copied freely | owned handles; `clone(ch)` makes another handle |
| `context.Context`, timers | copied freely; a stopped or unreferenced timer is collected | a context is a cloneable interface of handles: assignment moves, `clone(ctx)` adds a handle; `*time.Timer`/`*time.Ticker` are owned and stop when destroyed; `ctx.Value` returns a borrow |
| `sync.Mutex` | sits next to the data | `mutex[T]` **owns** the data; `Lock()` returns a guard |
| Package-level variables | mutable | read-only after initialization (use atomics or `mutex[T]`) |
| Data races | detected at run time (`-race`), if at all | rejected at compile time in safe code |
| Generics | type parameters, dictionaries | type parameters, monomorphized; an unconstrained `T` may own resources (no implicit copies); type arguments must be owned types (`0023-generics.md`) |
| Variadics, embedding, named results, labels/`goto` | yes | yes (`...T` is a borrowed view; `0018`–`0021`) |
| `unsafe`, `reflect`, cgo, finalizers | yes | no (rejected) |
| Standard library | complete | a subset (`fmt`, `strings`, `strconv`, `sort`, `slices`, `maps`, `iter`, `errors`, `os`, `io`, `bufio`, `time`, `context`, `sync`, `sync/atomic`, `math`, `unicode`, `unicode/utf8`, `runtime`, `cmp`) |
| Goroutine scheduling | preemptive, growable stacks | cooperative, fixed-size stacks (256 KiB by default) |
| Backend | Go's own compiler and linker | generated C, compiled by gcc or clang |

## 1. Values move

In Go, assigning a slice, map, string, pointer or channel copies a small
header, and both variables then share the same data. In GBC, assignment,
`:=`, passing an argument, returning and storing in a composite literal
**move** any value that isn't a Copy type. The source variable is
uninitialized afterwards, and using it again is a compile error.

```go
a := []int{1, 2, 3}
b := a
b[0] = 9
fmt.Println(a, b)
```

Go prints `[9 2 3] [9 2 3]`, since both slices share one array. GBC
rejects the program:

```
b.go:9:2: error[move]: use of moved value: a
	b.go:7:7: note: value moved here
```

The same applies to strings, even though Go strings are immutable:

```go
s := "hello"
t := s
fmt.Println(s, t) // error[move]: use of moved value: s
```

Pick one of these fixes:

| You want | Write |
|---|---|
| two independent values | `t := clone(s)` (an explicit deep copy) |
| to read the value somewhere else | `t := &s` (a shared borrow, type `ref[string]`) |
| to change it somewhere else | `t := mut(s)` (an exclusive borrow, type `mut[string]`) |
| to take it out and leave the zero value | `t := take(s)` |
| to exchange two places | `a, b = b, a` or `xs[i], xs[j] = xs[j], xs[i]`: the swap idiom works for every type, nothing moves out (M29, `0030-generic-stdlib.md`) |

**Copy types** behave as in Go: booleans, integers, floats, `byte`,
`rune`, `ref[T]`, and arrays and structs built only from them (provided
they have no `Drop` method). Arrays are values in both languages:

```go
a := [3]int{1, 2, 3}
b := a
b[0] = 9
fmt.Println(a, b) // [1 2 3] [9 2 3], same as Go
```

A struct holding a string or a slice is not Copy, so assigning it moves
it. A small representation doesn't make a value copyable.

## 2. Pointers own; `&x` borrows

A Go `*T` can point anywhere: at a local, at a heap object, or into a
struct. In GBC:

* `*T` is an **owning box**: `&T{...}` and `new(T)` allocate one, and it
  is freed with its owner. Copying it moves ownership, so two `*T` never
  point at the same box.
* `&x` on a variable is a **shared borrow**, type `ref[T]`, and doesn't
  allocate. `mut(x)` is an exclusive borrow, `mut[T]`.

```go
a := &Node{v: 1}
b := a
fmt.Println(a.v, b.v) // error[move]: use of moved value: a
```

A borrow is checked against its owner. Go would quietly move `x` to the
heap here (escape analysis); GBC rejects it:

```go
func bad() ref[int] { x := 1; return &x } // error[lifetime]
```

Borrows end where they are last used (non-lexical lifetimes), so this is
fine:

```go
x := 1
p := &x
fmt.Println(*p)
x = 2 // ok: p is no longer used
```

### Methods

Pointer receivers are rejected, because a `*T` receiver would take
ownership of a box:

```go
func (s *Sq) Grow() { s.S++ }
// error[type]: pointer receiver *Sq would take ownership of a box;
//   use mut[Sq] for a mutating method or ref[Sq] for a read-only one
```

Write `func (s mut[Sq]) Grow()` instead. Calls borrow the receiver
automatically, as in Go: `s.Grow()` works when `s` is a `Sq`.

### Linked structures

A recursive structure owns its children. Go code that rewires pointers
uses `take` (move the value out and leave `nil` behind) instead:

```go
type List struct{ head *Node }
type Node struct {
	v    int
	next *Node
}

func (l mut[List]) Push(v int) { l.head = &Node{v: v, next: take(l.head)} }

func main() {
	var l List
	for i := 0; i < 3; i++ {
		l.Push(i)
	}
	for n := &l.head; *n != nil; n = &(*n).next {
		fmt.Println((*n).v) // 2 1 0
	}
} // every node is freed here
```

Graphs, doubly linked lists and parent pointers can't be written with
single owners. They need explicit shared ownership: `rc`, `weak`, `cell`
and `arc` (`0012-shared-ownership.md`), the equivalents of Rust's `Rc`,
`Weak`, `RefCell` and `Arc`. GBC never adds reference counting on its
own.

## 3. Aliasing is checked

GBC enforces Rust's rule: any number of shared borrows, **or** one
exclusive borrow, at any program point. Go programs break this rule in
everyday code, and in Go that is either fine or a bug that shows up
later.

### Appending while ranging

```go
xs := []int{1, 2, 3}
for i, v := range xs {
	if v == 2 {
		xs = append(xs, i)
	}
}
```

Go accepts this: the loop runs over the original length, and `append`
may reallocate behind its back. GBC rejects it:

```
i.go:9:4: error[borrow]: cannot assign to xs because it is borrowed
	i.go:7:20: note: xs is borrowed here
	i.go:7:9: note: borrow later used here
```

`for i, v := range s` borrows `s` for the whole loop. `for i := range s`
doesn't, so an index loop can modify `s`.

### Sub-slices are borrows

In Go, `s[1:3]` shares `s`'s array, and an `append` to `s` may or may not
break the sharing. In GBC, a sub-slice is a **view** that borrows `s`
(`0003-slice-views.md`):

```go
func sum(v view[int]) int { t := 0; for _, x := range v { t += x }; return t }

s := []int{1, 2, 3, 4}
fmt.Println(sum(s[1:3]))  // shared view: 5
m := mut(s[2:])           // exclusive view
m[0] = 9
part := clone(s[:2])      // an owned copy
v := s[1:]
s = append(s, 5)          // error[borrow]: cannot assign to s because it is borrowed
fmt.Println(v)
```

There is no three-index slice (`s[a:b:c]`), and `cap` of a view isn't
supported. `split(mut(xs[:]), k)` gives two disjoint mutable halves
(`0008-lifetimes.md`).

### Substrings copy

`s[:5]` on a string allocates a new string, where Go shares the bytes.
The behavior is the same, but taking substrings in a loop costs more.
Indexing and `len` work as in Go:

```go
s := "hello, world"
h := s[:5]
fmt.Println(h, s, s[0], len(s)) // hello hello, world 104 12
```

### References can't be stored freely

`ref`, `mut`, views and borrowing closures can be locals, parameters and
results. They can't be slice elements, map values or box contents:

```go
fs := []func(){}
// error[unsupported]: reference types (ref/mut/view/mutview/func) and borrowing
//   structs cannot be stored in a slice or array; references may only be locals,
//   parameters, results, or fields of structs with lifetime parameters
```

Store owning closures instead (`[]*func()`). A struct can hold borrows
only if it declares a lifetime parameter (`0008-lifetimes.md`):

```go
type Tokenizer[a lifetime] struct {
	src view[byte, a]
	pos int
}
```

Go has nothing like lifetime parameters. They are GBC's only addition to
the type syntax besides `ref`, `mut`, `view`, `mutview`, `mutex`,
`rwmutex`, `rc`, `weak`, `cell` and `arc`.

## 4. Maps

`map[K]V` is an **owned** value: one owner, moved on assignment, freed
with its entries (`0007-maps.md`).

```go
m := map[string]int{"b": 2, "a": 1, "c": 3}
for k, v := range m {
	fmt.Println(*k, v) // b 2, a 1, c 3: insertion order, every run
}
fmt.Println(m)         // map[a:1 b:2 c:3]: sorted keys, as in Go
```

* **Iteration follows insertion order.** Go randomizes it on purpose.
  Programs that depend on Go's order were already wrong. Programs that
  assume a particular order now get a stable one.
* In `range`, the key is a borrow (`ref[string]`), so it is written
  `*k`. The value is copied when it is a Copy type, and borrowed when it
  isn't.
* **Entries can be borrowed**, which Go forbids: `r := &m["go"]`,
  `mut(m[k])`. The map can't change while such a borrow is live, so the
  borrow can't dangle when the table grows.
* `v := m[k]` is rejected when `V` isn't Copy, because it would move the
  value out of the map. Use `&m[k]` or `clone(m[k])`.
* Keys must be hashable values: no boxes, interfaces or pointers.
* Nil maps act as in Go. Reads return zero values, and writes panic:

```go
var m map[string]int
fmt.Println(m == nil, len(m)) // true 0
m["a"] = 1                    // panic: assignment to entry in nil map
```

## 5. Interfaces

Go stores any value in an interface. GBC needs to know who owns it
(`0005-interfaces.md`):

```go
var sh Shape = Sq{2}
// error[type]: cannot use Sq{...} (type Sq) as Shape value in variable
//   declaration: interface values own a heap value; use &Sq{...} or a box *Sq
```

* An owned interface value holds a heap box: `var sh Shape = &Sq{2}`.
* `var r ref[Shape] = &c` borrows an existing value without allocating.
* Methods that mutate the receiver are marked in the interface:
  `Scale(mut, f float64)`.
* Type assertions **borrow**: `k, ok := x.(Circle)` gives a
  `ref[Circle]`, and `x.(T)` means the same as `x.(*T)`.
* Interfaces compare only with `nil`, except that `error` values compare
  with each other (by identity). Other interface equality and interface
  map keys aren't supported; type-set interfaces are constraints (below).
* `error`, `errors.New`, `fmt.Errorf` and `err != nil` work as in Go;
  `errors.Is` works through `Unwrap` chains; `fmt.Errorf` wraps one
  error with `%w` (the operand moves in; M27); `Unwrap` is
  `Unwrap() ref[error]` and `errors.Unwrap` returns a borrow (`*r ==
  nil` tests it); `errors.As[T](&err)` returns `(ref[T], bool)`
  instead of filling a target; multiple `%w` and `errors.Join` don't
  work.

### Generics

Type parameters, constraints (`any`, `comparable`, `~int | ~float64`,
method sets) and inference work as in Go (`0023-generics.md`). Each
instance is compiled separately (no dictionaries). The difference is
ownership: a generic body is checked once, for *every* type argument its
constraint admits, and an unconstrained `T` may own resources — so it
cannot be copied:

```go
func First[T any](xs []T) T {
	return xs[0] // error[move]: cannot move out of element xs[_] of a slice or array (type parameter T may stand for a type with a destructor, ...)
}

func FirstRef[T any](xs view[T]) ref[T] { return &xs[0] } // borrow instead
func Sum[T ~int | ~float64](xs []T) T { ... }            // numbers copy: as in Go
func Pair2[T copyable](x T) (T, T) { return x, x }       // copyable: GBC's constraint for Copy types
```

Constraints may refer to type parameters as in Go (`[S ~[]E, E
cmp.Ordered]`, `[T Lesser[T]]`, with core-type inference), and generic
code can borrow by declaring lifetimes after its type parameters
(`0026-borrowing-generics.md`):

```go
type Iter[T any, a lifetime] struct{ s view[T, a]; i int }
func (it mut[Iter[T, a]]) Next() (ref[T, a], bool) { … }
func Max[S ~[]E, E cmp.Ordered](s ref[S]) E { … }  // Max(&xs) infers S = []int, E = int
```

Generic functions are function values as in Go
(`0029-generic-function-values.md`): `f := Show[int]`, and `Show` alone
where a function type fixes the type arguments (`apply(xs, Show)`,
`Map(xs, Show)`). The instance's signature is GBC's: an instance of
`func Show[T any](x ref[T]) string` is a `func(ref[int]) string`, not a
`func(int) string`. A generic function with lifetime parameters cannot be
a value.

`comparable` and `cmp.Ordered` include `string`, which GBC strings own,
so code over them must not copy `T` either. Type arguments must be owned
types (`Stack[ref[int]]` is rejected).

## 6. Closures

Go closures capture variables by reference and stay alive as long as
anything uses them. GBC has two kinds (`0004-closures.md`):

```go
total := 0
add := func(x int) { total += x } // borrowing closure: borrows total
add(2)
fmt.Println(total)                // ok: add is no longer used

func counter() *func() int {      // owning closure: type *func
	n := 0
	return &func() int { n++; return n } // n moves into the closure
}
```

* A plain `func` literal **borrows** what it captures, so it can't
  outlive those variables or be stored in a slice, map or field.
* An `&func` literal **owns** its environment. Captures are moved or
  copied in, so the enclosing function doesn't see later updates (Go
  would).
* A closure that only reads its captures can be called while other
  closures hold it, and `wg.Go` goroutines can share it when its captures
  are thread-safe (`0032-shared-closures.md`). A closure that writes a
  capture is exclusive: one holder at a time.
* Recursive closures work as in Go when the variable is declared first
  and assigned once (`var fib func(int) int; fib = func(n int) int { ...
  fib(n-1) ... }`). The variable can't be reassigned, and the closure
  can't pass itself on as a value.
* A closure may return a reference; the result borrows from the closure
  and its arguments (`0008-lifetimes.md`).
* `fmt`'s print functions are values too (`p := fmt.Println`). Calls
  through them borrow the arguments, and the output is the same as a
  direct call's.

### Iterators

Range over functions works as in Go (`0034-iterators.md`): `iter.Seq[V]`
and `iter.Seq2[K, V]` are the same function types, every exit from the
loop body (`break`, `continue`, `return`, labels, `goto`, `panic`,
`defer`) behaves as in Go, and calling `yield` after it returned false
panics with Go's message. Differences:

* An iterator over a collection's elements may lend them: `iter.Seq[ref[T]]`
  is allowed. The library's `slices.All(&s)`/`Values`/`Backward` and
  `maps.Values(&m)`/`All` lend elements that aren't Copy and yield the
  others as values; map keys are copied. `slices.Collect` and `Sorted`
  of lent strings clone them.
* While the loop runs, the iterator borrows its collection, so the body
  can't change it (Go's behavior there is up to the iterator).
* A function returning an iterator literal copies the literal's Copy
  and reference captures into a heap environment the iterator frees.

## 7. Deterministic cleanup

Go frees memory at some later point, and resources such as files are
closed with explicit `Close()` calls, usually via `defer`. GBC destroys
every owned value when its owner goes out of scope, on **every** exit
path: end of block, `return`, `break`, `continue` and panics. A type can
have a destructor:

```go
type File struct{ name string }

func (f mut[File]) Drop() { fmt.Println("closing", f.name) }

func work() {
	a := File{"a"}
	b := File{"b"}
	if len(b.name) > 0 {
		return // b, then a, are destroyed here
	}
	fmt.Println(a.name)
}
```

```
closing b
closing a
done
```

* Destruction runs in reverse declaration order. Struct fields are
  destroyed after the struct's `Drop`.
* `os.File` closes itself when its owner is destroyed. `-leakcheck`
  builds report any memory or file descriptor left over at exit.
* Calling `Drop` yourself is rejected. A type with `Drop` can't be
  partially moved out of, and `var x T` leaves it uninitialized instead
  of zeroed.

### `defer`

* Deferred calls run at function exit in LIFO order, **before** locals
  are destroyed, as in Go. Arguments are evaluated (moved or borrowed)
  at the `defer` statement.
* `defer` inside a loop records each call in a per-call list, drained in
  LIFO order at exit (`0022-defer-loops.md`). Every recorded call keeps
  its arguments' borrows until it runs, so a loop cannot defer a call
  that borrows a variable declared in its body, and a deferred function
  literal cannot use the loop's per-iteration variables (pass them as
  arguments):

```
n.go:10:3: error[init]: deferred function literal uses i, which may be
  uninitialized or already destroyed when the deferred call runs at function
  exit; pass it as an argument instead: defer func(i int) { ... }(i)
```

### Panics

Panics unwind as in Go: each frame runs its deferred calls and then
destroys its locals, and `recover()` in a deferred function literal stops
the panic (`0009-panics.md`). Runtime errors print Go's messages:

```
panic: runtime error: invalid memory address or nil pointer dereference
```

Differences from Go:

* `-panic=abort` builds exit immediately with status 2. No deferred
  calls or destructors run.
* A panic that escapes a `Drop` method always aborts.
* `recover` is rejected in a function whose result types have no zero
  value.

## 8. Goroutines, channels and shared state

Go lets goroutines share anything and leaves data races to `go test
-race`. GBC uses Rust's `Send`/`Sync` approach to rule them out at
compile time (`0010-concurrency.md`, `0011-sync.md`). The compiler
infers these properties from types; you never declare them.

### `go` moves its arguments

```go
ch := make(chan int)
go func() { ch <- 1 }()
fmt.Println(<-ch)
```

```
u.go:8:14: error[move]: use of moved value: ch
	u.go:7:5: note: value moved here
```

A function literal in a `go` statement **owns** its captures, so `ch`
moves into the goroutine. Channels are owned handles, and a second handle
is made explicitly:

```go
ch := make(chan int)
go func(c chan int) { c <- 1 }(clone(ch))
fmt.Println(<-ch) // 1
```

The channel is freed when its last handle is destroyed. This explicit
handle count is how GBC avoids hidden reference counting. Anything sent
on a channel or passed to `go` must hold no borrows, because the
goroutine may outlive them.

### Scoped goroutines may borrow

`sync.WaitGroup.Go` (Go 1.25) bounds the goroutine's life by
`wg.Wait()`, so GBC lets its closure borrow:

```go
var wg sync.WaitGroup
for w := 0; w < 4; w++ {
	wg.Go(func() { results <- partial(xs[:], w) }) // borrows xs and results
}
xs[0] = 1 // error[borrow]: cannot assign to xs[_] because it is borrowed
          //   (by a goroutine started with wg.Go, until wg.Wait())
wg.Wait()
```

The Go pattern `wg.Add(1); go func() { defer wg.Done(); ... }()` is
rejected (`wg.Add is not supported`). `gbc translate` rewrites it to
`wg.Go`.

### Locks own their data

`sync.Mutex` on its own is rejected. A `mutex[T]` holds the data, and
`Lock()` returns a guard that unlocks when it is destroyed:

```go
hits := mutex(map[string]int{})
g := hits.Lock()   // used like a mut[map[string]int]
g["home"]++
g.Unlock()         // or let g go out of scope
```

`rwmutex[T]`, the typed atomics (`atomic.Int64` and so on) and
`arc[T]` (shared ownership across goroutines) complete the set.
`sync.Once`, `sync.Cond`, `sync.Map`, `sync.Pool`, `TryLock` and atomic
pointers aren't provided.

### Package-level variables are read-only

```go
var counter int

func main() { counter++ }
// error[mutability]: cannot assign to counter: package-level variables are
//   read-only after initialization; use an atomic, mutex[T] or rwmutex[T]
//   for shared mutable state
```

Every goroutine can reach a global, so mutating one would be a data race.
Use `var counter atomic.Int64` or `var registry mutex[map[string]int]`.
Initialization order (dependencies first, then `init()`) follows Go.
Globals are destroyed in reverse order after `main` returns.

### Scheduling

Goroutines run on GBC's own M:N scheduler over `GBC_MAXPROCS` worker
threads (`0017-scheduler.md`). It differs from Go's scheduler in these
ways:

| | Go | GBC |
|---|---|---|
| Preemption | yes (asynchronous since Go 1.14) | **no**: a goroutine runs until it blocks, sleeps or calls `runtime.Gosched()` |
| Stacks | start small, grow | fixed size: 256 KiB by default, set with `-stack` or `GBC_STACK`; overflow is a fatal error |
| Live goroutines | millions | about 32,000 (each stack uses two memory mappings, and Linux's default `vm.max_map_count` is 65530) |
| Platforms | everywhere | x86-64 Linux; elsewhere one OS thread per goroutine (`-sched=threads`) |
| `runtime.GOMAXPROCS(n)` | changes the worker count | only `GOMAXPROCS(0)`; the count is fixed at start-up |
| Deadlock detection | `fatal error: all goroutines are asleep - deadlock!` | the same message and exit status 2 |

Because scheduling is cooperative, a goroutine that never blocks keeps
its worker thread. This program prints `1` with the default worker count
but hangs with `GBC_MAXPROCS=1`, while Go prints `1` either way:

```go
go func(c chan int) { time.Sleep(10 * time.Millisecond); c <- 1 }(clone(ch))
go func() { for {} }()
fmt.Println(<-ch)
```

## 9. Language features GBC doesn't accept

Each of these is rejected with a diagnostic, not miscompiled:

| Feature | Diagnostic (abridged) | Workaround |
|---|---|---|
| `ref`/`view` type arguments | `type arguments must be owned types` | take `ref[T]`/`view[T]` parameters, or declare lifetimes after the type parameters (`Iter[T any, a lifetime]`, 0026) |
| A generic function value whose parameters GBC borrows (`func Show[T any](x ref[T])` as a `func(int) string`) | `cannot use generic function Show as func(int) string value (Show's parameter is ref[T])` | give the target the instance's signature (`func(ref[int]) string`), or wrap the call in a function literal |
| Generic methods; generic functions with lifetime parameters as values | rejected | a function literal wrapping the call |
| Copying a value of an unconstrained type parameter | `cannot move out of ... (type parameter T may stand for a type with a destructor ...)` | constrain `T` (`copyable`, a numeric type set) or borrow |
| `==` on structs | `operator == not defined on P{...}` | compare fields |
| Interface `==`, interface map keys, interfaces in type sets | rejected | type switches, concrete keys |
| Method expressions `T.M` | rejected | method values (`x.M`) or literals |
| `unsafe`, `reflect`, cgo, `runtime.SetFinalizer` | rejected | none: GBC only trusts its own C runtime |
| Third-party modules (`require` in `go.mod`), dot and blank imports | rejected | the module's own packages only |

## 10. Standard library

GBC ships its own GC-free standard library (`0014-stdlib.md`,
`0015-stdlib-io.md`). It is differentially tested against Go, so outputs
match, but it is a subset, and signatures say what is borrowed:

```go
// Go
k, v, ok := strings.Cut(line, "=")
n, err := strconv.Atoi(v)
sort.Slice(people, func(i, j int) bool { return people[i].Age < people[j].Age })

// GBC
k, v, ok := strings.Cut(&line, &"=")   // strings that are only read are ref[string]
n, err := strconv.Atoi(&v)
sort.Slice(mut(people), func(a, b ref[Person]) bool { return a.Age < b.Age })
```

* Results are always owned copies; there are no zero-copy substrings.
* Comparators receive borrows of elements instead of indices.
* `sort.Interface`'s `Swap` changes the collection, so it is a `mut`
  method: `func (s mut[byAge]) Swap(i, j int)`, called as
  `sort.Sort(mut(people))`; `Len` and `Less` take `ref` receivers.
* `bufio.NewScanner(&f)` borrows the file, so the file must outlive the
  scanner.
* Missing pieces include: `net`, `http`, `encoding/*`, `regexp`,
  `os/exec`, directories and `os.Stat`, `io.Copy`, `time` formatting and
  timers, `strings.Builder` wrapped by other writers, and
  `strconv.Append*`.
* `fmt` follows Go's formatting, including sorted map keys, `%v` floats
  such as `1e+21`, flags, `*` widths and precisions, `%T` and `%#v`
  (`0024-go-compat-gaps.md`). `%T` of GBC-only types prints their GBC
  spelling (`ref[main.P]`, `view[int]`); `%#v` prints nested boxes as
  `&main.P{...}` where Go prints an address. `%p` is not supported.

## 11. Porting Go code: `gbc translate`

`gbc translate` works out how each function uses its parameters and
rewrites ordinary Go into GBC (`0016-translator.md`). For this Go
program:

```go
type Stack struct{ items []string }

func (s *Stack) Push(v string) { s.items = append(s.items, v) }
func (s *Stack) Len() int      { return len(s.items) }

func shout(name string) string { return strings.ToUpper(name) + "!" }

func total(xs []int) int { ... }

func main() {
	var st Stack
	user := "ada"
	st.Push(shout(user))
	st.Push(user)
	...
	var mu sync.Mutex
	sum := 0
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(lo int) {
			defer wg.Done()
			s := total(nums[lo*2 : lo*2+2])
			mu.Lock()
			sum += s
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	fmt.Println(sum)
}
```

it produces this (unchanged lines omitted). The output compiles, and it
prints the same `2 [ADA! ada]` and `10` as Go:

```go
func (s mut[Stack]) Push(v ref[string]) { s.items = append(s.items, clone(*v)) }
func (s ref[Stack]) Len() int           { return len(s.items) }

func shout(name ref[string]) string { return strings.ToUpper(name) + "!" }

func total(xs view[int]) int { ... }

func main() {
	var st Stack
	user := "ada"
	_t1 := shout(&user)
	st.Push(&_t1)
	st.Push(&user)
	...
	sum := mutex(0)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Go(func() {
			lo := i
			s := total(nums[lo*2 : lo*2+2])
			_g := sum.Lock()
			(*_g) += s
			_g.Unlock()
		})
	}
	wg.Wait()
	_g2 := sum.Lock()
	fmt.Println((*_g2))
	_g2.Unlock()
}
```

When a program keeps two live owners of the same slice, map or pointer,
the translator stops and reports it at the Go source position: GBC can't
express that without a decision. `-clone` resolves it by copying (each
copy is reported), and, for pointers, `-rc` by sharing through
`rc[cell[T]]`, which panics at run time if the borrows overlap.

Pointers and sub-slices into storage owned elsewhere become borrows
(0025): a struct whose slice or pointer fields only hold `x[a:b]` or
`&x` becomes a borrowing struct (`type Tokenizer[a lifetime] struct{ src
view[byte, a] }`), a function returning `&xs[i]` or `xs[1:]` returns
`mut[int]` / `view[int]`, and a search function returning `&xs[i]` or
`nil` returns `(int, bool)`, its callers indexing the slice
(`if i, ok := find(xs[:], v); ok { xs[i] = 0 }`). Shapes GBC cannot
express (a borrowing struct compared with nil or stored in a slice, a
nil-able pointer field) are reported with their reason.

A program split into packages translates as a whole: `gbc translate -o
out/ .` on a `go.mod` module translates `main` and every local package
it imports, and writes the module tree (0031). The packages are analysed
together, so a rewrite caused in one package lands where the type or
method is declared: if `main` keeps two pointers to one `*shop.Item`,
`-rc` turns `Item` into `rc[cell[Item]]` inside `shop`, and an interface
method of `shop` becomes `mut` when `main` implements it with a mutating
method. A library package can also be translated on its own
(`gbc translate -o out/ ./shop`; `gbc check` checks a library without a
`main`). Third-party modules are not supported.

### Compiling Go source directly (M47)

`gbc check`, `build` and `run` also take Go packages as they are
(`0040-go-source-mode.md`). gbc detects the language, runs the
translator in memory and compiles its output, so the Go files stay
untouched and keep building with `go`. Errors name Go lines
(`error[translate]: cannot translate: a is used after it was moved (at
line 5)`), and so do debuggers and sanitizers (`#line`, `-g`). Code
the inference cannot express goes in a `//go:build gbc` file written in
GBC, with a `//go:build !gbc` Go twin that declares the same modes.
A package in Go syntax
that Go's type checker rejects is still read as GBC (GBC's library
signatures such as `strconv.Atoi(&s)`), until M53 retires GBC input.

### `//gbc:` directives (M48)

Where the inference cannot decide, a comment does (`docs/directives.md`):
`//gbc:clone` copies at one statement where Go shares, `//gbc:shared`
makes one type's pointers `rc[cell[T]]`, `//gbc:weak` marks a back
pointer, `//gbc:guards` names what a mutex protects, `//gbc:param` pins
an exported signature, and so on. They are the per-site forms of
`-clone` and `-rc`. Errors name the directive that would fix them and
where; `gbc translate -w` inserts them. Go ignores the comments, so the
package still builds with `go`.

A GBC build behaves as the Go build does except: within Go's own
freedom (map order, scheduling, addresses); where a directive says so
(class 2: `clone`, `take`, `shared`, `weak`, a second `Close` of a
`//gbc:closer` type; `-explain` lists each site); and GBC's documented
limits (fixed stacks, no preemption). Anything else is rejected.

## 12. Runtime, tooling and performance

| | Go | GBC |
|---|---|---|
| Build | `go build` | `gbc build`/`gbc run`: GBC → one C file → gcc/clang, linked against a small C runtime on libc |
| Garbage collector | yes | none; the test suite checks that binaries contain no GC symbols |
| Memory checks | `-race`, `-asan`, `-msan` | `-leakcheck` (allocation and file-descriptor counters), `-tsan`; ASan/UBSan in the test suite |
| Separate compilation | per package | whole program in one C file |
| Platforms | many | Linux (user-space scheduler on x86-64 only) |

Run times on 8 CPUs, from `docs/performance.md` (lower is better; GBC binaries
run with leak checking on):

| Benchmark | GBC (s) | Go (s) | Note |
|---|---|---|---|
| binarytrees | 1.99 | 4.18 | no GC: each tree is freed when its owner is destroyed |
| fib | 0.04 | 0.05 | |
| sieve | 0.12 | 0.11 | |
| mergesort | 0.49 | 0.52 | views instead of sub-slices |
| maps | 0.41 | 0.56 | uses more memory than Go (58 MB vs 32 MB) |
| tokenize | 0.36 | 0.47 | borrowing iterator; 34 MB vs 109 MB |
| textproc | 0.18 | 0.12 | every substring is a copy |
| pingpong (channels) | 0.05 | 0.14 | user-space scheduler |
| workerpool | 0.07 | 0.09 | a lock per channel (M30; 0.14 s before) |
| spawn (1M goroutines) | 0.50–0.60 | 0.77–1.0 | per-worker run queues (M25; 1.2–1.45 s before) |
| fanin (16 senders, one channel) | 0.22 | 0.23 | per-channel lock with backoff (M30; 0.48 s before) |

Benchmarks only measure performance; they don't show memory safety.

## 13. Porting checklist

1. Replace `*T` receivers with `mut[T]` or `ref[T]`.
2. Give each slice, map, string and channel one owner. Where Go code
   relies on two names sharing data, pass `&x`/`mut(x)`, use `clone(x)`,
   or restructure.
3. Pass sub-slices as `view[T]`/`mutview[T]` parameters, and don't grow
   a slice while a view of it is in use.
4. Box structs and other non-basic values stored in interfaces
   (`&T{...}`); booleans, numbers and strings box implicitly. Mark
   mutating interface methods with `mut`.
5. A variadic parameter `...T` is a borrowed view: a function that keeps
   its arguments must `clone` them or take a `[]T` instead, and one that
   changes them takes a `mutview[T]` (`f(mut(s[:]))`). `f(g())`,
   embedded basic types (`struct{ int }`) and Go's `fmt` verbs work as
   in Go.
6. Pass channel handles to goroutines with `clone(ch)`. Use `wg.Go` for
   goroutines that read shared data.
7. Move mutex-protected data into `mutex[T]`, and turn mutable globals
   into atomics or `mutex[T]`.
8. In generic code, don't copy values of an unconstrained `T` (or of a
   `comparable`/`cmp.Ordered` one, which may be an owned string):
   borrow them, or constrain `T` to `copyable` or a numeric type set.
9. A deferred call keeps its arguments' borrows until the function
   returns. In a loop, pass per-iteration values to deferred literals as
   arguments (`defer func(i int) { ... }(i)`) rather than capturing them,
   and don't defer a `mut` borrow of the same variable on every
   iteration.
10. Put cleanup in `Drop` methods instead of explicit `Close` calls where
    that suits the code.
11. Write `Unwrap` methods as `func (e ref[T]) Unwrap() ref[error] {
    return &e.Err }`, test `errors.Unwrap` results with `*r == nil`, and
    replace `var t T; if errors.As(err, &t)` with
    `if t, ok := errors.As[T](&err); ok` (0028).
12. Check that no goroutine spins without blocking.
13. Run `gbc translate` first. It does steps 1–7 and 11 for most code, keeps
    type parameters and borrows `T` values where it can (step 8), moves
    loop temporaries into deferred calls (step 9), and reports what it
    can't decide.

## Summary

GBC looks like Go and keeps most of Go's control flow, packages,
interfaces, `defer`, panics, goroutines and channels. Underneath, it
follows Rust's rules: single ownership, checked borrows, deterministic
destruction and compile-time race freedom, all without a garbage
collector. In return for those guarantees you write borrows (`&x`,
`mut(x)`, `ref[T]`, `view[T]`), give up implicit sharing (also of
type-parameter values in generic code), and do without `unsafe`,
reflection and much of the standard library.
