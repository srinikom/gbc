# 0041 — C output as a package tree

Status: proposed (2026-12-02, planning branch `go-compatible-directives`).
Builds on 0027 (build cache and units), 0002 (architecture), 0013
(packages). Related: 0040 (Go source mode).

## Motivation

0027 already splits a build into C units: the runtime, one unit per
standard-library package, one per user package (split by size above 256
KB). But the units are an internal detail:

* they live in a temporary build directory, named by position
  (`NN_name.c`), and disappear after the build;
* every unit includes one **per-program** header with all types,
  prototypes and per-type helpers, so a change to any type changes every
  unit's input;
* user packages are never cached (0027 unresolved: "needs per-package
  interface hashing");
* `gbc emit-c` and `-release` produce one large C file (1.1 MB for a
  5000-line program).

Goal: the generated C mirrors the Go program's structure (module →
package → file), each package with its own header, so that

* the C is readable and navigable like the Go it came from;
* a package recompiles only when it or the API of a package it imports
  changes (incremental builds);
* the tree can be built by other tools (make, ninja, an IDE via
  `compile_commands.json`) and inspected by debuggers with Go positions;
* no build ever needs one massive C file, release builds included.

## Review outcome (human, 2026-12-02)

The proposal stays `proposed`; answers are folded into the decisions
below and M51.

| Question | Answer |
|---|---|
| Q1 granularity | one `.c` per Go source file |
| Q2 build file | `build.ninja` plus `compile_commands.json` |
| Q3 instances | one file per instance under `gbc/instances/`, external linkage, each defined once |
| Q5 stability | an inspectable artifact: documented and deterministic, but no ABI promise between gbc versions |

## Decisions (proposed)

### 1. Layout

`gbc build -work DIR` (or `gbc emit-c -tree DIR`) writes:

```
DIR/
  build.ninja                   # decision 7
  compile_commands.json
  gbc/runtime/gbc_rt.h, rt_1.c … rt_3.c
  std/strings/strings.h, strings.c
  example.com/app/
    internal/util/util.h        # the package's public header
    internal/util/util_impl.h   # private types and helpers
    internal/util/parse.c       # one C file per Go file
    internal/util/format.c
    main.c (from main.go)
  gbc/instances/…               # decision 4
```

* Paths are the import paths; one `.c` per Go source file (a file over
  the size threshold still splits, `parse#2.c`).
* Byte-identical output across runs and `GBC_JOBS` values (as 0027).

### 2. Per-package headers

* `pkg.h` declares what importers need: exported types with their full
  layout (C needs it for by-value use), the unexported types those
  layouts contain (mangled names), function prototypes, method tables,
  and `extern` globals.
* `pkg_impl.h` holds everything else the package's own files share.
* A header includes the headers of the packages it imports, in import
  order; Go forbids import cycles, so headers never cycle. Include
  guards use the mangled package path.

### 3. Names

The existing package-prefixed C names are documented as a deterministic
mangling (module path → identifier, `_` escaping) that never collides.
The tree is an inspectable artifact (review Q5): names and layout may
change between gbc versions, and other C code should not link against
them.

### 4. Shared helpers and generic instances

Per-type helpers (drop, clone, equality, hashing, printing) and generic
instances are today emitted `static` in every unit that needs them.
Proposed:

* helpers of a named type live in its package (`pkg.c`, prototypes in
  `pkg.h`);
* helpers of unnamed composite types (`[]example.Foo`,
  `map[string]*T`) and generic instances are emitted once in
  `gbc/instances/`, one file per instance, keyed by a hash of the
  instantiated type, with external linkage;
* `static inline` copies stay allowed where a benchmark shows they
  matter (0027 already lets hot stdlib functions be inlined).

### 5. Incremental builds

* Each package's object is cached (resolves 0027's user-package
  question), keyed by its C files, its `pkg_impl.h`, and the content
  hashes of the `pkg.h` files it includes (transitively).
* Editing a function body changes only its package's `.c`; changing an
  exported type changes `pkg.h` and recompiles its importers.
* `gbc build -x` reports per-package hits and misses.

### 6. Release builds without one big file

`-release` keeps whole-program optimisation by compiling a generated
`release.c` that `#include`s every `.c` in the tree (a unity build):
still one translation unit for the C compiler, but no single generated
file, and the tree is the same in both modes. `gbc emit-c` (one file
on stdout) stays for quick inspection.

### 7. Driving the C compiler

GBC keeps compiling the tree itself (parallel, cached). It also writes a
`build.ninja` and `compile_commands.json` (review Q2), so the tree can be
rebuilt or analysed without GBC.

### 8. Source positions

Each `.c` file carries `#line N "path/file.go"` directives (GBC source,
or the original Go source in 0040's mode), so gdb, perf, sanitizers and
the C compiler's own errors point at Go lines.

## Ownership and safety impact

None: the same code is split differently. `TestNoGCDependencies`,
`-leakcheck`, sanitizers and tsan apply unchanged.

## Compatibility impact

New flags (`-work`, `emit-c -tree`). Cache keys change (one-time miss).
Release-mode speed must stay within noise of today's single file
(benchmarks in docs/performance.md).

## Tests

* `TestCTreeLayout`: the tree for a multi-package module matches the
  package structure; one `.c` per Go file.
* `TestCTreeStandalone`: the written `build.ninja`/Makefile builds the
  tree with no GBC process, and the binary equals GBC's.
* `TestCTreeDeterministic`: identical trees across runs and jobs.
* `TestIncrementalBody` / `TestIncrementalAPI`: a body edit recompiles
  one package; an exported-type edit recompiles its importers only.
* `TestReleaseUnity`: `-release` output equals today's, and benchmarks
  stay within noise.
* `TestLineDirectives`: a panic's C-level position (via `addr2line`)
  maps to the Go line.

## Unresolved questions

Q1, Q2, Q3 and Q5 were answered in the 2026-12-02 review (table at the
top). Still open:

4. Do we keep the 256 KB split once units follow files?
6. Does one-file-per-instance compile fast enough for programs with
   thousands of instances, or are instances batched per package? (M51
   T13 measures it.)
