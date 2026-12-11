// A custom slog.Handler whose Handle writes its receiver without a lock
// (M99 T11, docs/design/0078-os-net-http-slog-coverage.md decision 6
// (a)): Handler's methods take a shared receiver, because one handler
// serves every goroutine that logs, so a mutating Handle does not
// implement slog.Handler (in Go it races between goroutines). Keep the
// counter behind a mutex instead.
package main

import (
	"context"
	"fmt"
	"log/slog"
)

type counting struct{ n int }

func (h *counting) Enabled(ctx context.Context, l slog.Level) bool { return true }

func (h *counting) Handle(ctx context.Context, r slog.Record) error {
	h.n++
	fmt.Println(h.n, r.Message)
	return nil
}

func (h *counting) WithAttrs(as []slog.Attr) slog.Handler {
	return &counting{} // ERROR type "counting does not implement slog.Handler (method Handle has receiver mut[counting] but slog.Handler declares it shared"
}

func (h *counting) WithGroup(name string) slog.Handler {
	return &counting{} // ERROR type "counting does not implement slog.Handler (method Handle has receiver mut[counting] but slog.Handler declares it shared"
}

func main() {
	l := slog.New(&counting{}) // ERROR type "counting does not implement slog.Handler (method Handle has receiver mut[counting] but slog.Handler declares it shared"
	l.Info("hi")
}
