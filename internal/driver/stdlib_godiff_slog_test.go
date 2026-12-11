package driver_test

import (
	"regexp"
	"testing"
)

// TestStdDifferentialSlog: package log/slog (M41 T10) against Go's. One
// program logs through text and JSON handlers on os.Stdout and a
// bytes.Buffer (levels and HandlerOptions.Level, With, WithGroup,
// LogAttrs with Attr constructors and Group, !BADKEY, quoting and JSON
// escaping, values of every kind) and through the default logger (via
// package log). Times are compared by shape, the rest exactly.
func TestStdDifferentialSlog(t *testing.T) {
	src := `package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"os"
	"time"
)

func main() {
	log.SetFlags(0)
	jl := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	jl.Info("hi there")
	jl.Info("hello again", "key", "val", "age", 25)
	tl := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
	tl.Debug("debug msg", "f", 1.5, "b", true, "d", 1500*time.Millisecond, "err", errors.New("boom"))
	tl.Warn("needs \"quotes\"", "empty", "", "sp", "a b", "eq", "x=y", "u", uint(7), "odd")
	jl.Error("json esc", "s", "tab\there \"q\" \\ <&>", "f", 1e21, "small", 0.0000001, "n", -3)
	g := tl.With("req", 42).WithGroup("g")
	g.Info("in group", "a", 1, "b", "two")
	g.Info("no attrs")
	jg := jl.With("req", 42).WithGroup("g").With("c", 3)
	jg.Info("json group", "a", 1)
	jg.Info("json group, no record attrs")
	jl.WithGroup("empty").Info("empty group")
	jl.LogAttrs(context.Background(), slog.LevelWarn+1, "attrs", slog.Int("i", 1), slog.String("s", "x"), slog.Group("grp", "k", "v", "n", 2), slog.Group("eg"))
	tl.LogAttrs(context.Background(), slog.LevelInfo+2, "attrs", slog.Int("i", 1), slog.Group("grp", "k", "v", "t", true))
	tl.Info("bad", 5, "x")
	quiet := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelWarn}))
	quiet.Info("dropped")
	quiet.Warn("kept")
	fmt.Println(slog.LevelDebug, slog.LevelInfo+1, slog.LevelWarn-1, slog.LevelError+4, slog.Level(-8))

	var buf bytes.Buffer
	bl := slog.New(slog.NewTextHandler(&buf, nil))
	bl.Info("to buffer", "k", "v")
	fmt.Print(buf.String())

	slog.Info("default", "k", 1)
	slog.Debug("not shown")
	old := slog.SetLogLoggerLevel(slog.LevelDebug)
	slog.Debug("shown", "old", old)
	slog.Warn("warn with spaces", "s", "a b")
}
`
	stamp := regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:.]+(Z|[-+][0-9:]+)`)
	run := goDiffProgram(t, src, func(s string) string { return stamp.ReplaceAllString(s, "TIME") })
	run()
}

// TestStdDifferentialSlogJSONValues: the JSON handler writes values of
// other types with json.Marshal (M42 T6): structs with tags (no HTML
// escaping), slices, maps, []byte, a MarshalJSON error as "!ERROR:", a
// type that is both an error and a Marshaler; the text handler keeps
// %+v.
func TestStdDifferentialSlogJSONValues(t *testing.T) {
	stamp := regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:.]+(Z|[-+][0-9:]+)`)
	run := goDiffProgram(t, slogJSONValues, func(s string) string { return stamp.ReplaceAllString(s, "TIME") })
	run()
}

