---
id: M53-retire-gbc-syntax
title: Retire GBC syntax as an input language
status: queued
priority: 53
summary: Go plus //gbc: directives becomes the only user language; the standard library is converted to Go with directives where the directive set allows, GBC syntax remains only in gbc-tagged escape-hatch files, and the checker's own fixtures get a decided home (0040 review Q2)
---

# M53: Retire GBC syntax as an input language (draft)

Queued 2026-12-02 from the 0040 review: Go only, GBC syntax retired; the
standard library converted last, as its own milestone. Needs M47, M48 and
(for the evidence) M50.

## Goal
After this milestone, `gbc` accepts Go source. A file in GBC syntax is
accepted only with `//go:build gbc` (and a Go twin), or as part of the
GBC standard library where conversion was not possible.

## Draft tasks
| ID | Task | Deps | Acceptance (draft) |
|---|---|---|---|
| T1 | **Readiness check.** List what M48 directives cannot yet express, from the stdlib and from the run fixtures (a scan: lower every fixture's Go-equivalent comment, see where directives would not suffice). Human decides whether to add directives first. | M48 | report in Progress; decision recorded |
| T2 | **Fixture policy.** The several hundred `testdata/run` and `testdata/fail` GBC-syntax programs test the checker itself. Options: convert to Go + directives where possible; keep as internal test input behind a test-only flag; tag them `gbc`. Human decides. | T1 | decision in 0040 |
| T3 | **Standard library conversion, wave 1**: packages whose GBC source maps cleanly to Go + directives (proposal: `strings`, `strconv`, `unicode`, `cmp`, `slices`, `maps`, `sort`). Each converted package passes its differential tests and builds with Go. | T1 | per-package evidence; `go vet` on the converted sources |
| T4 | **Standard library conversion, wave 2**: `bufio`, `io`, `os`, `path`, `time`, `context`, `embed`, `syscall`. Functions that need GBC syntax move to `gbc`-tagged files with Go twins. | T3 | as T3 |
| T5 | **Runtime-facing packages** (`runtime`, `sync`, channels, externs): decide per package (likely stay GBC syntax as `gbc`-tagged internal files). | T4 | decision and inventory |
| T6 | **Apply the fixture policy** (T2). | T2 | `make check` green |
| T7 | **Reject untagged GBC syntax** in user packages, with a diagnostic pointing to `//go:build gbc` or the directive that replaces the construct. A deprecation period (`-gbc-syntax` flag) first? Human decides. | T3-T6 | fail fixture; release note |
| T8 | **Docs rewrite.** README, gbc_vs_go.md, gbc_vs_rust.md, 0001 and the design docs' examples shown as Go + directives; GBC syntax documented only as the escape-hatch dialect. | T7 | docs |

## Open questions
- T2 fixture policy; T7 deprecation period.
- Does M36's idea (GBC syntax → Go) help T3/T4 as a conversion tool?
  M36 is dropped, but its mapping table (plans/dropped/M36) is a
  starting point.
