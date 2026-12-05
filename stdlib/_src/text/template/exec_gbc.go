//go:build gbc

// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package template

import (
	"errors"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"strings"
	"unicode"
)

// The executor (Go's exec.go and funcs.go) over GBC's read-only reflect
// (docs/design/0038-type-descriptors.md, amendment A6). A reflect.Value
// borrows the data and GBC slices hold no borrows, so variables and the
// dots of range and with cannot keep Values: a value during execution is
// a tval, a root (the data, or an owned value such as a method's result
// or a constant, kept in the state's list of owned values) and a path of
// steps from it (field, element, pointer or interface element, map entry
// by position: the data cannot change during Execute). The executor
// rebuilds the reflect.Value from them whenever it reads one. Errors are
// recorded in the state (Go panics and recovers).

// Package-private externs (runtime/gbc_std.h): the method tables of
// 0038 A6 and map entries by position.
func methodFind(v ref[any], name ref[string]) int
func methodCall(v ref[any], i int, h mut[any]) string
func mapNext(v ref[any], i int) int
func mapKey[a lifetime](v ref[any, a], i int) ref[any, a]
func mapVal[a lifetime](v ref[any, a], i int) ref[any, a]
func mapPos(v ref[any], k ref[any]) int
func asValue[a lifetime](v ref[any, a], keep bool) ref[any, a]
func goPointer(v ref[any]) bool

// reflect's steps (its externs): an interface's dynamic value (any
// other value itself), field i, element i, a pointer's pointee (nil
// for a nil pointer), the kind
func ifaceOf[a lifetime](v ref[any, a]) ref[any, a]
func fieldOf[a lifetime](v ref[any, a], i int) ref[any, a]
func indexOf[a lifetime](v ref[any, a], i int) ref[any, a]
func elemOf[a lifetime](v ref[any, a]) ref[any, a]
func kindOf(v ref[any]) int

// compareAny is Go's x == y of two values of the same kind (not nil):
// -1 if y's type is not comparable (GBC: or has no == of its own), else
// 1 or 0.
func compareAny(x ref[any], y ref[any]) int

// holder receives a method's result from methodCall (the extern writes
// its first field).
type holder struct {
	v any
}

// arena holds the nodes parsed from one text.
type arena struct {
	nodes []node
	name  string // the name of the template the text was parsed for
	text  string
}

// named is a template of the set: the root list of its body.
type named struct {
	name  string
	arena int
	root  int
}

// Template is the representation of a parsed template: its body and the
// templates it defines (GBC: one value; Go's associated Templates that
// share the set are not provided).
type Template struct {
	name       string
	arenas     []arena
	tmpl       []named
	leftDelim  string
	rightDelim string
	missingKey int
}

// missingkey options
const (
	mapInvalid   = 0 // Return an invalid reflect.Value.
	mapZeroValue = 1 // Return the zero value for the map element.
	mapError     = 2 // Error out
)

// New allocates a new, undefined template with the given name.
func New(name ref[string]) *Template {
	return &Template{name: clone(*name)}
}

// Must is a helper that wraps a call to a function returning (*Template,
// error) and panics if the error is non-nil.
func Must(t *Template, err error) *Template {
	if err != nil {
		panic(err)
	}
	return t
}

// Name returns the name of the template.
func (t ref[Template]) Name() string { return clone(t.name) }

// box returns the template moved into a new box.
func (t Template) box() *Template {
	b := &Template{}
	*b = t
	return b
}

// Delims sets the action delimiters to the specified strings, to be used
// in subsequent calls to Parse. An empty delimiter stands for the
// corresponding default: {{ or }}. GBC: consumes the template and returns
// it.
func (t Template) Delims(left, right ref[string]) *Template {
	t.leftDelim = clone(*left)
	t.rightDelim = clone(*right)
	return t.box()
}

// Option sets options for the template: "missingkey=default" or
// "missingkey=invalid", "missingkey=zero", "missingkey=error". GBC:
// consumes the template and returns it.
func (t Template) Option(opt ...string) *Template {
	for i := range opt {
		switch opt[i] {
		case "":
			panic("empty option string")
		case "missingkey=invalid", "missingkey=default":
			t.missingKey = mapInvalid
		case "missingkey=zero":
			t.missingKey = mapZeroValue
		case "missingkey=error":
			t.missingKey = mapError
		default:
			panic("unrecognized option: " + opt[i])
		}
	}
	return t.box()
}

// Parse parses text as a template body for t. Named template definitions
// ({{define ...}} or {{block ...}} statements) in text define additional
// templates of t. Templates can be redefined in successive calls to
// Parse. A template definition with a body containing only white space
// and comments is considered empty and will not replace an existing
// template's body. GBC: consumes the template and returns it (nil on an
// error, as Go).
func (t Template) Parse(text ref[string]) (*Template, error) {
	var p parser
	p.name = clone(t.name)
	p.parseText(text, &t.leftDelim, &t.rightDelim)
	if p.err != "" {
		return nil, errors.New(take(p.err))
	}
	ai := len(t.arenas)
	for i := range p.trees {
		empty := p.trees[i].root < 0 || p.isEmptyTree(p.trees[i].root)
		t.associate(&p.trees[i].name, ai, p.trees[i].root, empty)
	}
	t.arenas = append(t.arenas, arena{nodes: take(p.nodes), name: clone(t.name), text: clone(*text)})
	return t.box(), nil
}

// associate installs the template name with the body root of arena ai
// (Go's Template.associate: an empty body does not replace a template).
func (t mut[Template]) associate(name ref[string], ai, root int, empty bool) {
	for i := range t.tmpl {
		if t.tmpl[i].name == *name {
			if empty && t.tmpl[i].root >= 0 {
				return
			}
			t.tmpl[i].arena = ai
			t.tmpl[i].root = root
			return
		}
	}
	t.tmpl = append(t.tmpl, named{name: clone(*name), arena: ai, root: root})
}

// find returns the index of the template name (-1 if none).
func (t ref[Template]) find(name ref[string]) int {
	for i := range t.tmpl {
		if t.tmpl[i].name == *name {
			return i
		}
	}
	return -1
}

// nd returns node n of arena ar.
func (t ref[Template]) nd(ar, n int) ref[node] {
	return &t.arenas[ar].nodes[n]
}

// Execute applies a parsed template to the specified data object,
// writing the output to wr. If an error occurs executing the template or
// writing its output, execution stops, but partial results may already
// have been written to the output writer.
func (t ref[Template]) Execute(wr ref[io.Writer], data ref[any]) error {
	return execute(t, wr, &t.name, data)
}

// ExecuteTemplate applies the template associated with t that has the
// given name to the specified data object and writes the output to wr.
func (t ref[Template]) ExecuteTemplate(wr ref[io.Writer], name ref[string], data ref[any]) error {
	if t.find(name) < 0 {
		return errors.New("template: no template " + strconv.Quote(name) + " associated with template " + strconv.Quote(&t.name))
	}
	return execute(t, wr, name, data)
}

// ExecError is the custom error type returned when Execute has an error
// evaluating its template. (If a write error occurs, the actual error is
// returned; it will not be of type ExecError.)
type ExecError struct {
	Name string // Name of template.
	Err  error  // Pre-formatted error.
}

func (e ref[ExecError]) Error() string {
	return e.Err.Error()
}

func (e ref[ExecError]) Unwrap() ref[error] {
	return &e.Err
}

// Roots of a tval that are not owned values.
const (
	rootInvalid = -1 // Go's zero reflect.Value
	rootData    = -2 // the data
	rootMissing = -3 // no value: no final argument for a command
)