const slogJSONValues = `package main

import (
	"errors"
	"log/slog"
	"os"
)

type Point struct {
	X, Y int
	Tag  string ` + "`" + `json:"tag,omitempty"` + "`" + `
}

type Bad struct{}

func (Bad) MarshalJSON() ([]byte, error) { return nil, errors.New("no json") }

type Both struct{ N int }

func (Both) Error() string                { return "both error" }
func (Both) MarshalJSON() ([]byte, error) { return []byte(` + "`" + `{"both":1}` + "`" + `), nil }

func main() {
	h := slog.NewJSONHandler(os.Stdout, nil)
	l := slog.New(h)
	l.Info("values",
		"point", Point{1, 2, "<a&b>"},
		"slice", []int{1, 2, 3},
		"map", map[string]int{"b": 2, "a": 1},
		"strs", []string{"x", "y"},
		"bytes", []byte("hi"),
		"err", errors.New("plain"),
		"bad", Bad{},
		"both", Both{1},
		"nested", map[string][]Point{"k": {{X: 1}}},
	)
	t := slog.New(slog.NewTextHandler(os.Stdout, nil))
	t.Info("text", "point", Point{1, 2, "t"}, "slice", []int{1})
}
`

// TestStdDifferentialSlogValues: M99 T10 (0078 decision 7 (a) and 8):
// a Value owns its any; the accessors on every kind and Go's panics for
// the wrong kind, Resolve of nested LogValuers and Go's limit of 100
// calls, a LogValue that runs only for enabled levels, Equal across
// kinds (comparable structs by value, pointers by identity, an
// uncomparable type's panic), GroupValue/GroupAttrs (empty groups left
// out), Attr.String and Equal, Level and LevelVar text and JSON round
// trips and their errors, and a LevelVar changed while a handler uses
// it, from goroutines.
func TestStdDifferentialSlogValues(t *testing.T) {
	stamp := regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:.]+(Z|[-+][0-9:]+)`)
	run := goDiffProgram(t, slogValuesProg, func(s string) string { return stamp.ReplaceAllString(s, "TIME") })
	run()
}

const slogValuesProg = `package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"
)

type Point struct{ X, Y int }

type Secret string

func (s Secret) LogValue() slog.Value { return slog.StringValue("REDACTED") }

type Nested struct{ n int }

func (v Nested) LogValue() slog.Value {
	if v.n == 0 {
		return slog.IntValue(42)
	}
	return slog.AnyValue(Nested{v.n - 1})
}

type Loop struct{}

func (Loop) LogValue() slog.Value { return slog.AnyValue(Loop{}) }

type User struct {
	Name string
	ID   int
}

func (u User) LogValue() slog.Value {
	fmt.Println("LogValue of", u.Name)
	return slog.GroupValue(slog.String("name", u.Name), slog.Int("id", u.ID))
}

func try(name string, f func()) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println(name, "panic:", r)
		}
	}()
	f()
}

