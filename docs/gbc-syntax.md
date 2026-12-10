# GBC syntax: reference

GBC syntax is the language GBC lowers Go to: Go's syntax plus borrow
types (`ref[T]`, `mut[T]`, `view[T]`, `mutview[T]`), owning closures,
shared-ownership and lock types, lifetime parameters and a few
built-ins. `gbc translate -emit-gbc` prints it, and `-explain` shows it
next to each error. This page lists every construct with its meaning,
what a Go program writes instead and the design document that defines
it. You write Go with `//gbc:` directives
([docs/directives.md](directives.md)); this page is for the cases no
directive covers.

## When to write it

Since M53, GBC syntax is an escape hatch
([README.md, "GBC syntax: the escape-hatch dialect"](../README.md#gbc-syntax-the-escape-hatch-dialect)):

* Write it in a file tagged `//go:build gbc`, beside a `//go:build !gbc`
  Go twin that `go` compiles instead. The rest of the package stays Go.
* A function or method declared in both files must declare, in the gbc
  file, the signature its Go twin lowers to; a mismatch is an error at
  the Go declaration showing both signatures. A `//gbc:` directive on
  the Go twin can set that lowered signature.
* `gbc vet ./...` checks that each pair declares the same exported API
  (modes erased).
* GBC syntax outside a gbc-tagged file still compiles, as GBC, with one
  `warning[gbc-syntax]` per file at its first GBC-only construct;
  `-gbc-syntax` silences it, `-strict` makes it an error
  (`error[gbc-syntax]`). `-lang=gbc` compiles a file as GBC whatever it
  contains.
* What needs the hatch today: function types with borrowed parameters
  or results, consuming receivers, borrows of struct-valued map entries
  (pointer and slice entries: `//gbc:result borrows(m)`, 0045), generic
  code that returns a borrow without `//gbc:result`, `cell` without `rc`, guards held across
  statements, `rwmutex` shared through `arc`, `cloneable` interfaces.
  The full list is in
  [docs/limitations.md](limitations.md) ("Go input cannot state these
  GBC constructs").

The examples at the end of this page are complete programs;
`TestGBCSyntaxDocExamples` (internal/driver) compiles and runs each one
and compares its output with the block below it.

## Types

### Ownership and borrows

| Type | Meaning | Go writes | Design |
|---|---|---|---|
| `string`, `[]T`, `map[K]V`, structs | owned values: assignment, arguments and returns **move** them (scalars, `ref`, `view` and structs of Copy fields without `Drop` are copied) | the same types; gbc clones where Go copies and the copy is exact | [0001](design/0001-ownership-model.md) §1-2 |
| `*T` | an **owning** heap box, nil-able; `&T{...}` and `new(T)` allocate one | `*T` that is allocated, stored or returned | 0001 §1 |
| `ref[T]` | shared borrow: read-only, Copy | a `*T` parameter or receiver only read; `&x` | 0001 §3 |
| `mut[T]` | exclusive borrow: read-write, moves (reborrowed when passed) | a `*T` parameter or receiver written through | 0001 §3 |
| `view[T]` | shared window of contiguous elements, no capacity | a `[]T` parameter only read; `s[a:b]` | [0003](design/0003-slice-views.md) |
| `mutview[T]` | exclusive, writable window | a `[]T` parameter whose elements are written | 0003 |
| `...T` (variadic parameter) | a `view[T]` of the arguments | the same | [0019](design/0019-variadics.md) |
| `ref[I]`, `mut[I]` (I an interface) | a borrowed interface: points at a value owned elsewhere, no box | an interface parameter | [0005](design/0005-interfaces.md) |
| `ref[T, nil]`, `mut[T, nil]` (T a struct type) | a **nil-able** borrow (Rust's `Option<&T>`): a receiver, parameter or local that may be nil; made from `nil`, `&x`, a `ref[T]`/`mut[T]`, a borrow of a box (`&p`, `mut(p)`: its pointee, nil when `p` is), and, as a method receiver, from a nil box without a nil check; compared with `nil` and with another nil-able reference (identity); every other use through it (a field, `*r`, an ordinary method, converting it to `ref[T]`, printing it) needs a dominating nil test (`if r == nil { return }`, `r != nil && ...`), else "r may be nil here"; never a result, field, element or type argument | a pointer receiver or parameter compared with nil (M87) | [0058](design/0058-nilable-receivers.md) |
| `ref[I, sync]` (I an interface) | a **thread-safe** borrowed interface (Rust's `&(dyn I + Sync)`): Send and Sync, so `wg.Go` goroutines may use it; lent only from a Sync value, an owned interface (`&x`) or another `ref[J, sync]`, never from `ref[I]` or `mut[I]`; converts to `ref[I]` | an interface parameter goroutines read; `//gbc:param w=sync` (M58) | [0048](design/0048-func-type-directives.md) |
| `I` (owned interface) | owns a boxed dynamic value; made only from a box (`var s I = &T{...}`; numbers, strings and booleans are boxed implicitly) | interface values | 0005 |

Borrow types (and borrowing closures and structs) may be locals,
parameters, receivers and results, never elements of slices, maps,
boxes or owned interfaces. `*T` and `[]T` are never borrows in GBC
syntax: a `*T` receiver is rejected ("pointer receiver *T would take
ownership of a box; use mut[T] for a mutating method or ref[T] for a
read-only one").

### Lifetimes

| Form | Meaning | Go writes | Design |
|---|---|---|---|
| `func F[a lifetime](x ref[T, a], y ref[T]) ref[T, a]` | a named lifetime: the result borrows only from the arguments that carry `a` | `//gbc:result borrows(x)` | [0008](design/0008-lifetimes.md) |
| `ref[T, a]`, `mut[T, a]`, `view[T, a]`, `mutview[T, a]` | a reference valid for lifetime `a`; without the second argument the lifetime is elided (the result borrows from every reference argument) | inferred | 0008 |
| `type N[a lifetime] struct{ s view[int, a] }` | a borrowing struct: its reference fields must name a lifetime; used as `N[a]` or plain `N` | `//gbc:borrows` | 0008 |
| `type P[a, b lifetime] struct{ k view[byte, a]; v view[byte, b] }` | two independent lifetimes: each field lends only for its own (one loan set per lifetime) | `//gbc:borrows a b` with `//gbc:lifetime a` on each borrowing field | [0049](design/0049-per-field-lifetimes.md) |
| `type I[a lifetime] struct{ pix mutmaybe[byte, a] }`, `maybe[T, a]` | a maybe-owned field: an owned `[]T` (moved in) or a borrowed `mutview[T, a]` (`maybe`: a `view[T, a]`, read-only); reads, `len`, indexing, ranging and `f = f[lo:hi]` work in both states, writes and `mut(f[i:j])` through `mutmaybe` only; a value read from it (`v := f`, `f[i:j]`) borrows the struct; it frees only owned storage, is never moved out and makes the struct move-only; a field type only, of elements without destructors | inferred where a field stores owned and borrowed data | [0052](design/0052-owning-struct-fields.md) decision 4b |
| `I[a]`, `I[_]` (I a named interface: `io.Reader[a]`, `any[a]`) | an owned interface value whose dynamic value may borrow for `a` (`_`: elided, borrowing the reference arguments): made from a box of a borrowing struct, a lifetime-free value or another `I[a]`; allowed where `S[a]` is; never converts to a lifetime-free `I`; `x.(*S)` lends `ref[S[a, ...]]`; its destruction uses its loans | a single interface result returning `&S{...}`, a local `var x I = &S{...}` | [0052](design/0052-owning-struct-fields.md) decision 6 |
| `*S[a]` (S a borrowing struct) | an owning box of a borrowing struct: holds S's loans, allowed where `S[a]` is (locals, parameters, results, fields of borrowing structs); not in slices, maps, channels, globals or lifetime-free interfaces | a `*S` field every literal sets to `&S{...}` | [0052](design/0052-owning-struct-fields.md) decision 5 |

| `func (it mut[N[a]]) Next() (ref[int, a], bool)` | methods take lifetimes from the receiver type; a result naming only the pointee's lifetime borrows what the struct borrows, not the struct | inferred | 0008 |
| `func F[T C, a lifetime]`, `type G[T any, a lifetime] struct{...}` | lifetimes on generic declarations, after the type parameters | no Go form | [0026](design/0026-borrowing-generics.md) |

### Closures and function values

| Form | Meaning | Go writes | Design |
|---|---|---|---|
| `func(P) R` | a **borrowing** closure or function value: captures variables by reference (shared, or exclusive if it writes them); a reference type | a function literal that does not escape | [0004](design/0004-closures.md) |
| `*func(P) R`, made with `&func(P) R {...}` | an **owning** closure: captures move (or copy) into a heap environment, freed when it is destroyed; may be stored, returned and sent | a function literal that escapes (returned, stored, `go`) | 0004 |
| a `*func` passed where a `func` is expected | lent for the call | the same | 0004 |
| `x.M` / `&x.M` | borrowing / owning method value | `x.M` (borrowing only) | [0006](design/0006-method-values.md) |
| `func(ref[S]) ref[int]` | function types may return references (elided lifetime: from every reference argument and the closure) | no Go form | 0008 |
| `var f *func(int) int; f = &func(n int) int { ... f(n-1) ... }` | a recursive closure (the `var` form, assigned once) | the same with `func` | [0032](design/0032-shared-closures.md) |
| `func(sync, i int)`, `func(sync) R` | a **thread-safe** borrowing function value: shared-callable, with Sync captures, so `wg.Go` goroutines may all call it; made from a function literal or a local bound once to one (its captures checked), a named function, or a `ref`-receiver method value of a thread-safe receiver; converts to `func(i int)`; never owning | `//gbc:param f=sync` (M58) | [0048](design/0048-func-type-directives.md) |

A local borrowing closure that only reads its captures is
*shared-callable* (inferred, no syntax): several closures and `wg.Go`
goroutines may call it (0032).

### Interfaces

| Form | Meaning | Go writes | Design |
|---|---|---|---|
| `M(mut, x int)` in an interface | a **mutating** method: implementations may take `mut[T]` receivers; callable only through an owned interface or `mut[I]` | inferred, or `//gbc:mut` | 0005 |
| `interface{ cloneable; ... }` | a cloneable interface: only cloneable types implement it, and `clone(i)` boxes a clone of the dynamic value | no Go form | [0039](design/0039-cloneable-interfaces.md) |
| `x.(T)`, `x.(*T)` | borrowing assertion: a `ref[T]` (`mut[T]` from a `mut[I]`) | `x.(*T)` | 0005 |

### Shared ownership and synchronization

| Type | Meaning | Go writes | Design |
|---|---|---|---|
| `rc[T]` | a counted, single-goroutine handle; `rc(v)` moves `v` in, `clone(r)` adds a handle, the last handle destroys the value; read-only access | `//gbc:shared` on the type (`*T` becomes `rc[cell[T]]`) | [0012](design/0012-shared-ownership.md) |
| `weak[T]` | a non-owning handle to an `rc` value: `weak(r)`, `w.Upgrade()` returns `(rc[T], bool)`; breaks cycles | `//gbc:weak` on a back-pointer field | 0012 |
| `cell[T]` | mutation checked at run time: `c.Borrow()` (shared guard) and `c.BorrowMut()` (exclusive guard) panic on a conflict; `g.Release()` ends a guard early; not Sync | inside `rc[cell[T]]` only, one statement per guard | 0012 |
| `arc[T]` | as `rc` with atomic counts, for goroutines; no `weak` | `//gbc:shared sync` on the type (`arc[mutex[T]]`) | 0012 |
| `mutex[T]` | a lock that owns its data: `mutex(v)`, `m.Lock()` returns a guard used like a `mut[T]`, unlocked when destroyed or by `g.Unlock()`; `m.Lock()` needs only a shared borrow | `sync.Mutex` with `//gbc:guards f ...` | [0011](design/0011-sync.md) |
| `m.LockChecked()` on a `mutex[T]` | as `Lock`, but panics (`mutex already locked by this goroutine`) where re-locking would deadlock | generated for `//gbc:shared sync` | [0042](design/0042-checked-mutex-lock.md) |
| `rwmutex[T]` | `rw.RLock()` returns a read guard (like `ref[T]`, `g.RUnlock()`), `rw.Lock()` a write guard | `sync.RWMutex` with `//gbc:guards` | 0011 |
| `sync.Map` | Go's concurrent map (keys and values `any`): `Store(k, v any)`, `LoadOrStore(k, v any) (arc[any], bool)`, `Swap(k, v any) (arc[any], bool)`, `Load(k ref[any]) (arc[any], bool)`, `LoadAndDelete(k ref[any]) (arc[any], bool)`, `Delete(k ref[any])`, `CompareAndSwap(k, old ref[any], new any) bool`, `CompareAndDelete(k, old ref[any]) bool`, `Range(f func(ref[any], ref[any]) bool)` over a snapshot, `Clear()`; values are held in `arc` handles, a missing key's result is a handle to a nil `any`; shared access only (methods take `ref` receivers), Sync | `sync.Map`; a variable holding a loaded value becomes a borrow of a hidden handle (`_h, ok := m.Load(k); v := &*_h`) | [0072](design/0072-translator-corpus-gaps-4.md) decision 5 |
| `once[T]`, `sync.Once` | a value set at most once: `once(v)` or the zero value, `o.Do(f)` runs `f func(mut[T])` once under a lock (later calls wait, then return), `o.Get()` is a `ref[T]` after `Do` returned (it panics before), `o.Peek()` the same after `Do` and a `ref[T]` to `T`'s zero value before (`T` with a zero value and no lock, once, cell, atomic or WaitGroup by value; it panics in `Do`'s own function); `sync.Once` is `once[struct{}]`, its `Do` takes a `func()`; shared access only, Sync when `T` is Send and Sync | `sync.Once`; the fields a `Once` field's `Do` functions write become the cell's `T`, read through `Get` after a `Do`, through `Peek` elsewhere | [0072](design/0072-translator-corpus-gaps-4.md) decision 1 |
| guards | `g := m.Lock()` infers the type (printed `guard[T]`, `rguard[T]`, `cellref[T]`, `cellmut[T]`); it cannot be written, stored or sent; pass `mut(*g)` or `&g.f` on | a `Lock`/`Unlock` region | 0011, 0012 |
| `chan T` | the same syntax as Go, but a channel is an owned handle: passing it moves it, `clone(ch)` makes another handle | Go's channels (gbc inserts the `clone`) | [0010](design/0010-concurrency.md) |

Send and Sync are computed (0011): `rc`, `weak` and `cell` cannot reach
another goroutine, nor be captured by owning closures or converted to
interfaces.

### Iterators

| Form | Meaning | Go writes | Design |
|---|---|---|---|
| `iter.Seq[ref[T]]`, `iter.Seq2[K, mut[V]]` | a borrowing iterator that lends elements for one call of the loop body | `iter.Seq[T]` (Copy `T` yields values) | [0034](design/0034-iterators.md) |
| `*func(yield func(V) bool)` | an owning iterator that can be stored | an escaping iterator literal | 0034 |
| `for k, v := range mut(m)` | iterate a map with `v` a `mut[V]` | no Go form (write back with `m[k] = v`) | [0007](design/0007-maps.md) |

## Built-ins and expressions

| Form | Meaning | Go writes | Design |
|---|---|---|---|
| `&x` | a shared borrow `ref[T]` of a place; `&T{...}` and `new(T)` allocate instead | `&x` (borrow or allocation, as used) | 0001 §3 |
| `&"lit"`, `&42` | a borrow of a temporary for the statement | a value argument | 0019, 0032 |
| `mut(x)` | an exclusive borrow `mut[T]` of a place | `&x` written through | 0001 §3 |
| `s[a:b]`, `s[:]` | a `view[T]` of a slice or array (strings still copy) | `s[a:b]` | 0003 |
| `mut(s[a:b])` | a `mutview[T]` | `s[a:b]` written through | 0003 |
| `split(v, i)` | two disjoint windows `v[:i]`, `v[i:]` of the same kind, both writable for a `mutview` | `lo, hi := s[:k], s[k:]` | 0008 |
| `clone(x)` | an explicit deep copy (types without `Drop`); of a view, an owned `[]T`; of a handle (`rc`, `arc`, `chan`, `weak`), another handle; of a `ref[T]`, a `T` | inserted where Go copies exactly; `//gbc:clone` otherwise | 0001 §2 |
| `s = slices.Delete(s, i, j)`, `s = slices.Insert(s, i, v...)` | in-place delete and insert on an owned slice of any element type, the same variable or field path on both sides: `Delete` destroys `[i, j)` and moves the tail down (a truncation is `slices.Delete(s, hi, len(s))`), `Insert` moves the values in at `i` (a spread copies Copy elements); bounds checked first, with the messages of Go's `append` forms; a live view or borrow of `s` is a borrow error | `s = append(s[:i], s[j:]...)` (`j >= i` evident), `s = append(s[:i], append([]T{v...}, s[i:]...)...)`, `s = s[:hi]` / `return s[:hi]` of owning elements | [0072](design/0072-translator-corpus-gaps-4.md) 12 |
| `take(place)` | moves a value out of a field, element or borrow and leaves the zero value (zeroable types only) | `//gbc:take` | 0001 §2 |
| `&m[k]`, `r, ok := &m[k]`, `mut(m[k])` | borrow a map entry (a missing key: a shared zero value; `mut` panics) | locals: `v := m[k]` (inferred); results: `//gbc:result borrows(m)` returning `m[k]` of a pointer or slice entry (0045); struct entries: no Go form | 0007 |
| `copy(mut(dst[a:]), src)`, `copy(dst, src)` | the destination must be writable: a `mutview` or a slice variable (a plain `dst[a:]` is a shared view and is rejected) | `copy(dst[a:], src)` | 0003 |
| `mut[T](r)`, `ref[T](r)` | a borrow conversion: `r` (a `mut[S]`, or for `ref[T]` a `ref[S]` or `mut[S]`) lent as a `T` with `S`'s underlying type; no interfaces, type parameters or borrowing types; the result borrows what `r` borrows (`sort.Sort(mut[byAge](mut(people)))`) | `T(x)` of a slice passed to a borrowed parameter or called as a receiver (`sort.Sort(byAge(people))`) | 0044 |
| `rc(v)`, `weak(r)`, `cell(v)`, `arc(v)`, `mutex(v)`, `rwmutex(v)` | constructors of the shared and lock types above | directives | 0011, 0012 |

`ref`, `view` and `mutview` are types only: `view(b)` is rejected
("view[T] is a type; create a view by slicing").

## Methods and receivers

| Receiver | Meaning | Go writes | Design |
|---|---|---|---|
| `func (r ref[T]) M()` | reads its receiver; calls auto-borrow | a pointer receiver only read, or `//gbc:recv ref` | 0001 §3 |
| `func (r mut[T]) M()` | writes its receiver | a pointer receiver written, or `//gbc:recv mut` | 0001 §3 |
| `func (v T) M()` | **consumes** its receiver (copies it if `T` is Copy); can implement an interface method only for a Copy `T` | `//gbc:recv own` on a value receiver (M57); without it a Go value receiver is borrowed | 0001 §3, 0005, 0044 |
| `func (r *T) M()` | rejected in GBC syntax | (Go's pointer receiver) | 0001 §3 |

## Generics and constraints

| Form | Meaning | Go writes | Design |
|---|---|---|---|
| `[T any]` | `T` may own resources: values move, no zero value, no `clone` or `take` | `any` when the body moves | [0023](design/0023-generics.md) |
| `[T copyable]` | `T` is implicitly copyable (and zeroable) | inferred where the body copies | 0023 |
| `[T zeroable]` | `T` has a zero value (`var z T`, `make([]T, n)`, `take`); values still move | inferred where the body only zero-initializes | 0023, [0072](design/0072-translator-corpus-gaps-4.md) 9 |
| `[T comparable]`, `[T ~int \| ~string]`, `cmp.Ordered` | as Go; a type set is checked once per class of underlying type (an owned string included) | the same | 0023 |
| `[S ~[]E, E cmp.Ordered]`, `[T Lesser[T]]` | constraints may refer to the declaration's type parameters | the same | 0026 |
| `[T C, a lifetime]` | lifetimes after the type parameters; type arguments are always owned types | no Go form | 0026 |
| `[T cloneable]` | rejected: `cloneable` is embedded in interfaces only | | 0039 |

## Destructors

| Form | Meaning | Go writes | Design |
|---|---|---|---|
| `func (x mut[T]) Drop()` on a struct type | runs exactly once when the value is destroyed (end of scope, early return, reassignment, unwinding), before its fields are destroyed; deferred calls run before a function's locals are destroyed; calling `Drop` is rejected; such a type has no zero value and cannot be partially moved | `func (x *T) Drop()` with `//gbc:drop`, or a `Close` with `//gbc:closer` | 0001 §4 |

## Examples

Each example is a complete program, as `gbc run file.go` runs it (the
Go twin: `go run file.go`), followed by its exact output.

### Borrows and moves

```go
//go:build gbc

package main

import "fmt"

type Point struct{ X, Y int }

// norm1 reads p through a shared borrow.
func norm1(p ref[Point]) int { return abs(p.X) + abs(p.Y) }

// shift writes through an exclusive borrow.
func shift(p mut[Point], dx int) { p.X += dx }

// keep takes ownership of name: the caller's variable is moved.
func keep(name string) string { return name + "!" }

// boxed returns an owning box; the caller destroys it.
func boxed(x, y int) *Point { return &Point{x, y} }

type Bag struct{ items []string }

// Into consumes its receiver (a by-value receiver of a non-Copy type).
func (b Bag) Into() []string { return b.items }

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func main() {
	p := Point{3, -4}
	fmt.Println(norm1(&p))
	shift(mut(p), 2)
	fmt.Println(p)

	s := "gbc"
	t := keep(clone(s)) // clone: s stays usable
	u := keep(s)        // s moves here
	fmt.Println(t, u)

	b := boxed(1, 2)
	c := b // the box moves; b is no longer usable
	c.Y = 7
	fmt.Println(*c)

	bag := Bag{items: []string{"a", "b"}}
	first := take(bag.items[0]) // moves the element out, leaves ""
	fmt.Printf("%q %q\n", first, bag.items)
	fmt.Println(len(bag.Into())) // bag is consumed

	fmt.Println(len(*(&"literal")))
}
```

```text
7
{5 -4}
gbc! gbc!
{1 7}
"a" ["" "b"]
2
7
```

A use after a move, and a write while borrowed, are rejected:

```go
	u := keep(s)
	fmt.Println(s, u)
	buf := []byte("a b")
	v := buf[:1]
	buf[0] = 'A'
	fmt.Println(v)
```

```
main.go:16:2: error[move]: use of moved value: s
	main.go:15:7: note: value moved here
main.go:19:11: error[borrow]: cannot assign to buf[_] because it is borrowed
	main.go:18:7: note: buf is borrowed here
	main.go:20:2: note: borrow later used here
```

### Views and mutviews

```go
//go:build gbc

package main

import "fmt"

// sum reads a window of elements; it cannot change or keep them.
func sum(xs view[int]) int {
	t := 0
	for _, x := range xs {
		t += x
	}
	return t
}

// scale writes the elements of a window in place.
func scale(xs mutview[int], k int) {
	for i := range xs {
		xs[i] *= k
	}
}

// swapHalves writes both halves of one window at once.
func swapHalves(xs mutview[int]) {
	mid := len(xs) / 2 // computed first: split(xs, len(xs)/2) reads xs while split holds it
	lo, hi := split(xs, mid)
	for i := range lo {
		lo[i], hi[i] = hi[i], lo[i]
	}
}

// maxOf takes a variadic parameter, which is a view[int].
func maxOf(first int, rest ...int) int {
	m := first
	for _, x := range rest {
		m = max(m, x)
	}
	return m
}

func main() {
	xs := []int{1, 2, 3, 4, 5, 6}
	fmt.Println(sum(xs[:]), sum(xs[2:4]))
	scale(mut(xs[3:]), 10)
	fmt.Println(xs)
	swapHalves(mut(xs[:]))
	fmt.Println(xs)

	head := clone(xs[:2]) // an owned copy of a window
	head[0] = 0
	fmt.Println(head, xs[:2])

	var arr [4]int
	n := copy(mut(arr[1:]), xs[:])
	fmt.Println(n, arr, maxOf(3, xs[:]...), maxOf(7))
}
```

```text
21 7
[1 2 3 40 50 60]
[40 50 60 1 2 3]
[0 50] [40 50]
3 [0 40 50 60] 60 7
```

### A struct with a lifetime

```go
//go:build gbc

package main

import "fmt"

// Words hands out words of a buffer it borrows for lifetime a.
type Words[a lifetime] struct {
	src view[byte, a]
	pos int
}

// Next returns a sub-view of the buffer, not of the iterator: earlier
// words stay usable while Next runs again.
func (w mut[Words[a]]) Next() (view[byte, a], bool) {
	for w.pos < len(w.src) && w.src[w.pos] == ' ' {
		w.pos++
	}
	start := w.pos
	for w.pos < len(w.src) && w.src[w.pos] != ' ' {
		w.pos++
	}
	return w.src[start:w.pos], w.pos > start
}

// first returns x only, so the caller's y is not borrowed by the result.
func first[a lifetime](x ref[string, a], y ref[string]) ref[string, a] {
	if len(*y) > len(*x) {
		fmt.Println("the second is longer")
	}
	return x
}

func main() {
	buf := []byte("own borrow move")
	ws := Words{src: buf[:]}
	w1, _ := ws.Next()
	w2, _ := ws.Next()
	fmt.Println(string(clone(w1)), string(clone(w2)))

	s, t := "short", "longer"
	r := first(&s, &t)
	t = "changed" // allowed: r does not borrow t
	fmt.Println(*r, t)
}
```

```text
own borrow
the second is longer
short changed
```

### Owning and borrowing closures

```go
//go:build gbc

package main

import "fmt"

// counter returns an owning closure: n moves into its environment,
// which the closure frees when it is destroyed.
func counter(start int) *func() int {
	n := start
	return &func() int {
		n++
		return n
	}
}

// apply borrows f for the call only.
func apply(xs mutview[int], f func(int) int) {
	for i := range xs {
		xs[i] = f(xs[i])
	}
}

type Button struct {
	label   string
	onClick *func(who string) string // an owning closure can be stored
}

func main() {
	next := counter(10)
	next()
	fmt.Println(next(), next())

	k := 3
	xs := []int{1, 2, 3}
	apply(mut(xs[:]), func(x int) int { return x * k }) // borrows k
	total := 0
	add := func(x int) { total += x } // borrows total exclusively
	add(4)
	add(5)
	fmt.Println(xs, total)

	greeting := "hi "
	b := Button{label: "ok", onClick: &func(who string) string { return greeting + who }}
	fmt.Println(b.onClick("ann"), b.label) // greeting moved into the closure
	inc := &func(x int) int { return x + 1 }
	apply(mut(xs[:]), inc) // a *func is lent as a func
	fmt.Println(xs, inc(0))
}
```

```text
12 13
[3 6 9] 9
hi ann ok
[4 7 10] 1
```

### `rc`, `weak` and `cell`

```go
//go:build gbc

package main

import "fmt"

// A tree whose children are shared handles and whose parent link is
// weak, so the cycle does not leak.
type Node struct {
	name     string
	children []rc[cell[Node]]
	parent   weak[cell[Node]]
}

func (n mut[Node]) Drop() { fmt.Println("drop", n.name) }

func main() {
	root := rc(cell(Node{name: "root"}))
	kid := rc(cell(Node{name: "kid", parent: weak(root)}))
	{
		g := root.BorrowMut() // exclusive guard, checked at run time
		g.children = append(g.children, clone(kid))
	} // g is destroyed: the borrow ends
	kid.BorrowMut().name = "child" // a guard for one statement

	if p, ok := kid.Borrow().parent.Upgrade(); ok {
		fmt.Println(p.Borrow().name, "has", len(p.Borrow().children), "child")
	}
	fmt.Println(root.Borrow().children[0].Borrow().name)

	w := weak(kid)
	g := kid.Borrow()
	fmt.Println(g.name)
	g.Release()                             // ends the borrow before the guard's scope does
	kid = rc(cell(Node{name: "other"}))     // drops nothing: root still holds child
	root = rc(cell(Node{name: "new root"})) // the old root and its child go
	_, alive := w.Upgrade()
	fmt.Println("child alive:", alive)
}
```

```text
root has 1 child
child
child
drop root
drop child
child alive: false
drop other
drop new root
```

### `arc`, `mutex` and `rwmutex` across goroutines

```go
//go:build gbc

package main

import (
	"fmt"
	"sync"
)

type Config struct{ step int }

type Totals struct {
	sum   int
	count int
}

// worker owns one handle to each shared value.
func worker(cfg arc[Config], totals arc[mutex[Totals]], done chan<- bool) {
	for i := 0; i < 100; i++ {
		g := totals.Lock() // the guard unlocks when destroyed
		g.sum += cfg.step
		g.count++
	}
	done <- true
}

func main() {
	cfg := arc(Config{step: 2})
	totals := arc(mutex(Totals{}))
	done := make(chan bool)
	for w := 0; w < 4; w++ {
		go worker(clone(cfg), clone(totals), clone(done))
	}
	for w := 0; w < 4; w++ {
		<-done
	}
	g := totals.LockChecked() // panics instead of deadlocking on re-entry
	fmt.Println(g.sum, g.count)
	g.Unlock()

	// scoped goroutines borrow a plain mutex and rwmutex
	hits := mutex(map[string]int{})
	seen := rwmutex([]string{})
	var wg sync.WaitGroup
	pages := []string{"home", "about", "home"}
	for i := range pages {
		wg.Go(func() {
			page := &pages[i]
			hits.Lock()[clone(*page)]++
			w := seen.Lock()
			*w = append(*w, clone(*page))
		})
	}
	wg.Wait()
	r := seen.RLock()
	fmt.Println(hits.Lock()["home"], len(*r))
}
```

```text
800 400
2 3
```

A `sync.WaitGroup` is scoped: a local whose `wg.Go` goroutines may
borrow. A WaitGroup kept in a struct, behind an `arc` handle or at
package level is a `sync.CountingWaitGroup` (0060): `Add`, `Done` and
`Wait` through any shared access, `defer wg.Done()`, Go's counter rules
(a negative counter panics). It holds no loans, so the goroutines it
counts are ordinary `go` statements and own what they use:

```go
type Pool struct {
	wg   sync.CountingWaitGroup
	jobs chan int
}

func (p ref[Pool]) work() {
	defer p.wg.Done()
	for j := range p.jobs {
		fmt.Println(j)
	}
}

func run() {
	p := arc(Pool{jobs: make(chan int, 4)})
	p.wg.Add(1)
	q := clone(p) // the goroutine owns a handle
	go func() { q.work() }()
	p.jobs <- 1
	close(p.jobs)
	p.wg.Wait()
}
```

### Generics: `copyable`, lifetimes, `cloneable`

```go
//go:build gbc

package main

import (
	"cmp"
	"fmt"
)

// Fill copies x into every element: T must be copyable.
func Fill[T copyable](xs mutview[T], x T) {
	for i := range xs {
		xs[i] = x
	}
}

// Largest lends the largest element: T may be a string, which is not
// copyable, so the result borrows xs (lifetime a) instead of copying.
func Largest[T cmp.Ordered, a lifetime](xs view[T, a]) ref[T, a] {
	best := 0
	for i := range xs {
		if xs[i] > xs[best] {
			best = i
		}
	}
	return &xs[best]
}

// Stack owns its elements. With any, T may have a destructor: values
// of T move, and have no zero value to leave behind.
type Stack[T any] struct{ items []T }

func (s mut[Stack[T]]) Push(x T) { s.items = append(s.items, x) }

func (s ref[Stack[T]]) Top() ref[T] { return &s.items[len(s.items)-1] }

// Into consumes the stack and hands over its elements.
func (s Stack[T]) Into() []T { return s.items }

// Shape values can be cloned through the interface.
type Shape interface {
	cloneable
	Area() int
}

type Rect struct{ w, h int }

func (r ref[Rect]) Area() int { return r.w * r.h }

func main() {
	nums := make([]int, 3)
	Fill(mut(nums[:]), 7)
	words := []string{"pear", "fig", "quince"}
	fmt.Println(nums, *Largest(words[:]))

	var s Stack[string]
	s.Push("a")
	s.Push("b")
	fmt.Println(*s.Top())
	fmt.Println(s.Into()) // s is moved

	var a Shape = &Rect{2, 3}
	b := clone(a) // a new box holding a clone of the Rect
	fmt.Println(a.Area(), b.Area())
}
```

```text
[7 7 7] quince
b
[a b]
6 6
```

### A `Drop` destructor

```go
//go:build gbc

package main

import "fmt"

type File struct{ name string }

// Drop runs exactly once, when the value is destroyed.
func (f mut[File]) Drop() { fmt.Println("close", f.name) }

func open(name string) File {
	fmt.Println("open", name)
	return File{name: name}
}

// consume owns f: it is destroyed when consume returns.
func consume(f File) { fmt.Println("consume", f.name) }

func work(early bool) {
	a := open("a")
	b := open("b")
	if early {
		return // b, then a, are destroyed here
	}
	consume(b) // b moves: not destroyed again at the end
	fmt.Println("end of work", a.name)
}

func risky() {
	defer func() { fmt.Println("recovered:", recover()) }()
	f := open("c")
	panic("boom " + f.name) // f is destroyed while unwinding
}

func main() {
	work(true)
	work(false)
	risky()
	box := &File{name: "boxed"}
	box = nil // destroying the box destroys the File
	fmt.Println("done", box == nil)
}
```

```text
open a
open b
close b
close a
open a
open b
consume b
close b
end of work a
close a
open c
recovered: boom c
close c
close boxed
done true
```

Deferred calls run before the function's locals are destroyed, so
`recovered` prints before `close c`.

### Interfaces, map entries and iterators

```go
//go:build gbc

package main

import (
	"fmt"
	"iter"
)

// Counter's Add is mutating: the mut marker says so.
type Counter interface {
	Add(mut, n int)
	Total() int
}

type Sum struct{ n int }

func (s mut[Sum]) Add(n int)  { s.n += n }
func (s ref[Sum]) Total() int { return s.n }

// bump borrows any Counter exclusively; nothing is boxed.
func bump(c mut[Counter]) { c.Add(5) }

// List lends its elements to a range loop.
type List struct{ items []string }

func (l ref[List]) All() iter.Seq[ref[string]] {
	return func(yield func(ref[string]) bool) {
		for i := range l.items {
			if !yield(&l.items[i]) {
				return
			}
		}
	}
}

func main() {
	s := Sum{}
	bump(mut(s))
	var owned Counter = &Sum{n: 1} // an owned interface holds a box
	owned.Add(2)
	fmt.Println(s.n, owned.Total())

	ages := map[string]int{"ann": 30, "bob": 40}
	for _, age := range mut(ages) {
		*age += 1 // writes each entry in place
	}
	r := &ages["ann"]
	fmt.Println(*r, ages["bob"])

	l := List{items: []string{"own", "borrow"}}
	n := 0
	for w := range l.All() {
		n += len(*w)
	}
	fmt.Println(n)
}
```

```text
5 3
31 41
9
```

### A twin pair

The README's `Restock` example as two complete programs: `gbc run .`
compiles the gbc file, `go run .` the Go twin, and both print the same.
In a real package the code they share (here `Item` and `main`) is in a
third, untagged file, and only `each` and `Restock` are twins.

```go
//go:build gbc

package main

import "fmt"

type Item struct {
	Name string
	Qty  int
}

// each lends f every item in turn. No directive gives a func type a
// borrowed parameter, so this file is written in GBC.
func each(items mutview[Item], f func(it mut[Item])) {
	for i := range items {
		f(mut(items[i]))
	}
}

// Restock adds n to every item's quantity.
func Restock(items mutview[Item], n int) {
	each(items, func(it mut[Item]) { it.Qty += n })
}

func main() {
	items := []Item{{"bolt", 3}, {"nut", 5}}
	Restock(mut(items[:]), 10)
	fmt.Println(items)
}
```

```text
[{bolt 13} {nut 15}]
```

```go
//go:build !gbc

package main

import "fmt"

type Item struct {
	Name string
	Qty  int
}

// forEach calls f with a pointer to every item.
func forEach(items []Item, f func(it *Item)) {
	for i := range items {
		f(&items[i])
	}
}

// Restock adds n to every item's quantity.
func Restock(items []Item, n int) {
	forEach(items, func(it *Item) { it.Qty += n })
}

func main() {
	items := []Item{{"bolt", 3}, {"nut", 5}}
	Restock(items, 10)
	fmt.Println(items)
}
```

```text
[{bolt 13} {nut 15}]
```

`Restock` has the signature its Go twin lowers to (`func Restock(items
mutview[Item], n int)`); the helper has a different name in each file
because `func(it *Item)` lowers to an owning pointer, not to a borrow.
`gbc vet .` accepts the pair.
