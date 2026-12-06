---
id: M70-encodings-hashes-text
title: Encodings, hashes and small text packages
status: done
approved: 2026-12-05
shipped: 2026-12-06
approval: delegated by the human (2026-12-05)
priority: 61
summary: encoding/binary, csv, base32, ascii85, pem, hash/crc32, crc64, adler32, fnv, maphash, unicode/utf16, text/tabwriter, text/scanner, mime, html, container/heap and the other small value-oriented packages
---

# M70: Encodings, hashes and small text packages

Queued 2026-12-05 from the standard-library survey (the human approved
the tiering of the missing packages and asked for them to be queued).
Planned and approved 2026-12-05 under the human's delegation (no new
semantics: ports follow docs/design/0014-stdlib.md; decisions below).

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


## Retrospective
Closed 2026-12-06 (close-out under the human's delegation).
- **Shipped:** hash Cloner/XOF, encoding, adler32, crc32, crc64, fnv (T1); unicode/utf16, structs, container/heap, html (T2); encoding/binary without reflection, io.ByteReader (T3); base32, ascii85, pem (T4); encoding/csv as borrowing structs over the caller's reader and writer (T5); text/tabwriter, text/scanner (T6); mime, mime/quotedprintable (T7); hash/maphash (purego), io/ioutil (T8); encoding/binary reflection fallbacks through reflect.MutValue (T9); gocompat fixtures, start-up costs, docs, corpus (T10). Translator fixes on the way: type assertions used as values, named-slice truncation, type switch case variables.
- **Results:** stdlib coverage 91/176 packages (62%); differential tests per package equal to Go; FuzzCRC, FuzzVarint and the csv target >= 60 s clean; html's entity maps add ~0.16 ms to start-up; sergi/go-diff moved blocked:pkg:html -> blocked:append-copy.
- **Surprises:** T1-T4 were merged early (9c911ab) so M71 could use crc32/adler32; `ascii85.Encode` took ownership of its source (fixed: it borrows).
- **Follow-ups:** tabwriter `Init`; text/scanner `Error` field; `ioutil.Discard` is not `io.Discard`; translator bugs (a library borrowing struct as a field of a `//gbc:borrows` struct, a borrowed interface field passed to an interface parameter, `//gbc:take` on nested guarded fields).
- Full check and sanitize green on the merge (f831f34).
- Commits: `git log --grep '^M70'`.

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

## Re-survey (2026-12-05, planning, on main 8408acb)
Lowering Go 1.26.2's sources with `go run ./stdlib/lower` after M67,
M68, M86 and M65: `encoding` and `structs` lower as written; the others
stop at: implementations of `io.Writer`/`io.Reader`/`hash.Hash` whose
`Write`/`Read`/`Reset` mutate the receiver (GBC's `Write` and `Read`
take a shared receiver, so the state needs a mutex as in crypto/sha256);
sub-slices returned as owned slices (`a[:n]`); `hash.Cloner`; wrappers
returning an `io.WriteCloser`/`io.Reader` interface that holds the
caller's writer or reader (base32, ascii85, base64's `NewEncoder` used by
pem); crc64's once function taking the address of the variables it
fills; `bufio.Reader.ReadSlice` (csv, quotedprintable); crc32's
architecture files; `sync.Map` and reflect setters (binary); mime's
mutable registries; `recover` in a named deferred function (tabwriter);
a comma-ok map read in an expression (text/scanner); `copy` from a
string (html, base32).

## Decided (2026-12-05, delegated)
The open questions of the queued plan, answered under the delegation:
- **Lazily built tables** (crc32's Castagnoli and slicing-by-8 tables,
  crc64's, html's entity maps): Go's own `sync.Once`/`OnceFunc`/
  `OnceValues` shapes, which M86 (0055) turns into initializers, so the
  tables are built at start-up of a program that imports the package.
  Where Go's shape is rejected by 0055's rules (crc64 takes the address
  of the tables it fills), the smallest rewrite in `stdlib/gosrc` into an
  accepted shape, recorded in the package comment; no hand-written
  eager tables. Start-up cost measured and recorded in
  docs/performance.md.
- **hash/maphash**: Go's `purego` implementation (wyhash in Go,
  `maphash_purego.go`), with seeds drawn from `math/rand/v2`'s
  runtime-seeded generator instead of `crypto/rand` (not
  cryptographically random: docs/limitations.md). `Comparable` and
  `WriteComparable` (reflection over any comparable type, `internal/abi`)
  are lowered if GBC's read-only reflect covers Go's purego walk,
  otherwise `//gbc:unsupported` and listed in limitations.
- **encoding/binary Read/Write of structs**: the non-reflect API first
  (byte orders, varints, `Append`/`Encode`/`Decode`/`Read`/`Write`/`Size`
  of fixed-size basic values and slices of them); the reflection paths
  (structs, arrays of structs) are the last task. `Write`/`Size`/`Append`/
  `Encode` of structs need only read-only reflect; `Read`/`Decode` into
  structs need M64's setters: if M64 is not on main when that task
  starts, they stay `//gbc:unsupported` and the task is blocked on M64.
  Go's `sync.Map` cache of struct sizes is dropped (the size is
  recomputed; recorded).
- **html's entity table**: Go's `sync.OnceValues` (0055 decision 3),
  i.e. built at start-up; cost measured.
