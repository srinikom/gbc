// Package stack has no pins: gbc translate -pin (M48 T21,
// TestTranslatePin) writes the inferred modes of its exported API.
package stack

// Stack holds strings.
type Stack struct {
	items []string
}

// Push takes ownership of s.
func (st *Stack) Push(s string) { st.items = append(st.items, s) }

// Len reads the stack.
func (st *Stack) Len() int { return len(st.items) }

// Total sums xs.
func Total(xs []int) int {
	t := 0
	for _, x := range xs {
		t += x
	}
	return t
}

// Keys counts m's keys.
func Keys(m map[string]int) int { return len(m) }

// Scale multiplies xs in place; n is passed by value and gets no pin.
func Scale(xs []int, n int) {
	for i := range xs {
		xs[i] *= n
	}
}

// helper is unexported: no pin.
func helper(xs []int) int { return len(xs) }

// Count uses helper.
func Count(xs []int) int { return helper(xs) }
