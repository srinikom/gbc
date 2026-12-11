//go:build gbc

package main

// A user package's function value behind its own lock, mutex[*func(...)]
// (the translator's form of a function hook, docs/design/0074-globals-
// written-after-start.md decision 4): it holds only plain code
// pointers, so every use, in its own package too, is an assignment of a
// named function or a literal that captures nothing, a call or a
// comparison with nil (as flag.Usage outside package flag).

import (
	"fmt"
	"time"
)

var timeNow mutex[*func() time.Time] = mutex(time.Now)

var capturing mutex[*func() int] = mutex(&func() int { return 1 })

func main() {
	*timeNow.Lock() = &func() time.Time { return time.Unix(5, 0) }
	fmt.Println((*timeNow.Lock())().Unix(), (*timeNow.Lock()) == nil)
	*timeNow.Lock() = time.Now
	n := 5
	*timeNow.Lock() = &func() time.Time { return time.Unix(int64(n), 0) } // ERROR unsupported "the value assigned is not a plain code pointer: the function literal captures variables"
	g := timeNow.Lock() // ERROR unsupported "timeNow is a function value behind its own lock (docs/design/0074-globals-written-after-start.md decision 4): this use is not one of its forms"
	(*g)()
	g.Unlock()
	f := take(*timeNow.Lock()) // ERROR unsupported "this use is not one of its forms"
	fmt.Println(f().Unix(), (*capturing.Lock())())
}
