# Ecosystem corpus (M50)

M50 measures how much real Go GBC compiles from source: a fixed corpus of
modules is translated package by package (`make ecosystem`, T11) and the
blockers are counted (T12). This page records the corpus and why each
module is in it (T10, delegated to the implementer in the 2026-12-02
review; the human may change it).

## Criteria

Fixed before choosing, from the M50 plan:

* **Pure Go**: no cgo and no `unsafe` import in the module's own non-test
  files. Dependencies may have them: that is a finding, not a reason to
  exclude.
* **Permissive licence**: MIT, BSD or Apache-2.0 (MPL excluded).
* **Widely imported**: well-known direct or indirect dependencies of
  popular Go tools. This was judged from the ecosystem, not measured;
  the import counts on pkg.go.dev were not queried.
* **Small**: under about 20k lines of non-test Go (counted below with
  `wc -l` over non-test `.go` files outside `testdata`, `cmd` and
  examples).
* **Varied**: the set covers string processing, parsers, data
  structures, generics, `reflect`-based decoders (expected blockers),
  `net/http`, concurrency (`x/sync`) and pointer-linked trees.

Versions are pinned to the latest release on 2026-12-04. The pinned list
read by the harness is `ecosystem/corpus.txt`. Modules are downloaded
through the go command into the module cache, not vendored, and are not
part of `make check`.

## Corpus (28 modules)

| Module | Version | Lines | Licence | Why |
|---|---|---|---|---|
| `github.com/google/uuid` | v1.6.0 | 1323 | BSD | UUIDs; stdlib-only, bytes and encoding |
| `github.com/pkg/errors` | v0.9.1 | 503 | BSD | error wrapping with stacks; runtime.Callers |
| `github.com/pmezard/go-difflib` | v1.0.0 | 772 | BSD | line diffs (testify); slices and maps |
| `github.com/spf13/pflag` | v1.1.0 | 6511 | BSD | POSIX flags (cobra); interfaces, flag-style values |
| `github.com/BurntSushi/toml` | v1.6.0 | 5606 | MIT | TOML; reflect-based decoding (expected blocker) |
| `gopkg.in/yaml.v3` | v3.0.1 | 11285 | MIT | YAML; a large state machine plus reflect (expected blocker) |
| `github.com/fatih/color` | v1.19.0 | 889 | MIT | terminal colours; its dependencies use x/sys (dependency blocker) |
| `github.com/mitchellh/go-homedir` | v1.1.0 | 167 | MIT | home directory; os, os/exec |
| `github.com/russross/blackfriday/v2` | v2.1.0 | 7911 | BSD | Markdown; pointer-linked AST (shared ownership) |
| `github.com/julienschmidt/httprouter` | v1.3.0 | 1241 | BSD | HTTP router; radix tree of pointers, net/http |
| `github.com/sergi/go-diff` | v1.4.5 | 2529 | MIT | diff-match-patch; strings and rune slices |
| `github.com/Masterminds/semver/v3` | v3.5.0 | 1656 | MIT | semantic versions; regexp, constraints |
| `golang.org/x/mod` | v0.43.0 | 9535 | BSD | go.mod parsing, semver, zip; a large pure-Go module |
| `github.com/google/btree` | v1.1.3 | 2052 | Apache-2.0 | generic B-tree; generics and node pointers |
| `github.com/kballard/go-shellquote` | v0.0.0-20180428030007-95032a82bc51 | 261 | MIT | shell quoting; small string code |
| `github.com/oklog/ulid/v2` | v2.1.2 | 722 | Apache-2.0 | ULIDs; crypto/rand, io.Reader |
| `github.com/dustin/go-humanize` | v1.1.0 | 1311 | MIT | human-readable numbers; math/big |
| `github.com/agnivade/levenshtein` | v1.2.2 | 118 | MIT | edit distance; tight slice loops |
| `github.com/google/shlex` | v0.0.0-20191202100458-e7afc7fbc510 | 416 | Apache-2.0 | shell lexing; a state machine over runes |
| `github.com/cenkalti/backoff/v4` | v4.3.0 | 660 | MIT | retry with backoff; time, context, interfaces |
| `golang.org/x/sync` | v0.25.0 | 555 | BSD | errgroup, semaphore, singleflight; goroutines and sync |
| `github.com/mitchellh/mapstructure` | v1.5.0 | 1869 | MIT | map to struct decoding; reflect (expected blocker) |
| `github.com/samber/lo` | v1.53.0 | 11008 | MIT | generic helpers; heavy generics |
| `github.com/gorilla/mux` | v1.8.1 | 2159 | BSD | HTTP router; regexp, net/http, closures |
| `github.com/cpuguy83/go-md2man/v2` | v2.0.7 | 555 | MIT | Markdown to man; a blackfriday renderer (interface implementation in a dependency) |
| `github.com/go-logfmt/logfmt` | v0.6.1 | 859 | MIT | logfmt encoder/decoder; io, bufio, reflect for values |
| `github.com/bmatcuk/doublestar/v4` | v4.10.7 | 1915 | MIT | ** globbing; io/fs, path |
| `github.com/google/go-querystring` | v1.2.0 | 362 | BSD | struct to URL query; reflect (expected blocker) |

## Considered and excluded

| Module | Reason |
|---|---|
| `github.com/gobwas/glob`, `github.com/rogpeppe/go-internal`, `github.com/jessevdk/go-flags` | `unsafe` in the module |
| `github.com/hashicorp/errwrap` | MPL-2.0 |
| `github.com/go-playground/locales` | 468k lines (generated tables) |
| `github.com/golang/groupcache` | requires `github.com/golang/protobuf` (its blockers would dominate) |
| `github.com/davecgh/go-spew`, `github.com/google/go-cmp`, `github.com/cespare/xxhash/v2`, `github.com/tidwall/gjson` | `unsafe` in the module |
| `github.com/pelletier/go-toml/v2` | TOML is covered by `BurntSushi/toml` |
| `github.com/josharian/intern`, `github.com/kr/logfmt`, `github.com/matryer/is`, `github.com/stretchr/objx`, `github.com/kr/text`, `github.com/xrash/smetrics` | too small or too niche to add coverage the others lack |

## Harness (T11)

`make ecosystem` runs `TestEcosystem` (`internal/gosrc/ecosystem_test.go`).
It needs the network and is not part of `make check`. For each module it:

1. downloads the pinned version through the go command;
2. copies it out of the read-only module cache. A module from before
   `go.mod` (`github.com/pkg/errors` v0.9.1) gets `go mod init`;
3. runs `go mod tidy` there;
4. compiles each package from `go list ./...` (non-test files) in
   Go-source mode, as `gbc check` does, so a library package needs no
   `main`;
5. runs the module's tests under `go test` and `gbc test` and compares
   them (M52 T11, below).

The module is the main module, so its own code is compiled whole. Its
dependencies are pruned to what it reaches (T8).

Each package's status is compared with `ecosystem/manifest.txt`, and any
difference fails the run. `-update-ecosystem` rewrites the manifest.
`GBC_ECOSYSTEM_DIAGS=1` (with `-v`) prints every diagnostic. Statuses:

* `ok`: the package compiles. A `main` package must also run like Go's
  (T14).
* `wrong`: a `main` package compiles, but its output or exit status
  differs from the go-built program's.
* `needs-hints`: every error suggests a directive or a `gbc.hints`
  entry.
* `crash`: the compiler panicked. This is a bug.
* `blocked:REASON`: taken from the first error no directive fixes.
  REASON is one of:
  * `reflect`, `unsafe`, `cgo`;
  * `pkg:PATH`, a package GBC does not provide;
  * `stdlib:PKG.NAME`, a missing function;
  * a common translator rejection: `borrowing-struct`, `fmt-interface`,
    `nil-reference`, `move`, `not-addressable`, `waitgroup`,
    `global-mutation`, `reflect-setter`, `named-func-type` or
    `struct-equality` (the last two since M89 T1);
  * otherwise the diagnostic category (`translate`).

Run of 2026-12-04 (after the three fixes below), 57 packages in 28
modules:

| Status | Packages |
|---|---|
| ok | 1 (`github.com/BurntSushi/toml/internal`) |
| needs-hints | 0 |
| blocked:not-addressable | 9 |
| blocked:reflect | 8 |
| blocked:pkg:bytes | 7 |
| blocked:borrowing-struct | 6 |
| blocked:waitgroup, blocked:translate | 4 each |
| blocked:global-mutation, blocked:fmt-interface | 3 each |
| blocked:pkg:math/rand, pkg:math/rand/v2, pkg:math/big | 2 each |
| blocked:unsafe, string-bytes, pkg:container/list, pkg:archive/zip, nil-reference, errors-as | 1 each |

The runs found three compiler bugs. Each is fixed with a regression
test (progress/maintenance.md, 2026-12-04):

* a translator crash on a mutex region that reads a map entry
  (`fatih/color`);
* a `//gbc:clone` suggested above a type or signature line
  (`BurntSushi/toml`);
* a `//gbc:result borrows(x)` suggested where the directive check
  rejects it (`oklog/ulid`, `sergi/go-diff`).

`gbc translate -w` had inserted those suggestions, and the directive
check then rejected them.

T12 aggregates every error, not just the first, into the blocker
report.

## M98 re-run (globals written after start-up, 2026-12-11)

**T4 (hooks), partial run.** `GBC_ECOSYSTEM=1 GBC_ECOSYSTEM_DIAGS=1 go
test ./internal/gosrc -run
'TestEcosystem$/modules/github.com_(google_uuid|samber_lo)$' -count=1
-v` on lane f with T4 (manifest edited by hand for the four lines).

**T7, the round's close.** Full re-run `GBC_ECOSYSTEM=1
GBC_ECOSYSTEM_DIAGS=1 go test ./internal/gosrc -run 'TestEcosystem$'
-count=1 -v -update-ecosystem` on main 82c37219 (T1-T6 and T4), then
`make ecosystem` against the rewritten manifest (ok). Statuses before
are the manifest before M98:

| Package | Before | After | Next blocker (cause) | Owner |
|---|---|---|---|---|
| `samber/lo/internal/xtime` | blocked:global-mutation | **ok** | none (`clock` is a hook with its own lock, 0074 decision 4) | done |
| `samber/lo` | blocked:global-mutation | blocked:translate | all its errors are in `golang.org/x/text` v0.22.0: `cases` Transformer modes (`map.go`: `gbc.hints` `//gbc:param` entries for `Transformer.Transform`/`SpanningTransformer.Span`), `unicode/norm` borrowing structs (`input.go`, `iter.go:257` `Iter.multiSeg` compared with nil), `internal/language/parse.go`, `language/match.go` | no plan (x/text) |
| `samber/lo/it` | blocked:global-mutation | blocked:translate | `it/seq.go:929`, `1064`, `1072`, `1117`, `type_manipulation.go:21`: lo's functions used as values need `//gbc:param ... =own` (suggestions); then x/text as lo | no plan (x/text) |
| `google/uuid` | blocked:translate | **needs-hints** | five sub-slice returns need `//gbc:clone` (`marshal.go:13`, `28`, `node.go:67`, `89`, `null.go:63`); with them (scratch copy, T4 WIP): `null.go:86`/`107` "cannot move out of package-level variable jsonNull" in a two-value return (`//gbc:clone` on the statement does not help), then `net.Interfaces` is not provided | no plan (jsonNull: translator gap), M99 (`net.Interfaces`) |
| `mitchellh/go-homedir` | needs-hints | **ok** | none (T1: a guarded package-level string returned is copied, `homedir.go:29`); tests still blocked:translate | done |
| `russross/blackfriday/v2` tests | blocked:global-mutation | needs-hints | the package's own `Node` field `//gbc:clone` suggestions | as the package |
| `golang.org/x/mod/zip` tests | blocked:global-mutation | blocked:translate | modfile's borrowing `Line`/`LineBlock` (`print.go:150`-`160`, field `//gbc:clone` suggestions), as the package | as modfile |
| `bmatcuk/doublestar/v4` tests | blocked:global-mutation | blocked:stdlib:os.DirFS | `os.DirFS` not provided (`doublestar_test.go:513`), then a `view[int]` compared with nil (`517`) | M99 (os coverage), no plan |

M98 moves two packages to ok (xtime, homedir) and uuid to needs-hints;
lo and lo/it now stop at golang.org/x/text, which no plan owns.

## M92 re-run (reflect build-then-store, 2026-12-11)

After T1-T4 (`MutValue.Take`, anchors for built values, helpers
returning `MutValue[a]`, in-place-or-new variables): `GBC_ECOSYSTEM=1
GBC_ECOSYSTEM_DIAGS=1 go test ./internal/gosrc -run
'TestEcosystem$/modules/(github.com_(BurntSushi_toml|mitchellh_mapstructure|google_go-querystring|spf13_pflag)|gopkg.in_yaml.v3|golang.org_x_sync)$'
-count=1 -v` on main 4f8aae03. No status of the M92 targets changed (as
0075 "Corpus impact" expected, M92 unblocks none by itself); the one
changed line of `ecosystem/manifest.txt`, edited by hand, is
`golang.org/x/sync/syncmap` tests `blocked:reflect-setter` ->
`needs-hints` (`map_bench_test.go:24`,
`reflect.New(t).Interface().(mapInterface)`, now the owned `any`;
next: `map_reference_test.go:100` `m.dirty` needs `//gbc:locked`).

| Package | Before | After | reflect-setter errors left | Next blocker | Owner |
|---|---|---|---|---|---|
| `BurntSushi/toml` (and `cmd/toml-test-decoder`, `cmd/toml-test-encoder`, `cmd/tomlv`, `internal/toml-test`, `ossfuzz` through it) | `blocked:reflect-setter` (own and tests) | unchanged | `indirect` (`decode.go:608`) returns `v.Addr()` (`611`) for `TextUnmarshaler`/`Unmarshaler` targets, so it is not a one-parameter helper; `rvalue` (`597`) and the `SetMapIndex` of `unifyMap` (`381`, `rvkey` reached through `indirect`) follow from it. unifyMap's `rvval`, B5 `encode.go:684` and B6 `unifySliceArray` translate | `Value.Addr` with pointer-method calls through `Interface()`, then borrowing structs `parser`/`field` (`parse.go:32`/`69`/`486`, `type_fields.go:233`, `decode.go:308`: field `//gbc:clone` suggestions), the receiver compared with nil (`lex.go:1173`), `fieldCache` mutated | M106 (Addr: open question), M97 suggestions (needs-hints once the field directives are added), M98, no plan (`lex.go:1173`) |
| `mitchellh/mapstructure` | `blocked:reflect-setter` (own and tests) | unchanged | `decodeMap` passing `val` and `valMap` to one function (`818`, then `811`, `838`-`898`, `974`/`987` in `decodeMapFromStruct`), `decodeBasic` (`524`/`537`), B7 `Set`/`SetMapIndex` from Values not built here (`561`, `1000`-`1012`, `1074`, `1228`), `dataVal = reflect.Zero(...)` in an outer block (`551`), `mval` used after it was stored (`1253`, Go shares the map). `decodeSlice`, `decodePtr`, `decodeArray`, `dereferencePtrToStructIfNeeded`, `currentKey`/`currentVal`, `nilValue`, B8 translate | `reflect.MapOf`/`SliceOf`/`ArrayOf` (`810`, `979`, `1083`, `1160`), `MapKeys`, `AssignableTo`, `Convert`; tests `reflect.DeepEqual` | M106; across-function in-place-or-new and B7 cloning: no plan (0075 unresolved questions) |
| `google/go-querystring/query` | `blocked:reflect-setter` (own and tests) | unchanged | `encode.go:193` `sv = reflect.New(...)` assigned to a read-only `sv` of an outer block (0075 decision 4's function-scope anchor, not implemented in T2) | then `var embedded []reflect.Value` (`152`), `Type.Implements` (`189`) | no plan (the read-only anchor: a follow-up of M92 T2's default), M106 |
| `gopkg.in/yaml.v3` | `blocked:reflect-setter` (own and tests) | unchanged | not an M92 target: `prepare`/`fieldByIndex` (helpers whose result is not reached from one parameter), `settableValueOf` (returns a value it builds), B7 `Set` from Values, `out = reflect.MakeMap` in an outer block, encoder `ValueOf` of non-pointers | borrowing structs `yaml_parser_t`/`yaml_event_t` (field `//gbc:clone` suggestions) | M97 suggestions, then no plan |
| `spf13/pflag` | `blocked:reflect-setter`, tests `blocked:global-mutation` | unchanged | `text.go:24` `Set` from another Value (B7, needs `//gbc:clone`) | as before | no plan (B7, 0075 decision 7) |

