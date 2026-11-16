---
id: M16-labels
title: Labels and goto
status: done
priority: 16
shipped: 2026-11-14
summary: Labeled break/continue, goto and fallthrough with cleanup on every jump
---

# M16: Labels and `goto`

## Goal
Labeled `break`/`continue` (loops, `switch`, `select`), labeled statements,
`goto` with Go's restrictions; backward jumps destroy the locals they leave;
drop elaboration and NLL liveness over the new edges; the translator passes
them through.

## Acceptance (milestone)
- Proposal; run fixtures checking destructor order on every jump; fail fixtures for borrows live across a back-jump; leak check and ASan clean.

## Design
[0018-labels](../../docs/design/0018-labels.md) (also covers `fallthrough`).

---
## Retrospective
- **Shipped:** Go's static rules (a label pass per function body; label-aware terminating statements); jumps destroy the locals of the scopes they leave (scope chains recorded at labels and gotos, trampolines for forward gotos); defers in `goto` loops rejected until M20.
- **Evidence:** fixtures `labels` (gocompat), `labels_drop`, `fail/labels_types`, `fail/labels`.
- Commit: `bb9061e`.
