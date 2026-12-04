// //gbc:take on statements (M48 T7, docs/design/0040-go-source-mode.md
// decision 4): each marked statement moves a value out of a field or
// element with take(), leaving the place zero. The Go program clears the
// place right afterwards, so the place is zero in both builds and the
// output is the same (TestTakeSites compares it with go run).
package main

import "fmt"

type Buf struct {
	items []string
	seen  map[string]int
}

// Flush returns the buffered items and empties the buffer.
func (b *Buf) Flush() []string {
	//gbc:take
	out := b.items
	b.items = nil
	return out
}

// Reset hands back the counts and starts again.
func (b *Buf) Reset() map[string]int {
	//gbc:take
	old := b.seen
	b.seen = map[string]int{}
	return old
}

type Row struct{ cells []int }

func main() {
	b := &Buf{items: []string{"a", "b"}, seen: map[string]int{"a": 1}}
	got := b.Flush()
	fmt.Println(got, b.items == nil, len(b.items))
	b.items = append(b.items, "c")
	fmt.Println(b.Flush(), len(b.items))
	counts := b.Reset()
	fmt.Println(counts, len(b.seen))

	rows := []Row{{[]int{1, 2}}, {[]int{3}}}
	var all [][]int
	for i := range rows {
		//gbc:take
		c := rows[i].cells
		rows[i].cells = nil
		all = append(all, c)
	}
	fmt.Println(all, rows[0].cells == nil, rows[1].cells == nil)

	// a field of a local read into a variable, then replaced (M53 T6):
	// moved out, not borrowed
	r := Row{cells: []int{5}}
	//gbc:take
	old := r.cells
	r.cells = []int{6}
	fmt.Println(old, r.cells)
}
