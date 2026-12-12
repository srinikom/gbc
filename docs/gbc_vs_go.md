# GBC compared with Go

gbc compiles Go, but not with Go's memory model. Go has a tracing
garbage collector, so any number of variables may point at the same
memory and the runtime frees it when nothing refers to it any more. GBC
has no garbage collector. Every value has exactly one owner, the
compiler checks every borrow, and values are freed at a point the
compiler decides. gbc infers the owners and borrows of a Go program
(`0040-go-source-mode.md`); almost every difference below comes from
that.

A Go program that gbc accepts behaves as it does under `go run`, except
within Go's own freedom (map iteration order, scheduling), where a
`//gbc:` directive in the source says so (`docs/directives.md`), and
within GBC's documented limits (fixed goroutine stacks, no preemption).
Everything else is rejected with a diagnostic at the Go line, never
compiled with a different meaning.

**GBC is not a drop-in Go compiler.** Go code that shares memory in
ways one owner cannot express is rejected. Each example below is Go
that `go` compiles. The output and errors shown are what `gbc run .`
(and `go run .`, where shown) print for it, in a module whose `main.go`
holds the example. The GBC types in comments (`ref[T]`, `view[T]`, ...)
are what gbc infers, as `gbc translate` lists them; you don't write
them.

Related documents: `docs/directives.md` (every `//gbc:` directive),
`docs/gbc-syntax.md` (the escape-hatch dialect),
`design/0001-ownership-model.md` (the rules), `gbc_vs_rust.md` (the
comparison with Rust). Section 11 covers directives and the escape hatch.

## At a glance

| Area | Go | gbc, for the same Go source |
|---|---|---|
| Memory management | tracing GC | ownership and deterministic destruction; no GC in compiled programs |
| `b := a` for a slice, map or pointer, both used afterwards | both names share the data | rejected: one owner. `//gbc:clone` copies, `//gbc:shared` shares through a counted handle |
| Channels | copied freely | counted handles: each copy, and each goroutine's, is another handle |
| `b := a` for a string, an array or a struct of such values | copies | copies (the copy is exact) |
| Pointer receivers and `*T` parameters | shared pointers | borrows: `ref[T]` if the body only reads, `mut[T]` if it writes |
| `&T{...}`, `new(T)` | a garbage-collected pointer | an owning box, freed with its owner |
| `&x` of a local or element | moves `x` to the heap if it escapes | a borrow; it cannot outlive `x` or be stored |
| Sub-slices `s[a:b]` | alias the backing array | borrow it (`view[T]`): `s` cannot grow while the view is used |
| Substrings `s[a:b]` | share bytes | copy |
| Maps | random iteration order | insertion order (one of the orders Go allows) |
| Interfaces | hold any value | own a box (values are boxed implicitly); type assertions borrow |
| Closures | capture by reference | borrow their captures, or own them when the closure escapes |
| Cleanup | finalizers, `Close()` by hand | destructors (`//gbc:drop`, `//gbc:closer`), run on every exit path |
| `go f(x)` | `x` is shared with the goroutine | `x` moves to the goroutine and must hold no borrow, unless a `sync.WaitGroup` scopes it |
| `sync.Mutex` | sits next to the data | owns the fields it guards (inferred, or `//gbc:guards`) |
| Package-level variables | mutable | an integer becomes an atomic; anything else needs a `sync.Mutex` declared before it |
| Data races | detected at run time (`-race`), if at all | compile errors |
| Generics | type parameters, dictionaries | monomorphized; a type parameter whose values are copied is inferred `copyable`, one only zero-initialized `zeroable` |
| `unsafe`, cgo, finalizers | yes | no (`//gbc:unsupported`, or a gbc-tagged twin) |
| `reflect` | complete | a `Value` borrows what it reflects, read-only (M42); setters, `New`, `Zero`, `MakeSlice`, `MakeMap`, `SetMapIndex` through an affine `MutValue` made from a mutable borrow (M64, 0057); a value built by a constructor is moved into its target (`Take`), so Go code using it after the store is rejected (M92, 0075); a function returning a settable `Value` returns a `MutValue[a]` borrowing its one source parameter, and the caller's `Value` stays borrowed while the result is used (M92 T3); an "in place or new" `Value` (`v := val; if ... { v = reflect.MakeSlice(...) }; ...; val.Set(v)`) is filled in place or stored only when new, within one function (M92 T4); `Value.Equal` |
| `encoding/xml` | partial | M42 T7: `Marshal`, `MarshalIndent`, `Unmarshal` (into the value lent with `&x`) with Go's tags and output byte for byte; no `Encoder`/`Decoder`, no `Marshaler`/`Unmarshaler` (`MarshalText`/`UnmarshalText` are used) |
| `text/template` | complete | M42 T8: `New`, `Must`, `Parse`, `Delims`, `Option`, `Execute`, `ExecuteTemplate` with Go's template language, builtins and error texts; methods with no arguments and a shared receiver; M81: `ParseFiles`, `ParseGlob`, `ParseFS`, `Clone`, `DefinedTemplates`; no `Funcs`, `call`, `Lookup`/`Templates`; `html/template` (M81) is Go's escaper over one owned template set (section 10) |
| `encoding/json` | complete | encoding (M42 T4): `Marshal`, `MarshalIndent`, `Encoder`, tags; nil slices and maps are `null`, empty ones `[]` and `{}` (M65). Decoding (T5): `Unmarshal` into the value lent with `&x`, `Decoder` without `Token`; values GBC cannot create (a type with a `Drop`) and references are refused with an error; `&a` of an `any` variable decodes into the value `a` holds. `encoding/json/v2` (T6): `Marshal`, `MarshalWrite`, `Unmarshal`, `UnmarshalRead` without options; v1's rules but for escaping |
| Standard library | complete | a subset (section 10) |
| Goroutine scheduling | preemptive, growable stacks | cooperative, fixed-size stacks (256 KiB by default) |
| Backend | Go's own compiler and linker | generated C, compiled by gcc or clang |

## 1. Values have one owner

In Go, assigning a slice, map, pointer or channel copies a small header,
and both variables then share the same data. In GBC, assignment,
passing an argument, returning and storing in a composite literal
**move** the value: the source cannot be used afterwards. gbc accepts
the Go program when the moved-from variable is not used again, copies
strings, arrays and structs of such values (the copy is exact), and
otherwise rejects it:

