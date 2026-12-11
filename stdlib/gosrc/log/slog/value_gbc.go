//go:build gbc

package slog

import (
	"fmt"
	"strconv"
	"time"
)

// A Value can represent any Go value, but unlike type any, it can
// represent most small values without an allocation. The zero Value
// corresponds to nil.
//
// GBC (M99 T10, docs/design/0078-os-net-http-slog-coverage.md decision
// 7 (a)): a Value owns what it holds. p is the value as an any (Any
// returns a borrow of it): for KindAny and KindLogValuer the value given
// to AnyValue, for KindGroup the []Attr, for the other kinds the value
// Go's Any returns (an int64 for KindInt64, ...), beside the scalar
// fields the accessors read. p is an arc, so the copies of a Value that
// Go makes (clone in GBC) share the value instead of copying it, as Go's
// copies share a pointer; nothing writes through it. The zero Value
// (p nil) is KindAny holding nil.
type Value struct {
	kind Kind
	s    string
	n    int64
	u    uint64
	f    float64
	t    time.Time
	p    arc[any]
}

// An Attr is a key-value pair.
type Attr struct {
	Key   string
	Value Value
}

// noValue is the nil any that Any returns for the zero Value.
var noValue any

func boxed(v any) arc[any] { return arc(v) }

// Kind returns v's Kind.
func (v ref[Value] /*gbc:value*/) Kind() Kind { return v.kind }

// StringValue returns a new Value for a string.
func StringValue(value ref[string]) Value {
	return Value{kind: KindString, s: clone(*value), p: boxed(clone(*value))}
}

// IntValue returns a Value for an int.
func IntValue(v int) Value { return Int64Value(int64(v)) }

// Int64Value returns a Value for an int64.
func Int64Value(v int64) Value { return Value{kind: KindInt64, n: v, p: boxed(v)} }

// Uint64Value returns a Value for a uint64.
func Uint64Value(v uint64) Value { return Value{kind: KindUint64, u: v, p: boxed(v)} }

// Float64Value returns a Value for a floating-point number.
func Float64Value(v float64) Value { return Value{kind: KindFloat64, f: v, p: boxed(v)} }

// BoolValue returns a Value for a bool.
func BoolValue(v bool) Value {
	n := int64(0)
	if v {
		n = 1
	}
	return Value{kind: KindBool, n: n, p: boxed(v)}
}

// DurationValue returns a Value for a [time.Duration].
func DurationValue(v time.Duration) Value {
	return Value{kind: KindDuration, n: int64(v), p: boxed(v)}
}

// TimeValue returns a Value for a [time.Time]. It discards the
// monotonic portion.
func TimeValue(v time.Time) Value {
	t := v.Round(0)
	return Value{kind: KindTime, t: t, p: boxed(t)}
}

// GroupValue returns a new Value for a list of Attrs. Empty groups
// among them are left out, as in Go. (GBC: the Value holds a copy of
// the list; Go's shares its backing array.)
func GroupValue(as ...Attr) Value {
	var c []Attr
	for i := 0; i < len(as); i++ {
		c = append(c, clone(as[i]))
	}
	return groupValue(c)
}

// groupValue is GroupValue of a list it owns.
func groupValue(as []Attr) Value {
	var kept []Attr
	for i := 0; i < len(as); i++ {
		if !as[i].Value.isEmptyGroup() {
			kept = append(kept, take(as[i]))
		}
	}
	return Value{kind: KindGroup, p: boxed(kept)}
}

