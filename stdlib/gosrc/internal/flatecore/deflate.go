// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package flatecore

// The compressor (Go 1.26.2's deflate.go, deflatefast.go,
// huffman_bit_writer.go, huffman_code.go and token.go), restructured
// for GBC (M71 T4) with Go's algorithms, so the bytes are Go's:
//   - The huffmanBitWriter writes into an owned buffer (bitWriter.out)
//     instead of a writer; Compressor.Drain writes it to the caller's
//     stream after each call, and an error from the stream becomes the
//     compressor's from then on, as in Go. Its bit sink (bits, bytes,
//     out, err) is its own struct, bitWriter, so a code table can be
//     read while the sink is written.
//   - The fill and step method values and bulkHasher are enums or
//     direct calls; the encoders Go passes as pointers (the fixed ones,
//     huffOffset or the writer's) are chosen by a flag (useFixed,
//     huffOff); huffOffset and the fixed encoders are package-level
//     values computed in their initializers and never written after.
//   - Go appends endBlockMarker to the token slice; indexTokens counts
//     it and writeTokens writes it instead. Go's nil input for "not
//     storable" is a flag (stored); writeBlock and writeStoredBlock
//     read d.tokens and d.window themselves.
//   - hashHead and hashPrev are slices allocated by initDeflate (Go:
//     arrays in the compressor, which Go allocates on the heap; a GBC
//     Writer is a value) and updated by index (Go: pointers into
//     them); copies within the window are loops; load32/load64 index
//     instead of re-slicing with a capacity, and deflateFast's prev is
//     refilled by an append; deflateFast.table is a slice allocated by
//     newDeflateFast (Go: an array, 128 KiB, which as a value made
//     newDeflateFast's C frame larger than a goroutine stack); bitCounts and
//     assignEncodingAndSize are functions of the tables they fill, and
//     the literal sorts use slices.SortFunc (total orders, so Go's
//     results).
//   - Stored errors returned again go through dupErr.

import (
	"errors"
	"fmt"
	"io"
	"math"
)

const (
	NoCompression      = 0
	BestSpeed          = 1
	BestCompression    = 9
	DefaultCompression = -1

	// HuffmanOnly disables Lempel-Ziv match searching and only performs Huffman
	// entropy encoding. This mode is useful in compressing data that has
	// already been compressed with an LZ style algorithm (e.g. Snappy or LZ4)
	// that lacks an entropy encoder. Compression gains are achieved when
	// certain bytes in the input stream occur more frequently than others.
	//
	// Note that HuffmanOnly produces a compressed output that is
	// RFC 1951 compliant. That is, any valid DEFLATE decompressor will
	// continue to be able to decompress this output.
	HuffmanOnly = -2
)

const (
	logWindowSize = 15
	windowSize    = 1 << logWindowSize
	windowMask    = windowSize - 1

	// The LZ77 step produces a sequence of literal tokens and <length, offset>
	// pair tokens. The offset is also known as distance. The underlying wire
	// format limits the range of lengths and offsets. For example, there are
	// 256 legitimate lengths: those in the range [3, 258]. This package's
	// compressor uses a higher minimum match length, enabling optimizations
	// such as finding matches via 32-bit loads and compares.
	baseMatchLength = 3       // The smallest match length per the RFC section 3.2.5
	minMatchLength  = 4       // The smallest match length that the compressor actually emits
	maxMatchLength  = 258     // The largest match length
	baseMatchOffset = 1       // The smallest match offset
	maxMatchOffset  = 1 << 15 // The largest match offset

	// The maximum number of tokens we put into a single flate block, just to
	// stop things from getting too large.
	maxFlateBlockTokens = 1 << 14
	maxStoreBlockSize   = 65535
	hashBits            = 17 // After 17 performance degrades
	hashSize            = 1 << hashBits
	hashMask            = (1 << hashBits) - 1
	maxHashOffset       = 1 << 24

	skipNever = math.MaxInt32
)

type compressionLevel struct {
	level, good, lazy, nice, chain, fastSkipHashing int
}

