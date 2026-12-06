# Progress: M71-compression-archives

## Current State  (rewritten each session)
- T1 done (compress/lzw; translator gosrc-only library imports). Next: T2 (bzip2, edits drafted), T3/T4 flatecore (inflate and deflate hand ports lower with 0 errors; deflate's Go build is byte-exact with compress/flate), then T5 gzip/zlib (M70's hashes are on main; rebased onto 9c911ab).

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

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Re-surveyed lzw on main (first gate gone; shared Read/Write, stream fields, method expressions, io.ByteWriter remain); probed the reader shape (mutex + owned stream works as io.Reader; borrowed interface fields need GBC syntax; mutex cannot hold a borrow; I[a] cannot hold a borrowed interface). Wrote the plan, tasks, 0015 amendment.

### Session: 2026-12-05, implementation T1
- compress/lzw from Go 1.26.2: Reader/Writer state behind a mutex (shared Read/Write), owned stream with inBuf/outBuf, order enum for the read/write method values, copy within output as a loop, dupErr for sticky errors. Translator: modImporter falls back to type-checking stdlib/gosrc/<path> for a library import Go lacks (TestGoSrcOnlyImport); findPlace fix for field keys. TestStdDifferentialLZW equal to Go; FuzzLZW 65 s plain and sanitized; make sanitize ok. Drafted bzip2 (T2) and the flatecore decompressor and compressor (T3/T4) alongside.

### Session: 2026-12-05/06, implementation T2 (with T3/T4 drafted alongside)
- compress/bzip2 lowered from Go's source; TestStdDifferentialBzip2 equal to Go; FuzzBzip2 plain and sanitized. Rebased onto 4a7ab8e (M72) before committing: package-list conflicts resolved keeping both sides, ROADMAP regenerated, stdcov taken from main and regenerated at T4.
