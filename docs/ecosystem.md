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
