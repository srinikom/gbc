---
id: M96-corpus-triage
title: Ecosystem corpus re-run and blocker triage
status: done
priority: 61
approved: 2026-12-09
shipped: 2026-12-09
approval: delegated by the human (2026-12-09: "yes go ahead" to the corpus-first sequence)
summary: Re-run the 57-package corpus on current main and record each blocked package's first real cause, so M94, M97, M92 and M98 are scoped by data
---

# M96: Ecosystem corpus re-run and blocker triage

Queued 2026-12-09 (the human agreed the sequence M96, M94, M97, M92,
M98, M80/M99, M76, M100, then M77-M83). Approved 2026-12-09 under the
human's delegation, on main 4e5e0b1b. Measurement only: no design doc
(no semantics change).

## Retrospective
Closed 2026-12-09 (close-out under the human's delegation).
- **Shipped:** corpus re-run on main be4d15a2 and a triage of all 51
  blocked packages by first cause and owning plan (T1, 32f6cfa1); 14
  repros (B1-B7 for M97, N1-N7 for causes no plan owned), the missing
  library members the corpus reaches, and re-scoping requests (T2,
  0bfc53b7).
- **Results:** statuses unchanged except go-humanize (math/big found;
  now blocked by `*big.Int` globals). Owners: M94 23, M92 8, M97 8,
  M98 4, M80 1, M76 1, out of scope 1, no plan 5.
- **Plan changes applied at close-out:** M94 re-scoped (ordered by
  packages unblocked, the five unowned causes folded in, a
  "record the next blocker" acceptance rule); M97 re-scoped around
  shapes B1-B7, adding x/mod/sumdb/storage, with the field-copy versus
  lifetime decision first.
- **Surprises:** gorilla/mux's only error is the translator rejecting
  its own inferred `//gbc:result`, hiding 42 others; the harness missed
  "mark ... //gbc:" suggestions (fixed as maintenance, f470cb3a:
  x/sync/semaphore is `needs-hints`).
- **Lesson:** first-error triage understates the work; every fixing
  plan now re-measures and records the next blocker.
- Checks: corpus re-run and `make ecosystem` ok; fmt, vet, roadmap
  check and the gosrc ecosystem tests ok after the commits; `make
  check` green at be4d15a2 before them (no code changed after).

## Goal
The last full corpus run (docs/ecosystem.md "M91 re-run", 2026-12-06)
predates M73 (math/big), M74, M75, M84, M95 and several fixes. 24 of
the 51 blocked packages are `blocked:translate`, a catch-all whose
causes were never broken down. Re-run the corpus on main and, for
every blocked package, record the first error no directive fixes,
classified by cause, and the plan that owns it (M94, M97, M92, M98,
M76, M80, out of scope) or "no plan".

## Deliverables
- `ecosystem/manifest.txt` rewritten from the run; docs/ecosystem.md
  gains an "M96 re-run" section: before/after table, and a triage
  table (package, first cause, file:line, owning plan).
- Confirm whether math/big unblocked dustin/go-humanize (2 packages).
- For each `blocked:borrowing-struct` package (btree, yaml.v3,
  blackfriday, go-md2man x2, x/mod modfile and zip), the struct shape
  that is rejected, with a minimal repro, as M97's input.
- The missing standard-library functions the corpus reaches (os, io,
  flag, ...), as M94's library list.
- Proposed re-scoping of M94 and M97 (plan change requests in Progress).

## Constraints
- Measurement only: no translator or checker changes (bugs found go
  to M94's list). Network needed for `make ecosystem`.

## Tasks
| ID | Summary | Deps |
|----|---------|------|
| T1 | Corpus re-run on main: manifest, "M96 re-run" section, triage table of every blocked package's first cause and owning plan | — |
| T2 | Repros: a minimal program per borrowing-struct shape (M97) and per uncovered translate cause; the missing stdlib functions list (M94); plan change requests re-scoping M94 and M97 | T1 |

## Plan changes
| Date | Change | By |
|------|--------|----|

## Out of scope
- Fixing anything; adding modules to the corpus (M100).
