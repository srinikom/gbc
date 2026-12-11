// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package template

import (
	"bytes"
	"fmt"
	"html"
	"regexp"
	"slices"
	"strings"

	"gbc/stdlib/gosrc/internal/tmpltree"
)

// GBC (M81, docs/design/0080-html-template-expvar-suffixarray.md decision
// 7): Go's escape.go over GBC's node store. A node is a nodeRef (an
// arena and a node index; Go: a node pointer); the escaper owns the
// set's store (arenas and templates) while it escapes and gives it back
// (template_gbc.go); derived templates are copies of their template's
// arena kept in the escaper's pool until a commit appends them to the
// store; Go's escapeListConditionally runs on the same escaper with its
// edit state swapped (Go: a second escaper sharing the name space and
// the range context); the range contexts are a stack (Go: a linked
// list); the maps are iterated in sorted order; the escaping functions
// are installed by the GBC glue (Go's commit calls Funcs(funcMap)).

// nodeRef is a node of the store (arena >= 0) or of the pool (arena < 0:
// pool entry -arena-1).
type nodeRef struct {
	arena, node int
}

// derivedTmpl is a derived template: its arena (as in nodeRef) and root.
type derivedTmpl struct {
	arena, root int
}

// escapeTemplate rewrites the named template, which must be
// associated with t, to guarantee that the output of any of the named
// templates is properly escaped. If no error is returned, then the named
// templates have been modified. Otherwise the named templates have been
// rendered unusable.
//
// GBC (M81): the template's status is kept by the caller (template_gbc.go);
// the result is the escaping error or nil.
func (e *escaper) escapeTemplate(name string) *Error {
	at := nodeRef{-1, -1}
	if a, r := e.lookup(name); r >= 0 {
		at = nodeRef{a, r}
	}
	c, _ := e.escapeTree(context{}, at, name, 0)
	var err *Error
	if c.err != nil {
		err = c.err
		err.Name = name
	} else if c.state != stateText {
		err = &Error{ErrEndContext, "", name, 0, fmt.Sprintf("ends in a non-text context: %v", c)}
	}
	if err != nil {
		// Go: t.text.Tree = nil, t.Tree = nil (the template is unusable).
		for i := range e.named {
			if e.named[i].Name == name {
				e.named[i].Root = -1
			}
		}
		return err
	}
	e.commit()
	return nil
}

// escaper collects type inferences about templates and changes needed to make
// templates injection safe.
type escaper struct {
	// GBC (M81): the set's store while escaping, the html/template name
	// of the set, and the pool of derived arenas.
	arenas  []tmpltree.Arena
	named   []tmpltree.Named
	setName string
	pool    []tmpltree.Arena
	// cur is the arena of the template body being escaped.
	cur int
	ed  escEdits
	// rangeContext holds context about the current range loop.
	rangeContext []rangeContext
}

// escEdits is the state Go's escapeListConditionally gives a new escaper.
type escEdits struct {
	// output[templateName] is the output context for a templateName that
	// has been mangled to include its input context.
	output map[string]context
	// derived[c.mangle(name)] maps to a template derived from the template
	// named name templateName for the start context c.
	derived map[string]derivedTmpl
	// called[templateName] is a set of called mangled template names.
	called map[string]bool
	// xxxNodeEdits are the accumulated edits to apply during commit.
	// Such edits are not applied immediately in case a template set
	// executes a given template in different escaping contexts.
	actionNodeEdits   map[nodeRef][]string
	templateNodeEdits map[nodeRef]string
	textNodeEdits     map[nodeRef][]byte
}

// rangeContext holds information about the current range loop.
type rangeContext struct {
	breaks    []context // context at each break action
	continues []context // context at each continue action
}

// addBreak records the context at a break action.
func (rc *rangeContext) addBreak(c context) {
	rc.breaks = append(rc.breaks, c)
}

// addContinue records the context at a continue action.
func (rc *rangeContext) addContinue(c context) {
	rc.continues = append(rc.continues, c)
}

// makeEdits creates a blank edit state.
func makeEdits() escEdits {
	return escEdits{
		map[string]context{},
		map[string]derivedTmpl{},
		map[string]bool{},
		map[nodeRef][]string{},
		map[nodeRef]string{},
		map[nodeRef][]byte{},
	}
}

// makeEscaper creates a blank escaper for the set named setName.
func makeEscaper(setName string) escaper {
	return escaper{setName: setName, cur: -1, ed: makeEdits()}
}

// node returns a copy of node r.
func (e *escaper) node(r nodeRef) tmpltree.Node {
	if r.arena < 0 {
		//gbc:clone
		return e.pool[-r.arena-1].Nodes[r.node]
	}
	//gbc:clone
	return e.arenas[r.arena].Nodes[r.node]
}

// loc returns the location of node r for an Error (Go's ErrorContext of
// Error.Node); "" for none.
func (e *escaper) loc(r nodeRef) string {
	if r.node < 0 {
		return ""
	}
	if r.arena < 0 {
		ar := &e.pool[-r.arena-1]
		loc, _ := tmpltree.ErrorContext(ar.Nodes, ar.Name, ar.Text, r.node)
		return loc
	}
	ar := &e.arenas[r.arena]
	loc, _ := tmpltree.ErrorContext(ar.Nodes, ar.Name, ar.Text, r.node)
	return loc
}

