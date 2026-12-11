# 0016 — Go → GBC translator

Status: implemented (M14; see "Implementation" below). Builds on every earlier proposal; the rewrites it
performs were promised by 0003 (`[:]`), 0010 (`clone` of channels,
`wg.Go`), 0011 (`sync.Mutex` → `mutex[T]`), 0012 (shared ownership),
0013 (mutable globals), 0014 (borrowed stdlib arguments, sort
comparators) and 0015 (borrowed readers/writers).

## Motivation

GBC keeps Go's syntax but not its aliasing: values move, borrows are
explicit, and reference-like Go types (slices, maps, pointers, channels)
have one owner. Porting a Go program by hand means adding `&`, `mut(...)`,
`[:]`, `view`/`mutview` parameter types, `ref`/`mut` receivers and
`clone` calls in hundreds of places. `gbc translate` does that
mechanically, and says precisely where a program relies on aliasing that
GBC cannot express without a design decision by the programmer.

## Command

```console
$ gbc translate prog.go               # translated source on stdout
$ gbc translate -o out/ ./prog        # one package directory -> out/
$ gbc translate -o out/ ./mymodule    # a module: main and its local packages (M35)
$ gbc translate -o out/ ./mymodule/lib  # a library package and its local imports
$ gbc translate -clone -rc prog.go    # opt-in rewrites (below)
$ gbc translate -partial prog.go      # print the output even with errors
```

Input: one package (one file or one directory). Since M35
(0031-translate-modules.md) it may import the local packages of its
`go.mod` module, which are translated with it by one analysis, and it may
be a library package; several packages need `-o`, which writes the
module tree and `go.mod`. Other imports must be standard packages. The
output is a GBC program (or library) that `gbc check` accepts,
or the translator exits with status 1 and diagnostics at **Go source
positions**:

```
prog.go:14:2: cannot translate: p is used after it was moved (at line 12);
	Go pointers alias, GBC boxes have one owner (add //gbc:shared above
	type T (line 5) to share them through rc[cell[T]], or //gbc:clone
	above line 12 to copy)
```

## Approach

1. **Type-check** the Go program with `go/types` (the host Go toolchain's
   standard library).
