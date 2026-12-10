// gocompat

// slog Attrs among the ...any arguments of Info, Warn, With and Log
// (docs/limitations.md said they were not translated; they are, and
// print what Go prints). The time field is cut from each line.
package main

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
)

func show(buf *bytes.Buffer) {
	for _, line := range strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n") {
		if i := strings.Index(line, "level="); i >= 0 {
			line = line[i:]
		} else if i := strings.Index(line, `"level"`); i >= 0 {
			line = "{" + line[i:]
		}
		fmt.Println(line)
	}
	buf.Reset()
}

func main() {
	var buf bytes.Buffer
	tl := slog.New(slog.NewTextHandler(&buf, nil))
	tl.Info("text", slog.Int("n", 1), "k", "v", slog.String("s", "a b"))
	tl.Warn("group", slog.Group("req", slog.String("method", "GET"), slog.Int("status", 200)))
	tl.With(slog.Bool("b", true)).Info("with", slog.Float64("f", 1.5))
	tl.Log(context.Background(), slog.LevelError, "log", slog.Any("n", 3), slog.Duration("d", 1500000000))
	show(&buf)
	jl := slog.New(slog.NewJSONHandler(&buf, nil))
	jl.Info("json", slog.Int("n", 1), slog.Group("g", "a", 1, slog.String("b", "two")))
	jl.With(slog.String("svc", "api")).WithGroup("h").Info("nested", slog.Int("code", 7))
	show(&buf)
}
