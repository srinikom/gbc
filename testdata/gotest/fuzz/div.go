// Package div is the M52 T8 fixture (TestGbcTestFuzz): fuzz targets run
// over their seeds, as go test without -fuzz runs them. Some seeds fail
// (t.Errorf, t.Fatalf), one skips, a corpus file fails, a malformed
// corpus file and seeds of the wrong types fail their target.
package div

// Divide returns a/b.
func Divide(a, b int) int { return a / b }
