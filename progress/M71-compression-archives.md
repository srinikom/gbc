# Progress: M71-compression-archives

## Current State  (rewritten each session)
**Closed 2026-12-06** (close-out under the human's delegation): T1-T8 done; full check green at 9785b40, sanitize green at 9137018 apart from a load-related sched_daisy thread-creation failure (3/3 re-runs green); plan in plans/done/ with a retrospective.

- T1-T8 done (lzw, bzip2, flate, gzip, zlib over internal/flatecore; tar; zip; wrap-up). The plan is ready for close-out in a planning session (retrospective, status done). Rebased onto main f831f34 (M70).

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): zip.Reader borrows its io.ReaderAt (lifetime, as bufio); File.Open buffers the compressed entry and returns an owning reader.
- 2026-12-05 (planning, delegated): throughput versus Go is informational (bench/ program, docs/performance.md), no gate.
- 2026-12-05 (planning, delegated): concrete-pointer constructors borrow the stream (gbc-tagged wrappers); interface-result constructors (flate/zlib/lzw/bzip2 NewReader, lzw.NewWriter) own it, since an interface value cannot hold a borrowed interface (error[send]).
- 2026-12-05 (planning, delegated): reader/writer state behind a sync.Mutex so Read/Write are shared (io.Reader/io.Writer), the borrowed stream outside the mutex (a mutex cannot hold a borrow).
- 2026-12-05 (planning, delegated): flate hand-ported into a GBC-only internal package compress/internal/flatecore shared by flate, gzip and zlib; table selector, immutable fixed table, bit reader split from tables, readFlush offsets, compressor output into an owned buffer.
- 2026-12-05 (planning, delegated): translator: a library package's gosrc import of a package Go lacks is type-checked from stdlib/gosrc (spike verified on a probe package).
- 2026-12-05 (T1): a stored error returned again (Go returns the same value each call) goes through dupErr: sentinels and typed errors are returned as themselves, another error is returned once and a same-message copy is kept (GBC errors cannot be cloned).
- 2026-12-05 (T1): readers buffer their stream in an owned inBuf (bufio semantics, 4 KiB) or read one byte at a time when it is an io.ByteReader; writers buffer in an owned outBuf (bufio.Writer semantics).
- 2026-12-05 (T1): translator findPlace skips struct-literal field keys (fixes `&w{ch: ch}` lowering to `clone(ch): ch`; fixture struct_key_clone).
- 2026-12-05 (T2): fuzz harnesses read with a fixed 512-byte buffer instead of io.ReadAll: GBC's io.ReadAll reads 4096 bytes per Read and Go's 512 at first, so a reader that returns data with an error (bzip2 on a truncated block) gives each a different amount (an io difference, not bzip2's; reported, not fixed here).

- 2026-12-06 (T4): flate.Writer is GBC syntax only (writer_gbc.go, no Go twin, as log's Logger): the lowerer requires a twin to lower to the gbc declaration, which a borrowing struct's cannot. The compressor drains its owned output buffer to the borrowed writer after each call (Go's bytes, fewer underlying Writes); NewWriter with a bad level returns Go's error and a Writer that fails every call (Go: nil).
- 2026-12-06 (T4): the compressor's hashHead/hashPrev are slices allocated by initDeflate (Go: arrays inside a heap-allocated Writer; a GBC Writer is a value, and the 640 KiB of arrays overflowed the stack); deflateFast.prev is refilled by append (a GBC slice cannot be re-sliced into its capacity).
- 2026-12-06 (T5): gzip.Reader's Header sits outside its mutex (set by NewReader and Reset only, which take the Reader whole); NewReader with a bad header returns its error and a Reader (Go: nil).
- 2026-12-06 (T5): gzip.NewWriterLevel/zlib.NewWriterLevelDict with a bad level return Go's error and a Writer that fails every call (as flate.NewWriter, T4).
- 2026-12-06 (T5): zlib treats an empty dictionary as none (GBC views are never nil): NewWriterLevelDict(w, l, []byte{}) writes no FDICT (Go: FDICT with an empty dictionary's Adler-32); a reader Reset(r, dict) resets the decompressor with the dictionary only when the stream asks for one or on a later reset.
- 2026-12-06 (T6): tar.Reader.Next returns a new owned *Header; FileInfoHeader fills only what fs.FileInfo gives (GBC's os has no Stat_t); Header.FileInfo holds a copy of the Header; AddFS fails on a symbolic link (no fs.ReadLink); unread data is skipped by reading (no io.Seeker).
- 2026-12-06 (T7 probe): a struct cannot hold a reference to a type that itself holds references ("reference field cannot point to Writer[a], which itself holds references"), and methods cannot name lifetimes, so zip's per-entry writer cannot borrow the zip.Writer[a].
- 2026-12-06 (T7): flatecore moved from compress/internal/flatecore to the std-wide internal/flatecore: Go's internal-import rule keeps archive/zip out of compress/internal (the gosrc is type-checked by go vet); a Compressor.Take returns and empties its output (zip's writer).
- 2026-12-06 (T7, supersedes the planning decision "zip.Reader borrows its io.ReaderAt"): zip.NewReader reads the directory and every entry's local header, compressed body and data descriptor when called, so Reader and File own their data (a ReadCloser that borrowed its own os.File would be self-referential); OpenReader reads the file whole; Open/OpenRaw read a copy with io.SectionReader semantics. io.ReaderAt added to GBC's io (ReadAt with a mutview).
- 2026-12-06 (T7): zip.Writer[a] (GBC syntax) keeps Go's writer state behind a mutex; Create/CreateHeader/CreateRaw copy the FileHeader and return the Writer itself, whose Write writes the current entry (see the T7 probe); no Register*, Reader.Open (fs.FS), Writer.AddFS or duplicate-FileHeader check (docs/limitations.md).
- 2026-12-06 (T7): the translator's stdBoxed lists archive/tar.Header and archive/zip.FileHeader/File/Reader/ReadCloser, so Go programs pass the library's *Header/*File pointers as Go does (before: "cannot use &h (type ref[*tar.Header]) as type ref[tar.Header]").

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Bugs found, not fixed (outside M71)
- codegen: per-type %v formatters are named by key(t), which erases named non-struct types, so the formatter for ref[T] with `type T string` (calling T's Error/String) is reused for ref[string]. Repro: a type switch `case myErr:` (type myErr string with Error) anywhere, then `for _, h := range []string{"07"} { fmt.Println(h) }` prints "my: 07". Seen in the flate test program (worked around by printing bytes); internal/codegen/fmt.go fmtFn.
- io.ReadAll reads 4096 bytes per Read (Go: 512 at first, growing): a reader returning data with a non-EOF error gives a different amount (seen with bzip2; fuzz harnesses read 512 at a time).

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Re-surveyed lzw on main (first gate gone; shared Read/Write, stream fields, method expressions, io.ByteWriter remain); probed the reader shape (mutex + owned stream works as io.Reader; borrowed interface fields need GBC syntax; mutex cannot hold a borrow; I[a] cannot hold a borrowed interface). Wrote the plan, tasks, 0015 amendment.

### Session: 2026-12-05, implementation T1
- compress/lzw from Go 1.26.2: Reader/Writer state behind a mutex (shared Read/Write), owned stream with inBuf/outBuf, order enum for the read/write method values, copy within output as a loop, dupErr for sticky errors. Translator: modImporter falls back to type-checking stdlib/gosrc/<path> for a library import Go lacks (TestGoSrcOnlyImport); findPlace fix for field keys. TestStdDifferentialLZW equal to Go; FuzzLZW 65 s plain and sanitized; make sanitize ok. Drafted bzip2 (T2) and the flatecore decompressor and compressor (T3/T4) alongside.

### Session: 2026-12-05/06, implementation T2 (with T3/T4 drafted alongside)
- compress/bzip2 lowered from Go's source; TestStdDifferentialBzip2 equal to Go; FuzzBzip2 plain and sanitized. Rebased onto 4a7ab8e (M72) before committing: package-list conflicts resolved keeping both sides, ROADMAP regenerated, stdcov taken from main and regenerated at T4.

### Session: 2026-12-06, implementation T3, T4
- flatecore decompressor + flate reader (T3) and compressor + flate.Writer (T4). The compressor's Go build was first checked byte-exact against compress/flate in a throwaway Go test; GBC then needed the hash tables on the heap (stack overflow) and an append for deflateFast.prev (re-slice into capacity). Differential tests equal Go's (reader 482 lines, writer 688 lines); FuzzFlate 70 s plain and 180 s sanitized. Committed T2, T3, T4 separately after the rebase (T3 carried a temporary consts.go so its tree builds alone; T4 removes it). Worked T3/T4 while T2 was still open (one task in_progress in the file at a time, but drafting overlapped).

### Session: 2026-12-06, implementation T5
- compress/gzip and compress/zlib over flatecore: Go's code as state methods taking the stream (//gbc:param src=ref), GBC-syntax Reader[a]/Writer[a] borrowing it; zlib.NewReader owns its stream. Differential tests equal Go's (gzip 457 lines, zlib 688); FuzzGzip/FuzzZlib 65 s plain and 260/330 s sanitized (the sanitized baseline takes ~100 s). Test-program workarounds: no `switch err`, views not nil, `var src io.Reader` before NewReader. Drafted tar (T6) alongside.

### Session: 2026-12-06, implementation T6
- archive/tar from Go's source with GBC-syntax Reader[a]/Writer[a]; the lowerer needed: header views as block methods with //gbc:result borrows(b) and //gbc:recv mut, the writer filling block ranges directly, allowedFormats' three closures (shared mutable captures) as formatCheck methods, copy-from-string loops, a PAXRecords lookup as its own statement. TestStdDifferentialTar equal to Go's incl. Go's testdata archives; FuzzTar plain and sanitized (the first harness read up to 1 MiB per entry for 64 entries and ran ~75 execs/s; a 256 KiB total read budget fixed it). The lowering takes ~1-4 min under load and go test ./stdlib/... over 10 min when the machine is busy (rerun with -timeout 40m).

### Session: 2026-12-06, implementation T7
- archive/zip from Go's source: an eager, owning Reader (Decisions T7) and a GBC-syntax Writer[a] whose Create* return the Writer; flatecore moved to internal/flatecore for Go's internal rule. Lowering fixes: readBuf as an owned cursor, checksumReader/sectionReader state behind a mutex, headers appended to the directory after writing them (a box has one owner), a stored-body sectionReader for Go's SectionReader EOF behavior (found by the coproc comparison: a stored entry reaching past the archive returned 0 bytes). TestStdDifferentialZip equal to Go's (979 lines) incl. all of Go's testdata; FuzzZip plain and sanitized. The tar test program now reads only the first 16 MiB of gnu-sparse-big's 60 GB sparse entry: the full read timed the sanitized test out at 30 min. The translator's stdBoxed gained tar.Header and the zip types (Go programs passing *tar.Header to a *Header parameter failed before).

### Session: 2026-12-06, implementation T8 (after the rebase onto f831f34)
- Rebase: package-list conflicts in lower.go/stdsig.go (M70's packages kept, M71's appended), stdcov and ROADMAP regenerated per commit; zip's struct.go re-lowered (its package comment had changed after lowering; TestLoweredCurrent caught it). gocompat run fixtures std_compress and std_archive; bench/compress (decompression 4x slower than Go through a bytes.Reader, see docs/performance.md); gbc_vs_go §10, README, testing counts; x/mod/sumdb/dirhash now past its archive/zip import (blocked:translate on other features).
- 2026-12-06 — close-out: plan moved to plans/done/, retrospective written (coordinator).
