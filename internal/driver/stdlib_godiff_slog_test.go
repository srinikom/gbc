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