var levels = []compressionLevel{
	{0, 0, 0, 0, 0, 0}, // NoCompression.
	{1, 0, 0, 0, 0, 0}, // BestSpeed uses a custom algorithm; see deflatefast.go.
	// For levels 2-3 we don't bother trying with lazy matches.
	{2, 4, 0, 16, 8, 5},
	{3, 4, 0, 32, 32, 6},
	// Levels 4-9 use increasingly more lazy matching
	// and increasingly stringent conditions for "good enough".
	{4, 4, 4, 16, 16, skipNever},
	{5, 8, 16, 32, 32, skipNever},
	{6, 8, 16, 128, 128, skipNever},
	{7, 8, 32, 128, 256, skipNever},
	{8, 32, 128, 258, 1024, skipNever},
	{9, 32, 258, 258, 4096, skipNever},
}

type compressor struct {
	compressionLevel

	w *huffmanBitWriter

	// compression algorithm
	fillKind  int          // copy data to window (Go's fill)
	stepKind  int          // process window (Go's step)
	bestSpeed *deflateFast // Encoder for BestSpeed

	// input window: unprocessed data is window[index:windowEnd]
	index         int
	window        []byte
	windowEnd     int
	blockStart    int  // window index where current tokens start
	byteAvailable bool // if true, still need to process window[index-1].

	sync bool // requesting flush

	// queued output tokens
	tokens []token

	// deflate state
	length         int
	offset         int
	maxInsertIndex int
	err            error

	// Input hash chains
	// hashHead[hashValue] contains the largest inputIndex with the specified hash value
	// If hashHead[hashValue] is within the current window, then
	// hashPrev[hashHead[hashValue] & windowMask] contains the previous index
	// with the same hash value.
	// These are large and do not contain pointers, so put them
	// near the end of the struct so the GC has to scan less.
	chainHead  int
	hashHead   []uint32 // hashSize entries (Go: an array; GBC: allocated, as the value moves)
	hashPrev   []uint32 // windowSize entries (Go: an array)
	hashOffset int

	// hashMatch must be able to contain hashes for the maximum match length.
	hashMatch [maxMatchLength - 1]uint32
}

func (d *compressor) fillDeflate(b []byte) int {
	if d.index >= 2*windowSize-(minMatchLength+maxMatchLength) {
		// shift the window by windowSize
		// (GBC: a loop for Go's copy within one slice)
		for i := 0; i < windowSize; i++ {
			d.window[i] = d.window[windowSize+i]
		}
		d.index -= windowSize
		d.windowEnd -= windowSize
		if d.blockStart >= windowSize {
			d.blockStart -= windowSize
		} else {
			d.blockStart = math.MaxInt32
		}
		d.hashOffset += windowSize
		if d.hashOffset > maxHashOffset {
			delta := d.hashOffset - 1
			d.hashOffset -= delta
			d.chainHead -= delta

			// Iterate over slices instead of arrays to avoid copying
			// the entire table onto the stack (Issue #18625).
			for i := range d.hashPrev {
				v := d.hashPrev[i]
				if int(v) > delta {
					d.hashPrev[i] = uint32(int(v) - delta)
				} else {
					d.hashPrev[i] = 0
				}
			}
			for i := range d.hashHead {
				v := d.hashHead[i]
				if int(v) > delta {
					d.hashHead[i] = uint32(int(v) - delta)
				} else {
					d.hashHead[i] = 0
				}
			}
		}
	}
	n := copy(d.window[d.windowEnd:], b)
	d.windowEnd += n
	return n
}

// (GBC: writes d.tokens, which Go passes)
func (d *compressor) writeBlock(index int) error {
	if index > 0 {
		// Go passes a nil window when blockStart > index: stored is
		// false then (a GBC view is never nil)
		stored := d.blockStart <= index
		lo := d.blockStart
		if !stored {
			lo = index
		}
		d.blockStart = index
		d.w.writeBlock(d.tokens, false, d.window[lo:index], stored)
		return d.w.bw.stickyErr()
	}
	return nil
}

