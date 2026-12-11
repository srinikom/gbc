# Progress: M97-borrowing-struct-shapes

## Current State  (rewritten each session)
T1 done (field and type //gbc:clone, clonefields.go). Next ready task: T2 (suggestions that converge; store-site //gbc:clone; -clone for B4). Scratch copy of x/mod@v0.43.0/modfile before T2: `gbc translate` asks for 52 //gbc:clone at use sites; with `//gbc:clone` on `type Line` and `type LineBlock` by hand, 21 remain (LineBlock.Line, a []*Line, still borrows; Comments not marked).

## Decisions  (append-only, one line each)
- 2026-12-09 (planning, delegated): 0073 decision 1 (A): sub-slice fields own copies, only where the source or gbc.hints marks them; lifetimes (B) and shared arrays (C) not pursued.
- 2026-12-09 (planning, delegated): 0073 decision 2: `//gbc:clone` on a field or a struct type (hints `field T.f`, `type T`); qualifying fields are slices of exactly copyable, non-owning elements; one -explain note per field.
- 2026-12-09 (planning, delegated): 0073 decision 3: suggestions name the field (or hints line) once; per-statement `//gbc:clone` at stores; use-site clones stale; `-clone` covers B4.
- 2026-12-09 (planning, delegated): 0073 decision 4: library borrowing structs as fields by translator inference (B7, from M93); no new form.
- 2026-12-09 (planning, delegated): 0073 decision 5: handle identity `==`/`!=` on two shared handles of the same type accepted.
- 2026-12-09 (planning, delegated): 0073 decision 6: `&x` of a local of a shared type declares the local as a handle (B5).
- 2026-12-09 (planning, delegated): 0073 decision 7 (a): B6 by borrow inference (`I[_]` callback parameters); Go's "the caller holds the lock" stays rejected and goes to M98 (0074); the run-time held-lock check (c) not chosen.
- 2026-12-09 (planning, delegated): one plan; T4, T5, T7 not split out.

- 2026-12-10 (T1, default taken under the human's delegation of 2026-12-10, pending review): a field or type //gbc:clone that never receives borrowed data is reported by the existing stale check (a warning, an error with -strict) with the 0073 wording added; a type with no qualifying field and a non-qualifying marked field are errors.
- 2026-12-10 (T1): an in-place `x.f = x.f[i:]` of a marked field is repaired by an exact clone (GBC's owned-slice rule; the old array is replaced); only truncations `x.f[:hi]` stay in place. Documented in 0073 notes and limitations.

## Blockers
- (none)

## Log
- 2026-12-09: approved; design 0073 accepted, tasks written.
- 2026-12-10: T1 (lane a) — //gbc:clone on fields and types (source and gbc.hints); fixtures run/clone_fields, gosrc/clone_fields (TestCloneFields), translate/clone_fields, translate/fail/clone_fields_bad and _stale; per-package tests, sanitize on the run fixture; full make check batched (human 2026-12-10).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
