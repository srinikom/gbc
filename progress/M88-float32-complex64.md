# Progress: M88-float32-complex64

## Current State  (rewritten each session)
**Closed 2026-12-05** (close-out under the human's delegation): all tasks done; full check green after the Wave 1 merge fixes (8408acb); plan in plans/done/ with a retrospective.

- T1-T6 done (2026-12-05): float32 and complex64 are GBC types with Go's semantics, from Go input and GBC syntax; fmt, strconv (bitSize 32), math, reflect, json, xml, cmp, math/rand use them; docs and stdcov updated; 0056 implemented.
- Next: the coordinator's full `make check` on merge, then close-out (planning session).
- Known limits (docs/limitations.md): a verb that does not fit a float (`%d`) formats the value instead of `%!d(float32=...)` (all types); print/println use Go's pre-1.25 float format; math/rand has no Float32; reflect has no Value.Complex.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): one design doc (0056-float32) for float32 and complex64; 0053 gets a dated amendment.
- 2026-12-05 (planning, delegated): no excess precision: runtime header #errors unless FLT_EVAL_METHOD == 0; driver passes -ffp-contract=off (GCC's GNU default fuses a*b+c on FMA targets; Go does not on amd64).
- 2026-12-05 (planning, delegated): typed float constants are rounded to their type (float32 directly from the exact value), including float64 (GBC folded exactly before; Go's rule).
- 2026-12-05 (planning, delegated): complex64 * and / reproduce Go's compiler (widen to float64 / complex128div, narrow), not a float32 version of the division algorithm.
- 2026-12-05 (planning, delegated): workarounds switched now: math/rand(v2) f32, cmp.Ordered; encoding/binary and image/color are not lowered yet (M70, M82).

- 2026-12-05 (T1): float min/max follow Go (NaN wins, -0 < +0) via a statement expression; float64 was wrong before (pre-existing bug, fixed with float32).
- 2026-12-05 (T3): shortest digits reproduce Go 1.26's Dragonbox at powers of two: the next decimal up when the correctly rounded one does not read back, and an exact tie rounded up (glibc's %e rounds ties to even), except 2^-54 (float32) and 2^-25 (float64), where Go keeps the even digit; checked against go run on 1.5M random float32/float64 values and every power of two.
- 2026-12-05 (T3): the fmt differential test leaves out verbs that do not fit a float (%d): GBC prints the value for every type (recorded limitation), not a float32 issue.
- 2026-12-05 (T5): complex64 * and / call gbc_c64_mul/gbc_c64_div (widen, Go's formula/complex128div, narrow), matching Go's compiler bit for bit.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Read M69, 0053, the checker's numeric kinds, codegen, runtime float formatting, strconv/reflect/json/xml float paths and Go 1.26's complex64 lowering (walk: complex128div; SSA: multiply in float64). Design 0056 written; plan approved and moved to plans/active; tasks T1-T6 written.

### Session: 2026-12-05, implementation (T1-T6)
- T1 4c9ffab: float32 core (checker kinds, typed-constant rounding incl. float64, overflow, codegen `float`, -ffp-contract=off, __FLT_EVAL_METHOD__ check, runtime shortest digits at bitSize 32, min/max fix).
- T2 514e7a8: Go input, fuzz arguments (testing, gotest corpus), run/fail fixtures, TestFloat32DifferentialArith.
- T3 70dfeed: fmt/strconv/math float32 and the Dragonbox tie rule; TestFloat32Differential{Fmt,Strconv}; FuzzFloat32Strconv 130 s clean; sanitize green.
- T4 c23f5cc: reflect/json/xml/cmp/math/rand float32; run/float32_lib (gocompat); std differential tests green; sanitize green.
- T5 cbd3362: complex64; rejection and translate/fail/complex64.go removed; fixtures and TestComplex64Differential{Arith,Fmt}; sanitize green.
- T6: docs (limitations, gbc_vs_go, testing counts, 0014, 0023, 0038, 0053, 0056 implemented), stdcov, roadmap.
- Bugs found, not fixed (outside scope): the translator types a comma-ok assertion result as ref[float64] (`g, ok := a.(float64); g*2` fails: "cannot use 2 (untyped int) as ref[float64]"); an untyped constant shift `1<<k` with a variable k is typed int by the translator. Under heavy load TestRunFixtures/time_timer_deadlock hit the 10-minute package timeout once (passes alone in 32 s).
- Full make check not run here (coordinator, on merge).
- 2026-12-05 — close-out: plan moved to plans/done/, retrospective written (coordinator).
