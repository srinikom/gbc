# 0001 — Ownership, borrowing and cleanup model (v1)

Status: accepted for milestone 1–3. Later proposals may extend it.

GBC accepts a subset of Go syntax (parsed with the standard `go/parser`) and
gives it Rust-style ownership semantics. Programs are compiled to C and linked
against a tiny runtime with no garbage collector. **GBC is not a drop-in Go
compiler**: aliasing, nil-able owning pointers, value receivers and several
library features behave differently, as documented below.

## 1. Types and their ownership properties

| Type | Meaning | Copy? | Needs cleanup? | Zero value |
|------|---------|-------|----------------|------------|
| `bool`, ints, `float64`, `byte`, `rune` | scalars | yes | no | 0 |
| `string` | owned, immutable UTF-8 bytes | **no** | yes (if heap) | `""` |
| `[]T` | owned growable buffer (ptr, len, cap) | **no** | yes | `nil` |
| `[N]T` | inline array | if `T` is Copy | if `T` needs it | zeroed |
| `*T` | **owning** heap box, nil-able | **no** | yes | `nil` |
| `ref[T]` | shared borrow of a `T` | yes | no | none (must assign) |
| `mut[T]` | exclusive borrow of a `T` | **no** (reborrowed at call sites) | no | none |
| `view[T]` | shared borrowed window of elements (`s[a:b]`, see 0003) | yes | no | none |
| `mutview[T]` | exclusive borrowed window (`mut(s[a:b])`, see 0003) | **no** (reborrowed at call sites) | no | none |
| `func(P) R` | borrowing closure / function value (see 0004) | **no** (reborrowed at call sites) | no | none |
| `*func(P) R` | owning closure with a heap environment (`&func…`, see 0004) | no | yes (captures, environment) | `nil` |
| `struct{...}` | aggregate | iff all fields Copy and no `Drop` | iff any field needs it or has `Drop` | zeroed, unless it has `Drop` |

Types may be declared at package level or, since M38, in any block
(docs/design/0033-go-language-gaps.md decision 1): a local type is an
ordinary named type with Go's block scope and no methods, and its
Copy/Drop/Send/Sync properties are computed like any other.

