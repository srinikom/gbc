---
id: M1-core-language
title: Core language
status: done
priority: 1
shipped: 2026-11-13
summary: Scalars, strings, structs, arrays, slices, boxes, functions, methods, control flow, fmt subset
---

# M1: Core language

## Goal
Compile the core of Go to C: scalars, strings, structs, arrays, slices, owning
boxes, functions, methods, multiple results, control flow, constants/`iota`
and a `fmt` subset.

## Acceptance (milestone)
- Run fixtures match their goldens, and real Go where the program is Go-compatible.

---
## Retrospective
- **Shipped:** frontend (go/parser), type checker, IR, C backend, runtime; run fixtures with a Go cross-check (`05149f7`).
- **Surprises:** range/panic/discard lowering and Go's float formatting threshold were wrong at first; the Go cross-check found them.
- Commits: `ef69dda`, `05149f7`.
