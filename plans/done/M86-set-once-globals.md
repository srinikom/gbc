---
id: M86-set-once-globals
title: Checked one-time initialization of package-level variables
status: done
approved: 2026-12-05
shipped: 2026-12-05
approval: delegated by the human (2026-12-05)
priority: 55
summary: Accept package-level variables written only during one-time initialization (init, sync.Once/OnceValue, main before the first go statement) and read only after it, like Rust's OnceLock; plain writes stay rejected
---

# M86: Checked one-time initialization of package-level variables

Queued 2026-12-05. **Decided by the human (2026-12-05):** package-level
variables written after initialization stay rejected, as in safe Rust
(design 0043 decision 3, option (a), progress/M61-translator-corpus-gaps.md);
and a checked one-time initialization, Rust's `OnceLock`, is queued.
Planned and approved 2026-12-05 under the human's delegation (design
[0055](../../docs/design/0055-set-once-globals.md), tasks below).


## Retrospective
Closed 2026-12-05 (close-out under the human's delegation; the human chose "reject plain writes + checked set-once").
- **Shipped (0055):** package-level variables initialized by a package-level `sync.Once` become initializers (T1); `sync.OnceFunc`/`OnceValue`/`OnceValues` at package level (T2); `init` writing globals directly or through helpers it calls, with no goroutines in `init` (T3); flag-bound globals (`flag.XxxVar(&v, ...)`) become flag handles (T4); corpus and stdlib re-measured (T5). Every other write stays rejected with a message naming the rule.
- **Results:** corpus distinct global-mutation errors 49 -> 43 (tomlv now blocked:reflect; yaml's tag maps, x/text norm's recompMap accepted); stdlib survey: html 3 -> 2, crc32/crc64/mime/crypto unchanged (side-effecting once functions, address of a once table, a test hook, cross-package registries).
- **Surprises:** a soundness hole that predates M86: goroutines started during package initialization race with later initializers (reproduced under TSAN). The human decided hold-until-main and init-only registries: queued as M90 (Wave 2).
- **Follow-ups:** a set-once cell for struct fields and writes in main before its first go; `ops[k](x)` on a package-level map of funcs counted as a write (false rejection, blocks Masterminds/semver); once functions with side effects; addresses of once-initialized tables.
- Merged at 98a0442; full check green after the Wave 1 fixes (f7f1791).
- Commits: `git log --grep '^M86'`.

## Goal
Go builds many package-level tables once: `hash/crc32`'s
`castagnoliTable` under a `sync.Once`, `x/text/unicode/norm`'s
`recompMap`, `html`'s entity map, `yaml.v3`'s tag maps filled by an
`init` through helpers, registries filled in `init`,
`flag.BoolVar(&global, ...)`. The translator accepts a write to a
package-level variable when it is provably part of one-time
initialization and every read provably comes after it; everything else
keeps the rejection, with a message naming the rule.

## Design
[0055-set-once-globals](../../docs/design/0055-set-once-globals.md)
(`Status: accepted`, delegated). In short: the translator rewrites the
accepted shapes, in the Go source before planning, into ordinary
initializers (GBC's read-only globals, 0013, unchanged); GBC's checkers
verify the result, so no new ownership rule or run-time mechanism is
added.

## Decided (2026-12-05, delegated)
- **Analysis precision.** Dominance is syntactic: an `o.Do(...)`
  statement earlier in a block enclosing the read (function literals
  created after it included; no `goto` in the function). Across
  functions: an unexported package-level function used only by direct
  calls, each dominated or itself in such a function (greatest fixed
  point). Calls through function values and interfaces are not
  followed: a read reached only that way is not proved. `main`'s
  prefix before its first `go` is not accepted (0055 decision 6), except
  flag-bound variables (decision 5), which need no prefix analysis.
- **Values.** A once-initialized global may hold owned heap data (maps,
  slices, boxes): after the rewrite it is an ordinary global, lent
  'static `ref`s by GBC's existing rules and destroyed at exit.
- **Interactions.** The once function may not read atomic globals,
  guarded globals (`//gbc:guards`, the mutex pattern) or flag handles
  (they change after initialization); a once-written variable is never
  an atomic or guarded one (it has no write outside the once function).
  An `init` that starts a goroutine never becomes an initializer; the
  general case (any goroutine started during initialization racing with
  later initializers) is a pre-existing hole recorded as a decision
  needed (soundness), not fixed here.
- **Mechanism.** Translator rewrite into initializers (0055 decision 1)
  rather than a new GBC set-once cell type; the cell (Rust's
  `OnceLock` proper, needed for lazy struct fields and `main`'s prefix)
  is deferred and listed for the human.
- **Targets.** Corpus: `x/text/unicode/norm` (`recompMap`), `yaml.v3`
  (`longTags`/`shortTags` via `longTag`), `toml/cmd/tomlv` (flag
  globals); stdlib survey of `hash/crc32`, `hash/crc64`, `mime`,
  `html`, `crypto` with the M67-M85 method (copy `go list -tags purego
  -f '{{.GoFiles}}'` files to a temp module, `gbc check .`).

## Constraints
Never weaken a rejection: anything the analysis cannot prove stays
rejected; adversarial fixtures for each race (a read before `Do`, a
write in a goroutine started from `init`, a second `Once`, a write after
`main`'s first `go`, calls through function values and interfaces, the
address of the variable escaping); `make tsan` and `make sanitize` on
the run fixtures. Keep to `internal/translate`, the translator's global
rules and docs (M88 and M65 run in parallel in types/codegen and the
runtime).

## Out of scope
A GBC set-once cell type (`once[T]`); `sync.Once` fields of structs;
writes in `main` before its first `go` other than flag-bound variables;
cross-package registries (decision needed, progress Blockers); the
goroutine-during-initialization hole (decision needed); returning a
pointer to a global from a getter (a separate translator gap).

## Acceptance (milestone)
- Run fixtures (gocompat, output equals `go run`): a crc32-like lazily
  built table, norm-like "caller calls `Do` first" helpers, `OnceValue`
  / `OnceValues` / `OnceFunc`, a registry filled in `init` through a
  helper, yaml-like helpers reading the variable during `init`,
  `flag.BoolVar(&global)`; leak check; `make sanitize` and `make tsan`
  (with goroutines reading the variables) green on them.
- Fail fixtures for every race route and rule of 0055 decision 7.
- Corpus re-run (global-mutation class) with `docs/ecosystem.md` and
  `ecosystem/manifest.txt` updated; stdlib survey recorded.
- 0055 `Status: implemented`; 0013, 0016, 0043 amended;
  docs/limitations.md, docs/testing.md updated.

## Tasks
[M86-set-once-globals.tasks.yaml](M86-set-once-globals.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | `sync.Once` rewrite (0055 decision 2): rules W, P, D, rewrite into initializers, diagnostics (decision 7); run and fail fixtures | — |
| T2 | `sync.OnceFunc`, `OnceValue`, `OnceValues` (decision 3); fixtures | T1 |
| T3 | `init` (decision 4): no `go` in an init that becomes an initializer, the one-variable form's conditions, helper twins (registry, yaml shape); fixtures | T1 |
| T4 | Flag-bound package-level variables as flag handles (decision 5); fixtures | — |
| T5 | Corpus re-run, stdlib survey, docs (0013, 0016, 0043, 0055 implemented, limitations, testing, ecosystem) | T1, T2, T3, T4 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
