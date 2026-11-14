# 0016 — Go → GBC translator

Status: proposed (M14). Builds on every earlier proposal; the rewrites it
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
$ gbc translate -clone -rc prog.go    # opt-in rewrites (below)
```

Input: one `package main` (one file or one directory), importing only
standard packages. The output is a GBC program that `gbc check` accepts,
or the translator exits with status 1 and diagnostics at **Go source
positions**:

```
prog.go:14:9: cannot translate: q and p would both own the *Node from line 12
	(Go aliases pointers; GBC boxes have one owner). Use -rc to share
	*Node values through rc[cell[Node]], or restructure.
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
   temporary declared just before the statement.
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
   diagnostic; at most 50 rounds).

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
  `wg.Done()` anywhere else → diagnostic.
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
  `uint64`/`uint32` variable assigned after initialization becomes the
  corresponding `atomic.Int64`/… : `n++` → `n.Add(1)`, `n += k` →
  `n.Add(k)`, `n = v` → `n.Store(v)`, reads → `n.Load()`. Other mutable
  globals → diagnostic (0013).
* **Maps filled in `init`.** `var m map[K]V` plus `func init()` that only
  creates and fills `m` → `var m = initM()` (0013).
* **Interface boxing.** `var s Shape = Circle{…}` / `shapes = append(shapes,
  Circle{…})` (a composite literal converted to an interface) →
  `&Circle{…}`; a non-literal value of a Copy type → a box made from it.
* **Channels.** A channel variable passed to a goroutine or another
  owner and used afterwards gets `clone(ch)` (exact, see above).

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

Generics, `goto`, `unsafe`, `reflect`, cgo, `sync.Once`/`Cond`/`Map`/
`Pool`, `errors.As`/`%w`, non-standard imports, and anything `gbc check`
rejects after translation (reported at the Go position with GBC's
message). Examples of programs the translator rejects without `-rc`:
two live pointers to one heap object, a linked-list traversal pointer
(`for p := head; p != nil; p = p.next`; the box cannot be both owned by
the list and by `p`), returning a pointer into a slice element.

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
fmt.Println(a)    // "cannot translate: a is used after it was moved to b;
                  //  slices share their elements in Go (use -clone to copy)"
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
  in PROGRESS.md).
* Unit tests of mode inference.

## Compatibility impact

None on the language; the translator is a tool. Translated programs have
GBC semantics, which equal Go's for every accepted program **except**
where `-clone` was used (reported per site), deterministic cleanup
(earlier destruction is unobservable in Go except through finalizers,
which GBC rejects), and the documented library differences (0014, 0015).

## Unresolved questions

* Translating aliasing patterns into lifetimes (borrowing structs for
  non-owning struct pointers, `ref` locals for traversals) needs
  nil-able references or `Option`-like types, which GBC does not have.
* Multi-package programs and third-party modules.
* Preserving formatting exactly: the output is gofmt-formatted.
