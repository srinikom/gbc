# 0014 — Standard library I: strings, strconv, math, unicode, sort, slices

Status: proposed (M13.2). Builds on 0013 (packages), 0003 (views),
0005 (interfaces, errors), 0004 (closures).

## Motivation

Real programs need text processing, number conversion and sorting. Go's
standard library cannot be reused: it relies on the GC (substrings and
`[]byte` conversions share memory freely), on generics and on `unsafe`.
GBC needs its own implementations with signatures that say what they
borrow, consume and return, while keeping Go's names and behavior so that
programs (and the M14 translator) map onto them directly.

## Packages provided

| Package | Contents |
|---|---|
| `strings` | `Contains`, `ContainsRune`, `ContainsAny`, `Index`, `IndexByte`, `IndexRune`, `IndexAny`, `LastIndex`, `LastIndexByte`, `HasPrefix`, `HasSuffix`, `Count`, `Compare`, `EqualFold`, `Split`, `SplitN`, `SplitAfter`, `Fields`, `FieldsFunc`, `Join`, `Repeat`, `Replace`, `ReplaceAll`, `ToUpper`, `ToLower`, `TrimSpace`, `Trim`, `TrimLeft`, `TrimRight`, `TrimPrefix`, `TrimSuffix`, `TrimFunc`, `Cut`, `Map`, `Builder` (`WriteString`, `WriteByte`, `WriteRune`, `String`, `Len`, `Reset`, `Grow`) |
| `strconv` | `Itoa`, `Atoi`, `ParseInt`, `ParseUint`, `ParseFloat`, `ParseBool`, `FormatInt`, `FormatUint`, `FormatFloat`, `FormatBool`, `Quote`, `QuoteRune`, `Unquote`, `NumError`, `ErrSyntax`, `ErrRange` |
| `math` | constants (`Pi`, `E`, `MaxInt64`, `MinInt64`, `MaxInt32`, ..., `MaxFloat64`, `SmallestNonzeroFloat64`), `Abs`, `Sqrt`, `Pow`, `Exp`, `Log`, `Log2`, `Log10`, `Floor`, `Ceil`, `Trunc`, `Round`, `Mod`, `Max`, `Min`, `Inf`, `NaN`, `IsNaN`, `IsInf`, `Sin`, `Cos`, `Tan`, `Asin`, `Acos`, `Atan`, `Atan2`, `Hypot`, `Cbrt`, `Signbit`, `Copysign`, `Float64bits`, `Float64frombits` |
| `unicode/utf8` | `RuneError`, `RuneSelf`, `UTFMax`, `MaxRune`, `RuneLen`, `ValidRune`, `DecodeRuneInString`, `DecodeLastRuneInString`, `RuneCountInString`, `ValidString`, `DecodeRune`, `RuneCount`, `Valid`, `AppendRune`, `EncodeRune` |
| `unicode` | `IsLetter`, `IsDigit`, `IsNumber`, `IsSpace`, `IsUpper`, `IsLower`, `IsTitle`, `IsPunct`, `IsControl`, `IsPrint`, `IsGraphic`, `IsSymbol`, `IsMark`, `ToUpper`, `ToLower`, `ToTitle`, `SimpleFold`, `MaxRune`, `ReplacementChar` — with tables generated from Go's `unicode` package (same Unicode version as the host Go) |
| `sort` | `Ints`, `Strings`, `Float64s`, `IntsAreSorted`, `StringsAreSorted`, `Float64sAreSorted`, `Slice`, `SliceStable`, `SliceIsSorted`, `Search`, `SearchInts`, `SearchStrings` |
| `slices` | `Sort`, `SortFunc`, `SortStableFunc`, `IsSorted`, `IsSortedFunc`, `BinarySearch`, `Contains`, `ContainsFunc`, `Index`, `IndexFunc`, `Equal`, `Reverse`, `Max`, `Min` |
| `errors` | `New`, `Is` (0005's `errors.New`, plus `Is`) |

Everything else in these packages is rejected with "not provided".

## Signatures: what is borrowed, consumed and returned

The Go names and behavior are kept; parameter types state ownership:

* A string that is only read is a `ref[string]`; a slice that is only read
  is a `view[T]`; a slice whose elements are rearranged or written is a
  `mutview[T]`. Callers pass `&s`, `&"literal"` (below), `&xs` / `xs[:]`
  and `mut(xs)` / `mut(xs[:])`.
* Results are owned and fresh: `strings.TrimSpace(&s)` returns a new
  string (Go returns a substring sharing memory; GBC strings are owned, so
  slicing copies, as for `s[a:b]` — 0001). `strings.Split` returns an
  owned `[]string` of copies. `strconv.Itoa` returns an owned string.
* Callbacks receive borrows: `strings.FieldsFunc(&s, func(r rune) bool)`,
  `slices.SortFunc(mut(xs), func(a, b ref[T]) int)`,
  `sort.Slice(mut(xs), func(a, b ref[T]) bool)`.

```go
line := "  key = value  "
k, v, ok := strings.Cut(&line, &"=")          // owned copies
key := strings.TrimSpace(&k)
fields := strings.Fields(&line)                // []string, owned
n, err := strconv.Atoi(&"42")
s := strconv.Itoa(n * 2)
slices.Sort(mut(fields))
i, found := slices.BinarySearch(&fields, &"key")
sort.Slice(mut(people), func(a, b ref[Person]) bool { return a.Age < b.Age })
```

### `sort.Slice` and friends

Go's `sort.Slice(x any, less func(i, j int) bool)` compares *indices* and
the closure reads the slice being sorted — a shared borrow overlapping the
sort's exclusive one, which the borrow checker rightly rejects. GBC's
`sort.Slice`/`SliceStable`/`SliceIsSorted` take the slice as a
`mutview[T]` (or `view[T]`) and a `less` over **element borrows**; the M14
translator rewrites `less(i, j)` bodies (`x[i]` → `a`, `x[j]` → `b`).

### Generic functions are built-ins

GBC has no type parameters (only lifetimes). `sort` and `slices`
functions are compiler built-ins whose element type `T` is inferred from
the slice argument:

* `slices.Sort`, `IsSorted`, `BinarySearch`, `Max`, `Min`, `sort.Ints`/
  `Strings`/`Float64s`/`Search*` need an ordered `T` (integers, floats,
  strings); `Contains`, `Index`, `Equal` need a comparable `T` (scalars,
  strings).
* A value argument (`Contains(v, x)`, `Index`, `BinarySearch`) is passed
  by value when `T` is Copy and as `ref[T]` otherwise (`&"key"`).
* `Max`/`Min` return `T` for Copy `T`, a `ref[T]` borrowing the slice
  otherwise; they panic on an empty slice (Go).
* Sorting moves elements bitwise (moves are memcpy in GBC); comparison
  callbacks only receive shared borrows, so they cannot invalidate the
  slice. If a callback panics, the sort stops calling it, finishes
  rearranging without comparisons (every element stays in the slice
  exactly once, so cleanup stays correct) and the panic propagates.
  `Sort`/`SortFunc` are not stable unless documented (`SortStableFunc`,
  `SliceStable` are); GBC uses a stable merge sort for all of them.

## Borrowing constants: `&"literal"`

`&e` where `e` is a constant expression (`&"x"`, `&42`, `&MaxSize`) is a
shared borrow of read-only static storage holding the constant's value
(typed by context or by the constant's default type). It lives for the
whole program, like a borrow of a package-level variable, so it never
conflicts and may be returned. Previously rejected ("not an addressable
place"). This makes `ref[string]` parameters usable with literals.

## Errors: sentinels, identity and `errors.Is`

`strconv` reports errors like Go: `*NumError{Func, Num string; Err error}`
printing `strconv.Atoi: parsing "x": invalid syntax`, with `Err` one of the
sentinels `strconv.ErrSyntax`, `strconv.ErrRange`.

* **Sentinel errors.** A package-level variable of type `error`
  initialized with `errors.New(...)` (or `fmt.Errorf` without `%w`) is a
  *sentinel*. Unlike other globals it may be used by value
  (`return ErrNotFound`, `err := io.EOF`, a struct field): each use makes
  a fresh owned copy (one small allocation) carrying the sentinel's
  identity. Ownership is unchanged: every error value still has exactly
  one owner.
* **Identity.** `errors.New` gives each error a unique identity; copies
  of a sentinel share it. `a == b` / `a != b` on two `error` values (or
  borrows of them) is true when both are nil, or both carry the same
  identity, or both are the same value; it never compares messages (Go
  compares pointers: `errors.New("x") != errors.New("x")`). Other
  interface types remain incomparable (0005).
* **`errors.Is(err, target ref[error]) bool`**: true if `*err == *target`,
  or if the dynamic value of `err` has a method
  `Is(target ref[error]) bool` that returns true (Go's protocol; GBC has no
  `Unwrap` chains yet because interface methods cannot return borrows —
  `NumError.Is` checks its `Err`). No `errors.As`.

## Implementation strategy

* **Source.** Standard-library packages are GBC source under `stdlib/`
  (`stdlib/strings/*.go`, ...), embedded in the compiler with `go:embed`
  and loaded only when imported (0013's loader asks the stdlib before the
  module). They are type- and borrow-checked like user code; diagnostics
  inside them would be compiler bugs.
* **Externs.** A stdlib package may declare functions without bodies; they
  bind to C runtime functions named `gbc_std_<package>_<name>` (in
  `runtime/gbc_std.h`, emitted only when used). Their parameters and
  results are limited to scalars, `string` (owned) and `ref[string]`, so
  their C ABI is fixed; they must not panic or keep borrows. User packages
  cannot declare externs ("function declarations without a body ... are
  not supported"). Used for `memmem`-style search, float formatting and
  parsing (shared with `fmt`'s Go-compatible float printing), and libm.
* **Built-ins.** `sort` and `slices` have no source: the checker
  type-checks each call, the IR lowers it to a `Builtin` and codegen emits
  a per-element-type C helper (merge sort with a temporary buffer,
  binary search, linear search) that calls the comparison closure through
  its function value.
* **unicode tables** are produced by `go run ./stdlib/unicode/gen` from
  the host Go's `unicode` package (range tables `[lo, hi, stride]` and
  case ranges), checked in, and searched with binary search.
* **Dead code**: unused stdlib functions are not emitted (0013).

## Verification

* Differential tests: run fixtures that use the stdlib in Go-compatible
  ways are run with `go run` too (`// gocompat`), e.g. `strconv`/`math`
  output, `unicode` classification over all of `0..MaxRune` sampled, UTF-8
  edge cases (invalid bytes, surrogates, overlong encodings).
* Differential tests with generated inputs: a Go test generates
  thousands of inputs (edge cases plus seeded random strings, numbers and
  runes), embeds them in one GBC program that applies the `strconv` /
  `strings` / `unicode` / `utf8` functions, compiles it once, and compares
  every result line with the same functions run by Go in the test.
  (Fuzzing through program input waits for `os` in M13.3.)
* Fail fixtures: wrong argument kinds (owned string where `ref[string]`
  is expected, view where mutview is needed), unordered element types for
  `slices.Sort`, callbacks with by-value element parameters, moving a
  non-sentinel error global, comparing non-error interfaces.
* Sort fixtures with destructor counters prove no element is duplicated
  or lost, including when the comparator panics and the panic is
  recovered.
* GC audit: the libm/strtod symbols are added to the allow-list.

## Compatibility impact

Calls need explicit borrows (`strings.Contains(&s, &"x")` for Go's
`strings.Contains(s, "x")`), which the M14 translator inserts; results are
copies; `sort.Slice` takes element comparators; `errors.Is` takes borrows.
`strings.Builder.String()` copies. Unsupported: `strings.Reader`,
`Replacer`, `Title`, `strconv.Append*`, `math/big`, `math/rand`
(separate decision), `sort.Sort` with `sort.Interface`, `slices.Insert`/
`Delete`/`Compact`, `errors.As`, `Unwrap` chains.

## Unresolved questions

* Implicit shared borrows of arguments for `ref[T]` parameters
  (`strings.Contains(s, "x")`) would remove most `&`s; it changes call
  semantics language-wide and is left for a separate decision.
* Zero-copy substrings (a borrowed `str` type) for `Split`/`Trim` hot
  paths.
* Real generics (type parameters) to write `slices` in GBC.