```go
func main() {
	a := []int{1, 2, 3}
	b := a
	b[0] = 9
	fmt.Println(a, b)
}
```

Go prints `[9 2 3] [9 2 3]`, since both slices share one array. gbc
says why it cannot keep that, and which directive would change it:

```
main.go:9:2: error[translate]: cannot translate: a is used after it was moved (at line 7); Go slices share their elements, GBC slices have one owner (add //gbc:clone above line 7 to copy here, which changes behavior if a copy is modified)
```

Strings, arrays and structs made of such values are copied, as in Go,
because the copy cannot be observed (strings are immutable):

```go
type P struct {
	Name string
	Age  int
}

func main() {
	s := "hello"
	t := s
	fmt.Println(s, t)
	p := P{"ada", 36}
	q := p
	q.Age++
	fmt.Println(p, q)
	a := [3]int{1, 2, 3}
	b := a
	b[0] = 9
	fmt.Println(a, b)
}
```

```
$ gbc run .
hello hello
{ada 36} {ada 37}
[1 2 3] [9 2 3]
```

Where Go code relies on two names for one slice, map or pointer, pick
one of these:

| You want | Write |
|---|---|
| one name: the other was a leftover | restructure, so the old name is not used after the assignment |
| to read or change it somewhere else | pass it, or a pointer to it, to a function (a borrow for the call) |
| two independent values | `//gbc:clone` above the statement (the program then differs from Go where a copy is written) |
| to take it out and leave the zero value | `//gbc:take` above the statement |
| two owners of a map or slice in one function | `//gbc:shared` above its `:=` (an `rc[cell[...]]`, checked at run time) |
| two owners of a `*T` | `//gbc:shared` above `type T` (`rc[cell[T]]`), `//gbc:weak` on back pointers |
| to exchange two places | `a, b = b, a` or `xs[i], xs[j] = xs[j], xs[i]`: the swap idiom works for every type |

`//gbc:move` does the opposite: where Go copies a struct or string that
the program means to hand over, it makes the statement move it, so a
later use is an error (`docs/directives.md`).

## 2. Pointers own; `&x` borrows

A Go `*T` can point anywhere: at a local, at a heap object, or into a
struct. In GBC:

* `&T{...}` and `new(T)` allocate an **owning box**, freed with its
  owner. Two `*T` never point at the same box:

  ```go
  type Node struct{ v int }

  func main() {
  	a := &Node{v: 1}
  	b := a
  	b.v = 2
  	fmt.Println(a.v, b.v)
  }
  ```

  ```
  main.go:11:2: error[translate]: cannot translate: a is used after it was moved (at line 9); Go pointers alias, GBC boxes have one owner (add //gbc:shared above type Node (line 5) to share them through rc[cell[Node]], or //gbc:clone above line 9 to copy)
  ```

* `&x` of a variable, field or element is a **borrow** (`ref[T]`, or
  `mut[T]` when written through). It doesn't allocate, and it cannot
  outlive `x`. Go would quietly move `x` to the heap here (escape
  analysis); gbc rejects it:

  ```go
  func newInt() *int {
  	x := 1
  	return &x // Go moves x to the heap; GBC rejects it
  }
  ```

  ```
  main.go:7:9: error[translate]: cannot translate: cannot use &x (type ref[int]) as type *int in return statement; Go pointers into a value's storage cannot outlive a borrow in GBC (return an index or a copy instead)
  ```

  A function returning a pointer into one of its arguments says so with
  `//gbc:result borrows(x)`.

Borrows end where they are last used (non-lexical lifetimes), so this is
fine:

```go
	x := 1
	p := &x
	fmt.Println(*p)
	x = 2 // ok: p is no longer used
	fmt.Println(x)
```

### Methods

A pointer receiver is a borrow of the receiver: `mut[T]` when the
method writes through it, `ref[T]` when it only reads. Calls borrow the
receiver automatically, as in Go. A method of an interface implemented
in another package, or an exported method whose mode should not follow
its body, is pinned with `//gbc:mut`, `//gbc:recv` or `//gbc:param`.

### Linked structures

A recursive structure owns its children. Go code that rewires pointers
moves the old value out; `//gbc:take` says so:

```go
type Node struct {
	v    int
	next *Node
}

type List struct{ head *Node }

func (l *List) Push(v int) {
	//gbc:take
	l.head = &Node{v: v, next: l.head}
}

func main() {
	var l List
	for i := 0; i < 3; i++ {
		l.Push(i)
	}
	for n := l.head; n != nil; n = n.next {
		fmt.Println(n.v)
	}
} // every node is freed here
```

Without the directive, gbc rejects the move out of `l.head`, which
`l` only borrows:

```
main.go:13:12: error[translate]: cannot translate: cannot move out of l.head, which is behind a reference (//gbc:take on the statement leaves a zero value, //gbc:clone copies it); Go pointers alias, GBC boxes have one owner (add //gbc:shared above type Node (line 5) to share them through rc[cell[Node]], or //gbc:clone above line 13 to copy)
```

