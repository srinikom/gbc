// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package template

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// GBC: Go's parse package builds a tree of node pointers, each pointing
// back at its Tree. Here every node of a Template lives in one arena (a
// slice of node values, referred to by index), and a parse error is
// recorded in the parser instead of panicking.

// nodeType identifies the type of a parse tree node.
type nodeType int

const (
	nodeText       nodeType = iota // Plain text.
	nodeAction                     // A non-control action such as a field evaluation.
	nodeBool                       // A boolean constant.
	nodeChain                      // A sequence of field accesses.
	nodeCommand                    // An element of a pipeline.
	nodeDot                        // The cursor, dot.
	nodeElse                       // An else action. Not added to tree.
	nodeEnd                        // An end action. Not added to tree.
	nodeField                      // A field or method name.
	nodeIdentifier                 // An identifier; always a function name.
	nodeIf                         // An if action.
	nodeList                       // A list of Nodes.
	nodeNil                        // An untyped nil constant.
	nodeNumber                     // A numerical constant.
	nodePipe                       // A pipeline of commands.
	nodeRange                      // A range action.
	nodeString                     // A string constant.
	nodeTemplate                   // A template invocation action.
	nodeVariable                   // A $ variable.
	nodeWith                       // A with action.
	nodeComment                    // A comment.
	nodeBreak                      // A break action.
	nodeContinue                   // A continue action.
)

// node is one node of a parse tree (all node types in one struct).
type node struct {
	typ    nodeType
	pos    int
	line   int
	text   string   // text, comment, identifier, number text, unquoted string, template name
	quoted string   // string: the original text with quotes
	ident  []string // field, variable, chain: the identifiers
	kids   []int    // list: the nodes; pipe: the commands; command: the arguments
	decl   []int    // pipe: the declared or assigned variables
	assign bool     // pipe: the variables are assigned, not declared
	pipe   int      // action, if, range, with, template: the pipeline (-1: none)
	list   int      // if, range, with: the list
	elseL  int      // if, range, with: the else list (-1: none)
	sub    int      // chain: the node whose fields are chained
	truth  bool     // bool: the value
	src    int      // the index of the parsed text the node's position is in
	// number
	isInt   bool
	isUint  bool
	isFloat bool
	i64     int64
	u64     uint64
	f64     float64
}

// tree is a named template: the root list node of its body.
type tree struct {
	name string
	root int // -1: none
}

// parser parses one text into the arena nodes.
type parser struct {
	name       string // name of the top-level template, for error messages
	nodes      []node
	trees      []tree // the templates defined by this text, in order
	lex        lexer
	token      [3]item // three-token lookahead for parser.
	peekCount  int
	vars       []string // variables defined at the moment.
	varBase    int      // the first variable of the template being parsed
	actionLine int      // line of left delim starting action
	rangeDepth int
	stackDepth int // depth of nested parenthesized expressions
	src        int // index of the text being parsed
	err        string
}

// maxStackDepth is the maximum depth permitted for nested
// parenthesized expressions.
const maxStackDepth = 10000

func (p *parser) failed() bool { return p.err != "" }

// next returns the next token.
func (p *parser) next() item {
	if p.peekCount > 0 {
		p.peekCount--
	} else {
		p.token[0] = p.lex.nextItem()
	}
	//gbc:clone
	return p.token[p.peekCount]
}

// backup backs the input stream up one token.
func (p *parser) backup() {
	p.peekCount++
}

// backup2 backs the input stream up two tokens.
// The zeroth token is already there.
func (p *parser) backup2(t1 item) {
	p.token[1] = t1
	p.peekCount = 2
}

// backup3 backs the input stream up three tokens
// The zeroth token is already there.
func (p *parser) backup3(t2, t1 item) { // Reverse order: we're pushing back.
	p.token[1] = t1
	p.token[2] = t2
	p.peekCount = 3
}

