---
id: M26-compile-time
title: Compile time
status: queued
priority: 26
summary: Check imported packages once; bound the borrow checker's cost on large functions
---

# M26: Compile time (draft)

## Goal
Each imported package is type-checked, borrow-checked and emitted once per
build (today every stdlib import is re-checked; `textproc` takes 0.94 s to
compile), and the loan dataflow no longer grows roughly quadratically with
function size (a generated 5000-line `main` takes 4.5 s).

## Open questions (resolve before activating)
- Separate compilation (one C file per package) or in-memory caching only?
- Sparse loan sets versus per-region bitsets.

Tasks are written when this plan is activated, not before.