// Steps of a tval's path: kind | index << 3.
const (
	pField  = 0 // struct field
	pIndex  = 1 // array element
	pSlice  = 2 // slice element
	pElem   = 3 // a pointer's pointee
	pIface  = 4 // an interface's dynamic value
	pMapVal = 5 // the value of the map entry at a position
	pMapKey = 6 // the key of the map entry at a position
	// the pointee of the data Go passed as a pointer (GBC lends the
	// pointee itself: reach takes no step)
	pDeref = 7
)

// tval is a value during execution.
type tval struct {
	root int
	path []int
}

func (v ref[tval]) valid() bool { return v.root >= 0 || v.root == rootData }

func (v ref[tval]) step(kind, i int) tval {
	p := clone(v.path)
	p = append(p, kind|i<<3)
	return tval{root: v.root, path: p}
}

// addressable reports whether Go's reflect.Value of v is addressable:
// reached through a pointer or a slice, not out of a map or an interface.
func (s ref[state[a]]) addressable(v ref[tval]) bool {
	addr := false
	for _, st := range v.path {
		switch st & 7 {
		case pElem, pSlice, pDeref:
			addr = true
		case pIface, pMapVal, pMapKey:
			addr = false
		}
	}
	return addr
}

func invalid() tval { return tval{root: rootInvalid} }

func missing() tval { return tval{root: rootMissing} }

// reach rebuilds v (valid) from its root: the borrowed any of the value
// (GBC: an interface value's dynamic value; reflect.ValueOf(reach(...))
// is its reflect.Value).
func reach[b lifetime](data ref[any, b], owned ref[[]any, b], v ref[tval]) ref[any, b] {
	src := data
	if v.root >= 0 {
		src = &(*owned)[v.root]
	}
	// GBC: reflect's own steps, without its read-only rule (Go's
	// template reads unexported embedded structs' exported fields
	// through reflect.Value, which GBC cannot keep)
	r := ifaceOf(src)
	for _, st := range v.path {
		switch st & 7 {
		case pField:
			r = fieldOf(r, st>>3)
		case pIndex, pSlice:
			r = indexOf(r, st>>3)
		case pElem:
			r = elemOf(r)
		case pIface:
			r = ifaceOf(r)
		case pMapVal:
			r = mapVal(r, st>>3)
		case pMapKey:
			r = mapKey(r, st>>3)
		}
	}
	if kindOf(r) == 0 {
		return src
	}
	return ifaceOf(r)
}

// variable holds the dynamic value of a variable such as $, $x etc.
type variable struct {
	name string
	v    tval
}

// state represents the state of an execution.
type state[a lifetime] struct {
	t     ref[Template, a]
	wr    ref[io.Writer, a]
	data  ref[any, a]
	owned []any      // the owned roots
	vars  []variable // push-down stack of variable values.
	tmpl  string     // the name of the template being executed
	arena int        // its arena
	node  int        // current node, for errors (-1: none)
	depth int        // the height of the stack of executing templates.
	brk   int        // 1: {{break}}, 2: {{continue}} pending
	err   error
	// dataPtr: Go passed the data as a pointer to it (goPointer)
	dataPtr bool
}

// maxExecDepth specifies the maximum stack depth of templates within
// templates.
const maxExecDepth = 100000

func execute[a lifetime](t ref[Template, a], wr ref[io.Writer, a], name ref[string], data ref[any, a]) error {
	s := state[a]{t: t, wr: wr, data: data, tmpl: clone(*name), node: -1, dataPtr: goPointer(data)}
	s.vars = append(s.vars, variable{name: "$", v: tval{root: rootData}})
	i := t.find(name)
	if i < 0 || t.tmpl[i].root < 0 {
		msg := strconv.Quote(name) + " is an incomplete or empty template"
		s.errorf(&msg)
		return take(s.err)
	}
	s.arena = t.tmpl[i].arena
	dot := tval{root: rootData}
	s.walk(&dot, t.tmpl[i].root)
	return take(s.err)
}

func (s mut[state[a]]) at(n int) { s.node = n }

// tm returns the template, borrowed for the whole execution (not from s).
func (s ref[state[a]]) tm() ref[Template, a] { return s.t }

// nodeString returns the source text of node n of the current arena.
func (s ref[state[a]]) nodeString(n int) string {
	var sb strings.Builder
	writeNode(mut(sb), s.tm().arenas[s.arena].nodes[:], n)
	return sb.String()
}

// errorf records the error at the current node; the first one wins.
func (s mut[state[a]]) errorf(msg ref[string]) {
	if s.err != nil {
		return
	}
	if s.node < 0 {
		s.err = &ExecError{Name: clone(s.tmpl), Err: errors.New("template: " + s.tmpl + ": " + *msg)}
		return
	}
	ar := &s.tm().arenas[s.arena]
	location, context := errorContext(ar.nodes[:], &ar.name, &ar.text, s.node)
	s.err = &ExecError{Name: clone(s.tmpl), Err: errors.New("template: " + location + ": executing " + strconv.Quote(&s.tmpl) + " at <" + context + ">: " + *msg)}
}

func (s mut[state[a]]) fail(msg string) tval {
	s.errorf(&msg)
	return invalid()
}

// write writes text to the output; a write error stops the execution.
func (s mut[state[a]]) write(text ref[string]) {
	if s.err != nil {
		return
	}
	b := []byte(*text)
	if _, err := s.wr.Write(b[:]); err != nil {
		s.err = err
	}
}

// own keeps x as a root and returns its value.
func (s mut[state[a]]) own(x any) tval {
	s.owned = append(s.owned, x)
	return tval{root: len(s.owned) - 1}
}

// kind returns the reflect.Kind of v (Invalid for an invalid value).
func (s ref[state[a]]) kind(v ref[tval]) reflect.Kind {
	if !v.valid() {
		return reflect.Invalid
	}
	if s.goPtr(v) {
		return reflect.Pointer
	}
	return reflect.ValueOf(reach(s.data, &s.owned, v)).Kind()
}

// typeString returns the Go type of v (Go's %s of reflect.Type).
func (s ref[state[a]]) typeString(v ref[tval]) string {
	if s.kind(v) == reflect.Invalid {
		return "<nil>"
	}
	if v.root == rootData && len(v.path) == 0 && s.dataPtr {
		return "*" + reflect.ValueOf(reach(s.data, &s.owned, v)).Type().String()
	}
	return reflect.ValueOf(reach(s.data, &s.owned, v)).Type().String()
}

// isNil reports whether v (a chan, func, interface, map, pointer or
// slice) is nil.
func (s ref[state[a]]) isNil(v ref[tval]) bool {
	if s.goPtr(v) {
		return false
	}
	return reflect.ValueOf(reach(s.data, &s.owned, v)).IsNil()
}

// valueString is Go's %v of a reflect.Value.
func (s ref[state[a]]) valueString(v ref[tval]) string {
	if s.kind(v) == reflect.Invalid {
		return "<invalid reflect.Value>"
	}
	return fmt.Sprint(asValue(reach(s.data, &s.owned, v), false))
}

// indirect returns the item at the end of indirection, and a bool to
// indicate if it's nil. If the returned bool is true, the returned value's
// kind will be either a pointer or interface.
func (s ref[state[a]]) indirect(v ref[tval]) (tval, bool) {
	cur := clone(*v)
	for {
		k := s.kind(&cur)
		if k != reflect.Pointer && k != reflect.Interface {
			return cur, false
		}
		if s.isNil(&cur) {
			return cur, true
		}
		if s.goPtr(&cur) {
			cur = cur.step(pDeref, 0)
		} else if k == reflect.Pointer {
			cur = cur.step(pElem, 0)
		} else {
			cur = cur.step(pIface, 0)
		}
	}
}

