//go:build gbc

package ring

// Window in GBC: both parts borrow the ring's buffer.
func (r ref[Ring]) Window() (view[int], view[int]) {
	end := r.head + r.n
	if end <= len(r.buf) {
		return r.buf[r.head:end], r.buf[:0]
	}
	return r.buf[r.head:], r.buf[:end-len(r.buf)]
}
