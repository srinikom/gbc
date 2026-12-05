//go:build gbc

package slices

import "iter"

func allCopy[T copyable](s view[T]) iter.Seq2[int, T] {
	return func(yield func(int, T) bool) {
		for i := range s {
			if !yield(i, s[i]) {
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
