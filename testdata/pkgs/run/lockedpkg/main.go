// gocompat
package main

// Package functions that run with their caller holding a package-level
// mutex (docs/design/0074-globals-written-after-start.md decision 2):
// google/uuid's node.go, node_net.go, time.go and version7.go shapes,
// reduced, called from several goroutines.

import (
	"fmt"
	"sync"

	"example.com/lockedpkg/uuid"
)

func main() {
	fmt.Println(uuid.NodeInterface() == "")
	fmt.Println(uuid.NodeID(), uuid.NodeInterface())
	fmt.Println(uuid.SetNodeInterface("eth1"), uuid.NodeID(), uuid.NodeInterface())
	fmt.Println(uuid.SetNodeInterface("wlan9"), uuid.NodeInterface())
	fmt.Println(uuid.ClockSequence())
	var wg sync.WaitGroup
	var mu sync.Mutex
	times := map[uint64]bool{}
	v7 := map[int64]bool{}
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				t := uuid.GetTime()
				v := uuid.GetV7Time()
				mu.Lock()
				times[t] = true
				v7[v] = true
				mu.Unlock()
			}
			if i%2 == 0 {
				uuid.SetNodeID([]byte{byte(i), 2, 3, 4, 5, 6})
			} else {
				uuid.SetNodeInterface("eth0")
			}
			_ = uuid.NodeID()
		}(i)
	}
	wg.Wait()
	fmt.Println(len(times), len(v7), uuid.GetTime(), uuid.GetV7Time())
	uuid.SetClockSequence(7)
	fmt.Println(uuid.ClockSequence(), uuid.GetTime())
	id := uuid.NodeID()
	fmt.Println(len(id), uuid.NodeInterface() == "user" || uuid.NodeInterface() == "eth0")
	fmt.Println(uuid.Attach("a", false, false), uuid.ResName())
	fmt.Println(uuid.Attach("b", true, false), uuid.ResName())
	fmt.Println(uuid.Attach("c", false, true), uuid.ResName())
	fmt.Println(uuid.Attach("d", false, false), uuid.ResName())
	d := uuid.Drops.Load()
	fmt.Println("replaced values dropped at most 3 times:", d == 0 || d == 3)
}
