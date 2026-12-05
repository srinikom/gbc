// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xml

// The XML fields of a struct type, adapted from Go's encoding/xml
// (typeinfo.go): computed per call instead of cached (GBC's reflect.Type
// has no ==, so it cannot key a map).

import (
	"reflect"
	"strconv"
	"strings"
)

// typeInfo holds details for the xml representation of a type.
type typeInfo struct {
	hasXMLName bool
	xmlname    fieldInfo
	fields     []fieldInfo
}

// fieldInfo holds details for the xml representation of a single field.
type fieldInfo struct {
	idx     []int
	name    string
	xmlns   string
	flags   fieldFlags
	parents []string
}

type fieldFlags int

const (
	fElement fieldFlags = 1 << iota
	fAttr
	fCDATA
	fCharData
	fInnerXML
	fComment
	fAny

	fOmitEmpty

	fMode = fElement | fAttr | fCDATA | fCharData | fInnerXML | fComment | fAny

	xmlName = "XMLName"
)

// isNameType reports whether t is xml.Name.
func isNameType(t reflect.Type) bool {
	return t.Name() == "Name" && t.PkgPath() == "encoding/xml"
}

// isAttrType reports whether t is xml.Attr.
func isAttrType(t reflect.Type) bool {
	return t.Name() == "Attr" && t.PkgPath() == "encoding/xml"
}

// getTypeInfo returns the typeInfo structure with details necessary
// for marshaling and unmarshaling typ.
func getTypeInfo(typ reflect.Type) (typeInfo, error) {
	var tinfo typeInfo
	if typ.Kind() == reflect.Struct && !isNameType(typ) {
		n := typ.NumField()
		for i := 0; i < n; i++ {
			f := typ.Field(i)
			if (!f.IsExported() && !f.Anonymous) || f.Tag.Get("xml") == "-" {
				continue // Private field
			}

			// For embedded structs, embed its fields.
			if f.Anonymous {
				t := f.Type
				if t.Kind() == reflect.Pointer {
					t = t.Elem()
				}
				if t.Kind() == reflect.Struct {
					inner, err := getTypeInfo(t)
					if err != nil {
						return tinfo, err
					}
					if !tinfo.hasXMLName && inner.hasXMLName {
						idx := append([]int{i}, inner.xmlname.idx...)
						tinfo.hasXMLName = true
						tinfo.xmlname = inner.xmlname
						tinfo.xmlname.idx = idx
					}
					for j := 0; j < len(inner.fields); j++ {
						//gbc:take
						finfo := inner.fields[j]
						finfo.idx = append([]int{i}, finfo.idx...)
						if err := addFieldInfo(typ, &tinfo, finfo); err != nil {
							return tinfo, err
						}
					}
					continue
				}
			}

			finfo, err := structFieldInfo(typ, &f)
			if err != nil {
				return tinfo, err
			}

			if f.Name == xmlName {
				tinfo.hasXMLName = true
				tinfo.xmlname = finfo
				continue
			}

			// Add the field if it doesn't conflict with other fields.
			if err := addFieldInfo(typ, &tinfo, finfo); err != nil {
				return tinfo, err
			}
		}
	}
	return tinfo, nil
}

