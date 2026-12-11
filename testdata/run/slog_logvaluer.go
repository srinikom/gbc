// gocompat

// A LogValuer runs when a record is handled, and only for enabled
// levels (M99 T10, docs/design/0078-os-net-http-slog-coverage.md
// decision 7 (a)): a slog.Value owns the value it was given, and the
// handler resolves it. A LevelVar shared with a handler raises and
// lowers its level. The time field is cut from each line.
package main

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
)

func show(buf *bytes.Buffer) {
	for _, line := range strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n") {
		if i := strings.Index(line, "level="); i >= 0 {
			fmt.Println(line[i:])
		}
	}
	buf.Reset()
}

type Token struct{ secret string }

var calls int

func (t Token) LogValue() slog.Value {
	calls++
	return slog.StringValue("token(" + fmt.Sprint(len(t.secret)) + " bytes)")
}

type Request struct {
	Method, Path string
	Tok          Token
}

func (r *Request) LogValue() slog.Value {
	calls++
	return slog.GroupValue(slog.String("method", r.Method), slog.String("path", r.Path), slog.Any("auth", r.Tok))
}

func main() {
	lvl := new(slog.LevelVar)
	opts := &slog.HandlerOptions{Level: lvl}
	var buf bytes.Buffer
	h := slog.NewTextHandler(&buf, opts)
	l := slog.New(h)
	req := &Request{"GET", "/items", Token{"hunter2"}}

	l.Debug("not logged", "req", req, "tok", Token{"x"})
	show(&buf)
	fmt.Println("calls after a disabled Debug:", calls)

	lvl.Set(slog.LevelDebug)
	l.Debug("logged", "req", &Request{"POST", "/a b", Token{"abc"}})
	show(&buf)
	fmt.Println("calls after an enabled Debug:", calls)

	v := slog.AnyValue(Token{"pw"})
	fmt.Println(v.Kind(), calls)
	r := v.Resolve()
	fmt.Println(r.Kind(), r.String(), calls)

	lvl.Set(slog.LevelError)
	l.Warn("dropped", "tok", Token{"y"})
	l.Error("kept", "tok", Token{"zz"})
	show(&buf)
	fmt.Println("calls at the end:", calls, lvl)
}
