# Progress: M68-owning-struct-fields

## Current State  (rewritten each session)
- Planned and approved under the delegation (design 0052, tasks T1-T8). No task started.

## Survey  (first-gate diagnostics: total / borrowing-struct)
Method: Go 1.26.2 sources (`go list -tags purego`) copied into a module, `gbc check .`.

| Package | Baseline (616b9f6) |
|---|---|
| encoding/binary | 6 / 6 |
| compress/flate | 15 / 14 |
| compress/lzw | 6 / 6 |
| encoding/csv | 7 / 7 |
| encoding/base32 | 2 / 2 |
| encoding/ascii85 | 2 / 2 |
| image | 77 / 76 |

Corpus baseline (616b9f6): 8 packages blocked:borrowing-struct; blocker report borrowing-struct 16 packages / 650 errors (unique: 374 "literal leaves F unset", 310 "passed to or returned from a function", 85 "used as a type here", 40 "both owns and borrows", 29 interfaces, 20 slices).

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): design 0052 amending 0025, 0049, 0008; decisions 1-6 (empty views, definite initialization, elided borrowing-struct signatures, maybe-owned fields static then run-time, `*S[a]` boxes, `I[a]` interface values).
- 2026-12-05 (planning, delegated): empty views for unset view fields added as the zero-value half of definite initialization (corpus: 374 of 650 diagnostics).
- 2026-12-05 (planning, delegated): GBC's elided result (borrows every reference argument, 0008) stands in for Rust's elision; named lifetimes only where a parameter is stored into another parameter's struct.
- 2026-12-05 (planning, delegated): writes through maybe fields: `mutmaybe` (borrowed state exclusive) so no run-time panic; `maybe` read-only; no move-out.
- 2026-12-05 (planning, delegated): owning stores at constructions of non-escaping structs are hoisted into locals before any run-time maybe field is used.
- 2026-12-05 (planning, delegated): no clones introduced by these rules (open question 2).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- Self-referential fields (`compress/flate` `f.hl = &f.h1`, `f.toRead = f.dict.readFlush()`; `compress/lzw` `r.toRead = r.output[:]`; `encoding/base32`/`ascii85` `d.out = d.outbuf[0:n]`): not expressible with lifetimes, outside the trio. Proposed follow-up: an index rewrite (a slice field only ever assigned sub-slices of the same struct's array field becomes an offset range into it; a pointer field only ever assigned `&s.f`/`&s.g` of the same struct becomes a selector). Needs a design decision in a planning session.

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Surveyed the seven packages and the corpus (baseline above), wrote 0052 and the amendments to 0025/0049/0008, the plan, tasks and this file.
