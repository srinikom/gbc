# Progress: M74-linked-containers

## Current State  (rewritten each session)
**Closed 2026-12-06** (close-out under the human's delegation): all tasks done; full check, sanitize and tsan green on b69b2c78; plan in plans/done/ with a retrospective.

T1-T4 done (2026-12-06): container/list (arena + Element handles, translator list inference) and container/ring (owned ring with a consuming cursor), differential tests equal to Go's, GBC-only panics tested, fixtures, sanitize, stdcov, docs. Left for the coordinator: full make check on the merge; close-out (retrospective, plans/done). Follow-ups (0067 unresolved): elements in helpers without their list (a //gbc:list directive?), rings with several live pointers, returning e.Value as an owned any, e.Value == nil.

## Decisions  (append-only, one line each)
- 2026-12-06 (human, soundness): the List and Ring own their nodes in an arena; *Element is a handle (index, generation, list identity); stale or foreign handles are run-time checks, never memory unsafety; no rc/weak; no runtime changes.
- 2026-12-06 (planning, delegated): Go programs keep Go's syntax; the translator rewrites e.Next()/e.Prev()/e.Value to list-centric calls on the list it finds for the element (created by, passed to, else the only list in reach); none or two is a translate error; a wrong choice panics at run time.
- 2026-12-06 (planning, delegated): l.Remove(e) as a statement detaches the element and keeps its value readable until its slot is reused (Go's LRU reads it after Remove); v := l.Remove(e) moves the value out.
- 2026-12-06 (planning, delegated): stale/foreign handles give Go's result where it needs no old value (Next/Prev nil, no-ops, nil insertions) and panic where it does (Value, Remove's result); refines the human's "panic" without weakening any check.
- 2026-12-06 (planning, delegated): Init gives the list a new identity and returns nothing; e.List() is not provided; PushBackList/PushFrontList copy only booleans, numbers and strings (panic otherwise).
- 2026-12-06 (planning, delegated): ring.Ring owns its arena and a cursor; Next/Prev/Move/Link consume it; a second live pointer into one ring is rejected (moved value); Unlink returns a new owned ring (nil when nothing is removed).
- 2026-12-06 (T1): Value/ValueMut (and ring's Value/ValueMut/Do) are GBC syntax only (value_gbc.go, no Go twin): a Go *any result lowers to a mutable borrow, so a twin cannot declare the shared ref[any]; copyValue is a gbc/!gbc twin pair (a type switch over ref[any]).
- 2026-12-06 (T1): a nil handle passed where Go dereferences a nil *Element panics with Go's nil-dereference message (as a string panic).
- 2026-12-06 (T2): container/list.List is stdBoxed (Go's *list.List stays a box); *list.Element is the Copy handle (isCopy), so parameters and copies pass it by value.
- 2026-12-06 (T2): list inference: where an element was made wins over the lists it is passed to (an element of m passed to l's methods is Go's no-op), so foreign elements stay m's; 0067 decision 3 updated.
- 2026-12-06 (T2): e == f becomes e.Equal(f) (GBC has no struct ==); a string field read out of e.Value where Go copies it (stored, appended, returned, sent) is cloned by the rewrite (the generic move repair cannot place it inside the inserted call).
- 2026-12-06 (T2, translator, general): x.(string) as an operand of a binary operator is read through ((*x.(string)) == s); before, x.(string) == s on any interface was a translate error.
- 2026-12-06 (T2): Go's *list.Element has no List method; the planned e.List() rejection was vacuous and is dropped (plan change, delegated).
- 2026-12-06 (T3): x.f = x.f.Next() (Prev/Move/Link) of a ring field behind a reference takes the ring out (take(x.f)) and puts it back; a moved ring's diagnostic names the ring rule instead of //gbc:shared.
- 2026-12-06 (T3): Unlink compacts the remaining ring into a fresh arena (O(len)); Link appends the other ring's arena.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- 2026-12-06 (T2): drop the e.List() items (Go's Element has no List method): applied under the delegation, row in the plan's Plan changes table.

## Blockers
- (none)

## Log
- 2026-12-06 planning (delegated): design 0067, plan approved, tasks T1-T4.
- 2026-12-06 T1: container/list library, GBC-syntax run/fail fixtures (2032b61).
- 2026-12-06 T2: translator rewrites and list inference, differential test, panics test, gocompat/fail fixtures, translate goldens; plan change: e.List() dropped (041b7ab).
- 2026-12-06 T3: container/ring library and translation, differential test, fixtures (c646764d).
- 2026-12-06 T4: sanitize, stdcov, docs.
- 2026-12-06 — close-out: plan moved to plans/done/, retrospective written (coordinator).