- **Hash digests** (adler32, crc32, crc64, fnv, maphash.Hash): `Write`
  is `io.Writer`'s, which takes a shared receiver in GBC, so each digest
  keeps its state behind a `sync.Mutex` (`//gbc:guards`), as
  crypto/sha256 does (0037). Go's `hash.Cloner` and `hash.XOF`
  interfaces are added to `hash` exactly as Go declares them (no API
  beyond Go's; M72 shares the package). crc32/crc64 digests keep a copy
  of their table (Go keeps the `*Table` pointer): 1 KiB (crc32) or 2 KiB
  (crc64) per hash; `crc32.IEEETable` stays a package-level `*Table`.
- **Wrappers returning an interface** (`base32`/`ascii85`/`base64`
  `NewEncoder`/`NewDecoder`): Go returns an `io.WriteCloser`/`io.Reader`
  that holds the caller's writer; a GBC interface value owns its data
  and cannot hold a borrow, and taking ownership of the writer would
  make `&buf` and `os.Stdout` arguments unusable. They are
  `//gbc:unsupported` in M70 (limitations); `pem.Encode` writes its
  base64 lines without `base64.NewEncoder` (same output).
- **Wrappers returning a concrete pointer** (`csv.Reader`/`Writer`,
  `tabwriter.Writer`, `scanner.Scanner`, `quotedprintable.Reader`/
  `Writer`): borrowing structs (`//gbc:borrows`, M68) that borrow the
  stream, as GBC's bufio does. Where a shape cannot be expressed, a
  targeted gbc-tagged twin, noted in the package comment and here.
- **mime**: the extension tables are package-level maps guarded by a
  `sync.Mutex` (`//gbc:guards`), loaded from the system files on first
  use under that lock; Go's `sync.Map`s and `sync.Once` become those
  guarded maps (recorded).
- **io/ioutil**: the deprecated wrappers over `io` and `os`; Go's
  `io.Discard` and `io.NopCloser` are added to `io` for it (Go's API).
- **Translator fixes** only when small and general (e.g. `copy` from a
  string, a comma-ok map read in an expression); otherwise a targeted
  edit of the gosrc copy, recorded in the package comment.
- **Design doc**: none (no new user-visible semantics; library ports
  per 0014). Divergences go to docs/limitations.md.

## Design
Each package is Go 1.26.2's source (purego, linux/amd64 file set)
copied into `stdlib/gosrc/<path>` with the smallest edits GBC needs
(each edit recorded in the package comment), added to `stdlib/lower`
Packages and `internal/translate/stdsig.go` stdPkgs, and lowered with
`go run ./stdlib/lower`. Tests: differential programs against Go
(`internal/driver/stdlib_godiff_<pkg>_test.go`, `goDiffRun`), gocompat
run fixtures, and fuzz targets comparing with Go's package
(`stdlib_godiff_fuzz_test.go` style coprocess) for crc32/crc64,
binary varints and csv, each run at least 60 s.

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.
- Parallel plans: M72 (crypto) shares `hash` (only Go's API is added);
  M63 (WaitGroup); M64 (reflect setters) gates binary's `Read` of
  structs; rebase onto main before the last commits.

## Out of scope
`container/list` and `container/ring` (not in the survey; pointer
graphs); `NewEncoder`/`NewDecoder` of base32/ascii85 (and base64's) as
interface values; cryptographically random maphash seeds; Go's
assembly fast paths (crc32 SSE4.2/CLMUL); `mime`'s Windows/plan9
registry readers.

## Acceptance (milestone)
- Every package in the survey table is lowered from Go's source (or
  listed with the reason it is not), with a differential test against
  Go covering its exported API (unsupported functions listed in
  docs/limitations.md and docs/stdlib-coverage.md).
- Fuzz targets for crc32, crc64, binary varints and csv run at least
  60 s each without a difference.
- At least one gocompat run fixture per package group (hashes,
  encodings, text, html/mime).
- `make sanitize` green for the new differential tests;
  `make stdcov` refreshed; docs/limitations.md, docs/gbc_vs_go.md §10
  counts, docs/testing.md counts, docs/performance.md (start-up table
  cost) updated; corpus packages blocked on these packages re-run.

## Tasks
[M70-encodings-hashes-text.tasks.yaml](M70-encodings-hashes-text.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | `hash` Cloner/XOF; hash/adler32, hash/fnv, hash/crc32, hash/crc64 (digests behind a mutex, Go's once tables); differential tests; crc32/crc64 fuzz | — |
| T2 | encoding, structs, unicode/utf16, container/heap, html; differential tests | — |
| T3 | encoding/binary without reflection (byte orders, varints, fixed-size values and slices); differential test; varint fuzz | — |
| T4 | encoding/base32, encoding/ascii85, encoding/pem; differential tests | — |
| T5 | encoding/csv (borrowing Reader/Writer); differential test; fuzz | — |
| T6 | text/tabwriter, text/scanner; differential tests | — |
| T7 | mime, mime/quotedprintable; differential tests | — |
| T8 | hash/maphash (purego), io/ioutil (with io.Discard, io.NopCloser); differential tests | T1 |
| T9 | encoding/binary reflection paths (structs; Read/Decode need M64) | T3 |
| T10 | Milestone wrap-up: gocompat fixtures, sanitize, stdcov, limitations, gbc_vs_go §10, testing and performance docs, ecosystem re-run | T1-T9 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