## M97 re-runs (borrowing-struct shapes)

**T3, field `//gbc:clone` and converging suggestions (2026-12-10).**
Re-run of the four modules after T1-T2 (`GBC_ECOSYSTEM=1
GBC_ECOSYSTEM_DIAGS=1 go test ./internal/gosrc -run
'TestEcosystem$/modules/(github.com_russross_blackfriday_v2|gopkg.in_yaml.v3|golang.org_x_mod|github.com_cpuguy83_go-md2man_v2)$'
-count=1 -v`); the six changed lines of `ecosystem/manifest.txt` edited
by hand. Every borrowing-struct rejection now names the field
directive (`add //gbc:clone above field Node.Literal (node.go:123)`, or
the `gbc.hints` line in a dependency), so the packages whose only
errors were those are needs-hints. Next blockers measured with the
suggestions applied (`gbc translate -w` on scratch copies, or `gbc
translate -hints` for go-md2man):

| Package | Before | After | Hints needed | Next blocker (first error) | Owner |
|---|---|---|---|---|---|
| `russross/blackfriday/v2` | blocked:borrowing-struct | needs-hints | fields `Node.Literal`, `Node.content`, `reference.link`, `reference.title`; 15 statement `//gbc:clone` (sub-slices passed to `p.block`/`p.inline`, `return out[a:b+1]`) | `block.go:654`: a `*string` local assigned a string (`cannot use strings.TrimSpace(...) as *string`); then `nil` as `mut[*string]` (685), a named function also used as a value (725), pointer identity `p.oldTip != ...` (`markdown.go:236`), inlineParser function values (286-306), `mut[Node]` stored as `*Node` (`node.go:177`: the linked tree needs `//gbc:shared` + `//gbc:weak`); 45 errors | M97 T4 (identity); shared tree: hints + the weak-field assignment fix (0073 bugs); `*string` and function values: no plan |
| `cpuguy83/go-md2man/v2`, `/md2man` | blocked:borrowing-struct | needs-hints | `gbc.hints`: the four blackfriday fields, `method Renderer.RenderNode //gbc:mut` | blackfriday's own errors above (16 of its statement clones cannot be hints) | as blackfriday |
| `gopkg.in/yaml.v3` | blocked:borrowing-struct | blocked:reflect-setter | fields `yaml_event_t.anchor`, `yaml_event_t.tag`, `yaml_parser_t.stem_comment`, `yaml_comment_t.foot` | all 32 remaining errors are reflect setters (`decode.go:406` `prepare` returns a set `reflect.Value`) | M92 |
| `x/mod/modfile` | blocked:borrowing-struct | needs-hints | fields `Line.Token`, `LineBlock.Token`, `Comments.Before`; statement `stmt.Line = lines` (`rule.go:1855`, a `[]*Line`) | `rule.go:1226`, `work.go:270`: `write prev, ok := need[r.Mod.Path] as a statement of its own to copy the entry` (a comma-ok map read of a non-Copy struct in an `if` header) | no plan (translator gap; maintenance candidate) |
| `x/mod/zip` | blocked:borrowing-struct | needs-hints | modfile's | modfile's, then `zip.go:922` (the same comma-ok map read) | as modfile |

`gbc translate -w` on modfile converges: 52 suggestions before T2
(above uses, asked for again on every run), 4 after, none on a second
run. The shared `*Line` handles as `Expr` values expected after the
copies were not reached: the comma-ok reads come first.

**T6, library borrowing structs as fields (2026-12-11).** `GBC_ECOSYSTEM=1
GBC_ECOSYSTEM_DIAGS=1 go test ./internal/gosrc -run
'TestEcosystem$/modules/github.com_google_shlex$' -count=1 -v`; the shlex
line of `ecosystem/manifest.txt` edited by hand. `Tokenizer` (`input
bufio.Reader`, `shlex.go:171`) is now `Tokenizer[a]` with
`NewTokenizer[a](r ref[io.Reader, a]) Tokenizer[a]` (M94 T12's
`(*Lexer)(p)` conversion had landed).

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `google/shlex` | blocked:translate | blocked:borrowing-struct | `shlex.go:147`: `NewTokenizer returns a Tokenizer by value in GBC (Tokenizer borrows): keep its result in one variable` (`return (*Lexer)(NewTokenizer(r))`: a conversion of a borrowing struct returned by value to `type Lexer Tokenizer`; then `(*Tokenizer)(l)` at `:154`) | no plan (0073 decision 4: 0052 T3's `type S T` rule for borrowing structs) |

**T7, a struct literal storing the receiver, lent to callbacks
(2026-12-11).** `GBC_ECOSYSTEM=1 GBC_ECOSYSTEM_DIAGS=1 go test
./internal/gosrc -run 'TestEcosystem$/modules/golang.org_x_mod$' -count=1
-v`; two lines of `ecosystem/manifest.txt` edited by hand. storage's
`memTx` is now `memTx[a]` (`m ref[Mem, a]`), and `ReadOnly`/`ReadWrite`
take `f func(context.Context, Transaction[_]) error` in `Mem` and in the
`Storage` interface.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `x/mod/sumdb/storage` | blocked:translate | blocked:translate | `mem.go:41`, `mem.go:65`: `cannot move captured variable tx out of a borrowing closure (it may be called again)`: the retry loop hands the same `tx` to `f` in every iteration, and the `Transaction[_]` value takes the box (`ReadWrite` also reads `tx.writes` after the call); then Go's "the caller holds the lock" (`tx.m.table` read under `ReadOnly`'s lock); `test.go` (`TestStorage`) has its own (`err` moved at line 32, `t` borrowed mutably twice) | no plan for the move (lending an interface value from a borrowed box is not a GBC form); the lock: M98 (0074) |
| `x/mod/sumdb`, `x/mod/gosumcheck` | blocked:translate | blocked:translate | unchanged after the T8 fix below (T7 first made `tileReader` borrow through `c.tileReader.c = c`, an assignment, and both read blocked:borrowing-struct; the rule now applies to struct literals only) | as before |

**T5, the address of a local of a shared type (2026-12-11).** google/btree
v1.1.3 on a scratch copy of the module cache (test files removed), `gbc
translate .` with `//gbc:shared` above `copyOnWriteContext[T]` (what a
`type copyOnWriteContext //gbc:shared` hint gives); without the hint the
manifest status (blocked:borrowing-struct) is unchanged, so the
manifest is not edited.

| Package | Before | After (with the hint) | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `google/btree` | blocked:borrowing-struct | still blocked (needs-hints, then translate errors) | `Clone`'s `&cow1`, `&cow2` now translate (handles); first `//gbc:guards freelist` on `FreeListG.mu` (`btree_generic.go:90`); then generic types through the translator's helpers (`FreeListG[T]`'s guarded struct declared without `T`, `:93`; `Clone`'s box helper of `BTreeG[T]`, `:635`), methods through a generic shared handle (`cow.Borrow().newNode undefined`, `:240`), `items[T]` truncations as views (`:187-205`), zero values of `T` (`:244`), `mut` methods through shared nodes (`:284`); goroutine use of shared nodes after `Clone` not reached | no plan (generic helpers: translator gaps) |

**T8, the round's close (2026-12-11).** Full re-run `GBC_ECOSYSTEM=1
GBC_ECOSYSTEM_DIAGS=1 go test ./internal/gosrc -run 'TestEcosystem$'
-count=1 -v -update-ecosystem` (ok), then `make ecosystem` against the
rewritten manifest (ok). The first full re-run found a T7 regression
(the receiver rule caught assignments: blackfriday and go-md2man
needs-hints -> blocked:borrowing-struct, gorilla/mux and sumdb moved
too), fixed as a maintenance commit (progress/maintenance.md
2026-12-11) before the manifest was rewritten; go-logfmt's tests moved
from blocked:borrowing-struct to blocked:reflect. M97's packages
(before: the M96 re-run; a package counts as unblocked only at ok or
needs-hints):

| Package | Before (M96) | After (M97) | Next blocker (cause) | Owner |
|---|---|---|---|---|
| `google/btree` | blocked:borrowing-struct | blocked:borrowing-struct (with the `//gbc:shared` hint: needs `//gbc:guards`, then translate errors) | generic types through the translator's helpers, methods through a generic shared handle (T5 above) | no plan |
| `gopkg.in/yaml.v3` | blocked:borrowing-struct | blocked:reflect-setter | reflect setters (`decode.go:406`) after four field hints | M92 |
| `russross/blackfriday/v2` | blocked:borrowing-struct | **needs-hints** | with the hints: a `*string` local (`block.go:654`), function values, pointer identity of `Node`s (a shared tree) | no plan (shared tree: hints + M97 T4) |
| `cpuguy83/go-md2man/v2`, `/md2man` | blocked:borrowing-struct | **needs-hints** | blackfriday's own errors | as blackfriday |
| `x/mod/modfile` | blocked:borrowing-struct | **needs-hints** | `v, ok := m[k]` of a non-Copy struct in an `if` header (`rule.go:1226`) | no plan (plan change request, T3) |
| `x/mod/zip` | blocked:borrowing-struct | **needs-hints** | modfile's, then the same comma-ok read (`zip.go:922`) | as modfile |
| `x/mod/sumdb/storage` | blocked:translate (the B6 struct-literal error) | blocked:translate | the retry loop moves `tx` into the `Transaction[_]` value each iteration (`mem.go:41`, `65`); then the held-lock read | no plan; M98 (0074) for the lock |
| `google/shlex` | blocked:translate | blocked:borrowing-struct | `(*Lexer)(NewTokenizer(r))`, a conversion of a borrowing struct returned by value (`shlex.go:147`) | no plan |

Five of the eight are unblocked (needs-hints); yaml.v3 moved to its
reflect blocker (M92); btree, sumdb/storage and shlex reach later
shapes.

**Maintenance fix, comma-ok map reads in `if` headers (2026-12-11).**
`if v, ok := m[k]; C {` of an entry GBC does not copy implicitly now
moves the init into a block before the `if` and clones the entry there
(docs/design/0016-translator.md, "Repairs"), so modfile's `rule.go:1226`
and `work.go:270` and zip's `zip.go:922` translate. Measured on a
scratch copy of x/mod v0.43.0 (test files removed; on main b6ffe0a4,
after M97 T5-T8) with `gbc translate -w` applying T3's suggestions (six
`//gbc:clone` lines):

| Package | Status (manifest) | Next blocker (first error) | Owner |
|---|---|---|---|
| `x/mod/modfile` | needs-hints (unchanged) | `print.go:98` and 222 more: the syntax-tree types do not implement `Expr`, because `(*Comments).Comment()` returns its receiver (inferred `func() mut[Comments]`) while the interface method's result is an owned `*Comments`; `//gbc:result ref` on `Expr.Comment` (0077) gives `ref[Comments]`, but modfile writes through the result, and an interface method returning a mutable borrow of its receiver has no directive | no plan (decision needed: a `mut` form of `//gbc:result` on interface methods) |
| `x/mod/zip` | needs-hints (unchanged) | modfile's, then `zip.go:53`: `go/version` is not a GBC standard-library package; then zip's own: range copies of `File`/`*File` elements (`zip.go:280`, 449, 563, 692), `io.LimitedReader{R: rc, N: ...}` over an owned `io.ReadCloser` (553, 890), `append(dst, omitted...)` of `FileError` (384) | M77 T4 (`go/version`); the rest no plan |

## M94 re-runs (translator corpus gaps, round 4)