// fillWindow will fill the current window with the supplied
// dictionary and calculate all hashes.
// This is much faster than doing a full encode.
// Should only be used after a reset.
func (d *compressor) fillWindow(b []byte) {
	// Do not fill window if we are in store-only mode.
	if d.compressionLevel.level < 2 {
		return
	}
	if d.index != 0 || d.windowEnd != 0 {
		panic("internal error: fillWindow called with stale data")
	}

	// If we are given too much, cut it.
	if len(b) > windowSize {
		b = b[len(b)-windowSize:]
	}
	// Add all to window.
	n := copy(d.window, b)

	// Calculate 256 hashes at the time (more L1 cache hits)
	loops := (n + 256 - minMatchLength) / 256
	for j := 0; j < loops; j++ {
		index := j * 256
		end := index + 256 + minMatchLength - 1
		if end > n {
			end = n
		}
		toCheck := d.window[index:end]
		dstSize := len(toCheck) - minMatchLength + 1

		if dstSize <= 0 {
			continue
		}

		dst := d.hashMatch[:dstSize]
		bulkHash4(toCheck, dst)
		for i, val := range dst {
			di := i + index
			hh := val & hashMask
			// Get previous value with the same hash.
			// Our chain should point to the previous value.
			d.hashPrev[di&windowMask] = d.hashHead[hh]
			// Set the head of the hash chain to us.
			d.hashHead[hh] = uint32(di + d.hashOffset)
		}
	}
	// Update window information.
	d.windowEnd = n
	d.index = n
}

// Try to find a match starting at index whose length is greater than prevSize.
// We only look at chainCount possibilities before giving up.
func (d *compressor) findMatch(pos int, prevHead int, prevLength int, lookahead int) (length, offset int, ok bool) {
	minMatchLook := maxMatchLength
	if lookahead < minMatchLook {
		minMatchLook = lookahead
	}

	win := d.window[0 : pos+minMatchLook]

	// We quit when we get a match that's at least nice long
	nice := len(win) - pos
	if d.nice < nice {
		nice = d.nice
	}

	// If we've got a match that's good enough, only look in 1/4 the chain.
	tries := d.chain
	length = prevLength
	if length >= d.good {
		tries >>= 2
	}

	wEnd := win[pos+length]
	wPos := win[pos:]
	minIndex := pos - windowSize

	for i := prevHead; tries > 0; tries-- {
		if wEnd == win[i+length] {
			n := matchLen(win[i:], wPos, minMatchLook)

			if n > length && (n > minMatchLength || pos-i <= 4096) {
				length = n
				offset = pos - i
				ok = true
				if n >= nice {
					// The match is good enough that we don't try to find a better one.
					break
				}
				wEnd = win[pos+n]
			}
		}
		if i == minIndex {
			// hashPrev[i & windowMask] has already been overwritten, so stop now.
			break
		}
		i = int(d.hashPrev[i&windowMask]) - d.hashOffset
		if i < minIndex || i < 0 {
			break
		}
	}
	return
}

// (GBC: writes d.window[:n], which Go passes)
func (d *compressor) writeStoredBlock(n int) error {
	if d.w.bw.writeStoredHeader(n, false); d.w.bw.err != nil {
		return d.w.bw.stickyErr()
	}
	d.w.bw.writeBytes(d.window[:n])
	return d.w.bw.stickyErr()
}

const hashmul = 0x1e35a7bd

// hash4 returns a hash representation of the first 4 bytes
// of the supplied slice.
// The caller must ensure that len(b) >= 4.
func hash4(b []byte) uint32 {
	return ((uint32(b[3]) | uint32(b[2])<<8 | uint32(b[1])<<16 | uint32(b[0])<<24) * hashmul) >> (32 - hashBits)
}

