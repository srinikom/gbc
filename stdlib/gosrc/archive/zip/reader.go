// Copyright 2010 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package zip

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"gbc/stdlib/gosrc/internal/godebug"
	"hash"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"sync"
	"time"
)

var zipinsecurepath = godebug.New("zipinsecurepath")

var (
	ErrFormat       = errors.New("zip: not a valid zip file")
	ErrAlgorithm    = errors.New("zip: unsupported compression algorithm")
	ErrChecksum     = errors.New("zip: checksum error")
	ErrInsecurePath = errors.New("zip: insecure file path")
)

// A Reader serves content from a ZIP archive.
type Reader struct {
	File    []*File
	Comment string

	// Some JAR files are zip files with a prefix that is a bash script.
	// The baseOffset field is the start of the zip file proper.
	baseOffset int64
}

// A ReadCloser is a [Reader] that must be closed when no longer needed.
type ReadCloser struct {
	name   string // (GBC: the file is read whole by OpenReader)
	closed bool
	Reader
}

// A File is a single file in a ZIP archive.
// The file information is in the embedded [FileHeader].
// The file content can be accessed by calling [File.Open].
type File struct {
	FileHeader
	headerOffset int64 // includes overall ZIP archive baseOffset
	zip64        bool  // zip64 extended information extra field presence

	// GBC: the entry as NewReader read it (Go reads it from the
	// io.ReaderAt when the File is opened).
	bodyOffset int64  // of the body after the local header
	bodyErr    error  // findBodyOffset's error, returned by Open
	bodyLimit  int64  // the body's size (Go's SectionReader limit)
	body       []byte // the compressed data (fewer bytes at the end of the archive)
	desc       []byte // the bytes after the body (the data descriptor's place)
}

// OpenReader will open the Zip file specified by name and return a ReadCloser.
//
// If any file inside the archive uses a non-local name
// (as defined by [filepath.IsLocal]) or a name containing backslashes
// and the GODEBUG environment variable contains `zipinsecurepath=0`,
// OpenReader returns the reader with an ErrInsecurePath error.
// A future version of Go may introduce this behavior by default.
// Programs that want to accept non-local names can ignore
// the ErrInsecurePath error and use the returned reader.
func OpenReader(name string) (*ReadCloser, error) {
	// GBC: the file is read whole (Go keeps it open and reads it with
	// ReadAt); Close only marks the ReadCloser closed.
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	r := new(ReadCloser)
	src := bytes.NewReader(data)
	if err = r.init(src, int64(len(data))); err != nil && err != ErrInsecurePath {
		return nil, err
	}
	r.name = name
	return r, err
}

// NewReader returns a new [Reader] reading from r, which is assumed to
// have the given size in bytes.
//
// If any file inside the archive uses a non-local name
// (as defined by [filepath.IsLocal]) or a name containing backslashes
// and the GODEBUG environment variable contains `zipinsecurepath=0`,
// NewReader returns the reader with an [ErrInsecurePath] error.
// A future version of Go may introduce this behavior by default.
// Programs that want to accept non-local names can ignore
// the [ErrInsecurePath] error and use the returned reader.
//
//gbc:param r=ref
func NewReader(r io.ReaderAt, size int64) (*Reader, error) {
	if size < 0 {
		return nil, errors.New("zip: size cannot be negative")
	}
	zr := new(Reader)
	var err error
	if err = zr.init(r, size); err != nil && err != ErrInsecurePath {
		return nil, err
	}
	return zr, err
}

