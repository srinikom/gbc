---
id: M41-utility-packages
title: Utility standard packages
status: queued
priority: 41
summary: bytes, flag, log and log/slog, encoding/base64, crypto/sha256, math/rand (v1 and v2), maps, regexp, and the remaining fmt verbs (%E, %p) used by Go by Example
---

# M41: Utility standard packages (draft)

Queued 2026-11-21 from the Go by Example run (M37 has the table).

## Goal
Make these examples build, translate and match `go run` (random ones
with a fixed seed or by shape): base64-encoding, sha256-hashes,
command-line-flags, command-line-subcommands, logging, random-numbers,
stateful-goroutines, maps, regular-expressions, string-formatting.

Missing today: `bytes` (Buffer and the `strings` mirror), `flag`
(including `FlagSet` subcommands), `log` and `log/slog` (text and JSON
handlers), `encoding/base64`, `crypto/sha256`, `math/rand` and
`math/rand/v2` (PCG, ChaCha8), `maps` (`Keys`, `Values`, `Equal`,
`Clone`), `regexp` (RE2 semantics), `fmt` verbs `%E` and `%p`.

## Open questions (resolve before activating)
- **Write in GBC or translate?** Many of these are self-contained Go
  (base64, sha256, rand, flag): translate Go's sources with `gbc
  translate` and polish (the M34 hybrid approach), or hand-write?
  `regexp` (~6 000 lines) is the test of that route.
- **flag:** `flag.String` returns `*string` pointing into the flag set
  (shared mutable state); GBC shape: a handle indexed after `Parse`, or
  `rc`?
- **`%p`:** pointer printing has no stable meaning in GBC (no pointer
  identity, 0012); reject, or print the box address?
- **`maps.Keys`/`Values`** return iterators in Go 1.23+: depends on M38's
  iterators, or a slice-returning interim API?
- **slog JSON handler** depends on M42's encoding.
- One plan, or split per package group when activating?

Tasks are written when this plan is activated, not before.
