package main

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Counters assigned after initialization become atomics.
var (
	requests int
	errors64 int64
	ready    bool
)

// A table filled by init becomes the result of an initializer function.
var keywords map[string]int

func init() {
	keywords = make(map[string]int)
	for i, k := range strings.Fields("break case chan const continue") {
		keywords[k] = i
	}
}

const limit = 3

func handle(path string) {
	requests++
	if _, ok := keywords[path]; !ok {
		errors64 += 2
	}
}

func main() {
	var wg sync.WaitGroup
	for _, p := range []string{"case", "nope", "chan", "x"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			handle(p)
		}()
	}
	wg.Wait()
	ready = true
	requests -= 1
	fmt.Println(requests, errors64, ready, limit)
	names := []string{}
	for k := range keywords {
		names = append(names, k)
	}
	sort.Strings(names)
	fmt.Println(names, keywords["const"])
}
