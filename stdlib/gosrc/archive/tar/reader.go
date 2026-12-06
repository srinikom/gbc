// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tar

import (
	"bytes"
	"errors"
	"io"
	"path"
	"strconv"
	"strings"
	"time"
)

// readState is a Reader's state (Go's Reader fields but the stream,
// which the Reader borrows and passes to each call).
type readState struct {
	pad  int64      // Amount of padding (ignored) after current file entry
	curr fileReader // Reader for current file entry
	blk  block      // Buffer to use as temporary local storage

	// err is a persistent error.
	// It is only the responsibility of every exported method of Reader to
	// ensure that this error is sticky.
	err error
}

// fileReader is the current entry's reader: Go's regFileReader (nb),
// within a sparseFileReader when sparse is set (sp, pos).
type fileReader struct {
	nb     int64       // Number of remaining bytes to read
	sparse bool        // a sparseFileReader
	sp     sparseHoles // Normalized list of sparse holes
	pos    int64       // Current position in sparse file
}

// nextHeader is Go's Reader.Next.
//
//gbc:param src=ref
func (tr *readState) nextHeader(src io.Reader) (*Header, error) {
	if tr.err != nil {
		return nil, tr.stickyErr()
	}
	hdr, err := tr.next(src)
	ret, keep := dupErr(err)
	tr.err = keep
	err = ret
	if err == nil && !isLocal(hdr.Name) {
		if tarinsecurepath.Value() == "0" {
			tarinsecurepath.IncNonDefault()
			err = ErrInsecurePath
		}
	}
	return hdr, err
}

//gbc:param src=ref
func (tr *readState) next(src io.Reader) (*Header, error) {
	var paxHdrs map[string]string
	var gnuLongName, gnuLongLink string

	// Externally, Next iterates through the tar archive as if it is a series of
	// files. Internally, the tar format often uses fake "files" to add meta
	// data that describes the next file. These meta data "files" should not
	// normally be visible to the outside. As such, this loop iterates through
	// one or more "header files" until it finds a "normal file".
	format := FormatUSTAR | FormatPAX | FormatGNU
	for {
		// Discard the remainder of the file and any padding.
		if err := discard(src, tr.curr.physicalRemaining()); err != nil {
			return nil, err
		}
		if _, err := tryReadFull(src, tr.blk[:tr.pad]); err != nil {
			return nil, err
		}
		tr.pad = 0

		hdr, err := tr.readHeader(src)
		if err != nil {
			return nil, err
		}
		if err := tr.handleRegularFile(hdr); err != nil {
			return nil, err
		}
		format.mayOnlyBe(hdr.Format)

		// Check for PAX/GNU special headers and files.
		switch hdr.Typeflag {
		case TypeXHeader, TypeXGlobalHeader:
			format.mayOnlyBe(FormatPAX)
			paxHdrs, err = tr.parsePAX(src)
			if err != nil {
				return nil, err
			}
			if hdr.Typeflag == TypeXGlobalHeader {
				mergePAX(hdr, paxHdrs)
				return &Header{
					Name:       hdr.Name,
					Typeflag:   hdr.Typeflag,
					Xattrs:     hdr.Xattrs,
					PAXRecords: hdr.PAXRecords,
					Format:     format,
				}, nil
			}
			continue // This is a meta header affecting the next header
		case TypeGNULongName, TypeGNULongLink:
			format.mayOnlyBe(FormatGNU)
			realname, err := tr.readSpecialFile(src)
			if err != nil {
				return nil, err
			}

			var p parser
			switch hdr.Typeflag {
			case TypeGNULongName:
				gnuLongName = p.parseString(realname)
			case TypeGNULongLink:
				gnuLongLink = p.parseString(realname)
			}
			continue // This is a meta header affecting the next header
		default:
			// The old GNU sparse format is handled here since it is technically
			// just a regular file with additional attributes.

			if err := mergePAX(hdr, paxHdrs); err != nil {
				return nil, err
			}

			// We need to apply the GNU headers.
			if gnuLongName != "" {
				hdr.Name = gnuLongName
			}
			if gnuLongLink != "" {
				hdr.Linkname = gnuLongLink
			}
			if hdr.Typeflag == TypeRegA {
				if strings.HasSuffix(hdr.Name, "/") {
					hdr.Typeflag = TypeDir // Legacy archives use trailing slash for directories
				} else {
					hdr.Typeflag = TypeReg
				}
			}

			// The extended headers may have updated the size.
			// Thus, setup the regFileReader again after merging PAX headers.
			if err := tr.handleRegularFile(hdr); err != nil {
				return nil, err
			}

			// Sparse formats rely on being able to read from the logical data
			// section; there must be a preceding call to handleRegularFile.
			if err := tr.handleSparseFile(hdr, src); err != nil {
				return nil, err
			}

			// Set the final guess at the format.
			if format.has(FormatUSTAR) && format.has(FormatPAX) {
				format.mayOnlyBe(FormatUSTAR)
			}
			hdr.Format = format
			return hdr, nil // This is a file, so stop
		}
	}
}