// structFieldInfo builds and returns a fieldInfo for f.
func structFieldInfo(typ reflect.Type, f *reflect.StructField) (fieldInfo, error) {
	var finfo fieldInfo
	finfo.idx = append([]int(nil), f.Index...)

	// Split the tag from the xml namespace if necessary.
	tag := f.Tag.Get("xml")
	if ns, t, ok := strings.Cut(tag, " "); ok {
		finfo.xmlns, tag = ns, t
	}

	// Parse flags.
	tokens := strings.Split(tag, ",")
	if len(tokens) == 1 {
		finfo.flags = fElement
	} else {
		tag = tokens[0]
		for _, flag := range tokens[1:] {
			switch flag {
			case "attr":
				finfo.flags |= fAttr
			case "cdata":
				finfo.flags |= fCDATA
			case "chardata":
				finfo.flags |= fCharData
			case "innerxml":
				finfo.flags |= fInnerXML
			case "comment":
				finfo.flags |= fComment
			case "any":
				finfo.flags |= fAny
			case "omitempty":
				finfo.flags |= fOmitEmpty
			}
		}

		// Validate the flags used.
		valid := true
		switch mode := finfo.flags & fMode; mode {
		case 0:
			finfo.flags |= fElement
		case fAttr, fCDATA, fCharData, fInnerXML, fComment, fAny, fAny | fAttr:
			if f.Name == xmlName || tag != "" && mode != fAttr {
				valid = false
			}
		default:
			// This will also catch multiple modes in a single field.
			valid = false
		}
		if finfo.flags&fMode == fAny {
			finfo.flags |= fElement
		}
		if finfo.flags&fOmitEmpty != 0 && finfo.flags&(fElement|fAttr) == 0 {
			valid = false
		}
		if !valid {
			return finfo, &decodeErr{"xml: invalid tag in field " + f.Name + " of type " + typ.String() + ": " + quote(f.Tag.Get("xml"))}
		}
	}

	// Use of xmlns without a name is not allowed.
	if finfo.xmlns != "" && tag == "" {
		return finfo, &decodeErr{"xml: namespace without name in field " + f.Name + " of type " + typ.String() + ": " + quote(f.Tag.Get("xml"))}
	}

	if f.Name == xmlName {
		// The XMLName field records the XML element name. Don't
		// process it as usual because its name should default to
		// empty rather than to the field name.
		finfo.name = tag
		return finfo, nil
	}

	if tag == "" {
		// If the name part of the tag is completely empty, get
		// default from XMLName of underlying struct if feasible,
		// or field name otherwise.
		if xmlname, ok := lookupXMLName(f.Type); ok {
			finfo.xmlns, finfo.name = xmlname.xmlns, xmlname.name
		} else {
			finfo.name = f.Name
		}
		return finfo, nil
	}

	// Prepare field name and parents.
	parents := strings.Split(tag, ">")
	if parents[0] == "" {
		parents[0] = f.Name
	}
	if parents[len(parents)-1] == "" {
		return finfo, &decodeErr{"xml: trailing '>' in field " + f.Name + " of type " + typ.String()}
	}
	finfo.name = parents[len(parents)-1]
	if len(parents) > 1 {
		if (finfo.flags & fElement) == 0 {
			return finfo, &decodeErr{"xml: " + tag + " chain not valid with " + strings.Join(tokens[1:], ",") + " flag"}
		}
		finfo.parents = cloneStrings(parents[:len(parents)-1])
	}

	// If the field type has an XMLName field, the names must match
	// also if present.
	if finfo.flags&fElement != 0 {
		if xmlname, ok := lookupXMLName(f.Type); ok && xmlname.name != finfo.name {
			return finfo, &decodeErr{"xml: name " + quote(finfo.name) + " in tag of " + typ.String() + "." + f.Name + " conflicts with name " + quote(xmlname.name) + " in " + f.Type.String() + ".XMLName"}
		}
	}
	return finfo, nil
}

// quote is fmt's %q of s.
func quote(s string) string { return strconv.Quote(s) }

// lookupXMLName returns the fieldInfo for typ's XMLName field
// in case it exists and has a valid xml field tag, otherwise
// it returns false.
func lookupXMLName(typ reflect.Type) (fieldInfo, bool) {
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if typ.Kind() != reflect.Struct {
		return fieldInfo{}, false
	}
	for i, n := 0, typ.NumField(); i < n; i++ {
		f := typ.Field(i)
		if f.Name != xmlName {
			continue
		}
		finfo, err := structFieldInfo(typ, &f)
		if err == nil && finfo.name != "" {
			return finfo, true
		}
		// Also consider errors as a non-existent field tag
		// and let getTypeInfo itself report the error.
		break
	}
	return fieldInfo{}, false
}

