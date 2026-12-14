# 0041 — C output as a package tree

Status: implemented (M51, closed 2026-12-03). Accepted 2026-12-02
(human; planning branch `go-compatible-directives`). Amended
2026-12-05 (M54, delegated): no program header (section "Amendment"
below).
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

Answers are folded into the decisions below and M51.

| Question | Answer |
|---|---|
| Q1 granularity | one `.c` per Go source file |
| Q2 build file | `build.ninja` plus `compile_commands.json` |
| Q3 instances | one file per instance under `gbc/instances/`, external linkage, each defined once |
| Q5 stability | an inspectable artifact: documented and deterministic, but no ABI promise between gbc versions |

## Decisions (accepted 2026-12-02)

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

## Implementation notes (M51)

Summary (2026-12-03, T1–T13). A build writes the tree of decision 1:
`<package dir>/<file>.c` per Go file (split at 256 KB as `<file>#2.c`;
code without a file in `_package.c`), `<pkg>.h` and `<pkg>_impl.h` per
package, `gbc/runtime/` (`gbc_rt.h`, `rt_N.c`, `std.c`),
`gbc/instances/` (one file per instance, compiled in 256 KB batches
`all.c`, `all#2.c`), `gbc/program.h` (what has no package header yet;
removed by M54, see "Amendment"), `release.c`, `build.ninja` and
`compile_commands.json`. Names are a
collision-free mangling of import paths (T2). Every helper of a named
type or instance is defined once with external linkage (T5, T6). Every
unit is cached by its source and transitive includes (T10). What is
still open: `gbc/program.h` includes every package header, so an
exported-type change recompiles every unit and cold builds are slower
than before M51 (T13; plan change request in progress/M51); the status
line above is changed at close-out.

### Inventory of the per-program header (T1, 2026-12-02)

Every user unit today is `defines + runtime declarations + [stdlib
declarations] + the program header + the package's functions`
(`codegen.Generate`). The program header is built from the `gen`
builders below. Measured over the 148 run fixtures and the 16 module
fixtures (`gbc emit-c`, the part from `/* ---- types ---- */` to the first
package): 67,078 lines of program header against 424,940 lines of
package code, and the header is compiled once per user unit.

| Item | Builder (today) | Names (today) | Where it goes (M51) | Task |
|---|---|---|---|---|
| `#define GBC_THREADS` and other build switches | `defines` | — | every unit, unchanged (a build-wide switch) | T8 |
| Runtime and stdlib declarations | `rtDecl`, `stdDecl` (split from `gbc_rt.h`, `gbc_std.h`) | `gbc_*` | `gbc/runtime/gbc_rt.h`, `std/...`, unchanged | — |
| Float→int conversions | `f2i` (fixed `static inline`) | `gbc_f2i_T` | runtime header (program-independent) | T3 |
| Named types: typedef + struct layout | `fwd`, `defs` | `T_<pkg>__Name`, fields `f_X` | the declaring package: `pkg.h` if exported or contained in an exported layout, else `pkg_impl.h` | T3, T4 |
| Instances of generic named types | `fwd`, `defs` | `T_<pkg>__Pair_u005bint_u002c…_u005d` | `gbc/instances/`, one file each | T6 |
| Unnamed composite types (slices, arrays, maps, channels, func values, tuples) | `fwd`, `defs` | `gbc_tN`, **numbered by first use across the program** | `gbc/instances/`, named by a hash of the type, not by a program-wide counter | T6 |
| Closure environments, goroutine starts, `wg.Go` spawns, rc blocks, escaping locals | `envs` | `gbc_envN`, `gbc_gostartN`, `gbc_spawnN`, `gbc_rcblkN`, `gbc_escN` (program-wide counters) | the creating package's `pkg_impl.h`, with per-package names | T4 |
| Package-level variables (`extern`) | `globals` | `G_<pkg>__name` | `pkg.h` for exported variables (importers read them), `pkg_impl.h` for the rest; definitions in the package (initialised by its init, which `main` calls) | T3 |
| Function and method prototypes | `funcProtos` (all `static` in the one-file program; in units, `static` only when no other unit calls it) | `F_<pkg>__f`, `M_<pkg>__T_m`, lifted literals | `pkg.h` for what other packages call, `pkg_impl.h` for the rest | T3, T4 |
| Per-type helpers: drop (`drop`, `tdrop`), printing (`fmtv`, `tfmt`, `ffmt`, `fmtr`), construction (`make`, `slfrom`, `push`, `pushn`), copies (`clone`, `tclone`, `iclone`, `vclone`, `vcopy`), equality and hashing (`teq`, `meq`, `mhash`, `mcmp`), map operations (`mget`, `mput`, `mins`, `mfind`, `mdel`, `mslot`, `mmut`, `ment`, `mclear`, `msort`), views (`vsplit`, `vclear`) | `protos`, `helpers`, all `static`, compiled into every unit (unused copies dropped by the C compiler) | `gbc_<kind>_tN` | a named type's helpers: its package (external linkage, T5); unnamed composites and instances: `gbc/instances/` (T6) | T5, T6 |
| Interface conversions | `helpers` | `gbc_conv_N` | the package of the conversion site, or instances when shared | T5, T6 |
| Goroutine entry thunks | `helpers` | `gbc_goentry_N` | the package of the `go` statement (`pkg_impl.h`) | T4 |
| Type descriptors and method tables | `data` (defined once, in the main unit; `extern` in the header) | `gbc_type_dN`, `gbc_vt_dN_iM` (program-wide numbers) | the dynamic type's package (named types) or `gbc/instances/`; names not taken from a program-wide counter | T5, T6 |
| `main`, `gbc_drop_globals_fn`, init calls | `body` | — | `main.c` of the main package | T7 |