// bulkHash4 will compute hashes using the same
// algorithm as hash4.
func bulkHash4(b []byte, dst []uint32) {
	if len(b) < minMatchLength {
		return
	}
	hb := uint32(b[3]) | uint32(b[2])<<8 | uint32(b[1])<<16 | uint32(b[0])<<24
	dst[0] = (hb * hashmul) >> (32 - hashBits)
	end := len(b) - minMatchLength + 1
	for i := 1; i < end; i++ {
		hb = (hb << 8) | uint32(b[i+3])
		dst[i] = (hb * hashmul) >> (32 - hashBits)
	}
}

// matchLen returns the number of matching bytes in a and b
// up to length 'max'. Both slices must be at least 'max'
// bytes in size.
func matchLen(a, b []byte, max int) int {
	a = a[:max]
	b = b[:len(a)]
	for i, av := range a {
		if b[i] != av {
			return i
		}
	}
	return max
}

// encSpeed will compress and store the currently added data,
// if enough has been accumulated or we at the end of the stream.
// Any error that occurred will be in d.err
func (d *compressor) encSpeed() {
	// We only compress if we have maxStoreBlockSize.
	if d.windowEnd < maxStoreBlockSize {
		if !d.sync {
			return
		}

		// Handle small sizes.
		if d.windowEnd < 128 {
			switch {
			case d.windowEnd == 0:
				return
			case d.windowEnd <= 16:
				end := d.windowEnd
				d.err = d.writeStoredBlock(end)
			default:
				d.w.writeBlockHuff(false, d.window[:d.windowEnd])
				d.err = d.w.bw.stickyErr()
			}
			d.windowEnd = 0
			d.bestSpeed.reset()
			return
		}

	}
	// Encode the block.
	d.tokens = d.tokens[:0]
	//gbc:take
	d.tokens = d.bestSpeed.encode(d.tokens, d.window[:d.windowEnd])

	// If we removed less than 1/16th, Huffman compress the block.
	if len(d.tokens) > d.windowEnd-(d.windowEnd>>4) {
		d.w.writeBlockHuff(false, d.window[:d.windowEnd])
	} else {
		d.w.writeBlockDynamic(d.tokens, false, d.window[:d.windowEnd], true)
	}
	d.err = d.w.bw.stickyErr()
	d.windowEnd = 0
}

func (d *compressor) initDeflate() {
	d.hashHead = make([]uint32, hashSize)
	d.hashPrev = make([]uint32, windowSize)
	d.window = make([]byte, 2*windowSize)
	d.hashOffset = 1
	d.tokens = make([]token, 0, maxFlateBlockTokens+1)
	d.length = minMatchLength - 1
	d.offset = 0
	d.byteAvailable = false
	d.index = 0
	d.chainHead = -1
}