// indirectInterface returns the concrete value in an interface value, or
// else v itself. That is, if v represents the interface value x, the
// result is the same as reflect.ValueOf(x): the fact that x was an
// interface value is forgotten.
func (s ref[state[a]]) indirectInterface(v ref[tval]) tval {
	if s.kind(v) != reflect.Interface {
		return clone(*v)
	}
	if s.isNil(v) {
		return invalid()
	}
	return v.step(pIface, 0)
}

// isTrue reports whether the value is 'true', in the sense of not the
// zero of its type, and whether the value has a meaningful truth value.
func (s ref[state[a]]) isTrue(v ref[tval]) (bool, bool) {
	if s.kind(v) == reflect.Invalid {
		// Something like var x interface{}, never set. It's a form of nil.
		return false, true
	}
	if s.goPtr(v) {
		return true, true // a non-nil pointer
	}
	r := reflect.ValueOf(reach(s.data, &s.owned, v))
	switch r.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return r.Len() > 0, true
	case reflect.Bool:
		return r.Bool(), true
	case reflect.Chan, reflect.Func, reflect.Pointer, reflect.Interface:
		return !r.IsNil(), true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return r.Int() != 0, true
	case reflect.Float32, reflect.Float64:
		return r.Float() != 0, true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return r.Uint() != 0, true
	case reflect.Struct:
		return true, true // Struct values are always true.
	}
	return false, false
}

func (s ref[state[a]]) truth(v ref[tval]) bool {
	iv := s.indirectInterface(v)
	t, _ := s.isTrue(&iv)
	return t
}

// Walk functions step through the major pieces of the template structure,
// generating output as they go.
func (s mut[state[a]]) walk(dot ref[tval], n int) {
	if s.err != nil || s.brk != 0 {
		return
	}
	s.at(n)
	nd := s.tm().nd(s.arena, n)
	switch nd.typ {
	case nodeAction:
		// Do not pop variables so they persist until next end.
		// Also, if the action declares variables, don't print the result.
		val := s.evalPipeline(dot, nd.pipe)
		if s.err == nil && len(s.tm().nd(s.arena, nd.pipe).decl) == 0 {
			s.printValue(n, &val)
		}
	case nodeBreak:
		s.brk = 1
	case nodeContinue:
		s.brk = 2
	case nodeIf, nodeWith:
		s.walkIfOrWith(nd.typ, dot, nd.pipe, nd.list, nd.elseL)
	case nodeList:
		for _, k := range nd.kids {
			s.walk(dot, k)
			if s.err != nil || s.brk != 0 {
				return
			}
		}
	case nodeRange:
		s.walkRange(dot, n)
	case nodeTemplate:
		s.walkTemplate(dot, n)
	case nodeText:
		s.write(&nd.text)
	}
}

// walkIfOrWith walks an 'if' or 'with' node. The two control structures
// are identical in behavior except that 'with' sets dot.
func (s mut[state[a]]) walkIfOrWith(typ nodeType, dot ref[tval], pipe, list, elseList int) {
	mark := len(s.vars)
	val := s.evalPipeline(dot, pipe)
	if s.err == nil {
		iv := s.indirectInterface(&val)
		truth, ok := s.isTrue(&iv)
		if !ok {
			s.fail("if/with can't use " + s.valueString(&val))
		} else if truth {
			if typ == nodeWith {
				s.walk(&val, list)
			} else {
				s.walk(dot, list)
			}
		} else if elseList >= 0 {
			s.walk(dot, elseList)
		}
	}
	s.popVars(mark)
}

func (s mut[state[a]]) popVars(mark int) {
	if len(s.vars) > mark {
		s.vars = clone(s.vars[:mark])
	}
}

func (s mut[state[a]]) walkRange(dot ref[tval], n int) {
	s.at(n)
	nd := s.tm().nd(s.arena, n)
	mark0 := len(s.vars)
	pv := s.evalPipeline(dot, nd.pipe)
	if s.err != nil {
		s.popVars(mark0)
		return
	}
	val, _ := s.indirect(&pv)
	// mark top of stack before any variables in the body are pushed.
	mark := len(s.vars)
	ran := false
	switch s.kind(&val) {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		if len(s.tm().nd(s.arena, nd.pipe).decl) > 1 {
			s.fail("can't use " + s.valueString(&val) + " to iterate over more than one variable")
			break
		}
		r := reflect.ValueOf(reach(s.data, &s.owned, &val))
		count := int64(0)
		if r.Kind() >= reflect.Uint && r.Kind() <= reflect.Uintptr {
			count = int64(r.Uint())
		} else {
			count = r.Int()
		}
		for i := int64(0); i < count; i++ {
			ran = true
			idx := invalid()
			elem := s.own(int(i))
			if !s.oneIteration(n, mark, &idx, &elem) {
				break
			}
		}
	case reflect.Array, reflect.Slice:
		k := pIndex
		if s.kind(&val) == reflect.Slice {
			k = pSlice
		}
		l := reflect.ValueOf(reach(s.data, &s.owned, &val)).Len()
		for i := 0; i < l; i++ {
			ran = true
			idx := s.own(i)
			elem := val.step(k, i)
			if !s.oneIteration(n, mark, &idx, &elem) {
				break
			}
		}
	case reflect.Map:
		for _, pos := range s.sortedEntries(&val) {
			ran = true
			key := val.step(pMapKey, pos)
			elem := val.step(pMapVal, pos)
			if !s.oneIteration(n, mark, &key, &elem) {
				break
			}
		}
	case reflect.Invalid:
		// An invalid value is likely a nil map, etc. and acts like an empty map.
	default:
		s.fail("range can't iterate over " + s.valueString(&val))
	}
	if s.err == nil && !ran && nd.elseL >= 0 {
		s.walk(dot, nd.elseL)
	}
	s.popVars(mark0)
}

// oneIteration runs the body of range n once; false: stop ({{break}} or
// an error).
func (s mut[state[a]]) oneIteration(n, mark int, index, elem ref[tval]) bool {
	nd := s.tm().nd(s.arena, n)
	pipe := s.tm().nd(s.arena, nd.pipe)
	// Set top var (lexically the second if there are two) to the element.
	if len(pipe.decl) > 0 {
		if pipe.assign {
			// With two variables, index comes first.
			// With one, we use the element.
			if len(pipe.decl) > 1 {
				s.setVar(&s.tm().nd(s.arena, pipe.decl[0]).ident[0], index)
			} else {
				s.setVar(&s.tm().nd(s.arena, pipe.decl[0]).ident[0], elem)
			}
		} else {
			s.vars[len(s.vars)-1].v = clone(*elem)
		}
	}
	// Set next var (lexically the first if there are two) to the index.
	if len(pipe.decl) > 1 {
		if pipe.assign {
			s.setVar(&s.tm().nd(s.arena, pipe.decl[1]).ident[0], elem)
		} else {
			s.vars[len(s.vars)-2].v = clone(*index)
		}
	}
	s.walk(elem, nd.list)
	s.popVars(mark)
	if s.brk == 2 {
		s.brk = 0
	}
	if s.brk == 1 {
		s.brk = 0
		return false
	}
	return s.err == nil
}

// sortedEntries returns the positions of the entries of map v in Go's
// order for printing and range: by key (basic keys only; others in map
// order).
func (s ref[state[a]]) sortedEntries(v ref[tval]) []int {
	m := reach(s.data, &s.owned, v)
	var pos []int
	for i := mapNext(m, 0); i >= 0; i = mapNext(m, i+1) {
		pos = append(pos, i)
	}
	// insertion sort by key
	for i := 1; i < len(pos); i++ {
		for j := i; j > 0; j-- {
			if !keyLess(mapKey(m, pos[j]), mapKey(m, pos[j-1])) {
				break
			}
			pos[j], pos[j-1] = pos[j-1], pos[j]
		}
	}
	return pos
}

