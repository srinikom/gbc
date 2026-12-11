package driver_test

import "testing"

// TestStdDifferentialSlogDefault: log/slog's default logger, options and
// sources (M99 T12, docs/design/0078-os-net-http-slog-coverage.md
// decision 8) against Go's. The default handler through package log
// (log's file:line from the record's PC), SetLogLoggerLevel before and
// after SetDefault, Default().With and the package-level With, the
// Context variants (package and Logger), HandlerOptions.ReplaceAttr
// removing time, renaming levels and rewriting keys in groups (WithGroup,
// WithAttrs's preformatted attributes, Group values), a ReplaceAttr that
// changes what it captures (GBC: behind a lock), AddSource with Go's
// source attribute (function, file and line; text and JSON; main,
// a closure, a method), Record.PC and Record.Source in a custom handler,
// and SetDefault routing slog's functions and log.Print through the
// handler.
func TestStdDifferentialSlogDefault(t *testing.T) {
	src := `package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"os"
	"strings"
	"time"
)

// srcHandler is a custom handler printing each record's level, message,
// PC (zero or not) and Source.
type srcHandler struct{}

func (srcHandler) Enabled(ctx context.Context, l slog.Level) bool { return true }

func (srcHandler) Handle(ctx context.Context, r slog.Record) error {
	src := r.Source()
	if src == nil {
		fmt.Println("custom:", r.Level, r.Message, r.PC != 0, "no source")
		return nil
	}
	fmt.Println("custom:", r.Level, r.Message, r.PC != 0, src.Function, strings.HasSuffix(src.File, "/main.go"), src.Line)
	return nil
}

func (h srcHandler) WithAttrs(as []slog.Attr) slog.Handler { return h }
func (h srcHandler) WithGroup(name string) slog.Handler    { return h }

type worker struct{ l *slog.Logger }

func (w *worker) step(ctx context.Context, n int) {
	w.l.InfoContext(ctx, "step", "n", n)
	w.l.Log(ctx, slog.LevelDebug, "debug step", "n", n)
}

func main() {
	ctx := context.Background()
	// the default handler, through log, with log's file:line
	log.SetFlags(log.Lshortfile)
	slog.Info("default", "n", 1)
	slog.WarnContext(ctx, "default ctx", "n", 2)
	slog.Default().With("w", 1).Info("default with")
	slog.With("pkg", true).WithGroup("g").Error("package with", "x", 3)
	slog.Debug("hidden")
	old := slog.SetLogLoggerLevel(slog.LevelDebug)
	slog.DebugContext(ctx, "shown", "old", old)
	slog.SetLogLoggerLevel(slog.LevelInfo)
	log.Print("plain log")

	// ReplaceAttr: time removed, levels renamed, keys in groups rewritten
	rep := &slog.HandlerOptions{
		Level: slog.LevelDebug - 4,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey && len(groups) == 0 {
				return slog.Attr{}
			}
			if a.Key == slog.LevelKey && len(groups) == 0 {
				switch a.Value.Any().(slog.Level) {
				case slog.LevelWarn:
					return slog.String(slog.LevelKey, "WARNING")
				case slog.LevelDebug - 2:
					return slog.String(slog.LevelKey, "TRACE")
				}
			}
			if len(groups) > 0 && a.Key == "secret" {
				return slog.String("secret", strings.Join(groups, "/")+":***")
			}
			if a.Key == "drop" {
				return slog.Attr{}
			}
			if a.Key == "dur" {
				return slog.Int64("dur_ms", a.Value.Duration().Milliseconds())
			}
			return a
		},
	}
	for _, json := range []bool{false, true} {
		var h slog.Handler
		if json {
			h = slog.NewJSONHandler(os.Stdout, rep)
		} else {
			h = slog.NewTextHandler(os.Stdout, rep)
		}
		l := slog.New(h)
		l.Info("plain", "a", 1, "drop", 2, "dur", 1500*time.Millisecond)
		l.Warn("warned", slog.Group("g", "secret", "x", "drop", 1), "b", true)
		l.Log(ctx, slog.LevelDebug-2, "trace")
		l.WithGroup("outer").With("secret", "y").DebugContext(ctx, "dbg", "c", 2)
		l.WithGroup("e").Info("allgone", "drop", 1)
		l.With("drop", 3).WithGroup("h").ErrorContext(ctx, "err", slog.Group("i", "secret", 4))
		l.WarnContext(ctx, "attrs", slog.Group("empty"), "k", "v")
	}

	// AddSource: Go's function, file and line, text and JSON
	src := &slog.HandlerOptions{AddSource: true, ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
		if a.Key == slog.TimeKey && len(groups) == 0 {
			return slog.Attr{}
		}
		return a
	}}
	sl := slog.New(slog.NewTextHandler(os.Stdout, src))
	sl.Info("with source")
	sl.Log(ctx, slog.LevelWarn, "log source")
	jl := slog.New(slog.NewJSONHandler(os.Stdout, src))
	jl.LogAttrs(ctx, slog.LevelError, "json source", slog.Int("n", 1))
	func() {
		jl.Info("closure")
	}()
	(&worker{jl.With("worker", 1)}).step(ctx, 7)

	// a ReplaceAttr that changes what it captures (GBC: behind a lock)
	calls := 0
	counted := &slog.HandlerOptions{ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
		calls++
		if a.Key == slog.TimeKey {
			return slog.Attr{}
		}
		return a
	}}
	cnt := slog.New(slog.NewTextHandler(os.Stdout, counted))
	cnt.Info("counted", "k", 1)
	cnt.With("w", 2).Info("counted again")
	fmt.Println("calls", calls)

	// Record.PC and Source through a custom handler
	cl := slog.New(srcHandler{})
	cl.Info("custom source")
	cl.WarnContext(ctx, "custom ctx")
	r := slog.NewRecord(time.Time{}, slog.LevelInfo, "rec", 0)
	srcHandler{}.Handle(ctx, r)

	// SetDefault: slog's functions and log's through the handler (log's
	// flags without a file: GBC's log entries carry no PC)
	log.SetFlags(0)
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, src)))
	slog.Info("default source")
	slog.ErrorContext(ctx, "default ctx")
	slog.Default().With("d", 1).Warn("default with")
	slog.With("w", 2).Info("package with")
	log.Print("via log")
	log.Printf("via log %d", 2)
	slog.SetLogLoggerLevel(slog.LevelWarn)
	log.Println("log at warn")
	slog.SetLogLoggerLevel(slog.LevelDebug)
	log.Print("log at debug, filtered")
	fmt.Println(log.Flags())
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	slog.Default().Handler().WithGroup("x")
	fmt.Println(slog.Default().Enabled(ctx, slog.LevelDebug), slog.Default().Enabled(ctx, slog.LevelInfo))
}
`
	goDiffProgram(t, src, nil)()
}