// peek returns but does not consume the next token.
func (p *parser) peek() item {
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
func (p *parser) nextNonSpace() item {
	for {
		token := p.next()
		if token.typ != itemSpace {
			return token
		}
	}
}

// peekNonSpace returns but does not consume the next non-space token.
func (p *parser) peekNonSpace() item {
	token := p.nextNonSpace()
	p.backup()
	return token
}

// errorf formats the error and terminates processing.
func (p *parser) errorf(msg string) {
	if p.err == "" {
		p.err = "template: " + p.name + ":" + strconv.Itoa(p.token[0].line) + ": " + msg
	}
}

// expect consumes the next token and guarantees it has the required type.
func (p *parser) expect(expected itemType, context string) item {
	token := p.nextNonSpace()
	if token.typ != expected {
		p.unexpected(&token, context)
	}
	return token
}

// expectOneOf consumes the next token and guarantees it has one of the required types.
func (p *parser) expectOneOf(expected1, expected2 itemType, context string) item {
	token := p.nextNonSpace()
	if token.typ != expected1 && token.typ != expected2 {
		p.unexpected(&token, context)
	}
	return token
}

// unexpected complains about the token and terminates processing.
func (p *parser) unexpected(token *item, context string) {
	if token.typ == itemError {
		extra := ""
		if p.actionLine != 0 && p.actionLine != token.line {
			extra = " in action started at " + p.name + ":" + strconv.Itoa(p.actionLine)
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
func (p *parser) add(n node) int {
	n.src = p.src
	p.nodes = append(p.nodes, n)
	return len(p.nodes) - 1
}

func (p *parser) newList(pos int) int {
	return p.add(node{typ: nodeList, pos: pos, pipe: -1, list: -1, elseL: -1, sub: -1})
}

func (p *parser) newNode(typ nodeType, pos, line int) node {
	return node{typ: typ, pos: pos, line: line, pipe: -1, list: -1, elseL: -1, sub: -1}
}

// parseText parses text as the body of the template named name and the
// templates it defines; the result is in p.trees (Go's parse.Parse).
func (p *parser) parseText(text, leftDelim, rightDelim string) {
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
	name := p.name
	p.addTree(name, root)
}

// addTree records the template name with body root (Go's Tree.add).
func (p *parser) addTree(name string, root int) {
	for i := range p.trees {
		if p.trees[i].name == name {
			if p.trees[i].root < 0 || p.isEmptyTree(p.trees[i].root) {
				p.trees[i].root = root
				return
			}
			if !p.isEmptyTree(root) {
				p.errorf("template: multiple definition of template " + strconv.Quote(name))
			}
			return
		}
	}
	p.trees = append(p.trees, tree{name: name, root: root})
}

// isEmptyTree reports whether this tree (node) is empty of everything but space or comments.
func (p *parser) isEmptyTree(n int) bool {
	switch p.nodes[n].typ {
	case nodeComment:
		return true
	case nodeList:
		for _, k := range p.nodes[n].kids {
			if !p.isEmptyTree(k) {
				return false
			}
		}
		return true
	case nodeText:
		return len(strings.TrimSpace(p.nodes[n].text)) == 0
	}
	return false
}

// parseBody is the top-level parser for a template, essentially the same
// as itemList except it also parses {{define}} actions.
// It runs to EOF.
func (p *parser) parseBody() int {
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
		switch p.nodes[n].typ {
		case nodeEnd, nodeElse:
			p.errorf("unexpected " + p.nodeString(n))
		default:
			p.nodes[root].kids = append(p.nodes[root].kids, n)
		}
	}
	return root
}

// parseDefinition parses a {{define}} ...  {{end}} template definition and
// installs the definition in the set. The "define" keyword has already
// been scanned.
func (p *parser) parseDefinition() {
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
	if p.nodes[end].typ != nodeEnd {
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
func (p *parser) itemList() (list, next int) {
	list = p.newList(p.peekNonSpace().pos)
	for !p.failed() && p.peekNonSpace().typ != itemEOF {
		n := p.textOrAction()
		if p.failed() {
			return list, -1
		}
		switch p.nodes[n].typ {
		case nodeEnd, nodeElse:
			return list, n
		}
		p.nodes[list].kids = append(p.nodes[list].kids, n)
	}
	p.errorf("unexpected EOF")
	return list, -1
}

// textOrAction:
//
//	text | comment | action
func (p *parser) textOrAction() int {
	token := p.nextNonSpace()
	switch token.typ {
	case itemText:
		n := p.newNode(nodeText, token.pos, 0)
		n.text = token.val
		return p.add(n)
	case itemLeftDelim:
		p.actionLine = token.line
		n := p.action()
		p.actionLine = 0
		return n
	case itemComment:
		n := p.newNode(nodeComment, token.pos, 0)
		n.text = token.val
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
func (p *parser) action() int {
	token := p.nextNonSpace()
	switch token.typ {
	case itemBlock:
		return p.blockControl()
	case itemBreak:
		return p.breakControl(token.pos, token.line, "{{break}}", nodeBreak)
	case itemContinue:
		return p.breakControl(token.pos, token.line, "{{continue}}", nodeContinue)
	case itemElse:
		return p.elseControl()
	case itemEnd:
		return p.endControl()
	case itemIf:
		return p.branchControl(nodeIf, "if")
	case itemRange:
		return p.branchControl(nodeRange, "range")
	case itemTemplate:
		return p.templateControl()
	case itemWith:
		return p.branchControl(nodeWith, "with")
	}
	p.backup()
	token = p.peek()
	// Do not pop variables; they persist until "end".
	pipe := p.pipeline("command", itemRightDelim)
	n := p.newNode(nodeAction, token.pos, token.line)
	n.pipe = pipe
	return p.add(n)
}

// Break and continue:
//
//	{{break}}
//	{{continue}}
//
// The keyword is past.
func (p *parser) breakControl(pos, line int, what string, typ nodeType) int {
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
func (p *parser) pipeline(context string, end itemType) int {
	token := p.peekNonSpace()
	pipe := p.add(p.newNode(nodePipe, token.pos, token.line))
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
			p.nodes[pipe].assign = next.typ == itemAssign
			p.nextNonSpace()
			p.nodes[pipe].decl = append(p.nodes[pipe].decl, p.newVariable(v.pos, v.val))
			p.vars = append(p.vars, v.val)
		case next.typ == itemChar && next.val == ",":
			p.nextNonSpace()
			p.nodes[pipe].decl = append(p.nodes[pipe].decl, p.newVariable(v.pos, v.val))
			p.vars = append(p.vars, v.val)
			if context == "range" && len(p.nodes[pipe].decl) < 2 {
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
			p.nodes[pipe].kids = append(p.nodes[pipe].kids, cmd)
		default:
			p.unexpected(&token, context)
		}
	}
	return pipe
}

func (p *parser) checkPipeline(pipe int, context string) {
	// Reject empty pipelines
	cmds := p.nodes[pipe].kids
	if len(cmds) == 0 {
		p.errorf("missing value for " + context)
		return
	}
	// Only the first command of a pipeline can start with a non executable operand
	for i := 1; i < len(cmds); i++ {
		switch p.nodes[p.nodes[cmds[i]].kids[0]].typ {
		case nodeBool, nodeDot, nodeNil, nodeNumber, nodeString:
			// With A|B|C, pipeline stage 2 is B
			p.errorf("non executable command in pipeline stage " + strconv.Itoa(i+1))
			return
		}
	}
}

// parseControl parses the pipeline and lists of if, range and with
// into the branch node n.
func (p *parser) parseControl(n int, context string) {
	mark := len(p.vars)
	pipe := p.pipeline(context, itemRightDelim)
	if p.failed() {
		return
	}
	p.nodes[n].pipe = pipe
	p.nodes[n].pos = p.nodes[pipe].pos
	p.nodes[n].line = p.nodes[pipe].line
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
	p.nodes[n].list = list
	if p.nodes[next].typ == nodeElse {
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
			pos := p.nodes[next].pos
			elseList := p.newList(pos)
			k := p.branchControl(nodeIf, "if")
			p.nodes[elseList].kids = append(p.nodes[elseList].kids, k)
			p.nodes[n].elseL = elseList
		} else if context == "with" && p.peek().typ == itemWith {
			p.next()
			pos := p.nodes[next].pos
			elseList := p.newList(pos)
			k := p.branchControl(nodeWith, "with")
			p.nodes[elseList].kids = append(p.nodes[elseList].kids, k)
			p.nodes[n].elseL = elseList
		} else {
			elseList, end := p.itemList()
			if p.failed() {
				return
			}
			if p.nodes[end].typ != nodeEnd {
				p.errorf("expected end; found " + p.nodeString(end))
				return
			}
			p.nodes[n].elseL = elseList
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
func (p *parser) branchControl(typ nodeType, context string) int {
	n := p.add(p.newNode(typ, 0, 0))
	p.parseControl(n, context)
	return n
}

// End:
//
//	{{end}}
//
// End keyword is past.
func (p *parser) endControl() int {
	token := p.expect(itemRightDelim, "end")
	return p.add(p.newNode(nodeEnd, token.pos, 0))
}

// Else:
//
//	{{else}}
//
// Else keyword is past.
func (p *parser) elseControl() int {
	peek := p.peekNonSpace()
	// The "{{else if ... " and "{{else with ..." will be
	// treated as "{{else}}{{if ..." and "{{else}}{{with ...".
	// So return the else node here.
	if peek.typ == itemIf || peek.typ == itemWith {
		return p.add(p.newNode(nodeElse, peek.pos, peek.line))
	}
	token := p.expect(itemRightDelim, "else")
	return p.add(p.newNode(nodeElse, token.pos, token.line))
}

// Block:
//
//	{{block stringValue pipeline}}
//
// Block keyword is past.
// The name must be something that can evaluate to a string.
// The pipeline is mandatory.
func (p *parser) blockControl() int {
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
	if p.nodes[end].typ != nodeEnd {
		p.errorf("unexpected " + p.nodeString(end) + " in " + context)
		return -1
	}
	//gbc:clone
	p.addTree(name, list)
	n := p.newNode(nodeTemplate, token.pos, token.line)
	n.text = name
	n.pipe = pipe
	return p.add(n)
}

// Template:
//
//	{{template stringValue pipeline}}
//
// Template keyword is past. The name must be something that can evaluate
// to a string.
func (p *parser) templateControl() int {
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
	n := p.newNode(nodeTemplate, token.pos, token.line)
	n.text = name
	n.pipe = pipe
	return p.add(n)
}

func (p *parser) parseTemplateName(token *item, context string) string {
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
func (p *parser) command() int {
	cmd := p.add(p.newNode(nodeCommand, p.peekNonSpace().pos, 0))
	for !p.failed() {
		p.peekNonSpace() // skip leading spaces.
		operand := p.operand()
		if p.failed() {
			return cmd
		}
		if operand >= 0 {
			p.nodes[cmd].kids = append(p.nodes[cmd].kids, operand)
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
	if !p.failed() && len(p.nodes[cmd].kids) == 0 {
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
func (p *parser) operand() int {
	n := p.term()
	if n < 0 || p.failed() {
		return -1
	}
	if p.peek().typ == itemField {
		chain := p.newNode(nodeChain, p.peek().pos, 0)
		chain.sub = n
		for p.peek().typ == itemField {
			f := p.next().val
			if len(f) < 2 || f[0] != '.' {
				p.errorf("empty field")
				return -1
			}
			chain.ident = append(chain.ident, f[1:])
		}
		// Compatibility with original API: If the term is of type NodeField
		// or NodeVariable, just put more fields on the original.
		// Otherwise, keep the Chain node.
		// Obvious parsing errors involving literal values are detected here.
		// More complex error cases will have to be handled at execution time.
		switch p.nodes[n].typ {
		case nodeField:
			for _, f := range chain.ident {
				p.nodes[n].ident = append(p.nodes[n].ident, f)
			}
			p.nodes[n].pos = chain.pos
			return n
		case nodeVariable:
			for _, f := range chain.ident {
				p.nodes[n].ident = append(p.nodes[n].ident, f)
			}
			p.nodes[n].pos = chain.pos
			return n
		case nodeBool, nodeString, nodeNumber, nodeNil, nodeDot:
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
func (p *parser) term() int {
	token := p.nextNonSpace()
	switch token.typ {
	case itemIdentifier:
		if !isBuiltin(token.val) {
			p.errorf("function " + strconv.Quote(token.val) + " not defined")
			return -1
		}
		n := p.newNode(nodeIdentifier, token.pos, 0)
		n.text = token.val
		return p.add(n)
	case itemDot:
		return p.add(p.newNode(nodeDot, token.pos, 0))
	case itemNil:
		return p.add(p.newNode(nodeNil, token.pos, 0))
	case itemVariable:
		return p.useVar(token.pos, token.val)
	case itemField:
		n := p.newNode(nodeField, token.pos, 0)
		n.ident = strings.Split(token.val[1:], ".") // [1:] to drop leading period
		return p.add(n)
	case itemBool:
		n := p.newNode(nodeBool, token.pos, 0)
		n.truth = token.val == "true"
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
		n := p.newNode(nodeString, token.pos, 0)
		n.quoted = token.val
		n.text = s
		return p.add(n)
	}
	p.backup()
	return -1
}

func (p *parser) newVariable(pos int, ident string) int {
	n := p.newNode(nodeVariable, pos, 0)
	n.ident = strings.Split(ident, ".")
	return p.add(n)
}

// useVar returns a node for a variable reference. It errors if the
// variable is not defined.
func (p *parser) useVar(pos int, name string) int {
	v := p.newVariable(pos, name)
	for i := p.varBase; i < len(p.vars); i++ {
		if p.vars[i] == p.nodes[v].ident[0] {
			return v
		}
	}
	p.errorf("undefined variable " + strconv.Quote(p.nodes[v].ident[0]))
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
func newNumber(pos int, text string, typ itemType) (node, string) {
	n := node{typ: nodeNumber, pos: pos, text: text, pipe: -1, list: -1, elseL: -1, sub: -1}
	switch typ {
	case itemCharConstant:
		r, tail, ok := unquoteChar(text)
		if !ok {
			return n, "invalid syntax"
		}
		if tail != "'" {
			return n, "malformed character constant: " + text
		}
		n.i64 = int64(r)
		n.isInt = true
		n.u64 = uint64(r)
		n.isUint = true
		n.f64 = float64(r) // odd but those are the rules.
		n.isFloat = true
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
		n.isUint = true
		n.u64 = u
	}
	i, err := strconv.ParseInt(text, 0, 64)
	if err == nil {
		n.isInt = true
		n.i64 = i
		if i == 0 {
			n.isUint = true // in case of -0.
			n.u64 = u
		}
	}
	// If an integer extraction succeeded, promote the float.
	if n.isInt {
		n.isFloat = true
		n.f64 = float64(n.i64)
	} else if n.isUint {
		n.isFloat = true
		n.f64 = float64(n.u64)
	} else {
		f, err := strconv.ParseFloat(text, 64)
		if err == nil {
			// If we parsed it as a float but it looks like an integer,
			// it's a huge number too large to fit in an int. Reject it.
			if !strings.ContainsAny(text, ".eEpP") {
				return n, "integer overflow: " + strconv.Quote(text)
			}
			n.isFloat = true
			n.f64 = f
			// If a floating-point extraction succeeded, extract the int if needed.
			if !n.isInt && float64(int64(f)) == f {
				n.isInt = true
				n.i64 = int64(f)
			}
			if !n.isUint && float64(uint64(f)) == f {
				n.isUint = true
				n.u64 = uint64(f)
			}
		}
	}
	if !n.isInt && !n.isUint && !n.isFloat {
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
