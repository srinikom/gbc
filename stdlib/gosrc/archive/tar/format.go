// Copyright 2016 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tar

import "strings"

// Format represents the tar archive format.
//
// The original tar format was introduced in Unix V7.
// Since then, there have been multiple competing formats attempting to
// standardize or extend the V7 format to overcome its limitations.
// The most common formats are the USTAR, PAX, and GNU formats,
// each with their own advantages and limitations.
//
// The following table captures the capabilities of each format:
//
//	                  |  USTAR |       PAX |       GNU
//	------------------+--------+-----------+----------
//	Name              |   256B | unlimited | unlimited
//	Linkname          |   100B | unlimited | unlimited
//	Size              | uint33 | unlimited |    uint89
//	Mode              | uint21 |    uint21 |    uint57
//	Uid/Gid           | uint21 | unlimited |    uint57
//	Uname/Gname       |    32B | unlimited |       32B
//	ModTime           | uint33 | unlimited |     int89
//	AccessTime        |    n/a | unlimited |     int89
//	ChangeTime        |    n/a | unlimited |     int89
//	Devmajor/Devminor | uint21 |    uint21 |    uint57
//	------------------+--------+-----------+----------
//	string encoding   |  ASCII |     UTF-8 |    binary
//	sub-second times  |     no |       yes |        no
//	sparse files      |     no |       yes |       yes
//
// The table's upper portion shows the [Header] fields, where each format reports
// the maximum number of bytes allowed for each string field and
// the integer type used to store each numeric field
// (where timestamps are stored as the number of seconds since the Unix epoch).
//
// The table's lower portion shows specialized features of each format,
// such as supported string encodings, support for sub-second timestamps,
// or support for sparse files.
//
// The Writer currently provides no support for sparse files.
type Format int

// Constants to identify various tar formats.
const (
	// Deliberately hide the meaning of constants from public API.
	_ Format = (1 << iota) / 4 // Sequence of 0, 0, 1, 2, 4, 8, etc...

	// FormatUnknown indicates that the format is unknown.
	FormatUnknown

	// The format of the original Unix V7 tar tool prior to standardization.
	formatV7

	// FormatUSTAR represents the USTAR header format defined in POSIX.1-1988.
	//
	// While this format is compatible with most tar readers,
	// the format has several limitations making it unsuitable for some usages.
	// Most notably, it cannot support sparse files, files larger than 8GiB,
	// filenames larger than 256 characters, and non-ASCII filenames.
	//
	// Reference:
	//	http://pubs.opengroup.org/onlinepubs/9699919799/utilities/pax.html#tag_20_92_13_06
	FormatUSTAR

	// FormatPAX represents the PAX header format defined in POSIX.1-2001.
	//
	// PAX extends USTAR by writing a special file with Typeflag TypeXHeader
	// preceding the original header. This file contains a set of key-value
	// records, which are used to overcome USTAR's shortcomings, in addition to
	// providing the ability to have sub-second resolution for timestamps.
	//
	// Some newer formats add their own extensions to PAX by defining their
	// own keys and assigning certain semantic meaning to the associated values.
	// For example, sparse file support in PAX is implemented using keys
	// defined by the GNU manual (e.g., "GNU.sparse.map").
	//
	// Reference:
	//	http://pubs.opengroup.org/onlinepubs/009695399/utilities/pax.html
	FormatPAX

	// FormatGNU represents the GNU header format.
	//
	// The GNU header format is older than the USTAR and PAX standards and
	// is not compatible with them. The GNU format supports
	// arbitrary file sizes, filenames of arbitrary encoding and length,
	// sparse files, and other features.
	//
	// It is recommended that PAX be chosen over GNU unless the target
	// application can only parse GNU formatted archives.
	//
	// Reference:
	//	https://www.gnu.org/software/tar/manual/html_node/Standard.html
	FormatGNU

	// Schily's tar format, which is incompatible with USTAR.
	// This does not cover STAR extensions to the PAX format; these fall under
	// the PAX format.
	formatSTAR

	formatMax
)

