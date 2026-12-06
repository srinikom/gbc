// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xml

// XML encoding, adapted from Go's encoding/xml (marshal.go) over GBC's
// read-only reflect: the printer appends to a byte slice, and the
// Marshaler and MarshalerAttr interfaces (which need the public Encoder)
// are not consulted; encoding.TextMarshaler is.

import (
	"bytes"
	"reflect"
	"strconv"
	"strings"
)

const (
	// Header is a generic XML header suitable for use with the output of [Marshal].
	// This is not automatically added to any output of this package,
	// it is provided as a convenience.
	Header = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"
)

// Marshal returns the XML encoding of v: see Go's encoding/xml for the
// rules (struct tags with attr, chardata, cdata, innerxml, comment, any,
// omitempty and a>b parent chains; XMLName; slices as repeated elements).
func Marshal(v any) ([]byte, error) {
	var p printer
	if err := p.marshalValue(reflect.ValueOf(v), fieldRef{}); err != nil {
		return nil, err
	}
	return p.b, nil
}

// MarshalIndent works like [Marshal], but each XML element begins on a new
// indented line that starts with prefix and is followed by one or more
// copies of indent according to the nesting depth.
func MarshalIndent(v any, prefix, indent string) ([]byte, error) {
	var p printer
	p.prefix = prefix
	p.indent = indent
	if err := p.marshalValue(reflect.ValueOf(v), fieldRef{}); err != nil {
		return nil, err
	}
	return p.b, nil
}

// textMarshaler is encoding.TextMarshaler.
type textMarshaler interface {
	MarshalText() ([]byte, error)
}

// A fieldRef is what marshalValue needs of a field's fieldInfo (Go's
// *fieldInfo, nil for none).
type fieldRef struct {
	ok    bool
	name  string
	xmlns string
	omit  bool
}

func refOf(f *fieldInfo) fieldRef {
	return fieldRef{true, f.name, f.xmlns, f.flags&fOmitEmpty != 0}
}

type printer struct {
	b          []byte
	seq        int
	indent     string
	prefix     string
	depth      int
	indentedIn bool
	putNewline bool
	attrNS     map[string]string // map prefix -> name space
	attrPrefix map[string]string // map name space -> prefix
	prefixes   []string
	tags       []Name
}

// createAttrPrefix finds the name space prefix attribute to use for the given name space,
// defining a new prefix if necessary. It returns the prefix.
func (p *printer) createAttrPrefix(url string) string {
	if prefix := p.attrPrefix[url]; prefix != "" {
		return prefix
	}

	// The "http://www.w3.org/XML/1998/namespace" name space is predefined as "xml"
	// and must be referred to that way.
	// (The "http://www.w3.org/2000/xmlns/" name space is also predefined as "xmlns",
	// but users should not be trying to use that one directly - that's our job.)
	if url == xmlURL {
		return xmlPrefix
	}

	// Need to define a new name space.
	if p.attrPrefix == nil {
		p.attrPrefix = make(map[string]string)
		p.attrNS = make(map[string]string)
	}

	// Pick a name. We try to use the final element of the path
	// but fall back to _.
	prefix := strings.TrimRight(url, "/")
	if i := strings.LastIndex(prefix, "/"); i >= 0 {
		prefix = prefix[i+1:]
	}
	if prefix == "" || !isName([]byte(prefix)) || strings.Contains(prefix, ":") {
		prefix = "_"
	}
	// xmlanything is reserved and any variant of it regardless of
	// case should be matched, so:
	//    (('X'|'x') ('M'|'m') ('L'|'l'))
	// See Section 2.3 of https://www.w3.org/TR/REC-xml/
	if len(prefix) >= 3 && strings.EqualFold(prefix[:3], "xml") {
		prefix = "_" + prefix
	}
	if p.attrNS[prefix] != "" {
		// Name is taken. Find a better one.
		for p.seq++; ; p.seq++ {
			if id := prefix + "_" + strconv.Itoa(p.seq); p.attrNS[id] == "" {
				prefix = id
				break
			}
		}
	}

	p.attrPrefix[url] = prefix
	p.attrNS[prefix] = url

	p.b = append(p.b, `xmlns:`...)
	p.b = append(p.b, prefix...)
	p.b = append(p.b, `="`...)
	//gbc:take
	p.b = escapeText(p.b, []byte(url), true)
	p.b = append(p.b, `" `...)

	p.prefixes = append(p.prefixes, prefix)

	return prefix
}