// keyLess orders map keys of basic kinds as Go's fmtsort does.
func keyLess(kx, ky ref[any]) bool {
	x, y := reflect.ValueOf(kx), reflect.ValueOf(ky)
	switch x.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return x.Int() < y.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return x.Uint() < y.Uint()
	case reflect.String:
		return x.String() < y.String()
	case reflect.Float32, reflect.Float64:
		a, c := x.Float(), y.Float()
		return a < c || a != a && c == c // NaN first
	case reflect.Bool:
		return !x.Bool() && y.Bool()
	}
	return false
}

func (s mut[state[a]]) walkTemplate(dot ref[tval], n int) {
	s.at(n)
	nd := s.tm().nd(s.arena, n)
	i := s.tm().find(&nd.text)
	if i < 0 {
		s.fail("template " + strconv.Quote(&nd.text) + " not defined")
		return
	}
	if s.tm().tmpl[i].root < 0 {
		s.fail("template " + strconv.Quote(&nd.text) + " not defined")
		return
	}
	if s.depth == maxExecDepth {
		s.fail("exceeded maximum template depth (" + strconv.Itoa(maxExecDepth) + ")")
		return
	}
	// Variables declared by the pipeline persist.
	newDot := s.evalPipeline(dot, nd.pipe)
	if s.err != nil {
		return
	}
	vars := take(s.vars)
	tmpl := take(s.tmpl)
	arena := s.arena
	s.vars = append(s.vars, variable{name: "$", v: clone(newDot)})
	s.tmpl = clone(nd.text)
	s.arena = s.tm().tmpl[i].arena
	s.depth++
	s.walk(&newDot, s.tm().tmpl[i].root)
	s.depth--
	s.vars = vars
	s.tmpl = tmpl
	s.arena = arena
}

// Eval functions evaluate pipelines, commands, and their elements and
// extract values from the data structure by examining fields, calling
// methods, and so on.

func (s mut[state[a]]) evalPipeline(dot ref[tval], pipe int) tval {
	if pipe < 0 {
		return invalid()
	}
	s.at(pipe)
	nd := s.tm().nd(s.arena, pipe)
	value := missing()
	for _, cmd := range nd.kids {
		value = s.evalCommand(dot, cmd, &value) // previous value is this one's final arg.
		if s.err != nil {
			return invalid()
		}
		// If the object has type interface{}, dig down one level to the thing inside.
		if s.kind(&value) == reflect.Interface {
			value = s.indirectInterface(&value)
		}
	}
	for _, d := range nd.decl {
		name := &s.tm().nd(s.arena, d).ident[0]
		if nd.assign {
			s.setVar(name, &value)
		} else {
			s.vars = append(s.vars, variable{name: clone(*name), v: clone(value)})
		}
	}
	return value
}

func (s mut[state[a]]) setVar(name ref[string], v ref[tval]) {
	for i := len(s.vars) - 1; i >= 0; i-- {
		if s.vars[i].name == *name {
			s.vars[i].v = clone(*v)
			return
		}
	}
	s.fail("undefined variable: " + *name)
}

func (s mut[state[a]]) varValue(name ref[string]) tval {
	for i := len(s.vars) - 1; i >= 0; i-- {
		if s.vars[i].name == *name {
			return clone(s.vars[i].v)
		}
	}
	return s.fail("undefined variable: " + *name)
}

// nargs returns the number of arguments of command cmd (-1: none), not
// counting its first word.
func (s ref[state[a]]) nargs(cmd int) int {
	if cmd < 0 {
		return 0
	}
	return len(s.tm().nd(s.arena, cmd).kids) - 1
}

func (s mut[state[a]]) notAFunction(cmd int, final ref[tval]) {
	if s.nargs(cmd) > 0 || final.root != rootMissing {
		s.fail("can't give argument to non-function " + s.nodeString(s.tm().nd(s.arena, cmd).kids[0]))
	}
}

func (s mut[state[a]]) evalCommand(dot ref[tval], cmd int, final ref[tval]) tval {
	first := s.tm().nd(s.arena, cmd).kids[0]
	fn := s.tm().nd(s.arena, first)
	switch fn.typ {
	case nodeField:
		s.at(first)
		return s.evalFieldChain(dot, dot, first, fn.ident[:], cmd, final)
	case nodeChain:
		return s.evalChainNode(dot, first, cmd, final)
	case nodeIdentifier:
		// Must be a function.
		return s.evalFunction(dot, first, cmd, final)
	case nodePipe:
		// Parenthesized pipeline. The arguments are all inside the pipeline; final must be absent.
		s.notAFunction(cmd, final)
		if s.err != nil {
			return invalid()
		}
		return s.evalPipeline(dot, first)
	case nodeVariable:
		return s.evalVariableNode(dot, first, cmd, final)
	}
	s.at(first)
	s.notAFunction(cmd, final)
	if s.err != nil {
		return invalid()
	}
	switch fn.typ {
	case nodeBool:
		return s.own(fn.truth)
	case nodeDot:
		return clone(*dot)
	case nodeNil:
		return s.fail("nil is not a command")
	case nodeNumber:
		return s.idealConstant(first)
	case nodeString:
		return s.own(clone(fn.text))
	}
	text := s.nodeString(first)
	return s.fail("can't evaluate command " + strconv.Quote(&text))
}

// idealConstant is called to return the value of a number in a context
// where we don't know the type. In that case, the syntax of the number
// tells us its type, and we use Go rules to resolve. Note there is no
// such thing as a uint ideal constant in this situation - the value must
// be of int type.
func (s mut[state[a]]) idealConstant(n int) tval {
	s.at(n)
	c := s.tm().nd(s.arena, n)
	switch {
	case c.isFloat && !isHexInt(&c.text) && !isRuneInt(&c.text) && strings.ContainsAny(&c.text, &".eEpP"):
		return s.own(c.f64)
	case c.isInt:
		return s.own(int(c.i64))
	case c.isUint:
		return s.fail(c.text + " overflows int")
	}
	return invalid()
}

func isRuneInt(s ref[string]) bool {
	return len(*s) > 0 && (*s)[0] == '\''
}

func isHexInt(s ref[string]) bool {
	return len(*s) > 2 && (*s)[0] == '0' && ((*s)[1] == 'x' || (*s)[1] == 'X') && !strings.ContainsAny(s, &"pP")
}

func (s mut[state[a]]) evalChainNode(dot ref[tval], chain, cmd int, final ref[tval]) tval {
	s.at(chain)
	nd := s.tm().nd(s.arena, chain)
	if s.tm().nd(s.arena, nd.sub).typ == nodeNil {
		return s.fail("indirection through explicit nil in " + s.nodeString(chain))
	}
	// (pipe).Field1.Field2 has pipe as .Node, fields as .Field. Eval the pipeline, then the fields.
	pipe := s.evalArg(dot, nd.sub)
	if s.err != nil {
		return invalid()
	}
	return s.evalFieldChain(dot, &pipe, chain, nd.ident[:], cmd, final)
}

func (s mut[state[a]]) evalVariableNode(dot ref[tval], variable, cmd int, final ref[tval]) tval {
	// $x.Field has $x as the first ident, Field as the second. Eval the var, then the fields.
	s.at(variable)
	nd := s.tm().nd(s.arena, variable)
	value := s.varValue(&nd.ident[0])
	if s.err != nil {
		return invalid()
	}
	if len(nd.ident) == 1 {
		s.notAFunction(cmd, final)
		return value
	}
	return s.evalFieldChain(dot, &value, variable, nd.ident[1:], cmd, final)
}

