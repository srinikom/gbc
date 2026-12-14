---
id: M61-translator-corpus-gaps
title: Translator gaps found by the ecosystem corpus
status: done
approved: 2026-12-05
shipped: 2026-12-05
approval: delegated by the human (2026-12-05)
priority: 2
summary: The translator accepts the ordinary Go that blocks most of the ecosystem corpus (not-addressable call and slice expressions, printing interface values, package variables written after init, pointer fields compared with nil, errors.As forms, string/byte conversions, WaitGroup patterns, error globals re-exporting another sentinel), each class measured by the corpus manifest
---

# M61: Translator gaps found by the ecosystem corpus

Queued 2026-12-05 (planning session, human). Revisited 2026-12-05 (planning session, human): the queue was re-read for the Go-source approach (Go plus `//gbc:` directives, gbc-tagged GBC twins as the escape hatch, the standard library written in Go under `stdlib/gosrc` and lowered by `stdlib/lower`, M53) and reordered by the ecosystem corpus (`docs/ecosystem.md`).
Planned and approved 2026-12-05 under the human's delegation (design
0043, tasks below).


## Retrospective
Closed 2026-12-05 (close-out under the human's delegation of 2026-12-05).
- **Shipped:** T1 temporaries in conditions/loops/package initializers; T2 implicit interface boxing (printiface removed); T3 init-only package variables become initializers; T4 never-nil pointer comparisons fold; T5 errors.As forms; T6 rune/string conversions and borrowed conversions; T7 WaitGroup shapes become wg.Go with exact Add checks; T8 sentinel re-exports (was M45); T9 corpus re-run. Design 0043.
- **Results:** not-addressable 43→0, fmt-interface 121→0, errors-as 7→0, string-bytes 58→0, nil-reference 91→15, waitgroup 18→6, global-mutation 35→30; corpus ok 1→3 plus one needs-hints (with M41). Full test suite green on the merge at edeeb37.
- **Surprises:** the merge needed a rebase by the implementing agent (generate.go ordering: M57's lend conversion must run before T2's interface-argument return).
- **Open, for the human (soundness):** package variables written after initialization; WaitGroups shared through a struct or pointer (both still rejected). **Decided under delegation:** a pointer receiver compared with nil stays rejected (folding would change Go's nil-receiver behaviour; a nil-able receiver form would need its own design).
- **Follow-ups:** value-receiver `String` on non-Copy types ignored in some printing paths (pre-existing, in limitations); nil-able pointer parameters; new corpus messages (owned interface from a reference, borrowed func parameters passed to slices.SortFunc, sync.Once).
- Commits: `git log --grep '^M61/'`.

## Background
M50's corpus (`docs/ecosystem.md`, "Translator rejections") shows that
after missing standard-library packages and `reflect`, the largest
blockers are translator rejections of ordinary Go, not ownership
conflicts a directive resolves:

| Class | Packages | Errors | What it is |
|---|---|---|---|
| `not-addressable` | 21 | 43 | a call or slice expression that must be borrowed (fix: a temporary) |
| `fmt-interface` | 17 | 121 | printing interface values |
| `global-mutation` | 12 | 35 | package variables written after init |
| `nil-reference` | 8 | 90 | pointer fields compared with nil, which GBC references cannot be |
| `errors-as` | 7 | 7 | `errors.As` outside the translated forms |
| `string-bytes` | 6 | 51 | string/`[]byte` conversions |
| `waitgroup` | 6 | 18 | WaitGroup patterns other than the scoped forms ("GBC WaitGroups only run goroutines ...") |

M45 (error globals initialised from another sentinel, `var ErrX =
pkg.ErrY`, accepted only in the standard library since M40 T2) is
folded in here (human, 2026-12-05).

Re-read site by site on 2026-12-05 (`GBC_ECOSYSTEM_DIAGS=1`):
`not-addressable` sites are all in `&&`/`||` operands, `else if`
conditions, conditions after an init statement, `for` conditions and
package-level initializers; `fmt-interface` is mostly `%+v`/`%#v`/`%s`
and `[]any` forwarding (logging wrappers); `global-mutation` is
several variables written by one `init` (semver, yaml) or writes in
ordinary functions and tests; `nil-reference` is borrowed receivers and
borrowing fields compared with nil; `string-bytes` is `[]rune(s)` and
`string(runes)`, which GBC lacks; `waitgroup` is `Add(1)`/`Add(len(xs))`
with a non-deferred `Done`, plus WaitGroups in structs (`errgroup`,
`singleflight`). No corpus package re-exports a sentinel.

## Goal
Each class above is translated (or, where GBC cannot match Go, rejected
with a directive or a precise reason), with run and fail fixtures, and
the corpus manifest moves the packages it blocked to their next
blocker.

## Design
[0043-translator-corpus-gaps](../../docs/design/0043-translator-corpus-gaps.md)
(`Status: accepted`, delegated). One decision per class:
1. temporaries in conditions, loops and initializers;
2. implicit boxing of every type, with interface values remembering that
   Go stored a value (fmt and `%T` like Go; amends 0019);
3. variables written only by one `init` become one combined initializer;
4. nil comparisons of never-nil references fold to constants;
5. negated and `&&`-chained `errors.As` shapes;
6. `[]rune`/`string` conversions and conversions through borrows;
7. `Add(1)`/`Add(n)`-before-a-loop with a final or deferred `Done` become
   `wg.Go`;
8. sentinel re-exports in user packages (amends 0014, 0028).

## Decided (2026-12-05, delegated)
- **Which classes need a design decision.** All eight are recorded in
  0043. `not-addressable`, `errors-as`, `string-bytes` and the sentinel
  re-export are mechanical (sound by construction: the output is checked
  GBC). `fmt-interface` changes GBC semantics (implicit boxing of
  composites) and is decided in 0043. `global-mutation`, `nil-reference`
  and `waitgroup` are translated only where Go's semantics can be matched
  soundly; the rest (writes after init, nil-able borrows, shared
  WaitGroups) stays rejected, and the options that would accept them are
  soundness decisions recorded in progress for the human.
- **M45: allowed initialisers.** Only sentinels: `errors.New`,
  `fmt.Errorf` per 0028, or another package-level sentinel (this
  package's or an imported one's). Not any `error` expression: its
  dynamic type is not known to be Sync (0013).
- **M45: initialisation order.** 0013's: the source is initialized
  first; cycles are 0013's initialization-cycle error; sentinel-ness is
  decided independently of declaration order.
- **M45: amendments.** 0014 "Re-exports" and 0028 decision 6 are amended
  in T8's commit.
- **Order.** The task order follows the corpus table (packages
  affected); each task's evidence records the corpus run after it
  (packages moved to their next blocker), and T9 rewrites the manifest.

## Constraints
- The translator never weakens GBC's checks; no borrow-checker rejection
  is weakened. Every new translation has a `testdata/translate/` program
  whose output equals `go run`, or a run fixture marked `// gocompat`
  with a golden equal to `go run`, and fail fixtures for the shapes that
  stay rejected (`testdata/translate/fail`, `testdata/fail`).
- Changes to codegen/runtime (T2, T6) need `make sanitize` on the
  affected fixtures.
- Deterministic output: temporaries and edits in source order.

## Out of scope
Nil-able references; accepting writes to globals after initialization;
WaitGroups shared through structs or pointers; `reflect`; missing
standard-library packages (M41, M42); `borrowing-struct` and
`owns-and-borrows` (directives, M55-M60).

## Acceptance (milestone)
- Each class's corpus sites translate or are rejected with a precise
  reason; the manifest (`ecosystem/manifest.txt`) and
  `docs/ecosystem.md` record the run after T8.
- Run and fail fixtures per class; `make check` (coordinator, on merge),
  `make sanitize` for T2 and T6 fixtures.
- 0043 `Status: implemented (M61)`; 0005, 0013, 0014, 0016, 0019, 0028,
  `docs/limitations.md`, `docs/testing.md` updated.

## Tasks
[M61-translator-corpus-gaps.tasks.yaml](M61-translator-corpus-gaps.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | `not-addressable`: temporaries in `&&`/`||` operands, `else if`, conditions after an init, `for` conditions/posts, package-level initializers (0043 decision 1) | — |
| T2 | `fmt-interface`: implicit boxing of every type, value descriptors, conversions keep them; translator stops boxing with `&` (decision 2) | — |
| T3 | `global-mutation`: one `init` writing several variables becomes one combined initializer (decision 3) | — |
| T4 | `nil-reference`: nil comparisons of never-nil references fold (decision 4) | — |
| T5 | `errors-as`: negated, `&&`-chained and initialized-target shapes (decision 5) | — |
| T6 | `string-bytes`: `[]rune`/`string` conversions, conversions through borrows (decision 6) | — |
| T7 | `waitgroup`: final/deferred `Done`, `Add(1)` and `Add(n)` before a loop become `wg.Go` (decision 7) | — |
| T8 | Sentinel re-exports in user packages (decision 8, was M45) | — |
| T9 | Corpus re-run: manifest, `docs/ecosystem.md` tables, docs | T1-T8 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
