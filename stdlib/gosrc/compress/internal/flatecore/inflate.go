// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package flatecore is the DEFLATE decompressor and compressor of
// GBC's compress/flate, compress/gzip and compress/zlib (M71): Go
// 1.26.2's compress/flate ported by hand, with Go's algorithms, tables
// and level parameters, so the bytes are Go's. It is GBC-only (Go has
// no such package): gzip and zlib need the decompressor over their own
// buffered input and the compressor over their own output, which
// flate's public API cannot give them in GBC (flate.NewReader's result
// owns its stream).
//
// Restructuring (M68 T11; plans/active/M71-compression-archives.md):
//   - The stream is not held: Decompressor.Read is given the Input
//     (Go's bufio.Reader or the stream itself) and the stream, which
//     the caller holds (borrowed by gzip's Reader, owned by flate's).
//   - Go's hl/hd table pointers (to the sibling fields h1/h2 or to
//     the package-level fixed table) are a selector (fixed); the
//     fixed table is a package-level value computed in its
//     initializer and never written after.
//   - The bit reader (b, nb, roffset) is its own struct, so huffSym
//     borrows it mutably and a table shared, disjointly.
//   - step is an enum instead of a method value; dictDecoder.readFlush
//     returns a range of the window instead of a sub-slice (toRead is
//     that range); bits and codebits are arrays in the struct.
//   - Errors returned again by a later Read are dupErr's (a GBC error
//     has one owner).
//   - The compressor's restructuring is listed in deflate.go.
package flatecore

import (
	"io"
	"math/bits"
	"strconv"
)

const (
	maxCodeLen = 16 // max length of Huffman code
	// The next three numbers come from the RFC section 3.2.7, with the
	// additional proviso in section 3.2.5 which implies that distance codes
	// 30 and 31 should never occur in compressed data.
	maxNumLit  = 286
	maxNumDist = 30
	numCodes   = 19 // number of codes in Huffman meta-code
)

// fixedHuffmanDecoder is the fixed literal/length table (Go builds it
// under a sync.Once on first use; here in the initializer, read-only
// after).
var fixedHuffmanDecoder = makeFixedHuffmanDecoder()

// A CorruptInputError reports the presence of corrupt input at a given
// offset (flate's, which the wrappers return).
type CorruptInputError int64

func (e CorruptInputError) Error() string {
	return "flate: corrupt input before offset " + strconv.FormatInt(int64(e), 10)
}

// An InternalError reports an error in the flate code itself.
type InternalError string

func (e InternalError) Error() string { return "flate: internal error: " + string(e) }

// The data structure for decoding Huffman tables is based on that of
// zlib. There is a lookup table of a fixed bit width (huffmanChunkBits),
// For codes smaller than the table width, there are multiple entries
// (each combination of trailing bits has the same value). For codes
// larger than the table width, the table contains a link to an overflow
// table. The width of each entry in the link table is the maximum code
// size minus the chunk width.
//
// Note that you can do a lookup in the table even without all bits
// filled. Since the extra bits are zero, and the DEFLATE Huffman codes
// have the property that shorter codes come before longer ones, the
// bit length estimate in the result is a lower bound on the actual
// number of bits.
//
// See the following:
//	https://github.com/madler/zlib/raw/master/doc/algorithm.txt

// chunk & 15 is number of bits
// chunk >> 4 is value, including table link

const (
	huffmanChunkBits  = 9
	huffmanNumChunks  = 1 << huffmanChunkBits
	huffmanCountMask  = 15
	huffmanValueShift = 4
)

type huffmanDecoder struct {
	min      int                      // the minimum code length
	chunks   [huffmanNumChunks]uint32 // chunks as described above
	links    [][]uint32               // overflow links
	linkMask uint32                   // mask the width of the link table
}

