---
id: M90-package-init-order
title: Goroutines started during initialization; init-only registries
status: queued
priority: 60
summary: Hold goroutines started during package initialization until main starts (closes a soundness hole found in M86), then allow //gbc:registry globals written only during initialization (crypto.RegisterHash, image.RegisterFormat, sql.Register)
---

# M90: Goroutines started during initialization; init-only registries

Queued 2026-12-05 in Wave 2. **Decided by the human (2026-12-05):**
1. A goroutine started during package initialization can race with the
   initializers that run after it (M86 reproduced it under TSAN; Go
   input that does it is rejected since M86 T3, hand-written GBC is
   still accepted). Fix: **hold until main** — the runtime queues such
   goroutines and starts them when `main` begins.
2. Registries filled by other packages' `init` (`crypto.RegisterHash`,
   `image.RegisterFormat`, `database/sql.Register`, `gob.Register`):
   **init-only registration** — a `//gbc:registry` global may be written
   only during package initialization (any package, before `main`
   starts; sound once (1) holds) and read only after `main` starts.

## Open questions (planning)
- Goroutines that block on channels during init (Go programs that wait
  in init for a goroutine they started deadlock under hold-until-main):
  detect and report as a fatal error naming the rule?
- How the checker proves "read only after main starts" for a registry
  (functions reachable from initializers may not read it).
- Translator: recognize the register/lookup shapes; M86's
  `pkgs/fail/registry` fixture becomes a run fixture.

## Constraints
Adversarial fixtures (a read from an initializer, a write after main
starts, a goroutine from init reading a later-initialized global, now
run); `make tsan`; never weaken a rejection.
