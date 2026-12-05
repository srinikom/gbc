---
id: M69-complex-numbers
title: Complex numbers and math/cmplx
status: done
approved: 2026-12-05
shipped: 2026-12-05
approval: delegated by the human (2026-12-05)
priority: 61
summary: complex128, the complex/real/imag built-ins, imaginary literals, fmt and strconv support, and math/cmplx
---

# M69: Complex numbers and math/cmplx

Queued 2026-12-05 from the standard-library survey (the human approved
the tiering of the missing packages and asked for them to be queued).
The human reviewed the open questions on 2026-12-05; planned and
approved under the human's delegation on 2026-12-05.

**Survey method:** for each package, Go 1.26.2's source files for
linux/amd64 with the `purego` tag (`go list -tags purego`) were copied
into a module and checked with `gbc check`. The counts are first-gate
diagnostics: the translator's rejections hide later borrow and move
errors, so a package that translates cleanly may still fail later, and
fixing the listed blockers can reveal more. "Blockers" names the
largest diagnostic classes (borrowing-struct: a struct holding a
pointer or slice it does not own; global-mutation: a package-level
variable written after initialization; pkg: a missing package;
pkg-member: a missing function of a GBC package; translate: other
translator rejections).

**Tier:** 1


## Retrospective
Closed 2026-12-05 (close-out under the human's delegation of 2026-12-05).
- **Shipped:** `complex128` as a Copy type over C99 `double _Complex` with Go's multiplication formula and division algorithm, imaginary literals, constant folding, `complex`/`real`/`imag` (T1, 0053); Go input fixtures and arithmetic differential test (T2); fmt verbs (T3); `strconv.FormatComplex`/`ParseComplex` (T4); `math/cmplx` and math's hyperbolic functions, `Log1p`, `Expm1`, `Sincos` from Go's source (T5); docs and coverage (T6).
- **Results:** arithmetic bit-identical to Go (Inf, NaN, signed zeros); fmt over 1428 directives x 8 values; FuzzComplexStrconv 120 s clean; math/cmplx within 1e-12 relative (76% bit-identical, rest from libm's elementary functions); stdcov: math/cmplx 27/27, math 33 -> 42, strconv 15 -> 17. Full test suite green at 5147014 and d54fcd5; sanitize green for the complex fixtures and differential tests (d54fcd5).
- **Deviation from the human's review:** no `complex64` (GBC has no `float32`; Go input using either is rejected with a precise message).
- **Follow-ups:** `float32`/`complex64`; untyped constants in non-constant shifts typed as int (translator bug, worked around in expm1.go); `%b`/`%x` on complex; `reflect.Value.Complex`; `print` of complex uses the pre-1.25 float format.
- Commits: `git log --grep '^M69'`.

## Goal
GBC has no complex types: `math/cmplx` fails on `complex128`,
`complex`, `real` and `imag` (~230 diagnostics), and `strconv`'s
`FormatComplex`/`ParseComplex` are missing. Add the type (as C
`_Complex double`), the built-ins, imaginary literals and constant
arithmetic, fmt's formatting of complex values, `strconv.FormatComplex`
/`ParseComplex`, and lower `math/cmplx` (which also needs the `math`
functions it calls), for Go input and GBC syntax.

## Packages (survey, 2026-12-05)

| package | lines | diagnostics | blockers |
|---|---|---|---|
| `math/cmplx` | 1131 | 247 | translate 229, pkg-member:math 18 |
| **total** | 1131 | 247 | |

## Decided (2026-12-05, human review)
- `complex64`/`complex128` are Copy types mapped to C99 `_Complex float`
  and `_Complex double`; `+`, `-`, `*` and comparisons in C.
- Division uses Go's own algorithm (the runtime's `complex128div`), not
  C's `_Complex` division, so results for infinities and NaN match Go
  exactly.
- In scope: `complex`, `real`, `imag`, imaginary literals, constant
  folding (go/constant semantics), fmt's verbs for complex values,
  `strconv.FormatComplex`/`ParseComplex`, then `math/cmplx` lowered from
  Go's source (with the `math` functions it calls). A design doc first.

## Decided (2026-12-05, delegated)
- **Design doc:** [0053-complex-numbers](../../docs/design/0053-complex-numbers.md)
  (`Status: accepted`, delegated). No ownership impact: complex values
  are Copy, Send and Sync.
- **C representation and ABI:** `double _Complex` (two doubles, real
  first, 8-byte aligned: Go's layout); `complex(r, i)` via GNU C
  `__builtin_complex` and `real`/`imag` via `__real__`/`__imag__`, so
  infinities, NaN and signed zeros pass through exactly.
- **Multiplication** uses Go's formula in a runtime inline rather than
  C's `*`: GCC's Annex G multiplication (`__muldc3`) recovers infinities
  where Go yields NaN (0053 decision 5). This refines the human's "`*`
  in C": same representation, Go's result.
- **Constant evaluation** with `go/constant` (already the checker's
  constant representation): untyped complex ranks above float;
  representability of both parts as finite float64; a complex constant
  with a zero imaginary part converts to integer and float types.
- **`complex64` deviation (reported to the human):** GBC has no
  `float32`, and `real(complex64)` is a `float32`, so `complex64` is
  left out of this milestone (0053 decision 2); Go input using it gets a
  translator diagnostic. `strconv`'s bitSize-64 complex forms work
  (float32 rounding only). A `float32`/`complex64` milestone is a
  follow-up for the human to queue.
- **math functions** missing for `math/cmplx` (`Sinh`, `Cosh`, `Tanh`,
  `Asinh`, `Acosh`, `Atanh`, `Sincos`, plus `Log1p`, `Expm1`) are libm
  externs like the rest of GBC's `math` (0053 decision 11); the
  differential test compares special values exactly and finite results
  to within a few ulps.

## Design
0053 decisions 1-12: the `complex128` basic type and untyped complex
constants in `internal/types`; `BinOp`/`Builtin` lowering unchanged in
the IR except `++`/`--` constants; codegen emits `double _Complex`,
`gbc_c128_mul`/`gbc_c128_div` (runtime/gbc_rt.h, Go's algorithms),
hashing and fmtsort order for map keys, interface descriptors and
`reflect.Complex128`; fmt's `gbc_fmt_complex` in the runtime; strconv
and math in `stdlib/gosrc`; `math/cmplx` lowered from Go's source into
`stdlib/gosrc/math/cmplx`.

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples (none here).
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code and runtime helpers; `make stdcov` refreshed.
- Parallel plans (M67, M68) own stdlib/lower, driver loading and the
  borrowing-struct rules: this plan touches only types, codegen,
  runtime, fmt/strconv/math in the stdlib, the translator where complex
  expressions need it, and docs.

## Out of scope
`float32` and `complex64`; `%b`/`%x` binary and hexadecimal float
formats; `reflect.Value.Complex`/`SetComplex`; bit-exact (non-libm)
`math`.

## Acceptance (milestone)
- Go programs using complex128, the built-ins, imaginary literals and
  constant arithmetic compile from Go input and GBC syntax and print
  exactly what `go run` prints (gocompat run fixtures; differential
  tests for arithmetic edge cases, fmt and strconv).
- Misuse is rejected with stable diagnostics (fail fixtures in Go
  input and GBC syntax).
- `math/cmplx` is lowered from Go's source; a differential test covers
  its whole API.
- `make sanitize` green for the new fixtures and differential tests;
  `go test ./scripts/stdcov` passes with math/cmplx lowered; docs
  (limitations, gbc_vs_go, testing, 0014, 0053 implemented) updated.

## Tasks
[M69-complex-numbers.tasks.yaml](M69-complex-numbers.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | Language core: complex128 and untyped complex in the checker (literals, constants, built-ins, operators, conversions, generics), codegen and runtime (Go's `*` and `/`, ==, map keys, interfaces, reflect kind, print/println, `%v`); GBC-syntax run and fail fixtures; sanitize | — |
| T2 | Go input: translator pass-through and the complex64 diagnostic; gocompat run fixtures; Go-input fail fixtures; differential test of arithmetic edge cases (Inf, NaN, signed zeros, overflow/underflow) | T1 |
| T3 | fmt: `gbc_fmt_complex` (verbs v g G e E f F, widths, precisions, flags, `%#v`, `%T`, bad verbs), `%F` for floats, dynamic formats; differential test | T1 |
| T4 | strconv: `FormatComplex`, `ParseComplex` (`parseFloatPrefix`); differential and round-trip tests; fuzz target against Go | T1 |
| T5 | math functions for cmplx and `math/cmplx` lowered from Go's source; differential test over the whole API; sanitize | T2, T3 |
| T6 | Docs and coverage: limitations, gbc_vs_go, README, testing counts, 0014, 0053 implemented, `make stdcov`; milestone acceptance | T4, T5 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-05 | T5: the hyperbolic functions, `Log1p` and `Expm1` are lowered from Go's source instead of libm externs (libm's `sinh(710)` is finite where Go's is +Inf; Go's `Log1p`/`Expm1` are self-contained, so bit-exact); 0053 decision 11 amended | delegated by the human (2026-12-05) |