2. **Infer modes** for every parameter, receiver and range variable of a
   non-Copy type, from how the function body uses it (a fixed point over
   the package's call graph, since passing a parameter to a mutating
   callee mutates it):

   | Go | used only for reading | mutated in place | stored, returned, appended, sent, captured by `go` |
   |---|---|---|---|
   | `[]T` param | `view[T]` | `mutview[T]` | `[]T` (moved) |
   | `string`, struct, interface, `map` param | `ref[T]` | `mut[T]` (maps, structs) | `T` (moved) |
   | `*T` param | `ref[T]` | `mut[T]` | `*T` (moved box) |
   | `*T` receiver | `ref[T]` | `mut[T]` | — |
   | `T` receiver, T not Copy | `ref[T]` | (diagnostic) | — |
   | `T` receiver, T a named slice type | `ref[T]` | `mut[T]` (elements written: Go's copied header shares them) | (diagnostic) |
   | `for _, x := range xs`, x not Copy | `x := &xs[i]` | `x := clone(xs[i])` when x is reassigned | — |

   "Mutated" includes assignments through the value (`p.f = v`,
   `xs[i] = v`, `m[k] = v`, `delete(m, k)`, `*p = v`, `x++`), calls of
   mutating methods, and passing it to a `mut`/`mutview` parameter.
   Interfaces declared in the package mark a method `mut` when any
   implementation in the package has a `mut` receiver for it.
3. **Rewrite** by source edits that keep comments and layout: parameter
   and receiver types, call-site borrows (`&x`, `&"lit"`, `mut(x)`,
   `x[:]`, `mut(x[:])`, `&*p`/`mut(*p)` for boxes), `(*x)` where a borrowed
   variable is used as a value, standard-library signatures (the GBC
   signatures are read from the embedded stdlib sources: `strings.Index(s,
   "x")` → `strings.Index(&s, &"x")`, `bufio.NewScanner(os.Stdin)` →
   `bufio.NewScanner(&os.Stdin)`, `fmt.Fprintf(w, …)` → `fmt.Fprintf(mut(w), …)`
   for a `*bufio.Writer`), and the patterns below. Arguments that must be
   borrowed but are not addressable (`f(g())`) are hoisted into a
   temporary declared just before the statement. Where there is no such
   statement (an `&&`/`||` operand, an `else if` condition, a condition
   after an init statement, a `for` condition, a package-level
   initializer), the translator makes one, keeping short-circuit
   evaluation (M61, 0043 decision 1); a `switch` case expression and a
   `for` post statement are still rejected. Nested temporaries are
   declared innermost first. Go evaluates the calls and receives of a
   statement left to right, so the calls written before a hoisted
   expression are hoisted ahead of it into temporaries of their own
   (`fmt.Println(t.A(), errors.Is(t.B(), e))` → `_t1 := t.A(); _t2 :=
   t.B(); fmt.Println(_t1, errors.Is(&_t2, &e))`; maintenance
   2026-12-10, `internal/translate/callorder.go`). A call whose result
   borrows its receiver or arguments, the right operand of `&&`/`||`
   and a call inside text another rewrite replaces stay in place.
4. **Check and repair.** The result is checked with GBC's own type and
   borrow checker. Diagnostics that a rewrite can fix *without changing
   the program's meaning* are repaired and the program is checked again:
   a value that is moved and used later, or moved out of a slice element,
   map entry or field, is wrapped in `clone(...)` when cloning is
   **exact** — the copy is indistinguishable from Go's sharing:
   * strings, and structs/arrays made only of strings and Copy values
     (immutable in Go), and
   * channels (`clone` of a channel is another handle to the same channel,
     which is what Go's copy is; 0010).

   Other clones (slices, maps, boxes) change the meaning when either copy
   is later mutated; they are only inserted with `-clone`, and each one is
   reported as a warning. Remaining diagnostics are mapped back to Go
   positions and reported. The loop is bounded (each repair removes a
   diagnostic; at most 60 rounds).

## Pattern rewrites

* **Sort comparators.** `sort.Slice(xs, func(i, j int) bool { return
  xs[i].Age < xs[j].Age })` → `sort.Slice(mut(xs[:]), func(a, b
  ref[T]) bool { return a.Age < b.Age })` when the body uses `i` and `j`
  only as `xs[i]`/`xs[j]` (otherwise a diagnostic). `sort.Ints(xs)` →
  `sort.Ints(mut(xs[:]))`; `slices.Contains(xs, v)` → `slices.Contains(xs[:], v)`.
* **WaitGroups.** `wg.Add(n)` followed by `go func(...) { defer wg.Done();
  body }(args)` (directly, or inside a loop) → `wg.Go(func() { body })`
  with the arguments bound to the parameters at the top of the literal
  (`p := arg`); the `Add` is removed. `wg` must be a local (0010).
  Since M61 (0043 decision 7) the literal may also signal with `defer
  wg.Done()` after other statements, `wg.Done()` as its last statement
  (no `return` in it), or `wg.Done()` inside a literal it defers (`defer
  func() { <-limit; wg.Done() }()`: the `Done` is dropped, the rest stays
  deferred); the `Add` must count exactly the goroutines that follow: a
  constant `n` before `n` go statements, or `n` before a loop that starts
  one goroutine per iteration (`range x` with `len(x)`, `range n`, `for i
  := 0; i < n; i++`; the go statement a statement of the body; no
  `break`, `continue`, `return` or `goto`). `wg.Add`/`wg.Done` anywhere
  else on a plain local → diagnostic. WaitGroups in structs, behind
  pointers or at package level are counting WaitGroups (0060, M63).
* **Mutexes.** A struct with a field `mu sync.Mutex` (or `RWMutex`) and
  the fields after it (Go's convention for "fields guarded by mu") is
  rewritten to hold `mu mutex[structNameGuarded]` with those fields moved
  into a new struct type; `x.mu.Lock(); defer x.mu.Unlock()` (or a
  `Lock`/`Unlock` pair in one block) → `g := x.mu.Lock()` (`… g.Unlock()`),
  and guarded field accesses inside the region become `g.f`. An access to
  a guarded field outside a locked region → diagnostic. Package-level
  `var mu sync.Mutex` guarding package-level variables declared right
  after it is handled the same way (a global `mutex` of a struct).
* **Mutable integer globals.** A package-level `int`/`int64`/`int32`/
  `uint`/`uint64`/`uint32` (or `bool`) variable assigned after
  initialization becomes the corresponding `atomic.Int64`/…/`atomic.Bool`:
  `n++` → `n.Add(1)`, `n += k` → `n.Add(k)`, `n = v` → `n.Store(v)`, reads → `n.Load()`. Other mutable
  globals → diagnostic (0013).
* **Maps filled in `init`.** `var m map[K]V` plus `func init()` that only
  creates and fills `m` → `var m = initM()` (0013). Since M61 (0043
  decision 3) an `init` that alone writes several variables (integers and
  booleans included) becomes their one initializer, `var v1, …, vn =
  initV1()` with `func initV1() (T1, …, Tn) { var v1 T1 = …; …; body;
  return v1, …, vn }` (a `return` in the body returns the variables),
  when every write is in that `init` (not in a literal it creates), each
  variable is declared alone in its file, no other package-level
  initializer reaches one, and the body neither calls a package function
  that reaches one nor uses a package function as a value. Otherwise the
  writes are rejected as before. Since M86 (0055 decision 4) both forms
  require that the `init` starts no goroutine, that no other initializer
  reads the variables and that the body neither calls nor uses as a value
  a package function reaching them (a function value that does not reach
  them is fine); a package function the `init` calls directly that reads
  or writes them gets a twin with pointer parameters, `func
  _init_h(_gv_v *T, …)`, called as `_init_h(&v, …)` (the original goes
  when the `init` was its only caller), so registries filled through
  `register(name, v)` and yaml's `longTag` helper translate. The
  rejections name the rule.
* **Variables a `sync.Once` initializes** (M86, 0055 decision 2). A
  package-level `var o sync.Once` used only as `o.Do(f)` statements and
  the variables `f` writes are rewritten in the Go source, before
  planning (with the offsets rewrite, `oncevars.go`): `o` and its `Do`
  statements go, `var w T` becomes `var w = f()` and `f` becomes `func
  f() (w T) { body; return }` (a literal given to `Do` becomes such a
  function after the function containing it). Only when `w` is written
  in `f` alone, `f` has no effects (no goroutines, channels, function
  values, interface calls, calls outside a fixed list of packages,
  reads of variables written later) and every read of `w` comes after
  `o.Do` (dominated by it, or in an unexported function called only
  after it). Otherwise the writes keep their rejection with the rule
  named. `f` then runs during package initialization, not at the first
  `Do`. `var o = sync.OnceFunc(f)` is handled the same way (its calls
  `o()` are the `Do` statements); `var g = sync.OnceValue(f)` (or
  `OnceValues`) becomes `var g = f()` (`g_0, g_1 = f()`) and each call
  `g()` becomes `g`, when `f` has no effects, writes no package-level
  variable and returns no interface value (0055 decision 3).
* **Flag-bound package-level variables** (M86, 0055 decision 5). A
  package-level variable whose only writes are `&v` in `flag.XxxVar`
  calls (in `main`, an `init` or anywhere) is not a global modified
  after initialization: it becomes a flag handle, `var v =
  flag.NewPtr[T](initial)`, as a local does (0037). Any other write
  (an assignment, `v++`, `&v` elsewhere) keeps the rejection, naming
  the binding (`v is bound by flag.BoolVar, so only its flag set may
  write it`).
* **Interface boxing.** Since M61 (0043 decision 2) a value converted
  to an interface is left as written: GBC boxes it and records that Go
  stored a `T`, so `fmt` and `%T` print it like Go, through `[]any`
  spreads and interface-to-interface conversions too. A value passed
  for a translated function's interface parameter that is only read
  (`ref[I]`) is borrowed by GBC with the same record. Storing a `T` by
  value whose Go `String`/`Error`/`GoString` has a pointer receiver is
  rejected (GBC cannot tell it from a lowered value receiver). Before
  M61 the translator wrote `&T{…}` or a `_box_T(v)` helper, borrowed
  addressable arguments itself, and printed through generated `_show_I`
  helpers (M37), rejecting other prints.
* **Nil comparisons of borrowed pointers (M61, 0043 decision 4).** A
  pointer field of a borrowing struct compared with `nil` is a constant
  (`false` for `==`, `true` for `!=`): only `&x` is ever stored in it. So
  is a pointer parameter of an unexported function, used only by calls,
  that every call passes `&x`, `new(T)` or such a field: it becomes
  `ref[T]`/`mut[T]` instead of a borrow of a nil-able box. A call passing
  `nil` or another pointer keeps the nil-able form, since M87 a nil-able
  reference `ref[T, nil]`/`mut[T, nil]` when the parameter itself is
  compared with nil and points to a struct (0058 decision 4; callers
  pass `&x`, references, `nil`, or `&p`/`mut(p)` for a box `p`), else
  M37's `ref[*T]`. A pointer receiver compared with `nil` is a nil-able
  receiver since M87 (0058 decision 2; before, it was rejected: "the
  receiver a is compared with nil"); a box assigned to it (`t = t.next`)
  is lent (`t = &t.next`), and GBC requires a nil test before every use
  through it.
* **Heap locals (M37).** `p := T{...}` / `var p T` whose address is
  returned (`return &p`) and otherwise only used through fields and
  methods → an owned box (`p := &T{...}`, `var p = new(T)`, `return
  p`). `sp := &s` where `sp` writes through it → `sp := mut(s)`.
* **Goroutine arguments (M37).** The parameters of a function started
  with `go f(...)` stay owned (the goroutine owns its arguments); a
  variadic parameter becomes an owned slice the call fills, as for a
  function that keeps it (`go f(1, 2)` → `go f([]int{1, 2})`, `go
  f(xs...)` → `go f(xs)`).
* **Library callbacks (M37).** A function literal passed to a library
  function whose callback borrows its arguments (`slices.SortFunc`'s
  `func(a, b ref[T]) int`), directly or through a local defined by the
  literal and never reassigned, takes the parameter modes from GBC's
  diagnostic (`func(a ref[string], b ref[string]) int`); direct calls of
  the local borrow their arguments. A named function of the program
  passed there (`filepath.WalkDir(root, visit)`, `slices.SortFunc(xs,
  byLen)`) keeps Go's owned parameters (it is a function value, 0029)
  and is passed through an adapter literal with the library's modes that
  calls it with copies of the borrowed arguments, which is what Go
  passes (`func(_cb0 ref[string], _cb1 fs.DirEntry, _cb2 error) error {
  return visit(clone(*_cb0), _cb1, _cb2) }`; M40 T7). Each call copies
  the borrowed arguments; a function literal avoids the copies.
* **Deferred calls with pointer arguments (M40 T7).** `defer g(p, ...)`
  borrows `p` until the function returns (0001 §5), so a later
  `h(p)` that mutates through it is rejected. When `g` is a
  package-level function, every argument is a constant or a variable of
  the enclosing function that it never assigns, increments or takes the
  address of, at least one is a pointer, and the defer is not in a loop,
  the call becomes `defer func() { g(p, ...) }()`: the literal borrows
  `p` only when it runs at exit, and sees the value Go evaluated at the
  `defer`, since `p` never changes. Other deferred calls are kept.
* **Function aliases (M37, 0032 decision 7).** A variable bound to a
  named function and never assigned or addressed (`var p = fmt.Println`
  at package level, `p := fmt.Println`, `twice := double`) is removed and
  its uses call the function directly (`fmt.Println(...)`), so fmt's
  arguments are handled as in a direct call. Shared-callable closures
  (0032 decisions 1-2) and recursive closures (decision 3) need no
  rewriting: GBC infers them from the Go shape.
* **Channels.** A channel variable passed to a goroutine or another
  owner and used afterwards gets `clone(ch)` (exact, see above).
* **Error wrapping (M27, 0028 decision 6).** `fmt.Errorf` with `%w`
  passes through (the operand moves in). `func (e *T) Unwrap() error {
  return e.F }` on an error type → `func (e ref[T]) Unwrap() ref[error]
  { return &e.F }` (other bodies: diagnostic). `errors.Unwrap(err)` →
  `errors.Unwrap(&err)`; a variable holding its result is a borrow
  (`r != nil` → `(*r) != nil`, `r = errors.Unwrap(r)` reborrows), and
  assigning it any other error → diagnostic. `var target T` directly
  followed by `if errors.As(err, &target) {` (the whole condition, no
  init; `target` used only in the body) or `ok := errors.As(err,
  &target)` → `if target, _ok := errors.As[T](&err); _ok {` /
  `target, ok := errors.As[T](&err)`. Since M61 (0043 decision 5) the
  call negated or as the first operand of `&&`/`||` (also in an `else
  if` or after an init) is hoisted to `target, _ok := errors.As[T](&err)`
  before the `if` (the temporaries' anchors of decision 1) and replaced
  by `_ok`, and `target` may be used after the `if`; other shapes →
  diagnostic.
  Comparisons of any borrowed interface variable with nil become
  `(*x) == nil`. `errors.AsType[*T](err)` (Go 1.26) →
  `errors.AsType[T](&err)` (0033 decision 4).
* **Go 1.21-1.26 additions (M38, 0033/0034).** Local type
  declarations, keyed array/slice literals, `[...]T{...}` and
  `new(expr)` pass through; `clear(m)` → `clear(mut(m))`. Range over
  functions and iterator-returning functions (`iter.Seq`/`Seq2`) pass
  through; an iterator over owned elements yields exact clones as other
  copies do. Library iterators get the argument borrows of their GBC
  signatures (`slices.All(xs[:])`, `maps.Keys(&m)`,
  `strings.SplitSeq(&s, &sep)`); the loop variable bound to an element
  that `slices.All`/`Values`/`Backward` or `maps.Values`/`All` lends
  (non-Copy element types) is a reference, used in place like a range
  variable over a slice, and becomes `w := clone(*w)` at the top of the
  body when the body keeps, moves or changes it (exact clones only;
  others are rejected, `-clone` reports inexact ones). A value read out
  of a captured variable inside a closure (`for e := lst.head` in an
  iterator literal, with `-rc`) gets the same exact clone as outside one.
* Time and context (M39, 0035): `*time.Location` is `time.Location`;
  a `context.Context` used after it is passed or assigned is cloned
  (another handle to the same context, an exact clone; 0039); `context`
  functions get the borrows of their GBC signatures (`Cause(&ctx)`,
  `AfterFunc(&ctx, ...)`); a func literal passed to a standard-library
  parameter of type `*func(...)` (`time.AfterFunc`,
  `context.AfterFunc`) becomes an owning closure; a borrowed result
  used where Go copies the value (`v, ok := ctx.Value(k).(string)`,
  then `return v`) is cloned when the clone is exact; a goroutine
  literal that only receives from a `*time.Timer`'s or `*time.Ticker`'s
  `C` gets `{ t := struct{ C <-chan time.Time }{clone(t.C)}; go ... }`,
  so the timer stays with the spawner (`t.Stop()`).

## Opt-in rewrites

* **`-clone`**: inexact clones of slices, maps and boxes (see above),
  each reported.
* **`-rc`**: when a pointer type `*T` is aliased (two owners), every
  `*T` in the program becomes `rc[cell[T]]`: `&T{…}` → `rc(cell(T{…}))`,
  copies → `clone(p)`, `p.f` → `p.Borrow().f`, `p.f = v` →
  `p.BorrowMut().f = v`, method calls through `Borrow()`/`BorrowMut()`
  (mutating methods), `nil` stays `nil`. The cost (two counters per
  object, a borrow flag checked at run time), cycle behavior (strong
  cycles leak and are reported by `-leakcheck`) and thread-safety (`rc`
  is neither Send nor Sync, so such values cannot reach goroutines) are
  those of 0012; the translator never introduces `rc` without the flag
  (AGENTS.md: no silent reference counting).

## Not translated (diagnostics)

`unsafe`, `reflect`, cgo, `sync.Once` (except the package-level
one-time initialization above), `sync.Cond`/`Map`/
`Pool`, `errors.As` outside the shapes above, non-standard imports, and anything `gbc check`
rejects after translation (reported at the Go position with GBC's
message). Examples of programs the translator rejects without `-rc`:
two live pointers to one heap object, a linked-list traversal pointer
(`for p := head; p != nil; p = p.next`; the box cannot be both owned by
the list and by `p`). Since M23, pointers and sub-slices into storage
owned elsewhere translate to borrowing structs, reference results and
index results (0025); the shapes 0025 cannot express are rejected with
their reason.

## Examples

Accepted:

```go
// Go                                     // GBC
func sum(xs []int) int {                  func sum(xs view[int]) int {
func scale(xs []float64, k float64) {     func scale(xs mutview[float64], k float64) {
func (s *Stack) Push(v int) {             func (s mut[Stack]) Push(v int) {
func (s *Stack) Len() int {               func (s ref[Stack]) Len() int {
func greet(name string) string {          func greet(name ref[string]) string {
	return "hi " + name                   	return "hi " + (*name)
n := sum(nums)                            n := sum(nums[:])
scale(nums, 2)                            scale(mut(nums[:]), 2)
fmt.Println(greet(user))                  fmt.Println(greet(&user))
i := strings.Index(line, ":")             i := strings.Index(&line, &":")
b := a          // a: string, used later  b := clone(a)
```

Rejected (without opt-in flags):

```go
a := []int{1, 2, 3}
b := a            // b and a share the backing array in Go
b[0] = 9          // ... and a sees the write
fmt.Println(a)    // "cannot translate: a is used after it was moved (at line 2);
                  //  Go slices share their elements, GBC slices have one owner
                  //  (add //gbc:clone above line 2 to copy here, which changes
                  //  behavior if a copy is modified)"
```

## Verification

* `testdata/translate/*.go`: Go programs with a golden translation
  (`.gbc.golden`); the translation must compile, run with the leak check
  and print exactly what `go run` prints.
* `testdata/translate/fail/*.go`: programs that must be rejected, with
  `// CANNOT "message"` annotations at the Go positions.
* Corpus: every `// gocompat` run fixture and every Go benchmark twin in
  `bench/go/` is translated; those that translate must match `go run`,
  and the remaining ones must fail with an expected diagnostic (recorded
  in docs/performance.md).
* Unit tests of mode inference.

Status (M14): 14 translated programs (`bank` and `linkedlist` with
`-rc`, `pipeline` and `inventory` with `-clone`) match `go run`
(`TestTranslateRun`, also under ASan/UBSan with `GBC_SANITIZE=1`); 6
reject fixtures with 15 annotations (`TestTranslateFail`); all 17
`// gocompat` fixtures translate and reproduce their golden output, and
9 of the 10 benchmark twins translate (`rctree` needs `-rc` and says so;
`tokenize` returns sub-slices and pointers into its buffer and is
rejected) (`TestTranslateCorpus`); 15 mode-inference unit cases
(`TestModes`); `FuzzTranslate` (150 s, ≈ 400k inputs) clean.

## Implementation (M14)

`internal/translate` (≈ 3.5k lines), `gbc translate` in `cmd/gbc`.

* **Pipeline.** `go/types` (export data, falling back to the source
  importer) → `unsupported` (non-standard imports) →
  pattern planning (mutexes, globals) → repeated rounds of *infer →
  generate → `gbc check` → repair* (at most 60). Inference and
  generation are recomputed every round from the persistent repair
  decisions (clones, goroutine clones, rc types), so a repair can change
  modes elsewhere (an rc type stops being a borrowed parameter).
* **Edits** (`edit.go`): insertions, wrappings with levels (deref <
  adapt < clone < boxing), replacements and hoists at byte offsets of the
  original file; a `copy` edit re-renders a source range with the edits
  inside it (the `xs` in an inserted `x := &xs[i]`). Every output byte
  maps back to an input offset, which is how GBC's diagnostics are
  reported at Go positions. The output is gofmt-formatted.
* **Modes** (`modes.go`): each use of a variable is classified by
  climbing its place expression (field, index, deref, sub-slice) and its
  context (assignment side, `++`, return, composite literal, send, call
  argument by the callee's current modes, builtins, conversions, `&`,
  `go` statements, `nil` comparisons, type switches with `case nil`).
  Parameters start optimistic (`view`/`ref`) and are joined upward to a
  fixed point over the package's functions; implementations of a
  package interface method agree on parameter modes and make the method
  `mut` if any implementation mutates; `Read(p []byte)` / `Write(p
  []byte)` implementations get the `io` shapes. Standard-library modes
  come from the embedded GBC stdlib sources (`stdsig.go`), so the
  translator cannot disagree with the library it targets. A function or
  method used as a function value anywhere (`apply(xs, Upper)`,
  `Show[string]`, `s.Push` not called; M28, 0029) keeps Go's owned
  parameter modes, so its GBC signature still matches the `func` type
  it is used as; only a read-only variadic parameter still becomes `...T`.
* **Locals.** Range variables of non-Copy elements become `x := &xs[i]`
  (read), `x := mut(xs[i])` (mutated in place — the ranged slice then
  counts as mutated) or `x := clone(xs[i])` (escaping, exact or
  `-clone`); a non-addressable range expression is hoisted. `v := xs[i]`
  / `v := m[k]` / `v := x.f` of a non-Copy, not exactly cloneable value
  used only in place becomes `&...`/`mut(...)`. Non-Copy map keys and
  values from `range` are references (`*k` where a value is needed).
* **Repairs** (`repair.go`): `use of moved value` (the moved place is
  found from the note's position), `cannot move out of …`, `cannot copy
  value … out of map entry` (comma-ok form: `_r, ok := &m[k]; v :=
  clone(*_r)`; in an `if` header the init moves into a block before the
  `if`, `{ _r, ok := &m[k]; v := clone(*_r); if C { ... } else { ... }
  }`, so `v` and `ok` keep Go's scope; a `switch` header stays rejected)
  → `clone` when exact or `-clone`; a moved variable
  captured by a `go func(){...}()` gets `{ v := clone(v); go ... }`;
  `x = x[a:b]` of an owned slice → `clone(x[a:b])` (exact: the old slice
  is replaced; it costs a copy, e.g. per queue pop); with `-rc`, a
  diagnostic about a `*T` value marks `T` for `rc[cell[T]]`.
* **Additional rewrites found necessary while translating the corpus**:
  variadic parameters that the callee keeps (or reassigns) → slices
  (`f(a, b)` → `f([]T{a, b})`, `f(xs...)` → `f(xs)`; read-only ones
  stay `...T` since M17; ones whose elements the callee writes become
  `mutview[T]` since M22, `f(xs...)` → `f(mut(xs[:]))`, `f(a, b)` →
  `f(mut([2]T{a, b}[:]))`, `f()` → `f(mut([0]T{}[:]))`, 0024 decision 6); embedded struct fields are kept as written
  since M19 (0021; before, they became named fields with explicit
  promotion paths); a deferred call in a loop whose argument must be
  borrowed from a temporary passes the temporary into a wrapping literal
  (`defer func(_t1 string) { hello(&_t1) }(_t1)`, M20/0022), since the
  temporary dies with the iteration; generic declarations keep their
  type parameters and constraints (M21/0023): parameters of type-parameter
  type get modes like any other (`x T` read-only → `x ref[T]`), calls of
  instances are adapted from the generic declaration (`c.Add(&k)` with
  `K = int`), and a copy of a `T` value becomes `clone(...)` when `T`'s
  type set is all basic types (or `comparable`); a type parameter
  constrained by `any` whose values the program copies, takes or
  zero-initializes is constrained with `copyable` instead (on its
  declaration; for a method, the receiver type's), which GBC checks
  against every instantiation (M37); escaping function
  literals → owning closures (`&func`, `*func` result/field/element
  types, 0004); `*bufio.Writer`/`*os.File`/`*strings.Builder` → the
  library's value types (a value is never nil: a local of such a type
  declared without a value must be assigned on every path before its
  first use, else it is rejected, "x may be nil here"; a library type
  whose methods accept a nil receiver, `ref[T, nil]`, stays a box `*T`
  that can be nil, as `*net.UDPAddr`, `*net.IPNet`, `*big.Int`, `*runtime.Func`;
  `TestNilableStdTypesBoxed`; fix 2026-12-10; `*list.Element` and
  `*ring.Ring` handles have their own nil and are not checked, and an
  `errors.As` or forwarder target, `&x`, is assigned by the errors.As
  rewrite); `defer f.Close()` of an `*os.File` is dropped
  when `f` is an owning local of the function the defer is in (files
  close on destruction); on a parameter, which only borrows the caller's
  file, it becomes `defer func() { f.Close() }()` and closes the file
  when the function returns, as in Go (fix 2026-12-06); `defer w.Flush()` of a `bufio.Writer`
  moves to every return and the end of the function (a deferred call
  would keep `w` borrowed; **difference**: the flush no longer runs while
  a panic unwinds); a value converted to an interface is boxed
  (`&T{...}` for literals, a generated `_box_T(v)` otherwise); an early
  `mu.Unlock()` on a path that leaves the lock region (`Unlock();
  return`) becomes the guard's `Unlock()`; a `defer mu.Unlock()` must
  be in the function's top-level block, a region's call that would lock
  an inferred mutex again is an error, and `//gbc:locked` helpers run on
  their caller's guard (0047, M60); RWMutex `RLock` regions use
  read guards; atomics initialized to non-zero values use a generated
  `_new_atomic_T(v)`; rc loop steps `p = p.next` use a generated
  `_rc_T_next(&p)` (a guard of `p` would still borrow `p` when it is
  assigned) and other statements that write through a handle hold one
  `BorrowMut()` guard released after the statement.
* **Determinism.** All maps are iterated in source order; temporaries
  (`_t1`, `_g2`, `_r3`, …) are named per node and stable across rounds.

Measured (bench/translate.sh, 2026-11-14): translation takes 0.06–0.3 s
per benchmark program (most of it the embedded `gbc check` rounds);
translated benchmarks run within noise of the hand-written GBC versions
(e.g. closures 0.28/0.28 s, mergesort 0.49/0.49 s, rctree with `-rc`
0.30/0.29 s, textproc 0.19/0.18 s).

### Still rejected (with a diagnostic at the Go position)

Imports other than standard packages and the module's own packages (M35); copies of type-parameter values whose
constraint is neither `any` (strengthened to `copyable`) nor a type set
of basic types (0023); printing a `time.Time` inside an unexported
struct field (Go prints its internal fields there, GBC its `String`
form; M39); storing a value in an interface when Go's `String`/`Error`
of its type has a pointer receiver (0043 decision 2); aliasing that needs `-rc` or
`-clone` (shared slices/maps/pointers, struct copies that share a slice);
pointers or sub-slices into a value's storage that 0025 cannot express:
struct types that both own and borrow, compare a borrowing field with
nil, leave one unset or have a zero value, are stored in slices, maps,
boxes, interfaces, owning closures, channels or goroutines, are passed to
or returned from functions, or point to another borrowing
struct; copies of a struct holding a `mut[T, a]`; nil-able pointer
results not into a slice parameter, and element-pointer results stored,
passed on, compared with another pointer or used after the slice is
reassigned (0025 decision 4); pointer identity comparisons
(`p == q`, no `same(a, b)` yet, 0012); `sync.WaitGroup` passed by
pointer or `Add`/`Done` not in the `go func(){ defer wg.Done() }()`
shape; mutexes whose `Lock` and `Unlock` are in different functions;
`v, ok := m[k]` of a value mutated through `v` (GBC has no comma-ok
`mut(m[k])`); package-level variables mutated after initialization other
than integers/bools (atomics), init-filled variables and
mutex-guarded ones; `f(g())` where `f`'s variadic parameter becomes an
owned slice or a mutable view (0024); `errors.As` outside the two
shapes of "Error wrapping" above, `Unwrap` methods not returning a
receiver field, variables mixing `errors.Unwrap` results and owned
errors (0028); anything else `gbc check` rejects after translation.
(`fmt` calls with a non-constant format translate since M17.)

## Compatibility impact

None on the language; the translator is a tool. Translated programs have
GBC semantics, which equal Go's for every accepted program **except**
where `-clone` was used (reported per site), deterministic cleanup
(earlier destruction is unobservable in Go except through finalizers,
which GBC rejects), and the documented library differences (0014, 0015).

Deviations of a successful translation from Go's behavior: inexact
clones (`-clone`, each reported); `defer w.Flush()` not run during a
panic; deterministic destruction (earlier, unobservable without
finalizers); rc cells panic on overlapping borrows that Go's pointers
allow (`-rc`, a run-time check).

## Unresolved questions

* Nil-able pointer fields, nil-able results not into a slice parameter
  and `ref` locals for traversals need nil-able references or
  `Option`-like types, which GBC does not have (0025). Borrowing structs,
  reference results and index results translate since M23.
* Third-party modules (multi-package modules translate since M35, 0031).
* Preserving formatting exactly: the output is gofmt-formatted.
* Proving slice/map clones exact when neither copy is mutated afterwards
  (would remove most `-clone` uses).
