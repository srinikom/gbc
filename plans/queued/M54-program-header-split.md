---
id: M54-program-header-split
title: Per-package headers only
status: queued
priority: 12
summary: Units include only their package's headers and their imports' (no program-wide gbc/program.h), so an exported-type change recompiles importers only, and cold builds recover M51's regression
---

# M54: Per-package headers only (draft)

Queued 2026-12-03 at M51's close-out from its T10 plan change request (human).

## Background
After M51 every C unit still includes `gbc/program.h`, which holds
closure environments and spawn records, shared helpers, instance
prototypes and forward typedefs of composite types, and includes every
package header. So changing an exported type recompiles every user
unit, not only importers as 0041 decision 5 says. M51 T13 also measured
cold builds slower than before M51: a 50-package module +22% (5.54 →
6.76 s) and a program with 3,002 instances +27% (33.5 → 42.6 s), because
helpers once static per unit and compiled only where used are now
compiled once each whether used or not (docs/performance.md, "C package
tree builds").

## Goal
A unit includes its package's `pkg_impl.h`, its `pkg.h` and its imports'
`pkg.h` (plus the runtime header). `TestIncrementalAPI` shows an
exported-type change recompiles the package and its importers only.
Cold builds of the 50-package module are no slower than before M51.

## Open questions (resolve before activating)
- Where closure environments, spawn records and shared helpers go: the
  package that creates them, or per-instance headers under
  `gbc/instances/`.
- Instance prototypes: one header per instance, or per package that uses
  it; how a unit learns which instances it needs without the program
  header.
- Forward typedefs of composite types used across packages (who owns
  `[]a.T` when both b and c use it).
- Whether instance helpers that nothing calls can be dropped at
  generation time to recover cold-build time, and how that stays
  deterministic.
- Measurement baseline: `bench/buildtime.sh` on c2ed868 (pre-M51) and on
  M51's close-out.
