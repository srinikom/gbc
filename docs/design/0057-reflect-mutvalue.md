# 0057 — Public reflect setters through an affine MutValue

Status: implemented (M64, 2026-12-05: T1 the library and reflection
data, T2 the translator rule; docs/ecosystem.md "M64 re-run" for what
still blocks the corpus decoders); accepted (delegated by the human,
2026-12-05). The human chose
option (a) of 0038 amendment A4 (2026-12-05): an affine `MutValue`
made from a mutable borrow; this document records the rest under the
delegation. Plan: M64-reflect-setters. Builds on 0005 (interfaces and
`any`), 0008 (lifetimes), 0038 (type descriptors, reflect; A2 the
read-only `Value`, A3 json's write path), 0044 (consuming receivers),
0054 (empty slices).

## Motivation

Go's `Value.Set*`, `New`, `MakeMap`, `MakeSlice`, `Zero` and
`SetMapIndex` (about 140 uses in toml, yaml.v3 and mapstructure, 0038
amendment table) need a mutable reflection handle. GBC's `Value[a]` is
a Copy shared borrow (0038 A2) and must stay read-only: a Copy handle
that could write lets two copies alias one mutable place
(`e := v.Index(0); v.Set(other)` frees the slice `e` points into).
json and xml already write through package-private externs over
`mut[any]` (0038 A3), reborrowing per step; this design makes that
write path public with the same rules.

## Decisions

1. **`MutValue[a]`: an exclusive borrow, affine.**

   ```go
   type MutValue[a lifetime] struct{ v mut[any, a]; flag int }
   func MutValueOf[a lifetime](i mut[any, a]) MutValue[a]
   ```

   A `MutValue` holds a `mut[any, a]`, so it is not Copy: assigning it
   moves it, and the borrow checker's rules for `mut` apply to it as to
   any borrowing struct (0008). `MutValueOf(mut(x))` borrows `x`
   exclusively for `a`: `x` cannot be read, written, moved or dropped
   while the `MutValue` or anything made from it is live.

2. **`MutValueOf` is Go's `reflect.ValueOf(&x)`.** Go only sets through
   a pointer, so the `MutValue` it returns stands for the pointer: Kind
   `Pointer`, `IsNil` false, `Type()` is `*T`, and `Elem()` is `x`
   itself, addressable and settable. GBC has no `*T` descriptor for an
   arbitrary `T`; `Type` gains a pointer-level count (`Type{p, ptr}`),
   so `TypeOf`-style queries on it (`Kind`, `Elem`, `String`, `Name`,
   `PkgPath`, `Size`, `Equal`) answer as Go's `*T` does. As for json,
   `mut(a)` of an `any` variable lends the value `a` holds, not the
   variable: a nil `a` gives the invalid `MutValue` and a non-nil one
   is navigated in place (Go could replace the interface; 0038 A3).

3. **Navigation consumes; `Reborrow` keeps the parent.** `Elem`,
   `Field`, `FieldByName` and `Index` take the `MutValue` by value and
   return a `MutValue[a]` of the place inside, so chains
   (`reflect.MutValueOf(mut(x)).Elem().Field(0)`) keep the original
   lifetime. To navigate and keep the parent usable, reborrow first:

   ```go
   func (v mut[MutValue[a]]) Reborrow() MutValue // borrows v
   ```

   The result borrows `v` exclusively: `v` is unusable until the result
   (and everything made from it) is dead, as with Rust's `&mut *v`. So
   at most one usable path to a place exists at any time. The
   alternative, navigation through a `mut` receiver returning a
   reborrow, was rejected: a chain stored in a variable would borrow a
   temporary ("temporary value dropped while borrowed").

4. **Reads.** `MutValue` has the read methods of `Value` on a `ref`
   receiver (`Kind`, `Type`, `IsValid`, `IsNil`, `IsZero`, `Len`,
   `Cap`, `NumField`, `Int`, `Uint`, `Float`, `Bool`, `String`,
   `Interface`, `CanSet`, `CanAddr`, `CanInterface`, `MapIndex`,
   `OverflowInt`, `OverflowUint`, `OverflowFloat`) and

   ```go
   func (v ref[MutValue[a]]) Value() Value // borrows v (shared)
   ```

   for everything else; results borrow `v` shared (Interface returns a
   `ref[any]` borrowing `v`), so no setter can run while one is live.
   `MapIndex` returns a read-only `Value`: Go's map elements are not
   addressable, and `SetMapIndex` writes entries.

5. **Settability follows Go**, tracked in `flag`: the `Elem` of the
   pointer `MutValueOf` made, and of any non-nil box, is addressable;
   `Field` of an addressable struct and `Index` of an addressable array
   are addressable; `Index` of a slice always is; `Elem` of an
   interface is not. Values reached through an unexported field are
   read-only (Go's `flagRO` rules as in `Value`). `CanSet` is
   addressable and not read-only. In addition, anything reached through
   a reference field (`ref`/`mut`, kind `Pointer` with `GBC_RT_REF`)
   is never written (`CanSet` false; Go would allow it): GBC does not
   write through borrows found by reflection. `rc`, `arc`, `cell`,
   mutexes, views and closures stay opaque (0038 A2).

6. **Setters** take a `mut` receiver, check at run time as Go does
   (in Go's order: invalid, read-only, unaddressable, then kind or type,
   with Go's panic messages), and destroy what they overwrite:

   | Setter | GBC signature | Notes |
   |---|---|---|
   | `Set` | `Set(x any)` | `x` is moved in. Its dynamic type must be `v`'s type (`reflect.Set: value of type X is not assignable to type T`); for a box (`*T`) `x` holding a `T` gives the box (Go's `v.Set(reflect.New(t))`); for the empty interface `x` is stored as is, a nil `x` stores nil. A non-empty interface target is refused ("GBC cannot convert to interface type I"). |
   | `SetFrom` | `SetFrom(x Value)` | Go's `v.Set(x)` from a read-only `Value`: the value is cloned (GBC's clone: deep, where Go's assignment shares slices, maps and pointers); a type that cannot be cloned panics. |
   | `SetInt`, `SetUint`, `SetFloat`, `SetBool` | scalars | integer setters truncate to the target's size as Go's do; `SetFloat` rounds to `float32` for a `float32` target |
   | `SetString`, `SetBytes` | `string`, `[]byte` (moved in) | the old string or slice is freed |
   | `SetZero` | | the old value is destroyed (its `Drop` runs) and the zero value stored; needs a creatable type (below) |
   | `SetLen`, `SetCap` | `int` | Go's range checks (`n <= cap`); shrinking destroys the dropped elements; growing within the capacity stores zero elements (needs a creatable element type) |
   | `Append` | `Append(x any)` | Go's `v.Set(reflect.Append(v, reflect.ValueOf(x)))` in place: `x` (of the element type) is moved to the end; the slice may grow (reallocate) — safe because no other path to its elements is live (decision 3) |
   | `SetMapIndex` | `SetMapIndex(key, elem any)` | both moved in; a nil `elem` deletes the entry (Go's zero `Value`); a nil map panics as Go's (`assignment to entry in nil map`); needs no addressability (Go's maps are references), but the read-only and through-a-reference rules apply |

   A setter frees what it replaces through the type's in-place
   destructor (`gbc_rtype.drop`), so owned strings, slices, maps and
   boxes are freed and user `Drop` runs exactly once.

7. **Constructors return owned values.** GBC's owned dynamic value is
   `any`, so:

   ```go
   func New(t Type) any                    // Go's reflect.New(t): an any holding a new zero T (GBC's *T)
   func Zero(t Type) any                   // a zero T (nil for an interface type)
   func MakeSlice(t Type, len, cap int) any
   func MakeMap(t Type) any
   func MakeMapWithSize(t Type, n int) any
   ```

   An owned `any` holding a `T` is exactly what GBC uses for Go's `*T`
   in an interface (0005), so `New` needs no pointer descriptor:
   `n := reflect.New(t); reflect.MutValueOf(mut(n)).Elem()` navigates
   it (Go's `reflect.New(t).Elem()`) and `v.Set(n)` moves it into a
   `T` or a `*T` place. Only **creatable** types are made: the zero
   value is all zero bytes and the type has no user `Drop`
   (`GBC_RT_ZERO`, as json's write path, 0038 A3); otherwise
   "reflect: GBC cannot create a value of type T". `MakeSlice` with
   `len > 0` needs a creatable element type; `MakeMap` always works.
   Reflection data gains the type's own `any` method table
   (`gbc_rtype.vt`) to build these.

8. **Not provided:** `Addr` (a `MutValue` already is the addressable
   place; GBC has no pointer to a borrowed place), `reflect.Append` as
   a function (the `Append` method instead), `Copy`, `Convert`,
   `Method`/`Call`, `MapOf`/`SliceOf`/`PointerTo`, `DeepEqual` (a later
   plan, by corpus need). `MapKeys` stays out (0038).

9. **Go input** (the translator). A Go `reflect.Value` that is set
   becomes a `MutValue`; the rest stays `Value`:
   * Values are grouped by data flow (assignment, parameters and
     results, navigation from a receiver: `Elem`, `Field`,
     `FieldByName`, `Index`, `Indirect`); a group is *mutable* when a
     member receives a setter (`Set*`, `SetMapIndex`, `SetLen`,
     `SetCap`, `SetZero`).
   * In a mutable group, the variables' type is `reflect.MutValue`,
     `reflect.ValueOf(p)` (`p` a pointer, or an interface holding one)
     is `reflect.MutValueOf(p)` with `p` lent mutably (an `any`
     parameter becomes `mut[any]`, as for a json.Unmarshal target),
     navigation on a variable used again is `v.Reborrow().Field(i)`
     (also a variable passed to a function or copied, `w := v`),
     `v = v.Elem()` and `return v.Field(i)` stay moves,
     `v.Set(reflect.ValueOf(e))` is `v.Set(e)` (an owned `any`; `e` is
     copied where Go copies it and the copy is exact, a string or a
     scalar), `v.Set(reflect.Zero(t))` is `v.SetZero()`,
     `v.Set(reflect.Append(v, reflect.ValueOf(e)))` is `v.Append(e)`
     (the same variable or side-effect-free navigation),
     `v.Set(reflect.New(t))`/`MakeSlice`/`MakeMap` pass the owned `any`
     on, `v.SetMapIndex(reflect.ValueOf(k), reflect.ValueOf(e))` is
     `v.SetMapIndex(k, e)` and `reflect.Value{}` as the element is
     `nil` (delete), and `reflect.Indirect` of a settable Value is
     `reflect.IndirectMut`.
   * `v.Set(w)` with `w` a read-only `Value` is `v.SetFrom(w)` only where
     the copy is acknowledged (`//gbc:clone` on the statement, or
     `-clone`, which warns): Go's `Set` shares the slices, maps and
     pointers `w` holds, `SetFrom` copies them, and the static type does
     not tell whether `w` holds any (implemented M64 T2).
   * Shapes outside these are reported by the translator with the
     reason, never translated into something weaker: a setter on a
     Value stored in a field, element or map; a function returning a
     settable Value; `reflect.ValueOf` of a non-pointer that is set; a
     constructor's result navigated and set, or used outside `Set`;
     `reflect.Append` of another Value or of several values; `Set` from
     a Value that is also set; a `SetMapIndex` argument that is not
     `reflect.ValueOf(x)`, `reflect.Value{}` or a constructor; settable
     and read-only Values declared in one declaration
     (testdata/translate/fail/reflect_setters.go).

## Ownership invariants

* **I1 (exclusive).** A `MutValue[a]` is an exclusive borrow of the
  place it reflects: while it (or anything reborrowed or navigated
  from it) is live, no other path to that place is usable — not the
  original variable, not a `Value`, not a second `MutValue`. Navigation
  either consumes its receiver or reborrows it (decision 3), so there
  is never more than one usable `MutValue` per place.
* **I2 (no stale interior).** A setter that frees or reallocates
  storage (`Set` on a slice, string, map or box, `SetLen`, `Append`,
  `SetMapIndex`) runs through a `mut` receiver, so no `MutValue`,
  `Value` or `Interface()` borrow into that storage is live (they all
  borrow the receiver).
* **I3 (read-only stays read-only).** Nothing public writes through a
  `Value` or through a `ref`/`mut` field, and no `MutValue` is made
  from a `Value`.
* **I4 (no uninitialized memory).** Values are created only from all
  zero bytes for creatable types; `Set` moves a complete value of the
  same type (descriptor identity, as type assertions use) and frees the
  `any`'s box without destroying the moved value.
* **I5 (exactly-once destruction).** Every overwritten value is
  destroyed once; every moved-in `any` is consumed (on a panic before
  the move it is dropped by the caller's unwinding as any owned
  argument).

## Accepted examples

```go
//go:build gbc

type T struct {
	N    int
	Name string
	Tags []string
	Next *T
	m    int // unexported
}

var t T
v := reflect.MutValueOf(mut(t)).Elem()     // Go: reflect.ValueOf(&t).Elem()
v.Reborrow().Field(0).SetInt(7)
v.Reborrow().Field(1).SetString("bob")
tags := v.Reborrow().Field(2)
tags.Append("a")
tags.Append("b")
tags.Reborrow().Index(0).SetString("z")    // frees "a"
n := reflect.New(reflect.TypeOf(&t))       // an owned any holding a zero T
reflect.MutValueOf(mut(n)).Elem().Field(0).SetInt(1)
v.Reborrow().Field(3).Set(n)               // t.Next = the new box
fmt.Println(v.Field(4).CanSet())           // false (unexported), Go's answer
fmt.Println(t.N, t.Name, t.Tags, t.Next.N) // 7 bob [z b] 1
```

## Rejected examples

```go
//go:build gbc

v := reflect.MutValueOf(mut(t)).Elem()
f := v.Reborrow().Field(0)
g := v.Reborrow().Field(0)  // error[borrow]: cannot borrow v as mutable more than once at a time
f.SetInt(1)

w := v                      // moves v
v.Reborrow()                // error[move]: use of moved value: v

e := v.Reborrow().Field(2).Index(0)
v.Reborrow().Field(2).SetLen(0) // error[borrow]: v is mutably borrowed (e is used below)
e.SetString("x")

r := v.Value()
v.Reborrow().Field(0).SetInt(2) // error[borrow]: v is borrowed (r is used below)
fmt.Println(r.Field(0).Int())

u := reflect.MutValueOf(mut(t))
fmt.Println(t.N)            // error[borrow]: t is mutably borrowed (u used below)
u.Elem().Field(0).SetInt(3)

func leak() reflect.MutValue[a] { // error[lifetime]: returns a reference to local x
	x := 1
	return reflect.MutValueOf(mut(x))
}

rv := reflect.ValueOf(&t)
rv.Elem().Field(0).SetInt(1) // error: Value has no method SetInt (read-only, 0038 A2)
```

Run-time refusals (panics, as Go's where Go has them):
`v.Field(4).SetInt(1)` ("using value obtained using unexported
field"), `v.Field(0).SetString("x")` ("call of reflect.Value.SetString
on int Value"), `v.Field(0).Set("x")` ("value of type string is not
assignable to type int"), `reflect.New(reflect.TypeOf(&s))` for a type
with a `Drop` or a reference field ("GBC cannot create a value of type
S"), `SetLen(cap+1)` ("slice length out of range in SetLen").

## Compatibility impact

Adds `reflect.MutValue`, `MutValueOf`, the setters and constructors;
`Type` gains an unexported field (its zero value is still the nil
`Type`). `Value`'s API and json/xml/text/template are unchanged (json
and xml keep their package-private write paths: they are the same
operations and are fuzzed; moving them onto `MutValue` would be churn
without a user-visible gain). Programs that link reflect carry two more
pointers per type descriptor (`vt`, `mdel`), and a clone thunk per
cloneable type when they use `SetFrom`.

## Unresolved questions

* Building a value (`New`, `MakeMap`, `MakeSlice`, `Zero`), filling it
  through reflection and storing it into another place, helpers that
  return a settable `Value`, and "in place or new" variables: answered
  by docs/design/0075-reflect-build-then-store.md (M92): each built
  value has one owned anchor, and a store consumes it with
  `MutValue.Take()`; helpers return `MutValue[a]` tied to one
  parameter; in-place-or-new variables get an anchor and a flag
  (implemented in M92 T1-T4).

* `DeepEqual`, `Convert`, type constructors (`SliceOf`, `MapOf`,
  `PointerTo`) and `Method`/`Call`: later plans, by corpus need.
* An `any` variable lent mutably lends its value, so `MutValueOf(mut(a))`
  cannot replace `a` itself (Go's `reflect.ValueOf(&a).Elem().Set(...)`
  on an interface variable): as json (0038 A3). *Partly answered (the
  human, 2026-12-10, 0076 decision 1 (A) "lend the slot"):* `mut(a)` of
  an `any` variable passed as a `mut[any]` argument now lends the
  variable itself (its dynamic type is `any`), and json decodes into it
  as Go does; `MutValueOf` still unwraps it to the dynamic value
  (`mIface`), so a `MutValue` of the variable (Kind `Interface`,
  `Set` replacing it) is still open: a reflect change, not made in
  M80.
* `encoding/binary.Read` into structs belongs with `encoding/binary`
  (M70), which can build on `MutValue`.