// handleRegularFile sets up the current file reader and padding such that it
// can only read the following logical data section. It will properly handle
// special headers that contain no data section.
func (tr *readState) handleRegularFile(hdr *Header) error {
	nb := hdr.Size
	if isHeaderOnlyType(hdr.Typeflag) {
		nb = 0
	}
	if nb < 0 {
		return ErrHeader
	}

	tr.pad = blockPadding(nb)
	tr.curr = fileReader{nb: nb}
	return nil
}

// handleSparseFile checks if the current file is a sparse format of any type
// and sets the curr reader appropriately. The raw header is tr.blk (Go:
// rawHdr).
//
//gbc:param src=ref
func (tr *readState) handleSparseFile(hdr *Header, src io.Reader) error {
	var spd sparseDatas
	var err error
	if hdr.Typeflag == TypeGNUSparse {
		spd, err = tr.readOldGNUSparseMap(hdr, src)
	} else {
		spd, err = tr.readGNUSparsePAXHeaders(hdr, src)
	}

	// If sp is non-nil, then this is a sparse file.
	// Note that it is possible for len(sp) == 0.
	if err == nil && spd != nil {
		if isHeaderOnlyType(hdr.Typeflag) || !validateSparseEntries(spd, hdr.Size) {
			return ErrHeader
		}
		sph := invertSparseEntries(spd, hdr.Size)
		tr.curr.sparse = true
		tr.curr.sp = sparseHoles(sph)
		tr.curr.pos = 0
	}
	return err
}

// readGNUSparsePAXHeaders checks the PAX headers for GNU sparse headers.
// If they are found, then this function reads the sparse map and returns it.
// This assumes that 0.0 headers have already been converted to 0.1 headers
// by the PAX header parsing logic.
//
//gbc:param src=ref
func (tr *readState) readGNUSparsePAXHeaders(hdr *Header, src io.Reader) (sparseDatas, error) {
	// Identify the version of GNU headers.
	var is1x0 bool
	major, minor := hdr.PAXRecords[paxGNUSparseMajor], hdr.PAXRecords[paxGNUSparseMinor]
	switch {
	case major == "0" && (minor == "0" || minor == "1"):
		is1x0 = false
	case major == "1" && minor == "0":
		is1x0 = true
	case major != "" || minor != "":
		return nil, nil // Unknown GNU sparse PAX version
	case hdr.PAXRecords[paxGNUSparseMap] != "":
		is1x0 = false // 0.0 and 0.1 did not have explicit version records, so guess
	default:
		return nil, nil // Not a PAX format GNU sparse file.
	}
	hdr.Format.mayOnlyBe(FormatPAX)

	// Update hdr from GNU sparse PAX headers.
	if name := hdr.PAXRecords[paxGNUSparseName]; name != "" {
		hdr.Name = name
	}
	size := hdr.PAXRecords[paxGNUSparseSize]
	if size == "" {
		size = hdr.PAXRecords[paxGNUSparseRealSize]
	}
	if size != "" {
		n, err := strconv.ParseInt(size, 10, 64)
		if err != nil {
			return nil, ErrHeader
		}
		hdr.Size = n
	}

	// Read the sparse map according to the appropriate format.
	if is1x0 {
		return tr.curr.readGNUSparseMap1x0(src)
	}
	return readGNUSparseMap0x1(hdr.PAXRecords)
}

