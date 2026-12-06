// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package flatecore

// Constants the decompressor shares with the compressor (M71 T3; T4
// moves them to deflate.go and huffman_bit_writer.go, as in Go).
const (
	maxMatchOffset = 1 << 15 // The largest match offset
	endBlockMarker = 256
)
