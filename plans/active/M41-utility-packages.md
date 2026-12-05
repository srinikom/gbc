---
id: M41-utility-packages
title: Utility packages written in Go (stdlib/gosrc), ordered by the corpus
status: active
approved: 2026-12-05
priority: 3
summary: bytes first (it blocks 9 corpus packages), then math/bits, encoding/base64 and hex, regexp, crypto/sha256, math/rand and rand/v2, the functions missing from existing packages, flag, log and log/slog, and the %E/%p fmt verbs, written in Go with directives under stdlib/gosrc and lowered by stdlib/lower (M53 pipeline), with Go as the oracle (0037, amended 2026-12-05)
---

# M41: Utility packages written in Go

Approved 2026-12-05 under the human's delegation (planning approval for
the queue delegated to the plan agent, 2026-12-05): design in
[0037](../../docs/design/0037-utility-packages.md) "Amendment
(2026-12-05, delegated)", tasks rewritten for the new scope.

Revisited 2026-12-05 (planning session, human): the queue was re-read
for the Go-source approach (Go plus `//gbc:` directives, gbc-tagged GBC
twins as the escape hatch, the standard library written in Go under
`stdlib/gosrc` and lowered by `stdlib/lower`, M53) and reordered by the
ecosystem corpus (`docs/ecosystem.md`).

Moved back to queued 2026-12-03 (human): not part of branch
`go-compatible-directives`. Queued 2026-11-21 from the Go by Example run
(M37 has the table); first planned in the 2026-11-21 planning session.

## Goal
GBC gains the utility packages the ecosystem corpus and Go by Example
need most, written in Go under `stdlib/gosrc` with Go's real packages as
the oracle: `bytes` (blocks 9 corpus packages), `math/bits`,
`encoding/base64` and `encoding/hex`, `regexp`, `crypto/sha256` (with
`hash`), `math/rand` and `math/rand/v2`, the few functions missing from
packages GBC has, `flag`, `log` and `log/slog`, and `fmt`'s `%E`/`%G`
and `%p`. Go by Example's base64-encoding, sha256-hashes,
command-line-flags, command-line-subcommands, logging, random-numbers,
regular-expressions and string-formatting (and stateful-goroutines if
it then passes) build and match `go run` (random and time output by
shape).

## Design
[0037-utility-packages](../../docs/design/0037-utility-packages.md),
with its 2026-12-05 amendment:
- Packages are Go source under `stdlib/gosrc/<path>` (GBC-only parts in
  gbc-tagged files with `!gbc` twins), lowered by `go run ./stdlib/lower`
  (`Packages` list) and checked by `TestLoweredCurrent`; new packages
  are added to the translator's standard packages (`stdsig.go`).
- Every function gets cases in a differential test against Go's package
  (`internal/driver/stdlib_diff_test.go`); fuzz targets for base64 and
  regexp.
- `flag` values are `Ptr[T]` handles (`arc[mutex[T]]`) in GBC; the
  translator lowers `*p` and `XxxVar(&v, ...)` to them.
- Mutable package state (the `log` standard logger, the `rand` global
  generators, `flag.CommandLine`) is a mutex global (0013).

## Decided (2026-12-05, delegated)
- **How are packages written?** In Go under `stdlib/gosrc`, lowered by
  M53's pipeline; 0037 decisions 1-2 (`stdlib/_go`, `make
  stdlib-translate`) are superseded (amendment).
- **Order?** By corpus impact (`docs/ecosystem.md` "What to do first"):
  `bytes`, `math/bits`, `encoding/base64` + `hex`, `regexp`,
  `crypto/sha256`, `math/rand`, missing functions, then the Go by
  Example list (`flag`, `log`/`slog`, `fmt` verbs).
- **`flag`'s `*string` in Go source?** A handle shared by the set and
  the program (`arc[mutex[T]]`); the translator lowers `*p` to
  `p.Get()`/`p.Set(v)` and `XxxVar(&v, ...)` to a handle variable;
  other uses are reported (amendment, decision 4 revised). Chosen over
  a borrow of `CommandLine` (`Parse` would conflict with every live
  borrow) and over a copy at `String` time (`Parse` would not update it).
- **`maps`?** Done in M38; dropped from this plan.
- **`regexp`?** A port of Go's `regexp` and `regexp/syntax` (backtracker
  and Pike VM, one-pass optional), fuzzed against Go.

## Constraints
- Translator gaps found here are fixed as maintenance (with a fixture) or
  filed as plan change requests, not worked around silently; a package
  part the translator cannot lower goes into a gbc-tagged file, with the
  reason in the package comment.
- The stdlib is shared with other plans (M40 may add to `os`/`io`): edit
  `os`, `io` and `path/filepath` only where a task needs it (T7:
  `io.ReadFull`).
- Code adapted from Go keeps Go's BSD notice.

## Out of scope
`crypto` beyond hashes (no ciphers/TLS), `math/big`, `encoding/binary`
(unless a listed package needs it), slog struct values before M42,
`flag.Func`/`TextVar`/`Var` with user `flag.Value` types, `maps`
(done, M38).

## Acceptance (milestone)
- `make gobyexample`: base64-encoding, sha256-hashes, command-line-flags,
  command-line-subcommands, logging, random-numbers, regular-expressions
  and string-formatting `ok` or `shape`.
- Differential tests per package; fuzz targets for regexp and base64;
  `TestLoweredCurrent` clean; `make check`, `make sanitize` green.
- 0037 `Status: implemented (M41)`; 0014, `docs/limitations.md`,
  `docs/testing.md`, `docs/performance.md` (regexp and sha256 vs Go)
  updated; the ecosystem corpus re-run and the blocker change reported.

## Tasks
[M41-utility-packages.tasks.yaml](M41-utility-packages.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | `bytes` (functions, `Buffer`, `Reader`) | — |
| T2 | `math/bits` | — |
| T3 | `encoding/base64`, `encoding/hex` | T1 |
| T4 | `regexp`, `regexp/syntax` | T1 |
| T5 | `hash`, `crypto/sha256` | — |
| T6 | `math/rand`, `math/rand/v2` | T2 |
| T7 | Missing functions: `math.Modf`, `math.Pow10`, `io.ReadFull`, `runtime.GOOS`, `strings.NewReader`, `strings.NewReplacer` | — |
| T8 | `flag` with handles; translator lowering | — |
| T9 | `log` | T1 |
| T10 | `log/slog` (text and JSON handlers) | T9 |
| T11 | `fmt` `%E`, `%G`, `%p` | — |
| T12 | Go by Example flips, docs, performance, corpus re-run | T1-T11 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-05 | Re-scoped (above): M53's stdlib/gosrc pipeline replaces 0037 decisions 1-2; order by corpus impact, `bytes` first; tasks to be rewritten at reactivation with a 0037 amendment. | human |
| 2026-12-05 | Reactivated: 0037 amended (decisions 1-2 superseded, 3 re-listed, 4 revised to `arc[mutex[T]]` handles), tasks rewritten (T1-T12), `maps` dropped (M38). | plan agent under the human's delegation |
