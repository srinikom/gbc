//go:build gbc

package main

// Owned interface values nested in a package-level variable's type are
// accepted in user packages (docs/design/0074-globals-written-after-
// start.md decision 3 (B), the human 2026-12-09): every owned interface
// value is Send and Sync (0039), so a mutex[[]error] global is shared
// by goroutines like any other guarded global. Errors are appended and
// read from several goroutines; a struct global holding an error and a
// map of them are read-only.

import (
	"errors"
	"fmt"
	"sort"
	"sync"
)

var errs mutex[[]error]

type pair struct {
	name string
	err  error
}

var fixed = pair{"fixed", errors.New("boom")}

var byName = map[string]error{"a": errors.New("ea"), "b": errors.New("eb")}

func record(i int) {
	g := errs.Lock()
	*g = append(*g, fmt.Errorf("worker %d", i))
}

func main() {
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Go(func() {
			record(i)
			g := errs.Lock()
			_ = len(*g)
		})
	}
	wg.Wait()
	g := errs.Lock()
	var msgs []string
	for i := range *g {
		msgs = append(msgs, (*g)[i].Error())
	}
	sort.Strings(mut(msgs))
	fmt.Println(len(msgs), msgs[0], msgs[5])
	fmt.Println(fixed.name, fixed.err)
	fmt.Println(byName["a"], byName["b"])
}

// The equivalent Go program (go run prints the same):
//
//	var errsMu sync.Mutex
//	var errs []error
//
//	func record(i int) {
//		errsMu.Lock()
//		defer errsMu.Unlock()
//		errs = append(errs, fmt.Errorf("worker %d", i))
//	}
//
//	main: six goroutines call record(i) and read len(errs) under
//	errsMu (a WaitGroup joins them); then the messages are sorted and
//	printed as above, with fixed and byName.
