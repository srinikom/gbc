---
id: M71-compression-archives
title: Compression and archives
status: done
approved: 2026-12-05
shipped: 2026-12-06
approval: delegated by the human (2026-12-05)
priority: 63
summary: compress/flate, gzip, zlib, lzw, bzip2 and archive/tar, archive/zip
---

# M71: Compression and archives

Queued 2026-12-05 from the standard-library survey (the human approved
the tiering of the missing packages and asked for them to be queued).
Planned and approved 2026-12-05 under the human's delegation (no new
language semantics: library ports per docs/design/0014-stdlib.md and
0015's borrowing wrappers; the reader/writer shapes are recorded in an
amendment of 0015).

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
- **Shipped:** compress/lzw (T1) and compress/bzip2 (T2) from Go's source; flate by hand (M68 T11 decision): the decompressor (T3) and compressor with flate.Writer (T4) in `internal/flatecore`; gzip and zlib over it (T5); archive/tar (T6); archive/zip (T7); fixtures, bench, docs, corpus (T8).
- **Results:** differential tests equal to Go (flate output byte-exact at levels -2..9; tar and zip read every archive in Go's testdata like Go); fuzz targets for every reader clean plain and under GBC_SANITIZE=1; compression within 10% of Go, decompression from a bytes.Reader ~4x slower (byte-at-a-time io.ByteReader through a locked interface); stdlib coverage 95/176 packages.
- **Plan changes (delegated):** `compress/internal/flatecore` moved to `internal/flatecore` (Go's internal rule keeps archive/zip out of compress/internal); zip.NewReader reads eagerly into owned data instead of borrowing its io.ReaderAt (a borrowing Reader would make OpenReader borrow its own file); zip's Create returns the Writer itself.
- **Surprises:** the first agent stopped after T4 and a second finished T5-T8; tar's test read 60 GB of zeros from Go's gnu-sparse-big testdata until capped; a codegen fmt bug found in T3 (fixed on main, 0422ee2); the merge check found a gofmt issue (9785b40) and a sanitize-only `sched_daisy` thread-creation failure under load (3/3 re-runs pass).
- **Follow-ups:** zip compressor registration, Reader.Open (fs.FS), AddFS, methods other than Store/Deflate; writes after the next Create; re-slicing past len up to cap; ranging over []*zip.File by value; decompression speed; fuzz workers rebuilding the program.
- Full check green at 9785b40; sanitize over all run fixtures and the compress/archive differential tests at 9137018 (the one sched_daisy failure re-run 3/3 green).
- Commits: `git log --grep '^M71'`.

## Goal
Lower Go's compressors and archive formats, with Go's API and Go's
bytes: GBC-compressed output equal to Go's where Go's is deterministic
(every flate level, gzip, zlib, lzw), Go's streams decoded, Go's errors
for malformed input, never a crash.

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

Re-survey (planning, on main 9c911ab, `go run ./stdlib/lower` on Go's
lzw): the first gate is gone (M68 T9); what stops it now is shared by
every package here: `Read`/`Write` that mutate the receiver (GBC's
`io.Reader.Read`/`io.Writer.Write` take a shared receiver), wrappers
that keep the caller's `io.Reader`/`io.Writer` in a field (an owned
interface field in Go source; a borrowed one needs GBC syntax: 0015),
`bufio.NewReader`/`NewWriter` stored in a field typed by an interface,
method expressions (`(*Reader).readLSB`), `io.ByteWriter`.

## Depends on
- M70-encodings-hashes-text (hash/crc32, hash/adler32, encoding/binary,
  io.ByteReader: on main since 9c911ab)
- M68-owning-struct-fields (done)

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

## Decided (2026-12-05, delegated)
- **`zip.Reader` and the `io.ReaderAt`** (open question 1): borrowed
  with a lifetime, as bufio borrows its reader (0015): `zip.NewReader(r,
  size)` returns `*Reader[a]` and its `File`s borrow `r` too;
  `zip.OpenReader` owns its `*os.File` (Go's `ReadCloser`). `File.Open`
  reads the entry's compressed bytes into an owned buffer at the call
  and returns a reader that owns them (an interface value cannot hold a
  borrow, below): same bytes and errors as Go, the compressed size held
  in memory (docs/limitations.md).
- **Throughput** (open question 2): informational, no gate. A
  benchmark program in `bench/` (flate compress at levels 1, 6, 9 and
  decompress, gzip round trip, over a deterministic text-like corpus),
  GBC and Go times recorded in docs/performance.md.
- **Reader and writer shapes** (0015 amendment of 2026-12-05):
  * A Go constructor returning a **concrete pointer** (`gzip.NewReader`,
    `gzip.NewWriter`, `zlib.NewWriter`, `flate.NewWriter`,
    `tar.NewReader`/`NewWriter`, `zip.NewReader`/`NewWriter`) returns a
    borrowing struct that holds a shared borrow of the caller's stream,
    as bufio's types do (`ref[io.Reader, a]`, written in a gbc-tagged
    file with a `!gbc` Go twin, since `//gbc:borrows` does not make an
    interface field a borrow).
  * A Go constructor returning an **interface** (`flate.NewReader`,
    `flate.NewReaderDict`, `zlib.NewReader`, `lzw.NewReader`,
    `lzw.NewWriter`, `bzip2.NewReader`) takes ownership of the stream:
    a GBC interface value cannot hold a borrowed interface (it may be
    shared with goroutines: "error[send]"), so it owns its stream, and
    Go programs pass `bytes.NewReader(b)`/`strings.NewReader(s)` or a
    file they no longer use. Passing `&buf` is a translate error
    ("an owned interface value cannot be made from a reference");
    docs/limitations.md lists the constructors.
  * Each public reader/writer keeps its mutable state behind a
    `sync.Mutex` (`//gbc:guards`), so `Read`/`Write` take a shared
    receiver and the types are `io.Reader`/`io.Writer`s (`io.Copy`,
    `io.ReadAll`), as bytes.Reader and the hash digests do. A borrowed
    stream stays outside the mutex (a mutex cannot hold a borrow) and is
    passed to the state's methods as a parameter.
  * Readers buffer their input themselves (Go wraps a stream that is
    not an `io.ByteReader` in a `bufio.Reader`): a stream that is an
    `io.ByteReader` in GBC (bytes.Reader, strings.Reader, bytes.Buffer)
    is read one byte at a time, so, as in Go, nothing past the
    compressed stream is consumed (gzip `Multistream(false)`, zlib);
    other streams are read in 4 KiB blocks (Go's bufio size), as Go
    does.
  * Writers produce their bytes into an owned buffer and write it to
    the stream before each `Write`/`Flush`/`Close` returns (input is
    compressed in chunks of at most 64 KiB, so the buffer stays
    bounded): the bytes are Go's, the number of `Write` calls on the
    underlying writer may differ (docs/limitations.md).
- **flate is ported by hand** (M68 T11 decision): the decompressor and
  compressor state live in a GBC-only internal package
  `compress/internal/flatecore` that `compress/flate`, `gzip` and
  `zlib` share (gzip and zlib need the decompressor over their own
  buffered input and the compressor over their own output, which
  Go's public `flate` API cannot give them in GBC: its `NewReader`
  result owns its stream). Restructuring, recorded in the package
  comment: `hl`/`hd` become a selector (none, fixed, dynamic pair) with
  the fixed table a package-level value computed in its initializer
  (0055) and never written after; the bit reader (`b`, `nb`, `roffset`,
  input buffer, error) is its own struct, so `huffSym(&f.br, table)`
  borrows the reader mutably and the table shared, disjointly;
  `readFlush` returns offsets into the dictionary window instead of a
  sub-slice (`toRead` is a range); the compressor's `huffmanBitWriter`
  writes into an owned byte buffer. Go's algorithms, tables and level
  parameters are kept, so the output is Go's byte for byte.
- **Translator**: when lowering a library package, an import of
  `gbc/stdlib/gosrc/P` where Go has no package `P` (flatecore) is
  type-checked from `stdlib/gosrc/P` with the same importer (0014
  amendment: internal library packages). Small general fixes as
  needed (e.g. method expressions are replaced by method values or
  switches in the gosrc copy, not supported by the translator).
- **io additions** (Go's API only): `io.ByteWriter` (`//gbc:mut`
  WriteByte), `io.ReaderAt`, `io.SectionReader`/`NewSectionReader`,
  `io.Seeker` if not present, as the packages need them.
- **archive/tar's reflect site**: replaced by the field-wise code it
  stands for (recorded); `FileInfoHeader`'s `Sys()` probes keep Go's
  `*syscall.Stat_t` path where GBC's os provides it.
- **Design doc**: no new one (no new language semantics); 0015 gets an
  amendment for the reader/writer shapes above, 0014's internal-package
  amendment a note on library-only internal packages.

## Design
Each package is Go 1.26.2's source (purego, linux/amd64 file set) in
`stdlib/gosrc/<path>` with the smallest edits GBC needs (each recorded
in the package comment), except flate (hand port, above). Public
types that borrow a stream are declared in a gbc-tagged file
(`*_gbc.go`, GBC syntax) with a `!gbc` Go twin; their methods lock the
state and call Go-lowered state methods that take the stream as a
parameter. Packages are added to `stdlib/lower` Packages and the
translator's stdPkgs, lowered with `go run ./stdlib/lower`. Tests:
differential programs against Go (`internal/driver/
stdlib_godiff_<pkg>_test.go`, `goDiffRun`): round trips, Go-produced
streams decoded (embedded as hex), GBC-produced streams printed as hex
(equal Go's where deterministic, which is decoding by Go too), corrupt
and truncated input errors; fuzz targets per decompressor (coprocess,
`startCoproc`) comparing output and error with Go's, each run at least
60 s, also under `GBC_SANITIZE=1`.

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.
- Parallel plans: M70 (io, hash), M72 (crypto) also edit `stdlib/lower`
  Packages, the translator's stdPkgs and docs counts: keep both sides
  on conflicts.

## Out of scope
Go's assembly; `zip.RegisterCompressor`/`RegisterDecompressor` with
user functions holding borrowed streams (registries of owned
functions only, if any); `tar`'s and `zip`'s `AddFS` beyond what GBC's
`io/fs` provides (listed); zip64 archives larger than memory (File.Open
buffers the compressed entry).

## Acceptance (milestone)
- Every package in the survey table is lowered (or listed with the
  reason it is not), with a differential test against Go covering its
  exported API (unsupported functions listed in docs/limitations.md and
  docs/stdlib-coverage.md).
- flate, gzip, zlib, lzw output equal to Go's bytes on the test
  corpus at every level/order/width; Go's streams decoded.
- Fuzz targets for flate, gzip, zlib, lzw, bzip2, tar and zip readers
  run at least 60 s each (also under `GBC_SANITIZE=1`) without a
  difference or crash.
- At least one gocompat run fixture per group (compress, archive).
- `make sanitize` green for the new tests; `make stdcov` refreshed;
  docs/limitations.md, docs/gbc_vs_go.md §10, docs/testing.md counts,
  docs/performance.md (bench results) updated; corpus packages blocked
  on these packages re-run.

## Tasks
[M71-compression-archives.tasks.yaml](M71-compression-archives.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | compress/lzw (Reader/Writer owning their stream, state behind a mutex, io.ByteWriter); translator: library-only internal packages; differential test; fuzz | — |
| T2 | compress/bzip2; differential test; fuzz | T1 |
| T3 | compress/internal/flatecore decompressor + compress/flate NewReader/NewReaderDict/Resetter; differential test; fuzz | T1 |
| T4 | flatecore compressor + flate.Writer (all levels, dictionaries, Flush, Reset), byte-exact output; differential test | T3 |
| T5 | compress/gzip and compress/zlib (Readers/Writers, multistream, headers, dictionaries); differential tests; fuzz | T4 |
| T6 | archive/tar (Reader/Writer, formats, sparse files, FileInfoHeader); differential test; fuzz | T1 |
| T7 | archive/zip (Reader over a borrowed io.ReaderAt, OpenReader, Writer, Store/Deflate); differential test; fuzz | T5 |
| T8 | Wrap-up: gocompat fixtures, bench + docs/performance.md, sanitize, stdcov, limitations, gbc_vs_go §10, testing counts, ecosystem re-run | T1-T7 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
