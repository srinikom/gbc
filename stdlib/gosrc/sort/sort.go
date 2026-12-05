// Package sort: GBC standard library (docs/design/0014-stdlib.md,
// docs/design/0030-generic-stdlib.md). The sorts port Go's code: pattern-
// defeating quicksort for Sort and Slice, insertion sort and symMerge for
// Stable, so results equal Go's, ties included. Slices are passed as
// views (mutviews to rearrange them) and comparison functions receive
// element borrows; Interface's Swap is a mutating method.
//
// SliceStable remains a compiler built-in (a buffered merge sort; same
// results): the port of Go's insertion sort and symMerge ran 74% slower
// (0030 decision 5, docs/performance.md "Generic sort (M29 T3)").
//
// Written in Go and lowered by go run ./stdlib/lower (M53 T3). The
// generic Slice and SliceIsSorted lend element borrows to less through a
// func spec (//gbc:param less=func(ref,ref), M58,
// docs/design/0048-func-type-directives.md): less is func(a, b ref[T])
// bool in GBC.
package sort

import "slices"

// Interface is implemented by collections Sort, Stable and IsSorted
// rearrange or inspect by index.
type Interface interface {
	// Len is the number of elements in the collection.
	Len() int
	// Less reports whether the element with index i must sort before the
	// element with index j.
	Less(i, j int) bool
	// Swap swaps the elements with indexes i and j.
	//
	//gbc:mut
	Swap(i, j int)
}

// Ints sorts a slice of ints in increasing order.
func Ints(x []int) { slices.Sort(x) }

// Float64s sorts a slice of float64s in increasing order; NaNs are
// ordered before other values.
func Float64s(x []float64) { slices.Sort(x) }

// Strings sorts a slice of strings in increasing order.
func Strings(x []string) { slices.Sort(x) }

// IntsAreSorted reports whether x is sorted in increasing order.
func IntsAreSorted(x []int) bool { return slices.IsSorted(x) }

// Float64sAreSorted reports whether x is sorted in increasing order, with
// NaNs before any other value.
func Float64sAreSorted(x []float64) bool { return slices.IsSorted(x) }

// StringsAreSorted reports whether x is sorted in increasing order.
func StringsAreSorted(x []string) bool { return slices.IsSorted(x) }

// Search uses binary search to find and return the smallest index i in
// [0, n) at which f(i) is true, assuming f(i) implies f(i+1); n if there
// is none.
func Search(n int, f func(int) bool) int {
	i, j := 0, n
	for i < j {
		h := int(uint(i+j) >> 1)
		if !f(h) {
			i = h + 1
		} else {
			j = h
		}
	}
	return i
}

// SearchInts searches for x in a sorted slice of ints and returns the
// index as specified by Search.
func SearchInts(a []int, x int) int {
	return Search(len(a), func(i int) bool { return a[i] >= x })
}

// SearchFloat64s searches for x in a sorted slice of float64s and returns
// the index as specified by Search.
func SearchFloat64s(a []float64, x float64) int {
	return Search(len(a), func(i int) bool { return a[i] >= x })
}

// SearchStrings searches for x in a sorted slice of strings and returns
// the index as specified by Search.
func SearchStrings(a []string, x string) int {
	return Search(len(a), func(i int) bool { return a[i] >= x })
}

// Sort sorts data in ascending order as determined by the Less method.
// The sort is not guaranteed to be stable.
func Sort(data Interface) {
	n := data.Len()
	if n <= 1 {
		return
	}
	pdqsortIface(data, 0, n, bitsLen(n))
}

// Stable sorts data in ascending order as determined by the Less method,
// keeping equal elements in their original order.
func Stable(data Interface) {
	n := data.Len()
	stableIface(data, n)
}

// IsSorted reports whether data is sorted.
func IsSorted(data Interface) bool {
	n := data.Len()
	for i := n - 1; i > 0; i-- {
		if data.Less(i, i-1) {
			return false
		}
	}
	return true
}

// bitsLen is math/bits.Len(uint(n)).
func bitsLen(n int) int {
	k := 0
	for u := uint(n); u != 0; u = u >> 1 {
		k++
	}
	return k
}

const (
	unknownHint    = 0
	increasingHint = 1
	decreasingHint = 2
)

