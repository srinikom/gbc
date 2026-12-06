//go:build gbc

package xml

// XML decoding into a borrowed target (docs/design/0038-type-descriptors.md,
// amendment A3), adapted from Go's read.go: the target v is a mut[any]
// the caller lent; every place reached from it (a field, a slice
// element, a box's pointee) reborrows it through xml's own write path
// (runtime/gbc_std.h), and nothing is kept after a call. Values are only
// created when their zero value is all zero bytes, and nothing is
// written through or replaces a reference.

import "reflect"

// The write path (runtime/gbc_std.h, "encoding/xml's write path").
func wHolds(v mut[any]) bool
func wKind(v mut[any]) int
func wSize(v mut[any]) int
func wTypeStr(v mut[any]) string
func wFlags(v mut[any]) int
func wElemFlags(v mut[any]) int
func wElemKind(v mut[any]) int
func wIsNil(v mut[any]) bool
func wField[a lifetime](v mut[any, a], i int) mut[any, a]
func wIndex[a lifetime](v mut[any, a], i int) mut[any, a]
func wElem[a lifetime](v mut[any, a]) mut[any, a]
func wLen(v mut[any]) int
func wSetLen(v mut[any], n int)
func wSetInt(v mut[any], n int64)
func wSetUint(v mut[any], n uint64)
func wSetFloat(v mut[any], f float64)
func wSetBool(v mut[any], b bool)
func wSetString(v mut[any], s string)
func wSetBytes(v mut[any], b []byte)

// Kinds (reflect.Kind) and type flags (GBC_RT_*).
const (
	kBool      = 1
	kInt       = 2
	kInt64     = 6
	kUint      = 7
	kUint8     = 8
	kUintptr   = 12
	kFloat32   = 13
	kFloat64   = 14
	kInterface = 20
	kPointer   = 22
	kSlice     = 23
	kString    = 24
	kStruct    = 25

	rtZero = 1 // the zero value is all zero bytes: GBC can create one
	rtRef  = 8 // a reference: never written through or replaced
)

func isInt(k int) bool  { return k >= kInt && k <= kInt64 }
func isUint(k int) bool { return k >= kUint && k <= kUintptr }

// textUnmarshaler is encoding.TextUnmarshaler.
type textUnmarshaler interface {
	UnmarshalText(mut, text view[byte]) error
}

// Unmarshal parses the XML-encoded data and stores the result in the
// value v borrows (Go input: xml.Unmarshal(data, &x) lends x mutably).
// See Go's encoding/xml for the rules.
func Unmarshal(data view[byte], v mut[any]) error {
	var d decoder
	d.init(data)
	for {
		t, err := d.next()
		if err != nil {
			return err
		}
		if t.kind == tokStart {
			if !wHolds(v) {
				// a nil interface variable lent mutably borrows no value
				// (Go skips the element)
				return d.skip()
			}
			return d.unmarshal(v, &t, 0)
		}
	}
}

// boxErr reports why GBC cannot follow the box v to store a value.
func boxErr(v mut[any]) error {
	ts := wTypeStr(v)
	if wFlags(v)&rtRef != 0 {
		return refErr(&ts)
	}
	if wIsNil(v) && wElemFlags(v)&rtZero == 0 {
		return createErr(&ts)
	}
	return nil
}

// prepare creates the nil embedded boxes on the way to the field at
// index of the struct v (Go's finfo.value with initNilPointers).
func prepare(v mut[any], index view[int]) error {
	if len(index) == 0 {
		return nil
	}
	if wKind(v) == kPointer {
		if err := boxErr(v); err != nil {
			return err
		}
		return prepare(wElem(v), index)
	}
	return prepare(wField(v, index[0]), index[1:])
}

// reach returns the field at index of the struct v (prepared).
func reach[a lifetime](v mut[any, a], index view[int]) mut[any, a] {
	if len(index) == 0 {
		return v
	}
	if wKind(v) == kPointer {
		return reach(wElem(v), index)
	}
	return reach(wField(v, index[0]), index[1:])
}

