//go:build gbc

package slog

import (
	"bytes"
	"context"
	"encoding"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"sync/atomic"
	"time"
)

// A Leveler provides a [Level] value. Level and *LevelVar implement it.
// (GBC: Leveler is cloneable, 0039, so each handler keeps its own copy
// of HandlerOptions.Level: a Level is copied, a *LevelVar handle is
// cloned and still names the same variable.)
type Leveler interface {
	cloneable
	Level() Level
}

// Keys for the built-in attributes the text and JSON handlers write
// (and pass to HandlerOptions.ReplaceAttr).
const (
	// TimeKey is the key used by the built-in handlers for the time
	// when the log method is called. The associated Value is a
	// [time.Time].
	TimeKey = "time"
	// LevelKey is the key used by the built-in handlers for the level
	// of the log call. The associated value is a [Level].
	LevelKey = "level"
	// MessageKey is the key used by the built-in handlers for the
	// message of the log call. The associated value is a string.
	MessageKey = "msg"
	// SourceKey is the key used by the built-in handlers for the source
	// file and line of the log call. The associated value is a
	// *[Source].
	SourceKey = "source"
)

// ShareReplaceAttr makes a HandlerOptions.ReplaceAttr value of a
// thread-safe owning closure (GBC only: gbc translate writes it around
// the function a Go program gives ReplaceAttr). GBC (0078 decision 8):
// ReplaceAttr is a thread-safe owning closure (decision 3 (C)), because
// one handler serves every goroutine that logs, shared behind an arc by
// the handlers made with the options (which they borrow) and those
// WithAttrs and WithGroup derive. groups is borrowed for the call.
func ShareReplaceAttr(f *func(sync, groups view[string], a Attr) Attr) arc[*func(sync, groups view[string], a Attr) Attr] {
	return arc(f)
}

// LockedReplaceAttr makes a thread-safe owning closure of one that is
// not: each call holds the closure's own lock, so the handlers' calls
// are serialized (GBC only, 0078 decision 3 (C)'s fallback, which gbc
// translate writes for a Go ReplaceAttr function that changes what it
// captures, and lists in -explain). A ReplaceAttr that logs through a
// handler using it deadlocks.
func LockedReplaceAttr(f *func(groups view[string], a Attr) Attr) *func(sync, groups view[string], a Attr) Attr {
	m := mutex(f)
	return &func(groups view[string], a Attr) Attr {
		g := m.Lock()
		return (*g)(groups, a)
	}
}

// HandlerOptions are options for a TextHandler or JSONHandler; a nil
// *HandlerOptions means the defaults (level Info). Level is read for
// every record, so a *LevelVar changed later takes effect.
type HandlerOptions struct {
	// AddSource causes the handler to compute the source code position
	// of the log statement and add a SourceKey attribute to the output.
	// (GBC: the position of a logging call gbc translate sees, written
	// as a Source argument of the ...At form; other records have no
	// source, as Go's with a zero PC.)
	AddSource bool

	// Level reports the minimum record level that will be logged.
	Level Leveler

	// ReplaceAttr is called to rewrite each non-group attribute before
	// it is logged, as in Go (nil: none). GBC: a arc[*func(sync, groups view[string], a Attr) Attr].
	ReplaceAttr arc[*func(sync, groups view[string], a Attr) Attr]
}

// Source describes the location of a line of source code.
type Source struct {
	// Function is the package path-qualified function name containing
	// the source line.
	Function string `json:"function"`
	// File and Line are the file name and line number (1-based) of the
	// source line.
	File string `json:"file"`
	Line int    `json:"line"`
}

// group returns the non-zero fields of s as a group Value.
func (s ref[Source]) group() Value {
	var as []Attr
	if s.Function != "" {
		as = append(as, String(&"function", &s.Function))
	}
	if s.File != "" {
		as = append(as, String(&"file", &s.File))
	}
	if s.Line != 0 {
		as = append(as, Int(&"line", s.Line))
	}
	return groupValue(as)
}

// isEmpty reports whether s only contains zero fields.
func (s ref[Source]) isEmpty() bool {
	return s.Function == "" && s.File == "" && s.Line == 0
}

// handlerState is what a text or JSON handler knows besides its writer
// (Go's commonHandler without w and mu).
type handlerState struct {
	json        bool
	level       Level   // minimum level when lv is nil
	lv          Leveler // HandlerOptions.Level
	addSource   bool
	pre         []byte   // preformattedAttrs
	groupPrefix string   // text: the prefix of the groups in pre
	groups      []string // all groups started from WithGroup
	opened      int      // the number of groups opened in pre

	// ReplaceAttr (nil: none)
	rep arc[*func(sync, groups view[string], a Attr) Attr]
}

// minLevel is the handler's minimum level now.
func (h ref[handlerState]) minLevel() Level {
	if h.lv != nil {
		return h.lv.Level()
	}
	return h.level
}

func (h ref[handlerState]) enabled(level Level) bool { return level >= h.minLevel() }

func (h ref[handlerState]) clone() handlerState {
	var lv Leveler
	if h.lv != nil {
		lv = clone(h.lv)
	}
	var rep arc[*func(sync, groups view[string], a Attr) Attr]
	if h.rep != nil {
		rep = clone(h.rep)
	}
	return handlerState{json: h.json, level: h.level, lv: lv, addSource: h.addSource, rep: rep, pre: clone(h.pre), groupPrefix: clone(h.groupPrefix), groups: clone(h.groups), opened: h.opened}
}

func (h ref[handlerState]) attrSep() string {
	if h.json {
		return ","
	}
	return " "
}

// handleState is Go's handleState: one record (or WithAttrs's
// attributes) being formatted.
type handleState struct {
	buf    []byte
	sep    string   // separator to write before the next key
	prefix string   // text: the key prefix of the open groups
	groups []string // the open groups, given to ReplaceAttr (rep only)
}

// openGroups opens the groups WithGroup started that pre has not.
func (h ref[handlerState]) openGroups(s mut[handleState]) {
	for i := h.opened; i < len(h.groups); i++ {
		h.openGroup(s, &h.groups[i])
	}
}

// openGroup starts a group of attributes with the given name.
func (h ref[handlerState]) openGroup(s mut[handleState], name ref[string]) {
	if h.json {
		h.appendKey(s, name)
		s.buf = append(s.buf, '{')
		s.sep = ""
	} else {
		s.prefix += *name + "."
	}
	if h.rep != nil {
		s.groups = append(s.groups, clone(*name))
	}
}

