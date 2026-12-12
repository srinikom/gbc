# 0002 — Compiler architecture and phase invariants

```
 INPUTS
 +----------------------+  +----------------------+  +----------------------+
 | Go source (.go)      |  | GBC source           |  | stdlib/gosrc (Go)    |
 | ordinary Go programs |  | //go:build gbc files,|  | the standard library |
 |                      |  | -lang gbc            |  | written in Go        |
 +----------------------+  +----------------------+  +----------------------+
            |                         |                         |
            | internal/gosrc          |                         | stdlib/lower
            | internal/translate      |                         | (go run, ahead of
            | (each build, cached)    |                         |  time; checked in)
            v                         |                         v
 +----------------------+             |              +----------------------+
 | GBC source           |             |              | stdlib/_src (GBC)    |
 | (in memory, overlay) |             |              | embedded in gbc      |
 +----------------------+             |              +----------------------+
            |                         |                         |
            +-------------------------+-------------------------+
                                      |
                                      |   + hidden prelude package (gbc/prelude)
                                      v
                          +-----------------------+
                          | Parse / load          |  internal/frontend
                          +-----------------------+
                                      |  go/ast
                                      v
                          +-----------------------+
                          | Type check            |  internal/types
                          +-----------------------+
                                      |  types.Info
                                      v
                          +-----------------------+
                          | Lower to IR           |  internal/ir
                          +-----------------------+
                                      |  CFG IR
                                      v
                          +-----------------------+
                          | Borrow check          |  internal/borrow
                          +-----------------------+
                                      |  checked IR (unchanged)
                                      v
                          +-----------------------+
                          | Codegen               |  internal/codegen
                          +-----------------------+
                                      |  C tree: one .c per Go file + runtime
                                      v
                          +-----------------------+
                          | Build: cc, link       |  internal/driver
                          | (object cache, jobs)  |
                          +-----------------------+
                                      |
                                      v
                                 executable

 Any phase may stop with diagnostics; later phases then do not run.
 For Go input, diagnostics are mapped back to the Go source positions.
```

