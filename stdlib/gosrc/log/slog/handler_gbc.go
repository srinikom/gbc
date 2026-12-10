//go:build gbc

package slog

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"strconv"
	"time"
)

const badKey = "!BADKEY"

// AnyValue returns a Value for v: the kinds Go's AnyValue gives, and
// for any other type the value formatted with %+v (an error: its
// message) as a KindAny; a []byte also keeps its quoted text for the
// text handler.
func AnyValue(v ref[any]) Value {
	switch x := v.(type) {
	case string:
		return StringValue(x)
	case int:
		return Int64Value(int64(*x))
	case int8:
		return Int64Value(int64(*x))
	case int16:
		return Int64Value(int64(*x))
	case int32:
		return Int64Value(int64(*x))
	case int64:
		return Int64Value(*x)
	case uint:
		return Uint64Value(uint64(*x))
	case uint8:
		return Uint64Value(uint64(*x))
	case uint16:
		return Uint64Value(uint64(*x))
	case uint32:
		return Uint64Value(uint64(*x))
	case uint64:
		return Uint64Value(*x)
	case float64:
		return Float64Value(*x)
	case bool:
		return BoolValue(*x)
	case time.Duration:
		return DurationValue(*x)
	case time.Time:
		return TimeValue(*x)
	case Value:
		return clone(*x)
	case []byte:
		// Go's text handler writes a byte slice quoted (byteSlice)
		bs := string(*x)
		return Value{kind: KindAny, s: fmt.Sprintf("%+v", v), js: jsonOf(v), tq: strconv.Quote(&bs)}
	case json.Marshaler:
		return Value{kind: KindAny, s: fmt.Sprintf("%+v", v), js: jsonOf(v)}
	case error:
		return Value{kind: KindAny, s: x.Error()}
	}
	return Value{kind: KindAny, s: fmt.Sprintf("%+v", v), js: jsonOf(v)}
}