// closeGroup ends the group with the given name.
func (h ref[handlerState]) closeGroup(s mut[handleState], name ref[string]) {
	if h.json {
		s.buf = append(s.buf, '}')
	} else {
		s.prefix = s.prefix[:len(s.prefix)-len(*name)-1]
	}
	s.sep = h.attrSep()
	if h.rep != nil {
		s.groups = slices.Delete(s.groups, len(s.groups)-1, len(s.groups))
	}
}

// appendAttrs appends the attributes and reports whether something was
// appended.
func (h ref[handlerState]) appendAttrs(s mut[handleState], as view[Attr]) bool {
	nonEmpty := false
	for i := 0; i < len(as); i++ {
		if h.appendAttr(s, clone(as[i])) {
			nonEmpty = true
		}
	}
	return nonEmpty
}

// appendAttr appends a's key and value, as Go's handleState.appendAttr:
// the value is resolved first (LogValuers run here, when a record is
// handled), ReplaceAttr rewrites it, empty attributes are left out, a
// *Source is written as file:line (text) or a group (JSON). It reports
// whether something was appended.
func (h ref[handlerState]) appendAttr(s mut[handleState], a Attr) bool {
	a.Value = a.Value.Resolve()
	if h.rep != nil && a.Value.kind != KindGroup {
		a = (*h.rep)(s.groups[:], a)
		a.Value = a.Value.Resolve()
	}
	if a.isEmpty() {
		return false
	}
	if a.Value.kind == KindAny {
		var nv Value
		src := false
		if p, ok := a.Value.Any().(*Source); ok {
			if (*p).isEmpty() {
				return false
			}
			src = true
			if h.json {
				nv = (*p).group()
			} else {
				fl := fmt.Sprintf("%s:%d", (*p).File, (*p).Line)
				nv = StringValue(&fl)
			}
		}
		if src {
			a.Value = nv
		}
	}
	if a.Value.kind == KindGroup {
		attrs := a.Value.group()
		if len(attrs) > 0 {
			pos := len(s.buf)
			if a.Key != "" {
				h.openGroup(s, &a.Key)
			}
			if !h.appendAttrs(s, attrs) {
				s.buf = slices.Delete(s.buf, pos, len(s.buf))
				return false
			}
			if a.Key != "" {
				h.closeGroup(s, &a.Key)
			}
		}
		return true
	}
	h.appendKey(s, &a.Key)
	if h.json {
		s.buf = appendJSONValue(take(s.buf), &a.Value)
	} else {
		s.buf = appendTextValue(take(s.buf), &a.Value)
	}
	return true
}

// appendKey appends the separator, the key (after the open groups'
// prefix) and = or :.
func (h ref[handlerState]) appendKey(s mut[handleState], key ref[string]) {
	s.buf = appendStr(take(s.buf), &s.sep)
	if len(s.prefix) > 0 {
		s.buf = appendTwoStrings(take(s.buf), h.json, &s.prefix, key)
	} else if h.json {
		s.buf = appendJSONString(take(s.buf), key)
	} else {
		s.buf = appendTextString(take(s.buf), key)
	}
	if h.json {
		s.buf = append(s.buf, ':')
	} else {
		s.buf = append(s.buf, '=')
	}
	s.sep = h.attrSep()
}

// appendTwoStrings appends x+y as one string, as Go's
// handleState.appendTwoStrings.
func appendTwoStrings(buf []byte, json bool, x ref[string], y ref[string]) []byte {
	if json {
		buf = append(buf, '"')
		buf = appendEscapedJSONString(buf, x)
		buf = appendEscapedJSONString(buf, y)
		return append(buf, '"')
	}
	if !needsQuoting(x) && !needsQuoting(y) {
		buf = appendStr(buf, x)
		return appendStr(buf, y)
	}
	xy := *x + *y
	q := strconv.Quote(&xy)
	return appendStr(buf, &q)
}

// appendString appends str as a value: quoted when the text handler
// needs it, always for JSON.
func (h ref[handlerState]) appendString(s mut[handleState], str ref[string]) {
	if h.json {
		s.buf = appendJSONString(take(s.buf), str)
	} else {
		s.buf = appendTextString(take(s.buf), str)
	}
}

// appendError appends err as Go's handlers do ("!ERROR:..." as a string).
func appendError(buf []byte, json bool, err ref[string]) []byte {
	s := "!ERROR:" + *err
	if json {
		return appendJSONString(buf, &s)
	}
	return appendTextString(buf, &s)
}

// appendTextValue appends v as Go's text handler does: a KindAny value
// through its MarshalText, quoted bytes for a []byte, else %+v.
func appendTextValue(buf []byte, v ref[Value]) []byte {
	switch v.kind {
	case KindString:
		return appendTextString(buf, &v.s)
	case KindTime:
		return appendRFC3339Millis(buf, &v.t)
	case KindAny:
		a := v.Any()
		if tm, ok := a.(encoding.TextMarshaler); ok {
			data, err := tm.MarshalText()
			if err != nil {
				e := err.Error()
				return appendError(buf, false, &e)
			}
			s := string(data)
			return appendTextString(buf, &s)
		}
		if bs, ok := a.([]byte); ok {
			s := string(*bs)
			q := strconv.Quote(&s)
			return appendStr(buf, &q)
		}
		s := fmt.Sprintf("%+v", a)
		return appendTextString(buf, &s)
	}
	return v.appendText(buf)
}

// appendJSONValue appends v as Go's JSON handler does: a KindAny value
// with json.Marshal (no HTML escaping), an error that is not a
// json.Marshaler as its message.
func appendJSONValue(buf []byte, v ref[Value]) []byte {
	switch v.kind {
	case KindString:
		return appendJSONString(buf, &v.s)
	case KindInt64:
		return strconv.AppendInt(buf, v.n, 10)
	case KindUint64:
		return strconv.AppendUint(buf, v.u, 10)
	case KindFloat64:
		return appendJSONFloat(buf, v.f)
	case KindBool:
		return append(buf, strconv.FormatBool(v.n == 1)...)
	case KindDuration:
		return strconv.AppendInt(buf, v.n, 10)
	case KindTime:
		buf = append(buf, '"')
		s := v.t.Format(&time.RFC3339Nano)
		buf = appendStr(buf, &s)
		return append(buf, '"')
	}
	a := v.Any()
	_, jm := a.(json.Marshaler)
	if err, ok := a.(error); ok && !jm {
		s := err.Error()
		return appendJSONString(buf, &s)
	}
	b, err := json.Marshal(a)
	if err != nil {
		e := err.Error()
		return appendError(buf, true, &e)
	}
	return append(buf, unescapeHTML(b[:])...)
}

