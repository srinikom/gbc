# GBC — Go syntax, borrow-checked, no GC

GBC is an experimental compiler for a subset of Go with Rust-style ownership:
every value has one owner, assignment moves, borrows are checked at compile
time with non-lexical lifetimes, and values are destroyed deterministically
when their owner goes out of scope. Programs compile to C and link only a
small runtime on top of libc — no garbage collector.

**Not a drop-in Go compiler.** See
[`docs/design/0001-ownership-model.md`](docs/design/0001-ownership-model.md)
for the exact semantics and divergences.

### Compiling Go source

`gbc` also compiles plain Go
([`0040-go-source-mode.md`](docs/design/0040-go-source-mode.md), M47). It
infers ownership, lowers the package to GBC in memory and compiles that;
your files are never rewritten and still build with `go`:

```go
package main

import (
	"fmt"
	"strings"
)

type Stack struct{ items []string }

func (s *Stack) Push(v string) { s.items = append(s.items, v) }
func (s *Stack) Len() int      { return len(s.items) }

func main() {
	var s Stack
	for _, w := range strings.Fields("ownership without a collector") {
		s.Push(strings.ToUpper(w))
	}
	fmt.Println(s.Len(), s.items)
}
```

```
$ go run .
4 [OWNERSHIP WITHOUT A COLLECTOR]
$ gbc run .
4 [OWNERSHIP WITHOUT A COLLECTOR]
```

Go code that relies on sharing GBC cannot express is reported at the Go
line, with the reason:

```
$ gbc check .
alias.go:7:9: error[translate]: cannot translate: a is used after it was moved (at line 5); Go slices share their elements, GBC slices have one owner (use -clone to copy, which changes behavior if a copy is modified)
```

* The language is detected per package; `-lang=go` or `-lang=gbc`
  forces it. `-clone` and `-rc` (as for `gbc translate`) allow copies
  and shared `rc` cells until `//gbc:` directives replace them (M48).
* Where the inference cannot decide, a `//gbc:` comment does
  (`//gbc:clone`, `//gbc:shared`, `//gbc:param xs=view`, ...): see
  [docs/directives.md](docs/directives.md). Errors name the directive
  that fixes them, and `gbc translate -w` inserts it.
* GBC syntax (`ref[T]`, `mut[T]`, `clone(x)`, ...) outside a file tagged
  `//go:build gbc` is deprecated: it still compiles, with a
  `warning[gbc-syntax]` per file (`-gbc-syntax` silences it). Write Go
  with `//gbc:` directives instead.
* A file tagged `//go:build gbc` may hold hand-written GBC beside its
  `//go:build !gbc` Go twin, in any package of the module: for code Go
  writes with something GBC does not support (`reflect`, `unsafe`), or
  that needs GBC types the inference does not produce. The twin must
  declare the signature its Go twin lowers to; a `//gbc:` directive on
  the Go twin can set it (`//gbc:result borrows(r)` makes
  `func (r *Ring) Window() ([]int, []int)` lower to
  `func (r ref[Ring]) Window() (view[int], view[int])`). A mismatch is
  reported at the Go declaration with both signatures
  (`testdata/gosrc/twinlib`, `testdata/gosrc/mixed`);
  `gbc vet ./...` checks that every pair declares the same exported API.
* Builds of Go input carry `#line` directives and `-g`: debuggers,
  addr2line and sanitizer reports name Go lines.
* Lowered packages are cached with the object cache; `gbc build -x`
  prints `lowering cache hit` when translation is skipped. After a
  change, only the packages whose files or imports' summaries changed
  are analysed again (`summary cache hit P`, `analysed P`, and
  `exported API of P changed (...)` when a body change changes an
  exported signature).
