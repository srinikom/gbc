---
id: M89-translator-corpus-gaps-2
title: Translator corpus gaps, round 2
status: queued
priority: 60
summary: Classify the corpus's remaining translator rejections (blocked:translate and the 281 borrowing-struct errors left after M68) and fix the largest classes, as M61 did
---

# M89: Translator corpus gaps, round 2

Queued 2026-12-05 as part of Wave 2 of the sequence the human approved
(goal "implement Wave 1, 2 and 3"). Not planned yet.

## Goal
Most blocked corpus packages are blocked by general translator
rejections, not missing standard-library packages: 39 packages
`blocked:translate` (docs/ecosystem.md), and 281 borrowing-struct errors
in 15 packages remain after M68 (not sub-classified). Repeat M61's
method: re-run the corpus with diagnostics on current main, read every
site of the largest classes, write a design doc for the classes worth
fixing, fix them in the translator (each fix re-verified by the
checkers), re-run the corpus and record the moves.

## Open questions (planning)
- Which classes: decided from the re-run (expected: pointers into a
  value outliving a borrow, mutating Read/Write against shared library
  interfaces, remaining borrowing-struct shapes).
- Overlap with M64 (reflect), M86 (globals), M87 (nil receivers): run
  after them in Wave 2 so their effect is measured first.

## Constraints
Never weaken a rejection; fixtures per class (run and fail); corpus
manifest rewritten from the run.
