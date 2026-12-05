# 0029 — Generic function values

Status: implemented (M28, 2026-11-16). Builds on 0023 (generics), 0006
(closures and function values), 0026 (borrowing generics).

## Motivation

Generic functions can only be called (0023). Go code that passes an
instance as a value (`apply(xs, Show[int])`, `f := Max[float64]`, or a
plain `Show` where a `func` type is expected) is rejected with "generic
function values are not supported; wrap the call in a function literal".
M24 split this out (queued as M28).

## Decisions

1. **Explicit instances are function values.** `G[A1, ..., An]` in a
   value position (not called) denotes the instance `G[A1, ..., An]` as
   an ordinary function value of its instantiated signature, exactly like
   the name of a non-generic top-level function (0006: no captured state,
   freely copyable). The instance is the one calls use: one compiled
   function per type-argument list (0023's monomorphization), created at
   the first use, call or value.
2. **Inference from the target type**, as in Go: a generic function used
   as a value without (all of) its type arguments, where the context has
   a function type (a typed variable or field, an assignment to one, an
   argument for a `func`-typed parameter, a return value, a composite
   literal element), gets the missing type arguments by unifying its
   signature with that function type (Go's rule, reusing 0023's
   unification). No target type, or a target that does not determine
   every type parameter, is an error. Go itself does not infer in
   composite literal elements or `append`'s arguments; GBC does (a
   superset: Go code never relies on it). In a generic call, a generic
   function argument is inferred last, as in Go: the parameter types the
   other arguments fixed instantiate it, and its signature binds the
   remaining type parameters (`Map(xs, Show)` gets `U` from
   `Show[T]`'s result).
3. **Inside generic code** `G[T]` with the enclosing type parameter `T`
   is an instance per instance of the enclosing declaration; the
   archetype check (0023) checks it once with `T`'s archetype.
4. **Method values of generic types' instances** (`s.Push` for
   `s Stack[int]`) are method values as in 0006; generic methods do not
   exist (Go has none).
5. **Lifetime parameters.** A generic function that declares lifetime
   parameters (0026) cannot be used as a value: function types carry no
   lifetime parameters (0008), so the result's lifetime would be lost.
   Elided signatures (`func(ref[T]) string`) are fine.
6. **Translator:** passes these forms through (Go syntax is unchanged).

## Accepted examples

Go (since M53):

```go
func Show[T any](x T) string { return fmt.Sprint(x) }

func Map[T, U any](xs []T, f func(T) U) []U {
	out := []U{}
	for i := range xs {
		out = append(out, f(xs[i]))
	}
	return out
}

type Stack[T any] struct{ items []T }

func (s *Stack[T]) Push(v T) { s.items = append(s.items, v) }

func main() {
	f := Show[int]
	fmt.Println(f(3)) // 3
	ids := []int{1, 2}
	names := Map(ids, Show[int])     // explicit instance as an argument
	var g func(string) string = Show // inferred: Show[string]
	fmt.Println(names, g("w"))       // [1 2] w
	var s Stack[int]
	push := s.Push // method value of Stack[int]
	push(4)
	fmt.Println(s.items) // [4]
}
```

`gbc translate` reports `func Map(xs view[T], f func(T) U) []U` and
`func (s mut[Stack[T]]) Push(v T)`. A function type with a borrowed
parameter (`func(ref[T]) string`) has no Go form (docs/limitations.md,
"Go input cannot state these GBC constructs"); the forms below are the
escape-hatch dialect (a `//go:build gbc` file):

```go
//go:build gbc

func Show[T any](x ref[T]) string { return fmt.Sprint(*x) }
func Map[T, U any](xs view[T], f func(ref[T]) U) []U { ... }

f := Show[int]                              // func(ref[int]) string
fmt.Println(f(&3))                          // 3
names := Map(ids[:], Show[int])             // explicit instance as an argument
var g func(ref[string]) string = Show       // inferred: Show[string]
labels := Map(words[:], Show)               // inferred from Map's parameter after T is known
type Stack[T any] struct{ items []T }
push := s.Push                              // method value of Stack[int]
```

## Rejected examples

GBC form (escape-hatch dialect; in Go input `f := Show` is go/types'
error in its own words, 0040 P8):

```go
f := Show                                   // error[type]: cannot use generic function Show without instantiation
var h func(int) string = Show               // error[type]: cannot use generic function Show as func(int) string value (Show's parameter is ref[T])
func Tag[T, U any](x ref[T]) string
var t func(ref[int]) string = Tag           // error[type]: cannot use generic function Tag as func(ref[int]) string value: cannot infer U
func First[T any, a lifetime](xs view[T, a]) ref[T, a]
p := First[int]                             // error[unsupported]: generic function First has lifetime parameters and cannot be used as a value (function types carry no lifetime parameters)
```

## Ownership invariants

* An instance used as a value is a plain function value: it captures
  nothing, owns nothing and is Copy; calls through it follow the
  instance's parameter modes exactly as direct calls do.
* Instances are the same code calls use, so their borrow checking is
  0023's (the archetype check plus per-instance checking).

## Compatibility impact

Additive: programs that were rejected now compile. Go code using
explicit instances and target-type inference compiles unchanged where its
signatures are already GBC signatures (borrowed parameters).

## Unresolved questions

* Function types with lifetime parameters (would allow decision 5's
  case).
* (Resolved in M28 T2) inference from later arguments in one call:
  Go's order, generic function arguments last (decision 2).

## Implementation (M28)

* Checker (`internal/types/generics.go`): `genericFuncValue` handles
  `F`, `pkg.F`, `F[A...]` and `pkg.F[A...]` in value positions;
  `inferFromTarget` unifies the declared signature with the target
  (`checker.valueHint`, set by `expr0` for identifiers, selectors and
  index expressions) and names the parameter or result that differs;
  `inferFromGenericArg` is the generic-call step. The instance is
  recorded in `Info.FuncVals` under the base identifier;
  `Info.FuncValue(e)` resolves all forms for lowering, which emits the
  same `FuncValue` as for a non-generic function.
* Translator: functions and methods used as values keep Go's owned
  parameter modes (0016).

## Tests

* `testdata/run/generic_func_values.go` and `generic_func_infer.go`
  (`// gocompat`, also in `TestTranslateCorpus`): explicit and inferred
  instances in every Go target position, generic code passing `G[T]` on.
* `testdata/run/generic_func_values_own.go`, `generic_func_infer_own.go`
  and `generic_method_values.go`: owning storage (struct fields,
  slices, composite literal elements, `append`), method values of
  `Stack[int]`, `Pair` and a borrowing `Window[T, a]`; Go twins recorded.
* `testdata/fail/generic_method_values.go`; in GBC syntax (M53 T6),
  `testdata/gbcsyntax/fail/generic_func_values.go`, `generic_func_infer.go`,
  `generic_method_values_gbc.go`, `generics_types.go`.
* `TestGenericValueInstances`: one C function per instance whether it
  is called, used as a value, or both.
* `testdata/translate/generic_values.go`.
