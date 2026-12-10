# 0082 — Object-file and debug-information readers

Status: proposed (the plan stays queued: no user or corpus module needs
these packages yet). Decided under the delegation, 2026-12-09: 1, keep
queued and, when activated, the owned-data scope below; 2, 3 and 6 as
written; 7, Go's build-info blob in GBC executables as an optional task.
Decisions 4 (DWARF types) and 5 (`debug/gosym`) are soundness questions
for the human, deferred 2026-12-09. The library-handle prerequisite of
4 (a) is settled by the human's cross-plan decision recorded in 0076
(library types' pointers may be thread-safe shared handles through a
library-only `//gbc:shared arc` directive). Plan: M83-debug-formats. Builds on 0001, 0012
(`arc`), 0014 (stdlib; internal library packages), 0015 and M71's
amendment (readers over borrowed streams; `zip.NewReader` reads
eagerly), 0052 (borrowing structs; decision 7, offsets instead of
self-referential slices), 0068 (`runtime/debug.ReadBuildInfo`).

Items marked **Decision needed (soundness, the human)** would make GBC
accept something it rejects today on ownership or aliasing grounds;
they are not decided here. **Decided (delegated, 2026-12-09)** items add no
checker rule.

## Motivation

`debug/elf`, `dwarf`, `gosym`, `macho`, `pe`, `plan9obj` and
`buildinfo` (15 261 lines of Go 1.26.2) read executables and their
debug information. **No corpus package imports any of them** (checked
2026-12-09 over every module in `ecosystem/corpus.txt`), and two of
them do not apply to GBC's own output: GBC executables are C programs
linked by the system C compiler, so they carry no Go symbol table
(`gosym` reads Go's pclntab) and no Go build-information blob
(`buildinfo` looks for Go's `\xff Go buildinf:` header; GBC's
`runtime/debug.ReadBuildInfo` reads a string the driver records, 0068
decision 5). The packages are useful to tools that inspect *Go*
binaries (`go version -m` clones, vulnerability scanners, symbolizers)
and to tools reading ELF/Mach-O/PE/DWARF in general.

Re-survey on main (2026-12-09; Go's files in one module with the
debug, `internal/saferio`, `internal/xcoff` and `internal/zstd` import
paths rewritten so each package sees the others; `gbc check`, first
gate):

| package | first-gate diagnostics | what they are |
|---|---|---|
| `debug/dwarf` | 3 | `entry.go:732:15`, `line.go:21:6`, `typeunit.go:112:6`: "buf borrows and cannot be a field of another struct" (`Reader`, `LineReader`, `typeUnitReader` hold a `buf` whose `data` is a sub-slice of the `Data`'s sections) |
| `debug/elf` | 2 (+ dwarf, zstd, saferio) | `file.go:162:24` "Reader borrows and cannot be stored in an interface" (zstd); `file.go:337:24` "NewFile uses package unsafe (unsafe.Sizeof)" |
| `debug/macho` | (dwarf, saferio) | `saferio.SliceCap uses package unsafe (unsafe.Sizeof)` (GBC's `internal/saferio` has `SliceCap` unsupported, `ReadDataAt` Go-only: docs/limitations.md) |
| `debug/pe` | 2 (+ dwarf, saferio) | `readCOFFSymbols` and `COFFSymbolReadSectionDefAux` use `unsafe.Pointer` (reinterpreting an 18-byte symbol as an aux record) |
| `debug/plan9obj` | 2 | "sym borrows and cannot be passed to or returned from a function" (`sym.name` is a sub-slice of the symbol table) |
| `debug/gosym` | 12 | two lock-region errors ("mark functabFieldSize //gbc:locked mu"); "Obj borrows and cannot be used as a type here / stored in a slice"; "sym borrows ..."; "slice returns a LineTable by value in GBC (LineTable borrows)" |
| `debug/buildinfo` | 1 (+ elf, dwarf) | `buildinfo.go:366:10`: "buf is assigned a borrow (buf[:chunkSize], line 370) and an owned value here" |
| `internal/zstd` | 8 | borrowing `Reader` passed to functions and stored in a slice; `seqCodeInfo` "modified after initialization" |

Missing library pieces: `io.Seeker`, `io.ReadSeeker`,
`io.SectionReader`/`NewSectionReader` (the sections' `Open` returns an
`io.ReadSeeker`), `internal/saferio.ReadDataAt` and `SliceCap`,
`internal/abi`'s pclntab magic constants (gosym), `internal/xcoff`
(buildinfo, AIX), `internal/zstd` (zstd-compressed ELF sections).

## Decisions

### 1. Scope and timing (decided, delegated)

No program GBC compiles needs these packages today. **Decided
(delegated, 2026-12-09): keep M83 queued** until a user or corpus module needs one; when
activated, ship the parts with clear owned-data shapes first:

* **In:** `io` additions, `internal/saferio` completed, `debug/elf`,
  `debug/macho`, `debug/pe`, `debug/plan9obj`, `debug/dwarf` without
  the type graph (entries, `Reader`, `LineReader`, ranges, `Data.New`),
  `debug/buildinfo` for ELF, Mach-O, PE and Plan 9 Go binaries.
* **Deferred (decisions 4 and 5):** `dwarf.Data.Type` and the `Type`
  graph; `debug/gosym`; zstd-compressed sections; XCOFF.

That is about 11k of the 15k lines, in six tasks. The deferred parts
are where Go's API exposes shared or cyclic pointer graphs.

### 2. Files, sections and the `io.ReaderAt` (decided, delegated)

Go shape:

```go
f, _ := os.Open(path)
defer f.Close()
ef, _ := elf.NewFile(f)          // keeps f in every Section and Prog
text := ef.Section(".text")
b, _ := text.Data()              // reads through f now
r := text.Open()                 // io.ReadSeeker over a SectionReader of f
ef2, _ := elf.Open(path)          // owns the file; ef2.Close() closes it
```

Go's `File` keeps the caller's `io.ReaderAt`, and each `*Section` and
`*Prog` embeds it (plus an `*io.SectionReader`) and reads lazily. In
GBC a `File` borrowing `f` would make every `*Section` a borrowing
struct inside `File.Sections []*Section` (borrowing structs cannot be
in slices: M97's shape B3), and `elf.Open` would borrow its own file.
M71 met the same question for `archive/zip` and decided (delegated,
2026-12-05) to read eagerly into owned data. Same here:

* `NewFile(r)` borrows `r` only during the call: it reads the headers,
  and every section's and program segment's file bytes into an owned
  buffer of that `Section`/`Prog` (`SHT_NOBITS` sections read none).
  A read error is kept with the section and returned by `Data`,
  `Open` and `ReadAt`, as Go returns it then. `Open(name)` reads the
  file through `NewFile` and closes it before returning; `File.Close`
  returns nil.
* `Section`/`Prog` methods `Data`, `Open` (an `io.ReadSeeker` over a
  copy, as `bytes.NewReader` copies) and `ReadAt` (over the owned
  bytes) behave as Go's for files that do not change while open.
  Compressed sections (zlib) are decompressed by `Data`/`Open` from
  the owned compressed bytes, as Go does.
* The embedded `io.ReaderAt` field becomes a `ReadAt` method (Go
  programs that call `s.ReadAt` keep working; naming the field
  `s.ReaderAt` is a translate error).
* Memory: the file's size (segments overlap sections, so up to about
  twice), held while the `File` lives; Go holds only what is read.
  docs/limitations.md.
* Rejected alternatives: borrowing (above); an `arc`-shared reader or
  buffer (lazy and memory-light; the human allowed library shared
  handles on 2026-12-09, `//gbc:shared arc` in 0076, so it can replace
  the copies later without API change).

`macho`, `pe` and `plan9obj` follow the same shape (`macho.FatFile`'s
arches each own their `File`).

### 3. Sub-slices kept in readers (decided, delegated)

`dwarf.buf.data`, `plan9obj`'s `sym.name`, `buildinfo`'s read buffer
hold sub-slices of data the reader owns or borrows. In
`stdlib/gosrc`, following 0052 decision 7 (offsets instead of
self-referential slices) and M71's flate port: `buf` keeps a section
selector and an offset range into the `Data`, and its methods take the
`Data` (or a view of the section) as a parameter; `dwarf.Reader` and
`LineReader` borrow their `Data` (local values, 0052 decision 3, as
Go's are used); `Reader`'s current-unit `*Entry` (Go keeps the pointer
it also returned to the caller) becomes the few values it reads from
it; `plan9obj` copies symbol names into strings at parse time (Go
converts them to strings too); `buildinfo` uses two variables where it
mixes a borrowed and an owned buffer. Exact.

### 4. The DWARF type graph (decision needed (soundness, the human); deferred 2026-12-09: plan stays queued)

`d.Type(off)` returns `dwarf.Type` values that form a **cyclic graph**:
a `struct list { struct list *next; }` gives a `*StructType` whose field
is a `*PtrType` whose `Type` is the same `*StructType` (Go caches each
type by offset before reading its fields, `typeCache[off] = t`, and
patches array sizes through pointers into fields under construction,
`fixups.recordArrayType(&f.Type)`). Types are also shared (a DAG): one
`*BasicType` for `int` appears in thousands of fields. Options, for
when a program needs it:

* **(a) Shared, immutable types with declaration stubs on back
  edges.** Each type is an `arc` of an immutable value (built in an
  arena by offset, then frozen bottom-up); a reference that closes a
  cycle becomes a `*StructType` (or `TypedefType`) stub with
  `Incomplete` set and Go's `String()` (Go prints a named struct as
  `struct name` anyway). DAG sharing stays, cycles disappear, nothing
  leaks; Go code following `ptr.Type` into a cycle sees the stub's
  empty field list, and pointer identity of types differs (GBC has no
  interface `==` for these anyway). Needs library `arc` handles: allowed
  by the human's cross-plan decision of 2026-12-09 (`//gbc:shared arc`,
  0076); the stubs on back edges and the frozen-arena build remain the
  open soundness question.
* **(b) Owned trees with stubs.** No sharing: every use of a type
  copies its subtree; exponential in nesting depth for real programs.
  Not viable.
* **(c) Arena handles.** `Type` values are indexes into the `Data`
  with accessor methods: changes Go's public fields (`PtrType.Type`,
  `StructType.Field`) into methods; not Go's API.
* **(d) Keep `Type` unsupported** (recommended for M83): the rest of
  `dwarf` does not depend on it.

Also needed then: `Data.Type` mutates the cache, so it would take a
mutex-guarded cache to be callable while a `Reader` borrows the `Data`
(the usual loop reads entries and resolves their types).

### 5. `debug/gosym` (decision needed (soundness, the human); deferred 2026-12-09: plan stays queued)

`NewTable` builds `Func`s that embed a `*Sym` pointing into the table's
own `[]Sym`, a `LineTable *LineTable` shared by every `Func` (with a
mutex and lazily filled caches), and an `Obj *Obj` whose `Funcs []Func`
point back at the `Obj` (a cycle). Options: (a) `arc` handles for the
shared `LineTable` and `Obj` (with the back pointer weak or dropped)
and copies of each `Sym`; (b) copies everywhere and `Func.Obj` nil;
(c) keep unsupported. It only reads Go binaries' pclntab, which GBC
binaries do not have. **Recommendation: (c)** for M83.

### 6. `unsafe` and missing internals (decided, delegated)

* `elf`: `unsafe.Sizeof(Sym64{})` etc. become the existing size
  constants (`Sym64Size`, ...). `pe`: the aux-symbol reinterpretation
  becomes decoding of the 18 symbol bytes with `encoding/binary`
  (same values). Exact.
* `internal/saferio`: `ReadDataAt` lowered now that `io.ReaderAt`
  exists; `SliceCap[E]` callers use `SliceCapWithSize(binary.Size of
  E)` in the gosrc copies (the generic one stays unsupported).
* `io`: `Seeker`, `ReadSeeker`, `SectionReader`, `NewSectionReader`
  (Go's API; state behind a mutex like `bytes.Reader`, so `Read`/`Seek`
  take a shared receiver), with differential tests.
* `gosym`'s `internal/abi` constants: copied when gosym is planned.
* zstd-compressed ELF sections: `Data`/`Open` return an error naming
  the limitation (`internal/zstd` has borrowing readers and a lazily
  built global table; port it when needed). XCOFF (AIX):
  `buildinfo` returns Go's "unrecognized file format" for it.

### 7. Build information in GBC executables (decided, delegated)

`buildinfo.ReadFile(os.Args[0])` and `go version -m` find nothing in a
GBC executable. The driver already has the module information (0068
decision 5); codegen could also emit Go's blob (a 32-byte header
`\xff Go buildinf:` with the inline-strings flag, then the
length-prefixed Go version and module info) in a data section, so
both work. Small (driver/codegen, plus a run fixture reading its own
build info), no language change; `debug.ReadBuildInfo` could then read
the same blob. **Decided (delegated, 2026-12-09):** include it as an
optional last task (T6).

## Ownership invariants

* Every `File`, `Section`, `Prog`, `dwarf.Data` owns its bytes; no
  reader keeps the caller's `io.ReaderAt` after `NewFile` returns.
* `dwarf.Reader`/`LineReader` borrow their `Data` (shared); their
  cursors are offsets into it, never slices kept across calls.
* Nothing in the in-scope packages is shared or cyclic; the parts that
  would need sharing (decisions 4, 5) are not provided.

## Compatibility impact

* New packages plus `io` additions; nothing accepted is rejected.
* Differences (docs/limitations.md): sections are read when the file is
  opened (memory, and errors of unreadable sections reported by
  `Data`/`Open` as in Go); `File.Close` closes nothing; the embedded
  `ReaderAt` field is a method; `dwarf.Data.Type`/`AddTypes`/type
  units, `debug/gosym`, zstd sections and XCOFF not provided; GBC
  executables have no Go symbol table.

## Unresolved questions

* Decisions 4 and 5 (if ever planned: the human; deferred 2026-12-09).
  Library `arc` handles themselves are allowed (0076, `//gbc:shared
  arc`).
* When to activate (demand).
* Whether the eager copies should become `arc`-shared immutable
  buffers later (memory), once library handles exist.
