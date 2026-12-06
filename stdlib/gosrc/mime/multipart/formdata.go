// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package multipart

import (
	"bufio"
	"errors"
	"io"
	"math"
	"net/textproto"
	"sync"
)

// ErrMessageTooLarge is returned by ReadForm if the message form
// data is too large to be processed.
var ErrMessageTooLarge = errors.New("multipart: message too large")

// readForm is Reader.ReadForm (GBC: file parts are kept in memory
// whatever their size; the limits and errors are Go's).
func (r *readerCore) readForm(br *bufio.Reader, maxMemory int64) (*Form, error) {
	form := &Form{make(map[string][]string), make(map[string][]*FileHeader)}
	maxParts := 1000
	maxHeaders := maxMIMEHeaders()

	// Files are stored in memory up to maxFileMemoryBytes (GBC: and,
	// where Go would write them to disk, in memory too, without
	// counting them against maxMemoryBytes, as Go).
	maxFileMemoryBytes := maxMemory
	if maxFileMemoryBytes == math.MaxInt64 {
		maxFileMemoryBytes--
	}
	// Reserve an additional 10 MB for non-file parts.
	maxMemoryBytes := maxMemory + int64(10<<20)
	if maxMemoryBytes <= 0 {
		if maxMemory < 0 {
			maxMemoryBytes = 0
		} else {
			maxMemoryBytes = math.MaxInt64
		}
	}
	for {
		p, err := r.nextPart(br, false, maxMemoryBytes, maxHeaders)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if maxParts <= 0 {
			return nil, ErrMessageTooLarge
		}
		maxParts--

		name := p.FormName()
		if name == "" {
			continue
		}
		filename := p.FileName()

		// Multiple values for the same key (one map entry, longer slice) are cheaper
		// than the same number of values for different keys (many map entries), but
		// using a consistent per-value cost for overhead is simpler.
		const mapEntryOverhead = 200
		maxMemoryBytes -= int64(len(name))
		maxMemoryBytes -= mapEntryOverhead
		if maxMemoryBytes < 0 {
			// We can't actually take this path, since nextPart would already have
			// rejected the MIME headers for being too large. Check anyway.
			return nil, ErrMessageTooLarge
		}

		// GBC: the body was read when the part was made; perr is the
		// error that ended it (Go's io.CopyN returns it when the body
		// ends before the limit)
		p.mu.Lock()
		data := p.s.takeData()
		perr := p.s.nextErr()
		p.mu.Unlock()

		if filename == "" {
			// value, store as string in memory
			n := int64(len(data))
			if n > maxMemoryBytes {
				n = maxMemoryBytes + 1
			} else if perr != io.EOF {
				return nil, perr
			}
			maxMemoryBytes -= n
			if maxMemoryBytes < 0 {
				return nil, ErrMessageTooLarge
			}
			form.Value[name] = append(form.Value[name], string(data))
			continue
		}

		// file, store in memory or on disk
		const fileHeaderSize = 100
		maxMemoryBytes -= mimeHeaderSize(p.Header)
		maxMemoryBytes -= mapEntryOverhead
		maxMemoryBytes -= fileHeaderSize
		if maxMemoryBytes < 0 {
			return nil, ErrMessageTooLarge
		}
		for _, v := range p.Header {
			maxHeaders -= int64(len(v))
		}
		if perr != io.EOF {
			return nil, perr
		}
		if n := int64(len(data)); n <= maxFileMemoryBytes {
			maxFileMemoryBytes -= n
			maxMemoryBytes -= n
		}
		//gbc:take
		header := p.Header
		fh := &FileHeader{
			Filename: filename,
			Header:   header,
			Size:     int64(len(data)),
			content:  data,
		}
		form.File[name] = append(form.File[name], fh)
	}

	return form, nil
}

func mimeHeaderSize(h textproto.MIMEHeader) (size int64) {
	size = 400
	for k, vs := range h {
		size += int64(len(k))
		size += 200 // map entry overhead
		for _, v := range vs {
			size += int64(len(v))
		}
	}
	return size
}

// Form is a parsed multipart form.
// Its File parts are stored either in memory or on disk,
// and are accessible via the [*FileHeader]'s Open method.
// Its Value parts are stored as strings.
// Both are keyed by field name.
type Form struct {
	Value map[string][]string
	File  map[string][]*FileHeader
}

// RemoveAll removes any temporary files associated with a [Form]
// (GBC: there are none).
func (f *Form) RemoveAll() error {
	return nil
}

// A FileHeader describes a file part of a multipart request.
type FileHeader struct {
	Filename string
	Header   textproto.MIMEHeader
	Size     int64

	content []byte
}

// Open opens and returns the [FileHeader]'s associated File.
func (fh *FileHeader) Open() (File, error) {
	return &sectionReadCloser{s: section{data: append([]byte{}, fh.content...)}}, nil
}

// File is an interface to access the file part of a multipart message.
// Its contents may be either stored in memory or on disk.
// If stored on disk, the File's underlying concrete type will be an *os.File.
// (GBC: Seek is listed here; Go embeds io.Seeker.)
type File interface {
	io.Reader
	io.ReaderAt
	Seek(offset int64, whence int) (int64, error)
	io.Closer
}

// helper types to turn a []byte into a File

// sectionReadCloser is a File over a file part's bytes (Go: an
// io.SectionReader over a bytes.Reader).
type sectionReadCloser struct {
	mu sync.Mutex //gbc:guards s
	s  section
}

type section struct {
	data []byte
	off  int64
}

var errWhence = errors.New("Seek: invalid whence")
var errOffset = errors.New("Seek: invalid offset")

func (rc *sectionReadCloser) Read(p []byte) (int, error) {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	if rc.s.off >= int64(len(rc.s.data)) {
		return 0, io.EOF
	}
	n := copy(p, rc.s.data[rc.s.off:])
	rc.s.off += int64(n)
	return n, nil
}

func (rc *sectionReadCloser) ReadAt(p []byte, off int64) (int, error) {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	if off < 0 || off >= int64(len(rc.s.data)) {
		return 0, io.EOF
	}
	n := copy(p, rc.s.data[off:])
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

func (rc *sectionReadCloser) Seek(offset int64, whence int) (int64, error) {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	switch whence {
	default:
		return 0, errWhence
	case io.SeekStart:
	case io.SeekCurrent:
		offset += rc.s.off
	case io.SeekEnd:
		offset += int64(len(rc.s.data))
	}
	if offset < 0 {
		return 0, errOffset
	}
	rc.s.off = offset
	return offset, nil
}

func (rc *sectionReadCloser) Close() error {
	return nil
}
