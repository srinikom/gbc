---
id: M41-utility-packages
title: Utility packages translated from Go
status: queued
approved: 2026-11-21
priority: 41
summary: bytes, encoding/base64 and hex, crypto/sha256, math/rand and rand/v2, maps, flag (handles), log and log/slog, regexp, and the %E/%p fmt verbs, translated from Go and hand-polished with Go as the oracle (0037)
---

# M41: Utility packages translated from Go

Moved back to queued 2026-12-03 (human): not part of branch `go-compatible-directives`. No task started. Its 2026-11-21 approval is kept for reference; reactivating it is a planning decision.

Queued 2026-11-21 from the Go by Example run (M37 has the table);
planned in the 2026-11-21 planning session.

## Goal
Go by Example's base64-encoding, sha256-hashes, command-line-flags,
command-line-subcommands, logging, random-numbers, stateful-goroutines,
maps, regular-expressions and string-formatting build, translate and
match `go run` (random and time output by shape), and the stdlib gains
a repeatable Go → GBC route.

## Design
[0037-utility-packages](../../docs/design/0037-utility-packages.md)
(`Status: accepted`). Decisions taken in the 2026-11-21 planning session:
- **Translate first, hand-polish**: Go input under `stdlib/_go/<pkg>`,
  GBC output under `stdlib/_src/<pkg>`, `make stdlib-translate` drift
  check, Go as the differential oracle; hand-write where translation
  fails and record why.
- **flag via handles** (`flag.Ptr[T]`, `Get`/`Set`), with translator
  rewrites of `*p` and `StringVar(&v, ...)`.

## Constraints
- Translator gaps found here are fixed as maintenance or filed as plan
  change requests, not worked around silently.
- Depends on M38 (iterators for `maps`, `slices.Sorted`) and M37.
- Licensing: Go's BSD license header kept on Go inputs.

## Out of scope
`crypto` beyond hashes (no ciphers/TLS), `math/big`, `encoding/binary`
(unless needed by a listed package), slog struct values before M42.

## Acceptance (milestone)
- `make gobyexample`: the 10 examples above `ok` or `shape`.
- Differential tests per package; fuzz targets for `regexp` and base64;
  `make stdlib-translate` clean; `make check`, `make sanitize` green.
- 0037 `Status: implemented (M41)`; 0014, 0016, gbc_vs_go,
  `docs/limitations.md`, `docs/testing.md`, `docs/performance.md`
  (regexp and sha256 vs Go) updated.

## Tasks
[M41-utility-packages.tasks.yaml](M41-utility-packages.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | Hybrid infrastructure (0037 decisions 1–2): `stdlib/_go`, `make stdlib-translate`, differential harness; first package `bytes` | — |
| T2 | `encoding/base64`, `encoding/hex`, `crypto/sha256` (+ `hash`) | T1 |
| T3 | `math/rand`, `math/rand/v2` (goroutine-safe globals) | T1 |
| T4 | `maps` (with M38 iterators) | T1 |
| T5 | `flag` with handles and FlagSet; translator rewrites (decision 4) | T1 |
| T6 | `log`, `log/slog` (text and JSON handlers) | T1 |
| T7 | `regexp`, `regexp/syntax`; fuzz against Go | T1 |
| T8 | `fmt` `%E` and `%p` (decision 5) | — |
| T9 | Manifest flips, docs, performance notes, milestone acceptance | T2, T3, T4, T5, T6, T7, T8 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
