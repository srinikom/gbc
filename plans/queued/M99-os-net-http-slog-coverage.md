---
id: M99-os-net-http-slog-coverage
title: Fill out os, net, net/http and log/slog
status: queued
priority: 67
summary: Provide the missing functions of the packages real programs use most (about 360 in os, net, net/http and log/slog by stdcov, 2026-12-09)
---

# M99: Fill out os, net, net/http and log/slog

Queued 2026-12-09. Not planned or approved yet.

## Goal
docs/stdlib-coverage.md (2026-12-09) shows the largest gaps in
packages GBC already provides: `net` 46 / 205, `net/http` 73 / 150,
`os` 66 / 131, `log/slog` 48 / 108. Real programs reach these far more
often than the missing packages of M77-M83. Provide the missing
functions and methods, worst-used first, each with differential tests
against Go.

## Open questions (planning)
- Order inside each package (by corpus and Go by Example use, then by
  M100's application).
- Which members are out of scope by design (raw syscalls, file
  descriptors handed to cgo, ...), listed in docs/limitations.md.
- `reflect` (49 / 158) stays with M92 and its successors.

## Depends on
- None; can run beside M80 and M76.