func main() {
	vs := []slog.Value{
		slog.StringValue("s"), slog.IntValue(-3), slog.Int64Value(7), slog.Uint64Value(9),
		slog.Float64Value(1.5), slog.BoolValue(true), slog.DurationValue(2 * time.Second),
		slog.TimeValue(time.Date(2024, 1, 2, 3, 4, 5, 6, time.UTC)),
		slog.GroupValue(slog.Int("a", 1), slog.String("b", "x")),
		slog.AnyValue(Point{1, 2}), slog.AnyValue(Secret("pw")), slog.AnyValue(nil),
		slog.AnyValue(int8(-4)), slog.AnyValue(uint16(5)), slog.AnyValue(float32(0.5)), slog.AnyValue(uintptr(8)),
		slog.AnyValue([]slog.Attr{slog.Int("g", 1)}), slog.AnyValue(slog.IntValue(11)), slog.AnyValue(slog.KindBool),
	}
	for i, v := range vs {
		fmt.Printf("%d %v %q %v %T\n", i, v.Kind(), v.String(), v.Any(), v.Any())
		try("Int64", func() { fmt.Println(v.Int64()) })
		try("Uint64", func() { fmt.Println(v.Uint64()) })
		try("Float64", func() { fmt.Println(v.Float64()) })
		try("Bool", func() { fmt.Println(v.Bool()) })
		try("Duration", func() { fmt.Println(v.Duration()) })
		try("Time", func() { fmt.Println(v.Time()) })
		try("Group", func() { fmt.Println(v.Group()) })
		if v.Kind() == slog.KindLogValuer { // Go's panic otherwise names its internal types
			fmt.Println(v.LogValuer().LogValue())
		}
		fmt.Println(" resolved:", v.Resolve().Kind(), v.Resolve())
	}
	fmt.Println(slog.AnyValue(Nested{5}).Resolve())
	r := slog.AnyValue(Loop{}).Resolve()
	fmt.Println(r.Kind(), r)

	// Equal
	pairs := [][2]slog.Value{
		{slog.IntValue(1), slog.Int64Value(1)}, {slog.IntValue(1), slog.Uint64Value(1)},
		{slog.StringValue("a"), slog.StringValue("a")}, {slog.Float64Value(2), slog.Float64Value(2.5)},
		{slog.TimeValue(time.Unix(5, 0)), slog.TimeValue(time.Unix(5, 0).UTC())},
		{slog.AnyValue(Point{1, 2}), slog.AnyValue(Point{1, 2})}, {slog.AnyValue(Point{1, 2}), slog.AnyValue(Point{2, 1})},
		{slog.AnyValue(&Point{1, 2}), slog.AnyValue(&Point{1, 2})}, {slog.AnyValue("x"), slog.AnyValue(Secret("x"))},
		{slog.GroupValue(slog.Int("a", 1)), slog.GroupValue(slog.Int("a", 1))},
		{slog.GroupValue(slog.Int("a", 1)), slog.GroupValue(slog.Int("b", 1))},
		{slog.AnyValue(nil), slog.Value{}},
	}
	for i, pr := range pairs {
		fmt.Println("equal", i, pr[0].Equal(pr[1]))
	}
	pv := slog.AnyValue(&Point{1, 2})
	fmt.Println("same pointer", pv.Equal(pv))
	try("uncomparable", func() { fmt.Println(slog.AnyValue([]int{1}).Equal(slog.AnyValue([]int{1}))) })

	// groups and attrs
	g := slog.GroupValue(slog.Int("a", 1), slog.Group("empty"), slog.GroupAttrs("in", slog.Bool("t", true)))
	fmt.Println(len(g.Group()), g, slog.GroupAttrs("k", slog.Int("x", 1)).String())
	a := slog.Any("p", Point{3, 4})
	fmt.Println(a.String(), a.Equal(slog.Any("p", Point{3, 4})), a.Equal(slog.Any("q", Point{3, 4})))
	fmt.Println(slog.Int("n", 1).String(), slog.Group("g", "a", 1, slog.String("b", "c")).String())

	// LogValue runs only for enabled levels
	l := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	l.Debug("dropped", "u", User{"ann", 1})
	l.Info("kept", "u", User{"bob", 2}, "s", Secret("pw"))
	jl := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	jl.Info("json", "u", User{"cy", 3}, "n", Nested{2})
	wl := jl.With("u", User{"dee", 4})
	wl.Info("with")
	wl.Info("again")

	// Level and LevelVar
	for _, s := range []string{"DEBUG", "info", "WARN+2", "Error-1", "INFO+x", "bogus", ""} {
		var lv slog.Level
		err := lv.UnmarshalText([]byte(s))
		fmt.Println(s, lv, err)
	}
	for _, lv := range []slog.Level{slog.LevelDebug - 1, slog.LevelInfo, slog.LevelWarn + 3, slog.LevelError + 10} {
		b, _ := lv.MarshalJSON()
		t, _ := lv.MarshalText()
		at, _ := lv.AppendText([]byte("x="))
		var back slog.Level
		err := back.UnmarshalJSON(b)
		fmt.Println(string(b), string(t), string(at), back, err)
	}
	var bad slog.Level
	fmt.Println(bad.UnmarshalJSON([]byte("INFO")), bad.UnmarshalJSON([]byte(` + "`" + `"WARN"` + "`" + `)), bad)
	js, err := json.Marshal(map[string]slog.Level{"l": slog.LevelWarn})
	fmt.Println(string(js), err)

	lvar := new(slog.LevelVar)
	fmt.Println(lvar.Level(), lvar.String())
	lvar.Set(slog.LevelWarn)
	t1, _ := lvar.MarshalText()
	fmt.Println(lvar, string(t1))
	fmt.Println(lvar.UnmarshalText([]byte("DEBUG+1")), lvar.Level(), lvar.UnmarshalText([]byte("nope")), lvar.Level())

	var buf bytes.Buffer
	dyn := new(slog.LevelVar)
	dl := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: dyn}))
	dl.Debug("hidden")
	dyn.Set(slog.LevelDebug)
	dl.Debug("shown")
	dyn.Set(slog.LevelError)
	dl.Warn("hidden too")
	fmt.Print(stampless(buf.String()))

	var wg sync.WaitGroup
	shared := new(slog.LevelVar)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				shared.Set(slog.Level(j % 8))
				_ = shared.Level()
			}
		}()
	}
	wg.Wait()
	shared.Set(slog.LevelWarn)
	fmt.Println(shared.Level())
}

