---
id: M0-skeleton
title: Project skeleton
status: done
priority: 0
shipped: 2026-11-13
summary: Go module, phase packages, CLI, design docs
---

# M0: Project skeleton

## Goal
A Go module with one package per compiler phase, the `gbc` CLI and the first
design documents, so that later milestones have a place to land.

## Acceptance (milestone)
- `go vet ./...` and `go test ./...` run.

## Design
[0001-ownership-model](../../docs/design/0001-ownership-model.md),
[0002-architecture](../../docs/design/0002-architecture.md).

---
## Retrospective
Delivered together with M1–M5 (see M5 for the shared retrospective).
Commits: `ef69dda` (initial compiler), `15c4239` (architecture doc, README).