// Initialize Huffman decoding tables from array of code lengths.
// Following this function, h is guaranteed to be initialized into a complete
// tree (i.e., neither over-subscribed nor under-subscribed). The exception is a
// degenerate case where the tree has only a single symbol with length 1. Empty
// trees are permitted.
//
//gbc:param lengths=view
func (h *huffmanDecoder) init(lengths []int) bool {
	if h.min != 0 {
		h.min = 0
		h.chunks = [huffmanNumChunks]uint32{}
		h.links = nil
		h.linkMask = 0
	}

	// Count number of codes of each length,
	// compute min and max length.
	var count [maxCodeLen]int
	var min, max int
	for _, n := range lengths {
		if n == 0 {
			continue
		}
		if min == 0 || n < min {
			min = n
		}
		if n > max {
			max = n
		}
		count[n]++
	}

	// Empty tree. The decompressor.huffSym function will fail later if the tree
	// is used. Technically, an empty tree is only valid for the HDIST tree and
	// not the HCLEN and HLIT tree. However, a stream with an empty HCLEN tree
	// is guaranteed to fail since it will attempt to use the tree to decode the
	// codes for the HLIT and HDIST trees. Similarly, an empty HLIT tree is
	// guaranteed to fail later since the compressed data section must be
	// composed of at least one symbol (the end-of-block marker).
	if max == 0 {
		return true
	}

	code := 0
	var nextcode [maxCodeLen]int
	for i := min; i <= max; i++ {
		code <<= 1
		nextcode[i] = code
		code += count[i]
	}

	// Check that the coding is complete (i.e., that we've
	// assigned all 2-to-the-max possible bit sequences).
	// Exception: To be compatible with zlib, we also need to
	// accept degenerate single-code codings. See also
	// TestDegenerateHuffmanCoding.
	if code != 1<<uint(max) && !(code == 1 && max == 1) {
		return false
	}

	h.min = min
	if max > huffmanChunkBits {
		numLinks := 1 << (uint(max) - huffmanChunkBits)
		h.linkMask = uint32(numLinks - 1)

		// create link tables
		link := nextcode[huffmanChunkBits+1] >> 1
		h.links = make([][]uint32, huffmanNumChunks-link)
		for j := uint(link); j < huffmanNumChunks; j++ {
			reverse := int(bits.Reverse16(uint16(j)))
			reverse >>= uint(16 - huffmanChunkBits)
			off := j - uint(link)
			h.chunks[reverse] = uint32(off<<huffmanValueShift | (huffmanChunkBits + 1))
			h.links[off] = make([]uint32, numLinks)
		}
	}

	for i, n := range lengths {
		if n == 0 {
			continue
		}
		code := nextcode[n]
		nextcode[n]++
		chunk := uint32(i<<huffmanValueShift | n)
		reverse := int(bits.Reverse16(uint16(code)))
		reverse >>= uint(16 - n)
		if n <= huffmanChunkBits {
			for off := reverse; off < len(h.chunks); off += 1 << uint(n) {
				h.chunks[off] = chunk
			}
		} else {
			j := reverse & (huffmanNumChunks - 1)
			value := h.chunks[j] >> huffmanValueShift
			reverse >>= huffmanChunkBits
			for off := reverse; off < len(h.links[value]); off += 1 << uint(n-huffmanChunkBits) {
				h.links[value][off] = chunk
			}
		}
	}

	return true
}

// The decompressor's steps (Go's step method values).
const (
	stepNextBlock = iota
	stepHuffmanBlock
	stepCopyData
)

// bitReader is the decompressor's input bit buffer: Go's decompressor
// fields b, nb and roffset.
type bitReader struct {
	roffset int64

	// Input bits, in top of b.
	b  uint32
	nb uint
}

