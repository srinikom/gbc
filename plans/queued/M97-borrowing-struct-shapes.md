---
id: M97-borrowing-struct-shapes
title: Borrowing-struct shapes in real modules
status: queued
priority: 63
summary: Accept the struct shapes that block btree, yaml.v3, blackfriday, go-md2man and x/mod (modfile, zip), and library borrowing structs as fields (absorbs M93)
---

# M97: Borrowing-struct shapes in real modules

Queued 2026-12-09. Absorbs M93 (borrowing library structs as fields,
dropped into this plan the same day). Not planned or approved yet.

## Goal
Eight corpus packages are blocked by borrowing-struct shapes
(docs/ecosystem.md "M96 re-run"): google/btree, gopkg.in/yaml.v3,
russross/blackfriday/v2, cpuguy83/go-md2man/v2 (two packages),
golang.org/x/mod/modfile, golang.org/x/mod/zip and
golang.org/x/mod/sumdb/storage. M96 found seven shapes (repros B1-B7 in
progress/M96-corpus-triage.md "T2 findings"):

- **B1** a boxed borrowing struct returned from a function
  (blackfriday, go-md2man);
- **B2** a borrowing struct as a callback parameter (go-md2man,
  blackfriday);
- **B3** in a slice or as a field of another struct (yaml.v3,
  modfile's `Comments`);
- **B4** in an interface (modfile, zip);
- **B5** a pointer field set to `&local` that Go moves to the heap
  (btree);
- **B6** a struct literal storing the receiver pointer
  (sumdb/storage);
- **B7** a library borrowing struct as a field (shlex's
  `bufio.Reader` in `Tokenizer`; M93's goal, absorbed).

## First decision (planning)
Every corpus case of B1-B4 starts from a slice field set to a
sub-slice of the input (blackfriday `Literal = data[a:b]`, yaml.v3
event values, modfile tokens). Decide first whether such fields may
**own a copy** (a `//gbc:clone`-like rule for fields: memory-safe, but
it changes Go's sharing and must be listed by `-explain`) or must
**carry a lifetime** (exact, but B1-B4 then need borrowing structs
that can be boxed, passed to callbacks, stored and put in interfaces).
That choice decides B1-B4 together. B5 and B6 are pointer-field shapes
and may reduce to 0040 shared handles. B7 needs a field kind in 0052.

## Open questions (planning)
- The decision above; then each shape's accepted and rejected examples
  in a design doc.
- Any new borrow-carrying field form is a soundness question for the
  human unless it reduces to existing rules.

## Depends on
- M96 (done). M68, M91 (done).
