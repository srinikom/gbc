//go:build gbc

package stats

// Median and Mean in GBC; Max is missing, Spread is extra, and Mean
// drops the bool.
func Median(xs mutview[float64]) float64 { return xs[len(xs)/2] }

func Mean(xs view[float64]) float64 {
	return Sum(xs) / float64(len(xs))
}

func helper() {}

func Spread(xs view[float64]) float64 { return 0 }