// at returns node n of the arena being escaped.
func (e *escaper) at(n int) nodeRef {
	return nodeRef{e.cur, n}
}

// escape escapes a template node.
func (e *escaper) escape(c context, n nodeRef) context {
	switch e.node(n).Typ {
	case tmpltree.NodeAction:
		return e.escapeAction(c, n)
	case tmpltree.NodeBreak:
		c.n = n.node + 1
		e.rangeContext[len(e.rangeContext)-1].addBreak(c)
		return context{state: stateDead}
	case tmpltree.NodeComment:
		return c
	case tmpltree.NodeContinue:
		c.n = n.node + 1
		e.rangeContext[len(e.rangeContext)-1].addContinue(c)
		return context{state: stateDead}
	case tmpltree.NodeIf:
		return e.escapeBranch(c, n, "if")
	case tmpltree.NodeList:
		return e.escapeList(c, n.node)
	case tmpltree.NodeRange:
		return e.escapeBranch(c, n, "range")
	case tmpltree.NodeTemplate:
		return e.escapeTemplateNode(c, n)
	case tmpltree.NodeText:
		return e.escapeText(c, n)
	case tmpltree.NodeWith:
		return e.escapeBranch(c, n, "with")
	}
	panic("escaping " + e.nodeString(n) + " is unimplemented")
}

// nodeString is Go's Node.String.
func (e *escaper) nodeString(n nodeRef) string {
	return e.nodeText(n)
}

// escapeAction escapes an action template node.
func (e *escaper) escapeAction(c context, n nodeRef) context {
	pipe := nodeRef{n.arena, e.node(n).Pipe}
	if len(e.node(pipe).Decl) != 0 {
		// A local variable assignment, not an interpolation.
		return c
	}
	c = nudge(c)
	// Check for disallowed use of predefined escapers in the pipeline.
	cmds := slices.Clone(e.node(pipe).Kids)
	for pos, cmd := range cmds {
		arg := e.node(nodeRef{n.arena, cmd}).Kids[0]
		node := e.node(nodeRef{n.arena, arg})
		if node.Typ != tmpltree.NodeIdentifier {
			// A predefined escaper "esc" will never be found as an identifier in a
			// Chain or Field node, since:
			// - "esc.x ..." is invalid, since predefined escapers return strings, and
			//   strings do not have methods, keys or fields.
			// - "... .esc" is invalid, since predefined escapers are global functions,
			//   not methods or fields of any types.
			// Therefore, it is safe to ignore these two node types.
			continue
		}
		ident := node.Text
		if predefinedEscaper(ident) {
			if pos < len(cmds)-1 ||
				c.state == stateAttr && c.delim == delimSpaceOrTagEnd && ident == "html" {
				return context{
					state: stateError,
					err:   errorf(ErrPredefinedEscaper, e.loc(n), e.node(n).Line, fmt.Sprintf("predefined escaper %q disallowed in template", ident)),
				}
			}
		}
	}
	s := make([]string, 0, 3)
	switch c.state {
	case stateError:
		return c
	case stateURL, stateCSSDqStr, stateCSSSqStr, stateCSSDqURL, stateCSSSqURL, stateCSSURL:
		switch c.urlPart {
		case urlPartNone:
			s = append(s, "_html_template_urlfilter")
			fallthrough
		case urlPartPreQuery:
			switch c.state {
			case stateCSSDqStr, stateCSSSqStr:
				s = append(s, "_html_template_cssescaper")
			default:
				s = append(s, "_html_template_urlnormalizer")
			}
		case urlPartQueryOrFrag:
			s = append(s, "_html_template_urlescaper")
		case urlPartUnknown:
			return context{
				state: stateError,
				err:   errorf(ErrAmbigContext, e.loc(n), e.node(n).Line, fmt.Sprintf("%s appears in an ambiguous context within a URL", e.nodeString(n))),
			}
		default:
			panic(c.urlPart.String())
		}
	case stateMetaContent:
		// Handled by the HTML escaper below.
	case stateMetaContentURL:
		// GBC (M81): GODEBUG htmlmetacontenturlescape is not read (Go's
		// default, 1).
		s = append(s, "_html_template_urlfilter")
	case stateJS:
		s = append(s, "_html_template_jsvalescaper")
		// A slash after a value starts a div operator.
		c.jsCtx = jsCtxDivOp
	case stateJSDqStr, stateJSSqStr:
		s = append(s, "_html_template_jsstrescaper")
	case stateJSTmplLit:
		s = append(s, "_html_template_jstmpllitescaper")
	case stateJSRegexp:
		s = append(s, "_html_template_jsregexpescaper")
	case stateCSS:
		s = append(s, "_html_template_cssvaluefilter")
	case stateText:
		s = append(s, "_html_template_htmlescaper")
	case stateRCDATA:
		s = append(s, "_html_template_rcdataescaper")
	case stateAttr:
		// Handled below in delim check.
	case stateAttrName, stateTag:
		c.state = stateAttrName
		s = append(s, "_html_template_htmlnamefilter")
	case stateSrcset:
		s = append(s, "_html_template_srcsetescaper")
	default:
		if isComment(c.state) {
			s = append(s, "_html_template_commentescaper")
		} else {
			panic("unexpected state " + c.state.String())
		}
	}
	switch c.delim {
	case delimNone:
		// No extra-escaping needed for raw text content.
	case delimSpaceOrTagEnd:
		s = append(s, "_html_template_nospaceescaper")
	default:
		s = append(s, "_html_template_attrescaper")
	}
	e.editActionNode(n, s)
	return c
}