// evalFieldChain evaluates .X.Y.Z possibly followed by arguments.
// dot is the environment in which to evaluate arguments, while
// receiver is the value being walked along the chain.
func (s mut[state[a]]) evalFieldChain(dot, receiver ref[tval], node int, ident view[string], cmd int, final ref[tval]) tval {
	n := len(ident)
	cur := clone(*receiver)
	none := missing()
	for i := 0; i < n-1; i++ {
		cur = s.evalField(dot, &ident[i], node, -1, &none, &cur)
		if s.err != nil {
			return invalid()
		}
	}
	// Now if it's a method, it gets the arguments.
	return s.evalField(dot, &ident[n-1], node, cmd, final, &cur)
}

func (s mut[state[a]]) evalFunction(dot ref[tval], node, cmd int, final ref[tval]) tval {
	s.at(node)
	name := &s.tm().nd(s.arena, node).text
	return s.evalBuiltin(dot, name, node, cmd, final)
}

// evalField evaluates an expression like (.Field) or (.Field arg1 arg2).
// The 'final' argument represents the return value from the preceding
// value of the pipeline, if any.
func (s mut[state[a]]) evalField(dot ref[tval], fieldName ref[string], node, cmd int, final, receiver ref[tval]) tval {
	if s.kind(receiver) == reflect.Invalid {
		if s.tm().missingKey == mapError { // Treat invalid value as missing map key.
			return s.fail("nil data; no entry for key " + strconv.Quote(fieldName))
		}
		return invalid()
	}
	typ := s.typeString(receiver)
	recv, isNil := s.indirect(receiver)
	k := s.kind(&recv)
	if k == reflect.Interface && isNil {
		// Calling a method on a nil interface can't work. The
		// MissingKey option doesn't apply here, since it only works for maps.
		return s.fail("nil pointer evaluating " + typ + "." + *fieldName)
	}
	// Unless it's an interface, need to get to a value of type *T to guarantee
	// we see all methods of both T and *T.
	if !isNil {
		mi := methodFind(reach(s.data, &s.owned, &recv), fieldName)
		if mi >= 0 && (mi&1 == 1 || s.addressable(&recv)) {
			return s.callMethod(&recv, mi>>1, fieldName, node, cmd, final)
		}
	}
	hasArgs := s.nargs(cmd) > 0 || final.root != rootMissing
	// It's not a method; must be a field of a struct or an element of a map.
	switch k {
	case reflect.Struct:
		path, found := s.fieldIndex(&recv, fieldName)
		if found {
			field := clone(recv)
			for j, fi := range path {
				if j > 0 && s.kind(&field) == reflect.Pointer {
					if s.isNil(&field) {
						return s.fail("reflect: indirection through nil pointer to embedded struct field " + s.elemTypeName(&field))
					}
					field = field.step(pElem, 0)
				}
				field = field.step(pField, fi)
			}
			if !isExported(fieldName) {
				return s.fail(*fieldName + " is an unexported field of struct type " + typ)
			}
			if hasArgs {
				return s.fail(*fieldName + " has arguments but cannot be invoked as function")
			}
			return field
		}
	case reflect.Map:
		// If it's a map, attempt to use the field name as a key.
		kt := reflect.ValueOf(reach(s.data, &s.owned, &recv)).Type().Key()
		if kt.Kind() == reflect.String && kt.Name() == "string" && kt.PkgPath() == "" {
			if hasArgs {
				return s.fail(*fieldName + " is not a method but has arguments")
			}
			var key any = clone(*fieldName)
			pos := mapPos(reach(s.data, &s.owned, &recv), &key)
			if pos >= 0 {
				return recv.step(pMapVal, pos)
			}
			switch s.tm().missingKey {
			case mapZeroValue:
				return s.zeroElem(&recv)
			case mapError:
				return s.fail("map has no entry for key " + strconv.Quote(fieldName))
			}
			return invalid()
		}
	case reflect.Pointer:
		et := reflect.ValueOf(reach(s.data, &s.owned, &recv)).Type().Elem()
		if et.Kind() == reflect.Struct {
			if _, ok := et.FieldByName(fieldName); !ok {
				// If there's no such field, fall in to the type error below.
				break
			}
		}
		if isNil {
			return s.fail("nil pointer evaluating " + typ + "." + *fieldName)
		}
	}
	return s.fail("can't evaluate field " + *fieldName + " in type " + typ)
}

func isExported(name ref[string]) bool {
	for _, r := range *name {
		return unicode.IsUpper(r)
	}
	return false
}

// elemTypeName is the name of the pointee type of pointer v.
func (s ref[state[a]]) elemTypeName(v ref[tval]) string {
	return reflect.ValueOf(reach(s.data, &s.owned, v)).Type().Elem().String()
}

// fieldIndex returns the path of field indexes to the field name of the
// struct v, searching embedded structs breadth first (Go's
// Type.FieldByName, without its ambiguity rule).
func (s ref[state[a]]) fieldIndex(v ref[tval], name ref[string]) ([]int, bool) {
	var types []reflect.Type
	var paths [][]int
	types = append(types, reflect.ValueOf(reach(s.data, &s.owned, v)).Type())
	paths = append(paths, nil)
	for depth := 0; depth < 16 && len(types) > 0; depth++ {
		var next []reflect.Type
		var nextPaths [][]int
		for c := range types {
			t := types[c]
			for i := 0; i < t.NumField(); i++ {
				f := t.Field(i)
				if f.Name == *name {
					p := clone(paths[c])
					p = append(p, i)
					return p, true
				}
				if f.Anonymous {
					ft := f.Type
					if ft.Kind() == reflect.Pointer {
						ft = ft.Elem()
					}
					if ft.Kind() == reflect.Struct {
						p := clone(paths[c])
						p = append(p, i)
						next = append(next, ft)
						nextPaths = append(nextPaths, p)
					}
				}
			}
		}
		types = next
		paths = nextPaths
	}
	return nil, false
}

// zeroElem returns the zero value of map v's element type (GBC: for
// basic element types; the invalid value for others).
func (s mut[state[a]]) zeroElem(v ref[tval]) tval {
	et := reflect.ValueOf(reach(s.data, &s.owned, v)).Type().Elem()
	switch et.Kind() {
	case reflect.String:
		return s.own("")
	case reflect.Bool:
		return s.own(false)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return s.own(0)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return s.own(uint(0))
	case reflect.Float32, reflect.Float64:
		return s.own(0.0)
	}
	return invalid()
}

// callMethod calls method i of the value recv (no arguments).
func (s mut[state[a]]) callMethod(recv ref[tval], i int, name ref[string], node, cmd int, final ref[tval]) tval {
	numIn := s.nargs(cmd)
	if final.root != rootMissing {
		numIn++
	}
	if numIn != 0 {
		return s.fail("wrong number of args for " + *name + ": want 0 got " + strconv.Itoa(numIn))
	}
	var h holder
	msg := methodCall(reach(s.data, &s.owned, recv), i, mut(h))
	if msg != "" {
		s.at(node)
		return s.fail("error calling " + *name + ": " + msg[1:])
	}
	return s.own(take(h.v))
}

// printValue writes the textual representation of the value to the output of
// the template.
func (s mut[state[a]]) printValue(n int, v ref[tval]) {
	s.at(n)
	str, ok := s.printable(v)
	if !ok {
		s.fail("can't print " + s.nodeString(n) + " of type " + s.typeString(v))
		return
	}
	s.write(&str)
}

