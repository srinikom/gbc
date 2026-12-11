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
