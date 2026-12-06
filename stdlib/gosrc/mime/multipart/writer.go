// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package multipart

// GBC (M75 T4): the Writer's logic as functions (writer_gbc.go holds
// the Writer[a], which borrows its stream, and the buffered part
// writers).

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/textproto"
	"sort"
	"strings"
)

// checkBoundary is SetBoundary's check.
func checkBoundary(boundary string) error {
	// rfc2046#section-5.1.1
	if len(boundary) < 1 || len(boundary) > 70 {
		return errors.New("mime: invalid boundary length")
	}
	end := len(boundary) - 1
	for i, b := range boundary {
		if 'A' <= b && b <= 'Z' || 'a' <= b && b <= 'z' || '0' <= b && b <= '9' {
			continue
		}
		switch b {
		case '\'', '(', ')', '+', '_', ',', '-', '.', '/', ':', '=', '?':
			continue
		case ' ':
			if i != end {
				continue
			}
		}
		return errors.New("mime: invalid boundary character")
	}
	return nil
}

// formDataContentType is Writer.FormDataContentType.
func formDataContentType(b string) string {
	// We must quote the boundary if it contains any of the
	// tspecials characters defined by RFC 2045, or space.
	if strings.ContainsAny(b, `()<>@,;:\"/[]?= `) {
		b = `"` + b + `"`
	}
	return "multipart/form-data; boundary=" + b
}

func randomBoundary() string {
	var buf [30]byte
	_, err := io.ReadFull(rand.Reader, buf[:])
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%x", buf[:])
}

// partHeader is the boundary line and header CreatePart writes.
func partHeader(boundary string, first bool, header textproto.MIMEHeader) []byte {
	var b bytes.Buffer
	if !first {
		fmt.Fprintf(&b, "\r\n--%s\r\n", boundary)
	} else {
		fmt.Fprintf(&b, "--%s\r\n", boundary)
	}

	keys := make([]string, 0, len(header))
	for k := range header {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		vs := header[k]
		for i := range vs { // GBC: an index loop (ranging moves the map's slice)
			fmt.Fprintf(&b, "%s: %s\r\n", k, vs[i])
		}
	}
	fmt.Fprintf(&b, "\r\n")
	return b.Bytes()
}

var quoteEscaper = strings.NewReplacer("\\", "\\\\", `"`, "\\\"", "\r", "%0D", "\n", "%0A")

// escapeQuotes is Go's.
func escapeQuotes(s string) string {
	return quoteEscaper.Replace(s)
}

// formFileHeader is CreateFormFile's header.
func formFileHeader(fieldname, filename string) textproto.MIMEHeader {
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", FileContentDisposition(fieldname, filename))
	h.Set("Content-Type", "application/octet-stream")
	return h
}

// formFieldHeader is CreateFormField's header.
func formFieldHeader(fieldname string) textproto.MIMEHeader {
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition",
		fmt.Sprintf(`form-data; name="%s"`, escapeQuotes(fieldname)))
	return h
}

// FileContentDisposition returns the value of a Content-Disposition header
// with the provided field name and file name.
func FileContentDisposition(fieldname, filename string) string {
	return fmt.Sprintf(`form-data; name="%s"; filename="%s"`,
		escapeQuotes(fieldname), escapeQuotes(filename))
}
