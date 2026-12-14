---
id: M53-retire-gbc-syntax
title: Retire GBC syntax as an input language
status: done
approved: 2026-12-02
shipped: 2026-12-04
priority: 53
summary: Go plus //gbc: directives becomes the only user language; the standard library is converted to Go with directives where the directive set allows, GBC syntax remains only in gbc-tagged escape-hatch files, and the checker's own fixtures get a decided home (0040 review Q2)
---

# M53: Retire GBC syntax as an input language

Queued 2026-12-02 from the 0040 review: Go only, GBC syntax retired; the
standard library converted last, as its own milestone. Needs M47, M48 and
(for the evidence) M50.


## Retrospective
Closed 2026-12-04 (planning session, close-out at the human's request, branch `go-compatible-directives`).
- **Shipped:** the readiness report and proposals P1-P8 (T1); directives P1-P6 (T2; P4 named lifetimes moved to M55); the standard library converted to Go with directives where expressible, pre-lowered by `stdlib/lower` (T3: cmp, unicode, unicode/utf8, strconv, strings, slices, sort; T4: wave 2, os included; maps, context and bufio stay GBC by plan change); the stdlib decision record (T5); the checker's fixtures converted to Go plus directives, GBC-syntax rule tests moved to `testdata/gbcsyntax` (T6); the deprecation warning for untagged GBC syntax, an error with `-strict` (T7); every user-facing and design doc rewritten as Go plus directives (T8).
- **Results:** 756 fail annotations, run, sched and pkgs counts unchanged (fail files 100 to 118 by P7 splits, accepted by the human as meeting T6); 59 user-doc and 99 design-doc examples verified against gbc and go; make check green at 7f91bc3, sanitize and tsan green at f42c27a and ba96808.
- **Surprises:** verifying the docs found a silent miscompilation: escaping closures and goroutine literals copied captured variables Go shares. It is now rejected (f6decc6, 50453cc); a directive to share them is M56, and two corpus packages' tests hit the rejection. The fixture conversion relabelled categories to `translate` until the checker's category was kept as an unprinted cause (4917fc3). The T8 verification also produced the backlog fixed at review (maintenance, 2026-12-04: run arguments, variadic `go`, nil conversions, slice value receivers, `//gbc:move` that cannot move, unlocked guards, Go-input advice in Go words, `%T` spelling); the human confirmed the reworded Go-input messages and GBC syntax accepting nil conversions.
- **Follow-ups:** T7 step 2 (error by default) stays opt-in until the directive gaps close (human); the gaps are queued as M55 (two lifetimes), M56 (shared captures), M57 (consuming receivers, with `sort.Sort(byAge(people))`), M58 (borrowed function types), M59 (generic and map-entry borrows), M60 (deferred references and held guards). testdata/AGENTS.md updated for Go-syntax fixtures and the gbcsyntax tree.
- Commits: T1 881b7fe ... T7 step 2 7f91bc3 (58 commits `M53-retire-gbc-syntax/...`).

## Goal
After this milestone, `gbc` accepts Go source. A file in GBC syntax is
accepted only with `//go:build gbc` (and a Go twin), or as part of the
GBC standard library where conversion was not possible.

## Tasks
The tasks file `M53-retire-gbc-syntax.tasks.yaml` is authoritative; the table is the plan
as approved. Deps on other milestones are listed in task descriptions.
| ID | Task | Deps | Acceptance |
|---|---|---|---|
| T1 | **Readiness check.** List what M48 directives cannot yet express, from the stdlib and from the fixtures (148 run, 98 fail with 745 expected errors, ~30 sched/pkgs as of 2026-12-02). Each inexpressible construct becomes a proposed new directive (review: add directives until every fixture is expressible), planned before conversion. | M48 | report in Progress; directive proposals for the human |
| T2 | **New directives from T1** (decided: fixtures are converted to Go + directives, and anything inexpressible gets a directive rather than an escape hatch). One sub-task per approved directive, as in M48. | T1, human approval | each new directive has run and fail fixtures |
| T3 | **Standard library conversion, wave 1**: packages whose GBC source maps cleanly to Go + directives (proposal: `strings`, `strconv`, `unicode`, `cmp`, `slices`, `maps`, `sort`). Each converted package passes its differential tests and builds with Go. | T1 | per-package evidence; `go vet` on the converted sources |
| T4 | **Standard library conversion, wave 2**: `bufio`, `io`, `os`, `path`, `time`, `context`, `embed`, `syscall`. Functions that need GBC syntax move to `gbc`-tagged files with Go twins. | T3 | as T3 |
| T5 | **Runtime-facing packages** (`runtime`, `sync`, channels, externs): decide per package (likely stay GBC syntax as `gbc`-tagged internal files). | T4 | decision and inventory |
| T6 | **Convert the fixtures** to Go + directives: run, fail (every `// ERROR` line re-anchored to the Go line and directive), sched, pkgs. The 39 `// gocompat` fixtures switch from the GBC path to the Go path here (until now read as GBC, M47 review). | T2 | `make check` green; fixture counts unchanged; each fail fixture still produces the same diagnostics |
| T7 | **Deprecate, then reject untagged GBC syntax** (review: warning first). Step 1: a warning pointing to `//go:build gbc` or the replacing directive, silenced by `-gbc-syntax`. Step 2 (a later task or milestone, human's call): the warning becomes an error. | T3-T6 | fixtures for warning, silenced warning, and (step 2) error |
| T8 | **Docs rewrite.** README, gbc_vs_go.md, gbc_vs_rust.md, 0001 and the design docs' examples shown as Go + directives; GBC syntax documented only as the escape-hatch dialect. | T7 | docs |

## Decided in review (2026-12-02)
Fixtures are converted to Go + directives; inexpressible cases get new
directives (T1, T2). Untagged GBC syntax: warning first, error later (T7).

## Open questions
- When step 2 of T7 (error) happens.
- Does M36's idea (GBC syntax → Go) help T3/T4 as a conversion tool?
  M36 is dropped, but its mapping table (plans/dropped/M36) is a
  starting point.

## Approval
Approved 2026-12-02 by the human (planning session, review of the Go
source mode track). Design: 0040 (review Q2). Work order on this branch (human, 2026-12-02): M47, M51, M48, M49, M50, M52, M53; M40-M42 stay with main.

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-04 | T2 covers the approved proposals P1-P6 (its evidence lists each with its commit and fixtures; recorded there rather than as separate tasks); P7 and P8 change how T6 converts fixtures; T6's diagnostics acceptance becomes "the same errors at the same lines; wording may be go/types' for Go's own errors" (P8). | human |
| 2026-12-04 | P4 named lifetimes leave M53: the borrow checker tracks a struct's lifetimes together (0008 "per-field precision"), so the directive cannot give independent lifetimes. Fixtures needing them stay gbc-tagged (as P7). The checker change and the directives are queued as M55-per-field-lifetimes, with the translator draft. | human |
| 2026-12-04 | T3: `maps` stays GBC (its iterators lend `ref[V]`; `copyable` variants). | human |
| 2026-12-04 | T4: `context` and `bufio` stay GBC (`Context` is a `cloneable` interface whose `Value` returns `ref[any]`; bufio's types borrow an `io.Reader`/`io.Writer`, which `//gbc:borrows` does not cover). | human |