// ensurePipelineContains ensures that the pipeline ends with the commands with
// the identifiers in s in order. If the pipeline ends with a predefined escaper
// (i.e. "html" or "urlquery"), merge it with the identifiers in s.
//
// GBC (M81): the pipeline is node pipe of arena ar; new nodes are
// appended to the arena.
func ensurePipelineContains(ar *tmpltree.Arena, pipe int, s []string) {
	if len(s) == 0 {
		// Do not rewrite pipeline if we have no escapers to insert.
		return
	}
	// Precondition: p.Cmds contains at most one predefined escaper and the
	// escaper will be present at p.Cmds[len(p.Cmds)-1]. This precondition is
	// always true because of the checks in escapeAction.
	pos := ar.Nodes[pipe].Pos
	pipelineLen := len(ar.Nodes[pipe].Kids)
	if pipelineLen > 0 {
		lastCmd := ar.Nodes[pipe].Kids[pipelineLen-1]
		arg0 := ar.Nodes[lastCmd].Kids[0]
		if ar.Nodes[arg0].Typ == tmpltree.NodeIdentifier {
			//gbc:clone
			esc := ar.Nodes[arg0].Text
			if predefinedEscaper(esc) {
				// Pipeline ends with a predefined escaper.
				if pipelineLen == 1 && len(ar.Nodes[lastCmd].Kids) > 1 {
					// Special case: pipeline is of the form {{esc arg1 arg2 ... argN}},
					// where esc is the predefined escaper, and arg1...argN are its arguments.
					// Convert this into the equivalent form
					// {{_eval_args_ arg1 arg2 ... argN | esc}}, so that esc can be easily
					// merged with the escapers in s.
					pos0 := ar.Nodes[arg0].Pos
					id := addNode(ar, tmpltree.Node{Typ: tmpltree.NodeIdentifier, Pos: pos0, Text: "_eval_args_", Pipe: -1, List: -1, ElseL: -1, Sub: -1})
					ar.Nodes[lastCmd].Kids[0] = id
					cmd := newIdentCmd(ar, esc, pos)
					cmds := appendCmd(ar, slices.Clone(ar.Nodes[pipe].Kids), cmd)
					ar.Nodes[pipe].Kids = cmds
					pipelineLen++
				}
				// If any of the commands in s that we are about to insert is equivalent
				// to the predefined escaper, use the predefined escaper instead.
				dup := false
				for i, escaper := range s {
					if escFnsEq(esc, escaper) {
						s[i] = esc
						dup = true
					}
				}
				if dup {
					// The predefined escaper will already be inserted along with the
					// escapers in s, so do not copy it to the rewritten pipeline.
					pipelineLen--
				}
			}
		}
	}
	// Rewrite the pipeline, creating the escapers in s at the end of the pipeline.
	newCmds := make([]int, pipelineLen, pipelineLen+len(s))
	insertedIdents := make(map[string]bool)
	for i := 0; i < pipelineLen; i++ {
		cmd := ar.Nodes[pipe].Kids[i]
		newCmds[i] = cmd
		arg0 := ar.Nodes[cmd].Kids[0]
		if ar.Nodes[arg0].Typ == tmpltree.NodeIdentifier {
			insertedIdents[normalizeEscFn(ar.Nodes[arg0].Text)] = true
		}
	}
	for _, name := range s {
		if !insertedIdents[normalizeEscFn(name)] {
			// When two templates share an underlying parse tree via the use of
			// AddParseTree and one template is executed after the other, this check
			// ensures that escapers that were already inserted into the pipeline on
			// the first escaping pass do not get inserted again.
			cmd := newIdentCmd(ar, name, pos)
			newCmds = appendCmd(ar, newCmds, cmd)
		}
	}
	ar.Nodes[pipe].Kids = newCmds
}

// addNode appends n to the arena and returns its index.
func addNode(ar *tmpltree.Arena, n tmpltree.Node) int {
	ar.Nodes = append(ar.Nodes, n)
	return len(ar.Nodes) - 1
}

// predefinedEscaper reports whether name is one of the predefined
// escapers, the "html" and "urlquery" functions of text/template (Go:
// the predefinedEscapers map).
func predefinedEscaper(name string) bool {
	return name == "html" || name == "urlquery"
}

