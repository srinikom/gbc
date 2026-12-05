// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package http

// The algorithm uses at most sniffLen bytes to make its decision.
const sniffLen = 512

// DetectContentType implements the algorithm described at
// https://mimesniff.spec.whatwg.org/ to determine the Content-Type of
// the given data. It considers at most the first 512 bytes of data and
// always returns a valid MIME type: if it cannot determine a more
// specific one, it returns "application/octet-stream". (Go's signature
// table, as data instead of an interface per signature kind.)
func DetectContentType(data []byte) string {
	n := len(data)
	if n > sniffLen {
		n = sniffLen
	}
	firstNonWS := 0
	for firstNonWS < n && isWS(data[firstNonWS]) {
		firstNonWS++
	}
	for i := range sniffSignatures {
		if ct := sniffMatch(&sniffSignatures[i], data[:n], firstNonWS); ct != "" {
			return ct
		}
	}
	return "application/octet-stream" // fallback
}

// isWS reports whether the provided byte is a whitespace byte (0xWS)
// as defined in https://mimesniff.spec.whatwg.org/#terminology.
func isWS(b byte) bool {
	switch b {
	case '\t', '\n', '\x0c', '\r', ' ':
		return true
	}
	return false
}

// isTT reports whether the provided byte is a tag-terminating byte
// (0xTT) as defined in https://mimesniff.spec.whatwg.org/#terminology.
func isTT(b byte) bool {
	switch b {
	case ' ', '>':
		return true
	}
	return false
}

const (
	sigHTML = iota
	sigMasked
	sigExact
	sigMP4
	sigText
)

type sniffSig struct {
	kind      int
	pat, mask string
	skipWS    bool
	ct        string
}

// Data matching the table in section 6.
var sniffSignatures = []sniffSig{
	{kind: sigHTML, pat: "<!DOCTYPE HTML"},
	{kind: sigHTML, pat: "<HTML"},
	{kind: sigHTML, pat: "<HEAD"},
	{kind: sigHTML, pat: "<SCRIPT"},
	{kind: sigHTML, pat: "<IFRAME"},
	{kind: sigHTML, pat: "<H1"},
	{kind: sigHTML, pat: "<DIV"},
	{kind: sigHTML, pat: "<FONT"},
	{kind: sigHTML, pat: "<TABLE"},
	{kind: sigHTML, pat: "<A"},
	{kind: sigHTML, pat: "<STYLE"},
	{kind: sigHTML, pat: "<TITLE"},
	{kind: sigHTML, pat: "<B"},
	{kind: sigHTML, pat: "<BODY"},
	{kind: sigHTML, pat: "<BR"},
	{kind: sigHTML, pat: "<P"},
	{kind: sigHTML, pat: "<!--"},
	{kind: sigMasked, mask: "\xFF\xFF\xFF\xFF\xFF", pat: "<?xml", skipWS: true, ct: "text/xml; charset=utf-8"},
	{kind: sigExact, pat: "%PDF-", ct: "application/pdf"},
	{kind: sigExact, pat: "%!PS-Adobe-", ct: "application/postscript"},

	// UTF BOMs.
	{kind: sigMasked, mask: "\xFF\xFF\x00\x00", pat: "\xFE\xFF\x00\x00", ct: "text/plain; charset=utf-16be"},
	{kind: sigMasked, mask: "\xFF\xFF\x00\x00", pat: "\xFF\xFE\x00\x00", ct: "text/plain; charset=utf-16le"},
	{kind: sigMasked, mask: "\xFF\xFF\xFF\x00", pat: "\xEF\xBB\xBF\x00", ct: "text/plain; charset=utf-8"},

	// Image types
	{kind: sigExact, pat: "\x00\x00\x01\x00", ct: "image/x-icon"},
	{kind: sigExact, pat: "\x00\x00\x02\x00", ct: "image/x-icon"},
	{kind: sigExact, pat: "BM", ct: "image/bmp"},
	{kind: sigExact, pat: "GIF87a", ct: "image/gif"},
	{kind: sigExact, pat: "GIF89a", ct: "image/gif"},
	{kind: sigMasked, mask: "\xFF\xFF\xFF\xFF\x00\x00\x00\x00\xFF\xFF\xFF\xFF\xFF\xFF", pat: "RIFF\x00\x00\x00\x00WEBPVP", ct: "image/webp"},
	{kind: sigExact, pat: "\x89PNG\x0D\x0A\x1A\x0A", ct: "image/png"},
	{kind: sigExact, pat: "\xFF\xD8\xFF", ct: "image/jpeg"},

	// Audio and Video types
	{kind: sigMasked, mask: "\xFF\xFF\xFF\xFF\x00\x00\x00\x00\xFF\xFF\xFF\xFF", pat: "FORM\x00\x00\x00\x00AIFF", ct: "audio/aiff"},
	{kind: sigMasked, mask: "\xFF\xFF\xFF", pat: "ID3", ct: "audio/mpeg"},
	{kind: sigMasked, mask: "\xFF\xFF\xFF\xFF\xFF", pat: "OggS\x00", ct: "application/ogg"},
	{kind: sigMasked, mask: "\xFF\xFF\xFF\xFF\xFF\xFF\xFF\xFF", pat: "MThd\x00\x00\x00\x06", ct: "audio/midi"},
	{kind: sigMasked, mask: "\xFF\xFF\xFF\xFF\x00\x00\x00\x00\xFF\xFF\xFF\xFF", pat: "RIFF\x00\x00\x00\x00AVI ", ct: "video/avi"},
	{kind: sigMasked, mask: "\xFF\xFF\xFF\xFF\x00\x00\x00\x00\xFF\xFF\xFF\xFF", pat: "RIFF\x00\x00\x00\x00WAVE", ct: "audio/wave"},
	{kind: sigMP4},
	{kind: sigExact, pat: "\x1A\x45\xDF\xA3", ct: "video/webm"},

	// Font types
	{kind: sigMasked,
		pat:  "\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00LP",
		mask: "\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\xFF\xFF",
		ct:   "application/vnd.ms-fontobject"},
	{kind: sigExact, pat: "\x00\x01\x00\x00", ct: "font/ttf"},
	{kind: sigExact, pat: "OTTO", ct: "font/otf"},
	{kind: sigExact, pat: "ttcf", ct: "font/collection"},
	{kind: sigExact, pat: "wOFF", ct: "font/woff"},
	{kind: sigExact, pat: "wOF2", ct: "font/woff2"},

	// Archive types
	{kind: sigExact, pat: "\x1F\x8B\x08", ct: "application/x-gzip"},
	{kind: sigExact, pat: "PK\x03\x04", ct: "application/zip"},
	{kind: sigExact, pat: "Rar!\x1A\x07\x00", ct: "application/x-rar-compressed"},
	{kind: sigExact, pat: "Rar!\x1A\x07\x01\x00", ct: "application/x-rar-compressed"},

	{kind: sigExact, pat: "\x00\x61\x73\x6D", ct: "application/wasm"},

	{kind: sigText}, // should be last
}

