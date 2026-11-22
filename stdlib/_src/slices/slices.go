// Package slices: GBC standard library (docs/design/0014-stdlib.md,
// docs/design/0030-generic-stdlib.md). Read-only slices are views,
// rearranged ones mutviews; callbacks receive element borrows. The sorts
// port Go's pattern-defeating quicksort, so results equal Go's, ties
// included.
//
// Contains, Index, BinarySearch, Max and Min remain compiler built-ins:
// they take or return T for Copy element types and ref[T] otherwise,
// which one generic signature cannot express (0030 decision 6).
// SortStableFunc, IndexFunc and ContainsFunc remain built-ins because
// library versions missed the performance rule (0030 decision 5,
// docs/performance.md "Generic slices (M29 T2)").
//
// The iterators (All, Values, Backward; docs/design/0034-iterators.md
// decisions 2 and 6) lend the elements as ref[T]; for element types that
// are copyable the checker picks the unexported xCopy variant, which
// yields values as Go does. Collect and Sorted take ownership of yielded
// values; their xRef variants, picked for iterators yielding references,
// clone each element.
package slices

import (
	"cmp"
	"iter"
)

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

// Collect collects the values of seq into a new slice.
func Collect[T any](seq iter.Seq[T]) []T {
	var s []T
	for v := range seq {
		s = append(s, v)
	}
	return s
}

func collectRef[T comparable](seq iter.Seq[ref[T]]) []T {
	var s []T
	for v := range seq {
		s = append(s, clone(*v))
	}
	return s
}