// setName stores n into the xml.Name v.
func setName(v mut[any], n ref[Name]) {
	wSetString(wField(v, 0), clone(n.Space))
	wSetString(wField(v, 1), clone(n.Local))
}

// unmarshalField decodes the element start into the field at index of
// the struct v.
func (d mut[decoder]) unmarshalField(v mut[any], index view[int], start ref[token], depth int) error {
	if err := prepare(v, index); err != nil {
		return err
	}
	return d.unmarshal(reach(v, index), start, depth)
}

// unmarshal decodes a single XML element (start consumed) into v.
func (d mut[decoder]) unmarshal(v mut[any], start ref[token], depth int) error {
	if depth >= maxUnmarshalDepth {
		return &decodeErr{"exceeded max depth"}
	}
	if wKind(v) == kPointer {
		if err := boxErr(v); err != nil {
			return err
		}
		return d.unmarshal(wElem(v), start, depth)
	}
	switch u := v.(type) {
	case textUnmarshaler:
		data, err := d.charData()
		if err != nil {
			return err
		}
		return u.UnmarshalText(data[:])
	}

	self := false   // the element's text is stored into v
	isName := false // v is an xml.Name: only the element name is stored
	k := wKind(v)
	switch {
	case k == kInterface:
		return d.skip()
	case k == kSlice && wElemKind(v) != kUint8:
		if wElemFlags(v)&rtZero == 0 {
			ts := wTypeStr(v)
			return createErr(&ts)
		}
		// Slice of element values.
		// Grow slice.
		n := wLen(v)
		wSetLen(v, n+1)
		// Recur to read element into slice.
		if err := d.unmarshal(wIndex(v, n), start, depth+1); err != nil {
			wSetLen(v, n)
			return err
		}
		return nil
	case k == kSlice || k == kBool || isInt(k) || isUint(k) || k == kFloat32 || k == kFloat64 || k == kString:
		self = true
	case k == kStruct:
		if t := reflect.TypeOf(v); isNameType(&t) {
			setName(v, &start.name)
			isName = true
		}
	default:
		return &decodeErr{"unknown type " + wTypeStr(v)}
	}
	if self || isName {
		var data []byte
		for {
			t, err := d.next()
			if err != nil {
				return err
			}
			if t.kind == tokEnd {
				break
			}
			switch t.kind {
			case tokStart:
				if err := d.skip(); err != nil {
					return err
				}
			case tokCharData:
				data = append(data, t.data...)
			}
		}
		if isName {
			return nil
		}
		return copyValue(v, data[:])
	}
	return d.unmarshalStruct(v, start, depth)
}

