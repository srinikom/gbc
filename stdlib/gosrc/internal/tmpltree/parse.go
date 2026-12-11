// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tmpltree

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// GBC: Go's parse package builds a tree of node pointers, each pointing
// back at its Tree. Here every node of a Template lives in one arena (a
// slice of node values, referred to by index), and a parse error is
// recorded in the parser instead of panicking.

// NodeType identifies the type of a parse tree node.
type NodeType int

const (
	NodeText       NodeType = iota // Plain text.
	NodeAction                     // A non-control action such as a field evaluation.
	NodeBool                       // A boolean constant.
	NodeChain                      // A sequence of field accesses.
	NodeCommand                    // An element of a pipeline.
	NodeDot                        // The cursor, dot.
	NodeElse                       // An else action. Not added to tree.
	NodeEnd                        // An end action. Not added to tree.
	NodeField                      // A field or method name.
	NodeIdentifier                 // An identifier; always a function name.
	NodeIf                         // An if action.
	NodeList                       // A list of Nodes.
	NodeNil                        // An untyped nil constant.
	NodeNumber                     // A numerical constant.
	NodePipe                       // A pipeline of commands.
	NodeRange                      // A range action.
	NodeString                     // A string constant.
	NodeTemplate                   // A template invocation action.
	NodeVariable                   // A $ variable.
	NodeWith                       // A with action.
	NodeComment                    // A comment.
	NodeBreak                      // A break action.
	NodeContinue                   // A continue action.
)

// Node is one node of a parse tree (all node types in one struct).
type Node struct {
	Typ    NodeType
	Pos    int
	Line   int
	Text   string   // text, comment, identifier, number text, unquoted string, template name
	Quoted string   // string: the original text with quotes
	Ident  []string // field, variable, chain: the identifiers
	Kids   []int    // list: the nodes; pipe: the commands; command: the arguments
	Decl   []int    // pipe: the declared or assigned variables
	Assign bool     // pipe: the variables are assigned, not declared
	Pipe   int      // action, if, range, with, template: the pipeline (-1: none)
	List   int      // if, range, with: the list
	ElseL  int      // if, range, with: the else list (-1: none)
	Sub    int      // chain: the node whose fields are chained
	Truth  bool     // bool: the value
	Src    int      // the index of the parsed text the node's position is in
	// number
	IsInt   bool
	IsUint  bool
	IsFloat bool
	I64     int64
	U64     uint64
	F64     float64
}

// Tree is a named template: the root list node of its body.
type Tree struct {
	Name string
	Root int // -1: none
}

// Parser parses one text into the arena nodes.
type Parser struct {
	Name       string // name of the top-level template, for error messages
	Nodes      []Node
	Trees      []Tree // the templates defined by this text, in order
	lex        lexer
	token      [3]item // three-token lookahead for parser.
	peekCount  int
	vars       []string // variables defined at the moment.
	varBase    int      // the first variable of the template being parsed
	actionLine int      // line of left delim starting action
	rangeDepth int
	stackDepth int // depth of nested parenthesized expressions
	src        int // index of the text being parsed
	Err        string
}

// maxStackDepth is the maximum depth permitted for nested
// parenthesized expressions.
const maxStackDepth = 10000

func (p *Parser) failed() bool { return p.Err != "" }

// next returns the next token.
func (p *Parser) next() item {
	if p.peekCount > 0 {
		p.peekCount--
	} else {
		p.token[0] = p.lex.nextItem()
	}
	//gbc:clone
	return p.token[p.peekCount]
}

// backup backs the input stream up one token.
func (p *Parser) backup() {
	p.peekCount++
}

// backup2 backs the input stream up two tokens.
// The zeroth token is already there.
func (p *Parser) backup2(t1 item) {
	p.token[1] = t1
	p.peekCount = 2
}

// backup3 backs the input stream up three tokens
// The zeroth token is already there.
func (p *Parser) backup3(t2, t1 item) { // Reverse order: we're pushing back.
	p.token[1] = t1
	p.token[2] = t2
	p.peekCount = 3
}

// peek returns but does not consume the next token.
func (p *Parser) peek() item {
	if p.peekCount > 0 {
		//gbc:clone
		return p.token[p.peekCount-1]
	}
	p.peekCount = 1
	p.token[0] = p.lex.nextItem()
	//gbc:clone
	return p.token[0]
}