// printable returns the text of the value as fmt prints it (Go's
// printableValue followed by fmt.Fprint).
func (s ref[state[a]]) printable(v ref[tval]) (string, bool) {
	k := s.kind(v)
	if k == reflect.Pointer {
		pv, isNil := s.indirect(v)
		if isNil {
			return "<nil>", true // fmt.Fprint handles nil.
		}
		// a String or Error method (GBC: fmt calls a ref method of a box)
		pr := reach(s.data, &s.owned, &pv)
		if methodFind(pr, &"String") >= 0 || methodFind(pr, &"Error") >= 0 {
			return fmt.Sprint(reach(s.data, &s.owned, v)), true
		}
		return s.printable(&pv)
	}
	if k == reflect.Invalid {
		return "<no value>", true
	}
	if k == reflect.Chan || k == reflect.Func {
		return "", false
	}
	return fmt.Sprint(asValue(reach(s.data, &s.owned, v), false)), true
}

// evalArg evaluates an argument node of a function (Go's evalArg for a
// reflect.Value or any parameter).
func (s mut[state[a]]) evalArg(dot ref[tval], n int) tval {
	s.at(n)
	nd := s.tm().nd(s.arena, n)
	none := missing()
	switch nd.typ {
	case nodeDot:
		return clone(*dot)
	case nodeNil:
		return invalid()
	case nodeField:
		return s.evalFieldChain(dot, dot, n, nd.ident[:], -1, &none)
	case nodeVariable:
		return s.evalVariableNode(dot, n, -1, &none)
	case nodePipe:
		return s.evalPipeline(dot, n)
	case nodeIdentifier:
		return s.evalFunction(dot, n, -1, &none)
	case nodeChain:
		return s.evalChainNode(dot, n, -1, &none)
	case nodeBool:
		return s.own(nd.truth)
	case nodeNumber:
		return s.idealConstant(n)
	case nodeString:
		return s.own(clone(nd.text))
	}
	return s.fail("can't handle " + s.nodeString(n) + " for arg")
}

// evalArgs evaluates the arguments of command cmd, followed by final if
// present.
func (s mut[state[a]]) evalArgs(dot ref[tval], cmd int, final ref[tval]) []tval {
	var args []tval
	if cmd >= 0 {
		kids := s.tm().nd(s.arena, cmd).kids[:]
		for i := 1; i < len(kids); i++ {
			args = append(args, s.evalArg(dot, kids[i]))
			if s.err != nil {
				return args
			}
		}
	}
	if final.root != rootMissing {
		args = append(args, clone(*final))
	}
	return args
}

func wrongArgs(name ref[string], want, got int, atLeast bool) string {
	if atLeast {
		return "wrong number of args for " + *name + ": want at least " + strconv.Itoa(want) + " got " + strconv.Itoa(got)
	}
	return "wrong number of args for " + *name + ": want " + strconv.Itoa(want) + " got " + strconv.Itoa(got)
}

// evalBuiltin calls the predefined function name.
func (s mut[state[a]]) evalBuiltin(dot ref[tval], name ref[string], node, cmd int, final ref[tval]) tval {
	numIn := s.nargs(cmd)
	if final.root != rootMissing {
		numIn++
	}
	switch *name {
	case "and", "or":
		if numIn < 1 {
			return s.fail(wrongArgs(name, 1, numIn, true))
		}
		v := invalid()
		if cmd >= 0 {
			kids := s.tm().nd(s.arena, cmd).kids[:]
			for i := 1; i < len(kids); i++ {
				v = s.evalArg(dot, kids[i])
				if s.err != nil {
					return invalid()
				}
				if s.truth(&v) == (*name == "or") {
					return v
				}
			}
		}
		if final.root != rootMissing {
			v = clone(*final)
		}
		return v
	case "not", "len":
		if numIn != 1 {
			return s.fail(wrongArgs(name, 1, numIn, false))
		}
	case "ne", "lt", "le", "gt", "ge":
		if numIn != 2 {
			return s.fail(wrongArgs(name, 2, numIn, false))
		}
	case "eq", "index", "slice", "printf", "call":
		if numIn < 1 {
			return s.fail(wrongArgs(name, 1, numIn, true))
		}
	}
	args := s.evalArgs(dot, cmd, final)
	if s.err != nil {
		return invalid()
	}
	// the node stays at the last argument evaluated, as in Go, unless
	// the call fails
	var res tval
	msg := ""
	switch *name {
	case "not":
		return s.own(!s.truth(&args[0]))
	case "len":
		res, msg = s.length(&args[0])
	case "index":
		res, msg = s.index(args[:])
	case "slice":
		res, msg = s.slice(args[:])
	case "eq":
		var t bool
		t, msg = s.eq(&args[0], args[1:])
		res = s.own(t)
	case "ne":
		var t bool
		t, msg = s.eq(&args[0], args[1:])
		res = s.own(!t)
	case "lt", "le", "gt", "ge":
		var t bool
		t, msg = s.compare(name, &args[0], &args[1])
		res = s.own(t)
	case "print":
		res = s.own(s.sprint(args[:], false, false))
	case "println":
		res = s.own(s.sprint(args[:], true, false))
	case "printf":
		if s.kind(&args[0]) != reflect.String {
			// at the format argument, or the function for a format
			// from the pipeline (Go's evalArg and validateType)
			f := -1
			if cmd >= 0 && len(s.tm().nd(s.arena, cmd).kids) > 1 {
				f = s.tm().nd(s.arena, cmd).kids[1]
				s.at(f)
			} else {
				s.at(node)
			}
			if f >= 0 {
				switch s.tm().nd(s.arena, f).typ {
				case nodeNil:
					return s.fail("cannot assign nil to string")
				case nodeBool, nodeNumber:
					return s.fail("expected string; found " + s.nodeString(f))
				}
			}
			if s.kind(&args[0]) == reflect.Invalid {
				return s.fail("invalid value; expected string")
			}
			return s.fail("wrong type for value; expected string; got " + s.typeString(&args[0]))
		}
		var str string
		str, msg = s.sprintf(args[:])
		res = s.own(str)
	case "html", "js", "urlquery":
		str := ""
		if len(args) == 1 && s.kind(&args[0]) == reflect.String {
			str = reflect.ValueOf(reach(s.data, &s.owned, &args[0])).String()
		} else {
			str = s.sprint(args[:], false, true)
		}
		switch *name {
		case "html":
			res = s.own(HTMLEscapeString(&str))
		case "js":
			res = s.own(JSEscapeString(&str))
		default:
			res = s.own(queryEscape(&str))
		}
	case "call":
		msg = "calling function values is not supported (GBC has no reflective calls)"
	}
	if msg != "" {
		if cmd >= 0 {
			s.at(cmd)
		} else {
			s.at(node)
		}
		return s.fail("error calling " + *name + ": " + msg)
	}
	return res
}

func (s mut[state[a]]) length(v ref[tval]) (tval, string) {
	item, isNil := s.indirect(v)
	if isNil {
		return invalid(), "len of nil pointer"
	}
	switch s.kind(&item) {
	case reflect.Array, reflect.Chan, reflect.Map, reflect.Slice, reflect.String:
		l := reflect.ValueOf(reach(s.data, &s.owned, &item)).Len()
		return s.own(l), ""
	}
	return invalid(), "len of type " + s.typeString(&item)
}

