# 0083 — Go's syntax packages: the AST as an owned tree

Status: proposed (plan kept queued: no corpus demand). The design
decisions were taken under the delegation on 2026-12-09: 1 (A), the AST
as an owned tree; 2 (a), comment copies with writes through them
rejected; 3; 4 (a), no object resolution; 5, internal identity maps
re-keyed and `ast.CommentMap` unsupported until 0084 decides node
identity; 6-9 as written; 10, the plan split (go/doc, go/build and
text/template/parse to M104-go-doc-build-template-parse; go/importer to
M78). No soundness decision is needed; the alternatives that would be
the human's (arena or shared AST handles, shared comment groups, a
goroutine-shared `FileSet`) were not chosen. Plan:
M77-go-syntax-packages. Builds on 0001
(ownership, borrows), 0003 (views), 0005 (interfaces), 0012 (shared
ownership), 0014 (standard library), 0016 (translator), 0034
(iterators: `iter.Seq[ref[T]]`), 0039 (cloneable interfaces), 0040 (Go
source, `//gbc:param` func specs), 0049 (per-field lifetimes), 0051
(borrowed interfaces), 0052 (owning struct fields), 0057 (library types
presented to Go differently from Go's declarations), 0067 (linked
containers: handles, the precedent for library pointers that GBC
cannot keep), 0072 decisions 8 and 12 (re-slices of a variable,
in-place delete/insert/truncate).

Items marked **Decision needed (soundness, the human)** would make GBC
accept something it rejects today on ownership, aliasing, lifetime or
concurrency grounds. **Decision needed (design)** items are open choices
with a recommendation. **Decided (delegated, 2026-12-09)** items add no checker
rule: what the library and the translator emit is checked again by
GBC's checkers.

## Motivation

Tools written in Go (formatters, linters, code generators, doc tools)
are built on `go/token`, `go/scanner`, `go/ast`, `go/parser`,
`go/printer` and `go/format`. None of them is in GBC
(docs/stdlib-coverage.md "Not provided"). No corpus package is blocked
on them today (ecosystem/manifest.txt has no `blocked:pkg:go/...`), so
the measure of success is the packages themselves: `format.Source`
over real Go files equal to Go's, and small tools that parse, inspect,
edit and print Go.

The question this design answers first is how GBC expresses Go's AST:
an interface-typed pointer graph (`ast.Expr`, `ast.Stmt`, `ast.Node`)
that the parser builds, tools walk with callbacks (`ast.Inspect`,
`ast.Walk`), edit in place and print. Three representations were
considered:

* **A. Owned tree.** Each node owns its children: `*ast.Ident` fields
  are owning boxes, `Expr`/`Stmt`/`Decl`/`Spec` fields are owned
  interfaces holding boxes, `[]Expr` slices own their elements.
  Traversals borrow. Go's AST has no parent pointers, so this is Go's
  own shape, *except* for five aliasing sites (decisions 2-5).
* **B. Arena with typed indices.** All nodes of a file in one arena
  owned by the `File`; every node pointer a handle (as `list.Element`,
  0067). `text/template`'s internal parse tree is stored this way
  (stdlib/gosrc/text/template/node.go, `nodes []node`, children as
  `int`). For a *public* AST this changes every field access of every
  tool (`call.Fun` would be a handle needing the arena, 0067 decision 3's
  "which list" problem on every selector), and Go programs build nodes
  with composite literals (`&ast.Ident{Name: "x"}`) that have no arena.
* **C. Shared handles.** `//gbc:shared` on every node type
  (`rc[cell[T]]`). Rejected by GBC's interface rule, checked on a
  scratch repro (a `//gbc:shared` `CommentGroup` stored in a `Node`):

  ```
  main.go:27:15: error[translate]: cannot translate: cannot use f.Fields[0].Doc (type rc[cell[CommentGroup]]) as Node value in variable declaration: an interface value may be sent to or shared between goroutines, and rc handles are not thread-safe (their counts are not atomic); use arc[T]
  ```

  `arc[mutex[T]]` (`//gbc:shared sync`) would lock on every field
  access of every node, and nested walks that write would panic or
  deadlock at run time.

### Evidence: the translator already infers A

Go 1.26.2's `go/ast` (purego file list), copied into a scratch module
and checked with `gbc check` (built from main 4f8bd3f9 plus the M94 T2
work in progress), stops at nine first-gate diagnostics. None is about
the tree's ownership; all come from `filter.go`'s in-place filtering
(`fields.List = list[0:j]`), which makes the inference call `FieldList`
a borrowing struct, and the cascade:

```
syn/ast/filter.go:411:11: error[translate]: cannot translate: decls is assigned a borrow (decls[0:i], line 464) and an owned value here: a variable declared without a value is a reference only when every assignment borrows (use two variables)
syn/ast/walk.go:145:11: error[translate]: cannot translate: FieldList borrows and cannot be stored in an interface
```

With `filter.go` set aside, the next gate (about 60 diagnostics) is
exactly the aliasing sites and identity maps this design decides:
`CommentMap` (`invalid map key type ast.Node`), `SortImports`
(`invalid map key type *ast.ImportSpec`), `resolve.go` (`ast.Object`
links), `ast.Print` (`invalid map key type any`, reflect `MapKeys`),
plus translator gaps (`walkList`'s generic constraint, `QuotedPrefix`).
A hand-written owned AST with `Inspect` (scratch repro `inspect`)
runs and prints what `go run` prints once `Inspect` borrows:

```go
//gbc:param n=ref f=func(ref)
func Inspect(n Node, f func(Node) bool) { ... }
```

Re-survey of all packages (first gate, same build; the plan's table is
from 2026-12-05):

| package | lines | first-gate now | first blockers |
|---|---|---|---|
| `go/token` | 1458 | 29 | `tree.go` (Go 1.26's AVL tree with parent pointers: 22), `slices.BinarySearchFunc` missing, `defer RLock` |
| `go/scanner` | 1107 | 6 (+ token's) | `scannerhooks.StringEnd` nil function global, `ErrorList` element copies, `stripCR` view |
| `go/ast` | 3458 | 9, then ~60 | `filter.go` in-place filters, then decisions 2-6 |
| `go/parser` | 3832 | 9 | the `FieldList` cascade; `resolver.Visit` needs `node` owned |
| `go/printer` | 3757 | 9 | `printer.comments` both owns and borrows `File.Comments`; `nodeSizes map[ast.Node]int` behind it |
| `go/format` | 309 | 0 own | its imports |
| `go/build/constraint` | 693 | 23 | `panic(&SyntaxError{})` (16), interface `==`, owned interface results from borrows |
| `go/version` | 64 | 1 | `internal/gover` missing |
| `go/constant` | 1441 | 4 | lock/unlock in different blocks, `emptyString` global written |
| `go/doc/comment` | 2329 | 1 | `buf[:0]` re-slice (0072 decision 8) |
| `go/doc` | 2716 | 25 own | `doc.Func.Decl` points into the AST, `Obj` identity maps |
| `text/template/parse` | 2547 | 58 | recursive `stateFn` function type, nodes' `tr *Tree` back pointer |

## Decisions

### 1. The AST is an owned tree (representation A)

**Decided (delegated, 2026-12-09)**: A. A adds no checker rule
(the library is Go's source lowered with `//gbc:` directives and
`GBC (M77)` edits), so it is not a soundness question. B and C were
checked and rejected above; choosing either would put run-time checks
or shared ownership behind every node, which by 0067's precedent would
go to the human.

Go shape and GBC form:

| Go | GBC |
|---|---|
| `X Expr`, `Body *BlockStmt`, `List []Stmt` fields | owned: an owned interface holding a box, an owning box, an owned slice (0001, 0052) |
| node methods `Pos()`, `End()`, `exprNode()` | `ref` receivers (inferred) |
| `ast.Inspect(n, f)` | `n` borrowed (`ref[Node]`), `f` lends each node shared (`//gbc:param n=ref f=func(ref)`); decision 6 for callbacks that write |
| `ast.Preorder(n)` (Go 1.23) | `iter.Seq[ref[Node]]` lending nodes (0034 decision 2) |
| `ast.Walk(v, n)` | decision 6 |
| building nodes: `&ast.CallExpr{Fun: id, Args: args}` | moves `id` and `args` in |
| replacing a child: `call.Fun = e` | destroys the old child, moves `e` in |
| moving a child elsewhere: `x := call.Args[0]` with `call` still used | `use of moved value`/"cannot move out of ... behind a reference"; `//gbc:take` (leaves nil) or `//gbc:clone` (a deep copy; nodes have no `Drop`, so they are cloneable, 0039) |

Accepted (Go; prints what `go run` prints):

```go
fset := token.NewFileSet()
f, err := parser.ParseFile(fset, "x.go", src, parser.ParseComments)
if err != nil {
	log.Fatal(err)
}
ast.Inspect(f, func(n ast.Node) bool {
	if call, ok := n.(*ast.CallExpr); ok {
		fmt.Println(fset.Position(call.Pos()), len(call.Args))
	}
	return true
})
var buf bytes.Buffer
format.Node(&buf, fset, f)
```

```go
// A rewriter: rename every identifier x to y, then print.
ast.Inspect(f, func(n ast.Node) bool {
	if id, ok := n.(*ast.Ident); ok && id.Name == "x" {
		id.Name = "y" // decision 6: Inspect lends nodes mutably here
	}
	return true
})
```

Rejected (diagnostics from the scratch repros `collect` and `share`,
a hand-written AST of the same shape, today's build):

```go
var ids []*ast.Ident
ast.Inspect(f, func(n ast.Node) bool {
	if id, ok := n.(*ast.Ident); ok {
		ids = append(ids, id)
	}
	return true
})
```
```
main.go:54:22: error[translate]: cannot translate: cannot use id (type ref[Ident]) as type *Ident in argument to append; Go pointers into a value's storage cannot outlive a borrow in GBC (return an index or a copy instead)
```

```go
b := &ast.BinaryExpr{Op: token.SUB}
b.X = call.Fun          // moves call.Fun out of call
ast.Inspect(call, ...)  // Go shares the subtree
```
```
main.go:54:10: error[translate]: cannot translate: use of partially moved value: *e (e.Fun was moved)
```

The first rejection is the most common tool shape GBC cannot take
(collect, then rewrite). M77 adds an AST-specific hint to it when the
borrowed value is an `ast` node lent by `Inspect`/`Walk` ("rewrite the
node inside the callback, or collect positions"); the second is fixed
by `//gbc:clone` (a deep copy) where the program means to share.

### 2. Comments: `File.Comments` owns them, node `Doc`/`Comment` fields hold copies

Go's parser puts every `*CommentGroup` in `File.Comments` and the same
pointer in the `Doc` or `Comment` field of the node it documents
(`parser.go:219` `p.comments = append(p.comments, comments)`,
`parser.go:268` `p.leadComment = comment`). Under A one of them must
own the group.

**Decided (delegated, 2026-12-09)**: (a). Options considered:

* **(a) Copy.** `File.Comments` owns every group; the parser stores a
  deep copy in `Doc`/`Comment` (`//gbc:clone` in the parser, marked
  `GBC (M77)`). Reading either is Go's result. Writing through one is
  not seen through the other; since `go/printer` prints comments from
  `File.Comments`, an edit through `fn.Doc` would silently not be
  printed. So the translator **rejects a write into a comment group
  reached through a node's `Doc` or `Comment` field** (assigning the
  field itself, `fn.Doc = nil` or `fn.Doc = &ast.CommentGroup{...}`,
  stays allowed: it is Go's way to drop or attach a comment). Cost:
  doc comments are stored twice.
* (b) Index handles (`Doc` becomes an index into `File.Comments`):
  changes the field's type for every reader (`fn.Doc.Text()` needs the
  file); 0067 decision 3's "which file" problem.
* (c) Comment groups as read-only shared values (`arc[T]` with no
  cell): Go's sharing exactly, writes rejected at compile time; needs a
  new Go-source form ("shared, immutable") that GBC does not have.
  That would be a new ownership form: **the human's** if wanted.

Rejected under (a):

```go
fn.Doc.List[0].Text = "// Deprecated." // error: fn.Doc is a copy of the comment in f.Comments in GBC; edit f.Comments (or replace fn.Doc)
```

### 3. `File.Imports`: copies, writes through it rejected

`File.Imports` aliases the `*ImportSpec`s inside the file's import
`GenDecl`s (`parser.go:2546`). **Decided (delegated, 2026-12-09)**, same rule as
decision 2: the parser stores copies; a write into an `ImportSpec`
reached through `f.Imports[i]` is a translate error naming the
`GenDecl` route (x/tools' `astutil.RewriteImport` edits through
`f.Imports`; it needs that change). Reading `f.Imports` (the common
use: list a file's imports) is Go's result. Reason: no new rule; the
write rejection keeps the divergence from being silent.

### 4. Object resolution is not performed

`ast.Object`, `ast.Scope`, `Ident.Obj`, `File.Scope`,
`File.Unresolved` (all deprecated since Go 1.22) form a second graph
over the tree: many `Ident.Obj` share one `Object`, `Object.Decl`
points back at the declaring node, `File.Unresolved` aliases idents.

**Decided (delegated, 2026-12-09)**: (a). Options considered:

* **(a)** The parser always behaves as with `SkipObjectResolution`:
  `Ident.Obj`, `File.Scope` and `File.Unresolved` are nil. The types
  stay (`ast.NewScope`, `ast.NewObj`, `Scope.Insert/Lookup` work on
  values the program builds and owns; `Object.Decl` and `Data` are
  owned `any`; `Scope.Outer` an owning pointer); `ast.NewPackage` is
  `//gbc:unsupported` with a message pointing at go/types (M78). A
  program reading `id.Obj` gets nil where Go's parser would have set
  it: listed in docs/limitations.md and reported by `-explain` at the
  read (`note[divergence]`).
* (b) Objects in a per-file arena with handles (0067's form):
  faithful, but run-time-checked handles for a deprecated API; by 0067
  precedent the human's.

Go's own `go/doc` (`example.go` builds playable examples from
`Ident.Obj`) is the one in-tree user; it is outside this plan
(M104-go-doc-build-template-parse).

### 5. Node identity: `CommentMap`, `SortImports`, the printer's size cache, `ast.Print`

Go keys maps by node pointers: `ast.CommentMap` (`map[Node][]*CommentGroup`,
public), `SortImports` (`map[*ImportSpec][]cgPos`, internal), the
printer's `nodeSizes map[ast.Node]int` (internal), `ast.Fprint`'s
`ptrmap map[any]int` (internal, with reflection). GBC has no pointer
identity and no interface map keys (`invalid map key type ast.Node`).

* Internal maps: **Decided (delegated, 2026-12-09)**, `GBC (M77)` edits: `SortImports`
  indexes specs by position in the `GenDecl`; `nodeSizes` is keyed by
  (node kind, `Pos`, `End`), and nodes with an invalid position are not
  cached (two distinct nodes with the same kind and span print the same
  text, so the cached size is right; the differential test of decision
  9 checks it). `ast.Fprint`/`ast.Print` are rewritten as a type switch
  over node types (no reflection) or left `//gbc:unsupported` if that
  does not fit the task; either way listed.
* `ast.CommentMap`, `NewCommentMap`, `Update`, `Filter`, `Comments`:
  **`//gbc:unsupported` in M77** ("ast.CommentMap keys nodes by
  identity, which GBC does not have"). Keying by identity needs either
  references stored as map keys (a map that borrows the tree) or
  hidden node identities; both are M78's question (0084 decision 2),
  where `types.Info` needs the same thing. **Decided (delegated, 2026-12-09)** to
  defer; no M77 tool shape needs it.

### 6. `ast.Walk` and callbacks that write

From a scratch repro, Go's canonical visitor is rejected today:

```go
func (c *counter) Visit(n ast.Node) ast.Visitor {
	...
	return c
}
```
```
main.go:38:9: error[translate]: cannot translate: cannot use c (type mut[counter]) as Visitor value in return statement: an owned interface value cannot be made from a reference; ... (add //gbc:result borrows(c) above line 34 to return a borrow of c)
main.go:18:2: error[translate]: //gbc:result applies to a function, not an interface method
```

**Decided (delegated, 2026-12-09)**, no new checker rule (shape checked in the
`visitor` repro, which runs and prints Go's output):

* `Walk(v Visitor, node Node)` borrows the visitor mutably and the node
  (`//gbc:param v=mut node=mut`). `Visit(node Node) (w Visitor)`
  receives the node mutably (gofmt's `simplify` edits the nodes it
  visits) and returns nil, a new owned visitor (`return
  &scopeVisitor{...}`), or **itself**: the translator rewrites
  `return <receiver>` in a method satisfying `ast.Visitor` into
  `return ast.VisitorSelf()`, a library value meaning "continue with
  the same visitor"; `Walk` then walks the children with `v` and calls
  `v.Visit(nil)`. Any other borrowed visitor in a `return` stays the
  error above.
* `Inspect(node, f)`: the translator gives the callback literal the
  mode its body needs. If it writes through its parameter (a field
  assignment on a node it asserted, as in the rename example), the call
  becomes `ast.InspectMut(node, f)` (`node` borrowed `mut`, `f`
  `func(mut)`); otherwise `ast.Inspect` (`ref`). The callback's borrow
  ends when it returns, before `Inspect` descends into the (possibly
  replaced) children, so an edit cannot leave a dangling child.
* Rejected: a callback that stores the node it was lent (decision 1),
  a `Visit` returning a visitor borrowed from elsewhere, a callback
  given to `InspectMut` that also uses the root it walks (the root is
  borrowed mutably for the walk: `cannot borrow f as shared because it
  is also borrowed as mutable`).

### 7. `token.FileSet` has one owner; files are borrowed from it

**Decided (delegated, 2026-12-09)**:

* `token.NewFileSet()` returns an owned `*FileSet`; parse functions
  borrow it mutably (`AddFile`), `Position`, `File(p)`, `Iterate` borrow
  it shared. `fset.File(p)` and `fset.AddFile(...)` return `*token.File`
  borrowed from the set (`//gbc:result borrows(s)`); `go/scanner`'s
  `Scanner` holds the file mutably (`AddLine`) as a borrowing struct
  for the scan.
* `token.Pos` stays an `int`: nodes never point at the file set, so
  the tree and the set are independent owners (a program may drop the
  set and keep the tree).
* Go 1.26's file index is an AVL tree with parent pointers (`tree.go`,
  22 of token's 29 diagnostics). `GBC (M77)` replaces it with Go 1.21's
  sorted `[]*File` and binary search (same results; `AddFile` order is
  already increasing `base` in practice, `AddExistingFiles` inserts
  sorted). The `last` cache becomes an index.
* Go's `FileSet` is safe for concurrent use; GBC's is an owned value
  (Send), so goroutines parsing into one set are rejected as for any
  owned value ("captured by more than one goroutine"). Listed. A shared
  set (`arc[mutex[FileSet]]` behind Go's `*FileSet`, 0072 decision 5's
  pattern) would be a concurrency question for the human if a tool
  needs it.
* `FileSet.Read`/`Write` (gob-style `func(any) error` callbacks):
  `//gbc:unsupported` (GBC has no `encoding/gob`).

### 8. Parser, printer and the other packages are Go's source with `GBC (M77)` edits

**Decided (delegated, 2026-12-09)**: each package is Go 1.26.2's purego source under
`stdlib/gosrc/go/...`, lowered by `go run ./stdlib/lower`; every change
marked `GBC (M77)` and listed in docs/limitations.md. Known edits:

* `go/scanner`: `scannerhooks.StringEnd` (a nil package-level function
  variable set by `go/parser` tests only) becomes a named function
  returning `NoPos`; `ErrorList` methods index instead of copying
  `*Error` elements.
* `go/ast`: `filter.go`'s in-place filters use 0072 decision 12's
  in-place idiom (M94 T18) or an explicit rebuilt slice; `walkList`'s
  generic constraint (`*ast.Comment does not satisfy Node ... missing
  method End`) is a translator gap fixed in the task or worked around
  with per-type loops.
* `go/parser`: `parser` is a borrowing struct over the file and the
  scanner; comment and import copies (decisions 2, 3); `resolver.go`
  not lowered (decision 4); `ParseDir` (deprecated, returns
  `map[string]*ast.Package`) lowered if it costs nothing more than
  `os.ReadDir`, otherwise `//gbc:unsupported`.
* `go/printer`: `printer` borrows the node and `File.Comments` (0049);
  the `sync.Pool` of printers becomes a fresh printer per call;
  `nodeSizes` keyed per decision 5. `Fprint(output, fset, node any)`
  takes `node` as a borrowed `any` (`ref[any]`), so `format.Node(&buf,
  fset, f)` leaves `f` with the caller.
* `go/format`: `Node` re-parses before `SortImports` exactly as Go
  does (Go copies the AST that way too).
* `go/build/constraint`: `panic(&SyntaxError{...})` becomes a panic
  with an `error` value (an interface, which GBC panics accept);
  `Expr` simplifications compare by structure instead of interface
  `==`.
* `go/version` with `internal/gover` (added under `stdlib/gosrc/internal`).
* `go/constant`: math/big values (M73); the lock-step `mu.Lock`/`Unlock`
  in different blocks restructured into one block; `emptyString`
  computed in its initializer.
* `go/doc/comment` (needed by `go/printer` to reformat doc comments):
  the `buf[:0]` re-slice per 0072 decision 8.

### 9. Verification against Go

**Decided (delegated, 2026-12-09)**:

* Differential: `format.Source` of every `.go` file under Go 1.26.2's
  `src/go/...`, `src/fmt`, `src/strings`, `src/net/http` and the
  repo's own `internal/` (several thousand files) byte-equal to Go's
  `format.Source`; files that do not parse must give Go's first error.
  Token, scanner and parser tests print token streams, positions and a
  node dump (a type switch, not reflection) for a fixed corpus, equal
  to `go run`.
* Differential fuzz target (as M72/M73): random edits of valid Go
  files through `format.Source`, gbc against go, 60 s.
* gocompat run fixtures for tool shapes; fail fixtures for decisions
  1, 2, 3, 5, 6; `make sanitize` for all new tests (the library is
  pure Go: no `make tsan` unless a test uses goroutines).
* Performance: `format.Source` throughput on the differential corpus
  against Go, recorded in docs/performance.md.

### 10. Plan split

**Decided (delegated, 2026-12-09)**. 14 packages and 26 000 lines are
two milestones. M77 keeps what parse-inspect-edit-print tools need:
`go/token`, `go/scanner`, `go/ast`, `go/parser`, `go/printer`,
`go/format`, and the small leaves (`go/build/constraint`,
`go/version`, `go/doc/comment`, `go/constant`). Moved out:

* `go/doc`, `go/build` and `text/template/parse` to
  M104-go-doc-build-template-parse (queued): `go/doc` holds pointers
  into the AST it is given (`doc.Func.Decl`; Go documents that
  `doc.New` takes ownership of the AST, so these become moves) and
  builds playable examples from `Ident.Obj`, which decision 4 drops;
  `go/build` needs GOROOT and the go command at run time;
  `text/template/parse` is a separate tree (nodes carry a `tr *Tree`
  back pointer, a recursive `stateFn` function type).
* `go/importer` to M78: it produces `types.Importer`s and is useless
  without `go/types`; GBC cannot read gc export data, so only the
  source importer (over `go/build`) is realistic (0084 decision 5).

M94 is a dependency of T4 and T6 only (0072 decisions 8 and 12); the
library can be edited instead if M94 slips.

## Ownership invariants

* Every AST node has exactly one owner: its parent's field, slice or
  interface, or a local. Destroying a `File` destroys its tree and its
  comments once; copies made by decisions 2-3 are separate values with
  their own owner.
* Traversals (`Inspect`, `InspectMut`, `Preorder`, `Walk`) borrow the
  root for their duration and lend one node at a time to the callback;
  a lent node cannot be stored, so no reference to a node outlives an
  edit of its parent.
* `token.File` values are owned by their `FileSet`; a `*token.File`
  held by a scanner or returned by `fset.File(p)` borrows the set, so
  the set cannot add files or be dropped while it is used.
* No unsafe code, no externs, no `rc`/`arc` in these packages.

## Compatibility impact

Each item is listed in docs/limitations.md (go/ast, go/parser,
go/token sections), and those that a program can observe are reported
by `-explain`:

* Subtrees cannot be shared between two places of an AST (Go allows
  it); a `//gbc:clone` copies.
* Nodes lent by `Inspect`/`Walk` cannot be kept past the callback.
* `Doc`/`Comment` fields and `File.Imports` hold copies; writes
  through them are rejected (decisions 2, 3).
* `Ident.Obj`, `File.Scope`, `File.Unresolved` are always nil;
  `ast.NewPackage` unsupported (decision 4).
* `ast.CommentMap` unsupported (decision 5); `ast.Print`/`Fprint`
  possibly unsupported.
* `FileSet` is not shared between goroutines; `Read`/`Write`
  unsupported (decision 7).
* A `Visit` method returning its receiver works through
  `ast.VisitorSelf()` (decision 6); calling `v.Visit(n)` directly in
  user code and keeping the result as the same visitor is not
  supported (it returns the marker).

## Unresolved questions

* Node identity (`CommentMap`, and in M78 `types.Info`): references as
  map keys borrowing the tree, or hidden node IDs: 0084 decision 2 (the human's);
  if node IDs win, they would be a hidden field added to every node
  type later (unkeyed composite literals of ast types would then stop
  compiling; `go vet` already warns on them).
* Collect-then-rewrite tools (decision 1's first rejection): a
  path-based cursor (x/tools' `astutil.Apply`-like `Cursor` that can
  `Replace`/`Delete` during the walk) would cover most; left until a
  corpus tool needs it.
* Shared comment groups (decision 2 (c)) and a goroutine-shared
  `FileSet` (decision 7): the human's if a corpus tool needs them.
