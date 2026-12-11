// gocompat

// slog.Any with slices, maps and structs under the text and JSON
// handlers, and the same values as key-value arguments (slog.Any of a
// slice printed "&[1 2]", Go "[1 2]"). The time field is cut from each
// line.
package main

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
)

type point struct {
	X, Y int
}

type named struct {
	Name string
	Tags []string
}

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

func logAll(l *slog.Logger) {
	xs := []int{1, 2}
	ss := []string{"a", "b c"}
	m := map[string]int{"one": 1, "two": 2}
	p := point{3, 4}
	n := named{Name: "n", Tags: []string{"x", "y"}}
	pp := &point{5, 6}
	// GBC: a slog.Value owns its value (M99 T10), so the values used
	// again below are copied
	//gbc:clone
	l.Info("any", slog.Any("xs", xs), slog.Any("ss", ss), slog.Any("m", m))
	l.Info("struct", slog.Any("p", p), slog.Any("n", n), slog.Any("pp", pp))
	l.Info("empty", slog.Any("nil", []int(nil)), slog.Any("e", []int{}), slog.Any("bs", []byte("hi")))
	//gbc:clone
	l.With(slog.Any("w", xs)).Info("with")
	l.Info("kv", "xs", xs, "m", m, "p", p)
}

func main() {
	var buf bytes.Buffer
	logAll(slog.New(slog.NewTextHandler(&buf, nil)))
	show(&buf)
	logAll(slog.New(slog.NewJSONHandler(&buf, nil)))
	show(&buf)
}
