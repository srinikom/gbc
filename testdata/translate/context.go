// Translating context and timers (docs/design/0035-time-timers-context.md,
// M39 T6): contexts used after being passed are cloned, Cause and
// AfterFunc borrow them, func literals passed to AfterFunc become owning
// closures, a type assertion on Value is copied out of the borrow,
// *time.Location is time.Location, and a goroutine that only receives
// from a timer's C gets its own handle of the channel.
package main

import (
	"context"
	"errors"
	"fmt"
	"time"
)

type key string

var errStop = errors.New("stop")

// afterRan orders the AfterFunc callback's output before main's next line.
var afterRan = make(chan bool)

func worker(ctx context.Context, id int, out chan<- string) {
	select {
	case <-ctx.Done():
		out <- fmt.Sprint(id, ctx.Err())
	case <-time.After(time.Second):
		out <- "late"
	}
}

func user(ctx context.Context) string {
	if v, ok := ctx.Value(key("user")).(string); ok {
		return v
	}
	return "?"
}

func main() {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		panic(err)
	}
	var l2 *time.Location = time.UTC
	t := time.Date(2024, 3, 10, 12, 0, 0, 0, loc)
	fmt.Println(t.In(l2), t.Location())

	ctx, cancel := context.WithCancel(context.Background())
	ctx = context.WithValue(ctx, key("user"), "ann")
	out := make(chan string)
	for i := 0; i < 2; i++ {
		go worker(ctx, i, out)
	}
	fmt.Println(user(ctx))
	stop := context.AfterFunc(ctx, func() {
		fmt.Println("after")
		afterRan <- true
	})
	cancel()
	<-afterRan // AfterFunc's goroutine prints before main goes on
	a, b := <-out, <-out
	fmt.Println(len(a)+len(b) > 0, stop())
	c2, cancel2 := context.WithCancelCause(context.Background())
	cancel2(errStop)
	fmt.Println(context.Cause(c2), errors.Is(context.Cause(c2), errStop))
	tctx, tcancel := context.WithTimeout(ctx, time.Millisecond)
	defer tcancel()
	<-tctx.Done()
	timer := time.AfterFunc(time.Hour, func() { fmt.Println("never") })
	timer.Stop()
	t2 := time.NewTimer(time.Hour)
	go func() {
		<-t2.C
		fmt.Println("fired")
	}()
	fmt.Println("stopped:", t2.Stop())
	time.Sleep(10 * time.Millisecond)
}
