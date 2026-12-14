---
id: M88-float32-complex64
title: float32 and complex64
status: done
approved: 2026-12-05
shipped: 2026-12-05
approval: delegated by the human (2026-12-05)
priority: 54
summary: float32 as a Copy type (C float) with conversions, constants, fmt, strconv and math's float32 functions, then complex64 over it
---

# M88: float32 and complex64

Queued 2026-12-05. **Decided by the human (2026-12-05):** queue
`float32` and `complex64` (M69 shipped only `complex128` because GBC
has no `float32`; plans/done/M69-complex-numbers.md). Planned and
approved under the human's delegation on 2026-12-05.


## Retrospective
Closed 2026-12-05 (close-out under the human's delegation; the human chose to queue float32 + complex64).
- **Shipped (0056, 0053 amendment):** float32 as C `float` with no excess precision (`__FLT_EVAL_METHOD__ == 0` asserted, `-ffp-contract=off`), typed constants rounded to their type, overflow errors (T1); Go input and fuzz arguments (T2); fmt shortest float32 output, strconv bitSize 32, `math.Float32bits`/`frombits` (T3); reflect, json, xml, cmp, math/rand (T4); complex64 as `float _Complex` with Go's widened `*` and `/` (T5); docs and stdcov (T6).
- **Results:** bit-for-bit differential tests against Go for arithmetic, conversions, fmt and strconv; `FuzzFloat32Strconv` 130 s clean; 1.5M shortest-format samples equal to Go.
- **Surprises:** fixed two existing float64 bugs on the way (shortest formatting ties at powers of two; `min`/`max` with NaN and -0); typed float64 constants now rounded (a few accepted programs change output). The full check caught a libm `frexp` dependency in the formatter (TestNoGCDependencies): fixed in f7f1791.
- **Follow-ups:** `print`/`println` float format; `math/rand.Float32`; `reflect.Value.Complex`; translator bugs found: comma-ok assertion result typed as `ref[float64]`, untyped constant shift `1<<k` typed as int.
- Commits: `git log --grep '^M88'`.

## Goal
Add `float32` as a Copy type mapped to C `float`: conversions (with
Go's rounding), untyped constant conversion and overflow errors,
arithmetic with Go's semantics (no excess precision: results rounded to
float32 after each operation, as Go requires), fmt (`%v` of a float32
prints its shortest float32 representation), `strconv.FormatFloat`/
`ParseFloat`/`AppendFloat` with bitSize 32, `math.Float32bits`/
`Float32frombits`, `reflect` kinds, map keys, json/xml encoding;
then `complex64` over it (C `float _Complex`, `real`/`imag` returning
float32, fmt and `strconv` bitSize 64, Go's multiplication and
division).

## Decided (2026-12-05, delegated)
- **Design doc:** [0056-float32](../../docs/design/0056-float32.md)
  (`Status: accepted`, delegated); 0053 gets a dated amendment
  superseding its decision 2. One document for both types: complex64
  is float32's complex form and shares its rules.
- **Excess precision (open question 1):** x86-64 SSE and AArch64 have
  `FLT_EVAL_METHOD == 0` (float arithmetic evaluated in float). The
  runtime header `#error`s on any other method, and the driver passes
  `-ffp-contract=off`: GCC's GNU-mode default `-ffp-contract=fast`
  fuses `a*b+c` whenever the target has FMA (AArch64, `-march=native`),
  which Go does not do on amd64. Bit-for-bit differential tests cover
  rounding (0056 decision 2).
- **Constants** are rounded to float32 directly from the exact value
  (`go/constant`'s `Float32Val`), and typed float64 constants are
  rounded to float64 too (a fix of GBC's exact folding, Go's rule;
  0056 decision 3).
- **complex64 arithmetic** follows Go's compiler rather than "Go's
  division algorithm in float32": Go 1.26 widens complex64 operands for
  `*` (SSA, computed in float64) and divides through `complex128div`
  (walk), narrowing each result part (0056 decision 6).
- **Library workarounds (open question 2):** encoding/binary (M70) and
  image/color (M82) are not lowered yet, so there is nothing to switch
  there; math/rand and math/rand/v2's hand-written `f32` becomes
  `float64(float32(x))`, `cmp.Ordered` gains `~float32`, strconv's
  float32 helpers keep their extern signatures (0056 decision 13).
- **Fuzz targets** may take float32 arguments (the translator's
  "Go also allows float32" diagnostic goes; 0056 decision 12).

## Design
0056 decisions 1-13: kinds `Float32` and `Complex64` in
`internal/types` (predeclared, Copy, comparable; float32 ordered;
constant rounding in `representable`/conversions); codegen emits
`float`/`float _Complex`, float32 constants exactly, `gbc_c64_mul`/
`gbc_c64_div` (runtime/gbc_rt.h), float32 map-key hashing and order,
interface descriptors, reflect kinds 13 and 15; fmt's float formatting
takes a bit size (`gbc_fmt_float32`, complex64 parts) with an exact
float32 shortest-digits search; strconv/math externs in
runtime/gbc_std.h; reflect/json/xml read and write float32 by the
target's size; `-ffp-contract=off` in the driver.

## Constraints
- Never weaken a borrow-checker rejection (no ownership rules change:
  float32 and complex64 are Copy scalars).
- Bit-for-bit differential tests against Go for arithmetic,
  conversions, constant folding, formatting and parsing; a fuzz target
  (float32 strconv) run at least 120 s; `make sanitize` for new
  fixtures and runtime helpers.
- Parallel plans: M86 (translator/checker: set-once globals) and M65
  (runtime slice representation). This plan touches only basic types
  in internal/types, codegen of float ops/conversions/constants, the
  runtime's float formatting and complex helpers, the stdlib's
  math/strconv/fmt/reflect/json/xml/cmp/rand float32 paths, the
  translator's fuzz-argument list, the driver's C flags, and docs.

## Out of scope
`%b`/`%x` float formats; `reflect.Value.Complex`/`SetFloat`/
`SetComplex` (reflect setters are M64); float32 versions of `math`
functions (Go has none); switching encoding/binary and image/color
(M70 and M82 lower them with float32 available).

## Acceptance (milestone)
- Go programs using float32 and complex64 (constants, arithmetic,
  conversions, built-ins, maps, interfaces, generics, fmt, strconv,
  math, reflect, json, xml) compile from Go input and GBC syntax and
  print exactly what `go run` prints (gocompat run fixtures).
- Bit-for-bit differential tests against Go: float32 arithmetic and
  conversions incl. rounding edge cases, constant folding, fmt verbs,
  strconv Format/Append/ParseFloat bitSize 32, complex64 arithmetic and
  fmt; `FuzzFloat32Strconv` 120 s clean.
- Misuse is rejected with stable diagnostics (fail fixtures in Go input
  and GBC syntax); the "not supported by GBC" rejection of float32 and
  complex64 is gone.
- `make sanitize` green for the new fixtures and differential tests;
  `make stdcov` refreshed; docs (limitations, gbc_vs_go, testing, 0053,
  0056 implemented) updated.

## Tasks
[M88-float32-complex64.tasks.yaml](M88-float32-complex64.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | float32 language core: checker (type, constants rounded/overflow, operators, conversions, generics, min/max), codegen (float, constants, conversions, map keys, interfaces, reflect kind, fmt/print hooks), runtime (float32 fmt), `-ffp-contract=off` and the FLT_EVAL_METHOD check; GBC-syntax run and fail fixtures; sanitize | — |
| T2 | Go input: float32 rejection removed, float32 fuzz arguments; gocompat run fixtures; Go-input fail fixtures; bit-exact differential test of arithmetic, conversions and constant folding | T1 |
| T3 | fmt, strconv, math: exact float32 shortest digits, fmt differential test, strconv bitSize-32 Format/Append/ParseFloat differential test, `FuzzFloat32Strconv` (120 s), `math.Float32bits`/`Float32frombits`/`MaxFloat32`/`SmallestNonzeroFloat32` | T1 |
| T4 | reflect, json, xml, cmp, rand: reflect kinds and `Value.Float`, json/xml encode and decode of float32, `cmp.Ordered` with `~float32`, math/rand `f32` as a conversion; gocompat fixture | T2, T3 |
| T5 | complex64: checker, codegen (`float _Complex`, Go's `*` and `/`), fmt, map keys, interfaces, reflect kind; complex64 rejection removed; fixtures (GBC syntax, gocompat, fail); differential tests of arithmetic and fmt; sanitize | T2, T3 |
| T6 | Docs and coverage: limitations, gbc_vs_go, README, testing counts, 0053/0056 implemented, `make stdcov`; milestone acceptance | T4, T5 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