// mergePAX merges paxHdrs into hdr for all relevant fields of Header.
func mergePAX(hdr *Header, paxHdrs map[string]string) (err error) {
	for k, v := range paxHdrs {
		if v == "" {
			continue // Keep the original USTAR value
		}
		var id64 int64
		switch k {
		case paxPath:
			hdr.Name = v
		case paxLinkpath:
			hdr.Linkname = v
		case paxUname:
			hdr.Uname = v
		case paxGname:
			hdr.Gname = v
		case paxUid:
			id64, err = strconv.ParseInt(v, 10, 64)
			hdr.Uid = int(id64) // Integer overflow possible
		case paxGid:
			id64, err = strconv.ParseInt(v, 10, 64)
			hdr.Gid = int(id64) // Integer overflow possible
		case paxAtime:
			hdr.AccessTime, err = parsePAXTime(v)
		case paxMtime:
			hdr.ModTime, err = parsePAXTime(v)
		case paxCtime:
			hdr.ChangeTime, err = parsePAXTime(v)
		case paxSize:
			hdr.Size, err = strconv.ParseInt(v, 10, 64)
		default:
			if strings.HasPrefix(k, paxSchilyXattr) {
				if hdr.Xattrs == nil {
					hdr.Xattrs = make(map[string]string)
				}
				hdr.Xattrs[k[len(paxSchilyXattr):]] = v
			}
		}
		if err != nil {
			return ErrHeader
		}
	}
	hdr.PAXRecords = paxHdrs
	return nil
}

// parsePAX parses PAX headers.
// If an extended header (type 'x') is invalid, ErrHeader is returned.
//
//gbc:param src=ref
func (tr *readState) parsePAX(src io.Reader) (map[string]string, error) {
	buf, err := tr.readSpecialFile(src)
	if err != nil {
		return nil, err
	}
	sbuf := string(buf)

	// For GNU PAX sparse format 0.0 support.
	// This function transforms the sparse format 0.0 headers into format 0.1
	// headers since 0.0 headers were not PAX compliant.
	var sparseMap []string

	paxHdrs := make(map[string]string)
	for len(sbuf) > 0 {
		key, value, residual, err := parsePAXRecord(sbuf)
		if err != nil {
			return nil, ErrHeader
		}
		sbuf = residual

		switch key {
		case paxGNUSparseOffset, paxGNUSparseNumBytes:
			// Validate sparse header order and value.
			if (len(sparseMap)%2 == 0 && key != paxGNUSparseOffset) ||
				(len(sparseMap)%2 == 1 && key != paxGNUSparseNumBytes) ||
				strings.Contains(value, ",") {
				return nil, ErrHeader
			}
			sparseMap = append(sparseMap, value)
		default:
			paxHdrs[key] = value
		}
	}
	if len(sparseMap) > 0 {
		paxHdrs[paxGNUSparseMap] = strings.Join(sparseMap, ",")
	}
	return paxHdrs, nil
}