// normalizeEscFn(a) is equal to normalizeEscFn(b) for any pair of names of
// escaper functions a and b that are equivalent (Go's equivEscapers).
func normalizeEscFn(e string) string {
	switch e {
	// The following pairs of HTML escapers provide equivalent security
	// guarantees, since they all escape '\000', '\'', '"', '&', '<', and '>'.
	case "_html_template_attrescaper", "_html_template_htmlescaper", "_html_template_rcdataescaper":
		return "html"
	// These two URL escapers produce URLs safe for embedding in a URL query by
	// percent-encoding all the reserved characters specified in RFC 3986 Section
	// 2.2
	case "_html_template_urlescaper":
		return "urlquery"
	// These two functions are not actually equivalent; urlquery is stricter as it
	// escapes reserved characters (e.g. '#'), while _html_template_urlnormalizer
	// does not. It is therefore only safe to replace _html_template_urlnormalizer
	// with urlquery (this happens in ensurePipelineContains), but not the other
	// way around. We keep this entry around to preserve the behavior of templates
	// written before Go 1.9, which might depend on this substitution taking place.
	case "_html_template_urlnormalizer":
		return "urlquery"
	}
	return e
}

// escFnsEq reports whether the two escaping functions are equivalent.
func escFnsEq(a, b string) bool {
	return normalizeEscFn(a) == normalizeEscFn(b)
}

// redundantFunc reports whether next is redundant after last (Go's
// redundantFuncs map).
func redundantFunc(last, next string) bool {
	switch last {
	case "_html_template_commentescaper":
		return next == "_html_template_attrescaper" || next == "_html_template_htmlescaper"
	case "_html_template_cssescaper", "_html_template_jsregexpescaper", "_html_template_jsstrescaper", "_html_template_jstmpllitescaper":
		return next == "_html_template_attrescaper"
	case "_html_template_urlescaper":
		return next == "_html_template_urlnormalizer"
	}
	return false
}

// appendCmd appends the specified command to the end of the command list
// unless it is redundant with the last command.
func appendCmd(ar *tmpltree.Arena, cmds []int, cmd int) []int {
	if n := len(cmds); n != 0 {
		last := ar.Nodes[ar.Nodes[cmds[n-1]].Kids[0]]
		next := ar.Nodes[ar.Nodes[cmd].Kids[0]]
		if last.Typ == tmpltree.NodeIdentifier && next.Typ == tmpltree.NodeIdentifier && redundantFunc(last.Text, next.Text) {
			return cmds
		}
	}
	return append(cmds, cmd)
}

// newIdentCmd produces a command containing a single identifier node.
func newIdentCmd(ar *tmpltree.Arena, identifier string, pos int) int {
	id := addNode(ar, tmpltree.Node{Typ: tmpltree.NodeIdentifier, Pos: pos, Text: identifier, Pipe: -1, List: -1, ElseL: -1, Sub: -1})
	return addNode(ar, tmpltree.Node{Typ: tmpltree.NodeCommand, Pos: pos, Kids: []int{id}, Pipe: -1, List: -1, ElseL: -1, Sub: -1})
}

// nudge returns the context that would result from following empty string
// transitions from the input context.
// For example, parsing:
//
//	`<a href=`
//
// will end in context{stateBeforeValue, attrURL}, but parsing one extra rune:
//
//	`<a href=x`
//
// will end in context{stateURL, delimSpaceOrTagEnd, ...}.
// There are two transitions that happen when the 'x' is seen:
// (1) Transition from a before-value state to a start-of-value state without
//
//	consuming any character.
//
// (2) Consume 'x' and transition past the first value character.
// In this case, nudging produces the context after (1) happens.
func nudge(c context) context {
	switch c.state {
	case stateTag:
		// In `<foo {{.}}`, the action should emit an attribute.
		c.state = stateAttrName
	case stateBeforeValue:
		// In `<foo bar={{.}}`, the action is an undelimited value.
		c.state, c.delim, c.attr = attrStartStates[c.attr], delimSpaceOrTagEnd, attrNone
	case stateAfterName:
		// In `<foo bar {{.}}`, the action is an attribute name.
		c.state, c.attr = stateAttrName, attrNone
	}
	return c
}

// join joins the two contexts of a branch template node. The result is an
// error context if either of the input contexts are error contexts, or if the
// input contexts differ.
func (e *escaper) join(a, b context, node nodeRef, nodeName string) context {
	if a.state == stateError {
		return a
	}
	if b.state == stateError {
		return b
	}
	if a.state == stateDead {
		return b
	}
	if b.state == stateDead {
		return a
	}
	if a.eq(b) {
		return a
	}

	c := a.clone()
	c.urlPart = b.urlPart
	if c.eq(b) {
		// The contexts differ only by urlPart.
		c.urlPart = urlPartUnknown
		return c
	}

	c = a.clone()
	c.jsCtx = b.jsCtx
	if c.eq(b) {
		// The contexts differ only by jsCtx.
		c.jsCtx = jsCtxUnknown
		return c
	}

	// Allow a nudged context to join with an unnudged one.
	// This means that
	//   <p title={{if .C}}{{.}}{{end}}
	// ends in an unquoted value state even though the else branch
	// ends in stateBeforeValue.
	if c, d := nudge(a.clone()), nudge(b.clone()); !(c.eq(a) && d.eq(b)) {
		if j := e.join(c, d, node, nodeName); j.state != stateError {
			return j
		}
	}

	return context{
		state: stateError,
		err:   errorf(ErrBranchEnd, e.loc(node), 0, fmt.Sprintf("{{%s}} branches end in different contexts: %v, %v", nodeName, a, b)),
	}
}

