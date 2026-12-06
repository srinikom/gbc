---
id: M91-translator-corpus-gaps-3
title: Translator corpus gaps 3
status: queued
priority: 64
summary: Fix the translator and library bugs that Waves 1-3 recorded and worked around, starting with those that block packages
---

# M91: Translator corpus gaps 3

Queued 2026-12-06 (the human asked for a third gaps plan after Waves
1-3, under the extended delegation). Not planned or approved yet.

## Goal
The Wave 1-3 agents recorded about 20 translator and library bugs that
they worked around instead of fixing (see the "bugs found, not fixed"
lists in progress/M64, M65, M70, M71, M72, M86, M87, M88, M89, M90 and
the plans' retrospectives in plans/done/). Fix them, worst first: those
that block a corpus package (x/mod/sumdb/dirhash, sergi/go-diff) or a
queued plan (M73 math/big needs re-slicing up to capacity), then those
that force library workarounds. Known items, not exhaustive:
- re-slicing past len up to cap (`s[:cap(s)]`, `z[:n]` with n <= cap);
- ranging over `[]*T` by value for library pointer types (zip.File);
- a borrowed interface field passed to an interface parameter
  ("references to references");
- `//gbc:take` ignored on a nested guarded field (`x.s.f`);
- a library borrowing struct (bufio) as a field of a `//gbc:borrows` struct;
- `crypto.MD5.New` as a method value on a constant; `import _` for
  registration;
- methods on named function types; calling an owning closure stored in
  a map; errgroup's `Go(f)`; the reflect build-then-store pattern;
- missing library members: `errors.ErrUnsupported`, `slices.Clone`,
  `io.MultiWriter`, `io.WriteString` on some writers,
  `bufio.Reader.WriteTo`; `io.ReadAll`'s initial buffer (4096 vs 512).

## Decided by the human (2026-12-06, soundness)
- **Re-slicing past len up to cap:** allowed only when the element type
  owns nothing (no drop, no owned pointers: numbers, bools, bytes,
  structs and arrays of them). The runtime zeroes the newly exposed
  slots, so no stale or uninitialised value is ever visible. Owning
  element types keep the current rejection.
- Any other fix that would weaken an existing rejection is not
  delegated: record "decision needed (soundness)" and skip it.

## Open questions (planning)
- Which of the listed items are cheap fixes versus design work (each
  design item gets an accepted, delegated design doc or an amendment).
- Corpus measurement before and after (`make ecosystem`).

## Constraints
- Never weaken a borrow-checker rejection; each fix comes with run and
  fail fixtures where ownership is involved.
- Library fixes go in stdlib/gosrc and are lowered (`go run ./stdlib/lower`).