// readHeader reads the next block header and assumes that the underlying reader
// is already aligned to a block boundary. It returns the raw block of the
// header in case further processing is required (GBC: it stays in tr.blk).
//
// The err will be set to io.EOF only when one of the following occurs:
//   - Exactly 0 bytes are read and EOF is hit.
//   - Exactly 1 block of zeros is read and EOF is hit.
//   - At least 2 blocks of zeros are read.
//
//gbc:param src=ref
func (tr *readState) readHeader(src io.Reader) (*Header, error) {
	// Two blocks of zero bytes marks the end of the archive.
	if _, err := io.ReadFull(src, tr.blk[:]); err != nil {
		return nil, err // EOF is okay here; exactly 0 bytes read
	}
	if bytes.Equal(tr.blk[:], zeroBlock[:]) {
		if _, err := io.ReadFull(src, tr.blk[:]); err != nil {
			return nil, err // EOF is okay here; exactly 1 block of zeros read
		}
		if bytes.Equal(tr.blk[:], zeroBlock[:]) {
			return nil, io.EOF // normal EOF; exactly 2 block of zeros read
		}
		return nil, ErrHeader // Zero block and then non-zero block
	}

	// Verify the header matches a known format.
	format := tr.blk.getFormat()
	if format == FormatUnknown {
		return nil, ErrHeader
	}

	var p parser
	hdr := new(Header)

	// Unpack the V7 header.
	hdr.Typeflag = tr.blk.v7TypeFlag()[0]
	hdr.Name = p.parseString(tr.blk.v7Name())
	hdr.Linkname = p.parseString(tr.blk.v7LinkName())
	hdr.Size = p.parseNumeric(tr.blk.v7Size())
	hdr.Mode = p.parseNumeric(tr.blk.v7Mode())
	hdr.Uid = int(p.parseNumeric(tr.blk.v7Uid()))
	hdr.Gid = int(p.parseNumeric(tr.blk.v7Gid()))
	hdr.ModTime = time.Unix(p.parseNumeric(tr.blk.v7ModTime()), 0)

	// Unpack format specific fields.
	if format > formatV7 {
		hdr.Uname = p.parseString(tr.blk.ustarUserName())
		hdr.Gname = p.parseString(tr.blk.ustarGroupName())
		hdr.Devmajor = p.parseNumeric(tr.blk.ustarDevMajor())
		hdr.Devminor = p.parseNumeric(tr.blk.ustarDevMinor())

		var prefix string
		switch {
		case format.has(FormatUSTAR | FormatPAX):
			hdr.Format = format
			prefix = p.parseString(tr.blk.ustarPrefix())

			// For Format detection, check if block is properly formatted since
			// the parser is more liberal than what USTAR actually permits.
			if bytes.IndexFunc(tr.blk[:], notASCII) >= 0 {
				hdr.Format = FormatUnknown // Non-ASCII characters in block.
			}
			if !(nulEnd(tr.blk.v7Size()) && nulEnd(tr.blk.v7Mode()) && nulEnd(tr.blk.v7Uid()) && nulEnd(tr.blk.v7Gid()) &&
				nulEnd(tr.blk.v7ModTime()) && nulEnd(tr.blk.ustarDevMajor()) && nulEnd(tr.blk.ustarDevMinor())) {
				hdr.Format = FormatUnknown // Numeric fields must end in NUL
			}
		case format.has(formatSTAR):
			prefix = p.parseString(tr.blk.starPrefix())
			hdr.AccessTime = time.Unix(p.parseNumeric(tr.blk.starAccessTime()), 0)
			hdr.ChangeTime = time.Unix(p.parseNumeric(tr.blk.starChangeTime()), 0)
		case format.has(FormatGNU):
			hdr.Format = format
			var p2 parser
			if b := tr.blk.gnuAccessTime(); b[0] != 0 {
				hdr.AccessTime = time.Unix(p2.parseNumeric(b), 0)
			}
			if b := tr.blk.gnuChangeTime(); b[0] != 0 {
				hdr.ChangeTime = time.Unix(p2.parseNumeric(b), 0)
			}

			// Prior to Go1.8, the Writer had a bug where it would output
			// an invalid tar file in certain rare situations because the logic
			// incorrectly believed that the old GNU format had a prefix field.
			// This is wrong and leads to an output file that mangles the
			// atime and ctime fields, which are often left unused.
			//
			// In order to continue reading tar files created by former, buggy
			// versions of Go, we skeptically parse the atime and ctime fields.
			// If we are unable to parse them and the prefix field looks like
			// an ASCII string, then we fallback on the pre-Go1.8 behavior
			// of treating these fields as the USTAR prefix field.
			//
			// Note that this will not use the fallback logic for all possible
			// files generated by a pre-Go1.8 toolchain. If the generated file
			// happened to have a prefix field that parses as valid
			// atime and ctime fields (e.g., when they are valid octal strings),
			// then it is impossible to distinguish between a valid GNU file
			// and an invalid pre-Go1.8 file.
			//
			// See https://golang.org/issues/12594
			// See https://golang.org/issues/21005
			if p2.err != nil {
				hdr.AccessTime, hdr.ChangeTime = time.Time{}, time.Time{}
				if s := p.parseString(tr.blk.ustarPrefix()); isASCII(s) {
					prefix = s
				}
				hdr.Format = FormatUnknown // Buggy file is not GNU
			}
		}
		if len(prefix) > 0 {
			hdr.Name = prefix + "/" + hdr.Name
		}
	}
	if p.err != nil {
		return hdr, p.stickyErr()
	}
	return hdr, nil
}

