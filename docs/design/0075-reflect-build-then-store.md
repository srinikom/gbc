# 0075 — reflect build-then-store

Status: implemented (M92, 2026-12-11; corpus effect in
docs/ecosystem.md "M92 re-run"). Accepted (delegated, 2026-12-09). The human decided the three
soundness questions on 2026-12-09: 1 (B), `MutValue.Take()` moves a
built value out of its place on store; 2 (B), helpers return
`MutValue[a]` tied to their one settable parameter; 3 (B), an anchor
plus a flag for "in place or new" variables, within one function.
Decided under the delegation: 4-8 as written. The reflect API gaps the
corpus reaches next go to M106. Plan: M92-reflect-build-then-store.
Builds on 0001
(ownership, `take`), 0005 (interfaces and `any`), 0008 (lifetimes),
0016 (translator), 0038 A2-A4 (read-only `Value`, json's write path,
the human's choice of an affine `MutValue`), 0057 (`reflect.MutValue`,
invariants I1-I5).

Decisions 1-3 would make GBC accept Go input it rejects today on
ownership, aliasing or lifetime grounds; the human decided them on
2026-12-09 (options kept below as the record). Everything else adds no checker rule: the translator emits GBC
code that the move and borrow checkers check again (as in 0057
decision 9, 0066, 0072).

## Motivation

Go decoders build a value with `reflect.New`, `MakeMap`, `MakeSlice` or
`Zero`, fill it through reflection, then store it into the value they
are decoding into: `field.Set(v)`, `m.SetMapIndex(k, v)`,
`s.Index(i).Set(v)`. 0057 gives GBC the pieces. A constructor returns
an owned `any` (decision 7). A `MutValue` borrows a place mutably
(decision 1). `Set`, `SetMapIndex` and `Append` move an owned `any` in
(decision 6). It gives no rule for the pattern that joins them: a
value that is first navigated and set through `Value`s and then moved
into another place. The translator reports it (0057 decision 9).

This pattern, with helpers that return settable Values, is the last
`reflect-setter` blocker in the 8 corpus packages still blocked by
reflection: BurntSushi/toml and 5 packages built on it,
mitchellh/mapstructure, and google/go-querystring/query
(docs/ecosystem.md "M96 re-run", owner M92).

Every diagnostic below was checked for this proposal on main 2bb1eb02
(`gbc check`/`gbc run`, built from that commit) against scratch repros
and scratch copies of the corpus packages (toml v1.6.0, mapstructure
v1.5.0, go-querystring v1.2.0 from the module cache).

### The shapes in the corpus

Every `reflect-setter` error that `gbc check` reports today on the three
modules is listed below, grouped by shape. Package code only; tests are
listed separately in the corpus section.

