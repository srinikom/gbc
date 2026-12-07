# 0070 — `math/big`: arguments aliasing the receiver, receiver-returning methods

Status: accepted (delegated by the human, 2026-12-06; decision 1's
soundness rule decided by the human, 2026-12-06). Plan: M73-math-big.
Builds on 0001 (ownership), 0003 (slice views), 0016 and 0040
(translator, Go source mode), 0025 (result lifetimes), 0044 (consuming
receivers), 0066 decision 1 (re-slicing an owned plain slice up to its
capacity).

## Motivation

`math/big` is the most requested missing package of the corpus and a
prerequisite of public-key crypto (M76). Its API is built on two Go
habits that GBC's ownership rules do not express directly:

1. **The receiver may be an argument.** `z.Add(z, x)`, `z.Mul(z, z)`,
   `t.Mul(&t, &t)`; inside the package, `z = z.add(z, y)` on the `nat`
   (`[]Word`) layer. GBC lends the receiver `mut` and the argument `ref`
   (or `view`): one value borrowed mutably and shared at once, which the
   borrow checker rejects.
2. **Methods return their receiver.** `func (z *Int) Add(x, y *Int)
   *Int { ...; return z }`, so that `x := new(big.Int).SetInt64(5)` and
   `return new(big.Int).Mul(a, b)` build a value in one expression. In
   GBC the result borrows the receiver (`//gbc:result borrows(z)`), and
   the receiver here is a temporary box: "temporary value dropped while
   borrowed".

The `nat` layer also reuses the receiver's storage (`z = z.make(n)`,
`z = z.add(x, y)`), which is 0044's consuming receiver applied to a
named slice type, and uses a word stack (`stack`) whose sub-slices are
handed out as `nat`s.

## Decisions

### 1. An argument that is the receiver is copied (the human, 2026-12-06)

When an argument of a method call is the call's receiver, the translator
copies that argument before the call, so the call holds one `mut` (or
owned, consumed) receiver and only distinct `ref`/`view` arguments:

```go
z.Add(z, x)            // -> gbcAlias1 := clone(*z); z.Add(&gbcAlias1, &*x)
z.abs = z.abs.add(z.abs, y.abs) // -> gbcAlias1 := clone(z.abs); ... add(gbcAlias1[:], ...)
t.Mul(&t, &t)          // -> one copy, passed twice
```

The borrow rule is unchanged: GBC syntax gets no special case and
writes the copy itself (`t := clone(*z); z.Add(&t, x)`).

* **What is detected.** An argument whose expression, after removing
  parentheses, `&` and `*`, is the same *place path* as the receiver's
  (after removing the same): the same local variable or parameter
  (the receiver included), or the same chain of field selections from
  one (`z.abs`, `z.a.abs`, `x.mant`). A path is a variable followed by
  zero or more field selectors through structs or pointers to structs;
  nothing else is a path. An argument whose path *extends* the
  receiver's (`z.Foo(z.abs)` where `z.abs` is lent while `z` is `mut`)
  or that the receiver's path extends (`z.a.Set(z)`) overlaps it and is
  copied the same way. A receiver that is the result of a
  receiver-returning call (decision 2: `t.Mul(&t, &t).Mod(&t, p)`) has
  the path of that call's receiver.
