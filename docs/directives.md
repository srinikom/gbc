# `//gbc:` directives: reference

GBC compiles ordinary Go (`docs/design/0040-go-source-mode.md`). Where
the translator cannot infer an ownership decision, a `//gbc:` comment
states it. Directives are comments, so the go command ignores them and
the files keep building with Go (`TestGoStillBuilds`). This page lists
every directive; the design and its rationale are in 0040
("Implementation notes (M48)").

## Syntax

```go
//gbc:NAME [ARG ...]
```

* A line of its own, directly above what it applies to (a declaration,
  type spec, field, interface method or statement), or trailing on that
  line. No space after `//`, like `//go:` directives.
* Arguments are separated by spaces; quote one with spaces:
  `//gbc:unsupported "uses reflect"`.
* Above a top-level declaration with a doc comment, gofmt separates them
  with a `//` line; `gbc translate -w` writes it that way.
* A misplaced, unknown or malformed directive is an error at its line
  (`unknown directive //gbc:shard (did you mean //gbc:shared?)`,
  `//gbc:clone applies to a statement, not a field`).

## Directives

| Directive | On | Effect | Differs from Go? |
|---|---|---|---|
| `//gbc:param x=MODE ...` | function, method, interface method | Pins a parameter's mode: `own`, `ref`, `mut` (maps, pointers, strings, interfaces, structs), `view`, `mutview`, `own` (slices). The signature no longer follows the body. On an interface method, every implementation takes the mode, including those in other packages, which cannot otherwise change it (M49). | no |
| `//gbc:recv ref\|mut` | method with a pointer receiver | Pins the receiver mode. | no |
| `//gbc:result borrows(x)` | function, method | Pointer and slice results borrow from parameter or receiver `x` (accessors such as `func (inv *Inventory) At(i int) *Item`). `borrows(x, y)` lists several sources: each return is data of one of them, and the result borrows all of them. | no |
| `//gbc:mut` | interface method | The method mutates its receiver, so implementations in other packages may take `mut`. | no |
| `//gbc:clone` | statement | Copies where Go shares, for this statement only (the `-clone` flag, per site). | yes |
| `//gbc:take` | statement | Moves out of a field, element or reused variable and leaves it zero. | yes |
| `//gbc:move` | statement | The values the statement assigns or passes to owned parameters move, as in GBC, where Go copies a string or struct: a later use is "use of moved value", not repaired with a copy. Never reported stale. | no (stricter) |
| `//gbc:shared` | type | `*T` becomes `rc[cell[T]]`: shared owners, run-time borrow checks (the `-rc` flag, per type). | yes |
| `//gbc:shared` | `x := ...` or `var x = ...` of a map or slice | The value becomes `rc[cell[...]]`, shared by `y := x` copies in the same function; each statement borrows it at run time (a conflicting write panics). Use it only by index, slice, range or as a call argument. | yes |
| `//gbc:shared sync` | type | `*T` becomes `arc[mutex[T]]` for values that reach goroutines; each statement locks. | yes |
| `//gbc:weak` | `*T` field | A back pointer (parent, prev): `weak[cell[T]]`, so cycles don't leak; makes `T` shared if it is not marked. | yes |
| `//gbc:borrows` | struct type | The struct borrows (a lifetime struct, 0025); constructors returning its literal take the lifetime. | no |
| `//gbc:guards f g ...` | `sync.Mutex`/`RWMutex` field | The fields this mutex protects move into `mutex[...]`; accessing them unlocked is an error. | no |
| `//gbc:closer` | `Close` method | `Close` becomes the destructor: a value the program forgets to close is closed at the end of its scope; a second `Close` returns nil. | yes (second `Close`) |
| `//gbc:drop` | `Drop` method | Acknowledges that a method named `Drop` is GBC's destructor: it runs when the value is destroyed (end of scope, early return, panic), where Go never calls it. A `Drop` method without it is an error. Needs a pointer receiver, no arguments, no results. | yes |
| `//gbc:unsupported "why"` | function, method | GBC does not compile the body; reaching it is an error naming the reason, an unused one is allowed. | no (never runs) |

"Differs from Go" is class 2 of 0040: the directive is the
acknowledgement, and `-explain` lists every such site (below). A
`//gbc:closer` type's second `Close` returns nil without running, where
Go runs it again.

### Examples

```go
// Total sums xs; pinned so a later body change keeps the signature.
//
//gbc:param xs=mutview
func Total(xs []int) int

// At returns a borrowed element.
//
//gbc:result borrows(inv)
func (inv *Inventory) At(i int) *Item { return &inv.items[i] }

func main() {
	a := []int{1, 2, 3}
	//gbc:clone
	b := a // GBC copies; Go shares the array
	b[0] = 9
}

//gbc:shared
type Node struct {
	children []*Node
	//gbc:weak
	parent *Node
}

type Stats struct {
	mu   sync.Mutex //gbc:guards hits
	hits map[string]int
}

// Implemented in other packages: the modes are decided here.
type Sink interface {
	//gbc:mut
	//gbc:param xs=mutview
	Put(xs []int)
}
```

## Errors that a directive fixes

When the translator needs a directive, the error says which and where:

```
clone.go:13:2: error[translate]: cannot translate: a is used after it was moved (at line 11); Go slices share their elements, GBC slices have one owner (add //gbc:clone above line 11 to copy here, which changes behavior if a copy is modified)
```

The suggestion names the line (`above line N`), another file
(`above node.go:N`) or a type (`above type Node (line 4)`). A rejection
no directive fixes gets no suggestion. GBC never applies a directive by
itself.

## Tools

| Command | What it does |
|---|---|
| `gbc translate PATH` | Reports which directives the package needs, stale ones, what cannot be translated, warnings and the decisions GBC made. |
| `gbc translate -w PATH` | Inserts the needed directives into the Go files (only `//gbc:` and `//` lines change), repeating until none is missing; a second run changes nothing. Placeholders (`//gbc:guards FIELD...`) are left to you. |
| `gbc translate -pin PATH` | As `-w`, and pins the inferred modes of exported functions and methods outside `main` (`//gbc:recv`, `//gbc:param`), so API modes stop following bodies. |
| `gbc translate -hints PATH` | Writes the directives that packages of other modules need into the main module's `gbc.hints` (their files are read-only). |
| `gbc translate -emit-gbc PATH` | Prints the GBC translation (the old output). |
| `gbc build\|run\|check -explain` | Adds the inferred GBC to each error, and lists every class-2 directive site as `note[divergence]`. |
| `-strict` | A stale directive (one whose removal changes nothing) is an error, not a warning. Pins of exported API are never stale. |
| `gbc vet` | Checks `//go:build gbc` / `!gbc` twin files declare the same API. |

## Dependencies: `gbc.hints`

Packages of other modules cannot be edited, so their directives go in
`gbc.hints` next to `go.mod`, one section per package and module
version (`docs/design/0040-go-source-mode.md`, "Hints file format"):

```
example.com/counter@v0.1.0
	type Counter   //gbc:shared
```

Targets are `func F`, `func (T).M`, `func (*T).M`, `type T`, `field
T.f` and `method I.M`; statement directives cannot be hints. A section
for a version the build no longer uses is reported stale and not
applied.

## Escape hatches

* `//gbc:unsupported` for a function GBC should not compile.
* A `//go:build gbc` file written in GBC, with a `//go:build !gbc` Go
  twin declaring the same signatures (`gbc vet` checks them).
* `-clone` and `-rc` still apply to the whole program and warn at each
  site; the directives are their per-site forms.

Limits: `docs/limitations.md` ("Go source mode" and the directive
entries).
