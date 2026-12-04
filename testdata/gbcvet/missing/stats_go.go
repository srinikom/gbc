//go:build !gbc

package stats

import "sort"

// Median, Mean and Max for the go command.
func Median(xs []float64) float64 {
	sort.Float64s(xs)
	return xs[len(xs)/2]
}

func Mean(xs []float64) (float64, bool) {
	return Sum(xs) / float64(len(xs)), len(xs) > 0
}

func Max(xs []float64) float64 { sort.Float64s(xs); return xs[len(xs)-1] }
