# 0006 — Method values

Status: accepted (M7.1). Builds on 0004 (closures) and 0005 (interfaces).

## Motivation

In Go, `x.M` (a method not immediately called) is a function value bound to
the receiver. It is common in callbacks (`sort(xs, c.Less)`,
`button.OnClick = counter.Inc`). In GBC it is a closure over the receiver,
so it follows the closure rules of 0004: a **borrowing** method value
borrows the receiver, an **owning** one moves it.

## Semantics

| Expression | Type | Receiver |
|---|---|---|
| `x.M` | `func(P...) R` (borrowing) | borrowed when the method value is created: exclusively for `mut[T]` receivers and mutating interface methods, shared otherwise |
| `&x.M` | `*func(P...) R` (owning) | moved (or copied, for Copy types) into the closure environment |

* `x` is auto-dereferenced as in method calls (`ref`, `mut`, boxes); the
  receiver is the place `x` designates, so `a.b.M` borrows only `a.b`.
* By-value receivers (`func (t T) M()`) require a Copy `T`, as for interface
  methods. A borrowing method value holds a shared loan on `x`, so `x`
  cannot change while it is live: the method observes the value `x` had
  when the method value was created, as in Go.
* Methods with `mut[T]` receivers need an exclusive borrow: `x` must not be
  reachable through a shared reference, and `x` is unusable while the method
  value is live (NLL: until its last use).
* Interface method values (`s.Area`, `r.Scale` for `r mut[Shape]`) borrow
  the interface value; `&s.Area` moves an owned interface into the closure.
  A method value of a borrowed interface keeps the original borrow (it does
  not point at the `ref[I]` variable).
* Owning method values of a receiver reached through a reference are
  rejected unless the receiver type is Copy (it would move out of a borrow).
* Methods returning references cannot be method values (0004: function
  values cannot return references; since M10 they can, but this
  restriction remains, 0008-lifetimes.md). `Drop` cannot be used as a value.
* Method expressions (`T.M`, `(*T).M`) remain unsupported.

## Examples

Since M53 user code is Go: receivers are inferred (`func (c *Counter)
Inc()` lowers to `func (c mut[Counter]) Inc()`), and `x.M` is a
borrowing method value. A method value that outlives its statement
(returned, stored in a field, element or map entry, sent, appended)
becomes `&x.M`, and `go v.M(...)` of a Go value receiver becomes `go
(&v.M)(...)` (M57, 0044 decisions 4-5); elsewhere `&x.M` is written
only in the escape-hatch dialect (a `//go:build gbc` file).

Accepted (Go):

```go
type Counter struct{ N int }

func (c *Counter) Inc()     { c.N++ }
func (c *Counter) Get() int { return c.N }

func twice(f func()) { f(); f() }

func main() {
	c := Counter{}
	twice(c.Inc)            // borrows c mutably for the call
	fmt.Println(c.Get())    // 2
	get := c.Get            // shared borrow of c
	fmt.Println(get(), c.N) // reads are fine: 2 2
}
```

Rejected (Go; `gbc check`):

```go
c := Counter{}
inc := c.Inc
c.N = 5
inc()
// main.go:12:8: error[translate]: cannot translate: cannot assign to c.N because it is borrowed; a view or borrow of c.N is still used later (Go shares the data; reorder so the borrow ends first, or copy the data explicitly in Go)

type Button struct{ OnClick func() }

c := Counter{}
b := Button{OnClick: c.Inc}
b.OnClick()
fmt.Println(c.N)
// main.go:13:23: error[translate]: cannot translate: c.Inc would be an owning method value with its own copy of c, where Go's method value shares c with the code after it (line 15), and one of them changes it: call c.Inc(...) where it is needed, or keep c in a variable only the method value uses
```

The second is stored, so it becomes the owning `&c.Inc` (M57), which
copies the Copy `c`; Go's method value shares `c` through the pointer
receiver, and `fmt.Println(c.N)` would see the difference (0 instead
of 1), so the translator rejects it. Without the later read of `c` it
is accepted. In the escape-hatch dialect the copy is explicit:

```go
//go:build gbc

inc := &c.Inc             // the owning closure gets its own copy of c (Counter is Copy)
inc()
b := Button{OnClick: inc} // OnClick *func(): stored like any owning closure

func f(r ref[Counter]) { g := r.Inc }  // error[mutability]: mut receiver through a shared reference
type S struct{ name string }
func (s S) Hello() {}
h := S{}.Hello // error[type]: by-value receiver of non-copyable type S
```

## Representation

A method value is an ordinary closure (0004) whose lifted function (a
"thunk", named `T.M-fm`) takes the receiver as its single capture and calls
the method. For interface receivers the borrowing environment stores the
`{data, vt}` pair itself rather than a pointer to the variable holding it.

## Compatibility impact

Go method values translate unchanged when stored in `func` parameters or
locals; values stored in fields or returned need `&x.M` and `*func` types,
and then own the receiver (Go would share it through a pointer receiver).

## Unresolved questions

* Method expressions `T.M` with an explicit receiver parameter.
* Owning method values that share the receiver (needs shared ownership).
