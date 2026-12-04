package translate

import (
	"strings"
	"testing"
)

// TestMutexBeforeInfer: a function whose mutex region reads a map entry
// into a local is planned by planMutexes before infer set up its state;
// the translator crashed with a nil map (found by make ecosystem on
// github.com/fatih/color's getCachedColor). Now it reports its
// rejections.
func TestMutexBeforeInfer(t *testing.T) {
	src := `package main

import (
	"fmt"
	"sync"
)

type attr struct{ n int }

var (
	mu    sync.Mutex
	cache = map[int]*attr{}
)

func get(k int) int {
	mu.Lock()
	defer mu.Unlock()
	c := cache[k]
	if c == nil {
		c = &attr{n: k}
		cache[k] = c
	}
	return c.n
}

func main() { fmt.Println(get(1), get(1)) }
`
	res, err := TranslateSources([]string{"main.go"}, map[string][]byte{"main.go": []byte(src)}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var msgs []string
	for _, e := range res.Errors {
		msgs = append(msgs, e.Msg)
	}
	if !strings.Contains(strings.Join(msgs, "\n"), "c is used after it was moved") {
		t.Errorf("errors:\n%s", strings.Join(msgs, "\n"))
	}
}
