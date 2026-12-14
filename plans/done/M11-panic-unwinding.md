---
id: M11-panic-unwinding
title: Panic unwinding
status: done
priority: 11
shipped: 2026-11-13
summary: Cleanup on panic (deferred calls, destructors), recover, -panic=abort
---

# M11: Panic unwinding

## Goal
Run deferred calls and destructors while a panic unwinds; `recover`;
`-panic=abort` as an opt-out.

## Acceptance (milestone)
- Proposal plus fixtures.

## Design
[0009-panics](../../docs/design/0009-panics.md).

## Decisions
- Panics unwind by default via explicit unwind edges (flag checks after calls, direct jumps from runtime checks); `-panic=abort` opts out.
- A panic in a deferred call replaces the current one (Go); a panic escaping `Drop` aborts in every context, not only while unwinding (decision change during implementation).
- `recover` only in deferred literals of functions whose results have zero values (relaxed by M18 named results); a recovering function returns the results its `return` set (Go), zero values otherwise.

---
## Retrospective
- **Shipped:** IR landing blocks per number of registered deferred calls, unwind targets on blocks, `DeferMark`s; `ir.MayPanic` panic points for the borrow checker and codegen; runtime errors recovered as `error` values with Go's messages; chained messages; `fmt` catching `String`/`Error` panics.
- **Surprises:** deferred literals run at an early return before their `defer` statement read uninitialized captures (latent since M7); comparing with `go run` showed a recovering function must return the results its `return` already set and that a recovered panic discards the panics it replaced; a value destroyed on a failed check ran its `Drop` with the panic flag set; LeakSanitizer found `fmt`'s buffer leaking when an operand check failed.
- **Evidence:** 4 run fixtures (`recover.go` gocompat), 2 fail fixtures (13 annotations); all 337 compiling line-deletion mutants produce valid C; sanitizer and fuzz runs clean; unwinding costs 0–8% vs `-panic=abort`; compiler ≈ 10–15% slower.
- Commits: `ad1af8d` (proposal), `bd0a902`, `f407eeb`, `d06efc2`, `ecaf893`.