// addFieldInfo adds finfo to tinfo.fields if there are no
// conflicts, or if conflicts arise from previous fields that were
// obtained from deeper embedded structures than finfo. In the latter
// case, the conflicting entries are dropped.
// A conflict occurs when the path (parent + name) to a field is
// itself a prefix of another path, or when two paths match exactly.
// It is okay for field paths to share a common, shorter prefix.
func addFieldInfo(typ reflect.Type, tinfo *typeInfo, newf fieldInfo) error {
	var conflicts []int
	// First, figure all conflicts. Most working code will have none.
	for i := 0; i < len(tinfo.fields); i++ {
		if fieldConflicts(&tinfo.fields[i], &newf) {
			conflicts = append(conflicts, i)
		}
	}
	// Without conflicts, add the new field and return.
	if conflicts == nil {
		tinfo.fields = append(tinfo.fields, newf)
		return nil
	}

	// If any conflict is shallower, ignore the new field.
	// This matches the Go field resolution on embedding.
	for _, i := range conflicts {
		if len(tinfo.fields[i].idx) < len(newf.idx) {
			return nil
		}
	}

	// Otherwise, if any of them is at the same depth level, it's an error.
	for _, i := range conflicts {
		oldf := &tinfo.fields[i]
		if len(oldf.idx) == len(newf.idx) {
			f1 := fieldByIndex(typ, oldf.idx)
			f2 := fieldByIndex(typ, newf.idx)
			return &TagPathError{typ, f1.Name, f1.Tag.Get("xml"), f2.Name, f2.Tag.Get("xml")}
		}
	}

	// Otherwise, the new field is shallower, and thus takes precedence,
	// so drop the conflicting fields from tinfo and append the new one.
	var kept []fieldInfo
	for i := 0; i < len(tinfo.fields); i++ {
		drop := false
		for _, c := range conflicts {
			if c == i {
				drop = true
			}
		}
		if !drop {
			//gbc:take
			kept = append(kept, tinfo.fields[i])
		}
	}
	kept = append(kept, newf)
	tinfo.fields = kept
	return nil
}

// fieldConflicts reports whether the paths of oldf and newf conflict.
func fieldConflicts(oldf, newf *fieldInfo) bool {
	if oldf.flags&fMode != newf.flags&fMode {
		return false
	}
	if oldf.xmlns != "" && newf.xmlns != "" && oldf.xmlns != newf.xmlns {
		return false
	}
	minl := min(len(newf.parents), len(oldf.parents))
	for p := 0; p < minl; p++ {
		if oldf.parents[p] != newf.parents[p] {
			return false
		}
	}
	if len(oldf.parents) > len(newf.parents) {
		return oldf.parents[len(newf.parents)] == newf.name
	} else if len(oldf.parents) < len(newf.parents) {
		return newf.parents[len(oldf.parents)] == oldf.name
	}
	return newf.name == oldf.name && newf.xmlns == oldf.xmlns
}

// fieldByIndex is reflect.Type.FieldByIndex.
func fieldByIndex(t reflect.Type, index []int) reflect.StructField {
	f := t.Field(index[0])
	for _, i := range index[1:] {
		ft := f.Type
		if ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		f = ft.Field(i)
	}
	return f
}

// A TagPathError represents an error in the unmarshaling process
// caused by the use of field tags with conflicting paths.
type TagPathError struct {
	Struct       reflect.Type
	Field1, Tag1 string
	Field2, Tag2 string
}

func (e *TagPathError) Error() string {
	return e.Struct.String() + " field " + quote(e.Field1) + " with tag " + quote(e.Tag1) + " conflicts with field " + quote(e.Field2) + " with tag " + quote(e.Tag2)
}
