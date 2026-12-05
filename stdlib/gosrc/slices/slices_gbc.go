//go:build gbc

package slices

import "iter"

// All returns an iterator over the index-element pairs of s.
func All[T any](s view[T]) iter.Seq2[int, ref[T]] {
	return func(yield func(int, ref[T]) bool) {
		for i := range s {
			if !yield(i, &s[i]) {
				return
			}
		}
	}
}

func allCopy[T copyable](s view[T]) iter.Seq2[int, T] {
	return func(yield func(int, T) bool) {
		for i := range s {
			if !yield(i, s[i]) {
				return
			}
		}
	}
}

// Values returns an iterator over the elements of s.
func Values[T any](s view[T]) iter.Seq[ref[T]] {
	return func(yield func(ref[T]) bool) {
		for i := range s {
			if !yield(&s[i]) {
				return
			}
		}
	}
}

func valuesCopy[T copyable](s view[T]) iter.Seq[T] {
	return func(yield func(T) bool) {
		for i := range s {
			if !yield(s[i]) {
				return
			}
		}
	}
}

// Backward returns an iterator over the index-element pairs of s, from
// the last element to the first.
func Backward[T any](s view[T]) iter.Seq2[int, ref[T]] {
	return func(yield func(int, ref[T]) bool) {
		for i := len(s) - 1; i >= 0; i-- {
			if !yield(i, &s[i]) {
				return
			}
		}
	}
}

func backwardCopy[T copyable](s view[T]) iter.Seq2[int, T] {
	return func(yield func(int, T) bool) {
		for i := len(s) - 1; i >= 0; i-- {
			if !yield(i, s[i]) {
				return
			}
		}
	}
}

func collectRef[T comparable](seq iter.Seq[ref[T]]) []T {
	var s []T
	for v := range seq {
		s = append(s, clone(*v))
	}
	return s
}

func sortedRef[T cmp.Ordered](seq iter.Seq[ref[T]]) []T {
	var s []T
	for v := range seq {
		s = append(s, clone(*v))
	}
	Sort(mut(s[:]))
	return s
}
