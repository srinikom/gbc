//go:build gbc

package log

import (
	"fmt"
	"io"
	"os"
	"time"
)

// A Logger writes lines to a borrowed io.Writer. Each logging call
// makes one Write call.
type Logger[a lifetime] struct {
	out    ref[io.Writer, a]
	prefix string
	flag   int
}

// New creates a new Logger. The prefix appears at the beginning of each
// line (or after the header, with Lmsgprefix); flag sets its properties.
func New[a lifetime](out ref[io.Writer, a], prefix ref[string], flag int) Logger[a] {
	return Logger[a]{out: out, prefix: clone(*prefix), flag: flag}
}

// SetOutput sets the output destination for the logger.
func (l mut[Logger[a]]) SetOutput(w ref[io.Writer, a]) { l.out = w }

// Writer returns the output destination for the logger.
func (l ref[Logger[a]]) Writer() ref[io.Writer, a] { return l.out }

// Prefix returns the output prefix for the logger.
func (l ref[Logger[a]]) Prefix() string { return clone(l.prefix) }

// SetPrefix sets the output prefix for the logger.
func (l mut[Logger[a]]) SetPrefix(prefix ref[string]) { l.prefix = clone(*prefix) }

// Flags returns the output flags for the logger.
func (l ref[Logger[a]]) Flags() int { return l.flag }

// SetFlags sets the output flags for the logger.
func (l mut[Logger[a]]) SetFlags(flag int) { l.flag = flag }

func (l ref[Logger[a]]) output(site ref[string], s ref[string]) error {
	b := format(time.Now(), &l.prefix, l.flag, site, s)
	_, err := l.out.Write(b[:])
	return err
}

// Output writes the output for a logging event. GBC ignores calldepth:
// the file and line are those of the call of Output.
//
//gbc:callsite
func (l ref[Logger[a]]) Output(calldepth int, s ref[string]) error {
	return l.output(callsite, s)
}

// Print calls l.Output to print to the logger. Arguments are handled
// in the manner of fmt.Print.
//
//gbc:callsite
func (l ref[Logger[a]]) Print(v ...any) {
	s := fmt.Sprint(v...)
	l.output(callsite, &s)
}

// Printf: arguments are handled in the manner of fmt.Printf.
//
//gbc:callsite
func (l ref[Logger[a]]) Printf(format ref[string], v ...any) {
	s := fmt.Sprintf(*format, v...)
	l.output(callsite, &s)
}

// Println: arguments are handled in the manner of fmt.Println.
//
//gbc:callsite
func (l ref[Logger[a]]) Println(v ...any) {
	s := fmt.Sprintln(v...)
	l.output(callsite, &s)
}

// Fatal is equivalent to l.Print() followed by a call to os.Exit(1).
//
//gbc:callsite
func (l ref[Logger[a]]) Fatal(v ...any) {
	s := fmt.Sprint(v...)
	l.output(callsite, &s)
	os.Exit(1)
}

// Fatalf is equivalent to l.Printf() followed by a call to os.Exit(1).
//
//gbc:callsite
func (l ref[Logger[a]]) Fatalf(format ref[string], v ...any) {
	s := fmt.Sprintf(*format, v...)
	l.output(callsite, &s)
	os.Exit(1)
}

// Fatalln is equivalent to l.Println() followed by a call to os.Exit(1).
//
//gbc:callsite
func (l ref[Logger[a]]) Fatalln(v ...any) {
	s := fmt.Sprintln(v...)
	l.output(callsite, &s)
	os.Exit(1)
}

// Panic is equivalent to l.Print() followed by a call to panic().
//
//gbc:callsite
func (l ref[Logger[a]]) Panic(v ...any) {
	s := fmt.Sprint(v...)
	l.output(callsite, &s)
	panic(s)
}

// Panicf is equivalent to l.Printf() followed by a call to panic().
//
//gbc:callsite
func (l ref[Logger[a]]) Panicf(format ref[string], v ...any) {
	s := fmt.Sprintf(*format, v...)
	l.output(callsite, &s)
	panic(s)
}

// Panicln is equivalent to l.Println() followed by a call to panic().
//
//gbc:callsite
func (l ref[Logger[a]]) Panicln(v ...any) {
	s := fmt.Sprintln(v...)
	l.output(callsite, &s)
	panic(s)
}

// The standard logger writes to os.Stderr, or to the Sink slog.SetDefault
// gives it; its prefix, flags and sink are behind a mutex (a package
// global, 0013).
type stdState struct {
	prefix string
	flag   int
	sink   arc[Sink] // nil: os.Stderr
}

