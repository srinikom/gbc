# 0058 — Nil-able references: methods on nil pointers

Status: implemented (M87, 2026-12-05; accepted under the human's
delegation the same day): decisions 1 and 3 in T1, 2 and 4 in T2;
decision 5 keeps interfaces holding a nil `*T` out of scope. Plan:
M87-nilable-receivers. The human decided (2026-12-05, progress
M61-translator-corpus-gaps "Decisions"): nil receivers (0043 decision 4)
get a nil-able receiver form; until it ships such code stays rejected.
Builds on 0001 (references are never nil), 0005 (interfaces), 0006
(method values), 0016 (translator; M37's nil-able box parameters),
0043 decision 4 (nil comparisons of references).

## Motivation

Go calls a method on a nil pointer, and code relies on it:

```go
func (c *Color) Equals(c2 *Color) bool {
	if c == nil && c2 == nil { return true }
	if c == nil || c2 == nil { return false }
	return len(c.params) == len(c2.params) // ...
}
```

(fatih/color, google/shlex `Token.Equal`, Masterminds/semver
`Version.Equal`, mapstructure `Error.WrappedErrors`; stdlib `go/ast`
`(*CommentGroup).Text`, `net/url` `(*Userinfo).String`, ...). GBC lowers a
pointer receiver to `ref[T]`/`mut[T]`, which is never nil (0001), so
the translator rejects the comparison ("the receiver c is compared with
nil", 0043 decision 4) and a call on a nil pointer panics while
borrowing the receiver.

The parameters of such methods have a second, related problem: M37
lowers a pointer parameter compared with nil to `ref[*T]`/`mut[*T]`, a
borrow of the caller's box *variable*. A caller that holds a `&local`,
a `ref[T]` or `nil` has no box variable to lend, so `label(&x)` and
`label(nil)` are rejected (progress M61 Blockers, pinned by
testdata/translate/fail/nilarg.go).

## Decisions

1. **A nil-able reference type: `ref[T, nil]` and `mut[T, nil]`.** A
   shared (exclusive) borrow of a `T` that may be nil: Rust's
   `Option<&T>` (`Option<&mut T>`) with Go's nil. Same representation as
   `ref[T]` (a pointer; nil is the null pointer), same loans and
   lifetime rules (elided lifetime only). It is allowed as the type of
   a method receiver, a parameter and a local variable, never as a
   result, a field, an element, a type argument or inside a function
   type's parameters, and `T` must be a struct type: a nil-able
   reference never reaches a place GBC cannot check (decision 3). The
   spelling follows `ref[I, sync]` (0048): the second argument is a
   keyword, not a lifetime.

   Conversions (implicit, at assignment, argument passing and receiver
   binding):

   | From | To `ref[T, nil]` | To `mut[T, nil]` |
   |---|---|---|
   | `nil` | the nil reference | the nil reference |
   | `ref[T]`, `mut[T]` | yes | `mut[T]` only (reborrow) |
   | `ref[*T]`, `mut[*T]` (a borrow of a box variable) | the box's pointee, nil when the box is nil | `mut[*T]` only |
   | `ref[T, nil]`, `mut[T, nil]` | yes | `mut[T, nil]` only (reborrow) |
   | a `*T` box, as a method receiver | the pointee, nil when the box is nil (no nil check) | the same, exclusively |
   | a `T` value or place, as a method receiver | `&x` | `mut(x)` |

   A nil-able reference converts back to `ref[T]`/`mut[T]` only where
   the nil test dominates (decision 3): passing a tested `c` to a
   `ref[T]` parameter, calling an ordinary method on it.

   Comparisons: `r == nil`, `r != nil`, and `r1 == r2` between two
   nil-able references of the same `T` (pointer identity, as Go compares
   pointers). Nothing else reads the reference itself.

2. **Methods whose body compares the receiver with nil get a nil-able
   receiver.** `func (c ref[T, nil]) M()` (`mut[T, nil]` when the
   method writes through it). Callers call it on anything an ordinary
   method takes, plus a nil box: `p.M()` with `p` a nil `*T` binds a nil
   receiver instead of panicking. The method set is unchanged: a nil-able
   receiver method is a `ref` (`mut`) method for interfaces (0005) and
   method values (0006); a borrowing method value `p.M` of a nil box
   captures the nil receiver. Calls of ordinary methods on a nil pointer
   keep Go's nil-dereference panic (GBC panics when it borrows the
   receiver; Go panics at the first field access, so side effects before
   it differ only in programs that panic).

   The translator infers it (no directive): a pointer receiver compared
   with nil in its method's body, `c == nil`, `c != nil`, `nil == c` or
   `c == other` with `other` also nil-able. GBC syntax writes the
   receiver type directly.

3. **The nil test must dominate every use through the reference
   (checked, compile time).** A new IR pass (`internal/borrow`,
   `nilable.go`) runs a forward must-analysis per function: a nil-able
   local `r` is *known non-nil* on the edge where `r != nil` holds (the
   false edge of `r == nil`, `!(r == nil)`, the right operand of `r ==
   nil ||` and `r != nil &&`, after `if r == nil { return }`), and at
   joins only when every predecessor knows it. Every dereference through
   a nil-able reference (a field access, `*r`, an ordinary method call,
   a conversion to `ref[T]`/`mut[T]`, a borrowed interface made from it)
   and every other use of its value (printing it, storing it) needs `r`
   known non-nil there; otherwise:

   > error[borrow]: c may be nil here: test it first (if c == nil { return ... })

   The fact is killed by anything that may change `r`: an assignment to
   `r`, an exclusive borrow of `r` (`mut(r)`, a closure that assigns it),
   moving it. It is not transferred from a copy: testing `q := r` says
   nothing about `r` (copy propagation goes forward only: after `q := r`
   with `r` known non-nil, `q` is too). A closure literal or method
   value capturing `r` by shared borrow while `r` is known non-nil sees
   it known non-nil in its body (the shared loan forbids writes to `r`
   while the closure lives); a closure capturing it exclusively, an
   owning closure capturing it from an untested point, and a closure
   created at several points not all tested, see it as maybe nil and
   must test it themselves. A goroutine closure (`wg.Go`) follows the
   same rule (its captures are fixed when it starts).

   As defence in depth codegen also emits Go's nil check on every
   dereference of a nil-able reference (the same check as a box
   dereference): if the analysis were wrong, the program panics with
   Go's message instead of reading through a null pointer.

4. **M37's nil-able parameters become nil-able references.** A pointer
   parameter compared with nil (and not folded by 0043 decision 4) is
   lowered to `ref[T, nil]`/`mut[T, nil]` instead of `ref[*T]`/
   `mut[*T]`. Its callers pass `&x`, a reference, `nil`, or a box
   (`&p`/`mut(p)`, decision 1's box-variable row), which fixes the
   M61 bug: `label(&x)` and `label(nil)` translate. A parameter that is
   dereferenced before any nil test is now rejected by decision 3 where
   M37 accepted it and panicked at run time when nil (Go panics too); the
   corpus and fixtures are re-run to measure it (milestone acceptance).
   Amendment (maintenance fix, 2026-12-11): a pointer parameter the
   body never uses is nil-able too when its function is called only by
   name (not a method, not a function value), so a nil argument is lent
   as the nil box instead of a dereference that panicked where Go does
   not (`testdata/run/nil_unused_params.go`).

5. **Interfaces holding a nil `*T` stay as today.** GBC converts a nil
   box to a nil interface (a known divergence: `var i I = p` with `p ==
   nil` gives `i == nil`, Go's `i != nil`); calling a method on it panics
   with the nil dereference message, also for a nil-able method. Go's
   behaviour needs an interface value with a null data pointer and a
   type, which every interface operation (type assertions lending
   `ref[T]`, `fmt`, equality, `clone`, `reflect`, destruction) would have
   to handle: a separate soundness-sensitive change, recorded for a
   later plan.

## Examples

Accepted (GBC syntax; the translator writes the same from Go):

```go
func (c ref[Color, nil]) Equals(c2 ref[Color, nil]) bool {
	if c == nil && c2 == nil { return true }
	if c == nil || c2 == nil { return false }
	return len(c.params) == len(c2.params)
}

func (v ref[Version, nil]) Equal(o ref[Version, nil]) bool {
	if v == o { return true }
	if v == nil || o == nil { return false }
	return v.Compare(o) == 0 // o converts to ref[Version]: tested
}

func (t ref[Tree, nil]) Len() int {
	if t == nil { return 0 }
	return 1 + t.left.Len() + t.right.Len() // *Tree fields: nil-able receivers
}

func main() {
	var p *Color
	x := Color{}
	fmt.Println(p.Equals(nil), x.Equals(&p), label(&x), label(nil)) // &p: the box's pointee or nil
}
```

Rejected:

```go
func (c ref[C, nil]) A() int { n := c.n; if c == nil { return 0 }; return n } // c may be nil here
func (c ref[C, nil]) B() int { d := c; if d != nil { return c.n }; return 0 } // c may be nil here (a copy was tested)
func (c mut[C, nil]) D(o ref[C, nil]) int {
	if c == nil { return 0 }
	c = o                                    // assignment after the test
	return c.n                               // c may be nil here
}
func (c ref[C, nil]) E() func() int {
	return &func() int { return c.n }        // c may be nil here (untested capture)
}
func (c ref[C, nil]) F() int { return plain(c) } // c may be nil here (ref[C] parameter)
func (c ref[C, nil]) G() { fmt.Println(c) }      // c may be nil here (printing it)
type S struct{ r ref[C, nil] }                   // a nil-able reference can only be a receiver, parameter or local variable
func H() ref[C, nil] { return nil }              // (same)
```

## Ownership invariants

* A nil-able reference holds the same loans as the borrow it was made
  from; nil holds none. Conversions never extend a loan.
* No read or write through a nil-able reference happens unless the
  analysis proved it non-nil on every path (decision 3), and codegen
  checks it again at run time.
* A nil-able reference is only ever a parameter, receiver or local of
  one function: it never escapes into data structures, results or
  function types, so the analysis sees every use.

## Compatibility impact

* Go programs whose methods test a nil receiver translate and behave as
  Go, including calls on nil pointers, nil `*T` fields and method
  values.
* Pointer parameters compared with nil accept `&x`, references and
  `nil` from callers (previously rejected); a parameter dereferenced
  before its nil test is newly rejected (decision 4).
* Interfaces holding a nil `*T` keep the existing divergence (decision 5).
* GBC syntax gains `ref[T, nil]`, `mut[T, nil]`.

## Unresolved questions

* Interfaces holding a nil `*T` (decision 5): a later plan.
* Nil-able locals for pointer traversals (`for n := l.head; n != nil;
  n = n.next`) and nil-able results/fields: the type exists, but the
  translator does not infer them yet (0016 "Unresolved questions").