**T20, close-out (2026-12-10).** Full corpus run on lane a at main
be89b857 (`GBC_ECOSYSTEM=1 GBC_ECOSYSTEM_DIAGS=1 go test ./internal/gosrc
-run 'TestEcosystem$' -count=1 -v -update-ecosystem`, 57 packages in 28
modules), then `make ecosystem` against the manifest: both pass, and
the rewrite left `ecosystem/manifest.txt` unchanged (each task had
already edited its changed lines). Against the manifest M94 started from
(main 87bdfef3, after M96's triage):

| Status | 2026-12-09 (87bdfef3) | 2026-12-10 (M94 close) |
|---|---|---|
| ok | 4 | 10 |
| needs-hints | 3 | 7 |
| blocked:translate | 25 | 18 |
| blocked:reflect-setter | 8 | 9 |
| blocked:borrowing-struct | 7 | 7 |
| blocked:global-mutation | 3 | 3 |
| blocked:struct-equality | 0 | 1 |
| blocked:nil-value | 1 | 1 |
| blocked:unsafe | 1 | 1 |
| blocked:stdlib:flag.Usage, pkg:database/sql/driver, pkg:crypto/ed25519, named-func-type, append-copy | 1 each | 0 |

The run reports 1147 distinct error lines (file, line, message; `sort
-u` over the `-v` output, module paths normalized), 654 outside tests
(M96: 1249 and 748). Two changes are other plans': oklog/ulid/v2
(`pkg:database/sql/driver` -> `translate`, M80) and sumdb/note
(`pkg:crypto/ed25519` -> `translate`, M76).

Every package M94 targets (M96's 23 plus the 5 folded in on
2026-12-09, and lo/it), before and after. A package counts as unblocked
only at ok or needs-hints: 10 of 29 (semaphore was already needs-hints;
with its `//gbc:locked mu` hint it is ok since T5). The needs-hints
packages' remaining suggestions are `//gbc:unsupported`, `//gbc:take` or
`//gbc:clone` directives, which change what the program does where they
apply (the hint text says how).

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `x/mod/internal/lazyregexp` | blocked:translate | ok | — | — |
| `x/mod/module` | blocked:translate, tests blocked | ok, tests:same | — | — |
| `x/mod/sumdb/dirhash` | blocked:translate, tests blocked | ok, tests:same | — | — |
| `Masterminds/semver/v3` | blocked:translate | ok, tests blocked:reflect | tests: `collection_test.go:43` `reflect.DeepEqual` | no plan |
| `x/sync/syncmap` | blocked:translate | ok, tests blocked:reflect-setter | tests: `map_bench_test.go:24` `reflect.New`, `map_reference_test.go:100` (`//gbc:locked mu`) | no plan |
| `samber/lo/internal/constraints` | blocked:translate | ok | — | — |
| `mitchellh/go-homedir` | blocked:translate | needs-hints | `homedir.go:29` moves `homedirCache` out from behind `RLock` (suggests `//gbc:take`/`//gbc:clone`); tests: `homedir_test.go:13` | no plan |
| `x/mod/sumdb/tlog` | blocked:translate | needs-hints, tests blocked:nil-value | `note.go:38`/`90` `fmt.Appendf` (`//gbc:unsupported`), `note.go:133` and `tlog.go:90` sub-slices (`//gbc:clone`) | no plan |
| `dustin/go-humanize` | blocked:translate | needs-hints | `bigbytes.go:174` `fmt.Sscanf` (`//gbc:unsupported`); tests: `comma_test.go:157`, `testing/quick` | no plan |
| `dustin/go-humanize/english` | blocked:translate | needs-hints, tests needs-hints | go-humanize's `fmt.Sscanf` | no plan |
| `x/sync/semaphore` | needs-hints | needs-hints (ok with the hint) | tests: errgroup (below), `semaphore_bench_test.go:118`, `semaphore_test.go:205` | no plan |
| `x/mod/sumdb` | blocked:translate | blocked:translate | `client.go:487` `checkRecord`'s `&c.tileReader` (called only after `Do`, but no helper; progress M94 plan change request), `client.go:505` `tileReader.Height` through `r.c`, then `initWork`'s `c.tileReader.c = c` (a self-reference) and `Lookup`'s `return nil, err` of `init()`'s borrowed error | no plan |
| `x/mod/gosumcheck` | blocked:stdlib:flag.Usage | blocked:translate | modfile `work.go:314` (`LineBlock` borrowing struct), sumdb (above); then its own `main.go:79`+ | M97; no plan |
| `x/sync/errgroup` | blocked:translate | blocked:translate | `errgroup.go:57`/`58` `g.cancel`, a func field the `Do` literal calls and `WithContext` sets | no plan (func-typed fields shared across goroutines) |
| `x/sync/singleflight` | blocked:translate | blocked:translate | `singleflight.go:96`/`127` `c, ok := g.m[key]` copying a map entry | no plan |
| `google/shlex` | blocked:translate | blocked:translate | `shlex.go:154` `(*Tokenizer)(l)` of a borrowing type (`bufio.Reader` of a borrowed reader) | no plan (borrowing struct) |
| `gorilla/mux` | blocked:translate | blocked:translate | `middleware.go:25` an owning `MiddlewareFunc` copied out of a slice; `http.HandlerFunc` (M99 T3), routes in maps | no plan; M99 |
| `julienschmidt/httprouter` | blocked:translate | blocked:translate | `router.go:121` `Params` returned from a borrow, `router.go:188` `*Router` as `http.Handler`, `FileSystem`/`FileServer` | no plan; M99 |
| `bmatcuk/doublestar/v4` | blocked:translate | blocked:translate | `glob.go:176` a view assigned to `[]string`, `globwalk.go:221` `ref[fs.DirEntry]` stored owned, `utils.go:121` `os.DirFS` | no plan; M99 |
| `spf13/pflag` | blocked:translate | blocked:reflect-setter, tests blocked:global-mutation | `text.go:24` `reflect.Value.Set` from another `Value` | no plan |
| `pmezard/go-difflib/difflib` | blocked:translate | blocked:struct-equality | `difflib.go:130`/`141` `&a == &m.a` (pointer identity) | no plan |
| `BurntSushi/toml/internal/tag` | blocked:translate | blocked:nil-value | `rm.go:82`/`107` `nil` as a `time.Location` value | no plan |
| `oklog/ulid/v2/cmd/ulid` | blocked:nil-value | blocked:translate | `main.go:45`-`51` `formatFunc` reassigned, `main.go:70` `*rand.Rand` as `io.Reader`, ulid's and getopt's own errors | no plan |
| `cenkalti/backoff/v4` | blocked:named-func-type | blocked:translate | `ticker.go:49` `go t.run(...)` with a borrowed receiver, `ticker.go:60` `defer close(...)` | no plan |
| `sergi/go-diff/diffmatchpatch` | blocked:append-copy | blocked:translate | `diff.go:386`/`387`, `602`-`605` sub-slices as owned `[]rune`, `patch.go:162` | no plan |
| `pkg/errors` | blocked:translate | blocked:translate | `errors.go:127`+ `fmt.State` in `Format` methods, `go113.go:37` `Unwrap` of a borrow as an owned `error` | no plan |
| `agnivade/levenshtein` | blocked:translate | blocked:translate, tests needs-hints | `levenshtein.go:92`/`95` writes `x[j]` while the view `y := x[1:]` lives | no plan |
| `samber/lo/parallel` | blocked:translate | blocked:translate | `slice.go:15`/`56` goroutines writing disjoint `result[_i]` | no plan |
| `samber/lo/it` | blocked:global-mutation | blocked:global-mutation | `lo/internal/xtime`'s `clock` global (M98), `lo.IsNotEmpty` as a function value (`//gbc:param v=own`) | M98 |

**T1, `sync.Once` (2026-12-09).** Full corpus run
(`GBC_ECOSYSTEM=1 GBC_ECOSYSTEM_DIAGS=1 go test ./internal/gosrc -run
'TestEcosystem$' -count=1 -v -update-ecosystem`): two statuses changed.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `x/mod/internal/lazyregexp` | blocked:translate | ok | (none; tests:none) | — |
| `x/mod/module` | blocked:translate | blocked:translate | `module.go:313`: cannot move captured variable err out of a borrowing closure: a deferred closure wrapping the named result (`err = &InvalidPathError{..., Err: err}`) | no plan |
| `x/mod/sumdb` | blocked:translate | blocked:translate | `client.go:176`/`179`: `SetTileHeight` reads and writes `c.tileHeight`, which `initOnce.Do(c.initWork)` sets, before the first `Do` (rejected by 0072 1 under every option); then helpers called both from `initWork` and after `init()` (`mergeLatest`, `checkTrees`, `checkRecord`, `tileCacheKey`) read the group, and `tileReader` points back to the client | M94 T2 (sumdb's `initWork`); the pre-`Do` setter needs a design decision |
| `x/mod/gosumcheck` | blocked:stdlib:flag.Usage | blocked:translate | sumdb's errors above now come first (translation of the dependency); `flag.Usage` (M94 T9) after them | M94 T2, T9 |
| `x/sync/errgroup` | blocked:translate | blocked:translate | `errgroup.go:57`: `Wait` reads `g.cancel` and `g.err` after `g.wg.Wait()`, not after a `Do` (`cancel` joins the group: the `Do` literal calls it) | M94 T2 (0072 1c) |
| `cenkalti/backoff/v4` | blocked:named-func-type | unchanged | `OperationWithData[T]` first; its `stopOnce.Do(func() { close(t.stop) })` shape now translates (fixture `once_fields`) | M94 T11 |

**T2, reads before `Do` (0072 1c) and nil channels (2026-12-09).**
Re-run of the three modules (`GBC_ECOSYSTEM=1 GBC_ECOSYSTEM_DIAGS=1 go
test ./internal/gosrc -run
'TestEcosystem$/modules/(golang.org_x_sync|golang.org_x_mod|github.com_cenkalti_backoff_v4)$'
-count=1 -v`) and a full run against the manifest: no status changed.

| Package | Status | Next blocker (first error) | Owner |
|---|---|---|---|
| `x/sync/errgroup` | blocked:translate | `errgroup.go:57`/`58`: `Wait` calls `g.cancel`, which joins the once group (the `Do` literal calls it) and which `WithContext`'s literal sets, so it is not zero before `Do`; `60`: `return g.err` is a pre-`Do` read kept past the statement (`g.cancel(g.err)` at 58 now goes through `Peek`): 0072's example accepts it under (C), but GBC can return it only as a borrow of the group or as a clone, and `error` is not cloneable (decision needed, progress M94). After them: `cancel func(error)` holds a `context.CancelCauseFunc` (an owning closure) in a field shared by goroutines; `g.err = err` in the `Do` literal moves a captured variable (`//gbc:take`); `defer g.done()` in the goroutine moves the arc handle `g` | no plan (func-typed fields shared across goroutines; error values returned from a shared struct) |
| `x/mod/sumdb` | blocked:translate | `client.go:179`: `SetTileHeight` writes `c.tileHeight` before the first `Do` (its read at 176 now goes through `Peek`) | the human's decision (plan "Plan changes", 2026-12-09) |
| | | then `mergeLatest`, `mergeLatestMem`, `checkTrees`, called from `initWork` (the `Do` function), read `c.name`, `c.verifiers`, `c.tileReader`: rejected (they run before `Do` returns; passing the group to such helpers is not done), and `checkRecord` passes `&c.tileReader`, a borrow past the statement, to `tlog.TileHashReader`; `initWork` sets `c.tileReader.c = c` (a pointer back to the client) | no plan |
| `x/mod/gosumcheck` | blocked:translate | sumdb's errors above | as sumdb |
| `cenkalti/backoff/v4` | blocked:named-func-type | unchanged: `OperationWithData[T]` first | M94 T11 |

**T3, `*big.Int` globals (0072 decision 2, 2026-12-09).** Full corpus
run (`GBC_ECOSYSTEM=1 GBC_ECOSYSTEM_DIAGS=1 go test ./internal/gosrc
-run 'TestEcosystem$' -count=1 -v -update-ecosystem`): only
go-humanize's two packages changed.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `dustin/go-humanize` | blocked:translate, tests blocked:translate | needs-hints, tests blocked:translate | `bigbytes.go:174`: `fmt.Sscanf` is not supported (suggests `//gbc:unsupported "uses fmt.Sscanf"` on `ParseBigBytes`); tests: `comma_test.go:157` `value = value.Mul(...)` assigns a borrow of `value` to itself, `ftoa_test.go:11` imports `testing/quick` | no plan (fmt scanning; testing/quick) |
| `dustin/go-humanize/english` | blocked:translate, tests blocked:translate | needs-hints, tests needs-hints | go-humanize's `fmt.Sscanf` (it imports go-humanize) | as go-humanize |

**T4, gorilla/mux's inferred `//gbc:result` (0072 decision 3,
2026-12-09).** Full corpus run (same command, `-update-ecosystem`): no
status changed. `gorilla/mux` stays blocked:translate (tests
blocked:reflect), now with 35 errors in the package instead of the one
`route.go:149` directive error. `Route.Name` reports its store in the
checker's words (`route.go:156`, `158`: cannot use r (type mut[Route])
as type *Route in assignment / return statement). First error:
`middleware.go:25`, an owning `MiddlewareFunc` copied out of a slice by
`for _, mw := range mwf` (no plan); then `http.HandlerFunc` (M99 T3),
`*http.Request` borrows passed to `Route.Match` (`middleware.go:63`,
`mux.go:198`), non-cloneable `[]*Route` and `matcher` copies
(`mux.go:117`, `376`-`400`), routes stored in maps they reach (0072
"Unresolved questions": M97 or shared handles).

**T5, x/sync/semaphore's `//gbc:locked` helper (0072 decision 4,
2026-12-09).** Full corpus run (same command): no status changed. The
corpus run applies no directives, so `x/sync/semaphore` stays
`needs-hints` (its two errors suggest `//gbc:locked mu` on
`notifyWaiters`). With that directive added to a copy of x/sync v0.25.0,
`gbc check ./semaphore` reports no error (before the fix:
`semaphore.go:153` `s.waiters undefined`), so the package is `ok` with
the hint. Its tests stay blocked: errgroup's `g.cancel`/`g.err` (M94
T23 and errgroup's func field), `semaphore_bench_test.go:118` (a
`//gbc:param ctx=ref` pin on `Acquire`), `semaphore_test.go:205`
(`wg.Add(int(n))` not just before the go statements it counts; no
plan).

**T6, type aliases, `uintptr`, constraint interfaces in unions (0072
decision 6, 2026-12-10).** Re-run of the two modules (`GBC_ECOSYSTEM=1
GBC_ECOSYSTEM_DIAGS=1 go test ./internal/gosrc -run
'TestEcosystem$/modules/(golang.org_x_sync|github.com_samber_lo)$'
-count=1 -v`); the two changed lines edited in `ecosystem/manifest.txt`
(a subset run does not rewrite it).

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `x/sync/syncmap` | blocked:translate | ok, tests blocked:reflect-setter | the package is only `type Map = sync.Map`, removed with its import; `sync.Map` itself is reached by importers (M94 T7). Tests: `map_bench_test.go:24` `reflect.New` outside `Value.Set`; `map_reference_test.go:100` `m.dirty` relocking `m.mu` (suggests `//gbc:locked mu`) | M94 T7 for importers; tests no plan |
| `samber/lo/internal/constraints` | blocked:translate | ok (tests: none) | — | — |
| `samber/lo/it` | blocked:global-mutation | unchanged | `seq.go:688` `buf = buf[:0]` owned and re-sliced | M94 T8 |
| `samber/lo/parallel` | blocked:translate | unchanged | `make([]R, n)` of a type parameter (N5) | M94 T15 (0072 decision 9) |

**T16, `errors.As` forwarders (0072 decision 10 (A), 2026-12-10).**
Re-run of pkg/errors (same command, `-run
'TestEcosystem$/modules/github.com_pkg_errors$'`): no status changed.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `pkg/errors` | blocked:translate | unchanged | `go113.go:31` `As` translates (a generic forwarder); `errors.go:127`+ `fmt.State` in its `Format` methods (`fmt.Formatter`, 0070 unresolved), `go113.go:37` `Unwrap` returning `stderrors.Unwrap(err)` (a borrow) as an owned `error` | no plan |

**T17, `runtime.Caller` and `runtime.FuncForPC` (0072 decision 11,
2026-12-10).** Re-run of oklog/ulid (same command, `-run
'TestEcosystem$/modules/github.com_oklog_ulid_v2$'`): no status changed.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `oklog/ulid/v2/cmd/ulid` | blocked:translate | unchanged | getopt's `var.go:33`/`37` `runtime.Caller(0)`/`FuncForPC` translate; `main.go:45`-`51` `formatFunc` reassigned, `main.go:70` `*rand.Rand` as `io.Reader`, ulid's own errors (`ulid.go:110`+), getopt's `bool.go:34` `&p` as `any`, `enum.go:16` `sync.Mutex`, `generic.go:57` (no plan) | no plan |

**T18, in-place delete, insert and truncation (0072 decision 12 (B),
2026-12-10).** Re-run of go-diff (same command, `-run
'TestEcosystem$/modules/github.com_sergi_go-diff$'`); its line edited in
`ecosystem/manifest.txt`. Every decision-12 error (`diff.go:65`, `250`,
`852`, `1050`, `patch.go:460`, `548`) is gone, and `bigpatch :=
patches[x]` before the delete moves the element out.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `sergi/go-diff/diffmatchpatch` | blocked:append-copy, tests blocked:unsafe | blocked:translate, tests blocked:unsafe | `diff.go:386`/`387` sub-slices `runes1a`.. passed to `diffMainRunes`'s owned `[]rune` parameters; `diff.go:602`-`605` sub-slices assigned to owned `[]rune` locals; `patch.go:162` `diffs` (a borrow) into `PatchMake`'s `...interface{}`; then, in a copy of splice outside the package, its `copy(slice[i:], slice[j:])` within one slice is a borrow error (not reached in the package yet); tests: go-spew's `unsafe`, testify's `reflect.DeepEqual` | no plan |

**T7, `sync.Map` (0072 decision 5 (B), 2026-12-10).** Re-run of
x/sync and x/mod (`GBC_ECOSYSTEM=1 GBC_ECOSYSTEM_DIAGS=1 go test
./internal/gosrc -run
'TestEcosystem$/modules/(golang.org_x_sync|golang.org_x_mod)$' -count=1
-v`): no status changed, and no `sync.Map` diagnostic is left in either
module.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `x/sync/syncmap` | ok, tests blocked:reflect-setter | unchanged | tests: `map_bench_test.go:24` `reflect.New` outside `Value.Set`; `map_reference_test.go:100` `m.dirty` relocking `m.mu` (`//gbc:locked mu`) | no plan |
| `x/mod/sumdb` | blocked:translate | unchanged | `client.go:179` `c.tileHeight` written outside `Do` (`SetTileHeight`), then `c.name`/`c.verifiers`/`c.tileReader` read in helpers `Do`'s function calls (`client.go:321`-`487`); `cache.go`'s `parCache` (`sync.Map` of `*cacheEntry`) reports nothing at this stage | M94 T22, T24 |
**T8, slices re-sliced from themselves (0072 decision 8, 2026-12-10).**
Re-run of levenshtein, samber/lo and x/mod (same command, `-run
'TestEcosystem$/modules/(github.com_agnivade_levenshtein|github.com_samber_lo|golang.org_x_mod)$'`):
no status changed.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `agnivade/levenshtein` | blocked:translate | unchanged | N2 and `trimLongestCommonSuffix` translate; `levenshtein.go:92`/`95` write `x[j]` while `y := x[1:]` (an overlapping view) is still used | no plan |
| `samber/lo/it` | blocked:global-mutation | unchanged | `seq.go:688` translates; `lo/internal/xtime`'s `clock` global modified after initialization, then `lo.IsNotEmpty`/`HasKey`/`FromPtr` used as function values (`//gbc:param ... own` hints, `seq.go:929`) | no plan (M98 for globals) |
| `x/mod/sumdb/tlog` | blocked:translate | unchanged | `subTreeHash`, `leafProof`, `treeProof` translate; `note.go:38` `fmt.Appendf`, `note.go:133` sub-slices of `msg` stored, `tlog.go:90` `h1[:0]` passed to `hash.Hash.Sum`, `tlog.go:104` `[32]byte` as `Hash` | M94 T12 (7g); others no plan |

