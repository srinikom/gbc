// Package sink: Filler has no implementation here, so Fill's buf, and
// ReadAll's, keep Go's owned mode (M49 rule 1); main's read-only
// implementation cannot make them borrow, so main's buffer moves.
// //gbc:param buf=view on Fill would fix it.
package sink

type Filler interface{ Fill(buf []byte) int }

func ReadAll(f Filler, buf []byte) int { return f.Fill(buf) }
