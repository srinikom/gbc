# 0023 — Generics

Status: implemented (M21). Builds on 0001 (ownership), 0005 (interfaces),
0008 (lifetimes), 0013 (packages), 0014 (stdlib).

## Motivation

Go code uses type parameters for containers (`Stack[T]`, `Set[K]`) and
algorithms (`Map`, `Filter`, `Max`, `slices`/`cmp` style helpers). GBC
rejected every type parameter list except lifetimes, and the translator
refused generic Go programs.

## Semantics

### Declarations

* Generic functions `func F[T C, U D](...)` and generic types
  `type G[T C] struct{...}` (any type literal) use Go's syntax. Methods of
  a generic type name the receiver's parameters: `func (s mut[Stack[T]])
  Push(x T)`. Methods cannot declare their own type parameters (as in Go).
* M21: a declaration could not mix type parameters and lifetime
  parameters (`[T any, a lifetime]` was rejected). **Lifted by M24
  (0026):** lifetime parameters may follow the type parameters
  (`[T cmp.Ordered, a lifetime]`); only lifetimes before type parameters
  are rejected (Rejected examples).
* M21: constraints could not mention the declaration's type parameters
  (`[T interface{ Less(T) bool }]` was rejected as unsupported).
  **Lifted by M24 (0026):** they may (Limitations, below).

### Constraints

| constraint | type arguments allowed |
|---|---|
| `any` | every owned type |
| `comparable` | booleans, numbers, strings and named types of them (GBC's `==`: 0005) |
| `copyable` (new, predeclared) | implicitly copyable types (`IsCopy`: no destructor, no owned storage) |
| `zeroable` (predeclared, M94, 0072 decision 9) | types with a zero value (`Zeroable`: no destructor, no reference; strings, slices, maps, nil-able boxes and closures, structs and arrays of them) |
| `~int \| float64 \| ...` | the listed types (`~T`: every type whose underlying type is `T`) |
| interface with methods | types implementing the methods (with GBC's receiver rules: a `mut[T]` method needs a `mut`-marked interface method) |

Interfaces may combine elements (`interface{ ~int; String() string }`),
embed constraints (`interface{ Number; comparable }`, intersecting their
type sets), and appear inline (`[T ~int | ~float64]`). An interface with a
type set, `comparable`, `copyable` or `zeroable` is a *constraint*: it cannot be the
type of a variable, field or parameter (`cannot use Number as a type`).

`cmp` (new stdlib package) provides `Ordered` (the integer types, float64
and string; float32 since M88, 0056), `Less` and `Compare`.

### Type arguments

* Type arguments must be **owned** types: references, views, borrowing
  closures (`func` values), borrowing structs and other lifetime-carrying
  types are rejected (`type arguments must be owned types`). A generic body
  therefore never needs lifetimes for its type parameters; references to
  `T` are written as `ref[T]`/`mut[T]`/`view[T]` in the generic code.
* Instantiation is explicit (`Max[int64](a, b)`, `Stack[string]`) or
  inferred from the call's arguments, as in Go: typed arguments are
  unified with the parameter types (through `[]T`, `[N]T`, `map[K]V`,
  `*T`, `chan T`, `func(T) U`, `ref[T]`, `mut[T]`, `view[T]`, `mutview[T]`
  and generic type instances), then untyped constants take their default
  type (`Max(1, 2.5)` is `Max[float64]`). Partial explicit lists are
  completed by inference. `cannot infer T` otherwise.
* Generic functions can only be called: `f := F[int]` is rejected (wrap
  the call in a function literal).

### Ownership in generic code

A generic body is checked **once, at its definition**, for every type
argument the constraint admits — so a generic declaration that compiles
is correct for all its instantiations, and errors point at the generic
code, not at a use. Checking uses *archetypes*:

* For `any` (and method-only constraints), `T` behaves like an unknown
  type that **may have a destructor**: not copyable, no zero value, not
  cloneable, not comparable. Values of type `T` move; `var z T` does not
  initialize `z`; `take` and `clone` are unavailable.
* `copyable` makes `T` copyable (and zeroable).
* `zeroable` gives `T` a zero value (`var z T`, `make([]T, n)`, `take`,
  `new(T)`) without making it copyable: values still move, and `clone`
  stays unavailable (0072 decision 9 (B), M94).
* For a type set, the body is checked once per class of underlying type
  in the set (boolean, signed, unsigned, float, string, other), so
  `[T ~int | ~string]` code must be valid both for an integer type and
  for an owned string. `comparable` is checked as a boolean and as a
  string.
* Method constraints give `T` exactly the constraint's methods, with the
  receivers the interface declares (`ref`, or `mut` for `mut`-marked
  methods).

```go
func Dup[T any](x T) (T, T) { return x, x }   // error[move]: use of moved value: x

