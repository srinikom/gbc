---
id: M73-math-big
title: math/big
status: queued
priority: 65
summary: Arbitrary-precision Int, Rat and Float from Go's source (pure Go arithmetic)
---

# M73: math/big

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

**Tier:** 2

## Goal
The most requested missing package in the corpus (4 packages blocked:
pkg:math/big) and a prerequisite of public-key crypto. 9 700 lines;
blockers are almost all borrowing structs (164): `nat` slices aliased
as scratch space and results (`z = z.make(n)` reusing the receiver's
storage), receivers that are also arguments (`z.Add(x, z)`). Needs M68's
rules plus a decision on aliasing arguments.

## Packages (survey, 2026-12-05)

| package | lines | diagnostics | blockers |
|---|---|---|---|
| `math/big` | 9692 | 204 | borrowing-struct 164, translate 37, global-mutation 3 |
| **total** | 9692 | 204 | |

## Depends on
- M68-owning-struct-fields

## Note (2026-12-05, M68 review)
Sampling shows `math/big`'s 155 borrowing-struct sites are not borrows:
`nat` methods return the receiver's storage reused (`z = z.make(n)`,
`z = z.add(x, y)`), so they are consuming receivers (design 0044:
the receiver moves in and the result moves out) rather than M68's
rules. Plan with 0044 extended to slice receivers.

## Decided by the human (2026-12-06, soundness)
- **Receiver aliasing an argument** (`z.Mul(z, z)`, `z.Add(z, x)`): the
  translator copies each argument that is the receiver before the call
  (`t := z.Clone(); z.Mul(t, t)`), so the call holds one `mut` and only
  distinct `ref`s. The borrow rule is unchanged; GBC-syntax code writes
  the copy itself. Cost: one allocation per aliased call (measure it).
- Re-slicing `nat` up to capacity relies on M91's rule (plain-data
  element types only; `Word` qualifies): M73 depends on that M91 task.

## Open questions (planning)
- Go's API lets the receiver alias an argument (`z.Mul(z, z)`): GBC forbids a `mut` and a `ref` of one value at once. Copy-on-alias inside the library, or a different call shape at the translator level?
- Assembly (arith_amd64.s) versus pure Go: use `math_big_pure_go`; measure against Go.
- Differential fuzzing of Int/Rat/Float arithmetic against Go.

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.
