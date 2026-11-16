---
id: M4-verification
title: Verification infrastructure
status: done
priority: 4
shipped: 2026-11-13
summary: Fixture harness, Go cross-check, fuzzing, mutation tests, GC-free dependency test
---

# M4: Verification infrastructure

## Goal
Automate every kind of evidence AGENTS.md asks for: fixture harness, Go
cross-check, fuzzing, mutation tests and a GC-free dependency test.

## Acceptance (milestone)
- All of it runs under `go test ./...`.

---
## Retrospective
- **Shipped:** `TestRunFixtures`, `TestFailFixtures`, `TestGoCompat`, `FuzzCompile`, `TestMutations`, `TestNoGCDependencies` (`d7284df`, `15c4239`).
- **Surprises (fuzzing):** stack overflow on self-containing struct types; no diagnostic when calling a struct field.
