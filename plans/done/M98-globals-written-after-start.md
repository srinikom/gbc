---
id: M98-globals-written-after-start
title: Package-level variables written after start-up
status: done
priority: 65
approved: 2026-12-09
shipped: 2026-12-11
approval: delegated by the human (2026-12-09); soundness decisions of design 0074 by the human (2026-12-09): 3 (B, interface values in guarded globals), 4 (B, an implicit lock per hook variable), 6 (CLI program state out of M98, to M105)
summary: Package variables that real modules write after init (samber/lo's three packages, google/uuid): defer-first lock pairs, locked package helpers, interfaces in guarded globals, hook variables behind their own lock
---

# M98: Package-level variables written after start-up

Queued 2026-12-09. Approved 2026-12-09 under the human's delegation
(design 0074), on main 897265f8.

## Retrospective
Closed 2026-12-11 (close-out under the human's delegation, by the
coordinator).
- **Shipped:** `defer mu.Unlock(); mu.Lock()` as a lock region (T1,
  12abc3cd; d1); package functions run with their caller's
  package-level mutex held, `//gbc:locked` or inferred (T2, ef61ec9d;
  d2); owned interface values nested in package-level variables in
  every package (T3, acd41820; d3 (B), the human); replaceable hooks
  behind a lock of their own, function hooks as `mutex[*func(...)]`
  holding only named functions and capture-free literals (T4,
  82c37219; d4 (B), the human); `crypto/rand.Reader` copied as a fresh
  `rand.NewReader()` (T5, 0fcea478; d5 (a)); 0055's initializer check
  limited to the variable's own package (T6, 9a8e2a05; d7); corpus
  re-run, manifest and docs (T7, e2e2e1b6). Design 0074 (implemented).
- **Results:** as the plan expected: lo/internal/xtime `ok`
  (blocked:global-mutation before), go-homedir `ok`; google/uuid
  needs-hints; samber/lo and lo/it moved from blocked:global-mutation
  to blocked:translate, now only by golang.org/x/text (docs/ecosystem.md
  "M98 re-run").
- **Plan change (T4):** function-typed hooks restricted to named
  functions and capture-free literals; capturing hooks deferred
  (approved by the coordinator under the human's delegation,
  restrictive option, consistent with the human's 2026-12-06 decision
  on capturing literals in globals).
- **Decisions:** defaults under the delegation of 2026-12-10, pending
  review (progress/M98 Decisions): a function called both inside and
  outside lock regions becomes a helper reported at the outside call;
  the stateless-singleton annotation is a translator table
  (`freshGlobals`) plus a GBC-only `rand.NewReader`; hooks are not
  inferred in package `main` (M105's territory) and always use
  `mutex[T]`; function hooks are whole-function-typed variables with
  three use forms, checked by internal/types for user globals. The human
  accepted the hook defaults (`main` excluded, `mutex[T]`, the three
  use forms) on 2026-12-11; the others stay pending review.
- **Surprises:** T4 ran out of context mid-task and landed from a WIP
  patch; excluding package `main` forced its fixtures into library
  packages. TestBottomUp found guard names differing between
  whole-program and bottom-up translation (fixed: names unique per
  package).
- **Follow-ups (M108 blocker table):** function hooks storing
  capturing closures (uuid_test's `timeNow` with `monTime`; needs the
  human's decision on capturing closures in globals); uuid's
  `null.go:86`/`107` `return jsonNull, nil` (a package-level variable
  moved in a two-value return); yaml.v3's `t := resolveTable; t[...] =
  ...` init alias write; golang.org/x/text (lo, lo/it; no plan).
  Command-line program state stays with M105.
- Full check green at e2e2e1b6 (coordinator batch run 2026-12-11).
- Commits: `git log --grep '^M98'`.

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
| 2026-12-11 | T4: function-typed hooks only for named functions and capture-free literals; hooks storing closures with captures are a follow-up (M108; needs the human's decision on capturing closures in globals) | the coordinator under the human's delegation (2026-12-10); restrictive option, consistent with the human's 2026-12-06 decision |