// unescapeHTML undoes json's <, > and & escapes (a
// backslash in the output always starts an escape).
func unescapeHTML(b view[byte]) []byte {
	var out []byte
	for i := 0; i < len(b); i++ {
		c := b[i]
		if c != '\\' || i+1 >= len(b) {
			out = append(out, c)
			continue
		}
		if b[i+1] == 'u' && i+5 < len(b) && b[i+2] == '0' && b[i+3] == '0' {
			h := string(b[i+4 : i+6])
			switch h {
			case "3c":
				out = append(out, '<')
				i += 5
				continue
			case "3e":
				out = append(out, '>')
				i += 5
				continue
			case "26":
				out = append(out, '&')
				i += 5
				continue
			}
		}
		out = append(out, c, b[i+1])
		i++
	}
	return out
}

// withAttrs returns the state of h.WithAttrs(as), Go's
// commonHandler.withAttrs: the attributes are formatted once, here.
func (h ref[handlerState]) withAttrs(as view[Attr]) handlerState {
	c := h.clone()
	empty := 0
	for i := 0; i < len(as); i++ {
		if as[i].Value.isEmptyGroup() {
			empty++
		}
	}
	if empty == len(as) {
		return c
	}
	s := c.newHandleState(take(c.pre), &"")
	s.prefix = clone(c.groupPrefix)
	if n := len(s.buf); n > 0 {
		s.sep = c.attrSep()
		if c.json && s.buf[n-1] == '{' {
			s.sep = ""
		}
	}
	pos := len(s.buf)
	c.openGroups(mut(s))
	if !c.appendAttrs(mut(s), as) {
		s.buf = slices.Delete(s.buf, pos, len(s.buf))
	} else {
		c.groupPrefix = clone(s.prefix)
		c.opened = len(c.groups)
	}
	c.pre = take(s.buf)
	return c
}

// withGroup returns the state of h.WithGroup(name).
func (h ref[handlerState]) withGroup(name ref[string]) handlerState {
	c := h.clone()
	c.groups = append(c.groups, clone(*name))
	return c
}

// newHandleState starts formatting into buf; with ReplaceAttr the
// groups already opened in pre are open.
func (h ref[handlerState]) newHandleState(buf []byte, sep ref[string]) handleState {
	s := handleState{buf: buf, sep: clone(*sep)}
	if h.rep != nil {
		for i := 0; i < h.opened; i++ {
			s.groups = append(s.groups, clone(h.groups[i]))
		}
	}
	return s
}

// appendNonBuiltIns appends the attributes WithAttrs formatted and the
// record's, in the groups WithGroup started, as Go's.
func (h ref[handlerState]) appendNonBuiltIns(s mut[handleState], r ref[Record]) {
	if len(h.pre) > 0 {
		s.buf = appendStr(take(s.buf), &s.sep)
		s.buf = append(s.buf, h.pre...)
		s.sep = h.attrSep()
		if h.json && h.pre[len(h.pre)-1] == '{' {
			s.sep = ""
		}
	}
	opened := h.opened
	if len(r.attrs) > 0 {
		s.prefix += h.groupPrefix
		pos := len(s.buf)
		h.openGroups(s)
		opened = len(h.groups)
		empty := true
		for i := 0; i < len(r.attrs); i++ {
			if h.appendAttr(s, clone(r.attrs[i])) {
				empty = false
			}
		}
		if empty {
			s.buf = slices.Delete(s.buf, pos, len(s.buf))
			opened = h.opened
		}
	}
	if h.json {
		for i := 0; i < opened; i++ {
			s.buf = append(s.buf, '}')
		}
		s.buf = append(s.buf, '}')
	}
}

// format returns one record of a text or JSON handler, newline-
// terminated, as Go's commonHandler.handle.
func (h ref[handlerState]) format(r ref[Record]) []byte {
	var s handleState
	if h.json {
		s.buf = append(s.buf, '{')
	}
	// the built-in attributes are in no group
	if !r.Time.IsZero() {
		t := r.Time.Round(0)
		if h.rep == nil {
			h.appendKey(mut(s), &TimeKey)
			if h.json {
				s.buf = append(s.buf, '"')
				ts := t.Format(&time.RFC3339Nano)
				s.buf = appendStr(take(s.buf), &ts)
				s.buf = append(s.buf, '"')
			} else {
				s.buf = appendRFC3339Millis(s.buf, &t)
			}
		} else {
			h.appendAttr(mut(s), Time(&TimeKey, t))
		}
	}
	if h.rep == nil {
		h.appendKey(mut(s), &LevelKey)
		ls := r.Level.String()
		h.appendString(mut(s), &ls)
	} else {
		h.appendAttr(mut(s), Any(&LevelKey, r.Level))
	}
	if h.addSource {
		src := r.Source()
		if src == nil {
			src = new(Source{})
		}
		h.appendAttr(mut(s), Any(&SourceKey, src))
	}
	if h.rep == nil {
		h.appendKey(mut(s), &MessageKey)
		h.appendString(mut(s), &r.Message)
	} else {
		h.appendAttr(mut(s), String(&MessageKey, &r.Message))
	}
	if h.rep != nil {
		for i := 0; i < h.opened; i++ {
			s.groups = append(s.groups, clone(h.groups[i]))
		}
	}
	h.appendNonBuiltIns(mut(s), r)
	return append(s.buf, '\n')
}

// formatDefault returns one record of the default handler: Go's
// defaultHandler.Handle ("INFO msg k=v", before log's header), without
// the newline log adds.
func (h ref[handlerState]) formatDefault(r ref[Record]) []byte {
	var s handleState
	ls := r.Level.String()
	s.buf = appendStr(take(s.buf), &ls)
	s.buf = append(s.buf, ' ')
	s.buf = appendStr(take(s.buf), &r.Message)
	s.sep = " "
	h.appendNonBuiltIns(mut(s), r)
	return take(s.buf)
}

