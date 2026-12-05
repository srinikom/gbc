---
id: M44-borrowed-interface-send
title: Send and Sync for borrowed interfaces
status: queued
priority: 13
summary: A borrowed interface made from a value that is not Sync (or not Send) is itself not Send, as Rust's &dyn Tr is Send only for dyn Tr + Sync, so non-thread-safe values can still be lent as interfaces within one goroutine
---

# M44: Send and Sync for borrowed interfaces (draft)

Revisited 2026-12-05 (planning session, human): the queue was re-read for the Go-source approach (Go plus `//gbc:` directives, gbc-tagged GBC twins as the escape hatch, the standard library written in Go under `stdlib/gosrc` and lowered by `stdlib/lower`, M53) and reordered by the ecosystem corpus (`docs/ecosystem.md`). In Go source there is no user syntax for borrowed interfaces: this is a checker relaxation with inference, and the "Signatures" question becomes whether a directive (with M58's thread-safety directive) may require a thread-safe borrowed interface.


Queued on 2026-11-22 from the decisions review (option B; option A shipped
as a maintenance fix, see progress/maintenance.md, 2026-11-22).

## Background
Interface types count as Send and Sync. Since the 2026-11-22 fixes a
value becomes an owned interface only if it is Send and Sync, is lent as
`ref[I]` only if it is Sync, and as `mut[I]` only if it is Send. That is
sound but stricter than needed: a reader or writer with a `cell` counter,
lent as `ref[io.Reader]` to `bufio.NewScanner` in one goroutine, is
rejected (`run/std_bufio.go` switched to `mutex[int]`). Rust accepts it:
`&dyn Read` is simply not `Send` unless the trait object is `Sync`, and
the compiler rejects only the borrow that crosses goroutines.

## Goal
Lending a non-Sync value as `ref[I]` (or a non-Send one as `mut[I]`) is
accepted; the resulting borrow, and anything that holds it (closures,
structs with borrowed-interface fields, generic instantiations), is not
Send, so `go`, `wg.Go` captures and channel sends reject it.

## Open questions (resolve before activating)
- Representation: a "not thread-safe" bit on the borrowed interface type
  (`ref[I]` vs a hidden `ref[I, !Sync]`), or flow facts in the borrow
  checker. A type-level bit must not appear in diagnostics as IR words
  and must survive inference, generics and function signatures: does a
  parameter `ref[io.Reader]` accept a non-Sync borrow (yes, in Rust, for
  a non-Send `&dyn Read`), and what does its body then know?
- Signatures: whether a function may require a thread-safe borrowed
  interface (Rust: `&(dyn Read + Sync)`); syntax if so.
- Interaction with M43 (thread-safe func types): the same question for
  closures; one marker for both?
- Translator: Go code lending non-thread-safe values as interfaces is
  common; which translations change.

Tasks are written when this plan is activated, not before.
