---
id: M94-translator-corpus-gaps-4
title: Translator corpus gaps 4
status: active
priority: 62
approved: 2026-12-09
approval: delegated by the human (2026-12-09: "let's go ahead with 1-5"); soundness decisions of design 0072 by the human (2026-12-09): 1 (C), 5 (B), 12 (B)
summary: Bugs left by M91, M73, M74, M75 and M84, and the translate blockers M96 triages, starting with those that block the most corpus packages
---

# M94: Translator corpus gaps 4

Queued 2026-12-06 from M91's close-out. Approved 2026-12-09 under the
human's delegation (design 0072), on main de3b67c4.
Re-scoped 2026-12-09 (sequence agreed with the human: after M96): the
task list is built from M96's triage of the 24 `blocked:translate`
packages (uuid, pflag, gorilla/mux, httprouter, pkg/errors, difflib,
levenshtein, homedir, x/sync's errgroup, semaphore, singleflight and
syncmap, x/mod's module, sumdb, tlog, dirhash and storage, ...),
ordered by packages unblocked, plus the missing os/io/flag functions
the corpus reaches (`flag.Usage` for gosumcheck, ...). Shapes that need
a design (dirhash's borrowed pointers in a map, go-diff's view of a
slice it changes) get their own task with a design decision first.

## Goal
Unblock the corpus packages whose first blocker is a translator or
library gap (docs/ecosystem.md "M96 re-run": 23 packages, plus the 5
whose causes no other plan owns, folded in here 2026-12-09). Work in
the order of packages unblocked (M96 plan change request; repros in
progress/M96-corpus-triage.md "T2 findings"):

1. **`sync.Once`** and `sync.Map` (5: x/mod internal/lazyregexp,
   module, sumdb, x/sync/errgroup, x/sync/syncmap; later backoff), with
   lazyregexp's mutating method value `r.build` through a shared
   reference.
2. **Globals initialized from `*big.Int` methods** whose result borrows
   the receiver (2: go-humanize, go-humanize/english):
   `var BigKiByte = new(big.Int).Mul(...)`, maps of them.
3. **gorilla/mux:** the inferred `//gbc:result r` that the directive
   check then rejects (`route.go:149`); fix first, then re-measure mux
   (the M91 run saw 42 more errors behind it).
4. **x/sync/semaphore:** `s.waiters undefined` inside a `//gbc:locked`
   helper (the package is `needs-hints` since 1b6f9fe5).
5. **One package each, mechanical:** `flag.Usage`, `io.LimitReader`
   (gosumcheck); `nil` for a func parameter (ulid/cmd/ulid); a generic
   defined function type `OperationWithData[T]` (backoff); semver's
   pointer-parameter functions vs `cfunc`; the rest of M96's M94 rows.
6. **Go language gaps** (folded in from M96's "no plan" list, repros
   N1-N7): type aliases; `uintptr` and interfaces in constraint unions
   (lo/internal/constraints); `make([]T, n)` and copies of a `T` out of
   a slice for a type parameter (lo/parallel); a variable owned on one
   path and a re-slice on another (levenshtein; also lo/it, x/text);
   `errors.As` with an `interface{}` target (pkg/errors: changes
   errors.As[T], design first); `runtime.Caller`/`runtime.FuncForPC`
   (getopt, never a first error).
7. **Design first:** go-diff's view of a slice it changes; dirhash's
   borrowed pointers kept in a map.

Known bugs that no corpus package reaches first stay listed for later
(not tasks unless a task's re-measurement reaches them): M74's
`e.Value == nil` and owned `any` returns; M75's `&wg` printing, `x, ok
:= v.(T)` on a mutable interface reference, `&exec.Cmd{...}`,
`Header.Clone` of an empty header, newlines in header values; M84's
`errors.As` in larger expressions, `have[d.Name] = d`,
`strconv.QuotedPrefix`; a missing key's closure in a map of closures;
`//gbc:registry` for function values.

## Acceptance rule for every task
After a fix, re-run the corpus packages it targets and record each
one's **next** blocker (cause and owning plan) in Progress and
docs/ecosystem.md, so the triage stays current; a package counts as
unblocked only when it reaches `ok` or `needs-hints`.

## Constraints
- Never weaken a borrow-checker rejection; soundness choices go to the
  human. Run and fail fixtures for ownership fixes; corpus re-run.

## Tasks
[M94-translator-corpus-gaps-4.tasks.yaml](M94-translator-corpus-gaps-4.tasks.yaml)
(proposed, draft: not approved). Design: [0072](../../docs/design/0072-translator-corpus-gaps-4.md)
(`Status: proposed`). "Human" marks a task whose first acceptance item
is the human's decision.

| ID | Task | Packages | Deps |
|------|--------|----------|-------------|
| T1 | `sync.Once` (0072 d1a, d1b; human: soundness) | lazyregexp, x/mod module, sumdb | — |
| T2 | Once first-error slots (d1c), nil channel field, sumdb's `initOnce` | errgroup, sumdb; backoff | T1 |
| T3 | `*big.Int` globals from receiver-returning methods; exact clones of read-only globals (d2) | go-humanize, go-humanize/english | — |
| T4 | mux's self-rejected inferred `//gbc:result` (d3, bug) | gorilla/mux (re-measure) | — |
| T5 | container/list accesses in a `//gbc:locked` helper (d4, bug) | x/sync/semaphore | — |
| T6 | Type aliases, `uintptr`, constraint interfaces in unions (d6) | lo/internal/constraints; syncmap | — |
| T7 | `sync.Map` (d5; human: soundness) | x/sync/syncmap; sumdb | T6 |
| T8 | Owned variable re-sliced from itself: resize or owner/view split (d8) | levenshtein; lo/it, tlog | — |
| T9 | `flag.Usage`, `io.LimitReader`, multi-value return into interfaces (d7a, b, k) | x/mod/gosumcheck; dirhash | — |
| T10 | `nil` and stored function parameters (d7c, d) | ulid/cmd/ulid, difflib | — |
| T11 | Generic defined function types; modes of a defined function type (d7e, f) | backoff, semver | — |
| T12 | Array assignability, pointer conversions, derived `Unwrap`, assertion on an owned result (d7g-j) | tlog, shlex, singleflight, toml/internal/tag | — |
| T13 | `exec.Cmd` writer fields, `copy([]byte, string)`, pointer-receiver `String` in interfaces (d7l-n) | go-homedir, httprouter, pflag | — |
| T14 | Lending a closure to a callee that only calls it (d7o) | doublestar | — |
| T15 | Generic zero values and copies (d9; human: language) | lo/parallel | — |
| T16 | `errors.As` forwarders (d10; human: design) | pkg/errors | — |
| T17 | `runtime.Caller`/`FuncForPC` (d11) | ulid/cmd/ulid (getopt) | T10 |
| T18 | go-diff in-place delete/insert/truncate (d12; human: soundness) | go-diff | — |
| T19 | dirhash index maps and borrowed `open` (d13; human: design) | x/mod/sumdb/dirhash | T9, T14 |
| T22 | Writes to once-guarded fields through an exclusive borrow (sumdb's setters; 0072 1d) | T2 |
| T21 | A deferred closure that rewrites a named error result (x/mod/module) | — |
| T23 | `return g.err`: a `Peek` read returned as a borrow of the receiver (0072 1e) | x/sync/errgroup | T2 |
| T24 | sumdb's helpers called in and after `Do` take the group as a `ref[G]` parameter | x/mod/sumdb, gosumcheck | T22 |
| T20 | Corpus re-run, docs, full `make check` | all | T1-T19, T21-T24 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-09 | T1: local `sync.OnceFunc`/`OnceValue`/`OnceValues` moved out of M94 (no target package uses them; Go re-panics with the first panic's value, which GBC cannot keep for arbitrary values): they stay rejected and are listed in docs/limitations.md | planning, delegated (the human: "yes go ahead") |
| 2026-12-09 | T21 added: x/mod/module's deferred closure that rewrites a named error result (`defer func() { if err != nil { err = &E{Err: err} } }()`) | planning, delegated |
| 2026-12-09 | sumdb's setters that write a once-guarded field before the first `Do` (`SetTileHeight`): a soundness decision for the human; T2 does not cover them | planning, delegated |
| 2026-12-09 | T22 added: the human chose 0072 1d (writes through an exclusive borrow of the owner, before or after `Do`) | the human |
| 2026-12-11 | T24 also covers sumdb's `tileReader.Height` (`return r.c.tileHeight` at client.go:505, a read of a field T22 made writable before `Do`, so no longer a `Peek` read): it is read through the group passed in, like the other helpers (T22 plan change request) | planning, delegated (the human, 2026-12-10: default decisions for this run) |
| 2026-12-09 | T23 added (T2's request): the human chose 0072 1e, errgroup's `return g.err` read before `Do` allowed as a borrow of the group (the value cannot change once readable) | the human |
| 2026-12-09 | T24 added (T2's request): sumdb's helpers called from its `Do` function and after `Do` take the group as a `ref[G]` parameter (translator only, no new rule); `initWork`'s `c.tileReader.c = c` self-reference stays out (no plan) | planning, delegated |
