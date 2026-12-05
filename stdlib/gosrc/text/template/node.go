// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package template

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// nodeString returns the template source text of node n (Go's
// Node.String).
func (p *parser) nodeString(n int) string {
	var sb strings.Builder
	writeNode(&sb, p.nodes, n)
	return sb.String()
}

// writeNode writes the source text of nodes[n] to sb.
func writeNode(sb *strings.Builder, nodes []node, n int) {
	switch nodes[n].typ {
	case nodeText:
		sb.WriteString(nodes[n].text)
	case nodeComment:
		sb.WriteString("{{")
		sb.WriteString(nodes[n].text)
		sb.WriteString("}}")
	case nodeList:
		for _, k := range nodes[n].kids {
			writeNode(sb, nodes, k)
		}
	case nodePipe:
		decl := nodes[n].decl
		if len(decl) > 0 {
			for i, v := range decl {
				if i > 0 {
					sb.WriteString(", ")
				}
				writeNode(sb, nodes, v)
			}
			if nodes[n].assign {
				sb.WriteString(" = ")
			} else {
				sb.WriteString(" := ")
			}
		}
		for i, c := range nodes[n].kids {
			if i > 0 {
				sb.WriteString(" | ")
			}
			writeNode(sb, nodes, c)
		}
	case nodeAction:
		sb.WriteString("{{")
		writeNode(sb, nodes, nodes[n].pipe)
		sb.WriteString("}}")
	case nodeCommand:
		for i, arg := range nodes[n].kids {
			if i > 0 {
				sb.WriteByte(' ')
			}
			if nodes[arg].typ == nodePipe {
				sb.WriteByte('(')
				writeNode(sb, nodes, arg)
				sb.WriteByte(')')
				continue
			}
			writeNode(sb, nodes, arg)
		}
	case nodeIdentifier, nodeNumber:
		sb.WriteString(nodes[n].text)
	case nodeString:
		sb.WriteString(nodes[n].quoted)
	case nodeVariable:
		for i, id := range nodes[n].ident {
			if i > 0 {
				sb.WriteByte('.')
			}
			sb.WriteString(id)
		}
	case nodeDot:
		sb.WriteString(".")
	case nodeNil:
		sb.WriteString("nil")
	case nodeField:
		for _, id := range nodes[n].ident {
			sb.WriteByte('.')
			sb.WriteString(id)
		}
	case nodeChain:
		sub := nodes[n].sub
		if nodes[sub].typ == nodePipe {
			sb.WriteByte('(')
			writeNode(sb, nodes, sub)
			sb.WriteByte(')')
		} else {
			writeNode(sb, nodes, sub)
		}
		for _, field := range nodes[n].ident {
			sb.WriteByte('.')
			sb.WriteString(field)
		}
	case nodeBool:
		if nodes[n].truth {
			sb.WriteString("true")
		} else {
			sb.WriteString("false")
		}
	case nodeEnd:
		sb.WriteString("{{end}}")
	case nodeElse:
		sb.WriteString("{{else}}")
	case nodeBreak:
		sb.WriteString("{{break}}")
	case nodeContinue:
		sb.WriteString("{{continue}}")
	case nodeIf, nodeRange, nodeWith:
		sb.WriteString("{{")
		switch nodes[n].typ {
		case nodeIf:
			sb.WriteString("if")
		case nodeRange:
			sb.WriteString("range")
		default:
			sb.WriteString("with")
		}
		sb.WriteByte(' ')
		writeNode(sb, nodes, nodes[n].pipe)
		sb.WriteString("}}")
		writeNode(sb, nodes, nodes[n].list)
		if nodes[n].elseL >= 0 {
			sb.WriteString("{{else}}")
			writeNode(sb, nodes, nodes[n].elseL)
		}
		sb.WriteString("{{end}}")
	case nodeTemplate:
		sb.WriteString("{{template ")
		sb.WriteString(strconv.Quote(nodes[n].text))
		if nodes[n].pipe >= 0 {
			sb.WriteByte(' ')
			writeNode(sb, nodes, nodes[n].pipe)
		}
		sb.WriteString("}}")
	}
}

// errorContext returns a textual representation of the location of the
// node in the source text (name:line:col) and the node's text (Go's
// Tree.ErrorContext).
func errorContext(nodes []node, srcName, srcText string, n int) (location, context string) {
	pos := nodes[n].pos
	text := srcText[:pos]
	byteNum := strings.LastIndex(text, "\n")
	if byteNum == -1 {
		byteNum = pos // On first line.
	} else {
		byteNum++ // After the newline.
		byteNum = pos - byteNum
	}
	lineNum := 1 + strings.Count(text, "\n")
	var sb strings.Builder
	writeNode(&sb, nodes, n)
	return srcName + ":" + strconv.Itoa(lineNum) + ":" + strconv.Itoa(byteNum), sb.String()
}

// strconvQuote is fmt's %q of a string.
func strconvQuote(s string) string { return strconv.Quote(s) }

// strconvQuote10 is fmt's %.10q: the first 10 runes, quoted.
func strconvQuote10(s string) string {
	n := 0
	for i := range s {
		if n == 10 {
			return strconv.Quote(s[:i])
		}
		n++
	}
	return strconv.Quote(s)
}

// runeU is fmt's %#U of r: U+0041 'A'.
func runeU(r rune) string {
	h := strings.ToUpper(strconv.FormatInt(int64(r), 16))
	for len(h) < 4 {
		h = "0" + h
	}
	s := "U+" + h
	if r >= 0 && r <= utf8.MaxRune && unicode.IsPrint(r) {
		s += " '" + string(r) + "'"
	}
	return s
}