func Zero[T any]() T {
	var z T
	return z  // error[init]: use of possibly uninitialized z (type parameter T may stand for a type with a destructor, ...)
}

func First[T any](xs []T) T {
	return xs[0]  // error[move]: cannot move out of element xs[_] of a slice or array (type parameter T ... borrow it instead)
}

func Keep[T copyable](x T) (T, T) { return x, x }   // ok
func Sum[T ~int | ~float64](xs []T) T {             // ok: both classes are Copy
	var s T
	for _, x := range xs {
		s += x
	}
	return s
}
```

The block above is the GBC form (the escape-hatch dialect, a `//go:build
gbc` file, writes it). Go input (since M53) writes `any`, and the
translator infers `copyable` for a type parameter whose values the body
copies (a range loop copying `T` elements out of a slice included), and
`zeroable` for one whose values it only zero-initializes (`var z T`,
`make([]T, n)`; since M94, 0072 decision 9 (B)), so the same functions
are accepted, and a type argument outside the inferred constraint is
rejected at the call:

```go
func Dup[T any](x T) (T, T) { return x, x } // copies x: T is inferred copyable

func Zero[T any]() T {
	var z T
	return z
}

func First[T any](xs []T) T {
	return xs[0]
}

type Number interface{ ~int | ~float64 }

func Sum[T Number](xs []T) T {
	var s T
	for _, x := range xs {
		s += x
	}
	return s
}

type Stack[T any] struct{ items []T }

func (s *Stack[T]) Push(x T) { s.items = append(s.items, x) }

func main() {
	a, b := Dup(1)
	fmt.Println(a, b, Zero[int](), First([]int{7}), Sum([]float64{1, 2.5})) // 1 1 0 7 3.5
	var st Stack[string]
	st.Push("x")
	fmt.Println(len(st.items)) // 1
}
```

`gbc translate -emit-gbc` prints `func Dup[T copyable](x T) (T, T)`,
`func Zero[T zeroable]() T` (`Zero[string]()` is accepted), `func First[T copyable](xs view[T]) T`,
`func Sum[T Number](xs view[T]) T` and `func (s mut[Stack[T]]) Push(x
T)`. With `type Res struct{ b []byte }`, `Dup(Res{})` is rejected:

```
main.go:10:10: error[translate]: cannot translate: Res does not satisfy copyable (type argument for T of Dup): Res is not implicitly copyable
```

and a body that moves where Go copies says so with `//gbc:move` (0040),
which keeps `T` `any` and makes the second use GBC's error:

```go
func Dup[T any](x T) (T, T) {
	//gbc:move
	y := x
	return x, y // main.go:10:2: error[translate]: use of moved value: x (moved at line 9, //gbc:move)
}
```

Operators follow the type set: `+` needs every type of the set to support
it, `==` needs `comparable` (or a type set of comparable types), `<`
needs an ordered type set. A `T` constrained by `any` supports no
operators.

### Instances

Each distinct instantiation (`Stack[int]`, `Map[int,string]`) is a
separate, fully checked copy of the declaration: its body is
type-checked, lowered, borrow checked, destroyed and compiled exactly like
hand-written code for those types (monomorphization: no dictionaries, no
boxing, no run-time type information). A destructor of a generic type
(`func (b mut[Box[T]]) Drop()`) is the destructor of every instance;
fields of type `T` are destroyed after it, as for any struct.

Errors that only show up in a specific instance (none should, given the
definition check, but errors in the instantiating arguments can) carry a
note `in F[int] (instantiated here)`. When the generic declaration itself
has errors, its instances are not re-checked (no duplicate reports).

Instantiation is bounded: type arguments nested more than 16 deep
(`F[T]` calling `F[[]T]`) are reported as an instantiation cycle; a
generic type containing itself by value is an invalid recursive type, as
for other types.

## Rejected examples

GBC form (`gbc check -lang=gbc`; in Go input most of these are go/types'
errors in its own words, and `Keep`/`copyable` is inferred as above):

```go
var n Number                  // error[type]: cannot use Number as a type: it is a constraint ...
_ = Sum([]string{"a"})        // error[type]: string does not satisfy Number (...): string is not in the type set
_ = Keep(Res{1})              // error[type]: Res does not satisfy copyable (...): Res is not implicitly copyable
_ = Id(&x)                    // error[type]: cannot use ref[int] as type argument for T of Id: type arguments must be owned types ...
_ = Zero()                    // error[type]: in call to Zero, cannot infer T
f := Id[int]                  // error[unsupported]: generic function Id can only be called ...
var b Box                     // error[type]: cannot use generic type Box without instantiation
func Fwd[T any](x T) T { return NeedsNum(x) } // error[type]: T does not satisfy Number (...)
func Both[a lifetime, T any](x ref[T, a]) {}   // error[type]: lifetime parameters must follow type parameters (0026; before M24 every mix was rejected)
```

