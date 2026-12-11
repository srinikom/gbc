// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tmpltree

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// nodeString returns the template source text of node n (Go's
// Node.String).
func (p *Parser) nodeString(n int) string {
	var sb strings.Builder
	WriteNode(&sb, p.Nodes, n)
	return sb.String()
}

// WriteNode writes the source text of nodes[n] to sb.
func WriteNode(sb *strings.Builder, nodes []Node, n int) {
	switch nodes[n].Typ {
	case NodeText:
		sb.WriteString(nodes[n].Text)
	case NodeComment:
		sb.WriteString("{{")
		sb.WriteString(nodes[n].Text)
		sb.WriteString("}}")
	case NodeList:
		for _, k := range nodes[n].Kids {
			WriteNode(sb, nodes, k)
		}
	case NodePipe:
		decl := nodes[n].Decl
		if len(decl) > 0 {
			for i, v := range decl {
				if i > 0 {
					sb.WriteString(", ")
				}
				WriteNode(sb, nodes, v)
			}
			if nodes[n].Assign {
				sb.WriteString(" = ")
			} else {
				sb.WriteString(" := ")
			}
		}
		for i, c := range nodes[n].Kids {
			if i > 0 {
				sb.WriteString(" | ")
			}
			WriteNode(sb, nodes, c)
		}
	case NodeAction:
		sb.WriteString("{{")
		WriteNode(sb, nodes, nodes[n].Pipe)
		sb.WriteString("}}")
	case NodeCommand:
		for i, arg := range nodes[n].Kids {
			if i > 0 {
				sb.WriteByte(' ')
			}
			if nodes[arg].Typ == NodePipe {
				sb.WriteByte('(')
				WriteNode(sb, nodes, arg)
				sb.WriteByte(')')
				continue
			}
			WriteNode(sb, nodes, arg)
		}
	case NodeIdentifier, NodeNumber:
		sb.WriteString(nodes[n].Text)
	case NodeString:
		sb.WriteString(nodes[n].Quoted)
	case NodeVariable:
		for i, id := range nodes[n].Ident {
			if i > 0 {
				sb.WriteByte('.')
			}
			sb.WriteString(id)
		}
	case NodeDot:
		sb.WriteString(".")
	case NodeNil:
		sb.WriteString("nil")
	case NodeField:
		for _, id := range nodes[n].Ident {
			sb.WriteByte('.')
			sb.WriteString(id)
		}
	case NodeChain:
		sub := nodes[n].Sub
		if nodes[sub].Typ == NodePipe {
			sb.WriteByte('(')
			WriteNode(sb, nodes, sub)
			sb.WriteByte(')')
		} else {
			WriteNode(sb, nodes, sub)
		}
		for _, field := range nodes[n].Ident {
			sb.WriteByte('.')
			sb.WriteString(field)
		}
	case NodeBool:
		if nodes[n].Truth {
			sb.WriteString("true")
		} else {
			sb.WriteString("false")
		}
	case NodeEnd:
		sb.WriteString("{{end}}")
	case NodeElse:
		sb.WriteString("{{else}}")
	case NodeBreak:
		sb.WriteString("{{break}}")
	case NodeContinue:
		sb.WriteString("{{continue}}")
	case NodeIf, NodeRange, NodeWith:
		sb.WriteString("{{")
		switch nodes[n].Typ {
		case NodeIf:
			sb.WriteString("if")
		case NodeRange:
			sb.WriteString("range")
		default:
			sb.WriteString("with")
		}
		sb.WriteByte(' ')
		WriteNode(sb, nodes, nodes[n].Pipe)
		sb.WriteString("}}")
		WriteNode(sb, nodes, nodes[n].List)
		if nodes[n].ElseL >= 0 {
			sb.WriteString("{{else}}")
			WriteNode(sb, nodes, nodes[n].ElseL)
		}
		sb.WriteString("{{end}}")
	case NodeTemplate:
		sb.WriteString("{{template ")
		sb.WriteString(strconv.Quote(nodes[n].Text))
		if nodes[n].Pipe >= 0 {
			sb.WriteByte(' ')
			WriteNode(sb, nodes, nodes[n].Pipe)
		}
		sb.WriteString("}}")
	}
}

// ErrorContext returns a textual representation of the location of the
// node in the source text (name:line:col) and the node's text (Go's
// Tree.ErrorContext).
func ErrorContext(nodes []Node, srcName, srcText string, n int) (location, context string) {
	pos := nodes[n].Pos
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
	WriteNode(&sb, nodes, n)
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