* Errors show Go only; `-explain` adds the GBC that gbc inferred:

  ```
  $ gbc check -explain .
  alias.go:7:9: error[translate]: cannot translate: a is used after it was moved (at line 5); ...
  	alias.go:7:9: note: in GBC: return a
  	alias.go:7:9: note: inferred: func twoNames() []int
  ```

  It also lists every `//gbc:` directive that makes the program behave
  differently from Go (`//gbc:clone`, `take`, `shared`, `weak`):

  ```
  $ gbc build -explain .
  tree.go:16:2: note[divergence]: //gbc:weak: the field does not keep its object alive: ...
  ```

### Tests

`gbc test` runs a package's Go tests under GBC, with `go test`'s output
format and exit status:

```
$ gbc test ./...
ok  	example.com/stack	0.004s
$ gbc test -v -run 'Push/empty' .
=== RUN   TestPush
=== RUN   TestPush/empty
--- PASS: TestPush (0.00s)
    --- PASS: TestPush/empty (0.00s)
PASS
ok  	example.com/stack	0.003s
```

* Test functions, subtests, `TestMain`, examples (`// Output:`),
  benchmarks (`-bench`, `-benchmem`), fuzz targets run over their seeds
  and corpus files (no `-fuzz` engine), `testing/fstest` and
  `testing/iotest`. Flags: `-run`, `-v`, `-short`, `-bench`, `-benchmem`,
  `-parallel N`, and `-leakcheck`, which fails a test that leaks memory.
