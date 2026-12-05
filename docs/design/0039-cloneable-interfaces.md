# 0039 — Cloneable interfaces

Status: accepted (2026-11-21); implemented (M39 T7). Builds on 0004 (interfaces), 0001
(ownership: `clone`), 0023 (constraint interfaces: `comparable`,
`copyable`). Needed by 0035 decision 6 (`context.Context`).

## Motivation

`clone(x)` copies an owned value deeply, or adds a handle for channels,
`rc`/`arc` and the like (0001). It is rejected for interface values
(`types.Cloneable` is false for `Iface`): the dynamic type is not known
statically, so the compiler cannot tell whether it is cloneable or how.
0035 decision 6 makes `context.Context` an interface and has programs
pass contexts to goroutines with `clone(ctx)`, the way Go code copies
them; the translator inserts that `clone`. Without cloneable interfaces
that code does not compile. The human chose this general feature over
making `Context` a concrete type (M39 T5 blocker, 2026-11-21), so that
user-defined `Context` implementations, and other interfaces whose
values are handles, keep working.

## Decisions

1. **Opt-in marker `cloneable`.** A predeclared interface `cloneable`
   (like `comparable` and `copyable`, 0023) that may be embedded in an
   *ordinary* interface, not only in constraints:

   ```go
   type Context interface {
   	cloneable
   	Deadline() (deadline time.Time, ok bool)
   	Done() <-chan struct{}
   	Err() error
   	Value(key any) any
   }
   ```

   An interface is cloneable if it embeds `cloneable`, directly or
   through another embedded interface. `any` and `error` are not.
2. **Assignability.** A value of type `T` converts to a cloneable
   interface only if `T` implements its methods and `Cloneable(T)`
   holds (no `Drop`, no exclusive references, every component cloneable;
   0001). The diagnostic names the reason (`cannot use x (type T) as
   Context value: T is not cloneable (it has a Drop method)`). A
   cloneable interface converts to a non-cloneable one with the same or
   fewer methods (it is still an implementation of it).
3. **`clone(i)`** on an owned cloneable interface value, or on a
   `ref[I]` of one, returns a new owned interface value: the same method
   table and a new box holding `clone` of the dynamic value. A nil
   interface clones to nil. Borrowed interfaces (`ref[I]`) clone to the
   owned form, as `clone(ref[T])` gives a `T`.
4. **Runtime.** `gbc_type` gains `void *(*clone)(const void *)`, set for
   every dynamic type that is cloneable (NULL otherwise); it allocates a
   box and clones the value into it. `clone(i)` calls it through
   `i.vt->type`. No change to the interface representation or to
   non-cloneable interfaces' cost.
5. **Type assertions.** `x.(I)` to a cloneable interface `I` succeeds
   only if the dynamic type also has a clone function (checked at run
   time through `gbc_type.clone`); a type switch case on `I` likewise.
   So a non-cloneable value never reaches a cloneable interface by way
   of `any`.
6. **Send/Sync** are unchanged: an interface value is Send if its
   interface requires it (0010); `cloneable` says nothing about sharing.
   `context.Context` additionally embeds the Send+Sync requirement its
   handles meet (0035 decision 6).
7. **Translator.** Go interface types the stdlib declares cloneable
   (`context.Context`) are used as is; where Go copies such a value and
   the original is used later, the translator inserts `clone(x)` as it
   does for other handles (0016). Go code that implements one of them
   with a non-cloneable type is rejected with the decision 2
   diagnostic at the Go position.

## Accepted examples

`cloneable` has no Go form: a user-declared cloneable interface is
written in the escape-hatch dialect (a `//go:build gbc` file;
docs/limitations.md, "Go input cannot state these GBC constructs"). Go
code uses the library's cloneable interfaces as Go does, and the
translator inserts the `clone` (`go worker(ctx)` becomes `go
worker(clone(ctx))`, 0035's Go example).

```go
//go:build gbc

type Shape interface {
	cloneable
	Area() float64
}
type Sq struct{ s float64 }
func (q Sq) Area() float64 { return q.s * q.s }

var a Shape = Sq{2}
b := clone(a)          // a new box holding Sq{2}
fmt.Println(a.Area(), b.Area())

ctx, cancel := context.WithCancel(context.Background())
defer cancel()
go worker(clone(ctx))  // another handle to the same cancellation node
<-ctx.Done()

var x any = Sq{1}
s, ok := x.(Shape)     // ok: Sq is cloneable
```

## Rejected examples

Escape-hatch dialect:

```go
//go:build gbc

type F struct{ f *os.File }          // has Drop through *os.File
func (F) Area() float64 { return 0 }
var s Shape = &F{}  // error[type]: cannot use &F{...} (type *F) as Shape value in variable declaration: F does not implement Shape (F is not cloneable: os.File has a Drop method)

var e error = errors.New("x")
e2 := clone(e)      // error[type]: cannot clone value of interface type error: its dynamic types may not be cloneable (an interface that embeds cloneable can be cloned)

var x any = &F{}
_, ok := x.(Shape)  // ok == false at run time: F has no clone function
```

## Ownership invariants

* Cloning an interface never aliases mutable state that a plain
  `clone` of the dynamic value would not alias: the box is new and its
  contents are `clone(value)` (deep for owned data, a new handle for
  `chan`/`rc`/`arc`).
* Only types for which `Cloneable` holds get a clone function, so the
  run-time check of decision 5 and the static check of decision 2 agree.

## Compatibility impact

Additive: existing interfaces are not cloneable and behave as before.
Embedding `cloneable` in an interface restricts its implementations;
`cloneable` is a new predeclared name (a program that declares its own
`cloneable` shadows it, as with `comparable`).

## Tests

Run fixtures: clone of a cloneable interface holding a struct, a slice,
a channel handle and an `arc`; nil; `ref[I]`; assertions and type
switches from `any` (success and failure); destructor and allocation
counters (the clone is freed separately). Fail fixtures: a non-cloneable
type assigned to a cloneable interface, `clone` of a non-cloneable
interface, `cloneable` in a position other than an interface's embedded
list. `make sanitize`. Then M39 T5 (context) uses it.

## Implementation notes (M39 T7)

* The clone function lives in the method table, not in `gbc_type`
  (decision 4 as first written): a cloneable interface's tables have one
  more entry after the methods, `gbc_tclone_dN` (allocate a box, clone
  the value into it), and `clone(i)` calls `i.vt->m[len(methods)]`. Only
  types that actually meet a cloneable interface get a clone function,
  and `gbc_type` is unchanged.
* Decision 5 needs no extra check: assertions and type switches to an
  interface look the dynamic type up in that interface's conversion table
  (`gbc_conv_iN`), which lists only the types that implement it, and
  `Implements` requires `Cloneable` for a cloneable interface.
* A cloneable interface is a different type from the same methods
  without the marker (`Identical`, printed `interface{cloneable; ...}`).
* A type parameter constrained by an interface that embeds cloneable
  requires a cloneable type argument; `[T cloneable]` alone is rejected
  (the second unresolved question).
* Fixtures: `run/clone_iface.go` (Go-equivalent output), `gbcsyntax/fail/clone_iface.go` (GBC syntax since M53 T6).

## Unresolved questions

* Whether `error` should become cloneable (errors are often copied in
  Go); not proposed: many error types own resources.
* Whether a generic constraint `[T cloneable]` should mean `Cloneable(T)`
  for type parameters too (it would make `clone(x)` legal in generic
  code); natural, but not needed by M39.
