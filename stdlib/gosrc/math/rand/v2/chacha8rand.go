// Copyright 2023 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package rand

// Go's internal/chacha8rand (the state machine and the generic block
// function), for ChaCha8. The block function computes on a [16][4]uint32
// and packs it into the [32]uint64 buffer as Go's unsafe view does on a
// little-endian machine.

const (
	ctrInc = 4  // increment counter by 4 between block calls
	ctrMax = 16 // reseed when counter reaches 16
	chunk  = 32 // each chunk produced by block is 32 uint64s
	reseed = 4  // reseed with 4 words
)

// chachaState holds the state for a single random generator.
type chachaState struct {
	buf  [32]uint64
	seed [4]uint64
	i    uint32
	n    uint32
	c    uint32
}

// next returns the next random value, along with a boolean indicating
// whether one was available; if not, the caller must call refill.
func (s *chachaState) next() (uint64, bool) {
	i := s.i
	if i >= s.n {
		return 0, false
	}
	s.i = i + 1
	return s.buf[i&31], true // i&31 eliminates bounds check
}

// init seeds the state with the given seed value.
func (s *chachaState) init(seed [32]byte) {
	s.init64([4]uint64{
		leUint64(seed[0*8 : 0*8+8]),
		leUint64(seed[1*8 : 1*8+8]),
		leUint64(seed[2*8 : 2*8+8]),
		leUint64(seed[3*8 : 3*8+8]),
	})
}

// init64 seeds the state with the given seed value.
func (s *chachaState) init64(seed [4]uint64) {
	s.seed = seed
	block(&s.seed, &s.buf, 0)
	s.c = 0
	s.i = 0
	s.n = chunk
}

// refill refills the state with more random values.
func (s *chachaState) refill() {
	s.c += ctrInc
	if s.c == ctrMax {
		// Reseed with generated uint64s for forward secrecy.
		s.seed[0] = s.buf[len(s.buf)-reseed+0]
		s.seed[1] = s.buf[len(s.buf)-reseed+1]
		s.seed[2] = s.buf[len(s.buf)-reseed+2]
		s.seed[3] = s.buf[len(s.buf)-reseed+3]
		s.c = 0
	}
	block(&s.seed, &s.buf, s.c)
	s.i = 0
	s.n = uint32(len(s.buf))
	if s.c == ctrMax-ctrInc {
		s.n = uint32(len(s.buf)) - reseed
	}
}

func leUint64(b []byte) uint64 {
	return uint64(b[0]) | uint64(b[1])<<8 | uint64(b[2])<<16 | uint64(b[3])<<24 |
		uint64(b[4])<<32 | uint64(b[5])<<40 | uint64(b[6])<<48 | uint64(b[7])<<56
}

func lePutUint64(b []byte, v uint64) {
	b[0] = byte(v)
	b[1] = byte(v >> 8)
	b[2] = byte(v >> 16)
	b[3] = byte(v >> 24)
	b[4] = byte(v >> 32)
	b[5] = byte(v >> 40)
	b[6] = byte(v >> 48)
	b[7] = byte(v >> 56)
}

// setup sets up 4 ChaCha8 blocks in b32, counter values counter+0
// through counter+3.
func setup(seed *[4]uint64, b *[16][4]uint32, counter uint32) {
	consts := [4]uint32{0x61707865, 0x3320646e, 0x79622d32, 0x6b206574}
	for r := 0; r < 4; r++ {
		for j := 0; j < 4; j++ {
			b[r][j] = consts[r]
		}
	}
	for k := 0; k < 4; k++ {
		lo, hi := uint32(seed[k]), uint32(seed[k]>>32)
		for j := 0; j < 4; j++ {
			b[4+2*k][j] = lo
			b[5+2*k][j] = hi
		}
	}
	for j := 0; j < 4; j++ {
		b[12][j] = counter + uint32(j)
		b[13][j] = 0
		b[14][j] = 0
		b[15][j] = 0
	}
}

// block is Go's block_generic.
func block(seed *[4]uint64, buf *[32]uint64, counter uint32) {
	var b [16][4]uint32
	setup(seed, &b, counter)
	for i := 0; i < 4; i++ {
		b0 := b[0][i]
		b1 := b[1][i]
		b2 := b[2][i]
		b3 := b[3][i]
		b4 := b[4][i]
		b5 := b[5][i]
		b6 := b[6][i]
		b7 := b[7][i]
		b8 := b[8][i]
		b9 := b[9][i]
		b10 := b[10][i]
		b11 := b[11][i]
		b12 := b[12][i]
		b13 := b[13][i]
		b14 := b[14][i]
		b15 := b[15][i]

		// 4 iterations of eight quarter-rounds each is 8 rounds
		for round := 0; round < 4; round++ {
			b0, b4, b8, b12 = qr(b0, b4, b8, b12)
			b1, b5, b9, b13 = qr(b1, b5, b9, b13)
			b2, b6, b10, b14 = qr(b2, b6, b10, b14)
			b3, b7, b11, b15 = qr(b3, b7, b11, b15)

			b0, b5, b10, b15 = qr(b0, b5, b10, b15)
			b1, b6, b11, b12 = qr(b1, b6, b11, b12)
			b2, b7, b8, b13 = qr(b2, b7, b8, b13)
			b3, b4, b9, b14 = qr(b3, b4, b9, b14)
		}

		// Store block i back into b[][i].
		// Add b4..b11 back to the original key material,
		// like in ChaCha20, to avoid trivial invertibility.
		// There is no entropy in b0..b3 and b12..b15
		// so we can skip the additions and save some time.
		b[0][i] = b0
		b[1][i] = b1
		b[2][i] = b2
		b[3][i] = b3
		b[4][i] += b4
		b[5][i] += b5
		b[6][i] += b6
		b[7][i] += b7
		b[8][i] += b8
		b[9][i] += b9
		b[10][i] += b10
		b[11][i] += b11
		b[12][i] = b12
		b[13][i] = b13
		b[14][i] = b14
		b[15][i] = b15
	}
	// buf[k] holds the 32-bit words 2k and 2k+1 of b (little endian)
	for k := 0; k < 32; k++ {
		w0, w1 := 2*k, 2*k+1
		buf[k] = uint64(b[w0/4][w0%4]) | uint64(b[w1/4][w1%4])<<32
	}
}

// qr is the (inlinable) ChaCha8 quarter round.
func qr(a, b, c, d uint32) (_a, _b, _c, _d uint32) {
	a += b
	d ^= a
	d = d<<16 | d>>16
	c += d
	b ^= c
	b = b<<12 | b>>20
	a += b
	d ^= a
	d = d<<8 | d>>24
	c += d
	b ^= c
	b = b<<7 | b>>25
	return a, b, c, d
}
