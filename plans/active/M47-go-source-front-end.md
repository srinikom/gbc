---
id: M47-go-source-front-end
title: Go source front end
status: active
approved: 2026-12-02
priority: 47
summary: gbc build, run and check accept a Go module directly; the translator runs in memory, files are selected with Go's build constraints plus the gbc tag, diagnostics and panics point at Go source, and the user's files are never changed (0040 decisions 1, 2, 5)
---

# M47: Go source front end

Queued and approved 2026-12-02 (human; planning session, review of 0040) on the `go-compatible-directives` branch, to test the
theory in [0040](../../docs/design/0040-go-source-mode.md): Go code stays
the only source, and still builds with Go.

## Goal
`gbc run ./prog` on an ordinary Go package (one that `gbc translate`
handles today) builds and runs it without writing GBC files. No
directives yet (M48), no third-party modules yet (M50). This milestone
proves the pipeline and the compatibility invariant on code we already
translate.

## Non-goals
Directives; module dependencies; per-package inference summaries (M49);
C layout (M51); `gbc test`.

## Tasks
The tasks file `M47-go-source-front-end.tasks.yaml` is authoritative; the
table is the plan as approved.

| ID | Task | Deps | Acceptance (draft) |
|---|---|---|---|
| T1 | **Input detection.** Go is the input language (review 2026-12-02). Until M53, a package without Go-typed files is still read as GBC; GBC syntax in a Go package is allowed only in `gbc`-tagged files. Record the rule in 0040. | — | rule written; fixtures for a Go package, a GBC package and a mixed one |
| T2 | **Build constraints.** File selection through `go/build/constraint` and GOOS/GOARCH suffixes, with the `gbc` tag, in `frontend/load.go`, `translate/module.go` and the translator's loader (one shared function). | — | fixtures: `!gbc` file excluded, `gbc` file included, `_linux.go` honoured; GBC-syntax inputs unchanged |
| T3 | **In-memory translation API.** `translate.Package(...)` returns lowered GBC source per file plus a position map (GBC pos → Go pos) instead of writing files. `gbc translate` uses it. | — | translate goldens unchanged; position map unit tests |
| T4 | **Driver wiring.** `gbc check/build/run` on Go input: type-check, translate in memory, hand the lowered files to the existing frontend. Overlay mechanism so the frontend reads lowered text for Go paths. | T1, T3 | `gbc run testdata/translate/basics.go` prints `go run`'s output; no file written (T7) |
| T5 | **Mixed packages.** A package with `gbc`-tagged GBC-syntax files plus Go files: Go files lowered, GBC files passed through, checked together. | T2, T4 | run fixture with a `_gbc.go`/`_go.go` pair |
| T6 | **Diagnostics at Go positions.** Map every checker/borrow error of lowered code back to the Go position; errors in lowered-only code (temporaries) map to the statement that produced them. | T3, T4 | fail fixtures in Go source: messages name Go lines; `TestGoSourceDiagPositions` |
| T7 | **Never modify sources.** Guard: Go-source builds open user files read-only; test snapshots file hashes and mtimes before and after build/run/check. | T4 | `TestGoSourceUnchanged` |
| T8 | **`#line` to Go files.** Codegen emits `#line` with the Go file and line (via T3's map) for Go input. | T3, T4 | panic message and `addr2line` show Go lines; `-sanitize` report shows Go lines |
| T9 | **Go still builds.** Harness: for every Go-source fixture, `go vet` and `go build` (with its `gbc`-tagged files excluded) succeed. | T4 | `TestGoStillBuilds` |
| T10 | **Port translate fixtures.** Every `testdata/translate/*.go` (and `mod/`, `lib/`) also runs as a Go-source fixture; output equals `go run`. | T4, T9 | all pass, or each failure listed with a reason in Progress |
| T11 | **Go by Example through Go-source mode.** `make gobyexample` builds each example directly instead of translate-then-build; manifest statuses unchanged. | T4 | manifest unchanged; CI time recorded |
| T12 | **Build cache for lowering.** Cache lowered packages keyed by Go file hashes, flags and tool version, so a rebuild skips translation. | T4 | warm build skips translation (`-x` shows a hit); cold/warm identical |
| T14 | **`-explain`.** Lowering and check errors stay Go-only by default; `-explain` adds the inferred GBC form (signature, borrow, clone) of the code involved (review 2026-12-02). | T6 | fixture: same error with and without `-explain` |
| T13 | **Docs.** README quick start for Go input; 0040 implementation notes; gbc_vs_go.md section; limitations; testing.md counts. | all | docs updated |

## Decided in review (2026-12-02)
- Go is the input language; GBC syntax is retired as a user language
  (0040 Q2). M53 removes GBC-syntax input outside `gbc`-tagged files and
  the standard library.

- The 39 `// gocompat` fixtures stay on the GBC path until M53 (T1).
- Lowering errors show the inferred GBC form only with `-explain` (T14).

## Design
[0040](../../docs/design/0040-go-source-mode.md) decisions 1, 2 and 5
(accepted 2026-12-02 for this milestone; the rest of 0040 stays proposed).

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-02 | T14 (`-explain`) added in the approval review | human |

## Open questions
- (none)
