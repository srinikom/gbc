---
id: M20-defer-loops
title: defer in loops
status: done
priority: 20
shipped: 2026-11-15
summary: Per-frame deferred-call list for loop defers; defer of function values
---

# M20: `defer` in loops

## Goal
A per-frame growable deferred-call list (LIFO, run on return and while
unwinding); deferred arguments' loans held to function exit across
iterations; values moved into deferred calls destroyed exactly once; `defer`
of arbitrary function values.

## Acceptance (milestone)
- Proposal; fixtures for loop-deferred cleanup order, panics mid-loop, borrow conflicts across iterations; leak check and ASan clean; benchmark the cost of the list.

## Design
[0022-defer-loops](../../docs/design/0022-defer-loops.md).

## Decisions
- One heap-grown list per call, used only by functions with a loop defer; per-iteration loans accepted and held until the list drains; function values move into the deferred call.

---
## Retrospective
- **Shipped:** byte stack of tagged records drained in LIFO order at every exit and while unwinding; other functions keep static flags; drain branches pruned by reachability from the pushes; diagnostics name the deferred call; `gbc ir` prints the IR even when borrow checking fails.
- **Evidence:** fixtures `defer_loop` (gocompat), `defer_loop_drop`, `fail/defer_loop`; benchmark `deferloop`: GBC 0.13 s vs Go 4.11 s (Go allocates a heap defer record per loop defer).
- Commit: `c63a1e7`.
