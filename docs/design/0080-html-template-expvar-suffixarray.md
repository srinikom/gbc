# 0080 — `html/template`, `expvar`, `index/suffixarray`

Status: implemented (M81, 2026-12-11; accepted under the human's delegation, 2026-12-09). The human decided the
soundness questions on 2026-12-09: 3 (a), expvar's published variables
are thread-safe shared handles (`arc`) through the library-only
`//gbc:shared arc` directive (0076, the cross-plan decision); 5 (B),
one owned html/template set for now (no `New` method, `Lookup`,
`Templates`), handles later. `expvar.Func` uses 0081's static function
parameters (0081 decision 4 (a), "Amends 0013 and 0048"). Decided under
the delegation: 1, 2, 4, 6, 7 and 8 as written. Plan:
M81-html-template-expvar-suffixarray. Builds
on 0001, 0011 (`mutex[T]`, `rwmutex[T]`, atomics), 0012 (`arc`), 0013
(package-level variables and its 2026-12-06 function-pointer
amendment), 0014 (stdlib, internal library packages), 0038 (read-only
reflect, `text/template`, amendment A6), 0047 (`//gbc:guards`), 0048
(func-type specs), 0052 (borrowing structs), 0059 (registries), 0072
(decision 1 `sync.Once`, decision 5 `sync.Map`; the human chose 5 (B):
values as thread-safe shared handles).

Items marked **Decided (the human, 2026-12-09)** were soundness
questions; their options are kept as the record. **Decided
(delegated)** items add no checker rule.

## Motivation

Three packages of 8 275 lines (Go 1.26.2), none imported by a corpus
package (checked 2026-12-09 over every module in
`ecosystem/corpus.txt`). They serve different programs: web servers
render HTML with `html/template` (the safe counterpart of GBC's
`text/template`, M42) and publish counters with `expvar`;
`index/suffixarray` is a self-contained algorithm.

Re-survey on main (2026-12-09; Go's purego files copied into a module,
`gbc check`; for expvar the `internal/godebug` import, which GBC's
library has, was removed to reach the next gate):

* `index/suffixarray` (7): `suffixarray.go:37:7: cannot translate:
  ints borrows and cannot be a field of another struct` (`ints.slice`
  returns sub-slices of the index's own arrays) and six `ints.int32 is
  compared with nil; GBC references are never nil`.
* `expvar` (9 at the second gate): `sync.Map is not supported`;
  `cannot call mutating method expvar.Var.String through a shared
  reference v`; `slices.Insert` and `slices.Delete are not provided by
  GBC's package slices`; `atomic.Value is not supported`;
  `http.HandlerFunc is not provided`; `runtime.MemStats` and
  `runtime.ReadMemStats are not provided`; `cannot use expvarHandler
  (type func(http.ResponseWriter, *http.Request)) as type
  *func(mut[http.ResponseWriter], mut[http.Request]) in argument to
  http.HandleFunc`.
* `html/template` (3): `var errorType uses package reflect
  (reflect.TypeFor), which GBC's reflect does not provide` (also
  `fmtStringerType`, `jsonMarshalType`). The first gate hides the real
  blocker: html/template is written against `text/template/parse`'s
  pointer tree (`*parse.ActionNode`, `*parse.ListNode`, ...), which GBC
  does not provide (M77; Go's parse nodes each keep a `tr *Tree` back
  pointer, and `gbc check` of Go's `text/template/parse` stops at its
  lexer's state functions), and on `text/template` API GBC's port
  lacks: `Funcs`, `Lookup`, `Clone`, `AddParseTree`, `Templates`,
  `DefinedTemplates`, `ParseFiles`, `ParseGlob`, `ParseFS`, the
  `Template.New` method, and the `Tree` field (docs/limitations.md,
  `text/template`).

## Decisions: `index/suffixarray`

### 1. The index's data (Decided (delegated, 2026-12-09))

Go: `New(data []byte) *Index` keeps `data` (no copy); `Bytes()` returns
it; `Lookup` results are offsets into it, which callers use to slice
their own `data`. GBC: `New` copies `data` into the index, as GBC's
`bytes.NewReader` copies its slice (0014). `Bytes()` returns a view of
the index's copy (borrowing the index). Exact unless the caller writes
`data` after `New` (which leaves Go's index inconsistent with its data;
Go documents that the bytes "must not be modified" for `Bytes()`); listed
in docs/limitations.md. Rejected alternatives: a borrowing `Index[a]`
(exact, but an index could not be a struct field or a global until M97
decides borrowing-struct fields, and `Read` fills the data itself); a
move of `data` (every caller that slices `data` with the offsets would
need `//gbc:clone`).

### 2. `ints` and nil (Decided (delegated, 2026-12-09))

`ints` is either an `[]int32` or an `[]int64`, told apart by `nil`. In
`stdlib/gosrc`: the index owns `ints` (two owned slices plus a `wide`
flag replacing the nil tests, exact because Go makes the used slice
with `make` even for empty data); `slice(i, j)` and the SA-IS
construction work on a borrowed `intsView` (`view` or `mutview` of the
active slice), a local value only (0052 decision 3), never a field.
`maxData32` (a test hook written by Go's tests) becomes a constant.

Implemented (M81 T1): `slice(i, j)` is replaced by offsets rather than
an `intsView` (lookups return the bounds `[i, j)` and read the index's
own array; `Read`/`Write` keep an offset), which needs no borrowed
value at all. The SA-IS construction (`sais.go`, and `sais2.go`
generated from it by Go's `gen.go`) works on Go's slice parameters,
with three edits because GBC cannot borrow two parts of one slice
mutably at once: the frequency cache is its own allocation (Go: the
first half of `tmp`, with the buckets in the second; a nil cache means
the buckets hold the counts, summed in place), the bucket slice is
`tmp[:textMax]` borrowed afresh for each scan, and the recursion copies
its subproblem text out of `sa` and uses `oldTmp` or Go's fallback
allocation as temporary space (Go: three disjoint parts of `sa`). The
results are Go's; the extra memory is transient (docs/limitations.md).

## Decisions: `expvar`

### 3. Published variables are shared with the caller

Go shape:

```go
var hits = expvar.NewInt("hits") // the registry and the caller share *Int
func handler(w http.ResponseWriter, r *http.Request) { hits.Add(1) }
expvar.Publish("queue", myVar)   // any Var, at any time
m := expvar.NewMap("errs"); m.Add("timeout", 1); v := m.Get("timeout").(*expvar.Int)
```

`NewInt`, `NewFloat`, `NewString` and `NewMap` return a pointer that
the package also keeps in its registry (`var vars Map`, a `sync.Map`
plus a key list under a `sync.RWMutex`), read by `/debug/vars` from
other goroutines; `Map.Get` returns a stored `Var` that the caller may
write through. Every type is already thread-safe in Go (atomics,
`sync.Map`, mutexes).

**Decided (the human, 2026-12-09): (a) — `*Int`, `*Float`, `*String`
and `*Map` are `arc` handles of Sync values, marked with 0076's
library-only `//gbc:shared arc` directive; `Map.Get` returns another
handle.** The question was whether a library constructor may return a
shared handle; the options considered:

* **(a) `arc` handles for the published types (recommended, chosen).**
  `*expvar.Int`, `*Float`, `*String`, `*Map` are `arc` handles of Sync
  values (0012): the registry keeps one, the caller another; `Add`,
  `Set`, `Value` take a shared receiver (atomics, a mutex for
  `String`'s value instead of Go's `atomic.Value`). The registry's
  `Map` stores `Var` values as 0072 decision 5 (B) stores `sync.Map`
  values (the human's choice), and `Map.Get` returns another handle.
  `Publish(name, v)` takes ownership of `v`, so a user `Var` that the
  caller keeps using must itself be such a handle (`//gbc:shared sync`
  type) or is moved. This is the same question as M80's `*sql.DB`; the
  human decided it once for library types: the library-only
  `//gbc:shared arc` directive of 0076 marks a type's pointer as an
  `arc` handle. expvar uses it; this design does not redefine it.
* **(b) No shared handles.** `NewInt` etc. return nothing usable
  (`expvar.NewInt("x")` publishes and the caller updates it with
  `expvar.Get("x")` and a type assertion each time); Go programs that
  keep the pointer (nearly all) are rejected. Sound; little value.

### 4. The registry and `expvar.Func` (Decided (delegated, 2026-12-09); `Func` by 0081 4 (a))

* `vars` is a package-level `Map` whose state is a `sync.Map` (M94 T7)
  and a key list behind a `sync.RWMutex` (`//gbc:guards keys`): a
  thread-safe global written after initialization through interior
  mutability, which 0011 and 0013 already accept. Not a 0059 registry
  (Go calls `Publish` from `main` and later), and not M98's question
  (no plain write after start-up).
* `cmdline` and `memstats` are concrete `Var` types in `expvar`
  (`String()` gives `json.Marshal(os.Args)` and of `runtime.MemStats`),
  not `Func` values: no function value is stored.
* `expvar.Func` (a user function published as a `Var`) needs an owned,
  thread-safe function value inside an interface; owning closures are
  not thread-safe (0048). The human chose static function parameters
  (0081 decision 4 (a), "Amends 0013 and 0048"): `expvar.Func`'s
  conversion takes a static function value, so `Func` of a named
  function or a capture-free literal is supported once M82 T4 has
  implemented the rule (M81 T6); a literal with captures is rejected.
* `Var.String` is called through shared references (the registry is
  read concurrently): GBC's `expvar.Var` declares `String` with a shared
  receiver, so a user type whose `String` mutates is not a `Var`.
* Library additions this needs (Go's API, each with a differential
  test): `slices.Insert`, `slices.Delete`, `http.HandlerFunc` (and
  `http.HandleFunc` taking a named function), `runtime.MemStats` and
  `runtime.ReadMemStats` (GBC fills the allocation counters its
  allocator keeps, `Mallocs`, `Frees`, `HeapAlloc`, `TotalAlloc`,
  `HeapObjects`, `Sys`, and leaves every garbage-collector field zero:
  docs/limitations.md). `expvar`'s `/debug/vars` JSON is then Go's
  with those values.

**Implementation (M81 T5, 2026-12-11).** `expvar` is Go 1.26.2's
`expvar.go` (stdlib/gosrc/expvar, edits in its package comment). `Int`,
`Float`, `String` and `Map` carry `//gbc:shared arc`; `String`'s value
is a string behind an `RWMutex` (`//gbc:guards`). The registry `vars`
is a package-level `Map` value (a `sync.Map` of 0072 5 (B) plus the
guarded key list). Defaults taken under the human's delegation of
2026-12-10 (pending review):

* **`Var` is cloneable** (0039; `var_gbc.go`). A value loaded from the
  `sync.Map` is a borrow of its hidden handle (0072 5), and Go's `Get`
  returns an owned `Var`: `Get`, `Map.Get` and `Do`'s `KeyValue` hold
  `clone(v)`. For the four handle types the clone is another `arc`
  handle of the same variable (decision 3 (a)'s "Map.Get returns
  another handle"); for other user types it is a copy, and a type that
  is not cloneable (it holds a mutex) is not a `Var`. Rejected
  alternative: a translator rule making `Get`'s result a borrow of a
  hidden handle, as for `sync.Map.Load` (more translator machinery for
  one package; the copy only differs for user pointer `Var`s written
  through after `Get`, docs/limitations.md).
* **`Map.Init` returns a borrow of its receiver** (`map_gbc.go`: the
  methods of an arc type share their receiver and cannot make a new
  handle). The translator binds a temporary arc receiver of a
  receiver-returning method as it does a temporary box (0070 decision
  2), so `m := new(expvar.Map).Init()` in a function becomes
  `m := new(expvar.Map); m.Init()`; as a package-level initializer it
  stays rejected (a global cannot hold a borrow). A new `Map` is empty,
  so `NewMap` does not call `Init`.
* `Map.Set` stores with one `Swap` (Go's `Load` then `LoadOrStore` or
  `Store` would need the moved value twice); its race with a concurrent
  `Set` of the same new key adds the key once, as Go's.
* `runtime.ReadMemStats` fills `Mallocs`, `Frees`, `HeapObjects` and
  `TotalAlloc` (the calling goroutine's counts plus those of exited
  goroutines); `HeapAlloc` and `Sys` are zero, not filled as written
  above: the counting allocator does not record the size of a freed
  block. `runtime` joins the translator's summarized packages, so
  `ReadMemStats(&m)` lends `m` mutably.
* `expvar.Func`'s methods were `//gbc:unsupported` until T6.

**Implementation (M81 T6, 2026-12-11).** `Func` is declared in
`func_gbc.go` as `type Func func(static) any` (0081's static function
type, M82 T4), with Go's `Value` and `String` (value receivers: a static
value is Copy); its Go twin `func.go` calls a copy of the receiver so
that the twin lowers to the same shared modes. A conversion
`expvar.Func(f)` is checked by 0081's `staticConv`: a named function or
a capture-free literal is accepted; a literal with captures, a function
variable or an owning closure is rejected ("cannot use a closure that
captures start as type expvar.Func in conversion: only named functions
and function literals that capture nothing are static function
values"). A `Func` is Copy, Send and Sync, so it is a cloneable `Var`
and the goroutine serving `/debug/vars` calls it. `cmdline` and
`memstats` stay concrete Vars (decision 4).
* `slices.Insert`/`slices.Delete` (0072 decision 12) and
  `http.HandlerFunc`/`HandleFunc` of a named function (M50) were
  already provided; no library change was needed for them.

## Decisions: `html/template`

### 5. Associated templates

Go's `*html/template.Template` is a handle: every template of a set
points at one shared `nameSpace` (`set map[string]*Template`, a
mutex, the escaper's state), and that set points back at each
template (a cycle). `t.New(name)`, `t.Lookup(name)` and `t.Templates()`
return more handles into the same set; `Parse` through any of them
changes what all of them see:

```go
base := template.Must(template.New("base").Parse(layout))
template.Must(base.New("page").Parse(page))  // adds "page" to base's set
base.ExecuteTemplate(w, "page", data)
if t := base.Lookup("nav"); t == nil { ... }
```

GBC's `text/template` has one value per set and no handles (M42:
"Go's associated Templates that share the set are not provided").

**Decided (the human, 2026-12-09): (B) — one owned value per set for
now; the `New` method, `Lookup` and `Templates` are translate errors.
Handles ((A), on 0076's `//gbc:shared arc`) are left to a later plan.**
The options considered:

* **(A) Shared handles.** A `*Template` is a handle: an `arc` of the
  set (definitions behind an `rwmutex`, below) plus the template's
  name, so the set holds no back pointers and has no cycle. `New`,
  `Lookup`, `Templates` return handles; `Clone` deep-copies the set
  into a new `arc` (exact: Go's `Clone` also copies the set, and
  html/template forbids cloning after execution). Exact sharing.
  Same handle question as decision 3 (a).
* **(B) One owned value per set (recommended, chosen; (A) later).** As GBC's `text/template`:
  `New(name)` (the package function), `Parse`, `ParseFiles`,
  `ParseGlob`, `ParseFS`, `Must`, `Execute`, `ExecuteTemplate`,
  `Delims`, `Option`, `Clone`, `DefinedTemplates`, `Name` work on the
  set; `{{define}}`, `{{template}}` and `{{block}}` work. The `New`
  *method*, `Lookup` and `Templates` are not provided (translate errors
  naming the alternative: `ExecuteTemplate` with the name, or one
  `Parse` of all definitions). Sound with no new rule; the common
  server pattern (`var tmpl = template.Must(template.ParseFiles(...))`,
  `tmpl.ExecuteTemplate(w, name, data)` from handlers) works.

### 6. Escaping once, executing concurrently (Decided (delegated, 2026-12-09))

Go escapes a template the first time it is executed, under the set's
mutex, then executes outside the lock; `Parse` after the first
`Execute` is an error. GBC: the set lives in an `rwmutex`; `Execute`
and `ExecuteTemplate` take a shared receiver, escape the named
template under the write lock if it is not escaped yet (Go's sticky
`escapeErr` per template), then execute under a read lock, so several
goroutines execute one global template set concurrently, as in Go.
`Parse` after an `Execute` returns Go's error ("html/template: cannot
Parse after Execute"). No `sync.Once` is needed (the rwmutex is the
whole state's guard; 0011).

### 7. Porting the escaper onto GBC's node store (Decided (delegated, 2026-12-09))

Open question of the plan: port the escaper to GBC's node store, or
switch `text/template` to Go's `text/template/parse` (M77)? **Port it.**
Go's parse tree is a pointer graph with a back pointer from every node
to its `Tree`; providing it needs M77's decision on `go/ast`-like
trees (index stores or shared nodes) and would re-do M42's executor.
GBC's store already holds every node kind html/template walks
(`ActionNode`, `IfNode`, `RangeNode`, `WithNode`, `TemplateNode`,
`TextNode`, `ListNode`, `CommandNode`, `IdentifierNode`, `BreakNode`,
`ContinueNode`) as indexes into an arena. Concretely:

* The node store and parser move from `text/template` into a
  library-only internal package (`internal/tmpltree`, 0014 amendment),
  imported by `text/template` and `html/template`. The escaper's
  edits (`ensurePipelineContains` appending escaper commands,
  renaming `{{template}}` calls to derived templates, rewriting text
  nodes) become index edits; derived templates
  (`name$htmltemplate_stateRCDATA...`) are new roots in the set.
* Escaper functions are not stored as function values: the executor
  calls them through a library-internal interface (an owned value of
  an empty html/template type, set once on the set): one call per
  argument with the value borrowed (`ref[any]`), so the content types
  (`template.HTML`, `JS`, `CSS`, `URL`, `HTMLAttr`, `JSStr`,
  `Srcset`) stay html/template's own named types and `%T` prints as
  in Go.
* The three `reflect.TypeFor` globals become type switches (`error`,
  `fmt.Stringer`, `json.Marshaler`); `indirectToStringerOrError`
  follows pointers with GBC's read-only reflect.
* `jsValEscaper` uses GBC's `encoding/json` (M42), so values JSON
  cannot encode in GBC give Go's error comment
  (`/* json: unsupported type */`-style) with GBC's message.
* `Template.Tree` and `AddParseTree` (they expose `*parse.Tree`) are
  not provided until `text/template/parse` exists (M77).
* `ParseFiles`, `ParseGlob`, `ParseFS`, `Clone`, `DefinedTemplates`
  are added to `text/template` too (same code), removing those
  limitations there.

Implemented (M81 T2): `stdlib/gosrc/internal/tmpltree` holds M42's
lexer and parser (Go source, its node fields exported: `Node`,
`NodeType`, `Parser`, `Tree`, `WriteNode`, `ErrorContext`) and the
set's store (`Arena`: the nodes of one parsed text; `Named`: a
template's arena and root); text/template's `Template` keeps
`[]tmpltree.Arena` and `[]tmpltree.Named` and an `esc tmpltree.Escaper`
field, nil in text/template. The executor calls a function name it
does not provide through `esc` when `esc.Escapes(name)`: one
`Escape(name, arg ref[any], i, n, st mut[EscapeState])` per argument
(an invalid value passed as a nil `any`, Go's `validateType`), the
result in `st.Out` or an error text in `st.Err` ("error calling
name: ..."). `ParseFiles` and friends parse each file as the template
of its base name in the set (Go's `t.New(name).Parse`); `io/fs` gains
Go's `Glob` and `GlobFS` for `ParseFS`. `DefinedTemplates` lists in
definition order (Go: map order); `Clone` deep-copies the store and
not the escaper. The store split and the Escaper protocol are defaults
taken under the human's delegation of 2026-12-10 (pending review).

Implemented (M81 T3): html/template's contexts, transitions and
escaping functions are Go's source in `stdlib/gosrc/html/template`
(edits listed in its doc.go). The escaping functions take the
stringified text and its content type; `escfuncs.go` maps the
`_html_template_*` names (Go's funcMap) to them and formats a call's
arguments one at a time (`escapeArg`: Go's `stringify` for one argument,
fmt.Sprint's operands with Go's spacing and nil skipping for several;
`_eval_args_` and `jsValEscaper` as Go's), so T4's `tmpltree.Escaper`
only forwards each borrowed argument. The `reflect.TypeFor` globals are
type switches; `jsValEscaper` marshals the borrowed value with GBC's
`encoding/json`. `Error.Node` is an unexported location string;
contexts are cloned where Go copies them and compare errors by their
fields (Go: pointer identity); `transitionFunc` is a switch over the
state. These are defaults taken under the human's delegation of
2026-12-10 (pending review).

Implemented (M81 T4): Go's escape.go is lowered over the node store
(`nodeRef` = arena and node index; the escaper owns the set's store
while it escapes, lent by text/template's GBC-only `TakeStore`/
`PutStore`; derived templates are copies of their template's arena in a
pool until a commit appends them; Go's second escaper of
`escapeListConditionally` is the same escaper with its edit state
swapped; range contexts a stack; maps iterated in sorted order).
`template_gbc.go` holds the set (`rwmutex[nameSpace]`: the text/template
set, the per-template escaping status (Go's `escapeErr`), the escaper)
and installs the `tmpltree.Escaper` (`escFuncs`) on the first commit.
`Clone` fails once escaping was attempted for any template (Go's
condition). The New method, `Lookup`, `Templates`, `Funcs`,
`AddParseTree` are `//gbc:unsupported` library methods (translate errors
with the alternative); the `Tree` field of both template packages is a
translator error. These are defaults taken under the human's delegation
of 2026-12-10 (pending review).

### 8. `Funcs` (out of scope, Decided (delegated, 2026-12-09))

`Funcs(template.FuncMap{...})` needs calls of arbitrary function values
from the executor (Go: `reflect.Value.Call`) and storing them in the
set, which must be Sync. Neither exists yet: M79 (0079, the human's
option (a)) adds `reflect.Func`, a GBC-only call that borrows the
function for one call, and 0081 4 (a) adds static function values. Both `text/template` and `html/template` keep `Funcs`
unsupported in M81, with a translate error naming the limitation.
Many real html/template programs use `Funcs`; this is the largest
remaining gap after M81 and should be planned once M79 and M82 T4 have
shipped.

## Accepted examples (Go)

```go
var tmpl = template.Must(template.ParseFiles("layout.html", "page.html"))
func handler(w http.ResponseWriter, r *http.Request) {
	tmpl.ExecuteTemplate(w, "page.html", data) // concurrent, escaped once
}
t := template.Must(template.New("x").Parse(`<a href="{{.URL}}">{{.Name}}</a>`))
t.Execute(os.Stdout, map[string]any{"URL": "javascript:alert(1)", "Name": "<b>"})
// <a href="#ZgotmplZ">&lt;b&gt;</a>, as Go

idx := suffixarray.New(data)
for _, off := range idx.Lookup([]byte("needle"), -1) { fmt.Println(string(data[off : off+6])) }

var hits = expvar.NewInt("hits") // 3 (a): an arc handle
hits.Add(1)
```

## Rejected examples

```go
template.Must(base.New("page").Parse(page))       // 5 (B): CANNOT: html/template.Template.New is not provided in GBC (templates of a set are not separate handles); parse every definition into base
t.Funcs(template.FuncMap{"up": strings.ToUpper})  // CANNOT: Funcs is not provided in GBC (no reflective calls of function values)
start := time.Now()
expvar.Publish("up", expvar.Func(func() any { return time.Since(start) })) // CANNOT: captures start (0081 4 (a): static function values only)
type counter struct{ n int }
func (c *counter) String() string { c.n++; return strconv.Itoa(c.n) }
expvar.Publish("c", &counter{})                   // error: *counter does not implement expvar.Var (String needs a mutable receiver)
```

## Ownership invariants

* The suffix array owns its data and arrays; views of them are local
  and borrow the index.
* Every published variable is a Sync value behind an
  `arc`; the registry and callers share it only through shared
  references; nothing in `expvar` holds a borrow.
* A template set is owned by one value (5 (B)); the
  escaper writes it only under the write lock, executions read it
  under read locks; derived templates are owned by the set; escaper
  functions are reached through an owned interface value of a Sync
  type, not stored function values.

## Compatibility impact

* New packages; `text/template` gains `ParseFiles`, `ParseGlob`,
  `ParseFS`, `Clone`, `DefinedTemplates`. Nothing accepted before is
  rejected.
* Differences from Go (docs/limitations.md): `suffixarray.New` copies
  its data; `Funcs`, `Lookup`, `Templates`, the `New` method (5
  (B)), `Tree`, `AddParseTree` not provided; `expvar.Func` accepts
  only named functions and capture-free literals (0081 4 (a)); `runtime.MemStats` garbage-collector fields are
  zero; a `Var` must have a non-mutating `String`.

## Unresolved questions

* Template handles (5 (A)) on 0076's `//gbc:shared arc`: a later plan.
* `Funcs` (decision 8), after M79 and M82 T4.
* Whether to keep html/template's escaping state per set or per
  executed name when the set is cloned after a failed escape (Go
  keeps it per template; the port follows Go).
