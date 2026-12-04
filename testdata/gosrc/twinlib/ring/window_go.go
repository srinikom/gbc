//go:build !gbc

package ring

// Window returns the two contiguous parts of the ring's contents, oldest
// first, as sub-slices of its buffer (no copy). The directive makes the
// lowered signature (r ref[Ring]) Window() (view[int], view[int]), the
// one window_gbc.go declares.
//
//gbc:result borrows(r)
func (r *Ring) Window() ([]int, []int) {
	end := r.head + r.n
	if end <= len(r.buf) {
		return r.buf[r.head:end], r.buf[:0]
	}
	return r.buf[r.head:], r.buf[:end-len(r.buf)]
}
