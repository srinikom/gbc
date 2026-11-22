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

```go
type Shape interface {
	Area() float64             // shared: callable through any interface value
	Scale(mut, f float64)      // mutating: needs exclusive access
}
type Named interface {
	Shape                      // embedding
	Name() string
}
```

* A method is **mutating** if its parameter list starts with the marker
  `mut`: `Inc(mut)`, `Scale(mut, f float64)`, or `Write(_ mut, p view[byte]) int`.
  The marker is valid Go syntax, so the standard parser keeps working.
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

Accepted:

```go
type Shape interface {
	Area() float64
	Scale(mut, f float64)
}
type Circle struct{ R float64 }
func (c ref[Circle]) Area() float64      { return 3 * c.R * c.R }
func (c mut[Circle]) Scale(f float64)    { c.R *= f }

func total(shapes view[Shape]) float64 {
	t := 0.0
	for i := range shapes {
		t += shapes[i].Area()
	}
	return t
}

func grow(s mut[Shape]) { s.Scale(2) }

func main() {
	shapes := []Shape{&Circle{1}, &Circle{2}}
	grow(mut(shapes[0]))
	c := Circle{3}
	var r ref[Shape] = &c            // borrowed, no allocation
	fmt.Println(total(shapes[:]), r.Area())
	if k, ok := shapes[1].(Circle); ok {
		fmt.Println(k.R)
	}
}
```

Rejected:

```go
var s Shape = Circle{1}   // error[type]: interface values own a heap value; use &Circle{...}
func f(r ref[Shape]) { r.Scale(2) } // error[mutability]: mutating method through shared ref
type Bad struct{ s string }
func (b Bad) Area() float64 { ... } // Bad does not implement Shape: by-value receiver of non-copyable type
c := Circle{1}
r := ref[Shape](&c)
c.R = 2                   // error[borrow]: c is borrowed
```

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