// jsonOf is v as Go's JSON handler writes it: json.Marshal without
// HTML escaping (Go: an Encoder with SetEscapeHTML(false)), or the error
// as an "!ERROR:" string.
func jsonOf(v ref[any]) string {
	b, err := json.Marshal(v)
	if err != nil {
		e := "!ERROR:" + err.Error()
		return string(appendJSONString(nil, &e))
	}
	return string(unescapeHTML(b[:]))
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

// Any returns an Attr for the value v (AnyValue).
func Any(key ref[string], v ref[any]) Attr { return Attr{clone(*key), AnyValue(v)} }

// Group returns an Attr for a Group Value made of the key-value pairs
// and Attrs of args, as Logger.Info treats its arguments.
func Group(key ref[string], args ...any) Attr {
	return Attr{clone(*key), Value{kind: KindGroup, group: argsToAttrs(args)}}
}

// argsToAttrs turns alternating keys and values (or Attrs) into Attrs,
// as Go's argsToAttr does: a non-string key or a key without a value is
// logged under !BADKEY.
func argsToAttrs(args view[any]) []Attr {
	var as []Attr
	i := 0
	for i < len(args) {
		switch x := args[i].(type) {
		case string:
			if i+1 == len(args) {
				as = append(as, Attr{Key: badKey, Value: Value{kind: KindString, s: clone(x)}})
				i++
			} else {
				as = append(as, Attr{clone(x), AnyValue(&args[i+1])})
				i += 2
			}
		case Attr:
			as = append(as, clone(*x))
			i++
		default:
			as = append(as, Attr{badKey, AnyValue(&args[i])})
			i++
		}
	}
	return as
}

// A Leveler provides a Level value (Level implements it).
type Leveler interface {
	Level() Level
}

// HandlerOptions are options for a TextHandler or JSONHandler; a nil
// *HandlerOptions means the defaults (level Info). AddSource and
// ReplaceAttr are not provided.
type HandlerOptions struct {
	Level Leveler
}

// A Handler writes log records to a borrowed io.Writer, as Go's
// TextHandler or JSONHandler (the constructor decides).
type Handler[a lifetime] struct {
	w  ref[io.Writer, a]
	st handlerState
}

func newHandler[a lifetime](w ref[io.Writer, a], opts *HandlerOptions, json bool) Handler[a] {
	level := LevelInfo
	if opts != nil && opts.Level != nil {
		level = opts.Level.Level()
	}
	return Handler[a]{w: w, st: handlerState{json: json, level: level}}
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
	return level >= h.st.level
}

// WithAttrs returns a Handler whose records also have the attributes as.
func (h ref[Handler[a]]) WithAttrs(as view[Attr]) Handler[a] {
	var c []Attr
	for i := 0; i < len(as); i++ {
		c = append(c, clone(as[i]))
	}
	return Handler[a]{w: h.w, st: h.st.withAttrs(c[:])}
}

// WithGroup returns a Handler that puts the attributes that follow in
// the group name.
func (h ref[Handler[a]]) WithGroup(name ref[string]) Handler[a] {
	return Handler[a]{w: h.w, st: h.st.withGroup(name)}
}

func (h ref[Handler[a]]) handle(level Level, msg ref[string], as []Attr) {
	if level < h.st.level {
		return
	}
	now := time.Now()
	b := h.st.format(&now, level, msg, as[:], false)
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
func (l ref[Logger[a]]) With(args ...any) Logger[a] {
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
	return level >= l.h.st.level
}

// Log emits a log record with the current time and the given level and
// message.
func (l ref[Logger[a]]) Log(ctx ref[context.Context], level Level, msg ref[string], args ...any) {
	l.h.handle(level, msg, argsToAttrs(args))
}

// LogAttrs is a more efficient version of Logger.Log that accepts only
// Attrs.
func (l ref[Logger[a]]) LogAttrs(ctx ref[context.Context], level Level, msg ref[string], attrs ...Attr) {
	var as []Attr
	for i := 0; i < len(attrs); i++ {
		as = append(as, clone(attrs[i]))
	}
	l.h.handle(level, msg, as)
}

// Debug logs at LevelDebug.
func (l ref[Logger[a]]) Debug(msg ref[string], args ...any) {
	l.h.handle(LevelDebug, msg, argsToAttrs(args))
}

// Info logs at LevelInfo.
func (l ref[Logger[a]]) Info(msg ref[string], args ...any) {
	l.h.handle(LevelInfo, msg, argsToAttrs(args))
}

// Warn logs at LevelWarn.
func (l ref[Logger[a]]) Warn(msg ref[string], args ...any) {
	l.h.handle(LevelWarn, msg, argsToAttrs(args))
}

// Error logs at LevelError.
func (l ref[Logger[a]]) Error(msg ref[string], args ...any) {
	l.h.handle(LevelError, msg, argsToAttrs(args))
}

// The default logger writes through the log package's standard logger
// ("2009/11/10 23:00:00 INFO msg k=v"), at level Info and above.
var defaultState = mutex(handlerState{level: LevelInfo})

func defaultHandle(level Level, msg ref[string], as []Attr) {
	g := defaultState.Lock()
	if level < g.level {
		return
	}
	now := time.Now()
	b := g.format(&now, level, msg, as[:], true)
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
func Debug(msg ref[string], args ...any) { defaultHandle(LevelDebug, msg, argsToAttrs(args)) }

// Info calls Info on the default logger.
func Info(msg ref[string], args ...any) { defaultHandle(LevelInfo, msg, argsToAttrs(args)) }

// Warn calls Warn on the default logger.
func Warn(msg ref[string], args ...any) { defaultHandle(LevelWarn, msg, argsToAttrs(args)) }

// Error calls Error on the default logger.
func Error(msg ref[string], args ...any) { defaultHandle(LevelError, msg, argsToAttrs(args)) }

// Log calls Log on the default logger.
func Log(ctx ref[context.Context], level Level, msg ref[string], args ...any) {
	defaultHandle(level, msg, argsToAttrs(args))
}

// LogAttrs calls LogAttrs on the default logger.
func LogAttrs(ctx ref[context.Context], level Level, msg ref[string], attrs ...Attr) {
	var as []Attr
	for i := 0; i < len(attrs); i++ {
		as = append(as, clone(attrs[i]))
	}
	defaultHandle(level, msg, as)
}
