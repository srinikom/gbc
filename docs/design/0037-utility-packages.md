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
sEnc := base64.StdEncoding.EncodeToString(view(data))
h := sha256.New()
h.Write(view([]byte(s)))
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
