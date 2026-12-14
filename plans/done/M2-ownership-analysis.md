---
id: M2-ownership-analysis
title: Ownership analysis
status: done
priority: 2
shipped: 2026-11-13
summary: Moves, partial moves, init tracking, ref/mut borrows, NLL borrow checking, returned references
---

# M2: Ownership analysis

## Goal
Moves, partial moves, initialization tracking, `ref[T]`/`mut[T]`, NLL borrow
checking, reborrows, returned references and mutability checks.

## Acceptance (milestone)
- Fail fixtures cover every diagnostic category, with spans.

## Design
[0001-ownership-model](../../docs/design/0001-ownership-model.md).

---
## Retrospective
- **Shipped:** init/move analysis, NLL borrow checker, return checks; compile-fail fixtures (`c049223`); adversarial soundness regression set (`adf7557`, 16 would-be use-after-free/aliasing programs).
- **Surprises:** `_ = x` reads were invisible to the checker (found by a unit test, fixed in `ad04c5b`); diagnostics now report the outermost moved ancestor.
