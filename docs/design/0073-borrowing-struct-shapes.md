# 0073 — Borrowing-struct shapes in real modules: owned copies in fields, library borrowing fields, shared-handle gaps

Status: implemented (M97, 2026-12-11; accepted under the human's delegation, 2026-12-09). No soundness question arises
on the chosen path. Decided under the delegation: 1 (A), owned copies
for sub-slice fields, not lifetimes; 2, `//gbc:clone` on fields and
types (and their hints forms); 3, converging suggestions and
store-site clones; 4, library borrowing structs as fields by
inference; 5, handle identity accepted; 6, `&local` of a shared type is
a handle; 7, B6 by borrow inference, Go's "the caller holds the lock"
left rejected (option (a)) and handed to M98 (0074). Plan:
M97-borrowing-struct-shapes (absorbs M93).
Builds on 0001 (ownership), 0008 (lifetimes), 0012 (shared ownership),
0016 (translator), 0025 (translator lifetimes), 0040 (Go-source mode:
directives, hints, the compatibility invariant, `//gbc:shared`,
`//gbc:weak`), 0049 (per-field lifetimes), 0052 (borrowing structs
across functions, boxes, `I[a]`, `maybe`), 0054 (empty slices), 0066
(round 3: exact-clone appends, M91 T7), 0072 (round 4: `sync.Map`
handles).

Every diagnostic quoted below was produced on main 4f8bd3f9 by `gbc
check`/`gbc run`/`gbc translate` (built from that commit) on a scratch
repro or on the corpus package in the module cache; every repro also ran
under `go run` with the output in its comment.

## Motivation

Eight corpus packages are blocked by borrowing-struct shapes
(docs/ecosystem.md "M96 re-run"): google/btree, gopkg.in/yaml.v3,
russross/blackfriday/v2, cpuguy83/go-md2man/v2 (two packages),
golang.org/x/mod/modfile, x/mod/zip (through modfile) and
x/mod/sumdb/storage; google/shlex reaches one later (M93). M96 reduced
them to seven shapes (repros B1-B7 in progress/M96-corpus-triage.md "T2
findings"):

| Shape | Today (`gbc check`, the repro) | Packages |
|---|---|---|
| B1 boxed borrowing struct returned | `Node borrows and cannot be passed to or returned from a function` | blackfriday (24 such errors), md2man |
| B2 borrowing struct as a callback parameter | same, plus `cannot be captured by an owning closure` | md2man (`roff.go:75`), blackfriday (`html.go:907`, `markdown.go:391`) |
| B3 in a slice / a field of another struct | `event borrows and cannot be stored in a slice or array`; `... cannot be a field of another struct` | yaml.v3 (`apic.go:110`, `decode.go:33-34`), modfile's `Comments` |
| B4 in an interface | `Line borrows and cannot be stored in an interface` | modfile (22 such errors), zip |
| B5 pointer field set to `&local` | `Tree.cow both owns and borrows its pointer` | btree |
| B6 struct literal storing the receiver | `cannot use m (type ref[Mem]) as type *Mem in struct literal; Go pointers into a value's storage cannot outlive a borrow in GBC` | sumdb/storage |
| B7 library borrowing struct as a field | `reference types (ref/mut/view/mutview/func) and borrowing structs cannot be stored in a struct field unless the struct declares lifetime parameters` | shlex |

Per package (`gbc translate` on the module cache): blackfriday 41
errors, all borrowing-struct ones; modfile 37 errors plus 52
`//gbc:clone` suggestions; yaml.v3 3 borrowing-struct errors before its
reflect errors (M92); btree 25; storage 2.

## Sites read before deciding

Every B1-B4 corpus case starts from a slice field set to a sub-slice.
Where the sub-slice comes from decides whether a lifetime can describe
it:

* **blackfriday** (v2.1.0). `Node` is a doubly linked tree (`Parent`,
  `FirstChild`, `LastChild`, `Prev`, `Next`) with byte-slice fields
  `Literal`, `content`, and through embedded structs `Destination`,
  `Title`, `Info`, `RefLink`. Block parsing stores sub-slices of the
  input (`container.content = content`, `block.go:203`) **or of a local
  buffer** (`child.content = rawBytes[:sublist]` with `rawBytes :=
  raw.Bytes()`, `block.go:1417`). `Parse` then walks the tree and calls
  `p.inline(node, node.content)`, whose leaves are `text(data[beg:end])`
  (`inline.go:80`, `node.Literal = s`, `inline.go:1222`): **children
  borrow their parent's `content`**, which `Parse` then sets to nil
  (`markdown.go:413`). `p.refs map[string]*reference` keeps `link`,
  `title`, `text` sub-slices. No code writes into these byte slices.
* **yaml.v3** (v3.0.1). The decoder's `parser` struct holds both the
  libyaml parser and the current event (`decode.go:31-38`: `parser
  yaml_parser_t; event yaml_event_t`), and `yaml_parser_parse(&p.parser,
  &p.event)` fills the event with the token's value (`value:
  token.value`, `parserc.go:581`) and with sub-slices of the parser's
  own comment buffer (`head_comment = parser.head_comment[:i]`,
  `parserc.go:292`). **The event borrows a sibling field of the struct
  that holds it**, and the next parse needs the parser mutably while
  the event is still in place. The decoder copies every event field into
  a string right away (`string(p.event.value)`, `decode.go:237`).
  Nothing writes into them. The emitter keeps `events []yaml_event_t`
  (`apic.go:110`).
* **modfile** (v0.43.0). `Line.Token []string`; the parser stores the
  lexer's fresh `tokens` (`&Line{Token: tokens}`) and sub-slices of
  them (`&Line{Token: tokens[1:]}`); block conversion stores **one
  line's tokens into another node of the same tree**:
  `block := &LineBlock{Token: stmt.Token[:1], Line: []*Line{stmt}}`
  then `stmt.Token = stmt.Token[1:]` (`read.go:148-149`). `setVersion`
  writes `line.Token[1] = v` (`rule.go:142`), inside the line's own
  visible range; nothing appends to `Token`.

## Decisions

### 1. First decision: owned copies, not lifetimes, for sub-slice fields (B1-B4)

**Decided (delegated, 2026-12-09): option A**, owned copies through
decision 2's directive; B and C not pursued. The options:

* **A. The field owns a copy.** Every store of borrowed data (a
  sub-slice, a slice parameter, another value's field) into a marked
  slice field is a copy; the field is then always owned, the struct
  borrows nothing, and B1-B4 vanish for it: it can be boxed, returned,
  passed to callbacks, stored in slices, maps and interfaces like any
  owned struct. No checker rule changes: the output is owned GBC.
  It changes Go's sharing (a class 2 difference, 0040 decision 2), so
  under 0040's invariant it is only done where the source (or
  `gbc.hints`) says so: decision 2's directive, listed by `-explain`.
* **B. The field carries a lifetime.** Exact where the data is a
  borrow of an input that outlives the struct. For the corpus it does
  not work, and it needs new borrow-carrying forms:
  - blackfriday's children borrow their parent's `content` (an owned
    buffer in places, then set to nil): the tree borrows from itself,
    which no lifetime can name (0052 "self-referential fields"; Rust
    neither); its nodes are also shared and back-linked, so they would
    need `rc[cell[Node[a]]]` handles carrying a lifetime, and
    `p.refs` a map of borrowing values;
  - yaml.v3's event borrows the parser it sits next to and the next
    `yaml_parser_parse(&p.parser, &p.event)` needs the parser mutably:
    rejected in Rust too;
  - modfile's `LineBlock.Token` borrows a `Line` that the block then
    owns (`Line: []*Line{stmt}`): self-reference again; and `[]Expr`
    of borrowing lines needs borrowing values in slices (0008
    unresolved question "references inside slices").
  Borrowing values in slices, maps and `rc` handles are new
  borrow-carrying forms: each would be a **soundness decision for the
  human**. B is not recommended.
* **C. Shared arrays.** Sub-slices become counted handles on a shared
  array (`rc` slices), keeping Go's sharing exactly, self-references
  included. A new runtime type and representation for every such field
  and every slice flowing into it; far larger than A, and not needed
  by any corpus package (none writes the shared bytes). Not proposed;
  recorded as the route if a package that writes through shared
  sub-slices ever matters.

Why A is safe to delegate: it adds no ownership rule (copies are owned
values the checkers already verify) and weakens no rejection; it
extends an accepted directive (`//gbc:clone`, 0040, human-reviewed) to
a new target. Its behaviour difference is visible only when either side
is written after the store, or when Go code appends into the spare
capacity of a stored sub-slice (Go overwrites the source; the copy has
no spare capacity): none of the three packages does either (sites
above). Inferring the copy **without** a directive is not proposed: it
would break 0040's "anything else is rejected" invariant, which is the
human's.

Cost: one allocation and copy per store. blackfriday copies each
block's content and each leaf's literal (about two to three times the
input in total); yaml.v3 copies each event field (the decoder copied
them into strings anyway); modfile copies tokens (a few strings per
line).

### 2. `//gbc:clone` on a field or a type (the form of A)

**Decided (delegated)**, given decision 1.

* **Targets.** `//gbc:clone` above a struct field (in source, or
  `field T.f //gbc:clone` in `gbc.hints`), or above a struct type
  (`type T //gbc:clone`): the latter marks every field of `T` that
  qualifies (below), declared in `T` itself (an embedded struct is its
  own type and is marked on its own). Hints could not address
  statements (0040 "Hints file format": `//gbc:clone` "applies to a
  statement, which a hint cannot address"), so today blackfriday and
  yaml.v3, read-only in the module cache, have **no** way to ask for a
  copy; this form gives them one.
* **Qualifying fields.** A slice field whose element type's copy is
  exact and owns nothing (booleans, numbers, strings, and structs and
  arrays of them: the element rule of 0066 decision 2's spread
  appends). A field marked directly that does not qualify is an error
  (`//gbc:clone: Node.children holds *Node elements; a copy would not
  share them as Go does`). A marked type with no qualifying field, or a
  marked field that never receives borrowed data, is a stale directive
  (0040 T3).
* **Meaning.** A store into a marked field (`x.f = e`, a literal
  element `T{f: e}`, a multiple assignment) whose value is not an owned
  value moved in becomes `x.f = clone(e)`; owned values (`make`,
  literals, `append` results, conversions, an owned variable whose last
  use it is) move in unchanged, and an in-place re-slice `x.f =
  x.f[i:j]` stays in place (owned re-slices, 0066 decision 1). The copy
  keeps Go's nil-ness (a nil source gives a nil field, an empty non-nil
  one an empty non-nil field, 0054) and has `cap == len`. Reads of the
  field are unchanged (a view of the field's place).
* **Inference.** A marked field never makes its struct borrowing and
  never becomes `maybe` (0052 decision 4): the struct's other fields
  are inferred as before. The rejections of B1-B4 then do not arise for
  structs whose only borrowed data was in marked fields.
* **`-explain`.** One `note[divergence]` per marked field, at the
  directive (or the hints line), in source order:
  `read.go:274:2: note[divergence]: //gbc:clone: Line.Token owns a copy
  of each slice stored into it (3 stores), where Go shares the array`.
  docs/limitations.md lists the form with 0040's other class 2
  directives.

Accepted (Go, with the directive):

```go
type Node struct {
	//gbc:clone
	Literal []byte
}

func text(s []byte) *Node {
	n := NewNode()
	n.Literal = s // n.Literal = clone(s)
	return n      // a *Node box: Node owns its data
}

func parse(data []byte) []*Node {
	var out []*Node
	out = append(out, text(data[1:3])) // allowed: Node no longer borrows
	return out
}
```

```
# gbc.hints
github.com/russross/blackfriday/v2@v2.1.0
	type Node          //gbc:clone
	type LinkData      //gbc:clone
	type CodeBlockData //gbc:clone
	type ListData      //gbc:clone
	type reference     //gbc:clone
gopkg.in/yaml.v3@v3.0.1
	type yaml_event_t  //gbc:clone
	type yaml_parser_t //gbc:clone
golang.org/x/mod@v0.43.0
	type Line          //gbc:clone
	type LineBlock     //gbc:clone
	type Comments      //gbc:clone
```

(The hints are what decision 3's suggestions produce; the exact type
list per package is measured in the plan's corpus task.)

Rejected:

```go
type T struct {
	//gbc:clone
	kids []*T // error: //gbc:clone: T.kids holds *T elements; a copy would not share them as Go does
}

type U struct {
	//gbc:clone
	b []byte // stale: //gbc:clone: U.b never stores borrowed data
}
```

The behaviour difference, accepted and listed (`go run` prints `Xe`,
GBC prints `he`):

```go
data := []byte("hello")
n := text(data[0:2])
data[0] = 'X'
fmt.Println(string(n.Literal))
```

### 3. Suggestions that converge; the per-statement `//gbc:clone` at stores

**Decided (delegated)**: bugs of the existing M48 T4 rule, fixed as part
of A.

Today the "add //gbc:clone above line N to copy the stored slices"
suggestion names the line of the **rejection** (a use of the struct:
`case *Line:`, `n.Walk(...)`, `new(Line)`), and
`internal/translate/lifetimes.go` (`marked := marked &&
t.cloneSite(p.pos)`) accepts the clone only when every rejection site is
marked, although its comment and 0040 say "on every statement that
stores a borrowed slice". Measured:

* B2 with `//gbc:clone` above the **store** (`n.Literal = data[1:3]`):
  still `Node borrows and cannot be passed to or returned from a
  function (add //gbc:clone above line 20 ...)`; with it above the
  **use** only: `cannot use data[1:3] (type view[uint8]) as type
  []uint8 in assignment; a sub-slice borrows its slice in GBC (add
  //gbc:clone above line 9 ...)`: two directives, at two places, for one
  copy.
* modfile: `gbc translate -w` inserts the 52 suggested directives
  (above `case *Line:` and the like) and the next run asks for 52 again:
  it does not converge (rejections that are not slice stores, "stored in
  an interface", keep every rejection reported).
* `-clone` (the whole-program flag) makes B1 and B3 run (`el`, `1
  value`) but not B4 (`[]string` stores into a struct put in an
  interface stay rejected).

The fix:

* A borrowing-struct rejection whose struct borrows only through
  qualifying slice fields suggests decision 2's directive: in the
  package's own files `add //gbc:clone above field Line.Token (line
  274) to own copies of the slices stored into it, which changes
  behavior if either is modified afterwards`; for another module's
  package the `gbc.hints` line (`add "field Line.Token //gbc:clone" to
  gbc.hints under golang.org/x/mod@v0.43.0`), worded so the ecosystem
  harness counts it (`ecoFixRe`). One suggestion per field, at the first
  rejection, not one per rejection.
* A per-statement `//gbc:clone` above a **store** into a slice field
  copies that store; when every borrowed store into a field is so
  marked, the field is owned (the documented M48 T4 meaning). Use sites
  are not stores: a `//gbc:clone` above one is stale.
* `-clone` copies every borrowed store into any qualifying slice field,
  as if every field were marked (with its warning per store).

### 4. Library borrowing structs as fields (B7, from M93)

**Decided (delegated): reduces to existing rules.** GBC syntax already
accepts the target form; checked on main:

```go
//go:build gbc
type Tokenizer[a lifetime] struct {
	input bufio.Reader[a]
	count int
}
func NewTokenizer[a lifetime](r ref[io.Reader, a]) *Tokenizer[a] {
	return &Tokenizer[a]{input: bufio.NewReader(r)}
}
func (t mut[Tokenizer[a]]) Next() (byte, error) { t.count++; return t.input.ReadByte() }
// main: t := NewTokenizer(&r); b, _ := t.Next() -> prints 97, then 98 2
```

0008 allows a borrowing struct as a field of a borrowing struct naming
its lifetime; 0052 decisions 3 and 5 give the constructor and the box.
What is missing is translator inference:

* A field whose type is a library borrowing struct (`bufio.Reader`, by
  value, or `*bufio.Reader`, a box, 0052 decision 5) makes its struct a
  borrowing struct with that lifetime, as a `*S` box field does today
  (0052 T6, `boxfields.go`), for a struct with its own field list,
  non-generic.
* Go's `*bufio.NewReader(r)` (a dereference of a library constructor's
  `*T` result) is the GBC value result itself; `&Tokenizer{input:
  *input}` with `input := bufio.NewReader(r)` moves `input` in.
* The interface parameter passed to the library constructor (`r
  io.Reader`) becomes `ref[io.Reader, a]` with the struct's lifetime
  (0052 decision 3's "parameters stored into the result's borrowing
  fields").

Rejected (unchanged): ulid's shape, a `bufio.Reader` stored in an
`io.Reader` field of a struct that is sent or stored lifetime-free
(`cannot convert ... its value borrows`); a Tokenizer kept beyond its
reader (the checker's `cannot return a value borrowing from local ...`
at the Go line); `type Lexer Tokenizer` with conversions between them
(`(*Lexer)(NewTokenizer(r))`) needs M94 T12 (decision 7h of 0072) and
0052 T3's `type S T` rule for borrowing structs; this plan's B7 task
re-runs shlex after M94 T12.

### 5. Handle identity (B5, and the shared trees behind B1-B4)

**Decided (delegated, 2026-12-09): accept.**
`p == q` and `p != q` on two `//gbc:shared` handles of the same type
(`rc[cell[T]]`, `arc[mutex[T]]`) compare whether they point at the same
object, as Go compares pointers; `p == nil` is unchanged. Today:
`invalid operation: operator == not defined on n.cow (type
rc[cell[context]]); GBC has no pointer identity comparison (compare a
key field instead)`. 0012 lists `same(a, b)` as unresolved. It reads
no memory (two live handles, two addresses), so it is not a soundness
question; it is a language choice the project kept open. Needed by
btree (`n.cow == cow`, the copy-on-write test), blackfriday
(`nw.current == nw.root`, `p.oldTip != p.lastMatchedContainer`) and
modfile (`stmt == hint`) once their nodes are shared. A comparison of a
handle with a borrowed reference (`x == r.Syntax`, `ref[Line]` vs
`*Line`) stays rejected; weak fields compare after their upgrade (nil
when the object is gone, as a read of the field gives).

Accepted:

```go
//gbc:shared
type ctx struct{ gen int }
type node struct{ cow *ctx }
c := &ctx{}
n := node{cow: c}
fmt.Println(n.cow == c, n.cow != &ctx{}) // true true
```

### 6. The address of a local of a shared type (B5)

**Decided (delegated): reduces to 0040 shared handles.** With
`//gbc:shared` on btree's context type, the repro reports `-rc: cannot
share the address of c1; allocate the object with &context{...}`. Go
moves such a local to the heap; the GBC equivalent is a handle made
where the local is declared:

* A local `x` of a `//gbc:shared` type `T` whose address is taken
  (`&x`) is declared as a handle (`x := rc(cell(v))` for `x := v`, or
  for `var x T` the handle of the zero value), and every use of `x`
  goes through it (`x.f` borrows the handle, `&x` clones it, a value
  copy `y := x` copies the pointee as a value copy of `T` does). This is
  exactly Go's meaning: after `t.cow = &c1`, `c1` and `*t.cow` are one
  object.
* Only for locals of the function (not parameters, not range
  variables: their address is per iteration since Go 1.22, and a
  handle per iteration is a later extension), and not when `x` is
  captured by an owning closure or a goroutine (the existing rules for
  shared captures, 0046, apply first).

Accepted (btree's `Clone`, with the directive):

```go
//gbc:shared
type context struct{ gen int }
type Tree struct{ cow *context }
func (t *Tree) Clone() *Tree {
	c1, c2 := *t.cow, *t.cow // c1, c2 are handles from here
	out := *t
	t.cow = &c1
	out.cow = &c2
	return &out
}
```

Rejected: `&x` of a local of a type that is not shared keeps 0025's
borrow (and the "both owns and borrows" error when the field also
stores owned pointers); `&x` of a range variable of a shared type keeps
the `-rc` error.

btree as a package needs more than B5: its nodes are shared between a
tree and its clones and used from several goroutines after `Clone`
(`//gbc:shared sync`), its `FreeListG` guards itself with a mutex
(0040: a type both `shared sync` and mutex-guarded is an error), and it
is generic. This plan implements decisions 5 and 6 and records btree's
next blocker; it does not promise btree.

### 7. A struct literal storing the receiver (B6)

**Does not reduce to shared handles; reduces to existing borrow rules,
except Go's "the caller holds the lock".** Measured:

* The repro's plain shape translates and runs with `//gbc:shared` on
  `Mem` (prints `3`).
* sumdb's real shape does not: `tx` goes to `f(ctx, tx)` as a
  `Transaction` interface value and `*Mem` implements `Storage`: with
  `//gbc:shared`, `cannot use tx (type *memTx) as Transaction value in
  argument to f: an interface value may be sent to or shared between
  goroutines, and rc handles are not thread-safe`; with `//gbc:shared
  sync`, `arc[mutex[Mem]] does not implement Storage (missing method
  ReadOnly)`; and `Mem` has its own `sync.RWMutex`, which 0040 forbids
  together with `shared sync`.
* The borrow form is accepted by the checker today (GBC syntax, checked
  on main): `memTx[a]` holding `ref[MemGuarded, a]`, boxed into
  `Transaction[_]`, passed to `f func(tx Transaction[_]) int`, a
  parameter of the **interface method** `Storage.ReadOnly`; the program
  prints Go's result and the escape `leak = tx` is rejected (`cannot
  convert tx (type Transaction[_]) to Transaction in assignment: its
  value borrows`).

So B6 is translator inference over existing rules:

* a struct literal storing a pointer receiver or parameter into a `*T`
  field (`&memTx{m: m}`) makes that field a borrow (`ref[Mem, a]` /
  `mut[Mem, a]`) and the struct a borrowing struct (0052 decision 3,
  as a `//gbc:borrows` constructor), the literal a local box;
* a local box of a borrowing struct passed where an interface `I` is
  expected, to a call of a **borrowing function parameter** (`f`, not
  stored), makes `f`'s parameter type `I[_]` (an elided lifetime: the
  callback may use the value during the call, not keep it); where `f`'s
  type is in an interface method (`Storage.ReadOnly`), the interface
  method and its implementations take the same type, and callers'
  function literals get `I[_]` parameters (summaries carry it to
  importers).

**Decided (delegated, 2026-12-09): option (a), Go's "the caller holds
the lock" stays rejected and goes to M98 (0074).** In
sumdb, `ReadOnly` locks `m.mu` and calls `f(ctx, tx)`; `f` calls
`tx.ReadValue`, which reads `tx.m.table`, a field `m.mu` guards, without
locking: Go relies on the caller. GBC locks each guarded access outside
a lock region (0047), so the translation would lock `m.mu` again under
the held lock. Options: **(a)** leave it rejected after the inference
above and record it (expected next blocker of sumdb/storage, with
uuid's mutex-guarded state written in callees, M98); **(b)** build the
transaction from the held guard (`memTx[a]{g: mut[MemGuarded, a]}`
inside the lock region), exact only when nothing else of `tx` survives
an iteration (sumdb resets `tx.writes` each time) and so specific to
this shape; **(c)** a run-time check that the current goroutine holds
the lock when a guarded field is read through a stored pointer: an
access the checker cannot see, so it would be a **soundness decision
for the human**. Chosen: **(a)**: implement the inference,
record the next blocker, leave the lock question to M98 (0074) where
uuid raises the same one. (c) was not chosen, so no soundness question
arises here.

## Ownership invariants

* Decision 2 adds no ownership rule: a marked field is an ordinary
  owned slice; every store into it is an owned value (moved, or a
  `clone` of a borrow, whose loan ends at the copy). No struct becomes
  borrowing through a marked field, so no new place can hold a loan.
* Copies are made only where the source (or `gbc.hints`) says so; the
  translator never introduces one on its own (0052's "never introduces
  a clone" and 0040's invariant both stand). `-explain` lists every
  marked field.
* Decision 4 emits forms the checker already accepts (verified in GBC
  syntax); every translation is checked again, so a wrong inference is
  a rejection at the Go line, never an acceptance.
* Decision 5 compares two live handles' addresses; it reads no object
  and changes no count.
* Decision 6 makes a handle where Go makes a heap object: the local is
  only reachable through the handle afterwards; counts, `cell` borrow
  checks and destruction are 0012's.
* Decision 7 emits boxes and `I[_]` values the checker already bounds
  (0052 decisions 5-6): an `I[_]` callback parameter cannot be stored
  in a lifetime-free place (verified rejection). No guarded field is
  read without its lock (option (a)).

## Compatibility impact

* New: `//gbc:clone` on fields and types, and their hints forms (a
  class 2 directive, listed by `-explain` and in docs/limitations.md
  with the observable difference: writes to the source or the field
  after the store, and appends into a stored sub-slice's spare
  capacity, are not shared). Handle identity `==`/`!=`. Nothing that
  was accepted changes meaning.
* Translator: programs rejected before translate (B5, B6, B7 shapes,
  B1-B4 with the directive). The per-statement `//gbc:clone` at a store
  now does what 0040 says; a `//gbc:clone` that was placed at a use
  site because the old suggestion said so becomes stale (reported, with
  the field suggestion).
* `gbc translate` output changes only for structs that were rejected
  before, and for `-clone` runs that were rejected before.

## Not proposed

* Lifetimes for B1-B4 (decision 1, option B) and the new borrow-carrying
  forms it needs (borrowing values in slices, maps, `rc` handles).
  B1/B2 for structs that genuinely borrow an outer input would reduce to
  existing rules (GBC syntax already accepts a callback parameter of an
  elided-lifetime borrowing struct, `func(ref[Node]) int`, and rejects
  its escape: `cannot store a value borrowing from the data behind
  parameter m behind captured variable keep`), but no corpus package
  needs it after A; left for a later plan.
* Shared handles as interface values (`rc`/`arc` handles implementing
  their pointee's interfaces, handle-receiver methods satisfying an
  interface): modfile's next blocker after A (its `*Line` is in
  `File.Stmt []Expr` and in `Require.Syntax`, compared with `stmt ==
  hint`). Measured: `rc[cell[Line]]` cannot be an `Expr` (`rc handles
  are not thread-safe`), `arc[mutex[Line]] does not implement Expr
  (missing method Span)`. A follow-up plan.
* Shared byte arrays (decision 1, option C).

## Unresolved questions

* Go's "the caller holds the lock" (decision 7): M98 (0074).
* Whether a type-level `//gbc:clone` should also cover promoted fields
  of embedded struct types of the same package (blackfriday's `LinkData`
  in `Node`); proposed: no, each type is marked (suggestions name them).
* Range variables of shared types whose address is taken (decision 6).

## Bugs found while measuring (maintenance fixes, not this design)

* Codegen: `n := &Node{}; n.Literal = append([]byte(nil), data[1:3]...)`
  checks but the C compiler fails (`incompatible types when assigning to
  type 'gbc_x9abff...' from type 'gbc_x6d2d...'`): the temporary for the
  spread argument of `appendn` through a box (`GBC_NN` path) is declared
  as the slice type while it holds a view. The same store into a `var m
  Node` value works.
* Translator: an assignment through a `//gbc:weak` field's upgrade on
  the left (`n.LastChild.Next = child` with `LastChild` weak) is
  `n.LastChild undefined (type rc[cell[Node]] has no field or method
  LastChild)` and `no new variables on left side of :=`. blackfriday's
  `AppendChild` needs it once its tree is shared.

## Implementation notes

* **T1 (decisions 1 (A), 2).** `//gbc:clone` is accepted on a field and
  on a struct type (directive catalog; `field T.f //gbc:clone` and
  `type T //gbc:clone` in `gbc.hints`). `internal/translate/
  clonefields.go` resolves the marked fields before the borrowing-struct
  plan, which no longer takes them as candidates, so a marked field
  never makes its struct borrowing or `maybe`. Each store into a marked
  field (an assignment, a literal element) whose value is borrowed data
  (a sub-slice other than `x.f = x.f[i:j]`, a slice parameter, a global
  or a local used afterwards, another value's field or element) becomes
  `clone(e)` before inference, and the stored variable's use is a read
  (a stored slice parameter stays `view[T]`); any other value the GBC
  check then reports as borrowed or moved out of a place is copied by
  the repair (`cloneOK` covers every value stored into a marked field).
  The checker's owned-slice rules still apply after the copy: an
  in-place truncation `x.f = x.f[:hi]` stays in place, `x.f = x.f[i:]`
  is repaired by an exact clone (the old array is replaced). Errors:
  `//gbc:clone: T.kids holds *T elements; a copy would not share them
  as Go does` (any element that is not a number, boolean, string or a
  struct or array of them), `T.n is not a slice; ...`, `V has no slice
  field whose elements copy exactly ...`. A marked field or type that
  never receives borrowed data is reported by the stale check, worded
  `stale directive //gbc:clone: U.b never stores borrowed data, so the
  translation is the same without it (remove it)` (`V never stores
  borrowed data in its slice fields` for a type). `-explain` lists one
  note per marked field with the number of stores copied. Fixtures:
  `run/clone_fields.go`, `gosrc/clone_fields.go` (`TestCloneFields`),
  `translate/clone_fields.go`, `translate/fail/clone_fields_bad.go`,
  `translate/fail/clone_fields_stale.go`.
* **T2 (decision 3).** A rejected struct whose borrowed stores all go
  into slice fields (`sliceBorrowFields`) is reported with the field
  directive for each such field whose elements copy exactly (`add
  //gbc:clone above field Line.Token (read.go:274) to own copies of the
  slices stored into it, ...`; in another module's package `add "field
  Line.Token //gbc:clone" to gbc.hints under golang.org/x/mod@v0.43.0`),
  and the statement directive at each borrowed store into a field whose
  elements do not (`[]*Line`). Every rejection of the struct names the
  first suggestion (so the ecosystem harness classifies it needs-hints)
  and carries the same fix; `gbc translate`'s report lists a directive
  once with the rejections it fixes, and `-w` inserts it once. Default
  taken under the human's delegation of 2026-12-10 (pending review):
  per field, not the type directive, for structs with several such
  fields. The per-statement `//gbc:clone` now applies at the **stores**
  (every borrowed store in a marked statement makes the struct
  ordinary and copies them, planned before inference), and one above a
  use of the struct is an error ("stale directive //gbc:clone: it is
  above a use of Node, not a store into its slice fields (add
  //gbc:clone above field Node.Literal (line 9) instead)"; an error
  because a failing translation reports no warnings). `-clone` takes the
  same path for any struct whose borrowed stores are all slice stores,
  so B4 (stored in an interface) runs, with one `-clone` warning per
  store. x/mod@v0.43.0/modfile (scratch copy): 52 suggested directives
  before, asked for again on every `-w` run; now 4 (`Line.Token`,
  `LineBlock.Token`, `Comments.Before`, and the statement `stmt.Line =
  lines` of a `[]*Line`), and a second `-w` run asks for none.
  Fixtures: `translate/suggest/clone_b1.go`-`clone_b4.go`
  (`TestCloneFieldSuggestions` applies them with `-w` and runs them
  against go run), `gosrc/clone_store_site.go`,
  `translate/fail/clone_use_site.go`, `gosrc/hintsclone`
  (`TestCloneFieldHint`), `TestEcoStatus` cases.
* **T3 (corpus, 2026-12-10).** Hints each package needed (measured
  with `gbc translate -w`/`-hints` on scratch copies; docs/ecosystem.md
  "M97 re-runs"): blackfriday v2.1.0 `field Node.Literal`, `field
  Node.content`, `field reference.link`, `field reference.title` (plus
  15 statement copies in its own files); go-md2man those four as
  `gbc.hints` lines; yaml.v3 `field yaml_event_t.anchor`, `field
  yaml_event_t.tag`, `field yaml_parser_t.stem_comment`, `field
  yaml_comment_t.foot`; x/mod modfile `field Line.Token`, `field
  LineBlock.Token`, `field Comments.Before` (plus `stmt.Line = lines`,
  a `[]*Line` store, as a statement copy). The field form suffices
  everywhere: the type form was never needed.
* **T4 (decision 5).** The checker (`internal/types/expr.go`,
  `binaryHint`) accepts `==` and `!=` on two operands of one identical
  `rc` or `arc` type (`rc[cell[T]]`, `arc[mutex[T]]`, `arc[T]` of a
  `//gbc:shared arc` type); the IR (`binary` in
  `internal/ir/lower_expr.go`) reads both handles in place, as it reads
  strings, so neither is consumed and no count changes, and C compares
  the two object pointers. Still rejected: a handle with a borrowed
  reference (a method's receiver of a shared type is `ref[T]`: `n.cow
  == c` in a method of `ctx` is `mismatched types rc[cell[ctx]] and
  ctx`), handles of different types or of `rc` and `arc`, `weak`
  handles before their upgrade, ordering (`<`). A weak field compares
  through the upgrade the translator already emits for its reads (nil
  once the object is gone). `//gbc:shared arc` handles (0076), rejected
  before by `fail/shared_arc_eq.go`, now compare too; the translator's
  hint for two owned boxes says only shared handles compare by
  identity. Fixtures: `run/shared_identity.go` (gocompat: btree's
  copy-on-write test, a weak parent, a sentinel-terminated list, a
  `sync` and an `arc` type), `gbcsyntax/run/shared_identity.go`,
  `gbcsyntax/fail/shared_identity.go`, `gbcsyntax/fail/shared_identity_moved.go`
  (a moved handle is not compared), `fail/shared_identity.go`,
  `translate/fail/identity.go` (two boxes; it used `-rc`, which now
  translates).
* **T6 (decision 4).** `internal/translate/libfields.go`: a field
  declared alone whose type is a standard-library struct with exactly
  one type parameter, a lifetime (read from the embedded library's
  sources: `bufio.Reader`, `bufio.Writer`, `csv.Reader`, ...), by value
  or as Go's pointer, makes a non-generic struct that borrows nothing
  else a borrowing struct, its field written `bufio.Reader[a]` (as a box
  field, 0052 decision 5). A constructor storing the library
  constructor's result (`bufio.NewReader(r)`, `*bufio.NewReader(r)`, or a
  local holding it, stored as `x` or `*x`) is the struct's constructor
  (0052 decision 3) and the interface parameters it passes take the
  lifetime: `NewTokenizer[a lifetime](r ref[io.Reader, a]) Tokenizer[a]`;
  the `*` of Go's dereference is dropped (the GBC value moves in). A
  struct with `//gbc:borrows` keeps deciding its fields itself, and one
  that also borrows through another field is not translated (as
  before). The checker re-verifies every use: oklog/ulid's
  `bufio.NewReader(entropy)` in an `io.Reader` field keeps its rejection
  (`translate/fail/lib_field_iface.go`), and a tokenizer built over a
  reader made inside its constructor is `cannot return a reference to
  local variable` at the Go line (`translate/fail/lib_field_temp.go`).
  A `bufio.Writer` field over `os.Stdout` now translates too (the static
  writer). Fixtures: `run/lib_borrow_fields.go` (gocompat),
  `translate/lib_fields.go`. shlex's next blocker is the conversion
  `(*Lexer)(NewTokenizer(r))` of a borrowing struct returned by value
  (`type Lexer Tokenizer`), no plan yet.
* **T7 (decision 7).** `storeKind` (`internal/translate/lifetimes.go`):
  a pointer receiver stored into a `*T` field by a struct literal
  borrows it (an assignment such as blackfriday's `child.Parent = n`
  keeps its owning store: applying it to assignments, as T7 first did,
  turned blackfriday and go-md2man from needs-hints into
  blocked:borrowing-struct, found by T8's corpus re-run), so
  `&memTx{m: m}` makes `memTx[a lifetime] { m ref[Mem, a] }`. Default
  taken under the human's delegation of 2026-12-10 (pending review):
  only the receiver; a pointer parameter stored into a field stays an
  owning store (moved in), as before, since making it a borrow would
  change every constructor storing a pointer parameter. A function
  literal's own parameters of a borrowing struct (`func(tx *memTx)
  int`) take elided lifetimes. `internal/translate/callbackborrows.go`:
  a function-typed parameter `f` of a declared function (not of a
  defined function type, not a function used as a value) gets an
  inferred func spec (0048) when its type has a `*S` parameter for a
  borrowing struct `S` (`ref[S]`; `mut[S]` when a literal passed for `f`
  writes through it) or when the function calls `f` with a box of `S`
  (`&S{...}` or a local `x := &S{...}`) for a named interface parameter
  `I` (written `I[_]`). A directive's spec is kept. Where the function
  implements an interface method of the program, the method's parameter
  takes the spec and `implSpecs` gives it to every implementation; the
  function literals passed for `f` (to a function, a method or an
  interface method) take `I[_]` parameters (`litLifes`, written by
  `genFields`) or the borrowed modes (callbackRepair). The local box
  passed for `I[_]` stays a box (the interface value takes it), not a
  value (boxlocals.go). Found on the way: a nil comparison of a slice
  field that stores only owned data (sumdb's `tx.writes == nil`) no
  longer rejects a struct that borrows through another field.
  Fixtures: `run/callback_borrow_tx.go` (gocompat),
  `translate/callback_tx.go` (+ goldens), `translate/fail/
  callback_tx_keep.go` (`cannot convert tx (type Transaction[_]) to
  Transaction in assignment: its value borrows`, a field and a variable
  outside the callback), `translate/fail/callback_tx_return.go` (the
  literal returned beyond the local `Mem` it borrows). A method
  returning the literal to a caller that keeps it while the receiver
  lives translates (`func (m ref[Mem]) Begin() memTx`, elided lifetimes,
  0052 decision 3). x/mod/sumdb/storage's next blocker is not the
  guarded read: `ReadOnly`/`ReadWrite` hand the same `tx` to `f` in
  every iteration of their retry loop, and the `Transaction[_]` value
  takes the box (`mem.go:41`, `mem.go:65`: `cannot move captured
  variable tx out of a borrowing closure`); the guarded read under the
  caller's lock (M98) comes after it.
* **T5 (decision 6).** `internal/translate/sharedlocals.go`, a rewrite
  of the Go source before anything else is planned (with
  offsetfields.go's other rewrites): a local of a `//gbc:shared` struct
  type (generic ones too, `copyOnWriteContext[T]`) whose address is
  written (`&x`) and that is declared in a block by `x := e`, `x1, x2 :=
  e1, e2` (every name such a local), `var x T` or `var x T = e`, and
  never used inside a function literal, becomes Go's heap form: `x :=
  new(T); *x = e` (`x := &T{...}` for a literal), `&x` is `x`, `x.f` and
  `x.M()` go through the pointer, `x = e` is `*x = e` and any other use
  `(*x)`, a value copy. The rewritten program means what Go's does; the
  shared type's pointers are then rc handles (rc.go), so `x` is a
  handle and `&x` a clone. Parameters, results, range variables (the
  `-rc` error stays), package variables, locals captured by closures or
  goroutines, `x op= e` and `:=` redeclarations keep their diagnostics.
  Default taken under the human's delegation of 2026-12-10 (pending
  review): a local used inside any function literal is not rewritten
  (conservative; 0046's capture rules are not extended to it). Fixtures:
  `run/shared_local_addr.go` (gocompat), `translate/fail/
  shared_local_range.go`, `translate/fail/shared_local_unshared.go`.
  google/btree v1.1.3 (scratch copy, `//gbc:shared` on
  `copyOnWriteContext[T]`, then `//gbc:guards freelist` on
  `FreeListG.mu`): `Clone`'s `&cow1`/`&cow2` translate; the next
  blockers are generic types through the translator's helpers (the
  guarded struct of `FreeListG[T]` is declared without `T`,
  `btree_generic.go:93`; `Clone`'s box helper of `BTreeG[T]`, 635),
  methods called through a generic shared handle
  (`cow.Borrow().newNode undefined`, 240), `items[T]` in-place
  truncations as views (187-205), zero values of `T` (`make(items[T],
  n)`, 244), and `mut` methods called through shared nodes (284); the
  goroutine use of shared nodes after `Clone` was not reached.