// indexArg checks if a reflect.Value can be used as an index, and converts it to int if possible.
func (s ref[state[a]]) indexArg(index ref[tval], cap int) (int, string) {
	var x int64
	switch s.kind(index) {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		x = reflect.ValueOf(reach(s.data, &s.owned, index)).Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		x = int64(reflect.ValueOf(reach(s.data, &s.owned, index)).Uint())
	case reflect.Invalid:
		return 0, "cannot index slice/array with nil"
	default:
		return 0, "cannot index slice/array with type " + s.typeString(index)
	}
	if x < 0 || int(x) < 0 || int(x) > cap {
		return 0, "index out of range: " + strconv.FormatInt(x, 10)
	}
	return int(x), ""
}

// index returns the result of indexing its first argument by the
// following arguments. Thus "index x 1 2 3" is, in Go syntax,
// x[1][2][3]. Each indexed item must be a map, slice, or array.
func (s mut[state[a]]) index(args view[tval]) (tval, string) {
	item := s.indirectInterface(&args[0])
	if !item.valid() {
		return invalid(), "index of untyped nil"
	}
	for i := 1; i < len(args); i++ {
		index := s.indirectInterface(&args[i])
		it, isNil := s.indirect(&item)
		if isNil {
			return invalid(), "index of nil pointer"
		}
		item = it
		switch s.kind(&item) {
		case reflect.Array, reflect.Slice, reflect.String:
			l := reflect.ValueOf(reach(s.data, &s.owned, &item)).Len()
			x, msg := s.indexArg(&index, l)
			if msg != "" {
				return invalid(), msg
			}
			if x == l {
				return invalid(), "index out of range: " + strconv.Itoa(x)
			}
			switch s.kind(&item) {
			case reflect.String:
				b := reflect.ValueOf(reach(s.data, &s.owned, &item)).String()[x]
				item = s.own(b)
			case reflect.Slice:
				item = item.step(pSlice, x)
			default:
				item = item.step(pIndex, x)
			}
		case reflect.Map:
			pos := -2
			if index.valid() {
				pos = mapPos(reach(s.data, &s.owned, &item), reach(s.data, &s.owned, &index))
			}
			if pos == -2 {
				kt := reflect.ValueOf(reach(s.data, &s.owned, &item)).Type().Key().String()
				if !index.valid() {
					return invalid(), "value is nil; should be of type " + kt
				}
				return invalid(), "value has type " + s.typeString(&index) + "; should be " + kt
			}
			if pos >= 0 {
				item = item.step(pMapVal, pos)
			} else {
				item = s.zeroElem(&item)
			}
		case reflect.Invalid:
			return invalid(), "index of untyped nil"
		default:
			return invalid(), "can't index item of type " + s.typeString(&item)
		}
	}
	return item, ""
}

// slice returns the result of slicing its first argument by the
// remaining arguments (GBC: strings only).
func (s mut[state[a]]) slice(args view[tval]) (tval, string) {
	item := s.indirectInterface(&args[0])
	if !item.valid() {
		return invalid(), "slice of untyped nil"
	}
	if len(args) > 4 {
		return invalid(), "too many slice indexes: " + strconv.Itoa(len(args)-1)
	}
	it, isNil := s.indirect(&item)
	if isNil {
		return invalid(), "slice of nil pointer"
	}
	item = it
	switch s.kind(&item) {
	case reflect.String:
		if len(args) == 4 {
			return invalid(), "cannot 3-index slice a string"
		}
	case reflect.Array, reflect.Slice:
		return invalid(), "slicing a slice or array is not supported (GBC: a template value cannot hold a subslice)"
	default:
		return invalid(), "can't slice item of type " + s.typeString(&item)
	}
	str := reflect.ValueOf(reach(s.data, &s.owned, &item)).String()
	idx := [2]int{0, len(str)}
	for i := 1; i < len(args); i++ {
		x, msg := s.indexArg(&args[i], len(str))
		if msg != "" {
			return invalid(), msg
		}
		idx[i-1] = x
	}
	if idx[0] > idx[1] {
		return invalid(), "invalid slice index: " + strconv.Itoa(idx[0]) + " > " + strconv.Itoa(idx[1])
	}
	return s.own(str[idx[0]:idx[1]]), ""
}

// Comparison kinds.
const (
	invalidKind = 0
	boolKind    = 1
	intKind     = 3
	floatKind   = 4
	stringKind  = 5
	uintKind    = 6
)

func basicKind(k reflect.Kind) int {
	switch k {
	case reflect.Bool:
		return boolKind
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return intKind
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return uintKind
	case reflect.Float32, reflect.Float64:
		return floatKind
	case reflect.String:
		return stringKind
	}
	return invalidKind
}

// eq evaluates the comparison a == b || a == c || ...
func (s ref[state[a]]) eq(arg1 ref[tval], arg2 view[tval]) (bool, string) {
	x := s.indirectInterface(arg1)
	if len(arg2) == 0 {
		return false, "missing argument for comparison"
	}
	k1 := basicKind(s.kind(&x))
	var none any
	for i := range arg2 {
		y := s.indirectInterface(&arg2[i])
		k2 := basicKind(s.kind(&y))
		truth := false
		if k1 != k2 {
			// Special case: Can compare integer values regardless of type's sign.
			switch {
			case k1 == intKind && k2 == uintKind:
				a1 := reflect.ValueOf(reach(s.data, &s.owned, &x)).Int()
				truth = a1 >= 0 && uint64(a1) == reflect.ValueOf(reach(s.data, &s.owned, &y)).Uint()
			case k1 == uintKind && k2 == intKind:
				a2 := reflect.ValueOf(reach(s.data, &s.owned, &y)).Int()
				truth = a2 >= 0 && reflect.ValueOf(reach(s.data, &s.owned, &x)).Uint() == uint64(a2)
			default:
				if x.valid() && y.valid() && s.kind(&x) != reflect.Invalid && s.kind(&y) != reflect.Invalid {
					return false, "incompatible types for comparison: " + s.typeString(&x) + " and " + s.typeString(&y)
				}
			}
		} else {
			switch k1 {
			case boolKind:
				truth = reflect.ValueOf(reach(s.data, &s.owned, &x)).Bool() == reflect.ValueOf(reach(s.data, &s.owned, &y)).Bool()
			case floatKind:
				truth = reflect.ValueOf(reach(s.data, &s.owned, &x)).Float() == reflect.ValueOf(reach(s.data, &s.owned, &y)).Float()
			case intKind:
				truth = reflect.ValueOf(reach(s.data, &s.owned, &x)).Int() == reflect.ValueOf(reach(s.data, &s.owned, &y)).Int()
			case stringKind:
				truth = reflect.ValueOf(reach(s.data, &s.owned, &x)).String() == reflect.ValueOf(reach(s.data, &s.owned, &y)).String()
			case uintKind:
				truth = reflect.ValueOf(reach(s.data, &s.owned, &x)).Uint() == reflect.ValueOf(reach(s.data, &s.owned, &y)).Uint()
			default:
				kx, ky := s.kind(&x), s.kind(&y)
				if kx != ky && kx != reflect.Invalid && ky != reflect.Invalid {
					return false, "non-comparable types " + s.sprintf1(&"%s", &x, &none) + ": " + s.typeString(&x) + ", " + s.typeString(&y) + ": " + s.sprintf1(&"%v", &y, &none)
				}
				n1, n2 := s.nilish(&x), s.nilish(&y)
				if n1 || n2 {
					truth = n1 == n2
				} else if s.goPtr(&x) || s.goPtr(&y) {
					truth = s.goPtr(&x) && s.goPtr(&y) // the data Go passed as a pointer
				} else {
					c := compareAny(reach(s.data, &s.owned, &x), reach(s.data, &s.owned, &y))
					if c < 0 {
						return false, "non-comparable type " + s.sprintf1(&"%s", &y, &none) + ": " + s.typeString(&y)
					}
					truth = c == 1
				}
			}
		}
		if truth {
			return true, ""
		}
	}
	return false, ""
}

