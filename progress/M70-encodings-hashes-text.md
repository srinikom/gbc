# Progress: M70-encodings-hashes-text

## Current State  (rewritten each session)
- Plan approved 2026-12-05 under the human's delegation (no design doc: library ports per 0014).
- T1 done (hash Cloner/XOF, encoding, adler32, crc32, crc64, fnv); T2 done (unicode/utf16, structs, container/heap, html; translator: single-valued assertions, named-slice truncation, heap Push pins); T3 done (encoding/binary without reflection, io.ByteReader, type switch case variables); T4 done (base32, ascii85, pem). Next: T5 (after rebasing onto main d9efb41).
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

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Bugs found, not fixed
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