**T9, `flag.Usage`, `io.LimitReader`, tuple returns into interfaces
(0072 decision 7a, b, k, 2026-12-10).** Re-run of x/mod (same command,
`-run 'TestEcosystem$/modules/golang.org_x_mod$'`): no status changed.
gosumcheck's own `main.go`, checked against a stub `sumdb` (its real
dependencies fail first), no longer reports `flag.Usage` or
`io.LimitReader`.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `x/mod/gosumcheck` | blocked:translate | unchanged | its dependencies first: sumdb (`client.go:179`, then `321`-`487`: M94 T22, T24) and modfile (`print.go:150`, `read.go:48`: `Line`/`Comments` borrowing structs, no plan); then its own `main.go:79`/`81` (`out` used after it is moved into `log.Fatalf`'s arguments), `main.go:106` (a goroutine literal capturing the loop's `line` and `errs`), `main.go:182` (`http.DefaultClient.Timeout` written, a package-level variable of `net/http`) | M94 T22, T24; others no plan |
| `x/mod/sumdb/dirhash` | blocked:translate | unchanged | `hash.go:76`'s `return os.Open(...)` into `io.ReadCloser` translates; next `hash.go:76` (`osOpen` captures `dir` and `prefix` as an owning closure) and `hash.go:123` (`*zip.File` copied out of `z.Reader.File`) | M94 T19 (0072 decision 13, after T14) |

**T10, nil and stored function parameters (0072 decision 7c, d,
2026-12-10).** Re-run of the two modules (`GBC_ECOSYSTEM=1
GBC_ECOSYSTEM_DIAGS=1 go test ./internal/gosrc -run
'TestEcosystem$/modules/(github.com_oklog_ulid_v2|github.com_pmezard_go-difflib)$'
-count=1 -v`); the two changed lines edited in `ecosystem/manifest.txt`.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `pmezard/go-difflib/difflib` | blocked:translate | blocked:struct-equality, tests blocked:reflect | `isJunk` stored in `SequenceMatcher` translates; `difflib.go:130`/`141`: `&a == &m.a` (pointer identity of the sequences); tests: `reflect.DeepEqual` | no plan |
| `oklog/ulid/v2/cmd/ulid` | blocked:nil-value | blocked:translate | `Getopt(args, nil)` translates; `main.go:45`-`51` `formatFunc` assigned in each `switch` case ("a recursive closure must be assigned once"), `main.go:70` `mathrand.New(...)` as an `io.Reader` (`Read` has a `mut` receiver); then ulid's own errors (`ulid.go:110`-`606`: `MonotonicReader` through a shared reference, `defaultEntropy`, `id[:]` returned) and getopt v2's (`option` missing `Count`, `&p` into `any`, `sync.Mutex`, pointer map keys); `runtime.Caller` (T17) is not reached | no plan (getopt, ulid); M94 T17 |

**T11, generic defined function types and functions as `cfunc` (0072
decision 7e, f, 2026-12-10).** Re-run of the two modules (same command,
`-run 'TestEcosystem$/modules/(github.com_cenkalti_backoff_v4|github.com_Masterminds_semver_v3)$'`);
the two changed lines edited in `ecosystem/manifest.txt`.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `Masterminds/semver/v3` | blocked:translate | ok, tests blocked:reflect | `constraintOps` (`map[string]cfunc` of named functions, `ref` pointer parameters) translates; `version.go`'s `database/sql/driver` use translates (M80). Tests: `collection_test.go:43` `reflect.DeepEqual` | no plan (tests) |
| `cenkalti/backoff/v4` | blocked:named-func-type | blocked:translate, tests blocked:translate | `OperationWithData[T]`, `RetryWithData`'s inference and `withEmptyData` translate; `ticker.go:49` `go t.run(...)` with a borrowed receiver, `ticker.go:60` `defer close(...)`. Tests: `context_test.go:16` interface `!=`, `exponential_test.go:158` `Clock != SystemClock`, `retry_test.go:133` an owning closure capturing a borrowed `func` parameter, `retry_test.go:203`/`217` borrowed errors into `t.Errorf` | no plan |

**T12, defined arrays, pointer conversions, `Unwrap` assertions, moving
assertions (0072 decision 7g-j, 2026-12-10).** Re-run of four modules
(same command, `-run
'TestEcosystem$/modules/(golang.org_x_mod|github.com_google_shlex|golang.org_x_sync|github.com_BurntSushi_toml)$'`);
the changed line edited in `ecosystem/manifest.txt`.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `x/mod/sumdb/tlog` | blocked:translate | unchanged | `tlog.go:104` (`[32]byte` as `Hash`) translates; `note.go:38`/`90` `fmt.Appendf`, `note.go:133` `msg[:i+1]` stored | no plan |
| `google/shlex` | blocked:translate | unchanged | `NewLexer`'s `(*Lexer)(NewTokenizer(r))` translates; `shlex.go:154` `(*Tokenizer)(l)` of a borrowing type (`Tokenizer` keeps the `bufio.Reader` of a borrowed reader, `shlex.go:171`/`180`) | no plan (borrowing struct) |
| `x/sync/singleflight` | blocked:translate | unchanged | `panicError.Unwrap` translates; `singleflight.go:96`/`127` `c, ok := g.m[key]` (a map entry copied, "write ... as a statement of its own"), tests: `wg.Add`/`Done` shapes, captured counters | no plan |
| `BurntSushi/toml/internal/tag` | blocked:translate | blocked:nil-value | `typed[i] = Add(...).(map[string]any)` translates; `rm.go:82`/`107` `nil` as a `time.Location` value | no plan |

**T13, `exec.Cmd` borrowing a buffer, `copy` from a string, values with
pointer-receiver `String` in interfaces (0072 decision 7l-n,
2026-12-10).** Re-run of three modules (same command, `-run
'TestEcosystem$/modules/(github.com_mitchellh_go-homedir|github.com_julienschmidt_httprouter|github.com_spf13_pflag)$'`);
the changed line edited in `ecosystem/manifest.txt`.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `mitchellh/go-homedir` | blocked:translate | unchanged | `cmd.Stdout = &stdout` translates; `homedir.go:29` moves `homedirCache` out from behind `RLock`; tests: `homedir_test.go:13` an owning closure capturing a borrowed `key` | no plan |
| `julienschmidt/httprouter` | blocked:translate | unchanged | `bufApp`'s `copy(*buf, s[:w])` translates; `router.go:121` `Params` returned from a borrow, `router.go:188` `*Router` as `http.Handler`, `router.go:282`/`296`/`301` `http.HandlerFunc`, `FileSystem`, `FileServer` not provided, `tree.go:125`+ `*node` children assigned to borrows | no plan |
| `spf13/pflag` | blocked:translate | blocked:reflect-setter | `ipNetConv`'s `*n` as `interface{}` translates; `text.go:24` `reflect.Value.Set` from another `Value`; tests: blocked:global-mutation | no plan |

**T14, closures lent to parameters of defined function types (0072
decision 7o, 2026-12-10).** Re-run of doublestar (same command, `-run
'TestEcosystem$/modules/github.com_bmatcuk_doublestar_v4$'`): no status
changed.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `bmatcuk/doublestar/v4` | blocked:translate | unchanged | `globwalk.go:118` (a `GlobWalkFunc` literal capturing `g`) translates; `glob.go:176` `sortAndRemoveDups(...)` returns a view assigned to a `[]string`, `globwalk.go:221` `d` (`ref[fs.DirEntry]`) stored as an owned `fs.DirEntry`, `utils.go:121` `os.DirFS` not provided (M99) | no plan; M99 |

**T15, zero values and copies of a type parameter (0072 decision 9
(B), `zeroable`, 2026-12-10).** Re-run of samber/lo (same command,
`-run 'TestEcosystem$/modules/github.com_samber_lo$'`): no status
changed.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `samber/lo/parallel` | blocked:translate | unchanged | `make([]R, n)`, `var z T` and the range copies of `T` translate (`R zeroable`, `T copyable`); `slice.go:15`/`56` goroutines writing `result[_i]` ("cannot borrow result as mutable more than once at a time": disjoint elements written from goroutines), then `slice.go:76`/`96` `GroupBy`/`PartitionBy` calling that `Map` ("func literal does not match inferred type"; not seen with a `Map` without goroutines, so tied to its `go` statement) | no plan |