* **What is not detected, and stays a borrow error.** Paths through an
  index (`a[i].Add(a[j], x)`, `a[i].Add(a[i], x)`), a map, a call, a
  dereference of anything but a path, a package-level variable, or two
  different variables. The translator does nothing for them; GBC's
  borrow checker sees a `mut` and a `ref` of places it cannot prove
  distinct and rejects the call ("cannot borrow a as shared because it
  is also borrowed as mutable"), which the translator reports. Aliasing
  the checker cannot see does not exist: two GBC references to one value,
  one of them `mut`, are never live at once, so a Go program whose
  receiver and argument alias through such a route is rejected, never
  silently accepted.
* **Where the copy goes.** Into a fresh local (`gbcAliasN :=
  clone(...)`) declared just before the statement holding the call. The
  copy is taken where Go would read the argument only when nothing in
  the statement runs before the call that could change the receiver, so
  the translator accepts the copy only when the call is in an
  expression statement, an assignment or definition (`=`, `:=`, op-`=`),
  a `var` declaration, a `return`, or the init statement or condition of
  an `if` that is not an `else if`, or the tag of a `switch`; and every
  other call evaluated before it in that statement (to its left, in its
  receiver chain, or in its arguments) is a call of a package-level
  function or method whose receiver and arguments mention no variable
  other than constants and variables of basic types (`big.NewInt(3)`,
  `big.NewInt(i)` with `i` an `int` (amendment of 2026-12-06: a
  number, string or bool gives the call no way to reach the receiver);
  `p.pow5(uint64(-exp5))` is not such a call: `p` is a pointer). Otherwise: "cannot translate: z is
  both the receiver and an argument of Add; GBC copies the argument
  before the statement, which is only exact when the call is the
  statement's first effect (move the call into its own statement)".
  `for` conditions and post statements, `else if` conditions, `case`
  expressions, `select` and `go`/`defer` statements are rejected with
  the same advice.
* **What the copy is.** `clone(p)` of the argument's place: a `[]T`
  argument lent as a view copies the elements (an owned `[]T`); a
  struct or a box (`*T` lent as `ref[T]`) is deep-copied (`clone(*p)`,
  passed as `&gbcAliasN`). Types `clone` rejects (a `Drop` type, a
  handle) are reported: "z is both the receiver and an argument of M,
  and T cannot be copied".
* **Cost.** One allocation and copy per aliased call (the argument's
  size); recorded in docs/performance.md (`z.Mul(z, z)` in a loop).
* **Semantics.** Equal to Go's for every method that computes its
  result from its arguments' values, which math/big's methods do (Go's
  own code copies or reallocates when it detects `alias(z, x)`). A
  method that writes its receiver and then reads the aliased argument
  expecting to see the write would differ; the translator cannot know
  this, so the rule is documented as a class 2 difference in
  docs/limitations.md (none in the standard library).

### 2. Receiver-returning methods and temporary receivers

* **Inference.** A method with a pointer receiver `z *T` returning one
  `*T` is *receiver-returning* when every `return` returns `z` itself,
  or a call of a receiver-returning method whose receiver is `z` (a
  fixed point over the package), and `z` is never assigned. Its result
  borrows the receiver, as with `//gbc:result borrows(z)` (no directive
  needed); its mode is `ref`, or `mut` when callers write through it,
  as for any borrowed result (0025).
* **Package summaries** record it (`FuncSummary.RecvResult`, summary
  version 4); the standard library's summaries compute it from the GBC
  source of the method (every `return` returns the receiver or such a
  call on it).
* **Temporary receivers are bound to a variable.** A call `R.M(args)`
  of a receiver-returning `M` whose receiver `R` is an owned temporary
  box (`new(T)`, `&T{...}`, a call returning an owned `*T`) becomes, in
  these statement forms:

  ```go
  x := new(big.Int).SetInt64(5)  // -> x := new(big.Int); x.SetInt64(5)
  var x = new(big.Int).Mul(a, b) // -> var x = new(big.Int); x.Mul(a, b)
  x = new(big.Int).Mul(a, b)     // -> x = new(big.Int); x.Mul(a, b)   (x a local *T)
  return new(big.Int).Mul(a, b)  // -> gbcRecv1 := new(big.Int); gbcRecv1.Mul(a, b); return gbcRecv1
  ```

  A chain (`new(big.Int).SetInt64(2).Lsh(...)`) binds the innermost
  temporary and calls each method in turn. The receiver is evaluated
  first and the arguments after it, as in Go; the call's value is the
  receiver, so the program is Go's.
* **Other methods whose result borrows the receiver** (`SetString`
  returns `z` or nil, with a bool): in a definition or `var`
  declaration the temporary is bound to a hidden variable that lives
  to the end of the block, and the call is kept: `x, ok :=
  new(big.Int).SetString(s, 10)` becomes `gbcRecv1 := new(big.Int); x,
  ok := gbcRecv1.SetString(s, 10)`; `x` borrows `gbcRecv1` (Go's `x`
  points to the same value, or is nil).
* **Elsewhere** (an argument, an element of a composite literal, an
  operand) the temporary lives for the statement: `fmt.Println(new(
  big.Int).Add(a, b))` is accepted as before when the result is only
  borrowed; where an owned `*T` is needed GBC's "temporary value dropped
  while borrowed" stays, with the advice "bind new(big.Int) to a
  variable first".
* A receiver that is a variable (`y := z.Add(a, b)`) is not rewritten:
  `y` borrows `z`, as in GBC syntax; using `z` mutably while `y` is
  live is rejected.

### 3. The `nat` layer: consuming slice receivers

`nat`'s methods that return their receiver's storage (`z.make`,
`z.add`, `z.set`, ...) carry `//gbc:recv own` (0044 decision 1, which
already allows any value receiver, a named slice type included): the
receiver moves in and the result moves out, so `z = z.make(n)` and
`return z[:n]` (0066 decision 1) reuse the storage as Go does. Callers
that update a field through a borrow (`z.abs = z.abs.add(x.abs,
y.abs)`, `z` a `mut[Int]`) are marked `//gbc:take` in the library: the
field is moved out, the method runs, the result is stored back. Go
leaves the old slice in the field if the method panics; GBC leaves it
empty (math/big's panics are programming errors: division by zero,
negative `Sqrt`). No new rule.

### 4. Library changes from Go's source (`GBC (M73)`)

The package is Go 1.26.2's `math/big` with `math_big_pure_go` (no
assembly); every change carries a `GBC (M73)` comment and a line in
docs/limitations.md:

