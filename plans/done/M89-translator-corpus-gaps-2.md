---
id: M89-translator-corpus-gaps-2
title: Translator corpus gaps, round 2
status: done
approved: 2026-12-05
shipped: 2026-12-05
approval: delegated by the human (2026-12-05)
priority: 60
summary: Classify the corpus's remaining translator rejections on current main and fix the largest classes Go code needs (named function types, struct and array equality) plus seven bugs found by other agents (checker crash, constant order, shifts, comma-ok assertions on borrowed interfaces, a //gbc:clone ignored, a false global write)
---

# M89: Translator corpus gaps, round 2

Queued 2026-12-05 as part of Wave 2 of the sequence the human approved
(goal "implement Wave 1, 2 and 3"). Planned and approved 2026-12-05
under the human's delegation (design 0063, tasks below), after M63,
M64, M65, M68, M86, M87, M88 and M90 merged (main 25f0f78).


## Retrospective
Closed 2026-12-05 (close-out under the human's delegation).
- **Shipped (0063):** corpus baseline classified with new report kinds (T1); constants in dependency order and the oklog/ulid checker crash (T2); untyped constants in non-constant shifts typed from context (T3); comma-ok assertions on a borrowed interface bind a borrow (T4); `//gbc:clone` on a mutex-guarded field return (T5); calls through function values read from package-level containers are reads (T6); named function types as owning closure types (T7); == and != on comparable structs and arrays (T8); corpus re-run (T9).
- **Results:** corpus error lines 2363 -> 2064; named-function-type errors 65 -> 1; struct == 59 -> 0; all seven bugs other plans found are fixed. No package became ok: the unblocked packages stop next at methods on named function types (34 errors in 5 packages).
- **Surprises:** T8 edited a lowered stdlib file but not its source (TestLoweredCurrent failed in the merge check; fixed in 77dbe52).
- **Follow-ups:** methods on named function types; calling an owning closure stored in a map; named-function-type parameters passed on in loops (moved); F callbacks capturing borrows; `//gbc:clone` on two moves in one statement.
- Commits: `git log --grep '^M89'`.

## Goal
Most blocked corpus packages are blocked by general translator
rejections, not missing standard-library packages. Repeat M61's method:
re-run the corpus with diagnostics on current main, classify every
error, fix the largest classes GBC can express (each fix re-verified
by the checkers), fix the bugs other agents found, re-run the corpus
and record the moves.

## Baseline (2026-12-05, main 25f0f78)
`GBC_ECOSYSTEM=1 GBC_ECOSYSTEM_DIAGS=1 go test ./internal/gosrc -run
'TestEcosystem$' -v`: every error line of every package and of its
tests, deduplicated by file position (one error reported by several
packages of a module counts once), classified by message. Package code
(non-test files, including module dependencies) has 818 distinct
errors; test files 356 (without `samber/lo`'s tests, which `go test`
cannot build either).

| Class | Package code (errors / packages) | Tests | What it is | M89 |
|---|---|---|---|---|
| borrowing-struct | 218 / 10 | 68 / 6 | 80 passed or returned, 71 used as a type, 25 in an interface, 17 in a slice, 11 owns-and-borrows, 11 field of another struct; types: `modfile.Line`/`LineBlock`/`Comments` (77, one sub-slice stored in `Token`), `blackfriday.Node` (63, linked nodes), `btree.BTreeG` (25, shared copy-on-write pointer), `toml` `field`/`parser` (18), `yaml.v3` (8), `x/text` (6) | out: a `//gbc:clone` hint, M74, `-rc` |
| reflect-setter | 152 / 8 | 11 / 3 | build-then-store, navigated constructors, setter helpers (0057) | out: ownership design |
| other (one or two each) | 71 / 21 | 44 / 14 | read below | — |
| **named-func-type** | 59 / 7 (+7 in "other") | 7 / 2 | `type F func(...)`: the type definition, `&func` literals as `F`, `F` compared with or set to `nil`, zero values, named functions as `F` | T7 |
| view-vs-slice | 33 / 9 | 1 / 1 | a sub-slice (`view`) stored where Go keeps a slice | out: aliasing |
| missing-stdlib | 33 / 12 | 17 / 7 | `math/big`, `net/http` extras, `fmt.Sscanf`, ... | M70-M85 |
| unsafe / reflect API | 29 / 11 | 87 / 13 | `reflect.DeepEqual` in test helpers, `unsafe` | out |
| receiver-return | 22 / 3 | 0 | `return r` of a pointer receiver (`mux.Route` builders); a `//gbc:result borrows(r)` hint | out: hint |
| box-tree-pointer, append-copy | 21 / 2, 21 / 8 | 0 | `*node` children kept as boxes; appends that copy | out |
| mutex-shape | 20 / 4 | 3 / 1 | Unlock without Lock in the same block (`uuid`) | out |
| iface-mode-mismatch | 18 / 5 | 4 / 1 | a mutating implementation of a shared library interface (`Transformer`, `Renderer`) | out: design |
| owned-iface-from-ref | 17 / 6 | 4 / 3 | a borrowed value converted to an owned interface | out |
| global-mutation | 17 / 7 | 23 / 11 | writes after init (0055 keeps them); `semver`'s `constraintOps` (a false write) | T6 (bug) |
| **assert-borrowed-any** | 15 / 1 | 0 | comma-ok assertions on a borrowed `any` (`toml/internal/tag`) | T4 |
| nil-reference, ref-to-ref | 13 / 4, 12 / 3 | 4 / 3 | | (T4 covers ref-to-ref of assertions) |
| **struct-array-equality** | 11 / 3 | 19 / 3 | `==` on `tlog.Hash` (`[32]byte`), `tlog.Tree`, `module.Version` | T8 |
| non-copyable-copy, owning-capture, func-value-modes, testmain, sync.Once/Map | 9, 7, 7, 6, 5 | 8, 9, 6, 0, 0 | | out |
| **const-shift** | 2 / 1 | 0 | `1 << k` typed `int` (`tlog`) | T3 |
| waitgroup (tests) | 0 | 41 / 2 | cascades of `errgroup`'s own errors | — |
| crash | 1 (`ulid/cmd/ulid`) | 0 | checker nil dereference on `ErrorCode(iota)` | T2 |

Read site by site: `named-func-type` and `struct-array-equality` are
ordinary Go with a sound GBC form (0063 decisions 6, 7); the larger
`borrowing-struct` and `reflect-setter` classes need ownership designs
or directives, not translator rules (0063 "Unresolved questions").

## Design
[0063-translator-corpus-gaps-2](../../docs/design/0063-translator-corpus-gaps-2.md)
(`Status: accepted`, delegated). Decisions:
1. constants in any order; conversions to a defined type in a constant
   (the crash);
2. untyped constants in non-constant shifts take the context's type;
3. comma-ok assertions on a borrowed interface (the result is a
   borrowed variable, dereferenced where used as a value);
4. `//gbc:clone` on a return of a guarded field;
5. calling a function value read from a package-level container is a
   read;
6. struct and array equality (the map-key set);
7. named function types are owning closure types (`type F *func(...)`).

## Decided (2026-12-05, delegated)
- **Which classes.** From the baseline: named function types (T7) and
  struct/array equality (T8) are the largest classes that are ordinary
  Go with a sound GBC form; the expected ones were read and left out:
  remaining borrowing-struct shapes are one owns-and-borrows field per
  type (a `//gbc:clone` hint already suggested), linked nodes (M74) and
  shared pointers (`-rc`); "pointers into a value outliving a borrow"
  is receiver returns (a `//gbc:result borrows` hint) and views stored
  as slices (aliasing, which GBC cannot express without a clone);
  mutating `Read`/`Write`-style implementations of shared library
  interfaces need per-implementation interface modes (a design);
  reflect build-then-store needs an ownership design (0057). All are in
  0063 "Unresolved questions".
- **Overlap with M64, M86, M87.** Measured: their classes are in the
  baseline (reflect-setter, global-mutation, nil-reference).
- **Bugs.** Each of the seven known bugs gets a regression fixture; the
  checker crash is fixed in the checker, not caught by the translator.
- **Function-typed globals** (`semver`'s `constraintOps`) stay rejected
  by 0013: T6 removes only the false write; accepting them is an open
  question (0063).

## Constraints
- Never weaken a rejection. Every new translation has a run fixture
  (`// gocompat`, golden equal to `go run`) or a `testdata/translate/`
  program, and fail fixtures for the shapes that stay rejected.
- Checker and codegen changes (T2, T3, T7, T8) need `make sanitize` on
  their run fixtures.
- Deterministic output: edits in source order.

## Out of scope
Borrowing structs, reflect setters, mutating library-interface
implementations, receiver returns, function-typed package-level
variables, methods on named function types (0063 "Unresolved
questions"); missing standard-library packages (M70-M85).

## Acceptance (milestone)
- T1's classification in this plan and `docs/ecosystem.md`; T7 and T8's
  classes translate (or are rejected with a precise reason) with run
  and fail fixtures; the seven bugs have regression fixtures.
- Corpus re-run (T9): manifest rewritten, `docs/ecosystem.md` "M89
  re-run" with before/after per class; `docs/limitations.md`,
  `docs/testing.md` updated; 0063 `Status: implemented`.
- `make check` (coordinator, on merge); `make sanitize` for the
  checker/codegen tasks' fixtures.

## Tasks
[M89-translator-corpus-gaps-2.tasks.yaml](M89-translator-corpus-gaps-2.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | Baseline classification recorded; TestEcosystem report kinds for the new classes | — |
| T2 | Constants in any order; conversion to a defined type in a constant (checker crash) (decision 1) | — |
| T3 | Untyped constants in non-constant shifts (decision 2) | — |
| T4 | Comma-ok assertions on a borrowed interface (decision 3) | — |
| T5 | `//gbc:clone` on a return of a guarded field (decision 4) | — |
| T6 | Function value read from a package-level container is a read (decision 5) | — |
| T7 | Named function types as owning closure types (decision 7) | — |
| T8 | Struct and array equality (decision 6) | — |
| T9 | Corpus re-run: manifest, `docs/ecosystem.md` "M89 re-run", docs | T1-T8 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-05 | 0063 decision 3 refined during T4: a Copy result of an assertion on a borrowed interface is read through the borrow (dereferenced), not copied; changing it stays rejected (T4's description says "an owned copy") | delegated (human, 2026-12-05) |
