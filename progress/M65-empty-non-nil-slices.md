# Progress: M65-empty-non-nil-slices

## Current State  (rewritten each session)
**Closed 2026-12-05** (close-out under the human's delegation): all tasks done; full check green after the Wave 1 merge fixes (f7f1791); plan in plans/done/ with a retrospective.

- Plan approved 2026-12-05 under the human's delegation; design 0054 accepted (delegated); 0024 amended.
- T1 done (runtime sentinel, codegen, translator nil for empty owned variadics; fixtures).
- T2 done (json [] / {} decoding, RawMessage, bytes.Clone, xml; json/xml/reflect diff tests under sanitize).
- T3 done (whole run corpus under sanitize, tsan on the concurrency fixtures, benchmark A/B, docs; 0054 implemented).
- All tasks done. Left for the coordinator: full make check on the merged result; close-out (retrospective, move to plans/done).
- Follow-up candidates (not planned): views compared with nil in Go input (translator rejects; docs/limitations.md); C externs returning []byte keep returning nil for empty results where Go's functions may return empty non-nil slices.

## Decisions  (append-only, one line each)
- 2026-12-05 (human): empty non-nil slices → option (a), a static non-NULL sentinel with cap 0, never freed (M42 Blockers).
- 2026-12-05 (planning, delegated): the sentinel is one runtime global (non-const static: the splitter makes it a single extern definition, so its address is the same in every unit); gbc_free skips it, so every release path is covered centrally; gbc_init makes its 4 KB page read-only as a guard against writes.
- 2026-12-05 (planning, delegated): maps in scope only for json decoding (make and map literals already allocate a table, 0007); a write-path extern wMakeEmpty serves slices ([]) and nil maps ({}).
- 2026-12-05 (planning, delegated): clone/vclone keep nil and empty apart (a nil source gives nil, an empty non-nil one the sentinel), as Go's copies and slices.Clone do.

- 2026-12-05 (T1): Go input calling a variadic whose parameter became an owned []T with no arguments now passes nil (the translator wrote []T{}, which became non-nil with the sentinel).
- 2026-12-05 (T1): views stay incomparable with nil (comparing a slice inferred as a view with nil is still rejected by the translator; listed in docs/limitations.md); bytes.Clone and RawMessage.MarshalJSON use GBC-syntax twins instead (T2).
- 2026-12-05 (T2): one write-path extern wMakeEmpty serves both json cases (a slice: dropped then {GBC_EMPTY,0,0}; a nil map: made); xml needs no extern (its empty []byte comes from append([]byte{}, ...)).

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
- T2: wMakeEmpty extern, decoder changes, RawMessage/bytes.Clone GBC twins, xml copyValue; empty_slices_json fixture; json godiff tests extended; sanitize of json/xml/reflect tests.
- T3: whole run-fixture corpus under GBC_SANITIZE=1 green (753 s); tsan on 41 concurrency fixtures green; bench table (main + 2x M65, noisy) and interleaved A/B (within 4%) in docs/performance.md; 0054 implemented.
- 2026-12-05 — close-out: plan moved to plans/done/, retrospective written (coordinator).
