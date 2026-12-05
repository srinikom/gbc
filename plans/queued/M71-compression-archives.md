---
id: M71-compression-archives
title: Compression and archives
status: queued
priority: 63
summary: compress/flate, gzip, zlib, lzw, bzip2 and archive/tar, archive/zip
---

# M71: Compression and archives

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

**Tier:** 1

## Goal
Lower Go's compressors and archive formats. Their blockers are
borrowing structs (`flate`'s decompressor and dictionary window, `lzw`,
`bzip2`, `zip`'s readers over an `io.ReaderAt`; M68) and the packages
they import (`hash/crc32`, `hash/adler32`, `encoding/binary`: M70).
`archive/tar` also reads headers with `reflect` (one site).

## Packages (survey, 2026-12-05)

| package | lines | diagnostics | blockers |
|---|---|---|---|
| `compress/flate` | 3205 | 15 | borrowing-struct 9, translate 5, global-mutation 1 |
| `compress/gzip` | 540 | 16 | translate 10, pkg:compress/flate 2, pkg:hash/crc32 2, pkg-member:io 1 |
| `compress/zlib` | 374 | 15 | translate 9, pkg:compress/flate 2, pkg:encoding/binary 2, pkg:hash/adler32 2 |
| `compress/lzw` | 583 | 6 | borrowing-struct 5, translate 1 |
| `compress/bzip2` | 869 | 1 | borrowing-struct 1 |
| `archive/tar` | 3123 | 2 | reflect 1, translate 1 |
| `archive/zip` | 2258 | 4 | borrowing-struct 3, translate 1 |
| **total** | 10952 | 59 | |

## Depends on
- M70-encodings-hashes-text (crc32, adler32, binary)
- M68-owning-struct-fields

## Note (2026-12-05, from M68 T11)
`compress/flate`'s decompressor fields `hl`/`hd` point at sibling fields
(`&f.h1`, `&f.h2`), at a package-level fixed table built under a
`sync.Once`, or at nil, and `f.huffSym(f.hl)` writes `f` while reading
the table. M68 added no translator rule for this (none is clearly sound
and useful; progress/M68-owning-struct-fields.md T11): port flate in
`stdlib/gosrc` with a selector enum instead of the pointers, the fixed
table immutable after initialization, and the bit reader split from the
tables. `f.toRead = f.dict.readFlush()` (a slice of another struct's
slice through a method) needs the same port.

## Open questions (planning)
- `zip.Reader` keeps the `io.ReaderAt` it was opened on: a borrow with a lifetime (as bufio.Scanner) or owned?
- Throughput target versus Go (flate is the hot path: benchmark in bench/).

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.
