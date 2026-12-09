---
id: M100-application-corpus
title: A real application in the corpus
status: queued
priority: 69
summary: Add one or two multi-package Go applications (a cobra/pflag CLI) to the ecosystem corpus to measure whole programs, not just libraries
---

# M100: A real application in the corpus

Queued 2026-12-09. Not planned or approved yet.

## Goal
The corpus measures 28 small libraries. Add one or two pure-Go,
permissively licensed, multi-package applications (a CLI built on
cobra and pflag, under about 30k lines) to `ecosystem/corpus.txt`,
with the same status tracking, and record what blocks them. The
result shows how far GBC is from compiling a complete program.

## Open questions (planning)
- Which application(s); criteria as M50's (docs/ecosystem.md).

## Depends on
- M94, M97 (otherwise the result is "blocked" by known causes).