func (f Format) has(f2 Format) bool   { return f&f2 != 0 }
func (f *Format) mayBe(f2 Format)     { *f |= f2 }
func (f *Format) mayOnlyBe(f2 Format) { *f &= f2 }
func (f *Format) mustNotBe(f2 Format) { *f &^= f2 }

var formatNames = map[Format]string{
	formatV7: "V7", FormatUSTAR: "USTAR", FormatPAX: "PAX", FormatGNU: "GNU", formatSTAR: "STAR",
}

func (f Format) String() string {
	var ss []string
	for f2 := Format(1); f2 < formatMax; f2 <<= 1 {
		if f.has(f2) {
			ss = append(ss, formatNames[f2])
		}
	}
	switch len(ss) {
	case 0:
		return "<unknown>"
	case 1:
		return ss[0]
	default:
		return "(" + strings.Join(ss, " | ") + ")"
	}
}

// Magics used to identify various formats.
const (
	magicGNU, versionGNU     = "ustar ", " \x00"
	magicUSTAR, versionUSTAR = "ustar\x00", "00"
	trailerSTAR              = "tar\x00"
)

// Size constants from various tar specifications.
const (
	blockSize  = 512 // Size of each block in a tar stream
	nameSize   = 100 // Max length of the name field in USTAR format
	prefixSize = 155 // Max length of the prefix field in USTAR format

	// Max length of a special file (PAX header, GNU long name or link).
	// This matches the limit used by libarchive.
	maxSpecialFileSize = 1 << 20

	// Maximum number of sparse file entries.
	// We should never actually hit this limit
	// (every sparse encoding will first be limited by maxSpecialFileSize),
	// but this adds an additional layer of defense.
	maxSparseFileEntries = 1 << 20
)

// blockPadding computes the number of bytes needed to pad offset up to the
// nearest block edge where 0 <= n < blockSize.
func blockPadding(offset int64) (n int64) {
	return -offset & (blockSize - 1)
}

var zeroBlock block

type block [blockSize]byte

// getFormat checks that the block is a valid tar header based on the checksum.
// It then attempts to guess the specific format based on magic values.
// If the checksum fails, then FormatUnknown is returned.
func (b *block) getFormat() Format {
	// Verify checksum.
	var p parser
	value := p.parseOctal(b.v7Chksum())
	chksum1, chksum2 := b.computeChecksum()
	if p.err != nil || (value != chksum1 && value != chksum2) {
		return FormatUnknown
	}

	// Guess the magic values.
	magic := string(b.ustarMagic())
	version := string(b.ustarVersion())
	trailer := string(b.starTrailer())
	switch {
	case magic == magicUSTAR && trailer == trailerSTAR:
		return formatSTAR
	case magic == magicUSTAR:
		return FormatUSTAR | FormatPAX
	case magic == magicGNU && version == versionGNU:
		return FormatGNU
	default:
		return formatV7
	}
}

// setFormat writes the magic values necessary for specified format
// and then updates the checksum accordingly.
func (b *block) setFormat(format Format) {
	// Set the magic values.
	switch {
	case format.has(formatV7):
		// Do nothing.
	case format.has(FormatGNU):
		// (GBC: the fields' ranges, which Go's accessors return)
		copy(b[257:263], []byte(magicGNU))
		copy(b[263:265], []byte(versionGNU))
	case format.has(formatSTAR):
		copy(b[257:263], []byte(magicUSTAR))
		copy(b[263:265], []byte(versionUSTAR))
		copy(b[508:512], []byte(trailerSTAR))
	case format.has(FormatUSTAR | FormatPAX):
		copy(b[257:263], []byte(magicUSTAR))
		copy(b[263:265], []byte(versionUSTAR))
	default:
		panic("invalid format")
	}

	// Update checksum.
	// This field is special in that it is terminated by a NULL then space.
	var f formatter
	chksum, _ := b.computeChecksum() // Possible values are 256..128776
	field := b.v7Chksum()            // (GBC: after computeChecksum, which reads b)
	f.formatOctal(field[:7], chksum) // Never fails since 128776 < 262143
	field[7] = ' '
}