// AnyValue returns a [Value] for the supplied value: the kinds Go's
// AnyValue gives (int8 to int64 as KindInt64, uint8 to uint64 and
// uintptr as KindUint64, float32 and float64 as KindFloat64, []Attr as
// a group, a Value as itself), a LogValuer as KindLogValuer, and any
// other value as KindAny, which the Value owns.
func AnyValue(v any) Value {
	switch x := v.(type) {
	case string:
		return StringValue(x)
	case int:
		return Int64Value(int64(*x))
	case uint:
		return Uint64Value(uint64(*x))
	case int64:
		return Int64Value(*x)
	case uint64:
		return Uint64Value(*x)
	case bool:
		return BoolValue(*x)
	case time.Duration:
		return DurationValue(*x)
	case time.Time:
		return TimeValue(*x)
	case uint8:
		return Uint64Value(uint64(*x))
	case uint16:
		return Uint64Value(uint64(*x))
	case uint32:
		return Uint64Value(uint64(*x))
	case uintptr:
		return Uint64Value(uint64(*x))
	case int8:
		return Int64Value(int64(*x))
	case int16:
		return Int64Value(int64(*x))
	case int32:
		return Int64Value(int64(*x))
	case float64:
		return Float64Value(*x)
	case float32:
		return Float64Value(float64(*x))
	case []Attr:
		return groupValue(clone(*x))
	case Value:
		return clone(*x)
	}
	if v == nil {
		return Value{}
	}
	if _, ok := v.(LogValuer); ok {
		return Value{kind: KindLogValuer, p: boxed(v)}
	}
	return Value{kind: KindAny, p: boxed(v)}
}

// Any returns v's value as an any: a borrow of what v holds (GBC: Go
// returns a copy of the interface; keeping it past v needs a clone, which
// only a cloneable dynamic type has, 0039).
func (v ref[Value] /*gbc:value*/) Any() ref[any] {
	if v.p == nil {
		return &noValue
	}
	return &*v.p
}

func (v ref[Value] /*gbc:value*/) badKind(want Kind) {
	panic(fmt.Sprintf("Value kind is %s, not %s", v.kind.String(), want.String()))
}

// String returns Value's value as a string, formatted like
// [fmt.Sprint]. Unlike the methods Int64, Float64, and so on, which
// panic if v is of the wrong kind, String never panics.
func (v ref[Value] /*gbc:value*/) String() string {
	if v.kind == KindString {
		return clone(v.s)
	}
	return string(v.appendText(nil))
}

// Int64 returns v's value as an int64. It panics if v is not a signed
// integer.
func (v ref[Value] /*gbc:value*/) Int64() int64 {
	if v.kind != KindInt64 {
		v.badKind(KindInt64)
	}
	return v.n
}

// Uint64 returns v's value as a uint64. It panics if v is not an
// unsigned integer.
func (v ref[Value] /*gbc:value*/) Uint64() uint64 {
	if v.kind != KindUint64 {
		v.badKind(KindUint64)
	}
	return v.u
}

// Bool returns v's value as a bool. It panics if v is not a bool.
func (v ref[Value] /*gbc:value*/) Bool() bool {
	if v.kind != KindBool {
		v.badKind(KindBool)
	}
	return v.n == 1
}

// Duration returns v's value as a [time.Duration]. It panics if v is
// not a time.Duration.
func (v ref[Value] /*gbc:value*/) Duration() time.Duration {
	if v.kind != KindDuration {
		v.badKind(KindDuration)
	}
	return time.Duration(v.n)
}

// Float64 returns v's value as a float64. It panics if v is not a
// float64.
func (v ref[Value] /*gbc:value*/) Float64() float64 {
	if v.kind != KindFloat64 {
		v.badKind(KindFloat64)
	}
	return v.f
}

// Time returns v's value as a [time.Time]. It panics if v is not a
// time.Time.
func (v ref[Value] /*gbc:value*/) Time() time.Time {
	if v.kind != KindTime {
		v.badKind(KindTime)
	}
	return v.t
}

// LogValuer returns v's value as a LogValuer (a borrow). It panics if v
// is not a LogValuer.
func (v ref[Value] /*gbc:value*/) LogValuer() ref[LogValuer] {
	return v.Any().(LogValuer)
}

// Group returns v's value as a []Attr (a borrow). It panics if v's
// [Kind] is not [KindGroup].
func (v ref[Value] /*gbc:value*/) Group() view[Attr] {
	if v.kind != KindGroup {
		panic("Group: bad kind")
	}
	return v.group()
}

