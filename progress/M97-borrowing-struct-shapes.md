# Progress: M97-borrowing-struct-shapes

## Current State  (rewritten each session)
Approved 2026-12-09 (design 0073 accepted under the delegation; no soundness question on the chosen path). No task started. Next ready task: T1.

## Decisions  (append-only, one line each)
- 2026-12-09 (planning, delegated): 0073 decision 1 (A): sub-slice fields own copies, only where the source or gbc.hints marks them; lifetimes (B) and shared arrays (C) not pursued.
- 2026-12-09 (planning, delegated): 0073 decision 2: `//gbc:clone` on a field or a struct type (hints `field T.f`, `type T`); qualifying fields are slices of exactly copyable, non-owning elements; one -explain note per field.
- 2026-12-09 (planning, delegated): 0073 decision 3: suggestions name the field (or hints line) once; per-statement `//gbc:clone` at stores; use-site clones stale; `-clone` covers B4.
- 2026-12-09 (planning, delegated): 0073 decision 4: library borrowing structs as fields by translator inference (B7, from M93); no new form.
- 2026-12-09 (planning, delegated): 0073 decision 5: handle identity `==`/`!=` on two shared handles of the same type accepted.
- 2026-12-09 (planning, delegated): 0073 decision 6: `&x` of a local of a shared type declares the local as a handle (B5).
- 2026-12-09 (planning, delegated): 0073 decision 7 (a): B6 by borrow inference (`I[_]` callback parameters); Go's "the caller holds the lock" stays rejected and goes to M98 (0074); the run-time held-lock check (c) not chosen.
- 2026-12-09 (planning, delegated): one plan; T4, T5, T7 not split out.

## Blockers
- (none)

## Log
- 2026-12-09: approved; design 0073 accepted, tasks written.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
