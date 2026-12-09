// Package maps: GBC standard library (docs/design/0014-stdlib.md,
// docs/design/0034-iterators.md decision 6). The iterators borrow the map
// (a ref[map[K]V] argument); keys (basic types) are yielded as copies and
// values are lent as references, except that for copyable values the
// checker picks the unexported xCopy variant, which yields them as values
// as Go does.
// Iteration order is GBC's map order (Go's is random). Collect takes
// ownership of the yielded pairs (its xRef variant clones borrowed values).
package maps

import "iter"

// Keys returns an iterator over the keys of *m. Map keys are basic types
// (scalars and strings), so the keys are yielded as copies, as in Go.
func Keys[K comparable, V any](m ref[map[K]V]) iter.Seq[K] {
	return func(yield func(K) bool) {
		for k := range *m {
			if !yield(clone(k)) {
				return
			}
		}
	}
}

// Values returns an iterator over the values of *m.
func Values[K comparable, V any](m ref[map[K]V]) iter.Seq[ref[V]] {
	return func(yield func(ref[V]) bool) {
		for _, v := range *m {
			if !yield(v) {
				return
			}
		}
	}
}

func valuesCopy[K comparable, V copyable](m ref[map[K]V]) iter.Seq[V] {
	return func(yield func(V) bool) {
		for _, v := range *m {
			if !yield(v) {
				return
			}
		}
	}
}

// All returns an iterator over the key-value pairs of *m: copies of the
// keys and borrows of the values.
func All[K comparable, V any](m ref[map[K]V]) iter.Seq2[K, ref[V]] {
	return func(yield func(K, ref[V]) bool) {
		for k, v := range *m {
			if !yield(clone(k), v) {
				return
			}
		}
	}
}

func allCopy[K comparable, V copyable](m ref[map[K]V]) iter.Seq2[K, V] {
	return func(yield func(K, V) bool) {
		for k, v := range *m {
			if !yield(clone(k), v) {
				return
			}
		}
	}
}

// Collect collects the key-value pairs of seq into a new map.
func Collect[K comparable, V any](seq iter.Seq2[K, V]) map[K]V {
	m := map[K]V{}
	for k, v := range seq {
		m[k] = v
	}
	return m
}

// collectRef collects pairs whose values are borrowed (maps.All of a map
// with non-Copy values), cloning each value.
func collectRef[K comparable, V comparable](seq iter.Seq2[K, ref[V]]) map[K]V {
	m := map[K]V{}
	for k, v := range seq {
		m[k] = clone(*v)
	}
	return m
}

// Equal reports whether *m1 and *m2 have the same keys with equal values.
func Equal[K, V comparable](m1, m2 ref[map[K]V]) bool {
	if len(*m1) != len(*m2) {
		return false
	}
	for k := range *m1 {
		v1, _ := &(*m1)[k]
		v2, ok := &(*m2)[k]
		if !ok || *v1 != *v2 {
			return false
		}
	}
	return true
}

// Clone returns a copy of *m: maps.Clone(m) is the clone built-in (the
// checker routes calls to it, docs/design/0071-maps-rest.md decision 1),
// so the values must be cloneable and are copied deeply, where Go's
// Clone is shallow. A nil map clones to nil.
func Clone[K comparable, V interface{ cloneable }](m ref[map[K]V]) map[K]V {
	return clone(*m)
}

// Copy stores a clone of every key-value pair of *src in *dst (0071
// decision 2; Go stores the values themselves). Copy(&m, &m) is rejected:
// m cannot be borrowed mutably and shared at once.
func Copy[K comparable, V interface{ cloneable }](dst mut[map[K]V], src ref[map[K]V]) {
	for k := range *src {
		(*dst)[clone(k)] = clone((*src)[k])
	}
}

// Insert adds the key-value pairs of seq to *m, taking ownership of the
// yielded values (0071 decision 3).
func Insert[K comparable, V any](m mut[map[K]V], seq iter.Seq2[K, V]) {
	for k, v := range seq {
		(*m)[k] = v
	}
}

// insertRef inserts pairs whose values are borrowed (maps.All of a map
// with non-Copy values), cloning each value.
func insertRef[K comparable, V interface{ cloneable }](m mut[map[K]V], seq iter.Seq2[K, ref[V]]) {
	for k, v := range seq {
		(*m)[k] = clone(*v)
	}
}

// DeleteFunc deletes the pairs of *m for which del returns true. del
// receives a copy of the key and a borrow of the value (0071 decision 4);
// the keys to delete are collected first and deleted after the walk, so
// no value is destroyed while it is lent.
func DeleteFunc[K comparable, V any](m mut[map[K]V], del func(K, ref[V]) bool) {
	var dels []K
	for k := range *m {
		if del(clone(k), &(*m)[k]) {
			dels = append(dels, clone(k))
		}
	}
	for i := range dels {
		delete(*m, clone(dels[i]))
	}
}

func deleteFuncCopy[K comparable, V copyable](m mut[map[K]V], del func(K, V) bool) {
	var dels []K
	for k, v := range *m {
		if del(clone(k), v) {
			dels = append(dels, clone(k))
		}
	}
	for i := range dels {
		delete(*m, clone(dels[i]))
	}
}

// EqualFunc reports whether *m1 and *m2 have the same keys with values
// that eq reports equal. eq receives borrows of the two values (0071
// decision 4).
func EqualFunc[K comparable, V1, V2 any](m1 ref[map[K]V1], m2 ref[map[K]V2], eq func(ref[V1], ref[V2]) bool) bool {
	if len(*m1) != len(*m2) {
		return false
	}
	for k := range *m1 {
		if _, ok := &(*m2)[k]; !ok {
			return false
		}
		if !eq(&(*m1)[k], &(*m2)[k]) {
			return false
		}
	}
	return true
}

func equalFuncCopy[K comparable, V1, V2 copyable](m1 ref[map[K]V1], m2 ref[map[K]V2], eq func(V1, V2) bool) bool {
	if len(*m1) != len(*m2) {
		return false
	}
	for k, v1 := range *m1 {
		v2, ok := (*m2)[k]
		if !ok || !eq(v1, v2) {
			return false
		}
	}
	return true
}
