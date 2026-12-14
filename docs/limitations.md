# Known limitations

Cross-cutting list of what GBC does not support or does differently (moved
from PROGRESS.md on 2026-11-16). Each design doc in `docs/design/` keeps the
authoritative "Unresolved questions"/"Limitations" section for its feature;
when a milestone lifts a limitation, update both. Planned work on these
items: [ROADMAP.md](../ROADMAP.md).

* Order of calls in translated Go: a call GBC must borrow the result of
  (`errors.Is(t.B(), e)`, `f(&T{...})`) is hoisted into a temporary
  before its statement, and the calls written before it are hoisted
  ahead of it so Go's left-to-right order holds (maintenance
  2026-12-10, 0016). Three kinds of earlier call stay in place and so
  still run after the hoisted one: a call whose result borrows its
  receiver or arguments (a receiver-returning method, a function
  returning a sub-slice of a parameter), a call in the right operand
  of `&&`/`||`, and a call inside text another rewrite replaces or
  moves (a guarded field moved into its mutex's literal). Assign such
  a call to a variable first when its side effects must come first.
* Nil library pointers in translated Go: most Go pointers to library
  types (`*bufio.Writer`, `*strings.Builder`, `*log.Logger`) are the
  library's values in GBC, never nil (0016). A local declared without a
  value is accepted only when it is assigned on every path before its
  first use (the scan is conservative: an assignment in a loop body or
  inside a closure does not count, a `goto` target is entered
  unassigned); otherwise it is rejected ("x may be nil here"). A
  struct field or package-level variable of such a type left nil and
  then used, where Go would panic with a nil dereference, is not
  detected: GBC uses a zero value there (fix 2026-12-10; types whose
  methods accept a nil receiver, as `*net.UDPAddr`, stay boxes, so
  Go's `<nil>` results hold for them everywhere; `*list.Element` and
  `*ring.Ring` are handles with a nil of their own and are not checked;
  `&x` passed to `errors.As` or to an errors.As forwarder counts as its
  assignment, as the errors.As rewrite declares it).
* A `wg.Go` literal can call a `func` value only when it is a local bound
  once to a function literal (its captures are checked), a named
  function, or a thread-safe function value: a plain `func` value of
  unknown captures (a field, a call result, a parameter another
  closure captures) cannot be called from a goroutine. GBC syntax has thread-safe function
  types `func(sync, ...)` (M58 T1, Rust's `F: Fn + Sync`, 0048); they
  are borrowing only (no thread-safe owning closures, no Send-only
  variant), and a `*func`, a call result, a reassigned variable or a
  `mut`-receiver method value does not convert to one. In Go input a
  function-typed parameter captured by a `wg.Go` goroutine is inferred
  thread-safe, or marked `//gbc:param work=sync` (M58 T3); not inferred
  for functions used as values or methods implementing a program
  interface (mark the interface method), nor for a plain `go` statement
  without a `WaitGroup` (an owning goroutine cannot capture a borrowed
  callback).
* Complex numbers (M69, 0053; `complex64` since M88, 0056):
  `strconv.FormatComplex`/`ParseComplex` with bitSize 64 work (float32
  rounding of the parts). `reflect` reports `Complex64` and has no
  `Value.Complex` (as for `complex128`). `math/cmplx` is
  Go's source, and the `math` functions it adds (`Sinh`, `Cosh`,
  `Tanh`, `Asinh`, `Acosh`, `Atanh`, `Log1p`, `Expm1`) are too, but they
  rest on GBC's libm-based `Exp`, `Log`, `Sin`, `Cos`, `Atan2`, `Pow`,
  ..., so finite results may differ from Go's in the last bits (more
  near poles and cancellations: `cmplx.Tan(π/2)` by 11 ulps); special
  values match. One source change: `expm1.go` types the constant of a
  non-constant shift (`uint64(0x20000000000000) >> uint(k)`), which
  GBC's checker gave type `int` before M89 (0063 decision 2). `fmt`'s `%b`, `%x`
  and `%X` format each part as Go does (maintenance 2026-12-11, as for
  `float64`). `print`/`println` print
  complex and float values in Go's pre-1.25 format
  (`(+1.000000e+000+2.000000e+000i)`; Go 1.25+ prints the shortest
  `%g`). `reflect` reports `Complex128` but has no
  `Value.Complex`/`SetComplex`. Interface values holding complex numbers
  compare only with nil, like other interfaces (Go compares them by
  value).
* Go source mode (M47, 0040): Go input compiles only where the
  translator can lower it (the translator limits below apply); `-clone`
  and `-rc` are whole-program switches (the `//gbc:` directives are
  their per-site forms, `docs/directives.md`); a `gbc`-tagged GBC twin must declare exactly the signature its
  `!gbc` Go twin lowers to (a mismatch is an error, not adopted; a
  directive on the Go twin can set it), and `gbc vet` compares only
  the pair's exported API; the stale-directive check translates the
  package once more per directive (paid once per lowering, which the
  cache keeps), and pins of exported API are never reported stale; Go-syntax packages that fail Go's
  type check are compiled as GBC (the driver's fallback, kept after M53
  for GBC programs that use only Go syntax with GBC library signatures,
  such as `strconv.Atoi(&s)`; `-lang=go` skips it); GBC syntax outside a
  `//go:build gbc` file compiles with a deprecation warning (M53 T7 step
  1; `-gbc-syntax` silences it), only for the root package's files (an
  imported GBC-syntax package is not warned about), and is an error
  only with `-strict` (step 2; the default is a later decision); two mutable sub-slices of one slice are
  inferred as a `split` only when they are adjacent halves defined by
  one statement (M53 P2: halves with a gap, in two statements or as
  two call arguments are rejected); `_test.go` files are
  ignored by build/run (`gbc test` runs them, M52: `-run` patterns
  and `-bench` patterns with `/` are rejected, fuzz targets run over
  their seed corpus only (`-fuzz` is rejected; the fuzz function must be a literal in
  the `f.Fuzz` call; the `F` cannot be used inside it, `f.Name` and
  `f.Failed` included, M52 T8; parallel subtests, M52 T6: a `t.Run`
  literal reaching `t.Parallel` only through a helper or a nested
  literal stays a borrowing `Run` and panics, and a parallel subtest
  cannot capture a variable the parent keeps using unless it is Copy or
  its clone is exact and nobody changes it, nor a table element that
  shares memory without `-clone`; with `-leakcheck` tests run one at a
  time and `Parallel` does not pause), benchmarks report GBC's allocation counts and have no
  `RunParallel`, `ReportMetric`, `-count` or `-cpu`, `-leakcheck`
  counts a test's goroutines still running and package-variable
  caches as leaks; the `testing` package, M52 T3:
  a `t.Cleanup` closure cannot capture `t`, `t` cannot be stored in a
  `testing.TB` variable, a test's own `recover()` also stops
  `FailNow`, and a literal calling `t.Helper()` is not a helper); the
  standard library's frames keep C
  file names in debuggers (it has no files on disk); the lowering cache
  is keyed by the gbc executable's hash, so every rebuild of gbc starts
  cold; `-explain` shows the GBC lines made from the error's Go line and
  the enclosing function's inferred signature, not a full GBC listing,
  plus the class-2 directive sites; the checker's errors in Go input
  are shown with category `translate`, not the checker's own (`move`,
  `borrow`, `send`, ...; kept internally for the fixtures), and an import the translator cannot resolve (a cycle,
  a missing package) is one error without a position (M53 T6).
* Go input, `//gbc:clone` on a struct field or type (M97 T1, 0073
  decisions 1-2): every borrowed slice stored into the field (a
  sub-slice, a slice parameter, a local used afterwards, another value's
  field or element) is copied, where Go shares the array: a write to
  the source or the field after the store is seen through one only, and
  an append into a stored sub-slice's spare capacity no longer
  overwrites the source (class 2; `gbc build -explain` notes each marked
  field). Only slices of numbers, booleans, strings and structs or
  arrays of them qualify; an in-place re-slice `x.f = x.f[i:]` is also
  a copy (exact: the old array is dropped). One allocation per store.
