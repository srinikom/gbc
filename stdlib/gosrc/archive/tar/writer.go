// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tar

import (
	"io"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

// writeState is a Writer's state (Go's Writer fields but the stream,
// which the Writer borrows and passes to each call).
type writeState struct {
	pad  int64      // Amount of padding to write after current file entry
	curr fileWriter // Writer for current file entry
	hdr  Header     // Shallow copy of Header that is safe for mutations
	blk  block      // Buffer to use as temporary local storage

	// err is a persistent error.
	// It is only the responsibility of every exported method of Writer to
	// ensure that this error is sticky.
	err error
}

// fileWriter is the current entry's writer (Go's regFileWriter; Go's
// sparseFileWriter is never made: its header code is commented out).
type fileWriter struct {
	nb int64 // Number of remaining bytes to write
}

// flush is Go's Writer.Flush.
//
//gbc:param w=ref
func (tw *writeState) flush(w io.Writer) error {
	if tw.err != nil {
		return tw.stickyErr()
	}
	if nb := tw.curr.logicalRemaining(); nb > 0 {
		return &missedError{nb}
	}
	if _, err := w.Write(zeroBlock[:tw.pad]); err != nil {
		tw.err = err
		return tw.stickyErr()
	}
	tw.pad = 0
	return nil
}

// missedError is Flush's fmt.Errorf("archive/tar: missed writing %d bytes", nb).
type missedError struct{ nb int64 }

func (e *missedError) Error() string {
	return "archive/tar: missed writing " + strconv.FormatInt(e.nb, 10) + " bytes"
}

// writeHeader is Go's Writer.WriteHeader.
//
//gbc:param w=ref hdr=ref
func (tw *writeState) writeHeader(w io.Writer, hdr *Header) error {
	if err := tw.flush(w); err != nil {
		return err
	}
	tw.hdr = hdr.clone() // Shallow copy of Header (GBC: a copy, maps cloned)

	// Avoid usage of the legacy TypeRegA flag, and automatically promote
	// it to use TypeReg or TypeDir.
	if tw.hdr.Typeflag == TypeRegA {
		if strings.HasSuffix(tw.hdr.Name, "/") {
			tw.hdr.Typeflag = TypeDir
		} else {
			tw.hdr.Typeflag = TypeReg
		}
	}

	// Round ModTime and ignore AccessTime and ChangeTime unless
	// the format is explicitly chosen.
	// This ensures nominal usage of WriteHeader (without specifying the format)
	// does not always result in the PAX format being chosen, which
	// causes a 1KiB hdr to be written instead of 512B.
	if tw.hdr.Format == FormatUnknown {
		tw.hdr.ModTime = tw.hdr.ModTime.Round(time.Second)
		tw.hdr.AccessTime = time.Time{}
		tw.hdr.ChangeTime = time.Time{}
	}

	allowedFormats, paxHdrs, err := tw.hdr.allowedFormats()
	switch {
	case allowedFormats.has(FormatUSTAR):
		tw.err = tw.writeUSTARHeader(w)
		return tw.stickyErr()
	case allowedFormats.has(FormatPAX):
		tw.err = tw.writePAXHeader(w, paxHdrs)
		return tw.stickyErr()
	case allowedFormats.has(FormatGNU):
		tw.err = tw.writeGNUHeader(w)
		return tw.stickyErr()
	default:
		return err // Non-fatal error
	}
}

// writeUSTARHeader writes tw.hdr (Go passes &tw.hdr).
//
//gbc:param w=ref
func (tw *writeState) writeUSTARHeader(w io.Writer) error {
	// Check if we can use USTAR prefix/suffix splitting.
	var namePrefix string
	if prefix, suffix, ok := splitUSTARPath(tw.hdr.Name); ok {
		namePrefix, tw.hdr.Name = prefix, suffix
	}

	// Pack the main header.
	var f formatter
	tw.templateV7Plus(&f, fmtStrPlain, fmtNumOctal)
	f.formatString(tw.blk[345:500], namePrefix)
	tw.blk.setFormat(FormatUSTAR)
	if f.err != nil {
		return f.err // Should never happen since header is validated
	}
	size, flag := tw.hdr.Size, tw.hdr.Typeflag
	return tw.writeRawHeader(w, size, flag)
}

// writePAXHeader writes tw.hdr (Go passes &tw.hdr).
//
//gbc:param w=ref
func (tw *writeState) writePAXHeader(w io.Writer, paxHdrs map[string]string) error {
	realName := tw.hdr.Name

	// (Go: the sparse file support is commented out.)

	// Write PAX records to the output.
	isGlobal := tw.hdr.Typeflag == TypeXGlobalHeader
	if len(paxHdrs) > 0 || isGlobal {
		// Write each record to a buffer.
		var buf strings.Builder
		// Sort keys for deterministic ordering.
		for _, k := range slices.Sorted(maps.Keys(paxHdrs)) {
			rec, err := formatPAXRecord(k, paxHdrs[k])
			if err != nil {
				return err
			}
			buf.WriteString(rec)
		}

		// Write the extended header file.
		var name string
		var flag byte
		if isGlobal {
			name = realName
			if name == "" {
				name = "GlobalHead.0.0"
			}
			flag = TypeXGlobalHeader
		} else {
			dir, file := path.Split(realName)
			name = path.Join(dir, "PaxHeaders.0", file)
			flag = TypeXHeader
		}
		data := buf.String()
		if len(data) > maxSpecialFileSize {
			return ErrFieldTooLong
		}
		if err := tw.writeRawFile(w, name, data, flag, FormatPAX); err != nil || isGlobal {
			return err // Global headers return here
		}
	}

	// Pack the main header.
	var f formatter // Ignore errors since they are expected
	tw.templateV7Plus(&f, fmtStrASCII, fmtNumOctal)
	tw.blk.setFormat(FormatPAX)
	size, flag := tw.hdr.Size, tw.hdr.Typeflag
	if err := tw.writeRawHeader(w, size, flag); err != nil {
		return err
	}

	// (Go: the sparse file support is commented out.)
	return nil
}

// writeGNUHeader writes tw.hdr (Go passes &tw.hdr).
//
//gbc:param w=ref
func (tw *writeState) writeGNUHeader(w io.Writer) error {
	// Use long-link files if Name or Linkname exceeds the field size.
	const longName = "././@LongLink"
	if len(tw.hdr.Name) > nameSize {
		data := tw.hdr.Name + "\x00"
		if err := tw.writeRawFile(w, longName, data, TypeGNULongName, FormatGNU); err != nil {
			return err
		}
	}
	if len(tw.hdr.Linkname) > nameSize {
		data := tw.hdr.Linkname + "\x00"
		if err := tw.writeRawFile(w, longName, data, TypeGNULongLink, FormatGNU); err != nil {
			return err
		}
	}

	// Pack the main header.
	var f formatter // Ignore errors since they are expected
	tw.templateV7Plus(&f, fmtStrPlain, fmtNumNumeric)
	if !tw.hdr.AccessTime.IsZero() {
		f.formatNumeric(tw.blk[345:357], tw.hdr.AccessTime.Unix())
	}
	if !tw.hdr.ChangeTime.IsZero() {
		f.formatNumeric(tw.blk[357:369], tw.hdr.ChangeTime.Unix())
	}
	// (Go: the sparse file support is commented out, so no sparse map
	// is written.)
	tw.blk.setFormat(FormatGNU)
	size, flag := tw.hdr.Size, tw.hdr.Typeflag
	return tw.writeRawHeader(w, size, flag)
}

// The formatters templateV7Plus uses (Go passes the method values
// f.formatString or a closure over toASCII, and f.formatOctal or
// f.formatNumeric).
const (
	fmtStrPlain = iota
	fmtStrASCII
)

const (
	fmtNumOctal = iota
	fmtNumNumeric
)

func (f *formatter) str(mode int, b []byte, s string) {
	if mode == fmtStrASCII {
		s = toASCII(s)
	}
	f.formatString(b, s)
}

func (f *formatter) num(mode int, b []byte, x int64) {
	if mode == fmtNumNumeric {
		f.formatNumeric(b, x)
	} else {
		f.formatOctal(b, x)
	}
}

// (GBC: the fields written here are the block's ranges, which Go's
// accessors return; the accessors in format.go read them.)

// templateV7Plus fills out the V7 fields of a block using values from
// tw.hdr. It also fills out fields (uname, gname, devmajor, devminor)
// that are shared in the USTAR, PAX, and GNU formats using the given
// formatting functions. The block is tw.blk.
//
// The block returned is only valid until the next call to
// templateV7Plus or writeRawFile.
func (tw *writeState) templateV7Plus(f *formatter, strMode, numMode int) {
	tw.blk.reset()

	modTime := tw.hdr.ModTime
	if modTime.IsZero() {
		modTime = time.Unix(0, 0)
	}

	tw.blk[156:157][0] = tw.hdr.Typeflag
	f.str(strMode, tw.blk[0:100], tw.hdr.Name)
	f.str(strMode, tw.blk[157:257], tw.hdr.Linkname)
	f.num(numMode, tw.blk[100:108], tw.hdr.Mode)
	f.num(numMode, tw.blk[108:116], int64(tw.hdr.Uid))
	f.num(numMode, tw.blk[116:124], int64(tw.hdr.Gid))
	f.num(numMode, tw.blk[124:136], tw.hdr.Size)
	f.num(numMode, tw.blk[136:148], modTime.Unix())

	f.str(strMode, tw.blk[265:297], tw.hdr.Uname)
	f.str(strMode, tw.blk[297:329], tw.hdr.Gname)
	f.num(numMode, tw.blk[329:337], tw.hdr.Devmajor)
	f.num(numMode, tw.blk[337:345], tw.hdr.Devminor)
}

// writeRawFile writes a minimal file with the given name and flag type.
// It uses format to encode the header format and will write data as the body.
// It uses default values for all of the other fields (as BSD and GNU tar does).
//
//gbc:param w=ref
func (tw *writeState) writeRawFile(w io.Writer, name, data string, flag byte, format Format) error {
	tw.blk.reset()

	// Best effort for the filename.
	name = toASCII(name)
	if len(name) > nameSize {
		name = name[:nameSize]
	}
	name = strings.TrimRight(name, "/")

	var f formatter
	tw.blk[156:157][0] = flag
	f.formatString(tw.blk[0:100], name)
	f.formatOctal(tw.blk[100:108], 0)
	f.formatOctal(tw.blk[108:116], 0)
	f.formatOctal(tw.blk[116:124], 0)
	f.formatOctal(tw.blk[124:136], int64(len(data))) // Must be < 8GiB
	f.formatOctal(tw.blk[136:148], 0)
	tw.blk.setFormat(format)
	if f.err != nil {
		return f.err // Only occurs if size condition is violated
	}

	// Write the header and data.
	if err := tw.writeRawHeader(w, int64(len(data)), flag); err != nil {
		return err
	}
	_, err := tw.write(w, []byte(data))
	return err
}

// writeRawHeader writes the value of tw.blk, regardless of its value.
// It sets up the Writer such that it can accept a file of the given size.
// If the flag is a special header-only flag, then the size is treated as zero.
//
//gbc:param w=ref
func (tw *writeState) writeRawHeader(w io.Writer, size int64, flag byte) error {
	if err := tw.flush(w); err != nil {
		return err
	}
	if _, err := w.Write(tw.blk[:]); err != nil {
		return err
	}
	if isHeaderOnlyType(flag) {
		size = 0
	}
	tw.curr = fileWriter{nb: size}
	tw.pad = blockPadding(size)
	return nil
}

// splitUSTARPath splits a path according to USTAR prefix and suffix rules.
// If the path is not splittable, then it will return ("", "", false).
func splitUSTARPath(name string) (prefix, suffix string, ok bool) {
	length := len(name)
	if length <= nameSize || !isASCII(name) {
		return "", "", false
	} else if length > prefixSize+1 {
		length = prefixSize + 1
	} else if name[length-1] == '/' {
		length--
	}

	i := strings.LastIndex(name[:length], "/")
	nlen := len(name) - i - 1 // nlen is length of suffix
	plen := i                 // plen is length of prefix
	if i <= 0 || nlen > nameSize || nlen == 0 || plen > prefixSize {
		return "", "", false
	}
	return name[:i], name[i+1:], true
}

// write is Go's Writer.Write.
//
//gbc:param w=ref
func (tw *writeState) write(w io.Writer, b []byte) (int, error) {
	if tw.err != nil {
		return 0, tw.stickyErr()
	}
	n, err := tw.curr.write(w, b)
	if err != nil && err != ErrWriteTooLong {
		ret, keep := dupErr(err)
		tw.err = keep
		err = ret
	}
	return n, err
}

// close is Go's Writer.Close.
//
//gbc:param w=ref
func (tw *writeState) close(w io.Writer) error {
	if tw.err == ErrWriteAfterClose {
		return nil
	}
	if tw.err != nil {
		return tw.stickyErr()
	}

	// Trailer: two zero blocks.
	err := tw.flush(w)
	for i := 0; i < 2 && err == nil; i++ {
		_, err = w.Write(zeroBlock[:])
	}

	// Ensure all future actions are invalid.
	tw.err = ErrWriteAfterClose
	return err // Report IO errors
}

// write is regFileWriter.Write.
//
//gbc:param w=ref
func (fw *fileWriter) write(w io.Writer, b []byte) (n int, err error) {
	overwrite := int64(len(b)) > fw.nb
	if overwrite {
		b = b[:fw.nb]
	}
	if len(b) > 0 {
		n, err = w.Write(b)
		fw.nb -= int64(n)
	}
	switch {
	case err != nil:
		return n, err
	case overwrite:
		return n, ErrWriteTooLong
	default:
		return n, nil
	}
}

func (fw *fileWriter) logicalRemaining() int64 {
	return fw.nb
}

func (fw *fileWriter) physicalRemaining() int64 {
	return fw.nb
}

// stickyErr returns tw.err again (dupErr).
func (tw *writeState) stickyErr() error {
	//gbc:take
	err, keep := dupErr(tw.err)
	tw.err = keep
	return err
}
