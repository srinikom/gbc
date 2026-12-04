// Package words is the M52 T10 fixture: gbc test -leakcheck fails a
// test that leaves allocations behind (TestGbcTestLeakCheck).
package words

import "strings"

// Count returns how often each word occurs in text.
func Count(text string) map[string]int {
	m := map[string]int{}
	for _, w := range strings.Fields(text) {
		m[w]++
	}
	return m
}

// Upper returns the words of text in upper case.
func Upper(text string) []string {
	var out []string
	for _, w := range strings.Fields(text) {
		out = append(out, strings.ToUpper(w))
	}
	return out
}