// unmarshalStruct decodes the element start into the struct v.
func (d mut[decoder]) unmarshalStruct(v mut[any], start ref[token], depth int) error {
	tinfo, err := getTypeInfo(reflect.TypeOf(v))
	if err != nil {
		return err
	}

	// Validate and assign element name.
	if tinfo.hasXMLName {
		if tinfo.xmlname.name != "" && tinfo.xmlname.name != start.name.Local {
			return UnmarshalError("expected element type <" + tinfo.xmlname.name + "> but have <" + start.name.Local + ">")
		}
		if tinfo.xmlname.xmlns != "" && tinfo.xmlname.xmlns != start.name.Space {
			e := "expected element <" + tinfo.xmlname.name + "> in name space " + tinfo.xmlname.xmlns + " but have "
			if start.name.Space == "" {
				e += "no name space"
			} else {
				e += start.name.Space
			}
			return UnmarshalError(e)
		}
		if err := prepare(v, tinfo.xmlname.idx[:]); err != nil {
			return err
		}
		fv := reach(v, tinfo.xmlname.idx[:])
		if t := reflect.TypeOf(fv); wKind(fv) == kStruct && isNameType(&t) {
			setName(fv, &start.name)
		}
	}

	// Assign attributes.
	for ai := 0; ai < len(start.attr); ai++ {
		handled := false
		anyAttr := -1
		for i := 0; i < len(tinfo.fields); i++ {
			switch tinfo.fields[i].flags & fMode {
			case fAttr:
				if attrMatches(&tinfo.fields[i], &start.attr[ai]) {
					if err := prepare(v, tinfo.fields[i].idx[:]); err != nil {
						return err
					}
					if err := unmarshalAttr(reach(v, tinfo.fields[i].idx[:]), &start.attr[ai]); err != nil {
						return err
					}
					handled = true
				}
			case fAny | fAttr:
				if anyAttr == -1 {
					anyAttr = i
				}
			}
		}
		if !handled && anyAttr >= 0 {
			if err := prepare(v, tinfo.fields[anyAttr].idx[:]); err != nil {
				return err
			}
			if err := unmarshalAttr(reach(v, tinfo.fields[anyAttr].idx[:]), &start.attr[ai]); err != nil {
				return err
			}
		}
	}

	// Determine whether we need to save character data or comments.
	saveData := firstField(&tinfo, fCDATA, fCharData)
	saveComment := firstField(&tinfo, fComment, fComment)
	saveAny := firstField(&tinfo, fAny, fAny|fElement)
	saveXML := firstField(&tinfo, fInnerXML, fInnerXML)
	xmlStart := d.off

	// Find end element.
	// Process sub-elements along the way.
	var data []byte
	var comment []byte
	var xmlData []byte
	var noParents []string
	for {
		savedOffset := d.off
		t, err := d.next()
		if err != nil {
			return err
		}
		if t.kind == tokEnd {
			if saveXML >= 0 {
				xmlData = append([]byte(nil), d.data[xmlStart:savedOffset]...)
			}
			break
		}
		switch t.kind {
		case tokStart:
			consumed, err := d.unmarshalPath(&tinfo, v, noParents[:], &t, depth)
			if err != nil {
				return err
			}
			if !consumed && saveAny >= 0 {
				consumed = true
				if err := d.unmarshalField(v, tinfo.fields[saveAny].idx[:], &t, depth+1); err != nil {
					return err
				}
			}
			if !consumed {
				if err := d.skip(); err != nil {
					return err
				}
			}
		case tokCharData:
			if saveData >= 0 {
				data = append(data, t.data...)
			}
		case tokComment:
			if saveComment >= 0 {
				comment = append(comment, t.data...)
			}
		}
	}

	if saveData >= 0 {
		if err := prepare(v, tinfo.fields[saveData].idx[:]); err != nil {
			return err
		}
		if err := storeText(reach(v, tinfo.fields[saveData].idx[:]), data[:]); err != nil {
			return err
		}
	}
	if saveComment >= 0 {
		if err := prepare(v, tinfo.fields[saveComment].idx[:]); err != nil {
			return err
		}
		storeRaw(reach(v, tinfo.fields[saveComment].idx[:]), comment)
	}
	if saveXML >= 0 {
		if err := prepare(v, tinfo.fields[saveXML].idx[:]); err != nil {
			return err
		}
		storeRaw(reach(v, tinfo.fields[saveXML].idx[:]), xmlData)
	}
	return nil
}

// storeRaw stores a comment or inner XML into a string or []byte field.
func storeRaw(v mut[any], b []byte) {
	switch k := wKind(v); {
	case k == kString:
		wSetString(v, string(b))
	case k == kSlice && wElemKind(v) == kUint8:
		wSetBytes(v, b)
	}
}

// storeText stores character data into v (Go: a TextUnmarshaler, else
// copyValue).
func storeText(v mut[any], data view[byte]) error {
	switch u := v.(type) {
	case textUnmarshaler:
		return u.UnmarshalText(data)
	}
	return copyValue(v, data)
}

