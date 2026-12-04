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

// SortFunc sorts the slice x in ascending order as determined by the cmp
// function. This sort is not guaranteed to be stable.
func SortFunc[T any](x mutview[T], cmp func(a, b ref[T]) int) {
	n := len(x)
	pdqsortCmpFunc(x, 0, n, bitsLen(n), cmp)
}

// IsSortedFunc reports whether x is sorted in ascending order, with cmp
// as the comparison function.
func IsSortedFunc[T any](x view[T], cmp func(a, b ref[T]) int) bool {
	for i := len(x) - 1; i > 0; i-- {
		if cmp(&x[i], &x[i-1]) < 0 {
			return false
		}
	}
	return true
}

func insertionSortCmpFunc[T any](data mutview[T], a, b int, cmp func(a, b ref[T]) int) {
	for i := a + 1; i < b; i++ {
		for j := i; j > a && cmp(&data[j], &data[j-1]) < 0; j-- {
			data[j], data[j-1] = data[j-1], data[j]
		}
	}
}

func siftDownCmpFunc[T any](data mutview[T], lo, hi, first int, cmp func(a, b ref[T]) int) {
	root := lo
	for {
		child := 2*root + 1
		if child >= hi {
			return
		}
		if child+1 < hi && cmp(&data[first+child], &data[first+child+1]) < 0 {
			child++
		}
		if !(cmp(&data[first+root], &data[first+child]) < 0) {
			return
		}
		data[first+root], data[first+child] = data[first+child], data[first+root]
		root = child
	}
}

func heapSortCmpFunc[T any](data mutview[T], a, b int, cmp func(a, b ref[T]) int) {
	first := a
	lo := 0
	hi := b - a
	for i := (hi - 1) / 2; i >= 0; i-- {
		siftDownCmpFunc(data, i, hi, first, cmp)
	}
	for i := hi - 1; i >= 0; i-- {
		data[first], data[first+i] = data[first+i], data[first]
		siftDownCmpFunc(data, lo, i, first, cmp)
	}
}

func pdqsortCmpFunc[T any](data mutview[T], a, b, limit int, cmp func(a, b ref[T]) int) {
	maxInsertion := 12
	wasBalanced := true
	wasPartitioned := true
	for {
		length := b - a
		if length <= maxInsertion {
			insertionSortCmpFunc(data, a, b, cmp)
			return
		}
		if limit == 0 {
			heapSortCmpFunc(data, a, b, cmp)
			return
		}
		if !wasBalanced {
			breakPatternsCmpFunc(data, a, b)
			limit--
		}
		pivot, hint := choosePivotCmpFunc(data, a, b, cmp)
		if hint == decreasingHint {
			reverseRangeCmpFunc(data, a, b)
			pivot = (b - 1) - (pivot - a)
			hint = increasingHint
		}
		if wasBalanced && wasPartitioned && hint == increasingHint {
			if partialInsertionSortCmpFunc(data, a, b, cmp) {
				return
			}
		}
		if a > 0 && !(cmp(&data[a-1], &data[pivot]) < 0) {
			mid := partitionEqualCmpFunc(data, a, b, pivot, cmp)
			a = mid
			continue
		}
		mid, alreadyPartitioned := partitionCmpFunc(data, a, b, pivot, cmp)
		wasPartitioned = alreadyPartitioned
		leftLen, rightLen := mid-a, b-mid
		balanceThreshold := length / 8
		if leftLen < rightLen {
			wasBalanced = leftLen >= balanceThreshold
			pdqsortCmpFunc(data, a, mid, limit, cmp)
			a = mid + 1
		} else {
			wasBalanced = rightLen >= balanceThreshold
			pdqsortCmpFunc(data, mid+1, b, limit, cmp)
			b = mid
		}
	}
}

func partitionCmpFunc[T any](data mutview[T], a, b, pivot int, cmp func(a, b ref[T]) int) (int, bool) {
	data[a], data[pivot] = data[pivot], data[a]
	i, j := a+1, b-1
	for i <= j && cmp(&data[i], &data[a]) < 0 {
		i++
	}
	for i <= j && !(cmp(&data[j], &data[a]) < 0) {
		j--
	}
	if i > j {
		data[j], data[a] = data[a], data[j]
		return j, true
	}
	data[i], data[j] = data[j], data[i]
	i++
	j--
	for {
		for i <= j && cmp(&data[i], &data[a]) < 0 {
			i++
		}
		for i <= j && !(cmp(&data[j], &data[a]) < 0) {
			j--
		}
		if i > j {
			break
		}
		data[i], data[j] = data[j], data[i]
		i++
		j--
	}
	data[j], data[a] = data[a], data[j]
	return j, false
}

