---
id: M83-debug-formats
title: Object-file and debug-info readers
status: queued
priority: 80
summary: debug/elf, dwarf, gosym, macho, pe, plan9obj and buildinfo
---

# M83: Object-file and debug-info readers

Queued 2026-12-05 from the standard-library survey (the human approved
the tiering of the missing packages and asked for them to be queued).
Design drafted 2026-12-09
([0082](../../docs/design/0082-debug-formats.md), Status: proposed).
Kept queued: no corpus package imports any `debug/*` package (checked
2026-12-09 over every module of `ecosystem/corpus.txt`), GBC executables
carry no Go symbol table or Go build-information blob, and the DWARF
type graph and `debug/gosym` soundness questions are deferred. Activate
when a user or corpus module needs one, with the scope below.

**Survey method:** for each package, Go 1.26.2's source files for
linux/amd64 with the `purego` tag (`go list -tags purego`) were copied
into a module and checked with `gbc check`. The counts are first-gate
diagnostics: the translator's rejections hide later borrow and move
errors, so a package that translates cleanly may still fail later, and
fixing the listed blockers can reveal more. "Blockers" names the
largest diagnostic classes (borrowing-struct: a struct holding a
pointer or slice it does not own; global-mutation: a package-level
variable written after initialization; pkg: a missing package;
pkg-member: a missing function of a GBC package; translate: other
translator rejections).

**Tier:** 2 (low)

## Goal
Readers of ELF, Mach-O, PE, DWARF and Go symbol tables, for reading Go
and native binaries (GBC's own executables have no Go pclntab, and no
Go build-info blob unless draft T6). Blockers: `unsafe` (elf, pe:
mechanical, size constants and decoding aux records with
`encoding/binary`), borrowing structs over the file's sections, missing
`io` members (`Seeker`, `ReadSeeker`, `SectionReader`) and
`internal/saferio`.

Re-survey 2026-12-09 (one module, packages seeing each other): dwarf 3
(buf as a field), elf 2 (+ zstd, unsafe), macho via saferio's
`SliceCap`, pe 2 (unsafe.Pointer), plan9obj 2, gosym 12, buildinfo 1;
new dependencies found: `internal/zstd` (elf), `internal/xcoff`
(buildinfo), `internal/abi` (gosym). `encoding/binary` and
`internal/saferio` exist (M67, M70). In scope about 11k of the 15.3k
lines (seven draft tasks); DWARF types and gosym would need a second
plan after the human's decisions.

## Packages (survey, 2026-12-05)

| package | lines | diagnostics | blockers |
|---|---|---|---|
| `debug/elf` | 5648 | 1 | unsafe 1 |
| `debug/dwarf` | 4495 | 9 | borrowing-struct 7, translate 2 |
| `debug/gosym` | 1473 | 33 | borrowing-struct 18, translate 15 |
| `debug/macho` | 1433 | 36 | pkg-member:io 16, translate 14, pkg:encoding/binary 2, pkg:internal/saferio 2 |
| `debug/pe` | 1237 | 2 | unsafe 2 |
| `debug/plan9obj` | 376 | 4 | borrowing-struct 3, translate 1 |
| `debug/buildinfo` | 599 | 1 | translate 1 |
| **total** | 15261 | 86 | |

## Depends on
- M67-internal-std-packages (internal/saferio)
- M68-owning-struct-fields
- M70-encodings-hashes-text (encoding/binary)
- io.SectionReader and io.ReaderAt in GBC's io (draft T1)
- A user or corpus module that needs it

## Decided (delegated, 2026-12-09; 0082)
- Scope when activated (d1): `io` additions, `internal/saferio`
  completed, elf, macho, pe, plan9obj, dwarf without the type graph,
  buildinfo for Go binaries. Out of scope: `dwarf.Data.Type`/`AddTypes`/
  type units (d4), `debug/gosym` (d5), zstd-compressed sections, XCOFF.
- Files, sections and segments read eagerly into owned buffers;
  `NewFile` borrows its reader only during the call; `Open` closes the
  file after reading; the embedded `ReaderAt` field becomes a method
  (d2, M71's `zip.NewReader` precedent). Answers "`*elf.File` keeps the
  `io.ReaderAt`".
- Sub-slices kept by readers become offsets (0052 d7); `dwarf.Reader`
  and `LineReader` borrow their `Data` as local values (d3).
- `unsafe` replaced by size constants and `encoding/binary` decoding;
  `saferio.ReadDataAt` lowered; zstd sections and XCOFF report
  limitation errors (d6).
- Go's build-info blob emitted in GBC executables, an optional last
  task (d7).

## Open questions (planning)
- Demand: none found 2026-12-09; activate when a user or corpus module
  needs a `debug/*` package (debug/buildinfo for version reporting is
  the likeliest).
- Decision needed (soundness, the human), deferred 2026-12-09, only if
  ever planned: 0082 d4, the DWARF type graph (recommended (d)
  unsupported now; (a) shared immutable types with declaration stubs on
  back edges later; library `arc` handles themselves are allowed by the
  human's cross-plan decision in 0076); 0082 d5, `debug/gosym`
  (recommended (c) unsupported).

## Draft tasks (not approved)
Written 2026-12-09; the tasks file is written when the plan is activated.

| ID | Task | Deps |
|----|------|------|
| T1 | io.Seeker/ReadSeeker/SectionReader; saferio.ReadDataAt | — |
| T2 | debug/dwarf without the type graph (buf as offsets) | T1 |
| T3 | debug/elf: eager owned sections, zlib sections, symbols, DWARF() | T2 |
| T4 | debug/macho and debug/pe (aux records decoded, no unsafe) | T3 |
| T5 | debug/plan9obj and debug/buildinfo for Go binaries | T4 |
| T6 | Go build-info blob in GBC executables (d7) | T5 |
| T7 | Wrap-up: gocompat fixtures, stdcov, docs, full make check | T1-T6 |

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.
