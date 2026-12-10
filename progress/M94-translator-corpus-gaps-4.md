# Progress: M94-translator-corpus-gaps-4

## Current State  (rewritten each session)
Approved 2026-12-09 (delegated; design 0072). T1, T2, T7 and T18 are `blocked` on the human's soundness decisions (0072 decisions 1b/1c `sync.Once` fields, 5 `sync.Map` values, 12 go-diff); set them to `todo` when the human decides. Next ready task: T3 (`*big.Int` globals, go-humanize). Every task re-runs its target corpus packages and records each one's next blocker (plan "Acceptance rule").

## Decisions  (append-only, one line each)
- 2026-12-09 (planning, delegated): 0072 accepted except 1b/1c, 5 and 12 (the human's); decided: 9 (B) a `zeroable` constraint for type-parameter zero values; 10 (A) generic errors.As forwarders, no run-time target; 13 (A) dirhash keeps indexes, not borrowed pointers, in its map.
- 2026-12-09 (planning, delegated): tasks blocked on a human decision are marked `blocked` so the session protocol skips them; T1's decision-free part (1a, local Once and Do without field writes) waits with it to keep T1 whole.

## Blockers
- Waiting on the human: 0072 decisions 1b/1c, 5, 12 (T1, T2, T7, T18).

## Log
- 2026-12-09: plan re-scoped from M96, design 0072 and tasks written, approved under delegation.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
