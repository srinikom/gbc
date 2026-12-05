# 0044 — Consuming receivers, owning method values and borrow conversions in Go source

Status: accepted (delegated by the human, 2026-12-05). Plan:
M57-consuming-receivers. Builds on 0040 (Go source mode, `//gbc:recv`
M48), 0006 (method values), 0005 (interfaces), 0010 (goroutines) and
0014 (sort). Amends 0040's list of "constructs Go input cannot state".

## Motivation

Three GBC constructs have no Go form (docs/limitations.md, M53 T6):

1. A **consuming value receiver**. In Go input a non-Copy value receiver
   is always borrowed (`ref[T]`, or `mut[T]` for a named slice that
   writes elements) and `//gbc:recv` takes only `ref` or `mut`. A
   builder's `Build`, a handle's `Close` returning the resource, or
   `go c.Report(done)` of a value-receiver method cannot be written:

   ```go
   func (c Counter) Report(done chan<- string) { done <- c.name }
   go c.Report(done)
   // cannot translate: go statement: method Report borrows its receiver c;
   // the goroutine may outlive it
   ```

2. An **owning method value**. `return t.Len` is rejected ("t.Len would
   be an owning method value, which Go input cannot write"), although
   the translator already makes a function-typed result an owning
   closure `*func() int` and an escaping function literal `&func`.

3. A **conversion of a borrow to a named type** with the same underlying
   type. Go's `sort.Sort(byAge(people))`, `people` a `[]P`, copies the
   slice header and shares the elements; GBC's conversion moves
   `people`, so the later `fmt.Println(people)` is "used after it was
   moved" and the advice is to declare `people` as a `byAge`. GBC has no
   way to view a `mut[[]P]` as a `mut[byAge]`.

## Decisions

1. **`//gbc:recv own`** pins a value receiver owned: the method lowers
   to GBC's by-value receiver `func (c Counter) M()`, which moves (or,
   for a Copy type, copies) the receiver. No inference from the body: a
   method whose body moves its receiver keeps a borrowed receiver and
   GBC's "cannot move out of" error, to which the translator adds the
   advice "add //gbc:recv own above M". Inferring it would change every
   caller from a borrow into a move when the body changes, which is the
   reason pins exist (0040 decision 4). Allowed only on a method with a
   value receiver (`func (c T) M()`): Go's pointer receiver shares the
   caller's value, which a move would not match ("//gbc:recv own needs
   a value receiver"). On a Copy receiver type it changes nothing (GBC
   already passes a copy) and is accepted.