// escapeBranch escapes a branch template node: "if", "range" and "with".
func (e *escaper) escapeBranch(c context, n nodeRef, nodeName string) context {
	list, elseList := e.node(n).List, e.node(n).ElseL
	if nodeName == "range" {
		e.rangeContext = append(e.rangeContext, rangeContext{})
	}
	c0 := e.escapeList(c.clone(), list)
	if nodeName == "range" {
		if c0.state != stateError {
			c0 = e.joinRange(c0, len(e.rangeContext)-1)
		}
		e.rangeContext = e.rangeContext[:len(e.rangeContext)-1]
		if c0.state == stateError {
			return c0
		}

		// The "true" branch of a "range" node can execute multiple times.
		// We check that executing n.List once results in the same context
		// as executing n.List twice.
		e.rangeContext = append(e.rangeContext, rangeContext{})
		c1, _ := e.escapeListConditionally(c0.clone(), list, "")
		c0 = e.join(c0, c1, n, nodeName)
		if c0.state == stateError {
			e.rangeContext = e.rangeContext[:len(e.rangeContext)-1]
			// Make clear that this is a problem on loop re-entry
			// since developers tend to overlook that branch when
			// debugging templates.
			c0.err.Line = e.node(n).Line
			c0.err.Description = "on range loop re-entry: " + c0.err.Description
			return c0
		}
		c0 = e.joinRange(c0, len(e.rangeContext)-1)
		e.rangeContext = e.rangeContext[:len(e.rangeContext)-1]
		if c0.state == stateError {
			return c0
		}
	}
	c1 := e.escapeList(c, elseList)
	return e.join(c0, c1, n, nodeName)
}

// joinRange joins the contexts of the breaks and continues of range
// context rc with c0.
func (e *escaper) joinRange(c0 context, rc int) context {
	for i := range e.rangeContext[rc].breaks {
		c := e.rangeContext[rc].breaks[i].clone()
		node := e.at(c.n - 1)
		c0 = e.join(c0, c, node, "range")
		if c0.state == stateError {
			c0.err.Line = e.node(node).Line
			c0.err.Description = "at range loop break: " + c0.err.Description
			return c0
		}
	}
	for i := range e.rangeContext[rc].continues {
		c := e.rangeContext[rc].continues[i].clone()
		node := e.at(c.n - 1)
		c0 = e.join(c0, c, node, "range")
		if c0.state == stateError {
			c0.err.Line = e.node(node).Line
			c0.err.Description = "at range loop continue: " + c0.err.Description
			return c0
		}
	}
	return c0
}

// escapeList escapes a list template node (node n of the arena being
// escaped; -1: none).
func (e *escaper) escapeList(c context, n int) context {
	if n < 0 {
		return c
	}
	kids := slices.Clone(e.node(e.at(n)).Kids)
	for _, m := range kids {
		c = e.escape(c, e.at(m))
		if c.state == stateDead {
			break
		}
	}
	return c
}

// escapeListConditionally escapes a list node but only preserves edits and
// inferences in e if the inferences and output context satisfy filter.
// It returns the best guess at an output context, and the result of the filter
// which is the same as whether e was updated.
//
// GBC (M81): filter is "" (none) or the template name of Go's
// escapeTemplateBody's filter, with c the context it compares with.
func (e *escaper) escapeListConditionally(c context, n int, filterName string) (context, bool) {
	start := c.clone()
	//gbc:take
	saved := e.ed
	e.ed = makeEdits()
	for k, v := range saved.output {
		e.ed.output[k] = v.clone()
	}
	c = e.escapeList(c, n)
	ok := false
	if filterName != "" {
		// Go's escapeTemplateBody filter.
		switch {
		case c.state == stateError:
		case !e.ed.called[filterName]:
			// If t is not recursively called, then c1 is an
			// accurate output context.
			ok = true
		default:
			// c1 is accurate if it matches our assumed output context.
			ok = start.eq(c)
		}
	}
	//gbc:take
	e1 := e.ed
	e.ed = saved
	if ok {
		// Copy inferences and edits from e1 back into e.
		for k, v := range e1.output {
			e.ed.output[k] = v.clone()
		}
		for k, v := range e1.derived {
			e.ed.derived[k] = v
		}
		for k, v := range e1.called {
			e.ed.called[k] = v
		}
		for _, k := range sortedRefs(e1.actionNodeEdits) {
			e.editActionNode(k, slices.Clone(e1.actionNodeEdits[k]))
		}
		for _, k := range sortedRefs(e1.templateNodeEdits) {
			e.editTemplateNode(k, e1.templateNodeEdits[k])
		}
		for _, k := range sortedRefs(e1.textNodeEdits) {
			e.editTextNode(k, slices.Clone(e1.textNodeEdits[k]))
		}
	}
	return c, ok
}