// nextNonSpace returns the next non-space token.
func (p *Parser) nextNonSpace() item {
	for {
		token := p.next()
		if token.typ != itemSpace {
			return token
		}
	}
}

// peekNonSpace returns but does not consume the next non-space token.
func (p *Parser) peekNonSpace() item {
	token := p.nextNonSpace()
	p.backup()
	return token
}

// errorf formats the error and terminates processing.
func (p *Parser) errorf(msg string) {
	if p.Err == "" {
		p.Err = "template: " + p.Name + ":" + strconv.Itoa(p.token[0].line) + ": " + msg
	}
}

// expect consumes the next token and guarantees it has the required type.
func (p *Parser) expect(expected itemType, context string) item {
	token := p.nextNonSpace()
	if token.typ != expected {
		p.unexpected(&token, context)
	}
	return token
}

// expectOneOf consumes the next token and guarantees it has one of the required types.
func (p *Parser) expectOneOf(expected1, expected2 itemType, context string) item {
	token := p.nextNonSpace()
	if token.typ != expected1 && token.typ != expected2 {
		p.unexpected(&token, context)
	}
	return token
}

// unexpected complains about the token and terminates processing.
func (p *Parser) unexpected(token *item, context string) {
	if token.typ == itemError {
		extra := ""
		if p.actionLine != 0 && p.actionLine != token.line {
			extra = " in action started at " + p.Name + ":" + strconv.Itoa(p.actionLine)
			if strings.HasSuffix(token.val, " action") {
				extra = extra[len(" in action"):] // avoid "action in action"
			}
		}
		p.errorf(token.String() + extra)
		return
	}
	p.errorf("unexpected " + token.String() + " in " + context)
}

// add appends a node and returns its index.
func (p *Parser) add(n Node) int {
	n.Src = p.src
	p.Nodes = append(p.Nodes, n)
	return len(p.Nodes) - 1
}

func (p *Parser) newList(pos int) int {
	return p.add(Node{Typ: NodeList, Pos: pos, Pipe: -1, List: -1, ElseL: -1, Sub: -1})
}

func (p *Parser) newNode(typ NodeType, pos, line int) Node {
	return Node{Typ: typ, Pos: pos, Line: line, Pipe: -1, List: -1, ElseL: -1, Sub: -1}
}

// ParseText parses text as the body of the template named name and the
// templates it defines; the result is in p.trees (Go's parse.Parse).
func (p *Parser) ParseText(text, leftDelim, rightDelim string) {
	p.lex = lex(text, leftDelim, rightDelim)
	p.lex.breakOK = true
	p.lex.continueOK = true
	p.vars = []string{"$"}
	p.varBase = 0
	root := p.parseBody()
	if p.failed() {
		return
	}
	//gbc:clone
	name := p.Name
	p.addTree(name, root)
}

// addTree records the template name with body root (Go's Tree.add).
func (p *Parser) addTree(name string, root int) {
	for i := range p.Trees {
		if p.Trees[i].Name == name {
			if p.Trees[i].Root < 0 || p.IsEmptyTree(p.Trees[i].Root) {
				p.Trees[i].Root = root
				return
			}
			if !p.IsEmptyTree(root) {
				p.errorf("template: multiple definition of template " + strconv.Quote(name))
			}
			return
		}
	}
	p.Trees = append(p.Trees, Tree{Name: name, Root: root})
}

// IsEmptyTree reports whether this tree (node) is empty of everything but space or comments.
func (p *Parser) IsEmptyTree(n int) bool {
	switch p.Nodes[n].Typ {
	case NodeComment:
		return true
	case NodeList:
		for _, k := range p.Nodes[n].Kids {
			if !p.IsEmptyTree(k) {
				return false
			}
		}
		return true
	case NodeText:
		return len(strings.TrimSpace(p.Nodes[n].Text)) == 0
	}
	return false
}

// parseBody is the top-level parser for a template, essentially the same
// as itemList except it also parses {{define}} actions.
// It runs to EOF.
func (p *Parser) parseBody() int {
	root := p.newList(p.peek().pos)
	for !p.failed() && p.peek().typ != itemEOF {
		if p.peek().typ == itemLeftDelim {
			delim := p.next()
			if p.nextNonSpace().typ == itemDefine {
				p.parseDefinition()
				continue
			}
			p.backup2(delim)
		}
		n := p.textOrAction()
		if p.failed() {
			break
		}
		switch p.Nodes[n].Typ {
		case NodeEnd, NodeElse:
			p.errorf("unexpected " + p.nodeString(n))
		default:
			p.Nodes[root].Kids = append(p.Nodes[root].Kids, n)
		}
	}
	return root
}

