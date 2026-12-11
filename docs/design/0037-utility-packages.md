# 0037 — Utility packages: translated from Go

Status: accepted (M41, 2026-11-21). Builds on 0014 (stdlib), 0016/0031 (translator),
0034 (iterators), M34's hybrid direction.

## Motivation

Go by Example's base64-encoding, sha256-hashes, command-line-flags,
command-line-subcommands, logging, random-numbers, stateful-goroutines,
maps, regular-expressions and string-formatting need `bytes`, `flag`,
`log`, `log/slog`, `encoding/base64`, `crypto/sha256`, `math/rand`,
`math/rand/v2`, `maps`, `regexp` and two `fmt` verbs (`%E`, `%p`).

## Decisions

Taken in the 2026-11-21 planning session.

1. **Translate first, hand-polish.** Each package starts from Go's
   source, or from a translator-friendly Go rewrite of it where Go's
   source depends on `unsafe`, `internal/...`, assembly or `reflect`.
   `gbc translate` produces the GBC version (library root, 0031),
   which is polished by hand and checked in under `stdlib/_src/<pkg>`.
   The Go input is kept under `stdlib/_go/<pkg>` (with Go's license
   header) and a `make stdlib-translate` target retranslates it and
   reports the diff against the checked-in GBC (drift check, not part
   of `make check`). Where translation fails, the translator gap is
   fixed (maintenance or a plan change request) or the code is
   hand-written; each package records which in its Go input's README.
2. **The Go input is the oracle.** Differential tests run the same
   inputs through Go's real package and GBC's, as with existing stdlib
   differential tests.
3. **Package list and API subset** (Go's signatures under 0014's
   borrowing conventions):
   * `bytes`: `Buffer` (`Write*`, `Read*`, `String`, `Bytes`, `Len`,
     `Reset`, `Truncate`, `Grow`) and the `strings`-mirror functions;
   * `encoding/base64`: `StdEncoding`, `URLEncoding`, `Raw*`,
     `EncodeToString`, `DecodeString`, `Encode`, `Decode`,
     `NewEncoder`/`NewDecoder`; `encoding/hex`;
   * `crypto/sha256` (+ `sha1`, `md5` if translation is cheap): `New`,
     `Sum256`, `hash.Hash` (`Write`, `Sum`, `Reset`, `Size`,
     `BlockSize`); pure Go block function, no assembly;
   * `math/rand` (Go 1 generator, top-level functions seeded randomly
     as Go ≥ 1.20, `New(NewSource(seed))`) and `math/rand/v2` (`IntN`,
     `Float64`, `Perm`, `Shuffle`, `PCG`, `ChaCha8`); the global
     generators are goroutine-safe (per-worker state or a lock);
   * `maps`: `Keys`, `Values`, `All`, `Collect`, `Insert`, `Equal`,
     `EqualFunc`, `Clone`, `Copy`, `DeleteFunc` (iterators from 0034);
   * `regexp` and `regexp/syntax`: RE2 semantics, Go's API
     (`MustCompile`, `MatchString`, `Find*`, `ReplaceAll*`, `Split`,
     submatches); `ReplaceAllStringFunc` takes a borrowing `func`;
   * `log`: `Print*`, `Fatal*`, `Panic*`, `New`, `SetFlags`, `SetPrefix`,
     `SetOutput`, flags; `log/slog`: `Info`/`Warn`/`Error`/`Debug`,
     `With`, `Group`, `TextHandler`, `JSONHandler` (values formatted
     with the `fmt` value printer; struct values need M42 descriptors,
     until then printed with `%+v`);
   * `flag`: see decision 4.
