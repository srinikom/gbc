# 0005 — Interfaces

Status: accepted (M8). Builds on 0001 (ownership), 0003 (views), 0004
(closures).

## Motivation

A Go interface value is a pointer to some value plus its dynamic type; the
GC keeps the value alive. GBC provides the same two forms it has for
closures: **owned** interface values that own a heap value and destroy it,
and **borrowed** interfaces (`ref[I]`, `mut[I]`) that point at a value owned
elsewhere. Because the concrete receiver kinds are invisible through an
interface, the interface itself declares which methods may mutate.

## Declaring interfaces

User code (Go since M53) declares interfaces as Go does. The translator
marks a method **mutating** when an implementation in the package
writes its receiver; `//gbc:mut` marks one whose implementations are
in other packages (0040, M48 T12):

```go
type Shape interface {
	Area() float64 // shared: callable through any interface value
	//gbc:mut
	Scale(f float64) // mutating: needs exclusive access
}

type Named interface {
	Shape // embedding
	Name() string
}
```

`gbc translate` reports the inferred GBC form, which is what the rules
below are stated in:

```
main.go:3: type Shape interface { Area() float64; Scale(mut, f float64) }
main.go:9: type Named interface { Shape; Name() string }
```

* A method is **mutating** if its parameter list starts with the marker
  `mut`: `Inc(mut)`, `Scale(mut, f float64)`, or `Write(_ mut, p view[byte]) int`.
  The marker is valid Go syntax, so the standard parser keeps working.
  (Since M53 the marker is written by hand only in the escape-hatch
  dialect, a `//go:build gbc` file; Go input gets it from inference or
  `//gbc:mut`.)
* Embedded interfaces contribute their methods; duplicate names with
  different signatures are errors. Type-set elements (`~int`, unions) are
  unsupported (since M21 they are allowed in constraints only,
  0023-generics.md).
* Predeclared: `error` (`interface { Error() string }`) and `any`
  (`interface{}`).
* Methods cannot be declared on interface types.

## Implementation (method sets)

A concrete type `T` implements `I` if for every method `m` of `I`, `T` has a
method `m` with an identical signature and a compatible receiver:

| Interface method | accepted receivers on `T` |
|---|---|
| shared | `ref[T]`; by value if `T` is Copy |
| mutating | `mut[T]`, `ref[T]`; by value if `T` is Copy |

By-value receivers of non-Copy types cannot implement interface methods
(calling one would move the value out of the interface). Every type
implements `any`.

## Owned interface values (`I`)

* Created **only from a box**: `var s Shape = &Circle{R: 1}`, or from any
  `*Circle`; the box moves into the interface (no copy, no hidden
  allocation). A plain value `Circle{1}` is rejected with a suggestion
  (since M17 booleans, numbers and strings are boxed implicitly,
  0019-variadics.md).
  A `nil` box yields a `nil` interface (Go's "typed nil" is not
  reproduced).
* Move-only, `nil`-able, zero value `nil`; may be stored in fields, slices
  and returned. Compared only with `nil` (since M13.2, `error` values also
  compare with each other, by identity).
* Destroying an owned interface destroys the dynamic value (running `Drop`
  methods) and frees the box.
* Calling a shared method reads the value; calling a mutating method is an
  exclusive use of the interface variable.
* Conversion `I → J` (owned to owned) is allowed when every method of `J`
  is in `I` with the same signature, and every method that is mutating in
  `I` is also mutating in `J` (otherwise a shared `J` call could reach a
  `mut` receiver).
* Owned interface values are not cloneable, except those of an interface
  that embeds the predeclared `cloneable` marker: only cloneable types
  implement it, and `clone(i)` boxes a clone of the dynamic value
  (0039, M39).

## Borrowed interfaces (`ref[I]`, `mut[I]`)