// parseDefinition parses a {{define}} ...  {{end}} template definition and
// installs the definition in the set. The "define" keyword has already
// been scanned.
func (p *Parser) parseDefinition() {
	const context = "define clause"
	name := p.expectOneOf(itemString, itemRawString, context)
	if p.failed() {
		return
	}
	defName, err := strconv.Unquote(name.val)
	if err != nil {
		p.errorf(err.Error())
		return
	}
	p.expect(itemRightDelim, context)
	if p.failed() {
		return
	}
	base, depth := p.varBase, p.rangeDepth
	p.varBase = len(p.vars)
	p.vars = append(p.vars, "$")
	p.rangeDepth = 0
	list, end := p.itemList()
	p.vars = p.vars[:p.varBase]
	p.varBase, p.rangeDepth = base, depth
	if p.failed() {
		return
	}
	if p.Nodes[end].Typ != NodeEnd {
		p.errorf("unexpected " + p.nodeString(end) + " in " + context)
		return
	}
	p.addTree(defName, list)
}

// itemList:
//
//	textOrAction*
//
// Terminates at {{end}} or {{else}}, returned separately.
func (p *Parser) itemList() (list, next int) {
	list = p.newList(p.peekNonSpace().pos)
	for !p.failed() && p.peekNonSpace().typ != itemEOF {
		n := p.textOrAction()
		if p.failed() {
			return list, -1
		}
		switch p.Nodes[n].Typ {
		case NodeEnd, NodeElse:
			return list, n
		}
		p.Nodes[list].Kids = append(p.Nodes[list].Kids, n)
	}
	p.errorf("unexpected EOF")
	return list, -1
}

// textOrAction:
//
//	text | comment | action
func (p *Parser) textOrAction() int {
	token := p.nextNonSpace()
	switch token.typ {
	case itemText:
		n := p.newNode(NodeText, token.pos, 0)
		n.Text = token.val
		return p.add(n)
	case itemLeftDelim:
		p.actionLine = token.line
		n := p.action()
		p.actionLine = 0
		return n
	case itemComment:
		n := p.newNode(NodeComment, token.pos, 0)
		n.Text = token.val
		return p.add(n)
	}
	p.unexpected(&token, "input")
	return -1
}

// Action:
//
//	control
//	command ("|" command)*
//
// Left delim is past. Now get actions.
// First word could be a keyword such as range.
func (p *Parser) action() int {
	token := p.nextNonSpace()
	switch token.typ {
	case itemBlock:
		return p.blockControl()
	case itemBreak:
		return p.breakControl(token.pos, token.line, "{{break}}", NodeBreak)
	case itemContinue:
		return p.breakControl(token.pos, token.line, "{{continue}}", NodeContinue)
	case itemElse:
		return p.elseControl()
	case itemEnd:
		return p.endControl()
	case itemIf:
		return p.branchControl(NodeIf, "if")
	case itemRange:
		return p.branchControl(NodeRange, "range")
	case itemTemplate:
		return p.templateControl()
	case itemWith:
		return p.branchControl(NodeWith, "with")
	}
	p.backup()
	token = p.peek()
	// Do not pop variables; they persist until "end".
	pipe := p.pipeline("command", itemRightDelim)
	n := p.newNode(NodeAction, token.pos, token.line)
	n.Pipe = pipe
	return p.add(n)
}

// Break and continue:
//
//	{{break}}
//	{{continue}}
//
// The keyword is past.
func (p *Parser) breakControl(pos, line int, what string, typ NodeType) int {
	if token := p.nextNonSpace(); token.typ != itemRightDelim {
		p.unexpected(&token, what)
		return -1
	}
	if p.rangeDepth == 0 {
		p.errorf(what + " outside {{range}}")
		return -1
	}
	return p.add(p.newNode(typ, pos, line))
}

