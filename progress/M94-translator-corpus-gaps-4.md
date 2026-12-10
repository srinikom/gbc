# Progress: M94-translator-corpus-gaps-4

## Current State  (rewritten each session)
Approved 2026-12-09 (delegated; design 0072). The human decided 0072's soundness questions the same day (1 (C), 5 (B), 12 (B)); every task is `todo`. Next ready task: T1 (`sync.Once`; its first acceptance item, the decision, is recorded in 0072's Status). Every task re-runs its target corpus packages and records each one's next blocker (plan "Acceptance rule").

## Decisions  (append-only, one line each)
- 2026-12-09 (planning, delegated): 0072 accepted except 1b/1c, 5 and 12 (the human's); decided: 9 (B) a `zeroable` constraint for type-parameter zero values; 10 (A) generic errors.As forwarders, no run-time target; 13 (A) dirhash keeps indexes, not borrowed pointers, in its map.
- 2026-12-09 (planning, delegated): tasks blocked on a human decision are marked `blocked` so the session protocol skips them; T1's decision-free part (1a, local Once and Do without field writes) waits with it to keep T1 whole.
- 2026-12-09 (the human, soundness): 0072 decision 1 (C): fields written only inside `Do` (or while the value is built), read after `Do` on the same value; a zero-initialized field may be read before `Do` and reads its zero value until `Do` finishes. Decision 5 (B): `sync.Map` stores values as arc handles, `Load` returns a shared handle; (A) (plain values copied out) for value types that cannot be shared. Decision 12 (B): `append(s[:i], s[j:]...)`, the nested-append insert and `s[:hi]` are in-place delete/insert/truncate on a slice the function owns, any element type; removed elements freed exactly once; growing past len stays rejected.

## Blockers
- (none; the human's decisions recorded 2026-12-09)

## Log
- 2026-12-09: plan re-scoped from M96, design 0072 and tasks written, approved under delegation.
- 2026-12-09: the human decided 0072 1 (C), 5 (B), 12 (B); T1, T2, T7, T18 back to todo.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
