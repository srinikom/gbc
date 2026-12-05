---
id: M54-program-header-split
title: Per-package headers only
status: done
approved: 2026-12-05
shipped: 2026-12-05
priority: 12
summary: Units include only their package's headers and the headers of what they name (no program-wide gbc/program.h), so an exported-type change recompiles importers only, and cold builds recover M51's regression
---

# M54: Per-package headers only

Queued 2026-12-03 at M51's close-out from its T10 plan change request
(human). Planned 2026-12-05 under the human's delegation. No new
user-visible semantics: the design is an amendment to
[0041](../../docs/design/0041-c-package-tree.md), "Amendment
(2026-12-05, delegated): no program header".


## Retrospective
Closed 2026-12-05 (close-out under the human's delegation of 2026-12-05).
- **Shipped:** baselines (T1); no program-wide header, units carry the declarations they name (T2); helpers nothing names dropped (T3); measurements and docs (T4).
- **Results:** an exported-type edit recompiles only the package, its importers and theirs (TestUnitIncludes, TestIncrementalAPI); quiet-machine medians of 5 (docs/performance.md): module cold 5.83 s (c2ed868) / 6.89 (M51) / 6.51 (M54); warm 4.40 / 1.38 / 0.92; API edit 5.78 / 7.10 / 4.79. Full test suite green at 9f556bc and on every later merge.
- **Not met:** cold builds no slower than c2ed868 — gap +12% recorded with its cause (gbc's own CPU, 160 vs 58 compiler calls), as the acceptance allows. Later milestones added +21% cold on the module (7.89 s at 02118ea).
- **Follow-ups:** profile gbc's own build time and the per-unit compiler cost; investigate cold-build growth from the larger runtime/stdlib after M54.
- Commits: `git log --grep '^M54-program-header-split'`.

## Background
After M51 every C unit still includes `gbc/program.h`, which holds
closure environments and spawn records, shared helpers, instance
prototypes and forward typedefs of composite types, and includes every
package header. So changing an exported type recompiles every user
unit, not only importers as 0041 decision 5 says. M51 T13 also measured
cold builds slower than before M51: a 50-package module +22% (5.54 →
6.76 s) and a program with 3,002 instances +27% (33.5 → 42.6 s), because
helpers once static per unit and compiled only where used are now
compiled once each whether used or not (docs/performance.md, "C package
tree builds").

## Goal
A unit includes the runtime header, its package's `pkg_impl.h` (or
`pkg.h`), which includes its imports' `pkg.h`, and only the headers of
other packages whose declarations it names (generic instances over
another package's types). `gbc/program.h` is gone. `TestIncrementalAPI`
shows an exported-type change recompiles the package and its importers
only. Cold builds of the 50-package module are no slower than before
M51.

## Decided (2026-12-05, delegated)
- **Closure environments, spawn records, shared static helpers, instance
  prototypes, static function prototypes, forward typedefs and
  definitions of composite types**: not in any header. Each unit
  carries, after its includes, the subset of these declarations it
  names, transitively: a name closure over the declarations in program
  order, which is a valid C order, so any closed subset is too. Their
  names are hashes or package-qualified since M51 T2–T6, so a unit's
  text changes only when what it uses changes. Rejected: per-instance
  headers under `gbc/instances/` (thousands of small files and includes
  for the instance program, no gain over inline declarations, which the
  cache key covers anyway); the creating package's `pkg_impl.h` (an
  environment or spawn record is used by one unit; in a header it would
  recompile the package's other files when it changes).
- **Instance prototypes**: a unit learns which instances it needs from
  the names in its own C text (the generator already scans identifiers
  for linkage, `idents`); no header per instance or per package.
- **Composite types used across packages** (`[]a.T` used by b and c): no
  owner. The definition is named by a hash of the type and guarded
  (`GBC_DEF_`), so each unit or header that needs it carries a copy; a
  named type it holds by value makes the unit include that type's
  header.
- **Names of another package**: a unit that names a declaration of a
  package other than its own (a generic function instance lives in the
  generic's package but names the caller's types; the main unit's type
  descriptors name every dynamic type's helpers) includes the header
  declaring it: the owner's public header, or its private header when
  the declaration is private.
- **Unused instance helpers**: dropped at generation time when no unit,
  owned helper, descriptor or kept instance helper names them (a
  reachability pass over names whose roots are the program's units).
  The result is a set; instance files are still emitted in sorted id
  order, so the tree stays deterministic. Owned helpers of named types
  too, if T3 measures unused ones.
- **Catching a missing declaration**: units are compiled with `-w`,
  which hides gcc 11's implicit-declaration warning, so a missing
  prototype would compile with the wrong type. A test compiles the
  units of fixture trees with `-fsyntax-only
  -Werror=implicit-function-declaration` and without `-w`.
- **Baseline**: the module part of `bench/buildtime.sh` with gbc at
  c2ed868 (pre-M51) and at 7a2a33f (main at planning time, M51 shipped),
  in one invocation so both see the same load; repeated with the M54
  build at T4.

## Design
0041 decision 5 is unchanged; the amendment records where the program
header's contents go (above) and the measurements. Program order of the
inline declarations: float→int conversions, forward typedefs,
composite definitions (guarded), closure environments, function
prototypes, helper struct typedefs, helper prototypes, instance helper
prototypes (sorted by id), shared static helpers. The one-file program
(`gbc emit-c`) is unchanged. `release.c` includes every unit in one
translation unit, so a declaration repeated in several units must be a
compatible redeclaration or guarded (static helper definitions and
environment structs get guards).

## Constraints
- Codegen only; no semantic change. Output byte-identical across runs
  and `GBC_JOBS` (sorted or program-order iteration only).
- `-release`, `build.ninja` and `compile_commands.json` keep working.
- `make sanitize RUN='TestRunFixtures|TestPkgRunFixtures'` per
  substantial change.

## Out of scope
Program-wide numbering of type descriptors (`gbc_type_dN`) and their
helpers (`gbc_tdrop_dN`): they keep their numbers, so a change of the
set of dynamic types renumbers them and changes the units naming them
(docs/limitations.md). Changing the 256 KB unit split or the instance
batching.

## Acceptance (milestone)
- No unit includes `gbc/program.h` and the tree has no such file; a
  unit's includes are the runtime header, its own package's header and
  the headers declaring names it uses (`TestUnitIncludes`).
- `TestIncrementalAPI`: an exported-type change in `a` recompiles `a`'s
  units, `b.c` and `main.c`, and not `c.c` (checked, not logged).
- 50-package module cold build no slower than before M51 (c2ed868) in
  the same `bench/buildtime.sh` run, medians of 3; baselines and result
  in docs/performance.md.
- Affected package tests and `make sanitize RUN='TestRunFixtures|TestPkgRunFixtures'`
  green; full `make check` by the coordinator on merge.
- 0041 amendment with the measurements; docs/limitations.md updated.

## Tasks
[M54-program-header-split.tasks.yaml](M54-program-header-split.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | Baselines: module timings of `bench/buildtime.sh` on c2ed868 and 7a2a33f, recorded in docs/performance.md | — |
| T2 | No program header: each unit carries the declarations it names and includes only its package's header and the headers declaring names it uses; implicit-declaration test; `TestUnitIncludes`; `TestIncrementalAPI` checks `c.c` | T1 |
| T3 | Drop unreferenced instance (and owned) helpers at generation time, deterministically; test | T2 |
| T4 | Measurements after T2–T3 against the baselines (module, bench programs, instance program); 0041 amendment, performance and limitations docs | T3 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