// sortedRefs returns the keys of m in order.
func sortedRefs[V any](m map[nodeRef]V) []nodeRef {
	keys := make([]nodeRef, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b nodeRef) int {
		if a.arena != b.arena {
			return a.arena - b.arena
		}
		return a.node - b.node
	})
	return keys
}

// escapeTemplateNode escapes a {{template}} call node (Go's
// escaper.escapeTemplate).
func (e *escaper) escapeTemplateNode(c context, n nodeRef) context {
	name := e.node(n).Text
	c, dname := e.escapeTree(c, n, name, e.node(n).Line)
	if dname != name {
		// Use any template derived during an earlier call to escapeTemplate
		// with different top level templates, or clone if necessary.
		e.editTemplateNode(n, dname)
	}
	return c
}

// escapeTree escapes the named template starting in the given context as
// necessary and returns its output context.
func (e *escaper) escapeTree(c context, node nodeRef, name string, line int) (context, string) {
	// Mangle the template name with the input context to produce a reliable
	// identifier.
	dname := c.mangle(name)
	e.ed.called[dname] = true
	if out, ok := e.ed.output[dname]; ok {
		// Already escaped.
		return out.clone(), dname
	}
	ta, troot := e.template(name)
	if troot < 0 {
		// Two cases: The template exists but is empty, or has never been mentioned at
		// all. Distinguish the cases in the error messages.
		if e.inSet(name) {
			return context{
				state: stateError,
				err:   errorf(ErrNoSuchTemplate, e.loc(node), line, fmt.Sprintf("%q is an incomplete or empty template", name)),
			}, dname
		}
		return context{
			state: stateError,
			err:   errorf(ErrNoSuchTemplate, e.loc(node), line, fmt.Sprintf("no such template %q", name)),
		}, dname
	}
	if dname != name {
		// Use any template derived during an earlier call to escapeTemplate
		// with different top level templates, or clone if necessary.
		da, droot := e.template(dname)
		if droot < 0 {
			// GBC (M81): the derived template is a copy of its template's
			// arena in the pool (Go: a copy of the root list).
			var src tmpltree.Arena
			if ta < 0 {
				src = cloneArena(&e.pool[-ta-1])
			} else {
				src = cloneArena(&e.arenas[ta])
			}
			e.pool = append(e.pool, src)
			da, droot = -len(e.pool), troot
			e.ed.derived[dname] = derivedTmpl{da, droot}
		}
		ta, troot = da, droot
	}
	return e.computeOutCtx(c, dname, ta, troot), dname
}

// cloneArena returns a copy of ar.
func cloneArena(ar *tmpltree.Arena) tmpltree.Arena {
	//gbc:clone
	return *ar
}

// computeOutCtx takes a template and its start context and computes the output
// context while storing any inferences in e.
func (e *escaper) computeOutCtx(c context, name string, ta, troot int) context {
	// Propagate context over the body.
	c1, ok := e.escapeTemplateBody(c.clone(), name, ta, troot)
	if !ok {
		// Look for a fixed point by assuming c1 as the output context.
		if c2, ok2 := e.escapeTemplateBody(c1.clone(), name, ta, troot); ok2 {
			c1, ok = c2, true
		}
		// Use c1 as the error context if neither assumption worked.
	}
	if !ok && c1.state != stateError {
		return context{
			state: stateError,
			err:   errorf(ErrOutputContext, e.loc(nodeRef{ta, troot}), 0, fmt.Sprintf("cannot compute output context for template %s", name)),
		}
	}
	return c1
}

// escapeTemplateBody escapes the given template assuming the given output
// context, and returns the best guess at the output context and whether the
// assumption was correct.
func (e *escaper) escapeTemplateBody(c context, name string, ta, troot int) (context, bool) {
	// We need to assume an output context so that recursive template calls
	// take the fast path out of escapeTree instead of infinitely recurring.
	// Naively assuming that the input context is the same as the output
	// works >90% of the time.
	e.ed.output[name] = c.clone()
	cur := e.cur
	e.cur = ta
	c1, ok := e.escapeListConditionally(c, troot, name)
	e.cur = cur
	return c1, ok
}

var (
	// Note: the expression in the regular expression is case-insensitive.
	specialScriptTagRE          = regexp.MustCompile("(?i)<(script|/script|!--)")
	specialScriptTagReplacement = []byte("\\x3C$1")
)

// containsSpecialScriptTag reports whether s contains a special script tag.
func containsSpecialScriptTag(s []byte) bool {
	return specialScriptTagRE.Match(s)
}

// escapeSpecialScriptTags escapes the special script tags in s.
func escapeSpecialScriptTags(s []byte) []byte {
	return specialScriptTagRE.ReplaceAll(s, specialScriptTagReplacement)
}

var doctypeBytes = []byte("<!DOCTYPE")