// nilish is Go's isNil: invalid or a nil chan, func, interface, map,
// pointer or slice.
func (s ref[state[a]]) nilish(v ref[tval]) bool {
	switch s.kind(v) {
	case reflect.Invalid:
		return true
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return s.isNil(v)
	}
	return false
}

// lt evaluates the comparison a < b; compare derives le, gt and ge.
func (s ref[state[a]]) lt(arg1, arg2 ref[tval]) (bool, string) {
	x := s.indirectInterface(arg1)
	k1 := basicKind(s.kind(&x))
	if k1 == invalidKind {
		return false, "invalid type for comparison"
	}
	y := s.indirectInterface(arg2)
	k2 := basicKind(s.kind(&y))
	if k2 == invalidKind {
		return false, "invalid type for comparison"
	}
	if k1 != k2 {
		// Special case: Can compare integer values regardless of type's sign.
		switch {
		case k1 == intKind && k2 == uintKind:
			a1 := reflect.ValueOf(reach(s.data, &s.owned, &x)).Int()
			return a1 < 0 || uint64(a1) < reflect.ValueOf(reach(s.data, &s.owned, &y)).Uint(), ""
		case k1 == uintKind && k2 == intKind:
			a2 := reflect.ValueOf(reach(s.data, &s.owned, &y)).Int()
			return a2 >= 0 && reflect.ValueOf(reach(s.data, &s.owned, &x)).Uint() < uint64(a2), ""
		}
		return false, "incompatible types for comparison: " + s.typeString(&x) + " and " + s.typeString(&y)
	}
	switch k1 {
	case boolKind:
		return false, "invalid type for comparison"
	case floatKind:
		return reflect.ValueOf(reach(s.data, &s.owned, &x)).Float() < reflect.ValueOf(reach(s.data, &s.owned, &y)).Float(), ""
	case intKind:
		return reflect.ValueOf(reach(s.data, &s.owned, &x)).Int() < reflect.ValueOf(reach(s.data, &s.owned, &y)).Int(), ""
	case stringKind:
		return reflect.ValueOf(reach(s.data, &s.owned, &x)).String() < reflect.ValueOf(reach(s.data, &s.owned, &y)).String(), ""
	}
	return reflect.ValueOf(reach(s.data, &s.owned, &x)).Uint() < reflect.ValueOf(reach(s.data, &s.owned, &y)).Uint(), ""
}

func (s ref[state[a]]) compare(name ref[string], x, y ref[tval]) (bool, string) {
	less, msg := s.lt(x, y)
	if msg != "" {
		return false, msg
	}
	switch *name {
	case "lt":
		return less, ""
	case "ge":
		return !less, ""
	}
	// le, gt
	le := less
	if !less {
		ys := []tval{clone(*y)}
		eq, msg := s.eq(x, ys[:])
		if msg != "" {
			return false, msg
		}
		le = eq
	}
	if *name == "le" {
		return le, ""
	}
	return !le, ""
}

// sprint formats the values as fmt.Sprint (fmt.Sprintln with ln) does;
// with pv, each printable as Go's printableValue makes it (html, js and
// urlquery: pointers indirected, "<no value>" for nil).
func (s ref[state[a]]) sprint(args view[tval], ln, pv bool) string {
	var sb strings.Builder
	prevString := false
	for i := range args {
		isString := s.kind(&args[i]) == reflect.String
		str, ok := "", false
		if pv {
			str, ok = s.printable(&args[i])
			if ok {
				ind, _ := s.indirect(&args[i])
				isString = s.kind(&ind) == reflect.String || s.kind(&args[i]) == reflect.Invalid
			}
		}
		if !ok {
			str = s.fmtValue(&args[i])
		}
		// Add a space between two non-string arguments (always for Sprintln).
		if i > 0 && (ln || !isString && !prevString) {
			sb.WriteByte(' ')
		}
		add(mut(sb), str)
		prevString = isString
	}
	if ln {
		sb.WriteByte('\n')
	}
	return sb.String()
}

// fmtValue is fmt's %v of v: a builtin's argument as is (a pointer
// prints as &{...}).
func (s ref[state[a]]) fmtValue(v ref[tval]) string {
	if s.kind(v) == reflect.Invalid {
		return "<nil>"
	}
	return fmt.Sprint(asValue(reach(s.data, &s.owned, v), s.goPtr(v)))
}

// goPtr reports whether v is the data that Go passed as a pointer (fmt
// prints it as &{...}).
func (s ref[state[a]]) goPtr(v ref[tval]) bool {
	return v.root == rootData && len(v.path) == 0 && s.dataPtr
}

// sprintf formats the arguments args[1:] by the format args[0], one verb
// at a time (GBC: fmt.Sprintf takes a fixed list of borrowed arguments).
func (s ref[state[a]]) sprintf(args view[tval]) (string, string) {
	format := reflect.ValueOf(reach(s.data, &s.owned, &args[0])).String()
	chunks, nargs, bad := printfChunks(&format)
	if bad {
		return "", "explicit argument indexes are not supported in printf formats"
	}
	var sb strings.Builder
	next := 1
	var none any
	for c := range chunks {
		n := nargs[c]
		if next+n > len(args) {
			n = len(args) - next
		}
		switch n {
		case 0:
			add(mut(sb), fmt.Sprintf(chunks[c]))
		case 1:
			add(mut(sb), s.sprintf1(&chunks[c], &args[next], &none))
		case 2:
			if !args[next].valid() || !args[next+1].valid() {
				add(mut(sb), fmt.Sprintf(chunks[c], &none, &none))
			} else {
				add(mut(sb), fmt.Sprintf(chunks[c], asValue(reach(s.data, &s.owned, &args[next]), s.goPtr(&args[next])), asValue(reach(s.data, &s.owned, &args[next+1]), s.goPtr(&args[next+1]))))
			}
		default:
			if !args[next].valid() || !args[next+1].valid() || !args[next+2].valid() {
				add(mut(sb), fmt.Sprintf(chunks[c], &none, &none, &none))
			} else {
				add(mut(sb), fmt.Sprintf(chunks[c], asValue(reach(s.data, &s.owned, &args[next]), s.goPtr(&args[next])), asValue(reach(s.data, &s.owned, &args[next+1]), s.goPtr(&args[next+1])), asValue(reach(s.data, &s.owned, &args[next+2]), s.goPtr(&args[next+2]))))
			}
		}
		next += n
	}
	if next < len(args) {
		sb.WriteString(&"%!(EXTRA ")
		for i := next; i < len(args); i++ {
			if i > next {
				sb.WriteString(&", ")
			}
			if s.kind(&args[i]) == reflect.Invalid {
				sb.WriteString(&"<nil>")
			} else {
				x := asValue(reach(s.data, &s.owned, &args[i]), s.goPtr(&args[i]))
				add(mut(sb), fmt.Sprintf("%T=%v", x, x))
			}
		}
		sb.WriteString(&")")
	}
	return sb.String(), ""
}

// sprintf1 formats one value by format f, which has one verb.
func (s ref[state[a]]) sprintf1(f ref[string], v ref[tval], none ref[any]) string {
	if s.kind(v) == reflect.Invalid {
		return fmt.Sprintf(*f, none)
	}
	return fmt.Sprintf(*f, asValue(reach(s.data, &s.owned, v), s.goPtr(v)))
}

func add(sb mut[strings.Builder], s string) { sb.WriteString(&s) }