func stampless(s string) string {
	out := []byte{}
	for _, line := range bytes.Split([]byte(s), []byte("\n")) {
		if i := bytes.Index(line, []byte(" level=")); i >= 0 {
			out = append(out, line[i+1:]...)
		} else {
			out = append(out, line...)
		}
		out = append(out, '\n')
	}
	return string(out[:len(out)-1])
}
`

// TestStdDifferentialSlogHandlers: M99 T11 (0078 decision 6 (a)): the
// Handler interface. Text and JSON output of the owning handlers
// (os.Stdout, io.Discard) and the borrowing ones (a local bytes.Buffer
// read afterwards) with WithAttrs/WithGroup chains, empty and nested
// groups and values of every kind; a handler used as a slog.Handler
// value (Enabled, Handle of a NewRecord built with Add and AddAttrs,
// NumAttrs, Attrs stopping early, Clone); Logger.Handler; Go's slog
// handler guide's IndentHandler (its output behind a mutex); a
// MultiHandler over two writers and the joined errors of failing ones.
func TestStdDifferentialSlogHandlers(t *testing.T) {
	stamp := regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:.]+(Z|[-+][0-9:]+)`)
	run := goDiffProgram(t, slogHandlersProg, func(s string) string { return stamp.ReplaceAllString(s, "TIME") })
	run()
}