func (v ref[Value] /*gbc:value*/) group() view[Attr] {
	g := v.Any().([]Attr)
	return (*g)[:]
}

func (v ref[Value] /*gbc:value*/) isEmptyGroup() bool {
	if v.kind != KindGroup {
		return false
	}
	return len(v.group()) == 0
}

// anyEqual compares two any values as Go's == does: 1 equal, 0 not
// equal, -1 when their dynamic type is not comparable (Go panics).
// runtime/gbc_std.h: both borrowed, nothing kept.
func anyEqual(a ref[any], b ref[any]) int

// Equal reports whether v and w represent the same Go value.
func (v ref[Value] /*gbc:value*/) Equal(w ref[Value]) bool {
	if v.kind != w.kind {
		return false
	}
	switch v.kind {
	case KindInt64, KindBool, KindDuration:
		return v.n == w.n
	case KindUint64:
		return v.u == w.u
	case KindString:
		return v.s == w.s
	case KindFloat64:
		return v.f == w.f
	case KindTime:
		return v.t.Equal(w.t)
	case KindAny, KindLogValuer:
		r := anyEqual(v.Any(), w.Any())
		if r < 0 {
			panic("runtime error: comparing uncomparable type " + fmt.Sprintf("%T", v.Any()))
		}
		return r == 1
	case KindGroup:
		g1 := v.group()
		g2 := w.group()
		if len(g1) != len(g2) {
			return false
		}
		for i := 0; i < len(g1); i++ {
			if !g1[i].Equal(&g2[i]) {
				return false
			}
		}
		return true
	}
	panic(fmt.Sprintf("bad kind: %s", v.kind.String()))
}

// appendText appends v as Go's Value.String does (fmt.Sprint).
func (v ref[Value] /*gbc:value*/) appendText(buf []byte) []byte {
	switch v.kind {
	case KindString:
		return appendStr(buf, &v.s)
	case KindInt64:
		return strconv.AppendInt(buf, v.n, 10)
	case KindUint64:
		return strconv.AppendUint(buf, v.u, 10)
	case KindFloat64:
		return strconv.AppendFloat(buf, v.f, 'g', -1, 64)
	case KindBool:
		return append(buf, strconv.FormatBool(v.n == 1)...)
	case KindDuration:
		s := time.Duration(v.n).String()
		return appendStr(buf, &s)
	case KindTime:
		s := v.t.String()
		return appendStr(buf, &s)
	case KindGroup:
		g := v.group()
		buf = append(buf, '[')
		for i := 0; i < len(g); i++ {
			if i > 0 {
				buf = append(buf, ' ')
			}
			buf = appendStr(buf, &g[i].Key)
			buf = append(buf, '=')
			buf = g[i].Value.appendText(buf)
		}
		return append(buf, ']')
	}
	if k, ok := v.Any().(Kind); ok {
		return strconv.AppendInt(buf, int64(*k), 10) // Go holds a Kind as its unexported kind, without String
	}
	s := fmt.Sprint(v.Any())
	return appendStr(buf, &s)
}

// A LogValuer is any Go value that can convert itself into a Value for
// logging. Handlers call LogValue (through Value.Resolve) when they
// handle a record, so it does not run for a disabled level.
type LogValuer interface {
	LogValue() Value
}

const maxLogValues = 100

// Resolve repeatedly calls LogValue on v while it implements
// [LogValuer], and returns the result. If v resolves to a group, the
// group's attributes' values are not recursively resolved. If the
// number of LogValue calls exceeds a threshold, a Value containing an
// error is returned. Resolve's return value is guaranteed not to be of
// Kind [KindLogValuer]. A LogValue that panics gives an error value
// (GBC: its message has no call stack: "LogValue panicked\n(no
// stack)").
func (v ref[Value] /*gbc:value*/) Resolve() Value {
	cur := clone(*v)
	for i := 0; i < maxLogValues; i++ {
		if cur.kind != KindLogValuer {
			return cur
		}
		var next Value
		if !callLogValue(&cur, mut(next)) {
			return AnyValue(fmt.Errorf("LogValue panicked\n%s", "(no stack)"))
		}
		cur = next
	}
	return AnyValue(fmt.Errorf("LogValue called too many times on Value of type %T", v.Any()))
}