* Go input, a field of a library borrowing struct (`bufio.Reader`,
  `*bufio.Reader`, M97 T6, 0073 decision 4): the struct borrows its
  reader only in the simplest shape: a non-generic struct with its own
  field list, the field declared alone, borrowing nothing else, not
  `//gbc:borrows`; a pointer-returning constructor gives the struct by
  value, kept in one variable (0052 decision 3). Go's `*bufio.NewReader(r)`
  copies the reader, GBC moves it. Conversions to a `type S T` of such a
  struct (shlex's `(*Lexer)(NewTokenizer(r))`) are not translated.
* Go input, borrowing structs after M97 (0073): a struct borrowing
  through a slice field is translated with owned copies
  (`//gbc:clone` on the field or the type), never with a lifetime, so
  a struct holding a sub-slice of its input returned in a box, passed
  to a callback, stored in a slice, another struct or an interface
  (B1-B4) needs the directive (the copy is the observable difference
  above). `//gbc:shared` handles cannot become interface values (rc
  handles are not thread-safe; a `sync` handle does not implement the
  type's interface methods), and Go's "the caller holds the lock" (a
  callback reading a guarded field under its caller's lock, sumdb's
  `ReadOnly`) stays rejected (M98, 0074).
* Go input, the address of a local of a `//gbc:shared` type (M97 T5,
  0073 decision 6): the local is an rc handle from its declaration, as
  Go's heap variable; only for locals declared in a block by `:=` (every
  name of a multi-name `:=` such a local) or `var`, never used inside a
  function literal. A range variable's, a parameter's or a captured
  local's address keeps the `-rc` error; `&x` of a type that is not
  shared keeps 0025's borrow.
* Go input, a struct literal storing a pointer receiver in a `*T` field
  (`&memTx{m: m}`, M97 T7, 0073 decision 7): the struct borrows the
  receiver. A pointer parameter stored so stays an owning store (moved
  in), as before. Handed to a function-typed parameter `f` (not one of a
  defined function type), the box is lent for the call: a `*S`
  parameter of `f`'s type becomes `ref[S]` (`mut[S]` only when a
  function literal passed for `f` writes through it directly; a mutating
  method call needs `//gbc:param f=func(mut)`), an interface parameter
  `I[_]`, also in an interface method of the program and its
  implementations; named functions passed for `f` keep Go's types and
  are rejected. An interface value takes the box: a transaction handed
  to `f` again in a loop or read after the call (x/mod/sumdb/storage's
  `ReadOnly`/`ReadWrite` retry loop) is a use of a moved value. Go's
  "the caller holds the lock" (a guarded field read through the stored
  pointer under the caller's lock) stays rejected (M98).
* Go input, `//gbc:shared sync` types: an access in an `if`, `for` or
  `switch` header holds the lock over the whole statement, so an access
  in its body (through the same or another pointer) panics ("mutex
  already locked by this goroutine") where Go runs (found in M56, not
  fixed: rc.go's per-statement guards).
* Go input: a Copy variable captured by a function literal that
  outlives its statement (returned, stored, appended, or a goroutine's
  literal outside the `wg.Go` form) is rejected when
  it changes while other code also uses it (Go shares it; GBC copies it
  into the owning closure), unless it is an integer or bool (`int`,
  `int64`, `int32`, `uint`, `uint64`, `uint32`, `bool`), which is shared
  as an atomic since M56 (0046); other Copy types are shared with
  `//gbc:shared` on the declaration (`arc[mutex[T]]`, locked per
  statement). Still rejected: other Copy types without the directive; a shared variable whose address is
  taken (also of a field or element), that is sliced, assigned together
  with other values, in a `range` clause or a `select` case, changed in
  a condition, or used twice in a `for` post or `if`/`switch` init
  statement that changes it; a parameter or a variable declared
  together with others; one
  that a returned iterator captures. Before 2026-12-04 these programs
  compiled and printed other values.
* Go input cannot state these GBC constructs, so programs that need
  them, and the fail fixtures that test them, stay in GBC syntax
  (`testdata/gbcsyntax/fail`, M53 T6). Each is a candidate for a
  directive or for inference:
  * a reference or view variable declared without a value that no
    assignment makes a borrow, or that is returned, stored, compared
    with `nil`, captured by a function literal or assigned in a tuple
    (M60 infers `var q *int; q = &x` as `ref[int]` only when every
    assignment borrows and the uses allow it; a borrow on one path and
    an owned value on another is an error);
  * owning method values and owning closures where inference does not
    see them escape (since M57 a method value returned, stored, sent or
    appended is owning, `go v.M()` of a value receiver and `go f()` of a
    local closure too); a method value of a consuming method
    (`//gbc:recv own`) has no form at all (each call would consume the
    receiver); a pointer-receiver method value of a Copy variable that
    escapes is rejected when Go's sharing would be observable; since
    M91 a method value of a receiver that is not a variable (a constant
    such as `crypto.MD5.New`, a call's result) owns a copy of it only
    for receivers of number, string or bool type (a struct value
    receiver there still borrows the temporary);
  * `go v.M()` of a pointer-receiver method (Go shares `*v` with the
    goroutine);
  * a result borrowing a variadic parameter;
  * references returned by closures, interface methods or `func` types
    (since M76 an interface method may return a shared borrow of its
    receiver with `//gbc:result ref`; a mutable one has no form, so
    x/mod/modfile's `Expr.Comment() *Comments`, implemented by methods
    returning their receiver for callers to write through, is rejected:
    a decision for M108);
  * a borrowing struct inside another struct, or declared without a
    value (`var s S`) when a written slice field or a pointer field is
    not set by the field assignments right after the declaration; a
    literal leaving such a field unset (read-only slice fields left
    unset are empty views since M68, 0052 decisions 1-2);
  * a `*T` result that borrows no parameter (an owning pointer in Go
    input);
  * borrows of struct-valued map entries returned from a function, and
    mutable borrows of struct-valued entries (`mut(m[k])`, `range
    mut(m)`); entries holding pointers or slices are returned with
    `//gbc:result borrows(m)` since M59 (0045), and local entry borrows
    are inferred;
  * a mutable type-switch binding;
  * `fmt` function values: Go input calls them directly;
  * `cell` without `rc`, explicit `Borrow`/`BorrowMut` guards,
    `mutex[T]` values with `LockChecked`, `rwmutex`, `cloneable`.
  A consuming value receiver has a Go form since M57 (`//gbc:recv
  own`, 0044). Two independent lifetimes in one struct have a Go form since M55
  (`//gbc:borrows k v`, `//gbc:lifetime k`); the translator still
  rejects, in such a struct, a field assigned from another field
  ("both owns and borrows its slice") and a function returning a local
  entry's field under `//gbc:result borrows(...)` ("not data of ...").


  Found in the same conversion and not fixed: the translator rejects
  some valid Go:
  * `nil` assigned to a local `func` variable;
  * comparing with `nil` a slice inferred as a view (a read-only
    parameter, a sub-slice): views are not compared with `nil` in GBC,
    although they carry Go's nil-ness since M65 (0054: `s[0:0]` of a
    nil slice is nil, of an empty one not);
  * a local sub-slice that is reassigned and then written through (it
    is inferred as a shared view);
  * `&(*e).next` borrowed mutably in a linked list.

  Also, `//gbc:result borrows(s)` with `s *[]int` reports that `*s` is
  not data of `s`.

  Re-slicing past the length up to the capacity (M91, 0066 decision 1)
  works only as an in-place resize of an owned slice whose elements own
  nothing (numbers, bools, structs and arrays of them): `s = s[:hi]`
  and `return s[:hi]` (low bound absent or 0). Newly exposed slots read
  as zero, where Go shows a value written before a shrink (`s = s[:1];
  s = s[:2]`). A view (`v := s[:cap(s)]`) and a slice of strings,
  pointers, slices, maps or interfaces stay bounded by the length (a
  run-time panic past it); `s = s[lo:hi]` with `lo > 0` still copies
  the window when the elements' copy is exact.
  A `[]T` of a type parameter resized so (samber/lo/it's `buf =
  buf[:0]`) makes `T` copyable (M94 T8, 0072 decision 8): callers with
  string or pointer elements are rejected (the truncation below does
  not apply to a type parameter's elements).
  Slices of owning elements (M94 T18, 0072 decision 12) are changed in
  place by `s = slices.Delete(s, i, j)` and `s = slices.Insert(s, i,
  v...)`, statements on an owned variable or field path the same on
  both sides; the translator writes Go's `s = append(s[:i], s[j:]...)`
  (`j >= i` evident: the same expression or the same base plus a larger
  constant), `s = append(s[:i], append([]T{v...}, s[i:]...)...)`, and,
  as a repair, `s = s[:hi]` (elements not exactly cloneable) and
  `return s[:hi]` of an owned local or parameter, as these calls. Go
  leaves removed elements in the backing array, visible through another
  slice header; GBC destroys them (there is no second header). A
  truncation whose bound lies between the length and the capacity
  panics (`slice bounds out of range [hi:len]`) where Go grows the
  slice; a bound that evidently grows (`s[:cap(s)]`, `s[:len(s)+1]`)
  keeps its earlier translation (a copy bounded by the length) or
  error. Exactly cloneable elements keep the copying truncation
  (`clone(s[:hi])`, which drops the capacity). Not rewritten: the delete
  form with `j < i` (Go duplicates elements), deletes and inserts on an
  element path (`a[k].s`), an inserted `[]T{...}` with keyed elements,
  and an overlapping `copy(s[i:], s[j:])` (a borrow error). GBC's
  `slices.Delete` and `slices.Insert` report bounds as the `append`
  forms do: for a direct call with `j` past the length Go's
  `slices.Delete` says `[:j] with capacity len` where GBC says
  `[j:len]`, and Go's `slices.Insert` with `i` past the capacity says
  `[i:len]` where GBC says `[:i] with capacity cap`.
  A local `map[K]*T` of pointers into one slice of `*T` (M94 T19, 0072
  decision 13 (A), dirhash's `zfiles`) is lowered to a map of indexes
  only in one shape: stores `m[k] = v` of the value variable of a range
  over the slice, reads `f := m[k]` directly followed by `if f == nil`
  leaving the function, the slice a field path of a local or parameter
  that the function only reads (deferred calls aside). Other uses of
  the map (`len`, `delete`, a range over it, a read elsewhere) or a
  slice changed while it lives keep the map of pointers, rejected as a
  copy of a non-copyable element. Maps holding borrows in general
  (`map[K]ref[T]`, 13 (B)) are not provided.
  An owned local slice assigned a view of itself that is neither
  resized nor copied (`x = x[1:]` of elements whose copy is not exact,
  `s1, s2 = trim(s1, s2)` with results borrowing the arguments) is
  split into a hidden owner, alive to the end of the block, and a view
  from that assignment on (M94 T8): only when the assignment is a
  statement of the block declaring the variable (not in a nested `if`
  or loop), no function literal uses it and its address is not taken;
  the view cannot then be returned, stored as owned or appended to. A
  variable that is a new slice on one path and a re-slice of another
  variable on the other (x/text's `resizeRange`) is still rejected. A
  slice parameter reassigned only to views of itself (`th, hashes =
  subTreeHash(lo, hi, hashes)`, `p = p[1:]`) stays a view, and a
  function returning it returns a view of its argument.

  An argument that is the call's receiver (`z.Add(z, x)`, M73, 0070
  decision 1) is passed as a copy made before the statement: one
  allocation per call, and a method that writes its receiver and then
  reads the aliased argument expecting to see the write computes from
  the old value (Go's result differs; math/big's methods do not rely on
  it). Only a local variable or parameter and field selections from it
  are recognised; through an index (`xs[i].Add(&xs[i], y)`) the call is
  a borrow error. The copy is refused where it could miss an earlier
  effect of the statement (a `for` post statement, an `else if`
  condition, a call before it that mentions a variable other than a
  number, string or bool, as `size(z)`): split the statement.

  A method that returns its receiver (`func (z *Int) Add(...) *Int {
  ...; return z }`, M73, 0070 decision 2) returns a borrow of it, which
  also borrows its other reference arguments. Called on a temporary
  (`new(big.Int).SetInt64(5)`), the temporary is bound to a variable in
  `x :=`, `var x =`, `x =` and `return`; as an `append` argument, a
  composite-literal element or another call's owned argument the
  result borrows a temporary and is rejected (bind it first). A method
  whose first result borrows its receiver and may be nil (Go's
  `SetString` returning `nil, false`) needs `//gbc:result borrows(z)`
  and a non-nil result. A receiver-returning call passed straight to a
  borrowed parameter (`show(new(big.Int).Add(a, b))`) borrows the
  temporary for that call only.

  Found verifying the design docs' examples (M53 T8), not fixed:
  * a named slice conversion `byAge(people)` lends `people` only when
    it is passed to a borrowed parameter (`sort.Sort`) or called as a
    method's receiver (M57, 0044 decision 7); stored (`b :=
    byAge(people)`) it still moves `people`, whose advice is to declare
    `people` as a `byAge`, and a slice parameter converted so is
    inferred owned (its caller moves it). A parameter of a named slice
    type is still inferred `view`/`mutview[E]`, which has none of the
    type's methods;
  * `for _, x := range xs` over `[]T` makes `T` inferred `copyable`
    even when `x` is only passed to a borrowed parameter (0072 decision
    9 suggests a borrow there; M94 T15 left it): callers with string
    elements are rejected at the call. A type parameter only
    zero-initialized (`var z T`, `make([]T, n)`) is inferred `zeroable`
    since M94 T15;
  * `//gbc:clone` above `part := s[:2]` has no effect unless `part` is
    appended to later: it is reported stale when the program otherwise
    translates, but when the translation fails (`part[0] = 9` with `s`
    used later) no stale check runs and the error does not mention it.

* Go source mode, found converting the run fixtures (M53 T6 wave 2a;
  those fixtures stay in `testdata/gbcsyntax/run` or in GBC syntax):
  (consuming receivers have a Go form since M57: `//gbc:recv own`;
  borrowed parameters of a function-typed parameter since M58:
  `//gbc:param f=func(mut)`, docs/design/0048-func-type-directives.md);
  func specs do not describe nested function types (an
  `iter.Seq[ref[T]]` parameter such as `slices.collectRef`'s has no Go
  form), an iterator yielding borrows (`//gbc:result borrows(s)` on an
  `iter.Seq[*T]` result, M58 T7) must have that one result and return
  only function literals, a map's values cannot be yielded as borrows
  (Go cannot address a map element, so `maps.Values`/`All` stay GBC),
  a range over a generic map parameter pinned `ref` (`maps.Keys`) fails
  to translate ("invalid indirect of k"), and named function types
  (`type Visitor func(...)`) become owning closure types (M89, 0063
  decision 7): a value of one has one owner (storing or passing the
  same value twice, as a recursive walker passing its visitor on in a
  loop does, is rejected), except a parameter its function only calls
  or passes on to such parameters, which borrows (M94 T14, 0072
  decision 7o; not in methods named like an interface method, not for
  functions used as values or types with methods); since M91 one stored in a map is called
  through a mutable lookup (`m[k](x)`, not while the map is otherwise
  borrowed), and methods on them take `mut[F]` when they call the
  closure, `ref[F]` otherwise (`http.HandlerFunc`-style adapters of the
  program's own types; such
  a method cannot implement a shared library interface method such as
  `Error`, 0066 decisions 6 and 7; a method whose result closure
  captures the receiver consumes it; generic ones too since M94 T11,
  0072 decision 7e); named functions assigned to one defined function
  type share its pointer parameters' modes (`ref[T]` when none writes
  or keeps one, 0072 decision 7f), so one that writes a parameter the
  others only read is rejected rather than adapted; a named function used as a value both for a
  `func(mut)` parameter (or a `ref` position of a pointer) and elsewhere
  is rejected rather than adapted (it would get a copy)
  (`//gbc:result borrows` and
  `//gbc:borrows` work on generic functions and types since M59); a
  method's result always borrows its receiver (not a struct's own
  lifetime); `rwmutex` values shared by `arc` and the `mutex[T]` and
  `cell` guard APIs held across statements have no Go form. Translator
  gaps (repros recorded in the T6 report): `f(g())` where `g` returns
  two borrowed pointers; a function returning a pointer into a
  package-level variable is reported as writing it; `//gbc:clone`
  above `go func(ch chan T){...}(ch)` has no effect and `//gbc:clone`
  of a package-level slice is reported as a write; `errors.As`
  inside another expression or after the first operand of `&&`/`||`
  (M61 accepts it negated, first in a chain, in an `else if` and after
  an init statement); a pointer parameter stored in a borrowing struct's
  field ("both owns and borrows"); a local func value deferred in a
  loop or started with `go` stays borrowing; a method value stored in
  a func-typed field.
* Module dependencies (M50 T1, 0040): resolved offline (`go mod
  download` first, or vendor them); `gbc translate -o` writes dependency packages under `_deps/`, where
  the GBC output tree cannot resolve them, so build Go input with
  `gbc build`. Pruning (M50 T8) removes only unreachable functions
  and methods of dependencies: a type or package-level variable whose
  declaration uses `reflect` or `unsafe` still blocks the build, and the
  main module is translated whole. A reachable function using
  `reflect`, `unsafe` or cgo is an error with its call chain (M50 T9),
  even when the use is only through an interface conversion's method
  set; a dependency's fix is a gbc-tagged twin in a fork of the module.
  `gbc.hints` (M50 T6)
  applies only to packages of other modules (a main-module package
  uses comments), a hint is never reported as unneeded (only a version
  change marks a section stale), and a dependency's error that only a
  statement directive (`//gbc:clone`, `//gbc:take`, `//gbc:move`) fixes has no hint
  form (M50 T7): it needs a `gbc`-tagged twin in a fork of the module.
* Go ecosystem (M50 T11-T14, docs/ecosystem.md): the current status of
  each of the 57 packages in the 28-module corpus is in
  `ecosystem/manifest.txt` (checked by `make ecosystem`, rewritten with
  `-update-ecosystem`; docs/ecosystem.md has each milestone's re-run).
  On 2026-12-11: 12 compile, 12 need hints and 33 are blocked (18 by a
  translator rejection, 10 by `reflect` setters, 2 by borrowing
  structs, 1 each by `unsafe`, struct equality and a nil value); the
  tests of 3 packages give `go test`'s outcomes. None of the corpus's
  six `main` packages compiles without hints, so the differential runs
  have compared none.
* `gbc translate -w` / `-pin` (M48 T20, T21): `-w` adds directives but
  never removes stale ones (they are reported) and never inserts a
  placeholder (`//gbc:guards FIELD...`); `-pin` pins only
  exported functions and methods of exported types outside `main`, and
  nothing for functions used as values. Errors that no directive fixes
  get no suggestion, and suggestions are found one fixed-point round at
  a time (`-w` repeats up to 9 rounds).
* `//gbc:shared` and `//gbc:weak` (M48 T8, T10, 0040): a shared type's
  handles cannot be compared with `==`; a method that keeps its
  receiver as a handle becomes a function, so it cannot be a method
  value or satisfy an interface; an object referenced only through
  `//gbc:weak` fields is destroyed (Go keeps it alive): locals keep
  their handles to the end of their scope (0040 T10 amendment,
  2026-12-06), but after it a leaf returned from the function that
  built its tree has a nil `parent` unless something else holds the
  root; a
  `//gbc:shared sync` value is locked for each statement that touches it
  (reads too: no concurrent readers), cannot also be guarded by a
  `sync.Mutex`, and has no weak handles; a statement that locks one
  cannot call code that may lock a value of the same type (checked by
  type and, for function values, by signature: `c.Merge(other)` is
  rejected). Fields named by `//gbc:guards` can only be
  accessed with their mutex locked: reads after `wg.Wait()` are errors,
  and "Locked" helper methods need `//gbc:locked mu` (M60, 0047);
  package functions called only with a package-level mutex held are
  inferred as such helpers (M98, 0074 decision 2), but one also called
  without the mutex held, used as a value, or exported is rejected. A
  `//gbc:locked` helper cannot return a pointer or sub-slice into the
  data it guards, be a method value, satisfy an interface (its signature
  gains the guard), or be called on a receiver the caller reassigns;
  for an inferred mutex, a region's call that would lock it again is
  found through methods on the same receiver (field mutexes) or any
  call (package-level and local mutexes), not through function values
  or interfaces of a field mutex. A `defer mu.Unlock()` must be in the
  function's top-level block (Go holds the lock until return). A `//gbc:shared` variable (M53 P5) is a
  local map or slice used only by index, slice, range or as a call
  argument; it cannot be returned, stored, reassigned or appended to,
  and a write while another statement borrows it (inside a `range` over
  it) panics. A `//gbc:result borrows(x)` result cannot be
  nil, a method's such result also borrows its other reference
  arguments, and a function returning another accessor's result is not
  translated. The result of a `//gbc:borrows` constructor
  can only be kept in one variable and used through its fields and
  methods. A `//gbc:closer` type's second `Close` returns nil
  without running (Go runs it again), and a `defer x.Close()` that is
  not the function's first defer, or whose `x` is reassigned or a
  parameter, keeps `x` borrowed until the function returns.
* `//gbc:mut` (M48 T12, 0040): an interface method implemented with a mutating receiver in another
  package needs `//gbc:mut` in the interface's package (M48 T12);
  implementations are matched structurally, so a type of another
  package whose methods merely match an unmarked interface is reported
  even if it is never converted to it.
* `//gbc:unsupported` (M48 T16, 0040) drops a function's body but still
  lowers its signature, so a parameter or result type GBC cannot
  express still fails (M50 T8 prunes unreachable code of dependencies
  only, not of the main module); converting
  a value whose type has an unsupported method to any interface is an
  error, even if the method is never called through it; a conversion in
  a context the translator does not track for boxing is not reported
  and reaches the stub, which panics with the reason.
* C package tree (M51, 0041): user packages whose import path starts
  with `gbc/` or `std/` share directories with the generated runtime and
  standard library in the C tree; a clash of two file paths is reported
  as an error. Since M54 a unit includes only its package's header and
  the headers whose names it uses, so changing an exported type
  recompiles the package, its importers and their importers (through
  their headers), not every unit. Type descriptors (`gbc_type_dN`) and
  goroutine starts (`gbc_gostart_N`) are still numbered across the
  program: adding a dynamic type or a `go` statement renumbers them and
  recompiles the units that name them. A cold build of the
  50-package module still uses more CPU than before M51 (+9% after M54,
  +22% at M51; the C compiler's share is within 4%, the rest is in gbc
  itself), and wall-clock parity could not be measured on a loaded
  machine (docs/performance.md): three units per package instead of
  one, each paying the runtime and system headers. The
  object cache is never trimmed automatically: user units add entries on
  every edit (`gbc clean -cache`). `gbc build` compiles GBC-syntax
  input without `-g` (Go input has it): kept, since M53 retires GBC
  syntax for users.
* Translator (M14): see "Still rejected" in
  docs/design/0016-translator.md — aliasing needs `-clone`/`-rc` (no
  proof that a slice/map clone is exact when neither copy is mutated),
  pointers or sub-slices into storage translate only in the shapes of
  0025 and 0052 (borrowing structs with one lifetime, passed to and
  returned from functions with elided lifetimes since M68, a `*S` result
  or local box held as a value used through one variable, an owned
  buffer stored only at a construction of a local struct (hoisted into a
  local, M68; otherwise a `maybe`/`mutmaybe` field, 0052 decision 4b,
  holds owned or borrowed data at run time: numeric or boolean elements
  only, a field declared alone in a non-generic struct, never appended
  to, the struct never copied; a `*S` field every literal sets to a new
  `&S{...}` and nothing assigns is a box `*S[a]`; `&S{...}` returned as a
  function's single named-interface result or initializing a local `var
  x I` is an `I[_]`, whose borrow lasts to the end of its scope, and is
  rejected as an argument, a later assignment or one of several results,
  M68; a slice field only ever set to sub-slices of an array field of
  the same struct, read through len, indexes, x.f[i:], arguments and
  ranges, is two offsets into that array, 0052 decision 7, M68; a
  pointer field to a sibling field is rejected), not stored in containers; reference results; `&xs[i]`-or-`nil` results
  used as `r != nil`/`*r`), nil-able pointer fields and other nil-able
  results are rejected (a nil-able reference `ref[T, nil]` exists since
  M87 but only for receivers, parameters and locals, 0058; the
  translator infers it only for a pointer receiver or parameter that is
  itself compared with nil, and only for a pointer to a struct), a
  nil-able receiver or parameter used before its nil test (or after an
  assignment, through a tested copy, in a closure created before the
  test) is rejected ("t may be nil here") where Go would panic only when
  it is nil, a nil `*T` converted to an interface is a nil interface
  (Go: a non-nil interface holding a nil pointer, whose methods run with
  a nil receiver; GBC panics calling them, 0058 decision 5), no pointer
  identity comparison, local WaitGroups only in the `wg.Go` shapes of
  0016 (`Add` counting exactly the goroutines that
  follow; `Done` deferred, last, or in a deferred literal; M61; a
  WaitGroup in a field, behind a pointer or at package level is a
  counting WaitGroup since M63, 0060: its struct becomes `arc[T]` with
  read-only fields, `go p.M(args)` needs constant, variable or field
  arguments, embedded WaitGroups and value locals of such structs
  (`var g Group; g.Go(...)`) are rejected, and a function parameter a
  goroutine calls, as in errgroup's `Go(f func() error)`, cannot be
  owned yet; a function parameter compared with `nil`, given `nil` by
  a caller or stored, as go-difflib's `isJunk`, is an owning closure,
  so a literal passed for it cannot capture a borrowed variable, 0072
  decision 7c, 7d), `f(g())` when `f`'s variadic parameter must
  become an owned slice or a mutable view, `errors.As` only right
  after `var target T` (or an initializer without effects, used only
  where the call succeeded) in an `if` condition (the whole condition,
  negated, or the first operand of `&&`/`||`) or as an `ok := ...` value,
  not with a target of interface type (except in a function whose
  whole body is `return errors.As(err, target)`, which becomes a
  generic forwarder whose callers follow the same rules, M94 T16), and `Unwrap` methods only returning a receiver field or the result of one
  `v, ok := recv.F.(error)` (nil through `if !ok { return nil }`, M94 T12) (0028);
  modules with local packages translate (M35, 0031); a package's
  translation no longer depends on its importers (M49 rules, 0040
  "Implementation notes (M49)"), so an importer that uses a library
  function as a value, aliases a library type under `-rc` or stores a
  borrow in a library struct needs a directive in the library
  (`//gbc:param NAME=own`, `//gbc:shared`, `//gbc:borrows`; a hint for
  a dependency), and an exported pointer result is always `mut` (its
  slice parameter a `mutview`, so callers holding only a view cannot
  call it); an interface's parameter modes come from the
  implementations in its own package (Go's owned modes when it has
  none, so callers' arguments move) unless `//gbc:param` on the method
  pins them, and an implementation in a package that does not import
  the interface's keeps its own modes (a mismatch is an error where it
  is converted); a package analysed after a change still lowers its
  imports again (M49 T6, `docs/performance.md`); an `init` that becomes the
  initializer of the variables it writes runs while variables are
  initialized, in dependency order, rather than after all of them (seen
  only if it prints or reads the clock; M61); `defer w.Flush()` becomes
  explicit flushes that do not run while a panic unwinds; `-rc` cells
  panic at run time on overlapping borrows Go's pointers would allow;
  a `T` stored by value in an interface has Go's value
  method set (its own pointer-receiver `String` is not called and it
  does not satisfy an interface through it; 0072 decision 7n), but
  storing one whose pointer-receiver `String`/`Error`/`GoString` is
  promoted from an embedded field is rejected; `%s` of a struct value
  prints its int fields as `%v` does (Go: `%!s(int=3)`); a `T` and a `*T` stored in interfaces
  print like Go, but `x.(*T)` also matches a stored `T` (GBC's assertion
  has one form); a loop variable bound to an element that a library
  iterator lends (`for _, p := range slices.All(ptrs)`) is cloned when
  Go's copy is kept, so pointers and other inexactly cloneable elements
  are rejected there (M38); ranging over a map whose key type is a type
  parameter and using the key as a value is rejected (GBC binds the key
  as a reference for non-Copy instantiations and as a value under the
  generic body's Copy archetype).

* Range over functions (M38, 0034): a conflict between the loop body
  and what the iterator borrows is reported at the range statement; the
  body cannot move variables of the enclosing function (it is a
  borrowing closure), but `return v` of such a variable works; a result
  computed in the body needs a zero value; `defer` in the body records
  arguments of owned types with zero values (fmt operands are copied),
  evaluates the deferred function at exit (it cannot use the body's
  variables), and in a loop nested in another loop runs its calls when
  the latest execution's wrapper runs; a returned iterator must be a
  literal in the return statement capturing only Copy values and
  references; `%T` of an iterator prints its function type; no
  `iter.Pull`. Library iterators: `slices.All`/`Values`/`Backward`
  take a view (`&s`) and lend non-Copy elements as references;
  `slices.Collect`/`Sorted` of borrowed elements clone them and need a
  basic element type; `strings.SplitSeq`/`FieldsSeq` split eagerly.
* Generics (M21, M24): see "Limitations" in docs/design/0023-generics.md
  and "Unresolved questions" in 0026-borrowing-generics.md — type
  arguments must be owned (no `ref`/`view` type arguments; borrowing is
  written in generic code with lifetimes after the type parameters,
  `Iter[T any, a lifetime]`); lifetimes are never inferred from type
  arguments; no generic methods. Type aliases (generic ones included) are
  accepted in Go input only, where the translator writes each use as its
  target (0072 decision 6); GBC syntax has no alias declarations, and an
  alias embedded as a struct field or naming an unexported type of
  another package is still rejected. A generic function
  value needs its type arguments written or a target function type to
  infer them from, as in Go (0029); a generic function with lifetime
  parameters cannot be a value. Code over an unconstrained `T` (and over
  `comparable`/`cmp.Ordered`, which include owned strings) must not copy
  `T` values, unlike Go. The generic heapsort benchmark runs ~1.4× Go's
  time: instance code equals hand-written code, and the gap is GBC's
  slice bounds/move bookkeeping in the sift loop.
* Standard library (M13.2): only the packages and functions listed in
  [stdlib-coverage.md](stdlib-coverage.md) (generated by `make stdcov`
  from `stdlib/_src`; it gives the current package and member counts);
  in GBC syntax, calls need explicit borrows
  (`strings.Contains(&s, &"x")`); results are copies (no zero-copy
  substrings); `strconv` has `AppendInt`, `AppendUint` and
  `AppendFloat` but not `AppendBool` or the `AppendQuote*` functions;
  `errors.As[T](&err)`
  returns `(ref[T], bool)` (T needs a zero value; only in a two-value
  assignment; no `As` method protocol); `Unwrap` methods must be `Unwrap() ref[error]` and
  `errors.Unwrap` returns a borrow (test it with `*r == nil`); `fmt.Errorf` wraps one error with `%w` (moved
  in), no `errors.Join`, and a package-level error may wrap only
  `errors.New`/`fmt.Errorf` values or package-level errors; with a
  non-constant format, `%w` prints like `%v` (also for operands that are
  not errors, where Go prints `%!w(...)`) and nothing is wrapped; some `slices` and `sort`
  functions are compiler built-ins rather than generic library code
  (`slices.Contains`, `Index`, `BinarySearch`, `Max`, `Min`,
  `SortStableFunc`, `IndexFunc`, `ContainsFunc`, `sort.SliceStable`;
  0030); `slices.Equal`/
  `Contains`/`Index` need basic element types. `unicode` tables follow the host Go's Unicode version when
  regenerated (`go run ./stdlib/unicode/gen`, then `go run
  ./stdlib/lower`).
* math/big (M73, 0070 decision 6; the rules for methods that return or
  alias their receiver are under "Go input cannot state these GBC
  constructs" above) is Go's source with marked `GBC (M73)` edits.
  Where Go returns nil the methods return their receiver (`SetString`,
  `Float.Parse`, `ModInverse` and `Exp` with no inverse, `ModSqrt` of a
  non-square, `Rat.SetFloat64` of a non-finite value):
  check the `ok`/`bool` result or the value, not `== nil` (a comparison
  with nil is a type error). `QuoRem` and `DivMod` return two results
  that both borrow both `z` and the remainder argument. `Rat.Num` and
  `Rat.Denom` borrow their `Rat` mutably (Go's results can be written
  through; `Denom` of a zero `Rat` sets its denominator to 1), so
  `fmt.Println(r.Num(), r.Denom())` is a borrow error: one per
  statement. `Float.Int`
  and `Float.Rat` always return a new value (they also set a non-nil
  argument). `big.ErrNaN` is a panic value of type `error`
  (`recover().(big.ErrNaN)` works). Arithmetic is Go's pure-Go code (no
  assembly: docs/performance.md). `fmt` prints `*Int`, `*Rat` and
  `*Float` with their `String` method for `%v`/`%s` only: other verbs
  and flags (`%x`, `%08d`, `%.3f`) print the struct's fields (Go
  calls `Format`), and the `Format`/`Scan` methods (Go's fmt.go) are
  not provided; use `Text`, `Append` or `String`.
* Utility packages written in Go (M41, 0037 amendment): `bytes`
  results are copies where Go's alias the argument (`Fields`, `Split`,
  `Trim*`, `Cut*`, `Buffer.Bytes`, `Buffer.Next`), so writing through a
  result does not change the argument or the buffer; `bytes.NewReader`
  copies its slice; `Buffer` has no `ReadFrom`/`WriteTo` (`io.Copy` uses
  `Read`/`Write`) and no `Lines`/`SplitSeq`/`FieldsSeq` iterators;
  `Buffer` and `Reader` lock a mutex per call (they are safe for
  concurrent use, Go's are not), and `Cap`/`Available` follow GBC's
  growth, not Go's. Passing an untyped `nil` where a `bytes` function
  takes a slice (`bytes.Replace(s, old, nil, n)`) is not translated;
  pass `[]byte{}`. `encoding/base64` and `encoding/hex` have no stream
  `NewEncoder`/`NewDecoder` (nor `hex.Dumper`): they would keep a
  borrowed writer or reader inside an interface value. A
  `[]*base64.Encoding` holding the package's encodings is not
  translated (globals cannot be moved into a slice); pass each
  `*base64.Encoding` directly.
  `crypto/sha256` is Go's generic block function (no SHA-NI or AVX2
  assembly): about half Go's throughput on long inputs, SHA-512 about
  60% (docs/performance.md, M72 T6). Since M72 the hashes (`crypto/md5`, `sha1`,
  `sha256`, `sha512`, `sha3`) are Go's generic code; each `hash.Hash`
  keeps its state behind a mutex (safe for concurrent use; Go's is
  not), and its dynamic type is an unexported wrapper, not Go's
  `*sha256.Digest` of the internal package; `Clone` and the binary
  marshaling are provided. `crypto.RegisterHash` (M72 T7) calls its
  constructor once and keeps that hash as a prototype that `Hash.New`
  clones (Go calls the constructor at each `New`): a registered hash
  must implement `hash.Cloner` (the standard library's do), and a
  constructor with side effects runs once. A hash package registers
  only when it is imported by name (GBC rejects `import _
  "crypto/sha256"`). `hkdf.Extract`/`Expand`/`Key` and
  `pbkdf2.Key` take `h func() hash.Hash` where Go's are generic over
  the hash type (`hkdf.Key(sha3.New256, ...)`, whose constructor
  returns `*sha3.SHA3`, needs a `func() hash.Hash` wrapper): a value
  of a type parameter cannot become an interface value. An HMAC whose
  hash is not a `hash.Cloner` fails `Clone` with Go's message but not
  wrapping `errors.ErrUnsupported` (GBC's `errors` has none); HMAC
  rewrites its pads on `Reset` instead of restoring marshaled states
  (same output). An HMAC over SHA-3 is a `hash.Cloner` (Go's is not). The ciphers (M72 T4): `crypto/cipher`'s
  `dst` and `src` cannot be one buffer (`stream.XORKeyStream(buf, buf)`,
  `block.Encrypt(b, b)`, `aead.Open(ct[:0], ...)` are rejected; encrypt
  into a second buffer, `Open(nil, ...)`); a mode owns the
  `cipher.Block` it is given (one Block per mode); AES and GCM are Go's
  generic code (no AES-NI, not constant time, as Go's generic AES;
  AES-CTR and AES-GCM run 15-30x slower than Go's assembly, on par with
  Go's `purego` build, docs/performance.md);
  `StreamWriter.Close` is on `*StreamWriter`;
  `crypto/rand` (M72 T5) reads getrandom(2) directly (Go: its DRBG
  seeded from it), panics if the kernel cannot provide bytes (Go: a
  fatal error; no /dev/urandom fallback for Linux before 3.17), and
  `rand.Reader` cannot be replaced; Go code copying `rand.Reader` where
  an owned value is needed (`var r = rand.Reader`, `r = rand.Reader`)
  gets a fresh, equivalent reader (`rand.NewReader()`, a GBC extension;
  M98, 0074 decision 5), so `r == rand.Reader` is false where Go says
  true (Go promises no identity for zero-size values either); `rand.Int` and `rand.Prime` are
  Go's code over GBC's math/big (M73 T5).
  Internal library packages (M67, 0014 amendment of 2026-12-05):
  GBC's library has no FIPS 140-3 mode and no BoringCrypto, ever:
  `crypto/internal/fips140.Enabled` and `boring.Enabled` are false,
  `fips140only.Enforced` is false and nothing is FIPS-approved. A
  program whose crypto imports `crypto/internal/fips140` panics at
  start-up when `GODEBUG` asks for the mode (`fips140=on`, `only` or
  `debug`) instead of running with it as Go does. `internal/godebug`
  reads `GODEBUG` once at start-up: changing it later with `os.Setenv`
  has no effect (Go follows it), a setting it does not name is empty
  whatever the main module's go.mod `go` line or `//go:debug` lines
  (Go applies older defaults for older modules), bisect patterns
  (`name=value#pattern`) are ignored and non-default behaviour is not
  counted (`runtime/metrics` has no `/godebug/` metrics). `internal/saferio` has no
  `ReadDataAt` (no `io.ReaderAt` yet) and its `SliceCap` is
  `//gbc:unsupported` (it needs `unsafe.Sizeof` of a type parameter;
  use `SliceCapWithSize`); `internal/godebugs.Lookup` is unsupported
  (it returns a pointer into a package-level table). Go's internal
  rule is enforced for library packages only, not for the internal
  packages of user modules.
  `crypto` packages (M72, docs/design/0062-crypto-primitives.md):
  constant time is promised only where it is checked:
  `crypto/internal/constanttime` (an intrinsic in Go, arithmetic and
  shifts in GBC) and `crypto/subtle`'s scalar functions compile to
  machine code without conditional jumps, and the loops of
  `ConstantTimeCompare` and `ConstantTimeCopy` jump on lengths only
  (`TestConstantTimeNoBranches`, gcc -O2 on x86-64); neither C nor gcc
  promises it for other code or other compilers, and GBC adds no
  optimization barrier. `subtle.WithDataIndependentTiming` just calls
  `f` (as Go on amd64: no DIT). `crypto/internal/fips140/alias`'s
  overlap tests are externs comparing addresses; the FIPS self-tests
  are left out (FIPS mode is never on) and the service indicator never
  reports approval. `crypto/internal/fips140/subtle`'s `xorBytes` is a
  byte loop (Go's generic code reinterprets words through `unsafe`).
  Curve internals (M76, docs/design/0077-public-key-crypto.md; every
  edit marked `GBC (M76)` in `stdlib/gosrc`):
  `crypto/internal/fips140/edwards25519` and its `field` package are
  Go 1.26.2's `purego` code with these differences: the `SetBytes`,
  `SetCanonicalBytes`, `SetUniformBytes` and `SetBytesWithClamping`
  methods return their receiver (unchanged) with the error where Go
  returns nil; `Point` has no `incomparable` field (Go only forbids
  `==` with it); `Bytes` returns a new 32-byte slice (Go's outlined
  array, same result); calls whose receiver is also an argument after
  an earlier call are split into two statements (same evaluation
  order); package-level constants (`d`, `d2`, the identity and
  generator points) are computed by initializer functions; the
  base-point tables are built on first use in `once[T]` cells
  (basepoint_gbc.go; Go: package-level structs behind a `sync.Once`).
  `crypto/internal/fips140/drbg` only has `Read`, which reads
  `crypto/internal/sysrand` (Go's behaviour with FIPS mode off; no
  CTR_DRBG), or the testing reader `testing/cryptotest` sets, behind a
  mutex (Go's is a plain global, M76 T7). Constant time: `field.Element.Select` and `Swap`, the
  fiat scalar functions with their inlined `fiatScalarCmovznzU64` and
  the lookup tables' `SelectInto` are checked by
  `TestConstantTimeNoBranches`, with M72's limits.
  ML-KEM (M76 T5): `crypto/internal/fips140/mlkem`, `crypto/mlkem` and
  `crypto/mlkem/mlkemtest` are Go 1.26.2's code without the FIPS
  self-test and pairwise consistency test; encapsulation builds the
  ciphertext in a new slice and copies the shared key out of the hash
  output (Go writes into an outlined array and returns subslices: same
  bytes), the decoders take slices of the ciphertext where Go converts
  them to array pointers, the encoders grow their output with a byte
  loop (`growZero`, Go's `sliceForAppend`), and `ntt`/`inverseNTT`
  index one array where Go takes two subslices of it.
  `crypto.Decapsulator.Decapsulate` borrows its ciphertext
  (`//gbc:param ciphertext=view`). Constant time:
  `TestConstantTimeNoBranches` checks `polyAdd`/`polySub` (with
  `fieldReduceOnce` inlined) in the -O2 build and `fieldReduceOnce`,
  `fieldAdd`, `fieldSub`, `compress` and `decompress` in a build with
  the C compiler's inlining off (their one jump there is on the public
  shift count; inlined, the count is a constant). The encoders and
  decoders themselves are not checked: their bounds checks and appends
  branch on lengths, which the check cannot tell from data.
  Ed25519 (M76 T2): `crypto/ed25519` and
  `crypto/internal/fips140/ed25519` are Go 1.26.2's code without the
  FIPS self-test, the pairwise consistency test and `fips140cache`
  (`PrivateKey.Sign` and `Sign` expand the key on each call); the
  internal keys' `Seed`, `PublicKey` and `Bytes` return new slices (Go:
  outlined arrays, same bytes). `GenerateKey(nil)` reads
  `crypto/internal/rand.Reader` (Go's default; GBC has no GODEBUG, so
  `cryptocustomrand=1` cannot be set); a non-nil reader is read, as in
  Go. The `rand` arguments of `GenerateKey`, `crypto.Signer.Sign`,
  `crypto.MessageSigner.SignMessage` and `crypto.SignMessage` are
  borrowed for the call, and `Sign`'s digest and options and
  `SignMessage`'s message and options too: a `crypto.Signer`
  implementation that keeps any of them does not implement the
  interface. `crypto/internal/rand` has only `Reader` and
  `SetTestingReader`.
  NIST curves (M76 T3): `crypto/internal/fips140/nistec` and its `fiat`
  package are Go 1.26.2's pure-Go code on every architecture (Go uses
  assembly for P-256 on amd64, arm64, ppc64le and s390x); scalar
  multiplication takes 3.4-7.6× the time of Go's pure-Go code (more
  against Go's assembly, not measured; docs/performance.md). `SetBytes`, `ScalarMult` and `ScalarBaseMult`
  return their receiver (unchanged; Go callers never read it) with the
  error where Go returns nil; `Bytes`, `BytesX` and
  `BytesCompressed` return new slices (same bytes); the curve
  constants `b` are initializers and the generator tables are built on
  first use; P-256's embedded table is decoded on first use (Go
  reinterprets it). Constant time: the fiat conditional moves, the
  elements' and `P256Point`'s `Select` and the table `Select` loops are
  checked by `TestConstantTimeNoBranches`; jumps to the cold panic
  paths (nil boxes, bounds) are allowed there, the rest of the point
  arithmetic is not checked.
  ECDH (M76 T4): `crypto/ecdh`'s curves are values (Go: pointers to
  singletons) and cannot be compared with `==` in GBC (interface
  values compare only with nil): compare `c.String()`s.
  `PrivateKey.PublicKey()` (and `KeyExchanger.PublicKey()`) returns a
  shared borrow of the private key (`//gbc:result ref borrows(k)`): a
  public key kept past its private key is rejected (keep
  `PublicKey().Bytes()`), and the key cannot be moved while the borrow
  lives; `k.ECDH(k.PublicKey())` works and `*PrivateKey` implements
  `KeyExchanger`, as in Go. `Public()` returns a new `*PublicKey` (Go: the same pointer as
  `PublicKey()`). `GenerateKey` always reads the internal random source
  (Go 1.26's default; `GODEBUG=cryptocustomrand=1` cannot be set). The
  NIST curves' `ECDH` decodes the peer's public key again (Go keeps it
  decoded). No BoringCrypto, no FIPS 140-only mode.
  HPKE (M76 T6): `crypto/hpke`'s KEMs, KDFs and AEADs are values (Go:
  pointers to singletons; `%T` prints `hpke.aead`, not `*hpke.aead`)
  and cannot be compared with `==`: compare `ID()`s. `NewSender`,
  `NewRecipient`, `Seal` and `Open` borrow their arguments.
  `NewDHKEMPrivateKey`, `NewHybridPrivateKey`, `NewMLKEMPublicKey`,
  `NewMLKEMPrivateKey` and `NewHybridPublicKey`'s ML-KEM key take
  ownership of the key passed (Go keeps a reference): using that key
  afterwards is rejected. `NewDHKEMPublicKey` and `NewHybridPublicKey`'s
  ECDH key, and `PrivateKey.PublicKey()`, hold a new `ecdh.PublicKey`
  with the same bytes (Go shares the pointer); the hybrid private key's
  `Bytes()` returns a copy of the seed. `DHKEM` identifies a curve by
  its name. The AES-GCM AEADs are `crypto/cipher`'s GCM (Go: the FIPS
  module's HPKE GCM, the same outside FIPS 140-3 mode). The vendored
  `golang.org/x/crypto` packages behind `ChaCha20Poly1305()`
  (`vendor/golang.org/x/crypto/chacha20poly1305`, `chacha20`,
  `internal/poly1305`) serve the library only, as in Go: a module's own
  `golang.org/x/crypto` is the module's; `chacha20.Cipher` does not
  implement `cipher.Stream` there (GBC's `Stream` has a shared
  receiver).
  `testing/cryptotest` (M76 T7): `SetGlobalRandom` sets the
  crypto packages' testing source (`crypto/internal/fips140/drbg`),
  which `crypto/rand.Read`, `crypto/rand.Reader` (itself never
  replaced: GBC globals are read-only), AES-GCM's random nonces and the
  key generators read, with Go's bytes; the import of
  `crypto/internal/rand` it needs (Go: `go:linkname`) is allowed for
  this package only, and the parallel check is the GBC-only method
  `testing.T.CheckParallel` (Go: the unexported `checkParallel`). It
  does not check that the binary is a test (GBC has no
  `testing.Testing`).
  `math/rand` and `math/rand/v2` have no `Float32` (not provided yet;
  their `ExpFloat64`/`NormFloat64` use Go's float32 rounding) and v2 has no generic `N` (GBC generics cannot convert a
  type parameter to `uint64`); `PCG` and `ChaCha8` cannot be
  marshaled. A `Rand` built on a `Source64` other than
  `NewSource`'s draws `Uint64` from two `Int63` calls (a type
  assertion only borrows, so a mutating `Uint64` cannot be called
  through it). The top-level functions lock one mutex per call;
  `Seed` is a no-op (Go 1.24's default; GODEBUG is not read).
  `runtime.GOOS` and `GOARCH` are variables, not constants (a
  `const` cannot be initialized from them). Out of scope by design
  (M85, docs/design/0064-out-of-scope-packages.md): `runtime/cgo`,
  `runtime/race`, `runtime/coverage`, `runtime/pprof`,
  `runtime/trace`, `net/http/pprof`, `plugin`, `unique`, `weak` and
  `testing/synctest` are rejected at the import (blank imports too),
  and `runtime.SetFinalizer`, `AddCleanup` and `KeepAlive` at the
  call. `runtime.Caller(skip)` reports no caller (`ok == false`, listed
  by `-explain`) except `runtime.Caller(0)`, resolved where it is
  written; `FuncForPC` knows only such pcs, `Func.FileLine` and `Entry`
  report the `Caller(0)` site, and `Callers`/`CallersFrames` are not
  provided (M94 T17, 0072 decision 11). `runtime.GC` returns at once and
  `runtime/debug.FreeOSMemory` only calls glibc's `malloc_trim`;
  `debug.SetGCPercent` ignores its argument and returns -1 where Go
  returns the previous setting (100 by default). `runtime/debug`
  (M84, docs/design/0068-os-runtime-extras.md): `Stack` and
  `PrintStack` give `goroutine [running]:` and a line saying call
  frames are not recorded (no goroutine number, no frames);
  `ReadBuildInfo` records `-compiler=gbc` and `CGO_ENABLED=0`, no VCS
  or `CGO_*FLAGS` settings, `GoVersion` "go1.26.2", and the main
  module's version "(devel)" (Go derives one from VCS tags);
  `SetMaxStack`, `SetMaxThreads`, `SetMemoryLimit` and `SetTraceback`
  record their value and return the previous one without effect;
  `ReadGCStats` reports no collection; `WriteHeapDump`,
  `SetPanicOnFault`, `SetCrashOutput` and `CrashOptions` are rejected
  by design. A program compiled with `gbc emit-c`/`CompileSource`
  from one file outside `gbc build` has no build information
  (`ReadBuildInfo` reports false). `os/user` (M84) is Go's pure-Go
  implementation (as with `CGO_ENABLED=0` or `-tags osusergo`): it
  reads /etc/passwd and /etc/group only, so users and groups known only
  through NSS (LDAP, systemd-homed, SSSD) are unknown. `log/syslog`
  (M84): `Dial` takes `unix`, `unixgram` and `tcp`/`tcp4`/`tcp6` (no
  `udp`: GBC's net has no UDP); `NewLogger` is not provided (a
  `log.Logger` borrows its writer: call `New`, then `log.New`).
  `runtime/metrics` (M84) has four
  metrics: `/gc/cycles/total:gc-cycles` (always 0),
  `/gc/gomemlimit:bytes`, `/sched/gomaxprocs:threads` and
  `/sched/goroutines:goroutines` (the program's goroutines; Go's also
  counts its runtime's); every other name reads as `KindBad`, and no
  value is a histogram. `crypto/fips140` reports the
  mode off (`Enabled`, `Enforced` false, `Version` "latest",
  `WithoutEnforcement` calls its function). `strings.Replacer`
  searches the old strings at each position in turn (no trie):
  O(len(s) x total old length), slower than Go's for many pairs.
  `flag`: a value from `flag.String` (and the other constructors) is
  used only as `*p` (read, or `*p = v`); storing `p`, passing it to a
  function or `*p += x` is reported. A variable bound by `XxxVar` is
  a handle: its address cannot be taken elsewhere, and a package-level
  one cannot be assigned by the program (only its flag set writes it). `CommandLine`,
  `SetOutput`, `Var`/`Func`/`TextVar` (custom `flag.Value`s),
  `Lookup` and `Visit` are not provided. `flag.Usage` and
  `FlagSet.Usage` (M94, 0072 decision 7a) hold only a named function
  or a function literal that captures nothing ("can hold only a named
  function or a function literal that captures nothing"); they are
  assigned, called and compared with nil, never copied (`u :=
  flag.Usage` is reported). Each call holds the hook's own lock, so a
  `Usage` that calls or assigns `flag.Usage` itself panics (the checked
  lock) where Go recurses or replaces it; two goroutines calling it run
  one at a time. A `FlagSet` from `NewFlagSet` has a nil `Usage` (Go:
  its default-usage method value, not nil), which prints the same
  default message.
  `log`: the standard logger writes to standard error only
  (`log.SetOutput`, `log.Writer`, `log.Default` are not provided;
  `log.New` loggers take any writer). `Llongfile` prints the file's
  base name, as `Lshortfile`; `Output`'s calldepth is ignored (the
  position is that of the call). A slice or map literal passed to a
  `...any` parameter of a function other than fmt's (`l.Printf("%v",
  []int{1})`) is not translated ("interface values own a heap
  value"): format it with `fmt.Sprint` first.
  `log/slog`: `HandlerOptions.ReplaceAttr` is a thread-safe owning
  closure shared by the handlers (M99 T12, 0078 decision 8; gbc
  translate writes `slog.ShareReplaceAttr(...)` around the value): one
  that changes what it captures is called under its own lock
  (`slog.LockedReplaceAttr`, listed by -explain), so the handlers'
  calls are serialized; a named function given as `ReplaceAttr` does
  not translate (write a literal calling it), and neither does a
  literal that captures a borrow or, written inside the call that
  makes the handler, a counter it changes and the program reads later
  (write the options in a statement of their own). `AddSource`,
  `Record.PC` and `Record.Source` know the logging calls gbc translate
  sees (it writes the GBC-only `InfoAt(slog.Source{...}, ...)` forms
  with Go's function name, absolute file and line, registered in
  runtime's call-site table when the record is made); method values,
  calls through an interface, GBC-syntax code and the standard
  library's own calls give records without a source, and so do the
  `log` package's entries after `SetDefault` (Go gives them one when
  `log`'s flags had `Lshortfile` or `Llongfile`). `SetDefault` of a
  logger whose handler borrows a local buffer is rejected where the
  checker sees the borrow ("a package-level logger cannot hold a
  borrow") and panics otherwise (a logger received as a parameter);
  `Default()` returns a logger sharing the default handler, which a
  later `SetDefault` does not change. After `SetDefault`, `log`'s
  standard logger writes through the handler as in Go (the GBC-only
  `log.Sink`); `log.SetOutput` stays unavailable. `Handler` is Go's interface with shared receivers (M99
  T11, 0078 decision 6 (a)): a custom handler whose `Handle` (or other
  method) changes its receiver does not implement it (keep the state
  behind a mutex); a handler cannot return itself where Go returns `h`
  (return a copy). A text or JSON handler over a local `bytes.Buffer`
  the program keeps using is a borrowing `slog.BorrowingHandler` (gbc
  translate writes `NewBorrowingTextHandler` and `slog.NewBorrowing`):
  it is not a `slog.Handler` value (not in a `MultiHandler`, a
  `slog.Handler` variable or a custom wrapper), its logger cannot go to
  another goroutine or outlive the buffer, and `Logger.Handler()` of it
  panics; a borrowed writer other than a `bytes.Buffer` (a
  `*strings.Builder`, a borrowed `io.Writer` parameter) is not accepted
  (give the handler an owned writer). An `io.Writer` parameter that a
  program passes to `slog.NewTextHandler` is owned, so its callers move
  their writer in. The owning handlers get `os.Stdout`/`os.Stderr` as
  `os.CopyStdFile` handles and `io.Discard` as `io.NewDiscard()` (equal
  but not identical to the globals). `MultiHandler.Handle`'s joined
  error has Go's text, but `errors.Is` does not look inside it.
  A `Value` owns
  what it holds (M99 T10, 0078 decision 7 (a)): `slog.Any(k, x)` and
  `AnyValue(x)` take `x` (a later use of `x` needs `//gbc:clone` or a
  cloneable type, as for the `...any` arguments of `Info`), copies of a
  `Value` share it (an arc), and `Value.Any`, `Group` and `LogValuer`
  return borrows of the `Value`: keeping `v.Any()` past `v` needs a
  clone, which an `any` does not have (0039). Every `Value` holds its
  value as an `any` in an arc (two allocations; Go stores small values
  inline). `GroupValue` copies its list where Go shares it. A
  `LogValue` that panics gives Go's error value without the call stack
  (`LogValue panicked\n(no stack)`). `Value.Equal` compares `KindAny`
  values with Go's `==`, boxed pointers by address (a pointer value
  given twice to `AnyValue` after a `//gbc:clone` is two pointers).
  `HandlerOptions.Level` is cloneable (0039): a user `Leveler` must be;
  `*LevelVar` is a `//gbc:shared arc` handle. The text and JSON
  handlers format values when they handle a record (`LogValue`,
  `MarshalJSON` and `MarshalText` run then, and only for enabled
  levels), and every program using slog links encoding/json.
  `regexp` (T4): no `io.RuneReader` methods (`MatchReader`,
  `FindReaderIndex`, `FindReaderSubmatchIndex`), `Copy`,
  `MarshalText`/`UnmarshalText`/`AppendText`. The []byte methods copy
  their argument into a string for each call and return copies where
  Go's results alias the argument (writing through a result does not
  change it); `ReplaceAllFunc`'s callback borrows the match. Matcher
  state is allocated for each search (Go pools it), so many short
  searches are slower than Go's (docs/performance.md). `regexp/syntax`'s
  `Regexp` has no `Rune0`/`Sub0`, `Simplify` always returns a new tree,
  and `Equal` takes two non-nil trees.
  `encoding/json` (M42 T4, T5): a nil pointer passed directly as the
  `any` argument (`json.Marshal(p)` with `p == nil`) panics with a nil
  dereference (Go: `null`; a nil pointer field is `null`); a
  `MarshalJSON`/`MarshalText` with a pointer receiver is also called for
  values Go cannot address (`json.Marshal(t)` of a `T`, a field of a
  struct passed by value), where Go encodes the plain value; a map
  whose key type is a named non-integer, non-string type without
  `MarshalText` is reported only when it has an entry (an empty one
  encodes as `{}`); an `Encoder` does not remember a write error for
  later `Encode` calls; field lists are recomputed on every struct value
  (Go caches them per type). Decoding: the target is the value lent by
  `&x`, so `json.Unmarshal(data, &a)` of an `any` variable decodes into
  the value `a` holds (Go replaces it with a generic value) and a nil `a`
  is refused (`json: Unmarshal(nil)`); an `any` field is replaced also
  when it holds a pointer Go would decode through. A value GBC cannot
  create from zero bytes (a nil box, new slice elements or a new map
  value of a type with a `Drop`) is not created ("GBC cannot create a
  value of this type", the rest decoded); a `ref`/`mut` field is never
  written through (an `UnmarshalTypeError`). Map keys with
  `UnmarshalText` are not supported (an `UnmarshalTypeError`); a
  `Decoder` has no `Token`/`Buffered` and does not remember a read error
  for later calls.
  `encoding/json/v2` (M42 T6): `Marshal`, `MarshalWrite`, `Unmarshal`
  and `UnmarshalRead` only, without `Options`, built on encoding/json:
  of v2's defaults only the unescaped HTML characters and U+2028/U+2029
  are v2's; names match case-insensitively, nil slices and maps are
  written as `null`, `omitempty` is v1's, invalid UTF-8 and duplicate
  names are accepted, maps are written in sorted key order (v2: random)
  and errors have v1's texts. As for Go, a program importing it needs
  `GOEXPERIMENT=jsonv2` (gbc type-checks Go input with Go's packages).
  `encoding/xml` (M42 T7): `Marshal`, `MarshalIndent`, `Unmarshal`,
  `Header`, `Name`, `Attr`, `EscapeText`/`Escape` and the token types;
  no `Encoder`, `Decoder` (`Token`, `Strict`, `AutoClose`, `Entity`,
  `CharsetReader`: the input is read strictly, as UTF-8), `Marshaler`,
  `Unmarshaler` or their attribute forms (`MarshalText`/`UnmarshalText`
  are used). `Unmarshal` writes into the value lent by `&x` with
  encoding/json's rules (an `any` variable or field is skipped, as Go
  does unless it holds a pointer; values GBC cannot create and
  references are refused with an error, which ends decoding: Go's
  xml does not continue after errors). As for json, a nil pointer
  passed directly to `Marshal` panics (Go writes nothing), and an
  embedded struct's `XMLName` field is found at its own path (Go
  looks it up at the inner index in the outer struct). Type
  information is recomputed for every value (Go caches it per type).
  `reflect` (M42, 0038 amendment): a `Value` is read-only. It borrows
  what it reflects (it cannot be stored in a slice or map, nor outlive
  the value, which cannot change while the `Value` is used);
  `Interface()` returns a borrow (assert and clone to own a copy).
  Writes go through `MutValue` (M64, 0057), made by
  `MutValueOf(mut(x))` (Go's `ValueOf(&x)`): it is not Copy (navigation
  consumes it; `Reborrow()` keeps the parent), `Set` takes an owned
  `any`, `SetFrom` clones a `Value` deeply (Go's `Set` shares slices,
  maps and pointers), `New`/`Zero`/`MakeSlice`/`MakeMap` return owned
  `any`s and only create types whose zero value is all zero bytes
  without a `Drop` (otherwise they panic), nothing is written through a
  `ref`/`mut` field (`CanSet` false where Go says true),
  `SetMapIndex(k, nil)` deletes (so a nil interface cannot be stored
  with it), a non-empty interface is not set from an `any`, and
  `MutValueOf(mut(a))` of an `any` variable lends its value (the
  variable itself cannot be replaced). `Take()` (M92, 0075 decision
  1 (B)) moves a place's value out into an owned `any` and leaves the
  zero value (GBC's `take` through reflection): it consumes the
  `MutValue`, so no `Value` derived from a built value is usable after
  it is stored; only settable places of creatable types are taken
  (otherwise it panics), and the pointer view of an `any` variable
  takes its whole value and leaves it nil. Go input: a `reflect.Value` that
  is set is translated to a `MutValue` (0057 decision 9) when it lives
  in variables and parameters and is made by `reflect.ValueOf` of a
  pointer; a function returns one (as `reflect.MutValue[a]`, M92 T3,
  0075 decision 2) only when its result is reached from one parameter
  by navigation (toml's `indirect`/`rvalue`), and the caller's `Value`
  stays borrowed while the result is used (results from two parameters,
  a local, a value built in the function or `Addr` are reported);
  `reflect.Append` only as `Set`'s
  argument (or `x = reflect.Append(x, e)` on a built `x`, appended in
  place); `Set` from another `Value` copies, so it needs `//gbc:clone`
  or `-clone`; other shapes are reported. A constructor's result that is
  navigated, set or stored (M92, 0075) is kept in a hoisted local and
  moved into its target with `Take` when stored: using it after the
  store, storing it twice or into itself is reported (Go shares the
  value), as are setters Go refuses on `MakeMap`/`MakeSlice`/`Zero`
  results, and a constructor assigned to a variable of an outer block
  (except an "in place or new" variable: declared from the target it
  is finally stored into with `Set` and otherwise assigned a
  constructor, it borrows the target or an anchor and the store happens
  only when it holds a new value, M92 T4, 0075 decision 3; passing it
  with its target to a function, as mapstructure's `decodeMap` does, is
  reported, and so is a use after the store);
  `reflect.New(t).Interface()` is the owned `any`, and
  `reflect.Zero(t).Interface() == v.Interface()` becomes `v.Equal`
  (GBC compares no interface values). No `Addr`, `MapKeys` (use
  `MapRange`), `DeepEqual`, `Convert`, `Implements`, methods (`Method`,
  `Call`, `NumMethod`) or type constructors. `reflect.Type` compares with `==` as with `Equal` (M89, struct equality; Go source
  comparing types translates). `reflect.ValueOf(p)` of a pointer
  reflects the pointee (an interface never holds a box, 0005), and
  error values reflect GBC's own error types. Through `rc`, `arc`,
  `cell`, mutexes, atomics and closures reflection sees an opaque value
  (kind `Invalid`, `Chan` or `Func`).
  `text/template` (M42 T8, 0038 A6; M81 T2): `New`, `Must`, `Parse`,
  `ParseFiles`, `ParseGlob`, `ParseFS` (functions and methods), `Clone`,
  `DefinedTemplates`, `Name`, `Delims`, `Option` (`missingkey`),
  `Execute`, `ExecuteTemplate`, `ExecError`, `HTMLEscapeString`,
  `JSEscapeString`, with Go's template language, builtins and error
  texts, except: no `Funcs`, `Lookup`, `Templates`, `AddParseTree`, the
  `New` method or package `parse` (one owned value per set, 0080 d5);
  `DefinedTemplates` lists the templates in the order of their first
  definition (Go: map order); `Clone` copies the parse trees (Go shares
  them); the `call` builtin fails (no reflective
  calls); `slice` works on strings only; `eq` compares basic kinds, nil,
  pointers and structs or arrays that could be map keys; complex
  constants and explicit `printf` argument indexes (`%[1]d`) are
  errors. Methods are callable with no arguments, a shared receiver (or
  a value receiver of a Copy type) and a result `T` or `(T, error)` with
  no borrows: methods with parameters, `mut` receivers, borrowed or
  non-empty interface results, and promoted methods of embedded fields
  are "can't evaluate field". `missingkey=zero` gives the zero value of
  basic element types only (others `<no value>`). Data passed to
  `Execute` as a struct, array, slice or map value directly (not
  through an `any` variable) is taken as a pointer, as the translator
  lends it (`&{...}` from `print`, pointer methods callable, `*T` in
  errors). A `strings.Builder` cannot be the writer: GBC rejects `&sb`
  as an `io.Writer` argument (its `Write` needs a `mut` receiver).
* Encodings, hashes and small text packages (M70, lowered from Go
  1.26.2's source; edits listed in each package comment): the hashes
  of `hash/adler32`, `hash/crc32`, `hash/crc64` and `hash/fnv` lock a
  mutex per call (`Write` takes a shared receiver in GBC), as
  `crypto/sha256`'s do. GBC has no pointer identity: `crc32.MakeTable`
  and `crc64.MakeTable` return a new table on every call (Go returns
  the same `*Table` for IEEE and Castagnoli), the fast slicing-by-8
  tables are chosen by comparing table contents, and `New` copies the
  table into the hash (1 KiB, 2 KiB for crc64); no SSE4.2/CLMUL
  assembly. Their tables are built at program start-up (0055).
  `encoding.BinaryUnmarshaler` and `TextUnmarshaler` take a shared
  receiver (like `io.Writer`): a type with a mutating
  `UnmarshalBinary` does not implement them (`encoding/json` uses its
  own interface). `hash.XOF` and `hash.Cloner` are declared; no
  library hash implements `XOF` yet.
  `container/heap`: `Interface`'s `Push` owns its element and `Push`/
  `Pop` mutate the collection, so an implementation's `Push(x any)`
  owns `x`; Go's priority-queue example, whose `Pop` moves a `*Item`
  out of the slice and whose callers keep `*Item` pointers to update
  them, is not expressible (keep indexes or values instead). `html`'s
  entity maps are two `sync.OnceValue`s built at start-up (2 231
  entries). `unicode/utf16` and `structs` are Go's.
  `container/list` and `container/ring` (M74, 0067) are not Go's
  source: the list owns its nodes in an arena and a `*list.Element` is
  a handle (the list's identity, a slot, a generation), so Go's
  `e.Next()`, `e.Prev()` and `e.Value` go through the list the element
  belongs to, which the translator must find in the function (where
  the element was made, the list methods it is passed to, or the only
  list in reach); a function that only has the element (a helper
  taking a `*list.Element`) is rejected ("cannot tell which list e
  belongs to"). Reading `e.Value` borrows the list: the list cannot
  change while the value (or a `*T` asserted from it) is used, a
  function cannot return `e.Value` as an owned `any`, and `e.Value ==
  nil` is rejected (a borrowed interface is never nil). A removed
  element keeps its value, as in Go, until its slot is reused (oldest
  freed slot first) or the list is `Init`ed or destroyed; then reading
  it, setting it or `v := l.Remove(e)` panics (`list: element used
  after its slot was reused`), where Go still has the value; the value
  of an element of another list panics too (`list: element of another
  list`, a wrong choice of list). Moves, removals and insertions at
  such elements are Go's no-ops and nils. Values of removed elements
  stay in memory until their slot is reused. `Init` returns nothing
  and makes old elements foreign (Go leaves them linked into the reset
  list); `PushBackList`/`PushFrontList` copy only booleans, numbers
  and strings (other values panic) and cannot take the list itself (a
  borrow error). A `ring.Ring` owns its ring and a cursor:
  `Next`/`Prev`/`Move`/`Link` consume it (`r = r.Next()`), so two live
  pointers into one ring (`p := r.Next()` with `r` used later,
  `for p := r.Next(); p != r; ...`) are rejected; walk with `Do`
  (whose callback borrows each value). `Link` joins two distinct rings
  only; `Unlink` of a multiple of the length returns the nil ring (Go:
  `r.Next()`); a nil `*ring.Ring` is `ring.New(0)`.
  `encoding/binary` (T3): byte orders, varints and `Read`, `Write`,
  `Size`, `Encode`, `Decode` and `Append` of fixed-size basic values,
  pointers to them and slices of them are Go's. `Read` and `Decode`
  borrow `data` mutably (Go's `&x` or slice argument), the others
  borrow it; so a Go call that passes a non-pointer value to `Read`
  (an error in Go: "invalid type int32") decodes into the variable in
  GBC. Structs, arrays and slices of them go through Go's reflection
  fallbacks (T9; decoding sets fields through `reflect.MutValue`), with
  two differences: a complex value of a named complex type is not
  fixed-sized (GBC's reflect has no `Complex`/`SetComplex`; the
  unnamed `complex64`/`complex128` work), and `Read`/`Decode` of a
  `*[]T` with a bad `T` names `[]T` in the error (Go: `*[]T`), since
  GBC lends the slice itself. `ReadUvarint` and `ReadVarint` take the new
  `io.ByteReader` (a mutating `ReadByte`; `bufio.Reader`,
  `bytes.Reader` and `strings.Reader` implement it).
  `encoding/base32`, `encoding/ascii85` and `encoding/pem` (T4) are
  Go's without the stream wrappers: `base32.NewEncoder`/`NewDecoder`
  and `ascii85.NewEncoder`/`NewDecoder` are not provided (they return
  interfaces holding the caller's stream; encode or decode the whole
  buffer instead). `base32.Encoding` values are library boxes, as
  `base64`'s. `pem.Decode` returns a copy of the rest of its input (Go
  returns a sub-slice), and `pem.Encode` writes the same bytes as Go's
  but reports an error from any line's write (Go ignores errors while
  flushing the last line).
  `encoding/csv` (T5): `Reader` and `Writer` borrow the caller's reader
  and writer (`csv.NewReader(r)` keeps a borrow of `r`, as `bufio`) and
  buffer them themselves. `ReuseRecord` is accepted but every `Read`
  returns a new slice; a write error is reported once (`Error` or
  `WriteAll`; Go's stays sticky), and a reader error is returned once,
  then the reader is read again (as GBC's `bufio`). The borrowed
  writer is a shared `io.Writer`: a user type whose `Write` mutates its
  receiver (Go's `*T` method that updates fields) is rejected ("method
  Write has receiver mut[T] but io.Writer declares it shared", also
  for `strings.Builder`); `bytes.Buffer`, `os.File` and types with a
  shared `Write` work. The same holds for `text/tabwriter`.
  `text/tabwriter` (T6): `Writer` borrows its output; `Init` is not
  provided (a zero `Writer` has nothing to borrow; use `NewWriter`),
  and output errors are returned by the `Write` or `Flush` that met
  them as in Go (Go panics and recovers internally; GBC returns early
  at the same points, leaving the same state). `text/scanner` (T6):
  the `Scanner` owns its source (`s.Init(strings.NewReader(text))`;
  passing a reader that the caller keeps using is rejected), and there
  is no `Error` callback field (a function field cannot take a borrow
  of the scanner, docs/design/0048-func-type-directives.md): errors are
  always printed to standard error and counted in `ErrorCount`.
  `mime` (T7): the extension tables are loaded on first use under one
  mutex (Go: `sync.Map`s and a `sync.Once`), so concurrent lookups
  serialize; no Windows registry or plan9 tables. `WordDecoder`'s
  `CharsetReader` output is read whole before it is written (Go copies
  it; the result and errors are the same).
  `mime/quotedprintable` (T7): `Reader` and `Writer` borrow the
  caller's reader and writer; the `Reader` buffers the reader itself
  (bufio's 4096-byte `ReadSlice`, `ErrBufferFull` included) and
  returns a read error once (Go's stays sticky; a later `Read` reads
  again).
  `hash/maphash` (T8): Go's purego implementation (wyhash in Go, seeds
  from `crypto/rand`), so hash values differ from Go's runtime hash
  (both are random per process); a `Hash` keeps its state behind a
  mutex. `Comparable`/`WriteComparable` take GBC's comparable types
  (booleans, numbers, strings), hashed through reflect as Go's purego
  code does. `io/ioutil` (T8): Go's wrappers; `ioutil.Discard` is a
  writer of ioutil's own (it behaves as `io.Discard` but is not `==`
  to it). `io.NopCloser` (new with `io.Discard`) owns the reader it
  wraps and does not implement `WriterTo` (GBC's io has none).
  `io.LimitReader` (M94, 0072 decision 7b) returns the
  `*LimitedReader` (Go: an `io.Reader`), which borrows the reader: it
  is used while the reader lives and is not reassigned
  (`io.ReadAll(io.LimitReader(r, n))`); it cannot be stored in an
  `io.Reader` variable or returned as one ("it holds a borrowed
  interface"), and its `R` and `N` fields are not read or set directly.
* Compression and archives (M71, lowered from Go 1.26.2's source;
  edits listed in each package comment; reader and writer shapes in
  0015's amendment of 2026-12-05): the readers and writers keep their
  state behind a mutex (`Read`/`Write` take a shared receiver in GBC)
  and lock it per call. Constructors that Go declares with an
  interface result take ownership of their stream, since a GBC
  interface value cannot hold a borrowed one: `lzw.NewReader`,
  `lzw.NewWriter` (and `Reader.Reset`/`Writer.Reset`), `bzip2.NewReader`,
  `flate.NewReader`/`NewReaderDict` (and `Resetter.Reset`),
  `zlib.NewReader`/`NewReaderDict` (and `Resetter.Reset`). Pass a value
  the reader or writer can own (`bytes.NewReader(b)`,
  `strings.NewReader(s)`, a file or a writer of your own); `&buf` is
  a translate error ("an owned interface value cannot be made from a
  reference"), so a writer's output cannot be read back from a
  `bytes.Buffer` the program keeps (send it on a channel, as
  `stdlib_godiff_lzw_test.go` does). Readers buffer their input
  themselves: a stream that is an `io.ByteReader` (bytes.Reader,
  strings.Reader, bytes.Buffer) is read with one-byte `Read` calls,
  so nothing past the compressed data is consumed, as in Go; other
  streams in 4096-byte blocks, as Go's `bufio.Reader`. A stored error
  returned again by a later `Read`/`Write` (Go returns the same error
  each time) is the same value only for io's and the package's
  sentinels and typed errors; another error (from the underlying
  stream) is returned itself once, then as an error with the same
  message. `lzw` (T1) is Go's otherwise; its writer's output and
  underlying write calls are Go's. `bzip2` (T2) is Go's otherwise.
  `flate` (T3, T4) is a hand port of Go's (`internal/flatecore`)
  with Go's output bytes; `flate.NewWriter(&buf, level)` borrows
  `buf` (`Writer[a]`, as `bufio.Writer`), so `buf` is read after the
  writer's last use. The writer compresses into its own buffer and
  writes it to the underlying writer before each
  `Write`/`Flush`/`Close` returns: Go's bytes, in fewer `Write`
  calls (Go writes in pieces of up to 240 bytes as it goes); a
  `Write` that fails on the underlying writer returns 0 (Go: 0 when
  the failure is inside the compressor's step, as it nearly always
  is). `NewWriter` with an invalid level returns Go's error and a
  `Writer` whose every call returns an error (Go returns nil).
  `gzip` and `zlib` (T5) are Go's source over flatecore:
  `gzip.NewReader`, `gzip.NewWriter`/`NewWriterLevel` and
  `zlib.NewWriter`/`NewWriterLevel`/`NewWriterLevelDict` borrow their
  stream as `flate.Writer` does (`Reader[a]`, `Writer[a]`), with the
  same write pattern; `zlib.NewReader`/`NewReaderDict` (interface
  results) own theirs. `gzip.NewReader` returns the `Reader` with its
  error, and `NewWriterLevel` with an invalid level a `Writer` that
  fails every call (Go returns nil). The `Header` fields of a
  `gzip.Reader` are set by `NewReader` and `Reset` only (as in Go,
  where `Read` does not record later members' headers); a
  `gzip.Writer`'s `Header` is read at its first
  `Write`/`Flush`/`Close`, as in Go. `zlib.NewWriterLevelDict` with an
  empty dictionary writes no dictionary (a GBC view is never nil; Go
  writes the FDICT flag for an empty non-nil dictionary).
  `archive/tar` (T6) is Go's source: `tar.NewReader` and
  `tar.NewWriter` borrow their stream (`Reader[a]`, `Writer[a]`), and
  `Next` returns a new `*Header` the caller owns. Go's bytes, headers
  and errors otherwise, with these differences: `FileInfoHeader` fills
  only what `fs.FileInfo` gives (name, size, mode, modification time,
  or the fields of a `Header` from `Header.FileInfo`); Go also reads
  the owner, group, device numbers and access/change times from a
  Unix `Stat_t`, which GBC's `os` does not provide. `Header.FileInfo`
  holds a copy of the `Header` (GBC's `fs.FileInfo` has no `Sys`). `Writer.AddFS` fails on a symbolic
  link with a `readlink` `PathError` (GBC's `io/fs` has no `ReadLink`;
  Go archives the link). The reader skips unread file data by reading
  it (Go seeks when the stream is an `io.Seeker`; same results).
  `archive/zip` (T7) is Go's source: `zip.NewReader(r, size)` reads
  the central directory and every entry's compressed data into the
  `Reader` when it is called (Go reads entries from `r` when they are
  opened), so the archive is held in memory and `r` is not borrowed
  afterwards; `OpenReader` reads the file whole and its `Close` closes
  nothing (a second `Close` returns an "already closed" error, as Go's).
  Only `Store` and `Deflate` entries: `RegisterCompressor`,
  `RegisterDecompressor` (package and methods) are not provided (an
  unknown method is `ErrAlgorithm`, as Go's without a registration);
  neither are `Reader.Open` (the `fs.FS`), `Writer.AddFS`, or the
  `FileInfo`'s `Info`/`String`. `zip.NewWriter(&buf)` borrows `buf`
  (`Writer[a]`). `Create`, `CreateHeader` and `CreateRaw` return the
  `Writer` itself, whose `Write` writes the current entry: write it
  with `w.Write` (passing it as an `io.Writer`, e.g. to `io.Copy` or
  `fmt.Fprintf`, is a translate error), a write after the next
  `Create` goes to the new entry (Go: "write to closed file"), and on
  an error the `Writer` is returned with it (Go: nil). They copy the
  `FileHeader` (Go fills in the caller's: flags, versions, sizes,
  CRC-32) and do not report a repeated `FileHeader`. Archive bytes
  and errors are Go's otherwise; the underlying writer gets them in
  4096-byte blocks as from Go's `bufio.Writer`, a Deflate entry's
  compressed bytes after each `Write` (Go: as its compressor makes
  them, the same bytes).
* Images (M82, lowered from Go 1.26.2's source; edits in each package
  comment; docs/design/0081-image.md). `image`, `image/color` and
  `image/color/palette` (T1): a sub-image is an owned copy of the
  pixels Go's would share (`SubImage` returns `image.Image[_]`, every
  `At`, `Pix` byte, stride and length equal to Go's) that keeps its
  parent shared-borrowed while it lives: writing the parent before
  the sub-image's last use is a borrow error, storing a sub-image in a
  field, slice, map or global is "cannot convert image.Image[_] to
  image.Image" (decision 1 (A)). The translator ends a local
  sub-image (or the one asserted in `s := m.SubImage(r).(*image.T)`)
  after the last statement of its block that uses it or a value
  derived from it; a sub-image used in a function literal, whose
  address is taken, or whose last use leaves the block keeps the
  borrow to the end of the block. Drawing into a sub-image (an
  assertion to an interface with a `Set` method, such as
  `draw.Image`, or a `Set`/`Pix` write through the asserted
  `*image.T`) is a translate error naming the fix: draw into the
  parent with the rectangle, or `//gbc:clone` on the statement, which
  makes an independent copy (through the GBC-only `image.Owned`) that
  may be stored and written but whose writes do not reach the parent
  (Go's do). An interface declaring `SubImage(image.Rectangle)
  image.Image` (Go's subImager idiom) is a translate error, since GBC's
  image types (whose result borrows) do not implement it: assert to
  the concrete type. `color.Color` and `color.Model` are
  cloneable interfaces (0039): every color and model type must be
  cloneable (no `Drop`), and a color copied where Go shares it
  (`Palette.Convert`, `Paletted.At`, `Uniform.At`, a `Color` moved out
  of a variable that is used again) is a copy, which differs from Go
  only for a color type with pointer identity written through an
  assertion. The predefined models (`RGBAModel`, ..., `CMYKModel`)
  are values of empty struct types instead of `ModelFunc` values;
  models and colors cannot be compared with `==` (GBC compares only
  error interface values). `Paletted.ColorModel` returns a copy of the
  palette and `Uniform.ColorModel` a new `Uniform` of the same color
  (Go returns the palette and the receiver). `color.ModelFunc` (T4)
  accepts only named functions and function literals that capture
  nothing (a static function parameter, below). `NewPaletted` owns its palette;
  passing `palette.Plan9`/`WebSafe` (or a predefined model) where an
  owned value is needed copies it. `NewYCbCr`/`NewNYCbCrA` allocate
  each plane separately (Go slices them from one allocation; no
  program can tell, since Go caps each plane). A use of any library
  function marked `//gbc:unsupported` is now a translate error at the
  call (it was a panic at run time). `image/draw` (T2): `dst` is lent
  mutably and `src`/`mask` shared, so drawing an image onto itself
  (`draw.Draw(m, r, m, sp, op)`) is a borrow error whose advice is to
  draw from a `//gbc:clone` sub-image (Go draws as if from a copy);
  parallel drawing into one image from several goroutines is
  rejected (draw each band into its own image, then `draw.Draw` them
  together). Storing `image.Black`, `White`, `Transparent` or
  `Opaque` (in a slice, a field) needs `//gbc:clone`. Go's copies
  within one pixel slice are loops in GBC's `draw` (no `memmove`).
  The format table and `image/png` (T3): `image.Decode` and
  `DecodeConfig` know the codecs the standard library registers (gif,
  jpeg and png, each as it lands; Go knows what is imported, the same
  set for programs using only the standard library) and always read
  through their own 4 KiB buffer (Go uses the reader itself when it
  has a `Peek` method: GBC's `bufio.Reader` is not an `io.Reader`, its
  `Read` mutates). `image.RegisterFormat` (T4) accepts only named
  functions and function literals that capture nothing for `decode`
  and `decodeConfig` (static function parameters, 0081 "Amends 0013
  and 0048"): a literal capturing a local, a local variable holding a
  function (even one bound to a capture-free literal), a method value,
  a function parameter or a call result is rejected at the call with
  the parameter's name; a named function passed there that is also
  used as a value elsewhere keeps Go's owned reader parameter and does
  not match (`decode` borrows the reader). Static function values
  (`func(static, ...)` in GBC syntax, `//gbc:param f=static` or
  `f=func(...)+static` in Go input) cannot return a borrow, and Go
  code gets them only through such a directive (no inference from a
  function's body). `png.Decode` and `png.Encode`
  borrow the reader, writer and image; a decoded paletted image owns a
  copy of its palette (Go shares one backing array of 256 entries
  between the images of one decode, so reslicing an image's palette up
  to its capacity shows entries GBC's does not have). `png.Encoder`'s
  `EncoderBuffer` pools only scratch buffers and the compressor (Go's
  also keeps the last writer and image); a `BufferPool`'s `Get` and
  `Put` take a shared receiver, like any interface method (guard the
  pool's state with a mutex). A `Paletted` image with an empty,
  non-nil palette encodes as one without a palette (GBC slices have no
  nil). Comparing color models (`m.ColorModel() == color.GrayModel`)
  is rejected in user code (as for colors above); the GBC-only
  `color.SameModel(a, b)` compares predefined models. A type assertion
  moving an image out of an owned `image.Image` (`m.(*image.RGBA)`
  returned or stored) borrows it instead (as for any pointer type),
  so `image.Decode`'s result is used through the interface or an
  assertion that borrows it.
  `image/gif` (T5): every decoded frame owns a copy of the global
  color table (Go's frames without a transparent index share one
  slice), so changing one frame's palette entry in place does not
  change another frame's. `gif.Decode`, `DecodeAll` and `Encode`
  borrow the reader, writer and image; the encoder buffers every
  writer in 4096 bytes (Go writes a writer that has `Flush` and
  `WriteByte` directly, then calls its `Flush`, as GBC also does), so
  a writer that fails sees its writes in other chunks. A reader with
  `ReadByte` is read one byte per `Read` (its `ReadByte` mutates it).
  An empty, non-nil `GIF.Disposal` is the same as nil (Go reports
  mismatched lengths).
  `image/jpeg` (T6): `jpeg.Decode`, `DecodeConfig` and `Encode`
  borrow the reader, writer and image; the encoder buffers every
  writer in 4096 bytes (Go writes a writer that has `Flush` and
  `WriteByte` directly; both then call its `Flush`), so a writer that
  fails sees its writes in other chunks, and an error the writer
  returned is kept as a copy with the same text for later writes.
* `index/suffixarray` (M81 T1, lowered from Go 1.26.2; edits in the
  package comment; 0080 decisions 1-2): `New` copies its data (Go's
  index keeps the caller's slice), so writing `data` after `New`
  changes Go's index and not GBC's (Go's `Bytes` documents that the
  data must not be modified); `Bytes` returns a borrow of the index's
  copy. `FindAllIndex` of a literal expression returns each pair as its
  own slice (Go's pairs are sub-slices of one array, so appending to
  one could overwrite the next). The construction allocates where Go
  reuses parts of its arrays (the character frequencies, the
  recursion's subproblem text and temporary space: up to about the
  input size in `int32`s more, transiently), and `Read` always
  allocates new arrays; results and the written index are Go's.
* `html/template` (M81, lowered from Go 1.26.2; edits in doc.go; 0080
  decisions 5-7): one owned template set per `Template` (0080 5 (B)):
  the `New` method, `Lookup`, `Templates`, `Funcs`, `AddParseTree` and
  the `Tree` field are translate errors naming the alternative (Parse
  every definition into the set; `ExecuteTemplate`; `DefinedTemplates`).
  `Parse`, `ParseFiles`, `ParseGlob`, `ParseFS`, `Delims`, `Option`
  consume the template and return it (nil on an error, as Go's result);
  `Execute`/`ExecuteTemplate` take a shared receiver and escape the
  named template once under the set's write lock, then execute under a
  read lock, so a package-level set is executed from several goroutines.
  A `strings.Builder` cannot be the writer (as in text/template; a
  `bytes.Buffer` or an `*os.File` can). `IsTrue` of a complex value
  reports no truth value (GBC's reflect has no `Complex`). Derived
  templates are added to the set in name order (Go: map order; visible
  only in `DefinedTemplates`, which lists in definition order); a
  template whose escaping failed is unusable as in Go, and a later
  `{{template}}` call of it reports "incomplete or empty template" where
  Go's escaper would panic. GODEBUG `htmlmetacontenturlescape` is not
  read (Go's default). Its escaping functions take the stringified arguments (Go:
  `...any`), formatted one at a time as Go's `stringify`/`evalArgs`/
  `jsValEscaper` do. `Error` has no `Node` field (GBC has no
  `text/template/parse`); the location is kept unexported and `Error()`
  prints Go's text. Two escaping contexts whose errors have equal
  fields compare equal (Go compares the error pointers). A Go pointer
  stored directly in an `any` reflects as its pointee in GBC (0005), so
  the escapers cannot tell `&T{}` from `T{}` there: the executor passes
  such data as the pointee; GBC's `encoding/json` names the
  pointee's type (`main.T`, Go: `*main.T`) in the error of a
  pointer-receiver `MarshalJSON`, which jsValEscaper puts in its comment.
* `expvar` (M81 T5, lowered from Go 1.26.2; edits in the package
  comment; 0080 decisions 3 (a) and 4): `*Int`, `*Float`, `*String` and
  `*Map` are `arc` handles (`//gbc:shared arc`) that the registry and the
  program share. `Var` is cloneable (0039): `Get`, `Map.Get` and `Do`
  hand out a clone of the stored `Var`, another handle for expvar's own
  types and a copy for other user types (Go returns the stored
  pointer, so writing through a user `*T` that `Get` returned changes
  Go's published value and not GBC's). A user type is a `Var` only if
  its `String` does not change its receiver and it is cloneable (a type
  holding a `sync.Mutex` is not: use expvar's types). `Map.Init`
  returns a borrow of the map: `m := new(expvar.Map).Init()` works in a
  function, as a package-level initializer it is rejected (use
  `new(expvar.Map)`, which is already empty, or `NewMap`). `expvar.Func`
  (M81 T6) is a static function value (0081 decision 4 (a)): a named
  function or a function literal that captures nothing; a literal that
  captures a variable, a function variable or a closure is rejected
  where it is converted to `Func`. `runtime.ReadMemStats` (and so the
  `memstats` variable) fills only `Mallocs`, `Frees`, `HeapObjects` and
  `TotalAlloc` from GBC's counting allocator, as the calling goroutine
  sees them (its own allocations and those of goroutines that have
  exited); every other `MemStats` field, the garbage collector's
  included, is zero (GBC has no collector and does not record the
  size of a freed block).
* `//gbc:shared arc` (M80 T3, 0076 decision 8): handles compare with
  `==` by identity only with other handles of the type (0073 decision
  5, M97 T4); the type's methods may change only
  `//gbc:guards`-guarded fields, atomics and channels, and its fields
  stay unexported. The check reads the methods' writes and inferred
  receiver modes; a write through a handle elsewhere is GBC's error.
  Closing does not free: a closed value lives until its last handle
  drops.
* Destination lists (M80 T2, 0076 decision 1 (A)): `...mut[any]` only
  (no `...mut[T]` for other `T`); Go input gets it from a `...any`
  parameter pinned `//gbc:param dest=mut`. The list cannot be built from
  a `[]any` of pointers (a slice cannot hold borrows), and a function
  with a `...mut[any]` parameter cannot return a reference. An `any`
  variable passed as a `mut[any]` argument is lent itself ("lend the
  slot"): only for the unnamed `any` (a named empty interface such as
  `driver.Value`, an `any[a]` or a non-empty interface still lends its
  dynamic value, so `case *driver.Value` does not translate); only a
  type switch's `case *any:` binds it (no `v.(*any)` assertion, no
  `*any` variable, field or result), and its binding cannot be
  reassigned from another `mut[any]`. `reflect.MutValueOf(mut(a))`
  still unwraps the variable to its value (0057). json decodes through
  an `any` holding a pointer to a struct or array as Go does, but
  replaces one holding a pointer to a basic value (`*int`: GBC cannot
  tell it from an `int`).
* `database/sql/driver` (M80 T1) is Go 1.26.2's source, every name,
  with these `GBC (M80)` edits: the driver interface methods that
  change their implementation (`Conn.Prepare`/`Close`/`Begin`,
  `Stmt.Close`/`Exec`/`Query` and the `Context` forms, `Execer`,
  `Queryer`, `ExecerContext`, `QueryerContext`, `ConnPrepareContext`,
  `ConnBeginTx`, `SessionResetter`, `Validator`, `Rows.Next`/`Close`,
  `RowsNextResultSet.NextResultSet`, `Tx.Commit`/`Rollback`) are
  `//gbc:mut`, so implementations may take a mutable receiver and
  callers need mutable access (0076 decision 4); `IsValue` and
  `IsScanValue` borrow their argument; the `buf` of the unexported
  `decimalDecompose.Decompose` is a view. `DefaultParameterConverter`
  calls a `Valuer`'s `Value` directly: Go returns a nil `Value` for a
  nil pointer whose element type implements `Valuer` (found through
  `reflect.TypeFor` and `Type.Implements`, which GBC's reflect does
  not provide), and in GBC a nil `*T` converted to an interface is a
  nil interface, so the same nil `Value` comes from `IsValue(nil)`;
  but a pointer-receiver `Value` that handles a nil receiver is not
  called (Go calls it). Named `[]byte` types are copied into the
  `[]byte` `Value` (Go's `rv.Bytes()` shares the array), and a
  `*time.Time` moved in becomes a copy of the `time.Time` (as Go's).
  A `decimalDecompose` behind a pointer is returned as the pointer
  (Go: the pointee).
* `database/sql` core (M80 T4) is Go 1.26.2's `sql.go`, `convert.go`
  (the argument conversions; `Scan`'s are T5) and `ctxutil.go` (`Stmt`
  and `Tx`: T6, below), with these `GBC (M80)` edits.
  Sharing: `*DB` and `*Conn` are `//gbc:shared arc` handles of their
  state (`dbState`, `connState`); a connection (`driverConn`), a
  registered driver (`sharedDriver`) and a driver statement
  (`driverStmt`) are arc handles too; `driverConn` has no `db` field
  (a cycle), its `inUse` and `dbmuClosed` are atomics and `returnedAt`
  has its own mutex; the connector is behind a read-write lock
  (`cmu`). Destructors: `DB.Close`, `Conn.Close` and `Rows.Close` are
  `//gbc:closer`, so a `DB`, `Conn` or `Rows` the program forgets to
  close is closed when its last handle drops (Go leaks it); a second
  `Close` returns nil without running, as Go's `DB.Close` and
  `Rows.Close` do (Go's `Conn.Close` returns `sql.ErrConnDone`). Goroutines:
  Go's per-DB opener goroutine is replaced by one short-lived goroutine
  per pending open request (0076 decision 3), and goroutines that code
  holding the pool's mutex asks for (an opener, the cleaner) are
  started once it is released (`runPending`); `OpenDB` starts none.
  Lock hand-offs: the select that unlocks in a case is a `ctxDone` test,
  the wait for a connection is `waitConn`, the cleaner reads its
  channel under the lock and waits outside it, `connRequestSet` finds an
  element by the number `Add` gave it. Values: `Driver()` returns a
  handle of the driver (a value of an unexported type calling its
  `Open`), not the driver; the arguments of `Exec` and `Query` move into
  the call and each attempt (a retry after `driver.ErrBadConn`, the
  statement after `driver.ErrSkip`) converts them again from a borrow
  (basic kinds, `[]byte`, `time.Time` and `NamedArg` of those copied
  exactly); an error kept for a second call is returned as a new error
  with the same message, or the same sentinel; a `releaser` value
  replaces Go's `releaseConn` function values and the column checkers
  are constants instead of function values; `nowFunc` is a function. The test
  driver `fakedb` (`stdlib/gosrc/database/sql/internal/fakedb`, not
  embedded) is Go's `fakedb_test.go` adapted: a transaction is a flag
  of the connection (writes are immediate, as Go's), the test hooks are
  counters, stored values are copied.
* `database/sql` Stmt, Tx and contexts (M80 T6): `DB.Prepare`,
  `Conn.PrepareContext`, `Stmt` (`Exec`, `Query`, `QueryRow` and their
  `Context` forms, `Close`), `DB.Begin`/`BeginTx`, `Conn.BeginTx`,
  `Tx` (`Commit`, `Rollback`, `Prepare`, `Stmt`, `Exec`, `Query`,
  `QueryRow`, `Context` forms), and the `awaitDone` goroutines of a
  `Tx` and of a `Rows` with a cancelable context or of a `Tx`, with
  these `GBC (M80)` edits. `*Stmt` and `*Tx` are `//gbc:shared arc`
  handles of `stmtState`/`txState`; `Stmt.Close` is its destructor;
  a `Tx` has none: one neither committed nor rolled back keeps its
  connection until its context is done, as in Go. Go's `closemu` of a
  `Tx` and of a `Stmt` and Go's dependency graph (`addDep`) are counts
  of the operations in progress and open `Rows` (and, for a `Stmt`,
  the statements `Tx.Stmt` made from it): `Commit`/`Rollback` wait for
  the `Tx`'s to drop to zero after closing its `Rows` (as Go), a
  closed `Stmt` closes its driver statements when its count does, and
  `Stmt.Close` returns at once (Go's waits for running calls) and
  returns nil when the close is deferred. Go's cancel functions are
  channels: `Tx`'s `donech` (Go's canceled child context; `Rows` of
  the `Tx` see `context.Canceled`) and each `Rows`' `closech`. A
  statement `Tx.Stmt` makes from a DB `Stmt` shares the parent's
  driver statement handle (Go wraps the driver statement again);
  connections and statements are compared by id (`==` on handles is
  rejected, 0076 decision 8); a connection's open statements and the
  ones to close when it is returned (Go's `onPut` functions) are lists
  of handles, closed before it is put back (Go: after, under the
  pool's lock). `TxOptions` are copied when a `Tx` begins (Go keeps the
  pointer). Context errors and `ErrTxDone` kept for a later call are
  returned as the same sentinels. Not supported: `Conn.Raw` (its
  function would get the driver connection as an owned `any`).
* `database/sql` as a whole (M80 T7; per-part edits above and below):
  destructors: `DB.Close`, `Conn.Close`, `Stmt.Close` and `Rows.Close`
  run when the last handle drops (a `Tx` has none); a second `Close`
  returns nil (Go's `Conn.Close` returns `ErrConnDone`). Drivers:
  driver values are owned interfaces, so Send and Sync (0076 decision
  4): a driver whose connection, statement or rows hold a non-Sync value
  (an `rc`, a borrowed interface) is rejected where Go accepts it; the
  fix is an `arc` handle with a mutex (`//gbc:shared arc`), as
  `fakedb`'s `connState` and the `sqlmem` fixture's `memdb` do.
  `RawBytes`, `*any` and `*[]byte` destinations get copies.
  `Conn.Raw` is not provided.
* `database/sql` Rows and Row (M80 T5): `Rows.Scan`, `Row.Scan`,
  `ColumnTypes`, the Null types, `sql.Null[T]`, `Scanner` and Go's
  `convertAssign`, with these `GBC (M80)` edits. Destinations are a
  `...mut[any]` list of exclusive borrows (0076 decision 1 (A)): `&x`
  arguments only (a `[]any` of pointers spread into `Scan` is
  rejected), never nil, so Go's `errNilPtr` cannot occur. A
  `*RawBytes` destination gets a copy of the column (0076 decision 5),
  so it stays valid after the next `Next`, `Scan` or `Close` and `Scan`
  does not hold the Rows' lock past the call; `Row.Scan` still rejects
  it as Go does. `Scanner.Scan`'s src is borrowed for the call (0076
  decision 4): an implementation that keeps it is rejected (Go: valid
  until the next `Scan`); a method `Scan(src any) error` of a package
  that imports `database/sql` or `database/sql/driver` is read as a
  Scanner's and takes src borrowed. Values stored into `*any` and
  `*[]byte` are copies. Go's reflect fallback is rewritten without
  `AssignableTo`, `ConvertibleTo`, `Convert` and `Type.Bits` (GBC's
  reflect has none): a destination of the column's exact type gets a
  copy, one of the same kind its value, and the numeric and string
  kinds are parsed from the column's text as Go does; a pointer
  destination (`**T`, Go's nullable scan) is set to nil from NULL, but
  scanning a value into one is an "unsupported Scan" error (Go
  allocates the pointee); a cursor column (`driver.Rows` into `*Rows`)
  is not supported. `ColumnType.ScanType` is the zero `reflect.Type`
  when the driver does not report one (Go: the type of an empty
  interface). `Null[T].Value` converts `V` from a borrow and its `Scan`
  zeroes `V` through reflect. `Rows.Next`, `Scan`, `Columns` and
  `ColumnTypes` take the Rows' lock exclusively (0076 decision 3).
* I/O (M13.3, extended by M40 below): only the members listed in
  docs/stdlib-coverage.md; `io` has no `MultiReader`/`MultiWriter`,
  `Pipe` (`os.Pipe` exists), `TeeReader`, `CopyN`/`CopyBuffer`,
  `SectionReader` or `OffsetWriter`, and `bufio` no `NewReadWriter`. Timers
  (M39): runs of one `AfterFunc` timer's closure are serialized (Go may
  overlap them after a `Reset`); destroying a `*Timer`/`*Ticker` stops it
  (Go lets an unreferenced timer be collected, which is the same unless
  a clone of `C` is still received from). os/signal (M40 T6): `Notify` takes a cloned channel handle
  (`signal.Notify(clone(c), ...)`) and `Stop(clone(c))` finds it by
  identity; package-level signals are passed as `clone(os.Interrupt)`;
  only signals 1-64 of type `syscall.Signal`; `Reset` after `Ignore`
  restores the default action (Go keeps ignoring). os/exec and syscall (M40 T5, 0036 decisions 5-6): `cmd.Stdout =
  &buf` works for a `bytes.Buffer` only (`exec.Lend`, 0072 decision 7l;
  `buf` stays borrowed until the `Cmd` is dropped, so it is declared
  before the `Cmd`), not for a `*strings.Builder` or a borrowed
  `io.Writer`; `cmd.Stdout =
  os.Stdout` is not expressible (package-level variables cannot be moved;
  use `Output`, a pipe, or a file); `Wait` does not close the
  `StdoutPipe`/`StdinPipe` ends (the caller owns them); no
  `CommandContext`, `Cancel`, `WaitDelay`, `ExtraFiles`, `SysProcAttr`,
  `Cmd.Environ`, `LookPath`'s `ErrDot`; `syscall` has only signals,
  `Exec`, `Kill`, `Getpid`, `WaitStatus`, `Rusage`, `Timeval` and a few
  errno texts. embed (M40 T3, 0036 decision 3): a `//go:embed` `[]byte` variable is
  read-only (all GBC globals are: mutate a clone); `embed.FS` lookups are
  linear and opening a file copies it; directive errors point at the
  variable, not the directive; standard-library packages cannot embed. path/filepath and io/fs (M40 T2, 0036 decision 2): Linux paths only;
  no `EvalSymlinks`, `Localize`, `IsLocal`, `fs.Sub`; `os.DirFS` (M99
  T5) opens files as a wrapper around the `*os.File` (its `Close` and
  `ReadDir` take a shared receiver, as `fs.File`'s do, behind a lock),
  so asserting the result of its `Open` to `*os.File` fails where Go's
  succeeds; `filepath.WalkFunc` and `fs.WalkDirFunc` are not declared (no
  named function types: spell out the callback type); `fs.ReadDir` needs
  a `ReadDirFS` or a directory that opens as a `ReadDirFile`; when `WalkDir` reports a `ReadDir` error by a second
  call, the callback gets a fresh entry for the directory (the first call
  owned it). Go source (M40 T7, 0016): a named function passed as a
  library callback that borrows its arguments (`WalkDir(root, visit)`)
  runs through an adapter that copies the borrowed arguments on every
  call (a function literal does not); a deferred call keeps its pointer
  arguments borrowed until the function returns unless it calls a
  package-level function with constant or never-reassigned variable
  arguments outside a loop (then it borrows them only at exit). os (M40 T1, 0036 decision 1): `FileInfo` has no `Sys`;
  `File.ReadDir` re-reads the directory on each call (entries returned
  before are skipped by count, so a directory changed between calls can
  repeat or miss entries); `Getwd` does not consult `$PWD`; `RemoveAll`
  is the portable recursive version (Go uses `*at` calls on Linux);
  `io.Copy` does not use `WriterTo`/`ReaderFrom`; temporary names come
  from a time/pid hash, not Go's random source. Since M99 T4:
  `File.ReadFrom`/`WriteTo` are an `io.Copy` loop (no `copy_file_range`/
  `splice`/`sendfile`: the same bytes; when both ends are files and the
  source is closed the error names the source's `read`, where Go's
  splice path reports the destination's `write`); `Readdir`/
  `Readdirnames` share `ReadDir`'s re-reading; `os` errors wrap
  `syscall.Errno` values (`os.Errno` is an alias of it since the
  2026-12-10 maintenance fix), so `errors.Is(err, syscall.EPIPE)` works
  as in Go; a write to a pipe
  whose reader is gone returns `EPIPE` (SIGPIPE is blocked on the
  writing thread for the call, as Go ignores it outside descriptors 1
  and 2). Processes (M99 T13, 0078 decision 15): `StartProcess` uses
  `posix_spawn` and owns its `*ProcAttr` (Go borrows it), so the files
  in `Files` are closed when it returns; the translator gives a file
  the program uses again as `os.DupFile(&*w)`, a duplicate descriptor
  (only for elements of a `Files` literal: a `[]*os.File` built
  elsewhere and stored in `Files` moves its files); `ProcAttr` has no
  `Sys` (`syscall.SysProcAttr` is not provided); processes are
  pid-based, not pidfd-based: Wait blocks in `waitid(WNOWAIT)` and
  reaps under the lock Signal sends under, so a child is never
  signalled after it is reaped, but a `FindProcess` handle of a process
  that is not the caller's child may signal a reused pid (as Go without
  pidfd); `Release` sets `Pid` to -1 only in the handle it is called
  on (its copies report the release through Signal and Wait);
  `SysUsage` returns a new copy each call (Go returns the same
  pointer); `Process.WithHandle` is out of scope by design, as are
  `SyscallConn` of `os.File` and of `net`'s connections and listeners,
  `net.UnixConn.ReadMsgUnix`/`WriteMsgUnix` and `http.CloseNotifier`
  (M99 T15, 0064's member table: each reported at its use with an
  alternative).
  `os.Root` (M99 T14): `Close` marks the root closed (every handle and
  its `FS` then fail with `file already closed`, as in Go) but the
  directory descriptor is closed when the last handle is destroyed, not
  at `Close`; `Root.FS().Open` returns a lock-guarded wrapper of the
  `*File` (as `DirFS`'s), so asserting it to `*os.File` fails.
  context (M39, 0035 decision 6): `Value` returns a borrow
  (`ref[any]`); keys must be basic types or empty structs; `Cause`
  returns a program's cause wrapped (`errors.Is` works, `==` does not);
  a `CancelFunc` cannot be passed where a `*func()` is expected (named
  owning-closure types are not assignable to their underlying type);
  `WithDeadline`/`WithValue` contexts print less than Go's. Time zones (M39, 0035): `*time.Location` is
  spelled `time.Location` (a Copy handle to an interned zone; zones are
  never freed, each name loaded once); `LoadLocation` reads `$ZONEINFO` (a
  directory or, since M84, a zip archive), the system zoneinfo
  directories, and the zone database linked in by `import _
  "time/tzdata"` (M84, 0068 decision 4: Go 1.26.2's zoneinfo.zip, about
  450 KB in the executable); not Go's `$GOROOT/lib/time/zoneinfo.zip`;
  since M91 any package can be imported blank (linked and initialized, 0066 decision 4; dot imports stay rejected); a zone lookup takes a read lock (about
  5x Go's cost for a loaded zone, docs/performance.md); `Parse` of a
  value with an offset or abbreviation that is not the location's adds
  that zone to the table, as `FixedZone` does: the table grows with
  each distinct (abbreviation, offset) pair, so a program parsing
  untrusted times can grow it (Go's fixed zones are collected). fmt calls
  `String`/`Error`/`GoString` methods on values in unexported struct
  fields, where Go's fmt prints their fields (the translator rejects
  printing a `time.Time` there). Wrappers borrow their stream (shared), so
  writers with a `mut` `Write` (`strings.Builder`, `bufio.Writer`)
  cannot be wrapped; `Scanner.Err()` moves the error; a failed
  `bufio.Writer` returns `ErrWriterFailed` after the first error;
  `File.Write` reports 0 bytes on a partial failure; Linux only (errno
  values and `O_*` flags). testing/iotest and testing/fstest (M52 T9):
  the iotest wrappers are borrowing structs (`OneByteReaderT[a]` ...),
  not `io.Reader` values; no `NewReadLogger`/`NewWriteLogger` (no
  package `log`); `ErrReader` returns a copy of a cloneable error, else
  the error itself once and then a new error with its text; `TestReader`
  makes no `Seek`/`ReadAt` checks (`io` has no `Seeker`/`ReaderAt`).
  `MapFile` has no `Sys`; `MapFS` does not follow symbolic links and has
  no `Sub`, `Glob`, `ReadLink` or `Lstat`; opening a file copies its
  data. `TestFS` skips Go's `fs.Sub`, `Glob`, `ReadLink`/`Lstat` and
  `Seek`/`ReadAt` checks.
* Networking (M34, docs/design/0050-networking.md): `net` has TCP only
  (`Listen`, `Dial`, `Accept`, `Conn`, `Listener`, `TCPAddr`, `IP`,
  `SplitHostPort`, `JoinHostPort`, `ParseIP`, `ResolveTCPAddr`; since
  M99 T1 the address values `IPNet`, `IPMask`, `HardwareAddr`,
  `UDPAddr`, `UnixAddr` and `Resolve{UDP,IP,Unix}Addr`; since M99 T2
  `Interfaces`, `InterfaceBy{Index,Name}`, `InterfaceAddrs` and
  `Interface.{Addrs,MulticastAddrs}` over getifaddrs (Linux; no zone
  cache: an IPv6 zone is not resolved to an index); ports are
  numbers or `http`/`https` (no `/etc/services`) and whose `ip:proto`
  protocol must be a number (no `/etc/protocols`)); no UDP or
  Unix sockets (M101), `Dialer`, `ListenConfig`, `DialTimeout` or deadlines
  (`SetDeadline` and its kin are not declared), no DNS resolver (hosts are
  numeric addresses, `localhost` or empty; other names fail with a
  `lookup` error). There is no network poller: a goroutine waiting in
  `Accept`, `Read`, `Write` or `Dial` holds an OS thread (the processor
  is handed over, 0017), so a program is limited to about 10 000 waiting
  connections. `Close` shuts the socket down and the descriptor is
  released when the connection or listener is destroyed (Go releases it
  at `Close`); goroutines still waiting in network calls when `main`
  returns make the exit path skip the leak check. Errors inside an
  `*OpError` are `*os.SyscallError` values wrapping a `syscall.Errno`,
  as Go's (`errors.Is(err, syscall.ECONNREFUSED)` works; GBC's
  `net.SyscallError` was removed, 2026-12-10).
  `net/netip` (M75 T1): Go's package; an `Addr`'s IPv6 zone is interned
  in a package-level table that is never released (Go's `unique` drops
  zones no `Addr` uses), so a program parsing unboundedly many
  distinct zones grows.
  `net/textproto` (M75 T2): `NewReader` and `NewWriter` take
  ownership of the `bufio` value (using it afterwards is "use of moved
  value"; Go shares the pointer); lines are owned copies; `DotReader`
  reads and decodes the whole block when it is called (Go decodes as the
  caller reads), so its reader holds the block in memory;
  `Writer.DotWriter` is not provided (its writer would have to borrow
  the `Writer`); `MIMEHeader.Values` returns a copy.
  `net/textproto.Conn` (M75 T5): it has the `Reader`, `Writer` and
  `Pipeline` methods but not Go's embedded `Reader`/`Writer` fields
  (`c.R`, `c.W`); each read borrows the connection for the call
  through a fresh buffer (the bytes read ahead are kept for the next
  call). `net/smtp` (M75 T5): no TLS (`StartTLS` and
  `TLSConnectionState` are not provided; `SendMail` returns an error
  when the server offers STARTTLS, where Go switches to TLS;
  `ServerInfo.TLS` is false, so `PlainAuth` works only with localhost);
  `Client.Text` is not exported; the writer `Data` returns buffers the
  message and sends it at `Close` (Go writes through); `Client` methods
  hold a lock, so a `Data` writer must be closed before the next call
  as in Go. `net/http/httptest` (M75 T7): no TLS (`NewTLSServer` and
  `StartTLS` panic, `Certificate` is not provided); `Server.Config` is
  shared with the serving goroutine, so it cannot be changed (Go
  allows it before `Start`); `Client` returns a new plain client
  (Go's sends `example.com` to the server); a `ResponseRecorder`'s
  `Code`, `Flushed` and the `Content-Type` its first `Write` sniffs
  reach the fields at the next `Header`, `WriteHeader` or `Result` call
  (`Result` and `Header().Get` see them; reading `rr.Code` or
  `rr.Flushed` right after a `Write` or `Flush` without one of those
  calls shows the earlier value); `Result` returns a new `Response`
  each call; `NewRequest` with `http.NoBody` is recognized by its type
  name. `net/http/httputil` (M75 T8): `ReverseProxy`'s `Rewrite`,
  `Director`, `ModifyResponse` and `ErrorHandler` are lock-guarded
  closures (docs/design/0069-net-extras.md decision 7, amended
  2026-12-06): the calls of one field are serialized by its lock, so a
  slow `Director` serializes all proxying through that proxy; a hook
  that uses its own field is rejected by the translator, and one that
  reaches it another way (a helper calling `p.Director`) deadlocks; a
  copy of a field is rejected except Go's wrap pattern (`orig :=
  p.Director` followed by an assignment of `p.Director` in the same
  function), which moves the old closure out (the field is nil until
  reassigned); a named function assigned to `Director`, `Rewrite`,
  `ModifyResponse` or `ErrorHandler` is rejected where its parameters
  keep Go's owned modes (use a function literal); no `ErrorLog` field.
  Without `ErrorHandler`, errors are logged with `log.Printf` and
  answered 502; a `Rewrite` that sets `Out` to nil is answered as an
  error (Go panics); the response body is read whole before it is written
  (`FlushInterval` is ignored, `BufferPool` unused), protocol upgrades
  are answered 502, there is no connection reuse to the backend and no
  cancellation when the client goes away; `X-Forwarded-Proto` is always
  `http`. `DumpRequestOut` shows what GBC's client sends (no
  `Accept-Encoding: gzip`) and reads the body even when `body` is
  false; `DumpRequest` of a chunked request shows the body unchunked
  and no `Transfer-Encoding` (GBC's `Request` has no
  `TransferEncoding` field). `net/http/cookiejar` (M75 T9): a jar is
  owned by one `http.Client` (its `Jar` field); goroutines share it by
  sharing the client (scoped goroutines, `wg.Go`) — two clients cannot
  hold one jar; a `PublicSuffixList` implementation's `PublicSuffix`
  borrows its argument (`ref[string]` in GBC). `net/http/cgi` (M75
  T11): `Handler` has no `Logger` (errors go to `log.Printf`) and no
  `Stderr` (the child's stderr is the host's); the child's output is
  read whole before its header is parsed (Go streams it), and the
  internal redirect keeps the path as given (Go removes dot segments);
  `Request` reads `CONTENT_LENGTH` bytes of stdin into memory; `Serve`
  writes the response unbuffered and does not add the sniffed
  `Content-Type` to the handler's header map; `HTTPS=on` only makes
  the URL `https` (no TLS state). `net/http/httptrace` (M75 T10): the
  hooks are lock-guarded closures, as `ReverseProxy`'s fields (the
  calls of one hook are serialized; a hook using its own field is
  rejected); GBC's client calls `GetConn`, `ConnectStart`,
  `ConnectDone`, `GotConn`, `WroteHeaders`, `WroteRequest` (both after
  the whole request is written) and `GotFirstResponseByte`, never
  `PutIdleConn`, `DNSStart`/`DNSDone` (no resolver hooks),
  `Got100Continue`, `Got1xxResponse`, `Wait100Continue`,
  `WroteHeaderField` or `TLSHandshakeStart`; there is no
  `TLSHandshakeDone` field (no `crypto/tls`); `GotConnInfo.Conn` is a
  snapshot of the connection's addresses (reading, writing or closing
  it fails), `Reused` and `WasIdle` are always false; an error passed
  to a hook (and, in a composed trace, to the older hook) is a copy
  with the same message (`errors.Is` against the client's error fails);
  `ContextClientTrace` is unsupported (the trace stays in the context;
  GBC code can use `VisitClientTrace`). `net/http/fcgi` (M75 T12):
  `Serve` needs a listener (Go's nil serves standard input) and returns
  only once the connections it accepted are served; a connection's
  records are read by one goroutine and a request's handler runs when
  its stdin stream has ended (Go starts it at the first stdin record
  and streams the body), so the handlers of one connection run one at
  a time and the body is in memory; an abort before then ends the
  request without running the handler (`ErrRequestAborted` and
  `ErrConnClosed` are never returned); the response is sent when the
  handler returns (`Flush` sends nothing early); the `Date` header and
  the 304 header removals are applied to the sent copy, not to the
  handler's header map; `FCGI_GET_VALUES_RESULT` pairs are sorted.
  `mime/multipart` (M75 T4): `NextPart` and `NextRawPart` read the
  whole part when they are called (one part in memory at a time; Go
  streams it); `ReadForm` keeps file parts in memory whatever
  `maxMemory` says (Go writes the ones that do not fit to temporary
  files, so `FileHeader.Open` never returns an `*os.File`); a part
  writer's bytes reach the stream at the next `CreatePart` or `Close`,
  so a stream error is returned there (Go: from the part's `Write`);
  the source is read again after it returned an error (Go wraps it so
  that it is not); GODEBUG `multipartmaxheaders`, `multipartmaxparts`
  and `multipartfiles` are not read.
  `net/mail` (M75 T3): `ReadMessage` reads the whole body after the
  header when it is called (Go's `Body` reads on from the caller's
  reader), so a message is held in memory and a read error after the
  header is returned by `Body.Read` after the bytes before it.
  `net/url` (M34 T2): a nil `*Userinfo` has no methods (Go's return
  empty values: check `u.User != nil` first); no `JoinPath`,
  `ResolveReference`, `URL.Parse`, `URL.JoinPath` or binary marshaling.
  `net/http` (M34 T3/T4): HTTP/1.1 without TLS, HTTP/2, compression,
  `Hijacker` or server timeouts. Request bodies are read whole before the handler
  runs and bodies over 10 MiB are refused with 413; responses are
  buffered and sent when the handler returns (with `Content-Length`;
  Go streams them chunked past 2 KiB). Since M99 T3 (0078 decision 3
  (C)) `HandlerFunc` and `HandleFunc` take a thread-safe owning closure
  `*func(sync, ...)`, which serves requests concurrently; a Go handler
  literal that changes what it captures (a data race in Go once
  requests overlap), or a value whose captures are not known, is
  wrapped by the translator in `http.LockedHandlerFunc` and called
  under its own lock: its requests run one at a time, and one that
  requests its own route from the same server deadlocks (`gbc build
  -explain` lists each as `note[divergence]`). `Server.ConnState`
  (M99 T8) follows the same rule (`http.LockedConnState`); a Go program
  that assigns the hook (or `Addr`, `Handler`) to a `*http.Server` after
  creating it does not translate when the server is shared (an `arc`):
  set the fields in the composite literal. `Shutdown` (M99 T8) waits for
  active requests as Go's does, but when its context expires it also
  closes the remaining connections (Go leaves them open), because
  `Serve` returns only when its connection goroutines have ended (after
  `Shutdown`, once the active requests finish; Go's `Serve` returns at
  once). `RegisterOnShutdown` functions are owning closures moved into
  the server: a second `Shutdown` does not run them again. `Protocols`
  is accepted and HTTP/1 is served whatever it says (no HTTP/2); no
  `ResponseWriter` implements `Pusher`. A Go `func` parameter
  passed on to `HandleFunc` or `http.HandlerFunc` does not translate
  (its modes are Go's; write the handler as a literal or a named
  function). `StripPrefix` and `AllowQuerySemicolons` lend the same
  request with its URL swapped for the changed copy (put back when the
  inner handler returns, not when it panics), and `MaxBytesHandler`
  replaces its body: the inner handler's assignments to other `Request`
  fields are seen by the outer one (Go hands it a shallow copy).
  `TimeoutHandler` runs the inner handler on the request's goroutine
  with a context cancelled at the time limit and answers 503 when the
  handler returns (Go answers at the limit and leaves the handler
  running): a handler that ignores its context delays the 503; its
  writes after the limit fail with `ErrHandlerTimeout`, as Go's.
  `ServeMux.Handler` hands out a route's handler behind a reference
  count; a 405 or 404 handler has an empty pattern. Patterns are Go
  1.22's (M99 T7: methods, hosts, `{name}`, `{name...}`, `{$}`, Go's
  precedence, conflict panics, 405 with `Allow`, path cleaning
  redirects, `Request.Pattern`, `PathValue`/`SetPathValue`), matched
  one route at a time (Go walks a tree indexed by host, method and
  segment: registration and matching cost grow with the number of
  routes); conflict panics say "registered at unknown location" (GBC
  records no caller); `GODEBUG=httpmuxgo121` is not read.  File serving (M99 T6, 0078 decision 5) is Go's `fs.go`
  (`FileServer`, `FileServerFS`, `ServeFile`, `ServeFileFS`,
  `ServeContent`, `Dir`, `FS`, `ParseTime`), but each file is read into
  the buffered response before it is sent (0050 decision 7): a large
  file costs its size in memory for the request's lifetime (the 10 MiB
  limit is for request bodies only), and a multi-range response's
  multipart body is built in memory before its header (Go streams both;
  a read error mid-file ends Go's body early, GBC's too). `ServeContent`
  and `ServeFileFS` borrow their content and file system for the call.
  `GODEBUG=httpservecontentkeepheaders` is not read (error responses
  always drop `Cache-Control`, `Content-Encoding`, `Etag` and
  `Last-Modified`, Go's default), and a directory that cannot be read
  is answered 500 without Go's server log line. When
  `Serve`'s listener fails it closes the server's connections and
  waits for them (Go keeps serving them); `Close` closes them, as Go's
  does. The client opens one connection per request, follows no
  redirects, ignores `Client.Timeout`, sends no `Accept-Encoding` and
  supports only `http` URLs (`https` fails with "unsupported protocol
  scheme"); a nil `*Request` or `*Response` field cannot be used as Go
  allows (`Response.Request`, `Request.TLS`, `Request.Response` are not
  declared). Header maps iterate in insertion order (Go: random).
  `Request.Context` is `context.Background()` unless `WithContext` or
  `Clone` set one: it is never cancelled (a client that goes away is
  not noticed). Since M75 T6 (0050 amendment): `ReadRequest`,
  `ReadResponse` and multipart forms read bodies into memory (an error
  inside a body is returned by its `Read` after the bytes, as Go's);
  `ReadResponse` needs a non-nil request; `WithContext`/`Clone` copy
  the header and URL (Go's `WithContext` shares them) and move the
  body to the copy (the original's reads as empty); `FormFile`'s
  `*FileHeader` is a copy; `ErrNotMultipart`/`ErrMissingBoundary` are
  `errors.New` values (Go: `*ProtocolError`); `CookieJar.SetCookies`
  borrows its cookies (a jar keeps copies); `Flush` does nothing (the
  response is sent when the handler returns; assert `Flusher` with a
  type switch: a comma-ok assertion on the borrowed writer is not
  translated); `MaxBytesReader` does not keep the writer, and the
  idiom `r.Body = http.MaxBytesReader(w, r.Body, n)` needs
  `//gbc:take` above it; a chunked body's trailer is in `Trailer`, not
  the header, but trailers declared in a `Trailer` header are not
  pre-filled; `Transport`'s only fields are `Proxy` (M99 T9; http://
  proxies only: an https or SOCKS proxy is an error, no CONNECT
  tunnels) and its registered protocols, and `Response` has no
  `Request` (`Location` resolves against a copy of the sent request's
  URL). A Proxy function that changes what it captures runs under its
  own lock (`http.LockedProxy`, listed by `-explain`); a named function
  of the program given as `Proxy` does not translate (write a function
  literal calling it). `Transport.Clone` and `RegisterProtocol` borrow
  the transport exclusively (call them before sharing it; Clone shares
  the Proxy closure with the clone). `ProxyFromEnvironment` compares
  non-ASCII host names as written (no IDNA conversion). A file transport
  (`NewFileTransport`) runs the file handler before `RoundTrip`
  returns, with the whole body read. `ProtocolError.Is` is always
  false (`ErrNotSupported` and `errors.ErrUnsupported` are not
  declared). Connection reuse and request cancellation are not
  provided (0069 decision 9): `CloseIdleConnections` and
  `CancelRequest` do nothing.
* Compile time (M26, M51, M54): builds compile C units in parallel and
  cache every unit's object, the program's own included: one unit per
  Go file since M51 T10 (docs/design/0027-build-cache.md, 0041; "C
  package tree" above), so a rebuild recompiles only the changed files'
  units and those whose included headers changed. Each unit still parses
  the runtime and system headers it includes (since M54 no program-wide
  header; docs/performance.md has the cold and warm build times). A cold build
  of a concurrent program takes ~0.7 s with 8 jobs (the scheduler part
  of the runtime is the critical path). Unit builds run up to ~20%
  slower than one-file builds on runtime-heavy code (no inlining across
  units); `-release` builds one file, without the cache, for full speed.
  A single huge function still compiles serially. The borrow
  checker's loan dataflow grows with the number of references live at
  once in one function: a generated 5000-line function checks in 0.07 s
  with short-lived references and 0.26 s with 1250 live to the end.
  Very large statement-heavy functions produce large C files: a
  generated 5000-line function measured in the M26 planning session
  emitted 1.1 MB of C that gcc -O2 compiled in 10 s.

* Packages (M13.1): module dependencies are resolved offline or vendored
  ("Module dependencies", M50, above); user packages are compiled one C
  unit per Go file and cached ("C package tree", M51). Package-level
  variables written after initialization: in Go input integer and bool
  globals become atomics and other globals need a `sync.Mutex` declared
  just before them (docs/gbc_vs_go.md "Package-level variables"); set-once
  globals and replaceable hooks are under "Package-level variables
  written after initialization" (M86, M98) below, function values under
  "Package-level variables holding function values" (M91 T12) below.
  Package-level variables cannot hold interface
  values except at the top level (initialized from a concrete value,
  `errors.New`/`fmt.Errorf` or another sentinel error), and cannot use comma-ok initializers;
  diagnostics qualify names by package name only (two packages named
  `util` print alike); globals are not destroyed when other goroutines are
  alive at exit (exit waits up to ~100 ms for running ones when a global
  has a destructor).

* Lifetimes (M10): one loan set per local, except one per lifetime
  parameter of a borrowing struct with several (M55, 0049), so the fields
  of a struct with one lifetime and the results of one call are not
  distinguished; a method whose receiver names one lifetime twice
  (`mut[S[a, a]]`) cannot satisfy an interface method or be a method
  value, and a closure cannot call it on a captured variable; a borrowing
  struct may not hold a reference to another borrowing value, nor `func`
  fields or arrays of references; references cannot be stored in slices,
  maps, boxes (except `*S[a]`, a box of a non-generic borrowing struct,
  M68; one loan set per box, not per lifetime position) or owned
  interfaces (except `I[a]`, an interface value carrying a lifetime, made
  from a box of a borrowing struct, M68: its destruction always uses its
  loans, since its dynamic type may have a `Drop`, so they last to the
  end of its scope; it never converts to a lifetime-free interface, so
  functions taking `I` or `any` do not accept it, only `ref[I]`); no
  outlives constraints (`b: a`);
  function types, closures and interface methods always elide lifetimes
  (results borrow from all reference arguments, a closure cannot store
  one captured variable's data into another); methods whose parameters
  name lifetimes cannot be method values or implement interface methods;
  returning a reference obtained through an exclusive field (a lending
  iterator) needs an elided result. Unannotated results still borrow
  from all reference arguments.
* Panics (M11): runtime errors are plain
  `error` values (no `runtime.Error`); `panic` accepts strings, numbers,
  booleans and interfaces only; a panic escaping a `Drop` method always
  aborts; stack overflow is not a panic (see "Stack overflow" below); no stack traces. The borrow
  checker treats every call as a possible panic point (a deferred literal
  cannot use a value moved into any later call, even one that never
  panics) — the no-panic analysis is used only by codegen.
* Package-level variables written after initialization (M86, 0055):
  in Go input only one-time initialization the translator can prove is
  accepted (a package-level `sync.Once`/`OnceFunc`/`OnceValue`/
  `OnceValues` whose function has no effects, an `init` whose goroutines
  do not use the variables it initializes (M90), `flag.XxxVar(&v)`), besides
  the atomics and mutex-guarded globals of "Packages (M13.1)" above. A
  package-level `Once` and its getters are rewritten into initializers
  (0055): its function runs during package initialization, before
  `main`, so a panic in it happens at start-up, and a package-level
  initializer that reaches its getter only through an interface or a
  function value may see the variable before its initializer ran. Not
  accepted: writes in `main` before its first `go` statement (queued as
  M105, plans/queued/M105-cli-program-state.md, not yet planned); a once function
  with effects (it assigns function values, reads CPU features or calls
  functions writing other variables: `hash/crc32`); returning a pointer
  into a once-initialized table (`hash/crc64`'s `MakeTable`).
  Replaceable hooks (M98, 0074 decision 4): an unexported variable of a
  package other than `main` that functions of its package write after
  initialization (samber/lo's `xtime.clock`, google/uuid's `rander`)
  gets a lock of its own (`mutex[T]`, never `rwmutex[T]`: readers are
  exclusive too) held for each statement that uses it. So calls through
  it from several goroutines run one after the other (Go runs them at
  once, and races), and a hook that waits for another goroutine using
  the same variable deadlocks where Go runs (class 2, `gbc build
  -explain`); a call in such a statement that may reach the variable
  again is rejected. Its value cannot leave the statement (`return
  clock` of a non-Copy value, `&v`, a borrow kept past the statement
  are rejected). Not hooks: exported variables, package `main`'s
  variables (M105), variables also written in `init`. A function-typed
  hook (`var timeNow = time.Now`) can hold only named functions and
  function literals that capture nothing, and can only be assigned,
  called or compared with nil: a closure with captures stored in it
  (uuid's tests: `timeNow = func() time.Time { monTime = ... }`), a
  copy out of it (`f := timeNow`) or a function parameter stored in it
  are rejected (a follow-up for closures with captures; the human's
  2026-12-06 rule).
* `sync.Once` (M94 T1, 0072 decision 1): a local `Once`, and a `Once`
  field whose `Do` functions write no field, run as in Go (GBC's
  `sync.Once`, `once[struct{}]`). The fields a `Once` field's `Do`
  functions write move into a `once[G]` cell: they are written only in
  the function passed to `Do` (a literal or a method value on the same
  variable, `r.once.Do(r.build)`) or in the composite literal that
  builds the value, and read after a `Do` on the same variable (a
  statement before the read in an enclosing block, an `if`/`switch`/`for`
  initializer, or a call of a method whose body starts with the `Do`).
  A field no composite literal sets may also be read elsewhere (M94 T2,
  decision 1c: errgroup's `g.err` after `g.wg.Wait()`): it reads its
  zero value until `Do` finishes (`Peek`); a racy Go read during `Do`
  sees the zero value or the whole group here (class 2). Such a read
  must be used in its statement: returning, binding, storing or
  passing it to a `go` or `defer` call as anything but a boolean,
  number or string, or taking its address, is rejected, except a
  method's interface result every return of which is such a field of
  its receiver (M94 T23, decision 1e: errgroup's `return g.err`), which
  returns `ref[error]`, a borrow of the receiver: its callers keep it
  only in a variable declared with `:=` and assigned only such results,
  cannot return it as an owned `error`, and cannot use the group
  mutably while they hold it. A read in a function the `Do` function
  calls through another variable or from a function that is not a
  method of the struct (Go reads what `Do` wrote so far; GBC would read
  zero), and a read of a field the literal sets, are rejected. Methods
  on the receiver that a `Do` function calls (sumdb's `mergeLatest`,
  M94 T24) get the group as a shared parameter: they cannot write it,
  and may be called only from the `Do` function, from each other or
  after a dominating `Do`; a method reached only through an interface
  (sumdb's `tileReader.Height`) cannot get it. A write outside `Do`
  is accepted only through an exclusive borrow of the owner in a
  declared function (M94 T22, decision 1d: sumdb's `SetTileHeight`;
  the field is then never read through `Peek`). Also rejected: any
  other write (through a shared borrow, from a goroutine or a function
  literal, in a function the `Do` function calls; a constructor writing
  the field after the literal), a goroutine started in a `Do` function, `Do` called again
  from its own function (Go deadlocks), a `Do` on a receiver that is
  not a variable. Calling a func field inside `Do`
  counts as writing it (it joins the group: errgroup's `cancel`, which
  `WithContext`'s literal sets, so `Wait`'s call of it is rejected).
  Local `sync.OnceFunc`,
  `OnceValue` and `OnceValues` are not supported (Go re-panics with the
  first panic's value on every call; package-level ones: 0055). In GBC
  syntax, `Get` before `Do` finished panics, `Peek` from `Do`'s own
  function before it returned panics, and `Do` called again from its
  own function panics instead of deadlocking; `Peek` needs a value type
  with a zero value and no lock, once, cell, atomic or WaitGroup held by
  value.
* Registries (M90, 0059, `//gbc:registry`): a package-level map or slice
  filled by its importers' `init` functions is accepted when every
  registration runs during package initialization and every read after
  `main` starts, proved by a whole-program call graph that
  over-approximates (an interface call reaches every method of that
  name; a call of a function value, every function used as a value and
  every function literal; package `reflect`, every method): a program
  that only reads the registry from a function also reachable that way
  from initialization is rejected although it is correct. Registration
  statements are only `r[k] = v` and `r = append(r, ...)` (with
  `len(r)` and `_, ok := r[k]`) in package-level functions of the
  registry's package; methods, generic functions and function literals
  cannot register. Inferred in Go input only for unexported variables
  declared alone (`//gbc:registry` pins others); registries of function
  values (`crypto.RegisterHash`'s `func() hash.Hash`) are still
  rejected (a registry is written after its initializer, and a
  function-typed global must be a read-only function pointer, M91 T12),
  and
  `image.RegisterFormat`'s `atomic.Value` form is not a registry. A
  library checked alone (`gbc check` without `main`) gets only the
  statement rule.
* Goroutines started during package initialization (M90, 0059): they
  are held and start when `main` starts (Go starts them at once), so
  initialization is single-threaded. An initializer or `init` that
  waits for one (a channel, `WaitGroup.Wait`, a lock) stops with
  `fatal error: all goroutines are asleep - deadlock!` and a line naming
  the rule (exit status 2), where Go runs; a wait the deadlock detector
  cannot see (polling with `time.Sleep`, a network read) hangs.
* `sync.Map` (M94 T7, 0072 decision 5 (B)): values are held in
  thread-safe shared handles; `Load`, `LoadOrStore`, `LoadAndDelete` and
  `Swap` hand out a handle, so a value outlives its deletion while a
  loader holds it. A loaded value is shared: it is read through a shared
  borrow (type assertions borrow it; plain values are copied out), and
  changed only through a mutex or atomics inside it (a write through a
  loaded `*T` without one is rejected); it cannot be returned or stored
  as an owned value (a loaded `*T` returned from a function is
  rejected). A variable holding a loaded
  value is assigned only such loads, each a statement of its own or an
  `if` initializer whose `else` does not use it. A value that is not
  thread-safe (an `rc` handle) cannot be stored. Keys compare with Go's
  `==` for basic types, empty structs, and structs and arrays of
  comparable fields; pointer, channel and interface-typed key fields
  have no `==` in GBC and panic as unhashable keys (Go compares them).
  `Range` calls its function on a snapshot taken under the lock (Go's
  `Range` need not be a snapshot either). One mutex guards the whole
  map (Go's is lock-free for reads): see docs/performance.md. In GBC
  syntax, a load of a missing key returns a handle to a nil `any`.
* Synchronization (M12.1): no `TryLock`, `sync.Cond`, `sync.Pool`
  (Go input: "sync.Pool is not supported"), atomic pointers; `sync.Once`
  and `sync.Map` have the limits of their entries above (M94), a
  package-level `Once` those of "Package-level variables written after
  initialization" (M86, 0055); guard types cannot be written (no guard
  parameters); `rwmutex` and contended `mutex` paths park on a per-mutex
  wait-queue lock with the user-space scheduler (M25), on the global
  lock with `-sched=threads`; `wg.Go` captures must be Send and Sync even when only
  exclusively borrowed (conservative).
* Shared ownership (M12.2): no `weak` for `arc`; pointer identity only
  between two `rc`/`arc` handles of one type (0073 decision 5, M97 T4:
  not with a borrowed reference such as a method's receiver, not
  between `weak` handles before their upgrade, never between owned
  boxes); no unwrapping a unique handle; values that are not Send
  (`rc`, `weak`) cannot be captured by owning closures or stored in
  interface values, nor can values that are not Sync (`cell`); a
  borrowed interface (`ref[I]`, `mut[I]`; in Go input, an interface
  parameter that is only read) is never Send or Sync, even when made from
  a thread-safe value, so a `wg.Go` goroutine cannot use it (capture the
  value itself, an owned interface or an `arc`, or use the thread-safe
  `ref[I, sync]` of M58, lent only from a Sync value, an owned interface
  or another `ref[J, sync]`; in Go input inferred for an interface
  parameter a `wg.Go` literal captures, or `//gbc:param w=sync`; not on
  interface methods' parameters, and not with a named lifetime; 0051,
  0048 decision 5); destroying very long handle chains can overflow the
  C stack (as for boxes); strong cycles leak (reported by the leak
  checker, never collected).
* Scheduler (M15): x86-64 Linux only (other targets use OS threads);
  cooperative — a goroutine that never blocks, sleeps or calls
  `runtime.Gosched` keeps its worker; before Linux 6.13 at most ~32 000
  live goroutines with the default `vm.max_map_count` (two mappings per
  stack; past it the program stops with `fatal error: runtime: too many
  live goroutines for vm.max_map_count (65530; each goroutine stack
  takes two memory mappings before Linux 6.13): raise it (sysctl -w
  vm.max_map_count=262144) or use Linux 6.13 or later`, exit status 2,
  M62 T1; on 6.13+ M33's guard regions lift it: 200 000 ran in a KVM
  guest on Linux 6.15); fixed
  stacks (256 KiB default, `-stack`; overflow: see "Stack overflow"
  below); per-worker run queues with work stealing since M25 and a lock
  per channel since M30, but no lock-free channel fast path (many
  goroutines on one hot channel contend on its lock; `fanin`, many
  senders on one channel, takes 0.195 s vs Go's 0.403 s on 8 workers,
  docs/performance.md 2026-12-11, and 0.094 s vs 0.095 s on 1 worker,
  `GBC_MAXPROCS=1` and `GOMAXPROCS=1`, median of 5, 2026-12-11 at
  62e89aeb); an exiting
  goroutine costs more than in Go (`goexit` 4.2x Go on Linux 6.8 with
  `mprotect` guards, 2.7x in the Linux 6.15 guest; M66 accepted this
  floor, docs/performance.md); before Linux 6.13 each new goroutine stack costs an `mprotect` for its guard
  page (stacks are mapped in 8 MiB chunks since M31; `daisy`, 20 000
  live goroutines, 0.20 s vs Go 0.10 s); on 6.13+ the runtime uses
  `MADV_GUARD_INSTALL` guard regions instead (M33), measured only in a
  KVM guest (Linux 6.15.11 on the 6.8 reference machine; no 6.13+
  machine without virtualisation yet): `daisy` 27–32% faster than with
  `mprotect`; since M66 T3 a new chunk's guards are installed with one
  vectored `process_madvise` per 16 stacks and each stack's top page is
  prefaulted in the same way, and `daisy` runs at 0.89x Go there
  (2 vCPUs, 2026-12-10; the M33 measurement of ~9% slower than Go was on
  8 vCPUs before M66); goroutine stacks are never unmapped while
  the program runs (M66, 0085): after a burst of goroutines ends the
  program keeps its peak stack address space (`MAP_NORESERVE`, resident
  memory released with `MADV_DONTNEED`), so under strict overcommit
  (`vm.overcommit_memory=2`) its commit charge stays at the peak, and on
  the `mprotect` path its mapping count stays at the peak too; one
  worker spins at a time;
  stdout writes through stdio are not system-call
  handoffs; `runtime.GOMAXPROCS` only queries: `GOMAXPROCS(0)` returns the
  worker count, and any other argument panics at run time ("GBC cannot
  change the number of worker threads at run time; set GBC_MAXPROCS";
  Go sets the count for `n > 0` and ignores `n < 0`).
* Concurrency (M12): with `-sched=threads` channels share one lock;
  GBC's `sync.WaitGroup` has only `Go`/`Wait` and must be a local. In
  Go input a local WaitGroup's `wg.Add(n)` followed by goroutines that
  call `wg.Done()` is rewritten to `wg.Go` when the `Add` counts exactly
  the goroutines that follow (docs/design/0016-translator.md
  "WaitGroups"; other `Add`/`Done` uses of a local are rejected); a
  WaitGroup in a struct, behind a handle or at package level is a
  `sync.CountingWaitGroup` (M63: `Add`/`Done`/`Wait`, no `Go`, its
  goroutines cannot borrow, Go's misuse panics are not detected); channels are
  shared only through explicit `clone` (or `ref[chan T]`); a goroutine
  that neither blocks nor exits keeps a `-leakcheck` build from finishing;
  the leak check is skipped when goroutines are still blocked at exit.
* `for i, v := range s` holds a shared borrow of `s` for the whole loop.
* Slice/array elements are treated as one place for overlap (borrowing
  `&s[0]` blocks writes to `s[1]`).
* Destroying very long box chains (e.g. a 10⁶-node linked list) recurses in
  the generated destructor and can overflow the C stack.
* Float `%v` formatting follows Go's shortest-representation rules via
  C's `%e`/`%f` (for `float32` too, read back with `strtof`, M88);
  `%g` with explicit precision uses C semantics. `print`/`println` print
  `float32` and `complex64` values in Go's pre-1.25 format, like
  `float64` (`+1.000000e-001`).
* `fmt`: `%p` of a function value (other operands: M41 T11) and
  argument indexes (`%[1]d`) are not supported; `%b`, `%x` and `%X` of
  floats and complex numbers, with their precisions and flags, print as
  Go's (strconv's `b` and `x` formats; before the 2026-12-11 maintenance
  fix they printed as `%g`), and so does `strconv.FormatFloat` with `x`
  and `X` (it panicked); a verb that does not fit its
  operand (`%d` of a string) formats the operand anyway instead of
  printing Go's `%!d(string=…)`, and an unknown verb (`%z`) prints
  `%!z(T=value)` once for a composite where Go applies it to each
  element. Printing a box prints `&value`: Go prints that only for a
  top-level pointer to a struct, array, slice or map (`&{1 2}`), and an
  address for a pointer to anything else (GBC: `&0`) or nested in a
  value (GBC: `{&{3 4}}`); `%#v` likewise prints nested boxes as
  `&main.P{…}` and boxes of basic values as `&5`.
* `fmt` function values (`p := fmt.Println`, 0014): `%w` through the
  `fmt.Errorf` value wraps nothing; the `Fprint*` values take a shared
  borrow of the writer (`&*f`), and their writer type is shown as
  `__gbc_writer`; package-level variables cannot hold them. The
  translator inlines Go aliases of them (`var p = fmt.Println`) but does
  not translate a Go `fmt` value passed as an argument (`run(fmt.Printf)`
  with a `func(string, ...any)` parameter).
* Diagnostics for conflicts inside a single statement point at the statement
  start rather than the specific operand.
* Views borrow the whole source slice: two `mutview`s of disjoint halves
  must come from `split`, and `copy(s, s[1:])` is rejected.
* Shared-callable closures are inferred (0032, M37): only a local bound
  once to a borrowing function literal whose captures are all shared can
  be called from several closures or goroutines; there is no type for
  shared-callable `func` values other than the thread-safe `func(sync, ...)` (M58, 0048; Go input infers it for a parameter a `wg.Go` literal captures), so another plain `func` parameter stays
  exclusive. Recursive closures (`var f func(...); f = func(...) {...
  f(...)}`) must be assigned once; self-calls cannot return references,
  be deferred or spawned, and `f` cannot be used as a value inside its
  own body.
* Owning closures capture by move/copy, unlike Go's shared variables. Owning method values (`&x.M`, inferred in Go input where the method value escapes, M57) likewise own their receiver (moved or copied; a Copy receiver bound by a pointer method is rejected when Go's sharing would show); method expressions (`T.M`) are unsupported.
* A closure (Go input) may move a captured variable out only in a
  statement that assigns the variable again and uses it once (`err =
  &E{Err: err}` in a deferred closure, M94 T21): the move is
  `take(err)`. If the right side panics after the take, the variable
  holds its zero value where Go keeps the old one. Other moves out of a
  captured variable (`last = err`, a field `x.err = wrap(x.err)`, two
  uses) keep "cannot move captured variable ... out of a borrowing
  closure".
* Stack overflow (unbounded recursion, a frame too large for the
  stack): Go stops with `fatal error: stack overflow` ("goroutine stack
  exceeds ... limit"), exit status 2. In GBC a goroutine started with
  `go` under the default user-space scheduler overflows into its guard
  and stops with `fatal error: goroutine stack overflow (stack size 256
  KiB; build with -stack or set GBC_STACK)`, exit status 2 (fixed
  256 KiB stacks; Go's grow to 1 GB). The main goroutine, and every
  goroutine under `-sched=threads`, runs on a C stack and dies of
  SIGSEGV with no message (`gbc run` exits with status 255), and output
  still buffered for a stdout that is a pipe or file is lost (checked
  2026-12-11 at 62e89aeb). No
  plan covers the main-goroutine case yet (M62 changes only goroutine
  stacks and keeps their overflow report).
* Equality (M89, 0063 decision 6): `==`/`!=` on arrays and structs
  only when every element and field is a boolean, number, string, or
  such an array or struct, without `Drop`; structs holding pointers,
  interfaces, slices, maps or closures do not compare (Go compares
  pointers and interface values by identity; the error names the
  field). Blank (`_`) fields take part in the comparison (Go skips
  them). A comma-ok assertion on a borrowed interface (M89, 0063
  decision 3) binds a borrow of the dynamic value: changing the result
  (`n++`) is rejected where Go changes a copy.
* Interfaces: any value boxes implicitly and the interface records that
  it holds a `T`, not a `*T` (M61, 0043), except a type parameter's value
  and a value that holds borrowed references; only
  `error` values compare (M13.2; since the 2026-12-10 maintenance fix
  as Go's `==`: values of one dynamic type Go stores as a value —
  `syscall.Errno`, named strings and numbers, error structs of numbers,
  strings and booleans — compare by value, Go's pointers by identity;
  an error struct or array with other fields, stored as a value,
  still compares by identity); no consuming assertions
  (moving the dynamic value out) in GBC syntax other than
  `take(*mut(x).(T))` (the translator writes it for `f().(T)` assigned
  or returned, 0072 decision 7j; other uses of an asserted call result
  borrow it); comma-ok assertions are shared-only and need a
  zeroable target; nested
  values inside interfaces print as `&{...}` where Go prints addresses
  (see `fmt` above).
* Maps: the borrow checker treats a whole map as one place (two entry
  borrows conflict, even with `ref`s to different keys while one is `mut`);
  no interface keys; no moving a value out of a map; no `delete` during
  `range`; `m[k][i] = x` on a missing key panics with GBC's "mutable borrow
  of missing map key" where Go reports an index error; the in-place
  `m[k] = append(m[k], ...)` form is not recognized for call-expression
  keys; no hash seed (no hash-flooding protection); the `maps` benchmark's
  peak RSS is ~1.8× Go's (dense entry array plus index table, doubled on
  growth). Package maps (M95, 0071): `maps.Clone`, `maps.Copy` and
  `maps.Insert(m, maps.All(x))` clone the values, where Go's copies are
  shallow: a write through a pointer, slice or map value of one map is
  not seen through the other (class 2; `gbc build -explain` lists those
  calls); their values must be cloneable (no mutexes, files or types
  with a destructor; borrowing structs neither, 0071 unresolved);
  `maps.Copy(m, m)` is rejected (Go: a no-op); a `DeleteFunc` or
  `EqualFunc` callback cannot use the map it is called on.
* Package-level variables holding function values (M91 T12, 0013
  amendment): accepted only when every function value the initializer
  stores is a named function or a capture-free function literal and the
  variable is never written (`var DefaultHash Hash = Hash1`, a map of
  named functions, `var exit = os.Exit`), or one `init` fills it with
  them (semver's `constraintOps`; 0055). An init that calls a function
  taking or returning function values (`sort.Slice` with a capturing
  literal, a helper building the map) keeps the variable rejected,
  even when the values it stores would be plain functions. A closure returned by a call
  (`var next = counter()`) is rejected; a hook replaced after
  initialization by its package's functions is a function hook (M98,
  above: named functions and capture-free literals only); and
  so are registries of function values written by registration
  functions (`crypto.RegisterHash`); extending M90's `//gbc:registry`
  (init-only registration) to function values has no plan yet.
