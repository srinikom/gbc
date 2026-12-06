# Progress: M70-encodings-hashes-text

## Current State  (rewritten each session)
**Closed 2026-12-06** (close-out under the human's delegation): all tasks done; full check and sanitize green on the merge (f831f34); plan in plans/done/ with a retrospective.

- Plan approved 2026-12-05 under the human's delegation (no design doc: library ports per 0014).
- T1 done (hash Cloner/XOF, encoding, adler32, crc32, crc64, fnv); T2 done (unicode/utf16, structs, container/heap, html; translator: single-valued assertions, named-slice truncation, heap Push pins); T3 done (encoding/binary without reflection, io.ByteReader, type switch case variables); T4 done (base32, ascii85, pem); T1-T4 merged to main as 9c911ab; T5 done (encoding/csv; translator: interface fields of //gbc:borrows structs); T6 done (text/tabwriter, text/scanner; goDiffRunStderr); rebased onto main 4a7ab8e (M72), verified at a9ee38b; T7 done (mime, mime/quotedprintable); T8 done (hash/maphash, io/ioutil, io.Discard/NopCloser); T9 done (encoding/binary reflection fallbacks); T10 done (gocompat fixtures, docs, start-up measurements, ecosystem re-run). All tasks done; the plan awaits close-out in a planning session (full make check by the coordinator on merge).
- Uncommitted spike copies of the other packages' Go sources sit in stdlib/gosrc (not in Packages yet); each task commits its own.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): lazily built tables keep Go's sync.Once/OnceFunc/OnceValues shapes, turned into initializers by 0055 (built at start-up); rejected shapes get the smallest rewrite, recorded.
- 2026-12-05 (planning, delegated): hash digests keep their state behind a sync.Mutex (Write is io.Writer's, shared receiver), as crypto/sha256; hash gains Go's Cloner and XOF only.
- 2026-12-05 (planning, delegated): crc32/crc64 digests copy their table (Go keeps the pointer).
- 2026-12-05 (planning, delegated): maphash uses Go's purego wyhash with seeds from math/rand/v2 (not cryptographically random).
- 2026-12-05 (planning, delegated): NewEncoder/NewDecoder returning interfaces that hold the caller's stream are unsupported in M70; concrete-pointer wrappers (csv, tabwriter, scanner, quotedprintable) are borrowing structs like bufio.
- 2026-12-05 (planning, delegated): encoding/binary's struct Read/Decode wait for M64's reflect setters (T9, last).
- 2026-12-05 (planning, delegated): mime's registries are mutex-guarded maps loaded on first use under the lock.

- 2026-12-05 (T1): encoding.BinaryUnmarshaler/TextUnmarshaler take a shared receiver (no //gbc:mut) and borrow their data: //gbc:mut made h.(encoding.BinaryUnmarshaler).UnmarshalBinary(st) untranslatable (an asserted interface is a shared borrow); mutating implementers need a lock, as for io.Writer.
- 2026-12-05 (T1): hash/crc32.Table and hash/crc64.Table are boxed library pointers (stdBoxed): MakeTable returns *Table and New/Checksum borrow it.
- 2026-12-05 (T1): internal/byteorder added to 0055's effect-free packages (pure functions), so crc32's OnceFunc tables are provable.
- 2026-12-05 (T2): GBC's x.(T) lends the dynamic value; the translator now reads a single-valued assertion to a Copy type through it (*x.(T)), clones one that copies exactly where an owned value is needed (clone(*x.(T))), and makes v of v, ok := x.(T) a borrowed variable. Interfaces and pointers keep the borrow.
- 2026-12-05 (T2): *h = (*h)[:n] of a named slice type (heap's Pop) is a self-reslice copied to the type: IntHeap(clone((*h)[:n])).
- 2026-12-05 (T2): container/heap.Interface: Push/Pop //gbc:mut, Push owns x; the translator pins implementations' Push(x any) owned (as Read/Write by name, checked with types.Implements).
- 2026-12-05 (T2): html's sync.OnceValues(entityMaps) split into two OnceValues read in place (two results bound to locals would move the global maps); unescapeEntity copies within b with a loop (GBC's copy takes no two borrows of one slice).
- 2026-12-05 (T2): unicode/utf16.Encode counts only valid supplementary runes as two units (Go's count over-allocates for runes > U+10FFFF and returns a[:n]); it allocates the exact length and returns a.
- 2026-12-05 (T2): structs is lowered but not in the translator's stdPkgs (no functions: TestStdSummaries requires a summary with functions).
- 2026-12-05 (T3): encoding/binary's Read/Decode borrow data mutably (//gbc:param data=mut; Go's &x and slices), Write/Encode/Append/Size borrow it; Go's pointer cases stay (0005: x.(*T) is x.(T)). A Go call passing a non-pointer to Read errors in Go and decodes into the variable in GBC (docs/limitations.md).
- 2026-12-05 (T3): binary's reflection fallbacks are split into reflect.go (stubs with Go's errors until T9) so binary.go stays Go's.
- 2026-12-05 (T3): io gains Go's ByteReader with a mutating ReadByte (bufio.Reader's is mut; bytes/strings Readers' shared methods satisfy it).
- 2026-12-05 (T3): the translator makes the variable of a single-type type switch case (not an interface or pointer) a borrowed variable, as for comma-ok assertions (T2).
- 2026-12-05 (T4): base32/ascii85 leave out NewEncoder/NewDecoder (plan decision); pem.Encode encodes the body at once in 64-byte lines; pem.Decode returns a copy of its rest (a result pair of a box and a borrow of the input has no //gbc:result form: borrows applies to every result).
- 2026-12-05 (T5): csv's Reader/Writer buffer the caller's reader/writer themselves (no bufio field: a library borrowing struct as a field of a Go-source borrowing struct has no translation); Read returns a new slice even with ReuseRecord; write errors are reported once.
- 2026-12-05 (T5): the translator treats interface fields of //gbc:borrows structs as borrowing fields (ref[I, a]), only under the directive, so inference for other structs is unchanged.
- 2026-12-06 (T6): tabwriter's internal panic/recover becomes an error field with early returns at the points Go's panic unwinds (keeping Go's n and leftover state, the pushed width included); Init is unsupported (NewWriter only).
- 2026-12-06 (T6): scanner.Scanner owns its source and has no Error field (a func field taking *Scanner needs func specs for fields, 0048 unresolved); errors always go to stderr. The differential harness gains goDiffRunStderr to compare them.
- 2026-12-06 (T7): mime's tables are one mutex-guarded struct loaded on first use (the plan's design); quotedprintable.Reader keeps its state behind a mutex because GBC's io.Reader.Read is shared (a mutating Read cannot implement io.Reader), with //gbc:locked helpers.
- 2026-12-06 (T8, delegated): maphash seeds come from crypto/rand as in Go's purego source, not math/rand/v2 as the plan allowed: M72 merged crypto/rand first, so no seed limitation remains.
- 2026-12-06 (T8): ioutil.Discard is ioutil's own discard value (a package-level interface must be initialized from a concrete value); it is not == io.Discard (documented).
- 2026-12-06 (T9): binary's coders take the byte order as a method parameter instead of a coder field: a struct holding the interface would either own it (Read/Write would take order by value, changing T3's signatures) or need //gbc:borrows, which coder/decoder/encoder (`type decoder coder`) cannot carry.
- 2026-12-06 (T9): binary.Read/Decode of a *[]T with an invalid T names []T in the error (Go: *[]T): GBC's data lends the slice itself (documented).
- 2026-12-06 (T10): ascii85.Encode's src is a view (//gbc:param src=view): Go re-slices the parameter, which made the translator infer an owned []byte and move the caller's slice.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Bugs found, not fixed
- Translator: passing a borrowed interface field (`r.r`, ref[io.Reader, a] in a //gbc:borrows struct) to an io.Reader parameter fails with "cannot borrow reference variable r.r: references to references are not supported" (it adds &); quotedprintable calls r.r.Read from a //gbc:locked method instead.
- Translator: //gbc:take on a nested guarded field (`return r.s.rerr`, r.s behind //gbc:guards) is not honored ("cannot move out of r.s.rerr, which is behind a lock guard"); a method on the inner struct with //gbc:take works.
- Translator: a field of a library borrowing struct type (*bufio.Reader, *bufio.Writer) in a Go-source //gbc:borrows struct is emitted without its lifetime ("field of borrowing type Reader must name its lifetimes"), and //gbc:lifetime cannot name the single lifetime; csv, quotedprintable buffer themselves instead.
- Translator: under a //gbc:guards lock, a guarded field read inside a composite literal of the same type (return &digest{s: d.s}) is not rewritten through the guard ("d.s undefined (type ref[digest])"); worked around with a local (adler32 Clone).
- Translator: an untyped nil argument for a view parameter (u.UnmarshalBinary(nil)) is not translated ("cannot use nil as view[uint8]"); limitations already list it for bytes.

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-12-05, planning (delegated)
- Re-surveyed by lowering Go 1.26.2's sources on main (8408acb); wrote decisions, design, acceptance and tasks T1-T10.

### Session 2: 2026-12-05, implementation (T1)
- T1: hash Cloner/XOF; encoding; adler32, crc32, crc64, fnv lowered; differential test, FuzzCRC 65 s, sanitize.

### Session 3: 2026-12-05, implementation (T2)
- Rebased onto main 8c94cce after T1. T2: unicode/utf16, structs, container/heap, html lowered; translator fixes for assertions as values and named-slice truncation (testdata/translate/assertions.go); TestStdDifferentialSmall.
- T3: encoding/binary (non-reflect) lowered; io.ByteReader; translator type switch case variables; TestStdDifferentialBinary, FuzzVarint 65 s, sanitize.
- T4: base32, ascii85, pem lowered; base32.Encoding boxed; TestStdDifferentialBaseN, sanitize.
- Rebased onto main (d9efb41, then 3954531); T1-T4 verified there and merged by the coordinator (9c911ab).
- T5: encoding/csv lowered with its own buffering; interface borrowing fields; TestStdDifferentialCSV, FuzzCSV 65 s, sanitize.
- T6: text/tabwriter and text/scanner lowered (no translator change); TestStdDifferentialText (stdout and stderr), sanitize.
- Rebased onto main 4a7ab8e (M72); T5-T6 verified at a9ee38b.
- T7: mime and mime/quotedprintable lowered (no translator change); TestStdDifferentialMime, sanitize.
- T8: hash/maphash (purego) and io/ioutil lowered, io.Discard/NopCloser added; TestStdDifferentialMaphash, sanitize.
- T9: encoding/binary reflection fallbacks for structs and arrays (MutValue setters); TestStdDifferentialBinaryReflect, sanitize.
- T10: four gocompat fixtures, ascii85.Encode borrows src, docs (gbc_vs_go section 10, testing, performance), ecosystem re-run (go-diff past pkg:html).
- Rebased T5-T10 onto main 95bc5c7 (M71 T1-T4, M72 close-out): package lists merged, docs combined, stdcov/roadmap regenerated; gbc_vs_go section 10 counts now 91/176, 62%. Verified: go vet ok; go test ./internal/translate ok (194 s); ./stdlib/... ok (TestLoweredCurrent, 135 s); driver set ok except TestRunFixtures/time_timer_deadlock/threads once under load (goroutine print order; passes -count=3 alone; not M70's). gofmt -l reports testdata/run/generic_func_infer.go, sched_migrate.go, shift_context.go, which are on main as committed (not M70's).
- 2026-12-06 — close-out: plan moved to plans/done/, retrospective written (coordinator).