4. **`flag` API: handles.** `flag.String(name, value, usage)` returns a
   `flag.Ptr[string]`, an owned handle into the flag set; after `Parse`
   the value is read with `p.Get()` (`*p` in Go; the translator rewrites
   it) and may be set with `p.Set(v)`. Go's `flag.StringVar(&v, name,
   value, usage)` binds a variable that `Parse` writes through; GBC has
   no such binding, so the translator turns it into `vp :=
   flag.String(name, value, usage)` and rewrites later reads of `v` to
   `vp.Get()`, when `v` is not otherwise assigned (other shapes are
   reported). The same for `Int`, `Int64`, `Uint`, `Bool`, `Float64`,
   `Duration` and `Func`; `TextVar` and `Var` with user `flag.Value`
   types are out of scope. `FlagSet` (`NewFlagSet`, `Parse`,
   `Args`, `NArg`, `Arg`, `PrintDefaults`, `ErrorHandling`) owns its
   values; handles borrow nothing (they index the set's storage through
   a shared count, so a handle stays valid if the set is moved).
   `flag.CommandLine` is a package-level set guarded like other
   mutable globals.
5. **`fmt` verbs.** `%e`/`%E`/`%g`/`%G` complete (`%E` missing today).
   `%p` prints the address of a box, `rc`/`arc` allocation, slice data,
   map, channel or function as `0x…` like Go (addresses vary between
   runs in Go too); it gives no identity semantics (0012) and is
   rejected for values that are not reference-like.

## Accepted examples

Not implemented yet (M41 is accepted, not done): today `gbc run`
rejects the program below (`cannot find package "flag"`, ...). User
code is Go (since M53); the output shown is `go run`'s, which GBC must
match:

```go
func main() {
	data := []byte("abc123!?$*&()'-=@~")
	sEnc := base64.StdEncoding.EncodeToString(data)
	fmt.Println(sEnc) // YWJjMTIzIT8kKiYoKSctPUB+
	s := "sha256 this string"
	h := sha256.New()
	h.Write([]byte(s))
	bs := h.Sum(nil)
	fmt.Printf("%x\n", bs) // 1af1dfa857bf1d8814fe1af8983c18080019922e557f15a8a0d3db739d77aacb

	wordPtr := flag.String("word", "foo", "a string")
	numbPtr := flag.Int("numb", 42, "an int")
	flag.Parse()
	fmt.Println("word:", *wordPtr, "numb:", *numbPtr) // word: foo numb: 42

	r := regexp.MustCompile("p([a-z]+)ch")
	fmt.Println(r.FindStringSubmatch("peach punch")) // [peach ea]
	fmt.Println(rand.IntN(100) < 100)                 // true
	m := map[string]int{"b": 1, "a": 2}
	keys := slices.Sorted(maps.Keys(m))
	fmt.Println(keys) // [a b]
}
```

In the GBC form the translator is to produce (decisions 3-4):

```go
sEnc := base64.StdEncoding.EncodeToString(data[:])
h := sha256.New()
h.Write([]byte(s)[:])
bs := h.Sum(nil)
fmt.Printf("%x\n", bs)

wordPtr := flag.String("word", "foo", "a string")
numbPtr := flag.Int("numb", 42, "an int")
flag.Parse()
fmt.Println("word:", wordPtr.Get(), "numb:", numbPtr.Get())

r := regexp.MustCompile("p([a-z]+)ch")
fmt.Println(r.FindStringSubmatch(&"peach punch"))
fmt.Println(rand.IntN(100))
keys := slices.Sorted(maps.Keys(&m))
slog.Info("hi", "user", name)
fmt.Printf("%p\n", p)          // p *point
```

## Rejected examples

GBC form (escape-hatch dialect, a `//go:build gbc` file; Go input
writes `*wordPtr`, which the translator maps to `Get`/`Set`):

```go
wordPtr := flag.String("word", "foo", "")
other := wordPtr               // moves the handle (fine), but:
*wordPtr = "x"                 // error: flag.Ptr[string] is not a pointer (use wordPtr.Set)

x := 3
fmt.Printf("%p\n", x)          // error: %p needs a reference-like value (Go prints %!p(int=3))
```

## Ownership invariants

Translated packages obey the same checker as hand-written ones; nothing
in this design adds language rules. `flag` handles share storage through
an explicit count (like channels), never through hidden aliasing.

## Compatibility impact

Adds packages; `%p` and `%E` were rejected before. The translator gains
the `flag` rewrite.

## Tests

Per package: differential tests against Go (inputs × functions), fuzz
targets for `regexp` (match results vs Go) and `base64` round-trips;
`make stdlib-translate` clean at commit time; Go by Example: the 10
examples above (random-numbers by shape, slog with a fixed time).

## Unresolved questions

* Which packages translate cleanly is found during the milestone; the
  plan budgets hand-writing for `regexp/syntax` if needed.
* `crypto/*` constant-time guarantees are not claimed.

## Amendment (2026-12-05, delegated)