// escapeText escapes a text template node.
func (e *escaper) escapeText(c context, n nodeRef) context {
	s, written, i, b := []byte(e.node(n).Text), 0, 0, new(bytes.Buffer)
	for i != len(s) {
		//gbc:clone
		c1, nread := contextAfterText(c, s[i:])
		i1 := i + nread
		if c.state == stateText || c.state == stateRCDATA {
			end := i1
			if c1.state != c.state {
				for j := end - 1; j >= i; j-- {
					if s[j] == '<' {
						end = j
						break
					}
				}
			}
			for j := i; j < end; j++ {
				if s[j] == '<' && !bytes.HasPrefix(bytes.ToUpper(s[j:]), doctypeBytes) {
					b.Write(s[written:j])
					b.WriteString("&lt;")
					written = j + 1
				}
			}
		} else if isComment(c.state) && c.delim == delimNone {
			switch c.state {
			case stateJSBlockCmt:
				// https://es5.github.io/#x7.4:
				// "Comments behave like white space and are
				// discarded except that, if a MultiLineComment
				// contains a line terminator character, then
				// the entire comment is considered to be a
				// LineTerminator for purposes of parsing by
				// the syntactic grammar."
				if bytes.ContainsAny(s[written:i1], "\n\r  ") {
					b.WriteByte('\n')
				} else {
					b.WriteByte(' ')
				}
			case stateCSSBlockCmt:
				b.WriteByte(' ')
			}
			written = i1
		}
		if c.state != c1.state && isComment(c1.state) && c1.delim == delimNone {
			// Preserve the portion between written and the comment start.
			cs := i1 - 2
			if c1.state == stateHTMLCmt || c1.state == stateJSHTMLOpenCmt {
				// "<!--" instead of "/*" or "//"
				cs -= 2
			} else if c1.state == stateJSHTMLCloseCmt {
				// "-->" instead of "/*" or "//"
				cs -= 1
			}
			b.Write(s[written:cs])
			written = i1
		}
		if isInScriptLiteral(c.state) && containsSpecialScriptTag(s[i:i1]) {
			b.Write(s[written:i])
			b.Write(escapeSpecialScriptTags(s[i:i1]))
			written = i1
		}
		if i == i1 && c.state == c1.state {
			panic(fmt.Sprintf("infinite loop from %v to %v on %q..%q", c.String(), c1.String(), s[:i], s[i:]))
		}
		c = c1
		i = i1
	}

	if written != 0 && c.state != stateError {
		if !isComment(c.state) || c.delim != delimNone {
			b.Write(s[written:])
		}
		e.editTextNode(n, b.Bytes())
	}
	//gbc:clone
	return c
}

// contextAfterText starts in context c, consumes some tokens from the front of
// s, then returns the context after those tokens and the unprocessed suffix.
func contextAfterText(c context, s []byte) (context, int) {
	if c.delim == delimNone {
		//gbc:clone
		c1, i := tSpecialTagEnd(c, s)
		if i == 0 {
			// A special end tag (`</script>`) has been seen and
			// all content preceding it has been consumed.
			return c1, 0
		}
		// Consider all content up to any end tag.
		st := c.state
		return transitionFunc(st, c, s[:i])
	}

	// We are at the beginning of an attribute value.

	i := bytes.IndexAny(s, delimEnds[c.delim])
	if i == -1 {
		i = len(s)
	}
	if c.delim == delimSpaceOrTagEnd {
		// https://www.w3.org/TR/html5/syntax.html#attribute-value-(unquoted)-state
		// lists the runes below as error characters.
		// Error out because HTML parsers may differ on whether
		// "<a id= onclick=f("     ends inside id's or onclick's value,
		// "<a class=`foo "        ends inside a value,
		// "<a style=font:'Arial'" needs open-quote fixup.
		// IE treats '`' as a quotation character.
		if j := bytes.IndexAny(s[:i], "\"'<=`"); j >= 0 {
			return context{
				state: stateError,
				err:   errorf(ErrBadHTML, "", 0, fmt.Sprintf("%q in unquoted attr: %q", s[j:j+1], s[:i])),
			}, len(s)
		}
	}
	if i == len(s) {
		// Remain inside the attribute.
		// Decode the value so non-HTML rules can easily handle
		//     <button onclick="alert(&quot;Hi!&quot;)">
		// without having to entity decode token boundaries.
		u := []byte(html.UnescapeString(string(s)))
		for k := 0; k != len(u); {
			st := c.state
			//gbc:clone
			c1, i1 := transitionFunc(st, c, u[k:])
			c = c1
			k += i1
		}
		//gbc:clone
		return c, len(s)
	}

	element := c.element

	// If this is a non-JS "type" attribute inside "script" tag, do not treat the contents as JS.
	if c.state == stateAttr && c.element == elementScript && c.attr == attrScriptType && !isJSType(string(s[:i])) {
		element = elementNone
	}

	if c.delim != delimSpaceOrTagEnd {
		// Consume any quote.
		i++
	}
	// On exiting an attribute, we discard all state information
	// except the state and element.
	return context{state: stateTag, element: element}, i
}

// editActionNode records a change to an action pipeline for later commit.
func (e *escaper) editActionNode(n nodeRef, cmds []string) {
	if _, ok := e.ed.actionNodeEdits[n]; ok {
		panic(fmt.Sprintf("node %s shared between templates", e.nodeString(n)))
	}
	e.ed.actionNodeEdits[n] = cmds
}