const slogHandlersProg = `package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"
)

// IndentHandler is the slog handler guide's IndentHandler (Go's
// golang/example slog-handler-guide): groups and attributes kept as a
// list, each record written under the lock of the output the derived
// handlers share. GBC adaptations: the output is a //gbc:shared arc
// type with a guarded counter (the guide shares a *sync.Mutex); a
// handler returns a copy of itself where the guide returns h.
type IndentHandler struct {
	level slog.Level
	goas  []groupOrAttrs
	out   *output
}

type groupOrAttrs struct {
	group string
	attrs []slog.Attr
}

//gbc:shared arc
type output struct {
	mu sync.Mutex //gbc:guards n
	n  int
	w  io.Writer
}

func (o *output) write(b []byte) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.n++
	_, err := o.w.Write(append([]byte(fmt.Sprintf("#%d ", o.n)), b...))
	return err
}

func NewIndentHandler(out io.Writer, level slog.Level) *IndentHandler {
	return &IndentHandler{level: level, out: &output{w: out}}
}

func (h *IndentHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return level >= h.level
}

func (h *IndentHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		//gbc:clone
		h2 := *h
		return &h2
	}
	return h.withGroupOrAttrs(groupOrAttrs{group: name})
}

func (h *IndentHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		//gbc:clone
		h2 := *h
		return &h2
	}
	return h.withGroupOrAttrs(groupOrAttrs{attrs: attrs})
}

func (h *IndentHandler) withGroupOrAttrs(goa groupOrAttrs) *IndentHandler {
	//gbc:clone
	h2 := *h
	h2.goas = make([]groupOrAttrs, len(h.goas)+1)
	copy(h2.goas, h.goas)
	h2.goas[len(h2.goas)-1] = goa
	return &h2
}

func (h *IndentHandler) Handle(ctx context.Context, r slog.Record) error {
	buf := make([]byte, 0, 1024)
	buf = append(buf, fmt.Sprintf("level: %s\n", r.Level)...)
	buf = append(buf, fmt.Sprintf("msg: %q\n", r.Message)...)
	indentLevel := 0
	n := len(h.goas)
	if r.NumAttrs() == 0 {
		for n > 0 && h.goas[n-1].group != "" {
			n--
		}
	}
	for _, goa := range h.goas[:n] {
		if goa.group != "" {
			buf = append(buf, fmt.Sprintf("%*s%s:\n", indentLevel*4, "", goa.group)...)
			indentLevel++
		} else {
			for i := range goa.attrs {
				buf = h.appendAttr(buf, goa.attrs[i], indentLevel)
			}
		}
	}
	r.Attrs(func(a slog.Attr) bool {
		buf = h.appendAttr(buf, a, indentLevel)
		return true
	})
	buf = append(buf, "---\n"...)
	return h.out.write(buf)
}

func (h *IndentHandler) appendAttr(buf []byte, a slog.Attr, indentLevel int) []byte {
	a.Value = a.Value.Resolve()
	if a.Equal(slog.Attr{}) {
		return buf
	}
	buf = append(buf, fmt.Sprintf("%*s", indentLevel*4, "")...)
	switch a.Value.Kind() {
	case slog.KindString:
		buf = append(buf, fmt.Sprintf("%s: %q\n", a.Key, a.Value.String())...)
	case slog.KindTime:
		buf = append(buf, fmt.Sprintf("%s: %s\n", a.Key, a.Value.Time().Format(time.RFC3339Nano))...)
	case slog.KindGroup:
		attrs := a.Value.Group()
		if len(attrs) == 0 {
			return buf
		}
		if a.Key != "" {
			buf = append(buf, fmt.Sprintf("%s:\n", a.Key)...)
			indentLevel++
		}
		for i := range attrs {
			buf = h.appendAttr(buf, attrs[i], indentLevel)
		}
	default:
		buf = append(buf, fmt.Sprintf("%s: %s\n", a.Key, a.Value)...)
	}
	return buf
}

type Token string

func (Token) LogValue() slog.Value { return slog.StringValue("REDACTED") }

type Point struct{ X, Y int }

// failWriter fails every write.
type failWriter struct{}

func (failWriter) Write(p []byte) (int, error) { return 0, errors.New("disk full") }

// every logs one record with a value of every kind, then a chain of
// groups and attributes, empty groups and nested groups.
func every(l *slog.Logger) {
	at := time.Date(2024, 5, 6, 7, 8, 9, 10, time.UTC)
	l.Info("kinds", "s", "a b", "i", -3, "u", uint64(7), "f", 2.5, "b", true,
		"d", 1500*time.Millisecond, "t", at, "any", Point{1, 2}, "lv", Token("x"),
		"err", errors.New("boom"), "nil", nil, slog.Group("grp", "k", "v", slog.Int("n", 1)))
	c := l.With("a", 1).WithGroup("g").With("b", 2).WithGroup("h")
	c.Info("chain", "c", 3)
	c.Info("chain, no attrs")
	l.WithGroup("empty").Info("empty group")
	l.Info("empty attrs", slog.Group("none"), "k", "v", slog.Group("", slog.Int("inline", 1)))
	l.Info("nested", slog.Group("a", slog.Group("b", slog.Group("c", "d", 4)), slog.Group("e")))
	l.WithGroup("").With().Info("unnamed group")
}

func main() {
	ctx := context.Background()
	opts := &slog.HandlerOptions{Level: slog.LevelDebug}

	// owning forms (os.Stdout)
	every(slog.New(slog.NewTextHandler(os.Stdout, opts)))
	every(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	// borrowing forms (a local buffer read after logging)
	var buf bytes.Buffer
	tb := slog.New(slog.NewTextHandler(&buf, nil))
	every(tb)
	jb := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn}))
	every(jb)
	jb.WithGroup("w").With("x", 1).Error("kept")
	fmt.Print(buf.String())

	// io.Discard (an owning handler over a fresh discard writer)
	d := slog.New(slog.NewTextHandler(io.Discard, nil))
	d.Info("discarded")
	fmt.Println(d.Enabled(ctx, slog.LevelInfo))

	// the Handler interface, used directly
	var h slog.Handler = slog.NewJSONHandler(os.Stdout, nil)
	fmt.Println(h.Enabled(ctx, slog.LevelDebug), h.Enabled(ctx, slog.LevelWarn))
	r := slog.NewRecord(time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC), slog.LevelWarn, "direct", 0)
	r.Add("k", "v", slog.Group("empty"), "n", 1, "odd")
	r.AddAttrs(slog.Bool("b", false), slog.Group("eg"), slog.String("s", "x"))
	fmt.Println(r.NumAttrs(), r.Message, r.Level, r.PC)
	r.Attrs(func(a slog.Attr) bool {
		fmt.Println(" attr", a.Key, a.Value)
		return a.Key != "n"
	})
	r2 := r.Clone()
	r2.AddAttrs(slog.Int("extra", 9))
	fmt.Println(r.NumAttrs(), r2.NumAttrs())
	h.WithAttrs([]slog.Attr{slog.Int("w", 1)}).WithGroup("g").Handle(ctx, r)
	h.Handle(ctx, r2)

	// Logger.Handler and a handler made from it
	tl := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelWarn}))
	fmt.Println(tl.Handler().Enabled(ctx, slog.LevelInfo), tl.Enabled(ctx, slog.LevelError))
	slog.New(tl.Handler().WithGroup("from")).Error("handler", "x", 1)

	// a custom handler
	ih := slog.New(NewIndentHandler(os.Stdout, slog.LevelInfo))
	ih.Info("hello", "a", 1, slog.Group("g", "b", true), "tok", Token("t"))
	ih.With("x", "y").WithGroup("s").Info("grouped", "c", 2.5)
	ih.WithGroup("s").Info("no attrs")
	ih.Debug("dropped")
	ih.Warn("when", "t", time.Date(2024, 5, 6, 7, 8, 9, 0, time.UTC), "empty", slog.Group("e"))

	// a MultiHandler over two writers, and an error from one of them
	m := slog.New(slog.NewMultiHandler(slog.NewTextHandler(os.Stdout, nil), slog.NewJSONHandler(os.Stderr, opts)))
	m.Info("multi", "k", "v")
	m.Debug("json only")
	m.With("w", 1).WithGroup("g").Warn("derived", "n", 2)
	fmt.Println(m.Enabled(ctx, slog.LevelDebug), m.Enabled(ctx, slog.LevelDebug-1))
	mh := slog.NewMultiHandler(slog.NewTextHandler(failWriter{}, nil), slog.NewTextHandler(failWriter{}, nil), NewIndentHandler(os.Stdout, slog.LevelInfo))
	err := mh.Handle(ctx, slog.NewRecord(time.Time{}, slog.LevelInfo, "fails", 0))
	fmt.Println(strings.ReplaceAll(fmt.Sprint(err), "\n", " | "))
	fmt.Println(mh.Handle(ctx, slog.NewRecord(time.Time{}, slog.LevelDebug, "none enabled", 0)))
}
`
