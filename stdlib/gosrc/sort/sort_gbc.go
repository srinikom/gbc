//go:build gbc

package sort

// Slice sorts the slice x given the provided less function. The sort is
// not guaranteed to be stable.
func Slice[T any](x mutview[T], less func(a, b ref[T]) bool) {
	n := len(x)
	pdqsortLess(x, 0, n, bitsLen(n), less)
}

// SliceIsSorted reports whether the slice x is sorted according to less.
func SliceIsSorted[T any](x view[T], less func(a, b ref[T]) bool) bool {
	for i := len(x) - 1; i > 0; i-- {
		if less(&x[i], &x[i-1]) {
			return false
		}
	}
	return true
}

// ---- Go's pdqsort over a less function (sort/zsortfunc.go) ----

func insertionSortLess[T any](data mutview[T], a, b int, less func(a, b ref[T]) bool) {
	for i := a + 1; i < b; i++ {
		for j := i; j > a && less(&data[j], &data[j-1]); j-- {
			data[j], data[j-1] = data[j-1], data[j]
		}
	}
}

func siftDownLess[T any](data mutview[T], lo, hi, first int, less func(a, b ref[T]) bool) {
	root := lo
	for {
		child := 2*root + 1
		if child >= hi {
			return
		}
		if child+1 < hi && less(&data[first+child], &data[first+child+1]) {
			child++
		}
		if !less(&data[first+root], &data[first+child]) {
			return
		}
		data[first+root], data[first+child] = data[first+child], data[first+root]
		root = child
	}
}

func heapSortLess[T any](data mutview[T], a, b int, less func(a, b ref[T]) bool) {
	first := a
	lo := 0
	hi := b - a
	for i := (hi - 1) / 2; i >= 0; i-- {
		siftDownLess(data, i, hi, first, less)
	}
	for i := hi - 1; i >= 0; i-- {
		data[first], data[first+i] = data[first+i], data[first]
		siftDownLess(data, lo, i, first, less)
	}
}

func pdqsortLess[T any](data mutview[T], a, b, limit int, less func(a, b ref[T]) bool) {
	maxInsertion := 12
	wasBalanced := true
	wasPartitioned := true
	for {
		length := b - a
		if length <= maxInsertion {
			insertionSortLess(data, a, b, less)
			return
		}
		if limit == 0 {
			heapSortLess(data, a, b, less)
			return
		}
		if !wasBalanced {
			breakPatternsLess(data, a, b)
			limit--
		}
		pivot, hint := choosePivotLess(data, a, b, less)
		if hint == decreasingHint {
			reverseRangeLess(data, a, b)
			pivot = (b - 1) - (pivot - a)
			hint = increasingHint
		}
		if wasBalanced && wasPartitioned && hint == increasingHint {
			if partialInsertionSortLess(data, a, b, less) {
				return
			}
		}
		if a > 0 && !less(&data[a-1], &data[pivot]) {
			mid := partitionEqualLess(data, a, b, pivot, less)
			a = mid
			continue
		}
		mid, alreadyPartitioned := partitionLess(data, a, b, pivot, less)
		wasPartitioned = alreadyPartitioned
		leftLen, rightLen := mid-a, b-mid
		balanceThreshold := length / 8
		if leftLen < rightLen {
			wasBalanced = leftLen >= balanceThreshold
			pdqsortLess(data, a, mid, limit, less)
			a = mid + 1
		} else {
			wasBalanced = rightLen >= balanceThreshold
			pdqsortLess(data, mid+1, b, limit, less)
			b = mid
		}
	}
}

func partitionLess[T any](data mutview[T], a, b, pivot int, less func(a, b ref[T]) bool) (int, bool) {
	data[a], data[pivot] = data[pivot], data[a]
	i, j := a+1, b-1
	for i <= j && less(&data[i], &data[a]) {
		i++
	}
	for i <= j && !less(&data[j], &data[a]) {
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
		for i <= j && less(&data[i], &data[a]) {
			i++
		}
		for i <= j && !less(&data[j], &data[a]) {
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

func partitionEqualLess[T any](data mutview[T], a, b, pivot int, less func(a, b ref[T]) bool) int {
	data[a], data[pivot] = data[pivot], data[a]
	i, j := a+1, b-1
	for {
		for i <= j && !less(&data[a], &data[i]) {
			i++
		}
		for i <= j && less(&data[a], &data[j]) {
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

func partialInsertionSortLess[T any](data mutview[T], a, b int, less func(a, b ref[T]) bool) bool {
	maxSteps := 5
	shortestShifting := 50
	i := a + 1
	for j := 0; j < maxSteps; j++ {
		for i < b && !less(&data[i], &data[i-1]) {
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
				if !less(&data[k], &data[k-1]) {
					break
				}
				data[k], data[k-1] = data[k-1], data[k]
			}
		}
		if b-i >= 2 {
			for k := i + 1; k < b; k++ {
				if !less(&data[k], &data[k-1]) {
					break
				}
				data[k], data[k-1] = data[k-1], data[k]
			}
		}
	}
	return false
}

func breakPatternsLess[T any](data mutview[T], a, b int) {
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

func choosePivotLess[T any](data view[T], a, b int, less func(a, b ref[T]) bool) (int, int) {
	shortestNinther := 50
	maxSwaps := 4 * 3
	l := b - a
	swaps := 0
	i := a + l/4*1
	j := a + l/4*2
	k := a + l/4*3
	if l >= 8 {
		if l >= shortestNinther {
			i = medianOfLess(data, i-1, i, i+1, mut(swaps), less)
			j = medianOfLess(data, j-1, j, j+1, mut(swaps), less)
			k = medianOfLess(data, k-1, k, k+1, mut(swaps), less)
		}
		j = medianOfLess(data, i, j, k, mut(swaps), less)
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

func order2Less[T any](data view[T], a, b int, swaps mut[int], less func(a, b ref[T]) bool) (int, int) {
	if less(&data[b], &data[a]) {
		*swaps = *swaps + 1
		return b, a
	}
	return a, b
}

func medianOfLess[T any](data view[T], a, b, c int, swaps mut[int], less func(a, b ref[T]) bool) int {
	a, b = order2Less(data, a, b, swaps, less)
	b, c = order2Less(data, b, c, swaps, less)
	a, b = order2Less(data, a, b, swaps, less)
	return b
}

func reverseRangeLess[T any](data mutview[T], a, b int) {
	i := a
	j := b - 1
	for i < j {
		data[i], data[j] = data[j], data[i]
		i++
		j--
	}
}
