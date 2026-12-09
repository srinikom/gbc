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
Seven corpus packages are `blocked:borrowing-struct` (2026-12-06):
google/btree, gopkg.in/yaml.v3, russross/blackfriday/v2,
cpuguy83/go-md2man/v2 (two packages), golang.org/x/mod/modfile and
golang.org/x/mod/zip. No plan covers them. Find the shapes GBC rejects
(M96's triage gives the repros), group them, and accept the ones that
reduce to existing ownership rules (0052 owning fields, 0040 shared
handles, M68's borrowing structs) or a new rule the human approves.

Also M93's goal: a Go field of a library borrowing struct (`input
bufio.Reader` in shlex's `Tokenizer`) becomes `bufio.Reader[a]` inside
`Tokenizer[a lifetime]` (progress/M91-translator-corpus-gaps-3.md T7).

## Open questions (planning)
- Which shapes are behind each package (M96 delivers this).
- For each shape: owning field, shared handle, or borrowing field with
  a lifetime; accepted and rejected examples in a design doc.
- Any new borrow-carrying field form is a soundness question for the
  human unless it reduces to existing rules (M93's open question).

## Depends on
- M96 (triage). M68, M91 (done).