// Decompressor is the state of a DEFLATE decompressor (Go's
// decompressor without its reader).
type Decompressor struct {
	br bitReader

	// Huffman decoders for literal/length, distance.
	h1, h2 huffmanDecoder

	// Length arrays used to define Huffman codes.
	bits     [maxNumLit + maxNumDist]int
	codebits [numCodes]int

	// Output history, buffer.
	dict dictDecoder

	// Temporary buffer (avoids repeated allocation).
	buf [4]byte

	// Next step in the decompression,
	// and decompression state.
	step      int
	stepState int
	final     bool
	err       error
	// toRead is dict.hist[toReadLo:toReadHi]
	toReadLo, toReadHi int
	// the tables of the current block: the fixed table (Go's hl =
	// &fixedHuffmanDecoder, hd = nil) or h1, h2
	fixed    bool
	copyLen  int
	copyDist int
}

// Reset prepares f to decompress a new stream with the preset
// dictionary dict (Go's NewReaderDict and Reset).
//
//gbc:param dict=view
func (f *Decompressor) Reset(dict []byte) {
	f.br = bitReader{}
	f.step = stepNextBlock
	f.stepState = 0
	f.final = false
	f.err = nil
	f.toReadLo, f.toReadHi = 0, 0
	f.fixed = false
	f.copyLen, f.copyDist = 0, 0
	f.dict.init(maxMatchOffset, dict)
}

func (f *Decompressor) nextBlock(in *Input, src io.Reader) {
	for f.br.nb < 1+2 {
		if f.err = f.br.moreBits(in, src); f.err != nil {
			return
		}
	}
	f.final = f.br.b&1 == 1
	f.br.b >>= 1
	typ := f.br.b & 3
	f.br.b >>= 2
	f.br.nb -= 1 + 2
	switch typ {
	case 0:
		f.dataBlock(in, src)
	case 1:
		// compressed, fixed Huffman tables
		f.fixed = true
		f.huffmanBlock(in, src)
	case 2:
		// compressed, dynamic Huffman tables
		if f.err = f.readHuffman(in, src); f.err != nil {
			break
		}
		f.fixed = false
		f.huffmanBlock(in, src)
	default:
		// 3 is reserved.
		f.err = CorruptInputError(f.br.roffset)
	}
}

// Read decompresses into b from src, through in.
//
//gbc:param src=ref
func (f *Decompressor) Read(in *Input, src io.Reader, b []byte) (int, error) {
	for {
		if f.toReadLo < f.toReadHi {
			n := copy(b, f.dict.hist[f.toReadLo:f.toReadHi])
			f.toReadLo += n
			if f.toReadLo == f.toReadHi {
				return n, f.stickyErr()
			}
			return n, nil
		}
		if f.err != nil {
			return 0, f.stickyErr()
		}
		switch f.step {
		case stepNextBlock:
			f.nextBlock(in, src)
		case stepHuffmanBlock:
			f.huffmanBlock(in, src)
		case stepCopyData:
			f.copyData(in, src)
		}
		if f.err != nil && f.toReadLo == f.toReadHi {
			f.toReadLo, f.toReadHi = f.dict.readFlush() // Flush what's left in case of error
		}
	}
}

// Close is Go's decompressor.Close.
func (f *Decompressor) Close() error {
	if f.err == io.EOF {
		return nil
	}
	return f.stickyErr()
}

// Err reports whether the decompressor stopped (its error, nil while it
// runs; io.EOF at the end of the stream), without returning it.
func (f *Decompressor) Err() bool { return f.err != nil }

// stickyErr returns f.err again (dupErr).
func (f *Decompressor) stickyErr() error {
	//gbc:take
	err, keep := dupErr(f.err)
	f.err = keep
	return err
}

// RFC 1951 section 3.2.7.
// Compression with dynamic Huffman codes

var codeOrder = [...]int{16, 17, 18, 0, 8, 7, 9, 6, 10, 5, 11, 4, 12, 3, 13, 2, 14, 1, 15}

