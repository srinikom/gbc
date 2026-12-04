---
id: M42-reflection-encoding
title: Struct tags, type descriptors, encoding and templates
status: queued
approved: 2026-11-21
priority: 42
summary: Struct tags and compiler-emitted type descriptors with an internal reflect-lite API, serving encoding/json (v1 and v2 core calls), encoding/xml and text/template (0038)
---

# M42: Struct tags, type descriptors, encoding and templates

Moved back to queued 2026-12-03 (human): not part of branch `go-compatible-directives`. No task started. Its 2026-11-21 approval is kept for reference; reactivating it is a planning decision.

Queued 2026-11-21 from the Go by Example run (M37 has the table);
planned in the 2026-11-21 planning session.

## Goal
Go by Example's json (run with `GOEXPERIMENT=jsonv2` on the Go side), xml
and text-templates build, translate and match `go run`.

## Design
[0038-type-descriptors](../../docs/design/0038-type-descriptors.md)
(`Status: accepted`). Decisions taken in the 2026-11-21 planning session:
- **Compiler type descriptors** with thunks for every ownership
  operation, consumed through an internal reflect-lite API; no public
  `reflect`.
- **JSON: v1 plus v2's core calls** (`Marshal`, `Unmarshal`,
  `MarshalWrite`, `UnmarshalRead`) over one engine.

## Constraints
- Values built or walked through descriptors obey GBC ownership (no
  leaks on decode errors: `-leakcheck` fixtures).
- Descriptors only for reachable types; code size measured on the
  benchmark programs (no growth for programs not using these packages).
- Depends on M37, M41 (`bytes`, slog) and M38.

## Out of scope
Public `reflect`, `html/template`, `encoding/gob`, `encoding/csv`
(separate small work if wanted).

## Acceptance (milestone)
- `make gobyexample`: json, xml, text-templates `ok`.
- Differential tests vs Go (json v1, v2 with GOEXPERIMENT, xml,
  text/template); fuzz `json.Unmarshal` and the template parser 120 s
  clean; `make check`, `make sanitize` green.
- 0038 `Status: implemented (M42)`; 0001 (struct tags), 0014, 0016,
  gbc_vs_go, `docs/limitations.md`, `docs/performance.md` (code size,
  json speed vs Go), `docs/testing.md` updated.

## Tasks
[M42-reflection-encoding.tasks.yaml](M42-reflection-encoding.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | Struct tags (0038 decision 1); descriptors and thunks (decision 2); reflect-lite (decision 3); emission granularity decided by measurement (recorded in 0038) | — |
| T2 | `encoding/json` v1 (decision 4) incl. dynamic `any` values, Marshaler interfaces; differential tests, fuzz | T1 |
| T3 | `encoding/json/v2` core calls (decision 4) | T2 |
| T4 | `encoding/xml` (decision 5) | T1 |
| T5 | `text/template` (decision 6); fuzz parser | T1 |
| T6 | Translator (decision 7), manifest flips, docs, milestone acceptance | T3, T4, T5 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