// callLogValue sets *out to v's LogValue() and reports whether it
// returned without panicking.
func callLogValue(v ref[Value], out mut[Value]) (ok bool) {
	defer func() {
		if r := recover(); r != nil {
			ok = false
		}
	}()
	*out = v.LogValuer().LogValue()
	return true
}

// String returns an Attr for a string value.
func String(key ref[string], value ref[string]) Attr { return Attr{clone(*key), StringValue(value)} }

// Int64 returns an Attr for an int64.
func Int64(key ref[string], value int64) Attr { return Attr{clone(*key), Int64Value(value)} }

// Int converts an int to an int64 and returns an Attr with that value.
func Int(key ref[string], value int) Attr { return Attr{clone(*key), IntValue(value)} }

// Uint64 returns an Attr for a uint64.
func Uint64(key ref[string], v uint64) Attr { return Attr{clone(*key), Uint64Value(v)} }

// Float64 returns an Attr for a floating-point number.
func Float64(key ref[string], v float64) Attr { return Attr{clone(*key), Float64Value(v)} }

// Bool returns an Attr for a bool.
func Bool(key ref[string], v bool) Attr { return Attr{clone(*key), BoolValue(v)} }

// Time returns an Attr for a [time.Time]. It discards the monotonic
// portion.
func Time(key ref[string], v time.Time) Attr { return Attr{clone(*key), TimeValue(v)} }

// Duration returns an Attr for a [time.Duration].
func Duration(key ref[string], v time.Duration) Attr { return Attr{clone(*key), DurationValue(v)} }

// Any returns an Attr for the supplied value. See [AnyValue] for how
// values are treated.
func Any(key ref[string], value any) Attr { return Attr{clone(*key), AnyValue(value)} }

// Group returns an Attr for a Group [Value]. The first argument is the
// key; the remaining arguments are converted to Attrs as in
// [Logger.Log].
func Group(key ref[string], args []any) Attr {
	return Attr{clone(*key), groupValue(argsToAttrs(args))}
}

// GroupAttrs returns an Attr for a Group [Value] consisting of the
// given Attrs.
func GroupAttrs(key ref[string], attrs ...Attr) Attr {
	return Attr{clone(*key), GroupValue(attrs...)}
}

// Equal reports whether a and b have equal keys and values.
func (a ref[Attr] /*gbc:value*/) Equal(b ref[Attr]) bool {
	return a.Key == b.Key && a.Value.Equal(&b.Value)
}

// String returns a's key and value as "key=value".
func (a ref[Attr] /*gbc:value*/) String() string {
	return a.Key + "=" + a.Value.String()
}

// isEmpty reports whether a has an empty key and a nil value.
func (a ref[Attr] /*gbc:value*/) isEmpty() bool {
	return a.Key == "" && a.Value.kind == KindAny && a.Value.p == nil
}

const badKey = "!BADKEY"

// argsToAttrs turns alternating keys and values (or Attrs) into Attrs,
// as Go's argsToAttr does: a non-string key or a key without a value is
// logged under !BADKEY. The values move into the Attrs.
func argsToAttrs(args []any) []Attr {
	var as []Attr
	i := 0
	for i < len(args) {
		k := 2 // 0: a string key, 1: an Attr, 2: anything else
		var key string
		var at Attr
		switch x := args[i].(type) {
		case string:
			k = 0
			key = clone(*x)
		case Attr:
			k = 1
			at = clone(*x)
		}
		switch {
		case k == 0 && i+1 == len(args):
			as = append(as, Attr{Key: badKey, Value: StringValue(&key)})
			i++
		case k == 0:
			as = append(as, Attr{key, AnyValue(take(args[i+1]))})
			i += 2
		case k == 1:
			as = append(as, at)
			i++
		default:
			as = append(as, Attr{badKey, AnyValue(take(args[i]))})
			i++
		}
	}
	return as
}
