// Package pass is part of the M52 T8 fixture (TestGbcTestFuzz): fuzz
// targets whose seeds all pass under go test and gbc test.
package pass

// Reverse returns s with its bytes in reverse order.
func Reverse(s string) string {
	b := []byte(s)
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
	return string(b)
}

// Sum adds the bytes of b.
func Sum(b []byte) int {
	n := 0
	for _, c := range b {
		n += int(c)
	}
	return n
}
