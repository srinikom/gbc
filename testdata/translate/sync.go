package main

import (
	"fmt"
	"sort"
	"sync"
)

// A struct whose mutex guards the fields after it.
type Stats struct {
	name string

	mu    sync.Mutex
	hits  map[string]int
	total int
}

func NewStats(name string) *Stats {
	return &Stats{name: name, hits: map[string]int{}}
}

func (s *Stats) Record(page string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hits[page]++
	s.total++
}

func (s *Stats) Total() int {
	s.mu.Lock()
	n := s.total
	s.mu.Unlock()
	return n
}

// Package-level state guarded by a package-level mutex.
var (
	logMu sync.Mutex
	lines []string
	count int
)

func logf(format string, args ...any) {
	logMu.Lock()
	defer logMu.Unlock()
	lines = append(lines, fmt.Sprint(format, len(args)))
	count++
}

func main() {
	st := NewStats("site")
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				st.Record(fmt.Sprintf("/p%d", (id+j)%3))
			}
			logf("worker %d done", id)
		}(i)
	}
	wg.Wait()
	fmt.Println(st.name, st.Total())
	keys := []string{}
	for k := range st.hits {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Println(k, st.hits[k])
	}
	sort.Strings(lines)
	fmt.Println(len(lines), count, lines[0])

	// A local mutex guarding one variable.
	var mu sync.Mutex
	sum := 0
	var wg2 sync.WaitGroup
	for i := 1; i <= 10; i++ {
		wg2.Add(1)
		go func() {
			defer wg2.Done()
			mu.Lock()
			sum += i
			mu.Unlock()
		}()
	}
	wg2.Wait()
	fmt.Println(sum)
}
