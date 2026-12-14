---
id: M97-borrowing-struct-shapes
title: Borrowing-struct shapes in real modules
status: done
priority: 63
approved: 2026-12-09
shipped: 2026-12-11
approval: delegated by the human (2026-12-09); design 0073 raises no soundness question on the chosen path (decision 1 (A), decision 7 (a))
summary: Accept the struct shapes that block btree, yaml.v3, blackfriday, go-md2man and x/mod (modfile, zip), and library borrowing structs as fields (absorbs M93)
---

# M97: Borrowing-struct shapes in real modules

Queued 2026-12-09. Absorbs M93 (borrowing library structs as fields,
dropped into this plan the same day). Approved 2026-12-09 under the
human's delegation (design 0073), on main 897265f8.

## Retrospective
Closed 2026-12-11 (close-out under the human's delegation, by the
coordinator).
- **Shipped:** `//gbc:clone` on fields and types, in source and
  `gbc.hints` (T1, b9d09ed7); suggestions that converge, store-site
  clones, `-clone` for B4 (T2, 40006392); the B1-B4 corpus measurement
  (T3, dd4e4eb6); handle identity `==`/`!=` on shared handles (T4,
  cb314234); `&x` of a local of a shared type as a handle (T5,
  47eeb4fc); library borrowing structs as fields (T6, a8c73dab); a
  receiver stored in a struct literal and lent to callbacks as `I[_]`
  (T7, 1e2248b3); the corpus re-run and docs (T8, b6ffe0a4). Design
  0073 (implemented).
- **Results:** five of the eight packages unblocked (needs-hints):
  blackfriday, go-md2man (2), x/mod modfile and zip; yaml.v3 moved to
  its reflect blocker (M92); btree, sumdb/storage and shlex reach
  later shapes (docs/ecosystem.md "M97 re-runs").
- **Plan change request (T3):** modfile's and zip's comma-ok map read
  in an `if` header was fixed as maintenance (8157c814), not in M97;
  their next blocker is `print.go:98`, an interface method whose
  result is a mutable borrow of its receiver: a design decision,
  listed in M108.
- **Decisions:** defaults under the delegation of 2026-12-10, pending
  review (progress/M97 Decisions): stale and non-qualifying `//gbc:clone`
  errors; one field directive per qualifying field; library borrowing
  types limited to single-lifetime standard structs; only a pointer
  receiver stored in a `*T` field borrows; inferred callback specs;
  shared locals rewritten to Go's heap form. The human accepted the
  library borrowing types default on 2026-12-11; the others stay pending
  review.
- **Surprises:** T7's receiver rule also caught assignments and
  regressed two needs-hints packages; only T8's full corpus run found
  it (fixed as maintenance 8f56223a). The expected next blocker for
  modfile (shared `*Line` handles as `Expr`) was not reached.
- **Lesson:** run the corpus manifest check in the task that makes
  more structs borrowing (proposed AGENTS.md change in progress/M97,
  left for the human).
- **Follow-ups (M108):** shlex's conversion of a borrowing struct
  returned by value (`shlex.go:147`), btree's generic shared-handle
  gaps, sumdb/storage's retry loop reusing a moved `Transaction`,
  modfile's `print.go:98`; the held lock goes to M98.
- Full check green at b6ffe0a4 (coordinator batch run 2026-12-11).
- Commits: `git log --grep '^M97'`.

## Goal
Eight corpus packages are blocked by borrowing-struct shapes
(docs/ecosystem.md "M96 re-run"): google/btree, gopkg.in/yaml.v3,
russross/blackfriday/v2, cpuguy83/go-md2man/v2 (two packages),
golang.org/x/mod/modfile, golang.org/x/mod/zip and
golang.org/x/mod/sumdb/storage. M96 found seven shapes (repros B1-B7 in
progress/M96-corpus-triage.md "T2 findings"):

- **B1** a boxed borrowing struct returned from a function
  (blackfriday, go-md2man);
- **B2** a borrowing struct as a callback parameter (go-md2man,
  blackfriday);