func (d *compressor) deflate() {
	if d.windowEnd-d.index < minMatchLength+maxMatchLength && !d.sync {
		return
	}

	d.maxInsertIndex = d.windowEnd - (minMatchLength - 1)

Loop:
	for {
		if d.index > d.windowEnd {
			panic("index > windowEnd")
		}
		lookahead := d.windowEnd - d.index
		if lookahead < minMatchLength+maxMatchLength {
			if !d.sync {
				break Loop
			}
			if d.index > d.windowEnd {
				panic("index > windowEnd")
			}
			if lookahead == 0 {
				// Flush current output block if any.
				if d.byteAvailable {
					// There is still one pending token that needs to be flushed
					d.tokens = append(d.tokens, literalToken(uint32(d.window[d.index-1])))
					d.byteAvailable = false
				}
				if len(d.tokens) > 0 {
					blockEnd := d.index
					if d.err = d.writeBlock(blockEnd); d.err != nil {
						return
					}
					d.tokens = d.tokens[:0]
				}
				break Loop
			}
		}
		if d.index < d.maxInsertIndex {
			// Update the hash
			hash := hash4(d.window[d.index : d.index+minMatchLength])
			hh := hash & hashMask
			d.chainHead = int(d.hashHead[hh])
			d.hashPrev[d.index&windowMask] = uint32(d.chainHead)
			d.hashHead[hh] = uint32(d.index + d.hashOffset)
		}
		prevLength := d.length
		prevOffset := d.offset
		d.length = minMatchLength - 1
		d.offset = 0
		minIndex := d.index - windowSize
		if minIndex < 0 {
			minIndex = 0
		}

		if d.chainHead-d.hashOffset >= minIndex &&
			(d.fastSkipHashing != skipNever && lookahead > minMatchLength-1 ||
				d.fastSkipHashing == skipNever && lookahead > prevLength && prevLength < d.lazy) {
			if newLength, newOffset, ok := d.findMatch(d.index, d.chainHead-d.hashOffset, minMatchLength-1, lookahead); ok {
				d.length = newLength
				d.offset = newOffset
			}
		}
		if d.fastSkipHashing != skipNever && d.length >= minMatchLength ||
			d.fastSkipHashing == skipNever && prevLength >= minMatchLength && d.length <= prevLength {
			// There was a match at the previous step, and the current match is
			// not better. Output the previous match.
			if d.fastSkipHashing != skipNever {
				d.tokens = append(d.tokens, matchToken(uint32(d.length-baseMatchLength), uint32(d.offset-baseMatchOffset)))
			} else {
				d.tokens = append(d.tokens, matchToken(uint32(prevLength-baseMatchLength), uint32(prevOffset-baseMatchOffset)))
			}
			// Insert in the hash table all strings up to the end of the match.
			// index and index-1 are already inserted. If there is not enough
			// lookahead, the last two strings are not inserted into the hash
			// table.
			if d.length <= d.fastSkipHashing {
				var newIndex int
				if d.fastSkipHashing != skipNever {
					newIndex = d.index + d.length
				} else {
					newIndex = d.index + prevLength - 1
				}
				index := d.index
				for index++; index < newIndex; index++ {
					if index < d.maxInsertIndex {
						hash := hash4(d.window[index : index+minMatchLength])
						// Get previous value with the same hash.
						// Our chain should point to the previous value.
						hh := hash & hashMask
						d.hashPrev[index&windowMask] = d.hashHead[hh]
						// Set the head of the hash chain to us.
						d.hashHead[hh] = uint32(index + d.hashOffset)
					}
				}
				d.index = index

				if d.fastSkipHashing == skipNever {
					d.byteAvailable = false
					d.length = minMatchLength - 1
				}
			} else {
				// For matches this long, we don't bother inserting each individual
				// item into the table.
				d.index += d.length
			}
			if len(d.tokens) == maxFlateBlockTokens {
				// The block includes the current character
				blockEnd := d.index
				if d.err = d.writeBlock(blockEnd); d.err != nil {
					return
				}
				d.tokens = d.tokens[:0]
			}
		} else {
			if d.fastSkipHashing != skipNever || d.byteAvailable {
				i := d.index - 1
				if d.fastSkipHashing != skipNever {
					i = d.index
				}
				d.tokens = append(d.tokens, literalToken(uint32(d.window[i])))
				if len(d.tokens) == maxFlateBlockTokens {
					if d.err = d.writeBlock(i + 1); d.err != nil {
						return
					}
					d.tokens = d.tokens[:0]
				}
			}
			d.index++
			if d.fastSkipHashing == skipNever {
				d.byteAvailable = true
			}
		}
	}
}

func (d *compressor) fillStore(b []byte) int {
	n := copy(d.window[d.windowEnd:], b)
	d.windowEnd += n
	return n
}

func (d *compressor) store() {
	if d.windowEnd > 0 && (d.windowEnd == maxStoreBlockSize || d.sync) {
		end := d.windowEnd
		d.err = d.writeStoredBlock(end)
		d.windowEnd = 0
	}
}

// storeHuff compresses and stores the currently added data
// when the d.window is full or we are at the end of the stream.
// Any error that occurred will be in d.err
func (d *compressor) storeHuff() {
	if d.windowEnd < len(d.window) && !d.sync || d.windowEnd == 0 {
		return
	}
	d.w.writeBlockHuff(false, d.window[:d.windowEnd])
	d.err = d.w.bw.stickyErr()
	d.windowEnd = 0
}