Helper kinds seen across the fixtures (definitions and prototypes):
`drop` 3690, `fmtv` 1110, `tfmt`/`tdrop` 429 each, `make` 251, `push` 181,
`slfrom` 163, `conv` 150, `teq` 129, `clone` 98, map operations 45 each,
`goentry` 77, the rest under 45. What must change most: the three
program-wide counters (`gbc_tN`, environment numbers, descriptor numbers)
make every name depend on the whole program, so no package's C can be
stable on its own until T4–T6 derive those names from the type or the
package. T2 makes the names of functions, methods, types and variables
stable and unique (below).

### Names (T2, 2026-12-02)

Generated C names of Go entities (`types.PkgPrefix`, `types.MangleIdent`,
`codegen.funcName`):

| Entity | C name |
|---|---|
| function, function literal, function instance | `F_<prefix><ident>` |
| method | `M_<prefix><receiver>__<ident>` |
| named type (and type instance) | `T_<prefix><ident>` |
| package-level variable | `G_<prefix><ident>` |
| package `init` (and variable initialisers) | `F_<prefix>init_<N>` |

* `<prefix>` is empty for the main package and `P<path>__` for every
  other package. In `<path>` letters and digits stand for themselves, a
  `/` followed by a letter is `_`, and every other character is `_` plus
  a digit: `_0` for `_`, `_1` `.`, `_2` `-`, `_3` `~`, `_5` a `/` not
  followed by a letter, `_4hh` any other byte. So
  `example.com/app/internal/util` is `Pexample_1com_app_internal_util__`;
  `a/b_c` is `Pa_b_0c__` and `a_b/c` is `Pa_0b_c__` (the old scheme turned
  both into `Pa_b_c__`, and such a program failed to link).
* `<ident>` keeps letters and digits; `_` is `_0`, any other rune
  `_uXXXX` or `_UXXXXXXXX`.
* Type arguments in instance names are qualified by import path, not
  package name: `Box[example.com/m/x/util.T]`, so instances over two
  types `util.T` from different packages no longer share a C name (they
  failed to compile). A function literal is named after its enclosing
  function (`Run.func1`), its package being in the prefix.
* Both encodings are injective and never produce `__`, so a name splits
  uniquely at its first `__` (end of the prefix) and, for a method, at its
  last (receiver and method): no two entities share a C name, and a
  main-package name cannot imitate a package prefix.
* A name depends only on the entity's package path, its own name and
  (instances) its type arguments, never on the rest of the program.
* Not mangled this way: C names of stdlib functions implemented in the
  runtime (`gbc_std_<pkg>_<name>`, written by hand in `gbc_std.h`), and
  locals and fields (`v<N>_<name>`, `f_<name>`), which are scoped.

