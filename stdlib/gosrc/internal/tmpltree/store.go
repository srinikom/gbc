// Package tmpltree is GBC's template parse tree, shared by text/template
// and html/template (docs/design/0080-html-template-expvar-suffixarray.md
// decision 7; library-only, Go has no such package). It holds what Go
// keeps in text/template/parse: the lexer and parser (Go's lex.go and
// parse.go, M42) over an arena of nodes referred to by index (Node), and
// the store of a template set (Arena, Named). html/template's escaper
// edits the store by index and reaches its escaping functions through
// the Escaper interface (escaper_gbc.go) instead of function values.
package tmpltree

// Arena holds the nodes parsed from one text.
type Arena struct {
	Nodes []Node
	Name  string // the name of the template the text was parsed for
	Text  string
}

// Named is a template of a set: the root list of its body in an arena.
type Named struct {
	Name  string
	Arena int
	Root  int // -1: none (an incomplete or empty template)
}
