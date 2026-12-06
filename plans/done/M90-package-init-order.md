---
id: M90-package-init-order
title: Goroutines started during initialization; init-only registries
status: done
approved: 2026-12-05
shipped: 2026-12-05
approval: delegated by the human (2026-12-05)
priority: 60
summary: Hold goroutines started during package initialization until main starts (closes a soundness hole found in M86), then allow //gbc:registry globals written only during initialization (crypto.RegisterHash, image.RegisterFormat, sql.Register)
---

# M90: Goroutines started during initialization; init-only registries

Queued 2026-12-05 in Wave 2. **Decided by the human (2026-12-05):**
1. A goroutine started during package initialization can race with the
   initializers that run after it (M86 reproduced it under TSAN; Go
   input that does it is rejected since M86 T3, hand-written GBC is
   still accepted). Fix: **hold until main** — the runtime queues such
   goroutines and starts them when `main` begins.
2. Registries filled by other packages' `init` (`crypto.RegisterHash`,
   `image.RegisterFormat`, `database/sql.Register`, `gob.Register`):
   **init-only registration** — a `//gbc:registry` global may be written
   only during package initialization (any package, before `main`
   starts; sound once (1) holds) and read only after `main` starts.

Planned and approved 2026-12-05 under the human's delegation (design
[0059](../../docs/design/0059-package-init-order.md), tasks below).


## Retrospective
Closed 2026-12-05 (close-out under the human's delegation; the human chose hold-until-main and init-only registries).
- **Shipped (0059):** goroutines started during package initialization are queued and start when main starts, on both schedulers; init waiting on one fails with Go's deadlock message plus the rule (T1); an init starting goroutines may still become an initializer when they do not use its variables, simple go statements moved into a new init (T2); `//gbc:registry`: writes only by `r[k] = v` / `append` in the registry package's functions reachable only from initialization, reads only unreachable from initialization, whole-program reachability that rejects when unsure (T3); translator infers the directive for registration-shaped globals; pkgs/registry runs (T4); stdlib survey and docs (T5).
- **Results:** the M86 TSAN race reproduction is clean; RegisterHash/RegisterFormat/sql.Register shapes run equal to go run.
- **Surprises:** upstream crypto's `hashes` holds function values (not allowed in globals) and image.RegisterFormat uses atomic.Value + mutex, so neither stdlib registry is a plain registry yet.
- **Follow-ups:** registries of function values; the conservative reachability can reject correct programs.
- Commits: `git log --grep '^M90'`.

## Goal
Make package initialization single-threaded (goroutines it starts run
once `main` starts), so that no goroutine can race with a later
initializer; then use that guarantee to accept registries that other
packages' `init` functions fill, checked so that every write happens
before `main` starts and every read after.

## Design
[0059-package-init-order](../../docs/design/0059-package-init-order.md)
(`Status: accepted`, delegated). In short: the runtime holds goroutines
started before `main` and starts them, in order, just before `main`'s
first statement; an initialization waiting for one is reported by the
deadlock detector with a message naming the rule. The translator lets an
`init` that starts goroutines become an initializer. A `//gbc:registry`
map or slice global is written only by registration statements in its
package's registration functions, which a whole-program call-graph
analysis on the IR proves unreachable after `main` starts; every read
is proved unreachable from initialization.

## Decided (2026-12-05, delegated)
- **Init waiting for a held goroutine:** detected by the deadlock
  detector (held goroutines are not live) and reported as Go's deadlock
  fatal error plus a line naming the rule, exit status 2; waits the
  detector cannot see (sleep polling, network) hang (0059 decision 2).
- **Proving "read only after main starts":** an over-approximating
  whole-program call graph on the IR from every package's initialization
  (direct calls; interface calls by method name; function values and
  literals when a dynamic call is reached; `Drop`, `Error`, `String`
  always; every method once `reflect` is reached; `go` statements not
  followed). A read in any function in that set is rejected. Writes:
  registration functions must not be reachable from `main`, goroutines,
  methods, function values, literals or `Drop` (0059 decision 4).
- **Registration forms:** `r[k] = v`, `r = append(r, ...)`, plus
  `len(r)` and `_, ok := r[k]` in registration functions; nothing else,
  so no borrow of the registry survives a statement during
  initialization (rule F).
- **Translator:** infers a registry for an unexported, unguarded,
  non-once package-level map/slice whose writes are all rule F
  statements in package-level non-init functions of its package, and
  writes `//gbc:registry` into the GBC it compiles; `//gbc:registry` in
  Go source pins it. `pkgs/fail/registry` becomes a run fixture.
- **Scope of the hold:** every goroutine started before `main` (`go`,
  `wg.Go`, `time.AfterFunc` callbacks, runtime service goroutines), on
  both goroutine runtimes; held goroutines count for `NumGoroutine` and
  their `WaitGroup` from the `go` statement.
- **Library checks:** without `main` (`gbc check` of a library) only
  rule F is checked; W and R need the whole program.

## Constraints
Adversarial fixtures (a read from an initializer, a write after main
starts, a goroutine from init reading a later-initialized global, now
run; registration through a function value, a method, a goroutine, a
literal; a read through an interface call or function value during
initialization); `make tsan`; `make sanitize`; never weaken a rejection.
Runtime changes: `go test ./internal/driver -run TestSched`. Parallel
plans M64 (reflect) and M87 (translator/checker): keep translator
changes in new files where possible.

## Out of scope
`image.RegisterFormat`'s `atomic.Value` form and `gob.Register`'s
`sync.Map`; registries of function values (`crypto.RegisterHash`'s
`[]func() hash.Hash`: 0013 rejects function types in globals); a GBC
set-once cell (0055 decision 6); 0055 rule P (once functions still
start no goroutine).

## Acceptance (milestone)
- The M86 race (a goroutine started by an initializer reading a later
  initialized global) runs clean under `make tsan`, in GBC syntax and
  Go input; an `init` waiting for its own goroutine fails with the
  fatal error naming the rule.
- An `init` writing a variable and starting a goroutine translates and
  runs (gocompat).
- `pkgs/run/registry` (Go, several packages registering in `init`) runs
  and prints what `go run` prints; GBC-syntax registry run fixture; fail
  fixtures for a read during init, a write after main and every
  adversarial route of rules F, W and R.
- `make sanitize` / `make tsan` green on the new run fixtures;
  `go test ./internal/driver -run TestSched` green.
- Docs: 0059 implemented; 0013, 0055 amended; docs/directives.md
  (`//gbc:registry`), docs/limitations.md, docs/gbc_vs_go.md,
  docs/testing.md; stdlib survey (crypto, image) recorded.

## Tasks
[M90-package-init-order.tasks.yaml](M90-package-init-order.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | Runtime hold until main (both runtimes), deadlock message, codegen release call; fixtures (M86 race in GBC and Go, init waiting for its goroutine) | — |
| T2 | Translator: an `init` starting goroutines may become an initializer (0059 decision 3); fixtures | T1 |
| T3 | `//gbc:registry` in GBC: directive, rule F, registration lowering, whole-program rules W and R; run and fail fixtures | T1 |
| T4 | Translator registry inference (0059 decision 6); `pkgs/run/registry`; Go fail fixtures | T3 |
| T5 | Stdlib survey (crypto, image), docs (directives, limitations, gbc_vs_go, 0013, 0055, testing), tsan/sanitize sweep | T2, T4 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