* `&x` / `mut(x)` of any `T` implementing `I` converts to `ref[I]` /
  `mut[I]` (also `mut[T] → ref[I]`); no allocation, the data pointer is `&x`,
  and the usual loans apply.
* `&i` / `mut(i)` of an owned interface `i` borrow it; `ref[I] → ref[J]`
  follows the `I → J` rule.
* Through `ref[I]` only shared methods may be called; `mut[I]` allows all.
* `*r` of an interface reference cannot be written, moved or taken: the
  borrowed interface designates the dynamic value, not the variable holding
  it.
* Any value may be lent as `ref[I]` / `mut[I]`; the borrowed interface is
  neither Send nor Sync (its dynamic type is not known), so it cannot reach
  another goroutine ([0051](0051-borrowed-interface-send.md), M44).

## Type assertions and type switches (borrowing)

| Expression | Result |
|---|---|
| `x.(T)` with `x` an `I`, `ref[I]` | `ref[T]` (panics on mismatch) |
| `x.(T)` with `x` a `mut[I]`; `mut(i).(T)` | `mut[T]` |
| `x.(J)` (J an interface) | `ref[J]` / `mut[J]` |
| `v, ok := x.(T)` (shared only) | `ref[T]`, `bool`; on failure `v` refers to a static zero `T` (T must have a zero value) or a nil `J` |

The dynamic value of an interface is never itself a box, so `x.(T)` and
`x.(*T)` are the same assertion (Go code asserting `x.(*T)` keeps working;
the result is a `ref[T]` either way), and type switch cases may be written
either way.

Assertions on a temporary borrow it: `if v, ok := f().(T); ok { ... }`
works because temporaries of `if`/`switch` init statements live until the
end of the statement (0001 §4).

`switch v := x.(type)` binds `v` as `ref[T]`/`mut[T]` in single-type cases
and as the borrowed interface itself in `default`, multi-type and `nil`
cases. Results borrow from `x` exactly like `&x`. Moving the dynamic value
out of an owned interface is not supported yet.

Failed assertions panic with
`interface conversion: main.Shape is *main.Circle, not *main.Square`
(or `interface is nil, not ...`).

## `error`, `errors.New`, `fmt.Errorf`, printing

* `errors.New(s)` and `fmt.Errorf(format, args...)` (no `%w`) return an owned
  `error` whose dynamic type is an internal string-holding struct defined in
  a GBC source prelude.
* `fmt` prints an interface's dynamic value; `nil` prints `<nil>`. Values
  with an `Error() string` or `String() string` method are printed with it
  (`Error` first) for `%v`, `%s`, `%q` and the `Print` family — at any
  depth — following Go's method-set rule: a by-value method applies to
  values and references, a `ref` method only to references, boxes and
  interface values. Without such a method, a struct, array or slice inside
  an interface prints as `&{...}`, like the `*T` Go would store; scalars
  print plainly. (Go prints nested pointers as addresses; GBC always prints
  contents.)
* Dynamic type names in panic messages follow Go's `*T` form:
  `interface conversion: main.Shape is *main.Circle, not *main.Square`.
* `panic(err)` accepts interface values and prints them like `fmt`.

## Examples

Accepted (Go):

```go
type Shape interface {
	Area() float64
	Scale(f float64) // mutating: inferred from (*Circle).Scale
}

type Circle struct{ R float64 }

func (c *Circle) Area() float64   { return 3 * c.R * c.R }
func (c *Circle) Scale(f float64) { c.R *= f }

func total(shapes []Shape) float64 {
	t := 0.0
	for i := range shapes {
		t += shapes[i].Area()
	}
	return t
}

func grow(s Shape) { s.Scale(2) }

func area(s Shape) float64 { return s.Area() }

func main() {
	shapes := []Shape{&Circle{1}, &Circle{2}}
	grow(shapes[0])
	c := Circle{3}
	fmt.Println(total(shapes), area(&c)) // &c: borrowed, no allocation
	if k, ok := shapes[1].(*Circle); ok {
		fmt.Println(k.R)
	}
}
```