// xorshiftNext advances Go's xorshift generator.
func xorshiftNext(r *uint64) uint64 {
	*r = *r ^ (*r << 13)
	*r = *r ^ (*r >> 7)
	*r = *r ^ (*r << 17)
	return *r
}

func nextPowerOfTwo(length int) uint {
	return uint(1) << uint(bitsLen(length))
}

// ---- the same over Interface (sort/zsortinterface.go) ----

func insertionSortIface(data Interface, a, b int) {
	for i := a + 1; i < b; i++ {
		for j := i; j > a && data.Less(j, j-1); j-- {
			data.Swap(j, j-1)
		}
	}
}

func siftDownIface(data Interface, lo, hi, first int) {
	root := lo
	for {
		child := 2*root + 1
		if child >= hi {
			return
		}
		if child+1 < hi && data.Less(first+child, first+child+1) {
			child++
		}
		if !data.Less(first+root, first+child) {
			return
		}
		data.Swap(first+root, first+child)
		root = child
	}
}

func heapSortIface(data Interface, a, b int) {
	first := a
	lo := 0
	hi := b - a
	for i := (hi - 1) / 2; i >= 0; i-- {
		siftDownIface(data, i, hi, first)
	}
	for i := hi - 1; i >= 0; i-- {
		data.Swap(first, first+i)
		siftDownIface(data, lo, i, first)
	}
}

func pdqsortIface(data Interface, a, b, limit int) {
	maxInsertion := 12
	wasBalanced := true
	wasPartitioned := true
	for {
		length := b - a
		if length <= maxInsertion {
			insertionSortIface(data, a, b)
			return
		}
		if limit == 0 {
			heapSortIface(data, a, b)
			return
		}
		if !wasBalanced {
			breakPatternsIface(data, a, b)
			limit--
		}
		pivot, hint := choosePivotIface(data, a, b)
		if hint == decreasingHint {
			reverseRangeIface(data, a, b)
			pivot = (b - 1) - (pivot - a)
			hint = increasingHint
		}
		if wasBalanced && wasPartitioned && hint == increasingHint {
			if partialInsertionSortIface(data, a, b) {
				return
			}
		}
		if a > 0 && !data.Less(a-1, pivot) {
			mid := partitionEqualIface(data, a, b, pivot)
			a = mid
			continue
		}
		mid, alreadyPartitioned := partitionIface(data, a, b, pivot)
		wasPartitioned = alreadyPartitioned
		leftLen, rightLen := mid-a, b-mid
		balanceThreshold := length / 8
		if leftLen < rightLen {
			wasBalanced = leftLen >= balanceThreshold
			pdqsortIface(data, a, mid, limit)
			a = mid + 1
		} else {
			wasBalanced = rightLen >= balanceThreshold
			pdqsortIface(data, mid+1, b, limit)
			b = mid
		}
	}
}

func partitionIface(data Interface, a, b, pivot int) (int, bool) {
	data.Swap(a, pivot)
	i, j := a+1, b-1
	for i <= j && data.Less(i, a) {
		i++
	}
	for i <= j && !data.Less(j, a) {
		j--
	}
	if i > j {
		data.Swap(j, a)
		return j, true
	}
	data.Swap(i, j)
	i++
	j--
	for {
		for i <= j && data.Less(i, a) {
			i++
		}
		for i <= j && !data.Less(j, a) {
			j--
		}
		if i > j {
			break
		}
		data.Swap(i, j)
		i++
		j--
	}
	data.Swap(j, a)
	return j, false
}

func partitionEqualIface(data Interface, a, b, pivot int) int {
	data.Swap(a, pivot)
	i, j := a+1, b-1
	for {
		for i <= j && !data.Less(a, i) {
			i++
		}
		for i <= j && data.Less(a, j) {
			j--
		}
		if i > j {
			break
		}
		data.Swap(i, j)
		i++
		j--
	}
	return i
}

