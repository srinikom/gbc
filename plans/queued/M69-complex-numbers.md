---
id: M69-complex-numbers
title: Complex numbers and math/cmplx
status: queued
priority: 61
summary: complex64/complex128, the complex/real/imag built-ins, imaginary literals, fmt and strconv support, and math/cmplx
---

# M69: Complex numbers and math/cmplx

Queued 2026-12-05 from the standard-library survey (the human approved
the tiering of the missing packages and asked for them to be queued).
Not planned or approved yet.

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

## Goal
GBC has no complex types: `math/cmplx` fails on `complex128`,
`complex`, `real` and `imag` (~230 diagnostics), and `strconv`'s
`FormatComplex`/`ParseComplex` are missing. Add the types (as C
`_Complex double`/`float`), the built-ins, imaginary literals and
constant arithmetic, fmt's formatting of complex values (`%v`, `%g`,
`%e`, `%f`), `strconv.FormatComplex`/`ParseComplex`, and lower
`math/cmplx` (which also needs the 18 missing `math` functions it
calls).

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

## Open questions (planning)
- Needs a design doc (new types, no ownership impact: complex values are Copy).
- C representation and ABI (C99 `_Complex`), and constant evaluation of complex expressions (go/constant semantics).

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.