func sniffMatch(s *sniffSig, data []byte, firstNonWS int) string {
	switch s.kind {
	case sigExact:
		if len(data) < len(s.pat) {
			return ""
		}
		for i := 0; i < len(s.pat); i++ {
			if data[i] != s.pat[i] {
				return ""
			}
		}
		return s.ct
	case sigMasked:
		start := 0
		if s.skipWS {
			start = firstNonWS
		}
		if len(s.pat) != len(s.mask) || len(data)-start < len(s.pat) {
			return ""
		}
		for i := 0; i < len(s.pat); i++ {
			if data[start+i]&s.mask[i] != s.pat[i] {
				return ""
			}
		}
		return s.ct
	case sigHTML:
		d := data[firstNonWS:]
		if len(d) < len(s.pat)+1 {
			return ""
		}
		for i := 0; i < len(s.pat); i++ {
			b := s.pat[i]
			db := d[i]
			if 'A' <= b && b <= 'Z' {
				db &= 0xDF
			}
			if b != db {
				return ""
			}
		}
		// Next byte must be a tag-terminating byte(0xTT).
		if !isTT(d[len(s.pat)]) {
			return ""
		}
		return "text/html; charset=utf-8"
	case sigMP4:
		// https://mimesniff.spec.whatwg.org/#signature-for-mp4
		if len(data) < 12 {
			return ""
		}
		boxSize := int(data[0])<<24 | int(data[1])<<16 | int(data[2])<<8 | int(data[3])
		if len(data) < boxSize || boxSize%4 != 0 {
			return ""
		}
		if string(data[4:8]) != "ftyp" {
			return ""
		}
		for st := 8; st < boxSize; st += 4 {
			if st == 12 {
				// Ignores the four bytes that correspond to the version number of the "major brand".
				continue
			}
			if string(data[st:st+3]) == "mp4" {
				return "video/mp4"
			}
		}
		return ""
	}
	// text: no binary data bytes (https://mimesniff.spec.whatwg.org/#binary-data-byte)
	for i := firstNonWS; i < len(data); i++ {
		b := data[i]
		switch {
		case b <= 0x08,
			b == 0x0B,
			0x0E <= b && b <= 0x1A,
			0x1C <= b && b <= 0x1F:
			return ""
		}
	}
	return "text/plain; charset=utf-8"
}
