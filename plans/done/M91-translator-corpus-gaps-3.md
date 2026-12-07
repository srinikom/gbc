---
id: M91-translator-corpus-gaps-3
title: Translator corpus gaps 3
status: done
approved: 2026-12-06
shipped: 2026-12-06
approval: delegated by the human (2026-12-06); decision 1's soundness rule decided by the human (2026-12-06)
priority: 64
summary: Fix the translator and library bugs that Waves 1-3 recorded and worked around, starting with those that block packages
---

# M91: Translator corpus gaps 3

Queued 2026-12-06 (the human asked for a third gaps plan after Waves
1-3, under the extended delegation). Planned and approved 2026-12-06
under the human's delegation (design 0066, tasks below), on main
6c5a97a.


## Retrospective
Closed 2026-12-06 (close-out under the human's delegation).
- **Shipped:** re-slicing owned plain-data slices in place up to capacity (T1, the human's rule: newly exposed slots zeroed, owning element types still rejected); spread appends that clone exactly-copyable elements (T2); a deferred method on an unchanged local pointer borrows it at exit (T3); filepath.Walk, slices.Clone, io.WriteString, bufio.Reader.WriteTo, Go's io.ReadAll sizes (T4); nil as the empty view (T5); guarded fields in their own literal and `//gbc:take` of nested guarded fields (T6); blank imports and owning method values of constants and call results (T8); methods on defined function types (T9); map closure calls, goroutine-captured function parameters (T10); function-pointer package-level variables (T12, the human's decision), including globals filled once by init; corpus re-run, stdcov (T11). The M71 flatecore workaround was reverted.
- **Results:** x/mod/semver went from needs-hints to ok; pflag, sumdb, tlog, gorilla/mux get past named function types; distinct corpus error lines 893 -> 928, every increase in files that were not reached before (reached files went down: errgroup tests 42 -> 2, dirhash 8 -> 4).
- **Plan changes:** T12 added (the human's decision on function globals); T7 (library borrowing structs as fields of `//gbc:borrows` structs) moved to follow-up plan M93 (approved under delegation): it needs a new 0052 field kind for one corpus module.
- **Decisions beyond the brief:** nil function values are rejected wherever the zero value is itself a function (a nil code pointer cannot be called safely); empty map/slice/pointer globals accepted; function registries stay rejected (`//gbc:registry` is their route).
- **Surprises:** the first T12 corpus run showed the main human-named case (semver's init-filled map) still rejected; fixed in a follow-up commit. dirhash is still blocked: it keeps borrowed `*zip.File` values in a map.
- **Follow-ups (queued as M93, M94):** borrowing library structs as fields; semver's pointer-parameter functions vs a defined function type; `errors.ErrUnsupported`, `io.MultiWriter`, `ioutil.Discard` as `io.Discard`; a map-of-closures missing key's panic message; errgroup's `sync.Once`/`var g Group`; borrowed pointers stored in maps (dirhash); reflect build-then-store moved to M92.
- Full check and sanitize green on 794d0c7e (sanitize at c63696eb: one load-dependent `sched_sleep/threads` ordering failure, 3/3 re-runs green).
- Commits: `git log --grep '^M91'`.

## Goal
The Wave 1-3 agents recorded translator and library bugs that they
worked around instead of fixing (the "bugs found, not fixed" lists in
progress/M64, M65, M70, M71, M72, M86, M87, M88, M89, M90, the plans'
retrospectives in plans/done/ and progress/maintenance.md). Fix them,
worst first: those that block a corpus package (x/mod/sumdb/dirhash,
sergi/go-diff) or a queued plan (M73 math/big needs re-slicing up to
capacity), then those that force library workarounds.

## Decided by the human (2026-12-06, soundness)
- **Re-slicing past len up to cap:** allowed only when the element type
  owns nothing (no drop, no owned pointers: numbers, bools, bytes,
  structs and arrays of them). The runtime zeroes the newly exposed
  slots, so no stale or uninitialised value is ever visible. Owning
  element types keep the current rejection.
- Any other fix that would weaken an existing rejection is not
  delegated: record "decision needed (soundness)" and skip it.

## Bug list (collected 2026-12-06, re-checked on main 6c5a97a)
De-duplicated from the sources above; each re-run in isolation (scratch
programs) or found in the corpus baseline (`GBC_ECOSYSTEM=1
GBC_ECOSYSTEM_DIAGS=1`, 25 s, 1255 distinct error lines, 717 in package
code). "Fixed" items (M89 fixed seven; maintenance fixed the fmt
formatter and method-value bugs) are left out.

| # | Bug | Source | Reproduces | Blocks | Task |
|---|-----|--------|------------|--------|------|
| 1 | re-slicing past len up to cap (`s[:cap(s)]`, `z[:n]`) panics / `return z[:n]` rejected | M71, M73 | yes (panic "with length 2") | M73, flate workaround | T1 |
| 2 | `append(dst, src...)` of strings / string structs ("not copyable") | corpus | yes, 11 sites | dirhash, go-diff (7), storage, getopt | T2 |
| 3 | range by value over `[]*zip.File` through `zip.ReadCloser`'s embedded `Reader` | M71, corpus | yes (dirhash:123; direct `*zip.Reader` works) | dirhash | T3 |
| 4 | `filepath.Walk`, `slices.Clone`, `errors.ErrUnsupported`, `io.MultiWriter`, `io.WriteString`, `bufio.Reader.WriteTo`, `ioutil.Discard != io.Discard`, `io.ReadAll` 4096-byte first read | M70, M71, M72, corpus | yes | dirhash (Walk); library workarounds | T4 |
| 5 | untyped `nil` for a view parameter (`u.UnmarshalBinary(nil)`, `subtle.XORBytes(d, nil, y)`, `bytes.Equal(nil, b)`) | M70, M72 | yes | workarounds | T5 |
| 6 | guarded field read in a composite literal of its own type (`&digest{s: d.s}`); `//gbc:take` on a nested guarded field (`r.s.rerr`) | M70 | to re-check in T6 | adler32, quotedprintable workarounds | T6 |
| 7 | borrowed interface field passed to an interface parameter ("references to references"); library borrowing struct (`*bufio.Reader`) as a `//gbc:borrows` field; `*p`/`*input` of library pointer and borrowing types ("invalid indirect"); `[]*sha3.SHAKE` literal typed as values | M70, M72, corpus (ulid, shlex) | yes (ulid.go:112, shlex.go:180) | ulid, shlex; quotedprintable, csv, aes-gcm workarounds | T7 |
| 8 | `import _ "crypto/md5"` rejected; `crypto.MD5.New` as a method value ("temporary value dropped while borrowed") | M72 | yes | crypto registration workaround | T8 |
| 9 | methods on named function types | M89, corpus | yes, 20 errors / 6 packages | pflag, mux, backoff, tlog, toml | T9 |
| 10 | calling an owning closure stored in a map; a func parameter captured by a goroutine (`errgroup.Go(f)`); `//gbc:clone` above a statement moving two slice elements | M89, corpus | yes | errgroup; M89 fixture workaround | T10 |
| 11 | function-typed package-level variables (`DefaultHash`, `constraintOps`, getopt's `exit`) | M86, M89, corpus | yes, 4 sites / 3 packages | dirhash, semver, getopt | decision needed (soundness) |
| 12 | reflect build-then-store | M64 | (design) | toml, yaml, mapstructure | decision needed (soundness, M64) |
| 13 | lending an `F` to a callee (closures capturing borrowed parameters as callbacks: dirhash `HashDir`, doublestar) | M89, corpus | yes, 6 sites | dirhash, doublestar | out (design) |
| 14 | views compared with nil; nil `*T` in an interface; `sync.Once` fields; `Unwrap` of a non-field (singleflight); nil channels; registries of function values; C externs returning `[]byte` nil for empty | M65, M86, M87, M90, corpus | yes | — | out (design; 0066 unresolved) |
| 15 | library features (zip `Reader.Open`/`AddFS`/compressor registration, tabwriter `Init`, text/scanner `Error`, `math/rand.Float32`, `reflect.Value.Complex`, `print` float format) | M70, M71, M88 | n/a | — | out (library plans) |

## Design
[0066-translator-corpus-gaps-3](../../docs/design/0066-translator-corpus-gaps-3.md)
(`Status: accepted`, delegated; decision 1 by the human). Decisions:
1. in-place re-slice of an owned slice of plain elements up to its
   capacity, zeroing new slots (the human's rule);
2. `append(dst, src...)` clones elements whose copy is exact;
3. untyped `nil` where a view is expected is an empty view;
4. blank imports;
5. method values of non-addressable receivers own their receiver;
6. methods on named function types (`mut[F]` receiver when called);
7. calling owning closures in maps; func parameters captured by
   goroutines are owned;
8. bugs fixed without new semantics.

## Decided (2026-12-06, delegated)
- **Cheap fixes versus design work.** Design items (each a decision in
  0066): re-slicing (1), exact-clone appends (2), nil views (3), blank
  imports (4), method values (5), methods on named function types (6),
  map closure calls and goroutine-captured parameters (7). Bugs without
  new semantics: 0066 decision 8 (T3, T4, T6, T7, parts of T10).
- **Order.** T1 first (M73 waits on it; committed alone so the
  coordinator can merge it early); then the corpus blockers (T2 append,
  T3 range, T4 library members incl. `filepath.Walk`); then the
  workaround bugs (T5-T8); then the larger design items (T9, T10).
- **Function-typed globals and reflect build-then-store** would relax
  existing rejections (0013, 0057): decision needed (soundness), recorded
  in progress/M91 Blockers, not implemented.
- **Corpus measurement.** `make ecosystem` takes ~25 s with the module
  cache warm, so the whole corpus is measured before (baseline above)
  and after (T11), not a subset.

## Constraints
- Never weaken a borrow-checker rejection; each fix comes with run and
  fail fixtures where ownership is involved.
- Library fixes go in stdlib/gosrc and are lowered (`go run
  ./stdlib/lower`, only the touched packages).
- Checker, IR and codegen changes (T1, T5, T8, T9, T10) need `make
  sanitize` on their run fixtures.
- Deterministic output: edits in source order.

## Out of scope
Function-typed package-level variables and reflect build-then-store
(decisions needed); lending `F` values; views compared with nil; nil
`*T` in interfaces; `sync.Once` fields; `Unwrap` of non-fields; nil
channels; library features listed in row 15; borrowing-struct,
view-vs-slice aliasing and mode-mismatch classes (0063 unresolved).

## Acceptance (milestone)
- Each task's fixtures (run with `.out` equal to `go run` where Go
  input; fail fixtures with stable messages).
- Corpus re-run (T11): manifest rewritten, `docs/ecosystem.md` "M91
  re-run" with error lines before/after per row of the bug list;
  `make stdcov` refreshed; `docs/limitations.md`, `docs/testing.md`
  updated; 0066 `Status: implemented`.
- `make check` (coordinator, on merge); `make sanitize` for the
  checker/IR/codegen tasks' fixtures.

## Tasks
[M91-translator-corpus-gaps-3.tasks.yaml](M91-translator-corpus-gaps-3.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | In-place re-slice of plain slices up to capacity (decision 1) | — |
| T2 | `append(dst, src...)` with exact-clone elements (decision 2) | — |
| T3 | Range by value over `[]*T` through an embedded field (decision 8) | — |
| T4 | Library members: `filepath.Walk`, `slices.Clone`, `errors.ErrUnsupported`, `io.MultiWriter`, `io.WriteString`, `bufio.Reader.WriteTo`, `ioutil.Discard`, `io.ReadAll` growth | — |
| T5 | `nil` where a view is expected (decision 3) | — |
| T6 | Guarded-field bugs (decision 8) | — |
| T7 | Borrowing-struct and indirection bugs (decision 8) | — |
| T8 | Blank imports and method values of non-addressable receivers (decisions 4, 5) | — |
| T9 | Methods on named function types (decision 6) | — |
| T10 | Map closure calls, goroutine-captured func parameters, `//gbc:clone` with two moves (decision 7, 8) | — |
| T11 | Corpus re-run, stdcov, docs | T1-T10 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-06 | T12 added: fn-pointer package-level variables, the human's decision | approved by the human 2026-12-06 |
| 2026-12-06 | T7 moved to a follow-up plan (library borrowing structs as fields of //gbc:borrows structs; needs a new 0052 field kind); T11 no longer depends on T7 | approved under delegation by the coordinator |
