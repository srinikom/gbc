---
id: M48-gbc-directives
title: gbc directives in Go source
status: done
approved: 2026-12-02
shipped: 2026-12-04
priority: 48
summary: //gbc: comment directives resolve what the translator cannot infer (share or copy, shared and weak pointers, destructors, pinned parameter modes); gbc translate -w inserts them into Go files, which still build with Go; gbc-tagged files with GBC syntax as an escape hatch with an API parity check (0040 decisions 3-7)
---

# M48: `//gbc:` directives in Go source

Queued 2026-12-02 on the `go-compatible-directives` branch. Design:
[0040](../../docs/design/0040-go-source-mode.md) decisions 3-7.


## Retrospective
Closed 2026-12-04 (planning session, close-out at the human's request, branch `go-compatible-directives`).
- **Shipped:** the `//gbc:` directive parser and validation (T1, T2), stale-directive warnings (`-strict`: errors, T3), directive suggestions in diagnostics (T4), the directives `param`/`recv`, `clone`, `take`, `shared`, `shared sync`, `weak`, `guards`, interface `mut`, `result borrows`, `borrows`, `closer` and `unsupported` (T5-T16), gbc-tagged twins with `gbc vet` API parity (T17, T18), `gbc translate` directive reports, `-w`, `-pin` and `-emit-gbc` (T19-T22), the Go-builds check over every directive fixture (T23), the Go by Example re-run (T24), `gbc build -explain` divergences (T25) and docs/directives.md (T26).
- **Results:** all 26 tasks done with run and fail fixtures; directive fixtures build with `go vet`/`go build`; full `make check` green at 847879a, sanitize and tsan green for T9 and the stdout flush. T24 found no Go by Example rejection that a directive fixes (they need M40-M42 packages), so no copy was edited.
- **Surprises:** `//gbc:shared sync` needed checked locking, `mutex[T].LockChecked`, new language surface that got its own proposal (0042, accepted 2026-12-03) and a compile-time re-lock check (970bdcf). Stdout buffering made blocking programs print nothing until exit; fixed by flushing when the program goes idle (a4c0b7a, maintenance). Marking several tasks `in_progress` for parallel agents fails the roadmap check; the human kept one task at a time per plan.
- **Follow-ups:** directive gaps found later by M53 are queued as M55-M60; a `//gbc:shared sync` struct captured by two closures fails ("cannot clone value of type guard[...]"), recorded in M56.
- Commits: T1 161b9fc ... T26 aa1b6f6 (53 commits `M48-gbc-directives/...`).

## Goal
Programs that `gbc translate` refuses today ("a is used after it was
moved", "Go pointers alias") compile in Go-source mode once the user (or
`gbc translate -w`) adds a directive, and the files still build with Go.

## Tasks
The tasks file `M48-gbc-directives.tasks.yaml` is authoritative; the table is the plan
as approved. Deps on other milestones are listed in task descriptions.
Infrastructure:

| ID | Task | Deps | Acceptance |
|---|---|---|---|
| T1 | **Directive parser.** Collect `//gbc:` comments from the Go AST (doc comments and same-line comments), parse name and arguments, attach to the nearest declaration, field, interface method or statement. | M47 | unit tests: each placement; comments inside expressions rejected |
| T2 | **Validation.** Unknown names (with a did-you-mean), wrong placement, references to missing parameters or fields, duplicate or conflicting directives. | T1 | fail fixtures `directives_bad.go` |
| T3 | **Stale directives.** After inference, a directive that changed nothing is a warning (`-strict`: error). | T1, any directive | fixture: removing the need makes the warning appear |
| T4 | **Hint suggestions in diagnostics.** Every translator diagnostic that a directive resolves carries the directive text and the line to put it on. | T1 | each "cannot translate" diagnostic class has a fixture showing its suggestion |

Directives (one task each, each with run + fail fixtures and a Go-builds check):

| ID | Directive | Deps | Acceptance |
|---|---|---|---|
| T5 | `//gbc:param x=MODE` and `//gbc:recv` (pin modes; a wrong pin gives a borrow/mutability error at the Go line) | T1, T2 | run: pinned exported API keeps its modes when the body changes; fail: `ref` pin on a mutated parameter |
| T6 | `//gbc:clone` on a statement (the `-clone` rewrite, per site) | T1 | post1 aliasing example compiles with it; output difference documented in the fixture |
| T7 | `//gbc:take` on a statement | T1 | run fixture: moved-out field is zero afterwards in both Go and GBC |
| T8 | `//gbc:shared` on a type: `*T` → `rc[cell[T]]` (the `-rc` rewrite, per type) | T1 | shared-config example; a conflicting borrow panics with a message at the Go line |
| T9 | `//gbc:shared sync`: `*T` → `arc[mutex[T]]` for values reaching goroutines | T8 | run under both schedulers and tsan |
| T10 | `//gbc:weak` on a field: back pointers (`parent`, `prev`) → `weak[...]` with `rc` owners | T8 | tree with parent pointers and doubly linked list: no leak under `-leakcheck` |
| T11 | `//gbc:guards f...` on a `sync.Mutex` field: which fields move into `mutex[struct{...}]` | T1 | struct with two mutexes guarding different fields |
| T12 | `//gbc:mut` on an interface method. Rule (review Q5): interface methods are read-only unless marked; a mutating implementation in another package is an error suggesting the directive (or a hint) | T1 | interface in one package, mutating implementation in another: error without the directive, accepted with it |
| T13 | `//gbc:result borrows(x)` (a result that borrows a parameter: 0025) | T1 | accessor returning a pointer into a receiver's slice |
| T14 | `//gbc:borrows` on a struct (lifetime struct, 0025) | T1 | tokenizer holding a sub-slice of its input |
| T15 | `//gbc:closer` on a `Close` method. Rule (review Q3): called at end of scope unless the program already called it; a hidden closed flag makes `Close` idempotent | T1 | fixtures: called explicitly, via `defer`, not called (auto-closed, same output as correct Go), called twice; panic and early-return paths |
| T16 | `//gbc:unsupported "why"` on a function: not compiled; any reachable call is a compile error with the reason and call chain (review Q10) | T1 | dependency-shaped fixture: unused unsupported function does not block the build |

Escape hatch and tooling:

| ID | Task | Deps | Acceptance |
|---|---|---|---|
| T17 | **`gbc`-tagged GBC-syntax files** checked together with lowered Go files (builds on M47 T5); pairs documented | M47 | fixture with a hand-written GBC implementation and a Go twin |
| T18 | **`gbc vet` API parity.** For each `gbc`/`!gbc` pair, the exported API matches (modes erased) | T17 | fail fixture: missing function in the gbc twin |
| T19 | **`gbc translate` reports** directives needed (new default output, 0040 decision 7) | T4 | translate goldens replaced by directive reports |
| T20 | **`gbc translate -w`** inserts directives into Go files; gofmt-stable; idempotent; touches nothing but `//gbc:` lines | T19 | `TestTranslateWriteIdempotent`; `go build` passes after `-w` |
| T21 | **`gbc translate -pin`** writes `//gbc:param`/`//gbc:recv` for exported API | T5, T20 | fixture |
| T22 | **`gbc translate -emit-gbc`** keeps today's behaviour | T19 | old translate goldens pass through this flag |
| T23 | **Go-builds check for all directive fixtures** (`TestGoStillBuilds` extended) | T5-T16 | all pass `go vet`/`go build` |
| T24 | **Corpus re-run.** Go by Example `rejected:`/`wrong:` entries that a directive fixes get the directive added to the checked-in copy (review 2026-12-02: directives in the copies, not a hints file); each edited example still matches `go run`. | T19 | manifest updated; edited copies listed |
| T25 | **`gbc build -explain`** lists every site where a directive makes GBC's behaviour differ from Go's (class 2, review Q4), with file, line and directive | T6, T8, T9 | fixture output; empty for a program without such directives |
| T26 | **Docs.** Directive reference (one page), 0040 implementation notes, gbc_vs_go.md, limitations. | all | docs |

## Decided in review (2026-12-02)
Prefix `//gbc:` (Q1); `closer` auto-closes unless already closed (Q3); no
flag for class 2 differences, `-explain` lists them (Q4); interface
mutability needs `//gbc:mut` in the interface's package (Q5);
`unsupported` for reachable unsupported code (Q10).

Corpus: directives go into the checked-in Go by Example copies (T24).

## Open questions
- (none yet)

## Approval
Approved 2026-12-02 by the human (planning session, review of the Go
source mode track). Design: 0040 decisions 3, 4 and 7. Work order on this branch (human, 2026-12-02): M47, M51, M48, M49, M50, M52, M53; M40-M42 stay with main.

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