// TestStdDifferentialSlogDefaultConcurrent: goroutines log through the
// default logger (slog's functions, Default().With, log.Print) while one
// of them calls SetDefault (M99 T12; run under GBC_SANITIZE=thread for
// ThreadSanitizer). The output is deterministic: records before
// SetDefault are below the default handler's level.
func TestStdDifferentialSlogDefaultConcurrent(t *testing.T) {
	src := `package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"sync"
	"sync/atomic"
)

var count atomic.Int64

// counting is a handler that counts the records it handles.
type counting struct{}

func (counting) Enabled(ctx context.Context, l slog.Level) bool { return true }

func (counting) Handle(ctx context.Context, r slog.Record) error {
	count.Add(1)
	return nil
}

func (h counting) WithAttrs(as []slog.Attr) slog.Handler { return h }
func (h counting) WithGroup(name string) slog.Handler    { return h }

func main() {
	// the default handler drops Info records until SetDefault
	slog.SetLogLoggerLevel(slog.LevelError)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				if id == 2 && j == 10 {
					slog.SetDefault(slog.New(counting{}))
				}
				slog.Info("tick", "id", id, "j", j)
				slog.Default().With("id", id).InfoContext(context.Background(), "with")
				if id == 2 && j >= 10 {
					log.Print("via log")
				}
			}
		}(i)
	}
	wg.Wait()
	before := count.Load()
	slog.Info("after")
	log.Print("after log")
	slog.SetLogLoggerLevel(slog.LevelInfo)
	log.Print("after log at info")
	fmt.Println(before >= 120, count.Load()-before)
}
`
	goDiffProgram(t, src, nil)()
}
