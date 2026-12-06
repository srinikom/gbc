# 0053 — Complex numbers

Status: implemented (M69, 2026-12-05; accepted under the human's
delegation, 2026-12-05). Plan: M69-complex-numbers. The human's review (2026-12-05) fixed the
representation (C99 `_Complex`), Go's division algorithm and the scope
(built-ins, imaginary literals, constant folding, fmt, strconv,
`math/cmplx`); this document records the rest. Builds on 0001 (Copy
types), 0005 (interfaces), 0007 (maps), 0014 (standard library), 0016
and 0040 (Go input), 0023 (generics), 0024 (fmt verbs).

## Motivation

GBC has no complex types. Go programs using `complex128`, `complex`,
`real`, `imag` or imaginary literals do not translate ("undefined:
complex", "imaginary literal is not supported"), `strconv` lacks
`FormatComplex`/`ParseComplex`, and `math/cmplx` (1131 lines of Go)
fails with ~250 diagnostics. Complex values are plain numbers: they own
nothing, so the feature has no ownership design, only the type rules,
the run-time representation and the library.

## Decisions

1. **`complex128` is a predeclared basic type**, Copy like `float64`
   (0001), comparable and usable as a map key. Its C type is C99
   `double _Complex` (16 bytes, 8-byte aligned, two `double`s: real
   then imaginary, the layout of Go's `complex128`). An untyped complex
   constant kind joins untyped int, rune and float, ranked above float
   (Go's rule: `1 + 2.0 + 3i` is an untyped complex constant).

2. **`complex64` is not provided in this milestone.** Its parts are
   `float32`, which GBC does not have (`real(complex64)` is a
   `float32`); providing `complex64` without `float32` would change the
   types of Go programs. The name stays undefined in GBC syntax
   (`undefined type: complex64`), and Go input using it is rejected by
   the translator ("complex64 is not supported by GBC: it needs float32,
   which GBC does not have"). `strconv.FormatComplex`/`ParseComplex`
   with bitSize 64 (float32 parts held in `complex128`) are supported,
   since they need only float32 rounding. `complex64` follows a future
   `float32` milestone (recorded in the plan as a follow-up; the
   human's review listed both types, so this is reported as a deviation).

3. **Imaginary literals and constants follow Go** (`go/constant`):
   `2i`, `1.5e3i`, `0x1p-2i`, `0o7i`, `1_000i`. Constant expressions
   fold exactly; a constant converted to `complex128` must have both
   parts representable as finite `float64` values ("overflows"); a
   complex constant converts to an integer or float type only when its
   imaginary part is zero (`var f float64 = 2 + 0i` is valid, as in Go).
   Constant division by zero (`1i / 0`) is a compile error.

4. **Built-ins `complex`, `real`, `imag`** with Go's typing:
   `complex(float64, float64) complex128`; `real`/`imag` of a
   `complex128` are `float64`. With constant operands the results are
   constants (untyped when the operands are untyped: `real(2+3i)` is
   the untyped float constant 2; `complex(1, 2)` is the untyped complex
   constant `1+2i`). An untyped operand converts to the other operand's
   type (`complex(x, 0)` with `x float64`). `complex(r, i)` builds the
   value from its parts exactly (GNU C `__builtin_complex`), so
   infinities, NaNs and signed zeros pass through, unlike `r + i*I`.

5. **Operators.** `+ - * /` and unary `+ -`, `++`/`--` (adds 1),
   compound assignment, `==` and `!=`. Not `< <= > >=`, `%`, shifts or
   bit operators: "invalid operation: operator < not defined on c (type
   complex128)". Both operands of a binary operation have the same type
   (`complex128` and `float64` mix only through an untyped constant).
   - `+`, `-`, unary `-` and `==` are C's (component-wise in C99, as in
     Go).
   - `*` uses Go's formula `(ac−bd) + (ad+bc)i` (a runtime inline,
     `gbc_c128_mul`), not C's Annex G multiplication (GCC's
     `__muldc3`), which recovers infinities from NaN results where Go
     does not: `(Inf+Inf i)*(1+0i)` is `(NaN+NaNi)` in Go.
   - `/` uses Go's own algorithm, the runtime's `complex128div` (Smith's
     algorithm with C99's NaN-to-infinity correction), as
     `gbc_c128_div`. Division by a complex zero yields infinities or
     NaN, never a panic, as in Go.

6. **Conversions** as in Go: `complex128(x)` for `x` of a complex type
   (including named ones) or an untyped numeric constant; no conversion
   between complex and integer or float types for non-constant values
   ("cannot convert x (variable of type float64) to type complex128";
   use `complex(x, 0)`, `real(c)`).

7. **Comparison, hashing and interfaces.** `==` compares both parts
   (`NaN` parts are never equal; `+0 == -0`). Map keys hash each part
   as `float64` keys do (so `complex(+0, 0)` and `complex(-0, 0)` are
   one key; a NaN key is never found). Complex values box into `any`
   and other interfaces with a value descriptor like `float64`; two
   interfaces holding complex values compare by value; type switches
   and assertions work. `fmt` prints map keys in Go's fmtsort order
   (real part, then imaginary part, NaN first).

8. **Generics.** `complex128` satisfies `comparable` and type sets
   naming `complex128` or `~complex128`, not `cmp.Ordered`; `min` and
   `max` reject it ("min requires numeric arguments" as for strings).

9. **fmt.** Go's `fmtComplex`: verbs `%v %g %G %e %E %f %F` with
   widths, precisions and the `+ - space 0 #` flags apply to each part;
   the imaginary part always has a sign; the result is
   `(<real><imag>i)`. `%#v` prints like `%v` (`(1+2i)`), `%T` prints
   `complex128`, a bad verb prints `%!d(complex128=(1+2i))`. `%F` is
   also added for `float64` (Go's synonym of `%f`). `%b`, `%x`, `%X`
   format the parts as for `float64` (a recorded limitation: GBC's
   float formatting has no binary or hexadecimal forms). `print` and
   `println` print `(+1.000000e+000+2.000000e+000i)`, as Go's runtime
   does.

10. **strconv.** `FormatComplex(c, fmt, prec, bitSize)` and
    `ParseComplex(s, bitSize)` with Go's syntax and errors, from Go's
    `ctoa.go`/`atoc.go`; `ParseComplex` uses a prefix float scanner
    with Go's `readFloat` rules (`parseFloatPrefix`).

11. **math and math/cmplx.** `math/cmplx` is lowered from Go 1.26's
    source unchanged except where GBC needs it (recorded in
    `docs/limitations.md`). The `math` functions it needs and GBC lacks
    (`Sinh`, `Cosh`, `Tanh`, `Asinh`, `Acosh`, `Atanh`, and
    `Log1p`/`Expm1` for completeness) are lowered from Go's source too
    (amended in T5: libm's `sinh(710)` is finite where Go's overflows to
    +Inf); `Sincos` is `Sin(x), Cos(x)`. They rest on GBC's libm-based
    `Exp`, `Log`, `Sin`, ..., so results may differ from Go's in the
    last bits, as for the rest of GBC's `math`. Special values
    (infinities, NaN, signed zeros) match Go.

12. **reflect.** A `complex128` reflects as `reflect.Complex128`.
    `reflect.Value.Complex`/`SetComplex` are not provided (limitation);
    `encoding/json` rejects complex values as Go does
    (`UnsupportedTypeError`).

## Ownership invariants

None new. A complex value owns no resources; it is copied on
assignment, argument passing and return (Copy, 0001), never dropped,
and may be sent between goroutines (Send and Sync, 0011). Borrowing a
complex variable (`&c`, `mut(c)`) is borrowing a scalar.

## Examples

Accepted (Go input; GBC syntax is the same):

```go
c := complex(1.5, -2)          // complex128
d := c*3i + 1                  // untyped constants convert
q := c / 0                     // (+Inf-Infi), no panic
fmt.Println(real(d), imag(d))  // float64 values
const k = 2i * 2i              // untyped complex constant -4+0i
var f float64 = k              // ok: imaginary part 0
m := map[complex128]string{1i: "i"}
fmt.Printf("%.2f %+.3e %8.1g\n", c, c, c)
s := strconv.FormatComplex(c, 'g', -1, 128)
z, err := strconv.ParseComplex("(1+2i)", 128)
r := cmplx.Abs(3 + 4i)         // 5
```

Rejected:

```go
c < d                      // operator < not defined on complex128
c % d                      // operator % not defined
var x float64 = c          // complex128 is not float64
complex128(x)              // x float64: cannot convert
c + x                      // mismatched types complex128 and float64
var f float64 = 1 + 1i     // constant 1+1i truncated (imaginary part)
const z = 1i / 0           // division by zero
complex128(1e400)          // overflows
min(c, d)                  // min requires ordered arguments
```

## Compatibility impact

Programs that were rejected now compile; no accepted program changes
meaning. Internally the basic-type kinds gain `Complex128` and
`UntypedComplex`. The `fmt` verb set grows by `%F`. Differences from
Go: no `complex64` (decision 2), libm-based `math` functions (decision
11), no binary/hexadecimal float verbs (decision 9), no complex reflect
setters (decision 12).

## Unresolved questions

- `float32` and `complex64` (a future milestone; decision 2).
- Whether `math` should be lowered from Go's pure-Go source instead of
  libm for bit-exact results (affects every `math` function, not only
  `math/cmplx`; out of scope here).

## Amendment (2026-12-05, delegated): complex64

Decision 2 is superseded by
[0056-float32](0056-float32.md) (plan M88-float32-complex64): GBC gains
`float32`, and with it `complex64` (C `float _Complex`), whose
`real`/`imag` are `float32`. Its multiplication is Go's formula computed
in float64 and narrowed, its division Go's `complex128div` on the
widened operands, narrowed (0056 decision 6). The "complex64 is not
supported by GBC" diagnostic is removed. Implemented in M88 T5:
`gbc_complex64`, `GBC_CMPLX64`, `gbc_c64_mul`, `gbc_c64_div` and
`gbc_fmt_complex64` (runtime/gbc_rt.h).

## Implementation notes (M69)

- Types: kinds `Complex128` and `UntypedComplex` (internal/types);
  `complex64` and `float32` were "not supported by GBC" diagnostics
  until M88 (kinds `Float32`, `Complex64`; the amendment above).
- Codegen and runtime: `gbc_complex128` (`double _Complex`),
  `GBC_CMPLX` (`__builtin_complex`), `gbc_c128_mul`, `gbc_c128_div`
  (Go's `complex128div`), `gbc_fmt_complex`, `gbc_print_complex`
  (runtime/gbc_rt.h); map hashing and ordering in internal/codegen/maps.go.
- strconv: stdlib/gosrc/strconv/complex.go (Go's ctoa/atoc; a port of
  `special`/`readFloat` finds each part's prefix).
- math/cmplx: Go 1.26.2's source unchanged; the hyperbolic functions,
  `Log1p` and `Expm1` are Go's source (decision 11 as amended in T5);
  `expm1.go` types the constant of one non-constant shift, which GBC's
  translator would otherwise type `int` (a translator gap, reported).
- Tests: docs/testing.md (fixtures `complex*`, `cmplx`; differential
  tests `TestComplexDifferential*`, `FuzzComplexStrconv`).
