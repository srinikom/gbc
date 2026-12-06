# Progress: M74-linked-containers

## Current State  (rewritten each session)
Plan approved 2026-12-06 under the human's delegation (representation decided by the human); design 0067 accepted (delegated). Next: T1 (container/list library).

## Decisions  (append-only, one line each)
- 2026-12-06 (human, soundness): the List and Ring own their nodes in an arena; *Element is a handle (index, generation, list identity); stale or foreign handles are run-time checks, never memory unsafety; no rc/weak; no runtime changes.
- 2026-12-06 (planning, delegated): Go programs keep Go's syntax; the translator rewrites e.Next()/e.Prev()/e.Value to list-centric calls on the list it finds for the element (created by, passed to, else the only list in reach); none or two is a translate error; a wrong choice panics at run time.
- 2026-12-06 (planning, delegated): l.Remove(e) as a statement detaches the element and keeps its value readable until its slot is reused (Go's LRU reads it after Remove); v := l.Remove(e) moves the value out.
- 2026-12-06 (planning, delegated): stale/foreign handles give Go's result where it needs no old value (Next/Prev nil, no-ops, nil insertions) and panic where it does (Value, Remove's result); refines the human's "panic" without weakening any check.
- 2026-12-06 (planning, delegated): Init gives the list a new identity and returns nothing; e.List() is not provided; PushBackList/PushFrontList copy only booleans, numbers and strings (panic otherwise).
- 2026-12-06 (planning, delegated): ring.Ring owns its arena and a cursor; Next/Prev/Move/Link consume it; a second live pointer into one ring is rejected (moved value); Unlink returns a new owned ring (nil when nothing is removed).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log
- 2026-12-06 planning (delegated): design 0067, plan approved, tasks T1-T4.
