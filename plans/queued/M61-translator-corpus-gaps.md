---
id: M61-translator-corpus-gaps
title: Translator gaps found by the ecosystem corpus
status: queued
priority: 2
summary: The translator accepts the ordinary Go that blocks most of the ecosystem corpus (not-addressable call and slice expressions, printing interface values, package variables written after init, pointer fields compared with nil, errors.As forms, string/byte conversions, WaitGroup patterns, error globals re-exporting another sentinel), each class measured by the corpus manifest
---

# M61: Translator gaps found by the ecosystem corpus (idea)

Queued 2026-12-05 (planning session, human). Revisited 2026-12-05 (planning session, human): the queue was re-read for the Go-source approach (Go plus `//gbc:` directives, gbc-tagged GBC twins as the escape hatch, the standard library written in Go under `stdlib/gosrc` and lowered by `stdlib/lower`, M53) and reordered by the ecosystem corpus (`docs/ecosystem.md`).

## Background
M50's corpus (`docs/ecosystem.md`, "Translator rejections") shows that
after missing standard-library packages and `reflect`, the largest
blockers are translator rejections of ordinary Go, not ownership
conflicts a directive resolves:

| Class | Packages | Errors | What it is |
|---|---|---|---|
| `not-addressable` | 21 | 43 | a call or slice expression that must be borrowed (fix: a temporary) |
| `fmt-interface` | 17 | 121 | printing interface values |
| `global-mutation` | 12 | 35 | package variables written after init |
| `nil-reference` | 8 | 90 | pointer fields compared with nil, which GBC references cannot be |
| `errors-as` | 7 | 7 | `errors.As` outside the translated forms |
| `string-bytes` | 6 | 51 | string/`[]byte` conversions |
| `waitgroup` | 6 | 18 | WaitGroup patterns other than the scoped forms ("GBC WaitGroups only run goroutines ...") |

M45 (error globals initialised from another sentinel, `var ErrX =
pkg.ErrY`, accepted only in the standard library since M40 T2) is
folded in here (human, 2026-12-05).

## Goal
Each class above is translated (or, where GBC cannot match Go, rejected
with a directive or a precise reason), with run and fail fixtures, and
the corpus manifest moves the packages it blocked to their next
blocker. `docs/ecosystem.md` says the first two are mechanical.

## Open questions
- Which classes need a design decision (likely `global-mutation`:
  0013's rules for package variables; `nil-reference`: nil-able
  borrows; `waitgroup`: which unscoped patterns are sound) and which are
  maintenance-sized translations.
- M45's questions: allowed initialisers (only sentinels, or any
  compile-time `error`), initialisation order across packages (0013),
  amendments to 0014 and 0028.
- Order by packages unblocked, re-measured after each class (later
  classes hide behind earlier ones).