* `stack` (a pooled word stack whose sub-slices are handed out as
  `nat`s) allocates each `stk.nat(n)` fresh; `save`/`restore` are
  no-ops and `sync.Pool` is not used. Slower (measured).
* Karatsuba (`karatsuba`, `karatsubaSqr`) computes in `nat`s instead of
  `Int`s wrapping sub-slices of `z` (borrowing structs); same results.
* In-place arithmetic on sub-slices (`addVV(z, z, t)`,
  `addMulVVWW(t[i:], t[i:], x, d, 0)`) calls in-place variants with one
  `mutview` operand, so no slice is lent `mutview` and `view` at once.
* Static aliasing inside the package that decision 1 would copy in an
  inner loop is rewritten to the non-aliased form where it is cheap
  (a second temporary), to keep the cost off hot paths.
* Package-level state: `cacheBase10` (a mutex-guarded table of divisors
  whose entries are shared with callers) copies the entries it hands
  out; `threeOnce` and the `var _ fmt.Formatter = &floatZero`
  assertions are rewritten as set-once globals (0055) or dropped.
* `Int.Bits`/`Float`'s mantissa access return views borrowing the
  value; `SetBits` takes its slice owned (Go shares it with the caller).
* Interfaces GBC's `fmt` does not call (`fmt.Formatter`, `fmt.Scanner`,
  `gob`): the methods exist and work when called directly; `fmt`
  formats `*Int`, `*Rat` and `*Float` with their `String` method
  (`%d`/`%x`/`%e` of a `*big.Int` through `fmt` are not supported;
  docs/limitations.md).

### 5. `crypto/rand.Int` and `rand.Prime`

Go's source over `math/big` once it lowers (M72 left them
`//gbc:unsupported`).

### 6. Two borrowed results, nil results (amendment, 2026-12-06, delegated)

Decided in T3 under the human's delegation (the coordinator's ruling on
the T3 blocker):

