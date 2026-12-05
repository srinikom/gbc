---
id: M41-utility-packages
title: Utility packages written in Go (stdlib/gosrc), ordered by the corpus
status: queued
approved: 2026-11-21
priority: 3
summary: bytes first (it blocks 9 corpus packages), then math/bits, encoding/base64 and hex, regexp, crypto/sha256, math/rand and rand/v2, the functions missing from existing packages, flag, log and log/slog, and the %E/%p fmt verbs, written in Go with directives under stdlib/gosrc and lowered by stdlib/lower (M53 pipeline), with Go as the oracle (0037, to be amended)
---

# M41: Utility packages translated from Go

Revisited 2026-12-05 (planning session, human): the queue was re-read for the Go-source approach (Go plus `//gbc:` directives, gbc-tagged GBC twins as the escape hatch, the standard library written in Go under `stdlib/gosrc` and lowered by `stdlib/lower`, M53) and reordered by the ecosystem corpus (`docs/ecosystem.md`).

**Revised scope (human, 2026-12-05).** The approach of 0037 decisions
1-2 (Go input under `stdlib/_go`, translated GBC under `stdlib/_src`,
`make stdlib-translate`) is superseded by M53's pipeline: packages are
written in Go with directives under `stdlib/gosrc/<path>` (GBC-only
parts in gbc-tagged files) and lowered by `go run ./stdlib/lower`. `maps`
exists (M38, kept GBC by M53 T3). The order follows the corpus
(`docs/ecosystem.md` "What to do first"): `bytes` (blocks 9 packages,
and `bytes.Buffer` is behind cascade errors), `math/bits`,
`encoding/base64`, `regexp`, `crypto/sha256`, `math/rand`, then the
functions missing from packages GBC has (`math.Modf`, `math.Pow10`,
`io.ReadFull`, `runtime.GOOS`, `strings.NewReader`,
`strings.NewReplacer`), then the rest of the Go by Example list (`flag`,
`log`/`slog`, `fmt` `%E`/`%p`). 0037 needs an amendment (decisions 1-2,
and decision 4's `flag.Ptr[T]` handles, designed when users wrote GBC:
in Go source `flag.String` returns `*string`, so the question is which
directive or lowering gives Go's sharing). The tasks file is rewritten
when this plan is reactivated.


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
| 2026-12-05 | Re-scoped (above): M53's stdlib/gosrc pipeline replaces 0037 decisions 1-2; order by corpus impact, `bytes` first; tasks to be rewritten at reactivation with a 0037 amendment. | human |
