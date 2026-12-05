# 0019 — Variadic functions

Status: implemented (M17). Builds on 0001 (moves), 0003 (views), 0005
(interfaces), 0014 (`fmt`).

## Motivation

Go code uses variadic functions for helpers (`sum(xs ...int)`), option
lists and, above all, `fmt`-style wrappers (`logf(format string, args
...any)`). GBC rejected them, and the translator rewrote each one into a
slice parameter plus a slice literal at every call.

## Decisions

1. **`...T` is a borrowed view.** A final parameter `xs ...T` has type
   `view[T]`: the callee reads the arguments and cannot keep them (it
   can `clone(xs)`). Rationale: a view needs no allocation, matches how
   Go's callee aliases `f(s...)`'s slice, and the borrow checker already
   understands views. The alternative — an owned `[]T` — allocates on
   every call and makes `f(s...)` move `s`, which surprises Go
   programmers.
2. **`f(a, b, c)` moves the arguments** (Copy values are copied) into a
   temporary array in the caller. The array lives until the end of the
   statement, like any temporary, and its elements are destroyed then —
   on normal completion and while unwinding. A view returned by the
   callee cannot outlive that statement (`temporary value dropped while
   borrowed`).
3. **`f(s...)` is a shared borrow of `s`** for the call (`s` may be a
   `[]T`, a `view[T]`, a `mutview[T]` or a borrow of a slice). `s` keeps
   its elements; the usual conflict rules apply (`addAll(mut(s), s...)`
   is rejected).
4. **Booleans, numbers and strings box implicitly** when converted to an
   interface type (`var x any = 1`, `logf("%d", n)`). They have no `&T{}`
   form, so `fmt` wrappers and `[]any{1, "a"}` were unusable. The box is
   owned by the interface value like any other; its dynamic type is the
   value's type (`int`, not `*int`), as in Go. Other values still need an
   explicit box (`&T{...}`), so struct allocations stay visible.
   *Amended by docs/design/0043-translator-corpus-gaps.md decision 2
   (M61): every value boxes implicitly and its interface records that it
   holds a `T`, not a `*T`, except a type parameter's value and a value
   that holds borrowed references.*
5. **Run-time formatting.** `fmt.Printf`/`Sprintf`/`Errorf`/`Fprintf`
   accept a non-constant format (a `string` or `ref[string]`), and every
   `fmt` printing function accepts a final `args...` operand that is a
   slice or view of interface values. Such calls are formatted by the
   runtime with Go's rules, including `%!d(MISSING)`, `%!z(int=7)` and
   `%!(EXTRA string=x)`. Constant formats with ordinary operands are still
   checked and compiled statically.

## Rules

Go (since M53):

```go
func sum(xs ...int) int { // xs is view[int]
	t := 0
	for _, x := range xs {
		t += x
	}
	return t
}

func logf(format string, args ...any) {
	fmt.Printf(format, args...) // run-time format, spread operands
}

func main() {
	xs := []int{1, 2, 3}
	fmt.Println(sum())        // empty view
	fmt.Println(sum(1, 2, 3)) // [3]int temporary, borrowed for the call
	fmt.Println(sum(xs...))   // borrows xs
	fmt.Println(sum(xs[1:]...))
	logf("%d %s\n", 1, "a")      // 1 and "a" are boxed into any
	var f func(...int) int = sum // function types keep ...T
	fmt.Println(f(4))
}
```

`gbc run` prints `0`, `6`, `6`, `5`, `1 a` and `4`, as `go run` does.
In the inferred form (`gbc translate -emit-gbc`) `logf` takes `format
ref[string]` and the call passes `&"%d %s\n"`.

* `...T` only on the final parameter (Go). `T` must be storable (no
  `ref`, `view` or borrowing closures), like a slice element.
* Variadic methods, function literals, function types and interface
  methods are supported; `func(...int)` and `func([]int)` are different
  types.
* `go f(1, 2)` and `defer f(1, 2)` on a variadic callee are rejected:
  the arguments' temporary array would not outlive the statement. Wrap
  the call in a function literal.
* `f(a, s...)` mixing is rejected (Go).
* A spread to `fmt` must be the only operand after the format and have
  interface elements (`[]any`), as in Go.

## Rejected examples

Go (`gbc check`):

```go
func addAll(dst *[]int, xs ...int) { *dst = append(*dst, xs...) }

s := []int{1}
addAll(&s, s...)
// main.go:9:13: error[translate]: cannot translate: cannot borrow s as shared because it is also borrowed as mutable
```

In the escape-hatch dialect (a `//go:build gbc` file; Go input clones
the string `xs[0]` where Go copies it, and needs no temporary to keep):

```go
//go:build gbc

func first(xs ...string) string { return xs[0] } // error[move]: cannot move out of xs[_], which is behind a view
addAll(mut(s), s...)  // error[borrow]: cannot borrow s as shared because it is also borrowed as mutable
v := keep(1, 2)       // error[lifetime]: temporary value dropped while borrowed
go sum(1, 2)          // error[unsupported]: go statement: sum is variadic ...
```

## Implementation

* Types: `Type.Variadic` on function types (part of identity),
  `Func.Variadic`; `paramType` resolves `...T` to `view[T]`;
  `variadicArgs` checks calls and records `CallInfo.Spread`.
* IR: `lowerArgs` builds the temporary array (`Aggregate` of `[n]T`)
  and a `SliceRef` of it, or a `SliceRef` of the spread operand.
* Boxing: `IsBoxable` types convert to interfaces through `newbox`;
  untyped constants take their default type first. `gbc_type` gained a
  `str` flag (Print's spacing rule) and boxed basic values are named
  without `*`.
* `fmt`: `Fmt.FormatOp`/`Fmt.Spread`; the code generator passes
  statically typed operands as `gbc_farg` (pointer, formatter thunk,
  type name) and the runtime (`gbc_fmt_dprintf`, `gbc_fmt_dprint`)
  parses the format and walks the operands and spread interfaces.
* Translator: a variadic parameter the function only reads stays `...T`
  and calls are left as written; one the body changes or keeps becomes
  an owned `[]T` with slice literals at the calls (the pre-M17
  translation). Booleans, numbers and strings are no longer boxed with
  generated `_box_T` helpers.

## Tests

* `testdata/run/variadic.go` (`// gocompat`): helpers, methods, function
  values, `fmt` wrappers with run-time formats including MISSING/EXTRA,
  spreads of `[]any`, boxed numbers in assertions and type switches.
* `testdata/run/variadic_drop.go`: argument arrays destroyed after the
  statement, during unwinding, spreads that borrow, boxes in `...any`.
* `testdata/gbcsyntax/fail/variadic_types.go`, `testdata/fail/variadic.go`,
  `testdata/gbcsyntax/fail/append_spread_types.go`.
* `testdata/translate/variadic.go`: both translations.

## Unresolved questions

* `%p` is not supported by either formatter (`%T`, `*` widths and
  precisions and the `#`/space flags arrived with M22,
  docs/design/0024-go-compat-gaps.md).
* Mutable variadic parameters (`...mut T`) are not provided: a callee that
  writes its variadic elements takes a `mutview[T]` parameter, and `gbc
  translate` maps such Go variadics to one (M22,
  docs/design/0024-go-compat-gaps.md decision 6). `f(g())` with a
  multi-value `g` works since M22 as well.
