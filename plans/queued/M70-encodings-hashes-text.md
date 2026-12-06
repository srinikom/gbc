---
id: M70-encodings-hashes-text
title: Encodings, hashes and small text packages
status: queued
priority: 61
summary: encoding/binary, csv, base32, ascii85, pem, hash/crc32, crc64, adler32, fnv, maphash, unicode/utf16, text/tabwriter, text/scanner, mime, html, container/heap and the other small value-oriented packages
---

# M70: Encodings, hashes and small text packages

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
Small, value-oriented packages lowered from Go's source. Their blockers
are few and shared: structs holding a borrowed slice (`encoding/binary`'s
decoder, base32/ascii85 encoders; M68), lazily built global tables
(`hash/crc32`, `crc64`, `mime`: compute them in the initializer or
under a `sync.Once`-style guard), missing `hash` and `io` members, and
`internal/byteorder` (M67). `encoding` and `structs` pass the first gate
as they are.

## Packages (survey, 2026-12-05)

| package | lines | diagnostics | blockers |
|---|---|---|---|
| `encoding` | 78 | 0 | none (passes the first gate) |
| `structs` | 40 | 0 | none (passes the first gate) |
| `encoding/binary` | 1214 | 6 | borrowing-struct 6 |
| `encoding/csv` | 651 | 7 | translate 5, borrowing-struct 2 |
| `encoding/base32` | 587 | 2 | borrowing-struct 1, translate 1 |
| `encoding/ascii85` | 307 | 2 | borrowing-struct 1, translate 1 |
| `encoding/pem` | 331 | 5 | translate 4, pkg-member:encoding/base64 1 |
| `hash/crc32` | 586 | 9 | global-mutation 8, unsafe 1 |
| `hash/crc64` | 211 | 2 | global-mutation 2 |
| `hash/adler32` | 129 | 5 | translate 3, pkg-member:hash 1, pkg:internal/byteorder 1 |
| `hash/fnv` | 380 | 13 | pkg-member:hash 6, translate 6, pkg:internal/byteorder 1 |
| `hash/maphash` | 510 | 27 | type 23, unsupported 3, pkg:internal/abi 1 |
| `unicode/utf16` | 144 | 1 | translate 1 |
| `text/tabwriter` | 601 | 4 | translate 4 |
| `text/scanner` | 792 | 1 | translate 1 |
| `mime` | 1295 | 4 | global-mutation 2, translate 2 |
| `mime/quotedprintable` | 312 | 2 | translate 2 |
| `html` | 2475 | 3 | translate 2, waitgroup 1 |
| `container/heap` | 118 | 4 | translate 4 |
| `io/ioutil` | 151 | 3 | pkg-member:io 2, translate 1 |
| **total** | 10912 | 100 | |

## Depends on
- M67-internal-std-packages (internal/byteorder)
- M68-owning-struct-fields for encoding/binary, base32, ascii85, csv (or rewrites of the few sites)

## Open questions (planning)
- Lazily initialized tables (crc32's `castagnoliTable`, `ieeeTable8`): compute eagerly at start-up (cost?) or a once-guard the translator accepts (relates to the open globals decision)?
- `hash/maphash` uses runtime hashing (`internal/abi`, `unsafe`): reimplement over GBC's map hash.
- `encoding/binary`'s reflection-based `Read`/`Write` of structs: read-only reflect suffices for `Write`; `Read` needs M64's setters (split the API?).
- `html`'s entity table is a 2 000-entry map built under a WaitGroup-like once (waitgroup blocker): eager initialization?

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.