func (d *compressor) write(b []byte) (n int, err error) {
	if d.err != nil {
		return 0, d.stickyErr()
	}
	n = len(b)
	for len(b) > 0 {
		d.doStep()
		b = b[d.doFill(b):]
		if d.err != nil {
			return 0, d.stickyErr()
		}
	}
	return n, nil
}

func (d *compressor) syncFlush() error {
	if d.err != nil {
		return d.stickyErr()
	}
	d.sync = true
	d.doStep()
	if d.err == nil {
		d.w.bw.writeStoredHeader(0, false)
		d.w.bw.flush()
		d.err = d.w.bw.stickyErr()
	}
	d.sync = false
	return d.stickyErr()
}

func (d *compressor) init(level int) (err error) {
	d.w = newHuffmanBitWriter()

	switch {
	case level == NoCompression:
		d.window = make([]byte, maxStoreBlockSize)
		d.fillKind = fillStore
		d.stepKind = stepStore
	case level == HuffmanOnly:
		d.window = make([]byte, maxStoreBlockSize)
		d.fillKind = fillStore
		d.stepKind = stepStoreHuff
	case level == BestSpeed:
		d.compressionLevel = levels[level]
		d.window = make([]byte, maxStoreBlockSize)
		d.fillKind = fillStore
		d.stepKind = stepEncSpeed
		d.bestSpeed = newDeflateFast()
		d.tokens = make([]token, maxStoreBlockSize)
	case level == DefaultCompression:
		level = 6
		fallthrough
	case 2 <= level && level <= 9:
		d.compressionLevel = levels[level]
		d.initDeflate()
		d.fillKind = fillDeflate
		d.stepKind = stepDeflate
	default:
		return fmt.Errorf("flate: invalid compression level %d: want value in range [-2, 9]", level)
	}
	return nil
}

func (d *compressor) reset() {
	d.w.reset()
	d.sync = false
	d.err = nil
	switch d.compressionLevel.level {
	case NoCompression:
		d.windowEnd = 0
	case BestSpeed:
		d.windowEnd = 0
		d.tokens = d.tokens[:0]
		d.bestSpeed.reset()
	default:
		d.chainHead = -1
		clear(d.hashHead)
		clear(d.hashPrev)
		d.hashOffset = 1
		d.index, d.windowEnd = 0, 0
		d.blockStart, d.byteAvailable = 0, false
		d.tokens = d.tokens[:0]
		d.length = minMatchLength - 1
		d.offset = 0
		d.maxInsertIndex = 0
	}
}

func (d *compressor) close() error {
	if d.err == errWriterClosed {
		return nil
	}
	if d.err != nil {
		return d.stickyErr()
	}
	d.sync = true
	d.doStep()
	if d.err != nil {
		return d.stickyErr()
	}
	if d.w.bw.writeStoredHeader(0, true); d.w.bw.err != nil {
		return d.w.bw.stickyErr()
	}
	d.w.bw.flush()
	if d.w.bw.err != nil {
		return d.w.bw.stickyErr()
	}
	d.err = errWriterClosed
	return nil
}

// The compressor's fill and step functions (Go's method values).
const (
	fillStore = iota
	fillDeflate
)

const (
	stepStore = iota
	stepStoreHuff
	stepEncSpeed
	stepDeflate
)

// doStep runs the compressor's step (Go's d.step(d)).
func (d *compressor) doStep() {
	switch d.stepKind {
	case stepStore:
		d.store()
	case stepStoreHuff:
		d.storeHuff()
	case stepEncSpeed:
		d.encSpeed()
	case stepDeflate:
		d.deflate()
	}
}

// doFill runs the compressor's fill (Go's d.fill(d, b)).
//
//gbc:param b=view
func (d *compressor) doFill(b []byte) int {
	if d.fillKind == fillDeflate {
		return d.fillDeflate(b)
	}
	return d.fillStore(b)
}