// notASCII reports whether r is not ASCII (readHeader's closure).
func notASCII(r rune) bool { return r >= 0x80 }

// nulEnd reports whether b ends in a NUL (readHeader's closure).
func nulEnd(b []byte) bool { return int(b[len(b)-1]) == 0 }

// readOldGNUSparseMap reads the sparse map from the old GNU sparse format.
// The sparse map is stored in the tar header if it's small enough.
// If it's larger than four entries, then one or more extension headers are used
// to store the rest of the sparse map.
//
// The Header.Size does not reflect the size of any extended headers used.
// Thus, this function will read from the raw io.Reader to fetch extra headers.
// This method mutates blk in the process.
//
//gbc:param src=ref
func (tr *readState) readOldGNUSparseMap(hdr *Header, src io.Reader) (sparseDatas, error) {
	// Make sure that the input format is GNU.
	// Unfortunately, the STAR format also has a sparse header format that uses
	// the same type flag but has a completely different layout.
	if tr.blk.getFormat() != FormatGNU {
		return nil, ErrHeader
	}
	hdr.Format.mayOnlyBe(FormatGNU)

	var p parser
	hdr.Size = p.parseNumeric(tr.blk.gnuRealSize())
	if p.err != nil {
		return nil, p.stickyErr()
	}
	s := gnuSparse
	spd := make(sparseDatas, 0, s.maxEntries())
	totalSize := s.size
	for totalSize < maxSpecialFileSize {
		for i := 0; i < s.maxEntries(); i++ {
			// This termination condition is identical to GNU and BSD tar.
			if s.offset(&tr.blk, i)[0] == 0x00 {
				break // Don't return, need to process extended headers (even if empty)
			}
			offset := p.parseNumeric(s.offset(&tr.blk, i))
			length := p.parseNumeric(s.length(&tr.blk, i))
			if p.err != nil {
				return nil, p.stickyErr()
			}
			var err error
			spd, err = appendSparseEntry(spd, sparseEntry{Offset: offset, Length: length})
			if err != nil {
				return nil, err
			}
		}

		if s.isExtended(&tr.blk)[0] > 0 {
			// There are more entries. Read an extension header and parse its entries.
			if _, err := mustReadFull(src, tr.blk[:]); err != nil {
				return nil, err
			}
			s = sparseBlock
			totalSize += s.size
			continue
		}
		return spd, nil // Done
	}
	return nil, errSparseTooLong
}

// tokenFeeder is readGNUSparseMap1x0's buffer and its feedTokens and
// nextToken closures.
type tokenFeeder struct {
	cntNewline int64
	buf        bytes.Buffer
	blk        block
	totalSize  int
}

// feed copies data from fr until the buffer holds n newlines.
//
//gbc:param src=ref
func (t *tokenFeeder) feed(fr *fileReader, src io.Reader, n int64) error {
	for t.cntNewline < n {
		t.totalSize += len(t.blk)
		if t.totalSize > maxSpecialFileSize {
			return errSparseTooLong
		}
		if _, err := fr.mustReadFull(src, t.blk[:]); err != nil {
			return err
		}
		t.buf.Write(t.blk[:])
		for _, c := range t.blk {
			if c == '\n' {
				t.cntNewline++
			}
		}
	}
	return nil
}

// next returns the next newline delimited token from the buffer.
func (t *tokenFeeder) next() string {
	t.cntNewline--
	tok, _ := t.buf.ReadString('\n')
	return strings.TrimRight(tok, "\n")
}

