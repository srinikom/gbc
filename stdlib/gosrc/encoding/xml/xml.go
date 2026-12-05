// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package xml implements a simple XML 1.0 parser that understands XML
// name spaces, adapted from Go's encoding/xml over GBC's read-only
// reflect (docs/design/0038-type-descriptors.md, decision 5): Marshal,
// MarshalIndent and Unmarshal with struct tags. The tokenizer reads a
// byte slice in memory (Unmarshal's input) in strict mode; the public
// Decoder, Encoder and the Marshaler interfaces are not provided.
package xml

import (
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// A SyntaxError represents a syntax error in the XML input stream.
type SyntaxError struct {
	Msg  string
	Line int
}

func (e *SyntaxError) Error() string {
	return "XML syntax error on line " + strconv.Itoa(e.Line) + ": " + e.Msg
}

// A Name represents an XML name (Local) annotated
// with a name space identifier (Space).
type Name struct {
	Space, Local string
}

// An Attr represents an attribute in an XML element (Name=Value).
type Attr struct {
	Name  Name
	Value string
}

// A StartElement represents an XML start element.
type StartElement struct {
	Name Name
	Attr []Attr
}

// End returns the corresponding XML end element.
func (e StartElement) End() EndElement {
	return EndElement{e.Name}
}

// An EndElement represents an XML end element.
type EndElement struct {
	Name Name
}

// A CharData represents XML character data (raw text),
// in which XML escape sequences have been replaced by
// the characters they represent.
type CharData []byte

// A Comment represents an XML comment of the form <!--comment-->.
// The bytes do not include the <!-- and --> comment markers.
type Comment []byte

// A ProcInst represents an XML processing instruction of the form <?target inst?>
type ProcInst struct {
	Target string
	Inst   []byte
}

// A Directive represents an XML directive of the form <!text>.
// The bytes do not include the <! and > markers.
type Directive []byte

// Token kinds of the tokenizer (Go's Token types).
const (
	tokStart = iota + 1
	tokEnd
	tokCharData
	tokComment
	tokProcInst
	tokDirective
)

// A token is one token of the input: a start element (name, attr), an
// end element (name), or character data, a comment, a processing
// instruction (name.Local is the target) or a directive (data).
type token struct {
	kind int
	name Name
	attr []Attr
	data []byte
}

// A stackEntry is an open element (start) or a saved name space binding.
type stackEntry struct {
	start bool
	name  Name
	ok    bool
}

// A decoder reads tokens from data (Go's Decoder with Strict set).
type decoder struct {
	data      []byte
	off       int
	eof       bool  // the input is exhausted
	err       error // a syntax error (Go's d.err other than io.EOF)
	line      int
	needClose bool
	toClose   Name
	stk       []stackEntry
	ns        map[string]string
	buf       []byte
}

func (d *decoder) init(data []byte) {
	d.data = append([]byte(nil), data...)
	d.line = 1
	d.ns = make(map[string]string)
}

const (
	xmlURL      = "http://www.w3.org/XML/1998/namespace"
	xmlnsPrefix = "xmlns"
	xmlPrefix   = "xml"
)

// next returns the next token, with name spaces translated and end
// elements matched against their start elements (Go's Token).
func (d *decoder) next() (token, error) {
	t, ok := d.rawToken()
	if !ok {
		if d.err == nil {
			// the end of the input
			if d.open() {
				return t, d.syntaxError("unexpected EOF")
			}
			return t, io.EOF
		}
		//gbc:take
		err := d.err
		return t, err
	}
	switch t.kind {
	case tokStart:
		for i := 0; i < len(t.attr); i++ {
			if t.attr[i].Name.Space == xmlnsPrefix {
				d.bind(t.attr[i].Name.Local, t.attr[i].Value)
			}
			if t.attr[i].Name.Space == "" && t.attr[i].Name.Local == xmlnsPrefix {
				d.bind("", t.attr[i].Value)
			}
		}
		//gbc:clone
		name := t.name
		d.stk = append(d.stk, stackEntry{true, name, false})
		d.translate(&t.name, true)
		for i := 0; i < len(t.attr); i++ {
			d.translate(&t.attr[i].Name, false)
		}
	case tokEnd:
		if !d.popElement(&t.name) {
			//gbc:take
			err := d.err
			return t, err
		}
	}
	return t, nil
}

// bind binds the name space prefix to url, saving the old binding.
func (d *decoder) bind(prefix, url string) {
	v, ok := d.ns[prefix]
	//gbc:clone
	p := prefix
	d.stk = append(d.stk, stackEntry{false, Name{v, p}, ok})
	//gbc:clone
	k := prefix
	//gbc:clone
	u := url
	d.ns[k] = u
}

// open reports whether an element is open.
func (d *decoder) open() bool {
	for i := len(d.stk) - 1; i >= 0; i-- {
		if d.stk[i].start {
			return true
		}
	}
	return false
}

func (d *decoder) translate(n *Name, isElementName bool) {
	switch {
	case n.Space == xmlnsPrefix:
		return
	case n.Space == "" && !isElementName:
		return
	case n.Space == xmlPrefix:
		n.Space = xmlURL
	case n.Space == "" && n.Local == xmlnsPrefix:
		return
	}
	v, ok := d.ns[n.Space]
	if ok {
		n.Space = v
	}
}

func (d *decoder) syntaxError(msg string) error {
	return &SyntaxError{Msg: msg, Line: d.line}
}

// popElement checks the end element name against the open element and
// restores the name space bindings it made.
func (d *decoder) popElement(name *Name) bool {
	n := len(d.stk)
	if n == 0 || !d.stk[n-1].start {
		d.err = d.syntaxError("unexpected end element </" + name.Local + ">")
		return false
	}
	s := d.stk[n-1]
	d.stk = d.stk[:n-1]
	switch {
	case s.name.Local != name.Local:
		d.err = d.syntaxError("element <" + s.name.Local + "> closed by </" + name.Local + ">")
		return false
	case s.name.Space != name.Space:
		ns := name.Space
		if name.Space == "" {
			ns = `""`
		}
		d.err = d.syntaxError("element <" + s.name.Local + "> in space " + s.name.Space +
			" closed by </" + name.Local + "> in space " + ns)
		return false
	}
	d.translate(name, true)
	for len(d.stk) > 0 && !d.stk[len(d.stk)-1].start {
		e := d.stk[len(d.stk)-1]
		d.stk = d.stk[:len(d.stk)-1]
		if e.ok {
			d.ns[e.name.Local] = e.name.Space
		} else {
			delete(d.ns, e.name.Local)
		}
	}
	return true
}

// skip reads tokens until the end element matching the start element
// already consumed.
func (d *decoder) skip() error {
	depth := 0
	for {
		t, err := d.next()
		if err != nil {
			return err
		}
		switch t.kind {
		case tokStart:
			depth++
		case tokEnd:
			if depth == 0 {
				return nil
			}
			depth--
		}
	}
}

func (d *decoder) rawToken() (token, bool) {
	var t token
	if d.err != nil {
		return t, false
	}
	if d.needClose {
		d.needClose = false
		t.kind = tokEnd
		t.name = d.toClose
		return t, true
	}
	b, ok := d.getc()
	if !ok {
		return t, false
	}

	if b != '<' {
		// Text section.
		d.ungetc()
		data := d.text(-1, false)
		if data == nil {
			return t, false
		}
		t.kind = tokCharData
		t.data = data
		return t, true
	}

	if b, ok = d.mustgetc(); !ok {
		return t, false
	}
	switch b {
	case '/':
		// </: End element
		name, ok := d.nsname()
		if !ok {
			if d.err == nil {
				d.err = d.syntaxError("expected element name after </")
			}
			return t, false
		}
		d.space()
		if b, ok = d.mustgetc(); !ok {
			return t, false
		}
		if b != '>' {
			d.err = d.syntaxError("invalid characters between </" + name.Local + " and >")
			return t, false
		}
		t.kind = tokEnd
		t.name = name
		return t, true

	case '?':
		// <?: Processing instruction.
		target, ok := d.name()
		if !ok {
			if d.err == nil {
				d.err = d.syntaxError("expected target name after <?")
			}
			return t, false
		}
		d.space()
		d.buf = d.buf[:0]
		var b0 byte
		for {
			if b, ok = d.mustgetc(); !ok {
				return t, false
			}
			d.buf = append(d.buf, b)
			if b0 == '?' && b == '>' {
				break
			}
			b0 = b
		}
		data := append([]byte(nil), d.buf[:len(d.buf)-2]...) // chop ?>

		if target == "xml" {
			content := string(data)
			ver := procInst("version", content)
			if ver != "" && ver != "1.0" {
				d.err = &decodeErr{"xml: unsupported version " + strconv.Quote(ver) + "; only version 1.0 is supported"}
				return t, false
			}
			enc := procInst("encoding", content)
			if enc != "" && enc != "utf-8" && enc != "UTF-8" && !strings.EqualFold(enc, "utf-8") {
				d.err = &decodeErr{"xml: encoding " + strconv.Quote(enc) + " declared but Decoder.CharsetReader is nil"}
				return t, false
			}
		}
		t.kind = tokProcInst
		t.name.Local = target
		t.data = data
		return t, true

	case '!':
		// <!: Maybe comment, maybe CDATA.
		if b, ok = d.mustgetc(); !ok {
			return t, false
		}
		switch b {
		case '-': // <!-
			// Probably a comment.
			if b, ok = d.mustgetc(); !ok {
				return t, false
			}
			if b != '-' {
				d.err = d.syntaxError("invalid sequence <!- not part of <!--")
				return t, false
			}
			// Look for terminator.
			d.buf = d.buf[:0]
			var b0, b1 byte
			for {
				if b, ok = d.mustgetc(); !ok {
					return t, false
				}
				d.buf = append(d.buf, b)
				if b0 == '-' && b1 == '-' {
					if b != '>' {
						d.err = d.syntaxError(
							`invalid sequence "--" not allowed in comments`)
						return t, false
					}
					break
				}
				b0, b1 = b1, b
			}
			t.kind = tokComment
			t.data = append([]byte(nil), d.buf[:len(d.buf)-3]...) // chop -->
			return t, true

		case '[': // <![
			// Probably a CDATA section.
			for i := 0; i < 6; i++ {
				if b, ok = d.mustgetc(); !ok {
					return t, false
				}
				if b != "CDATA["[i] {
					d.err = d.syntaxError("invalid <![ sequence")
					return t, false
				}
			}
			// Have <![CDATA[.  Read text until ]]>.
			data := d.text(-1, true)
			if data == nil {
				return t, false
			}
			t.kind = tokCharData
			t.data = data
			return t, true
		}

		// Probably a directive: <!DOCTYPE ...>, <!ENTITY ...>, etc.
		// We don't care, but accumulate for caller. Quoted angle
		// brackets do not count for nesting.
		d.buf = d.buf[:0]
		d.buf = append(d.buf, b)
		inquote := uint8(0)
		depth := 0
		for {
			if b, ok = d.mustgetc(); !ok {
				return t, false
			}
			if inquote == 0 && b == '>' && depth == 0 {
				break
			}
			if !d.directiveByte(b, &inquote, &depth) {
				return t, false
			}
		}
		t.kind = tokDirective
		t.data = append([]byte(nil), d.buf...)
		return t, true
	}

	// Must be an open element like <a href="foo">
	d.ungetc()

	name, ok := d.nsname()
	if !ok {
		if d.err == nil {
			d.err = d.syntaxError("expected element name after <")
		}
		return t, false
	}

	var attr []Attr
	empty := false
	for {
		d.space()
		if b, ok = d.mustgetc(); !ok {
			return t, false
		}
		if b == '/' {
			empty = true
			if b, ok = d.mustgetc(); !ok {
				return t, false
			}
			if b != '>' {
				d.err = d.syntaxError("expected /> in element")
				return t, false
			}
			break
		}
		if b == '>' {
			break
		}
		d.ungetc()

		var a Attr
		an, ok := d.nsname()
		if !ok {
			if d.err == nil {
				d.err = d.syntaxError("expected attribute name in element")
			}
			return t, false
		}
		a.Name = an
		d.space()
		if b, ok = d.mustgetc(); !ok {
			return t, false
		}
		if b != '=' {
			d.err = d.syntaxError("attribute name without = in element")
			return t, false
		}
		d.space()
		data := d.attrval()
		if data == nil {
			return t, false
		}
		a.Value = string(data)
		attr = append(attr, a)
	}
	if empty {
		d.needClose = true
		d.toClose = name
	}
	t.kind = tokStart
	t.name = name
	t.attr = attr
	return t, true
}

// directiveByte accumulates the directive byte b (Go's HandleB): quotes,
// nesting depth, and comments inside the directive (dropped, replaced by
// a space). It returns false on an error (d.err).
func (d *decoder) directiveByte(b byte, inquote *uint8, depth *int) bool {
	for again := true; again; {
		again = false
		d.buf = append(d.buf, b)
		switch {
		case b == *inquote:
			*inquote = 0
		case *inquote != 0:
			// in quotes, no special action
		case b == '\'' || b == '"':
			*inquote = b
		case b == '>' && *inquote == 0:
			*depth = *depth - 1
		case b == '<' && *inquote == 0:
			// Look for <!-- to begin comment.
			s := "!--"
			for i := 0; i < len(s); i++ {
				c, ok := d.mustgetc()
				if !ok {
					return false
				}
				if c != s[i] {
					for j := 0; j < i; j++ {
						d.buf = append(d.buf, s[j])
					}
					*depth = *depth + 1
					b = c
					again = true
					break
				}
			}
			if again {
				continue
			}
			// Remove < that was written above.
			d.buf = d.buf[:len(d.buf)-1]
			// Look for terminator.
			var b0, b1 byte
			for {
				c, ok := d.mustgetc()
				if !ok {
					return false
				}
				if b0 == '-' && b1 == '-' && c == '>' {
					break
				}
				b0, b1 = b1, c
			}
			// Replace the comment with a space in the returned Directive
			// body, so that markup parts that were separated by the comment
			// (like a "<" and a "!") don't get joined when re-encoding the
			// Directive, taking new semantic meaning.
			d.buf = append(d.buf, ' ')
		}
	}
	return true
}

func (d *decoder) attrval() []byte {
	b, ok := d.mustgetc()
	if !ok {
		return nil
	}
	// Handle quoted attribute values
	if b == '"' || b == '\'' {
		return d.text(int(b), false)
	}
	d.err = d.syntaxError("unquoted or missing attribute value in element")
	return nil
}

// Skip spaces if any
func (d *decoder) space() {
	for {
		b, ok := d.getc()
		if !ok {
			return
		}
		switch b {
		case ' ', '\r', '\n', '\t':
		default:
			d.ungetc()
			return
		}
	}
}

// Read a single byte.
// If there is no byte to read, return ok==false
// and leave the error in d.err.
// Maintain line number.
func (d *decoder) getc() (byte, bool) {
	if d.err != nil || d.eof {
		return 0, false
	}
	if d.off >= len(d.data) {
		d.eof = true
		return 0, false
	}
	b := d.data[d.off]
	d.off++
	if b == '\n' {
		d.line++
	}
	return b, true
}

// Must read a single byte.
// If there is no byte to read,
// set d.err to SyntaxError("unexpected EOF")
// and return ok==false
func (d *decoder) mustgetc() (byte, bool) {
	b, ok := d.getc()
	if !ok {
		if d.err == nil {
			d.err = d.syntaxError("unexpected EOF")
		}
	}
	return b, ok
}

// Unread the last byte read.
func (d *decoder) ungetc() {
	d.off--
	if d.data[d.off] == '\n' {
		d.line--
	}
}

var entity = map[string]rune{
	"lt":   '<',
	"gt":   '>',
	"amp":  '&',
	"apos": '\'',
	"quot": '"',
}

// Read plain text section (XML calls it character data).
// If quote >= 0, we are in a quoted string and need to find the matching quote.
// If cdata == true, we are in a <![CDATA[ section and need to find ]]>.
// On failure return nil and leave the error in d.err.
func (d *decoder) text(quote int, cdata bool) []byte {
	var b0, b1 byte
	trunc := 0
	d.buf = d.buf[:0]
	for {
		b, ok := d.getc()
		if !ok {
			if cdata {
				if d.err == nil {
					d.err = d.syntaxError("unexpected EOF in CDATA section")
				}
				return nil
			}
			break
		}

		// <![CDATA[ section ends with ]]>.
		// It is an error for ]]> to appear in ordinary text,
		// but it is allowed in quoted strings.
		if quote < 0 && b0 == ']' && b1 == ']' && b == '>' {
			if cdata {
				trunc = 2
				break
			}
			d.err = d.syntaxError("unescaped ]]> not in CDATA section")
			return nil
		}

		// Stop reading text if we see a <.
		if b == '<' && !cdata {
			if quote >= 0 {
				d.err = d.syntaxError("unescaped < inside quoted string")
				return nil
			}
			d.ungetc()
			break
		}
		if quote >= 0 && b == byte(quote) {
			break
		}
		if b == '&' && !cdata {
			if !d.entity() {
				return nil
			}
			b0, b1 = 0, 0
			continue
		}

		// We must rewrite unescaped \r and \r\n into \n.
		if b == '\r' {
			d.buf = append(d.buf, '\n')
		} else if b1 == '\r' && b == '\n' {
			// Skip \r\n--we already wrote \n.
		} else {
			d.buf = append(d.buf, b)
		}

		b0, b1 = b1, b
	}
	data := append([]byte{}, d.buf[:len(d.buf)-trunc]...)

	// Inspect each rune for being a disallowed character.
	for i := 0; i < len(data); {
		r, size := utf8.DecodeRune(data[i:])
		if r == utf8.RuneError && size == 1 {
			d.err = d.syntaxError("invalid UTF-8")
			return nil
		}
		i += size
		if !isInCharacterRange(r) {
			d.err = d.syntaxError("illegal character code " + unicodeCode(r))
			return nil
		}
	}

	return data
}

// entity reads the character entity after & into d.buf (Go's text,
// strict mode); false on an error (d.err).
func (d *decoder) entity() bool {
	// Read escaped character expression up to semicolon.
	// XML in all its glory allows a document to define and use
	// its own character names with <!ENTITY ...> directives.
	// Parsers are required to recognize lt, gt, amp, apos, and quot
	// even if they have not been declared.
	before := len(d.buf)
	d.buf = append(d.buf, '&')
	text := ""
	haveText := false
	b, ok := d.mustgetc()
	if !ok {
		return false
	}
	if b == '#' {
		d.buf = append(d.buf, b)
		if b, ok = d.mustgetc(); !ok {
			return false
		}
		base := 10
		if b == 'x' {
			base = 16
			d.buf = append(d.buf, b)
			if b, ok = d.mustgetc(); !ok {
				return false
			}
		}
		start := len(d.buf)
		for '0' <= b && b <= '9' ||
			base == 16 && 'a' <= b && b <= 'f' ||
			base == 16 && 'A' <= b && b <= 'F' {
			d.buf = append(d.buf, b)
			if b, ok = d.mustgetc(); !ok {
				return false
			}
		}
		if b != ';' {
			d.ungetc()
		} else {
			s := string(d.buf[start:])
			d.buf = append(d.buf, ';')
			n, err := strconv.ParseUint(s, base, 64)
			if err == nil && n <= 0x10FFFF {
				text = string(rune(n))
				haveText = true
			}
		}
	} else {
		d.ungetc()
		if !d.readName() {
			if d.err != nil {
				return false
			}
		}
		if b, ok = d.mustgetc(); !ok {
			return false
		}
		if b != ';' {
			d.ungetc()
		} else {
			name := append([]byte(nil), d.buf[before+1:]...)
			d.buf = append(d.buf, ';')
			if isName(name) {
				s := string(name)
				if r, ok := entity[s]; ok {
					text = string(r)
					haveText = true
				}
			}
		}
	}

	if haveText {
		d.buf = d.buf[:before]
		d.buf = append(d.buf, text...)
		return true
	}
	ent := string(d.buf[before:])
	if ent[len(ent)-1] != ';' {
		ent += " (no semicolon)"
	}
	d.err = d.syntaxError("invalid character entity " + ent)
	return false
}

// unicodeCode formats r as fmt's %U does.
func unicodeCode(r rune) string {
	s := strings.ToUpper(strconv.FormatInt(int64(r), 16))
	for len(s) < 4 {
		s = "0" + s
	}
	return "U+" + s
}

// Decide whether the given rune is in the XML Character Range, per
// the Char production of https://www.xml.com/axml/testaxml.htm,
// Section 2.2 Characters.
func isInCharacterRange(r rune) (inrange bool) {
	return r == 0x09 ||
		r == 0x0A ||
		r == 0x0D ||
		r >= 0x20 && r <= 0xD7FF ||
		r >= 0xE000 && r <= 0xFFFD ||
		r >= 0x10000 && r <= 0x10FFFF
}

// Get name space name: name with a : stuck in the middle.
// The part before the : is the name space identifier.
func (d *decoder) nsname() (Name, bool) {
	var name Name
	s, ok := d.name()
	if !ok {
		return name, false
	}
	if strings.Count(s, ":") > 1 {
		return name, false
	} else if space, local, ok := strings.Cut(s, ":"); !ok || space == "" || local == "" {
		name.Local = s
	} else {
		name.Space = space
		name.Local = local
	}
	return name, true
}

// Get name: /first(first|second)*/
// Do not set d.err if the name is missing (unless unexpected EOF is received):
// let the caller provide better context.
func (d *decoder) name() (string, bool) {
	d.buf = d.buf[:0]
	if !d.readName() {
		return "", false
	}

	// Now we check the characters.
	b := append([]byte(nil), d.buf...)
	if !isName(b) {
		d.err = d.syntaxError("invalid XML name: " + string(b))
		return "", false
	}
	return string(b), true
}

// Read a name and append its bytes to d.buf.
// The name is delimited by any single-byte character not valid in names.
// All multi-byte characters are accepted; the caller must check their validity.
func (d *decoder) readName() bool {
	b, ok := d.mustgetc()
	if !ok {
		return false
	}
	if b < utf8.RuneSelf && !isNameByte(b) {
		d.ungetc()
		return false
	}
	d.buf = append(d.buf, b)

	for {
		if b, ok = d.mustgetc(); !ok {
			return false
		}
		if b < utf8.RuneSelf && !isNameByte(b) {
			d.ungetc()
			break
		}
		d.buf = append(d.buf, b)
	}
	return true
}

// procInst parses the `param="..."` or `param='...'`
// value out of the provided string, returning "" if not found.
func procInst(param, s string) string {
	// TODO: this parsing is somewhat lame and not exact.
	// It works for all actual cases, though.
	param = param + "="
	lenp := len(param)
	i := 0
	var sep byte
	for i < len(s) {
		sub := s[i:]
		k := strings.Index(sub, param)
		if k < 0 || lenp+k >= len(sub) {
			return ""
		}
		i += lenp + k + 1
		if c := sub[lenp+k]; c == '\'' || c == '"' {
			sep = c
			break
		}
	}
	if sep == 0 {
		return ""
	}
	j := strings.IndexByte(s[i:], sep)
	if j < 0 {
		return ""
	}
	return s[i : i+j]
}

// A decodeErr is an error with a fixed message (Go's fmt.Errorf and
// errors.New results).
type decodeErr struct {
	msg string
}

func (e *decodeErr) Error() string { return e.msg }

// escapeText appends the escaped XML equivalent of the plain text data
// s to b (Go's escapeText into a writer).
func escapeText(b []byte, s []byte, escapeNewline bool) []byte {
	last := 0
	for i := 0; i < len(s); {
		r, width := utf8.DecodeRune(s[i:])
		i += width
		esc := ""
		switch r {
		case '"':
			esc = "&#34;"
		case '\'':
			esc = "&#39;"
		case '&':
			esc = "&amp;"
		case '<':
			esc = "&lt;"
		case '>':
			esc = "&gt;"
		case '\t':
			esc = "&#x9;"
		case '\n':
			if !escapeNewline {
				continue
			}
			esc = "&#xA;"
		case '\r':
			esc = "&#xD;"
		default:
			if !isInCharacterRange(r) || (r == 0xFFFD && width == 1) {
				esc = "�"
				break
			}
			continue
		}
		b = append(b, s[last:i-width]...)
		b = append(b, esc...)
		last = i
	}
	b = append(b, s[last:]...)
	return b
}

// EscapeText writes to w the properly escaped XML equivalent
// of the plain text data s.
func EscapeText(w io.Writer, s []byte) error {
	b := escapeText(nil, s, true)
	_, err := w.Write(b)
	return err
}

// Escape is like [EscapeText] but omits the error return value.
// It is provided for backwards compatibility with Go 1.0.
// Code targeting Go 1.1 or later should use [EscapeText].
func Escape(w io.Writer, s []byte) {
	EscapeText(w, s)
}
