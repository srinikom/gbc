# 0024 — Go compatibility gaps

Status: implemented (M22, 2026-11-16). Builds on 0014 (`fmt`), 0019 (variadics), 0020
(named results), 0021 (embedding), 0016 (translator).

## Motivation

Four kinds of ordinary Go are rejected for no ownership reason; each shows up
in the unresolved questions of an earlier proposal:

| Go code | GBC today |
|---------|-----------|
| `fmt.Println(pair())`, `take(pair())` | `error[type]: multiple-value pair(...) in single-value context` (0020) |
| `fmt.Printf("%T %*d %#v", …)` | `error[type]: fmt.Printf format has unsupported verb %T` (0019, 0023) |
| `type T struct{ int; name string }` | `error[type]: embedded field type int must be a type name …` (0021) |
| `func scale(k float64, xs ...float64)` that writes `xs[i]`, called as `scale(2, s...)` | `gbc translate`: "s is used after it was moved" (0019's `...mut T`) |

## Decisions

1. **Multi-value call arguments.** `f(g())`, where `g` returns exactly what
   `f`'s parameters take (the trailing results fill a variadic parameter, as
   in Go), means `t1, …, tn := g(); f(t1, …, tn)` with the temporaries
   living until the end of the statement. Owned results move into the
   parameters (Copy results are copied); results `f` does not consume are
   destroyed at the end of the statement, also while unwinding. Reference
   results keep their loans, as for the results of one call (0008). This
   applies to functions, methods, function values, `go` and `defer`
   (whose operands are evaluated at the statement, as in Go; variadic
   callees stay rejected there, 0019), and to every `fmt` printing
   function: `fmt.Println(g())` prints the results as operands, and
   `fmt.Printf(g())` uses the first result as a run-time format (0019).
   A generic callee infers its type arguments from the results, as in Go.
   A deferred `fmt` call owns the results until it runs (its other
   operands are borrowed, 0022). Builtins (`append`, `clone`, `len`, …)
   do not accept it. The translator keeps the parameters of a function
   called as `f(g())` owned (they cannot borrow the results), and rejects
   the call when `f`'s variadic parameter must become an owned slice.
2. **`%T` prints GBC's spelling** of the operand's type. Types Go also has
   print as Go prints them (`int`, `main.P`, `*main.P` for a box, `[]int`,
   `map[string]int`, `main.Pair[int,string]`); GBC-only types print as
   written in GBC (`view[int]`, `ref[main.P]`, `mutex[int]`, `rc[main.Node]`,
   `*func() int`). An interface operand prints its dynamic type; a boxed
   basic value prints its value's type (`int`, 0019). A program in Go
   syntax prints Go's spelling of the types the translator inferred
   (`types.GoSourceName`; in `%T`, `%#v` and run-time panic messages):
   `ref[T]` and `mut[T]` print as `*T`, `view[T]` and `mutview[T]` as
   `[]T`, `rc[cell[T]]`, `arc[mutex[T]]` and `weak[cell[T]]` as `*T`, and
   an owning closure `*func()` as `func()`
   (`testdata/run/fmt_type_go_names.go`). The output of `gbc translate`
   is a GBC-syntax program and keeps GBC's spelling when compiled as one
   (`TestTranslateCorpus` compiles it as Go input).
