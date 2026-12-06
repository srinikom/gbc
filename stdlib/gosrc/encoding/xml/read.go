// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xml

// The parts of XML decoding (Go's read.go) that do not touch the
// target: errors, field matching, text parsing. The target is written
// in read_gbc.go.

import (
	"strconv"
	"strings"
)

// An UnmarshalError represents an error in the unmarshaling process.
type UnmarshalError string

func (e UnmarshalError) Error() string { return string(e) }

const maxUnmarshalDepth = 10000

// charData reads the rest of the element whose start was consumed and
// returns its character data at depth 1 (Go's unmarshalTextInterface).
func (d *decoder) charData() ([]byte, error) {
	var buf []byte
	depth := 1
	for depth > 0 {
		t, err := d.next()
		if err != nil {
			return nil, err
		}
		switch t.kind {
		case tokCharData:
			if depth == 1 {
				buf = append(buf, t.data...)
			}
		case tokStart:
			depth++
		case tokEnd:
			depth--
		}
	}
	return buf, nil
}

// pathMatch finds the field of tinfo for the start element name below
// parents (Go's unmarshalPath): the index of a field it fills, or -1 and
// the longer parent chain to descend into (nil: not consumed).
func pathMatch(tinfo *typeInfo, parents []string, name *Name) (int, []string) {
Loop:
	for i := range tinfo.fields {
		finfo := &tinfo.fields[i]
		if finfo.flags&fElement == 0 || len(finfo.parents) < len(parents) || finfo.xmlns != "" && finfo.xmlns != name.Space {
			continue
		}
		for j := range parents {
			if parents[j] != finfo.parents[j] {
				continue Loop
			}
		}
		if len(finfo.parents) == len(parents) && finfo.name == name.Local {
			// It's a perfect match, unmarshal the field.
			return i, nil
		}
		if len(finfo.parents) > len(parents) && finfo.parents[len(parents)] == name.Local {
			// It's a prefix for the field. Break and recurse
			// since it's not ok for one field path to be itself
			// the prefix for another field path.
			return -1, cloneStrings(finfo.parents[:len(parents)+1])
		}
	}
	return -1, nil
}

// cloneStrings returns a copy of s.
func cloneStrings(s []string) []string {
	var out []string
	for i := range s {
		//gbc:clone
		e := s[i]
		out = append(out, e)
	}
	return out
}

// attrMatches reports whether the attribute a fills the attr field f.
func attrMatches(f *fieldInfo, a *Attr) bool {
	return a.Name.Local == f.name && (f.xmlns == "" || f.xmlns == a.Name.Space)
}

// firstField returns the index of the first field of tinfo with the
// given mode, or -1.
func firstField(tinfo *typeInfo, mode1, mode2 fieldFlags) int {
	for i := range tinfo.fields {
		if m := tinfo.fields[i].flags & fMode; m == mode1 || m == mode2 {
			return i
		}
	}
	return -1
}

func parseInt(src []byte, bits int) (int64, error) {
	return strconv.ParseInt(strings.TrimSpace(string(src)), 10, bits)
}

func parseUint(src []byte, bits int) (uint64, error) {
	return strconv.ParseUint(strings.TrimSpace(string(src)), 10, bits)
}

func parseFloat(src []byte, bitSize int) (float64, error) {
	return strconv.ParseFloat(strings.TrimSpace(string(src)), bitSize)
}

func parseBool(src []byte) (bool, error) {
	return strconv.ParseBool(strings.TrimSpace(string(src)))
}

// GBC's limits on the write path: a value it cannot create (a type whose
// zero value is not all zero bytes) and a reference it may not write
// through.
func createErr(ts string) error {
	return &decodeErr{"xml: cannot unmarshal into " + ts + ": GBC cannot create a value of this type"}
}

func refErr(ts string) error {
	return &decodeErr{"xml: cannot unmarshal into " + ts + ": GBC does not write through a reference"}
}
