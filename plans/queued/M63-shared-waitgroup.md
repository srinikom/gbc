---
id: M63-shared-waitgroup
title: A counting WaitGroup shared through arc
status: queued
priority: 55
summary: Accept a sync.WaitGroup stored in a struct or passed by pointer (errgroup, singleflight) as a counting WaitGroup shared through arc whose goroutines may not borrow
---

# M63: A counting WaitGroup shared through arc

Queued 2026-12-05. **Decided by the human (2026-12-05):** option (b) of
design 0043 decision 7 (progress/M61-translator-corpus-gaps.md Blockers):
a counting WaitGroup type whose goroutines may not borrow, shared through
`arc`. Not planned yet.

## Goal
A `sync.WaitGroup` stored in a struct field or passed by pointer and
shared with goroutines (`errgroup.Group.wg`, singleflight's `call.wg`;
6 corpus errors in samber/lo and others) is rejected today: the
goroutines it waits for are not scoped by any local, so their borrows
cannot be bounded. Translate such WaitGroups to a counting kind shared
through `arc`, whose `Add`/`Done`/`Wait` work from any owner, and require
that goroutines counted by it borrow nothing (only owned or `arc` data,
as `go` statements already do). The local, scoped `wg.Go` form (M61 T7)
is unchanged.

## Open questions (planning)
- The type: a new `sync` type in GBC syntax, or the existing WaitGroup
  with a second (shared) mode chosen by the translator?
- How the enclosing struct becomes shared (the struct moves into `arc`;
  what that does to its other fields and methods).
- Diagnostics when a counted goroutine borrows (stable wording, fail
  fixtures).
- Corpus target: which packages move off `waitgroup`.

## Constraints
Never weaken a rejection: a goroutine that borrows stays rejected;
compile-pass and compile-fail fixtures; `make tsan` green.