3. **Widths, precisions and flags.** `*` widths and precisions (`%*d`,
   `%.*f`, `%-*s`) take `int` operands; a non-`int` operand is reported at
   compile time for constant formats and printed as Go does
   (`%!(BADWIDTH)`, `%!(BADPREC)`) for run-time formats. The space flag
   (`% d`, `% x`) and `#` (`%#x`, `%#o`, `%#q`, `%#U`) follow Go.
   As implemented (M22 T2): `%U` and `%#b` are supported too; integer
   precisions (`%.3d`), zero padding of every operand kind and widths
   counted in runes follow Go; `[]byte` and `[N]byte` operands format as
   strings for `%s %q %x %X`, as in Go. `%T` accepts any operand in a
   constant format (only its type is printed, so `*func()` and function
   values qualify); run-time formats still need printable operands.
   A constant format that miscounts reports both counts ("format has 2
   verbs and 1 * operands but 2 arguments").
4. **`%#v` prints Go syntax** (`main.P{X:1}`, `[]int{1, 2}`,
   `map[string]int{"a":1}`, `"s"`, `&main.P{X:1}` for a top-level box),
   with one divergence: boxes nested inside values print as `&main.P{…}`
   where Go prints `(*main.P)(0xc000…)`, the same divergence `%v` already
   has. GBC-only types print in GBC spelling (`view[int]{1, 2}`).
   Since M39, a type's `GoString() string` method (Go's `GoStringer`,
   under the same method-set rule as `String`) replaces `%#v` output
   (`time.Date(2009, time.November, …, time.UTC)`).
   As implemented (M22 T3): unsigned integers print as `0x1f` and nil
   slices, maps, boxes and interfaces as `[]int(nil)`, `map[K]V(nil)`,
   `(*main.P)(nil)` and `error(nil)` (a top-level nil interface prints
   `<nil>`), all as in Go; a top-level `[]byte` is spelled `[]byte`,
   nested `[]uint8`. `String`/`Error` methods are not used (`GoString`
   is not supported). References (`ref[P]`, `mut[P]`) print the value
   they refer to, as `%v` does. Because an empty slice is nil in GBC,
   `[]int{}` prints `[]int(nil)`. A box of a non-composite value prints
   `&5` (Go prints an address). An `errors.New` value prints
   `&errors.errorString{s:"boom"}`, without its identity field.
5. **Embedded basic types.** A predeclared basic type (`int`, `string`,
   `bool`, `float64`, …) or a box of one (`*int`) may be embedded; the field
   is named after the type (`t.int`, `T{int: 3}`). It promotes nothing
   (basic types have no fields or methods), so the only change is the
   field's name. Ownership is that of an ordinary field.
   As implemented (M22 T4): `byte` and `rune` fields are named `byte` and
   `rune`, as in Go; two embedded fields of the same basic type are a
   duplicate field; `gbc translate` keeps them as written.
6. **No `...mut T`.** A callee that writes its variadic elements is
   expressed with a `mutview[T]` parameter, which GBC already has:
   `scale(2, mut(s[:]))`. The translator maps Go variadics whose body
   writes elements (and does not keep them) to a `mutview[T]` parameter:
   `f(s...)` becomes `f(mut(s[:]))`, and `f(a, b)` a mutable view of a
   temporary array, whose writes are discarded as Go's are. A variadic the
   body keeps still becomes an owned `[]T` (0019).
   As implemented (M22 T5): `f()` passes `mut([0]T{}[:])`; a variadic
   forwarded with `g(xs...)` passes the view itself; `f(g())` is
   rejected for a `mutview[T]` variadic as for an owned one.

## Accepted examples

Go (since M53):

```go
type P struct{ X int }

func pair() (int, string) { return 1, "a" }
func take(n int, s string) { fmt.Println("take", n, s) }
func sum(xs ...int) int { … }
func two() (int, int) { return 1, 2 }

type T struct {
	int
	name string
}

func main() {
	p := P{1}
	fmt.Println(pair()) // 1 a
	take(pair())
	fmt.Println(sum(two())) // 3: xs is a view of [1 2]
	defer take(pair())      // pair() runs now, take at exit

	fmt.Printf("%T %T\n", p, &p)                 // main.P *main.P
	fmt.Printf("%*d|%.*f\n", 5, 42, 2, 3.14159) //    42|3.14
	fmt.Printf("%#v %#x\n", p, 255)             // main.P{X:1} 0xff

	t := T{int: 3, name: "x"}
	t.int++
	fmt.Println(t) // {4 x}
}
```

`gbc run` prints what `go run` prints: `&p` is an inferred `ref[main.P]`,
which `%T` prints in Go's spelling, `*main.P`.

## Rejected examples

Go (`gbc check`; Go accepts the program, and `go vet` reports it):

```go
fmt.Printf("%*d", "5", 1)
// main.go:6:20: error[translate]: cannot translate: fmt.Printf width * needs an int operand, have string
```