// deleteAttrPrefix removes an attribute name space prefix.
func (p *printer) deleteAttrPrefix(prefix string) {
	delete(p.attrPrefix, p.attrNS[prefix])
	delete(p.attrNS, prefix)
}

func (p *printer) markPrefix() {
	p.prefixes = append(p.prefixes, "")
}

func (p *printer) popPrefix() {
	for len(p.prefixes) > 0 {
		prefix := p.prefixes[len(p.prefixes)-1]
		p.prefixes = p.prefixes[:len(p.prefixes)-1]
		if prefix == "" {
			break
		}
		p.deleteAttrPrefix(prefix)
	}
}

// fieldValue returns the field of v at index, following embedded
// struct pointers; false when one of them is nil (Go's finfo.value with
// dontInitNilPointers).
func fieldValue(v reflect.Value, index []int) (reflect.Value, bool) {
	for i, x := range index {
		if i > 0 {
			if v.Kind() == reflect.Pointer && v.Type().Elem().Kind() == reflect.Struct {
				if v.IsNil() {
					return v, false
				}
				v = v.Elem()
			}
		}
		v = v.Field(x)
	}
	return v, true
}

// marshalValue writes one or more XML elements representing val.
func (p *printer) marshalValue(val reflect.Value, finfo fieldRef) error {
	if !val.IsValid() {
		return nil
	}
	if finfo.omit && isEmptyValue(val) {
		return nil
	}

	// Drill into interfaces and pointers.
	// This can turn into an infinite loop given a cyclic chain,
	// but it matches the Go 1 behavior.
	for val.Kind() == reflect.Interface || val.Kind() == reflect.Pointer {
		if val.IsNil() {
			return nil
		}
		val = val.Elem()
	}

	kind := val.Kind()
	typ := val.Type()

	// Check for text marshaler.
	if val.CanInterface() {
		switch m := val.Interface().(type) {
		case textMarshaler:
			start := defaultStart(typ, finfo)
			text, err := m.MarshalText()
			if err != nil {
				return err
			}
			return p.writeText(&start, text)
		}
	}

	// Slices and arrays iterate over the elements. They do not have an enclosing tag.
	if (kind == reflect.Slice || kind == reflect.Array) && typ.Elem().Kind() != reflect.Uint8 {
		for i, n := 0, val.Len(); i < n; i++ {
			if err := p.marshalValue(val.Index(i), finfo); err != nil {
				return err
			}
		}
		return nil
	}

	tinfo, err := getTypeInfo(typ)
	if err != nil {
		return err
	}

	// Create start element.
	// Precedence for the XML element name is:
	// 0. startTemplate
	// 1. XMLName field in underlying struct;
	// 2. field name/tag in the struct field; and
	// 3. type name
	var start StartElement

	if tinfo.hasXMLName {
		xmlname := &tinfo.xmlname
		if xmlname.name != "" {
			start.Name.Space, start.Name.Local = xmlname.xmlns, xmlname.name
		} else if fv, ok := fieldValue(val, xmlname.idx); ok && isNameType(fv.Type()) {
			if local := fv.Field(1).String(); local != "" {
				start.Name.Space, start.Name.Local = fv.Field(0).String(), local
			}
		}
	}
	if start.Name.Local == "" && finfo.ok {
		start.Name.Space, start.Name.Local = finfo.xmlns, finfo.name
	}
	if start.Name.Local == "" {
		name := typ.Name()
		if i := strings.IndexByte(name, '['); i >= 0 {
			// Truncate generic instantiation name. See issue 48318.
			name = name[:i]
		}
		if name == "" {
			return &UnsupportedTypeError{typ}
		}
		start.Name.Local = name
	}

	// Attributes
	for i := 0; i < len(tinfo.fields); i++ {
		finfo := &tinfo.fields[i]
		if finfo.flags&fAttr == 0 {
			continue
		}
		fv, ok := fieldValue(val, finfo.idx)
		if !ok {
			continue
		}

		if finfo.flags&fOmitEmpty != 0 && isEmptyValue(fv) {
			continue
		}

		if fv.Kind() == reflect.Interface && fv.IsNil() {
			continue
		}

		name := Name{Space: finfo.xmlns, Local: finfo.name}
		if err := p.marshalAttr(&start, name, fv); err != nil {
			return err
		}
	}

	// If an empty name was found, namespace is overridden with an empty space
	if tinfo.hasXMLName && start.Name.Space == "" &&
		tinfo.xmlname.xmlns == "" && tinfo.xmlname.name == "" &&
		len(p.tags) != 0 && p.tags[len(p.tags)-1].Space != "" {
		start.Attr = append(start.Attr, Attr{Name{"", xmlnsPrefix}, ""})
	}
	if err := p.writeStart(&start); err != nil {
		return err
	}

	if val.Kind() == reflect.Struct {
		err = p.marshalStruct(&tinfo, val)
	} else {
		s, b, isBytes, err1 := marshalSimple(typ, val)
		if err1 != nil {
			err = err1
		} else if isBytes {
			//gbc:take
			p.b = escapeText(p.b, b, true)
		} else {
			p.EscapeString(s)
		}
	}
	if err != nil {
		return err
	}

	return p.writeEnd(start.Name.Space, start.Name.Local)
}

