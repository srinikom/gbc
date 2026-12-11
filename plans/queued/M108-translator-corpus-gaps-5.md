---
id: M108-translator-corpus-gaps-5
title: Translator corpus gaps 5
status: queued
priority: 85
summary: The corpus blockers no plan owns after M94 and M97 (the blocked:translate packages' first errors, modfile's mutable interface-method results, shlex, btree, sumdb/storage, zip) and M94's deferred checkRecord request
---

# M108: Translator corpus gaps 5

Queued 2026-12-11 from the close-out of M94 and M97 (planning,
delegated to the coordinator); rows added at the close-out of M92 and
M98 (2026-12-11). Not planned or approved yet.

## Goal
Move the first blockers that no plan owns in the corpus packages still
blocked after M94 and M97, in the order of packages unblocked, as M94
did. Sources: docs/ecosystem.md "M94 re-runs" (T20's table), "M97
re-runs" (T8's table and the maintenance fix of 2026-12-11), "M80
re-runs", "M76 re-runs", "M99 re-runs"; progress/M94 and progress/M97.
Every entry below must be re-measured on main first (several were
measured before later fixes, e.g. d049cc32's comma-ok repair).

**The `blocked:translate` packages** (18 at M94's close; shlex moved to
`blocked:borrowing-struct` in M97 T6), first blocker and owner:

| Package | First blocker | Owner |
|---|---|---|
| `google/uuid` (needs-hints after M98) | `null.go:86`/`107` `return jsonNull, nil`: "cannot move out of package-level variable jsonNull" in a two-value return (`//gbc:clone` on the statement does not help); then `net.Interfaces` (M99) | none (M98's close-out) |
| `google/uuid` tests | function hooks storing capturing closures (`timeNow` replaced by a literal capturing `monTime`): M98 T4 accepts only named functions and capture-free literals | none: needs the human's decision on capturing closures in globals (M98's close-out) |
| `pkg/errors` | `errors.go:127`+ `fmt.State` in `Format` methods; `go113.go:37` `Unwrap` of a borrow returned as an owned `error` | none |
| `julienschmidt/httprouter` | `router.go:121` `Params` from the context returned owned; `:188` `ServeHTTP` writes its receiver; `:273` `req.WithContext` replacing the borrowed request; `tree.go:125` the radix tree's `*node` children | none (`FileServer`: M99 T8) |
| `sergi/go-diff/diffmatchpatch` | `diff.go:386`/`387`, `602`-`605` sub-slices as owned `[]rune`; `patch.go:162` | none |
| `x/mod/gosumcheck` | modfile's (below), then sumdb's, then its own `main.go:79`+ | as modfile, sumdb |
| `x/mod/sumdb` | `client.go:487` `checkRecord`'s `&c.tileReader` (M94's deferred request, below); `:505` `tileReader.Height` through `r.c`; `initWork`'s `c.tileReader.c = c` self-reference; `Lookup`'s `return nil, err` of a borrowed error | none |
| `x/mod/sumdb/note` | `note.go:259`/`309` `key[1:]` stored in an owned `[]byte`; `:318` a `PrivateKey` assigned to that variable; `:417` a `Verifier` copied out of a slice in a range; `:587`, `:632` | none |
| `x/mod/sumdb/storage` | `mem.go:41`/`65`: the retry loop hands the same `tx` to `f` each iteration (moved into the `Transaction[_]` value); then "the caller holds the lock" | none (the lock: M98) |
| `oklog/ulid/v2` | `ulid.go:110` the mutating `MonotonicRead` through a type-switched borrowed `io.Reader`; `:135` a package-level `io.Reader` from a func literal; `:137`/`606` `LockedMonotonicReader`'s embedded interface beside its mutex; `:270` `id[:]` returned; `:579`/`588` a `bufio.Reader` over a borrowed reader in an owned field | none |
| `oklog/ulid/v2/cmd/ulid` | `main.go:45`-`51` `formatFunc` assigned in each `switch` case; `:70` `*rand.Rand` as `io.Reader`; getopt's `var.go:99` | none |
| `agnivade/levenshtein` | `levenshtein.go:92`/`95` writes `x[j]` while the view `y := x[1:]` lives | none |
| `cenkalti/backoff/v4` | `ticker.go:49` `go t.run(...)` with a borrowed receiver; `:60` `defer close(...)` | none |
| `x/sync/errgroup` | `errgroup.go:57`/`58` `g.cancel`, a func field set by `WithContext` and called by the `Do` literal from goroutines | none |
| `x/sync/singleflight` | `singleflight.go:96`/`127` `c, ok := g.m[key]` copying a map entry (re-measure after d049cc32) | none |
| `samber/lo/parallel` | `slice.go:15`/`56` goroutines writing disjoint `result[_i]` | none |
| `gorilla/mux` | `middleware.go:25` an owning `MiddlewareFunc` copied out of a slice; `:51` a closure capturing the borrowed `next`; request replacement (`mux.go:200`); `ServeHTTP` writes its receiver (`mux.go:394`) | none |
| `bmatcuk/doublestar/v4` | `glob.go:176` a view assigned to `[]string`; `globwalk.go:221` `ref[fs.DirEntry]` stored owned | none (`os.DirFS`: M99) |
| `google/shlex` (now `blocked:borrowing-struct`) | `shlex.go:147` `(*Lexer)(NewTokenizer(r))`: a conversion of a borrowing struct returned by value to `type Lexer Tokenizer`; then `(*Tokenizer)(l)` at `:154` | none (0052 T3's `type S T` rule for borrowing structs) |
| `samber/lo`, `samber/lo/it` (blocked:translate after M98) | golang.org/x/text v0.22.0 only: `cases` Transformer modes needing `gbc.hints` `//gbc:param` entries, `unicode/norm` borrowing structs and `Iter.multiSeg` compared with nil, `internal/language/parse.go`, `language/match.go` init writes | none: no plan owns x/text (M98's close-out) |
| `gopkg.in/yaml.v3` (after its M97/M92 blockers) | `resolve.go` init: `t := resolveTable; t[...] = ...`, a local alias of a package-level variable written in `init` ("resolveTable is used after it was moved") | none (M98 T6's finding) |
| `julienschmidt/httprouter` (re-measured at M99 T6) | `router.go:121` `ParamsFromContext` returns a `Params` borrowed from the context as owned (first blocker once `FileSystem`/`FileServer` translate) | none (M99 T6's finding; same entry as the row above) |
| translator (no corpus package yet; M99 T6) | a Go handler literal calling `os.DirFS(dir)` on a captured string used later: "cannot use clone(...) (type string) as type ref[string] in argument to os.DirFS"; a captured string used again needs hoisting (TestStdDifferentialHTTPFiles hoists it) | none (M99 T6's finding) |

**Other unowned blockers:**
- **reflect (M92's close-out):** the reflect API gaps the decoders
  reach after M92 (toml, mapstructure, go-querystring) are owned by
  queued M106, not M108; listed in docs/ecosystem.md "M92 re-run".
- **x/mod/modfile `print.go:98`** (and 222 more): the syntax-tree types
  do not implement `Expr`, because `(*Comments).Comment()` returns its
  receiver (inferred `mut[Comments]`) and modfile writes through the
  result; `//gbc:result ref` (0077) gives only a shared borrow. Needs a
  design decision: a `mut` form of interface-method results (a mutable
  borrow of the receiver), possibly a soundness question for the human.
  modfile and zip are needs-hints; this is what keeps them from ok.
- **x/mod/zip's own errors** after modfile's (and `go/version`, M77
  T4): range copies of `File`/`*File` elements (`zip.go:280`, 449,
  563, 692), `io.LimitedReader{R: rc, N: ...}` over an owned
  `io.ReadCloser` (553, 890), `append(dst, omitted...)` of `FileError`
  (384).
- **google/btree's generic shared-handle gaps** (with the
  `//gbc:shared` hint, M97 T5): `//gbc:guards freelist` on
  `FreeListG.mu` (`btree_generic.go:90`), then `FreeListG[T]`'s guarded
  struct declared without `T` (`:93`), `Clone`'s box helper of
  `BTreeG[T]` (`:635`), methods through a generic shared handle
  (`cow.Borrow().newNode undefined`, `:240`), `items[T]` truncations as
  views (`:187`-`205`), zero values of `T` (`:244`), `mut` methods
  through shared nodes (`:284`).
- **M94's deferred request (T24):** pass the once group to methods
  every call of which is dominated by `Do` (sumdb's `checkRecord`),
  the same mechanism as T24's helpers; does not unblock sumdb alone.
- blackfriday/go-md2man (needs-hints): `*string` locals
  (`block.go:654`), named functions used as values, `Node` pointer
  identity in a shared tree (hints plus M97 T4).

## Open questions
- Which entries are translator-only (no new semantics) and which need
  a design (modfile's mutable interface results, storage's retry loop
  lending one box per iteration, errgroup's shared func field,
  lo/parallel's disjoint writes from goroutines, shlex's conversion of
  a borrowing struct)? Any rule that accepts more must be decided in a
  design doc first; soundness questions go to the human.
- Order: by packages unblocked (re-measure first), as M94; or modfile
  first (x/mod's modfile, zip and gosumcheck share it)?
- Split: one plan, or a design-first plan for the borrow forms and a
  mechanical plan for the rest?

## Constraints
- Never weaken a borrow-checker rejection; soundness choices go to the
  human. Run and fail fixtures for every fix; after each, re-run the
  targeted packages and record each one's next blocker (M94's rule).
- Per task (AGENTS.md batching): `go test ./stdlib/lower
  ./internal/gotest` for translator/checker changes; the corpus
  manifest check for rules that make more structs borrowing (M97's
  lesson).