// Pipeline:
//
//	declarations? command ('|' command)*
func (p *Parser) pipeline(context string, end itemType) int {
	token := p.peekNonSpace()
	pipe := p.add(p.newNode(NodePipe, token.pos, token.line))
	// Are there declarations or assignments?
	for !p.failed() {
		v := p.peekNonSpace()
		if v.typ != itemVariable {
			break
		}
		p.next()
		// Since space is a token, we need 3-token look-ahead here in the worst case:
		// in "$x foo" we need to read "foo" (as opposed to ":=") to know that $x is an
		// argument variable rather than a declaration. So remember the token
		// adjacent to the variable so we can push it back if necessary.
		tokenAfterVariable := p.peek()
		next := p.peekNonSpace()
		switch {
		case next.typ == itemAssign, next.typ == itemDeclare:
			p.Nodes[pipe].Assign = next.typ == itemAssign
			p.nextNonSpace()
			p.Nodes[pipe].Decl = append(p.Nodes[pipe].Decl, p.newVariable(v.pos, v.val))
			p.vars = append(p.vars, v.val)
		case next.typ == itemChar && next.val == ",":
			p.nextNonSpace()
			p.Nodes[pipe].Decl = append(p.Nodes[pipe].Decl, p.newVariable(v.pos, v.val))
			p.vars = append(p.vars, v.val)
			if context == "range" && len(p.Nodes[pipe].Decl) < 2 {
				switch p.peekNonSpace().typ {
				case itemVariable, itemRightDelim, itemRightParen:
					// second initialized variable in a range pipeline
					continue
				}
				p.errorf("range can only initialize variables")
				return pipe
			}
			p.errorf("too many declarations in " + context)
			return pipe
		case tokenAfterVariable.typ == itemSpace:
			p.backup3(v, tokenAfterVariable)
		default:
			p.backup2(v)
		}
		break
	}
	for !p.failed() {
		token := p.nextNonSpace()
		switch token.typ {
		case end:
			// At this point, the pipeline is complete
			p.checkPipeline(pipe, context)
			return pipe
		case itemBool, itemCharConstant, itemComplex, itemDot, itemField, itemIdentifier,
			itemNumber, itemNil, itemRawString, itemString, itemVariable, itemLeftParen:
			p.backup()
			cmd := p.command()
			p.Nodes[pipe].Kids = append(p.Nodes[pipe].Kids, cmd)
		default:
			p.unexpected(&token, context)
		}
	}
	return pipe
}

func (p *Parser) checkPipeline(pipe int, context string) {
	// Reject empty pipelines
	cmds := p.Nodes[pipe].Kids
	if len(cmds) == 0 {
		p.errorf("missing value for " + context)
		return
	}
	// Only the first command of a pipeline can start with a non executable operand
	for i := 1; i < len(cmds); i++ {
		switch p.Nodes[p.Nodes[cmds[i]].Kids[0]].Typ {
		case NodeBool, NodeDot, NodeNil, NodeNumber, NodeString:
			// With A|B|C, pipeline stage 2 is B
			p.errorf("non executable command in pipeline stage " + strconv.Itoa(i+1))
			return
		}
	}
}

// parseControl parses the pipeline and lists of if, range and with
// into the branch node n.
func (p *Parser) parseControl(n int, context string) {
	mark := len(p.vars)
	pipe := p.pipeline(context, itemRightDelim)
	if p.failed() {
		return
	}
	p.Nodes[n].Pipe = pipe
	p.Nodes[n].Pos = p.Nodes[pipe].Pos
	p.Nodes[n].Line = p.Nodes[pipe].Line
	if context == "range" {
		p.rangeDepth++
	}
	list, next := p.itemList()
	if context == "range" {
		p.rangeDepth--
	}
	if p.failed() {
		return
	}
	p.Nodes[n].List = list
	if p.Nodes[next].Typ == NodeElse {
		// Special case for "else if" and "else with".
		// If the "else" is followed immediately by an "if" or "with",
		// the elseControl will have left the "if" or "with" token pending. Treat
		//	{{if a}}_{{else if b}}_{{end}}
		//  {{with a}}_{{else with b}}_{{end}}
		// as
		//	{{if a}}_{{else}}{{if b}}_{{end}}{{end}}
		//  {{with a}}_{{else}}{{with b}}_{{end}}{{end}}.
		// To do this, parse the "if" or "with" as usual and stop at it {{end}};
		// the subsequent{{end}} is assumed. This technique works even for long if-else-if chains.
		if context == "if" && p.peek().typ == itemIf {
			p.next() // Consume the "if" token.
			pos := p.Nodes[next].Pos
			elseList := p.newList(pos)
			k := p.branchControl(NodeIf, "if")
			p.Nodes[elseList].Kids = append(p.Nodes[elseList].Kids, k)
			p.Nodes[n].ElseL = elseList
		} else if context == "with" && p.peek().typ == itemWith {
			p.next()
			pos := p.Nodes[next].Pos
			elseList := p.newList(pos)
			k := p.branchControl(NodeWith, "with")
			p.Nodes[elseList].Kids = append(p.Nodes[elseList].Kids, k)
			p.Nodes[n].ElseL = elseList
		} else {
			elseList, end := p.itemList()
			if p.failed() {
				return
			}
			if p.Nodes[end].Typ != NodeEnd {
				p.errorf("expected end; found " + p.nodeString(end))
				return
			}
			p.Nodes[n].ElseL = elseList
		}
	}
	p.vars = p.vars[:mark]
}

