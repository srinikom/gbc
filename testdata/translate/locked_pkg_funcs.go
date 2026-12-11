package main

// Package functions that run with their caller holding a package-level
// mutex (docs/design/0074-globals-written-after-start.md decision 2):
// inferred helpers get the caller's guard as a hidden first parameter
// (mut[...] when they write, ref[...] when they only read); an explicit
// //gbc:locked on a package function agrees with the inference; a
// mutex guarding one variable passes mut[T] of that variable; a function
// called only by a helper that touches no guarded data stays ordinary.

import (
	"fmt"
	"sync"
)

var (
	timeMu   sync.Mutex
	lasttime uint64
	clockSeq uint16
)

func GetTime() uint64 {
	defer timeMu.Unlock()
	timeMu.Lock()
	return getTime()
}

func getTime() uint64 {
	now := base() + 1000
	if now <= lasttime {
		now = lasttime + 1
	}
	if clockSeq == 0 {
		setClockSequence(-1)
	}
	lasttime = now
	return now
}

func base() uint64 { return 0 }

//gbc:locked timeMu
func setClockSequence(seq int) {
	if seq == -1 {
		seq = 0x1234
	}
	clockSeq = uint16(seq&0x3fff) | 0x8000
}

func clockSequence() int { return int(clockSeq & 0x3fff) }

func ClockSequence() int {
	timeMu.Lock()
	defer timeMu.Unlock()
	return clockSequence()
}

var (
	countMu sync.RWMutex
	count   int
)

func incCount() { count++ }

func readCount() int { return count }

func Inc() {
	countMu.Lock()
	incCount()
	countMu.Unlock()
}

func Count() int {
	countMu.RLock()
	defer countMu.RUnlock()
	return readCount()
}

func main() {
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				GetTime()
				Inc()
			}
		}()
	}
	wg.Wait()
	fmt.Println(GetTime(), ClockSequence(), Count())
}