// A Handler handles log records produced by a Logger.
//
// GBC (M99 T11, docs/design/0078-os-net-http-slog-coverage.md decision
// 6 (a)): every method takes a shared receiver, because one handler
// serves every goroutine that logs (a handler whose state changes keeps
// it behind a mutex); Handle owns its Record, and WithAttrs owns its
// attributes.
type Handler interface {
	// Enabled reports whether the handler handles records at the given
	// level.
	Enabled(ctx ref[context.Context], level Level) bool
	// Handle handles the Record. It is called only if Enabled returned
	// true.
	Handle(ctx ref[context.Context], r Record) error
	// WithAttrs returns a new Handler whose attributes consist of both
	// the receiver's attributes and the arguments.
	WithAttrs(attrs []Attr) Handler
	// WithGroup returns a new Handler with the given group appended to
	// the receiver's existing groups.
	WithGroup(name ref[string]) Handler
}

// A Record holds information about a log event. (GBC: its attributes
// are owned, so a Record kept past Handle stays valid; Clone is still
// provided.)
type Record struct {
	// The time at which the output method (Log, Info, etc.) was called.
	Time time.Time
	// The log message.
	Message string
	// The level of the event.
	Level Level
	// The program counter at the time the record was constructed (0:
	// unknown). GBC: an index into the call-site table of runtime.Caller
	// (0072 decision 11): the logging call's site when gbc translate saw
	// the call (the ...At forms), else 0.
	PC uintptr

	attrs []Attr
}

// NewRecord creates a Record from the given arguments. Use
// Record.AddAttrs to add attributes to the Record.
func NewRecord(t time.Time, level Level, msg ref[string], pc uintptr) Record {
	return Record{Time: t, Message: clone(*msg), Level: level, PC: pc}
}

// Source returns a new Source for the log event using r's PC, or nil
// if the PC is zero.
func (r ref[Record] /*gbc:value*/) Source() *Source {
	if r.PC == 0 {
		return nil
	}
	f := runtime.FuncForPC(r.PC)
	if f == nil {
		return new(Source{})
	}
	file, line := f.FileLine(r.PC)
	return new(Source{Function: f.Name(), File: file, Line: line})
}

// Clone returns a copy of the record with no shared state.
func (r ref[Record] /*gbc:value*/) Clone() Record {
	return Record{Time: r.Time, Message: clone(r.Message), Level: r.Level, PC: r.PC, attrs: clone(r.attrs)}
}

// NumAttrs returns the number of attributes in the Record.
func (r ref[Record] /*gbc:value*/) NumAttrs() int { return len(r.attrs) }

// Attrs calls f on each Attr in the Record. Iteration stops if f
// returns false. (GBC: f borrows each Attr.)
func (r ref[Record] /*gbc:value*/) Attrs(f func(a ref[Attr]) bool) {
	for i := 0; i < len(r.attrs); i++ {
		if !f(&r.attrs[i]) {
			return
		}
	}
}

// AddAttrs appends the given Attrs to the Record's list of Attrs. It
// omits empty groups.
func (r mut[Record]) AddAttrs(attrs ...Attr) {
	for i := 0; i < len(attrs); i++ {
		if !attrs[i].Value.isEmptyGroup() {
			r.attrs = append(r.attrs, clone(attrs[i]))
		}
	}
}

// Add converts the args to Attrs as described in Logger.Log, then
// appends the Attrs to the Record's list of Attrs. It omits empty
// groups.
func (r mut[Record]) Add(args []any) {
	as := argsToAttrs(args)
	for i := 0; i < len(as); i++ {
		if !as[i].Value.isEmptyGroup() {
			r.attrs = append(r.attrs, take(as[i]))
		}
	}
}

// newHandlerState is the state of a new text or JSON handler.
func newHandlerState(opts ref[HandlerOptions, nil], json bool) handlerState {
	st := handlerState{json: json, level: LevelInfo}
	if opts != nil {
		if opts.Level != nil {
			st.lv = clone(opts.Level)
		}
		st.addSource = opts.AddSource
		if opts.ReplaceAttr != nil {
			st.rep = clone(opts.ReplaceAttr)
		}
	}
	return st
}

// commonHandler is an owning text or JSON handler: the writer is shared
// with the handlers WithAttrs and WithGroup derive (Go's commonHandler
// shares w and its mutex), each Write under the writer's lock.
type commonHandler struct {
	w  arc[mutex[io.Writer]]
	st handlerState
}

func newCommonHandler(w io.Writer, opts ref[HandlerOptions, nil], json bool) commonHandler {
	return commonHandler{w: arc(mutex(w)), st: newHandlerState(opts, json)}
}

// handle formats r and writes it, one Write call per record.
func (h ref[commonHandler]) handle(r ref[Record]) error {
	b := h.st.format(r)
	g := h.w.Lock()
	_, err := g.Write(b[:])
	return err
}

func (h ref[commonHandler]) withAttrs(attrs ref[[]Attr]) commonHandler {
	return commonHandler{w: clone(h.w), st: h.st.withAttrs((*attrs)[:])}
}

func (h ref[commonHandler]) withGroup(name ref[string]) commonHandler {
	return commonHandler{w: clone(h.w), st: h.st.withGroup(name)}
}

// TextHandler is a Handler that writes Records to an io.Writer as a
// sequence of key=value pairs separated by spaces and followed by a
// newline.
//
// GBC (0078 decision 6 (a)): *TextHandler is a handle (//gbc:shared
// arc) over a handler that owns its writer (os.Stdout, os.Stderr, a
// file, an owned io.Writer); a handler over a writer the program keeps
// using (&buf) is a BorrowingHandler, which is not a Handler value.
// os.Stdout and os.Stderr are given as os.CopyStdFile handles.
//
//gbc:shared arc
type TextHandler struct {
	c commonHandler
}

// NewTextHandler creates a TextHandler that writes to w, using the
// given options. If opts is nil, the default options are used.
func NewTextHandler(w io.Writer, opts ref[HandlerOptions, nil]) arc[TextHandler] {
	return arc(TextHandler{c: newCommonHandler(w, opts, false)})
}

// Enabled reports whether the handler handles records at the given
// level.
func (h ref[TextHandler]) Enabled(ctx ref[context.Context], level Level) bool {
	return h.c.st.enabled(level)
}

// Handle formats its argument Record as a single line of space-separated
// key=value items.
func (h ref[TextHandler]) Handle(ctx ref[context.Context], r Record) error {
	return h.c.handle(&r)
}