// If, range, with:
//
//	{{if pipeline}} itemList {{end}}
//	{{if pipeline}} itemList {{else}} itemList {{end}}
//
// If keyword is past.
func (p *Parser) branchControl(typ NodeType, context string) int {
	n := p.add(p.newNode(typ, 0, 0))
	p.parseControl(n, context)
	return n
}

// End:
//
//	{{end}}
//
// End keyword is past.
func (p *Parser) endControl() int {
	token := p.expect(itemRightDelim, "end")
	return p.add(p.newNode(NodeEnd, token.pos, 0))
}

// Else:
//
//	{{else}}
//
// Else keyword is past.
func (p *Parser) elseControl() int {
	peek := p.peekNonSpace()
	// The "{{else if ... " and "{{else with ..." will be
	// treated as "{{else}}{{if ..." and "{{else}}{{with ...".
	// So return the else node here.
	if peek.typ == itemIf || peek.typ == itemWith {
		return p.add(p.newNode(NodeElse, peek.pos, peek.line))
	}
	token := p.expect(itemRightDelim, "else")
	return p.add(p.newNode(NodeElse, token.pos, token.line))
}

// Block:
//
//	{{block stringValue pipeline}}
//
// Block keyword is past.
// The name must be something that can evaluate to a string.
// The pipeline is mandatory.
func (p *Parser) blockControl() int {
	const context = "block clause"
	token := p.nextNonSpace()
	name := p.parseTemplateName(&token, context)
	if p.failed() {
		return -1
	}
	pipe := p.pipeline(context, itemRightDelim)
	if p.failed() {
		return -1
	}
	base, depth := p.varBase, p.rangeDepth
	p.varBase = len(p.vars)
	p.vars = append(p.vars, "$")
	p.rangeDepth = 0
	list, end := p.itemList()
	p.vars = p.vars[:p.varBase]
	p.varBase, p.rangeDepth = base, depth
	if p.failed() {
		return -1
	}
	if p.Nodes[end].Typ != NodeEnd {
		p.errorf("unexpected " + p.nodeString(end) + " in " + context)
		return -1
	}
	//gbc:clone
	p.addTree(name, list)
	n := p.newNode(NodeTemplate, token.pos, token.line)
	n.Text = name
	n.Pipe = pipe
	return p.add(n)
}

// Template:
//
//	{{template stringValue pipeline}}
//
// Template keyword is past. The name must be something that can evaluate
// to a string.
func (p *Parser) templateControl() int {
	const context = "template clause"
	token := p.nextNonSpace()
	name := p.parseTemplateName(&token, context)
	if p.failed() {
		return -1
	}
	pipe := -1
	if p.nextNonSpace().typ != itemRightDelim {
		p.backup()
		// Do not pop variables; they persist until "end".
		pipe = p.pipeline(context, itemRightDelim)
	}
	n := p.newNode(NodeTemplate, token.pos, token.line)
	n.Text = name
	n.Pipe = pipe
	return p.add(n)
}

func (p *Parser) parseTemplateName(token *item, context string) string {
	switch token.typ {
	case itemString, itemRawString:
		s, err := strconv.Unquote(token.val)
		if err != nil {
			p.errorf(err.Error())
			return ""
		}
		return s
	}
	p.unexpected(token, context)
	return ""
}