func (f *Decompressor) readHuffman(in *Input, src io.Reader) error {
	// HLIT[5], HDIST[5], HCLEN[4].
	for f.br.nb < 5+5+4 {
		if err := f.br.moreBits(in, src); err != nil {
			return err
		}
	}
	nlit := int(f.br.b&0x1F) + 257
	if nlit > maxNumLit {
		return CorruptInputError(f.br.roffset)
	}
	f.br.b >>= 5
	ndist := int(f.br.b&0x1F) + 1
	if ndist > maxNumDist {
		return CorruptInputError(f.br.roffset)
	}
	f.br.b >>= 5
	nclen := int(f.br.b&0xF) + 4
	// numCodes is 19, so nclen is always valid.
	f.br.b >>= 4
	f.br.nb -= 5 + 5 + 4

	// (HCLEN+4)*3 bits: code lengths in the magic codeOrder order.
	for i := 0; i < nclen; i++ {
		for f.br.nb < 3 {
			if err := f.br.moreBits(in, src); err != nil {
				return err
			}
		}
		f.codebits[codeOrder[i]] = int(f.br.b & 0x7)
		f.br.b >>= 3
		f.br.nb -= 3
	}
	for i := nclen; i < len(codeOrder); i++ {
		f.codebits[codeOrder[i]] = 0
	}
	if !f.h1.init(f.codebits[0:]) {
		return CorruptInputError(f.br.roffset)
	}

	// HLIT + 257 code lengths, HDIST + 1 code lengths,
	// using the code length Huffman code.
	for i, n := 0, nlit+ndist; i < n; {
		x, err := f.br.huffSym(in, src, &f.h1)
		if err != nil {
			return err
		}
		if x < 16 {
			// Actual length.
			f.bits[i] = x
			i++
			continue
		}
		// Repeat previous length or zero.
		var rep int
		var nb uint
		var b int
		switch x {
		default:
			return InternalError("unexpected length code")
		case 16:
			rep = 3
			nb = 2
			if i == 0 {
				return CorruptInputError(f.br.roffset)
			}
			b = f.bits[i-1]
		case 17:
			rep = 3
			nb = 3
			b = 0
		case 18:
			rep = 11
			nb = 7
			b = 0
		}
		for f.br.nb < nb {
			if err := f.br.moreBits(in, src); err != nil {
				return err
			}
		}
		rep += int(f.br.b & uint32(1<<nb-1))
		f.br.b >>= nb
		f.br.nb -= nb
		if i+rep > n {
			return CorruptInputError(f.br.roffset)
		}
		for j := 0; j < rep; j++ {
			f.bits[i] = b
			i++
		}
	}

	if !f.h1.init(f.bits[0:nlit]) || !f.h2.init(f.bits[nlit:nlit+ndist]) {
		return CorruptInputError(f.br.roffset)
	}

	// As an optimization, we can initialize the min bits to read at a time
	// for the HLIT tree to the length of the EOB marker since we know that
	// every block must terminate with one. This preserves the property that
	// we never read any extra bytes after the end of the DEFLATE stream.
	if f.h1.min < f.bits[endBlockMarker] {
		f.h1.min = f.bits[endBlockMarker]
	}

	return nil
}

// litSym decodes a literal/length symbol with the current block's table.
func (f *Decompressor) litSym(in *Input, src io.Reader) (int, error) {
	if f.fixed {
		return f.br.huffSym(in, src, fixedHuffmanDecoder)
	}
	return f.br.huffSym(in, src, &f.h1)
}