## Compatibility impact

Generic Go code that copies values of an unconstrained `T` (`for _, x :=
range xs` over `[]T`, `return xs[i]`, `m := xs[0]`, `var zero T; return
zero`) does not compile: in GBC a `T` may own resources. Constrain `T`
(`copyable`, a numeric type set) or borrow (`for i := range xs { use(&xs[i])
}`, return `ref[T]`). Note that `comparable` and `cmp.Ordered` include
`string`, which GBC strings own: such code must be valid for an owned
string. Go code with `comparable` keys that are structs or arrays does not
instantiate (GBC's `==` is defined on basic types only).

The translator keeps type parameters and constraints, and infers borrows
for generic parameters as for others (a read-only `x T` becomes `x
ref[T]`, a read-only `[]T` a `view[T]`); calls of instances are adapted
from the generic declaration (`c.Add(&k)` even when `K` is `int`). A copy
of a type parameter value is translated as `clone(...)` when every type of
its type set is basic (and for `comparable`), and otherwise reported.

## Implementation

* Types (`internal/types/generics.go`): `GenericFunc`/`GenericType` on
  `Func`/`TypeName`, `TParam`, `Constraint`, `Term`; interface types gain
  `Terms`/`HasTerms`/`NeedComparable`/`NeedCopyable`.
* An instance is a deep copy of the declaration's syntax (`cloneAST`,
  positions kept) checked in a scope that binds each type parameter name
  to its argument (`TypeName.Alias`). Instances are memoized per generic
  by type-argument identity; their bodies are queued and checked after the
  package's own bodies (`drainPending`), each in its declaring package
  (cross-package instantiation switches the checker's package context).
* Archetypes are `TypeName`s with `Archetype` set (opaque struct or a
  class representative as underlying type, constraint methods, and a
  synthetic `Drop` for `any`). Archetype instances are lowered and borrow
  checked like others but excluded from code generation. Constraint
  satisfaction for archetype arguments (generic code calling generic
  code) is checked by implication between constraints.
* Instance names (`Stack[int]`, `Map[int,string]`) are used in
  diagnostics; C names are derived from them by the usual sanitizing.
* Borrow checking runs archetype instances first and skips the other
  instances of a generic declaration that failed.

## Cost

Monomorphization: each instance is compiled separately, so code size
grows with the number of distinct instantiations, and an instance runs as
fast as hand-written code for its types. `bench/generics.go` (generic
heapsort for three element types, map/filter/reduce with closures, a
generic vector type; same source for both compilers) — see PROGRESS.

## Limitations / unresolved questions

* Borrowing generics: since M24 (0026) a generic declaration may declare
  lifetime parameters after its type parameters
  (`type Iter[T any, a lifetime]`); `ref`-typed type arguments remain
  rejected.
* Since M24 (0026), constraints may refer to type parameters
  (`[S ~[]E, E cmp.Ordered]`, `[T Lesser[T]]`) and core types are
  inferred from them, as in Go.
* Since M28 (0029), generic functions are function values: explicit
  instances (`f := Show[int]`) and, as in Go, instances inferred from the
  target function type (`apply(xs, Max)`, `Map(xs, Show)`); the instance
  is the compiled function calls use. A generic function with lifetime
  parameters cannot be one. Generic methods and generic type aliases are not supported. (Embedding an instance works as in Go: `struct{
  Pair[int, float64] }` has a field named `Pair`.)
* Since M38 (0033), a generic function or method may declare local types
  that use its type parameters (`type pair struct{ a, b T }`); each
  instance has its own type, printed by `%T` with the instance's type
  arguments (`main.pair[int]`), as in Go. Local types cannot declare
  type parameters themselves (Go's rule).
* Type sets cannot contain interfaces; `float32` does not exist in GBC.
* `fmt` `%T` prints instance names as Go does (`main.Pair[int,string]`,
  since M22, docs/design/0024-go-compat-gaps.md).

## Tests

* `testdata/run/generics.go` (`// gocompat`): functions and types,
  `cmp`, inference (untyped constants, function literals, explicit and
  partial), named types in type sets, recursion, methods, interfaces
  satisfied by instances.
* `testdata/gbcsyntax/run/generics_own.go`: destructors of values in generic
  containers (lists, options, stacks), `mut`/`ref` receivers, `copyable`.
* `testdata/pkgs/run/generics` (`// gocompat`): cross-package generic
  functions and types, unexported generic helpers.
* `testdata/gbcsyntax/fail/generics_types.go`, `testdata/fail/generics.go`:
  constraint, instantiation and inference errors; ownership errors
  reported at the definition.
* `testdata/translate/generics.go`: a Go program with a generic stack
  and counter (pointer receivers) translated to GBC.