// command:
//
//	operand (space operand)*
//
// space-separated arguments up to a pipeline character or right delimiter.
// we consume the pipe character but leave the right delim to terminate the action.
func (p *Parser) command() int {
	cmd := p.add(p.newNode(NodeCommand, p.peekNonSpace().pos, 0))
	for !p.failed() {
		p.peekNonSpace() // skip leading spaces.
		operand := p.operand()
		if p.failed() {
			return cmd
		}
		if operand >= 0 {
			p.Nodes[cmd].Kids = append(p.Nodes[cmd].Kids, operand)
		}
		token := p.next()
		switch token.typ {
		case itemSpace:
			continue
		case itemRightDelim, itemRightParen:
			p.backup()
		case itemPipe:
			// nothing here; break loop below
		default:
			p.unexpected(&token, "operand")
		}
		break
	}
	if !p.failed() && len(p.Nodes[cmd].Kids) == 0 {
		p.errorf("empty command")
	}
	return cmd
}

// operand:
//
//	term .Field*
//
// An operand is a space-separated component of a command,
// a term possibly followed by field accesses.
// A nil return means the next item is not an operand.
func (p *Parser) operand() int {
	n := p.term()
	if n < 0 || p.failed() {
		return -1
	}
	if p.peek().typ == itemField {
		chain := p.newNode(NodeChain, p.peek().pos, 0)
		chain.Sub = n
		for p.peek().typ == itemField {
			f := p.next().val
			if len(f) < 2 || f[0] != '.' {
				p.errorf("empty field")
				return -1
			}
			chain.Ident = append(chain.Ident, f[1:])
		}
		// Compatibility with original API: If the term is of type NodeField
		// or NodeVariable, just put more fields on the original.
		// Otherwise, keep the Chain node.
		// Obvious parsing errors involving literal values are detected here.
		// More complex error cases will have to be handled at execution time.
		switch p.Nodes[n].Typ {
		case NodeField:
			for _, f := range chain.Ident {
				p.Nodes[n].Ident = append(p.Nodes[n].Ident, f)
			}
			p.Nodes[n].Pos = chain.Pos
			return n
		case NodeVariable:
			for _, f := range chain.Ident {
				p.Nodes[n].Ident = append(p.Nodes[n].Ident, f)
			}
			p.Nodes[n].Pos = chain.Pos
			return n
		case NodeBool, NodeString, NodeNumber, NodeNil, NodeDot:
			p.errorf("unexpected . after term " + strconv.Quote(p.nodeString(n)))
			return -1
		}
		return p.add(chain)
	}
	return n
}

// term:
//
//	literal (number, string, nil, boolean)
//	function (identifier)
//	.
//	.Field
//	$
//	'(' pipeline ')'
//
// A term is a simple "expression".
// A nil return means the next item is not a term.
func (p *Parser) term() int {
	token := p.nextNonSpace()
	switch token.typ {
	case itemIdentifier:
		if !isBuiltin(token.val) {
			p.errorf("function " + strconv.Quote(token.val) + " not defined")
			return -1
		}
		n := p.newNode(NodeIdentifier, token.pos, 0)
		n.Text = token.val
		return p.add(n)
	case itemDot:
		return p.add(p.newNode(NodeDot, token.pos, 0))
	case itemNil:
		return p.add(p.newNode(NodeNil, token.pos, 0))
	case itemVariable:
		return p.useVar(token.pos, token.val)
	case itemField:
		n := p.newNode(NodeField, token.pos, 0)
		n.Ident = strings.Split(token.val[1:], ".") // [1:] to drop leading period
		return p.add(n)
	case itemBool:
		n := p.newNode(NodeBool, token.pos, 0)
		n.Truth = token.val == "true"
		return p.add(n)
	case itemCharConstant, itemComplex, itemNumber:
		n, msg := newNumber(token.pos, token.val, token.typ)
		if msg != "" {
			p.errorf(msg)
			return -1
		}
		return p.add(n)
	case itemLeftParen:
		if p.stackDepth >= maxStackDepth {
			p.errorf("max expression depth exceeded")
			return -1
		}
		p.stackDepth++
		n := p.pipeline("parenthesized pipeline", itemRightParen)
		p.stackDepth--
		return n
	case itemString, itemRawString:
		s, err := strconv.Unquote(token.val)
		if err != nil {
			p.errorf(err.Error())
			return -1
		}
		n := p.newNode(NodeString, token.pos, 0)
		n.Quoted = token.val
		n.Text = s
		return p.add(n)
	}
	p.backup()
	return -1
}