func partitionEqualCmpFunc[T any](data mutview[T], a, b, pivot int, cmp func(a, b ref[T]) int) int {
	data[a], data[pivot] = data[pivot], data[a]
	i, j := a+1, b-1
	for {
		for i <= j && !(cmp(&data[a], &data[i]) < 0) {
			i++
		}
		for i <= j && cmp(&data[a], &data[j]) < 0 {
			j--
		}
		if i > j {
			break
		}
		data[i], data[j] = data[j], data[i]
		i++
		j--
	}
	return i
}

func partialInsertionSortCmpFunc[T any](data mutview[T], a, b int, cmp func(a, b ref[T]) int) bool {
	maxSteps := 5
	shortestShifting := 50
	i := a + 1
	for j := 0; j < maxSteps; j++ {
		for i < b && !(cmp(&data[i], &data[i-1]) < 0) {
			i++
		}
		if i == b {
			return true
		}
		if b-a < shortestShifting {
			return false
		}
		data[i], data[i-1] = data[i-1], data[i]
		if i-a >= 2 {
			for k := i - 1; k >= 1; k-- {
				if !(cmp(&data[k], &data[k-1]) < 0) {
					break
				}
				data[k], data[k-1] = data[k-1], data[k]
			}
		}
		if b-i >= 2 {
			for k := i + 1; k < b; k++ {
				if !(cmp(&data[k], &data[k-1]) < 0) {
					break
				}
				data[k], data[k-1] = data[k-1], data[k]
			}
		}
	}
	return false
}

func breakPatternsCmpFunc[T any](data mutview[T], a, b int) {
	length := b - a
	if length >= 8 {
		random := uint64(length)
		modulus := nextPowerOfTwo(length)
		idx := a + (length/4)*2 - 1
		for i := 0; i < 3; i++ {
			other := int(uint(xorshiftNext(mut(random))) & (modulus - 1))
			if other >= length {
				other -= length
			}
			data[idx+i], data[a+other] = data[a+other], data[idx+i]
		}
	}
}

func choosePivotCmpFunc[T any](data view[T], a, b int, cmp func(a, b ref[T]) int) (int, int) {
	shortestNinther := 50
	maxSwaps := 4 * 3
	l := b - a
	swaps := 0
	i := a + l/4*1
	j := a + l/4*2
	k := a + l/4*3
	if l >= 8 {
		if l >= shortestNinther {
			i = medianAdjacentCmpFunc(data, i, mut(swaps), cmp)
			j = medianAdjacentCmpFunc(data, j, mut(swaps), cmp)
			k = medianAdjacentCmpFunc(data, k, mut(swaps), cmp)
		}
		j = medianCmpFunc(data, i, j, k, mut(swaps), cmp)
	}
	switch swaps {
	case 0:
		return j, increasingHint
	case maxSwaps:
		return j, decreasingHint
	default:
		return j, unknownHint
	}
}

func order2CmpFunc[T any](data view[T], a, b int, swaps mut[int], cmp func(a, b ref[T]) int) (int, int) {
	if cmp(&data[b], &data[a]) < 0 {
		*swaps = *swaps + 1
		return b, a
	}
	return a, b
}

func medianCmpFunc[T any](data view[T], a, b, c int, swaps mut[int], cmp func(a, b ref[T]) int) int {
	a, b = order2CmpFunc(data, a, b, swaps, cmp)
	b, c = order2CmpFunc(data, b, c, swaps, cmp)
	a, b = order2CmpFunc(data, a, b, swaps, cmp)
	return b
}

func medianAdjacentCmpFunc[T any](data view[T], a int, swaps mut[int], cmp func(a, b ref[T]) int) int {
	return medianCmpFunc(data, a-1, a, a+1, swaps, cmp)
}

func reverseRangeCmpFunc[T any](data mutview[T], a, b int) {
	i := a
	j := b - 1
	for i < j {
		data[i], data[j] = data[j], data[i]
		i++
		j--
	}
}
