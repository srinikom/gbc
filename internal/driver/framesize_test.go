package driver

import (
	"strings"
	"testing"

	"gbc/internal/codegen"
)

// TestLargeGoroutineFrames checks the warning for functions with large
// frames that run on goroutine stacks (docs/design/0017-scheduler.md).
func TestLargeGoroutineFrames(t *testing.T) {
	src := `package main

import (
	"fmt"
	"sync"
)

func big() int {
	var a [20000]int64
	a[1] = 2
	return int(a[1])
}

func viaGo(ch chan int) { ch <- big() }

func lit() int {
	var b [9000]int64
	b[0] = 1
	return int(b[0])
}

func mainOnly() int {
	var c [40000]int64
	c[0] = 3
	return int(c[0])
}

func main() {
	ch := make(chan int)
	go viaGo(clone(ch))
	fmt.Println(<-ch)
	var wg sync.WaitGroup
	wg.Go(func() { fmt.Println(lit()) })
	wg.Wait()
	fmt.Println(mainOnly())
}
`
	r := CompileSource("frames.go", []byte(src))
	if !r.OK() {
		t.Fatal(r.Diags.String())
	}
	names := func(stack int64) string {
		var out []string
		for _, w := range codegen.LargeGoroutineFrames(r.Prog, stack) {
			out = append(out, w.Name)
			if !w.Start.IsValid() {
				t.Errorf("%s: no goroutine start position", w.Name)
			}
		}
		return strings.Join(out, ",")
	}
	// big: 160000 bytes, lit: 72000 bytes; mainOnly runs on the main stack
	if got := names(256 * 1024); got != "big,lit" {
		t.Errorf("256K stack: warned for %q, want big,lit", got)
	}
	if got := names(512 * 1024); got != "big" {
		t.Errorf("512K stack: warned for %q, want big", got)
	}
	if got := names(1 << 20); got != "" {
		t.Errorf("1M stack: warned for %q, want none", got)
	}
}
