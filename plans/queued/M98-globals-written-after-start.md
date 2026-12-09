---
id: M98-globals-written-after-start
title: Package-level variables written after start-up
status: queued
priority: 65
summary: Package variables that real modules write after init (samber/lo's three packages), within a rule the human approves
---

# M98: Package-level variables written after start-up

Queued 2026-12-09. Not planned or approved yet.

## Goal
Three corpus packages (samber/lo, lo/internal/xtime, lo/it) are
`blocked:global-mutation`: they write package-level variables after
initialization. M86 accepted set-once globals and M90 registries;
getopt's `CommandLine` (a capturing literal) stays rejected by the
human's decision (2026-12-06). Find what lo writes and when, and
propose a rule (for example, a guarded global behind a lock, or
writes from main before any goroutine starts).

## Open questions (the human decides: soundness)
- Which writes may be accepted, and what makes them race-free and
  free of dangling borrows. Never accept a permissive rule without the
  human's decision.

## Depends on
- M96 (triage of what lo actually writes).