//gbc:param rdr=ref
func (r *Reader) init(rdr io.ReaderAt, size int64) error {
	end, baseOffset, err := readDirectoryEnd(rdr, size)
	if err != nil {
		return err
	}
	r.baseOffset = baseOffset
	// Since the number of directory records is not validated, it is not
	// safe to preallocate r.File without first checking that the specified
	// number of files is reasonable, since a malformed archive may
	// indicate it contains up to 1 << 128 - 1 files. Since each file has a
	// header which will be _at least_ 30 bytes we can safely preallocate
	// if (data size / 30) >= end.directoryRecords.
	if end.directorySize < uint64(size) && (uint64(size)-end.directorySize)/30 >= end.directoryRecords {
		r.File = make([]*File, 0, end.directoryRecords)
	}
	r.Comment = end.comment
	// GBC: the directory is read from memory (Go: a bufio.Reader over a
	// SectionReader of rdr).
	start := r.baseOffset + int64(end.directoryOffset)
	if start < 0 {
		return errors.New("Seek: invalid offset")
	}
	dir, err := readSection(rdr, start, size-start)
	if err != nil {
		return err
	}
	buf := bytes.NewReader(dir)

	// The count of files inside a zip is truncated to fit in a uint16.
	// Gloss over this by reading headers until we encounter
	// a bad one, and then only report an ErrFormat or UnexpectedEOF if
	// the file count modulo 65536 is incorrect.
	for {
		f := &File{}
		err = readDirectoryHeader(f, buf)
		if err == ErrFormat || err == io.ErrUnexpectedEOF {
			break
		}
		if err != nil {
			return err
		}
		f.headerOffset += r.baseOffset
		f.load(rdr)
		r.File = append(r.File, f)
	}
	if uint16(len(r.File)) != uint16(end.directoryRecords) { // only compare 16 bits here
		// Return the readDirectoryHeader error if we read
		// the wrong number of directory entries.
		return err
	}
	if zipinsecurepath.Value() == "0" {
		for _, f := range r.File {
			if f.Name == "" {
				// Zip permits an empty file name field.
				continue
			}
			// The zip specification states that names must use forward slashes,
			// so consider any backslashes in the name insecure.
			if !isLocal(f.Name) || strings.Contains(f.Name, `\`) {
				zipinsecurepath.IncNonDefault()
				return ErrInsecurePath
			}
		}
	}
	return nil
}

// Close closes the Zip file, rendering it unusable for I/O.
func (rc *ReadCloser) Close() error {
	if rc.closed {
		return &fs.PathError{Op: "close", Path: rc.name, Err: fs.ErrClosed}
	}
	rc.closed = true
	return nil
}

// DataOffset returns the offset of the file's possibly-compressed
// data, relative to the beginning of the zip file.
//
// Most callers should instead use [File.Open], which transparently
// decompresses data and verifies checksums.
func (f *File) DataOffset() (offset int64, err error) {
	if f.bodyErr != nil {
		return 0, dupErr(f.bodyErr)
	}
	return f.headerOffset + f.bodyOffset, nil
}

// Open returns a [ReadCloser] that provides access to the [File]'s contents.
// Multiple files may be read concurrently.
func (f *File) Open() (io.ReadCloser, error) {
	if f.bodyErr != nil {
		return nil, dupErr(f.bodyErr)
	}
	if strings.HasSuffix(f.Name, "/") {
		// The ZIP specification (APPNOTE.TXT) specifies that directories, which
		// are technically zero-byte files, must not have any associated file
		// data. We previously tried failing here if f.CompressedSize64 != 0,
		// but it turns out that a number of implementations (namely, the Java
		// jar tool) don't properly set the storage method on directories
		// resulting in a file with compressed size > 0 but uncompressed size ==
		// 0. We still want to fail when a directory has associated uncompressed
		// data, but we are tolerant of cases where the uncompressed size is
		// zero but compressed size is not.
		if f.UncompressedSize64 != 0 {
			return &dirReader{ErrFormat}, nil
		} else {
			return &dirReader{io.EOF}, nil
		}
	}
	// GBC: Store and Deflate only (Go: the registered decompressors),
	// reading a copy of the body.
	var rc io.ReadCloser
	switch f.Method {
	case Store:
		rc = f.section()
	case Deflate:
		rc = flate.NewReader(f.section())
	default:
		return nil, ErrAlgorithm
	}
	s := checksumState{
		rc:    rc,
		hash:  crc32.NewIEEE(),
		crc32: f.CRC32,
		size:  f.UncompressedSize64,
	}
	if f.hasDataDescriptor() {
		s.desr = bytes.NewReader(bytes.Clone(f.desc))
		s.hasDesr = true
	}
	return &checksumReader{s: s}, nil
}

// OpenRaw returns a [Reader] that provides access to the [File]'s contents without
// decompression.
func (f *File) OpenRaw() (io.Reader, error) {
	if f.bodyErr != nil {
		return nil, dupErr(f.bodyErr)
	}
	return f.section(), nil
}

// section reads a copy of the body as Go's io.SectionReader of the
// archive does.
func (f *File) section() *sectionReader {
	return &sectionReader{s: sectionState{data: append([]byte(nil), f.body...), limit: f.bodyLimit}}
}

// sectionReader reads an entry's body as Go's io.SectionReader of the
// archive (wrapped by io.NopCloser for a stored entry): a read reaching
// past the archive's data returns its bytes with io.EOF.
type sectionReader struct {
	mu sync.Mutex //gbc:guards s
	s  sectionState
}

type sectionState struct {
	data  []byte
	pos   int64
	limit int64 // the section's size
}

func (r *sectionReader) Read(b []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.s.read(b)
}

func (r *sectionReader) Close() error { return nil }

//gbc:param b=mutview
func (s *sectionState) read(b []byte) (int, error) {
	if s.pos >= s.limit {
		return 0, io.EOF
	}
	if max := s.limit - s.pos; int64(len(b)) > max {
		b = b[0:max]
	}
	n := 0
	if s.pos < int64(len(s.data)) {
		n = copy(b, s.data[s.pos:])
	}
	s.pos += int64(n)
	if n < len(b) {
		return n, io.EOF
	}
	return n, nil
}

// load reads the entry's local header and body from r (GBC; Go reads
// them when the File is opened).
//
//gbc:param r=ref
func (f *File) load(r io.ReaderAt) {
	bodyOffset, err := f.findBodyOffset(r)
	if err != nil {
		f.bodyErr = err
		return
	}
	f.bodyOffset = bodyOffset
	off := f.headerOffset + bodyOffset
	size := int64(f.CompressedSize64)
	if size < 0 {
		size = 1<<63 - 1 - off // as io.NewSectionReader limits it
	}
	f.bodyLimit = size
	f.body, _ = readSection(r, off, size)
	if f.hasDataDescriptor() && int64(len(f.body)) == size && off+size >= 0 {
		f.desc, _ = readSection(r, off+size, dataDescriptorLen)
	}
}

// readSection reads n bytes at off, fewer at the end of r (the bytes an
// io.SectionReader of r would give).
//
//gbc:param r=ref
func readSection(r io.ReaderAt, off, n int64) ([]byte, error) {
	var out []byte
	var chunk [8192]byte
	for n > 0 && off >= 0 {
		k := len(chunk)
		if int64(k) > n {
			k = int(n)
		}
		m, err := r.ReadAt(chunk[:k], off)
		out = append(out, chunk[:m]...)
		off += int64(m)
		n -= int64(m)
		if err != nil {
			if err == io.EOF {
				return out, nil
			}
			return out, err
		}
		if m == 0 {
			break
		}
	}
	return out, nil
}

type dirReader struct {
	err error
}

//gbc:param b=mutview
func (r *dirReader) Read(b []byte) (int, error) {
	return 0, dupErr(r.err)
}

func (r *dirReader) Close() error {
	return nil
}

// checksumReader's state is behind a mutex (GBC: Read takes a shared
// receiver, as io.Reader's).
type checksumReader struct {
	mu sync.Mutex //gbc:guards s
	s  checksumState
}

func (r *checksumReader) Read(b []byte) (n int, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.s.read(b)
}

func (r *checksumReader) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.s.rc.Close()
}

type checksumState struct {
	rc      io.ReadCloser
	hash    hash.Hash32
	nread   uint64 // number of bytes read so far
	crc32   uint32 // (GBC: the File's CRC32 and UncompressedSize64)
	size    uint64
	desr    *bytes.Reader // where to read the data descriptor, if hasDesr
	hasDesr bool
	err     error // sticky error
}

//gbc:param b=mutview
func (r *checksumState) read(b []byte) (n int, err error) {
	if r.err != nil {
		return 0, dupErr(r.err)
	}
	n, err = r.rc.Read(b)
	r.hash.Write(b[:n])
	r.nread += uint64(n)
	if r.nread > r.size {
		return 0, ErrFormat
	}
	if err == nil {
		return
	}
	if err == io.EOF {
		if r.nread != r.size {
			return 0, io.ErrUnexpectedEOF
		}
		if r.hasDesr {
			if err1 := readDataDescriptor(r.desr, r.crc32); err1 != nil {
				if err1 == io.EOF {
					err = io.ErrUnexpectedEOF
				} else {
					err = err1
				}
			} else if r.hash.Sum32() != r.crc32 {
				err = ErrChecksum
			}
		} else {
			// If there's not a data descriptor, we still compare
			// the CRC32 of what we've read against the file header
			// or TOC's CRC32, if it seems like it was set.
			if r.crc32 != 0 && r.hash.Sum32() != r.crc32 {
				err = ErrChecksum
			}
		}
	}
	r.err = err
	return n, dupErr(r.err)
}

// findBodyOffset does the minimum work to verify the file has a header
// and returns the file body offset.
//
//gbc:param zipr=ref
func (f *File) findBodyOffset(zipr io.ReaderAt) (int64, error) {
	var buf [fileHeaderLen]byte
	if _, err := zipr.ReadAt(buf[:], f.headerOffset); err != nil {
		return 0, err
	}
	b := newReadBuf(buf[:])
	if sig := b.uint32(); sig != fileHeaderSignature {
		return 0, ErrFormat
	}
	b.skip(22) // skip over most of the header
	filenameLen := int(b.uint16())
	extraLen := int(b.uint16())
	return int64(fileHeaderLen + filenameLen + extraLen), nil
}

// readDirectoryHeader attempts to read a directory header from r.
// It returns io.ErrUnexpectedEOF if it cannot read a complete header,
// and ErrFormat if it doesn't find a valid header signature.
func readDirectoryHeader(f *File, r io.Reader) error {
	var buf [directoryHeaderLen]byte
	if _, err := io.ReadFull(r, buf[:]); err != nil {
		return err
	}
	b := newReadBuf(buf[:])
	if sig := b.uint32(); sig != directoryHeaderSignature {
		return ErrFormat
	}
	f.CreatorVersion = b.uint16()
	f.ReaderVersion = b.uint16()
	f.Flags = b.uint16()
	f.Method = b.uint16()
	f.ModifiedTime = b.uint16()
	f.ModifiedDate = b.uint16()
	f.CRC32 = b.uint32()
	f.CompressedSize = b.uint32()
	f.UncompressedSize = b.uint32()
	f.CompressedSize64 = uint64(f.CompressedSize)
	f.UncompressedSize64 = uint64(f.UncompressedSize)
	filenameLen := int(b.uint16())
	extraLen := int(b.uint16())
	commentLen := int(b.uint16())
	b.skip(4) // skipped start disk number and internal attributes (2x uint16)
	f.ExternalAttrs = b.uint32()
	f.headerOffset = int64(b.uint32())
	d := make([]byte, filenameLen+extraLen+commentLen)
	if _, err := io.ReadFull(r, d); err != nil {
		return err
	}
	f.Name = string(d[:filenameLen])
	f.Extra = append([]byte(nil), d[filenameLen:filenameLen+extraLen]...) // (GBC: a copy)
	f.Comment = string(d[filenameLen+extraLen:])

	// Determine the character encoding.
	utf8Valid1, utf8Require1 := detectUTF8(f.Name)
	utf8Valid2, utf8Require2 := detectUTF8(f.Comment)
	switch {
	case !utf8Valid1 || !utf8Valid2:
		// Name and Comment definitely not UTF-8.
		f.NonUTF8 = true
	case !utf8Require1 && !utf8Require2:
		// Name and Comment use only single-byte runes that overlap with UTF-8.
		f.NonUTF8 = false
	default:
		// Might be UTF-8, might be some other encoding; preserve existing flag.
		// Some ZIP writers use UTF-8 encoding without setting the UTF-8 flag.
		// Since it is impossible to always distinguish valid UTF-8 from some
		// other encoding (e.g., GBK or Shift-JIS), we trust the flag.
		f.NonUTF8 = f.Flags&0x800 == 0
	}

	needUSize := f.UncompressedSize == ^uint32(0)
	needCSize := f.CompressedSize == ^uint32(0)
	needHeaderOffset := f.headerOffset == int64(^uint32(0))

	// Best effort to find what we need.
	// Other zip authors might not even follow the basic format,
	// and we'll just ignore the Extra content in that case.
	var modified time.Time
parseExtras:
	for extra := newReadBuf(f.Extra); extra.len() >= 4; { // need at least tag and size
		fieldTag := extra.uint16()
		fieldSize := int(extra.uint16())
		if extra.len() < fieldSize {
			break
		}
		fieldBuf := extra.sub(fieldSize)

		switch fieldTag {
		case zip64ExtraID:
			f.zip64 = true

			// update directory values from the zip64 extra block.
			// They should only be consulted if the sizes read earlier
			// are maxed out.
			// See golang.org/issue/13367.
			if needUSize {
				needUSize = false
				if fieldBuf.len() < 8 {
					return ErrFormat
				}
				f.UncompressedSize64 = fieldBuf.uint64()
			}
			if needCSize {
				needCSize = false
				if fieldBuf.len() < 8 {
					return ErrFormat
				}
				f.CompressedSize64 = fieldBuf.uint64()
			}
			if needHeaderOffset {
				needHeaderOffset = false
				if fieldBuf.len() < 8 {
					return ErrFormat
				}
				f.headerOffset = int64(fieldBuf.uint64())
			}
		case ntfsExtraID:
			if fieldBuf.len() < 4 {
				continue parseExtras
			}
			fieldBuf.uint32()         // reserved (ignored)
			for fieldBuf.len() >= 4 { // need at least tag and size
				attrTag := fieldBuf.uint16()
				attrSize := int(fieldBuf.uint16())
				if fieldBuf.len() < attrSize {
					continue parseExtras
				}
				attrBuf := fieldBuf.sub(attrSize)
				if attrTag != 1 || attrSize != 24 {
					continue // Ignore irrelevant attributes
				}

				const ticksPerSecond = 1e7    // Windows timestamp resolution
				ts := int64(attrBuf.uint64()) // ModTime since Windows epoch
				secs := ts / ticksPerSecond
				nsecs := (1e9 / ticksPerSecond) * (ts % ticksPerSecond)
				epoch := time.Date(1601, time.January, 1, 0, 0, 0, 0, time.UTC)
				modified = time.Unix(epoch.Unix()+secs, nsecs)
			}
		case unixExtraID, infoZipUnixExtraID:
			if fieldBuf.len() < 8 {
				continue parseExtras
			}
			fieldBuf.uint32()              // AcTime (ignored)
			ts := int64(fieldBuf.uint32()) // ModTime since Unix epoch
			modified = time.Unix(ts, 0)
		case extTimeExtraID:
			if fieldBuf.len() < 5 || fieldBuf.uint8()&1 == 0 {
				continue parseExtras
			}
			ts := int64(fieldBuf.uint32()) // ModTime since Unix epoch
			modified = time.Unix(ts, 0)
		}
	}

	msdosModified := msDosTimeToTime(f.ModifiedDate, f.ModifiedTime)
	f.Modified = msdosModified
	if !modified.IsZero() {
		f.Modified = modified.UTC()

		// If legacy MS-DOS timestamps are set, we can use the delta between
		// the legacy and extended versions to estimate timezone offset.
		//
		// A non-UTC timezone is always used (even if offset is zero).
		// Thus, FileHeader.Modified.Location() == time.UTC is useful for
		// determining whether extended timestamps are present.
		// This is necessary for users that need to do additional time
		// calculations when dealing with legacy ZIP formats.
		if f.ModifiedTime != 0 || f.ModifiedDate != 0 {
			f.Modified = modified.In(timeZone(msdosModified.Sub(modified)))
		}
	}

	// Assume that uncompressed size 2³²-1 could plausibly happen in
	// an old zip32 file that was sharding inputs into the largest chunks
	// possible (or is just malicious; search the web for 42.zip).
	// If needUSize is true still, it means we didn't see a zip64 extension.
	// As long as the compressed size is not also 2³²-1 (implausible)
	// and the header is not also 2³²-1 (equally implausible),
	// accept the uncompressed size 2³²-1 as valid.
	// If nothing else, this keeps archive/zip working with 42.zip.
	_ = needUSize

	if needCSize || needHeaderOffset {
		return ErrFormat
	}

	return nil
}

//
//gbc:param r=ref
func readDataDescriptor(r *bytes.Reader, crc uint32) error {
	var buf [dataDescriptorLen]byte
	// The spec says: "Although not originally assigned a
	// signature, the value 0x08074b50 has commonly been adopted
	// as a signature value for the data descriptor record.
	// Implementers should be aware that ZIP files may be
	// encountered with or without this signature marking data
	// descriptors and should account for either case when reading
	// ZIP files to ensure compatibility."
	//
	// dataDescriptorLen includes the size of the signature but
	// first read just those 4 bytes to see if it exists.
	if _, err := io.ReadFull(r, buf[:4]); err != nil {
		return err
	}
	off := 0
	maybeSig := newReadBuf(buf[:4])
	if maybeSig.uint32() != dataDescriptorSignature {
		// No data descriptor signature. Keep these four
		// bytes.
		off += 4
	}
	if _, err := io.ReadFull(r, buf[off:12]); err != nil {
		return err
	}
	b := newReadBuf(buf[:12])
	if b.uint32() != crc {
		return ErrChecksum
	}

	// The two sizes that follow here can be either 32 bits or 64 bits
	// but the spec is not very clear on this and different
	// interpretations has been made causing incompatibilities. We
	// already have the sizes from the central directory so we can
	// just ignore these.

	return nil
}

//gbc:param r=ref
func readDirectoryEnd(r io.ReaderAt, size int64) (dir *directoryEnd, baseOffset int64, err error) {
	// look for directoryEndSignature in the last 1k, then in the last 65k
	var buf []byte
	var directoryEndOffset int64
	for i, bLen := range []int64{1024, 65 * 1024} {
		if bLen > size {
			bLen = size
		}
		buf = make([]byte, int(bLen))
		if _, err := r.ReadAt(buf, size-bLen); err != nil && err != io.EOF {
			return nil, 0, err
		}
		if p := findSignatureInBlock(buf); p >= 0 {
			buf = append([]byte(nil), buf[p:]...) // (GBC: a copy; Go re-slices)
			directoryEndOffset = size - bLen + int64(p)
			break
		}
		if i == 1 || bLen == size {
			return nil, 0, ErrFormat
		}
	}

	// read header into struct
	b := newReadBuf(buf[4:]) // skip signature
	d := &directoryEnd{
		diskNbr:            uint32(b.uint16()),
		dirDiskNbr:         uint32(b.uint16()),
		dirRecordsThisDisk: uint64(b.uint16()),
		directoryRecords:   uint64(b.uint16()),
		directorySize:      uint64(b.uint32()),
		directoryOffset:    uint64(b.uint32()),
		commentLen:         b.uint16(),
	}
	l := int(d.commentLen)
	if l > b.len() {
		return nil, 0, errors.New("zip: invalid comment length")
	}
	d.comment = string(b.b[b.i : b.i+l])

	// These values mean that the file can be a zip64 file
	if d.directoryRecords == 0xffff || d.directorySize == 0xffff || d.directoryOffset == 0xffffffff {
		p, err := findDirectory64End(r, directoryEndOffset)
		if err == nil && p >= 0 {
			directoryEndOffset = p
			err = readDirectory64End(r, p, d)
		}
		if err != nil {
			return nil, 0, err
		}
	}

	maxInt64 := uint64(1<<63 - 1)
	if d.directorySize > maxInt64 || d.directoryOffset > maxInt64 {
		return nil, 0, ErrFormat
	}

	baseOffset = directoryEndOffset - int64(d.directorySize) - int64(d.directoryOffset)

	// Make sure directoryOffset points to somewhere in our file.
	if o := baseOffset + int64(d.directoryOffset); o < 0 || o >= size {
		return nil, 0, ErrFormat
	}

	// If the directory end data tells us to use a non-zero baseOffset,
	// but we would find a valid directory entry if we assume that the
	// baseOffset is 0, then just use a baseOffset of 0.
	// We've seen files in which the directory end data gives us
	// an incorrect baseOffset.
	if baseOffset > 0 {
		off := int64(d.directoryOffset)
		// GBC: a directory header is at most 46+3*65535 bytes.
		hdr, _ := readSection(r, off, min(size-off, directoryHeaderLen+3*65535))
		if readDirectoryHeader(&File{}, bytes.NewReader(hdr)) == nil {
			baseOffset = 0
		}
	}

	return d, baseOffset, nil
}

// findDirectory64End tries to read the zip64 locator just before the
// directory end and returns the offset of the zip64 directory end if
// found.
//
//gbc:param r=ref
func findDirectory64End(r io.ReaderAt, directoryEndOffset int64) (int64, error) {
	locOffset := directoryEndOffset - directory64LocLen
	if locOffset < 0 {
		return -1, nil // no need to look for a header outside the file
	}
	buf := make([]byte, directory64LocLen)
	if _, err := r.ReadAt(buf, locOffset); err != nil {
		return -1, err
	}
	b := newReadBuf(buf)
	if sig := b.uint32(); sig != directory64LocSignature {
		return -1, nil
	}
	if b.uint32() != 0 { // number of the disk with the start of the zip64 end of central directory
		return -1, nil // the file is not a valid zip64-file
	}
	p := b.uint64()      // relative offset of the zip64 end of central directory record
	if b.uint32() != 1 { // total number of disks
		return -1, nil // the file is not a valid zip64-file
	}
	return int64(p), nil
}

// readDirectory64End reads the zip64 directory end and updates the
// directory end with the zip64 directory end values.
//
//gbc:param r=ref
func readDirectory64End(r io.ReaderAt, offset int64, d *directoryEnd) (err error) {
	buf := make([]byte, directory64EndLen)
	if _, err := r.ReadAt(buf, offset); err != nil {
		return err
	}

	b := newReadBuf(buf)
	if sig := b.uint32(); sig != directory64EndSignature {
		return ErrFormat
	}

	b.skip(12)                        // skip dir size, version and version needed (uint64 + 2x uint16)
	d.diskNbr = b.uint32()            // number of this disk
	d.dirDiskNbr = b.uint32()         // number of the disk with the start of the central directory
	d.dirRecordsThisDisk = b.uint64() // total number of entries in the central directory on this disk
	d.directoryRecords = b.uint64()   // total number of entries in the central directory
	d.directorySize = b.uint64()      // size of the central directory
	d.directoryOffset = b.uint64()    // offset of start of central directory with respect to the starting disk number

	return nil
}

func findSignatureInBlock(b []byte) int {
	for i := len(b) - directoryEndLen; i >= 0; i-- {
		// defined from directoryEndSignature in struct.go
		if b[i] == 'P' && b[i+1] == 'K' && b[i+2] == 0x05 && b[i+3] == 0x06 {
			// n is length of comment
			n := int(b[i+directoryEndLen-2]) | int(b[i+directoryEndLen-1])<<8
			if n+directoryEndLen+i > len(b) {
				// Truncated comment.
				// Some parsers (such as Info-ZIP) ignore the truncated comment
				// rather than treating it as a hard error.
				return -1
			}
			return i
		}
	}
	return -1
}

// readBuf is Go's readBuf as a cursor over a copy (GBC: a view cannot
// be re-sliced through a pointer).
type readBuf struct {
	b []byte
	i int
}

//gbc:param b=view
func newReadBuf(b []byte) readBuf {
	return readBuf{b: append([]byte(nil), b...)}
}

func (b *readBuf) len() int { return len(b.b) - b.i }

func (b *readBuf) skip(n int) { b.i += n }

func (b *readBuf) uint8() uint8 {
	v := b.b[b.i]
	b.i++
	return v
}

func (b *readBuf) uint16() uint16 {
	v := binary.LittleEndian.Uint16(b.b[b.i:])
	b.i += 2
	return v
}

func (b *readBuf) uint32() uint32 {
	v := binary.LittleEndian.Uint32(b.b[b.i:])
	b.i += 4
	return v
}

func (b *readBuf) uint64() uint64 {
	v := binary.LittleEndian.Uint64(b.b[b.i:])
	b.i += 8
	return v
}

func (b *readBuf) sub(n int) readBuf {
	b2 := newReadBuf(b.b[b.i : b.i+n])
	b.i += n
	return b2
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

// dupErr returns a copy of a stored error, which Go returns again
// itself (GBC: an error has one owner): sentinels and flate's error
// types are returned as themselves, another error as an error with its
// message.
//
//gbc:param err=ref
func dupErr(err error) error {
	switch {
	case err == nil:
		return nil
	case err == io.EOF:
		return io.EOF
	case err == io.ErrUnexpectedEOF:
		return io.ErrUnexpectedEOF
	case err == ErrFormat:
		return ErrFormat
	case err == ErrAlgorithm:
		return ErrAlgorithm
	case err == ErrChecksum:
		return ErrChecksum
	}
	if e, ok := err.(flate.CorruptInputError); ok {
		return flate.CorruptInputError(int64(e))
	}
	if e, ok := err.(flate.InternalError); ok {
		return flate.InternalError(string(e))
	}
	return errors.New(err.Error())
}