* `t.Parallel()` works for top-level tests and for subtests: a `t.Run`
  function that calls it owns what it captures (moved or copied in, as
  with Go's `tc := tc`); a capture the test uses afterwards is reported
  at the Go line.
* `t.Log(x)` with a slice, map or struct argument formats it at the
  call, as Go does.
* A test that uses something GBC does not support is reported like any
  other translation error. The scope, flags and what is not supported
  (`-cover`, `-cpu`, `-count`, `-json`, ...) are in
  [docs/design/0040-go-source-mode.md](docs/design/0040-go-source-mode.md)
  ("gbc test scope").

```go
package main

import "fmt"

type Account struct {
	Owner   string
	History []int
}

func (a mut[Account]) Deposit(n int) { a.History = append(a.History, n) }

func (a ref[Account]) Count() int { return len(a.History) }

func main() {
	acct := Account{Owner: "ada"}
	acct.Deposit(10)          // auto-borrows mut(acct)
	r := &acct                // shared borrow
	fmt.Println(r.Count())
	acct.Deposit(5)           // ok: r is no longer used (NLL)
	other := acct             // move
	fmt.Println(other.Owner)  // acct is unusable now; other is freed at the end
}
```

Sub-slicing borrows instead of aliasing
([`0003-slice-views.md`](docs/design/0003-slice-views.md)):

```go
func sum(v view[int]) int { t := 0; for _, x := range v { t += x }; return t }

s := []int{1, 2, 3, 4}
fmt.Println(sum(s[1:3]))     // shared view: 5
m := mut(s[2:])               // exclusive view
m[0] = 9
part := clone(s[:2])          // owned copy
copy(mut(s[2:]), part)        // s == [1 2 1 2]
v := s[1:]
s = append(s, 5)              // error[borrow]: cannot assign to s because it is borrowed
fmt.Println(v)
```

Closures borrow what they capture, or own it with `&func`
([`0004-closures.md`](docs/design/0004-closures.md)):

```go
func counter() *func() int { n := 0; return &func() int { n++; return n } }

total := 0
add := func(x int) { total += x } // borrows total mutably while add is live
add(2)
fmt.Println(total)                // ok: add is no longer used
next := counter()
next()
fmt.Println(next())               // 2; the environment is freed with next
```

Interfaces own a boxed value or borrow one; mutating methods are marked
`mut` ([`0005-interfaces.md`](docs/design/0005-interfaces.md)):

```go
type Shape interface {
	Area() float64
	Scale(mut, f float64)
}

shapes := []Shape{&Circle{1}, &Rect{2, 3}} // owned: the boxes move in
c := Circle{3}
var r ref[Shape] = &c                       // borrowed: no allocation
if k, ok := shapes[0].(Circle); ok {        // assertions borrow: k is ref[Circle]
	fmt.Println(k.R, r.Area())
}
err := fmt.Errorf("bad shape %d", 2)        // error, errors.New, err != nil as in Go
fmt.Println(err)
```

Method values are closures over the receiver
([`0006-method-values.md`](docs/design/0006-method-values.md)):

```go
c := Counter{}
twice(c.Inc)   // borrows c mutably for the call
get := c.Get   // shared borrow of c while get is live
inc := &c.Inc  // owning: *func(), takes its own copy of c
```

Maps are owned values; entries can be borrowed, and the borrow checker
stops the map from changing while they are
([`0007-maps.md`](docs/design/0007-maps.md)):

```go
counts := map[string]int{}
counts["go"]++                  // inserts (the key moves into the map)
r := &counts["go"]              // borrows the entry (Go cannot do this)
fmt.Println(*r, counts)         // 1 map[go:1]; keys print sorted, as in Go
for k, v := range mut(counts) { // iteration in insertion order; v is mut[int]
	*v += len(*k)
}
```

Lifetime annotations say where returned references come from, and let
structs hold references ([`0008-lifetimes.md`](docs/design/0008-lifetimes.md)):

```go
type Tokenizer[a lifetime] struct {
	src view[byte, a]
	pos int
}

// Tokens borrow the source, not the tokenizer.
func (t mut[Tokenizer[a]]) Next() (view[byte, a], bool) { ... }

tz := Tokenizer{src: src[:]}
t1, _ := tz.Next()
t2, _ := tz.Next() // ok: t1 is still valid
src[0] = 'x'       // error[borrow]: src is borrowed by tz, t1 and t2
lo, hi := split(mut(xs[:]), 2) // two disjoint mutable views
```

Panics unwind: deferred calls run, then every owned value is destroyed,
and `recover` works as in Go ([`0009-panics.md`](docs/design/0009-panics.md)):

```go
func run() int {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("recovered:", r) // runtime error: integer divide by zero
		}
	}()
	g := Guard{"g"} // its Drop runs while unwinding
	return div(1, 0)
}
```

`-panic=abort` builds exit immediately on a panic instead (no destructors,
no deferred calls), with slightly smaller binaries.

Goroutines run on a user-space M:N scheduler (`GBC_MAXPROCS` worker
threads, 256 KiB stacks; `-sched=threads` for one OS thread per
goroutine; [`0017-scheduler.md`](docs/design/0017-scheduler.md));
everything a `go` statement transfers must be
free of borrows. Channels are owned handles shared by an explicit
`clone`, and `sync.WaitGroup.Go` starts goroutines that may borrow, with
the borrows held until `wg.Wait()`
([`0010-concurrency.md`](docs/design/0010-concurrency.md)):

```go
go worker(clone(jobs), clone(results)) // each goroutine owns a handle

var wg sync.WaitGroup
for w := 0; w < 4; w++ {
	wg.Go(func() { results <- partial(xs[:], w) }) // borrows xs and results
}
xs[0] = 1 // error[borrow]: cannot assign to xs[_] because it is borrowed
          //   (by a goroutine started with wg.Go, until wg.Wait())
wg.Wait()
```

Locks own the data they protect, and shared ownership is explicit
([`0011-sync.md`](docs/design/0011-sync.md),
[`0012-shared-ownership.md`](docs/design/0012-shared-ownership.md)):

```go
hits := mutex(map[string]int{})
g := hits.Lock()   // used like a mut[map[string]int]
g["home"]++        // unlocked when g is destroyed (or g.Unlock())

var total atomic.Int64   // Go's typed atomics
total.Add(1)

cfg := rc(Config{env: "prod"})     // shared, read-only
svc := Service{cfg: clone(cfg)}    // another handle, not a copy
node := rc(cell(Node{}))           // cell: run-time checked mutation
node.BorrowMut().count++
parent := weak(node)               // does not keep node alive
shared := arc(mutex(0))            // for goroutines started with go
```

Programs can be split into packages of a module
([`0013-packages.md`](docs/design/0013-packages.md)): imports resolve
through `go.mod`, exported names and initialization order follow Go, and
package-level variables are read-only after initialization (shared
mutable state uses atomics or `mutex[T]`; `&Global` is a borrow for the
whole program):

```go
package stats // example.com/app/stats

var hits atomic.Int64
var Names = []string{"a", "b"}   // read-only; destroyed at exit

func Hit() int64 { return hits.Add(1) }
```

A GC-free standard library ([`0014-stdlib.md`](docs/design/0014-stdlib.md))
provides `strings`, `strconv`, `math`, `unicode`, `unicode/utf8`, `sort`,
`slices` and `errors` (`Is`, `Unwrap`, `As`, with `%w` wrapping, [`0028`](docs/design/0028-error-wrapping.md)), with Go's behavior (differentially tested
against Go) and signatures that say what is borrowed: strings that are
only read are `ref[string]` (`&s`, or `&"literal"`, a borrow of static
storage), results are owned, and comparators receive element borrows:

