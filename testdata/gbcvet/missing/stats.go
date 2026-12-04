// A package whose gbc twin does not match its Go twin (M48 T18):
// TestVetPairs expects gbc vet to report Max missing from the gbc twin,
// Spread missing from the Go twin, and Mean's signature.
package stats

// Sum is shared by both compilers.
func Sum(xs []float64) float64 {
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s
}
