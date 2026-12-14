# GBC: Go compiler with borrow-checking

[![GitHub stars](https://img.shields.io/github/stars/srinikom/gbc?style=social)](https://github.com/srinikom/gbc/stargazers)
[![GitHub issues](https://img.shields.io/github/issues/srinikom/gbc)](https://github.com/srinikom/gbc/issues)
[![Follow on X](https://img.shields.io/badge/follow-%40srinikom-black?logo=x)](https://x.com/srinikom)
![Go 1.26+](https://img.shields.io/badge/go-1.26%2B-00ADD8?logo=go)
![Platform: Linux](https://img.shields.io/badge/platform-linux-lightgrey?logo=linux)
![Status: experimental](https://img.shields.io/badge/status-experimental-orange)
[![License: BSD-3-Clause](https://img.shields.io/badge/license-BSD--3--Clause-blue)](LICENSE)

GBC is an experimental compiler for Go with Rust-style ownership: every
value has one owner, borrows are checked at compile time with
non-lexical lifetimes, and values are destroyed deterministically when
their owner goes out of scope. You write ordinary Go. gbc infers who
owns each value and what each function borrows, checks the program, and
compiles it to C that links only a small runtime on top of libc: no
garbage collector. Where the inference cannot decide, a `//gbc:`
comment states the decision; the files still build with `go`.

**Not a drop-in Go compiler.** Go code that shares memory in ways one
owner cannot express is rejected, at its Go line and with the reason.
[`docs/gbc_vs_go.md`](docs/gbc_vs_go.md) lists the
differences ([`docs/gbc_vs_rust.md`](docs/gbc_vs_rust.md) compares GBC
with Rust; [`docs/directives.md`](docs/directives.md) and
[`docs/gbc-syntax.md`](docs/gbc-syntax.md) are the directive and
escape-hatch references), [`docs/design/0001-ownership-model.md`](docs/design/0001-ownership-model.md)
the rules, and [`docs/design/0040-go-source-mode.md`](docs/design/0040-go-source-mode.md)
how Go is compiled.

### DX and AX

A lot of attention is given for gradual progression of Go projects - [`Design Docs`](https://github.com/srinikom/gbc/tree/main/docs/design). Any specific change done to the code would work for both native go compiler and gbc.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/three-ways-dark.svg">
  <img alt="Three ways to say what you mean: say nothing (gbc infers it), say a little (a //gbc: comment that go ignores), say it in GBC (a //go:build gbc twin file); every file still builds with go" src="docs/images/three-ways-light.svg">
</picture>

There are two ways to adopt it:

1. **As a checker.** Run `gbc check` to find ownership and borrowing
   bugs, and keep shipping with the usual Go tools.
2. **As a compiler.** When this project is ready and stable, both 
   the `go` and the `gbc` binaries are options to ship . A skill is planned so that your coding agent can make the needed changes.

### Try it

You need Linux, Go 1.26 or later, and gcc or clang:

```console
$ git clone https://github.com/srinikom/gbc.git && cd gbc
$ go build -o gbc ./cmd/gbc
$ ./gbc run ./path/to/your/package
$ ./gbc translate ./path/to/your/package   # what gbc inferred, and the //gbc: comments it needs
```

More commands are under [Commands](#commands).

### Compiling Go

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

gbc reads the package, infers ownership, lowers it to GBC (the core
language its checker and code generator work on) in memory and compiles
that; your files are never rewritten. Go code that relies on sharing is
reported at the Go line, with the directive that would accept it:

```go
func main() {
	a := []int{1, 2, 3}
	b := a
	b[0] = 9
	fmt.Println(a, b)
}
```

```
$ gbc run .
main.go:9:2: error[translate]: cannot translate: a is used after it was moved (at line 7); Go slices share their elements, GBC slices have one owner (add //gbc:clone above line 7 to copy here, which changes behavior if a copy is modified)
```

* Where the inference cannot decide, a `//gbc:` comment does
  (`//gbc:clone`, `//gbc:shared`, `//gbc:param xs=view`, ...): see
  [docs/directives.md](docs/directives.md), which shows every directive
  with an example. Errors name the directive that fixes them, `gbc
  translate` lists them and `gbc translate -w` inserts them.
* The language is detected per package; `-lang=go` or `-lang=gbc`
  forces it. `-clone` and `-rc` (as for `gbc translate`) allow copies
  and shared `rc` cells for the whole program; the directives are their
  per-site forms.
* What no directive expresses can be written in GBC syntax, in a
  `//go:build gbc` file beside a `//go:build !gbc` Go twin: see
  [GBC syntax: the escape-hatch dialect](#gbc-syntax-the-escape-hatch-dialect).
  GBC syntax anywhere else is deprecated.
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
  main.go:9:2: error[translate]: cannot translate: a is used after it was moved (at line 7); ...
  	main.go:9:2: note: in GBC: fmt.Println(a, b)
  	main.go:9:2: note: inferred: func main()
  ```

  It also lists every `//gbc:` directive that makes the program behave
  differently from Go (`//gbc:clone`, `take`, `shared`, `weak`, ...):

  ```
  $ gbc build -explain .
  main.go:19:2: note[divergence]: //gbc:weak: the field does not keep its object alive: it reads nil once no strong pointer is left (locals hold theirs to the end of their scope), where Go keeps the object
  ```

### Tests

`gbc test` runs a package's Go tests under GBC, with `go test`'s output
format and exit status:

```
$ gbc test ./...
ok  	example.com/stack	0.001s
$ gbc test -v -run Push .
=== RUN   TestPush
=== RUN   TestPush/empty
=== RUN   TestPush/one
--- PASS: TestPush (0.00s)
    --- PASS: TestPush/empty (0.00s)
    --- PASS: TestPush/one (0.00s)
PASS
ok  	example.com/stack	0.001s
```

* Test functions, subtests, `TestMain`, examples (`// Output:`),
  benchmarks (`-bench`, `-benchmem`), fuzz targets run over their seeds
  and corpus files (no `-fuzz` engine), `testing/fstest` and
  `testing/iotest`. Flags: `-run`, `-v`, `-short`, `-bench`, `-benchmem`,
  `-parallel N`, and `-leakcheck`, which fails a test that leaks memory.
  `-run` and `-bench` patterns cannot name subtests (no `/`).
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

## What gbc checks

Every example below is Go that `go` also compiles. Where gbc's output
differs from `go run`'s, both are shown; where gbc rejects the program,
the error is the one it prints. The GBC types named in the comments
(`ref[T]`, `mut[T]`, `view[T]`, ...) are what gbc infers; `gbc
translate` lists them, and you do not write them.

### Ownership and borrows

A value has one owner. Assigning a slice, map or pointer moves it, a
pointer receiver or `&x` borrows, and a borrow ends at its last use
([`0001-ownership-model.md`](docs/design/0001-ownership-model.md)):

```go
type Account struct {
	Owner   string
	History []int
}

func (a *Account) Deposit(n int) { a.History = append(a.History, n) }

func (a *Account) Count() int { return len(a.History) }

func main() {
	acct := Account{Owner: "ada"}
	acct.Deposit(10) // Deposit borrows acct mutably for the call
	r := &acct       // a shared borrow
	fmt.Println(r.Count())
	acct.Deposit(5) // ok: r is no longer used
	other := acct   // a move: acct is not used again
	fmt.Println(other.Owner, other.History)
} // other is destroyed here, with its slice
```

```
$ gbc run .
1
ada [10 5]
$ gbc translate .
GBC decisions:
  main.go:5: type Account struct { Owner string; History []int }
  main.go:10: func (a mut[Account]) Deposit(n int)
  main.go:12: func (a ref[Account]) Count() int
  main.go:14: func main()

ok: translates with no directives needed
```

If `r` is still used after the second `Deposit`, the two borrows
overlap:

```go
	acct.Deposit(5) // rejected: r is used on the next line
	fmt.Println(r.Count())
```

```
main.go:19:2: error[translate]: cannot translate: cannot borrow acct as mutable because it is also borrowed as shared; a view or borrow of acct is still used later (Go shares the data; reorder so the borrow ends first, or copy the data explicitly in Go)
```

### Sub-slices borrow

A sub-slice is a view of its slice, and the slice cannot grow or move
while the view is used
([`0003-slice-views.md`](docs/design/0003-slice-views.md)):

```go
// sum only reads v: inferred view[int], a shared borrow.
func sum(v []int) int {
	t := 0
	for _, x := range v {
		t += x
	}
	return t
}

// zero writes v's elements: inferred mutview[int].
func zero(v []int) {
	for i := range v {
		v[i] = 0
	}
}

func main() {
	s := []int{1, 2, 3, 4}
	fmt.Println(sum(s[1:3])) // 5
	zero(s[2:])
	fmt.Println(s) // [1 2 0 0]
}
```

```go
	v := s[1:]
	s = append(s, 5) // rejected: v still borrows s
	fmt.Println(v)
```

```
main.go:24:2: error[translate]: cannot translate: cannot assign to s because it is borrowed; a view or borrow of s is still used later (Go shares the data; reorder so the borrow ends first, or copy the data explicitly in Go)
```

### Closures

A closure that does not outlive its function borrows what it captures;
one that escapes owns it
([`0004-closures.md`](docs/design/0004-closures.md)):

```go
// counter's closure outlives the call: it owns n (moved into its
// environment, freed with the closure).
func counter() func() int {
	n := 0
	return func() int { n++; return n }
}

func main() {
	total := 0
	add := func(x int) { total += x } // borrows total while add is used
	add(2)
	add(3)
	fmt.Println(total)
	next := counter()
	next()
	fmt.Println(next())
	fs := []func() int{counter(), counter()} // owning closures can be stored
	fs[0]()
	fmt.Println(fs[0](), fs[1]())
}
```

```
$ gbc run .
5
2
2 1
```

A borrowing closure holds its borrow while it is used, so reading
`total` between two calls of `add` is rejected:

```go
	total := 0
	add := func(x int) { total += x }
	add(2)
	fmt.Println(total) // rejected: add, used below, borrows total
	add(3)
	fmt.Println(total)
```

```
main.go:9:2: error[translate]: cannot translate: cannot use total because it is mutably borrowed
```

### Interfaces and errors

An interface value owns a box; methods that change their receiver are
`mut` methods of the interface, and type assertions borrow
([`0005-interfaces.md`](docs/design/0005-interfaces.md),
[`0028-error-wrapping.md`](docs/design/0028-error-wrapping.md)):

```go
type Shape interface {
	Area() float64
	Scale(f float64)
}
```

```go
func main() {
	shapes := []Shape{&Circle{1}, &Rect{2, 3}} // the boxes move into the slice
	for _, s := range shapes {
		s.Scale(2) // Scale changes its receiver: a mut method of Shape
	}
	if c, ok := shapes[0].(*Circle); ok { // c borrows the box
		fmt.Printf("%.2f\n", c.R)
	}
	t, err := total(shapes)
	fmt.Printf("%.2f %v\n", t, err)
	_, err = total(shapes[:0])
	wrapped := fmt.Errorf("total: %w", err)
	fmt.Println(wrapped, errors.Is(wrapped, ErrEmpty))
}
```

```
$ gbc run .
2.00
36.57 <nil>
total: empty true
```

### Method values

Method values are closures over the receiver
([`0006-method-values.md`](docs/design/0006-method-values.md)), and
multi-value arguments, embedded basic types and `fmt`'s `%T`, `%#v`,
flags and `*` widths work as in Go
([`0024-go-compat-gaps.md`](docs/design/0024-go-compat-gaps.md)):

```go
func main() {
	c := Counter{}
	twice(c.Inc) // borrows c mutably for the call
	get := c.Get // borrows c while get is used
	fmt.Println(get())
	fmt.Println(divmod(7, 2))
	fmt.Printf("%T %#v %*d\n", Tagged{}, Tagged{1, "a"}, 4, 7)
	var sh Shape = Sq{2} // boxed: the interface owns a copy
	fmt.Println(sh.Area())
}
```

```
$ gbc run .
2
3 1
main.Tagged main.Tagged{int:1, name:"a"}    7
4
```

### Maps

Maps are owned values. Iteration follows insertion order (one of the
orders Go allows), and printing sorts the keys as Go does
([`0007-maps.md`](docs/design/0007-maps.md)):

```go
	m := map[string]int{"b": 2, "a": 1, "c": 3}
	for k, v := range m { // insertion order: b, a, c
		fmt.Println(k, v)
	}
	fmt.Println(m) // sorted keys, as in Go
	counts := map[string][]int{}
	counts["go"] = append(counts["go"], 1)
	counts["go"] = append(counts["go"], 2)
	fmt.Println(len(counts["go"]), counts)
	var n map[string]int
	fmt.Println(n == nil, len(n))
	n["a"] = 1 // panics, as in Go
```

```
$ gbc run .
b 2
a 1
c 3
map[a:1 b:2 c:3]
2 map[go:[1 2]]
true 0
panic: assignment to entry in nil map
```

### Structs that borrow

A struct whose slice or pointer fields point into memory it does not
own is a borrowing struct (`//gbc:borrows`), and a result that points
into an argument says so (`//gbc:result borrows(x)`); the borrow
checker then follows those borrows across calls
([`0008-lifetimes.md`](docs/design/0008-lifetimes.md),
[`0025-translator-lifetimes.md`](docs/design/0025-translator-lifetimes.md)):

```go
// Tokenizer reads words out of a buffer it does not own.
//
//gbc:borrows
type Tokenizer struct {
	src []byte
	pos int
}
```

```go
	w2, _ := tz.Next()
	src[0] = 'O' // rejected: w1 and w2 still borrow src
	fmt.Println(string(w1), string(w2))
```

```
main.go:32:11: error[translate]: cannot translate: cannot assign to src[_] because it is borrowed; a view or borrow of src[_] is still used later (Go shares the data; reorder so the borrow ends first, or copy the data explicitly in Go)
```

The full example is in [docs/directives.md](docs/directives.md).

### Destructors and panics

Owned values are destroyed at the end of their scope, on every exit
path. A `Drop` method marked `//gbc:drop` is the destructor; panics
unwind, running deferred calls and then destructors, and `recover`
works as in Go ([`0009-panics.md`](docs/design/0009-panics.md)):

```go
type Guard struct{ name string }

//gbc:drop
func (g *Guard) Drop() { fmt.Println("drop", g.name) }

func div(a, b int) int { return a / b }

func run() (n int) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("recovered:", r)
		}
	}()
	g := Guard{"g"}
	_ = g
	return div(1, 0)
}
```

```
$ gbc run .
recovered: runtime error: integer divide by zero
drop g
0
$ go run .
recovered: runtime error: integer divide by zero
0
```

`-panic=abort` builds exit immediately on a panic instead (no destructors,
no deferred calls), with slightly smaller binaries. A `Close` method
marked `//gbc:closer` becomes the destructor of a type, so a file or
connection the program forgets to close is closed at the end of its
scope.

### Goroutines

Goroutines run on a user-space M:N scheduler (`GBC_MAXPROCS` worker
threads, 256 KiB stacks; `-sched=threads` for one OS thread per
goroutine; [`0017-scheduler.md`](docs/design/0017-scheduler.md)).
What a goroutine receives must hold no borrows, unless the goroutine is
scoped by a `sync.WaitGroup`, whose `Wait` ends the borrows; gbc lowers
Go's `wg.Add(1); go func() { defer wg.Done(); ... }()` to that
([`0010-concurrency.md`](docs/design/0010-concurrency.md)):

```go
	xs := []int{1, 2, 3, 4, 5, 6, 7, 8}
	results := make(chan int, 4)
	var wg sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- partial(xs, w)
		}()
	}
	wg.Wait()
```

Data races are compile errors. Go accepts this program (`go run -race`
reports `WARNING: DATA RACE`):

```go
	n := 0
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Go(func() { n++ })
	}
	wg.Wait()
```

```
main.go:12:9: error[translate]: cannot translate: cannot borrow n as mutable more than once at a time
```

### Locks and shared ownership

A `sync.Mutex` owns the data it protects: gbc infers which fields from
the lock regions, or `//gbc:guards` names them, and a guarded field
cannot be used unlocked. Pointers that Go shares become counted handles
where a directive says so: `//gbc:shared` (`rc[cell[T]]`, run-time
borrow checks), `//gbc:shared sync` (`arc[mutex[T]]`, for goroutines)
and `//gbc:weak` for back pointers
([`0011-sync.md`](docs/design/0011-sync.md),
[`0012-shared-ownership.md`](docs/design/0012-shared-ownership.md)):

```go
type Stats struct {
	mu   sync.Mutex //gbc:guards hits
	hits map[string]int
}

func (s *Stats) Hit(page string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hits[page]++
}
```

```go
// Two services share one *Config.
//
//gbc:shared
type Config struct{ Verbose bool }
```

### Packages

Programs can be split into packages of a module
([`0013-packages.md`](docs/design/0013-packages.md)), and modules can
`require` others (below, "Using dependencies"). Package-level variables
follow Go's initialization order. Every goroutine can reach them, so
one the program changes must be safe to share: an integer is lowered to
an atomic, and anything else needs a `sync.Mutex` declared just before
it (`var mu sync.Mutex` then `var registry = map[string]int{}`, used
under `mu.Lock()`):

```go
var counter int

var names = []string{"a", "b"}

func bump() { counter++ }
```

```
$ gbc translate -emit-gbc .
...
var counter atomic.Int64

var names = []string{"a", "b"}

func bump() { counter.Add(1) }
...
```

### Standard library

A GC-free standard library ([`0014-stdlib.md`](docs/design/0014-stdlib.md),
[`0015-stdlib-io.md`](docs/design/0015-stdlib-io.md)) provides 112 of
Go's 176 public packages, each a subset, with Go's behaviour
(differentially tested against Go): text and data (`fmt`, `errors`,
`strings`, `bytes`, `strconv`, `unicode`, `regexp`, `text/template`,
`encoding/json`, `xml`, `base64`, `hex`), `math`, `math/cmplx` and `math/rand`,
collections (`slices`, `maps`, `sort`, `cmp`, `iter`, `container/heap`,
`container/list`, `container/ring`), the OS (`os`,
`io`, `bufio`, `path/filepath`, `time`, `time/tzdata`, `os/exec`, `os/signal`,
`os/user`, `syscall`, `runtime/debug`, `runtime/metrics`),
networking (`net`, `net/url`, `net/http`, `net/netip`,
`net/textproto`, `net/mail`, `net/smtp`, `mime/multipart`,
`net/http/httptest`, `net/http/httputil`, `net/http/cookiejar`,
`net/http/httptrace`, `net/http/cgi`, `net/http/fcgi`), concurrency (`context`,
`sync`, `sync/atomic`), `log`, `log/slog`, `log/syslog`, `reflect` (read-only),
`flag`, `testing`, compression and archives (`compress/*`, `archive/tar`,
`archive/zip`). Per-package and per-function coverage, and what is
missing (`math/big`, public-key `crypto`, `database/sql`,
...): [docs/stdlib-coverage.md](docs/stdlib-coverage.md), generated by
`make stdcov`. Go code
calls it as it calls Go's: gbc maps each call onto the library's
signatures, which say what is borrowed. Files close when their owner is
destroyed, and the leak check also reports unclosed descriptors:

```go
func parse(line string) (string, int, error) {
	k, v, ok := strings.Cut(line, "=")
	if !ok {
		return "", 0, fmt.Errorf("no '=' in %q", line)
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return "", 0, fmt.Errorf("parse %s: %w", k, err)
	}
	return k, n, nil
}

func countLines(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		n++
	}
	return n, sc.Err()
}
```

### Generics

Generics are monomorphized
([`0023-generics.md`](docs/design/0023-generics.md)). A generic body is
checked for every type its constraint admits, and GBC never copies a
value that may own memory implicitly: a type parameter whose values the
body copies is inferred `copyable`, and an instance with a string or
slice is rejected:

```go
// First copies an element of xs: GBC infers T copyable.
func First[T any](xs []T) T { return xs[0] }

func main() {
	fmt.Println(First([]int{1, 2}))
	fmt.Println(First([]string{"x", "y"})) // rejected: strings are not copied implicitly
}
```

```
main.go:10:14: error[translate]: cannot translate: string does not satisfy copyable (type argument for T of First): string is not implicitly copyable
```

## GBC syntax: the escape-hatch dialect

GBC syntax is the lowered form's language: `ref[T]`, `mut[T]`,
`view[T]` and `mutview[T]` borrows, `clone(x)`, `take(x)`, `mut(x)`,
owning closures `&func`, `rc`/`weak`/`cell`/`arc`, `mutex[T]`/
`rwmutex[T]` values, lifetime parameters (`[a lifetime]`), `copyable`
and `cloneable` constraints. `gbc translate -emit-gbc` and `-explain`
print it. It is not the language you write: since M53 it is accepted
only as an escape hatch, for what no directive expresses, in a file
tagged `//go:build gbc` beside a `//go:build !gbc` Go twin that `go`
compiles instead:

```go
//go:build gbc

package main

// each lends f every item in turn. No directive gives a func type a
// borrowed parameter, so this file is written in GBC.
func each(items mutview[Item], f func(it mut[Item])) {
	for i := range items {
		f(mut(items[i]))
	}
}

func Restock(items mutview[Item], n int) {
	each(items, func(it mut[Item]) { it.Qty += n })
}
```

```go
//go:build !gbc

package main

// forEach calls f with a pointer to every item.
func forEach(items []Item, f func(it *Item)) {
	for i := range items {
		f(&items[i])
	}
}

// Restock adds n to every item's quantity.
func Restock(items []Item, n int) {
	forEach(items, func(it *Item) { it.Qty += n })
}
```

The rest of the package is Go, and calls `Restock(items, 10)` as Go
does; `gbc run .` and `go run .` both print `[{bolt 13} {nut 15}]`.

* A function declared in both files must declare, in the gbc file, the
  signature its Go twin lowers to (`Restock(items mutview[Item], n
  int)` here); a mismatch is reported at the Go declaration with both
  signatures. That is why the callback helper has different names in
  the two files: `func(it *Item)` lowers to an owning pointer, not to a
  borrow. A `//gbc:` directive on the Go twin can set the lowered
  signature (`//gbc:result borrows(r)` makes `func (r *Ring) Window()
  ([]int, []int)` lower to `func (r ref[Ring]) Window() (view[int],
  view[int])`; `testdata/gosrc/twinlib`, `testdata/gosrc/mixed`).
* `gbc vet ./...` checks that every pair declares the same exported
  API.
* What needs the escape hatch today (docs/limitations.md, "Go source
  mode"; 0040, "Fixtures in Go"): function types with borrowed
  parameters or results (callbacks over borrowed elements, iterators
  that lend elements, closures returning borrows);
  generic code that returns a borrow without `//gbc:result` (`func
  First[T any](xs view[T]) ref[T]`; with the directive it is Go since
  M59); `rwmutex` values shared through `arc`, and
  `mutex[T]`/`cell` guards held across statements; borrows of map
  entries holding structs or numbers (`&m[k]`, `range mut(m)`; pointer
  and slice entries are Go since M59); `cloneable` interfaces; a struct
  with two independent lifetimes (queued as M55); reference variables
  declared before they are assigned; and code that uses `reflect`,
  `unsafe` or cgo, which GBC does not support in either syntax (use
  `//gbc:unsupported`, or a GBC twin that does without them).
* GBC syntax outside a gbc-tagged file still compiles, as GBC, with
  one warning per file:

  ```
  main.go:5:15: warning[gbc-syntax]: GBC syntax (ref) outside a //go:build gbc file is deprecated: write the file in Go with //gbc: directives (docs/directives.md), or tag it //go:build gbc beside a //go:build !gbc Go twin; -gbc-syntax silences this warning
  ```

  With `-strict` it is an error instead (`error[gbc-syntax]`; M53 T7
  step 2), and `-gbc-syntax` allows it; making the error the default is
  a later decision, once the directive gaps close. The standard
  library keeps GBC-syntax files where conversion was not possible
  (`maps`, `context`, `bufio`, the runtime-facing packages), and the
  checker's own tests of the dialect are in `testdata/gbcsyntax`.
* The dialect's rules are the design documents': ownership and borrows
  in [`0001-ownership-model.md`](docs/design/0001-ownership-model.md),
  views in [`0003`](docs/design/0003-slice-views.md), closures in
  [`0004`](docs/design/0004-closures.md), lifetimes in
  [`0008`](docs/design/0008-lifetimes.md), shared ownership in
  [`0012`](docs/design/0012-shared-ownership.md), generics in
  [`0023`](docs/design/0023-generics.md) and
  [`0026`](docs/design/0026-borrowing-generics.md).
  [docs/gbc-syntax.md](docs/gbc-syntax.md) gathers them in one
  reference: every construct with its Go equivalent and design
  document, and complete examples that `TestGBCSyntaxDocExamples` runs.

## Commands

```console
$ go build -o gbc ./cmd/gbc
$ ./gbc run examples.go
$ ./gbc run ./myprog        # a main package directory (imports via go.mod)
$ ./gbc check prog.go       # diagnostics only
$ ./gbc check ./mylib       # check a library package (no main needed)
$ ./gbc test ./...          # run the Go tests (go test's flags: -run, -v, -bench, -parallel)
$ ./gbc test -leakcheck .   # ... and fail a test that leaks memory
$ ./gbc build -leakcheck -o prog prog.go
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
`-emit-gbc` prints the GBC translation itself, for inspection
(docs/design/0016-translator.md). For the Go program

```go
func (s *Stack) Push(v string) { s.items = append(s.items, v) }

func shout(name string) string { return strings.ToUpper(name) + "!" }
```

```go
	var mu sync.Mutex
	sum := 0
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(lo int) {
			defer wg.Done()
			s := total(nums[lo*2 : lo*2+2])
			mu.Lock()
			sum += s
			mu.Unlock()
		}(i)
	}
```

it prints (in part):

```
$ gbc translate -emit-gbc .
...
func (s mut[Stack]) Push(v ref[string]) { s.items = append(s.items, clone(*v)) }
...
func shout(name ref[string]) string { return strings.ToUpper(name) + "!" }
...
	sum := mutex(0)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Go(func() {
			lo := i
			s := total(nums[lo*2 : lo*2+2])
			_g := sum.Lock()
			(*_g) += s
			_g.Unlock()
		})
	}
...
```

Aliasing GBC cannot express without a decision (two owners of a slice,
map or pointer) is reported at the Go position; `-clone` copies (each
copy reported) and `-rc` shares pointers through `rc[cell[T]]`, for
the whole program, where a directive does it for one site.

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
main.go:14:2: error[translate]: use of moved value: m (moved at line 13, //gbc:move)
```

The category of an error in Go input is `translate`; `-explain` adds
the GBC lines and the inferred signature. GBC-syntax files report the
checker's own categories (`error[move]`, `error[borrow]`, ...).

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
testdata/run/       Go programs that must compile and run (golden output)
testdata/fail/      Go programs that must be rejected (annotated diagnostics)
testdata/gbcsyntax/ the checker's tests of the GBC-syntax dialect: run/, fail/
testdata/pkgs/      multi-package programs (each with a go.mod): run/ and fail/
testdata/translate/ Go programs and their golden translations; fail/: rejected
testdata/gosrc/     Go-source inputs: detection, build tags, twins, fail/, #line
testdata/gobyexample/ Go by Example (upstream copy) and its status manifest
bench/              benchmarks vs the Go toolchain (bench/go/: Go twins)
stdlib/             embedded standard library: Go with directives (gosrc/,
                    lowered by stdlib/lower) and GBC (_src/)
docs/design/        semantics, design proposals and decisions (one per feature)
docs/               requirements, known limitations, test inventory, performance
plans/, progress/   roadmap and agent working state (see AGENTS.md)
scripts/genroadmap/ generates ROADMAP.md and validates plans/
scripts/stdcov/     generates docs/stdlib-coverage.md (stdlib vs Go's API)
```

## Development

| Command | What it does |
|---------|--------------|
| `make check` | gofmt, `go vet`, roadmap check, `go test ./...` minus internal/driver's slow tests (must be green) |
| `make check-driver` | all of internal/driver: run fixtures, std differentials, mutations, fuzz seeds (before each plan's close-out) |
| `make sanitize` / `make tsan` | run fixtures under ASan/UBSan / ThreadSanitizer |
| `make fuzz` | fuzz the compiler (`FUZZTIME=60s`) |
| `make bench` | benchmarks vs Go; results go in [docs/performance.md](docs/performance.md) |
| `make roadmap` | regenerate [ROADMAP.md](ROADMAP.md) from `plans/` |
| `make stdcov` | regenerate [docs/stdlib-coverage.md](docs/stdlib-coverage.md) after changing `stdlib/` |

What the test suites cover: [docs/testing.md](docs/testing.md). Known
limitations: [docs/limitations.md](docs/limitations.md). How to work on the
repo (agents and humans): [AGENTS.md](AGENTS.md).

## Roadmap

See [ROADMAP.md](ROADMAP.md).

## Testing

```console
$ go test ./...                                   # all tests (needs a C compiler; make check skips
                                                  # internal/driver's slow ones, make check-driver runs them)
$ go test ./internal/driver -run TestRunFixtures -update   # refresh goldens
$ GBC_SANITIZE=1 go test ./internal/driver -run TestRunFixtures
$ go test ./internal/driver -fuzz FuzzCompile
$ go test ./internal/translate -run TestTranslateRun -update   # refresh translations
$ bench/run.sh
$ bench/translate.sh                              # translated vs hand-written GBC vs Go
$ make ecosystem                                  # Go-module corpus vs ecosystem/manifest.txt (network)
```

Requirements: Linux; Go 1.26 or later to build the compiler; gcc or
clang (GNU C statement expressions) for generated code.

## License

BSD 3-Clause, the same license as Go: see [LICENSE](LICENSE). The
standard library adapted from Go keeps Go's copyright notice, and the
Go by Example programs in `testdata/gobyexample` are CC BY 3.0: see
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

## AI Usage

* This repo is using following workflows and series of tests.
* Primarily been using Opus 5.5 and Astra 6.1.

```text
Workflow 1:
===========
                         human                        human
                         approves                     asks
┌──────────┐   ┌────────┐       ┌────────┐   ┌────────┐       ┌──────┐
│  plan &  │──►│ queued │──────►│ active │──►│ review │──────►│ done │
│  design  │   └────────┘       └───┬────┘   └────────┘       └──────┘
└──────────┘                        │
docs/design/   plans/queued/   plans/active/ close-out:       plans/done/
proposal                       + tasks.yaml  retrospective,
                                    │        docs
                                    ▼
                    ┌────────────────────────────────┐
                    │   one task per session/agent   │
                    │   todo → in_progress → done    │
                    └────────────────────────────────┘

Design Docs: docs/design/####-<design-name>.md
Each Plan is a milestone: plans/queue|active|done/M##-<milestone>.md
Tasks: T# inside plans/queue/M##-<milestone>.tasks.yaml

Workflow 2:
===========

simple fix ──► fix + regression test ──► fix: commit
or tweak                                 + progress/maintenance.md
(no plan, no design doc: only when no user-visible semantics change)
```

```text
Tests, checks, fast to slow

make check            ███            every task                       ~15 min
                                     gofmt, vet, tests, roadmap
make sanitize / tsan  ██████         runtime, codegen, stdlib changes
                                     ASan, UBSan, ThreadSanitizer
make check-driver     ████████████   once per plan, before close-out  ~30-60 min
                                     fixtures, differentials vs Go,
                                     mutations, fuzz seeds
make bench            ████████       performance work  →  docs/performance.md
```

## Help

If you like the idea and the direction,
[star the repo](https://github.com/srinikom/gbc/stargazers), file a
[GitHub issue](https://github.com/srinikom/gbc/issues), or reach out on
[X (@srinikom)](https://x.com/srinikom). If you can donate CPU/Token resources, appreciate your help - please get in touch.
