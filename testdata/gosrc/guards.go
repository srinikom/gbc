// //gbc:guards (M48 T11, docs/design/0040-go-source-mode.md decision
// 4): Server has two mutexes, each guarding its own fields. GBC moves
// hits and last into mu's mutex[ServerMuGuarded] and lines into logMu's
// mutex[ServerLogMuGuarded]; the literal in main sets fields of both.
// TestGuards runs it against go run on both goroutine runtimes, with the
// leak check and under ThreadSanitizer.
package main

import (
	"fmt"
	"sync"
)

type Server struct {
	name string

	mu   sync.Mutex //gbc:guards hits last
	hits int
	last string

	logMu sync.Mutex //gbc:guards lines
	lines []string
}

func (s *Server) Handle(path string) {
	s.mu.Lock()
	s.hits++
	s.last = path
	s.mu.Unlock()

	s.logMu.Lock()
	s.lines = append(s.lines, s.name+": "+path)
	s.logMu.Unlock()
}

func (s *Server) Report() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fmt.Sprintf("%s %d %s", s.name, s.hits, s.last)
}

func (s *Server) Lines() int {
	s.logMu.Lock()
	defer s.logMu.Unlock()
	return len(s.lines)
}

func main() {
	s := &Server{name: "web", hits: 10, last: "-", lines: []string{"start"}}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				s.Handle(fmt.Sprintf("/p%d", j))
			}
		}()
	}
	wg.Wait()
	fmt.Println(s.Report(), s.Lines())
}