// readGNUSparseMap1x0 reads the sparse map as stored in GNU's PAX sparse format
// version 1.0. The format of the sparse map consists of a series of
// newline-terminated numeric fields. The first field is the number of entries
// and is always present. Following this are the entries, consisting of two
// fields (offset, length). This function must stop reading at the end
// boundary of the block containing the last newline.
//
// Note that the GNU manual says that numeric values should be encoded in octal
// format. However, the GNU tar utility itself outputs these values in decimal.
// As such, this library treats values as being encoded in decimal.
//
//gbc:param src=ref
func (fr *fileReader) readGNUSparseMap1x0(src io.Reader) (sparseDatas, error) {
	t := new(tokenFeeder)

	// Parse for the number of entries.
	// Use integer overflow resistant math to check this.
	if err := t.feed(fr, src, 1); err != nil {
		return nil, err
	}
	numEntries, err := strconv.ParseInt(t.next(), 10, 0) // Intentionally parse as native int
	if err != nil || numEntries < 0 || int(2*numEntries) < int(numEntries) {
		return nil, ErrHeader
	}

	// Parse for all member entries.
	// numEntries is trusted after this since feedTokens limits the number of
	// tokens based on maxSpecialFileSize.
	if err := t.feed(fr, src, 2*numEntries); err != nil {
		return nil, err
	}
	spd := make(sparseDatas, 0, numEntries)
	for i := int64(0); i < numEntries; i++ {
		offset, err1 := strconv.ParseInt(t.next(), 10, 64)
		length, err2 := strconv.ParseInt(t.next(), 10, 64)
		if err1 != nil || err2 != nil {
			return nil, ErrHeader
		}
		spd, err = appendSparseEntry(spd, sparseEntry{Offset: offset, Length: length})
		if err != nil {
			return nil, err
		}
	}
	return spd, nil
}

// readGNUSparseMap0x1 reads the sparse map as stored in GNU's PAX sparse format
// version 0.1. The sparse map is stored in the PAX headers.
func readGNUSparseMap0x1(paxHdrs map[string]string) (sparseDatas, error) {
	// Get number of entries.
	// Use integer overflow resistant math to check this.
	numEntriesStr := paxHdrs[paxGNUSparseNumBlocks]
	numEntries, err := strconv.ParseInt(numEntriesStr, 10, 0) // Intentionally parse as native int
	if err != nil || numEntries < 0 || int(2*numEntries) < int(numEntries) {
		return nil, ErrHeader
	}

	// There should be two numbers in sparseMap for each entry.
	sparseMap := strings.Split(paxHdrs[paxGNUSparseMap], ",")
	if len(sparseMap) == 1 && sparseMap[0] == "" {
		sparseMap = sparseMap[:0]
	}
	if int64(len(sparseMap)) != 2*numEntries {
		return nil, ErrHeader
	}

	// Loop through the entries in the sparse map.
	// numEntries is trusted now.
	spd := make(sparseDatas, 0, numEntries)
	for i := 0; i+1 < len(sparseMap); i += 2 {
		offset, err1 := strconv.ParseInt(sparseMap[i], 10, 64)
		length, err2 := strconv.ParseInt(sparseMap[i+1], 10, 64)
		if err1 != nil || err2 != nil {
			return nil, ErrHeader
		}
		spd, err = appendSparseEntry(spd, sparseEntry{Offset: offset, Length: length})
		if err != nil {
			return nil, err
		}
	}
	return spd, nil
}

func appendSparseEntry(spd sparseDatas, ent sparseEntry) (sparseDatas, error) {
	if len(spd) >= maxSparseFileEntries {
		return nil, errSparseTooLong
	}
	return append(spd, ent), nil
}

// read is Go's Reader.Read.
//
//gbc:param src=ref
func (tr *readState) read(src io.Reader, b []byte) (int, error) {
	if tr.err != nil {
		return 0, tr.stickyErr()
	}
	n, err := tr.curr.read(src, b)
	if err != nil && err != io.EOF {
		ret, keep := dupErr(err)
		tr.err = keep
		err = ret
	}
	return n, err
}