var std = mutex(stdState{flag: LstdFlags})

// A Sink receives the standard logger's entries in place of os.Stderr
// (GBC only: log/slog's SetDefault routes the standard logger through
// the default slog handler with it, as Go's SetDefault does with
// log.SetOutput; docs/design/0078-os-net-http-slog-coverage.md decision
// 8). WriteLog is given one entry, newline-terminated, and is called
// without the standard logger's lock held.
type Sink interface {
	WriteLog(entry view[byte]) error
}

// SetSink makes s the destination of the standard logger's entries
// (GBC only, for log/slog; nil: os.Stderr again).
func SetSink(s arc[Sink]) {
	g := std.Lock()
	g.sink = s
}

// stdEntry formats one entry of the standard logger and returns it with
// the sink to write it to (nil: os.Stderr), under the lock.
func stdEntry(site ref[string], s ref[string]) ([]byte, arc[Sink]) {
	g := std.Lock()
	b := format(time.Now(), &g.prefix, g.flag, site, s)
	var k arc[Sink]
	if g.sink != nil {
		k = clone(g.sink)
	}
	return b, k
}

func stdOutput(site ref[string], s ref[string]) error {
	b, k := stdEntry(site, s)
	if k != nil {
		return k.WriteLog(b[:])
	}
	_, err := os.Stderr.Write(b[:])
	return err
}

// OutputSite writes s through the standard logger as Output does, with
// site ("file.go:line") as the call site Lshortfile and Llongfile print
// (GBC only: log/slog's default handler gives its record's site).
func OutputSite(site ref[string], s ref[string]) error { return stdOutput(site, s) }

// Flags returns the output flags for the standard logger.
func Flags() int {
	g := std.Lock()
	return g.flag
}

// SetFlags sets the output flags for the standard logger.
func SetFlags(flag int) {
	g := std.Lock()
	g.flag = flag
}

// Prefix returns the output prefix for the standard logger.
func Prefix() string {
	g := std.Lock()
	return clone(g.prefix)
}

// SetPrefix sets the output prefix for the standard logger.
func SetPrefix(prefix ref[string]) {
	g := std.Lock()
	g.prefix = clone(*prefix)
}

// Output writes the output for a logging event to the standard logger.
//
//gbc:callsite
func Output(calldepth int, s ref[string]) error { return stdOutput(callsite, s) }

// Print calls Output to print to the standard logger.
//
//gbc:callsite
func Print(v ...any) {
	s := fmt.Sprint(v...)
	stdOutput(callsite, &s)
}

// Printf calls Output to print to the standard logger.
//
//gbc:callsite
func Printf(format ref[string], v ...any) {
	s := fmt.Sprintf(*format, v...)
	stdOutput(callsite, &s)
}

// Println calls Output to print to the standard logger.
//
//gbc:callsite
func Println(v ...any) {
	s := fmt.Sprintln(v...)
	stdOutput(callsite, &s)
}

// Fatal is equivalent to Print() followed by a call to os.Exit(1).
//
//gbc:callsite
func Fatal(v ...any) {
	s := fmt.Sprint(v...)
	stdOutput(callsite, &s)
	os.Exit(1)
}

// Fatalf is equivalent to Printf() followed by a call to os.Exit(1).
//
//gbc:callsite
func Fatalf(format ref[string], v ...any) {
	s := fmt.Sprintf(*format, v...)
	stdOutput(callsite, &s)
	os.Exit(1)
}

// Fatalln is equivalent to Println() followed by a call to os.Exit(1).
//
//gbc:callsite
func Fatalln(v ...any) {
	s := fmt.Sprintln(v...)
	stdOutput(callsite, &s)
	os.Exit(1)
}

// Panic is equivalent to Print() followed by a call to panic().
//
//gbc:callsite
func Panic(v ...any) {
	s := fmt.Sprint(v...)
	stdOutput(callsite, &s)
	panic(s)
}

// Panicf is equivalent to Printf() followed by a call to panic().
//
//gbc:callsite
func Panicf(format ref[string], v ...any) {
	s := fmt.Sprintf(*format, v...)
	stdOutput(callsite, &s)
	panic(s)
}

// Panicln is equivalent to Println() followed by a call to panic().
//
//gbc:callsite
func Panicln(v ...any) {
	s := fmt.Sprintln(v...)
	stdOutput(callsite, &s)
	panic(s)
}