* **Two pointer results** (`QuoRem(x, y, r) (*Int, *Int)`,
  `DivMod(x, y, m) (*Int, *Int)`, returning `z, r`): the existing
  directive `//gbc:result borrows(z, r)` is used; no per-result form is
  added. Both results borrow both sources (and, as for every method,
  the reference arguments: method lifetimes are elided, 0008), so
  holding either result keeps `z` *and* `r` borrowed. This is the
  checker's existing rule for a multi-source result, so it is exactly as
  strict as before; a per-result directive would only accept more
  programs (reading `r` while holding the quotient), which Go programs
  rarely need: they ignore the results (`q.QuoRem(a, b, r)`) or bind
  fresh values (`q, m := new(big.Int).QuoRem(a, b, new(big.Int))`,
  both temporaries bound to hidden variables by decision 2). Rejected
  (fail fixture `testdata/fail/big_quorem_borrow.go`): `q, m :=
  z.QuoRem(a, b, r); fmt.Println(r); use(q, m)` ("cannot use r because
  it is mutably borrowed").
* **Nil results.** GBC references are never nil (0058: a nil-able
  reference is never a result), so methods that return `z` or nil
  return `z` where Go returns nil, documented per method:
  `Int.SetString`, `Rat.SetString`, `Float.SetString`, `Float.Parse`
  (the bool or error reports the failure), `Int.ModInverse`,
  `Int.ModSqrt`, `Int.Exp` with a negative exponent and no inverse
  (z unchanged), `Rat.SetFloat64` of a non-finite value (z
  unchanged). A Go program that compares such a result with nil is
  rejected by the translator ("mismatched types ref[Int] and untyped
  nil"), never silently changed. `Float.Int(z)` and `Float.Rat(z)`
  (Go: `z` when not nil, else a new value; nil for an infinity) always
  return a new value, and set `z` too when it is not nil. `ParseFloat`
  returns a new `*Float` (nil on error), as Go.
* `Rat.Denom` of an uninitialized `Rat` sets its denominator to 1 (the
  value is unchanged) and returns a borrow of it, where Go returns a new
  `Int`; its receiver is therefore `mut`. `Num` and `Denom` return
  mutable borrows (an exported method's pointer result may be written
  through), so `fmt.Println(r.Num(), r.Denom())` is a borrow error:
  read them in separate statements.
* Go's `fmt.go` (`Format`, `Scan`) is not lowered (amending decision 4,
  which kept the methods): it needs `fmt.State`/`fmt.ScanState`, which
  GBC's `fmt` does not have. `fmt` uses `String` for `%v`/`%s`.
* A receiver-returning call passed straight to a borrowed parameter
  (`show(new(big.Int).Add(a, b))`) is passed as the borrow it is, not
  hoisted into a variable: the temporary receiver lives for the call
  (decision 2). Unexported methods count when deciding that an
  exported method returns its receiver (`return z.norm()`).
* Decision 1's earlier calls may mention variables of basic types
  (`f.Mul(f, big.NewInt(i))`, the factorial loop, was rejected): such a
  call gets copies of numbers, strings or bools and cannot reach the
  receiver, which only a borrow, a pointer-holding variable or a
  closure could give it; those are still refused.
* `big.Int`, `big.Rat` and `big.Float` are library boxes (`*big.Int` is
  a box `*Int`, as `*os.File`), so `NewInt`'s result and a user's
  `*big.Int` parameter are the same type.

## Accepted examples (Go)

```go
z := big.NewInt(3)
z.Mul(z, z)                 // copy of z passed as the argument
z.Add(z, big.NewInt(1))     // NewInt(1) mentions no variable
x, ok := new(big.Int).SetString("123", 10) // hidden variable gbcRecv1; x borrows it
f := new(big.Float).SetPrec(200).SetInt64(1)
return new(big.Int).Exp(b, e, m)
r := new(big.Rat).SetFrac(a, b)
r.Add(r, r)
```

## Rejected examples (Go)

```go
xs[i].Add(xs[i], y)        // index paths are not detected: cannot borrow xs as shared ... mutable
for z.Add(z, one); z.Cmp(n) < 0; z.Add(z, one) {} // post statement: move the call into its own statement
w := f(z) + g(z.Add(z, y)) // f(z) runs before the copy: move the call into its own statement
xs = append(xs, new(big.Int).Add(a, b)) // temporary dropped while borrowed: bind new(big.Int) to a variable first
```

GBC syntax:

```go
z.Add(z, x)                // cannot borrow *z as shared because it is also borrowed as mutable
```

## Ownership invariants

* The copy is a fresh owned value used only as the call's argument and
  dropped after the statement: the call's `mut` receiver and its `ref`
  arguments are distinct, so the checker's rule is unchanged.
* A rewrite never removes a rejection: everything the translator emits
  is checked again by GBC's checker; detection only decides where a
  copy is inserted, and anything not detected reaches the checker.
* Binding a temporary receiver moves the box into a variable whose
  scope is the enclosing block; the call borrows it, as written in GBC.

## Compatibility impact

* Go programs that were rejected now translate (`z.Mul(z, z)`,
  `x := new(T).M(...)`, `return new(T).M(...)`).
* Summary version 4 (`RecvResult`): caches of version 3 are rebuilt.
* Class 2 difference: decision 1's copy, for a method reading an
  aliased argument after writing its receiver (none in the standard
  library); decision 3's `//gbc:take` on a panic (library only).

## Rejected alternatives

* **A different call shape** (the callee told that its receiver and an
  argument alias, as Go's `alias` checks): needs a GBC type for "one
  value lent twice", i.e. a `mut` and a `ref` of one place at once,
  which is the unsoundness the borrow rule exists to prevent.
* **Copy inside the library** (each method copies when `z == x`): GBC
  cannot even form the call, so the check would never run.
* **Inferring `//gbc:take` for self-updates** (`p.f = p.f.M(...)`):
  changes what a program leaves behind after a recovered panic without
  a directive in the source; left to the explicit directive.

## Unresolved questions

* Receiver-returning methods called on a temporary in other positions
  (an `append` argument, a composite literal element) could be bound
  the same way when the statement has no earlier effect; not done.
* `fmt.Formatter`/`fmt.Scanner` support in GBC's `fmt`.

## Implementation notes

* T1 (decision 1): `internal/translate/recvalias.go`. `genCall` asks
  `genRecvAlias` for the arguments lent `ref` or `view` whose place path
  (`pathOf`: a local variable or parameter and field selections,
  parentheses, `&` and `*` removed) overlaps the receiver's, when the
  receiver is lent `mut` or moved (a non-Copy value receiver); each
  place is copied once per call (`gbcAliasN := clone(*z)`, or
  `clone(p)` for a slice or struct place) before the statement found
  by `recvAliasStmt`, and the argument becomes `&gbcAliasN` or
  `gbcAliasN[:]`. `earlierEffect` refuses the copy when a call to the
  left of the aliasing call, or inside it, mentions a variable not of a
  basic type or a function literal (conversions and builtins aside). Fixtures:
  `testdata/run/recv_alias.go` (gocompat), `testdata/translate/fail/
  recv_alias.go` (for post statement, else-if condition, an earlier
  call, a type with a channel), `testdata/fail/recv_alias_index.go`
  (index paths: borrow errors), `testdata/gbcsyntax/fail/
  recv_alias.go` (GBC syntax unchanged).
* T2 (decision 2): `internal/translate/recvreturn.go`.
  `planRecvReturns` (before `planRefFuncs`) finds the receiver-returning
  methods (a greatest fixed point; a method with a `//gbc:result`
  directive keeps it); `planResultBorrows` plans them as if they had
  `//gbc:result borrows(z)`, and `paramDerived` treats a
  receiver-returning call as data of its receiver. `genTempRecv` binds
  temporary receivers: `x := R; x.M(...)`, or through a fresh
  `gbcRecvN` when the call names the variable (`d = new(T).Neg(d)`) and
  for `return`; `hiddenTemp` keeps a hidden variable for other methods
  whose first result borrows the receiver (with `//gbc:result
  borrows(z)`: methods are never inferred as reference-result functions,
  and GBC references are never nil, so Go's `return nil, false` needs a
  library change). A chained result that is the receiver of another
  receiver-returning method is written (`mut`); `return z.Add(z, x)`
  (decision 1 inside a receiver-returning return) becomes `z.Add(&copy,
  x); return z`, since a method's result also borrows its reference
  arguments. Summaries (version 4) carry `RecvResult` and `RecvBorrow`,
  read from the GBC source (`gbcRecvResult`, `resolveRecvResults`) for
  the standard library and modules. The advice "the method returns its
  receiver, a temporary here (bind new(T) to a variable first)" is added
  to GBC's borrow error elsewhere. Fixtures: `testdata/run/
  recv_return.go` (gocompat), `testdata/translate/fail/
  recv_return_temp.go` (`append` argument, struct literal field);
  `TestRecvResultSummary`, `TestGBCRecvResult`.
* T3: temporaries in the init statement of an if, switch
  or for statement are bound just before that statement (`initHost`:
  the receiver is the header's first evaluation, so the order is Go's);
  a receiver-returning call returned from a receiver-returning method
  whose result is written is written too (`resultWritten`), so
  `return z.norm()` keeps `mut`. GBC's `io` gains `ByteScanner`
  (`ReadByte`, `UnreadByte`, both mutating) for math/big's scanners.
  The library (stdlib/gosrc/math/big, 209 `GBC (M73)` marks): read-only
  nat methods called on views became free functions over `[]Word`
  (`natCmp`, `natNorm`, `divBasic`, ...); nat methods that resize
  their receiver take it owned (`//gbc:recv own`: `div`,
  `convertWords`); self-updates of fields and table entries use
  `//gbc:take`; `And`/`Or`/`Xor` call a helper instead of swapping
  their parameters (a swap would make them owned); the stack is the
  allocating one; decision 6 for results. Translator: `stdBoxed` big
  types, receiver-returning calls as borrowed arguments
  (`genArgAdapt`), unexported methods in `resolveRecvResults`,
  `funcKey` of `ref[T, nil]`, basic-typed variables in
  `callMentionsVar`, no stale check while lowering. Tests:
  `TestStdDifferentialBigInt`, `testdata/fail/big_quorem_borrow.go`.
* T4: Rat and Float lowered with T3; `TestStdDifferentialBigRat`,
  `TestStdDifferentialBigFloat`.
* T5: crypto/rand's util.go over math/big;
  `TestStdDifferentialCryptoRandInt`.
* T6: fuzz targets `FuzzBigInt`, `FuzzBigIntText`, `FuzzBigRat`,
  `FuzzBigFloat` (internal/driver/stdlib_godiff_bigfuzz_test.go);
  gocompat `big_factorial`, `big_rat`, `big_float_consts`;
  docs/performance.md "math/big".
