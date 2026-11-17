# 0002 — Compiler architecture and phase invariants

```
source (.go) ──frontend──▶ go/ast ──types──▶ Info ──ir──▶ CFG IR ──borrow──▶ (diagnostics)
                                                              └──codegen──▶ C ──cc──▶ executable
```

| Phase | Package | Input | Output / invariant |
|---|---|---|---|
| Parse | `internal/frontend` | bytes | `*ast.File` with exact spans (standard `go/parser`); syntax errors become `syntax` diagnostics. |
| Check | `internal/types` | AST | `types.Info`: every visited expression has a concrete type and mode; every identifier is resolved; every unsupported construct produced an `unsupported` diagnostic. Ownership properties (`IsCopy`, `NeedsDrop`, `Zeroable`, `Cloneable`) are defined on `types.Type`. References never appear inside aggregates other than borrowing structs (since M10, 0008). |
| Lower | `internal/ir` | Info (error-free) | CFG of basic blocks. Every access is a `Place` (local + field/deref/index projections) with an operand kind (`copy`, `move`, `read`, `const`). Borrows are explicit `Ref` rvalues, and views explicit `SliceRef` rvalues whose loan covers the whole source place (auto-borrows, `mut→ref`/`mutview→view` coercions and mut/mutview reborrows materialized). A view `v` is dereferenced as `*v`, typed as a slice of its element type. Function literals are lifted to separate IR functions whose leading parameters are `ref[T]`/`mut[T]` captures (uses become `*capture`); `MakeClosure` creates the value (borrowing: one loan per captured place; owning: moves into the environment), `CallValue` calls one (an exclusive use of the callee), `FnBorrow` reborrows one. Every scope exit (block end, `break`, `continue`, `return`) carries explicit `Drop`/`StorageDead`. Deferred calls are lowered to flag-guarded calls at each exit (in functions with a `defer` inside a loop, to a run-time defer list drained at each exit; 0022). Local/block IDs are dense and deterministic. |
| Borrow check | `internal/borrow` | IR | Diagnostics only. Four analyses (see 0001): init/move dataflow over move paths; mutability through shared refs; NLL loans (liveness × loan flow) with place-overlap conflicts; returned-reference provenance. |
| Codegen | `internal/codegen` | checked IR | C translation units (0027): the runtime's definitions in three parts (`rt`, `rt#2`, `rt#3`), the C standard-library externs (`std`), and one unit per package (split by function above 256 KB), each including a shared header (runtime declarations, types, prototypes, helpers: per-type drop/clone/format/push). Also the whole program as one file (`emit-c`, `-release`) with the runtime's definitions `static`. Moves zero their source; drop functions are idempotent on zero values and zero their target. |
| Build | `internal/driver` | C units | Each unit compiled with `cc -std=gnu11 -fwrapv -O2 … -c`, up to `GBC_JOBS` at once; runtime and stdlib objects come from the object cache (`GBC_CACHE`) when their source, compiler and flags match; linked with `-Wl,--gc-sections … -lm`. `-release`: the one file in one command. Optional `-DGBC_LEAKCHECK`, `-fsanitize=address,undefined`, `-fsanitize=thread`. |

## Determinism

Diagnostics are sorted by position; IR IDs follow source order; type and
helper names in C are assigned in first-use order of a deterministic
traversal, so output is stable across runs.

## Analysis state

All analysis state is per function (`borrow.funcChecker`) or per compilation
(`types.checker`, `codegen.gen`); there is no global mutable state.

## Error containment

`driver.compilePackages` converts compiler panics into `internal` diagnostics,
and phases after the first failing phase do not run. `FuzzCompile` and
`TestMutations` assert that malformed input never yields an `internal`
diagnostic.

## Borrow checker details

* **Move paths** are a place's prefix through struct/tuple fields and box
  derefs. The init analysis tracks a "maybe uninitialized" bit per move path;
  using a path requires all ancestors (and, for whole-value uses, all
  descendants) to be initialized.
* **Loans** are created by each `Ref` statement. A forward dataflow computes,
  per reference-typed local, the set of loans it may hold (`r = &x` holds
  `{L}`; reborrows `&*p` also inherit `p`'s loans; call results inherit the
  loans of all reference arguments).
* **Liveness** is a backward dataflow over locals.
* **Conflicts**: at each access, the relevant loans are those held by locals
  that are live after the statement — plus, for operand accesses, locals used
  by the same statement (operands are evaluated simultaneously; the
  destination write happens afterwards). A loan conflicts if places overlap
  and the access kind is incompatible (shared loans allow reads only;
  exclusive loans allow nothing). Writes/destruction of a reference local do
  not invalidate data reborrowed through it.
* **Kill rule**: overwriting a reference local `d` kills every loan whose
  place goes through `*d` (holders of such loans also inherited `d`'s own
  loans, which keep protecting the original data); this admits
  `m = mut(m[i:])` and similar cursor updates.
* **Return check**: a returned reference may only hold loans whose place
  starts with a deref of a reference parameter.
