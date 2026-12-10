# Progress: M96-corpus-triage

## Current State  (rewritten each session)
**Closed 2026-12-09** (close-out under the human's delegation): T1 (b11a3d21) and T2 (024011ad) done; plan in plans/done/ with a retrospective. The plan change requests below were applied to M94 and M97 (queued); the harness fix is 1b6f9fe5. The triage lives in docs/ecosystem.md "M96 re-run"; the repros stay under "T2 findings" as M94's and M97's input.

## Decisions  (append-only, one line each)
- 2026-12-09 (planning, delegated): measurement only; no design doc. Order of the following plans agreed with the human: M94, M97, M92, M98, M80, M99, M76, M100.
- 2026-12-09 (T1): owners assigned by the first cause. Mechanical translator/library gaps go to M94 (also the two M94 already lists as design tasks: go-diff's view and dirhash); a struct holding a borrowed pointer (sumdb/storage `&memTx{m: m}`) to M97; uuid's mutex-guarded globals to M98; causes that need a language or library design no queued plan covers are "no plan".
- 2026-12-09 (T1): the triage covers each package's own status (the manifest's first column); the tests column is left as the manifest records it.

## Blockers
- (none)

## Log
- 2026-12-09: plan approved, tasks written.
- 2026-12-09: T1 — corpus re-run (GBC_ECOSYSTEM=1 GBC_ECOSYSTEM_DIAGS=1 GBC_ECOSYSTEM_REPORT -v -update-ecosystem, ok in 116 s), then `make ecosystem` against the rewritten manifest (ok, 95 s); `make check` green at 4dc27029 before the change (driver 2251 s); after it make fmt-check, go vet, the roadmap check and `go test ./internal/gosrc -run TestEco` ok; triage table in docs/ecosystem.md "M96 re-run". Bugs found (for M94 and a maintenance fix, not fixed here):
  - gorilla/mux: the translator infers `//gbc:result r` for `Route.Name`, which also stores `r` in `r.namedRoutes`, and then its own directive check rejects it (`route.go:149`); it is the package's only error, so it hides the 42 the M91 run reported.
  - harness: `ecoFixRe` (internal/gosrc/ecosystem_test.go) matches "add //gbc:" but not "mark notifyWaiters //gbc:locked mu", so x/sync/semaphore counts as `blocked:translate` although both its errors suggest a directive. With `//gbc:locked mu` added by hand on `notifyWaiters` (scratch copy), the next error is `semaphore.go:153`: "s.waiters undefined (type ref[semaphore.Weighted] has no field or method waiters)" inside the locked helper: an M94 bug.
  - go-humanize: math/big's fluent methods type their result as a borrow of the receiver (`mut[big.Int]`), so `var BigKiByte = new(big.Int).Mul(...)` cannot be a global (20 globals, plus `*big.Int` map values).

- 2026-12-09: T2 — 14 repros (B1-B7, N1-N7), each a Go program checked with `go run` (output in its comments) and `gbc check` (error quoted; built from b11a3d21) by extracting the code blocks of "T2 findings" into scratch files; missing library members from the T1 report; plan change requests for M94, M97, new plans and the harness. Repros kept here, not as fixtures (each is a gap the owning plan closes, with its own fixtures). Checks: make roadmap then the roadmap check ok, make fmt-check ok (no Go file changed).
- 2026-12-09: close-out: retrospective; M94 and M97 re-scoped from the requests; harness fix 1b6f9fe5.

## T2 findings: repros, missing library members (2026-12-09)

Every repro below is a complete Go program that `go run` runs (output
in its comment) and that `gbc check` (main at the T1 commit) rejects
with the error quoted. They are kept here, not as fixtures: each is a
gap a queued plan is to close, and its fixture belongs to that plan.

### M97: borrowing-struct shapes

GBC takes a struct to borrow when one of its slice fields is ever set
to a sub-slice (or a pointer field to `&local`) (0025, 0052). The
corpus structs do this, and then use the struct where a borrowing
struct may not go. Six shapes:

**B1. A boxed borrowing struct returned from a function** (blackfriday
`block.go:200` and 20 more, go-md2man through blackfriday). `Node`'s
`Literal` holds a sub-slice of the input; nodes are made by `NewNode`
and returned as `*Node`.

```go
package main

import "fmt"

type Node struct {
	Literal []byte
}

func NewNode() *Node { return &Node{} }

func code(data []byte) *Node { // Node borrows and cannot be passed to or returned from a function
	n := NewNode()
	n.Literal = data[1:3]
	return n
}

func main() {
	n := code([]byte("hello"))
	fmt.Println(string(n.Literal)) // el
}
```

**B2. A borrowing struct as the parameter of a callback closure**
(go-md2man `md2man/roff.go:75`, blackfriday `html.go:907`: `Walk(func(node
*Node, entering bool) WalkStatus)`).

```go
package main

import "fmt"

type Node struct {
	Literal []byte
}

func (n *Node) set(data []byte) { n.Literal = data[1:3] }

func (n *Node) Walk(visit func(n *Node)) { visit(n) }

func main() {
	n := Node{}
	n.set([]byte("hello"))
	count := 0
	n.Walk(func(m *Node) { // Node borrows and cannot be passed to or returned from a function
		count += len(m.Literal)
	})
	fmt.Println(count) // 2
}
```

Here the error adds a `//gbc:clone` suggestion because the store is in
the same package; in go-md2man the store is in blackfriday and the
error has none.

**B3. A borrowing struct stored in a slice or as a field of another
struct** (yaml.v3 `apic.go:110`, `decode.go:33-34`: `[]yaml_event_t`,
`parser.event yaml_event_t`).

```go
package main

import "fmt"

type event struct {
	value []byte
}

func (e *event) set(input []byte) { e.value = input[5:] }

type parser struct {
	events []event // event borrows and cannot be stored in a slice or array
}

func main() {
	var p parser
	var e event
	e.set([]byte("key: value"))
	p.events = append(p.events, e)
	fmt.Println(len(p.events), string(p.events[0].value)) // 1 value
}
```

**B4. A borrowing struct stored in an interface** (x/mod/modfile
`print.go:160`, `read.go:113` ...: `*Line` and `*LineBlock` as `Expr`;
x/mod/zip through modfile).

```go
package main

import "fmt"

type Expr interface{ Span() int }

type Line struct {
	Token []string
}

func (l *Line) Span() int { return len(l.Token) }

func (l *Line) set(toks []string) { l.Token = toks[1:] }

func main() {
	l := new(Line)
	l.set([]string{"require", "x", "v1"})
	var stmts []Expr
	stmts = append(stmts, l) // Line borrows and cannot be stored in an interface
	fmt.Println(stmts[0].Span()) // 2
}
```

(`gbc check` first reports `Line borrows and cannot be used as a type
here` at `new(Line)`.)

**B5. A pointer field set to the address of a local** (google/btree
`btree_generic.go:632`: `Clone` stores `&cow1` of a copied local; Go
moves the local to the heap, GBC reads it as a borrow, so `BTreeG`
borrows and every function taking or returning `*BTreeG` fails).

```go
package main

import "fmt"

type context struct{ gen int }

type Tree struct {
	cow *context
}

func New() *Tree { return &Tree{cow: &context{}} } // Tree borrows and cannot be passed to or returned from a function

func (t *Tree) Clone() *Tree {
	c1, c2 := *t.cow, *t.cow
	out := *t
	t.cow = &c1   // Tree.cow both owns and borrows its pointer
	out.cow = &c2 // same
	return &out
}

func main() {
	t := New()
	t2 := t.Clone()
	fmt.Println(t.cow.gen, t2.cow.gen) // 0 0
}
```

**B6. A struct literal storing the receiver pointer** (x/mod/sumdb/storage
`mem.go:35`: `tx := &memTx{m: m}` handed to the caller's callback).

```go
package main

import "fmt"

type Mem struct{ n int }

type memTx struct {
	m *Mem
}

func (tx *memTx) Read() int { return tx.m.n }

func (m *Mem) ReadOnly(f func(tx *memTx) int) int {
	tx := &memTx{m: m} // cannot use m (type ref[Mem]) as type *Mem in struct literal
	return f(tx)
}

func main() {
	m := &Mem{n: 3}
	fmt.Println(m.ReadOnly(func(tx *memTx) int { return tx.Read() })) // 3
}
```

**B7 (from M93). A library borrowing struct as a field** (google/shlex
`shlex.go:171`: `input bufio.Reader`).

```go
package main

import (
	"bufio"
	"fmt"
	"strings"
)

type Tokenizer struct {
	input bufio.Reader // reference types ... cannot be stored in a struct field unless the struct declares lifetime parameters
}

func NewTokenizer(s string) *Tokenizer {
	return &Tokenizer{input: *bufio.NewReader(strings.NewReader(s))} // invalid indirect of bufio.NewReader(...) (type bufio.Reader[a])
}

func (t *Tokenizer) Next() (byte, error) { return t.input.ReadByte() }

func main() {
	t := NewTokenizer("ab")
	b, _ := t.Next()
	fmt.Println(b) // 97
}
```

Packages per shape (first error first): blackfriday B1 (also B2, and
`reference` in a box); go-md2man x2 B2 (B1 through blackfriday);
yaml.v3 B3 (then reflect, M92); modfile and zip B4 (also `Comments`
as a field, B3); btree B5; sumdb/storage B6; shlex B7 (after an M94
conversion).

### Causes no plan owns

**N1. `errors.As` with an `interface{}` target** (pkg/errors `go113.go:31`).

```go
package main

import (
	"errors"
	"fmt"
	"io/fs"
)

func As(err error, target interface{}) bool { return errors.As(err, target) } // errors.As with a target of interface type interface{} is not supported

func main() {
	var pe *fs.PathError
	err := fmt.Errorf("wrap: %w", &fs.PathError{Op: "open", Path: "x", Err: fs.ErrNotExist})
	fmt.Println(As(err, &pe), pe.Path) // true x
}
```

**N2. A variable that is a new slice on one path and a re-slice on the
other** (agnivade/levenshtein `levenshtein.go:65`; later in samber/lo/it
`seq.go:688` and golang.org/x/text `internal/language/parse.go:138`).

```go
package main

import "fmt"

func row(n int) []int {
	var x []int // x is assigned a borrow (x[:n], line 11) and an owned value here
	if n > 4 {
		x = make([]int, n)
	} else {
		x = make([]int, 4)
		x = x[:n]
	}
	for i := range x {
		x[i] = i
	}
	return x
}

func main() { fmt.Println(row(2), row(6)) } // [0 1] [0 1 2 3 4 5]
```

**N3. Type aliases, and `sync.Map`** (x/sync/syncmap `map.go:18`;
lo/internal/constraints `ordered_go121.go:13`; `sync.Map` also in
x/mod/sumdb `cache.go:17`).

```go
package main

import (
	"fmt"
	"sync"
)

type Map = sync.Map // type alias is not supported by GBC

func main() {
	var m Map
	m.Store("a", 1)
	v, ok := m.Load("a")
	fmt.Println(v, ok) // 1 true
}
```

**N4. `uintptr`, and an interface in a constraint union**
(samber/lo/internal/constraints `constraints.go:20`, `:27`).

```go
package main

import "fmt"

type Signed interface{ ~int | ~int8 | ~int16 | ~int32 | ~int64 }
type Unsigned interface {
	~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr // undefined type: uintptr
}
type Integer interface{ Signed | Unsigned }

func Sum[T Integer](xs []T) T {
	var s T
	for _, x := range xs {
		s += x
	}
	return s
}

func main() { fmt.Println(Sum([]int{1, 2, 3}), Sum([]uint8{4, 5})) } // 6 9
```

Here the union of interfaces is reported as "cannot clone value of
interface type Signed" and "int does not satisfy Integer"; in lo (a
different layout) it is "interfaces in type unions are not supported".

**N5. `make([]T, n)` of a type parameter** (samber/lo/parallel
`slice.go:9`).

```go
package main

import "fmt"

func Map[T any, R any](xs []T, f func(T, int) R) []R {
	out := make([]R, len(xs)) // make([]R, n) needs zero values but element type R has none; start empty and append
	for i, x := range xs {    // cannot copy element of non-copyable type T out of xs
		out[i] = f(x, i)
	}
	return out
}

func main() {
	fmt.Println(Map([]int{1, 2}, func(x, i int) string { return fmt.Sprint(x * 10) })) // [10 20]
}
```

**N6. `sync.Map`** (x/mod/sumdb `cache.go:17`; x/sync/syncmap behind
its alias).

```go
package main

import (
	"fmt"
	"sync"
)

var cache sync.Map // sync.Map is not supported (package sync provides WaitGroup and CountingWaitGroup; ...)

func main() {
	cache.Store("a", 1)
	v, ok := cache.Load("a")
	fmt.Println(v, ok) // 1 true
}
```

**N7. `runtime.Caller` and `runtime.FuncForPC`** (pborman/getopt
`var.go:33`, `:37`, reached from oklog/ulid/cmd/ulid).

```go
package main

import (
	"fmt"
	"runtime"
)

func where() string {
	pc, _, _, ok := runtime.Caller(1) // runtime.Caller is not provided by GBC's package runtime
	if !ok {
		return "?"
	}
	return runtime.FuncForPC(pc).Name() // runtime.FuncForPC is not provided by GBC's package runtime
}

func main() { fmt.Println(where()) } // main.main
```

### Missing standard-library members the corpus reaches

From the T1 run (`GBC_ECOSYSTEM_REPORT`, plus the `sync` rejections the
report counts as translator messages). Own code and tests.

| Member | Packages that reach it | Owner |
|---|---|---|
| `sync.Once` | x/mod internal/lazyregexp, module, sumdb (also `client.go:85`); x/sync errgroup; cenkalti/backoff (`ticker.go:20`) | M94 |
| `sync.Map` | x/sync/syncmap (through the alias), x/mod/sumdb (`cache.go:17`) | no plan |
| `flag.Usage` | x/mod/gosumcheck (`main.go:64`) | M94 |
| `io.LimitReader` | x/mod/gosumcheck (`main.go:203`) | M94 |
| `os.DirFS` | bmatcuk/doublestar (`utils.go:121`) | M99 |
| `*os.File` as `io.ReadCloser` | x/mod/sumdb/dirhash (`hash.go:76`) | M94 |
| `net/http.HandlerFunc`, `FileSystem`, `FileServer` | julienschmidt/httprouter (`router.go:282`, `296`, `301`) | M99 |
| `runtime.Caller`, `runtime.FuncForPC` | pborman/getopt (dependency of oklog/ulid/cmd/ulid, `var.go:33`, `37`) | no plan |
| package `database/sql/driver` | oklog/ulid, Masterminds/semver | M80 |
| package `crypto/ed25519` | x/mod/sumdb/note (and its tests) | M76 |
| package `testing/quick` | dustin/go-humanize tests (`ftoa_test.go:11`) | M79 |

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- 2026-12-09 (T2) **M94 re-scope** (for the planning session). Build M94's task list from docs/ecosystem.md "M96 re-run", ordered by the packages whose first cause each fixes (later causes in brackets):
  1. `sync.Once` (4: x/mod internal/lazyregexp, module, sumdb, x/sync/errgroup; [backoff]); with it, lazyregexp's mutating method value `r.build` through a shared reference (the same 3 x/mod packages).
  2. Globals initialized from `*big.Int` methods whose result borrows the receiver (2: go-humanize, go-humanize/english): `var BigKiByte = new(big.Int).Mul(...)` and `map[string]*big.Int` of them.
  3. One package each, mechanical: `flag.Usage` and `io.LimitReader` (gosumcheck); `nil` for a func parameter (ulid/cmd/ulid, then getopt's `runtime.Caller`: no plan); a generic defined function type `OperationWithData[T]` (backoff, then `defer close`, `nil` channels); semver's pointer-parameter functions vs `cfunc` (then `database/sql/driver`, M80); `[32]byte` to a defined array type and `view[Hash]` to `[]Hash` (tlog); `Unwrap` returning a computed value (singleflight); a `//gbc:locked` helper that cannot see the guarded field `s.waiters` (semaphore, once the harness counts "mark ... //gbc:locked" as a directive); `*os.File` as `io.ReadCloser` (dirhash, then the existing borrowed-pointers design task); a func value into a nil-able func field (difflib); a value with a pointer-receiver `String` in an interface (pflag, then M92); a type assertion on an owned call result (toml/internal/tag); `&bytes.Buffer` as `exec.Cmd.Stdout` (homedir); `copy([]byte, string)` (httprouter, then M99 net/http); `*Tokenizer` to `*Lexer` conversion (shlex, then M97 B7); a callback closure capturing a borrowed receiver for `fs.WalkDir` (doublestar, then M99 `os.DirFS`).
  4. The inferred `//gbc:result r` that the directive check then rejects (gorilla/mux `route.go:149`, `Route.Name` stores `r` in a map): a bug that hides every other mux error; fix it first within the one-package group, then re-measure mux.
  5. Keep: go-diff's view of a slice it changes (design first).
  Drop from M94's Goal the items no corpus package reaches first (they stay as known bugs for later): the M74/M75/M84 list, unless the planning session wants them kept.
- 2026-12-09 (T2) **M97 re-scope**. M97's packages and shapes (repros B1-B7 under "T2 findings"): B1 a boxed borrowing struct returned from a function (blackfriday; go-md2man); B2 a borrowing struct as a callback parameter (go-md2man; blackfriday); B3 in a slice or as a field of another struct (yaml.v3; modfile's `Comments`); B4 in an interface (x/mod modfile, zip); B5 a pointer field set to `&local` that Go moves to the heap (btree); B6 a struct literal storing the receiver pointer (x/mod/sumdb/storage, new to M97); B7 a library borrowing struct as a field (shlex, M93). Every corpus case of B1-B4 starts from a slice field set to a sub-slice of the input (blackfriday `Literal = data[a:b]`, yaml.v3 event values, modfile tokens); the planning session should decide first whether those fields may instead own a copy (a `//gbc:clone`-like rule for fields, which changes Go's sharing) or must carry a lifetime, since that choice decides B1-B4 together. B5 and B6 are pointer-field shapes and may reduce to 0040 shared handles. Add x/mod/sumdb/storage to M97's package list.
- 2026-12-09 (T2) **Causes that need a new plan** (no queued plan owns them; repros N1-N7): `errors.As` with an `interface{}` target (pkg/errors); a variable that is owned on one path and a re-slice on another (levenshtein; also lo/it, x/text); type aliases and `sync.Map` (x/sync/syncmap, x/mod/sumdb, lo/internal/constraints); `uintptr` and interfaces in constraint unions (lo/internal/constraints); `make([]T, n)` of a type parameter and copies of a `T` out of a slice (lo/parallel); `runtime.Caller`/`runtime.FuncForPC` (getopt). Suggested grouping: one "Go language gaps" plan (aliases, uintptr, unions, generic zero values, owned-or-borrowed variables) and `sync.Map` with M94's `sync.Once`; `errors.As` with a run-time target type needs a design decision (soundness: no, but it changes errors.As[T]).
- Outcome 2026-12-09 (close-out): all four requests applied (M94 and M97 rewritten; the unowned causes folded into M94 item 6; harness fixed in 1b6f9fe5).
- 2026-12-09 (T2) **Harness (maintenance fix, not a plan)**: `ecoFixRe` in internal/gosrc/ecosystem_test.go should also match "mark ... //gbc:" suggestions (x/sync/semaphore).

