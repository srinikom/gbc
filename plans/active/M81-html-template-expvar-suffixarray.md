---
id: M81-html-template-expvar-suffixarray
title: html/template, expvar and index/suffixarray
status: active
priority: 72
approved: 2026-12-09
approval: delegated by the human (2026-12-09); soundness decisions of design 0080 by the human (2026-12-09): 3 (a) (expvar variables as arc handles via 0076's //gbc:shared arc), 5 (B) (one owned template set); expvar.Func by 0081 4 (a)
summary: html/template over M42's text/template, expvar, index/suffixarray
---

# M81: html/template, expvar and index/suffixarray

Queued 2026-12-05 from the standard-library survey (the human approved
the tiering of the missing packages and asked for them to be queued).
Approved 2026-12-09 under the human's delegation (design 0080), on main
3ac64a40.

**Survey method:** for each package, Go 1.26.2's source files for
linux/amd64 with the `purego` tag (`go list -tags purego`) were copied
into a module and checked with `gbc check`. The counts are first-gate
diagnostics: the translator's rejections hide later borrow and move
errors, so a package that translates cleanly may still fail later, and
fixing the listed blockers can reveal more. "Blockers" names the
largest diagnostic classes (borrowing-struct: a struct holding a
pointer or slice it does not own; global-mutation: a package-level
variable written after initialization; pkg: a missing package;
pkg-member: a missing function of a GBC package; translate: other
translator rejections).

**Tier:** 2

## Goal
`html/template` is `text/template` plus a context-aware escaping pass
over the parse tree; GBC's `text/template` (M42) has its own node
store, so the escaper is ported onto it (0080 d7). Its real blocker is
not the first gate ("reflect 3, global caches") but its dependence on
`text/template/parse`'s pointer tree and on `text/template` API GBC
lacks (`ParseFiles`/`ParseGlob`/`ParseFS`, `Clone`, `DefinedTemplates`,
added here; `Funcs`, `Lookup`, `Templates`, `AddParseTree`, the `New`
method, out). `expvar`'s registry is mutex- and `sync.Map`-guarded (not
a 0059 registry and not M98's question); its questions were `sync.Map`
(M94 T7) and pointers shared between the registry and the caller (the
human: `arc` handles). `index/suffixarray` has borrowing structs in its
SA-IS construction.

## Packages (survey, 2026-12-05)

| package | lines | diagnostics | blockers |
|---|---|---|---|
| `html/template` | 4848 | 5 | reflect 3, global-mutation 1, translate 1 |
| `expvar` | 417 | 16 | translate 6, pkg-member:runtime 2, pkg-member:slices 2, pkg-member:strconv 2 |
| `index/suffixarray` | 3010 | 13 | borrowing-struct 7, translate 6 |
| **total** | 8275 | 34 | |

Re-survey 2026-12-09: html/template 3 (reflect.TypeFor), expvar 1 then
9 at the second gate (list in 0080), index/suffixarray 7. Size: 8.3k
lines of Go plus a `text/template` refactor; seven tasks, html/template
about two thirds of the work. Chains are independent (T1; T2-T4;
T5-T6).

## Depends on
- M42's text/template, M68-owning-struct-fields (done).
- M94 T7 (`sync.Map`) and M80's `//gbc:shared arc` task (0076) for
  expvar (T5); M82 T4 (static function parameters, 0081 4 (a)) for
  `expvar.Func` (T6). Not dependent on M77 or M98.

## Open questions (answered by 0080)
- Port the escaper to GBC's node store or switch text/template to Go's
  `text/template/parse` (M77)? Port it, onto a library-internal
  `internal/tmpltree` (d7, delegated).

## Out of scope
- `Funcs` in text/ and html/template (needs M79's `reflect.Func` and
  0081 4 (a) shipped; the largest remaining gap, a follow-up plan).
- `Template.Tree`, `AddParseTree` (need M77's parse package).
- html/template handles (the `New` method, `Lookup`, `Templates`):
  0080 d5 (B); handles on 0076's `//gbc:shared arc` are a later plan.

## Decided
- The human, 2026-12-09: 0080 decision 3 (a): `expvar`'s published
  variables (`*Int`, `*Float`, `*String`, `*Map`) are `arc` handles of
  Sync values through 0076's library-only `//gbc:shared arc`
  directive; `Map.Get` returns another handle.
- The human, 2026-12-09: 0080 decision 5 (B): one owned html/template
  set for now; the `New` method, `Lookup` and `Templates` are
  translate errors; handles later.
- The human, 2026-12-09: `expvar.Func` takes static function values
  (0081 decision 4 (a)): named functions and capture-free literals.
- Delegated, 2026-12-09: `suffixarray.New` copies its data
  (`bytes.NewReader` precedent); `ints` owned with a flag, views local
  (d1, d2).
- Delegated: expvar's registry is an interior-mutable Sync global
  (`sync.Map` plus an rwmutex-guarded key list); `cmdline`/`memstats`
  are concrete Vars; `Var.String` has a shared receiver;
  `runtime.MemStats` with GBC's allocator counters, GC fields zero (d4).
- Delegated: html/template escapes once under the write lock of an
  `rwmutex` and executes under read locks (d6); the escaper is ported
  onto GBC's node store in `internal/tmpltree`, escaper functions
  reached through an internal interface value (d7).
- Delegated: `Funcs` stays unsupported in both template packages (d8).
- Delegated: the draft's split option (expvar in its own plan) is not
  taken; expvar's tasks wait on their dependencies inside M81.

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.

## Tasks
[M81-html-template-expvar-suffixarray.tasks.yaml](M81-html-template-expvar-suffixarray.tasks.yaml).
Design: [0080](../../docs/design/0080-html-template-expvar-suffixarray.md)
(`Status: accepted`).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | index/suffixarray (New copies its data; ints with a flag; local views) | — |
| T2 | text/template: node store to internal/tmpltree; ParseFiles/Glob/FS, Clone, DefinedTemplates; escaper hook | — |
| T3 | html/template contexts and escapers (Go's source) | T2 |
| T4 | html/template escaper pass and Template as one owned set (d5 (B)) | T3 |
| T5 | expvar with arc-handle variables (d3 (a); needs M94 T7 and M80's `//gbc:shared arc`) | — |
| T6 | `expvar.Func` over static function parameters (after M82 T4) | T5 |
| T7 | Wrap-up: gocompat fixtures, stdcov, docs, full make check | T1, T4, T5, T6 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-09 | At approval: the draft's T5 (template handles under 0080 d5 (A)) dropped, the human chose (B); expvar is T5; T6 added for `expvar.Func` (0081 4 (a)) | the human (decisions), planning, delegated (tasks) |