2. **Calls of a consuming method move the receiver**: `v.M()` moves `v`
   (copies a Copy `v`). Go copies `v`; a later use of `v` in GBC is "use
   of moved value", a rejection, never a silent difference (as
   `//gbc:move`: "no (stricter)"). A receiver reached through a pointer
   (`p.M()`, `p *T`) moves out of `*p`: allowed for an owned box,
   rejected through a borrow (GBC's "cannot move out of", with the
   translator's copy advice).

3. **Interfaces**: an interface call borrows its receiver (0005), so a
   consuming method cannot implement an interface method. GBC rejects
   the conversion of such a type to the interface; the translator
   rewrites GBC's advice ("use a ref[T] or mut[T] receiver") into Go
   words: "Doc.Consume consumes its receiver (//gbc:recv own); an
   interface call borrows it". `//gbc:recv own` is not allowed on an
   interface method.

4. **Owning method values are inferred from escape**, like function
   literals (`escapingLit`, 0040): a method value `x.M` that outlives its
   statement (returned, stored in a field, element, map entry or
   package-level variable, sent, appended, assigned to a variable that
   escapes, passed to a standard-library `*func` parameter) becomes
   `&x.M`, which moves `x` into the closure (copies a Copy `x`). No
   directive: the position decides, as for closures. A method value of
   a consuming method (decision 1) has no form: GBC rejects it, borrowing
   or owning, since every call would consume the receiver (a closure
   callable once has no GBC type); the translator words it ("every call
   of a method value would consume it; call the method directly").
   *(Revised in T4: the accepted design said such a method value is
   always owning; GBC rejects `&x.M` of a by-value receiver of a
   non-Copy type, which is sound, so the rule became a rejection.)*

   Go's semantics differ by receiver kind:
   * value receiver: Go copies `x` when the method value is created; GBC
     copies or moves it, so it matches (a later use of a moved `x` is
     rejected);
   * pointer receiver, non-Copy `x`: Go shares `x`; GBC moves it, so a
     later use of `x` is rejected and the closure is the only user;
   * pointer receiver, Copy `x`: Go shares `x`, GBC copies it. Like a
     captured Copy variable of an owning closure (capturecopy.go), this
     is rejected when it could be observed: when the method writes its
     receiver (a `mut` receiver) or `x` is written after the method
     value is created, and `x` is also used after it (later in the
     source, or in another iteration of a loop around the method value
     that does not declare `x`).

5. **`go v.M(args)` of a method with a value receiver** in Go (and
   `go f(args)` of a local closure, which the goroutine takes: the
   closure becomes owning, its Copy captures checked as for any owning
   closure): Go
   evaluates (copies) the receiver at the `go` statement. A consuming
   method's call already moves it (`go v.M(args)` as written). For a
   borrowed value receiver, the translator writes `go (&v.M)(args)`: the
   goroutine owns a copy (Copy `v`) or `v` itself (moved; a later use is
   rejected). Pointer receivers keep today's rejection ("method M borrows
   its receiver v; the goroutine may outlive it"): Go shares `*v` with
   the goroutine, which only `//gbc:shared sync` expresses.

6. **Borrow conversions (GBC syntax)**: `ref[T](r)` and `mut[T](r)`
   convert a reference `r` of type `ref[S]` or `mut[S]` (for `mut[T]`,
   only `mut[S]`) to a reference to `T`, when `S` and `T` have identical
   underlying types and neither is an interface, a type parameter or a
   borrowing type. The operand is lowered as a call argument of its own
   type: a `mut` variable is reborrowed (`mut[T](m)` twice in a row is
   fine, using `m` while the result is live is not), a `mut` operand of
   `ref[T]` is reborrowed shared. The result borrows exactly what that
   operand borrows. It is a pointer cast in C; `S` and `T` have one
   layout.

7. **The translator uses borrow conversions for named slice
   conversions** that only lend: `T(x)`, `x` an owned slice place
   (variable, field, element) whose type has the same underlying slice
   type as `T`, passed to a borrowed parameter (`mut[sort.Interface]` of
   `sort.Sort`, a borrowed interface, a `ref`/`mut` parameter) or
   called as the receiver of a borrowed-receiver method, becomes
   `mut[T](mut(x))` or `ref[T](&x)`. Go's conversion copies the header
   and shares the elements; GBC lends the original. They agree because
   nothing the translator emits can change the header through the
   borrow: value receivers of a named slice type are `ref`, or `mut`
   only when they write elements (they cannot assign the receiver
   variable through it, which GBC rejects for a `mut` receiver used as a
   value), and parameters of a named slice type are views. Other
   conversions keep moving (a stored `b := byAge(people)` still moves
   `people`, with today's advice).

   Rejected alternative: lowering `sort.Sort(byAge(people))` to a move
   and a restore (`t := byAge(people); sort.Sort(mut(t)); people =
   []P(t)`): if `Less` panics and the panic is recovered, Go's `people`
   still holds the slice and GBC's would be moved-from.

8. **`sort.Reverse` stays out**: `sort.Reverse(byAge(people))` returns an
   owned `sort.Interface` wrapping its argument; with a borrowed argument
   the wrapper would be an interface holding a reference, which GBC
   interfaces cannot hold ("interfaces never hold references"). It needs
   a borrowing interface value (a separate design), so it stays listed
   as missing.

## Accepted examples (Go)

```go
type Builder struct{ parts []string }

func (b *Builder) Add(s string) { b.parts = append(b.parts, s) }

// Build consumes the builder.
//
//gbc:recv own
func (b Builder) Build() string { return strings.Join(b.parts, "+") }

b := Builder{}
b.Add("a")
fmt.Println(b.Build()) // b moves into Build

func lenOf(t T) func() int { return t.Len } // -> return &t.Len

go c.Report(done) // value receiver: go (&c.Report)(done)

people := []P{{"a", 3}, {"b", 1}}
sort.Sort(byAge(people)) // -> sort.Sort(mut[byAge](mut(people)))
fmt.Println(people)
```

GBC syntax:

```go
func sortPeople(people mut[[]P]) { sort.Sort(mut[byAge](people)) }
```

## Rejected examples

```go
b.Build()
b.Add("x") // use of moved value: b

//gbc:recv own
func (b *Builder) Reset() {} // //gbc:recv own needs a value receiver

var c Consumer = doc // Doc.Consume consumes its receiver (//gbc:recv own); an interface call borrows it

n := Counter{}
f := n.Inc   // pointer receiver, Copy n
keep(f)      // f escapes: &n.Inc copies n
fmt.Println(n.N) // rejected: Go's f would share n

go c.Bump() // pointer receiver: still rejected
```

GBC syntax:

```go
mut[byAge](&people)      // a shared borrow does not become mutable
ref[Other](&people)      // Other's underlying type differs
ref[byAge](s)            // s a ref[Shower]: interfaces do not convert
r := mut[byAge](mut(people))
fmt.Println(people)      // people is still borrowed mutably by r
r.Swap(0, 1)
```

## Ownership invariants

* A borrow conversion never changes a loan: the result's loan set is the
  operand's, and the operand (a `mut` reference) is consumed, so
  uniqueness is preserved. Shared does not become mutable.
* A consuming receiver is an owned parameter: every caller-side rule of
  owned parameters applies (moves out of borrows rejected, a moved value
  unusable).
* An owning method value is an owning closure over its receiver: 0004's
  Send/Sync and drop rules apply unchanged; the receiver is dropped with
  the closure.
* No rejection is weakened: the new accepted programs were type errors
  (borrow conversions, `//gbc:recv own`) or translator rejections
  (owning method values, `go v.M()` of value receivers).

## Compatibility impact

* New directive argument `own` for `//gbc:recv`; existing pins unchanged.
* Go programs that were rejected now translate: `return t.Len`, `go
  v.M(...)` of value receivers, `sort.Sort(byAge(people))`.
* GBC syntax gains `ref[T](r)` / `mut[T](r)` conversions; no existing
  program changes meaning.
* Difference from Go (class 2 of 0040): none silent. Moves where Go copies
  are rejected at a later use; the Copy-receiver sharing case is
  rejected.

## Unresolved questions

* Borrow conversions between named struct or map types with the same
  underlying type: allowed by decision 6 in GBC syntax, not used by the
  translator (Go's struct conversion copies the value; lending would
  differ when the callee writes).
* `go v.M()` of a pointer-receiver method on a Copy `v` whose later
  uses could be checked like decision 4: left rejected.

## Implementation notes

* T1 (borrow conversions): `internal/types/call.go` `borrowConversion`
  (type rule and messages); `internal/ir/lower_expr.go` lowers the
  operand with `argTo` (implicit reborrow); the `conv` builtin carries
  the operand's loans to its result like any builtin (`internal/borrow`
  unchanged); `internal/codegen` casts the pointer. Fixtures:
  `testdata/gbcsyntax/run/borrow_conversion.go`,
  `testdata/gbcsyntax/fail/borrow_conversion.go` (the source used,
  written or moved while the result is live, the result returned or
  outliving its source, a reborrowed `mut` parameter written) and
  `borrow_conversion_types.go` (each type-rule rejection).
* T2 (translator): `internal/translate/lendconv.go`. The effect of
  `x` in a lending conversion is the effect of the conversion in its
  context (`argEffect`), so a named slice receiver converted and
  passed to `sort.Sort` becomes `mut` (`func (s mut[byName])
  SortByAge() { sort.Sort(mut[byAge](s)) }`); a slice parameter (not a
  receiver) converted so keeps its owned mode, since a view has no
  header to lend. Arguments are rewritten in `adaptArg` (borrowed
  parameter modes), receivers in `genCall` (`lendReceiver`). Fixtures:
  `testdata/run/lend_conversion.go` (gocompat, including a `Less` that
  panics and is recovered: `people` stays partly sorted and usable, as
  in Go), `testdata/translate/lend_conversion.go`,
  `testdata/translate/fail/named_conversion_move.go` (a stored
  conversion still moves, with the old advice).
* T3 (`//gbc:recv own`): `internal/directive` accepts `own` on value
  receivers only; `internal/translate/pins.go` pins the receiver
  owned, so `genSignatures` leaves `func (b Builder)` as written;
  `recvown.go` `consumesRecv` makes a call's receiver variable escape
  (`modes.go`; not through a pointer or out of a field, where GBC
  reports the move out of a place with the copy advice); `gohints.go`
  rewrites GBC's interface error; `translate.go` adds the
  `//gbc:recv own` advice to a move or clone failure rooted at a
  borrowed value receiver. Fixtures: `testdata/run/recv_own.go`
  (gocompat: `Build`, `Into`, through a box, `go c.Report(done)`, a
  Copy receiver), `recv_own_drop.go` (destructor order: consumed,
  moved on, early return, panic), `testdata/fail/recv_own.go`,
  `recv_own_iface.go`, `recv_move.go` (converted from
  `gbcsyntax/fail/recv_move.go`), `testdata/translate/fail/
  recv_own_advice.go` and `directives_bad.go`. `gbcsyntax/run/
  cleanup_paths` converted to `testdata/run/cleanup_paths.go`.
* T4 (owning method values): `internal/translate/ownmethodvalues.go`.
  `genTypes` wraps an escaping method value (`escapingLit`, now taking
  any expression) as `&x.M` after `checkMethodValueCopy` (run during
  generation, when the modes are known); `genCall` rewrites `go v.M()`
  of a borrowed value receiver as `go (&v.M)()`; `modes.go` makes the
  receiver of such a `go` call, and `f` in `go f()`, escape. The
  existing effect of a non-called method value (escape) already made
  the receiver owned. Fixtures: `testdata/run/owning_method_values.go`
  (gocompat), `testdata/run/conc_scoped.go` (gocompat, converted from
  `gbcsyntax/run/conc_scoped.go`; its racy `i` capture made a
  per-iteration `j := i`, and the `mut(sums[:])` chunking moved into a
  helper whose parameter is inferred `mutview`), `testdata/fail/
  owning_method_values.go` (moved receivers), `owning_method_values_
  types.go` (consuming method value, `go` of a pointer receiver),
  `testdata/translate/fail/method_value_copy.go` (Copy receivers: a
  later read, a loop, a later write; a read-only case accepted) and
  `method_value_pointer.go` (the former `go_advice_types.go` case: an
  escaping `c.Inc` of a pointer parameter takes the caller's box).
  Found, not fixed: calling `g()` for `g` ranging over a slice of
  owning closures is rejected ("cannot call *g through a shared
  reference"); index the slice instead.
