---
id: M68-owning-struct-fields
title: Structs that own the pointers and slices Go code stores in them
status: queued
priority: 60
summary: Translate Go structs whose pointer or slice fields GBC now infers as borrows into owning (or explicitly shared) fields where the code allows it
---

# M68: Structs that own the pointers and slices Go code stores in them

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

**Tier:** enabler (needed by most Tier 1-2 plans)

## Goal
The largest blocker in the survey (~650 diagnostics in 30+ packages:
`go/types` 248, `math/big` 164, `image` 59, `container/list` 25,
`compress/*`, `encoding/binary`, `crypto/rsa`, `debug/*`, `go/ast`,
`go/printer`): a struct whose pointer or slice field the translator
infers as a borrow "cannot be passed to or returned from a function",
"stored in a box", "stored in an interface" or "has a zero value", and
fields that are assigned both owned and borrowed values "both own and
borrow". Typical Go: `&decoder{buf: b}` returned by a constructor,
`math/big.nat` slices reused as scratch space, `image.RGBA{Pix: ...}`.
The same class blocks 15 corpus packages (docs/ecosystem.md,
blocked:borrowing-struct). Find translation rules that keep such
fields owned (moving or cloning at construction, `//gbc:clone`
inferred where the source is dead afterwards, `rc` where values are
shared) and leave a precise rejection where they cannot be.

## Open questions (planning)
- Which inference rules are sound and cover most sites: read every site in `encoding/binary`, `compress/flate`, `math/big`, `image` first (as M61 did for its classes).
- Interaction with per-field lifetimes (0049) and `//gbc:clone`: when may the translator clone on its own (behaviour changes if the source is later modified)?
- Linked structures (`container/list`, `go/ast` parents) are out of this plan (M74 and M77/M78).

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
Doubly linked and cyclic structures (M74); `go/types`' object graph (M78).
