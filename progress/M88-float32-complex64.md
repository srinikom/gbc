# Progress: M88-float32-complex64

## Current State  (rewritten each session)
- Plan approved 2026-12-05 under the human's delegation; design 0056 accepted (delegated); 0053 amended (decision 2 superseded).
- Next: T1 (float32 language core).

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): one design doc (0056-float32) for float32 and complex64; 0053 gets a dated amendment.
- 2026-12-05 (planning, delegated): no excess precision: runtime header #errors unless FLT_EVAL_METHOD == 0; driver passes -ffp-contract=off (GCC's GNU default fuses a*b+c on FMA targets; Go does not on amd64).
- 2026-12-05 (planning, delegated): typed float constants are rounded to their type (float32 directly from the exact value), including float64 (GBC folded exactly before; Go's rule).
- 2026-12-05 (planning, delegated): complex64 * and / reproduce Go's compiler (widen to float64 / complex128div, narrow), not a float32 version of the division algorithm.
- 2026-12-05 (planning, delegated): workarounds switched now: math/rand(v2) f32, cmp.Ordered; encoding/binary and image/color are not lowered yet (M70, M82).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Read M69, 0053, the checker's numeric kinds, codegen, runtime float formatting, strconv/reflect/json/xml float paths and Go 1.26's complex64 lowering (walk: complex128div; SSA: multiply in float64). Design 0056 written; plan approved and moved to plans/active; tasks T1-T6 written.