| Phase | Package | Input | Output / invariant |
|---|---|---|---|
| Go → GBC | `internal/gosrc`, `internal/translate` | Go files (`gbc build/run/check` with `-lang auto` or `go`; `gbc test` via `internal/gotest`; `gbc translate`) | Ordinary Go is type-checked with `go/types`, then lowered to GBC in memory: borrows, `view`/`mut` signatures, exact clones, `mutex[T]`, `arc`/`rc` sharing, registries, once-guarded fields, guarded hooks … as `//gbc:` directives and inference decide (0016, 0025, 0031, 0040). The lowered text is compiled through an overlay (the user's files are never written); diagnostics are mapped back to Go positions. The translator checks its own output with the driver (`driver.CheckPathsOverlay`), so `gosrc` sits above both. Lowered files and package summaries are cached (`GBC_CACHE`). `gbc vet` (`internal/gbcvet`) checks `gbc`/`!gbc` twin files and `//gbc:shared arc` types. |
| Stdlib lowering | `stdlib/lower` (`go run ./stdlib/lower`) | `stdlib/gosrc/<path>` (Go) | `stdlib/_src/<path>` (GBC, checked in, embedded by package `stdlib`); `TestLoweredCurrent` fails when it is stale (0014 "Packages written in Go"). Packages written directly in GBC live in `stdlib/_src` only. |
| Parse / load | `internal/frontend` | bytes | `*ast.File` with exact spans (standard `go/parser`); syntax errors become `syntax` diagnostics. The loader resolves imports to the embedded standard library, the main module and its dependencies (`internal/gomod`, 0013, 0031), and resolves `//go:embed` (0036). |
| Check | `internal/types` | AST | `types.Info`: every visited expression has a concrete type and mode; every identifier is resolved; every unsupported construct produced an `unsupported` diagnostic. Ownership properties (`IsCopy`, `NeedsDrop`, `Zeroable`, `Cloneable`) and `Send`/`Sync` are defined on `types.Type`. References appear inside aggregates only where 0008 and its amendments (0049, 0052) allow: fields of structs with lifetime parameters. Also enforces the package-level-variable rules listed under "Ownership checks" below. |
| Lower | `internal/ir` | Info (error-free) | CFG of basic blocks. Every access is a `Place` (local + field/deref/index projections; a package-level variable is reached through a `GlobalRef` rvalue, a loan-free reference) with an operand kind (`copy`, `move`, `read`, `const`). Borrows are explicit `Ref` rvalues, and views explicit `SliceRef` rvalues whose loan covers the whole source place (auto-borrows, `mut→ref`/`mutview→view` coercions and mut/mutview reborrows materialized). A view `v` is dereferenced as `*v`, typed as a slice of its element type. Function literals are lifted to separate IR functions whose leading parameters are `ref[T]`/`mut[T]` captures (uses become `*capture`); `MakeClosure` creates the value (borrowing: one loan per captured place; owning: moves into the environment), `CallValue` calls one (an exclusive use of the callee), `FnBorrow` reborrows one. Every scope exit (block end, `break`, `continue`, `return`) carries explicit `Drop`/`StorageDead`. Deferred calls are lowered to flag-guarded calls at each exit (in functions with a `defer` inside a loop, to a run-time defer list, `DeferPush`, drained at each exit; 0022). Local/block IDs are dense and deterministic. |
| Borrow check | `internal/borrow` | IR | Diagnostics only; the IR is not modified. Per-function analyses plus two whole-program ones (see "Ownership checks"). |
| Codegen | `internal/codegen` | checked IR | The C package tree (0041, 0027): `gbc/runtime/gbc_rt.h` (the runtime's declarations, included by every unit); the runtime's definitions in three units `gbc/runtime/rt_1.c` … `rt_3.c`; the C standard-library runtime `gbc/runtime/std.c` (programs importing the standard library); one unit per Go file (`<pkg dir>/<file>.c`, `_package.c` for code with no file, `gbc/program.c` for the entry point), split into `<file>#2.c` … when it would exceed `UnitSplitBytes` (256 KB); a public and a private header per package; helpers of composite types and generic instances in `gbc/instances/` (compiled as `all.c`, `all#2.c`, … split by the same size); `gbc/tzdata/zoneinfo.c` when needed. Also `release.c` (a unity build over the tree, the runtime `static`) and the whole program as one file (`gbc emit-c`, `-keep-c`). Each file carries `#line` directives to the GBC or Go source. Moves zero their source; drop functions are idempotent on zero values and zero their target. |
| Build | `internal/driver` | C units | The tree is written to a temporary directory (or `-work DIR`), with `build.ninja` and `compile_commands.json` (0041 decision 7). Each unit is compiled with `cc -O2 -std=gnu11 -fwrapv -fno-strict-aliasing -ffp-contract=off -w -ffunction-sections -fdata-sections -I. -c`, up to `GBC_JOBS` (default: the number of CPUs) at once; **every** unit's object comes from the object cache (`GBC_CACHE`, `gbc clean -cache`) when its source, the tree files it includes, the compiler and the flags match (0027, 0041 decision 5); linked with `-Wl,--gc-sections … -lm`. `-release`: `release.c` in one command with `-fwhole-program`, no cache. Go input adds `-g` and `-fdebug-prefix-map`. Optional `-DGBC_LEAKCHECK` (`-leakcheck`), `-DGBC_PANIC_ABORT` (`-panic abort`, 0009), `-fsanitize=address,undefined -fno-sanitize-recover=undefined` (`-sanitize`), `-fsanitize=thread` (`-tsan`). Programs with goroutines add `-pthread` and pick a goroutine runtime (0017): the user-space M:N scheduler (`-sched user`, the default; x86-64 Linux only, elsewhere threads; adds `-fcf-protection=branch -fstack-clash-protection`; `-stack`/`GBC_STACK` set the stack size) or one OS thread per goroutine (`-sched threads`, `-DGBC_SCHED_THREADS`). Checked goroutine stacks (0086, M62) exist only as a measurement prototype (`GBC_STACKCHECK_PROTO=1` adds `-DGBC_STACKCHECK_PROTO`); there is no `-stackcheck` flag yet. |

## The hidden prelude

Part of the language is implemented in GBC source embedded in the
compiler (`runtime/prelude.go.txt`, `runtime/prelude_syncmap.go.txt`):
errors from `errors.New` and `fmt.Errorf` (0005, 0028), `recover`'s
runtime errors (0009), `fmt.Fprint*` writers (0015), fmt functions as
values (0032) and `sync.Map` (0072 decision 5). When a program needs it
(`driver.needsPrelude`), the driver parses it as `gbc_prelude.go` (plus
`gbc_prelude_syncmap.go` when `sync.Map` is named) and checks it as the
hidden package `gbc/prelude` (`types.PackageSrc.Hidden`) ahead of the
user's packages; it goes through every phase like any package, has no
`#line` mapping, and its externs are implemented in `gbc_rt.h`.

## Ownership checks

The analyses of `internal/borrow` (0001 unless noted):

* **Init/move** (`init.go`): "maybe uninitialized" dataflow over move
  paths; use after move, use before initialization, moves out of borrowed
  or indexed content; mutability through shared references.
* **Loans** (`loans.go`): NLL liveness × loan flow with place-overlap
  conflicts; `//gbc:static` parameters of standard-library functions may
  not receive a borrow of a local (0078 decision 8).
* **Lifetimes** (`lifetimes.go`, 0008): origin pseudo-loans per
  parameter lifetime; returned and stored references; call results.
* **Per-position loan sets** (`slots.go`, 0049): borrowing structs with
  several lifetime parameters are tracked per position.
* **Nil-able references** (`nilable.go`, 0058 decision 3): a must-analysis
  that every use of a `ref[T, nil]`/`mut[T, nil]` is dominated by a
  nil test.
* **Registries** (`registry.go`, 0059 decision 4): whole program, rules W
  (registration functions unreachable after `main` starts) and R (no
  read reachable from package initialization).

Other ownership rules live where the information is:

| Rule | Where |
|---|---|
| Send/Sync for `go`, channels, `arc`, mutexes (0010, 0011, 0012, 0051) | `internal/types` (`conc.go`, `sync.go`) |
| Package-level variables read-only after initialization, never borrowing (0013); set-once globals (0055); `//gbc:registry` form, rule F (0059); mutex-guarded globals and interface values in them (0074 decisions 1-3); replaceable hooks as `mutex[T]` globals (0074 decision 4) | `internal/types` (`pkg.go`, `registry.go`); the translator infers registries (`registries.go`) and hooks (`hooks.go`) |
| `//gbc:shared arc` handle types (0076 decisions 2, 8): no exported field, shared receivers, changed fields mutex-guarded | `internal/translate` (`sharedarc.go`, also `gbc vet`); writes through the `arc` are rejected by the checker |
| Once-guarded fields (0072 decision 1b) | `internal/translate` (`oncefields.go`) rewrites them into a `once[G]` cell; the checker checks the result |
| Checked mutex locking `LockChecked` (0042) | `internal/types` |

## Determinism

Diagnostics are sorted by position (`diag.List.Sorted`); IR IDs follow
source order; C names are a deterministic mangling of each entity's
package path and name (for instances, also the type arguments;
`internal/types/mangle.go`, 0041 decision 3), and the helpers of
composite types are named by a hash of the type (`gbc_drop_x<16 hex>`),
so output is stable across runs and a name does not depend on the rest
of the program.

## Analysis state

All analysis state is per function (`borrow.funcChecker`) or per
compilation (`types.checker`, `ir.builder`, `codegen.gen`,
`translate.translator`). Package-level variables are limited to
read-only tables (regexps, the universe scope built in `init`), caches
of process-wide facts guarded by `sync.Once` or a mutex (the embedded
standard library's signatures and summaries in `internal/translate`, the
C compiler's identity in `internal/driver/cache.go`, the tool ID in
`internal/gosrc`), and test or measurement knobs (`codegen.UnitSplitBytes`,
lowered by tests; `codegen.StackCheckProto`, read from
`GBC_STACKCHECK_PROTO` at start-up for M62's measurements;
`driver.testStd`).

## Error containment

`driver.compilePackages` (through `checkPackages`) converts compiler
panics into `internal` diagnostics, and phases after the first failing
phase do not run. `FuzzCompile` and `TestMutations`
(`internal/driver/fuzz_test.go`) assert that malformed input never
yields an `internal` diagnostic.

## Borrow checker details

* **Move paths** are a place's prefix through struct/tuple fields and box
  derefs. The init analysis tracks a "maybe uninitialized" bit per move
  path; using a path requires all ancestors (and, for whole-value uses,
  all descendants) to be initialized.
* **Loans** are created by each `Ref` statement. A forward dataflow
  computes, per reference-typed local, the set of loans it may hold
  (`r = &x` holds `{L}`; reborrows `&*p` also inherit `p`'s loans; a call
  result holds the loans of the arguments whose parameter types share a
  lifetime with the result, all borrowing arguments when the result
  elides it; 0008).
* **Liveness** is a backward dataflow over locals.
* **Conflicts**: at each access, the relevant loans are those held by
  locals that are live after the statement — plus, for operand accesses,
  locals used by the same statement (operands are evaluated
  simultaneously; the destination write happens afterwards). A loan
  conflicts if places overlap and the access kind is incompatible (shared
  loans allow reads only; exclusive loans allow nothing). Writes or
  destruction of a reference local do not invalidate data reborrowed
  through it.
* **Kill rule**: overwriting a reference local `d` kills every loan whose
  place goes through `*d` (holders of such loans also inherited `d`'s own
  loans, which keep protecting the original data); this admits
  `m = mut(m[i:])` and similar cursor updates.
* **Return check**: each parameter starts with origin pseudo-loans, one
  per named or elided lifetime; a returned value may hold only the
  origins of the lifetimes its type names, and a value stored behind a
  reference parameter only those of that position (0008, 0049).