Planning session for M41's re-scope (the human delegated the approval,
2026-12-05). The standard library is now written in Go (M53), so the
decisions above change as follows; the rest stands.

* **Decisions 1-2 superseded: packages in Go, lowered by M53's
  pipeline.** Each package is written in Go with directives under
  `stdlib/gosrc/<path>` (adapted from Go's source where that compiles
  under GBC's rules, or rewritten; code adapted from Go keeps Go's BSD
  notice in the package comment). GBC-only parts (externs, borrowing
  signatures Go cannot spell, handle types) are in `//go:build gbc`
  files with `!gbc` Go twins, as in `strings`. `go run ./stdlib/lower`
  lowers it into `stdlib/_src/<path>` (the package is added to
  `stdlib/lower`'s `Packages` list and to the translator's standard
  packages, `stdsig.go`); `TestLoweredCurrent` is the drift check, so
  there is no `stdlib/_go` and no `make stdlib-translate`. The Go
  version of a package still builds with Go (`go vet ./...`), and Go's
  real package is the differential oracle (`internal/driver`
  `TestStdDifferential*`, same inputs through both; fuzz targets where
  listed). Where the translator cannot lower a construct, the package
  is rewritten around it or the part is written in a gbc-tagged file,
  and the reason is recorded in the package comment.
