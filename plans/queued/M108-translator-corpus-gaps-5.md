---
id: M108-translator-corpus-gaps-5
title: Translator corpus gaps 5
status: queued
priority: 85
summary: The corpus blockers no plan owns after M94 and M97 (the blocked:translate packages' first errors, modfile's mutable interface-method results, shlex, btree, sumdb/storage, zip) and M94's deferred checkRecord request
---

# M108: Translator corpus gaps 5

Queued 2026-12-11 from the close-out of M94 and M97 (planning,
delegated to the coordinator); rows added at the close-outs of M92,
M98, M99, M81 and M82 (2026-12-11). Not planned or approved yet.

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
| `google/uuid` tests | function hooks storing capturing closures (`timeNow` replaced by a literal capturing `monTime`): M98 T4 accepts only named functions and capture-free literals | decided: "Human decisions of 2026-12-11" (A) |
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
| translator (no corpus package yet; M99 T12, also with `Transport.Proxy`) | a capturing literal that changes a variable the program reads later, written inside the call that builds the options (`slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{ReplaceAttr: func(...) slog.Attr { n++; ... }}))`): "undefined: _n" (the hoisted options temporary is declared before the shared capture's handle) | none (M99 T12's finding) |
| translator (no corpus package yet; M99 T9, T12) | a named program function given as `HandlerOptions.ReplaceAttr` or `Transport.Proxy` does not translate (the "also used as a function value" limit); a literal calling it does | none (M99's finding) |
| translator (no corpus package yet; M99 T8) | assigning a field of a `*http.Server` after creating it (`srv.ConnState = f`, also `Addr`, `Handler`): "shared by an arc handle" | none (M99 T8's finding) |
| translator (no corpus package yet; M99 T8) | a handler or hook literal capturing a channel the program uses again later: the owning closure takes the channel and no clone is inserted (unlike `go` literals); the tests use package-level channels | none (M99 T8's finding) |
| translator (no corpus package yet; M99 close-out) | `p := get().(*T)` with `T` a program struct and `get` returning an owned `any`: "temporary value dropped while borrowed" (asserttake moves only non-pointer types and, since M99 T13, library pointers GBC holds as values) | none (probed at M99's close-out on main 73612c38) |
| translator (no corpus package yet; M99 T11) | a method of a program `slog.Handler` returning its receiver (`return h`) as the `Handler` interface does not translate (the test's IndentHandler returns a copy) | none (M99 T11's finding) |
| `julienschmidt/httprouter`, `gorilla/mux` (re-measured at M99 T15) | after the rows above: httprouter `router.go:275` a `ref[http.ResponseWriter]` passed as `mut`, tests `router_test.go:85` a captured flag changed while used; gorilla/mux `middleware.go:63` a `*http.Request` passed as `mut[*http.Request]` | none (docs/ecosystem.md M99 T15 table) |
| `x/mod/zip` tests (M99 T15) | `zip_test.go:415` a parallel subtest capturing a range copy | none |
| translator (no corpus package yet; M81 T5) | `//gbc:recv ref` cannot pin the receiver of a `//gbc:shared arc` type ("passed by value"); expvar's `Map.Init` is written in a gbc file instead | none (M81 T5's finding) |
| translator (no corpus package yet; M81 T5) | `g.keys = g.keys[:0]` on a field reached through a lock guard yields a read-only view and is rejected; expvar's `Init` assigns `nil` | none (M81 T5's finding) |
| translator (no corpus package yet; M81 T5) | `var m = new(expvar.Map).Init()` at package level is rejected (a temporary arc receiver of a receiver-returning method is bound only inside functions since T5) | none (M81 T5's finding) |
| translator (no corpus package yet; M81 T6) | a plain-Go method calling its function-typed receiver (`func (f Func) Value() any { return f() }`) lowers to a `mut` receiver; calling a copy (`g := f; g()`) keeps it shared | none (M81 T6's finding) |
| checker diagnostics (M81 T6) | the static-function conversion errors (0081 4 (a), e.g. `expvar.Func` of a capturing literal) are reported in the `send` category | none (M81 T6's finding) |
| translator (no corpus package yet; M81 T1) | a returned view compared with nil (`idx.Bytes() == nil`) is rejected | none (M81 T1's finding) |
| translator (no corpus package yet; M81 T3) | `reflect.Value.Interface()`'s result passed to a `ref[any]` parameter is borrowed again ("references to references"); html/template uses a gbc-tagged `marshalValue` | none (M81 T3's finding) |
| translator (no corpus package yet; M81 T4) | `return c` of a value not used afterwards still needs `//gbc:clone` (html/template's `escapeText`) | none (M81 T4's finding) |
| translator (no corpus package yet; M82 T6) | a named function with an interface parameter, passed to a library callback parameter that lends it (e.g. `image.RegisterFormat`'s decode) and also used as a value elsewhere (stored in a map of a program func type, bound to a local), fails with "cannot dereference interface reference" in funcAdapterRepair's adapter; related to M99's "also used as a function value" row above. An unlanded draft fix (branch `lane-d-wip`, `wip/maint-callbacks.patch`, fixture `wip/lib_callback_value_func.go`) changes the parameter modes of stored and passed functions and may break programs that translate today (e.g. http handlers in maps), so it needs a design | decided: "Human decisions of 2026-12-11" (C) (M82's finding; progress/M82-image.md Blockers) |

**Other unowned blockers:**
- **reflect (M92's close-out):** the reflect API gaps the decoders
  reach after M92 (toml, mapstructure, go-querystring) are owned by
  queued M106, not M108; listed in docs/ecosystem.md "M92 re-run".
- **x/mod/modfile `print.go:98`** (and 222 more): the syntax-tree types
  do not implement `Expr`, because `(*Comments).Comment()` returns its
  receiver (inferred `mut[Comments]`) and modfile writes through the
  result; `//gbc:result ref` (0077) gives only a shared borrow.
  **Decided, won't do** ("Human decisions of 2026-12-11" (B)): no `mut`
  form of interface-method results; modfile and zip stay needs-hints.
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
- **stdlib follow-ups found by M99 (not translator work; listed so
  they are not lost):** `fmt.Appendf` (x/mod `sumdb/tlog/note.go:38`,
  M99 T11's test); `log`'s entries through the slog bridge after
  `SetDefault` carry no source where Go gives one when `log` had
  `Lshortfile`/`Llongfile` (PC 0; docs/limitations.md);
  `slog.NewLogLogger` (needs an owning `log.Logger`).
- **stdlib follow-ups found by M81 (not translator work; listed so
  they are not lost):** `runtime.ReadMemStats` leaves `HeapAlloc` and
  `Sys` zero (the allocator does not record freed sizes;
  docs/limitations.md); html/template's handle API (the `New` method,
  `Lookup`, `Templates`: 0080 d5 (A), handles on `//gbc:shared arc`)
  and `Funcs` in html/ and text/template (0080 d8, needs M79's
  `reflect.Func`) are `//gbc:unsupported`; `AddParseTree` and the
  `Tree` field wait for M104's `text/template/parse`; a
  `strings.Builder` cannot be a template's writer (`&sb` rejected as
  an `io.Writer`; docs/limitations.md).
- **stdlib follow-ups found by M82 (not translator work; listed so
  they are not lost):** PNG decoding runs at ~0.53x Go's and JPEG
  decoding at ~0.67x (bench/image, docs/performance.md "image codecs
  and draw"; not profiled: inflating for PNG, the bit buffer read
  through a separate byte buffer and per-block copies for progressive
  JPEG); a performance task, not translator work.
- blackfriday/go-md2man (needs-hints): `*string` locals
  (`block.go:654`), named functions used as values, `Node` pointer
  identity in a shared tree (hints plus M97 T4).

## Human decisions of 2026-12-11
The human's review of the delegated defaults
(gbc_lanes/review-answers.md). Each becomes a design amendment or task
when M108 is planned; none is implemented yet.

- **(A) Capturing closures as hooks** (the `google/uuid` tests row,
  `timeNow` with `monTime`): a function hook (0074 decision 4, M98 T4)
  may hold a function literal whose captures are moved in and are
  thread-safe to transfer; a literal with borrowed captures stays
  rejected. To become an amendment to 0074 and a task.
- **(B) No `mut` result form for interface methods** (the modfile
  `print.go:98` entry under "Other unowned blockers"): interface methods
  keep `//gbc:result ref` (read-only) only. Decided, won't do: modfile
  and zip stay needs-hints.
- **(C) Functions passed to a library callback and also used as a
  value** (the M82 T6 row, and M99's "also used as a function value"
  row): design an adapter approach instead of changing the function's
  parameter modes. The `lane-d-wip` draft is dropped.
- **(D) Not asked:** M105's state in `main` and older M52/M41 items;
  re-check them when M108 is planned.

Follow-ups from the review (accepted defaults with work attached):
- **Nil library pointers held as values (0016, maintenance of
  2026-12-10):** a struct field or package-level variable of a library
  pointer type GBC holds as a value (`stdPtr`, e.g. `*strings.Builder`)
  left nil and then used should behave as Go: box it, or panic on its
  first use. Today GBC prints 0 where Go panics (memory-safe;
  docs/limitations.md).
- **Borrowed writers beyond `bytes.Buffer` (0072 decision 7l, 0078
  decision 6 default (1)):** widen `exec.Lend` and slog's borrowing
  handlers to any borrowed `io.Writer`. Needs a design (a struct holding
  `ref[io.Writer, a]` cannot be given to another goroutine, 0051); also
  covers M81's `strings.Builder` as a template writer (stdlib follow-ups
  above).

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
