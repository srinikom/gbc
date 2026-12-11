//go:build gbc

package slog

import (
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

// A Handler writes log records to a borrowed io.Writer, as Go's
// TextHandler or JSONHandler (the constructor decides).
type Handler[a lifetime] struct {
	w  ref[io.Writer, a]
	st handlerState
}

func newHandler[a lifetime](w ref[io.Writer, a], opts *HandlerOptions, json bool) Handler[a] {
	st := handlerState{json: json, level: LevelInfo}
	if opts != nil && opts.Level != nil {
		st.lv = clone(opts.Level)
	}
	return Handler[a]{w: w, st: st}
}

// NewTextHandler creates a handler that writes key=value pairs to w,
// one line per record.
func NewTextHandler[a lifetime](w ref[io.Writer, a], opts *HandlerOptions) Handler[a] {
	return newHandler(w, opts, false)
}

// NewJSONHandler creates a handler that writes a JSON object to w per
// record, one line each.
func NewJSONHandler[a lifetime](w ref[io.Writer, a], opts *HandlerOptions) Handler[a] {
	return newHandler(w, opts, true)
}

// Enabled reports whether h handles records at the given level.
func (h ref[Handler[a]]) Enabled(ctx ref[context.Context], level Level) bool {
	return h.st.enabled(level)
}

// WithAttrs returns a Handler whose records also have the attributes as.
func (h ref[Handler[a]]) WithAttrs(as view[Attr]) Handler[a] {
	return Handler[a]{w: h.w, st: h.st.withAttrs(as)}
}

// WithGroup returns a Handler that puts the attributes that follow in
// the group name.
func (h ref[Handler[a]]) WithGroup(name ref[string]) Handler[a] {
	return Handler[a]{w: h.w, st: h.st.withGroup(name)}
}

// handle writes a record; the caller checked the level.
func (h ref[Handler[a]]) handle(level Level, msg ref[string], as view[Attr]) {
	now := time.Now()
	b := h.st.format(&now, level, msg, as, false)
	h.w.Write(b[:])
}

// A Logger records structured information about each call to its Log,
// Debug, Info, Warn and Error methods through its handler.
type Logger[a lifetime] struct {
	h Handler[a]
}

// New creates a new Logger with the given handler.
func New[a lifetime](h Handler[a]) Logger[a] { return Logger[a]{h: h} }

// Handler returns l's Handler.
func (l ref[Logger[a]]) Handler() ref[Handler[a]] { return &l.h }

// With returns a Logger that includes the given attributes in each
// output operation.
func (l ref[Logger[a]]) With(args []any) Logger[a] {
	as := argsToAttrs(args)
	if len(as) == 0 {
		return Logger[a]{h: Handler[a]{w: l.h.w, st: l.h.st.clone()}}
	}
	return Logger[a]{h: Handler[a]{w: l.h.w, st: l.h.st.withAttrs(as[:])}}
}

// WithGroup returns a Logger that starts a group.
func (l ref[Logger[a]]) WithGroup(name ref[string]) Logger[a] {
	return Logger[a]{h: l.h.WithGroup(name)}
}

// Enabled reports whether l emits log records at the given level.
func (l ref[Logger[a]]) Enabled(ctx ref[context.Context], level Level) bool {
	return l.h.st.enabled(level)
}

// log handles a record if its level is enabled: the arguments become
// attributes (and LogValuers run) only then, as in Go.
func (l ref[Logger[a]]) log(level Level, msg ref[string], args []any) {
	if !l.h.st.enabled(level) {
		return
	}
	as := argsToAttrs(args)
	l.h.handle(level, msg, as[:])
}

// Log emits a log record with the current time and the given level and
// message.
func (l ref[Logger[a]]) Log(ctx ref[context.Context], level Level, msg ref[string], args []any) {
	l.log(level, msg, args)
}

// LogAttrs is a more efficient version of Logger.Log that accepts only
// Attrs.
func (l ref[Logger[a]]) LogAttrs(ctx ref[context.Context], level Level, msg ref[string], attrs ...Attr) {
	if !l.h.st.enabled(level) {
		return
	}
	l.h.handle(level, msg, attrs[:])
}

// Debug logs at LevelDebug.
func (l ref[Logger[a]]) Debug(msg ref[string], args []any) { l.log(LevelDebug, msg, args) }

// Info logs at LevelInfo.
func (l ref[Logger[a]]) Info(msg ref[string], args []any) { l.log(LevelInfo, msg, args) }

// Warn logs at LevelWarn.
func (l ref[Logger[a]]) Warn(msg ref[string], args []any) { l.log(LevelWarn, msg, args) }

// Error logs at LevelError.
func (l ref[Logger[a]]) Error(msg ref[string], args []any) { l.log(LevelError, msg, args) }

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