// unmarshalPath walks down an XML structure looking for wanted
// paths, and calls unmarshal on them.
// The consumed result tells whether XML elements have been consumed
// from the Decoder until start's matching end element, or if it's
// still untouched because start is uninteresting for sv's fields.
func (d mut[decoder]) unmarshalPath(tinfo ref[typeInfo], v mut[any], parents view[string], start ref[token], depth int) (bool, error) {
	i, longer := pathMatch(tinfo, parents, &start.name)
	if i >= 0 {
		return true, d.unmarshalField(v, tinfo.fields[i].idx[:], start, depth+1)
	}
	if longer == nil {
		// We have no business with this element.
		return false, nil
	}
	// The element is not a perfect match for any field, but one
	// or more fields have the path to this element as a parent
	// prefix. Recurse and attempt to match these.
	for {
		t, err := d.next()
		if err != nil {
			return true, err
		}
		switch t.kind {
		case tokStart:
			consumed2, err := d.unmarshalPath(tinfo, v, longer[:], &t, depth)
			if err != nil {
				return true, err
			}
			if !consumed2 {
				if err := d.skip(); err != nil {
					return true, err
				}
			}
		case tokEnd:
			return true, nil
		}
	}
}

// unmarshalAttr stores the attribute a into v.
func unmarshalAttr(v mut[any], a ref[Attr]) error {
	if wKind(v) == kPointer {
		if err := boxErr(v); err != nil {
			return err
		}
		return unmarshalAttr(wElem(v), a)
	}
	switch u := v.(type) {
	case textUnmarshaler:
		b := []byte(a.Value)
		return u.UnmarshalText(b[:])
	}

	if wKind(v) == kSlice && wElemKind(v) != kUint8 {
		// Slice of element values.
		// Grow slice.
		if wElemFlags(v)&rtZero == 0 {
			ts := wTypeStr(v)
			return createErr(&ts)
		}
		n := wLen(v)
		wSetLen(v, n+1)
		// Recur to read element into slice.
		if err := unmarshalAttr(wIndex(v, n), a); err != nil {
			wSetLen(v, n)
			return err
		}
		return nil
	}

	if t := reflect.TypeOf(v); wKind(v) == kStruct && isAttrType(&t) {
		setName(wField(v, 0), &a.Name)
		wSetString(wField(v, 1), clone(a.Value))
		return nil
	}

	b := []byte(a.Value)
	return copyValue(v, b[:])
}

// copyValue stores the text src into dst, a box (followed, created if
// nil), a basic value, a string or a []byte.
func copyValue(dst mut[any], src view[byte]) error {
	if wKind(dst) == kPointer {
		if err := boxErr(dst); err != nil {
			return err
		}
		ts := wTypeStr(dst)
		return copyElem(wElem(dst), src, ts)
	}
	ts := wTypeStr(dst)
	return copyElem(dst, src, ts)
}

// copyElem is copyValue after following a box; ts is the type named in
// an error.
func copyElem(dst mut[any], src view[byte], ts string) error {
	k := wKind(dst)
	switch {
	case isInt(k):
		if len(src) == 0 {
			wSetInt(dst, 0)
			return nil
		}
		itmp, err := parseInt(src, wSize(dst)*8)
		if err != nil {
			return err
		}
		wSetInt(dst, itmp)
	case isUint(k):
		if len(src) == 0 {
			wSetUint(dst, 0)
			return nil
		}
		utmp, err := parseUint(src, wSize(dst)*8)
		if err != nil {
			return err
		}
		wSetUint(dst, utmp)
	case k == kFloat32 || k == kFloat64:
		if len(src) == 0 {
			wSetFloat(dst, 0)
			return nil
		}
		ftmp, err := parseFloat(src, wSize(dst)*8)
		if err != nil {
			return err
		}
		wSetFloat(dst, ftmp)
	case k == kBool:
		if len(src) == 0 {
			wSetBool(dst, false)
			return nil
		}
		value, err := parseBool(src)
		if err != nil {
			return err
		}
		wSetBool(dst, value)
	case k == kString:
		wSetString(dst, string(src))
	case k == kSlice && wElemKind(dst) == kUint8:
		// non-nil to flag presence (Go)
		wSetBytes(dst, append([]byte{}, src...))
	default:
		return &decodeErr{"cannot unmarshal into " + ts}
	}
	return nil
}