Graphs, doubly linked lists and parent pointers can't be written with
single owners. They need shared ownership: `//gbc:shared` on the type
(`rc[cell[T]]`, the equivalent of Rust's `Rc<RefCell<T>>`), `//gbc:weak`
on back pointers (`Weak`), `//gbc:shared sync` for values that reach
goroutines (`Arc<Mutex<T>>`; `0012-shared-ownership.md`). GBC never
adds reference counting on its own.

### Methods on nil pointers

A method whose body compares its receiver with nil may be called on a
nil pointer, as in Go (M87, `0058-nilable-receivers.md`): gbc lowers
the receiver to a nil-able borrow `ref[T, nil]` (Rust's
`Option<&T>`), and so a pointer parameter compared with nil, which
callers may pass `&x`, a reference, a box or `nil`:

```go
func (t *Tree) Len() int {
	if t == nil {
		return 0
	}
	return 1 + t.left.Len() + t.right.Len()
}
```

The test must come first: every field access, dereference or ordinary
method call through such a receiver needs a nil test that holds there
(`if t == nil { return }`, `t != nil && t.x`, a loop `for t != nil`),
otherwise `t may be nil here`. A test of a copy says nothing about the
original, and an assignment to the receiver undoes the test. Methods
that do not test their receiver keep Go's nil-dereference panic, raised
when the receiver is borrowed. A nil `*T` stored in an interface is still
a nil interface in GBC (`var i I = p` with `p == nil` gives `i == nil`),
so calling a method through it panics.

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
may reallocate behind its back. gbc rejects it:

```
main.go:9:4: error[translate]: cannot translate: cannot assign to xs because it is borrowed; a view or borrow of xs is still used later (Go shares the data; reorder so the borrow ends first, or copy the data explicitly in Go)
```

`for i, v := range s` borrows `s` for the whole loop. `for i := range s`
doesn't, so an index loop can modify `s`.

### Sub-slices are borrows

In Go, `s[1:3]` shares `s`'s array, and an `append` to `s` may or may not
break the sharing. In GBC, a sub-slice is a **view** that borrows `s`
(`0003-slice-views.md`): a function that only reads a slice parameter
takes a `view[T]`, one that writes its elements a `mutview[T]`, and
`s` cannot grow or move while a view of it is used:

```go
	v := s[1:]
	s = append(s, 5) // rejected: v still borrows s
	fmt.Println(v)
```

```
main.go:24:2: error[translate]: cannot translate: cannot assign to s because it is borrowed; a view or borrow of s is still used later (Go shares the data; reorder so the borrow ends first, or copy the data explicitly in Go)
```

There is no three-index slice (`s[a:b:c]`), and `cap` of a view isn't
supported. Two mutable halves of one slice are inferred as a `split`
only when one statement defines both adjacent halves
(`docs/limitations.md`).

### Substrings copy

`s[:5]` on a string allocates a new string, where Go shares the bytes.
The behavior is the same, but taking substrings in a loop costs more.
Indexing and `len` work as in Go:

```go
	s := "hello, world"
	h := s[:5]
	fmt.Println(h, s, s[0], len(s))
```

```
$ gbc run .
...
hello hello, world 104 12
...
```

### Pointers can't be stored freely

Borrows (`&x`, sub-slices, borrowing closures) can be locals,
parameters and results. They can't be slice elements, map values or
box contents:

```go
	a, b := 1, 2
	ptrs := []*int{&a, &b}
```

```
main.go:9:17: error[translate]: cannot translate: cannot use &a (type ref[int]) as type *int in slice literal; Go pointers into a value's storage cannot outlive a borrow in GBC (return an index or a copy instead)
```

Store indexes, or owning values, instead. A struct can hold borrows
only when it is a borrowing struct (`//gbc:borrows`, a struct with a
lifetime parameter, `0008-lifetimes.md`, `0025-translator-lifetimes.md`):

```go
// Tokenizer reads words out of a buffer it does not own.
//
//gbc:borrows
type Tokenizer struct {
	src []byte
	pos int
}
```

Go has nothing like lifetime parameters; gbc infers them from the
directive and the constructors, and the borrow checker follows them
across calls (`docs/directives.md` has the full example). A struct
borrowing from two sources names a lifetime for each
(`//gbc:borrows k v`, `//gbc:lifetime k` on each field, M55), and a
field's data then keeps only its own source borrowed.

A function that writes through pointers passed as `...any` (a `Scan`
helper) is the exception: pinned `//gbc:param dest=mut`, its `&x`
arguments are a list of exclusive borrows lent for the call, checked
one by one (`Scan(&a, &a)` is rejected), and the function can only
index, range over, measure or forward the list
(`docs/directives.md`, M80). A pointer to an `any` variable passed to
such a function (or to `json.Unmarshal`) lends the variable itself:
`case *any: *d = v` replaces its value, as in Go.

## 4. Maps

`map[K]V` is an **owned** value: one owner, moved on assignment, freed
with its entries (`0007-maps.md`).

```go
	m := map[string]int{"b": 2, "a": 1, "c": 3}
	for k, v := range m { // insertion order: b, a, c
		fmt.Println(k, v)
	}
	fmt.Println(m) // sorted keys, as in Go
```

* **Iteration follows insertion order.** Go randomizes it on purpose, so
  this is one of the orders Go allows. Programs that assume a particular
  order now get a stable one.
* `v := m[k]` is rejected when `V` owns memory (a slice, a map, a box)
  and the program changes `v` or the entry afterwards, because it would
  move the value out of the map; the error suggests `//gbc:clone`.
* Keys must be booleans, numbers, strings, or arrays and structs of
  them: no pointers or interfaces.
* Nil maps act as in Go. Reads return zero values, and writes panic
  (`panic: assignment to entry in nil map`).

## 5. Interfaces

An interface value owns a heap box (`0005-interfaces.md`): `var s Shape
= Sq{2}` boxes a copy of `Sq{2}`, `&Circle{1}` moves the box in.

* A method that changes its receiver is a `mut` method of the
  interface (inferred; `//gbc:mut` when the implementations live in
  other packages).
* Type assertions **borrow** the boxed value: `c, ok :=
  shapes[0].(*Circle)` gives a borrow of the box, not a second pointer.
* Interfaces compare only with `nil`, except that `error` values compare
  with each other (by identity). Other interface equality and interface
  map keys are rejected; type-set interfaces are constraints (below).
* `error`, `errors.New`, `fmt.Errorf` (one `%w`), `errors.Is`,
  `errors.As` and `err != nil` work as in Go (`0028-error-wrapping.md`);
  `errors.Join` and several `%w` don't.

### Generics

Type parameters, constraints (`any`, `comparable`, `~int | ~float64`,
method sets) and inference work as in Go (`0023-generics.md`). Each
instance is compiled separately (no dictionaries). The difference is
ownership: a generic body is checked once, for *every* type argument its
constraint admits, and GBC never copies implicitly a value that may own
memory. A type parameter whose values the body copies is inferred
`copyable`, so an instance with a string or a slice is rejected at the
call:

```go
// First copies an element of xs: GBC infers T copyable.
func First[T any](xs []T) T { return xs[0] }

func main() {
	fmt.Println(First([]int{1, 2}))
	fmt.Println(First([]string{"x", "y"})) // rejected: strings are not copied implicitly
}
```

```
main.go:10:14: error[translate]: cannot translate: string does not satisfy copyable (type argument for T of First): string is not implicitly copyable
```

Numbers copy as in Go (`Sum[T ~int | ~float64]`), generic types and
methods work (`Stack[T]` with `Push`), and generic functions are values
(`f := Show[int]`, `apply(xs, Show[int])`; `0029`). A generic function
that returns a borrow of its argument (`func First[T any](xs []T) *T`
returning `&xs[0]`) needs `//gbc:result borrows(xs)`, which generic
functions don't support yet: such code is written in a gbc-tagged twin
(section 11).

## 6. Closures

Go closures capture variables by reference and stay alive as long as
anything uses them. gbc infers one of two kinds (`0004-closures.md`):

```go
// counter's closure outlives the call: it owns n (moved into its
// environment, freed with the closure).
func counter() func() int {
	n := 0
	return func() int { n++; return n }
}

func main() {
	total := 0
	add := func(x int) { total += x } // borrows total while add is used
	add(2)
	add(3)
	fmt.Println(total)
	next := counter()
	next()
	fmt.Println(next())
	fs := []func() int{counter(), counter()} // owning closures can be stored
	fs[0]()
	fmt.Println(fs[0](), fs[1]())
}
```

* A closure that does not escape **borrows** what it captures, for as
  long as it is used. Reading a variable that a closure used later
  writes is rejected, where Go reads the current value:

  ```go
  	total := 0
  	add := func(x int) { total += x }
  	add(2)
  	fmt.Println(total) // rejected: add, used below, borrows total
  	add(3)
  	fmt.Println(total)
  ```

  ```
  main.go:9:2: error[translate]: cannot translate: cannot use total because it is mutably borrowed
  ```

* A closure that escapes (returned, stored, started with `go`) **owns**
  its environment (`*func`): captures are moved or copied in, so the
  enclosing function and other closures don't see its updates, where
  Go's do. Since M56 a captured integer or bool that changes while other
  code also uses it is shared instead, as Go shares it: it becomes an
  atomic behind a counted handle (`arc[atomic.Int64]`), and each owning
  closure or goroutine gets a handle of its own
  (`0046-shared-captures.md`):

  ```go
  n := 0
  fs := []func(){func() { n++ }}
  fs[0]()
  fmt.Println(n) // 1, as in Go
  ```

  A captured variable of another Copy type (a float, a struct) in that
  situation is rejected without a directive:

  ```go
  x := 0.5
  fs := []func(){func() { x *= 2 }}
  fs[0]()
  fmt.Println(x)
  ```

  ```
  main.go:7:26: error[translate]: cannot translate: x is captured by a function literal that outlives its statement and is changed while code outside the literal also uses it (line 9): Go shares the variable, GBC would give the literal its own copy; mark the variable //gbc:shared to share it (a statement that changes it then locks it), keep it inside the literal, pass it to the code that needs it, or write this code in a //go:build gbc file (docs/limitations.md)
  ```

  With `//gbc:shared` above `x := 0.5` the program prints `1` as Go
  does: `x` becomes `arc[mutex[float64]]`, a statement that changes it
  holds the lock, reads take a copy under it (`-explain` lists the
  directive: a statement holding the lock that calls code using `x`
  again panics).

  A closure that keeps the variable to itself (a generator's counter)
  is accepted.
* A closure that only reads its captures can be called while other
  closures hold it, and `wg.Go` goroutines can share it when its captures
  are thread-safe (`0032-shared-closures.md`).
* Recursive closures work as in Go when the variable is declared first
  and assigned once (`var fib func(int) int; fib = func(n int) int { ...
  fib(n-1) ... }`).
* A function type whose parameters or results are borrows
  (`func(it *Item)` called with `&items[i]`, a callback that returns a
  pointer into its argument) cannot be written in Go input: gbc lowers
  `*Item` in a function type to an owning box. Such code goes in a
  gbc-tagged twin (section 11).

### Iterators

Range over functions works as in Go (`0034-iterators.md`): `iter.Seq[V]`
and `iter.Seq2[K, V]` are the same function types, every exit from the
loop body (`break`, `continue`, `return`, labels, `goto`, `panic`,
`defer`) behaves as in Go, and calling `yield` after it returned false
panics with Go's message. While the loop runs, the iterator borrows its
collection, so the body can't change it. Iterators that lend elements
(`iter.Seq[ref[T]]`, as the library's `slices.All`) have no Go
spelling.

## 7. Deterministic cleanup

Go frees memory at some later point, and resources such as files are
closed with explicit `Close()` calls, usually via `defer`. GBC destroys
every owned value when its owner goes out of scope, on **every** exit
path: end of block, `return`, `break`, `continue` and panics. A type can
have a destructor, a `Drop` method marked `//gbc:drop` (Go never calls
it):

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

* Destruction runs in reverse declaration order. Struct fields are
  destroyed after the struct's `Drop`. A method named `Drop` without
  `//gbc:drop` is an error.
* `//gbc:closer` makes an existing `Close` method the destructor, so a
  value the program forgets to close is closed at the end of its scope;
  a second `Close` returns nil without running (Go runs it again).
* `*os.File` closes itself when its owner is destroyed. `-leakcheck`
  builds report any memory or file descriptor left over at exit.
* A type with `Drop` can't be partially moved out of, and `var x T`
  leaves it uninitialized instead of zeroed.

### `defer`

* Deferred calls run at function exit in LIFO order, **before** locals
  are destroyed, as in Go. Arguments are evaluated (moved or borrowed)
  at the `defer` statement.
* `defer` inside a loop records each call in a per-call list, drained in
  LIFO order at exit (`0022-defer-loops.md`). Every recorded call keeps
  its arguments' borrows until it runs, so a deferred function literal
  cannot use the loop's per-iteration variables:

```go
	for i := 0; i < 3; i++ {
		defer func() { fmt.Println("deferred", i) }()
	}
```

```
main.go:7:3: error[translate]: cannot translate: deferred function literal uses i, which may be uninitialized or already destroyed when the deferred call runs at function exit; pass it as an argument instead: defer func(i int) { ... }(i)
```

  With `defer func(i int) { ... }(i)`, gbc and Go print the same.
* A deferred call's borrowed arguments stay borrowed until it runs, so
  `defer closeFile(f)` followed by `writeFile(f)` would conflict when
  `closeFile` mutates `*f`. Go source does not need to change: when the
  deferred function is a package-level function and its arguments are
  constants or variables the function never reassigns (at least one a
  pointer), gbc runs the call as `defer func() { closeFile(f) }()`,
  which borrows `f` only at exit and sees the same value
  (`docs/design/0016-translator.md`).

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

### What a goroutine gets

A goroutine owns what it is given: `go f(x)` and the captures of `go
func() { ... }()` move into it, and must hold no borrows, because the
goroutine may outlive them. Channels are owned handles; gbc gives each
goroutine its own handle (`clone(ch)` in the GBC it infers), and the
channel is freed when its last handle is destroyed. So
`go func() { ch <- 1 }()` followed by `<-ch` works as in Go.

### Scoped goroutines may borrow

`sync.WaitGroup.Go` (Go 1.25) bounds the goroutine's life by
`wg.Wait()`, so its closure may borrow; gbc lowers the Go pattern
`wg.Add(1); go func() { defer wg.Done(); ... }()` to it. Changing what
such goroutines borrow before `Wait` is an error, and so is a data race
between them:

```go
	n := 0
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Go(func() { n++ })
	}
	wg.Wait()
```

```
main.go:12:9: error[translate]: cannot translate: cannot borrow n as mutable more than once at a time
```

Go accepts this program; `go run -race` reports `WARNING: DATA RACE`.

### WaitGroups in structs, behind pointers, at package level

A WaitGroup that is not a plain local (`go worker(i, &wg)`, a field of
an errgroup-like struct, a package-level `var wg sync.WaitGroup`) is a
counting WaitGroup (`0060-shared-waitgroup.md`): `Add`, `Done` and
`Wait` behave as in Go, but `Wait` bounds no borrow, so the goroutines
it counts own what they use. `*sync.WaitGroup` and a pointer to a
struct holding a WaitGroup become `arc` handles; each goroutine gets
its own clone, and the struct's fields are read-only through the
handle (guard changing fields with a mutex). Go's "WaitGroup misuse"
panics (`Add` racing with `Wait`) are not detected; a negative counter
panics with Go's message.

### Locks own their data

A `sync.Mutex` owns the fields it protects: gbc infers them from the
lock regions, or `//gbc:guards` names them. Accessing a guarded field
without the lock is an error:

```go
type Stats struct {
	mu   sync.Mutex //gbc:guards hits
	hits map[string]int
}
```

```
main.go:28:14: error[translate]: cannot translate: st.hits is guarded by mu (//gbc:guards); lock st.mu first
```

The typed atomics (`atomic.Int64` and so on) work as in Go.
`sync.Once` and `sync.Map` are provided with restrictions (M94, see
`docs/limitations.md`). `sync.Cond`, `sync.Pool`, `TryLock` and atomic
pointers aren't.

### Package-level variables

Every goroutine can reach a global, so one the program changes must be
safe to share. An integer is lowered to an atomic (`counter++` becomes
`counter.Add(1)`); anything else is rejected unless a `sync.Mutex`
declared just before it guards it:

```go
var registry = map[string]int{}

func register(name string) { registry[name]++ }
```

```
main.go:7:30: error[translate]: cannot translate: package-level variable registry is modified after initialization; GBC globals are read-only (guard it with a sync.Mutex declared just before it, or compute it in its initializer)
```

A map or slice that other packages fill from their `init` functions
(`image.RegisterFormat`'s shape: `formats = append(formats, f)` in an
exported function) is a *registry* (`//gbc:registry`, inferred in Go
input): it may be written only during package initialization and read
only after `main` starts, both proved on the whole program
(`docs/design/0059-package-init-order.md`).

Initialization order (dependencies first, then `init()`) follows Go.
Goroutines started during initialization are held until `main` starts.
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
| Goroutines started during package initialization | run at once | **held** until `main` starts (initialization is single-threaded, `0059-package-init-order.md`); an `init` waiting for one is a deadlock, reported with a line naming the rule |

Because scheduling is cooperative, a goroutine that never blocks keeps
its worker thread. This program prints `1` with the default worker count
but hangs with `GBC_MAXPROCS=1`, while Go prints `1` either way (also
with `GOMAXPROCS=1`):

```go
	ch := make(chan int)
	go func() {
		time.Sleep(10 * time.Millisecond)
		ch <- 1
	}()
	go func() {
		for {
		}
	}()
	fmt.Println(<-ch)
```

## 9. Language features gbc doesn't accept

Each of these is rejected with a diagnostic, not miscompiled:

| Feature | Diagnostic | Workaround |
|---|---|---|
| `==` on structs | `operator == not defined on P{...} (type P)` | compare fields |
| Interface `==`, interface map keys, interfaces in type sets | `interface values can only be compared with nil; only error values compare with each other` | type switches, concrete keys |
| Pointer map keys | `invalid map key type *Node (keys must be booleans, numbers, strings, or arrays/structs of them)` | an id field |
| Method expressions `T.M` | `method expression is not supported by GBC` | method values (`x.M`) or literals |
| A generic function that copies an unconstrained `T` instantiated with an owning type | `string does not satisfy copyable (type argument for T of First)` | borrow instead of copying, or a gbc-tagged twin |
| `unsafe`, cgo, `runtime.SetFinalizer`, the parts of `reflect` GBC does not provide | `main uses package reflect (reflect.DeepEqual), which GBC's reflect does not provide` | `//gbc:unsupported` on the function, or a gbc-tagged twin without it |

Third-party modules are compiled from source (M50; `docs/ecosystem.md`
measures how much of the ecosystem compiles).

## 10. Standard library

GBC ships its own GC-free standard library (`0014-stdlib.md`,
`0015-stdlib-io.md`), differentially tested against Go, so outputs
match. Go code calls it as it calls Go's: gbc maps each call onto the
library's signatures, which say what is borrowed (a string that is only
read is lent, a result is owned).

* Results are always owned copies; there are no zero-copy substrings.
* `bufio.NewScanner(f)` borrows `f`, so the file must outlive the
  scanner.
* Packages: 131 of Go's 176 public packages, each a subset; about 81% of
  the functions and methods of the packages GBC lowers (not counting
  `syscall`). The per-package table, the missing functions and the
  missing packages (RSA, ECDSA and X.509 `crypto`, `crypto/tls`,
  ...) are in
  [stdlib-coverage.md](stdlib-coverage.md), generated by `make stdcov`.
  Also missing: `strconv.Append*` (but `AppendInt`, `AppendUint`), `errors.Join`, parts of `reflect`
  (`DeepEqual`, `Convert`, `Addr`, type constructors, methods).
* `database/sql` (M80, [0076](design/0076-database-sql.md)) is Go's
  source: `*sql.DB`, `*sql.Conn`, `*sql.Stmt`, `*sql.Tx` and
  `*sql.Rows` are shared handles that goroutines use as in Go, and
  `Close` is the destructor of `DB`, `Conn`, `Stmt` and `Rows`, so a
  forgotten `rows.Close()` returns its connection at the end of the
  scope (Go leaks it). `rows.Scan(&a, &b)` lends each destination
  exclusively: `&x` arguments only (not a `[]any` of pointers), never
  the same variable twice; a `Scanner`'s `src` is borrowed for the
  call. `RawBytes` destinations get a copy. A driver's values must be
  Send and Sync (a connection holding an `rc` cannot be registered).
  `Conn.Raw` is missing.
* `html/template`, `expvar`, `index/suffixarray` (M81,
  [0080](design/0080-html-template-expvar-suffixarray.md)) are Go's
  source. An `html/template.Template` is one owned set: `{{define}}`,
  `{{template}}` and `{{block}}` work, but the `New` method, `Lookup`,
  `Templates`, `Funcs`, `AddParseTree` and `Tree` are compile errors;
  `Parse` and friends consume and return the template; a package-level
  set is escaped once and executed from many goroutines. `expvar`'s
  `*Int`, `*Float`, `*String` and `*Map` are shared handles, `Map.Get`
  returns another handle, a user `Var` needs a read-only `String` and
  must be cloneable, `expvar.Func` takes a named function or a
  capture-free literal, and `memstats` shows only GBC's allocation
  counters. `suffixarray.New` copies its data.
* System packages (M84, [0068](design/0068-os-runtime-extras.md)):
  `os/user` is Go's pure-Go implementation (/etc/passwd and /etc/group,
  no NSS); `log/syslog` dials Unix sockets and TCP (no UDP, no
  `NewLogger`); `import _ "time/tzdata"` links Go's zone database
  (the only blank import besides `embed`); `runtime/metrics` has four
  metrics; `syscall` adds the process's identity calls and Go's `Errno`
  constants and messages.
* No equivalent by design
  ([0064](design/0064-out-of-scope-packages.md)): packages that talk to
  Go's GC, scheduler or toolchain, or rely on unchecked pointers, are
  rejected at the import with why and what to use instead:
  `runtime/cgo`, `runtime/race` (use `gbc build -tsan`),
  `runtime/coverage`, `runtime/pprof`, `runtime/trace` and
  `net/http/pprof` (profile the native executable with `perf`),
  `plugin`, `unique`, `weak` (use `//gbc:weak` back pointers),
  `testing/synctest`, and as before `unsafe` and cgo; so are
  `runtime.SetFinalizer`, `runtime.AddCleanup` and `runtime.KeepAlive`.
  `reflect.MakeFunc` and `unsafe.Pointer` arithmetic have no equivalent
  either. Stubs with Go's meaning in a program without a GC:
  `runtime.GC()` returns at once, `runtime/debug.FreeOSMemory()` only
  trims malloc's free memory, `debug.SetGCPercent` returns -1
  (collection disabled), `debug.Stack` has no call frames,
  `debug.ReadBuildInfo` reports the build the driver recorded
  (`-compiler=gbc`, no VCS settings), the other `debug.Set*` knobs are
  recorded without effect, and
  `crypto/fips140` reports the mode off. docs/stdlib-coverage.md lists
  these packages apart from the missing ones.
* `crypto` (M72, [0062](design/0062-crypto-primitives.md)): the hashes
  (`md5`, `sha1`, `sha256`, `sha512`, `sha3`), `hmac`, `hkdf`,
  `pbkdf2`, `subtle`, `aes`, `des`, `rc4`, `cipher` (CBC, CFB, CTR, OFB,
  GCM) and `rand`, from Go's portable source with Go's errors and
  panics. Differences: a mode or AEAD takes its `cipher.Block` (pass a
  fresh one per mode); `Encrypt(b, b)`-style in-place calls are borrow
  errors (use two buffers, as `crypto_inplace` shows); `hmac.New`,
  `hkdf` and `pbkdf2` take a `func() hash.Hash`; no AES-NI or SHA-NI, so
  AES is 15-30x slower than Go's assembly (docs/performance.md);
  `rand.Int`/`rand.Prime` are Go's over GBC's `math/big` (M73); see
  docs/limitations.md.
* Public-key `crypto` (M76, [0077](design/0077-public-key-crypto.md)):
  `ed25519`, `ecdh` (X25519, P-256/384/521), `mlkem`, `hpke` and
  `testing/cryptotest` from Go 1.26.2's pure-Go source, with Go's
  results and errors (differential tests, fuzzing against Go). Curves,
  KEMs, KDFs and AEADs are values: compare `String()`/`ID()`, not `==`.
  `ecdh.PrivateKey.PublicKey()` is a shared borrow of the key (keep
  `.Bytes()` to outlive it); the HPKE key constructors take ownership
  of the keys passed. `rand` arguments are borrowed for the call and,
  as by Go 1.26's default, ignored by `ecdh` (no GODEBUG);
  `cryptotest.SetGlobalRandom` makes key generation deterministic in a
  test, as in Go, though `crypto/rand.Reader` itself is never
  replaced. No assembly: P-256 is 3-8x slower than Go's pure-Go code
  (docs/performance.md). RSA, ECDSA, X.509 and TLS are later plans
  (M102, M103).
* `math/big` (M73): Go's pure-Go `Int`, `Rat` and `Float`. `z.Add(z, x)`
  passes a copy of `z` (one allocation per call); `new(big.Int).Add(a,
  b)` works in `:=`, `=`, `return` and as a borrowed argument, not in a
  slice literal or `append` (bind it first). Where Go returns nil
  (`SetString` failing, `ModInverse` without an inverse) the receiver
  is returned: test the `ok` result, not `== nil`. `QuoRem`/`DivMod`
  results borrow `z` and the remainder; `Num`/`Denom` borrow the `Rat`
  mutably. `fmt` verbs other than `%v`/`%s` print the struct (no
  `Format`). 1.5-3x slower than Go's pure-Go build (docs/performance.md).
* Encodings, hashes and text (M70): `container/heap`, `hash/*`
  (`crc32`, `crc64`, `adler32`, `fnv`, `maphash`), `encoding/binary`
  (including structs and arrays through reflection), `csv`, `base32`,
  `ascii85`, `pem`, `html`, `mime`, `mime/quotedprintable`,
  `text/tabwriter`, `text/scanner`, `unicode/utf16` and `io/ioutil`,
  from Go's source. Differences: readers and writers that keep state
  (`csv.Reader`, `tabwriter.Writer`, `quotedprintable.Reader`) borrow
  the `io.Reader`/`io.Writer` you pass, so it must outlive them;
  `binary.Read`/`Decode` borrow `data` mutably (a non-pointer argument
  decodes into the variable instead of failing); `tabwriter.Init` on a
  zero Writer and `scanner.Scanner.Error` are not provided; the
  `base32`/`ascii85` stream wrappers are missing; `maphash.Comparable`
  takes GBC's `comparable` (booleans, numbers, strings); see
  docs/limitations.md.
* Compression and archives (M71): `compress/flate`, `gzip`, `zlib`,
  `lzw`, `bzip2`, `archive/tar` and `archive/zip`, from Go's source
  with Go's bytes and errors. Differences: `flate.NewWriter`,
  `gzip.NewWriter`, `zlib.NewWriter`, `tar.NewReader`/`NewWriter` and
  `zip.NewWriter` borrow the stream you pass, so it must outlive them;
  a constructor given a bad level or header returns its error and a
  value that fails (Go: nil); `zip.NewReader` reads the whole archive
  when called, `OpenReader` reads the file whole, and a zip `Writer`'s
  `Create` returns the `Writer` itself, to be written with `Write`
  (not through `io.Writer`); no `zip` compressor registries, `fs.FS`
  view or `AddFS`, no `tar` `Stat_t` fields; see docs/limitations.md.
* Linked containers (M74, `0067-linked-containers.md`):
  `container/list` and `container/ring`. A list owns its nodes and a
  `*list.Element` is a handle (copied freely, compared, a map key):
  `e.Next()`, `e.Prev()` and `e.Value` go through the element's list,
  which gbc finds where the element was made or used (a function
  holding only an element is rejected); reading `e.Value` borrows the
  list, so the list cannot change while the value is used; a removed
  element's value stays readable until its slot is reused, after which
  reading it panics (Go keeps it); `PushBackList` copies only basic
  values. A `ring.Ring` owns its ring and a cursor: `r = r.Next()`
  works, a second pointer into one ring is rejected (use `r.Do`); see
  docs/limitations.md.
* Networking extras (M75, [0069](design/0069-net-extras.md)):
  `net/netip`, `net/textproto`, `net/mail`, `net/smtp`,
  `mime/multipart`, `net/http/httptest`, `net/http/httputil`
  (`ReverseProxy`'s function fields are lock-guarded closures: calls of one field are serialized), `net/http/cookiejar`,
  `net/http/httptrace` (hooks as lock-guarded closures; the client
  calls seven of them), `net/http/cgi` and `net/http/fcgi`, from Go's source with Go's values and errors.
  Differences:
  `textproto.NewReader`/`NewWriter` take the `bufio` value you pass
  (using it afterwards is "use of moved value"); `multipart.NewReader`
  and `NewWriter` borrow the source or stream, so it must outlive them;
  `mail.ReadMessage`, `multipart`'s `NextPart` and `textproto`'s
  `DotReader` read the body, part or block into memory when called;
  `multipart.ReadForm` keeps files in memory; a multipart part
  writer's bytes reach the stream at the next part or `Close`; no
  `textproto` `DotWriter`; netip zones are interned for the life of
  the program; `smtp` has no TLS (`SendMail` fails when the server
  offers STARTTLS). `net/http` gained cookies, `CookieJar`,
  `RoundTripper`, `ReadRequest`/`ReadResponse`, `Request.Write`/
  `Response.Write`, `WithContext`/`Clone` (the body moves to the copy),
  multipart forms (`MultipartReader` borrows the request),
  `MaxBytesReader` and a no-op `Flusher`; see docs/limitations.md.
* Images (M82, [0081](design/0081-image.md)): `image`, `image/color`,
  `image/color/palette`, `image/draw`, `image/png`, `image/gif` and
  `image/jpeg`, from Go's source with Go's pixels, bytes and errors.
  Image types own their pixel buffers; `m.SubImage(r)` returns an owned
  copy of the pixels that keeps `m` borrowed while it lives, so drawing
  into a sub-image is rejected (`//gbc:clone` gives an independent
  copy); `draw.Draw` with the same image as destination and source is
  a borrow error; color values and models cannot be compared with `==`
  (`color.SameModel` compares predefined models); `image.RegisterFormat`
  takes only named functions or capture-free literals (static
  functions); decoders and encoders borrow the reader, writer and
  image; every gif frame owns a copy of the global palette; see
  docs/limitations.md.
* `fmt` follows Go's formatting, including sorted map keys, `%v` floats
  such as `1e+21`, flags, `*` widths and precisions, `%T` and `%#v`
  (`0024-go-compat-gaps.md`). `%#v` prints nested boxes as
  `&main.P{...}` where Go prints an address. `%p` of a function value
  is not supported (of other operands it is, M41 T11).

## 11. Directives, `gbc translate` and the escape hatch

There are two ways to tell gbc what it cannot infer: `//gbc:`
directives in ordinary Go files (the normal way), and GBC syntax in a
gbc-tagged twin file (the escape hatch, for what no directive
expresses).

### Directives

A directive is a comment on its own line above the declaration, field
or statement it applies to (or trailing on that line), so `go` ignores
it and the file still builds with Go. The full list, with an example
each, is `docs/directives.md`:

| Go code that gbc rejects or cannot decide | Directive | Section |
|---|---|---|
| two names use one slice, map or pointer | `//gbc:clone` on the statement (copy), or `//gbc:shared` on the type (`rc[cell[T]]`) | 1, 3 |
| a field or element moved out while its container lives on | `//gbc:take` (leaves the zero value) | 1 |
| a value Go would copy should move | `//gbc:move` | 1 |
| exported API whose modes must not follow the body | `//gbc:param x=MODE`, `//gbc:recv ref\|mut` | 2 |
| a method that consumes its receiver (a builder's `Build`) | `//gbc:recv own` (a call moves the receiver) | 1 |
| a result pointing into an argument | `//gbc:result borrows(x)` | 2 |
| a struct holding a sub-slice or pointer of its input | `//gbc:borrows` | 3 |
| back pointers (parent, prev) | `//gbc:weak` on the field | 2 |
| an interface implemented by mutating methods in other packages | `//gbc:mut` on the interface method | 5 |
| values shared between goroutines | `//gbc:shared sync` (`arc[mutex[T]]`) | 8 |
| which fields a mutex protects | `//gbc:guards f g` on the `sync.Mutex` field | 8 |
| a `Close` that must run on every path, or a `Drop` method | `//gbc:closer`, `//gbc:drop` | 7 |
| code that uses `reflect`, `unsafe` or cgo | `//gbc:unsupported "why"` | 9 |

A directive that changes behaviour from Go (`clone`, `take`, `shared`,
`weak`, `closer`, `drop`) is listed by `gbc build -explain` as
`note[divergence]`; one that changes nothing is a warning
(`-strict`: an error). For code you cannot edit (dependencies), the
same directives go in the main module's `gbc.hints` file.

`gbc translate` reports what gbc decides for each function and type,
and every directive the package needs, with the line to put it above;
`-w` inserts them, `-pin` also pins the inferred modes of exported API,
and `-emit-gbc` prints the GBC translation, for inspection
(`0040-go-source-mode.md` decision 7).

### The escape hatch: a gbc-tagged twin

What no directive expresses is written in GBC syntax, in a file tagged
`//go:build gbc` beside a `//go:build !gbc` Go twin that `go` compiles
instead. The syntax is documented in `docs/gbc-syntax.md` (every type,
built-in and constraint, with its Go equivalent and tested examples).
For example, no directive gives a function type a borrowed parameter:

```go
//go:build gbc

package main

// each lends f every item in turn: GBC syntax.
func each(items mutview[Item], f func(it mut[Item])) {
	for i := range items {
		f(mut(items[i]))
	}
}

func Restock(items mutview[Item], n int) {
	each(items, func(it mut[Item]) { it.Qty += n })
}
```

```go
//go:build !gbc

package main

func forEach(items []Item, f func(it *Item)) {
	for i := range items {
		f(&items[i])
	}
}

func Restock(items []Item, n int) {
	forEach(items, func(it *Item) { it.Qty += n })
}
```

The rest of the package (`Item`, the callers of `Restock`) is ordinary
Go in untagged files; `gbc run .` and `go run .` both print
`[{bolt 13} {nut 15}]`. The rules:

* A function declared in both files declares, in the gbc file, the
  signature its Go twin lowers to (`Restock(items mutview[Item], n
  int)`); a mismatch is reported at the Go declaration with both
  signatures. `gbc vet ./...` checks that each pair exports the same
  API.
* For a dependency, the twin goes in a fork of the module, used through
  `replace` in `go.mod`.
* GBC syntax outside a gbc-tagged file still compiles, with
  `warning[gbc-syntax]`; `-strict` makes it an error, `-gbc-syntax`
  silences it.

What needs the escape hatch today: function types with borrowed
parameters or results, `rwmutex` values shared through `arc`,
borrows of struct-valued map entries, `cloneable` interfaces, reference variables
declared before they are assigned, and guards held across statements
(`docs/limitations.md`). Each is queued as a directive (plans
M56-M60); structs with two independent lifetimes have one since M55.


## 12. Runtime, tooling and performance

| | Go | GBC |
|---|---|---|
| Build | `go build` | `gbc build`/`gbc run`: Go → GBC (in memory) → a C file per Go file → gcc/clang, linked against a small C runtime on libc |
| Garbage collector | yes | none; the test suite checks that binaries contain no GC symbols |
| Memory checks | `-race`, `-asan`, `-msan` | `-leakcheck` (allocation and file-descriptor counters), `-tsan`; ASan/UBSan in the test suite |
| Separate compilation | per package | per Go file, with an object cache (`0041-c-package-tree.md`); `-release` compiles one C file |
| Platforms | many | Linux (user-space scheduler on x86-64 only) |

Run times on 8 CPUs, from `docs/performance.md` (lower is better; GBC binaries
run with leak checking on; the programs are hand-written GBC beside
their Go twins, and `docs/performance.md` also measures the
translator's output):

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

1. Run `gbc translate ./...`. It lists the directives the code needs and
   what it cannot translate, at Go lines; `gbc translate -w` inserts the
   directives. Read each one: `//gbc:clone`, `//gbc:take` and
   `//gbc:shared` change behaviour where the program relied on sharing.
2. Give each slice, map and pointer one owner. Where two names share
   data, pass it to a function (a borrow) instead, restructure, or mark
   the decision with a directive (section 1).
3. Don't grow or reassign a slice while a sub-slice of it, or a `range`
   over it, is in use.
4. Don't keep pointers to locals or elements in slices, maps or
   structs: store indexes or owned values, or make the struct
   `//gbc:borrows`.
5. Don't read a variable between two calls of a closure that writes it.
6. Integers changed by several goroutines can stay as they are (they
   become atomics); other shared globals need a `sync.Mutex` declared
   before them, and mutex-protected fields are accessed only under the
   lock (`//gbc:guards` when the inference cannot tell).
7. In loops, pass per-iteration values to deferred literals as
   arguments (`defer func(i int) { ... }(i)`).
8. In generic code, don't copy values of an unconstrained `T` that may
   be instantiated with strings or slices.
9. Mark destructors (`//gbc:drop`) and `Close` methods that should run
   at the end of scope (`//gbc:closer`).
10. Check that no goroutine spins without blocking.
11. What no directive expresses goes in a gbc-tagged twin; code that
    needs `reflect` or `unsafe` gets `//gbc:unsupported` or a twin
    without them.

## Summary

GBC compiles Go and keeps Go's control flow, packages, interfaces,
`defer`, panics, goroutines and channels. Underneath, it follows Rust's
rules: single ownership, checked borrows, deterministic destruction and
compile-time race freedom, all without a garbage collector. gbc infers
the borrows; in return you give up implicit sharing (also of
type-parameter values in generic code), state the sharing you keep with
`//gbc:` directives, and do without `unsafe`, reflection and part of the
standard library.