```go
k, v, ok := strings.Cut(&line, &"=")
n, err := strconv.Atoi(&v)
if errors.Is(&err, &strconv.ErrSyntax) { ... }
wrapped := fmt.Errorf("parse %s: %w", v, err) // err moves into the new error
if ne, ok := errors.As[*strconv.NumError](&wrapped); ok { fmt.Println(ne.Num) }
sort.Slice(mut(people), func(a, b ref[Person]) bool { return a.Age < b.Age })
i, found := slices.BinarySearch(&names, &"bob")
```

I/O ([`0015-stdlib-io.md`](docs/design/0015-stdlib-io.md)) comes from
`os`, `io`, `bufio` and `time`. Files close when their owner is
destroyed (the leak check also reports unclosed descriptors), and
buffered readers and writers borrow the stream they wrap:

```go
f, err := os.Open(path)          // path ref[string]
if err != nil { return err }          // nothing to close
sc := bufio.NewScanner(&f)            // borrows f: f outlives sc
for sc.Scan() {
	fmt.Fprintln(&os.Stderr, sc.Text())
}
return sc.Err()                       // f is closed here
```

Generics are monomorphized; a generic body is checked once for every type
its constraint admits, so an unconstrained `T` may own resources and is
never copied implicitly ([`0023-generics.md`](docs/design/0023-generics.md)):

```go
type Number interface{ ~int | ~float64 }

func Sum[T Number](xs view[T]) T { var s T; for _, x := range xs { s += x }; return s }

type Stack[T any] struct{ items []T }

func (s mut[Stack[T]]) Push(x T)    { s.items = append(s.items, x) }
func (s ref[Stack[T]]) Top() ref[T] { return &s.items[len(s.items)-1] } // borrow, don't copy a T

func First[T any](xs []T) T { return xs[0] } // error[move]: cannot move out of element xs[_] ... (type parameter T may stand for a type with a destructor ...)

var st Stack[os.File]    // destroyed with st: every file closed
fmt.Println(Sum([]float64{1.5, 2}[:]), cmp.Compare(2, 3))
```

Ordinary Go needs no rewriting for multi-value arguments, embedded basic
types or `fmt`'s `%T`, `%#v`, flags and `*` widths
([`0024-go-compat-gaps.md`](docs/design/0024-go-compat-gaps.md)):

```go
func divmod(a, b int) (int, int) { return a / b, a % b }

type Tagged struct {
	int
	name string
}

fmt.Println(divmod(7, 2))                          // 3 1
fmt.Printf("%T %#v %*d\n", Tagged{}, Tagged{1, "a"}, 4, 7) // main.Tagged main.Tagged{int:1, name:"a"}    7
```

