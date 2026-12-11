// gocompat
package main

// A deferred Unlock written just before its Lock (google/uuid's
// NodeInterface, SetNodeID and ClockSequence shapes) is the lock region
// Lock; defer Unlock (docs/design/0074-globals-written-after-start.md
// decision 1): on a package-level mutex, on a mutex field and with an
// RWMutex reader, called from several goroutines.

import (
	"fmt"
	"sync"
)

var (
	nodeMu sync.Mutex
	ifname string
	nodeID [6]byte
)

func NodeInterface() string {
	defer nodeMu.Unlock()
	nodeMu.Lock()
	return ifname
}

func SetNodeID(id []byte) bool {
	if len(id) < 6 {
		return false
	}
	defer nodeMu.Unlock()
	nodeMu.Lock()
	copy(nodeID[:], id)
	ifname = "user"
	return true
}

func NodeID() [6]byte {
	defer nodeMu.Unlock()
	nodeMu.Lock()
	return nodeID
}

var (
	labelMu sync.Mutex
	label   = "none"
)

func Label() string {
	defer labelMu.Unlock()
	labelMu.Lock()
	return label
}

func SetLabel(s string) {
	defer labelMu.Unlock()
	labelMu.Lock()
	label = s
}

type Counter struct {
	mu sync.RWMutex
	n  map[string]int
}

func (c *Counter) Add(k string) {
	defer c.mu.Unlock()
	c.mu.Lock()
	c.n[k]++
}

func (c *Counter) Get(k string) int {
	defer c.mu.RUnlock()
	c.mu.RLock()
	return c.n[k]
}

func main() {
	fmt.Printf("%q\n", NodeInterface())
	fmt.Println(SetNodeID([]byte{1, 2}), Label())
	c := &Counter{n: map[string]int{}}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			SetNodeID([]byte{byte(i), 2, 3, 4, 5, 6})
			SetLabel(fmt.Sprint("worker", i%1))
			for j := 0; j < 100; j++ {
				c.Add("hits")
			}
			_ = c.Get("hits")
		}(i)
	}
	wg.Wait()
	id := NodeID()
	fmt.Println(id[1:], NodeInterface())
	fmt.Println(c.Get("hits"), Label())
}
