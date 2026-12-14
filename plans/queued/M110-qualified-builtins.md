---
id: M110-qualified-builtins
title: Qualified GBC built-ins (gbc.X)
status: queued
priority: 67
summary: An optional qualified form gbc.X for GBC's predeclared names (gbc.view[T], gbc.mut(x), gbc.clone(x), ...) that user declarations cannot shadow; the translator inserts it, so Go code that declares ref, mut, view, clone, ... compiles; bare names stay valid
---

# M110: Qualified GBC built-ins (gbc.X)

Queued 2026-12-13 at the human's request ("let's queue a plan for gbc.X
optional mode"), after a session found that Go code declaring a GBC
built-in's name fails to compile. Not planned or approved yet.

## Problem
The translator lowers Go to GBC that names GBC's predeclared
identifiers (`gbcOnlyNames`, internal/translate/lang.go: `ref`, `mut`,
`view`, `mutview`, `maybe`, `mutmaybe`, `take`, `clone`, `split`,
`mutex`, `rwmutex`, `cell`, `rc`, `arc`, `weak`, `copyable`,
`cloneable`, `zeroable`, `lifetime`). The GBC checker resolves them by
ordinary scoping, so a user declaration of the same name, package-level
or local, hides the built-in, and valid Go is rejected with a
misleading error. Measured with gbc at 0deef6ba:

| Go code | gbc |
|---|---|
| `type view struct{...}` and a function reading a `[]int` | `view has no lifetime parameters` |
| `type mutview`, `type ref`, `type mut` (and a function needing it) | `X has no lifetime parameters` |
| `func mut(int) int`, `func ref(int) int`, `var view = 1` | `generic type instantiation is not supported by GBC` |
| `func clone(int) int` and a string copy | a wrong type error at the copy |
| local `mut := 1`, then a call lending a slice | `cannot call non-function mut (type int)` |

Latent today (they compile only because the built-in is not needed in
that scope): 27 declarations in stdlib/gosrc (`rc` 13, `split` 4,
package-level `func clone` in expvar, image and image/color, `ref` in
net/url, `lifetime` in database/sql, `type cell` in text/tabwriter)
and 10 in the corpus (blackfriday `ref`/`cell`, pflag and
x/mod/sumdb/note `split`, x/mod/zip `rc`, go-querystring
`type zeroable`).

## Goal
- A qualified form `gbc.X` for every GBC predeclared name, resolved
  directly to the built-in: user declarations cannot hide it.
- Bare names stay valid and stay the normal spelling (docs, goldens,
  diagnostics, the blog): `gbc.X` is optional.
- The translator's inserted built-ins can no longer be captured by user
  names (always qualified internally, or qualified where shadowed), so
  every row of the table above compiles and matches `go run`.
- `gbc translate -emit-gbc` prints valid GBC for such programs: `gbc.X`
  where the user's name shadows the built-in, bare elsewhere; the
  user's names are printed as written.
- Hand-written twin files may use `gbc.X`, e.g. next to their own
  `view` type.

## Candidate work (drafts; tasks are written at approval)
1. **Design proposal** (`docs/design/0087-qualified-builtins.md`):
   syntax, resolution, the rule for a user name `gbc`, printing,
   diagnostics, compatibility (accepted and rejected examples).
2. **Checker and parser**: resolve `gbc.X` (types, conversions,
   constraints, `lifetime`) to the universe object; an unknown `gbc.Y`
   is an error naming the GBC built-ins.
3. **Translator**: insert qualified built-ins (or mark them), so user
   shadowing cannot capture them; the clash fixtures above pass.
4. **Printer**: `-emit-gbc` and GBC types in diagnostics qualify only
   shadowed names; the emitted GBC type-checks (test).
5. **`gbc vet` and twins**: twin comparison treats `gbc.X` and `X` as
   the same; docs/gbc-syntax.md section.
6. **Regression fixtures**: each of the 19 names declared at package
   level and as a local, in a program that needs that built-in, run
   against Go; GBC-syntax fixtures using `gbc.X` beside a shadowing
   declaration.

## Open questions
- A user identifier or import named `gbc`: reserve it in GBC-syntax
  files, rename it in translated Go, or report it? (Go input cannot be
  rejected for it: it is valid Go.)
- Translator: always emit `gbc.X` internally (simplest, but printed
  output must strip it) or only where a name is shadowed?
- Diagnostics: print `gbc.view[T]` only where the bare name is shadowed
  at that position, or never (and say "GBC's view")?
- Should hand-written twin files that shadow a built-in and then use it
  bare get a warning pointing at `gbc.X`?
- Is the stdlib/gosrc latent list cleaned up as part of this plan (no
  renames needed once fixed), or only covered by fixtures?

## Depends on
- None. Small enough to run as a maintenance-sized plan; touches
  internal/types, internal/translate, the printer and gbcvet.