- **B3** in a slice or as a field of another struct (yaml.v3,
  modfile's `Comments`);
- **B4** in an interface (modfile, zip);
- **B5** a pointer field set to `&local` that Go moves to the heap
  (btree);
- **B6** a struct literal storing the receiver pointer
  (sumdb/storage);
- **B7** a library borrowing struct as a field (shlex's
  `bufio.Reader` in `Tokenizer`; M93's goal, absorbed).

Expected outcome, stated honestly: M97 moves each package's *first*
blocker; it is not expected to unblock any of them fully. After the
field copies (0073 decisions 1-3), blackfriday and go-md2man next need
their linked `*Node` tree shared (`//gbc:shared` + `//gbc:weak` hints,
handle identity: in M97; a weak-field assignment bug: a maintenance
fix), yaml.v3 reaches reflect (M92), modfile and zip need shared
`*Line` handles as `Expr` interface values (not in M97: a follow-up
plan), btree needs shared nodes used from goroutines and a self-guarded
free list, sumdb/storage needs Go's "caller holds the lock" (M98).

## First decision (planning): answered
0073 decision 1: owned copies (A), through a field- or type-level
`//gbc:clone` (decision 2) that `gbc.hints` can address. Lifetimes (B)
do not fit any of the three packages: each borrows from itself
(blackfriday children from their parent's `content`, yaml.v3's event
from the parser beside it, modfile's `LineBlock` from the `Line` it
then owns). B5 reduces to 0040 shared handles plus two gaps (the
address of a local of a shared type; handle identity). B6 reduces to
0052's boxes and `I[_]` plus translator inference, with the held-lock
question handed to M98. B7 reduces to existing rules; shlex's payoff
also needs M94 T12 (`(*Lexer)(p)`).

## Decided
- **d1 (delegated, 2026-12-09):** owned copies (A) for sub-slice
  fields, only where the source or `gbc.hints` says so; lifetimes (B)
  not pursued (each corpus package borrows from itself; B's new forms
  would be the human's soundness decisions); shared arrays (C) not
  proposed.
- **d2 (delegated):** `//gbc:clone` on a field or a struct type (hints:
  `field T.f`, `type T`); qualifying fields are slices of exactly
  copyable, non-owning elements; copies keep nil-ness and have `cap ==
  len`; one `-explain` note per field.
- **d3 (delegated, bug fixes):** suggestions name the field (or the
  hints line) once; a per-statement `//gbc:clone` at a store does what
  0040 says; use-site clones are stale; `-clone` covers B4.
- **d4 (delegated):** library borrowing structs as fields by inference;
  no new form.
- **d5 (delegated):** handle identity accepted (0012's open
  `same(a, b)`).
- **d6 (delegated):** `&x` of a local of a shared type: the local is a
  handle.
- **d7 (delegated):** B6 by borrow inference (`I[_]` callback
  parameters); the held lock left rejected (option a) and handed to
  M98 (0074). Option (c), a run-time held-lock check, was not chosen.
- **One plan** (delegated): T4, T5 and T7 stay here (B5 and B6 are in
  M97's goal).

## Out of scope
- Lifetimes for B1-B4 and the borrow-carrying forms they would need
  (borrowing values in slices, maps, `rc`).
- Shared handles as interface values (modfile's next blocker): a
  follow-up plan.
- Shared byte arrays.
- The two bugs found while measuring (codegen temp for an `append`
  spread through a box; a weak-field upgrade on an assignment's left
  side): maintenance fixes with regression fixtures.

## Depends on
- M96 (done). M68, M91 (done). M94 (T12, for shlex's re-run only; not
  a hard dependency of any task).

## Tasks
[M97-borrowing-struct-shapes.tasks.yaml](M97-borrowing-struct-shapes.tasks.yaml).
Design: [0073](../../docs/design/0073-borrowing-struct-shapes.md).

| ID | Task | Deps |
|----|------|------|
| T1 | `//gbc:clone` on fields and types, in source and hints (0073 d1, d2) | — |
| T2 | Suggestions that converge; per-statement `//gbc:clone` at stores; `-clone` for B4 (d3) | T1 |
| T3 | Corpus measurement of B1-B4 with the suggested hints; next blockers | T2 |
| T4 | Handle identity `==`/`!=` on shared handles (d5) | — |
| T5 | `&x` of a local of a shared type becomes a handle (d6, B5) | T4 |
| T6 | Library borrowing structs as fields (d4, B7, from M93) | — |
| T7 | Receiver stored in a literal, passed to a callback as `I[_]` (d7, B6; held lock left to M98) | — |
| T8 | Corpus re-run, docs, full `make check` | T1-T7 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-11 | T3's request (modfile's and zip's comma-ok map read in an `if` header): fixed outside the plan as maintenance 8157c814; no change to M97's tasks | planning, delegated (coordinator, 2026-12-11) |
