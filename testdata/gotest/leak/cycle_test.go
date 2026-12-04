//go:build !gbc

package words

import "testing"

type node struct {
	word string
	next *node
}

// In Go the cycle is collected; in GBC (cycle_gbc_test.go) it is an rc
// cycle, never freed: the leak check fails the test.
func TestCycle(t *testing.T) {
	a := &node{word: "a"}
	b := &node{word: "b", next: a}
	a.next = b
	t.Log(a.next.word, b.next.word)
}
