---
id: M73-math-big
title: math/big
status: done
approved: 2026-12-06
shipped: 2026-12-06
approval: delegated by the human (2026-12-06); the receiver-aliasing rule decided by the human (2026-12-06, soundness)
priority: 65
summary: Arbitrary-precision Int, Rat and Float from Go's source (pure Go arithmetic)
---

# M73: math/big

Queued 2026-12-05 from the standard-library survey (the human approved
the tiering of the missing packages and asked for them to be queued).
Planned and approved 2026-12-06 under the human's delegation (design:
docs/design/0070-math-big.md; tasks below); the receiver-aliasing rule
is the human's (2026-12-06).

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


## Retrospective
Closed 2026-12-06 (close-out under the human's delegation).
- **Shipped:** the translator copies an argument that is the receiver (`z.Add(z, x)`, `z.Mul(z, z)`), the human's decision (T1); receiver-returning methods and temporary receivers (T2); math/big lowered from Go 1.26.2's purego source, nat/Int/Rat/Float, 209 `GBC (M73)` edits (T3); Rat and Float differential tests (T4); crypto/rand.Int and Prime over math/big (T5); fuzz targets, gocompat fixtures, performance, docs (T6). Design 0070.
- **Results:** BigInt differential equal to Go on 3803 lines; Float at precisions 0..1000 in all six rounding modes; four fuzz targets 150 s each, about 650,000 inputs, no difference; 1.5-3x slower than Go's purego build (modular Exp with a huge modulus about 5x).
- **Decisions (delegated):** QuoRem/DivMod use `//gbc:result borrows(z, r)` (both results borrow both sources: as strict as the single-source rule, no new directive); Go's nil-on-failure returns the receiver instead (a nil comparison is a type error); fmt.go (Format/Scan) not lowered; Rat.Num/Denom stay mutable borrows. Decision 1 amended: an earlier call in the statement may mention variables of basic types (the factorial loop `f.Mul(f, big.NewInt(i))`); only the translator's copy decision changed, the borrow checker still checks every call, and package-level values cannot be written after initialization.
- **Surprises:** the first agent ran out of room in T3 and a second finished; both re-based onto a main that moved three times. Inputs like `1e9999999` take minutes in Go too (fuzz skips them).
- **Follow-ups (M94):** fmt verbs other than %v/%s on big numbers print raw fields; `fmt.Println(r.Num(), r.Denom())` rejected; performance.
- Full check and sanitize green on 1c05dae0.
- Commits: `git log --grep '^M73'`.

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

## Decided (2026-12-06, delegated)
- **Receiver aliasing an argument** (the human's rule above): 0070
  decision 1 specifies it. Detected: the same local variable or
  parameter, or the same (or an overlapping) chain of field selections
  from one, after removing `&`, `*` and parentheses; a receiver that is
  a receiver-returning call has its receiver's path. Not detected (index
  paths, maps, calls, globals, two variables): left to the borrow
  checker, which rejects a `mut` and a `ref` it cannot prove distinct.
  The copy is hoisted before the statement only when nothing in the
  statement runs before the call that could change the receiver;
  otherwise a translate error with the advice to split the statement.
- **Receiver-returning methods** (`return z`): inferred, the result
  borrows the receiver; a temporary receiver (`new(T)`) in `x :=`,
  `var x =`, `x =` and `return` is bound to a variable (0070 decision
  2). Without it no program could write `new(big.Int).SetInt64(5)`.
- **`nat`**: `//gbc:recv own` on the methods that return the receiver's
  storage (0044 decision 1 already allows a slice receiver); field
  self-updates through a borrow (`z.abs = z.abs.add(...)`) carry
  `//gbc:take` in the library (0070 decision 3). No new rule.
- **Assembly**: none; `math_big_pure_go`. Measured against Go's
  `math_big_pure_go` build and the default (assembly) build,
  informational.
- **Differential fuzzing**: Int, Rat and Float arithmetic, String /
  SetString, Text / formatting, Sqrt, Exp, ModInverse, ProbablyPrime,
  GCD against `go run`, as M72's fuzz targets (gbc and go coprocesses).
- **The word stack** allocates (0070 decision 4); Karatsuba in `nat`s;
  in-place helpers; every change marked `GBC (M73)`.
- **`crypto/rand.Int` and `Prime`**: from Go's source in T5, if cheap.

## Design
docs/design/0070-math-big.md (accepted, delegated 2026-12-06; decision
1 is the human's). The package is Go 1.26.2's `math/big` with
`math_big_pure_go`, at `stdlib/gosrc/math/big`, lowered by
`go run ./stdlib/lower`; edits marked `GBC (M73)`.

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.

## Out of scope
Assembly (`arith_amd64.s`). `fmt.Formatter`/`fmt.Scanner` support in
GBC's `fmt` (the methods work when called; `fmt` uses `String`).
`encoding/gob` (not in GBC). Public-key crypto (M76).

## Acceptance (milestone)
- `math/big` lowers from Go 1.26.2's pure-Go source; every change
  marked `GBC (M73)` and listed in docs/limitations.md.
- The translator copies an argument that is the receiver (0070
  decision 1) and binds temporary receivers (decision 2), with run and
  fail fixtures; the cost of the copy measured.
- Differential tests against Go for Int, Rat and Float (arithmetic,
  String/SetString, Text/formatting, Sqrt, Exp, ModInverse,
  ProbablyPrime, GCD, marshaling) and differential fuzz targets run
  >= 60 s each without a difference.
- gocompat run fixtures (factorial/fibonacci, Rat arithmetic, Float pi
  digits); fail fixtures for the rejected aliasing forms.
- Performance against Go's pure-Go and assembly builds recorded in
  docs/performance.md.
- `crypto/rand.Int` and `Prime` (T5).
- `make sanitize` for the new tests; `make stdcov`; docs (limitations,
  gbc_vs_go, testing counts, performance, design 0070 implementation
  notes).

## Tasks
See M73-math-big.tasks.yaml: T1 receiver-aliasing copies; T2
receiver-returning methods and temporary receivers; T3 `nat` and `Int`;
T4 `Rat` and `Float`; T5 `crypto/rand.Int` and `Prime`; T6 fuzzing,
fixtures, performance, docs.

## Plan changes
| date | change | approved |
|---|---|---|
