// Package stack pins its exported API's modes (M48 T5,
// docs/design/0040-go-source-mode.md decision 4), so a later body
// change cannot change the GBC signatures importers compile against.
package stack

// Stack holds strings.
type Stack struct {
	items []string
}

// Push takes ownership of s.
//
//gbc:recv mut
//gbc:param s=own
func (st *Stack) Push(s string) { st.items = append(st.items, s) }

// Len only reads, but is pinned mut: a future cache in Len stays
// compatible.
//
//gbc:recv mut
func (st *Stack) Len() int { return len(st.items) }

// Top returns the last item (read-only: inferred ref, pinned the same).
//
//gbc:recv ref
func (st *Stack) Top() string { return st.items[len(st.items)-1] }

// Total sums xs; pinned mutview although it only reads.
//
//gbc:param xs=mutview
func Total(xs []int) int {
	t := 0
	for _, x := range xs {
		t += x
	}
	return t
}

// Keys counts m's keys; pinned ref.
//
//gbc:param m=ref
func Keys(m map[string]int) int { return len(m) }