| # | Shape | Sites | Today's report |
|---|---|---|---|
| B1 | built, filled, stored once in the same function | toml `decode.go:364/381` (`rvval := reflect.Indirect(reflect.New(rv.Type().Elem()))`, `md.unify(v, indirect(rvval))`, `rv.SetMapIndex(rvkey, rvval)`); mapstructure `mapstructure.go:880/888/894` (`currentKey`, `currentVal`), `1035` (`nilValue := reflect.New(val.Type()).Elem(); val.Set(nilValue)`), `986/987`, `1244-1252` (`addrVal := reflect.New(...)`, `reflect.Indirect(addrVal).Set(vMap)`) | `reflect.New's result is navigated and set: in GBC it is an owned any (... decision 7); pass it directly to Set`; `reflect.Value.SetMapIndex argument: GBC's SetMapIndex takes owned values; ...` |
| B2 | built, then reached through a helper, then stored | toml `decode.go:372` (`rvkey := indirect(reflect.New(rv.Type().Key()))`, `rvkey.SetString(k)`, `rv.SetMapIndex(rvkey, rvval)`) | as B1 |
| B3 | a helper returns a settable Value | toml `decode.go:597` (`rvalue`), `608` (`indirect`); mapstructure `mapstructure.go:1530` (`dereferencePtrToStructIfNeeded`) | `indirect returns a reflect.Value that is set: GBC's settable reflect.MutValue borrows its target and is not returned by translated functions` |
| B4 | in place or new: a variable that is either the target or a new value, filled, then stored into the target | mapstructure `decodeSlice` (`1121-1145`: `valSlice := val; if valSlice.IsNil() \|\| ... { valSlice = reflect.MakeSlice(...) }; ...; val.Set(valSlice)`), `decodePtr` (`1046-1056`, `realVal`), `decodeArray` (`1190-1212`), `decodeBasic` (`515-537`); across functions: `decodeMap` passes `val` and `valMap` to `decodeMapFromMap`/`FromStruct`/`FromSlice` (`805-898`) | `reflect.Value.Set from a Value that is also set: GBC's MutValue cannot be read while another one borrows its target; ...` (and B1's reports for the constructor) |
| B5 | a constructor's result only read | go-querystring `encode.go:193` (`sv = reflect.New(sv.Type().Elem())`, then `sv.Interface().(Encoder)`); mapstructure `decode_hooks.go:269` (`reflect.New(t).Interface()`), `mapstructure.go:551`, `1164`; toml `encode.go:684` (`reflect.Zero(rv.Type()).Interface() == rv.Interface()`) | `reflect.New outside reflect.Value.Set: GBC's reflect.New returns an owned any ...` |
| B6 | settable and read-only Values in one declaration | toml `decode.go:416` (`func (md *MetaData) unifySliceArray(data, rv reflect.Value)`); mapstructure `decode_hooks.go:83` (`func(a, b reflect.Value)`) | `settable and read-only reflect.Values declared together: declare them separately` |
| B7 | `Set`/`SetMapIndex` from a Value that is not built here (Go shares) | mapstructure `524`, `561`, `1036`, `1074` (`Set`), `1000-1007` (`SetMapIndex(k, vMap.MapIndex(k))`) | `reflect.Value.Set from another Value: Go shares ... (allow the copy with //gbc:clone ...)`; the SetMapIndex report |
| B8 | `x = reflect.Append(x, reflect.Zero(t))` on a built slice | mapstructure `1134` | `a reflect.Value made by this call is set ...`, `reflect.Append outside reflect.Value.Set ...` |

In Go, after `rv.SetMapIndex(k, rvval)` or `field.Set(x)`, the built
`Value` is still usable. The store has copied the value (a `T` stored
from `reflect.New(t).Elem()`) or now shares it with the target (a `*T`,
map or slice). No corpus site uses the built Value after storing it.
Each one builds, fills, stores and then drops it, or loops and builds a
new one. The design rests on this observation.

### What GBC syntax already accepts

0057's own accepted example builds and stores a value. A repro of B1
in GBC syntax runs today and prints Go's output (`0 [x] 7 9`):

```go
//go:build gbc
mt := m.Type()
m.Reborrow().Set(reflect.MakeMap(mt))
for i := 0; i < 2; i++ {
	n := reflect.New(mt.Elem())                        // owned any holding a zero Inner
	fill(reflect.MutValueOf(mut(n)).Elem(), int64(i))  // borrow n, fill it
	m.Reborrow().SetMapIndex(fmt.Sprint("k", i), n)    // move n into the map
}
p := reflect.New(pt.Elem())
fill(reflect.MutValueOf(mut(p)).Elem(), 7)
v.Reborrow().Field(1).Set(p)                           // t.Next = the box
```

Using the built value after the store is rejected:

```
main.go:20:2: error[borrow]: cannot move out of p because it is borrowed
	main.go:19:27: note: p is mutably borrowed here
	main.go:21:2: note: borrow later used here
main.go:31:21: error[move]: use of moved value: p
```

So the remaining question is which Go programs the translator may map
onto these GBC programs, and whether one new primitive should be added
to cover B2 and B4. The borrow checker is unchanged under every option
below.

## Decisions

### 1. Who owns a built value, and how a store consumes it

**Decided (the human, 2026-12-09): (B) — anchor plus `MutValue.Take()`
on store.**

The value a constructor makes needs one owner while it is being filled.
Values derived from it (`Elem`, `Field`, `Index`, a helper's result)
borrow it. A store hands it to the target. The options differ in how
the store finds the value, and in what Go code they therefore accept.

* **(A) Anchor and move.** The translator gives each constructor call
  an owned `any` local, its *anchor* (`n := reflect.New(t)`). The Go
  variable becomes a `MutValue` made from it
  (`reflect.MutValueOf(mut(n))`, or `.Elem()` for
  `reflect.Indirect(reflect.New(t))`/`reflect.New(t).Elem()`). A store
  whose argument is that variable moves the anchor:
  `rv.SetMapIndex(k, n)`, `field.Set(n)`. 0057's `Set` already gives a
  box for a `*T` place and moves the `T` for a `T` place. The store
  is translated only when the stored Value is statically the anchor's
  top (`New`'s pointer) or its `Elem`. Nothing is added to the library.
  The checker rejects a use of a derived Value after the store
  ("cannot move out of n because it is borrowed"). The translator
  reports the use first, in Go's words. B2 stays rejected: whether
  `indirect(reflect.New(k))` returns the anchor's `Elem` or a place
  deeper in it is known only at run time.
* **(B) Take on store (chosen).** As (A), the anchor owns the
  value. In addition, `MutValue` gains

  ```go
  func (v MutValue[a]) Take() any // consumes v
  ```

  Go's built-in `take(place)` (0001) is the model. `Take` moves the
  value out of the place `v` reflects into a new owned `any` and
  leaves a zero value behind. Only creatable places can be taken
  (`GBC_RT_ZERO`, 0057 decision 7: otherwise it panics with "reflect:
  GBC cannot create a value of type T"). Read-only places and places
  reached through a reference panic as setters do, with 0057's checks
  and messages. Taking the pointer view `MutValueOf` made takes the
  `any`'s whole value and leaves the variable nil. A store from a
  built Value becomes `rv.SetMapIndex(k, rvval.Take())` at any depth
  and through helpers. `Take` consumes its receiver, and every other
  Value of the anchor is a reborrow of that receiver, so the checker
  rejects a later use of any of them ("use of moved value: rvval",
  "cannot borrow ... as mutable more than once"). The anchor still
  owns a zero value, which is dropped at the end of its scope (no
  allocation to free). The translator emits `Take` only on Values
  that come from an anchor in the same function. A user's own data
  is never taken: Go's `Set` from such a Value copies or shares it
  and leaves the source as it was, which `Take` would not (B7 keeps
  today's rule).
* **(C) Clone on store.** Store a deep copy (0057's `SetFrom`, under
  `//gbc:clone`) and leave the built value usable. This is sound. But
  it changes behaviour wherever Go shares the value (a `*T`, map or
  slice stored and then filled further), and it costs a copy for every
  element of every decoded map. It is already available for read-only
  sources (B7), and it is not proposed for built values.
* **(D) Rejected as unsound.** (D1) A `Set` that moves the box out
  while Values derived from it stay usable. 0057 decision 6 frees the
  `any`'s box on a move, so those Values would point into freed
  memory. (D2) A store that shares the built value with the target
  (two owners: a double free, or Go's aliasing of a mutable place,
  which 0038 A4 rejected). (D3) Reference-counting built values so that
  Go's sharing is kept. The target's static type (`*T`, `map[K]V`) is
  an owned box or map in GBC, not an `rc`, so the count could not be
  stored without changing the user's types.

Chosen: **(B)**. It covers B1, B2 and B4, and with decision 2
B3, with one primitive that already exists as a language built-in.
Under (A), B2 (toml's map keys) stays rejected and B4 needs the anchor
to be named at the store. (B) also gives GBC-syntax users a way to move
a value out through reflection, under the same rules as `take`. That is
why the choice was the human's and not delegated.

Implementation (M92 T1): `MutValue.Take` is in the reflect library
(`stdlib/gosrc/reflect/mutvalue_gbc.go`, the runtime's `mTake` and
`mTakeIface`). To leave an `any` variable nil, the pointer view
`MutValueOf` makes now holds the lent variable itself; its `Elem`,
`Type` and `Interface` look through it to the value, as before. Taking
the pointer view of a variable that is not an `any` panics (it is not
a box GBC could move out). Fixtures: `gbcsyntax/run/reflect_take`,
`reflect_take_panics`, `gbcsyntax/fail/reflect_take`.

Implementation (M92 T2, translator: `internal/translate/reflbuild.go`).
Defaults taken under the human's delegation of 2026-12-10 (pending
review):

* The anchor is the translator's ordinary hoisted temporary (`_tN :=
  reflect.New(t)` before the statement); its Go variable becomes
  `reflect.MutValueOf(mut(_tN))` (New) or `...Elem()` (the others).
  A constructor assigned with `=` to a variable declared in an outer
  block is reported (the anchor would not live as long as the
  variable); decision 8's "anchor declared next to the variable" and
  decision 4's function-scope anchor for read-only variables
  (go-querystring's `sv`) are not implemented.
* `Take()` is emitted in place (`rv.SetMapIndex(k.Take(), v.Take())`)
  rather than hoisted: the source is a different variable from the
  target, and the checker accepts it.
* A store's argument is moved out only when it is a local variable (or
  navigation of one) whose every assignment reflects the same anchor;
  parameters keep 0057's reports (decision 7).
* GBC compares no interface values, so `reflect.Zero(t).Interface() ==
  v.Interface()` becomes `v.Equal(reflect.ValueOf(&z))` with `z` the
  hoisted zero value; `reflect.Value.Equal` (Go 1.20's) was added to
  GBC's reflect for it (struct and array `==` functions are emitted in
  programs that call it). `reflect.New(t).Interface()` becomes the
  hoisted owned `any`, which an assertion borrows.
* Mixed declarations: parameter lists get one type per name; `var a, b
  reflect.Value = x, y` becomes one `var` per name.

#### Accepted examples (Go input, translated)

```go
// B1 (toml's unifyMap): one anchor per iteration, moved into the map.
for i, k := range keys {
	rvval := reflect.Indirect(reflect.New(rv.Type().Elem()))
	fill(rvval, int64(i))
	rv.SetMapIndex(reflect.ValueOf(k), rvval)
}
// GBC: et := rv.Type().Elem()
//      _a1 := reflect.New(et)
//      rvval := reflect.MutValueOf(mut(_a1)).Elem()
//      fill(rvval.Reborrow(), int64(i))
//      x := rvval.Take()              // (A): no Take; the anchor _a1 is moved
//      rv.Reborrow().SetMapIndex(clone(keys[i]), x)

// a pointer field built, filled and stored
x := reflect.New(rv.Type().Elem())
fill(x.Elem(), 7)
rv.Set(x)                          // GBC: rv.Set(x.Take()): the box

// B2 (toml's map key, (B) only)
rvkey := indirect(reflect.New(rv.Type().Key()))
rvkey.SetString(k)
rv.SetMapIndex(rvkey, rvval)       // GBC: rv.SetMapIndex(rvkey.Take(), rvval.Take())
```

GBC syntax under (B):

```go
//go:build gbc
n := reflect.New(reflect.TypeOf(&inner))
e := reflect.MutValueOf(mut(n)).Elem()
e.Reborrow().Field(0).SetInt(1)
v.Reborrow().Field(3).Set(e.Take()) // t.Next = a box holding {1}
fmt.Println(n == nil)               // false: n holds a zero Inner (Take left it)
```

#### Rejected examples

(Translator reports proposed; checker messages as the checker words
them today for the same borrow shapes.)

```go
// Go: the built pointer is stored, then filled further through x
x := reflect.New(t)
rv.Set(x)
x.Elem().Field(0).SetInt(1)
// translate: reflect.New's result x is used after it was stored by Set (line 2):
// GBC moves a value built by reflect into its target, Go shares it; fill it before
// storing it

// stored twice (Go: two places share one pointer)
a.Set(x)
b.Set(x)          // translate: same report; checker backstop "use of moved value: x"

// a built value stored into itself
x.Elem().Field(0).Set(x)  // checker: cannot borrow x as mutable more than once at a time
```

```go
//go:build gbc
n := reflect.New(reflect.TypeOf(&inner))
e := reflect.MutValueOf(mut(n)).Elem()
f := e.Reborrow().Field(0)
v.Reborrow().Field(3).Set(e.Take())  // error[borrow]: cannot move out of e because it is borrowed
f.SetInt(2)

m := reflect.MutValueOf(mut(n)).Elem()
w := m.Take()
m.Kind()                             // error[move]: use of moved value: m

var r Res                            // Res has a Drop
reflect.MutValueOf(mut(r)).Elem().Take() // run time: reflect: GBC cannot create a value of type main.Res
```

### 2. Helpers that return a settable Value (B3)

**Decided (the human, 2026-12-09): (B) — helpers return `MutValue[a]`
tied to their one settable parameter.** This accepts Go functions that
0057's translator rule rejects on lifetime grounds.

* **(A)** Keep rejecting them, as today.
* **(B) (chosen)** A translated function whose result is a
  settable Value returns `reflect.MutValue[a]`. `a` is the lifetime of
  its one settable Value parameter, or of its one `any`/pointer
  parameter lent mutably (toml's `rvalue(v any)`). The argument is
  consumed: a caller that uses its Value again passes `v.Reborrow()`,
  as 0057 decision 9 does for other calls. A function with two
  settable Value parameters, or whose result comes from a local
  (anchor or `MutValueOf` of a local), is still reported. In GBC
  syntax this is ordinary lifetime-elided code, and the checker already
  accepts it. A scratch repro of toml's `indirect`, written by hand,
  prints Go's `5 6`:

  ```go
  //go:build gbc
  func indirect[a lifetime](v reflect.MutValue[a]) reflect.MutValue[a] {
  	if v.Kind() != reflect.Pointer {
  		return v
  	}
  	if v.IsNil() {
  		et := v.Type().Elem()
  		v.Reborrow().Set(reflect.New(et))
  	}
  	return indirect(v.Elem())
  }
  ```

  Rejected: `func mk() reflect.Value { x := 0; return reflect.ValueOf(&x).Elem() }`
  with a value that is set ("returns a reference to local x"), and
  `func pick(a, b reflect.Value) reflect.Value` with both set
  (translate: "returns a settable reflect.Value derived from more than
  one parameter").

Implementation (M92 T3, translator: `internal/translate/reflhelper.go`).
Defaults taken under the human's delegation of 2026-12-10 (pending
review):

* Each return of the `Value` result is traced, through local variables,
  `Elem`/`Field`/`FieldByName`/`Index`, `reflect.Indirect`,
  `reflect.ValueOf` of a pointer or interface parameter and calls of
  other such helpers, to the parameters. One source parameter: the
  function returns `reflect.MutValue[a]` and that parameter's type names
  `a` (`MutValue[a]`, `mut[any, a]`, `mut[T, a]`); its other parameters
  are not tied to the result. Recursive calls (`indirect`) are decided
  by the other returns.
* A method cannot declare lifetimes (0008), so a method's result keeps
  the elided lifetime: it borrows every reference argument, the
  receiver included (accepted, checked by the borrow checker; no corpus
  helper is a method).
* Reported: a result reaching a local (`returns a reference to local
  x`), a value the function builds, two parameters (`derived from more
  than one parameter`), anything else (`v.Addr()`, a `Value` from a
  field or another call: the report names the line), named results, and
  two `Value` results.
* `return x`, where `x` is a local whose one assignment is navigation of
  the source parameter with constant arguments (mapstructure's `deref
  := v.Elem()`, read before a conditional return), becomes `return
  v.Elem()` when the function sets nothing and passes no `Value` to
  another function: `x` is a reborrow, which cannot outlive the call
  (Rust's NLL rejects the same conditional return), and the navigation
  reaches the same place.
* A helper's result is taken to be its argument itself when deciding
  whether a setter Go refuses on a `MakeMap`/`MakeSlice`/`Zero` result
  is reported (`indirect(reflect.Zero(t)).SetInt(1)` is reported; a
  helper that navigates into the value is reported too, conservatively).

Chosen: (B). toml cannot be translated without it (`rvalue`,
`indirect`). It adds no checker rule. It is listed for the human
because it turns a rejection given on lifetime grounds into an
accepted translation; the human accepted it on 2026-12-09.

### 3. In place or new (B4)

**Decided (the human, 2026-12-09): (B) — an anchor plus a flag, within
one function.** Go writes:

```go
valSlice := val
if valSlice.IsNil() || d.config.ZeroFields {
	valSlice = reflect.MakeSlice(sliceType, n, n)
}
... fill valSlice ...
val.Set(valSlice) // a self-assignment, or a store of the new slice
```

Today the translator rejects this on aliasing grounds: `valSlice` and
`val` may be one place.

* **(A)** Keep rejecting.
* **(B) Two sources and a flag (chosen).** Within one function, a
  Value variable whose assignments are either the store's target
  variable itself or a constructor gets an anchor and a flag. Where Go
  assigns the target, the variable is a reborrow of the target. Where
  Go assigns a constructor, it is a `MutValue` of the anchor and the
  flag is set. The final `val.Set(valSlice)` becomes
  `if isNew { x := valSlice.Take(); val.Set(x) }`. The self-assignment
  is dropped. It is a no-op in Go, and GBC's checker would reject it as
  two borrows of one place. The variable borrows either the target or
  the anchor, never both, and the checker checks the result. A scratch
  repro in GBC syntax (with the anchor moved, option 1A) prints
  `map[a:0 b:1 c:0]`, as Go does. On an early exit between the
  constructor and the store (`decodePtr`'s `return false, err`), the
  anchor is dropped and the target is left as it was, as in Go.
* **(C) Store first.** Emit `if cond { val.Set(reflect.MakeSlice(...)) }`
  up front, fill `val` in place and drop the final `Set`. This is
  rejected. On an early return or a recovered panic in between, Go
  leaves the target unchanged, but GBC would leave it half filled.

Scope under (B): intra-procedural only. mapstructure's `decodeMap`
passes `val` and `valMap` (possibly the same place) to another function
and stays reported, with a new message: "val and valMap may be the
same reflect.Value: GBC cannot pass two settable Values of one place to
a function". `decodeBasic` (`elem := val.Elem()`, read-only, or a new
copy) also stays reported. Its read-only side would need B7's clone.

Implementation (M92 T4, translator: `internal/translate/reflinplace.go`).
Defaults taken under the human's delegation of 2026-12-10 (pending
review):

* A candidate is a local `Value` variable declared with `v := target`
  (a variable), whose other assignments are all `v = C` with `C`
  `reflect.New(t)`, `reflect.New(t).Elem()`, `reflect.Indirect(reflect.New(t))`,
  `MakeSlice`, `MakeMap` or `MakeMapWithSize` (not `Zero`: Go cannot
  fill it), plus `v = reflect.Append(v, e)` (decision 6, in place); the
  target is not assigned after; exactly one `target.Set(v)` is a
  statement of the declaration's block, after every constructor.
  Anything else keeps the reports of T2 and 0057.
* Emitted: `var _a any` and `_f := false` before the declaration, `v :=
  target.Reborrow()`; each `v = C` becomes `_a = C; v =
  reflect.MutValueOf(mut(_a))[.Elem()]; _f = true`; the store becomes
  `if _f { _x := v.Take(); target.Set(_x) }`. The anchor is nil until a
  constructor runs; replacing the target's old value drops it once.
* On the in-place path `reflect.Append` appends to the target directly
  (Go stores the grown slice at the end): the same result unless the
  function is left by a panic between the append and the store.
* Reported: the variable and its target passed to one call (`val and
  valMap may be the same reflect.Value: GBC cannot pass two settable
  Values of one place to a function`), a use of the variable after the
  store (`valSlice is used after it was stored into val by Set`).
  `decodeBasic`'s read-only-or-new `elem` keeps today's report.

### 4. Read-only uses of a constructor (B5)

**Decided (delegated, 2026-12-09).** The constructor gets an anchor that lives as
long as the Go variable's scope, and the Values are borrows of it.
`reflect.New(t).Interface()` whose Value is not used otherwise becomes
the owned `any` itself (`reflect.New(t)`), so
`result := reflect.New(t).Interface(); u, ok := result.(encoding.TextUnmarshaler)`
works on an owned value. A Go variable assigned both a navigation and
a constructor that is never set (go-querystring's `sv`, mapstructure's
`dataVal = reflect.Zero(...)`) gets a function-scope anchor and stays
a `Value`. Both sources are shared borrows, so this is not an aliasing
question. Reason: everything emitted is a plain borrow of an owned
local.

Two differences from Go, already documented and kept:

* GBC's read-only `Value` of an `any` holding `T` reflects the pointee
  (`reflect.ValueOf(&n)` reports `struct`, where Go's `reflect.New(t)`
  reports `ptr`; docs/limitations.md, `reflect`). Where Go reads the
  `Kind`, `IsNil` or `Elem` of `New`'s own result, the translator uses
  the anchor's `MutValue` pointer view, which reports `ptr` (verified:
  `MutValueOf(mut(n)).Kind()` is `ptr`, `.Value().Kind()` is `struct`).
* `MakeMap`, `MakeSlice` and `Zero` results are not settable in Go
  (`Set`, `SetLen` and the scalar setters panic with "using
  unaddressable value"). The `MutValue` of their anchor is, so the
  translator reports such setters instead of translating a program that
  panics in Go. Allowed: `SetMapIndex` (maps need no addressability),
  B8's reassigned `Append`, and the store.

### 5. Mixed declarations (B6)

**Decided (delegated, 2026-12-09).** The translator splits a parameter or `var`
list that mixes settable and read-only Values when it emits it
(`data reflect.Value, rv reflect.MutValue`) instead of reporting it. This
is a mechanical fix with no new semantics.

### 6. `x = reflect.Append(x, e)` on a built or in-place slice (B8)

**Decided (delegated, 2026-12-09).** When `x` is a variable of an anchor or a B4
variable and the result is assigned back to the same variable, it
becomes the in-place `x.Append(e)` (0057 decision 6). `e` is
`reflect.ValueOf(v)`, as for `v.Set(reflect.Append(v, ...))` today, or
`reflect.Zero(t)`, which is already an owned `any`. Go's `Append`
returns a new slice header, but the old one is unreachable once the
result is assigned back, so the in-place append matches Go.

### 7. Sources that are not built here (B7)

**Decided (delegated, 2026-12-09): unchanged.** `Set` from a read-only Value stays
`SetFrom` under `//gbc:clone`. `SetMapIndex` with a `MapIndex` Value
as its element stays reported. Neither is a build-then-store shape. The
only corpus sites are in mapstructure, which stays blocked by other
causes (below). A cloning `SetMapIndexFrom` can follow by corpus need.

### 8. Where anchors live and how stores are emitted

**Decided (delegated, 2026-12-09)**, as mechanical translator rules:

* There is one anchor per constructor call, declared in the scope of
  the Go variable it initializes. A constructor assigned to a variable
  declared outside a loop gets an anchor declared next to the variable,
  and each assignment drops the previous value.
* There is one root `MutValue` variable per anchor. Each further use
  reborrows it (0057 decision 3).
* A store evaluates `Take()` (or the move) into a temporary before it
  borrows the target, because the checker has no two-phase borrows:
  `m.Reborrow().Set(reflect.MakeMap(m.Type()))` is rejected with
  "cannot borrow m as shared because it is also borrowed as mutable",
  and the hoisted form is accepted.
* An anchored Value passed to a function is passed as a `MutValue`
  reborrow. The callee never stores it (a store of a parameter follows
  B7), so ownership never crosses a call.

## Ownership invariants

0057's I1-I5 hold unchanged. In addition:

* **B-I1 (one owner).** A built value is owned by exactly one anchor
  local from its constructor until a store moves it out, by `Take` or
  by moving the anchor. After the store the target owns it.
* **B-I2 (no derived Value outlives the store).** Every Value derived
  from an anchor is the anchor's root `MutValue` or a reborrow of it.
  The translator emits `Take` only on the root variable, which it
  consumes, and moving the anchor needs every borrow dead. So no Value
  of the built value is usable after the store. The checker enforces
  this, and the translator reports it first. (In GBC syntax,
  `v.Reborrow().Take()` leaves `v` usable on a zero value, as
  `take(place)` does.)
* **B-I3 (exactly-once destruction).** `Take` leaves a valid zero value
  of a creatable type. The anchor's drop at scope end destroys that
  zero value and nothing that was moved out. A panic before the store
  drops the anchor and its partly filled value through the normal
  unwinding.
* **B-I4 (no self-store).** A built value cannot be stored into
  itself: the target's borrow and the source's `Take` are two mutable
  borrows of one anchor.
* **B-I5 (one place, one path).** Under decision 3 the in-place-or-new
  variable borrows either the target or the anchor on each path, never
  both. The Go self-assignment is never emitted.

## Compatibility impact

Go programs that translate keep Go's output. Differences that remain,
each reported by the translator with its reason (and listed in
docs/limitations.md `reflect`, docs/gbc_vs_go.md):

* A built Value used after it is stored (Go shares a pointer, map or
  slice, or keeps its own copy of a value) is rejected.
* A helper whose settable result may come from two
  parameters is rejected.
* In-place-or-new across functions (mapstructure's
  `decodeMap`) is rejected.
* Setters other than `SetMapIndex` on `MakeMap`/`MakeSlice`/`Zero`
  results are rejected (Go panics at run time).
* GBC syntax gains `MutValue.Take` (decision 1B). Nothing else
  changes for existing programs. No checker rule is added under any
  option.

## Corpus impact

None of the 8 packages becomes `ok` through M92 alone. The plan
removes the `reflect-setter` class; what follows was found by checking
scratch copies with the M92 shapes removed by hand, and from the reflect
API each package calls.

| Package | Shapes M92 resolves (1B+2B+3B) | Under 1A+2B+3B | Next blockers (owner) |
|---|---|---|---|
| `BurntSushi/toml` | B1 364/381, B2 372, B3 597/608, B5 encode 684, B6 416 | all but B2 (372) | borrowing structs `parser` and `field` (parse.go:32/69, type_fields.go: 12 errors, M97); package-level `fieldCache` mutated (type_fields.go:233, M98); a receiver compared with nil (lex.go:1173); then reflect API: `Value.Addr` with pointer-method calls through `Interface()` (`Unmarshaler`, `TextUnmarshaler`: needs a design for a mutable interface borrow of a reflected place), `Type.Implements`, `NumMethod`, `Comparable`, `FieldByIndex`, `MapKeys`, `Pointer` (no plan) |
| toml's `cmd/toml-test-decoder`, `cmd/toml-test-encoder`, `cmd/tomlv`, `internal/toml-test`, `ossfuzz` | through toml | same | toml's blockers, then their own |
| `mitchellh/mapstructure` | B1 880/888/894, 1035, 986/987, 1244-1252; B3 1530; B4 decodeSlice, decodePtr, decodeArray; B5 269, 551, 1164; B6 decode_hooks 83; B8 1134 | the same | still reflect-setter: `decodeMap` across functions (838-898), `decodeBasic` (515-537), B7 (524, 561, 1036, 1074 need `//gbc:clone`; 1000-1007); then `reflect.MapOf`/`SliceOf`/`ArrayOf` (810, 979, 1083, 1160), `MapKeys`, `AssignableTo`, `Convert`/`ConvertibleTo` (no plan); tests: `reflect.DeepEqual` (~50), `DecoderConfig` borrowing struct |
| `google/go-querystring/query` | B5 193 | the same | `var embedded []reflect.Value` (Values in a slice, encode.go:152, borrowing-in-slice), `Type.Implements` (189), `&values` as an `Encoder` method argument (194), methods on `tagOptions` after a re-slice (284-348) |

So M92 is worth doing for the decoders' shape (and GBC-syntax users).
It unblocks no package until M97 (borrowing structs) and M106, the
reflect API plan (`Implements`, `NumMethod`, `MapKeys`, `MapOf`/`SliceOf`/`ArrayOf`,
`AssignableTo`, `Convert`, `FieldByIndex`, `Comparable`), plus a design
for toml's `Addr` and `Unmarshaler` calls, have landed.

## Unresolved questions

* `Value.Addr` and calling pointer-receiver methods on a reflected
  place through `Interface()` (toml's `Unmarshaler`/`TextUnmarshaler`,
  `encode.go:768`, `decode.go:611`). This needs a mutable interface
  borrow of a `MutValue`'s place, which is a soundness question of its
  own, for a later plan (M106 records it as an open question).
* In-place-or-new across function boundaries (mapstructure's
  `decodeMap`). One option is to pass the anchor and the flag along.
  Deferred until mapstructure's other blockers are gone.
* A cloning `SetMapIndexFrom` for B7, by corpus need.
