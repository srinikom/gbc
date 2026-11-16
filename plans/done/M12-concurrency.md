---
id: M12-concurrency
title: Concurrency
status: done
priority: 12
shipped: 2026-11-13
summary: Send rule, goroutines, owned channel handles, select, scoped goroutines via wg.Go
---

# M12: Concurrency

## Goal
Send (no borrows) transfer rule, goroutines as OS threads, owned channel
handles with explicit `clone`, `select`, scoped goroutines via
`sync.WaitGroup.Go`.

## Acceptance (milestone)
- Proposal and compile-fail tests for sharing before enabling concurrency.

## Design
[0010-concurrency](../../docs/design/0010-concurrency.md).

## Decisions
- A type is Send iff it holds no borrow; every type is Sync (no interior mutability except internally locked channels). Refined by M12.1.
- `go` moves its operands; `go` literals capture by move. Channels are owned handles (atomic handle count, explicit `clone(ch)`; buffered values destroyed with the last handle).
- Scoped goroutines use Go 1.25's `sync.WaitGroup.Go` instead of the `sync.Scope` API first proposed (it is code Go already accepts); the WaitGroup holds its goroutines' loans until `Wait` or destruction, is local-only, and has no `Add`/`Done`.
- Runtime: pthreads, one global scheduler lock, deadlock detection, an unrecovered goroutine panic exits 2.

---
## Retrospective
- **Shipped:** checker, IR (`Go`, `WGWait`, `Select`, channel builtins, spawn closures with per-capture copy/move), borrow checker (WaitGroups hold loans; landing blocks destroy WaitGroups first), codegen and a pthread runtime (wait queues, `select`, deadlock detection, per-thread panic and allocation state, leak-check quiescence).
- **Surprises:** a codegen crash on `select` send cases (found by the first gocompat fixture); a racy fixture (a deferred send woke `main` before the goroutine finished unwinding), rewritten with `wg.Wait()`; a bounded spin before parking made ping-pong 3–4× slower and was reverted.
- **Evidence:** 7 run fixtures (`conc_gocompat.go` identical to `go run`), 2 fail fixtures (37 annotations); run fixtures pass 30× repeated, under ASan/UBSan (10×) and TSan (10×, new `-tsan` / `GBC_SANITIZE=thread`); `TestNoGCDependencies` links a concurrent program (libc + pthreads only); 150 s fuzz run clean (3.3M executions); `TestMutations` clean.
- Commits: `e83c674` (proposal), `a045ea0`, `380ec19`, `0718d5c`.
