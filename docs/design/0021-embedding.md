# 0021 — Struct embedding

Status: implemented (M19). Builds on 0001 (moves, partial moves), 0002
(borrows of places), 0005 (interfaces), 0006 (method values), 0014
(`fmt`).

## Motivation

Embedding is how Go composes types: a struct gains another type's fields
and methods (`type Service struct { Logger; *Counter }`) and, through
them, satisfies interfaces. GBC rejected embedded fields, and the
translator flattened them into named fields and spelled out every
promoted selector, which broke programs that satisfy an interface
through a promoted method.

## Semantics

* An embedded field is an ordinary field whose name is its type's name:
  `T` (an owned value), `*T` (an owning box of a named non-interface
  type) or `I` (an owned interface value). `pkg.T` is named `T`.
  A predeclared basic type or a box of one (`int`, `*string`) may be
  embedded too and promotes nothing (M22, docs/design/0024-go-compat-gaps.md
  decision 5). Embedding a pointer to an interface or an unnamed type is
  rejected.
* **Promotion.** `x.f` where `x`'s type declares no field or method `f`
  looks for `f` in embedded fields, breadth-first. The shallowest depth
  wins; two candidates at that depth are an error (`ambiguous selector
  x.f`), as in Go. A field or method declared at a shallower depth hides
  deeper ones (`Rect.Sum` hides `Point.Sum`, which remains reachable as
  `r.Point.Sum()`).
* **A promoted selector is an explicit path.** The checker rewrites
  `x.f` to `x.T.f` (through as many embedded fields as needed). Moves,
  borrows and initialization are therefore checked on the real place:
  `q.Bump()` mutably borrows `q.P` only, so it conflicts with a borrow
  of `q.Y` (a field of `q.P`) but not with one of the sibling `q.Z`.
  Diagnostics name the explicit path (`q.P.Y is borrowed here`).
* Through an embedded box the path dereferences the box: a nil box
  panics with Go's nil-dereference message, which `recover` can catch.
* **Method sets.** A struct satisfies an interface through promoted
  methods with the same rules as for its own methods: a `mut[T]` method
  needs a `mut`-marked interface method; a by-value method needs `T` to
  be copyable. An embedded interface's methods are promoted with their
  `mut` marking. The method table's entry is a trampoline that follows
  the path (checking boxes and embedded interfaces for nil) and calls
  the embedded method.
* `fmt` uses a promoted `Error` or `String` method as Go does, including
  Go's `%!v(PANIC=String method: …)` when the path hits a nil box.
* Promoted methods can be used as method values (`f := s.Area`); the
  method value borrows the embedded field.
* **Destruction.** `Drop` is never promoted: the outer type has a
  destructor only if it declares one, and `x.Drop()` stays an error. An
  embedded field is destroyed like any other field, in declaration order,
  after the outer type's own `Drop` (if any).
* **Moves.** An embedded field can be moved out (`b := h.Base`), leaving
  the outer value partially moved until it is reassigned, like any field.
* Composite literals name an embedded field by its type name
  (`Shape{Point: Point{1, 2}}`) or use positional elements.

Go (since M53; receivers are inferred, `gbc translate` prints `func (p
mut[Point]) Move(dx int)` and `func (n ref[Named]) String() string`):

```go
type Point struct{ X, Y int }

func (p *Point) Move(dx int) { p.X += dx }

type Named struct{ s string }

func (n *Named) String() string { return "name:" + n.s }

type Shape struct {
	Point
	*Named
	Kind string
}

func main() {
	s := Shape{Point{1, 2}, &Named{"a"}, "sq"}
	s.Move(5)    // s.Point.Move(5): borrows s.Point only
	k := &s.Kind // fine at the same time as a borrow of s.X
	x := &s.X
	*k += "!"
	fmt.Println(s, *x) // name:a 6, through the promoted String
}
```

## Rejected examples

Go (`gbc check`):

```go
type P struct{ X, Y int }

func (p *P) Bump() { p.X++ }

type Q struct{ P }

q := Q{}
y := &q.Y
q.Bump()
fmt.Println(*y)
// main.go:14:2: error[translate]: cannot translate: cannot borrow q.P as mutable because it is also borrowed as shared; a view or borrow of q.P is still used later (Go shares the data; reorder so the borrow ends first, or copy the data explicitly in Go)
```

The type errors below are Go's own, reported by go/types in its words
for Go input (0040, M53 P8); GBC's checker reports them, as shown, in
the escape-hatch dialect (a `//go:build gbc` file), as does the move of
an embedded field, which Go input copies:

```go
//go:build gbc

type Both struct{ A; B }    // both declare X and M
_ = b.X                     // error[type]: ambiguous selector b.X
type BadBox struct{ *I }    // error[unsupported]: pointer to interface type I is not supported
type Dup struct{ A; A int } // error[type]: duplicate field A

r := o.R
_ = o.ID()                  // error[move]: use of moved value: o.R
```

## Implementation

* Types (`internal/types/embed.go`): `Field.Embedded`; `embedPath`
  (breadth-first by depth, ambiguity, cycle guard); `PromotedMethod`
  (path plus either a `*Func` or an embedded interface and method
  index); `promote` rewrites the selector's `X` into the explicit
  `ast.SelectorExpr` chain, recording field indices and types, and is
  called from field selection and method calls. `Implements` and
  `FmtPromoted` consult promoted methods.
* IR and the borrow checker are unchanged: they see ordinary field
  projections.
* Codegen: `methodTramp` builds the receiver pointer along the path for
  promoted methods (boxes nil-checked, embedded interfaces called through
  their method table); `fmt` calls promoted `Error`/`String` through the
  same trampoline.
* Translator: embedded fields and promoted selectors are kept as
  written (the flattening pass was removed).

## Tests

* `testdata/run/embed.go` (`// gocompat`): promoted fields and methods,
  shadowing by depth, embedded interfaces, interface satisfaction,
  `%v`/`%+v` and promoted `String`, method values.
* `testdata/gbcsyntax/run/embed_own.go`: boxed embedded fields, promoted `mut`
  methods, disjoint borrows, destruction order, moving an embedded box
  out, embedded `error`, nil boxes in `fmt` and interface calls.
* `testdata/gbcsyntax/fail/embed_types.go`, `testdata/fail/embed.go`.
* `testdata/translate/embed.go`: an interface satisfied through a
  promoted pointer-receiver method and an embedded interface.

## Unresolved questions

* Embedding basic types (`struct{ int }`) arrived with M22 (0024).
  (Borrowing structs embed normally, `Labeled[a] struct{ Span[a]; n int }`,
  and their lifetimes are checked as for named fields.)
* Interfaces embedded in interfaces were already supported (0005); this
  milestone does not change them.