// marshalAttr marshals an attribute with the given name and value, adding to start.Attr.
func (p *printer) marshalAttr(start *StartElement, name Name, val reflect.Value) error {
	if val.CanInterface() {
		switch m := val.Interface().(type) {
		case textMarshaler:
			text, err := m.MarshalText()
			if err != nil {
				return err
			}
			start.Attr = append(start.Attr, Attr{name, string(text)})
			return nil
		}
	}

	// Dereference or skip nil pointer, interface values.
	switch val.Kind() {
	case reflect.Pointer, reflect.Interface:
		if val.IsNil() {
			return nil
		}
		val = val.Elem()
	}

	// Walk slices.
	if val.Kind() == reflect.Slice && val.Type().Elem().Kind() != reflect.Uint8 {
		n := val.Len()
		for i := 0; i < n; i++ {
			if err := p.marshalAttr(start, name, val.Index(i)); err != nil {
				return err
			}
		}
		return nil
	}

	if isAttrType(val.Type()) {
		an := val.Field(0)
		start.Attr = append(start.Attr, Attr{Name{an.Field(0).String(), an.Field(1).String()}, val.Field(1).String()})
		return nil
	}

	s, b, isBytes, err := marshalSimple(val.Type(), val)
	if err != nil {
		return err
	}
	if isBytes {
		s = string(b)
	}
	start.Attr = append(start.Attr, Attr{name, s})
	return nil
}

// defaultStart returns the default start element to use,
// given the reflect type, field info, and start template.
func defaultStart(typ reflect.Type, finfo fieldRef) StartElement {
	var start StartElement
	// Precedence for the XML element name is as above,
	// except that we do not look inside structs for the first field.
	if finfo.ok && finfo.name != "" {
		start.Name.Local = finfo.name
		start.Name.Space = finfo.xmlns
	} else if typ.Name() != "" {
		start.Name.Local = typ.Name()
	} else {
		// Must be a pointer to a named type,
		// since it has the Marshaler methods.
		start.Name.Local = typ.Elem().Name()
	}
	return start
}