// readSpecialFile is like io.ReadAll except it returns
// ErrFieldTooLong if more than maxSpecialFileSize is read.
// (GBC: Go reads the Reader through io.LimitReader.)
//
//gbc:param src=ref
func (tr *readState) readSpecialFile(src io.Reader) ([]byte, error) {
	limit := int64(maxSpecialFileSize + 1)
	var out []byte
	var tmp [4096]byte
	for limit > 0 {
		m := len(tmp)
		if int64(m) > limit {
			m = int(limit)
		}
		n, err := tr.read(src, tmp[:m])
		out = append(out, tmp[:n]...)
		limit -= int64(n)
		if err != nil {
			if err == io.EOF {
				err = nil
			}
			if len(out) > maxSpecialFileSize {
				return nil, ErrFieldTooLong
			}
			return out, err
		}
	}
	if len(out) > maxSpecialFileSize {
		return nil, ErrFieldTooLong
	}
	return out, nil
}

// read is the current entry's Read (Go's regFileReader.Read, or
// sparseFileReader.Read when sparse).
//
//gbc:param src=ref
func (fr *fileReader) read(src io.Reader, b []byte) (n int, err error) {
	if fr.sparse {
		return fr.sparseRead(src, b)
	}
	return fr.regRead(src, b)
}

// regRead is regFileReader.Read.
//
//gbc:param src=ref
func (fr *fileReader) regRead(src io.Reader, b []byte) (n int, err error) {
	if int64(len(b)) > fr.nb {
		b = b[:fr.nb]
	}
	if len(b) > 0 {
		n, err = src.Read(b)
		fr.nb -= int64(n)
	}
	switch {
	case err == io.EOF && fr.nb > 0:
		return n, io.ErrUnexpectedEOF
	case err == nil && fr.nb == 0:
		return n, io.EOF
	default:
		return n, err
	}
}

func (fr *fileReader) logicalRemaining() int64 {
	if fr.sparse {
		return fr.sp[len(fr.sp)-1].endOffset() - fr.pos
	}
	return fr.nb
}

func (fr *fileReader) physicalRemaining() int64 {
	return fr.nb
}

// sparseRead is sparseFileReader.Read.
//
//gbc:param src=ref
func (fr *fileReader) sparseRead(src io.Reader, b []byte) (n int, err error) {
	finished := int64(len(b)) >= fr.logicalRemaining()
	if finished {
		b = b[:fr.logicalRemaining()]
	}

	n0 := len(b)
	endPos := fr.pos + int64(len(b))
	for endPos > fr.pos && err == nil {
		var nf int // Bytes read in fragment
		holeStart, holeEnd := fr.sp[0].Offset, fr.sp[0].endOffset()
		if fr.pos < holeStart { // In a data fragment
			bf := b[:min(int64(len(b)), holeStart-fr.pos)]
			nf, err = fr.regReadFull(src, bf)
		} else { // In a hole fragment
			bf := b[:min(int64(len(b)), holeEnd-fr.pos)]
			for i := range bf { // Go: tryReadFull(zeroReader{}, bf)
				bf[i] = 0
			}
			nf = len(bf)
		}
		b = b[nf:]
		fr.pos += int64(nf)
		if fr.pos >= holeEnd && len(fr.sp) > 1 {
			fr.sp = fr.sp[1:] // Ensure last fragment always remains
		}
	}

	n = n0 - len(b)
	switch {
	case err == io.EOF:
		return n, errMissData // Less data in dense file than sparse file
	case err != nil:
		return n, err
	case fr.logicalRemaining() == 0 && fr.physicalRemaining() > 0:
		return n, errUnrefData // More data in dense file than sparse file
	case finished:
		return n, io.EOF
	default:
		return n, nil
	}
}

// regReadFull is tryReadFull over regRead.
//
//gbc:param src=ref
func (fr *fileReader) regReadFull(src io.Reader, b []byte) (n int, err error) {
	for len(b) > n && err == nil {
		var nn int
		nn, err = fr.regRead(src, b[n:])
		n += nn
	}
	if len(b) == n && err == io.EOF {
		err = nil
	}
	return n, err
}