// Decode a single Huffman block from f.
// hl and hd are the Huffman states for the lit/length values
// and the distance values, respectively. If hd == nil, using the
// fixed distance encoding associated with fixed Huffman blocks.
func (f *Decompressor) huffmanBlock(in *Input, src io.Reader) {
	const (
		stateInit = iota // Zero value must be stateInit
		stateDict
	)

	switch f.stepState {
	case stateInit:
		goto readLiteral
	case stateDict:
		goto copyHistory
	}

readLiteral:
	// Read literal and/or (length, distance) according to RFC section 3.2.3.
	{
		v, err := f.litSym(in, src)
		if err != nil {
			f.err = err
			return
		}
		var n uint // number of bits extra
		var length int
		switch {
		case v < 256:
			f.dict.writeByte(byte(v))
			if f.dict.availWrite() == 0 {
				f.toReadLo, f.toReadHi = f.dict.readFlush()
				f.step = stepHuffmanBlock
				f.stepState = stateInit
				return
			}
			goto readLiteral
		case v == 256:
			f.finishBlock()
			return
		// otherwise, reference to older data
		case v < 265:
			length = v - (257 - 3)
			n = 0
		case v < 269:
			length = v*2 - (265*2 - 11)
			n = 1
		case v < 273:
			length = v*4 - (269*4 - 19)
			n = 2
		case v < 277:
			length = v*8 - (273*8 - 35)
			n = 3
		case v < 281:
			length = v*16 - (277*16 - 67)
			n = 4
		case v < 285:
			length = v*32 - (281*32 - 131)
			n = 5
		case v < maxNumLit:
			length = 258
			n = 0
		default:
			f.err = CorruptInputError(f.br.roffset)
			return
		}
		if n > 0 {
			for f.br.nb < n {
				if err = f.br.moreBits(in, src); err != nil {
					f.err = err
					return
				}
			}
			length += int(f.br.b & uint32(1<<n-1))
			f.br.b >>= n
			f.br.nb -= n
		}

		var dist int
		if f.fixed {
			for f.br.nb < 5 {
				if err = f.br.moreBits(in, src); err != nil {
					f.err = err
					return
				}
			}
			dist = int(bits.Reverse8(uint8(f.br.b & 0x1F << 3)))
			f.br.b >>= 5
			f.br.nb -= 5
		} else {
			if dist, err = f.br.huffSym(in, src, &f.h2); err != nil {
				f.err = err
				return
			}
		}

		switch {
		case dist < 4:
			dist++
		case dist < maxNumDist:
			nb := uint(dist-2) >> 1
			// have 1 bit in bottom of dist, need nb more.
			extra := (dist & 1) << nb
			for f.br.nb < nb {
				if err = f.br.moreBits(in, src); err != nil {
					f.err = err
					return
				}
			}
			extra |= int(f.br.b & uint32(1<<nb-1))
			f.br.b >>= nb
			f.br.nb -= nb
			dist = 1<<(nb+1) + 1 + extra
		default:
			f.err = CorruptInputError(f.br.roffset)
			return
		}

		// No check on length; encoding can be prescient.
		if dist > f.dict.histSize() {
			f.err = CorruptInputError(f.br.roffset)
			return
		}

		f.copyLen, f.copyDist = length, dist
		goto copyHistory
	}

copyHistory:
	// Perform a backwards copy according to RFC section 3.2.3.
	{
		cnt := f.dict.tryWriteCopy(f.copyDist, f.copyLen)
		if cnt == 0 {
			cnt = f.dict.writeCopy(f.copyDist, f.copyLen)
		}
		f.copyLen -= cnt

		if f.dict.availWrite() == 0 || f.copyLen > 0 {
			f.toReadLo, f.toReadHi = f.dict.readFlush()
			f.step = stepHuffmanBlock // We need to continue this work
			f.stepState = stateDict
			return
		}
		goto readLiteral
	}
}

// Copy a single uncompressed data block from input to output.
func (f *Decompressor) dataBlock(in *Input, src io.Reader) {
	// Uncompressed.
	// Discard current half-byte.
	f.br.nb = 0
	f.br.b = 0

	// Length then ones-complement of length.
	nr, err := in.ReadFull(src, f.buf[0:4])
	f.br.roffset += int64(nr)
	if err != nil {
		f.err = noEOF(err)
		return
	}
	n := int(f.buf[0]) | int(f.buf[1])<<8
	nn := int(f.buf[2]) | int(f.buf[3])<<8
	if uint16(nn) != uint16(^n) {
		f.err = CorruptInputError(f.br.roffset)
		return
	}

	if n == 0 {
		f.toReadLo, f.toReadHi = f.dict.readFlush()
		f.finishBlock()
		return
	}

	f.copyLen = n
	f.copyData(in, src)
}