`gbc run` prints `24 27` and `2`, as `go run` does. `gbc translate
-emit-gbc` prints the inferred form:

```go
type Shape interface {
	Area() float64
	Scale(mut, f float64)
}

func (c ref[Circle]) Area() float64   { return 3 * c.R * c.R }
func (c mut[Circle]) Scale(f float64) { c.R *= f }

func total(shapes view[Shape]) float64 { ... }
func grow(s mut[Shape]) { s.Scale(2) }
func area(s ref[Shape]) float64 { return s.Area() }

func main() {
	shapes := []Shape{&Circle{1}, &Circle{2}}
	grow(mut(shapes[0]))
	c := Circle{3}
	fmt.Println(total(shapes[:]), area(&c))
	...
}
```

Rejected (Go; `gbc check`): an owned interface value cannot hold a
pointer into a value owned elsewhere.

```go
c := Circle{1}
shapes := []Shape{&c}
// main.go:17:20: error[translate]: cannot translate: cannot use &c (type ref[Circle]) as Shape value in slice literal: an owned interface value cannot be made from a reference; use ref[Shape] / mut[Shape], or move a box; Go pointers into a value's storage cannot outlive a borrow in GBC (return an index or a copy instead)
```

Go input lowers a value receiver to a `ref` receiver, so the second
rule below shows only in the escape-hatch dialect (a `//go:build gbc`
file), as do borrowed interface variables, which Go input gets only as
parameters. A value converted to an interface (`var s Shape =
Circle{1}`) is boxed implicitly and the interface records that it holds
a `Circle`, not a `*Circle`, so `fmt` prints `{1}` and `%T`
`main.Circle` (0043 decision 2, M61); only a value that holds borrowed
references is rejected:

```go
//go:build gbc

var s Shape = Circle{1}   // ok: boxed implicitly; prints {1}, %T main.Circle
var it any = Iter{xs[:]}  // error[type]: an interface value owns its value, and Iter holds borrowed references
func f(r ref[Shape]) { r.Scale(2) } // error[mutability]: mutating method through shared ref
type Bad struct{ s string }
func (b Bad) Area() float64 { ... } // Bad does not implement Shape: by-value receiver of non-copyable type
c := Circle{1}
r := ref[Shape](&c)
c.R = 2                   // error[borrow]: c is borrowed
```

(docs/limitations.md, "Go input cannot state these GBC constructs".)

## Representation

`{data, vtable}` for owned and borrowed interfaces alike (`ref[I]` is a copy
of the pair, not a pointer to it). A vtable holds a pointer to the dynamic
type's descriptor (id, name, destructor, formatter) followed by one adapter
per interface method in method-name order. Conversions to other interfaces
and assertions to interface types index a per-target table by type id; the
whole program (all packages) is compiled to one C file, so all tables are
generated statically.

## Compatibility impact

Go code using interfaces with pointer receivers translates mechanically:
pointer receivers become `ref[T]`/`mut[T]`, methods that mutate are marked
`mut` in the interface, `&T{...}` values stay as they are, and
`x.(*T)` assertions keep their spelling. Values stored in interfaces by
value (`var s Shape = Circle{1}`) need `&`. Since M17 booleans,
numbers and strings are boxed implicitly, so `[]any{1, "a"}` works
(`0019-variadics.md`). Comparison of
interface values (other than `error` values) and `errors.As` are
unavailable; `errors.Is` exists since M13.2 (0014-stdlib.md).

## Unresolved questions

* Consuming assertions (`take` the dynamic value out of an owned interface).
* Interface equality on dynamic values.
* Error wrapping (`%w`, `errors.Is/As`) — M13. (M13.2 added `errors.Is`;
  `%w` and `errors.As` remain open.)
* Avoiding the box for small values (escape analysis may place it on the
  stack when the interface does not escape).
