# Progress: M65-empty-non-nil-slices

## Current State  (rewritten each session)
- Plan approved 2026-12-05 under the human's delegation; design 0054 accepted (delegated); 0024 amended.
- Next: T1 (runtime sentinel and codegen).

## Decisions  (append-only, one line each)
- 2026-12-05 (human): empty non-nil slices → option (a), a static non-NULL sentinel with cap 0, never freed (M42 Blockers).
- 2026-12-05 (planning, delegated): the sentinel is one runtime global (non-const static: the splitter makes it a single extern definition, so its address is the same in every unit); gbc_free skips it, so every release path is covered centrally; gbc_init makes its 4 KB page read-only as a guard against writes.
- 2026-12-05 (planning, delegated): maps in scope only for json decoding (make and map literals already allocate a table, 0007); a write-path extern wMakeEmpty serves slices ([]) and nil maps ({}).
- 2026-12-05 (planning, delegated): clone/vclone keep nil and empty apart (a nil source gives nil, an empty non-nil one the sentinel), as Go's copies and slices.Clone do.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Read the M42 Blockers entry, the runtime's allocator, slice helpers in codegen, gbc_std.h externs, the json decoder and the runtime splitter. Maps already distinguish nil from empty except json's decoder. Design 0054 written with the inventory; plan approved and moved to plans/active; tasks T1-T3 written.
