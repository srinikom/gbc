package main

// Pointer fields to values owned elsewhere (M23,
// docs/design/0025-translator-lifetimes.md decision 1): a server reading
// a configuration it does not own, and counters writing shared statistics
// through a pointer field.

import "fmt"

type Config struct {
	name  string
	limit int
}

type Server struct {
	cfg  *Config
	hits int
}

func (s *Server) handle(n int) bool {
	s.hits++
	return n <= s.cfg.limit
}

func (s *Server) name() string { return s.cfg.name }

type Stats struct {
	total int
	max   int
}

type Counter struct {
	label string
	stats *Stats
}

func (c *Counter) add(n int) {
	c.stats.total += n
	if n > c.stats.max {
		c.stats.max = n
	}
}

func main() {
	cfg := Config{name: "edge", limit: 3}
	s := Server{cfg: &cfg}
	for i := 1; i <= 5; i++ {
		fmt.Println(s.name(), i, s.handle(i))
	}
	fmt.Println("hits", s.hits)

	var st Stats
	a := Counter{label: "a", stats: &st}
	a.add(4)
	a.add(2)
	fmt.Println(a.label)
	fmt.Println(st.total, st.max) // a's borrow of st has ended
	b := Counter{label: "b", stats: &st}
	b.add(7)
	fmt.Println(b.label)
	fmt.Println(st.total, st.max)
}