func partialInsertionSortIface(data Interface, a, b int) bool {
	maxSteps := 5
	shortestShifting := 50
	i := a + 1
	for j := 0; j < maxSteps; j++ {
		for i < b && !data.Less(i, i-1) {
			i++
		}
		if i == b {
			return true
		}
		if b-a < shortestShifting {
			return false
		}
		data.Swap(i, i-1)
		if i-a >= 2 {
			for k := i - 1; k >= 1; k-- {
				if !data.Less(k, k-1) {
					break
				}
				data.Swap(k, k-1)
			}
		}
		if b-i >= 2 {
			for k := i + 1; k < b; k++ {
				if !data.Less(k, k-1) {
					break
				}
				data.Swap(k, k-1)
			}
		}
	}
	return false
}

func breakPatternsIface(data Interface, a, b int) {
	length := b - a
	if length >= 8 {
		random := uint64(length)
		modulus := nextPowerOfTwo(length)
		idx := a + (length/4)*2 - 1
		for i := 0; i < 3; i++ {
			other := int(uint(xorshiftNext(&random)) & (modulus - 1))
			if other >= length {
				other -= length
			}
			data.Swap(idx+i, a+other)
		}
	}
}

func choosePivotIface(data Interface, a, b int) (int, int) {
	shortestNinther := 50
	maxSwaps := 4 * 3
	l := b - a
	swaps := 0
	i := a + l/4*1
	j := a + l/4*2
	k := a + l/4*3
	if l >= 8 {
		if l >= shortestNinther {
			i = medianOfIface(data, i-1, i, i+1, &swaps)
			j = medianOfIface(data, j-1, j, j+1, &swaps)
			k = medianOfIface(data, k-1, k, k+1, &swaps)
		}
		j = medianOfIface(data, i, j, k, &swaps)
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

func order2Iface(data Interface, a, b int, swaps *int) (int, int) {
	if data.Less(b, a) {
		*swaps = *swaps + 1
		return b, a
	}
	return a, b
}

func medianOfIface(data Interface, a, b, c int, swaps *int) int {
	a, b = order2Iface(data, a, b, swaps)
	b, c = order2Iface(data, b, c, swaps)
	a, b = order2Iface(data, a, b, swaps)
	return b
}

func reverseRangeIface(data Interface, a, b int) {
	i := a
	j := b - 1
	for i < j {
		data.Swap(i, j)
		i++
		j--
	}
}

func stableIface(data Interface, n int) {
	blockSize := 20
	a, b := 0, blockSize
	for b <= n {
		insertionSortIface(data, a, b)
		a = b
		b += blockSize
	}
	insertionSortIface(data, a, n)
	for blockSize < n {
		a, b = 0, 2*blockSize
		for b <= n {
			symMergeIface(data, a, a+blockSize, b)
			a = b
			b += 2 * blockSize
		}
		if m := a + blockSize; m < n {
			symMergeIface(data, a, m, n)
		}
		blockSize *= 2
	}
}

func symMergeIface(data Interface, a, m, b int) {
	if m-a == 1 {
		i := m
		j := b
		for i < j {
			h := int(uint(i+j) >> 1)
			if data.Less(h, a) {
				i = h + 1
			} else {
				j = h
			}
		}
		for k := a; k < i-1; k++ {
			data.Swap(k, k+1)
		}
		return
	}
	if b-m == 1 {
		i := a
		j := m
		for i < j {
			h := int(uint(i+j) >> 1)
			if !data.Less(m, h) {
				i = h + 1
			} else {
				j = h
			}
		}
		for k := m; k > i; k-- {
			data.Swap(k, k-1)
		}
		return
	}
	mid := int(uint(a+b) >> 1)
	n := mid + m
	start, r := 0, 0
	if m > mid {
		start = n - b
		r = mid
	} else {
		start = a
		r = m
	}
	p := n - 1
	for start < r {
		c := int(uint(start+r) >> 1)
		if !data.Less(p-c, c) {
			start = c + 1
		} else {
			r = c
		}
	}
	end := n - start
	if start < m && m < end {
		rotateIface(data, start, m, end)
	}
	if a < start && start < mid {
		symMergeIface(data, a, start, mid)
	}
	if mid < end && end < b {
		symMergeIface(data, mid, end, b)
	}
}

func rotateIface(data Interface, a, m, b int) {
	i := m - a
	j := b - m
	for i != j {
		if i > j {
			swapRangeIface(data, m-i, m, j)
			i -= j
		} else {
			swapRangeIface(data, m-i, m+j-i, i)
			j -= i
		}
	}
	swapRangeIface(data, m-i, m, i)
}

func swapRangeIface(data Interface, a, b, n int) {
	for i := 0; i < n; i++ {
		data.Swap(a+i, b+i)
	}
}

// Slice sorts the slice x given the provided less function. The sort is
// not guaranteed to be stable.
//
//gbc:param less=func(ref,ref)
func Slice[T any](x []T, less func(a, b *T) bool) {
	n := len(x)
	pdqsortLess(x, 0, n, bitsLen(n), less)
}

// SliceIsSorted reports whether the slice x is sorted according to less.
//
//gbc:param less=func(ref,ref)
func SliceIsSorted[T any](x []T, less func(a, b *T) bool) bool {
	for i := len(x) - 1; i > 0; i-- {
		if less(&x[i], &x[i-1]) {
			return false
		}
	}
	return true
}

// ---- Go's pdqsort over a less function (sort/zsortfunc.go) ----

//gbc:param less=func(ref,ref)
func insertionSortLess[T any](data []T, a, b int, less func(a, b *T) bool) {
	for i := a + 1; i < b; i++ {
		for j := i; j > a && less(&data[j], &data[j-1]); j-- {
			data[j], data[j-1] = data[j-1], data[j]
		}
	}
}

//gbc:param less=func(ref,ref)
func siftDownLess[T any](data []T, lo, hi, first int, less func(a, b *T) bool) {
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

//gbc:param less=func(ref,ref)
func heapSortLess[T any](data []T, a, b int, less func(a, b *T) bool) {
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

//gbc:param less=func(ref,ref)
func pdqsortLess[T any](data []T, a, b, limit int, less func(a, b *T) bool) {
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

//gbc:param less=func(ref,ref)
func partitionLess[T any](data []T, a, b, pivot int, less func(a, b *T) bool) (int, bool) {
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

//gbc:param less=func(ref,ref)
func partitionEqualLess[T any](data []T, a, b, pivot int, less func(a, b *T) bool) int {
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

//gbc:param less=func(ref,ref)
func partialInsertionSortLess[T any](data []T, a, b int, less func(a, b *T) bool) bool {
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

func breakPatternsLess[T any](data []T, a, b int) {
	length := b - a
	if length >= 8 {
		random := uint64(length)
		modulus := nextPowerOfTwo(length)
		idx := a + (length/4)*2 - 1
		for i := 0; i < 3; i++ {
			other := int(uint(xorshiftNext(&random)) & (modulus - 1))
			if other >= length {
				other -= length
			}
			data[idx+i], data[a+other] = data[a+other], data[idx+i]
		}
	}
}

//gbc:param less=func(ref,ref)
func choosePivotLess[T any](data []T, a, b int, less func(a, b *T) bool) (int, int) {
	shortestNinther := 50
	maxSwaps := 4 * 3
	l := b - a
	swaps := 0
	i := a + l/4*1
	j := a + l/4*2
	k := a + l/4*3
	if l >= 8 {
		if l >= shortestNinther {
			i = medianOfLess(data, i-1, i, i+1, &swaps, less)
			j = medianOfLess(data, j-1, j, j+1, &swaps, less)
			k = medianOfLess(data, k-1, k, k+1, &swaps, less)
		}
		j = medianOfLess(data, i, j, k, &swaps, less)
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

//gbc:param less=func(ref,ref)
func order2Less[T any](data []T, a, b int, swaps *int, less func(a, b *T) bool) (int, int) {
	if less(&data[b], &data[a]) {
		*swaps = *swaps + 1
		return b, a
	}
	return a, b
}

//gbc:param less=func(ref,ref)
func medianOfLess[T any](data []T, a, b, c int, swaps *int, less func(a, b *T) bool) int {
	a, b = order2Less(data, a, b, swaps, less)
	b, c = order2Less(data, b, c, swaps, less)
	a, b = order2Less(data, a, b, swaps, less)
	return b
}

func reverseRangeLess[T any](data []T, a, b int) {
	i := a
	j := b - 1
	for i < j {
		data[i], data[j] = data[j], data[i]
		i++
		j--
	}
}