func (p *Parser) newVariable(pos int, ident string) int {
	n := p.newNode(NodeVariable, pos, 0)
	n.Ident = strings.Split(ident, ".")
	return p.add(n)
}

// useVar returns a node for a variable reference. It errors if the
// variable is not defined.
func (p *Parser) useVar(pos int, name string) int {
	v := p.newVariable(pos, name)
	for i := p.varBase; i < len(p.vars); i++ {
		if p.vars[i] == p.Nodes[v].Ident[0] {
			return v
		}
	}
	p.errorf("undefined variable " + strconv.Quote(p.Nodes[v].Ident[0]))
	return -1
}

// unquoteChar is strconv.UnquoteChar(text[1:], quote) (GBC: strconv has
// no UnquoteChar): the first character of the rune literal text and the
// rest; ok is false for a bare quote or a bad escape.
func unquoteChar(text string) (r rune, tail string, ok bool) {
	s := text[1:]
	if len(s) == 0 || s[0] == '\'' {
		return 0, "", false
	}
	if s[0] != '\\' {
		r, size := utf8.DecodeRuneInString(s)
		return r, s[size:], true
	}
	// an escape: the shortest prefix that Unquote reads as one rune
	for k := 2; k <= len(s) && k <= 10; k++ {
		u, err := strconv.Unquote("'" + s[:k] + "'")
		if err == nil {
			r, _ := utf8.DecodeRuneInString(u)
			return r, s[k:], true
		}
	}
	return 0, "", false
}

// newNumber parses a number constant (Go's parse.newNumber; GBC: no
// complex constants).
func newNumber(pos int, text string, typ itemType) (Node, string) {
	n := Node{Typ: NodeNumber, Pos: pos, Text: text, Pipe: -1, List: -1, ElseL: -1, Sub: -1}
	switch typ {
	case itemCharConstant:
		r, tail, ok := unquoteChar(text)
		if !ok {
			return n, "invalid syntax"
		}
		if tail != "'" {
			return n, "malformed character constant: " + text
		}
		n.I64 = int64(r)
		n.IsInt = true
		n.U64 = uint64(r)
		n.IsUint = true
		n.F64 = float64(r) // odd but those are the rules.
		n.IsFloat = true
		return n, ""
	case itemComplex:
		return n, "complex constants are not supported: " + text
	}
	if len(text) > 0 && text[len(text)-1] == 'i' {
		if _, err := strconv.ParseFloat(text[:len(text)-1], 64); err == nil {
			return n, "complex constants are not supported: " + text
		}
	}
	// Do integer test first so we get 0x123 etc.
	u, err := strconv.ParseUint(text, 0, 64) // will fail for -0; fixed below.
	if err == nil {
		n.IsUint = true
		n.U64 = u
	}
	i, err := strconv.ParseInt(text, 0, 64)
	if err == nil {
		n.IsInt = true
		n.I64 = i
		if i == 0 {
			n.IsUint = true // in case of -0.
			n.U64 = u
		}
	}
	// If an integer extraction succeeded, promote the float.
	if n.IsInt {
		n.IsFloat = true
		n.F64 = float64(n.I64)
	} else if n.IsUint {
		n.IsFloat = true
		n.F64 = float64(n.U64)
	} else {
		f, err := strconv.ParseFloat(text, 64)
		if err == nil {
			// If we parsed it as a float but it looks like an integer,
			// it's a huge number too large to fit in an int. Reject it.
			if !strings.ContainsAny(text, ".eEpP") {
				return n, "integer overflow: " + strconv.Quote(text)
			}
			n.IsFloat = true
			n.F64 = f
			// If a floating-point extraction succeeded, extract the int if needed.
			if !n.IsInt && float64(int64(f)) == f {
				n.IsInt = true
				n.I64 = int64(f)
			}
			if !n.IsUint && float64(uint64(f)) == f {
				n.IsUint = true
				n.U64 = uint64(f)
			}
		}
	}
	if !n.IsInt && !n.IsUint && !n.IsFloat {
		return n, "illegal number syntax: " + strconv.Quote(text)
	}
	return n, ""
}

// isBuiltin reports whether name is a predefined function.
func isBuiltin(name string) bool {
	switch name {
	case "and", "call", "html", "index", "slice", "js", "len", "not", "or", "print", "printf", "println", "urlquery",
		"eq", "ge", "gt", "le", "lt", "ne":
		return true
	}
	return false
}
