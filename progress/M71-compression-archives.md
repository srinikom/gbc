# Progress: M71-compression-archives

## Current State  (rewritten each session)
- Plan approved 2026-12-05 under the human's delegation (no new design doc: 0015 amendment for the reader/writer shapes). Next: T1.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): zip.Reader borrows its io.ReaderAt (lifetime, as bufio); File.Open buffers the compressed entry and returns an owning reader.
- 2026-12-05 (planning, delegated): throughput versus Go is informational (bench/ program, docs/performance.md), no gate.
- 2026-12-05 (planning, delegated): concrete-pointer constructors borrow the stream (gbc-tagged wrappers); interface-result constructors (flate/zlib/lzw/bzip2 NewReader, lzw.NewWriter) own it, since an interface value cannot hold a borrowed interface (error[send]).
- 2026-12-05 (planning, delegated): reader/writer state behind a sync.Mutex so Read/Write are shared (io.Reader/io.Writer), the borrowed stream outside the mutex (a mutex cannot hold a borrow).
- 2026-12-05 (planning, delegated): flate hand-ported into a GBC-only internal package compress/internal/flatecore shared by flate, gzip and zlib; table selector, immutable fixed table, bit reader split from tables, readFlush offsets, compressor output into an owned buffer.
- 2026-12-05 (planning, delegated): translator: a library package's gosrc import of a package Go lacks is type-checked from stdlib/gosrc (spike verified on a probe package).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Re-surveyed lzw on main (first gate gone; shared Read/Write, stream fields, method expressions, io.ByteWriter remain); probed the reader shape (mutex + owned stream works as io.Reader; borrowed interface fields need GBC syntax; mutex cannot hold a borrow; I[a] cannot hold a borrowed interface). Wrote the plan, tasks, 0015 amendment.