In the escape-hatch dialect (a `//go:build gbc` file; in Go input the
first two are go/types' errors in its words, 0040 P8):

```go
//go:build gbc

func files() (os.File, os.File) { … }
func one(f os.File) {}
one(files())              // error[type]: too many arguments in call to one (have 2, want 1)
x := clone(pair())        // error[type]: multiple-value pair(...) in single-value context
fmt.Printf("%*d %T", 3, 1) // error[type]: fmt.Printf format has 2 verbs and 1 * operands but 2 arguments
go sum(two())             // error[unsupported]: go statement: sum is variadic … (0019)
```

## Ownership invariants

* Each result of `g` is consumed exactly once: moved into a parameter, or
  destroyed at the end of the statement (normal completion or unwinding).
* `%T`, widths and flags only read operands; formatting never moves.
* The translator's `mutview[T]` mapping inserts the same exclusive borrow
  a hand-written `mut(s[:])` does, so conflicting uses of `s` during the
  call are rejected as usual.

## Compatibility impact

Purely additive: no program accepted today changes meaning. More gocompat
programs and translated programs compile. `%T` of GBC-only types in GBC syntax and
`%#v` of nested boxes differ from Go by design.

## Tests

* `testdata/run/multi_value_args.go` (`// gocompat`): `f(g())` for
  functions, methods, function values, interface methods, variadic and
  generic callees, `go`, `defer` and every `fmt` function.
* `testdata/run/multi_value_args_drop.go`: results moved into
  parameters or destroyed at the end of the statement, also when the
  callee panics; deferred calls owning the results.
* `testdata/gbcsyntax/fail/multi_value_args.go` (GBC syntax since M53 T6),
  `testdata/fail/multi_value_args_move.go`.
* `testdata/run/fmt_verbs.go` (`// gocompat`): `%T`, `*` widths and
  precisions, the space and `#` flags, `%U`, with constant and run-time
  formats; `testdata/gbcsyntax/run/fmt_types_gbc.go`: `%T` of GBC-only types;
  `testdata/run/fmt_type_go_names.go` (`// gocompat`): `%T` of inferred
  `ref`, `mut`, `view` and `mutview` types in Go syntax;
  `testdata/fail/fmt_verbs.go`: non-integer `*` operands.
* `testdata/run/fmt_gosyntax.go` (`// gocompat`) and
  `testdata/gbcsyntax/run/fmt_gosyntax_gbc.go`: `%#v`.
* `TestStdDifferentialFmt`: every flag, width and precision combination
  (including `%#v` and `*` operands) for integers, floats and strings,
  ~80k lines compared with Go.
* `testdata/run/embed_basic.go` (`// gocompat`),
  `testdata/gbcsyntax/fail/embed_basic.go`, `testdata/fail/embed_basic_move.go`:
  embedded basic types.
* `testdata/translate/multivalue.go` and `testdata/translate/mutvariadic.go`
  (translations compared with `go run`); the gocompat fixtures above are
  translated by `TestTranslateCorpus`.

## Unresolved questions

* `%p` (addresses are not comparable with Go's output) stays unsupported.
  (Resolved by 0037 decision 5, M41 T11: `%p` of reference-like values.)
* `...mut[T]` lists of exclusive references are not provided; no use case
  so far needs them.
  (Answered by [0076](0076-database-sql.md) decision 1 (A), the human,
  2026-12-09; implemented in M80 T2: `...mut[any]` only, for `Scan`
  destinations. Each argument is its own exclusive borrow; the list is a
  `mutview[mut[any]]` the callee indexes, ranges over by index, measures
  or forwards with `f(dest...)`, never stores, copies, returns or
  replaces an element of. `...mut[T]` for other `T` stays rejected.)

## Amendment (2026-12-05, delegated): empty slices are not nil

Accepted under the human's delegation with
[0054-empty-slices](0054-empty-slices.md) (plan M65; the human chose
the representation). Slices made by `make`, a literal without elements
or a conversion of an empty string are empty and non-nil, as in Go, so
decision 4's "Because an empty slice is nil in GBC, `[]int{}` prints
`[]int(nil)`" no longer holds: `%#v` prints `[]int{}` for them and
`[]int(nil)` only for a nil slice. The zero value, `nil` and a moved-from
slice stay nil. Representation, the inventory of runtime paths and the
tests: 0054.
