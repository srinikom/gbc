---
id: M83-debug-formats
title: Object-file and debug-info readers
status: queued
priority: 75
summary: debug/elf, dwarf, gosym, macho, pe, plan9obj and buildinfo
---

# M83: Object-file and debug-info readers

Queued 2026-12-05 from the standard-library survey (the human approved
the tiering of the missing packages and asked for them to be queued).
Not planned or approved yet.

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
Readers of ELF, Mach-O, PE, DWARF and Go symbol tables. Blockers:
`unsafe` (elf, pe: to replace with `encoding/binary`), borrowing
structs over the file's sections, missing `io` members (`SectionReader`)
and `internal/saferio`.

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
- io.SectionReader and io.ReaderAt in GBC's io

## Open questions (planning)
- Demand: which corpus or user tools need these (debug/buildinfo for version reporting is the likeliest)? Plan the parts with a user first.
- `*elf.File` keeps the `io.ReaderAt` it was opened on and hands out sections reading through it: a borrow with a lifetime, or owned?

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.
