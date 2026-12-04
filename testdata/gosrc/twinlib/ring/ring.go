// Package ring is a fixed-size ring buffer of ints (M48 T17). Two of its
// functions are written twice, in Go for the go command (*_go.go,
// //go:build !gbc) and in GBC syntax for gbc (*_gbc.go, //go:build gbc):
// Window, whose Go twin carries //gbc:result so that it lowers to the
// GBC twin's signature, and Same, whose Go twin uses reflect (which GBC
// does not support).
package ring

type Ring struct {
	buf  []int
	head int
	n    int
}

func New(size int) *Ring { return &Ring{buf: make([]int, size)} }

func (r *Ring) Push(v int) {
	r.buf[(r.head+r.n)%len(r.buf)] = v
	if r.n < len(r.buf) {
		r.n++
	} else {
		r.head = (r.head + 1) % len(r.buf)
	}
}

func (r *Ring) Len() int { return r.n }

// Snapshot copies the ring's contents, oldest first.
func (r *Ring) Snapshot() []int {
	a, b := r.Window()
	out := make([]int, 0, len(a)+len(b))
	out = append(out, a...)
	return append(out, b...)
}
