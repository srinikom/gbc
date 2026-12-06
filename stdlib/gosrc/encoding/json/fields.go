// Copyright 2010 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package json

// The JSON fields of a struct type, adapted from Go's encoding/json
// (encode.go typeFields): GBC's reflect.Type has no ==, so types are
// told apart by their strings, and the fields are computed per call
// instead of cached.

import (
	"reflect"
	"strings"
)

// A field represents a single field found in a struct.
type field struct {
	name    string
	nameEsc string // `"name":` with HTML escaping
	nameRaw string // `"name":` without it

	tag       bool
	index     []int
	typ       reflect.Type
	omitEmpty bool
	omitZero  bool
	quoted    bool
}

// fieldLess orders fields by name, then depth, then tag presence, then
// index sequence (Go's typeFields sort).
func fieldLess(a, b *field) bool {
	if c := strings.Compare(a.name, b.name); c != 0 {
		return c < 0
	}
	if len(a.index) != len(b.index) {
		return len(a.index) < len(b.index)
	}
	if a.tag != b.tag {
		return a.tag
	}
	for i := 0; i < len(a.index); i++ {
		if a.index[i] != b.index[i] {
			return a.index[i] < b.index[i]
		}
	}
	return false
}

// indexLess orders fields by index sequence.
func indexLess(a, b *field) bool {
	for i := 0; i < len(a.index) && i < len(b.index); i++ {
		if a.index[i] != b.index[i] {
			return a.index[i] < b.index[i]
		}
	}
	return len(a.index) < len(b.index)
}

func sortFields(fs []field, byIndex bool) {
	for i := 1; i < len(fs); i++ {
		for j := i; j > 0; j-- {
			var less bool
			if byIndex {
				less = indexLess(&fs[j], &fs[j-1])
			} else {
				less = fieldLess(&fs[j], &fs[j-1])
			}
			if !less {
				break
			}
			fs[j], fs[j-1] = fs[j-1], fs[j]
		}
	}
}

func copyIndex(index []int, i int) []int {
	r := make([]int, len(index)+1)
	copy(r, index)
	r[len(index)] = i
	return r
}

// typeFields returns a list of fields that JSON should recognize for the
// given type. The algorithm is breadth-first search over the set of
// structs to include - the top struct and then any reachable anonymous
// structs.
func typeFields(t reflect.Type) []field {
	// Anonymous fields to explore at the current level and the next.
	var current []field
	next := []field{{typ: t}}

	// Count of queued names for current level and the next.
	count := map[string]int{}
	nextCount := map[string]int{}

	// Types already visited at an earlier level.
	visited := map[string]bool{}

	// Fields found.
	var fields []field

	for len(next) > 0 {
		current = next
		next = nil
		count = nextCount
		nextCount = map[string]int{}

		for k := 0; k < len(current); k++ {
			ftyp := current[k].typ
			fkey := ftyp.String()
			if visited[fkey] {
				continue
			}
			visited[fkey] = true

			// Scan f.typ for fields to include.
			for i := 0; i < ftyp.NumField(); i++ {
				sf := ftyp.Field(i)
				if sf.Anonymous {
					t := sf.Type
					if t.Kind() == reflect.Pointer {
						t = t.Elem()
					}
					if !sf.IsExported() && t.Kind() != reflect.Struct {
						// Ignore embedded fields of unexported non-struct types.
						continue
					}
					// Do not ignore embedded fields of unexported struct types
					// since they may have exported fields.
				} else if !sf.IsExported() {
					// Ignore unexported non-embedded fields.
					continue
				}
				tag := sf.Tag.Get("json")
				if tag == "-" {
					continue
				}
				name, opts := parseTag(tag)
				if !isValidTag(name) {
					name = ""
				}

				ft := sf.Type
				if ft.Name() == "" && ft.Kind() == reflect.Pointer {
					// Follow pointer.
					ft = ft.Elem()
				}

				// Only strings, floats, integers, and booleans can be quoted.
				quoted := false
				if opts.Contains("string") {
					switch ft.Kind() {
					case reflect.Bool,
						reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
						reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
						reflect.Float32, reflect.Float64,
						reflect.String:
						quoted = true
					}
				}

				// Record found field and index sequence.
				if name != "" || !sf.Anonymous || ft.Kind() != reflect.Struct {
					tagged := name != ""
					if name == "" {
						name = sf.Name
					}
					esc := string(appendString(nil, name, true)) + ":"
					raw := string(appendString(nil, name, false)) + ":"
					f := field{
						tag:       tagged,
						index:     copyIndex(current[k].index, i),
						typ:       ft,
						omitEmpty: opts.Contains("omitempty"),
						omitZero:  opts.Contains("omitzero"),
						quoted:    quoted,
						nameEsc:   esc,
						nameRaw:   raw,
					}
					f.name = name
					if count[fkey] > 1 {
						// If there were multiple instances, add a second,
						// so that the annihilation code will see a duplicate.
						// It only cares about the distinction between 1 and 2,
						// so don't bother generating any more copies.
						//gbc:clone
						fields = append(fields, f)
					}
					fields = append(fields, f)
					continue
				}

				// Record new anonymous struct to explore in next round.
				nextCount[ft.String()]++
				if nextCount[ft.String()] == 1 {
					next = append(next, field{name: ft.Name(), index: copyIndex(current[k].index, i), typ: ft})
				}
			}
		}
	}

	sortFields(fields, false)

	// Delete all fields that are hidden by the Go rules for embedded fields,
	// except that fields with JSON tags are promoted.
	var out []field
	for i := 0; i < len(fields); {
		advance := 1
		for i+advance < len(fields) && fields[i+advance].name == fields[i].name {
			advance++
		}
		if advance == 1 {
			// Only one field with this name
			//gbc:take
			out = append(out, fields[i])
		} else if len(fields[i].index) != len(fields[i+1].index) || fields[i].tag != fields[i+1].tag {
			// The fields are sorted in increasing index-length order, then
			// by presence of tag: the first is dominant unless two at its
			// level are both tagged or both untagged.
			//gbc:take
			out = append(out, fields[i])
		}
		i += advance
	}

	sortFields(out, true)
	return out
}