// computeChecksum computes the checksum for the header block.
// POSIX specifies a sum of the unsigned byte values, but the Sun tar used
// signed byte values.
// We compute and return both.
func (b *block) computeChecksum() (unsigned, signed int64) {
	for i := 0; i < len(b); i++ {
		c := b[i]
		if 148 <= i && i < 156 {
			c = ' ' // Treat the checksum field itself as all spaces.
		}
		unsigned += int64(c)
		signed += int64(int8(c))
	}
	return unsigned, signed
}

// reset clears the block with all zeros.
func (b *block) reset() {
	*b = block{}
}

// The fields of a header block (GBC: Go converts *block to *headerV7,
// *headerUSTAR, *headerGNU and *headerSTAR, array pointer types whose
// methods return the fields; here the methods are the block's, named
// after the format).
//
//gbc:recv mut
//gbc:result borrows(b)
func (b *block) v7Name() []byte { return b[0:100] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) v7Mode() []byte { return b[100:108] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) v7Uid() []byte { return b[108:116] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) v7Gid() []byte { return b[116:124] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) v7Size() []byte { return b[124:136] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) v7ModTime() []byte { return b[136:148] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) v7Chksum() []byte { return b[148:156] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) v7TypeFlag() []byte { return b[156:157] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) v7LinkName() []byte { return b[157:257] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) gnuMagic() []byte { return b[257:263] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) gnuVersion() []byte { return b[263:265] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) gnuUserName() []byte { return b[265:297] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) gnuGroupName() []byte { return b[297:329] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) gnuDevMajor() []byte { return b[329:337] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) gnuDevMinor() []byte { return b[337:345] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) gnuAccessTime() []byte { return b[345:357] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) gnuChangeTime() []byte { return b[357:369] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) gnuRealSize() []byte { return b[483:495] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) starMagic() []byte { return b[257:263] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) starVersion() []byte { return b[263:265] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) starUserName() []byte { return b[265:297] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) starGroupName() []byte { return b[297:329] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) starDevMajor() []byte { return b[329:337] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) starDevMinor() []byte { return b[337:345] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) starPrefix() []byte { return b[345:476] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) starAccessTime() []byte { return b[476:488] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) starChangeTime() []byte { return b[488:500] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) starTrailer() []byte { return b[508:512] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) ustarMagic() []byte { return b[257:263] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) ustarVersion() []byte { return b[263:265] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) ustarUserName() []byte { return b[265:297] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) ustarGroupName() []byte { return b[297:329] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) ustarDevMajor() []byte { return b[329:337] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) ustarDevMinor() []byte { return b[337:345] }

//gbc:recv mut
//gbc:result borrows(b)
func (b *block) ustarPrefix() []byte { return b[345:500] }

// A sparseArray is a range of a block holding sparse entries (GBC: Go's
// is a sub-slice of the block): the GNU header's (gnuSparse) or a whole
// extension block (sparseBlock).
type sparseArray struct{ off, size int }

var (
	gnuSparse   = sparseArray{386, 24*4 + 1}
	sparseBlock = sparseArray{0, blockSize}
)

//gbc:result borrows(b)
func (s sparseArray) offset(b *block, i int) []byte { return b[s.off+i*24 : s.off+i*24+12] }

//gbc:result borrows(b)
func (s sparseArray) length(b *block, i int) []byte { return b[s.off+i*24+12 : s.off+i*24+24] }

//gbc:result borrows(b)
func (s sparseArray) isExtended(b *block) []byte {
	return b[s.off+24*s.maxEntries() : s.off+24*s.maxEntries()+1]
}
func (s sparseArray) maxEntries() int { return s.size / 24 }
