package shapes

// Scale exports scale to the external tests (go test's export_test.go
// pattern: internal test files are part of the package the external
// tests import).
func Scale(r Rect, k int) Rect { return scale(r, k) }
