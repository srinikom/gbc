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

## Decided (2026-12-05, human review)
Approach: the Rust-style trio, all as translator inference that the
borrow checker re-verifies (no rejection is weakened; anything the
checker cannot prove stays rejected with a precise message). A new
design doc (amending 0025/0049) comes first.
1. **Lifetime elision for borrowing structs across functions:** infer
   the lifetime parameters of functions that take or return a borrowing
   struct (Rust's elision rules: one borrowed input gives the output its
   lifetime; otherwise the receiver's; otherwise rejected), and allow
   boxes and interface values of borrowing structs that carry the
   lifetime. Targets the ~185 "cannot be passed to or returned from a
   function" sites and the box/interface ones.
2. **Maybe-owned fields (Rust's `Cow`):** a field built from owned data
   at some sites and borrowed data at others (`encoding/binary`'s
   `&decoder{buf: make(...)}` and `&decoder{buf: buf[:n]}`) gets a
   field kind that is either owned or borrowed at run time, with the
   struct's lifetime bounding the borrowed case; writes through it are
   allowed only when owned (or rejected statically).
3. **Definite initialization:** a borrowing struct declared empty
   (`var f decompressor`) may be filled field by field before any use.

Sampled 2026-12-05: `math/big`'s 155 sites are results that reuse the
receiver's storage (`z = z.make(n)`), a consuming-receiver pattern
(0044) for M73, and `go/types`' are its cyclic graph (M78); neither is
this plan's.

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
