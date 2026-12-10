---
id: M98-globals-written-after-start
title: Package-level variables written after start-up
status: active
priority: 65
approved: 2026-12-09
approval: delegated by the human (2026-12-09); soundness decisions of design 0074 by the human (2026-12-09): 3 (B, interface values in guarded globals), 4 (B, an implicit lock per hook variable), 6 (CLI program state out of M98, to M105)
summary: Package variables that real modules write after init (samber/lo's three packages, google/uuid): defer-first lock pairs, locked package helpers, interfaces in guarded globals, hook variables behind their own lock
---

# M98: Package-level variables written after start-up

Queued 2026-12-09. Approved 2026-12-09 under the human's delegation
(design 0074), on main 3ac64a40.

## Goal
Four corpus packages are `blocked:global-mutation` or blocked by
globals written after initialization: samber/lo, lo/internal/xtime and
lo/it (through xtime's `clock`, replaced by `SetClock`) and
google/uuid (mutex-guarded state written in helper functions, and
`rander` replaced by `SetRand`). M86 accepted set-once globals and M90
registries; getopt's `CommandLine` (a capturing literal) stays
rejected by the human's decision (2026-12-06). Design 0074 lists what
these modules write and when, and the rules (decisions 1-5, 7).

**Expected outcome:** only xtime is expected to reach `ok`. lo and
lo/it then stop in `golang.org/x/text` (no plan owns it), uuid at
`net.Interfaces` (M99). The plan does not promise four `ok`s.

## Out of scope
- Command-line program state written from `main` (cobra's flag
  variables, `version = v`, the command tree: 0074 decision 6, S3):
  M105, after M100 (the human, 2026-12-09).
- Exported hook variables written from other packages (`lo.Assert =
  f`); x/text's init-time edits; `net.Interfaces` (M99).
- Go's "the caller holds the lock" through a stored pointer
  (sumdb/storage's B6, handed over by M97, 0073 decision 7): decision
  2 covers helpers called directly inside a lock region, not
  callbacks reading guarded fields through a stored pointer; recorded
  in 0074's unresolved questions, no task.

## Decided
- (the human, 2026-12-09) 0074 decision 3 (B): owned interface values
  nested in a global's type (`mutex[I]`, `[]I`, maps, structs) are
  accepted in every package; borrowed interfaces stay rejected.
- (the human, 2026-12-09) 0074 decision 4 (B): an unexported hook
  variable replaced without a lock gets its own lock, held for each
  access; `-explain` lists the serialization and deadlock difference.
- (the human, 2026-12-09) 0074 decision 6: CLI program state is out of
  M98 (M105).
- (delegated) d1: a `defer m.Unlock()` immediately followed by
  `m.Lock()` is the lock region `m.Lock(); defer m.Unlock()`.
- (delegated) d2: `//gbc:locked mu` on package-level functions for a
  package-level mutex, inferred for unexported functions called only
  inside lock regions; their writes join the mutex's guarded set
  (0047 decision 5 extended; the guard is checked by the borrow
  checker).
- (delegated) d5 (a): `crypto/rand.Reader` where an owned value is
  needed is a fresh, equivalent reader (a library annotation names
  such stateless singletons).
- (delegated, bug) d7: 0055 decision 4's "no other initializer reads
  it" counts only the variable's own package.

## Depends on
- M96 (done). No dependency on M94; T6 touches
  `internal/translate/globals.go` as M94 does (rebase, not a
  dependency).

## Tasks
[M98-globals-written-after-start.tasks.yaml](M98-globals-written-after-start.tasks.yaml).
Design: [0074](../../docs/design/0074-globals-written-after-start.md).

| ID | Task | Deps |
|----|------|------|
| T1 | `defer mu.Unlock(); mu.Lock()` as a lock region (0074 d1) | — |
| T2 | Lock-holding package-function helpers, inferred; their writes join the guarded set (d2) | T1 |
| T3 | Owned interface values inside mutex-guarded globals (d3 (B), the human) | — |
| T4 | Replaceable hooks: an implicit lock per variable (d4 (B), the human) | T2, T3 |
| T5 | `crypto/rand.Reader` copied as a fresh reader (d5) | — |
| T6 | 0055's initializer check limited to the variable's own package (d7, bug) | — |
| T7 | Corpus re-run, manifest, docs, full `make check` | T1-T6 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-09 | Command-line program state (0074 decision 6) moved out of M98 to a new queued plan, M105-cli-program-state | the human |
