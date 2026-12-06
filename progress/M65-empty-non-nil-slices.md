# Progress: M65-empty-non-nil-slices

## Current State  (rewritten each session)
- Plan approved 2026-12-05 under the human's delegation; design 0054 accepted (delegated); 0024 amended.
- T1 done (runtime sentinel, codegen, translator nil for empty owned variadics; fixtures).
- Next: T2 (json/xml/bytes library changes), then T3 (whole-corpus sanitize, tsan, bench, docs).

## Decisions  (append-only, one line each)
- 2026-12-05 (human): empty non-nil slices → option (a), a static non-NULL sentinel with cap 0, never freed (M42 Blockers).
- 2026-12-05 (planning, delegated): the sentinel is one runtime global (non-const static: the splitter makes it a single extern definition, so its address is the same in every unit); gbc_free skips it, so every release path is covered centrally; gbc_init makes its 4 KB page read-only as a guard against writes.
- 2026-12-05 (planning, delegated): maps in scope only for json decoding (make and map literals already allocate a table, 0007); a write-path extern wMakeEmpty serves slices ([]) and nil maps ({}).
- 2026-12-05 (planning, delegated): clone/vclone keep nil and empty apart (a nil source gives nil, an empty non-nil one the sentinel), as Go's copies and slices.Clone do.

- 2026-12-05 (T1): Go input calling a variadic whose parameter became an owned []T with no arguments now passes nil (the translator wrote []T{}, which became non-nil with the sentinel).
- 2026-12-05 (T1): views stay incomparable with nil (comparing a slice inferred as a view with nil is still rejected by the translator; listed in docs/limitations.md); bytes.Clone and RawMessage.MarshalJSON use GBC-syntax twins instead (T2).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Read the M42 Blockers entry, the runtime's allocator, slice helpers in codegen, gbc_std.h externs, the json decoder and the runtime splitter. Maps already distinguish nil from empty except json's decoder. Design 0054 written with the inventory; plan approved and moved to plans/active; tasks T1-T3 written.

### Session: 2026-12-05, implementation
- T1: gbc_empty_slice/GBC_EMPTY in gbc_rt.h (gbc_free skips it, gbc_init mprotects its page), makeFn/empty literal/clone/vclone in codegen, translator nil for empty owned variadics; empty_slices (gocompat) and empty_slices_owned fixtures; run/fail/gocompat suites green; sanitize for the new fixtures.