// Sorted collects the values of seq into a new slice and sorts it.
func Sorted[T cmp.Ordered](seq iter.Seq[T]) []T {
	s := Collect(seq)
	Sort(mut(s[:]))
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

// Equal reports whether two slices have the same length and equal
// elements (NaNs are not equal).
func Equal[T comparable](s1, s2 view[T]) bool {
	if len(s1) != len(s2) {
		return false
	}
	for i := 0; i < len(s1); i++ {
		if s1[i] != s2[i] {
			return false
		}
	}
	return true
}

// Reverse reverses the elements of the slice in place.
func Reverse[T any](s mutview[T]) {
	for i, j := 0, len(s)-1; i < j; i, j = i+1, j-1 {
		s[i], s[j] = s[j], s[i]
	}
}

// Sort sorts a slice of any ordered type in ascending order. When sorting
// floating-point numbers, NaNs are ordered before other values.
func Sort[T cmp.Ordered](x mutview[T]) {
	n := len(x)
	pdqsortOrdered(x, 0, n, bitsLen(n))
}

// SortFunc sorts the slice x in ascending order as determined by the cmp
// function. This sort is not guaranteed to be stable.
func SortFunc[T any](x mutview[T], cmp func(a, b ref[T]) int) {
	n := len(x)
	pdqsortCmpFunc(x, 0, n, bitsLen(n), cmp)
}

// IsSorted reports whether x is sorted in ascending order.
func IsSorted[T cmp.Ordered](x view[T]) bool {
	for i := len(x) - 1; i > 0; i-- {
		if cmpLess(&x[i], &x[i-1]) {
			return false
		}
	}
	return true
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

// cmpLess is x < y, with NaNs before any other value (Go's cmp.Less).
func cmpLess[T cmp.Ordered](x, y ref[T]) bool {
	return (*x != *x && *y == *y) || *x < *y
}

// bitsLen is math/bits.Len(uint(n)): the number of bits needed for n.
func bitsLen(n int) int {
	k := 0
	for u := uint(n); u != 0; u = u >> 1 {
		k++
	}
	return k
}

// ---- Go's pdqsort (slices/sort.go, zsortordered.go, zsortanyfunc.go) ----

const (
	unknownHint    = 0
	increasingHint = 1
	decreasingHint = 2
)

// xorshiftNext advances Go's xorshift generator (paper: Marsaglia,
// "Xorshift RNGs").
func xorshiftNext(r mut[uint64]) uint64 {
	*r = *r ^ (*r << 13)
	*r = *r ^ (*r >> 7)
	*r = *r ^ (*r << 17)
	return *r
}

func nextPowerOfTwo(length int) uint {
	return uint(1) << uint(bitsLen(length))
}

// insertionSortOrdered sorts data[a:b] using insertion sort.
func insertionSortOrdered[T cmp.Ordered](data mutview[T], a, b int) {
	for i := a + 1; i < b; i++ {
		for j := i; j > a && cmpLess(&data[j], &data[j-1]); j-- {
			data[j], data[j-1] = data[j-1], data[j]
		}
	}
}

// siftDownOrdered implements the heap property on data[lo:hi].
func siftDownOrdered[T cmp.Ordered](data mutview[T], lo, hi, first int) {
	root := lo
	for {
		child := 2*root + 1
		if child >= hi {
			return
		}
		if child+1 < hi && cmpLess(&data[first+child], &data[first+child+1]) {
			child++
		}
		if !cmpLess(&data[first+root], &data[first+child]) {
			return
		}
		data[first+root], data[first+child] = data[first+child], data[first+root]
		root = child
	}
}

func heapSortOrdered[T cmp.Ordered](data mutview[T], a, b int) {
	first := a
	lo := 0
	hi := b - a
	for i := (hi - 1) / 2; i >= 0; i-- {
		siftDownOrdered(data, i, hi, first)
	}
	for i := hi - 1; i >= 0; i-- {
		data[first], data[first+i] = data[first+i], data[first]
		siftDownOrdered(data, lo, i, first)
	}
}

// pdqsortOrdered sorts data[a:b] (Orson Peters' pattern-defeating
// quicksort, as in Go); limit is the number of allowed bad pivots before
// falling back to heapsort.
func pdqsortOrdered[T cmp.Ordered](data mutview[T], a, b, limit int) {
	maxInsertion := 12
	wasBalanced := true
	wasPartitioned := true
	for {
		length := b - a
		if length <= maxInsertion {
			insertionSortOrdered(data, a, b)
			return
		}
		if limit == 0 {
			heapSortOrdered(data, a, b)
			return
		}
		if !wasBalanced {
			breakPatternsOrdered(data, a, b)
			limit--
		}
		pivot, hint := choosePivotOrdered(data, a, b)
		if hint == decreasingHint {
			reverseRangeOrdered(data, a, b)
			pivot = (b - 1) - (pivot - a)
			hint = increasingHint
		}
		if wasBalanced && wasPartitioned && hint == increasingHint {
			if partialInsertionSortOrdered(data, a, b) {
				return
			}
		}
		if a > 0 && !cmpLess(&data[a-1], &data[pivot]) {
			mid := partitionEqualOrdered(data, a, b, pivot)
			a = mid
			continue
		}
		mid, alreadyPartitioned := partitionOrdered(data, a, b, pivot)
		wasPartitioned = alreadyPartitioned
		leftLen, rightLen := mid-a, b-mid
		balanceThreshold := length / 8
		if leftLen < rightLen {
			wasBalanced = leftLen >= balanceThreshold
			pdqsortOrdered(data, a, mid, limit)
			a = mid + 1
		} else {
			wasBalanced = rightLen >= balanceThreshold
			pdqsortOrdered(data, mid+1, b, limit)
			b = mid
		}
	}
}

// partitionOrdered partitions data[a:b] around the pivot data[pivot].
func partitionOrdered[T cmp.Ordered](data mutview[T], a, b, pivot int) (int, bool) {
	data[a], data[pivot] = data[pivot], data[a]
	i, j := a+1, b-1
	for i <= j && cmpLess(&data[i], &data[a]) {
		i++
	}
	for i <= j && !cmpLess(&data[j], &data[a]) {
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
		for i <= j && cmpLess(&data[i], &data[a]) {
			i++
		}
		for i <= j && !cmpLess(&data[j], &data[a]) {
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

// partitionEqualOrdered partitions data[a:b] into elements equal to
// data[pivot] followed by elements greater than it.
func partitionEqualOrdered[T cmp.Ordered](data mutview[T], a, b, pivot int) int {
	data[a], data[pivot] = data[pivot], data[a]
	i, j := a+1, b-1
	for {
		for i <= j && !cmpLess(&data[a], &data[i]) {
			i++
		}
		for i <= j && cmpLess(&data[a], &data[j]) {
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

// partialInsertionSortOrdered partially sorts a slice, returning true if
// the slice is sorted at the end.
func partialInsertionSortOrdered[T cmp.Ordered](data mutview[T], a, b int) bool {
	maxSteps := 5
	shortestShifting := 50
	i := a + 1
	for j := 0; j < maxSteps; j++ {
		for i < b && !cmpLess(&data[i], &data[i-1]) {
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
				if !cmpLess(&data[k], &data[k-1]) {
					break
				}
				data[k], data[k-1] = data[k-1], data[k]
			}
		}
		if b-i >= 2 {
			for k := i + 1; k < b; k++ {
				if !cmpLess(&data[k], &data[k-1]) {
					break
				}
				data[k], data[k-1] = data[k-1], data[k]
			}
		}
	}
	return false
}

// breakPatternsOrdered scatters some elements around to break patterns
// that might cause imbalanced partitions.
func breakPatternsOrdered[T cmp.Ordered](data mutview[T], a, b int) {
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

// choosePivotOrdered chooses a pivot in data[a:b]: the median of three
// positions (of three medians for long slices), and a hint of whether the
// slice looked increasing or decreasing.
func choosePivotOrdered[T cmp.Ordered](data mutview[T], a, b int) (int, int) {
	shortestNinther := 50
	maxSwaps := 4 * 3
	l := b - a
	swaps := 0
	i := a + l/4*1
	j := a + l/4*2
	k := a + l/4*3
	if l >= 8 {
		if l >= shortestNinther {
			i = medianAdjacentOrdered(data, i, mut(swaps))
			j = medianAdjacentOrdered(data, j, mut(swaps))
			k = medianAdjacentOrdered(data, k, mut(swaps))
		}
		j = medianOrdered(data, i, j, k, mut(swaps))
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

// order2Ordered returns (a, b) or (b, a) so that data[a] <= data[b].
func order2Ordered[T cmp.Ordered](data view[T], a, b int, swaps mut[int]) (int, int) {
	if cmpLess(&data[b], &data[a]) {
		*swaps = *swaps + 1
		return b, a
	}
	return a, b
}

// medianOrdered returns x where data[x] is the median of a, b, c.
func medianOrdered[T cmp.Ordered](data view[T], a, b, c int, swaps mut[int]) int {
	a, b = order2Ordered(data, a, b, swaps)
	b, c = order2Ordered(data, b, c, swaps)
	a, b = order2Ordered(data, a, b, swaps)
	return b
}

// medianAdjacentOrdered finds the median of data[a-1], data[a], data[a+1].
func medianAdjacentOrdered[T cmp.Ordered](data view[T], a int, swaps mut[int]) int {
	return medianOrdered(data, a-1, a, a+1, swaps)
}

func reverseRangeOrdered[T cmp.Ordered](data mutview[T], a, b int) {
	i := a
	j := b - 1
	for i < j {
		data[i], data[j] = data[j], data[i]
		i++
		j--
	}
}

// ---- the same with a comparison function ----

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
