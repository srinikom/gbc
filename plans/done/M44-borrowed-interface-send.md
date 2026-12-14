---
id: M44-borrowed-interface-send
title: Send and Sync for borrowed interfaces
status: done
approved: 2026-12-05
shipped: 2026-12-05
priority: 13
summary: Any value may be lent as a borrowed interface; a borrowed interface (and anything holding it) is neither Send nor Sync, as Rust's &dyn Tr without + Sync, so non-thread-safe values can be lent as interfaces within one goroutine
---

# M44: Send and Sync for borrowed interfaces

Revisited 2026-12-05 (planning session, human): the queue was re-read for the Go-source approach (Go plus `//gbc:` directives, gbc-tagged GBC twins as the escape hatch, the standard library written in Go under `stdlib/gosrc` and lowered by `stdlib/lower`, M53) and reordered by the ecosystem corpus (`docs/ecosystem.md`). In Go source there is no user syntax for borrowed interfaces: this is a checker relaxation with inference, and the "Signatures" question becomes whether a directive (with M58's thread-safety directive) may require a thread-safe borrowed interface.

Queued on 2026-11-22 from the decisions review (option B; option A shipped
as a maintenance fix, see progress/maintenance.md, 2026-11-22). Planned
and approved 2026-12-05 under the human's delegation.


## Retrospective
Closed 2026-12-05 (close-out under the human's delegation of 2026-12-05).
- **Shipped:** a borrowed interface is neither Send nor Sync (0051); any value may be lent as `ref[I]`/`mut[I]`; the 2026-11-22 lending rejection is lifted; std_bufio's cell counters restored; Go run fixture `iface_borrow_local`.
- **Results:** fail fixtures for every path in 0051's table (Go and GBC syntax); full test suite green on the merge at c396d52.
- **Surprises:** two holes in the 2026-11-22 rule (an unchecked `mut[I]` to `ref[I]` conversion, and method values escaping the `wg.Go` walk) raced under TSan; both are now rejected. The rule rejects a `wg.Go` goroutine reading a thread-safe interface parameter (no repo code does; recorded in limitations and 0051) — the way back is M58's thread-safety directive.
- **Follow-ups:** translator bugs found (recover() values printed with `%v`; `"x" + s` with `s` from a `recover().(string)` assertion) → M61 or maintenance.
- Commits: c705bc7, 02192de, 1e7cbba, 97e2704.

## Background
Interface types count as Send and Sync. Since the 2026-11-22 fixes a
value becomes an owned interface only if it is Send and Sync, is lent as
`ref[I]` only if it is Sync, and as `mut[I]` only if it is Send. That is
stricter than needed: a reader with a `cell` counter (GBC) or with
`//gbc:shared` state (Go input, `rc[cell[T]]`), lent as `io.Reader` to
`bufio.NewScanner` in one goroutine, is rejected (`run/std_bufio.go`
switched to `mutex[int]`). Rust accepts it: `&dyn Read` is simply not
`Send` unless the trait object is `Sync`. Planning also found that the
2026-11-22 rule is incomplete: `mut[I]` (lent from a Send, non-Sync
value) converts to `ref[I]` unchecked, and a `wg.Go` goroutine can then
race with its spawner (reproduced under ThreadSanitizer).

## Goal
Lending a non-Sync value as `ref[I]` (or a non-Send one as `mut[I]`) is
accepted; the resulting borrow, and anything that holds it (closures,
method values, borrowing structs with borrowed-interface fields, generic
instantiations), is not Send or Sync, so `go`, `wg.Go` captures and
channel sends reject it.

## Design
[0051-borrowed-interface-send](../../docs/design/0051-borrowed-interface-send.md)
(`Status: accepted`, delegated). Amends 0011's 2026-11-22 rule.

## Decided (2026-12-05, delegated)
- **Representation:** none per borrow. A borrowed interface type
  (`ref[I]`, `mut[I]`) is never Send or Sync (0051 decision 1), computed
  structurally by `sendSync`, so every existing check that rejects
  `ref[T]` of a non-Sync `T` rejects it the same way. A hidden
  "thread-safe" bit was rejected: every declared type would default to
  "not thread-safe" anyway (Rust's default), so it would only help
  inferred locals, at the cost of a check at every assignment and
  conversion (0051 decision 3). A parameter `ref[io.Reader]` accepts any
  borrow; its body knows nothing about thread-safety of the value.
- **Signatures:** no syntax now and no signature inference. Inferring per
  function that a `ref[I]` parameter must be thread-safe cannot be sound
  for interface methods and `func` values. Requiring a thread-safe
  borrowed interface (Rust `&(dyn Read + Sync)`) is left to M58's
  thread-safety directive (the same marker on a parameter; checked at the
  lending site). Proposed to the M58 planning session (progress).
- **Interaction with M43/M58:** one marker for both (M58 owns it).
  Until then `wg.Go` cannot use a borrowed interface at all, even one
  made from a thread-safe value (compatibility impact, 0051): measured
  2026-12-05, no fixture, stdlib package, translate test or Go by
  Example program does so.
- **Translator:** no change. Go code lending values with `//gbc:shared`
  (rc) or other non-thread-safe state as interfaces now compiles; Go code
  capturing an interface parameter (`ref[I]`) in a `wg.Go` goroutine is
  rejected with a `send` diagnostic in user words.
- **Soundness audit:** every path by which a borrow reaches another
  goroutine is listed in 0051 with its check and gets a fail fixture
  (T1). Method values bound to a borrowed interface needed a new check
  (the receiver place `*r` has the interface's type, which counts as
  thread-safe); found in planning, fixed in T1.

## Constraints
- No borrow-checker rejection weakened beyond the lending check that
  decision 1 supersedes; each path in 0051's table has a fail fixture.
- Diagnostics in user words ("borrowed interface"), no IR terms.
- `internal/borrow` rule: the accepted programs come with fail fixtures for
  their unsafe neighbours (`fail/adversarial.go` or the new fixtures).

## Out of scope
A per-borrow thread-safety bit; a directive requiring a thread-safe
borrowed interface (M58); Rust's finer `&mut dyn Tr: Send` rule.

## Acceptance (milestone)
- A non-Sync value lent as `ref[I]` and a non-Send one as `mut[I]`
  compile and run (GBC and Go input); every path of 0051's table rejects
  the borrow; the 2026-11-22 race and the mut→ref hole are fail fixtures.
- `gbcsyntax/run/std_bufio.go` and `TestStdDifferentialIO`'s `chunky`
  use a `cell` counter again.
- `make check` (coordinator), `make sanitize` for the affected fixtures.
- 0051 `Status: implemented`; 0005, 0011, `docs/limitations.md`,
  `docs/testing.md` updated.

## Tasks
[M44-borrowed-interface-send.tasks.yaml](M44-borrowed-interface-send.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | Checker: borrowed interfaces neither Send nor Sync; lending check removed; method values through a borrowed interface checked in `wg.Go`; diagnostic wording; fail fixtures for every path of 0051 | — |
| T2 | Run fixtures: cell-counter `std_bufio` restored, `TestStdDifferentialIO` chunky, a Go-input reader with `//gbc:shared` state lent to bufio; sanitize; docs | T1 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
