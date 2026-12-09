# 0071 — The rest of package maps

Status: implemented (M95, 2026-12-09; accepted under the human's
delegation 2026-12-08). Plan: M95-maps-rest. Builds
on 0014 (standard library), 0034 decision 6 (map iterators), 0058
(borrowed function types), 0066 decision 8 (`slices.Clone` as the
`clone` built-in).

## Motivation

M38 shipped `maps.Keys`, `Values`, `All`, `Collect` and `Equal`; 0014
said "the rest of the package is M41", and M41 dropped `maps` as done
in M38. So `Clone`, `Copy`, `Insert`, `DeleteFunc` and `EqualFunc`
were never planned. `maps.Clone` is the usual way to hand a copy of a
locked map to a caller (Part 1 of the blog series, M73's corpus), and
a Go program using it fails with "maps.Clone is not provided by GBC's
package maps".

## Decisions

### 1. Clone is the clone built-in

`maps.Clone(m)` is `clone(m)`, as `slices.Clone(s)` is `clone(s)`
(0066 decision 8): an owned copy of the map. The value type must be
cloneable; a non-cloneable value type (a mutex, a file, a type with a
destructor) is a compile error naming it, the same error `clone`
gives. The argument is borrowed (`ref[map[K]V]`); the result is owned.
A nil map clones to a nil map (Go: "Clone returns nil if m is nil").

Divergence (class 2, as `slices.Clone`): Go's `Clone` is shallow, so
pointer values are shared between the two maps; GBC's copy owns its
values, so a pointer value is a new box. A program that writes through
a value of one map and reads it through the other sees different
results. `-explain` lists the call site, as for `slices.Clone`.

### 2. Copy clones the values it stores

`maps.Copy(dst, src)` borrows `dst` mutably and `src` shared, and
stores a clone of each value of `src` in `dst` (keys are basic types,
always cloneable). Same cloneable rule and same divergence as Clone.
`maps.Copy(m, m)` is rejected by the borrow checker (one writer), where
Go makes it a no-op; this is the existing rule for any `mut`/`ref` pair
of one value and is not relaxed.

### 3. Insert takes ownership of the yielded pairs

`maps.Insert(m, seq)` borrows `m` mutably and moves each yielded pair
in, as `Collect` does. Given an iterator that yields borrowed values
(`maps.All(&other)` over non-Copy values) the checker picks an
unexported `insertRef` variant that clones each value, as `collectRef`
does for `Collect`.

### 4. DeleteFunc and EqualFunc lend the values to the callback

`maps.DeleteFunc(m, del)` borrows `m` mutably; `del` receives the key
(a copy) and the value as a shared borrow (`func(K, ref[V]) bool`); for
a copyable value type the checker picks a `deleteFuncCopy` variant that
passes the value, as Go does. The library first collects the keys to
delete, then deletes them, so no value is removed while it is lent.
The callback cannot reach `m`: it is mutably borrowed for the call.

`maps.EqualFunc(m1, m2, eq)` borrows both maps shared; `eq` receives
both values as shared borrows, or by value for copyable types
(`equalFuncCopy`).

Go programs keep Go's callback types; the translator maps them to the
borrowed parameter modes as it does for `slices.SortFunc` and
`slices.ContainsFunc` (0058).

### 5. Library form

The functions are added to `stdlib/_src/maps/maps.go` (GBC syntax;
M53 T3 kept `maps` in GBC syntax because its iterators lend
`ref[V]`). The variant selection extends the existing `xCopy`/`xRef`
mechanism.

Implementation (M95 T1): `Copy` and `insertRef` take
`V interface{ cloneable }` and call `clone` on it. 0039 leaves open
whether `clone` applies to such a type parameter; the checker allows it
in the standard library only (every type argument is checked to be
cloneable at the call), and user generic code keeps 0039's rule
(`gbcsyntax/fail/maps_rest_types.go`). The `xRef` variant is picked by
the iterator argument wherever it is (`Insert`'s second). `Clone` is
also declared in the package (`clone(*m)`) so its signature is listed;
calls never reach it. A non-map argument of `maps.Clone` is rejected
("cannot use xs (type []int) as a map in argument to maps.Clone").

Go programs (M95 T2): a Go callback over slice values
(`func(k string, xs []int) bool`) reaches the translator's callback
repair as other callbacks do: type inference no longer reads a `ref[V]`
parameter against a slice argument as a borrow of its elements, so the
mismatch is reported as an argument type ("cannot use func literal ...
as type func(string, ref[[]int]) bool") and the literal gets borrowed
parameters (0058). `-explain` lists `maps.Clone`, `maps.Copy` and
`maps.Insert(m, maps.All(x))` calls whose values hold a pointer, slice,
map or interface (Go shares what they point to); calls over basic,
string or plain struct values are not listed.

## Ownership invariants

* No function hands out a borrow of a map value that outlives the call.
* Every value stored by `Copy` and `Insert` is owned by the map
  afterwards (moved in or cloned); nothing is shared between two maps.
* `DeleteFunc` never destroys a value while the callback holds a
  borrow of it.

## Examples

Accepted:

```go
func (s *Stats) Get() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.hits)
}

maps.Copy(dst, src)
maps.Insert(m, maps.All(other))
maps.DeleteFunc(m, func(k string, v int) bool { return v == 0 })
same := maps.EqualFunc(a, b, func(x, y []int) bool { return slices.Equal(x, y) })
```

Rejected:

```go
maps.Clone(locks)       // map[string]sync.Mutex: values are not cloneable
maps.Copy(m, m)         // m borrowed mutably and shared at once
maps.DeleteFunc(m, func(k string, v int) bool {
	delete(m, "x") // m is mutably borrowed by DeleteFunc
	return false
})
```

## Compatibility

Go programs that use these functions and are accepted print what Go
prints, except for the class 2 divergence of Clone and Copy on pointer
values (decisions 1-2), which `-explain` reports.

## Unresolved

* `Clone`/`Copy` of maps whose values are borrowing structs (0052):
  rejected as not cloneable for now.