// WithAttrs returns a new TextHandler whose attributes consists of h's
// attributes followed by attrs.
func (h ref[TextHandler]) WithAttrs(attrs []Attr) Handler {
	return arc(TextHandler{c: h.c.withAttrs(&attrs)})
}

// WithGroup returns a new TextHandler that puts the attributes that
// follow in the group name.
func (h ref[TextHandler]) WithGroup(name ref[string]) Handler {
	return arc(TextHandler{c: h.c.withGroup(name)})
}

// JSONHandler is a Handler that writes Records to an io.Writer as
// line-delimited JSON objects. (GBC: as TextHandler, a //gbc:shared arc
// handle over a handler that owns its writer.)
//
//gbc:shared arc
type JSONHandler struct {
	c commonHandler
}

// NewJSONHandler creates a JSONHandler that writes to w, using the
// given options. If opts is nil, the default options are used.
func NewJSONHandler(w io.Writer, opts ref[HandlerOptions, nil]) arc[JSONHandler] {
	return arc(JSONHandler{c: newCommonHandler(w, opts, true)})
}

// Enabled reports whether the handler handles records at the given
// level.
func (h ref[JSONHandler]) Enabled(ctx ref[context.Context], level Level) bool {
	return h.c.st.enabled(level)
}

// Handle formats its argument Record as a JSON object on a single line.
func (h ref[JSONHandler]) Handle(ctx ref[context.Context], r Record) error {
	return h.c.handle(&r)
}

// WithAttrs returns a new JSONHandler whose attributes consists of h's
// attributes followed by attrs.
func (h ref[JSONHandler]) WithAttrs(attrs []Attr) Handler {
	return arc(JSONHandler{c: h.c.withAttrs(&attrs)})
}

// WithGroup returns a new JSONHandler that puts the attributes that
// follow in the group name.
func (h ref[JSONHandler]) WithGroup(name ref[string]) Handler {
	return arc(JSONHandler{c: h.c.withGroup(name)})
}

// A BorrowingHandler is a text or JSON handler writing to a borrowed
// io.Writer (GBC only, 0078 decision 6 (a): Go's NewTextHandler(&buf,
// opts) and NewJSONHandler(&buf, opts) when the program keeps using
// buf, a bytes.Buffer, as exec.Lend). It is not a Handler value:
// slog.New of it is NewBorrowing, a Logger that borrows the buffer too.
type BorrowingHandler[a lifetime] struct {
	w  ref[bytes.Buffer, a]
	st handlerState
}

// NewBorrowingTextHandler is NewTextHandler for a borrowed writer.
func NewBorrowingTextHandler[a lifetime](w ref[bytes.Buffer, a], opts ref[HandlerOptions, nil]) BorrowingHandler[a] {
	return BorrowingHandler[a]{w: w, st: newHandlerState(opts, false)}
}

// NewBorrowingJSONHandler is NewJSONHandler for a borrowed writer.
func NewBorrowingJSONHandler[a lifetime](w ref[bytes.Buffer, a], opts ref[HandlerOptions, nil]) BorrowingHandler[a] {
	return BorrowingHandler[a]{w: w, st: newHandlerState(opts, true)}
}

// Enabled reports whether h handles records at the given level.
func (h ref[BorrowingHandler[a]]) Enabled(ctx ref[context.Context], level Level) bool {
	return h.st.enabled(level)
}

// Handle writes r, one Write call per record.
func (h ref[BorrowingHandler[a]]) Handle(ctx ref[context.Context], r Record) error {
	b := h.st.format(&r)
	_, err := h.w.Write(b[:])
	return err
}

// WithAttrs returns a handler whose records also have the attributes
// attrs.
func (h ref[BorrowingHandler[a]]) WithAttrs(attrs []Attr) BorrowingHandler[a] {
	return BorrowingHandler[a]{w: h.w, st: h.st.withAttrs(attrs[:])}
}

// WithGroup returns a handler that puts the attributes that follow in
// the group name.
func (h ref[BorrowingHandler[a]]) WithGroup(name ref[string]) BorrowingHandler[a] {
	return BorrowingHandler[a]{w: h.w, st: h.st.withGroup(name)}
}

// MultiHandler is a Handler that invokes all the given Handlers. Its
// Enabled method reports whether any of the handlers' Enabled methods
// return true. Its Handle, WithAttrs and WithGroup methods call the
// corresponding method on each of the enabled handlers. (GBC:
// *MultiHandler is a //gbc:shared arc handle owning its handlers.)
//
//gbc:shared arc
type MultiHandler struct {
	multi []Handler
}

// NewMultiHandler creates a MultiHandler with the given Handlers.
func NewMultiHandler(handlers []Handler) arc[MultiHandler] {
	return arc(MultiHandler{multi: handlers})
}

// Enabled reports whether any of the handlers is enabled at level l.
func (h ref[MultiHandler]) Enabled(ctx ref[context.Context], l Level) bool {
	for i := 0; i < len(h.multi); i++ {
		if h.multi[i].Enabled(ctx, l) {
			return true
		}
	}
	return false
}

