---
id: M74-linked-containers
title: container/list and container/ring
status: done
approved: 2026-12-06
shipped: 2026-12-06
approval: delegated by the human (2026-12-06); representation decided by the human (2026-12-06, soundness)
priority: 66
summary: Doubly linked list and ring with an ownership-compatible representation and Go's API
---

# M74: container/list and container/ring

Queued 2026-12-05 from the standard-library survey (the human approved
the tiering of the missing packages and asked for them to be queued).
Planned and approved 2026-12-06 under the human's delegation (design
[0067](../../docs/design/0067-linked-containers.md), tasks below); the
representation was decided by the human (below).

**Survey method:** for each package, Go 1.26.2's source files for
linux/amd64 with the `purego` tag (`go list -tags purego`) were copied
into a module and checked with `gbc check`. The counts are first-gate
diagnostics: the translator's rejections hide later borrow and move
errors, so a package that translates cleanly may still fail later, and
fixing the listed blockers can reveal more. "Blockers" names the
largest diagnostic classes (borrowing-struct: a struct holding a
pointer or slice it does not own; global-mutation: a package-level
variable written after initialization; pkg: a missing package;
pkg-member: a missing function of a GBC package; translate: other
translator rejections).

**Tier:** 2


## Retrospective
Closed 2026-12-06 (close-out under the human's delegation).
- **Shipped:** container/list as an arena of nodes with `*Element` as a copyable handle (list identity, slot, generation) (T1); the translator rewrites Go's `e.Next()`, `e.Value`, `e == nil`, `l.Remove(e)` into calls on the element's list (T2, `internal/translate/listhandles.go`); container/ring as an owned ring with a cursor (T3); sanitize, stdcov, docs (T4). Design 0067.
- **Results:** differential tests equal to Go over the whole API, including the LRU pattern, removal while walking, removed/foreign/reused-slot handles; stdlib coverage 97/176 at merge (101 with M84).
- **Decisions (delegated):** stale or foreign handles give Go's own result where Go does not need the removed value (`Next`/`Prev` nil, moves no-ops, inserts nil) and panic only where Go would return a value GBC no longer holds: a refinement of the human's "stale handle panics" rule, never unchecked; `l.Remove(e)` as a statement detaches (the value stays readable until the slot is reused, as Go's LRU idiom needs); `Init` gives the list a new identity; `PushBackList` copies only numbers, booleans and strings.
- **Plan change:** the planned rejection of `e.List()` was dropped (Go's Element has no such method).
- **Follow-ups:** `e.Value == nil` rejected; returning `e.Value` as an owned `any`; helpers that receive only a `*list.Element`.
- Full check, sanitize and tsan green on c7c511bf (with M84).
- Commits: `git log --grep '^M74'`.

## Goal
`container/list` and `container/ring` are doubly linked: every element
points to its neighbours and its list (25 borrowing-struct
diagnostics). Ownership forbids the cycles directly. Provide Go's API
over a representation GBC accepts: an index arena owned by the list
(elements are handles), or `rc` with weak back-links.

## Packages (survey, 2026-12-05)

| package | lines | diagnostics | blockers |
|---|---|---|---|
| `container/list` | 235 | 28 | borrowing-struct 25, translate 3 |
| `container/ring` | 136 | 2 | translate 2 |
| **total** | 371 | 30 | |

## Decided by the human (2026-12-06, soundness)
- **Representation:** the List (and Ring) owns its nodes in an arena;
  `*Element` becomes a handle (index plus generation counter, plus the
  owning list's identity). Using a handle after its element was removed,
  or with another list, is a run-time panic, never memory unsafety. No
  rc/weak; no runtime changes needed.
- Go's "`e.Next()` after `Remove(e)` returns nil" behaviour should be
  kept if the handle design allows it; otherwise record the divergence.

## Decided (2026-12-06, delegated)
- **Representation** (open question 1): the human's arena with
  handles (0067 decision 1). A handle holds the list's identity, a slot
  index and the slot's generation; no pointer. Freed slots are reused
  oldest first; a slot whose generation is exhausted is retired.
- **Go-syntax presentation** (0067 decisions 2-3): Go programs keep
  `*list.Element`, `e.Next()`, `e.Value`; the translator rewrites
  them to list-centric GBC calls (`L.Next(e)`, `L.Value(e)`) after
  finding the element's list `L` in the function (where it was made,
  what it was passed to, else the only list in reach); none or two
  lists is a translate error naming the element. A wrong choice is
  caught at run time by the identity check.
- **`Value any` in and out** (open question 2): insertions and
  `e.Value = x` move the value in; `v := l.Remove(e)` moves it out;
  `l.Remove(e)` as a statement detaches the element and keeps its
  value readable until the slot is reused (Go's LRU eviction reads it
  after `Remove`); reading `e.Value` borrows the list.
- **Stale and foreign handles** (0067 decision 6): Go's result
  wherever it does not need the element's old value (`Next`/`Prev`
  nil, moves and removals no-ops, insertions at a foreign mark nil);
  a panic where it does (`e.Value` of a reused slot or of an element
  of another list, `v := l.Remove(e)` of one). This refines the
  human's "panic" to keep Go's defined results; it is no weaker (every
  access is still checked) and is recorded as a delegated decision.
- **`e.Next()` after `Remove(e)`** returns nil, as Go's (kept: the
  detached slot keeps its generation until reused; after reuse the
  handle is foreign to the slot and `Next` still returns nil).
- **Iteration while mutating** works unchanged (handles are copied).
- **`PushBackList`/`PushFrontList`** copy values whose dynamic type is
  a boolean, number or string and panic on others (`any` cannot be
  cloned); self-insertion is a borrow error. **`Init`** gives the list a new
  identity (old handles become foreign; Go silently keeps old
  elements linked into the reset list) and returns nothing.
- **Ring** (0067 decision 9): the `ring.Ring` value owns its arena and
  a cursor; `Next`/`Prev`/`Move` consume it and return the moved
  ring, so `r = r.Next()` works and a second live pointer into one
  ring is "used after it was moved"; `Value`/`SetValue`, `Do` with a
  borrowing callback, `Link` of two distinct rings (both consumed),
  `Unlink` into a new owned ring.
- **Design doc** (open question 3): 0067, accepted under the
  delegation.

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.

## Design
[0067](../../docs/design/0067-linked-containers.md): arena-owned nodes,
`Element` handles (identity, index, generation), the translator's
list-centric rewrite and list inference, value moves, the stale and
foreign handle table, ring as an owner with a consuming cursor.

## Out of scope
- Elements used in a function that cannot name their list (a helper
  taking only `*list.Element`): rejected; a `//gbc:list` directive is
  an unresolved question of 0067.
- Several live pointers into one ring; `PushBackList` of
  non-basic values (panics).

## Acceptance (milestone)
- `container/list` and `container/ring` provide Go's whole exported
  API in the 0067 forms; differences listed in docs/limitations.md.
- Differential tests against Go (outputs equal) covering every
  exported function and method, iteration while removing, the LRU
  shape, removed-element reads (Go's results), and the stale/foreign
  cases where GBC panics (expected panics compared as such).
- A gocompat run fixture per package; GBC-syntax run fixtures with
  value-destruction counters; fail fixtures for the ownership
  rejections (value borrow across a mutation, unknown
  list, self `PushBackList`, a second ring pointer).
- `make sanitize` green for the new tests and fixtures; `make stdcov`
  refreshed; docs/gbc_vs_go.md §10, README package list,
  docs/testing.md counts, 0014's package table updated.

## Tasks
[M74-linked-containers.tasks.yaml](M74-linked-containers.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | container/list library: arena, handles, Go's API plus the list-centric accessors, stale/foreign checks; GBC-syntax run and fail fixtures | — |
| T2 | translator: Go programs over container/list (types, nil, `e.Next`/`Prev`/`Value`, `Remove` forms, list inference, `e.List` rejection); translate goldens; differential test; gocompat and fail fixtures | T1 |
| T3 | container/ring library and its translation (consuming cursor moves, `Value`, `Do`, `Link`, `Unlink`, nil ring); differential test; gocompat and fail fixtures | T2 |
| T4 | Wrap-up: sanitize, stdcov, docs (limitations, gbc_vs_go §10, README, testing counts, 0014, 0067 status) | T1-T3 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-06 | `e.List()` dropped from decisions, out of scope, acceptance and T2's acceptance: Go's `*list.Element` has no `List` method (its `list` field is unexported), so there is nothing to reject; found in T2 | delegated (the human's delegation of 2026-12-05) |
