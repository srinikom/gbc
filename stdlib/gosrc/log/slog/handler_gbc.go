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
	"strconv"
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

// HandlerOptions are options for a TextHandler or JSONHandler; a nil
// *HandlerOptions means the defaults (level Info). Level is read for
// every record, so a *LevelVar changed later takes effect. AddSource and
// ReplaceAttr are not provided.
type HandlerOptions struct {
	Level Leveler
}

// handlerState is what a text or JSON handler knows besides its writer:
// the attributes With added, already formatted, and the groups
// WithGroup opened (Go's commonHandler).
type handlerState struct {
	json   bool
	level  Level   // minimum level when lv is nil
	lv     Leveler // HandlerOptions.Level
	pre    []byte  // attributes from With, formatted (each starts with its separator)
	groups []string
	opened int // groups already opened in pre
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
	return handlerState{json: h.json, level: h.level, lv: lv, pre: clone(h.pre), groups: clone(h.groups), opened: h.opened}
}

// keyPrefix is the text handler's prefix for keys in the open groups.
func (h ref[handlerState]) keyPrefix() string {
	p := ""
	for i := range h.groups {
		p += h.groups[i] + "."
	}
	return p
}

// openGroups opens the groups not yet opened (JSON: "g":{).
func openGroups(buf []byte, json bool, groups view[string], from int) []byte {
	if !json {
		return buf
	}
	for i := from; i < len(groups); i++ {
		buf = append(buf, ',')
		buf = appendJSONString(buf, &groups[i])
		buf = append(buf, ':', '{')
	}
	return buf
}