**T19, dirhash: an index map and closures lent through `Hash` (0072
decision 13 (A), 2026-12-10).** Re-run of x/mod (same command, `-run
'TestEcosystem$/modules/golang.org_x_mod$'`); dirhash's line edited in
`ecosystem/manifest.txt`, no other x/mod status changed.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `x/mod/sumdb/dirhash` | blocked:translate, tests blocked:translate | ok, tests ok (`tests:same`) | — (`zfiles` is a map of indexes into `z.File`; `osOpen` and `zipOpen` borrow, lent to `hash`'s `open`) | — |

**T21, a deferred closure wrapping the named error result (plan change
from T1, 2026-12-10).** Re-run of x/mod (same command, `-run
'TestEcosystem$/modules/golang.org_x_mod$'`); module's line edited in
`ecosystem/manifest.txt`, no other x/mod status changed.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `x/mod/module` | blocked:translate, tests blocked:translate | ok, tests ok (`tests:same`) | — (`module.go:313`'s `err = &InvalidPathError{..., Err: err}` takes `err` and puts it back) | — |
| `x/mod/gosumcheck` | blocked:translate | unchanged | its dependencies: sumdb (`client.go:179` `SetTileHeight`, `321`-`487` helpers reading the group) and modfile (`work.go:314`, `LineBlock` borrowing struct); then its own `main.go:79`+ | M94 T22, T24; M97 (modfile) |

**T22, writes of once-guarded fields through an exclusive borrow (0072
1d, the human's, 2026-12-10).** Re-run of x/mod (same command, `-run
'TestEcosystem$/modules/golang.org_x_mod$'`): no status changed.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `x/mod/sumdb` | blocked:translate | unchanged | `client.go:179` (`SetTileHeight`) translates (`c.initOnce.GetMut().tileHeight`); `client.go:321`-`487` helpers `mergeLatest`/`mergeLatestMem`/`checkTrees` reading `c.name`, `c.verifiers`, `c.tileReader` (T24); new: `client.go:505` `tileReader.Height`'s `return r.c.tileHeight`, a non-dominated read of a field 1d writes (no longer a `Peek` read: it is not zero before `Do`) | M94 T24; 505 no plan (Plan change requests) |
| `x/mod/gosumcheck` | blocked:translate | unchanged | sumdb (above), modfile (`work.go:314`, M97) | M94 T24; M97 |

**T23, a read before `Do` returned as a borrow of the receiver (0072
1e, the human's, 2026-12-10).** Re-run of x/sync (same command, `-run
'TestEcosystem$/modules/golang.org_x_sync$'`): no status changed.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `x/sync/errgroup` | blocked:translate | unchanged | `errgroup.go:60` `return g.err` translates (`Wait() ref[error]`, `&g.errOnce.Peek().err`); `errgroup.go:57`/`58` `g.cancel`, which the `Do` literal calls (so it joins the group) and `WithContext`'s literal sets, read in `Wait` with no dominating `Do`; then the `cancel func(error)` field itself (an owning `context.CancelCauseFunc` called through the shared group from goroutines), `defer g.done()` moving the arc handle `g`; tests: `errgroup_test.go:235`/`240` `&active` of a captured atomic | no plan (func-typed fields shared across goroutines) |

**T24, helpers of a `Do` function get the group (2026-12-10).** Re-run
of x/mod (same command, `-run 'TestEcosystem$/modules/golang.org_x_mod$'`):
no status changed.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `x/mod/sumdb` | blocked:translate | unchanged | `client.go:321`-`460` (`mergeLatest`, `mergeLatestMem`, `checkTrees` reading `c.name`, `c.verifiers`, `c.tileReader`) translate (a `ref[G]` group parameter); `client.go:487` `checkRecord`'s `&c.tileReader`, a pre-`Do` read borrowed past the statement (`checkRecord` is only called after `Do`, from `Lookup`'s closure, but no `Do` dominates inside it); `client.go:505` `tileReader.Height`'s `r.c.tileHeight` (an interface method of `tlog.TileReader` reached through the pointer back to the client, which cannot be passed the group); then `initWork`'s `c.tileReader.c = c` (a self-reference) and `Lookup`'s `return nil, err` of `init()`'s borrowed error | no plan (self-reference; methods only called after `Do` that read the group through no dominating `Do`; errors returned out of a shared struct) |
| `x/mod/gosumcheck` | blocked:translate | unchanged | modfile (`work.go:314`, M97), then sumdb (above) | M97; no plan |

## M82 re-runs (image)

**T1 decision 5 (a `//gbc:unsupported` library call is a translate
error, 2026-12-10).** Full corpus run (`GBC_ECOSYSTEM=1
GBC_ECOSYSTEM_DIAGS=1 go test ./internal/gosrc -run 'TestEcosystem$'
-count=1 -v -update-ecosystem`, on main 90192b15): no package got worse,
and no diagnostic names an unsupported library function. Three statuses
improved, from main's commits since the manifest's last refresh (the
decision can only reject more):

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `mitchellh/go-homedir` | blocked:translate | needs-hints | `homedir.go:29`: moving `homedirCache` out from behind its RLock guard (hint: `//gbc:clone`); tests: an owning closure capturing `key` (`ref[string]`) | no plan |
| `x/mod/sumdb/tlog` | blocked:translate (tests: translate) | needs-hints (tests: nil-value) | `note.go:38`, `:90`: `fmt.Appendf` (hint: `//gbc:unsupported`); `note.go:133`, `tlog.go:90`: sub-slices assigned as owned slices (hint: `//gbc:clone`) | no plan |
| `agnivade/levenshtein` (tests) | tests:blocked:translate | tests:needs-hints | `levenshtein_test.go:145`, `:150`: the benchmark's other implementations (`arbovm.Distance`, `dgryski.Levenshtein`) undefined (hint: `//gbc:unsupported` on `BenchmarkAll`) | no plan |

## M80 re-runs (database/sql)

**T1, `database/sql/driver` (2026-12-10).** Full corpus run
(`GBC_ECOSYSTEM=1 GBC_ECOSYSTEM_DIAGS=1 go test ./internal/gosrc -run
'TestEcosystem$' -count=1 -v -update-ecosystem`): one status changed.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `oklog/ulid/v2` | blocked:pkg:database/sql/driver | blocked:translate | `ulid.go:110`: `New` type-switches its `io.Reader` parameter to `MonotonicReader` and calls the mutating `MonotonicRead` through the borrowed interface; then `ulid.go:135`, the package-level `defaultEntropy io.Reader` made by a function literal; `ulid.go:137`/`606`, `LockedMonotonicReader` embedding `MonotonicReader` beside its mutex; `ulid.go:270`, `id[:]` returned as `[]byte`; `ulid.go:555`, `return id.MarshalBinary()` (a `([]byte, error)` call returned as `(driver.Value, error)`, which GBC's type check rejects: `cannot use []uint8 value as driver.Value in return statement`); `ulid.go:579`/`588`, a `bufio.Reader` over a borrowed reader stored in an owned interface field | no plan (translator gaps; the tuple return is a candidate for M94's successor) |
| `Masterminds/semver/v3` | blocked:translate | unchanged | `constraints.go:208`: functions with pointer parameters as the defined type `cfunc` in a map literal. Its `database/sql/driver` use (`Version.Value`, `Version.Scan`) now translates: `version.go` and `collection.go` alone check clean | M94 |

**T7, all of `database/sql` (2026-12-10).** Re-run of the two modules
(`GBC_ECOSYSTEM=1 GBC_ECOSYSTEM_DIAGS=1 go test ./internal/gosrc -run
'TestEcosystem$/modules/(github.com_oklog_ulid_v2|github.com_Masterminds_semver_v3)$'
-count=1 -v`): no status changed; `ecosystem/manifest.txt` unchanged.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `oklog/ulid/v2` | blocked:translate | unchanged | `ulid.go:110`: `MonotonicRead` called through the borrowed `io.Reader` type-switched to `MonotonicReader`; then `ulid.go:135` (`defaultEntropy` from a function literal), `137`/`606` (`LockedMonotonicReader` embedding `MonotonicReader` beside its mutex), `270` (`id[:]` returned), `579`/`588` (a `bufio.Reader` over a borrowed reader in an owned field). `ulid.go:555`'s `return id.MarshalBinary()` as `(driver.Value, error)` no longer appears; `Value` and `Scan` (its `database/sql` shapes) translate. Tests: `ulid_test.go:121` `MustParse` as a function value | no plan (translator gaps) |
| `oklog/ulid/v2/cmd/ulid` | blocked:translate | unchanged | `main.go:45`-`51`: `formatFunc` assigned in each `switch` case ("a recursive closure must be assigned once"); `main.go:70` `mathrand.New(...)` as an `io.Reader`; then ulid's own errors and getopt v2's (`var.go:99` `option` missing `Count`) | no plan |
| `Masterminds/semver/v3` | ok, tests blocked:reflect | unchanged | tests: `collection_test.go:43` `reflect.DeepEqual`; its `Version.Value`/`Version.Scan` translate against the full `database/sql` | no plan (tests) |

## M99 re-runs (os, net, net/http, log/slog coverage)

**T1 (net address values, 2026-12-10).** `GBC_ECOSYSTEM=1 go test
./internal/gosrc -run
'TestEcosystem$/modules/github.com_(spf13_pflag|mitchellh_mapstructure)$'`
(with `GBC_ECOSYSTEM_DIAGS=1`). Neither package reports a `net` error
any more (`ParseCIDR`, `IPNet`, `IPv4Mask`, `IP.UnmarshalText` through
`encoding.TextUnmarshaler` resolve); both statuses are unchanged and
the manifest is not edited.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `spf13/pflag` | blocked:reflect-setter, tests blocked:global-mutation | unchanged | `text.go:24` `reflect.Value.Set` from another `Value` (the only error in its own code); tests: `export_test.go:18`/`23` `CommandLine` and `Usage` written after initialization, `reflect.DeepEqual` in the flag, ipmask and string-to-string tests, `golangflag_test.go:158` a `flag.String` handle used other than as `*got` | M92 (reflect setters); tests: M98 (globals written after start), M79 (`reflect.DeepEqual`) |
| `mitchellh/mapstructure` | blocked:reflect-setter (own and tests) | unchanged | `decode_hooks.go:83` settable and read-only `reflect.Value`s declared together, then `reflect.New`/`MakeMap`/`MakeSlice` results navigated and set, `reflect.MapOf`/`SliceOf`/`ArrayOf` | M92 (reflect build-then-store), M106 (`MapOf`/`SliceOf`/`ArrayOf`) |

**T2 (net.Interfaces, 2026-12-10).** `GBC_ECOSYSTEM=1
GBC_ECOSYSTEM_DIAGS=1 go test ./internal/gosrc -run
'TestEcosystem$/modules/github.com_google_uuid$'`: `node_net.go` no
longer reports a `net` error (`net.Interfaces`, `Interface.HardwareAddr`
resolve); the status is unchanged and the manifest is not edited.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `google/uuid` | blocked:translate, tests blocked:reflect | unchanged | `node.go:12` cannot tell what `nodeMu` protects (package variables `ifname`, `nodeID`, `interfaces`, `clockSeq`, `rander` written in callees under `nodeMu`/`timeMu`); behind it, `node_net.go:29` returns `ifs.HardwareAddr` from the package-level cache ("cannot move out of ifs.HardwareAddr, which is behind a reference": GBC copies it with `//gbc:clone` where Go shares it; the named-to-unnamed `[]byte` result itself translates, maintenance 2026-12-10) | M98 |

**T3 (thread-safe HandlerFunc, 2026-12-10).** `GBC_ECOSYSTEM=1
GBC_ECOSYSTEM_DIAGS=1 go test ./internal/gosrc -run
'TestEcosystem$/modules/github.com_(julienschmidt_httprouter|gorilla_mux)$'`:
neither reports an `http.HandlerFunc` error any more; both statuses
are unchanged and the manifest is not edited.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `julienschmidt/httprouter` | blocked:translate, tests blocked:reflect | unchanged | `router.go:121` `ParamsFromContext` returns a `Params` borrowed from the context as owned; `router.go:188` `Router.ServeHTTP` writes its receiver (not an `http.Handler`); `router.go:273` `req.WithContext(...)` assigned to the borrowed request; `router.go:296`/`301` `http.FileSystem`/`FileServer` (T8); `router.go:310` `recover()` called from a helper; `tree.go:125` the radix tree's `*node` children as borrowed `mut[node]`/`ref[node]` locals | no plan (translator: context values, request replacement, tree of pointers); T8 (`FileServer`) |
| `gorilla/mux` | blocked:translate, tests blocked:reflect | unchanged | `middleware.go:25` a `MiddlewareFunc` (owning closure) copied out of a slice in a range; `middleware.go:51` a middleware closure capturing the borrowed `next` handler; `middleware.go:63`/`mux.go:198` `*http.Request` passed as `mut[*http.Request]`; `mux.go:117` `matcher` interface slice copied; `mux.go:200` `requestWithVars(...)` replacing the request; `mux.go:394` `Router.ServeHTTP` writes its receiver | no plan (translator: middleware chains of owned handlers, request replacement) |

**T5 (links, DirFS, CopyFS, 2026-12-11).** `GBC_ECOSYSTEM=1
GBC_ECOSYSTEM_DIAGS=1 go test ./internal/gosrc -run
'TestEcosystem$/modules/github.com_bmatcuk_doublestar_v4$'`: `os.DirFS`
resolves in the package (`utils.go:121`) and in its tests
(`doublestar_test.go:513`); the tests' status moves on and the manifest
line is edited by hand.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `bmatcuk/doublestar/v4` | blocked:translate, tests blocked:stdlib:os.DirFS | blocked:translate, tests **blocked:nil-value** | package: `glob.go:176` `sortAndRemoveDups(...)` returns a view assigned to a `[]string`, `globwalk.go:221` `d` (`ref[fs.DirEntry]`) stored as an owned `fs.DirEntry`; tests: `doublestar_test.go:517`/`575`/`656` a `view[int]` compared with nil, `588` `%v` of a `[]GlobOption` (functions), `646`/`834` a non-copyable `MatchTest` copied out of a range | no plan (translator) |

**T6 (file serving, 2026-12-11).** `GBC_ECOSYSTEM=1
GBC_ECOSYSTEM_DIAGS=1 go test ./internal/gosrc -run
'TestEcosystem$/modules/github.com_julienschmidt_httprouter$'`:
`ServeFiles` (`router.go:296`/`301`, `http.FileSystem` and
`http.FileServer`) no longer reports an error; the status is unchanged
and the manifest is not edited.

| Package | Before | After | Next blocker (first error) | Owner |
|---|---|---|---|---|
| `julienschmidt/httprouter` | blocked:translate, tests blocked:reflect | unchanged | `router.go:121` `ParamsFromContext` returns a `Params` borrowed from the context as owned; `router.go:188` `Router.ServeHTTP` writes its receiver (not an `http.Handler`); `router.go:273` `req.WithContext(...)` assigned to the borrowed request; `router.go:275`/`305` a `ref[http.ResponseWriter]` passed where a `mut` is needed; `router.go:310` `recover()` called from a helper; `router.go:380` `w`/`req` passed to the owned parameters of `recv`; `tree.go:125`+ the radix tree's `*node` children as borrowed `mut[node]`/`ref[node]` locals; tests: `reflect.DeepEqual` | no plan (translator: context values, request replacement, tree of pointers); M79 (`DeepEqual`) |

**T15 (close-out, full re-run, 2026-12-11).** `GBC_ECOSYSTEM=1
GBC_ECOSYSTEM_DIAGS=1 go test ./internal/gosrc -run 'TestEcosystem$'
-count=1 -v -update-ecosystem` on main ef5ad950 plus T15's members
(lane b): 57 packages in 28 modules, PASS; `-update-ecosystem` left
`ecosystem/manifest.txt` unchanged (12 ok, 12 needs-hints, 18
blocked:translate, 10 blocked:reflect-setter, 2 blocked:borrowing-struct,
1 each blocked:unsafe, struct-equality, nil-value). No package reports a
missing `os`, `net`, `net/http` or `log/slog` member any more, and none
uses a member T15 puts out of scope.

| Package | Status (package, tests) | Next blocker (first error) | Owner |
|---|---|---|---|
| `spf13/pflag` | blocked:reflect-setter, tests blocked:global-mutation | `text.go:24` `reflect.Value.Set` from another `Value`; tests: `export_test.go:18`/`23` `CommandLine` and `Usage` written after initialization | M92 follow-up (reflect setters); tests: M98 |
| `mitchellh/mapstructure` | blocked:reflect-setter (own and tests) | `mapstructure.go:524` `reflect.Value.Set` from a `Value` that is also set; `551` `reflect.Zero`'s result assigned to an outer `dataVal`; tests: `decode_hooks_test.go:30` `reflect.ValueOf` of a non-pointer set | M92 follow-up, M106 |
| `google/uuid` | needs-hints, tests blocked:reflect | `marshal.go:13`/`28`, `node.go:67`/`89` sub-slices returned as `[]byte` (each with a `//gbc:clone` hint); tests: `reflect.DeepEqual` | hints; M79 (`DeepEqual`) |
| `julienschmidt/httprouter` | blocked:translate, tests blocked:reflect | `router.go:121` `ParamsFromContext` returns a borrowed `Params`; `188` `Router.ServeHTTP` writes its receiver; `273` `req.WithContext(...)` assigned to the borrowed request; `275` a `ref[http.ResponseWriter]` passed as `mut`; tests: `reflect.DeepEqual`, `router_test.go:85` a captured flag changed while used | no plan (translator); M79 |
| `gorilla/mux` | blocked:translate, tests blocked:reflect | `middleware.go:25` a `MiddlewareFunc` copied out of a slice; `51` a middleware closure capturing the borrowed `next`; `63` `*http.Request` passed as `mut[*http.Request]`; tests: `reflect.DeepEqual` | no plan (translator) |
| `bmatcuk/doublestar/v4` | blocked:translate, tests blocked:nil-value | `glob.go:176` a view assigned to a `[]string`; `globwalk.go:221` a `ref[fs.DirEntry]` stored as an owned `fs.DirEntry`; tests: `doublestar_test.go:517` a `view[int]` compared with nil | no plan (translator) |
| `golang.org/x/mod` (11 packages: 3 ok with tests same, `lazyregexp` ok, 3 needs-hints, 4 blocked:translate) | unchanged | `sumdb/client.go:487`/`505` fields set by `initOnce.Do` read before or outside it; `sumdb/note/note.go:259` sub-slice stored as `[]byte` (hint); `sumdb/storage/mem.go:41` a captured `tx` moved out of a borrowing closure; `sumdb/tlog/note.go:38` `fmt.Appendf`; `modfile/print.go:150` `Line` borrows (hint); `gosumcheck` through `sumdb`; tests of `zip`: a parallel subtest capturing a range copy (`zip_test.go:415`) | no plan (translator); `fmt.Appendf`: stdlib follow-up |

## M76 re-runs (curve public-key crypto)

**T2 (crypto/ed25519, 2026-12-10).** `GBC_ECOSYSTEM=1 go test
./internal/gosrc -run 'TestEcosystem$/modules/golang.org_x_mod$'`:

| Package | Before | After | Next blocker | Owner |
|---|---|---|---|---|
| `x/mod/sumdb/note` | `blocked:pkg:crypto/ed25519` (own and tests) | `blocked:translate` (own and tests) | `note.go:259`/`309`: `key[1:]` (a sub-slice) assigned to an owned `[]byte` variable; then `note.go:318` `ed25519.NewKeyFromSeed(key)` (a `PrivateKey`) assigned to that `[]byte` variable, `417` a `Verifier` interface copied out of a slice in a range, `587` a sub-slice passed to `Verifier.Verify`'s owned parameter, `632` `append` to `hbuf[:]`; tests: `note_test.go:227` | no plan (translator shapes; the named-to-unnamed slice assignment and the range copy are M94-style gaps) |

`crypto/ed25519` itself resolves and translates for note. Other
statuses in the module changed under other lanes' work and are not
recorded here.

**T7 (testing/cryptotest, fuzzing, 2026-12-10).** Same command:
`x/mod/sumdb/note` unchanged, `blocked:translate` (own and tests),
with the same first errors (`note.go:259`/`309` `key[1:]` assigned to
an owned `[]byte` variable, `318`, `417`, `587`, `632`; tests:
`note_test.go:227` and `263` (an interface compared with `==`),
`example_test.go:67` (a package-level `struct{Reader io.Reader}`)).
None of them is in the M76 packages; owner: no plan (translator
shapes, as recorded for T2). The manifest is unchanged.

## M96 re-run (corpus triage, 2026-12-09)

Full corpus run on main be4d15a2 (after M73 math/big, M74, M75, M84,
M95 and the fixes since the M91 re-run): `GBC_ECOSYSTEM=1
GBC_ECOSYSTEM_DIAGS=1 GBC_ECOSYSTEM_REPORT=FILE go test ./internal/gosrc
-run 'TestEcosystem$' -count=1 -v -update-ecosystem`, 57 packages in 28
modules; `ecosystem/manifest.txt` rewritten from it, and `make
ecosystem` passes against it. Measurement only: no compiler change.

Only go-humanize changed:

| Package | Before (2026-12-06) | After |
|---|---|---|
| `dustin/go-humanize` | `blocked:pkg:math/big`, tests `blocked:pkg:math/big` | `blocked:translate`, tests `blocked:translate` |
| `dustin/go-humanize/english` | `blocked:pkg:math/big`, tests `blocked:pkg:math/big` | `blocked:translate`, tests `blocked:translate` |

math/big (M73) is now found, but it does not unblock go-humanize: its
20 package variables `BigKiByte = new(big.Int).Mul(...)` (and the
`bigSIExp` map of them) hold the result of a `*big.Int` method, which
GBC types as a borrow of the receiver (`mut[big.Int]`), and a global
cannot hold a borrow (`bigbytes.go:16`). `english` imports go-humanize.

Statuses, before and after:

| Status | 2026-12-06 | 2026-12-09 |
|---|---|---|
| ok | 4 | 4 |
| needs-hints | 2 | 2 |
| blocked:translate | 24 | 26 |
| blocked:reflect-setter | 8 | 8 |
| blocked:borrowing-struct | 7 | 7 |
| blocked:global-mutation | 3 | 3 |
| blocked:pkg:math/big | 2 | 0 |
| blocked:unsafe, stdlib:flag.Usage, pkg:database/sql/driver, pkg:crypto/ed25519, nil-value, named-func-type, append-copy | 1 each | 1 each |

The run reports 1249 distinct error lines (file, line, message), 748
outside tests (counted with `sort -u` over the `-v` output; M91's 928 and
550 may have been counted differently). The growth is mostly math/big's
packages now reaching translation (go-humanize: 61 errors per package).

### Triage of every blocked package

For each blocked package, the first error no directive fixes (the one
its status comes from), a cause class, and the plan that owns it.
"Later" names the next distinct causes behind it where they belong to
another plan. Paths are relative to the module.

| Package | First error (file:line) | Cause class | Owner |
|---|---|---|---|
| `google/uuid` | `node.go:12`: cannot tell what nodeMu protects: no variable is written while it is locked | package variables guarded by a mutex but written in callees (`setNodeInterface`), and read-modify-write of `nodeID`, `clockSeq`, `rander` | M98 |
| `pkg/errors` | `go113.go:31`: errors.As with a target of interface type interface{} is not supported | `errors.As` forwarded with an `any` target (needs the target type at run time) | no plan |
| `pmezard/go-difflib/difflib` | `difflib.go:109`: cannot use isJunk (type func(string) bool) as type *func(string) bool in struct literal | a func value stored in a nil-able func field (`IsJunk`); later: `&a == &m.a` pointer identity (0063, by design) | M94 |
| `spf13/pflag` | `ipnet.go:38`: storing a net.IPNet value in an interface is not supported (pointer-receiver String) | value with a pointer-receiver `String` stored in an interface; later: `reflect.Value.Set` from another Value (M92) | M94 |
| `BurntSushi/toml/internal/tag` | `add.go:33`: cannot use expression (type ref[map[string]any]) as type map[string]any in assignment | a type assertion on an owned call result (`Add(...).(map[string]any)`) yields a borrow; later: `time.Time` as `any`, `*time.Location` compared with nil | M94 |
| `mitchellh/go-homedir` | `homedir.go:106`: cannot use &stdout (type ref[bytes.Buffer]) as io.Writer value | a borrowed `*bytes.Buffer` as `exec.Cmd.Stdout` (owned interface field) | M94 |
| `julienschmidt/httprouter` | `path.go:120`: copy source (*s)[:w] (type string) is not a slice, array or view | `copy([]byte, string)`; later: `*node` children as shared pointers, `http.HandlerFunc`, `FileSystem`, `FileServer` (M99), `recover` in a named deferred function | M94 |
| `Masterminds/semver/v3` | `constraints.go:208`: cannot use constraintTildeOrEqual (type func(*semver.Version, ...)) as type semver.cfunc in map literal | functions with pointer parameters do not match a defined function type; later: `database/sql/driver` (M80) | M94 |
| `x/mod/internal/lazyregexp` | `lazyre.go:20`: sync.Once is not supported | `sync.Once`; then a mutating method value through a shared reference (`r.build`) | M94 |
| `x/mod/module` | `internal/lazyregexp/lazyre.go:20`: sync.Once is not supported | `sync.Once` (through lazyregexp) | M94 |
| `x/mod/sumdb` | `internal/lazyregexp/lazyre.go:20`: sync.Once is not supported | `sync.Once`; later: `sync.Map` (no plan), `&c.tileReader` as an owned interface, `crypto/ed25519` (M76) | M94 |
| `x/mod/sumdb/dirhash` | `hash.go:76`: cannot use *os.File value as io.ReadCloser in return statement | `*os.File` as `io.ReadCloser`; later: owning closures capturing borrowed `dir`/`prefix`, `*zip.File` copied out of a range (borrowed pointers in a slice: needs a design) | M94 |
| `x/mod/sumdb/storage` | `mem.go:35`: cannot use m (type ref[storage.Mem]) as type *storage.Mem in struct literal | a struct holding a pointer back to the receiver (`&memTx{m: m}`), a borrowing struct | M97 |
| `x/mod/sumdb/tlog` | `tlog.go:104`: cannot use sha256.Sum256(...) (type [32]uint8) as type tlog.Hash in return statement | assignability of an unnamed array to a defined array type; later: `view[Hash]` assigned to `[]Hash` | M94 |
| `dustin/go-humanize` | `bigbytes.go:16`: package-level variable BigKiByte cannot hold a borrow (type mut[big.Int]) | a global initialized from a `*big.Int` method whose result borrows its receiver | M94 |
| `dustin/go-humanize/english` | `bigbytes.go:16` (go-humanize): same | same (imports go-humanize) | M94 |
| `agnivade/levenshtein` | `levenshtein.go:65`: x is assigned a borrow (x[:lenS1+1], line 72) and an owned value | a variable that is either a new slice or a re-slice of one (owned or borrowed by path) | no plan |
| `google/shlex` | `shlex.go:147`: cannot convert NewTokenizer(...) (type *shlex.Tokenizer) to type *shlex.Lexer | pointer conversion between defined struct types; later: `bufio.Reader` as a field (M97, from M93) | M94 |
| `x/sync/errgroup` | `errgroup.go:32`: sync.Once is not supported | `sync.Once`; then `nil` as a channel value | M94 |
| `x/sync/semaphore` | `semaphore.go:88`: s.mu is locked here and s.notifyWaiters would lock it again ...: mark notifyWaiters //gbc:locked mu | a directive suggestion the harness does not count as one (its pattern wants "add //gbc:"). With `//gbc:locked mu` added by hand, the next error is `semaphore.go:153`: s.waiters undefined (type ref[semaphore.Weighted] ...) inside the locked helper | M94 (the harness pattern: a maintenance fix) |
| `x/sync/singleflight` | `singleflight.go:37`: Unwrap must return a field of its receiver | an `Unwrap` that returns a value computed from a field (`p.value.(error)`) | M94 |
| `x/sync/syncmap` | `map.go:18`: type alias is not supported by GBC | a type alias (`type Map = sync.Map`), and `sync.Map` | no plan |
| `samber/lo/internal/constraints` | `constraints.go:20`: undefined type: uintptr | `uintptr` in a constraint union; later: interfaces in unions, a type alias | no plan |
| `samber/lo/parallel` | `slice.go:9`: make([]parallel.R, n) needs zero values but element type parallel.R has none | `make([]T, n)` of a type parameter (no zero value); copies of non-copyable `T` out of a slice | no plan |
| `gorilla/mux` | `route.go:149`: //gbc:result r: r is also stored or reassigned in Name: it cannot be borrowed by the result | the translator infers `//gbc:result r` for a method that also stores its receiver in a map (`r.namedRoutes[name] = r`) and then rejects it; it is the only error reported for the package, so it hides the 42 errors the M91 run found in `mux.go` and `route.go` | M94 |
| `bmatcuk/doublestar/v4` | `globwalk.go:118`: owning closure cannot capture g (type ref[doublestar.glob]) | a callback closure (`fs.WalkDir`) capturing a borrowed receiver; later: `fs.DirEntry` reference as an owned interface, `os.DirFS` (M99) | M94 |
| `BurntSushi/toml` and 5 more (`cmd/toml-test-decoder`, `cmd/toml-test-encoder`, `cmd/tomlv`, `internal/toml-test`, `ossfuzz`) | `decode.go:364`: reflect.New's result is navigated and set | reflect build-then-store | M92 |
| `mitchellh/mapstructure` | `decode_hooks.go:83`: settable and read-only reflect.Values declared together | reflect setter shapes (then build-then-store) | M92 |
| `google/go-querystring/query` | `encode.go:193`: reflect.New outside reflect.Value.Set | reflect build-then-store | M92 |
| `gopkg.in/yaml.v3` | `apic.go:110`: yaml_event_t borrows and cannot be stored in a slice or array | borrowing struct in a slice | M97 |
| `russross/blackfriday/v2` | `block.go:200`: Node borrows and cannot be passed to or returned from a function | borrowing struct (`*Node` tree) passed to and returned from functions | M97 |
| `cpuguy83/go-md2man/v2`, `.../md2man` | `md2man/roff.go:75`: Node borrows and cannot be captured by an owning closure | borrowing struct (blackfriday `*Node`) captured by a callback closure | M97 |
| `x/mod/modfile`, `x/mod/zip` | `modfile/print.go:160`: Line borrows and cannot be stored in an interface | borrowing struct (`*Line`) stored in an interface (`Expr`) | M97 |
| `google/btree` | `btree_generic.go:140`: BTreeG borrows and cannot be passed to or returned from a function | borrowing generic struct passed to and returned from functions | M97 |
| `samber/lo`, `lo/internal/xtime`, `lo/it` | `internal/xtime/time.go:9`: package-level variable clock is modified after initialization | a package variable (`clock`) replaced after start-up (`SetClock`) | M98 |
| `fatih/color` | `x/sys/unix/ioctl_unsigned.go:72` (via `go-isatty`): unix.IoctlGetTermios uses package unsafe | `unsafe.Pointer` in `golang.org/x/sys/unix` | out of scope (unsafe) |
| `x/mod/gosumcheck` | `main.go:64`: flag.Usage is not provided by GBC's package flag | missing library variable `flag.Usage` | M94 |
| `oklog/ulid/v2` | `ulid.go:19`: cannot find package "database/sql/driver" | missing package | M80 |
| `x/mod/sumdb/note` | `note.go:178`: cannot find package "crypto/ed25519" | missing package | M76 |
| `oklog/ulid/v2/cmd/ulid` | `main.go:33`: cannot use nil (untyped nil) as func(getopt.Option) bool value | `nil` passed for a func parameter | M94 |
| `cenkalti/backoff/v4` | `retry.go:10`: reference types ... cannot be stored in a type definition | a generic defined function type (`OperationWithData[T any] func() (T, error)`); later: `sync.Once`, `defer close(c)`, `nil` channels | M94 |
| `sergi/go-diff/diffmatchpatch` | `diff.go:852`: cannot append to a view: diffs[:pointer + 1] borrows a fixed window | appending to a re-slice of a slice the function also changes (needs a design) | M94 |

Per owner (51 blocked packages):

| Owner | Packages |
|---|---|
| M94 (translator gaps) | 23: difflib, pflag, toml/internal/tag, homedir, httprouter, semver, lazyregexp, x/mod module, sumdb, dirhash, tlog, go-humanize (2), shlex, errgroup, semaphore, singleflight, gorilla/mux, doublestar, gosumcheck, ulid/cmd/ulid, backoff, go-diff |
| M92 (reflect build-then-store) | 8: toml (6), mapstructure, go-querystring |
| M97 (borrowing-struct shapes) | 8: yaml.v3, blackfriday, go-md2man (2), modfile, zip, btree, sumdb/storage |
| M98 (globals written after start-up) | 4: samber/lo (3), uuid |
| M80 (database/sql) | 1: oklog/ulid |
| M76 (crypto/TLS) | 1: sumdb/note |
| out of scope (unsafe) | 1: fatih/color |
| no plan | 5: pkg/errors, levenshtein, syncmap, lo/internal/constraints, lo/parallel |

Inside M94, `sync.Once` is the first cause of 4 packages (lazyregexp,
x/mod module, sumdb, errgroup; backoff reaches it later) and
go-humanize's borrowing `*big.Int` globals of 2; every other M94 cause
blocks one package first. M99 (os, net/http) owns no first cause, but
appears later in httprouter (`http.HandlerFunc`, `FileSystem`,
`FileServer`), doublestar (`os.DirFS`) and dirhash (`*os.File`).

Causes with no plan:

* `errors.As` with an `any` target (pkg/errors' forwarding `As`);
* a variable that is owned on one path and a re-slice on another
  (levenshtein; the same shape appears later in samber/lo/it `seq.go:688` and in golang.org/x/text `internal/language/parse.go:138`);
* type aliases and `sync.Map` (syncmap; lo/internal/constraints also
  has an alias);
* `uintptr` and interfaces in constraint unions (lo/internal/constraints);
* `make([]T, n)` of a type parameter without zero values (lo/parallel).

Harness fix (2026-12-09, maintenance): a suggestion worded "mark NAME //gbc:..." now counts as a directive fix, as "add //gbc:" does; `x/sync/semaphore` is `needs-hints` (its two errors both suggest `//gbc:locked mu`; with it added, the next error is the M94 bug above).

## M91 re-run (translator corpus gaps, round 3, 2026-12-06)

M91 (0066) fixed the bugs collected from M64-M90 (T1-T6, T8-T10) and
accepted function-pointer package-level variables (T12, 0013
amendment; the human's decision); T7 (library borrowing structs as
fields) moved to a follow-up plan. Full corpus run (`GBC_ECOSYSTEM=1
GBC_ECOSYSTEM_DIAGS=1 go test ./internal/gosrc -run 'TestEcosystem$'
-update-ecosystem`), 57 packages in 28 modules; `ecosystem/manifest.txt`
rewritten from it:

| Package | Before | After |
|---|---|---|
| `x/mod/semver` | `needs-hints`, tests `needs-hints` | `ok`, tests `same` |
| `spf13/pflag` | `blocked:named-func-type` (own and tests) | `blocked:translate` (own and tests) |
| `x/mod/sumdb` | `blocked:named-func-type` (own and tests) | `blocked:translate` (own and tests) |
| `x/mod/sumdb/tlog` | `blocked:named-func-type` (own and tests) | `blocked:translate` (own and tests) |
| `x/mod/gosumcheck` | `blocked:named-func-type` | `blocked:stdlib:flag.Usage` |
| `gorilla/mux` | `blocked:named-func-type` (own and tests) | `blocked:translate`, tests `blocked:reflect` |
| `cenkalti/backoff/v4` tests | `tests:blocked:named-func-type` | `tests:blocked:translate` |

Distinct error lines (file, line, message; `GBC_ECOSYSTEM_DIAGS=1`),
before M91, after T6 and at the end:

| Run | All | Outside tests |
|---|---|---|
| before M91 (main 8891e8c) | 893 | 483 |
| after T1-T6 | 886 | 476 |
| after M91 | 928 | 550 |

The total grows because packages blocked by methods on defined
function types (T9) and function globals (T12) now translate further:
every increase is in a file that reported nothing before (gorilla/mux
`mux.go` 0 -> 21, `route.go` 1 -> 21; x/mod `sumdb/client.go` 0 -> 12,
`sumdb/tlog/tlog.go` 1 -> 8; backoff `ticker.go` 0 -> 6). Files reached
before went down: x/sync errgroup's tests 42 -> 2 and its examples
6 -> 0 (T10), pflag's `func.go` and `bool_func.go` 7 -> 0 (T9),
dirhash 8 -> 4 (T4's `filepath.Walk`, T12's `DefaultHash`), go-diff
22 -> 16 (T2), homedir 7 -> 4, toml 56 -> 54. Every "package-level
variable ... has a function type" error is gone but getopt's
`CommandLine` (its `New` stores a capturing literal: still rejected, as
decided) and errgroup's test `Search` variables, now accepted.

What blocks the packages M91 aimed at:

* dirhash: `*os.File` as `io.ReadCloser`, closures capturing the
  borrowed `dir`/`prefix`, and the copy of `*zip.File` boxes in
  `for _, file := range z.Reader.File`.
* Masterminds/semver: `constraintOps` is accepted (filled by `init`
  with named functions); its functions take pointer parameters, which
  the translator turns into borrowed parameters, so they no longer
  match the defined type `cfunc` (a follow-up), and `database/sql/driver`.
* getopt: `CommandLine` (above); `exit = os.Exit` is accepted.
* errgroup: `sync.Once` and the owning-closure field
  `context.CancelCauseFunc`.
* shlex: T7's shapes (moved), plus `Tokenizer`/`Lexer` pointer
  conversions.
* go-diff: view-versus-slice aliasing (out of M91's scope).

## M71 re-run (compression and archives, 2026-12-06)

M71 added `compress/*`, `archive/tar` and `archive/zip`. The one corpus
package blocked on them, `golang.org/x/mod/sumdb/dirhash`
(`archive/zip`), was re-run (`GBC_ECOSYSTEM=1 go test ./internal/gosrc
-run 'TestEcosystem$/modules/golang.org_x_mod$'`):

| Package | Before | After |
|---|---|---|
| `x/mod/sumdb/dirhash` | `blocked:pkg:archive/zip` | `blocked:translate` |

Its `archive/zip` import now resolves; what still blocks it is outside
M71: `DefaultHash`, a package-level variable of function type; an
`append` of strings; `filepath.Walk`, not provided; closures capturing
borrowed parameters; and `for _, file := range z.File`, which copies
the `*zip.File` boxes (index them instead). No other status in
`golang.org/x/mod` changed.

## M72 re-run (crypto primitives, 2026-12-05)

M72 added the hashes, `hmac`, `hkdf`, `pbkdf2`, `subtle`, `aes`,
`cipher`, `des`, `rc4` and `rand` (0062). The corpus modules importing
them (`google/uuid`: `crypto/md5`, `sha1`, `rand`; `golang.org/x/mod`:
`crypto/sha256`, `ed25519`; `oklog/ulid/v2`: `crypto/rand`) were re-run
(`GBC_ECOSYSTEM=1 go test ./internal/gosrc -run
'TestEcosystem$/modules/(github.com_google_uuid|golang.org_x_mod|github.com_oklog_ulid_v2)$'`):

| Package | Before | After |
|---|---|---|
| `oklog/ulid/v2/cmd/ulid` | `blocked:pkg:crypto/rand` | `blocked:nil-value` (its import of `ulid`, blocked on `database/sql/driver`, `encoding/binary` and borrows) |

No other status changed. Their crypto imports now resolve; what still
blocks them is outside M72: `google/uuid` assigns `rand.Reader` to a
package-level variable later replaced by `SetRand` (a global modified
after initialization), `x/mod/sumdb/note` needs `crypto/ed25519`, and
`sumdb/dirhash` `archive/zip`.

## M89 re-run (translator corpus gaps, round 2, 2026-12-05)

M89 classified the corpus's translator rejections on main 25f0f78
(818 distinct package-code errors, 356 in tests; plan "Baseline") and
fixed two classes and seven bugs (docs/design/0063): named function
types become owning closure types (`type F *func(...)`), `==`/`!=` on
structs and arrays of comparable fields, constants in any order (and
the checker crash on `const (A = E(iota); B)` in `oklog/ulid/cmd/ulid`),
untyped constants in non-constant shifts typed from their context,
comma-ok assertions on a borrowed interface, `//gbc:clone` on a return
of a guarded field, and calls of function values read from
package-level containers. Full corpus run (`GBC_ECOSYSTEM=1`,
diagnostics on) on main dd48913 plus M89; `ecosystem/manifest.txt`
updated to it. Error lines in the run's output, by class:

| Class | Before | After |
|---|---|---|
| named function types (type definition, `&func` literal as `F`, `F` vs `nil`) | 65 | 1 (`time.Location` vs nil, not a function type) |
| methods on a named function type (0063: rejected, unresolved) | 0 (hidden behind the above) | 34 |
| struct/array `==` (`tlog.Hash`, `tlog.Tile`, `tlog.Tree`, `note.Signature`, `time.Time`) | 59 | 0 |
| all error lines | 2363 | 2064 |

No package became `ok`: every package the two classes blocked now
stops at a blocker 0063 leaves open. Packages whose status changed:

| Package | Before | After |
|---|---|---|
| `x/mod/sumdb/tlog` | `blocked:struct-equality` (own and tests) | `blocked:named-func-type`: `HashReaderFunc.ReadHashes`, a method on a function type |
| `x/mod/sumdb` | `blocked:translate` (own and tests) | `blocked:named-func-type` (tlog's `HashReaderFunc`) |
| `x/mod/gosumcheck` | `blocked:stdlib:flag.Usage` | `blocked:named-func-type` |
| `spf13/pflag` | `blocked:translate` (own and tests) | `blocked:named-func-type`: `funcValue`, `boolfuncValue` (`flag.Value` implemented by function types) |
| `cenkalti/backoff/v4` tests | `tests:blocked:translate` | `tests:blocked:named-func-type` (`Operation.withEmptyData`; the package's own status was already that kind) |
| `gorilla/mux` tests | `tests:blocked:reflect` | `tests:blocked:named-func-type` (`MiddlewareFunc.Middleware`, `MatcherFunc.Match`) |
| `Masterminds/semver/v3` | `blocked:global-mutation` | `blocked:translate`: `constraintOps` is now rejected by 0013's rule on function-typed globals (0063 decision 5), not as a write |
| `oklog/ulid/v2/cmd/ulid` | `blocked:translate` (the checker crash) | `blocked:pkg:crypto/rand` |

The named-function-type kind now means methods on such types (the
`ecoKinds` pattern matches both messages). Other effects: `httprouter`'s
`Handle` values translate (its blocker is now its tree's `*node`
children borrowed as `ref`); `doublestar`'s options translate, and its
walk callbacks of type `GlobWalkFunc` are rejected because a literal of
a named function type is an owning closure and cannot capture the
borrowed receiver (`g`) — Go code passing such callbacks down for the
duration of a call needs a borrowing form of `F` (0063 "Unresolved
questions": lending an `F` value). `BurntSushi/toml`'s lexer
(`stateFn.String`) also declares methods on a function type
(its status stays `reflect-setter`). The struct-equality kind is left
with `go-difflib`'s `&a == &b` on two `ref[[]string]` (pointer
identity, unchanged).

## M63 re-run (shared WaitGroups, 2026-12-05)

M63 added `sync.CountingWaitGroup` (0060): a WaitGroup that is a struct
field, passed by pointer or declared at package level is translated to
a counting WaitGroup shared through `arc`, whose goroutines may not
borrow. Full corpus run (`GBC_ECOSYSTEM=1`), 57 packages in 28 modules;
`ecosystem/manifest.txt` updated to it. No package is
`blocked:waitgroup` any more (its own code or its tests):

| Package | Before | After |
|---|---|---|
| `x/sync/errgroup` | `blocked:waitgroup`, tests `blocked:waitgroup` | `blocked:translate`, tests `blocked:translate` |
| `x/sync/semaphore` tests | `tests:blocked:waitgroup` | `tests:blocked:translate` |
| `x/sync/syncmap` tests | `tests:blocked:translate` | `tests:blocked:reflect-setter` (M64's kind; the manifest had not been rewritten for it) |

`errgroup`'s `Group.wg` translates; what blocks it now: `sync.Once`
(`errOnce`), `context.CancelCauseFunc` stored as a `*func(error)`
field, `Go` and `TryGo` capturing `f func() error` in the goroutine (an
owning closure cannot capture a borrowed function value: 0060
decision 3, goroutines of a shared WaitGroup may not borrow; the M63
gocompat fixture `counting_wg_fields.go` takes an owned `Task`
interface instead) and a `nil` assigned to the `sem` channel. Its tests
fail on those cascaded errors (`undefined: Group_Go`), on formatting an
`arc[errgroup.Group]`, on `SetLimit` through a shared handle and on
`atomic.AddInt32`. `semaphore`'s tests: `semaphore.go` needs
`//gbc:locked mu` on `notifyWaiters`, and one test's `wg.Add(int(n))`
is not directly before the goroutines it counts (a local WaitGroup,
so 0010's scoped rule applies).

## M87 re-run (methods on nil pointers)

Run of 2026-12-05 after M87 T2 (docs/design/0058: a pointer receiver
or parameter compared with nil becomes a nil-able reference `ref[T,
nil]`), 57 packages in 28 modules; `ecosystem/manifest.txt` was
rewritten from it (`-update-ecosystem`). One status moved:

| Package | Before | After |
|---|---|---|
| `fatih/color` | `blocked:translate` (`Color.Equals`: a pointer receiver compared with nil) | `blocked:unsafe` (`isatty` through `x/sys/unix`); its own code translates. Tests: `blocked:global-mutation` (`color_test.go` assigns `Output`) |

`google/shlex`'s `Token.Equal` translates now; the package stays
`blocked:translate` on its next errors (`NewLexer` converts a
`*Tokenizer` to a `*Lexer`, a `bufio.Reader` kept in a struct field).
`Masterminds/semver`'s `Version.Equal` and `mapstructure`'s
`Error.WrappedErrors` shapes no longer produce errors; those packages
stay blocked first by `global-mutation` and `reflect`. The
`nil-reference` class is unchanged (3 packages, 15 errors): it counts
pointer fields and results, which M87 does not cover.

Standard-library survey (Go 1.26 sources of `go/ast`, `go/types`,
`go/token`, `crypto/...`, `encoding/...`, `container/...`,
`math/big`, `net/url`, `regexp/syntax`, `text/template/parse`; internal packages excluded): 72
methods compare their pointer receiver with nil; `crypto/cipher` has
none. The shapes of `ast.CommentGroup.Text`, `ast.FieldList.NumFields`,
`ast.Ident.String`, `x509.Certificate.Equal` (`c == nil || other ==
nil { return c == other }`), `syntax.Regexp.Equal` (recursive over
`Sub`), `ring.Ring.Len` and `tls.Config.Clone` (returns a new box or
nil) translate and print what Go prints (checked with copies of
them; GBC's own lowered `stdlib/gosrc` has no such method). Still
rejected: `types.Package.Scope` and similar getters returning a
pointer field (`return p.scope`), which would move the box out of a
borrow (a reference result, outside M87).

## M64 re-run (reflect setters, 2026-12-05)

M64 added `reflect.MutValue` (0057): the setters, `New`, `Zero`,
`MakeSlice`, `MakeMap` and `Append`, and the translator rule that turns
a Go `reflect.Value` that is set into a `MutValue` (0057 decision 9).
Re-run of the reflect-blocked modules (`-run
'TestEcosystem$/modules/github.com_(BurntSushi_toml|mitchellh_mapstructure|google_go-querystring)$'`,
and the six modules whose tests were `blocked:reflect`, unchanged):

| Package | Before | After |
|---|---|---|
| `BurntSushi/toml` and five of its packages | `blocked:reflect` | `blocked:reflect-setter` |
| `mitchellh/mapstructure` | `blocked:reflect` | `blocked:reflect-setter` |
| `google/go-querystring/query` | `blocked:reflect` | `blocked:reflect-setter` |

`blocked:reflect-setter` (a new kind of TestEcosystem's blocker report)
is a reflect setter shape the translator reports instead of
translating. No missing setter or constructor blocks them any more; what
does, by package (errors in the package, not its tests):

* `mapstructure` (94 errors): the build-then-store pattern, a value made
  by `reflect.New`/`MakeMap`/`MakeSlice`, filled through its own
  `Value` and then stored with `Set` (28 "Set from a Value that is also
  set", 24 "result is navigated and set", 6 constructors outside `Set`);
  `SetMapIndex` with keys and elements that are `Value`s from elsewhere
  (8); `Set` from a read-only `Value` (6, copies where Go shares);
  helpers returning a settable `Value` (2); type constructors `MapOf`,
  `SliceOf`, `ArrayOf` (8). Its tests: `reflect.DeepEqual` (about 40
  uses) and borrowing-struct errors in `DecoderConfig`.
* `go-querystring/query` (2): `reflect.New(t)` used read-only (an
  encoder's zero value, `New(t).Interface().(Encoder)`) and, behind it,
  `Type.Implements`.
* `toml` (217 over 7 packages, the same errors in each): mostly
  borrowing structs (the parser and its fields: 84), then reflect setter
  shapes (`New` navigated and set 14, helpers `rvalue`/`indirect`
  returning settable `Value`s 14, `SetMapIndex` arguments 7, a mixed
  declaration 7, `Zero` outside `Set` 7, a `Value` made by a call and
  set 7) and a mutated package-level cache.

The next steps are a design question, not missing API: storing a
constructor's value after filling it (an owned `any` lent to a
`MutValue`, then moved into the target: Go keeps using the filled
`Value` after `Set`, which shares) and settable `Value`s returned by
helpers (a `MutValue` result tied to a parameter's lifetime).

## M86 re-run (set-once globals)

Run of 2026-12-05, after M86 T1-T4 (docs/design/0055: package-level
`sync.Once`, `OnceFunc`, `OnceValue` and `OnceValues`, `init` through
helpers, flag-bound globals), 57 packages in 28 modules;
`ecosystem/manifest.txt` was rewritten from it (`-update-ecosystem`).
Against the run before M86 (main 31c3d27), the distinct
global-mutation errors went from 49 to 43:

| Moved | Before | After |
|---|---|---|
| `BurntSushi/toml/cmd/tomlv` | 3 (`flag.BoolVar(&flagTypes)` and two more) | 0; status `blocked:global-mutation` to `blocked:reflect` (its dependency `toml`) |
| `gopkg.in/yaml.v3` | 2 (`longTags`, `shortTags` filled by `init` through `longTag`'s helpers) | 0; status unchanged (`blocked:borrowing-struct`) |
| `golang.org/x/text/unicode/norm` (a dependency) | 1 (`recompMap` under `recompMapOnce.Do`) | 0 |

`blocked:global-mutation` is now 4 packages (`Masterminds/semver/v3`,
`samber/lo`, `samber/lo/it`, `samber/lo/internal/xtime`). The
remaining 43 are writes after initialization that 0055 keeps
rejected: globals assigned by tests and benchmarks (25 in `_test.go`
files), caches and state written at run time (`uuid`'s node and clock
state, `toml`'s `fieldCache`, `xtime`'s clock, `pflag`'s exported
test hooks), and `semver`'s five variables, which its `init` fills.
The last are a translator bug, not a 0055 rule: a call of a function
value read from a package-level map (`constraintOps[op](...)`) is
counted as a write of the map, so even `var ops = map[string]f{...}`
is rejected (recorded in progress M86, Bugs found).

Standard-library survey (`go list -tags purego` files of each package
copied to a module, `gbc check .`), before and after M86:

| Package | Errors before | After | First remaining blocker |
|---|---|---|---|
| `hash/crc32` | 9 (8 global) | 9 (8 global, the rule named) | the `OnceFunc` functions have effects: they assign function values, read `cpu.X86`, and `archInitCastagnoli` writes the tables outside them |
| `hash/crc64` | 2 (global) | 2 (global, the rule named) | `MakeTable` returns `&slicing8TableISO[0]`: the address of a once-initialized table escapes |
| `mime` | 4 (2 global) | 4 (2 global) | `extensionsMu` guards nothing written while locked; `mimeGlobs` and `typeFiles` are reassigned by `initMimeForTests`, a test hook in a non-test file; `once.Do(initMime)` itself has effects (it reads files and calls `osInitMime`, a function value) |
| `html` | 3 (1 global: `sync.OnceValues`) | 2 (0 global) | `copy` from a string (`escape.go`), a translator gap |
| `crypto` | 1 (global) | 1 (global) | `RegisterHash`: a registry filled by importers' `init`; after M90 (0059) the registry shape is accepted, but `hashes` holds function values (`[]func() hash.Hash`), which 0013 rejects in globals |

M90 survey (2026-12-05, upstream `crypto/crypto.go` and
`image/format.go` copied to a module, `gbc check`): `crypto` still
stops at `hashes`' element type (function values in a global; the
registry rule itself is satisfied: `RegisterHash` writes `hashes[h] =
f` only). M72 T7 ports `crypto` with a `sync.Mutex`-guarded table of
prototype hashes instead (0062 decision 6). `image.RegisterFormat` keeps its formats in an
`atomic.Value` guarded by `formatsMu`: rejected first by the mutex rule
("cannot tell what formatsMu protects"); it is not a registry in 0059's
sense. The registration shapes themselves (map insert with a duplicate
check as in `sql.Register`, slice append, store into a fixed-size
slice) translate: `testdata/pkgs/run/registry`.

## M68 re-run (borrowing structs)

Run of 2026-12-05, after M68 T1-T7 (docs/design/0052: empty views,
definite initialization, borrowing structs across functions, hoisted and
maybe-owned fields, `*S[a]` boxes, `I[a]` interface values), 57 packages
in 28 modules; `ecosystem/manifest.txt` was rewritten from it
(`-update-ecosystem`) and `make ecosystem` is green against it.

One package changed status: `github.com/go-logfmt/logfmt` moved from
`blocked:borrowing-struct` to `needs-hints` (it passes the
borrowing-struct gate; its tests stay `tests:blocked:borrowing-struct`).
The other seven `blocked:borrowing-struct` packages (`yaml.v3`,
`blackfriday/v2`, `x/mod/modfile`, `x/mod/zip`, `btree`, `go-md2man/v2`
and its `md2man`) keep that first blocker, with fewer errors behind
it. The translator's rejections of the class, against the baseline run
(main cc0f670, before M68):

| Blocker | Before (packages / errors) | After |
|---|---|---|
| borrowing-struct | 16 / 650 | 15 / 281 |
| owns-and-borrows | 9 / 41 | 5 / 10 |

Before M68 the class was mostly 374 "literal leaves F unset" (nil slice
fields: decision 1) and 310 "passed to or returned from a function"
(decision 3). The remaining sites were not re-classified in this run;
0052's reading of the corpus puts linked nodes (`blackfriday.Node`,
`btree`: M74) and aliasing stores that need a clone (`yaml.v3`'s token
values) out of its scope.

## M61 re-run (translator corpus gaps)

Run of 2026-12-05, after M61 T1-T8 (docs/design/0043) rebased onto
M41 (bytes, math/rand and other utility packages) and M56 (shared
captures), 57 packages in 28 modules; `ecosystem/manifest.txt` was
rewritten from it (`-update-ecosystem`), and `make ecosystem` is green
against it:

| Status | Packages |
|---|---|
| ok | 3 (`github.com/BurntSushi/toml/internal`, `github.com/kballard/go-shellquote`, `github.com/samber/lo/internal/xrand`) |
| needs-hints | 1 (`golang.org/x/mod/semver`) |
| blocked:translate | 19 |
| blocked:reflect | 10 |
| blocked:borrowing-struct | 8 |
| blocked:global-mutation, blocked:pkg:regexp | 3 each |
| blocked:pkg:net/http, pkg:math/big | 2 each |
| blocked:waitgroup, pkg:html, pkg:database/sql/driver, pkg:crypto/ed25519, pkg:container/list, pkg:archive/zip | 1 each |

`go-shellquote`, `lo/internal/xrand` and `x/mod/semver` need both: M41's
packages (`bytes`, `math/rand/v2`) and M61's translations (temporaries,
rune conversions). The class figures below were measured before the
rebase (M61 alone); after it they are the same except
`global-mutation`, 30 errors.

No package's first blocker is `not-addressable`, `fmt-interface`,
`nil-reference`, `errors-as` or `string-bytes` any more. A package moves
to the next error it hits, which is often another translator message
(`blocked:translate`). The packages each class moved:

| Class (task) | Errors before → after | Packages whose first blocker moved |
|---|---|---|
| not-addressable (T1) | 43 → 0 | `x/mod/{gosumcheck, internal/lazyregexp, module, sumdb}` (to `pkg:flag`/`pkg:regexp`), `x/mod/{modfile, zip}` (to `borrowing-struct`), `x/mod/semver`, `julienschmidt/httprouter`, `bmatcuk/doublestar/v4` (to `translate`) |
| fmt-interface (T2) | 121 → 0 | `BurntSushi/toml/internal/tag`, `oklog/ulid/v2/cmd/ulid` (to `translate`), `gorilla/mux` (to `pkg:net/http`); tests of `pmezard/go-difflib` (to `reflect`) |
| global-mutation (T3) | 35 → 29 | none moved; the variables of `Masterminds/semver` (`versionRegex`, `looseVersionRegex`), `x/text/cases` and `go-spew`'s `bypass.go` translate |
| nil-reference (T4) | 91 → 15 | `google/shlex` (to `translate`: a receiver compared with nil); `md2man`, `btree`, `blackfriday`, `mapstructure`, `yaml.v3` lose their pointer-field errors |
| errors-as (T5) | 7 packages → 0 | `pkg/errors` (to `translate`: forwarding an `interface{}` target, a precise message) |
| string-bytes (T6) | 58 → 0 | `agnivade/levenshtein` (to `translate`); `sergi/go-diff` loses 45 errors |
| waitgroup (T7) | 18 → 6 | `samber/lo`, `samber/lo/it` (to `reflect`), `samber/lo/parallel` (to `translate`) |
| sentinel re-exports (T8) | 3 → 1 initializer errors | `bmatcuk/doublestar/v4`'s `ErrBadPattern` and `SkipDir` translate |

`fatih/color` moved from `unsafe` to `translate`: its first error is now
a pointer receiver compared with nil (decision needed, progress
M61 Blockers). What is left of the classes: package variables written
after initialization (soundness decision), WaitGroups passed by pointer
or kept in structs (soundness decision), slice fields compared with nil,
and pointer receivers compared with nil. The blocker report below is
still the 2026-12-04 run; the rebased M61 run's translator rejections
are:

| Blocker | Packages | Errors |
|---|---|---|
| borrowing-struct | 16 | 650 |
| global-mutation | 12 | 30 |
| owns-and-borrows | 9 | 41 |
| append-copy | 7 | 20 |
| nil-value | 4 | 28 |
| nil-reference | 3 | 15 |
| missing-package-cascade | 2 | 14 |
| waitgroup | 2 | 6 |
| fixable by a directive or hint | 28 | 628 |

The new `translate` blockers include function values whose parameters
became borrows, a borrowed value converted to `any` ("an owned interface value cannot be
made from a reference"), `sync.Once`, and sub-slices assigned to owned
slices.

## M42 re-run (reflection and encoding)

Run of 2026-12-05 on M42 T8 (read-only `reflect`, `encoding/json`
and v2, `encoding/xml`, `text/template`) over main c30b62d, 57
packages in 28 modules; `ecosystem/manifest.txt` was rewritten from it
(`-update-ecosystem`; it also records moves caused by the milestones
merged since the M61 re-run):

| Status | Packages |
|---|---|
| ok | 3 (as after M61) |
| needs-hints | 1 (`golang.org/x/mod/semver`) |
| blocked:translate | 25 |
| blocked:borrowing-struct | 8 |
| blocked:reflect | 7 |
| blocked:global-mutation | 5 |
| blocked:pkg:math/big | 2 |
| blocked:pkg:html, pkg:database/sql/driver, pkg:crypto/ed25519, pkg:archive/zip, stdlib:flag.Usage, waitgroup | 1 each |

`blocked:reflect` went from 10 packages to 7 and the reflect errors of
the blocker report from 219 (13 packages, T12) to 40 (9 packages,
their tests included): calls of the read-only subset (`TypeOf`,
`ValueOf`, `Kind`, `Field`, `Elem`, `Index`, `Len`, tags, ...) now
translate. Moved off `reflect`: `spf13/pflag` (to `translate`),
`samber/lo` and `samber/lo/it` (to `global-mutation`); tests of
`dustin/go-humanize` (to `pkg:math/big`) and of `sergi/go-diff` (to
`unsafe`). What still blocks the 7 packages (`BurntSushi/toml` and four of its
packages, `mitchellh/mapstructure`, `google/go-querystring/query`)
is what M42 does not provide: `reflect.New` (38 uses), `MakeMap` (12),
`Zero` (9), `MakeSlice` (8), the setters (`Set`, `SetInt`,
`SetMapIndex`, ...: the "decision needed (soundness)" on a mutable
`Value`, progress/M42-reflection-encoding.md) and type constructors
(`SliceOf`, `MapOf`, `PointerTo`, ...); in tests, `reflect.DeepEqual`
(91 uses).

## Blocker report (T12)

Every error of every package is counted here, not just the first.
`GBC_ECOSYSTEM_REPORT=FILE make ecosystem` regenerates the tables. A
package is counted once per blocker. One error can follow from another:
for example, `missing-package-cascade` errors are `bytes.Buffer`
methods that are undefined because `bytes` is missing. Run of
2026-12-04:

#### Standard-library packages GBC does not provide

| Blocker | Packages | Errors |
|---|---|---|
| bytes | 9 | 13 |
| math/bits | 4 | 4 |
| encoding/base64 | 3 | 4 |
| regexp | 3 | 4 |
| crypto/sha256 | 3 | 3 |
| math/rand | 3 | 3 |
| math/big | 2 | 8 |
| encoding/binary | 2 | 2 |
| math/rand/v2 | 2 | 2 |
| net/url | 1 | 2 |
| archive/zip | 1 | 1 |
| container/list | 1 | 1 |
| crypto/ed25519 | 1 | 1 |
| database/sql/driver | 1 | 1 |
| html | 1 | 1 |
| testing | 1 | 1 |

#### Standard-library functions GBC's packages lack

| Blocker | Packages | Errors |
|---|---|---|
| math.Modf | 2 | 2 |
| math.Pow10 | 2 | 2 |
| io.ReadFull | 1 | 3 |
| runtime.GOOS | 1 | 3 |
| os.Getuid | 1 | 1 |
| path/filepath.Walk | 1 | 1 |
| strings.NewReader | 1 | 1 |
| strings.NewReplacer | 1 | 1 |

#### Unsupported features (reachable)

| Blocker | Packages | Errors |
|---|---|---|
| reflect | 13 | 219 |
| unsafe | 1 | 3 |

#### Translator rejections

| Blocker | Packages | Errors |
|---|---|---|
| not-addressable | 21 | 43 |
| fmt-interface | 17 | 121 |
| borrowing-struct | 16 | 650 |
| global-mutation | 12 | 35 |
| owns-and-borrows | 9 | 41 |
| nil-reference | 8 | 90 |
| errors-as | 7 | 7 |
| string-bytes | 6 | 51 |
| waitgroup | 6 | 18 |
| missing-package-cascade | 4 | 40 |
| other: reference types (ref/mut/view/mutview/func) and borrowing structs cann... | 4 | 7 |
| append-copy | 3 | 13 |
| nil-value | 3 | 12 |
| other: undefined: N | 2 | 6 |
| other: invalid index extra (type string must be integer) | 2 | 2 |
| other: type alias is not supported by GBC (see docs/design/N-ownership-model.... | 2 | 2 |
| mutex-region | 1 | 16 |
| 56 other messages, each in one package | | 79 |

#### Errors a directive or hint fixes

| Blocker | Packages | Errors |
|---|---|---|
| fixable by a directive or hint | 21 | 541 |

### What to do first

These figures can guide the order of stdlib work. The milestones are
decided in planning.

* **Standard library.** `bytes` blocks 9 packages, more than any other
  missing package. Its `Buffer` is also behind the cascade errors.
  After it come `math/bits`, `encoding/base64`, `regexp`,
  `crypto/sha256` and `math/rand`. These overlap M40-M42 (utility
  packages). The functions missing from packages GBC already has are
  few: `math.Modf`, `math.Pow10`, `io.ReadFull`, `runtime.GOOS`,
  `strings.NewReader` and `strings.NewReplacer`.
* **reflect** blocks 13 packages with 219 errors. These are the
  decoders (`toml`, `yaml`, `mapstructure`, `go-querystring`), plus
  `pflag` and `logfmt`. Only a reflect replacement or hand-written
  twins can unblock them.
* **The translator.** (M61 fixed `not-addressable`, `fmt-interface`,
  `errors-as` and `string-bytes` and most of `nil-reference` and
  `waitgroup`; see "M61 re-run" above.) Ordered by packages affected
  in the 2026-12-04 run:
  * `not-addressable` (21): a call or slice expression that must be
    borrowed. The fix is to assign it to a temporary.
  * `fmt-interface` (17): printing interface values.
  * `borrowing-struct` (16, 650 errors): structs that hold borrowed
    slices or strings, which mostly need `//gbc:clone` or owning
    fields.
  * `global-mutation` (12): package variables written after init.
  * `nil-reference` (8): pointer fields compared with nil, which GBC
    references cannot be.
  * `errors-as` (7).

  Fixing the first two is mechanical.
* **Directives.** 541 errors in 21 packages come with a directive
  suggestion. Once the blockers above are fixed, these packages are
  `needs-hints`, which T13 measures.

## Directives per KLOC (T13)

T13 was to write hints for the corpus packages that need them and count
hints per KLOC. No package is `needs-hints`: each one stops on a
blocker that no directive fixes, so no package can be completed with
hints yet. What can be measured is the number of directives
`gbc translate -w` inserts before that blocker.

`GBC_ECOSYSTEM_DIRECTIVES=1 make ecosystem` (with `-v`) runs the `-w`
loop on every package of each module copy. It counts the `//gbc:` lines
added, relative to the module's non-test lines, and logs each package's
status afterwards. In the copy the module is the main module, so these
are in-source directives. For a program that depends on the module,
the same directives would be `gbc.hints` entries, except the statement
directives (`//gbc:clone`, `//gbc:take`), which need a fork.

Run of 2026-12-04:

| Module | Directives | Lines | Per KLOC |
|---|---|---|---|
| `github.com/go-logfmt/logfmt` | 9 | 859 | 10.5 |
| `golang.org/x/mod` | 64 | 9535 | 6.7 |
| `github.com/sergi/go-diff` | 10 | 2529 | 4.0 |
| `gopkg.in/yaml.v3` | 44 | 11285 | 3.9 |
| `github.com/oklog/ulid/v2` | 2 | 828 | 2.4 |
| `github.com/BurntSushi/toml` | 11 | 5896 | 1.9 |
| `github.com/russross/blackfriday/v2` | 10 | 7911 | 1.3 |
| `github.com/dustin/go-humanize` | 1 | 1311 | 0.8 |
| all 28 modules | 151 | 75146 | 2.0 |

Modules not listed got no directive. Each package's status is the same
after the directives as before. Every inserted directive was accepted,
since the three suggestion bugs above are fixed, and none of them
removes a package's first blocker.

These figures are lower bounds. Each package's errors stop at its
first blocker, so code behind a missing package or `reflect` was never
inferred. 2.0 directives per KLOC across the corpus, and up to 10.5 for
`logfmt`, is the cost so far of the Go-source theory: errors a
directive resolves, against translator and standard-library work
(T12). Ask for these numbers again once `bytes` and the
`not-addressable` and `fmt-interface` rejections are fixed.

## Differential runs (T14)

The harness builds each `main` package that compiles twice, with gbc
and with `go build`. It runs both with no arguments and empty input,
under a 20 s limit, and compares stdout and the exit status (`ecoDiff`).
The status is `ok` only when they are equal, and `wrong` otherwise.
`TestEcoDiff` (in `make check`) covers three cases:

* `testdata/gosrc/prune/app` prints the same as Go;
* a library is not run;
* a program whose `//gbc:clone` makes it print differently is `wrong`.

The corpus has six `main` packages: `toml`'s `cmd/tomlv`,
`cmd/toml-test-decoder` and `cmd/toml-test-encoder`, `x/mod/gosumcheck`,
`ulid`'s `cmd/ulid`, and `go-md2man`. None compiles yet (see the
manifest), so on 2026-12-04 no corpus program was compared.
The first program to compile is compared automatically.

## Test parity (M52 T11)

The manifest's second column compares each package's tests under
`gbc test` with `go test`. The harness runs `go test -json -short
-vet=off ./...` in the module copy and `gbc test -v -short` on each
package (`gotest.Parity`; each test binary is limited to 5 minutes).
It compares every test's outcome (PASS, FAIL or SKIP, subtests,
examples and fuzz seeds included) and each package's result.
Benchmarks are not run. Vet is off because `gbc test` does not vet, and
a vet finding (`pkg/errors`) would count as a build failure.

* `tests:same`: every test and the package have the same outcome.
* `tests:differ`: some outcome differs. `-v` logs each difference.
* `tests:none`: the package has no test files.
* `tests:needs-hints`, `tests:blocked:REASON`: `gbc test` cannot build
  the tests. REASON is classified like the first column, or is `build`
  (the C build failed) or `setup` (the test files were rejected).
* `tests:go-build-failed`: `go test` cannot build them either, so there
  is nothing to compare.
* `tests:crash`: the compiler panicked. This is a bug.

Run of 2026-12-04 (after c004b96), 57 packages:

| Tests status | Packages |
|---|---|
| tests:same, tests:differ | 0 |
| tests:none | 15 |
| tests:blocked:reflect | 9 |
| tests:blocked:not-addressable | 6 |
| tests:blocked:borrowing-struct | 5 |
| tests:blocked:translate | 4 |
| tests:blocked:global-mutation | 3 |
| tests:blocked:waitgroup, pkg:bytes, fmt-interface | 2 each |
| tests:blocked:string-bytes, pkg:math/rand, pkg:math/rand/v2, pkg:math/big, pkg:encoding/json, pkg:archive/zip, nil-reference | 1 each |
| tests:go-build-failed | 2 (`samber/lo`, `samber/lo/it`: `undefined: foo` in `lo_example_test.go`) |

No package's tests can be compared yet. The one package that compiles
(`BurntSushi/toml/internal`) has no tests, and every other package with
tests is blocked by its own code or its tests' code. Since c004b96
`gbc test` resolves modules required only by tests (`go list -deps
-test` for `gbc test` only), so no package is `tests:blocked:resolve`
any more: the six that were (for example `agnivade/levenshtein`, whose
tests import `github.com/arbovm/levenshtein`) now stop at ordinary
limits. Two `translate` entries (`cenkalti/backoff/v4`, `spf13/pflag`)
are tests where a closure increments a counter the test reads
afterwards: GBC used to copy the counter (a wrong test result) and now
rejects it, until M56 (shared captures). The first run found a translator crash on a method
with an unnamed `[]byte` parameter (`x/mod/sumdb/note`'s tests), now
fixed.

`TestGoTestParity` (in `make check`) does the same comparison over the
Go-source fixtures (docs/testing.md).