// Handle calls Handle on each enabled handler with a clone of r and
// joins their errors.
func (h ref[MultiHandler]) Handle(ctx ref[context.Context], r Record) error {
	var errs []error
	for i := 0; i < len(h.multi); i++ {
		if h.multi[i].Enabled(ctx, r.Level) {
			if err := h.multi[i].Handle(ctx, r.Clone()); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if len(errs) == 0 {
		return nil
	}
	return new(joinError{errs: errs})
}

// WithAttrs returns a MultiHandler of each handler's WithAttrs(attrs).
func (h ref[MultiHandler]) WithAttrs(attrs []Attr) Handler {
	var hs []Handler
	for i := 0; i < len(h.multi); i++ {
		hs = append(hs, h.multi[i].WithAttrs(clone(attrs)))
	}
	return arc(MultiHandler{multi: hs})
}

// WithGroup returns a MultiHandler of each handler's WithGroup(name).
func (h ref[MultiHandler]) WithGroup(name ref[string]) Handler {
	var hs []Handler
	for i := 0; i < len(h.multi); i++ {
		hs = append(hs, h.multi[i].WithGroup(name))
	}
	return arc(MultiHandler{multi: hs})
}

// joinError is MultiHandler.Handle's error: Go's errors.Join text (the
// messages, one per line); GBC's errors.Is does not look inside it
// (errors.Join is not provided, 0028).
type joinError struct {
	errs []error
}

func (e ref[joinError]) Error() string {
	s := ""
	for i := 0; i < len(e.errs); i++ {
		if i > 0 {
			s += "\n"
		}
		s += e.errs[i].Error()
	}
	return s
}

// A Logger records structured information about each call to its Log,
// Debug, Info, Warn and Error methods through its handler.
//
// GBC (0078 decision 6 (a)): a Logger holds a Handler (New) behind an
// arc, so copies of the Logger, and the goroutines given one, log through
// the same handler, as Go's *Logger; or (NewBorrowing) a BorrowingHandler
// over a local bytes.Buffer, which it borrows for a.
type Logger[a lifetime] struct {
	h arc[Handler]        // the handler (New), or nil
	b BorrowingHandler[a] // the borrowing handler (NewBorrowing), when h is nil
}

// noBuffer is the unused buffer of a Logger that holds a Handler.
var noBuffer bytes.Buffer

// noHandler is a Logger's unused BorrowingHandler when it holds a
// Handler: it borrows noBuffer, which is never written.
func noHandler[a lifetime]() BorrowingHandler[a] {
	return BorrowingHandler[a]{w: &noBuffer}
}

// New creates a new Logger with the given non-nil Handler.
func New[a lifetime](h Handler) Logger[a] {
	if h == nil {
		panic("nil Handler")
	}
	return Logger[a]{h: arc(h), b: noHandler()}
}

// NewBorrowing creates a Logger over a BorrowingHandler (GBC only: Go's
// slog.New(slog.NewTextHandler(&buf, opts)), buf a bytes.Buffer).
func NewBorrowing[a lifetime](h BorrowingHandler[a]) Logger[a] {
	return Logger[a]{b: h}
}

// Handler returns l's Handler. (GBC: a borrow of it. A Logger over a
// BorrowingHandler has no Handler value: Handler panics.)
func (l ref[Logger[a]]) Handler() ref[Handler] {
	if l.h == nil {
		panic("slog: Logger.Handler of a logger whose handler borrows its writer (a BorrowingHandler is not a slog.Handler value)")
	}
	return &*l.h
}

// With returns a Logger that includes the given attributes in each
// output operation. Arguments are converted to attributes as if by
// Logger.Log.
func (l ref[Logger[a]]) With(args []any) Logger[a] {
	if len(args) == 0 {
		return l.copy()
	}
	as := argsToAttrs(args)
	if l.h != nil {
		return Logger[a]{h: arc(l.h.WithAttrs(as)), b: noHandler()}
	}
	return Logger[a]{b: l.b.WithAttrs(as)}
}

// WithGroup returns a Logger that starts a group, if name is non-empty.
func (l ref[Logger[a]]) WithGroup(name ref[string]) Logger[a] {
	if *name == "" {
		return l.copy()
	}
	if l.h != nil {
		return Logger[a]{h: arc(l.h.WithGroup(name)), b: noHandler()}
	}
	return Logger[a]{b: l.b.WithGroup(name)}
}

// copy returns a Logger with l's handler.
func (l ref[Logger[a]]) copy() Logger[a] {
	if l.h != nil {
		return Logger[a]{h: clone(l.h), b: noHandler()}
	}
	return Logger[a]{b: BorrowingHandler[a]{w: l.b.w, st: l.b.st.clone()}}
}

// handle passes r to l's handler; its error is dropped, as Go's.
func (l ref[Logger[a]]) handle(ctx ref[context.Context], r Record) {
	if l.h != nil {
		l.h.Handle(ctx, r)
		return
	}
	l.b.Handle(ctx, r)
}

// Enabled reports whether l emits log records at the given context and
// level.
func (l ref[Logger[a]]) Enabled(ctx ref[context.Context], level Level) bool {
	if l.h != nil {
		return l.h.Enabled(ctx, level)
	}
	return l.b.Enabled(ctx, level)
}

// sitePC is the pc of a logging call's site (0: none): the site is
// registered in runtime's call-site table, which FuncForPC and
// Record.Source read.
func sitePC(src Source) uintptr {
	if src.Line == 0 {
		return 0
	}
	pc, _, _, _ := runtime.CallerSite(take(src.Function), take(src.File), src.Line)
	return pc
}

// log handles a record if its level is enabled: the arguments become
// attributes (and LogValuers run) only then, as in Go. The handler's
// error is dropped, as Go's.
func (l ref[Logger[a]]) log(ctx ref[context.Context], level Level, msg ref[string], args []any, src Source) {
	if !l.Enabled(ctx, level) {
		return
	}
	r := NewRecord(time.Now(), level, msg, sitePC(src))
	r.Add(args)
	l.handle(ctx, r)
}

// logAttrs is log for attributes.
func (l ref[Logger[a]]) logAttrs(ctx ref[context.Context], level Level, msg ref[string], attrs view[Attr], src Source) {
	if !l.Enabled(ctx, level) {
		return
	}
	r := NewRecord(time.Now(), level, msg, sitePC(src))
	r.AddAttrs(attrs...)
	l.handle(ctx, r)
}

// Log emits a log record with the current time and the given level and
// message.
func (l ref[Logger[a]]) Log(ctx ref[context.Context], level Level, msg ref[string], args []any) {
	l.log(ctx, level, msg, args, Source{})
}

// LogAttrs is a more efficient version of Logger.Log that accepts only
// Attrs.
func (l ref[Logger[a]]) LogAttrs(ctx ref[context.Context], level Level, msg ref[string], attrs ...Attr) {
	l.logAttrs(ctx, level, msg, attrs, Source{})
}

// LogAt and the other ...At forms are GBC only (0078 decision 8): the
// logging call with its source position, which gbc translate passes
// for each logging call it sees (Record.PC, Record.Source, AddSource).

// LogAt is Log at src.
func (l ref[Logger[a]]) LogAt(src Source, ctx ref[context.Context], level Level, msg ref[string], args []any) {
	l.log(ctx, level, msg, args, src)
}

// LogAttrsAt is LogAttrs at src.
func (l ref[Logger[a]]) LogAttrsAt(src Source, ctx ref[context.Context], level Level, msg ref[string], attrs ...Attr) {
	l.logAttrs(ctx, level, msg, attrs, src)
}

// Debug logs at LevelDebug.
func (l ref[Logger[a]]) Debug(msg ref[string], args []any) {
	ctx := context.Background()
	l.log(&ctx, LevelDebug, msg, args, Source{})
}

// DebugContext logs at LevelDebug with the given context.
func (l ref[Logger[a]]) DebugContext(ctx ref[context.Context], msg ref[string], args []any) {
	l.log(ctx, LevelDebug, msg, args, Source{})
}

// DebugAt is Debug at src.
func (l ref[Logger[a]]) DebugAt(src Source, msg ref[string], args []any) {
	ctx := context.Background()
	l.log(&ctx, LevelDebug, msg, args, src)
}

// DebugContextAt is DebugContext at src.
func (l ref[Logger[a]]) DebugContextAt(src Source, ctx ref[context.Context], msg ref[string], args []any) {
	l.log(ctx, LevelDebug, msg, args, src)
}

// Info logs at LevelInfo.
func (l ref[Logger[a]]) Info(msg ref[string], args []any) {
	ctx := context.Background()
	l.log(&ctx, LevelInfo, msg, args, Source{})
}

// InfoContext logs at LevelInfo with the given context.
func (l ref[Logger[a]]) InfoContext(ctx ref[context.Context], msg ref[string], args []any) {
	l.log(ctx, LevelInfo, msg, args, Source{})
}

// InfoAt is Info at src.
func (l ref[Logger[a]]) InfoAt(src Source, msg ref[string], args []any) {
	ctx := context.Background()
	l.log(&ctx, LevelInfo, msg, args, src)
}

// InfoContextAt is InfoContext at src.
func (l ref[Logger[a]]) InfoContextAt(src Source, ctx ref[context.Context], msg ref[string], args []any) {
	l.log(ctx, LevelInfo, msg, args, src)
}

// Warn logs at LevelWarn.
func (l ref[Logger[a]]) Warn(msg ref[string], args []any) {
	ctx := context.Background()
	l.log(&ctx, LevelWarn, msg, args, Source{})
}

// WarnContext logs at LevelWarn with the given context.
func (l ref[Logger[a]]) WarnContext(ctx ref[context.Context], msg ref[string], args []any) {
	l.log(ctx, LevelWarn, msg, args, Source{})
}

// WarnAt is Warn at src.
func (l ref[Logger[a]]) WarnAt(src Source, msg ref[string], args []any) {
	ctx := context.Background()
	l.log(&ctx, LevelWarn, msg, args, src)
}

// WarnContextAt is WarnContext at src.
func (l ref[Logger[a]]) WarnContextAt(src Source, ctx ref[context.Context], msg ref[string], args []any) {
	l.log(ctx, LevelWarn, msg, args, src)
}

// Error logs at LevelError.
func (l ref[Logger[a]]) Error(msg ref[string], args []any) {
	ctx := context.Background()
	l.log(&ctx, LevelError, msg, args, Source{})
}

// ErrorContext logs at LevelError with the given context.
func (l ref[Logger[a]]) ErrorContext(ctx ref[context.Context], msg ref[string], args []any) {
	l.log(ctx, LevelError, msg, args, Source{})
}

// ErrorAt is Error at src.
func (l ref[Logger[a]]) ErrorAt(src Source, msg ref[string], args []any) {
	ctx := context.Background()
	l.log(&ctx, LevelError, msg, args, src)
}

// ErrorContextAt is ErrorContext at src.
func (l ref[Logger[a]]) ErrorContextAt(src Source, ctx ref[context.Context], msg ref[string], args []any) {
	l.log(ctx, LevelError, msg, args, src)
}

// The default logger (0078 decision 8): its handler, behind a lock (a
// package-level variable holding no borrow, 0013; it is never
// reassigned, SetDefault replaces what it holds). At first it is the
// default handler, which writes through the log package's standard
// logger ("2009/11/10 23:00:00 INFO msg k=v").
var defaultLogger = mutex(newDefaultLogger())

func newDefaultLogger() arc[Handler] {
	var h Handler = arc(defaultHandler{st: handlerState{level: LevelInfo}})
	return arc(h)
}

// logLoggerLevel is SetLogLoggerLevel's level: the default handler's
// minimum level, and after SetDefault the level of the log package's
// entries.
var logLoggerLevel atomic.Int64

// defaultHandler is Go's defaultHandler: text attributes after the level
// and message, written by the log package's standard logger with its
// header (and its file:line from the record's PC).
//
//gbc:shared arc
type defaultHandler struct {
	st handlerState
}

// Enabled reports whether l is at least SetLogLoggerLevel's level.
func (h ref[defaultHandler]) Enabled(ctx ref[context.Context], l Level) bool {
	return int64(l) >= logLoggerLevel.Load()
}

// Handle writes r through the standard logger.
func (h ref[defaultHandler]) Handle(ctx ref[context.Context], r Record) error {
	b := h.st.formatDefault(&r)
	s := string(b[:])
	site := "???:0"
	if r.PC != 0 {
		if f := runtime.FuncForPC(r.PC); f != nil {
			file, line := f.FileLine(r.PC)
			site = filepath.Base(&file) + ":" + strconv.Itoa(line)
		}
	}
	return log.OutputSite(&site, &s)
}

// WithAttrs returns a default handler with the attributes added.
func (h ref[defaultHandler]) WithAttrs(attrs []Attr) Handler {
	return arc(defaultHandler{st: h.st.withAttrs(attrs[:])})
}

// WithGroup returns a default handler that puts the attributes that
// follow in the group name.
func (h ref[defaultHandler]) WithGroup(name ref[string]) Handler {
	return arc(defaultHandler{st: h.st.withGroup(name)})
}

// isDefault reports whether h is a default handler.
func isDefault(h ref[Handler]) bool {
	_, ok := h.(arc[defaultHandler])
	return ok
}

// handlerWriter is the log package's Sink after SetDefault (Go's
// handlerWriter): each entry of the standard logger becomes a record at
// SetLogLoggerLevel's level, handled by the default handler then. GBC:
// the record's PC is 0 (log's call sites carry no function name), so
// AddSource writes no source for it.
//
//gbc:shared arc
type handlerWriter struct {
	h arc[Handler]
}

// WriteLog handles one entry without its final newline.
func (w ref[handlerWriter]) WriteLog(entry view[byte]) error {
	level := Level(int(logLoggerLevel.Load()))
	ctx := context.Background()
	if !w.h.Enabled(&ctx, level) {
		return nil
	}
	n := len(entry)
	if n > 0 && entry[n-1] == '\n' {
		n--
	}
	msg := string(entry[:n])
	return w.h.Handle(&ctx, NewRecord(time.Now(), level, &msg, 0))
}

// SetLogLoggerLevel controls the level for the bridge to the log
// package: before SetDefault, the minimum level of the default handler;
// after it, the level at which the log package's entries are logged. It
// returns the previous value.
func SetLogLoggerLevel(level Level) Level {
	old := Level(int(logLoggerLevel.Load()))
	logLoggerLevel.Store(int64(level))
	return old
}

// Default returns the default Logger. (GBC: a Logger sharing the
// default handler's arc; SetDefault later does not change it.)
func Default[a lifetime]() Logger[a] {
	g := defaultLogger.Lock()
	return Logger[a]{h: clone(*g), b: noHandler()}
}

// SetDefault makes l the default Logger, which is used by the top-level
// functions Info, Debug and so on. After this call, output from the log
// package's default Logger (as with log.Print, etc.) will be logged
// using l's Handler, at a level controlled by SetLogLoggerLevel.
//
// GBC: the default logger is a package-level variable, so l cannot
// borrow its writer (a BorrowingHandler over a local buffer): the
// checker rejects such an l where it knows it, and SetDefault panics
// on the others.
//
//gbc:static l: a package-level logger cannot hold a borrow: give the handler os.Stdout, os.Stderr or a file
func SetDefault[a lifetime](l ref[Logger[a]]) {
	if l.h == nil {
		panic("slog: SetDefault of a logger whose handler borrows its writer: a package-level logger cannot hold a borrow")
	}
	h := clone(l.h)
	def := isDefault(&*h)
	{
		g := defaultLogger.Lock()
		*g = clone(h)
	}
	if !def {
		var k log.Sink = arc(handlerWriter{h: h})
		log.SetSink(arc(k))
		log.SetFlags(0) // just the message, no time or location
	}
}

// With calls Logger.With on the default logger.
func With[a lifetime](args []any) Logger[a] {
	l := Default()
	return l.With(args)
}

// Debug calls Logger.Debug on the default logger.
func Debug(msg ref[string], args []any) {
	l := Default()
	ctx := context.Background()
	l.log(&ctx, LevelDebug, msg, args, Source{})
}

// DebugContext calls Logger.DebugContext on the default logger.
func DebugContext(ctx ref[context.Context], msg ref[string], args []any) {
	l := Default()
	l.log(ctx, LevelDebug, msg, args, Source{})
}

// DebugAt is Debug at src (GBC only).
func DebugAt(src Source, msg ref[string], args []any) {
	l := Default()
	ctx := context.Background()
	l.log(&ctx, LevelDebug, msg, args, src)
}

// DebugContextAt is DebugContext at src (GBC only).
func DebugContextAt(src Source, ctx ref[context.Context], msg ref[string], args []any) {
	l := Default()
	l.log(ctx, LevelDebug, msg, args, src)
}

// Info calls Logger.Info on the default logger.
func Info(msg ref[string], args []any) {
	l := Default()
	ctx := context.Background()
	l.log(&ctx, LevelInfo, msg, args, Source{})
}

// InfoContext calls Logger.InfoContext on the default logger.
func InfoContext(ctx ref[context.Context], msg ref[string], args []any) {
	l := Default()
	l.log(ctx, LevelInfo, msg, args, Source{})
}

// InfoAt is Info at src (GBC only).
func InfoAt(src Source, msg ref[string], args []any) {
	l := Default()
	ctx := context.Background()
	l.log(&ctx, LevelInfo, msg, args, src)
}

// InfoContextAt is InfoContext at src (GBC only).
func InfoContextAt(src Source, ctx ref[context.Context], msg ref[string], args []any) {
	l := Default()
	l.log(ctx, LevelInfo, msg, args, src)
}

// Warn calls Logger.Warn on the default logger.
func Warn(msg ref[string], args []any) {
	l := Default()
	ctx := context.Background()
	l.log(&ctx, LevelWarn, msg, args, Source{})
}

// WarnContext calls Logger.WarnContext on the default logger.
func WarnContext(ctx ref[context.Context], msg ref[string], args []any) {
	l := Default()
	l.log(ctx, LevelWarn, msg, args, Source{})
}

// WarnAt is Warn at src (GBC only).
func WarnAt(src Source, msg ref[string], args []any) {
	l := Default()
	ctx := context.Background()
	l.log(&ctx, LevelWarn, msg, args, src)
}

// WarnContextAt is WarnContext at src (GBC only).
func WarnContextAt(src Source, ctx ref[context.Context], msg ref[string], args []any) {
	l := Default()
	l.log(ctx, LevelWarn, msg, args, src)
}

// Error calls Logger.Error on the default logger.
func Error(msg ref[string], args []any) {
	l := Default()
	ctx := context.Background()
	l.log(&ctx, LevelError, msg, args, Source{})
}

// ErrorContext calls Logger.ErrorContext on the default logger.
func ErrorContext(ctx ref[context.Context], msg ref[string], args []any) {
	l := Default()
	l.log(ctx, LevelError, msg, args, Source{})
}

// ErrorAt is Error at src (GBC only).
func ErrorAt(src Source, msg ref[string], args []any) {
	l := Default()
	ctx := context.Background()
	l.log(&ctx, LevelError, msg, args, src)
}

// ErrorContextAt is ErrorContext at src (GBC only).
func ErrorContextAt(src Source, ctx ref[context.Context], msg ref[string], args []any) {
	l := Default()
	l.log(ctx, LevelError, msg, args, src)
}

// Log calls Logger.Log on the default logger.
func Log(ctx ref[context.Context], level Level, msg ref[string], args []any) {
	l := Default()
	l.log(ctx, level, msg, args, Source{})
}

// LogAttrs calls Logger.LogAttrs on the default logger.
func LogAttrs(ctx ref[context.Context], level Level, msg ref[string], attrs ...Attr) {
	l := Default()
	l.logAttrs(ctx, level, msg, attrs, Source{})
}

// LogAt is Log at src (GBC only).
func LogAt(src Source, ctx ref[context.Context], level Level, msg ref[string], args []any) {
	l := Default()
	l.log(ctx, level, msg, args, src)
}

// LogAttrsAt is LogAttrs at src (GBC only).
func LogAttrsAt(src Source, ctx ref[context.Context], level Level, msg ref[string], attrs ...Attr) {
	l := Default()
	l.logAttrs(ctx, level, msg, attrs, src)
}