// editTemplateNode records a change to a {{template}} callee for later commit.
func (e *escaper) editTemplateNode(n nodeRef, callee string) {
	if _, ok := e.ed.templateNodeEdits[n]; ok {
		panic(fmt.Sprintf("node %s shared between templates", e.nodeString(n)))
	}
	e.ed.templateNodeEdits[n] = callee
}

// editTextNode records a change to a text node for later commit.
func (e *escaper) editTextNode(n nodeRef, text []byte) {
	if _, ok := e.ed.textNodeEdits[n]; ok {
		panic(fmt.Sprintf("node %s shared between templates", e.nodeString(n)))
	}
	e.ed.textNodeEdits[n] = text
}

// commit applies changes to actions and template calls needed to contextually
// autoescape content and adds any derived templates to the set.
//
// GBC (M81): a derived template's arena moves from the pool to the
// store (Go: AddParseTree of every derived template, again at each
// commit); edits of nodes of pool arenas that were not added (copies
// left over from attempts that were dropped) are skipped.
func (e *escaper) commit() {
	names := make([]string, 0, len(e.ed.derived))
	for name := range e.ed.derived {
		names = append(names, name)
	}
	slices.Sort(names)
	moved := map[int]int{}
	for _, name := range names {
		d := e.ed.derived[name]
		if d.arena >= 0 {
			continue
		}
		ai := len(e.arenas)
		//gbc:take
		e.arenas = append(e.arenas, e.pool[-d.arena-1])
		moved[d.arena] = ai
		e.ed.derived[name] = derivedTmpl{ai, d.root}
		e.associate(name, ai, d.root)
	}
	for _, k := range sortedRefs(e.ed.actionNodeEdits) {
		if a, ok := e.storeArena(k.arena, moved); ok {
			ar := &e.arenas[a]
			ensurePipelineContains(ar, ar.Nodes[k.node].Pipe, slices.Clone(e.ed.actionNodeEdits[k]))
		}
	}
	for _, k := range sortedRefs(e.ed.templateNodeEdits) {
		if a, ok := e.storeArena(k.arena, moved); ok {
			e.arenas[a].Nodes[k.node].Text = e.ed.templateNodeEdits[k]
		}
	}
	for _, k := range sortedRefs(e.ed.textNodeEdits) {
		if a, ok := e.storeArena(k.arena, moved); ok {
			e.arenas[a].Nodes[k.node].Text = string(e.ed.textNodeEdits[k])
		}
	}
	e.ed.called = make(map[string]bool)
	e.ed.actionNodeEdits = make(map[nodeRef][]string)
	e.ed.templateNodeEdits = make(map[nodeRef]string)
	e.ed.textNodeEdits = make(map[nodeRef][]byte)
	// GBC (M81): every derived template is in the store now; the pool's
	// other entries are copies of dropped attempts.
	e.pool = nil
}

// storeArena returns the store arena of arena a (a pool arena moved to
// the store by this commit), false for a pool arena that was not.
func (e *escaper) storeArena(a int, moved map[int]int) (int, bool) {
	if a >= 0 {
		return a, true
	}
	ai, ok := moved[a]
	return ai, ok
}

// associate adds or replaces the template name of the store (Go's
// AddParseTree of a derived template).
func (e *escaper) associate(name string, ai, root int) {
	for i := range e.named {
		if e.named[i].Name == name {
			e.named[i].Arena = ai
			e.named[i].Root = root
			return
		}
	}
	e.named = append(e.named, tmpltree.Named{Name: name, Arena: ai, Root: root})
}

// lookup returns the arena and root of the template name of the store,
// root -1 if it has none.
func (e *escaper) lookup(name string) (int, int) {
	for i := range e.named {
		if e.named[i].Name == name {
			return e.named[i].Arena, e.named[i].Root
		}
	}
	return -1, -1
}

// template returns the named template given a mangled template name:
// its arena and root, root -1 if there is none.
func (e *escaper) template(name string) (int, int) {
	// Any template from the name space associated with this escaper can be used
	// to look up templates in the underlying text/template name space, since they
	// all share the same underlying name space.
	if a, r := e.lookup(name); r >= 0 {
		return a, r
	}
	if d, ok := e.ed.derived[name]; ok {
		return d.arena, d.root
	}
	return -1, -1
}

// inSet reports whether name is a template of the html/template set
// (Go's e.ns.set[name] != nil).
func (e *escaper) inSet(name string) bool {
	if name == e.setName {
		return true
	}
	if e.isDerived(name) {
		return false
	}
	for i := range e.named {
		if e.named[i].Name == name {
			return true
		}
	}
	return false
}

// isDerived reports whether name is a derived template (Go adds those
// to the text/template set only).
func (e *escaper) isDerived(name string) bool {
	_, ok := e.ed.derived[name]
	return ok
}

// nodeText returns the template source text of node n.
func (e *escaper) nodeText(n nodeRef) string {
	var sb strings.Builder
	if n.arena < 0 {
		tmpltree.WriteNode(&sb, e.pool[-n.arena-1].Nodes, n.node)
	} else {
		tmpltree.WriteNode(&sb, e.arenas[n.arena].Nodes, n.node)
	}
	return sb.String()
}
