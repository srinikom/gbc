package main

import (
	"fmt"
	"strings"
)

// Embedding: promoted fields and methods, a pointer-receiver method
// promoted to satisfy an interface, an embedded interface, and an
// embedded pointer.

type Logger struct {
	prefix string
	lines  []string
}

func (l *Logger) Log(msg string) { l.lines = append(l.lines, l.prefix+msg) }
func (l *Logger) Dump() string   { return strings.Join(l.lines, "; ") }

type Counter struct{ n int }

func (c *Counter) Inc() int { c.n++; return c.n }

type Service struct {
	Logger
	*Counter
	name string
}

func (s *Service) Run(job string) {
	n := s.Inc()
	s.Log(fmt.Sprintf("%s #%d", job, n))
}

type Sink interface {
	Log(msg string)
}

type Tagged struct {
	Sink
	tag string
}

func emit(s Sink, msgs []string) {
	for _, m := range msgs {
		s.Log(m)
	}
}

func main() {
	s := &Service{Logger: Logger{prefix: "svc: "}, Counter: &Counter{}, name: "api"}
	s.Run("build")
	s.Run("test")
	emit(s, []string{"direct"})
	fmt.Println(s.name, s.n, s.Dump())

	t := &Tagged{Sink: &Logger{prefix: "t: "}, tag: "x"}
	t.Log("one")
	emit(t, []string{"two", "three"})
	fmt.Println(t.tag, t.Sink.(*Logger).Dump())
}
