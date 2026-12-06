---
id: M88-float32-complex64
title: float32 and complex64
status: queued
priority: 80
summary: float32 as a Copy type (C float) with conversions, constants, fmt, strconv and math's float32 functions, then complex64 over it
---

# M88: float32 and complex64

Queued 2026-12-05. **Decided by the human (2026-12-05):** queue
`float32` and `complex64` (M69 shipped only `complex128` because GBC
has no `float32`; plans/done/M69-complex-numbers.md). Not planned yet.

## Goal
Add `float32` as a Copy type mapped to C `float`: conversions (with
Go's rounding), untyped constant conversion and overflow errors,
arithmetic with Go's semantics (no excess precision: results rounded to
float32 after each operation, as Go requires), fmt (`%v` of a float32
prints its shortest float32 representation), `strconv.FormatFloat`/
`ParseFloat`/`AppendFloat` with bitSize 32, `math.Float32bits`/
`Float32frombits`, `reflect` kinds, map keys, json/xml/binary encoding;
then `complex64` over it (C `float _Complex`, `real`/`imag` returning
float32, fmt and `strconv` bitSize 64, Go's division algorithm in
float32).

## Open questions (planning)
- C's `FLT_EVAL_METHOD` on x86-64 (SSE: 0, fine) and gcc flags that
  could keep excess precision; differential tests on rounding.
- Which stdlib code switches from float64 workarounds (encoding/binary
  in M70, image/color in M82).

## Constraints
Bit-for-bit differential tests against Go for arithmetic, conversions,
formatting and parsing (a fuzz target); `make sanitize` for new runtime
code.