// writeText writes the element start holding text (Go's
// marshalTextInterface after calling MarshalText).
func (p *printer) writeText(start *StartElement, text []byte) error {
	if err := p.writeStart(start); err != nil {
		return err
	}
	//gbc:take
	p.b = escapeText(p.b, text, true)
	return p.writeEnd(start.Name.Space, start.Name.Local)
}

// writeStart writes the given start element.
func (p *printer) writeStart(start *StartElement) error {
	if start.Name.Local == "" {
		return &decodeErr{"xml: start tag with no name"}
	}

	//gbc:clone
	name := start.Name
	p.tags = append(p.tags, name)
	p.markPrefix()

	p.writeIndent(1)
	p.b = append(p.b, '<')
	p.b = append(p.b, start.Name.Local...)

	if start.Name.Space != "" {
		p.b = append(p.b, ` xmlns="`...)
		p.EscapeString(start.Name.Space)
		p.b = append(p.b, '"')
	}

	// Attributes
	for _, attr := range start.Attr {
		name := attr.Name
		if name.Local == "" {
			continue
		}
		p.b = append(p.b, ' ')
		if name.Space != "" {
			pre := p.createAttrPrefix(name.Space)
			p.b = append(p.b, pre...)
			p.b = append(p.b, ':')
		}
		p.b = append(p.b, name.Local...)
		p.b = append(p.b, `="`...)
		p.EscapeString(attr.Value)
		p.b = append(p.b, '"')
	}
	p.b = append(p.b, '>')
	return nil
}

func (p *printer) writeEnd(space, local string) error {
	if local == "" {
		return &decodeErr{"xml: end tag with no name"}
	}
	if len(p.tags) == 0 || p.tags[len(p.tags)-1].Local == "" {
		return &decodeErr{"xml: end tag </" + local + "> without start tag"}
	}
	if top := &p.tags[len(p.tags)-1]; top.Local != local || top.Space != space {
		if top.Local != local {
			return &decodeErr{"xml: end tag </" + local + "> does not match start tag <" + top.Local + ">"}
		}
		return &decodeErr{"xml: end tag </" + local + "> in namespace " + space + " does not match start tag <" + top.Local + "> in namespace " + top.Space}
	}
	p.tags = p.tags[:len(p.tags)-1]

	p.writeIndent(-1)
	p.b = append(p.b, '<')
	p.b = append(p.b, '/')
	p.b = append(p.b, local...)
	p.b = append(p.b, '>')
	p.popPrefix()
	return nil
}

// EscapeString appends the escaped s.
func (p *printer) EscapeString(s string) {
	//gbc:take
	p.b = escapeText(p.b, []byte(s), true)
}

// valueBytes returns the bytes of the []byte or [N]byte v.
func valueBytes(v reflect.Value) []byte {
	n := v.Len()
	b := make([]byte, n)
	for i := 0; i < n; i++ {
		b[i] = byte(v.Index(i).Uint())
	}
	return b
}

// marshalSimple returns the text of a value of a basic kind, or its
// bytes (isBytes) for a byte slice or array.
func marshalSimple(typ reflect.Type, val reflect.Value) (string, []byte, bool, error) {
	switch val.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(val.Int(), 10), nil, false, nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return strconv.FormatUint(val.Uint(), 10), nil, false, nil
	case reflect.Float32, reflect.Float64:
		return strconv.FormatFloat(val.Float(), 'g', -1, floatBits(val.Kind())), nil, false, nil
	case reflect.String:
		return val.String(), nil, false, nil
	case reflect.Bool:
		return strconv.FormatBool(val.Bool()), nil, false, nil
	case reflect.Array:
		if typ.Elem().Kind() != reflect.Uint8 {
			break
		}
		return "", valueBytes(val), true, nil
	case reflect.Slice:
		if typ.Elem().Kind() != reflect.Uint8 {
			break
		}
		return "", valueBytes(val), true, nil
	}
	return "", nil, false, &UnsupportedTypeError{typ}
}