// mustReadFull is mustReadFull over regRead (Go reads the
// regFileReader).
//
//gbc:param src=ref
func (fr *fileReader) mustReadFull(src io.Reader, b []byte) (int, error) {
	n, err := fr.regReadFull(src, b)
	if err == io.EOF {
		err = io.ErrUnexpectedEOF
	}
	return n, err
}

// mustReadFull is like io.ReadFull except it returns
// io.ErrUnexpectedEOF when io.EOF is hit before len(b) bytes are read.
//
//gbc:param r=ref
func mustReadFull(r io.Reader, b []byte) (int, error) {
	n, err := tryReadFull(r, b)
	if err == io.EOF {
		err = io.ErrUnexpectedEOF
	}
	return n, err
}

// tryReadFull is like io.ReadFull except it returns
// io.EOF when it is hit before len(b) bytes are read.
//
//gbc:param r=ref
func tryReadFull(r io.Reader, b []byte) (n int, err error) {
	for len(b) > n && err == nil {
		var nn int
		nn, err = r.Read(b[n:])
		n += nn
	}
	if len(b) == n && err == io.EOF {
		err = nil
	}
	return n, err
}

// discard skips n bytes in r, reporting an error if unable to do so
// (io.CopyN to io.Discard; GBC: Go seeks when r is an io.Seeker).
//
//gbc:param r=ref
func discard(r io.Reader, n int64) error {
	var buf [8192]byte
	var copied int64
	var err error
	for copied < n {
		m := int64(len(buf))
		if n-copied < m {
			m = n - copied
		}
		nr, er := r.Read(buf[:m])
		copied += int64(nr)
		if er != nil {
			err = er
			break
		}
	}
	if copied == n {
		return nil
	}
	if err == nil || err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}

// isLocal is filepath.IsLocal on Unix.
func isLocal(name string) bool {
	if strings.HasPrefix(name, "/") || name == "" {
		return false
	}
	hasDots := false
	for rest := name; rest != ""; {
		var part string
		part, rest, _ = strings.Cut(rest, "/")
		if part == "." || part == ".." {
			hasDots = true
			break
		}
	}
	if hasDots {
		p := path.Clean(name)
		return !(p == ".." || strings.HasPrefix(p, "../"))
	}
	return !(name == ".." || strings.HasPrefix(name, "../"))
}

// stickyErr returns tr.err again (dupErr).
func (tr *readState) stickyErr() error {
	//gbc:take
	err, keep := dupErr(tr.err)
	tr.err = keep
	return err
}

// stickyErr returns p.err (once: a parser is used once).
func (p *parser) stickyErr() error {
	//gbc:take
	err := p.err
	p.err = nil
	return err
}

// dupErr splits a stored error into the one a call that fails again
// returns and the one kept for the next call, as Go returns its stored
// error each time (GBC: an error has one owner). Sentinels are returned
// as themselves; another error is returned itself and an error with its
// message is kept.
func dupErr(err error) (ret, keep error) {
	switch {
	case err == nil:
		return nil, nil
	case err == io.EOF:
		return io.EOF, io.EOF
	case err == io.ErrUnexpectedEOF:
		return io.ErrUnexpectedEOF, io.ErrUnexpectedEOF
	case err == ErrHeader:
		return ErrHeader, ErrHeader
	case err == ErrWriteTooLong:
		return ErrWriteTooLong, ErrWriteTooLong
	case err == ErrFieldTooLong:
		return ErrFieldTooLong, ErrFieldTooLong
	case err == ErrWriteAfterClose:
		return ErrWriteAfterClose, ErrWriteAfterClose
	case err == ErrInsecurePath:
		return ErrInsecurePath, ErrInsecurePath
	case err == errMissData:
		return errMissData, errMissData
	case err == errUnrefData:
		return errUnrefData, errUnrefData
	case err == errWriteHole:
		return errWriteHole, errWriteHole
	case err == errSparseTooLong:
		return errSparseTooLong, errSparseTooLong
	}
	keep = errors.New(err.Error())
	return err, keep
}
