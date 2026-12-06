---
id: M87-nilable-receivers
title: Methods on nil pointers (nil-able receivers)
status: queued
priority: 79
summary: A method whose body tests its receiver against nil gets a nil-able receiver form, so Go code that calls methods on nil pointers keeps its behaviour; dereferences checked
---

# M87: Methods on nil pointers (nil-able receivers)

Queued 2026-12-05. **Decided by the human (2026-12-05):** nil receivers
(design 0043 decision 4, progress/M61-translator-corpus-gaps.md
Blockers) get a nil-able receiver form; until it ships, such code stays
rejected. Not planned yet.

## Goal
Go runs a method called on a nil pointer, and code relies on it:
`func (c *Config) Get() string { if c == nil { return "default" } ...}`
(fatih/color, shlex, semver, mapstructure, test helpers: 10 corpus
errors in 7 packages; ~28 stdlib sites in the 2026-12-05 survey, e.g.
`go/ast`, `crypto/cipher`, `net/http`). GBC borrows the receiver, so
the call panics and the comparison is rejected. Translate such methods
with a receiver that may be nil (an optional borrow, like the
nil-able box parameters of M37), let callers pass a nil pointer, and
require the method to test it before any field access or method call
through it (Go's nil dereference panic is kept where Go would panic).

## Open questions (planning)
- The receiver form in GBC syntax (`ref[*T]`-like optional borrow?) and
  how the checker narrows it after `if r == nil { return }`.
- Which methods get it: only those whose body compares the receiver
  with nil (inferred), or also a directive?
- Interface satisfaction: a nil `*T` stored in an interface and a method
  called on it (Go allows it); method values.
- The existing pinned bug: a nil-able `ref[*T]` parameter cannot take
  `&local` or `nil` (progress/M61-translator-corpus-gaps.md).

## Constraints
Sound: no field access through a possibly-nil receiver without a test
(or a run-time check that panics as Go does); fail fixtures for each;
never weaken a rejection.
