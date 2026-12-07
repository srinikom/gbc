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
| before M91 (main 6c5a97a) | 893 | 483 |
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

M89 classified the corpus's translator rejections on main 06f1de1
(818 distinct package-code errors, 356 in tests; plan "Baseline") and
fixed two classes and seven bugs (docs/design/0063): named function
types become owning closure types (`type F *func(...)`), `==`/`!=` on
structs and arrays of comparable fields, constants in any order (and
the checker crash on `const (A = E(iota); B)` in `oklog/ulid/cmd/ulid`),
untyped constants in non-constant shifts typed from their context,
comma-ok assertions on a borrowed interface, `//gbc:clone` on a return
of a guarded field, and calls of function values read from
package-level containers. Full corpus run (`GBC_ECOSYSTEM=1`,
diagnostics on) on main e0fba05 plus M89; `ecosystem/manifest.txt`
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
Against the run before M86 (main 81c8336), the distinct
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
(main 616b9f6, before M68):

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
and v2, `encoding/xml`, `text/template`) over main 971d55c, 57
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

Run of 2026-12-04 (after 2edde2d), 57 packages:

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
tests is blocked by its own code or its tests' code. Since 2edde2d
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