// indirect drills into interfaces and pointers, returning the pointed-at value.
// If it encounters a nil interface or pointer, indirect returns that nil value.
// This can turn into an infinite loop given a cyclic chain,
// but it matches the Go 1 behavior.
func indirect(vf reflect.Value) reflect.Value {
	for vf.Kind() == reflect.Interface || vf.Kind() == reflect.Pointer {
		if vf.IsNil() {
			return vf
		}
		vf = vf.Elem()
	}
	return vf
}

// emitText appends data as character data (escaped) or as a CDATA
// section.
func (p *printer) emitText(data []byte, cdata bool) {
	if cdata {
		p.emitCDATA(data)
		return
	}
	//gbc:take
	p.b = escapeText(p.b, data, true)
}

// emitCDATA writes to w the CDATA-wrapped plain text data s.
// It escapes CDATA directives nested in s.
func (p *printer) emitCDATA(s []byte) {
	if len(s) == 0 {
		return
	}
	p.b = append(p.b, "<![CDATA["...)
	for {
		i := bytes.Index(s, []byte("]]>"))
		if i < 0 {
			break
		}
		// Found a nested CDATA directive end.
		p.b = append(p.b, s[:i]...)
		p.b = append(p.b, "]]]]><![CDATA[>"...)
		s = s[i+3:]
	}
	p.b = append(p.b, s...)
	p.b = append(p.b, "]]>"...)
}

func (p *printer) marshalStruct(tinfo *typeInfo, val reflect.Value) error {
	// The open parent elements (Go's parentStack) are the first n parents
	// of the field last.
	last, n := -1, 0
	for i := 0; i < len(tinfo.fields); i++ {
		finfo := &tinfo.fields[i]
		if finfo.flags&fAttr != 0 {
			continue
		}
		vf, ok := fieldValue(val, finfo.idx)
		if !ok {
			// The field is behind an anonymous struct field that's
			// nil. Skip it.
			continue
		}

		switch finfo.flags & fMode {
		case fCDATA, fCharData:
			cdata := finfo.flags&fMode == fCDATA
			split, err := p.trim(tinfo, last, n, finfo.parents)
			n = split
			if err != nil {
				return err
			}
			if vf.CanInterface() {
				switch m := vf.Interface().(type) {
				case textMarshaler:
					data, err := m.MarshalText()
					if err != nil {
						return err
					}
					p.emitText(data, cdata)
					continue
				}
			}

			vf = indirect(vf)
			switch vf.Kind() {
			case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
				p.emitText([]byte(strconv.FormatInt(vf.Int(), 10)), cdata)
			case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
				p.emitText([]byte(strconv.FormatUint(vf.Uint(), 10)), cdata)
			case reflect.Float32, reflect.Float64:
				p.emitText([]byte(strconv.FormatFloat(vf.Float(), 'g', -1, floatBits(vf.Kind()))), cdata)
			case reflect.Bool:
				p.emitText([]byte(strconv.FormatBool(vf.Bool())), cdata)
			case reflect.String:
				p.emitText([]byte(vf.String()), cdata)
			case reflect.Slice:
				if isByteSlice(vf.Type()) {
					p.emitText(valueBytes(vf), cdata)
				}
			}
			continue

		case fComment:
			split, err := p.trim(tinfo, last, n, finfo.parents)
			n = split
			if err != nil {
				return err
			}
			vf = indirect(vf)
			k := vf.Kind()
			if !(k == reflect.String || k == reflect.Slice && vf.Type().Elem().Kind() == reflect.Uint8) {
				return &decodeErr{"xml: bad type for comment field of " + val.Type().String()}
			}
			if vf.Len() == 0 {
				continue
			}
			p.writeIndent(0)
			p.b = append(p.b, "<!--"...)
			var b []byte
			if k == reflect.String {
				b = []byte(vf.String())
			} else {
				b = valueBytes(vf)
			}
			dashDash := bytes.Contains(b, []byte("--"))
			dashLast := b[len(b)-1] == '-'
			if !dashDash {
				p.b = append(p.b, b...)
			}
			if dashDash {
				return &decodeErr{`xml: comments must not contain "--"`}
			}
			if dashLast {
				// "--->" is invalid grammar. Make it "- -->"
				p.b = append(p.b, ' ')
			}
			p.b = append(p.b, "-->"...)
			continue

		case fInnerXML:
			vf = indirect(vf)
			if vf.Kind() == reflect.String && vf.Type().PkgPath() == "" {
				p.b = append(p.b, vf.String()...)
				continue
			}
			if isByteSlice(vf.Type()) {
				p.b = append(p.b, valueBytes(vf)...)
				continue
			}

		case fElement, fElement | fAny:
			split, err := p.trim(tinfo, last, n, finfo.parents)
			n = split
			if err != nil {
				return err
			}
			if len(finfo.parents) > n {
				if vf.Kind() != reflect.Pointer && vf.Kind() != reflect.Interface || !vf.IsNil() {
					for j := n; j < len(finfo.parents); j++ {
						p.writeParent(finfo.parents[j])
					}
					last, n = i, len(finfo.parents)
				}
			}
		}
		if err := p.marshalValue(vf, refOf(finfo)); err != nil {
			return err
		}
	}
	var none []string
	_, err := p.trim(tinfo, last, n, none)
	return err
}