```console
$ go build -o gbc ./cmd/gbc
$ ./gbc run examples.go
$ ./gbc run ./myprog        # a main package directory (imports via go.mod)
$ ./gbc check prog.go       # diagnostics only
$ ./gbc check ./mylib       # check a library package (no main needed)
$ ./gbc test ./...          # run the Go tests (go test's flags: -run, -v, -bench, -parallel)
$ ./gbc test -leakcheck .   # ... and fail a test that leaks memory
$ ./gbc build -o prog prog.go -leakcheck
$ ./gbc build -panic=abort prog.go
$ ./gbc build -tsan prog.go     # ThreadSanitizer
$ ./gbc build -stack=1M prog.go  # larger goroutine stacks (default 256K)
$ ./gbc build -sched=threads prog.go  # one OS thread per goroutine
$ GBC_MAXPROCS=2 ./prog            # worker threads for goroutines
$ ./gbc emit-c prog.go      # inspect generated C
$ ./gbc emit-c -tree out prog.go  # the C tree: a file per Go file, a header per package
$ ./gbc build -work out prog.go   # build in out/ and keep the C tree and objects
$ (cd out && ninja)                # rebuild from the tree alone (build.ninja; compile_commands.json for clangd)
$ ./gbc build -release prog.go  # one C file: slower build, fastest program
$ ./gbc build -x prog.go    # show C compiler commands and cache hits
$ GBC_JOBS=4 ./gbc build prog.go     # C units compiled, Go packages analysed, at once (default: CPUs)
$ GBC_CACHE=off ./gbc build prog.go  # no object cache
$ ./gbc clean -cache        # empty the object cache
$ ./gbc translate prog.go   # report what GBC decides and the //gbc: directives needed
$ ./gbc translate -w ./goprog           # insert those directives into the Go files
$ ./gbc translate -hints ./goprog       # ... and those of dependencies into gbc.hints
$ ./gbc translate -emit-gbc prog.go      # print the GBC translation
$ ./gbc translate -rc -o out/ ./goprog   # write it to out/, opting in to rc[cell[T]] sharing
```

The generated C is a tree (docs/design/0041-c-package-tree.md): one C
file per Go source file at its import path
(`example.com/app/util/parse.c`), a public and a private header per
package, the runtime under `gbc/runtime/` and the helpers of generic and
composite types under `gbc/instances/`, with `#line` directives back to
your source. `gbc build` compiles the files in parallel and caches every
object in `$GBC_CACHE` (default: the user cache directory's `gbc`
subdirectory), keyed by the file, the headers it includes, the C
compiler and its flags (docs/design/0027-build-cache.md): a rebuild
after editing a function body compiles one file. `-work dir` keeps the
tree with a `build.ninja` and a `compile_commands.json`, so ninja alone
rebuilds the same binary and clangd can read the C. Separate files cost
some run time (gcc cannot inline across them); `-release` compiles the
tree as one translation unit (`release.c`), without the cache, for the
fastest program.

`gbc translate` reports what GBC decides for a Go package, function by
function, and lists every `//gbc:` directive it needs, with the line to
put it above (docs/design/0040-go-source-mode.md decision 7).
`-emit-gbc` prints the GBC translation itself
(docs/design/0016-translator.md): the translator infers how each function
uses its parameters and inserts the borrows GBC needs:

```go
// Go                                   // gbc translate
func sum(xs []int) int {               func sum(xs view[int]) int {
func (s *Stack) Push(v int) {          func (s mut[Stack]) Push(v int) {
func greet(name string) string {       func greet(name ref[string]) string {
	return "hi " + name                	return "hi " + (*name)
fmt.Println(sum(nums), greet(user))    fmt.Println(sum(nums[:]), greet(&user))
var mu sync.Mutex; n := 0              n := mutex(0)
mu.Lock(); n++; mu.Unlock()            _g := n.Lock(); (*_g)++; _g.Unlock()
```

Aliasing GBC cannot express without a decision (two owners of a slice,
map or pointer) is reported at the Go position; `-clone` copies (each
copy reported) and `-rc` shares pointers through `rc[cell[T]]`.

### Using dependencies

A Go module's `require`d modules are compiled from source with it (M50,
docs/design/0040-go-source-mode.md "Implementation notes (M50)"). gbc
resolves them with the host `go list`, offline: run `go mod download`
(or `go mod tidy`) first. `replace` directives and `vendor/` work as
they do for `go build`. Dependency files are never edited. Only the code
the program can reach is compiled, so a dependency's unused `reflect` or
`unsafe` function does not block the build.

