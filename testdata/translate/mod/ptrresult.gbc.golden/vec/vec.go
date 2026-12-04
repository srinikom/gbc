// Package vec exports At, a pointer into its slice parameter. Whether
// callers write through the result is decided in this package (M49 rule
// 2): an exported pointer result is conservatively mut, so At takes a
// mutview and main's write through it needs no change here.
package vec

func At(xs mutview[int], i int) mut[int] { return mut(xs[i]) }

// Sum only reads.
func Sum(xs view[int]) int {
	n := 0
	for _, x := range xs {
		n += x
	}
	return n
}