// copyData copies f.copyLen bytes from the underlying reader into f.hist.
// It pauses for reads when f.hist is full.
func (f *Decompressor) copyData(in *Input, src io.Reader) {
	lo := f.dict.wrPos
	hi := len(f.dict.hist)
	if hi-lo > f.copyLen {
		hi = lo + f.copyLen
	}

	cnt, err := in.ReadFull(src, f.dict.hist[lo:hi])
	f.br.roffset += int64(cnt)
	f.copyLen -= cnt
	f.dict.writeMark(cnt)
	if err != nil {
		f.err = noEOF(err)
		return
	}

	if f.dict.availWrite() == 0 || f.copyLen > 0 {
		f.toReadLo, f.toReadHi = f.dict.readFlush()
		f.step = stepCopyData
		return
	}
	f.finishBlock()
}

func (f *Decompressor) finishBlock() {
	if f.final {
		if f.dict.availRead() > 0 {
			f.toReadLo, f.toReadHi = f.dict.readFlush()
		}
		f.err = io.EOF
	}
	f.step = stepNextBlock
}

// noEOF returns err, unless err == io.EOF, in which case it returns io.ErrUnexpectedEOF.
func noEOF(e error) error {
	if e == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return e
}

func (br *bitReader) moreBits(in *Input, src io.Reader) error {
	c, err := in.ByteFrom(src)
	if err != nil {
		return noEOF(err)
	}
	br.roffset++
	br.b |= uint32(c) << br.nb
	br.nb += 8
	return nil
}

// Read the next Huffman-encoded symbol from f according to h.
//
//gbc:param h=ref
func (br *bitReader) huffSym(in *Input, src io.Reader, h *huffmanDecoder) (int, error) {
	// Since a huffmanDecoder can be empty or be composed of a degenerate tree
	// with single element, huffSym must error on these two edge cases. In both
	// cases, the chunks slice will be 0 for the invalid sequence, leading it
	// satisfy the n == 0 check below.
	n := uint(h.min)
	// Optimization. Compiler isn't smart enough to keep f.b,f.nb in registers,
	// but is smart enough to keep local variables in registers, so use nb and b,
	// inline call to moreBits and reassign b,nb back to f on return.
	nb, b := br.nb, br.b
	for {
		for nb < n {
			c, err := in.ByteFrom(src)
			if err != nil {
				br.b = b
				br.nb = nb
				return 0, noEOF(err)
			}
			br.roffset++
			b |= uint32(c) << (nb & 31)
			nb += 8
		}
		chunk := h.chunks[b&(huffmanNumChunks-1)]
		n = uint(chunk & huffmanCountMask)
		if n > huffmanChunkBits {
			chunk = h.links[chunk>>huffmanValueShift][(b>>huffmanChunkBits)&h.linkMask]
			n = uint(chunk & huffmanCountMask)
		}
		if n <= nb {
			if n == 0 {
				br.b = b
				br.nb = nb
				return 0, CorruptInputError(br.roffset)
			}
			br.b = b >> (n & 31)
			br.nb = nb - n
			return int(chunk >> huffmanValueShift), nil
		}
	}
}

func makeFixedHuffmanDecoder() *huffmanDecoder {
	// These come from the RFC section 3.2.6.
	var bits [288]int
	for i := 0; i < 144; i++ {
		bits[i] = 8
	}
	for i := 144; i < 256; i++ {
		bits[i] = 9
	}
	for i := 256; i < 280; i++ {
		bits[i] = 7
	}
	for i := 280; i < 288; i++ {
		bits[i] = 8
	}
	h := new(huffmanDecoder)
	h.init(bits[:])
	return h
}
