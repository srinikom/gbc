// gocompat
package main

// "Locked" helpers (docs/design/0047-deferred-references-and-held-
// guards.md decision 5): //gbc:locked mu marks a method that runs with
// its caller holding the receiver's mutex. It uses the caller's guard
// (a hidden parameter), so it neither locks again (which deadlocked an
// inferred mutex before M60) nor touches the data unlocked. Helpers of
// a //gbc:guards mutex and of an inferred one, called from Lock/Unlock
// and Lock/defer Unlock regions, from each other, and an RWMutex reader;
// goroutines check the counts.

import (
	"fmt"
	"sort"
	"sync"
)

type Stats struct {
	name  string
	mu    sync.Mutex //gbc:guards hits total
	hits  map[string]int
	total int
}

//gbc:locked mu
func (s *Stats) recordLocked(page string) {
	s.hits[page]++
	s.addLocked(1)
}

//gbc:locked mu
func (s *Stats) addLocked(n int) { s.total += n }

//gbc:locked mu
func (s *Stats) totalLocked() int { return s.total }

func (s *Stats) Record(page string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recordLocked(page)
}

func (s *Stats) Snapshot() (int, []string) {
	s.mu.Lock()
	n := s.totalLocked()
	var keys []string
	for k := range s.hits {
		keys = append(keys, fmt.Sprint(k, "=", s.hits[k]))
	}
	s.mu.Unlock()
	sort.Strings(keys)
	return n, keys
}

// An inferred mutex (no //gbc:guards): the helper used to lock again.
type Counter struct {
	mu sync.Mutex
	n  int
}

//gbc:locked mu
func (c *Counter) valueLocked() int { return c.n }

func (c *Counter) Add(d int) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.n += d
	return c.valueLocked()
}

// A reader helper under RLock.
type Table struct {
	rw   sync.RWMutex //gbc:guards rows
	rows []string
}

//gbc:locked rw
func (t *Table) lenLocked() int { return len(t.rows) }

func (t *Table) Len() int {
	t.rw.RLock()
	defer t.rw.RUnlock()
	return t.lenLocked()
}

func (t *Table) Add(r string) int {
	t.rw.Lock()
	t.rows = append(t.rows, r)
	n := t.lenLocked()
	t.rw.Unlock()
	return n
}

func main() {
	st := &Stats{name: "site", hits: map[string]int{}}
	c := &Counter{}
	tb := &Table{}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				st.Record(fmt.Sprintf("/p%d", (id+j)%3))
				c.Add(1)
			}
			tb.Add(fmt.Sprint("row", id))
		}(i)
	}
	wg.Wait()
	n, keys := st.Snapshot()
	fmt.Println(st.name, n, keys)
	fmt.Println(c.Add(0), tb.Len())
}