An error in a dependency is reported at `module@version/path:line`.
Where a directive would fix it, the error names a `gbc.hints` entry, a
file next to `go.mod` that holds the dependencies' directives:

```
example.com/counter@v0.1.0
	type Counter   //gbc:shared
```

`gbc translate -hints ./app` writes these entries. A section for a
version the build no longer uses is reported as stale. Reachable
`reflect`, `unsafe` or cgo code is one error, with the call chain from
`main`. To get past it, use a fork of the module with a gbc-tagged twin
of the function (through `replace`). How much of the Go ecosystem
compiles today is in docs/ecosystem.md: `make ecosystem` runs a 28-module
corpus.

Diagnostics look like:

```
prog.go:12:14: error[move]: use of moved value: acct
	prog.go:11:11: note: value moved here
```

## Layout

```
cmd/gbc/            CLI
internal/frontend/  parsing (go/parser) with source spans
internal/types/     type checker, ownership properties
internal/ir/        CFG IR and lowering (moves, borrows, drops explicit)
internal/borrow/    init/move analysis, NLL borrow checker, return checks
internal/codegen/   C generation
internal/driver/    pipeline, C compiler invocation, fixture tests
internal/translate/ Go -> GBC translator (gbc translate; Go input's lowering)
internal/gosrc/     Go source mode: detect, lower in memory, compile (0040)
internal/gofiles/   Go build-constraint file selection (the gbc tag)
runtime/            C runtime (allocator counters, strings, fmt, panics)
testdata/run/       programs that must compile and run (golden output)
testdata/fail/      programs that must be rejected (annotated diagnostics)
testdata/pkgs/      multi-package programs (each with a go.mod): run/ and fail/
testdata/translate/ Go programs and their golden translations; fail/: rejected
testdata/gosrc/     Go-source inputs: detection, build tags, twins, fail/, #line
testdata/gobyexample/ Go by Example (upstream copy) and its status manifest
bench/              benchmarks vs the Go toolchain (bench/go/: Go twins)
stdlib/             embedded standard library written in GBC
docs/design/        semantics, design proposals and decisions (one per feature)
docs/               requirements, known limitations, test inventory, performance
plans/, progress/   roadmap and agent working state (see AGENTS.md)
scripts/genroadmap/ generates ROADMAP.md and validates plans/
```

## Development

| Command | What it does |
|---------|--------------|
| `make check` | gofmt, `go vet`, roadmap check, `go test ./...` (must be green) |
| `make sanitize` / `make tsan` | run fixtures under ASan/UBSan / ThreadSanitizer |
| `make fuzz` | fuzz the compiler (`FUZZTIME=60s`) |
| `make bench` | benchmarks vs Go; results go in [docs/performance.md](docs/performance.md) |
| `make roadmap` | regenerate [ROADMAP.md](ROADMAP.md) from `plans/` |

What the test suites cover: [docs/testing.md](docs/testing.md). Known
limitations: [docs/limitations.md](docs/limitations.md). How to work on the
repo (agents and humans): [AGENTS.md](AGENTS.md).

## Roadmap

See [ROADMAP.md](ROADMAP.md).

## Testing

```console
$ go test ./...                                   # all tests (needs a C compiler)
$ go test ./internal/driver -run TestRunFixtures -update   # refresh goldens
$ GBC_SANITIZE=1 go test ./internal/driver -run TestRunFixtures
$ go test ./internal/driver -fuzz FuzzCompile
$ go test ./internal/translate -run TestTranslateRun -update   # refresh translations
$ bench/run.sh
$ bench/translate.sh                              # translated vs hand-written GBC vs Go
$ make ecosystem                                  # Go-module corpus vs ecosystem/manifest.txt (network)
```

Requirements: Go ≥ 1.22 to build the compiler; gcc or clang (GNU C
statement expressions) for generated code.