A zero value matters wherever Go fills in values the program did not
give: struct literals with missing fields, array literals with fewer
elements and, since M38, keyed array and slice literals with gaps
(`[]string{2: "c"}`, 0033 decision 2). Each element or field that is not
given must have a zero value (the last column above): a struct with a
`Drop` method, or a type parameter that may stand for one, has none, so
such a literal must give every index ("element type Res has no zero
value; give every index").

Implicitly copyable ("Copy") types are exactly: scalars, `ref[T]`, `view[T]`, and arrays
/structs built only from Copy types that do not declare a `Drop` method. Owning
types are never copied implicitly, regardless of representation size.

`ref[T]`, `mut[T]`, `view[T]`, `mutview[T]` and `func(...)` may appear as the
type of a local variable, a parameter, a receiver, or a function result, and
(since M10) as fields of *borrowing structs* — structs that declare lifetime
parameters, `type Iter[a lifetime] struct{ s view[int, a] }`. They may not be
stored in arrays, slices, maps, boxes, owned interfaces or other references
(rejected with an `unsupported` diagnostic); neither may borrowing structs.
Lifetime annotations are described in `0008-lifetimes.md`.

## 2. Moves

Assignment, `:=`, argument passing, returning, and composite-literal fields
**move** non-Copy values. After a move the source is uninitialized; any later
read is a compile error (`use of moved value`). Re-assigning a moved variable
re-initializes it.

* Moving out of a struct field of a local (`a := s.name`) is a *partial move*;
  the remaining fields are still cleaned up. Partial moves are rejected for
  types with a `Drop` method.
* Moving out through a box (`v := *b`, `v := b.field`) is allowed and tracked
  the same way.
* Moving out of a borrow (`*r`, `r.f`) or a slice/array element (`s[i]`) is
  rejected. Use `take(place)` which moves the value out and leaves the zero
  value behind (only for zeroable types).
* `clone(x)` performs an explicit deep copy for types without `Drop`.
* `p = append(p, ...)` where both sides are the *same place* is an in-place
  append: it is a mutation of `p` (allowed through `mut[[]T]`), not a move.
  Any other `append(s, ...)` moves `s`.

## 3. Borrows

* `&x` creates a shared borrow `ref[T]`; `mut(x)` creates an exclusive borrow
  `mut[T]`. `&T{...}` and `new(T)` are *allocations*, not borrows; they
  produce an owning `*T`.
* Any number of shared borrows **or** one exclusive borrow may be live for an
  overlapping place. Places overlap if one is a prefix of the other; distinct
  struct fields are disjoint; slice/array elements are conservatively treated as
  overlapping each other.
* While a shared borrow is live the place may be read but not written, moved,
  exclusively borrowed or destroyed. While an exclusive borrow is live the place
  may not be accessed at all except through that borrow.
* Writes through `ref[T]` are rejected (`mutability`). Shared borrows provide
  no interior mutability.
* Borrow lifetimes are **non-lexical**: a loan is live at a program point iff
  some reference variable that may hold it (directly or through reborrows) is
  used later on some control-flow path. Branches, loops, early returns and
  joins are modelled on the IR control-flow graph.
* Passing a `mut[T]` variable as an argument implicitly reborrows it, so the
  variable can be used again after the call. Assigning it moves it.
* Methods: receivers are `T` (by value: copy or move), `ref[T]` or `mut[T]`.
  Calls auto-borrow and auto-dereference the receiver. A `*T` receiver is
  rejected with a suggestion to use `mut[T]`.

### Returned references

A function returning `ref[T]`/`mut[T]` without lifetime annotations is checked
conservatively (with annotations, see `0008-lifetimes.md`, the result borrows
only from the arguments whose types carry the result's lifetimes):

* In the callee, the returned reference must be derived from a reference
  *parameter* (`return &p.field` where `p ref[S]`). Returning a reference to a
  local, a by-value parameter, or the contents of an owned box is rejected.
* In the caller, the result is assumed to borrow from **every** reference
  argument, so those borrows stay live as long as the result is used.

## 4. Cleanup (destruction)

* Every owned local (and owned temporary) is destroyed when it goes out of
  scope, in reverse declaration order, on every exit path: end of block,
  `break`, `continue`, `return`.
* Destruction is recursive: a struct destroys its fields in declaration order
  after running its `Drop` method (if any); a slice destroys elements then frees
  its buffer; a box destroys its contents then frees itself.
* A user type may define `func (x mut[T]) Drop()`. It runs exactly once, when
  the value is destroyed. Calling `Drop` explicitly is rejected. Types with
  `Drop` are not zeroable (`var x T` leaves `x` uninitialized) and cannot be
  partially moved.
* Implementation (drop elaboration): moving out of a place overwrites it with
  the zero bit-pattern, for which cleanup is a no-op; types with `Drop` carry a
  hidden liveness byte. This makes cleanup on joins after conditional moves
  correct without separate drop flags. Static analysis still rejects every use
  of a moved value; the zeroing is never observable by safe code.
* Assigning to an initialized owned place destroys its old value first.
* Temporaries live until the end of their full statement, except that
  temporaries created by the init statement of `if`/`switch`/type switch
  live until the end of the whole statement (like Rust's `if let`
  scrutinee), so `if v, ok := f().(T); ok { use(v) }` may borrow from the
  result of `f()`.

## 5. `defer` and `panic`

* `defer f(args)` evaluates `args` immediately (moving/borrowing them) and
  runs the call at function exit, in LIFO order, **before** locals are
  destroyed. Borrowed arguments therefore keep their loans live until exit.
  `defer func(){...}()` creates the closure at exit, so it borrows captured
  variables only during the call and sees their final values (see 0004).
  `defer` inside a loop and `defer` of function values are supported since
  M20 (0022-defer-loops.md).
* `panic` and runtime errors (index out of range, nil box dereference,
  division by zero) **unwind** (since M11, docs/design/0009-panics.md):
  each frame runs its deferred calls, then destroys its owned locals;
  `recover` in a deferred literal stops the panic. `-panic=abort` keeps
  the original strategy: exit with status 2, no destructor or deferred call
  runs. A panic escaping a `Drop` method always aborts.

## 6. Unsupported in v1 (rejected with diagnostics)

interface map keys and moving values out
of maps (maps: 0007-maps.md), recursive closures, mutable package-level variables (globals
are read-only after initialization: 0013-packages.md), third-party modules,
`unsafe`, cgo, reflection,
3-index slices and `cap` of views (sub-slicing is supported as borrowing, see
0003-slice-views.md; string slicing copies), method expressions (`T.M`; method values are
supported, 0006-method-values.md), interface
equality other than between `error` values (interfaces: 0005-interfaces.md), finalizers. Labels and `goto`
(0018), variadic functions (0019), named results (0020), embedding
(0021), generics (0023, with the restrictions listed there) and closures
returning references (M10, 0008) were unsupported in v1 and have since
been added.

## 7. Divergences from Go to be aware of

* `*T` is an owning pointer: `p2 := p` moves; two `*T` never alias.
* Strings are move-only (use `clone`); `s[a:b]` copies.
* `for i, v := range s` holds a shared borrow of `s` for the whole loop, so
  the loop body may not modify `s`. `for i := range s` does not borrow.
* `println` writes to stderr (as in Go); `fmt.Println/Printf/Print` write to
  stdout; `%v` of floats follows Go's shortest representation, while `%g`
  with an explicit precision uses C semantics.
* Integer overflow wraps (two's complement), as in Go.
* Owning closures (`&func`) capture by move/copy: the enclosing function does
  not see their updates. Borrowing closures (`func`) share variables as in Go.
* Owned interface values are made only from boxes (`&T{...}`), never from
  plain values (since M17 booleans, numbers and strings are boxed
  implicitly, 0019); type assertions borrow (`x.(T)` is a `ref[T]`), and
  `x.(T)` and `x.(*T)` mean the same. Interfaces compare only with `nil`
  (and `error` values with each other, by identity, since M13.2).
* In generic code an unconstrained type parameter may own resources:
  its values move and have no zero value (0023-generics.md).

## Accepted examples

```go
func length(s ref[[]int]) int { return len(*s) }

func push(s mut[[]int], v int) { *s = append(*s, v) }

func main() {
	xs := []int{1, 2}
	push(mut(xs), 3)
	fmt.Println(length(&xs)) // 3
	ys := xs                  // move
	fmt.Println(len(ys))
}
```

## Rejected examples

```go
a := []int{1}
b := a
fmt.Println(len(a)) // error[move]: use of moved value: a

r := &xs
xs = append(xs, 4)  // error[borrow]: cannot assign to xs because it is borrowed
fmt.Println(len(*r))

func bad() ref[int] { x := 1; return &x } // error[lifetime]
```

## Unresolved questions

* ~~Lifetime annotations for functions returning references derived from a
  subset of arguments; references stored in aggregates.~~ Done in M10
  (0008; aggregates: borrowing structs only).
* ~~Disjoint mutable views (`split`) — see 0003.~~ Done in M10 (0008).
* ~~Unwinding panics with cleanup and `recover`.~~ Done in M11 (0009).
* ~~Shared ownership.~~ Done in M12.2 (0012): `rc`, `weak`, `cell`, `arc`.
* ~~Concurrency (`Send`/`Sync`-like transfer permissions).~~ Done in M12
  (0010): goroutines, owned channel handles, `select`, `sync.WaitGroup.Go`.
  Mutexes and atomics: M12.1 (0011).