// appendAttr appends a (with its separator) and reports whether it
// wrote anything, as Go's handleState.appendAttr: the value is resolved
// first (LogValuers run here, when a record is handled), empty
// attributes and groups that write nothing are left out. A JSON
// object's first member has no comma: first.
func (h ref[handlerState]) appendAttr(buf []byte, a0 ref[Attr], prefix ref[string], first bool) ([]byte, bool) {
	a := Attr{Key: clone(a0.Key), Value: a0.Value.Resolve()}
	if a.isEmpty() {
		return buf, false
	}
	if a.Value.kind == KindGroup {
		g := a.Value.group()
		if len(g) == 0 {
			return buf, false
		}
		if a.Key == "" {
			// an unnamed group's attributes are inlined
			wrote := false
			for i := 0; i < len(g); i++ {
				var w bool
				buf, w = h.appendAttr(buf, &g[i], prefix, first && !wrote)
				wrote = wrote || w
			}
			return buf, wrote
		}
		var b []byte
		wrote := false
		if h.json {
			for i := 0; i < len(g); i++ {
				var w bool
				b, w = h.appendAttr(b, &g[i], prefix, !wrote)
				wrote = wrote || w
			}
			if !wrote {
				return buf, false
			}
			if !first {
				buf = append(buf, ',')
			}
			buf = appendJSONString(buf, &a.Key)
			buf = append(buf, ':', '{')
			buf = append(buf, b...)
			return append(buf, '}'), true
		}
		p := *prefix + a.Key + "."
		for i := 0; i < len(g); i++ {
			var w bool
			b, w = h.appendAttr(b, &g[i], &p, false)
			wrote = wrote || w
		}
		return append(buf, b...), wrote
	}
	if h.json {
		if !first {
			buf = append(buf, ',')
		}
		buf = appendJSONString(buf, &a.Key)
		buf = append(buf, ':')
		return appendJSONValue(buf, &a.Value), true
	}
	buf = append(buf, ' ')
	k := *prefix + a.Key
	buf = appendTextString(buf, &k)
	buf = append(buf, '=')
	return appendTextValue(buf, &a.Value), true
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

// withAttrs returns the state of h.WithAttrs(as).
func (h ref[handlerState]) withAttrs(as view[Attr]) handlerState {
	c := h.clone()
	var b []byte
	wrote := false
	fresh := len(c.groups) > c.opened // the attributes start a JSON object
	kp := c.keyPrefix()
	for i := 0; i < len(as); i++ {
		var w bool
		b, w = c.appendAttr(b, &as[i], &kp, fresh && !wrote)
		wrote = wrote || w
	}
	if !wrote {
		return c
	}
	c.pre = openGroups(c.pre, c.json, c.groups[:], c.opened)
	c.opened = len(c.groups)
	c.pre = append(c.pre, b...)
	return c
}

// withGroup returns the state of h.WithGroup(name).
func (h ref[handlerState]) withGroup(name ref[string]) handlerState {
	c := h.clone()
	if *name != "" {
		c.groups = append(c.groups, clone(*name))
	}
	return c
}

// format returns one record, newline-terminated: Go's text or JSON
// handler output, or with def the default handler's ("INFO msg k=v",
// before log's header).
func (h ref[handlerState]) format(t ref[time.Time], level Level, msg ref[string], as view[Attr], def bool) []byte {
	var buf []byte
	if def {
		s := level.String()
		buf = appendStr(buf, &s)
		buf = append(buf, ' ')
		buf = appendStr(buf, msg)
	} else if h.json {
		buf = appendStr(buf, &`{"time":"`)
		ts := t.Format(&time.RFC3339Nano)
		buf = appendStr(buf, &ts)
		buf = appendStr(buf, &`","level":`)
		ls := level.String()
		buf = appendJSONString(buf, &ls)
		buf = appendStr(buf, &`,"msg":`)
		buf = appendJSONString(buf, msg)
	} else {
		buf = appendStr(buf, &"time=")
		buf = appendRFC3339Millis(buf, t)
		buf = appendStr(buf, &" level=")
		ls := level.String()
		buf = appendStr(buf, &ls)
		buf = appendStr(buf, &" msg=")
		buf = appendTextString(buf, msg)
	}
	buf = append(buf, h.pre...)
	var b []byte
	wrote := false
	fresh := len(h.groups) > h.opened // the attributes start a JSON object
	kp := h.keyPrefix()
	for i := 0; i < len(as); i++ {
		var w bool
		b, w = h.appendAttr(b, &as[i], &kp, fresh && !wrote)
		wrote = wrote || w
	}
	opened := h.opened
	if wrote {
		buf = openGroups(buf, h.json, h.groups[:], h.opened)
		opened = len(h.groups)
		buf = append(buf, b...)
	}
	if h.json {
		for i := 0; i < opened; i++ {
			buf = append(buf, '}')
		}
		buf = append(buf, '}')
	}
	return append(buf, '\n')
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
	// unknown).
	PC uintptr

	attrs []Attr
}

// NewRecord creates a Record from the given arguments. Use
// Record.AddAttrs to add attributes to the Record.
func NewRecord(t time.Time, level Level, msg ref[string], pc uintptr) Record {
	return Record{Time: t, Message: clone(*msg), Level: level, PC: pc}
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
	if opts != nil && opts.Level != nil {
		st.lv = clone(opts.Level)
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
	b := h.st.format(&r.Time, r.Level, &r.Message, r.attrs[:], false)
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
	b := h.st.format(&r.Time, r.Level, &r.Message, r.attrs[:], false)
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

// log handles a record if its level is enabled: the arguments become
// attributes (and LogValuers run) only then, as in Go. The handler's
// error is dropped, as Go's.
func (l ref[Logger[a]]) log(ctx ref[context.Context], level Level, msg ref[string], args []any) {
	if !l.Enabled(ctx, level) {
		return
	}
	r := NewRecord(time.Now(), level, msg, 0)
	r.Add(args)
	l.handle(ctx, r)
}

// Log emits a log record with the current time and the given level and
// message.
func (l ref[Logger[a]]) Log(ctx ref[context.Context], level Level, msg ref[string], args []any) {
	l.log(ctx, level, msg, args)
}

// LogAttrs is a more efficient version of Logger.Log that accepts only
// Attrs.
func (l ref[Logger[a]]) LogAttrs(ctx ref[context.Context], level Level, msg ref[string], attrs ...Attr) {
	if !l.Enabled(ctx, level) {
		return
	}
	r := NewRecord(time.Now(), level, msg, 0)
	r.AddAttrs(attrs...)
	l.handle(ctx, r)
}

// Debug logs at LevelDebug.
func (l ref[Logger[a]]) Debug(msg ref[string], args []any) {
	ctx := context.Background()
	l.log(&ctx, LevelDebug, msg, args)
}

// Info logs at LevelInfo.
func (l ref[Logger[a]]) Info(msg ref[string], args []any) {
	ctx := context.Background()
	l.log(&ctx, LevelInfo, msg, args)
}

// Warn logs at LevelWarn.
func (l ref[Logger[a]]) Warn(msg ref[string], args []any) {
	ctx := context.Background()
	l.log(&ctx, LevelWarn, msg, args)
}

// Error logs at LevelError.
func (l ref[Logger[a]]) Error(msg ref[string], args []any) {
	ctx := context.Background()
	l.log(&ctx, LevelError, msg, args)
}

// The default logger writes through the log package's standard logger
// ("2009/11/10 23:00:00 INFO msg k=v"), at level Info and above.
var defaultState = mutex(handlerState{level: LevelInfo})

// defaultSnapshot copies the default handler's state, so that no lock
// is held while values resolve (a LogValue may log) and log writes.
func defaultSnapshot() handlerState {
	g := defaultState.Lock()
	return g.clone()
}

func defaultHandle(level Level, msg ref[string], args []any) {
	st := defaultSnapshot()
	if level < st.level {
		return
	}
	as := argsToAttrs(args)
	defaultHandleAttrs(&st, level, msg, as[:])
}

func defaultHandleAttrs(st ref[handlerState], level Level, msg ref[string], as view[Attr]) {
	now := time.Now()
	b := st.format(&now, level, msg, as, true)
	s := string(b[:len(b)-1])
	log.Output(0, &s)
}

// SetLogLoggerLevel sets the minimum level of the default logger and
// returns the previous one.
func SetLogLoggerLevel(level Level) Level {
	g := defaultState.Lock()
	old := g.level
	g.level = level
	return old
}

// Debug calls Debug on the default logger.
func Debug(msg ref[string], args []any) { defaultHandle(LevelDebug, msg, args) }

// Info calls Info on the default logger.
func Info(msg ref[string], args []any) { defaultHandle(LevelInfo, msg, args) }

// Warn calls Warn on the default logger.
func Warn(msg ref[string], args []any) { defaultHandle(LevelWarn, msg, args) }

// Error calls Error on the default logger.
func Error(msg ref[string], args []any) { defaultHandle(LevelError, msg, args) }

// Log calls Log on the default logger.
func Log(ctx ref[context.Context], level Level, msg ref[string], args []any) {
	defaultHandle(level, msg, args)
}

// LogAttrs calls LogAttrs on the default logger.
func LogAttrs(ctx ref[context.Context], level Level, msg ref[string], attrs ...Attr) {
	st := defaultSnapshot()
	if level < st.level {
		return
	}
	defaultHandleAttrs(&st, level, msg, attrs[:])
}