`TestMangleCollisions` (internal/types) decodes the encodings back over
random paths and identifiers and checks the splitting rules on adversarial
names; `TestMangleStable` (internal/driver) checks that two compiles give
identical C and that a package gets the same names alone and inside a
larger program. Fixture: `testdata/pkgs/run/samename`.

### Per-package headers (T3, 2026-12-03)

`codegen.Output.Headers` holds one header per package of the program
(and per package it imports), at `<import path>/<last element>.h`
(`std/<path>/…` for the standard library, `gbc/prelude/prelude.h` for the
prelude), in dependency order. `gbc build` writes them into its build
directory and compiles the units with `-I.`. A header has:

* an include guard `GBC_H_<prefix>` and `#include`s of the headers of
  the packages it imports (`types.Package.Imports`, in import order),
  plus any other package owning a type its layouts hold by value (the
  prelude);
* forward typedefs of every generated type it names;
* the layouts of the package's named types, after the definitions of the
  composite types and generic instances they hold by value; those are
  shared (they have no single owning package until T6), so each is
  wrapped in `#ifndef GBC_DEF_<name>` and may appear in several headers;
* `extern` declarations of the package's variables and prototypes of its
  functions that another unit calls (others stay `static` in their unit).

Private headers (T4): `<import path>/<last element>_impl.h` includes the
public header and holds the rest of the package's declarations. The
public header keeps the exported types, every type of the package that
its prototypes and variables name (an exported function returning an
unexported struct makes that layout public) and the package's types those
hold by value; the prototypes of functions used outside the package (by
another package's unit, or by the shared helpers, data or `main`); and the
exported variables. Everything else of the package goes to the private
header, which is written only when non-empty. While the helpers are
shared (until T5), any function or type a helper uses (a `Drop` method,
say) counts as used outside, so most private headers hold only
unexported variables for now. The units still include one program
header after the package headers (public, then private), for what T5–T6
have not moved yet: composite types and instances (guarded as above), closure
environments, the prototypes of unit-local functions, helpers and type
descriptors; that header includes every package header, so a user unit's
input still depends on the whole program. A stdlib unit's cache key
covers the headers. `gbc emit-c` and `-release` (one C file) are
unchanged. `TestPkgHeaders` compiles each header on its own.

### Helpers of named types (T5, 2026-12-03)

A struct-backed named type that is not a generic instance now has the
helper id of its C name (`gbc_drop_T_Pexample_1com_m__Doc` instead of
`gbc_drop_t7`, so these names no longer depend on the program), and its
helpers (`drop`, `clone`, `fmtv`, `fmtr`, `ffmt`, `meq`, `mhash`, `mcmp`)
are defined once, with external linkage, in the first unit of its
package; their prototypes go to the package's public header. Helpers of
other types, the zero values of map keys (`gbc_mzero_`, a variable), the
descriptor-keyed helpers (`tdrop`, `tfmt`, `teq`, `tclone`, conversions)
and goroutine entries stay `static` in the program header. The one-file
program (`emit-c`, `-release`) keeps every helper `static`.

Size over 23 bench programs, the 8 module fixtures and 4 run fixtures
(`gbc build`, default flags): file size 2,087,528 → 2,087,096 bytes
(−0.02%), `.text` 937,479 → 939,445 bytes (+0.21%); per program between
−288 and +816 bytes of `.text`. The units no longer each compile a copy
of these helpers, but an external helper is not dropped or inlined the
way an unused or small `static` one was. No benchmark has shown a need
for `static inline` copies yet (decision 4).

### Instances (T6, 2026-12-03)

Composite types (slices, arrays, maps, tuples, unnamed structs, …) are
named by a hash of their type, written with import paths:
`gbc_x<16 hex digits>` (the first 8 bytes of SHA-256), replacing the
program-wide counter `gbc_tN`, so these names no longer depend on the
program either. Every helper of a composite type or of a generic type
instance (and the zero value a map lookup returns, whose address
comma-ok compares) is defined once, with external linkage, in
`gbc/instances/<id>.c`, where `<id>` is the type's hash or the instance's
C name; prototypes (and `extern` zero values) are in the program header,
after forward typedefs of the structs that helpers define (map entries,
goroutine starts, defer frames). The instance files are compiled as one
unit (`gbc/instances`, which includes each file); since T13 they are
batched by size (question 6, "Measurements (T13)"). The
type definitions stay in the headers, guarded (`GBC_DEF_`), since they
are not link symbols. Generic function instances stay in their generic's
package's unit, where they were already defined once. Still `static` per
unit: helpers keyed by type descriptors (`tdrop`, `tfmt`, `teq`,
`tclone`, interface conversions), goroutine entries and closure
trampolines. `TestInstancesOnce` checks with `nm` that each instance
symbol is one global definition.

### One C file per Go file (T7, 2026-12-03)

A unit is now a Go source file (`ir.Program.Files` gives the file of a
position): `<package directory>/<file>.c`, for example
`example.com/app/util/parse.c` (`std/strconv/…` for the standard library).
A function goes to the file declaring it (a function literal to its own
file, a generic function instance to the generic's), a package-level
variable to its file, the helpers of a named type to the file declaring
the type, and `main()` with the program data to the file of `func main`.
Code with no source file (a package's variable initializer) goes to
`<package directory>/_package.c` (Go ignores files named `_*`, so no Go
file can take the name), method value thunks to `gbc/program.c`.

Question 4 (keep the 256 KB split?): kept, per file (`parse#2.c`). A
generated one-file program of 600 functions (13,211 lines, 3.3 MB of C)
builds in 4.0 s with the split (13 units) and 14.8 s without (2 units),
three runs each, 8 cores, `gbc build` defaults: one large file would
again be the longest compilation and leave the other jobs idle.
`TestCTreeLayout` checks the placement and the part naming.

### Tree on disk (T8, 2026-12-03)

`gbc build -work DIR` builds in `DIR` and keeps it (the C tree and the
objects next to their sources); `gbc emit-c -tree DIR` writes the tree
without compiling; `gbc emit-c` still prints the one-file program. Beyond
the layout of decision 1:

* every unit starts with `#include "gbc/runtime/gbc_rt.h"` (the build
  switches and the runtime and stdlib declarations, `Output.Prelude`)
  and `#include "gbc/program.h"` (what has no package header yet:
  closure environments, shared helpers, instance prototypes); the
  runtime's own units `gbc/runtime/rt_N.c` and `gbc/runtime/std.c` stay
  self-contained, so their cache keys do not depend on the program;
* the instance files are compiled through `gbc/instances/all.c`; an
  instance whose name is over 120 bytes (nested type arguments) is in
  `h<16 hex>.c`, a hash of the name, as file names are limited to 255
  bytes;
* unit names are the tree paths, so `-x` and compiler errors name
  `example.com/app/util/parse.c` and objects record a path that does
  not depend on the program (stdlib objects stay cacheable);
* `DIR` must be missing, empty or an earlier work directory (marked by
  `.gbc-work`), which is emptied first: a stale file from another
  program never stays in the tree. A directory gbc did not write is
  refused, not emptied;
* two generated files at one path (a user package whose import path
  starts with `gbc/` or `std/` and a file named like a generated one)
  are an error, not an overwrite.

`TestCTreeDeterministic` builds three programs with `GBC_JOBS=1` and `8`
and checks that the two trees (sources and objects) are byte-identical,
the programs run, `emit-c -tree` writes the same sources, a rewritten
tree loses stale files and a foreign directory is refused.

### Source positions (T9, 2026-12-03)

GBC input now gets `#line` directives too (before, only Go input did,
0040): with no mapping from the Go path, the driver maps a position to
its own file, made absolute, and line (`sourceLines`). The standard
library and the prelude have no file on disk and get none; after a
function a `#line` directive returns to the C file's own name, so
gcc's messages about generated code still name the tree path.
`gbc build` keeps compiling GBC input without `-g` (Go input has it by
default, 0040); `BuildOptions.Debug` turns it on.
`TestLineDirectives` (fixture `testdata/lines/panic`, two files) checks
that each unit names its own GBC file and that gdb and addr2line put the
panicking index of `pick` at `pick.go:9`.

### Incremental builds (T10, 2026-12-03)

Every unit is now cached, user packages too. A unit's key is its source
plus, in path order, each file of the tree it includes, transitively
(path, length, contents), with the compiler's identity and flags as
before (0027 decision 3). The key needs no separate interface hash: a
package's API is its header's text. So:

* an unchanged rebuild compiles nothing;
* a function body edit recompiles only the unit of its Go file (its
  `#line` numbers and code change; no header does);
* a change to an exported type changes its package's header and
  recompiles every unit that includes it: its own files and its
  importers, also those whose C text does not change (`b.c` passing an
  `a.Point` through);
* but every unit still includes `gbc/program.h`, which includes every
  package header, so the last case also recompiles packages that do not
  import the changed one. Moving the rest of `program.h` (closure
  environments, shared helpers, instance prototypes) into package
  headers would fix it; filed as a plan change request in Progress.

`TestIncrementalBody` and `TestIncrementalAPI` build a four-package
module with a fresh cache and read the misses from `-x`;
`TestIncrementalAPI` fails with a key of the unit's source alone (the
stale `b.c` prints 3, not 2). Measured on the generated 600-function
file of T7 (8 cores): a cold build 4.9 s, a rebuild after one body edit
1.4 s (before T10: about 4.0 s, every user unit recompiled), an
unchanged rebuild 1.0 s (front end and link).

### Release builds (T11, 2026-12-03)

`-release` compiles `release.c` at the root of the tree, which every
tree has (a unit build writes it too, so the tree is the same in both
modes). It holds the build switches and the runtime and stdlib runtime
as the one-file program has them (definitions `static`, so gcc inlines
them and drops what is unused), defines `GBC_H_runtime` so each unit's
`#include "gbc/runtime/gbc_rt.h"` is empty, and includes every program
unit in unit order. Two C rules make this work: a function or variable
declared `static` keeps internal linkage when a later declaration
(a unit's prototype) omits `static`; and with `-fwhole-program` gcc
gives the program's own functions (external in the tree, for the unit
build) internal linkage again, as the one-file program had. clang
ignores the flag (with a warning, silenced by `-w`).

Measured against the one-file program built with the same flags (all 23
`bench/` programs, 5 alternating runs, medians): run times within noise
(ratios 0.94 to 1.06; the outliers are concurrent programs whose
machine code is identical function for function, only addresses differ,
and whose medians vary by ±15% between rounds). Smaller binaries where
the one-file program kept unused code (`.text`: sorting 185 KB → 104
KB, fileio 147 → 72 KB, generics 17.4 → 14.2 KB). `TestReleaseUnity`
checks that `release.c` includes exactly the program units, that the
`-release` and unit trees are identical, that four programs run, and
that no program function (`F_`, `M_`, `gbc_drop_`) has external linkage
in the binary.

### Standalone build files (T12, 2026-12-03)

Every tree gbc writes (`build -work`, `emit-c -tree`) has a
`build.ninja` and a `compile_commands.json` at its root, made from the
same flags gbc compiles with (`compileFlags`; `emit-c -tree` takes the
build flags of the command line, `-O`, `-sanitize`, …):

* `ninja` in the tree compiles each unit to the object next to it and
  links the executable gbc would (`gbc build`'s `-o` base name, or the
  input's); `ninja release` builds `<exe>.release` from `release.c`
  (T11). The commands add `-MD` so ninja tracks headers, which changes no
  object; with `-g`, both gbc and ninja map their build directory to
  `.`, so the binaries are identical;
* `compile_commands.json` lists one entry per unit (directory, file,
  arguments, output) for clangd and other tools; its directory is the
  tree's absolute path, so a moved tree needs it regenerated.

`TestCTreeStandalone` builds three programs with gbc (`-work`; default
flags, `-g -leakcheck`, `-O1 -panic=abort -sched=threads`), runs ninja in
the tree and compares the executables byte for byte, builds and runs
`ninja release`, and checks the compilation database. It is skipped
when ninja is not installed.

### Measurements (T13, 2026-12-03)

`bench/buildtime.sh` times cold (empty cache), warm (unchanged) and
one-line-edit builds; `bench/module_gen.py` generates the 50-package
module (150 Go files, 4,301 lines, Go input), `bench/instances_gen.py`
a program with 3,002 instances. Against gbc just before M51 (74df17d),
8 cores, medians of 3 (full tables: docs/performance.md, "C package
tree builds"):

| build | before M51 | after M51 |
|---|---|---|
| 50 packages, cold | 5.54 s | 6.76 s |
| 50 packages, warm | 4.83 s | 1.58 s |
| 50 packages, body edit | 5.61 s | 2.40 s |
| 50 packages, exported type edit | 5.47 s | 6.30 s |
| bench programs, warm | 0.11–1.40 s | 0.05–0.62 s |
| bench programs, cold | 0.27–2.26 s | 0.31–2.48 s |
| 3,002 instances, cold | 33.5 s | 42.6 s |

Warm and body-edit builds are 2–3× faster. Cold builds and exported-type
edits are slower (+22% and +15% on the module): three units per package
instead of one, each including every package header through
`gbc/program.h`, and helpers that used to be `static` per unit and
dropped when unused are now compiled once each, out of line, whether
used or not (docs/limitations.md). Splitting `program.h` (the T10 plan
change request) addresses the exported-type case.

Question 6, on the instance program: one unit for all 3,002 instance
files 91.5 s (the longest compilation of the build, run alone on one
core); one unit per instance 203 s (a unit's fixed cost 3,002 times);
batches of 64 instances 42.8 s, of 400 41.4 s; batches split at
`UnitSplitBytes` (256 KB, as a Go file's unit: `gbc/instances/all.c`,
`all#2.c`, …) 42.6 s, chosen so one rule splits all generated C.
`TestUnitSplit` checks that instances split at a lowered size.

## Amendment (2026-12-05, delegated): no program header

M54 (planned under the human's delegation of 2026-12-05) removes
`gbc/program.h`, so decision 5 holds as written: an exported-type
change recompiles the package and the units including its header (its
importers, and theirs through their headers), not every unit. No
user-visible semantics change.

* **Includes.** A unit includes `gbc/runtime/gbc_rt.h`, its own
  package's private header (`pkg_impl.h`, which includes `pkg.h`, which
  includes the imports' `pkg.h`), or its public header when it has no
  private one, and the header declaring any other name it uses that a
  package header holds: the owner's public header, or its private
  header when the declaration is private. That happens where a unit
  names another package's declarations without importing it: a generic
  function instance lives in the generic's package but names the
  caller's types; the main unit's type descriptors and method tables
  name the helpers and methods of every dynamic type; an instance
  batch names the types of its instances. A header that another
  included header already includes is left out.
* **Declarations.** What `program.h` held besides the package headers
  (float→int conversions, forward typedefs, composite type definitions,
  closure environments and spawn records, function prototypes, helper
  struct typedefs, helper and instance-helper prototypes, and the
  static shared helpers: trampolines, descriptor-keyed helpers,
  interface conversions, goroutine entries) is a pool of top-level
  declarations in program order (`codegen/decls.go`). Each unit carries,
  after its includes, the declarations it names, transitively (a
  closure over identifiers). Program order is a valid C order, so any
  closed subset is too. Definitions are guarded (`GBC_DEF_<name>` for
  composites, as in headers; `GBC_DECL_<name>` for environments and
  static helpers), so `release.c`, which includes every unit in one
  translation unit, defines each once; prototypes, forward typedefs and
  `extern`s may repeat.
* **Open questions of M54, decided.** Closure environments, spawn
  records and shared helpers go into the units that use them, not into
  the creating package's `pkg_impl.h` (a header would recompile the
  package's other files when one changes) nor into per-instance
  headers under `gbc/instances/` (thousands of small files for the
  3,002-instance program, no gain: the cache key covers a unit's own
  text). A unit learns which instance prototypes it needs from the
  names in its C text. A composite type used by several packages
  (`[]a.T` in b and c) has no owner: its definition is named by the
  type's hash and guarded, so every unit or header needing it carries a
  copy, and a named type it holds by value makes the unit include that
  type's header.
* **Missing declarations.** Units are compiled with `-w`, which hides
  gcc 11's implicit-declaration warning, so a prototype missing from a
  unit would compile with the wrong type. `TestUnitsDeclareAll`
  compiles every unit of the module fixtures and eight run fixtures
  with `-Werror=implicit-function-declaration` and without `-w`;
  `TestUnitIncludes` checks the includes of the incremental module
  (c.c: the runtime header and c.h only).
* **Effect (T2).** On the 50-package module a unit's preprocessed input
  falls from about 500 KB to 230–270 KB (`p25/ops.c`: 503,560 →
  268,649 bytes; the runtime and system headers are about 230 KB of
  it). The C compiler's CPU time over all units of a cold build (a `CC`
  wrapper timing each call) is back to the level before M51: 33.2 s at
  74df17d (58 units), 37.4 s at M51 (159 units), 33.6 s with T2 (159
  units). Most of the remaining per-unit cost is fixed:
  compiling a file that includes only `gbc_rt.h` takes 0.05–0.06 s of
  CPU (0.04 s of it the system headers), and the tree has 151 user
  units where gbc before M51 had 50 package units. A precompiled
  `gbc_rt.h` cuts that to 0.01–0.02 s and gives identical objects
  without `-g`, but different debug information with it (and needs a
  ninja rule and a clang variant); not done: it would also have to be
  built before any unit starts, which costs about what it saves on a
  cold build of this size.
* **Measurements (T4).** Cold builds, 74df17d / M51 / M54, medians
  (docs/performance.md, "Per-package headers only"): module total CPU
  33.8 / 41.1 / 37.0 s, C compiler CPU 30.6 / 35.3 / 31.7 s; 3,002-
  instance program C compiler CPU 163.7 / 180.2 / 162.7 s. M54 removes
  the compiler's share of M51's regression; about 3 s of CPU remain in
  gbc itself (front end and tree, cache keys, build files). The
  machine was shared (load 13–50), so wall-clock parity with 74df17d
  could not be shown; profiling gbc's own time on the module and a
  repeat on a quiet machine are left as a follow-up.
* **Unused helpers (T3).** Helpers are generated on demand, but some
  in groups: a map type's lookup, insertion, deletion and in-place
  update helpers come together. Before they are placed, a reachability
  pass over names (`placeHelpers`; roots: the functions, variables,
  type descriptors, `main`, shared helpers and environments; then each
  kept helper's own names) drops the helpers of named types and
  instances that nothing names. The pass yields a set; helpers keep
  their generation order and instance files their sorted order, so the
  tree stays deterministic. Dropped: 5 of 269 instance helpers on the
  50-package module (one map's `mdel`, `mmut`, `mput`, `mfind`,
  `mget`), 3,000 of 12,002 on the 3,002-instance program (each
  `map[string]Si`'s `mins`, `mdel`, `mmut`; batch units 1.78 → 1.59 MB,
  15 → 12 batch units); no helper of a named type was unused in
  either. `TestUnusedHelpersDropped` checks that every helper defined
  in the tree is named elsewhere in it.
* **Unchanged.** Type descriptors and their helpers keep program-wide
  numbers (`gbc_type_dN`, `gbc_tdrop_dN`), and goroutine starts
  (`gbc_gostart_N`, `gbc_goentry_N`) a program-wide counter, so a
  change to the set of dynamic types or of `go` statements renames them
  and recompiles the units naming them (docs/limitations.md).

## Amendment (2026-12-05, delegated): internal library packages

M67 (planned under the human's delegation of 2026-12-05) adds Go's
internal standard-library packages (`internal/byteorder`,
`internal/godebug`, `crypto/internal/fips140`, ...; 0014 amendment of
the same date). They need nothing new here: an internal package is a
library package, so

* its files are units at `std/<import path>/` like any library
  package's (`std/internal/byteorder/byteorder.c`, `byteorder.h`);
* its C names use decision 3's mangling of its path
  (`F_Pinternal_byteorder__BEPutUint64`), and its externs the runtime's
  `gbc_std_<path>_<name>` (`gbc_std_internal_godebug_getenv`);
* its objects are cached like other library units, keyed by their
  source and includes, never by the program.

A user package cannot have a library package's path (the loader
resolves the library first, 0013), and Go's rule forbids user code to
import an internal one, so the `std/` paths stay unambiguous.
`TestInternalByteorderTree` checks the tree of a program that reaches
`internal/byteorder` through `encoding/base64`.

## Unresolved questions

Q1, Q2, Q3 and Q5 were answered in the 2026-12-02 review (table at the
top). Still open:

4. Do we keep the 256 KB split once units follow files? (Answered in T7: kept, per file; see "One C file per Go file".)
6. Does one-file-per-instance compile fast enough for programs with
   thousands of instances, or are instances batched per package?
   (Answered in T13: neither; instance files are compiled in batches of
   up to 256 KB of C, see "Measurements (T13)".)
