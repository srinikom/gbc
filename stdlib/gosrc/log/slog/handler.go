package slog

import "time"

// handlerState is what a text or JSON handler knows besides its writer:
// the attributes With added, already formatted, and the groups
// WithGroup opened (Go's commonHandler).
type handlerState struct {
	json   bool
	level  Level  // minimum level
	pre    []byte // attributes from With, formatted (each starts with its separator)
	groups []string
	opened int // groups already opened in pre
}

func copyBytes(b []byte) []byte {
	var c []byte
	for _, x := range b {
		c = append(c, x)
	}
	return c
}

func copyStrings(s []string) []string {
	var c []string
	for _, x := range s {
		c = append(c, x)
	}
	return c
}

func (h *handlerState) clone() handlerState {
	return handlerState{json: h.json, level: h.level, pre: copyBytes(h.pre), groups: copyStrings(h.groups), opened: h.opened}
}

// keyPrefix is the text handler's prefix for keys in the open groups.
func (h *handlerState) keyPrefix() string {
	p := ""
	for _, g := range h.groups {
		p += g + "."
	}
	return p
}

// openGroups opens the groups not yet opened (JSON: "g":{).
func openGroups(buf []byte, json bool, groups []string, from int) []byte {
	if !json {
		return buf
	}
	for i := from; i < len(groups); i++ {
		buf = append(buf, ',')
		buf = appendJSONString(buf, groups[i])
		buf = append(buf, ':', '{')
	}
	return buf
}

// appendAttr appends a (with its separator) and reports whether it
// wrote anything. A JSON object's first member has no comma: first.
func (h *handlerState) appendAttr(buf []byte, a Attr, prefix string, first bool) ([]byte, bool) {
	if a.isEmpty() {
		return buf, false
	}
	if a.Value.kind == KindGroup {
		n := 0
		for _, g := range a.Value.group {
			if !g.isEmpty() {
				n++
			}
		}
		if n == 0 {
			return buf, false
		}
		if a.Key == "" {
			// an unnamed group's attributes are inlined
			wrote := false
			for _, g := range a.Value.group {
				var w bool
				buf, w = h.appendAttr(buf, g, prefix, first && !wrote)
				wrote = wrote || w
			}
			return buf, wrote
		}
		if h.json {
			if !first {
				buf = append(buf, ',')
			}
			buf = appendJSONString(buf, a.Key)
			buf = append(buf, ':', '{')
			wrote := false
			for _, g := range a.Value.group {
				var w bool
				buf, w = h.appendAttr(buf, g, prefix, !wrote)
				wrote = wrote || w
			}
			return append(buf, '}'), true
		}
		wrote := false
		for _, g := range a.Value.group {
			var w bool
			buf, w = h.appendAttr(buf, g, prefix+a.Key+".", false)
			wrote = wrote || w
		}
		return buf, wrote
	}
	if h.json {
		if !first {
			buf = append(buf, ',')
		}
		buf = appendJSONString(buf, a.Key)
		buf = append(buf, ':')
		return appendJSONValue(buf, a.Value), true
	}
	buf = append(buf, ' ')
	buf = appendTextString(buf, prefix+a.Key)
	buf = append(buf, '=')
	return appendTextValue(buf, a.Value), true
}

// withAttrs returns the state of h.WithAttrs(as).
func (h *handlerState) withAttrs(as []Attr) handlerState {
	c := h.clone()
	var b []byte
	wrote := false
	fresh := len(c.groups) > c.opened // the attributes start a JSON object
	for _, a := range as {
		var w bool
		b, w = c.appendAttr(b, a, c.keyPrefix(), fresh && !wrote)
		wrote = wrote || w
	}
	if !wrote {
		return c
	}
	c.pre = openGroups(c.pre, c.json, c.groups, c.opened)
	c.opened = len(c.groups)
	for _, x := range b {
		c.pre = append(c.pre, x)
	}
	return c
}

// withGroup returns the state of h.WithGroup(name).
func (h *handlerState) withGroup(name string) handlerState {
	c := h.clone()
	if name != "" {
		c.groups = append(c.groups, name)
	}
	return c
}

// format returns one record, newline-terminated: Go's text or JSON
// handler output, or with def the default handler's ("INFO msg k=v",
// before log's header).
func (h *handlerState) format(t time.Time, level Level, msg string, as []Attr, def bool) []byte {
	var buf []byte
	if def {
		buf = appendStr(buf, level.String())
		buf = append(buf, ' ')
		buf = appendStr(buf, msg)
	} else if h.json {
		buf = appendStr(buf, `{"time":"`)
		buf = appendStr(buf, t.Format(time.RFC3339Nano))
		buf = appendStr(buf, `","level":`)
		buf = appendJSONString(buf, level.String())
		buf = appendStr(buf, `,"msg":`)
		buf = appendJSONString(buf, msg)
	} else {
		buf = appendStr(buf, "time=")
		buf = appendRFC3339Millis(buf, t)
		buf = appendStr(buf, " level=")
		buf = appendStr(buf, level.String())
		buf = appendStr(buf, " msg=")
		buf = appendTextString(buf, msg)
	}
	for _, x := range h.pre {
		buf = append(buf, x)
	}
	var b []byte
	wrote := false
	fresh := len(h.groups) > h.opened // the attributes start a JSON object
	for _, a := range as {
		var w bool
		b, w = h.appendAttr(b, a, h.keyPrefix(), fresh && !wrote)
		wrote = wrote || w
	}
	opened := h.opened
	if wrote {
		buf = openGroups(buf, h.json, h.groups, h.opened)
		opened = len(h.groups)
		for _, x := range b {
			buf = append(buf, x)
		}
	}
	if h.json {
		for i := 0; i < opened; i++ {
			buf = append(buf, '}')
		}
		buf = append(buf, '}')
	}
	return append(buf, '\n')
}