* **Decision 3, package list (re-ordered by the ecosystem corpus,
  `docs/ecosystem.md`).** `maps` is done (M38; it stays GBC, M53 T3).
  Added: `bytes.Reader` (`NewReader`, `Read`, `ReadByte`, `Len`, ...),
  `math/bits` (the functions without assembly: `LeadingZeros*`,
  `TrailingZeros*`, `OnesCount*`, `RotateLeft*`, `Reverse*`, `Len*`,
  `Add64`/`Sub64`/`Mul64`/`Div64`), `encoding/hex` (`EncodeToString`,
  `DecodeString`, `Encode`, `Decode`, `EncodedLen`, `DecodedLen`,
  `Dump`), and the functions missing from packages GBC has:
  `math.Modf`, `math.Pow10`, `io.ReadFull`, `runtime.GOOS`/`GOARCH`,
  `strings.NewReader` (`strings.Reader`) and `strings.NewReplacer`.
  `bytes` functions take views and return owned copies: Go's results
  that alias the argument (`bytes.Fields`, `TrimSpace`, `Split`, ...)
  are fresh slices in GBC, which differ only if the program writes
  through one of them (listed in `docs/limitations.md`).
  `regexp` is a Go port of Go's `regexp` and `regexp/syntax` (parser,
  simplifier, compiler, backtracker and Pike VM; the one-pass matcher
  may be left out: it is an optimisation).
  *As implemented (T4, regexp):* Go 1.26's `regexp/syntax` (parser,
  simplifier, compiler, `Prog`, `Regexp.String`, `Equal`, `MaxCap`,
  `CapNames`, error texts) and Go's three matchers (one-pass,
  backtracker, Pike VM), ported to ownership: syntax trees and
  programs own their nodes and runes (Go shares sub-trees and rune
  slices; `Simplify` returns a new tree, never its argument; the
  parser's free list only counts); the `Rune0`/`Sub0` inline arrays are
  gone; matcher threads and queue entries are indexes, and matcher
  state is made per search (Go pools it). `unicode` gains Go's
  `RangeTable`/`Range16`/`Range32` and `Is`; the category and script
  tables `regexp/syntax` needs (`\pL`, `\p{Greek}`, their case-fold
  tables, `\p{Any}`) are packed into strings by `stdlib/unicode/gen`
  (59,444 bytes; Go 1.26's own tables, so `\p{...}` agrees with Go) and
  decoded into a `RangeTable` when a pattern uses one. The []byte
  methods search a string copy of their argument and return owned
  copies where Go's results alias it. `ReplaceAllStringFunc` takes
  `func(ref[string]) string` and `ReplaceAllFunc` `func(view[byte])
  []byte` (`strings.ToUpper`, `bytes.ToUpper` and function literals
  are passed as in Go). Not provided: the `io.RuneReader` methods
  (`MatchReader`, `FindReaderIndex`, `FindReaderSubmatchIndex`),
  `Copy`, `MarshalText`/`UnmarshalText`/`AppendText`. A `Regexp` is
  read-only once compiled (`Longest` aside) and shared by borrowing.
  `math/rand` keeps Go 1's
  additive lagged Fibonacci source (seeded sequences equal Go's) and
  `math/rand/v2` PCG and ChaCha8; their global functions draw from a
  generator behind a mutex global (0013), seeded from the clock and
  pid at start (Go seeds randomly too).
* **Decision 4 revised: `flag` values are shared handles.** In Go source,
  `flag.String(name, value, usage)` returns `*string` and `flag.Parse`
  writes through it later, so the flag set and the program share the
  value. GBC cannot let the set keep a pointer into a box the program
  owns, so the pointer is lowered to a handle: the gbc-tagged part of
  `flag` declares `type Ptr[T any] struct{ v arc[mutex[T]] }`, and
  `String` returns a `Ptr[string]` holding one count of the handle
  while the flag set holds another. The translator lowers a Go value of
  type `*T` that comes from `flag.String`/`Int`/`Int64`/`Uint`/
  `Uint64`/`Bool`/`Float64`/`Duration` (directly or through a local
  initialised from one) to that handle: `*p` becomes `p.Get()` (a lock
  and a copy, or clone for a string), `*p = v` becomes `p.Set(v)`, and
  any other use (taking `&*p`, storing `p` in a field, passing it to a
  function whose parameter is a plain `*T`) is reported, never
  repaired. `flag.StringVar(&v, ...)` (and the other `XxxVar`) binds a
  local or package variable: `v` becomes a handle created by
  `flag.NewPtr(initial)` before the call, and its later reads and writes
  are `Get`/`Set` in the same way; a `v` whose address is taken
  elsewhere, or that is a struct field, is reported. (Amendment,
  2026-12-05, M86: until then the global rules rejected a package
  variable bound this way as modified after initialization; since 0055
  decision 5 they accept it when its only writes are the `&v` of
  `XxxVar` calls, and a package variable the program also assigns is
  rejected with the binding named.) The values are
  behind a mutex, so reading a flag from several goroutines is sound
  (Go reads them unsynchronised after `Parse`); there is no
  run-time borrow conflict to panic on (`Get`/`Set` hold the lock for
  one copy). This is the original decision with `arc[mutex[T]]`
  instead of an index into the set's storage, which needed the set to
  outlive every handle. `FlagSet` and `CommandLine` (a mutex global,
  0013) are as in decision 4; `Func`, `TextVar` and `Var` with user
  `flag.Value` types stay out of scope. Ownership invariant: the value
  has exactly the owners that hold a count (the set and each handle);
  no borrow of it is ever handed out, so nothing can outlive it or
  observe a write during a read.
  *As implemented (T8):* `Ptr[T valueType]`, where `valueType` is the
  type set of the flag kinds (`~string | ~int | ~int64 | ~uint |
  ~uint64 | ~bool | ~float64`: `Get` clones, which `T any` does not
  allow); `NewPtr[T](v)`, `Get`, `Set` and `Share` (another count). The
  translator lowers a variable initialised with `:=` or `var p =` from a
  constructor, local or package-level; `p` itself, `&*p`, `*p += x` and
  `(*p)++` are reported (write `*p = *p + x`); a bound `var a, b int`
  must be declared on its own. `CommandLine` is not exported: the
  command-line set is an unexported mutex global behind the top-level
  functions, and `SetOutput`, `Lookup`, `Visit`/`VisitAll` and
  the `Flag` type are not provided (usage text goes to standard error,
  as Go's default). `flag.Usage` and `FlagSet.Usage` (M94, 0072
  decision 7a) are functions behind their own lock; `Parse` calls
  `flag.Usage` after releasing the command line's lock.
* **`log` and `log/slog`.** The standard logger is a mutex global
  (0013); `log.New(w, ...)` takes the writer as Go does, owning it when
  it is a value (`os.Stdout`, `os.Stderr` handles) and through a
  `bytes.Buffer` or other writer as the translator lowers `&buf` (a
  borrowing logger when it is a borrow, like `bufio.Writer`). The
  `Lshortfile`/`Llongfile` flags print the call site of the logging
  call, which GBC passes in as Go's `runtime.Caller` would report it.
  `slog` (`Info`/`Warn`/`Error`/`Debug`, `With`, `Group`, `New`,
  `NewTextHandler`, `NewJSONHandler`, `HandlerOptions` with `Level`)
  formats attribute values of basic types, `error`, `time.Time`,
  `time.Duration` and `fmt.Stringer` like Go; struct values wait for
  M42 descriptors (printed with `%+v`).
  *As implemented (T9, log):* `Logger[a lifetime]` holds
  `ref[io.Writer, a]` (written in GBC in `log`'s gbc-tagged file; the
  header formatting is Go's, lowered). `log.New(&buf, ...)` borrows the
  buffer shared, so the program may read it while the logger lives
  (`bytes.Buffer` is behind a mutex). The standard logger's prefix and
  flags are a mutex global and it writes to `os.Stderr`: `SetOutput`,
  `Writer` and `Default` of the standard logger are not provided (an
  owned `io.Writer` in a global would need `os.Stdout` moved). The
  logging functions are call-site functions; `Llongfile` prints the
  same base name as `Lshortfile`, and `Output`'s calldepth is ignored.
  *As implemented (T10, log/slog):* a `Value` is plain data (kind,
  scalar, time or group); a value of any other type is formatted when
  the attribute is made (`%+v`, an error's message), so no `Value` owns
  an interface, and the JSON handler writes such values as strings
  where Go would call `json.Marshal`. There is no `Handler` interface:
  `NewTextHandler`/`NewJSONHandler` return a `Handler[a]` borrowing the
  writer and `slog.New` takes it, so custom handlers, `ReplaceAttr`,
  `AddSource` and `SetDefault` (a global cannot hold a borrowing
  logger) are not provided; the default logger's functions write
  through `log`'s standard logger as Go's do. *Amended (M99 T10, T11,
  0078 decisions 6 and 7):* a `Value` owns its value, `Attr`s among the
  `...any` arguments of `Info` and the others work
  (`testdata/run/slog_attr_args.go`), and `Handler` is Go's interface:
  owning text and JSON handlers implement it, custom handlers and
  `MultiHandler` work, and the borrowing handler above is
  `BorrowingHandler[a]` over a `bytes.Buffer`. *Amended (M99 T12, 0078
  decision 8):* `Default`, `SetDefault` (of an owning logger; the
  standard logger's entries then go through its handler, by the GBC-only
  `log.Sink`), `ReplaceAttr`, `AddSource` and `Record.PC`/`Source`
  (from the call sites gbc translate passes) are provided.
* **Decision 5 unchanged** (`%E` like `%e`, `%G` like `%g`; `%p` on
  reference-like values only). *As implemented (T11):* `%p` takes a
  box, reference, `rc`/`arc`, slice or view (its elements), map or
  channel, with Go's flags (`%#p` drops `0x`, width, `-`); nil prints
  `0x0`. A function value is rejected (it has no single address in
  GBC). In a constant format any other operand is a compile error; a
  run-time format prints `%!p(...)`.

Accepted example (Go source; what `go run` prints, which GBC must
print):

```go
func main() {
	verbose := flag.Bool("v", false, "verbose")
	var name string
	flag.StringVar(&name, "name", "world", "who")
	flag.Parse()
	done := make(chan bool)
	go func() { fmt.Println(*verbose); done <- true }() // a handle is Send
	<-done
	fmt.Println("hello", name) // hello world
}
```

Rejected example (Go source):

```go
type opts struct{ name *string }

func main() {
	o := opts{name: flag.String("name", "x", "")} // error: a flag value (flag.String) cannot be stored in a field; read it with *p where it is used
	var n string
	flag.StringVar(&n, "n", "", "")
	q := &n // error: the address of n, which flag.StringVar binds, cannot be taken again
	_, _ = o, q
}
```

Compatibility impact: none for programs that do not import the new
packages. The translator gains the `flag` handle lowering (reported
divergences: none, since the handle gives Go's sharing). Unresolved:
whether a field holding a flag handle (common in larger programs) is
worth a `Ptr` field type in Go source; left for the corpus to show.

## Amendment (M99 close-out, 2026-12-11)

`log/slog` provides 107 of Go's 108 functions and methods after M99
(T10-T12, 0078 decisions 6-8); only `NewLogLogger` is missing, with
`syslog.NewLogger` (0068's 2026-12-11 amendment): both need an owning
`log.Logger`, an open question of 0078. `log` gains the GBC-only
`Sink`, `SetSink` and `OutputSite` for `slog.SetDefault`.