// Compressor is the state of a DEFLATE compressor (Go's flate.Writer
// without its writer): its output collects in an owned buffer that the
// caller writes to its stream with Drain.
type Compressor struct {
	d       compressor
	dict    []byte
	hasDict bool // made by NewWriterDict
	bad     bool // Init failed: Reset keeps the error
}

// Init is NewWriter (dict nil) or NewWriterDict.
//
//gbc:param dict=view
func (c *Compressor) Init(level int, dict []byte, hasDict bool) error {
	if err := c.d.init(level); err != nil {
		// Go returns no Writer; this one fails every call (GBC)
		c.d.err = errors.New(err.Error())
		c.bad = true
		return err
	}
	if hasDict {
		c.d.fillWindow(dict)
		c.dict = append(c.dict, dict...) // duplicate dictionary for Reset method.
		c.hasDict = true
	}
	return nil
}

// Write is flate.Writer.Write.
//
//gbc:param data=view
func (c *Compressor) Write(data []byte) (n int, err error) {
	return c.d.write(data)
}

// Flush is flate.Writer.Flush.
func (c *Compressor) Flush() error {
	return c.d.syncFlush()
}

// Close is flate.Writer.Close.
func (c *Compressor) Close() error {
	return c.d.close()
}

// Reset is flate.Writer.Reset (the output buffer is emptied).
func (c *Compressor) Reset() {
	if c.bad {
		return
	}
	c.d.reset()
	if c.hasDict {
		c.d.fillWindow(c.dict)
	}
}

// Drain writes the compressed bytes produced so far to dst (Go's
// huffmanBitWriter writes them as it goes; a short write without an
// error is ignored, as there). An error from dst is the compressor's
// from then on, as it is Go's.
//
//gbc:param dst=ref
func (c *Compressor) Drain(dst io.Writer) error {
	if len(c.d.w.bw.out) == 0 {
		return nil
	}
	if c.d.w.bw.err != nil {
		c.d.w.bw.out = c.d.w.bw.out[:0]
		c.d.w.bw.cuts = c.d.w.bw.cuts[:0]
		return nil
	}
	_, err := dst.Write(c.d.w.bw.out)
	c.d.w.bw.out = c.d.w.bw.out[:0]
	c.d.w.bw.cuts = c.d.w.bw.cuts[:0]
	if err != nil {
		msg := err.Error()
		c.d.w.bw.err = errors.New(msg)
		if c.d.err == nil || c.d.err == errWriterClosed {
			c.d.err = errors.New(msg)
		}
		return err
	}
	return nil
}

// Take returns the compressed bytes produced so far and empties the
// buffer, for a caller that writes them itself (archive/zip); after a
// write error nothing is returned, as Drain writes nothing.
func (c *Compressor) Take() []byte {
	var out []byte
	if c.d.w.bw.err == nil {
		out = append(out, c.d.w.bw.out...)
	}
	c.d.w.bw.out = c.d.w.bw.out[:0]
	c.d.w.bw.cuts = c.d.w.bw.cuts[:0]
	return out
}

// TakeWrites is Take with the ends in out of the Write calls Go's
// compressor makes on its writer (M82 T3: image/png replays them
// through its bufio.Writer, whose IDAT chunking depends on them).
func (c *Compressor) TakeWrites() (out []byte, cuts []int) {
	if c.d.w.bw.err == nil {
		out = append(out, c.d.w.bw.out...)
		cuts = append(cuts, c.d.w.bw.cuts...)
	}
	c.d.w.bw.out = c.d.w.bw.out[:0]
	c.d.w.bw.cuts = c.d.w.bw.cuts[:0]
	return out, cuts
}

// stickyErr returns d.err again (dupErr).
func (d *compressor) stickyErr() error {
	//gbc:take
	err, keep := dupErr(d.err)
	d.err = keep
	return err
}

// stickyErr returns w.err again (dupErr).
func (w *bitWriter) stickyErr() error {
	//gbc:take
	err, keep := dupErr(w.err)
	w.err = keep
	return err
}