// isByteSlice reports whether t is the unnamed []byte (Go's
// TypeAssert[[]byte]).
func isByteSlice(t reflect.Type) bool {
	return t.Kind() == reflect.Slice && t.Name() == "" && t.Elem().Kind() == reflect.Uint8 && t.Elem().PkgPath() == ""
}

// writeIndent writes the indentation for the next element.
func (p *printer) writeIndent(depthDelta int) {
	if len(p.prefix) == 0 && len(p.indent) == 0 {
		return
	}
	if depthDelta < 0 {
		p.depth--
		if p.indentedIn {
			p.indentedIn = false
			return
		}
		p.indentedIn = false
	}
	if p.putNewline {
		p.b = append(p.b, '\n')
	} else {
		p.putNewline = true
	}
	if len(p.prefix) > 0 {
		p.b = append(p.b, p.prefix...)
	}
	if len(p.indent) > 0 {
		for i := 0; i < p.depth; i++ {
			p.b = append(p.b, p.indent...)
		}
	}
	if depthDelta > 0 {
		p.depth++
		p.indentedIn = true
	}
}

// trim closes the open parent elements (the first n parents of field
// last) that are not a prefix of parents, and returns how many stay
// open (Go's parentStack.trim).
func (p *printer) trim(tinfo *typeInfo, last, n int, parents []string) (int, error) {
	if last < 0 {
		return 0, nil
	}
	split := 0
	for ; split < len(parents) && split < n; split++ {
		if parents[split] != tinfo.fields[last].parents[split] {
			break
		}
	}
	for i := n - 1; i >= split; i-- {
		if err := p.writeEnd("", tinfo.fields[last].parents[i]); err != nil {
			return i + 1, err
		}
	}
	return split, nil
}

// writeParent writes the start tag of a parent element (Go's
// parentStack.push).
func (p *printer) writeParent(local string) {
	//gbc:clone
	l := local
	p.tags = append(p.tags, Name{Local: l})
	p.markPrefix()
	p.writeIndent(1)
	p.b = append(p.b, '<')
	p.b = append(p.b, local...)
	p.b = append(p.b, '>')
}

// UnsupportedTypeError is returned when [Marshal] encounters a type
// that cannot be converted into XML.
type UnsupportedTypeError struct {
	Type reflect.Type
}

func (e *UnsupportedTypeError) Error() string {
	return "xml: unsupported type: " + e.Type.String()
}

func isEmptyValue(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return v.Len() == 0
	case reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64,
		reflect.Interface, reflect.Pointer:
		return v.IsZero()
	}
	return false
}

// floatBits is the size in bits of a float kind (Go's
// reflect.Type.Bits, which GBC's reflect does not have).
func floatBits(k reflect.Kind) int {
	if k == reflect.Float32 {
		return 32
	}
	return 64
}
